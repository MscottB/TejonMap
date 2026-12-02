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
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
)

const (
	encPrefix       = "enc:v1:"
	vaultKeyFile    = "vault.key"
	vaultMetaFile   = "vault.meta.json"
	keyringService  = "TejonMap"
	dekBackupUser   = "vault-dek-backup"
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
	ErrInvalidPassphrase = errors.New("invalid passphrase")
)

type vaultMeta struct {
	PassphraseEnabled bool   `json:"passphrase_enabled"`
	Salt              string `json:"salt,omitempty"`
	WrappedDEK        string `json:"wrapped_dek,omitempty"`
	ArgonTime         uint32 `json:"argon_time,omitempty"`
	ArgonMemory       uint32 `json:"argon_memory,omitempty"`
	ArgonThreads      uint8  `json:"argon_threads,omitempty"`
}

// DataProtector seals and unseals small secrets using platform protection (e.g., Windows DPAPI).
type DataProtector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
}

// Vault manages the local 256-bit AES-GCM data encryption key (DEK), optional
// Argon2id master passphrase lock, and OS keyring credentials.
type Vault struct {
	mu                sync.RWMutex
	appDir            string
	kr                Keyring
	dp                DataProtector
	dek               []byte
	unlocked          bool
	passphraseEnabled bool
	meta              vaultMeta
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
	}

	if hasMeta && meta.PassphraseEnabled {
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
	v.unlocked = false
}

// SetMasterPassphrase wraps the active DEK with an Argon2id key derived from pass
// and persists the wrapped DEK and salt to vault.meta.json.
func (v *Vault) SetMasterPassphrase(pass string) error {
	if pass == "" {
		return fmt.Errorf("%w: passphrase must not be empty", ErrInvalidPassphrase)
	}

	v.mu.Lock()
	defer v.mu.Unlock()

	if !v.unlocked || len(v.dek) != dekSize {
		return ErrVaultLocked
	}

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
	if err := writeVaultMeta(filepath.Join(v.appDir, vaultMetaFile), meta); err != nil {
		return err
	}

	// Remove plaintext-protectable DEK copies so the master passphrase is required
	// on subsequent launches.
	if err := os.Remove(filepath.Join(v.appDir, vaultKeyFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove vault key file: %w", err)
	}
	if err := v.kr.Delete(keyringService, dekBackupUser); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete keyring dek backup: %w", err)
	}

	v.meta = meta
	v.passphraseEnabled = true
	return nil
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

	if pass == "" {
		return ErrInvalidPassphrase
	}

	salt, err := base64.StdEncoding.DecodeString(v.meta.Salt)
	if err != nil || len(salt) == 0 {
		return fmt.Errorf("%w: invalid vault metadata salt", ErrInvalidPassphrase)
	}
	wrapped, err := base64.StdEncoding.DecodeString(v.meta.WrappedDEK)
	if err != nil || len(wrapped) == 0 {
		return fmt.Errorf("%w: invalid vault metadata wrapped dek", ErrInvalidPassphrase)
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
		return ErrInvalidPassphrase
	}

	v.dek = dek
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
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// SaveServerPassword stores a database server password in the OS keyring.
func (v *Vault) SaveServerPassword(serverID, password string) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	return v.kr.Set(keyringService, "server:"+serverID, password)
}

// GetServerPassword retrieves a database server password from the OS keyring.
func (v *Vault) GetServerPassword(serverID string) (string, error) {
	if serverID == "" {
		return "", errors.New("serverID must not be empty")
	}
	return v.kr.Get(keyringService, "server:"+serverID)
}

// DeleteServerPassword removes a database server password from the OS keyring.
func (v *Vault) DeleteServerPassword(serverID string) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	err := v.kr.Delete(keyringService, "server:"+serverID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// SaveAIAPIKey stores an optional AI provider API key in the OS keyring.
func (v *Vault) SaveAIAPIKey(providerID, apiKey string) error {
	if providerID == "" {
		return errors.New("providerID must not be empty")
	}
	return v.kr.Set(keyringService, "ai:"+providerID, apiKey)
}

// GetAIAPIKey retrieves an AI provider API key from the OS keyring.
func (v *Vault) GetAIAPIKey(providerID string) (string, error) {
	if providerID == "" {
		return "", errors.New("providerID must not be empty")
	}
	return v.kr.Get(keyringService, "ai:"+providerID)
}

// DeleteAIAPIKey removes an AI provider API key from the OS keyring.
func (v *Vault) DeleteAIAPIKey(providerID string) error {
	if providerID == "" {
		return errors.New("providerID must not be empty")
	}
	err := v.kr.Delete(keyringService, "ai:"+providerID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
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

	sealed, err = dp.Protect(dek)
	if err != nil {
		zeroBytes(dek)
		return nil, fmt.Errorf("protect dek: %w", err)
	}

	if err := writeFileAtomic(keyPath, sealed, 0o600); err != nil {
		zeroBytes(dek)
		return nil, fmt.Errorf("write vault key: %w", err)
	}
	if err := kr.Set(keyringService, dekBackupUser, base64.StdEncoding.EncodeToString(sealed)); err != nil {
		zeroBytes(dek)
		return nil, fmt.Errorf("backup vault key in keyring: %w", err)
	}
	return dek, nil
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
