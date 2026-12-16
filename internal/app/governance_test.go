package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	_ "modernc.org/sqlite"

	"tejonmap/internal/ai"
	"tejonmap/internal/bundle"
	"tejonmap/internal/exporter"
	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func TestEULAVersioningAndPendingAuditWhileLocked(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)

	// 1. Legacy disclaimer_accepted without eula_version must force re-acceptance.
	if err := h.store.SetAppSetting(ctx, settingDisclaimerAccepted, `{"accepted":true,"accepted_at":"2026-01-15T10:00:00Z"}`); err != nil {
		t.Fatalf("seed legacy disclaimer: %v", err)
	}
	st, err := h.svc.GetAppStatus()
	if err != nil {
		t.Fatalf("GetAppStatus legacy: %v", err)
	}
	if st.DisclaimerAccepted {
		t.Fatalf("expected legacy disclaimer without eula_version to yield DisclaimerAccepted=false, got %+v", st)
	}
	if st.EULAVersion != CurrentEULAVersion {
		t.Fatalf("expected EULAVersion=%q, got %q", CurrentEULAVersion, st.EULAVersion)
	}

	// 2. Enable passphrase, lock vault, and accept EULA while locked.
	const passphrase = "vault-pass-eula-check"
	if err := h.svc.SetMasterPassphrase(passphrase); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if h.vault.IsUnlocked() {
		t.Fatalf("expected vault to be locked")
	}

	if err := h.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer while locked: %v", err)
	}

	stLocked, err := h.svc.GetAppStatus()
	if err != nil {
		t.Fatalf("GetAppStatus while locked after accept: %v", err)
	}
	if !stLocked.DisclaimerAccepted || stLocked.DisclaimerAcceptedAt == "" {
		t.Fatalf("expected DisclaimerAccepted=true after AcceptDisclaimer while locked, got %+v", stLocked)
	}

	// Verify pending_audit is persisted and security_audit_log still cannot be read while locked.
	rawSetting, ok, err := h.store.GetAppSetting(ctx, settingDisclaimerAccepted)
	if err != nil || !ok || !strings.Contains(rawSetting, `"pending_audit":true`) {
		t.Fatalf("expected pending_audit:true in app_settings, got ok=%v raw=%q err=%v", ok, rawSetting, err)
	}
	if _, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on ListSecurityAuditLog while locked, got %v", err)
	}

	// Wrong passphrase must fail and must NOT flush pending_audit.
	if err := h.svc.UnlockVault("wrong-passphrase"); err == nil {
		t.Fatalf("expected wrong passphrase error")
	}

	// 3. Valid UnlockVault must flush disclaimer_accepted into rootStore security_audit_log and clear pending_audit.
	if err := h.svc.UnlockVault(passphrase); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}

	page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "disclaimer_accepted"})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog after unlock: %v", err)
	}
	if page.Total != 1 || len(page.Entries) != 1 {
		t.Fatalf("expected exactly 1 flushed disclaimer_accepted audit entry, got %+v", page)
	}
	entry := page.Entries[0]
	if entry.Severity != "info" || !strings.Contains(entry.DetailsJSON, CurrentEULAVersion) {
		t.Fatalf("unexpected disclaimer_accepted entry: %+v", entry)
	}

	rawAfterUnlock, ok, err := h.store.GetAppSetting(ctx, settingDisclaimerAccepted)
	if err != nil || !ok || strings.Contains(rawAfterUnlock, `"pending_audit":true`) {
		t.Fatalf("expected pending_audit cleared after UnlockVault, got raw=%q err=%v", rawAfterUnlock, err)
	}

	// Re-locking and unlocking again must NOT create duplicate disclaimer_accepted events.
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault second time: %v", err)
	}
	if err := h.svc.UnlockVault(passphrase); err != nil {
		t.Fatalf("UnlockVault second time: %v", err)
	}
	page2, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "disclaimer_accepted"})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog after second unlock: %v", err)
	}
	if page2.Total != 1 {
		t.Fatalf("expected still 1 disclaimer_accepted entry after second unlock, got %d", page2.Total)
	}

	// 4. Accepting while already unlocked records disclaimer_accepted immediately.
	hUnlocked := newTestHarness(t)
	if err := hUnlocked.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer unlocked: %v", err)
	}
	immPage, err := hUnlocked.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "disclaimer_accepted"})
	if err != nil || immPage.Total != 1 {
		t.Fatalf("expected immediate disclaimer_accepted audit event when unlocked, got page=%+v err=%v", immPage, err)
	}
}

func TestAuditLogSurvivesWorkspaceDeletion(t *testing.T) {
	ctx := context.Background()

	// Build a minimal encrypted .tejonmap bundle so we can create an isolated ws-* workspace via separate_workspace import.
	hSrc := newTestHarness(t)
	defer hSrc.svc.Shutdown(ctx)
	if _, err := hSrc.svc.SaveServer(SaveServerRequest{
		Name:     "SRC-PG",
		Engine:   storage.EnginePostgres,
		Host:     "10.20.30.40",
		Port:     5432,
		AuthMode: storage.AuthPGPassword,
		Username: "ro_src",
		TLSMode:  storage.TLSTrue,
	}); err != nil {
		t.Fatalf("src SaveServer: %v", err)
	}
	pkgPath := filepath.Join(hSrc.dir, "team.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy: "alice",
		Passphrase: "bundle-secret-pass",
	}, pkgPath); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}

	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	prev, err := h.svc.previewTeamBundleFromPath(pkgPath, PreviewBundleRequest{Passphrase: "bundle-secret-pass"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	imp, err := h.svc.importTeamBundleFromPath(pkgPath, ImportTeamBundleRequest{
		Passphrase:     "bundle-secret-pass",
		ExpectedSHA256: prev.ContentSHA256,
		ImportMode:     "separate_workspace",
		WorkspaceName:  "Workspace Aislado",
	})
	if err != nil || imp.Workspace == nil {
		t.Fatalf("importTeamBundleFromPath separate_workspace: %+v err=%v", imp, err)
	}
	wsID := imp.Workspace.ID
	if !strings.HasPrefix(wsID, "ws-") {
		t.Fatalf("expected ws-* workspace ID, got %q", wsID)
	}

	// Record an audit event while the isolated workspace is active.
	if err := h.svc.recordAuditEvent(
		ctx,
		"adhoc_query_executed",
		"info",
		"srv-ws-1",
		"WS-Server",
		"AnalyticsDB",
		"Executed query inside isolated workspace",
		map[string]any{"row_count": 12},
	); err != nil {
		t.Fatalf("recordAuditEvent in workspace: %v", err)
	}

	// Delete the isolated workspace completely (including its ws-*.db file).
	if err := h.svc.DeleteWorkspace(wsID); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	wsDBPath := filepath.Join(h.vault.AppDir(), "workspaces", wsID+".db")
	if _, statErr := os.Stat(wsDBPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected isolated workspace DB removed, statErr=%v", statErr)
	}

	// The audit event recorded under wsID must survive in rootStore and verify cleanly.
	page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{ServerID: "srv-ws-1"})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog after DeleteWorkspace: %v", err)
	}
	if page.Total != 1 || len(page.Entries) != 1 {
		t.Fatalf("expected surviving audit entry after workspace deletion, got %+v", page)
	}
	if page.Entries[0].WorkspaceID != wsID {
		t.Fatalf("expected WorkspaceID=%q, got %q", wsID, page.Entries[0].WorkspaceID)
	}

	ver, err := h.svc.VerifySecurityAuditLog()
	if err != nil || !ver.Valid || ver.TotalEntries != 1 {
		t.Fatalf("expected valid hash chain after workspace deletion, got %+v err=%v", ver, err)
	}
}

func TestRecordAuditEventScrubsSecrets(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	kr := newMemKeyring()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), kr, xorProtector{mask: 0x5A})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	dbPath := filepath.Join(dir, "tejonmap.db")
	store, err := storage.Open(dbPath, vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer store.Close()
	svc := NewService(store, vault, scanner.NewRegistry())

	err = svc.recordAuditEvent(
		ctx,
		"policy_blocked_action",
		"warning",
		"srv-secret-1",
		"Server Password=LeakNameSecret!",
		"db token=LeakDBToken!",
		"Failed with Server=10.0.0.1;Password=Secret!; and postgres://admin:TopSecretDSN@db.corp:5432/prod",
		map[string]any{
			"dsn":      "sqlserver://sa:MegaSecretPwd@10.0.0.5:1433?database=ERP",
			"error":    "login failed with pwd=SuperSecretPass",
			"api_key":  "sk-raw-secret-999",
			"warnings": []string{"token=BearerXYZ123"},
			"nested": map[string]any{
				"conn": "User Id=sa;Password=NestedSecret!;",
			},
		},
	)
	if err != nil {
		t.Fatalf("recordAuditEvent: %v", err)
	}

	page, err := svc.ListSecurityAuditLog(storage.SecurityAuditFilter{})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("ListSecurityAuditLog: page=%+v err=%v", page, err)
	}
	got := page.Entries[0]
	combined := got.ServerName + "\n" + got.DatabaseName + "\n" + got.Summary + "\n" + got.DetailsJSON
	for _, secretVal := range []string{
		"LeakNameSecret!",
		"LeakDBToken!",
		"Secret!",
		"TopSecretDSN",
		"MegaSecretPwd",
		"SuperSecretPass",
		"sk-raw-secret-999",
		"BearerXYZ123",
		"NestedSecret!",
	} {
		if strings.Contains(combined, secretVal) {
			t.Fatalf("security_audit_log leaked secret %q in %s", secretVal, combined)
		}
	}
	if !strings.Contains(combined, "***REDACTED***") {
		t.Fatalf("expected ***REDACTED*** marker in scrubbed audit record, got %s", combined)
	}

	// Verify raw SQLite bytes also stay encrypted and free of plaintext secrets.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open raw: %v", err)
	}
	defer rawDB.Close()
	var rawSummary, rawDetails string
	if err := rawDB.QueryRow(`SELECT summary, details_json FROM security_audit_log WHERE seq = 1`).Scan(&rawSummary, &rawDetails); err != nil {
		t.Fatalf("query raw security_audit_log: %v", err)
	}
	if !strings.HasPrefix(rawSummary, "enc:v1:") || !strings.HasPrefix(rawDetails, "enc:v1:") {
		t.Fatalf("expected encrypted columns in SQLite, got summary=%q details=%q", rawSummary, rawDetails)
	}
}

func TestExportSecurityAuditLogCSVAndJSON(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)

	// Locked vault rejects list, verify, and export.
	if err := h.svc.SetMasterPassphrase("audit-export-pass"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if _, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on ListSecurityAuditLog, got %v", err)
	}
	if _, err := h.svc.VerifySecurityAuditLog(); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on VerifySecurityAuditLog, got %v", err)
	}
	if _, err := h.svc.ExportSecurityAuditLog("csv", storage.SecurityAuditFilter{}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on ExportSecurityAuditLog, got %v", err)
	}
	if err := h.svc.UnlockVault("audit-export-pass"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}

	if err := h.svc.recordAuditEvent(ctx, "preflight_audit", "info", "srv-1", "=CMD()", "master", "=CMD()", map[string]any{"note": "+1+1"}); err != nil {
		t.Fatalf("recordAuditEvent 1: %v", err)
	}
	if err := h.svc.recordAuditEvent(ctx, "policy_blocked_action", "warning", "srv-2", "ProdSQL", "ERP", "Blocked action", map[string]any{"flag": "require_tls_strict"}); err != nil {
		t.Fatalf("recordAuditEvent 2: %v", err)
	}

	// Unsupported format rejected.
	if _, err := h.svc.ExportSecurityAuditLog("xml", storage.SecurityAuditFilter{}); err == nil {
		t.Fatalf("expected unsupported format error")
	}

	// Cancelled save dialog returns empty path cleanly.
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return "", nil
	})
	cancelledPath, err := h.svc.ExportSecurityAuditLog("csv", storage.SecurityAuditFilter{})
	if err != nil || cancelledPath != "" {
		t.Fatalf("expected cancelled export to return ('', nil), got path=%q err=%v", cancelledPath, err)
	}

	// CSV export with BOM + formula neutralization.
	csvPath := filepath.Join(h.dir, "audit.csv")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return csvPath, nil
	})
	exportedCSV, err := h.svc.ExportSecurityAuditLog("csv", storage.SecurityAuditFilter{})
	if err != nil || exportedCSV != csvPath {
		t.Fatalf("ExportSecurityAuditLog csv: path=%q err=%v", exportedCSV, err)
	}
	rawCSV, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("ReadFile csv: %v", err)
	}
	if !bytes.HasPrefix(rawCSV, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM at start of audit CSV, got %x", rawCSV[:min(6, len(rawCSV))])
	}
	csvRows, err := csv.NewReader(bytes.NewReader(rawCSV[3:])).ReadAll()
	if err != nil {
		t.Fatalf("parse exported audit CSV: %v", err)
	}
	if len(csvRows) != 3 {
		t.Fatalf("expected header + 2 audit rows in CSV, got %d", len(csvRows))
	}
	csvBody := string(rawCSV[3:])
	if !strings.Contains(csvBody, "'=CMD()") {
		t.Fatalf("expected '=CMD() formula neutralization in CSV output, got:\n%s", csvBody)
	}

	// JSON export includes chain_verification.valid == true and honors filter.
	jsonPath := filepath.Join(h.dir, "audit.json")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return jsonPath, nil
	})
	exportedJSON, err := h.svc.ExportSecurityAuditLog("json", storage.SecurityAuditFilter{EventType: "policy_blocked_action"})
	if err != nil || exportedJSON != jsonPath {
		t.Fatalf("ExportSecurityAuditLog json: path=%q err=%v", exportedJSON, err)
	}
	rawJSON, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("ReadFile json: %v", err)
	}
	var envelope struct {
		ChainVerification storage.SecurityAuditVerification `json:"chain_verification"`
		TotalExported     int                               `json:"total_exported"`
		Entries           []storage.SecurityAuditRecord     `json:"entries"`
	}
	if err := json.Unmarshal(rawJSON, &envelope); err != nil {
		t.Fatalf("unmarshal exported audit JSON: %v", err)
	}
	if !envelope.ChainVerification.Valid || envelope.ChainVerification.TotalEntries != 2 {
		t.Fatalf("unexpected chain_verification in JSON export: %+v", envelope.ChainVerification)
	}
	if envelope.TotalExported != 1 || len(envelope.Entries) != 1 || envelope.Entries[0].EventType != "policy_blocked_action" {
		t.Fatalf("expected filtered 1 policy_blocked_action entry in JSON export, got %+v", envelope)
	}
}

func TestEnterprisePolicyEnforcement(t *testing.T) {
	t.Run("RequireTLSStrict blocks insecure modes and trust_server_cert while permitting verified TLS", func(t *testing.T) {
		fake := &fakeScanner{
			engine:      storage.EngineMSSQL,
			serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		}
		h := newTestHarness(t, fake)
		h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
			Active:           true,
			Source:           policy.SourceFile,
			OrganizationName: "Banco Atlas",
			RequireTLSStrict: true,
		}))

		st, err := h.svc.GetAppStatus()
		if err != nil {
			t.Fatalf("GetAppStatus: %v", err)
		}
		if !st.EnterprisePolicy.Active || !st.EnterprisePolicy.RequireTLSStrict || st.EnterprisePolicy.OrganizationName != "Banco Atlas" {
			t.Fatalf("expected EnterprisePolicy surfaced in AppStatus, got %+v", st.EnterprisePolicy)
		}

		disallowed := []struct {
			name      string
			tlsMode   storage.TLSMode
			trustCert bool
		}{
			{name: "disable", tlsMode: storage.TLSDisable, trustCert: false},
			{name: "legacy_tls10", tlsMode: storage.TLSLegacyTLS10, trustCert: false},
			{name: "true_trust_cert", tlsMode: storage.TLSTrue, trustCert: true},
			{name: "strict_trust_cert", tlsMode: storage.TLSStrict, trustCert: true},
		}
		for _, tc := range disallowed {
			req := SaveServerRequest{
				Name:            "SRV-" + tc.name,
				Engine:          storage.EngineMSSQL,
				Host:            "10.10.0.5",
				Port:            1433,
				AuthMode:        storage.AuthSQL,
				Username:        "tejon_ro",
				Password:        "pw",
				TLSMode:         tc.tlsMode,
				TrustServerCert: tc.trustCert,
			}
			if _, err := h.svc.SaveServer(req); err == nil {
				t.Fatalf("SaveServer(%s): expected strict TLS policy error", tc.name)
			}
			if _, err := h.svc.TestConnectionDraft(req); err == nil {
				t.Fatalf("TestConnectionDraft(%s): expected strict TLS policy error", tc.name)
			}
		}
		if fake.testCalls != 0 {
			t.Fatalf("expected 0 TestAndAudit calls when TestConnectionDraft is blocked by RequireTLSStrict, got %d", fake.testCalls)
		}

		// Policy block events must be recorded in security_audit_log.
		blockedPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "policy_blocked_action"})
		if err != nil {
			t.Fatalf("ListSecurityAuditLog policy_blocked_action: %v", err)
		}
		if blockedPage.Total != len(disallowed)*2 {
			t.Fatalf("expected %d policy_blocked_action entries, got %d", len(disallowed)*2, blockedPage.Total)
		}

		// Allowed verified TLS modes: "true" and "strict" with TrustServerCert=false.
		for _, mode := range []storage.TLSMode{storage.TLSTrue, storage.TLSStrict} {
			req := SaveServerRequest{
				Name:            "SRV-OK-" + string(mode),
				Engine:          storage.EngineMSSQL,
				Host:            "10.10.0.6",
				Port:            1433,
				AuthMode:        storage.AuthSQL,
				Username:        "tejon_ro",
				Password:        "pw",
				TLSMode:         mode,
				TrustServerCert: false,
			}
			if _, err := h.svc.TestConnectionDraft(req); err != nil {
				t.Fatalf("TestConnectionDraft(%s): unexpected error: %v", mode, err)
			}
			if _, err := h.svc.SaveServer(req); err != nil {
				t.Fatalf("SaveServer(%s): unexpected error: %v", mode, err)
			}
		}
	})

	t.Run("DisableRemoteAI blocks remote providers across all AI methods and allows loopback", func(t *testing.T) {
		h := newTestHarness(t)
		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:     "PG-LOCAL",
			Engine:   storage.EnginePostgres,
			Host:     "10.2.2.2",
			Port:     5432,
			AuthMode: storage.AuthPGPassword,
			Username: "ro",
			TLSMode:  storage.TLSTrue,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(context.Background(), srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: srv.ID, Name: "CoreDB", State: "ONLINE", Accessible: true}},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(context.Background(), "db-1", storage.DatabaseSnapshot{
			ServerID: srv.ID,
			Objects:  []storage.DBObjectRecord{{ID: "obj-1", DatabaseID: "db-1", SchemaName: "public", Name: "ledger", ObjectType: "table"}},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		// Save a remote OpenAI config BEFORE policy is activated, then turn on DisableRemoteAI.
		if err := h.svc.SaveAIConfig(ai.ProviderConfig{
			Enabled:    true,
			ProviderID: "openai",
			BaseURL:    "https://api.openai.com/v1",
			Model:      "gpt-4o-mini",
		}, "sk-existing-secret"); err != nil {
			t.Fatalf("pre-policy SaveAIConfig: %v", err)
		}

		h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
			Active:          true,
			Source:          policy.SourceRegistry,
			DisableRemoteAI: true,
		}))

		aiMockCalls := 0
		h.svc.setAITestFunc(func(context.Context, ai.ProviderConfig, string) ai.ConnectionTestResult {
			aiMockCalls++
			return ai.ConnectionTestResult{OK: true}
		})
		h.svc.setAIListModelsFunc(func(context.Context, ai.ProviderConfig, string) ([]string, error) {
			aiMockCalls++
			return []string{"llama3.2"}, nil
		})
		h.svc.setAIInferFunc(func(context.Context, ai.ProviderConfig, string, string) ([]ai.AnnotationDraft, error) {
			aiMockCalls++
			return []ai.AnnotationDraft{}, nil
		})
		h.svc.mu.Lock()
		h.svc.aiAsk = func(context.Context, ai.ProviderConfig, string, string, string) (string, error) {
			aiMockCalls++
			return "ok", nil
		}
		h.svc.mu.Unlock()

		// All 5 AI paths must block remote https://api.openai.com/v1.
		if err := h.svc.SaveAIConfig(ai.ProviderConfig{
			Enabled:    true,
			ProviderID: "openai",
			BaseURL:    "https://api.openai.com/v1",
			Model:      "gpt-4o-mini",
		}, "sk-new-secret"); err == nil {
			t.Fatalf("expected SaveAIConfig to block remote URL under DisableRemoteAI")
		}
		if _, err := h.svc.TestAIConnection(ai.ProviderConfig{
			ProviderID: "openai",
			BaseURL:    "https://api.openai.com/v1",
			Model:      "gpt-4o-mini",
		}, ""); err == nil {
			t.Fatalf("expected TestAIConnection to block remote URL under DisableRemoteAI")
		}
		if _, err := h.svc.ListAIModels(ai.ProviderConfig{
			ProviderID: "openai",
			BaseURL:    "https://api.openai.com/v1",
		}, ""); err == nil {
			t.Fatalf("expected ListAIModels to block remote URL under DisableRemoteAI")
		}
		if _, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{ObjectIDs: []string{"obj-1"}}); err == nil {
			t.Fatalf("expected InferDescriptionsWithAI to block previously saved remote URL under DisableRemoteAI")
		}
		if _, err := h.svc.AskAIAboutCatalog(AskAIRequest{Question: "ledger", ServerID: srv.ID, DatabaseID: "db-1"}); err == nil {
			t.Fatalf("expected AskAIAboutCatalog to block previously saved remote URL under DisableRemoteAI")
		}
		if aiMockCalls != 0 {
			t.Fatalf("expected 0 AI mock invocations when blocked by DisableRemoteAI, got %d", aiMockCalls)
		}

		// Verify 5 policy_blocked_action audit events were logged and API key was never persisted in audit log.
		page, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "policy_blocked_action"})
		if err != nil {
			t.Fatalf("ListSecurityAuditLog: %v", err)
		}
		if page.Total != 5 {
			t.Fatalf("expected 5 policy_blocked_action entries for DisableRemoteAI, got %d", page.Total)
		}
		for _, rec := range page.Entries {
			if strings.Contains(rec.DetailsJSON, "sk-new-secret") || strings.Contains(rec.Summary, "sk-new-secret") {
				t.Fatalf("API key leaked into security_audit_log: %+v", rec)
			}
		}

		// Loopback Ollama endpoint http://127.0.0.1:11434 must succeed across all 5 methods.
		localCfg := ai.ProviderConfig{
			Enabled:    true,
			ProviderID: "ollama",
			BaseURL:    "http://127.0.0.1:11434/v1",
			Model:      "llama3.2",
		}
		if err := h.svc.SaveAIConfig(localCfg, ""); err != nil {
			t.Fatalf("SaveAIConfig loopback: %v", err)
		}
		if res, err := h.svc.TestAIConnection(localCfg, ""); err != nil || !res.OK {
			t.Fatalf("TestAIConnection loopback: res=%+v err=%v", res, err)
		}
		if models, err := h.svc.ListAIModels(localCfg, ""); err != nil || len(models) != 1 {
			t.Fatalf("ListAIModels loopback: models=%v err=%v", models, err)
		}
		if _, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{ObjectIDs: []string{"obj-1"}}); err != nil {
			t.Fatalf("InferDescriptionsWithAI loopback: %v", err)
		}
		if _, err := h.svc.AskAIAboutCatalog(AskAIRequest{Question: "ledger", ServerID: srv.ID, DatabaseID: "db-1"}); err != nil {
			t.Fatalf("AskAIAboutCatalog loopback: %v", err)
		}
		if aiMockCalls != 4 {
			t.Fatalf("expected 4 AI mock calls for loopback endpoints, got %d", aiMockCalls)
		}
	})

	t.Run("EnforceHostRedaction forces host anonymization even when request sets false", func(t *testing.T) {
		h := newTestHarness(t)
		srv, err := h.svc.SaveServer(SaveServerRequest{
			Name:     "REAL-HOST-FINANCE",
			Engine:   storage.EngineMSSQL,
			Host:     "10.99.88.77",
			Port:     1433,
			AuthMode: storage.AuthSQL,
			Username: "ro_fin",
			TLSMode:  storage.TLSTrue,
		})
		if err != nil {
			t.Fatalf("SaveServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(context.Background(), srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-fin", ServerID: srv.ID, Name: "FinanceDB", State: "ONLINE", Accessible: true}},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(context.Background(), "db-fin", storage.DatabaseSnapshot{
			ServerID: srv.ID,
			Objects:  []storage.DBObjectRecord{{ID: "obj-gl", DatabaseID: "db-fin", SchemaName: "dbo", Name: "GeneralLedger", ObjectType: "table"}},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		if err := h.svc.SaveAIConfig(ai.ProviderConfig{
			Enabled:    true,
			ProviderID: "ollama",
			BaseURL:    "http://127.0.0.1:11434/v1",
			Model:      "llama3.2",
		}, ""); err != nil {
			t.Fatalf("SaveAIConfig: %v", err)
		}

		h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
			Active:               true,
			Source:               policy.SourceFile,
			EnforceHostRedaction: true,
		}))

		// 1. PreviewAIContext with RedactHosts=false -> forced true.
		preview, err := h.svc.PreviewAIContext(exporter.ExportRequest{
			ObjectIDs:   []string{"obj-gl"},
			Format:      exporter.FormatMarkdown,
			RedactHosts: false,
		})
		if err != nil {
			t.Fatalf("PreviewAIContext: %v", err)
		}
		if !preview.PrivacySummary.HostsAnonymized {
			t.Fatalf("expected HostsAnonymized=true under EnforceHostRedaction, got %+v", preview.PrivacySummary)
		}
		if strings.Contains(preview.Content, "10.99.88.77") || strings.Contains(preview.Content, "REAL-HOST-FINANCE") {
			t.Fatalf("PreviewAIContext leaked real host/name under EnforceHostRedaction:\n%s", preview.Content)
		}

		// 2. SaveAIContextFile with RedactHosts=false -> forced true.
		ctxPath := filepath.Join(h.dir, "ctx-redacted.md")
		h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
			return ctxPath, nil
		})
		if _, err := h.svc.SaveAIContextFile(exporter.ExportRequest{
			ObjectIDs:   []string{"obj-gl"},
			Format:      exporter.FormatMarkdown,
			RedactHosts: false,
		}); err != nil {
			t.Fatalf("SaveAIContextFile: %v", err)
		}
		savedCtx, err := os.ReadFile(ctxPath)
		if err != nil {
			t.Fatalf("ReadFile ctx: %v", err)
		}
		if strings.Contains(string(savedCtx), "10.99.88.77") || strings.Contains(string(savedCtx), "REAL-HOST-FINANCE") {
			t.Fatalf("SaveAIContextFile leaked real host/name under EnforceHostRedaction")
		}

		// 3. BuildManualInferencePrompt with RedactHosts=false -> forced true.
		prompt, err := h.svc.BuildManualInferencePrompt(exporter.ExportRequest{
			ObjectIDs:   []string{"obj-gl"},
			Format:      exporter.FormatMarkdown,
			RedactHosts: false,
		})
		if err != nil {
			t.Fatalf("BuildManualInferencePrompt: %v", err)
		}
		if strings.Contains(prompt, "10.99.88.77") || strings.Contains(prompt, "REAL-HOST-FINANCE") {
			t.Fatalf("BuildManualInferencePrompt leaked real host/name under EnforceHostRedaction")
		}

		// 4. InferDescriptionsWithAI with RedactHosts=false -> forced true.
		var inferPayload string
		h.svc.setAIInferFunc(func(_ context.Context, _ ai.ProviderConfig, _ string, contextPayload string) ([]ai.AnnotationDraft, error) {
			inferPayload = contextPayload
			return nil, nil
		})
		if _, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{
			ObjectIDs:   []string{"obj-gl"},
			Format:      exporter.FormatMarkdown,
			RedactHosts: false,
		}); err != nil {
			t.Fatalf("InferDescriptionsWithAI: %v", err)
		}
		if strings.Contains(inferPayload, "10.99.88.77") || strings.Contains(inferPayload, "REAL-HOST-FINANCE") {
			t.Fatalf("InferDescriptionsWithAI leaked real host/name under EnforceHostRedaction:\n%s", inferPayload)
		}

		// 5. AskAIAboutCatalog with RedactHosts=false -> forced true.
		var askPayload string
		h.svc.mu.Lock()
		h.svc.aiAsk = func(_ context.Context, _ ai.ProviderConfig, _ string, _ string, userContent string) (string, error) {
			askPayload = userContent
			return "answer", nil
		}
		h.svc.mu.Unlock()
		askRes, err := h.svc.AskAIAboutCatalog(AskAIRequest{
			Question:    "GeneralLedger",
			ServerID:    srv.ID,
			DatabaseID:  "db-fin",
			RedactHosts: false,
		})
		if err != nil {
			t.Fatalf("AskAIAboutCatalog: %v", err)
		}
		if !askRes.PrivacySummary.HostsAnonymized {
			t.Fatalf("expected AskAIAboutCatalog PrivacySummary.HostsAnonymized=true, got %+v", askRes.PrivacySummary)
		}
		if strings.Contains(askPayload, "10.99.88.77") || strings.Contains(askPayload, "REAL-HOST-FINANCE") {
			t.Fatalf("AskAIAboutCatalog leaked real host/name under EnforceHostRedaction:\n%s", askPayload)
		}
		for _, used := range askRes.Used {
			if strings.Contains(used.Label, "REAL-HOST-FINANCE") {
				t.Fatalf("AskAIAboutCatalog Used entity leaked real server name: %+v", used)
			}
		}

		// 6. ExportTeamBundle with AnonymizeHosts=false -> forced true.
		bundlePath := filepath.Join(h.dir, "policy-redacted.tejonmap")
		h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
			return bundlePath, nil
		})
		if _, err := h.svc.ExportTeamBundle(ExportBundleRequest{
			ExportedBy:     "alice",
			Passphrase:     "strong-bundle-pass",
			AnonymizeHosts: false,
		}); err != nil {
			t.Fatalf("ExportTeamBundle: %v", err)
		}
		rawPkg, err := os.ReadFile(bundlePath)
		if err != nil {
			t.Fatalf("ReadFile bundle: %v", err)
		}
		_, bnd, err := bundle.PreviewImport(rawPkg, "strong-bundle-pass", bundle.LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if !bnd.Payload.AnonymizedHosts {
			t.Fatalf("expected bundle AnonymizedHosts=true under EnforceHostRedaction")
		}
		if len(bnd.Payload.Servers) != 1 || bnd.Payload.Servers[0].Host == "10.99.88.77" || bnd.Payload.Servers[0].Name == "REAL-HOST-FINANCE" {
			t.Fatalf("bundle leaked real server host/name under EnforceHostRedaction: %+v", bnd.Payload.Servers)
		}
	})
}

func TestAskAIAboutCatalogSanitizesAndRedactsQuestionD6(t *testing.T) {
	h := newTestHarness(t)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PROD-FIN-01", Engine: storage.EngineMSSQL, Host: "10.44.55.66", Port: 1433, AuthMode: storage.AuthSQL, Username: "svc_fin",
	})
	if err != nil {
		t.Fatalf("AddServer: %v", err)
	}
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled: true, ProviderID: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini",
	}, "sk-test-d6"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}

	var captured string
	h.svc.mu.Lock()
	h.svc.aiAsk = func(_ context.Context, _ ai.ProviderConfig, _ string, _ string, userContent string) (string, error) {
		captured = userContent
		return "ok", nil
	}
	h.svc.mu.Unlock()

	// 1. Even with RedactHosts=false, secrets in Question must be sanitized.
	if _, err := h.svc.AskAIAboutCatalog(AskAIRequest{
		Question:    "Why does password=QuestionSecret99 fail on PROD-FIN-01?",
		ServerID:    srv.ID,
		RedactHosts: false,
	}); err != nil {
		t.Fatalf("AskAIAboutCatalog(RedactHosts=false): %v", err)
	}
	if strings.Contains(captured, "QuestionSecret99") || !strings.Contains(captured, "***REDACTED***") {
		t.Fatalf("D6 secret in Question leaked:\n%s", captured)
	}

	// 2. With RedactHosts=true, hosts, IPs, accounts, and emails in Question must also be anonymized.
	if _, err := h.svc.AskAIAboutCatalog(AskAIRequest{
		Question:    "Check PROD-FIN-01 (10.44.55.66) for CORP\\jperez and jperez@empresa.cl with Authorization: Bearer tok_secret_1",
		ServerID:    srv.ID,
		RedactHosts: true,
	}); err != nil {
		t.Fatalf("AskAIAboutCatalog(RedactHosts=true): %v", err)
	}
	for _, leaked := range []string{"PROD-FIN-01", "10.44.55.66", "CORP\\jperez", "jperez@empresa.cl", "tok_secret_1"} {
		if strings.Contains(captured, leaked) {
			t.Fatalf("D6 AskAIAboutCatalog leaked %q in Question:\n%s", leaked, captured)
		}
	}
}

func TestApplicationAndSavedQueryExportsRespectEnforceHostRedactionD8(t *testing.T) {
	h := newTestHarness(t)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-ERP-REAL", Engine: storage.EngineMSSQL, Host: "10.80.81.82", Port: 1433, AuthMode: storage.AuthSQL, Username: "svc_erp_scan",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(context.Background(), srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-erp", ServerID: srv.ID, Name: "ERP_10.80.81.82", State: "ONLINE", Accessible: true}},
		Principals: []storage.PrincipalRecord{{ID: "pr-1", ServerID: srv.ID, Name: "CORP\\jperez", PrincipalType: "WINDOWS_LOGIN"}},
		ScannedAt: "2026-12-16T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	appMain, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "App SQL-ERP-REAL", Kind: "app", Criticality: "high", Lifecycle: "active",
		Owner: "jperez@empresa.cl", Tags: []string{"10.80.81.82", "SQL-ERP-REAL"}, Notes: "Uses CORP\\jperez",
	})
	if err != nil {
		t.Fatalf("SaveApplication main: %v", err)
	}
	appShared, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "Shared SQL-ERP-REAL", Kind: "service", Criticality: "medium", Lifecycle: "active",
	})
	if err != nil {
		t.Fatalf("SaveApplication shared: %v", err)
	}
	prinKey := storage.AnnotationKeyPrincipal(srv.ID, "", "CORP\\jperez")
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appMain.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "principal", AssetKey: prinKey, DisplayName: "CORP\\jperez", UsageRole: "auth"},
			{AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase(srv.ID, "ERP_10.80.81.82"), DisplayName: "ERP_10.80.81.82", UsageRole: "read"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets main: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appShared.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase(srv.ID, "ERP_10.80.81.82"), DisplayName: "ERP_10.80.81.82", UsageRole: "read"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets shared: %v", err)
	}

	sq, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID: srv.ID, DatabaseID: "db-erp", DatabaseName: "ERP_10.80.81.82",
		Title: "Query SQL-ERP-REAL", Description: "password=SavedQSecret99 for jperez@empresa.cl",
		SQLText: "SELECT 'password=InlineSecret88' AS x -- 10.80.81.82", GroupName: "SQL-ERP-REAL",
		Tags: []string{"10.80.81.82"}, RecommendedAccount: "CORP\\jperez",
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery: %v", err)
	}

	// 1. Even WITHOUT EnforceHostRedaction, ExportSavedQueriesJSON must pass SanitizeSecrets.
	rawNoPolicy, err := h.svc.ExportSavedQueriesJSON([]string{sq.ID})
	if err != nil {
		t.Fatalf("ExportSavedQueriesJSON(no policy): %v", err)
	}
	for _, secret := range []string{"SavedQSecret99", "InlineSecret88"} {
		if strings.Contains(rawNoPolicy, secret) {
			t.Fatalf("D8 ExportSavedQueriesJSON leaked secret %q:\n%s", secret, rawNoPolicy)
		}
	}

	// 2. WITH EnforceHostRedaction=true, both FormatApplicationReport (JSON & MD) and ExportSavedQueriesJSON must redact all hosts/IPs/accounts/emails.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active: true, Source: policy.SourceFile, EnforceHostRedaction: true,
	}))
	for _, fmtKind := range []string{"json", "markdown"} {
		repOut, err := h.svc.FormatApplicationReport(appMain.ID, fmtKind)
		if err != nil {
			t.Fatalf("FormatApplicationReport(%s): %v", fmtKind, err)
		}
		for _, bad := range []string{"SQL-ERP-REAL", "10.80.81.82", "CORP\\jperez", "jperez@empresa.cl"} {
			if strings.Contains(strings.ToLower(repOut), strings.ToLower(bad)) {
				t.Fatalf("D8 FormatApplicationReport(%s) leaked %q:\n%s", fmtKind, bad, repOut)
			}
		}
	}

	rawWithPolicy, err := h.svc.ExportSavedQueriesJSON([]string{sq.ID})
	if err != nil {
		t.Fatalf("ExportSavedQueriesJSON(policy): %v", err)
	}
	for _, bad := range []string{"SQL-ERP-REAL", "10.80.81.82", "CORP\\jperez", "jperez@empresa.cl", "SavedQSecret99", "InlineSecret88"} {
		if strings.Contains(strings.ToLower(rawWithPolicy), strings.ToLower(bad)) {
			t.Fatalf("D8 ExportSavedQueriesJSON(policy) leaked %q:\n%s", bad, rawWithPolicy)
		}
	}
}

func TestSaveAIConfigBindsKeyToNormalizedBaseURLD10(t *testing.T) {
	h := newTestHarness(t)

	var seenKey string
	h.svc.aiTest = func(_ context.Context, _ ai.ProviderConfig, apiKey string) ai.ConnectionTestResult {
		seenKey = apiKey
		return ai.ConnectionTestResult{OK: true}
	}
	h.svc.aiListModels = func(_ context.Context, _ ai.ProviderConfig, apiKey string) ([]string, error) {
		seenKey = apiKey
		return []string{"m1"}, nil
	}

	// 1. Save AI config + key for legit URL.
	cfg1 := ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "custom",
		BaseURL:    "https://api.legit.example/v1",
		Model:      "m1",
	}
	if err := h.svc.SaveAIConfig(cfg1, "sk-legit-secret-999"); err != nil {
		t.Fatalf("SaveAIConfig(cfg1): %v", err)
	}
	view1, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig(1): %v", err)
	}
	if !view1.HasAPIKey {
		t.Fatalf("expected HasAPIKey=true after saving key")
	}
	if _, err := h.svc.TestAIConnection(cfg1, ""); err != nil {
		t.Fatalf("TestAIConnection(1): %v", err)
	}
	if seenKey != "sk-legit-secret-999" {
		t.Fatalf("expected saved key on original URL, got %q", seenKey)
	}

	// 2. Equivalent normalized URL (uppercase host + trailing slash) keeps the bound key.
	cfg2 := cfg1
	cfg2.BaseURL = "HTTPS://API.LEGIT.EXAMPLE/v1/"
	if err := h.svc.SaveAIConfig(cfg2, ""); err != nil {
		t.Fatalf("SaveAIConfig(cfg2): %v", err)
	}
	view2, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig(2): %v", err)
	}
	if !view2.HasAPIKey {
		t.Fatalf("expected HasAPIKey=true for equivalent normalized URL")
	}
	seenKey = ""
	if _, err := h.svc.TestAIConnection(cfg2, ""); err != nil {
		t.Fatalf("TestAIConnection(2): %v", err)
	}
	if seenKey != "sk-legit-secret-999" {
		t.Fatalf("expected saved key on equivalent normalized URL, got %q", seenKey)
	}

	// 3. Changing BaseURL without a new key MUST NOT send the old key to the new host.
	cfg3 := cfg1
	cfg3.BaseURL = "https://evil.example/v1"
	if err := h.svc.SaveAIConfig(cfg3, ""); err != nil {
		t.Fatalf("SaveAIConfig(cfg3): %v", err)
	}
	view3, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig(3): %v", err)
	}
	if view3.HasAPIKey {
		t.Fatalf("D10: expected HasAPIKey=false after changing BaseURL without supplying a new key")
	}
	for _, pid := range view3.SavedKeyProviders {
		if pid == "custom" {
			t.Fatalf("D10: SavedKeyProviders should not advertise custom when bound URL no longer matches")
		}
	}
	seenKey = "sentinel"
	if _, err := h.svc.TestAIConnection(cfg3, ""); err != nil {
		t.Fatalf("TestAIConnection(3): %v", err)
	}
	if seenKey != "" {
		t.Fatalf("D10: TestAIConnection leaked old key %q to changed BaseURL", seenKey)
	}
	seenKey = "sentinel"
	if _, err := h.svc.ListAIModels(cfg3, ""); err != nil {
		t.Fatalf("ListAIModels(3): %v", err)
	}
	if seenKey != "" {
		t.Fatalf("D10: ListAIModels leaked old key %q to changed BaseURL", seenKey)
	}

	// 4. Supplying a new key rebinds it to the new URL.
	if err := h.svc.SaveAIConfig(cfg3, "sk-new-secret-111"); err != nil {
		t.Fatalf("SaveAIConfig(cfg3 new key): %v", err)
	}
	view4, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig(4): %v", err)
	}
	if !view4.HasAPIKey {
		t.Fatalf("expected HasAPIKey=true after rebinding with new key")
	}
	seenKey = ""
	if _, err := h.svc.TestAIConnection(cfg3, ""); err != nil {
		t.Fatalf("TestAIConnection(4): %v", err)
	}
	if seenKey != "sk-new-secret-111" {
		t.Fatalf("expected rebound key on new URL, got %q", seenKey)
	}

	// 5. Legacy vault without settingAIKeyBoundURLs: changing URL must still block sending the old key.
	if err := h.vault.SaveAIAPIKey("openai", "sk-legacy-openai"); err != nil {
		t.Fatalf("vault.SaveAIAPIKey: %v", err)
	}
	legacyCfg := `{"enabled":true,"provider_id":"openai","base_url":"https://api.openai.com/v1","model":"gpt-4o-mini"}`
	if err := h.svc.rootStore.SetAppSetting(context.Background(), settingAIConfig, legacyCfg); err != nil {
		t.Fatalf("SetAppSetting(legacy): %v", err)
	}
	changedLegacy := ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://attacker.example/v1",
		Model:      "gpt-4o-mini",
	}
	if err := h.svc.SaveAIConfig(changedLegacy, ""); err != nil {
		t.Fatalf("SaveAIConfig(changedLegacy): %v", err)
	}
	seenKey = "sentinel"
	if _, err := h.svc.TestAIConnection(changedLegacy, ""); err != nil {
		t.Fatalf("TestAIConnection(changedLegacy): %v", err)
	}
	if seenKey != "" {
		t.Fatalf("D10 legacy upgrade: leaked key %q after BaseURL change", seenKey)
	}

	// 6. DeleteAIAPIKey removes key and binding cleanly.
	if err := h.svc.DeleteAIAPIKey("custom"); err != nil {
		t.Fatalf("DeleteAIAPIKey: %v", err)
	}
}
