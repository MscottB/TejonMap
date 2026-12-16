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

func TestGuardReasonESAndEN(t *testing.T) {
	if got := guardReason("es", "NUL byte is not allowed in SQL queries"); !strings.Contains(got, "NUL") {
		t.Fatalf("expected ES NUL message, got %q", got)
	}
	if got := guardReason("en", "NUL byte is not allowed in SQL queries"); !strings.Contains(got, "NUL") {
		t.Fatalf("expected EN NUL message, got %q", got)
	}
	if got := guardReason("es", "4-part linked-server object references are not allowed"); !strings.Contains(got, "4 partes") {
		t.Fatalf("expected ES 4-part message, got %q", got)
	}
	if got := guardReason("es", "forbidden keyword DELETE"); !strings.Contains(got, "comillas") {
		t.Fatalf("expected ES quoting tip for forbidden keyword, got %q", got)
	}
	if got := guardReason("en", "forbidden keyword DELETE"); !strings.Contains(got, "quote") {
		t.Fatalf("expected EN quoting tip for forbidden keyword, got %q", got)
	}
	if got := guardReason("es", "forbidden MySQL/MariaDB keyword FLUSH"); !strings.Contains(got, "MySQL/MariaDB") {
		t.Fatalf("expected ES MySQL keyword message, got %q", got)
	}
}

func TestLocalizeScannerWarningD3D4(t *testing.T) {
	suES := localizeScannerWarning("es", "mssql single_user databases skipped (1): Maint_Single")
	if !strings.Contains(suES, "SINGLE_USER") || !strings.Contains(suES, "Maint_Single") || !strings.Contains(suES, "única conexión") {
		t.Fatalf("unexpected SINGLE_USER ES warning: %q", suES)
	}
	suEN := localizeScannerWarning("en", "mssql single_user databases skipped (1): Maint_Single")
	if !strings.Contains(suEN, "SINGLE_USER") || !strings.Contains(suEN, "Maint_Single") {
		t.Fatalf("unexpected SINGLE_USER EN warning: %q", suEN)
	}

	acES := localizeScannerWarning("es", "mssql auto_close databases skipped (2): LegacyA, LegacyB")
	if !strings.Contains(acES, "AUTO_CLOSE") || !strings.Contains(acES, "LegacyA, LegacyB") || !strings.Contains(acES, "despertarlas") {
		t.Fatalf("unexpected AUTO_CLOSE ES warning: %q", acES)
	}
	acEN := localizeScannerWarning("en", "mssql auto_close databases skipped (2): LegacyA, LegacyB")
	if !strings.Contains(acEN, "AUTO_CLOSE") || !strings.Contains(acEN, "LegacyA, LegacyB") {
		t.Fatalf("unexpected AUTO_CLOSE EN warning: %q", acEN)
	}

	szES := localizeScannerWarning("es", "mysql database sizes skipped: timeout")
	if !strings.Contains(szES, "tamaños de bases") {
		t.Fatalf("unexpected MySQL sizes ES warning: %q", szES)
	}
}
