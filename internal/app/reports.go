package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"tejonmap/internal/buildinfo"
	"tejonmap/internal/reports"
	"tejonmap/internal/storage"
)

func (s *Service) buildReportDataset(ctx context.Context, includeObjects bool) (reports.Dataset, error) {
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return reports.Dataset{}, fmt.Errorf("list servers for report: %w", err)
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return reports.Dataset{}, fmt.Errorf("list databases for report: %w", err)
	}
	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return reports.Dataset{}, fmt.Errorf("list applications for report: %w", err)
	}
	appAssets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return reports.Dataset{}, fmt.Errorf("list application assets for report: %w", err)
	}
	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return reports.Dataset{}, fmt.Errorf("list bookmarks for report: %w", err)
	}

	_, wsName := s.activeWorkspaceMetaLocked(ctx)
	ds := reports.Dataset{
		Servers:               servers,
		Databases:             dbs,
		Applications:          apps,
		ApplicationAssets:     appAssets,
		Bookmarks:             bookmarks,
		WorkspaceName:         wsName,
		AppVersion:            buildinfo.FormatDisplay(buildinfo.Current()),
		PolicyForcedRedaction: s.currentPolicy().EnforceHostRedaction,
		GeneratedAt:           s.currentTime().Format(time.RFC3339),
	}
	if !includeObjects {
		return ds, nil
	}

	ds.ObjectsByDB = make(map[string][]storage.DBObjectRecord, len(dbs))
	ds.ColumnsByObj = make(map[string][]storage.ColumnRecord)
	ds.RoutinesByDB = make(map[string][]storage.RoutineRecord, len(dbs))

	allObjIDs := make([]string, 0)
	for _, srv := range servers {
		objs, err := st.ListDBObjectsByServer(ctx, srv.ID)
		if err != nil {
			return reports.Dataset{}, fmt.Errorf("list db objects for report: %w", err)
		}
		for _, o := range objs {
			ds.ObjectsByDB[o.DatabaseID] = append(ds.ObjectsByDB[o.DatabaseID], o)
			if o.ParentObjectID == "" {
				allObjIDs = append(allObjIDs, o.ID)
			}
		}
		rts, err := st.ListRoutinesMetadataByServer(ctx, srv.ID)
		if err != nil {
			return reports.Dataset{}, fmt.Errorf("list routines for report: %w", err)
		}
		for _, rt := range rts {
			ds.RoutinesByDB[rt.DatabaseID] = append(ds.RoutinesByDB[rt.DatabaseID], rt)
		}
		if links, err := st.ListExternalLinks(ctx, srv.ID); err == nil {
			ds.ExternalLinks = append(ds.ExternalLinks, links...)
		}
		if sessions, err := st.ListSessionSnapshots(ctx, srv.ID); err == nil {
			ds.Sessions = append(ds.Sessions, sessions...)
		}
		if prins, err := st.ListPrincipals(ctx, srv.ID); err == nil {
			ds.Principals = append(ds.Principals, prins...)
		}
		if perms, err := st.ListPermissions(ctx, srv.ID); err == nil {
			ds.Permissions = append(ds.Permissions, perms...)
		}
		if mems, err := st.ListMemberships(ctx, srv.ID); err == nil {
			ds.Memberships = append(ds.Memberships, mems...)
		}
		if actStats, err := st.ListActivityStats(ctx, srv.ID); err == nil {
			ds.ActivityStats = append(ds.ActivityStats, actStats...)
		}
	}
	ds.ActivityByDBID = make(map[string]storage.DatabaseActivitySummary, len(dbs))
	dbsBySrv := make(map[string][]storage.DatabaseRecord, len(servers))
	for _, db := range dbs {
		dbsBySrv[db.ServerID] = append(dbsBySrv[db.ServerID], db)
	}
	now := s.currentTime()
	for srvID, srvDBs := range dbsBySrv {
		byID, _, actErr := loadAndBuildServerDatabaseActivity(ctx, st, srvID, srvDBs, now)
		if actErr != nil {
			continue
		}
		for dbID, summary := range byID {
			ds.ActivityByDBID[dbID] = summary
		}
	}
	if len(allObjIDs) > 0 {
		cols, err := st.ListColumnsByObjectIDs(ctx, allObjIDs)
		if err != nil {
			return reports.Dataset{}, fmt.Errorf("list columns for report: %w", err)
		}
		for _, c := range cols {
			ds.ColumnsByObj[c.ObjectID] = append(ds.ColumnsByObj[c.ObjectID], c)
		}
	}
	for _, db := range dbs {
		if refs, err := st.ListCodeReferences(ctx, db.ID); err == nil {
			ds.CodeReferences = append(ds.CodeReferences, refs...)
		}
	}
	if manualLinks, err := st.ListManualLinks(ctx); err == nil {
		ds.ManualLinks = manualLinks
	}
	if usage, err := st.ListAllDatabaseUsageStats(ctx); err == nil {
		ds.UsageStats = usage
	}
	if anns, err := st.ListAnnotations(ctx, "", ""); err == nil {
		ds.Annotations = anns
	}
	if ds.PolicyForcedRedaction {
		ds.Redactor = s.buildCatalogRedactor(ctx)
	}
	return ds, nil
}

// GetReportCatalogMeta returns lightweight server, database, application, and bookmark-group options for Reports UI.
func (s *Service) GetReportCatalogMeta() (reports.CatalogMeta, error) {
	if err := s.requireUnlocked(); err != nil {
		return reports.CatalogMeta{}, err
	}
	ds, err := s.buildReportDataset(s.baseContext(), false)
	if err != nil {
		return reports.CatalogMeta{}, err
	}
	return reports.BuildCatalogMeta(ds), nil
}

// PreviewCustomReport computes KPIs and capped preview rows for the requested report configuration.
func (s *Service) PreviewCustomReport(req reports.ReportRequest) (reports.ReportPreview, error) {
	if err := s.requireUnlocked(); err != nil {
		return reports.ReportPreview{}, err
	}
	ctx := s.baseContext()
	ds, err := s.buildReportDataset(ctx, true)
	if err != nil {
		return reports.ReportPreview{}, err
	}
	if req.Branding.RedactHosts && ds.Redactor == nil {
		ds.Redactor = s.buildCatalogRedactor(ctx)
	}
	return reports.BuildReportPreview(ds, req), nil
}

// GenerateCustomReport renders the full customizable report as HTML, CSV, or Markdown.
func (s *Service) GenerateCustomReport(req reports.ReportRequest) (reports.GeneratedReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return reports.GeneratedReport{}, err
	}
	ctx := s.baseContext()
	ds, err := s.buildReportDataset(ctx, true)
	if err != nil {
		return reports.GeneratedReport{}, err
	}
	if req.Branding.RedactHosts && ds.Redactor == nil {
		ds.Redactor = s.buildCatalogRedactor(ctx)
	}
	return reports.GenerateReport(ds, req), nil
}

// SaveReportPresetRequest carries a user-defined report preset to persist in SQLite.
type SaveReportPresetRequest struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Config      reports.ReportRequest `json:"config"`
}

// ListReportPresets returns all saved report presets in the active workspace.
func (s *Service) ListReportPresets() ([]storage.ReportPresetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListReportPresets(s.baseContext())
}

// SaveReportPreset normalizes and persists a reusable custom report configuration.
func (s *Service) SaveReportPreset(req SaveReportPresetRequest) (storage.ReportPresetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.ReportPresetRecord{}, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return storage.ReportPresetRecord{}, errors.New("preset name is required")
	}
	norm := reports.NormalizeRequest(req.Config)
	raw, err := json.Marshal(norm)
	if err != nil {
		return storage.ReportPresetRecord{}, fmt.Errorf("marshal report preset config: %w", err)
	}
	return s.activeStore().SaveReportPreset(s.baseContext(), storage.ReportPresetRecord{
		ID:          strings.TrimSpace(req.ID),
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		ConfigJSON:  string(raw),
	})
}

// DeleteReportPreset deletes a saved report preset by ID.
func (s *Service) DeleteReportPreset(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.activeStore().DeleteReportPreset(s.baseContext(), id)
}
