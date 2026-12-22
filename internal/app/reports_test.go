package app

import (
	"strings"
	"testing"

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
