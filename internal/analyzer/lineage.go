package analyzer

import (
	"strings"

	"tejonmap/internal/storage"
)

// MaskCrossDBReferences strips SQL comments and replaces cross-database object references
// (targeting databases other than currentDBName) with a neutral placeholder so local
// same-name tables are not falsely classified as local reads or writes.
func MaskCrossDBReferences(
	engine storage.EngineKind,
	sqlText string,
	currentDBName string,
	knownOtherDBs map[string]bool,
) string {
	cleaned := prepareSQLForAnalysis(engine, sqlText)
	if strings.TrimSpace(cleaned) == "" {
		return ""
	}
	neutral := blankStringLiteralsForEngine(engine, cleaned)
	if engine == storage.EnginePostgres {
		return neutral
	}

	type span struct{ start, end int }
	var masks []span

	// 1. Always mask 4-part linked-server references.
	var fourSpans [][2]int
	for _, m := range fourPartRe.FindAllStringSubmatchIndex(neutral, -1) {
		start, end := m[0], m[1]
		if hasDotBoundary(neutral, start, end) {
			continue
		}
		fourSpans = append(fourSpans, [2]int{start, end})
		masks = append(masks, span{start: start, end: end})
	}

	isMySQL := engine == storage.EngineMySQL || engine == storage.EngineMariaDB
	if isMySQL {
		for _, m := range twoPartRe.FindAllStringSubmatchIndex(neutral, -1) {
			start, end := m[0], m[1]
			if overlapsAny(start, end, fourSpans) || hasDotBoundary(neutral, start, end) {
				continue
			}
			targetDB := unquoteIdent(extractGroup(neutral, m, 1))
			if targetDB == "" || strings.EqualFold(targetDB, currentDBName) {
				continue
			}
			lowDB := strings.ToLower(strings.TrimSpace(targetDB))
			if knownOtherDBs[lowDB] || hasTSQLObjectRefContext(neutral, start) {
				masks = append(masks, span{start: start, end: end})
			}
		}
	} else if engine != storage.EnginePostgres {
		for _, m := range threePartRe.FindAllStringSubmatchIndex(neutral, -1) {
			start, end := m[0], m[1]
			if overlapsAny(start, end, fourSpans) || hasDotBoundary(neutral, start, end) {
				continue
			}
			targetDB := unquoteIdent(extractGroup(neutral, m, 1))
			if targetDB == "" || strings.EqualFold(targetDB, currentDBName) {
				continue
			}
			masks = append(masks, span{start: start, end: end})
		}
	}

	if len(masks) == 0 {
		return neutral
	}
	buf := []byte(neutral)
	for _, sp := range masks {
		const placeholder = "__tejon_crossdb__"
		for i := sp.start; i < sp.end && i < len(buf); i++ {
			if buf[i] == '\n' {
				continue
			}
			offset := i - sp.start
			if offset < len(placeholder) {
				buf[i] = placeholder[offset]
			} else {
				buf[i] = ' '
			}
		}
	}
	return string(buf)
}

// TableAccessForDB behaves like TableAccess but strips engine-appropriate comments and masks
// references to other databases so same-name local tables do not receive false reads/writes.
func TableAccessForDB(
	engine storage.EngineKind,
	definition string,
	currentDBName string,
	knownOtherDBs map[string]bool,
	objects []storage.DBObjectRecord,
) (reads, writes []storage.DBObjectRecord) {
	masked := MaskCrossDBReferences(engine, strings.ToValidUTF8(definition, ""), currentDBName, knownOtherDBs)
	return tableAccessCleaned(engine, masked, objects)
}

// TableAccess lists which catalog objects a routine definition reads and writes. It is static
// text analysis: SQL assembled at run time and synonyms are not followed.
func TableAccess(definition string, objects []storage.DBObjectRecord) (reads, writes []storage.DBObjectRecord) {
	masked := MaskCrossDBReferences(storage.EngineMSSQL, strings.ToValidUTF8(definition, ""), "", nil)
	return tableAccessCleaned(storage.EngineMSSQL, masked, objects)
}

func tableAccessCleaned(engine storage.EngineKind, cleaned string, objects []storage.DBObjectRecord) (reads, writes []storage.DBObjectRecord) {
	if strings.TrimSpace(cleaned) == "" || len(objects) == 0 {
		return nil, nil
	}
	stmts := splitSQLStatementsForEngine(engine, cleaned)
	if len(stmts) == 0 {
		return nil, nil
	}
	isPG := engine == storage.EnginePostgres
	nameCount := make(map[string]int, len(objects))
	for _, o := range objects {
		if isPG {
			nameCount[o.Name]++
		} else {
			nameCount[strings.ToLower(o.Name)]++
		}
	}
	type stmtMeta struct {
		text     string
		lower    string
		cteLower map[string]bool
		cteExact map[string]bool
	}
	metas := make([]stmtMeta, 0, len(stmts))
	for _, st := range stmts {
		cLow, cEx := extractCTENamesForEngine(engine, st)
		metas = append(metas, stmtMeta{
			text:     st,
			lower:    strings.ToLower(st),
			cteLower: cLow,
			cteExact: cEx,
		})
	}
	for _, o := range objects {
		if o.Name == "" {
			continue
		}
		key := strings.ToLower(o.Name)
		allowBare := nameCount[key] == 1
		if isPG {
			allowBare = nameCount[o.Name] == 1
		}
		matched := false
		isWrite := false
		for _, sm := range metas {
			if !strings.Contains(sm.lower, key) {
				continue
			}
			re, matchedSchema, ok := statementMatchesTable(engine, sm.text, o.SchemaName, o.Name, allowBare, sm.cteLower, sm.cteExact)
			if !ok {
				continue
			}
			matched = true
			if classifyRoutineAccessSingleStmt(engine, sm.text, matchedSchema, o.Name, "", re) == "WRITE" {
				isWrite = true
				break
			}
		}
		if !matched {
			continue
		}
		if isWrite {
			writes = append(writes, o)
		} else {
			reads = append(reads, o)
		}
	}
	return reads, writes
}

// Mentions reports whether text names ident as a whole word (bare, [bracketed] or "quoted").
func Mentions(text, ident string) bool {
	return ident != "" && strings.Contains(strings.ToLower(text), strings.ToLower(ident)) &&
		buildWordMatchRegex(ident).MatchString(text)
}
