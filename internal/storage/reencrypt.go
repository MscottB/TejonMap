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

type pendingReencryptRow struct {
	pk   any
	vals []sql.NullString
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

	selectCols := append([]string{spec.pkCol}, spec.cols...)
	query := fmt.Sprintf("SELECT %s FROM %s", strings.Join(selectCols, ", "), spec.table)
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("select rows: %w", err)
	}

	pending := make([]pendingReencryptRow, 0)
	updatedCells := 0
	for rows.Next() {
		var pk any
		vals := make([]sql.NullString, len(spec.cols))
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
				return 0, fmt.Errorf("re-encrypt %s.%s (pk=%v): %w", spec.table, spec.cols[i], pk, rErr)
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
	setClauses := make([]string, len(spec.cols))
	for i, col := range spec.cols {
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
