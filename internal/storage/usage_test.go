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
