package secrets

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSealAndOpenTejonMapPackage(t *testing.T) {
	plain := []byte(`{"exported_by":"alice","server":"prod-sql-01","table":"dbo.Orders"}`)

	for _, badPass := range []string{"", "   ", "1234567", "        "} {
		if _, err := SealTejonMapPackage(plain, badPass); !errors.Is(err, ErrInvalidPassphrase) {
			t.Fatalf("expected ErrInvalidPassphrase for %q, got %v", badPass, err)
		}
	}

	sealed, err := SealTejonMapPackage(plain, "strong-pass-8")
	if err != nil {
		t.Fatalf("SealTejonMapPackage failed: %v", err)
	}
	if !IsTejonMapPackage(sealed) {
		t.Fatal("expected IsTejonMapPackage to return true")
	}
	if bytes.HasPrefix(bytes.TrimSpace(sealed), []byte("{")) {
		t.Fatal("sealed package must be proprietary binary, not JSON")
	}
	var dummy any
	if json.Unmarshal(sealed, &dummy) == nil {
		t.Fatal("sealed package must not unmarshal as JSON")
	}
	for _, needle := range []string{"alice", "prod-sql-01", "dbo.Orders", "exported_by"} {
		if bytes.Contains(sealed, []byte(needle)) {
			t.Fatalf("sealed package leaked plaintext substring %q", needle)
		}
	}

	got, err := OpenTejonMapPackage(sealed, "strong-pass-8")
	if err != nil {
		t.Fatalf("OpenTejonMapPackage failed: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("round-trip mismatch: got %q want %q", got, plain)
	}

	if _, err := OpenTejonMapPackage(sealed, "wrong-passphrase"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed on wrong passphrase, got %v", err)
	}

	// Flipping a header byte (e.g. version or flags) must fail before or at GCM AAD verification.
	tamperedFlag := append([]byte(nil), sealed...)
	tamperedFlag[9] = 0x02
	if _, err := OpenTejonMapPackage(tamperedFlag, "strong-pass-8"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for tampered flags, got %v", err)
	}

	// Flipping Argon2id memory to huge value must fail parameter bounds check immediately without OOM.
	tamperedMem := append([]byte(nil), sealed...)
	binary.BigEndian.PutUint32(tamperedMem[14:18], 2*1024*1024)
	if _, err := OpenTejonMapPackage(tamperedMem, "strong-pass-8"); !errors.Is(err, ErrDecryptFailed) || !strings.Contains(err.Error(), "bounds") {
		t.Fatalf("expected bounds ErrDecryptFailed for tampered Argon2id params, got %v", err)
	}
}
