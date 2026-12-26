package analyzer

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"tejonmap/internal/storage"
)

const (
	// MaxJoinParseBytes caps routine/query SQL scanned for JOIN extraction to keep inference responsive.
	MaxJoinParseBytes = 512 * 1024
	// MaxSQLCodeIdentifiers caps unique identifiers returned from pasted SQL code.
	MaxSQLCodeIdentifiers = 80
)

// TableJoinPair describes a concrete column-to-column join discovered in SQL text.
type TableJoinPair struct {
	LeftSchema  string
	LeftTable   string
	LeftColumn  string
	RightSchema string
	RightTable  string
	RightColumn string
	Snippet     string
}

// InferredRelation describes a declared, virtual, or inferred relationship between two tables in a database.
type InferredRelation struct {
	Key           string `json:"key"`
	DatabaseID    string `json:"database_id"`
	SrcObjectID   string `json:"src_object_id"`
	SrcObjectName string `json:"src_object_name"`
	SrcColumn     string `json:"src_column"`
	DstObjectID   string `json:"dst_object_id"`
	DstObjectName string `json:"dst_object_name"`
	DstColumn     string `json:"dst_column"`
	Source        string `json:"source"` // "fk" | "virtual" | "routine_join" | "query_join" | "pk_match" | "name_match"
	Confidence    string `json:"confidence"` // "high" | "medium"
	Evidence      string `json:"evidence"`
	JoinSnippet   string `json:"join_snippet,omitempty"`
	DependencyID  string `json:"dependency_id,omitempty"`
}

// InferRelationsInput provides database catalog slices for offline relationship inference.
type InferRelationsInput struct {
	Engine         storage.EngineKind
	ServerID       string
	Database       storage.DatabaseRecord
	Objects        []storage.DBObjectRecord
	Columns        []storage.ColumnRecord
	ForeignKeys    []storage.ForeignKeyRecord
	Routines       []storage.RoutineRecord
	SavedQueries   []storage.SavedQueryRecord
	Dependencies   []storage.CatalogDependencyRecord
	DismissedKeys  map[string]bool
	FocusObjectIDs map[string]bool
}

var (
	relKeyAffixTokens = map[string]bool{
		"id": true, "fk": true, "pk": true, "cod": true, "codigo": true, "code": true,
		"num": true, "nro": true, "key": true, "ref": true, "cd": true, "co": true, "nu": true,
	}
	relGenericNonLookupStems = map[string]bool{
		"id": true, "codigo": true, "code": true, "fecha": true, "date": true,
		"estado": true, "status": true, "activo": true, "active": true,
		"nombre": true, "name": true, "valor": true, "value": true, "tipo": true, "type": true,
		"orden": true, "version": true, "descripcion": true, "description": true,
	}
	relCommonTablePrefixes = []string{
		"tbl_", "tb_", "t_", "cat_", "dim_", "mae_", "maestro_", "cfg_", "sys_", "adm_",
	}

	fromTableClauseRe = regexp.MustCompile(`(?i)\bFROM\s+((?:` + identPart + `\s*\.\s*)?` + identPart + `)(?:\s+(?:AS\s+)?(` + identPart + `))?`)
	commaTableRe      = regexp.MustCompile(`(?i),\s*((?:` + identPart + `\s*\.\s*)?` + identPart + `)(?:\s+(?:AS\s+)?(` + identPart + `))?`)
	eqQualColPairRe   = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_.])(` + identPart + `)\s*\.\s*(` + identPart + `)\s*=\s*(` + identPart + `)\s*\.\s*(` + identPart + `)(?:[^\p{L}\p{N}_]|$)`)
	whereClauseRe     = regexp.MustCompile(`(?i)\bWHERE\b`)
	whereClauseStop   = regexp.MustCompile(`(?i)\b(?:GROUP\s+BY|ORDER\s+BY|HAVING|UNION|SELECT|INSERT|UPDATE|DELETE|MERGE|EXEC|EXECUTE|RETURN|END)\b|;`)
	sqlCodeIdentRe    = regexp.MustCompile(`(?:\[[^\]]+\]|"[^"]+"|` + "`[^`]+`" + `|[\p{L}_][\p{L}\p{N}_]*)(?:\s*\.\s*(?:\[[^\]]+\]|"[^"]+"|` + "`[^`]+`" + `|[\p{L}_][\p{L}\p{N}_]*)){0,2}`)

	sqlNoiseKeywords = map[string]bool{
		"select": true, "from": true, "where": true, "join": true, "inner": true, "left": true,
		"right": true, "full": true, "outer": true, "cross": true, "on": true, "and": true,
		"or": true, "not": true, "null": true, "as": true, "in": true, "is": true, "exec": true,
		"execute": true, "begin": true, "end": true, "declare": true, "set": true, "into": true,
		"values": true, "update": true, "delete": true, "insert": true, "merge": true, "create": true,
		"alter": true, "drop": true, "table": true, "procedure": true, "proc": true, "function": true,
		"view": true, "trigger": true, "group": true, "order": true, "by": true, "having": true,
		"top": true, "distinct": true, "case": true, "when": true, "then": true, "else": true,
		"union": true, "all": true, "with": true, "nolock": true, "asc": true, "desc": true,
		"limit": true, "offset": true, "return": true, "returns": true, "print": true, "exists": true,
		"between": true, "like": true, "count": true, "sum": true, "avg": true, "min": true, "max": true,
		"coalesce": true, "isnull": true, "cast": true, "convert": true, "getdate": true, "now": true,
		"int": true, "integer": true, "bigint": true, "smallint": true, "tinyint": true, "bit": true,
		"varchar": true, "nvarchar": true, "char": true, "nchar": true, "text": true, "ntext": true,
		"datetime": true, "datetime2": true, "date": true, "time": true, "timestamp": true,
		"decimal": true, "numeric": true, "float": true, "real": true, "money": true, "boolean": true,
		"dbo": true, "public": true, "sys": true, "information_schema": true, "true": true, "false": true,
		"error": true, "line": true, "msg": true, "level": true, "state": true, "invalid": true,
		"object": true, "column": true, "name": true, "sql": true,
	}
)

// CanonicalRelationKey returns a deterministic lowercase key for a column-to-column relation.
func CanonicalRelationKey(dbID, srcObjID, srcCol, dstObjID, dstCol string) string {
	return strings.ToLower(strings.TrimSpace(dbID) + "|" + strings.TrimSpace(srcObjID) + "|" + strings.TrimSpace(srcCol) + "|" + strings.TrimSpace(dstObjID) + "|" + strings.TrimSpace(dstCol))
}

func splitIdentTokens(name string) []string {
	var tokens []string
	var cur []rune
	runes := []rune(strings.TrimSpace(name))
	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && len(cur) > 0 {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return tokens
}

// ExtractLookupStems derives candidate catalog table stems from an ID/code column name
// (e.g. "IdAplicacion", "app_id", "cod_tipo_cliente" -> ["aplicacion", ...]).
func ExtractLookupStems(colName string) []string {
	tokens := splitIdentTokens(colName)
	if len(tokens) < 2 {
		return nil
	}
	hasKeyAffix := false
	core := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if relKeyAffixTokens[tok] {
			hasKeyAffix = true
			continue
		}
		core = append(core, tok)
	}
	if !hasKeyAffix || len(core) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	var stems []string
	addStem := func(s string) {
		s = strings.TrimSpace(strings.ToLower(s))
		if len([]rune(s)) < 3 || relGenericNonLookupStems[s] {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		stems = append(stems, s)
	}

	joined := strings.Join(core, "")
	underscored := strings.Join(core, "_")
	addStem(joined)
	if underscored != joined {
		addStem(underscored)
	}
	if len(core) > 1 {
		addStem(core[0])
		addStem(core[len(core)-1])
	}
	return stems
}

func stemVariants(stem string) []string {
	variants := []string{stem}
	if strings.HasSuffix(stem, "s") && len(stem) > 3 {
		variants = append(variants, strings.TrimSuffix(stem, "s"))
	} else {
		variants = append(variants, stem+"s")
	}
	if strings.HasSuffix(stem, "es") && len(stem) > 4 {
		variants = append(variants, strings.TrimSuffix(stem, "es"))
	} else {
		variants = append(variants, stem+"es")
	}
	if strings.HasSuffix(stem, "y") && len(stem) > 3 {
		variants = append(variants, strings.TrimSuffix(stem, "y")+"ies")
	}
	if strings.HasSuffix(stem, "ies") && len(stem) > 4 {
		variants = append(variants, strings.TrimSuffix(stem, "ies")+"y")
	}
	return variants
}

func normalizeTableNameForLookup(tableName string) string {
	lower := strings.ToLower(strings.TrimSpace(tableName))
	for _, p := range relCommonTablePrefixes {
		if strings.HasPrefix(lower, p) && len(lower) > len(p)+2 {
			lower = strings.TrimPrefix(lower, p)
			break
		}
	}
	return lower
}

// TableMatchesLookupStems reports whether tableName matches any candidate lookup stem (singular/plural).
func TableMatchesLookupStems(tableName string, stems []string) bool {
	norm := normalizeTableNameForLookup(tableName)
	compact := strings.ReplaceAll(norm, "_", "")
	for _, stem := range stems {
		for _, v := range stemVariants(stem) {
			if norm == v || compact == v {
				return true
			}
		}
	}
	return false
}

// ExtractAllTableJoinPairsForEngine extracts column-to-column join pairs with dialect awareness.
func ExtractAllTableJoinPairsForEngine(engine storage.EngineKind, sqlText string) []TableJoinPair {
	pairs, _ := ExtractAllTableJoinPairsForEngineWithInfo(engine, sqlText)
	return pairs
}

// ExtractAllTableJoinPairs extracts column-to-column join pairs from explicit JOIN ... ON
// clauses and legacy comma-join WHERE clauses in comment-stripped SQL.
func ExtractAllTableJoinPairs(sqlText string) []TableJoinPair {
	pairs, _ := ExtractAllTableJoinPairsForEngineWithInfo("", sqlText)
	return pairs
}

// ExtractAllTableJoinPairsWithInfo behaves like ExtractAllTableJoinPairs while enforcing
// MaxJoinParseBytes (valid UTF-8 boundary) and isolating table aliases per SQL statement.
func ExtractAllTableJoinPairsWithInfo(sqlText string) ([]TableJoinPair, bool) {
	return ExtractAllTableJoinPairsForEngineWithInfo("", sqlText)
}

// ExtractAllTableJoinPairsForEngineWithInfo behaves like ExtractAllTableJoinPairsWithInfo
// with engine-aware comment stripping, PostgreSQL routine body unwrapping, and string escaping.
func ExtractAllTableJoinPairsForEngineWithInfo(engine storage.EngineKind, sqlText string) ([]TableJoinPair, bool) {
	s := strings.ToValidUTF8(sqlText, "")
	truncated := false
	if len(s) > MaxJoinParseBytes {
		cut := MaxJoinParseBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
		truncated = true
	}
	cleaned := prepareSQLForAnalysis(engine, s)
	if strings.TrimSpace(cleaned) == "" {
		return nil, truncated
	}

	type tableRef struct {
		schema string
		table  string
	}
	seen := make(map[string]struct{})
	out := make([]TableJoinPair, 0)

	for _, stmt := range splitSQLStatementsForEngine(engine, cleaned) {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		stmtNeutral := blankStringLiteralsForEngine(engine, stmt)
		aliasMap := make(map[string]tableRef)
		registerAlias := func(rawTable, rawAlias string) {
			schema, table := splitSchemaTable(strings.TrimSpace(rawTable))
			if table == "" {
				return
			}
			ref := tableRef{schema: schema, table: table}
			aliasMap[strings.ToLower(table)] = ref
			if cand := unquoteIdent(strings.TrimSpace(rawAlias)); cand != "" && !joinStopWord[strings.ToUpper(cand)] {
				aliasMap[strings.ToLower(cand)] = ref
			}
		}

		// Collect FROM tables (including legacy comma-separated FROM t1 a, t2 b).
		for _, m := range fromTableClauseRe.FindAllStringSubmatchIndex(stmtNeutral, -1) {
			rawTbl := stmtNeutral[m[2]:m[3]]
			rawAlias := ""
			if m[4] >= 0 && m[5] >= 0 {
				rawAlias = stmtNeutral[m[4]:m[5]]
			}
			registerAlias(rawTbl, rawAlias)

			tail := stmtNeutral[m[1]:]
			if stop := onClauseStop.FindStringIndex(tail); stop != nil {
				tail = tail[:stop[0]]
			}
			if len(tail) > 400 {
				tail = tail[:400]
			}
			for _, cm := range commaTableRe.FindAllStringSubmatch(tail, -1) {
				if len(cm) >= 2 {
					a := ""
					if len(cm) >= 3 {
						a = cm[2]
					}
					registerAlias(cm[1], a)
				}
			}
		}

		// Collect JOIN tables and their ON conditions.
		joinMatches := joinClauseRe.FindAllStringSubmatchIndex(stmtNeutral, -1)
		for _, m := range joinMatches {
			rawTbl := stmtNeutral[m[2]:m[3]]
			rawAlias := ""
			if m[4] >= 0 && m[5] >= 0 {
				rawAlias = stmtNeutral[m[4]:m[5]]
			}
			registerAlias(rawTbl, rawAlias)
		}

		if len(aliasMap) < 2 {
			continue
		}

		addPair := func(q1, c1, q2, c2, snippet string) {
			r1, ok1 := aliasMap[strings.ToLower(unquoteIdent(q1))]
			r2, ok2 := aliasMap[strings.ToLower(unquoteIdent(q2))]
			if !ok1 || !ok2 {
				return
			}
			if strings.EqualFold(r1.table, r2.table) && strings.EqualFold(r1.schema, r2.schema) {
				return
			}
			col1 := unquoteIdent(strings.TrimSpace(c1))
			col2 := unquoteIdent(strings.TrimSpace(c2))
			if col1 == "" || col2 == "" {
				return
			}
			k1 := strings.ToLower(r1.schema + "." + r1.table + "." + col1)
			k2 := strings.ToLower(r2.schema + "." + r2.table + "." + col2)
			pairKey := k1 + "=" + k2
			if k2 < k1 {
				pairKey = k2 + "=" + k1
			}
			if _, dup := seen[pairKey]; dup {
				return
			}
			seen[pairKey] = struct{}{}
			out = append(out, TableJoinPair{
				LeftSchema:  r1.schema,
				LeftTable:   r1.table,
				LeftColumn:  col1,
				RightSchema: r2.schema,
				RightTable:  r2.table,
				RightColumn: col2,
				Snippet:     collapseSnippet(snippet, 160),
			})
		}

		// Pass 1: explicit JOIN ... ON clauses.
		for _, m := range joinMatches {
			rawTbl := strings.TrimSpace(stmt[m[2]:m[3]])
			rawAlias := ""
			if m[4] >= 0 && m[5] >= 0 {
				cand := unquoteIdent(strings.TrimSpace(stmt[m[4]:m[5]]))
				if !joinStopWord[strings.ToUpper(cand)] {
					rawAlias = cand
				}
			}
			onEnd := len(stmtNeutral)
			onRestNeutral := stmtNeutral[m[1]:onEnd]
			if stopLoc := onClauseStop.FindStringIndex(onRestNeutral); stopLoc != nil {
				onRestNeutral = onRestNeutral[:stopLoc[0]]
			}
			if len(onRestNeutral) > 500 {
				onRestNeutral = onRestNeutral[:500]
			}
			onRestOrig := stmt[m[1] : m[1]+len(onRestNeutral)]
			header := "JOIN " + rawTbl
			if rawAlias != "" {
				header += " " + rawAlias
			}
			snippet := header + " ON " + strings.TrimSpace(onRestOrig)
			for _, eq := range eqQualColPairRe.FindAllStringSubmatch(onRestNeutral, -1) {
				if len(eq) >= 5 {
					addPair(eq[1], eq[2], eq[3], eq[4], snippet)
				}
			}
		}

		// Pass 2: legacy comma-join WHERE clauses.
		for _, wm := range whereClauseRe.FindAllStringIndex(stmtNeutral, -1) {
			rest := stmtNeutral[wm[1]:]
			if stop := whereClauseStop.FindStringIndex(rest); stop != nil {
				rest = rest[:stop[0]]
			}
			if len(rest) > 500 {
				rest = rest[:500]
			}
			for _, eq := range eqQualColPairRe.FindAllStringSubmatch(rest, -1) {
				if len(eq) >= 5 {
					snip := fmt.Sprintf("WHERE %s.%s = %s.%s", unquoteIdent(eq[1]), unquoteIdent(eq[2]), unquoteIdent(eq[3]), unquoteIdent(eq[4]))
					addPair(eq[1], eq[2], eq[3], eq[4], snip)
				}
			}
		}
	}

	if len(out) == 0 {
		return nil, truncated
	}
	return out, truncated
}

func collapseSnippet(raw string, maxLen int) string {
	neutralized := neutralizeJoinLiterals(raw)
	compact := strings.Join(strings.Fields(strings.TrimSpace(neutralized)), " ")
	if maxLen > 3 && len(compact) > maxLen {
		return compact[:maxLen-3] + "..."
	}
	return compact
}

// neutralizeJoinLiterals replaces SQL string, dollar-quoted, hex, and standalone numeric literals
// with '?' so JOIN snippets never leak business/secret values while preserving SQL identifiers.
func neutralizeJoinLiterals(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw))
	n := len(raw)

	isIdentChar := func(ch byte) bool {
		return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '$'
	}
	isPrevComparisonOp := func(out string) bool {
		t := strings.TrimRight(out, " \t\r\n")
		if t == "" {
			return false
		}
		last := t[len(t)-1]
		if last == '=' || last == '<' || last == '>' || last == ',' || last == '(' {
			return true
		}
		up := strings.ToUpper(t)
		for _, kw := range []string{"LIKE", "ILIKE", "IN", "IS"} {
			if strings.HasSuffix(up, kw) {
				if len(up) == len(kw) || !isIdentChar(up[len(up)-len(kw)-1]) {
					return true
				}
			}
		}
		return false
	}

	i := 0
	for i < n {
		ch := raw[i]

		// Typed single-quoted string literals: N'...', E'...', X'...', B'...'
		if (ch == 'N' || ch == 'n' || ch == 'E' || ch == 'e' || ch == 'X' || ch == 'x' || ch == 'B' || ch == 'b') &&
			i+1 < n && raw[i+1] == '\'' && (i == 0 || !isIdentChar(raw[i-1])) {
			i++
			ch = raw[i]
		}

		// Single-quoted string literal
		if ch == '\'' {
			i++
			for i < n {
				if raw[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if raw[i] == '\'' {
					if i+1 < n && raw[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteByte('?')
			continue
		}

		// PostgreSQL dollar-quoted literal: $$...$$ or $tag$...$tag$
		if ch == '$' {
			if tag, ok := parseJoinDollarTag(raw[i:]); ok {
				bodyStart := i + len(tag)
				if endIdx := strings.Index(raw[bodyStart:], tag); endIdx >= 0 {
					i = bodyStart + endIdx + len(tag)
				} else {
					i = n
				}
				b.WriteByte('?')
				continue
			}
		}

		// Double-quoted literal in comparison position (not adjacent to '.' like "schema"."table")
		if ch == '"' {
			prevNonSpace := byte(0)
			for p := i - 1; p >= 0; p-- {
				if raw[p] != ' ' && raw[p] != '\t' && raw[p] != '\r' && raw[p] != '\n' {
					prevNonSpace = raw[p]
					break
				}
			}
			j := i + 1
			for j < n {
				if raw[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if raw[j] == '"' {
					if j+1 < n && raw[j+1] == '"' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			nextNonSpace := byte(0)
			for q := j; q < n; q++ {
				if raw[q] != ' ' && raw[q] != '\t' && raw[q] != '\r' && raw[q] != '\n' {
					nextNonSpace = raw[q]
					break
				}
			}
			if prevNonSpace != '.' && nextNonSpace != '.' && isPrevComparisonOp(b.String()) {
				b.WriteByte('?')
			} else {
				b.WriteString(raw[i:j])
			}
			i = j
			continue
		}

		// Standalone hex (0x...) or numeric literal (not attached to an identifier char)
		if ch >= '0' && ch <= '9' && (i == 0 || !isIdentChar(raw[i-1])) {
			j := i
			if ch == '0' && i+2 < n && (raw[i+1] == 'x' || raw[i+1] == 'X') {
				j += 2
				for j < n && ((raw[j] >= '0' && raw[j] <= '9') || (raw[j] >= 'a' && raw[j] <= 'f') || (raw[j] >= 'A' && raw[j] <= 'F')) {
					j++
				}
			} else {
				for j < n && raw[j] >= '0' && raw[j] <= '9' {
					j++
				}
				if j+1 < n && raw[j] == '.' && raw[j+1] >= '0' && raw[j+1] <= '9' {
					j++
					for j < n && raw[j] >= '0' && raw[j] <= '9' {
						j++
					}
				}
			}
			if j < n && isIdentChar(raw[j]) {
				// Part of an identifier starting with digits (e.g., 2024_ventas): keep intact.
				for j < n && isIdentChar(raw[j]) {
					j++
				}
				b.WriteString(raw[i:j])
			} else {
				b.WriteByte('?')
			}
			i = j
			continue
		}

		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func parseJoinDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	for i := 1; i < len(s); i++ {
		ch := s[i]
		if ch == '$' {
			return s[:i+1], true
		}
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
			return "", false
		}
		if i > 32 {
			return "", false
		}
	}
	return "", false
}

// ExtractSQLCodeIdentifiers extracts deduplicated table/routine/column identifiers from pasted SQL or source code.
func ExtractSQLCodeIdentifiers(raw string) []string {
	idents, _ := ExtractSQLCodeIdentifiersWithStats(raw)
	return idents
}

// ExtractSQLCodeIdentifiersWithStats extracts up to MaxSQLCodeIdentifiers unique identifiers
// while also returning the total count of unique non-noise identifiers found.
func ExtractSQLCodeIdentifiersWithStats(raw string) ([]string, int) {
	cleaned := blankStringLiterals(StripSQLComments(strings.ToValidUTF8(raw, "")))
	if strings.TrimSpace(cleaned) == "" {
		return nil, 0
	}
	matches := sqlCodeIdentRe.FindAllString(cleaned, -1)
	if len(matches) == 0 {
		return nil, 0
	}
	seen := make(map[string]struct{}, len(matches))
	out := make([]string, 0, min(len(matches), MaxSQLCodeIdentifiers))
	totalUnique := 0
	add := func(tok string) {
		clean := strings.TrimSpace(tok)
		if len([]rune(clean)) < 3 {
			return
		}
		low := strings.ToLower(clean)
		if sqlNoiseKeywords[low] {
			return
		}
		if _, ok := seen[low]; ok {
			return
		}
		seen[low] = struct{}{}
		totalUnique++
		if len(out) < MaxSQLCodeIdentifiers {
			out = append(out, clean)
		}
	}
	for _, m := range matches {
		parts := strings.Split(m, ".")
		cleanParts := make([]string, 0, len(parts))
		for _, p := range parts {
			u := unquoteIdent(strings.TrimSpace(p))
			if u != "" {
				cleanParts = append(cleanParts, u)
			}
		}
		if len(cleanParts) == 0 {
			continue
		}
		if len(cleanParts) >= 2 {
			add(strings.Join(cleanParts[len(cleanParts)-2:], "."))
		}
		for _, cp := range cleanParts {
			add(cp)
		}
	}
	return out, totalUnique
}

// InferDatabaseRelations computes declared, virtual, and inferred relationships for one database.
func InferDatabaseRelations(in InferRelationsInput) []InferredRelation {
	rels, _ := InferDatabaseRelationsWithWarnings(in)
	return rels
}

// InferDatabaseRelationsWithWarnings computes relationships using O(1) lookup maps and returns
// warnings when any routine or query SQL exceeded MaxJoinParseBytes.
func InferDatabaseRelationsWithWarnings(in InferRelationsInput) ([]InferredRelation, []string) {
	if len(in.Objects) == 0 {
		return nil, nil
	}

	objByID := make(map[string]storage.DBObjectRecord, len(in.Objects))
	objBySchemaName := make(map[string]storage.DBObjectRecord, len(in.Objects))
	objByName := make(map[string]storage.DBObjectRecord, len(in.Objects))
	objects := make([]storage.DBObjectRecord, 0, len(in.Objects))
	for _, o := range in.Objects {
		if o.ParentObjectID != "" || o.ID == "" {
			continue
		}
		objByID[o.ID] = o
		objects = append(objects, o)
		lowName := strings.ToLower(o.Name)
		lowSchema := strings.ToLower(o.SchemaName)
		sk := lowSchema + "|" + lowName
		if _, exists := objBySchemaName[sk]; !exists {
			objBySchemaName[sk] = o
		}
		if _, exists := objByName[lowName]; !exists {
			objByName[lowName] = o
		}
	}
	if len(objects) == 0 {
		return nil, nil
	}

	colsByObj := make(map[string][]storage.ColumnRecord)
	colByObjLower := make(map[string]map[string]storage.ColumnRecord)
	pkColsByObj := make(map[string][]storage.ColumnRecord)
	for _, c := range in.Columns {
		if _, ok := objByID[c.ObjectID]; !ok {
			continue
		}
		colsByObj[c.ObjectID] = append(colsByObj[c.ObjectID], c)
		m, exists := colByObjLower[c.ObjectID]
		if !exists {
			m = make(map[string]storage.ColumnRecord)
			colByObjLower[c.ObjectID] = m
		}
		m[strings.ToLower(c.Name)] = c
		if c.IsPK {
			pkColsByObj[c.ObjectID] = append(pkColsByObj[c.ObjectID], c)
		}
	}

	resolveObj := func(schema, table string) (storage.DBObjectRecord, bool) {
		lowName := strings.ToLower(table)
		if schema != "" {
			if o, ok := objBySchemaName[strings.ToLower(schema)+"|"+lowName]; ok {
				return o, true
			}
		}
		o, ok := objByName[lowName]
		return o, ok
	}

	inFocus := func(srcID, dstID string) bool {
		if len(in.FocusObjectIDs) == 0 {
			return true
		}
		return in.FocusObjectIDs[srcID] || in.FocusObjectIDs[dstID]
	}

	seenUndirected := make(map[string]struct{})
	out := make([]InferredRelation, 0)
	addRel := func(srcObj storage.DBObjectRecord, srcCol string, dstObj storage.DBObjectRecord, dstCol, source, confidence, evidence, snippet, depID string) {
		if srcObj.ID == "" || dstObj.ID == "" || srcObj.ID == dstObj.ID {
			return
		}
		if !inFocus(srcObj.ID, dstObj.ID) {
			return
		}
		key := CanonicalRelationKey(in.Database.ID, srcObj.ID, srcCol, dstObj.ID, dstCol)
		revKey := CanonicalRelationKey(in.Database.ID, dstObj.ID, dstCol, srcObj.ID, srcCol)
		if source != "fk" && source != "virtual" {
			if in.DismissedKeys[key] || in.DismissedKeys[revKey] {
				return
			}
		}
		undirected := key
		if revKey < undirected {
			undirected = revKey
		}
		if _, dup := seenUndirected[undirected]; dup {
			return
		}
		seenUndirected[undirected] = struct{}{}
		out = append(out, InferredRelation{
			Key:           key,
			DatabaseID:    in.Database.ID,
			SrcObjectID:   srcObj.ID,
			SrcObjectName: storage.QualifiedObjectName(srcObj.SchemaName, srcObj.Name),
			SrcColumn:     srcCol,
			DstObjectID:   dstObj.ID,
			DstObjectName: storage.QualifiedObjectName(dstObj.SchemaName, dstObj.Name),
			DstColumn:     dstCol,
			Source:        source,
			Confidence:    confidence,
			Evidence:      strings.TrimSpace(evidence),
			JoinSnippet:   strings.TrimSpace(snippet),
			DependencyID:  depID,
		})
	}

	// 1. Declared Foreign Keys (highest priority).
	for _, fk := range in.ForeignKeys {
		srcObj, ok1 := objByID[fk.SrcObjectID]
		dstObj, ok2 := objByID[fk.DstObjectID]
		if !ok1 || !ok2 {
			continue
		}
		addRel(srcObj, fk.SrcColumn, dstObj, fk.DstColumn, "fk", "high", fk.ConstraintName, "", "")
	}

	// 2. Confirmed Virtual Relations & Logbook Column/Object Dependencies.
	for _, dep := range in.Dependencies {
		sk := strings.ToLower(strings.TrimSpace(dep.SourceKind))
		tk := strings.ToLower(strings.TrimSpace(dep.TargetKind))
		if (sk != "column" && sk != "object") || (tk != "column" && tk != "object") {
			continue
		}
		sp, okS := storage.ParseAnnotationKey(sk, dep.SourceKey)
		tp, okT := storage.ParseAnnotationKey(tk, dep.TargetKey)
		if !okS || !okT {
			continue
		}
		if in.ServerID != "" && (!strings.EqualFold(sp.ServerID, in.ServerID) || !strings.EqualFold(tp.ServerID, in.ServerID)) {
			continue
		}
		if in.Database.Name != "" && (!strings.EqualFold(sp.DatabaseName, in.Database.Name) || !strings.EqualFold(tp.DatabaseName, in.Database.Name)) {
			continue
		}
		srcObj, ok1 := resolveObj(sp.SchemaName, sp.ObjectOrRoutine)
		dstObj, ok2 := resolveObj(tp.SchemaName, tp.ObjectOrRoutine)
		if !ok1 || !ok2 {
			continue
		}
		ev := strings.TrimSpace(dep.Notes)
		if ev == "" {
			ev = "Relación virtual confirmada"
		}
		addRel(srcObj, sp.ColumnName, dstObj, tp.ColumnName, "virtual", "high", ev, "", dep.ID)
	}

	// Helper to orient a join pair as child(non-PK) -> parent(PK).
	addJoinPair := func(jp TableJoinPair, source, evidence string) {
		leftObj, okL := resolveObj(jp.LeftSchema, jp.LeftTable)
		rightObj, okR := resolveObj(jp.RightSchema, jp.RightTable)
		if !okL || !okR || leftObj.ID == rightObj.ID {
			return
		}
		leftCol, hasL := colByObjLower[leftObj.ID][strings.ToLower(jp.LeftColumn)]
		rightCol, hasR := colByObjLower[rightObj.ID][strings.ToLower(jp.RightColumn)]
		if !hasL || !hasR {
			return
		}
		if leftCol.IsPK && !rightCol.IsPK {
			addRel(rightObj, rightCol.Name, leftObj, leftCol.Name, source, "high", evidence, jp.Snippet, "")
			return
		}
		addRel(leftObj, leftCol.Name, rightObj, rightCol.Name, source, "high", evidence, jp.Snippet, "")
	}

	var warnings []string
	seenWarn := make(map[string]struct{})
	addWarn := func(w string) {
		if w == "" {
			return
		}
		if _, dup := seenWarn[w]; dup {
			return
		}
		seenWarn[w] = struct{}{}
		warnings = append(warnings, w)
	}
	maxJoinKB := strconv.Itoa(MaxJoinParseBytes / 1024)

	// 3. Real JOINs in Routines (SPs, Functions, Triggers).
	for _, rt := range in.Routines {
		if strings.TrimSpace(rt.Definition) == "" {
			continue
		}
		pairs, truncated := ExtractAllTableJoinPairsForEngineWithInfo(in.Engine, rt.Definition)
		rtName := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
		if truncated {
			addWarn("join_parse_truncated|" + rtName + "|" + maxJoinKB)
		}
		if len(pairs) == 0 {
			continue
		}
		for _, jp := range pairs {
			addJoinPair(jp, "routine_join", "JOIN en "+rtName)
		}
	}

	// 4. Real JOINs in Saved Queries.
	for _, sq := range in.SavedQueries {
		if strings.TrimSpace(sq.SQLText) == "" {
			continue
		}
		if sq.ServerID != "" && in.ServerID != "" && sq.ServerID != in.ServerID {
			continue
		}
		if sq.DatabaseID != "" && in.Database.ID != "" && sq.DatabaseID != in.Database.ID {
			continue
		}
		if sq.DatabaseID == "" && sq.DatabaseName != "" && in.Database.Name != "" && !strings.EqualFold(sq.DatabaseName, in.Database.Name) {
			continue
		}
		pairs, truncated := ExtractAllTableJoinPairsForEngineWithInfo(in.Engine, sq.SQLText)
		if truncated {
			label := strings.TrimSpace(sq.Title)
			if label == "" {
				label = sq.ID
			}
			addWarn("join_parse_truncated|" + label + "|" + maxJoinKB)
		}
		if len(pairs) == 0 {
			continue
		}
		ev := "JOIN en consulta"
		if strings.TrimSpace(sq.Title) != "" {
			ev = "JOIN en consulta: " + strings.TrimSpace(sq.Title)
		}
		for _, jp := range pairs {
			addJoinPair(jp, "query_join", ev)
		}
	}

	// 5. Exact matching single-column PK across tables in the same database.
	type pkTarget struct {
		obj storage.DBObjectRecord
		col storage.ColumnRecord
	}
	pkByColLower := make(map[string][]pkTarget)
	singlePKByLookupKey := make(map[string][]pkTarget)
	for _, o := range objects {
		pks := pkColsByObj[o.ID]
		if len(pks) != 1 {
			continue
		}
		pk := pks[0]
		tgt := pkTarget{obj: o, col: pk}
		norm := normalizeTableNameForLookup(o.Name)
		if norm != "" {
			singlePKByLookupKey[norm] = append(singlePKByLookupKey[norm], tgt)
			if compact := strings.ReplaceAll(norm, "_", ""); compact != norm && compact != "" {
				singlePKByLookupKey[compact] = append(singlePKByLookupKey[compact], tgt)
			}
		}
		low := strings.ToLower(strings.TrimSpace(pk.Name))
		if len([]rune(low)) < 3 || relGenericNonLookupStems[low] {
			continue
		}
		pkByColLower[low] = append(pkByColLower[low], tgt)
	}
	for _, srcObj := range objects {
		for _, c := range colsByObj[srcObj.ID] {
			if c.IsPK {
				continue
			}
			low := strings.ToLower(strings.TrimSpace(c.Name))
			targets := pkByColLower[low]
			if len(targets) == 0 || len(targets) > 3 {
				// Avoid noisy fan-out when >3 tables share the same PK column name.
				continue
			}
			for _, tgt := range targets {
				if tgt.obj.ID == srcObj.ID {
					continue
				}
				if !compatibleColumnTypeFamilyStrict(c.DataType, tgt.col.DataType) {
					continue
				}
				addRel(srcObj, c.Name, tgt.obj, tgt.col.Name, "pk_match", "medium", "PK coincidente", "", "")
			}
		}
	}

	// 6. Key-affix column stem matching a catalog table with a single PK (O(1) map lookup).
	for _, srcObj := range objects {
		for _, c := range colsByObj[srcObj.ID] {
			if c.IsPK {
				continue
			}
			stems := ExtractLookupStems(c.Name)
			if len(stems) == 0 {
				continue
			}
			seenDst := make(map[string]struct{})
			for _, stem := range stems {
				for _, v := range stemVariants(stem) {
					for _, tgt := range singlePKByLookupKey[v] {
						if tgt.obj.ID == srcObj.ID {
							continue
						}
						if _, dup := seenDst[tgt.obj.ID]; dup {
							continue
						}
						seenDst[tgt.obj.ID] = struct{}{}
						if !inFocus(srcObj.ID, tgt.obj.ID) {
							continue
						}
						if !compatibleColumnTypeFamily(c.DataType, tgt.col.DataType) {
							continue
						}
						addRel(srcObj, c.Name, tgt.obj, tgt.col.Name, "name_match", "medium", "Nombre de columna/tabla", "", "")
					}
				}
			}
		}
	}

	sourceRank := func(s string) int {
		switch s {
		case "fk":
			return 0
		case "virtual":
			return 1
		case "routine_join":
			return 2
		case "query_join":
			return 3
		case "pk_match":
			return 4
		case "name_match":
			return 5
		default:
			return 9
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := sourceRank(out[i].Source), sourceRank(out[j].Source)
		if ri != rj {
			return ri < rj
		}
		if out[i].SrcObjectName != out[j].SrcObjectName {
			return out[i].SrcObjectName < out[j].SrcObjectName
		}
		if out[i].DstObjectName != out[j].DstObjectName {
			return out[i].DstObjectName < out[j].DstObjectName
		}
		return out[i].SrcColumn < out[j].SrcColumn
	})
	return out, warnings
}

func columnTypeFamily(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return ""
	}
	switch {
	case strings.Contains(low, "int") || strings.Contains(low, "serial") || strings.Contains(low, "numeric") || strings.Contains(low, "decimal"):
		return "num"
	case strings.Contains(low, "char") || strings.Contains(low, "text") || strings.Contains(low, "string"):
		return "str"
	case strings.Contains(low, "uuid") || strings.Contains(low, "uniqueidentifier"):
		return "uuid"
	default:
		return low
	}
}

func compatibleColumnTypeFamily(a, b string) bool {
	fa, fb := columnTypeFamily(a), columnTypeFamily(b)
	if fa == "" || fb == "" {
		return true
	}
	return fa == fb
}

func compatibleColumnTypeFamilyStrict(a, b string) bool {
	fa, fb := columnTypeFamily(a), columnTypeFamily(b)
	if fa == "" && fb == "" {
		return true
	}
	if fa == "" || fb == "" {
		return false
	}
	return fa == fb
}
