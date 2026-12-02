package buildinfo

import (
	"regexp"
	"runtime/debug"
	"strings"
)

var (
	// Version holds the Git tag/describe version injected at build time via -ldflags.
	Version = "v0.0.0-dev"
	// Commit holds the short Git commit SHA injected at build time via -ldflags.
	Commit = ""
	// BuildDate holds the UTC RFC3339 build timestamp injected via -ldflags.
	BuildDate = ""
	// Dirty is set to "true" when built from a dirty working tree.
	Dirty = ""
)

var numericSemverPrefixRe = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)(?:[-+].*)?$`)

// Info describes the compiled application version and VCS provenance.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	Dirty     bool   `json:"dirty"`
}

// Current returns build metadata combining -ldflags overrides with Go VCS buildinfo fallback.
func Current() Info {
	bi, hasBI := debug.ReadBuildInfo()
	return resolve(Version, Commit, BuildDate, Dirty, bi, hasBI)
}

func resolve(version, commit, buildDate, dirty string, bi *debug.BuildInfo, hasBI bool) Info {
	info := Info{
		Version:   strings.TrimSpace(version),
		Commit:    strings.TrimSpace(commit),
		BuildDate: strings.TrimSpace(buildDate),
		Dirty:     strings.EqualFold(strings.TrimSpace(dirty), "true") || dirty == "1",
	}
	if info.Version == "" {
		info.Version = "v0.0.0-dev"
	}

	if hasBI && bi != nil {
		for _, setting := range bi.Settings {
			switch setting.Key {
			case "vcs.revision":
				if info.Commit == "" && setting.Value != "" {
					rev := setting.Value
					if len(rev) > 7 {
						rev = rev[:7]
					}
					info.Commit = rev
				}
			case "vcs.time":
				if info.BuildDate == "" {
					info.BuildDate = setting.Value
				}
			case "vcs.modified":
				if !info.Dirty && setting.Value == "true" {
					info.Dirty = true
				}
			}
		}
	}

	if info.Commit == "" {
		info.Commit = "unknown"
	}
	if strings.HasSuffix(info.Version, "-dirty") {
		info.Dirty = true
	}
	return info
}

// FormatDisplay formats a concise human-readable version string for UI display.
func FormatDisplay(info Info) string {
	v := strings.TrimSpace(info.Version)
	if v == "" {
		v = "v0.0.0-dev"
	}
	if info.Dirty && !strings.HasSuffix(v, "-dirty") {
		v += "-dirty"
	}
	c := strings.TrimSpace(info.Commit)
	if c != "" && c != "unknown" && !strings.Contains(v, c) {
		return v + " (" + c + ")"
	}
	return v
}

// WindowsNumericVersion converts a Git tag or describe output into a strict X.Y.Z
// Windows resource version string, defaulting to "0.1.0" when untagged.
func WindowsNumericVersion(gitVersion string) string {
	trimmed := strings.TrimSpace(gitVersion)
	matches := numericSemverPrefixRe.FindStringSubmatch(trimmed)
	if len(matches) == 2 {
		return matches[1]
	}
	return "0.1.0"
}
