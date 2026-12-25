package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ListSavedQueries returns saved read-only queries filtered by optional server, DB, group, tag, favorites, and text.
func (s *Service) ListSavedQueries(
	serverID string,
	databaseID string,
	groupName string,
	tag string,
	onlyFavorites bool,
	search string,
) ([]storage.SavedQueryRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	all, err := s.activeStore().ListSavedQueries(s.baseContext())
	if err != nil {
		return nil, err
	}

	srvF := strings.TrimSpace(serverID)
	dbF := strings.TrimSpace(databaseID)
	grpF := strings.ToLower(strings.TrimSpace(groupName))
	tagF := strings.ToLower(strings.TrimSpace(tag))
	qF := strings.ToLower(strings.TrimSpace(search))

	out := make([]storage.SavedQueryRecord, 0, len(all))
	for _, rec := range all {
		if srvF != "" && rec.ServerID != srvF {
			continue
		}
		if dbF != "" && rec.DatabaseID != dbF {
			continue
		}
		if grpF != "" && strings.ToLower(strings.TrimSpace(rec.GroupName)) != grpF {
			continue
		}
		if onlyFavorites && !rec.IsFavorite {
			continue
		}
		if tagF != "" && !hasTagCI(rec.Tags, tagF) {
			continue
		}
		if qF != "" && !matchesSavedQuerySearch(rec, qF) {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}

// SaveSavedQuery validates that sql_text is strictly read-only for the target server's engine and saves it encrypted.
func (s *Service) SaveSavedQuery(rec storage.SavedQueryRecord) (storage.SavedQueryRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.SavedQueryRecord{}, err
	}
	rec.Title = strings.TrimSpace(rec.Title)
	rec.ServerID = strings.TrimSpace(rec.ServerID)
	rec.SQLText = strings.TrimSpace(rec.SQLText)
	if rec.Title == "" {
		return storage.SavedQueryRecord{}, errors.New("title is required")
	}
	if rec.ServerID == "" {
		return storage.SavedQueryRecord{}, errors.New("server_id is required")
	}
	if rec.SQLText == "" {
		return storage.SavedQueryRecord{}, errors.New("sql_text is required")
	}
	if len(rec.SQLText) > MaxQuerySQLLength {
		return storage.SavedQueryRecord{}, errors.New(msg(s.currentLocale(), "query.sql_too_long", MaxQuerySQLLength))
	}

	ctx := s.baseContext()
	st := s.activeStore()
	srv, err := st.GetServer(ctx, rec.ServerID)
	if err != nil {
		return storage.SavedQueryRecord{}, fmt.Errorf("load server: %w", err)
	}
	if err := scanner.ValidateReadOnlyQueryForEngine(srv.Engine, rec.SQLText); err != nil {
		return storage.SavedQueryRecord{}, blockedQueryError(s.currentLocale(), err)
	}
	if rec.DatabaseName == "" && strings.TrimSpace(rec.DatabaseID) != "" {
		if db, dbErr := st.GetDatabase(ctx, rec.DatabaseID); dbErr == nil {
			rec.DatabaseName = db.Name
		}
	}
	saved, err := st.SaveSavedQuery(ctx, rec)
	if err != nil {
		return storage.SavedQueryRecord{}, err
	}
	s.invalidateLogbookCache()
	return saved, nil
}

// DeleteSavedQuery removes a saved query from local SQLite storage.
func (s *Service) DeleteSavedQuery(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if err := s.activeStore().DeleteSavedQuery(s.baseContext(), strings.TrimSpace(id)); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// ExecuteReadOnlyQuery runs a bounded (default 500, max 10000 rows) read-only SQL query against a registered server.
// Returned row data stays strictly in memory and is never persisted to SQLite, bundles, or AI exports.
func (s *Service) requireAdHocQueryAllowed(srv storage.ServerRecord) error {
	switch srv.LastAuditStatus {
	case storage.AuditNone:
		return errors.New(msg(s.currentLocale(), "query.blocked_unaudited"))
	case storage.AuditAmber:
		// Intentionally ignore ROOverrideAllowed: elevated accounts may scan catalog metadata with opt-in, never ad-hoc SQL.
		return errors.New(msg(s.currentLocale(), "query.blocked_amber"))
	case storage.AuditGreen, storage.AuditRed:
		return nil
	default:
		return errors.New(msg(s.currentLocale(), "query.blocked_unaudited"))
	}
}

func (s *Service) ExecuteReadOnlyQuery(req ExecuteReadOnlyQueryRequest) (scanner.ReadOnlyQueryResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	srvID := strings.TrimSpace(req.ServerID)
	if srvID == "" {
		return scanner.ReadOnlyQueryResult{}, errors.New("server_id is required")
	}
	ctx := s.baseContext()
	srv, err := s.activeStore().GetServer(ctx, srvID)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, fmt.Errorf("load server: %w", err)
	}
	effectiveDB := resolveAdHocTargetDB(srv.Engine, srv.DefaultDB, req.DatabaseName)
	if err := s.checkAdHocPreFlightGates(ctx, "ExecuteReadOnlyQuery", srv, scanner.ServerConfigFromRecord(srv, "", scanner.DefaultAdHocQueryTimeout), effectiveDB); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	if len(req.SQLText) > MaxQuerySQLLength {
		return scanner.ReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.sql_too_long", MaxQuerySQLLength))
	}
	if err := scanner.ValidateReadOnlyQueryForEngine(srv.Engine, req.SQLText); err != nil {
		s.recordAdHocGuardBlocked(ctx, srv, effectiveDB, req.SQLText, err)
		return scanner.ReadOnlyQueryResult{}, blockedQueryError(s.currentLocale(), err)
	}

	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return scanner.ReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.unsupported_engine", string(srv.Engine)))
	}
	exec, ok := eng.(scanner.ReadOnlyQueryExecutor)
	if !ok {
		return scanner.ReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.unsupported_engine", string(srv.Engine)))
	}

	pw, err := s.resolveServerPassword(srv, req.EphemeralPassword)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	cfg := scanner.ServerConfigFromRecord(srv, pw, scanner.DefaultAdHocQueryTimeout)
	if _, err := s.verifyAdHocTargetReadOnlyWithOp(ctx, "ExecuteReadOnlyQuery", srv, cfg, eng, effectiveDB); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}

	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		runID = uuid.NewString()
	}
	runCtx, cancel := context.WithTimeout(ctx, scanner.DefaultAdHocQueryTimeout)
	defer cancel()

	s.mu.Lock()
	if s.activeQueries == nil {
		s.activeQueries = make(map[string]context.CancelFunc)
	}
	s.activeQueries[runID] = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.activeQueries, runID)
		s.mu.Unlock()
	}()

	start := time.Now()
	res, err := exec.ExecuteReadOnlyQuery(runCtx, cfg, effectiveDB, req.SQLText, req.MaxRows)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, errors.New(msg(s.currentLocale(), "query.server_error", scanner.SanitizeSecrets(err.Error())))
	}
	durationMS := res.DurationMS
	if durationMS <= 0 {
		durationMS = time.Since(start).Milliseconds()
	}
	dbLogged := strings.TrimSpace(res.Database)
	if dbLogged == "" {
		dbLogged = effectiveDB
	}
	if err := s.recordAuditEvent(
		ctx,
		"adhoc_query_executed",
		"info",
		srv.ID,
		srv.Name,
		dbLogged,
		fmt.Sprintf("Executed read-only ad-hoc query on %s.%s", srv.Name, dbLogged),
		buildSQLAuditDetails(req.SQLText, map[string]any{
			"row_count":   res.RowCount,
			"duration_ms": durationMS,
			"truncated":   res.Truncated,
		}),
	); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	return res, nil
}

// CancelReadOnlyQuery cancels an in-flight ExecuteReadOnlyQuery call by runID (or all active runs if empty).
func (s *Service) CancelReadOnlyQuery(runID string) error {
	id := strings.TrimSpace(runID)
	s.mu.Lock()
	var cancels []context.CancelFunc
	if id == "" {
		for _, fn := range s.activeQueries {
			if fn != nil {
				cancels = append(cancels, fn)
			}
		}
	} else if fn, ok := s.activeQueries[id]; ok && fn != nil {
		cancels = append(cancels, fn)
	}
	s.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	return nil
}

type savedQueriesEnvelope struct {
	Version string                     `json:"version"`
	Queries []storage.SavedQueryRecord `json:"queries"`
}

// ExportSavedQueriesJSON exports saved query definitions (SQL and metadata only, never row data) as formatted JSON.
func (s *Service) ExportSavedQueriesJSON(ids []string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	ctx := s.baseContext()
	all, err := s.activeStore().ListSavedQueries(ctx)
	if err != nil {
		return "", err
	}
	var redactor *exporter.Redactor
	if s.currentPolicy().EnforceHostRedaction {
		var rErr error
		redactor, rErr = s.buildCatalogRedactor(ctx)
		if rErr != nil {
			return "", fmt.Errorf("cannot build anonymization redactor: %w", rErr)
		}
		for _, q := range all {
			if q.RecommendedAccount != "" {
				redactor.RegisterLogin(scanner.SanitizeSecrets(q.RecommendedAccount))
			}
		}
	}
	cleanText := func(v string) string {
		if v == "" {
			return v
		}
		if redactor != nil {
			return redactor.RedactText(v)
		}
		return scanner.SanitizeSecrets(v)
	}
	cleanLogin := func(v string) string {
		if v == "" {
			return v
		}
		if redactor != nil {
			return redactor.AnonymizeLogin(scanner.SanitizeSecrets(v))
		}
		return scanner.SanitizeSecrets(v)
	}

	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			wanted[trimmed] = struct{}{}
		}
	}
	selected := make([]storage.SavedQueryRecord, 0, len(all))
	for _, q := range all {
		if len(wanted) > 0 {
			if _, ok := wanted[q.ID]; !ok {
				continue
			}
		}
		q.Title = cleanText(q.Title)
		q.Description = cleanText(q.Description)
		q.SQLText = cleanText(q.SQLText)
		q.GroupName = cleanText(q.GroupName)
		q.DatabaseName = cleanText(q.DatabaseName)
		q.RecommendedAccount = cleanLogin(q.RecommendedAccount)
		if len(q.Tags) > 0 {
			tags := make([]string, len(q.Tags))
			for i, tag := range q.Tags {
				tags[i] = cleanText(tag)
			}
			q.Tags = tags
		}
		selected = append(selected, q)
	}
	raw, err := json.MarshalIndent(savedQueriesEnvelope{
		Version: "tejonmap-queries-v1",
		Queries: selected,
	}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal saved queries: %w", err)
	}
	return string(raw), nil
}

// ImportSavedQueriesJSON validates and imports saved read-only queries from JSON.
func (s *Service) ImportSavedQueriesJSON(rawJSON string, defaultServerID string) ([]storage.SavedQueryRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return nil, errors.New("import JSON must not be empty")
	}
	if len(trimmed) > MaxImportQueriesJSONBytes {
		return nil, errors.New(msg(s.currentLocale(), "query.import_too_large", MaxImportQueriesJSONBytes))
	}
	var items []storage.SavedQueryRecord
	var env savedQueriesEnvelope
	if json.Unmarshal([]byte(trimmed), &env) == nil && len(env.Queries) > 0 {
		items = env.Queries
	} else if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse saved queries JSON: %w", err)
	}

	ctx := s.baseContext()
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	srvByID := make(map[string]storage.ServerRecord, len(servers))
	for _, srv := range servers {
		srvByID[srv.ID] = srv
	}

	defSrvID := strings.TrimSpace(defaultServerID)
	prepared := make([]storage.SavedQueryRecord, 0, len(items))
	for i, item := range items {
		item.Title = strings.TrimSpace(item.Title)
		item.SQLText = strings.TrimSpace(item.SQLText)
		if item.Title == "" {
			return nil, fmt.Errorf("query[%d]: title is required", i)
		}
		if item.SQLText == "" {
			return nil, fmt.Errorf("query[%d] (%q): sql_text is required", i, item.Title)
		}
		if len(item.SQLText) > MaxQuerySQLLength {
			return nil, fmt.Errorf("query[%d] (%q): %s", i, item.Title, msg(s.currentLocale(), "query.sql_too_long", MaxQuerySQLLength))
		}
		item.ServerID = strings.TrimSpace(item.ServerID)
		targetSrv, ok := srvByID[item.ServerID]
		if !ok {
			if defSrv, defOK := srvByID[defSrvID]; defOK && defSrvID != "" {
				item.ServerID = defSrvID
				targetSrv = defSrv
			} else {
				return nil, fmt.Errorf("query[%d] (%q): target server %q not found", i, item.Title, item.ServerID)
			}
		}
		if err := scanner.ValidateReadOnlyQueryForEngine(targetSrv.Engine, item.SQLText); err != nil {
			return nil, fmt.Errorf("query[%d] (%q): %w", i, item.Title, blockedQueryError(s.currentLocale(), err))
		}
		if item.DatabaseName == "" && strings.TrimSpace(item.DatabaseID) != "" {
			if db, dbErr := st.GetDatabase(ctx, item.DatabaseID); dbErr == nil {
				item.DatabaseName = db.Name
			}
		}
		// Always regenerate IDs on import so an external file cannot overwrite existing saved queries.
		item.ID = uuid.NewString()
		item.CreatedAt = ""
		prepared = append(prepared, item)
	}
	saved, err := st.SaveSavedQueriesTx(ctx, prepared)
	if err != nil {
		return nil, err
	}
	s.invalidateLogbookCache()
	return saved, nil
}

// SaveTextExportFile prompts for a save destination (or writes targetPath in headless tests) for CSV/JSON/MD exports.
func (s *Service) SaveTextExportFile(defaultFilename, filterName, filterPattern, content string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	defName := strings.TrimSpace(defaultFilename)
	if defName == "" {
		defName = "tejonmap-export.txt"
	}
	fName := strings.TrimSpace(filterName)
	if fName == "" {
		fName = "Export Files"
	}
	fPat := strings.TrimSpace(filterPattern)
	if fPat == "" {
		fPat = "*.*"
	}

	chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
		Title:           msg(s.currentLocale(), "dialog.export_file_title"),
		DefaultFilename: defName,
		Filters:         []runtime.FileFilter{{DisplayName: fName, Pattern: fPat}},
	})
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(chosen)
	if path == "" {
		return "", nil
	}
	path = filepath.Clean(path)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write export file: %w", err)
	}
	return path, nil
}

// SaveBinaryExportFile decodes base64Data (stripping any data URL prefix) and writes binary exports (e.g. PNG).
func (s *Service) SaveBinaryExportFile(defaultFilename, filterName, filterPattern, base64Data string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	payload := strings.TrimSpace(base64Data)
	if idx := strings.Index(payload, ","); idx >= 0 && strings.HasPrefix(strings.ToLower(payload[:idx]), "data:") {
		payload = payload[idx+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", fmt.Errorf("decode binary export: %w", err)
	}
	defName := strings.TrimSpace(defaultFilename)
	if defName == "" {
		defName = "tejonmap-export.bin"
	}
	fName := strings.TrimSpace(filterName)
	if fName == "" {
		fName = "Export Files"
	}
	fPat := strings.TrimSpace(filterPattern)
	if fPat == "" {
		fPat = "*.*"
	}

	chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
		Title:           msg(s.currentLocale(), "dialog.export_file_title"),
		DefaultFilename: defName,
		Filters:         []runtime.FileFilter{{DisplayName: fName, Pattern: fPat}},
	})
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(chosen)
	if path == "" {
		return "", nil
	}
	path = filepath.Clean(path)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", fmt.Errorf("write binary export file: %w", err)
	}
	return path, nil
}

func hasTagCI(tags []string, lowerNeedle string) bool {
	for _, t := range tags {
		if strings.ToLower(strings.TrimSpace(t)) == lowerNeedle {
			return true
		}
	}
	return false
}

func matchesSavedQuerySearch(rec storage.SavedQueryRecord, qLower string) bool {
	if strings.Contains(strings.ToLower(rec.Title), qLower) ||
		strings.Contains(strings.ToLower(rec.Description), qLower) ||
		strings.Contains(strings.ToLower(rec.SQLText), qLower) ||
		strings.Contains(strings.ToLower(rec.DatabaseName), qLower) ||
		strings.Contains(strings.ToLower(rec.GroupName), qLower) ||
		strings.Contains(strings.ToLower(rec.RecommendedAccount), qLower) {
		return true
	}
	for _, t := range rec.Tags {
		if strings.Contains(strings.ToLower(t), qLower) {
			return true
		}
	}
	return false
}
