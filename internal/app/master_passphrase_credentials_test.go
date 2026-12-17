package app

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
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
