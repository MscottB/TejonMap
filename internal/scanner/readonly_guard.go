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
	"unicode/utf8"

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
	"ADD":            {},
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

// MySQL/MariaDB-only side-effect function prefixes (checked only when followed by '(').
var mysqlForbiddenFunctionPrefixes = []string{
	"GROUP_REPLICATION_",
	"ASYNCHRONOUS_CONNECTION_FAILOVER_",
	"KEYRING_",
	"AUDIT_LOG_",
	"VERSION_TOKEN",
	"SERVICE_GET_",
	"SERVICE_RELEASE_",
	"SET_FIREWALL",
	"MYSQL_FIREWALL",
	"SP_SET_FIREWALL",
	"MASKING_DICTIONARY",
	"GEN_DICTIONARY",
	"GEN_BLOCKLIST",
	"MASTER_",
	"WAIT_",
	"SPIDER_",
}

// MySQL/MariaDB statement keywords allowed as unquoted column/alias names inside SELECT/WITH/SHOW
// unless followed by a command target keyword (standalone statements remain blocked by allowedStartTokens).
var mysqlConditionalStatementTargets = map[string]map[string]struct{}{
	"START":  {"TRANSACTION": {}, "REPLICA": {}, "SLAVE": {}, "GROUP_REPLICATION": {}},
	"BEGIN":  {"WORK": {}},
	"RESET":  {"MASTER": {}, "REPLICA": {}, "SLAVE": {}, "PERSIST": {}, "QUERY": {}, "BINARY": {}},
	"CHANGE": {"MASTER": {}, "REPLICATION": {}},
	"FLUSH": {
		"TABLES": {}, "TABLE": {}, "PRIVILEGES": {}, "LOGS": {}, "HOSTS": {}, "STATUS": {},
		"BINARY": {}, "ENGINE": {}, "ERROR": {}, "GENERAL": {}, "OPTIMIZER_COSTS": {},
		"RELAY": {}, "SLOW": {}, "USER_RESOURCES": {}, "DES_KEY_FILE": {}, "QUERY": {},
		"LOCAL": {}, "NO_WRITE_TO_BINLOG": {},
	},
}

// MSSQL-only server filesystem / audit-file / log-reading functions (checked only when followed by '(').
var mssqlForbiddenFunctions = map[string]struct{}{
	"FN_XE_FILE_TARGET_READ_FILE": {},
	"FN_GET_AUDIT_FILE":           {},
	"FN_TRACE_GETTABLE":           {},
	"DM_OS_FILE_EXISTS":           {},
	"DM_OS_ENUMERATE_FILESYSTEM":  {},
	"FN_DUMP_DBLOG":               {},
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

func isMySQLForbiddenFunction(upperTok string) bool {
	for _, p := range mysqlForbiddenFunctionPrefixes {
		if strings.HasPrefix(upperTok, p) {
			return true
		}
	}
	return false
}

func isMSSQLForbiddenFunction(upperTok string) bool {
	_, bad := mssqlForbiddenFunctions[upperTok]
	return bad
}

func shouldPreserveQuotedFunction(engine storage.EngineKind, upperIdent string) bool {
	if isForbiddenFunction(upperIdent) || strings.HasPrefix(upperIdent, "PG_") {
		return true
	}
	if (isMySQLFamily(engine) || engine == "") && isMySQLForbiddenFunction(upperIdent) {
		return true
	}
	if (engine == storage.EngineMSSQL || engine == "") && isMSSQLForbiddenFunction(upperIdent) {
		return true
	}
	return false
}

// PostgreSQL system functions are default-deny: many act outside the READ ONLY
// transaction (replication slots, WAL, stats resets, server files), so a deny
// list can never be complete. Only known read-only helpers may be called.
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

var mssqlLocalVarStmt = regexp.MustCompile(`(?i)\b(?:DECLARE|SET)(\s+@[A-Za-z_#\p{L}])`)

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

var backupStatementTargets = map[string]struct{}{
	"DATABASE":    {},
	"LOG":         {},
	"CERTIFICATE": {},
	"MASTER":      {},
	"SERVICE":     {},
	"SYMMETRIC":   {},
	"STAGE":       {},
	"LOCK":        {},
}

var backupAllowedPrevWords = map[string]struct{}{
	"SELECT":   {},
	"DISTINCT": {},
	"ALL":      {},
	"AS":       {},
	"FROM":     {},
	"JOIN":     {},
	"WHERE":    {},
	"AND":      {},
	"OR":       {},
	"NOT":      {},
	"ON":       {},
	"BY":       {},
	"HAVING":   {},
	"WHEN":     {},
	"THEN":     {},
	"ELSE":     {},
	"CASE":     {},
}

func isBackupInColumnPosition(stmt string, tokens []sqlWordToken, idx int) bool {
	// Check the non-whitespace character immediately preceding the BACKUP token.
	p := tokens[idx].start - 1
	for p >= 0 && stmt[p] <= 0x20 {
		p--
	}
	if p < 0 {
		return false
	}
	switch stmt[p] {
	case ',', '.', '(', '=', '<', '>', '+', '-', '*', '/':
		return true
	}
	if idx > 0 && tokens[idx-1].end == p+1 {
		_, ok := backupAllowedPrevWords[tokens[idx-1].word]
		return ok
	}
	return false
}

// isMySQLNonCallPrefixContext returns true when a MySQL/MariaDB identifier matching a
// side-effect function prefix is in a CTE column-list or table/alias context rather than a call:
// e.g. "WITH master_cte (id) AS (...)", ", master_cte (id) AS (...)", "JOIN master_x (y)", ") AS master_x (y)".
func isMySQLNonCallPrefixContext(stmt string, tokens []sqlWordToken, idx int) bool {
	tok := tokens[idx]
	n := len(stmt)

	// 1. CTE with column list: ident ( ... ) AS (
	j := tok.end
	for j < n && stmt[j] <= 0x20 {
		j++
	}
	if j < n && stmt[j] == '(' {
		depth := 0
		k := j
		for k < n {
			if stmt[k] == '(' {
				depth++
			} else if stmt[k] == ')' {
				depth--
				if depth == 0 {
					k++
					break
				}
			}
			k++
		}
		if depth == 0 {
			for k < n && stmt[k] <= 0x20 {
				k++
			}
			if k+2 <= n && strings.EqualFold(stmt[k:k+2], "AS") {
				afterAS := k + 2
				if afterAS < n {
					r, _ := utf8.DecodeRuneInString(stmt[afterAS:])
					if !isIdentContinueRune(r) {
						for afterAS < n && stmt[afterAS] <= 0x20 {
							afterAS++
						}
						if afterAS < n && stmt[afterAS] == '(' {
							return true
						}
					}
				}
			}
		}
	}

	// 2. Directly preceded by WITH, RECURSIVE, JOIN, FROM, AS, or closing paren ')' (derived table alias).
	p := tok.start - 1
	for p >= 0 && stmt[p] <= 0x20 {
		p--
	}
	if p >= 0 && stmt[p] == ')' {
		return true
	}
	if idx > 0 && tokens[idx-1].end == p+1 {
		switch tokens[idx-1].word {
		case "WITH", "RECURSIVE", "JOIN", "AS":
			return true
		}
	}
	return false
}

type tableScanFrame struct {
	inFrom      bool
	expectTable bool
	afterAS     bool
}

// hasMSSQLFourPartTableRef reports whether stmt contains a 4-part dotted linked-server object
// reference in table position (after FROM, JOIN, APPLY, or a FROM-clause comma, including
// parenthesized joins and ODBC { oj ... } joins) or a 4-part wildcard (a.b.c.d.*). 4-part column
// references (db.schema.table.col) and XML/CLR method calls (dbo.t.doc.value(...)) remain allowed.
func hasMSSQLFourPartTableRef(stmt string) bool {
	n := len(stmt)
	stack := []tableScanFrame{{}}

	for i := 0; i < n; {
		if stmt[i] <= 0x20 {
			i++
			continue
		}
		switch stmt[i] {
		case '(':
			top := &stack[len(stack)-1]
			childExpect := top.expectTable
			top.expectTable = false
			top.afterAS = false
			stack = append(stack, tableScanFrame{inFrom: childExpect, expectTable: childExpect})
			i++
			continue
		case ')':
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		case ',':
			top := &stack[len(stack)-1]
			if top.inFrom {
				top.expectTable = true
			}
			top.afterAS = false
			i++
			continue
		case '\'':
			i++
			for i < n && stmt[i] != '\'' {
				i++
			}
			if i < n {
				i++
			}
			continue
		}

		r, sz := utf8.DecodeRuneInString(stmt[i:])
		if !isIdentStartRune(r) {
			i += sz
			continue
		}

		wordStart := i
		i += sz
		for i < n {
			cr, csz := utf8.DecodeRuneInString(stmt[i:])
			if !isIdentContinueRune(cr) {
				break
			}
			i += csz
		}
		firstWord := strings.ToUpper(stmt[wordStart:i])

		dots := 0
		lastSegIdent := false
		trailingStar := false
		for {
			j := i
			for j < n && stmt[j] <= 0x20 {
				j++
			}
			if j >= n || stmt[j] != '.' {
				break
			}
			dots++
			j++
			for j < n && stmt[j] <= 0x20 {
				j++
			}
			if j < n && stmt[j] == '*' {
				trailingStar = true
				lastSegIdent = false
				i = j + 1
				break
			}
			if j < n {
				nr, nsz := utf8.DecodeRuneInString(stmt[j:])
				if isIdentStartRune(nr) {
					j += nsz
					for j < n {
						cr, csz := utf8.DecodeRuneInString(stmt[j:])
						if !isIdentContinueRune(cr) {
							break
						}
						j += csz
					}
					lastSegIdent = true
					trailingStar = false
					i = j
					continue
				}
			}
			// Empty segment (e.g. ".." in SRV.master..sysobjects).
			lastSegIdent = false
			i = j
		}

		top := &stack[len(stack)-1]
		if dots >= 4 && trailingStar {
			return true
		}
		if dots >= 3 && lastSegIdent && top.expectTable {
			return true
		}

		if dots == 0 {
			if top.afterAS {
				top.afterAS = false
				top.expectTable = false
				continue
			}
			switch firstWord {
			case "FROM", "JOIN", "APPLY":
				top.inFrom = true
				top.expectTable = true
			case "AS":
				if top.inFrom {
					top.afterAS = true
				}
				top.expectTable = false
			case "OJ":
				// Keep expectTable active for ODBC outer join syntax: FROM { oj SRV.db.dbo.t ... }.
				if !top.expectTable {
					top.expectTable = false
				}
			case "OFFSET", "FETCH", "WINDOW":
				// When used as a table alias (e.g. "FROM dbo.a offset, SRV.db.dbo.t"), keep inFrom active.
				k := i
				for k < n && stmt[k] <= 0x20 {
					k++
				}
				isAlias := k < n && stmt[k] == ','
				if !isAlias && k < n {
					nextStart := k
					for k < n {
						cr, csz := utf8.DecodeRuneInString(stmt[k:])
						if !isIdentContinueRune(cr) {
							break
						}
						k += csz
					}
					switch strings.ToUpper(stmt[nextStart:k]) {
					case "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS", "OUTER", "APPLY", "ON":
						isAlias = true
					}
				}
				if !isAlias {
					top.inFrom = false
				}
				top.expectTable = false
			case "WHERE", "GROUP", "HAVING", "ORDER", "UNION", "EXCEPT", "INTERSECT",
				"OPTION", "SELECT", "INTO", "SET", "VALUES":
				top.inFrom = false
				top.expectTable = false
			case "FOR":
				// Keep inFrom active for temporal "FOR SYSTEM_TIME ..." table clauses.
				k := i
				for k < n && stmt[k] <= 0x20 {
					k++
				}
				nextStart := k
				for k < n {
					cr, csz := utf8.DecodeRuneInString(stmt[k:])
					if !isIdentContinueRune(cr) {
						break
					}
					k += csz
				}
				if !strings.EqualFold(stmt[nextStart:k], "SYSTEM_TIME") {
					top.inFrom = false
					top.expectTable = false
				}
			default:
				top.expectTable = false
			}
		} else {
			top.afterAS = false
			top.expectTable = false
		}
	}
	return false
}

func tokensAdjacent(stmt string, a, b sqlWordToken) bool {
	if b.start < a.end || b.start > len(stmt) {
		return false
	}
	for i := a.end; i < b.start; i++ {
		if stmt[i] > 0x20 {
			return false
		}
	}
	return true
}

func checkReadOnlyStatement(engine storage.EngineKind, stmt string) error {
	tokens := tokenizeSQLWordTokens(stmt)
	enforceMSSQL := engine == storage.EngineMSSQL || engine == ""
	enforcePG := engine == storage.EnginePostgres || engine == ""
	enforceMySQL := isMySQLFamily(engine) || engine == ""
	if enforceMSSQL && hasMSSQLFourPartTableRef(stmt) {
		return fmt.Errorf("%w: 4-part linked-server object references are not allowed", ErrWriteQueryBlocked)
	}
	for i, tok := range tokens {
		word := tok.word
		if enforcePG && tok.isCall && strings.HasPrefix(word, "PG_") && !isAllowedPGSystemFunction(word) {
			return fmt.Errorf("%w: system function %s is not on the read-only allow list", ErrWriteQueryBlocked, word)
		}
		// Row-locking clauses; FOR UPDATE variants are already caught by the UPDATE keyword.
		if (enforcePG || enforceMySQL) && word == "FOR" && i+1 < len(tokens) && (tokens[i+1].word == "SHARE" || tokens[i+1].word == "KEY") {
			return fmt.Errorf("%w: row-locking clause FOR %s", ErrWriteQueryBlocked, tokens[i+1].word)
		}
		// LOCK: allow as column/identifier while blocking LOCK IN SHARE MODE and LOCK TABLE(S)/INSTANCE.
		if word == "LOCK" {
			if i+2 < len(tokens) && tokens[i+1].word == "IN" && tokens[i+2].word == "SHARE" {
				return fmt.Errorf("%w: row-locking clause LOCK IN SHARE MODE", ErrWriteQueryBlocked)
			}
			if i+1 < len(tokens) && (tokens[i+1].word == "TABLE" || tokens[i+1].word == "TABLES" || tokens[i+1].word == "INSTANCE") {
				return fmt.Errorf("%w: forbidden keyword LOCK", ErrWriteQueryBlocked)
			}
		}
		// BACKUP: allow as column/identifier when unambiguously in identifier position; block BACKUP statements.
		if word == "BACKUP" {
			if i+1 < len(tokens) {
				if _, isTarget := backupStatementTargets[tokens[i+1].word]; isTarget {
					return fmt.Errorf("%w: forbidden keyword BACKUP", ErrWriteQueryBlocked)
				}
			}
			if enforceMSSQL && !isBackupInColumnPosition(stmt, tokens, i) {
				return fmt.Errorf("%w: forbidden keyword BACKUP", ErrWriteQueryBlocked)
			}
		}
		if _, bad := forbiddenStatements[word]; bad {
			return fmt.Errorf("%w: forbidden keyword %s", ErrWriteQueryBlocked, word)
		}
		if tok.isCall && isForbiddenFunction(word) {
			return fmt.Errorf("%w: forbidden function %s", ErrWriteQueryBlocked, word)
		}
		if enforceMySQL {
			if tok.isCall && isMySQLForbiddenFunction(word) && !isMySQLNonCallPrefixContext(stmt, tokens, i) {
				return fmt.Errorf("%w: forbidden function %s", ErrWriteQueryBlocked, word)
			}
			if _, bad := mysqlForbiddenStatements[word]; bad {
				if isMySQLFamily(engine) {
					if word == "USE" && i+1 < len(tokens) && tokensAdjacent(stmt, tok, tokens[i+1]) && (tokens[i+1].word == "INDEX" || tokens[i+1].word == "KEY") {
						goto afterMySQLKeywordCheck
					}
					if targets, isCond := mysqlConditionalStatementTargets[word]; isCond {
						if i+1 < len(tokens) && tokensAdjacent(stmt, tok, tokens[i+1]) {
							if _, isTarget := targets[tokens[i+1].word]; isTarget {
								return fmt.Errorf("%w: forbidden MySQL/MariaDB keyword %s", ErrWriteQueryBlocked, word)
							}
						}
						goto afterMySQLKeywordCheck
					}
				}
				return fmt.Errorf("%w: forbidden MySQL/MariaDB keyword %s", ErrWriteQueryBlocked, word)
			}
		}
	afterMySQLKeywordCheck:
		if enforceMSSQL {
			if tok.isCall && isMSSQLForbiddenFunction(word) {
				return fmt.Errorf("%w: forbidden function %s", ErrWriteQueryBlocked, word)
			}
			if _, bad := mssqlForbiddenStatements[word]; bad {
				return fmt.Errorf("%w: forbidden MSSQL keyword %s", ErrWriteQueryBlocked, word)
			}
			if word == "FETCH" {
				if i+1 >= len(tokens) || (tokens[i+1].word != "NEXT" && tokens[i+1].word != "FIRST") {
					return fmt.Errorf("%w: FETCH is allowed only in OFFSET ... FETCH NEXT/FIRST pagination", ErrWriteQueryBlocked)
				}
			}
		}
		if (enforceMSSQL || enforceMySQL) && word == "NEXT" && i+1 < len(tokens) && tokens[i+1].word == "VALUE" {
			return fmt.Errorf("%w: NEXT VALUE sequence increment is blocked", ErrWriteQueryBlocked)
		}
	}
	return nil
}

func stripCommentsAndNeutralizeLiterals(s string, engine storage.EngineKind) (string, error) {
	if strings.IndexByte(s, 0) >= 0 {
		return "", errors.New("NUL byte is not allowed in SQL queries")
	}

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
			if isMySQL {
				// MySQL/MariaDB requires whitespace, control char, or EOF after "--" to start a comment,
				// and terminates the comment only at '\n'.
				if i+2 < n && s[i+2] > 0x20 && s[i+2] != 0x7f {
					b.WriteByte(ch)
					i++
					continue
				}
				i += 2
				for i < n && s[i] != '\n' {
					i++
				}
				b.WriteByte(' ')
				continue
			}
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
			if isMySQL {
				for i < n && s[i] != '\n' {
					i++
				}
			} else {
				for i < n && s[i] != '\n' && s[i] != '\r' && !isUnicodeLineBreak(s[i:]) {
					i++
				}
			}
			b.WriteByte(' ')
			continue
		}

		// Block comment /* ... */ (non-nested in MySQL/MariaDB; nested in T-SQL/PostgreSQL)
		if ch == '/' && i+1 < n && s[i+1] == '*' {
			if allowMySQLSyntax && i+2 < n {
				if s[i+2] == '!' || ((s[i+2] == 'M' || s[i+2] == 'm') && i+3 < n && s[i+3] == '!') {
					return "", errors.New("executable MySQL/MariaDB conditional comments (/*!...*/ / /*M!...*/) are not allowed")
				}
			}
			if isMySQL {
				i += 2
				closed := false
				for i < n {
					if s[i] == '*' && i+1 < n && s[i+1] == '/' {
						i += 2
						closed = true
						break
					}
					i++
				}
				if !closed {
					return "", errors.New("unterminated block comment")
				}
				b.WriteByte(' ')
				continue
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
			escapeBackslash := allowEBackslash && i > 0 && (s[i-1] == 'E' || s[i-1] == 'e') && !endsWithIdentRune(s[:i-1])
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
		if rejectUnicodeEscape && (ch == 'u' || ch == 'U') && !endsWithIdentRune(s[:i]) && i+2 < n && s[i+1] == '&' && (s[i+2] == '"' || s[i+2] == '\'') {
			return "", errors.New("unicode-escaped literals/identifiers (U&\" / U&') are not allowed")
		}

		// PostgreSQL dollar-quoted literal $tag$...$tag$ (only when '$' is not continuing an identifier or another '$')
		prevIsIdentOrDollar := (i > 0 && s[i-1] == '$') || endsWithIdentRune(s[:i])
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
			if shouldPreserveQuotedFunction(engine, upperIdent) {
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
			if shouldPreserveQuotedFunction(engine, upperIdent) {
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
			if shouldPreserveQuotedFunction(engine, upperIdent) {
				b.WriteByte(' ')
				b.WriteString(upperIdent)
				b.WriteByte(' ')
			} else {
				b.WriteString(" _ident_ ")
			}
			continue
		}

		// Reject ASCII control characters outside literals, quoted identifiers, and comments
		// (e.g. SQL Server treats 0x01..0x1f like whitespace in ABS\x01(-5)).
		if (ch < 0x20 && !isASCIIWhitespace(ch)) || ch == 0x7f {
			return "", errors.New("control characters are not allowed outside string literals, quoted identifiers and comments")
		}

		// G2: SQL Server tokenizes numeric literals without requiring whitespace before the next keyword
		// (e.g. SELECT 0xPRINT 'x', SELECT 1e0DROP TABLE t). Split numeric literals and reject glued 0x<ident>.
		if allowBrackets && !endsWithIdentRune(b.String()) {
			if ch == '0' && i+1 < n && (s[i+1] == 'x' || s[i+1] == 'X') {
				j := i + 2
				for j < n && isHexDigit(s[j]) {
					j++
				}
				if j < n {
					nr, _ := utf8.DecodeRuneInString(s[j:])
					if isIdentStartRune(nr) {
						return "", errors.New("hex numeric literal immediately followed by identifier is not allowed in SQL Server")
					}
				}
				b.WriteString(s[i:j])
				b.WriteByte(' ')
				i = j
				continue
			}
			if (ch >= '0' && ch <= '9') || (ch == '.' && i+1 < n && s[i+1] >= '0' && s[i+1] <= '9') {
				j := i
				for j < n && s[j] >= '0' && s[j] <= '9' {
					j++
				}
				if j < n && s[j] == '.' {
					j++
					for j < n && s[j] >= '0' && s[j] <= '9' {
						j++
					}
				}
				if j < n && (s[j] == 'e' || s[j] == 'E') {
					expEnd := j + 1
					if expEnd < n && (s[expEnd] == '+' || s[expEnd] == '-') {
						expEnd++
					}
					expDigits := expEnd
					for expEnd < n && s[expEnd] >= '0' && s[expEnd] <= '9' {
						expEnd++
					}
					if expEnd > expDigits {
						j = expEnd
					}
				}
				b.WriteString(s[i:j])
				b.WriteByte(' ')
				i = j
				continue
			}
		}

		// Allow Unicode letters and digits in bare identifiers (e.g. año, descripción),
		// while rejecting non-ASCII spaces, format/invisible controls, halfwidth/fullwidth
		// lookalike forms (U+FF00..U+FFEF), punctuation, and invalid UTF-8.
		if ch >= 0x80 {
			r, sz := utf8.DecodeRuneInString(s[i:])
			if (r == utf8.RuneError && sz == 1) || !(unicode.IsLetter(r) || unicode.IsDigit(r)) || (r >= 0xFF00 && r <= 0xFFEF) {
				return "", errors.New("non-ASCII characters outside string literals, quoted identifiers and comments must be Unicode letters or digits")
			}
			b.WriteString(s[i : i+sz])
			i += sz
			continue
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
	r, sz := utf8.DecodeRuneInString(s[1:])
	if (r == utf8.RuneError && sz == 1) || !isIdentStartRune(r) {
		return "", false
	}
	for i := 1 + sz; i < len(s); {
		if s[i] == '$' {
			return s[:i+1], true
		}
		cr, csz := utf8.DecodeRuneInString(s[i:])
		if (cr == utf8.RuneError && csz == 1) || !isIdentContinueRune(cr) || cr == '$' {
			return "", false
		}
		i += csz
	}
	return "", false
}

func isIdentStartRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (r >= 0x80 && unicode.IsLetter(r))
}

func isIdentContinueRune(r rune) bool {
	return isIdentStartRune(r) || (r >= '0' && r <= '9') || r == '$' || (r >= 0x80 && unicode.IsDigit(r))
}

func endsWithIdentRune(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return isIdentContinueRune(r) && r != '$'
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
		return isIdentStartRune(r)
	}
	return false
}

type sqlWordToken struct {
	word   string
	start  int
	end    int
	isCall bool
}

func isASCIIWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func tokenizeSQLWordTokens(s string) []sqlWordToken {
	var tokens []sqlWordToken
	n := len(s)
	for i := 0; i < n; {
		r, sz := utf8.DecodeRuneInString(s[i:])
		if isIdentStartRune(r) {
			start := i
			i += sz
			for i < n {
				cr, csz := utf8.DecodeRuneInString(s[i:])
				if !isIdentContinueRune(cr) {
					break
				}
				i += csz
			}
			end := i
			j := end
			for j < n && s[j] <= 0x20 {
				j++
			}
			tokens = append(tokens, sqlWordToken{
				word:   strings.ToUpper(s[start:end]),
				start:  start,
				end:    end,
				isCall: j < n && s[j] == '(',
			})
			continue
		}
		i += sz
	}
	return tokens
}

func tokenizeSQLWords(s string) []string {
	toks := tokenizeSQLWordTokens(s)
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.word
	}
	return out
}
