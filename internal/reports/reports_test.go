package reports

import (
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func sampleDataset() Dataset {
	return Dataset{
		WorkspaceName: "Producción",
		AppVersion:    "2.36.0",
		GeneratedAt:   "2026-12-22T12:00:00Z",
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-PROD-01", Engine: storage.EngineMSSQL, Host: "10.20.30.40", Port: 1433, InstanceName: "CORPINST", Username: "svc_tejon_ro", EngineVersion: "16.0"},
			{ID: "srv-2", Name: "PG-DWH-02", Engine: storage.EnginePostgres, Host: "pg-dwh.corp.local", Port: 5432, Username: "dwh_reader", EngineVersion: "16.2"},
		},
		Databases: []storage.DatabaseRecord{
			{
				ID: "db-erp", ServerID: "srv-1", Name: "ERP_Core", State: "ONLINE", Accessible: true, Owner: "CORP\\erp_owner", SizeMB: 1024,
				MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 600, IndexMB: 120, LogMB: 204, DataFreeMB: 100}),
				LastSeenAt:   "2026-12-22T11:00:00Z",
			},
			{
				ID: "db-old", ServerID: "srv-1", Name: "Legacy_2018", State: "ONLINE", Accessible: true, Owner: "sa", SizeMB: 300,
				MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 100, IndexMB: 10, LogMB: 150, DataFreeMB: 40}),
			},
			{
				ID: "db-sys", ServerID: "srv-1", Name: "master", State: "ONLINE", Accessible: true, SizeMB: 99,
			},
			{
				ID: "db-hidden", ServerID: "srv-1", Name: "DroppedDB", State: storage.DatabaseStateNotVisibleInLastScan, Accessible: false, SizeMB: 500,
			},
			{
				ID: "db-pg", ServerID: "srv-2", Name: "analytics_dwh", State: "ONLINE", Accessible: true, Owner: "analytics_admin", SizeMB: 256,
				MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 200, IndexMB: 56}),
			},
		},
		ObjectsByDB: map[string][]storage.DBObjectRecord{
			"db-erp": {
				{
					ID: "o-docs", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Invoices", ObjectType: "table", RowEstimate: 10000,
					MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 500, DataMB: 120, IndexMB: 30, LobMB: 340, DataFreeMB: 10}),
				},
				{
					ID: "o-bad", DatabaseID: "db-erp", SchemaName: "dbo", Name: "=CMD|' /C calc'!A0", ObjectType: "table", RowEstimate: 50,
					MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 2, DataMB: 2}),
				},
			},
			"db-pg": {
				{
					ID: "o-ev", DatabaseID: "db-pg", SchemaName: "public", Name: "events", ObjectType: "table", RowEstimate: 1048576,
					MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 200, DataMB: 150, IndexMB: 50, ColumnAvgWidth: map[string]int{"payload": 128}}),
				},
			},
		},
		ColumnsByObj: map[string][]storage.ColumnRecord{
			"o-docs": {
				{ID: "c1", ObjectID: "o-docs", Name: "id", DataType: "int", IsPK: true},
				{ID: "c2", ObjectID: "o-docs", Name: "pdf_blob", DataType: "varbinary(max)"},
			},
			"o-bad": {
				{ID: "c3", ObjectID: "o-bad", Name: "code", DataType: "varchar(50)"},
			},
			"o-ev": {
				{ID: "c4", ObjectID: "o-ev", Name: "id", DataType: "bigint", IsPK: true},
				{ID: "c5", ObjectID: "o-ev", Name: "payload", DataType: "jsonb"},
			},
		},
		RoutinesByDB: map[string][]storage.RoutineRecord{
			"db-erp": {
				{ID: "r1", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_Secret", RoutineType: "procedure", IsEncrypted: true},
				{ID: "r2", DatabaseID: "db-erp", SchemaName: "dbo", Name: "trg_Inv", RoutineType: "trigger"},
			},
		},
		ExternalLinks: []storage.ExternalLinkRecord{
			{ID: "lnk1", SourceServerID: "srv-1", SourceDatabaseID: "db-erp", LinkType: "linked_server", Name: "HR_LINKED_99", TargetHost: "10.99.88.77", TargetDB: "HRDB", TargetRaw: "EXEC sp_addlinkedsrvlogin 'HR_LINKED_99','false',NULL,'sa','SuperSecretPass!'"},
		},
		CodeReferences: []storage.CodeReferenceRecord{
			{ID: "cr1", SourceDatabaseID: "db-erp", SourceRoutineOrObjectName: "dbo.sp_Load", TargetDBRaw: "Legacy_2018", TargetSchemaRaw: "dbo", TargetObjectRaw: "Hist", RefKind: "read"},
		},
		Applications: []storage.ApplicationRecord{
			{ID: "app-1", Name: "Portal Ventas", Criticality: "high", Owner: "ana.perez@corp.local"},
			{ID: "app-2", Name: "Facturación", Criticality: "medium"},
		},
		ApplicationAssets: []storage.ApplicationAssetRecord{
			{ApplicationID: "app-1", AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase("srv-1", "ERP_Core")},
			{ApplicationID: "app-2", AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase("srv-1", "ERP_Core")},
		},
		Bookmarks: []storage.CatalogBookmarkRecord{
			{TargetKind: "database", TargetID: "db-erp", ServerID: "srv-1", DatabaseID: "db-erp", IsFavorite: true, GroupName: "Port Q1", Tags: []string{"db_status:active"}},
			{TargetKind: "database", TargetID: "db-old", ServerID: "srv-1", DatabaseID: "db-old", Tags: []string{"db_status:deprecated"}},
		},
		Annotations: []storage.AnnotationRecord{
			{TargetKind: "database", TargetKey: storage.AnnotationKeyDatabase("srv-1", "ERP_Core"), Notes: "<script>alert(1)</script> Core password=MyDBPassword123", Source: "human"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "p1", ServerID: "srv-1", Name: "CORP\\jperez", PrincipalType: "WINDOWS_LOGIN", IsSuperuserOrSysadmin: true},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "pm1", ServerID: "srv-1", PrincipalID: "p1", PermissionName: "SELECT", State: "GRANT"},
			{ID: "pm2", ServerID: "srv-1", PrincipalID: "p1", PermissionName: "DELETE", State: "DENY"},
		},
		UsageStats: []storage.ObjectUsageStatRecord{
			{ServerID: "srv-1", Scope: "database", DatabaseName: "Legacy_2018", ReadOps: 0, WriteOps: 0, CapturedAt: "2026-12-22T10:00:00Z"},
		},
	}
}

func TestReportsTemplatesFiltersColumnsAndLogo(t *testing.T) {
	ds := sampleDataset()

	// Default inventory excludes system (master) and not-visible (DroppedDB).
	prev := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Sections: ReportSections{ExecutiveKPIs: true, DatabaseInventory: true},
		Branding: ReportBranding{Locale: "es", IncludeLogo: true},
	})
	if prev.Summary.DatabasesCount != 3 || prev.Summary.TotalSizeMB != 1580 {
		t.Fatalf("unexpected default scope KPIs: %+v", prev.Summary)
	}
	if prev.Summary.IdentifiedDBCount != 1 || prev.Summary.UnmappedDBCount != 2 {
		t.Fatalf("unexpected coverage KPIs: %+v", prev.Summary)
	}

	// Bookmark group + operational status + granular columns.
	rep := GenerateReport(ds, ReportRequest{
		Template: TemplateMigration,
		Scope:    ReportScope{Mode: ScopeBookmarkGroup, BookmarkGroup: "Port Q1"},
		Sections: ReportSections{
			ExecutiveKPIs:     true,
			DatabaseInventory: true,
			InventoryColumns:  []string{"database", "description", "size_total"},
			TopTables:         true,
			TopTablesLimit:    10,
			MigrationBlockers: true,
			CrossDependencies: true,
			AccessAccounts:    true,
		},
		Branding: ReportBranding{Format: FormatHTML, Locale: "es", IncludeLogo: true, Title: "Plan Port Q1 <img src=x onerror=alert(1)>"},
	})
	if !strings.Contains(rep.Content, "data:image/png;base64,") {
		t.Fatalf("expected embedded TejonMap logo in HTML when IncludeLogo=true")
	}
	if !strings.Contains(rep.Content, "&lt;script&gt;alert(1)&lt;/script&gt;") || strings.Contains(rep.Content, "<script>") || strings.Contains(rep.Content, "<img src=x") {
		t.Fatalf("HTML must escape user scripts and contain no <script> or unescaped HTML tags")
	}
	if strings.Contains(rep.Content, "MyDBPassword123") || strings.Contains(rep.Content, "SuperSecretPass!") {
		t.Fatalf("HTML leaked plaintext secret")
	}

	// IncludeLogo=false removes the embedded data URI.
	noLogo := GenerateReport(ds, ReportRequest{
		Template: TemplateInventory,
		Sections: ReportSections{DatabaseInventory: true},
		Branding: ReportBranding{Format: FormatHTML, IncludeLogo: false},
	})
	if strings.Contains(noLogo.Content, "data:image/png;base64,") {
		t.Fatalf("expected logo omitted when IncludeLogo=false")
	}

	// Cleanup template flags Legacy_2018 with inbound ref count = 1.
	cleanupCSV := GenerateReport(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{CleanupCandidates: true},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetCleanup, Locale: "es"},
	})
	if !strings.HasPrefix(cleanupCSV.Content, "\xef\xbb\xbf") {
		t.Fatalf("CSV must start with UTF-8 BOM")
	}
	if !strings.Contains(cleanupCSV.Content, "Legacy_2018") || !strings.Contains(cleanupCSV.Content, ",1,300.0000") {
		t.Fatalf("expected Legacy_2018 with inbound ref=1 in cleanup CSV:\n%s", cleanupCSV.Content)
	}

	// Formula neutralization on top tables CSV.
	tablesCSV := GenerateReport(ds, ReportRequest{
		Template: TemplateMigration,
		Sections: ReportSections{TopTables: true},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetTopTables},
	})
	if !strings.Contains(tablesCSV.Content, "'=CMD|") {
		t.Fatalf("expected formula neutralization in CSV:\n%s", tablesCSV.Content)
	}

	// Inventory CSV respects exact requested columns.
	invCSV := GenerateReport(ds, ReportRequest{
		Template: TemplateInventory,
		Scope:    ReportScope{Mode: ScopeApplication, ApplicationID: "app-1"},
		Sections: ReportSections{DatabaseInventory: true, InventoryColumns: []string{"database", "size_total"}},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetInventory},
	})
	lines := strings.Split(strings.TrimPrefix(invCSV.Content, "\xef\xbb\xbf"), "\r\n")
	if lines[0] != "Base de datos,Size_MB" || !strings.HasPrefix(lines[1], "ERP_Core,1024.0000") {
		t.Fatalf("unexpected inventory CSV columns/rows: %q", lines)
	}
}

func TestReportsStrictPrivacyRedactionAllFormats(t *testing.T) {
	ds := sampleDataset()
	forbidden := []string{
		"SQL-PROD-01",
		"PG-DWH-02",
		"10.20.30.40",
		"pg-dwh.corp.local",
		"CORPINST",
		"svc_tejon_ro",
		"dwh_reader",
		"HR_LINKED_99",
		"10.99.88.77",
		"SuperSecretPass!",
		"MyDBPassword123",
		"jperez",
		"ana.perez@corp.local",
	}

	for _, format := range []string{FormatHTML, FormatMarkdown} {
		rep := GenerateReport(ds, ReportRequest{
			Template: TemplateMigration,
			Sections: ReportSections{
				ExecutiveKPIs:     true,
				DatabaseInventory: true,
				InventoryColumns:  AllInventoryColumns,
				TopTables:         true,
				MigrationBlockers: true,
				CrossDependencies: true,
				AccessAccounts:    true,
				CleanupCandidates: true,
			},
			Branding: ReportBranding{
				Format:      format,
				Locale:      "es",
				IncludeLogo: true,
				RedactHosts: true,
				Title:       "Reporte SQL-PROD-01",
				Subtitle:    "Preparado por ana.perez@corp.local",
			},
		})
		for _, tok := range forbidden {
			if strings.Contains(strings.ToLower(rep.Content), strings.ToLower(tok)) {
				t.Fatalf("format=%s leaked forbidden token %q", format, tok)
			}
		}
	}

	for _, target := range []string{CSVTargetInventory, CSVTargetTopTables, CSVTargetCleanup, CSVTargetBlockers, CSVTargetDependencies, CSVTargetAccounts} {
		rep := GenerateReport(ds, ReportRequest{
			Template: TemplateMigration,
			Sections: ReportSections{
				ExecutiveKPIs:     true,
				DatabaseInventory: true,
				InventoryColumns:  AllInventoryColumns,
				TopTables:         true,
				MigrationBlockers: true,
				CrossDependencies: true,
				AccessAccounts:    true,
				CleanupCandidates: true,
			},
			Branding: ReportBranding{
				Format:      FormatCSV,
				CSVTarget:   target,
				RedactHosts: true,
			},
		})
		for _, tok := range forbidden {
			if strings.Contains(strings.ToLower(rep.Content), strings.ToLower(tok)) {
				t.Fatalf("csv target=%s leaked forbidden token %q", target, tok)
			}
		}
	}
}

func TestReportsPhase2InactivityAccessRisksAndFailingJobs(t *testing.T) {
	ds := sampleDataset()
	ds.ActivityByDBID = map[string]storage.DatabaseActivitySummary{
		"db-erp": {
			Verdict:           storage.ActivityVerdictActive,
			LastActivityAt:    "2026-12-21 10:00:00",
			DaysSinceActivity: 1,
			ObservationSince:  "2026-10-01 00:00:00",
		},
		"db-old": {
			Verdict:               storage.ActivityVerdictQuiet,
			LastActivityAt:        "2026-08-01 08:00:00",
			DaysSinceActivity:     143,
			ObservationSince:      "2026-12-20 00:00:00",
			RestartedAfterLastUse: true,
			InboundRefs:           1,
		},
		"db-pg": {
			Verdict:           storage.ActivityVerdictShortWindow,
			DaysSinceActivity: -1,
			ObservationSince:  "2026-12-21 00:00:00",
		},
	}
	ds.Principals = append(ds.Principals,
		storage.PrincipalRecord{ID: "p-write", ServerID: "srv-1", DatabaseID: "db-erp", Name: "etl_writer", PrincipalType: "SQL_USER"},
		storage.PrincipalRecord{ID: "p-disabled", ServerID: "srv-1", Name: "old_sa_clone", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true, IsDisabled: true},
		storage.PrincipalRecord{ID: "p-role", ServerID: "srv-1", Name: "db_reader_custom", PrincipalType: "DATABASE_ROLE"},
	)
	ds.Permissions = append(ds.Permissions,
		storage.PermissionRecord{ID: "pm-w1", ServerID: "srv-1", DatabaseID: "db-erp", PrincipalID: "p-write", PermissionName: "INSERT", State: "GRANT"},
	)
	ds.ActivityStats = []storage.ActivityStatRecord{
		{
			ID: "job-1", ServerID: "srv-1", Kind: "job", Name: "=NightlySync", Enabled: true,
			RunCount: 10, FailCount: 3, LastRunAt: "2026-12-22 02:00:00", LastFailedAt: "2026-12-22 02:00:00",
			LastStatus: "failed", LastError: "Login failed for 10.20.30.40 password=JobSecret99",
		},
		{
			ID: "job-ok", ServerID: "srv-1", Kind: "job", Name: "HealthyBackup", Enabled: true,
			RunCount: 10, FailCount: 0, LastStatus: "succeeded",
		},
	}

	// 1. MinInactiveDays filter keeps only Legacy_2018 (143d quiet) and excludes ERP_Core (1d active) and analytics_dwh (short_window).
	prev := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Scope:    ReportScope{MinInactiveDays: 60},
		Sections: ReportSections{
			ExecutiveKPIs:     true,
			DatabaseInventory: true,
			InventoryColumns:  []string{"database", "last_use", "days_inactive"},
			CleanupCandidates: true,
			AccessRisks:       true,
			FailingJobs:       true,
		},
		Branding: ReportBranding{Locale: "es"},
	})
	if prev.Summary.DatabasesCount != 1 || prev.Data.Databases[0].DatabaseName != "Legacy_2018" {
		t.Fatalf("expected only Legacy_2018 with MinInactiveDays=60, got %+v", prev.Data.Databases)
	}
	if prev.Summary.IdleDBCount != 1 || prev.Summary.FailingJobCount != 1 {
		t.Fatalf("unexpected KPI counts: %+v", prev.Summary)
	}
	if len(prev.Data.Cleanup) != 1 || !strings.Contains(prev.Data.Cleanup[0].Reason, "143") || !strings.Contains(prev.Data.Cleanup[0].Reason, "motor reiniciado") {
		t.Fatalf("unexpected cleanup reason: %+v", prev.Data.Cleanup)
	}

	// 2. Full scope: short_window DB (analytics_dwh) MUST NOT be flagged as idle cleanup candidate.
	fullPrev := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{CleanupCandidates: true, AccessRisks: true, FailingJobs: true},
		Branding: ReportBranding{Locale: "es"},
	})
	for _, c := range fullPrev.Data.Cleanup {
		if c.DatabaseName == "analytics_dwh" {
			t.Fatalf("short_window DB must not be flagged as cleanup candidate: %+v", c)
		}
	}
	// Access risks: p1 (high, privileged_no_custodian), p-write (medium, write_no_custodian), p-disabled (low, disabled_privileged); pure role skipped.
	riskCodes := make(map[string]string)
	for _, r := range fullPrev.Data.AccessRisks {
		riskCodes[r.PrincipalName] = r.Severity + ":" + r.RiskCode
	}
	if riskCodes["CORP\\jperez"] != "high:privileged_no_custodian" {
		t.Fatalf("expected high privileged_no_custodian for jperez, got %+v", riskCodes)
	}
	if riskCodes["etl_writer"] != "medium:write_no_custodian" {
		t.Fatalf("expected medium write_no_custodian for etl_writer, got %+v", riskCodes)
	}
	if riskCodes["old_sa_clone"] != "low:disabled_privileged" {
		t.Fatalf("expected low disabled_privileged for old_sa_clone, got %+v", riskCodes)
	}
	if _, hasRole := riskCodes["db_reader_custom"]; hasRole {
		t.Fatalf("pure role definition must be excluded from access risks: %+v", riskCodes)
	}
	if len(fullPrev.Data.FailingJobs) != 1 || fullPrev.Data.FailingJobs[0].FailRatePct != 30 {
		t.Fatalf("unexpected failing jobs: %+v", fullPrev.Data.FailingJobs)
	}

	// 3. Redaction & sanitization in HTML, Markdown, and new CSV targets (including formula neutralization).
	for _, fmtName := range []string{FormatHTML, FormatMarkdown} {
		rep := GenerateReport(ds, ReportRequest{
			Template: TemplateCustom,
			Sections: ReportSections{DatabaseInventory: true, InventoryColumns: []string{"database", "last_use", "days_inactive"}, CleanupCandidates: true, AccessRisks: true, FailingJobs: true},
			Branding: ReportBranding{Format: fmtName, RedactHosts: true, Locale: "es"},
		})
		for _, tok := range []string{"JobSecret99", "10.20.30.40", "SQL-PROD-01", "jperez"} {
			if strings.Contains(strings.ToLower(rep.Content), strings.ToLower(tok)) {
				t.Fatalf("phase2 format=%s leaked %q", fmtName, tok)
			}
		}
	}
	risksCSV := GenerateReport(ds, ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{AccessRisks: true},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetAccessRisks, RedactHosts: true},
	})
	if !strings.Contains(risksCSV.Content, "Severity,Risk_Code,Server") || strings.Contains(risksCSV.Content, "jperez") {
		t.Fatalf("unexpected access_risks CSV:\n%s", risksCSV.Content)
	}
	jobsCSV := GenerateReport(ds, ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{FailingJobs: true},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetFailingJobs, RedactHosts: true},
	})
	if !strings.Contains(jobsCSV.Content, "'=NightlySync") || strings.Contains(jobsCSV.Content, "JobSecret99") || strings.Contains(jobsCSV.Content, "10.20.30.40") {
		t.Fatalf("unexpected failing_jobs CSV:\n%s", jobsCSV.Content)
	}
}

func TestReportsServerEndpointColumnsAndScopeLabels(t *testing.T) {
	ds := sampleDataset()

	// Default columns include last_use in Inventory and Migration templates.
	for _, tpl := range []string{TemplateInventory, TemplateMigration} {
		cols := DefaultInventoryColumns(tpl)
		found := false
		for _, c := range cols {
			if c == "last_use" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("template %s default columns missing last_use: %v", tpl, cols)
		}
	}

	// BuildCatalogMeta exposes host/port/instance on servers and server_host on databases.
	meta := BuildCatalogMeta(ds)
	if len(meta.Servers) != 2 {
		t.Fatalf("expected 2 servers in meta, got %d", len(meta.Servers))
	}
	var srv1Found bool
	for _, s := range meta.Servers {
		if s.ID == "srv-1" {
			srv1Found = s.Host == "10.20.30.40" && s.Port == 1433 && s.InstanceName == "CORPINST"
		}
	}
	if !srv1Found {
		t.Fatalf("expected srv-1 host/port/instance in catalog meta: %+v", meta.Servers)
	}

	// ScopeServers with empty ServerIDs means "all servers".
	allPrev := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope:    ReportScope{Mode: ScopeServers},
		Sections: ReportSections{DatabaseInventory: true},
		Branding: ReportBranding{Locale: "es"},
	})
	if allPrev.ScopeLabel != "Todos los servidores" || allPrev.Summary.DatabasesCount != 3 {
		t.Fatalf("expected all servers scope label and 3 DBs, got %q (%d)", allPrev.ScopeLabel, allPrev.Summary.DatabasesCount)
	}
	allPrevEN := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope:    ReportScope{Mode: ScopeServers},
		Sections: ReportSections{DatabaseInventory: true},
		Branding: ReportBranding{Locale: "en"},
	})
	if allPrevEN.ScopeLabel != "All servers" {
		t.Fatalf("expected EN all servers label, got %q", allPrevEN.ScopeLabel)
	}
	srv2Prev := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope:    ReportScope{Mode: ScopeServers, ServerIDs: []string{"srv-2"}},
		Sections: ReportSections{DatabaseInventory: true},
		Branding: ReportBranding{Locale: "es"},
	})
	if srv2Prev.Summary.DatabasesCount != 1 || srv2Prev.Data.Databases[0].DatabaseName != "analytics_dwh" {
		t.Fatalf("expected only srv-2 analytics_dwh, got %+v", srv2Prev.Data.Databases)
	}

	// Separate server_host, server_port, server_instance columns across HTML, Markdown, and CSV.
	cols := []string{"server", "server_host", "server_port", "server_instance", "database", "routines_count", "activity", "sessions"}
	htmlRep := GenerateReport(ds, ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{DatabaseInventory: true, InventoryColumns: cols},
		Branding: ReportBranding{Format: FormatHTML, Locale: "es"},
	})
	for _, want := range []string{"Host / IP", "Puerto", "Instancia", "Lecturas / Escrituras", "10.20.30.40", "1433", "CORPINST", "pg-dwh.corp.local", "5432", `title="Cantidad total de procedimientos almacenados`, `title="Conexiones activas hacia esta base de datos`} {
		if !strings.Contains(htmlRep.Content, want) {
			t.Fatalf("HTML report missing %q", want)
		}
	}
	mdRep := GenerateReport(ds, ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{DatabaseInventory: true, InventoryColumns: cols},
		Branding: ReportBranding{Format: FormatMarkdown, Locale: "en"},
	})
	if !strings.Contains(mdRep.Content, "Host / IP | Port | Instance") || !strings.Contains(mdRep.Content, "Reads / Writes") {
		t.Fatalf("Markdown report missing expected headers:\n%s", mdRep.Content)
	}

	// CSV outputs blank cell when port is 0 or instance is empty.
	dsNoPort := sampleDataset()
	dsNoPort.Servers[1].Port = 0
	csvRep := GenerateReport(dsNoPort, ReportRequest{
		Template: TemplateCustom,
		Scope:    ReportScope{Mode: ScopeServers, ServerIDs: []string{"srv-2"}},
		Sections: ReportSections{DatabaseInventory: true, InventoryColumns: []string{"server", "server_host", "server_port", "server_instance", "database"}},
		Branding: ReportBranding{Format: FormatCSV, CSVTarget: CSVTargetInventory, Locale: "es"},
	})
	lines := strings.Split(strings.TrimPrefix(csvRep.Content, "\xef\xbb\xbf"), "\r\n")
	if lines[0] != "Servidor,Host / IP,Puerto,Instancia,Base de datos" || lines[1] != "PG-DWH-02,pg-dwh.corp.local,,,analytics_dwh" {
		t.Fatalf("unexpected endpoint CSV: %q", lines)
	}
}

func TestReportsCleanupCriteriaDynamicScopeAndBreakdown(t *testing.T) {
	ds := sampleDataset()
	ds.ActivityByDBID = map[string]storage.DatabaseActivitySummary{
		"db-old": {
			Verdict:           storage.ActivityVerdictQuiet,
			LastActivityAt:    "2026-08-01 08:00:00",
			DaysSinceActivity: 143,
			ObservationSince:  "2026-12-01 00:00:00",
		},
	}

	// 1. Custom cleanup criteria: only unmapped DBs -> flags analytics_dwh and Legacy_2018 (both unmapped), skips ERP_Core.
	unmappedOnly := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{
			CleanupCandidates: true,
			CleanupCriteria: &CleanupCriteria{
				IncludeUnmapped: true,
			},
		},
		Branding: ReportBranding{Locale: "es"},
	})
	if unmappedOnly.Summary.CleanupCandidateCount != 2 {
		t.Fatalf("expected 2 unmapped cleanup candidates, got %d (%+v)", unmappedOnly.Summary.CleanupCandidateCount, unmappedOnly.Data.Cleanup)
	}
	for _, c := range unmappedOnly.Data.Cleanup {
		if c.DatabaseName == "ERP_Core" || !strings.Contains(c.Reason, "sin aplicación asignada") {
			t.Fatalf("unexpected cleanup candidate row: %+v", c)
		}
	}

	// 2. IdleDays threshold: 180 excludes 143d quiet Legacy_2018; 90 includes it.
	idle180 := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{
			CleanupCandidates: true,
			CleanupCriteria:   &CleanupCriteria{IncludeIdle: true, IdleDays: 180},
		},
	})
	if idle180.Summary.CleanupCandidateCount != 0 {
		t.Fatalf("expected 0 candidates when IdleDays=180 for 143d DB, got %+v", idle180.Data.Cleanup)
	}
	idle90 := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{
			CleanupCandidates: true,
			CleanupCriteria:   &CleanupCriteria{IncludeIdle: true, IdleDays: 90},
		},
	})
	if idle90.Summary.CleanupCandidateCount != 1 || idle90.Data.Cleanup[0].DatabaseName != "Legacy_2018" {
		t.Fatalf("expected Legacy_2018 when IdleDays=90, got %+v", idle90.Data.Cleanup)
	}

	// 3. MinReclaimMB=0 still does not flag databases with 0 free and 0 excess log.
	zeroFree := BuildReportPreview(ds, ReportRequest{
		Template: TemplateCleanup,
		Sections: ReportSections{
			CleanupCandidates: true,
			CleanupCriteria:   &CleanupCriteria{IncludeHighSpace: true, MinReclaimMB: 0},
		},
	})
	for _, c := range zeroFree.Data.Cleanup {
		if c.DatabaseName == "analytics_dwh" {
			t.Fatalf("0 free / 0 excess log DB must not be flagged even when MinReclaimMB=0: %+v", c)
		}
	}

	// 4. Dynamic scope label reflects all active filters (ES & EN) and redacts server names when requested.
	scopedES := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope: ReportScope{
			Mode:                ScopeAll,
			OperationalStatuses: []string{"deprecated"},
			OnlyUnmapped:        true,
			OnlyFavorites:       true,
			IncludeSystemDBs:    true,
		},
		Branding: ReportBranding{Locale: "es"},
	})
	for _, tok := range []string{"Todo el espacio de trabajo", "Estados: Obsoleta", "Solo sin app", "Solo favoritas", "+BD sistema"} {
		if !strings.Contains(scopedES.ScopeLabel, tok) {
			t.Fatalf("ES scope label missing %q: %q", tok, scopedES.ScopeLabel)
		}
	}
	scopedEN := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope: ReportScope{
			Mode:              ScopeAll,
			OnlyUnmapped:      true,
			IncludeNotVisible: true,
		},
		Branding: ReportBranding{Locale: "en"},
	})
	for _, tok := range []string{"Entire workspace", "Unmapped only", "+Not visible"} {
		if !strings.Contains(scopedEN.ScopeLabel, tok) {
			t.Fatalf("EN scope label missing %q: %q", tok, scopedEN.ScopeLabel)
		}
	}
	redactedSrv := BuildReportPreview(ds, ReportRequest{
		Template: TemplateInventory,
		Scope:    ReportScope{Mode: ScopeServers, ServerIDs: []string{"srv-1"}},
		Branding: ReportBranding{Locale: "es", RedactHosts: true},
	})
	if strings.Contains(redactedSrv.ScopeLabel, "SQL-PROD-01") || !strings.HasPrefix(redactedSrv.ScopeLabel, "Servidor: ") {
		t.Fatalf("expected redacted single-server scope label, got %q", redactedSrv.ScopeLabel)
	}

	// 5. Markdown breakdown row & HTML reclaimable KPI tooltip.
	mdRep := GenerateReport(ds, ReportRequest{
		Template: TemplateInventory,
		Sections: ReportSections{ExecutiveKPIs: true},
		Branding: ReportBranding{Format: FormatMarkdown, Locale: "es"},
	})
	if !strings.Contains(mdRep.Content, "Desglose (Datos / Índices / Log / Libre)") || !strings.Contains(mdRep.Content, "Log") {
		t.Fatalf("Markdown missing storage breakdown row:\n%s", mdRep.Content)
	}
	htmlRep := GenerateReport(ds, ReportRequest{
		Template: TemplateInventory,
		Sections: ReportSections{ExecutiveKPIs: true},
		Branding: ReportBranding{Format: FormatHTML, Locale: "es"},
	})
	if !strings.Contains(htmlRep.Content, "Suma el espacio libre interno reservado") {
		t.Fatalf("HTML missing reclaimable KPI title explanation")
	}
}

func TestReportsCustomKPIsTopTablesColumnsGlossaryAndNoWrapIP(t *testing.T) {
	ds := sampleDataset()

	// 1. Selective KPIItems + empty default backfill.
	normDefault := NormalizeRequest(ReportRequest{Template: TemplateInventory})
	if len(normDefault.Sections.KPIItems) != len(AllExecutiveKPIs) {
		t.Fatalf("expected default KPIItems len=%d, got %v", len(AllExecutiveKPIs), normDefault.Sections.KPIItems)
	}
	if len(normDefault.Sections.TopTablesColumns) != len(AllTopTablesColumns) {
		t.Fatalf("expected default TopTablesColumns len=%d, got %v", len(AllTopTablesColumns), normDefault.Sections.TopTablesColumns)
	}

	req := ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{
			ExecutiveKPIs:     true,
			KPIItems:          []string{"databases", "reclaimable"},
			DatabaseInventory: true,
			InventoryColumns:  []string{"server", "server_host", "server_instance", "database"},
			TopTables:         true,
			TopTablesColumns:  []string{"server", "object", "total", "unused"},
			CleanupCandidates: true,
		},
		Branding: ReportBranding{Format: FormatHTML, Locale: "es"},
	}

	htmlRep := GenerateReport(ds, req)
	// Only chosen KPIs should appear in executive summary.
	if !strings.Contains(htmlRep.Content, "Bases de datos") || !strings.Contains(htmlRep.Content, "Libre / log excesivo") {
		t.Fatalf("expected selected KPIs in HTML")
	}
	if strings.Contains(htmlRep.Content, `<div class="lbl">Servidores</div>`) || strings.Contains(htmlRep.Content, `<div class="lbl">Identificadas</div>`) {
		t.Fatalf("unselected KPIs must not appear in HTML:\n%s", htmlRep.Content)
	}
	if !strings.Contains(htmlRep.Content, "Libre interno + Log &gt; (Datos + Índ.)") && !strings.Contains(htmlRep.Content, "Libre interno + Log > (Datos + Índ.)") {
		t.Fatalf("expected visible reclaimable formula subtitle in HTML")
	}

	// Host/IP wrapping fix: CSS word-break:normal + .nowrap on server_host & server_instance.
	if !strings.Contains(htmlRep.Content, "word-break:normal") || !strings.Contains(htmlRep.Content, ".nowrap{white-space:nowrap}") {
		t.Fatalf("expected nowrap CSS rule and word-break:normal in HTML")
	}
	if !strings.Contains(htmlRep.Content, `<td class="nowrap">10.20.30.40</td>`) {
		t.Fatalf("expected server_host cell to carry nowrap class in HTML")
	}

	// TopTables selective columns + renamed "Sin usar (interno)".
	if !strings.Contains(htmlRep.Content, "Sin usar (interno)") {
		t.Fatalf("expected Sin usar (interno) label in HTML TopTables")
	}
	if !strings.Contains(htmlRep.Content, "Total − Datos − Índices − LOB") {
		t.Fatalf("expected unused formula note in HTML TopTables")
	}
	if strings.Contains(htmlRep.Content, ">LOB/TOAST</th>") || strings.Contains(htmlRep.Content, ">Filas (est.)</th>") {
		t.Fatalf("unselected TopTables columns must not appear in HTML")
	}

	// Cleanup active criteria note + default glossary.
	if !strings.Contains(htmlRep.Content, "Criterios aplicados") || !strings.Contains(htmlRep.Content, "Libre interno") {
		t.Fatalf("expected cleanup criteria note and Libre interno header in HTML")
	}
	if !strings.Contains(htmlRep.Content, "Guía de métricas y criterios") {
		t.Fatalf("expected glossary section by default in HTML")
	}

	// HideGlossary omits glossary section in HTML and Markdown.
	noGlossReq := req
	noGlossReq.Branding.HideGlossary = true
	htmlNoGloss := GenerateReport(ds, noGlossReq)
	if strings.Contains(htmlNoGloss.Content, "Guía de métricas y criterios") {
		t.Fatalf("expected glossary hidden when HideGlossary=true in HTML")
	}

	// 2. Markdown respects KPIItems, TopTablesColumns, cleanup criteria, and glossary toggle.
	mdReq := req
	mdReq.Branding.Format = FormatMarkdown
	mdRep := GenerateReport(ds, mdReq)
	if !strings.Contains(mdRep.Content, "| Bases de datos |") || !strings.Contains(mdRep.Content, "| Libre / log excesivo |") {
		t.Fatalf("expected selected KPIs in Markdown:\n%s", mdRep.Content)
	}
	if strings.Contains(mdRep.Content, "| Servidores |") || strings.Contains(mdRep.Content, "| Identificadas |") {
		t.Fatalf("unselected KPIs must not appear in Markdown:\n%s", mdRep.Content)
	}
	if !strings.Contains(mdRep.Content, "Sin usar (interno)") || strings.Contains(mdRep.Content, "| LOB/TOAST |") {
		t.Fatalf("expected selective TopTables columns in Markdown:\n%s", mdRep.Content)
	}
	if !strings.Contains(mdRep.Content, "> **Criterios aplicados:**") || !strings.Contains(mdRep.Content, "## Guía de métricas y criterios") {
		t.Fatalf("expected cleanup criteria quote and glossary in Markdown:\n%s", mdRep.Content)
	}
	mdNoGloss := mdReq
	mdNoGloss.Branding.HideGlossary = true
	if strings.Contains(GenerateReport(ds, mdNoGloss).Content, "## Guía de métricas y criterios") {
		t.Fatalf("expected glossary hidden when HideGlossary=true in Markdown")
	}

	// 3. CSV TopTables respects TopTablesColumns and emits Unused_Internal_MB.
	csvReq := req
	csvReq.Branding.Format = FormatCSV
	csvReq.Branding.CSVTarget = CSVTargetTopTables
	csvRep := GenerateReport(ds, csvReq)
	firstLine := strings.SplitN(strings.TrimPrefix(csvRep.Content, "\xef\xbb\xbf"), "\r\n", 2)[0]
	wantCSV := "Server,Schema,Object,Type,Total_MB,Unused_Internal_MB"
	if firstLine != wantCSV {
		t.Fatalf("CSV TopTables header mismatch: got %q, want %q", firstLine, wantCSV)
	}
}

func TestPR2ReportsG13G14G15G16(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-01", Engine: storage.EngineMSSQL, Host: "10.0.0.1", Port: 1433},
		},
		Databases: []storage.DatabaseRecord{
			{
				ID: "db-log", ServerID: "srv-1", Name: "LogHeavy", State: "ONLINE", Accessible: true, SizeMB: 1500,
				MetadataJSON: `{"size_measured":true,"storage":{"data_mb":100,"index_mb":900,"log_mb":500,"data_free_mb":0,"measured_at":"2026-12-24T10:00:00Z"}}`,
			},
			{
				ID: "db-log2", ServerID: "srv-1", Name: "RealExcess", State: "ONLINE", Accessible: true, SizeMB: 800,
				MetadataJSON: `{"size_measured":true,"storage":{"data_mb":100,"index_mb":200,"log_mb":500,"data_free_mb":0,"measured_at":"2026-12-24T10:00:00Z"}}`,
			},
			{
				ID: "db-unmeas", ServerID: "srv-1", Name: "UnmeasuredDB", State: "ONLINE", Accessible: true, SizeMB: 0,
				MetadataJSON: `{"size_measured":false}`,
			},
			{
				ID: "db-gone", ServerID: "srv-1", Name: "GoneDB", State: storage.DatabaseStateNotVisibleInLastScan, Accessible: false, SizeMB: 50,
				MetadataJSON: `{"size_measured":true}`,
			},
		},
		ObjectsByDB: map[string][]storage.DBObjectRecord{
			"db-log": {{ID: "o1", DatabaseID: "db-log", SchemaName: "dbo", Name: "NoPK", ObjectType: "table"}},
		},
		ColumnsByObj: map[string][]storage.ColumnRecord{
			"o1": {{ID: "c1", ObjectID: "o1", Name: "val", DataType: "int", IsPK: false}},
		},
		Applications:      []storage.ApplicationRecord{{ID: "a1", Name: "AppA"}, {ID: "a2", Name: "AppB"}},
		ApplicationAssets: []storage.ApplicationAssetRecord{{ID: "aa1", ApplicationID: "a1", AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase("srv-1", "LogHeavy")}, {ID: "aa2", ApplicationID: "a2", AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase("srv-1", "RealExcess")}},
		Principals: []storage.PrincipalRecord{
			{ID: "p-writer", ServerID: "srv-1", DatabaseID: "db-log", Name: "writer_user", PrincipalType: "SQL_USER"},
			{ID: "r-nested", ServerID: "srv-1", DatabaseID: "db-log", Name: "custom_writer_wrap", PrincipalType: "DATABASE_ROLE"},
			{ID: "r-dw", ServerID: "srv-1", DatabaseID: "db-log", Name: "db_datawriter", PrincipalType: "DATABASE_ROLE"},
			{ID: "p-readall", ServerID: "srv-1", Name: "readonly_global", PrincipalType: "SQL_LOGIN"},
			{ID: "p-cust", ServerID: "srv-1", DatabaseID: "db-log", Name: "cust_writer", PrincipalType: "SQL_USER"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m1", ServerID: "srv-1", MemberPrincipalID: "p-writer", RolePrincipalID: "r-nested"},
			{ID: "m2", ServerID: "srv-1", MemberPrincipalID: "r-nested", RolePrincipalID: "r-dw"},
			{ID: "m3", ServerID: "srv-1", MemberPrincipalID: "p-cust", RolePrincipalID: "r-dw"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "pm1", ServerID: "srv-1", PrincipalID: "p-readall", ScopeType: "SERVER", PermissionName: "SELECT ALL USER SECURABLES", State: "GRANT"},
		},
		Annotations: []storage.AnnotationRecord{
			{ID: "an1", TargetKind: "principal", TargetKey: storage.AnnotationKeyPrincipal("srv-1", "_dbuser", "cust_writer"), Notes: `{"assigned_to":"Ana Perez","ticket_ref":"INC-1"}`},
		},
		DataWarnings: []string{"test warning: sessions skipped"},
		GeneratedAt:  "2026-12-24T12:00:00Z",
	}

	// G14 & G15: MigrationBlockers=false still counts blockers; Scope.IncludeNotVisible=false still evaluates Cleanup.IncludeNotVisible.
	crit := DefaultCleanupCriteria()
	crit.IncludeHighSpace = true
	crit.MinReclaimMB = 50
	crit.IncludeNotVisible = true
	req := ReportRequest{
		Template: TemplateCustom,
		Scope:    ReportScope{Mode: ScopeAll, IncludeNotVisible: false},
		Sections: ReportSections{
			ExecutiveKPIs:     true,
			DatabaseInventory: true,
			MigrationBlockers: false,
			CleanupCandidates: true,
			CleanupCriteria:   &crit,
			AccessRisks:       true,
		},
		Branding: ReportBranding{Format: FormatHTML, Locale: "es"},
	}

	prev := BuildReportPreview(ds, req)
	// G14: LogHeavy (Data=100+Idx=900=1000 vs Log=500 -> 0 excess); RealExcess (100+200=300 vs Log=500 -> 200 excess).
	if prev.Summary.ReclaimableFreeAndLogMB != 200 {
		t.Fatalf("G14 FAIL: expected ReclaimableFreeAndLogMB=200 (Log-(Data+Idx)), got %v", prev.Summary.ReclaimableFreeAndLogMB)
	}
	// G15: BlockerCount computed even when MigrationBlockers=false (missing_pk + bloated_log on RealExcess).
	if prev.Summary.BlockerCount < 2 {
		t.Fatalf("G15 FAIL: expected BlockerCount>=2 even when MigrationBlockers=false, got %d", prev.Summary.BlockerCount)
	}
	// G15: GoneDB must appear in Cleanup when crit.IncludeNotVisible=true.
	foundGone := false
	for _, c := range prev.Data.Cleanup {
		if c.DatabaseName == "GoneDB" {
			foundGone = true
		}
	}
	if !foundGone {
		t.Fatalf("G15 FAIL: GoneDB missing from Cleanup candidates: %+v", prev.Data.Cleanup)
	}
	// G13: UnmeasuredDB increments UnmeasuredSizeDBCount.
	if prev.Summary.UnmeasuredSizeDBCount != 1 {
		t.Fatalf("G13 FAIL: expected UnmeasuredSizeDBCount=1, got %d", prev.Summary.UnmeasuredSizeDBCount)
	}
	// G15: HTML identified pct half-up rounding (2/3 = 67%).
	htmlRep := GenerateReport(ds, req)
	if !strings.Contains(htmlRep.Content, "67%") {
		t.Fatalf("G15 FAIL: expected half-up rounded 67%% in HTML")
	}
	if !strings.Contains(htmlRep.Content, "Sin medir") {
		t.Fatalf("G13 FAIL: expected 'Sin medir' in HTML for unmeasured DB")
	}
	if !strings.Contains(htmlRep.Content, "Datos incompletos en el reporte") {
		t.Fatalf("G17 FAIL: expected incomplete banner in HTML")
	}

	// G15: CSV export of cleanup still returns GoneDB row even when Sections.CleanupCandidates=false.
	csvReq := req
	csvReq.Sections.CleanupCandidates = false
	csvReq.Branding.Format = FormatCSV
	csvReq.Branding.CSVTarget = CSVTargetCleanup
	csvRep := GenerateReport(ds, csvReq)
	if !strings.Contains(csvRep.Content, "GoneDB") {
		t.Fatalf("G15 FAIL: CSV cleanup export was empty when CleanupCandidates section disabled:\n%s", csvRep.Content)
	}

	// G13: Inventory CSV leaves unmeasured size blank instead of 0.0000.
	csvInvReq := req
	csvInvReq.Sections.InventoryColumns = []string{"database", "size_total"}
	csvInvReq.Branding.Format = FormatCSV
	csvInvReq.Branding.CSVTarget = CSVTargetInventory
	csvInvRep := GenerateReport(ds, csvInvReq)
	if !strings.Contains(csvInvRep.Content, "UnmeasuredDB,\r\n") {
		t.Fatalf("G13 FAIL: expected blank Size_MB for UnmeasuredDB in CSV:\n%s", csvInvRep.Content)
	}

	// G16: nested db_datawriter flagged as write risk, SELECT ALL USER SECURABLES NOT flagged, JSON custody decoded cleanly.
	var sawNestedWriter, sawReadAll, sawRawJSON bool
	for _, r := range prev.Data.AccessRisks {
		if r.PrincipalName == "writer_user" && r.RiskCode == "write_no_custodian" {
			sawNestedWriter = true
		}
		if r.PrincipalName == "readonly_global" {
			sawReadAll = true
		}
		if r.PrincipalName == "cust_writer" {
			t.Fatalf("G16 FAIL: cust_writer has _dbuser JSON custody 'Ana Perez' and should not be write_no_custodian: %+v", r)
		}
		if strings.Contains(r.Custodian, "{") {
			sawRawJSON = true
		}
	}
	if !sawNestedWriter || sawReadAll || sawRawJSON {
		t.Fatalf("G16 FAIL: sawNestedWriter=%v sawReadAll=%v sawRawJSON=%v risks=%+v", sawNestedWriter, sawReadAll, sawRawJSON, prev.Data.AccessRisks)
	}
}

func TestPR4G23ReportRedactionMarkdownEscapeAndCSVSemicolon(t *testing.T) {
	ds := Dataset{
		WorkspaceName: "Banco Acme Producción",
		AppVersion:    "2.40.4",
		GeneratedAt:   "2026-12-25T10:00:00Z",
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-FIN-01", Engine: storage.EngineMSSQL, Host: "10.20.30.40", Port: 14331},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "CoreDB", State: "ONLINE", Accessible: true, SizeMB: 100, MetadataJSON: `{"size_measured":true}`},
		},
		Annotations: []storage.AnnotationRecord{
			{TargetKind: "database", TargetKey: "srv-1/CoreDB", Notes: "Nota;con;puntoycoma <script>alert(1)</script> <img src=x>", Source: "human"},
		},
		ActivityStats: []storage.ActivityStatRecord{
			{
				ID: "job-1", ServerID: "srv-1", Kind: "job", Name: "NightlyJob", Enabled: true,
				RunCount: 5, FailCount: 2, LastRunAt: "2026-12-25T02:00:00Z", LastFailedAt: "2026-12-25T02:00:00Z",
				LastStatus: "failed",
				LastError:  `Executed as user: CORP\svc_etl. Login failed for user 'sa_batch'. OLE DB provider for linked server "HR-SQL-02" (sql-prod.corp.local) failed.`,
			},
		},
	}

	req := ReportRequest{
		Template: TemplateCustom,
		Sections: ReportSections{
			ExecutiveKPIs:     true,
			DatabaseInventory: true,
			InventoryColumns:  []string{"server", "server_host", "server_port", "database", "description"},
			FailingJobs:       true,
		},
		Branding: ReportBranding{
			Title:       "Reporte <script>x</script>",
			Locale:      "es",
			RedactHosts: true,
			Format:      FormatHTML,
		},
	}

	prev := BuildReportPreview(ds, req)
	if prev.Summary.WorkspaceName != "WORKSPACE_01" {
		t.Fatalf("G23 FAIL: expected redacted WorkspaceName WORKSPACE_01 in preview summary, got %q", prev.Summary.WorkspaceName)
	}
	if len(prev.Data.Databases) != 1 || prev.Data.Databases[0].ServerPort != 0 {
		t.Fatalf("G23 FAIL: expected ServerPort masked to 0 when redacted, got %+v", prev.Data.Databases)
	}

	htmlRep := GenerateReport(ds, req)
	for _, leaked := range []string{"Banco Acme Producción", "14331", "svc_etl", "sa_batch", "HR-SQL-02", "sql-prod.corp.local"} {
		if strings.Contains(strings.ToLower(htmlRep.Content), strings.ToLower(leaked)) {
			t.Fatalf("G23 FAIL: HTML leaked %q", leaked)
		}
	}

	mdReq := req
	mdReq.Branding.Format = FormatMarkdown
	mdRep := GenerateReport(ds, mdReq)
	for _, leaked := range []string{"Banco Acme Producción", "14331", "svc_etl", "sa_batch", "HR-SQL-02", "sql-prod.corp.local", "<script>", "<img "} {
		if strings.Contains(strings.ToLower(mdRep.Content), strings.ToLower(leaked)) {
			t.Fatalf("G23 FAIL: Markdown leaked %q in:\n%s", leaked, mdRep.Content)
		}
	}
	if !strings.Contains(mdRep.Content, "&lt;script&gt;") {
		t.Fatalf("G23 FAIL: expected escaped &lt;script&gt; in Markdown:\n%s", mdRep.Content)
	}

	csvReq := req
	csvReq.Branding.Format = FormatCSV
	csvReq.Branding.CSVTarget = CSVTargetInventory
	csvRep := GenerateReport(ds, csvReq)
	if strings.Contains(csvRep.Content, "14331") {
		t.Fatalf("G23 FAIL: CSV leaked ServerPort 14331:\n%s", csvRep.Content)
	}
	if !strings.Contains(csvRep.Content, `"Nota;con;puntoycoma`) {
		t.Fatalf("G23 FAIL: expected semicolon CSV value quoted:\n%s", csvRep.Content)
	}
}
