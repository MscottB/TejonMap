package analyzer

import (
	"testing"

	"tejonmap/internal/storage"
)

func TestParseTriggerAndAnalyzeMSSQL(t *testing.T) {
	rt := storage.RoutineRecord{
		ID:          "rt-trg-1",
		SchemaName:  "dbo",
		Name:        "trg_Facturas_Audit",
		RoutineType: "TRIGGER",
		Definition: `
-- Comentario con EXEC dbo.sp_Ignorado
CREATE TRIGGER [dbo].[trg_Facturas_Audit]
ON [dbo].[Facturas]
AFTER INSERT, UPDATE
AS
BEGIN
    DECLARE @rc INT;
    DECLARE @txt NVARCHAR(100) = 'EXEC dbo.sp_EnTexto';
    EXEC @rc = dbo.sp_ActualizarSaldo @Id = 1;
    EXEC OtherDB.dbo.sp_NotificarCambio;
    UPDATE dbo.ResumenDiario SET Total = Total + 1;
END`,
	}

	an := AnalyzeRoutineExecution(storage.EngineMSSQL, rt, nil)
	if !an.Trigger.IsTrigger {
		t.Fatalf("expected IsTrigger=true")
	}
	if an.Trigger.TargetSchema != "dbo" || an.Trigger.TargetTable != "Facturas" {
		t.Fatalf("unexpected trigger target: %+v", an.Trigger)
	}
	if an.Trigger.EventLabel != "AFTER INSERT, UPDATE" {
		t.Fatalf("unexpected EventLabel: %q", an.Trigger.EventLabel)
	}
	if an.HasDynamicSQL {
		t.Fatalf("EXEC @rc = dbo.sp_ActualizarSaldo must not be flagged as dynamic SQL")
	}
	if len(an.Calls) != 2 {
		t.Fatalf("expected 2 routine calls, got %+v", an.Calls)
	}
	// Body should NOT mention Facturas (so TableAccess won't treat ON dbo.Facturas as a read).
	reads, writes := TableAccess(an.Trigger.Body, []storage.DBObjectRecord{
		{ID: "obj-fac", SchemaName: "dbo", Name: "Facturas"},
		{ID: "obj-res", SchemaName: "dbo", Name: "ResumenDiario"},
	})
	if len(reads) != 0 || len(writes) != 1 || writes[0].Name != "ResumenDiario" {
		t.Fatalf("unexpected trigger body table access: reads=%+v writes=%+v", reads, writes)
	}
}

func TestDetectDynamicSQLAcrossEngines(t *testing.T) {
	mssqlDyn := storage.RoutineRecord{
		ID:          "rt-dyn-ms",
		SchemaName:  "dbo",
		Name:        "sp_Dynamic",
		RoutineType: "PROCEDURE",
		Definition:  "CREATE PROCEDURE dbo.sp_Dynamic AS BEGIN EXEC sp_executesql N'SELECT 1'; END",
	}
	if an := AnalyzeRoutineExecution(storage.EngineMSSQL, mssqlDyn, nil); !an.HasDynamicSQL || len(an.Calls) != 0 {
		t.Fatalf("expected MSSQL dynamic SQL detected without system proc call, got %+v", an)
	}

	pgDyn := storage.RoutineRecord{
		ID:          "rt-dyn-pg",
		SchemaName:  "public",
		Name:        "fn_dynamic",
		RoutineType: "FUNCTION",
		Definition:  "CREATE FUNCTION public.fn_dynamic() RETURNS void AS $$ BEGIN EXECUTE format('DELETE FROM %I', 'tmp'); END; $$ LANGUAGE plpgsql;",
	}
	if an := AnalyzeRoutineExecution(storage.EnginePostgres, pgDyn, nil); !an.HasDynamicSQL {
		t.Fatalf("expected PG dynamic SQL detected, got %+v", an)
	}

	myDyn := storage.RoutineRecord{
		ID:          "rt-dyn-my",
		Name:        "sp_dyn",
		RoutineType: "PROCEDURE",
		Definition:  "BEGIN PREPARE stmt1 FROM @sql; EXECUTE stmt1; END",
	}
	if an := AnalyzeRoutineExecution(storage.EngineMySQL, myDyn, nil); !an.HasDynamicSQL {
		t.Fatalf("expected MySQL dynamic SQL detected, got %+v", an)
	}
}

func TestParseTriggerAndCallsPostgres(t *testing.T) {
	trg := storage.RoutineRecord{
		ID:          "trg-pg-1",
		SchemaName:  "public",
		Name:        "orders.trg_orders_audit",
		RoutineType: "trigger",
		Definition:  "CREATE TRIGGER trg_orders_audit AFTER INSERT OR UPDATE ON public.orders FOR EACH ROW EXECUTE FUNCTION public.fn_sync_billing()",
	}
	an := AnalyzeRoutineExecution(storage.EnginePostgres, trg, nil)
	if !an.Trigger.IsTrigger || an.Trigger.TargetSchema != "public" || an.Trigger.TargetTable != "orders" {
		t.Fatalf("unexpected PG trigger target: %+v", an.Trigger)
	}
	if an.Trigger.EventLabel != "AFTER INSERT, UPDATE" {
		t.Fatalf("unexpected PG EventLabel: %q", an.Trigger.EventLabel)
	}
	if an.HasDynamicSQL {
		t.Fatalf("PG trigger EXECUTE FUNCTION must not be flagged as dynamic SQL")
	}
	if len(an.Calls) != 1 || an.Calls[0].TargetName != "fn_sync_billing" || an.Calls[0].CallKind != "trigger_fn" {
		t.Fatalf("expected trigger_fn call to fn_sync_billing, got %+v", an.Calls)
	}

	fn := storage.RoutineRecord{
		ID:          "fn-pg-1",
		SchemaName:  "public",
		Name:        "fn_sync_billing",
		RoutineType: "FUNCTION",
		Definition:  "CREATE FUNCTION public.fn_sync_billing() RETURNS trigger AS $$ BEGIN PERFORM public.fn_write_audit(); CALL public.sp_post_entry(); RETURN NEW; END; $$ LANGUAGE plpgsql;",
	}
	anFn := AnalyzeRoutineExecution(storage.EnginePostgres, fn, nil)
	if len(anFn.Calls) != 2 {
		t.Fatalf("expected PERFORM + CALL in PG function, got %+v", anFn.Calls)
	}
}

func TestParseTriggerAndCrossDBMySQL(t *testing.T) {
	trg := storage.RoutineRecord{
		ID:          "trg-my-1",
		Name:        "trg_pedidos_ai",
		RoutineType: "TRIGGER",
		Definition:  "-- AFTER INSERT ON pedidos\nBEGIN\n  CALL sp_recalcular_totales();\n  UPDATE archive_db.resumen_pedidos SET total = total + 1;\nEND",
	}
	an := AnalyzeRoutineExecution(storage.EngineMySQL, trg, nil)
	if !an.Trigger.IsTrigger || an.Trigger.TargetTable != "pedidos" || an.Trigger.EventLabel != "AFTER INSERT" {
		t.Fatalf("unexpected MySQL trigger metadata: %+v", an.Trigger)
	}
	if len(an.Calls) != 1 || an.Calls[0].TargetName != "sp_recalcular_totales" || an.Calls[0].CallKind != "call" {
		t.Fatalf("expected MySQL CALL to sp_recalcular_totales, got %+v", an.Calls)
	}

	dbs := []storage.DatabaseRecord{
		{ID: "db-shop", Name: "shop_db"},
		{ID: "db-arch", Name: "archive_db"},
	}
	objs := map[string][]storage.DBObjectRecord{
		"db-arch": {{ID: "obj-res", DatabaseID: "db-arch", Name: "resumen_pedidos", ObjectType: "TABLE"}},
	}
	reads, writes := CrossDBTableAccess(storage.EngineMySQL, an.Trigger.Body, "shop_db", dbs, objs)
	if len(reads) != 0 || len(writes) != 1 || writes[0].Object.ID != "obj-res" || writes[0].DatabaseID != "db-arch" {
		t.Fatalf("expected cross-DB write to archive_db.resumen_pedidos, got reads=%+v writes=%+v", reads, writes)
	}
}
