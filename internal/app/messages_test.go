package app

import "testing"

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
