package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type serverVersionInfo struct {
	version    string
	versionNum int
	major      int
	edition    string
	userName   string
}

// TestAndAudit checks connectivity, PostgreSQL version, role/cluster privileges,
// and default_db privileges, returning an AuditReport with amber > red > green precedence.
func (s *Scanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	targetDB := effectiveDBName(cfg.DefaultDB)
	ro, err := s.openRunner(ctx, cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	report := scanner.AuditReport{
		EngineVersion:      verInfo.version,
		EngineMajorVersion: verInfo.major,
		EngineEdition:      verInfo.edition,
	}

	srvIssues, srvWarnings, err := s.auditServerPrivileges(ctx, ro, verInfo.versionNum)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	report.Issues = append(report.Issues, srvIssues...)
	report.Warnings = append(report.Warnings, srvWarnings...)

	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, targetDB, verInfo.versionNum)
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
	ro, err := s.openRunner(ctx, cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	report := scanner.AuditReport{
		EngineVersion:      verInfo.version,
		EngineMajorVersion: verInfo.major,
		EngineEdition:      verInfo.edition,
	}

	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, targetDB, verInfo.versionNum)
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

// GenerateReadOnlyScript produces a least-privilege PostgreSQL setup script
// adapted to the detected engine major version (omitting GRANT pg_monitor for < 10
// and including REVOKE CREATE ON SCHEMA public FROM PUBLIC for <= 14).
func (s *Scanner) GenerateReadOnlyScript(cfg scanner.ServerConfig, report scanner.AuditReport) string {
	const roleName = "tejonmap_ro"
	quotedRole := quotePGIdent(roleName)
	targetDB := effectiveDBName(cfg.DefaultDB)
	quotedDB := quotePGIdent(targetDB)

	var b strings.Builder
	b.WriteString("-- TejonMap least-privilege read-only setup for PostgreSQL\n")
	b.WriteString("-- Always targets dedicated role \"tejonmap_ro\"; the currently connected audited account is NOT altered.\n")
	if report.EngineVersion != "" {
		fmt.Fprintf(&b, "-- Target PostgreSQL version: %s (major %d)\n",
			scanner.SanitizeSQLComment(report.EngineVersion), report.EngineMajorVersion)
	}
	fmt.Fprintf(&b, "CREATE ROLE %s WITH LOGIN PASSWORD '<CHANGE_ME_STRONG_PASSWORD>';\n", quotedRole)
	fmt.Fprintf(&b, "ALTER ROLE %s SET default_transaction_read_only = on;\n", quotedRole)
	fmt.Fprintf(&b, "GRANT CONNECT ON DATABASE %s TO %s;\n", quotedDB, quotedRole)

	if report.EngineMajorVersion == 0 || report.EngineMajorVersion >= 10 {
		fmt.Fprintf(&b, "GRANT pg_monitor TO %s;\n", quotedRole)
	} else {
		b.WriteString("-- PostgreSQL < 10: pg_monitor role is unavailable; pg_stat_activity shows own sessions only.\n")
	}

	fmt.Fprintf(&b, "\n\\c %s\n", quotedDB)
	if report.EngineMajorVersion == 0 || report.EngineMajorVersion <= 14 {
		b.WriteString("REVOKE CREATE ON SCHEMA public FROM PUBLIC;\n")
	}
	fmt.Fprintf(&b, "GRANT USAGE ON SCHEMA public TO %s;\n", quotedRole)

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

func (s *Scanner) readServerVersion(ctx context.Context, ro queryRunner) (serverVersionInfo, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var ver, fullVer, userName string
	var verNum int
	if err := ro.QueryRow(qCtx, queryServerVersion).Scan(&ver, &verNum, &fullVer, &userName); err != nil {
		return serverVersionInfo{}, fmt.Errorf("query postgres server version: %w", err)
	}

	major := verNum / 10000
	if major == 0 {
		major = parsePGMajorVersion(ver)
	}
	edition := "PostgreSQL"
	if strings.Contains(strings.ToLower(fullVer), "aurora") {
		edition = "Aurora PostgreSQL"
	} else if strings.Contains(strings.ToLower(fullVer), "enterprisedb") {
		edition = "EnterpriseDB"
	}

	return serverVersionInfo{
		version:    strings.TrimSpace(ver),
		versionNum: verNum,
		major:      major,
		edition:    edition,
		userName:   strings.TrimSpace(userName),
	}, nil
}

func (s *Scanner) auditServerPrivileges(ctx context.Context, ro queryRunner, versionNum int) ([]scanner.AuditIssue, []string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		isSuper, isCreateRole, isCreateDB, isBypassRLS, isRepl bool
		hasMonitor                                             bool
	)
	if versionNum > 0 && versionNum < 100000 {
		if err := ro.QueryRow(qCtx, queryServerAuditLegacy).Scan(
			&isSuper, &isCreateRole, &isCreateDB, &isBypassRLS, &isRepl,
		); err != nil {
			return nil, nil, fmt.Errorf("audit postgres server privileges: %w", err)
		}
	} else {
		if err := ro.QueryRow(qCtx, queryServerAudit).Scan(
			&isSuper, &isCreateRole, &isCreateDB, &isBypassRLS, &isRepl, &hasMonitor,
		); err != nil {
			return nil, nil, fmt.Errorf("audit postgres server privileges: %w", err)
		}
	}

	var (
		issues   []scanner.AuditIssue
		warnings []string
	)
	for _, attr := range []struct {
		name string
		flag bool
	}{
		{"SUPERUSER", isSuper},
		{"CREATEROLE", isCreateRole},
		{"CREATEDB", isCreateDB},
		{"BYPASSRLS", isBypassRLS},
		{"REPLICATION", isRepl},
	} {
		if attr.flag {
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_SERVER_ROLE",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Role has privileged attribute %s", attr.name),
				Detail:   "TejonMap recommends a dedicated read-only login role without administrative attributes.",
			})
		}
	}
	// A superuser passes every membership test and is already reported above.
	if !isSuper {
		var privileged string
		if err := ro.QueryRow(qCtx, queryServerPrivilegedRoles).Scan(&privileged); err != nil {
			return nil, nil, fmt.Errorf("audit postgres privileged role membership: %w", err)
		}
		for _, role := range strings.Split(privileged, ",") {
			if role = strings.TrimSpace(role); role != "" {
				issues = append(issues, scanner.AuditIssue{
					Code:     "EXCESSIVE_SERVER_ROLE",
					Severity: string(storage.AuditAmber),
					Message:  fmt.Sprintf("Role is a member of privileged predefined role %s", role),
					Detail:   "TejonMap recommends a dedicated read-only login role without server-control, file-access or write-all roles.",
				})
			}
		}
	}

	if versionNum > 0 && versionNum < 100000 {
		if !isSuper {
			warnings = append(warnings, "PostgreSQL < 10 detected: pg_monitor is unavailable, so pg_stat_activity only reveals sessions owned by the current role.")
		}
	} else if !isSuper && !hasMonitor {
		issues = append(issues, scanner.AuditIssue{
			Code:     "MISSING_PG_MONITOR",
			Severity: string(storage.AuditRed),
			Message:  "Missing pg_monitor role membership",
			Detail:   "Required on PostgreSQL 10+ to inspect all active sessions in pg_stat_activity.",
		})
	}

	return issues, warnings, nil
}

func (s *Scanner) auditDBPrivileges(ctx context.Context, ro queryRunner, dbName string, versionNum int) ([]scanner.AuditIssue, []string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var canCreateDB, canConnectDB bool
	if err := ro.QueryRow(qCtx, queryDatabaseAudit).Scan(&canCreateDB, &canConnectDB); err != nil {
		return nil, nil, fmt.Errorf("audit postgres database %q privileges: %w", dbName, err)
	}

	var (
		issues   []scanner.AuditIssue
		warnings []string
	)
	if !canConnectDB {
		issues = append(issues, scanner.AuditIssue{
			Code:     "MISSING_DB_CONNECT",
			Severity: string(storage.AuditRed),
			Message:  fmt.Sprintf("Missing CONNECT privilege on database %s", dbName),
			Detail:   "Required to inspect database schemas, objects, and routines.",
		})
	}
	if canCreateDB {
		issues = append(issues, scanner.AuditIssue{
			Code:     "EXCESSIVE_DB_PRIVILEGE",
			Severity: string(storage.AuditAmber),
			Message:  fmt.Sprintf("Role holds CREATE privilege on database %s", dbName),
			Detail:   "Revoke CREATE ON DATABASE for least-privilege scanning.",
		})
	}

	schCtx, schCancel := withQueryTimeout(ctx)
	defer schCancel()
	schRows, err := ro.Query(schCtx, querySchemaPrivileges)
	if err != nil {
		return nil, nil, fmt.Errorf("audit postgres schema privileges in %q: %w", dbName, err)
	}

	for schRows.Next() {
		var (
			schemaName                           string
			userHasCreate, publicHasCreate, own  bool
		)
		if err := schRows.Scan(&schemaName, &userHasCreate, &publicHasCreate, &own); err != nil {
			schRows.Close()
			return nil, nil, fmt.Errorf("scan schema privilege row: %w", err)
		}
		if schemaName == "public" && versionNum > 0 && versionNum < 150000 {
			if publicHasCreate {
				warnings = append(warnings, fmt.Sprintf("Database %s schema \"public\" grants CREATE to PUBLIC by default on PostgreSQL <= 14; recommend running: REVOKE CREATE ON SCHEMA public FROM PUBLIC;", dbName))
			}
			if own {
				issues = append(issues, scanner.AuditIssue{
					Code:     "EXCESSIVE_SCHEMA_PRIVILEGE",
					Severity: string(storage.AuditAmber),
					Message:  fmt.Sprintf("Role holds explicit or owned CREATE privilege on schema %q in %s", schemaName, dbName),
					Detail:   "Revoke CREATE ON SCHEMA for least-privilege scanning.",
				})
			}
			continue
		}
		if userHasCreate || own {
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_SCHEMA_PRIVILEGE",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Role holds CREATE privilege on schema %q in %s", schemaName, dbName),
				Detail:   "Revoke CREATE ON SCHEMA for least-privilege scanning.",
			})
		}
	}
	if err := schRows.Err(); err != nil {
		schRows.Close()
		return nil, nil, fmt.Errorf("iterate schema privilege rows: %w", err)
	}
	schRows.Close()

	tblCtx, tblCancel := withQueryTimeout(ctx)
	defer tblCancel()
	tblQuery := queryTableWritePrivileges
	if versionNum > 0 && versionNum < 100000 {
		tblQuery = queryTableWritePrivilegesLegacy
	}
	var canInsert, canUpdate, canDelete, canTruncate bool
	if err := ro.QueryRow(tblCtx, tblQuery).Scan(&canInsert, &canUpdate, &canDelete, &canTruncate); err != nil {
		return nil, nil, fmt.Errorf("audit postgres table write privileges in %q: %w", dbName, err)
	}
	for _, p := range []struct {
		name string
		flag bool
	}{
		{"INSERT", canInsert},
		{"UPDATE", canUpdate},
		{"DELETE", canDelete},
		{"TRUNCATE", canTruncate},
	} {
		if p.flag {
			issues = append(issues, scanner.AuditIssue{
				Code:     "EXCESSIVE_TABLE_PRIVILEGE",
				Severity: string(storage.AuditAmber),
				Message:  fmt.Sprintf("Role holds %s privilege on tables in %s", p.name, dbName),
				Detail:   "Revoke table write privileges for least-privilege scanning.",
			})
		}
	}

	return issues, warnings, nil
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

func parsePGMajorVersion(ver string) int {
	trimmed := strings.TrimSpace(ver)
	if trimmed == "" {
		return 0
	}
	fields := strings.Fields(trimmed)
	parts := strings.Split(fields[0], ".")
	if len(parts) == 0 {
		return 0
	}
	v, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0
	}
	return v
}

func quotePGIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}
