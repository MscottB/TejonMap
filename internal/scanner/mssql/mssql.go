package mssql

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	mssqlDriver "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	defaultQueryTimeout    = 15 * time.Second
	defaultRetryDelay      = 600 * time.Millisecond
	defaultConnMaxIdleTime = 5 * time.Second
	defaultConnMaxLifetime = 2 * time.Minute
	defaultAppName         = "TejonMap_RO"
	maxOpenConns           = 1
)

var (
	_ scanner.EngineScanner                = (*Scanner)(nil)
	_ scanner.SingleSessionDatabaseScanner = (*Scanner)(nil)
)

type dbOpener func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error)

// Scanner implements scanner.EngineScanner for Microsoft SQL Server (2008 R2+).
type Scanner struct {
	openDB     dbOpener
	now        func() time.Time
	retryDelay time.Duration
}

// New creates a SQL Server EngineScanner backed by go-mssqldb.
func New() *Scanner {
	return &Scanner{
		openDB: defaultOpenDB,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func newWithOpener(openDB dbOpener) *Scanner {
	return &Scanner{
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

// EngineType returns storage.EngineMSSQL.
func (s *Scanner) EngineType() storage.EngineKind {
	return storage.EngineMSSQL
}

func defaultOpenDB(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
	targetCfg := cfg
	if strings.TrimSpace(dbName) != "" {
		targetCfg.DefaultDB = strings.TrimSpace(dbName)
	}
	dsn, err := BuildDSN(targetCfg)
	if err != nil {
		return nil, err
	}

	var db *sql.DB
	if targetCfg.TLSMode == storage.TLSLegacyTLS10 {
		msCfg, err := msdsn.Parse(dsn)
		if err != nil {
			return nil, fmt.Errorf("parse mssql dsn: %w", err)
		}
		if msCfg.TLSConfig == nil {
			msCfg.TLSConfig = &tls.Config{
				ServerName:                  msCfg.Host,
				InsecureSkipVerify:          msCfg.TrustServerCertificate,
				DynamicRecordSizingDisabled: true,
				MinVersion:                  tls.VersionTLS10,
			}
		} else if msCfg.TLSConfig.MinVersion == 0 || msCfg.TLSConfig.MinVersion > tls.VersionTLS10 {
			msCfg.TLSConfig.MinVersion = tls.VersionTLS10
		}
		db = sql.OpenDB(mssqlDriver.NewConnectorConfig(msCfg))
	} else {
		db, err = sql.Open("sqlserver", dsn)
		if err != nil {
			return nil, fmt.Errorf("open mssql: %w", err)
		}
	}

	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	db.SetConnMaxIdleTime(defaultConnMaxIdleTime)
	db.SetConnMaxLifetime(defaultConnMaxLifetime)
	return db, nil
}

// BuildDSN builds a read-only SQL Server ADO connection string supporting SQL auth,
// Windows SSPI, Windows NTLM, named instances, and legacy TLS 1.0.
func BuildDSN(cfg scanner.ServerConfig) (string, error) {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return "", errors.New("mssql host is required")
	}
	if inst := strings.TrimSpace(cfg.InstanceName); inst != "" && !strings.Contains(host, `\`) {
		host = host + `\` + inst
	}

	dbName := strings.TrimSpace(cfg.DefaultDB)
	if dbName == "" {
		// go-mssqldb requires a non-empty database whenever ApplicationIntent=ReadOnly is set.
		dbName = "master"
	}

	parts := []string{
		"server=" + quoteADOValue(host),
		"database=" + quoteADOValue(dbName),
	}
	if cfg.Port > 0 {
		parts = append(parts, fmt.Sprintf("port=%d", cfg.Port))
	}

	authMode := cfg.AuthMode
	if authMode == "" {
		authMode = storage.AuthSQL
	}
	user := strings.TrimSpace(cfg.Username)
	switch authMode {
	case storage.AuthSQL:
		if user == "" {
			return "", errors.New("mssql sql auth requires username")
		}
		parts = append(parts, "user id="+quoteADOValue(user))
		parts = append(parts, "password="+quoteADOValue(cfg.Password))
	case storage.AuthWindowsSSPI:
		if user != "" {
			parts = append(parts, "user id="+quoteADOValue(user))
			parts = append(parts, "password="+quoteADOValue(cfg.Password))
		}
		parts = append(parts, "authenticator=winsspi")
	case storage.AuthWindowsNTLM:
		if !strings.Contains(user, `\`) {
			return "", errors.New(`mssql windows_ntlm username must use DOMAIN\user format`)
		}
		parts = append(parts, "user id="+quoteADOValue(user))
		parts = append(parts, "password="+quoteADOValue(cfg.Password))
		parts = append(parts, "authenticator=ntlm")
	default:
		return "", fmt.Errorf("unsupported mssql auth_mode %q", cfg.AuthMode)
	}

	parts = append(parts,
		"app name="+defaultAppName,
		"ApplicationIntent=ReadOnly",
	)

	tlsMode := cfg.TLSMode
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}
	switch tlsMode {
	case storage.TLSDisable:
		parts = append(parts, "encrypt=disable")
	case storage.TLSTrue:
		parts = append(parts,
			"encrypt=true",
			fmt.Sprintf("TrustServerCertificate=%t", cfg.TrustServerCert),
		)
	case storage.TLSStrict:
		parts = append(parts,
			"encrypt=strict",
			"TrustServerCertificate=false",
		)
	case storage.TLSLegacyTLS10:
		parts = append(parts,
			"encrypt=true",
			fmt.Sprintf("TrustServerCertificate=%t", cfg.TrustServerCert),
			"tlsmin=1.0",
		)
	default:
		return "", fmt.Errorf("unsupported mssql tls_mode %q", cfg.TLSMode)
	}

	dialSecs := int(defaultQueryTimeout.Seconds())
	if cfg.Timeout > 0 {
		dialSecs = int(cfg.Timeout.Seconds())
		if dialSecs < 1 {
			dialSecs = 1
		}
	}
	parts = append(parts, fmt.Sprintf("dial timeout=%d", dialSecs))

	return strings.Join(parts, ";"), nil
}

func quoteADOValue(val string) string {
	if val == "" {
		return ""
	}
	needsQuote := strings.ContainsAny(val, `;"{}`) ||
		strings.HasPrefix(val, " ") ||
		strings.HasSuffix(val, " ")
	if !needsQuote {
		return val
	}
	return `"` + strings.ReplaceAll(val, `"`, `""`) + `"`
}

// ParseProductVersion extracts major and minor integer versions from SQL Server ProductVersion
// strings such as "10.50.6000.34" or "15.0.2000.5".
func ParseProductVersion(ver string) (major int, minor int) {
	trimmed := strings.TrimSpace(ver)
	if trimmed == "" {
		return 0, 0
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) >= 1 {
		if v, err := strconv.Atoi(strings.TrimSpace(parts[0])); err == nil {
			major = v
		}
	}
	if len(parts) >= 2 {
		if v, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
			minor = v
		}
	}
	return major, minor
}

func (s *Scanner) openReadOnly(cfg scanner.ServerConfig, dbName string) (*scanner.ReadOnlyDB, error) {
	db, err := s.openDB(cfg, dbName)
	if err != nil {
		return nil, err
	}
	return scanner.WrapReadOnlyDBForEngine(db, storage.EngineMSSQL), nil
}

func withQueryTimeoutDuration(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, timeout)
}

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return withQueryTimeoutDuration(ctx, defaultQueryTimeout)
}

func (s *Scanner) effectiveRetryDelay() time.Duration {
	if s.retryDelay < 0 {
		return 0
	}
	if s.retryDelay == 0 {
		return defaultRetryDelay
	}
	return s.retryDelay
}

func isTransientMSSQLScanError(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "context deadline exceeded") ||
		strings.Contains(low, "lock request time out") ||
		strings.Contains(low, "(1222)")
}

func (s *Scanner) retryTransient(ctx context.Context, fn func(attempt int) error) error {
	err := fn(0)
	if !isTransientMSSQLScanError(ctx, err) {
		return err
	}
	delay := s.effectiveRetryDelay()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return fn(1)
}

func effectiveDBName(dbName string) string {
	trimmed := strings.TrimSpace(dbName)
	if trimmed == "" {
		return "master"
	}
	return trimmed
}

func effectiveServerKey(cfg scanner.ServerConfig) string {
	if strings.TrimSpace(cfg.ID) != "" {
		return strings.TrimSpace(cfg.ID)
	}
	return strings.TrimSpace(cfg.Host)
}

func quoteTSQLIdent(ident string) string {
	return "[" + strings.ReplaceAll(ident, "]", "]]") + "]"
}

func escapeTSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func objectMapKey(schemaName, name string) string {
	return strings.TrimSpace(schemaName) + "." + strings.TrimSpace(name)
}

func columnMapKey(schemaName, tableName, colName string) string {
	return strings.TrimSpace(schemaName) + "." + strings.TrimSpace(tableName) + "." + strings.TrimSpace(colName)
}

func makeStableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}

func hashStrings(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func mapMSSQLObjectType(typeCode string) string {
	switch strings.ToUpper(strings.TrimSpace(typeCode)) {
	case "U":
		return "table"
	case "V":
		return "view"
	case "SN":
		return "synonym"
	default:
		return strings.ToLower(strings.TrimSpace(typeCode))
	}
}

func mapMSSQLRoutineType(typeCode string) string {
	switch strings.ToUpper(strings.TrimSpace(typeCode)) {
	case "P":
		return "procedure"
	case "FN", "IF", "TF":
		return "function"
	case "TR":
		return "trigger"
	default:
		return strings.ToLower(strings.TrimSpace(typeCode))
	}
}

func formatMSSQLType(typeName string, maxLen, precision, scale int) string {
	lower := strings.ToLower(strings.TrimSpace(typeName))
	switch lower {
	case "varchar", "char", "varbinary", "binary":
		if maxLen == -1 {
			return lower + "(max)"
		}
		if maxLen > 0 {
			return fmt.Sprintf("%s(%d)", lower, maxLen)
		}
	case "nvarchar", "nchar":
		if maxLen == -1 {
			return lower + "(max)"
		}
		if maxLen > 0 {
			return fmt.Sprintf("%s(%d)", lower, maxLen/2)
		}
	case "decimal", "numeric":
		if precision > 0 {
			return fmt.Sprintf("%s(%d,%d)", lower, precision, scale)
		}
	case "datetime2", "datetimeoffset", "time":
		if scale >= 0 {
			return fmt.Sprintf("%s(%d)", lower, scale)
		}
	}
	return lower
}

func extractHostFromDataSource(ds string) string {
	trimmed := strings.TrimSpace(ds)
	if trimmed == "" {
		return ""
	}
	// Strip optional protocol prefix (e.g., "tcp:10.0.0.50,1433") and port suffix (",1433").
	trimmed = strings.TrimPrefix(strings.TrimPrefix(trimmed, "tcp:"), "TCP:")
	if idx := strings.IndexByte(trimmed, ','); idx > 0 {
		trimmed = trimmed[:idx]
	}
	return strings.TrimSpace(trimmed)
}

func parseSynonymTarget(baseObj string) (host string, db string) {
	parts := splitDotParts(baseObj)
	switch len(parts) {
	case 4:
		return parts[0], parts[1]
	case 3:
		return "", parts[0]
	default:
		return "", ""
	}
}

func splitDotParts(s string) []string {
	var parts []string
	var cur strings.Builder
	inBracket := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '[' {
			inBracket = true
			continue
		}
		if ch == ']' {
			if i+1 < len(s) && s[i+1] == ']' {
				cur.WriteByte(']')
				i++
				continue
			}
			inBracket = false
			continue
		}
		if ch == '.' && !inBracket {
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	parts = append(parts, strings.TrimSpace(cur.String()))
	return parts
}
