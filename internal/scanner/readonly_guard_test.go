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
		{"quoted_dblink", `SELECT "dblink"('conn', 'DELETE FROM t')`},
		{"quoted_pg_sleep", `SELECT "pg_sleep"(1)`},
		{"comment_stacked_delete", "SELECT 1 /* ok */; DELETE FROM t"},
		{"cr_line_comment_delete", "SELECT 1 -- ok\rDELETE FROM t"},
		{"non_allowlisted_pragma", "SET TRANSACTION ISOLATION LEVEL SERIALIZABLE; SELECT 1"},
		{"only_pragma_no_select", "SET TRANSACTION READ ONLY"},
		{"mssql_deadlock_high", "SET DEADLOCK_PRIORITY HIGH; SELECT 1"},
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
		{"allowlisted_mssql_pragmas_deadlock_low", "SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; SELECT name FROM sys.databases"},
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
		{"mssql_bracket_forbidden_sp_executesql", storage.EngineMSSQL, "SELECT [SP_EXECUTESQL]()"},
		{"mssql_waitfor", storage.EngineMSSQL, "SELECT 1 WAITFOR DELAY '0:0:19'"},
		{"mssql_declare_while_set", storage.EngineMSSQL, "SELECT 1 DECLARE @i BIGINT=0 WHILE 1=1 SET @i+=1"},
		{"mssql_begin_tran_updlock_waitfor", storage.EngineMSSQL, "SELECT 1 BEGIN TRAN SELECT * FROM dbo.t WITH (UPDLOCK,HOLDLOCK) WAITFOR DELAY '0:0:19'"},
		{"mssql_next_value", storage.EngineMSSQL, "SELECT NEXT VALUE FOR dbo.Seq"},
		{"mssql_disable_trigger", storage.EngineMSSQL, "SELECT 1 DISABLE TRIGGER ALL ON dbo.t"},
		{"mssql_receive", storage.EngineMSSQL, "SELECT 1 RECEIVE TOP(1) * FROM dbo.q"},
		{"mssql_openquery", storage.EngineMSSQL, "SELECT * FROM OPENQUERY(LS,'DELETE FROM x')"},
		{"mssql_openrowset", storage.EngineMSSQL, "SELECT * FROM OPENROWSET('SQLNCLI', 'Server=a;', 'DELETE FROM x')"},
		{"mssql_opendatasource", storage.EngineMSSQL, "SELECT * FROM OPENDATASOURCE('SQLNCLI', 'Data Source=a;').db.dbo.t"},
		{"mssql_openxml", storage.EngineMSSQL, "SELECT * FROM OPENXML(1, '/root', 1)"},
		{"mssql_tablockx", storage.EngineMSSQL, "SELECT * FROM big WITH (TABLOCKX)"},
		{"mssql_fetch_last", storage.EngineMSSQL, "SELECT 1 FETCH LAST FROM cur"},
		{"mssql_fetch_cursor", storage.EngineMSSQL, "SELECT 1 FETCH cur INTO @x"},
		{"mssql_trailing_fetch", storage.EngineMSSQL, "SELECT 1 FETCH"},
		{"pg_ident_dollar_smuggling", storage.EnginePostgres, "SELECT 1 AS a$x$, pg_terminate_backend(pid) AS b$x$ FROM pg_stat_activity"},
		{"pg_ident_dollar_dollar_smuggling", storage.EnginePostgres, "SELECT 1 AS a$$, pg_sleep(5) AS b$$"},
		{"pg_unicode_escaped_ident", storage.EnginePostgres, `SELECT U&"pg\005fterminate\005fbackend"(pid) FROM pg_stat_activity`},
		{"pg_unicode_escaped_string", storage.EnginePostgres, `SELECT U&'test\0027; DELETE FROM t'`},
		{"pg_dblink", storage.EnginePostgres, "SELECT * FROM dblink('dbname=erp', 'DELETE FROM t') AS x(id int)"},
		{"pg_dblink_exec", storage.EnginePostgres, "SELECT dblink_exec('dbname=erp', 'DELETE FROM t')"},
		{"pg_pg_sleep", storage.EnginePostgres, "SELECT pg_sleep(1)"},
		{"pg_advisory_lock", storage.EnginePostgres, "SELECT pg_advisory_lock(1)"},
		{"pg_try_advisory_xact_lock", storage.EnginePostgres, "SELECT pg_try_advisory_xact_lock(1)"},
		{"pg_read_file", storage.EnginePostgres, "SELECT pg_read_file('/etc/passwd')"},
		{"pg_ls_dir", storage.EnginePostgres, "SELECT pg_ls_dir('.')"},
		{"pg_query_to_xml", storage.EnginePostgres, "SELECT query_to_xml('DELETE FROM t', false, true, '')"},
		{"pg_notify", storage.EnginePostgres, "SELECT pg_notify('ch', 'payload')"},
		{"pg_reload_conf", storage.EnginePostgres, "SELECT pg_reload_conf()"},
		{"pg_lo_creat", storage.EnginePostgres, "SELECT lo_creat(-1)"},
		{"pg_lowrite", storage.EnginePostgres, "SELECT lowrite(0, 'x')"},
		{"pg_nextval", storage.EnginePostgres, "SELECT nextval('public.tickets_id_seq')"},
		{"pg_setval", storage.EnginePostgres, "SELECT setval('public.tickets_id_seq', 100)"},
		{"pg_bracket_array_smuggling", storage.EnginePostgres, "SELECT a[1]; DELETE FROM t; SELECT a[2]"},
		{"pg_bracket_forbidden_exec", storage.EnginePostgres, "SELECT [EXEC]"},
		{"untyped_dollar_semicolon_smuggling", "", "SELECT $$ ; DELETE FROM t -- $$"},
		{"untyped_e_string_backslash_smuggling", "", `SELECT E'\'; DELETE FROM t --'`},
		{"untyped_bracket_semicolon_smuggling", "", "SELECT a[1]; DELETE FROM t; SELECT a[2]"},
		{"untyped_bracket_forbidden_sp_executesql", "", "SELECT [SP_EXECUTESQL]()"},
	}
	for _, tc := range blockedByEngine {
		t.Run("blocked_"+tc.name, func(t *testing.T) {
			err := ValidateReadOnlyQueryForEngine(tc.engine, tc.sql)
			if !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("expected ErrWriteQueryBlocked for (%q, %q), got %v", tc.engine, tc.sql, err)
			}
		})
	}

	// Valid dialect-native queries must succeed (including quoted statement words and OFFSET/FETCH pagination).
	allowedByEngine := []struct {
		name   string
		engine storage.EngineKind
		sql    string
	}{
		{"mssql_bracket_identifiers", storage.EngineMSSQL, "SELECT [dbo].[Orders].[id] FROM [dbo].[Orders]"},
		{"mssql_bracket_escaped_closing", storage.EngineMSSQL, "SELECT [col]]name] FROM [dbo].[Orders]"},
		{"mssql_quoted_statement_names", storage.EngineMSSQL, `SELECT [open], "close", "delete", [update], [fetch] FROM dbo.Orders`},
		{"mssql_offset_fetch_next", storage.EngineMSSQL, "SELECT id, name FROM dbo.Orders ORDER BY id OFFSET 10 ROWS FETCH NEXT 20 ROWS ONLY"},
		{"mssql_offset_fetch_first", storage.EngineMSSQL, "SELECT id, name FROM dbo.Orders ORDER BY id OFFSET 0 ROWS FETCH FIRST 1 ROWS ONLY"},
		{"pg_quoted_statement_names", storage.EnginePostgres, `SELECT "open", "close", "delete" FROM public.orders`},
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

	// Embedded statement checks: every banned statement/hint word is blocked unquoted after SELECT 1.
	for kw := range forbiddenStatements {
		for _, engine := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres} {
			if err := ValidateReadOnlyQueryForEngine(engine, "SELECT 1 "+kw+" FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("statement %s bypassed embedded check on engine %q: %v", kw, engine, err)
			}
		}
	}
	for kw := range mssqlForbiddenStatements {
		for _, engine := range []storage.EngineKind{"", storage.EngineMSSQL} {
			if err := ValidateReadOnlyQueryForEngine(engine, "SELECT 1 "+kw+" FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("MSSQL statement/hint %s bypassed embedded check on engine %q: %v", kw, engine, err)
			}
		}
	}
	// Every forbidden function must be blocked in embedded bare, double-quoted, and (MSSQL) bracketed forms.
	for fn := range forbiddenFunctions {
		for _, engine := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres} {
			if err := ValidateReadOnlyQueryForEngine(engine, "SELECT 1 "+fn+"() FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("function %s bypassed embedded bare check on engine %q: %v", fn, engine, err)
			}
			if err := ValidateReadOnlyQueryForEngine(engine, `SELECT "`+fn+`"() FROM t`); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("function %s bypassed double-quoted check on engine %q: %v", fn, engine, err)
			}
		}
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, "SELECT ["+fn+"]() FROM t"); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("function %s bypassed bracketed check on MSSQL: %v", fn, err)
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
	if err := roMSSQL.QueryRowContext(context.Background(), "SELECT [SP_EXECUTESQL]()").Err(); !errors.Is(err, ErrWriteQueryBlocked) {
		t.Fatalf("WrapReadOnlyDBForEngine(MSSQL) expected ErrWriteQueryBlocked on [SP_EXECUTESQL], got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestReadOnlyDBQueryInRollbackTx(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	ro := WrapReadOnlyDBForEngine(db, storage.EngineMSSQL)

	// Invalid SQL must be rejected BEFORE BeginTx is called.
	if _, cleanup, err := ro.QueryInRollbackTx(context.Background(), "DELETE FROM dbo.Orders"); !errors.Is(err, ErrWriteQueryBlocked) {
		if cleanup != nil {
			cleanup()
		}
		t.Fatalf("expected ErrWriteQueryBlocked before BeginTx, got %v", err)
	}

	// Valid SQL runs inside BeginTx -> QueryContext -> Rollback cleanup (idempotent).
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT 1`).WillReturnRows(sqlmock.NewRows([]string{"ok"}).AddRow(1))
	mock.ExpectRollback()

	rows, cleanup, err := ro.QueryInRollbackTx(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("QueryInRollbackTx: %v", err)
	}
	if !rows.Next() {
		t.Fatal("expected 1 row")
	}
	rows.Close()
	cleanup()
	cleanup() // Must be idempotent via sync.Once.

	// Query error must roll back immediately.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT fail`).WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, _, err := ro.QueryInRollbackTx(context.Background(), "SELECT fail"); err == nil {
		t.Fatal("expected query error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}


func TestValidateReadOnlyQueryPostgresHardening(t *testing.T) {
	pg := storage.EnginePostgres
	blocked := []struct{ name, sql string }{
		{"sql_text_argument", "SELECT * FROM ts_stat('SELECT to_tsvector(pg_terminate_backend(pid)::text) FROM pg_stat_activity')"},
		{"crosstab_text_argument", "SELECT * FROM crosstab('SELECT pg_terminate_backend(pid), 1, 1 FROM pg_stat_activity') AS ct(a bool, b int)"},
		{"non_ascii_dollar_tag", "SELECT $é$ ' $é$, pg_terminate_backend(1) --'"},
		{"non_ascii_identifier_dollar", "SELECT 1 AS é$x$, pg_terminate_backend(pid) AS é$x$ FROM pg_stat_activity"},
		{"unlisted_system_function", "SELECT pg_drop_replication_slot('s')"},
		{"unlisted_stats_reset", "SELECT pg_stat_reset_shared('bgwriter')"},
		{"quoted_system_function", `SELECT pg_catalog."pg_create_restore_point" ('x')`},
		{"system_function_comment_gap", "SELECT pg_switch_wal/**/()"},
		{"dblink_family", "SELECT dblink_connect_u('c', 'dbname=postgres')"},
		{"for_share", "SELECT * FROM t FOR SHARE"},
		{"for_key_share", "SELECT * FROM t FOR KEY SHARE"},
		{"unicode_line_separator_comment", "SELECT 1 --  , pg_terminate_backend(1)"},
		{"fullwidth_keyword", "SELECT 1 ＤＥＬＥＴＥ FROM t"},
	}
	for _, tc := range blocked {
		if err := ValidateReadOnlyQueryForEngine(pg, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Errorf("%s: expected ErrWriteQueryBlocked, got %v", tc.name, err)
		}
	}

	allowed := []struct{ name, sql string }{
		{"catalog_readers", "SELECT pg_get_functiondef(p.oid), pg_get_userbyid(p.proowner) FROM pg_catalog.pg_proc p"},
		{"size_helpers", "SELECT pg_size_pretty(pg_database_size(current_database()))"},
		{"system_relations", "SELECT pid, usename FROM pg_stat_activity JOIN pg_roles ON true"},
		{"accented_literal_and_quoted_ident", `SELECT "año", 'facturación' FROM ventas -- informe de gestión`},
	}
	for _, tc := range allowed {
		if err := ValidateReadOnlyQueryForEngine(pg, tc.sql); err != nil {
			t.Errorf("%s: expected query to pass, got %v", tc.name, err)
		}
	}

	if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, "SELECT 1 END CONVERSATION @h"); !errors.Is(err, ErrWriteQueryBlocked) {
		t.Errorf("mssql END CONVERSATION: expected ErrWriteQueryBlocked, got %v", err)
	}
}

func TestValidateReadOnlyQueryMSSQLLocalVariables(t *testing.T) {
	allowed := []string{
		"DECLARE @desde DATE = '2026-01-01'; DECLARE @hasta DATE = GETDATE(); SELECT * FROM dbo.Ventas WHERE Fecha BETWEEN @desde AND @hasta",
		"DECLARE @a INT = 1, @b INT = 2\nSELECT @a + @b AS total",
		"declare @id int; set @id = (SELECT MAX(Id) FROM dbo.Clientes); select * from dbo.Clientes where Id = @id",
		"DECLARE @n INT\nSET @n = 5\nSELECT TOP (@n) * FROM dbo.Ventas",
	}
	for _, q := range allowed {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); err != nil {
			t.Errorf("expected allowed on SQL Server, got %v for %q", err, q)
		}
	}
	blocked := []string{
		"DECLARE @s NVARCHAR(100) = N'DROP TABLE dbo.Ventas'; EXEC(@s)",
		"DECLARE @s NVARCHAR(100) = N'x'; EXEC sp_executesql @s",
		"DECLARE @s NVARCHAR(100) = N'x' SELECT 1 EXECUTE(@s)",
		"DECLARE @t TABLE (id INT); INSERT INTO @t VALUES (1); SELECT * FROM @t",
		"DECLARE @x INT = 1; UPDATE dbo.Ventas SET Total = @x; SELECT 1",
		"DECLARE @x INT = 1; DELETE FROM dbo.Ventas",
		"DECLARE @x INT = 1",
		"DECLARE c CURSOR FOR SELECT 1; SELECT 1",
		"SET NOCOUNT ON; SELECT 1",
		"SET IDENTITY_INSERT dbo.Ventas ON; SELECT 1",
		"DECLARE @x INT; SET @x = 1; WAITFOR DELAY '00:00:10'; SELECT @x",
		"DECLARE @x INT = 1; SELECT * INTO dbo.Copia FROM dbo.Ventas",
	}
	for _, q := range blocked {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); err == nil {
			t.Errorf("expected blocked on SQL Server: %q", q)
		}
	}
	// Variables stay blocked where the engine has no such syntax, and in engine-agnostic checks.
	for _, engine := range []storage.EngineKind{storage.EnginePostgres, storage.EngineMySQL, storage.EngineMariaDB, ""} {
		if err := ValidateReadOnlyQueryForEngine(engine, "DECLARE @a INT = 1; SELECT @a"); err == nil {
			t.Errorf("expected DECLARE blocked for engine %q", engine)
		}
	}
}

func TestValidateReadOnlyQueryMySQLAndMariaDBHardening(t *testing.T) {
	engines := []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB}

	allowed := []struct{ name, sql string }{
		{"backtick_identifiers", "SELECT `id`, `name`, `start` FROM `orders` LIMIT 10"},
		{"escaped_backtick", "SELECT `col``name` FROM `my``table`"},
		{"with_cte", "WITH cte AS (SELECT 1 AS n) SELECT * FROM cte"},
		{"show_grants", "SHOW GRANTS"},
		{"hash_line_comment", "# header comment\nSELECT 1 AS ok # inline comment"},
		{"windows_path_literal", `SELECT 'C:\temp\file.csv' AS path`},
		{"doubled_single_quote", "SELECT 'it''s fine' AS msg"},
		{"replace_string_fn", "SELECT REPLACE(name, 'a', 'b') FROM customers"},
	}

	blocked := []struct{ name, sql string }{
		{"mysql_exec_comment", "SELECT /*!50000 SLEEP(5)*/ 1"},
		{"mysql_exec_comment_plain", "SELECT /*! 1 */"},
		{"mariadb_exec_comment", "SELECT /*M!100201 1*/ 1"},
		{"into_outfile", "SELECT 1 INTO OUTFILE '/tmp/x'"},
		{"into_dumpfile", "SELECT 1 INTO DUMPFILE '/tmp/x'"},
		{"sleep_fn", "SELECT SLEEP(1)"},
		{"benchmark_fn", "SELECT BENCHMARK(1000, 1)"},
		{"get_lock_fn", "SELECT GET_LOCK('a', 1)"},
		{"release_lock_fn", "SELECT RELEASE_LOCK('a')"},
		{"load_file_fn", "SELECT LOAD_FILE('/etc/passwd')"},
		{"backtick_sleep_fn", "SELECT `SLEEP`(5)"},
		{"for_share", "SELECT * FROM t FOR SHARE"},
		{"lock_in_share_mode", "SELECT * FROM t LOCK IN SHARE MODE"},
		{"for_update", "SELECT * FROM t FOR UPDATE"},
		{"backslash_single_quote", `SELECT 'a\' ; DROP TABLE t -- '`},
		{"double_backslash_single_quote", `SELECT 'a\\' ; DROP TABLE t -- '`},
		{"backslash_double_quote", `SELECT "a\" ; DROP TABLE t -- "`},
		{"handler_open", "HANDLER t OPEN"},
		{"call_proc", "CALL sp_x()"},
		{"set_var", "SET @x = 1; SELECT 1"},
		{"use_db", "USE other_db; SELECT 1"},
		{"load_data", "LOAD DATA INFILE '/tmp/a' INTO TABLE t"},
		{"prepare_stmt", "PREPARE s FROM 'SELECT 1'"},
		{"flush_tables", "FLUSH TABLES"},
	}

	for _, engine := range engines {
		for _, tc := range allowed {
			t.Run(string(engine)+"_allowed_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(engine, tc.sql); err != nil {
					t.Fatalf("expected nil for %q on %s, got %v", tc.sql, engine, err)
				}
			})
		}
		for _, tc := range blocked {
			t.Run(string(engine)+"_blocked_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(engine, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
					t.Fatalf("expected ErrWriteQueryBlocked for %q on %s, got %v", tc.sql, engine, err)
				}
			})
		}
	}
}

func TestReadOnlyDBQueryInReadOnlyRollbackTx(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	ro := WrapReadOnlyDBForEngine(db, storage.EngineMySQL)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT 1").WillReturnRows(sqlmock.NewRows([]string{"one"}).AddRow(1))
	mock.ExpectRollback()

	rows, cleanup, err := ro.QueryInReadOnlyRollbackTx(context.Background(), "SELECT 1")
	if err != nil {
		t.Fatalf("QueryInReadOnlyRollbackTx: %v", err)
	}
	if !rows.Next() {
		t.Fatalf("expected a row")
	}
	var v int
	if err := rows.Scan(&v); err != nil || v != 1 {
		t.Fatalf("unexpected row scan: v=%d err=%v", v, err)
	}
	cleanup()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations: %v", err)
	}
}

func TestReadOnlyDBQueryInRollbackTxCancelBeforeCleanup(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	ro := WrapReadOnlyDBForEngine(db, storage.EngineMySQL)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT 1").WillReturnRows(sqlmock.NewRows([]string{"one"}).AddRow(1).AddRow(2))
	mock.ExpectRollback()

	ctx, cancel := context.WithCancel(context.Background())
	rows, cleanup, err := ro.QueryInReadOnlyRollbackTx(ctx, "SELECT 1")
	if err != nil {
		cancel()
		t.Fatalf("QueryInReadOnlyRollbackTx: %v", err)
	}
	if !rows.Next() {
		cancel()
		cleanup()
		t.Fatalf("expected first row")
	}
	// Simulate early truncation cancelling ctx before cleanup() runs.
	cancel()
	cleanup()

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock expectations after cancel+cleanup: %v", err)
	}
}

func TestValidateReadOnlyQueryPR1A1A2D1D2(t *testing.T) {
	// A1: MySQL/MariaDB comment smuggling and NUL-byte rejection in all engines.
	a1MySQLBlocked := []struct{ name, sql string }{
		{"dash_no_space_for_share", "SELECT * FROM t WHERE id=1 --1 FOR SHARE"},
		{"dash_no_space_sleep", "SELECT 1 --1 + SLEEP(50)"},
		{"dash_no_space_into_outfile", "SELECT 1 --1 INTO OUTFILE '/tmp/x'"},
		{"non_nested_block_comment_for_update", "SELECT * FROM t /* /* */ FOR UPDATE # */ */"},
		{"hash_cr_quote_smuggling", "SELECT 1 # \r ' \n INTO OUTFILE \"/tmp/x\" # '"},
		{"dash_cr_quote_smuggling", "SELECT 1 -- \r ' \n INTO OUTFILE \"/tmp/x\" -- '"},
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, tc := range a1MySQLBlocked {
			t.Run("a1_"+string(eng)+"_blocked_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(eng, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
					t.Fatalf("expected ErrWriteQueryBlocked for (%s, %q), got %v", eng, tc.sql, err)
				}
			})
		}
		a1MySQLAllowed := []struct{ name, sql string }{
			{"dash_space_comment", "SELECT 1 -- valid comment\nFROM t"},
			{"dash_newline_comment", "SELECT 1 --\nFROM t"},
			{"dash_eof_comment", "SELECT 1 --"},
			{"double_negation_safe", "SELECT 1 --1 AS two"},
		}
		for _, tc := range a1MySQLAllowed {
			t.Run("a1_"+string(eng)+"_allowed_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(eng, tc.sql); err != nil {
					t.Fatalf("expected nil for (%s, %q), got %v", eng, tc.sql, err)
				}
			})
		}
	}
	for _, eng := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres, storage.EngineMySQL, storage.EngineMariaDB} {
		for _, sqlText := range []string{"SELECT 1\x00", "SELECT 'a\x00b'"} {
			if err := ValidateReadOnlyQueryForEngine(eng, sqlText); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("expected NUL byte blocked for (%q, %q), got %v", eng, sqlText, err)
			}
		}
	}

	// A2: MySQL/MariaDB side-effect function prefixes (only when followed by '(') and NEXT VALUE FOR.
	a2Blocked := []struct{ name, sql string }{
		{"group_replication", "SELECT group_replication_set_as_primary('uuid')"},
		{"group_replication_backtick", "SELECT `group_replication_set_as_primary`('uuid')"},
		{"async_failover", "SELECT asynchronous_connection_failover_delete_source('ch','h',3306,'')"},
		{"keyring", "SELECT keyring_key_remove('k')"},
		{"audit_log", "SELECT audit_log_rotate()"},
		{"version_tokens", "SELECT version_tokens_set('a=1')"},
		{"master_gtid_wait", "SELECT MASTER_GTID_WAIT('0-1-1')"},
		{"wait_until_gtids", "SELECT WAIT_UNTIL_SQL_THREAD_AFTER_GTIDS('0-1-1')"},
		{"spider_direct_sql", "SELECT spider_bg_direct_sql('DELETE FROM t', '', 'srv \"s\"')"},
		{"next_value_for", "SELECT NEXT VALUE FOR s"},
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, tc := range a2Blocked {
			t.Run("a2_"+string(eng)+"_blocked_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(eng, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
					t.Fatalf("expected ErrWriteQueryBlocked for (%s, %q), got %v", eng, tc.sql, err)
				}
			})
		}
		for _, sqlText := range []string{
			"SELECT master_id, wait_time, keyring_name, spider_code FROM t",
			"SELECT `master_id`, `wait_time` FROM t",
		} {
			if err := ValidateReadOnlyQueryForEngine(eng, sqlText); err != nil {
				t.Fatalf("expected normal columns allowed for (%s, %q), got %v", eng, sqlText, err)
			}
		}
	}
	// Prefix restrictions are MySQL-family only; custom PG/MSSQL functions like wait_hours() stay allowed.
	for _, eng := range []storage.EngineKind{storage.EngineMSSQL, storage.EnginePostgres} {
		if err := ValidateReadOnlyQueryForEngine(eng, "SELECT wait_hours(a, b) FROM t"); err != nil {
			t.Fatalf("expected non-MySQL wait_hours() allowed on %s, got %v", eng, err)
		}
	}

	// D1: MSSQL ADD, 4-part linked-server references, and server filesystem functions.
	d1Blocked := []struct{ name, sql string }{
		{"add_signature", "SELECT 1 ADD SIGNATURE TO dbo.p BY CERTIFICATE c"},
		{"add_counter_signature", "SELECT 1 ADD COUNTER SIGNATURE TO dbo.p BY CERTIFICATE c"},
		{"four_part_bracket_linked", "SELECT * FROM [OTRO].master.sys.databases"},
		{"four_part_bare_linked", "SELECT * FROM OTRO.master.sys.databases"},
		{"four_part_ip_linked", "SELECT * FROM [10.0.0.1].master.sys.databases"},
		{"four_part_omitted_schema", "SELECT * FROM [OTRO].master..sysobjects"},
		{"four_part_omitted_both", "SELECT * FROM OTRO...t"},
		{"four_part_spaces", "SELECT * FROM [OTRO] . master . sys . databases"},
		{"four_part_wildcard_star", "SELECT [OTRO].master.sys.databases.*"},
		{"fn_xe_file_target_read_file", "SELECT * FROM sys.fn_xe_file_target_read_file('*.xel', NULL, NULL, NULL)"},
		{"fn_get_audit_file", "SELECT * FROM sys.fn_get_audit_file('C:\\audit\\*.sqlaudit', DEFAULT, DEFAULT)"},
		{"fn_get_audit_file_bracket", "SELECT * FROM sys.[fn_get_audit_file]('C:\\audit\\*.sqlaudit', DEFAULT, DEFAULT)"},
		{"fn_trace_gettable", "SELECT * FROM sys.fn_trace_gettable('C:\\trace.trc', DEFAULT)"},
		{"dm_os_file_exists", "SELECT * FROM sys.dm_os_file_exists('C:\\Windows\\win.ini')"},
		{"dm_os_enumerate_filesystem", "SELECT * FROM sys.dm_os_enumerate_filesystem('C:\\', '*')"},
	}
	for _, tc := range d1Blocked {
		t.Run("d1_mssql_blocked_"+tc.name, func(t *testing.T) {
			if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("expected ErrWriteQueryBlocked for %q, got %v", tc.sql, err)
			}
		})
	}
	for _, sqlText := range []string{
		"SELECT * FROM master.sys.databases",
		"SELECT db.dbo.Orders.* FROM db.dbo.Orders",
		"SELECT [dbo].[Orders].[id] FROM [dbo].[Orders]",
	} {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, sqlText); err != nil {
			t.Fatalf("expected 3-part MSSQL query allowed for %q, got %v", sqlText, err)
		}
	}

	// D2: Normal columns named lock, backup, dblink_conn allowed across all engines without opening holes.
	d2Allowed := []string{
		"SELECT lock FROM t",
		"SELECT backup FROM t",
		"SELECT dblink_conn FROM t",
		"SELECT t.lock, t.backup, t.dblink_conn FROM t WHERE lock = 1 AND backup IS NOT NULL ORDER BY backup",
		"SELECT * FROM t WHERE lock IN (1, 2)",
		"SELECT 1 AS backup FROM t",
	}
	for _, eng := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres, storage.EngineMySQL, storage.EngineMariaDB} {
		for _, sqlText := range d2Allowed {
			if err := ValidateReadOnlyQueryForEngine(eng, sqlText); err != nil {
				t.Fatalf("D2 expected allowed for (%q, %q), got %v", eng, sqlText, err)
			}
		}
	}
	// Ensure LOCK / BACKUP / dblink_conn attacks remain strictly blocked.
	d2StillBlocked := []struct {
		engine storage.EngineKind
		sql    string
	}{
		{storage.EngineMySQL, "SELECT * FROM t LOCK IN SHARE MODE"},
		{storage.EngineMariaDB, "SELECT * FROM t LOCK /*c*/ IN SHARE MODE"},
		{storage.EnginePostgres, "LOCK TABLE t IN ACCESS EXCLUSIVE MODE"},
		{storage.EngineMSSQL, "BACKUP DATABASE erp TO DISK = 'C:\\b.bak'"},
		{storage.EngineMSSQL, "SELECT 1 FROM t AS x BACKUP DATABASE erp TO DISK = 'C:\\b.bak'"},
		{storage.EngineMSSQL, "SELECT 1 WHERE 1=1 BACKUP LOG erp TO DISK = 'C:\\b.bak'"},
		{storage.EngineMSSQL, "SELECT 1 FROM t BACKUP UNKNOWN_FUTURE"},
		{storage.EnginePostgres, "SELECT dblink_conn('dbname=erp', 'DELETE FROM t')"},
	}
	for _, tc := range d2StillBlocked {
		if err := ValidateReadOnlyQueryForEngine(tc.engine, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("D2 attack must remain blocked for (%q, %q), got %v", tc.engine, tc.sql, err)
		}
	}
}

func TestValidateReadOnlyQueryPR1F1F2F4(t *testing.T) {
	// F1: Control bytes before '(' (e.g. ABS\x01(-5), fn_get_audit_file\x01(...)) and sys.fn_dump_dblog.
	f1Blocked := []struct {
		name   string
		engine storage.EngineKind
		sql    string
	}{
		{"mssql_ctrl_abs", storage.EngineMSSQL, "SELECT ABS\x01(-5)"},
		{"mssql_ctrl_fn_get_audit_file", storage.EngineMSSQL, "SELECT * FROM sys.fn_get_audit_file\x01('C:\\a.sqlaudit', DEFAULT, DEFAULT)"},
		{"mssql_ctrl_fn_xe", storage.EngineMSSQL, "SELECT * FROM sys.fn_xe_file_target_read_file\x02('*.xel', NULL, NULL, NULL)"},
		{"mssql_ctrl_del", storage.EngineMSSQL, "SELECT ABS\x7f(-5)"},
		{"pg_ctrl_sleep", storage.EnginePostgres, "SELECT pg_sleep\x01(1)"},
		{"mysql_ctrl_sleep", storage.EngineMySQL, "SELECT SLEEP\x01(1)"},
		{"mssql_fn_dump_dblog", storage.EngineMSSQL, "SELECT * FROM sys.fn_dump_dblog(NULL, NULL, 'DISK', 1, NULL)"},
		{"mssql_fn_dump_dblog_bracket", storage.EngineMSSQL, "SELECT * FROM sys.[fn_dump_dblog](NULL)"},
		{"mssql_fn_dump_dblog_bare", storage.EngineMSSQL, "SELECT fn_dump_dblog(NULL)"},
	}
	for _, tc := range f1Blocked {
		t.Run("f1_blocked_"+tc.name, func(t *testing.T) {
			if err := ValidateReadOnlyQueryForEngine(tc.engine, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("F1 expected ErrWriteQueryBlocked for (%s, %q), got %v", tc.engine, tc.sql, err)
			}
		})
	}

	// F2: Additional MySQL/MariaDB side-effect function prefixes (only when followed by '(').
	f2Blocked := []struct{ name, sql string }{
		{"version_token_lock_exclusive", "SELECT version_token_lock_exclusive('a',10)"},
		{"version_token_lock_shared", "SELECT version_token_lock_shared('a',10)"},
		{"version_token_backtick", "SELECT `version_token_lock_exclusive`('a',10)"},
		{"service_get_read_locks", "SELECT service_get_read_locks('ns','a',10)"},
		{"service_release_locks", "SELECT service_release_locks('ns')"},
		{"set_firewall_mode", "SELECT set_firewall_mode('u@%','OFF')"},
		{"mysql_firewall_flush", "SELECT mysql_firewall_flush_status()"},
		{"sp_set_firewall", "SELECT sp_set_firewall_mode('u@%','OFF')"},
		{"masking_dictionary", "SELECT masking_dictionary_remove('d')"},
		{"gen_dictionary", "SELECT gen_dictionary_drop('d')"},
		{"gen_blocklist", "SELECT gen_blocklist('x','a','b')"},
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, tc := range f2Blocked {
			t.Run("f2_"+string(eng)+"_blocked_"+tc.name, func(t *testing.T) {
				if err := ValidateReadOnlyQueryForEngine(eng, tc.sql); !errors.Is(err, ErrWriteQueryBlocked) {
					t.Fatalf("F2 expected ErrWriteQueryBlocked for (%s, %q), got %v", eng, tc.sql, err)
				}
			})
		}
		if err := ValidateReadOnlyQueryForEngine(eng, "SELECT version_token, set_firewall, gen_blocklist FROM t"); err != nil {
			t.Fatalf("F2 expected non-call columns allowed on %s, got %v", eng, err)
		}
	}

	// F4.1: Unicode letters and digits in bare identifiers across all engines; reject weird spaces/format chars.
	f4UnicodeAllowed := []string{
		"SELECT año FROM t",
		"SELECT descripción FROM tabla",
		"SELECT código_2, ñandú FROM catálogo WHERE año = 2026",
	}
	for _, eng := range []storage.EngineKind{"", storage.EngineMSSQL, storage.EnginePostgres, storage.EngineMySQL, storage.EngineMariaDB} {
		for _, q := range f4UnicodeAllowed {
			if err := ValidateReadOnlyQueryForEngine(eng, q); err != nil {
				t.Fatalf("F4.1 expected Unicode ident allowed for (%q, %q), got %v", eng, q, err)
			}
		}
		for _, bad := range []string{
			"SELECT 1\u00a0FROM t",
			"SELECT\u200b1 FROM t",
			"SELECT 1 \u202e FROM t",
			"SELECT \ufeff1 FROM t",
			"SELECT 1；DELETE FROM t",
			"SELECT 100€ FROM t",
		} {
			if err := ValidateReadOnlyQueryForEngine(eng, bad); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("F4.1 expected weird Unicode char blocked for (%q, %q), got %v", eng, bad, err)
			}
		}
	}

	// F4.2: MSSQL 4-part names allowed in column/XML-method position, blocked in table position (FROM/JOIN/APPLY/comma).
	f4MSSQLAllowed := []string{
		"SELECT mydb.dbo.tbl.col FROM mydb.dbo.tbl",
		"SELECT dbo.t.doc.value('x','int') FROM dbo.t",
		"SELECT mydb.dbo.tbl.col AS c FROM mydb.dbo.tbl WHERE mydb.dbo.tbl.col = 1 ORDER BY mydb.dbo.tbl.col",
		"SELECT (SELECT TOP 1 mydb.dbo.tbl.col FROM mydb.dbo.tbl) AS x",
	}
	for _, q := range f4MSSQLAllowed {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); err != nil {
			t.Fatalf("F4.2 expected MSSQL 4-part column/XML allowed for %q, got %v", q, err)
		}
	}
	f4MSSQLBlocked := []string{
		"SELECT * FROM [OTRO].master.sys.databases",
		"SELECT * FROM dbo.t, [OTRO].master.sys.databases",
		"SELECT * FROM dbo.t a, [OTRO].master.sys.databases b",
		"SELECT * FROM dbo.t WITH (NOLOCK), [OTRO].master.sys.databases",
		"SELECT * FROM dbo.t JOIN [OTRO].master.sys.databases d ON d.name = t.name",
		"SELECT * FROM dbo.t CROSS APPLY [OTRO].master.dbo.tvf(1)",
		"SELECT * FROM ([OTRO].master.sys.databases JOIN dbo.t ON 1=1)",
		"SELECT [OTRO].master.sys.databases.*",
	}
	for _, q := range f4MSSQLBlocked {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("F4.2 expected MSSQL 4-part table ref blocked for %q, got %v", q, err)
		}
	}

	// F4.3 & F4.4: MySQL CTE/JOIN with prefix names, USE INDEX/KEY, and unquoted columns start/begin/reset/change/flush.
	f4MySQLAllowed := []string{
		"WITH master_cte (id) AS (SELECT 1) SELECT * FROM master_cte",
		"WITH RECURSIVE master_cte (id) AS (SELECT 1) SELECT * FROM master_cte",
		"WITH c1 AS (SELECT 1), master_cte (id) AS (SELECT 2) SELECT * FROM master_cte",
		"SELECT * FROM a JOIN master_x (y)",
		"SELECT * FROM (SELECT 1) AS master_x (y)",
		"SELECT * FROM t USE INDEX (i)",
		"SELECT * FROM t USE KEY (i)",
		"SELECT start, begin, reset, change, flush FROM t WHERE start > 0 AND begin < 10 ORDER BY change, flush",
		"SELECT t.start, t.begin, t.reset, t.change, t.flush FROM t",
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, q := range f4MySQLAllowed {
			if err := ValidateReadOnlyQueryForEngine(eng, q); err != nil {
				t.Fatalf("F4.3/4 expected allowed on %s for %q, got %v", eng, q, err)
			}
		}
		f4MySQLStillBlocked := []string{
			"SELECT 1, master_gtid_wait('0-1-1')",
			"SELECT 1, version_token_lock_exclusive('a',10)",
			"SELECT * FROM a JOIN b ON master_gtid_wait('0-1-1') = 0",
			"USE other_db",
			"SELECT 1; USE other_db",
			"SELECT 1 USE other_db",
			"FLUSH TABLES",
			"SELECT 1 FLUSH TABLES",
			"START TRANSACTION",
			"BEGIN",
		}
		for _, q := range f4MySQLStillBlocked {
			if err := ValidateReadOnlyQueryForEngine(eng, q); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("F4.3/4 attack must stay blocked on %s for %q, got %v", eng, q, err)
			}
		}
	}
}

func TestPR1ReadOnlyGuardG2G3G4(t *testing.T) {
	// G2: SQL Server numeric literal glued directly to a keyword/statement.
	g2Blocked := []string{
		"SELECT 0xPRINT 'x'",
		"SELECT 1e0PRINT 'x'",
		"SELECT 0xTRUNCATE TABLE dbo.t",
		"SELECT 1e0DROP TABLE dbo.t",
		"SELECT 0xEXEC('SELECT 1')",
		"SELECT 0xWAITFOR DELAY '01:00'",
		"SELECT 0xROLLBACK 0xTRUNCATE TABLE dbo.t",
		"SELECT 1.5e+2DROP TABLE dbo.t",
		"SELECT .5e0PRINT 'x'",
		"SELECT 0XDROP TABLE dbo.t",
	}
	for _, q := range g2Blocked {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("G2 expected MSSQL blocked for %q, got %v", q, err)
		}
	}
	g2Allowed := []string{
		"SELECT 0x0102, 1.5e2, .5e-2, col0x1, c1e0 FROM dbo.t",
		"SELECT 0x, 0xABCDEF, 1e+0, 1.0e-5, 42 FROM dbo.t",
	}
	for _, q := range g2Allowed {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); err != nil {
			t.Fatalf("G2 expected MSSQL allowed for %q, got %v", q, err)
		}
	}

	// G3: MySQL/MariaDB dangerous function after FROM must NOT be exempted.
	g3Blocked := []string{
		"SELECT EXTRACT(DAY FROM keyring_key_remove('k'))",
		"SELECT TRIM(BOTH 'z' FROM spider_direct_sql('DELETE FROM t','','x'))",
		"SELECT EXTRACT(SECOND FROM wait_for_executed_gtid_set('x'))",
		"SELECT TRIM(LEADING 'a' FROM master_gtid_wait('0-1-1'))",
	}
	g3Allowed := []string{
		"SELECT * FROM master_table",
		"WITH master_cte (id) AS (SELECT 1) SELECT * FROM master_cte",
		"SELECT * FROM a JOIN master_x (y) ON 1=1",
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, q := range g3Blocked {
			if err := ValidateReadOnlyQueryForEngine(eng, q); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("G3 expected %s blocked for %q, got %v", eng, q, err)
			}
		}
		for _, q := range g3Allowed {
			if err := ValidateReadOnlyQueryForEngine(eng, q); err != nil {
				t.Fatalf("G3 expected %s allowed for %q, got %v", eng, q, err)
			}
		}
	}

	// G4.1: MSSQL 4-part linked-server refs inside { oj ... } or after alias named offset/window.
	g4MSSQLBlocked := []string{
		"SELECT * FROM { oj SRV.db.dbo.t LEFT OUTER JOIN b ON 1=1 }",
		"SELECT * FROM dbo.a offset, SRV.db.dbo.t",
		"SELECT * FROM dbo.a AS window, SRV.db.dbo.t",
		"SELECT * FROM dbo.a window, SRV.db.dbo.t",
		"SELECT * FROM dbo.a AS offset, SRV.db.dbo.t",
		"SELECT * FROM dbo.a fetch, SRV.db.dbo.t",
	}
	for _, q := range g4MSSQLBlocked {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); !errors.Is(err, ErrWriteQueryBlocked) {
			t.Fatalf("G4.1 expected MSSQL blocked for %q, got %v", q, err)
		}
	}
	g4MSSQLAllowed := []string{
		"SELECT mydb.dbo.tbl.col FROM mydb.dbo.tbl",
		"SELECT dbo.t.doc.value('x','int') FROM dbo.t",
		"SELECT * FROM dbo.a ORDER BY id OFFSET 0 ROWS FETCH NEXT 10 ROWS ONLY",
	}
	for _, q := range g4MSSQLAllowed {
		if err := ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, q); err != nil {
			t.Fatalf("G4.1 expected MSSQL allowed for %q, got %v", q, err)
		}
	}

	// G4.2: MySQL/MariaDB comma-separated valid column names matching conditional command keywords.
	g4MySQLAllowed := []string{
		"SELECT flush, status FROM t",
		"SELECT start, slave FROM t",
		"SELECT reset, query FROM t",
		"SELECT begin, work FROM t",
		"SELECT change, master FROM t",
	}
	g4MySQLBlocked := []string{
		"FLUSH STATUS",
		"START SLAVE",
		"RESET QUERY CACHE",
		"SELECT 1 FLUSH STATUS",
		"SELECT 1 START SLAVE",
		"SELECT 1 RESET QUERY CACHE",
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for _, q := range g4MySQLAllowed {
			if err := ValidateReadOnlyQueryForEngine(eng, q); err != nil {
				t.Fatalf("G4.2 expected %s allowed for %q, got %v", eng, q, err)
			}
		}
		for _, q := range g4MySQLBlocked {
			if err := ValidateReadOnlyQueryForEngine(eng, q); !errors.Is(err, ErrWriteQueryBlocked) {
				t.Fatalf("G4.2 expected %s blocked for %q, got %v", eng, q, err)
			}
		}
	}
}
