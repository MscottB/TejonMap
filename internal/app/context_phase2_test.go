package app

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/exporter"
	"tejonmap/internal/rag"
	"tejonmap/internal/storage"
)

func TestPhase2ResolveLabelsScopedExpandSmartContextAndInferenceTargetKeys(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv1 := storage.ServerRecord{ID: "srv-1", Name: "SQL_ERP", Engine: storage.EngineMSSQL, Host: "10.0.0.1", Port: 1433}
	srv2 := storage.ServerRecord{ID: "srv-2", Name: "PG_BI", Engine: storage.EnginePostgres, Host: "10.0.0.2", Port: 5432}
	_ = h.store.UpsertServer(ctx, srv1)
	_ = h.store.UpsertServer(ctx, srv2)

	db1 := storage.DatabaseRecord{ID: "db-1", ServerID: srv1.ID, Name: "Ventas", Accessible: true, Collation: "Modern_Spanish_CI_AS"}
	db2 := storage.DatabaseRecord{ID: "db-2", ServerID: srv2.ID, Name: "Analytics", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv1.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db1}})
	_ = h.store.ReplaceServerMeta(ctx, srv2.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db2}})

	_ = h.store.ReplaceDatabaseSnapshot(ctx, db1.ID, storage.DatabaseSnapshot{
		ServerID: srv1.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-orders", OrdinalPos: 1, Name: "OrderID", DataType: "int", IsPK: true},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", SchemaName: "dbo", Name: "usp_CloseOrder", RoutineType: "procedure", Definition: "UPDATE dbo.Orders SET Status = 1"},
		},
	})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db2.ID, storage.DatabaseSnapshot{
		ServerID: srv2.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-events", SchemaName: "public", Name: "Orders", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-2", SchemaName: "public", Name: "fn_sync_orders", RoutineType: "function", Definition: "SELECT * FROM public.Orders"},
		},
	})
	_, _ = h.store.SaveSavedQuery(ctx, storage.SavedQueryRecord{
		ID:           "sq-1",
		ServerID:     srv1.ID,
		DatabaseID:   db1.ID,
		DatabaseName: db1.Name,
		Title:        "Top Orders",
		SQLText:      "SELECT TOP 10 * FROM dbo.Orders",
	})

	// 1. ResolveCatalogLabels resolves all 5 kinds in a single batch call.
	labels, err := h.svc.ResolveCatalogLabels(ResolveLabelsRequest{
		ServerIDs:     []string{"srv-1"},
		DatabaseIDs:   []string{"db-1"},
		ObjectIDs:     []string{"o-orders"},
		RoutineIDs:    []string{"rt-1"},
		SavedQueryIDs: []string{"sq-1"},
	})
	if err != nil {
		t.Fatalf("ResolveCatalogLabels: %v", err)
	}
	if labels["srv-1"] != "SQL_ERP" || labels["db-1"] != "Ventas" || labels["o-orders"] != "dbo.Orders" || labels["rt-1"] != "dbo.usp_CloseOrder" || labels["sq-1"] != "Top Orders" {
		t.Fatalf("unexpected resolved labels: %+v", labels)
	}

	// 2. Scoped ExpandReferencingRoutines only touches db-1 routines for o-orders.
	rtIDs, err := h.svc.ExpandReferencingRoutines([]string{"o-orders"})
	if err != nil {
		t.Fatalf("ExpandReferencingRoutines: %v", err)
	}
	if len(rtIDs) != 1 || rtIDs[0] != "rt-1" {
		t.Fatalf("expected only [rt-1], got %v", rtIDs)
	}

	// 3. Scoped SuggestSmartContext by DatabaseID and ServerID.
	resDB, err := h.svc.SuggestSmartContext(rag.SmartContextRequest{
		Query:           "Orders",
		DatabaseID:      "db-1",
		IncludeRoutines: true,
	})
	if err != nil {
		t.Fatalf("SuggestSmartContext by DB: %v", err)
	}
	for _, id := range resDB.ObjectIDs {
		if id == "o-events" {
			t.Fatalf("expected db-1 scope to exclude db-2 o-events, got %v", resDB.ObjectIDs)
		}
	}

	resSrv, err := h.svc.SuggestSmartContext(rag.SmartContextRequest{
		Query:           "Orders",
		ServerID:        "srv-2",
		IncludeRoutines: true,
	})
	if err != nil {
		t.Fatalf("SuggestSmartContext by Server: %v", err)
	}
	hasEvents := false
	for _, id := range resSrv.ObjectIDs {
		if id == "o-orders" {
			t.Fatalf("expected srv-2 scope to exclude srv-1 o-orders, got %v", resSrv.ObjectIDs)
		}
		if id == "o-events" {
			hasEvents = true
		}
	}
	if !hasEvents {
		t.Fatalf("expected srv-2 scope to include o-events, got %v", resSrv.ObjectIDs)
	}

	// 4. BuildManualInferencePrompt forces OmitTargetKeys=false so AI drafts get canonical target_keys.
	prompt, err := h.svc.BuildManualInferencePrompt(exporter.ExportRequest{
		ObjectIDs:      []string{"o-orders"},
		Format:         exporter.FormatMarkdown,
		OmitTargetKeys: true,
	})
	if err != nil {
		t.Fatalf("BuildManualInferencePrompt: %v", err)
	}
	if !strings.Contains(prompt, "Target key: `srv-1/Ventas/dbo.Orders`") {
		t.Fatalf("expected BuildManualInferencePrompt to force target keys even when OmitTargetKeys=true:\n%s", prompt)
	}
}
