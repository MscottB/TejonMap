package mssql

import (
	"context"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var _ scanner.ReadOnlyQueryExecutor = (*Scanner)(nil)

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
	rows, err := ro.QueryContext(qCtx, guardedSQL)
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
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
			break
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			return scanner.ReadOnlyQueryResult{}, err
		}
		rowVals := make([]any, len(cols))
		for i, v := range rawDest {
			rowVals[i] = scanner.NormalizeQueryCell(v)
		}
		outRows = append(outRows, rowVals)
	}
	if err := rows.Err(); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}

	return scanner.ReadOnlyQueryResult{
		Columns:    cols,
		Rows:       outRows,
		RowCount:   len(outRows),
		Truncated:  truncated,
		MaxRows:    limit,
		DurationMS: time.Since(start).Milliseconds(),
		Database:   targetDB,
	}, nil
}
