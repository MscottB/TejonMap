package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type mockRow struct {
	vals []any
	err  error
}

func (r *mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return assignRowValues(r.vals, dest)
}

type mockRows struct {
	data [][]any
	idx  int
	err  error
}

func (r *mockRows) Next() bool {
	if r.err != nil {
		return false
	}
	if r.idx >= len(r.data) {
		return false
	}
	r.idx++
	return true
}

func (r *mockRows) Scan(dest ...any) error {
	if r.idx == 0 || r.idx > len(r.data) {
		return errors.New("mockRows.Scan called without active row")
	}
	return assignRowValues(r.data[r.idx-1], dest)
}

func (r *mockRows) Err() error { return r.err }
func (r *mockRows) Close()     {}

func assignRowValues(src []any, dest []any) error {
	if len(src) != len(dest) {
		return fmt.Errorf("column count mismatch: got %d values, want %d dests", len(src), len(dest))
	}
	for i := range dest {
		dv := reflect.ValueOf(dest[i])
		if dv.Kind() != reflect.Ptr || dv.IsNil() {
			return fmt.Errorf("dest[%d] is not a non-nil pointer (%T)", i, dest[i])
		}
		if src[i] == nil {
			dv.Elem().SetZero()
			continue
		}
		sv := reflect.ValueOf(src[i])
		if sv.Type().AssignableTo(dv.Elem().Type()) {
			dv.Elem().Set(sv)
			continue
		}
		if sv.Type().ConvertibleTo(dv.Elem().Type()) {
			dv.Elem().Set(sv.Convert(dv.Elem().Type()))
			continue
		}
		return fmt.Errorf("cannot assign %T to %s at col %d", src[i], dv.Elem().Type(), i)
	}
	return nil
}

type queryExpectation struct {
	match func(sql string) bool
	rows  [][]any
	err   error
}

type mockRunner struct {
	expectations []queryExpectation
	executed     []string
	closed       bool
}

func (m *mockRunner) Query(_ context.Context, sql string, _ ...any) (pgxRows, error) {
	m.executed = append(m.executed, sql)
	for _, exp := range m.expectations {
		if exp.match(sql) {
			if exp.err != nil {
				return nil, exp.err
			}
			return &mockRows{data: exp.rows}, nil
		}
	}
	return nil, fmt.Errorf("unexpected Query SQL: %s", sql)
}

func (m *mockRunner) QueryRow(_ context.Context, sql string, _ ...any) pgxRow {
	m.executed = append(m.executed, sql)
	for _, exp := range m.expectations {
		if exp.match(sql) {
			if exp.err != nil {
				return &mockRow{err: exp.err}
			}
			if len(exp.rows) == 0 {
				return &mockRow{err: errors.New("no rows in result set")}
			}
			return &mockRow{vals: exp.rows[0]}
		}
	}
	// Default for audits that do not exercise privileged predefined roles.
	if strings.Contains(sql, "AS privileged_roles") {
		return &mockRow{vals: []any{""}}
	}
	return &mockRow{err: fmt.Errorf("unexpected QueryRow SQL: %s", sql)}
}

func (m *mockRunner) Close() { m.closed = true }

func TestBuildConnConfigForcesReadOnlyGuardrails(t *testing.T) {
	cases := []struct {
		name               string
		cfg                scanner.ServerConfig
		dbOverride         string
		wantDB             string
		wantPort           uint16
		wantTLSNil         bool
		wantInsecureSkip   bool
		wantErrSubstr      string
	}{
		{
			name: "default_pg_password_tls_disable",
			cfg: scanner.ServerConfig{
				Host:      "pg-prod.corp.local",
				DefaultDB: "erp",
				Username:  "tejonmap_ro",
				Password:  "p@ss'w\\ord",
				TLSMode:   storage.TLSDisable,
				Timeout:   10 * time.Second,
			},
			wantDB:     "erp",
			wantPort:   5432,
			wantTLSNil: true,
		},
		{
			name: "empty_tls_mode_defaults_to_verify_full",
			cfg: scanner.ServerConfig{
				Host:      "pg-prod.corp.local",
				DefaultDB: "erp",
				Username:  "tejonmap_ro",
				Password:  "secret",
			},
			wantDB:           "erp",
			wantPort:         5432,
			wantTLSNil:       false,
			wantInsecureSkip: false,
		},
		{
			name: "empty_tls_mode_with_trust_server_cert",
			cfg: scanner.ServerConfig{
				Host:            "pg-prod.corp.local",
				DefaultDB:       "erp",
				Username:        "tejonmap_ro",
				Password:        "secret",
				TrustServerCert: true,
			},
			wantDB:           "erp",
			wantPort:         5432,
			wantTLSNil:       false,
			wantInsecureSkip: true,
		},
		{
			name: "tls_true_trust_server_cert_and_db_override",
			cfg: scanner.ServerConfig{
				Host:            "10.0.0.20",
				Port:            5433,
				DefaultDB:       "postgres",
				AuthMode:        storage.AuthPGPassword,
				Username:        "ro_user",
				Password:        "secret",
				TLSMode:         storage.TLSTrue,
				TrustServerCert: true,
			},
			dbOverride:       "analytics",
			wantDB:           "analytics",
			wantPort:         5433,
			wantTLSNil:       false,
			wantInsecureSkip: true,
		},
		{
			name: "tls_strict_verifies_cert_and_hostname",
			cfg: scanner.ServerConfig{
				Host:            "pg.example.com",
				Port:            5432,
				AuthMode:        storage.AuthPGPassword,
				Username:        "ro_user",
				Password:        "secret",
				TLSMode:         storage.TLSStrict,
				TrustServerCert: true, // strict must ignore TrustServerCert
			},
			wantDB:           "postgres",
			wantPort:         5432,
			wantTLSNil:       false,
			wantInsecureSkip: false,
		},
		{
			name: "rejects_windows_auth",
			cfg: scanner.ServerConfig{
				Host:     "pg.example.com",
				AuthMode: storage.AuthWindowsSSPI,
				Username: "user",
			},
			wantErrSubstr: "auth_mode",
		},
		{
			name: "rejects_legacy_tls10",
			cfg: scanner.ServerConfig{
				Host:     "pg.example.com",
				Username: "user",
				TLSMode:  storage.TLSLegacyTLS10,
			},
			wantErrSubstr: "tls_mode",
		},
		{
			name: "rejects_missing_host",
			cfg: scanner.ServerConfig{
				Username: "user",
			},
			wantErrSubstr: "host",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cc, err := BuildConnConfig(tc.cfg, tc.dbOverride)
			if tc.wantErrSubstr != "" {
				if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.wantErrSubstr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErrSubstr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("BuildConnConfig unexpected error: %v", err)
			}

			if cc.RuntimeParams["default_transaction_read_only"] != "on" {
				t.Fatalf("default_transaction_read_only = %q, want on", cc.RuntimeParams["default_transaction_read_only"])
			}
			if cc.RuntimeParams["statement_timeout"] != "15000" {
				t.Fatalf("statement_timeout = %q, want 15000", cc.RuntimeParams["statement_timeout"])
			}
			if cc.RuntimeParams["lock_timeout"] != "2000" {
				t.Fatalf("lock_timeout = %q, want 2000", cc.RuntimeParams["lock_timeout"])
			}
			if cc.RuntimeParams["application_name"] != "TejonMap_RO" {
				t.Fatalf("application_name = %q, want TejonMap_RO", cc.RuntimeParams["application_name"])
			}
			if cc.Database != tc.wantDB {
				t.Fatalf("Database = %q, want %q", cc.Database, tc.wantDB)
			}
			if cc.Port != tc.wantPort {
				t.Fatalf("Port = %d, want %d", cc.Port, tc.wantPort)
			}
			if cc.Password != tc.cfg.Password {
				t.Fatalf("Password mismatch: got %q, want %q", cc.Password, tc.cfg.Password)
			}
			if tc.wantTLSNil {
				if cc.TLSConfig != nil {
					t.Fatalf("expected nil TLSConfig, got %+v", cc.TLSConfig)
				}
			} else {
				if cc.TLSConfig == nil {
					t.Fatalf("expected non-nil TLSConfig")
				}
				if cc.TLSConfig.InsecureSkipVerify != tc.wantInsecureSkip {
					t.Fatalf("InsecureSkipVerify = %v, want %v", cc.TLSConfig.InsecureSkipVerify, tc.wantInsecureSkip)
				}
			}
		})
	}
}

func TestAuditPG96FallbackAndPG14PublicSchema(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{
		ID:        "srv-pg",
		Host:      "pg.internal",
		DefaultDB: "appdb",
		Username:  "tejonmap_ro",
		Password:  "secret",
	}

	t.Run("pg96_clean_ro_user", func(t *testing.T) {
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"9.6.24", 90624, "PostgreSQL 9.6.24 on x86_64-pc-linux-gnu", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows:  [][]any{{false, false, false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") },
					rows:  [][]any{{"public", true, true, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
			},
		}

		sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})

		report, err := sc.TestAndAudit(ctx, cfg)
		if err != nil {
			t.Fatalf("TestAndAudit error: %v", err)
		}
		for _, q := range runner.executed {
			if strings.Contains(q, "pg_monitor") {
				t.Fatalf("PG 9.6 audit must not query pg_monitor: %s", q)
			}
			if strings.Contains(q, "'p'") {
				t.Fatalf("PG 9.6 audit must not reference relkind 'p': %s", q)
			}
		}
		if report.Status != storage.AuditGreen {
			t.Fatalf("expected AuditGreen on PG 9.6 clean RO user, got %q (issues: %+v)", report.Status, report.Issues)
		}
		if report.EngineMajorVersion != 9 {
			t.Fatalf("expected EngineMajorVersion 9, got %d", report.EngineMajorVersion)
		}
		if !containsSubstring(report.Warnings, "pg_stat_activity") {
			t.Fatalf("expected warning about pg_stat_activity visibility on PG 9.6, got %+v", report.Warnings)
		}
		if strings.Contains(report.RecommendedROScript, "GRANT pg_monitor") {
			t.Fatalf("PG 9.6 RecommendedROScript must omit GRANT pg_monitor:\n%s", report.RecommendedROScript)
		}
		if script := sc.GenerateReadOnlyScript(cfg, report); strings.Contains(script, "GRANT pg_monitor") {
			t.Fatalf("GenerateReadOnlyScript must omit GRANT pg_monitor for PG 9.6:\n%s", script)
		}
	})

	t.Run("pg14_public_schema_default_create_not_amber", func(t *testing.T) {
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"14.11", 140011, "PostgreSQL 14.11", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows:  [][]any{{false, false, false, false, false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") },
					// Only PUBLIC has CREATE on public; direct_or_role_create = false.
					rows: [][]any{{"public", true, true, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
			},
		}

		sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})

		report, err := sc.TestAndAudit(ctx, cfg)
		if err != nil {
			t.Fatalf("TestAndAudit error: %v", err)
		}
		if report.Status != storage.AuditGreen {
			t.Fatalf("expected AuditGreen on PG 14.11 with default PUBLIC CREATE on public, got %q (issues: %+v)", report.Status, report.Issues)
		}
		if !containsSubstring(report.Warnings, "REVOKE CREATE ON SCHEMA public FROM PUBLIC;") {
			t.Fatalf("expected warning recommending REVOKE CREATE ON SCHEMA public FROM PUBLIC;, got %+v", report.Warnings)
		}
		if !strings.Contains(report.RecommendedROScript, "REVOKE CREATE ON SCHEMA public FROM PUBLIC;") {
			t.Fatalf("expected RecommendedROScript to include REVOKE CREATE ON SCHEMA public FROM PUBLIC;\n%s", report.RecommendedROScript)
		}
		if !strings.Contains(report.RecommendedROScript, "GRANT pg_monitor TO") {
			t.Fatalf("expected PG 14 RecommendedROScript to include GRANT pg_monitor\n%s", report.RecommendedROScript)
		}
	})

	t.Run("precedence_amber_over_red", func(t *testing.T) {
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "admin_user"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					// rolsuper=true (amber) AND has_pg_monitor=false
					rows: [][]any{{true, false, false, false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, false}}, // missing connect (red)
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
			},
		}

		sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})
		report, err := sc.TestAndAudit(ctx, cfg)
		if err != nil {
			t.Fatalf("TestAndAudit error: %v", err)
		}
		if report.Status != storage.AuditAmber {
			t.Fatalf("expected AuditAmber precedence over red, got %q", report.Status)
		}
	})

	t.Run("audit_database_explicit_create_on_pg14_is_amber", func(t *testing.T) {
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"14.11", 140011, "PostgreSQL 14.11", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") },
					rows:  [][]any{{"public", true, true, true}}, // explicit/owned CREATE
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
			},
		}

		sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})
		report, err := sc.AuditDatabase(ctx, cfg, "reporting")
		if err != nil {
			t.Fatalf("AuditDatabase error: %v", err)
		}
		if report.Status != storage.AuditAmber {
			t.Fatalf("expected AuditAmber when role holds explicit CREATE on public, got %q", report.Status)
		}
	})
}

func TestScanDatabasePartitionsAndFDWScrub(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{
		ID:        "srv-pg-1",
		Host:      "pg.corp.local",
		DefaultDB: "erp",
		Username:  "tejonmap_ro",
	}

	makeDBRunner := func(dbName string) *mockRunner {
		return &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_inherits") },
					rows: [][]any{
						{"public", "events", "p", "", "", int64(0), "Partitioned event log", ""},
						{"public", "events_2026", "r", "public", "events", int64(1200), "2026 partition", ""},
						{"public", "orders", "r", "", "", int64(500), "Customer orders", ""},
						{"public", "v_orders", "v", "", "", int64(0), "Orders view", "SELECT id FROM public.orders"},
						{"pg_catalog", "pg_class", "r", "", "", int64(100), "", ""},
						{"information_schema", "tables", "v", "", "", int64(0), "", ""},
						{"pg_toast_99", "pg_toast_99", "t", "", "", int64(0), "", ""},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_attribute") && strings.Contains(s, "format_type") },
					rows: [][]any{
						{"public", "orders", 1, "id", "bigint", false, true, "", "Primary key", uint32(20)},
						{"public", "orders", 2, "status", "order_status", false, false, "'pending'::order_status", "Order workflow state", uint32(16385)},
						{"public", "orders", 3, "total", "numeric(12,2)", false, false, "0", "Gross total", uint32(1700)},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "con.contype = 'c'") },
					rows: [][]any{
						{"public", "orders", "total", "chk_total_nonneg", "CHECK ((total >= (0)::numeric))"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") },
					rows: [][]any{
						{uint32(16385), "order_status", "pending"},
						{uint32(16385), "order_status", "paid"},
						{uint32(16385), "order_status", "shipped"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "con.contype = 'f'") },
					rows: [][]any{
						{"fk_orders_events", "public", "orders", "id", "public", "events", "id"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_proc") },
					rows: [][]any{
						{
							"public",
							"sync_billing",
							"function",
							"(p_id integer)",
							"Syncs billing via dblink",
							"CREATE OR REPLACE FUNCTION public.sync_billing(p_id integer) RETURNS void AS $$ SELECT * FROM dblink('host=10.0.0.9 dbname=billing password=proc_secret', 'SELECT 1') AS t(x int); $$ LANGUAGE sql;",
						},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") },
					rows: [][]any{
						{"public", "orders", "trg_orders_audit", "AFTER INSERT trigger", "CREATE TRIGGER trg_orders_audit AFTER INSERT ON public.orders FOR EACH ROW EXECUTE FUNCTION public.sync_billing()"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") },
					rows: [][]any{
						{uint32(20001), "billing_srv", "postgres_fdw", "postgres", "16", []string{"host=10.0.0.9", "port=5432", "dbname=billing", "password=fdw_pass", "client_secret=abc123"}},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_user_mappings") },
					rows: [][]any{
						{uint32(20001), "tejonmap_ro", []string{"user=remote_ro", "password=map_secret", "access_token=tok999"}},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows: [][]any{
						{uint32(10), "postgres", "LOGIN_ROLE", true, false, true, true, true, true, true},
						{uint32(16384), "tejonmap_ro", "LOGIN_ROLE", false, false, false, false, false, false, true},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
					rows: [][]any{
						{"public", "orders", "r", uint32(0), "SELECT", false},
						{"public", "orders", "r", uint32(16384), "SELECT", false},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
					rows:  [][]any{},
				},
			},
		}
	}

	sc := newWithRunner(func(_ context.Context, _ scanner.ServerConfig, dbName string) (queryRunner, error) {
		return makeDBRunner(dbName), nil
	})

	snap, err := sc.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase error: %v", err)
	}

	// Verify system schemas excluded and partitions collapsed under parent_object_id.
	objByName := make(map[string]storage.DBObjectRecord)
	for _, o := range snap.Objects {
		if o.SchemaName == "pg_catalog" || o.SchemaName == "information_schema" || strings.HasPrefix(o.SchemaName, "pg_toast") {
			t.Fatalf("system schema object should be excluded: %+v", o)
		}
		objByName[o.SchemaName+"."+o.Name] = o
	}
	parentObj, ok := objByName["public.events"]
	if !ok || parentObj.ObjectType != "partitioned_table" {
		t.Fatalf("expected public.events partitioned_table, got %+v (ok=%v)", parentObj, ok)
	}
	childObj, ok := objByName["public.events_2026"]
	if !ok || childObj.ParentObjectID != parentObj.ID {
		t.Fatalf("expected public.events_2026 ParentObjectID=%q, got %+v", parentObj.ID, childObj)
	}
	if ordersObj := objByName["public.orders"]; ordersObj.Description != "Customer orders" {
		t.Fatalf("expected pg_description on orders, got %q", ordersObj.Description)
	}

	// Verify columns, pg_description, CHECK, ENUM.
	colByName := make(map[string]storage.ColumnRecord)
	for _, c := range snap.Columns {
		colByName[c.Name] = c
	}
	if colByName["status"].Description != "Order workflow state" {
		t.Fatalf("expected column description on status, got %q", colByName["status"].Description)
	}
	if !strings.Contains(colByName["status"].CheckOrEnumValues, "pending") ||
		!strings.Contains(colByName["status"].CheckOrEnumValues, "paid") ||
		!strings.Contains(colByName["status"].CheckOrEnumValues, "shipped") {
		t.Fatalf("expected ENUM values on status column, got %q", colByName["status"].CheckOrEnumValues)
	}
	if !strings.Contains(colByName["total"].CheckOrEnumValues, "CHECK ((total >= (0)::numeric))") {
		t.Fatalf("expected CHECK constraint on total column, got %q", colByName["total"].CheckOrEnumValues)
	}

	// Verify FDW secrets scrubbed.
	if len(snap.ExternalLinks) != 1 {
		t.Fatalf("expected 1 FDW external link, got %d", len(snap.ExternalLinks))
	}
	fdw := snap.ExternalLinks[0]
	if fdw.TargetHost != "10.0.0.9" || fdw.TargetDB != "billing" {
		t.Fatalf("unexpected FDW target host/db: host=%q db=%q", fdw.TargetHost, fdw.TargetDB)
	}
	for _, secret := range []string{"fdw_pass", "abc123", "map_secret", "tok999"} {
		if strings.Contains(fdw.TargetRaw, secret) || strings.Contains(fdw.MetadataJSON, secret) {
			t.Fatalf("FDW link leaked secret %q: raw=%q meta=%q", secret, fdw.TargetRaw, fdw.MetadataJSON)
		}
	}
	if !strings.Contains(fdw.TargetRaw, "***REDACTED***") || !strings.Contains(fdw.MetadataJSON, "***REDACTED***") {
		t.Fatalf("expected ***REDACTED*** in FDW raw/meta: raw=%q meta=%q", fdw.TargetRaw, fdw.MetadataJSON)
	}

	// Verify CodeReferences have empty SourceDatabaseID and unique IDs across databases.
	if len(snap.CodeReferences) == 0 {
		t.Fatalf("expected CodeReferences extracted from routine")
	}
	for _, ref := range snap.CodeReferences {
		if ref.SourceDatabaseID != "" {
			t.Fatalf("expected empty SourceDatabaseID, got %q", ref.SourceDatabaseID)
		}
	}
	snap2, err := sc.ScanDatabase(ctx, cfg, "erp_archive")
	if err != nil {
		t.Fatalf("ScanDatabase second DB error: %v", err)
	}
	if snap.CodeReferences[0].ID == snap2.CodeReferences[0].ID {
		t.Fatalf("expected distinct CodeReferenceRecord.ID across DBs, both got %q", snap.CodeReferences[0].ID)
	}
}

func TestScanDatabasePG96UsesLegacyCatalogQueries(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{ID: "srv-96", Host: "pg96.local", Username: "ro"}
	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "server_version_num") },
				rows:  [][]any{{"9.6.24", 90624, "PostgreSQL 9.6.24", "ro"}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_inherits") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_attribute") && strings.Contains(s, "format_type") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'c'") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'f'") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_proc") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
				rows:  [][]any{},
			},
		},
	}

	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return runner, nil
	})
	if _, err := sc.ScanDatabase(ctx, cfg, "legacy_db"); err != nil {
		t.Fatalf("ScanDatabase PG 9.6 error: %v", err)
	}
	for _, q := range runner.executed {
		if strings.Contains(q, "'p'") {
			t.Fatalf("PG 9.6 ScanDatabase must not query relkind 'p': %s", q)
		}
		if strings.Contains(q, "prokind") {
			t.Fatalf("PG 9.6 ScanDatabase must not query pg_proc.prokind: %s", q)
		}
	}
}

func TestScanServerMetaAndSessionIDs(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{
		ID:        "srv-pg-meta",
		Host:      "pg.internal",
		DefaultDB: "postgres",
		Username:  "tejonmap_ro",
	}

	tick := 0
	timestamps := []time.Time{
		time.Date(2026, 12, 1, 20, 0, 0, 100, time.UTC),
		time.Date(2026, 12, 1, 20, 0, 1, 200, time.UTC),
	}

	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_database d") && strings.Contains(s, "datistemplate") },
					rows: [][]any{
						{"template0", "postgres", "en_US.UTF-8", float64(7.5), true, false, true, "UTF8"},
						{"template1", "postgres", "en_US.UTF-8", float64(7.5), true, true, true, "UTF8"},
						{"restricted", "postgres", "en_US.UTF-8", float64(10.0), false, false, true, "UTF8"},
						{"no_priv_db", "postgres", "en_US.UTF-8", float64(10.0), false, true, false, "UTF8"},
						{"erp", "postgres", "en_US.UTF-8", float64(120.5), false, true, true, "UTF8"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows: [][]any{
						{uint32(10), "postgres", "LOGIN_ROLE", true, false, true, true, true, true, true},
						{uint32(16384), "tejonmap_ro", "LOGIN_ROLE", false, false, false, false, false, false, true},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_auth_members") },
					rows: [][]any{
						{uint32(16384), uint32(10)},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") && strings.Contains(s, "pg_database") },
					rows: [][]any{
						{"erp", uint32(16384), "CONNECT", false},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_stat_activity") },
					rows: [][]any{
						{"erp", "app_svc", "app-01", "10.0.1.5", "GoService", 3},
					},
				},
			},
		}, nil
	})
	sc.now = func() time.Time {
		t := timestamps[tick]
		tick++
		return t
	}

	meta1, err := sc.ScanServerMeta(ctx, cfg)
	if err != nil {
		t.Fatalf("ScanServerMeta 1 error: %v", err)
	}
	if len(meta1.Databases) != 1 || meta1.Databases[0].Name != "erp" {
		t.Fatalf("expected only erp database after skipping templates/non-conn/no-priv, got %+v", meta1.Databases)
	}
	meta2, err := sc.ScanServerMeta(ctx, cfg)
	if err != nil {
		t.Fatalf("ScanServerMeta 2 error: %v", err)
	}
	if len(meta1.Sessions) != 1 || len(meta2.Sessions) != 1 {
		t.Fatalf("expected 1 session per scan")
	}
	if meta1.Sessions[0].ID == meta2.Sessions[0].ID {
		t.Fatalf("repeated scans produced colliding SessionSnapshotRecord.ID %q", meta1.Sessions[0].ID)
	}
}

func TestAllCatalogQueriesPassReadOnlyGuard(t *testing.T) {
	queries := allCatalogQueries()
	if len(queries) == 0 {
		t.Fatal("allCatalogQueries returned empty map")
	}
	for name, q := range queries {
		if err := scanner.ValidateReadOnlyQuery(q); err != nil {
			t.Errorf("catalog query %q failed ReadOnlyGuard: %v\nSQL:\n%s", name, err, q)
		}
	}

	spy := &mockRunner{}
	ro := wrapReadOnlyRunner(spy)

	blockedQueries := []string{
		"INSERT INTO t VALUES (1)",
		"UPDATE t SET x = 1",
		"DELETE FROM t",
		"DROP TABLE t",
		"CREATE TABLE t (id int)",
		"ALTER TABLE t ADD COLUMN c int",
		"SELECT pg_terminate_backend(123)",
		"SELECT pg_cancel_backend(123)",
		"SELECT set_config('default_transaction_read_only', 'off', false)",
		"COPY t TO '/tmp/x'",
	}
	for _, bq := range blockedQueries {
		if _, err := ro.Query(context.Background(), bq); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("Query(%q) expected ErrWriteQueryBlocked, got %v", bq, err)
		}
		if err := ro.QueryRow(context.Background(), bq).Scan(); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("QueryRow(%q) expected ErrWriteQueryBlocked, got %v", bq, err)
		}
	}
	if len(spy.executed) != 0 {
		t.Fatalf("inner runner must never be touched for blocked queries, saw %d calls", len(spy.executed))
	}
}

func TestOverloadedRoutinesUniqueCodeReferenceIDs(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{ID: "srv-overload", Host: "pg.local", Username: "ro"}

	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "server_version_num") },
				rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "ro"}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_inherits") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_attribute") && strings.Contains(s, "format_type") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'c'") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'f'") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_proc") },
				rows: [][]any{
					{
						"public",
						"fetch_order",
						"function",
						"p_id integer",
						"",
						"CREATE OR REPLACE FUNCTION public.fetch_order(p_id integer) RETURNS void AS $function$ SELECT * FROM dblink('billing_srv', 'SELECT 1') AS t(x int); $function$ LANGUAGE sql;",
					},
					{
						"public",
						"fetch_order",
						"function",
						"p_code text",
						"",
						"CREATE OR REPLACE FUNCTION public.fetch_order(p_code text) RETURNS void AS $function$ SELECT * FROM dblink('billing_srv', 'SELECT 2') AS t(x int); $function$ LANGUAGE sql;",
					},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
				rows:  [][]any{},
			},
		},
	}

	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return runner, nil
	})
	snap, err := sc.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase error: %v", err)
	}
	if len(snap.Routines) != 2 {
		t.Fatalf("expected 2 overloaded routines, got %d", len(snap.Routines))
	}
	if len(snap.CodeReferences) != 2 {
		t.Fatalf("expected 2 code references (one per overload), got %d", len(snap.CodeReferences))
	}
	if snap.CodeReferences[0].ID == snap.CodeReferences[1].ID {
		t.Fatalf("overloaded routines produced duplicate CodeReferenceRecord.ID %q", snap.CodeReferences[0].ID)
	}
}

func TestMultiGrantorACLAndMembershipDeduplication(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{ID: "srv-dedup", Host: "pg.local", DefaultDB: "erp", Username: "ro"}

	for _, q := range []struct {
		name string
		sql  string
	}{
		{"queryDatabaseACL", queryDatabaseACL},
		{"queryDBTablePermissions", queryDBTablePermissions},
		{"queryDBSchemaPermissions", queryDBSchemaPermissions},
		{"queryDBColumnPermissions", queryDBColumnPermissions},
	} {
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(q.sql)), "SELECT DISTINCT") {
			t.Fatalf("%s must use SELECT DISTINCT", q.name)
		}
	}
	if !strings.Contains(strings.ToUpper(queryRoleMemberships), "GROUP BY") {
		t.Fatalf("queryRoleMemberships must aggregate with GROUP BY")
	}

	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_database_size") },
					rows:  [][]any{{"erp", "postgres", "en_US.UTF-8", float64(10.0), false, true, true, "UTF8"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows: [][]any{
						{uint32(10), "postgres", "LOGIN_ROLE", true, false, true, true, true, true, true},
						{uint32(16384), "ro", "LOGIN_ROLE", false, false, false, false, false, false, false},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_auth_members") },
					rows: [][]any{
						{uint32(16384), uint32(10), false, true, true},
						{uint32(16384), uint32(10), false, true, true}, // duplicate from second grantor in PG 16+
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode") && strings.Contains(s, "pg_database") },
					rows: [][]any{
						{"erp", uint32(16384), "CONNECT", false},
						{"erp", uint32(16384), "CONNECT", false}, // duplicate from second grantor
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_stat_activity") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_inherits") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_attribute") && strings.Contains(s, "format_type") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "con.contype = 'c'") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "con.contype = 'f'") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_proc") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
					rows: [][]any{
						{"public", "orders", "r", uint32(16384), "SELECT", false},
						{"public", "orders", "r", uint32(16384), "SELECT", false}, // duplicate from second grantor
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
					rows:  [][]any{},
				},
			},
		}, nil
	})

	meta, err := sc.ScanServerMeta(ctx, cfg)
	if err != nil {
		t.Fatalf("ScanServerMeta error: %v", err)
	}
	if len(meta.Memberships) != 1 {
		t.Fatalf("expected 1 deduplicated server membership, got %d", len(meta.Memberships))
	}
	if len(meta.Permissions) != 1 {
		t.Fatalf("expected 1 deduplicated database ACL permission, got %d", len(meta.Permissions))
	}

	snap, err := sc.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase error: %v", err)
	}
	if len(snap.Permissions) != 1 {
		t.Fatalf("expected 1 deduplicated table ACL permission, got %d", len(snap.Permissions))
	}
}

func TestOrphanColumnFKAndFDWUserMappingErr(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{ID: "srv-pg-orphan", Host: "pg.local", Username: "ro"}

	umRows := &mockRows{
		data: [][]any{
			{uint32(20001), "ro", []string{"user=ro"}},
		},
		err: errors.New("um stream failure"),
	}
	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "server_version_num") },
				rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "ro"}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_inherits") },
				rows: [][]any{
					{"public", "orders", "r", "", "", int64(10), "", ""},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_attribute") && strings.Contains(s, "format_type") },
				rows: [][]any{
					{"public", "orders", 1, "id", "bigint", false, true, "", "", uint32(20)},
					{"public", "missing_tbl", 1, "ghost_col", "text", true, false, "", "", uint32(25)},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'c'") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "con.contype = 'f'") },
				rows: [][]any{
					{"fk_orphan", "public", "orders", "cust_id", "public", "missing_target", "id"},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_proc") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") },
				rows: [][]any{
					{uint32(20001), "billing_srv", "postgres_fdw", "postgres", "16", []string{"host=10.0.0.9"}},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
				rows:  [][]any{},
			},
		},
	}

	// Custom wrapper to return umRows for pg_user_mappings.
	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &umErrRunner{inner: runner, umRows: umRows}, nil
	})
	snap, err := sc.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase error: %v", err)
	}
	if len(snap.Columns) != 1 {
		t.Fatalf("expected orphan column skipped leaving 1 column, got %d", len(snap.Columns))
	}
	if len(snap.ForeignKeys) != 0 {
		t.Fatalf("expected orphan FK skipped leaving 0 FKs, got %d", len(snap.ForeignKeys))
	}
	joined := strings.Join(snap.Warnings, "\n")
	if !strings.Contains(joined, "ghost_col") || !strings.Contains(joined, "fk_orphan") || !strings.Contains(joined, "um stream failure") {
		t.Fatalf("expected warnings for orphan column, orphan FK, and umRows.Err(), got: %v", snap.Warnings)
	}
}

func TestPGHardcodedROScriptCrossDialectAndFailedFlags(t *testing.T) {
	sc := New()
	script := sc.GenerateReadOnlyScript(scanner.ServerConfig{
		Host:      "pg.local",
		DefaultDB: "erp",
		Username:  "erp_app",
	}, scanner.AuditReport{
		EngineVersion:      "16.2",
		EngineMajorVersion: 16,
	})
	if !strings.Contains(script, `"tejonmap_ro"`) {
		t.Fatalf("expected hardcoded tejonmap_ro in PG RO script:\n%s", script)
	}
	if strings.Contains(script, "erp_app") {
		t.Fatalf("PG RO script must NEVER reference connected audited account erp_app:\n%s", script)
	}
	if !strings.Contains(strings.ToLower(script), "not altered") {
		t.Fatalf("PG RO script must explain audited account is not altered:\n%s", script)
	}

	// pgxRunner & readOnlyRunner must reject PG bracket array smuggling.
	pgxDirect := &pgxRunner{}
	if _, err := pgxDirect.Query(context.Background(), "SELECT a[1]; DELETE FROM t; SELECT a[2]"); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
		t.Fatalf("pgxRunner.Query expected ErrWriteQueryBlocked, got %v", err)
	}
	if err := pgxDirect.QueryRow(context.Background(), "SELECT a[1]; DELETE FROM t; SELECT a[2]").Scan(); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
		t.Fatalf("pgxRunner.QueryRow expected ErrWriteQueryBlocked, got %v", err)
	}

	// Optional failures set *Failed flags; cancelled context returns ctx.Err() immediately.
	t.Run("optional_failures_set_failed_flags", func(t *testing.T) {
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_database d") },
					rows: [][]any{
						{"erp", "postgres", "en_US.UTF-8", float64(10.0), false, true, true, "UTF8"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					err:   errors.New("permission denied"),
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_stat_activity") },
					err:   errors.New("permission denied"),
				},
			},
		}
		scMock := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})
		meta, err := scMock.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "pg.local", Username: "ro"})
		if err != nil {
			t.Fatalf("ScanServerMeta failed unexpectedly: %v", err)
		}
		if !meta.PrincipalsFailed || !meta.PermissionsFailed || !meta.SessionsFailed {
			t.Fatalf("expected PrincipalsFailed, PermissionsFailed, SessionsFailed to be true, got %+v", meta)
		}
	})

	t.Run("cancelled_context_returns_error_immediately", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		runner := &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_database d") },
					rows: [][]any{
						{"erp", "postgres", "en_US.UTF-8", float64(10.0), false, true, true, "UTF8"},
					},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					err:   errors.New("cancelled"),
				},
			},
		}
		scMock := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
			return runner, nil
		})
		_, err := scMock.ScanServerMeta(ctx, scanner.ServerConfig{ID: "srv-1", Host: "pg.local", Username: "ro"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}

type umErrRunner struct {
	inner  *mockRunner
	umRows pgxRows
}

func (u *umErrRunner) Query(ctx context.Context, sql string, args ...any) (pgxRows, error) {
	if strings.Contains(sql, "pg_catalog.pg_user_mappings") {
		return u.umRows, nil
	}
	return u.inner.Query(ctx, sql, args...)
}

func (u *umErrRunner) QueryRow(ctx context.Context, sql string, args ...any) pgxRow {
	return u.inner.QueryRow(ctx, sql, args...)
}

func (u *umErrRunner) Close() { u.inner.Close() }

func containsSubstring(items []string, needle string) bool {
	for _, s := range items {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

type mockAdHocRows struct {
	cols     []string
	colTypes []string
	data     [][]any
	idx      int
}

func (r *mockAdHocRows) Columns() []string     { return r.cols }
func (r *mockAdHocRows) ColumnTypes() []string { return r.colTypes }
func (r *mockAdHocRows) Next() bool            { r.idx++; return r.idx <= len(r.data) }
func (r *mockAdHocRows) Values() ([]any, error) { return r.data[r.idx-1], nil }
func (r *mockAdHocRows) Err() error            { return nil }
func (r *mockAdHocRows) Close()                {}

func TestExecuteReadOnlyQueryFirewallAndRowCap(t *testing.T) {
	s := New()
	openerCalled := false
	for _, badSQL := range []string{
		"UPDATE users SET active = false",
		"COPY users TO '/tmp/out.csv'",
		"SELECT 1; DELETE FROM users",
	} {
		if _, err := s.executeReadOnlyQueryWithOpener(
			context.Background(),
			scanner.ServerConfig{DefaultDB: "erp"},
			"erp",
			badSQL,
			10,
			func(context.Context, scanner.ServerConfig, string, string) (adHocRows, func(), error) {
				openerCalled = true
				return nil, func() {}, nil
			},
		); err == nil {
			t.Fatalf("expected RO firewall to block %q", badSQL)
		}
	}
	if openerCalled {
		t.Fatal("expected opener not to run on blocked SQL")
	}

	closed := false
	var openerCtx context.Context
	var ctxCancelledBeforeCleanup bool
	res, err := s.executeReadOnlyQueryWithOpener(
		context.Background(),
		scanner.ServerConfig{DefaultDB: "postgres"},
		"erp",
		"SELECT id, code FROM public.tickets",
		2,
		func(ctx context.Context, _ scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error) {
			openerCtx = ctx
			if dbName != "erp" || !strings.Contains(sqlText, "FROM public.tickets") {
				t.Fatalf("unexpected db/sql passed to opener: %q / %q", dbName, sqlText)
			}
			return &mockAdHocRows{
				cols:     []string{"id", "code"},
				colTypes: []string{"integer", "character varying(20)"},
				data: [][]any{
					{1, "T-1"},
					{2, []byte("T-2")},
					{3, "T-3"},
				},
			}, func() {
				ctxCancelledBeforeCleanup = errors.Is(openerCtx.Err(), context.Canceled)
				closed = true
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("executeReadOnlyQueryWithOpener failed: %v", err)
	}
	if !closed || !ctxCancelledBeforeCleanup || res.RowCount != 2 || !res.Truncated || res.MaxRows != 2 || res.Database != "erp" {
		t.Fatalf("unexpected bounded result: closed=%v ctxCancelledBeforeCleanup=%v res=%+v", closed, ctxCancelledBeforeCleanup, res)
	}
	if !reflect.DeepEqual(res.ColumnTypes, []string{"integer", "character varying(20)"}) {
		t.Fatalf("expected ColumnTypes preserved, got %v", res.ColumnTypes)
	}
	if res.Rows[1][1] != "T-2" {
		t.Fatalf("expected byte slice normalized to 'T-2', got %#v", res.Rows[1][1])
	}
}

func TestStreamReadOnlyQueryBlocksWritesAndStreamsAllRows(t *testing.T) {
	s := New()
	openerCalled := false
	if _, _, err := s.streamReadOnlyQueryWithOpener(
		context.Background(),
		scanner.ServerConfig{DefaultDB: "erp"},
		"erp",
		"UPDATE tickets SET status = 'X'",
		nil,
		nil,
		func(context.Context, scanner.ServerConfig, string, string) (adHocRows, func(), error) {
			openerCalled = true
			return nil, func() {}, nil
		},
	); err == nil || openerCalled {
		t.Fatalf("expected RO firewall to reject UPDATE before opener, called=%v err=%v", openerCalled, err)
	}

	connCfg, err := buildStreamConnConfig(scanner.ServerConfig{
		Host:     "pg.local",
		Port:     5432,
		Username: "tejonmap_ro",
		TLSMode:  storage.TLSDisable,
	}, "erp", scanner.DefaultStreamExportTimeout)
	if err != nil {
		t.Fatalf("buildStreamConnConfig failed: %v", err)
	}
	if connCfg.RuntimeParams["default_transaction_read_only"] != "on" || connCfg.RuntimeParams["statement_timeout"] != "300000" {
		t.Fatalf("unexpected stream runtime params: %+v", connCfg.RuntimeParams)
	}

	data := make([][]any, 650)
	for i := range data {
		data[i] = []any{i + 1, "code"}
	}
	var streamed int64
	closed := false
	dbUsed, rowCount, err := s.streamReadOnlyQueryWithOpener(
		context.Background(),
		scanner.ServerConfig{DefaultDB: "postgres"},
		"erp",
		"SELECT id, code FROM public.tickets",
		func(cols []string) error {
			if len(cols) != 2 {
				t.Fatalf("unexpected cols %v", cols)
			}
			return nil
		},
		func(row []any) error {
			streamed++
			return nil
		},
		func(context.Context, scanner.ServerConfig, string, string) (adHocRows, func(), error) {
			return &mockAdHocRows{cols: []string{"id", "code"}, data: data}, func() { closed = true }, nil
		},
	)
	if err != nil {
		t.Fatalf("streamReadOnlyQueryWithOpener failed: %v", err)
	}
	if !closed || dbUsed != "erp" || rowCount != 650 || streamed != 650 {
		t.Fatalf("expected 650 streamed rows, closed=%v db=%q rowCount=%d streamed=%d", closed, dbUsed, rowCount, streamed)
	}
}

type fakePGReadOnlyConn struct {
	gotTxOpts  pgx.TxOptions
	rolledBack bool
	connClosed bool
	rowsClosed bool
	queryErr   error
}

type fakePGReadOnlyTx struct {
	pgx.Tx
	conn *fakePGReadOnlyConn
}

type fakePGReadOnlyRows struct {
	pgx.Rows
	conn *fakePGReadOnlyConn
}

func (r *fakePGReadOnlyRows) Close() { r.conn.rowsClosed = true }

func (f *fakePGReadOnlyConn) BeginTx(_ context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	f.gotTxOpts = txOptions
	return &fakePGReadOnlyTx{conn: f}, nil
}

func (f *fakePGReadOnlyConn) Close(context.Context) error {
	f.connClosed = true
	return nil
}

func (t *fakePGReadOnlyTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if t.conn.queryErr != nil {
		return nil, t.conn.queryErr
	}
	return &fakePGReadOnlyRows{conn: t.conn}, nil
}

func (t *fakePGReadOnlyTx) Rollback(context.Context) error {
	t.conn.rolledBack = true
	return nil
}

func TestPGOpenQueryInReadOnlyTxEnforcesReadOnlyAndRollback(t *testing.T) {
	conn := &fakePGReadOnlyConn{}
	rows, cleanup, err := openPGReadOnlyTxQuery(context.Background(), conn, "SELECT 1")
	if err != nil {
		t.Fatalf("openPGReadOnlyTxQuery: %v", err)
	}
	if rows == nil {
		t.Fatal("expected rows wrapper")
	}
	if conn.gotTxOpts.AccessMode != pgx.ReadOnly {
		t.Fatalf("expected pgx.ReadOnly access mode, got %q", conn.gotTxOpts.AccessMode)
	}
	cleanup()
	if !conn.rowsClosed || !conn.rolledBack || !conn.connClosed {
		t.Fatalf("expected cleanup to close rows, rollback tx, and close conn: %+v", conn)
	}

	errConn := &fakePGReadOnlyConn{queryErr: errors.New("syntax err")}
	if _, _, err := openPGReadOnlyTxQuery(context.Background(), errConn, "SELECT broken"); err == nil {
		t.Fatal("expected query error")
	}
	if !errConn.rolledBack || !errConn.connClosed {
		t.Fatalf("expected rollback and close on query error: %+v", errConn)
	}

	numCell := scanner.NormalizeQueryCell(pgtype.Numeric{Int: big.NewInt(12345), Exp: -2, Valid: true})
	if numCell != "123.45" {
		t.Fatalf("expected pgtype.Numeric normalized to '123.45', got %#v", numCell)
	}
	ivCell := scanner.NormalizeQueryCell(pgtype.Interval{Microseconds: 3661_000_000, Valid: true})
	if ivStr, ok := ivCell.(string); !ok || ivStr == "" || strings.Contains(ivStr, "{") {
		t.Fatalf("expected pgtype.Interval serialized cleanly (not struct dump), got %#v", ivCell)
	}
}

func TestPGROScriptSanitizationCaseSensitiveMapsAndAuditedAt(t *testing.T) {
	if objectMapKey("public", "Orders") == objectMapKey("public", "orders") {
		t.Fatalf("expected PG objectMapKey to be case-sensitive for Orders vs orders")
	}
	if columnMapKey("public", "Orders", "Id") == columnMapKey("public", "orders", "Id") {
		t.Fatalf("expected PG columnMapKey to be case-sensitive")
	}

	sc := New()
	script := sc.GenerateReadOnlyScript(
		scanner.ServerConfig{DefaultDB: "erp"},
		scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.2\nDROP DATABASE erp;",
			Issues: []scanner.AuditIssue{
				{Code: "EXCESSIVE", Severity: "amber", Message: "Msg\r\nCREATE ROLE evil;", Detail: "Det"},
			},
		},
	)
	for _, line := range strings.Split(script, "\n") {
		if !strings.HasPrefix(line, "--") && (strings.Contains(line, "DROP DATABASE") || strings.Contains(line, "CREATE ROLE evil")) {
			t.Fatalf("newline in comment data injected SQL line %q in:\n%s", line, script)
		}
	}

	runner := &mockRunner{
		expectations: []queryExpectation{
			{match: func(s string) bool { return strings.Contains(s, "server_version_num") }, rows: [][]any{{"16.2", 160002, "PostgreSQL 16.2", "tejonmap_ro"}}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") }, rows: [][]any{{false, false, false, false, false, true}}},
			{match: func(s string) bool { return strings.Contains(s, "has_database_privilege") }, rows: [][]any{{false, true}}},
			{match: func(s string) bool { return strings.Contains(s, "aclexplode") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "has_table_privilege") }, rows: [][]any{{false, false, false, false}}},
		},
	}
	auditedSc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) { return runner, nil })
	rep, err := auditedSc.TestAndAudit(context.Background(), scanner.ServerConfig{DefaultDB: "postgres"})
	if err != nil {
		t.Fatalf("TestAndAudit failed: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, rep.AuditedAt); err != nil {
		t.Fatalf("expected RFC3339 AuditedAt in PG TestAndAudit, got %q (%v)", rep.AuditedAt, err)
	}

	// Check constraint query error sets ConstraintsFailed without failing the database scan.
	scanRunner := &mockRunner{
		expectations: []queryExpectation{
			{match: func(s string) bool { return strings.Contains(s, "server_version_num") }, rows: [][]any{{"16.2", 160002, "PostgreSQL 16.2", "tejonmap_ro"}}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_class c") && strings.Contains(s, "reltuples") }, rows: [][]any{{"public", "orders", "r", "", "", int64(10), "", ""}}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_attribute a") }, rows: [][]any{{"public", "orders", 1, "status", "text", false, false, "", "", uint32(25)}}},
			{match: func(s string) bool { return strings.Contains(s, "contype = 'c'") }, err: errors.New("permission denied")},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "contype = 'f'") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_proc p") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_trigger tg") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_foreign_server") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_roles r") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_auth_members") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "schema_name") && strings.Contains(s, "has_schema_privilege") }, rows: [][]any{}},
		},
	}
	scScan := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) { return scanRunner, nil })
	snap, err := scScan.ScanDatabase(context.Background(), scanner.ServerConfig{DefaultDB: "postgres"}, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase failed: %v", err)
	}
	if !snap.ConstraintsFailed {
		t.Fatalf("expected ConstraintsFailed=true when CHECK query failed, got %+v", snap)
	}
}

func TestFormatPGFieldType(t *testing.T) {
	tm := pgtype.NewMap()
	cases := []struct {
		name string
		fd   pgconn.FieldDescription
		want string
	}{
		{name: "zero oid", fd: pgconn.FieldDescription{DataTypeOID: 0}, want: ""},
		{name: "int2", fd: pgconn.FieldDescription{DataTypeOID: pgtype.Int2OID, TypeModifier: -1}, want: "smallint"},
		{name: "int4", fd: pgconn.FieldDescription{DataTypeOID: pgtype.Int4OID, TypeModifier: -1}, want: "integer"},
		{name: "int8", fd: pgconn.FieldDescription{DataTypeOID: pgtype.Int8OID, TypeModifier: -1}, want: "bigint"},
		{name: "float4", fd: pgconn.FieldDescription{DataTypeOID: pgtype.Float4OID, TypeModifier: -1}, want: "real"},
		{name: "float8", fd: pgconn.FieldDescription{DataTypeOID: pgtype.Float8OID, TypeModifier: -1}, want: "double precision"},
		{name: "bool", fd: pgconn.FieldDescription{DataTypeOID: pgtype.BoolOID, TypeModifier: -1}, want: "boolean"},
		{name: "varchar(50)", fd: pgconn.FieldDescription{DataTypeOID: pgtype.VarcharOID, TypeModifier: 54}, want: "varchar(50)"},
		{name: "bpchar(3)", fd: pgconn.FieldDescription{DataTypeOID: pgtype.BPCharOID, TypeModifier: 7}, want: "char(3)"},
		{name: "numeric(12,2)", fd: pgconn.FieldDescription{DataTypeOID: pgtype.NumericOID, TypeModifier: ((12 << 16) | 2) + 4}, want: "numeric(12,2)"},
		{name: "timestamptz(3)", fd: pgconn.FieldDescription{DataTypeOID: pgtype.TimestamptzOID, TypeModifier: 3}, want: "timestamptz(3)"},
		{name: "_text", fd: pgconn.FieldDescription{DataTypeOID: pgtype.TextArrayOID, TypeModifier: -1}, want: "text[]"},
		{name: "jsonb", fd: pgconn.FieldDescription{DataTypeOID: pgtype.JSONBOID, TypeModifier: -1}, want: "jsonb"},
		{name: "uuid", fd: pgconn.FieldDescription{DataTypeOID: pgtype.UUIDOID, TypeModifier: -1}, want: "uuid"},
		{name: "unknown oid", fd: pgconn.FieldDescription{DataTypeOID: 999999, TypeModifier: -1}, want: "oid:999999"},
	}
	for _, tc := range cases {
		if got := formatPGFieldType(tc.fd, tm); got != tc.want {
			t.Errorf("%s: formatPGFieldType(%+v) = %q, want %q", tc.name, tc.fd, got, tc.want)
		}
	}
	if got := formatPGFieldType(pgconn.FieldDescription{DataTypeOID: pgtype.Int4OID, TypeModifier: -1}, nil); got != "integer" {
		t.Fatalf("nil TypeMap should fall back to default map, got %q", got)
	}
}

func TestScanDatabaseRoutinePermissionsAndGracefulSkip(t *testing.T) {
	ctx := context.Background()
	cfg := scanner.ServerConfig{ID: "srv-pg-rt", Host: "10.0.0.2", Port: 5432, DefaultDB: "erp"}

	baseExpectations := func(proaclExp queryExpectation) []queryExpectation {
		return []queryExpectation{
			{match: func(s string) bool { return strings.Contains(s, "server_version_num") }, rows: [][]any{{"16.2", 160002, "PostgreSQL 16.2", "tejonmap_ro"}}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_class c") && strings.Contains(s, "reltuples") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_attribute a") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "contype = 'c'") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_enum") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "contype = 'f'") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_get_functiondef") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_trigger") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_foreign_server") }, rows: [][]any{}},
			{match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") }, rows: [][]any{
				{uint32(16384), "svc_billing", "LOGIN_ROLE", false, false, false, false, false, false, true},
			}},
			{match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") }, rows: [][]any{
				{"public", "invoices", "r", uint32(16384), "SELECT", false},
			}},
			proaclExp,
			{match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(n.nspacl") }, rows: [][]any{
				{"public", uint32(16384), "USAGE", false},
			}},
			{match: func(s string) bool { return strings.Contains(s, "aclexplode(att.attacl)") }, rows: [][]any{
				{"public", "invoices", "total", uint32(16384), "SELECT", false},
			}},
		}
	}

	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &mockRunner{
			expectations: baseExpectations(queryExpectation{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
				rows: [][]any{
					{"public", "sp_close_invoice", uint32(16384), "EXECUTE", false},
					{"public", "fn_calc_tax", uint32(0), "EXECUTE", true},
					{"pg_catalog", "pg_sleep", uint32(0), "EXECUTE", false}, // system schema excluded
				},
			}),
		}, nil
	})
	snap, err := sc.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase routine ACL error: %v", err)
	}
	var routinePerms []storage.PermissionRecord
	for _, p := range snap.Permissions {
		if p.ScopeType == "ROUTINE" {
			routinePerms = append(routinePerms, p)
		}
	}
	if len(routinePerms) != 2 {
		t.Fatalf("expected 2 non-system routine permissions, got %+v", routinePerms)
	}

	// Verify graceful warning when pg_proc ACL query fails without losing table permissions.
	scWarn := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &mockRunner{
			expectations: baseExpectations(queryExpectation{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
				err:   errors.New("permission denied for table pg_proc"),
			}),
		}, nil
	})
	snapWarn, err := scWarn.ScanDatabase(ctx, cfg, "erp")
	if err != nil {
		t.Fatalf("ScanDatabase should degrade gracefully on proacl denial: %v", err)
	}
	if len(snapWarn.Permissions) < 1 || snapWarn.Permissions[0].ObjectName != "public.invoices" || !snapWarn.SecurityFailed {
		t.Fatalf("expected table permission preserved and SecurityFailed=true, got failed=%v perms=%+v", snapWarn.SecurityFailed, snapWarn.Permissions)
	}
	foundWarn := false
	for _, w := range snapWarn.Warnings {
		if strings.Contains(w, "routine permissions") {
			foundWarn = true
			break
		}
	}
	if !foundWarn {
		t.Fatalf("expected routine permissions skip warning, got %+v", snapWarn.Warnings)
	}
}

func TestLowImpactDefaultsAndSingleSessionAuditScan(t *testing.T) {
	if maxPoolConns != 1 {
		t.Fatalf("expected maxPoolConns=1 for minimal DB impact, got %d", maxPoolConns)
	}

	ctx := context.Background()

	// 1. LowImpact ListDatabases uses queryDatabasesLowImpact (no pg_database_size).
	var sawDBSize bool
	scList := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool {
						if strings.Contains(s, "pg_database_size") {
							sawDBSize = true
						}
						return strings.Contains(s, "FROM pg_catalog.pg_database")
					},
					rows: [][]any{{"erp", "pg", "en_US.UTF-8", float64(0), false, true, true, "UTF8"}},
				},
			},
		}, nil
	})
	dbs, err := scList.ListDatabases(ctx, scanner.ServerConfig{Host: "10.0.0.2", Username: "ro", LowImpact: true})
	if err != nil || len(dbs) != 1 || sawDBSize {
		t.Fatalf("expected low-impact DB list without pg_database_size, dbs=%+v sawDBSize=%v err=%v", dbs, sawDBSize, err)
	}

	// 2. Single-session AuditAndScanDatabase skips heavy catalog queries when fingerprint matches.
	openCount := 0
	scSingle := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		openCount++
		return &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"15.4", 150004, "PostgreSQL 15.4", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_namespace") },
					rows:  [][]any{{"public", false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "max_obj_xmin") },
					rows:  [][]any{{int64(12), int64(16500), int64(80), int64(9001), int64(5), int64(9002), int64(3), int64(10), int64(9003), int64(2), int64(9004), int64(1), int64(20), int64(9005), int64(4), int64(30)}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows:  [][]any{{uint32(16384), "tejonmap_ro", "LOGIN_ROLE", false, false, false, false, false, false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(n.nspacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(att.attacl)") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_total_relation_size") },
					rows:  [][]any{{"public", "orders", 1.5, 0.5, 0.0, 2.0}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_stats") },
					rows:  [][]any{{"public", "orders", "code", 8}},
				},
			},
		}, nil
	})
	rep, snap, err := scSingle.AuditAndScanDatabase(ctx, scanner.ServerConfig{ID: "pg-1", Host: "10.0.0.2", Username: "tejonmap_ro"}, "erp", scanner.ScanDatabaseOptions{
		SkipIfUnchanged:     true,
		PreviousFingerprint: "pgv2:12:16500:80:9001:5:9002:3:10:9003:2:9004:1:20:9005:4:30",
	})
	if err != nil {
		t.Fatalf("AuditAndScanDatabase unchanged: %v", err)
	}
	if openCount != 1 {
		t.Fatalf("expected exactly 1 runner open, got %d", openCount)
	}
	if rep.Status != storage.AuditGreen || !snap.Unchanged || snap.SchemaFingerprint != "pgv2:12:16500:80:9001:5:9002:3:10:9003:2:9004:1:20:9005:4:30" {
		t.Fatalf("unexpected unchanged PG result: status=%q snap=%+v", rep.Status, snap)
	}
	if snap.DatabaseSizeMB != 2 || snap.DatabaseStorage == nil || snap.DatabaseStorage.DataMB != 1.5 || len(snap.ObjectStorageUpdates) != 1 || snap.ObjectStorageUpdates[0].Storage.ColumnAvgWidth["code"] != 8 {
		t.Fatalf("expected unchanged PG scan to refresh sizing, got size=%v storage=%+v updates=%+v", snap.DatabaseSizeMB, snap.DatabaseStorage, snap.ObjectStorageUpdates)
	}
}

type closeIdleTrackingRunner struct {
	*mockRunner
	closeIdleCalls int
}

func (r *closeIdleTrackingRunner) CloseIdle() {
	r.closeIdleCalls++
}

func TestBuildConnConfigDefaultTimeoutAndPauseClosesIdleRunner(t *testing.T) {
	cc, err := BuildConnConfig(scanner.ServerConfig{
		Host:      "pg-timeout.corp.local",
		DefaultDB: "erp",
		Username:  "tejonmap_ro",
		Password:  "secret",
		TLSMode:   storage.TLSDisable,
	}, "")
	if err != nil {
		t.Fatalf("BuildConnConfig: %v", err)
	}
	if cc.ConnectTimeout != defaultQueryTimeout {
		t.Fatalf("expected default ConnectTimeout=%v, got %v", defaultQueryTimeout, cc.ConnectTimeout)
	}
	if _, hasIdleTx := cc.RuntimeParams["idle_in_transaction_session_timeout"]; hasIdleTx {
		t.Fatal("must not set PG 9.6+ idle_in_transaction_session_timeout in startup RuntimeParams for PG 9.5 compatibility")
	}

	tracker := &closeIdleTrackingRunner{
		mockRunner: &mockRunner{
			expectations: []queryExpectation{
				{
					match: func(s string) bool { return strings.Contains(s, "server_version_num") },
					rows:  [][]any{{"15.4", 150004, "PostgreSQL 15.4", "tejonmap_ro"}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
					rows:  [][]any{{false, true}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_namespace") },
					rows:  [][]any{{"public", false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
					rows:  [][]any{{false, false, false, false}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "max_obj_xmin") },
					rows:  [][]any{{int64(12), int64(16500), int64(80), int64(9001), int64(5), int64(9002), int64(3), int64(10), int64(9003), int64(2), int64(9004), int64(1), int64(20), int64(9005), int64(4), int64(30)}},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(p.proacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(COALESCE(n.nspacl") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "aclexplode(att.attacl)") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_total_relation_size") },
					rows:  [][]any{},
				},
				{
					match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_stats") },
					rows:  [][]any{},
				},
			},
		},
	}
	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return tracker, nil
	})
	var callsAtPause int
	_, snap, err := sc.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{ID: "pg-1", Host: "10.0.0.2", Username: "tejonmap_ro"}, "erp", scanner.ScanDatabaseOptions{
		SkipIfUnchanged:     true,
		PreviousFingerprint: "pgv2:12:16500:80:9001:5:9002:3:10:9003:2:9004:1:20:9005:4:30",
		WaitIfPausedWithHook: func(ctx context.Context, onPaused func()) error {
			if onPaused != nil {
				onPaused()
			}
			callsAtPause = tracker.closeIdleCalls
			return nil
		},
	})
	if err != nil {
		t.Fatalf("AuditAndScanDatabase: %v", err)
	}
	if callsAtPause != 1 {
		t.Fatalf("expected CloseIdle to be invoked once when paused, got %d", callsAtPause)
	}
	if !snap.Unchanged {
		t.Fatalf("expected unchanged snapshot, got %+v", snap)
	}
}

func TestAuditFlagsPrivilegedPredefinedRoles(t *testing.T) {
	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "AS privileged_roles") },
				rows:  [][]any{{"pg_signal_backend,pg_write_all_data"}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "server_version_num") },
				rows:  [][]any{{"16.2", 160002, "PostgreSQL 16.2", "ops_role"}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_roles") },
				rows:  [][]any{{false, false, false, false, false, true}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "has_database_privilege") },
				rows:  [][]any{{false, true}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "has_table_privilege") },
				rows:  [][]any{{false, false, false, false}},
			},
		},
	}
	sc := newWithRunner(func(context.Context, scanner.ServerConfig, string) (queryRunner, error) {
		return runner, nil
	})

	report, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{
		Host: "pg16", DefaultDB: "app", AuthMode: storage.AuthSQL, Username: "ops_role",
	})
	if err != nil {
		t.Fatalf("TestAndAudit error: %v", err)
	}
	if report.Status != storage.AuditAmber {
		t.Fatalf("expected amber for privileged predefined roles, got %q (issues=%+v)", report.Status, report.Issues)
	}
	for _, role := range []string{"pg_signal_backend", "pg_write_all_data"} {
		seen := false
		for _, issue := range report.Issues {
			if issue.Code == "EXCESSIVE_SERVER_ROLE" && strings.Contains(issue.Message, role) {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("expected EXCESSIVE_SERVER_ROLE issue for %s, got %+v", role, report.Issues)
		}
	}
}

type exhaustedPGRows struct{ fakePGReadOnlyRows }

func (r *exhaustedPGRows) Next() bool { return false }

func TestTxRowsFreeConnectionWhenExhausted(t *testing.T) {
	conn := &fakePGReadOnlyConn{}
	pool := &pgxRunner{sem: make(chan struct{}, 1)}
	pool.sem <- struct{}{}
	rows := &txRows{pool: pool, tx: &fakePGReadOnlyTx{conn: conn}, rows: &exhaustedPGRows{fakePGReadOnlyRows{conn: conn}}}

	if rows.Next() {
		t.Fatal("expected no rows")
	}
	if len(pool.sem) != 0 || !conn.rolledBack || !conn.rowsClosed {
		t.Fatalf("exhausted rows must release the single connection (sem=%d rolledBack=%v rowsClosed=%v)", len(pool.sem), conn.rolledBack, conn.rowsClosed)
	}
	rows.Close() // deferred Close after exhaustion must stay a no-op
}

func TestPostgresSequencePermissionsIncludedF6(t *testing.T) {
	if !strings.Contains(queryDBTablePermissions, "c.relkind NOT IN ('i', 'I', 't', 'c')") || strings.Contains(queryDBTablePermissions, "NOT IN ('S'") {
		t.Fatalf("F6 regression: queryDBTablePermissions must include relkind 'S' (sequences):\n%s", queryDBTablePermissions)
	}
	if got := mapPGObjectType("S"); got != "sequence" {
		t.Fatalf("F6: mapPGObjectType(\"S\") = %q, want \"sequence\"", got)
	}

	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_roles") },
				rows:  [][]any{{uint32(101), "app_ro", "LOGIN", false, false, false, false, false, false, true}},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "aclexplode(\n\tCOALESCE(\n\t\tc.relacl") },
				rows: [][]any{
					{"public", "orders_id_seq", "S", uint32(101), "USAGE", false},
					{"public", "orders_id_seq", "S", uint32(101), "UPDATE", false},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_proc") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_namespace") && strings.Contains(s, "aclexplode") },
				rows:  [][]any{},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "FROM pg_catalog.pg_attribute") && strings.Contains(s, "attacl") },
				rows:  [][]any{},
			},
		},
	}

	sc := New()
	var snap scanner.DatabaseSnapshot
	if err := sc.scanDBSecurity(context.Background(), runner, "srv-pg", "srv-pg", "erp", &snap); err != nil {
		t.Fatalf("scanDBSecurity: %v", err)
	}
	gotPerms := map[string]string{}
	for _, p := range snap.Permissions {
		if p.ObjectName == "public.orders_id_seq" {
			gotPerms[p.PermissionName] = p.ScopeType
		}
	}
	if gotPerms["USAGE"] != "SEQUENCE" || gotPerms["UPDATE"] != "SEQUENCE" {
		t.Fatalf("F6 expected USAGE and UPDATE with ScopeType=SEQUENCE on public.orders_id_seq, got %+v (all=%+v)", gotPerms, snap.Permissions)
	}
}

func TestPostgresStorageSizingPartitionRollupAndAvgWidth(t *testing.T) {
	if !strings.Contains(queryDBObjectSizes, "reltoastrelid") {
		t.Fatalf("expected queryDBObjectSizes to use reltoastrelid for true TOAST sizing")
	}
	if !strings.Contains(queryDBColumnAvgWidths, "null_frac") {
		t.Fatalf("expected queryDBColumnAvgWidths to weight by (1 - null_frac)")
	}
	runner := &mockRunner{
		expectations: []queryExpectation{
			{
				match: func(s string) bool { return strings.Contains(s, "pg_total_relation_size") },
				rows: [][]any{
					{"public", "orders_2026_01", 40.0, 10.0, 0.0, 50.0},
					{"public", "orders_2025", 20.0, 5.0, 2.0, 27.0},
					{"public", "docs", 8.0, 1.0, 12.0, 21.0},
				},
			},
			{
				match: func(s string) bool { return strings.Contains(s, "pg_catalog.pg_stats") },
				rows: [][]any{
					{"public", "docs", "body", 512},
				},
			},
		},
	}
	snap := scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "gp", SchemaName: "public", Name: "orders", ObjectType: "partitioned_table", ContentHash: "h-parent"},
			{ID: "p2026", SchemaName: "public", Name: "orders_2026", ObjectType: "partitioned_table", ParentObjectID: "gp", ContentHash: "h-2026"},
			{ID: "p2026_01", SchemaName: "public", Name: "orders_2026_01", ObjectType: "partition", ParentObjectID: "p2026", ContentHash: "h-2026-01"},
			{ID: "p2025", SchemaName: "public", Name: "orders_2025", ObjectType: "partition", ParentObjectID: "gp", ContentHash: "h-2025"},
			{ID: "docs", SchemaName: "public", Name: "docs", ObjectType: "table", ContentHash: "h-docs"},
		},
	}
	sc := New()
	if err := sc.scanDBStorageSizing(context.Background(), runner, "2026-12-21T18:00:00Z", &snap); err != nil {
		t.Fatalf("scanDBStorageSizing: %v", err)
	}
	if snap.Objects[0].ContentHash != "h-parent" || snap.Objects[4].ContentHash != "h-docs" {
		t.Fatalf("ContentHash must stay invariant after sizing")
	}
	gpInfo, ok := storage.ExtractObjectStorage(snap.Objects[0].MetadataJSON)
	if !ok || gpInfo.TotalMB != 77 || gpInfo.DataMB != 60 || gpInfo.IndexMB != 15 || gpInfo.LobMB != 2 {
		t.Fatalf("expected 3-level rolled-up grandparent sizes, got ok=%v info=%+v", ok, gpInfo)
	}
	p2026Info, ok := storage.ExtractObjectStorage(snap.Objects[1].MetadataJSON)
	if !ok || p2026Info.TotalMB != 50 || p2026Info.LobMB != 0 {
		t.Fatalf("expected mid-level parent rollup with lob_mb=0, got ok=%v info=%+v", ok, p2026Info)
	}
	docsInfo, ok := storage.ExtractObjectStorage(snap.Objects[4].MetadataJSON)
	if !ok || docsInfo.ColumnAvgWidth["body"] != 512 || docsInfo.LobMB != 12 {
		t.Fatalf("expected TOAST lob_mb and pg_stats avg_width, got ok=%v info=%+v", ok, docsInfo)
	}
	// DB total must count only leaf tables (50 + 27 + 21 = 98), never double-count parent or grandparent.
	if snap.DatabaseSizeMB != 98 {
		t.Fatalf("DatabaseSizeMB = %v, want 98 (no multi-level partition double-count)", snap.DatabaseSizeMB)
	}
	if snap.DatabaseStorage == nil || snap.DatabaseStorage.IndexMB != 16 || snap.DatabaseStorage.DataMB != 82 {
		t.Fatalf("unexpected DatabaseStorage: %+v", snap.DatabaseStorage)
	}
}

func TestG13PostgresPartialSizingDiscardedAndLowImpactMeasureMissing(t *testing.T) {
	sc := newWithRunner(func(_ context.Context, _ scanner.ServerConfig, _ string) (queryRunner, error) {
		return &mockRunner{expectations: []queryExpectation{
			{match: has("pg_total_relation_size"), rows: [][]any{
				{"public", "ok_tbl", 10.0, 2.0, 0.0, 12.0},
				{"public", "bad_tbl", "not-a-float", 0.0, 0.0, 0.0},
			}},
			{match: has("pg_stats"), rows: [][]any{}},
		}}, nil
	})
	dbSize, dbSt, updates, warnings, err := sc.readDBStorageSizing(context.Background(), &mockRunner{expectations: []queryExpectation{
		{match: has("pg_total_relation_size"), rows: [][]any{
			{"public", "ok_tbl", 10.0, 2.0, 0.0, 12.0},
			{"public", "bad_tbl", "not-a-float", 0.0, 0.0, 0.0},
		}},
		{match: has("pg_stats"), rows: [][]any{}},
	}}, "2026-12-24T12:00:00Z")
	if err != nil {
		t.Fatalf("readDBStorageSizing error: %v", err)
	}
	if dbSize != 0 || dbSt != nil || len(updates) != 0 {
		t.Fatalf("G13 FAIL: partial PG sizing must be discarded, got size=%v st=%+v updates=%+v", dbSize, dbSt, updates)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "postgres object sizes skipped") {
		t.Fatalf("G13 FAIL: expected warning for discarded PG sizing, got %v", warnings)
	}

	// MeasureMissingDBSizes measures DB sizes even when LowImpact=true.
	dbs := []scanner.DatabaseInfo{{Name: "app", SizeMB: 0, SizeUnknown: true}}
	if err := sc.loadDatabaseSizesWithRunner(context.Background(), &mockRunner{expectations: []queryExpectation{
		{match: has("pg_database_size"), rows: [][]any{{"app", 42.5}}},
	}}, dbs); err != nil {
		t.Fatalf("loadDatabaseSizesWithRunner: %v", err)
	}
	if dbs[0].SizeMB != 42.5 || dbs[0].SizeUnknown {
		t.Fatalf("G13 FAIL: expected app size 42.5 measured, got %+v", dbs[0])
	}
}

func TestG24PostgresTablePermissionsIncludeDefaultOwnerACL(t *testing.T) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, queryDBTablePermissions); err != nil {
		t.Fatalf("queryDBTablePermissions must pass read-only guard: %v", err)
	}
	if strings.Contains(queryDBTablePermissions, "c.relacl IS NOT NULL") {
		t.Fatalf("G24: queryDBTablePermissions must not skip rows with relacl IS NULL:\n%s", queryDBTablePermissions)
	}
	if !strings.Contains(queryDBTablePermissions, "COALESCE(") || !strings.Contains(queryDBTablePermissions, "pg_catalog.acldefault(") {
		t.Fatalf("G24: queryDBTablePermissions must expand NULL relacl via COALESCE(..., pg_catalog.acldefault(...)):\n%s", queryDBTablePermissions)
	}
	if !strings.Contains(queryDBTablePermissions, "c.relkind = 'S'") || !strings.Contains(queryDBTablePermissions, "'s'::\"char\"") || !strings.Contains(queryDBTablePermissions, "'r'::\"char\"") {
		t.Fatalf("G24: queryDBTablePermissions must map sequence relkind 'S' to 's'::\"char\" and relations to 'r'::\"char\":\n%s", queryDBTablePermissions)
	}
	if !strings.Contains(queryDBTablePermissions, "c.relkind NOT IN ('i', 'I', 't', 'c')") {
		t.Fatalf("G24: queryDBTablePermissions must exclude indexes/toast/composite while staying PG 9.6 compatible:\n%s", queryDBTablePermissions)
	}
}

