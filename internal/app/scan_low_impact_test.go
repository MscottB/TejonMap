package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type singleSessionFakeScanner struct {
	fakeScanner
	mu               sync.Mutex
	auditAndScanCall map[string]int
	fingerprints     map[string]string
	dbErrors         map[string]error
	onBeforeScan     func(dbName string)
}

func (f *singleSessionFakeScanner) AuditAndScanDatabase(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	opts scanner.ScanDatabaseOptions,
) (scanner.AuditReport, scanner.DatabaseSnapshot, error) {
	if opts.WaitIfPaused != nil {
		if err := opts.WaitIfPaused(ctx); err != nil {
			return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
		}
	}
	if f.onBeforeScan != nil {
		f.onBeforeScan(dbName)
	}
	if opts.WaitIfPaused != nil {
		if err := opts.WaitIfPaused(ctx); err != nil {
			return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
		}
	}

	f.mu.Lock()
	if f.auditAndScanCall == nil {
		f.auditAndScanCall = make(map[string]int)
	}
	f.auditAndScanCall[dbName]++
	fp := f.fingerprints[dbName]
	dbErr := f.dbErrors[dbName]
	f.mu.Unlock()

	if dbErr != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, dbErr
	}

	rep := scanner.AuditReport{Status: storage.AuditGreen}
	if custom, ok := f.dbAudits[dbName]; ok {
		rep = custom
	}
	for _, iss := range rep.Issues {
		if iss.Code == "MISSING_DB_CONNECT" {
			return rep, scanner.DatabaseSnapshot{}, nil
		}
	}
	if rep.Status == storage.AuditAmber && !opts.AllowAmber {
		return rep, scanner.DatabaseSnapshot{}, nil
	}

	if opts.SkipIfUnchanged && opts.PreviousFingerprint != "" && fp != "" && fp == opts.PreviousFingerprint {
		return rep, scanner.DatabaseSnapshot{
			Unchanged:         true,
			SchemaFingerprint: fp,
		}, nil
	}

	snap := f.dbSnaps[dbName]
	snap.SchemaFingerprint = fp
	return rep, snap, nil
}

func waitForScanDoneByID(t *testing.T, h *testHarness, scanRunID string, timeout time.Duration) ScanDoneEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		for _, ev := range h.events {
			if ev.name == "scan:done" && len(ev.data) > 0 {
				if done, ok := ev.data[0].(ScanDoneEvent); ok && done.ScanRunID == scanRunID {
					h.mu.Unlock()
					return done
				}
			}
		}
		h.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for scan:done event for run %q", scanRunID)
	return ScanDoneEvent{}
}

func TestLowImpactSystemDBExclusionAndSelectiveScan(t *testing.T) {
	fake := &singleSessionFakeScanner{
		fakeScanner: fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{
					{Name: "master", State: "ONLINE", Accessible: true},
					{Name: "model", State: "ONLINE", Accessible: true},
					{Name: "msdb", State: "ONLINE", Accessible: true},
					{Name: "tempdb", State: "ONLINE", Accessible: true},
					{Name: "AppA", State: "ONLINE", Accessible: true},
					{Name: "AppB", State: "ONLINE", Accessible: true},
				},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"AppA": {Objects: []storage.DBObjectRecord{{ID: "o-a", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}}},
				"AppB": {Objects: []storage.DBObjectRecord{{ID: "o-b", SchemaName: "dbo", Name: "Users", ObjectType: "table"}}},
				"msdb": {Objects: []storage.DBObjectRecord{{ID: "o-m", SchemaName: "dbo", Name: "SysNote", ObjectType: "table"}}},
			},
		},
		fingerprints: map[string]string{
			"AppA": "v1:1:2026-12-09T10:00:00",
			"AppB": "v1:1:2026-12-09T10:00:00",
		},
	}

	h := newTestHarness(t, fake)
	h.svc.scanThrottleDelay = 1 * time.Millisecond

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-147", Engine: storage.EngineMSSQL, Host: "10.0.0.147", AuthMode: storage.AuthSQL, Username: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// 1. Default scan excludes master/model/msdb/tempdb.
	run1, err := h.svc.StartScan(srv.ID, "")
	if err != nil {
		t.Fatalf("StartScan default: %v", err)
	}
	done1 := waitForScanDoneByID(t, h, run1, 5*time.Second)
	if done1.Status != "completed" || done1.DBCount != 2 {
		t.Fatalf("expected 2 user DBs scanned, got status=%q count=%d", done1.Status, done1.DBCount)
	}
	dbs, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil || len(dbs) != 2 {
		t.Fatalf("expected only 2 user DBs cataloged, got %d (err=%v)", len(dbs), err)
	}

	// 2. Second scan with unchanged fingerprints skips heavy snapshot replacement.
	run2, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
	if err != nil {
		t.Fatalf("StartScan incremental: %v", err)
	}
	done2 := waitForScanDoneByID(t, h, run2, 5*time.Second)
	if done2.Status != "completed" || done2.DBCount != 0 || done2.UnchangedCount != 2 {
		t.Fatalf("expected 2 unchanged DBs, got %+v", done2)
	}

	// 3. ForceFullScan forces re-scanning even when fingerprint matches.
	run3, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, ForceFullScan: true})
	if err != nil {
		t.Fatalf("StartScan force full: %v", err)
	}
	done3 := waitForScanDoneByID(t, h, run3, 5*time.Second)
	if done3.Status != "completed" || done3.DBCount != 2 || done3.UnchangedCount != 0 {
		t.Fatalf("expected ForceFullScan to scan 2 DBs, got %+v", done3)
	}

	// 4. Selective TargetDatabases scans only AppA while keeping AppB in the catalog (no prune!).
	run4, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:        srv.ID,
		TargetDatabases: []string{"AppA"},
		ForceFullScan:   true,
	})
	if err != nil {
		t.Fatalf("StartScan selective: %v", err)
	}
	done4 := waitForScanDoneByID(t, h, run4, 5*time.Second)
	if done4.Status != "completed" || done4.DBCount != 1 {
		t.Fatalf("expected selective scan DBCount=1, got %+v", done4)
	}
	dbsAfterSelective, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil || len(dbsAfterSelective) < 2 {
		t.Fatalf("selective scan must NOT prune unselected DBs, got %d (err=%v)", len(dbsAfterSelective), err)
	}
}

func TestPauseResumeAndCancelWhilePaused(t *testing.T) {
	enteredSecond := make(chan struct{}, 1)
	var once sync.Once
	fake := &singleSessionFakeScanner{
		fakeScanner: fakeScanner{
			engine:      storage.EnginePostgres,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{
					{Name: "db1", State: "ONLINE", Accessible: true},
					{Name: "db2", State: "ONLINE", Accessible: true},
					{Name: "db3", State: "ONLINE", Accessible: true},
				},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"db1": {},
				"db2": {},
				"db3": {},
			},
		},
	}

	h := newTestHarness(t, fake)
	h.svc.scanThrottleDelay = 1 * time.Millisecond

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PG-PAUSE", Engine: storage.EnginePostgres, Host: "10.0.0.50", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	fake.onBeforeScan = func(dbName string) {
		if dbName == "db1" {
			once.Do(func() {
				_ = h.svc.PauseScan(srv.ID)
				enteredSecond <- struct{}{}
			})
		}
	}

	runResume, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, LoadProfile: ScanLoadProfileStandard})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}

	select {
	case <-enteredSecond:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for scan to pause on db1")
	}

	// Resume and verify scan completes cleanly.
	if err := h.svc.ResumeScan(srv.ID); err != nil {
		t.Fatalf("ResumeScan: %v", err)
	}
	done := waitForScanDoneByID(t, h, runResume, 5*time.Second)
	if done.Status != "completed" || done.DBCount != 3 {
		t.Fatalf("expected resumed scan to complete 3 DBs, got %+v", done)
	}

	// Now test Cancel while paused does not deadlock.
	enteredCancel := make(chan struct{}, 1)
	var onceCancel sync.Once
	fake.onBeforeScan = func(dbName string) {
		if dbName == "db1" {
			onceCancel.Do(func() {
				_ = h.svc.PauseScan(srv.ID)
				enteredCancel <- struct{}{}
			})
		}
	}
	runCancel, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, ForceFullScan: true})
	if err != nil {
		t.Fatalf("StartScan 2: %v", err)
	}
	select {
	case <-enteredCancel:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for second scan pause")
	}
	if err := h.svc.CancelScan(srv.ID); err != nil {
		t.Fatalf("CancelScan while paused: %v", err)
	}
	doneCancel := waitForScanDoneByID(t, h, runCancel, 5*time.Second)
	if doneCancel.Status != "cancelled" {
		t.Fatalf("expected cancelled status when cancelling paused scan, got %+v", doneCancel)
	}
}

func TestWarningConsolidationGroupsRepeatedViewDefAndKeepsErrors(t *testing.T) {
	dbs := make([]scanner.DatabaseInfo, 0, 11)
	audits := make(map[string]scanner.AuditReport, 11)
	snaps := make(map[string]scanner.DatabaseSnapshot, 11)
	for i := 1; i <= 10; i++ {
		name := fmt.Sprintf("AppDB_%02d", i)
		dbs = append(dbs, scanner.DatabaseInfo{Name: name, State: "ONLINE", Accessible: true})
		audits[name] = scanner.AuditReport{
			Status: storage.AuditRed,
			Issues: []scanner.AuditIssue{
				{Code: "MISSING_VIEW_DEFINITION", Severity: "red", Message: "Missing VIEW DEFINITION in " + name},
			},
		}
		snaps[name] = scanner.DatabaseSnapshot{}
	}
	dbs = append(dbs, scanner.DatabaseInfo{Name: "BrokenDB", State: "ONLINE", Accessible: true})

	fake := &singleSessionFakeScanner{
		fakeScanner: fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
			meta:        scanner.ServerMeta{Databases: dbs},
			dbAudits:    audits,
			dbSnaps:     snaps,
		},
		dbErrors: map[string]error{
			"BrokenDB": errors.New("iterate mssql columns: context deadline exceeded"),
		},
	}

	h := newTestHarness(t, fake)
	h.svc.scanThrottleDelay = 1 * time.Millisecond

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-WARN", Engine: storage.EngineMSSQL, Host: "10.0.0.88", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "partial" {
		t.Fatalf("expected partial status, got %q", done.Status)
	}
	// Expect 2 warnings total: 1 real BrokenDB timeout error + 1 consolidated VIEW DEFINITION summary (not 10!).
	if len(done.Warnings) != 2 {
		t.Fatalf("expected 2 consolidated warnings (1 error + 1 grouped VIEW DEFINITION), got %d: %#v", len(done.Warnings), done.Warnings)
	}
	joined := strings.Join(done.Warnings, "\n")
	if !strings.Contains(joined, "BrokenDB") || !strings.Contains(joined, "10") || !strings.Contains(joined, "VIEW ANY DEFINITION") {
		t.Fatalf("unexpected consolidated warnings: %#v", done.Warnings)
	}
}

func TestPauseScanInvokesOnPausedHookBeforeBlocking(t *testing.T) {
	active := &activeScan{}
	if !active.pause() {
		t.Fatal("expected pause() to transition to paused state")
	}

	hookRan := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- active.waitIfPausedWithHook(context.Background(), func() {
			close(hookRan)
		})
	}()

	select {
	case <-hookRan:
	case <-time.After(2 * time.Second):
		t.Fatal("expected onPaused hook to run immediately before blocking")
	}

	select {
	case err := <-done:
		t.Fatalf("expected waitIfPausedWithHook to remain blocked while paused, returned %v", err)
	case <-time.After(40 * time.Millisecond):
	}

	if !active.resume() {
		t.Fatal("expected resume() to unblock waitIfPausedWithHook")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected nil error after resume, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for waitIfPausedWithHook to unblock after resume")
	}
}

type blockingAuditScanner struct {
	fakeScanner
	started chan struct{}
}

func (b *blockingAuditScanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return scanner.AuditReport{}, ctx.Err()
}

func TestShutdownCancelsInFlightTestAndAuditServer(t *testing.T) {
	fake := &blockingAuditScanner{
		fakeScanner: fakeScanner{engine: storage.EngineMSSQL},
		started:     make(chan struct{}, 1),
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-HANG", Engine: storage.EngineMSSQL, Host: "10.0.0.99", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		_, testErr := h.svc.TestAndAuditServer(srv.ID, "")
		errCh <- testErr
	}()

	select {
	case <-fake.started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for TestAndAudit to start")
	}

	h.svc.Shutdown(context.Background())

	select {
	case testErr := <-errCh:
		if testErr == nil || !strings.Contains(strings.ToLower(testErr.Error()), "canceled") {
			t.Fatalf("expected context canceled error on Shutdown, got %v", testErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("TestAndAuditServer did not abort on Shutdown")
	}
}

func TestMySQLAndMariaDBSystemDBAndAdHocTargetDefaults(t *testing.T) {
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, sysDB := range []string{"information_schema", "mysql", "performance_schema", "sys", "INFORMATION_SCHEMA"} {
			if !isSystemDatabaseName(eng, sysDB) {
				t.Errorf("expected %s.%s to be treated as system database", eng, sysDB)
			}
		}
		if isSystemDatabaseName(eng, "sales") {
			t.Errorf("expected %s.sales not to be a system database", eng)
		}
		if got := resolveAdHocTargetDB(eng, "", ""); got != "information_schema" {
			t.Errorf("resolveAdHocTargetDB(%s, empty) = %q, want information_schema", eng, got)
		}
	}
}

func TestScanEmptyOrPartialDBListPreservesCatalogD12(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EnginePostgres,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.8"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "AppDB", State: "ONLINE", Accessible: true},
				{Name: "FinanceDB", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB":     {Objects: []storage.DBObjectRecord{{ID: "obj-users", SchemaName: "public", Name: "users", ObjectType: "table"}}},
			"FinanceDB": {Objects: []storage.DBObjectRecord{{ID: "obj-ledger", SchemaName: "public", Name: "ledger", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PG-D12", Engine: storage.EnginePostgres, Host: "10.0.0.51", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// 1. Full scan catalogs both AppDB and FinanceDB.
	run1, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
	if err != nil {
		t.Fatalf("StartScan 1: %v", err)
	}
	done1 := waitForScanDoneByID(t, h, run1, 5*time.Second)
	if done1.Status != "completed" || done1.DBCount != 2 {
		t.Fatalf("expected initial completed scan with 2 DBs, got %+v", done1)
	}

	// 2. Limited account sees only AppDB -> FinanceDB is preserved as NOT_VISIBLE_IN_LAST_SCAN with its objects intact.
	fake.meta.Databases = []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}}
	run2, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
	if err != nil {
		t.Fatalf("StartScan 2: %v", err)
	}
	_ = waitForScanDoneByID(t, h, run2, 5*time.Second)
	dbs2, err := h.store.ListDatabases(context.Background(), srv.ID)
	if err != nil || len(dbs2) != 2 {
		t.Fatalf("D12: expected 2 DBs preserved after partial visibility scan, got %+v err=%v", dbs2, err)
	}
	var financeID string
	for _, d := range dbs2 {
		if d.Name == "FinanceDB" {
			financeID = d.ID
			if d.State != storage.DatabaseStateNotVisibleInLastScan || d.Accessible {
				t.Fatalf("D12: expected FinanceDB marked NOT_VISIBLE_IN_LAST_SCAN, got %+v", d)
			}
		}
	}
	if objs, err := h.store.ListDBObjects(context.Background(), financeID); err != nil || len(objs) != 1 {
		t.Fatalf("D12: expected FinanceDB objects preserved, got %+v err=%v", objs, err)
	}

	// 3. Empty DB list -> BOTH DBs preserved AND scan status must be partial (never completed).
	fake.meta.Databases = nil
	run3, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
	if err != nil {
		t.Fatalf("StartScan 3: %v", err)
	}
	done3 := waitForScanDoneByID(t, h, run3, 5*time.Second)
	if done3.Status != "partial" {
		t.Fatalf("D12: expected status=partial when server returns empty DB list over existing catalog, got %+v", done3)
	}
	dbs3, err := h.store.ListDatabases(context.Background(), srv.ID)
	if err != nil || len(dbs3) != 2 {
		t.Fatalf("D12: empty DB list must never delete cataloged DBs, got %+v err=%v", dbs3, err)
	}

	// 4. Explicit DeleteDatabase removes FinanceDB cleanly.
	if err := h.svc.DeleteDatabase(financeID); err != nil {
		t.Fatalf("DeleteDatabase: %v", err)
	}
	dbs4, err := h.store.ListDatabases(context.Background(), srv.ID)
	if err != nil || len(dbs4) != 1 || dbs4[0].Name != "AppDB" {
		t.Fatalf("D12: expected only AppDB after explicit DeleteDatabase, got %+v err=%v", dbs4, err)
	}
}
