package buildinfo

import (
	"regexp"
	"runtime/debug"
	"strings"
)

const (
	// DefaultBaseVersion is the numeric SemVer base used when Git has no vX.Y.Z tag.
	// Must stay synchronized with the root VERSION file.
	DefaultBaseVersion = "2.12.0"
	// DefaultVersion is the fallback version string used when no Git metadata exists.
	DefaultVersion = DefaultBaseVersion + "-dev"
)

var (
	// Version holds the Git tag/describe version injected at build time via -ldflags.
	Version = DefaultVersion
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
		info.Version = DefaultVersion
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

func normalizeSemverBase(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return DefaultVersion
	}
	if strings.HasPrefix(trimmed, "v") && len(trimmed) > 1 && trimmed[1] >= '0' && trimmed[1] <= '9' {
		trimmed = trimmed[1:]
	}
	if numericSemverPrefixRe.MatchString(trimmed) {
		return trimmed
	}
	return DefaultBaseVersion + "-" + trimmed
}

// FormatDisplay formats a numeric SemVer-Git string (e.g. "1.0.0-72085e0" or "1.0.0-4-g72085e0-dirty").
func FormatDisplay(info Info) string {
	v := normalizeSemverBase(info.Version)
	dirty := info.Dirty || strings.HasSuffix(v, "-dirty")
	v = strings.TrimSuffix(v, "-dirty")

	c := strings.TrimSpace(info.Commit)
	if c != "" && c != "unknown" {
		if v == DefaultVersion {
			v = DefaultBaseVersion + "-" + c
		} else if !strings.Contains(v, c) {
			v += "-" + c
		}
	}
	if dirty {
		v += "-dirty"
	}
	return v
}

// WindowsNumericVersion converts a Git tag or describe output into a strict X.Y.Z
// Windows resource version string, defaulting to "1.0.0" when untagged.
func WindowsNumericVersion(gitVersion string) string {
	trimmed := strings.TrimSpace(gitVersion)
	matches := numericSemverPrefixRe.FindStringSubmatch(trimmed)
	if len(matches) == 2 {
		return matches[1]
	}
	return DefaultBaseVersion
}
