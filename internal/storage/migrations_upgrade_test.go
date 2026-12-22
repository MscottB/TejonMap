package storage

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNonSequentialMigrationJumps verifies that databases created on any historical schema
// (001, 002, 004, 005, 007) upgrade cleanly in a single jump to the latest schema,
// create an automatic pre-migration backup, pass foreign_key_check, and keep all data readable.
func TestNonSequentialMigrationJumps(t *testing.T) {
	ctx := context.Background()
	seedStore, _, vault := openTestStore(t)
	_ = seedStore.Close()

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		t.Fatalf("ReadDir migrations: %v", err)
	}
	var allFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			allFiles = append(allFiles, e.Name())
		}
	}
	sort.Strings(allFiles)

	checkpoints := []string{
		"001_init.sql",
		"002_queries_bookmarks.sql",
		"004_security_governance.sql",
		"005_activity_stats.sql",
		"007_baselines.sql",
		"008_object_usage_stats.sql",
		"010_membership_metadata.sql",
		"011_usage_activity_history.sql",
	}

	for _, stopAt := range checkpoints {
		t.Run("jump_from_"+stopAt, func(t *testing.T) {
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "catalog.db")
			dsn, _ := buildSQLiteDSN(dbPath)
			rawDB, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatalf("open raw sqlite: %v", err)
			}
			if _, err := rawDB.ExecContext(ctx, `
				CREATE TABLE IF NOT EXISTS schema_migrations (
					version    TEXT PRIMARY KEY,
					applied_at TEXT NOT NULL
				)`); err != nil {
				t.Fatalf("create schema_migrations: %v", err)
			}

			for _, name := range allFiles {
				sqlBytes, err := migrationsFS.ReadFile("migrations/" + name)
				if err != nil {
					t.Fatalf("read %s: %v", name, err)
				}
				if _, err := rawDB.ExecContext(ctx, string(sqlBytes)); err != nil {
					t.Fatalf("exec %s: %v", name, err)
				}
				if _, err := rawDB.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, name, "2026-01-01T00:00:00Z"); err != nil {
					t.Fatalf("record %s: %v", name, err)
				}
				if name == stopAt {
					break
				}
			}

			// Seed representative historical records valid at stopAt (with vault-encrypted host/username).
			encHost, encUser := "10.0.0.1", "ro"
			if err := encryptStrings(vault, &encHost, &encUser); err != nil {
				t.Fatalf("encryptStrings: %v", err)
			}
			if _, err := rawDB.ExecContext(ctx, `
				INSERT INTO servers (id, name, engine, host, port, auth_mode, username)
				VALUES ('srv-1', 'SQL-OLD', 'mssql', ?, 1433, 'sql', ?)`, encHost, encUser); err != nil {
				t.Fatalf("seed server: %v", err)
			}
			if _, err := rawDB.ExecContext(ctx, `
				INSERT INTO databases (id, server_id, name, state, accessible)
				VALUES ('db-1', 'srv-1', 'Ventas', 'ONLINE', 1)`); err != nil {
				t.Fatalf("seed database: %v", err)
			}
			if _, err := rawDB.ExecContext(ctx, `
				INSERT INTO db_objects (id, database_id, schema_name, name, object_type)
				VALUES ('obj-1', 'db-1', 'dbo', 'Pedidos', 'TABLE')`); err != nil {
				t.Fatalf("seed object: %v", err)
			}
			if stopAt >= "002_queries_bookmarks.sql" {
				if _, err := rawDB.ExecContext(ctx, `
					INSERT INTO catalog_bookmarks (id, target_kind, target_id, server_id, database_id, label)
					VALUES ('bm-1', 'database', 'db-1', 'srv-1', 'db-1', 'Ventas')`); err != nil {
					t.Fatalf("seed bookmark: %v", err)
				}
			}
			if stopAt >= "008_object_usage_stats.sql" {
				if _, err := rawDB.ExecContext(ctx, `
					INSERT INTO object_usage_stats (id, server_id, scope, database_name, last_read_at, last_write_at, captured_at)
					VALUES ('usg-old', 'srv-1', 'database', 'Ventas', '2026-06-01 10:00:00', '2026-06-02 12:00:00', '2026-06-03T00:00:00Z')`); err != nil {
					t.Fatalf("seed object_usage_stats: %v", err)
				}
			}
			if err := rawDB.Close(); err != nil {
				t.Fatalf("close raw db: %v", err)
			}

			// Now jump directly to the latest schema via Open().
			st, err := Open(dbPath, vault)
			if err != nil {
				t.Fatalf("Open upgrade from %s: %v", stopAt, err)
			}
			defer st.Close()

			// Verify pre-migration backup was created.
			baks, err := filepath.Glob(dbPath + ".pre-migrate-*.bak")
			if err != nil || len(baks) != 1 {
				t.Fatalf("expected 1 pre-migrate backup, got %v (err=%v)", baks, err)
			}

			// Verify PRAGMA foreign_key_check is completely clean.
			fkRows, err := st.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
			if err != nil {
				t.Fatalf("foreign_key_check: %v", err)
			}
			defer fkRows.Close()
			if fkRows.Next() {
				t.Fatalf("foreign_key_check reported violations after upgrading from %s", stopAt)
			}

			// Verify old data survived and all modern read queries succeed without error.
			srvs, err := st.ListServers(ctx)
			if err != nil || len(srvs) != 1 || srvs[0].ID != "srv-1" {
				t.Fatalf("ListServers after jump from %s: %+v (err=%v)", stopAt, srvs, err)
			}
			dbs, err := st.ListAllDatabases(ctx)
			if err != nil || len(dbs) != 1 {
				t.Fatalf("ListAllDatabases: %+v (err=%v)", dbs, err)
			}
			if _, err := st.ListCatalogBookmarks(ctx); err != nil {
				t.Fatalf("ListCatalogBookmarks: %v", err)
			}
			if usg, err := st.ListObjectUsageStats(ctx, "srv-1", "database"); err != nil {
				t.Fatalf("ListObjectUsageStats: %v", err)
			} else if stopAt >= "008_object_usage_stats.sql" && stopAt < "011_usage_activity_history.sql" {
				if len(usg) != 1 || usg[0].LastObservedActivityAt != "2026-06-02 12:00:00" || usg[0].FirstObservedAt != "2026-06-03T00:00:00Z" {
					t.Fatalf("migration 011 backfill mismatch from %s: %+v", stopAt, usg)
				}
			}
			if _, err := st.ListMatcherCatalog(ctx, ""); err != nil {
				t.Fatalf("ListMatcherCatalog: %v", err)
			}
			if _, err := st.ListApplications(ctx, ApplicationFilter{}); err != nil {
				t.Fatalf("ListApplications: %v", err)
			}
			if _, err := st.ListActivityCaptures(ctx, "srv-1"); err != nil {
				t.Fatalf("ListActivityCaptures: %v", err)
			}
			if _, err := st.ListReportPresets(ctx); err != nil {
				t.Fatalf("ListReportPresets: %v", err)
			}
		})
	}
}
