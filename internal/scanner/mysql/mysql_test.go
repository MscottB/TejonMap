package mysql

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldriver "github.com/go-sql-driver/mysql"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestNewAndEngineType(t *testing.T) {
	if got := New(storage.EngineMySQL).EngineType(); got != storage.EngineMySQL {
		t.Fatalf("expected mysql, got %q", got)
	}
	if got := New(storage.EngineMariaDB).EngineType(); got != storage.EngineMariaDB {
		t.Fatalf("expected mariadb, got %q", got)
	}
	if got := New("").EngineType(); got != storage.EngineMySQL {
		t.Fatalf("expected default mysql, got %q", got)
	}
}

func TestBuildConfigDefaultsAndTLS(t *testing.T) {
	base := scanner.ServerConfig{
		Host:     "db.internal",
		Username: "tejonmap_ro",
		Password: "secret",
		AuthMode: storage.AuthSQL,
	}

	mc, err := BuildConfig(base, "sales")
	if err != nil {
		t.Fatalf("BuildConfig default TLS: %v", err)
	}
	if mc.Addr != "db.internal:3306" {
		t.Fatalf("expected default port 3306, got %q", mc.Addr)
	}
	if mc.DBName != "sales" {
		t.Fatalf("expected db sales, got %q", mc.DBName)
	}
	if mc.MultiStatements || mc.AllowAllFiles || mc.AllowCleartextPasswords {
		t.Fatalf("expected strict read-only driver flags disabled")
	}
	if mc.TLS == nil || mc.TLS.InsecureSkipVerify || mc.TLS.ServerName != "db.internal" || mc.TLS.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unexpected verified TLS config: %+v", mc.TLS)
	}
	if mc.ConnectionAttributes != "program_name:TejonMap_RO" {
		t.Fatalf("unexpected ConnectionAttributes: %q", mc.ConnectionAttributes)
	}
	if _, err := mysqldriver.NewConnector(mc); err != nil {
		t.Fatalf("NewConnector(default TLS): %v", err)
	}

	// TrustServerCert with TLSTrue sets InsecureSkipVerify without touching global registry.
	trustCfg := base
	trustCfg.TLSMode = storage.TLSTrue
	trustCfg.TrustServerCert = true
	mcTrust, err := BuildConfig(trustCfg, "")
	if err != nil {
		t.Fatalf("BuildConfig trust cert: %v", err)
	}
	if mcTrust.TLS == nil || !mcTrust.TLS.InsecureSkipVerify || mcTrust.TLS.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unexpected trust TLS config: %+v", mcTrust.TLS)
	}
	if _, err := mysqldriver.NewConnector(mcTrust); err != nil {
		t.Fatalf("NewConnector(trust TLS): %v", err)
	}

	// TLSStrict ignores TrustServerCert and verifies hostname.
	strictCfg := base
	strictCfg.TLSMode = storage.TLSStrict
	strictCfg.TrustServerCert = true
	mcStrict, err := BuildConfig(strictCfg, "")
	if err != nil {
		t.Fatalf("BuildConfig strict: %v", err)
	}
	if mcStrict.TLS == nil || mcStrict.TLS.InsecureSkipVerify || mcStrict.TLS.ServerName != "db.internal" {
		t.Fatalf("expected strict TLS verification, got %+v", mcStrict.TLS)
	}
	if _, err := mysqldriver.NewConnector(mcStrict); err != nil {
		t.Fatalf("NewConnector(strict TLS): %v", err)
	}

	// TLSDisable turns off TLS.
	disCfg := base
	disCfg.TLSMode = storage.TLSDisable
	mcDis, err := BuildConfig(disCfg, "")
	if err != nil {
		t.Fatalf("BuildConfig disable: %v", err)
	}
	if mcDis.TLSConfig != "false" || mcDis.TLS != nil {
		t.Fatalf("expected disabled TLS, got %q / %+v", mcDis.TLSConfig, mcDis.TLS)
	}
	if _, err := mysqldriver.NewConnector(mcDis); err != nil {
		t.Fatalf("NewConnector(disable TLS): %v", err)
	}

	// Legacy TLS 1.0 rejected.
	legCfg := base
	legCfg.TLSMode = storage.TLSLegacyTLS10
	if _, err := BuildConfig(legCfg, ""); err == nil {
		t.Fatalf("expected legacy_tls10 to be rejected")
	}

	// Unsupported auth mode rejected.
	badAuth := base
	badAuth.AuthMode = storage.AuthWindowsSSPI
	if _, err := BuildConfig(badAuth, ""); err == nil {
		t.Fatalf("expected windows_sspi to be rejected")
	}
}

func TestTestAndAuditMySQL8GreenRedAmber(t *testing.T) {
	cases := []struct {
		name           string
		engine         storage.EngineKind
		version        string
		comment        string
		grants         []string
		wantStatus     storage.AuditStatus
		wantIssueCodes []string
		wantWarningSub string
	}{
		{
			name:       "mysql8_green_least_privilege",
			engine:     storage.EngineMySQL,
			version:    "8.0.36",
			comment:    "MySQL Community Server - GPL",
			grants:     []string{"GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `tejonmap_ro`@`%`"},
			wantStatus: storage.AuditGreen,
		},
		{
			name:           "mysql8_usage_only_is_red_not_amber",
			engine:         storage.EngineMySQL,
			version:        "8.0.36",
			comment:        "MySQL Community Server - GPL",
			grants:         []string{"GRANT USAGE ON *.* TO `tejonmap_ro`@`%`", "GRANT SELECT ON `sales`.* TO `tejonmap_ro`@`%`"},
			wantStatus:     storage.AuditRed,
			wantIssueCodes: []string{"MISSING_PROCESS", "MISSING_SHOW_VIEW", "MISSING_SHOW_ROUTINE"},
		},
		{
			name:           "mysql8_write_and_grant_option_is_amber",
			engine:         storage.EngineMySQL,
			version:        "8.4.2",
			comment:        "MySQL Community Server - GPL",
			grants:         []string{"GRANT SELECT, INSERT, SHOW VIEW, PROCESS, SHOW_ROUTINE ON *.* TO `app`@`%` WITH GRANT OPTION"},
			wantStatus:     storage.AuditAmber,
			wantIssueCodes: []string{"EXCESSIVE_SERVER_PERMISSION"},
		},
		{
			name:           "mariadb_registered_as_mysql_warns_and_uses_mariadb_rules",
			engine:         storage.EngineMySQL,
			version:        "10.11.7-MariaDB",
			comment:        "mariadb.org binary distribution",
			grants:         []string{"GRANT SELECT, PROCESS, SHOW VIEW ON *.* TO `tejonmap_ro`@`%`"},
			wantStatus:     storage.AuditGreen,
			wantWarningSub: "reports MariaDB",
		},
		{
			name:           "mysql57_without_mysql_proc_warns",
			engine:         storage.EngineMySQL,
			version:        "5.7.44",
			comment:        "MySQL Community Server (GPL)",
			grants:         []string{"GRANT PROCESS, SHOW VIEW ON *.* TO `tejonmap_ro`@`%`", "GRANT SELECT ON `sales`.* TO `tejonmap_ro`@`%`"},
			wantStatus:     storage.AuditGreen,
			wantWarningSub: "mysql.proc",
		},
		{
			name:           "mariadb_db_execute_is_amber",
			engine:         storage.EngineMariaDB,
			version:        "11.4.2-MariaDB",
			comment:        "MariaDB Server",
			grants:         []string{"GRANT USAGE ON *.* TO `app`@`%`", "GRANT SELECT, EXECUTE ON `sales`.* TO `app`@`%`"},
			wantStatus:     storage.AuditAmber,
			wantIssueCodes: []string{"EXCESSIVE_DB_PRIVILEGE"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			mock.ExpectQuery(`SELECT VERSION\(\)`).
				WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow(tc.version, tc.comment, "tejonmap_ro@%"))
			grantRows := sqlmock.NewRows([]string{"Grants"})
			for _, g := range tc.grants {
				grantRows.AddRow(g)
			}
			mock.ExpectQuery(`SHOW GRANTS`).WillReturnRows(grantRows)

			sc := newWithOpener(tc.engine, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
			rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{
				Host:     "localhost",
				Username: "tejonmap_ro",
				DefaultDB: "sales",
			})
			if err != nil {
				t.Fatalf("TestAndAudit: %v", err)
			}
			if rep.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q (issues=%+v)", rep.Status, tc.wantStatus, rep.Issues)
			}
			for _, wantCode := range tc.wantIssueCodes {
				found := false
				for _, iss := range rep.Issues {
					if iss.Code == wantCode {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("expected issue code %q in %+v", wantCode, rep.Issues)
				}
			}
			if tc.wantWarningSub != "" {
				joined := strings.Join(rep.Warnings, "\n")
				if !strings.Contains(joined, tc.wantWarningSub) {
					t.Fatalf("expected warning containing %q, got %q", tc.wantWarningSub, joined)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("sqlmock: %v", err)
			}
		})
	}
}

func TestGenerateReadOnlyScriptVariants(t *testing.T) {
	scMySQL := New(storage.EngineMySQL)
	script8 := scMySQL.GenerateReadOnlyScript(
		scanner.ServerConfig{DefaultDB: "sales"},
		scanner.AuditReport{EngineVersion: "8.0.36", EngineMajorVersion: 8, Status: storage.AuditRed},
	)
	if !strings.Contains(script8, "GRANT SHOW_ROUTINE ON *.* TO 'tejonmap_ro'@'%';") {
		t.Fatalf("expected SHOW_ROUTINE for MySQL 8.0.36, got:\n%s", script8)
	}
	if !strings.Contains(script8, "GRANT SELECT, SHOW VIEW ON `sales`.*") {
		t.Fatalf("expected quoted target DB in script, got:\n%s", script8)
	}

	scMaria := New(storage.EngineMariaDB)
	scriptMaria := scMaria.GenerateReadOnlyScript(
		scanner.ServerConfig{},
		scanner.AuditReport{EngineVersion: "11.4.2-MariaDB", EngineMajorVersion: 11, Status: storage.AuditAmber, Issues: []scanner.AuditIssue{{
			Code:     "EXCESSIVE_SERVER_PERMISSION",
			Severity: string(storage.AuditAmber),
			Message:  "Account holds SUPER server privilege",
			Detail:   "Revoke SUPER",
		}}},
	)
	if !strings.Contains(scriptMaria, "GRANT SELECT ON mysql.proc TO 'tejonmap_ro'@'%';") {
		t.Fatalf("expected mysql.proc grant for MariaDB, got:\n%s", scriptMaria)
	}
	if !strings.Contains(scriptMaria, "Remediation for detected excessive privileges") {
		t.Fatalf("expected amber remediation section, got:\n%s", scriptMaria)
	}
}

func TestScanServerMetaAndLowImpact(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM information_schema\.SCHEMATA\s+ORDER BY`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).
			AddRow("sales", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0).
			AddRow("information_schema", "utf8mb3_general_ci", "utf8mb3", 0.0))
	mock.ExpectQuery(`FROM mysql\.user`).
		WillReturnError(errors.New("SELECT command denied to user 'tejonmap_ro' for table 'user'"))
	mock.ExpectQuery(`FROM information_schema\.USER_PRIVILEGES`).
		WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "PRIVILEGE_TYPE"}).AddRow("'tejonmap_ro'@'%'", "SELECT"))
	mock.ExpectQuery(`FROM information_schema\.SCHEMA_PRIVILEGES`).
		WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "TABLE_SCHEMA", "PRIVILEGE_TYPE"}))
	mock.ExpectQuery(`FROM information_schema\.PROCESSLIST`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user", "host", "db", "cmd", "state"}).
			AddRow(int64(42), "app_user", "10.0.1.5:51234", "sales", "Query", "executing"))
	mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("0"))
	mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("OFF"))
	mock.ExpectQuery(`FROM information_schema\.EVENTS`).
		WillReturnRows(sqlmock.NewRows([]string{"s", "n", "st", "et", "iv", "if", "le", "def"}))

	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	meta, err := sc.ScanServerMeta(context.Background(), scanner.ServerConfig{
		ID:        "srv-1",
		Host:      "db.local",
		Username:  "tejonmap_ro",
		LowImpact: true,
	})
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	if len(meta.Databases) != 2 || meta.Databases[0].Name != "sales" {
		t.Fatalf("unexpected databases: %+v", meta.Databases)
	}
	if len(meta.Sessions) != 1 || meta.Sessions[0].ClientHost != "10.0.1.5" {
		t.Fatalf("unexpected sessions: %+v", meta.Sessions)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestAuditAndScanDatabaseFullAndIncremental(t *testing.T) {
	t.Run("full_scan_with_empty_schema_and_federated_scrub", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.0.36", "MySQL", "tejonmap_ro@%"))
		mock.ExpectQuery(`FROM information_schema\.SCHEMATA WHERE SCHEMA_NAME = \?`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"SCHEMA_NAME"}).AddRow("sales"))
		mock.ExpectQuery(`SHOW GRANTS`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `tejonmap_ro`@`%`"))
		mock.ExpectQuery(`AS obj_count`).
			WithArgs("sales", "sales", "sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"o", "c", "r", "t", "mt", "mr"}).AddRow(3, 3, 1, 1, "2026-01-01 00:00:00", "2026-01-02 00:00:00"))

		mock.ExpectQuery(`FROM information_schema\.TABLES`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"name", "type", "engine", "rows", "comment", "opts", "vdef"}).
				AddRow("customers", "BASE TABLE", "InnoDB", int64(100), "Customer master", "", "").
				AddRow("orders", "BASE TABLE", "InnoDB", int64(500), "", "", "").
				AddRow("remote_erp", "BASE TABLE", "FEDERATED", int64(0), "", "CONNECTION='mysql://svc:SuperSecret123@erp.local:3306/erp/items'", "").
				AddRow("v_orders", "VIEW", "", int64(0), "", "", "select id from orders"))

		mock.ExpectQuery(`FROM information_schema\.PARTITIONS`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"tbl", "part", "rows", "comment"}).
				AddRow("orders", "p2026", int64(250), "2026 partition"))

		mock.ExpectQuery(`FROM information_schema\.COLUMNS`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"tbl", "pos", "col", "dtype", "null", "pk", "def", "extra", "comment"}).
				AddRow("customers", 1, "id", "bigint", false, true, "", "auto_increment", "PK").
				AddRow("orders", 1, "id", "bigint", false, true, "", "auto_increment", "").
				AddRow("orders", 2, "customer_id", "bigint", false, false, "", "", ""))

		mock.ExpectQuery(`FROM information_schema\.KEY_COLUMN_USAGE`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"fk", "st", "sc", "rs", "rt", "rc", "dr", "ur"}).
				AddRow("fk_orders_customer", "orders", "customer_id", "sales", "customers", "id", "RESTRICT", "CASCADE").
				AddRow("fk_orders_ext", "orders", "customer_id", "billing", "accounts", "id", "RESTRICT", "RESTRICT"))

		mock.ExpectQuery(`FROM information_schema\.ROUTINES`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"name", "type", "def", "comment"}).
				AddRow("sp_sync", "PROCEDURE", "BEGIN SELECT * FROM orders; END", ""))

		mock.ExpectQuery(`FROM information_schema\.TRIGGERS`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"name", "tbl", "timing", "event", "body"}).
				AddRow("trg_orders_audit", "orders", "AFTER", "INSERT", "BEGIN INSERT INTO audit_log VALUES (NEW.id); END"))
		mock.ExpectQuery(`FROM mysql\.tables_priv`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "t", "p"}).
				AddRow("%", "app_ro", "orders", "Select"))
		mock.ExpectQuery(`FROM mysql\.procs_priv`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "r", "p"}).
				AddRow("%", "app_ro", "sp_sync", "Execute"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		sc.now = func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) }

		rep, snap, err := sc.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{
			ID:       "srv-1",
			Host:     "db.local",
			Username: "tejonmap_ro",
		}, "sales", scanner.ScanDatabaseOptions{})
		if err != nil {
			t.Fatalf("AuditAndScanDatabase: %v", err)
		}
		if rep.Status != storage.AuditGreen {
			t.Fatalf("expected green audit, got %q", rep.Status)
		}
		if len(snap.Objects) != 5 { // 3 tables + 1 view + 1 partition
			t.Fatalf("expected 5 objects, got %d", len(snap.Objects))
		}
		for _, obj := range snap.Objects {
			if obj.SchemaName != "" {
				t.Fatalf("expected empty SchemaName for %q, got %q", obj.Name, obj.SchemaName)
			}
		}
		if len(snap.Columns) != 3 {
			t.Fatalf("expected 3 columns, got %d", len(snap.Columns))
		}
		if len(snap.ForeignKeys) != 1 || snap.ForeignKeys[0].ConstraintName != "fk_orders_customer" {
			t.Fatalf("expected 1 same-DB FK, got %+v", snap.ForeignKeys)
		}
		if len(snap.Routines) != 2 {
			t.Fatalf("expected 2 routines (SP + trigger), got %d", len(snap.Routines))
		}
		if len(snap.ExternalLinks) != 1 {
			t.Fatalf("expected 1 federated external link, got %+v", snap.ExternalLinks)
		}
		if strings.Contains(snap.ExternalLinks[0].MetadataJSON, "SuperSecret123") {
			t.Fatalf("federated password leaked in MetadataJSON: %s", snap.ExternalLinks[0].MetadataJSON)
		}
		if snap.ExternalLinks[0].TargetHost != "erp.local:3306" || snap.ExternalLinks[0].TargetDB != "erp" {
			t.Fatalf("unexpected federated link target: %+v", snap.ExternalLinks[0])
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})

	t.Run("incremental_unchanged_skips_catalog_queries", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.0.36", "MySQL", "tejonmap_ro@%"))
		mock.ExpectQuery(`FROM information_schema\.SCHEMATA WHERE SCHEMA_NAME = \?`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"SCHEMA_NAME"}).AddRow("sales"))
		mock.ExpectQuery(`SHOW GRANTS`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `tejonmap_ro`@`%`"))
		mock.ExpectQuery(`AS obj_count`).
			WithArgs("sales", "sales", "sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"o", "c", "r", "t", "mt", "mr"}).AddRow(3, 3, 1, 1, "2026-01-01", "2026-01-02"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		_, snap, err := sc.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{
			ID:       "srv-1",
			Host:     "db.local",
			Username: "tejonmap_ro",
		}, "sales", scanner.ScanDatabaseOptions{
			SkipIfUnchanged:     true,
			PreviousFingerprint: "myv1:3:3:1:1:2026-01-01:2026-01-02",
		})
		if err != nil {
			t.Fatalf("AuditAndScanDatabase unchanged: %v", err)
		}
		if !snap.Unchanged {
			t.Fatalf("expected Unchanged=true")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})
}

func TestExecuteAndStreamReadOnlyQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })

	// Firewall blocks write query before touching DB.
	if _, err := sc.ExecuteReadOnlyQuery(context.Background(), scanner.ServerConfig{Host: "h", Username: "u"}, "sales", "DELETE FROM orders", 10); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
		t.Fatalf("expected ErrWriteQueryBlocked, got %v", err)
	}

	// Bounded execution with truncation inside read-only rollback tx.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM orders`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1).AddRow(2).AddRow(3))
	mock.ExpectRollback()

	res, err := sc.ExecuteReadOnlyQuery(context.Background(), scanner.ServerConfig{Host: "h", Username: "u"}, "sales", "SELECT id FROM orders", 2)
	if err != nil {
		t.Fatalf("ExecuteReadOnlyQuery: %v", err)
	}
	if res.RowCount != 2 || !res.Truncated || res.Database != "sales" {
		t.Fatalf("unexpected query result: %+v", res)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock execute: %v", err)
	}

	// Streaming execution inside read-only rollback tx uses its own connection.
	streamDB, streamMock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New stream: %v", err)
	}
	defer streamDB.Close()

	streamMock.ExpectBegin()
	streamMock.ExpectQuery(`SELECT id FROM orders`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10).AddRow(20))
	streamMock.ExpectRollback()

	scStream := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return streamDB, nil })
	var streamedCols []string
	var streamedCount int
	targetDB, count, err := scStream.StreamReadOnlyQuery(
		context.Background(),
		scanner.ServerConfig{Host: "h", Username: "u"},
		"sales",
		"SELECT id FROM orders",
		func(cols []string) error {
			streamedCols = cols
			return nil
		},
		func(_ []any) error {
			streamedCount++
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamReadOnlyQuery: %v", err)
	}
	if targetDB != "sales" || count != 2 || streamedCount != 2 || len(streamedCols) != 1 {
		t.Fatalf("unexpected stream result: db=%q count=%d streamed=%d cols=%v", targetDB, count, streamedCount, streamedCols)
	}

	if err := streamMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock stream: %v", err)
	}
}
