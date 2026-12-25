package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ListDatabases returns non-template databases where datallowconn = true and the current
// role has CONNECT privilege.
func (s *Scanner) ListDatabases(ctx context.Context, cfg scanner.ServerConfig) ([]scanner.DatabaseInfo, error) {
	ro, err := s.openRunner(ctx, cfg, effectiveDBName(cfg.DefaultDB))
	if err != nil {
		return nil, err
	}
	defer ro.Close()
	return s.listDatabasesWithRunner(ctx, ro, cfg.LowImpact)
}

func (s *Scanner) listDatabasesWithRunner(ctx context.Context, ro queryRunner, lowImpact bool) ([]scanner.DatabaseInfo, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	q := queryDatabases
	if lowImpact {
		q = queryDatabasesLowImpact
	}
	rows, err := ro.Query(qCtx, q)
	if err != nil {
		return nil, fmt.Errorf("list postgres databases: %w", err)
	}
	defer rows.Close()

	var out []scanner.DatabaseInfo
	for rows.Next() {
		var (
			name, owner, collation, encoding      string
			sizeMB                                float64
			isTemplate, allowConn, hasConnectPriv bool
		)
		if err := rows.Scan(&name, &owner, &collation, &sizeMB, &isTemplate, &allowConn, &hasConnectPriv, &encoding); err != nil {
			return nil, fmt.Errorf("scan postgres database row: %w", err)
		}
		if isTemplate || !allowConn || !hasConnectPriv {
			continue
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"encoding": encoding,
		})
		out = append(out, scanner.DatabaseInfo{
			Name:         name,
			State:        "ONLINE",
			Accessible:   true,
			Owner:        owner,
			Collation:    collation,
			SizeMB:       sizeMB,
			SizeUnknown:  lowImpact,
			MetadataJSON: string(metaBytes),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgres databases: %w", err)
	}
	return out, nil
}

const pgDBSizesTimeout = 3 * time.Second

func (s *Scanner) loadDatabaseSizesWithRunner(ctx context.Context, ro queryRunner, dbs []scanner.DatabaseInfo) error {
	qCtx, cancel := context.WithTimeout(ctx, pgDBSizesTimeout)
	defer cancel()

	rows, err := ro.Query(qCtx, queryPGDatabaseSizes)
	if err != nil {
		return err
	}
	defer rows.Close()

	idxByName := make(map[string]int, len(dbs))
	for i := range dbs {
		idxByName[dbs[i].Name] = i
	}
	sizes := make(map[int]float64, len(dbs))
	for rows.Next() {
		var (
			name   string
			sizeMB float64
		)
		if err := rows.Scan(&name, &sizeMB); err != nil {
			return err
		}
		if idx, ok := idxByName[name]; ok {
			sizes[idx] = storage.RoundStorageMB(sizeMB)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for idx, sz := range sizes {
		dbs[idx].SizeMB = sz
		dbs[idx].SizeUnknown = false
	}
	return nil
}

// ScanServerMeta extracts accessible databases, cluster roles/memberships, database ACLs,
// and active client sessions from pg_stat_activity.
func (s *Scanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	ro, err := s.openRunner(ctx, cfg, effectiveDBName(cfg.DefaultDB))
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	defer ro.Close()

	var meta scanner.ServerMeta
	serverKey := effectiveServerKey(cfg)

	dbs, err := s.listDatabasesWithRunner(ctx, ro, cfg.LowImpact)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	meta.Databases = dbs
	if cfg.LowImpact && cfg.MeasureMissingDBSizes && len(meta.Databases) > 0 {
		if szErr := s.loadDatabaseSizesWithRunner(ctx, ro, meta.Databases); szErr != nil {
			if ctx.Err() != nil {
				return scanner.ServerMeta{}, ctx.Err()
			}
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("postgres database sizes skipped: %v", szErr))
		}
	}

	principalMap := make(map[uint32]string)
	roleInheritMap := make(map[uint32]bool)
	if err := s.scanServerPrincipals(ctx, ro, cfg.ID, serverKey, &meta, principalMap, roleInheritMap); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.PrincipalsFailed = true
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("postgres roles skipped: %v", err))
	} else {
		if err := s.scanServerMemberships(ctx, ro, cfg.ID, serverKey, &meta, principalMap, roleInheritMap); err != nil {
			if ctx.Err() != nil {
				return scanner.ServerMeta{}, ctx.Err()
			}
			meta.MembershipsFailed = true
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("postgres role memberships skipped: %v", err))
		}
		if err := s.scanDatabaseACLs(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
			if ctx.Err() != nil {
				return scanner.ServerMeta{}, ctx.Err()
			}
			meta.PermissionsFailed = true
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("postgres database ACLs skipped: %v", err))
		}
	}
	if err := s.scanSessions(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.SessionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("pg_stat_activity sessions skipped: %v", err))
	}
	if err := s.scanActivity(ctx, ro, cfg, serverKey, &meta); err != nil {
		return scanner.ServerMeta{}, err
	}

	return meta, nil
}

type pgRoleRow struct {
	oid        uint32
	name       string
	pType      string
	isSuper    bool
	isDisabled bool
	createDB   bool
	createRole bool
	bypassRLS  bool
	repl       bool
	inherit    bool
}

func (s *Scanner) fetchRoles(ctx context.Context, ro queryRunner) ([]pgRoleRow, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryRoles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []pgRoleRow
	for rows.Next() {
		var r pgRoleRow
		if err := rows.Scan(&r.oid, &r.name, &r.pType, &r.isSuper, &r.isDisabled, &r.createDB, &r.createRole, &r.bypassRLS, &r.repl, &r.inherit); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func marshalPGRoleMetadata(r pgRoleRow) string {
	metaBytes, _ := json.Marshal(map[string]bool{
		"createdb":    r.createDB,
		"createrole":  r.createRole,
		"bypassrls":   r.bypassRLS,
		"replication": r.repl,
		"inherit":     r.inherit,
	})
	return string(metaBytes)
}

func (s *Scanner) scanServerPrincipals(ctx context.Context, ro queryRunner, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[uint32]string, roleInheritMap map[uint32]bool) error {
	roles, err := s.fetchRoles(ctx, ro)
	if err != nil {
		return err
	}
	for _, r := range roles {
		id := makeStableID("sprin", serverKey, strconv.FormatUint(uint64(r.oid), 10), r.name)
		principalMap[r.oid] = id
		if roleInheritMap != nil {
			roleInheritMap[r.oid] = r.inherit
		}
		meta.Principals = append(meta.Principals, storage.PrincipalRecord{
			ID:                    id,
			ServerID:              serverID,
			Name:                  r.name,
			PrincipalType:         r.pType,
			IsSuperuserOrSysadmin: r.isSuper,
			IsDisabled:            r.isDisabled,
			MetadataJSON:          marshalPGRoleMetadata(r),
		})
	}
	return nil
}

func isPGUndefinedColumnErr(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "42703") || strings.Contains(lower, "does not exist") || strings.Contains(lower, "undefined column")
}

func (s *Scanner) scanServerMemberships(ctx context.Context, ro queryRunner, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[uint32]string, roleInheritMap map[uint32]bool) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryRoleMemberships)
	legacy := false
	if err != nil {
		if !isPGUndefinedColumnErr(err) {
			return err
		}
		legacy = true
		rows, err = ro.Query(qCtx, queryRoleMembershipsLegacy)
		if err != nil {
			return err
		}
	}
	defer rows.Close()

	seen := make(map[string]struct{})
	for rows.Next() {
		var (
			memberOID, roleOID                 uint32
			inheritOpt, setOpt, adminOpt       bool
		)
		if legacy {
			if err := rows.Scan(&memberOID, &roleOID, &adminOpt); err != nil {
				return err
			}
			inheritOpt = true
			if v, ok := roleInheritMap[memberOID]; ok {
				inheritOpt = v
			}
			setOpt = true
		} else {
			if err := rows.Scan(&memberOID, &roleOID, &inheritOpt, &setOpt, &adminOpt); err != nil {
				return err
			}
		}
		memberID := principalMap[memberOID]
		roleID := principalMap[roleOID]
		if memberID == "" || roleID == "" {
			continue
		}
		id := makeStableID("smem", serverKey, memberID, roleID)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		metaBytes, _ := json.Marshal(map[string]bool{
			"inherit": inheritOpt,
			"set":     setOpt,
			"admin":   adminOpt,
		})
		meta.Memberships = append(meta.Memberships, storage.MembershipRecord{
			ID:                id,
			ServerID:          serverID,
			MemberPrincipalID: memberID,
			RolePrincipalID:   roleID,
			MetadataJSON:      string(metaBytes),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDatabaseACLs(ctx context.Context, ro queryRunner, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[uint32]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDatabaseACL)
	if err != nil {
		return err
	}
	defer rows.Close()

	hasPublic := false
	seen := make(map[string]struct{})
	for rows.Next() {
		var (
			dbName, privType string
			granteeOID       uint32
			isGrantable      bool
		)
		if err := rows.Scan(&dbName, &granteeOID, &privType, &isGrantable); err != nil {
			return err
		}
		granteeID := principalMap[granteeOID]
		if granteeOID == 0 && granteeID == "" {
			granteeID = makeStableID("sprin", serverKey, "0", "PUBLIC")
			principalMap[0] = granteeID
			if !hasPublic {
				meta.Principals = append(meta.Principals, storage.PrincipalRecord{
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
		id := makeStableID("sperm", serverKey, granteeID, "DATABASE", dbName, privType, state)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             id,
			ServerID:       serverID,
			PrincipalID:    granteeID,
			ScopeType:      "DATABASE",
			ObjectName:     dbName,
			PermissionName: privType,
			State:          state,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanSessions(ctx context.Context, ro queryRunner, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, querySessions)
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
