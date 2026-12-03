package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxResponseBytes      = 4 << 20 // 4 MiB
	maxAIDraftNotesLen    = 2000
	maxAIDraftsPerBatch   = 200
	defaultTimeoutSeconds = 120
	minTimeoutSeconds     = 10
	maxTimeoutSeconds     = 600
	retryDelay            = 1500 * time.Millisecond
)

var allowedDraftTargetKinds = map[string]struct{}{
	"server":   {},
	"database": {},
	"object":   {},
	"column":   {},
	"routine":  {},
}

func newAIHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ProviderConfig configures an optional BYOK OpenAI-compatible, Anthropic, or Azure AI endpoint.
type ProviderConfig struct {
	Enabled          bool   `json:"enabled"`
	ProviderID       string `json:"provider_id"`
	BaseURL          string `json:"base_url"`
	Model            string `json:"model"`
	TimeoutSeconds   int    `json:"timeout_seconds,omitempty"`
	ResponseLanguage string `json:"response_language,omitempty"`
}

// AnnotationDraft represents a single AI-inferred description or rule note
// pending human review before persistence.
type AnnotationDraft struct {
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
}

// NormalizeTimeoutSeconds clamps timeout seconds to [10, 600], defaulting 0/negative to 120s.
func NormalizeTimeoutSeconds(sec int) int {
	if sec <= 0 {
		return defaultTimeoutSeconds
	}
	if sec < minTimeoutSeconds {
		return minTimeoutSeconds
	}
	if sec > maxTimeoutSeconds {
		return maxTimeoutSeconds
	}
	return sec
}

// BuildManualInferencePrompt builds a copy/paste-ready prompt instructing an LLM
// to infer business meaning and trace conditional/stored-procedure-derived column rules.
func BuildManualInferencePrompt(contextPayload string) string {
	return BuildInferencePrompt(contextPayload, "")
}

// BuildInferencePrompt builds the schema/routine inference prompt with optional response language guidance.
func BuildInferencePrompt(contextPayload, responseLang string) string {
	var b strings.Builder
	b.WriteString("You are analyzing database schema metadata and SQL routine definitions.\n")
	b.WriteString("Infer concise, accurate business descriptions and explicitly trace conditional column rules and values derived across columns or tables.\n")
	b.WriteString("Pay special attention to:\n")
	b.WriteString("- CASE WHEN / IF / IIF expressions and computed/default values\n")
	b.WriteString("- Triggers that populate, mutate, or validate columns\n")
	b.WriteString("- Cross-table UPDATE ... SET ... FROM, MERGE, and INSERT ... SELECT derivations inside stored procedures and functions\n")
	b.WriteString("- Status codes, enums, and implicit relationships\n")
	switch strings.ToLower(strings.TrimSpace(responseLang)) {
	case "es":
		b.WriteString("Write all \"notes\" descriptions in clear Spanish.\n\n")
	case "en":
		b.WriteString("Write all \"notes\" descriptions in clear English.\n\n")
	default:
		b.WriteByte('\n')
	}
	b.WriteString("Return ONLY a valid JSON array (no extra prose) where each element has:\n")
	b.WriteString("{\"target_kind\": \"server|database|object|column|routine\", \"target_key\": \"<server_id>/<database>/<schema>.<table> (or <server_id>/<database>/<schema>.<table>.<column> for column, <server_id>/<database>/<schema>.<routine> for routine, <server_id>/<database> for database, <server_id> for server — matching the exact target_key values in the context)\", \"notes\": \"<concise rule or business meaning>\"}\n\n")
	b.WriteString("Schema & Routine Context:\n")
	b.WriteString(strings.TrimSpace(contextPayload))
	b.WriteByte('\n')
	return b.String()
}

// ParseAnnotationDraftsJSON parses a JSON array of AnnotationDraft items,
// stripping optional markdown code fences, prose wrappers, or wrapper objects, and validating fields.
func ParseAnnotationDraftsJSON(raw string) ([]AnnotationDraft, error) {
	drafts, _, err := ParseAnnotationDraftsJSONWithStats(raw)
	return drafts, err
}

// ParseAnnotationDraftsJSONWithStats parses AI annotation drafts and skips malformed entries
// rather than failing the whole batch whenever at least one valid draft is present.
func ParseAnnotationDraftsJSONWithStats(raw string) ([]AnnotationDraft, int, error) {
	cleaned := stripMarkdownCodeFence(raw)
	if cleaned == "" {
		return nil, 0, errors.New("empty annotation drafts JSON")
	}

	rawDrafts, err := unmarshalDraftsFlexible(cleaned)
	if err != nil {
		return nil, 0, fmt.Errorf("parse annotation drafts JSON: %w", err)
	}
	if len(rawDrafts) == 0 {
		return []AnnotationDraft{}, 0, nil
	}

	valid := make([]AnnotationDraft, 0, len(rawDrafts))
	skipped := 0
	var firstErr error
	for i, d := range rawDrafts {
		kind := strings.ToLower(strings.TrimSpace(d.TargetKind))
		key := strings.TrimSpace(d.TargetKey)
		notes := strings.TrimSpace(d.Notes)

		var invalidReason error
		if _, ok := allowedDraftTargetKinds[kind]; !ok {
			invalidReason = fmt.Errorf("draft[%d]: invalid target_kind %q", i, d.TargetKind)
		} else if key == "" {
			invalidReason = fmt.Errorf("draft[%d]: target_key must not be empty", i)
		} else if notes == "" {
			invalidReason = fmt.Errorf("draft[%d]: notes must not be empty", i)
		}
		if invalidReason != nil {
			skipped++
			if firstErr == nil {
				firstErr = invalidReason
			}
			continue
		}
		if len(notes) > maxAIDraftNotesLen {
			notes = strings.TrimSpace(notes[:maxAIDraftNotesLen])
		}
		valid = append(valid, AnnotationDraft{
			TargetKind: kind,
			TargetKey:  key,
			Notes:      notes,
		})
		if len(valid) >= maxAIDraftsPerBatch {
			skipped += len(rawDrafts) - (i + 1)
			break
		}
	}
	if len(valid) == 0 && firstErr != nil {
		return nil, skipped, firstErr
	}
	return valid, skipped, nil
}

func unmarshalDraftsFlexible(cleaned string) ([]AnnotationDraft, error) {
	var drafts []AnnotationDraft
	if err := json.Unmarshal([]byte(cleaned), &drafts); err == nil {
		return drafts, nil
	}

	var wrapped struct {
		Drafts      []AnnotationDraft `json:"drafts"`
		Annotations []AnnotationDraft `json:"annotations"`
		Items       []AnnotationDraft `json:"items"`
	}
	if err := json.Unmarshal([]byte(cleaned), &wrapped); err == nil {
		if wrapped.Drafts != nil {
			return wrapped.Drafts, nil
		}
		if wrapped.Annotations != nil {
			return wrapped.Annotations, nil
		}
		if wrapped.Items != nil {
			return wrapped.Items, nil
		}
	}

	start := strings.IndexByte(cleaned, '[')
	end := strings.LastIndexByte(cleaned, ']')
	if start >= 0 && end > start {
		if err := json.Unmarshal([]byte(cleaned[start:end+1]), &drafts); err == nil {
			return drafts, nil
		}
	}

	return nil, errors.New("invalid JSON array of annotation drafts")
}

// InferDescriptions sends contextPayload to an OpenAI-compatible, Azure, or Anthropic endpoint
// and parses the returned JSON annotation drafts.
// When cfg.Enabled is false, it returns an error immediately without making any HTTP request.
func InferDescriptions(ctx context.Context, cfg ProviderConfig, apiKey string, contextPayload string) ([]AnnotationDraft, error) {
	systemPrompt := "You are a senior database architect. Respond only with the requested JSON array."
	userPrompt := BuildInferencePrompt(contextPayload, cfg.ResponseLanguage)
	content, err := Ask(ctx, cfg, apiKey, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}
	return ParseAnnotationDraftsJSON(content)
}

// Ask sends systemPrompt and userContent to the configured OpenAI-compatible, Azure,
// or Anthropic provider without following HTTP redirects and returns the plain text reply.
func Ask(ctx context.Context, cfg ProviderConfig, apiKey string, systemPrompt string, userContent string) (string, error) {
	if !cfg.Enabled {
		return "", errors.New("ai inference is disabled")
	}
	cleanURL, err := ValidateBaseURL(cfg.BaseURL)
	if err != nil {
		return "", err
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return "", errors.New("ai provider model must not be empty")
	}

	u, _ := url.Parse(cleanURL)
	protocol := detectProtocol(cfg, u)
	endpoint, err := buildChatEndpoint(cleanURL, protocol)
	if err != nil {
		return "", err
	}

	var payloadBytes []byte
	if protocol == "anthropic" {
		payloadBytes, err = json.Marshal(anthropicRequest{
			Model:     model,
			MaxTokens: 4096,
			System:    systemPrompt,
			Messages: []chatMessage{
				{Role: "user", Content: userContent},
			},
		})
	} else {
		var temp *float64
		if !isReasoningModel(model) {
			t := 0.2
			temp = &t
		}
		msgs := make([]chatMessage, 0, 2)
		if strings.TrimSpace(systemPrompt) != "" {
			msgs = append(msgs, chatMessage{Role: "system", Content: systemPrompt})
		}
		msgs = append(msgs, chatMessage{Role: "user", Content: userContent})
		payloadBytes, err = json.Marshal(chatCompletionRequest{
			Model:       model,
			Messages:    msgs,
			Temperature: temp,
		})
	}
	if err != nil {
		return "", fmt.Errorf("marshal chat completion request: %w", err)
	}

	client := newAIHTTPClient(time.Duration(NormalizeTimeoutSeconds(cfg.TimeoutSeconds)) * time.Second)
	respBytes, err := doAIRequestWithRetry(ctx, client, endpoint, protocol, apiKey, payloadBytes)
	if err != nil {
		return "", err
	}

	if protocol == "anthropic" {
		var parsed anthropicResponse
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("decode ai response: %w", err)
		}
		if strings.EqualFold(strings.TrimSpace(parsed.StopReason), "max_tokens") {
			return "", errors.New("ai response was truncated (stop_reason=max_tokens); select fewer items in Context Builder")
		}
		var sb strings.Builder
		for _, block := range parsed.Content {
			if block.Type == "" || block.Type == "text" {
				sb.WriteString(block.Text)
			}
		}
		content := strings.TrimSpace(sb.String())
		if content == "" {
			return "", errors.New("ai response contained no text content")
		}
		return content, nil
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode ai response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("ai response contained no choices")
	}
	if strings.EqualFold(strings.TrimSpace(parsed.Choices[0].FinishReason), "length") {
		return "", errors.New("ai response was truncated (finish_reason=length); select fewer items in Context Builder")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", errors.New("ai response contained no text content")
	}
	return content, nil
}

func doAIRequestWithRetry(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	protocol string,
	apiKey string,
	payloadBytes []byte,
) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
		if err != nil {
			return nil, fmt.Errorf("build ai request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		applyAuthHeaders(req, protocol, apiKey)

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("ai request failed: %s", redactSecret(err.Error(), apiKey))
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read ai response: %w", readErr)
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return respBytes, nil
		}

		transient := resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusBadGateway ||
			resp.StatusCode == http.StatusServiceUnavailable ||
			resp.StatusCode == http.StatusGatewayTimeout
		if attempt == 0 && transient {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryDelay):
				continue
			}
		}

		if msg := extractHTTPMessage(respBytes); msg != "" {
			return nil, fmt.Errorf("ai provider returned HTTP %d: %s", resp.StatusCode, redactSecret(msg, apiKey))
		}
		return nil, fmt.Errorf("ai provider returned HTTP %d", resp.StatusCode)
	}
	return nil, errors.New("ai request failed after retry")
}

type chatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		FinishReason string      `json:"finish_reason"`
		Message      chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type anthropicRequest struct {
	Model     string        `json:"model"`
	MaxTokens int           `json:"max_tokens"`
	System    string        `json:"system,omitempty"`
	Messages  []chatMessage `json:"messages"`
}

type anthropicResponse struct {
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func stripMarkdownCodeFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	start := strings.Index(trimmed, "```")
	if start >= 0 {
		afterOpen := trimmed[start+3:]
		if nl := strings.IndexByte(afterOpen, '\n'); nl >= 0 {
			afterOpen = afterOpen[nl+1:]
		} else {
			afterOpen = strings.TrimPrefix(afterOpen, "json")
			afterOpen = strings.TrimPrefix(afterOpen, "JSON")
		}
		if end := strings.LastIndex(afterOpen, "```"); end >= 0 {
			return strings.TrimSpace(afterOpen[:end])
		}
		return strings.TrimSpace(afterOpen)
	}

	return trimmed
}

// ValidateBaseURL enforces HTTPS for remote endpoints while allowing HTTP only on localhost/loopback.
func ValidateBaseURL(raw string) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(raw), "/")
	if baseURL == "" {
		return "", errors.New("ai provider base_url must not be empty")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "", errors.New("ai provider base_url must be a valid URL")
	}
	if u.User != nil {
		return "", errors.New("ai provider base_url must not embed credentials or userinfo")
	}
	if u.Fragment != "" {
		return "", errors.New("ai provider base_url must not contain URL fragments")
	}
	for param := range u.Query() {
		if param != "api-version" {
			return "", fmt.Errorf("ai provider base_url disallows query parameter %q (only api-version is permitted)", param)
		}
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	switch scheme {
	case "https":
		return baseURL, nil
	case "http":
		if strings.EqualFold(host, "localhost") {
			return baseURL, nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return baseURL, nil
		}
		return "", errors.New("ai provider base_url requires HTTPS for remote endpoints (http is only allowed for localhost or loopback)")
	default:
		return "", fmt.Errorf("ai provider base_url must use https (or http for localhost/loopback), got scheme %q", u.Scheme)
	}
}

func validateBaseURL(raw string) (string, error) {
	return ValidateBaseURL(raw)
}
