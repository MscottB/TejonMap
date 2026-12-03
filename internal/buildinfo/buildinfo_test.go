package buildinfo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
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
	if got.Version != DefaultVersion || got.Commit != "unknown" || got.Dirty {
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
			name: "tagged with commit uses numeric semver with dash",
			info: Info{Version: "v1.0.0", Commit: "173dd05"},
			want: "1.0.0-173dd05",
		},
		{
			name: "git describe already includes commit",
			info: Info{Version: "v1.0.0-4-g173dd05", Commit: "173dd05"},
			want: "1.0.0-4-g173dd05",
		},
		{
			name: "dirty flag appended after commit",
			info: Info{Version: "v1.0.0", Commit: "173dd05", Dirty: true},
			want: "1.0.0-173dd05-dirty",
		},
		{
			name: "untagged git sha gets numeric semver prefix",
			info: Info{Version: "72085e0-dirty", Commit: "72085e0", Dirty: true},
			want: DefaultBaseVersion + "-72085e0-dirty",
		},
		{
			name: "dev version uses vcs commit when available",
			info: Info{Version: DefaultVersion, Commit: "72085e0"},
			want: DefaultBaseVersion + "-72085e0",
		},
		{
			name: "unknown commit keeps dev suffix",
			info: Info{Version: DefaultVersion, Commit: "unknown"},
			want: DefaultVersion,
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
		"v1.2.3":              "1.2.3",
		"1.2.3":               "1.2.3",
		"v1.2.3-4-g173dd05":   "1.2.3",
		"v2.0.1-rc1-dirty":    "2.0.1",
		"173dd05":             DefaultBaseVersion,
		DefaultVersion:        DefaultBaseVersion,
		"":                    DefaultBaseVersion,
		"not-a-semver-string": DefaultBaseVersion,
	}
	for in, want := range cases {
		if got := WindowsNumericVersion(in); got != want {
			t.Fatalf("WindowsNumericVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultBaseVersionMatchesRootVERSIONFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "VERSION"))
	if err != nil {
		t.Fatalf("read root VERSION file: %v", err)
	}
	fileVersion := strings.TrimSpace(string(raw))
	if matched, _ := regexp.MatchString(`^\d+\.\d+\.\d+$`, fileVersion); !matched {
		t.Fatalf("VERSION file must be strict X.Y.Z, got %q", fileVersion)
	}
	if fileVersion != DefaultBaseVersion {
		t.Fatalf("VERSION file = %q, DefaultBaseVersion = %q (must match)", fileVersion, DefaultBaseVersion)
	}

	readJSONVersion := func(rel string, extract func(map[string]any) string) string {
		data, readErr := os.ReadFile(rel)
		if readErr != nil {
			t.Fatalf("read %s: %v", rel, readErr)
		}
		var doc map[string]any
		if jsonErr := json.Unmarshal(data, &doc); jsonErr != nil {
			t.Fatalf("parse %s: %v", rel, jsonErr)
		}
		return strings.TrimSpace(extract(doc))
	}

	if got := readJSONVersion(filepath.Join("..", "..", "wails.json"), func(doc map[string]any) string {
		info, _ := doc["info"].(map[string]any)
		v, _ := info["productVersion"].(string)
		return v
	}); got != fileVersion {
		t.Fatalf("wails.json info.productVersion = %q, want %q", got, fileVersion)
	}

	if got := readJSONVersion(filepath.Join("..", "..", "frontend", "package.json"), func(doc map[string]any) string {
		v, _ := doc["version"].(string)
		return v
	}); got != fileVersion {
		t.Fatalf("frontend/package.json version = %q, want %q", got, fileVersion)
	}

	if got := readJSONVersion(filepath.Join("..", "..", "frontend", "package-lock.json"), func(doc map[string]any) string {
		v, _ := doc["version"].(string)
		return v
	}); got != fileVersion {
		t.Fatalf("frontend/package-lock.json version = %q, want %q", got, fileVersion)
	}

	if got := readJSONVersion(filepath.Join("..", "..", "frontend", "package-lock.json"), func(doc map[string]any) string {
		pkgs, _ := doc["packages"].(map[string]any)
		rootPkg, _ := pkgs[""].(map[string]any)
		v, _ := rootPkg["version"].(string)
		return v
	}); got != fileVersion {
		t.Fatalf("frontend/package-lock.json packages[\"\"] version = %q, want %q", got, fileVersion)
	}

	if got := readJSONVersion(filepath.Join("..", "..", "site", "version.json"), func(doc map[string]any) string {
		v, _ := doc["version"].(string)
		return v
	}); got != fileVersion {
		t.Fatalf("site/version.json version = %q, want %q", got, fileVersion)
	}
}
