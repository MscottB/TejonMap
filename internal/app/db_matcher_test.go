package app

import (
	"context"
	"testing"

	"tejonmap/internal/storage"
)

func TestMatchDatabasesByIdentifiers(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	st := h.store
	svc := h.svc

	srv := storage.ServerRecord{
		ID:       "srv-match",
		Name:     "SQL-ERP",
		Engine:   storage.EngineMSSQL,
		Host:     "10.1.1.1",
		Port:     1433,
		Username: "tejonmap_ro",
	}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := st.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-active", ServerID: srv.ID, Name: "ERP_PROD", State: "ONLINE", Accessible: true},
			{ID: "db-old", ServerID: srv.ID, Name: "ERP_OLD", State: "ONLINE", Accessible: true},
		},
		UsageStats: []storage.ObjectUsageStatRecord{
			{
				ID:           "usgdb-active",
				ServerID:     srv.ID,
				Scope:        "database",
				DatabaseName: "ERP_PROD",
				LastWriteAt:  "2026-12-12 18:00:00",
				LastReadAt:   "2026-12-12 18:05:00",
			},
			{
				ID:           "usgdb-old",
				ServerID:     srv.ID,
				Scope:        "database",
				DatabaseName: "ERP_OLD",
				LastWriteAt:  "2024-01-10 08:00:00",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	seedDB := func(dbID string, includeSP bool) {
		snap := storage.DatabaseSnapshot{
			Objects: []storage.DBObjectRecord{
				{ID: dbID + "-obj-orders", DatabaseID: dbID, SchemaName: "dbo", Name: "Pedidos", ObjectType: "table"},
			},
			Columns: []storage.ColumnRecord{
				{
					ID:                dbID + "-col-id",
					ObjectID:          dbID + "-obj-orders",
					OrdinalPos:        1,
					Name:              "pedido_id",
					DataType:          "bigint",
					IsNullable:        false,
					IsPK:              true,
					CheckOrEnumValues: "",
				},
				{
					ID:                dbID + "-col-st",
					ObjectID:          dbID + "-obj-orders",
					OrdinalPos:        2,
					Name:              "estado",
					DataType:          "varchar(20)",
					IsNullable:        false,
					DefaultExpr:       "'PENDIENTE'",
					CheckOrEnumValues: "estado IN ('PENDIENTE','CERRADO')",
				},
			},
		}
		if includeSP {
			snap.Routines = []storage.RoutineRecord{
				{ID: dbID + "-rt-close", DatabaseID: dbID, SchemaName: "dbo", Name: "sp_CerrarPedido", RoutineType: "procedure"},
			}
		}
		if err := st.ReplaceDatabaseSnapshot(ctx, dbID, snap); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot %s: %v", dbID, err)
		}
	}
	seedDB("db-active", true)
	seedDB("db-old", false)

	res, err := svc.MatchDatabasesByIdentifiers(MatchDatabasesRequest{
		RawTerms: "[dbo].[Pedidos], Pedidos.estado, sp_CerrarPedido, columna_inexistente",
	})
	if err != nil {
		t.Fatalf("MatchDatabasesByIdentifiers: %v", err)
	}
	if len(res.Terms) != 4 {
		t.Fatalf("expected 4 parsed terms, got %+v", res.Terms)
	}
	if len(res.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %+v", res.Candidates)
	}

	top := res.Candidates[0]
	if top.DatabaseName != "ERP_PROD" {
		t.Fatalf("expected ERP_PROD ranked first, got %s", top.DatabaseName)
	}
	if top.MatchedTermsCount != 3 || top.CoveragePct != 75 {
		t.Fatalf("unexpected coverage for ERP_PROD: %+v", top)
	}
	if len(top.MissingTerms) != 1 || top.MissingTerms[0] != "columna_inexistente" {
		t.Fatalf("unexpected missing terms: %+v", top.MissingTerms)
	}
	if top.Usage == nil || top.Usage.LastWriteAt != "2026-12-12 18:00:00" {
		t.Fatalf("expected usage attached to candidate, got %+v", top.Usage)
	}

	var foundCol *DatabaseTermMatch
	for i := range top.Matches {
		if top.Matches[i].Kind == "column" && top.Matches[i].ColumnName == "estado" {
			foundCol = &top.Matches[i]
			break
		}
	}
	if foundCol == nil || foundCol.DataType != "varchar(20)" || foundCol.DefaultExpr != "'PENDIENTE'" {
		t.Fatalf("expected exact column metadata for Pedidos.estado, got %+v", foundCol)
	}
}
