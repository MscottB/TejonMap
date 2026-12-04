package app

import (
	"strings"
	"testing"
)

func TestNormalizeLocale(t *testing.T) {
	cases := map[string]string{
		"":           "es",
		"   ":        "es",
		"es":         "es",
		"ES-MX":      "es",
		"en":         "en",
		"en_US":      "en",
		"pt":         "pt",
		"pt-BR":      "pt-br",
		"invalid!":   "es",
		"es-invalid": "es",
	}
	for in, want := range cases {
		if got := NormalizeLocale(in); got != want {
			t.Fatalf("NormalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMsgTranslationsAndFallback(t *testing.T) {
	if got := msg("es", "scan.completed"); got != "Escaneo completado" {
		t.Fatalf("es message = %q", got)
	}
	if got := msg("en-US", "scan.completed"); got != "Scan completed" {
		t.Fatalf("en message = %q", got)
	}
	// Unknown future locale falls back cleanly to default "es"
	if got := msg("pt", "scan.completed"); got != "Escaneo completado" {
		t.Fatalf("pt fallback = %q", got)
	}
	// Parity check: every es key exists in en
	for key := range backendMessages["es"] {
		if backendMessages["en"][key] == "" {
			t.Fatalf("missing en translation for key %q", key)
		}
	}
}

func TestLocalizeScannerWarning(t *testing.T) {
	msdbRaw := "msdb SQL Agent job steps skipped: mssql: The SELECT permission was denied on the object 'sysjobs', database 'msdb', schema 'dbo'. (229)"
	esOut := localizeScannerWarning("es", msdbRaw)
	if !strings.Contains(esOut, "jobs programados de SQL Server Agent") || !strings.Contains(esOut, "SPs") {
		t.Fatalf("expected friendly Spanish msdb warning, got %q", esOut)
	}
	enOut := localizeScannerWarning("en", msdbRaw)
	if !strings.Contains(enOut, "Optional: SQL Server Agent scheduled jobs") {
		t.Fatalf("expected friendly English msdb warning, got %q", enOut)
	}

	lsES := localizeScannerWarning("es", "linked servers skipped: permission denied")
	if lsES != "Linked Servers omitidos: permission denied" {
		t.Fatalf("unexpected linked servers ES warning: %q", lsES)
	}
	trgES := localizeScannerWarning("es", `triggers in "sales" skipped: permission denied`)
	if trgES != `Triggers en "sales" omitidos: permission denied` {
		t.Fatalf("unexpected triggers ES warning: %q", trgES)
	}
}
