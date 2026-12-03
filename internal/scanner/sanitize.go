package scanner

import (
	"regexp"
	"strings"
)

const redactedValue = "***REDACTED***"

// secretKeyPattern matches key= assignments for sensitive keys (including
// prefixed keys like client_secret= or access_token=), stopping at a boundary
// before the key so non-secret keys like password_policy= are untouched, as well
// as space-separated SQL PASSWORD '...' / "..." / N'...' and IDENTIFIED BY ... clauses.
var secretKeyPattern = regexp.MustCompile(
	`(?i)(^|[^A-Za-z0-9_])(?:` +
		`(?:[A-Za-z0-9_]*_)?(?:@?rmtpassword|password|passwd|pass|pwd|secret|token|api_?key|access_key)\s*=\s*` +
		`|IDENTIFIED\s+BY\s+` +
		`|PASSWORD\s+([NnEe]?['"])` +
		`)`,
)

// uriUserinfoPattern masks the password in <scheme>://<user>:<secret>@<host>.
var uriUserinfoPattern = regexp.MustCompile(
	`([A-Za-z][A-Za-z0-9+.-]*://[^:/?#\s@'"]+:)[^/?#\s@'"]+(@[^\s/?#'";)]+)`,
)

// openRowsetPositionalPattern masks the 3rd semicolon-delimited password segment
// in positional OPENROWSET('provider', 'host';'user';'pass', ...).
var openRowsetPositionalPattern = regexp.MustCompile(
	`(?is)(\bOPENROWSET\s*\(\s*[Nn]?'(?:''|[^'])*'\s*,\s*[Nn]?'(?:''|[^'])*'\s*;\s*[Nn]?'(?:''|[^'])*'\s*;\s*)([Nn]?)'(?:''|[^'])*'`,
)

// positional OPENROWSET credentials with "***REDACTED***".
var (
	kvAPIKeyColonPattern = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?api_?key)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s;'"]+)`)
	jsonSecretPattern    = regexp.MustCompile(`(?i)("([^"]*(?:password|pwd|secret|token|api_?key|access_key)[^"]*)"\s*:\s*)"([^"]*)"`)
	yamlSecretPattern    = regexp.MustCompile(`(?im)^([ \t-]*(?:[A-Za-z0-9_]*_)?(?:password|passwd|pass|pwd|secret|token|api_?key|access_key)[ \t]*:[ \t]*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s#\r\n]+)`)
)

// SanitizeSecrets masks password=..., pwd=..., secret=..., token=..., SQL PASSWORD/IDENTIFIED BY
// clauses, URI userinfo credentials, JSON/YAML secrets, and positional OPENROWSET credentials with "***REDACTED***".
func SanitizeSecrets(input string) string {
	if input == "" {
		return ""
	}
	input = openRowsetPositionalPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = uriUserinfoPattern.ReplaceAllString(input, "${1}"+redactedValue+"${2}")
	input = jsonSecretPattern.ReplaceAllString(input, `${1}"`+redactedValue+`"`)
	input = yamlSecretPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = kvAPIKeyColonPattern.ReplaceAllString(input, "${1}${2}="+redactedValue)

	var b strings.Builder
	b.Grow(len(input))

	pos := 0
	for pos < len(input) {
		sub := secretKeyPattern.FindStringSubmatchIndex(input[pos:])
		if sub == nil {
			b.WriteString(input[pos:])
			break
		}
		matchStart := pos + sub[0]
		valStart := pos + sub[1]
		if sub[4] >= 0 {
			valStart = pos + sub[4]
		}
		b.WriteString(input[pos:valStart])

		// Mask the value starting at valStart.
		valEnd, wrapped := consumeSecretValue(input, valStart)
		b.WriteString(wrapped)
		pos = valEnd
		if pos == matchStart {
			// Defensive guard against zero-progress loops.
			b.WriteByte(input[pos])
			pos++
		}
	}
	return b.String()
}

func consumeSecretValue(s string, start int) (int, string) {
	if start >= len(s) {
		return start, redactedValue
	}
	if start+1 < len(s) && (s[start] == 'N' || s[start] == 'n' || s[start] == 'E' || s[start] == 'e') && s[start+1] == '\'' {
		end, masked := consumeSingleQuoted(s, start+1)
		return end, s[start:start+1] + masked
	}
	switch s[start] {
	case '\'':
		return consumeSingleQuoted(s, start)
	case '"':
		i := start + 1
		for i < len(s) {
			if s[i] == '\\' && i+1 < len(s) {
				i += 2
				continue
			}
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					i += 2
					continue
				}
				return i + 1, `"` + redactedValue + `"`
			}
			i++
		}
		return len(s), `"` + redactedValue + `"`
	case '{':
		i := start + 1
		for i < len(s) {
			if s[i] == '}' {
				return i + 1, "{" + redactedValue + "}"
			}
			i++
		}
		return len(s), "{" + redactedValue + "}"
	default:
		// Do not redact SQL variable references (e.g., token = @t) or function calls (e.g., COALESCE(...)).
		if s[start] == '@' {
			i := start + 1
			for i < len(s) && isIdentTokenByte(s[i]) {
				i++
			}
			return i, s[start:i]
		}
		if isIdentStartTokenByte(s[start]) {
			j := start
			for j < len(s) && isIdentTokenByte(s[j]) {
				j++
			}
			k := j
			for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
				k++
			}
			if k < len(s) && s[k] == '(' {
				return j, s[start:j]
			}
		}
		i := start
		for i < len(s) {
			ch := s[i]
			if ch == ';' || ch == '\'' || ch == '"' || ch == ')' || ch == ',' ||
				ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				break
			}
			i++
		}
		return i, redactedValue
	}
}

func isIdentStartTokenByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || b == '_'
}

func isIdentTokenByte(b byte) bool {
	return isIdentStartTokenByte(b) || (b >= '0' && b <= '9') || b == '$' || b == '@' || b == '#'
}

// SanitizeSQLComment collapses CR/LF and ASCII control bytes so untrusted database names
// or version strings embedded inside '-- ...' comment lines cannot break onto new SQL lines.
func SanitizeSQLComment(s string) string {
	if s == "" {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

func consumeSingleQuoted(s string, start int) (int, string) {
	i := start + 1
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1, "'" + redactedValue + "'"
		}
		i++
	}
	return len(s), "'" + redactedValue + "'"
}

// SanitizeFDWOptions returns a new map with sensitive option values replaced by "***REDACTED***"
// and non-sensitive string values scrubbed via SanitizeSecrets.
func SanitizeFDWOptions(opts map[string]string) map[string]string {
	if opts == nil {
		return nil
	}
	out := make(map[string]string, len(opts))
	for k, v := range opts {
		if isSensitiveOptionKey(k) {
			out[k] = redactedValue
		} else {
			out[k] = SanitizeSecrets(v)
		}
	}
	return out
}

func isSensitiveOptionKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	if lower == "pass" || strings.HasSuffix(lower, "_pass") {
		return true
	}
	for _, needle := range []string{"password", "passwd", "pwd", "secret", "token", "apikey", "api_key", "access_key"} {
		if lower == needle || strings.HasSuffix(lower, "_"+needle) || strings.HasSuffix(lower, needle) {
			return true
		}
	}
	return false
}
