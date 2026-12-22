package app

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
	_ "modernc.org/sqlite"
	"tejonmap/internal/ai"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func TestMasterPassphraseProtectsServerPasswordsAndAIKeysEndToEnd(t *testing.T) {
	h := newTestHarness(t)

	// 1. Save a server password and an AI API key before enabling master passphrase.
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "Prod SQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.1",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "tejonmap_ro",
		Password:     "ProdRO!Pass99",
		TLSMode:      storage.TLSStrict,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "sk-prod-ai-key-42"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}

	// Initially present in OS keyring.
	if got, err := h.kr.Get("TejonMap", "server:"+srv.ID); err != nil || got != "ProdRO!Pass99" {
		t.Fatalf("expected server password in keyring before passphrase, got %q err=%v", got, err)
	}
	if got, err := h.kr.Get("TejonMap", "ai:openai"); err != nil || got != "sk-prod-ai-key-42" {
		t.Fatalf("expected AI key in keyring before passphrase, got %q err=%v", got, err)
	}

	// 2. Enable master passphrase -> migrates both into encrypted vault and purges keyring.
	if err := h.svc.SetMasterPassphrase("MasterSecret!2026"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if _, err := h.kr.Get("TejonMap", "server:"+srv.ID); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected server password purged from keyring, got err=%v", err)
	}
	if _, err := h.kr.Get("TejonMap", "ai:openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected AI key purged from keyring, got err=%v", err)
	}

	// 3. Lock vault -> credentials are unreadable even via direct vault calls.
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if _, err := h.vault.GetServerPassword(srv.ID); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked for server password while locked, got %v", err)
	}
	if _, err := h.vault.GetAIAPIKey("openai"); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked for AI key while locked, got %v", err)
	}

	// 4. Simulate pre-v2.28.0 upgrade: a legacy keyring entry still exists while locked -> UnlockVault migrates it eagerly!
	_ = h.kr.Set("TejonMap", "ai:anthropic", "sk-ant-legacy-123")
	if err := h.svc.UnlockVault("MasterSecret!2026"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}
	if _, err := h.kr.Get("TejonMap", "ai:anthropic"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected legacy ai:anthropic eagerly migrated & purged on UnlockVault, got err=%v", err)
	}
	if got, err := h.vault.GetAIAPIKey("anthropic"); err != nil || got != "sk-ant-legacy-123" {
		t.Fatalf("expected migrated ai:anthropic in vault, got %q err=%v", got, err)
	}

	// Views report saved credentials accurately after unlock.
	servers, err := h.svc.ListServers()
	if err != nil || len(servers) != 1 || !servers[0].HasSavedPassword {
		t.Fatalf("expected HasSavedPassword=true after unlock, got %+v err=%v", servers, err)
	}
	aiCfg, err := h.svc.GetAIConfig()
	if err != nil || !aiCfg.HasAPIKey {
		t.Fatalf("expected HasAPIKey=true after unlock, got %+v err=%v", aiCfg, err)
	}

	// 5. Disable master passphrase -> restores credentials cleanly to OS keyring.
	if err := h.svc.DisableMasterPassphrase("MasterSecret!2026"); err != nil {
		t.Fatalf("DisableMasterPassphrase: %v", err)
	}
	if got, err := h.kr.Get("TejonMap", "server:"+srv.ID); err != nil || got != "ProdRO!Pass99" {
		t.Fatalf("expected server password restored to keyring after disable, got %q err=%v", got, err)
	}
	if got, err := h.kr.Get("TejonMap", "ai:openai"); err != nil || got != "sk-prod-ai-key-42" {
		t.Fatalf("expected AI key restored to keyring after disable, got %q err=%v", got, err)
	}
}

func TestSetMasterPassphraseRotatesDEKAcrossAllWorkspacesAndAuditChain(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// Create a primary server + audit event + AI key.
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "Primary",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.30.40",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "Primary!PW",
		TLSMode:      storage.TLSStrict,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "sk-rotate-key"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}
	if _, err := h.store.AppendSecurityAuditEvent(ctx, storage.SecurityAuditRecord{
		EventType:    "server_saved",
		Severity:     "info",
		WorkspaceID:  DefaultWorkspaceID,
		ActorOS:      "alice",
		ServerID:     srv.ID,
		ServerName:   "Primary",
		Summary:      "Saved server",
		DetailsJSON:  `{"ok":true}`,
	}); err != nil {
		t.Fatalf("AppendSecurityAuditEvent: %v", err)
	}

	// Create an isolated secondary workspace with an encrypted annotation.
	wsID := "ws-00000000-0000-0000-0000-000000000001"
	wsPath, err := h.svc.workspaceDBPath(wsID)
	if err != nil {
		t.Fatalf("workspaceDBPath: %v", err)
	}
	wsStore, err := storage.Open(wsPath, h.vault)
	if err != nil {
		t.Fatalf("storage.Open ws: %v", err)
	}
	if _, err := wsStore.UpsertAnnotation(ctx, storage.AnnotationRecord{
		TargetKind: "database",
		TargetKey:  "ws-srv/Payroll",
		Notes:      "confidential payroll note",
		Source:     "human",
	}); err != nil {
		_ = wsStore.Close()
		t.Fatalf("UpsertAnnotation ws: %v", err)
	}
	_ = wsStore.Close()
	if err := h.svc.saveWorkspaceRegistry(ctx, []workspaceRegistryEntry{{
		ID:         wsID,
		Name:       "Secondary WS",
		ImportedAt: "2026-12-01T00:00:00Z",
	}}); err != nil {
		t.Fatalf("saveWorkspaceRegistry: %v", err)
	}

	// Capture old vault.key backup before rotation.
	oldVaultDir := t.TempDir()
	oldKeyBytes, err := os.ReadFile(filepath.Join(h.vault.AppDir(), "vault.key"))
	if err != nil {
		t.Fatalf("read old vault.key: %v", err)
	}
	if err := os.WriteFile(filepath.Join(oldVaultDir, "vault.key"), oldKeyBytes, 0o600); err != nil {
		t.Fatalf("copy old vault.key: %v", err)
	}
	oldVault, err := secrets.NewVault(oldVaultDir, newMemKeyring(), xorProtector{mask: 0x5A})
	if err != nil {
		t.Fatalf("NewVault old copy: %v", err)
	}

	// Rotate via ChangeMasterPassphrase when disabled (must delegate to SetMasterPassphrase).
	if err := h.svc.ChangeMasterPassphrase("", "NewMaster!2026"); err != nil {
		t.Fatalf("ChangeMasterPassphrase (when disabled): %v", err)
	}

	// Verify old vault.key copy CANNOT decrypt root DB servers.host or secondary WS annotations.notes.
	readRawCol := func(dbPath, query string) string {
		t.Helper()
		db, oErr := sql.Open("sqlite", dbPath)
		if oErr != nil {
			t.Fatalf("sql.Open %s: %v", dbPath, oErr)
		}
		defer db.Close()
		var val string
		if qErr := db.QueryRowContext(ctx, query).Scan(&val); qErr != nil {
			t.Fatalf("query %s on %s: %v", query, dbPath, qErr)
		}
		return val
	}
	rawHost := readRawCol(h.store.DBPath(), `SELECT host FROM servers WHERE id = '`+srv.ID+`'`)
	if _, err := oldVault.Decrypt(rawHost); err == nil {
		t.Fatal("expected old vault.key copy unable to decrypt root servers.host after rotation")
	}
	rawWSNote := readRawCol(wsPath, `SELECT notes FROM annotations WHERE target_key = 'ws-srv/Payroll'`)
	if _, err := oldVault.Decrypt(rawWSNote); err == nil {
		t.Fatal("expected old vault.key copy unable to decrypt secondary workspace annotations.notes after rotation")
	}

	// Lock & unlock and verify data, credentials, secondary workspace, and audit chain integrity.
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if err := h.svc.UnlockVault("NewMaster!2026"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}
	srvs, err := h.svc.ListServers()
	if err != nil || len(srvs) != 1 || srvs[0].Host != "10.20.30.40" || !srvs[0].HasSavedPassword {
		t.Fatalf("unexpected servers after unlock: %+v err=%v", srvs, err)
	}
	if pw, err := h.vault.GetServerPassword(srv.ID); err != nil || pw != "Primary!PW" {
		t.Fatalf("unexpected server password after unlock: %q err=%v", pw, err)
	}
	if key, err := h.vault.GetAIAPIKey("openai"); err != nil || key != "sk-rotate-key" {
		t.Fatalf("unexpected AI key after unlock: %q err=%v", key, err)
	}
	ver, err := h.store.VerifySecurityAuditChain(ctx)
	if err != nil || !ver.Valid || ver.TotalEntries != 1 {
		t.Fatalf("expected valid audit chain after rotation, got %+v err=%v", ver, err)
	}
	wsCheck, err := storage.Open(wsPath, h.vault)
	if err != nil {
		t.Fatalf("reopen secondary workspace: %v", err)
	}
	defer wsCheck.Close()
	anns, err := wsCheck.ListAnnotations(ctx, "database", "ws-srv/Payroll")
	if err != nil || len(anns) != 1 || anns[0].Notes != "confidential payroll note" {
		t.Fatalf("unexpected secondary workspace annotations after rotation: %+v err=%v", anns, err)
	}
}

func TestSetMasterPassphraseAbortsOnUnopenableWorkspaceDB(t *testing.T) {
	h := newTestHarness(t)
	badWSPath, err := h.svc.workspaceDBPath("ws-00000000-0000-0000-0000-000000000bad")
	if err != nil {
		t.Fatalf("workspaceDBPath: %v", err)
	}
	if err := os.WriteFile(badWSPath, []byte("not a valid sqlite database"), 0o600); err != nil {
		t.Fatalf("write corrupt ws db: %v", err)
	}
	if err := h.svc.SetMasterPassphrase("ShouldAbort!2026"); err == nil {
		t.Fatal("expected SetMasterPassphrase to abort when a workspace DB cannot be opened")
	}
	if h.vault.IsPassphraseEnabled() {
		t.Fatal("expected passphrase to remain disabled when preflight workspace open fails")
	}
}
