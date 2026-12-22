package app

import (
	"testing"
	"time"

	"tejonmap/internal/storage"
)

func TestListServerDatabaseActivityAndIntegrations(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()
	fixedNow := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	h.svc.now = func() time.Time { return fixedNow }

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-ACT", Engine: storage.EngineMSSQL, Host: "10.1.2.3", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	if err := h.store.CreateScanRun(ctx, storage.ScanRun{
		ID: "run-1", ServerID: srv.ID, Status: "completed",
	}); err != nil {
		t.Fatalf("CreateScanRun: %v", err)
	}

	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-active", ServerID: srv.ID, Name: "ERP_ACTIVE", State: "ONLINE", Accessible: true},
			{ID: "db-idle", ServerID: srv.ID, Name: "LEGACY_IDLE", State: "ONLINE", Accessible: true},
			{ID: "db-sess", ServerID: srv.ID, Name: "BI_SESS", State: "ONLINE", Accessible: true},
		},
		ActivityKinds: []string{"usage"},
		ActivityNotes: map[string][]string{"usage": {"server_started_at|2026-12-20 00:00:00"}},
		UsageStats: []storage.ObjectUsageStatRecord{
			{
				ID: "usgdb-active", ServerID: srv.ID, Scope: "database", DatabaseName: "ERP_ACTIVE",
				LastReadAt: "2026-12-18 10:00:00", ReadOps: 500, StatsSince: "2026-10-01 00:00:00",
				CapturedAt: "2026-12-18T12:00:00Z",
			},
			{
				ID: "usgdb-idle", ServerID: srv.ID, Scope: "database", DatabaseName: "LEGACY_IDLE",
				LastWriteAt: "2026-09-01 08:00:00", ReadOps: 100, WriteOps: 10, StatsSince: "2026-08-01 00:00:00",
				CapturedAt: "2026-09-02T00:00:00Z",
			},
		},
		Sessions: []storage.SessionSnapshotRecord{
			{ID: "sess-1", ScanRunID: "run-1", ServerID: srv.ID, DatabaseName: "BI_SESS", LoginName: "bi_app", SessionCount: 2, CapturedAt: "2026-12-22T11:00:00Z"},
		},
		ExternalLinks: []storage.ExternalLinkRecord{
			{ID: "job-1", SourceServerID: srv.ID, LinkType: "job_step", Name: "Nightly / Step1", TargetDB: "LEGACY_IDLE"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta seed: %v", err)
	}

	// Simulate cross-DB code reference from ERP_ACTIVE -> LEGACY_IDLE.
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-active", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		CodeReferences: []storage.CodeReferenceRecord{
			{
				ID: "ref-1", SourceDatabaseID: "db-active", SourceRoutineOrObjectName: "dbo.sp_sync",
				TargetDBRaw: "LEGACY_IDLE", TargetSchemaRaw: "dbo", TargetObjectRaw: "OldRates",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	// Simulate a server restart on Dec 20 resetting counters and returning empty native dates.
	if err := h.store.UpsertDatabaseUsageStats(ctx, srv.ID, "LEGACY_IDLE", []storage.ObjectUsageStatRecord{
		{
			ID: "usgdb-idle", ServerID: srv.ID, Scope: "database", DatabaseName: "LEGACY_IDLE",
			ReadOps: 0, WriteOps: 0, StatsSince: "2026-12-20 00:00:00", CapturedAt: "2026-12-22T11:00:00Z",
		},
	}); err != nil {
		t.Fatalf("UpsertDatabaseUsageStats restart: %v", err)
	}

	byID, err := h.svc.ListServerDatabaseActivity(srv.ID)
	if err != nil {
		t.Fatalf("ListServerDatabaseActivity: %v", err)
	}
	if len(byID) != 3 {
		t.Fatalf("expected 3 DB activity entries, got %+v", byID)
	}
	idle := byID["db-idle"]
	if idle.Verdict != storage.ActivityVerdictQuiet || !idle.RestartedAfterLastUse {
		t.Fatalf("expected quiet + RestartedAfterLastUse for db-idle, got %+v", idle)
	}
	if idle.LastActivityAt != "2026-09-01 08:00:00" {
		t.Fatalf("expected preserved last use date, got %q", idle.LastActivityAt)
	}
	if idle.InboundRefs != 2 {
		t.Fatalf("expected 2 inbound refs (1 code ref + 1 job_step), got %d", idle.InboundRefs)
	}
	if byID["db-active"].Verdict != storage.ActivityVerdictActive || byID["db-active"].DaysSinceActivity != 4 {
		t.Fatalf("unexpected db-active verdict: %+v", byID["db-active"])
	}
	if byID["db-sess"].Verdict != storage.ActivityVerdictActive || byID["db-sess"].ActiveSessions != 2 {
		t.Fatalf("unexpected db-sess verdict: %+v", byID["db-sess"])
	}

	// Verify GetServerActivity includes DatabaseActivity keyed by lower(dbName).
	srvAct, err := h.svc.GetServerActivity(srv.ID)
	if err != nil {
		t.Fatalf("GetServerActivity: %v", err)
	}
	if got := srvAct.DatabaseActivity["legacy_idle"]; got.Verdict != storage.ActivityVerdictQuiet || got.InboundRefs != 2 {
		t.Fatalf("GetServerActivity.DatabaseActivity mismatch: %+v", srvAct.DatabaseActivity)
	}

	// Verify GetLogbookOverview carries Activity on Databases and ActiveDatabase.
	h.svc.invalidateLogbookCache()
	ov, err := h.svc.GetLogbookOverview(srv.ID, "db-idle")
	if err != nil {
		t.Fatalf("GetLogbookOverview: %v", err)
	}
	if ov.ActiveDatabase == nil || ov.ActiveDatabase.Activity == nil || ov.ActiveDatabase.Activity.Verdict != storage.ActivityVerdictQuiet {
		t.Fatalf("GetLogbookOverview ActiveDatabase.Activity missing/wrong: %+v", ov.ActiveDatabase)
	}
	foundIdle := false
	for _, d := range ov.Databases {
		if d.DatabaseID == "db-idle" && d.Activity != nil && d.Activity.Verdict == storage.ActivityVerdictQuiet {
			foundIdle = true
		}
	}
	if !foundIdle {
		t.Fatalf("expected db-idle Activity in overview Databases: %+v", ov.Databases)
	}

	// Verify locked vault fails closed.
	h.svc.vault.Lock()
	if _, err := h.svc.ListServerDatabaseActivity(srv.ID); err == nil {
		t.Fatalf("expected locked vault error for ListServerDatabaseActivity")
	}
}
