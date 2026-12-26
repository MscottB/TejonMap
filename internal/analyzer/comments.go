package analyzer

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"tejonmap/internal/storage"
)

// StripSQLComments removes -- line comments and /* ... */ block comments (including nested)
// while preserving single-quoted string literals ('...'), PostgreSQL dollar-quoted literals
// ($$...$$ / $tag$...$tag$), double-quoted identifiers ("..."), bracketed identifiers ([...]),
// and backticked identifiers (`...`).
func StripSQLComments(sqlText string) string {
	return StripSQLCommentsForEngine("", sqlText)
}

// StripSQLCommentsForEngine behaves like StripSQLComments and additionally strips MySQL/MariaDB
// # line comments when engine is mysql or mariadb.
func StripSQLCommentsForEngine(engine storage.EngineKind, sqlText string) string {
	sqlText = strings.ToValidUTF8(sqlText, "")
	stripHashComments := engine == storage.EngineMySQL || engine == storage.EngineMariaDB
	var b strings.Builder
	b.Grow(len(sqlText))

	n := len(sqlText)
	for i := 0; i < n; {
		ch := sqlText[i]

		// Line comment: -- ... until newline (preserve newline)
		if ch == '-' && i+1 < n && sqlText[i+1] == '-' {
			i += 2
			for i < n && sqlText[i] != '\n' && sqlText[i] != '\r' {
				i++
			}
			continue
		}

		// MySQL/MariaDB line comment: # ... until newline (preserve newline)
		if stripHashComments && ch == '#' {
			i++
			for i < n && sqlText[i] != '\n' && sqlText[i] != '\r' {
				i++
			}
			continue
		}

		// Block comment: /* ... */ (supports nesting)
		if ch == '/' && i+1 < n && sqlText[i+1] == '*' {
			depth := 1
			hasNewline := false
			i += 2
			for i < n && depth > 0 {
				if sqlText[i] == '\n' {
					hasNewline = true
				}
				if sqlText[i] == '/' && i+1 < n && sqlText[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if sqlText[i] == '*' && i+1 < n && sqlText[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			if hasNewline {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
			continue
		}

		// Single-quoted literal '...'
		if ch == '\'' {
			start := i
			escapeBackslash := engineUsesBackslashEscapes(engine) || (i > 0 && (sqlText[i-1] == 'E' || sqlText[i-1] == 'e') && (i == 1 || !isIdentBefore(sqlText, i-1)))
			i++
			for i < n {
				if escapeBackslash && sqlText[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if sqlText[i] == '\'' {
					if i+1 < n && sqlText[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
			continue
		}

		// PostgreSQL dollar-quoted literal $tag$...$tag$
		if ch == '$' {
			if tag, ok := matchDollarTag(sqlText[i:]); ok {
				endIdx := strings.Index(sqlText[i+len(tag):], tag)
				if endIdx >= 0 {
					end := i + len(tag) + endIdx + len(tag)
					b.WriteString(sqlText[i:end])
					i = end
					continue
				}
			}
		}

		// Bracketed identifier [...]
		if ch == '[' {
			start := i
			i++
			for i < n {
				if sqlText[i] == ']' {
					if i+1 < n && sqlText[i+1] == ']' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
			continue
		}

		// Backticked identifier `...`
		if ch == '`' {
			start := i
			i++
			for i < n {
				if sqlText[i] == '`' {
					if i+1 < n && sqlText[i+1] == '`' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
			continue
		}

		// Double-quoted identifier "..."
		if ch == '"' {
			start := i
			i++
			for i < n {
				if sqlText[i] == '"' {
					if i+1 < n && sqlText[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(sqlText[start:i])
			continue
		}

		b.WriteByte(ch)
		i++
	}

	return b.String()
}

func matchDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !isIdentStartByte(s[1]) {
		return "", false
	}
	for i := 2; i < len(s); i++ {
		if s[i] == '$' {
			return s[:i+1], true
		}
		if !isIdentByte(s[i]) {
			return "", false
		}
	}
	return "", false
}

func engineUsesBackslashEscapes(engine storage.EngineKind) bool {
	return engine == storage.EngineMySQL || engine == storage.EngineMariaDB
}

func isIdentStartRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r)
}

func isIdentRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isIdentStartAt(s string, i int) (int, bool) {
	if i < 0 || i >= len(s) {
		return 0, false
	}
	b := s[i]
	if b < 0x80 {
		return 1, isIdentStartByte(b)
	}
	r, size := utf8.DecodeRuneInString(s[i:])
	return size, isIdentStartRune(r)
}

func isIdentAt(s string, i int) (int, bool) {
	if i < 0 || i >= len(s) {
		return 0, false
	}
	b := s[i]
	if b < 0x80 {
		return 1, isIdentByte(b)
	}
	r, size := utf8.DecodeRuneInString(s[i:])
	return size, isIdentRune(r)
}

func isIdentBefore(s string, end int) bool {
	if end <= 0 {
		return false
	}
	b := s[end-1]
	if b < 0x80 {
		return isIdentByte(b)
	}
	r, _ := utf8.DecodeLastRuneInString(s[:end])
	return isIdentRune(r)
}

func readIdentToken(s string, start int) (string, int) {
	size, ok := isIdentStartAt(s, start)
	if !ok {
		return "", start
	}
	i := start + size
	for i < len(s) {
		sz, ok2 := isIdentAt(s, i)
		if !ok2 {
			break
		}
		i += sz
	}
	return s[start:i], i
}

// prepareSQLForAnalysis strips engine comments and unwraps PostgreSQL routine dollar-quoted
// bodies (CREATE [OR REPLACE] FUNCTION|PROCEDURE ... AS $tag$...$tag$ or DO ... $tag$...$tag$)
// while leaving regular SQL dollar-quoted literals (e.g. SELECT $$DELETE FROM a$$) intact.
func prepareSQLForAnalysis(engine storage.EngineKind, sqlText string) string {
	cleaned := StripSQLCommentsForEngine(engine, strings.ToValidUTF8(sqlText, ""))
	if strings.TrimSpace(cleaned) == "" {
		return ""
	}
	if engine == storage.EnginePostgres || engine == "" {
		if body, ok := unwrapPGRoutineDollarBody(cleaned); ok {
			return StripSQLCommentsForEngine(storage.EnginePostgres, body)
		}
	}
	return cleaned
}

func unwrapPGRoutineDollarBody(sqlText string) (string, bool) {
	n := len(sqlText)
	skipWS := func(i int) int {
		for i < n && (sqlText[i] == ' ' || sqlText[i] == '\t' || sqlText[i] == '\r' || sqlText[i] == '\n') {
			i++
		}
		return i
	}
	i := skipWS(0)
	firstWord, next := readIdentToken(sqlText, i)
	if firstWord == "" {
		return "", false
	}
	upFirst := strings.ToUpper(firstWord)

	if upFirst == "DO" {
		j := skipWS(next)
		if w, wn := readIdentToken(sqlText, j); strings.EqualFold(w, "LANGUAGE") {
			j = skipWS(wn)
			if j < n && sqlText[j] == '"' {
				j = skipDoubleQuoted(sqlText, j)
			} else if _, ln := readIdentToken(sqlText, j); ln > j {
				j = ln
			}
			j = skipWS(j)
		}
		if j < n && sqlText[j] == '$' {
			if tag, ok := matchDollarTag(sqlText[j:]); ok {
				bodyStart := j + len(tag)
				if endRel := strings.Index(sqlText[bodyStart:], tag); endRel >= 0 {
					return sqlText[bodyStart : bodyStart+endRel], true
				}
			}
		}
		return "", false
	}

	if upFirst != "CREATE" {
		return "", false
	}
	j := skipWS(next)
	w, wn := readIdentToken(sqlText, j)
	if strings.EqualFold(w, "OR") {
		j = skipWS(wn)
		w2, wn2 := readIdentToken(sqlText, j)
		if !strings.EqualFold(w2, "REPLACE") {
			return "", false
		}
		j = skipWS(wn2)
		w, wn = readIdentToken(sqlText, j)
	}
	if !strings.EqualFold(w, "FUNCTION") && !strings.EqualFold(w, "PROCEDURE") {
		return "", false
	}

	depth := 0
	for k := wn; k < n; {
		ch := sqlText[k]
		if ch == '\'' {
			k = skipSingleQuotedForEngine(storage.EnginePostgres, sqlText, k)
			continue
		}
		if ch == '"' {
			k = skipDoubleQuoted(sqlText, k)
			continue
		}
		if ch == '(' {
			depth++
			k++
			continue
		}
		if ch == ')' {
			if depth > 0 {
				depth--
			}
			k++
			continue
		}
		if ch == '$' {
			if tag, ok := matchDollarTag(sqlText[k:]); ok {
				if endRel := strings.Index(sqlText[k+len(tag):], tag); endRel >= 0 {
					k = k + len(tag) + endRel + len(tag)
					continue
				}
			}
		}
		if depth == 0 {
			if tok, tokEnd := readIdentToken(sqlText, k); tok != "" {
				if strings.EqualFold(tok, "AS") {
					after := skipWS(tokEnd)
					if after < n && sqlText[after] == '$' {
						if tag, ok := matchDollarTag(sqlText[after:]); ok {
							bodyStart := after + len(tag)
							if endRel := strings.Index(sqlText[bodyStart:], tag); endRel >= 0 {
								return sqlText[bodyStart : bodyStart+endRel], true
							}
						}
					}
				}
				k = tokEnd
				continue
			}
		}
		k++
	}
	return "", false
}

func isIdentStartByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentByte(c byte) bool {
	return isIdentStartByte(c) || (c >= '0' && c <= '9')
}
