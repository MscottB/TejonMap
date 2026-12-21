package analyzer

import (
	"regexp"
	"strings"

	"tejonmap/internal/storage"
)

var (
	stmtBoundaryKeywords = map[string]bool{
		"SELECT":   true,
		"WITH":     true,
		"UPDATE":   true,
		"INSERT":   true,
		"REPLACE":  true,
		"DELETE":   true,
		"MERGE":    true,
		"EXEC":     true,
		"EXECUTE":  true,
		"IF":       true,
		"DECLARE":  true,
		"CREATE":   true,
		"ALTER":    true,
		"DROP":     true,
		"TRUNCATE": true,
		"RETURN":   true,
		"CALL":     true,
		"PERFORM":  true,
		"COPY":     true,
		"LOAD":     true,
		"SET":      true,
	}

	dmlNoSplitPrevWords = map[string]bool{
		"ON": true, "FOR": true, "DO": true, "AFTER": true, "BEFORE": true,
		"INSTEAD": true, "OF": true, "OR": true, "AND": true,
		"GRANT": true, "REVOKE": true, "DENY": true, "TO": true,
	}

	selectContinuePrevWords = map[string]bool{
		"UNION": true, "ALL": true, "INTERSECT": true, "EXCEPT": true,
		"AS": true, "FOR": true, "RETURN": true, "RETURNS": true, "INTO": true,
	}

	genericColumnNames = map[string]bool{
		"id": true, "codigo": true, "code": true, "clave": true, "key": true,
		"estado": true, "status": true, "activo": true, "active": true,
		"nombre": true, "name": true, "tipo": true, "type": true,
		"fecha": true, "date": true, "orden": true, "version": true,
		"descripcion": true, "description": true, "valor": true, "value": true,
		"nro": true, "num": true, "numero": true, "number": true,
	}
)

// IsGenericColumnName reports whether colName is a generic key/attribute name
// (such as id, codigo, status, estado) that should carry low pk-match confidence.
func IsGenericColumnName(colName string) bool {
	low := strings.ToLower(unquoteIdent(strings.TrimSpace(colName)))
	return genericColumnNames[low]
}

// splitSQLStatements splits comment-stripped SQL into individual statements on ';',
// standalone GO batch separators, and top-level statement-starting keywords at depth 0
// so reused table aliases never bleed across statements.
func splitSQLStatements(cleaned string) []string {
	s := strings.ToValidUTF8(cleaned, "")
	n := len(s)
	if n == 0 {
		return nil
	}
	var out []string
	flush := func(start, end int) {
		if end > start {
			if part := strings.TrimSpace(s[start:end]); part != "" {
				out = append(out, part)
			}
		}
	}

	stmtStart := 0
	stmtLead := ""
	seenSetInUpdate := false
	seenFromOrWhereInUpdate := false
	prevWord := ""
	prevNonSpace := byte(0)
	depth := 0
	atLineStart := true

	for i := 0; i < n; {
		ch := s[i]

		if ch == '\n' {
			atLineStart = true
			i++
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' {
			i++
			continue
		}
		if ch == '\'' {
			i = skipSingleQuoted(s, i)
			prevWord = ""
			prevNonSpace = '\''
			atLineStart = false
			continue
		}
		if ch == '$' {
			if tag, ok := matchDollarTag(s[i:]); ok {
				if endIdx := strings.Index(s[i+len(tag):], tag); endIdx >= 0 {
					i = i + len(tag) + endIdx + len(tag)
					prevWord = ""
					prevNonSpace = '$'
					atLineStart = false
					continue
				}
			}
		}
		if ch == '[' {
			i = skipBracketed(s, i)
			prevWord = ""
			prevNonSpace = ']'
			atLineStart = false
			continue
		}
		if ch == '"' {
			i = skipDoubleQuoted(s, i)
			prevWord = ""
			prevNonSpace = '"'
			atLineStart = false
			continue
		}
		if ch == '`' {
			i = skipBackticked(s, i)
			prevWord = ""
			prevNonSpace = '`'
			atLineStart = false
			continue
		}
		if ch == '(' {
			depth++
			prevNonSpace = '('
			prevWord = ""
			atLineStart = false
			i++
			continue
		}
		if ch == ')' {
			if depth > 0 {
				depth--
			}
			prevNonSpace = ')'
			prevWord = ""
			atLineStart = false
			i++
			continue
		}
		if ch == ';' && depth == 0 {
			flush(stmtStart, i)
			stmtStart = i + 1
			stmtLead = ""
			seenSetInUpdate = false
			seenFromOrWhereInUpdate = false
			prevWord = ""
			prevNonSpace = ';'
			atLineStart = false
			i++
			continue
		}

		if isIdentStartByte(ch) {
			wStart := i
			i++
			for i < n && isIdentByte(s[i]) {
				i++
			}
			word := strings.ToUpper(s[wStart:i])

			// Standalone batch separator "GO" on its own line at depth 0.
			if depth == 0 && word == "GO" && atLineStart && isRestOfLineBlank(s, i) {
				flush(stmtStart, wStart)
				stmtStart = i
				stmtLead = ""
				seenSetInUpdate = false
				seenFromOrWhereInUpdate = false
				prevWord = ""
				prevNonSpace = 0
				continue
			}

			atLineStart = false
			if depth == 0 && stmtLead != "" && shouldSplitOnKeyword(word, stmtLead, prevWord, prevNonSpace, seenSetInUpdate, seenFromOrWhereInUpdate, s[i:]) {
				flush(stmtStart, wStart)
				stmtStart = wStart
				stmtLead = word
				seenSetInUpdate = false
				seenFromOrWhereInUpdate = false
				prevWord = word
				prevNonSpace = 'A'
				continue
			}

			if stmtLead == "" && depth == 0 {
				stmtLead = word
			} else if depth == 0 && (stmtLead == "UPDATE" || stmtLead == "MERGE") {
				if word == "SET" {
					seenSetInUpdate = true
				} else if word == "FROM" || word == "WHERE" {
					seenFromOrWhereInUpdate = true
				}
			}
			prevWord = word
			prevNonSpace = 'A'
			continue
		}

		prevNonSpace = ch
		prevWord = ""
		atLineStart = false
		i++
	}
	flush(stmtStart, n)
	return out
}

func isRestOfLineBlank(s string, pos int) bool {
	for pos < len(s) {
		ch := s[pos]
		if ch == '\n' || ch == '\r' {
			return true
		}
		if ch != ' ' && ch != '\t' && ch != ';' {
			return false
		}
		pos++
	}
	return true
}

func nextNonSpaceByte(s string) byte {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' {
			return s[i]
		}
	}
	return 0
}

func shouldSplitOnKeyword(word, stmtLead, prevWord string, prevNonSpace byte, seenSet, seenFromOrWhere bool, after string) bool {
	if !stmtBoundaryKeywords[word] || prevNonSpace == '.' || prevNonSpace == ',' || prevNonSpace == '(' || prevNonSpace == '=' {
		return false
	}
	if word == "WITH" {
		// SQL Server table hint WITH (NOLOCK) is NOT a CTE statement start.
		if nextNonSpaceByte(after) == '(' {
			return false
		}
		return true
	}
	if word == "SET" {
		if stmtLead == "UPDATE" || stmtLead == "MERGE" {
			return seenSet || seenFromOrWhere
		}
		if stmtLead == "INSERT" || stmtLead == "REPLACE" {
			return false
		}
		return true
	}
	if word == "SELECT" {
		if stmtLead == "INSERT" || stmtLead == "REPLACE" || stmtLead == "WITH" || stmtLead == "CREATE" || stmtLead == "ALTER" || stmtLead == "DECLARE" || stmtLead == "COPY" {
			return false
		}
		return !selectContinuePrevWords[prevWord]
	}
	if word == "EXEC" || word == "EXECUTE" {
		return stmtLead != "CREATE" && prevWord != "FUNCTION" && prevWord != "PROCEDURE"
	}
	if word == "IF" {
		return prevWord != "DROP" && prevWord != "CREATE" && prevWord != "ALTER" && prevWord != "END"
	}
	if dmlNoSplitPrevWords[prevWord] {
		return false
	}
	if stmtLead == "GRANT" || stmtLead == "REVOKE" || stmtLead == "DENY" {
		return false
	}
	if stmtLead == "CREATE" && (word == "TABLE" || word == "VIEW" || word == "TRIGGER" || word == "PROCEDURE") {
		return false
	}
	if stmtLead == "INSERT" || stmtLead == "REPLACE" {
		if word == "UPDATE" && (prevWord == "DUPLICATE" || prevWord == "DO") {
			return false
		}
	}
	if stmtLead == "ALTER" || stmtLead == "DROP" {
		return false
	}
	return true
}

// extractCTENames extracts CTE names declared at the start of a single SQL statement
// (`WITH [RECURSIVE] cte1 [(cols)] AS (...), cte2 AS (...)`).
func extractCTENames(stmt string) (lower map[string]bool, exact map[string]bool) {
	s := strings.TrimSpace(stmt)
	if len(s) < 5 || !strings.EqualFold(s[:4], "WITH") || isIdentByte(s[4]) {
		return nil, nil
	}
	i := 4
	n := len(s)
	skipWS := func() {
		for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
	}
	readIdent := func() (string, bool) {
		skipWS()
		if i >= n {
			return "", false
		}
		switch s[i] {
		case '"', '`', '[':
			start := i
			if s[i] == '"' {
				i = skipDoubleQuoted(s, i)
			} else if s[i] == '`' {
				i = skipBackticked(s, i)
			} else {
				i = skipBracketed(s, i)
			}
			return unquoteIdent(s[start:i]), true
		default:
			if !isIdentStartByte(s[i]) {
				return "", false
			}
			start := i
			for i < n && isIdentByte(s[i]) {
				i++
			}
			return s[start:i], true
		}
	}

	// Optional RECURSIVE keyword.
	saved := i
	if tok, ok := readIdent(); ok && strings.EqualFold(tok, "RECURSIVE") {
		// consumed
	} else {
		i = saved
	}

	for {
		name, ok := readIdent()
		if !ok || name == "" {
			break
		}
		skipWS()
		// Optional column list `(c1, c2)`.
		if i < n && s[i] == '(' {
			end := findMatchingParen(s, i)
			if end < 0 {
				break
			}
			i = end + 1
		}
		asTok, ok := readIdent()
		if !ok || !strings.EqualFold(asTok, "AS") {
			break
		}
		skipWS()
		// Optional PostgreSQL NOT MATERIALIZED / MATERIALIZED.
		savedMat := i
		if mTok, okM := readIdent(); okM {
			if strings.EqualFold(mTok, "NOT") {
				if mTok2, okM2 := readIdent(); !okM2 || !strings.EqualFold(mTok2, "MATERIALIZED") {
					i = savedMat
				}
			} else if !strings.EqualFold(mTok, "MATERIALIZED") {
				i = savedMat
			}
		}
		skipWS()
		if i >= n || s[i] != '(' {
			break
		}
		endBody := findMatchingParen(s, i)
		if endBody < 0 {
			break
		}
		if lower == nil {
			lower = make(map[string]bool)
			exact = make(map[string]bool)
		}
		lower[strings.ToLower(name)] = true
		exact[name] = true
		i = endBody + 1
		skipWS()
		if i < n && s[i] == ',' {
			i++
			continue
		}
		break
	}
	return lower, exact
}

// buildTableMatchRegexForEngine builds a dialect-aware matcher for [schema.]table.
// For PostgreSQL, mixed/uppercase identifiers match only exact-case double-quoted names,
// while lowercase identifiers reject double-quoted mixed/uppercase spellings.
func buildTableMatchRegexForEngine(engine storage.EngineKind, schema, table string) *regexp.Regexp {
	if engine != storage.EnginePostgres {
		return buildTableMatchRegex(schema, table)
	}
	tPart := pgIdentRegexPart(table)
	if schema != "" {
		sPart := pgIdentRegexPart(schema)
		return regexp.MustCompile(`(?:^|[^A-Za-z0-9_#@.])` + sPart + `\s*\.\s*` + tPart + `(?:[^A-Za-z0-9_]|$)`)
	}
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9_#@])` + tPart + `(?:[^A-Za-z0-9_]|$)`)
}

func pgIdentRegexPart(ident string) string {
	q := regexp.QuoteMeta(ident)
	if ident != strings.ToLower(ident) {
		return `"` + q + `"`
	}
	return `(?:"` + q + `"|(?i:` + q + `))`
}

func buildBareUnqualifiedTableRegex(engine storage.EngineKind, table string) *regexp.Regexp {
	if engine == storage.EnginePostgres {
		return regexp.MustCompile(`(?:^|[^A-Za-z0-9_#@.])` + pgIdentRegexPart(table) + `(?:[^A-Za-z0-9_]|$)`)
	}
	qt := regexp.QuoteMeta(table)
	tablePart := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
	return regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_#@.])` + tablePart + `(?:[^A-Za-z0-9_]|$)`)
}

// matchesUnqualifiedTable reports whether re matches an identifier not preceded by '#', '@',
// or (when rejectDot is true) '.' even across whitespace such as `archive . Orders`.
func matchesUnqualifiedTable(re *regexp.Regexp, stmt string, rejectDot bool) bool {
	for _, loc := range re.FindAllStringIndex(stmt, -1) {
		pos := loc[0]
		if pos < len(stmt) && !isIdentStartByte(stmt[pos]) && stmt[pos] != '[' && stmt[pos] != '"' && stmt[pos] != '`' {
			// Skip the single leading non-ident boundary character captured by `(?:^|[^...])`.
			pos++
		}
		k := pos
		for k > 0 && (stmt[k-1] == ' ' || stmt[k-1] == '\t' || stmt[k-1] == '\r' || stmt[k-1] == '\n') {
			k--
		}
		if k > 0 && (stmt[k-1] == '#' || stmt[k-1] == '@' || (rejectDot && stmt[k-1] == '.')) {
			continue
		}
		return true
	}
	return false
}

// statementMatchesTable matches [schema.]table against a single statement while respecting
// PostgreSQL quoted-case semantics, CTE shadowing, temp tables (#), variables (@), and schema qualifiers.
func statementMatchesTable(engine storage.EngineKind, stmt, schema, table string, allowBareFallback bool, cteLower, cteExact map[string]bool) (*regexp.Regexp, string, bool) {
	if schema != "" {
		re := buildTableMatchRegexForEngine(engine, schema, table)
		if re.MatchString(stmt) {
			return re, schema, true
		}
		if !allowBareFallback {
			return nil, "", false
		}
	}
	// Bare reference must not resolve to a CTE declared in this statement.
	if engine == storage.EnginePostgres {
		if cteExact[table] || (table == strings.ToLower(table) && cteLower[table]) {
			return nil, "", false
		}
	} else if cteLower[strings.ToLower(table)] {
		return nil, "", false
	}
	if schema != "" {
		bareRe := buildBareUnqualifiedTableRegex(engine, table)
		if matchesUnqualifiedTable(bareRe, stmt, true) {
			return bareRe, "", true
		}
		return nil, "", false
	}
	re := buildTableMatchRegexForEngine(engine, "", table)
	if matchesUnqualifiedTable(re, stmt, false) {
		return re, "", true
	}
	return nil, "", false
}
