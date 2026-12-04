package app

import (
	"testing"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestAppStatusBuildInfoAndLocalePersistence(t *testing.T) {
	h := newTestHarness(t)

	status, err := h.svc.GetAppStatus()
	if err != nil {
		t.Fatalf("GetAppStatus: %v", err)
	}
	if status.AppVersion == "" {
		t.Fatalf("expected non-empty AppVersion")
	}
	if status.GitCommit == "" {
		t.Fatalf("expected non-empty GitCommit")
	}
	if status.Locale != "es" {
		t.Fatalf("default Locale = %q, want es", status.Locale)
	}

	norm, err := h.svc.SetLocale("en-US")
	if err != nil {
		t.Fatalf("SetLocale(en-US): %v", err)
	}
	if norm != "en" {
		t.Fatalf("SetLocale(en-US) = %q, want en", norm)
	}

	// Simulate fresh Service against the same SQLite store to verify DB persistence.
	restarted := NewService(h.store, h.vault, h.reg)
	reloadedStatus, err := restarted.GetAppStatus()
	if err != nil {
		t.Fatalf("restarted GetAppStatus: %v", err)
	}
	if reloadedStatus.Locale != "en" {
		t.Fatalf("persisted Locale = %q, want en", reloadedStatus.Locale)
	}

	fallback, err := restarted.SetLocale("not_valid!!")
	if err != nil {
		t.Fatalf("SetLocale(invalid): %v", err)
	}
	if fallback != "es" {
		t.Fatalf("invalid locale fallback = %q, want es", fallback)
	}
}

func TestScanRunnerEmitsEnglishMessagesWhenLocaleIsEN(t *testing.T) {
	sc := &fakeScanner{
		engine:      storage.EnginePostgres,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "appdb", Accessible: true}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"appdb": {Objects: []storage.DBObjectRecord{{SchemaName: "public", Name: "users", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, sc)
	if _, err := h.svc.SetLocale("en"); err != nil {
		t.Fatalf("SetLocale(en): %v", err)
	}

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:      "pg-en",
		Engine:    storage.EnginePostgres,
		Host:      "localhost",
		Port:      5432,
		DefaultDB: "postgres",
		AuthMode:  storage.AuthPGPassword,
		Username:  "tejon_ro",
		Password:  "pw",
		TLSMode:   storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}

	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("scan status = %q, err=%q", done.Status, done.ErrorMessage)
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	foundEnglish := false
	for _, ev := range h.events {
		if ev.name == "scan:progress" && len(ev.data) > 0 {
			if p, ok := ev.data[0].(ScanProgressEvent); ok && p.Message == "Scan completed" {
				foundEnglish = true
				break
			}
		}
	}
	if !foundEnglish {
		t.Fatalf("expected English scan:progress 'Scan completed' message, events=%+v", h.events)
	}
}

func TestBlockedAmberLocalizationAndListDatabaseCatalog(t *testing.T) {
	sc := &fakeScanner{
		engine: storage.EnginePostgres,
		serverAudit: scanner.AuditReport{
			Status: storage.AuditAmber,
			Issues: []scanner.AuditIssue{
				{Code: "EXCESSIVE_SERVER_ROLE", Severity: "amber", Message: "Role has SUPERUSER"},
			},
		},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "salesdb", Accessible: true}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"salesdb": {
				Objects: []storage.DBObjectRecord{
					{SchemaName: "public", Name: "orders", ObjectType: "table"},
				},
				Routines: []storage.RoutineRecord{
					{SchemaName: "public", Name: "sp_close_order", RoutineType: "procedure", Definition: "SELECT 1"},
				},
			},
		},
	}
	h := newTestHarness(t, sc)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:      "pg-amber-i18n",
		Engine:    storage.EnginePostgres,
		Host:      "localhost",
		Port:      5432,
		DefaultDB: "postgres",
		AuthMode:  storage.AuthPGPassword,
		Username:  "postgres",
		Password:  "pw",
		TLSMode:   storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	if _, err := h.svc.SetLocale("es"); err != nil {
		t.Fatalf("SetLocale(es): %v", err)
	}
	_, errEs := h.svc.StartScan(srv.ID, "")
	if errEs == nil || errEs.Error() != msg("es", "scan.blocked_amber") {
		t.Fatalf("es blocked error = %v, want %q", errEs, msg("es", "scan.blocked_amber"))
	}

	if _, err := h.svc.SetLocale("en"); err != nil {
		t.Fatalf("SetLocale(en): %v", err)
	}
	_, errEn := h.svc.StartScan(srv.ID, "")
	if errEn == nil || errEn.Error() != msg("en", "scan.blocked_amber") {
		t.Fatalf("en blocked error = %v, want %q", errEn, msg("en", "scan.blocked_amber"))
	}

	// Enable override via GrantAmberOverride, run scan, and verify ListDatabaseCatalog.
	if _, err := h.svc.TestAndAuditServer(srv.ID, "pw"); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "single_scan",
		Reason:                 "Approved catalog inspection for i18n test",
		ResponsibilityAccepted: true,
	})
	if err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride: view=%+v err=%v", granted, err)
	}
	if _, err := h.svc.StartScan(srv.ID, "pw"); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("scan status = %q, err=%q", done.Status, done.ErrorMessage)
	}

	dbs, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil || len(dbs) != 1 {
		t.Fatalf("ListServerDatabases = (%d, %v)", len(dbs), err)
	}
	catalog, err := h.svc.ListDatabaseCatalog(dbs[0].ID)
	if err != nil {
		t.Fatalf("ListDatabaseCatalog: %v", err)
	}
	if catalog.Database.Name != "salesdb" || len(catalog.Objects) != 1 || len(catalog.Routines) != 1 {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}
	if catalog.Routines[0].Definition != "" {
		t.Fatalf("expected metadata-only routine without decrypted definition")
	}
}
