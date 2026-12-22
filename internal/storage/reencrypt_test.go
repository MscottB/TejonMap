package storage

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
	"tejonmap/internal/secrets"
)

type memKeyring struct {
	data map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{data: make(map[string]string)}
}

func (m *memKeyring) Set(service, user, secret string) error {
	m.data[service+"\x00"+user] = secret
	return nil
}

func (m *memKeyring) Get(service, user string) (string, error) {
	v, ok := m.data[service+"\x00"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memKeyring) Delete(service, user string) error {
	k := service + "\x00" + user
	if _, ok := m.data[k]; !ok {
		return keyring.ErrNotFound
	}
	delete(m.data, k)
	return nil
}

type xorProtector struct{ mask byte }

func (p xorProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ p.mask
	}
	return out, nil
}

func (p xorProtector) Unprotect(cipher []byte) ([]byte, error) {
	return p.Protect(cipher)
}

func TestStoreReencryptAllCoversAllEncryptedTablesAndAuditChain(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tejonmap.db")

	v1, err := secrets.NewVault(filepath.Join(dir, "vault1"), newMemKeyring(), xorProtector{mask: 0x33})
	if err != nil {
		t.Fatalf("NewVault v1: %v", err)
	}
	v2, err := secrets.NewVault(filepath.Join(dir, "vault2"), newMemKeyring(), xorProtector{mask: 0x77})
	if err != nil {
		t.Fatalf("NewVault v2: %v", err)
	}

	s1, err := Open(dbPath, v1)
	if err != nil {
		t.Fatalf("Open s1: %v", err)
	}

	enc := func(plain string) string {
		t.Helper()
		out, e := v1.Encrypt(plain)
		if e != nil {
			t.Fatalf("encrypt %q: %v", plain, e)
		}
		return out
	}

	seedStmts := []struct {
		query string
		args  []any
	}{
		{
			`INSERT INTO servers (id, name, engine, host, port, auth_mode, username, last_audit_json, ro_override_reason, ro_override_ticket, ro_override_actor) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"srv-1", "Prod", "mssql", enc("10.0.0.1"), 1433, "sql", enc("tejon_ro"), enc(`{"status":"green"}`), enc("reason-1"), enc("T-1"), enc("alice")},
		},
		{`INSERT INTO scan_runs (id, server_id, started_at, status) VALUES (?, ?, ?, ?)`, []any{"run-1", "srv-1", "2026-12-01T00:00:00Z", "completed"}},
		{`INSERT INTO databases (id, server_id, name, accessible) VALUES (?, ?, ?, ?)`, []any{"db-1", "srv-1", "Sales", 1}},
		{
			`INSERT INTO routines (id, database_id, schema_name, name, routine_type, definition) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{"rt-1", "db-1", "dbo", "usp_get", "PROCEDURE", enc("SELECT 1")},
		},
		{
			`INSERT INTO external_links (id, source_server_id, source_database_id, link_type, name, target_raw, target_host, metadata_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"el-1", "srv-1", "db-1", "linked_server", "EXT", enc("ext-srv"), enc("ext.local"), enc(`{"k":"v"}`)},
		},
		{
			`INSERT INTO code_references (id, source_database_id, source_routine_or_object_name, source_type, target_server_raw, target_db_raw, target_schema_raw, target_object_raw, ref_kind) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"cr-1", "db-1", "dbo.usp_get", "PROCEDURE", enc("rem-srv"), enc("rem-db"), enc("dbo"), enc("rem_tbl"), "cross_db"},
		},
		{
			`INSERT INTO session_snapshots (id, scan_run_id, server_id, database_name, login_name, client_host, client_ip) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"ss-1", "run-1", "srv-1", "Sales", enc("app_user"), enc("app-host"), enc("10.0.1.5")},
		},
		{
			`INSERT INTO annotations (id, target_kind, target_key, notes, source) VALUES (?, ?, ?, ?, ?)`,
			[]any{"an-1", "database", "srv-1/Sales", enc("critical sales db"), "human"},
		},
		{
			`INSERT INTO saved_queries (id, server_id, database_id, database_name, title, sql_text) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{"sq-1", "srv-1", "db-1", "Sales", "Count", enc("SELECT COUNT(*) FROM dbo.Orders")},
		},
		{
			`INSERT INTO catalog_bookmarks (id, target_kind, target_id, server_id, database_id, label, notes) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			[]any{"bm-1", "database", "db-1", "srv-1", "db-1", "Sales", enc("bookmark note")},
		},
		{
			`INSERT INTO catalog_dependencies (id, source_kind, source_key, target_kind, target_key, notes) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{"dep-1", "database", "db-1", "database", "db-2", enc("dependency note")},
		},
		{
			`INSERT INTO activity_stats (id, server_id, kind, database_name, name, last_error) VALUES (?, ?, ?, ?, ?, ?)`,
			[]any{"as-1", "srv-1", "job", "Sales", "nightly", enc("timeout error")},
		},
		{
			`INSERT INTO db_baselines (id, server_id, database_id, server_name, engine, database_name, label, notes, created_at, schema_hash, content_hash, payload_enc) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"bl-1", "srv-1", "db-1", "Prod", "mssql", "Sales", "v1", enc("baseline note"), "2026-12-01T00:00:00Z", "sh", "ch", enc("compressed-payload")},
		},
		{
			`INSERT INTO db_baselines (id, server_id, database_id, server_name, engine, database_name, label, notes, created_at, schema_hash, content_hash, payload_enc) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"bl-raw", "srv-1", "db-1", "Prod", "mssql", "Sales", "raw", "", "2026-12-01T00:00:00Z", "sh2", "ch2", "gz:raw-unchanged"},
		},
		{
			`INSERT INTO applications (id, name, slug, owner, repo_url, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"app-1", "ERP", "erp", enc("team-erp"), enc("https://example.invalid/erp"), enc("erp notes"), "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"},
		},
		{
			`INSERT INTO application_assets (id, application_id, asset_kind, asset_key, display_name, notes, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			[]any{"aa-1", "app-1", "database", "srv-1/Sales", "Sales", enc("asset notes"), "2026-12-01T00:00:00Z", "2026-12-01T00:00:00Z"},
		},
	}
	for _, st := range seedStmts {
		if _, err := s1.db.ExecContext(ctx, st.query, st.args...); err != nil {
			t.Fatalf("seed %s: %v", st.query, err)
		}
	}
	if _, err := s1.AppendSecurityAuditEvent(ctx, SecurityAuditRecord{
		EventType:    "scan_completed",
		Severity:     "info",
		WorkspaceID:  "default",
		ActorOS:      "tester",
		ServerID:     "srv-1",
		ServerName:   "Prod",
		DatabaseName: "Sales",
		Summary:      "Scan succeeded",
		DetailsJSON:  `{"ok":true}`,
	}); err != nil {
		t.Fatalf("AppendSecurityAuditEvent: %v", err)
	}

	reencrypt := func(ct string) (string, error) {
		plain, err := v1.Decrypt(ct)
		if err != nil {
			return "", err
		}
		return v2.Encrypt(plain)
	}

	// Failing callback must roll back the entire transaction atomically.
	failErr := errors.New("boom")
	called := 0
	if _, err := s1.ReencryptAll(ctx, func(ct string) (string, error) {
		called++
		if called == 3 {
			return "", failErr
		}
		return reencrypt(ct)
	}); !errors.Is(err, failErr) {
		t.Fatalf("expected rollback error, got %v", err)
	}
	var hostAfterFail string
	if err := s1.db.QueryRowContext(ctx, `SELECT host FROM servers WHERE id = 'srv-1'`).Scan(&hostAfterFail); err != nil {
		t.Fatalf("read host after rollback: %v", err)
	}
	if dec, err := v1.Decrypt(hostAfterFail); err != nil || dec != "10.0.0.1" {
		t.Fatalf("expected host untouched under v1 after rollback, got %q err=%v", dec, err)
	}

	updated, err := s1.ReencryptAll(ctx, reencrypt)
	if err != nil {
		t.Fatalf("ReencryptAll: %v", err)
	}
	// 6(servers)+1(routines)+3(ext)+4(refs)+3(sessions)+1(ann)+1(sq)+1(bm)+1(dep)+5(audit)+1(activity)+2(bl-1)+3(app)+1(aa) = 33
	if updated != 33 {
		t.Fatalf("expected 33 re-encrypted column values, got %d", updated)
	}

	// Verify raw values across all 14 tables fail decryption with v1 and match plaintext with v2.
	checks := []struct {
		query string
		want  []string
	}{
		{`SELECT host, username, last_audit_json, ro_override_reason, ro_override_ticket, ro_override_actor FROM servers WHERE id = 'srv-1'`, []string{"10.0.0.1", "tejon_ro", `{"status":"green"}`, "reason-1", "T-1", "alice"}},
		{`SELECT definition FROM routines WHERE id = 'rt-1'`, []string{"SELECT 1"}},
		{`SELECT target_raw, target_host, metadata_json FROM external_links WHERE id = 'el-1'`, []string{"ext-srv", "ext.local", `{"k":"v"}`}},
		{`SELECT target_server_raw, target_db_raw, target_schema_raw, target_object_raw FROM code_references WHERE id = 'cr-1'`, []string{"rem-srv", "rem-db", "dbo", "rem_tbl"}},
		{`SELECT login_name, client_host, client_ip FROM session_snapshots WHERE id = 'ss-1'`, []string{"app_user", "app-host", "10.0.1.5"}},
		{`SELECT notes FROM annotations WHERE id = 'an-1'`, []string{"critical sales db"}},
		{`SELECT sql_text FROM saved_queries WHERE id = 'sq-1'`, []string{"SELECT COUNT(*) FROM dbo.Orders"}},
		{`SELECT notes FROM catalog_bookmarks WHERE id = 'bm-1'`, []string{"bookmark note"}},
		{`SELECT notes FROM catalog_dependencies WHERE id = 'dep-1'`, []string{"dependency note"}},
		{`SELECT actor_os, server_name, database_name, summary, details_json FROM security_audit_log WHERE seq = 1`, []string{"tester", "Prod", "Sales", "Scan succeeded", `{"ok":true}`}},
		{`SELECT last_error FROM activity_stats WHERE id = 'as-1'`, []string{"timeout error"}},
		{`SELECT notes, payload_enc FROM db_baselines WHERE id = 'bl-1'`, []string{"baseline note", "compressed-payload"}},
		{`SELECT owner, repo_url, notes FROM applications WHERE id = 'app-1'`, []string{"team-erp", "https://example.invalid/erp", "erp notes"}},
		{`SELECT notes FROM application_assets WHERE id = 'aa-1'`, []string{"asset notes"}},
	}
	for _, c := range checks {
		got := make([]sql.NullString, len(c.want))
		ptrs := make([]any, len(got))
		for i := range got {
			ptrs[i] = &got[i]
		}
		if err := s1.db.QueryRowContext(ctx, c.query).Scan(ptrs...); err != nil {
			t.Fatalf("query %s: %v", c.query, err)
		}
		for i, want := range c.want {
			raw := got[i].String
			if !strings.HasPrefix(raw, encV1Prefix) {
				t.Fatalf("%s col %d missing prefix: %q", c.query, i, raw)
			}
			if _, err := v1.Decrypt(raw); err == nil {
				t.Fatalf("%s col %d still decrypts with old vault v1", c.query, i)
			}
			dec, err := v2.Decrypt(raw)
			if err != nil || dec != want {
				t.Fatalf("%s col %d under v2: got %q err=%v, want %q", c.query, i, dec, err, want)
			}
		}
	}

	// Non-enc:v1: baseline payload must remain intact.
	var rawPayload string
	if err := s1.db.QueryRowContext(ctx, `SELECT payload_enc FROM db_baselines WHERE id = 'bl-raw'`).Scan(&rawPayload); err != nil {
		t.Fatalf("query bl-raw: %v", err)
	}
	if rawPayload != "gz:raw-unchanged" {
		t.Fatalf("expected non-encrypted payload preserved, got %q", rawPayload)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close s1: %v", err)
	}

	// Re-open with v2 and verify the tamper-evident security audit chain remains valid.
	s2, err := Open(dbPath, v2)
	if err != nil {
		t.Fatalf("Open s2: %v", err)
	}
	defer s2.Close()

	ver, err := s2.VerifySecurityAuditChain(ctx)
	if err != nil {
		t.Fatalf("VerifySecurityAuditChain: %v", err)
	}
	if !ver.Valid || ver.TotalEntries != 1 {
		t.Fatalf("expected valid audit chain after DEK rotation, got %+v", ver)
	}
}
