package storage

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	sqlite "modernc.org/sqlite"
	"tejonmap/internal/secrets"
)

var registerSQLiteFuncsOnce sync.Once

func registerUnicodeLowerFunc() {
	registerSQLiteFuncsOnce.Do(func() {
		_ = sqlite.RegisterDeterministicScalarFunction("unicode_lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if len(args) == 0 || args[0] == nil {
				return nil, nil
			}
			switch v := args[0].(type) {
			case string:
				return strings.ToLower(v), nil
			case []byte:
				return strings.ToLower(string(v)), nil
			default:
				return strings.ToLower(fmt.Sprint(v)), nil
			}
		})
	})
}

//go:embed migrations/*.sql
var migrationsFS embed.FS

type sqlExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Store manages the local SQLite database with transparent AES-256-GCM encryption
// for sensitive metadata fields.
type Store struct {
	db       *sql.DB
	tx       *sql.Tx
	vault    *secrets.Vault
	dbPath   string
	writeSeq *atomic.Uint64
}

type trackedExecutor struct {
	ex       sqlExecutor
	writeSeq *atomic.Uint64
}

func (t trackedExecutor) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := t.ex.ExecContext(ctx, query, args...)
	if err == nil && t.writeSeq != nil {
		t.writeSeq.Add(1)
	}
	return res, err
}

func (t trackedExecutor) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.ex.QueryContext(ctx, query, args...)
}

func (t trackedExecutor) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.ex.QueryRowContext(ctx, query, args...)
}

// WriteSeq returns a monotonically increasing counter bumped on every successful write to the store.
func (s *Store) WriteSeq() uint64 {
	if s == nil || s.writeSeq == nil {
		return 0
	}
	return s.writeSeq.Load()
}

// DBPath returns the filesystem path of the backing SQLite database, or empty for in-memory stores.
func (s *Store) DBPath() string {
	return s.dbPath
}

func (s *Store) exec() sqlExecutor {
	if s.tx != nil {
		return s.tx
	}
	return trackedExecutor{ex: s.db, writeSeq: s.writeSeq}
}

func (s *Store) lockWrite() func() {
	if s.tx != nil || s.vault == nil {
		return func() {}
	}
	return s.vault.RLockWrite()
}

func (s *Store) withTx(ctx context.Context, opName string, fn func(ex sqlExecutor) error) error {
	if s.tx != nil {
		return fn(s.tx)
	}
	if opName != "ReencryptAll" {
		defer s.lockWrite()()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s: %w", opName, err)
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", opName, err)
	}
	if s.writeSeq != nil {
		s.writeSeq.Add(1)
	}
	return nil
}

// ApplyBundleTx executes fn inside a single atomic SQLite transaction using a
// transaction-scoped *Store. Any error returned by fn rolls back all writes.
// RunInTx executes fn inside a single SQLite transaction using a transaction-scoped Store.
func (s *Store) RunInTx(ctx context.Context, opName string, fn func(txStore *Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	defer s.lockWrite()()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s: %w", opName, err)
	}
	defer tx.Rollback()
	txStore := &Store{db: s.db, tx: tx, vault: s.vault, writeSeq: s.writeSeq}
	if err := fn(txStore); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", opName, err)
	}
	if s.writeSeq != nil {
		s.writeSeq.Add(1)
	}
	return nil
}

func (s *Store) ApplyBundleTx(ctx context.Context, fn func(txStore *Store) error) error {
	return s.RunInTx(ctx, "ApplyBundleTx", fn)
}

// Open opens (or creates) the SQLite database at dbPath, configures WAL mode and
// foreign key enforcement, and applies embedded SQL migrations.
func Open(dbPath string, vault *secrets.Vault) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("dbPath must not be empty")
	}
	if vault == nil {
		return nil, errors.New("vault must not be nil")
	}
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("create db directory: %w", err)
			}
		}
	}

	registerUnicodeLowerFunc()
	dsn, isMemory := buildSQLiteDSN(dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if isMemory {
		// In-memory SQLite databases are per-connection; keep a single pooled connection.
		db.SetMaxOpenConns(1)
	} else {
		// DSN PRAGMAs apply to every pooled connection so concurrent reads do not stall behind scans.
		db.SetMaxOpenConns(4)
	}

	filePath := ""
	if !isMemory && !strings.HasPrefix(strings.TrimSpace(dbPath), "file:") {
		if abs, err := filepath.Abs(strings.TrimSpace(dbPath)); err == nil {
			filePath = abs
		} else {
			filePath = strings.TrimSpace(dbPath)
		}
	}

	s := &Store{db: db, vault: vault, dbPath: filePath, writeSeq: new(atomic.Uint64)}
	if err := s.applyMigrations(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func buildSQLiteDSN(dbPath string) (dsn string, isMemory bool) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == ":memory:" {
		return "file::memory:?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", true
	}
	if strings.HasPrefix(trimmed, "file:") {
		isMem := strings.Contains(trimmed, "mode=memory") || strings.HasPrefix(trimmed, "file::memory:")
		dsn = trimmed
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		if !strings.Contains(dsn, "foreign_keys") {
			dsn += sep + "_pragma=foreign_keys(1)"
			sep = "&"
		}
		if !strings.Contains(dsn, "busy_timeout") {
			dsn += sep + "_pragma=busy_timeout(5000)"
		}
		return dsn, isMem
	}
	absOrPath := trimmed
	if abs, err := filepath.Abs(trimmed); err == nil {
		absOrPath = abs
	}
	return "file:" + filepath.ToSlash(absOrPath) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate", false
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) applyMigrations(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	pending := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		version := entry.Name()
		var exists int
		err := s.db.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, version).Scan(&exists)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %s: %w", version, err)
		}
		pending = append(pending, version)
	}
	if len(pending) == 0 {
		return nil
	}

	// On existing on-disk databases, create a safety backup before applying non-sequential or incremental migrations.
	if s.dbPath != "" {
		var appliedCount int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&appliedCount); err != nil {
			return fmt.Errorf("count applied migrations before backup: %w", err)
		}
		if appliedCount > 0 {
			if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
				return fmt.Errorf("checkpoint database before migration (migration aborted): %w", err)
			}
			if err := preMigrateBackupFn(s.dbPath); err != nil {
				return fmt.Errorf("create pre-migration backup (migration aborted to protect data): %w", err)
			}
		}
	}

	for _, version := range pending {
		sqlBytes, err := migrationsFS.ReadFile("migrations/" + version)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", version, err)
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("exec migration %s: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, nowUTC()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", version, err)
		}
	}
	return nil
}

const maxPreMigrateBackups = 3

var preMigrateBackupFn = backupDatabaseBeforeMigration

func backupDatabaseBeforeMigration(dbPath string) error {
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		return fmt.Errorf("read database for backup: %w", err)
	}
	if len(raw) == 0 {
		return fmt.Errorf("database file %q is empty; refusing to create empty backup", dbPath)
	}
	backupName := fmt.Sprintf("%s.pre-migrate-%s.bak", dbPath, time.Now().UTC().Format("20060102-150405.000000000"))
	tmpName := backupName + ".tmp"
	f, err := os.OpenFile(tmpName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create temporary backup file: %w", err)
	}
	writeErr := func() error {
		if _, err := f.Write(raw); err != nil {
			return fmt.Errorf("write temporary backup: %w", err)
		}
		if err := f.Sync(); err != nil {
			return fmt.Errorf("sync temporary backup: %w", err)
		}
		return f.Close()
	}()
	if writeErr != nil {
		_ = f.Close()
		_ = os.Remove(tmpName)
		return writeErr
	}
	if err := os.Rename(tmpName, backupName); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("finalize pre-migration backup: %w", err)
	}

	matches, err := filepath.Glob(dbPath + ".pre-migrate-*.bak")
	if err != nil || len(matches) <= maxPreMigrateBackups {
		return nil
	}
	sort.Strings(matches)
	for _, old := range matches[:len(matches)-maxPreMigrateBackups] {
		_ = os.Remove(old)
	}
	return nil
}

// GetAppSetting retrieves a JSON setting by key from app_settings.
func (s *Store) GetAppSetting(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.exec().QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get app setting: %w", err)
	}
	return val, true, nil
}

// SetAppSetting stores or updates a JSON setting in app_settings.
func (s *Store) SetAppSetting(ctx context.Context, key, valueJSON string) error {
	if key == "" {
		return errors.New("setting key must not be empty")
	}
	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO app_settings (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			updated_at = excluded.updated_at`,
		key, valueJSON, nowUTC())
	if err != nil {
		return fmt.Errorf("set app setting: %w", err)
	}
	return nil
}

// UpsertServer inserts or updates a server record, encrypting sensitive fields at rest.
func (s *Store) UpsertServer(ctx context.Context, srv ServerRecord) error {
	if srv.ID == "" {
		return errors.New("server id must not be empty")
	}
	defer s.lockWrite()()
	if err := encryptStrings(
		s.vault,
		&srv.Host,
		&srv.Username,
		&srv.LastAuditJSON,
		&srv.ROOverrideReason,
		&srv.ROOverrideTicket,
		&srv.ROOverrideActor,
	); err != nil {
		return fmt.Errorf("encrypt server fields: %w", err)
	}

	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO servers (
			id, name, engine, engine_version, engine_major_version, engine_edition,
			host, port, instance_name, default_db, auth_mode, username,
			tls_mode, trust_server_cert, save_password, ro_override_allowed,
			ro_override_mode, ro_override_expires_at, ro_override_reason,
			ro_override_ticket, ro_override_actor, ro_override_accepted_at, ro_override_audit_codes,
			last_audit_status, last_audit_json, last_scanned_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			engine = excluded.engine,
			engine_version = excluded.engine_version,
			engine_major_version = excluded.engine_major_version,
			engine_edition = excluded.engine_edition,
			host = excluded.host,
			port = excluded.port,
			instance_name = excluded.instance_name,
			default_db = excluded.default_db,
			auth_mode = excluded.auth_mode,
			username = excluded.username,
			tls_mode = excluded.tls_mode,
			trust_server_cert = excluded.trust_server_cert,
			save_password = excluded.save_password,
			ro_override_allowed = excluded.ro_override_allowed,
			ro_override_mode = excluded.ro_override_mode,
			ro_override_expires_at = excluded.ro_override_expires_at,
			ro_override_reason = excluded.ro_override_reason,
			ro_override_ticket = excluded.ro_override_ticket,
			ro_override_actor = excluded.ro_override_actor,
			ro_override_accepted_at = excluded.ro_override_accepted_at,
			ro_override_audit_codes = excluded.ro_override_audit_codes,
			last_audit_status = excluded.last_audit_status,
			last_audit_json = excluded.last_audit_json,
			last_scanned_at = excluded.last_scanned_at`,
		srv.ID, srv.Name, string(srv.Engine), srv.EngineVersion, srv.EngineMajorVersion, srv.EngineEdition,
		srv.Host, srv.Port, srv.InstanceName, srv.DefaultDB, string(srv.AuthMode), srv.Username,
		string(srv.TLSMode), boolToInt(srv.TrustServerCert), boolToInt(srv.SavePassword), boolToInt(srv.ROOverrideAllowed),
		srv.ROOverrideMode, srv.ROOverrideExpiresAt, srv.ROOverrideReason,
		srv.ROOverrideTicket, srv.ROOverrideActor, srv.ROOverrideAcceptedAt, srv.ROOverrideAuditCodes,
		string(srv.LastAuditStatus), srv.LastAuditJSON, srv.LastScannedAt)
	if err != nil {
		return fmt.Errorf("upsert server: %w", err)
	}
	return nil
}

// GetServer retrieves and decrypts a single server record by ID.
func (s *Store) GetServer(ctx context.Context, id string) (ServerRecord, error) {
	row := s.exec().QueryRowContext(ctx, `
		SELECT id, name, engine, engine_version, engine_major_version, engine_edition,
		       host, port, instance_name, default_db, auth_mode, username,
		       tls_mode, trust_server_cert, save_password, ro_override_allowed,
		       ro_override_mode, ro_override_expires_at, ro_override_reason,
		       ro_override_ticket, ro_override_actor, ro_override_accepted_at, ro_override_audit_codes,
		       last_audit_status, last_audit_json, last_scanned_at
		FROM servers WHERE id = ?`, id)
	srv, err := s.scanServer(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ServerRecord{}, err
		}
		return ServerRecord{}, fmt.Errorf("get server: %w", err)
	}
	return srv, nil
}

// ListServers returns all registered servers ordered by name with sensitive fields decrypted.
func (s *Store) ListServers(ctx context.Context) ([]ServerRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, name, engine, engine_version, engine_major_version, engine_edition,
		       host, port, instance_name, default_db, auth_mode, username,
		       tls_mode, trust_server_cert, save_password, ro_override_allowed,
		       ro_override_mode, ro_override_expires_at, ro_override_reason,
		       ro_override_ticket, ro_override_actor, ro_override_accepted_at, ro_override_audit_codes,
		       last_audit_status, last_audit_json, last_scanned_at
		FROM servers ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list servers: %w", err)
	}
	defer rows.Close()

	out := make([]ServerRecord, 0)
	for rows.Next() {
		srv, err := s.scanServer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan server row: %w", err)
		}
		out = append(out, srv)
	}
	return out, rows.Err()
}

// DeleteDatabase explicitly removes one database from the local catalog along with its
// cascaded objects, columns, routines, permissions, and usage stats.
func (s *Store) DeleteDatabase(ctx context.Context, databaseID string) error {
	id := strings.TrimSpace(databaseID)
	if id == "" {
		return errors.New("database id must not be empty")
	}
	return s.withTx(ctx, "DeleteDatabase", func(tx sqlExecutor) error {
		var serverID, dbName, engineRaw string
		err := tx.QueryRowContext(ctx, `
			SELECT d.server_id, d.name, COALESCE(s.engine, '')
			FROM databases d
			LEFT JOIN servers s ON s.id = d.server_id
			WHERE d.id = ?`, id).Scan(&serverID, &dbName, &engineRaw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lookup database %s: %w", id, err)
		}
		var casePeers int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM databases
			WHERE server_id = ? AND id <> ? AND LOWER(name) = LOWER(?)`,
			serverID, id, dbName).Scan(&casePeers); err != nil {
			return fmt.Errorf("check case-colliding databases: %w", err)
		}
		// G21.4: preserve stats for sibling databases whose names differ only by case (e.g. PostgreSQL app vs App).
		if EngineKind(engineRaw) == EnginePostgres || casePeers > 0 {
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM object_usage_stats
				WHERE server_id = ? AND database_name = ?`,
				serverID, dbName); err != nil {
				return fmt.Errorf("delete database usage stats: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM activity_stats
				WHERE server_id = ? AND database_name = ?`,
				serverID, dbName); err != nil {
				return fmt.Errorf("delete database activity stats: %w", err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM object_usage_stats
				WHERE server_id = ? AND LOWER(database_name) = LOWER(?)`,
				serverID, dbName); err != nil {
				return fmt.Errorf("delete database usage stats: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM activity_stats
				WHERE server_id = ? AND LOWER(database_name) = LOWER(?)`,
				serverID, dbName); err != nil {
				return fmt.Errorf("delete database activity stats: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM databases WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete database %s: %w", id, err)
		}
		return nil
	})
}

// DeleteServer removes a server, its server-scoped annotations/dependencies, and cascading catalog data atomically.
func (s *Store) DeleteServer(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("server id must not be empty")
	}
	prefix := id + "/"
	return s.withTx(ctx, "DeleteServer", func(tx sqlExecutor) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM annotations
			WHERE target_key = ? OR substr(target_key, 1, length(?)) = ?`,
			id, prefix, prefix); err != nil {
			return fmt.Errorf("delete server annotations: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM catalog_dependencies
			WHERE source_key = ? OR substr(source_key, 1, length(?)) = ?
			   OR target_key = ? OR substr(target_key, 1, length(?)) = ?`,
			id, prefix, prefix, id, prefix, prefix); err != nil {
			return fmt.Errorf("delete server dependencies: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete server: %w", err)
		}
		return nil
	})
}

// UpdateServerLastScannedAt updates servers.last_scanned_at for serverID.
func (s *Store) UpdateServerLastScannedAt(ctx context.Context, serverID, scannedAt string) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	if scannedAt == "" {
		scannedAt = nowUTC()
	}
	if _, err := s.exec().ExecContext(ctx, `UPDATE servers SET last_scanned_at = ? WHERE id = ?`, scannedAt, serverID); err != nil {
		return fmt.Errorf("update server last_scanned_at: %w", err)
	}
	return nil
}

// CreateScanRun inserts a new scan run record.
func (s *Store) CreateScanRun(ctx context.Context, run ScanRun) error {
	if run.ID == "" {
		return errors.New("scan run id must not be empty")
	}
	if run.StartedAt == "" {
		run.StartedAt = nowUTC()
	}
	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO scan_runs (id, server_id, started_at, finished_at, status, stats_json, warnings_json, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.ServerID, run.StartedAt, run.FinishedAt, run.Status, run.StatsJSON, run.WarningsJSON, run.ErrorMessage)
	if err != nil {
		return fmt.Errorf("create scan run: %w", err)
	}
	return nil
}

// FinishScanRun updates an existing scan run's completion status, stats, warnings, and error message.
func (s *Store) FinishScanRun(ctx context.Context, run ScanRun) error {
	if run.FinishedAt == "" {
		run.FinishedAt = nowUTC()
	}
	_, err := s.exec().ExecContext(ctx, `
		UPDATE scan_runs
		SET finished_at = ?, status = ?, stats_json = ?, warnings_json = ?, error_message = ?
		WHERE id = ?`,
		run.FinishedAt, run.Status, run.StatsJSON, run.WarningsJSON, run.ErrorMessage, run.ID)
	if err != nil {
		return fmt.Errorf("finish scan run: %w", err)
	}
	return nil
}

// MarkInterruptedScanRuns transitions any stale 'running' scan_runs rows to 'interrupted'.
func (s *Store) MarkInterruptedScanRuns(ctx context.Context) error {
	if _, err := s.exec().ExecContext(ctx,
		`UPDATE scan_runs SET status = 'interrupted', finished_at = ? WHERE status = 'running'`,
		nowUTC()); err != nil {
		return fmt.Errorf("mark interrupted scan runs: %w", err)
	}
	return nil
}

// ListScanRuns lists scan runs for a server, newest first.
func (s *Store) ListScanRuns(ctx context.Context, serverID string) ([]ScanRun, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, started_at, finished_at, status, stats_json, warnings_json, error_message
		FROM scan_runs WHERE server_id = ? ORDER BY started_at DESC, id DESC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list scan runs: %w", err)
	}
	defer rows.Close()

	out := make([]ScanRun, 0)
	for rows.Next() {
		var r ScanRun
		if err := rows.Scan(&r.ID, &r.ServerID, &r.StartedAt, &r.FinishedAt, &r.Status, &r.StatsJSON, &r.WarningsJSON, &r.ErrorMessage); err != nil {
			return nil, fmt.Errorf("scan run row: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LatestScanRunByServer returns the most recent finished scan run per server ID.
func (s *Store) LatestScanRunByServer(ctx context.Context) (map[string]ScanRun, error) {
	rows, err := s.exec().QueryContext(ctx, `
		WITH ranked AS (
			SELECT id, server_id, started_at, finished_at, status, stats_json, warnings_json, error_message,
			       ROW_NUMBER() OVER (PARTITION BY server_id ORDER BY started_at DESC, id DESC) AS rn
			FROM scan_runs
			WHERE status IN ('completed', 'partial', 'failed', 'cancelled')
		)
		SELECT id, server_id, started_at, finished_at, status, stats_json, warnings_json, error_message
		FROM ranked
		WHERE rn = 1`)
	if err != nil {
		return nil, fmt.Errorf("latest scan runs by server: %w", err)
	}
	defer rows.Close()

	out := make(map[string]ScanRun)
	for rows.Next() {
		var r ScanRun
		if err := rows.Scan(&r.ID, &r.ServerID, &r.StartedAt, &r.FinishedAt, &r.Status, &r.StatsJSON, &r.WarningsJSON, &r.ErrorMessage); err != nil {
			return nil, fmt.Errorf("latest scan run row: %w", err)
		}
		out[r.ServerID] = r
	}
	return out, rows.Err()
}

// UpsertAnnotation saves an annotation (encrypting notes) and increments its
// revision if an annotation already exists for (target_kind, target_key).
func (s *Store) UpsertAnnotation(ctx context.Context, ann AnnotationRecord) (AnnotationRecord, error) {
	if ann.TargetKind == "" || ann.TargetKey == "" {
		return AnnotationRecord{}, errors.New("target_kind and target_key must not be empty")
	}
	if ann.Source == "" {
		ann.Source = "human"
	}
	if ann.UpdatedAt == "" {
		ann.UpdatedAt = nowUTC()
	}

	if err := s.withTx(ctx, "UpsertAnnotation", func(tx sqlExecutor) error {
		notesEnc := ann.Notes
		if err := encryptStrings(s.vault, &notesEnc); err != nil {
			return fmt.Errorf("encrypt annotation notes: %w", err)
		}
		var existingID string
		var existingRev int
		err := tx.QueryRowContext(ctx,
			`SELECT id, revision FROM annotations WHERE target_kind = ? AND target_key = ?`,
			ann.TargetKind, ann.TargetKey).Scan(&existingID, &existingRev)
		switch {
		case err == nil:
			ann.ID = existingID
			ann.Revision = existingRev + 1
			if _, err := tx.ExecContext(ctx, `
				UPDATE annotations SET notes = ?, source = ?, revision = ?, updated_at = ?
				WHERE id = ?`,
				notesEnc, ann.Source, ann.Revision, ann.UpdatedAt, ann.ID); err != nil {
				return fmt.Errorf("update annotation: %w", err)
			}
		case errors.Is(err, sql.ErrNoRows):
			if ann.ID == "" {
				ann.ID = uuid.NewString()
			}
			if ann.Revision <= 0 {
				ann.Revision = 1
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO annotations (id, target_kind, target_key, notes, source, revision, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`,
				ann.ID, ann.TargetKind, ann.TargetKey, notesEnc, ann.Source, ann.Revision, ann.UpdatedAt); err != nil {
				return fmt.Errorf("insert annotation: %w", err)
			}
		default:
			return fmt.Errorf("lookup annotation: %w", err)
		}
		return nil
	}); err != nil {
		return AnnotationRecord{}, err
	}
	return ann, nil
}

// UpsertAIDraftAnnotationsTx inserts missing AI drafts or updates existing 'ai_draft'
// entries inside a single transaction, never overwriting human-authored annotations.
func (s *Store) UpsertAIDraftAnnotationsTx(ctx context.Context, drafts []AnnotationRecord) ([]AnnotationRecord, error) {
	if len(drafts) == 0 {
		return []AnnotationRecord{}, nil
	}
	now := nowUTC()
	saved := make([]AnnotationRecord, 0, len(drafts))
	err := s.withTx(ctx, "UpsertAIDraftAnnotationsTx", func(tx sqlExecutor) error {
		for _, d := range drafts {
			notesEnc := d.Notes
			if err := encryptStrings(s.vault, &notesEnc); err != nil {
				return fmt.Errorf("encrypt ai draft note: %w", err)
			}
			updatedAt := d.UpdatedAt
			if updatedAt == "" {
				updatedAt = now
			}
			var existingID, existingSource string
			var existingRev int
			qErr := tx.QueryRowContext(ctx,
				`SELECT id, source, revision FROM annotations WHERE target_kind = ? AND target_key = ?`,
				d.TargetKind, d.TargetKey).Scan(&existingID, &existingSource, &existingRev)
			switch {
			case qErr == nil:
				if existingSource != "ai_draft" {
					continue
				}
				res, err := tx.ExecContext(ctx, `
					UPDATE annotations SET notes = ?, revision = revision + 1, updated_at = ?
					WHERE target_kind = ? AND target_key = ? AND source = 'ai_draft'`,
					notesEnc, updatedAt, d.TargetKind, d.TargetKey)
				if err != nil {
					return fmt.Errorf("update ai draft annotation: %w", err)
				}
				rowsAffected, _ := res.RowsAffected()
				if rowsAffected == 0 {
					continue
				}
				saved = append(saved, AnnotationRecord{
					ID:         existingID,
					TargetKind: d.TargetKind,
					TargetKey:  d.TargetKey,
					Notes:      d.Notes,
					Source:     "ai_draft",
					Revision:   existingRev + 1,
					UpdatedAt:  updatedAt,
				})
			case errors.Is(qErr, sql.ErrNoRows):
				id := d.ID
				if id == "" {
					id = uuid.NewString()
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO annotations (id, target_kind, target_key, notes, source, revision, updated_at)
					VALUES (?, ?, ?, ?, 'ai_draft', 1, ?)`,
					id, d.TargetKind, d.TargetKey, notesEnc, updatedAt); err != nil {
					return fmt.Errorf("insert ai draft annotation: %w", err)
				}
				saved = append(saved, AnnotationRecord{
					ID:         id,
					TargetKind: d.TargetKind,
					TargetKey:  d.TargetKey,
					Notes:      d.Notes,
					Source:     "ai_draft",
					Revision:   1,
					UpdatedAt:  updatedAt,
				})
			default:
				return fmt.Errorf("lookup ai draft annotation: %w", qErr)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// GetAnnotation retrieves and decrypts a single annotation by (target_kind, target_key).
func (s *Store) GetAnnotation(ctx context.Context, targetKind, targetKey string) (AnnotationRecord, bool, error) {
	var a AnnotationRecord
	err := s.exec().QueryRowContext(ctx, `
		SELECT id, target_kind, target_key, notes, source, revision, updated_at
		FROM annotations WHERE target_kind = ? AND target_key = ?`,
		targetKind, targetKey).Scan(&a.ID, &a.TargetKind, &a.TargetKey, &a.Notes, &a.Source, &a.Revision, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return AnnotationRecord{}, false, nil
	}
	if err != nil {
		return AnnotationRecord{}, false, fmt.Errorf("get annotation: %w", err)
	}
	if err := decryptStrings(s.vault, &a.Notes); err != nil {
		return AnnotationRecord{}, false, fmt.Errorf("decrypt annotation %s: %w", a.ID, err)
	}
	return a, true, nil
}

// ListAnnotations returns decrypted annotations filtered optionally by targetKind and targetKeyPrefix.
func (s *Store) ListAnnotations(ctx context.Context, targetKind, targetKeyPrefix string) ([]AnnotationRecord, error) {
	query := `SELECT id, target_kind, target_key, notes, source, revision, updated_at FROM annotations`
	var clauses []string
	var args []any
	if targetKind != "" {
		clauses = append(clauses, `target_kind = ?`)
		args = append(args, targetKind)
	}
	if targetKeyPrefix != "" {
		clauses = append(clauses, `substr(target_key, 1, length(?)) = ?`)
		args = append(args, targetKeyPrefix, targetKeyPrefix)
	}
	if len(clauses) > 0 {
		query += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	query += ` ORDER BY target_kind ASC, target_key ASC, id ASC`

	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list annotations: %w", err)
	}
	defer rows.Close()

	out := make([]AnnotationRecord, 0)
	for rows.Next() {
		var a AnnotationRecord
		if err := rows.Scan(&a.ID, &a.TargetKind, &a.TargetKey, &a.Notes, &a.Source, &a.Revision, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan annotation: %w", err)
		}
		if err := decryptStrings(s.vault, &a.Notes); err != nil {
			return nil, fmt.Errorf("decrypt annotation %s: %w", a.ID, err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// DeleteAnnotation removes an annotation by ID.
func (s *Store) DeleteAnnotation(ctx context.Context, id string) error {
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM annotations WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete annotation: %w", err)
	}
	return nil
}

// HasImportedBundleHash reports whether a bundle with the given SHA-256 hash was already imported.
func (s *Store) HasImportedBundleHash(ctx context.Context, sha256 string) (bool, error) {
	var one int
	err := s.exec().QueryRowContext(ctx, `SELECT 1 FROM bundle_imports WHERE content_sha256 = ? LIMIT 1`, sha256).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check bundle import hash: %w", err)
	}
	return true, nil
}

// RecordBundleImport stores a bundle import history record.
func (s *Store) RecordBundleImport(ctx context.Context, rec BundleImportRecord) error {
	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	if rec.ImportedAt == "" {
		rec.ImportedAt = nowUTC()
	}
	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO bundle_imports (id, bundle_id, content_sha256, exported_at, exported_by, imported_at, summary_json)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.BundleID, rec.ContentSHA256, rec.ExportedAt, rec.ExportedBy, rec.ImportedAt, rec.SummaryJSON)
	if err != nil {
		return fmt.Errorf("record bundle import: %w", err)
	}
	return nil
}

// ListBundleImports lists imported team knowledge bundles, newest first.
func (s *Store) ListBundleImports(ctx context.Context) ([]BundleImportRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, bundle_id, content_sha256, exported_at, exported_by, imported_at, summary_json
		FROM bundle_imports ORDER BY imported_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list bundle imports: %w", err)
	}
	defer rows.Close()

	out := make([]BundleImportRecord, 0)
	for rows.Next() {
		var r BundleImportRecord
		if err := rows.Scan(&r.ID, &r.BundleID, &r.ContentSHA256, &r.ExportedAt, &r.ExportedBy, &r.ImportedAt, &r.SummaryJSON); err != nil {
			return nil, fmt.Errorf("scan bundle import: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveManualLink inserts or updates a manual link binding.
func (s *Store) SaveManualLink(ctx context.Context, link ManualLinkRecord) error {
	if link.ID == "" {
		link.ID = uuid.NewString()
	}
	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO manual_links (id, external_link_id, source_server_id, target_server_id, target_database_id, label, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			external_link_id = excluded.external_link_id,
			source_server_id = excluded.source_server_id,
			target_server_id = excluded.target_server_id,
			target_database_id = excluded.target_database_id,
			label = excluded.label,
			notes = excluded.notes`,
		link.ID, nullStr(link.ExternalLinkID), link.SourceServerID, link.TargetServerID,
		nullStr(link.TargetDatabaseID), link.Label, link.Notes)
	if err != nil {
		return fmt.Errorf("save manual link: %w", err)
	}
	return nil
}

// ListManualLinks returns all saved manual links.
func (s *Store) ListManualLinks(ctx context.Context) ([]ManualLinkRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, external_link_id, source_server_id, target_server_id, target_database_id, label, notes
		FROM manual_links ORDER BY label ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list manual links: %w", err)
	}
	defer rows.Close()

	out := make([]ManualLinkRecord, 0)
	for rows.Next() {
		var l ManualLinkRecord
		var extID, targetDBID sql.NullString
		if err := rows.Scan(&l.ID, &extID, &l.SourceServerID, &l.TargetServerID, &targetDBID, &l.Label, &l.Notes); err != nil {
			return nil, fmt.Errorf("scan manual link: %w", err)
		}
		l.ExternalLinkID = extID.String
		l.TargetDatabaseID = targetDBID.String
		out = append(out, l)
	}
	return out, rows.Err()
}

// DeleteManualLink deletes a manual link by ID.
func (s *Store) DeleteManualLink(ctx context.Context, id string) error {
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM manual_links WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete manual link: %w", err)
	}
	return nil
}

// SaveContextPreset inserts or updates a saved AI context preset.
func (s *Store) SaveContextPreset(ctx context.Context, preset ContextPresetRecord) error {
	if preset.ID == "" {
		preset.ID = uuid.NewString()
	}
	now := nowUTC()
	if preset.CreatedAt == "" {
		preset.CreatedAt = now
	}
	if preset.UpdatedAt == "" {
		preset.UpdatedAt = now
	}
	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO context_presets (id, name, description, selection_json, format, redact_hosts, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			selection_json = excluded.selection_json,
			format = excluded.format,
			redact_hosts = excluded.redact_hosts,
			updated_at = excluded.updated_at`,
		preset.ID, preset.Name, preset.Description, preset.SelectionJSON, preset.Format,
		boolToInt(preset.RedactHosts), preset.CreatedAt, preset.UpdatedAt)
	if err != nil {
		return fmt.Errorf("save context preset: %w", err)
	}
	return nil
}

// ListContextPresets returns all saved AI context presets ordered by name.
func (s *Store) ListContextPresets(ctx context.Context) ([]ContextPresetRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, name, description, selection_json, format, redact_hosts, created_at, updated_at
		FROM context_presets ORDER BY name ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list context presets: %w", err)
	}
	defer rows.Close()

	out := make([]ContextPresetRecord, 0)
	for rows.Next() {
		var p ContextPresetRecord
		var redact int
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.SelectionJSON, &p.Format, &redact, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan context preset: %w", err)
		}
		p.RedactHosts = redact != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteContextPreset deletes a saved AI context preset by ID.
func (s *Store) DeleteContextPreset(ctx context.Context, id string) error {
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM context_presets WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete context preset: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanServer(row rowScanner) (ServerRecord, error) {
	var srv ServerRecord
	var engine, authMode, tlsMode, auditStatus string
	var trust, savePw, roOverride int
	err := row.Scan(
		&srv.ID, &srv.Name, &engine, &srv.EngineVersion, &srv.EngineMajorVersion, &srv.EngineEdition,
		&srv.Host, &srv.Port, &srv.InstanceName, &srv.DefaultDB, &authMode, &srv.Username,
		&tlsMode, &trust, &savePw, &roOverride,
		&srv.ROOverrideMode, &srv.ROOverrideExpiresAt, &srv.ROOverrideReason,
		&srv.ROOverrideTicket, &srv.ROOverrideActor, &srv.ROOverrideAcceptedAt, &srv.ROOverrideAuditCodes,
		&auditStatus, &srv.LastAuditJSON, &srv.LastScannedAt,
	)
	if err != nil {
		return ServerRecord{}, err
	}
	srv.Engine = EngineKind(engine)
	srv.AuthMode = AuthMode(authMode)
	srv.TLSMode = TLSMode(tlsMode)
	srv.LastAuditStatus = AuditStatus(auditStatus)
	srv.TrustServerCert = trust != 0
	srv.SavePassword = savePw != 0
	srv.ROOverrideAllowed = roOverride != 0

	if err := decryptStrings(
		s.vault,
		&srv.Host,
		&srv.Username,
		&srv.LastAuditJSON,
		&srv.ROOverrideReason,
		&srv.ROOverrideTicket,
		&srv.ROOverrideActor,
	); err != nil {
		return ServerRecord{}, fmt.Errorf("decrypt server %s: %w", srv.ID, err)
	}
	return srv, nil
}

func nullStr(v string) sql.NullString {
	if v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: v, Valid: true}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
