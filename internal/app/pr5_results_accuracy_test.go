package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"tejonmap/internal/logbook"
	"tejonmap/internal/storage"
)

func TestPR5_B10_CascadeMaxDepthTruncated(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-b10", Name: "SRV-B10", Engine: storage.EngineMSSQL, Host: "10.0.0.1", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-b10", ServerID: srv.ID, Name: "ERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o1", SchemaName: "dbo", Name: "T1", ObjectType: "table"},
			{ID: "o2", SchemaName: "dbo", Name: "T2", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "r1", SchemaName: "dbo", Name: "sp_1", RoutineType: "procedure", Definition: "CREATE PROC dbo.sp_1 AS BEGIN EXEC dbo.sp_2; END"},
			{ID: "r2", SchemaName: "dbo", Name: "sp_2", RoutineType: "procedure", Definition: "CREATE PROC dbo.sp_2 AS BEGIN INSERT INTO dbo.T2 VALUES (1); END"},
		},
	})

	// Depth 1 reaches sp_2, which still writes T2 -> MUST mark truncated with max_depth reason.
	res, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "r1", Direction: "downstream", MaxDepth: 1, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade: %v", err)
	}
	if !res.Summary.Truncated || !strings.Contains(res.TruncatedReason, "max_depth") {
		t.Fatalf("B10 FAIL: expected truncated=true with max_depth reason, got truncated=%v reason=%q", res.Summary.Truncated, res.TruncatedReason)
	}

	// Depth 2 reaches T2 with no further hops -> MUST NOT mark truncated.
	res2, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "r1", Direction: "downstream", MaxDepth: 2, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade depth 2: %v", err)
	}
	if res2.Summary.Truncated {
		t.Fatalf("B10 FAIL: depth 2 completed chain should not be truncated, got reason=%q", res2.TruncatedReason)
	}
}

func TestPR5_B15_UsageStatsPreserveCountersAndResetOnNewerStatsSince(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-b15", Name: "SRV-B15", Engine: storage.EngineMSSQL, Host: "10.0.0.2", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)

	// 1. Save initial counters: 500 reads, 200 writes, stats_since T1.
	if err := h.store.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []storage.ObjectUsageStatRecord{{
		ID: "u1", ServerID: srv.ID, Scope: "table", DatabaseName: "ERP", SchemaName: "dbo", ObjectName: "Orders",
		LastReadAt: "2026-12-01 10:00:00", ReadOps: 500, WriteOps: 200, StatsSince: "2026-12-01 00:00:00",
	}}); err != nil {
		t.Fatalf("upsert #1: %v", err)
	}
	// 2. Date-only update with 0 counters in same period must NOT zero out 500/200!
	if err := h.store.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []storage.ObjectUsageStatRecord{{
		ID: "u1", ServerID: srv.ID, Scope: "table", DatabaseName: "ERP", SchemaName: "dbo", ObjectName: "Orders",
		LastReadAt: "2026-12-02 10:00:00", ReadOps: 0, WriteOps: 0, StatsSince: "",
	}}); err != nil {
		t.Fatalf("upsert #2: %v", err)
	}
	got, err := h.store.GetObjectUsageStat(ctx, srv.ID, "ERP", "dbo", "Orders")
	if err != nil || got == nil {
		t.Fatalf("GetObjectUsageStat #2: %v", err)
	}
	if got.ReadOps != 500 || got.WriteOps != 200 {
		t.Fatalf("B15 FAIL: date-only row zeroed counters: read=%d write=%d", got.ReadOps, got.WriteOps)
	}

	// 3. Newer stats_since (server restarted) MUST accept 0 counters!
	if err := h.store.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []storage.ObjectUsageStatRecord{{
		ID: "u1", ServerID: srv.ID, Scope: "table", DatabaseName: "ERP", SchemaName: "dbo", ObjectName: "Orders",
		ReadOps: 0, WriteOps: 0, StatsSince: "2026-12-05 00:00:00",
	}}); err != nil {
		t.Fatalf("upsert #3: %v", err)
	}
	got2, _ := h.store.GetObjectUsageStat(ctx, srv.ID, "ERP", "dbo", "Orders")
	if got2.ReadOps != 0 || got2.WriteOps != 0 || got2.StatsSince != "2026-12-05 00:00:00" {
		t.Fatalf("B15 FAIL: newer stats_since did not reset counters: %+v", got2)
	}
}

func TestPR5_B18_DBMatcherMySQLDotQuotedSpacesAndTruncation(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srvMy := storage.ServerRecord{ID: "srv-my", Name: "MY", Engine: storage.EngineMySQL, Host: "10.0.0.3", Port: 3306}
	_ = h.store.UpsertServer(ctx, srvMy)
	dbMy := storage.DatabaseRecord{ID: "db-ventas", ServerID: srvMy.ID, Name: "ventas", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srvMy.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{dbMy}})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, dbMy.ID, storage.DatabaseSnapshot{
		ServerID: srvMy.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-cli", SchemaName: "", Name: "clientes", ObjectType: "table"},
			{ID: "o-od", SchemaName: "", Name: "Order Details", ObjectType: "table"},
		},
	})

	res, err := h.svc.MatchDatabasesByIdentifiers(MatchDatabasesRequest{
		RawTerms: "ventas.clientes, [Order Details]",
	})
	if err != nil {
		t.Fatalf("MatchDatabasesByIdentifiers: %v", err)
	}
	if len(res.Terms) != 2 || res.Terms[1] != "Order Details" {
		t.Fatalf("B18 FAIL: [Order Details] was split: %+v", res.Terms)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].MatchedTermsCount != 2 {
		t.Fatalf("B18 FAIL: expected ventas to match both ventas.clientes and [Order Details], got %+v", res.Candidates)
	}

	// Verify 80-term truncation is explicitly reported (not silent).
	var many []string
	for i := 0; i < 95; i++ {
		many = append(many, fmt.Sprintf("tbl_%03d", i))
	}
	resTrunc, err := h.svc.MatchDatabasesByIdentifiers(MatchDatabasesRequest{RawTerms: strings.Join(many, ", ")})
	if err != nil {
		t.Fatalf("MatchDatabasesByIdentifiers trunc: %v", err)
	}
	if !resTrunc.TermsTruncated || resTrunc.TotalTermsInput != 95 || len(resTrunc.Terms) != 80 {
		t.Fatalf("B18 FAIL: expected TermsTruncated=true TotalTermsInput=95 len=80, got %+v", resTrunc)
	}
}

func TestPR5_D26_LogbookFullRoutineSearchAndUnboundedBaselines(t *testing.T) {
	// Logbook must index tokens past character 8000!
	needle := "super_unique_late_table_marker_999"
	bigSQL := strings.Repeat("-- padding line\n", 600) + "\nSELECT * FROM dbo." + needle
	if len(bigSQL) <= 8000 {
		t.Fatalf("test setup error: bigSQL length=%d <= 8000", len(bigSQL))
	}
	idx, err := logbook.NewIndex(context.Background(), logbook.Dataset{
		Servers:   []storage.ServerRecord{{ID: "s1", Name: "S1", Engine: storage.EngineMSSQL}},
		Databases: []storage.DatabaseRecord{{ID: "d1", ServerID: "s1", Name: "ERP"}},
		Routines:  []storage.RoutineRecord{{ID: "rt1", DatabaseID: "d1", SchemaName: "dbo", Name: "sp_big", RoutineType: "procedure", Definition: bigSQL}},
	})
	if err != nil {
		t.Fatalf("logbook.NewIndex: %v", err)
	}
	defer idx.Close()
	res, err := idx.Search(context.Background(), logbook.SearchRequest{Query: needle})
	if err != nil {
		t.Fatalf("logbook.Search: %v", err)
	}
	if res.Total != 1 {
		t.Fatalf("D26 FAIL: routine token past 8000 chars was not indexed, got total=%d", res.Total)
	}

	// ListBaselines must not silently cap at 200 when Limit == 0.
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-d26", Name: "SRV-D26", Engine: storage.EngineMSSQL, Host: "10.0.0.9", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-d26", ServerID: srv.ID, Name: "ERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})
	for i := 0; i < 205; i++ {
		if _, err := h.store.CreateBaseline(ctx, storage.BaselineRecord{
			ServerID: srv.ID, DatabaseID: db.ID, ServerName: srv.Name, Engine: srv.Engine, DatabaseName: db.Name,
			Label: fmt.Sprintf("bl-%03d", i), Category: storage.BaselineCategoryManual,
			CreatedAt: fmt.Sprintf("2026-12-01T00:00:%02d.%03dZ", i%60, i),
		}, storage.BaselinePayload{Engine: srv.Engine}); err != nil {
			t.Fatalf("CreateBaseline %d: %v", i, err)
		}
	}
	all, err := h.store.ListBaselines(ctx, storage.BaselineFilter{})
	if err != nil {
		t.Fatalf("ListBaselines: %v", err)
	}
	if len(all) != 205 {
		t.Fatalf("D26 FAIL: expected all 205 baselines without 200 cap, got %d", len(all))
	}
}

func TestPR5_B11_BaselineDateFilterWholeSecondVsMillis(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-b11", Name: "SRV-B11", Engine: storage.EngineMSSQL, Host: "10.0.0.8", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-b11", ServerID: srv.ID, Name: "ERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})

	// Whole-second timestamp 2026-12-18T02:59:59Z must be included when CreatedTo is 2026-12-18T02:59:59.999Z
	// (previously failed string comparison because '.' < 'Z' in ASCII).
	if _, err := h.store.CreateBaseline(ctx, storage.BaselineRecord{
		ServerID: srv.ID, DatabaseID: db.ID, ServerName: srv.Name, Engine: srv.Engine, DatabaseName: db.Name,
		Label: "whole-sec", Category: storage.BaselineCategoryManual,
		CreatedAt: "2026-12-18T02:59:59Z",
	}, storage.BaselinePayload{Engine: srv.Engine}); err != nil {
		t.Fatalf("CreateBaseline: %v", err)
	}
	list, err := h.store.ListBaselines(ctx, storage.BaselineFilter{
		CreatedFrom: "2026-12-17T03:00:00.000Z",
		CreatedTo:   "2026-12-18T02:59:59.999Z",
	})
	if err != nil {
		t.Fatalf("ListBaselines: %v", err)
	}
	if len(list) != 1 || list[0].Label != "whole-sec" {
		t.Fatalf("B11 FAIL: expected whole-sec baseline within inclusive RFC3339 range, got %+v", list)
	}
}

func TestPR5_B16_GetServerActivitySkipsZeroSynthesisWhenUsageUnavailable(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-b16", Name: "SRV-B16", Engine: storage.EngineMSSQL, Host: "10.0.0.7", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-b16", ServerID: srv.ID, Name: "ERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases:     []storage.DatabaseRecord{db},
		ActivityNotes: map[string][]string{"usage": {"mssql_usage_needs_view_server_state"}},
	})
	act, err := h.svc.GetServerActivity(srv.ID)
	if err != nil {
		t.Fatalf("GetServerActivity: %v", err)
	}
	if len(act.DatabaseUsage) != 0 {
		t.Fatalf("B16 FAIL: expected 0 synthesized DB usage rows when usage is unavailable, got %+v", act.DatabaseUsage)
	}
}

func TestPR5_D21_CaseSensitiveDBIDsDoNotCollide(t *testing.T) {
	idLower := stableDBID(storage.EngineMySQL, "srv-1", "app")
	idUpperCS := stableDBIDCaseSensitive("srv-1", "App")
	if idLower == idUpperCS {
		t.Fatalf("D21 FAIL: case-sensitive DB ID collided with legacy lowercase ID: %q", idLower)
	}
}
