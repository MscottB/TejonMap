package analyzer

import (
	"testing"

	"tejonmap/internal/storage"
)

func TestPR5_B7_CrossDBWritesAndEmptySchemaMSSQL(t *testing.T) {
	dbs := []storage.DatabaseRecord{
		{ID: "db-a", Name: "A"},
		{ID: "db-b", Name: "B"},
	}
	objsByDB := map[string][]storage.DBObjectRecord{
		"db-b": {
			{ID: "obj-t", DatabaseID: "db-b", SchemaName: "dbo", Name: "T", ObjectType: "table"},
		},
	}
	sqls := []struct {
		name string
		sql  string
	}{
		{"INSERT with column list", "INSERT INTO B.dbo.T(col1, col2) VALUES (1, 2)"},
		{"MERGE without INTO", "MERGE B.dbo.T AS dst USING dbo.Src AS src ON dst.id = src.id WHEN MATCHED THEN UPDATE SET dst.x = 1;"},
		{"DELETE without FROM", "DELETE B.dbo.T WHERE id = 1"},
		{"INSERT empty schema B..T", "INSERT INTO B..T VALUES (1)"},
		{"UPDATE empty schema B..T", "UPDATE B..T SET x = 1"},
		{"TRUNCATE TABLE cross-DB", "TRUNCATE TABLE B.dbo.T"},
	}
	for _, tc := range sqls {
		t.Run(tc.name, func(t *testing.T) {
			reads, writes := CrossDBTableAccess(storage.EngineMSSQL, tc.sql, "A", dbs, objsByDB)
			if len(writes) != 1 || writes[0].Object.ID != "obj-t" {
				t.Fatalf("expected 1 cross-DB write to B.dbo.T, got writes=%+v reads=%+v", writes, reads)
			}
		})
	}

	// EXEC B..sp must parse TargetDB="B", TargetSchema="", TargetName="sp".
	an := AnalyzeRoutineExecution(storage.EngineMSSQL, storage.RoutineRecord{
		ID: "rt-1", SchemaName: "dbo", Name: "sp_caller", RoutineType: "procedure",
		Definition: "CREATE PROCEDURE dbo.sp_caller AS BEGIN EXEC B..sp_remote 1; END",
	}, nil)
	if len(an.Calls) != 1 || an.Calls[0].TargetDB != "B" || an.Calls[0].TargetName != "sp_remote" {
		t.Fatalf("expected EXEC B..sp_remote -> TargetDB=B TargetName=sp_remote, got %+v", an.Calls)
	}
}

func TestPR5_B8_MaskCrossDBPreventsFalseLocalWrites(t *testing.T) {
	// MySQL: INSERT INTO otra.clientes must NOT mark local ventas.clientes as written.
	localMySQL := []storage.DBObjectRecord{{ID: "loc-cli", SchemaName: "", Name: "clientes", ObjectType: "table"}}
	knownMy := map[string]bool{"ventas": true, "otra": true}
	rMy, wMy := TableAccessForDB(storage.EngineMySQL, "INSERT INTO otra.clientes VALUES (1)", "ventas", knownMy, localMySQL)
	if len(rMy) != 0 || len(wMy) != 0 {
		t.Fatalf("MySQL cross-DB INSERT falsely matched local clientes: reads=%+v writes=%+v", rMy, wMy)
	}

	// MSSQL: UPDATE c SET ... FROM B.dbo.Clientes c must NOT mark local dbo.Clientes as written.
	localMS := []storage.DBObjectRecord{{ID: "loc-ms", SchemaName: "dbo", Name: "Clientes", ObjectType: "table"}}
	knownMS := map[string]bool{"a": true, "b": true}
	rMS, wMS := TableAccessForDB(storage.EngineMSSQL, "UPDATE c SET c.estado = 1 FROM B.dbo.Clientes c WHERE c.id = 5", "A", knownMS, localMS)
	if len(rMS) != 0 || len(wMS) != 0 {
		t.Fatalf("MSSQL cross-DB UPDATE FROM falsely matched local dbo.Clientes: reads=%+v writes=%+v", rMS, wMS)
	}
}

func TestPR5_B9_PGQuotedTrigger_MySQLIdentsAndCall_MSSQLEncryptedTrigger(t *testing.T) {
	// PG: public."Orders" must not be parsed as table "public".
	pgMeta := ParseTriggerMetadata(storage.EnginePostgres, storage.RoutineRecord{
		ID: "pg-t1", SchemaName: "public", Name: "trg_orders", RoutineType: "trigger",
		Definition: `CREATE TRIGGER trg_orders AFTER INSERT OR UPDATE OF delete_flag ON public."Orders" FOR EACH ROW EXECUTE FUNCTION public.fn_audit()`,
	})
	if pgMeta.TargetSchema != "public" || pgMeta.TargetTable != "Orders" {
		t.Fatalf("PG quoted trigger table wrong: schema=%q table=%q", pgMeta.TargetSchema, pgMeta.TargetTable)
	}
	if len(pgMeta.Events) != 2 || pgMeta.Events[0] != "INSERT" || pgMeta.Events[1] != "UPDATE" {
		t.Fatalf("PG trigger events wrongly matched column delete_flag: %+v", pgMeta.Events)
	}

	// MySQL: 2024_ventas, det-ventas, and CALL p; without parentheses.
	for _, tbl := range []string{"2024_ventas", "det-ventas"} {
		myMeta := ParseTriggerMetadata(storage.EngineMySQL, storage.RoutineRecord{
			ID: "my-t-" + tbl, RoutineType: "TRIGGER", Name: "trg_" + tbl,
			Definition: "-- AFTER INSERT ON " + tbl + "\nBEGIN CALL p; END",
		})
		if myMeta.TargetTable != tbl {
			t.Fatalf("MySQL trigger table %q parsed as %q", tbl, myMeta.TargetTable)
		}
		an := AnalyzeRoutineExecution(storage.EngineMySQL, storage.RoutineRecord{
			ID: "my-t-" + tbl, RoutineType: "TRIGGER", Name: "trg_" + tbl,
			Definition: "-- AFTER INSERT ON " + tbl + "\nBEGIN CALL p; END",
		}, nil)
		if len(an.Calls) != 1 || an.Calls[0].TargetName != "p" {
			t.Fatalf("MySQL CALL p; without parens not detected: %+v", an.Calls)
		}
	}

	// MSSQL encrypted trigger with metadata in Signature.
	encMeta := ParseTriggerMetadata(storage.EngineMSSQL, storage.RoutineRecord{
		ID: "ms-enc-t", SchemaName: "dbo", Name: "trg_secret", RoutineType: "trigger",
		IsEncrypted: true, Definition: "", Signature: "ON [dbo].[Facturas] AFTER INSERT, UPDATE",
	})
	if encMeta.TargetSchema != "dbo" || encMeta.TargetTable != "Facturas" || encMeta.EventLabel != "AFTER INSERT, UPDATE" {
		t.Fatalf("MSSQL encrypted trigger fallback failed: %+v", encMeta)
	}
}
