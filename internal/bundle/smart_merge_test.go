package bundle

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestSmartServerMatchingRemapAndCombinedNotes(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	// Seed User A's local catalog with local UUIDs.
	localSrv := storage.ServerRecord{
		ID:            "srv-local",
		Name:          "Local Core SQL",
		Engine:        storage.EngineMSSQL,
		Host:          "10.50.0.10",
		Port:          1433,
		AuthMode:      storage.AuthSQL,
		TLSMode:       storage.TLSStrict,
		LastScannedAt: "2026-12-01T10:00:00Z",
	}
	if err := store.UpsertServer(ctx, localSrv); err != nil {
		t.Fatalf("UpsertServer local: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-local", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-local-orders", ServerID: "srv-local", Name: "OrdersDB", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta local: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-local-orders", storage.DatabaseSnapshot{
		ServerID: "srv-local",
		Objects: []storage.DBObjectRecord{
			{ID: "obj-local-orders", DatabaseID: "db-local-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-local-close", DatabaseID: "db-local-orders", SchemaName: "dbo", Name: "sp_CloseOrder", RoutineType: "PROCEDURE"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot local: %v", err)
	}
	if _, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
		TargetKind: "object",
		TargetKey:  "srv-local/OrdersDB/dbo.Orders",
		Notes:      "Regla de negocio local: no borrar cabeceras.",
		Source:     "human",
		UpdatedAt:  "2026-12-01T18:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertAnnotation local: %v", err)
	}
	if _, err := store.UpsertCatalogBookmark(ctx, storage.CatalogBookmarkRecord{
		TargetKind: "object",
		TargetID:   "obj-local-orders",
		ServerID:   "srv-local",
		DatabaseID: "db-local-orders",
		Label:      "Orders",
		Tags:       []string{"ventas"},
		IsFavorite: false,
		Notes:      "Nota local marcador",
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark local: %v", err)
	}

	// User B independently registered and scanned the SAME physical SQL server with different UUIDs.
	incomingDS := BundleDataset{
		ExportedAt: "2026-12-02T12:00:00Z",
		Servers: []storage.ServerRecord{
			{
				ID:            "srv-remote-b",
				Name:          "ERP Colega",
				Engine:        storage.EngineMSSQL,
				Host:          "10.50.0.10",
				Port:          1433,
				AuthMode:      storage.AuthSQL,
				TLSMode:       storage.TLSStrict,
				LastScannedAt: "2026-12-02T11:00:00Z",
			},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-remote-orders", ServerID: "srv-remote-b", Name: "OrdersDB", State: "ONLINE", Accessible: true},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-remote-orders", DatabaseID: "db-remote-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-remote-close", DatabaseID: "db-remote-orders", SchemaName: "dbo", Name: "sp_CloseOrder", RoutineType: "PROCEDURE"},
		},
		Presets: []storage.ContextPresetRecord{
			{
				ID:            "preset-remote-1",
				Name:          "Core Orders",
				SelectionJSON: `{"server_ids":["srv-remote-b"],"database_ids":["db-remote-orders"],"object_ids":["obj-remote-orders"],"routine_ids":["rt-remote-close"]}`,
				Format:        "markdown",
			},
		},
		Annotations: []storage.AnnotationRecord{
			{
				ID:         "ann-remote-1",
				TargetKind: "object",
				TargetKey:  "srv-remote-b/OrdersDB/dbo.Orders",
				Notes:      "Nota de Carlos: sincroniza cada 5 min con Facturación.",
				Source:     "human",
				UpdatedAt:  "2026-12-01T14:00:00Z", // Older than local 18:00, still combined under combine strategy!
			},
		},
		Dependencies: []storage.CatalogDependencyRecord{
			{
				ID:         "dep-remote-1",
				SourceKind: "routine",
				SourceKey:  "srv-remote-b/OrdersDB/dbo.sp_CloseOrder",
				TargetKind: "object",
				TargetKey:  "srv-remote-b/OrdersDB/dbo.Orders",
				Notes:      "Actualiza estado",
				Source:     "human",
				UpdatedAt:  "2026-12-02T10:00:00Z",
			},
		},
		Bookmarks: []storage.CatalogBookmarkRecord{
			{
				ID:         "bm-remote-1",
				TargetKind: "object",
				TargetID:   "obj-remote-orders",
				ServerID:   "srv-remote-b",
				DatabaseID: "db-remote-orders",
				Label:      "Orders",
				Tags:       []string{"critico", "VENTAS"},
				IsFavorite: true,
				Notes:      "Marcador crítico remoto",
				UpdatedAt:  "2026-12-02T10:00:00Z",
			},
		},
		SavedQueries: []storage.SavedQueryRecord{
			{
				ID:               "sq-remote-1",
				ServerID:         "srv-remote-b",
				DatabaseID:       "db-remote-orders",
				DatabaseName:     "OrdersDB",
				Title:            "Últimas órdenes",
				SQLText:          "SELECT TOP 10 OrderID FROM dbo.Orders",
				Tags:             []string{"auditoria"},
				RelatedRoutineID: "rt-remote-close",
			},
		},
	}

	raw, err := ExportBundle(incomingDS, ExportOptions{ExportedBy: "carlos", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}

	localState, err := loadTxLocalState(ctx, store)
	if err != nil {
		t.Fatalf("loadTxLocalState: %v", err)
	}
	anns, _ := store.ListAnnotations(ctx, "", "")
	localState.Annotations = map[string]storage.AnnotationRecord{}
	for _, a := range anns {
		localState.Annotations[a.TargetKind+"|"+a.TargetKey] = a
	}
	bms, _ := store.ListCatalogBookmarks(ctx)
	localState.ExistingBookmarks = map[string]storage.CatalogBookmarkRecord{}
	for _, b := range bms {
		localState.ExistingBookmarks[b.TargetKind+"|"+b.TargetID] = b
	}
	localState.ServerScanTimes = map[string]string{"srv-local": localSrv.LastScannedAt}

	preview, parsed, err := PreviewImport(raw, testBundlePassphrase, localState)
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	if len(preview.ServerMatches) != 1 || preview.ServerMatches[0].SuggestedLocalServerID != "srv-local" || preview.ServerMatches[0].MatchReason != "endpoint" {
		t.Fatalf("expected endpoint match to srv-local, got %+v", preview.ServerMatches)
	}
	if preview.AnnotationCollisions != 1 {
		t.Fatalf("expected 1 annotation collision detected, got %d", preview.AnnotationCollisions)
	}
	if preview.Status != "ready_to_merge" {
		t.Fatalf("expected ready_to_merge under default combine strategy even when incoming annotation is older, got %q (conflicts=%+v)", preview.Status, preview.Conflicts)
	}

	if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport smart merge failed: %v", err)
	}

	// Must NOT duplicate servers.
	servers, err := store.ListServers(ctx)
	if err != nil || len(servers) != 1 || servers[0].ID != "srv-local" {
		t.Fatalf("expected single merged local server, got %+v err=%v", servers, err)
	}

	// Combined annotation must keep BOTH local and carlos's notes with attribution.
	gotAnn, found, err := store.GetAnnotation(ctx, "object", "srv-local/OrdersDB/dbo.Orders")
	if err != nil || !found {
		t.Fatalf("expected combined annotation under local canonical key, found=%v err=%v", found, err)
	}
	if !strings.Contains(gotAnn.Notes, "Regla de negocio local") ||
		!strings.Contains(gotAnn.Notes, "Nota de Carlos") ||
		!strings.Contains(gotAnn.Notes, "carlos · 2026-12-01") {
		t.Fatalf("combined annotation missing expected parts: %q", gotAnn.Notes)
	}

	// Dependencies remapped cleanly to srv-local.
	deps, err := store.ListCatalogDependencies(ctx, "srv-local")
	if err != nil || len(deps) != 1 || !strings.HasPrefix(deps[0].TargetKey, "srv-local/") {
		t.Fatalf("expected remapped dependency under srv-local/, got %+v err=%v", deps, err)
	}

	// Bookmarks merged under obj-local-orders with favorite unioned & tags deduplicated.
	mergedBMs, err := store.ListCatalogBookmarks(ctx)
	if err != nil || len(mergedBMs) != 1 {
		t.Fatalf("expected 1 merged bookmark, got %+v err=%v", mergedBMs, err)
	}
	if mergedBMs[0].TargetID != "obj-local-orders" || !mergedBMs[0].IsFavorite || len(mergedBMs[0].Tags) != 2 ||
		!strings.Contains(mergedBMs[0].Notes, "Nota local marcador") || !strings.Contains(mergedBMs[0].Notes, "Marcador crítico remoto") {
		t.Fatalf("unexpected merged bookmark: %+v", mergedBMs[0])
	}

	// Saved queries remapped to srv-local / db-local-orders / rt-local-close.
	savedQueries, err := store.ListSavedQueries(ctx)
	if err != nil || len(savedQueries) != 1 {
		t.Fatalf("expected 1 saved query, got %+v err=%v", savedQueries, err)
	}
	if savedQueries[0].ServerID != "srv-local" || savedQueries[0].DatabaseID != "db-local-orders" || savedQueries[0].RelatedRoutineID != "rt-local-close" {
		t.Fatalf("saved query was not remapped to local IDs: %+v", savedQueries[0])
	}

	// Preset SelectionJSON remapped to local IDs.
	presets, err := store.ListContextPresets(ctx)
	if err != nil || len(presets) != 1 {
		t.Fatalf("expected 1 preset, got %+v err=%v", presets, err)
	}
	var sel map[string][]string
	if err := json.Unmarshal([]byte(presets[0].SelectionJSON), &sel); err != nil {
		t.Fatalf("unmarshal remapped selection_json: %v", err)
	}
	if sel["server_ids"][0] != "srv-local" || sel["database_ids"][0] != "db-local-orders" || sel["object_ids"][0] != "obj-local-orders" || sel["routine_ids"][0] != "rt-local-close" {
		t.Fatalf("preset SelectionJSON not remapped to local IDs: %+v", sel)
	}

	// Validate combine idempotency.
	reCombined := combineAnnotationNotes(gotAnn.Notes, "Nota de Carlos: sincroniza cada 5 min con Facturación.", "carlos", "2026-12-01T14:00:00Z")
	if reCombined != gotAnn.Notes {
		t.Fatalf("expected combineAnnotationNotes to be idempotent, got %q", reCombined)
	}
}

func TestBundleRejectsDuplicateServerMappingAndUnsafeSavedQuery(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	ds := sampleDataset()
	ds.SavedQueries = []storage.SavedQueryRecord{
		{
			ID:       "sq-bad",
			ServerID: "srv-1",
			Title:    "Drop table attempt",
			SQLText:  "DROP TABLE dbo.Orders",
		},
	}
	raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "mallory", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}
	preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err == nil {
		t.Fatal("expected ApplyImport to reject non-read-only saved query inside package")
	}

	// Transaction must roll back completely on unsafe query.
	srvs, _ := store.ListServers(ctx)
	if len(srvs) != 0 {
		t.Fatalf("expected full atomic rollback when saved query fails RO guard, got %d servers", len(srvs))
	}

	// Validate duplicate mapping rejection.
	if err := ValidateServerMapping(map[string]string{"srv-a": "local-1", "srv-b": "local-1"}); err == nil {
		t.Fatal("expected ValidateServerMapping to reject two bundle servers mapped to same local ID")
	}
}

func TestMySQLAndMariaDBBundleRemapDefaults(t *testing.T) {
	for _, sysDB := range []string{"information_schema", "mysql", "performance_schema", "sys"} {
		if !isSystemDBName(sysDB) {
			t.Errorf("expected %q to be a system DB in bundle remap", sysDB)
		}
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		if got := effectiveServerPort(storage.ServerRecord{Engine: eng}); got != 3306 {
			t.Errorf("effectiveServerPort(%s) = %d, want 3306", eng, got)
		}
	}
}
