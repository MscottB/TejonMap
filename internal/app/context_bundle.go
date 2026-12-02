package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"

	"tejonmap/internal/ai"
	"tejonmap/internal/bundle"
	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

// ExpandOneHopFK returns objectIDs plus all direct 1-hop foreign-key neighbor object IDs.
func (s *Service) ExpandOneHopFK(objectIDs []string) ([]string, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	if len(objectIDs) == 0 {
		return []string{}, nil
	}
	ctx := s.baseContext()
	objs, err := s.store.ListDBObjectsByIDs(ctx, objectIDs)
	if err != nil {
		return nil, err
	}
	dbIDs := make([]string, 0, len(objs))
	for _, obj := range objs {
		if obj.DatabaseID != "" {
			dbIDs = append(dbIDs, obj.DatabaseID)
		}
	}
	fks, err := s.store.ListForeignKeysByDatabaseIDs(ctx, dbIDs)
	if err != nil {
		return nil, err
	}
	return exporter.ExpandOneHopFK(objectIDs, fks), nil
}

// ExpandReferencingRoutines returns IDs of stored procedures, functions, or triggers referencing objectIDs.
func (s *Service) ExpandReferencingRoutines(objectIDs []string) ([]string, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	dbs, err := s.store.ListAllDatabases(ctx)
	if err != nil {
		return nil, err
	}
	var (
		allObjects  []storage.DBObjectRecord
		allRoutines []storage.RoutineRecord
	)
	for _, db := range dbs {
		objs, err := s.store.ListDBObjects(ctx, db.ID)
		if err != nil {
			return nil, err
		}
		allObjects = append(allObjects, objs...)
		rts, err := s.store.ListRoutines(ctx, db.ID)
		if err != nil {
			return nil, err
		}
		allRoutines = append(allRoutines, rts...)
	}
	return exporter.ExpandReferencingRoutines(objectIDs, allObjects, allRoutines), nil
}

// BuildManualInferencePrompt renders the selected AI context wrapped in a copy/paste inference prompt.
func (s *Service) BuildManualInferencePrompt(req exporter.ExportRequest) (string, error) {
	res, err := s.PreviewAIContext(req)
	if err != nil {
		return "", err
	}
	return ai.BuildManualInferencePrompt(res.Content), nil
}

// PreviewAIContext renders the privacy-safe AI context payload and token estimate.
func (s *Service) PreviewAIContext(req exporter.ExportRequest) (exporter.ExportResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return exporter.ExportResult{}, err
	}
	ds, err := s.buildExportDatasetForRequest(s.baseContext(), req)
	if err != nil {
		return exporter.ExportResult{}, err
	}
	return exporter.Render(req, ds)
}

// SaveAIContextFile renders the AI context export and writes it to targetPath (or prompts via native save dialog).
// In desktop runtime mode (s.ctx != nil), the native save dialog is always shown and any JS-supplied path is ignored.
func (s *Service) SaveAIContextFile(req exporter.ExportRequest, targetPath string) (string, error) {
	res, err := s.PreviewAIContext(req)
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(targetPath)
	if s.hasDesktopContext() || path == "" {
		defaultName := "tejonmap-context.md"
		switch req.Format {
		case exporter.FormatMermaid:
			defaultName = "tejonmap-context.mmd"
		case exporter.FormatJSON:
			defaultName = "tejonmap-context.json"
		}
		chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
			Title:           msg(s.currentLocale(), "dialog.export_ai_title"),
			DefaultFilename: defaultName,
			Filters: []runtime.FileFilter{
				{DisplayName: "Context Files (*.md, *.mmd, *.json)", Pattern: "*.md;*.mmd;*.json"},
			},
			CanCreateDirectories: true,
		})
		if err != nil {
			return "", err
		}
		if chosen == "" {
			return "", nil
		}
		path = chosen
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create export directory: %w", err)
		}
	}
	if err := os.WriteFile(path, []byte(res.Content), 0o600); err != nil {
		return "", fmt.Errorf("write AI context file: %w", err)
	}
	return path, nil
}

// ListPresets returns all saved AI context presets.
func (s *Service) ListPresets() ([]storage.ContextPresetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.store.ListContextPresets(s.baseContext())
}

// SavePreset creates or updates a reusable AI context selection preset.
func (s *Service) SavePreset(preset storage.ContextPresetRecord) (storage.ContextPresetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.ContextPresetRecord{}, err
	}
	if strings.TrimSpace(preset.Name) == "" {
		return storage.ContextPresetRecord{}, errors.New("preset name must not be empty")
	}
	if preset.ID == "" {
		preset.ID = uuid.NewString()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if preset.CreatedAt == "" {
		preset.CreatedAt = now
	}
	preset.UpdatedAt = now
	if err := s.store.SaveContextPreset(s.baseContext(), preset); err != nil {
		return storage.ContextPresetRecord{}, err
	}
	return preset, nil
}

// DeletePreset deletes an AI context preset by ID.
func (s *Service) DeletePreset(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.store.DeleteContextPreset(s.baseContext(), id)
}

// GetAIConfig returns the saved BYOK AI provider settings without exposing the raw API key.
func (s *Service) GetAIConfig() (AIConfigView, error) {
	if err := s.requireUnlocked(); err != nil {
		return AIConfigView{}, err
	}
	cfg, err := s.loadAIProviderConfig()
	if err != nil {
		return AIConfigView{}, err
	}
	hasKey := false
	if cfg.ProviderID != "" {
		if key, err := s.vault.GetAIAPIKey(cfg.ProviderID); err == nil && strings.TrimSpace(key) != "" {
			hasKey = true
		}
	}
	return AIConfigView{
		Enabled:    cfg.Enabled,
		ProviderID: cfg.ProviderID,
		BaseURL:    cfg.BaseURL,
		Model:      cfg.Model,
		HasAPIKey:  hasKey,
	}, nil
}

// SaveAIConfig persists BYOK AI provider settings and stores any provided API key in the OS keyring.
func (s *Service) SaveAIConfig(cfg ai.ProviderConfig, apiKey string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	cfg.ProviderID = strings.TrimSpace(cfg.ProviderID)
	if cfg.ProviderID == "" {
		cfg.ProviderID = "default"
	}
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.Model = strings.TrimSpace(cfg.Model)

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

// InferDescriptionsWithAI invokes the configured OpenAI-compatible provider and stores drafts as ai_draft.
func (s *Service) InferDescriptionsWithAI(req exporter.ExportRequest) ([]storage.AnnotationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	cfg, err := s.loadAIProviderConfig()
	if err != nil {
		return nil, err
	}
	var apiKey string
	if cfg.ProviderID != "" {
		apiKey, err = s.vault.GetAIAPIKey(cfg.ProviderID)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, fmt.Errorf("read AI API key: %w", err)
		}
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

// SelectBundleFile opens the native file picker for .tejonbundle.json files and allowlists the chosen path.
func (s *Service) SelectBundleFile() (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	chosen, err := s.promptOpenPath(runtime.OpenDialogOptions{
		Title: msg(s.currentLocale(), "dialog.select_bundle_title"),
		Filters: []runtime.FileFilter{
			{DisplayName: "TejonMap Bundle (*.tejonbundle.json)", Pattern: "*.tejonbundle.json;*.json"},
		},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(chosen) == "" {
		return "", nil
	}
	clean := filepath.Clean(chosen)
	s.mu.Lock()
	if s.allowedImportPaths == nil {
		s.allowedImportPaths = make(map[string]bool)
	}
	s.allowedImportPaths[clean] = true
	s.mu.Unlock()
	return clean, nil
}

// ExportTeamBundle exports sanitized catalog, annotations, links, and presets to a .tejonbundle.json file.
// In desktop runtime mode (s.ctx != nil), the native save dialog is always shown and any JS-supplied path is ignored.
func (s *Service) ExportTeamBundle(req ExportBundleRequest, targetPath string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	ds, err := s.buildBundleDataset(s.baseContext())
	if err != nil {
		return "", err
	}
	raw, err := bundle.ExportBundle(ds, bundle.ExportOptions{
		ExportedBy:     req.ExportedBy,
		Passphrase:     req.Passphrase,
		AnonymizeHosts: req.AnonymizeHosts,
	})
	if err != nil {
		return "", err
	}

	path := strings.TrimSpace(targetPath)
	if s.hasDesktopContext() || path == "" {
		chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
			Title:           msg(s.currentLocale(), "dialog.export_bundle_title"),
			DefaultFilename: "team.tejonbundle.json",
			Filters: []runtime.FileFilter{
				{DisplayName: "TejonMap Bundle (*.tejonbundle.json)", Pattern: "*.tejonbundle.json;*.json"},
			},
			CanCreateDirectories: true,
		})
		if err != nil {
			return "", err
		}
		if chosen == "" {
			return "", nil
		}
		path = chosen
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("create bundle directory: %w", err)
		}
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", fmt.Errorf("write team bundle: %w", err)
	}
	return path, nil
}

// PreviewTeamBundle inspects a .tejonbundle.json file against local state without modifying SQLite.
func (s *Service) PreviewTeamBundle(filePath, passphrase string) (bundle.ImportPreview, error) {
	if err := s.requireUnlocked(); err != nil {
		return bundle.ImportPreview{}, err
	}
	if s.hasDesktopContext() && !s.isAllowedImportPath(filePath) {
		return bundle.ImportPreview{}, errors.New("el archivo debe seleccionarse usando el selector nativo")
	}
	raw, err := os.ReadFile(filepath.Clean(strings.TrimSpace(filePath)))
	if err != nil {
		return bundle.ImportPreview{}, fmt.Errorf("read team bundle: %w", err)
	}
	local, err := s.buildBundleLocalState(s.baseContext())
	if err != nil {
		return bundle.ImportPreview{}, err
	}
	preview, _, err := bundle.PreviewImport(raw, passphrase, local)
	return preview, err
}

// ImportTeamBundle merges a .tejonbundle.json file into local SQLite under the chosen conflict policy.
func (s *Service) ImportTeamBundle(filePath, passphrase string, policy string) (bundle.ImportPreview, error) {
	if err := s.requireUnlocked(); err != nil {
		return bundle.ImportPreview{}, err
	}
	if s.hasDesktopContext() && !s.isAllowedImportPath(filePath) {
		return bundle.ImportPreview{}, errors.New("el archivo debe seleccionarse usando el selector nativo")
	}
	ctx := s.baseContext()
	raw, err := os.ReadFile(filepath.Clean(strings.TrimSpace(filePath)))
	if err != nil {
		return bundle.ImportPreview{}, fmt.Errorf("read team bundle: %w", err)
	}
	local, err := s.buildBundleLocalState(ctx)
	if err != nil {
		return bundle.ImportPreview{}, err
	}
	preview, bnd, err := bundle.PreviewImport(raw, passphrase, local)
	if err != nil {
		return preview, err
	}
	if preview.Status == "no_changes" {
		return preview, nil
	}
	if err := bundle.ApplyImport(ctx, s.store, preview, bnd, bundle.ConflictPolicy(policy)); err != nil {
		return preview, err
	}
	return preview, nil
}

func (s *Service) hasDesktopContext() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx != nil
}

func (s *Service) isAllowedImportPath(filePath string) bool {
	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return false
	}
	clean := filepath.Clean(trimmed)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.allowedImportPaths[clean]
}

func (s *Service) promptOpenPath(opts runtime.OpenDialogOptions) (string, error) {
	s.mu.Lock()
	dialogFn := s.openDialog
	ctx := s.ctx
	s.mu.Unlock()

	if dialogFn != nil {
		return dialogFn(ctx, opts)
	}
	if ctx != nil {
		return runtime.OpenFileDialog(ctx, opts)
	}
	return "", errors.New("no UI dialog context is active")
}

func (s *Service) promptSavePath(opts runtime.SaveDialogOptions) (string, error) {
	s.mu.Lock()
	dialogFn := s.saveDialog
	ctx := s.ctx
	s.mu.Unlock()

	if dialogFn != nil {
		return dialogFn(ctx, opts)
	}
	if ctx != nil {
		return runtime.SaveFileDialog(ctx, opts)
	}
	return "", errors.New("targetPath is required when no UI dialog context is active")
}

func (s *Service) loadAIProviderConfig() (ai.ProviderConfig, error) {
	raw, ok, err := s.store.GetAppSetting(s.baseContext(), settingAIConfig)
	if err != nil {
		return ai.ProviderConfig{}, err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return ai.ProviderConfig{ProviderID: "default"}, nil
	}
	var cfg ai.ProviderConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return ai.ProviderConfig{}, fmt.Errorf("parse ai config: %w", err)
	}
	if cfg.ProviderID == "" {
		cfg.ProviderID = "default"
	}
	return cfg, nil
}

func (s *Service) buildExportDatasetForRequest(ctx context.Context, req exporter.ExportRequest) (exporter.ExportDataset, error) {
	servers, err := s.store.ListServers(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	allDBs, err := s.store.ListAllDatabases(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	anns, err := s.store.ListAnnotations(ctx, "", "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}

	dbByID := make(map[string]storage.DatabaseRecord, len(allDBs))
	for _, db := range allDBs {
		dbByID[db.ID] = db
	}

	ds := exporter.ExportDataset{
		Servers:     servers,
		Databases:   allDBs,
		Annotations: anns,
	}

	relevantDBSet := make(map[string]struct{}, len(req.DatabaseIDs)+len(req.ObjectIDs)+len(req.RoutineIDs))
	for _, id := range req.DatabaseIDs {
		if id != "" {
			relevantDBSet[id] = struct{}{}
		}
	}
	relevantSrvSet := make(map[string]struct{}, len(req.ServerIDs))
	for _, id := range req.ServerIDs {
		if id != "" {
			relevantSrvSet[id] = struct{}{}
		}
	}

	if len(req.ObjectIDs) > 0 {
		objs, err := s.store.ListDBObjectsByIDs(ctx, req.ObjectIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Objects = objs

		cols, err := s.store.ListColumnsByObjectIDs(ctx, req.ObjectIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Columns = cols

		objDBSet := make(map[string]struct{}, len(objs))
		objDBIDs := make([]string, 0, len(objs))
		loadedObjSet := make(map[string]struct{}, len(objs))
		selObjSet := make(map[string]struct{}, len(req.ObjectIDs))
		for _, id := range req.ObjectIDs {
			if id != "" {
				selObjSet[id] = struct{}{}
			}
		}
		for _, obj := range objs {
			loadedObjSet[obj.ID] = struct{}{}
			if obj.DatabaseID != "" {
				relevantDBSet[obj.DatabaseID] = struct{}{}
				if _, seen := objDBSet[obj.DatabaseID]; !seen {
					objDBSet[obj.DatabaseID] = struct{}{}
					objDBIDs = append(objDBIDs, obj.DatabaseID)
				}
			}
		}

		fks, err := s.store.ListForeignKeysByDatabaseIDs(ctx, objDBIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.ForeignKeys = fks

		var missingDstIDs []string
		for _, fk := range fks {
			if _, isSrc := selObjSet[fk.SrcObjectID]; !isSrc || fk.DstObjectID == "" {
				continue
			}
			if _, loaded := loadedObjSet[fk.DstObjectID]; !loaded {
				loadedObjSet[fk.DstObjectID] = struct{}{}
				missingDstIDs = append(missingDstIDs, fk.DstObjectID)
			}
		}
		if len(missingDstIDs) > 0 {
			extraObjs, err := s.store.ListDBObjectsByIDs(ctx, missingDstIDs)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Objects = append(ds.Objects, extraObjs...)
		}
	}

	if len(req.RoutineIDs) > 0 {
		rts, err := s.store.ListRoutinesByIDs(ctx, req.RoutineIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Routines = rts
		for _, rt := range rts {
			if rt.DatabaseID != "" {
				relevantDBSet[rt.DatabaseID] = struct{}{}
			}
		}
	}

	if len(req.LinkIDs) > 0 {
		linkSet := make(map[string]struct{}, len(req.LinkIDs))
		for _, id := range req.LinkIDs {
			if id != "" {
				linkSet[id] = struct{}{}
			}
		}
		for _, srv := range servers {
			links, err := s.store.ListExternalLinks(ctx, srv.ID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			for _, l := range links {
				if _, ok := linkSet[l.ID]; ok {
					ds.Links = append(ds.Links, l)
					if l.SourceDatabaseID != "" {
						relevantDBSet[l.SourceDatabaseID] = struct{}{}
					}
					if l.SourceServerID != "" {
						relevantSrvSet[l.SourceServerID] = struct{}{}
					}
				}
			}
		}
	}

	if req.IncludePermissions {
		for dbID := range relevantDBSet {
			if db, ok := dbByID[dbID]; ok && db.ServerID != "" {
				relevantSrvSet[db.ServerID] = struct{}{}
			}
		}
		for srvID := range relevantSrvSet {
			perms, err := s.store.ListPermissions(ctx, srvID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Permissions = append(ds.Permissions, perms...)
			snaps, err := s.store.ListSessionSnapshots(ctx, srvID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Snapshots = append(ds.Snapshots, snaps...)
		}
	}

	return ds, nil
}

func (s *Service) buildExportDataset(ctx context.Context) (exporter.ExportDataset, error) {
	servers, err := s.store.ListServers(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	dbs, err := s.store.ListAllDatabases(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	anns, err := s.store.ListAnnotations(ctx, "", "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}

	ds := exporter.ExportDataset{
		Servers:     servers,
		Databases:   dbs,
		Annotations: anns,
	}

	for _, srv := range servers {
		links, err := s.store.ListExternalLinks(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Links = append(ds.Links, links...)
		perms, err := s.store.ListPermissions(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Permissions = append(ds.Permissions, perms...)
		snaps, err := s.store.ListSessionSnapshots(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Snapshots = append(ds.Snapshots, snaps...)
	}

	for _, db := range dbs {
		objs, err := s.store.ListDBObjects(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Objects = append(ds.Objects, objs...)
		for _, obj := range objs {
			cols, err := s.store.ListColumns(ctx, obj.ID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Columns = append(ds.Columns, cols...)
		}
		fks, err := s.store.ListForeignKeys(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.ForeignKeys = append(ds.ForeignKeys, fks...)
		rts, err := s.store.ListRoutines(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Routines = append(ds.Routines, rts...)
	}

	return ds, nil
}

func (s *Service) buildBundleDataset(ctx context.Context) (bundle.BundleDataset, error) {
	expDS, err := s.buildExportDataset(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	manuals, err := s.store.ListManualLinks(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	presets, err := s.store.ListContextPresets(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}

	var refs []storage.CodeReferenceRecord
	for _, db := range expDS.Databases {
		dbRefs, err := s.store.ListCodeReferences(ctx, db.ID)
		if err != nil {
			return bundle.BundleDataset{}, err
		}
		refs = append(refs, dbRefs...)
	}

	scanTS := make(map[string]string, len(expDS.Servers))
	for _, srv := range expDS.Servers {
		if srv.LastScannedAt != "" {
			scanTS[srv.ID] = srv.LastScannedAt
		}
	}

	return bundle.BundleDataset{
		Servers:        expDS.Servers,
		Databases:      expDS.Databases,
		Objects:        expDS.Objects,
		Columns:        expDS.Columns,
		ForeignKeys:    expDS.ForeignKeys,
		Routines:       expDS.Routines,
		Links:          expDS.Links,
		Refs:           refs,
		ManualLinks:    manuals,
		Presets:        presets,
		Annotations:    expDS.Annotations,
		ScanTimestamps: scanTS,
	}, nil
}

func (s *Service) buildBundleLocalState(ctx context.Context) (bundle.LocalState, error) {
	imports, err := s.store.ListBundleImports(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	hashes := make(map[string]bool, len(imports))
	for _, imp := range imports {
		if norm := strings.ToLower(strings.TrimSpace(imp.ContentSHA256)); norm != "" {
			hashes[norm] = true
		}
	}

	servers, err := s.store.ListServers(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingServers := make(map[string]storage.ServerRecord, len(servers))
	scanTimes := make(map[string]string, len(servers))
	for _, srv := range servers {
		existingServers[srv.ID] = srv
		if srv.LastScannedAt != "" {
			scanTimes[srv.ID] = srv.LastScannedAt
		}
	}

	anns, err := s.store.ListAnnotations(ctx, "", "")
	if err != nil {
		return bundle.LocalState{}, err
	}
	annMap := make(map[string]storage.AnnotationRecord, len(anns))
	for _, ann := range anns {
		annMap[ann.TargetKind+"|"+ann.TargetKey] = ann
	}

	return bundle.LocalState{
		ImportedHashes:  hashes,
		ServerScanTimes: scanTimes,
		Annotations:     annMap,
		ExistingServers: existingServers,
	}, nil
}
