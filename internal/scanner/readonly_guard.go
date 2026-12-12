package scanner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"tejonmap/internal/storage"
)

// ErrWriteQueryBlocked is returned whenever a query fails the read-only SQL firewall.
var ErrWriteQueryBlocked = errors.New("read-only firewall blocked non-read query")

var allowlistedPragmas = map[string]struct{}{
	"SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED": {},
	"SET LOCK_TIMEOUT 2000":                            {},
	"SET DEADLOCK_PRIORITY LOW":                        {},
	"SET TRANSACTION READ ONLY":                        {},
}

var allowedStartTokens = map[string]struct{}{
	"SELECT": {},
	"WITH":   {},
	"SHOW":   {},
}

var forbiddenStatements = map[string]struct{}{
	"INSERT":      {},
	"UPDATE":      {},
	"DELETE":      {},
	"DROP":        {},
	"ALTER":       {},
	"CREATE":      {},
	"TRUNCATE":    {},
	"MERGE":       {},
	"EXEC":        {},
	"EXECUTE":     {},
	"GRANT":       {},
	"REVOKE":      {},
	"DENY":        {},
	"BACKUP":      {},
	"RESTORE":     {},
	"SHUTDOWN":    {},
	"KILL":        {},
	"RECONFIGURE": {},
	"DBCC":        {},
	"BULK":        {},
	"WRITETEXT":   {},
	"UPDATETEXT":  {},
	"COPY":        {},
	"CALL":        {},
	"DO":          {},
	"VACUUM":      {},
	"ANALYZE":     {},
	"CLUSTER":     {},
	"REINDEX":     {},
	"REFRESH":     {},
	"LOCK":        {},
	"INTO":        {},
}

var mssqlForbiddenStatements = map[string]struct{}{
	"SET":            {},
	"DECLARE":        {},
	"WHILE":          {},
	"BEGIN":          {},
	"COMMIT":         {},
	"ROLLBACK":       {},
	"SAVE":           {},
	"WAITFOR":        {},
	"USE":            {},
	"GOTO":           {},
	"PRINT":          {},
	"RAISERROR":      {},
	"THROW":          {},
	"CHECKPOINT":     {},
	"OPEN":           {},
	"CLOSE":          {},
	"DEALLOCATE":     {},
	"READTEXT":       {},
	"RECEIVE":        {},
	"SEND":           {},
	"ENABLE":         {},
	"DISABLE":        {},
	"REVERT":         {},
	"SETUSER":        {},
	"CONVERSATION":   {},
	"OPENQUERY":      {},
	"OPENROWSET":     {},
	"OPENDATASOURCE": {},
	"OPENXML":        {},
	"TABLOCK":        {},
	"TABLOCKX":       {},
	"XLOCK":          {},
	"UPDLOCK":        {},
	"HOLDLOCK":       {},
	"PAGLOCK":        {},
	"SERIALIZABLE":   {},
	"REPEATABLEREAD": {},
}

var mysqlForbiddenStatements = map[string]struct{}{
	"HANDLER":    {},
	"LOAD":       {},
	"OUTFILE":    {},
	"DUMPFILE":   {},
	"RENAME":     {},
	"OPTIMIZE":   {},
	"REPAIR":     {},
	"FLUSH":      {},
	"RESET":      {},
	"PURGE":      {},
	"INSTALL":    {},
	"UNINSTALL":  {},
	"PREPARE":    {},
	"DEALLOCATE": {},
	"START":      {},
	"STOP":       {},
	"CHANGE":     {},
	"SET":        {},
	"USE":        {},
	"UNLOCK":     {},
	"CHECKSUM":   {},
	"CACHE":      {},
	"IMPORT":     {},
	"CLONE":      {},
	"XA":         {},
	"SAVEPOINT":  {},
	"ROLLBACK":   {},
	"COMMIT":     {},
	"BEGIN":      {},
}

func isMySQLFamily(engine storage.EngineKind) bool {
	return engine == storage.EngineMySQL || engine == storage.EngineMariaDB
}

var forbiddenFunctions = map[string]struct{}{
	"SP_EXECUTESQL":           {},
	"PG_TERMINATE_BACKEND":    {},
	"PG_CANCEL_BACKEND":       {},
	"SET_CONFIG":              {},
	"LO_UNLINK":               {},
	"LO_IMPORT":               {},
	"LO_EXPORT":               {},
	"LO_CREAT":                {},
	"LO_CREATE":               {},
	"LO_OPEN":                 {},
	"LOWRITE":                 {},
	"LO_PUT":                  {},
	"LO_FROM_BYTEA":           {},
	"LO_TRUNCATE":             {},
	"DBLINK":                  {},
	"DBLINK_EXEC":             {},
	"DBLINK_CONNECT":          {},
	"DBLINK_SEND_QUERY":       {},
	"PG_SLEEP":                {},
	"PG_SLEEP_FOR":            {},
	"PG_SLEEP_UNTIL":          {},
	"PG_READ_FILE":            {},
	"PG_READ_BINARY_FILE":     {},
	"PG_LS_DIR":               {},
	"PG_STAT_FILE":            {},
	"QUERY_TO_XML":            {},
	"QUERY_TO_XML_AND_XMLSCHEMA": {},
	"PG_LOGICAL_EMIT_MESSAGE": {},
	"PG_NOTIFY":               {},
	"PG_RELOAD_CONF":          {},
	"PG_ROTATE_LOGFILE":       {},
	"PG_SWITCH_WAL":           {},
	"PG_SWITCH_XLOG":          {},
	"PG_PROMOTE":              {},
	"PG_STAT_RESET":           {},
	"NEXTVAL":                 {},
	"SETVAL":                  {},
	"TS_STAT":                 {},
	"TS_REWRITE":              {},
	"CONNECTBY":               {},
	"XPATH_TABLE":             {},
	"GIN_CLEAN_PENDING_LIST":  {},
	"SLEEP":                      {},
	"BENCHMARK":                  {},
	"GET_LOCK":                   {},
	"RELEASE_LOCK":               {},
	"RELEASE_ALL_LOCKS":          {},
	"LOAD_FILE":                  {},
	"SYS_EXEC":                   {},
	"SYS_EVAL":                   {},
	"WAIT_FOR_EXECUTED_GTID_SET": {},
	"MASTER_POS_WAIT":            {},
	"SOURCE_POS_WAIT":            {},
}

// Prefixes cover families that run SQL passed as text or touch state outside the transaction.
var forbiddenFunctionPrefixes = []string{
	"PG_ADVISORY_", "PG_TRY_ADVISORY_", "DBLINK", "QUERY_TO_XML", "CROSSTAB", "BRIN_SUMMARIZE", "BRIN_DESUMMARIZE",
}

func isForbiddenFunction(upperTok string) bool {
	if _, bad := forbiddenFunctions[upperTok]; bad {
		return true
	}
	for _, p := range forbiddenFunctionPrefixes {
		if strings.HasPrefix(upperTok, p) {
			return true
		}
	}
	return false
}

// PostgreSQL system functions are default-deny: many act outside the READ ONLY
// transaction (replication slots, WAL, stats resets, server files), so a deny
// list can never be complete. Only known read-only helpers may be called.
var pgSystemFunctionCall = regexp.MustCompile(`\b(PG_[A-Z0-9_$]*)\s*\(`)

var allowedPGSystemFunctions = map[string]struct{}{
	"PG_HAS_ROLE": {}, "PG_ENCODING_TO_CHAR": {}, "PG_CHAR_TO_ENCODING": {}, "PG_BACKEND_PID": {},
	"PG_DATABASE_SIZE": {}, "PG_TABLE_SIZE": {}, "PG_INDEXES_SIZE": {}, "PG_RELATION_SIZE": {},
	"PG_TOTAL_RELATION_SIZE": {}, "PG_TABLESPACE_SIZE": {}, "PG_SIZE_PRETTY": {}, "PG_SIZE_BYTES": {},
	"PG_COLUMN_SIZE": {}, "PG_TYPEOF": {}, "PG_TABLE_IS_VISIBLE": {}, "PG_FUNCTION_IS_VISIBLE": {},
	"PG_TYPE_IS_VISIBLE": {}, "PG_IS_IN_RECOVERY": {}, "PG_POSTMASTER_START_TIME": {}, "PG_CONF_LOAD_TIME": {},
	"PG_CURRENT_WAL_LSN": {}, "PG_LAST_WAL_REPLAY_LSN": {}, "PG_DESCRIBE_OBJECT": {}, "PG_IDENTIFY_OBJECT": {},
	"PG_RELATION_IS_UPDATABLE": {}, "PG_COLUMN_IS_UPDATABLE": {}, "PG_OPTIONS_TO_TABLE": {},
	"PG_TABLESPACE_LOCATION": {}, "PG_TABLESPACE_DATABASES": {}, "PG_COLLATION_FOR": {},
}

func isAllowedPGSystemFunction(upperName string) bool {
	if _, ok := allowedPGSystemFunctions[upperName]; ok {
		return true
	}
	// pg_get_* and pg_stat_get_* are catalog/statistics readers.
	return strings.HasPrefix(upperName, "PG_GET_") || strings.HasPrefix(upperName, "PG_STAT_GET_")
}

// isUnicodeLineBreak reports NEL / LS / PS, which a server parser may treat as end of line.
func isUnicodeLineBreak(s string) bool {
	return strings.HasPrefix(s, "\u0085") || strings.HasPrefix(s, " ") || strings.HasPrefix(s, " ")
}

// ReadOnlyRow wraps *sql.Row or a pre-execution firewall error so QueryRowContext
// never touches *sql.DB when a query is blocked.
type ReadOnlyRow struct {
	row *sql.Row
	err error
}

// Scan copies the columns from the matched row or returns the firewall error.
func (r *ReadOnlyRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return r.row.Scan(dest...)
}

// Err returns the firewall or query error without consuming a row.
func (r *ReadOnlyRow) Err() error {
	if r.err != nil {
		return r.err
	}
	return r.row.Err()
}

// ReadOnlyDB wraps *sql.DB and enforces ValidateReadOnlyQuery before every query.
// It deliberately exposes no Exec, ExecContext, Begin, or Prepare methods.
type ReadOnlyDB struct {
	db     *sql.DB
	engine storage.EngineKind
}

// WrapReadOnlyDB constructs a ReadOnlyDB firewall around db in strict common mode.
func WrapReadOnlyDB(db *sql.DB) *ReadOnlyDB {
	return &ReadOnlyDB{db: db}
}

// WrapReadOnlyDBForEngine constructs a ReadOnlyDB firewall enforcing dialect-specific
// SQL validation rules for engine.
func WrapReadOnlyDBForEngine(db *sql.DB, engine storage.EngineKind) *ReadOnlyDB {
	return &ReadOnlyDB{db: db, engine: engine}
}

// QueryContext validates query as read-only before forwarding to *sql.DB.QueryContext.
func (r *ReadOnlyDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	var engine storage.EngineKind
	if r != nil {
		engine = r.engine
	}
	if err := ValidateReadOnlyQueryForEngine(engine, query); err != nil {
		return nil, err
	}
	if r == nil || r.db == nil {
		return nil, errors.New("read-only db is nil")
	}
	return r.db.QueryContext(ctx, query, args...)
}

// QueryRowContext validates query as read-only before forwarding to *sql.DB.QueryRowContext.
func (r *ReadOnlyDB) QueryRowContext(ctx context.Context, query string, args ...any) *ReadOnlyRow {
	var engine storage.EngineKind
	if r != nil {
		engine = r.engine
	}
	if err := ValidateReadOnlyQueryForEngine(engine, query); err != nil {
		return &ReadOnlyRow{err: err}
	}
	if r == nil || r.db == nil {
		return &ReadOnlyRow{err: errors.New("read-only db is nil")}
	}
	return &ReadOnlyRow{row: r.db.QueryRowContext(ctx, query, args...)}
}

// QueryInRollbackTx validates query and runs it in a local transaction that always rolls back; sequences and linked-server side effects are blocked by readonly_guard.go.
func (r *ReadOnlyDB) QueryInRollbackTx(ctx context.Context, query string, args ...any) (*sql.Rows, func(), error) {
	return r.queryInRollbackTx(ctx, nil, query, args...)
}

// QueryInReadOnlyRollbackTx validates query and runs it inside a read-only transaction
// (START TRANSACTION READ ONLY on MySQL/MariaDB) that always rolls back.
func (r *ReadOnlyDB) QueryInReadOnlyRollbackTx(ctx context.Context, query string, args ...any) (*sql.Rows, func(), error) {
	return r.queryInRollbackTx(ctx, &sql.TxOptions{ReadOnly: true}, query, args...)
}

func (r *ReadOnlyDB) queryInRollbackTx(ctx context.Context, opts *sql.TxOptions, query string, args ...any) (*sql.Rows, func(), error) {
	var engine storage.EngineKind
	if r != nil {
		engine = r.engine
	}
	if err := ValidateReadOnlyQueryForEngine(engine, query); err != nil {
		return nil, func() {}, err
	}
	if r == nil || r.db == nil {
		return nil, func() {}, errors.New("read-only db is nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, func() {}, err
	}
	// Detach tx lifecycle from ctx after BeginTx so cancelling ctx on row-limit truncation
	// aborts unread packets without racing database/sql's async Tx.awaitDone against tx.Rollback.
	txCtx, txCancel := context.WithCancel(context.WithoutCancel(ctx))
	stopBeginCancel := context.AfterFunc(ctx, txCancel)
	tx, err := r.db.BeginTx(txCtx, opts)
	if !stopBeginCancel() {
		if err == nil {
			_ = tx.Rollback()
			err = ctx.Err()
		}
		txCancel()
		return nil, func() {}, err
	}
	if err != nil {
		txCancel()
		return nil, func() {}, err
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		_ = tx.Rollback()
		txCancel()
		return nil, func() {}, err
	}
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			_ = rows.Close()
			_ = tx.Rollback()
			txCancel()
		})
	}
	return rows, cleanup, nil
}

// Close closes the underlying *sql.DB.
func (r *ReadOnlyDB) Close() error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.Close()
}

// CloseIdle drops any idle pooled SQL connections immediately without closing the handle.
func (r *ReadOnlyDB) CloseIdle() {
	if r == nil || r.db == nil {
		return
	}
	r.db.SetMaxIdleConns(0)
	r.db.SetMaxIdleConns(1)
}

// ValidateReadOnlyQuery verifies that sqlText contains only an optional sequence of
// allowlisted read-only session pragmas followed by a single SELECT/WITH/SHOW query
// free of bare mutating or administrative keywords in strict common mode.
func ValidateReadOnlyQuery(sqlText string) error {
	return ValidateReadOnlyQueryForEngine("", sqlText)
}

// ValidateReadOnlyQueryForEngine verifies sqlText using dialect-specific quoting and
// identifier rules for engine (mssql, postgres, or strict common mode when empty).
// T-SQL local variables (DECLARE @v ..., SET @v = ...) only touch session memory, so SQL Server
// queries may use them. The verb is swapped for a neutral token before the keyword checks; any
// other DECLARE/SET (cursors, session options) keeps its keyword and stays blocked.
const localVarToken = "TEJONLOCALVAR"

var mssqlLocalVarStmt = regexp.MustCompile(`(?i)\b(?:DECLARE|SET)(\s+@[A-Za-z_#])`)

func ValidateReadOnlyQueryForEngine(engine storage.EngineKind, sqlText string) error {
	neutralized, err := stripCommentsAndNeutralizeLiterals(sqlText, engine)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrWriteQueryBlocked, err)
	}
	allowLocalVars := engine == storage.EngineMSSQL
	if allowLocalVars {
		neutralized = mssqlLocalVarStmt.ReplaceAllString(neutralized, localVarToken+"$1")
	}
	isLocalVarStmt := func(stmt string) bool {
		toks := tokenizeSQLWords(stmt)
		return allowLocalVars && len(toks) > 0 && toks[0] == localVarToken && startsWithWord(stmt)
	}

	rawStmts := strings.Split(neutralized, ";")
	if len(rawStmts) > 0 && strings.TrimSpace(rawStmts[len(rawStmts)-1]) == "" {
		rawStmts = rawStmts[:len(rawStmts)-1]
	}
	if len(rawStmts) == 0 {
		return fmt.Errorf("%w: empty query", ErrWriteQueryBlocked)
	}

	var checked []string // statements that run user SQL and must pass every keyword check
	for i, raw := range rawStmts {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return fmt.Errorf("%w: empty statement at position %d", ErrWriteQueryBlocked, i)
		}
		if i < len(rawStmts)-1 {
			if isLocalVarStmt(trimmed) {
				checked = append(checked, trimmed)
				continue
			}
			norm := normalizeSQLWhitespace(trimmed)
			if _, ok := allowlistedPragmas[norm]; !ok {
				return fmt.Errorf("%w: disallowed multi-statement or pragma", ErrWriteQueryBlocked)
			}
		}
	}

	mainStmt := strings.TrimSpace(rawStmts[len(rawStmts)-1])
	tokens := tokenizeSQLWords(mainStmt)
	if len(tokens) == 0 {
		return fmt.Errorf("%w: empty main statement", ErrWriteQueryBlocked)
	}
	if isLocalVarStmt(mainStmt) {
		// DECLARE ... SELECT ... written without semicolons: the batch must still read something.
		hasSelect := false
		for _, tok := range tokens {
			hasSelect = hasSelect || tok == "SELECT"
		}
		if !hasSelect {
			return fmt.Errorf("%w: variable declarations must be followed by a SELECT", ErrWriteQueryBlocked)
		}
	} else {
		if _, ok := allowedStartTokens[tokens[0]]; !ok {
			return fmt.Errorf("%w: statement must start with SELECT, WITH, or SHOW (got %s)", ErrWriteQueryBlocked, tokens[0])
		}
		// Ensure no leading punctuation (e.g., '(') wraps a non-standard expression before the start keyword.
		if !startsWithWord(mainStmt) {
			return fmt.Errorf("%w: statement must start directly with SELECT, WITH, or SHOW", ErrWriteQueryBlocked)
		}
	}
	checked = append(checked, mainStmt)

	for _, stmt := range checked {
		if err := checkReadOnlyStatement(engine, stmt); err != nil {
			return err
		}
	}
	return nil
}

func checkReadOnlyStatement(engine storage.EngineKind, stmt string) error {
	tokens := tokenizeSQLWords(stmt)
	enforceMSSQL := engine == storage.EngineMSSQL || engine == ""
	enforcePG := engine == storage.EnginePostgres || engine == ""
	enforceMySQL := isMySQLFamily(engine) || engine == ""
	if enforcePG {
		for _, m := range pgSystemFunctionCall.FindAllStringSubmatch(strings.ToUpper(stmt), -1) {
			if !isAllowedPGSystemFunction(m[1]) {
				return fmt.Errorf("%w: system function %s is not on the read-only allow list", ErrWriteQueryBlocked, m[1])
			}
		}
	}
	for i, tok := range tokens {
		// Row-locking clauses; FOR UPDATE variants are already caught by the UPDATE keyword.
		if (enforcePG || enforceMySQL) && tok == "FOR" && i+1 < len(tokens) && (tokens[i+1] == "SHARE" || tokens[i+1] == "KEY") {
			return fmt.Errorf("%w: row-locking clause FOR %s", ErrWriteQueryBlocked, tokens[i+1])
		}
		if _, bad := forbiddenStatements[tok]; bad {
			return fmt.Errorf("%w: forbidden keyword %s", ErrWriteQueryBlocked, tok)
		}
		if isForbiddenFunction(tok) {
			return fmt.Errorf("%w: forbidden function %s", ErrWriteQueryBlocked, tok)
		}
		if enforceMySQL {
			if _, bad := mysqlForbiddenStatements[tok]; bad {
				return fmt.Errorf("%w: forbidden MySQL/MariaDB keyword %s", ErrWriteQueryBlocked, tok)
			}
		}
		if enforceMSSQL {
			if _, bad := mssqlForbiddenStatements[tok]; bad {
				return fmt.Errorf("%w: forbidden MSSQL keyword %s", ErrWriteQueryBlocked, tok)
			}
			if tok == "NEXT" && i+1 < len(tokens) && tokens[i+1] == "VALUE" {
				return fmt.Errorf("%w: NEXT VALUE sequence increment is blocked", ErrWriteQueryBlocked)
			}
			if tok == "FETCH" {
				if i+1 >= len(tokens) || (tokens[i+1] != "NEXT" && tokens[i+1] != "FIRST") {
					return fmt.Errorf("%w: FETCH is allowed only in OFFSET ... FETCH NEXT/FIRST pagination", ErrWriteQueryBlocked)
				}
			}
		}
	}
	return nil
}

func stripCommentsAndNeutralizeLiterals(s string, engine storage.EngineKind) (string, error) {
	var b strings.Builder
	b.Grow(len(s))

	allowDollarQuote := engine == storage.EnginePostgres || engine == ""
	allowEBackslash := engine == storage.EnginePostgres
	allowBrackets := engine == storage.EngineMSSQL || engine == ""
	rejectUnicodeEscape := engine == storage.EnginePostgres || engine == ""
	isMySQL := isMySQLFamily(engine)
	allowMySQLSyntax := isMySQL || engine == ""

	n := len(s)
	for i := 0; i < n; {
		ch := s[i]

		// Line comment -- ...
		if ch == '-' && i+1 < n && s[i+1] == '-' {
			i += 2
			for i < n && s[i] != '\n' && s[i] != '\r' && !isUnicodeLineBreak(s[i:]) {
				i++
			}
			b.WriteByte(' ')
			continue
		}

		// MySQL/MariaDB line comment # ...
		if ch == '#' && allowMySQLSyntax {
			i++
			for i < n && s[i] != '\n' && s[i] != '\r' && !isUnicodeLineBreak(s[i:]) {
				i++
			}
			b.WriteByte(' ')
			continue
		}

		// Block comment /* ... */ (supports nesting as in T-SQL and PostgreSQL)
		if ch == '/' && i+1 < n && s[i+1] == '*' {
			if allowMySQLSyntax && i+2 < n {
				if s[i+2] == '!' || ((s[i+2] == 'M' || s[i+2] == 'm') && i+3 < n && s[i+3] == '!') {
					return "", errors.New("executable MySQL/MariaDB conditional comments (/*!...*/ / /*M!...*/) are not allowed")
				}
			}
			depth := 1
			i += 2
			for i < n && depth > 0 {
				if s[i] == '/' && i+1 < n && s[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if s[i] == '*' && i+1 < n && s[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			if depth > 0 {
				return "", errors.New("unterminated block comment")
			}
			b.WriteByte(' ')
			continue
		}

		// Single-quoted literal '...'
		if ch == '\'' {
			escapeBackslash := allowEBackslash && i > 0 && (s[i-1] == 'E' || s[i-1] == 'e') && (i == 1 || !isIdentChar(s[i-2]))
			i++
			closed := false
			for i < n {
				if isMySQL && s[i] == '\\' {
					j := i
					for j < n && s[j] == '\\' {
						j++
					}
					if j < n && s[j] == '\'' {
						return "", errors.New("backslash-escaped quotes are not allowed in MySQL/MariaDB read-only queries; use '' to escape single quotes")
					}
					i = j
					continue
				}
				if escapeBackslash && s[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if s[i] == '\'' {
					if i+1 < n && s[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", errors.New("unterminated string literal")
			}
			b.WriteString(" ' ' ")
			continue
		}

		// Reject PostgreSQL U&"..." / U&'...' unicode-escaped identifiers and literals directly.
		if rejectUnicodeEscape && (ch == 'u' || ch == 'U') && (i == 0 || !isIdentChar(s[i-1])) && i+2 < n && s[i+1] == '&' && (s[i+2] == '"' || s[i+2] == '\'') {
			return "", errors.New("unicode-escaped literals/identifiers (U&\" / U&') are not allowed")
		}

		// PostgreSQL dollar-quoted literal $tag$...$tag$ (only when '$' is not continuing an identifier or another '$')
		prevIsIdentOrDollar := i > 0 && (isIdentChar(s[i-1]) || s[i-1] == '$')
		if ch == '$' && allowDollarQuote && !prevIsIdentOrDollar {
			if tag, ok := parseDollarTag(s[i:]); ok {
				bodyStart := i + len(tag)
				endIdx := strings.Index(s[bodyStart:], tag)
				if endIdx < 0 {
					return "", errors.New("unterminated dollar-quoted literal")
				}
				if engine == "" && strings.Contains(s[bodyStart:bodyStart+endIdx], ";") {
					return "", errors.New("semicolon inside dollar-quoted literal is not allowed in strict mode")
				}
				i = bodyStart + endIdx + len(tag)
				b.WriteString(" ' ' ")
				continue
			}
		}

		// MSSQL bracketed identifier [...]
		if ch == '[' && allowBrackets {
			i++
			var identBuf strings.Builder
			closed := false
			for i < n {
				if s[i] == ']' {
					if i+1 < n && s[i+1] == ']' {
						identBuf.WriteByte(']')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				identBuf.WriteByte(s[i])
				i++
			}
			if !closed {
				return "", errors.New("unterminated bracketed identifier")
			}
			ident := identBuf.String()
			if engine == "" && strings.Contains(ident, ";") {
				return "", errors.New("semicolon inside bracketed identifier is not allowed in strict mode")
			}
			upperIdent := strings.ToUpper(ident)
			if isForbiddenFunction(upperIdent) || strings.HasPrefix(upperIdent, "PG_") {
				b.WriteByte(' ')
				b.WriteString(upperIdent)
				b.WriteByte(' ')
			} else {
				b.WriteString(" _ident_ ")
			}
			continue
		}

		// Backtick-quoted identifier `...` (MySQL/MariaDB)
		if ch == '`' && allowMySQLSyntax {
			i++
			var identBuf strings.Builder
			closed := false
			for i < n {
				if s[i] == '`' {
					if i+1 < n && s[i+1] == '`' {
						identBuf.WriteByte('`')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				identBuf.WriteByte(s[i])
				i++
			}
			if !closed {
				return "", errors.New("unterminated backtick identifier")
			}
			ident := identBuf.String()
			if engine == "" && strings.Contains(ident, ";") {
				return "", errors.New("semicolon inside backtick identifier is not allowed in strict mode")
			}
			upperIdent := strings.ToUpper(ident)
			if isForbiddenFunction(upperIdent) || strings.HasPrefix(upperIdent, "PG_") {
				b.WriteByte(' ')
				b.WriteString(upperIdent)
				b.WriteByte(' ')
			} else {
				b.WriteString(" _ident_ ")
			}
			continue
		}

		// Double-quoted identifier "..."
		if ch == '"' {
			i++
			var identBuf strings.Builder
			closed := false
			for i < n {
				if isMySQL && s[i] == '\\' {
					j := i
					for j < n && s[j] == '\\' {
						j++
					}
					if j < n && s[j] == '"' {
						return "", errors.New(`backslash-escaped quotes are not allowed in MySQL/MariaDB read-only queries; use "" to escape double quotes`)
					}
					identBuf.WriteString(s[i:j])
					i = j
					continue
				}
				if s[i] == '"' {
					if i+1 < n && s[i+1] == '"' {
						identBuf.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				identBuf.WriteByte(s[i])
				i++
			}
			if !closed {
				return "", errors.New("unterminated quoted identifier")
			}
			upperIdent := strings.ToUpper(identBuf.String())
			if isForbiddenFunction(upperIdent) || strings.HasPrefix(upperIdent, "PG_") {
				b.WriteByte(' ')
				b.WriteString(upperIdent)
				b.WriteByte(' ')
			} else {
				b.WriteString(" _ident_ ")
			}
			continue
		}

		// Servers accept non-ASCII letters in bare identifiers and dollar-quote tags, which this
		// byte scanner cannot delimit; outside quotes they would let code hide from the checks.
		if ch >= 0x80 {
			return "", errors.New("non-ASCII characters are only allowed inside string literals, quoted identifiers and comments")
		}
		b.WriteByte(ch)
		i++
	}

	return b.String(), nil
}

func parseDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !isTagStart(s[1]) {
		return "", false
	}
	for i := 2; i < len(s); i++ {
		if s[i] == '$' {
			return s[:i+1], true
		}
		if !isIdentChar(s[i]) {
			return "", false
		}
	}
	return "", false
}

func isTagStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentChar(c byte) bool {
	return isTagStart(c) || (c >= '0' && c <= '9')
}

func normalizeSQLWhitespace(s string) string {
	fields := strings.Fields(s)
	return strings.ToUpper(strings.Join(fields, " "))
}

func startsWithWord(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			continue
		}
		return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
	}
	return false
}

func tokenizeSQLWords(s string) []string {
	var tokens []string
	n := len(s)
	for i := 0; i < n; {
		if isTagStart(s[i]) {
			start := i
			i++
			for i < n && (isIdentChar(s[i]) || s[i] == '$') {
				i++
			}
			tokens = append(tokens, strings.ToUpper(s[start:i]))
			continue
		}
		i++
	}
	return tokens
}
