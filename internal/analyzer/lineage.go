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
	cleaned := StripSQLCommentsForEngine(engine, sqlText)
	if strings.TrimSpace(cleaned) == "" || engine == storage.EnginePostgres {
		return cleaned
	}
	neutral := blankStringLiterals(cleaned)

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
	masked := MaskCrossDBReferences(engine, definition, currentDBName, knownOtherDBs)
	return tableAccessCleaned(masked, objects)
}

// TableAccess lists which catalog objects a routine definition reads and writes. It is static
// text analysis: SQL assembled at run time and synonyms are not followed.
func TableAccess(definition string, objects []storage.DBObjectRecord) (reads, writes []storage.DBObjectRecord) {
	cleaned := StripSQLComments(definition)
	return tableAccessCleaned(cleaned, objects)
}

func tableAccessCleaned(cleaned string, objects []storage.DBObjectRecord) (reads, writes []storage.DBObjectRecord) {
	lower := strings.ToLower(cleaned)
	nameCount := make(map[string]int, len(objects))
	for _, o := range objects {
		nameCount[strings.ToLower(o.Name)]++
	}
	for _, o := range objects {
		name := strings.ToLower(o.Name)
		if name == "" || !strings.Contains(lower, name) {
			continue
		}
		schema := o.SchemaName
		re := buildTableMatchRegex(schema, o.Name)
		if !re.MatchString(cleaned) {
			if nameCount[name] != 1 { // a bare name is ambiguous when two schemas share it
				continue
			}
			schema = ""
			if re = buildTableMatchRegex("", o.Name); !re.MatchString(cleaned) {
				continue
			}
		}
		if classifyRoutineAccess(cleaned, schema, o.Name, "", re) == "WRITE" {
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
