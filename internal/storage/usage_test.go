package storage

import (
	"context"
	"testing"
)

func TestObjectUsageStatsMergeAndPrune(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{
		ID:       "srv-1",
		Name:     "SQL-PROD",
		Engine:   EngineMSSQL,
		Host:     "10.0.0.10",
		Port:     1433,
		Username: "tejonmap_ro",
	}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	// Server-level scan captures DML timestamps + DB create date.
	err := st.ReplaceServerMeta(ctx, srv.ID, ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: srv.ID, Name: "Ventas", State: "ONLINE", Accessible: true},
			{ID: "db-2", ServerID: srv.ID, Name: "Legacy", State: "ONLINE", Accessible: true},
		},
		ActivityKinds: []string{"usage"},
		ActivityNotes: map[string][]string{"usage": {"server_started_at|2026-10-01 08:00:00"}},
		UsageStats: []ObjectUsageStatRecord{
			{
				ID:           "usgdb-ventas",
				ServerID:     srv.ID,
				Scope:        "database",
				DatabaseName: "Ventas",
				LastReadAt:   "2026-12-10 14:20:00",
				LastWriteAt:  "2026-12-10 15:00:00",
				CreatedAt:    "2022-01-15 09:00:00",
				ReadOps:      420,
				WriteOps:     55,
				StatsSince:   "2026-10-01 08:00:00",
			},
			{
				ID:           "usgtbl-pedidos",
				ServerID:     srv.ID,
				Scope:        "table",
				DatabaseName: "Ventas",
				SchemaName:   "dbo",
				ObjectName:   "Pedidos",
				LastReadAt:   "2026-12-10 14:20:00",
				LastWriteAt:  "2026-12-10 15:00:00",
				ReadOps:      100,
				WriteOps:     25,
				StatsSince:   "2026-10-01 08:00:00",
			},
			{
				ID:           "usgdb-legacy",
				ServerID:     srv.ID,
				Scope:        "database",
				DatabaseName: "Legacy",
				CreatedAt:    "2019-05-01 00:00:00",
				StatsSince:   "2026-10-01 08:00:00",
			},
		},
		PruneMissingDatabases: true,
	})
	if err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	// Per-DB scan upserts DDL dates without erasing previously stored DML timestamps/ops.
	err = st.UpsertDatabaseUsageStats(ctx, srv.ID, "Ventas", []ObjectUsageStatRecord{
		{
			ID:            "usgtbl-pedidos",
			ServerID:      srv.ID,
			Scope:         "table",
			DatabaseName:  "Ventas",
			SchemaName:    "dbo",
			ObjectName:    "Pedidos",
			CreatedAt:     "2022-02-01 10:00:00",
			DDLModifiedAt: "2026-11-20 11:30:00",
		},
	})
	if err != nil {
		t.Fatalf("UpsertDatabaseUsageStats: %v", err)
	}

	got, err := st.GetObjectUsageStat(ctx, srv.ID, "ventas", "DBO", "pedidos")
	if err != nil {
		t.Fatalf("GetObjectUsageStat: %v", err)
	}
	if got == nil {
		t.Fatalf("expected table usage stat, got nil")
	}
	if got.LastWriteAt != "2026-12-10 15:00:00" || got.WriteOps != 25 {
		t.Fatalf("expected DML fields preserved, got %+v", got)
	}
	if got.DDLModifiedAt != "2026-11-20 11:30:00" || got.CreatedAt != "2022-02-01 10:00:00" {
		t.Fatalf("expected DDL fields merged, got %+v", got)
	}

	// Missing DB in scan preserves Legacy usage stats (D12); explicit DeleteDatabase removes them.
	err = st.ReplaceServerMeta(ctx, srv.ID, ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: srv.ID, Name: "Ventas", State: "ONLINE", Accessible: true},
		},
		PruneMissingDatabases: true,
	})
	if err != nil {
		t.Fatalf("ReplaceServerMeta mark missing: %v", err)
	}
	dbUsagePreserved, err := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if err != nil || len(dbUsagePreserved) != 2 {
		t.Fatalf("D12: expected Legacy usage stats preserved when DB not visible in scan, got %+v err=%v", dbUsagePreserved, err)
	}
	if err := st.DeleteDatabase(ctx, "db-2"); err != nil {
		t.Fatalf("DeleteDatabase(db-2): %v", err)
	}
	dbUsage, err := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if err != nil {
		t.Fatalf("ListObjectUsageStats: %v", err)
	}
	if len(dbUsage) != 1 || dbUsage[0].DatabaseName != "Ventas" {
		t.Fatalf("expected only Ventas after explicit DeleteDatabase, got %+v", dbUsage)
	}
}

func TestF33MySQLStatsSinceDriftTolerance(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "srv-m", Name: "MY-1", Engine: EngineMySQL, Host: "10.0.0.5", Port: 3306, Username: "ro"}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	base := ObjectUsageStatRecord{
		ID:           "usg-1",
		ServerID:     srv.ID,
		Scope:        "table",
		DatabaseName: "ventas",
		ObjectName:   "pedidos",
		ReadOps:      500,
		WriteOps:     100,
		StatsSince:   "2026-12-10 10:00:00",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ventas", []ObjectUsageStatRecord{base}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// +1s drift with 0 ops must preserve 500/100 and NOT creep stats_since forward.
	plus1 := base
	plus1.ReadOps, plus1.WriteOps = 0, 0
	plus1.StatsSince = "2026-12-10 10:00:01"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ventas", []ObjectUsageStatRecord{plus1}); err != nil {
		t.Fatalf("plus1 zero: %v", err)
	}
	got, _ := st.GetObjectUsageStat(ctx, srv.ID, "ventas", "", "pedidos")
	if got == nil || got.ReadOps != 500 || got.WriteOps != 100 || got.StatsSince != "2026-12-10 10:00:00" {
		t.Fatalf("F33 +1s drift zero ops corrupted stat: %+v", got)
	}

	// +1s drift with higher ops grows to 600 without advancing stats_since.
	plus1Grow := base
	plus1Grow.ReadOps, plus1Grow.WriteOps = 600, 120
	plus1Grow.StatsSince = "2026-12-10 10:00:01"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ventas", []ObjectUsageStatRecord{plus1Grow}); err != nil {
		t.Fatalf("plus1 grow: %v", err)
	}
	got, _ = st.GetObjectUsageStat(ctx, srv.ID, "ventas", "", "pedidos")
	if got == nil || got.ReadOps != 600 || got.WriteOps != 120 || got.StatsSince != "2026-12-10 10:00:00" {
		t.Fatalf("F33 +1s drift grow mismatch: %+v", got)
	}

	// -1s drift with higher ops updates to 700 (must NOT freeze counters!).
	minus1 := base
	minus1.ReadOps, minus1.WriteOps = 700, 150
	minus1.StatsSince = "2026-12-10 09:59:59"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ventas", []ObjectUsageStatRecord{minus1}); err != nil {
		t.Fatalf("minus1 grow: %v", err)
	}
	got, _ = st.GetObjectUsageStat(ctx, srv.ID, "ventas", "", "pedidos")
	if got == nil || got.ReadOps != 700 || got.WriteOps != 150 {
		t.Fatalf("F33 -1s drift froze counters: %+v", got)
	}

	// Genuine restart (+5 minutes later) resets to 0/0 and updates stats_since.
	restart := base
	restart.ReadOps, restart.WriteOps = 0, 0
	restart.StatsSince = "2026-12-10 10:05:00"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ventas", []ObjectUsageStatRecord{restart}); err != nil {
		t.Fatalf("restart: %v", err)
	}
	got, _ = st.GetObjectUsageStat(ctx, srv.ID, "ventas", "", "pedidos")
	if got == nil || got.ReadOps != 0 || got.WriteOps != 0 || got.StatsSince != "2026-12-10 10:05:00" {
		t.Fatalf("F33 real restart should reset counters and update stats_since: %+v", got)
	}
}

func TestUsageHistoryPreservesLastUseAcrossRestart(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "srv-r", Name: "SQL-1", Engine: EngineMSSQL, Host: "10.0.0.2", Port: 1433, Username: "ro"}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	initial := ObjectUsageStatRecord{
		ID:           "usgdb-erp",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "ERP",
		LastReadAt:   "2026-12-01 12:00:00",
		LastWriteAt:  "2026-12-02 09:30:00",
		ReadOps:      500,
		WriteOps:     80,
		StatsSince:   "2026-11-01 00:00:00",
		CapturedAt:   "2026-12-02T10:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []ObjectUsageStatRecord{initial}); err != nil {
		t.Fatalf("initial upsert: %v", err)
	}

	// Engine restarts on Dec 6: counters reset to 0 and native timestamps come back empty.
	afterRestart := ObjectUsageStatRecord{
		ID:           "usgdb-erp",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "ERP",
		ReadOps:      0,
		WriteOps:     0,
		StatsSince:   "2026-12-06 00:00:00",
		CapturedAt:   "2026-12-06T08:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []ObjectUsageStatRecord{afterRestart}); err != nil {
		t.Fatalf("restart upsert: %v", err)
	}

	list, err := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListObjectUsageStats: %+v err=%v", list, err)
	}
	got := list[0]
	if got.ReadOps != 0 || got.WriteOps != 0 || got.StatsSince != "2026-12-06 00:00:00" {
		t.Fatalf("expected counters reset and stats_since updated: %+v", got)
	}
	if got.LastReadAt != "2026-12-01 12:00:00" || got.LastWriteAt != "2026-12-02 09:30:00" {
		t.Fatalf("expected native last_read/last_write preserved across restart: %+v", got)
	}
	if got.LastObservedActivityAt != "2026-12-02 09:30:00" {
		t.Fatalf("expected last_observed_activity_at preserved, got %q", got.LastObservedActivityAt)
	}
	if got.FirstObservedAt != "2026-12-02T10:00:00Z" {
		t.Fatalf("expected first_observed_at preserved, got %q", got.FirstObservedAt)
	}

	// Scan with higher ReadOps AND newer native LastReadAt must preserve the native date (not CapturedAt).
	nativeNewer := ObjectUsageStatRecord{
		ID:           "usgdb-erp",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "ERP",
		LastReadAt:   "2026-12-11 09:00:00",
		ReadOps:      25,
		WriteOps:     0,
		StatsSince:   "2026-12-06 00:00:00",
		CapturedAt:   "2026-12-21T12:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "ERP", []ObjectUsageStatRecord{nativeNewer}); err != nil {
		t.Fatalf("nativeNewer upsert: %v", err)
	}
	list, err = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListObjectUsageStats after nativeNewer: %+v err=%v", list, err)
	}
	if list[0].LastObservedActivityAt != "2026-12-11 09:00:00" {
		t.Fatalf("expected native LastReadAt over CapturedAt, got %q", list[0].LastObservedActivityAt)
	}
}

func TestUsageScanDeltaDetectsActivityWithoutNativeTimestamps(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "srv-pg", Name: "PG-15", Engine: EnginePostgres, Host: "10.0.0.3", Port: 5432, Username: "ro"}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	// Scan 1: pre-existing counters without timestamps must NOT stamp LastObservedActivityAt.
	scan1 := ObjectUsageStatRecord{
		ID:           "usgdb-pg-app",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "appdb",
		ReadOps:      500,
		WriteOps:     50,
		StatsSince:   "2026-10-01 00:00:00",
		CapturedAt:   "2026-12-01T10:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "appdb", []ObjectUsageStatRecord{scan1}); err != nil {
		t.Fatalf("scan1: %v", err)
	}
	list, _ := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if len(list) != 1 || list[0].LastObservedActivityAt != "" {
		t.Fatalf("scan1 should not stamp last_observed_activity_at from initial totals: %+v", list)
	}

	// Scan 2: unchanged counters must leave LastObservedActivityAt empty.
	scan2 := scan1
	scan2.CapturedAt = "2026-12-02T10:00:00Z"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "appdb", []ObjectUsageStatRecord{scan2}); err != nil {
		t.Fatalf("scan2: %v", err)
	}
	list, _ = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].LastObservedActivityAt != "" {
		t.Fatalf("scan2 unchanged should not stamp last_observed_activity_at: %+v", list[0])
	}

	// Scan 3: counter growth stamps CapturedAt as LastObservedActivityAt.
	scan3 := scan1
	scan3.ReadOps = 620
	scan3.CapturedAt = "2026-12-03T10:00:00Z"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "appdb", []ObjectUsageStatRecord{scan3}); err != nil {
		t.Fatalf("scan3: %v", err)
	}
	list, _ = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].LastObservedActivityAt != "2026-12-03T10:00:00Z" {
		t.Fatalf("scan3 growth should stamp last_observed_activity_at, got %q", list[0].LastObservedActivityAt)
	}

	// DDL-only upsert must not clobber delta timestamp.
	ddlOnly := ObjectUsageStatRecord{
		ID:            "usgdb-pg-app",
		ServerID:      srv.ID,
		Scope:         "database",
		DatabaseName:  "appdb",
		DDLModifiedAt: "2026-12-04 09:00:00",
		CapturedAt:    "2026-12-04T10:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "appdb", []ObjectUsageStatRecord{ddlOnly}); err != nil {
		t.Fatalf("ddlOnly: %v", err)
	}
	list, _ = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].LastObservedActivityAt != "2026-12-03T10:00:00Z" || list[0].ReadOps != 620 {
		t.Fatalf("ddlOnly clobbered delta/counters: %+v", list[0])
	}

	// Post-restart scan with non-zero ops stamps CapturedAt as new LastObservedActivityAt.
	postRestart := ObjectUsageStatRecord{
		ID:           "usgdb-pg-app",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "appdb",
		ReadOps:      5,
		WriteOps:     0,
		StatsSince:   "2026-12-05 00:00:00",
		CapturedAt:   "2026-12-05T12:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "appdb", []ObjectUsageStatRecord{postRestart}); err != nil {
		t.Fatalf("postRestart: %v", err)
	}
	list, _ = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].LastObservedActivityAt != "2026-12-05T12:00:00Z" || list[0].ReadOps != 5 {
		t.Fatalf("postRestart should stamp activity and reset counter: %+v", list[0])
	}
	if list[0].FirstObservedAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("first_observed_at drifted: %+v", list[0])
	}
}

func TestG10UsageCounterDropsAndOlderStatsSince(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "srv-g10", Name: "PG-G10", Engine: EnginePostgres, Host: "10.0.0.10", Port: 5432, Username: "ro"}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	// PG stats_reset NULL: initial 1_000_000 reads -> drops to 500 -> grows to 600.
	base := ObjectUsageStatRecord{
		ID:           "usgdb-g10-null",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "livedb",
		ReadOps:      1000000,
		WriteOps:     50000,
		StatsSince:   "",
		CapturedAt:   "2026-10-01T10:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "livedb", []ObjectUsageStatRecord{base}); err != nil {
		t.Fatalf("seed null: %v", err)
	}
	dropped := base
	dropped.ReadOps, dropped.WriteOps = 500, 10
	dropped.CapturedAt = "2026-12-01T10:00:00Z"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "livedb", []ObjectUsageStatRecord{dropped}); err != nil {
		t.Fatalf("drop null: %v", err)
	}
	list, _ := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].ReadOps != 500 || list[0].WriteOps != 10 {
		t.Fatalf("G10 FAIL: counter drop with NULL stats_since froze at %+v", list[0])
	}
	if list[0].LastObservedActivityAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("G10 FAIL: counter drop with activity should stamp delta timestamp, got %q", list[0].LastObservedActivityAt)
	}
	grown := dropped
	grown.ReadOps, grown.WriteOps = 600, 12
	grown.CapturedAt = "2026-12-02T10:00:00Z"
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "livedb", []ObjectUsageStatRecord{grown}); err != nil {
		t.Fatalf("grow after drop: %v", err)
	}
	list, _ = st.ListObjectUsageStats(ctx, srv.ID, "database")
	if list[0].ReadOps != 600 || list[0].LastObservedActivityAt != "2026-12-02T10:00:00Z" {
		t.Fatalf("G10 FAIL: growth after counter drop missed: %+v", list[0])
	}

	// Failover to replica with OLDER stats_since (-30d) must reset counters and update stats_since.
	srvMS := ServerRecord{ID: "srv-g10-ms", Name: "SQL-G10", Engine: EngineMSSQL, Host: "10.0.0.11", Port: 1433, Username: "ro"}
	_ = st.UpsertServer(ctx, srvMS)
	if err := st.UpsertDatabaseUsageStats(ctx, srvMS.ID, "app", []ObjectUsageStatRecord{{
		ID: "usgdb-g10-fo", ServerID: srvMS.ID, Scope: "database", DatabaseName: "app",
		ReadOps: 900000, WriteOps: 40000, StatsSince: "2026-12-01T00:00:00Z", CapturedAt: "2026-12-02T10:00:00Z",
	}}); err != nil {
		t.Fatalf("seed failover: %v", err)
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srvMS.ID, "app", []ObjectUsageStatRecord{{
		ID: "usgdb-g10-fo", ServerID: srvMS.ID, Scope: "database", DatabaseName: "app",
		ReadOps: 42, WriteOps: 3, StatsSince: "2026-11-01T00:00:00Z", CapturedAt: "2026-12-03T10:00:00Z",
	}}); err != nil {
		t.Fatalf("failover upsert: %v", err)
	}
	foList, _ := st.ListObjectUsageStats(ctx, srvMS.ID, "database")
	if foList[0].ReadOps != 42 || foList[0].WriteOps != 3 || foList[0].StatsSince != "2026-11-01T00:00:00Z" {
		t.Fatalf("G10 FAIL: older stats_since failover froze counters: %+v", foList[0])
	}

	// PG stats_reset NULL starting at 0 ops -> grows to 50 must detect delta.
	srvZero := ServerRecord{ID: "srv-g10-z", Name: "PG-Z", Engine: EnginePostgres, Host: "10.0.0.12", Port: 5432, Username: "ro"}
	_ = st.UpsertServer(ctx, srvZero)
	_ = st.UpsertDatabaseUsageStats(ctx, srvZero.ID, "zdb", []ObjectUsageStatRecord{{
		ID: "usgdb-g10-z", ServerID: srvZero.ID, Scope: "database", DatabaseName: "zdb",
		ReadOps: 0, WriteOps: 0, StatsSince: "", CapturedAt: "2026-12-01T10:00:00Z",
	}})
	_ = st.UpsertDatabaseUsageStats(ctx, srvZero.ID, "zdb", []ObjectUsageStatRecord{{
		ID: "usgdb-g10-z", ServerID: srvZero.ID, Scope: "database", DatabaseName: "zdb",
		ReadOps: 50, WriteOps: 0, StatsSince: "", CapturedAt: "2026-12-02T10:00:00Z",
	}})
	zList, _ := st.ListObjectUsageStats(ctx, srvZero.ID, "database")
	if zList[0].LastObservedActivityAt != "2026-12-02T10:00:00Z" {
		t.Fatalf("G10 FAIL: 0->50 with NULL stats_since missed delta: %+v", zList[0])
	}
}

func TestG12RecreatedDatabaseResetsUsageHistory(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	srv := ServerRecord{ID: "srv-g12", Name: "SQL-G12", Engine: EngineMSSQL, Host: "10.0.0.20", Port: 1433, Username: "ro"}
	if err := st.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	old := ObjectUsageStatRecord{
		ID:                     "usgdb-recreated",
		ServerID:               srv.ID,
		Scope:                  "database",
		DatabaseName:           "TempApp",
		LastReadAt:             "2026-06-01T10:00:00Z",
		LastWriteAt:            "2026-06-02T10:00:00Z",
		DDLModifiedAt:          "2026-06-01T09:00:00Z",
		CreatedAt:              "2022-01-01T00:00:00Z",
		ReadOps:                5000,
		WriteOps:               1200,
		StatsSince:             "2026-01-01T00:00:00Z",
		CapturedAt:             "2026-06-03T10:00:00Z",
		LastObservedActivityAt: "2026-06-02T10:00:00Z",
		FirstObservedAt:        "2026-01-10T10:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "TempApp", []ObjectUsageStatRecord{old}); err != nil {
		t.Fatalf("seed old: %v", err)
	}
	recreated := ObjectUsageStatRecord{
		ID:           "usgdb-recreated",
		ServerID:     srv.ID,
		Scope:        "database",
		DatabaseName: "TempApp",
		CreatedAt:    "2026-12-20T08:00:00Z",
		ReadOps:      0,
		WriteOps:     0,
		StatsSince:   "2026-01-01T00:00:00Z",
		CapturedAt:   "2026-12-21T08:00:00Z",
	}
	if err := st.UpsertDatabaseUsageStats(ctx, srv.ID, "TempApp", []ObjectUsageStatRecord{recreated}); err != nil {
		t.Fatalf("recreated upsert: %v", err)
	}
	list, _ := st.ListObjectUsageStats(ctx, srv.ID, "database")
	if len(list) != 1 {
		t.Fatalf("expected 1 row, got %d", len(list))
	}
	got := list[0]
	if got.LastReadAt != "" || got.LastWriteAt != "" || got.LastObservedActivityAt != "" ||
		got.ReadOps != 0 || got.WriteOps != 0 || got.FirstObservedAt != "2026-12-21T08:00:00Z" ||
		got.CreatedAt != "2026-12-20T08:00:00Z" {
		t.Fatalf("G12 FAIL: recreated DB inherited old history: %+v", got)
	}
}
