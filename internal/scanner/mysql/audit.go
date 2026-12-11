package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type serverVersionInfo struct {
	version   string
	major     int
	minor     int
	patch     int
	isMariaDB bool
	edition   string
	userName  string
}

type parsedGrant struct {
	privileges  []string
	targetDB    string
	targetObj   string
	grantOption bool
	isGlobal    bool
	valid       bool
}

var (
	versionTripleRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)
	grantLineRe     = regexp.MustCompile(`(?is)^\s*GRANT\s+(.+?)\s+ON\s+(?:(?:PROCEDURE|FUNCTION)\s+)?(.+?)\s+TO\s+`)

	writeServerPrivileges = map[string]bool{
		"ALL":                      true,
		"ALL PRIVILEGES":           true,
		"SUPER":                    true,
		"GRANT OPTION":             true,
		"FILE":                     true,
		"SHUTDOWN":                 true,
		"RELOAD":                   true,
		"CREATE USER":              true,
		"SYSTEM_USER":              true,
		"ROLE_ADMIN":               true,
		"SYSTEM_VARIABLES_ADMIN":   true,
		"CONNECTION_ADMIN":         true,
		"BINLOG_ADMIN":             true,
		"REPLICATION SLAVE":        true,
		"REPLICATION_SLAVE_ADMIN":  true,
		"CREATE TABLESPACE":        true,
		"SET_USER_ID":              true,
		"SERVICE_CONNECTION_ADMIN": true,
		"CREATE":                   true,
		"INSERT":                   true,
		"UPDATE":                   true,
		"DELETE":                   true,
		"ALTER":                    true,
		"DROP":                     true,
		"INDEX":                    true,
		"REFERENCES":               true,
		"CREATE TEMPORARY TABLES":  true,
		"LOCK TABLES":              true,
		"CREATE VIEW":              true,
		"CREATE ROUTINE":           true,
		"ALTER ROUTINE":            true,
		"EXECUTE":                  true,
		"EVENT":                    true,
		"TRIGGER":                  true,
	}

	writeDBPrivileges = map[string]bool{
		"ALL":                     true,
		"ALL PRIVILEGES":          true,
		"GRANT OPTION":            true,
		"CREATE":                  true,
		"INSERT":                  true,
		"UPDATE":                  true,
		"DELETE":                  true,
		"ALTER":                   true,
		"DROP":                    true,
		"INDEX":                   true,
		"REFERENCES":              true,
		"CREATE TEMPORARY TABLES": true,
		"LOCK TABLES":             true,
		"CREATE VIEW":             true,
		"CREATE ROUTINE":          true,
		"ALTER ROUTINE":           true,
		"EXECUTE":                 true,
		"EVENT":                   true,
		"TRIGGER":                 true,
	}
)

// TestAndAudit checks connectivity, version/engine detection, server & database privileges
// via SHOW GRANTS, and returns an AuditReport with amber > red > green precedence.
func (s *Scanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	ro, err := s.openReadOnly(cfg, strings.TrimSpace(cfg.DefaultDB))
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	grants, err := s.readShowGrants(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	report := scanner.AuditReport{
		EngineVersion:      verInfo.version,
		EngineMajorVersion: verInfo.major,
		EngineEdition:      verInfo.edition,
	}
	if mismatch := engineMismatchWarning(s.EngineType(), verInfo); mismatch != "" {
		report.Warnings = append(report.Warnings, mismatch)
	}

	issues, warnings := evaluateGrants(grants, verInfo, strings.TrimSpace(cfg.DefaultDB))
	report.Issues = append(report.Issues, issues...)
	report.Warnings = append(report.Warnings, warnings...)
	report.Status = computeAuditStatus(report.Issues)
	report.AuditedAt = s.utcNow().Format(time.RFC3339)
	report.RecommendedROScript = s.GenerateReadOnlyScript(cfg, report)
	return report, nil
}

// AuditDatabase verifies database visibility and evaluates grants affecting dbName.
func (s *Scanner) AuditDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.AuditReport, error) {
	targetDB := strings.TrimSpace(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	defer ro.Close()

	return s.auditDatabaseWithRO(ctx, ro, cfg, targetDB)
}

func (s *Scanner) auditDatabaseWithRO(ctx context.Context, ro *scanner.ReadOnlyDB, cfg scanner.ServerConfig, targetDB string) (scanner.AuditReport, error) {
	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	report := scanner.AuditReport{
		EngineVersion:      verInfo.version,
		EngineMajorVersion: verInfo.major,
		EngineEdition:      verInfo.edition,
	}

	if targetDB != "" {
		exists, err := s.checkDatabaseVisible(ctx, ro, targetDB)
		if err != nil {
			return scanner.AuditReport{}, err
		}
		if !exists {
			report.Issues = append(report.Issues, scanner.AuditIssue{
				Code:     "MISSING_DB_CONNECT",
				Severity: string(storage.AuditRed),
				Message:  fmt.Sprintf("Missing access to database %s", targetDB),
				Detail:   "Database is not visible in information_schema.SCHEMATA for the current account.",
			})
		}
	}

	grants, err := s.readShowGrants(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, err
	}

	issues, warnings := evaluateGrants(grants, verInfo, targetDB)
	report.Issues = append(report.Issues, issues...)
	report.Warnings = append(report.Warnings, warnings...)
	report.Status = computeAuditStatus(report.Issues)
	report.AuditedAt = s.utcNow().Format(time.RFC3339)

	scriptCfg := cfg
	if targetDB != "" {
		scriptCfg.DefaultDB = targetDB
	}
	report.RecommendedROScript = s.GenerateReadOnlyScript(scriptCfg, report)
	return report, nil
}

// GenerateReadOnlyScript produces a least-privilege MySQL/MariaDB setup script for
// dedicated login 'tejonmap_ro'@'%' adapted to MySQL 8.0.20+, MySQL 5.7, or MariaDB.
func (s *Scanner) GenerateReadOnlyScript(cfg scanner.ServerConfig, report scanner.AuditReport) string {
	verInfo := parseServerVersion(report.EngineVersion, report.EngineEdition)
	isMariaDB := verInfo.isMariaDB || s.EngineType() == storage.EngineMariaDB

	engineLabel := "MySQL"
	if isMariaDB {
		engineLabel = "MariaDB"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "-- TejonMap least-privilege read-only setup for %s\n", engineLabel)
	b.WriteString("-- Always targets dedicated account 'tejonmap_ro'@'%'; the currently connected audited account is NOT altered.\n")
	if report.EngineVersion != "" {
		fmt.Fprintf(&b, "-- Target %s version: %s (major %d)\n",
			engineLabel, scanner.SanitizeSQLComment(report.EngineVersion), report.EngineMajorVersion)
	}
	b.WriteString("CREATE USER IF NOT EXISTS 'tejonmap_ro'@'%' IDENTIFIED BY '<CHANGE_ME_STRONG_PASSWORD>';\n")

	targetDB := strings.TrimSpace(cfg.DefaultDB)
	if targetDB != "" && !isMySQLSystemDB(targetDB) {
		fmt.Fprintf(&b, "GRANT SELECT, SHOW VIEW ON %s.* TO 'tejonmap_ro'@'%%';\n", quoteMySQLIdent(targetDB))
		b.WriteString("GRANT PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
		b.WriteString("-- To scan all databases on the server instead of a single database:\n")
		b.WriteString("-- GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
	} else {
		b.WriteString("GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
	}

	if isMySQL8020Plus(verInfo, isMariaDB) {
		b.WriteString("GRANT SHOW_ROUTINE ON *.* TO 'tejonmap_ro'@'%';\n")
		b.WriteString("\n-- Optional (for full Access & Accounts visibility across all accounts and roles):\n")
		b.WriteString("-- GRANT SELECT ON mysql.user, mysql.db, mysql.tables_priv, mysql.procs_priv, mysql.role_edges TO 'tejonmap_ro'@'%';\n")
	} else {
		b.WriteString("-- Needed on MySQL 5.7 / MariaDB to read stored routine definitions:\n")
		b.WriteString("GRANT SELECT ON mysql.proc TO 'tejonmap_ro'@'%';\n")
		b.WriteString("\n-- Optional (for full Access & Accounts visibility across all accounts and roles):\n")
		if isMariaDB {
			b.WriteString("-- GRANT SELECT ON mysql.user, mysql.db, mysql.tables_priv, mysql.procs_priv, mysql.roles_mapping TO 'tejonmap_ro'@'%';\n")
		} else {
			b.WriteString("-- GRANT SELECT ON mysql.user, mysql.db, mysql.tables_priv, mysql.procs_priv TO 'tejonmap_ro'@'%';\n")
		}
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

func (s *Scanner) readServerVersion(ctx context.Context, ro *scanner.ReadOnlyDB) (serverVersionInfo, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var ver, comment, userName string
	if err := ro.QueryRowContext(qCtx, queryServerVersion).Scan(&ver, &comment, &userName); err != nil {
		return serverVersionInfo{}, fmt.Errorf("query mysql server version: %w", err)
	}
	info := parseServerVersion(ver, comment)
	info.userName = strings.TrimSpace(userName)
	return info, nil
}

func (s *Scanner) checkDatabaseVisible(ctx context.Context, ro *scanner.ReadOnlyDB, dbName string) (bool, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var found string
	err := ro.QueryRowContext(qCtx, queryDBExists, dbName).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check mysql database %q visibility: %w", dbName, err)
	}
	return strings.TrimSpace(found) != "", nil
}

func (s *Scanner) readShowGrants(ctx context.Context, ro *scanner.ReadOnlyDB) ([]parsedGrant, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryShowGrants)
	if err != nil {
		return nil, fmt.Errorf("audit mysql grants: %w", err)
	}
	defer rows.Close()

	var out []parsedGrant
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, fmt.Errorf("scan mysql grant row: %w", err)
		}
		if pg := parseGrantLine(line); pg.valid {
			out = append(out, pg)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql grants: %w", err)
	}
	return out, nil
}

func parseServerVersion(verStr, comment string) serverVersionInfo {
	v := strings.TrimSpace(verStr)
	c := strings.TrimSpace(comment)
	lowV := strings.ToLower(v)
	lowC := strings.ToLower(c)
	isMariaDB := strings.Contains(lowV, "mariadb") || strings.Contains(lowC, "mariadb")

	var major, minor, patch int
	if m := versionTripleRe.FindStringSubmatch(v); len(m) >= 3 {
		major, _ = strconv.Atoi(m[1])
		minor, _ = strconv.Atoi(m[2])
		if len(m) >= 4 && m[3] != "" {
			patch, _ = strconv.Atoi(m[3])
		}
	}

	edition := c
	if edition == "" {
		if isMariaDB {
			edition = "MariaDB"
		} else {
			edition = "MySQL"
		}
	}

	return serverVersionInfo{
		version:   v,
		major:     major,
		minor:     minor,
		patch:     patch,
		isMariaDB: isMariaDB,
		edition:   edition,
	}
}

func isMySQL8020Plus(ver serverVersionInfo, isMariaDB bool) bool {
	if isMariaDB {
		return false
	}
	if ver.major == 0 {
		return true
	}
	if ver.major > 8 {
		return true
	}
	if ver.major == 8 {
		return ver.minor > 0 || ver.patch >= 20
	}
	return false
}

func engineMismatchWarning(configured storage.EngineKind, ver serverVersionInfo) string {
	if ver.version == "" {
		return ""
	}
	if configured == storage.EngineMySQL && ver.isMariaDB {
		return fmt.Sprintf("Server registered as MySQL reports MariaDB (%s); TejonMap will scan it safely using MariaDB rules.", ver.version)
	}
	if configured == storage.EngineMariaDB && !ver.isMariaDB {
		return fmt.Sprintf("Server registered as MariaDB reports MySQL (%s); TejonMap will scan it safely using MySQL rules.", ver.version)
	}
	return ""
}

func parseGrantLine(line string) parsedGrant {
	m := grantLineRe.FindStringSubmatch(line)
	if len(m) < 3 {
		return parsedGrant{}
	}
	privRaw := strings.TrimSpace(m[1])
	targetRaw := strings.TrimSpace(m[2])

	privs := make([]string, 0, 4)
	for _, part := range splitCommaOutsideParens(privRaw) {
		p := strings.TrimSpace(part)
		if idx := strings.IndexByte(p, '('); idx >= 0 {
			p = strings.TrimSpace(p[:idx])
		}
		p = strings.ToUpper(strings.Join(strings.Fields(p), " "))
		if p == "" || p == "USAGE" {
			continue
		}
		privs = append(privs, p)
	}

	targetDB, targetObj := splitGrantTarget(targetRaw)
	hasGrantOpt := strings.Contains(strings.ToUpper(line), "WITH GRANT OPTION")

	return parsedGrant{
		privileges:  privs,
		targetDB:    targetDB,
		targetObj:   targetObj,
		grantOption: hasGrantOpt,
		isGlobal:    targetDB == "*" && targetObj == "*",
		valid:       true,
	}
}

func splitCommaOutsideParens(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func splitGrantTarget(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	inTick := false
	dotIdx := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			if inTick && i+1 < len(s) && s[i+1] == '`' {
				i++
				continue
			}
			inTick = !inTick
			continue
		}
		if s[i] == '.' && !inTick {
			dotIdx = i
			break
		}
	}
	if dotIdx < 0 {
		return unquoteBackticks(s), "*"
	}
	return unquoteBackticks(s[:dotIdx]), unquoteBackticks(s[dotIdx+1:])
}

func unquoteBackticks(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) >= 2 && trimmed[0] == '`' && trimmed[len(trimmed)-1] == '`' {
		return strings.ReplaceAll(trimmed[1:len(trimmed)-1], "``", "`")
	}
	return trimmed
}

func targetMatchesDB(targetDB, dbName string) bool {
	t := strings.TrimSpace(targetDB)
	d := strings.TrimSpace(dbName)
	if t == "*" || d == "" {
		return true
	}
	if strings.EqualFold(t, d) {
		return true
	}
	// MySQL schema grants support LIKE wildcards (% and _) with backslash escaping.
	var re strings.Builder
	re.WriteString("(?i)^")
	for i := 0; i < len(t); i++ {
		if t[i] == '\\' && i+1 < len(t) {
			re.WriteString(regexp.QuoteMeta(string(t[i+1])))
			i++
			continue
		}
		switch t[i] {
		case '%':
			re.WriteString(".*")
		case '_':
			re.WriteByte('.')
		default:
			re.WriteString(regexp.QuoteMeta(string(t[i])))
		}
	}
	re.WriteByte('$')
	matched, err := regexp.MatchString(re.String(), d)
	return err == nil && matched
}

func evaluateGrants(grants []parsedGrant, ver serverVersionInfo, targetDB string) ([]scanner.AuditIssue, []string) {
	var (
		issues   []scanner.AuditIssue
		warnings []string
	)
	seenIssue := make(map[string]bool)
	addIssue := func(iss scanner.AuditIssue) {
		key := iss.Code + "|" + iss.Message
		if seenIssue[key] {
			return
		}
		seenIssue[key] = true
		issues = append(issues, iss)
	}

	hasProcess := false
	hasShowView := false
	hasShowRoutine := false
	hasGlobalSelect := false
	hasMysqlProcSelect := false

	for _, g := range grants {
		appliesToTarget := g.isGlobal || targetDB == "" || targetMatchesDB(g.targetDB, targetDB)

		if g.grantOption && appliesToTarget {
			code := "EXCESSIVE_DB_PRIVILEGE"
			msg := fmt.Sprintf("Account holds GRANT OPTION privilege on %s.%s", g.targetDB, g.targetObj)
			if g.isGlobal {
				code = "EXCESSIVE_SERVER_PERMISSION"
				msg = "Account holds GRANT OPTION server privilege"
			}
			addIssue(scanner.AuditIssue{
				Code:     code,
				Severity: string(storage.AuditAmber),
				Message:  msg,
				Detail:   "TejonMap recommends a dedicated read-only account without grant delegation privileges.",
			})
		}

		for _, priv := range g.privileges {
			if g.isGlobal {
				if priv == "ALL" || priv == "ALL PRIVILEGES" || priv == "SUPER" {
					hasProcess = true
					hasShowView = true
					hasShowRoutine = true
				}
				if priv == "PROCESS" {
					hasProcess = true
				}
				if priv == "SHOW VIEW" {
					hasShowView = true
				}
				if priv == "SHOW_ROUTINE" {
					hasShowRoutine = true
				}
				if priv == "SELECT" {
					hasGlobalSelect = true
				}
				if writeServerPrivileges[priv] {
					addIssue(scanner.AuditIssue{
						Code:     "EXCESSIVE_SERVER_PERMISSION",
						Severity: string(storage.AuditAmber),
						Message:  fmt.Sprintf("Account holds %s server privilege", priv),
						Detail:   "TejonMap recommends a dedicated read-only account without write or administrative privileges.",
					})
				}
				continue
			}

			if strings.EqualFold(g.targetDB, "mysql") && (g.targetObj == "*" || strings.EqualFold(g.targetObj, "proc")) && priv == "SELECT" {
				hasMysqlProcSelect = true
			}
			if !appliesToTarget {
				continue
			}

			if priv == "SHOW VIEW" || priv == "ALL" || priv == "ALL PRIVILEGES" {
				hasShowView = true
			}
			if writeDBPrivileges[priv] {
				code := "EXCESSIVE_DB_PRIVILEGE"
				scopeDesc := fmt.Sprintf("on database %s", g.targetDB)
				if g.targetObj != "*" {
					code = "EXCESSIVE_TABLE_PRIVILEGE"
					scopeDesc = fmt.Sprintf("on object %s.%s", g.targetDB, g.targetObj)
				}
				addIssue(scanner.AuditIssue{
					Code:     code,
					Severity: string(storage.AuditAmber),
					Message:  fmt.Sprintf("Account holds %s privilege %s", priv, scopeDesc),
					Detail:   "TejonMap recommends a dedicated read-only account without write, DDL, or execute privileges.",
				})
			}
		}
	}

	if !hasProcess {
		addIssue(scanner.AuditIssue{
			Code:     "MISSING_PROCESS",
			Severity: string(storage.AuditRed),
			Message:  "Missing PROCESS server privilege",
			Detail:   "Required to inspect active client sessions in information_schema.PROCESSLIST.",
		})
	}
	if !hasShowView {
		addIssue(scanner.AuditIssue{
			Code:     "MISSING_SHOW_VIEW",
			Severity: string(storage.AuditRed),
			Message:  "Missing SHOW VIEW privilege",
			Detail:   "Required to inspect view definitions in information_schema.VIEWS.",
		})
	}
	if isMySQL8020Plus(ver, ver.isMariaDB) {
		if !hasShowRoutine {
			addIssue(scanner.AuditIssue{
				Code:     "MISSING_SHOW_ROUTINE",
				Severity: string(storage.AuditRed),
				Message:  "Missing SHOW_ROUTINE server privilege",
				Detail:   "Required on MySQL 8.0.20+ to read stored procedure and function definitions in information_schema.ROUTINES.",
			})
		}
	} else if !hasGlobalSelect && !hasMysqlProcSelect {
		warnings = append(warnings, "Without SELECT on mysql.proc, stored procedure/function bodies may be empty on MySQL 5.7 / MariaDB.")
	}

	return issues, warnings
}

func computeAuditStatus(issues []scanner.AuditIssue) storage.AuditStatus {
	hasRed := false
	for _, iss := range issues {
		switch iss.Severity {
		case string(storage.AuditAmber):
			return storage.AuditAmber
		case string(storage.AuditRed):
			hasRed = true
		}
	}
	if hasRed {
		return storage.AuditRed
	}
	return storage.AuditGreen
}

func isMySQLSystemDB(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "information_schema", "mysql", "performance_schema", "sys":
		return true
	default:
		return false
	}
}
