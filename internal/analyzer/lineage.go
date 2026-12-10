package analyzer

import (
	"strings"

	"tejonmap/internal/storage"
)

// TableAccess lists which catalog objects a routine definition reads and writes. It is static
// text analysis: SQL assembled at run time and synonyms are not followed.
func TableAccess(definition string, objects []storage.DBObjectRecord) (reads, writes []storage.DBObjectRecord) {
	cleaned := StripSQLComments(definition)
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
