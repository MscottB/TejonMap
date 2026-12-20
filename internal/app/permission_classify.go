package app

import "strings"

var (
	permAdminExact = map[string]bool{
		"CONTROL":                            true,
		"CONTROL_SERVER":                     true,
		"TAKE_OWNERSHIP":                     true,
		"IMPERSONATE":                        true,
		"ALTER":                              true,
		"CREATE":                             true,
		"DROP":                               true,
		"SUPER":                              true,
		"GRANT_OPTION":                       true,
		"ALL":                                true,
		"ALL_PRIVILEGES":                     true,
		"ADMIN":                              true,
		"SHUTDOWN":                           true,
		"AUTHENTICATE":                       true,
		"FILE":                               true,
		"RELOAD":                             true,
		"PROXY":                              true,
		"SET_USER":                           true,
		"SET_USER_ID":                        true,
		"SET_ANY_DEFINER":                    true,
		"SYSTEM_USER":                        true,
		"REPLICATION_SLAVE":                  true,
		"ADMINISTER_BULK_OPERATIONS":         true,
		"ADMINISTER_DATABASE_BULK_OPERATIONS": true,
		"BACKUP_DATABASE":                    true,
		"BACKUP_LOG":                         true,
		"CONNECT_ANY_DATABASE":               true,
		"EXECUTE_ANY_EXTERNAL_SCRIPT":        true,
		"EXTERNAL_ACCESS_ASSEMBLY":           true,
		"UNSAFE_ASSEMBLY":                    true,
		"CREATE_USER":                        true,
		"CREATE_ROLE":                        true,
		"DROP_ROLE":                          true,
		"CREATE_TABLESPACE":                  true,
		"FIREWALL_EXEMPT":                    true,
		"ALLOW_NONEXISTENT_DEFINER":          true,
		"FLUSH_OPTIMIZER_COSTS":              true,
		"FLUSH_STATUS":                       true,
		"FLUSH_TABLES":                       true,
		"FLUSH_USER_RESOURCES":               true,
		"FLUSH_PRIVILEGES":                   true,
		"SKIP_QUERY_REWRITE":                 true,
	}

	permWriteExact = map[string]bool{
		"INSERT":         true,
		"UPDATE":         true,
		"DELETE":         true,
		"DELETE_HISTORY": true,
		"TRUNCATE":       true,
		"REFERENCES":     true,
		"TRIGGER":        true,
		"INDEX":          true,
		"LOCK_TABLES":    true,
		"EVENT":          true,
		"WRITE":          true,
		"MAINTAIN":       true,
	}

	permReadExact = map[string]bool{
		"SELECT":                     true,
		"SELECT_ALL_USER_SECURABLES": true,
		"UNMASK":                     true,
		"REPLICATION_CLIENT":         true,
		"REPLICA_MONITOR":            true,
		"SLAVE_MONITOR":              true,
		"BINLOG_MONITOR":             true,
		"VIEW_DEFINITION":            true,
		"VIEW_ANY_DEFINITION":        true,
		"VIEW_SERVER_STATE":          true,
		"VIEW_DATABASE_STATE":        true,
		"SHOWPLAN":                   true,
		"SHOW_DATABASES":             true,
		"SHOW_VIEW":                  true,
		"SHOW_ROUTINE":               true,
		"PROCESS":                    true,
		"READ":                       true,
	}

	permBasicExact = map[string]bool{
		"CONNECT":           true,
		"CONNECT_SQL":       true,
		"USAGE":             true,
		"TEMPORARY":         true,
		"TEMP":              true,
		"VIEW_ANY_DATABASE": true,
	}
)

// classifyPermissionCategory is the single backend classification table kept in sync with
// frontend/src/utils/permissionGroups.ts. It normalizes spaces and underscores so MySQL 8
// ("BINLOG_ADMIN") and MariaDB ("BINLOG ADMIN") classify identically.
func classifyPermissionCategory(state, permissionName string) string {
	st := strings.ToUpper(strings.TrimSpace(state))
	if strings.Contains(st, "DENY") {
		return "deny"
	}

	norm := strings.ToUpper(strings.TrimSpace(permissionName))
	normUS := strings.ReplaceAll(norm, " ", "_")
	if permAdminExact[normUS] ||
		strings.HasPrefix(norm, "ALTER ") ||
		strings.HasPrefix(norm, "CREATE ") ||
		strings.HasPrefix(norm, "CONTROL ") ||
		strings.HasPrefix(norm, "DROP ") ||
		strings.HasPrefix(norm, "IMPERSONATE ") ||
		strings.HasPrefix(norm, "AUTHENTICATE ") ||
		strings.HasPrefix(norm, "GRANT ANY ") ||
		strings.HasPrefix(norm, "ADMINISTER ") ||
		strings.HasPrefix(norm, "BACKUP ") ||
		strings.HasPrefix(norm, "RESTORE ") ||
		strings.HasSuffix(normUS, "_ADMIN") {
		return "admin"
	}
	if permWriteExact[normUS] {
		return "write"
	}
	if normUS == "EXECUTE" || normUS == "EXEC" {
		return "execute"
	}
	if permBasicExact[normUS] {
		return "basic"
	}
	if permReadExact[normUS] || strings.HasPrefix(norm, "VIEW ") || strings.HasPrefix(norm, "SHOW ") {
		return "read"
	}
	return "other"
}
