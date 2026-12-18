package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/diff"
	"tejonmap/internal/scanner"
	"tejonmap/internal/scanner/mssql"
	"tejonmap/internal/scanner/postgres"
	"tejonmap/internal/storage"
)

func TestMySQLFallbackOnlyNotPartialAndPreservesSizeF5(t *testing.T) {
	t.Run("f5_3_expected_fallback_only_is_completed_not_partial", func(t *testing.T) {
		fake := &singleSessionFakeScanner{
			fakeScanner: fakeScanner{
				engine:      storage.EngineMySQL,
				serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
				meta: scanner.ServerMeta{
					Databases: []scanner.DatabaseInfo{
						{Name: "sales", State: "ONLINE", Accessible: true, SizeMB: 12.5},
					},
					PrincipalsFallbackOnly: true,
					Warnings: []string{
						"mysql server principals skipped: account lacks SELECT on mysql.user (showing own account only via information_schema): Error 1142",
					},
				},
				dbSnaps: map[string]scanner.DatabaseSnapshot{
					"sales": {
						Objects:              []storage.DBObjectRecord{{ID: "o-1", Name: "orders", ObjectType: "table"}},
						SecurityFallbackOnly: true,
						Warnings: []string{
							`database permissions in "sales" partial: account lacks SELECT on mysql.tables_priv/procs_priv`,
						},
					},
				},
			},
		}

		h := newTestHarness(t, fake)
		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:      "MySQL RO",
			Engine:    storage.EngineMySQL,
			Host:      "mysql.local",
			Port:      3306,
			DefaultDB: "sales",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
			Password:  "secret",
			TLSMode:   storage.TLSTrue,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}

		runID, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
		if err != nil {
			t.Fatalf("StartScanWithOptions: %v", err)
		}
		done := waitForScanDoneByID(t, h, runID, 5*time.Second)
		if done.Status != "completed" {
			t.Fatalf("F5.3 expected status=completed for expected fallback-only scan, got %q (warnings=%v)", done.Status, done.Warnings)
		}
	})

	t.Run("f5_3_real_principals_failure_still_partial", func(t *testing.T) {
		fake := &singleSessionFakeScanner{
			fakeScanner: fakeScanner{
				engine:      storage.EngineMySQL,
				serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
				meta: scanner.ServerMeta{
					Databases: []scanner.DatabaseInfo{
						{Name: "sales", State: "ONLINE", Accessible: true, SizeMB: 12.5},
					},
					PrincipalsFailed:  true,
					PermissionsFailed: true,
					Warnings:          []string{"mysql server principals skipped: context deadline exceeded"},
				},
				dbSnaps: map[string]scanner.DatabaseSnapshot{
					"sales": {
						Objects: []storage.DBObjectRecord{{ID: "o-1", Name: "orders", ObjectType: "table"}},
					},
				},
			},
		}

		h := newTestHarness(t, fake)
		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:      "MySQL Timeout",
			Engine:    storage.EngineMySQL,
			Host:      "mysql.local",
			Port:      3306,
			DefaultDB: "sales",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
			Password:  "secret",
			TLSMode:   storage.TLSTrue,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}

		runID, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID})
		if err != nil {
			t.Fatalf("StartScanWithOptions: %v", err)
		}
		done := waitForScanDoneByID(t, h, runID, 5*time.Second)
		if done.Status != "partial" {
			t.Fatalf("F5.3 expected status=partial on genuine PrincipalsFailed, got %q", done.Status)
		}
	})

	t.Run("f5_4_preserves_previous_size_when_size_unknown", func(t *testing.T) {
		fake := &singleSessionFakeScanner{
			fakeScanner: fakeScanner{
				engine:      storage.EngineMySQL,
				serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
				meta: scanner.ServerMeta{
					Databases: []scanner.DatabaseInfo{
						{Name: "sales", State: "ONLINE", Accessible: true, SizeMB: 42.75, SizeUnknown: false},
					},
				},
				dbSnaps: map[string]scanner.DatabaseSnapshot{
					"sales": {Objects: []storage.DBObjectRecord{{ID: "o-1", Name: "orders", ObjectType: "table"}}},
				},
			},
		}

		h := newTestHarness(t, fake)
		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:      "MySQL Sizes",
			Engine:    storage.EngineMySQL,
			Host:      "mysql.local",
			Port:      3306,
			DefaultDB: "sales",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
			Password:  "secret",
			TLSMode:   storage.TLSTrue,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}

		// First scan records 42.75 MB.
		run1, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, LoadProfile: ScanLoadProfileStandard})
		if err != nil {
			t.Fatalf("StartScan 1: %v", err)
		}
		waitForScanDoneByID(t, h, run1, 5*time.Second)

		// Second scan with LowImpact / failed size query reports SizeMB=0, SizeUnknown=true -> must preserve 42.75 MB.
		fake.meta.Databases = []scanner.DatabaseInfo{
			{Name: "sales", State: "ONLINE", Accessible: true, SizeMB: 0, SizeUnknown: true},
		}
		run2, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, LoadProfile: ScanLoadProfileUltraLow})
		if err != nil {
			t.Fatalf("StartScan 2: %v", err)
		}
		waitForScanDoneByID(t, h, run2, 5*time.Second)

		dbs, err := h.store.ListDatabases(context.Background(), srv.ID)
		if err != nil || len(dbs) != 1 {
			t.Fatalf("ListDatabases: %+v (%v)", dbs, err)
		}
		if dbs[0].SizeMB != 42.75 {
			t.Fatalf("F5.4 expected previous SizeMB=42.75 preserved when SizeUnknown=true, got %v", dbs[0].SizeMB)
		}

		// Third scan measures size cleanly as 0 MB (SizeUnknown=false) -> must update to 0.
		fake.meta.Databases = []scanner.DatabaseInfo{
			{Name: "sales", State: "ONLINE", Accessible: true, SizeMB: 0, SizeUnknown: false},
		}
		run3, err := h.svc.StartScanWithOptions(StartScanRequest{ServerID: srv.ID, LoadProfile: ScanLoadProfileStandard})
		if err != nil {
			t.Fatalf("StartScan 3: %v", err)
		}
		waitForScanDoneByID(t, h, run3, 5*time.Second)

		dbs, err = h.store.ListDatabases(context.Background(), srv.ID)
		if err != nil || len(dbs) != 1 {
			t.Fatalf("ListDatabases 3: %+v (%v)", dbs, err)
		}
		if dbs[0].SizeMB != 0 {
			t.Fatalf("F5.4 expected measured SizeMB=0 applied when SizeUnknown=false, got %v", dbs[0].SizeMB)
		}
	})
}

func TestReadOnlyLabConsecutiveScans(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEJONMAP_LAB_VERIFY")) != "1" {
		t.Skip("TEJONMAP_LAB_VERIFY not set; skipping read-only lab verification")
	}

	mssqlPass := os.Getenv("TEJONMAP_LAB_MSSQL_PASS")
	pgPass := os.Getenv("TEJONMAP_LAB_PG_PASS")
	mssqlUser := strings.TrimSpace(os.Getenv("TEJONMAP_LAB_MSSQL_USER"))
	if mssqlUser == "" {
		mssqlUser = "sa"
	}
	pgUser := strings.TrimSpace(os.Getenv("TEJONMAP_LAB_PG_USER"))
	if pgUser == "" {
		pgUser = "postgres"
	}
	if mssqlPass == "" || pgPass == "" {
		t.Fatal("TEJONMAP_LAB_MSSQL_PASS and TEJONMAP_LAB_PG_PASS must be set when TEJONMAP_LAB_VERIFY=1")
	}

	h := newTestHarness(t, mssql.New(), postgres.New())
	ctx := context.Background()

	runServerCheck := func(t *testing.T, saveReq SaveServerRequest, pass string, wantMinDBs int) {
		t.Helper()
		srv, err := h.svc.SaveServer(saveReq)
		if err != nil {
			t.Fatalf("SaveServer(%s): %v", saveReq.Name, err)
		}
		rep, err := h.svc.TestAndAuditServer(srv.ID, pass)
		if err != nil {
			t.Fatalf("TestAndAuditServer(%s): %v", saveReq.Name, err)
		}
		if rep.Status == storage.AuditAmber {
			if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
				ServerID:               srv.ID,
				ConfirmServerName:      saveReq.Name,
				DurationMode:           AmberDuration24h,
				Reason:                 "Read-only lab consecutive scan verification",
				ResponsibilityAccepted: true,
			}); err != nil {
				t.Fatalf("GrantAmberOverride(%s): %v", saveReq.Name, err)
			}
		}

		// Scan #1
		run1, err := h.svc.StartScanWithOptions(StartScanRequest{
			ServerID:          srv.ID,
			EphemeralPassword: pass,
			LoadProfile:       ScanLoadProfileStandard,
			ForceFullScan:     true,
		})
		if err != nil {
			t.Fatalf("StartScan #1(%s): %v", saveReq.Name, err)
		}
		done1 := waitForScanDoneByID(t, h, run1, 60*time.Second)
		t.Logf("%s scan#1: status=%s dbs=%d objs=%d routines=%d skipped=%d warnings=%v",
			saveReq.Name, done1.Status, done1.DBCount, done1.ObjectCount, done1.RoutineCount, done1.SkippedCount, done1.Warnings)
		if done1.DBCount != wantMinDBs {
			t.Fatalf("%s scan#1 expected %d databases scanned, got %d (status=%s warnings=%v)",
				saveReq.Name, wantMinDBs, done1.DBCount, done1.Status, done1.Warnings)
		}
		if done1.Status != "completed" {
			t.Fatalf("%s scan#1 expected status=completed, got %q (warnings=%v)", saveReq.Name, done1.Status, done1.Warnings)
		}

		dbs, err := h.store.ListDatabases(ctx, srv.ID)
		if err != nil {
			t.Fatalf("ListDatabases(%s): %v", saveReq.Name, err)
		}
		baselines := make(map[string]storage.BaselineRecord)
		for _, db := range dbs {
			if !db.Accessible || isSystemDatabaseName(saveReq.Engine, db.Name) {
				continue
			}
			b, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
				ServerID:   srv.ID,
				DatabaseID: db.ID,
				Label:      "scan1-" + db.Name,
			})
			if err != nil {
				t.Fatalf("CreateDatabaseBaseline(%s/%s): %v", saveReq.Name, db.Name, err)
			}
			baselines[db.ID] = b
		}
		if len(baselines) != wantMinDBs {
			t.Fatalf("%s expected %d baselines created, got %d", saveReq.Name, wantMinDBs, len(baselines))
		}

		// Scan #2
		run2, err := h.svc.StartScanWithOptions(StartScanRequest{
			ServerID:          srv.ID,
			EphemeralPassword: pass,
			LoadProfile:       ScanLoadProfileStandard,
			ForceFullScan:     true,
		})
		if err != nil {
			t.Fatalf("StartScan #2(%s): %v", saveReq.Name, err)
		}
		done2 := waitForScanDoneByID(t, h, run2, 60*time.Second)
		t.Logf("%s scan#2: status=%s dbs=%d objs=%d routines=%d skipped=%d warnings=%v",
			saveReq.Name, done2.Status, done2.DBCount, done2.ObjectCount, done2.RoutineCount, done2.SkippedCount, done2.Warnings)
		if done2.DBCount != wantMinDBs || done2.Status != "completed" {
			t.Fatalf("%s scan#2 expected completed with %d DBs, got status=%s dbs=%d warnings=%v",
				saveReq.Name, wantMinDBs, done2.Status, done2.DBCount, done2.Warnings)
		}

		// Compare scan #1 baseline against scan #2 live catalog for every DB -> must have 0 changes.
		for dbID, b := range baselines {
			cmp, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
				LeftKind:  diff.SideKindBaseline,
				LeftID:    b.ID,
				RightKind: diff.SideKindCurrentDB,
				RightID:   dbID,
			})
			if err != nil {
				t.Fatalf("CompareDatabaseStates(%s/%s): %v", saveReq.Name, b.DatabaseName, err)
			}
			if cmp.Summary.TotalChanges != 0 {
				t.Fatalf("%s/%s expected 0 diff changes between consecutive scans, got %d (summary=%+v)",
					saveReq.Name, b.DatabaseName, cmp.Summary.TotalChanges, cmp.Summary)
			}
		}
	}

	t.Run("tejonmap_lab_mssql", func(t *testing.T) {
		runServerCheck(t, SaveServerRequest{
			Name:            "Lab MSSQL",
			Engine:          storage.EngineMSSQL,
			Host:            "127.0.0.1",
			Port:            14333,
			DefaultDB:       "master",
			AuthMode:        storage.AuthSQL,
			Username:        mssqlUser,
			TLSMode:         storage.TLSTrue,
			TrustServerCert: true,
		}, mssqlPass, 5)
	})

	t.Run("tejonmap_lab_pg", func(t *testing.T) {
		runServerCheck(t, SaveServerRequest{
			Name:      "Lab PG",
			Engine:    storage.EnginePostgres,
			Host:      "127.0.0.1",
			Port:      15432,
			DefaultDB: "postgres",
			AuthMode:  storage.AuthPGPassword,
			Username:  pgUser,
			TLSMode:   storage.TLSDisable,
		}, pgPass, 4)
	})
}
