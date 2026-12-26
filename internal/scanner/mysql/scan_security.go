package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	mysqldriver "github.com/go-sql-driver/mysql"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

type mysqlUserRow struct {
	user             string
	host             string
	superPriv        string
	grantPriv        string
	accountLocked    string
	isRole           string
	selectPriv       string
	insertPriv       string
	updatePriv       string
	deletePriv       string
	createPriv       string
	dropPriv         string
	alterPriv        string
	executePriv      string
	processPriv      string
	showViewPriv     string
	triggerPriv      string
	eventPriv        string
	createRoutPriv   string
	alterRoutPriv    string
	filePriv         string
	reloadPriv       string
	shutdownPriv     string
	referencesPriv   string
	indexPriv        string
	createTmpTblPriv string
	lockTablesPriv   string
	replSlavePriv    string
	replClientPriv   string
	createViewPriv   string
	createUserPriv       string
	showDBPriv           string
	createTablespacePriv string
	createRolePriv       string
	dropRolePriv         string
	deleteHistoryPriv    string
}

// isMySQLAccessDeniedErr returns true ONLY for genuine MySQL/MariaDB permission-denied errors
// (1142 TABLEACCESS_DENIED, 1143 COLUMNACCESS_DENIED, 1044 DBACCESS_DENIED).
func isMySQLAccessDeniedErr(err error) bool {
	if err == nil {
		return false
	}
	var myErr *mysqldriver.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1142 || myErr.Number == 1143 || myErr.Number == 1044
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "error 1142") ||
		strings.Contains(low, "error 1143") ||
		strings.Contains(low, "error 1044")
}

func formatMySQLPrincipal(user, host string) string {
	u := strings.TrimSpace(user)
	h := strings.TrimSpace(host)
	if h == "" {
		return u
	}
	return u + "@" + h
}

func mysqlPrincipalID(serverKey, name string) string {
	trimmed := strings.TrimSpace(name)
	if user, host, ok := strings.Cut(trimmed, "@"); ok {
		trimmed = strings.TrimSpace(user) + "@" + strings.ToLower(strings.TrimSpace(host))
	}
	return makeStableIDExact("prin", strings.ToLower(strings.TrimSpace(serverKey)), trimmed)
}

// parseInfoSchemaGrantee normalizes "'app_ro'@'10.0.%'" -> "app_ro@10.0.%".
func parseInfoSchemaGrantee(grantee string) string {
	s := strings.TrimSpace(grantee)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "'@'", "@")
	s = strings.TrimPrefix(s, "'")
	s = strings.TrimSuffix(s, "'")
	return strings.TrimSpace(s)
}

func isYes(flag string) bool {
	return strings.EqualFold(strings.TrimSpace(flag), "Y") || strings.EqualFold(strings.TrimSpace(flag), "YES")
}

func (s *Scanner) scanServerSecurity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	users, detectedMariaDB, err := s.fetchMySQLUsers(ctx, ro)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	isMariaDB := detectedMariaDB || s.EngineType() == storage.EngineMariaDB
	if err != nil {
		if !isMySQLAccessDeniedErr(err) {
			meta.PrincipalsFailed = true
			meta.PermissionsFailed = true
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql server principals skipped: %v", err))
			return nil
		}
		meta.PrincipalsFallbackOnly = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql server principals skipped: account lacks SELECT on mysql.user (showing own account only via information_schema): %v", err))
		if fbErr := s.scanInfoSchemaSecurityFallback(ctx, ro, serverID, serverKey, meta); fbErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			meta.PrincipalsFailed = true
			meta.PermissionsFailed = true
		}
		return nil
	}

	prinIndex := make(map[string]int, len(users))
	seenServerPerm := make(map[string]bool)
	for _, u := range users {
		name := formatMySQLPrincipal(u.user, u.host)
		if name == "" {
			continue
		}
		pid := mysqlPrincipalID(serverKey, name)
		pType := "MYSQL_USER"
		if isYes(u.isRole) {
			pType = "MYSQL_ROLE"
		}
		prinIndex[pid] = len(meta.Principals)
		meta.Principals = append(meta.Principals, storage.PrincipalRecord{
			ID:                    pid,
			ServerID:              serverID,
			DatabaseID:            "",
			Name:                  name,
			PrincipalType:         pType,
			IsSuperuserOrSysadmin: isYes(u.superPriv),
			IsDisabled:            isYes(u.accountLocked),
		})

		globalPrivs := []struct {
			flag string
			name string
		}{
			{u.selectPriv, "SELECT"},
			{u.insertPriv, "INSERT"},
			{u.updatePriv, "UPDATE"},
			{u.deletePriv, "DELETE"},
			{u.createPriv, "CREATE"},
			{u.dropPriv, "DROP"},
			{u.alterPriv, "ALTER"},
			{u.executePriv, "EXECUTE"},
			{u.grantPriv, "GRANT OPTION"},
			{u.superPriv, "SUPER"},
			{u.processPriv, "PROCESS"},
			{u.showViewPriv, "SHOW VIEW"},
			{u.triggerPriv, "TRIGGER"},
			{u.eventPriv, "EVENT"},
			{u.createRoutPriv, "CREATE ROUTINE"},
			{u.alterRoutPriv, "ALTER ROUTINE"},
			{u.filePriv, "FILE"},
			{u.reloadPriv, "RELOAD"},
			{u.shutdownPriv, "SHUTDOWN"},
			{u.referencesPriv, "REFERENCES"},
			{u.indexPriv, "INDEX"},
			{u.createTmpTblPriv, "CREATE TEMPORARY TABLES"},
			{u.lockTablesPriv, "LOCK TABLES"},
			{u.replSlavePriv, "REPLICATION SLAVE"},
			{u.replClientPriv, "REPLICATION CLIENT"},
			{u.createViewPriv, "CREATE VIEW"},
			{u.createUserPriv, "CREATE USER"},
			{u.showDBPriv, "SHOW DATABASES"},
			{u.createTablespacePriv, "CREATE TABLESPACE"},
			{u.createRolePriv, "CREATE ROLE"},
			{u.dropRolePriv, "DROP ROLE"},
			{u.deleteHistoryPriv, "DELETE HISTORY"},
		}
		for _, gp := range globalPrivs {
			if !isYes(gp.flag) {
				continue
			}
			permKey := pid + "|" + gp.name
			seenServerPerm[permKey] = true
			meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
				ID:             makeStableID("perm", serverKey, "", pid, "SERVER", "*", gp.name),
				ServerID:       serverID,
				DatabaseID:     "",
				PrincipalID:    pid,
				ScopeType:      "SERVER",
				ObjectName:     "*",
				PermissionName: gp.name,
				State:          "GRANT",
			})
		}
	}

	if err := s.scanMySQLRoleMemberships(ctx, ro, serverID, serverKey, isMariaDB, meta, prinIndex); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.MembershipsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql role memberships skipped: %v", err))
	}

	if err := s.scanMySQLMandatoryRoles(ctx, ro, serverID, serverKey, isMariaDB, meta, prinIndex); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.MembershipsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql mandatory_roles skipped: %v", err))
	}

	if err := s.scanMySQLGlobalGrants(ctx, ro, serverID, serverKey, isMariaDB, meta, prinIndex, seenServerPerm); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql global_grants skipped: %v", err))
	}

	if err := s.scanMySQLProxiesPriv(ctx, ro, serverID, serverKey, meta, prinIndex); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql proxies_priv skipped: %v", err))
	}

	if err := s.scanMySQLDatabaseGrants(ctx, ro, serverID, serverKey, meta, prinIndex); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql database grants skipped: %v", err))
	}

	if err := s.scanMySQLPartialRevokes(ctx, ro, serverID, serverKey, isMariaDB, meta, prinIndex); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql partial_revokes skipped: %v", err))
	}

	return nil
}

func (s *Scanner) fetchMySQLUsers(ctx context.Context, ro *scanner.ReadOnlyDB) ([]mysqlUserRow, bool, error) {
	type userQuerySpec struct {
		sql       string
		isMariaDB bool
	}
	var queries []userQuerySpec
	if s.EngineType() == storage.EngineMariaDB {
		queries = []userQuerySpec{
			{queryMySQLUsersMariaDB, true},
			{queryMySQLUsers8, false},
			{queryMySQLUsersLegacy, false},
			{queryMySQLUsersMinimal, false},
		}
	} else {
		queries = []userQuerySpec{
			{queryMySQLUsers8, false},
			{queryMySQLUsersMariaDB, true},
			{queryMySQLUsersLegacy, false},
			{queryMySQLUsersMinimal, false},
		}
	}
	var lastErr error
	for _, spec := range queries {
		qCtx, cancel := withQueryTimeout(ctx)
		rows, err := ro.QueryContext(qCtx, spec.sql)
		if err != nil {
			cancel()
			if ctx.Err() != nil {
				return nil, false, ctx.Err()
			}
			lastErr = err
			if isMySQLMissingColumnOrTable(err) {
				continue
			}
			return nil, false, err
		}
		var out []mysqlUserRow
		for rows.Next() {
			var r mysqlUserRow
			if scanErr := rows.Scan(
				&r.user, &r.host, &r.superPriv, &r.grantPriv, &r.accountLocked, &r.isRole,
				&r.selectPriv, &r.insertPriv, &r.updatePriv, &r.deletePriv,
				&r.createPriv, &r.dropPriv, &r.alterPriv, &r.executePriv,
				&r.processPriv, &r.showViewPriv, &r.triggerPriv, &r.eventPriv,
				&r.createRoutPriv, &r.alterRoutPriv,
				&r.filePriv, &r.reloadPriv, &r.shutdownPriv, &r.referencesPriv,
				&r.indexPriv, &r.createTmpTblPriv, &r.lockTablesPriv,
				&r.replSlavePriv, &r.replClientPriv, &r.createViewPriv,
				&r.createUserPriv, &r.showDBPriv,
				&r.createTablespacePriv, &r.createRolePriv, &r.dropRolePriv, &r.deleteHistoryPriv,
			); scanErr != nil {
				rows.Close()
				cancel()
				return nil, false, scanErr
			}
			out = append(out, r)
		}
		rowsErr := rows.Err()
		rows.Close()
		cancel()
		if rowsErr != nil {
			return nil, false, rowsErr
		}
		return out, spec.isMariaDB, nil
	}
	return nil, false, lastErr
}

func isMySQLMissingColumnOrTable(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "unknown column") ||
		strings.Contains(low, "doesn't exist") ||
		strings.Contains(low, "error 1054") ||
		strings.Contains(low, "error 1146")
}

func (s *Scanner) scanMySQLRoleMemberships(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	isMariaDB bool,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
) error {
	roleQueries := []string{queryMySQLRoleEdges, queryMariaDBRolesMapping}
	if isMariaDB {
		roleQueries = []string{queryMariaDBRolesMapping, queryMySQLRoleEdges}
	}
	var lastErr error
	for _, q := range roleQueries {
		qCtx, cancel := withQueryTimeout(ctx)
		rows, err := ro.QueryContext(qCtx, q)
		if err != nil {
			cancel()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = err
			if isMySQLMissingColumnOrTable(err) || isMySQLAccessDeniedErr(err) {
				continue
			}
			return err
		}
		for rows.Next() {
			var roleUser, roleHost, memberUser, memberHost string
			if scanErr := rows.Scan(&roleUser, &roleHost, &memberUser, &memberHost); scanErr != nil {
				rows.Close()
				cancel()
				return scanErr
			}
			roleName := formatMySQLPrincipal(roleUser, roleHost)
			memberName := formatMySQLPrincipal(memberUser, memberHost)
			if roleName == "" || memberName == "" {
				continue
			}
			roleID := mysqlPrincipalID(serverKey, roleName)
			memberID := mysqlPrincipalID(serverKey, memberName)
			if idx, ok := prinIndex[roleID]; ok {
				meta.Principals[idx].PrincipalType = "MYSQL_ROLE"
			} else {
				continue
			}
			if _, ok := prinIndex[memberID]; !ok {
				continue
			}
			meta.Memberships = append(meta.Memberships, storage.MembershipRecord{
				ID:                makeStableID("mem", serverKey, "", memberID, roleID),
				ServerID:          serverID,
				DatabaseID:        "",
				MemberPrincipalID: memberID,
				RolePrincipalID:   roleID,
			})
		}
		rowsErr := rows.Err()
		rows.Close()
		cancel()
		return rowsErr
	}
	if isMySQLMissingColumnOrTable(lastErr) {
		// MySQL 5.7 has neither role_edges nor roles_mapping: not an error.
		return nil
	}
	return lastErr
}

func isMySQLUnknownSysVarErr(err error) bool {
	if err == nil {
		return false
	}
	var myErr *mysqldriver.MySQLError
	if errors.As(err, &myErr) && myErr.Number == 1193 {
		return true
	}
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "error 1193") || strings.Contains(low, "unknown system variable")
}

func parseMySQLMandatoryRoles(raw string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	escaped := false
	flush := func() {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok == "" {
			return
		}
		unquote := func(s string) string {
			s = strings.TrimSpace(s)
			if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '`' && s[len(s)-1] == '`') || (s[0] == '"' && s[len(s)-1] == '"')) {
				return s[1 : len(s)-1]
			}
			return s
		}
		// Split on '@' outside quotes.
		atIdx := -1
		var q byte
		for i := 0; i < len(tok); i++ {
			c := tok[i]
			if q != 0 {
				if c == q {
					q = 0
				}
				continue
			}
			if c == '\'' || c == '`' || c == '"' {
				q = c
				continue
			}
			if c == '@' {
				atIdx = i
				break
			}
		}
		if atIdx >= 0 {
			user := unquote(tok[:atIdx])
			host := unquote(tok[atIdx+1:])
			if user != "" {
				if host == "" {
					host = "%"
				}
				out = append(out, formatMySQLPrincipal(user, host))
			}
			return
		}
		if user := unquote(tok); user != "" {
			out = append(out, formatMySQLPrincipal(user, "%"))
		}
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && quote != 0 {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			cur.WriteByte(c)
			continue
		}
		if c == '\'' || c == '`' || c == '"' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == ',' {
			flush()
			continue
		}
		cur.WriteByte(c)
	}
	flush()
	return out
}

func (s *Scanner) scanMySQLMandatoryRoles(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	isMariaDB bool,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
) error {
	if isMariaDB {
		return nil
	}
	qCtx, cancel := withQueryTimeout(ctx)
	var raw string
	err := ro.QueryRowContext(qCtx, queryMySQLMandatoryRoles).Scan(&raw)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if isMySQLUnknownSysVarErr(err) || isMySQLAccessDeniedErr(err) {
			return nil
		}
		return err
	}
	roleNames := parseMySQLMandatoryRoles(raw)
	if len(roleNames) == 0 {
		return nil
	}
	existing := make(map[string]bool, len(meta.Memberships))
	for _, m := range meta.Memberships {
		existing[m.MemberPrincipalID+"|"+m.RolePrincipalID] = true
	}
	for _, roleName := range roleNames {
		roleID := mysqlPrincipalID(serverKey, roleName)
		idx, ok := prinIndex[roleID]
		if !ok {
			continue
		}
		meta.Principals[idx].PrincipalType = "MYSQL_ROLE"
	}
	for _, roleName := range roleNames {
		roleID := mysqlPrincipalID(serverKey, roleName)
		if _, ok := prinIndex[roleID]; !ok {
			continue
		}
		for _, p := range meta.Principals {
			if p.ID == roleID || p.PrincipalType == "MYSQL_ROLE" {
				continue
			}
			low := strings.ToLower(strings.TrimSpace(p.Name))
			if strings.HasPrefix(low, "mysql.") || strings.HasPrefix(low, "mariadb.") {
				continue
			}
			key := p.ID + "|" + roleID
			if existing[key] {
				continue
			}
			existing[key] = true
			meta.Memberships = append(meta.Memberships, storage.MembershipRecord{
				ID:                makeStableID("mem", serverKey, "", p.ID, roleID),
				ServerID:          serverID,
				DatabaseID:        "",
				MemberPrincipalID: p.ID,
				RolePrincipalID:   roleID,
			})
		}
	}
	return nil
}

func unescapeMySQLIdentifierPattern(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for i := 0; i < len(p); i++ {
		if p[i] == '\\' && i+1 < len(p) && (p[i+1] == '_' || p[i+1] == '%') {
			b.WriteByte(p[i+1])
			i++
			continue
		}
		b.WriteByte(p[i])
	}
	return b.String()
}

func (s *Scanner) scanMySQLPartialRevokes(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	isMariaDB bool,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
) error {
	if isMariaDB {
		return nil
	}
	qCtx, cancel := withQueryTimeout(ctx)
	rows, err := ro.QueryContext(qCtx, queryMySQLPartialRevokes)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if isMySQLMissingColumnOrTable(err) || isMySQLAccessDeniedErr(err) {
			return nil
		}
		return err
	}
	defer func() {
		rows.Close()
		cancel()
	}()

	type restrictionEntry struct {
		Database   string   `json:"Database"`
		Privileges []string `json:"Privileges"`
	}
	seen := make(map[string]bool)
	for _, p := range meta.Permissions {
		if p.State == "DENY" && p.ScopeType == "DATABASE" {
			seen[p.PrincipalID+"|"+p.ObjectName+"|"+strings.ToUpper(p.PermissionName)] = true
		}
	}
	for rows.Next() {
		var user, host, restrictionsRaw string
		if scanErr := rows.Scan(&user, &host, &restrictionsRaw); scanErr != nil {
			return scanErr
		}
		pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
		if _, ok := prinIndex[pid]; !ok {
			continue
		}
		trimmed := strings.TrimSpace(restrictionsRaw)
		if trimmed == "" || trimmed == "null" || trimmed == "[]" {
			continue
		}
		var entries []restrictionEntry
		if unmarshalErr := json.Unmarshal([]byte(trimmed), &entries); unmarshalErr != nil {
			continue
		}
		for _, entry := range entries {
			literalDB := strings.TrimSpace(unescapeMySQLIdentifierPattern(entry.Database))
			if literalDB == "" {
				continue
			}
			// G27: literal match only — never wildcard-expand partial revokes.
			matchedDB := literalDB
			for _, db := range meta.Databases {
				if db.Name == literalDB {
					matchedDB = db.Name
					break
				}
			}
			for _, priv := range entry.Privileges {
				pUpper := strings.ToUpper(strings.Join(strings.Fields(priv), " "))
				if pUpper == "" || pUpper == "USAGE" {
					continue
				}
				k := pid + "|" + matchedDB + "|" + pUpper
				if seen[k] {
					continue
				}
				seen[k] = true
				meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
					ID:             makeStableID("perm", serverKey, "", pid, "DATABASE", matchedDB, pUpper, "DENY"),
					ServerID:       serverID,
					DatabaseID:     "",
					PrincipalID:    pid,
					ScopeType:      "DATABASE",
					ObjectName:     matchedDB,
					PermissionName: pUpper,
					State:          "DENY",
				})
			}
		}
	}
	return rows.Err()
}

func (s *Scanner) scanMySQLGlobalGrants(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	isMariaDB bool,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
	seenServerPerm map[string]bool,
) error {
	if isMariaDB {
		// MariaDB stores granular 10.5+ global privileges (BINLOG ADMIN, CONNECTION ADMIN,
		// READ_ONLY ADMIN, SET USER, etc.) in mysql.global_priv / information_schema.USER_PRIVILEGES
		// and does not have MySQL 8's mysql.global_grants table.
		return s.scanMariaDBUserPrivilegesSupplement(ctx, ro, serverID, serverKey, meta, prinIndex, seenServerPerm)
	}
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryMySQLGlobalGrants)
	if err != nil {
		if isMySQLMissingColumnOrTable(err) {
			return s.scanMariaDBUserPrivilegesSupplement(ctx, ro, serverID, serverKey, meta, prinIndex, seenServerPerm)
		}
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var user, host, priv, withGrant string
		if err := rows.Scan(&user, &host, &priv, &withGrant); err != nil {
			return err
		}
		pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
		if _, ok := prinIndex[pid]; !ok {
			continue
		}
		pUpper := strings.ToUpper(strings.TrimSpace(priv))
		if pUpper == "" {
			continue
		}
		permKey := pid + "|" + pUpper
		if seenServerPerm[permKey] {
			continue
		}
		seenServerPerm[permKey] = true
		state := "GRANT"
		if isYes(withGrant) {
			state = "GRANT_WITH_GRANT_OPTION"
		}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, "", pid, "SERVER", "*", pUpper, state),
			ServerID:       serverID,
			DatabaseID:     "",
			PrincipalID:    pid,
			ScopeType:      "SERVER",
			ObjectName:     "*",
			PermissionName: pUpper,
			State:          state,
		})
	}
	return rows.Err()
}

// MariaDB 10.5+ granular global privileges stored in bits 30..39 of mysql.global_priv.Priv $.access
// (bits 0..29 are already exposed by the mysql.user compatibility view).
var mariaDBExtendedAccessBits = []struct {
	bit  uint64
	name string
}{
	{1 << 30, "SET USER"},
	{1 << 31, "FEDERATED ADMIN"},
	{1 << 32, "CONNECTION ADMIN"},
	{1 << 33, "READ_ONLY ADMIN"},
	{1 << 34, "REPLICATION SLAVE ADMIN"},
	{1 << 35, "REPLICATION MASTER ADMIN"},
	{1 << 36, "BINLOG ADMIN"},
	{1 << 37, "BINLOG REPLAY"},
	{1 << 38, "SLAVE MONITOR"},
	{1 << 39, "SHOW CREATE ROUTINE"},
}

func (s *Scanner) scanMariaDBUserPrivilegesSupplement(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
	seenServerPerm map[string]bool,
) error {
	// 1. Read MariaDB 10.5+ extended access bits (30..39) from mysql.global_priv when permitted.
	gpCtx, gpCancel := withQueryTimeout(ctx)
	gpRows, gpErr := ro.QueryContext(gpCtx, queryMariaDBGlobalPriv)
	if gpErr == nil {
		for gpRows.Next() {
			var user, host, accessRaw string
			if err := gpRows.Scan(&user, &host, &accessRaw); err != nil {
				continue
			}
			pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
			if _, ok := prinIndex[pid]; !ok {
				continue
			}
			mask, err := strconv.ParseUint(strings.TrimSpace(accessRaw), 10, 64)
			if err != nil || mask == 0 {
				continue
			}
			for _, entry := range mariaDBExtendedAccessBits {
				if mask&entry.bit == 0 {
					continue
				}
				permKey := pid + "|" + entry.name
				if seenServerPerm[permKey] {
					continue
				}
				seenServerPerm[permKey] = true
				meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
					ID:             makeStableID("perm", serverKey, "", pid, "SERVER", "*", entry.name),
					ServerID:       serverID,
					DatabaseID:     "",
					PrincipalID:    pid,
					ScopeType:      "SERVER",
					ObjectName:     "*",
					PermissionName: entry.name,
					State:          "GRANT",
				})
			}
		}
		gpRows.Close()
	}
	gpCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// 2. Also merge information_schema.USER_PRIVILEGES (best-effort supplement for future privileges).
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryInfoSchemaUserPrivsWithGrant)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var grantee, priv, isGrantable string
		if err := rows.Scan(&grantee, &priv, &isGrantable); err != nil {
			return nil
		}
		name := parseInfoSchemaGrantee(grantee)
		if name == "" {
			continue
		}
		pid := mysqlPrincipalID(serverKey, name)
		if _, ok := prinIndex[pid]; !ok {
			continue
		}
		pUpper := strings.ToUpper(strings.Join(strings.Fields(priv), " "))
		if pUpper == "" || pUpper == "USAGE" {
			continue
		}
		permKey := pid + "|" + pUpper
		if seenServerPerm[permKey] {
			continue
		}
		seenServerPerm[permKey] = true
		state := "GRANT"
		if isYes(isGrantable) {
			state = "GRANT_WITH_GRANT_OPTION"
		}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, "", pid, "SERVER", "*", pUpper, state),
			ServerID:       serverID,
			DatabaseID:     "",
			PrincipalID:    pid,
			ScopeType:      "SERVER",
			ObjectName:     "*",
			PermissionName: pUpper,
			State:          state,
		})
	}
	return nil
}

func (s *Scanner) scanMySQLProxiesPriv(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryMySQLProxiesPriv)
	if err != nil {
		if isMySQLMissingColumnOrTable(err) {
			return nil
		}
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var host, user, proxiedHost, proxiedUser string
		var withGrant int
		if err := rows.Scan(&host, &user, &proxiedHost, &proxiedUser, &withGrant); err != nil {
			return err
		}
		pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
		if _, ok := prinIndex[pid]; !ok {
			continue
		}
		target := formatMySQLPrincipal(proxiedUser, proxiedHost)
		if strings.TrimSpace(proxiedUser) == "" {
			target = "*"
		}
		state := "GRANT"
		if withGrant != 0 {
			state = "GRANT_WITH_GRANT_OPTION"
		}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, "", pid, "PROXY", target, "PROXY", state),
			ServerID:       serverID,
			DatabaseID:     "",
			PrincipalID:    pid,
			ScopeType:      "PROXY",
			ObjectName:     target,
			PermissionName: "PROXY",
			State:          state,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanMySQLDatabaseGrants(
	ctx context.Context,
	ro *scanner.ReadOnlyDB,
	serverID, serverKey string,
	meta *scanner.ServerMeta,
	prinIndex map[string]int,
) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryMySQLDBGrants)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			host, dbPattern, user string
			sel, ins, upd, del    string
			cre, drp, alt, exe    string
			gnt, trg, evt, cvw    string
			svw, crt, art         string
			ref, idx, tmp, lck    string
		)
		if err := rows.Scan(
			&host, &dbPattern, &user,
			&sel, &ins, &upd, &del,
			&cre, &drp, &alt, &exe,
			&gnt, &trg, &evt, &cvw,
			&svw, &crt, &art,
			&ref, &idx, &tmp, &lck,
		); err != nil {
			return err
		}
		name := formatMySQLPrincipal(user, host)
		pid := mysqlPrincipalID(serverKey, name)
		if _, ok := prinIndex[pid]; !ok {
			continue
		}

		matchedDBs := matchGrantPatternToDatabases(dbPattern, meta.Databases)
		dbPrivs := []struct {
			flag string
			name string
		}{
			{sel, "SELECT"},
			{ins, "INSERT"},
			{upd, "UPDATE"},
			{del, "DELETE"},
			{cre, "CREATE"},
			{drp, "DROP"},
			{alt, "ALTER"},
			{exe, "EXECUTE"},
			{gnt, "GRANT OPTION"},
			{trg, "TRIGGER"},
			{evt, "EVENT"},
			{cvw, "CREATE VIEW"},
			{svw, "SHOW VIEW"},
			{crt, "CREATE ROUTINE"},
			{art, "ALTER ROUTINE"},
			{ref, "REFERENCES"},
			{idx, "INDEX"},
			{tmp, "CREATE TEMPORARY TABLES"},
			{lck, "LOCK TABLES"},
		}
		for _, dbName := range matchedDBs {
			for _, p := range dbPrivs {
				if !isYes(p.flag) {
					continue
				}
				meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
					ID:             makeStableID("perm", serverKey, "", pid, "DATABASE", dbName, p.name),
					ServerID:       serverID,
					DatabaseID:     "",
					PrincipalID:    pid,
					ScopeType:      "DATABASE",
					ObjectName:     dbName,
					PermissionName: p.name,
					State:          "GRANT",
				})
			}
		}
	}
	return rows.Err()
}

func matchGrantPatternToDatabases(pattern string, dbs []scanner.DatabaseInfo) []string {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return nil
	}
	var matched []string
	for _, db := range dbs {
		if targetMatchesDB(p, db.Name) {
			matched = append(matched, db.Name)
		}
	}
	if len(matched) == 0 {
		// Unescape literal \_ and \% so escaped DB names still match when not in meta.Databases.
		hasUnescapedWildcard := false
		var unescaped strings.Builder
		for i := 0; i < len(p); i++ {
			if p[i] == '\\' && i+1 < len(p) && (p[i+1] == '_' || p[i+1] == '%') {
				unescaped.WriteByte(p[i+1])
				i++
				continue
			}
			if p[i] == '%' || p[i] == '_' {
				hasUnescapedWildcard = true
				break
			}
			unescaped.WriteByte(p[i])
		}
		if !hasUnescapedWildcard {
			return []string{unescaped.String()}
		}
	}
	return matched
}

func (s *Scanner) scanInfoSchemaSecurityFallback(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	seenPrin := make(map[string]bool)
	ensurePrin := func(name string) string {
		pid := mysqlPrincipalID(serverKey, name)
		if !seenPrin[pid] {
			seenPrin[pid] = true
			meta.Principals = append(meta.Principals, storage.PrincipalRecord{
				ID:            pid,
				ServerID:      serverID,
				DatabaseID:    "",
				Name:          name,
				PrincipalType: "MYSQL_USER",
			})
		}
		return pid
	}

	qCtx, cancel := withQueryTimeout(ctx)
	rows, err := ro.QueryContext(qCtx, queryInfoSchemaUserPrivs)
	if err != nil {
		cancel()
		return err
	}
	for rows.Next() {
		var grantee, priv string
		if scanErr := rows.Scan(&grantee, &priv); scanErr != nil {
			rows.Close()
			cancel()
			return scanErr
		}
		name := parseInfoSchemaGrantee(grantee)
		if name == "" {
			continue
		}
		pid := ensurePrin(name)
		pUpper := strings.ToUpper(strings.TrimSpace(priv))
		if pUpper == "" || pUpper == "USAGE" {
			continue
		}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, "", pid, "SERVER", "*", pUpper),
			ServerID:       serverID,
			DatabaseID:     "",
			PrincipalID:    pid,
			ScopeType:      "SERVER",
			ObjectName:     "*",
			PermissionName: pUpper,
			State:          "GRANT",
		})
	}
	rowsErr := rows.Err()
	rows.Close()
	cancel()
	if rowsErr != nil {
		return rowsErr
	}

	qCtx2, cancel2 := withQueryTimeout(ctx)
	sRows, err := ro.QueryContext(qCtx2, queryInfoSchemaSchemaPrivs)
	if err != nil {
		cancel2()
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql schema_privileges fallback skipped: %v", err))
		return nil
	}
	for sRows.Next() {
		var grantee, schemaName, priv string
		if scanErr := sRows.Scan(&grantee, &schemaName, &priv); scanErr != nil {
			sRows.Close()
			cancel2()
			return scanErr
		}
		name := parseInfoSchemaGrantee(grantee)
		if name == "" {
			continue
		}
		pid := ensurePrin(name)
		pUpper := strings.ToUpper(strings.TrimSpace(priv))
		if pUpper == "" || pUpper == "USAGE" {
			continue
		}
		for _, dbName := range matchGrantPatternToDatabases(schemaName, meta.Databases) {
			meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
				ID:             makeStableID("perm", serverKey, "", pid, "DATABASE", dbName, pUpper),
				ServerID:       serverID,
				DatabaseID:     "",
				PrincipalID:    pid,
				ScopeType:      "DATABASE",
				ObjectName:     dbName,
				PermissionName: pUpper,
				State:          "GRANT",
			})
		}
	}
	sRowsErr := sRows.Err()
	sRows.Close()
	cancel2()
	return sRowsErr
}

// scanDBSecurity extracts table- and routine-level permissions for dbName.
// Joins against mysql.user so every PrincipalID matches an existing server-level principal.
func (s *Scanner) scanDBSecurity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	rows, err := ro.QueryContext(qCtx, queryMySQLTablesPriv, dbName)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !isMySQLAccessDeniedErr(err) {
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions in %q skipped: %v", dbName, err))
			return nil
		}
		// Fallback to information_schema.TABLE_PRIVILEGES/COLUMN_PRIVILEGES ONLY on 1142/1143/1044.
		snap.SecurityFallbackOnly = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions in %q partial: account lacks SELECT on mysql.tables_priv/procs_priv", dbName))
		if fbErr := s.scanInfoSchemaTablePrivsFallback(ctx, ro, serverID, serverKey, dbName, snap); fbErr != nil {
			return fbErr
		}
		if colFbErr := s.scanInfoSchemaColumnPrivsFallback(ctx, ro, serverID, serverKey, dbName, snap); colFbErr != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return nil
	}
	for rows.Next() {
		var host, user, tableName, privSet string
		if scanErr := rows.Scan(&host, &user, &tableName, &privSet); scanErr != nil {
			rows.Close()
			cancel()
			return scanErr
		}
		pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
		for _, priv := range splitMySQLPrivSet(privSet) {
			snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
				ID:             makeStableID("perm", serverKey, dbName, pid, "TABLE", tableName, priv),
				ServerID:       serverID,
				PrincipalID:    pid,
				ScopeType:      "TABLE",
				ObjectName:     tableName,
				PermissionName: priv,
				State:          "GRANT",
			})
		}
	}
	rowsErr := rows.Err()
	rows.Close()
	cancel()
	if rowsErr != nil {
		return rowsErr
	}

	qCtx2, cancel2 := withQueryTimeout(ctx)
	pRows, err := ro.QueryContext(qCtx2, queryMySQLProcsPriv, dbName)
	if err != nil {
		cancel2()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine permissions in %q skipped: %v", dbName, err))
	} else {
		for pRows.Next() {
			var host, user, routineName, privSet string
			if scanErr := pRows.Scan(&host, &user, &routineName, &privSet); scanErr != nil {
				pRows.Close()
				cancel2()
				return scanErr
			}
			pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
			for _, priv := range splitMySQLPrivSet(privSet) {
				snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
					ID:             makeStableID("perm", serverKey, dbName, pid, "ROUTINE", routineName, priv),
					ServerID:       serverID,
					PrincipalID:    pid,
					ScopeType:      "ROUTINE",
					ObjectName:     routineName,
					PermissionName: priv,
					State:          "GRANT",
				})
			}
		}
		pRowsErr := pRows.Err()
		pRows.Close()
		cancel2()
		if pRowsErr != nil {
			return pRowsErr
		}
	}

	// D18: column-level privileges (mysql.columns_priv).
	qCtx3, cancel3 := withQueryTimeout(ctx)
	cRows, err := ro.QueryContext(qCtx3, queryMySQLColumnsPriv, dbName)
	if err != nil {
		cancel3()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if isMySQLAccessDeniedErr(err) {
			snap.SecurityFallbackOnly = true
			_ = s.scanInfoSchemaColumnPrivsFallback(ctx, ro, serverID, serverKey, dbName, snap)
		} else {
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("column permissions in %q skipped: %v", dbName, err))
		}
		return nil
	}
	for cRows.Next() {
		var host, user, tableName, colName, privSet string
		if scanErr := cRows.Scan(&host, &user, &tableName, &colName, &privSet); scanErr != nil {
			cRows.Close()
			cancel3()
			return scanErr
		}
		pid := mysqlPrincipalID(serverKey, formatMySQLPrincipal(user, host))
		objName := tableName + "." + colName
		for _, priv := range splitMySQLPrivSet(privSet) {
			snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
				ID:             makeStableID("perm", serverKey, dbName, pid, "COLUMN", objName, priv),
				ServerID:       serverID,
				PrincipalID:    pid,
				ScopeType:      "COLUMN",
				ObjectName:     objName,
				PermissionName: priv,
				State:          "GRANT",
			})
		}
	}
	cRowsErr := cRows.Err()
	cRows.Close()
	cancel3()
	return cRowsErr
}

func (s *Scanner) scanInfoSchemaColumnPrivsFallback(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryInfoSchemaColumnPrivs, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var grantee, tableName, colName, priv string
		if err := rows.Scan(&grantee, &tableName, &colName, &priv); err != nil {
			return err
		}
		name := parseInfoSchemaGrantee(grantee)
		if name == "" {
			continue
		}
		pid := mysqlPrincipalID(serverKey, name)
		pUpper := strings.ToUpper(strings.TrimSpace(priv))
		if pUpper == "" || pUpper == "USAGE" {
			continue
		}
		objName := tableName + "." + colName
		snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, dbName, pid, "COLUMN", objName, pUpper),
			ServerID:       serverID,
			PrincipalID:    pid,
			ScopeType:      "COLUMN",
			ObjectName:     objName,
			PermissionName: pUpper,
			State:          "GRANT",
		})
	}
	return rows.Err()
}

func (s *Scanner) scanInfoSchemaTablePrivsFallback(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryInfoSchemaTablePrivs, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var grantee, tableName, priv string
		if err := rows.Scan(&grantee, &tableName, &priv); err != nil {
			return err
		}
		name := parseInfoSchemaGrantee(grantee)
		if name == "" {
			continue
		}
		pid := mysqlPrincipalID(serverKey, name)
		pUpper := strings.ToUpper(strings.TrimSpace(priv))
		if pUpper == "" || pUpper == "USAGE" {
			continue
		}
		snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
			ID:             makeStableID("perm", serverKey, dbName, pid, "TABLE", tableName, pUpper),
			ServerID:       serverID,
			PrincipalID:    pid,
			ScopeType:      "TABLE",
			ObjectName:     tableName,
			PermissionName: pUpper,
			State:          "GRANT",
		})
	}
	return rows.Err()
}

func splitMySQLPrivSet(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToUpper(strings.Join(strings.Fields(part), " "))
		if p == "" || p == "USAGE" {
			continue
		}
		if p == "GRANT" {
			p = "GRANT OPTION"
		}
		out = append(out, p)
	}
	return out
}
