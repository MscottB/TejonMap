package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var (
	_ scanner.ReadOnlyQueryExecutor = (*Scanner)(nil)
	_ scanner.ReadOnlyQueryStreamer = (*Scanner)(nil)
)

type adHocRows interface {
	Columns() []string
	ColumnTypes() []string
	Next() bool
	Values() ([]any, error)
	Err() error
	Close()
}

type pgxAdHocRows struct {
	rows    pgx.Rows
	typeMap *pgtype.Map
}

func (r pgxAdHocRows) Columns() []string {
	descs := r.rows.FieldDescriptions()
	cols := make([]string, len(descs))
	for i, d := range descs {
		cols[i] = string(d.Name)
	}
	return cols
}

func (r pgxAdHocRows) ColumnTypes() []string {
	descs := r.rows.FieldDescriptions()
	types := make([]string, len(descs))
	for i, d := range descs {
		types[i] = formatPGFieldType(d, r.typeMap)
	}
	return types
}

func formatPGFieldType(fd pgconn.FieldDescription, tm *pgtype.Map) string {
	if fd.DataTypeOID == 0 {
		return ""
	}
	if tm == nil {
		tm = pgtype.NewMap()
	}
	t, ok := tm.TypeForOID(fd.DataTypeOID)
	if !ok || strings.TrimSpace(t.Name) == "" {
		return fmt.Sprintf("oid:%d", fd.DataTypeOID)
	}
	base := strings.ToLower(strings.TrimSpace(t.Name))
	isArray := false
	if strings.HasPrefix(base, "_") && len(base) > 1 {
		isArray = true
		base = base[1:]
	}
	switch base {
	case "int2":
		base = "smallint"
	case "int4":
		base = "integer"
	case "int8":
		base = "bigint"
	case "float4":
		base = "real"
	case "float8":
		base = "double precision"
	case "bool":
		base = "boolean"
	case "bpchar":
		base = "char"
	}
	switch base {
	case "varchar", "char":
		if fd.TypeModifier > 4 {
			base = fmt.Sprintf("%s(%d)", base, fd.TypeModifier-4)
		}
	case "numeric":
		if fd.TypeModifier > 4 {
			adj := fd.TypeModifier - 4
			prec := (adj >> 16) & 0xffff
			scale := adj & 0xffff
			if prec > 0 {
				base = fmt.Sprintf("numeric(%d,%d)", prec, scale)
			}
		}
	case "time", "timetz", "timestamp", "timestamptz", "interval":
		if fd.TypeModifier >= 0 && fd.TypeModifier <= 6 {
			base = fmt.Sprintf("%s(%d)", base, fd.TypeModifier)
		}
	}
	if isArray {
		base += "[]"
	}
	return base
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

type pgxReadOnlyConn interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
	Close(ctx context.Context) error
}

func openPGReadOnlyTxQuery(ctx context.Context, conn pgxReadOnlyConn, sqlText string) (adHocRows, func(), error) {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		cCtx, cancel := cleanupContext()
		_ = conn.Close(cCtx)
		cancel()
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, sqlText)
	if err != nil {
		rbCtx, rbCancel := cleanupContext()
		_ = tx.Rollback(rbCtx)
		rbCancel()
		cCtx, cCancel := cleanupContext()
		_ = conn.Close(cCtx)
		cCancel()
		return nil, nil, err
	}
	var typeMap *pgtype.Map
	if provider, ok := conn.(interface{ TypeMap() *pgtype.Map }); ok {
		typeMap = provider.TypeMap()
	}
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			rows.Close()
			rbCtx, rbCancel := cleanupContext()
			_ = tx.Rollback(rbCtx)
			rbCancel()
			cCtx, cCancel := cleanupContext()
			_ = conn.Close(cCtx)
			cCancel()
		})
	}
	return pgxAdHocRows{rows: rows, typeMap: typeMap}, cleanup, nil
}

func openPGReadOnlyConn(ctx context.Context, connCfg *pgx.ConnConfig, sqlText string) (adHocRows, func(), error) {
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		return nil, nil, err
	}
	return openPGReadOnlyTxQuery(ctx, conn, sqlText)
}

func defaultAdHocPGQuery(ctx context.Context, cfg scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error) {
	connCfg, err := BuildConnConfig(cfg, dbName)
	if err != nil {
		return nil, nil, err
	}
	return openPGReadOnlyConn(ctx, connCfg, sqlText)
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
	rawColTypes := rows.ColumnTypes()
	var colTypes []string
	if len(rawColTypes) == len(cols) {
		hasType := false
		formatted := make([]string, len(cols))
		for i, ct := range rawColTypes {
			formatted[i] = strings.TrimSpace(ct)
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

	for rows.Next() {
		if len(outRows) >= limit {
			truncated = true
			// Cancel before cleanup/rows.Close so pgx aborts draining remaining network rows on truncation.
			cancel()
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

func buildStreamConnConfig(cfg scanner.ServerConfig, dbName string, stmtTimeout time.Duration) (*pgx.ConnConfig, error) {
	connCfg, err := BuildConnConfig(cfg, dbName)
	if err != nil {
		return nil, err
	}
	eff := scanner.EffectiveStreamExportTimeout(stmtTimeout)
	if connCfg.RuntimeParams == nil {
		connCfg.RuntimeParams = make(map[string]string)
	}
	connCfg.RuntimeParams["statement_timeout"] = strconv.FormatInt(eff.Milliseconds(), 10)
	return connCfg, nil
}

func defaultStreamPGQuery(ctx context.Context, cfg scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error) {
	connCfg, err := buildStreamConnConfig(cfg, dbName, scanner.DefaultStreamExportTimeout)
	if err != nil {
		return nil, nil, err
	}
	return openPGReadOnlyConn(ctx, connCfg, sqlText)
}

// StreamReadOnlyQuery enforces the read-only SQL firewall and streams all rows without truncation.
func (s *Scanner) StreamReadOnlyQuery(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	onColumns func(columns []string) error,
	onRow func(row []any) error,
) (string, int64, error) {
	return s.streamReadOnlyQueryWithOpener(ctx, cfg, dbName, sqlText, onColumns, onRow, defaultStreamPGQuery)
}

func (s *Scanner) streamReadOnlyQueryWithOpener(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	sqlText string,
	onColumns func(columns []string) error,
	onRow func(row []any) error,
	opener func(ctx context.Context, cfg scanner.ServerConfig, dbName, sqlText string) (adHocRows, func(), error),
) (string, int64, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return "", 0, err
	}
	targetDB := effectiveDBName(dbName)
	if strings.TrimSpace(dbName) == "" {
		targetDB = effectiveDBName(cfg.DefaultDB)
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	rows, cleanup, err := opener(streamCtx, cfg, targetDB, strings.TrimSpace(sqlText))
	if err != nil {
		return "", 0, err
	}
	defer cleanup()

	cols := rows.Columns()
	if onColumns != nil {
		if err := onColumns(cols); err != nil {
			cancel()
			return targetDB, 0, err
		}
	}

	var count int64
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			cancel()
			return targetDB, count, err
		}
		vals, err := rows.Values()
		if err != nil {
			cancel()
			return targetDB, count, err
		}
		rowVals := make([]any, len(cols))
		for i := range cols {
			if i < len(vals) {
				rowVals[i] = scanner.NormalizeQueryCell(vals[i])
			}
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
