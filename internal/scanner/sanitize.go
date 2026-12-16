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
		`(?:[A-Za-z0-9_]*_)?(?:@?rmtpassword|password|passwd|passphrase|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|signing_?key|shared_?access_?key|sig)\s*=\s*` +
		`|IDENTIFIED\s+(?:WITH\s+[A-Za-z0-9_'"` + "`" + `-]+\s+)?BY\s+` +
		`|PASSWORD\s+([NnEe]?['"]|\$[A-Za-z0-9_]*\$)` +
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

// spAddLinkedSrvLoginPosPattern masks the 5th positional password argument in EXEC sp_addlinkedsrvlogin.
var spAddLinkedSrvLoginPosPattern = regexp.MustCompile(
	`(?is)(\bsp_addlinkedsrvlogin\s+(?:(?:[Nn]?'(?:''|[^'])*'|NULL|[^\s,]+)\s*,\s*){4})([Nn]?)'(?:''|[^'])*'`,
)

// CLI password flags inside xp_cmdshell or embedded shell commands.
var (
	cliSQLCmdPasswordPattern = regexp.MustCompile(`(?i)(\b(?:sqlcmd|bcp|osql|isql)\b[^\r\n;]*?\s-P\s+)(?:"[^"]*"|''[^']*''|[^\s'";,)]+)`)
	cliMySQLPasswordPattern  = regexp.MustCompile(`(?i)(\b(?:mysql|mysqldump|mariadb)\b[^\r\n;]*?\s(?:-p|--password=|--password\s+))(?:"[^"]*"|[^\s'";,)]+)`)
)

// Authorization headers, SQL key-value secret inserts, PEM private keys, and colon/JSON/YAML secrets.
var (
	authHeaderPattern     = regexp.MustCompile(`(?i)(\bAuthorization\s*:\s*(?:Bearer|Basic|Token|ApiKey)\s+)([^\s'";,\r\n}]+)`)
	jsonAuthHeaderPattern = regexp.MustCompile(`(?i)("Authorization"\s*:\s*"(?:Bearer|Basic|Token|ApiKey)\s+)([^"]+)(")`)
	pemPrivateKeyPattern  = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	sqlSecretPairPattern  = regexp.MustCompile(`(?i)([Nn]?'[A-Za-z0-9_.:/-]*(?:^|[^A-Za-z0-9]|_)(?:password|passwd|passphrase|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key)'\s*,\s*)([NnEe]?)'(?:''|[^'])*'`)
	kvAPIKeyColonPattern  = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?(?:api_?key|secret_?key|private_?key|account_?key|passphrase))\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s;'"]+)`)
	jsonSecretPattern     = regexp.MustCompile(`(?i)("([^"]*(?:password|passwd|passphrase|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key)[^"]*)"\s*:\s*)"([^"]*)"`)
	yamlSecretPattern     = regexp.MustCompile(`(?im)^([ \t-]*(?:[A-Za-z0-9_]*_)?(?:password|passwd|passphrase|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key)[ \t]*:[ \t]*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s#\r\n]+)`)
)

// SanitizeSecrets masks password=..., pwd=..., secret=..., token=..., SQL PASSWORD/IDENTIFIED BY
// clauses, URI userinfo credentials, JSON/YAML secrets, Authorization headers, CLI password flags,
// key-value SQL secret inserts, PEM private keys, and positional OPENROWSET/sp_addlinkedsrvlogin credentials.
func SanitizeSecrets(input string) string {
	if input == "" {
		return ""
	}
	input = pemPrivateKeyPattern.ReplaceAllString(input, redactedValue)
	input = openRowsetPositionalPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spAddLinkedSrvLoginPosPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = cliSQLCmdPasswordPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = cliMySQLPasswordPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = authHeaderPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = jsonAuthHeaderPattern.ReplaceAllString(input, "${1}"+redactedValue+"${3}")
	input = sqlSecretPairPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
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
	case '$':
		if tag, ok := parseDollarTag(s[start:]); ok {
			bodyStart := start + len(tag)
			if endIdx := strings.Index(s[bodyStart:], tag); endIdx >= 0 {
				return bodyStart + endIdx + len(tag), tag + redactedValue + tag
			}
			return len(s), tag + redactedValue + tag
		}
		i := start
		for i < len(s) && s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' && s[i] != ';' {
			i++
		}
		return i, redactedValue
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
	for _, needle := range []string{"password", "passwd", "passphrase", "pwd", "secret", "secret_key", "secretkey", "token", "apikey", "api_key", "access_key", "accesskey", "account_key", "accountkey", "private_key", "privatekey", "sig"} {
		if lower == needle || strings.HasSuffix(lower, "_"+needle) || strings.HasSuffix(lower, needle) {
			return true
		}
	}
	return false
}
