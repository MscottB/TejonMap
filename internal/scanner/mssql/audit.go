package mssql

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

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
	report.AuditedAt = time.Now().UTC().Format(time.RFC3339)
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
	report.AuditedAt = time.Now().UTC().Format(time.RFC3339)

	scriptCfg := cfg
	scriptCfg.DefaultDB = targetDB
	report.RecommendedROScript = s.GenerateReadOnlyScript(scriptCfg, report)
	return report, nil
}

// GenerateReadOnlyScript produces a least-privilege SQL Server T-SQL setup script
// adapted to the detected engine major version (omitting CONNECT ANY DATABASE for < 2014).
func (s *Scanner) GenerateReadOnlyScript(cfg scanner.ServerConfig, report scanner.AuditReport) string {
	const loginName = "tejonmap_ro"
	quotedLogin := quoteTSQLIdent(loginName)
	targetDB := effectiveDBName(cfg.DefaultDB)
	quotedDB := quoteTSQLIdent(targetDB)

	var b strings.Builder
	b.WriteString("-- TejonMap least-privilege read-only setup for SQL Server\n")
	b.WriteString("-- Always targets dedicated login [tejonmap_ro]; the currently connected audited account is NOT altered.\n")
	if report.EngineVersion != "" {
		fmt.Fprintf(&b, "-- Target SQL Server version: %s (major %d)\n",
			scanner.SanitizeSQLComment(report.EngineVersion), report.EngineMajorVersion)
	}
	b.WriteString("USE [master];\n")
	if cfg.AuthMode == storage.AuthWindowsSSPI || cfg.AuthMode == storage.AuthWindowsNTLM {
		const winLogin = "[DOMINIO\\usuario_ro]"
		fmt.Fprintf(&b, "CREATE LOGIN %s FROM WINDOWS;\n", winLogin)
		quotedLogin = winLogin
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
	if cfg.AuthMode == storage.AuthWindowsSSPI || cfg.AuthMode == storage.AuthWindowsNTLM {
		b.WriteString("EXEC sp_addrolemember N'SQLAgentReaderRole', N'DOMINIO\\usuario_ro';\n")
	} else {
		fmt.Fprintf(&b, "EXEC sp_addrolemember N'SQLAgentReaderRole', N'%s';\n", escapeTSQLString(loginName))
	}

	if report.Status == storage.AuditAmber {
		b.WriteString("\n-- Remediation for detected excessive privileges:\n")
		for _, issue := range report.Issues {
			if issue.Severity == string(storage.AuditAmber) {
				fmt.Fprintf(&b, "-- Review and revoke: %s (%s)\n",
					scanner.SanitizeSQLComment(issue.Message), scanner.SanitizeSQLComment(issue.Detail))
			}
		}
	}
	return b.String()
}

func (s *Scanner) readServerVersion(ctx context.Context, ro *scanner.ReadOnlyDB) (scanner.AuditReport, string, error) {
	return s.readServerVersionWithTimeout(ctx, ro, defaultQueryTimeout)
}

func (s *Scanner) readServerVersionWithTimeout(ctx context.Context, ro *scanner.ReadOnlyDB, timeout time.Duration) (scanner.AuditReport, string, error) {
	qCtx, cancel := withQueryTimeoutDuration(ctx, timeout)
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
		viewServerState, viewAnyDef, controlServer                 int
		alterAnyLogin, alterAnyDB, impersonateAnyLogin             int
		extraElevated                                              string
	)
	if err := ro.QueryRowContext(qCtx, queryServerAudit).Scan(
		&sysadmin, &serveradmin, &securityadmin, &dbcreator, &bulkadmin,
		&viewServerState, &viewAnyDef, &controlServer,
		&alterAnyLogin, &alterAnyDB, &impersonateAnyLogin, &extraElevated,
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
	for _, perm := range []struct {
		name string
		flag int
	}{
		{"CONTROL SERVER", controlServer},
		{"ALTER ANY LOGIN", alterAnyLogin},
		{"ALTER ANY DATABASE", alterAnyDB},
		{"IMPERSONATE ANY LOGIN", impersonateAnyLogin},
	} {
		if perm.flag == 1 {
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_SERVER_PERMISSION",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Login holds %s permission", perm.name),
				Detail:   fmt.Sprintf("TejonMap recommends a dedicated read-only login without %s permission.", perm.name),
			})
		}
	}
	// sysadmin / CONTROL SERVER imply every entry below; they are already reported above.
	if sysadmin != 1 && controlServer != 1 {
		for _, name := range strings.Split(extraElevated, ",") {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			issue := scanner.AuditIssue{
				Code:     "EXCESSIVE_SERVER_PERMISSION",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Login holds %s permission", name),
				Detail:   fmt.Sprintf("TejonMap recommends a dedicated read-only login without %s permission.", name),
			}
			if name == strings.ToLower(name) {
				issue.Code = "EXCESSIVE_SERVER_ROLE"
				issue.Message = fmt.Sprintf("Login belongs to privileged server role %q", name)
				issue.Detail = "TejonMap recommends a dedicated read-only login without server-admin roles."
			}
			issues = append(issues, issue)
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
		hasControlDB, hasSchemaWrite, hasObjectWrite                      int
	)
	if err := ro.QueryRowContext(qCtx, queryDatabaseAudit).Scan(
		&dbOwner, &dbDatawriter, &dbDDLAdmin, &dbSecurityAdmin, &dbAccessAdmin,
		&viewDef, &canInsert, &canUpdate, &canDelete, &canAlter,
		&hasControlDB, &hasSchemaWrite, &hasObjectWrite,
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
			{"CONTROL", hasControlDB},
			{"SCHEMA WRITE/DDL", hasSchemaWrite},
			{"OBJECT WRITE/DDL", hasObjectWrite},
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
