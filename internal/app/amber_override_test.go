package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

type amberFakeScanner struct {
	*fakeScanner
	mu       sync.Mutex
	auditErr error
	metaErr  error
}

func (a *amberFakeScanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	a.mu.Lock()
	err := a.auditErr
	a.mu.Unlock()
	if err != nil {
		return scanner.AuditReport{}, err
	}
	return a.fakeScanner.TestAndAudit(ctx, cfg)
}

func (a *amberFakeScanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	a.mu.Lock()
	err := a.metaErr
	a.mu.Unlock()
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	return a.fakeScanner.ScanServerMeta(ctx, cfg)
}

func newAmberAuditReport(issues ...scanner.AuditIssue) scanner.AuditReport {
	if len(issues) == 0 {
		issues = []scanner.AuditIssue{
			{
				Code:     "EXCESSIVE_SERVER_ROLE",
				Severity: "amber",
				Message:  `Login belongs to privileged server role "sysadmin"`,
			},
		}
	}
	return scanner.AuditReport{
		Status:        storage.AuditAmber,
		EngineVersion: "16.0.1000.6",
		EngineEdition: "Enterprise Edition",
		Issues:        issues,
	}
}

func saveAndAuditAmberServer(t *testing.T, h *testHarness, name string) ServerView {
	t.Helper()
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         name,
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "elevated_ops",
		Password:     "SuperSecret!123",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer(%s): %v", name, err)
	}
	rep, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil {
		t.Fatalf("TestAndAuditServer(%s): %v", name, err)
	}
	if rep.Status != storage.AuditAmber {
		t.Fatalf("expected AuditAmber for %s, got %q", name, rep.Status)
	}
	return srv
}

func assertServerOverrideClearedInDB(t *testing.T, store *storage.Store, serverID string) {
	t.Helper()
	rec, err := store.GetServer(context.Background(), serverID)
	if err != nil {
		t.Fatalf("GetServer(%s): %v", serverID, err)
	}
	if rec.ROOverrideAllowed ||
		rec.ROOverrideMode != "" ||
		rec.ROOverrideExpiresAt != "" ||
		rec.ROOverrideReason != "" ||
		rec.ROOverrideTicket != "" ||
		rec.ROOverrideActor != "" ||
		rec.ROOverrideAcceptedAt != "" ||
		rec.ROOverrideAuditCodes != "" {
		t.Fatalf("expected all ROOverride* fields cleared in DB, got %+v", rec)
	}
}

func assertAuditEventExists(t *testing.T, svc *Service, serverID, eventType, wantSeverity string) storage.SecurityAuditRecord {
	t.Helper()
	page, err := svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  serverID,
		EventType: eventType,
		Limit:     50,
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog(%s/%s): %v", serverID, eventType, err)
	}
	if page.Total == 0 || len(page.Entries) == 0 {
		t.Fatalf("expected at least 1 audit event %q for server %s, got 0", eventType, serverID)
	}
	got := page.Entries[0]
	if wantSeverity != "" && got.Severity != wantSeverity {
		t.Fatalf("audit event %q severity = %q, want %q", eventType, got.Severity, wantSeverity)
	}
	return got
}

func TestSaveServerCannotDirectlyEnableROOverride(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(),
	}
	h := newTestHarness(t, fake)

	// 1. Creation with ROOverrideAllowed=true must ignore the flag.
	created, err := h.svc.SaveServer(SaveServerRequest{
		Name:              "SQL-DIRECT-BLOCK",
		Engine:            storage.EngineMSSQL,
		Host:              "10.20.0.11",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "sa_ops",
		Password:          "pw-1",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer create: %v", err)
	}
	if created.ROOverrideAllowed {
		t.Fatalf("SaveServer creation must never activate ROOverrideAllowed")
	}
	assertServerOverrideClearedInDB(t, h.store, created.ID)

	// 2. Audit as AMBER, then call SaveServer updating Name with ROOverrideAllowed=true -> still false.
	if _, err := h.svc.TestAndAuditServer(created.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	updated, err := h.svc.SaveServer(SaveServerRequest{
		ID:                created.ID,
		Name:              "SQL-DIRECT-BLOCK-2",
		Engine:            created.Engine,
		Host:              created.Host,
		Port:              created.Port,
		DefaultDB:         created.DefaultDB,
		AuthMode:          created.AuthMode,
		Username:          created.Username,
		TLSMode:           created.TLSMode,
		TrustServerCert:   created.TrustServerCert,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer update metadata: %v", err)
	}
	if updated.ROOverrideAllowed {
		t.Fatalf("SaveServer update must never activate ROOverrideAllowed")
	}
	assertServerOverrideClearedInDB(t, h.store, created.ID)

	// 3. Grant override through GrantAmberOverride, then verify non-connection edit preserves it.
	granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               created.ID,
		ConfirmServerName:      updated.Name,
		DurationMode:           "24h",
		Reason:                 "Catalog inspection during INC-1001 maintenance",
		TicketID:               "INC-1001",
		ResponsibilityAccepted: true,
	})
	if err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}
	if !granted.ROOverrideAllowed || granted.ROOverrideMode != "24h" {
		t.Fatalf("expected active 24h override, got %+v", granted)
	}

	renamed, err := h.svc.SaveServer(SaveServerRequest{
		ID:                created.ID,
		Name:              "SQL-RENAMED-PRESERVE",
		Engine:            created.Engine,
		Host:              created.Host,
		Port:              created.Port,
		DefaultDB:         created.DefaultDB,
		AuthMode:          created.AuthMode,
		Username:          created.Username,
		TLSMode:           created.TLSMode,
		TrustServerCert:   created.TrustServerCert,
		SavePassword:      true,
		ROOverrideAllowed: false,
	})
	if err != nil {
		t.Fatalf("SaveServer rename while override active: %v", err)
	}
	if !renamed.ROOverrideAllowed || renamed.ROOverrideMode != "24h" || renamed.ROOverrideTicket != "INC-1001" {
		t.Fatalf("expected metadata-only SaveServer to preserve active override, got %+v", renamed)
	}

	// 4. Changing connection target (Host) clears all ROOverride* fields and logs amber_override_revoked_manual.
	hostChanged, err := h.svc.SaveServer(SaveServerRequest{
		ID:                created.ID,
		Name:              renamed.Name,
		Engine:            created.Engine,
		Host:              "10.20.0.99",
		Port:              created.Port,
		DefaultDB:         created.DefaultDB,
		AuthMode:          created.AuthMode,
		Username:          created.Username,
		Password:          "pw-2",
		TLSMode:           created.TLSMode,
		TrustServerCert:   created.TrustServerCert,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer connectionChanged: %v", err)
	}
	if hostChanged.ROOverrideAllowed || hostChanged.ROOverrideExpired {
		t.Fatalf("expected connectionChanged to clear override, got %+v", hostChanged)
	}
	assertServerOverrideClearedInDB(t, h.store, created.ID)
	assertAuditEventExists(t, h.svc, created.ID, "amber_override_revoked_manual", "info")

	// 5. Re-audit & grant, then verify explicit RevokeAmberOverride clears everything and logs manual revocation.
	if _, err := h.svc.TestAndAuditServer(created.ID, ""); err != nil {
		t.Fatalf("re-audit: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               created.ID,
		ConfirmServerName:      renamed.Name,
		DurationMode:           "7d",
		Reason:                 "Scheduled weekly metadata discovery window",
		TicketID:               "CHG-202",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("second GrantAmberOverride: %v", err)
	}
	revoked, err := h.svc.RevokeAmberOverride(created.ID)
	if err != nil {
		t.Fatalf("RevokeAmberOverride: %v", err)
	}
	if revoked.ROOverrideAllowed || revoked.ROOverrideExpired || len(revoked.ROOverrideAuditCodes) != 0 {
		t.Fatalf("expected clean ServerView after RevokeAmberOverride, got %+v", revoked)
	}
	assertServerOverrideClearedInDB(t, h.store, created.ID)
	page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  created.ID,
		EventType: "amber_override_revoked_manual",
	})
	if err != nil || page.Total != 2 {
		t.Fatalf("expected 2 amber_override_revoked_manual events, got total=%d err=%v", page.Total, err)
	}
}

func TestLegacyPermanentOverrideFailsClosed(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(),
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
		},
	}
	h := newTestHarness(t, fake)
	srv := saveAndAuditAmberServer(t, h, "SQL-LEGACY-OVERRIDE")

	// Simulate an upgraded v2.1.x SQLite row where ro_override_allowed=1 but ro_override_mode='' and expires_at=''.
	rawDB, err := sql.Open("sqlite", filepath.Join(h.dir, "tejonmap.db"))
	if err != nil {
		t.Fatalf("sql.Open raw sqlite: %v", err)
	}
	defer rawDB.Close()

	if _, err := rawDB.Exec(`UPDATE servers SET ro_override_allowed = 1, ro_override_mode = '', ro_override_expires_at = '' WHERE id = ?`, srv.ID); err != nil {
		t.Fatalf("seed legacy override in sqlite: %v", err)
	}

	servers, err := h.svc.ListServers()
	if err != nil || len(servers) != 1 {
		t.Fatalf("ListServers: len=%d err=%v", len(servers), err)
	}
	if servers[0].ROOverrideAllowed {
		t.Fatalf("legacy permanent override must yield ROOverrideAllowed=false in ServerView")
	}
	if !servers[0].ROOverrideExpired {
		t.Fatalf("legacy permanent override must yield ROOverrideExpired=true in ServerView")
	}

	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatalf("expected StartScan to reject legacy permanent override")
	}
	if fake.metaCalls != 0 {
		t.Fatalf("expected 0 ScanServerMeta calls for legacy permanent override, got %d", fake.metaCalls)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
	assertAuditEventExists(t, h.svc, srv.ID, "amber_override_expired", "warning")

	// Also fail closed when ro_override_mode/expires_at look valid but ro_override_audit_codes is empty or malformed.
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("re-audit: %v", err)
	}
	if _, err := rawDB.Exec(
		`UPDATE servers SET ro_override_allowed = 1, ro_override_mode = '24h', ro_override_expires_at = '2099-01-01T00:00:00Z', ro_override_audit_codes = 'not-json' WHERE id = ?`,
		srv.ID,
	); err != nil {
		t.Fatalf("seed malformed audit_codes row: %v", err)
	}
	servers2, err := h.svc.ListServers()
	if err != nil || len(servers2) != 1 {
		t.Fatalf("ListServers malformed audit_codes: len=%d err=%v", len(servers2), err)
	}
	if servers2[0].ROOverrideAllowed || !servers2[0].ROOverrideExpired {
		t.Fatalf("expected malformed ROOverrideAuditCodes to fail closed as ROOverrideAllowed=false, ROOverrideExpired=true, got %+v", servers2[0])
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatalf("expected StartScan to reject malformed ROOverrideAuditCodes")
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
}

func TestGrantAmberOverrideValidationMatrix(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(),
	}
	h := newTestHarness(t, fake)

	// 1. Unaudited server (AuditNone) rejected.
	srvNone, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-NONE",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.0.20",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "ro",
		Password:     "pw",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer none: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvNone.ID,
		ConfirmServerName:      "SQL-NONE",
		DurationMode:           "24h",
		Reason:                 "Valid reason for test",
		ResponsibilityAccepted: true,
	}); err == nil {
		t.Fatalf("expected AuditNone server to be rejected")
	}

	// 2. AuditGreen and AuditRed servers rejected.
	fake.serverAudit = scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0"}
	if _, err := h.svc.TestAndAuditServer(srvNone.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer green: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvNone.ID,
		ConfirmServerName:      "SQL-NONE",
		DurationMode:           "24h",
		Reason:                 "Valid reason for green",
		ResponsibilityAccepted: true,
	}); err == nil {
		t.Fatalf("expected AuditGreen server to be rejected")
	}

	fake.serverAudit = scanner.AuditReport{
		Status:        storage.AuditRed,
		EngineVersion: "16.0",
		Issues:        []scanner.AuditIssue{{Code: "MISSING_VIEW_SERVER_STATE", Severity: "red", Message: "missing"}},
	}
	if _, err := h.svc.TestAndAuditServer(srvNone.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer red: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvNone.ID,
		ConfirmServerName:      "SQL-NONE",
		DurationMode:           "24h",
		Reason:                 "Valid reason for red",
		ResponsibilityAccepted: true,
	}); err == nil {
		t.Fatalf("expected AuditRed server to be rejected")
	}

	// 3. Switch to AuditAmber and verify input validation rules.
	fake.serverAudit = newAmberAuditReport()
	srvAmber := saveAndAuditAmberServer(t, h, "SQL-MATRIX")

	cases := []struct {
		name string
		req  GrantAmberOverrideRequest
	}{
		{
			name: "mismatched_server_name",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "sql-matrix",
				DurationMode:           "24h",
				Reason:                 "Valid reason text",
				ResponsibilityAccepted: true,
			},
		},
		{
			name: "responsibility_not_accepted",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "SQL-MATRIX",
				DurationMode:           "24h",
				Reason:                 "Valid reason text",
				ResponsibilityAccepted: false,
			},
		},
		{
			name: "reason_under_8_runes",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "SQL-MATRIX",
				DurationMode:           "24h",
				Reason:                 "  áéíóú12  ",
				ResponsibilityAccepted: true,
			},
		},
		{
			name: "reason_over_500_runes",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "SQL-MATRIX",
				DurationMode:           "24h",
				Reason:                 strings.Repeat("a", 501),
				ResponsibilityAccepted: true,
			},
		},
		{
			name: "ticket_over_64_runes",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "SQL-MATRIX",
				DurationMode:           "24h",
				Reason:                 "Valid reason text",
				TicketID:               strings.Repeat("T", 65),
				ResponsibilityAccepted: true,
			},
		},
		{
			name: "invalid_duration_mode",
			req: GrantAmberOverrideRequest{
				ServerID:               srvAmber.ID,
				ConfirmServerName:      "SQL-MATRIX",
				DurationMode:           "permanent",
				Reason:                 "Valid reason text",
				ResponsibilityAccepted: true,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := h.svc.GrantAmberOverride(tc.req); err == nil {
				t.Fatalf("expected GrantAmberOverride(%s) to fail", tc.name)
			}
			assertServerOverrideClearedInDB(t, h.store, srvAmber.ID)
		})
	}

	// 4. RequireTicketForAmber blocks missing ticket, allows when ticket is supplied.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:                true,
		Source:                policy.SourceFile,
		RequireTicketForAmber: true,
	}))
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvAmber.ID,
		ConfirmServerName:      "SQL-MATRIX",
		DurationMode:           "single_scan",
		Reason:                 "Emergency catalog review",
		TicketID:               "   ",
		ResponsibilityAccepted: true,
	}); err == nil {
		t.Fatalf("expected RequireTicketForAmber to reject empty ticket")
	}

	viewOK, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvAmber.ID,
		ConfirmServerName:      "SQL-MATRIX",
		DurationMode:           "single_scan",
		Reason:                 "Emergency catalog review",
		TicketID:               "INC-8899",
		ResponsibilityAccepted: true,
	})
	if err != nil {
		t.Fatalf("expected GrantAmberOverride with ticket to pass: %v", err)
	}
	if !viewOK.ROOverrideAllowed || viewOK.ROOverrideMode != "single_scan" || viewOK.ROOverrideTicket != "INC-8899" {
		t.Fatalf("unexpected granted view: %+v", viewOK)
	}
	if len(viewOK.ROOverrideAuditCodes) != 1 || !strings.HasPrefix(viewOK.ROOverrideAuditCodes[0], "EXCESSIVE_SERVER_ROLE|") {
		t.Fatalf("expected canonical ROOverrideAuditCodes, got %+v", viewOK.ROOverrideAuditCodes)
	}
	assertAuditEventExists(t, h.svc, srvAmber.ID, "amber_override_granted", "warning")

	// 5. Raw SQLite stores ro_override_reason, ro_override_ticket, ro_override_actor encrypted at rest.
	rawDB, err := sql.Open("sqlite", filepath.Join(h.dir, "tejonmap.db"))
	if err != nil {
		t.Fatalf("sql.Open raw: %v", err)
	}
	defer rawDB.Close()
	var rawReason, rawTicket, rawActor string
	if err := rawDB.QueryRow(`SELECT ro_override_reason, ro_override_ticket, ro_override_actor FROM servers WHERE id = ?`, srvAmber.ID).Scan(&rawReason, &rawTicket, &rawActor); err != nil {
		t.Fatalf("query raw override columns: %v", err)
	}
	for col, v := range map[string]string{"ro_override_reason": rawReason, "ro_override_ticket": rawTicket, "ro_override_actor": rawActor} {
		if !strings.HasPrefix(v, "enc:v1:") {
			t.Fatalf("expected %s encrypted with enc:v1:, got %q", col, v)
		}
	}

	// 6. BlockAmberOverride blocks BOTH GrantAmberOverride and StartScan, recording amber_override_denied_policy.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:             true,
		Source:             policy.SourceRegistry,
		BlockAmberOverride: true,
	}))
	if _, err := h.svc.StartScan(srvAmber.ID, ""); err == nil {
		t.Fatalf("expected StartScan blocked when BlockAmberOverride=true even with pre-existing override")
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srvAmber.ID,
		ConfirmServerName:      "SQL-MATRIX",
		DurationMode:           "24h",
		Reason:                 "Should be blocked by IT policy",
		TicketID:               "INC-9000",
		ResponsibilityAccepted: true,
	}); err == nil {
		t.Fatalf("expected GrantAmberOverride blocked when BlockAmberOverride=true")
	}
	deniedPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvAmber.ID,
		EventType: "amber_override_denied_policy",
	})
	if err != nil || deniedPage.Total != 2 {
		t.Fatalf("expected 2 amber_override_denied_policy events, got total=%d err=%v", deniedPage.Total, err)
	}
	if deniedPage.Entries[0].Severity != "warning" {
		t.Fatalf("expected warning severity on amber_override_denied_policy, got %q", deniedPage.Entries[0].Severity)
	}

	// 7. Locked vault rejects GrantAmberOverride / RevokeAmberOverride.
	if err := h.svc.SetMasterPassphrase("lock-check"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{ServerID: srvAmber.ID}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on GrantAmberOverride, got %v", err)
	}
	if _, err := h.svc.RevokeAmberOverride(srvAmber.ID); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on RevokeAmberOverride, got %v", err)
	}
}

func TestSingleScanOverrideConsumedAfterScan(t *testing.T) {
	grantSingle := func(t *testing.T, svc *Service, srv ServerView) {
		t.Helper()
		if _, err := svc.GrantAmberOverride(GrantAmberOverrideRequest{
			ServerID:               srv.ID,
			ConfirmServerName:      srv.Name,
			DurationMode:           "single_scan",
			Reason:                 "One-time catalog extraction for ticket",
			TicketID:               "CHG-301",
			ResponsibilityAccepted: true,
		}); err != nil {
			t.Fatalf("GrantAmberOverride(single_scan): %v", err)
		}
	}

	t.Run("consumed_on_completed_and_second_scan_blocked", func(t *testing.T) {
		fake := &fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: newAmberAuditReport(),
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"AppDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T1", ObjectType: "table"}}},
			},
		}
		h := newTestHarness(t, fake)
		srv := saveAndAuditAmberServer(t, h, "SQL-SINGLE-OK")
		grantSingle(t, h.svc, srv)

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("first StartScan: %v", err)
		}
		done := h.waitForScanDone(t, 5*time.Second)
		if done.Status != "completed" {
			t.Fatalf("expected completed, got %q (%s)", done.Status, done.ErrorMessage)
		}

		assertServerOverrideClearedInDB(t, h.store, srv.ID)
		assertAuditEventExists(t, h.svc, srv.ID, "amber_override_consumed_single_scan", "info")

		if _, err := h.svc.StartScan(srv.ID, ""); err == nil || err.Error() != msg(h.svc.currentLocale(), "scan.blocked_amber") {
			t.Fatalf("expected second StartScan to block after single_scan consumed, got %v", err)
		}
	})

	t.Run("consumed_on_partial_scan", func(t *testing.T) {
		fake := &fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: newAmberAuditReport(),
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{
					{Name: "AppDB", State: "ONLINE", Accessible: true},
					{Name: "DeniedDB", State: "ONLINE", Accessible: true},
				},
			},
			dbAudits: map[string]scanner.AuditReport{
				"DeniedDB": {
					Status: storage.AuditRed,
					Issues: []scanner.AuditIssue{{Code: "MISSING_DB_CONNECT", Severity: "red", Message: "denied"}},
				},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{
				"AppDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T1", ObjectType: "table"}}},
			},
		}
		h := newTestHarness(t, fake)
		srv := saveAndAuditAmberServer(t, h, "SQL-SINGLE-PARTIAL")
		grantSingle(t, h.svc, srv)

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan: %v", err)
		}
		done := h.waitForScanDone(t, 5*time.Second)
		if done.Status != "partial" {
			t.Fatalf("expected partial scan, got %q (%s)", done.Status, done.ErrorMessage)
		}

		assertServerOverrideClearedInDB(t, h.store, srv.ID)
		assertAuditEventExists(t, h.svc, srv.ID, "amber_override_consumed_single_scan", "info")
		if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
			t.Fatalf("expected second StartScan blocked after partial single_scan")
		}
	})

	t.Run("consumed_on_failed_scan", func(t *testing.T) {
		fake := &amberFakeScanner{
			fakeScanner: &fakeScanner{
				engine:      storage.EngineMSSQL,
				serverAudit: newAmberAuditReport(),
			},
			metaErr: errors.New("simulated network drop during meta scan"),
		}
		h := newTestHarness(t, fake)
		srv := saveAndAuditAmberServer(t, h, "SQL-SINGLE-FAIL")
		grantSingle(t, h.svc, srv)

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan: %v", err)
		}
		done := h.waitForScanDone(t, 5*time.Second)
		if done.Status != "failed" {
			t.Fatalf("expected failed scan, got %q", done.Status)
		}

		assertServerOverrideClearedInDB(t, h.store, srv.ID)
		assertAuditEventExists(t, h.svc, srv.ID, "amber_override_consumed_single_scan", "info")
		if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
			t.Fatalf("expected second StartScan blocked after failed single_scan")
		}
	})

	t.Run("consumed_on_cancelled_scan", func(t *testing.T) {
		startedCh := make(chan string, 2)
		fake := &fakeScanner{
			engine:        storage.EngineMSSQL,
			serverAudit:   newAmberAuditReport(),
			startedDBScan: startedCh,
			scanDelay:     400 * time.Millisecond,
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{{Name: "SlowDB", State: "ONLINE", Accessible: true}},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{"SlowDB": {}},
		}
		h := newTestHarness(t, fake)
		srv := saveAndAuditAmberServer(t, h, "SQL-SINGLE-CANCEL")
		grantSingle(t, h.svc, srv)

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan: %v", err)
		}
		<-startedCh
		if err := h.svc.CancelScan(srv.ID); err != nil {
			t.Fatalf("CancelScan: %v", err)
		}
		done := h.waitForScanDone(t, 5*time.Second)
		if done.Status != "cancelled" {
			t.Fatalf("expected cancelled scan, got %q", done.Status)
		}

		assertServerOverrideClearedInDB(t, h.store, srv.ID)
		assertAuditEventExists(t, h.svc, srv.ID, "amber_override_consumed_single_scan", "info")
		if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
			t.Fatalf("expected second StartScan blocked after cancelled single_scan")
		}
	})

	t.Run("consumed_when_cancelled_by_lock_vault", func(t *testing.T) {
		startedCh := make(chan string, 2)
		fake := &fakeScanner{
			engine:        storage.EngineMSSQL,
			serverAudit:   newAmberAuditReport(),
			startedDBScan: startedCh,
			scanDelay:     500 * time.Millisecond,
			meta: scanner.ServerMeta{
				Databases: []scanner.DatabaseInfo{{Name: "SlowDB", State: "ONLINE", Accessible: true}},
			},
			dbSnaps: map[string]scanner.DatabaseSnapshot{"SlowDB": {}},
		}
		h := newTestHarness(t, fake)
		const vaultPass = "lock-vault-single-scan-pass"
		if err := h.svc.SetMasterPassphrase(vaultPass); err != nil {
			t.Fatalf("SetMasterPassphrase: %v", err)
		}

		srv := saveAndAuditAmberServer(t, h, "SQL-SINGLE-LOCK")
		grantSingle(t, h.svc, srv)

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan: %v", err)
		}
		<-startedCh

		if err := h.svc.LockVault(); err != nil {
			t.Fatalf("LockVault: %v", err)
		}
		done := h.waitForScanDone(t, 5*time.Second)
		if done.Status != "cancelled" {
			t.Fatalf("expected cancelled scan on LockVault, got %q (%s)", done.Status, done.ErrorMessage)
		}

		if err := h.svc.UnlockVault(vaultPass); err != nil {
			t.Fatalf("UnlockVault: %v", err)
		}
		views, err := h.svc.ListServers()
		if err != nil || len(views) != 1 {
			t.Fatalf("ListServers after UnlockVault: len=%d err=%v", len(views), err)
		}
		if views[0].ROOverrideAllowed || views[0].ROOverrideExpired || views[0].ROOverrideMode != "" {
			t.Fatalf("expected single_scan override cleared after LockVault cancellation, got %+v", views[0])
		}
		assertServerOverrideClearedInDB(t, h.store, srv.ID)
		assertAuditEventExists(t, h.svc, srv.ID, "scan_cancelled", "info")
		assertAuditEventExists(t, h.svc, srv.ID, "amber_override_consumed_single_scan", "info")

		ver, err := h.svc.VerifySecurityAuditLog()
		if err != nil || !ver.Valid {
			t.Fatalf("expected valid security audit chain after LockVault cancellation, got %+v err=%v", ver, err)
		}
		if _, err := h.svc.StartScan(srv.ID, ""); err == nil || err.Error() != msg(h.svc.currentLocale(), "scan.blocked_amber") {
			t.Fatalf("expected second StartScan blocked after LockVault cancellation, got %v", err)
		}
	})
}

func TestExpiredOverrideAutoRevokesOnStartScan(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(),
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
		},
	}
	h := newTestHarness(t, fake)

	clock := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	h.svc.now = func() time.Time { return clock }

	srv := saveAndAuditAmberServer(t, h, "SQL-EXPIRE-24H")
	granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Temporary 24h maintenance inspection",
		TicketID:               "CHG-400",
		ResponsibilityAccepted: true,
	})
	if err != nil {
		t.Fatalf("GrantAmberOverride(24h): %v", err)
	}
	if !granted.ROOverrideAllowed || granted.ROOverrideExpired {
		t.Fatalf("expected active non-expired override at t=0, got %+v", granted)
	}

	// Advance clock by 25 hours -> view fails closed immediately, and StartScan auto-revokes & blocks.
	clock = clock.Add(25 * time.Hour)
	views, err := h.svc.ListServers()
	if err != nil || len(views) != 1 {
		t.Fatalf("ListServers: len=%d err=%v", len(views), err)
	}
	if views[0].ROOverrideAllowed || !views[0].ROOverrideExpired {
		t.Fatalf("expected ROOverrideAllowed=false and ROOverrideExpired=true after +25h, got %+v", views[0])
	}

	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatalf("expected StartScan to block expired 24h override")
	}
	if fake.metaCalls != 0 {
		t.Fatalf("expected 0 ScanServerMeta calls for expired override, got %d", fake.metaCalls)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
	assertAuditEventExists(t, h.svc, srv.ID, "amber_override_expired", "warning")
}

func TestIntraCategoryPrivilegeEscalationRevokesOverride(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(scanner.AuditIssue{
			Code:     "EXCESSIVE_SERVER_ROLE",
			Severity: "amber",
			Message:  `Login belongs to privileged server role "dbcreator"`,
		}),
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Items", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv := saveAndAuditAmberServer(t, h, "SQL-ESCALATE")

	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Approved only for dbcreator during deployment",
		TicketID:               "CHG-500",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}

	// Scan with unchanged dbcreator issue succeeds.
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("initial StartScan with approved dbcreator: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed initial scan, got %q", done.Status)
	}

	// Escalate privilege within the SAME AuditIssue.Code category: dbcreator -> sysadmin.
	fake.mu.Lock()
	fake.metaCalls = 0
	fake.serverAudit = newAmberAuditReport(scanner.AuditIssue{
		Code:     "EXCESSIVE_SERVER_ROLE",
		Severity: "amber",
		Message:  `Login belongs to privileged server role "sysadmin"`,
	})
	fake.mu.Unlock()

	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatalf("expected StartScan to abort when privilege escalated from dbcreator to sysadmin")
	}
	if fake.metaCalls != 0 {
		t.Fatalf("expected 0 ScanServerMeta calls after escalation, got %d", fake.metaCalls)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
	ev := assertAuditEventExists(t, h.svc, srv.ID, "amber_override_revoked_escalation", "critical")
	if !strings.Contains(ev.DetailsJSON, "sysadmin") {
		t.Fatalf("expected escalated privilege fingerprint in details_json, got %s", ev.DetailsJSON)
	}
}

func TestScanAndAuditLifecycleEventsAndStrictTLS(t *testing.T) {
	t.Run("lifecycle_audit_events_for_all_outcomes", func(t *testing.T) {
		startedCh := make(chan string, 4)
		fake := &amberFakeScanner{
			fakeScanner: &fakeScanner{
				engine:        storage.EngineMSSQL,
				serverAudit:   scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"},
				startedDBScan: startedCh,
				meta: scanner.ServerMeta{
					Databases: []scanner.DatabaseInfo{{Name: "CoreDB", State: "ONLINE", Accessible: true}},
				},
				dbSnaps: map[string]scanner.DatabaseSnapshot{
					"CoreDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Ledger", ObjectType: "table"}}},
				},
			},
		}
		h := newTestHarness(t, fake)

		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:         "SQL-LIFECYCLE",
			Engine:       storage.EngineMSSQL,
			Host:         "10.20.0.50",
			Port:         1433,
			DefaultDB:    "master",
			AuthMode:     storage.AuthSQL,
			Username:     "tejon_ro",
			Password:     "pw",
			TLSMode:      storage.TLSTrue,
			SavePassword: true,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}

		// 1. TestAndAuditServer emits preflight_audit (info for green, warning for red).
		if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
			t.Fatalf("TestAndAuditServer green: %v", err)
		}
		assertAuditEventExists(t, h.svc, srv.ID, "preflight_audit", "info")

		// 2. Completed scan -> scan_started (info) + scan_completed (info).
		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan completed: %v", err)
		}
		if done := h.waitForScanDone(t, 5*time.Second); done.Status != "completed" {
			t.Fatalf("expected completed, got %q", done.Status)
		}
		assertAuditEventExists(t, h.svc, srv.ID, "scan_started", "info")
		assertAuditEventExists(t, h.svc, srv.ID, "scan_completed", "info")

		// 3. Partial scan (AuditRed) -> preflight_audit (warning) + scan_partial (warning).
		fake.fakeScanner.mu.Lock()
		fake.fakeScanner.serverAudit = scanner.AuditReport{
			Status:        storage.AuditRed,
			EngineVersion: "16.0.1000.6",
			Issues:        []scanner.AuditIssue{{Code: "MISSING_VIEW_SERVER_STATE", Severity: "red", Message: "missing"}},
		}
		fake.fakeScanner.mu.Unlock()
		h.mu.Lock()
		h.events = nil
		h.mu.Unlock()

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan partial: %v", err)
		}
		if done := h.waitForScanDone(t, 5*time.Second); done.Status != "partial" {
			t.Fatalf("expected partial, got %q", done.Status)
		}
		assertAuditEventExists(t, h.svc, srv.ID, "preflight_audit", "warning")
		assertAuditEventExists(t, h.svc, srv.ID, "scan_partial", "warning")

		// 4. Failed scan -> scan_failed (warning).
		fake.mu.Lock()
		fake.metaErr = errors.New("connection lost")
		fake.mu.Unlock()
		fake.fakeScanner.mu.Lock()
		fake.fakeScanner.serverAudit = scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"}
		fake.fakeScanner.mu.Unlock()
		h.mu.Lock()
		h.events = nil
		h.mu.Unlock()

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan failed: %v", err)
		}
		if done := h.waitForScanDone(t, 5*time.Second); done.Status != "failed" {
			t.Fatalf("expected failed, got %q", done.Status)
		}
		assertAuditEventExists(t, h.svc, srv.ID, "scan_failed", "warning")

		// 5. Cancelled scan -> scan_cancelled (info).
		fake.mu.Lock()
		fake.metaErr = nil
		fake.mu.Unlock()
		fake.fakeScanner.mu.Lock()
		fake.fakeScanner.scanDelay = 400 * time.Millisecond
		fake.fakeScanner.mu.Unlock()
		h.mu.Lock()
		h.events = nil
		h.mu.Unlock()

		if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
			t.Fatalf("StartScan cancelled: %v", err)
		}
		<-startedCh
		if err := h.svc.CancelScan(srv.ID); err != nil {
			t.Fatalf("CancelScan: %v", err)
		}
		if done := h.waitForScanDone(t, 5*time.Second); done.Status != "cancelled" {
			t.Fatalf("expected cancelled, got %q", done.Status)
		}
		assertAuditEventExists(t, h.svc, srv.ID, "scan_cancelled", "info")

		ver, err := h.svc.VerifySecurityAuditLog()
		if err != nil || !ver.Valid {
			t.Fatalf("expected intact audit hash chain, got %+v err=%v", ver, err)
		}
	})

	t.Run("require_tls_strict_blocks_test_and_start_scan", func(t *testing.T) {
		fake := &fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		}
		h := newTestHarness(t, fake)

		// Save insecure servers BEFORE RequireTLSStrict policy becomes active.
		disallowed := []struct {
			name      string
			tlsMode   storage.TLSMode
			trustCert bool
		}{
			{name: "TLS-DISABLE", tlsMode: storage.TLSDisable, trustCert: false},
			{name: "TLS-LEGACY10", tlsMode: storage.TLSLegacyTLS10, trustCert: false},
			{name: "TLS-TRUST-CERT", tlsMode: storage.TLSTrue, trustCert: true},
		}
		ids := make([]string, 0, len(disallowed))
		for _, tc := range disallowed {
			srv, err := h.svc.SaveServer(SaveServerRequest{
				Name:            tc.name,
				Engine:          storage.EngineMSSQL,
				Host:            "10.20.0.60",
				Port:            1433,
				AuthMode:        storage.AuthSQL,
				Username:        "tejon_ro",
				Password:        "pw",
				TLSMode:         tc.tlsMode,
				TrustServerCert: tc.trustCert,
				SavePassword:    true,
			})
			if err != nil {
				t.Fatalf("SaveServer(%s): %v", tc.name, err)
			}
			ids = append(ids, srv.ID)
		}

		// Enable RequireTLSStrict and confirm both TestAndAuditServer and StartScan block without dialing scanner.
		h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
			Active:           true,
			Source:           policy.SourceRegistry,
			RequireTLSStrict: true,
		}))

		for i, id := range ids {
			if _, err := h.svc.TestAndAuditServer(id, ""); err == nil {
				t.Fatalf("expected TestAndAuditServer(%s) blocked by RequireTLSStrict", disallowed[i].name)
			}
			if _, err := h.svc.StartScan(id, ""); err == nil {
				t.Fatalf("expected StartScan(%s) blocked by RequireTLSStrict", disallowed[i].name)
			}
			page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
				ServerID:  id,
				EventType: "policy_blocked_action",
			})
			if err != nil || page.Total != 2 {
				t.Fatalf("expected 2 policy_blocked_action events for %s, got total=%d err=%v", disallowed[i].name, page.Total, err)
			}
			var details map[string]any
			if err := json.Unmarshal([]byte(page.Entries[0].DetailsJSON), &details); err != nil {
				t.Fatalf("unmarshal details: %v", err)
			}
			if details["policy_flag"] != "require_tls_strict" {
				t.Fatalf("expected policy_flag=require_tls_strict, got %+v", details)
			}
		}
		if fake.testCalls != 0 {
			t.Fatalf("expected 0 scanner TestAndAudit calls when blocked by RequireTLSStrict, got %d", fake.testCalls)
		}
	})
}

func TestPerDBAmberScanPromotesServerAndAllowsOverrideAndRescan(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "AppDB", State: "ONLINE", Accessible: true},
				{Name: "SalesDB", State: "ONLINE", Accessible: true},
			},
		},
		dbAudits: map[string]scanner.AuditReport{
			"AppDB": {
				Status: storage.AuditAmber,
				Issues: []scanner.AuditIssue{
					{
						Code:     "EXCESSIVE_DB_ROLE",
						Severity: "amber",
						Message:  `User belongs to write/admin role "db_owner" in AppDB`,
					},
				},
			},
			"SalesDB": {
				Status: storage.AuditAmber,
				Issues: []scanner.AuditIssue{
					{
						Code:     "EXCESSIVE_DB_ROLE",
						Severity: "amber",
						Message:  `User belongs to write/admin role "db_owner" in SalesDB`,
					},
				},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB":   {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Orders", ObjectType: "table"}}},
			"SalesDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Invoices", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-PERDB-AMBER",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.0.80",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "catalog_reader",
		Password:     "pw-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	rep, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil || rep.Status != storage.AuditGreen {
		t.Fatalf("initial TestAndAuditServer: status=%q err=%v", rep.Status, err)
	}

	// Scan #1 skips both AMBER DBs (0 scanned -> failed) and must promote server to AMBER with database_scan issues.
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("Scan #1 StartScan: %v", err)
	}
	done1 := h.waitForScanDone(t, 5*time.Second)
	if done1.Status != "failed" {
		t.Fatalf("expected Scan #1 failed when all DBs skipped for AMBER, got %q (%s)", done1.Status, done1.ErrorMessage)
	}

	views, err := h.svc.ListServers()
	if err != nil || len(views) != 1 {
		t.Fatalf("ListServers after Scan #1: len=%d err=%v", len(views), err)
	}
	if views[0].LastAuditStatus != storage.AuditAmber {
		t.Fatalf("expected server promoted to AuditAmber after per-DB AMBER skip, got %q", views[0].LastAuditStatus)
	}
	var promoted scanner.AuditReport
	if err := json.Unmarshal([]byte(views[0].LastAuditJSON), &promoted); err != nil {
		t.Fatalf("unmarshal promoted LastAuditJSON: %v", err)
	}
	if promoted.Status != storage.AuditAmber || len(promoted.Issues) != 2 {
		t.Fatalf("expected 2 per-DB AMBER issues persisted, got status=%q issues=%+v", promoted.Status, promoted.Issues)
	}

	// Granting 24h override succeeds against the promoted per-DB AMBER findings.
	granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Need catalog discovery across AppDB and SalesDB",
		TicketID:               "CHG-701",
		ResponsibilityAccepted: true,
	})
	if err != nil {
		t.Fatalf("GrantAmberOverride after per-DB promotion: %v", err)
	}
	if !granted.ROOverrideAllowed || len(granted.ROOverrideAuditCodes) != 2 {
		t.Fatalf("expected active override with 2 approved codes, got %+v", granted)
	}

	// Scan #2 calls TestAndAuditServer (engine still GREEN on master) -> must preserve database_scan issues + override and scan both DBs.
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("Scan #2 StartScan with active override: %v", err)
	}
	done2 := h.waitForScanDone(t, 5*time.Second)
	if done2.Status != "completed" || done2.DBCount != 2 {
		t.Fatalf("expected Scan #2 completed with 2 DBs, got status=%q dbCount=%d err=%s", done2.Status, done2.DBCount, done2.ErrorMessage)
	}

	// Scan #3 adds a NEW server-level AMBER privilege (sysadmin) -> must abort and revoke override.
	fake.mu.Lock()
	fake.metaCalls = 0
	fake.serverAudit = newAmberAuditReport(scanner.AuditIssue{
		Code:     "EXCESSIVE_SERVER_ROLE",
		Severity: "amber",
		Message:  `Login belongs to privileged server role "sysadmin"`,
	})
	fake.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatalf("expected Scan #3 aborted on new server-level AMBER privilege")
	}
	if fake.metaCalls != 0 {
		t.Fatalf("expected 0 meta calls on escalation abort, got %d", fake.metaCalls)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
	assertAuditEventExists(t, h.svc, srv.ID, "amber_override_revoked_escalation", "critical")

	// Re-audit back to GREEN on master, re-grant override, drop per-DB AMBER privileges, and run a full scan.
	fake.mu.Lock()
	fake.serverAudit = scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"}
	fake.mu.Unlock()
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer re-audit: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Re-scan after revoking db_owner",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("re-grant override: %v", err)
	}
	fake.mu.Lock()
	fake.dbAudits = map[string]scanner.AuditReport{}
	fake.mu.Unlock()
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("Scan #4 StartScan after removing per-DB AMBER: %v", err)
	}
	done4 := h.waitForScanDone(t, 5*time.Second)
	if done4.Status != "completed" {
		t.Fatalf("expected Scan #4 completed, got %q (%s)", done4.Status, done4.ErrorMessage)
	}
	viewsAfter, err := h.svc.ListServers()
	if err != nil || len(viewsAfter) != 1 {
		t.Fatalf("ListServers after Scan #4: len=%d err=%v", len(viewsAfter), err)
	}
	if viewsAfter[0].LastAuditStatus != storage.AuditGreen {
		t.Fatalf("expected server back to AuditGreen after stale per-DB issues cleared, got %q", viewsAfter[0].LastAuditStatus)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
}

func TestTestAndAuditServerSanitizesReportFieldsWithoutBreakingJSONOrEscalation(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: newAmberAuditReport(scanner.AuditIssue{
			Code:     "EXCESSIVE_DB_ROLE",
			Severity: "amber",
			Message:  `User with password='abc' belongs to "db_owner" and clave='123'`,
			Detail:   "token='secret-val' should not leak",
		}),
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Items", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv := saveAndAuditAmberServer(t, h, "SQL-SANITIZE-AUDIT")

	rep, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	if strings.Contains(rep.Issues[0].Message, "abc") || strings.Contains(rep.Issues[0].Message, "123") || strings.Contains(rep.Issues[0].Detail, "secret-val") {
		t.Fatalf("expected returned AuditReport fields sanitized, got %+v", rep.Issues[0])
	}
	rec, err := h.store.GetServer(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	var stored scanner.AuditReport
	if err := json.Unmarshal([]byte(rec.LastAuditJSON), &stored); err != nil {
		t.Fatalf("stored LastAuditJSON must remain valid JSON: %v (raw=%s)", err, rec.LastAuditJSON)
	}
	if stored.Issues[0].Message != rep.Issues[0].Message || stored.Issues[0].Detail != rep.Issues[0].Detail {
		t.Fatalf("stored report mismatch vs returned report: stored=%+v returned=%+v", stored.Issues[0], rep.Issues[0])
	}

	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Verify sanitized audit report does not cause false escalation",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan must not trigger false-positive escalation: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q (%s)", done.Status, done.ErrorMessage)
	}
}

func TestPerDBAmberOverrideDetectsNewDBPrivilegeAndRevokes(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "AppDB", State: "ONLINE", Accessible: true},
				{Name: "PayrollDB", State: "ONLINE", Accessible: true},
			},
		},
		dbAudits: map[string]scanner.AuditReport{
			"AppDB": {
				Status: storage.AuditAmber,
				Issues: []scanner.AuditIssue{{
					Code:     "EXCESSIVE_DB_ROLE",
					Severity: "amber",
					Message:  `User belongs to write/admin role "db_owner" in AppDB`,
				}},
			},
			"PayrollDB": {
				Status: storage.AuditAmber,
				Issues: []scanner.AuditIssue{{
					Code:     "EXCESSIVE_DB_ROLE",
					Severity: "amber",
					Message:  `User belongs to write/admin role "db_owner" in PayrollDB`,
				}},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB":     {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Items", ObjectType: "table"}}},
			"PayrollDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "Salaries", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-G6-ESC",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.0.81",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "cat_reader",
		Password:     "pw-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	// Seed approved AMBER issue ONLY for AppDB.
	h.svc.mergePerDBAmberFindings(h.store, srv.ID, []scanner.AuditIssue{{
		Code:     "EXCESSIVE_DB_ROLE",
		Severity: "amber",
		Message:  `User belongs to write/admin role "db_owner" in AppDB`,
		Scope:    auditIssueScopeDBScan,
		Database: "AppDB",
	}})
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Approved only for AppDB db_owner",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}

	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "partial" && done.Status != "failed" {
		t.Fatalf("expected non-completed status on per-DB escalation, got %q", done.Status)
	}
	assertServerOverrideClearedInDB(t, h.store, srv.ID)
	assertAuditEventExists(t, h.svc, srv.ID, "amber_override_revoked_escalation", "critical")

	fake.mu.Lock()
	scanned := append([]string(nil), fake.scannedDBs...)
	fake.mu.Unlock()
	for _, dbName := range scanned {
		if dbName == "PayrollDB" {
			t.Fatalf("PayrollDB must NOT be scanned after unapproved AMBER escalation; scanned=%v", scanned)
		}
	}
	rec, err := h.store.GetServer(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if !strings.Contains(rec.LastAuditJSON, "PayrollDB") {
		t.Fatalf("expected PayrollDB AMBER finding persisted in LastAuditJSON: %s", rec.LastAuditJSON)
	}

	// Server-level sysadmin/CONTROL SERVER override still scans DBs without false per-DB escalation.
	fake.mu.Lock()
	fake.scannedDBs = nil
	fake.serverAudit = newAmberAuditReport(scanner.AuditIssue{
		Code:     "EXCESSIVE_SERVER_ROLE",
		Severity: "amber",
		Message:  `Login belongs to privileged server role "sysadmin"`,
	})
	fake.mu.Unlock()
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer sysadmin: %v", err)
	}
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Sysadmin covers all databases during emergency discovery",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride sysadmin: %v", err)
	}
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan sysadmin: %v", err)
	}
	done2 := h.waitForScanDone(t, 5*time.Second)
	if done2.Status != "completed" || done2.DBCount != 2 {
		t.Fatalf("expected sysadmin override to complete both DBs, got status=%q dbCount=%d err=%s", done2.Status, done2.DBCount, done2.ErrorMessage)
	}
}

func TestRevokeAmberOverrideStopsInProgressScan(t *testing.T) {
	startedCh := make(chan string, 4)
	fake := &fakeScanner{
		engine:        storage.EngineMSSQL,
		serverAudit:   newAmberAuditReport(),
		scanDelay:     250 * time.Millisecond,
		startedDBScan: startedCh,
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "DB1", State: "ONLINE", Accessible: true},
				{Name: "DB2", State: "ONLINE", Accessible: true},
				{Name: "DB3", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"DB1": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T1", ObjectType: "table"}}},
			"DB2": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T2", ObjectType: "table"}}},
			"DB3": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T3", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv := saveAndAuditAmberServer(t, h, "SQL-G6-REVOKE-MIDSCAN")
	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Mid-scan manual revoke verification test",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}

	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	select {
	case first := <-startedCh:
		if first != "DB1" {
			t.Fatalf("expected DB1 to start first, got %q", first)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for DB1 scan start")
	}
	if _, err := h.svc.RevokeAmberOverride(srv.ID); err != nil {
		t.Fatalf("RevokeAmberOverride mid-scan: %v", err)
	}

	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "cancelled" {
		t.Fatalf("expected scan cancelled after mid-scan revoke, got %q (%s)", done.Status, done.ErrorMessage)
	}
	fake.mu.Lock()
	scanned := append([]string(nil), fake.scannedDBs...)
	fake.mu.Unlock()
	for _, dbName := range scanned {
		if dbName == "DB2" || dbName == "DB3" {
			t.Fatalf("expected DB2/DB3 skipped after mid-scan revoke, got scanned=%v", scanned)
		}
	}
}

func TestSelectiveScanPreservesUnauditedDBAmberFindings(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "AppDB", State: "ONLINE", Accessible: true},
				{Name: "SalesDB", State: "ONLINE", Accessible: true},
			},
		},
		dbAudits: map[string]scanner.AuditReport{
			"AppDB":   {Status: storage.AuditGreen},
			"SalesDB": {Status: storage.AuditGreen},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB": {Objects: []storage.DBObjectRecord{{SchemaName: "dbo", Name: "T1", ObjectType: "table"}}},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-G6-SELECTIVE",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.0.82",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "cat_reader",
		Password:     "pw-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	h.svc.mergePerDBAmberFindings(h.store, srv.ID, []scanner.AuditIssue{
		{
			Code:     "EXCESSIVE_DB_ROLE",
			Severity: "amber",
			Message:  `User belongs to write/admin role "db_owner" in AppDB`,
			Scope:    auditIssueScopeDBScan,
			Database: "AppDB",
		},
		{
			Code:     "EXCESSIVE_DB_ROLE",
			Severity: "amber",
			Message:  `User belongs to write/admin role "db_owner" in SalesDB`,
			Scope:    auditIssueScopeDBScan,
			Database: "SalesDB",
		},
	})

	if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Selective rescan test on AppDB only",
		ResponsibilityAccepted: true,
	}); err != nil {
		t.Fatalf("GrantAmberOverride: %v", err)
	}

	if _, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID:        srv.ID,
		TargetDatabases: []string{"AppDB"},
	}); err != nil {
		t.Fatalf("StartScanWithOptions: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected selective scan completed, got %q (%s)", done.Status, done.ErrorMessage)
	}

	rec, err := h.store.GetServer(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if rec.LastAuditStatus != storage.AuditAmber {
		t.Fatalf("expected server to stay AMBER because SalesDB was not audited, got %q (json=%s)", rec.LastAuditStatus, rec.LastAuditJSON)
	}
	if strings.Contains(rec.LastAuditJSON, "in AppDB") || !strings.Contains(rec.LastAuditJSON, "in SalesDB") {
		t.Fatalf("expected AppDB cleared and SalesDB preserved, got %s", rec.LastAuditJSON)
	}
}
