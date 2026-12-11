package mysql

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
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
	connector, err := mysqldriver.NewConnector(mc)
	if err != nil {
		return nil, fmt.Errorf("create mysql connector: %w", err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	db.SetConnMaxIdleTime(defaultConnMaxIdleTime)
	db.SetConnMaxLifetime(defaultConnMaxLifetime)
	return db, nil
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
