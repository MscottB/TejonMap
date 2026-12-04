package secrets

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	// TejonMapMagic identifies proprietary encrypted .tejonmap binary packages.
	TejonMapMagic = "TEJONMAP"
	// TejonMapFormatVersion is the binary container format version.
	TejonMapFormatVersion byte = 0x02

	tejonMapFlagGzip   byte = 0x01
	tejonMapHeaderSize      = 8 + 1 + 1 + 4 + 4 + 1 + saltSize // magic + ver + flags + time + mem + threads + salt = 35

	// MinBundlePassphraseLength is the minimum passphrase length required for .tejonmap packages.
	MinBundlePassphraseLength = 8
	// MaxBundleDecompressedBytes bounds gzip decompression to prevent zip/gzip bomb DoS.
	MaxBundleDecompressedBytes int64 = 128 << 20 // 128 MiB

	minBundleArgonTime    uint32 = 1
	maxBundleArgonTime    uint32 = 10
	minBundleArgonMemory  uint32 = 16 * 1024
	maxBundleArgonMemory  uint32 = 512 * 1024
	minBundleArgonThreads uint8  = 1
	maxBundleArgonThreads uint8  = 16
)

// IsTejonMapPackage reports whether raw starts with the binary .tejonmap header.
func IsTejonMapPackage(raw []byte) bool {
	return len(raw) >= tejonMapHeaderSize && bytes.Equal(raw[:len(TejonMapMagic)], []byte(TejonMapMagic))
}

// SealTejonMapPackage compresses plain with gzip and encrypts the full package using
// Argon2id + AES-256-GCM with the 35-byte binary header bound as authenticated data (AAD).
func SealTejonMapPackage(plain []byte, passphrase string) ([]byte, error) {
	if strings.TrimSpace(passphrase) == "" || len([]rune(passphrase)) < MinBundlePassphraseLength {
		return nil, fmt.Errorf("%w: passphrase must be at least %d characters", ErrInvalidPassphrase, MinBundlePassphraseLength)
	}

	var compBuf bytes.Buffer
	gz := gzip.NewWriter(&compBuf)
	if _, err := gz.Write(plain); err != nil {
		_ = gz.Close()
		return nil, fmt.Errorf("compress tejonmap package: %w", err)
	}
	if err := gz.Close(); err != nil {
		return nil, fmt.Errorf("finalize compressed tejonmap package: %w", err)
	}

	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate tejonmap salt: %w", err)
	}

	header := make([]byte, tejonMapHeaderSize)
	copy(header[0:8], TejonMapMagic)
	header[8] = TejonMapFormatVersion
	header[9] = tejonMapFlagGzip
	binary.BigEndian.PutUint32(header[10:14], argonTime)
	binary.BigEndian.PutUint32(header[14:18], argonMemory)
	header[18] = argonThreads
	copy(header[19:tejonMapHeaderSize], salt)

	key := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer zeroBytes(key)

	sealed, err := sealAESGCM(key, compBuf.Bytes(), header)
	if err != nil {
		return nil, fmt.Errorf("encrypt tejonmap package: %w", err)
	}

	out := make([]byte, 0, len(header)+len(sealed))
	out = append(out, header...)
	out = append(out, sealed...)
	return out, nil
}

// OpenTejonMapPackage verifies the binary .tejonmap header, derives the Argon2id key,
// authenticates and decrypts the payload via AES-256-GCM, and bounds-checks decompression.
func OpenTejonMapPackage(raw []byte, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, fmt.Errorf("%w: passphrase is required", ErrDecryptFailed)
	}
	minLen := tejonMapHeaderSize + gcmNonceSize + gcmTagSize
	if len(raw) < minLen || !bytes.Equal(raw[:len(TejonMapMagic)], []byte(TejonMapMagic)) {
		return nil, fmt.Errorf("%w: invalid .tejonmap package header", ErrDecryptFailed)
	}

	ver := raw[8]
	if ver != TejonMapFormatVersion {
		return nil, fmt.Errorf("%w: unsupported .tejonmap format version %d", ErrDecryptFailed, ver)
	}
	flags := raw[9]
	if flags&^tejonMapFlagGzip != 0 {
		return nil, fmt.Errorf("%w: unsupported .tejonmap flags 0x%02x", ErrDecryptFailed, flags)
	}

	aTime := binary.BigEndian.Uint32(raw[10:14])
	aMemory := binary.BigEndian.Uint32(raw[14:18])
	aThreads := raw[18]
	if aTime < minBundleArgonTime || aTime > maxBundleArgonTime ||
		aMemory < minBundleArgonMemory || aMemory > maxBundleArgonMemory ||
		aThreads < minBundleArgonThreads || aThreads > maxBundleArgonThreads {
		return nil, fmt.Errorf("%w: .tejonmap Argon2id parameters out of safe bounds", ErrDecryptFailed)
	}

	header := raw[:tejonMapHeaderSize]
	salt := raw[19:tejonMapHeaderSize]
	cipherPayload := raw[tejonMapHeaderSize:]

	key := argon2.IDKey([]byte(passphrase), salt, aTime, aMemory, aThreads, argonKeyLen)
	defer zeroBytes(key)

	decrypted, err := openAESGCM(key, cipherPayload, header)
	if err != nil {
		return nil, err
	}

	if flags&tejonMapFlagGzip == 0 {
		return decrypted, nil
	}

	gz, err := gzip.NewReader(bytes.NewReader(decrypted))
	if err != nil {
		return nil, fmt.Errorf("%w: open compressed .tejonmap payload: %v", ErrDecryptFailed, err)
	}
	defer func() { _ = gz.Close() }()

	plain, err := io.ReadAll(io.LimitReader(gz, MaxBundleDecompressedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: decompress .tejonmap payload: %v", ErrDecryptFailed, err)
	}
	if int64(len(plain)) > MaxBundleDecompressedBytes {
		return nil, errors.New("decompressed .tejonmap package exceeds maximum size limit")
	}
	return plain, nil
}
