package rag

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/analyzer"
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

func TestRetrieveZeroFKInferredRoutineTablesAndSQLCodeMode(t *testing.T) {
	ds := Dataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL_LEGACY", Engine: storage.EngineMSSQL}},
		Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: "srv-1", Name: "VentasLegacy"}},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-ped", DatabaseID: "db-1", SchemaName: "dbo", Name: "Pedidos", ObjectType: "table"},
			{ID: "obj-cli", DatabaseID: "db-1", SchemaName: "dbo", Name: "Clientes", ObjectType: "table"},
			{ID: "obj-suc", DatabaseID: "db-1", SchemaName: "dbo", Name: "Sucursales", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "obj-ped", OrdinalPos: 1, Name: "IdPedido", DataType: "int", IsPK: true},
			{ID: "c2", ObjectID: "obj-ped", OrdinalPos: 2, Name: "CodCliente", DataType: "int"},
			{ID: "c3", ObjectID: "obj-ped", OrdinalPos: 3, Name: "IdSucursal", DataType: "int"},
			{ID: "c4", ObjectID: "obj-cli", OrdinalPos: 1, Name: "CodCliente", DataType: "int", IsPK: true},
			{ID: "c5", ObjectID: "obj-cli", OrdinalPos: 2, Name: "RazonSocial", DataType: "nvarchar"},
			{ID: "c6", ObjectID: "obj-suc", OrdinalPos: 1, Name: "IdSucursal", DataType: "int", IsPK: true},
			{ID: "c7", ObjectID: "obj-suc", OrdinalPos: 2, Name: "Nombre", DataType: "nvarchar"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-1",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "usp_ProcesarCierreLegacy",
				RoutineType: "procedure",
				Definition:  "CREATE PROCEDURE dbo.usp_ProcesarCierreLegacy AS SELECT p.IdPedido FROM dbo.Pedidos p JOIN dbo.Clientes c ON p.CodCliente = c.CodCliente",
			},
		},
	}

	// 1. Query matching SP should pull its referenced tables (routine_table) and inferred neighbors (key_column_match)
	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:                    "usp_ProcesarCierreLegacy",
		IncludeRoutines:          true,
		IncludeInferredRelations: true,
	})
	if err != nil {
		t.Fatalf("Retrieve routine query failed: %v", err)
	}
	reasonByID := make(map[string]string)
	for _, item := range res.Items {
		reasonByID[item.ID] = item.Reason
	}
	if _, ok := reasonByID["obj-ped"]; !ok {
		t.Fatalf("expected obj-ped via routine_table, got items=%+v", res.Items)
	}
	if _, ok := reasonByID["obj-suc"]; !ok {
		t.Fatalf("expected obj-suc via key_column_match from obj-ped, got items=%+v", res.Items)
	}

	// 2. SQL/code mode should extract identifiers and expand inferred JOIN neighbors
	resCode, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:                    "Msg 207: Invalid column name 'IdPedido' in dbo.Pedidos",
		Mode:                     "sql_code",
		IncludeRoutines:          true,
		IncludeInferredRelations: true,
	})
	if err != nil {
		t.Fatalf("Retrieve sql_code failed: %v", err)
	}
	hasPed, hasCli := false, false
	for _, item := range resCode.Items {
		if item.ID == "obj-ped" {
			hasPed = true
		}
		if item.ID == "obj-cli" {
			hasCli = true
		}
	}
	if !hasPed || !hasCli {
		t.Fatalf("expected sql_code mode to retrieve obj-ped and join neighbor obj-cli, got items=%+v", resCode.Items)
	}
}

func TestF29RAGRetrieverUsesTableAccessForDB(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{{ID: "srv-1", Name: "SQL_1", Engine: storage.EngineMSSQL}},
		Databases: []storage.DatabaseRecord{
			{ID: "db-a", ServerID: "srv-1", Name: "DB_A"},
			{ID: "db-b", ServerID: "srv-1", Name: "DB_B"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-a-shared", DatabaseID: "db-a", SchemaName: "dbo", Name: "SharedTbl", ObjectType: "table"},
			{ID: "obj-b-shared", DatabaseID: "db-b", SchemaName: "dbo", Name: "SharedTbl", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-cross",
				DatabaseID:  "db-a",
				SchemaName:  "dbo",
				Name:        "usp_CrossDBOnly",
				RoutineType: "procedure",
				Definition:  "CREATE PROC dbo.usp_CrossDBOnly AS UPDATE DB_B.dbo.SharedTbl SET x = 1",
			},
		},
	}

	res, err := Retrieve(context.Background(), ds, SmartContextRequest{
		Query:           "usp_CrossDBOnly",
		IncludeRoutines: true,
	})
	if err != nil {
		t.Fatalf("Retrieve cross-DB routine failed: %v", err)
	}
	for _, id := range res.ObjectIDs {
		if id == "obj-a-shared" {
			t.Fatalf("F29: DB_A.dbo.SharedTbl must not be pulled from DB_B.dbo.SharedTbl write (items=%+v)", res.Items)
		}
	}
}

func TestF35cRAGSQLCodeIdentifiersTruncated(t *testing.T) {
	uniq := make([]string, 0, 95)
	for i := 0; i < 95; i++ {
		uniq = append(uniq, "col_unique_"+string(rune('a'+(i/26)))+string(rune('a'+(i%26)))+"x")
	}
	sqlText := "SELECT " + strings.Join(uniq, ", ") + " FROM main_tbl"
	res, err := Retrieve(context.Background(), Dataset{}, SmartContextRequest{
		Query: sqlText,
		Mode:  "sql_code",
	})
	if err != nil {
		t.Fatalf("Retrieve sql_code truncated failed: %v", err)
	}
	if !res.IdentifiersTruncated || res.MaxIdentifiers != analyzer.MaxSQLCodeIdentifiers || res.TotalIdentifiersInput < 95 {
		t.Fatalf("F35c: expected IdentifiersTruncated=true Max=%d Total>=95, got trunc=%v max=%d total=%d",
			analyzer.MaxSQLCodeIdentifiers, res.IdentifiersTruncated, res.MaxIdentifiers, res.TotalIdentifiersInput)
	}
}
