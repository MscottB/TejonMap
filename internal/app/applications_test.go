package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func seedApplicationCatalogFixture(t *testing.T, h *testHarness) (srvID, dbFactID, dbLegacyID, objFactID, rtEmitID, prinID string) {
	t.Helper()
	ctx := context.Background()

	srv := storage.ServerRecord{
		ID:       "srv-prod",
		Name:     "SQL-PROD-01",
		Engine:   storage.EngineMSSQL,
		Host:     "10.10.1.50",
		Port:     1433,
		Username: "tejonmap_ro",
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := h.store.CreateScanRun(ctx, storage.ScanRun{
		ID:        "run-1",
		ServerID:  srv.ID,
		StartedAt: "2026-12-15T00:00:00Z",
		Status:    "completed",
	}); err != nil {
		t.Fatalf("CreateScanRun: %v", err)
	}

	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-fact", ServerID: srv.ID, Name: "FacturacionBD", State: "ONLINE", Accessible: true},
			{ID: "db-legacy", ServerID: srv.ID, Name: "LegacyArchivo", State: "ONLINE", Accessible: true},
			{ID: "db-master", ServerID: srv.ID, Name: "master", State: "ONLINE", Accessible: true},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "pr-fact", ServerID: srv.ID, Name: "svc_facturacion", PrincipalType: "SQL_LOGIN"},
			{ID: "pr-other", ServerID: srv.ID, Name: "svc_contable", PrincipalType: "SQL_LOGIN"},
		},
		Sessions: []storage.SessionSnapshotRecord{
			{ID: "ses-1", ScanRunID: "run-1", ServerID: srv.ID, DatabaseName: "LegacyArchivo", LoginName: "svc_contable", AppName: "Portal Facturacion Web", SessionCount: 4},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-fact", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-fact", DatabaseID: "db-fact", SchemaName: "dbo", Name: "Facturas", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-emit", DatabaseID: "db-fact", SchemaName: "dbo", Name: "sp_EmitirFactura", RoutineType: "PROCEDURE"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseCatalog: %v", err)
	}

	// Add Logbook annotation & principal custody mentioning "Facturacion".
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject(srv.ID, "FacturacionBD", "dbo", "Facturas"),
		Notes:      "Tabla core del sistema de facturacion electronica.",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		PrincipalName: "svc_facturacion",
		AssignedTo:    "Equipo Facturacion",
		Purpose:       "Servicio web Portal Facturacion",
	}); err != nil {
		t.Fatalf("SavePrincipalCustody: %v", err)
	}

	return srv.ID, "db-fact", "db-legacy", "obj-fact", "rt-emit", "pr-fact"
}

func TestApplicationsServiceDetailSuggestionsCoverageAndReport(t *testing.T) {
	h := newTestHarness(t)
	srvID, _, _, objFactID, rtEmitID, _ := seedApplicationCatalogFixture(t, h)

	appA, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name:        "Portal Facturación",
		Kind:        "application",
		Environment: "production",
		Criticality: "critical",
		Lifecycle:   "active",
		Owner:       "Finanzas",
		Tags:        []string{"Facturacion", "Tributario"},
		Notes:       "Emisión DTE",
	})
	if err != nil {
		t.Fatalf("SaveApplication A: %v", err)
	}
	appB, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name:        "ERP Contabilidad",
		Kind:        "platform",
		Environment: "production",
		Criticality: "high",
	})
	if err != nil {
		t.Fatalf("SaveApplication B: %v", err)
	}

	// Suggest offline assets before linking anything on appA.
	suggestions, err := h.svc.SuggestApplicationAssets(appA.ID)
	if err != nil {
		t.Fatalf("SuggestApplicationAssets: %v", err)
	}
	if len(suggestions) < 3 {
		t.Fatalf("expected >=3 suggestions from DB/annotation/custody/session, got %+v", suggestions)
	}
	seenReasons := map[string]bool{}
	for _, sg := range suggestions {
		seenReasons[sg.ReasonCode] = true
	}
	if !seenReasons["custody_match"] || !seenReasons["annotation_match"] || !seenReasons["session_app_match"] {
		t.Fatalf("expected custody_match, annotation_match, and session_app_match in suggestions, got %+v", seenReasons)
	}

	// Link assets to appA (including one unresolved asset and one external service).
	objKey := storage.AnnotationKeyObject(srvID, "FacturacionBD", "dbo", "Facturas")
	rtKey := storage.AnnotationKeyRoutine(srvID, "FacturacionBD", "dbo", "sp_EmitirFactura")
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appA.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "object", AssetKey: objKey, DisplayName: "dbo.Facturas", UsageRole: "read_write"},
			{AssetKind: "routine", AssetKey: rtKey, DisplayName: "dbo.sp_EmitirFactura", UsageRole: "execute"},
			{AssetKind: "object", AssetKey: storage.AnnotationKeyObject(srvID, "FacturacionBD", "dbo", "Eliminada"), DisplayName: "dbo.Eliminada", UsageRole: "read"},
			{AssetKind: "external", AssetKey: "API SII", DisplayName: "API SII", UsageRole: "uses"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets A: %v", err)
	}

	// Link dbo.Facturas also to appB so it becomes a shared asset.
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appB.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "object", AssetKey: objKey, DisplayName: "dbo.Facturas", UsageRole: "read"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets B: %v", err)
	}

	// Verify detail live resolution & shared apps.
	detail, err := h.svc.GetApplicationDetail(appA.ID)
	if err != nil {
		t.Fatalf("GetApplicationDetail: %v", err)
	}
	if detail.Summary.TotalAssets != 4 || detail.Summary.UnresolvedCount != 1 || detail.Summary.SharedAssetCount != 1 {
		t.Fatalf("unexpected summary: %+v", detail.Summary)
	}
	foundObj, foundRt := false, false
	for _, a := range detail.Assets {
		if a.AssetKind == "object" && a.ObjectID == objFactID {
			foundObj = true
			if !a.Resolved || len(a.SharedWithApps) != 1 || a.SharedWithApps[0].ID != appB.ID {
				t.Fatalf("expected dbo.Facturas resolved & shared with appB, got %+v", a)
			}
		}
		if a.AssetKind == "routine" && a.RoutineID == rtEmitID {
			foundRt = true
		}
	}
	if !foundObj || !foundRt {
		t.Fatalf("expected resolved object and routine IDs, got %+v", detail.Assets)
	}

	// Verify coverage matrix (FacturacionBD covered via object, LegacyArchivo unmapped, master excluded).
	cov, err := h.svc.GetApplicationCoverageMatrix()
	if err != nil {
		t.Fatalf("GetApplicationCoverageMatrix: %v", err)
	}
	if cov.TotalApplications != 2 || cov.SharedAssetsCount != 1 || cov.TotalUserDatabases != 2 || cov.CoveredUserDatabases != 1 || cov.UncoveredUserDatabases != 1 {
		t.Fatalf("unexpected coverage matrix: %+v", cov)
	}
	if len(cov.UnmappedDatabases) != 1 || cov.UnmappedDatabases[0].DatabaseName != "LegacyArchivo" {
		t.Fatalf("expected LegacyArchivo unmapped, got %+v", cov.UnmappedDatabases)
	}

	// Verify Markdown and JSON reports.
	md, err := h.svc.FormatApplicationReport(appA.ID, "markdown")
	if err != nil {
		t.Fatalf("FormatApplicationReport markdown: %v", err)
	}
	if !strings.Contains(md, "# Portal Facturación") || !strings.Contains(md, "ERP Contabilidad") || !strings.Contains(md, "dbo.Facturas") {
		t.Fatalf("unexpected markdown report:\n%s", md)
	}
	rawJSON, err := h.svc.FormatApplicationReport(appA.ID, "json")
	if err != nil {
		t.Fatalf("FormatApplicationReport json: %v", err)
	}
	var parsed ApplicationDetailView
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		t.Fatalf("invalid json report: %v", err)
	}
	if parsed.Application.ID != appA.ID {
		t.Fatalf("unexpected json app id: %+v", parsed.Application)
	}
}
