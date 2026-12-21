package storage

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestMatchesExactWordCIAndSnippetUnicode(t *testing.T) {
	cases := []struct {
		haystack string
		needle   string
		want     bool
	}{
		{"app_id", "app_id", true},
		{"APP_ID", "app_id", true},
		{"sub_app_id", "app_id", false},
		{"app_id_old", "app_id", false},
		{"SELECT p.[app_id] FROM dbo.Pedidos p", "app_id", true},
		{"SELECT p.sub_app_id FROM dbo.Pedidos p", "app_id", false},
		{"dbo.Ventas", "Ventas", true},
		{"dbo.Ventas", "dbo.Ventas", true},
		{"dbo.Ventas_Hist", "Ventas", false},
		{"Tabla de Ventas mensuales", "Ventas", true},
		{"SubVentas mensuales", "Ventas", false},
		{"[Order Details]", "Order Details", true},
		{"İstanbul_app_id", "app_id", false},
		{"İstanbul app_id", "app_id", true},
	}
	for _, tc := range cases {
		if got := MatchesExactWordCI(tc.haystack, tc.needle); got != tc.want {
			t.Errorf("MatchesExactWordCI(%q, %q) = %v, want %v", tc.haystack, tc.needle, got, tc.want)
		}
	}

	// Must not panic on Turkish dotted I (where strings.ToLower changes rune/byte length).
	snip := ExtractMatchSnippet("SELECT İ_prefix, other_app_id, p.app_id FROM dbo.T", "app_id", true)
	if !strings.Contains(strings.ToLower(snip), "p.app_id") {
		t.Fatalf("expected exact-word snippet centered on p.app_id, got %q", snip)
	}
}

func TestSearchExactWordNotStarvedByPartialMatchesAndFindColumnsByExactName(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv1 := ServerRecord{ID: "s1", Name: "SRV1", Engine: EngineMSSQL, Host: "10.0.0.1", Port: 1433}
	srv2 := ServerRecord{ID: "s2", Name: "SRV2", Engine: EngineMSSQL, Host: "10.0.0.2", Port: 1433}
	_ = st.UpsertServer(ctx, srv1)
	_ = st.UpsertServer(ctx, srv2)

	db1 := DatabaseRecord{ID: "db1", ServerID: srv1.ID, Name: "ERP", Accessible: true}
	db2 := DatabaseRecord{ID: "db2", ServerID: srv1.ID, Name: "Portal", Accessible: true}
	db3 := DatabaseRecord{ID: "db3", ServerID: srv2.ID, Name: "External", Accessible: true}
	_ = st.ReplaceServerMeta(ctx, srv1.ID, ServerMetaSnapshot{Databases: []DatabaseRecord{db1, db2}})
	_ = st.ReplaceServerMeta(ctx, srv2.ID, ServerMetaSnapshot{Databases: []DatabaseRecord{db3}})

	// Create 120 partial-match decoy objects/columns alphabetically BEFORE exact match "App" / "app_id".
	objs := make([]DBObjectRecord, 0, 122)
	cols := make([]ColumnRecord, 0, 122)
	for i := 0; i < 120; i++ {
		oid := fmt.Sprintf("decoy-%03d", i)
		objs = append(objs, DBObjectRecord{ID: oid, SchemaName: "dbo", Name: fmt.Sprintf("AA_App_%03d", i), ObjectType: "table"})
		cols = append(cols, ColumnRecord{ID: fmt.Sprintf("col-decoy-%03d", i), ObjectID: oid, OrdinalPos: 1, Name: fmt.Sprintf("aa_app_id_%03d", i), DataType: "int"})
	}
	objs = append(objs,
		DBObjectRecord{ID: "obj-exact", SchemaName: "dbo", Name: "App", ObjectType: "table"},
		DBObjectRecord{ID: "obj-src", SchemaName: "dbo", Name: "Registros", ObjectType: "table"},
	)
	cols = append(cols,
		ColumnRecord{ID: "col-exact-pk", ObjectID: "obj-exact", OrdinalPos: 1, Name: "app_id", DataType: "int", IsPK: true},
		ColumnRecord{ID: "col-src", ObjectID: "obj-src", OrdinalPos: 1, Name: "app_id", DataType: "int"},
	)
	if err := st.ReplaceDatabaseSnapshot(ctx, db1.ID, DatabaseSnapshot{ServerID: srv1.ID, Objects: objs, Columns: cols}); err != nil {
		t.Fatalf("snapshot db1: %v", err)
	}
	if err := st.ReplaceDatabaseSnapshot(ctx, db2.ID, DatabaseSnapshot{
		ServerID: srv1.ID,
		Objects:  []DBObjectRecord{{ID: "obj-db2", SchemaName: "dbo", Name: "Sesiones", ObjectType: "table"}},
		Columns:  []ColumnRecord{{ID: "col-db2", ObjectID: "obj-db2", OrdinalPos: 1, Name: "APP_ID", DataType: "int"}},
	}); err != nil {
		t.Fatalf("snapshot db2: %v", err)
	}
	if err := st.ReplaceDatabaseSnapshot(ctx, db3.ID, DatabaseSnapshot{
		ServerID: srv2.ID,
		Objects:  []DBObjectRecord{{ID: "obj-db3", SchemaName: "dbo", Name: "AuditLog", ObjectType: "table"}},
		Columns:  []ColumnRecord{{ID: "col-db3", ObjectID: "obj-db3", OrdinalPos: 1, Name: "app_id", DataType: "int"}},
	}); err != nil {
		t.Fatalf("snapshot db3: %v", err)
	}

	// Exact search MUST find obj-exact and col-exact-pk despite 120 partial decoys!
	exactObjs, err := st.SearchDBObjectsExact(ctx, "App", 100)
	if err != nil {
		t.Fatalf("SearchDBObjectsExact: %v", err)
	}
	if len(exactObjs) != 1 || exactObjs[0].ID != "obj-exact" {
		t.Fatalf("expected only obj-exact, got %+v", exactObjs)
	}

	exactCols, err := st.SearchColumnsExact(ctx, "app_id", 100)
	if err != nil {
		t.Fatalf("SearchColumnsExact: %v", err)
	}
	if len(exactCols) != 4 {
		t.Fatalf("expected 4 exact app_id columns, got %d", len(exactCols))
	}

	// FindColumnsByExactName prioritizes same DB -> same server -> other server, excluding obj-src.
	shared, total, err := st.FindColumnsByExactName(ctx, "app_id", "obj-src", db1.ID, srv1.ID, 10)
	if err != nil {
		t.Fatalf("FindColumnsByExactName: %v", err)
	}
	if total != 3 || len(shared) != 3 {
		t.Fatalf("expected 3 shared columns, got total=%d len=%d", total, len(shared))
	}
	if shared[0].ObjectID != "obj-exact" || !shared[0].IsPK || shared[1].ObjectID != "obj-db2" || shared[2].ObjectID != "obj-db3" {
		t.Fatalf("unexpected ordering: %+v", shared)
	}
}

func TestF32UnicodeAccentedSearch(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "s-u", Name: "SRV-U", Engine: EngineMSSQL, Host: "10.0.0.9", Port: 1433}
	_ = st.UpsertServer(ctx, srv)
	db := DatabaseRecord{ID: "db-u", ServerID: srv.ID, Name: "RRHH", Accessible: true}
	_ = st.ReplaceServerMeta(ctx, srv.ID, ServerMetaSnapshot{Databases: []DatabaseRecord{db}})
	if err := st.ReplaceDatabaseSnapshot(ctx, db.ID, DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []DBObjectRecord{
			{ID: "o-areas-up", SchemaName: "dbo", Name: "ÁREAS", ObjectType: "table"},
			{ID: "o-areas-mix", SchemaName: "dbo", Name: "Áreas", ObjectType: "table"},
			{ID: "o-anio-up", SchemaName: "dbo", Name: "AÑO", ObjectType: "table"},
		},
		Columns: []ColumnRecord{
			{ID: "c-areas", ObjectID: "o-areas-up", OrdinalPos: 1, Name: "ÁREAS", DataType: "varchar(50)"},
			{ID: "c-anio", ObjectID: "o-anio-up", OrdinalPos: 1, Name: "AÑO", DataType: "int"},
		},
	}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	for _, q := range []string{"áreas", "ÁREAS", "Áreas"} {
		got, err := st.SearchDBObjects(ctx, q, 20)
		if err != nil || len(got) != 2 {
			t.Fatalf("F32 SearchDBObjects(%q): want 2, got %d (%+v) err=%v", q, len(got), got, err)
		}
		exact, err := st.SearchDBObjectsExact(ctx, q, 20)
		if err != nil || len(exact) != 2 {
			t.Fatalf("F32 SearchDBObjectsExact(%q): want 2, got %d (%+v) err=%v", q, len(exact), exact, err)
		}
		cols, err := st.SearchColumns(ctx, q, 20)
		if err != nil || len(cols) != 1 {
			t.Fatalf("F32 SearchColumns(%q): want 1, got %d (%+v) err=%v", q, len(cols), cols, err)
		}
		exactCols, err := st.SearchColumnsExact(ctx, q, 20)
		if err != nil || len(exactCols) != 1 {
			t.Fatalf("F32 SearchColumnsExact(%q): want 1, got %d (%+v) err=%v", q, len(exactCols), exactCols, err)
		}
	}
	for _, q := range []string{"año", "AÑO"} {
		got, err := st.SearchDBObjects(ctx, q, 20)
		if err != nil || len(got) != 1 {
			t.Fatalf("F32 SearchDBObjects(%q): want 1, got %d err=%v", q, len(got), err)
		}
		exact, err := st.SearchDBObjectsExact(ctx, q, 20)
		if err != nil || len(exact) != 1 {
			t.Fatalf("F32 SearchDBObjectsExact(%q): want 1, got %d err=%v", q, len(exact), err)
		}
		shared, total, err := st.FindColumnsByExactName(ctx, q, "o-other", db.ID, srv.ID, 10)
		if err != nil || total != 1 || len(shared) != 1 {
			t.Fatalf("F32 FindColumnsByExactName(%q): want 1, got total=%d len=%d err=%v", q, total, len(shared), err)
		}
	}
}
