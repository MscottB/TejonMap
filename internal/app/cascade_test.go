package app

import (
	"context"
	"testing"

	"tejonmap/internal/storage"
)

// Full 4-hop SQL Server cross-DB domino chain:
// DB1.Facturas -> trg_Facturas_AU -> sp_ActualizarSaldo -> DB2.Saldos -> trg_Saldos_Audit -> DB2.Auditoria
func TestExecutionCascadeMSSQLCrossDBDomino(t *testing.T) {
	h := newTestHarness(t)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-ERP", Engine: storage.EngineMSSQL, Host: "10.1.1.10", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	ctx := context.Background()
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-erp", ServerID: srv.ID, Name: "ERP_DB", State: "ONLINE", Accessible: true},
			{ID: "db-fin", ServerID: srv.ID, Name: "FIN_DB", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-erp", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-fac", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Facturas", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-trg-fac", DatabaseID: "db-erp", SchemaName: "dbo", Name: "trg_Facturas_AU", RoutineType: "TRIGGER",
				Definition: "CREATE TRIGGER dbo.trg_Facturas_AU ON dbo.Facturas AFTER UPDATE AS BEGIN EXEC dbo.sp_ActualizarSaldo; END",
			},
			{
				ID: "rt-sp-saldo", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_ActualizarSaldo", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.sp_ActualizarSaldo AS BEGIN UPDATE FIN_DB.dbo.Saldos SET Total = Total + 1; END",
			},
			{
				ID: "rt-sp-report", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_ReporteFacturas", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.sp_ReporteFacturas AS BEGIN SELECT * FROM dbo.Facturas; END",
			},
		},
		CodeReferences: []storage.CodeReferenceRecord{
			{
				ID: "ref-fin-saldos", SourceDatabaseID: "db-erp", SourceRoutineOrObjectName: "dbo.sp_ActualizarSaldo",
				SourceType: "PROCEDURE", TargetDBRaw: "FIN_DB", TargetSchemaRaw: "dbo", TargetObjectRaw: "Saldos", RefKind: "3part",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-erp: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-fin", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-saldos", DatabaseID: "db-fin", SchemaName: "dbo", Name: "Saldos", ObjectType: "TABLE"},
			{ID: "obj-audit", DatabaseID: "db-fin", SchemaName: "dbo", Name: "Auditoria", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-trg-saldos", DatabaseID: "db-fin", SchemaName: "dbo", Name: "trg_Saldos_Audit", RoutineType: "TRIGGER",
				Definition: "CREATE TRIGGER dbo.trg_Saldos_Audit ON dbo.Saldos AFTER UPDATE AS BEGIN INSERT INTO dbo.Auditoria(Msg) VALUES ('changed'); END",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-fin: %v", err)
	}

	// 1. Downstream WritesOnly=true from Facturas: must trace all 5 hops and EXCLUDE pure reader sp_ReporteFacturas.
	res, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-fac", Direction: "downstream", MaxDepth: 5, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade downstream: %v", err)
	}
	if res.Summary.TotalNodes != 6 || res.Summary.TablesAffected != 2 || res.Summary.TriggersHit != 2 || res.Summary.RoutinesHit != 1 || res.Summary.CrossDBHops != 1 {
		t.Fatalf("unexpected downstream summary: %+v\nnodes=%+v\nedges=%+v", res.Summary, res.Nodes, res.Edges)
	}
	for _, n := range res.Nodes {
		if n.EntityID == "rt-sp-report" {
			t.Fatalf("WritesOnly=true must exclude pure reader sp_ReporteFacturas")
		}
	}

	// 2. Downstream WritesOnly=false includes pure reader sp_ReporteFacturas.
	resAll, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-fac", Direction: "downstream", MaxDepth: 5, WritesOnly: false,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade downstream all: %v", err)
	}
	if resAll.Summary.TotalNodes != 7 {
		t.Fatalf("expected 7 nodes with WritesOnly=false, got %d", resAll.Summary.TotalNodes)
	}

	// 3. Upstream from FIN_DB.Auditoria traces all the way back across DBs to ERP_DB.Facturas!
	up, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-audit", Direction: "upstream", MaxDepth: 5, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade upstream: %v", err)
	}
	foundFacturas := false
	for _, n := range up.Nodes {
		if n.EntityID == "obj-fac" && n.Depth == -5 {
			foundFacturas = true
		}
	}
	if !foundFacturas {
		t.Fatalf("expected upstream from FIN_DB.Auditoria to reach ERP_DB.Facturas at depth -5, got nodes=%+v", up.Nodes)
	}

	// 4. Enriched GetObjectLineage separates Triggers from Readers.
	lin, err := h.svc.GetObjectLineage("obj-fac")
	if err != nil {
		t.Fatalf("GetObjectLineage: %v", err)
	}
	if len(lin.Triggers) != 1 || lin.Triggers[0].Name != "trg_Facturas_AU" || lin.Triggers[0].TriggerEvent != "AFTER UPDATE" {
		t.Fatalf("expected 1 trigger on Facturas, got %+v", lin.Triggers)
	}
	if len(lin.Readers) != 1 || lin.Readers[0].Name != "sp_ReporteFacturas" {
		t.Fatalf("expected only sp_ReporteFacturas as reader (trigger header must not be a reader), got %+v", lin.Readers)
	}
}

func TestExecutionCascadeCyclesDynamicAndEncrypted(t *testing.T) {
	h := newTestHarness(t)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-CYC", Engine: storage.EngineMSSQL, Host: "10.1.1.11", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	ctx := context.Background()
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-c", ServerID: srv.ID, Name: "CycleDB", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-c", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Routines: []storage.RoutineRecord{
			{ID: "rt-a", DatabaseID: "db-c", SchemaName: "dbo", Name: "sp_A", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.sp_A AS BEGIN EXEC dbo.sp_B; EXEC dbo.sp_Enc; END"},
			{ID: "rt-b", DatabaseID: "db-c", SchemaName: "dbo", Name: "sp_B", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.sp_B AS BEGIN EXEC dbo.sp_A; EXEC sp_executesql N'SELECT 1'; END"},
			{ID: "rt-enc", DatabaseID: "db-c", SchemaName: "dbo", Name: "sp_Enc", RoutineType: "PROCEDURE", IsEncrypted: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	res, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "rt-a", Direction: "downstream", MaxDepth: 4, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade cycle: %v", err)
	}
	if res.Summary.CyclesDetected != 1 {
		t.Fatalf("expected 1 cycle detected, got %+v", res.Summary)
	}
	if res.Summary.DynamicSQLCount != 1 || res.Summary.EncryptedCount != 1 {
		t.Fatalf("expected DynamicSQLCount=1 and EncryptedCount=1, got %+v", res.Summary)
	}
	hasCycleEdge := false
	for _, e := range res.Edges {
		if e.Source == "rt:rt-b" && e.Target == "rt:rt-a" && e.IsCycle {
			hasCycleEdge = true
		}
	}
	if !hasCycleEdge {
		t.Fatalf("expected cycle edge rt:rt-b -> rt:rt-a, got %+v", res.Edges)
	}
}

func TestExecutionCascadePostgresAndMySQL(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// PostgreSQL: orders -> trg_orders -> EXECUTE FUNCTION fn_sync -> PERFORM fn_log -> audit_log
	pgSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-PG", Engine: storage.EnginePostgres, Host: "10.1.1.20", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer pg: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, pgSrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-pg", ServerID: pgSrv.ID, Name: "shop", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta pg: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-pg", storage.DatabaseSnapshot{
		ServerID: pgSrv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "pg-orders", DatabaseID: "db-pg", SchemaName: "public", Name: "orders", ObjectType: "TABLE"},
			{ID: "pg-audit", DatabaseID: "db-pg", SchemaName: "public", Name: "audit_log", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "pg-trg", DatabaseID: "db-pg", SchemaName: "public", Name: "orders.trg_orders", RoutineType: "trigger",
				Definition: "CREATE TRIGGER trg_orders AFTER INSERT ON public.orders FOR EACH ROW EXECUTE FUNCTION public.fn_sync()"},
			{ID: "pg-sync", DatabaseID: "db-pg", SchemaName: "public", Name: "fn_sync", RoutineType: "FUNCTION",
				Definition: "CREATE FUNCTION public.fn_sync() RETURNS trigger AS $$ BEGIN PERFORM public.fn_log(); RETURN NEW; END; $$ LANGUAGE plpgsql;"},
			{ID: "pg-log", DatabaseID: "db-pg", SchemaName: "public", Name: "fn_log", RoutineType: "FUNCTION",
				Definition: "CREATE FUNCTION public.fn_log() RETURNS void AS $$ BEGIN INSERT INTO public.audit_log VALUES (1); END; $$ LANGUAGE plpgsql;"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot pg: %v", err)
	}

	pgRes, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "pg-orders", Direction: "downstream", MaxDepth: 5, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade pg: %v", err)
	}
	if pgRes.Summary.TotalNodes != 5 || pgRes.Summary.TablesAffected != 1 || pgRes.Summary.TriggersHit != 1 || pgRes.Summary.RoutinesHit != 2 {
		t.Fatalf("unexpected PG cascade summary: %+v nodes=%+v", pgRes.Summary, pgRes.Nodes)
	}

	// MySQL: pedidos -> trg_pedidos -> CALL sp_recalc -> archive_db.resumen
	mySrv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-MY", Engine: storage.EngineMySQL, Host: "10.1.1.30", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer my: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, mySrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-shop", ServerID: mySrv.ID, Name: "shop_db", State: "ONLINE", Accessible: true},
			{ID: "db-arch", ServerID: mySrv.ID, Name: "archive_db", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta my: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-shop", storage.DatabaseSnapshot{
		ServerID: mySrv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "my-ped", DatabaseID: "db-shop", Name: "pedidos", ObjectType: "TABLE"}},
		Routines: []storage.RoutineRecord{
			{ID: "my-trg", DatabaseID: "db-shop", Name: "trg_pedidos_ai", RoutineType: "TRIGGER",
				Definition: "-- AFTER INSERT ON pedidos\nBEGIN CALL sp_recalc(); END"},
			{ID: "my-sp", DatabaseID: "db-shop", Name: "sp_recalc", RoutineType: "PROCEDURE",
				Definition: "BEGIN UPDATE archive_db.resumen SET total = total + 1; END"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-shop: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-arch", storage.DatabaseSnapshot{
		ServerID: mySrv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "my-res", DatabaseID: "db-arch", Name: "resumen", ObjectType: "TABLE"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-arch: %v", err)
	}

	myRes, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "my-ped", Direction: "downstream", MaxDepth: 4, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade mysql: %v", err)
	}
	if myRes.Summary.TotalNodes != 4 || myRes.Summary.TablesAffected != 1 || myRes.Summary.CrossDBHops != 1 {
		t.Fatalf("unexpected MySQL cascade summary: %+v nodes=%+v", myRes.Summary, myRes.Nodes)
	}
}

func TestGetExecutionCascadeImpactedApplications(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-ERP", Engine: storage.EngineMSSQL, Host: "10.1.2.10", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-erp", ServerID: srv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-erp", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-orders", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"},
			{ID: "obj-ledger", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Ledger", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-trg", DatabaseID: "db-erp", SchemaName: "dbo", Name: "tr_Orders_Ledger", RoutineType: "TRIGGER",
				Definition: "CREATE TRIGGER dbo.tr_Orders_Ledger ON dbo.Orders AFTER INSERT AS BEGIN INSERT INTO dbo.Ledger(Amount) SELECT Total FROM inserted; END",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	appDirect, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "Portal Contable", Kind: "application", Environment: "production", Criticality: "critical",
	})
	if err != nil {
		t.Fatalf("SaveApplication direct: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appDirect.ID,
		Items: []ApplicationAssetInput{
			{
				AssetKind:   "object",
				AssetKey:    storage.AnnotationKeyObject(srv.ID, "CoreERP", "dbo", "Ledger"),
				DisplayName: "CoreERP.dbo.Ledger",
				UsageRole:   "read_write",
			},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets direct: %v", err)
	}

	appDB, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "Suite ERP", Kind: "platform", Environment: "production", Criticality: "high",
	})
	if err != nil {
		t.Fatalf("SaveApplication db: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appDB.ID,
		Items: []ApplicationAssetInput{
			{
				AssetKind:   "database",
				AssetKey:    storage.AnnotationKeyDatabase(srv.ID, "CoreERP"),
				DisplayName: "CoreERP",
				UsageRole:   "owner",
			},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets db: %v", err)
	}

	res, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-orders", Direction: "downstream", MaxDepth: 4, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade: %v", err)
	}
	if res.Summary.ImpactedAppsCount != 2 || len(res.ImpactedApps) != 2 {
		t.Fatalf("expected 2 impacted apps, got count=%d list=%+v", res.Summary.ImpactedAppsCount, res.ImpactedApps)
	}
	if res.ImpactedApps[0].ID != appDirect.ID || res.ImpactedApps[0].MatchScope != "direct" {
		t.Fatalf("expected critical direct app first, got %+v", res.ImpactedApps[0])
	}
	if res.ImpactedApps[1].ID != appDB.ID || res.ImpactedApps[1].MatchScope != "database" {
		t.Fatalf("expected high database app second, got %+v", res.ImpactedApps[1])
	}

	var foundLedger bool
	for _, n := range res.Nodes {
		if n.EntityID == "obj-ledger" {
			foundLedger = true
			if len(n.Applications) != 1 || n.Applications[0].ID != appDirect.ID {
				t.Fatalf("expected direct app attached to Ledger node, got %+v", n.Applications)
			}
		}
	}
	if !foundLedger {
		t.Fatalf("expected obj-ledger node in cascade result")
	}
}

func TestExecutionCascadeDiamondConvergenceNotCycle(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{
		ID: "srv-diamond", Name: "SQL-Diamond", Engine: storage.EngineMSSQL,
		Host: "10.0.0.88", Port: 1433, AuthMode: storage.AuthSQL, Username: "ro",
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-d", ServerID: srv.ID, Name: "OpsDB", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-d", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-buses", DatabaseID: "db-d", SchemaName: "dbo", Name: "Buses", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-root", DatabaseID: "db-d", SchemaName: "dbo", Name: "SP_Genera_Marcas", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.SP_Genera_Marcas AS BEGIN UPDATE dbo.Buses SET Active = 1; EXEC dbo.corrigeBusesTofito; EXEC dbo.CreaListaEgresosDia; END",
			},
			{
				ID: "rt-fix", DatabaseID: "db-d", SchemaName: "dbo", Name: "corrigeBusesTofito", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.corrigeBusesTofito AS BEGIN UPDATE dbo.Buses SET Active = 0; SELECT dbo.GetTurnoReal(1); END",
			},
			{
				ID: "rt-egresos", DatabaseID: "db-d", SchemaName: "dbo", Name: "CreaListaEgresosDia", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.CreaListaEgresosDia AS BEGIN SELECT dbo.GetTurnoReal(2); END",
			},
			{
				ID: "rt-fn", DatabaseID: "db-d", SchemaName: "dbo", Name: "GetTurnoReal", RoutineType: "FUNCTION",
				Definition: "CREATE FUNCTION dbo.GetTurnoReal(@id INT) RETURNS INT AS BEGIN RETURN @id; END",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	res, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "rt-root", Direction: "downstream", MaxDepth: 4, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade diamond: %v", err)
	}
	if res.Summary.CyclesDetected != 0 {
		t.Fatalf("expected 0 cycles on DAG diamond convergence, got %d edges=%+v", res.Summary.CyclesDetected, res.Edges)
	}
	writeEdgesToBuses := 0
	for _, e := range res.Edges {
		if e.IsCycle {
			t.Fatalf("unexpected false cycle edge: %+v", e)
		}
		if e.Target == "obj:obj-buses" && e.EdgeKind == "writes" {
			writeEdgesToBuses++
		}
	}
	if writeEdgesToBuses != 2 {
		t.Fatalf("expected 2 non-cycle write edges to dbo.Buses, got %d edges=%+v", writeEdgesToBuses, res.Edges)
	}
}
