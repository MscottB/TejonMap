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
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("external links unavailable (%s): %v", srv.Name, err))
		}
		if sessions, err := st.ListSessionSnapshots(ctx, srv.ID); err == nil {
			ds.Sessions = append(ds.Sessions, sessions...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("sessions unavailable (%s): %v", srv.Name, err))
		}
		if prins, err := st.ListPrincipals(ctx, srv.ID); err == nil {
			ds.Principals = append(ds.Principals, prins...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("principals unavailable (%s): %v", srv.Name, err))
		}
		if perms, err := st.ListPermissions(ctx, srv.ID); err == nil {
			ds.Permissions = append(ds.Permissions, perms...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("permissions unavailable (%s): %v", srv.Name, err))
		}
		if mems, err := st.ListMemberships(ctx, srv.ID); err == nil {
			ds.Memberships = append(ds.Memberships, mems...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("memberships unavailable (%s): %v", srv.Name, err))
		}
		if actStats, err := st.ListActivityStats(ctx, srv.ID); err == nil {
			ds.ActivityStats = append(ds.ActivityStats, actStats...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("activity stats unavailable (%s): %v", srv.Name, err))
		}
		if evalAcc, err := s.evaluateServerAccessForReport(ctx, srv.ID); err == nil {
			ds.EvaluatedAccess = append(ds.EvaluatedAccess, evalAcc...)
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("access governance evaluation unavailable (%s): %v", srv.Name, err))
		}
	}
	ds.ActivityByDBID = make(map[string]storage.DatabaseActivitySummary, len(dbs))
	dbsBySrv := make(map[string][]storage.DatabaseRecord, len(servers))
	for _, db := range dbs {
		dbsBySrv[db.ServerID] = append(dbsBySrv[db.ServerID], db)
	}
	now := s.currentTime()
	for srvID, srvDBs := range dbsBySrv {
		byID, _, actWarnings, actErr := loadAndBuildServerDatabaseActivity(ctx, st, srvID, srvDBs, now)
		if actErr != nil {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("database activity unavailable (%s): %v", srvID, actErr))
			continue
		}
		ds.DataWarnings = append(ds.DataWarnings, actWarnings...)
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
		} else {
			ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("code references unavailable (%s): %v", db.Name, err))
		}
	}
	if manualLinks, err := st.ListManualLinks(ctx); err == nil {
		ds.ManualLinks = manualLinks
	} else {
		ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("manual links unavailable: %v", err))
	}
	if usage, err := st.ListAllDatabaseUsageStats(ctx); err == nil {
		ds.UsageStats = usage
	} else {
		ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("usage stats unavailable: %v", err))
	}
	if anns, err := st.ListAnnotations(ctx, "", ""); err == nil {
		ds.Annotations = anns
	} else {
		ds.DataWarnings = append(ds.DataWarnings, fmt.Sprintf("annotations unavailable: %v", err))
	}
	if ds.PolicyForcedRedaction {
		red, err := s.buildCatalogRedactor(ctx)
		if err != nil {
			return reports.Dataset{}, fmt.Errorf("cannot build anonymization redactor: %w", err)
		}
		ds.Redactor = red
	}
	return ds, nil
}

type cachedReportDataset struct {
	store                 *storage.Store
	writeSeq              uint64
	workspaceName         string
	policyForcedRedaction bool
	ds                    reports.Dataset
}

func (s *Service) clearReportCache() {
	s.reportMu.Lock()
	s.reportCache = nil
	s.reportMu.Unlock()
}

func (s *Service) getOrBuildReportDataset(ctx context.Context, needRedactor bool) (reports.Dataset, error) {
	st := s.activeStore()
	writeSeq := st.WriteSeq()
	_, wsName := s.activeWorkspaceMetaLocked(ctx)
	polForce := s.currentPolicy().EnforceHostRedaction

	s.reportMu.Lock()
	cached := s.reportCache
	s.reportMu.Unlock()

	var ds reports.Dataset
	if cached != nil &&
		cached.store == st &&
		cached.writeSeq == writeSeq &&
		cached.workspaceName == wsName &&
		cached.policyForcedRedaction == polForce {
		ds = cached.ds
	} else {
		built, err := s.buildReportDataset(ctx, true)
		if err != nil {
			return reports.Dataset{}, err
		}
		s.reportDatasetBuilds.Add(1)
		ds = built
		s.reportMu.Lock()
		s.reportCache = &cachedReportDataset{
			store:                 st,
			writeSeq:              writeSeq,
			workspaceName:         wsName,
			policyForcedRedaction: polForce,
			ds:                    built,
		}
		s.reportMu.Unlock()
	}

	ds.GeneratedAt = s.currentTime().Format(time.RFC3339)
	if needRedactor && ds.Redactor == nil {
		red, err := s.buildCatalogRedactor(ctx)
		if err != nil {
			return reports.Dataset{}, fmt.Errorf("cannot build anonymization redactor: %w", err)
		}
		ds.Redactor = red
		s.reportMu.Lock()
		if s.reportCache != nil && s.reportCache.store == st && s.reportCache.writeSeq == writeSeq {
			s.reportCache.ds.Redactor = red
		}
		s.reportMu.Unlock()
	}
	return ds, nil
}

// GetReportCatalogMeta returns lightweight server, database, application, and bookmark-group options for Reports UI.
func (s *Service) GetReportCatalogMeta() (reports.CatalogMeta, error) {
	if err := s.requireUnlocked(); err != nil {
		return reports.CatalogMeta{}, err
	}
	s.clearReportCache()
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
	ds, err := s.getOrBuildReportDataset(s.baseContext(), req.Branding.RedactHosts)
	if err != nil {
		return reports.ReportPreview{}, err
	}
	return reports.BuildReportPreview(ds, req), nil
}

// GenerateCustomReport renders the full customizable report as HTML, CSV, or Markdown.
func (s *Service) GenerateCustomReport(req reports.ReportRequest) (reports.GeneratedReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return reports.GeneratedReport{}, err
	}
	ds, err := s.getOrBuildReportDataset(s.baseContext(), req.Branding.RedactHosts)
	if err != nil {
		return reports.GeneratedReport{}, err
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
