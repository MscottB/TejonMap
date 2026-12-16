package policy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tejonmap/internal/storage"
)

type mockRegistryReader struct {
	vals RegistryValues
	err  error
}

func (m mockRegistryReader) Read() (RegistryValues, error) {
	return m.vals, m.err
}

func boolPtr(v bool) *bool {
	return &v
}

func strPtr(v string) *string {
	return &v
}

func writeTempPolicyFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write temp policy file: %v", err)
	}
	return path
}

func TestLoadFromSourcesEmptyReturnsInactive(t *testing.T) {
	missingPath := filepath.Join(t.TempDir(), "does-not-exist.json")

	p := LoadFromSources(missingPath, mockRegistryReader{})
	if p.Active {
		t.Fatalf("expected Active=false when file missing and registry empty, got %+v", p)
	}
	if p.Source != SourceNone {
		t.Fatalf("expected Source=%q, got %q", SourceNone, p.Source)
	}

	pNil := LoadFromSources("", nil)
	if pNil.Active || pNil.Source != SourceNone {
		t.Fatalf("expected inactive none policy for empty path and nil reader, got %+v", pNil)
	}

	emptyJSONPath := writeTempPolicyFile(t, []byte("{}"))
	pEmptyObj := LoadFromSources(emptyJSONPath, mockRegistryReader{})
	if pEmptyObj.Active || pEmptyObj.Source != SourceNone {
		t.Fatalf("expected inactive none policy for empty JSON object, got %+v", pEmptyObj)
	}
}

func TestLoadFromSourcesPrecedenceRegistryOverFile(t *testing.T) {
	jsonPath := writeTempPolicyFile(t, []byte(`{
		"organization_name": "JSON Org",
		"block_amber_override": false,
		"disable_adhoc_queries": true,
		"require_tls_strict": true
	}`))

	p := LoadFromSources(jsonPath, mockRegistryReader{
		vals: RegistryValues{
			OrganizationName:   strPtr("Reg Org"),
			BlockAmberOverride: boolPtr(true),
			RequireTLSStrict:   boolPtr(false),
		},
	})

	if !p.Active {
		t.Fatalf("expected Active=true, got %+v", p)
	}
	if p.Source != SourceRegistryAndFile {
		t.Fatalf("expected Source=%q, got %q", SourceRegistryAndFile, p.Source)
	}
	if !p.BlockAmberOverride {
		t.Fatalf("expected BlockAmberOverride=true from registry override, got false")
	}
	if !p.DisableAdHocQueries {
		t.Fatalf("expected DisableAdHocQueries=true preserved from file, got false")
	}
	if p.RequireTLSStrict {
		t.Fatalf("expected RequireTLSStrict=false from explicit registry override, got true")
	}
	if p.OrganizationName != "Reg Org" {
		t.Fatalf("expected OrganizationName=%q, got %q", "Reg Org", p.OrganizationName)
	}
}

func TestLoadFromSourcesSingleSourcesAndBOM(t *testing.T) {
	t.Run("file_only_org_name_activates_policy", func(t *testing.T) {
		jsonPath := writeTempPolicyFile(t, []byte(`{"organization_name": "Acme Bank"}`))
		p := LoadFromSources(jsonPath, mockRegistryReader{})
		if !p.Active || p.Source != SourceFile || p.OrganizationName != "Acme Bank" {
			t.Fatalf("unexpected policy: %+v", p)
		}
	})

	t.Run("file_with_utf8_bom_parses_cleanly", func(t *testing.T) {
		bom := []byte{0xEF, 0xBB, 0xBF}
		payload := append(bom, []byte(`{"disable_remote_ai": true, "enforce_host_redaction": true}`)...)
		jsonPath := writeTempPolicyFile(t, payload)
		p := LoadFromSources(jsonPath, nil)
		if !p.Active || p.Source != SourceFile || !p.DisableRemoteAI || !p.EnforceHostRedaction {
			t.Fatalf("unexpected policy from BOM JSON: %+v", p)
		}
	})

	t.Run("registry_only_explicit_false_marks_active_source", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "missing.json")
		p := LoadFromSources(missingPath, mockRegistryReader{
			vals: RegistryValues{
				BlockAmberOverride: boolPtr(false),
			},
		})
		if !p.Active || p.Source != SourceRegistry || p.BlockAmberOverride {
			t.Fatalf("unexpected registry-only policy: %+v", p)
		}
	})
}

func TestLoadFromSourcesInvalidJSONActivatesFailSafe(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "malformed_json", content: "{bad"},
		{name: "empty_file", content: ""},
		{name: "null_json", content: "null"},
		{name: "array_json", content: "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			badPath := writeTempPolicyFile(t, []byte(tc.content))
			p := LoadFromSources(badPath, mockRegistryReader{})
			if !p.Active {
				t.Fatalf("expected Active=true in fail-safe mode, got %+v", p)
			}
			if p.Source != SourceInvalidFileFailSafe {
				t.Fatalf("expected Source=%q, got %q", SourceInvalidFileFailSafe, p.Source)
			}
			if !p.BlockAmberOverride {
				t.Fatalf("expected BlockAmberOverride=true in fail-safe mode")
			}
			if !p.DisableAdHocQueries {
				t.Fatalf("expected DisableAdHocQueries=true in fail-safe mode")
			}
			if !p.DisableUpdateChecks {
				t.Fatalf("expected DisableUpdateChecks=true in fail-safe mode")
			}
			if !p.DisableRemoteAI {
				t.Fatalf("expected DisableRemoteAI=true in fail-safe mode (D9)")
			}
			if !p.EnforceHostRedaction {
				t.Fatalf("expected EnforceHostRedaction=true in fail-safe mode (D9)")
			}
			if !p.RequireTLSStrict {
				t.Fatalf("expected RequireTLSStrict=true in fail-safe mode (D9)")
			}
			if p.Warning == "" {
				t.Fatalf("expected non-empty Warning in fail-safe mode")
			}
		})
	}

	t.Run("invalid_json_then_registry_overrides", func(t *testing.T) {
		badPath := writeTempPolicyFile(t, []byte("{bad"))
		p := LoadFromSources(badPath, mockRegistryReader{
			vals: RegistryValues{
				OrganizationName: strPtr("Reg Org"),
				RequireTLSStrict: boolPtr(true),
			},
		})
		if !p.Active || p.Source != SourceInvalidFileFailSafe {
			t.Fatalf("expected fail-safe source and active=true, got %+v", p)
		}
		if !p.BlockAmberOverride || !p.DisableAdHocQueries {
			t.Fatalf("expected fail-safe flags preserved when not overridden, got %+v", p)
		}
		if p.OrganizationName != "Reg Org" || !p.RequireTLSStrict {
			t.Fatalf("expected registry overrides applied over fail-safe, got %+v", p)
		}
		if p.Warning == "" {
			t.Fatalf("expected Warning to remain populated")
		}
	})

	t.Run("registry_read_error_activates_failsafe_warning", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), "missing.json")
		p := LoadFromSources(missingPath, mockRegistryReader{
			err: errors.New("unexpected registry value type"),
		})
		if !p.Active || !p.BlockAmberOverride || !p.DisableAdHocQueries || !p.DisableUpdateChecks ||
			!p.DisableRemoteAI || !p.EnforceHostRedaction || !p.RequireTLSStrict || p.Warning == "" {
			t.Fatalf("expected all fail-safe protections on registry read error (D9), got %+v", p)
		}
	})
}

func TestValidateStrictTLS(t *testing.T) {
	cases := []struct {
		name      string
		tlsMode   storage.TLSMode
		trustCert bool
		wantErr   bool
	}{
		{name: "true_verified", tlsMode: storage.TLSTrue, trustCert: false, wantErr: false},
		{name: "strict_verified", tlsMode: storage.TLSStrict, trustCert: false, wantErr: false},
		{name: "empty_defaults_to_true_verified", tlsMode: "", trustCert: false, wantErr: false},
		{name: "empty_with_trust_cert_rejected", tlsMode: "", trustCert: true, wantErr: true},
		{name: "disable_rejected", tlsMode: storage.TLSDisable, trustCert: false, wantErr: true},
		{name: "legacy_tls10_rejected", tlsMode: storage.TLSLegacyTLS10, trustCert: false, wantErr: true},
		{name: "true_with_trust_cert_rejected", tlsMode: storage.TLSTrue, trustCert: true, wantErr: true},
		{name: "strict_with_trust_cert_rejected", tlsMode: storage.TLSStrict, trustCert: true, wantErr: true},
		{name: "unknown_tls_mode_rejected", tlsMode: storage.TLSMode("prefer"), trustCert: false, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateStrictTLS(tc.tlsMode, tc.trustCert)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateStrictTLS(%q, %v) err=%v, wantErr=%v", tc.tlsMode, tc.trustCert, err, tc.wantErr)
			}
		})
	}
}

func TestIsLoopbackURL(t *testing.T) {
	cases := []struct {
		rawURL string
		want   bool
	}{
		{rawURL: "http://localhost:11434", want: true},
		{rawURL: "https://localhost:11434/v1", want: true},
		{rawURL: "http://LOCALHOST:11434/v1", want: true},
		{rawURL: "http://127.0.0.1:1234/v1", want: true},
		{rawURL: "http://127.0.1.1:8080", want: true},
		{rawURL: "http://[::1]:11434", want: true},
		{rawURL: "https://api.openai.com/v1", want: false},
		{rawURL: "https://10.0.0.5/v1", want: false},
		{rawURL: "http://0.0.0.0:11434", want: false},
		{rawURL: "http://localhost.evil.com:11434", want: false},
		{rawURL: "http://localhost@evil.com:11434", want: false},
		{rawURL: "http://evil.com@localhost:11434", want: false},
		{rawURL: "file://localhost/C:/temp", want: false},
		{rawURL: "localhost:11434", want: false},
		{rawURL: "", want: false},
		{rawURL: "   ", want: false},
	}

	for _, tc := range cases {
		if got := IsLoopbackURL(tc.rawURL); got != tc.want {
			t.Errorf("IsLoopbackURL(%q) = %v, want %v", tc.rawURL, got, tc.want)
		}
	}
}

func TestStaticAndDefaultHelpers(t *testing.T) {
	want := EnterprisePolicy{
		Active:             true,
		Source:             SourceRegistry,
		OrganizationName:   "Inkun QA",
		BlockAmberOverride: true,
	}
	if got := NewStaticProvider(want).Current(); got != want {
		t.Fatalf("NewStaticProvider().Current() = %+v, want %+v", got, want)
	}

	customBase := t.TempDir()
	t.Setenv("PROGRAMDATA", customBase)
	gotPath := DefaultPolicyFilePath()
	wantPath := filepath.Join(customBase, "Inkun", "TejonMap", "policy.json")
	if gotPath != wantPath {
		t.Fatalf("DefaultPolicyFilePath() = %q, want %q", gotPath, wantPath)
	}

	t.Setenv("PROGRAMDATA", "")
	fallbackPath := DefaultPolicyFilePath()
	if !filepath.IsAbs(fallbackPath) {
		t.Fatalf("expected absolute fallback DefaultPolicyFilePath(), got %q", fallbackPath)
	}

	sys := NewSystemProvider()
	if sys == nil {
		t.Fatal("expected non-nil NewSystemProvider()")
	}
	_ = sys.Current()
}

func TestExamplePolicyJSONParsesCleanly(t *testing.T) {
	examplePath := filepath.Join("..", "..", "docs", "enterprise-policy.example.json")
	p := LoadFromSources(examplePath, nil)
	if !p.Active || p.Source != SourceFile {
		t.Fatalf("expected example JSON to load cleanly as file source, got %+v", p)
	}
	if p.Warning != "" {
		t.Fatalf("expected no warning for example JSON, got %q", p.Warning)
	}
	if !p.BlockAmberOverride || !p.DisableAdHocQueries || !p.RequireTicketForAmber || !p.RequireTLSStrict || !p.DisableRemoteAI || !p.EnforceHostRedaction || !p.DisableUpdateChecks {
		t.Fatalf("expected all policy flags enabled in example template, got %+v", p)
	}
}

func TestDisableUpdateChecksJSONRegistryAndFailSafe(t *testing.T) {
	t.Run("json_enables_disable_update_checks", func(t *testing.T) {
		pPath := writeTempPolicyFile(t, []byte(`{"disable_update_checks": true}`))
		p := LoadFromSources(pPath, mockRegistryReader{})
		if !p.Active || !p.DisableUpdateChecks || p.Source != SourceFile {
			t.Fatalf("expected Active=true DisableUpdateChecks=true Source=file, got %+v", p)
		}
	})

	t.Run("registry_overrides_json_disable_update_checks", func(t *testing.T) {
		pPath := writeTempPolicyFile(t, []byte(`{"disable_update_checks": true}`))
		p := LoadFromSources(pPath, mockRegistryReader{
			vals: RegistryValues{DisableUpdateChecks: boolPtr(false)},
		})
		if !p.Active || p.DisableUpdateChecks || p.Source != SourceRegistryAndFile {
			t.Fatalf("expected registry false override, got %+v", p)
		}
	})

	t.Run("invalid_json_failsafe_disables_update_checks", func(t *testing.T) {
		pPath := writeTempPolicyFile(t, []byte(`{invalid-json`))
		p := LoadFromSources(pPath, mockRegistryReader{})
		if !p.Active || !p.DisableUpdateChecks || p.Source != SourceInvalidFileFailSafe {
			t.Fatalf("expected fail-safe to set DisableUpdateChecks=true, got %+v", p)
		}
	})
}
