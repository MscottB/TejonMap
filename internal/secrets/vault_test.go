package secrets

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

type memKeyring struct {
	data map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{data: make(map[string]string)}
}

func (m *memKeyring) key(service, user string) string {
	return service + "\x00" + user
}

func (m *memKeyring) Set(service, user, secret string) error {
	m.data[m.key(service, user)] = secret
	return nil
}

func (m *memKeyring) Get(service, user string) (string, error) {
	v, ok := m.data[m.key(service, user)]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memKeyring) Delete(service, user string) error {
	k := m.key(service, user)
	if _, ok := m.data[k]; !ok {
		return keyring.ErrNotFound
	}
	delete(m.data, k)
	return nil
}

type xorProtector struct {
	mask byte
}

func (p xorProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ p.mask
	}
	return out, nil
}

func (p xorProtector) Unprotect(cipher []byte) ([]byte, error) {
	return p.Protect(cipher)
}

func TestVaultEncryptDecryptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	v, err := NewVault(dir, newMemKeyring(), xorProtector{mask: 0x5A})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	if !v.IsUnlocked() {
		t.Fatal("expected new vault without passphrase to be unlocked")
	}
	if v.IsPassphraseEnabled() {
		t.Fatal("expected passphrase to be disabled initially")
	}

	plain := "secret-host-10.20.30.40"
	enc1, err := v.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if !strings.HasPrefix(enc1, "enc:v1:") {
		t.Fatalf("expected enc:v1: prefix, got %q", enc1)
	}
	if strings.Contains(enc1, plain) {
		t.Fatalf("ciphertext unexpectedly contains plaintext: %q", enc1)
	}

	enc2, err := v.Encrypt(plain)
	if err != nil {
		t.Fatalf("second Encrypt failed: %v", err)
	}
	if enc1 == enc2 {
		t.Fatal("expected distinct ciphertexts due to random nonce")
	}

	dec, err := v.Decrypt(enc1)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("Decrypt mismatch: got %q, want %q", dec, plain)
	}

	emptyEnc, err := v.Encrypt("")
	if err != nil {
		t.Fatalf("Encrypt empty failed: %v", err)
	}
	if emptyEnc != "" {
		t.Fatalf("expected empty string preserved on Encrypt, got %q", emptyEnc)
	}
	emptyDec, err := v.Decrypt("")
	if err != nil {
		t.Fatalf("Decrypt empty failed: %v", err)
	}
	if emptyDec != "" {
		t.Fatalf("expected empty string preserved on Decrypt, got %q", emptyDec)
	}
}

func TestVaultDecryptTamperedOrWrongPassphrase(t *testing.T) {
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := xorProtector{mask: 0xA5}

	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	plain := "SELECT * FROM dbo.NominaPrivada"
	enc, err := v.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	rawB64 := strings.TrimPrefix(enc, "enc:v1:")
	payload, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		t.Fatalf("DecodeString failed: %v", err)
	}
	payload[len(payload)-1] ^= 0xFF
	tampered := "enc:v1:" + base64.StdEncoding.EncodeToString(payload)

	if _, err := v.Decrypt(tampered); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for tampered payload, got %v", err)
	}
	if _, err := v.Decrypt("not-prefixed-data"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for missing prefix, got %v", err)
	}

	if err := v.SetMasterPassphrase("clave-ok"); err != nil {
		t.Fatalf("SetMasterPassphrase failed: %v", err)
	}
	if !v.IsPassphraseEnabled() {
		t.Fatal("expected IsPassphraseEnabled to be true")
	}
	if _, err := os.Stat(filepath.Join(dir, vaultKeyFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected vault.key to be deleted after SetMasterPassphrase, got err=%v", err)
	}
	if _, err := kr.Get(keyringService, dekBackupUser); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected keyring DEK backup to be deleted after SetMasterPassphrase, got err=%v", err)
	}

	// Reload vault from disk; it must start locked.
	v2, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("reload NewVault failed: %v", err)
	}
	if !v2.IsPassphraseEnabled() {
		t.Fatal("expected reloaded vault to have passphrase enabled")
	}
	if v2.IsUnlocked() {
		t.Fatal("expected reloaded passphrase-protected vault to start locked")
	}

	if _, err := v2.Encrypt("abc"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on Encrypt while locked, got %v", err)
	}
	if _, err := v2.Decrypt(enc); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked on Decrypt while locked, got %v", err)
	}

	if err := v2.Unlock("clave-mala"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for wrong passphrase, got %v", err)
	}
	if v2.IsUnlocked() {
		t.Fatal("expected vault to remain locked after failed Unlock")
	}

	if err := v2.Unlock("clave-ok"); err != nil {
		t.Fatalf("Unlock with valid passphrase failed: %v", err)
	}
	if !v2.IsUnlocked() {
		t.Fatal("expected vault to be unlocked after valid Unlock")
	}

	dec, err := v2.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt after Unlock failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("Decrypt after Unlock mismatch: got %q, want %q", dec, plain)
	}

	v2.Lock()
	if v2.IsUnlocked() {
		t.Fatal("expected vault to be locked after Lock()")
	}
	if _, err := v2.Decrypt(enc); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked after Lock(), got %v", err)
	}
}

func TestVaultKeyringAndPassphraseHelpers(t *testing.T) {
	dir := t.TempDir()
	v, err := NewVault(dir, newMemKeyring(), xorProtector{mask: 0x33})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	if err := v.SaveServerPassword("srv-1", "S3cr3t!Pass"); err != nil {
		t.Fatalf("SaveServerPassword failed: %v", err)
	}
	pw, err := v.GetServerPassword("srv-1")
	if err != nil {
		t.Fatalf("GetServerPassword failed: %v", err)
	}
	if pw != "S3cr3t!Pass" {
		t.Fatalf("got password %q, want %q", pw, "S3cr3t!Pass")
	}
	if err := v.DeleteServerPassword("srv-1"); err != nil {
		t.Fatalf("DeleteServerPassword failed: %v", err)
	}
	if _, err := v.GetServerPassword("srv-1"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected keyring.ErrNotFound getting deleted server password, got %v", err)
	}
	if err := v.DeleteServerPassword("srv-absent"); err != nil {
		t.Fatalf("DeleteServerPassword for missing ID should be idempotent, got %v", err)
	}

	if err := v.SaveAIAPIKey("openai", "sk-test-12345"); err != nil {
		t.Fatalf("SaveAIAPIKey failed: %v", err)
	}
	key, err := v.GetAIAPIKey("openai")
	if err != nil {
		t.Fatalf("GetAIAPIKey failed: %v", err)
	}
	if key != "sk-test-12345" {
		t.Fatalf("got api key %q, want %q", key, "sk-test-12345")
	}
	if err := v.DeleteAIAPIKey("openai"); err != nil {
		t.Fatalf("DeleteAIAPIKey failed: %v", err)
	}
	if _, err := v.GetAIAPIKey("openai"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected keyring.ErrNotFound getting deleted AI API key, got %v", err)
	}
	if err := v.DeleteAIAPIKey("ai-absent"); err != nil {
		t.Fatalf("DeleteAIAPIKey for missing ID should be idempotent, got %v", err)
	}

	bundlePlain := []byte(`{"bundle_version":1,"servers":[{"id":"srv-1"}]}`)
	sealed, err := EncryptWithPassphrase(bundlePlain, "bundle-pass-2026")
	if err != nil {
		t.Fatalf("EncryptWithPassphrase failed: %v", err)
	}
	if bytes.Contains(sealed, []byte("srv-1")) {
		t.Fatal("sealed bundle unexpectedly contains plaintext")
	}

	opened, err := DecryptWithPassphrase(sealed, "bundle-pass-2026")
	if err != nil {
		t.Fatalf("DecryptWithPassphrase failed: %v", err)
	}
	if !bytes.Equal(opened, bundlePlain) {
		t.Fatalf("DecryptWithPassphrase mismatch: got %q, want %q", opened, bundlePlain)
	}

	if _, err := DecryptWithPassphrase(sealed, "wrong-bundle-pass"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on wrong bundle passphrase, got %v", err)
	}

	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := DecryptWithPassphrase(tampered, "bundle-pass-2026"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on tampered bundle, got %v", err)
	}
}

func TestWindowsDPAPIRoundTripAndRestrictedDir(t *testing.T) {
	restricted := filepath.Join(t.TempDir(), "secure-app-dir")
	if err := EnsureRestrictedDir(restricted); err != nil {
		t.Fatalf("EnsureRestrictedDir failed: %v", err)
	}
	info, err := os.Stat(restricted)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected restricted dir to exist, err=%v", err)
	}

	dp := NewWindowsDPAPI()
	secret := []byte("0123456789abcdef0123456789abcdef")
	protected, err := dp.Protect(secret)
	if err != nil {
		t.Fatalf("DPAPI Protect failed: %v", err)
	}
	if bytes.Equal(protected, secret) {
		t.Fatal("DPAPI Protect returned plaintext")
	}

	unprotected, err := dp.Unprotect(protected)
	if err != nil {
		t.Fatalf("DPAPI Unprotect failed: %v", err)
	}
	if !bytes.Equal(unprotected, secret) {
		t.Fatalf("DPAPI Unprotect mismatch: got %x, want %x", unprotected, secret)
	}

	corrupt := append([]byte(nil), protected...)
	corrupt[len(corrupt)-1] ^= 0xFF
	if _, err := dp.Unprotect(corrupt); err == nil {
		t.Fatal("expected error when unprotecting corrupted DPAPI blob")
	}
}

func TestVaultRecoversDEKFromKeyringBackup(t *testing.T) {
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := xorProtector{mask: 0x77}

	v1, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	enc, err := v1.Encrypt("persisted-secret")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	if err := os.Remove(filepath.Join(dir, "vault.key")); err != nil {
		t.Fatalf("Remove vault.key failed: %v", err)
	}

	v2, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault recovery failed: %v", err)
	}
	dec, err := v2.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt after recovery failed: %v", err)
	}
	if dec != "persisted-secret" {
		t.Fatalf("recovered decrypt mismatch: got %q", dec)
	}
}

func TestVaultCorruptAndZeroByteKeyRecovery(t *testing.T) {
	// 1. Corrupted non-empty vault.key (DPAPI unprotect failure) recovers from keyring backup.
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := NewWindowsDPAPI()

	v1, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	enc, err := v1.Encrypt("recover-from-corrupt-key")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	keyPath := filepath.Join(dir, "vault.key")
	if err := os.WriteFile(keyPath, []byte("corrupted-dpapi-blob"), 0o600); err != nil {
		t.Fatalf("WriteFile corrupt vault.key failed: %v", err)
	}

	v2, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault recovery from corrupted vault.key failed: %v", err)
	}
	dec, err := v2.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt after corrupt-key recovery failed: %v", err)
	}
	if dec != "recover-from-corrupt-key" {
		t.Fatalf("recovered decrypt mismatch: got %q", dec)
	}

	// 2. 0-byte vault.key recovers from keyring backup too.
	if err := os.WriteFile(keyPath, []byte{}, 0o600); err != nil {
		t.Fatalf("WriteFile 0-byte vault.key failed: %v", err)
	}
	v3, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault recovery from 0-byte vault.key failed: %v", err)
	}
	if dec3, err := v3.Decrypt(enc); err != nil || dec3 != "recover-from-corrupt-key" {
		t.Fatalf("Decrypt after 0-byte recovery failed: dec=%q err=%v", dec3, err)
	}

	// 3. 0-byte vault.key with NO keyring backup must return an error rather than minting a new DEK.
	dirZeroNoBackup := t.TempDir()
	zeroKeyPath := filepath.Join(dirZeroNoBackup, "vault.key")
	if err := os.WriteFile(zeroKeyPath, []byte{}, 0o600); err != nil {
		t.Fatalf("WriteFile 0-byte vault.key failed: %v", err)
	}
	if _, err := NewVault(dirZeroNoBackup, newMemKeyring(), dp); err == nil {
		t.Fatal("expected error when 0-byte vault.key exists without keyring backup")
	}
	info, statErr := os.Stat(zeroKeyPath)
	if statErr != nil || info.Size() != 0 {
		t.Fatalf("expected 0-byte vault.key not to be overwritten on failure, err=%v size=%v", statErr, info)
	}

	// 4. Corrupted vault.key with NO keyring backup must also return an error.
	dirCorruptNoBackup := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirCorruptNoBackup, "vault.key"), []byte("bad"), 0o600); err != nil {
		t.Fatalf("WriteFile corrupt vault.key failed: %v", err)
	}
	if _, err := NewVault(dirCorruptNoBackup, newMemKeyring(), dp); err == nil {
		t.Fatal("expected error when corrupted vault.key exists without keyring backup")
	}
}

func TestVaultEdgeCasesAndValidation(t *testing.T) {
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := xorProtector{mask: 0x11}

	if NewOSKeyring() == nil {
		t.Fatal("expected NewOSKeyring to return non-nil")
	}
	if _, err := NewVault("", kr, dp); err == nil {
		t.Fatal("expected error for empty appDir")
	}
	if _, err := NewVault(dir, nil, dp); err == nil {
		t.Fatal("expected error for nil keyring")
	}
	if _, err := NewVault(dir, kr, nil); err == nil {
		t.Fatal("expected error for nil data protector")
	}
	if err := EnsureRestrictedDir(""); err == nil {
		t.Fatal("expected error for empty restricted dir path")
	}

	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	// Lock & Unlock without passphrase reloads DEK via DPAPI.
	enc, err := v.Encrypt("reload-without-pass")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	v.Lock()
	if err := v.SetMasterPassphrase("cannot-set-while-locked"); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
	if err := v.Unlock(""); err != nil {
		t.Fatalf("Unlock without passphrase failed: %v", err)
	}
	if dec, err := v.Decrypt(enc); err != nil || dec != "reload-without-pass" {
		t.Fatalf("Decrypt after non-passphrase unlock failed: dec=%q err=%v", dec, err)
	}

	if err := v.SetMasterPassphrase(""); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for empty passphrase, got %v", err)
	}
	if err := v.SetMasterPassphrase("valid-pass"); err != nil {
		t.Fatalf("SetMasterPassphrase failed: %v", err)
	}
	v.Lock()
	if err := v.Unlock(""); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for empty Unlock, got %v", err)
	}

	if err := v.SaveServerPassword("", "pw"); err == nil {
		t.Fatal("expected error for empty serverID on Save")
	}
	if _, err := v.GetServerPassword(""); err == nil {
		t.Fatal("expected error for empty serverID on Get")
	}
	if err := v.DeleteServerPassword(""); err == nil {
		t.Fatal("expected error for empty serverID on Delete")
	}
	if err := v.SaveAIAPIKey("", "k"); err == nil {
		t.Fatal("expected error for empty providerID on Save")
	}
	if _, err := v.GetAIAPIKey(""); err == nil {
		t.Fatal("expected error for empty providerID on Get")
	}
	if err := v.DeleteAIAPIKey(""); err == nil {
		t.Fatal("expected error for empty providerID on Delete")
	}

	if _, err := EncryptWithPassphrase([]byte("x"), ""); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase for empty bundle passphrase, got %v", err)
	}
	if _, err := DecryptWithPassphrase([]byte("short"), "pw"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for short bundle, got %v", err)
	}
	if _, err := DecryptWithPassphrase(make([]byte, 64), ""); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for empty passphrase, got %v", err)
	}
	if _, err := NewWindowsDPAPI().Unprotect(nil); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for empty DPAPI blob, got %v", err)
	}
}

type failingDeleteKeyring struct {
	*memKeyring
	deleteErr error
}

func (f *failingDeleteKeyring) Delete(service, user string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return f.memKeyring.Delete(service, user)
}

func TestSetMasterPassphraseFailsOnUnexpectedDeleteError(t *testing.T) {
	dir := t.TempDir()
	kr := &failingDeleteKeyring{
		memKeyring: newMemKeyring(),
		deleteErr:  errors.New("keyring backend unavailable"),
	}
	v, err := NewVault(dir, kr, xorProtector{mask: 0x42})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	if err := v.SetMasterPassphrase("strong-pass"); err == nil {
		t.Fatal("expected SetMasterPassphrase to fail when keyring delete returns unexpected error")
	}
}
