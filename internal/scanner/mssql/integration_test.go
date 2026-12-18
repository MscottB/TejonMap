package mssql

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

	_ "github.com/microsoft/go-mssqldb"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestLiveMSSQLDocker(t *testing.T) {
	portStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MSSQL_PORT"))
	if portStr == "" {
		t.Skip("TEJONMAP_TEST_MSSQL_PORT not set; skipping live SQL Server Docker integration test")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("invalid TEJONMAP_TEST_MSSQL_PORT=%q: %v", portStr, err)
	}

	host := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MSSQL_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	s := New()

	// 1. Privileged sa login -> AuditAmber + WrapReadOnlyDB/ValidateReadOnlyQuery write blocking.
	saCfg := scanner.ServerConfig{
		ID:              "live-mssql-sa",
		Name:            "Live MSSQL SA",
		Engine:          storage.EngineMSSQL,
		Host:            host,
		Port:            port,
		DefaultDB:       "master",
		AuthMode:        storage.AuthSQL,
		Username:        "sa",
		Password:        "TejonTestSql123!",
		TLSMode:         storage.TLSTrue,
		TrustServerCert: true,
		Timeout:         15 * time.Second,
	}

	amberReport, err := s.TestAndAudit(ctx, saCfg)
	if err != nil {
		t.Fatalf("sa TestAndAudit failed: %v", err)
	}
	if amberReport.Status != storage.AuditAmber {
		t.Fatalf("expected sa audit status amber, got %s (issues=%+v)", amberReport.Status, amberReport.Issues)
	}
	if !strings.Contains(amberReport.RecommendedROScript, "VIEW ANY DEFINITION") ||
		!strings.Contains(amberReport.RecommendedROScript, "VIEW SERVER STATE") {
		t.Fatalf("expected RecommendedROScript to contain VIEW ANY DEFINITION and VIEW SERVER STATE, got: %s", amberReport.RecommendedROScript)
	}

	roWrapped, err := s.openReadOnly(saCfg, "TejonTestDB")
	if err != nil {
		t.Fatalf("openReadOnly(TejonTestDB) failed: %v", err)
	}
	defer roWrapped.Close()

	for _, blocked := range []string{
		"CREATE TABLE dbo.Pwn(id INT)",
		"DELETE FROM dbo.Orders",
		"UPDATE dbo.Orders SET Status = 'X'",
	} {
		if _, qErr := roWrapped.QueryContext(ctx, blocked); !errors.Is(qErr, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("expected WrapReadOnlyDB to block %q with ErrWriteQueryBlocked, got %v", blocked, qErr)
		}
	}

	// 2. Least-privilege tejon_ro (VIEW ANY DEFINITION + VIEW SERVER STATE + CONNECT ANY DATABASE) -> AuditGreen + full catalog scan.
	roCfg := saCfg
	roCfg.ID = "live-mssql-ro"
	roCfg.Name = "Live MSSQL RO"
	roCfg.Username = "tejon_ro"
	roCfg.Password = "TejonRoPass123!"
	roCfg.DefaultDB = "TejonTestDB"

	greenReport, err := s.TestAndAudit(ctx, roCfg)
	if err != nil {
		t.Fatalf("ro TestAndAudit failed: %v", err)
	}
	if greenReport.Status != storage.AuditGreen {
		t.Fatalf("expected tejon_ro audit status green, got %s (issues=%+v, warnings=%+v)", greenReport.Status, greenReport.Issues, greenReport.Warnings)
	}
	if greenReport.EngineMajorVersion < 16 {
		t.Fatalf("expected SQL Server major version >= 16, got %d (%s)", greenReport.EngineMajorVersion, greenReport.EngineVersion)
	}

	meta, err := s.ScanServerMeta(ctx, roCfg)
	if err != nil {
		t.Fatalf("ScanServerMeta failed: %v", err)
	}
	foundTestDB := false
	for _, db := range meta.Databases {
		if db.Name == "TejonTestDB" {
			foundTestDB = true
			break
		}
	}
	if !foundTestDB {
		t.Fatalf("expected TejonTestDB in ScanServerMeta, got %+v", meta.Databases)
	}

	snap, err := s.ScanDatabase(ctx, roCfg, "TejonTestDB")
	if err != nil {
		t.Fatalf("ScanDatabase(TejonTestDB) failed: %v", err)
	}

	objByName := make(map[string]storage.DBObjectRecord)
	for _, obj := range snap.Objects {
		objByName[obj.SchemaName+"."+obj.Name] = obj
	}
	custObj, ok := objByName["dbo.Customers"]
	if !ok {
		t.Fatalf("expected dbo.Customers in scanned objects, got %+v", snap.Objects)
	}
	if !strings.Contains(custObj.Description, "Clientes maestros") {
		t.Fatalf("expected dbo.Customers MS_Description, got %q", custObj.Description)
	}
	if _, ok := objByName["dbo.Orders"]; !ok {
		t.Fatalf("expected dbo.Orders in scanned objects")
	}

	var foundTotalCheck bool
	for _, col := range snap.Columns {
		if col.Name == "Total" && strings.Contains(col.CheckOrEnumValues, "0") {
			foundTotalCheck = true
			break
		}
	}
	if !foundTotalCheck {
		t.Fatalf("expected CHECK constraint metadata on Orders.Total, got cols %+v", snap.Columns)
	}
	if len(snap.ForeignKeys) == 0 {
		t.Fatalf("expected at least 1 foreign key (Orders -> Customers), got 0")
	}

	hits := analyzer.FindRoutinesReferencing("Orders", "Status", snap.Routines)
	if len(hits) == 0 {
		t.Fatalf("expected FindRoutinesReferencing(Orders, Status) hits, got 0 (routines=%+v)", snap.Routines)
	}
	var foundCondWrite bool
	for _, hit := range hits {
		if hit.AccessKind == "WRITE" && hit.HasConditionalLogic {
			foundCondWrite = true
			break
		}
	}
	if !foundCondWrite {
		t.Fatalf("expected conditional WRITE hit on Orders.Status, got %+v", hits)
	}
}

func TestLiveMSSQLExpressPR1F1F3F4(t *testing.T) {
	portStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_MSSQL_EXPRESS_PORT"))
	if portStr == "" {
		t.Skip("TEJONMAP_TEST_MSSQL_EXPRESS_PORT not set; skipping live SQL Server Express PR1 test")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("invalid TEJONMAP_TEST_MSSQL_EXPRESS_PORT=%q: %v", portStr, err)
	}
	saPass := os.Getenv("TEJONMAP_TEST_MSSQL_EXPRESS_PASSWORD")
	if saPass == "" {
		t.Fatal("TEJONMAP_TEST_MSSQL_EXPRESS_PASSWORD must be set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Setup Express DB (AUTO_CLOSE ON by default on Express), SINGLE_USER DB, Unicode column, and XML column.
	rawDSN := fmt.Sprintf("sqlserver://sa:%s@127.0.0.1:%d?database=master&encrypt=true&TrustServerCertificate=true", saPass, port)
	adminDB, err := sql.Open("sqlserver", rawDSN)
	if err != nil {
		t.Fatalf("sql.Open admin: %v", err)
	}
	defer adminDB.Close()

	setupStmts := []string{
		`IF DB_ID(N'ExpressAutoDB') IS NULL CREATE DATABASE [ExpressAutoDB]`,
		`ALTER DATABASE [ExpressAutoDB] SET AUTO_CLOSE ON`,
		`IF DB_ID(N'SingleUserDB') IS NULL CREATE DATABASE [SingleUserDB]`,
		`ALTER DATABASE [SingleUserDB] SET SINGLE_USER WITH ROLLBACK IMMEDIATE`,
	}
	for _, st := range setupStmts {
		if _, err := adminDB.ExecContext(ctx, st); err != nil {
			t.Fatalf("setup stmt failed (%s): %v", st, err)
		}
	}
	appDSN := fmt.Sprintf("sqlserver://sa:%s@127.0.0.1:%d?database=ExpressAutoDB&encrypt=true&TrustServerCertificate=true", saPass, port)
	appDB, err := sql.Open("sqlserver", appDSN)
	if err != nil {
		t.Fatalf("sql.Open appDB: %v", err)
	}
	defer appDB.Close()
	for _, st := range []string{
		`IF OBJECT_ID(N'dbo.Facturas', N'U') IS NULL CREATE TABLE dbo.Facturas (id INT PRIMARY KEY, año INT NOT NULL, doc XML NULL)`,
		`IF NOT EXISTS (SELECT 1 FROM dbo.Facturas WHERE id = 1) INSERT INTO dbo.Facturas (id, año, doc) VALUES (1, 2026, '<r x="42"/>')`,
	} {
		if _, err := appDB.ExecContext(ctx, st); err != nil {
			t.Fatalf("setup ExpressAutoDB failed (%s): %v", st, err)
		}
	}

	s := New()
	cfg := scanner.ServerConfig{
		ID:              "tmp-express",
		Host:            "127.0.0.1",
		Port:            port,
		DefaultDB:       "master",
		AuthMode:        storage.AuthSQL,
		Username:        "sa",
		Password:        saPass,
		TLSMode:         storage.TLSTrue,
		TrustServerCert: true,
		Timeout:         15 * time.Second,
	}

	// F3: ExpressAutoDB (AUTO_CLOSE=ON) must be Accessible=true with auto_close=true; SingleUserDB must be skipped.
	meta, err := s.ScanServerMeta(ctx, cfg)
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	var sawExpress, sawSingle bool
	for _, d := range meta.Databases {
		switch d.Name {
		case "ExpressAutoDB":
			sawExpress = true
			if !d.Accessible {
				t.Fatalf("F3: ExpressAutoDB (AUTO_CLOSE=ON) must be Accessible=true, got %+v", d)
			}
			if !strings.Contains(d.MetadataJSON, `"auto_close":true`) {
				t.Fatalf("F3: expected auto_close:true metadata on ExpressAutoDB, got %s", d.MetadataJSON)
			}
		case "SingleUserDB":
			sawSingle = true
			if d.Accessible {
				t.Fatalf("F3: SingleUserDB must stay Accessible=false, got %+v", d)
			}
		}
	}
	if !sawExpress || !sawSingle {
		t.Fatalf("expected both ExpressAutoDB and SingleUserDB, got %+v", meta.Databases)
	}

	// Scan ExpressAutoDB catalog successfully.
	snap, err := s.ScanDatabase(ctx, cfg, "ExpressAutoDB")
	if err != nil {
		t.Fatalf("ScanDatabase(ExpressAutoDB): %v", err)
	}
	if len(snap.Objects) == 0 {
		t.Fatalf("expected dbo.Facturas scanned from ExpressAutoDB")
	}

	// F1 & F4: Guard blocks control-char smuggling and fn_dump_dblog, allows año / 4-part column / XML .value.
	for _, blocked := range []string{
		"SELECT ABS\x01(-5)",
		"SELECT * FROM sys.fn_dump_dblog(NULL, NULL, 'DISK', 1, NULL)",
		"SELECT * FROM [OTRO].master.sys.databases",
	} {
		if _, err := s.ExecuteReadOnlyQuery(ctx, cfg, "ExpressAutoDB", blocked, 10); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("F1/F4 expected ErrWriteQueryBlocked for %q, got %v", blocked, err)
		}
	}
	for _, valid := range []string{
		"SELECT año FROM dbo.Facturas",
		"SELECT ExpressAutoDB.dbo.Facturas.año FROM ExpressAutoDB.dbo.Facturas",
		"SELECT Facturas.doc.value('(/r/@x)[1]', 'int') AS x FROM dbo.Facturas",
	} {
		res, err := s.ExecuteReadOnlyQuery(ctx, cfg, "ExpressAutoDB", valid, 10)
		if err != nil {
			t.Fatalf("F4 expected valid MSSQL query %q to succeed, got %v", valid, err)
		}
		if res.RowCount != 1 {
			t.Fatalf("F4 expected 1 row for %q, got %d", valid, res.RowCount)
		}
	}
}
