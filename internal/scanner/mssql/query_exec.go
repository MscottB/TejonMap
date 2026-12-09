package mssql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var (
	_ scanner.ReadOnlyQueryExecutor = (*Scanner)(nil)
	_ scanner.ReadOnlyQueryStreamer = (*Scanner)(nil)
)

// StreamReadOnlyQuery enforces the read-only SQL firewall and streams all rows without row limits.
func (s *Scanner) StreamReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	onColumns func(columns []string) error,
	onRow func(row []any) error,
) (string, int64, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, sqlText); err != nil {
		return "", 0, err
	}
	targetDB := effectiveDBName(dbName)
	if strings.TrimSpace(dbName) == "" {
		targetDB = effectiveDBName(cfg.DefaultDB)
	}

	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return "", 0, err
	}
	defer ro.Close()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	guardedSQL := sessionGuardrailsPrefix + strings.TrimSpace(sqlText)
	rows, txCleanup, err := ro.QueryInRollbackTx(streamCtx, guardedSQL)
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

// ExecuteReadOnlyQuery enforces the read-only SQL firewall and returns bounded rows for SQL Server.
func (s *Scanner) ExecuteReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	maxRows int,
) (scanner.ReadOnlyQueryResult, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, sqlText); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	limit := scanner.ClampQueryMaxRows(maxRows)
	targetDB := effectiveDBName(dbName)
	if strings.TrimSpace(dbName) == "" {
		targetDB = effectiveDBName(cfg.DefaultDB)
	}

	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	defer ro.Close()

	timeout := scanner.EffectiveQueryTimeout(cfg.Timeout)
	qCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	guardedSQL := sessionGuardrailsPrefix + strings.TrimSpace(sqlText)
	rows, txCleanup, err := ro.QueryInRollbackTx(qCtx, guardedSQL)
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
			// Cancel before rows.Close/txCleanup so go-mssqldb aborts remaining TDS packets instead of draining.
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
	dbType := strings.ToLower(strings.TrimSpace(ct.DatabaseTypeName()))
	if dbType == "" {
		return ""
	}
	switch dbType {
	case "decimal", "numeric":
		if prec, scale, ok := ct.DecimalSize(); ok && prec > 0 {
			return fmt.Sprintf("%s(%d,%d)", dbType, prec, scale)
		}
	case "varchar", "nvarchar", "varbinary":
		if length, ok := ct.Length(); ok {
			if length <= 0 || length >= 1073741823 {
				return dbType + "(max)"
			}
			if length <= 8000 {
				return fmt.Sprintf("%s(%d)", dbType, length)
			}
		}
	case "char", "nchar", "binary":
		if length, ok := ct.Length(); ok && length > 0 && length <= 8000 {
			return fmt.Sprintf("%s(%d)", dbType, length)
		}
	}
	return dbType
}
