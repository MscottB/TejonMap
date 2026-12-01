package mssql

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	mssqlDriver "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	defaultQueryTimeout = 15 * time.Second
	defaultAppName      = "TejonMap_RO"
	maxOpenConns        = 2
)

var _ scanner.EngineScanner = (*Scanner)(nil)

type dbOpener func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error)

// Scanner implements scanner.EngineScanner for Microsoft SQL Server (2008 R2+).
type Scanner struct {
	openDB dbOpener
	now    func() time.Time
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
		tlsMode = storage.TLSDisable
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

	if cfg.Timeout > 0 {
		secs := int(cfg.Timeout.Seconds())
		if secs < 1 {
			secs = 1
		}
		parts = append(parts, fmt.Sprintf("dial timeout=%d", secs))
	}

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

// TestAndAudit checks connectivity, SQL Server version/edition, server-level privileges,
// and default_db privileges, returning an AuditReport with amber > red > green precedence.
func (s *Scanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	ro, err := s.openReadOnly(cfg, cfg.DefaultDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	report, _, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	srvIssues, srvWarnings, err := s.auditServerPrivileges(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	report.Issues = append(report.Issues, srvIssues...)
	report.Warnings = append(report.Warnings, srvWarnings...)

	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, effectiveDBName(cfg.DefaultDB))
	if err != nil {
		return scanner.AuditReport{}, err
	}
	report.Issues = append(report.Issues, dbIssues...)
	report.Warnings = append(report.Warnings, dbWarnings...)

	report.Status = computeAuditStatus(report.Issues)
	report.RecommendedROScript = s.GenerateReadOnlyScript(cfg, report)
	return report, nil
}

// AuditDatabase runs the read-only privilege audit against a specific database dbName.
func (s *Scanner) AuditDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.AuditReport, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	report, _, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, targetDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	report.Issues = append(report.Issues, dbIssues...)
	report.Warnings = append(report.Warnings, dbWarnings...)

	report.Status = computeAuditStatus(report.Issues)

	scriptCfg := cfg
	scriptCfg.DefaultDB = targetDB
	report.RecommendedROScript = s.GenerateReadOnlyScript(scriptCfg, report)
	return report, nil
}

// GenerateReadOnlyScript produces a least-privilege SQL Server T-SQL setup script
// adapted to the detected engine major version (omitting CONNECT ANY DATABASE for < 2014).
func (s *Scanner) GenerateReadOnlyScript(cfg scanner.ServerConfig, report scanner.AuditReport) string {
	loginName := strings.TrimSpace(cfg.Username)
	if loginName == "" {
		loginName = "tejonmap_ro"
	}
	quotedLogin := quoteTSQLIdent(loginName)
	targetDB := effectiveDBName(cfg.DefaultDB)
	quotedDB := quoteTSQLIdent(targetDB)

	var b strings.Builder
	b.WriteString("-- TejonMap least-privilege read-only setup for SQL Server\n")
	if report.EngineVersion != "" {
		fmt.Fprintf(&b, "-- Target SQL Server version: %s (major %d)\n", report.EngineVersion, report.EngineMajorVersion)
	}
	b.WriteString("USE [master];\n")
	if cfg.AuthMode == storage.AuthWindowsSSPI || cfg.AuthMode == storage.AuthWindowsNTLM {
		fmt.Fprintf(&b, "CREATE LOGIN %s FROM WINDOWS;\n", quotedLogin)
	} else {
		fmt.Fprintf(&b, "CREATE LOGIN %s WITH PASSWORD = N'<CHANGE_ME_STRONG_PASSWORD>', CHECK_POLICY = ON;\n", quotedLogin)
	}
	fmt.Fprintf(&b, "GRANT VIEW SERVER STATE TO %s;\n", quotedLogin)
	fmt.Fprintf(&b, "GRANT VIEW ANY DEFINITION TO %s;\n", quotedLogin)

	if report.EngineMajorVersion == 0 || report.EngineMajorVersion >= 12 {
		fmt.Fprintf(&b, "GRANT CONNECT ANY DATABASE TO %s;\n", quotedLogin)
	} else {
		b.WriteString("-- SQL Server pre-2014 (major < 12): create user and GRANT CONNECT per target database.\n")
	}

	fmt.Fprintf(&b, "\nUSE %s;\n", quotedDB)
	fmt.Fprintf(&b, "CREATE USER %s FOR LOGIN %s;\n", quotedLogin, quotedLogin)
	fmt.Fprintf(&b, "GRANT CONNECT TO %s;\n", quotedLogin)
	fmt.Fprintf(&b, "GRANT VIEW DEFINITION TO %s;\n", quotedLogin)

	b.WriteString("\n-- Optional (for SQL Agent job step inspection):\n")
	b.WriteString("USE [msdb];\n")
	fmt.Fprintf(&b, "CREATE USER %s FOR LOGIN %s;\n", quotedLogin, quotedLogin)
	fmt.Fprintf(&b, "EXEC sp_addrolemember N'SQLAgentReaderRole', N'%s';\n", escapeTSQLString(loginName))

	if report.Status == storage.AuditAmber {
		b.WriteString("\n-- Remediation for detected excessive privileges:\n")
		for _, issue := range report.Issues {
			if issue.Severity == string(storage.AuditAmber) {
				fmt.Fprintf(&b, "-- Review and revoke: %s (%s)\n", issue.Message, issue.Detail)
			}
		}
	}
	return b.String()
}

// ListDatabases enumerates all databases on the server, marking offline or inaccessible ones
// with Accessible = false without failing the scan.
func (s *Scanner) ListDatabases(ctx context.Context, cfg scanner.ServerConfig) ([]scanner.DatabaseInfo, error) {
	ro, err := s.openReadOnly(cfg, cfg.DefaultDB)
	if err != nil {
		return nil, err
	}
	defer ro.Close()
	return s.listDatabasesWithDB(ctx, ro)
}

func (s *Scanner) listDatabasesWithDB(ctx context.Context, ro *scanner.ReadOnlyDB) ([]scanner.DatabaseInfo, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDatabases)
	if err != nil {
		return nil, fmt.Errorf("list mssql databases: %w", err)
	}
	defer rows.Close()

	var out []scanner.DatabaseInfo
	for rows.Next() {
		var (
			name, state, owner, collation, recovery string
			accessible                              bool
			sizeMB                                  float64
			compatLevel                             int
		)
		if err := rows.Scan(&name, &state, &accessible, &owner, &collation, &sizeMB, &compatLevel, &recovery); err != nil {
			return nil, fmt.Errorf("scan mssql database row: %w", err)
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"compatibility_level": compatLevel,
			"recovery_model":      recovery,
		})
		out = append(out, scanner.DatabaseInfo{
			Name:         name,
			State:        state,
			Accessible:   accessible,
			Owner:        owner,
			Collation:    collation,
			SizeMB:       sizeMB,
			MetadataJSON: string(metaBytes),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mssql databases: %w", err)
	}
	return out, nil
}

// ScanServerMeta extracts databases, server principals/roles/permissions, linked servers,
// active sessions, and SQL Agent job steps (degrading gracefully on msdb/DMV denials).
func (s *Scanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	ro, err := s.openReadOnly(cfg, cfg.DefaultDB)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	defer ro.Close()

	var meta scanner.ServerMeta
	serverKey := effectiveServerKey(cfg)

	dbs, err := s.listDatabasesWithDB(ctx, ro)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	meta.Databases = dbs

	principalMap := make(map[int]string)
	if err := s.scanServerPrincipals(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("server principals skipped: %v", err))
	}
	if err := s.scanServerMemberships(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("server memberships skipped: %v", err))
	}
	if err := s.scanServerPermissions(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("server permissions skipped: %v", err))
	}
	if err := s.scanLinkedServers(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("linked servers skipped: %v", err))
	}
	if err := s.scanSessions(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("active sessions skipped: %v", err))
	}
	if err := s.scanAgentJobSteps(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("msdb SQL Agent job steps skipped: %v", err))
	}

	return meta, nil
}

// ScanDatabase extracts tables, views, synonyms, columns (with MS_Description and CHECKs),
// foreign keys, routines, code references, and database-level principals/permissions.
func (s *Scanner) ScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.DatabaseSnapshot, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()

	var snap scanner.DatabaseSnapshot
	serverKey := effectiveServerKey(cfg)
	now := time.Now().UTC().Format(time.RFC3339)

	objIDs, err := s.scanDBObjects(ctx, ro, serverKey, targetDB, now, &snap)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBColumnsAndChecks(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBForeignKeys(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBRoutinesAndParams(ctx, ro, serverKey, targetDB, now, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBSynonyms(ctx, ro, cfg.ID, serverKey, targetDB, &snap); err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("synonyms skipped: %v", err))
	}

	dbPrincipalMap := make(map[int]string)
	if err := s.scanDBPrincipals(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database principals skipped: %v", err))
	}
	if err := s.scanDBRoleMembers(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database role memberships skipped: %v", err))
	}
	if err := s.scanDBPermissions(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions skipped: %v", err))
	}

	return snap, nil
}

func (s *Scanner) openReadOnly(cfg scanner.ServerConfig, dbName string) (*scanner.ReadOnlyDB, error) {
	db, err := s.openDB(cfg, dbName)
	if err != nil {
		return nil, err
	}
	return scanner.WrapReadOnlyDB(db), nil
}

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, defaultQueryTimeout)
}

func (s *Scanner) readServerVersion(ctx context.Context, ro *scanner.ReadOnlyDB) (scanner.AuditReport, string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var ver, edition, loginName string
	if err := ro.QueryRowContext(qCtx, queryServerVersion).Scan(&ver, &edition, &loginName); err != nil {
		return scanner.AuditReport{}, "", fmt.Errorf("query mssql server version: %w", err)
	}
	major, _ := ParseProductVersion(ver)
	return scanner.AuditReport{
		EngineVersion:      strings.TrimSpace(ver),
		EngineMajorVersion: major,
		EngineEdition:      strings.TrimSpace(edition),
	}, strings.TrimSpace(loginName), nil
}

func (s *Scanner) auditServerPrivileges(ctx context.Context, ro *scanner.ReadOnlyDB) ([]scanner.AuditIssue, []string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		sysadmin, serveradmin, securityadmin, dbcreator, bulkadmin int
		viewServerState, viewAnyDef                                int
	)
	if err := ro.QueryRowContext(qCtx, queryServerAudit).Scan(
		&sysadmin, &serveradmin, &securityadmin, &dbcreator, &bulkadmin,
		&viewServerState, &viewAnyDef,
	); err != nil {
		return nil, nil, fmt.Errorf("audit mssql server privileges: %w", err)
	}

	var issues []scanner.AuditIssue
	for _, r := range []struct {
		name string
		flag int
	}{
		{"sysadmin", sysadmin},
		{"serveradmin", serveradmin},
		{"securityadmin", securityadmin},
		{"dbcreator", dbcreator},
		{"bulkadmin", bulkadmin},
	} {
		if r.flag == 1 {
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_SERVER_ROLE",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Login belongs to privileged server role %q", r.name),
				Detail:   "TejonMap recommends a dedicated read-only login without server-admin roles.",
			})
		}
	}

	if viewServerState != 1 {
		issues = append(issues, scanner.AuditIssue{
			Code:     "MISSING_VIEW_SERVER_STATE",
			Severity: string(storage.AuditRed),
			Message:  "Missing VIEW SERVER STATE server permission",
			Detail:   "Required to inspect active client sessions and connection bridges.",
		})
	}
	if viewAnyDef != 1 {
		issues = append(issues, scanner.AuditIssue{
			Code:     "MISSING_VIEW_ANY_DEFINITION",
			Severity: string(storage.AuditRed),
			Message:  "Missing VIEW ANY DEFINITION server permission",
			Detail:   "Required to read server-wide object, routine, and linked server definitions.",
		})
	}

	return issues, nil, nil
}

func (s *Scanner) auditDBPrivileges(ctx context.Context, ro *scanner.ReadOnlyDB, dbName string) ([]scanner.AuditIssue, []string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		dbOwner, dbDatawriter, dbDDLAdmin, dbSecurityAdmin, dbAccessAdmin int
		viewDef, canInsert, canUpdate, canDelete, canAlter                int
	)
	if err := ro.QueryRowContext(qCtx, queryDatabaseAudit).Scan(
		&dbOwner, &dbDatawriter, &dbDDLAdmin, &dbSecurityAdmin, &dbAccessAdmin,
		&viewDef, &canInsert, &canUpdate, &canDelete, &canAlter,
	); err != nil {
		return nil, nil, fmt.Errorf("audit mssql database %q privileges: %w", dbName, err)
	}

	var issues []scanner.AuditIssue
	hasRoleAmber := false
	for _, r := range []struct {
		name string
		flag int
	}{
		{"db_owner", dbOwner},
		{"db_datawriter", dbDatawriter},
		{"db_ddladmin", dbDDLAdmin},
		{"db_securityadmin", dbSecurityAdmin},
		{"db_accessadmin", dbAccessAdmin},
	} {
		if r.flag == 1 {
			hasRoleAmber = true
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_DB_ROLE",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("User belongs to write/admin role %q in %s", r.name, dbName),
				Detail:   "Use a dedicated read-only user with CONNECT and VIEW DEFINITION only.",
			})
		}
	}

	if !hasRoleAmber {
		for _, p := range []struct {
			name string
			flag int
		}{
			{"INSERT", canInsert},
			{"UPDATE", canUpdate},
			{"DELETE", canDelete},
			{"ALTER", canAlter},
		} {
			if p.flag == 1 {
				issues = append(issues, scanner.AuditIssue{
					Code:     "EXCESSIVE_DB_PERMISSION",
					Severity: string(storage.AuditAmber),
					Message:  fmt.Sprintf("User holds %s permission in %s", p.name, dbName),
					Detail:   "Revoke write/DDL permissions for least-privilege scanning.",
				})
			}
		}
	}

	if viewDef != 1 {
		issues = append(issues, scanner.AuditIssue{
			Code:     "MISSING_VIEW_DEFINITION",
			Severity: string(storage.AuditRed),
			Message:  fmt.Sprintf("Missing VIEW DEFINITION permission in %s", dbName),
			Detail:   "Required to inspect tables, columns, routines, and constraints.",
		})
	}

	return issues, nil, nil
}

func computeAuditStatus(issues []scanner.AuditIssue) storage.AuditStatus {
	hasAmber := false
	hasRed := false
	for _, iss := range issues {
		switch iss.Severity {
		case string(storage.AuditAmber):
			hasAmber = true
		case string(storage.AuditRed):
			hasRed = true
		}
	}
	if hasAmber {
		return storage.AuditAmber
	}
	if hasRed {
		return storage.AuditRed
	}
	return storage.AuditGreen
}

func (s *Scanner) scanServerPrincipals(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerPrincipals)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			pid                    int
			name, typeDesc         string
			isDisabled, isSysadmin bool
		)
		if err := rows.Scan(&pid, &name, &typeDesc, &isDisabled, &isSysadmin); err != nil {
			return err
		}
		id := makeStableID("sprin", serverKey, strconv.Itoa(pid), name)
		principalMap[pid] = id
		meta.Principals = append(meta.Principals, storage.PrincipalRecord{
			ID:                    id,
			ServerID:              serverID,
			Name:                  name,
			PrincipalType:         typeDesc,
			IsSuperuserOrSysadmin: isSysadmin,
			IsDisabled:            isDisabled,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanServerMemberships(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerRoleMembers)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var memberPID, rolePID int
		if err := rows.Scan(&memberPID, &rolePID); err != nil {
			return err
		}
		memberID := principalMap[memberPID]
		roleID := principalMap[rolePID]
		if memberID == "" || roleID == "" {
			continue
		}
		meta.Memberships = append(meta.Memberships, storage.MembershipRecord{
			ID:                makeStableID("smem", serverKey, memberID, roleID),
			ServerID:          serverID,
			MemberPrincipalID: memberID,
			RolePrincipalID:   roleID,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanServerPermissions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerPermissions)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			granteePID                              int
			classDesc, objName, permName, stateDesc string
		)
		if err := rows.Scan(&granteePID, &classDesc, &objName, &permName, &stateDesc); err != nil {
			return err
		}
		granteeID := principalMap[granteePID]
		if granteeID == "" {
			continue
		}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             makeStableID("sperm", serverKey, granteeID, classDesc, objName, permName, stateDesc),
			ServerID:       serverID,
			PrincipalID:    granteeID,
			ScopeType:      classDesc,
			ObjectName:     objName,
			PermissionName: permName,
			State:          stateDesc,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanLinkedServers(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryLinkedServers)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			name, product, provider, dataSource, catalog string
			dataAccess, rpcOut                           bool
		)
		if err := rows.Scan(&name, &product, &provider, &dataSource, &catalog, &dataAccess, &rpcOut); err != nil {
			return err
		}
		sanitizedTarget := scanner.SanitizeSecrets(dataSource)
		metaJSON, _ := json.Marshal(map[string]any{
			"product":             product,
			"data_access_enabled": dataAccess,
			"rpc_out_enabled":     rpcOut,
		})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("lnk", serverKey, name),
			SourceServerID: serverID,
			LinkType:       "linked_server",
			Name:           name,
			Provider:       provider,
			TargetRaw:      sanitizedTarget,
			TargetHost:     extractHostFromDataSource(sanitizedTarget),
			TargetDB:       catalog,
			MetadataJSON:   string(metaJSON),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanSessions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, querySessions)
	if err != nil {
		return err
	}
	defer rows.Close()

	capturedAt := s.utcNow().Format(time.RFC3339Nano)
	idx := 0
	for rows.Next() {
		var (
			dbName, loginName, clientHost, clientIP, appName string
			count                                            int
		)
		if err := rows.Scan(&dbName, &loginName, &clientHost, &clientIP, &appName, &count); err != nil {
			return err
		}
		idx++
		meta.Sessions = append(meta.Sessions, storage.SessionSnapshotRecord{
			ID:           makeStableID("sess", serverKey, capturedAt, dbName, loginName, clientHost, clientIP, appName, strconv.Itoa(idx)),
			ServerID:     serverID,
			CapturedAt:   capturedAt,
			DatabaseName: dbName,
			LoginName:    loginName,
			ClientHost:   clientHost,
			ClientIP:     clientIP,
			AppName:      appName,
			SessionCount: count,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanAgentJobSteps(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryAgentJobSteps)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			jobID, jobName, stepName, subsystem, dbName, command string
			enabled                                              bool
			stepID                                               int
		)
		if err := rows.Scan(&jobID, &jobName, &enabled, &stepID, &stepName, &subsystem, &dbName, &command); err != nil {
			return err
		}
		cleanCmd := scanner.SanitizeSecrets(command)
		metaJSON, _ := json.Marshal(map[string]any{
			"job_id":   jobID,
			"job_name": jobName,
			"step_id":  stepID,
			"enabled":  enabled,
		})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("jobstep", serverKey, jobID, strconv.Itoa(stepID)),
			SourceServerID: serverID,
			LinkType:       "job_step",
			Name:           fmt.Sprintf("%s / %s", jobName, stepName),
			Provider:       subsystem,
			TargetRaw:      cleanCmd,
			TargetDB:       dbName,
			MetadataJSON:   string(metaJSON),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBObjects(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) (map[string]string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBObjects)
	if err != nil {
		return nil, fmt.Errorf("scan mssql objects in %q: %w", dbName, err)
	}
	defer rows.Close()

	objIDs := make(map[string]string)
	for rows.Next() {
		var (
			schemaName, name, typeCode, desc string
			rowEst                           int64
			isEncrypted                      bool
		)
		if err := rows.Scan(&schemaName, &name, &typeCode, &rowEst, &desc, &isEncrypted); err != nil {
			return nil, fmt.Errorf("scan mssql object row: %w", err)
		}
		id := makeStableID("obj", serverKey, dbName, schemaName, name)
		objIDs[objectMapKey(schemaName, name)] = id
		objType := mapMSSQLObjectType(typeCode)
		snap.Objects = append(snap.Objects, storage.DBObjectRecord{
			ID:          id,
			SchemaName:  schemaName,
			Name:        name,
			ObjectType:  objType,
			RowEstimate: rowEst,
			Description: desc,
			IsEncrypted: isEncrypted,
			ContentHash: hashStrings(schemaName, name, objType, strconv.FormatInt(rowEst, 10), desc, strconv.FormatBool(isEncrypted)),
			LastSeenAt:  seenAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mssql objects: %w", err)
	}
	return objIDs, nil
}

func (s *Scanner) scanDBColumnsAndChecks(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBColumns)
	if err != nil {
		return fmt.Errorf("scan mssql columns in %q: %w", dbName, err)
	}
	defer rows.Close()

	colIndexByKey := make(map[string]int)
	for rows.Next() {
		var (
			schemaName, tableName, colName, dataType, defaultExpr, desc string
			ordinalPos, maxLen, precision, scale                        int
			isNullable, isPK                                            bool
		)
		if err := rows.Scan(&schemaName, &tableName, &ordinalPos, &colName, &dataType, &maxLen, &precision, &scale, &isNullable, &isPK, &defaultExpr, &desc); err != nil {
			return fmt.Errorf("scan mssql column row: %w", err)
		}
		objID := objIDs[objectMapKey(schemaName, tableName)]
		if objID == "" {
			objID = makeStableID("obj", serverKey, dbName, schemaName, tableName)
		}
		colID := makeStableID("col", serverKey, dbName, schemaName, tableName, colName)
		idx := len(snap.Columns)
		snap.Columns = append(snap.Columns, storage.ColumnRecord{
			ID:          colID,
			ObjectID:    objID,
			OrdinalPos:  ordinalPos,
			Name:        colName,
			DataType:    formatMSSQLType(dataType, maxLen, precision, scale),
			IsNullable:  isNullable,
			IsPK:        isPK,
			DefaultExpr: defaultExpr,
			Description: desc,
		})
		colIndexByKey[columnMapKey(schemaName, tableName, colName)] = idx
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate mssql columns: %w", err)
	}

	ccCtx, ccCancel := withQueryTimeout(ctx)
	defer ccCancel()
	ccRows, err := ro.QueryContext(ccCtx, queryDBCheckConstraints)
	if err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints in %q skipped: %v", dbName, err))
		return nil
	}
	defer ccRows.Close()

	for ccRows.Next() {
		var schemaName, tableName, colName, constraintName, def string
		if err := ccRows.Scan(&schemaName, &tableName, &colName, &constraintName, &def); err != nil {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraint row in %q skipped: %v", dbName, err))
			return nil
		}
		if colName == "" || def == "" {
			continue
		}
		if idx, ok := colIndexByKey[columnMapKey(schemaName, tableName, colName)]; ok {
			existing := snap.Columns[idx].CheckOrEnumValues
			if existing == "" {
				snap.Columns[idx].CheckOrEnumValues = def
			} else {
				snap.Columns[idx].CheckOrEnumValues = existing + "; " + def
			}
		}
	}
	if err := ccRows.Err(); err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints iteration in %q skipped: %v", dbName, err))
	}
	return nil
}

func (s *Scanner) scanDBForeignKeys(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBForeignKeys)
	if err != nil {
		return fmt.Errorf("scan mssql foreign keys in %q: %w", dbName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var constraintName, srcSchema, srcTable, srcCol, dstSchema, dstTable, dstCol string
		if err := rows.Scan(&constraintName, &srcSchema, &srcTable, &srcCol, &dstSchema, &dstTable, &dstCol); err != nil {
			return fmt.Errorf("scan mssql foreign key row: %w", err)
		}
		srcID := objIDs[objectMapKey(srcSchema, srcTable)]
		if srcID == "" {
			srcID = makeStableID("obj", serverKey, dbName, srcSchema, srcTable)
		}
		dstID := objIDs[objectMapKey(dstSchema, dstTable)]
		if dstID == "" {
			dstID = makeStableID("obj", serverKey, dbName, dstSchema, dstTable)
		}
		snap.ForeignKeys = append(snap.ForeignKeys, storage.ForeignKeyRecord{
			ID:             makeStableID("fk", serverKey, dbName, constraintName, srcSchema, srcTable, srcCol, dstSchema, dstTable, dstCol),
			ConstraintName: constraintName,
			SrcObjectID:    srcID,
			SrcColumn:      srcCol,
			DstObjectID:    dstID,
			DstColumn:      dstCol,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBRoutinesAndParams(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBRoutines)
	if err != nil {
		return fmt.Errorf("scan mssql routines in %q: %w", dbName, err)
	}
	defer rows.Close()

	routineIdxByKey := make(map[string]int)
	for rows.Next() {
		var (
			schemaName, name, typeCode, desc string
			def                              sql.NullString
		)
		if err := rows.Scan(&schemaName, &name, &typeCode, &def, &desc); err != nil {
			return fmt.Errorf("scan mssql routine row: %w", err)
		}
		rType := mapMSSQLRoutineType(typeCode)
		isEncrypted := !def.Valid
		cleanDef := ""
		if def.Valid {
			cleanDef = scanner.SanitizeSecrets(def.String)
		}
		rtID := makeStableID("rt", serverKey, dbName, schemaName, name, rType)
		idx := len(snap.Routines)
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          rtID,
			SchemaName:  schemaName,
			Name:        name,
			RoutineType: rType,
			Description: desc,
			Definition:  cleanDef,
			IsEncrypted: isEncrypted,
			ContentHash: hashStrings(schemaName, name, rType, cleanDef, desc, strconv.FormatBool(isEncrypted)),
			LastSeenAt:  seenAt,
		})
		routineIdxByKey[objectMapKey(schemaName, name)] = idx

		if cleanDef != "" {
			refs := analyzer.ParseCodeReferences("", schemaName+"."+name, rType, cleanDef)
			for i := range refs {
				refs[i].ID = makeStableID("ref", serverKey, dbName, refs[i].ID)
			}
			snap.CodeReferences = append(snap.CodeReferences, refs...)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate mssql routines: %w", err)
	}

	pCtx, pCancel := withQueryTimeout(ctx)
	defer pCancel()
	pRows, err := ro.QueryContext(pCtx, queryDBParameters)
	if err != nil {
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine parameters in %q skipped: %v", dbName, err))
		return nil
	}
	defer pRows.Close()

	paramsByRoutine := make(map[string][]string)
	for pRows.Next() {
		var (
			schemaName, routineName, paramName, dataType string
			maxLen, precision, scale                     int
			isOutput                                     bool
		)
		if err := pRows.Scan(&schemaName, &routineName, &paramName, &dataType, &maxLen, &precision, &scale, &isOutput); err != nil {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine parameter row in %q skipped: %v", dbName, err))
			return nil
		}
		if paramName == "" {
			continue
		}
		formatted := paramName + " " + formatMSSQLType(dataType, maxLen, precision, scale)
		if isOutput {
			formatted += " OUTPUT"
		}
		k := objectMapKey(schemaName, routineName)
		paramsByRoutine[k] = append(paramsByRoutine[k], formatted)
	}
	for k, params := range paramsByRoutine {
		if idx, ok := routineIdxByKey[k]; ok {
			snap.Routines[idx].Signature = "(" + strings.Join(params, ", ") + ")"
		}
	}
	return nil
}

func (s *Scanner) scanDBSynonyms(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBSynonyms)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var schemaName, name, baseObj string
		if err := rows.Scan(&schemaName, &name, &baseObj); err != nil {
			return err
		}
		targetHost, targetDB := parseSynonymTarget(baseObj)
		snap.ExternalLinks = append(snap.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("syn", serverKey, dbName, schemaName, name),
			SourceServerID: serverID,
			LinkType:       "synonym",
			Name:           schemaName + "." + name,
			TargetRaw:      baseObj,
			TargetHost:     targetHost,
			TargetDB:       targetDB,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBPrincipals(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBPrincipals)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			pid            int
			name, typeDesc string
		)
		if err := rows.Scan(&pid, &name, &typeDesc); err != nil {
			return err
		}
		id := makeStableID("dprin", serverKey, dbName, strconv.Itoa(pid), name)
		principalMap[pid] = id
		snap.Principals = append(snap.Principals, storage.PrincipalRecord{
			ID:                    id,
			ServerID:              serverID,
			Name:                  name,
			PrincipalType:         typeDesc,
			IsSuperuserOrSysadmin: strings.EqualFold(name, "dbo") || strings.EqualFold(name, "db_owner"),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBRoleMembers(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBRoleMembers)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var memberPID, rolePID int
		if err := rows.Scan(&memberPID, &rolePID); err != nil {
			return err
		}
		memberID := principalMap[memberPID]
		roleID := principalMap[rolePID]
		if memberID == "" || roleID == "" {
			continue
		}
		snap.Memberships = append(snap.Memberships, storage.MembershipRecord{
			ID:                makeStableID("dmem", serverKey, dbName, memberID, roleID),
			ServerID:          serverID,
			MemberPrincipalID: memberID,
			RolePrincipalID:   roleID,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBPermissions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBPermissions)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			granteePID                              int
			classDesc, objName, permName, stateDesc string
		)
		if err := rows.Scan(&granteePID, &classDesc, &objName, &permName, &stateDesc); err != nil {
			return err
		}
		granteeID := principalMap[granteePID]
		if granteeID == "" {
			continue
		}
		snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
			ID:             makeStableID("dperm", serverKey, dbName, granteeID, classDesc, objName, permName, stateDesc),
			ServerID:       serverID,
			PrincipalID:    granteeID,
			ScopeType:      classDesc,
			ObjectName:     objName,
			PermissionName: permName,
			State:          stateDesc,
		})
	}
	return rows.Err()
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
	return strings.ToLower(schemaName) + "." + strings.ToLower(name)
}

func columnMapKey(schemaName, tableName, colName string) string {
	return strings.ToLower(schemaName) + "." + strings.ToLower(tableName) + "." + strings.ToLower(colName)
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
