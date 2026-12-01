package scanner

import (
	"reflect"
	"strings"
	"testing"
)

func TestSanitizeSecrets(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		absent   []string
		contains string
	}{
		{
			name:     "dblink_password",
			input:    "SELECT * FROM dblink('host=10.0.0.5 dbname=erp user=ro password=SuperSecret123') AS t(id int)",
			absent:   []string{"SuperSecret123"},
			contains: "password=***REDACTED***')",
		},
		{
			name:     "openrowset_pwd",
			input:    "SELECT * FROM OPENROWSET('SQLNCLI', 'Server=srv;Uid=sa;Pwd=Pass!;', 'SELECT 1')",
			absent:   []string{"Pass!"},
			contains: "Pwd=***REDACTED***;",
		},
		{
			name:     "secret_and_token",
			input:    "Server=srv;Client_Secret=mySecretVal;Access_Token=\"tok123\";Database=erp",
			absent:   []string{"mySecretVal", "tok123"},
			contains: "***REDACTED***",
		},
		{
			name:     "quoted_password",
			input:    "host=10.0.0.5 password='my space secret' dbname=erp",
			absent:   []string{"my space secret"},
			contains: "password='***REDACTED***'",
		},
		{
			name:     "non_secret_preserved",
			input:    "host=10.0.0.5 dbname=erp user=ro password_policy=strict",
			absent:   nil,
			contains: "password_policy=strict",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeSecrets(tc.input)
			for _, bad := range tc.absent {
				if strings.Contains(got, bad) {
					t.Fatalf("SanitizeSecrets leaked %q in %q", bad, got)
				}
			}
			if !strings.Contains(got, tc.contains) {
				t.Fatalf("expected %q to contain %q", got, tc.contains)
			}
		})
	}
}

func TestSanitizeFDWOptions(t *testing.T) {
	orig := map[string]string{
		"host":         "10.0.0.9",
		"dbname":       "ventas",
		"password":     "pgPass99",
		"pwd":          "altPass",
		"secret":       "topSecret",
		"token":        "tokABC",
		"sslpassword":  "certPass",
		"conninfo":     "host=10.0.0.9 password=embeddedSecret",
	}
	origCopy := map[string]string{}
	for k, v := range orig {
		origCopy[k] = v
	}

	got := SanitizeFDWOptions(orig)

	// Input map must not be mutated.
	if !reflect.DeepEqual(orig, origCopy) {
		t.Fatalf("SanitizeFDWOptions mutated input map")
	}

	for _, key := range []string{"password", "pwd", "secret", "token", "sslpassword"} {
		if got[key] != "***REDACTED***" {
			t.Fatalf("expected key %q to be ***REDACTED***, got %q", key, got[key])
		}
	}
	if got["host"] != "10.0.0.9" || got["dbname"] != "ventas" {
		t.Fatalf("non-secret options altered: %+v", got)
	}
	if strings.Contains(got["conninfo"], "embeddedSecret") || !strings.Contains(got["conninfo"], "***REDACTED***") {
		t.Fatalf("expected embedded secret in conninfo to be redacted, got %q", got["conninfo"])
	}
}
