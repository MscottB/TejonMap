package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestResolveUsesLdflagsAndVCSFallback(t *testing.T) {
	bi := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "173dd05abcdef123456"},
			{Key: "vcs.time", Value: "2026-12-02T10:00:00Z"},
			{Key: "vcs.modified", Value: "true"},
		},
	}

	got := resolve("v1.2.3", "", "", "", bi, true)
	if got.Version != "v1.2.3" {
		t.Fatalf("Version = %q, want v1.2.3", got.Version)
	}
	if got.Commit != "173dd05" {
		t.Fatalf("Commit = %q, want 173dd05", got.Commit)
	}
	if got.BuildDate != "2026-12-02T10:00:00Z" {
		t.Fatalf("BuildDate = %q", got.BuildDate)
	}
	if !got.Dirty {
		t.Fatalf("expected Dirty = true")
	}

	explicit := resolve("v1.2.3", "abc1234", "2026-12-02T11:00:00Z", "false", bi, true)
	if explicit.Commit != "abc1234" || explicit.BuildDate != "2026-12-02T11:00:00Z" {
		t.Fatalf("ldflags should override VCS fallback: %+v", explicit)
	}
}

func TestResolveDefaultsWhenNoVCS(t *testing.T) {
	got := resolve("", "", "", "", nil, false)
	if got.Version != "v0.0.0-dev" || got.Commit != "unknown" || got.Dirty {
		t.Fatalf("unexpected dev defaults: %+v", got)
	}
}

func TestFormatDisplay(t *testing.T) {
	cases := []struct {
		name string
		info Info
		want string
	}{
		{
			name: "tagged with commit",
			info: Info{Version: "v1.0.0", Commit: "173dd05"},
			want: "v1.0.0 (173dd05)",
		},
		{
			name: "git describe already includes commit",
			info: Info{Version: "v1.0.0-4-g173dd05", Commit: "173dd05"},
			want: "v1.0.0-4-g173dd05",
		},
		{
			name: "dirty flag appended once",
			info: Info{Version: "v1.0.0", Commit: "173dd05", Dirty: true},
			want: "v1.0.0-dirty (173dd05)",
		},
		{
			name: "unknown commit omitted",
			info: Info{Version: "v0.0.0-dev", Commit: "unknown"},
			want: "v0.0.0-dev",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatDisplay(tc.info); got != tc.want {
				t.Fatalf("FormatDisplay(%+v) = %q, want %q", tc.info, got, tc.want)
			}
		})
	}
}

func TestWindowsNumericVersion(t *testing.T) {
	cases := map[string]string{
		"v1.2.3":               "1.2.3",
		"1.2.3":                "1.2.3",
		"v1.2.3-4-g173dd05":    "1.2.3",
		"v2.0.1-rc1-dirty":     "2.0.1",
		"173dd05":              "0.1.0",
		"v0.0.0-dev":           "0.0.0",
		"":                     "0.1.0",
		"not-a-semver-string":  "0.1.0",
	}
	for in, want := range cases {
		if got := WindowsNumericVersion(in); got != want {
			t.Fatalf("WindowsNumericVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
