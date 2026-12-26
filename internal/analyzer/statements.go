package analyzer

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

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
	return splitSQLStatementsForEngine("", cleaned)
}

func isWithMainVerb(word string) bool {
	switch word {
	case "SELECT", "UPDATE", "DELETE", "INSERT", "MERGE", "REPLACE":
		return true
	default:
		return false
	}
}

func splitSQLStatementsForEngine(engine storage.EngineKind, cleaned string) []string {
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
	withMainVerb := ""
	seenSetInUpdate := false
	seenFromOrWhereInUpdate := false
	seenValuesInInsert := false
	prevWord := ""
	prevNonSpace := byte(0)
	depth := 0
	atLineStart := true

	resetStmt := func() {
		stmtLead = ""
		withMainVerb = ""
		seenSetInUpdate = false
		seenFromOrWhereInUpdate = false
		seenValuesInInsert = false
	}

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
			i = skipSingleQuotedForEngine(engine, s, i)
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
			resetStmt()
			prevWord = ""
			prevNonSpace = ';'
			atLineStart = false
			i++
			continue
		}

		if _, ok := isIdentStartAt(s, i); ok {
			wStart := i
			rawWord, wEnd := readIdentToken(s, i)
			i = wEnd
			word := strings.ToUpper(rawWord)

			// Standalone batch separator "GO" on its own line at depth 0.
			if depth == 0 && word == "GO" && atLineStart && isRestOfLineBlank(s, i) {
				flush(stmtStart, wStart)
				stmtStart = i
				resetStmt()
				prevWord = ""
				prevNonSpace = 0
				continue
			}

			atLineStart = false
			if depth == 0 && stmtLead != "" && shouldSplitOnKeyword(word, stmtLead, withMainVerb, prevWord, prevNonSpace, seenSetInUpdate, seenFromOrWhereInUpdate, seenValuesInInsert, s[i:]) {
				flush(stmtStart, wStart)
				stmtStart = wStart
				resetStmt()
				stmtLead = word
				prevWord = word
				prevNonSpace = 'A'
				continue
			}

			if stmtLead == "" && depth == 0 {
				stmtLead = word
			} else if depth == 0 {
				if stmtLead == "WITH" && withMainVerb == "" && prevNonSpace == ')' && isWithMainVerb(word) {
					withMainVerb = word
				}
				effectiveLead := stmtLead
				if effectiveLead == "WITH" && withMainVerb != "" {
					effectiveLead = withMainVerb
				}
				if effectiveLead == "UPDATE" || effectiveLead == "MERGE" {
					if word == "SET" {
						seenSetInUpdate = true
					} else if word == "FROM" || word == "WHERE" {
						seenFromOrWhereInUpdate = true
					}
				}
				if (effectiveLead == "INSERT" || effectiveLead == "REPLACE") && word == "VALUES" {
					seenValuesInInsert = true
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

func shouldSplitOnKeyword(word, stmtLead, withMainVerb, prevWord string, prevNonSpace byte, seenSet, seenFromOrWhere, seenValuesInInsert bool, after string) bool {
	if !stmtBoundaryKeywords[word] || prevNonSpace == '.' || prevNonSpace == ',' || prevNonSpace == '(' || prevNonSpace == '=' {
		return false
	}
	if word == "REPLACE" && nextNonSpaceByte(after) == '(' {
		return false
	}
	effectiveLead := stmtLead
	if effectiveLead == "WITH" && withMainVerb != "" {
		effectiveLead = withMainVerb
	}
	if stmtLead == "WITH" && withMainVerb == "" && prevNonSpace == ')' && isWithMainVerb(word) {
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
		if effectiveLead == "MERGE" {
			if prevWord == "UPDATE" {
				return false
			}
			return seenSet || seenFromOrWhere
		}
		if effectiveLead == "UPDATE" {
			return seenSet || seenFromOrWhere
		}
		if effectiveLead == "INSERT" || effectiveLead == "REPLACE" {
			return false
		}
		return true
	}
	if word == "SELECT" {
		if effectiveLead == "INSERT" || effectiveLead == "REPLACE" {
			return seenValuesInInsert && !selectContinuePrevWords[prevWord]
		}
		if effectiveLead == "CREATE" || effectiveLead == "ALTER" || effectiveLead == "DECLARE" || effectiveLead == "COPY" {
			return false
		}
		if stmtLead == "WITH" && withMainVerb == "" {
			return false
		}
		return !selectContinuePrevWords[prevWord]
	}
	if effectiveLead == "MERGE" && prevWord == "THEN" && (word == "UPDATE" || word == "INSERT" || word == "DELETE") {
		return false
	}
	if word == "EXEC" || word == "EXECUTE" {
		return effectiveLead != "CREATE" && prevWord != "FUNCTION" && prevWord != "PROCEDURE"
	}
	if word == "IF" {
		return prevWord != "DROP" && prevWord != "CREATE" && prevWord != "ALTER" && prevWord != "END"
	}
	if dmlNoSplitPrevWords[prevWord] && !(prevWord == "ON" && effectiveLead == "SET") {
		return false
	}
	if effectiveLead == "GRANT" || effectiveLead == "REVOKE" || effectiveLead == "DENY" {
		return false
	}
	if effectiveLead == "CREATE" && (word == "TABLE" || word == "VIEW" || word == "TRIGGER" || word == "PROCEDURE") {
		return false
	}
	if effectiveLead == "INSERT" || effectiveLead == "REPLACE" {
		if word == "UPDATE" && (prevWord == "DUPLICATE" || prevWord == "KEY" || prevWord == "DO") {
			return false
		}
	}
	if effectiveLead == "ALTER" || effectiveLead == "DROP" {
		return false
	}
	return true
}

type cteDef struct {
	rawName    string
	foldedName string
	body       string
}

// extractCTEDefinitions parses CTE headers and bodies at the start of a single SQL statement
// (`WITH [RECURSIVE] cte1 [(cols)] AS (...), cte2 AS (...) <mainStmt>`).
func extractCTEDefinitions(engine storage.EngineKind, stmt string) ([]cteDef, string) {
	s := strings.TrimSpace(stmt)
	if len(s) < 5 || !strings.EqualFold(s[:4], "WITH") {
		return nil, ""
	}
	if _, isId := isIdentAt(s, 4); isId {
		return nil, ""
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
			return s[start:i], true
		default:
			tok, end := readIdentToken(s, i)
			if tok == "" {
				return "", false
			}
			i = end
			return tok, true
		}
	}

	// Optional RECURSIVE keyword.
	saved := i
	if tok, ok := readIdent(); ok && strings.EqualFold(tok, "RECURSIVE") {
		// consumed
	} else {
		i = saved
	}

	var ctes []cteDef
	for {
		rawName, ok := readIdent()
		if !ok || rawName == "" {
			break
		}
		skipWS()
		// Optional column list `(c1, c2)`.
		if i < n && s[i] == '(' {
			end := findMatchingParenForEngine(engine, s, i)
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
		endBody := findMatchingParenForEngine(engine, s, i)
		if endBody < 0 {
			break
		}
		folded := strings.ToLower(unquoteIdent(rawName))
		if engine == storage.EnginePostgres {
			folded = pgFoldIdent(rawName)
		}
		ctes = append(ctes, cteDef{
			rawName:    rawName,
			foldedName: folded,
			body:       strings.TrimSpace(s[i+1 : endBody]),
		})
		i = endBody + 1
		skipWS()
		if i < n && s[i] == ',' {
			i++
			continue
		}
		break
	}
	return ctes, strings.TrimSpace(s[i:])
}

// extractCTENames extracts CTE names declared at the start of a single SQL statement.
func extractCTENames(stmt string) (lower map[string]bool, exact map[string]bool) {
	return extractCTENamesForEngine("", stmt)
}

func extractCTENamesForEngine(engine storage.EngineKind, stmt string) (lower map[string]bool, exact map[string]bool) {
	ctes, _ := extractCTEDefinitions(engine, stmt)
	if len(ctes) == 0 {
		return nil, nil
	}
	lower = make(map[string]bool, len(ctes))
	exact = make(map[string]bool, len(ctes))
	for _, c := range ctes {
		name := unquoteIdent(c.rawName)
		lower[strings.ToLower(name)] = true
		if engine == storage.EnginePostgres {
			exact[c.foldedName] = true
		} else {
			exact[name] = true
		}
	}
	return lower, exact
}

func readQualifiedRawIdent(s string, start int) (rawSchema, rawTable string, next int) {
	n := len(s)
	skipWS := func(i int) int {
		for i < n && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
			i++
		}
		return i
	}
	readOne := func(i int) (string, int) {
		i = skipWS(i)
		if i >= n {
			return "", i
		}
		switch s[i] {
		case '"':
			end := skipDoubleQuoted(s, i)
			return s[i:end], end
		case '`':
			end := skipBackticked(s, i)
			return s[i:end], end
		case '[':
			end := skipBracketed(s, i)
			return s[i:end], end
		default:
			tok, end := readIdentToken(s, i)
			return tok, end
		}
	}
	first, pos := readOne(start)
	if first == "" {
		return "", "", start
	}
	afterFirst := skipWS(pos)
	if afterFirst < n && s[afterFirst] == '.' {
		second, pos2 := readOne(afterFirst + 1)
		if second != "" {
			return first, second, pos2
		}
	}
	return "", first, pos
}

func extractCTEPrimaryFromTargets(engine storage.EngineKind, cteBody string) [][2]string {
	n := len(cteBody)
	depth := 0
	var out [][2]string
	for i := 0; i < n; {
		ch := cteBody[i]
		if ch == '\'' {
			i = skipSingleQuotedForEngine(engine, cteBody, i)
			continue
		}
		if ch == '"' {
			i = skipDoubleQuoted(cteBody, i)
			continue
		}
		if ch == '`' {
			i = skipBackticked(cteBody, i)
			continue
		}
		if ch == '[' {
			i = skipBracketed(cteBody, i)
			continue
		}
		if ch == '(' {
			depth++
			i++
			continue
		}
		if ch == ')' {
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if _, ok := isIdentStartAt(cteBody, i); ok {
			tok, end := readIdentToken(cteBody, i)
			if depth == 0 && strings.EqualFold(tok, "FROM") {
				j := end
				for j < n && (cteBody[j] == ' ' || cteBody[j] == '\t' || cteBody[j] == '\r' || cteBody[j] == '\n') {
					j++
				}
				if j < n && cteBody[j] != '(' {
					rs, rt, next := readQualifiedRawIdent(cteBody, j)
					if rt != "" && !strings.HasPrefix(rt, "#") && !strings.HasPrefix(rt, "@") {
						out = append(out, [2]string{rs, rt})
						i = next
						continue
					}
				}
			}
			i = end
			continue
		}
		i++
	}
	return out
}

func pgFoldIdent(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
	}
	return strings.ToLower(unquoteIdent(s))
}

func pgIdentMatchExpr(leftAllowQuote, leftNoQuote, ident, rightAllowQuote, rightNoQuote string) string {
	q := regexp.QuoteMeta(ident)
	if ident != strings.ToLower(ident) {
		return leftAllowQuote + `"` + q + `"` + rightAllowQuote
	}
	return `(?:` + leftAllowQuote + `"` + q + `"` + rightAllowQuote + `|` + leftNoQuote + `(?i:` + q + `)` + rightNoQuote + `)`
}

// buildTableMatchRegexForEngine builds a dialect-aware matcher for [schema.]table.
// For PostgreSQL, mixed/uppercase identifiers match only exact-case double-quoted names,
// while lowercase identifiers reject double-quoted mixed/uppercase spellings.
func buildTableMatchRegexForEngine(engine storage.EngineKind, schema, table string) *regexp.Regexp {
	if engine != storage.EnginePostgres {
		return buildTableMatchRegex(schema, table)
	}
	const (
		rightAllow = `(?:[^\p{L}\p{N}_]|$)`
		rightNoQ   = `(?:[^\p{L}\p{N}_"]|$)`
	)
	if schema != "" {
		const (
			leftAllow = `(?:^|[^\p{L}\p{N}_#@.])`
			leftNoQ   = `(?:^|[^\p{L}\p{N}_#@."])`
		)
		sPart := pgIdentMatchExpr(leftAllow, leftNoQ, schema, "", "")
		tPart := pgIdentMatchExpr("", "", table, rightAllow, rightNoQ)
		return regexp.MustCompile(sPart + `\s*\.\s*` + tPart)
	}
	const (
		leftAllow = `(?:^|[^\p{L}\p{N}_#@])`
		leftNoQ   = `(?:^|[^\p{L}\p{N}_#@"])`
	)
	return regexp.MustCompile(pgIdentMatchExpr(leftAllow, leftNoQ, table, rightAllow, rightNoQ))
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
		const (
			leftAllow  = `(?:^|[^\p{L}\p{N}_#@.])`
			leftNoQ    = `(?:^|[^\p{L}\p{N}_#@."])`
			rightAllow = `(?:[^\p{L}\p{N}_]|$)`
			rightNoQ   = `(?:[^\p{L}\p{N}_"]|$)`
		)
		return regexp.MustCompile(pgIdentMatchExpr(leftAllow, leftNoQ, table, rightAllow, rightNoQ))
	}
	qt := regexp.QuoteMeta(table)
	tablePart := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_#@.])` + tablePart + `(?:[^\p{L}\p{N}_]|$)`)
}

// matchesUnqualifiedTable reports whether re matches an identifier not preceded by '#', '@',
// or (when rejectDot is true) '.' even across whitespace such as `archive . Orders`.
func matchesUnqualifiedTable(re *regexp.Regexp, stmt string, rejectDot bool) bool {
	for _, loc := range re.FindAllStringIndex(stmt, -1) {
		pos := loc[0]
		if pos < len(stmt) {
			r, size := utf8.DecodeRuneInString(stmt[pos:])
			if !isIdentStartRune(r) && !unicode.IsDigit(r) && r != '[' && r != '"' && r != '`' {
				// Skip the single leading non-ident boundary rune captured by `(?:^|[^...])`.
				pos += size
			}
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
		if cteExact[table] {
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
