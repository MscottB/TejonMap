package mysql

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	defaultMySQLPort       = 3306
	defaultQueryTimeout    = 15 * time.Second
	defaultConnMaxIdleTime = 5 * time.Second
	defaultConnMaxLifetime = 2 * time.Minute
	maxOpenConns           = 1
)

var (
	_ scanner.EngineScanner                = (*Scanner)(nil)
	_ scanner.SingleSessionDatabaseScanner = (*Scanner)(nil)
	_ scanner.ReadOnlyQueryExecutor        = (*Scanner)(nil)
	_ scanner.ReadOnlyQueryStreamer        = (*Scanner)(nil)
)

type dbOpener func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error)

// Scanner implements scanner.EngineScanner for MySQL (5.7–8.4+) and MariaDB (10.6–11+).
type Scanner struct {
	engine storage.EngineKind
	openDB dbOpener
	now    func() time.Time
}

// New creates a pure-Go MySQL or MariaDB EngineScanner backed by go-sql-driver/mysql.
func New(engine storage.EngineKind) *Scanner {
	if engine != storage.EngineMariaDB {
		engine = storage.EngineMySQL
	}
	return &Scanner{
		engine: engine,
		openDB: defaultOpenDB,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func newWithOpener(engine storage.EngineKind, openDB dbOpener) *Scanner {
	if engine != storage.EngineMariaDB {
		engine = storage.EngineMySQL
	}
	return &Scanner{
		engine: engine,
		openDB: openDB,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func (s *Scanner) utcNow() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// EngineType returns storage.EngineMySQL or storage.EngineMariaDB.
func (s *Scanner) EngineType() storage.EngineKind {
	if s.engine == storage.EngineMariaDB {
		return storage.EngineMariaDB
	}
	return storage.EngineMySQL
}

// BuildConfig builds a pure-Go go-sql-driver/mysql Config with strict read-only transport
// defaults (MultiStatements=false, AllowAllFiles=false, per-connection TLS without global registry).
func BuildConfig(cfg scanner.ServerConfig, dbOverride string) (*mysqldriver.Config, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return nil, errors.New("mysql host is required")
	}

	port := cfg.Port
	if port <= 0 {
		port = defaultMySQLPort
	}

	authMode := cfg.AuthMode
	if authMode == "" {
		authMode = storage.AuthSQL
	}
	if authMode != storage.AuthSQL {
		return nil, fmt.Errorf("unsupported mysql auth_mode %q", cfg.AuthMode)
	}

	user := strings.TrimSpace(cfg.Username)
	if user == "" {
		return nil, errors.New("mysql username is required")
	}

	targetDB := strings.TrimSpace(dbOverride)
	if targetDB == "" {
		targetDB = strings.TrimSpace(cfg.DefaultDB)
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultQueryTimeout
	}

	mc := mysqldriver.NewConfig()
	mc.User = user
	mc.Passwd = cfg.Password
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	mc.DBName = targetDB
	mc.ParseTime = true
	mc.MultiStatements = false
	mc.AllowAllFiles = false
	mc.AllowCleartextPasswords = false
	mc.Timeout = timeout
	mc.ReadTimeout = timeout
	mc.WriteTimeout = timeout
	mc.ConnectionAttributes = "program_name:TejonMap_RO"

	tlsMode := cfg.TLSMode
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}
	switch tlsMode {
	case storage.TLSDisable:
		mc.TLSConfig = "false"
		mc.TLS = nil
	case storage.TLSTrue:
		mc.TLSConfig = ""
		if cfg.TrustServerCert {
			mc.TLS = &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // Explicit user opt-in via TrustServerCert when strict policy is off.
				MinVersion:         tls.VersionTLS12,
			}
		} else {
			mc.TLS = &tls.Config{
				ServerName: host,
				MinVersion: tls.VersionTLS12,
			}
		}
	case storage.TLSStrict:
		mc.TLSConfig = ""
		mc.TLS = &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		}
	default:
		return nil, fmt.Errorf("unsupported mysql tls_mode %q", tlsMode)
	}

	return mc, nil
}

func defaultOpenDB(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
	mc, err := BuildConfig(cfg, dbName)
	if err != nil {
		return nil, err
	}
	serverTimeout := mc.ReadTimeout
	if serverTimeout <= 0 {
		serverTimeout = defaultQueryTimeout
	}
	// Give the server margin to return its own timeout error (3024/1969) before client ReadTimeout drops the socket.
	mc.ReadTimeout = serverTimeout + 2*time.Second

	connector, err := mysqldriver.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("create mysql connector: %w", err)
	}
	guarded := &sessionGuardConnector{
		inner:   connector,
		timeout: serverTimeout,
	}
	db := sql.OpenDB(guarded)
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	db.SetConnMaxIdleTime(defaultConnMaxIdleTime)
	db.SetConnMaxLifetime(defaultConnMaxLifetime)
	return db, nil
}

type sessionGuardConnector struct {
	inner   driver.Connector
	timeout time.Duration
}

func (c *sessionGuardConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if warn, err := configureReadOnlySessionWithWarning(ctx, conn, c.timeout); err != nil {
		_ = conn.Close()
		return nil, err
	} else if warn != "" {
		log.Printf("mysql: %s", scanner.SanitizeSecrets(warn))
	}
	return conn, nil
}

func (c *sessionGuardConnector) Driver() driver.Driver {
	return c.inner.Driver()
}

func isVersionAtLeast(ver serverVersionInfo, major, minor, patch int) bool {
	if ver.major != major {
		return ver.major > major
	}
	if ver.minor != minor {
		return ver.minor > minor
	}
	return ver.patch >= patch
}

func isMySQLErrorCode(err error, code uint16) bool {
	var myErr *mysqldriver.MySQLError
	return errors.As(err, &myErr) && myErr.Number == code
}

func supportsMySQLMaxExecutionTime(ver serverVersionInfo) bool {
	if ver.isMariaDB {
		return false
	}
	if isVersionAtLeast(ver, 5, 7, 8) {
		return true
	}
	// Aurora MySQL 2.x (5.7.mysql_aurora.2.x) is MySQL 5.7.12+ and Aurora 3.x (8.0.mysql_aurora.3.x) is 8.0.23+.
	return ver.isAurora && (ver.major > 5 || (ver.major == 5 && ver.minor >= 7))
}

// configureReadOnlySession sets server-side statement timeout and session read-only mode
// after connecting (without Config.Params, which fails on unknown variables in older servers).
func configureReadOnlySession(ctx context.Context, conn driver.Conn, timeout time.Duration) error {
	warn, err := configureReadOnlySessionWithWarning(ctx, conn, timeout)
	if warn != "" {
		log.Printf("mysql: %s", scanner.SanitizeSecrets(warn))
	}
	return err
}

func configureReadOnlySessionWithWarning(ctx context.Context, conn driver.Conn, timeout time.Duration) (string, error) {
	queryer, okQ := conn.(driver.QueryerContext)
	execer, okE := conn.(driver.ExecerContext)
	if !okQ || !okE {
		return "", nil
	}

	verStr, err := queryConnSingleString(ctx, queryer, "SELECT @@version")
	if err != nil {
		return "", fmt.Errorf("query mysql session version: %w", err)
	}
	ver := parseServerVersion(verStr, "")

	var warning string
	if timeout > 0 {
		if supportsMySQLMaxExecutionTime(ver) {
			ms := timeout.Milliseconds()
			if ms < 1 {
				ms = 1
			}
			if _, err := execer.ExecContext(ctx, fmt.Sprintf("SET SESSION max_execution_time = %d", ms), nil); err != nil {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				if errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) {
					return "", fmt.Errorf("set mysql max_execution_time: %w", err)
				}
				if !isMySQLErrorCode(err, 1193) {
					warning = fmt.Sprintf("optional SET SESSION max_execution_time = %d skipped: %v", ms, err)
				}
			}
		} else if ver.isMariaDB && isVersionAtLeast(ver, 10, 1, 1) {
			sec := timeout.Seconds()
			if sec < 0.001 {
				sec = 0.001
			}
			if _, err := execer.ExecContext(ctx, fmt.Sprintf("SET SESSION max_statement_time = %.3f", sec), nil); err != nil {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				if errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) {
					return "", fmt.Errorf("set mariadb max_statement_time: %w", err)
				}
				if !isMySQLErrorCode(err, 1193) {
					warning = fmt.Sprintf("optional SET SESSION max_statement_time = %.3f skipped: %v", sec, err)
				}
			}
		}
	}

	if _, err := execer.ExecContext(ctx, "SET SESSION transaction_read_only = 1", nil); err != nil {
		if isMySQLErrorCode(err, 1193) {
			if _, fbErr := execer.ExecContext(ctx, "SET SESSION tx_read_only = 1", nil); fbErr != nil && !isMySQLErrorCode(fbErr, 1193) {
				return warning, fmt.Errorf("set mysql tx_read_only: %w", fbErr)
			}
		} else {
			return warning, fmt.Errorf("set mysql transaction_read_only: %w", err)
		}
	}
	return warning, nil
}

func queryConnSingleString(ctx context.Context, queryer driver.QueryerContext, query string) (string, error) {
	rows, err := queryer.QueryContext(ctx, query, nil)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	vals := make([]driver.Value, len(rows.Columns()))
	if err := rows.Next(vals); err != nil {
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		return "", err
	}
	switch v := vals[0].(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprint(v), nil
	}
}

func (s *Scanner) openReadOnly(cfg scanner.ServerConfig, dbName string) (*scanner.ReadOnlyDB, error) {
	db, err := s.openDB(cfg, dbName)
	if err != nil {
		return nil, err
	}
	return scanner.WrapReadOnlyDBForEngine(db, s.EngineType()), nil
}

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, defaultQueryTimeout)
}

func effectiveServerKey(cfg scanner.ServerConfig) string {
	if strings.TrimSpace(cfg.ID) != "" {
		return strings.TrimSpace(cfg.ID)
	}
	port := cfg.Port
	if port <= 0 {
		port = defaultMySQLPort
	}
	return fmt.Sprintf("%s:%d", strings.ToLower(strings.TrimSpace(cfg.Host)), port)
}

func makeStableID(prefix string, parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(strings.ToLower(strings.TrimSpace(p))))
		h.Write([]byte{0})
	}
	return prefix + "-" + hex.EncodeToString(h.Sum(nil))[:16]
}

func makeStableIDExact(prefix string, parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(strings.TrimSpace(p)))
		h.Write([]byte{0})
	}
	return prefix + "-" + hex.EncodeToString(h.Sum(nil))[:16]
}

func hashStrings(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func quoteMySQLIdent(ident string) string {
	return "`" + strings.ReplaceAll(ident, "`", "``") + "`"
}

func objectMapKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
