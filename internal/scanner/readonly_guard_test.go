package scanner

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"tejonmap/internal/storage"
)

func TestValidateReadOnlyQueryBlocksDestructiveSQL(t *testing.T) {
	blocked := []struct {
		name string
		sql  string
	}{
		{"empty", ""},
		{"comments_only", "-- just a comment\n/* another */"},
		{"delete", "DELETE FROM t"},
		{"update", "UPDATE t SET a = 1"},
		{"drop", "DROP TABLE t"},
		{"insert", "INSERT INTO t (a) VALUES (1)"},
		{"alter", "ALTER TABLE t ADD c INT"},
		{"create", "CREATE TABLE t (id INT)"},
		{"truncate", "TRUNCATE TABLE t"},
		{"merge", "MERGE INTO t USING s ON t.id = s.id WHEN MATCHED THEN DELETE"},
		{"exec_sp_executesql", "EXEC sp_executesql N'SELECT 1'"},
		{"execute", "EXECUTE ('DELETE FROM t')"},
		{"grant", "GRANT SELECT ON t TO ro"},
		{"revoke", "REVOKE SELECT ON t FROM ro"},
		{"deny", "DENY SELECT ON t TO ro"},
		{"backup", "BACKUP DATABASE erp TO DISK = 'C:\\b.bak'"},
		{"restore", "RESTORE DATABASE erp FROM DISK = 'C:\\b.bak'"},
		{"shutdown", "SHUTDOWN WITH NOWAIT"},
		{"kill", "KILL 55"},
		{"reconfigure", "RECONFIGURE"},
		{"dbcc", "DBCC FREEPROCCACHE"},
		{"bulk", "BULK INSERT t FROM 'data.csv'"},
		{"writetext", "WRITETEXT t.col 0x01 'x'"},
		{"updatetext", "UPDATETEXT t.col 0x01 0 0 'x'"},
		{"copy", "COPY t TO '/tmp/t.csv'"},
		{"call", "CALL my_proc()"},
		{"do", "DO $$ BEGIN RAISE NOTICE 'hi'; END $$"},
		{"vacuum", "VACUUM FULL t"},
		{"analyze", "ANALYZE t"},
		{"cluster", "CLUSTER t"},
		{"reindex", "REINDEX TABLE t"},
		{"refresh", "REFRESH MATERIALIZED VIEW mv"},
		{"lock", "LOCK TABLE t IN ACCESS EXCLUSIVE MODE"},
		{"select_into", "SELECT * INTO tmp FROM t"},
		{"cte_delete", "WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d"},
		{"pg_terminate_backend", "SELECT pg_terminate_backend(123)"},
		{"pg_cancel_backend", "SELECT pg_catalog.pg_cancel_backend(123)"},
		{"set_config", "SELECT set_config('log_statement', 'none', false)"},
		{"lo_unlink", "SELECT lo_unlink(1234)"},
		{"lo_import", "SELECT lo_import('/etc/passwd')"},
		{"lo_export", "SELECT lo_export(1234, '/tmp/out')"},
		{"quoted_pg_terminate_backend", `SELECT "pg_terminate_backend"(123)`},
		{"quoted_pg_cancel_backend", `SELECT pg_catalog."pg_cancel_backend"(123)`},
		{"quoted_set_config", `SELECT "set_config"('log_statement', 'none', false)`},
		{"quoted_lo_export", `SELECT "lo_export"(1234, '/tmp/out')`},
		{"quoted_forbidden_keyword", `SELECT "delete" FROM t`},
		{"comment_stacked_delete", "SELECT 1 /* ok */; DELETE FROM t"},
		{"cr_line_comment_delete", "SELECT 1 -- ok\rDELETE FROM t"},
		{"non_allowlisted_pragma", "SET TRANSACTION ISOLATION LEVEL SERIALIZABLE; SELECT 1"},
		{"only_pragma_no_select", "SET TRANSACTION READ ONLY"},
	}

	for _, tc := range blocked {
		t.Run("blocked_"+tc.name, func(t *testing.T) {
			err := ValidateReadOnlyQuery(tc.sql)
			if !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("expected ErrWriteQueryBlocked for %q, got %v", tc.sql, err)
			}
		})
	}

	allowed := []struct {
		name string
		sql  string
	}{
		{"simple_select", "SELECT id, name FROM sys.tables"},
		{"trailing_semicolon", "SELECT id FROM dbo.orders;"},
		{"with_cte", "WITH cte AS (SELECT id, deleted_at, update_count FROM dbo.orders) SELECT * FROM cte"},
		{"show_pg", "SHOW server_version"},
		{"allowlisted_mssql_pragmas", "SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SELECT name FROM sys.databases"},
		{"allowlisted_pg_pragma", "SET TRANSACTION READ ONLY; SELECT current_database()"},
		{"string_literal_with_keywords", "SELECT 'DELETE FROM t; DROP TABLE x;' AS msg, $$UPDATE t SET a=1$$ AS pg_msg"},
		{"comments_and_select", "-- header comment\n/* multi\nline */ SELECT 1 AS ok"},
		{"nolock_hint", "SELECT id, created_at FROM dbo.items WITH (NOLOCK)"},
	}

	for _, tc := range allowed {
		t.Run("allowed_"+tc.name, func(t *testing.T) {
			if err := ValidateReadOnlyQuery(tc.sql); err != nil {
				t.Fatalf("expected nil for %q, got %v", tc.sql, err)
			}
		})
	}
}

func TestWrapReadOnlyDBRejectsBeforeTouchingSQLDB(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	ro := WrapReadOnlyDB(db)

	// Verify Exec and ExecContext do not exist on ReadOnlyDB.
	roType := reflect.TypeOf(ro)
	for _, forbidden := range []string{"Exec", "ExecContext", "Begin", "BeginTx"} {
		if _, exists := roType.MethodByName(forbidden); exists {
			t.Fatalf("ReadOnlyDB must not expose %s", forbidden)
		}
	}

	// No sqlmock expectations are registered; any query reaching *sql.DB would fail mock.ExpectationsWereMet().
	ctx := context.Background()
	rows, err := ro.QueryContext(ctx, "DELETE FROM dbo.Users")
	if rows != nil {
		rows.Close()
		t.Fatal("expected nil rows when query is blocked")
	}
	if !errors.Is(err, ErrWriteQueryBlocked) {
		t.Fatalf("QueryContext expected ErrWriteQueryBlocked, got %v", err)
	}

	var dummy int
	if err := ro.QueryRowContext(ctx, "DROP TABLE dbo.Users").Scan(&dummy); !errors.Is(err, ErrWriteQueryBlocked) {
		t.Fatalf("QueryRowContext expected ErrWriteQueryBlocked, got %v", err)
	}

	// Allowed SELECT still reaches *sql.DB normally.
	mock.ExpectQuery("SELECT 1").WillReturnRows(sqlmock.NewRows([]string{"val"}).AddRow(1))
	var val int
	if err := ro.QueryRowContext(ctx, "SELECT 1").Scan(&val); err != nil {
		t.Fatalf("QueryRowContext allowed query failed: %v", err)
	}
	if val != 1 {
		t.Fatalf("expected 1, got %d", val)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

type stubScanner struct {
	kind storage.EngineKind
}

func (s stubScanner) EngineType() storage.EngineKind { return s.kind }
func (s stubScanner) TestAndAudit(context.Context, ServerConfig) (AuditReport, error) {
	return AuditReport{}, nil
}
func (s stubScanner) AuditDatabase(context.Context, ServerConfig, string) (AuditReport, error) {
	return AuditReport{}, nil
}
func (s stubScanner) GenerateReadOnlyScript(ServerConfig, AuditReport) string { return "" }
func (s stubScanner) ListDatabases(context.Context, ServerConfig) ([]DatabaseInfo, error) {
	return nil, nil
}
func (s stubScanner) ScanServerMeta(context.Context, ServerConfig) (ServerMeta, error) {
	return ServerMeta{}, nil
}
func (s stubScanner) ScanDatabase(context.Context, ServerConfig, string) (DatabaseSnapshot, error) {
	return DatabaseSnapshot{}, nil
}

func TestRegistry(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubScanner{kind: storage.EnginePostgres})
	reg.Register(stubScanner{kind: storage.EngineMSSQL})

	if got, ok := reg.Get(storage.EngineMSSQL); !ok || got.EngineType() != storage.EngineMSSQL {
		t.Fatalf("expected mssql scanner, got ok=%v", ok)
	}
	if _, ok := reg.Get(storage.EngineOracle); ok {
		t.Fatalf("did not expect unregistered engine")
	}
	engines := reg.SupportedEngines()
	if len(engines) != 2 || engines[0] != storage.EngineMSSQL || engines[1] != storage.EnginePostgres {
		t.Fatalf("unexpected sorted engines: %+v", engines)
	}
}

func TestValidateReadOnlyQueryForEngineCrossDialectAndKeywords(t *testing.T) {
	// Cross-dialect smuggling payloads must be blocked on their non-native engines AND untyped mode.
	blockedByEngine := []struct {
		name   string
		engine storage.EngineKind
		sql    string
	}{
		{"mssql_dollar_quote_smuggling", storage.EngineMSSQL, "SELECT $$ ; DELETE FROM t -- $$"},
		{"mssql_named_dollar_tag_smuggling", storage.EngineMSSQL, "SELECT $tag$ ; DROP TABLE t -- $tag$"},
		{"mssql_e_string_backslash_smuggling", storage.EngineMSSQL, `SELECT E'\'; DELETE FROM t --'`},
		{"mssql_bracket_forbidden_sp_executesql", storage.EngineMSSQL, "SELECT [SP_EXECUTESQL]"},
		{"mssql_bracket_forbidden_delete", storage.EngineMSSQL, "SELECT [delete] FROM t"},
		{"pg_bracket_array_smuggling", storage.EnginePostgres, "SELECT a[1]; DELETE FROM t; SELECT a[2]"},
		{"pg_bracket_forbidden_exec", storage.EnginePostgres, "SELECT [EXEC]"},
		{"untyped_dollar_semicolon_smuggling", "", "SELECT $$ ; DELETE FROM t -- $$"},
		{"untyped_e_string_backslash_smuggling", "", `SELECT E'\'; DELETE FROM t --'`},
		{"untyped_bracket_semicolon_smuggling", "", "SELECT a[1]; DELETE FROM t; SELECT a[2]"},
		{"untyped_bracket_forbidden_sp_executesql", "", "SELECT [SP_EXECUTESQL]"},
	}
	for _, tc := range blockedByEngine {
		t.Run("blocked_"+tc.name, func(t *testing.T) {
			err := ValidateReadOnlyQueryForEngine(tc.engine, tc.sql)
			if !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("expected ErrWriteQueryBlocked for (%q, %q), got %v", tc.engine, tc.sql, err)
			}
		})
	}

	// Valid dialect-native queries must succeed.
	allowedByEngine := []struct {
		name   string
		engine storage.EngineKind
		sql    string
	}{
		{"mssql_bracket_identifiers", storage.EngineMSSQL, "SELECT [dbo].[Orders].[id] FROM [dbo].[Orders]"},
		{"mssql_bracket_escaped_closing", storage.EngineMSSQL, "SELECT [col]]name] FROM [dbo].[Orders]"},
		{"pg_array_subscript", storage.EnginePostgres, "SELECT a[1], b[2:3] FROM pg_catalog.pg_class"},
		{"pg_dollar_quote_with_semicolon", storage.EnginePostgres, "SELECT $$ ; DELETE FROM t -- $$ AS literal"},
		{"pg_e_string_escaped_quote", storage.EnginePostgres, `SELECT E'it\'s ok' AS txt`},
	}
	for _, tc := range allowedByEngine {
		t.Run("allowed_"+tc.name, func(t *testing.T) {
			if err := ValidateReadOnlyQueryForEngine(tc.engine, tc.sql); err != nil {
				t.Fatalf("expected nil for (%q, %q), got %v", tc.engine, tc.sql, err)
			}
		})
	}

	// Every forbidden keyword must be blocked in bare, double-quoted, and (MSSQL) bracketed forms.
	for kw := range forbiddenKeywords {
		for _, engine := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres} {
			if err := ValidateReadOnlyQueryForEngine(engine, "SELECT "+kw+" FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("keyword %s bypassed bare check on engine %q: %v", kw, engine, err)
			}
			if err := ValidateReadOnlyQueryForEngine(engine, `SELECT "`+kw+`" FROM t`); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("keyword %s bypassed double-quoted check on engine %q: %v", kw, engine, err)
			}
		}
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, "SELECT ["+kw+"] FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("keyword %s bypassed bracketed check on MSSQL: %v", kw, err)
		}
	}

	// WrapReadOnlyDBForEngine rejects dialect-specific smuggling before touching *sql.DB.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	roMSSQL := WrapReadOnlyDBForEngine(db, storage.EngineMSSQL)
	if _, err := roMSSQL.QueryContext(context.Background(), "SELECT $$ ; DELETE FROM t -- $$"); !errors.Is(err, ErrWriteQueryBlocked) {
		t.Fatalf("WrapReadOnlyDBForEngine(MSSQL) expected ErrWriteQueryBlocked, got %v", err)
	}
	if err := roMSSQL.QueryRowContext(context.Background(), "SELECT [SP_EXECUTESQL]").Err(); !errors.Is(err, ErrWriteQueryBlocked) {
		t.Fatalf("WrapReadOnlyDBForEngine(MSSQL) expected ErrWriteQueryBlocked on [SP_EXECUTESQL], got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

