package secrets

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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

type taggedTestProtector struct {
	mask byte
}

func (p taggedTestProtector) Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, ErrDecryptFailed
	}
	out := make([]byte, 5+len(plain))
	copy(out[:5], "TAG1:")
	for i, b := range plain {
		out[5+i] = b ^ p.mask
	}
	return out, nil
}

func (p taggedTestProtector) Unprotect(cipher []byte) ([]byte, error) {
	if len(cipher) <= 5 || string(cipher[:5]) != "TAG1:" {
		return nil, ErrDecryptFailed
	}
	out := make([]byte, len(cipher)-5)
	for i, b := range cipher[5:] {
		out[i] = b ^ p.mask
	}
	return out, nil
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

	if _, err := v2.Decrypt(enc); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected old pre-rotation ciphertext to fail after DEK rotation, got %v", err)
	}
	newEnc, err := v2.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt after Unlock failed: %v", err)
	}
	dec, err := v2.Decrypt(newEnc)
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
	if _, err := v2.Decrypt(newEnc); !errors.Is(err, ErrVaultLocked) {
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
	if runtime.GOOS != "windows" {
		if _, err := dp.Protect(secret); err == nil {
			t.Fatal("expected DPAPI Protect to fail on non-Windows")
		}
		return
	}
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
	var dp DataProtector = taggedTestProtector{mask: 0x33}
	if runtime.GOOS == "windows" {
		dp = NewWindowsDPAPI()
	}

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
	if _, err := NewWindowsDPAPI().Unprotect(nil); runtime.GOOS == "windows" {
		if !errors.Is(err, ErrDecryptFailed) {
			t.Fatalf("expected ErrDecryptFailed for empty DPAPI blob, got %v", err)
		}
	} else if err == nil {
		t.Fatal("expected error for DPAPI Unprotect on non-Windows")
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

func TestVaultChangeDisableAndUnlockBackoff(t *testing.T) {
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := xorProtector{mask: 0x33}
	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}

	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	v.now = func() time.Time { return now }

	cipherText, err := v.Encrypt("sensitive-data")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if err := v.SetMasterPassphrase("pass-one"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if _, err := v.Decrypt(cipherText); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected pre-rotation ciphertext invalid after SetMasterPassphrase, got %v", err)
	}
	rotatedCipherText, err := v.Encrypt("sensitive-data")
	if err != nil {
		t.Fatalf("Encrypt after SetMasterPassphrase: %v", err)
	}

	// First typo does not lock immediately; consecutive failures trigger exponential backoff.
	if err := v.ChangeMasterPassphrase("wrong-pass-1", "pass-two"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase on 1st failure, got %v", err)
	}
	if err := v.ChangeMasterPassphrase("wrong-pass-2", "pass-two"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected ErrInvalidPassphrase on 2nd failure, got %v", err)
	}
	if err := v.ChangeMasterPassphrase("pass-one", "pass-two"); !errors.Is(err, ErrUnlockRateLimited) {
		t.Fatalf("expected ErrUnlockRateLimited immediately after 2nd failure, got %v", err)
	}

	// Advance clock past 1s backoff and change passphrase cleanly.
	now = now.Add(2 * time.Second)
	if err := v.ChangeMasterPassphrase("pass-one", "pass-two"); err != nil {
		t.Fatalf("ChangeMasterPassphrase: %v", err)
	}

	v.Lock()
	if err := v.Unlock("pass-one"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected old passphrase rejected after change, got %v", err)
	}
	if err := v.Unlock("pass-two"); err != nil {
		t.Fatalf("expected new passphrase accepted after single typo, got %v", err)
	}
	if plain, err := v.Decrypt(rotatedCipherText); err != nil || plain != "sensitive-data" {
		t.Fatalf("expected DEK preserved across passphrase change, plain=%q err=%v", plain, err)
	}

	// Disable master passphrase verifies current passphrase (with backoff after 2nd wrong attempt).
	if err := v.DisableMasterPassphrase("wrong-1"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected wrong passphrase rejected on disable (1), got %v", err)
	}
	if err := v.DisableMasterPassphrase("wrong-2"); !errors.Is(err, ErrInvalidPassphrase) {
		t.Fatalf("expected wrong passphrase rejected on disable (2), got %v", err)
	}
	if err := v.DisableMasterPassphrase("pass-two"); !errors.Is(err, ErrUnlockRateLimited) {
		t.Fatalf("expected ErrUnlockRateLimited on disable after 2nd failure, got %v", err)
	}
	now = now.Add(2 * time.Second)
	if err := v.DisableMasterPassphrase("pass-two"); err != nil {
		t.Fatalf("DisableMasterPassphrase: %v", err)
	}
	if v.IsPassphraseEnabled() {
		t.Fatal("expected passphrase disabled")
	}

	reopened, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("reopen vault after disable: %v", err)
	}
	if !reopened.IsUnlocked() || reopened.IsPassphraseEnabled() {
		t.Fatalf("expected reopened vault auto-unlocked without passphrase")
	}
	if plain, err := reopened.Decrypt(rotatedCipherText); err != nil || plain != "sensitive-data" {
		t.Fatalf("decrypt after reopen failed: plain=%q err=%v", plain, err)
	}
}

func TestVaultHardeningStartupPurgeSetRejectRollbackAndSync(t *testing.T) {
	// 1. NewVault purges leftover vault.key and keyring backup when passphrase is already enabled.
	dir := t.TempDir()
	kr := newMemKeyring()
	dp := xorProtector{mask: 0x44}
	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	if err := v.SetMasterPassphrase("pass-one"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}

	// SetMasterPassphrase MUST reject when passphrase is already enabled.
	if err := v.SetMasterPassphrase("bypass-pass"); err == nil {
		t.Fatal("expected SetMasterPassphrase rejected when passphrase already enabled")
	}

	// Simulate failed cleanup residue from an earlier session.
	if err := os.WriteFile(filepath.Join(dir, vaultKeyFile), []byte("leftover"), 0o600); err != nil {
		t.Fatalf("seed leftover vault.key: %v", err)
	}
	if err := kr.Set(keyringService, dekBackupUser, "leftover-b64"); err != nil {
		t.Fatalf("seed leftover keyring backup: %v", err)
	}

	reopened, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("reopen NewVault: %v", err)
	}
	if reopened.IsUnlocked() || !reopened.IsPassphraseEnabled() {
		t.Fatalf("expected locked vault with passphrase enabled")
	}
	if _, statErr := os.Stat(filepath.Join(dir, vaultKeyFile)); !os.IsNotExist(statErr) {
		t.Fatalf("expected leftover vault.key purged on startup, statErr=%v", statErr)
	}
	if _, krErr := kr.Get(keyringService, dekBackupUser); !errors.Is(krErr, keyring.ErrNotFound) {
		t.Fatalf("expected leftover keyring DEK backup purged on startup, err=%v", krErr)
	}

	// 2. applyNewPassphraseLocked updates memory state immediately even if cleanup fails.
	fkr := &failingDeleteKeyring{memKeyring: newMemKeyring()}
	dir2 := t.TempDir()
	v2, err := NewVault(dir2, fkr, dp)
	if err != nil {
		t.Fatalf("NewVault v2: %v", err)
	}
	fkr.deleteErr = errors.New("keyring read-only")
	err = v2.SetMasterPassphrase("pass-sync")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "cleanup") {
		t.Fatalf("expected pending cleanup warning error, got %v", err)
	}
	if !v2.IsPassphraseEnabled() {
		t.Fatal("expected passphraseEnabled=true in memory immediately after metadata write")
	}

	// 3. DisableMasterPassphrase rolls back persistProtectedDEK if writeVaultMeta fails.
	dir3 := t.TempDir()
	kr3 := newMemKeyring()
	v3, err := NewVault(dir3, kr3, dp)
	if err != nil {
		t.Fatalf("NewVault v3: %v", err)
	}
	if err := v3.SetMasterPassphrase("pass-rb"); err != nil {
		t.Fatalf("SetMasterPassphrase v3: %v", err)
	}
	origWrite := writeVaultMetaFn
	writeVaultMetaFn = func(string, vaultMeta) error { return errors.New("disk full") }
	t.Cleanup(func() { writeVaultMetaFn = origWrite })
	if err := v3.DisableMasterPassphrase("pass-rb"); err == nil {
		t.Fatal("expected DisableMasterPassphrase to fail when writeVaultMeta fails")
	}
	if _, statErr := os.Stat(filepath.Join(dir3, vaultKeyFile)); !os.IsNotExist(statErr) {
		t.Fatalf("expected rollback to delete vault.key after writeVaultMeta failure, got %v", statErr)
	}
	if _, krErr := kr3.Get(keyringService, dekBackupUser); !errors.Is(krErr, keyring.ErrNotFound) {
		t.Fatalf("expected rollback to delete keyring DEK after writeVaultMeta failure, got %v", krErr)
	}
}

type scriptableKeyring struct {
	*memKeyring
	setErrFor map[string]error
	getErrFor map[string]error
}

func newScriptableKeyring() *scriptableKeyring {
	return &scriptableKeyring{
		memKeyring: newMemKeyring(),
		setErrFor:  make(map[string]error),
		getErrFor:  make(map[string]error),
	}
}

func (s *scriptableKeyring) Set(service, user, secret string) error {
	if err, ok := s.setErrFor[user]; ok {
		return err
	}
	return s.memKeyring.Set(service, user, secret)
}

func (s *scriptableKeyring) Get(service, user string) (string, error) {
	if err, ok := s.getErrFor[user]; ok {
		return "", err
	}
	return s.memKeyring.Get(service, user)
}

func TestVaultF16DisableRollbackStaleFileAndPartialMigration(t *testing.T) {
	dp := xorProtector{mask: 0x55}

	// Case 1: DisableMasterPassphrase rolls back restored keyring entries when a later Set fails.
	dir1 := t.TempDir()
	kr1 := newScriptableKeyring()
	v1, err := NewVault(dir1, kr1, dp)
	if err != nil {
		t.Fatalf("NewVault 1: %v", err)
	}
	if err := v1.SetMasterPassphrase("pass-one"); err != nil {
		t.Fatalf("SetMasterPassphrase 1: %v", err)
	}
	if err := v1.SaveServerPassword("srv-a", "pw-a"); err != nil {
		t.Fatalf("SaveServerPassword a: %v", err)
	}
	if err := v1.SaveServerPassword("srv-b", "pw-b"); err != nil {
		t.Fatalf("SaveServerPassword b: %v", err)
	}
	kr1.setErrFor["server:srv-b"] = errors.New("keyring quota exceeded")
	if err := v1.DisableMasterPassphrase("pass-one"); err == nil {
		t.Fatal("expected DisableMasterPassphrase to fail when 2nd Set fails")
	}
	if !v1.IsPassphraseEnabled() {
		t.Fatal("expected passphrase to stay enabled on rollback")
	}
	if _, err := kr1.Get(keyringService, "server:srv-a"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("expected restored server:srv-a to be rolled back from keyring, got err=%v", err)
	}

	// Case 2: If removing credentials.vault.enc fails on disable, file is scrubbed to {} and stale copy never wins.
	dir2 := t.TempDir()
	kr2 := newScriptableKeyring()
	v2, err := NewVault(dir2, kr2, dp)
	if err != nil {
		t.Fatalf("NewVault 2: %v", err)
	}
	if err := v2.SetMasterPassphrase("pass-two"); err != nil {
		t.Fatalf("SetMasterPassphrase 2: %v", err)
	}
	if err := v2.SaveServerPassword("srv-x", "old-secret"); err != nil {
		t.Fatalf("SaveServerPassword x: %v", err)
	}
	origRemove := removeVaultCredentialsFn
	removeVaultCredentialsFn = func(string) error { return errors.New("file locked") }
	t.Cleanup(func() { removeVaultCredentialsFn = origRemove })

	err = v2.DisableMasterPassphrase("pass-two")
	if !errors.Is(err, ErrPendingKeyringCleanup) {
		t.Fatalf("expected ErrPendingKeyringCleanup when credentials.vault.enc removal fails, got %v", err)
	}
	removeVaultCredentialsFn = origRemove

	if got, gErr := v2.GetServerPassword("srv-x"); gErr != nil || got != "old-secret" {
		t.Fatalf("expected restored keyring secret, got %q err=%v", got, gErr)
	}
	if err := v2.SaveServerPassword("srv-x", "new-secret"); err != nil {
		t.Fatalf("SaveServerPassword new: %v", err)
	}
	if err := v2.SetMasterPassphrase("pass-three"); err != nil {
		t.Fatalf("re-enable SetMasterPassphrase: %v", err)
	}
	if _, err := v2.MigrateCredentialsToVault([]string{"srv-x"}, nil); err != nil {
		t.Fatalf("MigrateCredentialsToVault after re-enable: %v", err)
	}
	if got, gErr := v2.GetServerPassword("srv-x"); gErr != nil || got != "new-secret" {
		t.Fatalf("expected newer keyring password to win over stale vault file, got %q err=%v", got, gErr)
	}

	// Case 3: MigrateCredentialsToVault continues across per-key Get failures and reports count.
	dir3 := t.TempDir()
	kr3 := newScriptableKeyring()
	v3, err := NewVault(dir3, kr3, dp)
	if err != nil {
		t.Fatalf("NewVault 3: %v", err)
	}
	if err := kr3.Set(keyringService, "server:srv-ok", "ok-pw"); err != nil {
		t.Fatalf("seed srv-ok: %v", err)
	}
	kr3.getErrFor["server:srv-bad"] = errors.New("corrupt item")
	if err := v3.SetMasterPassphrase("pass-mig"); err != nil {
		t.Fatalf("SetMasterPassphrase 3: %v", err)
	}
	migrated, mErr := v3.MigrateCredentialsToVault([]string{"srv-bad", "srv-ok"}, nil)
	if migrated != 1 {
		t.Fatalf("expected 1 readable credential migrated despite failure on another, got %d (err=%v)", migrated, mErr)
	}
	if mErr == nil || !strings.Contains(mErr.Error(), "1") {
		t.Fatalf("expected migration error reporting 1 failed credential, got %v", mErr)
	}
	if got, gErr := v3.GetServerPassword("srv-ok"); gErr != nil || got != "ok-pw" {
		t.Fatalf("expected srv-ok migrated into vault, got %q err=%v", got, gErr)
	}
}

func TestVaultDEKRotationReencryptsAndRollsBack(t *testing.T) {
	dp := xorProtector{mask: 0x22}
	dir := t.TempDir()
	kr := newMemKeyring()

	v, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	oldDEK, err := unprotectDEK(dp, mustReadFile(t, filepath.Join(dir, vaultKeyFile)))
	if err != nil {
		t.Fatalf("unprotect old DEK: %v", err)
	}
	// Seed an existing credentials.vault.enc encrypted under oldDEK.
	oldCredsSealed, err := sealAESGCM(oldDEK, []byte(`{"server:pre":"pre-secret"}`), []byte(credentialsVaultAAD))
	if err != nil {
		t.Fatalf("seal old creds: %v", err)
	}
	credPath := filepath.Join(dir, credentialsVaultFile)
	if err := os.WriteFile(credPath, oldCredsSealed, 0o600); err != nil {
		t.Fatalf("write old creds: %v", err)
	}

	ct, err := v.Encrypt("rotate-me")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	// 1. Failure in initial pending writeVaultMetaFn must abort cleanly without changing state or creds.
	origWrite := writeVaultMetaFn
	writeVaultMetaFn = func(string, vaultMeta) error { return errors.New("meta write failed") }
	t.Cleanup(func() { writeVaultMetaFn = origWrite })

	if err := v.SetMasterPassphraseWithRotation(
		"new-pass-1",
		func(_, _ func(string) (string, error)) error {
			t.Fatal("reencryptStores must not run if pending meta write fails")
			return nil
		},
		nil,
	); err == nil {
		t.Fatal("expected error when initial pending meta write fails")
	}
	if v.IsPassphraseEnabled() || v.IsRotationPending() {
		t.Fatal("expected passphrase and rotation_pending to stay false after pending meta write failure")
	}
	if got, gErr := v.Decrypt(ct); gErr != nil || got != "rotate-me" {
		t.Fatalf("expected ciphertext decryptable under old DEK, got %q err=%v", got, gErr)
	}
	if _, oErr := openAESGCM(oldDEK, mustReadFile(t, credPath), []byte(credentialsVaultAAD)); oErr != nil {
		t.Fatalf("expected credentials.vault.enc untouched under old DEK, got %v", oErr)
	}

	// 2. Failure in reencryptStores leaves durable rotation_pending=true recoverable on restart+Unlock+CompletePendingRotation.
	writeVaultMetaFn = origWrite
	if err := v.SetMasterPassphraseWithRotation(
		"new-pass-2",
		func(_, _ func(string) (string, error)) error { return errors.New("store fail") },
		nil,
	); !errors.Is(err, ErrRotationPending) {
		t.Fatalf("expected ErrRotationPending when reencryptStores fails, got %v", err)
	}
	if !v.IsPassphraseEnabled() || !v.IsRotationPending() {
		t.Fatal("expected passphrase enabled and rotation_pending=true after mid-rotation failure")
	}
	if got, gErr := v.Decrypt(ct); gErr != nil || got != "rotate-me" {
		t.Fatalf("expected old ciphertext still decryptable while rotation_pending=true, got %q err=%v", got, gErr)
	}

	// Simulated restart: open a fresh Vault, Unlock, and finish pending rotation idempotently.
	vRestart, err := NewVault(dir, kr, dp)
	if err != nil {
		t.Fatalf("restart NewVault: %v", err)
	}
	if err := vRestart.Unlock("new-pass-2"); err != nil {
		t.Fatalf("restart Unlock: %v", err)
	}
	if !vRestart.IsRotationPending() {
		t.Fatal("expected rotation_pending=true after restart before CompletePendingRotation")
	}
	if err := vRestart.CompletePendingRotation(func(forward func(string) (string, error)) error {
		next, rErr := forward(ct)
		if rErr != nil {
			return rErr
		}
		ct = next
		// Calling forward a second time on already-rotated ciphertext must be a safe no-op.
		again, rErr := forward(ct)
		if rErr != nil || again != ct {
			t.Fatalf("expected idempotent forward re-encryption, got %q err=%v", again, rErr)
		}
		return nil
	}); err != nil {
		t.Fatalf("CompletePendingRotation: %v", err)
	}
	if vRestart.IsRotationPending() {
		t.Fatal("expected rotation_pending cleared after CompletePendingRotation")
	}
	if got, gErr := vRestart.Decrypt(ct); gErr != nil || got != "rotate-me" {
		t.Fatalf("expected rotated ciphertext decryptable under new DEK, got %q err=%v", got, gErr)
	}
	newCredsRaw := mustReadFile(t, credPath)
	if _, oErr := openAESGCM(oldDEK, newCredsRaw, []byte(credentialsVaultAAD)); oErr == nil {
		t.Fatal("expected old DEK unable to decrypt post-rotation credentials.vault.enc")
	}
	if got, gErr := vRestart.GetServerPassword("pre"); gErr != nil || got != "pre-secret" {
		t.Fatalf("expected pre-existing vault credential preserved after rotation, got %q err=%v", got, gErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, vaultKeyFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected vault.key purged after CompletePendingRotation, got %v", statErr)
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}
