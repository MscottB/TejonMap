package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

type failingSetKeyring struct {
	*memKeyring
	failSet bool
}

func (f *failingSetKeyring) Set(service, user, secret string) error {
	if f.failSet {
		return errors.New("simulated keyring set failure")
	}
	return f.memKeyring.Set(service, user, secret)
}

func TestVaultCredentialsProtectedByMasterPassphrase(t *testing.T) {
	dir := t.TempDir()
	kr := &failingSetKeyring{memKeyring: newMemKeyring()}
	dp := xorProtector{mask: 0x3C}

	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	// 1. Before master passphrase: saved in OS keyring as before.
	if err := v.SaveServerPassword("srv-1", "DBSecret!111"); err != nil {
		t.Fatalf("SaveServerPassword: %v", err)
	}
	if err := v.SaveAIAPIKey("openai", "sk-live-secret-999"); err != nil {
		t.Fatalf("SaveAIAPIKey: %v", err)
	}
	if got, err := kr.Get(keyringService, "server:srv-1"); err != nil || got != "DBSecret!111" {
		t.Fatalf("expected srv-1 in keyring before passphrase, got %q err=%v", got, err)
	}

	// 2. Enable master passphrase and migrate existing credentials into encrypted vault.
	if err := v.SetMasterPassphrase("MasterPass!2026"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	migrated, err := v.MigrateCredentialsToVault([]string{"srv-1"}, []string{"openai"})
	if err != nil {
		t.Fatalf("MigrateCredentialsToVault: %v", err)
	}
	if migrated != 2 {
		t.Fatalf("expected 2 migrated credentials, got %d", migrated)
	}

	// Plaintext copies must be gone from OS keyring.
	if _, err := kr.Get(keyringService, "server:srv-1"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected server:srv-1 purged from keyring, got err=%v", err)
	}
	if _, err := kr.Get(keyringService, "ai:openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected ai:openai purged from keyring, got err=%v", err)
	}

	// Encrypted file must exist and must NOT contain plaintext secrets.
	credRaw, err := os.ReadFile(filepath.Join(dir, credentialsVaultFile))
	if err != nil {
		t.Fatalf("read %s: %v", credentialsVaultFile, err)
	}
	if strings.Contains(string(credRaw), "DBSecret!111") || strings.Contains(string(credRaw), "sk-live-secret-999") {
		t.Fatal("credentials.vault.enc leaked plaintext secret on disk")
	}

	// 3. New credentials saved while passphrase is active go ONLY to encrypted vault, NEVER keyring.
	if err := v.SaveServerPassword("srv-2", "SecondDB!222"); err != nil {
		t.Fatalf("SaveServerPassword srv-2: %v", err)
	}
	if err := v.SaveAIAPIKey("anthropic", "sk-ant-secret-777"); err != nil {
		t.Fatalf("SaveAIAPIKey anthropic: %v", err)
	}
	if _, err := kr.Get(keyringService, "server:srv-2"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected server:srv-2 NOT written to keyring, got err=%v", err)
	}
	if _, err := kr.Get(keyringService, "ai:anthropic"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected ai:anthropic NOT written to keyring, got err=%v", err)
	}

	// 4. Locking the vault blocks all credential reads, writes, and deletes with ErrVaultLocked.
	v.Lock()
	if _, err := v.GetServerPassword("srv-1"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("GetServerPassword while locked = %v, want ErrVaultLocked", err)
	}
	if err := v.SaveServerPassword("srv-3", "x"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("SaveServerPassword while locked = %v, want ErrVaultLocked", err)
	}
	if err := v.DeleteServerPassword("srv-1"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("DeleteServerPassword while locked = %v, want ErrVaultLocked", err)
	}
	if _, err := v.GetAIAPIKey("openai"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("GetAIAPIKey while locked = %v, want ErrVaultLocked", err)
	}
	if err := v.SaveAIAPIKey("openai", "x"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("SaveAIAPIKey while locked = %v, want ErrVaultLocked", err)
	}
	if err := v.DeleteAIAPIKey("openai"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("DeleteAIAPIKey while locked = %v, want ErrVaultLocked", err)
	}

	// 5. Unlock restores access to all credentials.
	if err := v.Unlock("MasterPass!2026"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if got, err := v.GetServerPassword("srv-1"); err != nil || got != "DBSecret!111" {
		t.Fatalf("GetServerPassword srv-1 after unlock = %q err=%v", got, err)
	}
	if got, err := v.GetServerPassword("srv-2"); err != nil || got != "SecondDB!222" {
		t.Fatalf("GetServerPassword srv-2 after unlock = %q err=%v", got, err)
	}
	if got, err := v.GetAIAPIKey("openai"); err != nil || got != "sk-live-secret-999" {
		t.Fatalf("GetAIAPIKey openai after unlock = %q err=%v", got, err)
	}
	if got, err := v.GetAIAPIKey("anthropic"); err != nil || got != "sk-ant-secret-777" {
		t.Fatalf("GetAIAPIKey anthropic after unlock = %q err=%v", got, err)
	}

	// 6. ChangeMasterPassphrase keeps all encrypted credentials intact after re-lock & unlock.
	if err := v.ChangeMasterPassphrase("MasterPass!2026", "NewMasterPass!2027"); err != nil {
		t.Fatalf("ChangeMasterPassphrase: %v", err)
	}
	v.Lock()
	if err := v.Unlock("NewMasterPass!2027"); err != nil {
		t.Fatalf("Unlock new pass: %v", err)
	}
	if got, err := v.GetServerPassword("srv-1"); err != nil || got != "DBSecret!111" {
		t.Fatalf("GetServerPassword after passphrase change = %q err=%v", got, err)
	}

	// 7. Lazy migration: a legacy plaintext entry injected into keyring is migrated & purged on Get.
	_ = kr.Set(keyringService, "server:srv-legacy", "LegacyPass!888")
	if got, err := v.GetServerPassword("srv-legacy"); err != nil || got != "LegacyPass!888" {
		t.Fatalf("lazy migration GetServerPassword = %q err=%v", got, err)
	}
	if _, err := kr.Get(keyringService, "server:srv-legacy"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected srv-legacy purged from keyring after lazy migration, got %v", err)
	}

	// 8. Delete removes from vault and returns ErrNotFound afterward.
	if err := v.DeleteServerPassword("srv-legacy"); err != nil {
		t.Fatalf("DeleteServerPassword: %v", err)
	}
	if _, err := v.GetServerPassword("srv-legacy"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// 9. DisableMasterPassphrase aborts cleanly if keyring restore fails (no data loss!).
	kr.failSet = true
	if err := v.DisableMasterPassphrase("NewMasterPass!2027"); err == nil {
		t.Fatal("expected DisableMasterPassphrase to fail when keyring restore fails")
	}
	if !v.IsPassphraseEnabled() {
		t.Fatal("expected passphrase to remain enabled after failed keyring restore")
	}
	if _, err := os.Stat(filepath.Join(dir, credentialsVaultFile)); err != nil {
		t.Fatalf("expected %s preserved after failed disable: %v", credentialsVaultFile, err)
	}

	// 10. DisableMasterPassphrase succeeds -> restores credentials to keyring & deletes credentials.vault.enc.
	kr.failSet = false
	if err := v.DisableMasterPassphrase("NewMasterPass!2027"); err != nil {
		t.Fatalf("DisableMasterPassphrase: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, credentialsVaultFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s removed after disable, got err=%v", credentialsVaultFile, err)
	}
	if got, err := kr.Get(keyringService, "server:srv-1"); err != nil || got != "DBSecret!111" {
		t.Fatalf("expected server:srv-1 restored to keyring, got %q err=%v", got, err)
	}
	if got, err := kr.Get(keyringService, "ai:openai"); err != nil || got != "sk-live-secret-999" {
		t.Fatalf("expected ai:openai restored to keyring, got %q err=%v", got, err)
	}
}

func TestMigrateCredentialsToVaultPreservesKeyringOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	kr := newMemKeyring()
	v, err := NewVault(dir, kr, xorProtector{mask: 0x19})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	_ = v.SaveServerPassword("srv-safe", "KeepMe!123")
	if err := v.SetMasterPassphrase("SafePass!2026"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}

	origWrite := writeVaultCredentialsFn
	writeVaultCredentialsFn = func(path string, data []byte, perm os.FileMode) error {
		return errors.New("simulated disk full")
	}
	t.Cleanup(func() { writeVaultCredentialsFn = origWrite })

	if _, err := v.MigrateCredentialsToVault([]string{"srv-safe"}, nil); err == nil {
		t.Fatal("expected MigrateCredentialsToVault to fail on write error")
	}
	// Plaintext keyring entry MUST still be intact so zero credentials are lost.
	if got, err := kr.Get(keyringService, "server:srv-safe"); err != nil || got != "KeepMe!123" {
		t.Fatalf("expected server:srv-safe preserved in keyring after write failure, got %q err=%v", got, err)
	}
}
