package exporter

import (
	"strings"

	"tejonmap/internal/storage"
)

func formatServerEngineMeta(srv storage.ServerRecord, scrub func(string) string) string {
	parts := make([]string, 0, 3)
	if eng := strings.TrimSpace(string(srv.Engine)); eng != "" {
		parts = append(parts, eng)
	}
	if ver := strings.TrimSpace(scrub(srv.EngineVersion)); ver != "" {
		parts = append(parts, ver)
	}
	if ed := strings.TrimSpace(scrub(srv.EngineEdition)); ed != "" && !strings.Contains(strings.ToLower(srv.EngineVersion), strings.ToLower(ed)) {
		parts = append(parts, ed)
	}
	return strings.Join(parts, " · ")
}

func dialectRulesLine(engine storage.EngineKind) string {
	switch engine {
	case storage.EngineMSSQL:
		return "T-SQL (SQL Server): use TOP N (or OFFSET/FETCH with ORDER BY), [bracket] identifiers, ISNULL()/COALESCE(), GETDATE(), NVARCHAR, schema.table (default dbo)."
	case storage.EnginePostgres:
		return "PostgreSQL: use LIMIT N, \"double-quote\" case-sensitive identifiers, COALESCE(), NOW(), ILIKE, schema.table (default public)."
	case storage.EngineMySQL:
		return "MySQL: use LIMIT N, `backtick` identifiers, IFNULL()/COALESCE(), NOW(), db.table."
	case storage.EngineMariaDB:
		return "MariaDB: use LIMIT N, `backtick` identifiers, IFNULL()/COALESCE(), NOW(), db.table."
	default:
		return ""
	}
}

func collectDialectRules(servers []storage.ServerRecord) []string {
	seen := make(map[storage.EngineKind]struct{}, len(servers))
	var out []string
	for _, srv := range servers {
		if srv.Engine == "" {
			continue
		}
		if _, ok := seen[srv.Engine]; ok {
			continue
		}
		seen[srv.Engine] = struct{}{}
		if line := dialectRulesLine(srv.Engine); line != "" {
			out = append(out, line)
		}
	}
	return out
}
