package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func (s *Scanner) scanDBForeignServers(ctx context.Context, ro queryRunner, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDBForeignServers)
	if err != nil {
		return err
	}

	type fdwServerRow struct {
		oid        uint32
		srvName    string
		fdwName    string
		srvType    string
		srvVersion string
		options    map[string]string
	}
	var servers []fdwServerRow
	for rows.Next() {
		var (
			oid                             uint32
			srvName, fdwName, srvType, sVer string
			rawOpts                         []string
		)
		if err := rows.Scan(&oid, &srvName, &fdwName, &srvType, &sVer, &rawOpts); err != nil {
			rows.Close()
			return err
		}
		servers = append(servers, fdwServerRow{
			oid:        oid,
			srvName:    srvName,
			fdwName:    fdwName,
			srvType:    srvType,
			srvVersion: sVer,
			options:    scanner.SanitizeFDWOptions(parseFDWOptionPairs(rawOpts)),
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	type userMappingEntry struct {
		UserName string            `json:"user_name"`
		Options  map[string]string `json:"options"`
	}
	mappingsBySrv := make(map[uint32][]userMappingEntry)
	if len(servers) > 0 {
		umCtx, umCancel := withQueryTimeout(ctx)
		defer umCancel()
		umRows, umErr := ro.Query(umCtx, queryDBUserMappings)
		if umErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("user mappings in %q skipped: %v", dbName, umErr))
		} else {
			for umRows.Next() {
				var (
					srvOID   uint32
					userName string
					rawOpts  []string
				)
				if err := umRows.Scan(&srvOID, &userName, &rawOpts); err != nil {
					if ctx.Err() != nil {
						umRows.Close()
						return ctx.Err()
					}
					snap.Warnings = append(snap.Warnings, fmt.Sprintf("user mapping row in %q skipped: %v", dbName, err))
					break
				}
				mappingsBySrv[srvOID] = append(mappingsBySrv[srvOID], userMappingEntry{
					UserName: userName,
					Options:  scanner.SanitizeFDWOptions(parseFDWOptionPairs(rawOpts)),
				})
			}
			if err := umRows.Err(); err != nil {
				if ctx.Err() != nil {
					umRows.Close()
					return ctx.Err()
				}
				snap.Warnings = append(snap.Warnings, fmt.Sprintf("user mappings iteration in %q skipped: %v", dbName, err))
			}
			umRows.Close()
		}
	}

	for _, srv := range servers {
		targetHost := firstNonEmptyOption(srv.options, "host", "hostaddr", "server", "address")
		targetDB := firstNonEmptyOption(srv.options, "dbname", "database", "schema")
		rawSummary := formatSanitizedOptions(srv.options)
		for _, um := range mappingsBySrv[srv.oid] {
			if umSummary := formatSanitizedOptions(um.Options); umSummary != "" {
				if rawSummary != "" {
					rawSummary += "; "
				}
				rawSummary += "mapping(" + um.UserName + "): " + umSummary
			}
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"fdw_name":      srv.fdwName,
			"srv_type":      srv.srvType,
			"srv_version":   srv.srvVersion,
			"options":       srv.options,
			"user_mappings": mappingsBySrv[srv.oid],
		})
		snap.ExternalLinks = append(snap.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("fdw", serverKey, dbName, srv.srvName),
			SourceServerID: serverID,
			LinkType:       "fdw",
			Name:           srv.srvName,
			Provider:       srv.fdwName,
			TargetRaw:      scanner.SanitizeSecrets(rawSummary),
			TargetHost:     targetHost,
			TargetDB:       targetDB,
			MetadataJSON:   string(metaBytes),
		})
	}
	return nil
}

func (s *Scanner) scanDBSecurity(ctx context.Context, ro queryRunner, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	roles, err := s.fetchRoles(ctx, ro)
	if err != nil {
		return err
	}

	principalMap := make(map[uint32]string, len(roles))
	for _, r := range roles {
		id := makeStableID("dprin", serverKey, dbName, strconv.FormatUint(uint64(r.oid), 10), r.name)
		principalMap[r.oid] = id
		snap.Principals = append(snap.Principals, storage.PrincipalRecord{
			ID:                    id,
			ServerID:              serverID,
			Name:                  r.name,
			PrincipalType:         r.pType,
			IsSuperuserOrSysadmin: r.isSuper,
			IsDisabled:            r.isDisabled,
			MetadataJSON:          marshalPGRoleMetadata(r),
		})
	}

	pCtx, pCancel := withQueryTimeout(ctx)
	defer pCancel()
	permRows, err := ro.Query(pCtx, queryDBTablePermissions)
	if err != nil {
		return err
	}
	defer permRows.Close()

	hasPublic := false
	seen := make(map[string]struct{})
	for permRows.Next() {
		var (
			schemaName, objName, relkind, privType string
			granteeOID                             uint32
			isGrantable                            bool
		)
		if err := permRows.Scan(&schemaName, &objName, &relkind, &granteeOID, &privType, &isGrantable); err != nil {
			return err
		}
		if isSystemSchema(schemaName) {
			continue
		}
		granteeID := principalMap[granteeOID]
		if granteeOID == 0 && granteeID == "" {
			granteeID = makeStableID("dprin", serverKey, dbName, "0", "PUBLIC")
			principalMap[0] = granteeID
			if !hasPublic {
				snap.Principals = append(snap.Principals, storage.PrincipalRecord{
					ID:            granteeID,
					ServerID:      serverID,
					Name:          "PUBLIC",
					PrincipalType: "PSEUDO_ROLE",
				})
				hasPublic = true
			}
		}
		if granteeID == "" {
			continue
		}
		state := "GRANT"
		if isGrantable {
			state = "GRANT_WITH_GRANT_OPTION"
		}
		qualifiedObj := schemaName + "." + objName
		id := makeStableID("dperm", serverKey, dbName, granteeID, mapPGObjectType(relkind), qualifiedObj, privType, state)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
			ID:             id,
			ServerID:       serverID,
			PrincipalID:    granteeID,
			ScopeType:      strings.ToUpper(mapPGObjectType(relkind)),
			ObjectName:     qualifiedObj,
			PermissionName: privType,
			State:          state,
		})
	}
	if err := permRows.Err(); err != nil {
		return err
	}

	rCtx, rCancel := withQueryTimeout(ctx)
	defer rCancel()
	rtRows, rtErr := ro.Query(rCtx, queryDBRoutinePermissions)
	if rtErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine permissions in %q skipped: %v", dbName, rtErr))
	} else {
		defer rtRows.Close()
		for rtRows.Next() {
			var (
				schemaName, routineName, privType string
				granteeOID                        uint32
				isGrantable                       bool
			)
			if err := rtRows.Scan(&schemaName, &routineName, &granteeOID, &privType, &isGrantable); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				snap.SecurityFailed = true
				snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine permission row in %q skipped: %v", dbName, err))
				break
			}
			if isSystemSchema(schemaName) {
				continue
			}
			granteeID := resolvePGGranteeID(granteeOID, serverID, serverKey, dbName, principalMap, &hasPublic, snap)
			if granteeID == "" {
				continue
			}
			state := pgPermState(isGrantable)
			qualifiedRt := schemaName + "." + routineName
			appendPGPerm(snap, seen, serverID, serverKey, dbName, granteeID, "ROUTINE", qualifiedRt, privType, state)
		}
		if err := rtRows.Err(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine permissions iteration in %q skipped: %v", dbName, err))
		}
	}

	// D19: schema-level permissions (pg_namespace.nspacl).
	sCtx, sCancel := withQueryTimeout(ctx)
	defer sCancel()
	schRows, schErr := ro.Query(sCtx, queryDBSchemaPermissions)
	if schErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("schema permissions in %q skipped: %v", dbName, schErr))
	} else {
		defer schRows.Close()
		for schRows.Next() {
			var (
				schemaName, privType string
				granteeOID           uint32
				isGrantable          bool
			)
			if err := schRows.Scan(&schemaName, &granteeOID, &privType, &isGrantable); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				snap.SecurityFailed = true
				snap.Warnings = append(snap.Warnings, fmt.Sprintf("schema permission row in %q skipped: %v", dbName, err))
				break
			}
			if isSystemSchema(schemaName) {
				continue
			}
			granteeID := resolvePGGranteeID(granteeOID, serverID, serverKey, dbName, principalMap, &hasPublic, snap)
			if granteeID == "" {
				continue
			}
			appendPGPerm(snap, seen, serverID, serverKey, dbName, granteeID, "SCHEMA", schemaName, privType, pgPermState(isGrantable))
		}
		if err := schRows.Err(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("schema permissions iteration in %q skipped: %v", dbName, err))
		}
	}

	// D19: column-level permissions (pg_attribute.attacl).
	cCtx, cCancel := withQueryTimeout(ctx)
	defer cCancel()
	colRows, colErr := ro.Query(cCtx, queryDBColumnPermissions)
	if colErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("column permissions in %q skipped: %v", dbName, colErr))
	} else {
		defer colRows.Close()
		for colRows.Next() {
			var (
				schemaName, tableName, colName, privType string
				granteeOID                               uint32
				isGrantable                              bool
			)
			if err := colRows.Scan(&schemaName, &tableName, &colName, &granteeOID, &privType, &isGrantable); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				snap.SecurityFailed = true
				snap.Warnings = append(snap.Warnings, fmt.Sprintf("column permission row in %q skipped: %v", dbName, err))
				break
			}
			if isSystemSchema(schemaName) {
				continue
			}
			granteeID := resolvePGGranteeID(granteeOID, serverID, serverKey, dbName, principalMap, &hasPublic, snap)
			if granteeID == "" {
				continue
			}
			qualifiedCol := schemaName + "." + tableName + "." + colName
			appendPGPerm(snap, seen, serverID, serverKey, dbName, granteeID, "COLUMN", qualifiedCol, privType, pgPermState(isGrantable))
		}
		if err := colRows.Err(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("column permissions iteration in %q skipped: %v", dbName, err))
		}
	}
	return nil
}

func resolvePGGranteeID(granteeOID uint32, serverID, serverKey, dbName string, principalMap map[uint32]string, hasPublic *bool, snap *scanner.DatabaseSnapshot) string {
	granteeID := principalMap[granteeOID]
	if granteeOID == 0 && granteeID == "" {
		granteeID = makeStableID("dprin", serverKey, dbName, "0", "PUBLIC")
		principalMap[0] = granteeID
		if !*hasPublic {
			snap.Principals = append(snap.Principals, storage.PrincipalRecord{
				ID:            granteeID,
				ServerID:      serverID,
				Name:          "PUBLIC",
				PrincipalType: "PSEUDO_ROLE",
			})
			*hasPublic = true
		}
	}
	return granteeID
}

func pgPermState(isGrantable bool) string {
	if isGrantable {
		return "GRANT_WITH_GRANT_OPTION"
	}
	return "GRANT"
}

func appendPGPerm(snap *scanner.DatabaseSnapshot, seen map[string]struct{}, serverID, serverKey, dbName, granteeID, scopeType, objectName, privType, state string) {
	id := makeStableID("dperm", serverKey, dbName, granteeID, strings.ToLower(scopeType), objectName, privType, state)
	if _, dup := seen[id]; dup {
		return
	}
	seen[id] = struct{}{}
	snap.Permissions = append(snap.Permissions, storage.PermissionRecord{
		ID:             id,
		ServerID:       serverID,
		PrincipalID:    granteeID,
		ScopeType:      scopeType,
		ObjectName:     objectName,
		PermissionName: privType,
		State:          state,
	})
}

func parseFDWOptionPairs(pairs []string) map[string]string {
	out := make(map[string]string, len(pairs))
	for _, entry := range pairs {
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(entry[:eq])
		v := entry[eq+1:]
		out[k] = v
	}
	return out
}

func firstNonEmptyOption(opts map[string]string, keys ...string) string {
	for _, want := range keys {
		for k, v := range opts {
			if strings.EqualFold(k, want) && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

func formatSanitizedOptions(opts map[string]string) string {
	if len(opts) == 0 {
		return ""
	}
	keys := make([]string, 0, len(opts))
	for k := range opts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+opts[k])
	}
	return strings.Join(parts, "; ")
}
