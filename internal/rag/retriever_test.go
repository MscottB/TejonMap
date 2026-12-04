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

func TestRetrievePrioritizesTitleOverBodyWithCorrectedBM25Weights(t *testing.T) {
	ds := Dataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL-1"}},
		Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: "srv-1", Name: "ERP"}},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-body-only", DatabaseID: "db-1", SchemaName: "dbo", Name: "MiscLog", ObjectType: "table", Description: "Notas mencionan cobranza en el cuerpo solamente"},
			{ID: "obj-title-hit", DatabaseID: "db-1", SchemaName: "dbo", Name: "Cobranza", ObjectType: "table", Description: "Registro principal"},
			{ID: "obj-unrelated-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Clientes", ObjectType: "table", Description: "Maestro de clientes"},
			{ID: "obj-unrelated-2", DatabaseID: "db-1", SchemaName: "dbo", Name: "Productos", ObjectType: "table", Description: "Catalogo de productos"},
			{ID: "obj-unrelated-3", DatabaseID: "db-1", SchemaName: "dbo", Name: "Sucursales", ObjectType: "table", Description: "Lista de sucursales"},
		},
	}
	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:              "Cobranza",
		TokenBudget:        4000,
		IncludeFKNeighbors: false,
		IncludeRoutines:    false,
	})
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(res.Items) < 2 || res.Items[0].ID != "obj-title-hit" {
		t.Fatalf("expected title match obj-title-hit to rank first ahead of body match, got items=%+v", res.Items)
	}
	if res.Items[0].Score <= res.Items[1].Score {
		t.Fatalf("expected higher BM25 score on title hit (%v) than body hit (%v)", res.Items[0].Score, res.Items[1].Score)
	}
}

func TestRetrieveMatchesDependencyNoteOnBothSourceAndTarget(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL_ERP"},
			{ID: "srv-2", Name: "PG_BI"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "SalesDB"},
			{ID: "db-2", ServerID: "srv-2", Name: "WarehouseDB"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-src", DatabaseID: "db-1", SchemaName: "dbo", Name: "AlphaOrders", ObjectType: "table"},
			{ID: "obj-dst", DatabaseID: "db-2", SchemaName: "public", Name: "BetaLedger", ObjectType: "table"},
		},
		Dependencies: []storage.CatalogDependencyRecord{
			{
				ID:         "dep-concil",
				SourceKind: "object",
				SourceKey:  storage.AnnotationKeyObject("srv-1", "SalesDB", "dbo", "AlphaOrders"),
				TargetKind: "object",
				TargetKey:  storage.AnnotationKeyObject("srv-2", "WarehouseDB", "public", "BetaLedger"),
				Notes:      "Sincronización nocturna kxconciliacion hacia tablero financiero",
			},
		},
	}

	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:              "kxconciliacion",
		IncludeFKNeighbors: false,
	})
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	hasSrc, hasDst := false, false
	for _, id := range res.ObjectIDs {
		if id == "obj-src" {
			hasSrc = true
		}
		if id == "obj-dst" {
			hasDst = true
		}
	}
	if !hasSrc || !hasDst {
		t.Fatalf("expected dependency note query to retrieve both source and target objects, got ObjectIDs=%v", res.ObjectIDs)
	}
}

func TestRetrieveMatchesRoutineDependencyNote(t *testing.T) {
	ds := Dataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL_ERP"}},
		Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: "srv-1", Name: "SalesDB"}},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "usp_SyncERP", RoutineType: "procedure", Definition: "SELECT 1"},
		},
		Dependencies: []storage.CatalogDependencyRecord{
			{
				ID:         "dep-rt",
				SourceKind: "routine",
				SourceKey:  storage.AnnotationKeyRoutine("srv-1", "SalesDB", "dbo", "usp_SyncERP"),
				TargetKind: "external",
				TargetKey:  "ERP API",
				Notes:      "Envía cierre kxrutinafacturacion nocturno",
			},
		},
	}

	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:           "kxrutinafacturacion",
		IncludeRoutines: true,
	})
	if err != nil {
		t.Fatalf("Retrieve routine failed: %v", err)
	}
	if len(res.RoutineIDs) != 1 || res.RoutineIDs[0] != "rt-1" {
		t.Fatalf("expected routine dependency note to retrieve rt-1, got RoutineIDs=%v", res.RoutineIDs)
	}
}
