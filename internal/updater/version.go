package updater

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	semverCoreRe        = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$`)
	ghBodyDivRe         = regexp.MustCompile(`(?is)<div\b[^>]*\bdata-test-selector=["']body-content["'][^>]*>`)
	ghMarkdownDivRe     = regexp.MustCompile(`(?is)<div\b[^>]*\bclass=["'][^"']*\bmarkdown-body\b[^"']*["'][^>]*>`)
	ghDivTokenRe        = regexp.MustCompile(`(?is)</?div\b[^>]*>`)
	ghHeadingOpenRe     = regexp.MustCompile(`(?is)<h([23])\b[^>]*>`)
	ghHeadingCloseRe    = regexp.MustCompile(`(?is)</h[23]>`)
	ghListItemOpenRe    = regexp.MustCompile(`(?is)<li\b[^>]*>`)
	ghBlockBreakRe      = regexp.MustCompile(`(?is)</(?:li|p|ul|ol|div|blockquote)>|<br\s*/?>|<p\b[^>]*>`)
	ghAnyTagRe          = regexp.MustCompile(`(?s)<[^>]+>`)
	ghRelativeTimeDtRe  = regexp.MustCompile(`(?is)<(?:relative|local)-time\b[^>]*\bdatetime=["']([^"']+)["']`)
)

// ParseSemVer extracts the numeric MAJOR.MINOR.PATCH triple from a version string
// such as "v2.4.0", "2.3.2-e69219d", or "2.3.2-dev".
func ParseSemVer(raw string) (major, minor, patch int, ok bool) {
	trimmed := strings.TrimSpace(raw)
	m := semverCoreRe.FindStringSubmatch(trimmed)
	if len(m) != 4 {
		return 0, 0, 0, false
	}
	maj, err1 := strconv.Atoi(m[1])
	min, err2 := strconv.Atoi(m[2])
	pat, err3 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return maj, min, pat, true
}

// IsNewerVersion returns true strictly when latest has a higher numeric
// MAJOR.MINOR.PATCH than current. Dev/commit suffixes on the same core version
// are treated as not older than that release.
func IsNewerVersion(current, latest string) bool {
	cMaj, cMin, cPat, cOK := ParseSemVer(current)
	lMaj, lMin, lPat, lOK := ParseSemVer(latest)
	if !cOK || !lOK {
		return false
	}
	if lMaj != cMaj {
		return lMaj > cMaj
	}
	if lMin != cMin {
		return lMin > cMin
	}
	return lPat > cPat
}

// NormalizeVersion strips a leading "v" or "V" and surrounding whitespace.
func NormalizeVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 1 && (trimmed[0] == 'v' || trimmed[0] == 'V') && trimmed[1] >= '0' && trimmed[1] <= '9' {
		return trimmed[1:]
	}
	return trimmed
}

// ExtractLocaleReleaseNotes returns the localized subsection ("### Español" or "### English")
// from a bilingual GitHub Release body when present, falling back cleanly to the other
// language or the full normalized body.
func ExtractLocaleReleaseNotes(body, locale string) string {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		return ""
	}

	wantLang := "es"
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en") {
		wantLang = "en"
	}

	sections := map[string][]string{}
	currentLang := ""
	foundAnyLang := false

	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if lang := detectLangHeading(trimmed); lang != "" {
			currentLang = lang
			foundAnyLang = true
			continue
		}
		if currentLang != "" {
			if strings.HasPrefix(trimmed, "## ") {
				currentLang = ""
				continue
			}
			sections[currentLang] = append(sections[currentLang], line)
		}
	}

	if !foundAnyLang {
		return normalized
	}
	if text := strings.TrimSpace(strings.Join(sections[wantLang], "\n")); text != "" {
		return text
	}
	fallback := "es"
	if wantLang == "es" {
		fallback = "en"
	}
	if text := strings.TrimSpace(strings.Join(sections[fallback], "\n")); text != "" {
		return text
	}
	return normalized
}

func detectLangHeading(trimmedLine string) string {
	if !strings.HasPrefix(trimmedLine, "###") {
		return ""
	}
	heading := strings.TrimSpace(strings.TrimLeft(trimmedLine, "#"))
	lower := strings.ToLower(heading)
	switch lower {
	case "español", "espanol", "es":
		return "es"
	case "english", "en":
		return "en"
	default:
		return ""
	}
}

// ExtractReleaseNotesFromHTML parses the curated release notes container from a GitHub
// release tag HTML page (used when api.github.com is rate-limited) and returns the
// localized plain-text Markdown subset matching locale.
func ExtractReleaseNotesFromHTML(htmlText, locale string) string {
	body := extractGitHubReleaseBodyHTML(htmlText)
	if body == "" {
		return ""
	}
	md := ghHeadingOpenRe.ReplaceAllString(body, "\n### ")
	md = ghHeadingCloseRe.ReplaceAllString(md, "\n")
	md = ghListItemOpenRe.ReplaceAllString(md, "\n- ")
	md = ghBlockBreakRe.ReplaceAllString(md, "\n")
	md = ghAnyTagRe.ReplaceAllString(md, "")
	md = html.UnescapeString(md)

	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n"), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		compact := strings.Join(strings.Fields(line), " ")
		if compact == "" || compact == "-" {
			continue
		}
		cleaned = append(cleaned, compact)
	}
	return ExtractLocaleReleaseNotes(strings.Join(cleaned, "\n"), locale)
}

func extractGitHubReleaseBodyHTML(htmlText string) string {
	loc := ghBodyDivRe.FindStringIndex(htmlText)
	if loc == nil {
		loc = ghMarkdownDivRe.FindStringIndex(htmlText)
	}
	if loc == nil {
		return ""
	}
	contentStart := loc[1]
	rest := htmlText[contentStart:]
	depth := 1
	for _, tokLoc := range ghDivTokenRe.FindAllStringIndex(rest, -1) {
		tok := strings.ToLower(rest[tokLoc[0]:tokLoc[1]])
		if strings.HasPrefix(tok, "</div") {
			depth--
			if depth == 0 {
				return rest[:tokLoc[0]]
			}
			continue
		}
		if !strings.HasSuffix(tok, "/>") {
			depth++
		}
	}
	return ""
}

// ExtractPublishedAtFromHTML extracts and validates the RFC3339 timestamp from a
// GitHub release page's <relative-time> or <local-time> element.
func ExtractPublishedAtFromHTML(htmlText string) string {
	m := ghRelativeTimeDtRe.FindStringSubmatch(htmlText)
	if len(m) < 2 {
		return ""
	}
	ts := strings.TrimSpace(m[1])
	if _, err := time.Parse(time.RFC3339, ts); err != nil {
		return ""
	}
	return ts
}
