package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type targetAwareFakeScanner struct {
	*fakeScanner
	mu           sync.Mutex
	auditsByDB   map[string]scanner.AuditReport
	errsByDB     map[string]error
	auditedDBLog []string
}

func newTargetAwareFakeScanner(engine storage.EngineKind, defaultReport scanner.AuditReport) *targetAwareFakeScanner {
	return &targetAwareFakeScanner{
		fakeScanner: &fakeScanner{
			engine:      engine,
			serverAudit: defaultReport,
			queryRes: scanner.ReadOnlyQueryResult{
				Columns: []string{"col1"},
				Rows:    [][]any{{"ROW_DATA_SENTINEL"}},
			},
			streamCols: []string{"col1"},
			streamRows: [][]any{{"ROW_DATA_SENTINEL"}},
		},
		auditsByDB: make(map[string]scanner.AuditReport),
		errsByDB:   make(map[string]error),
	}
}

func (f *targetAwareFakeScanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	f.fakeScanner.mu.Lock()
	f.fakeScanner.testCalls++
	f.fakeScanner.lastTestCfg = cfg
	defaultRep := f.fakeScanner.serverAudit
	f.fakeScanner.mu.Unlock()

	dbKey := strings.TrimSpace(cfg.DefaultDB)
	f.mu.Lock()
	f.auditedDBLog = append(f.auditedDBLog, dbKey)
	err := f.errsByDB[dbKey]
	rep, hasDB := f.auditsByDB[dbKey]
	f.mu.Unlock()

	if err != nil {
		return scanner.AuditReport{}, err
	}
	if !hasDB {
		rep = defaultRep
	}
	if rep.RecommendedROScript == "" {
		rep.RecommendedROScript = f.GenerateReadOnlyScript(cfg, rep)
	}
	return rep, nil
}

func TestAdHocBlocksSecondaryAmberDatabaseWhenServerGreen(t *testing.T) {
	fake := newTargetAwareFakeScanner(storage.EngineMSSQL, scanner.AuditReport{
		Status:        storage.AuditGreen,
		EngineVersion: "16.0.1000.6",
	})
	fake.auditsByDB["ERP_Prod"] = scanner.AuditReport{
		Status:        storage.AuditAmber,
		EngineVersion: "16.0.1000.6",
		Issues: []scanner.AuditIssue{
			{
				Code:     "EXCESSIVE_DB_ROLE",
				Severity: "amber",
				Message:  `User belongs to write/admin role "db_owner" in ERP_Prod`,
			},
		},
	}

	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-PROD",
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_reader",
		Password:     "ro-pass-123",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	rep, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil || rep.Status != storage.AuditGreen {
		t.Fatalf("TestAndAuditServer green expected, got status=%q err=%v", rep.Status, err)
	}

	// 1. Ad-hoc query against secondary DB "ERP_Prod" must fail citing ERP_Prod, never run SQL, and log adhoc_blocked_amber.
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "ERP_Prod",
		SQLText:      "SELECT TOP 10 * FROM dbo.Payroll",
	}); err == nil || !strings.Contains(err.Error(), "ERP_Prod") {
		t.Fatalf("expected ExecuteReadOnlyQuery blocked citing ERP_Prod, got %v", err)
	}

	// 2. Streaming export against secondary DB "ERP_Prod" must also fail citing ERP_Prod without opening save dialog or running SQL.
	dialogOpened := false
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		dialogOpened = true
		return filepath.Join(h.dir, "should-not-exist.csv"), nil
	})
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "ERP_Prod",
		SQLText:      "SELECT * FROM dbo.Payroll",
		Format:       "csv",
	}); err == nil || !strings.Contains(err.Error(), "ERP_Prod") {
		t.Fatalf("expected ExportReadOnlyQueryToFile blocked citing ERP_Prod, got %v", err)
	}
	if dialogOpened {
		t.Fatal("save dialog must not be opened when target DB pre-flight audit returns AMBER")
	}
	if fake.queryCalls != 0 {
		t.Fatalf("expected 0 SQL query executions when target DB is AMBER, got %d", fake.queryCalls)
	}

	page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srv.ID,
		EventType: "adhoc_blocked_amber",
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog: %v", err)
	}
	if page.Total != 2 || len(page.Entries) != 2 {
		t.Fatalf("expected 2 adhoc_blocked_amber audit entries, got total=%d len=%d", page.Total, len(page.Entries))
	}
	for _, entry := range page.Entries {
		if entry.Severity != "warning" || entry.DatabaseName != "ERP_Prod" {
			t.Fatalf("unexpected adhoc_blocked_amber entry: %+v", entry)
		}
		if !strings.Contains(entry.DetailsJSON, "EXCESSIVE_DB_ROLE") {
			t.Fatalf("expected issue code EXCESSIVE_DB_ROLE in details_json, got %s", entry.DetailsJSON)
		}
	}

	// 3. Query against default Green DB "master" still succeeds.
	res, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1 AS ok",
	})
	if err != nil || res.RowCount != 1 {
		t.Fatalf("expected query on green master DB to succeed, got res=%+v err=%v", res, err)
	}
}

func TestAdHocAuditCacheTTLAndInvalidation(t *testing.T) {
	fake := newTargetAwareFakeScanner(storage.EngineMSSQL, scanner.AuditReport{
		Status:        storage.AuditGreen,
		EngineVersion: "16.0.1000.6",
	})
	h := newTestHarness(t, fake)

	t0 := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	now := t0
	h.svc.now = func() time.Time { return now }

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-CACHE",
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.20",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "pw-cache-1",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	// Reset counter after initial server audit.
	fake.mu.Lock()
	fake.testCalls = 0
	fake.mu.Unlock()

	// t=0s: first execution invokes TestAndAudit once and populates cache.
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery t=0s: %v", err)
	}
	if fake.testCalls != 1 {
		t.Fatalf("expected 1 TestAndAudit call at t=0s, got %d", fake.testCalls)
	}

	// t=30s: second execution hits 60s cache (also testing empty DB falling back to srv.DefaultDB="master").
	now = t0.Add(30 * time.Second)
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 2",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery t=30s: %v", err)
	}
	if fake.testCalls != 1 {
		t.Fatalf("expected cache hit at t=30s (still 1 TestAndAudit call), got %d", fake.testCalls)
	}

	// t=60s: exact TTL boundary must expire and re-invoke TestAndAudit.
	now = t0.Add(60 * time.Second)
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 3",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery t=60s: %v", err)
	}
	if fake.testCalls != 2 {
		t.Fatalf("expected cache expiry at t=60s (2 TestAndAudit calls), got %d", fake.testCalls)
	}

	// t=61s: within the new 60s window from t=60s -> cache hit.
	now = t0.Add(61 * time.Second)
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 3",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery t=61s: %v", err)
	}
	if fake.testCalls != 2 {
		t.Fatalf("expected cache hit at t=61s after t=60s refresh (still 2 TestAndAudit calls), got %d", fake.testCalls)
	}

	// SaveServer invalidates immediately even within TTL.
	now = t0.Add(70 * time.Second)
	if _, err := h.svc.SaveServer(SaveServerRequest{
		ID:           srv.ID,
		Name:         "SQL-CACHE-RENAMED",
		Engine:       srv.Engine,
		Host:         srv.Host,
		Port:         srv.Port,
		DefaultDB:    srv.DefaultDB,
		AuthMode:     srv.AuthMode,
		Username:     srv.Username,
		TLSMode:      srv.TLSMode,
		SavePassword: true,
	}); err != nil {
		t.Fatalf("SaveServer rename: %v", err)
	}
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 4",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery after SaveServer: %v", err)
	}
	if fake.testCalls != 3 {
		t.Fatalf("expected SaveServer to invalidate cache (3 TestAndAudit calls), got %d", fake.testCalls)
	}

	// TestAndAuditServer invalidates ad-hoc cache immediately.
	now = t0.Add(75 * time.Second)
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer invalidation check: %v", err)
	}
	callsAfterManualAudit := fake.testCalls
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 5",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery after TestAndAuditServer: %v", err)
	}
	if fake.testCalls != callsAfterManualAudit+1 {
		t.Fatalf("expected TestAndAuditServer to invalidate ad-hoc cache (want %d, got %d)", callsAfterManualAudit+1, fake.testCalls)
	}

	// LockVault invalidates immediately.
	if err := h.svc.SetMasterPassphrase("cache-lock-pass"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if err := h.svc.UnlockVault("cache-lock-pass"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}
	callsBeforeUnlockQuery := fake.testCalls
	now = t0.Add(80 * time.Second)
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 6",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery after LockVault/UnlockVault: %v", err)
	}
	if fake.testCalls != callsBeforeUnlockQuery+1 {
		t.Fatalf("expected LockVault to invalidate ad-hoc cache (want %d, got %d)", callsBeforeUnlockQuery+1, fake.testCalls)
	}

	// SwitchWorkspace invalidates immediately: create a second workspace via bundle import, then switch back to default.
	hSrc := newTestHarness(t)
	if _, err := hSrc.svc.SaveServer(SaveServerRequest{
		Name:     "SRC",
		Engine:   storage.EnginePostgres,
		Host:     "10.1.1.1",
		Port:     5432,
		AuthMode: storage.AuthPGPassword,
		Username: "ro",
		TLSMode:  storage.TLSTrue,
	}); err != nil {
		t.Fatalf("src SaveServer: %v", err)
	}
	pkgPath := filepath.Join(hSrc.dir, "ws.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy: "alice",
		Passphrase: "ws-bundle-pass-1",
	}, pkgPath); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}
	prev, err := h.svc.previewTeamBundleFromPath(pkgPath, PreviewBundleRequest{Passphrase: "ws-bundle-pass-1"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	imp, err := h.svc.importTeamBundleFromPath(pkgPath, ImportTeamBundleRequest{
		Passphrase:     "ws-bundle-pass-1",
		ExpectedSHA256: prev.ContentSHA256,
		ImportMode:     "separate_workspace",
		WorkspaceName:  "WS Cache Test",
	})
	if err != nil || imp.Workspace == nil {
		t.Fatalf("importTeamBundleFromPath: %v", err)
	}
	if _, err := h.svc.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatalf("SwitchWorkspace back to default: %v", err)
	}
	callsAfterWS := fake.testCalls
	now = t0.Add(85 * time.Second)
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 7",
	}); err != nil {
		t.Fatalf("ExecuteReadOnlyQuery after SwitchWorkspace: %v", err)
	}
	if fake.testCalls != callsAfterWS+1 {
		t.Fatalf("expected SwitchWorkspace to invalidate ad-hoc cache (want %d, got %d)", callsAfterWS+1, fake.testCalls)
	}

	// Never cache AuditAmber: two immediate calls on AMBER secondary DB must BOTH invoke TestAndAudit and block.
	fake.mu.Lock()
	fake.auditsByDB["AmberDB"] = scanner.AuditReport{
		Status: storage.AuditAmber,
		Issues: []scanner.AuditIssue{{Code: "EXCESSIVE_DB_ROLE", Severity: "amber", Message: "db_datawriter"}},
	}
	fake.mu.Unlock()
	callsBeforeAmber := fake.testCalls
	for i := 0; i < 2; i++ {
		if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
			ServerID:     srv.ID,
			DatabaseName: "AmberDB",
			SQLText:      "SELECT 1",
		}); err == nil || !strings.Contains(err.Error(), "AmberDB") {
			t.Fatalf("call %d: expected AuditAmber block on AmberDB, got %v", i+1, err)
		}
	}
	if fake.testCalls != callsBeforeAmber+2 {
		t.Fatalf("expected AuditAmber to NEVER be cached (want %d TestAndAudit calls, got %d)", callsBeforeAmber+2, fake.testCalls)
	}

	// Never cache TestAndAudit errors: two immediate calls on failing DB must BOTH fail closed and re-invoke TestAndAudit.
	fake.mu.Lock()
	fake.errsByDB["BrokenDB"] = errors.New("dial tcp 10.50.0.20:1433: i/o timeout")
	fake.mu.Unlock()
	callsBeforeErr := fake.testCalls
	for i := 0; i < 2; i++ {
		if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
			ServerID:     srv.ID,
			DatabaseName: "BrokenDB",
			SQLText:      "SELECT 1",
		}); err == nil {
			t.Fatalf("call %d: expected fail-closed error on BrokenDB", i+1)
		}
	}
	if fake.testCalls != callsBeforeErr+2 {
		t.Fatalf("expected TestAndAudit error to NEVER be cached (want %d, got %d)", callsBeforeErr+2, fake.testCalls)
	}

	// Direct signature check for verifyAdHocTargetReadOnly and invalidateAdHocAuditCache.
	srvRec, err := h.store.GetServer(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	cfg := scanner.ServerConfigFromRecord(srvRec, "pw-cache-1", defaultAuditTimeout)
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), srvRec, cfg, fake, "master"); err != nil {
		t.Fatalf("direct verifyAdHocTargetReadOnly green hit: %v", err)
	}
	h.svc.invalidateAdHocAuditCache(srv.ID)
	callsBeforeDirect := fake.testCalls
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), srvRec, cfg, fake, "master"); err != nil {
		t.Fatalf("direct verifyAdHocTargetReadOnly after invalidate: %v", err)
	}
	if fake.testCalls != callsBeforeDirect+1 {
		t.Fatalf("expected invalidateAdHocAuditCache to clear entry (want %d, got %d)", callsBeforeDirect+1, fake.testCalls)
	}
	h.svc.invalidateAdHocAuditCache("")

	// DeleteServer must remove cached entries for that server.
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), srvRec, cfg, fake, "master"); err != nil {
		t.Fatalf("re-populate cache before DeleteServer: %v", err)
	}
	h.svc.adHocCacheMu.Lock()
	entriesBeforeDelete := len(h.svc.adHocCache)
	h.svc.adHocCacheMu.Unlock()
	if entriesBeforeDelete == 0 {
		t.Fatal("expected populated ad-hoc cache entry before DeleteServer")
	}
	if err := h.svc.DeleteServer(srv.ID); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	h.svc.adHocCacheMu.Lock()
	entriesAfterDelete := len(h.svc.adHocCache)
	h.svc.adHocCacheMu.Unlock()
	if entriesAfterDelete != 0 {
		t.Fatalf("expected DeleteServer to evict server cache entries, got %d remaining", entriesAfterDelete)
	}
}

func TestAdHocAllowsAuditRedOnTargetDB(t *testing.T) {
	fake := newTargetAwareFakeScanner(storage.EngineMSSQL, scanner.AuditReport{
		Status:        storage.AuditGreen,
		EngineVersion: "16.0.1000.6",
	})
	fake.auditsByDB["PartialMetaDB"] = scanner.AuditReport{
		Status:        storage.AuditRed,
		EngineVersion: "16.0.1000.6",
		Issues: []scanner.AuditIssue{
			{
				Code:     "MISSING_VIEW_DEFINITION",
				Severity: "red",
				Message:  "Optional VIEW DEFINITION permission missing on PartialMetaDB",
			},
		},
	}

	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-RED-DB",
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.30",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "pw-red-1",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	fake.mu.Lock()
	fake.testCalls = 0
	fake.mu.Unlock()

	res, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "PartialMetaDB",
		SQLText:      "SELECT 1 AS ok",
	})
	if err != nil || res.RowCount != 1 {
		t.Fatalf("expected AuditRed on targetDB to allow ExecuteReadOnlyQuery, got res=%+v err=%v", res, err)
	}
	if fake.testCalls != 1 {
		t.Fatalf("expected 1 TestAndAudit call on PartialMetaDB, got %d", fake.testCalls)
	}

	// AuditRed result is cached for 60s, so immediate export hits cache without extra TestAndAudit.
	outPath := filepath.Join(h.dir, "red-db-export.csv")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return outPath, nil
	})
	expRes, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "PartialMetaDB",
		SQLText:      "SELECT 1 AS ok",
		Format:       "csv",
	})
	if err != nil || expRes.RowCount != 1 {
		t.Fatalf("expected AuditRed on targetDB to allow ExportReadOnlyQueryToFile, got res=%+v err=%v", expRes, err)
	}
	if fake.testCalls != 1 {
		t.Fatalf("expected cached AuditRed result on second operation within 60s, got %d TestAndAudit calls", fake.testCalls)
	}
}

func TestAdHocPolicyAndAuditTrail(t *testing.T) {
	fake := newTargetAwareFakeScanner(storage.EngineMSSQL, scanner.AuditReport{
		Status:        storage.AuditGreen,
		EngineVersion: "16.0.1000.6",
	})
	const secretRowSentinel = "ROW_SECRET_SALARY_998877"
	fake.queryRes = scanner.ReadOnlyQueryResult{
		Columns: []string{"emp", "note"},
		Rows:    [][]any{{"alice", secretRowSentinel}},
	}
	fake.streamCols = []string{"emp", "note"}
	fake.streamRows = [][]any{{"alice", secretRowSentinel}}

	h := newTestHarness(t, fake)
	srvGreen, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-AUDIT-OK",
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.40",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "pw-ok",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer green: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srvGreen.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer green: %v", err)
	}

	srvInsecure, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-NO-TLS",
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.41",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "pw-notls",
		TLSMode:      storage.TLSDisable,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer insecure: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srvInsecure.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer insecure: %v", err)
	}

	// 1. DisableAdHocQueries -> adhoc_blocked_policy on both query and export.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:              true,
		Source:              policy.SourceRegistry,
		DisableAdHocQueries: true,
	}))
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1",
	}); err == nil {
		t.Fatal("expected ExecuteReadOnlyQuery blocked by DisableAdHocQueries")
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1",
		Format:       "csv",
	}); err == nil {
		t.Fatal("expected ExportReadOnlyQueryToFile blocked by DisableAdHocQueries")
	}
	policyPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvGreen.ID,
		EventType: "adhoc_blocked_policy",
	})
	if err != nil || policyPage.Total != 2 {
		t.Fatalf("expected 2 adhoc_blocked_policy events, got total=%d err=%v", policyPage.Total, err)
	}

	// 2. RequireTLSStrict -> policy_blocked_action on both query and export.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:           true,
		Source:           policy.SourceRegistry,
		RequireTLSStrict: true,
	}))
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srvInsecure.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1",
	}); err == nil {
		t.Fatal("expected ExecuteReadOnlyQuery blocked by RequireTLSStrict")
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srvInsecure.ID,
		DatabaseName: "master",
		SQLText:      "SELECT 1",
		Format:       "csv",
	}); err == nil {
		t.Fatal("expected ExportReadOnlyQueryToFile blocked by RequireTLSStrict")
	}
	tlsPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvInsecure.ID,
		EventType: "policy_blocked_action",
	})
	if err != nil || tlsPage.Total != 2 {
		t.Fatalf("expected 2 policy_blocked_action events for RequireTLSStrict, got total=%d err=%v", tlsPage.Total, err)
	}

	// Clear enterprise policy for remaining guard/exec/export checks.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{Source: policy.SourceNone}))

	// 3. ValidateReadOnlyQueryForEngine blocked -> adhoc_blocked_guard (with secret sanitization).
	badSQL := "DELETE FROM dbo.Users WHERE password='GuardSecretLeak!123'"
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      badSQL,
	}); err == nil {
		t.Fatal("expected ExecuteReadOnlyQuery to reject DELETE")
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      badSQL,
		Format:       "csv",
	}); err == nil {
		t.Fatal("expected ExportReadOnlyQueryToFile to reject DELETE")
	}
	guardPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvGreen.ID,
		EventType: "adhoc_blocked_guard",
	})
	if err != nil || guardPage.Total != 2 {
		t.Fatalf("expected 2 adhoc_blocked_guard events, got total=%d err=%v", guardPage.Total, err)
	}
	for _, entry := range guardPage.Entries {
		if strings.Contains(entry.DetailsJSON, "GuardSecretLeak!123") {
			t.Fatalf("adhoc_blocked_guard leaked secret in details_json: %s", entry.DetailsJSON)
		}
		if !strings.Contains(entry.DetailsJSON, "***REDACTED***") {
			t.Fatalf("expected sanitized sql_preview in adhoc_blocked_guard: %s", entry.DetailsJSON)
		}
	}

	// 4. Successful ExecuteReadOnlyQuery -> adhoc_query_executed with sha256, preview <= 500 runes sanitized, row_count, duration_ms, ZERO row values.
	longSQL := "SELECT 'ñáéíóú', 'token=InlineTokenSecret999', '" + strings.Repeat("a", 600) + "' FROM dbo.Employees"
	wantHashBytes := sha256.Sum256([]byte(longSQL))
	wantHash := hex.EncodeToString(wantHashBytes[:])

	execRes, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      longSQL,
	})
	if err != nil || execRes.RowCount != 1 {
		t.Fatalf("ExecuteReadOnlyQuery failed: res=%+v err=%v", execRes, err)
	}

	execPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvGreen.ID,
		EventType: "adhoc_query_executed",
	})
	if err != nil || execPage.Total != 1 {
		t.Fatalf("expected 1 adhoc_query_executed entry, got total=%d err=%v", execPage.Total, err)
	}
	execEntry := execPage.Entries[0]
	if execEntry.Severity != "info" {
		t.Fatalf("expected info severity, got %q", execEntry.Severity)
	}
	if strings.Contains(execEntry.DetailsJSON, secretRowSentinel) || strings.Contains(execEntry.Summary, secretRowSentinel) {
		t.Fatalf("adhoc_query_executed leaked row data: %s", execEntry.DetailsJSON)
	}
	if strings.Contains(execEntry.DetailsJSON, "InlineTokenSecret999") {
		t.Fatalf("adhoc_query_executed leaked inline SQL token secret: %s", execEntry.DetailsJSON)
	}
	var execDetails struct {
		SQLSHA256  string `json:"sql_sha256"`
		SQLPreview string `json:"sql_preview"`
		RowCount   int    `json:"row_count"`
		DurationMS *int64 `json:"duration_ms"`
		Truncated  *bool  `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(execEntry.DetailsJSON), &execDetails); err != nil {
		t.Fatalf("unmarshal adhoc_query_executed details: %v", err)
	}
	if execDetails.SQLSHA256 != wantHash {
		t.Fatalf("sql_sha256 = %q, want %q", execDetails.SQLSHA256, wantHash)
	}
	if rc := utf8.RuneCountInString(execDetails.SQLPreview); rc == 0 || rc > 500 {
		t.Fatalf("sql_preview rune count = %d, want (0, 500]", rc)
	}
	if !strings.Contains(execDetails.SQLPreview, "***REDACTED***") {
		t.Fatalf("expected sanitized sql_preview, got %q", execDetails.SQLPreview)
	}
	if execDetails.RowCount != 1 || execDetails.DurationMS == nil || *execDetails.DurationMS < 0 || execDetails.Truncated == nil {
		t.Fatalf("unexpected execution metadata in details_json: %s", execEntry.DetailsJSON)
	}

	// 5. Successful ExportReadOnlyQueryToFile -> adhoc_query_exported with format, row_count, duration_ms, ZERO row values.
	exportPath := filepath.Join(h.dir, "audit-export-check.json")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return exportPath, nil
	})
	expRes, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID:     srvGreen.ID,
		DatabaseName: "master",
		SQLText:      longSQL,
		Format:       "json",
	})
	if err != nil || expRes.RowCount != 1 {
		t.Fatalf("ExportReadOnlyQueryToFile failed: res=%+v err=%v", expRes, err)
	}
	if _, err := os.Stat(exportPath); err != nil {
		t.Fatalf("expected export file created: %v", err)
	}

	expPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{
		ServerID:  srvGreen.ID,
		EventType: "adhoc_query_exported",
	})
	if err != nil || expPage.Total != 1 {
		t.Fatalf("expected 1 adhoc_query_exported entry, got total=%d err=%v", expPage.Total, err)
	}
	expEntry := expPage.Entries[0]
	if expEntry.Severity != "info" {
		t.Fatalf("expected info severity, got %q", expEntry.Severity)
	}
	if strings.Contains(expEntry.DetailsJSON, secretRowSentinel) || strings.Contains(expEntry.Summary, secretRowSentinel) {
		t.Fatalf("adhoc_query_exported leaked row data: %s", expEntry.DetailsJSON)
	}
	if strings.Contains(expEntry.DetailsJSON, "InlineTokenSecret999") {
		t.Fatalf("adhoc_query_exported leaked inline SQL token secret: %s", expEntry.DetailsJSON)
	}
	var expDetails struct {
		SQLSHA256    string `json:"sql_sha256"`
		SQLPreview   string `json:"sql_preview"`
		RowCount     int64  `json:"row_count"`
		DurationMS   *int64 `json:"duration_ms"`
		Truncated    *bool  `json:"truncated"`
		ExportFormat string `json:"export_format"`
	}
	if err := json.Unmarshal([]byte(expEntry.DetailsJSON), &expDetails); err != nil {
		t.Fatalf("unmarshal adhoc_query_exported details: %v", err)
	}
	if expDetails.SQLSHA256 != wantHash || expDetails.ExportFormat != "json" || expDetails.RowCount != 1 || expDetails.DurationMS == nil || *expDetails.DurationMS < 0 {
		t.Fatalf("unexpected export details_json: %s", expEntry.DetailsJSON)
	}
	if rc := utf8.RuneCountInString(expDetails.SQLPreview); rc == 0 || rc > 500 {
		t.Fatalf("export sql_preview rune count = %d, want (0, 500]", rc)
	}

	// Verify entire audit hash chain remains cryptographically valid.
	ver, err := h.svc.VerifySecurityAuditLog()
	if err != nil || !ver.Valid {
		t.Fatalf("VerifySecurityAuditLog failed: %+v err=%v", ver, err)
	}
}

func TestAdHocPostgresCaseSensitivityAndDirectGatePrecedence(t *testing.T) {
	// 1. PostgreSQL target DB names are case-sensitive: "Orders" (green) must not satisfy cache for "orders" (amber).
	pgFake := newTargetAwareFakeScanner(storage.EnginePostgres, scanner.AuditReport{
		Status:        storage.AuditGreen,
		EngineVersion: "16.4",
	})
	pgFake.auditsByDB["Orders"] = scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.4"}
	pgFake.auditsByDB["orders"] = scanner.AuditReport{
		Status:        storage.AuditAmber,
		EngineVersion: "16.4",
		Issues: []scanner.AuditIssue{
			{Code: "EXCESSIVE_DB_ROLE", Severity: "amber", Message: "CREATE on public schema"},
		},
	}

	h := newTestHarness(t, pgFake)
	pgSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "PG-CASE",
		Engine:       storage.EnginePostgres,
		Host:         "10.50.0.50",
		Port:         5432,
		DefaultDB:    "postgres",
		AuthMode:     storage.AuthPGPassword,
		Username:     "tejon_ro",
		Password:     "pw-pg",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer pg: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(pgSrv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer pg: %v", err)
	}
	if res, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     pgSrv.ID,
		DatabaseName: "Orders",
		SQLText:      "SELECT 1",
	}); err != nil || res.RowCount != 1 {
		t.Fatalf("expected Postgres green DB 'Orders' to succeed, got res=%+v err=%v", res, err)
	}
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     pgSrv.ID,
		DatabaseName: "orders",
		SQLText:      "SELECT 1",
	}); err == nil || !strings.Contains(err.Error(), "orders") {
		t.Fatalf("expected Postgres case-distinct amber DB 'orders' to block, got %v", err)
	}

	// 2. Direct verifyAdHocTargetReadOnly enforces exact order:
	// DisableAdHocQueries -> RequireTLSStrict -> requireAdHocQueryAllowed (even on AuditNone + TLSDisable).
	unauditedSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "PG-UNAUDITED",
		Engine:   storage.EnginePostgres,
		Host:     "10.50.0.51",
		Port:     5432,
		AuthMode: storage.AuthPGPassword,
		Username: "tejon_ro",
		Password: "pw-un",
		TLSMode:  storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer unaudited: %v", err)
	}
	unauditedRec, err := h.store.GetServer(context.Background(), unauditedSrv.ID)
	if err != nil {
		t.Fatalf("GetServer unaudited: %v", err)
	}
	unauditedCfg := scanner.ServerConfigFromRecord(unauditedRec, "pw-un", defaultAuditTimeout)

	pgFake.mu.Lock()
	callsStart := pgFake.testCalls
	pgFake.mu.Unlock()

	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:              true,
		DisableAdHocQueries: true,
		RequireTLSStrict:    true,
	}))
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), unauditedRec, unauditedCfg, pgFake, ""); err == nil || !strings.Contains(err.Error(), "política TI") {
		t.Fatalf("expected DisableAdHocQueries error first, got %v", err)
	}
	if page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{ServerID: unauditedRec.ID, EventType: "adhoc_blocked_policy"}); err != nil || page.Total != 1 {
		t.Fatalf("expected 1 adhoc_blocked_policy entry, got page=%+v err=%v", page, err)
	}

	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:           true,
		RequireTLSStrict: true,
	}))
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), unauditedRec, unauditedCfg, pgFake, ""); err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Fatalf("expected RequireTLSStrict error second, got %v", err)
	}
	if page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{ServerID: unauditedRec.ID, EventType: "policy_blocked_action"}); err != nil || page.Total != 1 {
		t.Fatalf("expected 1 policy_blocked_action entry, got page=%+v err=%v", page, err)
	}

	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{Source: policy.SourceNone}))
	if _, err := h.svc.verifyAdHocTargetReadOnly(context.Background(), unauditedRec, unauditedCfg, pgFake, ""); err == nil || !strings.Contains(err.Error(), msg(h.svc.currentLocale(), "query.blocked_unaudited")) {
		t.Fatalf("expected requireAdHocQueryAllowed third, got %v", err)
	}
	if pgFake.testCalls != callsStart {
		t.Fatalf("expected 0 TestAndAudit calls during pre-flight gate rejections, got %d", pgFake.testCalls-callsStart)
	}
}
