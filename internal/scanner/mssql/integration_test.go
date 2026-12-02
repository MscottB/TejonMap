package mssql

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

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
