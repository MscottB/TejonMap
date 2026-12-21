package analyzer

import (
	"strings"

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
			escapeBackslash := i > 0 && (sqlText[i-1] == 'E' || sqlText[i-1] == 'e') && (i == 1 || !isIdentByte(sqlText[i-2]))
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

func isIdentStartByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentByte(c byte) bool {
	return isIdentStartByte(c) || (c >= '0' && c <= '9')
}
