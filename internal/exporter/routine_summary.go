package exporter

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

// RoutineSummary holds a compact, offline-extracted summary of a stored procedure, function, or trigger.
type RoutineSummary struct {
	TablesRead     []string `json:"tables_read,omitempty"`
	TablesWritten  []string `json:"tables_written,omitempty"`
	CalledRoutines []string `json:"called_routines,omitempty"`
	HasDynamicSQL  bool     `json:"has_dynamic_sql,omitempty"`
	JoinPatterns   []string `json:"join_patterns,omitempty"`
	LineCount      int      `json:"line_count,omitempty"`
	IsEncrypted    bool     `json:"is_encrypted,omitempty"`
}

const summaryIdentPart = "(?:`[^`]+`|\\[[^\\]]+\\]|\"[^\"]+\"|[A-Za-z_][A-Za-z0-9_$]*)"
const summaryQualIdent = summaryIdentPart + `(?:\s*\.\s*` + summaryIdentPart + `){0,2}`

var (
	summaryWriteRe = regexp.MustCompile(`(?i)\b(?:INSERT\s+(?:INTO\s+)?|UPDATE\s+|DELETE\s+(?:FROM\s+)?|MERGE\s+(?:INTO\s+)?|TRUNCATE\s+TABLE\s+)(` + summaryQualIdent + `)`)
	summaryReadRe  = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+(` + summaryQualIdent + `)`)
	summarySkipTbl = map[string]struct{}{
		"select": {}, "set": {}, "values": {}, "where": {}, "dual": {}, "inserted": {}, "deleted": {},
		"openquery": {}, "openrowset": {}, "unnest": {}, "generate_series": {}, "lateral": {}, "only": {},
		"table": {}, "into": {}, "as": {}, "on": {}, "top": {}, "distinct": {},
	}
)

func cleanSummaryTableIdent(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "(") {
		return ""
	}
	parts := strings.Split(s, ".")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len(p) >= 2 {
			if (p[0] == '[' && p[len(p)-1] == ']') || (p[0] == '"' && p[len(p)-1] == '"') || (p[0] == '`' && p[len(p)-1] == '`') {
				p = p[1 : len(p)-1]
			}
		}
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return ""
	}
	last := strings.ToLower(cleaned[len(cleaned)-1])
	if _, skip := summarySkipTbl[last]; skip {
		return ""
	}
	return strings.Join(cleaned, ".")
}

func summarizeRoutine(engine storage.EngineKind, rt storage.RoutineRecord, scrub func(string) string) RoutineSummary {
	out := RoutineSummary{
		IsEncrypted: rt.IsEncrypted,
	}
	trimmedDef := strings.TrimSpace(rt.Definition)
	if trimmedDef == "" {
		return out
	}
	out.LineCount = strings.Count(trimmedDef, "\n") + 1

	cleaned := analyzer.StripSQLCommentsForEngine(engine, trimmedDef)

	writeSet := make(map[string]string)
	for _, m := range summaryWriteRe.FindAllStringSubmatch(cleaned, -1) {
		if tbl := cleanSummaryTableIdent(m[1]); tbl != "" {
			tbl = scrub(tbl)
			key := strings.ToLower(tbl)
			if _, ok := writeSet[key]; !ok {
				writeSet[key] = tbl
			}
		}
	}

	readSet := make(map[string]string)
	for _, m := range summaryReadRe.FindAllStringSubmatch(cleaned, -1) {
		if tbl := cleanSummaryTableIdent(m[1]); tbl != "" {
			tbl = scrub(tbl)
			key := strings.ToLower(tbl)
			if _, isW := writeSet[key]; isW {
				continue
			}
			if _, ok := readSet[key]; !ok {
				readSet[key] = tbl
			}
		}
	}

	for _, tbl := range writeSet {
		out.TablesWritten = append(out.TablesWritten, tbl)
	}
	sort.Strings(out.TablesWritten)

	for _, tbl := range readSet {
		out.TablesRead = append(out.TablesRead, tbl)
	}
	sort.Strings(out.TablesRead)

	analysis := analyzer.AnalyzeRoutineExecution(engine, rt, nil)
	out.HasDynamicSQL = analysis.HasDynamicSQL
	callSeen := make(map[string]struct{})
	for _, call := range analysis.Calls {
		label := call.TargetName
		if call.TargetSchema != "" {
			label = call.TargetSchema + "." + label
		}
		if call.TargetDB != "" {
			label = call.TargetDB + "." + label
		}
		label = scrub(label)
		key := strings.ToLower(label)
		if label != "" {
			if _, ok := callSeen[key]; !ok {
				callSeen[key] = struct{}{}
				out.CalledRoutines = append(out.CalledRoutines, label)
			}
		}
	}
	sort.Strings(out.CalledRoutines)

	joinSeen := make(map[string]struct{})
	for _, pair := range analyzer.ExtractAllTableJoinPairsForEngine(engine, trimmedDef) {
		snip := strings.TrimSpace(scrub(pair.Snippet))
		if snip == "" {
			continue
		}
		key := strings.ToLower(snip)
		if _, dup := joinSeen[key]; dup {
			continue
		}
		joinSeen[key] = struct{}{}
		out.JoinPatterns = append(out.JoinPatterns, snip)
		if len(out.JoinPatterns) >= 4 {
			break
		}
	}

	return out
}

func formatRoutineSummaryMarkdown(s RoutineSummary) string {
	var b strings.Builder
	if s.IsEncrypted && s.LineCount == 0 {
		b.WriteString("- Summary: encrypted definition on source server\n")
		return b.String()
	}
	if s.LineCount > 0 {
		b.WriteString(fmt.Sprintf("- Summary (compact, %d lines of SQL omitted):\n", s.LineCount))
	}
	if len(s.TablesWritten) > 0 {
		b.WriteString("  - Writes: `" + strings.Join(s.TablesWritten, "`, `") + "`\n")
	}
	if len(s.TablesRead) > 0 {
		b.WriteString("  - Reads: `" + strings.Join(s.TablesRead, "`, `") + "`\n")
	}
	if len(s.CalledRoutines) > 0 {
		b.WriteString("  - Calls: `" + strings.Join(s.CalledRoutines, "`, `") + "`\n")
	}
	if s.HasDynamicSQL {
		b.WriteString("  - Warning: uses dynamic SQL\n")
	}
	if len(s.JoinPatterns) > 0 {
		b.WriteString("  - Key JOINs: `" + strings.Join(s.JoinPatterns, "`; `") + "`\n")
	}
	return b.String()
}

func formatRoutineSummaryCompact(s RoutineSummary) string {
	if s.IsEncrypted && s.LineCount == 0 {
		return "encrypted"
	}
	parts := make([]string, 0, 5)
	if s.LineCount > 0 {
		parts = append(parts, fmt.Sprintf("%d lines", s.LineCount))
	}
	if len(s.TablesWritten) > 0 {
		parts = append(parts, "writes: "+strings.Join(s.TablesWritten, ", "))
	}
	if len(s.TablesRead) > 0 {
		parts = append(parts, "reads: "+strings.Join(s.TablesRead, ", "))
	}
	if len(s.CalledRoutines) > 0 {
		parts = append(parts, "calls: "+strings.Join(s.CalledRoutines, ", "))
	}
	if s.HasDynamicSQL {
		parts = append(parts, "dynamic_sql")
	}
	if len(s.JoinPatterns) > 0 {
		parts = append(parts, "joins: "+strings.Join(s.JoinPatterns, "; "))
	}
	if len(parts) == 0 {
		return "no table references detected"
	}
	return strings.Join(parts, " | ")
}
