package analyzer

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/storage"
)

func TestF34NoPanicsOnMalformedOrInvalidUTF8(t *testing.T) {
	t.Run("exec_backtick_space_backtick", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("F34: AnalyzeRoutineExecution panicked on EXEC ` `x: %v", r)
			}
		}()
		_ = AnalyzeRoutineExecution(storage.EngineMSSQL, storage.RoutineRecord{
			Definition: "EXEC ` `x",
		}, nil)
	})

	t.Run("invalid_utf8", func(t *testing.T) {
		bad := "SELECT * FROM dbo.Orders \xff\xfe JOIN dbo.Clients c ON \xff c.id = Orders.cid \x80 EXEC \xff` `x"
		objs := []storage.DBObjectRecord{
			{ID: "o1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		}
		rts := []storage.RoutineRecord{
			{ID: "r1", SchemaName: "dbo", Name: "sp1", RoutineType: "procedure", Definition: bad},
		}
		dbs := []storage.DatabaseRecord{{ID: "d1", Name: "OtherDB"}}
		objsByDB := map[string][]storage.DBObjectRecord{"d1": objs}

		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("F34: panicked on invalid UTF-8 input: %v", r)
			}
		}()
		_ = ParseCodeReferences("d1", "sp1", "procedure", bad)
		_ = ParseCodeReferencesForEngine(storage.EnginePostgres, "d1", "sp1", "procedure", bad)
		_ = ExtractJoinLookupPartners(bad, "cid\xff")
		_ = ExtractAllTableJoinPairs(bad)
		_ = AnalyzeRoutineExecution(storage.EngineMSSQL, storage.RoutineRecord{Definition: bad, Signature: bad}, nil)
		_ = FindRoutinesReferencing("dbo.Orders\xff", "cid\xfe", rts)
		_, _ = TableAccess(bad, objs)
		_, _ = TableAccessForDB(storage.EngineMSSQL, bad, "MainDB", map[string]bool{"otherdb": true}, objs)
		_, _ = CrossDBTableAccess(storage.EngineMSSQL, bad, "MainDB", dbs, objsByDB)
		_ = ExtractSQLCodeIdentifiers(bad)
	})
}

func TestF28RelationsPerf20kTables120kColsAnd10MBRoutine(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-table perf test in short mode")
	}

	const numTables = 20000
	const colsPerTable = 6
	objs := make([]storage.DBObjectRecord, numTables)
	cols := make([]storage.ColumnRecord, 0, numTables*colsPerTable)
	for i := 0; i < numTables; i++ {
		oid := fmt.Sprintf("o-%d", i)
		objs[i] = storage.DBObjectRecord{
			ID: oid, DatabaseID: "db-big", SchemaName: "dbo",
			Name: fmt.Sprintf("tbl_%d", i), ObjectType: "table",
		}
		cols = append(cols,
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-0", i), ObjectID: oid, Name: fmt.Sprintf("id_tbl_%d", i), DataType: "int", IsPK: true},
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-1", i), ObjectID: oid, Name: fmt.Sprintf("id_tbl_%d", (i+1)%numTables), DataType: "int"},
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-2", i), ObjectID: oid, Name: "nombre", DataType: "varchar(50)"},
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-3", i), ObjectID: oid, Name: "estado", DataType: "int"},
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-4", i), ObjectID: oid, Name: "fecha", DataType: "datetime"},
			storage.ColumnRecord{ID: fmt.Sprintf("c-%d-5", i), ObjectID: oid, Name: "notas", DataType: "text"},
		)
	}

	focus := map[string]bool{"o-0": true, "o-1": true}
	start := time.Now()
	rels := InferDatabaseRelations(InferRelationsInput{
		ServerID:       "srv-1",
		Database:       storage.DatabaseRecord{ID: "db-big", ServerID: "srv-1", Name: "BigDB"},
		Objects:        objs,
		Columns:        cols,
		FocusObjectIDs: focus,
	})
	elapsed := time.Since(start)
	if elapsed > 3*time.Second {
		t.Fatalf("F28: InferDatabaseRelations on 20k tables / 120k cols took %v (want <= 3s)", elapsed)
	}
	if len(rels) == 0 {
		t.Fatalf("F28: expected inferred relations for focus tables, got 0")
	}

	// 10 MB routine must complete well under 500ms.
	var sb strings.Builder
	chunk := "SELECT * FROM dbo.Orders o JOIN dbo.Clients c ON o.cid = c.id;\n"
	for sb.Len() < 10*1024*1024 {
		sb.WriteString(chunk)
	}
	bigStart := time.Now()
	_, truncated := ExtractAllTableJoinPairsWithInfo(sb.String())
	bigElapsed := time.Since(bigStart)
	if bigElapsed > 500*time.Millisecond {
		t.Fatalf("F28: ExtractAllTableJoinPairs on 10MB routine took %v (want <= 500ms)", bigElapsed)
	}
	if !truncated {
		t.Fatalf("F28: expected ExtractAllTableJoinPairsWithInfo truncated=true on 10MB routine")
	}

	_, warns := InferDatabaseRelationsWithWarnings(InferRelationsInput{
		ServerID: "srv-1",
		Database: storage.DatabaseRecord{ID: "db-big", ServerID: "srv-1", Name: "BigDB"},
		Objects: []storage.DBObjectRecord{
			{ID: "o-orders", DatabaseID: "db-big", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-huge", DatabaseID: "db-big", SchemaName: "dbo", Name: "sp_huge", RoutineType: "procedure", Definition: sb.String()},
		},
	})
	if len(warns) == 0 || !strings.HasPrefix(warns[0], "join_parse_truncated|dbo.sp_huge|") {
		t.Fatalf("F28: expected join_parse_truncated warning for sp_huge, got %+v", warns)
	}
}

func TestF30PKMatchCompositeTypeAndPerStatementAliasMap(t *testing.T) {
	db := storage.DatabaseRecord{ID: "db-1", ServerID: "srv-1", Name: "ERP"}
	objs := []storage.DBObjectRecord{
		{ID: "o-orders", DatabaseID: "db-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		{ID: "o-period", DatabaseID: "db-1", SchemaName: "dbo", Name: "Period", ObjectType: "table"},
		{ID: "o-cust", DatabaseID: "db-1", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
		{ID: "o-region", DatabaseID: "db-1", SchemaName: "dbo", Name: "Region", ObjectType: "table"},
		{ID: "o-clients", DatabaseID: "db-1", SchemaName: "dbo", Name: "Clients", ObjectType: "table"},
		{ID: "o-products", DatabaseID: "db-1", SchemaName: "dbo", Name: "Products", ObjectType: "table"},
		{ID: "o-cats", DatabaseID: "db-1", SchemaName: "dbo", Name: "Categories", ObjectType: "table"},
	}
	cols := []storage.ColumnRecord{
		{ID: "c1", ObjectID: "o-orders", Name: "order_id", DataType: "int", IsPK: true},
		{ID: "c2", ObjectID: "o-orders", Name: "year", DataType: "int"},
		{ID: "c3", ObjectID: "o-orders", Name: "cust_code", DataType: "varchar(20)"},
		{ID: "c4", ObjectID: "o-orders", Name: "region_key", DataType: "int"},
		// Composite PK (year, month) -> must NOT trigger pk_match
		{ID: "c5", ObjectID: "o-period", Name: "year", DataType: "int", IsPK: true},
		{ID: "c6", ObjectID: "o-period", Name: "month", DataType: "int", IsPK: true},
		// Mismatched type (int vs varchar) -> must NOT trigger pk_match
		{ID: "c7", ObjectID: "o-cust", Name: "cust_code", DataType: "int", IsPK: true},
		// Valid single-col PK with matching type -> pk_match with confidence "medium"
		{ID: "c8", ObjectID: "o-region", Name: "region_key", DataType: "int", IsPK: true},
	}

	rels := InferDatabaseRelations(InferRelationsInput{
		ServerID: "srv-1",
		Database: db,
		Objects:  objs,
		Columns:  cols,
		SavedQueries: []storage.SavedQueryRecord{
			{ID: "sq-other-srv", ServerID: "srv-B", DatabaseID: "", DatabaseName: "ERP", Title: "WrongSrv", SQLText: "SELECT * FROM dbo.Orders o JOIN dbo.Clients c ON o.order_id = c.order_id"},
		},
	})
	for _, r := range rels {
		if r.Source == "pk_match" && r.DstObjectID == "o-period" {
			t.Fatalf("F30: composite PK Period(year, month) must not trigger pk_match: %+v", r)
		}
		if r.Source == "pk_match" && r.DstObjectID == "o-cust" {
			t.Fatalf("F30: mismatched type cust_code must not trigger pk_match: %+v", r)
		}
		if r.Source == "pk_match" && r.DstObjectID == "o-region" && r.Confidence != "medium" {
			t.Fatalf("F30: valid pk_match expected confidence=medium, got %q", r.Confidence)
		}
		if r.Source == "query_join" && strings.Contains(r.Evidence, "WrongSrv") {
			t.Fatalf("F30: saved query from srv-B must not match srv-A DB ERP: %+v", r)
		}
	}

	// Per-statement aliasMap: `t` reused across two statements must not bleed Orders onto Categories.
	sqlText := "SELECT * FROM dbo.Orders t JOIN dbo.Clients c ON t.cid = c.id\nSELECT * FROM dbo.Products t JOIN dbo.Categories k ON t.cat_id = k.id"
	pairs := ExtractAllTableJoinPairs(sqlText)
	foundProdCat := false
	for _, p := range pairs {
		if strings.EqualFold(p.LeftTable, "Orders") && strings.EqualFold(p.RightTable, "Categories") ||
			strings.EqualFold(p.RightTable, "Orders") && strings.EqualFold(p.LeftTable, "Categories") {
			t.Fatalf("F30: reused alias bled Orders onto Categories: %+v", pairs)
		}
		if (strings.EqualFold(p.LeftTable, "Products") && strings.EqualFold(p.RightTable, "Categories")) ||
			(strings.EqualFold(p.RightTable, "Products") && strings.EqualFold(p.LeftTable, "Categories")) {
			foundProdCat = true
		}
	}
	if !foundProdCat {
		t.Fatalf("F30: expected Products <-> Categories join pair, got %+v", pairs)
	}
}

func TestF29ReadWriteClassificationTempCTECrossDBAndPGCase(t *testing.T) {
	hasName := func(list []storage.DBObjectRecord, schema, name string) bool {
		for _, o := range list {
			if (schema == "" || o.SchemaName == schema) && o.Name == name {
				return true
			}
		}
		return false
	}

	objsAB := []storage.DBObjectRecord{
		{ID: "a", SchemaName: "dbo", Name: "A", ObjectType: "table"},
		{ID: "b", SchemaName: "dbo", Name: "B", ObjectType: "table"},
		{ID: "t", SchemaName: "dbo", Name: "T", ObjectType: "table"},
	}

	// Reused alias across statements (with newline and single line without semicolon).
	for _, sql := range []string{
		"UPDATE t SET x=1 FROM dbo.A t\nSELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t WITH C AS (SELECT 1 id) SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t EXEC dbo.sp_x SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t IF 1=1 SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t SET @x = 1 SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t DECLARE @x INT SELECT * FROM dbo.B t",
		"UPDATE t SET x=1 FROM dbo.A t\nGO\nSELECT * FROM dbo.B t",
	} {
		reads, writes := TableAccess(sql, objsAB)
		if !hasName(writes, "dbo", "A") || hasName(writes, "dbo", "B") || !hasName(reads, "dbo", "B") {
			t.Fatalf("F29 reused alias %q: reads=%+v writes=%+v", sql, reads, writes)
		}
	}

	// Cross-DB reused alias: B.dbo.Saldos must be READ, not WRITE.
	dbs := []storage.DatabaseRecord{
		{ID: "db-b", Name: "B"},
		{ID: "db-otra", Name: "otra"},
	}
	objsByDB := map[string][]storage.DBObjectRecord{
		"db-b": {
			{ID: "b-saldos", SchemaName: "dbo", Name: "Saldos", ObjectType: "table"},
			{ID: "b-t", SchemaName: "dbo", Name: "T", ObjectType: "table"},
		},
		"db-otra": {
			{ID: "otra-t", SchemaName: "", Name: "t", ObjectType: "table"},
			{ID: "otra-cli", SchemaName: "", Name: "clientes", ObjectType: "table"},
		},
	}
	xr, xw := CrossDBTableAccess(storage.EngineMSSQL, "UPDATE t SET x=1 FROM A.dbo.Saldos t\nSELECT * FROM B.dbo.Saldos t", "A", dbs, objsByDB)
	if len(xw) != 0 || len(xr) != 1 || xr[0].Object.ID != "b-saldos" {
		t.Fatalf("F29 cross-DB reused alias: reads=%+v writes=%+v", xr, xw)
	}

	// Write statements previously misclassified as READ.
	for _, tc := range []struct {
		name   string
		sql    string
		wantW  string
		wantNR string
	}{
		{"insert_ignore", "INSERT IGNORE INTO dbo.T VALUES (1)", "T", ""},
		{"replace_into", "REPLACE INTO dbo.T VALUES (1)", "T", ""},
		{"update_low_priority_ignore", "UPDATE LOW_PRIORITY IGNORE dbo.T SET a=1", "T", ""},
		{"update_only_pg", "UPDATE ONLY dbo.T SET status='ok'", "T", ""},
		{"copy_from", "COPY dbo.T FROM STDIN", "T", ""},
		{"delete_alias_from_join", "DELETE a FROM dbo.A a JOIN dbo.B b ON a.id = b.id", "A", "B"},
		{"load_data", "LOAD DATA INFILE '/tmp/f' INTO TABLE dbo.T", "T", ""},
		{"mysql_multi_update", "UPDATE dbo.A a JOIN dbo.B b ON a.id = b.id SET b.x = 1", "B", "A"},
	} {
		r, w := TableAccess(tc.sql, objsAB)
		if !hasName(w, "dbo", tc.wantW) {
			t.Errorf("F29 %s (%q): expected write to %s, got reads=%+v writes=%+v", tc.name, tc.sql, tc.wantW, r, w)
		}
		if tc.wantNR != "" && hasName(w, "dbo", tc.wantNR) {
			t.Errorf("F29 %s (%q): did not expect write to %s, got writes=%+v", tc.name, tc.sql, tc.wantNR, w)
		}
	}

	// COPY TO STDOUT must be READ, not WRITE.
	if r, w := TableAccess("COPY dbo.T TO STDOUT", objsAB); len(w) != 0 || !hasName(r, "dbo", "T") {
		t.Fatalf("F29 COPY TO STDOUT should be READ only: reads=%+v writes=%+v", r, w)
	}

	// Cross-DB MySQL LOAD DATA & UPDATE JOIN SET.
	_, xwLoad := CrossDBTableAccess(storage.EngineMySQL, "LOAD DATA INFILE '/tmp/f' INTO TABLE otra.t", "ventas", dbs, objsByDB)
	if len(xwLoad) != 1 || xwLoad[0].Object.ID != "otra-t" {
		t.Fatalf("F29 cross-DB LOAD DATA expected write otra.t, got %+v", xwLoad)
	}
	_, xwUpd := CrossDBTableAccess(storage.EngineMySQL, "UPDATE ventas.t t JOIN otra.clientes c ON t.id = c.id SET c.estado = 1", "ventas", dbs, objsByDB)
	if len(xwUpd) != 1 || xwUpd[0].Object.ID != "otra-cli" {
		t.Fatalf("F29 cross-DB UPDATE JOIN expected write otra.clientes, got %+v", xwUpd)
	}
	_, xwInsIgn := CrossDBTableAccess(storage.EngineMySQL, "INSERT LOW_PRIORITY IGNORE INTO otra.t VALUES (1)", "ventas", dbs, objsByDB)
	if len(xwInsIgn) != 1 || xwInsIgn[0].Object.ID != "otra-t" {
		t.Fatalf("F29 cross-DB INSERT LOW_PRIORITY IGNORE expected write otra.t, got %+v", xwInsIgn)
	}

	// Non-existent local tables: #temp, CTE, and cross-DB 3-part ref must NOT match dbo.A.
	for _, sql := range []string{
		"SELECT * FROM #A",
		"INSERT INTO #A VALUES (1)",
		"WITH A AS (SELECT 1 AS id) SELECT * FROM A",
		"SELECT * FROM other.dbo.A",
	} {
		r, w := TableAccess(sql, objsAB)
		if hasName(r, "dbo", "A") || hasName(w, "dbo", "A") {
			t.Fatalf("F29 %q must not match local dbo.A: reads=%+v writes=%+v", sql, r, w)
		}
	}

	// PostgreSQL case sensitivity: "Orders" vs "orders".
	pgObjs := []storage.DBObjectRecord{
		{ID: "pg-up", SchemaName: "public", Name: "Orders", ObjectType: "table"},
		{ID: "pg-low", SchemaName: "public", Name: "orders", ObjectType: "table"},
	}
	pgr1, _ := TableAccessForDB(storage.EnginePostgres, `SELECT * FROM public."Orders"`, "db1", nil, pgObjs)
	if !hasName(pgr1, "public", "Orders") || hasName(pgr1, "public", "orders") {
		t.Fatalf("F29 PG quoted Orders mismatch: %+v", pgr1)
	}
	pgr2, _ := TableAccessForDB(storage.EnginePostgres, `SELECT * FROM public.Orders`, "db1", nil, pgObjs)
	if !hasName(pgr2, "public", "orders") || hasName(pgr2, "public", "Orders") {
		t.Fatalf("F29 PG unquoted Orders must match lowercase orders only: %+v", pgr2)
	}
}

func TestF31ColumnTraceSameStatementAndSchema(t *testing.T) {
	routines := []storage.RoutineRecord{
		{ID: "r-diff-stmt", SchemaName: "dbo", Name: "sp_diff", RoutineType: "procedure", Definition: "SELECT * FROM dbo.Orders; UPDATE dbo.Clients SET Status = 1"},
		{ID: "r-other-schema", SchemaName: "dbo", Name: "sp_arch", RoutineType: "procedure", Definition: "SELECT Status FROM archive.Orders"},
		{ID: "r-temp", SchemaName: "dbo", Name: "sp_tmp", RoutineType: "procedure", Definition: "SELECT Status FROM #Orders"},
		{ID: "r-crossdb", SchemaName: "dbo", Name: "sp_cdb", RoutineType: "procedure", Definition: "SELECT Status FROM OtherDB.dbo.Orders"},
		{ID: "r-read-ok", SchemaName: "dbo", Name: "sp_rd", RoutineType: "procedure", Definition: "SELECT Status FROM dbo.Orders"},
		{ID: "r-write-ok", SchemaName: "dbo", Name: "sp_wr", RoutineType: "procedure", Definition: "UPDATE o SET o.Status = 1 FROM dbo.Orders o"},
	}
	hits := FindRoutinesReferencing("dbo.Orders", "Status", routines)
	got := map[string]string{}
	for _, h := range hits {
		got[h.RoutineID] = h.AccessKind
	}
	for _, bad := range []string{"r-diff-stmt", "r-other-schema", "r-temp", "r-crossdb"} {
		if _, exists := got[bad]; exists {
			t.Fatalf("F31: routine %s must not match dbo.Orders.Status (got=%+v)", bad, got)
		}
	}
	if got["r-read-ok"] != "READ" {
		t.Fatalf("F31: expected r-read-ok READ, got %+v", got)
	}
	if got["r-write-ok"] != "WRITE" {
		t.Fatalf("F31: expected r-write-ok WRITE, got %+v", got)
	}
}
