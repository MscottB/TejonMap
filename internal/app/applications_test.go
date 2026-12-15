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

func TestUnlinkListAssetLinksAndMigrateLegacyBookmarkAppLabels(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srvID, dbID, _, objID, rtID, _ := seedApplicationCatalogFixture(t, h)

	// Existing application should be matched by normalized slug (Portal Facturación).
	existingApp, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name:        "Portal Facturación",
		Kind:        "application",
		Criticality: "critical",
		Lifecycle:   "active",
	})
	if err != nil {
		t.Fatalf("SaveApplication: %v", err)
	}

	// Legacy bookmarks:
	// 1) Database bookmark with app:Portal Facturacion (matches existingApp) + marker + db_status + favorite
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "database",
		TargetID:   dbID,
		ServerID:   srvID,
		DatabaseID: dbID,
		Label:      "FacturacionBD",
		GroupName:  "Produccion",
		Tags:       []string{"marker:critical", "db_status:active", "app:Portal Facturacion", "finanzas"},
		IsFavorite: true,
		Notes:      "Conservar esta nota",
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark db: %v", err)
	}
	// 2) Routine bookmark with brand-new app:Motor Boletas
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "routine",
		TargetID:   rtID,
		ServerID:   srvID,
		DatabaseID: dbID,
		Label:      "dbo.sp_EmitirFactura",
		Tags:       []string{"app:Motor Boletas"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark routine: %v", err)
	}
	// 3) Unresolved/unsupported bookmark (column) must be skipped without stripping its tag.
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "column",
		TargetID:   "col-nonexistent",
		ServerID:   srvID,
		DatabaseID: dbID,
		Label:      "Monto",
		Tags:       []string{"app:NoMigrar"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark column: %v", err)
	}

	mig, err := h.svc.MigrateBookmarkAppLabelsToApplications()
	if err != nil {
		t.Fatalf("MigrateBookmarkAppLabelsToApplications: %v", err)
	}
	if mig.FoundBookmarks != 3 || mig.CreatedApps != 1 || mig.LinkedAssets != 2 || mig.CleanedBookmarks != 2 || mig.SkippedBookmarks != 1 {
		t.Fatalf("unexpected migration result: %+v", mig)
	}

	// Verify bookmarks kept all non-app tags and metadata, while skipped column bookmark kept app:NoMigrar.
	bms, err := h.store.ListCatalogBookmarks(ctx)
	if err != nil {
		t.Fatalf("ListCatalogBookmarks: %v", err)
	}
	for _, bm := range bms {
		if bm.TargetKind == "database" && bm.TargetID == dbID {
			if !bm.IsFavorite || bm.Notes != "Conservar esta nota" || bm.GroupName != "Produccion" {
				t.Fatalf("database bookmark metadata was altered: %+v", bm)
			}
			for _, tag := range bm.Tags {
				if strings.HasPrefix(strings.ToLower(tag), "app:") {
					t.Fatalf("expected app: tag stripped from migrated db bookmark, got %v", bm.Tags)
				}
			}
			if len(bm.Tags) != 3 {
				t.Fatalf("expected 3 preserved tags (marker, db_status, finanzas), got %v", bm.Tags)
			}
		}
		if bm.TargetKind == "column" && len(bm.Tags) != 1 {
			t.Fatalf("expected skipped column bookmark untouched, got %+v", bm)
		}
	}

	// Idempotency: second run finds only the skipped column bookmark, creates/cleans nothing.
	mig2, err := h.svc.MigrateBookmarkAppLabelsToApplications()
	if err != nil {
		t.Fatalf("MigrateBookmarkAppLabelsToApplications second run: %v", err)
	}
	if mig2.CreatedApps != 0 || mig2.LinkedAssets != 0 || mig2.CleanedBookmarks != 0 || mig2.SkippedBookmarks != 1 {
		t.Fatalf("unexpected second migration run: %+v", mig2)
	}

	// Verify ListAllApplicationAssetLinks returns database_id and routine link.
	links, err := h.svc.ListAllApplicationAssetLinks()
	if err != nil {
		t.Fatalf("ListAllApplicationAssetLinks: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected 2 asset links, got %+v", links)
	}
	foundDBLink := false
	for _, lnk := range links {
		if lnk.AssetKind == "database" && lnk.ApplicationID == existingApp.ID && lnk.DatabaseID == dbID {
			foundDBLink = true
		}
	}
	if !foundDBLink {
		t.Fatalf("expected database link with DatabaseID=%s for existingApp, got %+v", dbID, links)
	}

	// Link an object and unlink it by canonical key.
	objKey := storage.AnnotationKeyObject(srvID, "FacturacionBD", "dbo", "Facturas")
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: existingApp.ID,
		Items:         []ApplicationAssetInput{{AssetKind: "object", AssetKey: objKey, DisplayName: "dbo.Facturas", UsageRole: "write"}},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets object (%s): %v", objID, err)
	}
	if err := h.svc.UnlinkApplicationAsset(existingApp.ID, "object", objKey); err != nil {
		t.Fatalf("UnlinkApplicationAsset: %v", err)
	}
	afterUnlink, err := h.svc.ListApplicationsForAsset("object", objKey)
	if err != nil {
		t.Fatalf("ListApplicationsForAsset: %v", err)
	}
	if len(afterUnlink) != 0 {
		t.Fatalf("expected object unlinked, got %+v", afterUnlink)
	}
}
