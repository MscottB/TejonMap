package scanner

import (
	"regexp"
	"strings"
)

const redactedValue = "***REDACTED***"

// secretKeyPattern matches key= assignments for password, pwd, secret, or token
// (including prefixed keys like client_secret= or access_token=), stopping at
// a boundary before the key so non-secret keys like password_policy= are untouched.
var secretKeyPattern = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?(?:password|pwd|secret|token))\s*=\s*`)

// SanitizeSecrets masks password=..., pwd=..., secret=..., and token=... values
// inside connection strings and SQL text with "***REDACTED***".
func SanitizeSecrets(input string) string {
	if input == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(input))

	pos := 0
	for pos < len(input) {
		loc := secretKeyPattern.FindStringIndex(input[pos:])
		if loc == nil {
			b.WriteString(input[pos:])
			break
		}
		matchStart := pos + loc[0]
		matchEnd := pos + loc[1]
		b.WriteString(input[pos:matchEnd])

		// Mask the value starting at matchEnd.
		valEnd, wrapped := consumeSecretValue(input, matchEnd)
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
	switch s[start] {
	case '\'':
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
		i := start
		for i < len(s) {
			ch := s[i]
			if ch == ';' || ch == '\'' || ch == '"' || ch == ')' ||
				ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
				break
			}
			i++
		}
		return i, redactedValue
	}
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
	for _, needle := range []string{"password", "pwd", "secret", "token"} {
		if lower == needle || strings.HasSuffix(lower, "_"+needle) || strings.HasSuffix(lower, needle) {
			return true
		}
	}
	return false
}
