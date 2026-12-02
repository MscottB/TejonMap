package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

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
	all, err := s.store.ListSavedQueries(s.baseContext())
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

	ctx := s.baseContext()
	srv, err := s.store.GetServer(ctx, rec.ServerID)
	if err != nil {
		return storage.SavedQueryRecord{}, fmt.Errorf("load server: %w", err)
	}
	if err := scanner.ValidateReadOnlyQueryForEngine(srv.Engine, rec.SQLText); err != nil {
		return storage.SavedQueryRecord{}, fmt.Errorf("%s (%w)", msg(s.currentLocale(), "query.blocked_write"), err)
	}
	if rec.DatabaseName == "" && strings.TrimSpace(rec.DatabaseID) != "" {
		if db, dbErr := s.store.GetDatabase(ctx, rec.DatabaseID); dbErr == nil {
			rec.DatabaseName = db.Name
		}
	}
	return s.store.SaveSavedQuery(ctx, rec)
}

// DeleteSavedQuery removes a saved query from local SQLite storage.
func (s *Service) DeleteSavedQuery(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.store.DeleteSavedQuery(s.baseContext(), strings.TrimSpace(id))
}

// ExecuteReadOnlyQuery runs a bounded (max 500 rows) read-only SQL query against a registered server.
// Returned row data stays strictly in memory and is never persisted to SQLite, bundles, or AI exports.
func (s *Service) ExecuteReadOnlyQuery(req ExecuteReadOnlyQueryRequest) (scanner.ReadOnlyQueryResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	srvID := strings.TrimSpace(req.ServerID)
	if srvID == "" {
		return scanner.ReadOnlyQueryResult{}, errors.New("server_id is required")
	}
	ctx := s.baseContext()
	srv, err := s.store.GetServer(ctx, srvID)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, fmt.Errorf("load server: %w", err)
	}
	if err := scanner.ValidateReadOnlyQueryForEngine(srv.Engine, req.SQLText); err != nil {
		return scanner.ReadOnlyQueryResult{}, fmt.Errorf("%s (%w)", msg(s.currentLocale(), "query.blocked_write"), err)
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
	res, err := exec.ExecuteReadOnlyQuery(ctx, cfg, strings.TrimSpace(req.DatabaseName), req.SQLText, req.MaxRows)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, errors.New(scanner.SanitizeSecrets(err.Error()))
	}
	return res, nil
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
	all, err := s.store.ListSavedQueries(s.baseContext())
	if err != nil {
		return "", err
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
	var items []storage.SavedQueryRecord
	var env savedQueriesEnvelope
	if json.Unmarshal([]byte(trimmed), &env) == nil && len(env.Queries) > 0 {
		items = env.Queries
	} else if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		return nil, fmt.Errorf("parse saved queries JSON: %w", err)
	}

	ctx := s.baseContext()
	servers, err := s.store.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	srvByID := make(map[string]storage.ServerRecord, len(servers))
	for _, srv := range servers {
		srvByID[srv.ID] = srv
	}

	saved := make([]storage.SavedQueryRecord, 0, len(items))
	for i, item := range items {
		if strings.TrimSpace(item.ServerID) == "" {
			item.ServerID = strings.TrimSpace(defaultServerID)
		}
		if _, ok := srvByID[item.ServerID]; !ok {
			if _, defOK := srvByID[defaultServerID]; defOK {
				item.ServerID = defaultServerID
			} else {
				return nil, fmt.Errorf("query[%d] (%q): target server %q not found", i, item.Title, item.ServerID)
			}
		}
		rec, err := s.SaveSavedQuery(item)
		if err != nil {
			return nil, fmt.Errorf("query[%d] (%q): %w", i, item.Title, err)
		}
		saved = append(saved, rec)
	}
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
