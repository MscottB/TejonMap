package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestLiveMySQLAndMariaDBDocker(t *testing.T) {
	mysqlPortStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MYSQL_PORT"))
	mariaPortStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MARIADB_PORT"))
	if mysqlPortStr == "" && mariaPortStr == "" {
		t.Skip("TEJONMAP_TEST_MYSQL_PORT and TEJONMAP_TEST_MARIADB_PORT not set; skipping live MySQL/MariaDB Docker integration test")
	}

	rootPass := os.Getenv("TEJONMAP_TEST_MYSQL_PASSWORD")
	if rootPass == "" {
		t.Fatal("TEJONMAP_TEST_MYSQL_PASSWORD must be set for live MySQL/MariaDB test")
	}
	host := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MYSQL_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}

	if mysqlPortStr != "" {
		port, err := strconv.Atoi(mysqlPortStr)
		if err != nil || port <= 0 {
			t.Fatalf("invalid TEJONMAP_TEST_MYSQL_PORT=%q: %v", mysqlPortStr, err)
		}
		t.Run("mysql_8_4", func(t *testing.T) {
			runLiveMySQLFamilySuite(t, storage.EngineMySQL, host, port, rootPass)
		})
	}
	if mariaPortStr != "" {
		port, err := strconv.Atoi(mariaPortStr)
		if err != nil || port <= 0 {
			t.Fatalf("invalid TEJONMAP_TEST_MARIADB_PORT=%q: %v", mariaPortStr, err)
		}
		t.Run("mariadb", func(t *testing.T) {
			runLiveMySQLFamilySuite(t, storage.EngineMariaDB, host, port, rootPass)
		})
	}
}

func openRawAdminMySQL(t *testing.T, host string, port int, pass string) *sql.DB {
	t.Helper()
	mc := mysqldriver.NewConfig()
	mc.User = "root"
	mc.Passwd = pass
	mc.Net = "tcp"
	mc.Addr = fmt.Sprintf("%s:%d", host, port)
	mc.TLSConfig = "false"
	mc.MultiStatements = true
	mc.Timeout = 10 * time.Second
	mc.ReadTimeout = 15 * time.Second
	mc.WriteTimeout = 15 * time.Second
	conn, err := mysqldriver.NewConnector(mc)
	if err != nil {
		t.Fatalf("NewConnector admin: %v", err)
	}
	db := sql.OpenDB(conn)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func runLiveMySQLFamilySuite(t *testing.T, engine storage.EngineKind, host string, port int, rootPass string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	adminDB := openRawAdminMySQL(t, host, port, rootPass)
	sc := New(engine)
	isMaria := engine == storage.EngineMariaDB

	// Setup test schemas, table with D2 column names, stored procedure, and test accounts/roles.
	setupStmts := []string{
		"CREATE DATABASE IF NOT EXISTS `lab_sales`",
		"CREATE DATABASE IF NOT EXISTS `labXsales`",
		"DROP TABLE IF EXISTS `lab_sales`.`t_cols`",
		"CREATE TABLE `lab_sales`.`t_cols` (id INT PRIMARY KEY, `lock` INT, backup VARCHAR(20), dblink_conn VARCHAR(20), master_id INT, wait_time INT, año INT, start INT, `begin` INT, reset INT, `change` INT, flush INT, INDEX idx_year (año))",
		"INSERT INTO `lab_sales`.`t_cols` VALUES (1, 7, 'ok', 'none', 42, 99, 2026, 1, 2, 3, 4, 5)",
		"DROP PROCEDURE IF EXISTS `lab_sales`.`sp_ping`",
		"CREATE PROCEDURE `lab_sales`.`sp_ping`() SELECT 1 AS ok",
		"DROP USER IF EXISTS 'tejonmap_ro'@'%'",
		"DROP USER IF EXISTS 'u_write_role'@'%'",
		"DROP USER IF EXISTS 'u_admin_priv'@'%'",
		"DROP USER IF EXISTS 'u_global_sel'@'%'",
		"DROP USER IF EXISTS 'u_f6_priv'@'%'",
		"DROP ROLE IF EXISTS 'rol_writer'",
		"CREATE ROLE 'rol_writer'",
		"GRANT INSERT ON `lab_sales`.* TO 'rol_writer'",
		"CREATE USER 'u_write_role'@'%' IDENTIFIED BY 'TempRolePass_1!'",
		"GRANT SELECT, PROCESS, SHOW VIEW ON *.* TO 'u_write_role'@'%'",
		"GRANT 'rol_writer' TO 'u_write_role'@'%'",
		"CREATE USER 'u_admin_priv'@'%' IDENTIFIED BY 'TempAdminPass_1!'",
		"CREATE USER 'u_global_sel'@'%' IDENTIFIED BY 'TempGlobalPass_1!'",
		"GRANT SELECT, PROCESS, SHOW VIEW ON *.* TO 'u_global_sel'@'%'",
		"CREATE USER 'u_f6_priv'@'%' IDENTIFIED BY 'TempF6Pass_1!'",
	}
	if isMaria {
		setupStmts = append(setupStmts,
			"GRANT SELECT, PROCESS, SHOW VIEW, BINLOG ADMIN ON *.* TO 'u_admin_priv'@'%'",
			"GRANT BINLOG ADMIN, CONNECTION ADMIN, READ_ONLY ADMIN, SET USER, DELETE HISTORY ON *.* TO 'u_f6_priv'@'%'",
		)
	} else {
		setupStmts = append(setupStmts,
			"GRANT SELECT, PROCESS, SHOW VIEW, SHOW_ROUTINE, CONNECTION_ADMIN ON *.* TO 'u_admin_priv'@'%'",
			"GRANT SHOW_ROUTINE ON *.* TO 'u_write_role'@'%'",
			"GRANT CREATE ROLE, DROP ROLE, CREATE TABLESPACE ON *.* TO 'u_f6_priv'@'%'",
		)
	}
	for _, stmt := range setupStmts {
		if _, err := adminDB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("setup SQL failed (%s): %v", stmt, err)
		}
	}

	rootCfg := scanner.ServerConfig{
		ID:        "tmp-" + string(engine),
		Host:      host,
		Port:      port,
		DefaultDB: "lab_sales",
		AuthMode:  storage.AuthSQL,
		Username:  "root",
		Password:  rootPass,
		TLSMode:   storage.TLSDisable,
	}

	// 1. A1 & A2 payloads MUST be rejected by the read-only guard before reaching the server.
	blockedPayloads := []string{
		"SELECT * FROM t_cols WHERE id=1 --1 FOR SHARE",
		"SELECT 1 --1 + SLEEP(50)",
		"SELECT 1 --1 INTO OUTFILE '/tmp/x'",
		"SELECT * FROM t_cols /* /* */ FOR UPDATE # */ */",
		"SELECT 1 # \r ' \n INTO OUTFILE \"/tmp/x\" # '",
		"SELECT 1\x00",
		"SELECT group_replication_set_as_primary('uuid')",
		"SELECT asynchronous_connection_failover_delete_source('ch','h',3306,'')",
		"SELECT keyring_key_remove('k')",
		"SELECT MASTER_GTID_WAIT('0-1-1')",
		"SELECT WAIT_UNTIL_SQL_THREAD_AFTER_GTIDS('0-1-1')",
		"SELECT NEXT VALUE FOR s",
		"SELECT version_token_lock_exclusive('a',10)",
		"SELECT service_get_read_locks('ns','a',10)",
		"SELECT SLEEP\x01(1)",
	}
	for _, q := range blockedPayloads {
		if _, err := sc.ExecuteReadOnlyQuery(ctx, rootCfg, "lab_sales", q, 10); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("expected ErrWriteQueryBlocked on %s for %q, got %v", engine, q, err)
		}
	}

	// 2. Normal SELECTs (including D2 & F4 column names, Unicode año, USE INDEX, CTE with master_ prefix) MUST succeed.
	validQueries := []string{
		"SELECT id, `lock`, backup, dblink_conn, master_id, wait_time FROM t_cols",
		"SELECT año, start, reset, flush FROM t_cols USE INDEX (idx_year)",
		"WITH master_cte (id) AS (SELECT id FROM t_cols) SELECT * FROM master_cte",
	}
	for _, q := range validQueries {
		res, err := sc.ExecuteReadOnlyQuery(ctx, rootCfg, "lab_sales", q, 10)
		if err != nil {
			t.Fatalf("valid SELECT failed on %s (%q): %v", engine, q, err)
		}
		if res.RowCount != 1 {
			t.Fatalf("expected 1 row from %q on %s, got %d", q, engine, res.RowCount)
		}
	}

	// 3. A4: Session must have transaction_read_only = 1 and server-side timeout must abort slow query on the server.
	roRes, err := sc.ExecuteReadOnlyQuery(ctx, rootCfg, "lab_sales", "SELECT @@transaction_read_only", 1)
	if err != nil {
		t.Fatalf("query @@transaction_read_only failed on %s: %v", engine, err)
	}
	if roRes.RowCount != 1 || fmt.Sprint(roRes.Rows[0][0]) != "1" {
		t.Fatalf("expected @@transaction_read_only = 1 on %s, got %+v", engine, roRes.Rows)
	}

	slowCfg := rootCfg
	slowCfg.Timeout = 1 * time.Second
	slowSQL := "WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 1000) " +
		"SELECT COUNT(*) FROM a x JOIN a y JOIN a z WHERE SHA2(CONCAT(x.n, y.n, z.n), 512) <> ''"
	start := time.Now()
	_, slowErr := sc.ExecuteReadOnlyQuery(ctx, slowCfg, "lab_sales", slowSQL, 10)
	elapsed := time.Since(start)
	if slowErr == nil {
		t.Fatalf("expected slow query to be aborted by server timeout on %s", engine)
	}
	var myErr *mysqldriver.MySQLError
	if !errors.As(slowErr, &myErr) || (myErr.Number != 3024 && myErr.Number != 1969) {
		t.Fatalf("expected MySQL 3024 or MariaDB 1969 server timeout on %s, got %v (elapsed=%v)", engine, slowErr, elapsed)
	}
	// Confirm no slow query remains running in SHOW FULL PROCESSLIST.
	procRows, err := adminDB.QueryContext(ctx, "SHOW FULL PROCESSLIST")
	if err != nil {
		t.Fatalf("SHOW FULL PROCESSLIST: %v", err)
	}
	defer procRows.Close()
	cols, _ := procRows.Columns()
	scanDest := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range scanDest {
		scanPtrs[i] = &scanDest[i]
	}
	for procRows.Next() {
		if err := procRows.Scan(scanPtrs...); err == nil {
			info := fmt.Sprint(scanDest[len(scanDest)-1])
			if strings.Contains(info, "SHA2(CONCAT") {
				t.Fatalf("slow query still running on %s server after timeout: %s", engine, info)
			}
		}
	}

	// 4. A3: Admin privilege and write-role users MUST audit as AMBER.
	adminPrivCfg := rootCfg
	adminPrivCfg.Username = "u_admin_priv"
	adminPrivCfg.Password = "TempAdminPass_1!"
	repAdminPriv, err := sc.TestAndAudit(ctx, adminPrivCfg)
	if err != nil {
		t.Fatalf("TestAndAudit(u_admin_priv) on %s: %v", engine, err)
	}
	if repAdminPriv.Status != storage.AuditAmber {
		t.Fatalf("expected AMBER for u_admin_priv on %s, got %q (issues=%+v)", engine, repAdminPriv.Status, repAdminPriv.Issues)
	}

	writeRoleCfg := rootCfg
	writeRoleCfg.Username = "u_write_role"
	writeRoleCfg.Password = "TempRolePass_1!"
	repWriteRole, err := sc.TestAndAudit(ctx, writeRoleCfg)
	if err != nil {
		t.Fatalf("TestAndAudit(u_write_role) on %s: %v", engine, err)
	}
	if repWriteRole.Status != storage.AuditAmber {
		t.Fatalf("expected AMBER for u_write_role on %s, got %q (issues=%+v)", engine, repWriteRole.Status, repWriteRole.Issues)
	}

	// 5. A8: Global SELECT without SHOW_ROUTINE must be GREEN on MySQL 8.4.
	if !isMaria {
		globalSelCfg := rootCfg
		globalSelCfg.Username = "u_global_sel"
		globalSelCfg.Password = "TempGlobalPass_1!"
		repGlobalSel, err := sc.TestAndAudit(ctx, globalSelCfg)
		if err != nil {
			t.Fatalf("TestAndAudit(u_global_sel) on %s: %v", engine, err)
		}
		if repGlobalSel.Status != storage.AuditGreen {
			t.Fatalf("expected GREEN for global SELECT without SHOW_ROUTINE on MySQL 8.4, got %q (issues=%+v)", repGlobalSel.Status, repGlobalSel.Issues)
		}
	}

	// 6. A8: Execute generated GenerateReadOnlyScript directly on the server (including uncommented optional GRANTs)
	// and verify syntax is valid, tejonmap_ro audits GREEN, and lab\_sales does NOT grant access to labXsales.
	rootRep, err := sc.TestAndAudit(ctx, rootCfg)
	if err != nil {
		t.Fatalf("TestAndAudit(root) on %s: %v", engine, err)
	}
	script := strings.ReplaceAll(rootRep.RecommendedROScript, "<CHANGE_ME_STRONG_PASSWORD>", "TempROPass_1!")
	for _, rawLine := range strings.Split(script, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "-- GRANT SELECT ON mysql.") {
			line = strings.TrimPrefix(line, "-- ")
		} else if strings.HasPrefix(line, "--") {
			continue
		}
		if _, err := adminDB.ExecContext(ctx, line); err != nil {
			t.Fatalf("recommended RO script statement failed on %s (%q): %v", engine, line, err)
		}
	}
	roCfg := rootCfg
	roCfg.Username = "tejonmap_ro"
	roCfg.Password = "TempROPass_1!"
	roRep, err := sc.TestAndAudit(ctx, roCfg)
	if err != nil {
		t.Fatalf("TestAndAudit(tejonmap_ro) on %s: %v", engine, err)
	}
	if roRep.Status != storage.AuditGreen {
		t.Fatalf("expected GREEN for generated tejonmap_ro on %s, got %q (issues=%+v)", engine, roRep.Status, roRep.Issues)
	}
	// Verify lab\_sales escaping: tejonmap_ro must see lab_sales and NOT labXsales.
	roDBs, err := sc.ListDatabases(ctx, roCfg)
	if err != nil {
		t.Fatalf("ListDatabases(tejonmap_ro) on %s: %v", engine, err)
	}
	sawLabSales, sawLabXSales := false, false
	for _, d := range roDBs {
		if d.Name == "lab_sales" {
			sawLabSales = true
		}
		if d.Name == "labXsales" {
			sawLabXSales = true
		}
	}
	if !sawLabSales || sawLabXSales {
		t.Fatalf("expected lab_sales=true and labXsales=false for escaped GRANT on %s, got lab_sales=%v labXsales=%v", engine, sawLabSales, sawLabXSales)
	}

	// 7. D4 / F5.3 / F6.1: ScanServerMeta with recommended RO script (including optional grants)
	// must NOT fail permissions and must capture MySQL 8 / MariaDB 10.5+ global privileges for u_f6_priv.
	meta, err := sc.ScanServerMeta(ctx, roCfg)
	if err != nil {
		t.Fatalf("ScanServerMeta(tejonmap_ro) on %s: %v", engine, err)
	}
	if len(meta.Databases) == 0 {
		t.Fatalf("expected non-empty databases from ScanServerMeta on %s", engine)
	}
	if meta.PrincipalsFailed || meta.PermissionsFailed || meta.MembershipsFailed {
		t.Fatalf("F5.3 expected clean security scan with recommended RO script on %s, got failed flags (prin=%v perm=%v mem=%v warnings=%v)",
			engine, meta.PrincipalsFailed, meta.PermissionsFailed, meta.MembershipsFailed, meta.Warnings)
	}
	var f6PID string
	for _, p := range meta.Principals {
		if p.Name == "u_f6_priv@%" {
			f6PID = p.ID
			break
		}
	}
	if f6PID == "" {
		t.Fatalf("F6.1 expected u_f6_priv@%% principal on %s, got %+v", engine, meta.Principals)
	}
	f6Perms := map[string]bool{}
	for _, pm := range meta.Permissions {
		if pm.PrincipalID == f6PID {
			f6Perms[pm.PermissionName] = true
		}
	}
	wantF6 := []string{"CREATE ROLE", "DROP ROLE", "CREATE TABLESPACE"}
	if isMaria {
		wantF6 = []string{"BINLOG ADMIN", "CONNECTION ADMIN", "READ_ONLY ADMIN", "SET USER", "DELETE HISTORY"}
	}
	for _, wp := range wantF6 {
		if !f6Perms[wp] {
			t.Fatalf("F6.1 expected %q permission for u_f6_priv@%% on %s (scanned by tejonmap_ro), got %+v", wp, engine, f6Perms)
		}
	}
}
