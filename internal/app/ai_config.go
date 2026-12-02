package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"

	"tejonmap/internal/ai"
	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

var knownAIProviderIDs = []string{
	"openai",
	"gemini",
	"anthropic",
	"azure",
	"openrouter",
	"ollama",
	"lmstudio",
	"custom",
}

// GetAIConfig returns saved BYOK AI provider settings without exposing raw stored keys.
func (s *Service) GetAIConfig() (AIConfigView, error) {
	if err := s.requireUnlocked(); err != nil {
		return AIConfigView{}, err
	}
	cfg, err := s.loadAIProviderConfig()
	if err != nil {
		return AIConfigView{}, err
	}

	savedProviders := s.collectSavedKeyProviders(cfg.ProviderID)
	hasKey := false
	for _, pid := range savedProviders {
		if pid == cfg.ProviderID {
			hasKey = true
			break
		}
	}

	return AIConfigView{
		Enabled:           cfg.Enabled,
		ProviderID:        cfg.ProviderID,
		BaseURL:           cfg.BaseURL,
		Model:             cfg.Model,
		TimeoutSeconds:    ai.NormalizeTimeoutSeconds(cfg.TimeoutSeconds),
		ResponseLanguage:  normalizeResponseLanguagePref(cfg.ResponseLanguage),
		HasAPIKey:         hasKey,
		SavedKeyProviders: savedProviders,
	}, nil
}

// SaveAIConfig persists BYOK AI provider settings and stores any supplied API key in the OS keyring.
func (s *Service) SaveAIConfig(cfg ai.ProviderConfig, apiKey string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	cfg = s.normalizeAIConfig(cfg)
	if cfg.Enabled {
		cleanURL, err := ai.ValidateBaseURL(cfg.BaseURL)
		if err != nil {
			return err
		}
		cfg.BaseURL = cleanURL
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.store.SetAppSetting(s.baseContext(), settingAIConfig, string(raw)); err != nil {
		return err
	}
	if trimmedKey := strings.TrimSpace(apiKey); trimmedKey != "" {
		if err := s.vault.SaveAIAPIKey(cfg.ProviderID, trimmedKey); err != nil {
			return fmt.Errorf("save AI API key: %w", err)
		}
	}
	return nil
}

// DeleteAIAPIKey removes a stored BYOK API key for the given provider ID from the OS keyring.
func (s *Service) DeleteAIAPIKey(providerID string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		pid = "default"
	}
	return s.vault.DeleteAIAPIKey(pid)
}

// TestAIConnection runs a live diagnostic probe against a draft or saved AI provider configuration.
func (s *Service) TestAIConnection(cfg ai.ProviderConfig, apiKey string) (ai.ConnectionTestResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ai.ConnectionTestResult{}, err
	}
	cfg = s.normalizeAIConfig(cfg)
	resolvedKey, err := s.resolveAIKey(cfg.ProviderID, apiKey)
	if err != nil {
		return ai.ConnectionTestResult{}, err
	}

	s.mu.Lock()
	testFn := s.aiTest
	s.mu.Unlock()
	if testFn == nil {
		testFn = ai.TestConnection
	}
	res := testFn(s.baseContext(), cfg, resolvedKey)
	s.localizeConnectionResult(&res)
	return res, nil
}

// ListAIModels queries the provider's /models endpoint using either the draft or stored keyring API key.
func (s *Service) ListAIModels(cfg ai.ProviderConfig, apiKey string) ([]string, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	cfg = s.normalizeAIConfig(cfg)
	resolvedKey, err := s.resolveAIKey(cfg.ProviderID, apiKey)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	listFn := s.aiListModels
	s.mu.Unlock()
	if listFn == nil {
		listFn = ai.ListModels
	}
	return listFn(s.baseContext(), cfg, resolvedKey)
}

// InferDescriptionsWithAI invokes the configured AI provider and stores drafts as ai_draft.
func (s *Service) InferDescriptionsWithAI(req exporter.ExportRequest) ([]storage.AnnotationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	cfg, err := s.loadAIProviderConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, errors.New(msg(s.currentLocale(), "ai.disabled_error"))
	}
	cfg.ResponseLanguage = s.resolveResponseLanguage(cfg.ResponseLanguage)

	apiKey, err := s.resolveAIKey(cfg.ProviderID, "")
	if err != nil {
		return nil, err
	}
	res, err := s.PreviewAIContext(req)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	inferFn := s.aiInfer
	s.mu.Unlock()
	if inferFn == nil {
		inferFn = ai.InferDescriptions
	}
	drafts, err := inferFn(s.baseContext(), cfg, apiKey, res.Content)
	if err != nil {
		return nil, err
	}
	return s.saveAnnotationDrafts(drafts)
}

func (s *Service) loadAIProviderConfig() (ai.ProviderConfig, error) {
	raw, ok, err := s.store.GetAppSetting(s.baseContext(), settingAIConfig)
	if err != nil {
		return ai.ProviderConfig{}, err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return ai.ProviderConfig{
			ProviderID:       "default",
			TimeoutSeconds:   ai.NormalizeTimeoutSeconds(0),
			ResponseLanguage: "auto",
		}, nil
	}
	var cfg ai.ProviderConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return ai.ProviderConfig{}, fmt.Errorf("parse ai config: %w", err)
	}
	return s.normalizeAIConfig(cfg), nil
}

func (s *Service) normalizeAIConfig(cfg ai.ProviderConfig) ai.ProviderConfig {
	cfg.ProviderID = strings.TrimSpace(cfg.ProviderID)
	if cfg.ProviderID == "" {
		cfg.ProviderID = "default"
	}
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.Model = strings.TrimSpace(cfg.Model)
	cfg.TimeoutSeconds = ai.NormalizeTimeoutSeconds(cfg.TimeoutSeconds)
	cfg.ResponseLanguage = normalizeResponseLanguagePref(cfg.ResponseLanguage)
	return cfg
}

func normalizeResponseLanguagePref(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "es":
		return "es"
	case "en":
		return "en"
	default:
		return "auto"
	}
}

func (s *Service) resolveResponseLanguage(pref string) string {
	norm := normalizeResponseLanguagePref(pref)
	if norm == "auto" {
		return NormalizeLocale(s.currentLocale())
	}
	return norm
}

func (s *Service) resolveAIKey(providerID, draftKey string) (string, error) {
	if trimmed := strings.TrimSpace(draftKey); trimmed != "" {
		return trimmed, nil
	}
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		return "", nil
	}
	key, err := s.vault.GetAIAPIKey(pid)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", nil
		}
		return "", fmt.Errorf("read AI API key: %w", err)
	}
	return strings.TrimSpace(key), nil
}

func (s *Service) collectSavedKeyProviders(activeID string) []string {
	seen := make(map[string]struct{}, len(knownAIProviderIDs)+1)
	candidates := make([]string, 0, len(knownAIProviderIDs)+1)
	for _, pid := range knownAIProviderIDs {
		seen[pid] = struct{}{}
		candidates = append(candidates, pid)
	}
	if activeID != "" {
		if _, ok := seen[activeID]; !ok {
			candidates = append(candidates, activeID)
		}
	}
	saved := make([]string, 0)
	for _, pid := range candidates {
		if key, err := s.vault.GetAIAPIKey(pid); err == nil && strings.TrimSpace(key) != "" {
			saved = append(saved, pid)
		}
	}
	return saved
}

func (s *Service) localizeConnectionResult(res *ai.ConnectionTestResult) {
	locale := s.currentLocale()
	if res.OK {
		if res.Model != "" && !res.ModelVerified {
			res.Message = msg(locale, "ai.test_ok_unverified_model", res.Model)
			res.Hint = msg(locale, "ai.hint_unverified_model")
		} else {
			res.Message = msg(locale, "ai.test_ok")
			res.Hint = ""
		}
		return
	}

	rawDetail := strings.TrimSpace(res.Message)
	code := strings.TrimSpace(res.ErrorCode)
	switch code {
	case "invalid_url", "missing_api_key", "auth_failed", "not_found", "rate_limited", "timeout", "unreachable", "server_error":
		res.Message = msg(locale, "ai.err_"+code)
		res.Hint = msg(locale, "ai.hint_"+code)
	default:
		res.Message = msg(locale, "ai.err_bad_response")
		res.Hint = msg(locale, "ai.hint_bad_response")
	}
	if rawDetail != "" && code != "invalid_url" && code != "missing_api_key" {
		res.Message = fmt.Sprintf("%s (%s)", res.Message, rawDetail)
	}
}
