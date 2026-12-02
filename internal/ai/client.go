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

const maxResponseBytes = 4 << 20 // 4 MiB

// ProviderConfig configures an optional BYOK OpenAI-compatible AI endpoint
// (including OpenAI, Gemini OpenAI-compatible, Azure OpenAI, or local Ollama).
type ProviderConfig struct {
	Enabled    bool   `json:"enabled"`
	ProviderID string `json:"provider_id"`
	BaseURL    string `json:"base_url"`
	Model      string `json:"model"`
}

// AnnotationDraft represents a single AI-inferred description or rule note
// pending human review before persistence.
type AnnotationDraft struct {
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
}

// BuildManualInferencePrompt builds a copy/paste-ready prompt instructing an LLM
// to infer business meaning and trace conditional/stored-procedure-derived column rules.
func BuildManualInferencePrompt(contextPayload string) string {
	var b strings.Builder
	b.WriteString("You are analyzing database schema metadata and SQL routine definitions.\n")
	b.WriteString("Infer concise, accurate business descriptions and explicitly trace conditional column rules and values derived across columns or tables.\n")
	b.WriteString("Pay special attention to:\n")
	b.WriteString("- CASE WHEN / IF / IIF expressions and computed/default values\n")
	b.WriteString("- Triggers that populate, mutate, or validate columns\n")
	b.WriteString("- Cross-table UPDATE ... SET ... FROM, MERGE, and INSERT ... SELECT derivations inside stored procedures and functions\n")
	b.WriteString("- Status codes, enums, and implicit relationships\n\n")
	b.WriteString("Return ONLY a valid JSON array (no extra prose) where each element has:\n")
	b.WriteString("{\"target_kind\": \"server|database|object|column|routine\", \"target_key\": \"<server_id>/<database>/<schema>.<table> (or <server_id>/<database>/<schema>.<table>.<column> for column, <server_id>/<database>/<schema>.<routine> for routine, <server_id>/<database> for database, <server_id> for server — matching the exact target_key values in the context)\", \"notes\": \"<concise rule or business meaning>\"}\n\n")
	b.WriteString("Schema & Routine Context:\n")
	b.WriteString(strings.TrimSpace(contextPayload))
	b.WriteByte('\n')
	return b.String()
}

// ParseAnnotationDraftsJSON parses a JSON array of AnnotationDraft items,
// stripping optional ```json markdown code fences and validating required fields.
func ParseAnnotationDraftsJSON(raw string) ([]AnnotationDraft, error) {
	cleaned := stripMarkdownCodeFence(raw)
	if cleaned == "" {
		return nil, errors.New("empty annotation drafts JSON")
	}

	var drafts []AnnotationDraft
	if err := json.Unmarshal([]byte(cleaned), &drafts); err != nil {
		return nil, fmt.Errorf("parse annotation drafts JSON: %w", err)
	}

	for i := range drafts {
		drafts[i].TargetKind = strings.TrimSpace(drafts[i].TargetKind)
		drafts[i].TargetKey = strings.TrimSpace(drafts[i].TargetKey)
		drafts[i].Notes = strings.TrimSpace(drafts[i].Notes)

		if drafts[i].TargetKind == "" {
			return nil, fmt.Errorf("draft[%d]: target_kind must not be empty", i)
		}
		if drafts[i].TargetKey == "" {
			return nil, fmt.Errorf("draft[%d]: target_key must not be empty", i)
		}
		if drafts[i].Notes == "" {
			return nil, fmt.Errorf("draft[%d]: notes must not be empty", i)
		}
	}
	return drafts, nil
}

// InferDescriptions sends contextPayload to an OpenAI-compatible /chat/completions
// endpoint and parses the returned JSON annotation drafts.
// When cfg.Enabled is false, it returns an error immediately without making any HTTP request.
func InferDescriptions(ctx context.Context, cfg ProviderConfig, apiKey string, contextPayload string) ([]AnnotationDraft, error) {
	if !cfg.Enabled {
		return nil, errors.New("ai inference is disabled")
	}
	baseURL, err := validateBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, errors.New("ai provider model must not be empty")
	}

	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}

	reqBody := chatCompletionRequest{
		Model: model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: "You are a senior database architect. Respond only with the requested JSON array.",
			},
			{
				Role:    "user",
				Content: BuildManualInferencePrompt(contextPayload),
			},
		},
		Temperature: 0.2,
	}
	payloadBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal chat completion request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("build ai request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if trimmedKey := strings.TrimSpace(apiKey); trimmedKey != "" {
		req.Header.Set("Authorization", "Bearer "+trimmedKey)
	}

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ai request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read ai response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp chatCompletionResponse
		if json.Unmarshal(respBytes, &errResp) == nil && errResp.Error != nil && errResp.Error.Message != "" {
			return nil, fmt.Errorf("ai provider returned HTTP %d: %s", resp.StatusCode, errResp.Error.Message)
		}
		return nil, fmt.Errorf("ai provider returned HTTP %d", resp.StatusCode)
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("decode ai response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return nil, errors.New("ai response contained no choices")
	}

	return ParseAnnotationDraftsJSON(parsed.Choices[0].Message.Content)
}

type chatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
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

func validateBaseURL(raw string) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(raw), "/")
	if baseURL == "" {
		return "", errors.New("ai provider base_url must not be empty")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "", errors.New("ai provider base_url must be a valid URL")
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
