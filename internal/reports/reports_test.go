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
			{ID: "srv-1", Name: "SQL-PROD-01", Engine: storage.EngineMSSQL, Host: "10.20.30.40", InstanceName: "CORPINST", Username: "svc_tejon_ro", EngineVersion: "16.0"},
			{ID: "srv-2", Name: "PG-DWH-02", Engine: storage.EnginePostgres, Host: "pg-dwh.corp.local", Username: "dwh_reader", EngineVersion: "16.2"},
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
