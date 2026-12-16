package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"tejonmap/internal/scanner"
)

// StreamReadOnlyQuery enforces the MySQL/MariaDB read-only SQL firewall and streams all rows
// inside a START TRANSACTION READ ONLY transaction that always rolls back.
func (s *Scanner) StreamReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	onColumns func(columns []string) error,
	onRow func(row []any) error,
) (string, int64, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(s.EngineType(), sqlText); err != nil {
		return "", 0, err
	}
	targetDB := strings.TrimSpace(dbName)
	if targetDB == "" {
		targetDB = strings.TrimSpace(cfg.DefaultDB)
	}

	streamCfg := cfg
	streamCfg.Timeout = scanner.EffectiveStreamExportTimeout(cfg.Timeout)
	ro, err := s.openReadOnly(streamCfg, targetDB)
	if err != nil {
		return "", 0, err
	}
	defer ro.Close()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	rows, txCleanup, err := ro.QueryInReadOnlyRollbackTx(streamCtx, strings.TrimSpace(sqlText))
	if err != nil {
		return "", 0, err
	}
	defer txCleanup()
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		cancel()
		return "", 0, err
	}
	if onColumns != nil {
		if err := onColumns(cols); err != nil {
			cancel()
			return targetDB, 0, err
		}
	}

	rawDest := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range rawDest {
		scanPtrs[i] = &rawDest[i]
	}

	var count int64
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			cancel()
			return targetDB, count, err
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			cancel()
			return targetDB, count, err
		}
		rowVals := make([]any, len(cols))
		for i, v := range rawDest {
			rowVals[i] = scanner.NormalizeQueryCell(v)
		}
		if onRow != nil {
			if err := onRow(rowVals); err != nil {
				cancel()
				return targetDB, count, err
			}
		}
		count++
	}
	if err := ctx.Err(); err != nil {
		return targetDB, count, err
	}
	if err := rows.Err(); err != nil {
		return targetDB, count, err
	}
	return targetDB, count, nil
}

// ExecuteReadOnlyQuery enforces the MySQL/MariaDB read-only SQL firewall and returns bounded
// rows inside a START TRANSACTION READ ONLY transaction that always rolls back.
func (s *Scanner) ExecuteReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	maxRows int,
) (scanner.ReadOnlyQueryResult, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(s.EngineType(), sqlText); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	limit := scanner.ClampQueryMaxRows(maxRows)
	targetDB := strings.TrimSpace(dbName)
	if targetDB == "" {
		targetDB = strings.TrimSpace(cfg.DefaultDB)
	}

	timeout := scanner.EffectiveQueryTimeout(cfg.Timeout)
	queryCfg := cfg
	queryCfg.Timeout = timeout

	ro, err := s.openReadOnly(queryCfg, targetDB)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	defer ro.Close()

	qCtx, cancel := context.WithTimeout(ctx, timeout+2*time.Second)
	defer cancel()

	start := time.Now()
	rows, txCleanup, err := ro.QueryInReadOnlyRollbackTx(qCtx, strings.TrimSpace(sqlText))
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	defer txCleanup()
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	var colTypes []string
	if ctMeta, ctErr := rows.ColumnTypes(); ctErr == nil && len(ctMeta) == len(cols) {
		hasType := false
		formatted := make([]string, len(cols))
		for i, ct := range ctMeta {
			formatted[i] = formatSQLColumnType(ct)
			if formatted[i] != "" {
				hasType = true
			}
		}
		if hasType {
			colTypes = formatted
		}
	}

	outRows := make([][]any, 0)
	truncated := false
	rawDest := make([]any, len(cols))
	scanPtrs := make([]any, len(cols))
	for i := range rawDest {
		scanPtrs[i] = &rawDest[i]
	}

	for rows.Next() {
		if len(outRows) >= limit {
			truncated = true
			cancel()
			break
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			cancel()
			return scanner.ReadOnlyQueryResult{}, err
		}
		rowVals := make([]any, len(cols))
		for i, v := range rawDest {
			rowVals[i] = scanner.NormalizeQueryCell(v)
		}
		outRows = append(outRows, rowVals)
	}
	if !truncated {
		if err := rows.Err(); err != nil {
			return scanner.ReadOnlyQueryResult{}, err
		}
	}

	return scanner.ReadOnlyQueryResult{
		Columns:     cols,
		ColumnTypes: colTypes,
		Rows:        outRows,
		RowCount:    len(outRows),
		Truncated:   truncated,
		MaxRows:     limit,
		DurationMS:  time.Since(start).Milliseconds(),
		Database:    targetDB,
	}, nil
}

func formatSQLColumnType(ct *sql.ColumnType) string {
	if ct == nil {
		return ""
	}
	name := strings.TrimSpace(ct.DatabaseTypeName())
	if name == "" {
		return ""
	}
	if prec, scale, ok := ct.DecimalSize(); ok && prec > 0 {
		if scale > 0 {
			return fmt.Sprintf("%s(%d,%d)", name, prec, scale)
		}
		return fmt.Sprintf("%s(%d)", name, prec)
	}
	if length, ok := ct.Length(); ok && length > 0 && length < 100000 {
		return fmt.Sprintf("%s(%d)", name, length)
	}
	return name
}
