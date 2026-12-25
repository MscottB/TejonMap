package mysql

import (
	"context"
	"crypto/tls"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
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
		WillReturnError(errors.New("Error 1142 (42000): SELECT command denied to user 'tejonmap_ro' for table 'user'"))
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
			WithArgs("sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"o", "c", "r", "t", "mt", "mr", "vc", "vcrc", "mtrg", "tcrc"}).AddRow(3, 3, 1, 1, "2026-01-01 00:00:00", "2026-01-02 00:00:00", uint64(1), uint64(10), "2026-01-03 00:00:00", uint64(20)))
		mock.ExpectQuery(`FROM mysql\.tables_priv WHERE Db = \?`).
			WithArgs("sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"tp", "tpcrc", "pp", "cp"}).AddRow(1, uint64(30), 1, 1))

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
		mock.ExpectQuery(`FROM mysql\.columns_priv`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "t", "c", "p"}).
				AddRow("%", "app_ro", "customers", "email", "Select"))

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
			WithArgs("sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"o", "c", "r", "t", "mt", "mr", "vc", "vcrc", "mtrg", "tcrc"}).AddRow(3, 3, 1, 1, "2026-01-01", "2026-01-02", uint64(1), uint64(99), "2026-01-03", uint64(88)))
		mock.ExpectQuery(`FROM mysql\.tables_priv WHERE Db = \?`).
			WithArgs("sales", "sales", "sales", "sales").
			WillReturnRows(sqlmock.NewRows([]string{"tp", "tpcrc", "pp", "cp"}).AddRow(1, uint64(77), 1, 0))
		// D16: unchanged DB still refreshes DB permissions.
		mock.ExpectQuery(`FROM mysql\.tables_priv tp`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "t", "p"}).AddRow("%", "app_ro", "orders", "Select"))
		mock.ExpectQuery(`FROM mysql\.procs_priv`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "r", "p"}))
		mock.ExpectQuery(`FROM mysql\.columns_priv`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"h", "u", "t", "c", "p"}))
		mock.ExpectQuery(`@@innodb_file_per_table`).
			WillReturnRows(sqlmock.NewRows([]string{"fpt"}).AddRow(1))
		mock.ExpectQuery(`FROM information_schema\.TABLES`).
			WithArgs("sales").
			WillReturnRows(sqlmock.NewRows([]string{"table_name", "data_mb", "index_mb", "data_free_mb", "engine"}).AddRow("orders", 10.0, 2.0, 0.5, "InnoDB"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		_, snap, err := sc.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{
			ID:       "srv-1",
			Host:     "db.local",
			Username: "tejonmap_ro",
		}, "sales", scanner.ScanDatabaseOptions{
			SkipIfUnchanged:     true,
			PreviousFingerprint: "myv2:3:3:1:1:2026-01-01:2026-01-02:1:99:2026-01-03:88:m:1:77:1:0",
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

func TestAuditAllowlistAndRoleGrantsA3(t *testing.T) {
	adminPrivs := []string{
		"BINLOG ADMIN",
		"READ_ONLY ADMIN",
		"CONNECTION ADMIN",
		"SET USER",
		"REPLICATION SLAVE ADMIN",
		"GROUP_REPLICATION_ADMIN",
		"CLONE_ADMIN",
		"SET_ANY_DEFINER",
		"FIREWALL_ADMIN",
		"BACKUP_ADMIN",
		"CREATE ROLE",
		"DROP ROLE",
	}
	for _, priv := range adminPrivs {
		t.Run("amber_for_"+strings.ReplaceAll(priv, " ", "_"), func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New: %v", err)
			}
			defer db.Close()

			mock.ExpectQuery(`SELECT VERSION\(\)`).
				WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("11.4.2-MariaDB", "MariaDB Server", "admin@%"))
			mock.ExpectQuery(`SHOW GRANTS`).
				WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
					AddRow("GRANT SELECT, PROCESS, SHOW VIEW, " + priv + " ON *.* TO `admin`@`%`"))

			sc := newWithOpener(storage.EngineMariaDB, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
			rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "admin"})
			if err != nil {
				t.Fatalf("TestAndAudit: %v", err)
			}
			if rep.Status != storage.AuditAmber {
				t.Fatalf("privilege %q must be AMBER, got %q (issues=%+v)", priv, rep.Status, rep.Issues)
			}
		})
	}

	t.Run("mysql_write_role_expanded_is_amber", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.4.2", "MySQL", "u@%"))
		mock.ExpectQuery(`SHOW GRANTS$`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT USAGE ON *.* TO `u`@`%`").
				AddRow("GRANT `rol_admin`@`%` TO `u`@`%`"))
		mock.ExpectQuery(`SHOW GRANTS FOR CURRENT_USER\(\) USING 'rol_admin'@'%'`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `u`@`%`").
				AddRow("GRANT INSERT ON `sales`.* TO `u`@`%`"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "u"})
		if err != nil {
			t.Fatalf("TestAndAudit: %v", err)
		}
		if rep.Status != storage.AuditAmber {
			t.Fatalf("expected AMBER for user with write role, got %q (issues=%+v)", rep.Status, rep.Issues)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})

	t.Run("mysql_readonly_role_expanded_is_green", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.4.2", "MySQL", "u@%"))
		mock.ExpectQuery(`SHOW GRANTS$`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT USAGE ON *.* TO `u`@`%`").
				AddRow("GRANT `rol_ro`@`%` TO `u`@`%`"))
		mock.ExpectQuery(`SHOW GRANTS FOR CURRENT_USER\(\) USING 'rol_ro'@'%'`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `u`@`%`"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "u"})
		if err != nil {
			t.Fatalf("TestAndAudit: %v", err)
		}
		if rep.Status != storage.AuditGreen {
			t.Fatalf("expected GREEN for user with verified read-only role, got %q (issues=%+v)", rep.Status, rep.Issues)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})

	t.Run("mysql_unverifiable_role_fails_closed_amber", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.4.2", "MySQL", "u@%"))
		mock.ExpectQuery(`SHOW GRANTS$`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE ON *.* TO `u`@`%`").
				AddRow("GRANT `rol_mystery`@`%` TO `u`@`%`"))
		mock.ExpectQuery(`SHOW GRANTS FOR CURRENT_USER\(\) USING 'rol_mystery'@'%'`).
			WillReturnError(errors.New("access denied"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "u"})
		if err != nil {
			t.Fatalf("TestAndAudit: %v", err)
		}
		if rep.Status != storage.AuditAmber {
			t.Fatalf("expected AMBER when role cannot be verified, got %q (issues=%+v)", rep.Status, rep.Issues)
		}
	})

	t.Run("mariadb_write_role_expanded_is_amber", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`SELECT VERSION\(\)`).
			WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("11.4.2-MariaDB", "MariaDB", "u@%"))
		mock.ExpectQuery(`SHOW GRANTS$`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT SELECT, PROCESS, SHOW VIEW ON *.* TO `u`@`%`").
				AddRow("GRANT `rol_admin` TO `u`@`%`"))
		mock.ExpectQuery(`SHOW GRANTS FOR 'rol_admin'`).
			WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
				AddRow("GRANT UPDATE ON `sales`.* TO `rol_admin`"))

		sc := newWithOpener(storage.EngineMariaDB, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "u"})
		if err != nil {
			t.Fatalf("TestAndAudit: %v", err)
		}
		if rep.Status != storage.AuditAmber {
			t.Fatalf("expected AMBER for MariaDB write role, got %q (issues=%+v)", rep.Status, rep.Issues)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})
}

func TestReadOnlyScriptAndGlobalSelectA8(t *testing.T) {
	scMySQL := New(storage.EngineMySQL)

	// 1. Escaping '_' and '%' and separate GRANT statements per mysql.* table.
	script84 := scMySQL.GenerateReadOnlyScript(
		scanner.ServerConfig{DefaultDB: "my_app%1"},
		scanner.AuditReport{EngineVersion: "8.4.2", EngineMajorVersion: 8, Status: storage.AuditRed},
	)
	if !strings.Contains(script84, "GRANT SELECT, SHOW VIEW ON `my\\_app\\%1`.* TO 'tejonmap_ro'@'%';") {
		t.Fatalf("expected escaped wildcard schema in script, got:\n%s", script84)
	}
	if strings.Contains(script84, "mysql.user, mysql.db") {
		t.Fatalf("must not emit invalid comma-separated GRANT ON mysql.user, mysql.db:\n%s", script84)
	}
	for _, tbl := range []string{"mysql.user", "mysql.db", "mysql.tables_priv", "mysql.procs_priv", "mysql.role_edges"} {
		if !strings.Contains(script84, "GRANT SELECT ON "+tbl+" TO 'tejonmap_ro'@'%';") {
			t.Fatalf("expected individual GRANT SELECT for %s, got:\n%s", tbl, script84)
		}
	}

	// 2. MySQL 8.0.0-8.0.19 must NOT request mysql.proc or SHOW_ROUTINE.
	script8015 := scMySQL.GenerateReadOnlyScript(
		scanner.ServerConfig{DefaultDB: "sales"},
		scanner.AuditReport{EngineVersion: "8.0.15", EngineMajorVersion: 8, Status: storage.AuditRed},
	)
	if strings.Contains(script8015, "ON mysql.proc ") {
		t.Fatalf("MySQL 8.0.15 script must NOT grant mysql.proc:\n%s", script8015)
	}
	if strings.Contains(script8015, "GRANT SHOW_ROUTINE") {
		t.Fatalf("MySQL 8.0.15 script must NOT emit GRANT SHOW_ROUTINE:\n%s", script8015)
	}

	// 3. MariaDB emits individual GRANT SELECT statements including mysql.roles_mapping.
	scMaria := New(storage.EngineMariaDB)
	scriptMaria := scMaria.GenerateReadOnlyScript(
		scanner.ServerConfig{},
		scanner.AuditReport{EngineVersion: "11.4.2-MariaDB", EngineMajorVersion: 11, Status: storage.AuditRed},
	)
	if strings.Contains(scriptMaria, "mysql.user, mysql.db") {
		t.Fatalf("MariaDB script must not emit comma-separated GRANT:\n%s", scriptMaria)
	}
	if !strings.Contains(scriptMaria, "GRANT SELECT ON mysql.roles_mapping TO 'tejonmap_ro'@'%';") {
		t.Fatalf("expected separate mysql.roles_mapping grant, got:\n%s", scriptMaria)
	}

	// 4. Global SELECT on *.* satisfies routine visibility on MySQL 8.0.20+ without SHOW_ROUTINE.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	mock.ExpectQuery(`SELECT VERSION\(\)`).
		WillReturnRows(sqlmock.NewRows([]string{"v", "c", "u"}).AddRow("8.4.2", "MySQL", "ro@%"))
	mock.ExpectQuery(`SHOW GRANTS`).
		WillReturnRows(sqlmock.NewRows([]string{"Grants"}).
			AddRow("GRANT SELECT, PROCESS, SHOW VIEW ON *.* TO `ro`@`%`"))
	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "localhost", Username: "ro"})
	if err != nil {
		t.Fatalf("TestAndAudit: %v", err)
	}
	if rep.Status != storage.AuditGreen {
		t.Fatalf("expected GREEN with global SELECT without SHOW_ROUTINE, got %q (issues=%+v)", rep.Status, rep.Issues)
	}
}

type fakeSessionConn struct {
	version   string
	execLog   []string
	execErrs  map[string]error
	closed    bool
}

func (f *fakeSessionConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (f *fakeSessionConn) Close() error                        { f.closed = true; return nil }
func (f *fakeSessionConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }

type singleValRows struct {
	val  string
	done bool
}

func (r *singleValRows) Columns() []string { return []string{"@@version"} }
func (r *singleValRows) Close() error      { return nil }
func (r *singleValRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

func (f *fakeSessionConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "@@version") {
		return &singleValRows{val: f.version}, nil
	}
	return nil, errors.New("unexpected query: " + query)
}

func (f *fakeSessionConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	f.execLog = append(f.execLog, query)
	for prefix, err := range f.execErrs {
		if strings.HasPrefix(query, prefix) {
			return nil, err
		}
	}
	return driver.RowsAffected(0), nil
}

func TestConfigureReadOnlySessionA4(t *testing.T) {
	err1193 := &mysqldriver.MySQLError{Number: 1193, Message: "Unknown system variable"}

	t.Run("mysql_8_4_sets_max_execution_time_and_tx_ro", func(t *testing.T) {
		conn := &fakeSessionConn{version: "8.4.2"}
		if err := configureReadOnlySession(context.Background(), conn, 3*time.Second); err != nil {
			t.Fatalf("configureReadOnlySession: %v", err)
		}
		want := []string{
			"SET SESSION max_execution_time = 3000",
			"SET SESSION transaction_read_only = 1",
		}
		if strings.Join(conn.execLog, "|") != strings.Join(want, "|") {
			t.Fatalf("execLog = %v, want %v", conn.execLog, want)
		}
	})

	t.Run("mysql_5_7_falls_back_to_tx_read_only_on_1193", func(t *testing.T) {
		conn := &fakeSessionConn{
			version:  "5.7.44",
			execErrs: map[string]error{"SET SESSION transaction_read_only": err1193},
		}
		if err := configureReadOnlySession(context.Background(), conn, 5*time.Second); err != nil {
			t.Fatalf("configureReadOnlySession: %v", err)
		}
		want := []string{
			"SET SESSION max_execution_time = 5000",
			"SET SESSION transaction_read_only = 1",
			"SET SESSION tx_read_only = 1",
		}
		if strings.Join(conn.execLog, "|") != strings.Join(want, "|") {
			t.Fatalf("execLog = %v, want %v", conn.execLog, want)
		}
	})

	t.Run("mariadb_11_4_sets_max_statement_time_in_seconds", func(t *testing.T) {
		conn := &fakeSessionConn{version: "11.4.2-MariaDB"}
		if err := configureReadOnlySession(context.Background(), conn, 1500*time.Millisecond); err != nil {
			t.Fatalf("configureReadOnlySession: %v", err)
		}
		want := []string{
			"SET SESSION max_statement_time = 1.500",
			"SET SESSION transaction_read_only = 1",
		}
		if strings.Join(conn.execLog, "|") != strings.Join(want, "|") {
			t.Fatalf("execLog = %v, want %v", conn.execLog, want)
		}
	})

	t.Run("old_mysql_5_6_skips_max_execution_time_and_ignores_1193", func(t *testing.T) {
		conn := &fakeSessionConn{
			version: "5.6.50",
			execErrs: map[string]error{
				"SET SESSION transaction_read_only": err1193,
				"SET SESSION tx_read_only":          err1193,
			},
		}
		if err := configureReadOnlySession(context.Background(), conn, 5*time.Second); err != nil {
			t.Fatalf("configureReadOnlySession: %v", err)
		}
		for _, stmt := range conn.execLog {
			if strings.Contains(stmt, "max_execution_time") {
				t.Fatalf("MySQL 5.6 must not set max_execution_time: %v", conn.execLog)
			}
		}
	})

	t.Run("non_1193_error_on_tx_ro_fails_fast", func(t *testing.T) {
		conn := &fakeSessionConn{
			version:  "8.4.2",
			execErrs: map[string]error{"SET SESSION transaction_read_only": errors.New("broken pipe")},
		}
		if err := configureReadOnlySession(context.Background(), conn, 2*time.Second); err == nil {
			t.Fatalf("expected error on non-1193 transaction_read_only failure")
		}
	})
}

func TestListDatabasesLowImpactAndBoundedSizesD4(t *testing.T) {
	t.Run("list_databases_default_never_joins_tables", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		// Must query SCHEMATA directly (no LEFT JOIN information_schema.TABLES) even with LowImpact=false.
		mock.ExpectQuery(`FROM information_schema\.SCHEMATA\s+ORDER BY`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).
				AddRow("sales", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		dbs, err := sc.ListDatabases(context.Background(), scanner.ServerConfig{Host: "db.local", Username: "ro", LowImpact: false})
		if err != nil {
			t.Fatalf("ListDatabases: %v", err)
		}
		if len(dbs) != 1 || dbs[0].Name != "sales" {
			t.Fatalf("unexpected dbs: %+v", dbs)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})

	t.Run("scan_server_meta_loads_sizes_separately_and_tolerates_timeout", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`FROM information_schema\.SCHEMATA\s+ORDER BY`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).
				AddRow("sales", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0))
		mock.ExpectQuery(`FROM information_schema\.TABLES`).
			WillReturnError(context.DeadlineExceeded)
		mock.ExpectQuery(`FROM mysql\.user`).
			WillReturnError(errors.New("Error 1142 (42000): denied"))
		mock.ExpectQuery(`FROM information_schema\.USER_PRIVILEGES`).
			WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "PRIVILEGE_TYPE"}))
		mock.ExpectQuery(`FROM information_schema\.SCHEMA_PRIVILEGES`).
			WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "TABLE_SCHEMA", "PRIVILEGE_TYPE"}))
		mock.ExpectQuery(`FROM information_schema\.PROCESSLIST`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "user", "host", "db", "cmd", "state"}))
		mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("0"))
		mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("OFF"))
		mock.ExpectQuery(`FROM information_schema\.EVENTS`).
			WillReturnRows(sqlmock.NewRows([]string{"s", "n", "st", "et", "iv", "if", "le", "def"}))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		meta, err := sc.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "db.local", Username: "ro", LowImpact: false})
		if err != nil {
			t.Fatalf("ScanServerMeta should not fail when size query times out: %v", err)
		}
		if len(meta.Databases) != 1 || meta.Databases[0].SizeMB != 0 {
			t.Fatalf("unexpected databases: %+v", meta.Databases)
		}
		if !strings.Contains(strings.Join(meta.Warnings, "\n"), "mysql database sizes skipped:") {
			t.Fatalf("expected size skip warning, got %v", meta.Warnings)
		}
		if !meta.PrincipalsFallbackOnly {
			t.Fatalf("expected PrincipalsFallbackOnly=true on Error 1142 fallback")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})

	t.Run("B17_non_access_denied_error_skips_fallback_and_marks_failed", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`FROM information_schema\.SCHEMATA\s+ORDER BY`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).
				AddRow("sales", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0))
		mock.ExpectQuery(`FROM mysql\.user`).
			WillReturnError(context.DeadlineExceeded)
		// Must NOT query information_schema.USER_PRIVILEGES on timeout!
		mock.ExpectQuery(`FROM information_schema\.PROCESSLIST`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "user", "host", "db", "cmd", "state"}))
		mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("0"))
		mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("OFF"))
		mock.ExpectQuery(`FROM information_schema\.EVENTS`).
			WillReturnRows(sqlmock.NewRows([]string{"s", "n", "st", "et", "iv", "if", "le", "def"}))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		meta, err := sc.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "db.local", Username: "ro", LowImpact: true})
		if err != nil {
			t.Fatalf("ScanServerMeta: %v", err)
		}
		if !meta.PrincipalsFailed || !meta.PermissionsFailed || meta.PrincipalsFallbackOnly {
			t.Fatalf("expected PrincipalsFailed=true PermissionsFailed=true PrincipalsFallbackOnly=false, got %+v", meta)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
	})
}

func TestAllMySQLCatalogQueriesPassReadOnlyGuard(t *testing.T) {
	queries := map[string]string{
		"server_version":          queryServerVersion,
		"show_grants":             queryShowGrants,
		"db_exists":               queryDBExists,
		"databases_low_impact":    queryDatabasesLowImpact,
		"database_sizes":          queryDatabaseSizes,
		"sessions":                querySessions,
		"db_schema_fingerprint":         queryDBSchemaFingerprint,
		"db_perm_fingerprint_mysql":     queryDBPermFingerprintMySQL,
		"db_perm_fingerprint_infoschem": queryDBPermFingerprintInfoSchema,
		"db_objects":                    queryDBObjects,
		"db_partitions":                 queryDBPartitions,
		"db_columns":                    queryDBColumns,
		"db_foreign_keys":               queryDBForeignKeys,
		"db_routines":                   queryDBRoutines,
		"db_triggers":                   queryDBTriggers,
		"mysql_users_8":                 queryMySQLUsers8,
		"mysql_users_mariadb":           queryMySQLUsersMariaDB,
		"mysql_users_legacy":            queryMySQLUsersLegacy,
		"mysql_users_minimal":           queryMySQLUsersMinimal,
		"mysql_role_edges":              queryMySQLRoleEdges,
		"mariadb_roles_mapping":         queryMariaDBRolesMapping,
		"mysql_global_grants":           queryMySQLGlobalGrants,
		"mariadb_global_priv":           queryMariaDBGlobalPriv,
		"mysql_proxies_priv":            queryMySQLProxiesPriv,
		"mysql_partial_revokes":         queryMySQLPartialRevokes,
		"mysql_mandatory_roles":         queryMySQLMandatoryRoles,
		"mysql_db_grants":               queryMySQLDBGrants,
		"mysql_tables_priv":             queryMySQLTablesPriv,
		"mysql_procs_priv":              queryMySQLProcsPriv,
		"mysql_columns_priv":            queryMySQLColumnsPriv,
		"info_schema_user_privs":        queryInfoSchemaUserPrivs,
		"info_schema_user_privs_grant":  queryInfoSchemaUserPrivsWithGrant,
		"info_schema_schema_priv":       queryInfoSchemaSchemaPrivs,
		"info_schema_table_privs":       queryInfoSchemaTablePrivs,
		"info_schema_column_privs":      queryInfoSchemaColumnPrivs,
		"perf_schema_setting":     queryPerfSchemaSetting,
		"server_uptime":           queryServerUptime,
		"server_tz_offset":        queryServerTZOffsetSeconds,
		"perf_schema_programs":    queryPerfSchemaProgramStats,
		"event_scheduler_setting": queryEventSchedulerSetting,
		"scheduled_events":        queryScheduledEvents,
		"mysql_db_usage":          queryMySQLDBUsage,
		"mysql_routine_ddl":       queryMySQLRoutineDDLByDB,
		"mysql_perf_table_io":     queryMySQLPerfSchemaTableIO,
		"mysql_db_table_ts":       queryMySQLDBTableTimestamps,
		"db_object_sizes":         queryDBObjectSizes,
		"innodb_file_per_table":   queryInnodbFilePerTable,
	}
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		for name, q := range queries {
			if err := scanner.ValidateReadOnlyQueryForEngine(eng, q); err != nil {
				t.Fatalf("catalog query %q failed ValidateReadOnlyQueryForEngine(%s): %v", name, eng, err)
			}
		}
	}
}

func TestMySQLPR1F5AndF6(t *testing.T) {
	// F5.1: Optional max_execution_time / max_statement_time failure (e.g. 1227, 1231) must warn and NOT fail connect;
	// transaction_read_only failure MUST still fail connect.
	t.Run("f5_1_optional_timeout_errors_ignored_tx_ro_stays_strict", func(t *testing.T) {
		err1227 := &mysqldriver.MySQLError{Number: 1227, Message: "Access denied"}
		err1231 := &mysqldriver.MySQLError{Number: 1231, Message: "Variable cannot be set"}

		cMy := &fakeSessionConn{
			version:  "8.4.2",
			execErrs: map[string]error{"SET SESSION max_execution_time": err1227},
		}
		if err := configureReadOnlySession(context.Background(), cMy, 3*time.Second); err != nil {
			t.Fatalf("F5.1 expected max_execution_time 1227 ignored, got %v", err)
		}
		if len(cMy.execLog) != 2 || cMy.execLog[1] != "SET SESSION transaction_read_only = 1" {
			t.Fatalf("F5.1 expected transaction_read_only still executed, got %v", cMy.execLog)
		}

		cMaria := &fakeSessionConn{
			version:  "11.4.2-MariaDB",
			execErrs: map[string]error{"SET SESSION max_statement_time": err1231},
		}
		if err := configureReadOnlySession(context.Background(), cMaria, 3*time.Second); err != nil {
			t.Fatalf("F5.1 expected max_statement_time 1231 ignored, got %v", err)
		}
		if len(cMaria.execLog) != 2 || cMaria.execLog[1] != "SET SESSION transaction_read_only = 1" {
			t.Fatalf("F5.1 expected transaction_read_only still executed on MariaDB, got %v", cMaria.execLog)
		}

		cStrict := &fakeSessionConn{
			version:  "8.4.2",
			execErrs: map[string]error{"SET SESSION transaction_read_only": err1227},
		}
		if err := configureReadOnlySession(context.Background(), cStrict, 3*time.Second); err == nil {
			t.Fatalf("F5.1 transaction_read_only failure must still fail connect")
		}
	})

	// F5.2: Aurora MySQL version detection (8.0.mysql_aurora.3.x & 5.7.mysql_aurora.2.x).
	t.Run("f5_2_aurora_mysql_version_detection", func(t *testing.T) {
		sc := New(storage.EngineMySQL)
		scriptAurora3 := sc.GenerateReadOnlyScript(
			scanner.ServerConfig{DefaultDB: "sales"},
			scanner.AuditReport{EngineVersion: "8.0.mysql_aurora.3.05.2", EngineMajorVersion: 8, Status: storage.AuditRed},
		)
		if !strings.Contains(scriptAurora3, "GRANT SHOW_ROUTINE ON *.*") {
			t.Fatalf("F5.2 expected SHOW_ROUTINE in Aurora 3.x script:\n%s", scriptAurora3)
		}

		connA3 := &fakeSessionConn{version: "8.0.mysql_aurora.3.05.2"}
		if err := configureReadOnlySession(context.Background(), connA3, 4*time.Second); err != nil {
			t.Fatalf("F5.2 Aurora 3.x session: %v", err)
		}
		if len(connA3.execLog) < 2 || !strings.HasPrefix(connA3.execLog[0], "SET SESSION max_execution_time = 4000") {
			t.Fatalf("F5.2 expected max_execution_time on Aurora 3.x, got %v", connA3.execLog)
		}

		connA2 := &fakeSessionConn{version: "5.7.mysql_aurora.2.11.4"}
		if err := configureReadOnlySession(context.Background(), connA2, 4*time.Second); err != nil {
			t.Fatalf("F5.2 Aurora 2.x session: %v", err)
		}
		if len(connA2.execLog) < 2 || !strings.HasPrefix(connA2.execLog[0], "SET SESSION max_execution_time = 4000") {
			t.Fatalf("F5.2 expected max_execution_time on Aurora 2.x (5.7.mysql_aurora.2.x), got %v", connA2.execLog)
		}

		connA1 := &fakeSessionConn{version: "5.6.mysql_aurora.1.23.4"}
		if err := configureReadOnlySession(context.Background(), connA1, 4*time.Second); err != nil {
			t.Fatalf("F5.2 Aurora 1.x session: %v", err)
		}
		for _, stmt := range connA1.execLog {
			if strings.Contains(stmt, "max_execution_time") {
				t.Fatalf("F5.2 Aurora 1.x (5.6) must NOT set max_execution_time: %v", connA1.execLog)
			}
		}
	})

	// F5.3: Recommended RO script includes mysql.global_grants (8.0+), mysql.proxies_priv, mysql.columns_priv.
	t.Run("f5_3_recommended_script_includes_optional_security_tables", func(t *testing.T) {
		scMy := New(storage.EngineMySQL)
		s8 := scMy.GenerateReadOnlyScript(scanner.ServerConfig{}, scanner.AuditReport{EngineVersion: "8.4.2", EngineMajorVersion: 8})
		for _, tbl := range []string{"mysql.global_grants", "mysql.proxies_priv", "mysql.columns_priv"} {
			if !strings.Contains(s8, "GRANT SELECT ON "+tbl+" TO 'tejonmap_ro'@'%';") {
				t.Fatalf("F5.3 MySQL 8 script missing optional grant for %s:\n%s", tbl, s8)
			}
		}
		scMaria := New(storage.EngineMariaDB)
		sM := scMaria.GenerateReadOnlyScript(scanner.ServerConfig{}, scanner.AuditReport{EngineVersion: "11.4.2-MariaDB", EngineMajorVersion: 11})
		for _, tbl := range []string{"mysql.proxies_priv", "mysql.columns_priv", "mysql.global_priv"} {
			if !strings.Contains(sM, "GRANT SELECT ON "+tbl+" TO 'tejonmap_ro'@'%';") {
				t.Fatalf("F5.3 MariaDB script missing optional grant for %s:\n%s", tbl, sM)
			}
		}
	})

	// F5.5: LowImpact ScanServerMeta must NOT query information_schema.TABLES (including queryMySQLDBUsage).
	t.Run("f5_5_low_impact_skips_info_schema_tables_usage", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		tablesQueried := false
		// Intercept any query by letting expectations run in order; if queryMySQLDBUsage ran it would fail or match.
		mock.ExpectQuery(`FROM information_schema\.SCHEMATA\s+ORDER BY`).
			WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).AddRow("sales", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0))
		mock.ExpectQuery(`FROM mysql\.user`).
			WillReturnError(errors.New("Error 1142 (42000): denied"))
		mock.ExpectQuery(`FROM information_schema\.USER_PRIVILEGES`).
			WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "PRIVILEGE_TYPE"}))
		mock.ExpectQuery(`FROM information_schema\.SCHEMA_PRIVILEGES`).
			WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "TABLE_SCHEMA", "PRIVILEGE_TYPE"}))
		mock.ExpectQuery(`FROM information_schema\.PROCESSLIST`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "user", "host", "db", "cmd", "state"}))
		mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("0"))
		mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("OFF"))
		mock.ExpectQuery(`FROM information_schema\.EVENTS`).
			WillReturnRows(sqlmock.NewRows([]string{"s", "n", "st", "et", "iv", "if", "le", "def"}))
		mock.ExpectQuery(`SHOW GLOBAL STATUS LIKE 'Uptime'`).
			WillReturnRows(sqlmock.NewRows([]string{"Variable_name", "Value"}).AddRow("Uptime", "3600"))
		// Next expected query in scanUsageActivity MUST be ROUTINES (NOT information_schema.TABLES)!
		mock.ExpectQuery(`FROM information_schema\.ROUTINES`).
			WillReturnRows(sqlmock.NewRows([]string{"schema", "ddl"}).AddRow("sales", "2026-12-10 00:00:00"))
		mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
			WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("0"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		meta, err := sc.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "db.local", Username: "ro", LowImpact: true})
		if err != nil {
			t.Fatalf("ScanServerMeta: %v", err)
		}
		if tablesQueried {
			t.Fatalf("unexpected tables query")
		}
		for _, n := range meta.ActivityNotes["usage"] {
			if n == "mysql_usage_unavailable" {
				t.Fatalf("F5.5: LowImpact must skip queryMySQLDBUsage instead of failing with mysql_usage_unavailable; notes=%v", meta.ActivityNotes["usage"])
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("F5.5 sqlmock: %v", err)
		}
	})

	// F5.6: Backticked column name containing " ON " must NOT hide DELETE or other write privileges.
	t.Run("f5_6_backticked_column_with_ON_does_not_bypass_grant_audit", func(t *testing.T) {
		lines := []string{
			"GRANT SELECT (`a ON b`), DELETE ON `db`.* TO `u`@`%`",
			"GRANT SELECT (`a), INSERT`, `b ON c`), DELETE ON `db`.* TO `u`@`%`",
			"GRANT SELECT, DELETE ON `db TO x`.* TO `u`@`%`",
		}
		for _, line := range lines {
			pg := parseGrantLine(line)
			if !pg.valid {
				t.Fatalf("F5.6 expected valid parsedGrant for %q", line)
			}
			issues, _ := evaluateGrants([]parsedGrant{pg}, parseServerVersion("8.4.2", ""), "")
			status := computeAuditStatus(issues)
			if status != storage.AuditAmber {
				t.Fatalf("F5.6 expected AMBER for %q, got %q (parsed=%+v, issues=%+v)", line, status, pg, issues)
			}
		}
	})

	// G5: ANSI_QUOTES double-quoted column/schema names containing " ON " or "," or "." must NOT hide write grants.
	t.Run("g5_ansi_quotes_grant_audit", func(t *testing.T) {
		lines := []string{
			`GRANT SELECT ("a ON b"), DELETE ON "db".* TO "u"@"%"`,
			`GRANT SELECT ("a), INSERT", "b ON c"), DELETE ON "db".* TO "u"@"%"`,
			`GRANT SELECT, DELETE ON "db TO x".* TO "u"@"%"`,
			`GRANT SELECT ("a""ON""b"), UPDATE ON "my.db".* TO "u"@"%"`,
		}
		for _, line := range lines {
			pg := parseGrantLine(line)
			if !pg.valid {
				t.Fatalf("G5 expected valid parsedGrant for %q", line)
			}
			issues, _ := evaluateGrants([]parsedGrant{pg}, parseServerVersion("8.4.2", ""), "")
			status := computeAuditStatus(issues)
			if status != storage.AuditAmber {
				t.Fatalf("G5 expected AMBER for %q, got %q (parsed=%+v, issues=%+v)", line, status, pg, issues)
			}
		}
		pgRO := parseGrantLine(`GRANT SELECT ("a ON b") ON "my.db"."tbl" TO "u"@"%"`)
		if !pgRO.valid || pgRO.targetDB != "my.db" || pgRO.targetObj != "tbl" {
			t.Fatalf("G5 expected target my.db.tbl for ANSI_QUOTES RO grant, got %+v", pgRO)
		}
		issuesRO, _ := evaluateGrants([]parsedGrant{pgRO}, parseServerVersion("8.4.2", ""), "")
		if computeAuditStatus(issuesRO) == storage.AuditAmber {
			t.Fatalf("G5 expected non-AMBER for RO ANSI_QUOTES grant, got %+v", issuesRO)
		}
	})

	// F6.1: MySQL 8 Create_role_priv/Drop_role_priv/Create_tablespace_priv & MariaDB 10.5+ granular global privileges.
	t.Run("f6_1_mysql8_and_mariadb_global_privileges", func(t *testing.T) {
		for _, col := range []string{"Create_role_priv", "Drop_role_priv", "Create_tablespace_priv"} {
			if !strings.Contains(queryMySQLUsers8, col) {
				t.Fatalf("F6.1 queryMySQLUsers8 missing %s", col)
			}
		}
		if !strings.Contains(queryMySQLUsersMariaDB, "Delete_history_priv") || !strings.Contains(queryMySQLUsersMariaDB, "Create_tablespace_priv") {
			t.Fatalf("F6.1 queryMySQLUsersMariaDB missing Delete_history_priv or Create_tablespace_priv")
		}

		// Verify MySQL 8 role/tablespace-only user and MariaDB 10.5+ granular privileges are extracted and deduplicated.
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		userCols := []string{
			"User", "Host", "Super", "Grant", "Locked", "IsRole",
			"Sel", "Ins", "Upd", "Del", "Cre", "Drp", "Alt", "Exe",
			"Proc", "ShowV", "Trg", "Evt", "CreR", "AltR",
			"File", "Reload", "Shut", "Ref", "Idx", "Tmp", "Lock",
			"RepS", "RepC", "CreV", "CreU", "ShowDB",
			"CreTS", "CreRole", "DrpRole", "DelHist",
		}
		// MariaDB scanner queries queryMySQLUsersMariaDB, queryMariaDBRolesMapping, and information_schema.USER_PRIVILEGES directly.
		mock.ExpectQuery(`FROM mysql\.user`).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow("maria_ops", "%", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "Y", "N", "N", "Y"))
		mock.ExpectQuery(`FROM mysql\.roles_mapping`).WillReturnRows(sqlmock.NewRows([]string{"r", "rh", "u", "h"}))
		mock.ExpectQuery(`FROM mysql\.global_priv`).WillReturnRows(sqlmock.NewRows([]string{"u", "h", "a"}).
			AddRow("maria_ops", "%", "83214991360"))
		mock.ExpectQuery(`FROM information_schema\.USER_PRIVILEGES`).WillReturnRows(sqlmock.NewRows([]string{"GRANTEE", "PRIVILEGE_TYPE", "IS_GRANTABLE"}).
			AddRow("'maria_ops'@'%'", "BINLOG ADMIN", "NO").
			AddRow("'maria_ops'@'%'", "DELETE HISTORY", "NO"))
		mock.ExpectQuery(`FROM mysql\.proxies_priv`).WillReturnRows(sqlmock.NewRows([]string{"h", "u", "ph", "pu", "g"}))
		mock.ExpectQuery(`FROM mysql\.db`).WillReturnRows(sqlmock.NewRows([]string{"h", "d", "u", "s", "i", "up", "dl", "c", "dr", "a", "e", "g", "t", "ev", "cv", "sv", "cr", "ar", "r", "ix", "tm", "lk"}))

		sc := newWithOpener(storage.EngineMariaDB, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMariaDB)
		var meta scanner.ServerMeta
		if err := sc.scanServerSecurity(context.Background(), ro, "srv-m", "srv-m", &meta); err != nil {
			t.Fatalf("scanServerSecurity: %v", err)
		}
		got := map[string]int{}
		for _, p := range meta.Permissions {
			got[p.PermissionName]++
		}
		for _, want := range []string{"CREATE TABLESPACE", "DELETE HISTORY", "BINLOG ADMIN", "CONNECTION ADMIN", "READ_ONLY ADMIN", "SET USER"} {
			if got[want] != 1 {
				t.Fatalf("F6.1 expected %q count=1, got %d (all=%+v)", want, got[want], got)
			}
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("F6.1 sqlmock: %v", err)
		}
	})
}

func TestMySQLPrincipalIDCaseSensitivityF25(t *testing.T) {
	if mysqlPrincipalID("SRV-1", "Alice@%") == mysqlPrincipalID("SRV-1", "alice@%") {
		t.Fatal("F25: expected Alice@% and alice@% to produce distinct principal IDs")
	}
	if mysqlPrincipalID("SRV-1", "Alice@LOCALHOST") != mysqlPrincipalID("SRV-1", "Alice@localhost") {
		t.Fatal("F25: expected host part in MySQL principal ID to be case-insensitive")
	}
	if got, want := mysqlPrincipalID("SRV-1", "app_ro@%"), makeStableID("prin", "SRV-1", "app_ro@%"); got != want {
		t.Fatalf("F25: expected backward-compatible ID for lowercase account, got %q want %q", got, want)
	}
}

func TestF35aMySQLViewDefinitionHashNormalization(t *testing.T) {
	desaDef := "select `erp_desa`.`orders`.`id` AS `id` from `erp_desa`.`orders` join `shared_ref`.`cfg` on `erp_desa`.`orders`.`cfg_id` = `shared_ref`.`cfg`.`id`"
	prodDef := "select `erp_prod`.`orders`.`id` AS `id` from `erp_prod`.`orders` join `shared_ref`.`cfg` on `erp_prod`.`orders`.`cfg_id` = `shared_ref`.`cfg`.`id`"
	diffExtDef := "select `erp_prod`.`orders`.`id` AS `id` from `erp_prod`.`orders` join `other_ref`.`cfg` on `erp_prod`.`orders`.`cfg_id` = `other_ref`.`cfg`.`id`"

	hDesa := storage.ComputeViewDefinitionHash(normalizeMySQLViewDefForHash(desaDef, "erp_desa"))
	hProd := storage.ComputeViewDefinitionHash(normalizeMySQLViewDefForHash(prodDef, "erp_prod"))
	hDiffExt := storage.ComputeViewDefinitionHash(normalizeMySQLViewDefForHash(diffExtDef, "erp_prod"))
	if hDesa == "" || hDesa != hProd {
		t.Fatalf("F35a: identical DESA/PROD views must have same hash: desa=%s prod=%s", hDesa, hProd)
	}
	if hProd == hDiffExt {
		t.Fatalf("F35a: view referencing different external DB must produce different hash")
	}

	// Verify scanDBObjects actually computes view_def_hash for uppercase "VIEW" object types.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	mock.ExpectQuery(`FROM information_schema\.TABLES`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "type", "engine", "rows", "comment", "opts", "view_def"}).
			AddRow("v_orders", "VIEW", "", 0, "", "", desaDef),
	)
	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMySQL)
	var snap scanner.DatabaseSnapshot
	if _, err := sc.scanDBObjects(context.Background(), ro, "srv-1", "srv-1", "erp_desa", "2026-12-20T00:00:00Z", &snap); err != nil {
		t.Fatalf("scanDBObjects: %v", err)
	}
	if len(snap.Objects) != 1 || storage.ExtractViewDefinitionHash(snap.Objects[0].MetadataJSON) != hDesa {
		t.Fatalf("F35a: expected VIEW object to persist normalized view_def_hash=%s, got %+v", hDesa, snap.Objects)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestMySQLObjectSizesPreservesContentHash(t *testing.T) {
	if !strings.Contains(queryDBObjectSizes, "SYSTEM VERSIONED") {
		t.Fatalf("expected SYSTEM VERSIONED in queryDBObjectSizes: %s", queryDBObjectSizes)
	}
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`@@innodb_file_per_table`).WillReturnRows(
		sqlmock.NewRows([]string{"fpt"}).AddRow(1),
	)
	mock.ExpectQuery(`FROM information_schema\.TABLES`).WithArgs("ventas").WillReturnRows(
		sqlmock.NewRows([]string{"table_name", "data_mb", "index_mb", "data_free_mb", "engine"}).
			AddRow("orders", 80.25, 19.75, 4.5, "InnoDB").
			AddRow("items", 12.0, 3.0, 0.5, "InnoDB"),
	)
	ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMySQL)
	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	snap := scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "o1", Name: "orders", ObjectType: "TABLE", ContentHash: "h-orders"},
			{ID: "o2", Name: "items", ObjectType: "TABLE", ContentHash: "h-items"},
		},
	}
	if err := sc.scanDBObjectSizes(context.Background(), ro, "ventas", "2026-12-21T18:00:00Z", &snap); err != nil {
		t.Fatalf("scanDBObjectSizes: %v", err)
	}
	if snap.Objects[0].ContentHash != "h-orders" || snap.Objects[1].ContentHash != "h-items" {
		t.Fatalf("ContentHash must stay invariant after sizing")
	}
	info, ok := storage.ExtractObjectStorage(snap.Objects[0].MetadataJSON)
	if !ok || info.TotalMB != 100 || info.DataMB != 80.25 || info.IndexMB != 19.75 || info.DataFreeMB != 4.5 {
		t.Fatalf("unexpected ObjectStorageInfo: ok=%v info=%+v", ok, info)
	}
	if snap.DatabaseSizeMB != 115 || snap.DatabaseStorage == nil || snap.DatabaseStorage.DataMB != 92.25 || snap.DatabaseStorage.IndexMB != 22.75 || snap.DatabaseStorage.DataFreeMB != 5 {
		t.Fatalf("unexpected DB storage rollup: size=%v info=%+v", snap.DatabaseSizeMB, snap.DatabaseStorage)
	}

	// innodb_file_per_table=0 must NOT multiply shared ibdata1 DATA_FREE across every InnoDB table.
	mock.ExpectQuery(`@@innodb_file_per_table`).WillReturnRows(
		sqlmock.NewRows([]string{"fpt"}).AddRow(0),
	)
	mock.ExpectQuery(`FROM information_schema\.TABLES`).WithArgs("ventas").WillReturnRows(
		sqlmock.NewRows([]string{"table_name", "data_mb", "index_mb", "data_free_mb", "engine"}).
			AddRow("orders", 10.0, 2.0, 512.0, "InnoDB").
			AddRow("items", 5.0, 1.0, 512.0, "InnoDB"),
	)
	snapShared := scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "o1", Name: "orders", ObjectType: "TABLE"},
			{ID: "o2", Name: "items", ObjectType: "TABLE"},
		},
	}
	if err := sc.scanDBObjectSizes(context.Background(), ro, "ventas", "2026-12-21T18:00:00Z", &snapShared); err != nil {
		t.Fatalf("scanDBObjectSizes shared: %v", err)
	}
	if snapShared.DatabaseStorage == nil || snapShared.DatabaseStorage.DataFreeMB != 512 {
		t.Fatalf("expected shared ibdata1 free counted once (512), got %+v", snapShared.DatabaseStorage)
	}
	if sharedOrd, ok := storage.ExtractObjectStorage(snapShared.Objects[0].MetadataJSON); !ok || sharedOrd.DataFreeMB != 0 {
		t.Fatalf("expected table DataFreeMB=0 when file_per_table=0, got ok=%v info=%+v", ok, sharedOrd)
	}

	// Case-sensitive Linux schema match in loadDatabaseSizesWithRO.
	mock.ExpectQuery(`FROM information_schema\.TABLES`).WillReturnRows(
		sqlmock.NewRows([]string{"schema", "size_mb"}).
			AddRow("App", 10.0).
			AddRow("app", 99.0),
	)
	dbs := []scanner.DatabaseInfo{{Name: "App"}, {Name: "app"}}
	if err := sc.loadDatabaseSizesWithRO(context.Background(), ro, dbs); err != nil {
		t.Fatalf("loadDatabaseSizesWithRO: %v", err)
	}
	if dbs[0].SizeMB != 10.0 || dbs[1].SizeMB != 99.0 {
		t.Fatalf("expected exact-case schema sizes 10 and 99, got %+v", dbs)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestG27MySQLPartialRevokesAndMandatoryRoles(t *testing.T) {
	for _, eng := range []storage.EngineKind{storage.EngineMySQL, storage.EngineMariaDB} {
		if err := scanner.ValidateReadOnlyQueryForEngine(eng, queryMySQLPartialRevokes); err != nil {
			t.Fatalf("G27: queryMySQLPartialRevokes failed guard for %s: %v", eng, err)
		}
		if err := scanner.ValidateReadOnlyQueryForEngine(eng, queryMySQLMandatoryRoles); err != nil {
			t.Fatalf("G27: queryMySQLMandatoryRoles failed guard for %s: %v", eng, err)
		}
	}

	// MySQL 8.4: mandatory_roles + partial revokes JSON Restrictions (literal match only, no wildcard expansion).
	t.Run("mysql8_parses_mandatory_roles_and_partial_revokes", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		userCols := []string{
			"User", "Host", "Super", "Grant", "Locked", "IsRole",
			"Sel", "Ins", "Upd", "Del", "Cre", "Drp", "Alt", "Exe",
			"Proc", "ShowV", "Trg", "Evt", "CreR", "AltR",
			"File", "Reload", "Shut", "Ref", "Idx", "Tmp", "Lock",
			"RepS", "RepC", "CreV", "CreU", "ShowDB",
			"CreTS", "CreRole", "DrpRole", "DelHist",
		}
		mock.ExpectQuery(`FROM mysql\.user`).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow("app_ro", "%", "N", "N", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N").
			AddRow("u_plain", "%", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N").
			AddRow("role_mand", "%", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N").
			AddRow("mysql.sys", "localhost", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N"))
		mock.ExpectQuery(`FROM mysql\.role_edges`).WillReturnRows(sqlmock.NewRows([]string{"fu", "fh", "tu", "th"}))
		mock.ExpectQuery(`@@mandatory_roles`).WillReturnRows(sqlmock.NewRows([]string{"mr"}).AddRow("`role_mand`"))
		mock.ExpectQuery(`FROM mysql\.global_grants`).WillReturnRows(sqlmock.NewRows([]string{"u", "h", "p", "g"}))
		mock.ExpectQuery(`FROM mysql\.proxies_priv`).WillReturnRows(sqlmock.NewRows([]string{"h", "u", "ph", "pu", "g"}))
		mock.ExpectQuery(`FROM mysql\.db`).WillReturnRows(sqlmock.NewRows([]string{"h", "d", "u", "s", "i", "up", "dl", "c", "dr", "a", "e", "g", "t", "ev", "cv", "sv", "cr", "ar", "r", "ix", "tm", "lk"}))
		mock.ExpectQuery(`User_attributes`).WillReturnRows(sqlmock.NewRows([]string{"u", "h", "r"}).
			AddRow("app_ro", "%", `[{"Database":"h_r","Privileges":["SELECT"]},{"Database":"hr\\_prod","Privileges":["SELECT","INSERT"]}]`))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMySQL)
		meta := scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "hXr"},
				{Name: "h_r"},
				{Name: "hr_prod"},
				{Name: "sales"},
			},
		}
		if err := sc.scanServerSecurity(context.Background(), ro, "srv-my8", "srv-my8", &meta); err != nil {
			t.Fatalf("scanServerSecurity: %v", err)
		}

		// Verify mandatory_roles applied to non-role, non-system users only.
		roleID := mysqlPrincipalID("srv-my8", "role_mand@%")
		uPlainID := mysqlPrincipalID("srv-my8", "u_plain@%")
		appID := mysqlPrincipalID("srv-my8", "app_ro@%")
		sysID := mysqlPrincipalID("srv-my8", "mysql.sys@localhost")
		gotMembers := map[string]bool{}
		for _, m := range meta.Memberships {
			if m.RolePrincipalID == roleID {
				gotMembers[m.MemberPrincipalID] = true
			}
		}
		if !gotMembers[uPlainID] || !gotMembers[appID] || gotMembers[roleID] || gotMembers[sysID] {
			t.Fatalf("G27 unexpected mandatory_roles members: %+v", meta.Memberships)
		}

		// Verify partial revokes emitted DENY for literal DBs only (not wildcard hXr).
		denies := map[string]bool{}
		for _, p := range meta.Permissions {
			if p.PrincipalID == appID && p.ScopeType == "DATABASE" && p.State == "DENY" {
				denies[p.ObjectName+"|"+p.PermissionName] = true
			}
		}
		if !denies["h_r|SELECT"] || !denies["hr_prod|SELECT"] || !denies["hr_prod|INSERT"] || denies["hXr|SELECT"] {
			t.Fatalf("G27 unexpected partial revoke DENYs: %+v (all=%+v)", denies, meta.Permissions)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("G27 sqlmock: %v", err)
		}
	})

	// MySQL 5.7 fallback: unknown column User_attributes (1054) and unknown system variable mandatory_roles (1193) must be silently ignored.
	t.Run("mysql57_ignores_missing_mandatory_roles_and_user_attributes", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		userCols := []string{
			"User", "Host", "Super", "Grant", "Locked", "IsRole",
			"Sel", "Ins", "Upd", "Del", "Cre", "Drp", "Alt", "Exe",
			"Proc", "ShowV", "Trg", "Evt", "CreR", "AltR",
			"File", "Reload", "Shut", "Ref", "Idx", "Tmp", "Lock",
			"RepS", "RepC", "CreV", "CreU", "ShowDB",
			"CreTS", "CreRole", "DrpRole", "DelHist",
		}
		mock.ExpectQuery(`FROM mysql\.user`).WillReturnRows(sqlmock.NewRows(userCols).
			AddRow("app_ro", "%", "N", "N", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N"))
		mock.ExpectQuery(`FROM mysql\.role_edges`).WillReturnError(errors.New("Error 1146: Table 'mysql.role_edges' doesn't exist"))
		mock.ExpectQuery(`FROM mysql\.roles_mapping`).WillReturnError(errors.New("Error 1146: Table 'mysql.roles_mapping' doesn't exist"))
		mock.ExpectQuery(`@@mandatory_roles`).WillReturnError(errors.New("Error 1193 (HY000): Unknown system variable 'mandatory_roles'"))
		mock.ExpectQuery(`FROM mysql\.global_grants`).WillReturnError(errors.New("Error 1146: Table 'mysql.global_grants' doesn't exist"))
		mock.ExpectQuery(`FROM mysql\.global_priv`).WillReturnError(errors.New("Error 1146: Table 'mysql.global_priv' doesn't exist"))
		mock.ExpectQuery(`FROM information_schema\.USER_PRIVILEGES`).WillReturnRows(sqlmock.NewRows([]string{"g", "p", "ig"}))
		mock.ExpectQuery(`FROM mysql\.proxies_priv`).WillReturnRows(sqlmock.NewRows([]string{"h", "u", "ph", "pu", "g"}))
		mock.ExpectQuery(`FROM mysql\.db`).WillReturnRows(sqlmock.NewRows([]string{"h", "d", "u", "s", "i", "up", "dl", "c", "dr", "a", "e", "g", "t", "ev", "cv", "sv", "cr", "ar", "r", "ix", "tm", "lk"}))
		mock.ExpectQuery(`User_attributes`).WillReturnError(errors.New("Error 1054 (42S22): Unknown column 'User_attributes' in 'field list'"))

		sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
		ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMySQL)
		var meta scanner.ServerMeta
		if err := sc.scanServerSecurity(context.Background(), ro, "srv-my57", "srv-my57", &meta); err != nil {
			t.Fatalf("scanServerSecurity 5.7: %v", err)
		}
		if meta.PermissionsFailed || meta.MembershipsFailed {
			t.Fatalf("G27: MySQL 5.7 missing mandatory_roles/User_attributes must not mark failed: %+v", meta)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("G27 5.7 sqlmock: %v", err)
		}
	})
}
