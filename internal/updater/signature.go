package updater

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const (
	// ChecksumsSigAssetName is the detached Base64 Ed25519 signature file for SHA256SUMS.txt.
	ChecksumsSigAssetName = "SHA256SUMS.txt.sig"
	// MaxChecksumsSigBytes caps the downloaded signature asset size (Base64 of 64 bytes is ~88 bytes).
	MaxChecksumsSigBytes = 4096
	// EmbeddedReleasePublicKeyBase64 is the pinned 32-byte raw Ed25519 public key used to verify
	// SHA256SUMS.txt.sig on official TejonMap releases.
	EmbeddedReleasePublicKeyBase64 = "DVmX5r8klBrhckXznZyFhxh5unUtKTtMRhVVj6KlvrM="
)

var (
	ErrSignatureMissing = errors.New("release does not provide SHA256SUMS.txt.sig signature")
	ErrSignatureInvalid = errors.New("SHA256SUMS.txt Ed25519 signature verification failed")
)

// EmbeddedReleasePublicKey returns a copy of the embedded 32-byte Ed25519 release public key.
func EmbeddedReleasePublicKey() (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(EmbeddedReleasePublicKeyBase64))
	if err != nil {
		return nil, fmt.Errorf("%w: decode embedded public key: %v", ErrSignatureInvalid, err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: embedded public key length %d, want %d", ErrSignatureInvalid, len(raw), ed25519.PublicKeySize)
	}
	out := make(ed25519.PublicKey, ed25519.PublicKeySize)
	copy(out, raw)
	return out, nil
}

// DecodeEd25519Signature decodes a detached Base64-encoded 64-byte Ed25519 signature.
func DecodeEd25519Signature(raw []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty signature", ErrSignatureInvalid)
	}
	sig, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base64 signature: %v", ErrSignatureInvalid, err)
	}
	if len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: signature length %d, want %d", ErrSignatureInvalid, len(sig), ed25519.SignatureSize)
	}
	return sig, nil
}

// VerifyChecksumsSignature verifies the Ed25519 signature over the exact raw bytes of SHA256SUMS.txt.
func VerifyChecksumsSignature(checksumsRaw, sigRaw []byte, pubKey ed25519.PublicKey) error {
	if len(pubKey) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: invalid public key length %d", ErrSignatureInvalid, len(pubKey))
	}
	if len(checksumsRaw) == 0 {
		return ErrChecksumsMissing
	}
	sig, err := DecodeEd25519Signature(sigRaw)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pubKey, checksumsRaw, sig) {
		return ErrSignatureInvalid
	}
	return nil
}
