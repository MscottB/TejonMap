package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

func TestF28ContextRelationsWarningsPropagation(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-w", Name: "SRV-W", Engine: storage.EngineMSSQL, Host: "10.0.0.30", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-w", ServerID: srv.ID, Name: "HugeDB", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})

	var sb strings.Builder
	chunk := "SELECT * FROM dbo.Orders o JOIN dbo.Clients c ON o.cid = c.id;\n"
	for sb.Len() < analyzer.MaxJoinParseBytes+4096 {
		sb.WriteString(chunk)
	}
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-ord", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "o-cli", SchemaName: "dbo", Name: "Clients", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-ord", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
			{ID: "c2", ObjectID: "o-ord", OrdinalPos: 2, Name: "cid", DataType: "int"},
			{ID: "c3", ObjectID: "o-cli", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-huge", SchemaName: "dbo", Name: "sp_huge", RoutineType: "procedure", Definition: sb.String()},
		},
	})

	res, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{ObjectIDs: []string{"o-ord"}})
	if err != nil {
		t.Fatalf("DiscoverContextRelations: %v", err)
	}
	if len(res.Warnings) == 0 || !strings.HasPrefix(res.Warnings[0], "join_parse_truncated|dbo.sp_huge|") {
		t.Fatalf("F28: expected join_parse_truncated warning for sp_huge, got %+v", res.Warnings)
	}
}

func TestF29AppLineageUsesTableAccessForDB(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-lin", Name: "SRV-LIN", Engine: storage.EngineMSSQL, Host: "10.0.0.31", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	dbA := storage.DatabaseRecord{ID: "db-a", ServerID: srv.ID, Name: "DB_A", Accessible: true}
	dbB := storage.DatabaseRecord{ID: "db-b", ServerID: srv.ID, Name: "DB_B", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{dbA, dbB}})

	_ = h.store.ReplaceDatabaseSnapshot(ctx, dbA.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-a-local", SchemaName: "dbo", Name: "Movimientos", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-a-cross", SchemaName: "dbo", Name: "sp_SyncB", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_SyncB AS BEGIN UPDATE DB_B.dbo.Movimientos SET estado = 1; END",
			},
		},
	})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, dbB.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-b-target", SchemaName: "dbo", Name: "Movimientos", ObjectType: "table"},
		},
	})

	lc, err := newLineageContext(ctx, h.store, srv.ID)
	if err != nil {
		t.Fatalf("newLineageContext: %v", err)
	}
	rt, err := lc.routine(dbA.ID, "rt-a-cross")
	if err != nil {
		t.Fatalf("lc.routine: %v", err)
	}
	desc, err := lc.describe(dbA, rt, "")
	if err != nil {
		t.Fatalf("lc.describe: %v", err)
	}
	if len(desc.Writes) != 0 || len(desc.Reads) != 0 {
		t.Fatalf("F29: DB_B.dbo.Movimientos must not appear as local read/write in DB_A (reads=%+v writes=%+v)", desc.Reads, desc.Writes)
	}
}

func TestF30SavedQueryServerIDIsolation(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srvA := storage.ServerRecord{ID: "srv-a", Name: "SRV-A", Engine: storage.EngineMSSQL, Host: "10.0.0.40", Port: 1433}
	srvB := storage.ServerRecord{ID: "srv-b", Name: "SRV-B", Engine: storage.EngineMSSQL, Host: "10.0.0.41", Port: 1433}
	_ = h.store.UpsertServer(ctx, srvA)
	_ = h.store.UpsertServer(ctx, srvB)
	dbA := storage.DatabaseRecord{ID: "db-erp-a", ServerID: srvA.ID, Name: "ERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srvA.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{dbA}})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, dbA.ID, storage.DatabaseSnapshot{
		ServerID: srvA.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-a-ord", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "o-a-cli", SchemaName: "dbo", Name: "Clients", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "ca1", ObjectID: "o-a-ord", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
			{ID: "ca2", ObjectID: "o-a-ord", OrdinalPos: 2, Name: "client_id", DataType: "int"},
			{ID: "ca3", ObjectID: "o-a-cli", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		},
	})
	if _, err := h.store.SaveSavedQuery(ctx, storage.SavedQueryRecord{
		ID: "sq-srv-b", ServerID: srvB.ID, DatabaseID: "", DatabaseName: "ERP",
		Title:   "OtherServerQuery",
		SQLText: "SELECT * FROM dbo.Orders o JOIN dbo.Clients c ON o.client_id = c.id",
	}); err != nil {
		t.Fatalf("SaveSavedQuery: %v", err)
	}

	res, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{ObjectIDs: []string{"o-a-ord"}})
	if err != nil {
		t.Fatalf("DiscoverContextRelations: %v", err)
	}
	for _, r := range res.Relations {
		if r.Source == "query_join" && strings.Contains(r.Evidence, "OtherServerQuery") {
			t.Fatalf("F30: saved query from srv-b must not infer relation on srv-a: %+v", r)
		}
	}
	for _, q := range res.RelatedQueries {
		if q.ID == "sq-srv-b" {
			t.Fatalf("F30: saved query from srv-b must not appear in RelatedQueries for srv-a: %+v", q)
		}
	}
}

func TestF31TraceColumnUsageSchemaAndGenericPKConfidence(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-f31", Name: "SRV-F31", Engine: storage.EngineMSSQL, Host: "10.0.0.42", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-f31", ServerID: srv.ID, Name: "SalesDB", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-dbo-ord", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "o-arch-ord", SchemaName: "archive", Name: "Orders", ObjectType: "table"},
			{ID: "o-cod-src", SchemaName: "dbo", Name: "Facturas", ObjectType: "table"},
			{ID: "o-cod-pk", SchemaName: "dbo", Name: "Catalogo", ObjectType: "table"},
			{ID: "o-cli-pk", SchemaName: "dbo", Name: "Clientes", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-dbo-ord", OrdinalPos: 1, Name: "Status", DataType: "varchar(20)"},
			{ID: "c2", ObjectID: "o-cod-src", OrdinalPos: 1, Name: "Codigo", DataType: "int"},
			{ID: "c3", ObjectID: "o-cod-src", OrdinalPos: 2, Name: "IdCliente", DataType: "int"},
			{ID: "c4", ObjectID: "o-cod-pk", OrdinalPos: 1, Name: "Codigo", DataType: "int", IsPK: true},
			{ID: "c5", ObjectID: "o-cli-pk", OrdinalPos: 1, Name: "IdCliente", DataType: "int", IsPK: true},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-arch", SchemaName: "dbo", Name: "sp_arch", RoutineType: "procedure", Definition: "SELECT Status FROM archive.Orders"},
			{ID: "rt-dbo", SchemaName: "dbo", Name: "sp_dbo", RoutineType: "procedure", Definition: "SELECT Status FROM dbo.Orders"},
		},
	})

	rep, err := h.svc.TraceColumnUsage("o-dbo-ord", "Status")
	if err != nil {
		t.Fatalf("TraceColumnUsage(Status): %v", err)
	}
	for _, h := range rep.RoutineHits {
		if h.RoutineID == "rt-arch" && h.DirectTableMatch {
			t.Fatalf("F31: archive.Orders must not produce direct match for dbo.Orders.Status: %+v", h)
		}
	}
	foundDirect := false
	for _, h := range rep.RoutineHits {
		if h.RoutineID == "rt-dbo" && h.DirectTableMatch {
			foundDirect = true
		}
	}
	if !foundDirect {
		t.Fatalf("F31: expected direct match for rt-dbo on dbo.Orders.Status: %+v", rep.RoutineHits)
	}

	repCod, err := h.svc.TraceColumnUsage("o-cod-src", "Codigo")
	if err != nil {
		t.Fatalf("TraceColumnUsage(Codigo): %v", err)
	}
	foundCodLow := false
	for _, c := range repCod.LookupCandidates {
		if c.ObjectID == "o-cod-pk" && c.Reason == "same_column_pk" {
			if c.Confidence != "low" {
				t.Fatalf("F31: generic column Codigo must have confidence=low, got %q", c.Confidence)
			}
			foundCodLow = true
		}
	}
	if !foundCodLow {
		t.Fatalf("F31: expected same_column_pk candidate for Codigo with low confidence, got %+v", repCod.LookupCandidates)
	}

	repCli, err := h.svc.TraceColumnUsage("o-cod-src", "IdCliente")
	if err != nil {
		t.Fatalf("TraceColumnUsage(IdCliente): %v", err)
	}
	foundCliHigh := false
	for _, c := range repCli.LookupCandidates {
		if c.ObjectID == "o-cli-pk" && c.Reason == "same_column_pk" {
			if c.Confidence != "high" {
				t.Fatalf("F31: specific column IdCliente expected confidence=high, got %q", c.Confidence)
			}
			foundCliHigh = true
		}
	}
	if !foundCliHigh {
		t.Fatalf("F31: expected same_column_pk candidate for IdCliente, got %+v", repCli.LookupCandidates)
	}
}

func TestF35bSearchCatalogExactTruncationFlags(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-cap", Name: "SRV-CAP", Engine: storage.EngineMSSQL, Host: "10.0.0.50", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-cap", ServerID: srv.ID, Name: "CapDB", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})

	seed := func(n int) {
		objs := make([]storage.DBObjectRecord, 0, n)
		for i := 0; i < n; i++ {
			objs = append(objs, storage.DBObjectRecord{
				ID:         fmt.Sprintf("obj-%03d", i),
				SchemaName: "dbo",
				Name:       fmt.Sprintf("fact_item_%03d", i),
				ObjectType: "table",
			})
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{ServerID: srv.ID, Objects: objs}); err != nil {
			t.Fatalf("seed(%d): %v", n, err)
		}
	}

	seed(100)
	res100, err := h.svc.SearchCatalogWithOptions(SearchCatalogRequest{Query: "fact_item_", MatchMode: "contains"})
	if err != nil {
		t.Fatalf("SearchCatalog 100: %v", err)
	}
	if len(res100.Objects) != 100 || res100.ObjectsTruncated || res100.SearchCap != searchResultCap {
		t.Fatalf("F35b: exact 100 objects must set ObjectsTruncated=false SearchCap=%d, got len=%d trunc=%v cap=%d",
			searchResultCap, len(res100.Objects), res100.ObjectsTruncated, res100.SearchCap)
	}

	seed(101)
	res101, err := h.svc.SearchCatalogWithOptions(SearchCatalogRequest{Query: "fact_item_", MatchMode: "contains"})
	if err != nil {
		t.Fatalf("SearchCatalog 101: %v", err)
	}
	if len(res101.Objects) != 100 || !res101.ObjectsTruncated || res101.SearchCap != searchResultCap {
		t.Fatalf("F35b: 101 objects must set len=100 ObjectsTruncated=true SearchCap=%d, got len=%d trunc=%v cap=%d",
			searchResultCap, len(res101.Objects), res101.ObjectsTruncated, res101.SearchCap)
	}
}
