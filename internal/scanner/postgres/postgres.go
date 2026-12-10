package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	defaultPGPort       = 5432
	defaultQueryTimeout = 15 * time.Second
	cleanupTimeout      = 3 * time.Second
	defaultAppName      = "TejonMap_RO"
	maxPoolConns        = 1
)

func cleanupContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), cleanupTimeout)
}

var (
	_ scanner.EngineScanner                = (*Scanner)(nil)
	_ scanner.SingleSessionDatabaseScanner = (*Scanner)(nil)
)

type pgxRows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type pgxRow interface {
	Scan(dest ...any) error
}

type queryRunner interface {
	Query(ctx context.Context, sql string, args ...any) (pgxRows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgxRow
	Close()
}

type runnerFactory func(ctx context.Context, cfg scanner.ServerConfig, dbName string) (queryRunner, error)

// Scanner implements scanner.EngineScanner for PostgreSQL 9.5 through 17+.
type Scanner struct {
	factory runnerFactory
	now     func() time.Time
}

// New creates a PostgreSQL EngineScanner backed by pgxpool with MaxConns = 2.
func New() *Scanner {
	return &Scanner{
		factory: defaultRunnerFactory,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func newWithRunner(factory runnerFactory) *Scanner {
	return &Scanner{
		factory: factory,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (s *Scanner) utcNow() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// EngineType returns storage.EnginePostgres.
func (s *Scanner) EngineType() storage.EngineKind {
	return storage.EnginePostgres
}

// BuildConnConfig constructs a pgx.ConnConfig enforcing read-only session parameters,
// statement/lock timeouts, application_name=TejonMap_RO, and TLS verification modes.
func BuildConnConfig(cfg scanner.ServerConfig, dbOverride string) (*pgx.ConnConfig, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, errors.New("postgres host is required")
	}

	port := cfg.Port
	if port <= 0 {
		port = defaultPGPort
	}

	authMode := cfg.AuthMode
	if authMode == "" {
		authMode = storage.AuthPGPassword
	}
	switch authMode {
	case storage.AuthPGPassword, storage.AuthSQL:
	default:
		return nil, fmt.Errorf("unsupported postgres auth_mode %q", cfg.AuthMode)
	}

	user := strings.TrimSpace(cfg.Username)
	if user == "" {
		return nil, errors.New("postgres username is required")
	}

	sslMode, err := resolvePGSSLMode(cfg.TLSMode, cfg.TrustServerCert)
	if err != nil {
		return nil, err
	}

	targetDB := effectiveDBName(dbOverride)
	if strings.TrimSpace(dbOverride) == "" {
		targetDB = effectiveDBName(cfg.DefaultDB)
	}

	parts := []string{
		"host=" + quoteLibpqValue(host),
		fmt.Sprintf("port=%d", port),
		"dbname=" + quoteLibpqValue(targetDB),
		"user=" + quoteLibpqValue(user),
		"password=" + quoteLibpqValue(cfg.Password),
		"sslmode=" + sslMode,
	}
	connSecs := int(defaultQueryTimeout.Seconds())
	if cfg.Timeout > 0 {
		connSecs = int(cfg.Timeout.Seconds())
		if connSecs < 1 {
			connSecs = 1
		}
	}
	parts = append(parts, fmt.Sprintf("connect_timeout=%d", connSecs))

	connCfg, err := pgx.ParseConfig(strings.Join(parts, " "))
	if err != nil {
		return nil, fmt.Errorf("parse postgres conn config: %w", err)
	}
	if connCfg.RuntimeParams == nil {
		connCfg.RuntimeParams = make(map[string]string)
	}
	connCfg.RuntimeParams["default_transaction_read_only"] = "on"
	// The read-only firewall parses '...' without backslash escapes; pin the server to the same rule.
	connCfg.RuntimeParams["standard_conforming_strings"] = "on"
	connCfg.RuntimeParams["statement_timeout"] = "15000"
	connCfg.RuntimeParams["lock_timeout"] = "2000"
	connCfg.RuntimeParams["application_name"] = defaultAppName
	return connCfg, nil
}

func resolvePGSSLMode(tlsMode storage.TLSMode, trustServerCert bool) (string, error) {
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}
	switch tlsMode {
	case storage.TLSDisable:
		return "disable", nil
	case storage.TLSTrue:
		if trustServerCert {
			return "require", nil
		}
		return "verify-full", nil
	case storage.TLSStrict:
		return "verify-full", nil
	default:
		return "", fmt.Errorf("unsupported postgres tls_mode %q", tlsMode)
	}
}

func quoteLibpqValue(v string) string {
	escaped := strings.ReplaceAll(v, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `\'`)
	return `'` + escaped + `'`
}

func defaultRunnerFactory(_ context.Context, cfg scanner.ServerConfig, dbName string) (queryRunner, error) {
	connCfg, err := BuildConnConfig(cfg, dbName)
	if err != nil {
		return nil, err
	}
	return &pgxRunner{
		connCfg: connCfg,
		sem:     make(chan struct{}, maxPoolConns),
	}, nil
}

func (s *Scanner) openRunner(ctx context.Context, cfg scanner.ServerConfig, dbName string) (queryRunner, error) {
	inner, err := s.factory(ctx, cfg, dbName)
	if err != nil {
		return nil, err
	}
	return wrapReadOnlyRunner(inner), nil
}

type readOnlyRunner struct {
	inner queryRunner
}

func wrapReadOnlyRunner(inner queryRunner) queryRunner {
	return &readOnlyRunner{inner: inner}
}

func (r *readOnlyRunner) Query(ctx context.Context, sqlText string, args ...any) (pgxRows, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return nil, err
	}
	if r == nil || r.inner == nil {
		return nil, errors.New("postgres runner is nil")
	}
	return r.inner.Query(ctx, sqlText, args...)
}

func (r *readOnlyRunner) QueryRow(ctx context.Context, sqlText string, args ...any) pgxRow {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return errRow{err: err}
	}
	if r == nil || r.inner == nil {
		return errRow{err: errors.New("postgres runner is nil")}
	}
	return r.inner.QueryRow(ctx, sqlText, args...)
}

func (r *readOnlyRunner) Close() {
	if r != nil && r.inner != nil {
		r.inner.Close()
	}
}

func (r *readOnlyRunner) CloseIdle() {
	if r == nil || r.inner == nil {
		return
	}
	if c, ok := r.inner.(interface{ CloseIdle() }); ok {
		c.CloseIdle()
	}
}

type errRow struct {
	err error
}

func (r errRow) Scan(...any) error { return r.err }

type pgxRunner struct {
	connCfg *pgx.ConnConfig
	sem     chan struct{}
	mu      sync.Mutex
	idle    []*pgx.Conn
	closed  bool
}

func (p *pgxRunner) acquire(ctx context.Context) (*pgx.Conn, error) {
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		<-p.sem
		return nil, errors.New("postgres runner is closed")
	}
	var conn *pgx.Conn
	if n := len(p.idle); n > 0 {
		conn = p.idle[n-1]
		p.idle = p.idle[:n-1]
	}
	p.mu.Unlock()

	if conn != nil {
		if !conn.IsClosed() {
			return conn, nil
		}
		cCtx, cancel := cleanupContext()
		_ = conn.Close(cCtx)
		cancel()
	}

	conn, err := pgx.ConnectConfig(ctx, p.connCfg)
	if err != nil {
		<-p.sem
		return nil, err
	}
	return conn, nil
}

func (p *pgxRunner) release(conn *pgx.Conn, broken bool) {
	if conn != nil {
		p.mu.Lock()
		closed := p.closed
		if !broken && !closed && !conn.IsClosed() && len(p.idle) < maxPoolConns {
			p.idle = append(p.idle, conn)
			p.mu.Unlock()
			<-p.sem
			return
		}
		p.mu.Unlock()
		cCtx, cancel := cleanupContext()
		_ = conn.Close(cCtx)
		cancel()
	}
	<-p.sem
}

func (p *pgxRunner) Query(ctx context.Context, sqlText string, args ...any) (pgxRows, error) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return nil, err
	}
	conn, err := p.acquire(ctx)
	if err != nil {
		return nil, err
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		p.release(conn, true)
		return nil, err
	}
	rows, err := tx.Query(ctx, sqlText, args...)
	if err != nil {
		rbCtx, cancel := cleanupContext()
		rbErr := tx.Rollback(rbCtx)
		cancel()
		p.release(conn, conn.IsClosed() || (rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed)))
		return nil, err
	}
	return &txRows{pool: p, conn: conn, tx: tx, rows: rows}, nil
}

func (p *pgxRunner) QueryRow(ctx context.Context, sqlText string, args ...any) pgxRow {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EnginePostgres, sqlText); err != nil {
		return errRow{err: err}
	}
	return &txRow{pool: p, ctx: ctx, sql: sqlText, args: args}
}

func (p *pgxRunner) CloseIdle() {
	p.mu.Lock()
	idle := p.idle
	p.idle = nil
	p.mu.Unlock()
	for _, conn := range idle {
		cCtx, cancel := cleanupContext()
		_ = conn.Close(cCtx)
		cancel()
	}
}

func (p *pgxRunner) Close() {
	p.mu.Lock()
	p.closed = true
	idle := p.idle
	p.idle = nil
	p.mu.Unlock()
	for _, conn := range idle {
		cCtx, cancel := cleanupContext()
		_ = conn.Close(cCtx)
		cancel()
	}
}

type txRows struct {
	pool *pgxRunner
	conn *pgx.Conn
	tx   pgx.Tx
	rows pgx.Rows
	once sync.Once
}

// Next frees the runner's single connection once rows are exhausted, so a caller that still
// holds a deferred Close can run its next query instead of waiting for a timeout.
func (r *txRows) Next() bool {
	if r.rows.Next() {
		return true
	}
	r.Close()
	return false
}
func (r *txRows) Scan(dest ...any) error { return r.rows.Scan(dest...) }
func (r *txRows) Err() error             { return r.rows.Err() }
func (r *txRows) Close() {
	r.once.Do(func() {
		r.rows.Close()
		rbCtx, cancel := cleanupContext()
		rbErr := r.tx.Rollback(rbCtx)
		cancel()
		r.pool.release(r.conn, rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed))
	})
}

type txRow struct {
	pool *pgxRunner
	ctx  context.Context
	sql  string
	args []any
}

func (r *txRow) Scan(dest ...any) error {
	conn, err := r.pool.acquire(r.ctx)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(r.ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		r.pool.release(conn, true)
		return err
	}
	scanErr := tx.QueryRow(r.ctx, r.sql, r.args...).Scan(dest...)
	rbCtx, cancel := cleanupContext()
	rbErr := tx.Rollback(rbCtx)
	cancel()
	r.pool.release(conn, rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed))
	return scanErr
}

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, defaultQueryTimeout)
}

func effectiveDBName(dbName string) string {
	trimmed := strings.TrimSpace(dbName)
	if trimmed == "" {
		return "postgres"
	}
	return trimmed
}

func effectiveServerKey(cfg scanner.ServerConfig) string {
	if strings.TrimSpace(cfg.ID) != "" {
		return strings.TrimSpace(cfg.ID)
	}
	return strings.TrimSpace(cfg.Host)
}

func isSystemSchema(schema string) bool {
	lower := strings.ToLower(strings.TrimSpace(schema))
	return lower == "pg_catalog" ||
		lower == "information_schema" ||
		strings.HasPrefix(lower, "pg_toast") ||
		strings.HasPrefix(lower, "pg_temp_")
}

func objectMapKey(schemaName, name string) string {
	return schemaName + "." + name
}

func columnMapKey(schemaName, tableName, colName string) string {
	return schemaName + "." + tableName + "." + colName
}

func makeStableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}

func hashStrings(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
