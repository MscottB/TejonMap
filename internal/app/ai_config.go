package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"

	"github.com/zalando/go-keyring"

	"tejonmap/internal/ai"
	"tejonmap/internal/exporter"
	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	MaxAIRequestEstimatedTokens = 120_000
	MaxAIPromptBytes            = 480 * 1024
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

	bindings, err := s.loadAIKeyBoundURLs()
	if err != nil {
		return AIConfigView{}, err
	}
	rawSavedProviders := s.collectSavedKeyProviders(cfg.ProviderID)
	savedProviders := make([]string, 0, len(rawSavedProviders))
	hasKey := false
	for _, pid := range rawSavedProviders {
		if pid == cfg.ProviderID {
			if !isAIKeyBoundToURL(bindings, pid, cfg.BaseURL) {
				continue
			}
			hasKey = true
		}
		savedProviders = append(savedProviders, pid)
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
		if strings.TrimSpace(cfg.BaseURL) != "" {
			if err := s.enforceRemoteAIPolicy("SaveAIConfig", cfg); err != nil {
				return err
			}
		}
		cleanURL, err := ai.ValidateBaseURL(cfg.BaseURL)
		if err != nil {
			return err
		}
		cfg.BaseURL = cleanURL
	}

	prevCfg, prevErr := s.loadAIProviderConfig()
	bindings, err := s.loadAIKeyBoundURLs()
	if err != nil {
		return err
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.rootStore.SetAppSetting(s.baseContext(), settingAIConfig, string(raw)); err != nil {
		return err
	}
	if trimmedKey := strings.TrimSpace(apiKey); trimmedKey != "" {
		if err := s.vault.SaveAIAPIKey(cfg.ProviderID, trimmedKey); err != nil {
			return fmt.Errorf("save AI API key: %w", err)
		}
		bindings[cfg.ProviderID] = normalizeURLForKeyMatch(cfg.BaseURL)
		if err := s.saveAIKeyBoundURLs(bindings); err != nil {
			return err
		}
	} else if existingKey, keyErr := s.vault.GetAIAPIKey(cfg.ProviderID); keyErr == nil && strings.TrimSpace(existingKey) != "" {
		if _, hasBinding := bindings[cfg.ProviderID]; !hasBinding {
			if prevErr == nil && strings.EqualFold(strings.TrimSpace(prevCfg.ProviderID), cfg.ProviderID) {
				bindings[cfg.ProviderID] = normalizeURLForKeyMatch(prevCfg.BaseURL)
			} else if strings.TrimSpace(cfg.BaseURL) != "" {
				// Bind legacy unbound keys for a newly selected provider to its current URL
				// instead of "" (which would make the key permanently unusable).
				bindings[cfg.ProviderID] = normalizeURLForKeyMatch(cfg.BaseURL)
			} else {
				bindings[cfg.ProviderID] = ""
			}
			if err := s.saveAIKeyBoundURLs(bindings); err != nil {
				return err
			}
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
	if err := s.vault.DeleteAIAPIKey(pid); err != nil {
		return err
	}
	if bindings, err := s.loadAIKeyBoundURLs(); err == nil {
		if _, exists := bindings[pid]; exists {
			delete(bindings, pid)
			_ = s.saveAIKeyBoundURLs(bindings)
		}
	}
	return nil
}

// TestAIConnection runs a live diagnostic probe against a draft or saved AI provider configuration.
func (s *Service) TestAIConnection(cfg ai.ProviderConfig, apiKey string) (ai.ConnectionTestResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ai.ConnectionTestResult{}, err
	}
	cfg = s.normalizeAIConfig(cfg)
	if err := s.enforceRemoteAIPolicy("TestAIConnection", cfg); err != nil {
		return ai.ConnectionTestResult{}, err
	}
	resolvedKey, err := s.resolveAIKey(cfg, apiKey)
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
	if err := s.enforceRemoteAIPolicy("ListAIModels", cfg); err != nil {
		return nil, err
	}
	resolvedKey, err := s.resolveAIKey(cfg, apiKey)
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

// InferDescriptionsWithAI invokes the configured AI provider and stores validated drafts as ai_draft.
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
	if err := s.enforceRemoteAIPolicy("InferDescriptionsWithAI", cfg); err != nil {
		return nil, err
	}
	if s.currentPolicy().EnforceHostRedaction {
		req.RedactHosts = true
	}
	req.OmitTargetKeys = false
	cfg.ResponseLanguage = s.resolveResponseLanguage(cfg.ResponseLanguage)

	apiKey, err := s.resolveAIKey(cfg, "")
	if err != nil {
		return nil, err
	}
	ds, err := s.buildExportDatasetForRequest(s.baseContext(), req)
	if err != nil {
		return nil, err
	}
	res, err := exporter.Render(req, ds)
	if err != nil {
		return nil, err
	}
	maxTokens := s.maxAIRequestTokens
	if maxTokens <= 0 {
		maxTokens = MaxAIRequestEstimatedTokens
	}
	if res.EstimatedTokens > maxTokens || len(res.Content) > MaxAIPromptBytes {
		return nil, errors.New(msg(s.currentLocale(), "ai.context_too_large", res.EstimatedTokens))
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
	validDrafts, skipped := filterDraftsToExportedKeys(drafts, ds, req)
	if skipped > 0 {
		log.Printf("ai: skipped %d annotation draft(s) whose target_key or target_kind was outside exported selection", skipped)
	}
	if len(validDrafts) == 0 {
		return []storage.AnnotationRecord{}, nil
	}
	return s.saveAnnotationDrafts(validDrafts)
}

func collectExportedAnnotationKeys(ds exporter.ExportDataset, req exporter.ExportRequest) map[string]struct{} {
	keys := make(map[string]struct{})
	srvFilter := toSet(req.ServerIDs)
	dbFilter := toSet(req.DatabaseIDs)
	objFilter := toSet(req.ObjectIDs)
	rtFilter := toSet(req.RoutineIDs)

	for _, srv := range ds.Servers {
		if len(srvFilter) > 0 {
			if _, ok := srvFilter[srv.ID]; !ok {
				continue
			}
		}
		keys[srv.ID] = struct{}{}
	}
	dbPrefixByID := make(map[string]string, len(ds.Databases))
	for _, db := range ds.Databases {
		if len(srvFilter) > 0 {
			if _, ok := srvFilter[db.ServerID]; !ok {
				continue
			}
		}
		if len(dbFilter) > 0 {
			if _, ok := dbFilter[db.ID]; !ok {
				continue
			}
		}
		dbPrefix := db.ServerID + "/" + db.Name
		dbPrefixByID[db.ID] = dbPrefix
		keys[db.ServerID] = struct{}{}
		keys[dbPrefix] = struct{}{}
	}
	objKeyByID := make(map[string]string, len(ds.Objects))
	for _, obj := range ds.Objects {
		dbPrefix, dbOK := dbPrefixByID[obj.DatabaseID]
		if !dbOK {
			continue
		}
		if len(objFilter) > 0 {
			if _, ok := objFilter[obj.ID]; !ok {
				continue
			}
		}
		qual := obj.Name
		if obj.SchemaName != "" {
			qual = obj.SchemaName + "." + obj.Name
		}
		key := dbPrefix + "/" + qual
		objKeyByID[obj.ID] = key
		keys[key] = struct{}{}
	}
	for _, col := range ds.Columns {
		objKey, ok := objKeyByID[col.ObjectID]
		if !ok {
			continue
		}
		keys[objKey+"."+col.Name] = struct{}{}
	}
	for _, rt := range ds.Routines {
		dbPrefix, dbOK := dbPrefixByID[rt.DatabaseID]
		if !dbOK {
			continue
		}
		if len(rtFilter) > 0 {
			if _, ok := rtFilter[rt.ID]; !ok {
				continue
			}
		}
		qual := rt.Name
		if rt.SchemaName != "" {
			qual = rt.SchemaName + "." + rt.Name
		}
		keys[dbPrefix+"/"+qual] = struct{}{}
	}
	return keys
}

func toSet(ids []string) map[string]struct{} {
	if len(ids) == 0 {
		return nil
	}
	m := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if t := strings.TrimSpace(id); t != "" {
			m[t] = struct{}{}
		}
	}
	return m
}

func filterDraftsToExportedKeys(drafts []ai.AnnotationDraft, ds exporter.ExportDataset, req exporter.ExportRequest) ([]ai.AnnotationDraft, int) {
	allowedKeys := collectExportedAnnotationKeys(ds, req)
	valid := make([]ai.AnnotationDraft, 0, len(drafts))
	skipped := 0
	for _, d := range drafts {
		kind := strings.ToLower(strings.TrimSpace(d.TargetKind))
		key := strings.TrimSpace(d.TargetKey)
		notes := strings.TrimSpace(d.Notes)
		switch kind {
		case "server", "database", "object", "column", "routine":
		default:
			skipped++
			continue
		}
		if key == "" || notes == "" {
			skipped++
			continue
		}
		if _, ok := allowedKeys[key]; !ok {
			skipped++
			continue
		}
		valid = append(valid, ai.AnnotationDraft{
			TargetKind: kind,
			TargetKey:  key,
			Notes:      notes,
		})
	}
	return valid, skipped
}

func (s *Service) loadAIProviderConfig() (ai.ProviderConfig, error) {
	raw, ok, err := s.rootStore.GetAppSetting(s.baseContext(), settingAIConfig)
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

func normalizeURLForKeyMatch(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return strings.TrimRight(strings.ToLower(trimmed), "/")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

func (s *Service) resolveAIKey(cfg ai.ProviderConfig, draftKey string) (string, error) {
	if trimmed := strings.TrimSpace(draftKey); trimmed != "" {
		return trimmed, nil
	}
	pid := strings.TrimSpace(cfg.ProviderID)
	if pid == "" {
		return "", nil
	}
	saved, err := s.loadAIProviderConfig()
	if err != nil {
		return "", err
	}
	// Never send a stored API key to a different provider or modified BaseURL.
	if !strings.EqualFold(strings.TrimSpace(saved.ProviderID), pid) ||
		normalizeURLForKeyMatch(saved.BaseURL) != normalizeURLForKeyMatch(cfg.BaseURL) {
		return "", nil
	}
	bindings, err := s.loadAIKeyBoundURLs()
	if err != nil {
		return "", err
	}
	if !isAIKeyBoundToURL(bindings, pid, cfg.BaseURL) {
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

func (s *Service) loadAIKeyBoundURLs() (map[string]string, error) {
	raw, ok, err := s.rootStore.GetAppSetting(s.baseContext(), settingAIKeyBoundURLs)
	if err != nil {
		return nil, err
	}
	bindings := make(map[string]string)
	if !ok || strings.TrimSpace(raw) == "" {
		return bindings, nil
	}
	if err := json.Unmarshal([]byte(raw), &bindings); err != nil {
		return nil, fmt.Errorf("parse ai key bound urls: %w", err)
	}
	return bindings, nil
}

func (s *Service) saveAIKeyBoundURLs(bindings map[string]string) error {
	raw, err := json.Marshal(bindings)
	if err != nil {
		return err
	}
	return s.rootStore.SetAppSetting(s.baseContext(), settingAIKeyBoundURLs, string(raw))
}

func isAIKeyBoundToURL(bindings map[string]string, providerID, rawURL string) bool {
	boundURL, ok := bindings[providerID]
	if !ok {
		return true
	}
	if strings.TrimSpace(boundURL) == "" {
		return false
	}
	return normalizeURLForKeyMatch(boundURL) == normalizeURLForKeyMatch(rawURL)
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

func (s *Service) enforceRemoteAIPolicy(operation string, cfg ai.ProviderConfig) error {
	if !s.currentPolicy().DisableRemoteAI {
		return nil
	}
	if policy.IsLoopbackURL(cfg.BaseURL) {
		return nil
	}
	s.recordPolicyBlockedAction(
		s.baseContext(),
		operation,
		"",
		"",
		"",
		"disable_remote_ai",
		"remote AI endpoint blocked by enterprise policy",
		map[string]any{
			"operation":   operation,
			"provider_id": cfg.ProviderID,
			"base_url":    sanitizeURLForAudit(cfg.BaseURL),
		},
	)
	return errors.New(msg(s.currentLocale(), "policy.remote_ai_disabled"))
}

func sanitizeURLForAudit(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return scanner.SanitizeSecrets(trimmed)
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return scanner.SanitizeSecrets(u.String())
}
