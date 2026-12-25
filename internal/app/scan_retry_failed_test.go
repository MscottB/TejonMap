package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestScanFailedDatabasesTrackingAndSelectiveRetry(t *testing.T) {
	fake := &singleSessionFakeScanner{
		fakeScanner: fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{
					{Name: "OKDB", State: "ONLINE", Accessible: true},
					{Name: "TimeoutDB", State: "ONLINE", Accessible: true},
					{Name: "LockDB", State: "ONLINE", Accessible: true},
				},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"OKDB": {
					Objects: []storage.DBObjectRecord{{ID: "o-ok", SchemaName: "dbo", Name: "Items", ObjectType: "table"}},
				},
				"TimeoutDB": {
					Objects: []storage.DBObjectRecord{{ID: "o-to", SchemaName: "dbo", Name: "Tasks", ObjectType: "table"}},
				},
				"LockDB": {
					Objects:        []storage.DBObjectRecord{{ID: "o-lk", SchemaName: "dbo", Name: "Plans", ObjectType: "table"}},
					SecurityFailed: true,
					Warnings:       []string{"db permissions skipped: mssql: Lock request time out period exceeded. (1222)"},
				},
			},
		},
		dbErrors: map[string]error{
			"TimeoutDB": errors.New("query mssql server version: context deadline exceeded"),
		},
	}

	h := newTestHarness(t, fake)
	h.svc.scanThrottleDelay = 1 * time.Millisecond

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-RETRY", Engine: storage.EngineMSSQL, Host: "10.0.0.50", AuthMode: storage.AuthSQL, Username: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// Case 1: full scan fails TimeoutDB (hard error) and LockDB (SecurityFailed), leaves OKDB healthy.
	run1, err := h.svc.StartScan(srv.ID, "")
	if err != nil {
		t.Fatalf("StartScan #1: %v", err)
	}
	done1 := waitForScanDoneByID(t, h, run1, 5*time.Second)
	want1 := []string{"TimeoutDB", "LockDB"}
	if done1.Status != "partial" || !reflect.DeepEqual(done1.FailedDatabases, want1) {
		t.Fatalf("run1 unexpected: status=%q failed=%v want=%v", done1.Status, done1.FailedDatabases, want1)
	}
	srvs, err := h.svc.ListServers()
	if err != nil || len(srvs) != 1 || !reflect.DeepEqual(srvs[0].LastScanFailedDBs, want1) {
		t.Fatalf("ListServers after run1: got=%+v err=%v want=%v", srvs, err, want1)
	}

	// Case 4: selective retry of ONLY LockDB (now fixed) keeps TimeoutDB pending.
	fake.mu.Lock()
	fake.dbSnaps["LockDB"] = scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "o-lk", SchemaName: "dbo", Name: "Plans", ObjectType: "table"}},
	}
	fake.mu.Unlock()

	run2, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:        srv.ID,
		TargetDatabases: []string{"LockDB"},
		ForceFullScan:   true,
	})
	if err != nil {
		t.Fatalf("StartScan #2: %v", err)
	}
	done2 := waitForScanDoneByID(t, h, run2, 5*time.Second)
	want2 := []string{"TimeoutDB"}
	if !reflect.DeepEqual(done2.FailedDatabases, want2) {
		t.Fatalf("run2 expected TimeoutDB to remain pending: got=%v want=%v", done2.FailedDatabases, want2)
	}
	srvs, _ = h.svc.ListServers()
	if !reflect.DeepEqual(srvs[0].LastScanFailedDBs, want2) {
		t.Fatalf("ListServers after run2: got=%v want=%v", srvs[0].LastScanFailedDBs, want2)
	}

	// Case 2: selective retry of TimeoutDB + LockDB while TimeoutDB still fails keeps only TimeoutDB; OKDB stays intact.
	fake.mu.Lock()
	fake.dbSnaps["LockDB"] = scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "o-lk", SchemaName: "dbo", Name: "Plans", ObjectType: "table"}},
	}
	fake.mu.Unlock()

	run3, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:        srv.ID,
		TargetDatabases: []string{"TimeoutDB", "LockDB"},
		ForceFullScan:   true,
	})
	if err != nil {
		t.Fatalf("StartScan #3: %v", err)
	}
	done3 := waitForScanDoneByID(t, h, run3, 5*time.Second)
	if !reflect.DeepEqual(done3.FailedDatabases, want2) {
		t.Fatalf("run3 expected only TimeoutDB failed: got=%v want=%v", done3.FailedDatabases, want2)
	}
	dbs, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil || len(dbs) != 3 {
		t.Fatalf("expected all 3 databases preserved, got %d (err=%v)", len(dbs), err)
	}
	var okDBID string
	for _, db := range dbs {
		if db.Name == "OKDB" {
			okDBID = db.ID
		}
	}
	cat, err := h.svc.ListDatabaseCatalog(okDBID)
	if err != nil || len(cat.Objects) != 1 || cat.Objects[0].Name != "Items" {
		t.Fatalf("OKDB catalog must stay intact after selective retry, got %+v err=%v", cat, err)
	}

	// Case 3: selective retry of TimeoutDB once healthy clears LastScanFailedDBs completely.
	fake.mu.Lock()
	delete(fake.dbErrors, "TimeoutDB")
	fake.mu.Unlock()

	run4, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:        srv.ID,
		TargetDatabases: []string{"TimeoutDB"},
		ForceFullScan:   true,
	})
	if err != nil {
		t.Fatalf("StartScan #4: %v", err)
	}
	done4 := waitForScanDoneByID(t, h, run4, 5*time.Second)
	if done4.Status != "completed" || len(done4.FailedDatabases) != 0 {
		t.Fatalf("run4 expected clean completion with 0 failed DBs: status=%q failed=%v", done4.Status, done4.FailedDatabases)
	}
	srvs, _ = h.svc.ListServers()
	if len(srvs[0].LastScanFailedDBs) != 0 {
		t.Fatalf("expected empty LastScanFailedDBs after run4, got %v", srvs[0].LastScanFailedDBs)
	}

	// Ensure LatestScanRunByServer returns the latest finished run.
	latest, err := h.svc.activeStore().LatestScanRunByServer(context.Background())
	if err != nil {
		t.Fatalf("LatestScanRunByServer: %v", err)
	}
	if latest[srv.ID].ID != run4 {
		t.Fatalf("expected latest run %q, got %q", run4, latest[srv.ID].ID)
	}
}

func TestG21SelectiveRetrySkipsSystemDBsAndDropsDeletedFailedDB(t *testing.T) {
	fake := &singleSessionFakeScanner{
		fakeScanner: fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{
					{Name: "master", State: "ONLINE", Accessible: true},
					{Name: "msdb", State: "ONLINE", Accessible: true},
					{Name: "OKDB", State: "ONLINE", Accessible: true},
					{Name: "GhostDB", State: "ONLINE", Accessible: true},
				},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"OKDB": {Objects: []storage.DBObjectRecord{{ID: "o-ok", SchemaName: "dbo", Name: "Items", ObjectType: "table"}}},
			},
		},
		dbErrors: map[string]error{
			"GhostDB": errors.New("timeout"),
		},
	}

	h := newTestHarness(t, fake)
	h.svc.scanThrottleDelay = 1 * time.Millisecond
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-G21", Engine: storage.EngineMSSQL, Host: "10.0.0.51", AuthMode: storage.AuthSQL, Username: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// Run 1: GhostDB fails; master/msdb are skipped and not stored.
	run1, err := h.svc.StartScan(srv.ID, "")
	if err != nil {
		t.Fatalf("StartScan #1: %v", err)
	}
	done1 := waitForScanDoneByID(t, h, run1, 5*time.Second)
	if !reflect.DeepEqual(done1.FailedDatabases, []string{"GhostDB"}) {
		t.Fatalf("run1 expected GhostDB failed, got %v", done1.FailedDatabases)
	}

	// Drop GhostDB from server metadata, then run selective retry on OKDB (simulating retrying a subset).
	fake.mu.Lock()
	fake.meta.Databases = []scanner.DatabaseInfo{
		{Name: "master", State: "ONLINE", Accessible: true},
		{Name: "msdb", State: "ONLINE", Accessible: true},
		{Name: "OKDB", State: "ONLINE", Accessible: true},
	}
	delete(fake.dbErrors, "GhostDB")
	fake.mu.Unlock()

	run2, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:         srv.ID,
		TargetDatabases:  []string{"OKDB"},
		IncludeSystemDBs: false,
		ForceFullScan:    true,
	})
	if err != nil {
		t.Fatalf("StartScan #2: %v", err)
	}
	done2 := waitForScanDoneByID(t, h, run2, 5*time.Second)
	if len(done2.FailedDatabases) != 0 {
		t.Fatalf("G21.3 expected dropped GhostDB cleared from FailedDatabases, got %v", done2.FailedDatabases)
	}
	dbs, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil {
		t.Fatalf("ListServerDatabases: %v", err)
	}
	for _, db := range dbs {
		if db.Name == "master" || db.Name == "msdb" {
			t.Fatalf("G21.3 expected system DB %q NOT added during selective scan, got %+v", db.Name, dbs)
		}
	}
}
