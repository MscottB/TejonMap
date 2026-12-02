package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var _ scanner.ReadOnlyQueryExecutor = (*Scanner)(nil)

type adHocRows interface {
	Columns() []string
	Next() bool
	Values() ([]any, error)
	Err() error
	Close()
}

type pgxAdHocRows struct {
	rows pgx.Rows
}

func (r pgxAdHocRows) Columns() []string {
	descs := r.rows.FieldDescriptions()
	cols := make([]string, len(descs))
	for i, d := range descs {
		cols[i] = string(d.Name)
	}
	return cols
}

func (r pgxAdHocRows) Next() bool            { return r.rows.Next() }
func (r pgxAdHocRows) Values() ([]any, error) { return r.rows.Values() }
func (r pgxAdHocRows) Err() error            { return r.rows.Err() }
func (r pgxAdHocRows) Close()                { r.rows.Close() }

// ExecuteReadOnlyQuery enforces the read-only SQL firewall and returns bounded rows for PostgreSQL.
func (s *Scanner) ExecuteReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	maxRows int,
) (scanner.ReadOnlyQueryResult, error) {
	return s.executeReadOnlyQueryWithOpener(ctx, cfg, dbName, sqlText, maxRows, defaultAdHocPGQuery)
}

func defaultAdHocPGQuery(ctx context.Context, cfg scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error) {
	connCfg, err := BuildConnConfig(cfg, dbName)
	if err != nil {
		return nil, nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		return nil, nil, err
	}
	rows, err := conn.Query(ctx, sqlText)
	if err != nil {
		_ = conn.Close(context.Background())
		return nil, nil, err
	}
	cleanup := func() {
		rows.Close()
		_ = conn.Close(context.Background())
	}
	return pgxAdHocRows{rows: rows}, cleanup, nil
}

func (s *Scanner) executeReadOnlyQueryWithOpener(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	maxRows int,
	opener func(ctx context.Context, cfg scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error),
) (scanner.ReadOnlyQueryResult, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	limit := scanner.ClampQueryMaxRows(maxRows)
	targetDB := effectiveDBName(dbName)
	if strings.TrimSpace(dbName) == "" {
		targetDB = effectiveDBName(cfg.DefaultDB)
	}

	timeout := scanner.EffectiveQueryTimeout(cfg.Timeout)
	qCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	rows, cleanup, err := opener(qCtx, cfg, targetDB, strings.TrimSpace(sqlText))
	if err != nil {
		return scanner.ReadOnlyQueryResult{}, err
	}
	defer cleanup()

	cols := rows.Columns()
	outRows := make([][]any, 0)
	truncated := false

	for rows.Next() {
		if len(outRows) >= limit {
			truncated = true
			break
		}
		vals, err := rows.Values()
		if err != nil {
			return scanner.ReadOnlyQueryResult{}, err
		}
		rowVals := make([]any, len(cols))
		for i := range cols {
			if i < len(vals) {
				rowVals[i] = scanner.NormalizeQueryCell(vals[i])
			}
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
