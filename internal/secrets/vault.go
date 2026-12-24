package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
)

const (
	encPrefix            = "enc:v1:"
	vaultKeyFile         = "vault.key"
	vaultMetaFile        = "vault.meta.json"
	credentialsVaultFile = "credentials.vault.enc"
	credentialsVaultAAD  = "tejonmap-credentials-v1"
	rotationOldDEKAAD    = "tejonmap-dek-rotation-old-v1"
	keyringService       = "TejonMap"
	dekBackupUser        = "vault-dek-backup"
	dekSize         = 32
	saltSize        = 16
	gcmNonceSize    = 12
	gcmTagSize      = 16
	argonTime       = 3
	argonMemory     = 64 * 1024
	argonThreads    = 4
	argonKeyLen     = 32
	bundleMagic     = "TJMB1"
)

var (
	ErrVaultLocked       = errors.New("vault locked")
	ErrDecryptFailed     = errors.New("decrypt failed")
	ErrInvalidPassphrase     = errors.New("invalid passphrase")
	ErrUnlockRateLimited     = errors.New("unlock rate limited")
	ErrPendingKeyringCleanup = errors.New("pending keyring cleanup")
	ErrRotationPending       = errors.New("pending key rotation")
)

func unlockBackoffDuration(failures int) time.Duration {
	if failures < 2 {
		return 0
	}
	secs := 1 << (failures - 2)
	if secs > 30 || failures > 6 {
		secs = 30
	}
	return time.Duration(secs) * time.Second
}

type vaultMeta struct {
	PassphraseEnabled    bool   `json:"passphrase_enabled"`
	Salt                 string `json:"salt,omitempty"`
	WrappedDEK           string `json:"wrapped_dek,omitempty"`
	ArgonTime            uint32 `json:"argon_time,omitempty"`
	ArgonMemory          uint32 `json:"argon_memory,omitempty"`
	ArgonThreads         uint8  `json:"argon_threads,omitempty"`
	RotationPending      bool   `json:"rotation_pending,omitempty"`
	PendingOldWrappedDEK string `json:"pending_old_wrapped_dek,omitempty"`
}

// DataProtector seals and unseals small secrets using platform protection (e.g., Windows DPAPI).
type DataProtector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
}

// Vault manages the local 256-bit AES-GCM data encryption key (DEK), optional
// Argon2id master passphrase lock, and OS keyring credentials.
type Vault struct {
	writeMu           sync.RWMutex
	mu                sync.RWMutex
	appDir            string
	kr                Keyring
	dp                DataProtector
	dek               []byte
	pendingOldDEK     []byte
	unlocked          bool
	passphraseEnabled bool
	meta              vaultMeta
	now               func() time.Time
	failedAttempts    int
	blockedUntil      time.Time
}

// RLockWrite prevents DEK rotation while a caller encrypts and commits data to SQLite.
// Always release the returned unlock function via defer.
func (v *Vault) RLockWrite() func() {
	if v == nil {
		return func() {}
	}
	v.writeMu.RLock()
	return v.writeMu.RUnlock
}

// IsRotationPending reports whether an interrupted DEK rotation still needs recovery.
func (v *Vault) IsRotationPending() bool {
	if v == nil {
		return false
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.meta.RotationPending
}

// NewVault initializes or loads the encryption vault under appDir.
// If a master passphrase is enabled in vault.meta.json, the vault starts locked.
func NewVault(appDir string, kr Keyring, dp DataProtector) (*Vault, error) {
	if appDir == "" {
		return nil, errors.New("appDir must not be empty")
	}
	if kr == nil {
		return nil, errors.New("keyring must not be nil")
	}
	if dp == nil {
		return nil, errors.New("data protector must not be nil")
	}
	if err := EnsureRestrictedDir(appDir); err != nil {
		return nil, err
	}

	meta, hasMeta, err := readVaultMeta(filepath.Join(appDir, vaultMetaFile))
	if err != nil {
		return nil, err
	}

	v := &Vault{
		appDir: appDir,
		kr:     kr,
		dp:     dp,
		meta:   meta,
		now:    time.Now,
	}

	if hasMeta && meta.PassphraseEnabled {
		// Preserve plaintext-protectable DEK backups until any pending rotation finishes cleanly.
		if !meta.RotationPending {
			_ = purgeProtectedDEKCopies(appDir, kr)
		}
		v.passphraseEnabled = true
		v.unlocked = false
		return v, nil
	}

	dek, err := loadOrCreateDEK(appDir, kr, dp)
	if err != nil {
		return nil, err
	}
	v.dek = dek
	v.unlocked = true
	return v, nil
}

// AppDir returns the vault's restricted base directory path.
func (v *Vault) AppDir() string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.appDir
}

// IsPassphraseEnabled reports whether a master passphrase is configured.
func (v *Vault) IsPassphraseEnabled() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.passphraseEnabled
}

// IsUnlocked reports whether the DEK is currently loaded in memory.
func (v *Vault) IsUnlocked() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.unlocked && len(v.dek) == dekSize
}

// Lock clears the plaintext DEK from memory until Unlock is called.
func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	zeroBytes(v.dek)
	v.dek = nil
	zeroBytes(v.pendingOldDEK)
	v.pendingOldDEK = nil
	v.unlocked = false
}

// SetMasterPassphrase rotates the active DEK to a fresh key, wraps it with an
// Argon2id key derived from pass, and persists the wrapped DEK and salt to vault.meta.json.
func (v *Vault) SetMasterPassphrase(pass string) error {
	return v.SetMasterPassphraseWithRotation(pass, nil, nil)
}

// SetMasterPassphraseWithRotation durably records the new passphrase-wrapped DEK
// alongside the previous DEK (marked rotation_pending) BEFORE touching any SQLite
// store or credentials file, then re-encrypts everything idempotently and removes
// the previous DEK and unprotected backups only after final metadata commit.
func (v *Vault) SetMasterPassphraseWithRotation(
	pass string,
	reencryptStores func(forward, reverse func(string) (string, error)) error,
	rollbackStores func(reverse func(string) (string, error)) error,
) error {
	if pass == "" {
		return fmt.Errorf("%w: passphrase must not be empty", ErrInvalidPassphrase)
	}

	// Lock ordering: always writeMu -> mu.
	v.writeMu.Lock()
	defer v.writeMu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}
	if v.passphraseEnabled {
		return errors.New("master passphrase is already enabled; use ChangeMasterPassphrase")
	}
	return v.rotateDEKAndEnablePassphraseLocked(pass, reencryptStores, rollbackStores)
}

// CompletePendingRotation finishes an interrupted DEK rotation after Unlock.
func (v *Vault) CompletePendingRotation(reencryptStores func(forward func(string) (string, error)) error) error {
	v.writeMu.Lock()
	defer v.writeMu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}
	if !v.meta.RotationPending {
		return nil
	}
	if len(v.pendingOldDEK) != dekSize {
		return fmt.Errorf("%w: missing previous DEK to finish rotation", ErrRotationPending)
	}
	return v.finishPendingRotationLocked(reencryptStores)
}

func makeIdempotentValueReencrypter(oldDEK, newDEK []byte) func(string) (string, error) {
	return func(cipherText string) (string, error) {
		if cipherText == "" || !strings.HasPrefix(cipherText, encPrefix) {
			return cipherText, nil
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipherText, encPrefix))
		if err != nil {
			return "", fmt.Errorf("%w: invalid base64: %v", ErrDecryptFailed, err)
		}
		// Skip values already encrypted under newDEK so interrupted rotations can be resumed safely.
		if plainNew, errNew := openAESGCM(newDEK, raw, nil); errNew == nil {
			zeroBytes(plainNew)
			return cipherText, nil
		}
		plain, err := openAESGCM(oldDEK, raw, nil)
		if err != nil {
			return "", err
		}
		defer zeroBytes(plain)
		sealed, err := sealAESGCM(newDEK, plain, nil)
		if err != nil {
			return "", fmt.Errorf("re-encrypt value: %w", err)
		}
		return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
	}
}

func makeValueReencrypter(fromDEK, toDEK []byte) func(string) (string, error) {
	return makeIdempotentValueReencrypter(fromDEK, toDEK)
}

// Optional test hooks for deterministic crash simulation across DEK rotation boundaries (nil in production).
var (
	AfterPendingMetaWriteHook func() error
	AfterStoresReencryptHook  func() error
	AfterCredsReencryptHook   func() error
	AfterFinalMetaWriteHook   func() error
)

func (v *Vault) reencryptCredsFileIdempotentLocked(oldDEK, newDEK []byte) error {
	credPath := filepath.Join(v.appDir, credentialsVaultFile)
	raw, err := os.ReadFile(credPath)
	if errors.Is(err, os.ErrNotExist) || len(raw) == 0 {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read vault credentials during rotation: %w", err)
	}
	if plainNew, errNew := openAESGCM(newDEK, raw, []byte(credentialsVaultAAD)); errNew == nil {
		zeroBytes(plainNew)
		return nil
	}
	plainOld, errOld := openAESGCM(oldDEK, raw, []byte(credentialsVaultAAD))
	if errOld != nil {
		return fmt.Errorf("decrypt vault credentials during rotation: %w", errOld)
	}
	sealed, sealErr := sealAESGCM(newDEK, plainOld, []byte(credentialsVaultAAD))
	zeroBytes(plainOld)
	if sealErr != nil {
		return fmt.Errorf("re-encrypt vault credentials: %w", sealErr)
	}
	if err := writeVaultCredentialsFn(credPath, sealed, 0o600); err != nil {
		return fmt.Errorf("write rotated vault credentials: %w", err)
	}
	return nil
}

func (v *Vault) finishPendingRotationLocked(reencryptStores func(forward func(string) (string, error)) error) error {
	forward := makeIdempotentValueReencrypter(v.pendingOldDEK, v.dek)
	if reencryptStores != nil {
		if err := reencryptStores(forward); err != nil {
			return fmt.Errorf("%w: %w", ErrRotationPending, err)
		}
	}
	if AfterStoresReencryptHook != nil {
		if err := AfterStoresReencryptHook(); err != nil {
			return fmt.Errorf("%w: %w", ErrRotationPending, err)
		}
	}
	if err := v.reencryptCredsFileIdempotentLocked(v.pendingOldDEK, v.dek); err != nil {
		return fmt.Errorf("%w: %w", ErrRotationPending, err)
	}
	if AfterCredsReencryptHook != nil {
		if err := AfterCredsReencryptHook(); err != nil {
			return fmt.Errorf("%w: %w", ErrRotationPending, err)
		}
	}

	finalMeta := v.meta
	finalMeta.RotationPending = false
	finalMeta.PendingOldWrappedDEK = ""
	if err := writeVaultMetaFn(filepath.Join(v.appDir, vaultMetaFile), finalMeta); err != nil {
		return fmt.Errorf("%w: write final vault meta: %w", ErrRotationPending, err)
	}
	zeroBytes(v.pendingOldDEK)
	v.pendingOldDEK = nil
	v.meta = finalMeta

	if AfterFinalMetaWriteHook != nil {
		if err := AfterFinalMetaWriteHook(); err != nil {
			return fmt.Errorf("passphrase updated, %w: %w", ErrPendingKeyringCleanup, err)
		}
	}
	if err := purgeProtectedDEKCopies(v.appDir, v.kr); err != nil {
		return fmt.Errorf("passphrase updated, %w: %w", ErrPendingKeyringCleanup, err)
	}
	return nil
}

func (v *Vault) rotateDEKAndEnablePassphraseLocked(
	pass string,
	reencryptStores func(forward, reverse func(string) (string, error)) error,
	_ func(reverse func(string) (string, error)) error,
) error {
	oldDEK := append([]byte(nil), v.dek...)
	oldDEKCommitted := false
	defer func() {
		if !oldDEKCommitted {
			zeroBytes(oldDEK)
		}
	}()

	// Validate existing credentials.vault.enc before persisting pending rotation metadata.
	credPath := filepath.Join(v.appDir, credentialsVaultFile)
	if oldCredsRaw, credErr := os.ReadFile(credPath); credErr == nil && len(oldCredsRaw) > 0 {
		plainCreds, openErr := openAESGCM(oldDEK, oldCredsRaw, []byte(credentialsVaultAAD))
		if openErr != nil {
			return fmt.Errorf("decrypt vault credentials before rotation: %w", openErr)
		}
		zeroBytes(plainCreds)
	} else if credErr != nil && !errors.Is(credErr, os.ErrNotExist) {
		return fmt.Errorf("read vault credentials before rotation: %w", credErr)
	}

	newDEK := make([]byte, dekSize)
	if _, err := io.ReadFull(rand.Reader, newDEK); err != nil {
		return fmt.Errorf("generate new dek: %w", err)
	}
	newDEKCommitted := false
	defer func() {
		if !newDEKCommitted {
			zeroBytes(newDEK)
		}
	}()

	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}
	kek := argon2.IDKey([]byte(pass), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer zeroBytes(kek)

	wrappedNew, err := sealAESGCM(kek, newDEK, nil)
	if err != nil {
		return fmt.Errorf("wrap new dek: %w", err)
	}
	wrappedOld, err := sealAESGCM(kek, oldDEK, []byte(rotationOldDEKAAD))
	if err != nil {
		return fmt.Errorf("wrap previous dek: %w", err)
	}

	pendingMeta := vaultMeta{
		PassphraseEnabled:    true,
		Salt:                 base64.StdEncoding.EncodeToString(salt),
		WrappedDEK:           base64.StdEncoding.EncodeToString(wrappedNew),
		ArgonTime:            argonTime,
		ArgonMemory:          argonMemory,
		ArgonThreads:         argonThreads,
		RotationPending:      true,
		PendingOldWrappedDEK: base64.StdEncoding.EncodeToString(wrappedOld),
	}
	if err := writeVaultMetaFn(filepath.Join(v.appDir, vaultMetaFile), pendingMeta); err != nil {
		return err
	}

	// Sync memory state immediately with durable pending metadata so both DEKs stay valid
	// even if a subsequent step fails or the process terminates mid-rotation.
	zeroBytes(v.dek)
	v.dek = newDEK
	newDEKCommitted = true
	v.pendingOldDEK = oldDEK
	oldDEKCommitted = true
	v.meta = pendingMeta
	v.passphraseEnabled = true
	v.failedAttempts = 0
	v.blockedUntil = time.Time{}

	if AfterPendingMetaWriteHook != nil {
		if err := AfterPendingMetaWriteHook(); err != nil {
			return fmt.Errorf("%w: %w", ErrRotationPending, err)
		}
	}

	var wrappedReencrypt func(func(string) (string, error)) error
	if reencryptStores != nil {
		wrappedReencrypt = func(forward func(string) (string, error)) error {
			return reencryptStores(forward, nil)
		}
	}
	return v.finishPendingRotationLocked(wrappedReencrypt)
}

var (
	writeVaultMetaFn         = writeVaultMeta
	writeVaultCredentialsFn  = writeFileAtomic
	removeVaultCredentialsFn = os.Remove
)

func purgeProtectedDEKCopies(appDir string, kr Keyring) error {
	if err := os.Remove(filepath.Join(appDir, vaultKeyFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove vault key file: %w", err)
	}
	if err := kr.Delete(keyringService, dekBackupUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete keyring dek backup: %w", err)
	}
	return nil
}

func (v *Vault) applyNewPassphraseLocked(pass string) error {
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}

	kek := argon2.IDKey([]byte(pass), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer zeroBytes(kek)

	wrapped, err := sealAESGCM(kek, v.dek, nil)
	if err != nil {
		return fmt.Errorf("wrap dek: %w", err)
	}

	meta := vaultMeta{
		PassphraseEnabled: true,
		Salt:              base64.StdEncoding.EncodeToString(salt),
		WrappedDEK:        base64.StdEncoding.EncodeToString(wrapped),
		ArgonTime:         argonTime,
		ArgonMemory:       argonMemory,
		ArgonThreads:      argonThreads,
	}
	if err := writeVaultMetaFn(filepath.Join(v.appDir, vaultMetaFile), meta); err != nil {
		return err
	}

	// Sync memory state immediately once metadata is atomically committed on disk.
	v.meta = meta
	v.passphraseEnabled = true
	v.failedAttempts = 0
	v.blockedUntil = time.Time{}

	// Remove plaintext-protectable DEK copies so the master passphrase is required
	// on subsequent launches.
	if err := purgeProtectedDEKCopies(v.appDir, v.kr); err != nil {
		return fmt.Errorf("passphrase updated, %w: %w", ErrPendingKeyringCleanup, err)
	}
	return nil
}

// ChangeMasterPassphrase verifies currentPass against the wrapped DEK and re-wraps with newPass.
func (v *Vault) ChangeMasterPassphrase(currentPass, newPass string) error {
	if newPass == "" {
		return fmt.Errorf("%w: new passphrase must not be empty", ErrInvalidPassphrase)
	}
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}
	if v.meta.RotationPending {
		return ErrRotationPending
	}
	if !v.passphraseEnabled {
		return v.rotateDEKAndEnablePassphraseLocked(newPass, nil, nil)
	}
	dek, err := v.verifyPassphraseLocked(currentPass)
	if err != nil {
		return err
	}
	zeroBytes(dek)
	return v.applyNewPassphraseLocked(newPass)
}

// DisableMasterPassphrase verifies currentPass and removes master passphrase protection.
func (v *Vault) DisableMasterPassphrase(currentPass string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}
	if v.meta.RotationPending {
		return ErrRotationPending
	}
	if !v.passphraseEnabled {
		return nil
	}
	dek, err := v.verifyPassphraseLocked(currentPass)
	if err != nil {
		return err
	}
	zeroBytes(dek)

	// Restore encrypted vault credentials back to the OS keyring BEFORE disabling passphrase,
	// so any keyring failure aborts cleanly without losing credentials or weakening protection.
	creds, hasCredsFile, err := v.readVaultCredentialsLocked()
	if err != nil {
		return fmt.Errorf("read vault credentials before disable: %w", err)
	}
	restoredKeys := make([]string, 0, len(creds))
	rollbackRestored := func() {
		for _, k := range restoredKeys {
			_ = v.kr.Delete(keyringService, k)
		}
	}
	if hasCredsFile && len(creds) > 0 {
		keys := make([]string, 0, len(creds))
		for k := range creds {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := v.kr.Set(keyringService, k, creds[k]); err != nil {
				rollbackRestored()
				return fmt.Errorf("restore credential %s to keyring: %w", k, err)
			}
			restoredKeys = append(restoredKeys, k)
		}
	}

	if err := persistProtectedDEK(v.appDir, v.kr, v.dp, v.dek); err != nil {
		rollbackRestored()
		return err
	}
	disabledMeta := vaultMeta{PassphraseEnabled: false}
	if err := writeVaultMetaFn(filepath.Join(v.appDir, vaultMetaFile), disabledMeta); err != nil {
		_ = purgeProtectedDEKCopies(v.appDir, v.kr)
		rollbackRestored()
		return err
	}
	v.meta = disabledMeta
	v.passphraseEnabled = false
	v.failedAttempts = 0
	v.blockedUntil = time.Time{}

	if hasCredsFile {
		if remErr := v.scrubVaultCredentialsFileLocked(filepath.Join(v.appDir, credentialsVaultFile)); remErr != nil {
			return fmt.Errorf("passphrase disabled, %w: remove credentials vault file: %w", ErrPendingKeyringCleanup, remErr)
		}
	}
	return nil
}

func (v *Vault) currentTime() time.Time {
	if v.now != nil {
		return v.now()
	}
	return time.Now()
}

func (v *Vault) verifyPassphraseLocked(pass string) ([]byte, error) {
	// shortcut: unlock rate-limit backoff state lives in memory only and resets on restart
	now := v.currentTime()
	if !v.blockedUntil.IsZero() && now.Before(v.blockedUntil) {
		wait := v.blockedUntil.Sub(now).Round(time.Second)
		if wait < time.Second {
			wait = time.Second
		}
		return nil, fmt.Errorf("%w: retry in %s", ErrUnlockRateLimited, wait)
	}

	recordFailure := func() error {
		v.failedAttempts++
		v.blockedUntil = now.Add(unlockBackoffDuration(v.failedAttempts))
		return ErrInvalidPassphrase
	}

	if pass == "" {
		return nil, recordFailure()
	}
	salt, err := base64.StdEncoding.DecodeString(v.meta.Salt)
	if err != nil || len(salt) == 0 {
		return nil, fmt.Errorf("%w: invalid vault metadata salt", ErrInvalidPassphrase)
	}
	wrapped, err := base64.StdEncoding.DecodeString(v.meta.WrappedDEK)
	if err != nil || len(wrapped) == 0 {
		return nil, fmt.Errorf("%w: invalid vault metadata wrapped dek", ErrInvalidPassphrase)
	}

	t := v.meta.ArgonTime
	if t == 0 {
		t = argonTime
	}
	m := v.meta.ArgonMemory
	if m == 0 {
		m = argonMemory
	}
	threads := v.meta.ArgonThreads
	if threads == 0 {
		threads = argonThreads
	}

	kek := argon2.IDKey([]byte(pass), salt, t, m, threads, argonKeyLen)
	defer zeroBytes(kek)

	dek, err := openAESGCM(kek, wrapped, nil)
	if err != nil || len(dek) != dekSize {
		zeroBytes(dek)
		return nil, recordFailure()
	}
	v.failedAttempts = 0
	v.blockedUntil = time.Time{}
	return dek, nil
}

// Unlock derives the Argon2id key from pass, unwraps the DEK, and unlocks the vault.
func (v *Vault) Unlock(pass string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.unlocked && len(v.dek) == dekSize {
		return nil
	}

	if !v.passphraseEnabled {
		dek, err := loadOrCreateDEK(v.appDir, v.kr, v.dp)
		if err != nil {
			return err
		}
		v.dek = dek
		v.unlocked = true
		return nil
	}

	dek, err := v.verifyPassphraseLocked(pass)
	if err != nil {
		return err
	}

	var pendingOld []byte
	if v.meta.RotationPending {
		if strings.TrimSpace(v.meta.PendingOldWrappedDEK) == "" {
			zeroBytes(dek)
			return fmt.Errorf("%w: pending rotation missing previous DEK", ErrRotationPending)
		}
		salt, sErr := base64.StdEncoding.DecodeString(v.meta.Salt)
		wrappedOld, wErr := base64.StdEncoding.DecodeString(v.meta.PendingOldWrappedDEK)
		if sErr != nil || wErr != nil || len(salt) == 0 || len(wrappedOld) == 0 {
			zeroBytes(dek)
			return fmt.Errorf("%w: corrupt pending rotation metadata", ErrRotationPending)
		}
		t, m, threads := v.meta.ArgonTime, v.meta.ArgonMemory, v.meta.ArgonThreads
		if t == 0 {
			t = argonTime
		}
		if m == 0 {
			m = argonMemory
		}
		if threads == 0 {
			threads = argonThreads
		}
		kek := argon2.IDKey([]byte(pass), salt, t, m, threads, argonKeyLen)
		unwrappedOld, uErr := openAESGCM(kek, wrappedOld, []byte(rotationOldDEKAAD))
		zeroBytes(kek)
		if uErr != nil || len(unwrappedOld) != dekSize {
			zeroBytes(unwrappedOld)
			zeroBytes(dek)
			return fmt.Errorf("%w: decrypt previous DEK: %v", ErrRotationPending, uErr)
		}
		pendingOld = unwrappedOld
	}

	zeroBytes(v.dek)
	v.dek = dek
	zeroBytes(v.pendingOldDEK)
	v.pendingOldDEK = pendingOld
	v.unlocked = true
	return nil
}

// Encrypt encrypts plain using AES-256-GCM with a random 12-byte nonce and
// returns "enc:v1:" + base64(nonce || ciphertext). Empty strings are preserved.
func (v *Vault) Encrypt(plain string) (string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return "", ErrVaultLocked
	}
	if plain == "" {
		return "", nil
	}

	sealed, err := sealAESGCM(v.dek, []byte(plain), nil)
	if err != nil {
		return "", fmt.Errorf("encrypt: %w", err)
	}
	return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts a value produced by Encrypt. Empty strings are preserved.
func (v *Vault) Decrypt(cipherText string) (string, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return "", ErrVaultLocked
	}
	if cipherText == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipherText, encPrefix) {
		return "", fmt.Errorf("%w: missing version prefix", ErrDecryptFailed)
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipherText, encPrefix))
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64: %v", ErrDecryptFailed, err)
	}

	plain, err := openAESGCM(v.dek, raw, nil)
	if err != nil && v.meta.RotationPending && len(v.pendingOldDEK) == dekSize {
		plain, err = openAESGCM(v.pendingOldDEK, raw, nil)
	}
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (v *Vault) readVaultCredentialsLocked() (map[string]string, bool, error) {
	if !v.unlocked || len(v.dek) != dekSize {
		return nil, false, ErrVaultLocked
	}
	raw, err := os.ReadFile(filepath.Join(v.appDir, credentialsVaultFile))
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]string), false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read vault credentials: %w", err)
	}
	if len(raw) == 0 {
		return make(map[string]string), true, nil
	}
	plain, err := openAESGCM(v.dek, raw, []byte(credentialsVaultAAD))
	if err != nil && v.meta.RotationPending && len(v.pendingOldDEK) == dekSize {
		plain, err = openAESGCM(v.pendingOldDEK, raw, []byte(credentialsVaultAAD))
	}
	if err != nil {
		return nil, true, fmt.Errorf("decrypt vault credentials: %w", err)
	}
	creds := make(map[string]string)
	if err := json.Unmarshal(plain, &creds); err != nil {
		return nil, true, fmt.Errorf("parse vault credentials: %w", err)
	}
	return creds, true, nil
}

func (v *Vault) scrubVaultCredentialsFileLocked(path string) error {
	remErr := removeVaultCredentialsFn(path)
	if remErr == nil || errors.Is(remErr, os.ErrNotExist) {
		return nil
	}
	if v.unlocked && len(v.dek) == dekSize {
		if sealed, err := sealAESGCM(v.dek, []byte("{}"), []byte(credentialsVaultAAD)); err == nil {
			_ = writeVaultCredentialsFn(path, sealed, 0o600)
		}
	}
	return remErr
}

func (v *Vault) writeVaultCredentialsLocked(creds map[string]string) error {
	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}
	path := filepath.Join(v.appDir, credentialsVaultFile)
	if len(creds) == 0 {
		if err := v.scrubVaultCredentialsFileLocked(path); err != nil {
			return fmt.Errorf("remove empty vault credentials: %w", err)
		}
		return nil
	}
	raw, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("marshal vault credentials: %w", err)
	}
	defer zeroBytes(raw)
	sealed, err := sealAESGCM(v.dek, raw, []byte(credentialsVaultAAD))
	if err != nil {
		return fmt.Errorf("encrypt vault credentials: %w", err)
	}
	if err := writeVaultCredentialsFn(path, sealed, 0o600); err != nil {
		return fmt.Errorf("write vault credentials: %w", err)
	}
	return nil
}

func (v *Vault) saveCredential(key, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.passphraseEnabled {
		if !v.unlocked || len(v.dek) != dekSize {
			return ErrVaultLocked
		}
		creds, _, err := v.readVaultCredentialsLocked()
		if err != nil {
			return err
		}
		creds[key] = value
		if err := v.writeVaultCredentialsLocked(creds); err != nil {
			return err
		}
		if err := v.kr.Delete(keyringService, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("credential saved in vault, %w: %w", ErrPendingKeyringCleanup, err)
		}
		return nil
	}
	if err := v.kr.Set(keyringService, key, value); err != nil {
		return err
	}
	if v.unlocked && len(v.dek) == dekSize {
		if creds, exists, rErr := v.readVaultCredentialsLocked(); rErr == nil && exists {
			if _, ok := creds[key]; ok {
				delete(creds, key)
				_ = v.writeVaultCredentialsLocked(creds)
			}
		}
	}
	return nil
}

func (v *Vault) getCredential(key string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.passphraseEnabled {
		if !v.unlocked || len(v.dek) != dekSize {
			return "", ErrVaultLocked
		}
		creds, _, err := v.readVaultCredentialsLocked()
		if err != nil {
			return "", err
		}
		if val, ok := creds[key]; ok {
			return val, nil
		}
		// Lazy migration for pre-v2.28.0 plaintext keyring entries.
		legacy, err := v.kr.Get(keyringService, key)
		if err != nil {
			return "", err
		}
		creds[key] = legacy
		if wErr := v.writeVaultCredentialsLocked(creds); wErr == nil {
			_ = v.kr.Delete(keyringService, key)
		}
		return legacy, nil
	}

	val, err := v.kr.Get(keyringService, key)
	if err == nil {
		return val, nil
	}
	if errors.Is(err, keyring.ErrNotFound) && v.unlocked && len(v.dek) == dekSize {
		if creds, ok, rErr := v.readVaultCredentialsLocked(); rErr == nil && ok {
			if fallback, exists := creds[key]; exists {
				return fallback, nil
			}
		}
	}
	return "", err
}

func (v *Vault) deleteCredential(key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.passphraseEnabled {
		if !v.unlocked || len(v.dek) != dekSize {
			return ErrVaultLocked
		}
		creds, exists, err := v.readVaultCredentialsLocked()
		if err != nil {
			return err
		}
		if exists {
			if _, ok := creds[key]; ok {
				delete(creds, key)
				if err := v.writeVaultCredentialsLocked(creds); err != nil {
					return err
				}
			}
		}
		if err := v.kr.Delete(keyringService, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("%w: %w", ErrPendingKeyringCleanup, err)
		}
		return nil
	}

	if err := v.kr.Delete(keyringService, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	if v.unlocked && len(v.dek) == dekSize {
		if creds, exists, err := v.readVaultCredentialsLocked(); err == nil && exists {
			if _, ok := creds[key]; ok {
				delete(creds, key)
				_ = v.writeVaultCredentialsLocked(creds)
			}
		}
	}
	return nil
}

// MigrateCredentialsToVault moves known plaintext OS keyring server passwords and AI API keys
// into the passphrase-protected encrypted credentials file and removes their plaintext keyring copies.
func (v *Vault) MigrateCredentialsToVault(serverKeys []string, aiProviderIDs []string) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.passphraseEnabled {
		return 0, nil
	}
	if !v.unlocked || len(v.dek) != dekSize {
		return 0, ErrVaultLocked
	}

	seen := make(map[string]struct{}, len(serverKeys)+len(aiProviderIDs))
	keys := make([]string, 0, len(serverKeys)+len(aiProviderIDs))
	addKey := func(k string) {
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for _, sk := range serverKeys {
		if t := strings.TrimSpace(sk); t != "" {
			addKey("server:" + t)
		}
	}
	for _, pid := range aiProviderIDs {
		if t := strings.TrimSpace(pid); t != "" {
			addKey("ai:" + t)
		}
	}
	if len(keys) == 0 {
		return 0, nil
	}

	creds, _, err := v.readVaultCredentialsLocked()
	if err != nil {
		return 0, err
	}

	toPurge := make([]string, 0)
	changed := false
	readFailedCount := 0
	var firstReadErr error
	for _, k := range keys {
		val, gErr := v.kr.Get(keyringService, k)
		if errors.Is(gErr, keyring.ErrNotFound) {
			continue
		}
		if gErr != nil {
			readFailedCount++
			if firstReadErr == nil {
				firstReadErr = fmt.Errorf("read legacy keyring credential %s: %w", k, gErr)
			}
			continue
		}
		// Live keyring entry takes precedence over any stale leftover vault entry.
		if prev, exists := creds[k]; !exists || prev != val {
			creds[k] = val
			changed = true
		}
		toPurge = append(toPurge, k)
	}

	if changed {
		if err := v.writeVaultCredentialsLocked(creds); err != nil {
			return 0, err
		}
	}

	deleteFailedCount := 0
	var firstDeleteErr error
	for _, k := range toPurge {
		if dErr := v.kr.Delete(keyringService, k); dErr != nil && !errors.Is(dErr, keyring.ErrNotFound) {
			deleteFailedCount++
			if firstDeleteErr == nil {
				firstDeleteErr = fmt.Errorf("(%s): %w", k, dErr)
			}
		}
	}
	var errs []error
	if readFailedCount > 0 {
		errs = append(errs, fmt.Errorf("%d credential(s) failed to migrate: %w", readFailedCount, firstReadErr))
	}
	if deleteFailedCount > 0 {
		errs = append(errs, fmt.Errorf("%d credential(s) migrated to vault, %w %w", deleteFailedCount, ErrPendingKeyringCleanup, firstDeleteErr))
	}
	return len(toPurge), errors.Join(errs...)
}

// SaveServerPassword stores a database server password (in the encrypted local vault when
// master passphrase is active, or in the OS keyring otherwise).
func (v *Vault) SaveServerPassword(serverID, password string) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	return v.saveCredential("server:"+serverID, password)
}

// GetServerPassword retrieves a database server password.
func (v *Vault) GetServerPassword(serverID string) (string, error) {
	if serverID == "" {
		return "", errors.New("serverID must not be empty")
	}
	return v.getCredential("server:" + serverID)
}

// DeleteServerPassword removes a database server password from both vault and OS keyring.
func (v *Vault) DeleteServerPassword(serverID string) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	return v.deleteCredential("server:" + serverID)
}

// SaveAIAPIKey stores an optional AI provider API key (in the encrypted local vault when
// master passphrase is active, or in the OS keyring otherwise).
func (v *Vault) SaveAIAPIKey(providerID, apiKey string) error {
	if providerID == "" {
		return errors.New("providerID must not be empty")
	}
	return v.saveCredential("ai:"+providerID, apiKey)
}

// GetAIAPIKey retrieves an AI provider API key.
func (v *Vault) GetAIAPIKey(providerID string) (string, error) {
	if providerID == "" {
		return "", errors.New("providerID must not be empty")
	}
	return v.getCredential("ai:" + providerID)
}

// DeleteAIAPIKey removes an AI provider API key from both vault and OS keyring.
func (v *Vault) DeleteAIAPIKey(providerID string) error {
	if providerID == "" {
		return errors.New("providerID must not be empty")
	}
	return v.deleteCredential("ai:" + providerID)
}

// EncryptWithPassphrase encrypts portable bundle bytes using Argon2id + AES-256-GCM.
func EncryptWithPassphrase(plain []byte, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, fmt.Errorf("%w: passphrase must not be empty", ErrInvalidPassphrase)
	}

	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer zeroBytes(key)

	sealed, err := sealAESGCM(key, plain, []byte(bundleMagic))
	if err != nil {
		return nil, fmt.Errorf("encrypt bundle: %w", err)
	}

	out := make([]byte, 0, len(bundleMagic)+len(salt)+len(sealed))
	out = append(out, bundleMagic...)
	out = append(out, salt...)
	out = append(out, sealed...)
	return out, nil
}

// DecryptWithPassphrase decrypts portable bundle bytes created by EncryptWithPassphrase.
func DecryptWithPassphrase(payload []byte, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, fmt.Errorf("%w: empty passphrase", ErrDecryptFailed)
	}
	minLen := len(bundleMagic) + saltSize + gcmNonceSize + gcmTagSize
	if len(payload) < minLen || !bytes.Equal(payload[:len(bundleMagic)], []byte(bundleMagic)) {
		return nil, fmt.Errorf("%w: invalid bundle header", ErrDecryptFailed)
	}

	saltStart := len(bundleMagic)
	saltEnd := saltStart + saltSize
	salt := payload[saltStart:saltEnd]
	sealed := payload[saltEnd:]

	key := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer zeroBytes(key)

	return openAESGCM(key, sealed, []byte(bundleMagic))
}

func loadOrCreateDEK(appDir string, kr Keyring, dp DataProtector) ([]byte, error) {
	keyPath := filepath.Join(appDir, vaultKeyFile)

	sealed, err := os.ReadFile(keyPath)
	keyFileExists := err == nil
	var keyErr error

	if err == nil {
		if len(sealed) == 0 {
			keyErr = fmt.Errorf("%w: empty vault key file", ErrDecryptFailed)
		} else {
			dek, unprotectErr := unprotectDEK(dp, sealed)
			if unprotectErr == nil {
				// Keep keyring backup synchronized (best effort).
				_ = kr.Set(keyringService, dekBackupUser, base64.StdEncoding.EncodeToString(sealed))
				return dek, nil
			}
			keyErr = unprotectErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read vault key: %w", err)
	}

	// Fallback to keyring backup when vault.key is missing, empty, or corrupted.
	if dek, ok := recoverDEKFromKeyring(keyPath, kr, dp); ok {
		return dek, nil
	}

	// Never silently overwrite an existing 0-byte or corrupted vault.key with a new DEK.
	if keyFileExists {
		return nil, fmt.Errorf("unprotect vault key: %w", keyErr)
	}

	// First initialization: generate fresh 256-bit DEK.
	dek := make([]byte, dekSize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, fmt.Errorf("generate dek: %w", err)
	}

	if err := persistProtectedDEK(appDir, kr, dp, dek); err != nil {
		zeroBytes(dek)
		return nil, err
	}
	return dek, nil
}

func persistProtectedDEK(appDir string, kr Keyring, dp DataProtector, dek []byte) error {
	sealed, err := dp.Protect(dek)
	if err != nil {
		return fmt.Errorf("protect dek: %w", err)
	}
	keyPath := filepath.Join(appDir, vaultKeyFile)
	if err := writeFileAtomic(keyPath, sealed, 0o600); err != nil {
		return fmt.Errorf("write vault key: %w", err)
	}
	if err := kr.Set(keyringService, dekBackupUser, base64.StdEncoding.EncodeToString(sealed)); err != nil {
		return fmt.Errorf("backup vault key in keyring: %w", err)
	}
	return nil
}

func unprotectDEK(dp DataProtector, sealed []byte) ([]byte, error) {
	dek, err := dp.Unprotect(sealed)
	if err != nil {
		return nil, err
	}
	if len(dek) != dekSize {
		zeroBytes(dek)
		return nil, fmt.Errorf("invalid vault key length: %d", len(dek))
	}
	return dek, nil
}

func recoverDEKFromKeyring(keyPath string, kr Keyring, dp DataProtector) ([]byte, bool) {
	b64, err := kr.Get(keyringService, dekBackupUser)
	if err != nil || b64 == "" {
		return nil, false
	}
	backupSealed, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, false
	}
	dek, err := unprotectDEK(dp, backupSealed)
	if err != nil {
		return nil, false
	}
	_ = writeFileAtomic(keyPath, backupSealed, 0o600)
	return dek, true
}

func readVaultMeta(path string) (vaultMeta, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return vaultMeta{}, false, nil
	}
	if err != nil {
		return vaultMeta{}, false, fmt.Errorf("read vault meta: %w", err)
	}
	var meta vaultMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return vaultMeta{}, false, fmt.Errorf("parse vault meta: %w", err)
	}
	return meta, true, nil
}

func writeVaultMeta(path string, meta vaultMeta) error {
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal vault meta: %w", err)
	}
	if err := writeFileAtomic(path, raw, 0o600); err != nil {
		return fmt.Errorf("write vault meta: %w", err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func sealAESGCM(key, plain, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, aad), nil
}

func openAESGCM(key, payload, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}
	nonceSize := gcm.NonceSize()
	if len(payload) < nonceSize+gcm.Overhead() {
		return nil, fmt.Errorf("%w: payload too short", ErrDecryptFailed)
	}
	nonce := payload[:nonceSize]
	ciphertext := payload[nonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}
	return plain, nil
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
