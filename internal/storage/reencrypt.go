package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const encV1Prefix = "enc:v1:"

type encryptedTableSpec struct {
	table string
	pkCol string
	cols  []string
}

var encryptedTableSpecs = []encryptedTableSpec{
	{table: "servers", pkCol: "id", cols: []string{"host", "username", "last_audit_json", "ro_override_reason", "ro_override_ticket", "ro_override_actor"}},
	{table: "routines", pkCol: "id", cols: []string{"definition"}},
	{table: "external_links", pkCol: "id", cols: []string{"target_raw", "target_host", "metadata_json"}},
	{table: "code_references", pkCol: "id", cols: []string{"target_server_raw", "target_db_raw", "target_schema_raw", "target_object_raw"}},
	{table: "session_snapshots", pkCol: "id", cols: []string{"login_name", "client_host", "client_ip"}},
	{table: "annotations", pkCol: "id", cols: []string{"notes"}},
	{table: "saved_queries", pkCol: "id", cols: []string{"sql_text"}},
	{table: "catalog_bookmarks", pkCol: "id", cols: []string{"notes"}},
	{table: "catalog_dependencies", pkCol: "id", cols: []string{"notes"}},
	{table: "security_audit_log", pkCol: "seq", cols: []string{"actor_os", "server_name", "database_name", "summary", "details_json"}},
	{table: "activity_stats", pkCol: "id", cols: []string{"last_error"}},
	{table: "db_baselines", pkCol: "id", cols: []string{"notes", "payload_enc"}},
	{table: "applications", pkCol: "id", cols: []string{"owner", "repo_url", "notes"}},
	{table: "application_assets", pkCol: "id", cols: []string{"notes"}},
}

// ReencryptAll re-encrypts every enc:v1: column across all encrypted SQLite tables
// inside a single transaction, returning the total number of re-encrypted column values.
func (s *Store) ReencryptAll(ctx context.Context, reencrypt func(cipherText string) (string, error)) (int, error) {
	if reencrypt == nil {
		return 0, errors.New("reencrypt function must not be nil")
	}

	totalUpdated := 0
	err := s.withTx(ctx, "ReencryptAll", func(tx sqlExecutor) error {
		for _, spec := range encryptedTableSpecs {
			count, err := reencryptTable(ctx, tx, spec, reencrypt)
			if err != nil {
				return fmt.Errorf("re-encrypt table %s: %w", spec.table, err)
			}
			totalUpdated += count
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return totalUpdated, nil
}

// Checkpoint flushes WAL pages into the main SQLite database file and truncates the WAL.
// Safe no-op for in-memory or transaction-scoped stores.
func (s *Store) Checkpoint(ctx context.Context) error {
	if s == nil || s.db == nil || s.tx != nil || strings.TrimSpace(s.dbPath) == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("wal checkpoint %s: %w", s.dbPath, err)
	}
	return nil
}

// ReencryptDBFile opens a raw SQLite file (without running migrations — safe for
// .pre-migrate-*.bak backups), re-encrypts all existing encrypted columns idempotently,
// checkpoints the WAL into the main file, and closes the handle.
func ReencryptDBFile(ctx context.Context, dbPath string, reencrypt func(cipherText string) (string, error)) (int, error) {
	if strings.TrimSpace(dbPath) == "" {
		return 0, errors.New("dbPath must not be empty")
	}
	if reencrypt == nil {
		return 0, errors.New("reencrypt function must not be nil")
	}
	dsn, isMemory := buildSQLiteDSN(dbPath)
	if isMemory {
		return 0, errors.New("ReencryptDBFile requires a file-backed database")
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return 0, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin reencrypt %s: %w", dbPath, err)
	}
	defer tx.Rollback()

	total := 0
	for _, spec := range encryptedTableSpecs {
		count, err := reencryptTable(ctx, tx, spec, reencrypt)
		if err != nil {
			return 0, fmt.Errorf("re-encrypt table %s in %s: %w", spec.table, dbPath, err)
		}
		total += count
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit reencrypt %s: %w", dbPath, err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return total, fmt.Errorf("wal checkpoint %s: %w", dbPath, err)
	}
	return total, nil
}

type pendingReencryptRow struct {
	pk   any
	vals []sql.NullString
}

func existingTableCols(ctx context.Context, tx sqlExecutor, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return nil, fmt.Errorf("table_info %s: %w", table, err)
	}
	defer rows.Close()
	cols := make(map[string]bool)
	for rows.Next() {
		var (
			cid      int
			name     string
			colType  string
			notNull  int
			dflt     sql.NullString
			isPK     int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &isPK); err != nil {
			return nil, fmt.Errorf("scan table_info %s: %w", table, err)
		}
		cols[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return cols, nil
}

func reencryptTable(ctx context.Context, tx sqlExecutor, spec encryptedTableSpec, reencrypt func(string) (string, error)) (int, error) {
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, spec.table).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("check table existence: %w", err)
	}

	present, err := existingTableCols(ctx, tx, spec.table)
	if err != nil {
		return 0, err
	}
	if !present[strings.ToLower(spec.pkCol)] {
		return 0, nil
	}
	activeCols := make([]string, 0, len(spec.cols))
	for _, c := range spec.cols {
		if present[strings.ToLower(c)] {
			activeCols = append(activeCols, c)
		}
	}
	if len(activeCols) == 0 {
		return 0, nil
	}

	selectCols := append([]string{spec.pkCol}, activeCols...)
	query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(selectCols, ", "), spec.table)
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("select rows: %w", err)
	}

	pending := make([]pendingReencryptRow, 0)
	updatedCells := 0
	for rows.Next() {
		var pk any
		vals := make([]sql.NullString, len(activeCols))
		scanArgs := make([]any, 0, len(selectCols))
		scanArgs = append(scanArgs, &pk)
		for i := range vals {
			scanArgs = append(scanArgs, &vals[i])
		}
		if err := rows.Scan(scanArgs...); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan row: %w", err)
		}

		rowChanged := false
		for i := range vals {
			if !vals[i].Valid || !strings.HasPrefix(vals[i].String, encV1Prefix) {
				continue
			}
			next, rErr := reencrypt(vals[i].String)
			if rErr != nil {
				_ = rows.Close()
				return 0, fmt.Errorf("re-encrypt %s.%s (pk=%v): %w", spec.table, activeCols[i], pk, rErr)
			}
			if next == vals[i].String {
				continue
			}
			vals[i].String = next
			rowChanged = true
			updatedCells++
		}
		if rowChanged {
			pending = append(pending, pendingReencryptRow{pk: pk, vals: vals})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("iterate rows: %w", err)
	}
	// Close cursor before issuing UPDATEs on the same SQLite transaction.
	if err := rows.Close(); err != nil {
		return 0, fmt.Errorf("close rows: %w", err)
	}

	if len(pending) == 0 {
		return 0, nil
	}
	setClauses := make([]string, len(activeCols))
	for i, col := range activeCols {
		setClauses[i] = col + " = ?"
	}
	updateSQL := fmt.Sprintf("UPDATE %s SET %s WHERE %s = ?", spec.table, strings.Join(setClauses, ", "), spec.pkCol)
	for _, row := range pending {
		args := make([]any, 0, len(row.vals)+1)
		for _, v := range row.vals {
			args = append(args, v)
		}
		args = append(args, row.pk)
		if _, err := tx.ExecContext(ctx, updateSQL, args...); err != nil {
			return 0, fmt.Errorf("update row pk=%v: %w", row.pk, err)
		}
	}
	return updatedCells, nil
}
