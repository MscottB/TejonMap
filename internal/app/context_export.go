package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/ai"
	"tejonmap/internal/analyzer"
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
	st := s.activeStore()
	objs, err := st.ListDBObjectsByIDs(ctx, objectIDs)
	if err != nil {
		return nil, err
	}
	dbIDs := make([]string, 0, len(objs))
	for _, obj := range objs {
		if obj.DatabaseID != "" {
			dbIDs = append(dbIDs, obj.DatabaseID)
		}
	}
	fks, err := st.ListForeignKeysByDatabaseIDs(ctx, dbIDs)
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
	if len(objectIDs) == 0 {
		return []string{}, nil
	}
	ctx := s.baseContext()
	st := s.activeStore()
	objs, err := st.ListDBObjectsByIDs(ctx, objectIDs)
	if err != nil {
		return nil, err
	}
	if len(objs) == 0 {
		return []string{}, nil
	}
	seenDB := make(map[string]struct{}, len(objs))
	var routines []storage.RoutineRecord
	for _, obj := range objs {
		if obj.DatabaseID == "" {
			continue
		}
		if _, done := seenDB[obj.DatabaseID]; done {
			continue
		}
		seenDB[obj.DatabaseID] = struct{}{}
		rts, err := st.ListRoutines(ctx, obj.DatabaseID)
		if err != nil {
			return nil, err
		}
		routines = append(routines, rts...)
	}
	return exporter.ExpandReferencingRoutines(objectIDs, objs, routines), nil
}

// ResolveLabelsRequest specifies catalog entity IDs to resolve to display labels in a single batch call.
type ResolveLabelsRequest struct {
	ServerIDs     []string `json:"server_ids,omitempty"`
	DatabaseIDs   []string `json:"database_ids,omitempty"`
	ObjectIDs     []string `json:"object_ids,omitempty"`
	RoutineIDs    []string `json:"routine_ids,omitempty"`
	SavedQueryIDs []string `json:"saved_query_ids,omitempty"`
}

// ResolveCatalogLabels resolves display labels for servers, databases, objects, routines, and saved queries in batch.
func (s *Service) ResolveCatalogLabels(req ResolveLabelsRequest) (map[string]string, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	out := make(map[string]string, len(req.ServerIDs)+len(req.DatabaseIDs)+len(req.ObjectIDs)+len(req.RoutineIDs)+len(req.SavedQueryIDs))

	if len(req.ObjectIDs) > 0 {
		objs, err := st.ListDBObjectsByIDs(ctx, req.ObjectIDs)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			out[o.ID] = storage.QualifiedObjectName(o.SchemaName, o.Name)
		}
	}
	if len(req.RoutineIDs) > 0 {
		rts, err := st.ListRoutinesByIDs(ctx, req.RoutineIDs)
		if err != nil {
			return nil, err
		}
		for _, r := range rts {
			out[r.ID] = storage.QualifiedObjectName(r.SchemaName, r.Name)
		}
	}
	if len(req.ServerIDs) > 0 {
		wanted := make(map[string]struct{}, len(req.ServerIDs))
		for _, id := range req.ServerIDs {
			wanted[id] = struct{}{}
		}
		srvs, err := st.ListServers(ctx)
		if err != nil {
			return nil, err
		}
		for _, srv := range srvs {
			if _, ok := wanted[srv.ID]; ok {
				out[srv.ID] = srv.Name
			}
		}
	}
	if len(req.DatabaseIDs) > 0 {
		wanted := make(map[string]struct{}, len(req.DatabaseIDs))
		for _, id := range req.DatabaseIDs {
			wanted[id] = struct{}{}
		}
		dbs, err := st.ListAllDatabases(ctx)
		if err != nil {
			return nil, err
		}
		for _, db := range dbs {
			if _, ok := wanted[db.ID]; ok {
				out[db.ID] = db.Name
			}
		}
	}
	if len(req.SavedQueryIDs) > 0 {
		wanted := make(map[string]struct{}, len(req.SavedQueryIDs))
		for _, id := range req.SavedQueryIDs {
			wanted[id] = struct{}{}
		}
		sqs, err := st.ListSavedQueries(ctx)
		if err != nil {
			return nil, err
		}
		for _, sq := range sqs {
			if _, ok := wanted[sq.ID]; ok {
				out[sq.ID] = sq.Title
			}
		}
	}
	return out, nil
}

// BuildManualInferencePrompt renders the selected AI context wrapped in a copy/paste inference prompt.
func (s *Service) BuildManualInferencePrompt(req exporter.ExportRequest) (string, error) {
	req.OmitTargetKeys = false
	res, err := s.PreviewAIContext(req)
	if err != nil {
		return "", err
	}
	cfg, _ := s.loadAIProviderConfig()
	return ai.BuildInferencePrompt(res.Content, s.resolveResponseLanguage(cfg.ResponseLanguage)), nil
}

// PreviewAIContext renders the privacy-safe AI context payload and token estimate.
func (s *Service) PreviewAIContext(req exporter.ExportRequest) (exporter.ExportResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return exporter.ExportResult{}, err
	}
	if s.currentPolicy().EnforceHostRedaction {
		req.RedactHosts = true
	}
	ds, err := s.buildExportDatasetForRequest(s.baseContext(), req)
	if err != nil {
		return exporter.ExportResult{}, err
	}
	return exporter.Render(req, ds)
}

// SaveAIContextFile renders the AI context export and writes it via the native save dialog.
func (s *Service) SaveAIContextFile(req exporter.ExportRequest) (string, error) {
	return s.saveAIContextFileToPath(req, "")
}

func (s *Service) saveAIContextFileToPath(req exporter.ExportRequest, targetPath string) (string, error) {
	res, err := s.PreviewAIContext(req)
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(targetPath)
	if s.hasDesktopContext() || path == "" {
		defaultName := "tejonmap-context.md"
		switch req.Format {
		case exporter.FormatMSchema:
			defaultName = "tejonmap-context-mschema.txt"
		case exporter.FormatMermaid:
			defaultName = "tejonmap-context.mmd"
		case exporter.FormatJSON:
			defaultName = "tejonmap-context.json"
		}
		chosen, err := s.promptSavePath(runtime.SaveDialogOptions{
			Title:           msg(s.currentLocale(), "dialog.export_ai_title"),
			DefaultFilename: defaultName,
			Filters: []runtime.FileFilter{
				{DisplayName: "Context Files (*.md, *.txt, *.mmd, *.json)", Pattern: "*.md;*.txt;*.mmd;*.json"},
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
	content := res.Content
	if prefix := strings.TrimSpace(req.PromptPrefix); prefix != "" {
		content = prefix + "\n\n" + content
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write AI context file: %w", err)
	}
	return path, nil
}

// ListPresets returns all saved AI context presets.
func (s *Service) ListPresets() ([]storage.ContextPresetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListContextPresets(s.baseContext())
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
	if err := s.activeStore().SaveContextPreset(s.baseContext(), preset); err != nil {
		return storage.ContextPresetRecord{}, err
	}
	return preset, nil
}

// DeletePreset deletes an AI context preset by ID.
func (s *Service) DeletePreset(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.activeStore().DeleteContextPreset(s.baseContext(), id)
}

func (s *Service) buildExportDatasetForRequest(ctx context.Context, req exporter.ExportRequest) (exporter.ExportDataset, error) {
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	allDBs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}

	serverByID := make(map[string]storage.ServerRecord, len(servers))
	for _, srv := range servers {
		serverByID[srv.ID] = srv
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(allDBs))
	for _, db := range allDBs {
		dbByID[db.ID] = db
	}

	deps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	ds := exporter.ExportDataset{
		Servers:      servers,
		Databases:    allDBs,
		Annotations:  anns,
		Dependencies: deps,
	}
	if len(req.SavedQueryIDs) > 0 {
		selSQSet := make(map[string]struct{}, len(req.SavedQueryIDs))
		for _, id := range req.SavedQueryIDs {
			if id != "" {
				selSQSet[id] = struct{}{}
			}
		}
		savedQueries, err := st.ListSavedQueries(ctx)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		filtered := make([]storage.SavedQueryRecord, 0, len(selSQSet))
		for _, sq := range savedQueries {
			if _, ok := selSQSet[sq.ID]; ok {
				filtered = append(filtered, sq)
			}
		}
		ds.SavedQueries = filtered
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

	if len(req.RoutineIDs) > 0 {
		rts, err := st.ListRoutinesByIDs(ctx, req.RoutineIDs)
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

	if len(req.ObjectIDs) > 0 {
		objs, err := st.ListDBObjectsByIDs(ctx, req.ObjectIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Objects = objs

		cols, err := st.ListColumnsByObjectIDs(ctx, req.ObjectIDs)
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

		fks, err := st.ListForeignKeysByDatabaseIDs(ctx, objDBIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.ForeignKeys = fks

		var missingRefObjIDs []string
		for _, fk := range fks {
			if _, isSrc := selObjSet[fk.SrcObjectID]; isSrc && fk.DstObjectID != "" {
				if _, loaded := loadedObjSet[fk.DstObjectID]; !loaded {
					loadedObjSet[fk.DstObjectID] = struct{}{}
					missingRefObjIDs = append(missingRefObjIDs, fk.DstObjectID)
				}
			}
			if _, isDst := selObjSet[fk.DstObjectID]; isDst && fk.SrcObjectID != "" {
				if _, loaded := loadedObjSet[fk.SrcObjectID]; !loaded {
					loadedObjSet[fk.SrcObjectID] = struct{}{}
					missingRefObjIDs = append(missingRefObjIDs, fk.SrcObjectID)
				}
			}
		}
		if len(missingRefObjIDs) > 0 {
			extraObjs, err := st.ListDBObjectsByIDs(ctx, missingRefObjIDs)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Objects = append(ds.Objects, extraObjs...)
		}

		if req.IncludeInferredRelations && len(objDBIDs) > 0 {
			dismissed, err := s.loadDismissedRelationKeys(ctx)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			selectedRtsByDB := make(map[string][]storage.RoutineRecord)
			for _, rt := range ds.Routines {
				selectedRtsByDB[rt.DatabaseID] = append(selectedRtsByDB[rt.DatabaseID], rt)
			}
			focusSet := make(map[string]bool, len(selObjSet))
			for id := range selObjSet {
				focusSet[id] = true
			}
			for _, dbID := range objDBIDs {
				dbRec, ok := dbByID[dbID]
				if !ok {
					continue
				}
				dbObjs, oErr := st.ListDBObjects(ctx, dbID)
				if oErr != nil {
					continue
				}
				dbObjIDs := make([]string, 0, len(dbObjs))
				for _, o := range dbObjs {
					if o.ParentObjectID == "" {
						dbObjIDs = append(dbObjIDs, o.ID)
					}
				}
				dbCols, cErr := st.ListColumnsByObjectIDs(ctx, dbObjIDs)
				if cErr != nil {
					continue
				}
				var dbFKs []storage.ForeignKeyRecord
				for _, fk := range fks {
					if fk.DatabaseID == dbID {
						dbFKs = append(dbFKs, fk)
					}
				}
				var dbSelectedQueries []storage.SavedQueryRecord
				for _, sq := range ds.SavedQueries {
					if sq.ServerID != "" && dbRec.ServerID != "" && sq.ServerID != dbRec.ServerID {
						continue
					}
					if sq.DatabaseID != "" {
						if sq.DatabaseID != dbID {
							continue
						}
					} else if sq.DatabaseName != "" && !strings.EqualFold(sq.DatabaseName, dbRec.Name) {
						continue
					}
					dbSelectedQueries = append(dbSelectedQueries, sq)
				}
				var srvEngine storage.EngineKind
				if srvRec, okSrv := serverByID[dbRec.ServerID]; okSrv {
					srvEngine = srvRec.Engine
				}
				inferred := analyzer.InferDatabaseRelations(analyzer.InferRelationsInput{
					Engine:         srvEngine,
					ServerID:       dbRec.ServerID,
					Database:       dbRec,
					Objects:        dbObjs,
					Columns:        dbCols,
					ForeignKeys:    dbFKs,
					Routines:       selectedRtsByDB[dbID],
					SavedQueries:   dbSelectedQueries,
					Dependencies:   deps,
					DismissedKeys:  dismissed,
					FocusObjectIDs: focusSet,
				})
				ds.InferredRelations = append(ds.InferredRelations, inferred...)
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
			links, err := st.ListExternalLinks(ctx, srv.ID)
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

	for dbID := range relevantDBSet {
		if db, ok := dbByID[dbID]; ok && db.ServerID != "" {
			relevantSrvSet[db.ServerID] = struct{}{}
		}
		refs, err := st.ListCodeReferences(ctx, dbID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.CodeReferences = append(ds.CodeReferences, refs...)
	}
	for _, srv := range servers {
		links, err := st.ListExternalLinks(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.AllLinks = append(ds.AllLinks, links...)
		if req.RedactHosts {
			if prins, pErr := st.ListPrincipals(ctx, srv.ID); pErr == nil {
				ds.Principals = append(ds.Principals, prins...)
			}
		}
	}

	if req.IncludePermissions {
		for srvID := range relevantSrvSet {
			perms, err := st.ListPermissions(ctx, srvID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Permissions = append(ds.Permissions, perms...)
			snaps, err := st.ListSessionSnapshots(ctx, srvID)
			if err != nil {
				return exporter.ExportDataset{}, err
			}
			ds.Snapshots = append(ds.Snapshots, snaps...)
		}
	}

	return ds, nil
}

func (s *Service) buildExportDataset(ctx context.Context) (exporter.ExportDataset, error) {
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}
	deps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return exporter.ExportDataset{}, err
	}

	ds := exporter.ExportDataset{
		Servers:      servers,
		Databases:    dbs,
		Annotations:  anns,
		Dependencies: deps,
	}

	for _, srv := range servers {
		links, err := st.ListExternalLinks(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Links = append(ds.Links, links...)
		perms, err := st.ListPermissions(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Permissions = append(ds.Permissions, perms...)
		snaps, err := st.ListSessionSnapshots(ctx, srv.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Snapshots = append(ds.Snapshots, snaps...)
		if prins, pErr := st.ListPrincipals(ctx, srv.ID); pErr == nil {
			ds.Principals = append(ds.Principals, prins...)
		}
	}

	allObjIDs := make([]string, 0)
	for _, db := range dbs {
		objs, err := st.ListDBObjects(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Objects = append(ds.Objects, objs...)
		for _, obj := range objs {
			allObjIDs = append(allObjIDs, obj.ID)
		}
		fks, err := st.ListForeignKeys(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.ForeignKeys = append(ds.ForeignKeys, fks...)
		rts, err := st.ListRoutines(ctx, db.ID)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Routines = append(ds.Routines, rts...)
	}
	if len(allObjIDs) > 0 {
		cols, err := st.ListColumnsByObjectIDs(ctx, allObjIDs)
		if err != nil {
			return exporter.ExportDataset{}, err
		}
		ds.Columns = append(ds.Columns, cols...)
	}

	return ds, nil
}
