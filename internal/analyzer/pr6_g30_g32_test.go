package analyzer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

type sqlTraceExpect struct {
	target string // table.col or schema.table.col
	table  string // table or schema.table
	column string
	want   string // "WRITE" | "READ" | "NONE"
}

type sqlFixture struct {
	engine       storage.EngineKind
	currentDB    string
	otherDBs     map[string]bool
	objects      []storage.DBObjectRecord
	expectReads  []string
	expectWrites []string
	traces       []sqlTraceExpect
	expectJoins  []string
	forbidJoins  []string
	sql          string
}

func parseSQLFixture(t *testing.T, path string) sqlFixture {
	t.Helper()
	rawBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(rawBytes), "\r\n", "\n"), "\n")
	var fx sqlFixture
	var sqlLines []string
	inHeader := true
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if inHeader && strings.HasPrefix(trim, "-- @") {
			dir := strings.TrimPrefix(trim, "-- @")
			key, val, _ := strings.Cut(dir, " ")
			key = strings.TrimSpace(key)
			val = strings.TrimSpace(val)
			switch key {
			case "engine":
				fx.engine = storage.EngineKind(val)
			case "current_db":
				fx.currentDB = val
			case "other_dbs":
				fx.otherDBs = map[string]bool{}
				for _, item := range splitFixtureCSV(val) {
					fx.otherDBs[strings.ToLower(item)] = true
				}
			case "objects":
				for i, item := range splitFixtureCSV(val) {
					schema, name := splitSchemaTable(item)
					fx.objects = append(fx.objects, storage.DBObjectRecord{
						ID:         fmt.Sprintf("obj-%d", i),
						SchemaName: schema,
						Name:       name,
						ObjectType: "table",
					})
				}
			case "expect_reads":
				fx.expectReads = splitFixtureCSV(val)
			case "expect_writes":
				fx.expectWrites = splitFixtureCSV(val)
			case "trace_column":
				lhs, rhs, ok := strings.Cut(val, "->")
				if !ok {
					t.Fatalf("fixture %s invalid trace_column directive: %q", path, line)
				}
				target := strings.TrimSpace(lhs)
				lastDot := strings.LastIndex(target, ".")
				if lastDot <= 0 || lastDot >= len(target)-1 {
					t.Fatalf("fixture %s invalid trace_column target: %q", path, target)
				}
				fx.traces = append(fx.traces, sqlTraceExpect{
					target: target,
					table:  strings.TrimSpace(target[:lastDot]),
					column: strings.TrimSpace(target[lastDot+1:]),
					want:   strings.ToUpper(strings.TrimSpace(rhs)),
				})
			case "expect_joins":
				fx.expectJoins = splitFixtureCSV(val)
			case "forbid_joins":
				fx.forbidJoins = splitFixtureCSV(val)
			default:
				t.Fatalf("fixture %s unknown directive @%s", path, key)
			}
			continue
		}
		inHeader = false
		sqlLines = append(sqlLines, line)
	}
	fx.sql = strings.TrimSpace(strings.Join(sqlLines, "\n"))
	return fx
}

func splitFixtureCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func formatFixtureObjSet(objs []storage.DBObjectRecord) []string {
	out := make([]string, 0, len(objs))
	for _, o := range objs {
		if o.SchemaName != "" {
			out = append(out, o.SchemaName+"."+o.Name)
		} else {
			out = append(out, o.Name)
		}
	}
	sort.Strings(out)
	return out
}

func sameStringSet(got, want []string) bool {
	g := append([]string(nil), got...)
	w := append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	if len(g) != len(w) {
		return false
	}
	for i := range g {
		if g[i] != w[i] {
			return false
		}
	}
	return true
}

func joinPairMatchesSpec(p TableJoinPair, spec string) bool {
	lhs, rhs, ok := strings.Cut(spec, "=")
	if !ok {
		return false
	}
	lt, lc, _ := strings.Cut(strings.TrimSpace(lhs), ".")
	rt, rc, _ := strings.Cut(strings.TrimSpace(rhs), ".")
	match := func(t1, c1, t2, c2 string) bool {
		return strings.EqualFold(p.LeftTable, t1) && strings.EqualFold(p.LeftColumn, c1) &&
			strings.EqualFold(p.RightTable, t2) && strings.EqualFold(p.RightColumn, c2)
	}
	return match(lt, lc, rt, rc) || match(rt, rc, lt, lc)
}

func joinPairMatchesTables(p TableJoinPair, spec string) bool {
	a, b, ok := strings.Cut(spec, "=")
	if !ok {
		return false
	}
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	return (strings.EqualFold(p.LeftTable, a) && strings.EqualFold(p.RightTable, b)) ||
		(strings.EqualFold(p.LeftTable, b) && strings.EqualFold(p.RightTable, a))
}

func TestSQLAnalyzerGoldenFixtures(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*", "*.sql"))
	if err != nil {
		t.Fatalf("glob testdata: %v", err)
	}
	if len(files) < 18 {
		t.Fatalf("expected at least 18 SQL fixtures, found %d", len(files))
	}
	sort.Strings(files)

	for _, path := range files {
		rel := filepath.ToSlash(path)
		t.Run(rel, func(t *testing.T) {
			fx := parseSQLFixture(t, path)
			reads, writes := TableAccessForDB(fx.engine, fx.sql, fx.currentDB, fx.otherDBs, fx.objects)
			gotReads := formatFixtureObjSet(reads)
			gotWrites := formatFixtureObjSet(writes)
			if !sameStringSet(gotReads, fx.expectReads) {
				t.Errorf("reads mismatch: got %v, want %v", gotReads, fx.expectReads)
			}
			if !sameStringSet(gotWrites, fx.expectWrites) {
				t.Errorf("writes mismatch: got %v, want %v", gotWrites, fx.expectWrites)
			}

			rts := []storage.RoutineRecord{{
				ID:          "rt-fixture",
				SchemaName:  "dbo",
				Name:        "rt_fixture",
				RoutineType: "procedure",
				Definition:  fx.sql,
			}}
			for _, tr := range fx.traces {
				hits := FindRoutinesReferencingForDB(fx.engine, fx.currentDB, fx.otherDBs, tr.table, tr.column, rts)
				gotKind := "NONE"
				if len(hits) > 0 {
					gotKind = hits[0].AccessKind
				}
				if gotKind != tr.want {
					t.Errorf("trace_column %s: got %s, want %s", tr.target, gotKind, tr.want)
				}
			}

			if len(fx.expectJoins) > 0 || len(fx.forbidJoins) > 0 {
				pairs := ExtractAllTableJoinPairsForEngine(fx.engine, fx.sql)
				for _, ej := range fx.expectJoins {
					found := false
					for _, p := range pairs {
						if joinPairMatchesSpec(p, ej) {
							found = true
							break
						}
					}
					if !found {
						t.Errorf("expected join %q not found in %+v", ej, pairs)
					}
				}
				for _, fj := range fx.forbidJoins {
					for _, p := range pairs {
						if joinPairMatchesTables(p, fj) {
							t.Errorf("forbidden join %q found in %+v", fj, pairs)
						}
					}
				}
			}
		})
	}
}

func TestG31PostgresFunctionInferRelationsNoPhantomJoin(t *testing.T) {
	db := storage.DatabaseRecord{ID: "db-pg", ServerID: "srv-pg", Name: "erp"}
	objs := []storage.DBObjectRecord{
		{ID: "o-orders", DatabaseID: "db-pg", SchemaName: "public", Name: "orders", ObjectType: "table"},
		{ID: "o-clients", DatabaseID: "db-pg", SchemaName: "public", Name: "clients", ObjectType: "table"},
		{ID: "o-products", DatabaseID: "db-pg", SchemaName: "public", Name: "products", ObjectType: "table"},
		{ID: "o-cats", DatabaseID: "db-pg", SchemaName: "public", Name: "categories", ObjectType: "table"},
	}
	cols := []storage.ColumnRecord{
		{ID: "c1", ObjectID: "o-orders", Name: "client_id", DataType: "int"},
		{ID: "c2", ObjectID: "o-clients", Name: "id", DataType: "int", IsPK: true},
		{ID: "c3", ObjectID: "o-products", Name: "cat_id", DataType: "int"},
		{ID: "c4", ObjectID: "o-cats", Name: "id", DataType: "int", IsPK: true},
	}
	rts := []storage.RoutineRecord{{
		ID: "rt-fn", DatabaseID: "db-pg", SchemaName: "public", Name: "fn_sync", RoutineType: "function",
		Definition: `CREATE OR REPLACE FUNCTION public.fn_sync() RETURNS void LANGUAGE plpgsql AS $function$
BEGIN
	PERFORM 1 FROM public.orders t JOIN public.clients c ON t.client_id = c.id;
	PERFORM 1 FROM public.products t JOIN public.categories k ON t.cat_id = k.id;
END;
$function$`,
	}}

	rels := InferDatabaseRelations(InferRelationsInput{
		Engine:   storage.EnginePostgres,
		ServerID: "srv-pg",
		Database: db,
		Objects:  objs,
		Columns:  cols,
		Routines: rts,
	})

	foundOrdersClients := false
	foundProductsCats := false
	for _, r := range rels {
		if r.Source != "routine_join" {
			continue
		}
		if (r.SrcObjectID == "o-orders" && r.DstObjectID == "o-cats") ||
			(r.SrcObjectID == "o-cats" && r.DstObjectID == "o-orders") ||
			(r.SrcObjectID == "o-products" && r.DstObjectID == "o-clients") ||
			(r.SrcObjectID == "o-clients" && r.DstObjectID == "o-products") {
			t.Fatalf("G31: phantom cross-statement join inferred: %+v", r)
		}
		if (r.SrcObjectID == "o-orders" && r.DstObjectID == "o-clients") || (r.SrcObjectID == "o-clients" && r.DstObjectID == "o-orders") {
			foundOrdersClients = true
		}
		if (r.SrcObjectID == "o-products" && r.DstObjectID == "o-cats") || (r.SrcObjectID == "o-cats" && r.DstObjectID == "o-products") {
			foundProductsCats = true
		}
	}
	if !foundOrdersClients || !foundProductsCats {
		t.Fatalf("G31: expected real routine_join relations (orders-clients=%v, products-cats=%v), got %+v", foundOrdersClients, foundProductsCats, rels)
	}
}

func TestG32CTEMultiHopAndNonUpdatableGuards(t *testing.T) {
	objs := []storage.DBObjectRecord{
		{ID: "a", SchemaName: "dbo", Name: "A", ObjectType: "table"},
		{ID: "b", SchemaName: "dbo", Name: "B", ObjectType: "table"},
		{ID: "hist", SchemaName: "dbo", Name: "Hist", ObjectType: "table"},
		{ID: "var", SchemaName: "dbo", Name: "var", ObjectType: "table"},
		{ID: "outfile", SchemaName: "dbo", Name: "OUTFILE", ObjectType: "table"},
	}

	assertRW := func(name string, engine storage.EngineKind, sql string, wantR, wantW []string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			r, w := TableAccessForDB(engine, sql, "erp", nil, objs)
			gr := formatFixtureObjSet(r)
			gw := formatFixtureObjSet(w)
			if !sameStringSet(gr, wantR) || !sameStringSet(gw, wantW) {
				t.Fatalf("got reads=%v writes=%v, want reads=%v writes=%v", gr, gw, wantR, wantW)
			}
		})
	}

	assertRW("chained_cte_update", storage.EngineMSSQL,
		"WITH c1 AS (SELECT * FROM dbo.A), c2 AS (SELECT * FROM c1) UPDATE c2 SET x = 1",
		nil, []string{"dbo.A"})
	assertRW("cte_delete_no_from", storage.EngineMSSQL,
		"WITH c AS (SELECT * FROM dbo.A) DELETE c",
		nil, []string{"dbo.A"})
	assertRW("cte_read_update_other_table", storage.EngineMSSQL,
		"WITH c AS (SELECT * FROM dbo.A) UPDATE dbo.B SET x = 1",
		[]string{"dbo.A"}, []string{"dbo.B"})
	assertRW("pg_data_modifying_cte", storage.EnginePostgres,
		`WITH d AS (DELETE FROM dbo."A" RETURNING *) SELECT * FROM d`,
		nil, []string{"dbo.A"})
	assertRW("select_into_var_not_table", storage.EngineMSSQL,
		"SELECT col INTO @var FROM dbo.A",
		[]string{"dbo.A"}, nil)
	assertRW("select_into_temp_not_local_table", storage.EngineMSSQL,
		"SELECT col INTO #Hist FROM dbo.A",
		[]string{"dbo.A"}, nil)
	t.Run("mysql_select_into_outfile_not_table", func(t *testing.T) {
		r, w := TableAccessForDB(storage.EngineMySQL, "SELECT col INTO OUTFILE '/tmp/x' FROM dbo.A", "dbo", nil, objs)
		gr := formatFixtureObjSet(r)
		gw := formatFixtureObjSet(w)
		if len(gw) != 0 {
			t.Fatalf("INTO OUTFILE must never produce writes, got writes=%v", gw)
		}
		foundA := false
		for _, n := range gr {
			if n == "dbo.A" {
				foundA = true
			}
		}
		if !foundA {
			t.Fatalf("expected dbo.A in reads, got reads=%v", gr)
		}
	})
	assertRW("insert_select_stays_combined", storage.EngineMSSQL,
		"INSERT INTO dbo.A (x) SELECT x FROM dbo.B",
		[]string{"dbo.B"}, []string{"dbo.A"})
	assertRW("insert_values_union_select", storage.EngineMSSQL,
		"INSERT INTO dbo.A (x) VALUES (1) UNION SELECT 2",
		nil, []string{"dbo.A"})
}
