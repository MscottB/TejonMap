package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tejonmap/internal/bundle"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

const (
	// DefaultWorkspaceID identifies the primary local SQLite catalog workspace.
	DefaultWorkspaceID        = "default"
	settingWorkspacesRegistry = "workspaces_registry"
	settingActiveWorkspaceID  = "active_workspace_id"
	maxWorkspaceNameRunes     = 80
)

var validWorkspaceIDRe = regexp.MustCompile(`^ws-[0-9a-f-]+$`)

type workspaceRegistryEntry struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	SourceAuthor     string `json:"source_author,omitempty"`
	SourceExportedAt string `json:"source_exported_at,omitempty"`
	ImportedAt       string `json:"imported_at"`
	SourceFileName   string `json:"source_file_name,omitempty"`
	ContentSHA256    string `json:"content_sha256,omitempty"`
	ServerCount      int    `json:"server_count"`
	AnnotationCount  int    `json:"annotation_count"`
}

func (s *Service) activeStore() *storage.Store {
	s.storeMu.RLock()
	defer s.storeMu.RUnlock()
	if s.activeWSStore != nil {
		return s.activeWSStore
	}
	return s.rootStore
}

func (s *Service) activeWorkspaceID() string {
	s.storeMu.RLock()
	defer s.storeMu.RUnlock()
	if s.activeWSID == "" {
		return DefaultWorkspaceID
	}
	return s.activeWSID
}

func (s *Service) serverPasswordKeyForWS(wsID, serverID string) string {
	trimmed := strings.TrimSpace(serverID)
	if trimmed == "" {
		return ""
	}
	if wsID == "" || wsID == DefaultWorkspaceID {
		return trimmed
	}
	return wsID + ":" + trimmed
}

func (s *Service) serverPasswordKey(serverID string) string {
	return s.serverPasswordKeyForWS(s.activeWorkspaceID(), serverID)
}

func (s *Service) initActiveWorkspace() {
	if s.rootStore == nil || s.vault == nil {
		return
	}
	ctx := context.Background()
	rawID, ok, err := s.rootStore.GetAppSetting(ctx, settingActiveWorkspaceID)
	if err != nil || !ok {
		return
	}
	wsID := strings.TrimSpace(rawID)
	if wsID == "" || wsID == DefaultWorkspaceID {
		return
	}
	if !validWorkspaceIDRe.MatchString(wsID) {
		_ = s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, DefaultWorkspaceID)
		return
	}
	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil || !hasWorkspaceEntry(entries, wsID) {
		_ = s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, DefaultWorkspaceID)
		return
	}
	wsPath, err := s.workspaceDBPath(wsID)
	if err != nil {
		_ = s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, DefaultWorkspaceID)
		return
	}
	if _, statErr := os.Stat(wsPath); statErr != nil {
		_ = s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, DefaultWorkspaceID)
		return
	}
	wsStore, err := storage.Open(wsPath, s.vault)
	if err != nil {
		log.Printf("app: open persisted workspace %s failed, falling back to default: %s", wsID, scanner.SanitizeSecrets(err.Error()))
		_ = s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, DefaultWorkspaceID)
		return
	}
	if err := wsStore.MarkInterruptedScanRuns(ctx); err != nil {
		log.Printf("app: mark interrupted scan runs on workspace %s: %s", wsID, scanner.SanitizeSecrets(err.Error()))
	}
	s.storeMu.Lock()
	s.activeWSID = wsID
	s.activeWSStore = wsStore
	s.storeMu.Unlock()
}

func (s *Service) activeWorkspaceMetaLocked(ctx context.Context) (id, name string) {
	wsID := s.activeWorkspaceID()
	defaultName := msg(s.currentLocale(), "workspace.default_name")
	if wsID == DefaultWorkspaceID || s.rootStore == nil {
		return DefaultWorkspaceID, defaultName
	}
	entries, err := s.loadWorkspaceRegistry(ctx)
	if err == nil {
		for _, e := range entries {
			if e.ID == wsID {
				return wsID, e.Name
			}
		}
	}
	return wsID, wsID
}

func (s *Service) checkWorkspaceBusy() error {
	s.mu.Lock()
	busy := s.rotationInProgress || len(s.activeScans) > 0 || len(s.activeQueries) > 0 || len(s.activeQueryExports) > 0
	s.mu.Unlock()
	if busy {
		return errors.New(msg(s.currentLocale(), "workspace.busy_switch"))
	}
	return nil
}

func (s *Service) workspacesDir() (string, error) {
	if s.vault == nil {
		return "", errors.New("vault is not initialized")
	}
	appDir := strings.TrimSpace(s.vault.AppDir())
	if appDir == "" {
		return "", errors.New("vault directory is not initialized")
	}
	dir := filepath.Join(appDir, "workspaces")
	if err := secrets.EnsureRestrictedDir(dir); err != nil {
		return "", fmt.Errorf("prepare workspaces directory: %w", err)
	}
	return dir, nil
}

func (s *Service) workspaceDBPath(wsID string) (string, error) {
	if !validWorkspaceIDRe.MatchString(wsID) {
		return "", fmt.Errorf("invalid workspace id %q", wsID)
	}
	dir, err := s.workspacesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, wsID+".db"), nil
}

func cleanupWorkspaceFiles(dbPath string) {
	if strings.TrimSpace(dbPath) == "" {
		return
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}
	for _, pattern := range []string{dbPath + ".pre-migrate-*.bak", dbPath + ".pre-migrate-*.bak.tmp"} {
		if matches, err := filepath.Glob(pattern); err == nil {
			for _, m := range matches {
				_ = os.Remove(m)
			}
		}
	}
}

func (s *Service) loadWorkspaceRegistry(ctx context.Context) ([]workspaceRegistryEntry, error) {
	if s.rootStore == nil {
		return nil, nil
	}
	raw, ok, err := s.rootStore.GetAppSetting(ctx, settingWorkspacesRegistry)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	var entries []workspaceRegistryEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil, fmt.Errorf("parse workspace registry: %w", err)
	}
	return entries, nil
}

func (s *Service) saveWorkspaceRegistry(ctx context.Context, entries []workspaceRegistryEntry) error {
	if s.rootStore == nil {
		return nil
	}
	if entries == nil {
		entries = []workspaceRegistryEntry{}
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("marshal workspace registry: %w", err)
	}
	return s.rootStore.SetAppSetting(ctx, settingWorkspacesRegistry, string(raw))
}

func hasWorkspaceEntry(entries []workspaceRegistryEntry, id string) bool {
	for _, e := range entries {
		if e.ID == id {
			return true
		}
	}
	return false
}

func (s *Service) countStoreEntities(ctx context.Context, st *storage.Store) (serversCount, annsCount int) {
	if st == nil || !s.vault.IsUnlocked() {
		return 0, 0
	}
	if srvs, err := st.ListServers(ctx); err == nil {
		serversCount = len(srvs)
	}
	if anns, err := st.ListAnnotations(ctx, "", ""); err == nil {
		annsCount = len(anns)
	}
	return serversCount, annsCount
}

func (s *Service) refreshActiveWorkspaceCounts(ctx context.Context) {
	wsID := s.activeWorkspaceID()
	if wsID == DefaultWorkspaceID || s.rootStore == nil {
		return
	}
	srvCount, annCount := s.countStoreEntities(ctx, s.activeStore())
	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil {
		return
	}
	changed := false
	for i := range entries {
		if entries[i].ID == wsID {
			if entries[i].ServerCount != srvCount || entries[i].AnnotationCount != annCount {
				entries[i].ServerCount = srvCount
				entries[i].AnnotationCount = annCount
				changed = true
			}
			break
		}
	}
	if changed {
		_ = s.saveWorkspaceRegistry(ctx, entries)
	}
}

// ListWorkspaces returns the primary local workspace followed by all isolated imported .tejonmap workspaces.
func (s *Service) ListWorkspaces() ([]WorkspaceInfo, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	activeID := s.activeWorkspaceID()
	defSrvs, defAnns := s.countStoreEntities(ctx, s.rootStore)
	out := []WorkspaceInfo{
		{
			ID:              DefaultWorkspaceID,
			Name:            msg(s.currentLocale(), "workspace.default_name"),
			IsDefault:       true,
			IsActive:        activeID == DefaultWorkspaceID,
			ServerCount:     defSrvs,
			AnnotationCount: defAnns,
		},
	}

	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil {
		return nil, err
	}
	// Sort imported workspaces newest first.
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].ImportedAt != entries[j].ImportedAt {
			return entries[i].ImportedAt > entries[j].ImportedAt
		}
		return entries[i].Name < entries[j].Name
	})

	for _, e := range entries {
		srvCount, annCount := e.ServerCount, e.AnnotationCount
		if e.ID == activeID {
			srvCount, annCount = s.countStoreEntities(ctx, s.activeStore())
		}
		out = append(out, WorkspaceInfo{
			ID:               e.ID,
			Name:             e.Name,
			IsDefault:        false,
			IsActive:         e.ID == activeID,
			SourceAuthor:     e.SourceAuthor,
			SourceExportedAt: e.SourceExportedAt,
			ImportedAt:       e.ImportedAt,
			SourceFileName:   e.SourceFileName,
			ContentSHA256:    e.ContentSHA256,
			ServerCount:      srvCount,
			AnnotationCount:  annCount,
		})
	}
	return out, nil
}

// SwitchWorkspace activates either "default" or an isolated imported workspace by ID.
func (s *Service) SwitchWorkspace(workspaceID string) (WorkspaceInfo, error) {
	if err := s.requireUnlocked(); err != nil {
		return WorkspaceInfo{}, err
	}
	if err := s.checkWorkspaceBusy(); err != nil {
		return WorkspaceInfo{}, err
	}
	targetID := strings.TrimSpace(workspaceID)
	if targetID == "" {
		targetID = DefaultWorkspaceID
	}
	ctx := s.baseContext()
	if s.activeWorkspaceID() == targetID {
		return s.findWorkspaceInfo(ctx, targetID)
	}

	s.refreshActiveWorkspaceCounts(ctx)

	var nextStore *storage.Store
	if targetID != DefaultWorkspaceID {
		if !validWorkspaceIDRe.MatchString(targetID) {
			return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.not_found"))
		}
		entries, err := s.loadWorkspaceRegistry(ctx)
		if err != nil {
			return WorkspaceInfo{}, err
		}
		if !hasWorkspaceEntry(entries, targetID) {
			return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.not_found"))
		}
		wsPath, err := s.workspaceDBPath(targetID)
		if err != nil {
			return WorkspaceInfo{}, err
		}
		if _, err := os.Stat(wsPath); err != nil {
			return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.not_found"))
		}
		opened, err := storage.Open(wsPath, s.vault)
		if err != nil {
			return WorkspaceInfo{}, fmt.Errorf("open workspace %s: %w", targetID, err)
		}
		_ = opened.MarkInterruptedScanRuns(ctx)
		nextStore = opened
	}

	s.clearLogbookCache()
	s.clearReportCache()
	var prevWSStore *storage.Store
	s.storeMu.Lock()
	prevWSStore = s.activeWSStore
	if targetID == DefaultWorkspaceID {
		s.activeWSID = DefaultWorkspaceID
		s.activeWSStore = nil
	} else {
		s.activeWSID = targetID
		s.activeWSStore = nextStore
	}
	s.storeMu.Unlock()
	s.clearLogbookCache()
	s.clearReportCache()
	s.invalidateAdHocAuditCache("")

	if prevWSStore != nil && prevWSStore != s.rootStore {
		_ = prevWSStore.Close()
	}
	if s.rootStore != nil {
		if err := s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, targetID); err != nil {
			return WorkspaceInfo{}, err
		}
	}
	return s.findWorkspaceInfo(ctx, targetID)
}

func (s *Service) findWorkspaceInfo(ctx context.Context, workspaceID string) (WorkspaceInfo, error) {
	list, err := s.ListWorkspaces()
	if err != nil {
		return WorkspaceInfo{}, err
	}
	for _, ws := range list {
		if ws.ID == workspaceID {
			return ws, nil
		}
	}
	return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.not_found"))
}

// RenameWorkspace updates the display name of an isolated imported workspace.
func (s *Service) RenameWorkspace(workspaceID string, newName string) (WorkspaceInfo, error) {
	if err := s.requireUnlocked(); err != nil {
		return WorkspaceInfo{}, err
	}
	targetID := strings.TrimSpace(workspaceID)
	if targetID == "" || targetID == DefaultWorkspaceID {
		return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.cannot_rename_default"))
	}
	cleanName := strings.TrimSpace(newName)
	if cleanName == "" {
		return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.name_required"))
	}
	if utf8.RuneCountInString(cleanName) > maxWorkspaceNameRunes {
		return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.name_too_long"))
	}

	ctx := s.baseContext()
	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	found := false
	for i := range entries {
		if entries[i].ID == targetID {
			entries[i].Name = cleanName
			found = true
			break
		}
	}
	if !found {
		return WorkspaceInfo{}, errors.New(msg(s.currentLocale(), "workspace.not_found"))
	}
	if err := s.saveWorkspaceRegistry(ctx, entries); err != nil {
		return WorkspaceInfo{}, err
	}
	return s.findWorkspaceInfo(ctx, targetID)
}

// DeleteWorkspace removes an isolated imported workspace, clears its namespaced keyring entries,
// and deletes its SQLite database files (switching back to default first if currently active).
func (s *Service) DeleteWorkspace(workspaceID string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	targetID := strings.TrimSpace(workspaceID)
	if targetID == "" || targetID == DefaultWorkspaceID {
		return errors.New(msg(s.currentLocale(), "workspace.cannot_delete_default"))
	}
	if err := s.checkWorkspaceBusy(); err != nil {
		return err
	}

	ctx := s.baseContext()
	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil {
		return err
	}
	if !hasWorkspaceEntry(entries, targetID) {
		return errors.New(msg(s.currentLocale(), "workspace.not_found"))
	}
	wsPath, err := s.workspaceDBPath(targetID)
	if err != nil {
		return err
	}

	// Collect server IDs before closing/removing the DB so any workspace-scoped keyring entries are scrubbed.
	var srvIDs []string
	if s.activeWorkspaceID() == targetID {
		if srvs, listErr := s.activeStore().ListServers(ctx); listErr == nil {
			for _, srv := range srvs {
				srvIDs = append(srvIDs, srv.ID)
			}
		}
		if _, err := s.SwitchWorkspace(DefaultWorkspaceID); err != nil {
			return err
		}
	} else if _, statErr := os.Stat(wsPath); statErr == nil {
		if tmpStore, openErr := storage.Open(wsPath, s.vault); openErr == nil {
			if srvs, listErr := tmpStore.ListServers(ctx); listErr == nil {
				for _, srv := range srvs {
					srvIDs = append(srvIDs, srv.ID)
				}
			}
			_ = tmpStore.Close()
		}
	}

	for _, srvID := range srvIDs {
		_ = s.vault.DeleteServerPassword(s.serverPasswordKeyForWS(targetID, srvID))
	}
	cleanupWorkspaceFiles(wsPath)
	s.clearLogbookCache()
	s.clearReportCache()

	remaining := make([]workspaceRegistryEntry, 0, len(entries))
	for _, e := range entries {
		if e.ID != targetID {
			remaining = append(remaining, e)
		}
	}
	return s.saveWorkspaceRegistry(ctx, remaining)
}

func (s *Service) defaultImportedWorkspaceName(author, sourceFileName string) string {
	trimmedAuthor := strings.TrimSpace(author)
	baseFile := strings.TrimSuffix(strings.TrimSpace(sourceFileName), ".tejonmap")
	if trimmedAuthor != "" {
		return fmt.Sprintf("%s (%s)", trimmedAuthor, time.Now().UTC().Format("2006-01-02"))
	}
	if baseFile != "" {
		return baseFile
	}
	return fmt.Sprintf("TejonMap %s", time.Now().UTC().Format("2006-01-02"))
}

func (s *Service) createWorkspaceFromBundle(
	ctx context.Context,
	workspaceName string,
	sourceFileName string,
	preview bundle.ImportPreview,
	bnd *bundle.Bundle,
) (WorkspaceInfo, error) {
	if err := s.checkWorkspaceBusy(); err != nil {
		return WorkspaceInfo{}, err
	}
	wsID := "ws-" + uuid.NewString()
	wsPath, err := s.workspaceDBPath(wsID)
	if err != nil {
		return WorkspaceInfo{}, err
	}

	wsStore, err := storage.Open(wsPath, s.vault)
	if err != nil {
		return WorkspaceInfo{}, fmt.Errorf("create workspace database: %w", err)
	}

	freshPreview := bundle.ImportPreview{
		Status:        "ready_to_merge",
		BundleID:      preview.BundleID,
		ExportedAt:    preview.ExportedAt,
		ExportedBy:    preview.ExportedBy,
		ContentSHA256: preview.ContentSHA256,
		DiffSummary:   preview.DiffSummary,
	}
	if err := bundle.ApplyImportWithOptions(ctx, wsStore, freshPreview, bnd, bundle.ApplyOptions{
		Policy:             bundle.ConflictRejectDowngrade,
		AnnotationStrategy: bundle.AnnotationStrategyOverwrite,
		ServerMapping:      map[string]string{},
	}); err != nil {
		_ = wsStore.Close()
		cleanupWorkspaceFiles(wsPath)
		return WorkspaceInfo{}, fmt.Errorf("populate isolated workspace: %w", err)
	}

	srvCount, annCount := s.countStoreEntities(ctx, wsStore)
	cleanName := strings.TrimSpace(workspaceName)
	if cleanName == "" {
		cleanName = s.defaultImportedWorkspaceName(preview.ExportedBy, sourceFileName)
	}
	if utf8.RuneCountInString(cleanName) > maxWorkspaceNameRunes {
		cleanName = string([]rune(cleanName)[:maxWorkspaceNameRunes])
	}

	entry := workspaceRegistryEntry{
		ID:               wsID,
		Name:             cleanName,
		SourceAuthor:     strings.TrimSpace(preview.ExportedBy),
		SourceExportedAt: strings.TrimSpace(preview.ExportedAt),
		ImportedAt:       time.Now().UTC().Format(time.RFC3339),
		SourceFileName:   strings.TrimSpace(sourceFileName),
		ContentSHA256:    strings.TrimSpace(preview.ContentSHA256),
		ServerCount:      srvCount,
		AnnotationCount:  annCount,
	}

	entries, err := s.loadWorkspaceRegistry(ctx)
	if err != nil {
		_ = wsStore.Close()
		cleanupWorkspaceFiles(wsPath)
		return WorkspaceInfo{}, err
	}
	entries = append(entries, entry)
	if err := s.saveWorkspaceRegistry(ctx, entries); err != nil {
		_ = wsStore.Close()
		cleanupWorkspaceFiles(wsPath)
		return WorkspaceInfo{}, err
	}

	s.refreshActiveWorkspaceCounts(ctx)

	s.clearLogbookCache()
	s.clearReportCache()
	var prevWSStore *storage.Store
	s.storeMu.Lock()
	prevWSStore = s.activeWSStore
	s.activeWSID = wsID
	s.activeWSStore = wsStore
	s.storeMu.Unlock()
	s.clearLogbookCache()
	s.clearReportCache()
	s.invalidateAdHocAuditCache("")

	if prevWSStore != nil && prevWSStore != s.rootStore {
		_ = prevWSStore.Close()
	}
	if s.rootStore != nil {
		if err := s.rootStore.SetAppSetting(ctx, settingActiveWorkspaceID, wsID); err != nil {
			return WorkspaceInfo{}, err
		}
	}

	return WorkspaceInfo{
		ID:               entry.ID,
		Name:             entry.Name,
		IsDefault:        false,
		IsActive:         true,
		SourceAuthor:     entry.SourceAuthor,
		SourceExportedAt: entry.SourceExportedAt,
		ImportedAt:       entry.ImportedAt,
		SourceFileName:   entry.SourceFileName,
		ContentSHA256:    entry.ContentSHA256,
		ServerCount:      entry.ServerCount,
		AnnotationCount:  entry.AnnotationCount,
	}, nil
}
