package diff

import (
	"strings"
	"unicode"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

const (
	defaultContextLines = 3
	maxLCSMatrixCells   = 1_500_000
	maxTruncatedPerSide = 150
	selfDBPlaceholder   = "<SELF_DB>"
)

// NormalizeSQL prepares a routine definition for semantic comparison according to DiffOptions.
func NormalizeSQL(sqlText string, engine storage.EngineKind, selfDBName string, opts DiffOptions) string {
	s := normalizeNewlines(sqlText)
	if opts.IgnoreComments {
		s = analyzer.StripSQLCommentsForEngine(engine, s)
	}
	if opts.NormalizeSelfDBName && strings.TrimSpace(selfDBName) != "" {
		s = replaceSelfDBReferences(s, strings.TrimSpace(selfDBName))
	}
	if opts.IgnoreWhitespace {
		rawLines := strings.Split(s, "\n")
		out := make([]string, 0, len(rawLines))
		for _, line := range rawLines {
			collapsed := collapseInlineWhitespace(line)
			if collapsed != "" {
				out = append(out, collapsed)
			}
		}
		return strings.Join(out, "\n")
	}
	return strings.TrimRight(s, "\n")
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func collapseInlineWhitespace(line string) string {
	fields := strings.Fields(line)
	return strings.Join(fields, " ")
}

func isIdentRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$'
}

func runesEqualFoldLower(a, lowerTarget []rune) bool {
	if len(a) != len(lowerTarget) {
		return false
	}
	for i := range a {
		if unicode.ToLower(a[i]) != lowerTarget[i] {
			return false
		}
	}
	return true
}

// replaceSelfDBReferences replaces case-insensitive identifier occurrences of dbName
// (bare word, [dbName], `dbName`, or "dbName") with <SELF_DB> while avoiding partial
// matches inside longer identifiers (e.g. Sales inside SalesOrders). Operates on runes
// so Unicode characters whose lowercase changes UTF-8 byte length (e.g. 'İ', 'K') never
// misalign or panic.
func replaceSelfDBReferences(sqlText, dbName string) string {
	if dbName == "" || sqlText == "" {
		return sqlText
	}
	sqlRunes := []rune(sqlText)
	rawDBRunes := []rune(dbName)
	dbLower := make([]rune, len(rawDBRunes))
	for i, r := range rawDBRunes {
		dbLower[i] = unicode.ToLower(r)
	}
	dbLen := len(dbLower)
	if dbLen == 0 {
		return sqlText
	}

	var b strings.Builder
	b.Grow(len(sqlText))

	i := 0
	n := len(sqlRunes)
	for i < n {
		// Quoted forms: [db], `db`, "db"
		if (sqlRunes[i] == '[' || sqlRunes[i] == '`' || sqlRunes[i] == '"') && i+1+dbLen < n {
			closeChar := sqlRunes[i]
			if closeChar == '[' {
				closeChar = ']'
			}
			if sqlRunes[i+1+dbLen] == closeChar && runesEqualFoldLower(sqlRunes[i+1:i+1+dbLen], dbLower) {
				b.WriteString(selfDBPlaceholder)
				i += dbLen + 2
				continue
			}
		}

		// Bare word bounded by non-identifier runes
		if i+dbLen <= n && runesEqualFoldLower(sqlRunes[i:i+dbLen], dbLower) {
			prevOK := i == 0 || !isIdentRune(sqlRunes[i-1])
			nextOK := i+dbLen == n || !isIdentRune(sqlRunes[i+dbLen])
			if prevOK && nextOK {
				b.WriteString(selfDBPlaceholder)
				i += dbLen
				continue
			}
		}

		b.WriteRune(sqlRunes[i])
		i++
	}
	return b.String()
}

func splitLines(s string) []string {
	norm := normalizeNewlines(s)
	if norm == "" {
		return []string{}
	}
	return strings.Split(norm, "\n")
}

// ComputeLineDiff produces unified diff hunks with contextLines around edits.
// Uses O(n) prefix/suffix trimming + bounded LCS DP; falls back cleanly to a truncated
// preview hunk for pathologically large SQL definitions.
func ComputeLineDiff(beforeText, afterText string, contextLines int) (hunks []DiffLine, added int, removed int, truncated bool) {
	if contextLines <= 0 {
		contextLines = defaultContextLines
	}
	a := splitLines(beforeText)
	b := splitLines(afterText)

	// Fast-path common prefix & suffix trimming.
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]
	if len(midA) == 0 && len(midB) == 0 {
		return []DiffLine{}, 0, 0, false
	}

	// Guard DP memory for huge routines.
	if len(midA)*len(midB) > maxLCSMatrixCells {
		removed = len(midA)
		added = len(midB)
		out := make([]DiffLine, 0, min(len(midA), maxTruncatedPerSide)+min(len(midB), maxTruncatedPerSide)+2)
		ctxStart := max(0, prefix-contextLines)
		for k := ctxStart; k < prefix; k++ {
			out = append(out, DiffLine{Kind: "context", OldLine: k + 1, NewLine: k + 1, Text: a[k]})
		}
		for i := 0; i < len(midA) && i < maxTruncatedPerSide; i++ {
			out = append(out, DiffLine{Kind: "remove", OldLine: prefix + i + 1, NewLine: 0, Text: midA[i]})
		}
		for j := 0; j < len(midB) && j < maxTruncatedPerSide; j++ {
			out = append(out, DiffLine{Kind: "add", OldLine: 0, NewLine: prefix + j + 1, Text: midB[j]})
		}
		return out, added, removed, true
	}

	// Build LCS table on midA x midB using int32 to keep memory compact.
	rows := len(midA) + 1
	cols := len(midB) + 1
	dp := make([]int32, rows*cols)
	for i := len(midA) - 1; i >= 0; i-- {
		rowOff := i * cols
		nextRowOff := (i + 1) * cols
		for j := len(midB) - 1; j >= 0; j-- {
			if midA[i] == midB[j] {
				dp[rowOff+j] = dp[nextRowOff+j+1] + 1
			} else if dp[nextRowOff+j] >= dp[rowOff+j+1] {
				dp[rowOff+j] = dp[nextRowOff+j]
			} else {
				dp[rowOff+j] = dp[rowOff+j+1]
			}
		}
	}

	// Reconstruct full edit script (with prefix/suffix context).
	all := make([]DiffLine, 0, len(a)+len(b))
	for k := 0; k < prefix; k++ {
		all = append(all, DiffLine{Kind: "context", OldLine: k + 1, NewLine: k + 1, Text: a[k]})
	}
	i, j := 0, 0
	for i < len(midA) && j < len(midB) {
		if midA[i] == midB[j] {
			all = append(all, DiffLine{Kind: "context", OldLine: prefix + i + 1, NewLine: prefix + j + 1, Text: midA[i]})
			i++
			j++
		} else if dp[(i+1)*cols+j] >= dp[i*cols+j+1] {
			all = append(all, DiffLine{Kind: "remove", OldLine: prefix + i + 1, NewLine: 0, Text: midA[i]})
			removed++
			i++
		} else {
			all = append(all, DiffLine{Kind: "add", OldLine: 0, NewLine: prefix + j + 1, Text: midB[j]})
			added++
			j++
		}
	}
	for i < len(midA) {
		all = append(all, DiffLine{Kind: "remove", OldLine: prefix + i + 1, NewLine: 0, Text: midA[i]})
		removed++
		i++
	}
	for j < len(midB) {
		all = append(all, DiffLine{Kind: "add", OldLine: 0, NewLine: prefix + j + 1, Text: midB[j]})
		added++
		j++
	}
	for k := 0; k < suffix; k++ {
		oldIdx := len(a) - suffix + k
		newIdx := len(b) - suffix + k
		all = append(all, DiffLine{Kind: "context", OldLine: oldIdx + 1, NewLine: newIdx + 1, Text: a[oldIdx]})
	}

	// Filter to hunks within contextLines of any change.
	keep := make([]bool, len(all))
	for idx, dl := range all {
		if dl.Kind == "context" {
			continue
		}
		lo := max(0, idx-contextLines)
		hi := min(len(all)-1, idx+contextLines)
		for k := lo; k <= hi; k++ {
			keep[k] = true
		}
	}

	hunks = make([]DiffLine, 0, len(all))
	lastKept := -1
	for idx, dl := range all {
		if !keep[idx] {
			continue
		}
		if lastKept >= 0 && idx > lastKept+1 {
			hunks = append(hunks, DiffLine{Kind: "context", OldLine: 0, NewLine: 0, Text: "..."})
		}
		hunks = append(hunks, dl)
		lastKept = idx
	}
	return hunks, added, removed, false
}
