package analyzer

import (
	"strconv"
	"strings"

	"tejonmap/internal/storage"
)

// UnmappedNode represents an external link whose target server could not be matched automatically
// (for example, an OS-level ODBC DSN via MSDASQL).
type UnmappedNode struct {
	LinkID         string `json:"link_id"`
	SourceServerID string `json:"source_server_id"`
	LinkName       string `json:"link_name"`
	Provider       string `json:"provider"`
	TargetRaw      string `json:"target_raw"`
}

// ResolveLinks correlates ExternalLinkRecord and CodeReferenceRecord entries against known
// servers and databases without mutating the input slices, returning unresolved links as UnmappedNodes.
func ResolveLinks(
	servers []storage.ServerRecord,
	dbs []storage.DatabaseRecord,
	links []storage.ExternalLinkRecord,
	refs []storage.CodeReferenceRecord,
) ([]storage.ExternalLinkRecord, []storage.CodeReferenceRecord, []UnmappedNode) {
	dbByID := make(map[string]storage.DatabaseRecord, len(dbs))
	dbsByServer := make(map[string][]storage.DatabaseRecord)
	for _, db := range dbs {
		dbByID[db.ID] = db
		dbsByServer[db.ServerID] = append(dbsByServer[db.ServerID], db)
	}

	resolvedLinks := make([]storage.ExternalLinkRecord, len(links))
	linksByServer := make(map[string][]storage.ExternalLinkRecord)
	var unmapped []UnmappedNode

	for i, lnk := range links {
		resolved := lnk
		targetSrvID := resolveServerForLink(resolved, servers)
		if targetSrvID != "" {
			resolved.ResolvedServerID = targetSrvID
			if resolved.TargetDB != "" {
				resolved.ResolvedDatabaseID = findDatabaseID(dbsByServer[targetSrvID], resolved.TargetDB)
			}
		} else {
			targetRaw := resolved.TargetRaw
			if targetRaw == "" {
				targetRaw = resolved.TargetHost
			}
			unmapped = append(unmapped, UnmappedNode{
				LinkID:         resolved.ID,
				SourceServerID: resolved.SourceServerID,
				LinkName:       resolved.Name,
				Provider:       resolved.Provider,
				TargetRaw:      targetRaw,
			})
		}
		resolvedLinks[i] = resolved
		linksByServer[resolved.SourceServerID] = append(linksByServer[resolved.SourceServerID], resolved)
	}

	resolvedRefs := make([]storage.CodeReferenceRecord, len(refs))
	for i, ref := range refs {
		resolved := ref
		sourceServerID := ""
		if srcDB, ok := dbByID[resolved.SourceDatabaseID]; ok {
			sourceServerID = srcDB.ServerID
		}

		switch resolved.RefKind {
		case "3part":
			if sourceServerID != "" {
				resolved.ResolvedServerID = sourceServerID
				if resolved.TargetDBRaw != "" {
					resolved.ResolvedDatabaseID = findDatabaseID(dbsByServer[sourceServerID], resolved.TargetDBRaw)
				}
			}
		default:
			targetDBName := resolved.TargetDBRaw
			if matchedLink, ok := findMatchingLink(linksByServer[sourceServerID], resolved.TargetServerRaw); ok && matchedLink.ResolvedServerID != "" {
				resolved.ResolvedServerID = matchedLink.ResolvedServerID
				if targetDBName == "" {
					targetDBName = matchedLink.TargetDB
				}
			} else if srvID := matchServerByTarget(resolved.TargetServerRaw, "", sourceServerID, servers, false); srvID != "" {
				resolved.ResolvedServerID = srvID
			}
			if resolved.ResolvedServerID != "" && targetDBName != "" {
				resolved.ResolvedDatabaseID = findDatabaseID(dbsByServer[resolved.ResolvedServerID], targetDBName)
			}
		}
		resolvedRefs[i] = resolved
	}

	return resolvedLinks, resolvedRefs, unmapped
}

func resolveServerForLink(lnk storage.ExternalLinkRecord, servers []storage.ServerRecord) string {
	isODBCDSN := strings.EqualFold(strings.TrimSpace(lnk.Provider), "MSDASQL")

	if lnk.TargetHost != "" {
		if id := matchServerByTarget(lnk.TargetHost, lnk.Provider, lnk.SourceServerID, servers, true); id != "" {
			return id
		}
		// An ODBC DSN (MSDASQL) references an OS-level DSN name rather than a resolvable host/IP.
		if isODBCDSN {
			return ""
		}
	}

	if lnk.LinkType == "synonym" && lnk.TargetHost == "" && lnk.TargetDB != "" && lnk.SourceServerID != "" {
		return lnk.SourceServerID
	}

	if !isODBCDSN && lnk.TargetHost == "" && lnk.Name != "" {
		return matchServerByTarget(lnk.Name, lnk.Provider, lnk.SourceServerID, servers, false)
	}
	return ""
}

type hostEndpoint struct {
	host     string
	port     int
	instance string
}

func parseHostEndpoint(raw string) hostEndpoint {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return hostEndpoint{}
	}
	var ep hostEndpoint
	// Handle MSSQL host,port syntax
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		if p, err := strconv.Atoi(strings.TrimSpace(s[idx+1:])); err == nil && p > 0 {
			ep.port = p
		}
		s = s[:idx]
	}
	// Handle bracketed IPv6 [::1]:port
	if strings.HasPrefix(s, "[") {
		if closeIdx := strings.IndexByte(s, ']'); closeIdx > 0 {
			if rest := s[closeIdx+1:]; strings.HasPrefix(rest, ":") {
				if p, err := strconv.Atoi(strings.TrimSpace(rest[1:])); err == nil && p > 0 {
					ep.port = p
				}
			}
			s = s[1:closeIdx]
		}
	} else if strings.Count(s, ":") == 1 {
		if idx := strings.IndexByte(s, ':'); idx >= 0 {
			if p, err := strconv.Atoi(strings.TrimSpace(s[idx+1:])); err == nil && p > 0 {
				ep.port = p
			}
			s = s[:idx]
		}
	}
	// Handle MSSQL host\instance syntax
	if idx := strings.IndexByte(s, '\\'); idx >= 0 {
		ep.instance = strings.TrimSpace(s[idx+1:])
		s = s[:idx]
	}
	ep.host = strings.TrimSpace(s)
	return ep
}

func preferredEngineForProvider(provider string) storage.EngineKind {
	p := strings.ToLower(strings.TrimSpace(provider))
	switch {
	case p == "":
		return ""
	case strings.Contains(p, "postgres"), strings.Contains(p, "fdw"), strings.Contains(p, "pg"):
		return storage.EnginePostgres
	case strings.Contains(p, "mariadb"):
		return storage.EngineMariaDB
	case strings.Contains(p, "mysql"), strings.Contains(p, "federated"), strings.Contains(p, "connect"), strings.Contains(p, "spider"):
		return storage.EngineMySQL
	case strings.Contains(p, "sqlncli"), strings.Contains(p, "msoledbsql"), strings.Contains(p, "sqloledb"), strings.Contains(p, "mssql"):
		return storage.EngineMSSQL
	default:
		return ""
	}
}

func matchServerByTarget(target, provider, sourceServerID string, servers []storage.ServerRecord, hostOnly bool) string {
	ep := parseHostEndpoint(target)
	if ep.host == "" {
		return ""
	}
	if isLoopbackTarget(ep.host) {
		for _, srv := range servers {
			if srv.ID == sourceServerID {
				return srv.ID
			}
		}
		return ""
	}

	var hostMatches []storage.ServerRecord
	for _, srv := range servers {
		srvEP := parseHostEndpoint(srv.Host)
		if srvEP.host != ep.host {
			continue
		}
		if ep.instance != "" {
			srvInst := strings.ToLower(strings.TrimSpace(srv.InstanceName))
			if srvInst == "" {
				srvInst = srvEP.instance
			}
			if srvInst != ep.instance {
				continue
			}
		}
		if ep.port > 0 {
			srvPort := srv.Port
			if srvPort == 0 {
				srvPort = srvEP.port
			}
			if srvPort != ep.port {
				continue
			}
		}
		hostMatches = append(hostMatches, srv)
	}
	if len(hostMatches) == 1 {
		return hostMatches[0].ID
	}
	if len(hostMatches) > 1 {
		if wantEngine := preferredEngineForProvider(provider); wantEngine != "" {
			var engineFiltered []storage.ServerRecord
			for _, srv := range hostMatches {
				if srv.Engine == wantEngine {
					engineFiltered = append(engineFiltered, srv)
				}
			}
			if len(engineFiltered) == 1 {
				return engineFiltered[0].ID
			}
		}
		// Ambiguous candidates remain unresolved rather than guessing wrong server.
		return ""
	}

	if !hostOnly {
		var nameMatches []storage.ServerRecord
		for _, srv := range servers {
			if strings.EqualFold(strings.TrimSpace(srv.Name), strings.TrimSpace(target)) {
				nameMatches = append(nameMatches, srv)
			}
		}
		if len(nameMatches) == 1 {
			return nameMatches[0].ID
		}
	}
	return ""
}

func findMatchingLink(links []storage.ExternalLinkRecord, name string) (storage.ExternalLinkRecord, bool) {
	if name == "" {
		return storage.ExternalLinkRecord{}, false
	}
	for _, lnk := range links {
		if strings.EqualFold(strings.TrimSpace(lnk.Name), strings.TrimSpace(name)) {
			return lnk, true
		}
	}
	return storage.ExternalLinkRecord{}, false
}

func findDatabaseID(dbs []storage.DatabaseRecord, dbName string) string {
	for _, db := range dbs {
		if strings.EqualFold(strings.TrimSpace(db.Name), strings.TrimSpace(dbName)) {
			return db.ID
		}
	}
	return ""
}

func normalizeHostTarget(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	// Strip MSSQL port comma syntax (host,1433)
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		s = s[:idx]
	}
	// Strip host:port (when not bare IPv6 with multiple colons)
	if strings.Count(s, ":") == 1 {
		if idx := strings.IndexByte(s, ':'); idx >= 0 {
			s = s[:idx]
		}
	}
	// Strip named instance suffix (host\instance)
	if idx := strings.IndexByte(s, '\\'); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

func isLoopbackTarget(norm string) bool {
	switch norm {
	case "localhost", "127.0.0.1", "::1", ".", "(local)":
		return true
	default:
		return false
	}
}
