package app

import (
	"strings"
	"testing"
	"time"

	"tejonmap/internal/policy"
	"tejonmap/internal/reports"
	"tejonmap/internal/storage"
)

func TestReportsServiceMetaPreviewAndPolicyRedaction(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "sql-fin-01", Engine: storage.EngineMSSQL, Host: "10.55.66.77", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "fin_ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{
				ID: "db-fin", ServerID: srv.ID, Name: "FinanceDB", State: "ONLINE", Accessible: true, SizeMB: 512,
				MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 300, IndexMB: 62, LogMB: 100, DataFreeMB: 50}),
			},
			{ID: "db-sys", ServerID: srv.ID, Name: "master", State: "ONLINE", Accessible: true, SizeMB: 80},
			{ID: "db-gone", ServerID: srv.ID, Name: "OldGone", State: storage.DatabaseStateNotVisibleInLastScan, Accessible: false, SizeMB: 900},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-fin", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{
				ID: "o-ledger", DatabaseID: "db-fin", SchemaName: "dbo", Name: "Ledger", ObjectType: "table", RowEstimate: 5000,
				MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 250, DataMB: 200, IndexMB: 50}),
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "database", TargetID: "db-fin", ServerID: srv.ID, DatabaseID: "db-fin",
		Label: "FinanceDB", GroupName: "Port Finanzas", IsFavorite: true, Tags: []string{"db_status:active"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}

	meta, err := h.svc.GetReportCatalogMeta()
	if err != nil {
		t.Fatalf("GetReportCatalogMeta: %v", err)
	}
	if len(meta.Servers) != 1 || meta.Servers[0].TotalSizeMB != 512 {
		t.Fatalf("unexpected catalog meta servers: %+v", meta.Servers)
	}
	if len(meta.BookmarkGroups) != 1 || meta.BookmarkGroups[0] != "Port Finanzas" {
		t.Fatalf("unexpected bookmark groups: %+v", meta.BookmarkGroups)
	}

	prev, err := h.svc.PreviewCustomReport(reports.ReportRequest{
		Template: reports.TemplateInventory,
		Sections: reports.ReportSections{ExecutiveKPIs: true, DatabaseInventory: true, TopTables: true},
		Branding: reports.ReportBranding{Locale: "es"},
	})
	if err != nil {
		t.Fatalf("PreviewCustomReport: %v", err)
	}
	if prev.Summary.DatabasesCount != 1 || prev.Summary.TotalSizeMB != 512 || prev.Data.TotalTopTables != 1 {
		t.Fatalf("unexpected preview (system and hidden DBs must be excluded by default): %+v", prev)
	}

	// Enterprise policy must force redaction even when caller sends RedactHosts=false.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:               true,
		Source:               policy.SourceFile,
		EnforceHostRedaction: true,
	}))
	for _, format := range []string{reports.FormatHTML, reports.FormatCSV, reports.FormatMarkdown} {
		rep, err := h.svc.GenerateCustomReport(reports.ReportRequest{
			Template: reports.TemplateInventory,
			Sections: reports.ReportSections{ExecutiveKPIs: true, DatabaseInventory: true, TopTables: true},
			Branding: reports.ReportBranding{Format: format, Locale: "es", IncludeLogo: true, RedactHosts: false},
		})
		if err != nil {
			t.Fatalf("GenerateCustomReport(%s): %v", format, err)
		}
		if !rep.Summary.Redacted || !rep.Summary.PolicyForcedRedaction {
			t.Fatalf("expected policy forced redaction for %s: %+v", format, rep.Summary)
		}
		if strings.Contains(rep.Content, "sql-fin-01") || strings.Contains(rep.Content, "10.55.66.77") {
			t.Fatalf("report (%s) leaked server host/name under enforced policy", format)
		}
		if format == reports.FormatHTML && !strings.Contains(rep.Content, "data:image/png;base64,") {
			t.Fatalf("expected embedded TejonMap logo in HTML report")
		}
	}
}

func TestReportsPhase2PresetsAndLiveInactivityRisksJobs(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()
	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	h.svc.now = func() time.Time { return fixedNow }

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "sql-p2-01", Engine: storage.EngineMSSQL, Host: "10.77.88.99", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "ro_p2", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-active", ServerID: srv.ID, Name: "ActiveDB", State: "ONLINE", Accessible: true, SizeMB: 100},
			{ID: "db-idle", ServerID: srv.ID, Name: "IdleDB", State: "ONLINE", Accessible: true, SizeMB: 400},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "pr-sa", ServerID: srv.ID, Name: "ops_admin", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true},
		},
		ActivityKinds: []string{"job", "usage"},
		Activity: []storage.ActivityStatRecord{
			{
				ID: "j-fail", ServerID: srv.ID, Kind: "job", Name: "ETL_Load", Enabled: true,
				RunCount: 4, FailCount: 2, LastRunAt: "2026-12-22 05:00:00", LastFailedAt: "2026-12-22 05:00:00",
				LastStatus: "failed", LastError: "Connect 10.77.88.99 failed password=LeakJobPwd!",
			},
		},
		UsageStats: []storage.ObjectUsageStatRecord{
			{
				ID: "u-act", ServerID: srv.ID, Scope: "database", DatabaseName: "ActiveDB",
				LastWriteAt: "2026-12-20 10:00:00", WriteOps: 15, StatsSince: "2026-10-01 00:00:00",
				CapturedAt: "2026-12-22T10:00:00Z",
			},
			{
				ID: "u-idle", ServerID: srv.ID, Scope: "database", DatabaseName: "IdleDB",
				LastWriteAt: "2026-08-01 10:00:00", WriteOps: 5, StatsSince: "2026-07-01 00:00:00",
				CapturedAt: "2026-12-22T10:00:00Z",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	// Presets CRUD
	saved, err := h.svc.SaveReportPreset(SaveReportPresetRequest{
		Name:        "Auditoría Limpieza 90d",
		Description: "Solo BD inactivas >90 días",
		Config: reports.ReportRequest{
			Template: reports.TemplateCleanup,
			Scope:    reports.ReportScope{MinInactiveDays: 90},
			Sections: reports.ReportSections{
				ExecutiveKPIs: true, DatabaseInventory: true, CleanupCandidates: true, AccessRisks: true, FailingJobs: true,
			},
			Branding: reports.ReportBranding{Format: reports.FormatHTML, Locale: "es", RedactHosts: true},
		},
	})
	if err != nil {
		t.Fatalf("SaveReportPreset: %v", err)
	}
	list, err := h.svc.ListReportPresets()
	if err != nil || len(list) != 1 || list[0].ID != saved.ID {
		t.Fatalf("ListReportPresets: %+v err=%v", list, err)
	}

	// Live preview & scrubbed generation
	prev, err := h.svc.PreviewCustomReport(reports.ReportRequest{
		Template: reports.TemplateCleanup,
		Scope:    reports.ReportScope{MinInactiveDays: 90},
		Sections: reports.ReportSections{
			ExecutiveKPIs: true, DatabaseInventory: true, CleanupCandidates: true, AccessRisks: true, FailingJobs: true,
		},
		Branding: reports.ReportBranding{Locale: "es"},
	})
	if err != nil {
		t.Fatalf("PreviewCustomReport: %v", err)
	}
	if prev.Summary.DatabasesCount != 1 || prev.Data.Databases[0].DatabaseName != "IdleDB" {
		t.Fatalf("expected only IdleDB for MinInactiveDays=90, got %+v", prev.Data.Databases)
	}
	if prev.Summary.AccessRiskCount != 1 || prev.Summary.FailingJobCount != 1 {
		t.Fatalf("expected 1 risk and 1 failing job, got %+v", prev.Summary)
	}

	rep, err := h.svc.GenerateCustomReport(reports.ReportRequest{
		Template: reports.TemplateCustom,
		Sections: reports.ReportSections{AccessRisks: true, FailingJobs: true},
		Branding: reports.ReportBranding{Format: reports.FormatHTML, Locale: "es", RedactHosts: true},
	})
	if err != nil {
		t.Fatalf("GenerateCustomReport: %v", err)
	}
	for _, tok := range []string{"LeakJobPwd!", "10.77.88.99", "sql-p2-01", "ops_admin"} {
		if strings.Contains(strings.ToLower(rep.Content), strings.ToLower(tok)) {
			t.Fatalf("live report leaked %q", tok)
		}
	}

	if err := h.svc.DeleteReportPreset(saved.ID); err != nil {
		t.Fatalf("DeleteReportPreset: %v", err)
	}
	if list, _ = h.svc.ListReportPresets(); len(list) != 0 {
		t.Fatalf("expected presets empty after delete, got %+v", list)
	}

	// Locked vault rejects preset bindings.
	h.svc.vault.Lock()
	if _, err := h.svc.ListReportPresets(); err == nil {
		t.Fatalf("expected locked vault error on ListReportPresets")
	}
	if _, err := h.svc.SaveReportPreset(SaveReportPresetRequest{Name: "X"}); err == nil {
		t.Fatalf("expected locked vault error on SaveReportPreset")
	}
	if err := h.svc.DeleteReportPreset("id"); err == nil {
		t.Fatalf("expected locked vault error on DeleteReportPreset")
	}
}

func TestPR2AppReportsG16ParityAndG17FailClosed(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "sql-g16-01", Engine: storage.EngineMSSQL, Host: "10.88.0.5", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "ro_g16", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-g16", ServerID: srv.ID, Name: "CoreDB", State: "ONLINE", Accessible: true, SizeMB: 100},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "p-ra", ServerID: srv.ID, Name: "sec_reader", PrincipalType: "SQL_LOGIN"},
			{ID: "p-u1", ServerID: srv.ID, DatabaseID: "db-g16", Name: "etl_writer", PrincipalType: "SQL_USER"},
			{ID: "r-dw", ServerID: srv.ID, DatabaseID: "db-g16", Name: "db_datawriter", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-dw", ServerID: srv.ID, MemberPrincipalID: "p-u1", RolePrincipalID: "r-dw"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-ra", ServerID: srv.ID, PrincipalID: "p-ra", ScopeType: "SERVER", PermissionName: "SELECT ALL USER SECURABLES", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	prev, err := h.svc.PreviewCustomReport(reports.ReportRequest{
		Template: reports.TemplateCustom,
		Sections: reports.ReportSections{AccessRisks: true, AccessAccounts: true},
		Branding: reports.ReportBranding{Locale: "es"},
	})
	if err != nil {
		t.Fatalf("PreviewCustomReport: %v", err)
	}
	var sawWriter, sawReadAll bool
	for _, r := range prev.Data.AccessRisks {
		if r.PrincipalName == "etl_writer" && r.RiskCode == "write_no_custodian" {
			sawWriter = true
		}
		if r.PrincipalName == "sec_reader" {
			sawReadAll = true
		}
	}
	if !sawWriter || sawReadAll {
		t.Fatalf("G16 app parity FAIL: sawWriter=%v sawReadAll=%v risks=%+v", sawWriter, sawReadAll, prev.Data.AccessRisks)
	}

	// G17: buildCatalogRedactor must fail closed on DB read error instead of returning an empty redactor.
	_ = h.store.Close()
	if _, err := h.svc.buildCatalogRedactor(ctx); err == nil {
		t.Fatalf("G17 FAIL: expected buildCatalogRedactor to fail closed when store is closed")
	}
}

func TestG35ReportDatasetCacheReusedAcrossOptionsAndInvalidatedOnWrite(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "sql-cache-01", Engine: storage.EngineMSSQL, Host: "10.1.2.3", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-c1", ServerID: srv.ID, Name: "ERP", State: "ONLINE", Accessible: true, SizeMB: 100},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	req1 := reports.ReportRequest{
		Template: reports.TemplateInventory,
		Sections: reports.ReportSections{ExecutiveKPIs: true, DatabaseInventory: true},
		Branding: reports.ReportBranding{Locale: "es"},
	}
	req2 := reports.ReportRequest{
		Template: reports.TemplateCleanup,
		Sections: reports.ReportSections{ExecutiveKPIs: true, CleanupCandidates: true},
		Branding: reports.ReportBranding{Locale: "es", Format: reports.FormatMarkdown},
	}

	before := h.svc.reportDatasetBuilds.Load()
	if _, err := h.svc.PreviewCustomReport(req1); err != nil {
		t.Fatalf("PreviewCustomReport(1): %v", err)
	}
	if _, err := h.svc.PreviewCustomReport(req2); err != nil {
		t.Fatalf("PreviewCustomReport(2): %v", err)
	}
	if _, err := h.svc.GenerateCustomReport(req2); err != nil {
		t.Fatalf("GenerateCustomReport(2): %v", err)
	}
	if got := h.svc.reportDatasetBuilds.Load() - before; got != 1 {
		t.Fatalf("G35: expected 1 report dataset build across preview/option-change/generate, got %d", got)
	}

	// Any store write must invalidate the cache.
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "database", TargetID: "db-c1", ServerID: srv.ID, DatabaseID: "db-c1",
		Label: "ERP", IsFavorite: true, Tags: []string{"db_status:active"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}
	if _, err := h.svc.PreviewCustomReport(req1); err != nil {
		t.Fatalf("PreviewCustomReport after write: %v", err)
	}
	if got := h.svc.reportDatasetBuilds.Load() - before; got != 2 {
		t.Fatalf("G35: expected rebuild after catalog write (want 2, got %d)", got)
	}

	// Explicit GetReportCatalogMeta reload also invalidates the cache.
	if _, err := h.svc.GetReportCatalogMeta(); err != nil {
		t.Fatalf("GetReportCatalogMeta: %v", err)
	}
	if _, err := h.svc.PreviewCustomReport(req1); err != nil {
		t.Fatalf("PreviewCustomReport after meta reload: %v", err)
	}
	if got := h.svc.reportDatasetBuilds.Load() - before; got != 3 {
		t.Fatalf("G35: expected rebuild after GetReportCatalogMeta (want 3, got %d)", got)
	}
}
