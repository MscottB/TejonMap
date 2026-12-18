package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestLivePostgresDocker(t *testing.T) {
	portStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_PG_PORT"))
	if portStr == "" {
		t.Skip("TEJONMAP_TEST_PG_PORT not set; skipping live PostgreSQL Docker integration test")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("invalid TEJONMAP_TEST_PG_PORT=%q: %v", portStr, err)
	}

	host := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_PG_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	s := New()

	// 1. Privileged login -> AuditAmber + ValidateReadOnlyQuery + engine read-only session block.
	superCfg := scanner.ServerConfig{
		ID:        "live-pg-super",
		Name:      "Live PG Super",
		Engine:    storage.EnginePostgres,
		Host:      host,
		Port:      port,
		DefaultDB: "postgres",
		AuthMode:  storage.AuthPGPassword,
		Username:  "postgres",
		Password:  "TejonTestPg123!",
		TLSMode:   storage.TLSDisable,
		Timeout:   10 * time.Second,
	}

	amberReport, err := s.TestAndAudit(ctx, superCfg)
	if err != nil {
		t.Fatalf("super TestAndAudit failed: %v", err)
	}
	if amberReport.Status != storage.AuditAmber {
		t.Fatalf("expected superuser audit status amber, got %s (issues=%+v)", amberReport.Status, amberReport.Issues)
	}
	if !strings.Contains(amberReport.RecommendedROScript, "pg_monitor") {
		t.Fatalf("expected RecommendedROScript to mention pg_monitor, got: %s", amberReport.RecommendedROScript)
	}

	for _, blocked := range []string{
		"CREATE TABLE pwn(id int)",
		"DELETE FROM pg_catalog.pg_class",
		"SELECT pg_terminate_backend(pg_backend_pid())",
	} {
		if err := scanner.ValidateReadOnlyQuery(blocked); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("expected ValidateReadOnlyQuery to block %q with ErrWriteQueryBlocked, got %v", blocked, err)
		}
	}

	// Verify live PostgreSQL rejects writes under BuildConnConfig's default_transaction_read_only=on even for superuser.
	connCfg, err := BuildConnConfig(superCfg, "tejon_demo")
	if err != nil {
		t.Fatalf("BuildConnConfig failed: %v", err)
	}
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		t.Fatalf("pgx.ConnectConfig failed: %v", err)
	}
	defer conn.Close(context.Background())

	_, writeErr := conn.Exec(ctx, "CREATE TABLE should_fail_ro (id int)")
	var pgErr *pgconn.PgError
	if !errors.As(writeErr, &pgErr) || pgErr.Code != "25006" {
		t.Fatalf("expected SQLSTATE 25006 read_only_sql_transaction for write attempt, got %v", writeErr)
	}

	// 2. Least-privilege tejon_ro (pg_monitor + CONNECT, zero table SELECT grants) -> AuditGreen + full catalog scan.
	roCfg := superCfg
	roCfg.ID = "live-pg-ro"
	roCfg.Name = "Live PG RO"
	roCfg.Username = "tejon_ro"
	roCfg.Password = "TejonRoPass123!"
	roCfg.DefaultDB = "tejon_demo"

	greenReport, err := s.TestAndAudit(ctx, roCfg)
	if err != nil {
		t.Fatalf("ro TestAndAudit failed: %v", err)
	}
	if greenReport.Status != storage.AuditGreen {
		t.Fatalf("expected tejon_ro audit status green, got %s (issues=%+v)", greenReport.Status, greenReport.Issues)
	}
	if greenReport.EngineMajorVersion < 16 {
		t.Fatalf("expected PostgreSQL major version >= 16, got %d (%s)", greenReport.EngineMajorVersion, greenReport.EngineVersion)
	}

	meta, err := s.ScanServerMeta(ctx, roCfg)
	if err != nil {
		t.Fatalf("ScanServerMeta failed: %v", err)
	}
	foundDemoDB := false
	for _, db := range meta.Databases {
		if db.Name == "tejon_demo" {
			foundDemoDB = true
			break
		}
	}
	if !foundDemoDB {
		t.Fatalf("expected tejon_demo database in ScanServerMeta, got %+v", meta.Databases)
	}

	snap, err := s.ScanDatabase(ctx, roCfg, "tejon_demo")
	if err != nil {
		t.Fatalf("ScanDatabase(tejon_demo) failed: %v", err)
	}

	objByName := make(map[string]storage.DBObjectRecord)
	for _, obj := range snap.Objects {
		objByName[obj.SchemaName+"."+obj.Name] = obj
	}
	custObj, ok := objByName["public.customers"]
	if !ok {
		t.Fatalf("expected public.customers in scanned objects, got %+v", snap.Objects)
	}
	if !strings.Contains(custObj.Description, "Clientes maestros") {
		t.Fatalf("expected public.customers pg_description, got %q", custObj.Description)
	}
	if _, ok := objByName["public.orders"]; !ok {
		t.Fatalf("expected public.orders in scanned objects")
	}

	var foundTotalCheck, foundStatusEnum bool
	for _, col := range snap.Columns {
		if col.Name == "total" && strings.Contains(strings.ToLower(col.CheckOrEnumValues), "total >= 0") {
			foundTotalCheck = true
		}
		if col.Name == "status" && strings.Contains(strings.ToLower(col.CheckOrEnumValues), "pending") && strings.Contains(strings.ToLower(col.CheckOrEnumValues), "review") {
			foundStatusEnum = true
		}
	}
	if !foundTotalCheck {
		t.Fatalf("expected CHECK constraint metadata on orders.total, got cols %+v", snap.Columns)
	}
	if !foundStatusEnum {
		t.Fatalf("expected ENUM metadata on orders.status, got cols %+v", snap.Columns)
	}
	if len(snap.ForeignKeys) == 0 {
		t.Fatalf("expected at least 1 foreign key (orders -> customers), got 0")
	}

	hits := analyzer.FindRoutinesReferencing("orders", "status", snap.Routines)
	if len(hits) == 0 {
		t.Fatalf("expected FindRoutinesReferencing(orders, status) hits, got 0 (routines=%+v)", snap.Routines)
	}
	var foundCondWrite bool
	for _, hit := range hits {
		if hit.AccessKind == "WRITE" && hit.HasConditionalLogic {
			foundCondWrite = true
			break
		}
	}
	if !foundCondWrite {
		t.Fatalf("expected conditional WRITE hit on orders.status, got %+v", hits)
	}
}

func TestLivePostgresPR1SequencesAndUnicodeF4F6(t *testing.T) {
	portStr := strings.TrimSpace(os.Getenv("TEJONMAP_TEST_PG_PR1_PORT"))
	if portStr == "" {
		t.Skip("TEJONMAP_TEST_PG_PR1_PORT not set; skipping live PostgreSQL PR1 test")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		t.Fatalf("invalid TEJONMAP_TEST_PG_PR1_PORT=%q: %v", portStr, err)
	}
	pass := os.Getenv("TEJONMAP_TEST_PG_PR1_PASSWORD")
	if pass == "" {
		t.Fatal("TEJONMAP_TEST_PG_PR1_PASSWORD must be set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	adminConn, err := pgx.Connect(ctx, fmt.Sprintf("postgres://postgres:%s@127.0.0.1:%d/postgres?sslmode=disable", pass, port))
	if err != nil {
		t.Fatalf("pgx.Connect admin: %v", err)
	}
	defer adminConn.Close(context.Background())

	for _, st := range []string{
		`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'seq_reader') THEN CREATE ROLE seq_reader LOGIN PASSWORD 'SeqPass_1!'; END IF; END $$`,
		`CREATE SEQUENCE IF NOT EXISTS public.facturas_id_seq`,
		`CREATE TABLE IF NOT EXISTS public.facturas (id INT PRIMARY KEY, año INT NOT NULL)`,
		`INSERT INTO public.facturas (id, año) VALUES (1, 2026) ON CONFLICT (id) DO NOTHING`,
		`GRANT USAGE, UPDATE ON SEQUENCE public.facturas_id_seq TO seq_reader`,
	} {
		if _, err := adminConn.Exec(ctx, st); err != nil {
			t.Fatalf("setup PG stmt failed (%s): %v", st, err)
		}
	}

	s := New()
	cfg := scanner.ServerConfig{
		ID:        "tmp-pg16",
		Host:      "127.0.0.1",
		Port:      port,
		DefaultDB: "postgres",
		AuthMode:  storage.AuthPGPassword,
		Username:  "postgres",
		Password:  pass,
		TLSMode:   storage.TLSDisable,
		Timeout:   15 * time.Second,
	}

	snap, err := s.ScanDatabase(ctx, cfg, "postgres")
	if err != nil {
		t.Fatalf("ScanDatabase(postgres): %v", err)
	}
	seqPerms := map[string]string{}
	for _, p := range snap.Permissions {
		if p.ObjectName == "public.facturas_id_seq" {
			seqPerms[p.PermissionName] = p.ScopeType
		}
	}
	if seqPerms["USAGE"] != "SEQUENCE" || seqPerms["UPDATE"] != "SEQUENCE" {
		t.Fatalf("F6.2 expected USAGE & UPDATE with ScopeType=SEQUENCE on public.facturas_id_seq, got %+v", seqPerms)
	}

	// F4.1: Unicode bare identifier SELECT año FROM public.facturas.
	res, err := s.ExecuteReadOnlyQuery(ctx, cfg, "postgres", "SELECT año FROM public.facturas", 10)
	if err != nil {
		t.Fatalf("F4.1 ExecuteReadOnlyQuery(año): %v", err)
	}
	if res.RowCount != 1 {
		t.Fatalf("F4.1 expected 1 row, got %d", res.RowCount)
	}
}
