package analyzer

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// RoutineHit describes a stored procedure, function, or trigger referencing a target table/column.
type RoutineHit struct {
	RoutineID           string   `json:"routine_id"`
	SchemaName          string   `json:"schema_name"`
	RoutineName         string   `json:"routine_name"`
	RoutineType         string   `json:"routine_type"`
	AccessKind          string   `json:"access_kind"` // "WRITE" | "READ"
	HasConditionalLogic bool     `json:"has_conditional_logic"`
	Snippets            []string `json:"snippets"`
}

const identPart = "(?:`[^`]+`|\\[[^\\]]+\\]|\"[^\"]+\"|[0-9]+[A-Za-z_$][A-Za-z0-9_$]*|[A-Za-z_@#][A-Za-z0-9_@#$]*)"

var (
	fourPartRe   = regexp.MustCompile(`(` + identPart + `)\s*\.\s*(` + identPart + `)?\s*\.\s*(` + identPart + `)?\s*\.\s*(` + identPart + `)`)
	threePartRe  = regexp.MustCompile(`(` + identPart + `)\s*\.\s*(` + identPart + `)?\s*\.\s*(` + identPart + `)`)
	twoPartRe    = regexp.MustCompile(`(` + identPart + `)\s*\.\s*(` + identPart + `)`)
	callPrefixRe = regexp.MustCompile(`(?i)^(OPENQUERY|OPENROWSET|DBLINK(?:_EXEC|_CONNECT|_SEND_QUERY)?)\s*\(`)
	connKVServerRe = regexp.MustCompile(`(?i)(?:^|[;\s])(?:server|data\s+source|host|hostaddr)\s*=\s*([^;\s'"]+)`)
	connKVDBRe     = regexp.MustCompile(`(?i)(?:^|[;\s])(?:database|initial\s+catalog|dbname)\s*=\s*([^;\s'"]+)`)
	caseOrIfRe     = regexp.MustCompile(`(?i)\b(?:CASE\s+WHEN|IF)\b`)
)

// ParseCodeReferences strips SQL comments, ignores string literals outside external-query
// calls, and extracts 4part, 3part, openquery, openrowset, and dblink references.
func ParseCodeReferences(sourceDBID, sourceName, sourceType, sqlText string) []storage.CodeReferenceRecord {
	return ParseCodeReferencesForEngine(storage.EngineMSSQL, sourceDBID, sourceName, sourceType, sqlText)
}

// ParseCodeReferencesForEngine behaves like ParseCodeReferences with dialect-aware 2-part/3-part filtering.
func ParseCodeReferencesForEngine(engine storage.EngineKind, sourceDBID, sourceName, sourceType, sqlText string) []storage.CodeReferenceRecord {
	sqlText = strings.ToValidUTF8(sqlText, "")
	cleaned := StripSQLCommentsForEngine(engine, sqlText)
	if strings.TrimSpace(cleaned) == "" {
		return nil
	}

	var refs []storage.CodeReferenceRecord
	seen := make(map[string]struct{})
	addRef := func(ref storage.CodeReferenceRecord) {
		ref.SourceDatabaseID = sourceDBID
		ref.SourceRoutineOrObjectName = sourceName
		ref.SourceType = sourceType
		ref.TargetServerRaw = scanner.SanitizeSecrets(strings.TrimSpace(ref.TargetServerRaw))
		ref.TargetDBRaw = scanner.SanitizeSecrets(strings.TrimSpace(ref.TargetDBRaw))
		ref.TargetSchemaRaw = strings.TrimSpace(ref.TargetSchemaRaw)
		ref.TargetObjectRaw = strings.TrimSpace(ref.TargetObjectRaw)

		dedupKey := strings.Join([]string{
			ref.RefKind,
			strings.ToLower(ref.TargetServerRaw),
			strings.ToLower(ref.TargetDBRaw),
			strings.ToLower(ref.TargetSchemaRaw),
			strings.ToLower(ref.TargetObjectRaw),
		}, "|")
		if _, exists := seen[dedupKey]; exists {
			return
		}
		seen[dedupKey] = struct{}{}
		ref.ID = deterministicRefID(sourceDBID, sourceName, sourceType, dedupKey)
		refs = append(refs, ref)
	}

	// Build a copy where string literals and external call expressions are blanked out
	// so 4part/3part matching only sees real SQL identifiers.
	buf := []byte(cleaned)
	spans := findLiteralAndCallSpans(cleaned)
	for _, sp := range spans {
		if sp.kind == spanCall {
			for _, r := range parseExternalCall(sp.callName, cleaned[sp.argsStart:sp.argsEnd]) {
				addRef(r)
			}
		}
		for i := sp.start; i < sp.end && i < len(buf); i++ {
			if buf[i] != '\n' {
				buf[i] = ' '
			}
		}
	}

	neutral := string(buf)
	fourMatches := fourPartRe.FindAllStringSubmatchIndex(neutral, -1)
	var fourSpans [][2]int
	for _, m := range fourMatches {
		start, end := m[0], m[1]
		if hasDotBoundary(neutral, start, end) {
			continue
		}
		fourSpans = append(fourSpans, [2]int{start, end})
		addRef(storage.CodeReferenceRecord{
			RefKind:         "4part",
			TargetServerRaw: unquoteIdent(extractGroup(neutral, m, 1)),
			TargetDBRaw:     unquoteIdent(extractGroup(neutral, m, 2)),
			TargetSchemaRaw: unquoteIdent(extractGroup(neutral, m, 3)),
			TargetObjectRaw: unquoteIdent(extractGroup(neutral, m, 4)),
		})
	}

	isMySQL := engine == storage.EngineMySQL || engine == storage.EngineMariaDB
	if isMySQL {
		twoMatches := twoPartRe.FindAllStringSubmatchIndex(neutral, -1)
		for _, m := range twoMatches {
			start, end := m[0], m[1]
			if overlapsAny(start, end, fourSpans) || hasDotBoundary(neutral, start, end) {
				continue
			}
			prevKw := prevKeywordBefore(neutral, start)
			if isFollowedByOpenParen(neutral, end) && prevKw != "CALL" && prevKw != "INTO" && prevKw != "INSERT" && prevKw != "REPLACE" && prevKw != "TABLE" {
				continue
			}
			if !hasTSQLObjectRefContext(neutral, start) {
				continue
			}
			addRef(storage.CodeReferenceRecord{
				RefKind:         "2part",
				TargetDBRaw:     unquoteIdent(extractGroup(neutral, m, 1)),
				TargetSchemaRaw: "",
				TargetObjectRaw: unquoteIdent(extractGroup(neutral, m, 2)),
			})
		}
	} else if engine != storage.EnginePostgres {
		threeMatches := threePartRe.FindAllStringSubmatchIndex(neutral, -1)
		for _, m := range threeMatches {
			start, end := m[0], m[1]
			if overlapsAny(start, end, fourSpans) || hasDotBoundary(neutral, start, end) {
				continue
			}
			prevKw := prevKeywordBefore(neutral, start)
			if isFollowedByOpenParen(neutral, end) && prevKw != "INTO" && prevKw != "INSERT" {
				continue
			}
			if !hasTSQLObjectRefContext(neutral, start) {
				continue
			}
			addRef(storage.CodeReferenceRecord{
				RefKind:         "3part",
				TargetDBRaw:     unquoteIdent(extractGroup(neutral, m, 1)),
				TargetSchemaRaw: unquoteIdent(extractGroup(neutral, m, 2)),
				TargetObjectRaw: unquoteIdent(extractGroup(neutral, m, 3)),
			})
		}
	}

	return refs
}

func isFollowedByOpenParen(s string, end int) bool {
	i := end
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	return i < len(s) && s[i] == '('
}

func hasTSQLObjectRefContext(s string, start int) bool {
	i := start
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\r' || s[i-1] == '\n') {
		i--
	}
	if i == 0 {
		return false
	}
	if isDirectTSQLRefKeyword(prevUpperWord(s, skipTrailingTopClause(s, i))) {
		return true
	}
	if s[i-1] != ',' {
		return false
	}
	// Walk backward across preceding FROM-list items; accept if we encounter FROM/JOIN
	// before another major clause keyword or statement boundary.
	j := i - 1
	for j > 0 {
		if s[j-1] == ';' {
			return false
		}
		if s[j-1] == ',' || s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\r' || s[j-1] == '\n' {
			j--
			continue
		}
		if isIdentByte(s[j-1]) {
			wordEnd := j
			for j > 0 && isIdentByte(s[j-1]) {
				j--
			}
			w := strings.ToUpper(s[j:wordEnd])
			switch w {
			case "FROM", "JOIN":
				return true
			case "SELECT", "WHERE", "ON", "SET", "HAVING", "GROUP", "ORDER", "VALUES", "BEGIN", "THEN", "ELSE", "WHEN", "UNION", "EXCEPT", "INTERSECT", "RETURNING":
				return false
			}
			continue
		}
		j--
	}
	return false
}

func isDirectTSQLRefKeyword(word string) bool {
	switch word {
	case "FROM", "JOIN", "INTO", "INSERT", "REPLACE", "UPDATE", "DELETE", "MERGE", "EXEC", "EXECUTE", "APPLY", "CALL", "TABLE", "IGNORE", "LOW_PRIORITY", "DELAYED", "HIGH_PRIORITY", "ONLY":
		return true
	default:
		return false
	}
}

func skipTrailingTopClause(s string, end int) int {
	i := end
	for i > 0 && (s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\r' || s[i-1] == '\n') {
		i--
	}
	// Handle optional `TOP (expr)` right before table target (e.g. `DELETE TOP (10) B.dbo.T`).
	if i > 0 && s[i-1] == ')' {
		depth := 0
		j := i - 1
		for j >= 0 {
			if s[j] == ')' {
				depth++
			} else if s[j] == '(' {
				depth--
				if depth == 0 {
					break
				}
			}
			j--
		}
		if j > 0 && depth == 0 {
			k := j
			for k > 0 && (s[k-1] == ' ' || s[k-1] == '\t' || s[k-1] == '\r' || s[k-1] == '\n') {
				k--
			}
			if prevUpperWord(s, k) == "TOP" {
				k -= 3
				for k > 0 && (s[k-1] == ' ' || s[k-1] == '\t' || s[k-1] == '\r' || s[k-1] == '\n') {
					k--
				}
				return k
			}
		}
	}
	return i
}

func prevKeywordBefore(s string, start int) string {
	i := skipTrailingTopClause(s, start)
	return prevUpperWord(s, i)
}

func prevUpperWord(s string, end int) string {
	j := end
	for j > 0 && isIdentByte(s[j-1]) {
		j--
	}
	return strings.ToUpper(s[j:end])
}

type spanKind int

const (
	spanLiteral spanKind = iota
	spanCall
)

type sqlSpan struct {
	kind      spanKind
	start     int
	end       int
	callName  string
	argsStart int
	argsEnd   int
}

func findLiteralAndCallSpans(s string) []sqlSpan {
	var spans []sqlSpan
	n := len(s)
	for i := 0; i < n; {
		ch := s[i]

		// String literal '...'
		if ch == '\'' {
			start := i
			i = skipSingleQuoted(s, i)
			spans = append(spans, sqlSpan{kind: spanLiteral, start: start, end: i})
			continue
		}

		// Dollar-quoted literal $tag$...$tag$
		if ch == '$' {
			if tag, ok := matchDollarTag(s[i:]); ok {
				endIdx := strings.Index(s[i+len(tag):], tag)
				if endIdx >= 0 {
					end := i + len(tag) + endIdx + len(tag)
					spans = append(spans, sqlSpan{kind: spanLiteral, start: i, end: end})
					i = end
					continue
				}
			}
		}

		// Bracketed, backticked, or double-quoted identifiers can contain arbitrary text (not external calls)
		if ch == '[' {
			i = skipBracketed(s, i)
			continue
		}
		if ch == '`' {
			i = skipBackticked(s, i)
			continue
		}
		if ch == '"' {
			i = skipDoubleQuoted(s, i)
			continue
		}

		// Check OPENQUERY(...), OPENROWSET(...), dblink(...) on identifier start boundary
		if isIdentStartByte(ch) && (i == 0 || !isIdentByte(s[i-1])) {
			if loc := callPrefixRe.FindStringSubmatchIndex(s[i:]); loc != nil && loc[0] == 0 {
				callName := strings.ToUpper(s[i+loc[2] : i+loc[3]])
				openParen := i + loc[1] - 1
				closeParen := findMatchingParen(s, openParen)
				if closeParen > openParen {
					spans = append(spans, sqlSpan{
						kind:      spanCall,
						start:     i,
						end:       closeParen + 1,
						callName:  callName,
						argsStart: openParen + 1,
						argsEnd:   closeParen,
					})
					i = closeParen + 1
					continue
				}
			}
		}

		i++
	}
	return spans
}

func parseExternalCall(callName, rawArgs string) []storage.CodeReferenceRecord {
	args := splitTopLevelArgs(rawArgs)
	switch {
	case callName == "OPENQUERY":
		if len(args) == 0 {
			return nil
		}
		srv := unquoteAny(args[0])
		if srv == "" {
			return nil
		}
		return []storage.CodeReferenceRecord{{
			RefKind:         "openquery",
			TargetServerRaw: srv,
		}}

	case callName == "OPENROWSET":
		if len(args) < 2 {
			return nil
		}
		// BULK 'path' has no remote server reference.
		if strings.EqualFold(strings.TrimSpace(args[0]), "BULK") {
			return nil
		}
		// Positional OPENROWSET('provider', 'host';'user';'pass', ...) uses top-level ';' segments;
		// keep only the first segment so credentials in segments 2/3 never enter TargetServerRaw.
		rowsetTargetSegs := splitTopLevelSep(args[1], ';')
		firstTargetSeg := args[1]
		if len(rowsetTargetSegs) > 0 {
			firstTargetSeg = rowsetTargetSegs[0]
		}
		connArg := scanner.SanitizeSecrets(unquoteAny(firstTargetSeg))
		srv, db := extractConnInfoTargets(connArg)
		if srv == "" {
			srv = connArg
		}
		var obj string
		if len(args) >= 3 && !isStringLiteralArg(args[2]) {
			obj = strings.TrimSpace(args[2])
		}
		return []storage.CodeReferenceRecord{{
			RefKind:         "openrowset",
			TargetServerRaw: srv,
			TargetDBRaw:     db,
			TargetObjectRaw: obj,
		}}

	case strings.HasPrefix(callName, "DBLINK"):
		if len(args) == 0 {
			return nil
		}
		connArg := scanner.SanitizeSecrets(unquoteAny(args[0]))
		if connArg == "" {
			return nil
		}
		srv, db := extractConnInfoTargets(connArg)
		if srv == "" {
			// Named foreign server or dblink connection name (when not a host=... string).
			if !strings.Contains(connArg, "=") {
				srv = connArg
			}
		}
		return []storage.CodeReferenceRecord{{
			RefKind:         "dblink",
			TargetServerRaw: srv,
			TargetDBRaw:     db,
		}}
	}
	return nil
}

func extractConnInfoTargets(conn string) (server string, db string) {
	if m := connKVServerRe.FindStringSubmatch(conn); len(m) >= 2 {
		server = strings.TrimSpace(m[1])
	}
	if m := connKVDBRe.FindStringSubmatch(conn); len(m) >= 2 {
		db = strings.TrimSpace(m[1])
	}
	return server, db
}

func splitTopLevelArgs(s string) []string {
	return splitTopLevelSep(s, ',')
}

func splitTopLevelSep(s string, sep byte) []string {
	var args []string
	depth := 0
	start := 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '\'':
			i = skipSingleQuoted(s, i)
		case '"':
			i = skipDoubleQuoted(s, i)
		case '[':
			i = skipBracketed(s, i)
		case '`':
			i = skipBackticked(s, i)
		case '$':
			if tag, ok := matchDollarTag(s[i:]); ok {
				if endIdx := strings.Index(s[i+len(tag):], tag); endIdx >= 0 {
					i = i + len(tag) + endIdx + len(tag)
					continue
				}
			}
			i++
		case '(':
			depth++
			i++
		case ')':
			if depth > 0 {
				depth--
			}
			i++
		default:
			if s[i] == sep && depth == 0 {
				args = append(args, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
			i++
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		args = append(args, tail)
	}
	return args
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); {
		switch s[i] {
		case '\'':
			i = skipSingleQuoted(s, i)
		case '"':
			i = skipDoubleQuoted(s, i)
		case '[':
			i = skipBracketed(s, i)
		case '`':
			i = skipBackticked(s, i)
		case '$':
			if tag, ok := matchDollarTag(s[i:]); ok {
				if endIdx := strings.Index(s[i+len(tag):], tag); endIdx >= 0 {
					i = i + len(tag) + endIdx + len(tag)
					continue
				}
			}
			i++
		case '(':
			depth++
			i++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

func skipSingleQuoted(s string, i int) int {
	escapeBackslash := i > 0 && (s[i-1] == 'E' || s[i-1] == 'e') && (i == 1 || !isIdentByte(s[i-2]))
	i++
	for i < len(s) {
		if escapeBackslash && s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '\'' {
			if i+1 < len(s) && s[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return len(s)
}

func skipDoubleQuoted(s string, i int) int {
	i++
	for i < len(s) {
		if s[i] == '"' {
			if i+1 < len(s) && s[i+1] == '"' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return len(s)
}

func skipBracketed(s string, i int) int {
	i++
	for i < len(s) {
		if s[i] == ']' {
			if i+1 < len(s) && s[i+1] == ']' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return len(s)
}

func skipBackticked(s string, i int) int {
	i++
	for i < len(s) {
		if s[i] == '`' {
			if i+1 < len(s) && s[i+1] == '`' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return len(s)
}

func extractGroup(s string, m []int, group int) string {
	idx := group * 2
	if idx+1 >= len(m) || m[idx] < 0 || m[idx+1] < 0 {
		return ""
	}
	return s[m[idx]:m[idx+1]]
}

func hasDotBoundary(s string, start, end int) bool {
	if start > 0 && s[start-1] == '.' {
		return true
	}
	if end < len(s) && s[end] == '.' {
		return true
	}
	if start > 0 && isIdentByte(s[start-1]) {
		return true
	}
	if end < len(s) && isIdentByte(s[end]) {
		return true
	}
	return false
}

func overlapsAny(start, end int, spans [][2]int) bool {
	for _, sp := range spans {
		if start < sp[1] && end > sp[0] {
			return true
		}
	}
	return false
}

func isStringLiteralArg(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return true
	}
	if len(s) >= 3 && (s[0] == 'N' || s[0] == 'n' || s[0] == 'E' || s[0] == 'e') && s[1] == '\'' && s[len(s)-1] == '\'' {
		return true
	}
	if tag, ok := matchDollarTag(s); ok && len(s) >= 2*len(tag) && strings.HasSuffix(s, tag) {
		return true
	}
	return false
}

func unquoteAny(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 3 && (s[0] == 'N' || s[0] == 'n' || s[0] == 'E' || s[0] == 'e') && s[1] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[2:len(s)-1], "''", "'")
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	if tag, ok := matchDollarTag(s); ok && len(s) >= 2*len(tag) && strings.HasSuffix(s, tag) {
		return s[len(tag) : len(s)-len(tag)]
	}
	return unquoteIdent(s)
}

func unquoteIdent(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if s[0] == '[' && s[len(s)-1] == ']' {
			return strings.ReplaceAll(s[1:len(s)-1], "]]", "]")
		}
		if s[0] == '"' && s[len(s)-1] == '"' {
			return strings.ReplaceAll(s[1:len(s)-1], `""`, `"`)
		}
		if s[0] == '`' && s[len(s)-1] == '`' {
			return strings.ReplaceAll(s[1:len(s)-1], "``", "`")
		}
	}
	return s
}

func deterministicRefID(dbID, sourceName, sourceType, dedupKey string) string {
	sum := sha256.Sum256([]byte(dbID + "|" + sourceName + "|" + sourceType + "|" + dedupKey))
	return "ref-" + hex.EncodeToString(sum[:8])
}

// FindRoutinesReferencing scans routine definitions (after stripping SQL comments) for
// whole-word references to tableName and optional columnName, classifying WRITE vs READ
// and detecting nearby CASE WHEN / IF conditional business logic.
func FindRoutinesReferencing(tableName, columnName string, routines []storage.RoutineRecord) []RoutineHit {
	return FindRoutinesReferencingForDB(storage.EngineMSSQL, "", nil, tableName, columnName, routines)
}

// FindRoutinesReferencingForDB scans routine definitions with dialect awareness, cross-DB
// masking, per-statement table/column matching, CTE shadowing, and temp/variable exclusion.
func FindRoutinesReferencingForDB(
	engine storage.EngineKind,
	currentDBName string,
	knownOtherDBs map[string]bool,
	tableName, columnName string,
	routines []storage.RoutineRecord,
) []RoutineHit {
	tableName = strings.ToValidUTF8(tableName, "")
	columnName = strings.ToValidUTF8(columnName, "")
	schemaFilter, bareTable := splitSchemaTable(tableName)
	bareCol := unquoteIdent(strings.TrimSpace(columnName))
	if bareTable == "" {
		return nil
	}

	allowBare := schemaFilter == "" || strings.EqualFold(schemaFilter, "dbo") || strings.EqualFold(schemaFilter, "public")
	hitTableRe := buildTableMatchRegexForEngine(engine, schemaFilter, bareTable)
	var colRe *regexp.Regexp
	if bareCol != "" {
		colRe = buildWordMatchRegex(bareCol)
	}

	var hits []RoutineHit
	for _, rt := range routines {
		masked := MaskCrossDBReferences(engine, strings.ToValidUTF8(rt.Definition, ""), currentDBName, knownOtherDBs)
		if strings.TrimSpace(masked) == "" {
			continue
		}
		stmts := splitSQLStatements(masked)
		var matchedStmts []string
		accessKind := "READ"
		for _, st := range stmts {
			cteLow, cteEx := extractCTENames(st)
			re, matchedSchema, ok := statementMatchesTable(engine, st, schemaFilter, bareTable, allowBare, cteLow, cteEx)
			if !ok {
				continue
			}
			if colRe != nil && !colRe.MatchString(st) {
				continue
			}
			matchedStmts = append(matchedStmts, st)
			if accessKind != "WRITE" && classifyRoutineAccessSingleStmt(engine, st, matchedSchema, bareTable, bareCol, re) == "WRITE" {
				accessKind = "WRITE"
			}
		}
		if len(matchedStmts) == 0 {
			continue
		}

		snippetTableRe := hitTableRe
		if allowBare && schemaFilter != "" {
			snippetTableRe = buildBareUnqualifiedTableRegex(engine, bareTable)
		}
		hasConditional, snippets := extractSnippetsAndConditionals(strings.Join(matchedStmts, "\n"), snippetTableRe, colRe)

		hits = append(hits, RoutineHit{
			RoutineID:           rt.ID,
			SchemaName:          rt.SchemaName,
			RoutineName:         rt.Name,
			RoutineType:         rt.RoutineType,
			AccessKind:          accessKind,
			HasConditionalLogic: hasConditional,
			Snippets:            snippets,
		})
	}
	return hits
}

func splitSchemaTable(raw string) (schema string, table string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parts := strings.Split(raw, ".")
	if len(parts) >= 2 {
		return unquoteIdent(parts[len(parts)-2]), unquoteIdent(parts[len(parts)-1])
	}
	return "", unquoteIdent(parts[0])
}

func buildWordMatchRegex(ident string) *regexp.Regexp {
	q := regexp.QuoteMeta(ident)
	return regexp.MustCompile("(?i)(?:^|[^A-Za-z0-9_])(?:\\[" + q + "\\]|`" + q + "`|\"" + q + "\"|" + q + ")(?:[^A-Za-z0-9_]|$)")
}

func buildTableMatchRegex(schema, table string) *regexp.Regexp {
	qt := regexp.QuoteMeta(table)
	tablePart := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
	if schema != "" {
		qs := regexp.QuoteMeta(schema)
		schemaPart := "(?:\\[" + qs + "\\]|`" + qs + "`|\"" + qs + "\"|" + qs + ")"
		return regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_#@.])` + schemaPart + `\s*\.\s*` + tablePart + `(?:[^A-Za-z0-9_#@]|$)`)
	}
	return regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_#@])` + tablePart + `(?:[^A-Za-z0-9_#@]|$)`)
}

var (
	deleteAliasHeaderRe = regexp.MustCompile(`(?is)^DELETE\s+(?:(?:LOW_PRIORITY|QUICK|IGNORE)\s+)*(?:TOP\s*\([^)]*\)\s+)?(.+?)\s+FROM\b`)
	updateTargetRe      = regexp.MustCompile(`(?i)^UPDATE\s+(?:(?:LOW_PRIORITY|IGNORE|ONLY)\s+)*(?:TOP\s*\([^)]*\)\s+)?(` + identPart + `(?:\s*\.\s*` + identPart + `)?)`)
	updateLeadMultiRe   = regexp.MustCompile(`(?is)^UPDATE\s+(?:(?:LOW_PRIORITY|IGNORE|ONLY)\s+)*(?:TOP\s*\([^)]*\)\s+)?((?:` + identPart + `\s*\.\s*)?` + identPart + `)(?:\s+(?:AS\s+)?(` + identPart + `))?`)
	joinOrCommaTopRe    = regexp.MustCompile(`(?i)\bJOIN\b|,`)
)

func buildTableTargetRegexForEngine(engine storage.EngineKind, verbPrefix, schemaFilter, bareTable string) *regexp.Regexp {
	if engine == storage.EnginePostgres {
		tPart := pgIdentRegexPart(bareTable)
		if schemaFilter != "" {
			return regexp.MustCompile(`(?i)\b` + verbPrefix + `(?-i:` + pgIdentRegexPart(schemaFilter) + `\s*\.\s*` + tPart + `)(?:[^A-Za-z0-9_#@]|$)`)
		}
		return regexp.MustCompile(`(?i)\b` + verbPrefix + `(?:` + identPart + `\s*\.\s*)?(?-i:` + tPart + `)(?:[^A-Za-z0-9_#@]|$)`)
	}
	qt := regexp.QuoteMeta(bareTable)
	tableExpr := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
	if schemaFilter != "" {
		qs := regexp.QuoteMeta(schemaFilter)
		return regexp.MustCompile("(?i)\\b" + verbPrefix + "(?:\\[" + qs + "\\]|`" + qs + "`|\"" + qs + "\"|" + qs + ")\\s*\\.\\s*" + tableExpr + "(?:[^A-Za-z0-9_#@]|$)")
	}
	return regexp.MustCompile(`(?i)\b` + verbPrefix + `(?:` + identPart + `\s*\.\s*)?` + tableExpr + `(?:[^A-Za-z0-9_#@]|$)`)
}

func classifyRoutineAccessSingleStmt(engine storage.EngineKind, stmt, schemaFilter, bareTable, bareCol string, tableRe *regexp.Regexp) string {
	trimmed := strings.TrimSpace(stmt)
	if trimmed == "" {
		return "READ"
	}

	// INSERT / REPLACE (with optional MySQL modifiers)
	insertPrefix := `(?:INSERT\s+(?:(?:LOW_PRIORITY|DELAYED|HIGH_PRIORITY|IGNORE)\s+)*|REPLACE\s+(?:(?:LOW_PRIORITY|DELAYED)\s+)*)(?:INTO\s+)?`
	insertPattern := buildTableTargetRegexForEngine(engine, insertPrefix, schemaFilter, bareTable)
	if insertPattern.MatchString(trimmed) {
		if bareCol == "" || insertModifiesColumn(engine, trimmed, schemaFilter, bareTable, bareCol) {
			return "WRITE"
		}
	}

	// MERGE [TOP (...)] [INTO] [schema.]table
	mergePattern := buildTableTargetRegexForEngine(engine, `MERGE\s+(?:TOP\s*\([^)]*\)\s+)?(?:INTO\s+)?`, schemaFilter, bareTable)
	if mergePattern.MatchString(trimmed) {
		if bareCol == "" || isColumnAssignedInSet(trimmed, "", bareCol) {
			return "WRITE"
		}
	}

	// Table-level DELETE, DELETE alias FROM ..., TRUNCATE, COPY FROM, LOAD DATA INTO TABLE
	if bareCol == "" {
		deletePattern := buildTableTargetRegexForEngine(engine, `DELETE\s+(?:(?:LOW_PRIORITY|QUICK|IGNORE)\s+)*(?:TOP\s*\([^)]*\)\s+)?(?:FROM\s+)?`, schemaFilter, bareTable)
		if deletePattern.MatchString(trimmed) {
			return "WRITE"
		}
		if deleteAliasFromTargetsTable(engine, trimmed, schemaFilter, bareTable) {
			return "WRITE"
		}
		truncatePattern := buildTableTargetRegexForEngine(engine, `TRUNCATE\s+(?:TABLE\s+)?`, schemaFilter, bareTable)
		if truncatePattern.MatchString(trimmed) {
			return "WRITE"
		}
		copyFromPattern := buildCopyFromTargetRegex(engine, schemaFilter, bareTable)
		if copyFromPattern.MatchString(trimmed) {
			return "WRITE"
		}
		loadDataPattern := buildTableTargetRegexForEngine(engine, `LOAD\s+DATA\b[^;]*?\bINTO\s+TABLE\s+`, schemaFilter, bareTable)
		if loadDataPattern.MatchString(trimmed) {
			return "WRITE"
		}
	}

	// UPDATE (single-table, T-SQL UPDATE alias ... FROM, and MySQL multi-table UPDATE ... JOIN ... SET)
	if strings.HasPrefix(strings.ToUpper(trimmed), "UPDATE") && (len(trimmed) == 6 || !isIdentByte(trimmed[6])) {
		if handled, isWrite := classifyUpdateStmt(engine, trimmed, schemaFilter, bareTable, bareCol, tableRe); handled {
			if isWrite {
				return "WRITE"
			}
			return "READ"
		}
	}

	return "READ"
}

func buildCopyFromTargetRegex(engine storage.EngineKind, schemaFilter, bareTable string) *regexp.Regexp {
	if engine == storage.EnginePostgres {
		tPart := pgIdentRegexPart(bareTable)
		if schemaFilter != "" {
			return regexp.MustCompile(`(?is)^COPY\s+(?:ONLY\s+)?(?-i:` + pgIdentRegexPart(schemaFilter) + `\s*\.\s*` + tPart + `)(?:\s*\([^)]*\))?\s+FROM\b`)
		}
		return regexp.MustCompile(`(?is)^COPY\s+(?:ONLY\s+)?(?:` + identPart + `\s*\.\s*)?(?-i:` + tPart + `)(?:\s*\([^)]*\))?\s+FROM\b`)
	}
	qt := regexp.QuoteMeta(bareTable)
	tableExpr := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
	if schemaFilter != "" {
		qs := regexp.QuoteMeta(schemaFilter)
		return regexp.MustCompile(`(?is)^COPY\s+(?:ONLY\s+)?(?:\[` + qs + `\]|` + "`" + qs + "`" + `|"` + qs + `"|` + qs + `)\s*\.\s*` + tableExpr + `(?:\s*\([^)]*\))?\s+FROM\b`)
	}
	return regexp.MustCompile(`(?is)^COPY\s+(?:ONLY\s+)?(?:` + identPart + `\s*\.\s*)?` + tableExpr + `(?:\s*\([^)]*\))?\s+FROM\b`)
}

func tableNamesMatchForEngine(engine storage.EngineKind, schemaFilter, bareTable, candSchema, candTable string) bool {
	if engine == storage.EnginePostgres {
		if bareTable != strings.ToLower(bareTable) {
			if candTable != bareTable {
				return false
			}
		} else if !strings.EqualFold(candTable, bareTable) {
			return false
		}
		if schemaFilter != "" && candSchema != "" {
			if schemaFilter != strings.ToLower(schemaFilter) {
				return candSchema == schemaFilter
			}
			return strings.EqualFold(candSchema, schemaFilter)
		}
		return true
	}
	if !strings.EqualFold(candTable, bareTable) {
		return false
	}
	if schemaFilter != "" && candSchema != "" && !strings.EqualFold(candSchema, schemaFilter) {
		return false
	}
	return true
}

func deleteAliasFromTargetsTable(engine storage.EngineKind, stmt, schemaFilter, bareTable string) bool {
	m := deleteAliasHeaderRe.FindStringSubmatch(stmt)
	if len(m) < 2 {
		return false
	}
	rawList := strings.TrimSpace(m[1])
	if rawList == "" || strings.EqualFold(rawList, "FROM") {
		return false
	}
	// Strip leading optional FROM if already consumed — items are comma-separated aliases or tables.
	items := splitTopLevelArgs(rawList)
	for _, item := range items {
		cleanItem := unquoteIdent(strings.TrimSpace(item))
		if cleanItem == "" {
			continue
		}
		if strings.Contains(cleanItem, ".") {
			cs, ct := splitSchemaTable(item)
			if tableNamesMatchForEngine(engine, schemaFilter, bareTable, cs, ct) {
				return true
			}
			continue
		}
		qa := regexp.QuoteMeta(cleanItem)
		var boundRe *regexp.Regexp
		var err error
		if engine == storage.EnginePostgres {
			tPart := pgIdentRegexPart(bareTable)
			if schemaFilter != "" {
				boundRe, err = regexp.Compile(`(?is)\b(?:FROM|JOIN)\s+(?-i:` + pgIdentRegexPart(schemaFilter) + `\s*\.\s*` + tPart + `)\s+(?:AS\s+)?(?:\[` + qa + `\]|` + "`" + qa + "`" + `|"` + qa + `"|` + qa + `)(?:[^A-Za-z0-9_#@]|$)`)
			} else {
				boundRe, err = regexp.Compile(`(?is)\b(?:FROM|JOIN)\s+(?:` + identPart + `\s*\.\s*)?(?-i:` + tPart + `)\s+(?:AS\s+)?(?:\[` + qa + `\]|` + "`" + qa + "`" + `|"` + qa + `"|` + qa + `)(?:[^A-Za-z0-9_#@]|$)`)
			}
		} else {
			qt := regexp.QuoteMeta(bareTable)
			tableExpr := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
			if schemaFilter != "" {
				qs := regexp.QuoteMeta(schemaFilter)
				boundRe, err = regexp.Compile(`(?is)\b(?:FROM|JOIN)\s+(?:\[` + qs + `\]|` + "`" + qs + "`" + `|"` + qs + `"|` + qs + `)\s*\.\s*` + tableExpr + `\s+(?:AS\s+)?(?:\[` + qa + `\]|` + "`" + qa + "`" + `|"` + qa + `"|` + qa + `)(?:[^A-Za-z0-9_#@]|$)`)
			} else {
				boundRe, err = regexp.Compile(`(?is)\b(?:FROM|JOIN)\s+(?:` + identPart + `\s*\.\s*)?` + tableExpr + `\s+(?:AS\s+)?(?:\[` + qa + `\]|` + "`" + qa + "`" + `|"` + qa + `"|` + qa + `)(?:[^A-Za-z0-9_#@]|$)`)
			}
		}
		if err == nil && boundRe.MatchString(stmt) {
			return true
		}
		if strings.EqualFold(cleanItem, bareTable) && schemaFilter == "" {
			return true
		}
	}
	return false
}

func classifyUpdateStmt(engine storage.EngineKind, stmt, schemaFilter, bareTable, bareCol string, tableRe *regexp.Regexp) (handled bool, isWrite bool) {
	setIdx := findTopLevelSetIndex(stmt)
	if setIdx > 0 {
		header := stmt[:setIdx]
		if joinOrCommaTopRe.MatchString(header) {
			setPart := stmt[setIdx:]
			qualifiers := collectUpdateHeaderQualifiers(engine, header, schemaFilter, bareTable)
			if len(qualifiers) == 0 {
				return true, false
			}
			for _, qual := range qualifiers {
				if bareCol != "" {
					if isColumnAssignedInSetWithRequiredQual(setPart, qual, bareCol) {
						return true, true
					}
					continue
				}
				qq := regexp.QuoteMeta(qual)
				assignRe, err := regexp.Compile(`(?i)(?:\bSET\b|,)\s*(?:\[` + qq + `\]|` + "`" + qq + "`" + `|"` + qq + `"|` + qq + `)\s*\.\s*` + identPart + `\s*(?:\+|-|\*|\/|%)?=`)
				if err == nil && assignRe.MatchString(setPart) {
					return true, true
				}
			}
			return true, false
		}
	}

	targetAlias, targetsTable := updateTargetsTable(engine, stmt, schemaFilter, bareTable, tableRe)
	if !targetsTable {
		return true, false
	}
	if bareCol == "" {
		return true, true
	}
	return true, isColumnAssignedInSet(stmt, targetAlias, bareCol)
}

func collectUpdateHeaderQualifiers(engine storage.EngineKind, header, schemaFilter, bareTable string) []string {
	var quals []string
	seen := map[string]bool{}
	add := func(q string) {
		q = unquoteIdent(strings.TrimSpace(q))
		if q == "" {
			return
		}
		k := strings.ToLower(q)
		if !seen[k] {
			seen[k] = true
			quals = append(quals, q)
		}
	}
	check := func(rawTbl, rawAlias string) {
		cs, ct := splitSchemaTable(strings.TrimSpace(rawTbl))
		if !tableNamesMatchForEngine(engine, schemaFilter, bareTable, cs, ct) {
			return
		}
		alias := unquoteIdent(strings.TrimSpace(rawAlias))
		if alias != "" && !joinStopWord[strings.ToUpper(alias)] && !strings.EqualFold(alias, "SET") {
			add(alias)
		} else {
			add(ct)
		}
	}
	if m := updateLeadMultiRe.FindStringSubmatchIndex(strings.TrimSpace(header)); len(m) >= 4 {
		trimmed := strings.TrimSpace(header)
		rawTbl := trimmed[m[2]:m[3]]
		rawAlias := ""
		if len(m) >= 6 && m[4] >= 0 && m[5] >= 0 {
			rawAlias = trimmed[m[4]:m[5]]
		}
		check(rawTbl, rawAlias)
		tail := trimmed[m[1]:]
		if stop := onClauseStop.FindStringIndex(tail); stop != nil {
			tail = tail[:stop[0]]
		}
		for _, cm := range commaTableRe.FindAllStringSubmatch(tail, -1) {
			if len(cm) >= 2 {
				a := ""
				if len(cm) >= 3 {
					a = cm[2]
				}
				check(cm[1], a)
			}
		}
	}
	for _, jm := range joinClauseRe.FindAllStringSubmatch(header, -1) {
		if len(jm) >= 2 {
			a := ""
			if len(jm) >= 3 {
				a = jm[2]
			}
			check(jm[1], a)
		}
	}
	return quals
}

func isColumnAssignedInSetWithRequiredQual(setPart, qual, col string) bool {
	qq := regexp.QuoteMeta(qual)
	qc := regexp.QuoteMeta(col)
	re, err := regexp.Compile(`(?i)(?:\bSET\b|,)\s*(?:\[` + qq + `\]|` + "`" + qq + "`" + `|"` + qq + `"|` + qq + `)\s*\.\s*(?:\[` + qc + `\]|` + "`" + qc + "`" + `|"` + qc + `"|` + qc + `)\s*(?:\+|-|\*|\/|%)?=`)
	return err == nil && re.MatchString(setPart)
}

func insertModifiesColumn(engine storage.EngineKind, cleaned, schemaFilter, bareTable, bareCol string) bool {
	verb := `(?:INSERT\s+(?:(?:LOW_PRIORITY|DELAYED|HIGH_PRIORITY|IGNORE)\s+)*|REPLACE\s+(?:(?:LOW_PRIORITY|DELAYED)\s+)*)(?:INTO\s+)?`
	var re *regexp.Regexp
	var err error
	if engine == storage.EnginePostgres {
		tPart := pgIdentRegexPart(bareTable)
		if schemaFilter != "" {
			re, err = regexp.Compile(`(?i)\b` + verb + `(?-i:` + pgIdentRegexPart(schemaFilter) + `\s*\.\s*` + tPart + `)\s*\(([^)]+)\)`)
		} else {
			re, err = regexp.Compile(`(?i)\b` + verb + `(?:` + identPart + `\s*\.\s*)?(?-i:` + tPart + `)\s*\(([^)]+)\)`)
		}
	} else {
		qt := regexp.QuoteMeta(bareTable)
		tableExpr := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
		prefix := `(?i)\b` + verb + `(?:` + identPart + `\s*\.\s*)?` + tableExpr
		if schemaFilter != "" {
			qs := regexp.QuoteMeta(schemaFilter)
			prefix = "(?i)\\b" + verb + "(?:\\[" + qs + "\\]|`" + qs + "`|\"" + qs + "\"|" + qs + ")\\s*\\.\\s*" + tableExpr
		}
		re, err = regexp.Compile(prefix + `\s*\(([^)]+)\)`)
	}
	if err != nil {
		return false
	}
	colRe := buildWordMatchRegex(bareCol)
	for _, m := range re.FindAllStringSubmatch(cleaned, -1) {
		if len(m) >= 2 && colRe.MatchString(m[1]) {
			return true
		}
	}
	return false
}

func updateTargetsTable(engine storage.EngineKind, stmt, schemaFilter, bareTable string, tableRe *regexp.Regexp) (alias string, targets bool) {
	trimmed := strings.TrimSpace(stmt)
	m := updateTargetRe.FindStringSubmatch(trimmed)
	if len(m) < 2 {
		return "", false
	}
	target := strings.TrimSpace(m[1])
	targetSchema, targetBare := splitSchemaTable(target)
	if tableNamesMatchForEngine(engine, schemaFilter, bareTable, targetSchema, targetBare) {
		if schemaFilter != "" && !tableRe.MatchString(target) {
			return "", false
		}
		// Check optional alias right before SET (e.g., UPDATE dbo.Documentos d SET ...)
		afterTarget := strings.TrimSpace(trimmed[len(m[0]):])
		aliasRe := regexp.MustCompile(`(?i)^(?:AS\s+)?([A-Za-z_][A-Za-z0-9_]*)\s+SET\b`)
		if am := aliasRe.FindStringSubmatch(afterTarget); len(am) >= 2 {
			return am[1], true
		}
		return "", true
	}

	// T-SQL style: UPDATE d SET ... FROM dbo.Documentos d
	if !strings.Contains(target, ".") {
		alias = unquoteIdent(target)
		qa := regexp.QuoteMeta(alias)
		var fromRe *regexp.Regexp
		var err error
		if engine == storage.EnginePostgres {
			tPart := pgIdentRegexPart(bareTable)
			if schemaFilter != "" {
				fromRe, err = regexp.Compile(`(?i)\bFROM\b[^;]*?(?:^|[^A-Za-z0-9_#@.])(?-i:` + pgIdentRegexPart(schemaFilter) + `\s*\.\s*` + tPart + `)\s+(?:AS\s+)?` + qa + `\b`)
			} else {
				fromRe, err = regexp.Compile(`(?i)\bFROM\b[^;]*?(?:^|[^A-Za-z0-9_#@.])(?:` + identPart + `\s*\.\s*)?(?-i:` + tPart + `)\s+(?:AS\s+)?` + qa + `\b`)
			}
		} else {
			qt := regexp.QuoteMeta(bareTable)
			tableExpr := "(?:\\[" + qt + "\\]|`" + qt + "`|\"" + qt + "\"|" + qt + ")"
			if schemaFilter != "" {
				qs := regexp.QuoteMeta(schemaFilter)
				fromRe, err = regexp.Compile("(?i)\\bFROM\\b[^;]*?(?:^|[^A-Za-z0-9_#@.])(?:\\[" + qs + "\\]|`" + qs + "`|\"" + qs + "\"|" + qs + ")\\s*\\.\\s*" + tableExpr + "\\s+(?:AS\\s+)?" + qa + "\\b")
			} else {
				fromRe, err = regexp.Compile(`(?i)\bFROM\b[^;]*?(?:^|[^A-Za-z0-9_#@.])(?:` + identPart + `\s*\.\s*)?` + tableExpr + `\s+(?:AS\s+)?` + qa + `\b`)
			}
		}
		if err == nil && fromRe.MatchString(trimmed) {
			return alias, true
		}
	}

	return "", false
}

func isColumnAssignedInSet(stmt, alias, col string) bool {
	qc := regexp.QuoteMeta(col)
	colExpr := `(?:\[` + qc + `\]|"` + qc + `"|` + qc + `)`
	var prefixExpr string
	if alias != "" {
		qa := regexp.QuoteMeta(alias)
		prefixExpr = `(?:(?:\[` + qa + `\]|"` + qa + `"|` + qa + `)\s*\.\s*)?`
	} else {
		prefixExpr = `(?:` + identPart + `\s*\.\s*)?`
	}
	re := regexp.MustCompile(`(?i)(?:\bSET\b|,)\s*` + prefixExpr + colExpr + `\s*(?:\+|-|\*|\/|%)?=`)
	return re.MatchString(stmt)
}

func extractSnippetsAndConditionals(cleaned string, tableRe, colRe *regexp.Regexp) (bool, []string) {
	lines := strings.Split(cleaned, "\n")
	var matchLineIdxs []int
	for i, line := range lines {
		matched := tableRe.MatchString(line) || (colRe != nil && colRe.MatchString(line))
		if matched {
			matchLineIdxs = append(matchLineIdxs, i)
		}
	}

	hasConditional := false
	condLineIdx := -1
	for _, idx := range matchLineIdxs {
		start := idx - 5
		if start < 0 {
			start = 0
		}
		end := idx + 5
		if end >= len(lines) {
			end = len(lines) - 1
		}
		for j := start; j <= end; j++ {
			if caseOrIfRe.MatchString(lines[j]) {
				hasConditional = true
				if condLineIdx == -1 {
					condLineIdx = j
				}
				break
			}
		}
		if hasConditional {
			break
		}
	}

	var snippets []string
	seen := make(map[string]struct{})
	addSnippet := func(line string) {
		compact := compactSnippet(line)
		if compact == "" {
			return
		}
		if _, ok := seen[compact]; ok {
			return
		}
		seen[compact] = struct{}{}
		snippets = append(snippets, compact)
	}

	// Prefer lines matching column first (if specified), then table lines.
	if colRe != nil {
		for _, idx := range matchLineIdxs {
			if len(snippets) >= 3 {
				break
			}
			if colRe.MatchString(lines[idx]) {
				addSnippet(lines[idx])
			}
		}
	}
	for _, idx := range matchLineIdxs {
		if len(snippets) >= 3 {
			break
		}
		addSnippet(lines[idx])
	}

	if hasConditional && condLineIdx >= 0 {
		alreadyHasCond := false
		for _, s := range snippets {
			if caseOrIfRe.MatchString(s) {
				alreadyHasCond = true
				break
			}
		}
		if !alreadyHasCond {
			condCompact := compactSnippet(lines[condLineIdx])
			if condCompact != "" {
				if len(snippets) < 3 {
					snippets = append(snippets, condCompact)
				} else {
					snippets[len(snippets)-1] = condCompact
				}
			}
		}
	}

	return hasConditional, snippets
}

func compactSnippet(line string) string {
	trimmed := strings.TrimSpace(strings.Join(strings.Fields(line), " "))
	const maxLen = 200
	runes := []rune(trimmed)
	if len(runes) > maxLen {
		return string(runes[:maxLen-3]) + "..."
	}
	return trimmed
}

// FindRoutinesReferencingColumn scans routines not in excludeIDs for whole-word references to columnName.
func FindRoutinesReferencingColumn(columnName string, routines []storage.RoutineRecord, excludeIDs map[string]bool) []RoutineHit {
	bareCol := unquoteIdent(strings.TrimSpace(strings.ToValidUTF8(columnName, "")))
	if bareCol == "" {
		return nil
	}
	colRe := buildWordMatchRegex(bareCol)
	var hits []RoutineHit
	for _, rt := range routines {
		if excludeIDs[rt.ID] {
			continue
		}
		cleaned := StripSQLComments(strings.ToValidUTF8(rt.Definition, ""))
		if !colRe.MatchString(cleaned) {
			continue
		}
		hasConditional, snippets := extractSnippetsAndConditionals(cleaned, colRe, colRe)
		hits = append(hits, RoutineHit{
			RoutineID:           rt.ID,
			SchemaName:          rt.SchemaName,
			RoutineName:         rt.Name,
			RoutineType:         rt.RoutineType,
			AccessKind:          "READ",
			HasConditionalLogic: hasConditional,
			Snippets:            snippets,
		})
	}
	return hits
}

// JoinLookupMatch represents a table joined to a target column in SQL routine code.
type JoinLookupMatch struct {
	SchemaName   string
	TableName    string
	JoinedColumn string
}

var (
	joinClauseRe = regexp.MustCompile(`(?i)\bJOIN\s+((?:` + identPart + `\s*\.\s*)?` + identPart + `)(?:\s+(?:AS\s+)?(` + identPart + `))?\s+ON\b`)
	onClauseStop = regexp.MustCompile(`(?i)\b(?:INNER\s+JOIN|LEFT\s+(?:OUTER\s+)?JOIN|RIGHT\s+(?:OUTER\s+)?JOIN|FULL\s+(?:OUTER\s+)?JOIN|CROSS\s+JOIN|JOIN|WHERE|GROUP\s+BY|ORDER\s+BY|HAVING|UNION|SET|VALUES|INTO)\b|;`)
	joinStopWord = map[string]bool{
		"ON": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true,
		"CROSS": true, "OUTER": true, "JOIN": true, "WHERE": true, "WITH": true,
	}
)

// ExtractJoinLookupPartners parses JOIN ... ON clauses in sqlText to find tables joined
// directly against columnName (e.g. JOIN dbo.Aplicaciones a ON a.Id = t.IdAplicacion).
func ExtractJoinLookupPartners(sqlText, columnName string) []JoinLookupMatch {
	sqlText = strings.ToValidUTF8(sqlText, "")
	bareCol := unquoteIdent(strings.TrimSpace(strings.ToValidUTF8(columnName, "")))
	if bareCol == "" || strings.TrimSpace(sqlText) == "" {
		return nil
	}
	cleaned := StripSQLComments(sqlText)
	if cleaned == "" {
		return nil
	}
	qc := regexp.QuoteMeta(bareCol)
	colExpr := `(?:` + identPart + `\s*\.\s*)?(?:\[` + qc + `\]|` + "`" + qc + "`" + `|"` + qc + `"|` + qc + `)`

	matches := joinClauseRe.FindAllStringSubmatchIndex(cleaned, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	var out []JoinLookupMatch
	for _, m := range matches {
		rawTable := strings.TrimSpace(cleaned[m[2]:m[3]])
		alias := ""
		if m[4] >= 0 && m[5] >= 0 {
			cand := unquoteIdent(strings.TrimSpace(cleaned[m[4]:m[5]]))
			if !joinStopWord[strings.ToUpper(cand)] {
				alias = cand
			}
		}
		schema, table := splitSchemaTable(rawTable)
		if table == "" {
			continue
		}

		onRest := cleaned[m[1]:]
		if stopLoc := onClauseStop.FindStringIndex(onRest); stopLoc != nil {
			onRest = onRest[:stopLoc[0]]
		}
		if len(onRest) > 600 {
			onRest = onRest[:600]
		}

		// Candidate qualifiers for the joined table in the ON expression: alias (if any) or table name.
		qualifiers := make([]string, 0, 2)
		if alias != "" {
			qualifiers = append(qualifiers, alias)
		}
		if !strings.EqualFold(alias, table) {
			qualifiers = append(qualifiers, table)
		}

		for _, qual := range qualifiers {
			qq := regexp.QuoteMeta(qual)
			qualExpr := `(?:\[` + qq + `\]|` + "`" + qq + "`" + `|"` + qq + `"|` + qq + `)`
			// Match either `qual.otherCol = [x.]col` or `[x.]col = qual.otherCol`
			lhsRe, lhsErr := regexp.Compile(`(?i)(?:^|[^A-Za-z0-9_.])` + qualExpr + `\s*\.\s*(` + identPart + `)\s*=\s*` + colExpr + `(?:[^A-Za-z0-9_]|$)`)
			rhsRe, rhsErr := regexp.Compile(`(?i)(?:^|[^A-Za-z0-9_.])` + colExpr + `\s*=\s*` + qualExpr + `\s*\.\s*(` + identPart + `)(?:[^A-Za-z0-9_]|$)`)
			if lhsErr != nil || rhsErr != nil {
				continue
			}

			joinedCol := ""
			if sm := lhsRe.FindStringSubmatch(onRest); len(sm) >= 2 {
				joinedCol = unquoteIdent(sm[1])
			} else if sm := rhsRe.FindStringSubmatch(onRest); len(sm) >= 2 {
				joinedCol = unquoteIdent(sm[1])
			}
			if joinedCol == "" {
				continue
			}
			key := strings.ToLower(schema + "|" + table + "|" + joinedCol)
			if _, ok := seen[key]; ok {
				break
			}
			seen[key] = struct{}{}
			out = append(out, JoinLookupMatch{
				SchemaName:   schema,
				TableName:    table,
				JoinedColumn: joinedCol,
			})
			break
		}
	}
	return out
}
