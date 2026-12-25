package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/bundle"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

// MaxBundleFileBytes caps the maximum size read from disk when previewing or importing a package.
const MaxBundleFileBytes int64 = 64 << 20 // 64 MiB

// SelectBundleFile opens the native file picker for encrypted .tejonmap files, records the
// chosen path server-side, and returns only the file's basename to the frontend.
func (s *Service) SelectBundleFile() (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	chosen, err := s.promptOpenPath(runtime.OpenDialogOptions{
		Title: msg(s.currentLocale(), "dialog.select_bundle_title"),
		Filters: []runtime.FileFilter{
			{DisplayName: "TejonMap Package (*.tejonmap)", Pattern: "*.tejonmap"},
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
	s.selectedBundlePath = clean
	s.mu.Unlock()
	return filepath.Base(clean), nil
}

// ExportTeamBundle exports an encrypted .tejonmap package via the native save dialog.
func (s *Service) ExportTeamBundle(req ExportBundleRequest) (string, error) {
	return s.exportTeamBundleToPath(req, "")
}

func (s *Service) exportTeamBundleToPath(req ExportBundleRequest, targetPath string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	if strings.TrimSpace(req.Passphrase) == "" || len([]rune(req.Passphrase)) < secrets.MinBundlePassphraseLength {
		return "", errors.New(msg(s.currentLocale(), "bundle.passphrase_min"))
	}
	ds, err := s.buildBundleDataset(s.baseContext(), req.IncludeBaselines)
	if err != nil {
		return "", err
	}
	anonymizeHosts := req.AnonymizeHosts || s.currentPolicy().EnforceHostRedaction
	raw, err := bundle.ExportBundle(ds, bundle.ExportOptions{
		ExportedBy:     req.ExportedBy,
		Passphrase:     req.Passphrase,
		AnonymizeHosts: anonymizeHosts,
	})
	if err != nil {
		return "", err
	}

	path := strings.TrimSpace(targetPath)
	if s.hasDesktopContext() || path == "" {
		chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
			Title:           msg(s.currentLocale(), "dialog.export_bundle_title"),
			DefaultFilename: "team.tejonmap",
			Filters: []runtime.FileFilter{
				{DisplayName: "TejonMap Package (*.tejonmap)", Pattern: "*.tejonmap"},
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
	if filepath.Ext(path) == "" {
		path += ".tejonmap"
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

// PreviewTeamBundle decrypts and inspects the natively selected .tejonmap package without modifying SQLite.
func (s *Service) PreviewTeamBundle(req PreviewBundleRequest) (bundle.ImportPreview, error) {
	if err := s.requireUnlocked(); err != nil {
		return bundle.ImportPreview{}, err
	}
	selected := s.currentSelectedBundlePath()
	if selected == "" {
		return bundle.ImportPreview{}, errors.New("el archivo debe seleccionarse usando el selector nativo")
	}
	return s.previewTeamBundleFromPath(selected, req)
}

func (s *Service) previewTeamBundleFromPath(filePath string, req PreviewBundleRequest) (bundle.ImportPreview, error) {
	if err := s.requireUnlocked(); err != nil {
		return bundle.ImportPreview{}, err
	}
	raw, err := readBundleFileBounded(filePath)
	if err != nil {
		return bundle.ImportPreview{}, err
	}
	if !secrets.IsTejonMapPackage(raw) {
		return bundle.ImportPreview{}, errors.New(msg(s.currentLocale(), "bundle.invalid_format"))
	}
	local, err := s.buildBundleLocalState(s.baseContext())
	if err != nil {
		return bundle.ImportPreview{}, err
	}
	preview, _, err := bundle.PreviewImportWithOptions(raw, req.Passphrase, local, bundle.PreviewOptions{
		ServerMapping:      req.ServerMapping,
		AnnotationStrategy: bundle.AnnotationStrategy(req.AnnotationStrategy),
	})
	return preview, err
}

// ImportTeamBundle imports the natively selected .tejonmap package after verifying its preview SHA-256,
// either smart-merging into the current workspace or creating a separate isolated workspace.
func (s *Service) ImportTeamBundle(req ImportTeamBundleRequest) (ImportBundleResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ImportBundleResult{}, err
	}
	if s.isRotationInProgress() {
		return ImportBundleResult{}, errors.New("key rotation in progress")
	}
	selected := s.currentSelectedBundlePath()
	if selected == "" {
		return ImportBundleResult{}, errors.New("el archivo debe seleccionarse usando el selector nativo")
	}
	return s.importTeamBundleFromPath(selected, req)
}

func (s *Service) importTeamBundleFromPath(filePath string, req ImportTeamBundleRequest) (ImportBundleResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ImportBundleResult{}, err
	}
	if s.isRotationInProgress() {
		return ImportBundleResult{}, errors.New("key rotation in progress")
	}
	wantSHA := strings.ToLower(strings.TrimSpace(req.ExpectedSHA256))
	if wantSHA == "" {
		return ImportBundleResult{}, errors.New("previsualiza el paquete antes de importar (content_sha256 requerido)")
	}
	ctx := s.baseContext()
	raw, err := readBundleFileBounded(filePath)
	if err != nil {
		return ImportBundleResult{}, err
	}
	if !secrets.IsTejonMapPackage(raw) {
		return ImportBundleResult{}, errors.New(msg(s.currentLocale(), "bundle.invalid_format"))
	}
	local, err := s.buildBundleLocalState(ctx)
	if err != nil {
		return ImportBundleResult{}, err
	}
	preview, bnd, err := bundle.PreviewImportWithOptions(raw, req.Passphrase, local, bundle.PreviewOptions{
		ServerMapping:      req.ServerMapping,
		AnnotationStrategy: bundle.AnnotationStrategy(req.AnnotationStrategy),
	})
	if err != nil {
		return ImportBundleResult{Preview: preview}, err
	}
	if !strings.EqualFold(strings.TrimSpace(preview.ContentSHA256), wantSHA) {
		return ImportBundleResult{Preview: preview}, fmt.Errorf("el archivo cambió respecto a la vista previa (%s != %s)", preview.ContentSHA256, wantSHA)
	}

	mode := strings.ToLower(strings.TrimSpace(req.ImportMode))
	if mode == "" {
		mode = "merge"
	}
	switch mode {
	case "separate_workspace":
		wsInfo, err := s.createWorkspaceFromBundle(ctx, req.WorkspaceName, filepath.Base(filePath), preview, bnd)
		if err != nil {
			return ImportBundleResult{Preview: preview}, err
		}
		return ImportBundleResult{
			Preview:           preview,
			Workspace:         &wsInfo,
			SwitchedWorkspace: true,
		}, nil
	case "merge":
		if preview.Status == "no_changes" {
			return ImportBundleResult{Preview: preview}, nil
		}
		if err := bundle.ApplyImportWithOptions(ctx, s.activeStore(), preview, bnd, bundle.ApplyOptions{
			Policy:             bundle.ConflictPolicy(req.Policy),
			AnnotationStrategy: bundle.AnnotationStrategy(req.AnnotationStrategy),
			ServerMapping:      req.ServerMapping,
		}); err != nil {
			return ImportBundleResult{Preview: preview}, err
		}
		s.refreshActiveWorkspaceCounts(ctx)
		s.invalidateLogbookCache()
		return ImportBundleResult{Preview: preview}, nil
	default:
		return ImportBundleResult{}, fmt.Errorf("unsupported import_mode %q", req.ImportMode)
	}
}

func readBundleFileBounded(filePath string) ([]byte, error) {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	if clean == "" || clean == "." {
		return nil, errors.New("bundle path must not be empty")
	}
	info, err := os.Stat(clean)
	if err != nil {
		return nil, fmt.Errorf("stat team bundle: %w", err)
	}
	if info.Size() > MaxBundleFileBytes {
		return nil, fmt.Errorf("team bundle exceeds %d MiB size limit (%d bytes)", MaxBundleFileBytes/(1024*1024), info.Size())
	}
	raw, err := os.ReadFile(clean)
	if err != nil {
		return nil, fmt.Errorf("read team bundle: %w", err)
	}
	return raw, nil
}

func (s *Service) hasDesktopContext() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx != nil
}

func (s *Service) currentSelectedBundlePath() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selectedBundlePath
}

func defaultDialogDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	docs := filepath.Join(home, "Documents")
	if info, statErr := os.Stat(docs); statErr == nil && info.IsDir() {
		return docs
	}
	return home
}

func (s *Service) promptOpenPath(opts runtime.OpenDialogOptions) (string, error) {
	if strings.TrimSpace(opts.DefaultDirectory) == "" {
		opts.DefaultDirectory = defaultDialogDir()
	}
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
	if strings.TrimSpace(opts.DefaultDirectory) == "" {
		opts.DefaultDirectory = defaultDialogDir()
	}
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

func (s *Service) buildBundleDataset(ctx context.Context, includeBaselines bool) (bundle.BundleDataset, error) {
	expDS, err := s.buildExportDataset(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	st := s.activeStore()
	manuals, err := st.ListManualLinks(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	presets, err := st.ListContextPresets(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	savedQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return bundle.BundleDataset{}, err
	}

	var refs []storage.CodeReferenceRecord
	for _, db := range expDS.Databases {
		dbRefs, err := st.ListCodeReferences(ctx, db.ID)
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

	var baselines []storage.BaselineDetail
	if includeBaselines {
		blMeta, err := st.ListBaselines(ctx, storage.BaselineFilter{})
		if err != nil {
			return bundle.BundleDataset{}, err
		}
		if len(blMeta) > 0 {
			baselines = make([]storage.BaselineDetail, 0, len(blMeta))
			for _, bm := range blMeta {
				det, err := st.GetBaseline(ctx, bm.ID)
				if err != nil {
					return bundle.BundleDataset{}, err
				}
				baselines = append(baselines, det)
			}
		}
	}

	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return bundle.BundleDataset{}, err
	}
	var appEntries []storage.ApplicationBundleEntry
	if len(apps) > 0 {
		allAppAssets, err := st.ListApplicationAssets(ctx, "")
		if err != nil {
			return bundle.BundleDataset{}, err
		}
		assetsByApp := make(map[string][]storage.ApplicationAssetRecord, len(apps))
		for _, a := range allAppAssets {
			assetsByApp[a.ApplicationID] = append(assetsByApp[a.ApplicationID], a)
		}
		appEntries = make([]storage.ApplicationBundleEntry, len(apps))
		for i, a := range apps {
			appEntries[i] = storage.ApplicationBundleEntry{
				Application: a,
				Assets:      assetsByApp[a.ID],
			}
		}
	}

	return bundle.BundleDataset{
		Servers:        expDS.Servers,
		Databases:      expDS.Databases,
		Principals:     expDS.Principals,
		Objects:        expDS.Objects,
		Columns:        expDS.Columns,
		ForeignKeys:    expDS.ForeignKeys,
		Routines:       expDS.Routines,
		Links:          expDS.Links,
		Refs:           refs,
		ManualLinks:    manuals,
		Presets:        presets,
		Annotations:    expDS.Annotations,
		Dependencies:   expDS.Dependencies,
		Bookmarks:      bookmarks,
		SavedQueries:   savedQueries,
		Baselines:      baselines,
		Applications:   appEntries,
		ScanTimestamps: scanTS,
	}, nil
}

func (s *Service) buildBundleLocalState(ctx context.Context) (bundle.LocalState, error) {
	st := s.activeStore()
	imports, err := st.ListBundleImports(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	hashes := make(map[string]bool, len(imports))
	for _, imp := range imports {
		if norm := strings.ToLower(strings.TrimSpace(imp.ContentSHA256)); norm != "" {
			hashes[norm] = true
		}
	}

	servers, err := st.ListServers(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingServers := make(map[string]storage.ServerRecord, len(servers))
	existingServerLinks := make(map[string][]storage.ExternalLinkRecord, len(servers))
	scanTimes := make(map[string]string, len(servers))
	for _, srv := range servers {
		existingServers[srv.ID] = srv
		if srv.LastScannedAt != "" {
			scanTimes[srv.ID] = srv.LastScannedAt
		}
		links, lErr := st.ListExternalLinks(ctx, srv.ID)
		if lErr != nil {
			return bundle.LocalState{}, lErr
		}
		for _, lnk := range links {
			if lnk.SourceDatabaseID == "" {
				existingServerLinks[srv.ID] = append(existingServerLinks[srv.ID], lnk)
			}
		}
	}

	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return bundle.LocalState{}, err
	}
	annMap := make(map[string]storage.AnnotationRecord, len(anns))
	for _, ann := range anns {
		annMap[ann.TargetKind+"|"+ann.TargetKey] = ann
	}

	deps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return bundle.LocalState{}, err
	}
	depMap := make(map[string]storage.CatalogDependencyRecord, len(deps))
	for _, dep := range deps {
		depKey := strings.ToLower(dep.SourceKind + "|" + dep.SourceKey + "|" + dep.TargetKind + "|" + dep.TargetKey)
		depMap[depKey] = dep
	}

	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingDBs := make(map[string][]storage.DatabaseRecord)
	existingObjsByDB := make(map[string][]storage.DBObjectRecord)
	existingRtsByDB := make(map[string][]storage.RoutineRecord)
	existingObjs := make(map[string]bool)
	existingRts := make(map[string]bool)
	for _, db := range dbs {
		existingDBs[db.ServerID] = append(existingDBs[db.ServerID], db)
		objs, err := st.ListDBObjects(ctx, db.ID)
		if err != nil {
			return bundle.LocalState{}, err
		}
		existingObjsByDB[db.ID] = objs
		for _, o := range objs {
			existingObjs[o.ID] = true
		}
		rts, err := st.ListRoutinesMetadata(ctx, db.ID)
		if err != nil {
			return bundle.LocalState{}, err
		}
		existingRtsByDB[db.ID] = rts
		for _, r := range rts {
			existingRts[r.ID] = true
		}
	}

	manuals, err := st.ListManualLinks(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingManuals := make(map[string]bool, len(manuals))
	for _, ml := range manuals {
		existingManuals[ml.ID] = true
	}

	presets, err := st.ListContextPresets(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingPresets := make(map[string]bool, len(presets))
	for _, p := range presets {
		existingPresets[p.ID] = true
	}

	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingBookmarks := make(map[string]storage.CatalogBookmarkRecord, len(bookmarks))
	for _, bm := range bookmarks {
		existingBookmarks[strings.ToLower(bm.TargetKind+"|"+bm.TargetID)] = bm
	}

	savedQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingQueries := make(map[string]storage.SavedQueryRecord, len(savedQueries))
	for _, sq := range savedQueries {
		existingQueries[sq.ID] = sq
	}

	blList, err := st.ListBaselines(ctx, storage.BaselineFilter{})
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingBaselineHashes := make(map[string]bool, len(blList))
	for _, bm := range blList {
		if h := strings.ToLower(strings.TrimSpace(bm.ContentHash)); h != "" {
			existingBaselineHashes[h] = true
		}
	}

	appsList, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return bundle.LocalState{}, err
	}
	existingApplications := make(map[string]storage.ApplicationRecord, len(appsList)*2)
	for _, a := range appsList {
		normSlug := storage.NormalizeApplicationSlug(a.Name)
		if a.Slug != "" && strings.EqualFold(a.Slug, normSlug) {
			existingApplications[a.Slug] = a
		}
		if normSlug != "" {
			if _, exists := existingApplications[normSlug]; !exists {
				existingApplications[normSlug] = a
			}
		}
	}

	return bundle.LocalState{
		ImportedHashes:              hashes,
		ServerScanTimes:             scanTimes,
		Annotations:                 annMap,
		Dependencies:                depMap,
		ExistingServers:             existingServers,
		ExistingServerLinksByServer: existingServerLinks,
		ExistingDatabases:      existingDBs,
		ExistingObjectsByDB:    existingObjsByDB,
		ExistingRoutinesByDB:   existingRtsByDB,
		ExistingObjects:        existingObjs,
		ExistingRoutines:       existingRts,
		ExistingManualLinks:    existingManuals,
		ExistingPresets:        existingPresets,
		ExistingBookmarks:      existingBookmarks,
		ExistingSavedQueries:   existingQueries,
		ExistingBaselineHashes: existingBaselineHashes,
		ExistingApplications:   existingApplications,
	}, nil
}
