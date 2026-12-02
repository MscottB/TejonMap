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
