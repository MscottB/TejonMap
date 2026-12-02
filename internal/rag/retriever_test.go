package rag

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestRetrieveWithFTS5GraphAndBudget(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-ERP", Engine: storage.EngineMSSQL},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "ParkingDB"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-tickets", DatabaseID: "db-1", SchemaName: "dbo", Name: "Tickets", ObjectType: "table", Description: "Registro de entradas y salidas"},
			{ID: "obj-boletas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Boletas", ObjectType: "table", Description: "Documentos de cobro y facturacion"},
			{ID: "obj-tarifas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Tarifas", ObjectType: "table", Description: "Tarifas por hora"},
			{ID: "obj-logs", DatabaseID: "db-1", SchemaName: "dbo", Name: "AuditLogs", ObjectType: "table", Description: "Trazas de auditoria " + strings.Repeat("detalle ", 3000)},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "obj-boletas", Name: "TicketId", DataType: "bigint"},
			{ID: "c2", ObjectID: "obj-tickets", Name: "Patente", DataType: "varchar(12)"},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: "db-1", ConstraintName: "FK_Boletas_Tickets", SrcObjectID: "obj-boletas", SrcColumn: "TicketId", DstObjectID: "obj-tickets", DstColumn: "Id"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-cierre",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "sp_CerrarBoleta",
				RoutineType: "procedure",
				Signature:   "(@BoletaId bigint)",
				Definition:  "CREATE PROCEDURE dbo.sp_CerrarBoleta AS UPDATE dbo.Boletas SET Estado = 'PAGADA'",
			},
		},
		SavedQueries: []storage.SavedQueryRecord{
			{
				ID:           "sq-1",
				ServerID:     "srv-1",
				DatabaseID:   "db-1",
				DatabaseName: "ParkingDB",
				Title:        "Boletas pendientes del día",
				Description:  "Consulta solo lectura para revisar cobros abiertos",
				SQLText:      "SELECT TOP 50 Id, Total FROM dbo.Boletas WHERE Estado = 'ABIERTA'",
				GroupName:    "Cobros",
				Tags:         []string{"facturacion", "ejemplo"},
			},
		},
		Bookmarks: []storage.CatalogBookmarkRecord{
			{
				ID:                 "bm-1",
				TargetKind:         "routine",
				TargetID:           "rt-cierre",
				ServerID:           "srv-1",
				DatabaseID:         "db-1",
				Label:              "dbo.sp_CerrarBoleta",
				GroupName:          "Cobros",
				Tags:               []string{"Ejemplo", "Cierre"},
				IsFavorite:         true,
				RecommendedAccount: "svc_cierre_ro",
				Notes:              "SP de ejemplo para cierre de caja",
			},
		},
	}

	// Diacritics ("facturación") and punctuation ("?!:") must sanitize cleanly and match "facturacion" via FTS5.
	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:               "¿Cómo funciona la facturación y cierre de caja?: ayuda!",
		TokenBudget:         6000,
		IncludeFKNeighbors:  true,
		IncludeRoutines:     true,
		IncludeSavedQueries: true,
	})
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(res.ObjectIDs) == 0 {
		t.Fatalf("expected object hits, got %+v", res)
	}
	hasBoletas := false
	hasTicketsFK := false
	for _, id := range res.ObjectIDs {
		if id == "obj-boletas" {
			hasBoletas = true
		}
		if id == "obj-tickets" {
			hasTicketsFK = true
		}
	}
	if !hasBoletas || !hasTicketsFK {
		t.Fatalf("expected obj-boletas and 1-hop FK neighbor obj-tickets, got objects=%v items=%+v", res.ObjectIDs, res.Items)
	}
	if len(res.RoutineIDs) == 0 || res.RoutineIDs[0] != "rt-cierre" {
		t.Fatalf("expected rt-cierre matched/expanded, got %v", res.RoutineIDs)
	}
	if len(res.SavedQueryIDs) == 0 || res.SavedQueryIDs[0] != "sq-1" {
		t.Fatalf("expected sq-1 included, got %v", res.SavedQueryIDs)
	}
	if res.EstimatedTokens > 6000 {
		t.Fatalf("estimated tokens exceeded budget: %d", res.EstimatedTokens)
	}

	// Tight budget must cap expansion/extra items cleanly.
	capped, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:              "facturación auditoria cierre",
		TokenBudget:        1000,
		IncludeFKNeighbors: true,
		IncludeRoutines:    true,
	})
	if err != nil {
		t.Fatalf("Retrieve tight budget failed: %v", err)
	}
	if capped.EstimatedTokens > 1000 && len(capped.Items) > 1 {
		t.Fatalf("expected budget enforcement, got tokens=%d items=%d", capped.EstimatedTokens, len(capped.Items))
	}
}
