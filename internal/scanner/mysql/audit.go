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
	isAurora  bool
	edition   string
	userName  string
}

type parsedGrant struct {
	privileges       []string
	targetDB         string
	targetObj        string
	grantOption      bool
	isGlobal         bool
	isRoleGrant      bool
	grantedRoles     []string
	roleExpanded     bool
	unrecognizedLine string
	valid            bool
}

var (
	versionTripleRe = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)
	grantLineRe     = regexp.MustCompile(`(?is)^\s*GRANT\s+(.+?)\s+ON\s+(?:(?:PROCEDURE|FUNCTION)\s+)?(.+?)\s+TO\s+`)
	roleGrantLineRe = regexp.MustCompile(`(?is)^\s*GRANT\s+(.+?)\s+TO\s+(.+?)(?:\s+WITH\s+ADMIN\s+OPTION)?\s*$`)

	// Strict read-only allowlist (normalized: '_' replaced with space, uppercased).
	// Everything outside this set is treated as excessive (AMBER).
	allowedReadOnlyPrivileges = map[string]bool{
		"USAGE":               true,
		"SELECT":              true,
		"SHOW VIEW":           true,
		"SHOW DATABASES":      true,
		"PROCESS":             true,
		"SHOW ROUTINE":        true,
		"SHOW CREATE ROUTINE": true, // MariaDB 11.3+ read-only equivalent of SHOW_ROUTINE
	}
)

func normalizeMySQLPrivilege(p string) string {
	s := strings.ReplaceAll(strings.TrimSpace(p), "_", " ")
	return strings.ToUpper(strings.Join(strings.Fields(s), " "))
}

func quoteMySQLGrantSchemaPattern(db string) string {
	escaped := strings.ReplaceAll(db, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `_`, `\_`)
	escaped = strings.ReplaceAll(escaped, `%`, `\%`)
	return quoteMySQLIdent(escaped)
}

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

	grants, err := s.readShowGrants(ctx, ro, verInfo)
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

	grants, err := s.readShowGrants(ctx, ro, verInfo)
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
		fmt.Fprintf(&b, "GRANT SELECT, SHOW VIEW ON %s.* TO 'tejonmap_ro'@'%%';\n", quoteMySQLGrantSchemaPattern(targetDB))
		b.WriteString("GRANT PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
		b.WriteString("-- To scan all databases on the server instead of a single database:\n")
		b.WriteString("-- GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
	} else {
		b.WriteString("GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';\n")
	}

	if isMySQL8020Plus(verInfo, isMariaDB) {
		b.WriteString("GRANT SHOW_ROUTINE ON *.* TO 'tejonmap_ro'@'%';\n")
		b.WriteString("\n-- Optional (for full Access & Accounts visibility across all accounts and roles):\n")
		for _, tbl := range []string{"mysql.user", "mysql.db", "mysql.tables_priv", "mysql.columns_priv", "mysql.procs_priv", "mysql.role_edges", "mysql.global_grants", "mysql.proxies_priv"} {
			fmt.Fprintf(&b, "-- GRANT SELECT ON %s TO 'tejonmap_ro'@'%%';\n", tbl)
		}
	} else if !isMariaDB && verInfo.major == 8 {
		b.WriteString("-- Note: MySQL 8.0.0-8.0.19 has neither mysql.proc nor SHOW_ROUTINE.\n")
		b.WriteString("-- Reading stored routine definitions requires global SELECT on *.* (or upgrading to MySQL 8.0.20+).\n")
		b.WriteString("\n-- Optional (for full Access & Accounts visibility across all accounts and roles):\n")
		for _, tbl := range []string{"mysql.user", "mysql.db", "mysql.tables_priv", "mysql.columns_priv", "mysql.procs_priv", "mysql.role_edges", "mysql.global_grants", "mysql.proxies_priv"} {
			fmt.Fprintf(&b, "-- GRANT SELECT ON %s TO 'tejonmap_ro'@'%%';\n", tbl)
		}
	} else {
		b.WriteString("-- Needed on MySQL 5.7 / MariaDB to read stored routine definitions:\n")
		b.WriteString("GRANT SELECT ON mysql.proc TO 'tejonmap_ro'@'%';\n")
		b.WriteString("\n-- Optional (for full Access & Accounts visibility across all accounts and roles):\n")
		optTables := []string{"mysql.user", "mysql.db", "mysql.tables_priv", "mysql.columns_priv", "mysql.procs_priv", "mysql.proxies_priv"}
		if isMariaDB {
			optTables = append(optTables, "mysql.global_priv", "mysql.roles_mapping")
		}
		for _, tbl := range optTables {
			fmt.Fprintf(&b, "-- GRANT SELECT ON %s TO 'tejonmap_ro'@'%%';\n", tbl)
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

func (s *Scanner) readShowGrants(ctx context.Context, ro *scanner.ReadOnlyDB, ver serverVersionInfo) ([]parsedGrant, error) {
	lines, err := s.queryGrantLines(ctx, ro, queryShowGrants)
	if err != nil {
		return nil, fmt.Errorf("audit mysql grants: %w", err)
	}

	out := make([]parsedGrant, 0, len(lines))
	var roleGrantIdxs []int
	var allRoles []string
	seenRole := make(map[string]bool)
	for _, line := range lines {
		pg := parseGrantLine(line)
		if !pg.valid {
			continue
		}
		if pg.isRoleGrant {
			roleGrantIdxs = append(roleGrantIdxs, len(out))
			for _, r := range pg.grantedRoles {
				if !seenRole[r] {
					seenRole[r] = true
					allRoles = append(allRoles, r)
				}
			}
		}
		out = append(out, pg)
	}

	if len(allRoles) == 0 {
		return out, nil
	}

	if !ver.isMariaDB {
		// MySQL 8.0+: inspect effective grants with all granted roles active.
		roleLiterals := make([]string, 0, len(allRoles))
		validSpecs := true
		for _, r := range allRoles {
			lit, ok := formatMySQLRoleLiteral(r)
			if !ok {
				validSpecs = false
				break
			}
			roleLiterals = append(roleLiterals, lit)
		}
		if validSpecs && len(roleLiterals) > 0 {
			usingSQL := "SHOW GRANTS FOR CURRENT_USER() USING " + strings.Join(roleLiterals, ", ")
			if roleLines, roleErr := s.queryGrantLines(ctx, ro, usingSQL); roleErr == nil {
				for _, idx := range roleGrantIdxs {
					out[idx].roleExpanded = true
				}
				for _, rl := range roleLines {
					if pg := parseGrantLine(rl); pg.valid && !pg.isRoleGrant {
						out = append(out, pg)
					}
				}
			}
		}
		return out, nil
	}

	// MariaDB: SHOW GRANTS FOR <role> (bounded BFS up to 20 roles).
	const maxRolesToInspect = 20
	queue := append([]string(nil), allRoles...)
	visited := make(map[string]bool, len(allRoles))
	allExpanded := true
	for len(queue) > 0 {
		if len(visited) >= maxRolesToInspect {
			allExpanded = false
			break
		}
		role := queue[0]
		queue = queue[1:]
		if visited[role] {
			continue
		}
		visited[role] = true
		lit, ok := formatMySQLRoleLiteral(role)
		if !ok {
			allExpanded = false
			continue
		}
		roleLines, roleErr := s.queryGrantLines(ctx, ro, "SHOW GRANTS FOR "+lit)
		if roleErr != nil {
			allExpanded = false
			continue
		}
		for _, rl := range roleLines {
			pg := parseGrantLine(rl)
			if !pg.valid {
				continue
			}
			if pg.isRoleGrant {
				if pg.grantOption {
					// Propagate WITH ADMIN OPTION from nested role grants.
					out = append(out, pg)
				}
				for _, nested := range pg.grantedRoles {
					if !visited[nested] {
						queue = append(queue, nested)
					}
				}
				continue
			}
			out = append(out, pg)
		}
	}
	if allExpanded {
		for _, idx := range roleGrantIdxs {
			out[idx].roleExpanded = true
		}
	}
	return out, nil
}

func (s *Scanner) queryGrantLines(ctx context.Context, ro *scanner.ReadOnlyDB, query string) ([]string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, fmt.Errorf("scan mysql grant row: %w", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql grants: %w", err)
	}
	return lines, nil
}

func splitRoleList(raw string) []string {
	var parts []string
	inTick := false
	inSingle := false
	start := 0
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '`':
			if !inSingle {
				if inTick && i+1 < len(raw) && raw[i+1] == '`' {
					i++
					continue
				}
				inTick = !inTick
			}
		case '\'':
			if !inTick {
				if inSingle && i+1 < len(raw) && raw[i+1] == '\'' {
					i++
					continue
				}
				inSingle = !inSingle
			}
		case ',':
			if !inTick && !inSingle {
				if p := strings.TrimSpace(raw[start:i]); p != "" {
					parts = append(parts, p)
				}
				start = i + 1
			}
		}
	}
	if p := strings.TrimSpace(raw[start:]); p != "" {
		parts = append(parts, p)
	}
	return parts
}

func unquoteRolePart(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) >= 2 && trimmed[0] == '`' && trimmed[len(trimmed)-1] == '`' {
		return strings.ReplaceAll(trimmed[1:len(trimmed)-1], "``", "`")
	}
	if len(trimmed) >= 2 && trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'' {
		return strings.ReplaceAll(trimmed[1:len(trimmed)-1], "''", "'")
	}
	return trimmed
}

func escapeMySQLSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// formatMySQLRoleLiteral turns a role token like `rol`@`%` or `rol` into a safely single-quoted literal.
func formatMySQLRoleLiteral(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	inTick := false
	inSingle := false
	atIdx := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`':
			if !inSingle {
				if inTick && i+1 < len(s) && s[i+1] == '`' {
					i++
					continue
				}
				inTick = !inTick
			}
		case '\'':
			if !inTick {
				if inSingle && i+1 < len(s) && s[i+1] == '\'' {
					i++
					continue
				}
				inSingle = !inSingle
			}
		case '@':
			if !inTick && !inSingle {
				atIdx = i
			}
		}
	}
	if atIdx < 0 {
		name := unquoteRolePart(s)
		if name == "" {
			return "", false
		}
		return "'" + escapeMySQLSingleQuote(name) + "'", true
	}
	name := unquoteRolePart(s[:atIdx])
	host := unquoteRolePart(s[atIdx+1:])
	if name == "" || host == "" {
		return "", false
	}
	return "'" + escapeMySQLSingleQuote(name) + "'@'" + escapeMySQLSingleQuote(host) + "'", true
}

func parseServerVersion(verStr, comment string) serverVersionInfo {
	v := strings.TrimSpace(verStr)
	c := strings.TrimSpace(comment)
	lowV := strings.ToLower(v)
	lowC := strings.ToLower(c)
	isMariaDB := strings.Contains(lowV, "mariadb") || strings.Contains(lowC, "mariadb")
	isAurora := !isMariaDB && (strings.Contains(lowV, "mysql_aurora") || strings.Contains(lowC, "aurora"))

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
		} else if isAurora {
			edition = "Aurora MySQL"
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
		isAurora:  isAurora,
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
		// Aurora MySQL 3.x (8.0.mysql_aurora.3.x) is based on MySQL 8.0.23+ and supports SHOW_ROUTINE.
		return ver.isAurora || ver.minor > 0 || ver.patch >= 20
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

// maskQuotedContentPreserveLen replaces every byte inside backtick (`...`), double-quoted ("..." under ANSI_QUOTES),
// and single-quoted ('...') sections with '_' while keeping exact byte length so regex SubmatchIndex offsets slice cleanly.
func maskQuotedContentPreserveLen(s string) string {
	buf := []byte(s)
	n := len(buf)
	for i := 0; i < n; {
		q := buf[i]
		if q != '`' && q != '\'' && q != '"' {
			i++
			continue
		}
		i++
		for i < n {
			if buf[i] == q {
				if i+1 < n && buf[i+1] == q {
					buf[i] = '_'
					buf[i+1] = '_'
					i += 2
					continue
				}
				i++
				break
			}
			buf[i] = '_'
			i++
		}
	}
	return string(buf)
}

func parseGrantLine(line string) parsedGrant {
	masked := maskQuotedContentPreserveLen(line)
	if idx := grantLineRe.FindStringSubmatchIndex(masked); len(idx) >= 6 {
		privRaw := strings.TrimSpace(line[idx[2]:idx[3]])
		targetRaw := strings.TrimSpace(line[idx[4]:idx[5]])
		tailMasked := masked[idx[1]:]

		privs := make([]string, 0, 4)
		for _, part := range splitCommaOutsideParens(privRaw) {
			p := strings.TrimSpace(part)
			if parenIdx := strings.IndexByte(p, '('); parenIdx >= 0 {
				p = strings.TrimSpace(p[:parenIdx])
			}
			p = strings.ToUpper(strings.Join(strings.Fields(p), " "))
			if p == "" || p == "USAGE" {
				continue
			}
			privs = append(privs, p)
		}

		targetDB, targetObj := splitGrantTarget(targetRaw)
		hasGrantOpt := strings.Contains(strings.ToUpper(tailMasked), "WITH GRANT OPTION")

		return parsedGrant{
			privileges:  privs,
			targetDB:    targetDB,
			targetObj:   targetObj,
			grantOption: hasGrantOpt,
			isGlobal:    targetDB == "*" && targetObj == "*",
			valid:       true,
		}
	}

	if idx := roleGrantLineRe.FindStringSubmatchIndex(masked); len(idx) >= 6 {
		roles := splitRoleList(line[idx[2]:idx[3]])
		if len(roles) > 0 {
			return parsedGrant{
				isRoleGrant:  true,
				grantedRoles: roles,
				grantOption:  strings.Contains(strings.ToUpper(masked), "WITH ADMIN OPTION"),
				isGlobal:     true,
				valid:        true,
			}
		}
	}

	trimmed := strings.TrimSpace(line)
	if len(trimmed) >= 6 && strings.EqualFold(trimmed[:6], "GRANT ") {
		return parsedGrant{
			unrecognizedLine: trimmed,
			isGlobal:         true,
			valid:            true,
		}
	}
	return parsedGrant{}
}

func splitCommaOutsideParens(s string) []string {
	var parts []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		if quote != 0 {
			if s[i] == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		if s[i] == '`' || s[i] == '"' {
			quote = s[i]
			continue
		}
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
	var quote byte
	dotIdx := -1
	for i := 0; i < len(s); i++ {
		if quote != 0 {
			if s[i] == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		if s[i] == '`' || s[i] == '"' {
			quote = s[i]
			continue
		}
		if s[i] == '.' {
			dotIdx = i
			break
		}
	}
	if dotIdx < 0 {
		return unquoteMySQLGrantIdent(s), "*"
	}
	return unquoteMySQLGrantIdent(s[:dotIdx]), unquoteMySQLGrantIdent(s[dotIdx+1:])
}

func unquoteMySQLGrantIdent(s string) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) >= 2 && ((trimmed[0] == '`' && trimmed[len(trimmed)-1] == '`') || (trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"')) {
		q := string(trimmed[0])
		return strings.ReplaceAll(trimmed[1:len(trimmed)-1], q+q, q)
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
		if g.unrecognizedLine != "" {
			addIssue(scanner.AuditIssue{
				Code:     "EXCESSIVE_SERVER_PERMISSION",
				Severity: string(storage.AuditAmber),
				Message:  "Unrecognized GRANT statement could not be verified as read-only",
				Detail:   "TejonMap only treats explicitly verified read-only privileges as safe.",
			})
			continue
		}
		if g.isRoleGrant {
			if g.grantOption {
				addIssue(scanner.AuditIssue{
					Code:     "EXCESSIVE_SERVER_PERMISSION",
					Severity: string(storage.AuditAmber),
					Message:  "Account holds WITH ADMIN OPTION on granted role(s)",
					Detail:   "TejonMap recommends a dedicated read-only account without role delegation privileges.",
				})
			}
			if !g.roleExpanded {
				addIssue(scanner.AuditIssue{
					Code:     "EXCESSIVE_SERVER_PERMISSION",
					Severity: string(storage.AuditAmber),
					Message:  fmt.Sprintf("Account is granted role(s) (%s) whose privileges could not be verified as read-only", strings.Join(g.grantedRoles, ", ")),
					Detail:   "Granted roles may confer write or administrative privileges; use a dedicated least-privilege read-only account.",
				})
			}
			continue
		}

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
			normPriv := normalizeMySQLPrivilege(priv)
			if g.isGlobal {
				if normPriv == "ALL" || normPriv == "ALL PRIVILEGES" || normPriv == "SUPER" {
					hasProcess = true
					hasShowView = true
					hasShowRoutine = true
				}
				if normPriv == "PROCESS" {
					hasProcess = true
				}
				if normPriv == "SHOW VIEW" {
					hasShowView = true
				}
				if normPriv == "SHOW ROUTINE" || normPriv == "SHOW CREATE ROUTINE" {
					hasShowRoutine = true
				}
				if normPriv == "SELECT" {
					hasGlobalSelect = true
				}
				if !allowedReadOnlyPrivileges[normPriv] {
					addIssue(scanner.AuditIssue{
						Code:     "EXCESSIVE_SERVER_PERMISSION",
						Severity: string(storage.AuditAmber),
						Message:  fmt.Sprintf("Account holds %s server privilege", priv),
						Detail:   "TejonMap recommends a dedicated read-only account without write or administrative privileges.",
					})
				}
				continue
			}

			if strings.EqualFold(g.targetDB, "mysql") && (g.targetObj == "*" || strings.EqualFold(g.targetObj, "proc")) && normPriv == "SELECT" {
				hasMysqlProcSelect = true
			}
			if !appliesToTarget {
				continue
			}

			if normPriv == "SHOW VIEW" || normPriv == "ALL" || normPriv == "ALL PRIVILEGES" {
				hasShowView = true
			}
			if normPriv == "SHOW ROUTINE" || normPriv == "SHOW CREATE ROUTINE" {
				hasShowRoutine = true
			}
			if !allowedReadOnlyPrivileges[normPriv] {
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
		if !hasShowRoutine && !hasGlobalSelect {
			addIssue(scanner.AuditIssue{
				Code:     "MISSING_SHOW_ROUTINE",
				Severity: string(storage.AuditRed),
				Message:  "Missing SHOW_ROUTINE server privilege",
				Detail:   "Required on MySQL 8.0.20+ (unless global SELECT on *.* is granted) to read stored procedure and function definitions in information_schema.ROUTINES.",
			})
		}
	} else if !ver.isMariaDB && ver.major == 8 {
		if !hasGlobalSelect {
			warnings = append(warnings, "On MySQL 8.0.0-8.0.19, mysql.proc does not exist and SHOW_ROUTINE is unavailable; global SELECT on *.* (or upgrading to 8.0.20+) is needed to read stored routine definitions.")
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
