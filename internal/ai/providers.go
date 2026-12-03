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
	"sort"
	"strings"
	"time"
)

const (
	defaultAnthropicVersion = "2023-06-01"
	defaultAzureAPIVersion  = "2024-10-21"
	maxListedModels         = 200
)

// ConnectionTestResult summarizes live endpoint connectivity, latency, and model availability checks.
type ConnectionTestResult struct {
	OK              bool     `json:"ok"`
	StatusCode      int      `json:"status_code,omitempty"`
	LatencyMS       int64    `json:"latency_ms"`
	ProviderID      string   `json:"provider_id"`
	Endpoint        string   `json:"endpoint"`
	Model           string   `json:"model"`
	ModelVerified   bool     `json:"model_verified"`
	AvailableModels []string `json:"available_models,omitempty"`
	ErrorCode       string   `json:"error_code,omitempty"`
	Message         string   `json:"message"`
	Hint            string   `json:"hint,omitempty"`
}

func detectProtocol(cfg ProviderConfig, u *url.URL) string {
	pid := strings.ToLower(strings.TrimSpace(cfg.ProviderID))
	host := ""
	if u != nil {
		host = strings.ToLower(u.Hostname())
	}
	if pid == "anthropic" || host == "anthropic.com" || strings.HasSuffix(host, ".anthropic.com") {
		return "anthropic"
	}
	if pid == "azure" || strings.HasSuffix(host, ".openai.azure.com") || strings.HasSuffix(host, ".cognitiveservices.azure.com") {
		return "azure"
	}
	return "openai"
}

func providerRequiresAPIKey(providerID string, u *url.URL) bool {
	if u != nil {
		host := strings.ToLower(u.Hostname())
		if host == "localhost" {
			return false
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return false
		}
	}
	switch strings.ToLower(strings.TrimSpace(providerID)) {
	case "ollama", "lmstudio", "custom", "default", "":
		return false
	default:
		return true
	}
}

func buildChatEndpoint(baseURL, protocol string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "", errors.New("ai provider base_url must be a valid URL")
	}
	p := strings.TrimRight(u.Path, "/")
	switch protocol {
	case "anthropic":
		if p == "" {
			p = "/v1"
		}
		if !strings.HasSuffix(p, "/messages") {
			u.Path = p + "/messages"
		}
	default:
		if !strings.HasSuffix(p, "/chat/completions") {
			u.Path = p + "/chat/completions"
		}
	}
	if protocol == "azure" {
		q := u.Query()
		if strings.TrimSpace(q.Get("api-version")) == "" && strings.Contains(strings.ToLower(u.Path), "/deployments/") {
			q.Set("api-version", defaultAzureAPIVersion)
			u.RawQuery = q.Encode()
		}
	}
	return u.String(), nil
}

func buildModelsEndpoint(baseURL, protocol string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "", errors.New("ai provider base_url must be a valid URL")
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/chat/completions")
	p = strings.TrimSuffix(p, "/messages")
	if protocol == "anthropic" && p == "" {
		p = "/v1"
	}
	if protocol == "azure" {
		q := u.Query()
		if strings.TrimSpace(q.Get("api-version")) == "" {
			q.Set("api-version", defaultAzureAPIVersion)
			u.RawQuery = q.Encode()
		}
	}
	u.Path = p + "/models"
	return u.String(), nil
}

func applyAuthHeaders(req *http.Request, protocol, apiKey string) {
	trimmedKey := strings.TrimSpace(apiKey)
	switch protocol {
	case "anthropic":
		req.Header.Set("anthropic-version", defaultAnthropicVersion)
		if trimmedKey != "" {
			req.Header.Set("x-api-key", trimmedKey)
		}
	case "azure":
		if trimmedKey != "" {
			req.Header.Set("api-key", trimmedKey)
		}
	default:
		if trimmedKey != "" {
			req.Header.Set("Authorization", "Bearer "+trimmedKey)
		}
	}
}

func isReasoningModel(model string) bool {
	norm := strings.ToLower(strings.TrimSpace(model))
	if idx := strings.LastIndex(norm, "/"); idx >= 0 {
		norm = norm[idx+1:]
	}
	return norm == "o1" ||
		strings.HasPrefix(norm, "o1-") ||
		norm == "o3" ||
		strings.HasPrefix(norm, "o3-") ||
		strings.HasPrefix(norm, "o4-") ||
		strings.HasPrefix(norm, "gpt-5")
}

func redactSecret(text, secret string) string {
	trimmed := strings.TrimSpace(secret)
	if trimmed == "" || text == "" {
		return text
	}
	return strings.ReplaceAll(text, trimmed, "[REDACTED]")
}

func classifyHTTPError(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "auth_failed"
	case status == http.StatusNotFound:
		return "not_found"
	case status == http.StatusTooManyRequests:
		return "rate_limited"
	case status >= 500:
		return "server_error"
	default:
		return "bad_response"
	}
}

func classifyTransportError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	return "unreachable"
}

func extractHTTPMessage(body []byte) string {
	var parsed struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		if parsed.Error != nil && strings.TrimSpace(parsed.Error.Message) != "" {
			return strings.TrimSpace(parsed.Error.Message)
		}
		if strings.TrimSpace(parsed.Message) != "" {
			return strings.TrimSpace(parsed.Message)
		}
	}
	return ""
}

func parseModelIDs(body []byte) ([]string, error) {
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode models response: %w", err)
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, len(parsed.Data)+len(parsed.Models))
	addModel := func(raw string) {
		clean := strings.TrimPrefix(strings.TrimSpace(raw), "models/")
		if clean == "" {
			return
		}
		if _, dup := seen[clean]; dup {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	for _, item := range parsed.Data {
		addModel(item.ID)
	}
	for _, item := range parsed.Models {
		if item.ID != "" {
			addModel(item.ID)
		} else {
			addModel(item.Name)
		}
	}
	sort.Strings(out)
	if len(out) > maxListedModels {
		out = out[:maxListedModels]
	}
	return out, nil
}

func listModelsWithProtocol(
	ctx context.Context,
	cfg ProviderConfig,
	apiKey string,
	protocol string,
	timeout time.Duration,
) ([]string, int, string, error) {
	modelsURL, err := buildModelsEndpoint(cfg.BaseURL, protocol)
	if err != nil {
		return nil, 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return nil, 0, modelsURL, fmt.Errorf("build models request: %w", err)
	}
	applyAuthHeaders(req, protocol, apiKey)

	client := newAIHTTPClient(timeout)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, modelsURL, errors.New(redactSecret(err.Error(), apiKey))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, modelsURL, fmt.Errorf("read models response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractHTTPMessage(body)
		if msg != "" {
			return nil, resp.StatusCode, modelsURL, fmt.Errorf("HTTP %d: %s", resp.StatusCode, redactSecret(msg, apiKey))
		}
		return nil, resp.StatusCode, modelsURL, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	models, err := parseModelIDs(body)
	return models, resp.StatusCode, modelsURL, err
}

func probeChatEndpoint(
	ctx context.Context,
	cfg ProviderConfig,
	apiKey string,
	protocol string,
	timeout time.Duration,
) (int, string, error) {
	chatURL, err := buildChatEndpoint(cfg.BaseURL, protocol)
	if err != nil {
		return 0, "", err
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return 0, chatURL, errors.New("ai provider model must not be empty")
	}

	var payloadBytes []byte
	if protocol == "anthropic" {
		payloadBytes, err = json.Marshal(anthropicRequest{
			Model:     model,
			MaxTokens: 1,
			Messages:  []chatMessage{{Role: "user", Content: "OK"}},
		})
	} else {
		reqObj := map[string]any{
			"model":    model,
			"messages": []chatMessage{{Role: "user", Content: "OK"}},
		}
		if isReasoningModel(model) {
			reqObj["max_completion_tokens"] = 1
		} else {
			reqObj["max_tokens"] = 1
		}
		payloadBytes, err = json.Marshal(reqObj)
	}
	if err != nil {
		return 0, chatURL, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return 0, chatURL, fmt.Errorf("build probe request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	applyAuthHeaders(req, protocol, apiKey)

	client := newAIHTTPClient(timeout)
	resp, err := client.Do(req)
	if err != nil {
		return 0, chatURL, errors.New(redactSecret(err.Error(), apiKey))
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := extractHTTPMessage(body)
		if msg != "" {
			return resp.StatusCode, chatURL, fmt.Errorf("HTTP %d: %s", resp.StatusCode, redactSecret(msg, apiKey))
		}
		return resp.StatusCode, chatURL, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, chatURL, nil
}

// ListModels fetches available model IDs from the configured provider's /models endpoint.
func ListModels(ctx context.Context, cfg ProviderConfig, apiKey string) ([]string, error) {
	cleanURL, err := ValidateBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(cleanURL)
	protocol := detectProtocol(cfg, u)
	if providerRequiresAPIKey(cfg.ProviderID, u) && strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("API key is required for this provider")
	}
	cfg.BaseURL = cleanURL
	models, _, _, err := listModelsWithProtocol(ctx, cfg, apiKey, protocol, 20*time.Second)
	return models, err
}

// TestConnection verifies base URL rules, authentication, and optional model readiness.
func TestConnection(ctx context.Context, cfg ProviderConfig, apiKey string) ConnectionTestResult {
	start := time.Now()
	model := strings.TrimSpace(cfg.Model)
	res := ConnectionTestResult{
		ProviderID: strings.TrimSpace(cfg.ProviderID),
		Endpoint:   strings.TrimSpace(cfg.BaseURL),
		Model:      model,
	}

	cleanURL, err := ValidateBaseURL(cfg.BaseURL)
	if err != nil {
		res.ErrorCode = "invalid_url"
		res.Message = err.Error()
		res.LatencyMS = time.Since(start).Milliseconds()
		return res
	}
	cfg.BaseURL = cleanURL
	res.Endpoint = cleanURL

	u, _ := url.Parse(cleanURL)
	protocol := detectProtocol(cfg, u)
	if providerRequiresAPIKey(cfg.ProviderID, u) && strings.TrimSpace(apiKey) == "" {
		res.ErrorCode = "missing_api_key"
		res.Message = "API key required"
		res.LatencyMS = time.Since(start).Milliseconds()
		return res
	}

	probeTimeout := time.Duration(NormalizeTimeoutSeconds(cfg.TimeoutSeconds)) * time.Second
	if probeTimeout > 20*time.Second {
		probeTimeout = 20 * time.Second
	}

	models, status, endpoint, modelsErr := listModelsWithProtocol(ctx, cfg, apiKey, protocol, probeTimeout)
	res.Endpoint = endpoint
	res.StatusCode = status

	if modelsErr == nil {
		res.AvailableModels = models
		if model == "" {
			res.OK = true
			res.ModelVerified = false
			res.Message = "Connected"
			res.LatencyMS = time.Since(start).Milliseconds()
			return res
		}
		normTarget := strings.ToLower(strings.TrimPrefix(model, "models/"))
		for _, m := range models {
			if strings.ToLower(m) == normTarget {
				res.OK = true
				res.ModelVerified = true
				res.Message = "Connected"
				res.LatencyMS = time.Since(start).Milliseconds()
				return res
			}
		}
		// Model not listed (or proxy returns subset): probe chat endpoint to confirm exact model access.
		probeStatus, chatEndpoint, probeErr := probeChatEndpoint(ctx, cfg, apiKey, protocol, probeTimeout)
		if probeErr == nil {
			res.OK = true
			res.StatusCode = probeStatus
			res.Endpoint = chatEndpoint
			res.ModelVerified = true
			res.Message = "Connected"
			res.LatencyMS = time.Since(start).Milliseconds()
			return res
		}
		// Auth succeeded on /models, so report unverified model cleanly unless probe failed with 401/403.
		if probeStatus == http.StatusUnauthorized || probeStatus == http.StatusForbidden {
			res.StatusCode = probeStatus
			res.ErrorCode = "auth_failed"
			res.Message = probeErr.Error()
			res.LatencyMS = time.Since(start).Milliseconds()
			return res
		}
		res.OK = true
		res.ModelVerified = false
		res.Message = "Connected (model unverified)"
		res.LatencyMS = time.Since(start).Milliseconds()
		return res
	}

	// Endpoints like Azure deployments or strict OpenAI proxies often return 404/405 on /models.
	if (status == http.StatusNotFound || status == http.StatusMethodNotAllowed) && model != "" {
		probeStatus, chatEndpoint, probeErr := probeChatEndpoint(ctx, cfg, apiKey, protocol, probeTimeout)
		res.Endpoint = chatEndpoint
		res.StatusCode = probeStatus
		res.LatencyMS = time.Since(start).Milliseconds()
		if probeErr == nil {
			res.OK = true
			res.ModelVerified = true
			res.Message = "Connected"
			return res
		}
		if probeStatus > 0 {
			res.ErrorCode = classifyHTTPError(probeStatus)
		} else {
			res.ErrorCode = classifyTransportError(probeErr)
		}
		res.Message = probeErr.Error()
		return res
	}

	res.LatencyMS = time.Since(start).Milliseconds()
	if status > 0 {
		res.ErrorCode = classifyHTTPError(status)
	} else {
		res.ErrorCode = classifyTransportError(modelsErr)
	}
	res.Message = modelsErr.Error()
	return res
}
