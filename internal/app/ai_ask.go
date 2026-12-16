package app

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"tejonmap/internal/ai"
	"tejonmap/internal/exporter"
	"tejonmap/internal/rag"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// MaxAIQuestionLength caps user questions passed to AskAIAboutCatalog (in runes).
const MaxAIQuestionLength = 2000

// AskAIRequest asks the configured BYOK AI provider about the catalog or query authoring.
type AskAIRequest struct {
	Question    string                  `json:"question"`
	ServerID    string                  `json:"server_id"`
	DatabaseID  string                  `json:"database_id"`
	Selection   *exporter.ExportRequest `json:"selection,omitempty"`
	RedactHosts bool                    `json:"redact_hosts"`
}

// AskAIUsedEntity identifies one catalog item included in the AI context payload.
type AskAIUsedEntity struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

// AskAIResult contains the AI plain-text answer, included entities, privacy summary, and truncation status.
type AskAIResult struct {
	Answer         string                  `json:"answer"`
	Used           []AskAIUsedEntity       `json:"used"`
	PrivacySummary exporter.PrivacySummary `json:"privacy_summary"`
	TargetHost     string                  `json:"target_host"`
	Truncated      bool                    `json:"truncated"`
}

// AskAIAboutCatalog builds a privacy-sanitized catalog slice (via explicit selection or FTS5 SmartContext),
// enforces payload size caps, and sends one stateless Q&A request to the configured BYOK AI provider.
// Neither questions nor answers are persisted to SQLite or written to logs.
func (s *Service) AskAIAboutCatalog(req AskAIRequest) (AskAIResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return AskAIResult{}, err
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		return AskAIResult{}, errors.New(msg(s.currentLocale(), "ai.question_empty"))
	}
	if utf8.RuneCountInString(question) > MaxAIQuestionLength {
		return AskAIResult{}, errors.New(msg(s.currentLocale(), "ai.question_too_long", MaxAIQuestionLength))
	}

	cfg, err := s.loadAIProviderConfig()
	if err != nil {
		return AskAIResult{}, err
	}
	if !cfg.Enabled {
		return AskAIResult{}, errors.New(msg(s.currentLocale(), "ai.disabled_error"))
	}
	if err := s.enforceRemoteAIPolicy("AskAIAboutCatalog", cfg); err != nil {
		return AskAIResult{}, err
	}
	cfg.ResponseLanguage = s.resolveResponseLanguage(cfg.ResponseLanguage)

	apiKey, err := s.resolveAIKey(cfg, "")
	if err != nil {
		return AskAIResult{}, err
	}
	targetHost := cfg.BaseURL
	if u, parseErr := url.Parse(cfg.BaseURL); parseErr == nil && u.Host != "" {
		targetHost = u.Host
	}

	exportReq := exporter.ExportRequest{
		Format:      exporter.FormatMarkdown,
		RedactHosts: req.RedactHosts || s.currentPolicy().EnforceHostRedaction,
	}
	hasExplicit := req.Selection != nil && (len(req.Selection.ServerIDs) > 0 ||
		len(req.Selection.DatabaseIDs) > 0 ||
		len(req.Selection.ObjectIDs) > 0 ||
		len(req.Selection.RoutineIDs) > 0 ||
		len(req.Selection.LinkIDs) > 0 ||
		len(req.Selection.SavedQueryIDs) > 0)

	var smartHits []rag.SmartContextHit
	if hasExplicit {
		exportReq.ServerIDs = append([]string(nil), req.Selection.ServerIDs...)
		exportReq.DatabaseIDs = append([]string(nil), req.Selection.DatabaseIDs...)
		exportReq.ObjectIDs = append([]string(nil), req.Selection.ObjectIDs...)
		exportReq.RoutineIDs = append([]string(nil), req.Selection.RoutineIDs...)
		exportReq.LinkIDs = append([]string(nil), req.Selection.LinkIDs...)
		exportReq.SavedQueryIDs = append([]string(nil), req.Selection.SavedQueryIDs...)
		exportReq.IncludePermissions = req.Selection.IncludePermissions
	} else {
		smartRes, smartErr := s.SuggestSmartContext(rag.SmartContextRequest{
			Query:               question,
			ServerID:            strings.TrimSpace(req.ServerID),
			DatabaseID:          strings.TrimSpace(req.DatabaseID),
			TokenBudget:         16000,
			IncludeFKNeighbors:  true,
			IncludeRoutines:     true,
			IncludeSavedQueries: true,
		})
		if smartErr != nil {
			return AskAIResult{}, smartErr
		}
		smartHits = smartRes.Items
		exportReq.ObjectIDs = smartRes.ObjectIDs
		exportReq.RoutineIDs = smartRes.RoutineIDs
		exportReq.SavedQueryIDs = smartRes.SavedQueryIDs
		if req.ServerID != "" {
			exportReq.ServerIDs = []string{req.ServerID}
		}
		if req.DatabaseID != "" {
			exportReq.DatabaseIDs = []string{req.DatabaseID}
		}
	}

	ctx := s.baseContext()
	ds, err := s.buildExportDatasetForRequest(ctx, exportReq)
	if err != nil {
		return AskAIResult{}, err
	}
	rendered, err := exporter.Render(exportReq, ds)
	if err != nil {
		return AskAIResult{}, err
	}

	maxTokens := s.maxAIRequestTokens
	if maxTokens <= 0 {
		maxTokens = MaxAIRequestEstimatedTokens
	}
	byteCap := MaxAIPromptBytes
	if maxTokens > 0 && maxTokens*4 < byteCap {
		byteCap = maxTokens * 4
	}
	content := rendered.Content
	truncated := false
	const truncMarker = "\n\n[Context truncated to fit maximum size limit]"
	if len(content) > byteCap {
		keep := byteCap - len(truncMarker)
		if keep < 0 {
			keep = 0
		}
		content = truncateUTF8Bytes(content, keep) + truncMarker
		truncated = true
	}

	var redactor *exporter.Redactor
	if exportReq.RedactHosts {
		redactor = exporter.NewRedactorWithTargets(ds.Servers, ds.Snapshots, ds.AllLinks, ds.CodeReferences)
		redactor.RegisterPrincipals(ds.Principals)
	}
	cleanQuestion := scanner.SanitizeSecrets(question)
	if redactor != nil {
		cleanQuestion = redactor.RedactText(cleanQuestion)
	}

	systemPrompt := buildAskSystemPrompt(ds.Servers, req.ServerID, cfg.ResponseLanguage)
	userContent := "Question:\n" + cleanQuestion + "\n\nCatalog Context:\n" + content

	s.mu.Lock()
	askFn := s.aiAsk
	s.mu.Unlock()
	if askFn == nil {
		askFn = ai.Ask
	}

	answer, err := askFn(ctx, cfg, apiKey, systemPrompt, userContent)
	if err != nil {
		return AskAIResult{}, err
	}

	used := collectAskUsedEntities(exportReq, ds, smartHits, redactor)
	return AskAIResult{
		Answer:         answer,
		Used:           used,
		PrivacySummary: rendered.PrivacySummary,
		TargetHost:     targetHost,
		Truncated:      truncated,
	}, nil
}

func buildAskSystemPrompt(servers []storage.ServerRecord, scopeServerID, responseLang string) string {
	var engines []string
	seenEng := make(map[string]bool)
	for _, srv := range servers {
		if scopeServerID != "" && srv.ID != scopeServerID {
			continue
		}
		e := string(srv.Engine)
		if e != "" && !seenEng[e] {
			seenEng[e] = true
			engines = append(engines, e)
		}
	}
	engineHint := "SQL Server / PostgreSQL"
	if len(engines) > 0 {
		engineHint = strings.Join(engines, ", ")
	}

	var b strings.Builder
	b.WriteString("You are TejonMap's read-only database architecture assistant.\n")
	b.WriteString("Rules:\n")
	b.WriteString("1. Answer strictly from the provided catalog context, human notes, and declared dependencies. Never invent tables, columns, permissions, or business data.\n")
	b.WriteString("2. If the provided context does not contain enough information, explicitly state what is missing.\n")
	b.WriteString("3. If suggesting SQL (target engine: " + engineHint + "), provide AT MOST ONE read-only SELECT (or WITH ... SELECT) statement in a ```sql fenced block. Never propose INSERT, UPDATE, DELETE, MERGE, EXEC, or DDL.\n")
	switch strings.ToLower(strings.TrimSpace(responseLang)) {
	case "es":
		b.WriteString("4. Respond clearly in Spanish.\n")
	case "en":
		b.WriteString("4. Respond clearly in English.\n")
	}
	return b.String()
}

func collectAskUsedEntities(req exporter.ExportRequest, ds exporter.ExportDataset, smartHits []rag.SmartContextHit, redactor *exporter.Redactor) []AskAIUsedEntity {
	if redactor == nil && req.RedactHosts {
		redactor = exporter.NewRedactorWithTargets(ds.Servers, ds.Snapshots, ds.AllLinks, ds.CodeReferences)
		redactor.RegisterPrincipals(ds.Principals)
	}
	scrubLabel := func(s string) string {
		if redactor != nil {
			return redactor.RedactText(s)
		}
		return s
	}

	out := make([]AskAIUsedEntity, 0, len(smartHits)+len(req.ServerIDs)+len(req.DatabaseIDs))
	seen := make(map[string]bool)
	add := func(kind, id, label string) {
		k := kind + "|" + id
		if id == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, AskAIUsedEntity{Kind: kind, ID: id, Label: scrubLabel(label)})
	}

	for _, hit := range smartHits {
		add(hit.Kind, hit.ID, hit.Label)
	}
	for _, srv := range ds.Servers {
		for _, sid := range req.ServerIDs {
			if srv.ID == sid {
				lbl := srv.Name
				if redactor != nil {
					lbl = redactor.AnonymizeHost(srv.Name)
				}
				add("server", srv.ID, lbl)
			}
		}
	}
	for _, db := range ds.Databases {
		for _, did := range req.DatabaseIDs {
			if db.ID == did {
				add("database", db.ID, db.Name)
			}
		}
	}
	for _, obj := range ds.Objects {
		for _, oid := range req.ObjectIDs {
			if obj.ID == oid {
				add("object", obj.ID, storage.QualifiedObjectName(obj.SchemaName, obj.Name))
			}
		}
	}
	for _, rt := range ds.Routines {
		for _, rid := range req.RoutineIDs {
			if rt.ID == rid {
				add("routine", rt.ID, storage.QualifiedObjectName(rt.SchemaName, rt.Name))
			}
		}
	}
	return out
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		if maxBytes <= 0 {
			return ""
		}
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
