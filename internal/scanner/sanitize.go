package scanner

import (
	"regexp"
	"strings"
)

const redactedValue = "***REDACTED***"

// secretKeyPattern matches key= and key:= assignments for sensitive keys (including
// prefixed keys like client_secret=, PGPASSWORD=, @pwd=, or access_token=), stopping at a boundary
// before the key so non-secret keys like password_policy= are untouched, as well
// as space-separated SQL PASSWORD '...' / "..." / N'...' and IDENTIFIED BY/USING/AS clauses.
var secretKeyPattern = regexp.MustCompile(
	`(?i)(^|[^A-Za-z0-9_])(?:` +
		`(@?(?:[A-Za-z0-9_]*(?:password|passwd|passphrase)|(?:[A-Za-z0-9_]*_)?(?:password_?hash|passwd_?hash|pwd_?hash|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|signing_?key|shared_?access_?key|sig|contrase[ñÑn]a|clave)))(\s*:?=\s*)` +
		`|IDENTIFIED\s+(?:(?:WITH|VIA)\s+[A-Za-z0-9_'"` + "`" + `-]+\s+)?(?:BY|USING|AS)\s+` +
		`|PASSWORD\s+([NnEe]?['"]|\$[A-Za-z0-9_]*\$)` +
		`)`,
)

// uriUserinfoPattern masks the password in <scheme>://<user>:<secret>@<host>.
var uriUserinfoPattern = regexp.MustCompile(
	`([A-Za-z][A-Za-z0-9+.:-]*://[^:/?#\s@'"]+:)[^/?#\s@'"]+(@[^\s/?#'";)]+)`,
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

// SQL Server legacy sp_addlogin and sp_password stored procedure calls.
var (
	spAddLoginPosPattern      = regexp.MustCompile(`(?is)(\bsp_addlogin\s+(?:[Nn]?'(?:''|[^'])*'|[^\s,]+)\s*,\s*)([Nn]?)'(?:''|[^'])*'`)
	spPasswordFirstArgPattern = regexp.MustCompile(`(?is)(\bsp_password\s+)([Nn]?)'(?:''|[^'])*'(\s*,)`)
	spPasswordSecondArgPattern = regexp.MustCompile(`(?is)(\bsp_password\s+(?:[Nn]?'(?:''|[^'])*'|NULL|[^\s,]+)\s*,\s*)([Nn]?)'(?:''|[^'])*'`)
	spPasswordNamedArgPattern = regexp.MustCompile(`(?is)(\bsp_password\b[^;\r\n]*?@(?:old|new)\s*=\s*)([Nn]?)'(?:''|[^'])*'`)
)

// SQL DECLARE typed variable defaults, SET PASSWORD, IDENTIFIED ... PASSWORD(), and UPDATE key-value secrets.
var (
	declareSecretSinglePattern = regexp.MustCompile(`(?i)(\b(?:DECLARE\s+)?@?(?:[A-Za-z0-9_]*(?:password|passwd|passphrase)|(?:[A-Za-z0-9_]*_)?(?:password_?hash|passwd_?hash|pwd_?hash|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|contrase[ñÑn]a|clave))\s+(?:AS\s+)?(?:[\["` + "`" + `]?(?:NVARCHAR|VARCHAR|NCHAR|CHAR|SYSNAME|TEXT|VARBINARY|BINARY|STRING|CHARACTER\s+VARYING)[\]"` + "`" + `]?\s*(?:\([^)]*\))?)\s*(?::?=|DEFAULT)\s*)([NnEe]?)'(?:''|\\.|[^'])*'`)
	declareSecretDoublePattern = regexp.MustCompile(`(?i)(\b(?:DECLARE\s+)?@?(?:[A-Za-z0-9_]*(?:password|passwd|passphrase)|(?:[A-Za-z0-9_]*_)?(?:password_?hash|passwd_?hash|pwd_?hash|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|contrase[ñÑn]a|clave))\s+(?:AS\s+)?(?:[\["` + "`" + `]?(?:NVARCHAR|VARCHAR|NCHAR|CHAR|SYSNAME|TEXT|VARBINARY|BINARY|STRING|CHARACTER\s+VARYING)[\]"` + "`" + `]?\s*(?:\([^)]*\))?)\s*(?::?=|DEFAULT)\s*)"(?:""|\\.|[^"])*"`)
	setPasswordSinglePattern   = regexp.MustCompile(`(?i)(\bSET\s+PASSWORD(?:\s+FOR\s+[^\s=]+(?:\s*@\s*[^\s=]+)?)?\s*=\s*(?:(?:OLD_)?PASSWORD\s*\(\s*)?)([NnEe]?)'(?:''|\\.|[^'])*'`)
	setPasswordDoublePattern   = regexp.MustCompile(`(?i)(\bSET\s+PASSWORD(?:\s+FOR\s+[^\s=]+(?:\s*@\s*[^\s=]+)?)?\s*=\s*(?:(?:OLD_)?PASSWORD\s*\(\s*)?)"(?:""|\\.|[^"])*"`)
	identifiedAuthFuncPattern  = regexp.MustCompile(`(?i)(\bIDENTIFIED\s+(?:WITH|VIA)\s+[A-Za-z0-9_'"` + "`" + `-]+\s+(?:BY|USING|AS)\s+(?:OLD_)?PASSWORD\s*\(\s*)([NnEe]?)'(?:''|\\.|[^'])*'`)
	updateSecretKVStmtPattern  = regexp.MustCompile(`(?is)\bUPDATE\s+(?:[\[\]` + "`" + `"A-Za-z0-9_$.]+\s+(?:(?:AS\s+)?[A-Za-z_][A-Za-z0-9_]*\s+)?)?SET\s+(.*?)\s+WHERE\s+([^;]+)`)
	updateWhereKeyNamePattern  = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_])(?:[\[\]` + "`" + `"]?(?:[A-Za-z0-9_]*_)?(?:name|nombre|key|clave|param|parameter|setting|config_key|prop|property|code|codigo|id|option_name|k)[\[\]` + "`" + `"]?)\s*=\s*[NnEe]?'(?:[A-Za-z0-9_.:/-]*[_./:-])?(?:password|passwd|passphrase|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|contrase[ñÑn]a|clave)'`)
	cryptoFuncCallPattern      = regexp.MustCompile(`(?i)\b(ENCRYPTBYPASSPHRASE|DECRYPTBYPASSPHRASE|PWDENCRYPT|PWDCOMPARE|AES_ENCRYPT|AES_DECRYPT|pgp_sym_encrypt_bytea|pgp_sym_decrypt_bytea|pgp_sym_encrypt|pgp_sym_decrypt)\s*\(`)
	insertSecretHeadPattern    = regexp.MustCompile(`(?is)\bINSERT\s+(?:IGNORE\s+)?(?:INTO\s+)?(?:[\[\]` + "`" + `"A-Za-z0-9_$.]+)\s*\(([^)]+)\)\s*VALUES\s*\(`)
	insertSelectHeadPattern    = regexp.MustCompile(`(?is)\bINSERT\s+(?:IGNORE\s+)?(?:INTO\s+)?(?:[\[\]` + "`" + `"A-Za-z0-9_$.]+)\s*\(([^)]+)\)\s*SELECT\s+(?:(?:DISTINCT|ALL)\s+)?(?:TOP\s*(?:\([^)]*\)|\d+)\s+(?:PERCENT\s+)?)?`)
)

// CLI password flags inside xp_cmdshell or embedded shell commands.
var (
	cliSQLCmdPasswordPattern = regexp.MustCompile(`(?i)(\b(?:sqlcmd|bcp|osql|isql)\b[^\r\n;]*?\s-P\s+)(?:"[^"]*"|''[^']*''|[^\s'";,)]+)`)
	cliMySQLPasswordPattern  = regexp.MustCompile(`(?i)(\b(?:mysql|mysqldump|mysqladmin|mysqlimport|mysqlshow|mariadb|mariadb-admin)\b[^\r\n;]*?\s(?:-p|--password=|--password\s+))(?:"[^"]*"|[^\s'";,)]+)`)
	cliCurlUserPattern       = regexp.MustCompile(`(?i)(\bcurl\b[^\r\n;]*?\s(?:-u\s*|--user(?:=|\s+))(?:"|')?[^:\s'";,)]+:)([^\s'";,)]+)`)
	netUseAfterSharePattern  = regexp.MustCompile(`(?i)(\bnet\s+use\s+(?:[A-Za-z]:\s+)?\\\\[^\s'"]+\\[^\s'"]+\s+)(?:"[^"]*"|'[^']*'|[^/\s*'",;)\r\n][^\s'",;)\r\n]*)`)
	netUseAfterUserPattern   = regexp.MustCompile(`(?i)(\bnet\s+use\b[^\r\n;'"]*?\s/user:[^\s'",;)]+\s+)(?:"[^"]*"|'[^']*'|[^/\s*'",;)\r\n][^\s'",;)\r\n]*)`)
)

// Authorization headers, HTTP/Cookie headers, known prefix tokens, SQL key-value secret inserts, PEM private keys, and colon/JSON/YAML secrets.
var (
	authHeaderPattern       = regexp.MustCompile(`(?i)(\bAuthorization\s*:\s*(?:Bearer|Basic|Token|ApiKey)\s+)([^\s'";,\r\n}]+)`)
	jsonAuthHeaderPattern   = regexp.MustCompile(`(?i)("Authorization"\s*:\s*"(?:Bearer|Basic|Token|ApiKey)\s+)([^"]+)(")`)
	httpSecretHeaderPattern = regexp.MustCompile(`(?i)(\b(?:X-Api-Key|Api-Key|X-Auth-Token|X-Access-Token|X-Secret-Key|X-API-Secret)\s*:\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s'";,\r\n}]+)`)
	cookieHeaderLinePattern = regexp.MustCompile(`(?i)\b(?:Set-)?Cookie\s*:\s*[^\r\n'"]+`)
	knownSecretTokenPattern = regexp.MustCompile(`(^|[^A-Za-z0-9_-])(?:sk-[A-Za-z0-9_-]{10,}|gh[pousr]_[A-Za-z0-9]{12,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|(?:AKIA|ASIA)[0-9A-Z]{16}\b|eyJ[A-Za-z0-9_-]{6,}\.eyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,})`)
	pemPrivateKeyPattern    = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	sqlSecretPairPattern    = regexp.MustCompile(`(?i)([Nn]?'(?:[A-Za-z0-9_.:/-]*[_./:-])?(?:password|passwd|passphrase|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|contrase[ñÑn]a|clave)'\s*,\s*)([NnEe]?)'(?:''|[^'])*'`)
	kvAPIKeyColonPattern    = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?(?:api_?key|secret_?key|private_?key|account_?key|passphrase))(\s*:\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s=#;'"\r\n][^\s;'"\r\n]*)`)
	jsonSecretPattern       = regexp.MustCompile(`(?i)("([^"]*(?:password|passwd|passphrase|pwd|secret[-_]?key|secret|token|api[-_]?key|access[-_]?key|account[-_]?key|private[-_]?key)[^"]*)"\s*:\s*)"([^"]*)"`)
	yamlSecretPattern       = regexp.MustCompile(`(?im)^([ \t-]*(?:[A-Za-z0-9_]*_)?(?:password|passwd|passphrase|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key)[ \t]*:[ \t]*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s=#\r\n][^\s#\r\n]*)`)
)

// SanitizeSecrets masks password=..., pwd=..., secret=..., token=..., SQL PASSWORD/IDENTIFIED BY/SET PASSWORD/DECLARE/INSERT/UPDATE
// clauses, URI userinfo credentials, JSON/YAML secrets, Authorization/Cookie/X-Api-Key headers, known secret token prefixes,
// CLI password flags, key-value SQL secret inserts, PEM private keys, and positional OPENROWSET/sp_addlinkedsrvlogin/sp_addlogin/sp_password credentials.
func SanitizeSecrets(input string) string {
	if input == "" {
		return ""
	}
	input = pemPrivateKeyPattern.ReplaceAllString(input, redactedValue)
	input = openRowsetPositionalPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spAddLinkedSrvLoginPosPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spAddLoginPosPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spPasswordFirstArgPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'${3}")
	input = spPasswordSecondArgPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spPasswordNamedArgPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = spPasswordNamedArgPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = declareSecretSinglePattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = declareSecretDoublePattern.ReplaceAllString(input, `${1}"`+redactedValue+`"`)
	input = setPasswordSinglePattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = setPasswordDoublePattern.ReplaceAllString(input, `${1}"`+redactedValue+`"`)
	input = identifiedAuthFuncPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = sanitizeCryptoFuncCalls(input)
	input = sanitizeInsertSecretColumns(input)
	input = sanitizeInsertSelectSecretColumns(input)
	input = sanitizeUpdateSecretKV(input)
	input = cliSQLCmdPasswordPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = cliMySQLPasswordPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = cliCurlUserPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = netUseAfterSharePattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = netUseAfterUserPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = authHeaderPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = jsonAuthHeaderPattern.ReplaceAllString(input, "${1}"+redactedValue+"${3}")
	input = httpSecretHeaderPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = cookieHeaderLinePattern.ReplaceAllStringFunc(input, sanitizeCookieHeader)
	input = knownSecretTokenPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = sqlSecretPairPattern.ReplaceAllString(input, "${1}${2}'"+redactedValue+"'")
	input = uriUserinfoPattern.ReplaceAllString(input, "${1}"+redactedValue+"${2}")
	input = jsonSecretPattern.ReplaceAllString(input, `${1}"`+redactedValue+`"`)
	input = yamlSecretPattern.ReplaceAllString(input, "${1}"+redactedValue)
	input = kvAPIKeyColonPattern.ReplaceAllString(input, "${1}${2}${3}"+redactedValue)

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
		if sub[8] >= 0 {
			valStart = pos + sub[8]
		}
		b.WriteString(input[pos:valStart])

		// Determine if this match is a key=value / key:=value assignment and inspect its key sensitivity.
		var valEnd int
		var wrapped string
		if sub[4] >= 0 && sub[5] >= 0 {
			keyName := input[pos+sub[4] : pos+sub[5]]
			op := ""
			if sub[6] >= 0 && sub[7] >= 0 {
				op = input[pos+sub[6] : pos+sub[7]]
			}
			var prevChar byte
			if sub[2] >= 0 && sub[3] > sub[2] {
				prevChar = input[pos+sub[2]]
			}
			if isStrictLiteralSecretKey(keyName) {
				valEnd, wrapped = consumeSecretValueStrictLiteral(input, valStart, prevChar, op)
			} else {
				valEnd, wrapped = consumeSecretValueWithContext(input, valStart, prevChar, op)
			}
		} else {
			valEnd, wrapped = consumeSecretValue(input, valStart)
		}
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

func isStrictLiteralSecretKey(rawKey string) bool {
	k := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(rawKey), "@"))
	for _, base := range []string{"token", "sig", "secret_key", "secretkey", "api_key", "apikey", "clave", "password_hash", "passwordhash", "passwd_hash", "passwdhash", "pwd_hash", "pwdhash"} {
		if k == base || strings.HasSuffix(k, "_"+base) {
			return true
		}
	}
	return false
}

func isDottedSQLIdentifier(token string) bool {
	dot := strings.IndexByte(token, '.')
	if dot <= 0 || dot >= len(token)-1 {
		return false
	}
	parts := strings.Split(token, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || !isIdentStartTokenByte(p[0]) {
			return false
		}
		for i := 1; i < len(p); i++ {
			if !isPlainIdentByte(p[i]) {
				return false
			}
		}
	}
	return true
}

func isPlainSQLIdentifier(token string) bool {
	if token == "" || !isIdentStartTokenByte(token[0]) {
		return false
	}
	for i := 1; i < len(token); i++ {
		if !isPlainIdentByte(token[i]) {
			return false
		}
	}
	return true
}

func isPlainIdentByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func consumeBareTokenEnd(s string, start int) int {
	i := start
	for i < len(s) {
		ch := s[i]
		if ch == ';' || ch == '\'' || ch == '"' || ch == '(' || ch == ')' || ch == ',' ||
			ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			break
		}
		i++
	}
	return i
}

func findFuncOpenParen(s string, end int) int {
	k := end
	for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
		k++
	}
	if k < len(s) && s[k] == '(' {
		return k
	}
	return -1
}

// consumeSecretValueStrictLiteral redacts token/sig/secret_key/api_key/clave/password_hash assignments only when
// the RHS is a literal (quoted or numeric), a URL query param (?key=val / &key=val), or a non-identifier
// secret token; SQL column/variable identifiers and function calls (except CONCAT/CONCAT_WS) stay intact.
func consumeSecretValueStrictLiteral(s string, start int, prevChar byte, op string) (int, string) {
	if start >= len(s) {
		return start, ""
	}
	// Quoted or dollar-quoted or braced literals are always redacted.
	if (start+1 < len(s) && (s[start] == 'N' || s[start] == 'n' || s[start] == 'E' || s[start] == 'e') && s[start+1] == '\'') ||
		s[start] == '\'' || s[start] == '"' || s[start] == '{' {
		return consumeSecretValue(s, start)
	}
	if s[start] == '$' {
		if _, ok := parseDollarTag(s[start:]); ok {
			return consumeSecretValue(s, start)
		}
	}
	end := consumeBareTokenEnd(s, start)
	tok := s[start:end]
	if tok == "" {
		return start, ""
	}
	// Function calls (e.g., NEWID(), HASHBYTES(...), dbo.fn_key(@id)): preserve unless CONCAT/CONCAT_WS.
	if isIdentStartTokenByte(tok[0]) {
		if openIdx := findFuncOpenParen(s, end); openIdx >= 0 {
			if strings.EqualFold(tok, "CONCAT") || strings.EqualFold(tok, "CONCAT_WS") {
				closeIdx, rewritten := sanitizeSecretConcatCall(s, openIdx)
				return closeIdx, s[start:openIdx] + rewritten
			}
			return end, tok
		}
	}
	// Numeric literal (e.g., sig = 998877, token = 12345).
	if tok[0] >= '0' && tok[0] <= '9' {
		return end, redactedValue
	}
	// URL query param (?key=val / &key=val), connection-string entry (;key=val), embedded quoted
	// string ('key=val' / "key=val"), or standalone key=val with bare '=' and non-dotted value.
	if (prevChar == 0 || prevChar == '?' || prevChar == '&' || prevChar == ';' || prevChar == '\'' || prevChar == '"') &&
		op == "=" && !isDottedSQLIdentifier(tok) && tok[0] != '@' && tok[0] != '[' && tok[0] != '`' {
		return end, redactedValue
	}
	// Never redact SQL variables, bracketed/backticked identifiers, or plain/dotted SQL identifiers.
	if tok[0] == '@' || tok[0] == '[' || tok[0] == '`' || isPlainSQLIdentifier(tok) || isDottedSQLIdentifier(tok) {
		return end, tok
	}
	// Unquoted value containing non-identifier secret punctuation (e.g. base64/URL-encoded % + / - = !).
	return end, redactedValue
}

func consumeSecretValueWithContext(s string, start int, prevChar byte, op string) (int, string) {
	if start < len(s) && isIdentStartTokenByte(s[start]) {
		end := consumeBareTokenEnd(s, start)
		tok := s[start:end]
		if openIdx := findFuncOpenParen(s, end); openIdx >= 0 {
			if strings.EqualFold(tok, "CONCAT") || strings.EqualFold(tok, "CONCAT_WS") {
				closeIdx, rewritten := sanitizeSecretConcatCall(s, openIdx)
				return closeIdx, s[start:openIdx] + rewritten
			}
			return end, tok
		}
		// Preserve SQL column/identifier comparisons (e.g. ON a.password = b.password or SET password = new_hash),
		// never treating N'/n'/E'/e' string-literal prefixes as bare identifiers.
		isQuotedPrefix := (end == start+1) && end < len(s) && s[end] == '\'' &&
			(tok == "N" || tok == "n" || tok == "E" || tok == "e")
		if !isQuotedPrefix && (prevChar == '.' || strings.ContainsAny(op, " \t")) &&
			(isPlainSQLIdentifier(tok) || isDottedSQLIdentifier(tok)) {
			return end, tok
		}
	}
	return consumeSecretValue(s, start)
}

func isSensitiveColumnName(raw string) bool {
	clean := strings.TrimSpace(raw)
	clean = strings.Trim(clean, "[]`\"")
	clean = strings.ToLower(strings.TrimSpace(clean))
	if clean == "" {
		return false
	}
	for _, suf := range []string{"password", "passwd", "passphrase", "password_hash", "passwordhash", "passwd_hash", "passwdhash", "pwd_hash", "pwdhash"} {
		if strings.HasSuffix(clean, suf) {
			return true
		}
	}
	for _, base := range []string{"pwd", "pass", "secret", "secret_key", "secretkey", "api_key", "apikey", "access_key", "accesskey", "account_key", "accountkey", "private_key", "privatekey", "token", "contraseña", "contrasena", "clave"} {
		if clean == base || strings.HasSuffix(clean, "_"+base) {
			return true
		}
	}
	return false
}

func isGenericValueColumnName(raw string) bool {
	clean := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "[]`\""))
	switch clean {
	case "value", "val", "valor", "setting_value", "config_value", "param_value", "prop_value", "secret_value", "data", "content", "contenido", "text", "texto":
		return true
	}
	return isSensitiveColumnName(clean)
}

func findBalancedParenEnd(s string, openIdx int) int {
	if openIdx < 0 || openIdx >= len(s) || s[openIdx] != '(' {
		return -1
	}
	depth := 0
	pos := openIdx
	for pos < len(s) {
		ch := s[pos]
		if ch == '\'' {
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == '\'' {
					if pos+1 < len(s) && s[pos+1] == '\'' {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '"' {
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == '"' {
					if pos+1 < len(s) && s[pos+1] == '"' {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '$' {
			if tag, ok := parseDollarTag(s[pos:]); ok {
				body := pos + len(tag)
				if endIdx := strings.Index(s[body:], tag); endIdx >= 0 {
					pos = body + endIdx + len(tag)
					continue
				}
				return len(s)
			}
		}
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				return pos + 1
			}
		}
		pos++
	}
	return -1
}

func splitTopLevelCSV(s string) [][2]int {
	var spans [][2]int
	start := 0
	depth := 0
	pos := 0
	for pos < len(s) {
		ch := s[pos]
		if ch == '\'' || ch == '"' {
			q := ch
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == q {
					if pos+1 < len(s) && s[pos+1] == q {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '(' {
			depth++
		} else if ch == ')' && depth > 0 {
			depth--
		} else if ch == ',' && depth == 0 {
			spans = append(spans, [2]int{start, pos})
			start = pos + 1
		}
		pos++
	}
	spans = append(spans, [2]int{start, len(s)})
	return spans
}

func redactSecretExpr(raw string) string {
	lead := 0
	for lead < len(raw) && (raw[lead] == ' ' || raw[lead] == '\t' || raw[lead] == '\r' || raw[lead] == '\n') {
		lead++
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	trail := len(raw) - lead - len(trimmed)
	prefix := raw[:lead]
	suffix := ""
	if trail > 0 {
		suffix = raw[len(raw)-trail:]
	}
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		if len(trimmed) == 2 {
			return raw // keep empty literal ''
		}
		return prefix + "'" + redactedValue + "'" + suffix
	}
	if len(trimmed) >= 3 && (trimmed[0] == 'N' || trimmed[0] == 'n' || trimmed[0] == 'E' || trimmed[0] == 'e') && trimmed[1] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		if len(trimmed) == 3 {
			return raw
		}
		return prefix + trimmed[:1] + "'" + redactedValue + "'" + suffix
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		if len(trimmed) == 2 {
			return raw
		}
		return prefix + `"` + redactedValue + `"` + suffix
	}
	if trimmed[0] == '$' {
		if tag, ok := parseDollarTag(trimmed); ok && len(trimmed) >= 2*len(tag) && strings.HasSuffix(trimmed, tag) {
			if len(trimmed) == 2*len(tag) {
				return raw
			}
			return prefix + tag + redactedValue + tag + suffix
		}
	}
	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, "CONCAT(") || strings.HasPrefix(upper, "CONCAT_WS(") ||
		strings.HasPrefix(upper, "CONCAT ") || strings.HasPrefix(upper, "CONCAT_WS ") {
		if openRel := strings.IndexByte(trimmed, '('); openRel >= 0 {
			if closeRel, rewritten := sanitizeSecretConcatCall(trimmed, openRel); closeRel == len(trimmed) {
				return prefix + trimmed[:openRel] + rewritten + suffix
			}
		}
	}
	return raw
}

// sanitizeSecretConcatCall redacts non-empty string literal arguments inside CONCAT(...) / CONCAT_WS(...).
func sanitizeSecretConcatCall(s string, openIdx int) (int, string) {
	endIdx := findBalancedParenEnd(s, openIdx)
	if endIdx < 0 {
		return openIdx + 1, s[openIdx : openIdx+1]
	}
	inner := s[openIdx+1 : endIdx-1]
	spans := splitTopLevelCSV(inner)
	var b strings.Builder
	b.WriteByte('(')
	for i, sp := range spans {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(redactSecretExpr(inner[sp[0]:sp[1]]))
	}
	b.WriteByte(')')
	return endIdx, b.String()
}

// sanitizeCryptoFuncCalls redacts literal or CONCAT passphrase/key arguments in SQL crypto functions.
func sanitizeCryptoFuncCalls(input string) string {
	locs := cryptoFuncCallPattern.FindAllStringSubmatchIndex(input, -1)
	if len(locs) == 0 {
		return input
	}
	var b strings.Builder
	b.Grow(len(input))
	cursor := 0
	for _, loc := range locs {
		if loc[0] < cursor {
			continue
		}
		fnName := strings.ToLower(input[loc[2]:loc[3]])
		targetArgIdx := 1
		switch fnName {
		case "encryptbypassphrase", "decryptbypassphrase", "pwdencrypt", "pwdcompare":
			targetArgIdx = 0
		}
		openIdx := loc[1] - 1
		endIdx := findBalancedParenEnd(input, openIdx)
		if endIdx < 0 {
			continue
		}
		inner := input[openIdx+1 : endIdx-1]
		spans := splitTopLevelCSV(inner)
		if targetArgIdx >= len(spans) {
			continue
		}
		b.WriteString(input[cursor : openIdx+1])
		for i, sp := range spans {
			if i > 0 {
				b.WriteByte(',')
			}
			part := inner[sp[0]:sp[1]]
			if i == targetArgIdx {
				part = redactSecretExpr(part)
			}
			b.WriteString(part)
		}
		b.WriteByte(')')
		cursor = endIdx
	}
	b.WriteString(input[cursor:])
	return b.String()
}

var selectClauseEndKeywords = map[string]bool{
	"FROM": true, "WHERE": true, "UNION": true, "INTERSECT": true, "EXCEPT": true,
	"GROUP": true, "ORDER": true, "HAVING": true, "LIMIT": true, "INTO": true,
}

func findSelectListEnd(s string, start int) int {
	depth := 0
	pos := start
	for pos < len(s) {
		ch := s[pos]
		if ch == '\'' || ch == '"' {
			q := ch
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == q {
					if pos+1 < len(s) && s[pos+1] == q {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '(' {
			depth++
			pos++
			continue
		}
		if ch == ')' {
			if depth == 0 {
				return pos
			}
			depth--
			pos++
			continue
		}
		if ch == ';' && depth == 0 {
			return pos
		}
		if depth == 0 && isIdentStartTokenByte(ch) {
			prevOK := pos == start || !isPlainIdentByte(s[pos-1])
			if prevOK {
				j := pos
				for j < len(s) && isPlainIdentByte(s[j]) {
					j++
				}
				word := strings.ToUpper(s[pos:j])
				if selectClauseEndKeywords[word] {
					return pos
				}
				pos = j
				continue
			}
		}
		pos++
	}
	return len(s)
}

// sanitizeInsertSelectSecretColumns redacts string literals aligned with sensitive columns
// in INSERT INTO tbl (col1, [password]) SELECT 'a', 'secret' statements.
func sanitizeInsertSelectSecretColumns(input string) string {
	locs := insertSelectHeadPattern.FindAllStringSubmatchIndex(input, -1)
	if len(locs) == 0 {
		return input
	}
	var b strings.Builder
	b.Grow(len(input))
	cursor := 0
	for _, loc := range locs {
		if loc[0] < cursor {
			continue
		}
		cols := strings.Split(input[loc[2]:loc[3]], ",")
		sensIdx := make(map[int]bool)
		for idx, col := range cols {
			if isSensitiveColumnName(col) {
				sensIdx[idx] = true
			}
		}
		if len(sensIdx) == 0 {
			continue
		}
		selStart := loc[1]
		selEnd := findSelectListEnd(input, selStart)
		selRaw := input[selStart:selEnd]
		spans := splitTopLevelCSV(selRaw)
		b.WriteString(input[cursor:selStart])
		for i, sp := range spans {
			if i > 0 {
				b.WriteByte(',')
			}
			expr := selRaw[sp[0]:sp[1]]
			if sensIdx[i] {
				expr = redactSecretExpr(expr)
			}
			b.WriteString(expr)
		}
		cursor = selEnd
	}
	b.WriteString(input[cursor:])
	return b.String()
}

// sanitizeUpdateSecretKV redacts only generic value/secret columns inside UPDATE ... SET ... WHERE <key> = '<secret_name>'.
func sanitizeUpdateSecretKV(input string) string {
	locs := updateSecretKVStmtPattern.FindAllStringSubmatchIndex(input, -1)
	if len(locs) == 0 {
		return input
	}
	var b strings.Builder
	b.Grow(len(input))
	cursor := 0
	for _, loc := range locs {
		if loc[0] < cursor {
			continue
		}
		setStart, setEnd := loc[2], loc[3]
		whereRaw := input[loc[4]:loc[5]]
		if !updateWhereKeyNamePattern.MatchString(whereRaw) {
			continue
		}
		setRaw := input[setStart:setEnd]
		spans := splitTopLevelCSV(setRaw)
		b.WriteString(input[cursor:setStart])
		for i, sp := range spans {
			if i > 0 {
				b.WriteByte(',')
			}
			assign := setRaw[sp[0]:sp[1]]
			eqIdx := strings.IndexByte(assign, '=')
			if eqIdx > 0 {
				lhs := assign[:eqIdx]
				colName := lhs
				if dot := strings.LastIndexByte(colName, '.'); dot >= 0 {
					colName = colName[dot+1:]
				}
				if isGenericValueColumnName(colName) {
					assign = lhs + "=" + redactSecretExpr(assign[eqIdx+1:])
				}
			}
			b.WriteString(assign)
		}
		cursor = setEnd
	}
	b.WriteString(input[cursor:])
	return b.String()
}

// sanitizeInsertSecretColumns redacts string literal values aligned with sensitive column names
// in INSERT INTO tbl (col1, password, ...) VALUES ('a', 'secret', ...) statements.
func sanitizeInsertSecretColumns(input string) string {
	locs := insertSecretHeadPattern.FindAllStringSubmatchIndex(input, -1)
	if len(locs) == 0 {
		return input
	}
	var b strings.Builder
	b.Grow(len(input))
	cursor := 0

	for _, loc := range locs {
		if loc[0] < cursor {
			continue
		}
		colsRaw := input[loc[2]:loc[3]]
		cols := strings.Split(colsRaw, ",")
		sensIdx := make(map[int]bool)
		for idx, col := range cols {
			if isSensitiveColumnName(col) {
				sensIdx[idx] = true
			}
		}
		if len(sensIdx) == 0 {
			continue
		}

		// Write everything up to the opening '(' of the first VALUES tuple.
		tupleStart := loc[1] - 1
		b.WriteString(input[cursor:tupleStart])
		pos := tupleStart

		for pos < len(input) && input[pos] == '(' {
			endTuple, rewritten := sanitizeValuesTuple(input, pos, sensIdx)
			b.WriteString(rewritten)
			pos = endTuple
			// Handle additional comma-separated tuples: VALUES (...), (...)
			scan := pos
			for scan < len(input) && (input[scan] == ' ' || input[scan] == '\t' || input[scan] == '\r' || input[scan] == '\n') {
				scan++
			}
			if scan < len(input) && input[scan] == ',' {
				scan++
				for scan < len(input) && (input[scan] == ' ' || input[scan] == '\t' || input[scan] == '\r' || input[scan] == '\n') {
					scan++
				}
				if scan < len(input) && input[scan] == '(' {
					b.WriteString(input[pos:scan])
					pos = scan
					continue
				}
			}
			break
		}
		cursor = pos
	}
	b.WriteString(input[cursor:])
	return b.String()
}

func sanitizeValuesTuple(s string, openIdx int, sensIdx map[int]bool) (int, string) {
	var out strings.Builder
	out.WriteByte('(')
	pos := openIdx + 1
	fieldIdx := 0
	depth := 0
	fieldStart := pos

	flushField := func(end int) {
		rawField := s[fieldStart:end]
		if !sensIdx[fieldIdx] {
			out.WriteString(rawField)
			return
		}
		lead := 0
		for lead < len(rawField) && (rawField[lead] == ' ' || rawField[lead] == '\t' || rawField[lead] == '\r' || rawField[lead] == '\n') {
			lead++
		}
		trimmed := strings.TrimSpace(rawField)
		if trimmed == "" {
			out.WriteString(rawField)
			return
		}
		trail := len(rawField) - lead - len(trimmed)
		prefix := rawField[:lead]
		suffix := ""
		if trail > 0 {
			suffix = rawField[len(rawField)-trail:]
		}
		if (len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'') ||
			(len(trimmed) >= 3 && (trimmed[0] == 'N' || trimmed[0] == 'n' || trimmed[0] == 'E' || trimmed[0] == 'e') && trimmed[1] == '\'' && trimmed[len(trimmed)-1] == '\'') {
			qPrefix := ""
			if trimmed[0] != '\'' {
				qPrefix = trimmed[:1]
			}
			out.WriteString(prefix + qPrefix + "'" + redactedValue + "'" + suffix)
			return
		}
		if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
			out.WriteString(prefix + `"` + redactedValue + `"` + suffix)
			return
		}
		out.WriteString(rawField)
	}

	for pos < len(s) {
		ch := s[pos]
		if ch == '\'' {
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == '\'' {
					if pos+1 < len(s) && s[pos+1] == '\'' {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '"' {
			pos++
			for pos < len(s) {
				if s[pos] == '\\' && pos+1 < len(s) {
					pos += 2
					continue
				}
				if s[pos] == '"' {
					if pos+1 < len(s) && s[pos+1] == '"' {
						pos += 2
						continue
					}
					pos++
					break
				}
				pos++
			}
			continue
		}
		if ch == '(' {
			depth++
			pos++
			continue
		}
		if ch == ')' {
			if depth == 0 {
				flushField(pos)
				out.WriteByte(')')
				return pos + 1, out.String()
			}
			depth--
			pos++
			continue
		}
		if ch == ',' && depth == 0 {
			flushField(pos)
			out.WriteByte(',')
			fieldIdx++
			pos++
			fieldStart = pos
			continue
		}
		pos++
	}
	flushField(pos)
	return pos, out.String()
}

var cookieAttrPreserve = map[string]bool{
	"path": true, "domain": true, "expires": true, "max-age": true, "samesite": true, "priority": true,
}

func sanitizeCookieHeader(line string) string {
	colon := strings.IndexByte(line, ':')
	if colon < 0 {
		return line
	}
	header := line[:colon+1]
	rest := line[colon+1:]
	parts := strings.Split(rest, ";")
	for i, part := range parts {
		eq := strings.IndexByte(part, '=')
		if eq < 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(part[:eq]))
		if cookieAttrPreserve[name] {
			continue
		}
		parts[i] = part[:eq+1] + redactedValue
	}
	return header + strings.Join(parts, ";")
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
	// G22: handle SQL-escaped inner single quotes (e.g. dblink_connect('... password=''secret'' ...')).
	if start+2 < len(s) && s[start+1] == '\'' {
		next := s[start+2]
		if next != '\'' && next != ',' && next != ';' && next != ')' &&
			next != ' ' && next != '\t' && next != '\r' && next != '\n' {
			i := start + 2
			for i+1 < len(s) {
				if s[i] == '\r' || s[i] == '\n' {
					break
				}
				if s[i] == '\'' && s[i+1] == '\'' {
					return i + 2, "''" + redactedValue + "''"
				}
				i++
			}
		}
	}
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
