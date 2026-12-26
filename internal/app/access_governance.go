package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"tejonmap/internal/reports"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	principalAnnotationKind = "principal"
	maxSchemaExpandedSPs    = 250
)

// PrincipalCustody records who an account or role was delivered to (Bitácora-style ownership).
type PrincipalCustody struct {
	AssignedTo string `json:"assigned_to"`
	OwnerArea  string `json:"owner_area,omitempty"`
	TicketRef  string `json:"ticket_ref,omitempty"`
	GrantedAt  string `json:"granted_at,omitempty"`
	Purpose    string `json:"purpose,omitempty"`
	Notes      string `json:"notes,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

// SavePrincipalCustodyRequest saves or clears custody metadata for a principal.
type SavePrincipalCustodyRequest struct {
	ServerID       string `json:"server_id"`
	DatabaseName   string `json:"database_name"`
	PrincipalName  string `json:"principal_name"`
	AssignedTo     string `json:"assigned_to"`
	OwnerArea      string `json:"owner_area"`
	TicketRef      string `json:"ticket_ref"`
	GrantedAt      string `json:"granted_at"`
	Purpose        string `json:"purpose"`
	Notes          string `json:"notes"`
	ClearSourceKey string `json:"clear_source_key,omitempty"`
}

// AccessLimitation describes a permission or scan-visibility limitation detected for a server.
type AccessLimitation struct {
	Code           string `json:"code"`
	Severity       string `json:"severity"`
	Scope          string `json:"scope"`
	Message        string `json:"message"`
	RemediationSQL string `json:"remediation_sql,omitempty"`
}

// AccessVisibilityStatus summarizes whether TejonMap had full or partial visibility of accounts/permissions.
type AccessVisibilityStatus struct {
	Level              string             `json:"level"`
	CanScanPrincipals  bool               `json:"can_scan_principals"`
	CanScanPermissions bool               `json:"can_scan_permissions"`
	CanScanSessions    bool               `json:"can_scan_sessions"`
	LastScannedAt      string             `json:"last_scanned_at"`
	Limitations        []AccessLimitation `json:"limitations"`
	Warnings           []string           `json:"warnings"`
}

// AccessGovernanceSummary holds KPI counts for non-system accounts on a server.
type AccessGovernanceSummary struct {
	TotalAccounts        int `json:"total_accounts"`
	TotalRoles           int `json:"total_roles"`
	DuplicateRows        int `json:"duplicate_rows"`
	SystemPrincipals     int `json:"system_principals"`
	AdminAccounts        int `json:"admin_accounts"`
	WriteAccounts        int `json:"write_accounts"`
	ExecuteAccounts      int `json:"execute_accounts"`
	ReadOnlyAccounts     int `json:"read_only_accounts"`
	DisabledAccounts     int `json:"disabled_accounts"`
	DocumentedAccounts   int `json:"documented_accounts"`
	UndocumentedAccounts int `json:"undocumented_accounts"`
}

// AccessAccountSummary summarizes one scanned principal with effective access level, SP count, and custody.
type AccessAccountSummary struct {
	Principal              storage.PrincipalRecord `json:"principal"`
	DatabaseName           string                  `json:"database_name"`
	IsSystem               bool                    `json:"is_system"`
	IsRole                 bool                    `json:"is_role"`
	LinkedLoginID          string                  `json:"linked_login_id,omitempty"`
	LinkedDBUserCount      int                     `json:"linked_db_user_count,omitempty"`
	PossibleLoginID        string                  `json:"possible_login_id,omitempty"`
	PossibleLoginName      string                  `json:"possible_login_name,omitempty"`
	MemberCount            int                     `json:"member_count,omitempty"`
	LoginBlocked           bool                    `json:"login_blocked,omitempty"`
	AssumableRoles         []string                `json:"assumable_roles,omitempty"`
	AccessLevel            string                  `json:"access_level"`
	DatabaseLevels         map[string]string       `json:"database_levels"`
	InheritedRoles         []string                `json:"inherited_roles"`
	Databases              []string                `json:"databases"`
	RoutineCount           int                     `json:"routine_count"`
	ObjectCount            int                     `json:"object_count"`
	PermissionCount        int                     `json:"permission_count"`
	DenyCount              int                     `json:"deny_count"`
	ActiveSessionCount     int                     `json:"active_session_count"`
	ObservedApps           []string                `json:"observed_apps"`
	CustodyKey             string                  `json:"custody_key"`
	Custody                *PrincipalCustody       `json:"custody,omitempty"`
	CustodyInherited       bool                    `json:"custody_inherited,omitempty"`
	CustodySourceKey       string                  `json:"custody_source_key,omitempty"`
	CustodySourceDatabase  string                  `json:"custody_source_database,omitempty"`
	CustodySourcePrincipal string                  `json:"custody_source_principal,omitempty"`
}

// AccessGovernanceReport is the full server-scoped payload for the Access Governance view.
type AccessGovernanceReport struct {
	ServerID   string                   `json:"server_id"`
	ServerName string                   `json:"server_name"`
	Engine     string                   `json:"engine"`
	Visibility AccessVisibilityStatus   `json:"visibility"`
	Summary    AccessGovernanceSummary  `json:"summary"`
	Databases  []storage.DatabaseRecord `json:"databases"`
	Accounts   []AccessAccountSummary   `json:"accounts"`
}

// PrincipalDatabaseAccess summarizes a principal's effective access inside a single database.
type PrincipalDatabaseAccess struct {
	DatabaseID           string   `json:"database_id"`
	DatabaseName         string   `json:"database_name"`
	AccessLevel          string   `json:"access_level"`
	Roles                []string `json:"roles"`
	PermissionCount      int      `json:"permission_count"`
	RoutineCount         int      `json:"routine_count"`
	WritePermissionCount int      `json:"write_permission_count"`
	DenyCount            int      `json:"deny_count"`
}

// PrincipalRoutineAccess links a principal to an associated stored procedure or function.
type PrincipalRoutineAccess struct {
	DatabaseID      string `json:"database_id"`
	DatabaseName    string `json:"database_name"`
	RoutineID       string `json:"routine_id"`
	SchemaName      string `json:"schema_name"`
	RoutineName     string `json:"routine_name"`
	RoutineType     string `json:"routine_type"`
	PermissionName  string `json:"permission_name"`
	State           string `json:"state"`
	ViaRole         string `json:"via_role,omitempty"`
	AssociationKind string `json:"association_kind"`
}

// PrincipalObjectAccess links a principal to a non-routine permission (table, view, schema, database, server).
type PrincipalObjectAccess struct {
	DatabaseID     string `json:"database_id"`
	DatabaseName   string `json:"database_name"`
	ScopeType      string `json:"scope_type"`
	ObjectName     string `json:"object_name"`
	ObjectType     string `json:"object_type"`
	PermissionName string `json:"permission_name"`
	State          string `json:"state"`
	ViaRole        string `json:"via_role,omitempty"`
	IsWrite        bool   `json:"is_write"`
}

// PrincipalAccessDetail provides the complete access map, SPs, objects, sessions, and custody for one principal.
type PrincipalAccessDetail struct {
	Account          AccessAccountSummary            `json:"account"`
	InheritedRoles   []storage.PrincipalRecord       `json:"inherited_roles"`
	MemberPrincipals []storage.PrincipalRecord       `json:"member_principals"`
	DatabaseAccess   []PrincipalDatabaseAccess       `json:"database_access"`
	Routines         []PrincipalRoutineAccess        `json:"routines"`
	Objects          []PrincipalObjectAccess         `json:"objects"`
	Sessions         []storage.SessionSnapshotRecord `json:"sessions"`
}

var (
	executeAsRe = regexp.MustCompile(`(?i)\bEXECUTE\s+AS\s+(?:USER\s*=\s*|LOGIN\s*=\s*)?['"\[]?([A-Za-z0-9_$.\\-]+)['"\]]?`)

	systemPrincipalExact = map[string]bool{
		"public":             true,
		"guest":              true,
		"sys":                true,
		"information_schema": true,
		"dbo":                true,
		"sa":                 true,
		"sysadmin":           true,
		"securityadmin":      true,
		"serveradmin":        true,
		"setupadmin":         true,
		"processadmin":       true,
		"diskadmin":          true,
		"dbcreator":          true,
		"bulkadmin":          true,
	}

	// Fixed roles that grant write/DDL on their scope without any explicit permission row.
	writeRoleNames = map[string]bool{
		"db_owner":          true,
		"db_datawriter":     true,
		"db_ddladmin":       true,
		"db_securityadmin":  true,
		"db_accessadmin":    true,
		"pg_write_all_data": true,
	}

	// Fixed roles that grant read on every table without any explicit permission row.
	readRoleNames = map[string]bool{
		"db_datareader":    true,
		"pg_read_all_data": true,
	}

	mssqlServerAdminRoleNames = map[string]bool{
		"sysadmin":      true,
		"securityadmin": true,
		"serveradmin":   true,
		"setupadmin":    true,
	}

	pgAdminRoleNames = map[string]bool{
		"pg_execute_server_program": true,
		"pg_read_server_files":      true,
		"pg_write_server_files":     true,
	}

	// What each fixed role gives on every object of its scope with no stored permission row.
	// db_securityadmin and db_accessadmin (in writeRoleNames) are absent on purpose: they manage
	// accounts and grants but do not reach the objects themselves.
	implicitRoleGrants = map[string]implicitRoleGrant{
		"sysadmin":          {perm: "CONTROL", routines: true},
		"db_owner":          {perm: "CONTROL", routines: true},
		"db_ddladmin":       {perm: "ALTER", routines: true},
		"db_datareader":     {perm: "SELECT"},
		"db_datawriter":     {perm: "INSERT, UPDATE, DELETE"},
		"db_denydatareader": {perm: "SELECT", deny: true},
		"db_denydatawriter": {perm: "INSERT, UPDATE, DELETE", deny: true},
		"pg_read_all_data":  {perm: "SELECT"},
		"pg_write_all_data": {perm: "INSERT, UPDATE, DELETE"},
	}

	executeAsBuiltins = map[string]bool{
		"caller": true,
		"self":   true,
		"owner":  true,
	}
)

type implicitRoleGrant struct {
	perm     string // on tables and views
	routines bool   // also reaches procedures and functions
	deny     bool
}

func principalNameKey(name string, engine storage.EngineKind) string {
	trimmed := strings.TrimSpace(name)
	if engine == storage.EngineMSSQL {
		return strings.ToLower(trimmed)
	}
	if engine == storage.EngineMySQL || engine == storage.EngineMariaDB {
		if user, host, ok := strings.Cut(trimmed, "@"); ok {
			return strings.TrimSpace(user) + "@" + strings.ToLower(strings.TrimSpace(host))
		}
	}
	return trimmed
}

func custodyMapKey(annotationKey string, engine storage.EngineKind) string {
	trimmed := strings.TrimSpace(annotationKey)
	if engine == storage.EngineMSSQL {
		return strings.ToLower(trimmed)
	}
	return trimmed
}

func isServerWideAdminRole(p storage.PrincipalRecord, engine storage.EngineKind) bool {
	return engine == storage.EngineMSSQL && p.DatabaseID == "" && strings.EqualFold(strings.TrimSpace(p.Name), "sysadmin")
}

func isAdminRoleForEngine(p storage.PrincipalRecord, engine storage.EngineKind) bool {
	low := strings.ToLower(strings.TrimSpace(p.Name))
	switch engine {
	case storage.EngineMSSQL:
		if p.DatabaseID == "" {
			return mssqlServerAdminRoleNames[low]
		}
		return low == "db_owner"
	case storage.EnginePostgres:
		return pgAdminRoleNames[low]
	default:
		return false
	}
}

func pgHasDangerousAttr(p storage.PrincipalRecord) bool {
	raw := strings.TrimSpace(p.MetadataJSON)
	if raw == "" {
		return false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return false
	}
	for _, key := range []string{"createrole", "bypassrls", "replication"} {
		if v, ok := m[key].(bool); ok && v {
			return true
		}
	}
	return false
}

func consolidatedCustodyDBScope(ac *accessCatalogContext, p storage.PrincipalRecord) string {
	if isRolePrincipal(p) {
		return "_dbrole"
	}
	if p.DatabaseID != "" {
		if srvLogin, exists := ac.loginByName[principalNameKey(p.Name, ac.server.Engine)]; exists && !loginOwnsDBUser(srvLogin, p) {
			if sid, hasSID := principalSID(p); hasSID && sid != "" {
				return "_dbuser:" + strings.ToLower(sid)
			}
			return "_dbuser"
		}
	}
	return ""
}

func isImplicitMSSQLPublicSystemPerm(perm storage.PermissionRecord) bool {
	objLow := strings.ToLower(strings.TrimSpace(perm.ObjectName))
	if strings.HasPrefix(objLow, "sys.") || strings.HasPrefix(objLow, "information_schema.") {
		return true
	}
	scopeUp := strings.ToUpper(strings.TrimSpace(perm.ScopeType))
	permUS := normalizePermUS(perm.PermissionName)
	if scopeUp == "SERVER" && permUS == "VIEW_ANY_DATABASE" {
		return true
	}
	return scopeUp == "DATABASE" && (permUS == "VIEW_ANY_COLUMN_ENCRYPTION_KEY_DEFINITION" || permUS == "VIEW_ANY_COLUMN_MASTER_KEY_DEFINITION")
}

func isRolePrincipal(p storage.PrincipalRecord) bool {
	up := strings.ToUpper(strings.TrimSpace(p.PrincipalType))
	return strings.Contains(up, "ROLE") && !strings.Contains(up, "LOGIN")
}

func principalSID(p storage.PrincipalRecord) (string, bool) {
	raw := strings.TrimSpace(p.MetadataJSON)
	if raw == "" {
		return "", false
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return "", false
	}
	v, ok := m["sid"]
	if !ok {
		return "", false
	}
	s, _ := v.(string)
	return strings.TrimSpace(s), true
}

func principalTypesCompatibleForLegacyMatch(loginType, userType string) bool {
	lt := strings.ToUpper(strings.TrimSpace(loginType))
	ut := strings.ToUpper(strings.TrimSpace(userType))
	if lt == "" || ut == "" {
		return true
	}
	if lt == ut {
		return true
	}
	switch lt {
	case "SQL_LOGIN", "LOGIN":
		return ut == "SQL_USER" || ut == "USER"
	case "WINDOWS_LOGIN":
		return ut == "WINDOWS_USER"
	case "WINDOWS_GROUP":
		return ut == "WINDOWS_GROUP"
	case "EXTERNAL_LOGIN", "EXTERNAL_USER":
		return ut == "EXTERNAL_USER"
	case "EXTERNAL_GROUP":
		return ut == "EXTERNAL_GROUP"
	default:
		return false
	}
}

// loginOwnsDBUser verifies SQL Server login-to-database-user ownership strictly by matching SIDs.
// Legacy records without SID metadata return false and are surfaced via loginPossiblyOwnsDBUserLegacy.
func loginOwnsDBUser(login, user storage.PrincipalRecord) bool {
	if login.DatabaseID != "" || user.DatabaseID == "" || user.ID == login.ID || isRolePrincipal(login) || isRolePrincipal(user) {
		return false
	}
	loginSID, loginHasSID := principalSID(login)
	userSID, userHasSID := principalSID(user)
	if !loginHasSID || !userHasSID {
		return false
	}
	if loginSID == "" || userSID == "" || strings.EqualFold(userSID, "0x00") {
		return false
	}
	return strings.EqualFold(loginSID, userSID)
}

// loginPossiblyOwnsDBUserLegacy identifies pre-SID scans where login and DB user share name and compatible type.
func loginPossiblyOwnsDBUserLegacy(login, user storage.PrincipalRecord) bool {
	if login.DatabaseID != "" || user.DatabaseID == "" || user.ID == login.ID || isRolePrincipal(login) || isRolePrincipal(user) {
		return false
	}
	_, loginHasSID := principalSID(login)
	_, userHasSID := principalSID(user)
	if loginHasSID && userHasSID {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(user.Name), strings.TrimSpace(login.Name)) &&
		principalTypesCompatibleForLegacyMatch(login.PrincipalType, user.PrincipalType)
}

func pgRoleInherits(p storage.PrincipalRecord) bool {
	raw := strings.TrimSpace(p.MetadataJSON)
	if raw == "" {
		return true
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return true
	}
	if v, ok := m["inherit"].(bool); ok {
		return v
	}
	return true
}

func membershipInherits(m storage.MembershipRecord, member storage.PrincipalRecord, engine storage.EngineKind) bool {
	if engine != storage.EnginePostgres {
		return true
	}
	raw := strings.TrimSpace(m.MetadataJSON)
	if raw != "" {
		var meta map[string]any
		if err := json.Unmarshal([]byte(raw), &meta); err == nil && meta != nil {
			if v, ok := meta["inherit"].(bool); ok {
				return v
			}
		}
	}
	return pgRoleInherits(member)
}

func membershipCanSet(m storage.MembershipRecord, engine storage.EngineKind) bool {
	if engine != storage.EnginePostgres {
		return false
	}
	raw := strings.TrimSpace(m.MetadataJSON)
	if raw != "" {
		var meta map[string]any
		if err := json.Unmarshal([]byte(raw), &meta); err == nil && meta != nil {
			if v, ok := meta["set"].(bool); ok {
				return v
			}
		}
	}
	// PG 15 and older always allow SET ROLE to granted roles.
	return true
}

func pgPermSchemaName(perm storage.PermissionRecord) string {
	scopeUp := strings.ToUpper(strings.TrimSpace(perm.ScopeType))
	switch scopeUp {
	case "TABLE", "VIEW", "MATERIALIZED_VIEW", "FOREIGN_TABLE", "PARTITIONED_TABLE", "SEQUENCE", "ROUTINE", "COLUMN", "OBJECT_OR_COLUMN":
	default:
		return ""
	}
	obj := strings.TrimSpace(perm.ObjectName)
	if dot := strings.IndexByte(obj, '.'); dot > 0 {
		return strings.ToLower(strings.TrimSpace(obj[:dot]))
	}
	return ""
}

func isMSSQLDenyConnectSQL(perm storage.PermissionRecord) bool {
	return strings.ToUpper(strings.TrimSpace(perm.ScopeType)) == "SERVER" &&
		classifyPermissionCategory(perm.State, perm.PermissionName) == "deny" &&
		normalizePermUS(perm.PermissionName) == "CONNECT_SQL"
}

func findOwningLogin(ac *accessCatalogContext, dbUser storage.PrincipalRecord) (storage.PrincipalRecord, bool) {
	if ac.server.Engine != storage.EngineMSSQL || dbUser.DatabaseID == "" || isRolePrincipal(dbUser) {
		return storage.PrincipalRecord{}, false
	}
	if sid, ok := principalSID(dbUser); ok && sid != "" {
		if login, found := ac.loginBySID[strings.ToLower(sid)]; found && loginOwnsDBUser(login, dbUser) {
			return login, true
		}
	}
	return storage.PrincipalRecord{}, false
}

func findPossibleLegacyLogin(ac *accessCatalogContext, dbUser storage.PrincipalRecord) (storage.PrincipalRecord, bool) {
	if ac.server.Engine != storage.EngineMSSQL || dbUser.DatabaseID == "" || isRolePrincipal(dbUser) {
		return storage.PrincipalRecord{}, false
	}
	if login, found := ac.loginByNameCI[strings.ToLower(strings.TrimSpace(dbUser.Name))]; found && loginPossiblyOwnsDBUserLegacy(login, dbUser) {
		return login, true
	}
	return storage.PrincipalRecord{}, false
}

type executeAsHit struct {
	DatabaseID   string
	DatabaseName string
	RoutineID    string
	SchemaName   string
	RoutineName  string
	RoutineType  string
}

type cachedAccessContext struct {
	workspaceID   string
	epoch         uint64
	lastScannedAt string
	lastAuditJSON string
	latestRunSig  string
	ac            *accessCatalogContext
}

type accessCatalogContext struct {
	server             storage.ServerRecord
	databases          []storage.DatabaseRecord
	dbNameByID         map[string]string
	dbIDByNameCI       map[string]string
	principals            []storage.PrincipalRecord
	prinByID              map[string]storage.PrincipalRecord
	loginByNameCI         map[string]storage.PrincipalRecord
	loginByName           map[string]storage.PrincipalRecord
	loginBySID            map[string]storage.PrincipalRecord
	dbUsersByNameCI       map[string][]storage.PrincipalRecord
	dbUsersBySID          map[string][]storage.PrincipalRecord
	pgServerRoleByName    map[string]storage.PrincipalRecord
	pgDBCopiesByName      map[string][]storage.PrincipalRecord
	publicServerRoleID        string
	publicDBRoleByDBID        map[string]string
	guestDBUserByDBID         map[string]storage.PrincipalRecord
	guestConnectEnabledByDBID map[string]bool
	pgSchemaPermsCapturedByDB map[string]bool
	rolesByMember             map[string][]string
	membershipsByMember       map[string][]storage.MembershipRecord
	membersByRole             map[string][]string
	permissions               []storage.PermissionRecord
	permsByPrin               map[string][]storage.PermissionRecord
	routinesByDB              map[string][]storage.RoutineRecord
	routinesByDBLookup        map[string]map[string]storage.RoutineRecord
	objectsByDB               map[string][]storage.DBObjectRecord
	objectsByDBLookup         map[string]map[string]storage.DBObjectRecord
	sessions                  []storage.SessionSnapshotRecord
	sessionsByLogin           map[string][]storage.SessionSnapshotRecord
	custodyByKey              map[string]*PrincipalCustody
	scanWarnings              []string

	pgPublicCacheOnce sync.Once
	pgPublicCache     *pgPublicSummaryCache

	pgRolePowerOnce sync.Once
	pgRolePowerByID map[string]bool

	executeAsMu          sync.Mutex
	executeAsLoaded      bool
	executeAsByPrincipal map[string][]executeAsHit
}

type pgPublicDBSummary struct {
	dbID               string
	dbName             string
	schemaUsage        map[string]bool
	hasAnyPerm         bool
	permCount          int
	objKeys            map[string]bool
	rtCount            int
	writeCnt           int
	execCnt            int
	readCnt            int
	isAdmin            bool
	dbLevel            string
	pendingSchemaPerms []storage.PermissionRecord
}

type pgPublicSummaryCache struct {
	publicRoleName   string
	publicRoleRecord *storage.PrincipalRecord
	hasAnyPerms      bool
	byDB             map[string]*pgPublicDBSummary
	allDBNames       []string
	allDBLevels      map[string]string
	totalPermCount   int
	totalObjCount    int
	totalRtCount     int
	hasAdmin         bool
	hasWrite         bool
	hasExec          bool
	hasRead          bool
	pendingPerms     []storage.PermissionRecord
}

func (s *Service) isScanRunning(serverID string) bool {
	s.mu.Lock()
	_, running := s.activeScans[serverID]
	s.mu.Unlock()
	return running
}

func (s *Service) clearAccessCache() {
	s.accessMu.Lock()
	s.accessEpoch++
	s.accessCache = nil
	s.accessMu.Unlock()
}

func latestScanRunSignature(runs []storage.ScanRun) string {
	if len(runs) == 0 {
		return "0"
	}
	r := runs[0]
	return strconv.Itoa(len(runs)) + "|" + r.ID + "|" + r.Status + "|" + r.FinishedAt + "|" + r.WarningsJSON
}

func (s *Service) evaluateServerAccessForReport(ctx context.Context, serverID string) ([]reports.EvaluatedAccessAccount, error) {
	ac, err := s.getAccessCatalogContext(ctx, serverID, false)
	if err != nil {
		return nil, err
	}
	out := make([]reports.EvaluatedAccessAccount, 0, len(ac.principals))
	for _, p := range ac.principals {
		resolved := resolvePrincipalEvaluation(ac, p, false)
		acc := resolved.account
		acc.IsRole = isRolePrincipal(p)
		if acc.IsRole {
			if ac.server.Engine == storage.EnginePostgres && p.DatabaseID != "" {
				if srvRole, ok := ac.pgServerRoleByName[principalNameKey(p.Name, ac.server.Engine)]; ok && srvRole.ID != p.ID {
					acc.LinkedLoginID = srvRole.ID
				}
			}
		} else if p.DatabaseID != "" {
			if ac.server.Engine == storage.EnginePostgres {
				if srvRole, ok := ac.pgServerRoleByName[principalNameKey(p.Name, ac.server.Engine)]; ok && srvRole.ID != p.ID {
					acc.LinkedLoginID = srvRole.ID
				}
			} else if login, ok := findOwningLogin(ac, p); ok {
				acc.LinkedLoginID = login.ID
			}
		}
		custodian := ""
		if acc.Custody != nil {
			custodian = strings.TrimSpace(acc.Custody.AssignedTo)
		}
		out = append(out, reports.EvaluatedAccessAccount{
			ServerID:       p.ServerID,
			DatabaseID:     p.DatabaseID,
			DatabaseName:   acc.DatabaseName,
			PrincipalID:    p.ID,
			PrincipalName:  p.Name,
			PrincipalType:  p.PrincipalType,
			AccessLevel:    acc.AccessLevel,
			IsRole:         acc.IsRole,
			IsSystem:       acc.IsSystem,
			IsDisabled:     p.IsDisabled,
			LinkedLoginID:  acc.LinkedLoginID,
			GrantCount:     acc.PermissionCount,
			DenyCount:      acc.DenyCount,
			Custodian:      custodian,
			AssumableRoles: acc.AssumableRoles,
		})
	}
	return out, nil
}

// GetServerAccessGovernance returns account visibility diagnostics, KPIs, custody records,
// and effective access summaries for every scanned principal on serverID.
func (s *Service) GetServerAccessGovernance(serverID string) (AccessGovernanceReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return AccessGovernanceReport{}, err
	}
	trimmed := strings.TrimSpace(serverID)
	if trimmed == "" {
		return AccessGovernanceReport{}, errors.New("serverID is required")
	}

	ac, err := s.getAccessCatalogContext(s.baseContext(), trimmed, false)
	if err != nil {
		return AccessGovernanceReport{}, err
	}

	visibility := computeAccessVisibility(ac)
	accounts := make([]AccessAccountSummary, 0, len(ac.principals))
	var summary AccessGovernanceSummary

	for _, p := range ac.principals {
		resolved := resolvePrincipalEvaluation(ac, p, false)
		acc := resolved.account
		acc.IsRole = isRolePrincipal(p)
		if acc.IsRole {
			acc.MemberCount = countRoleMembers(ac, p.ID)
			if ac.server.Engine == storage.EnginePostgres && p.DatabaseID != "" {
				if srvRole, ok := ac.pgServerRoleByName[principalNameKey(p.Name, ac.server.Engine)]; ok && srvRole.ID != p.ID {
					acc.LinkedLoginID = srvRole.ID
				}
			}
		} else if p.DatabaseID == "" {
			acc.LinkedDBUserCount = countLinkedDBUsers(ac, p)
		} else if ac.server.Engine == storage.EnginePostgres {
			if srvRole, ok := ac.pgServerRoleByName[principalNameKey(p.Name, ac.server.Engine)]; ok && srvRole.ID != p.ID {
				acc.LinkedLoginID = srvRole.ID
			}
		} else if login, ok := findOwningLogin(ac, p); ok {
			acc.LinkedLoginID = login.ID
		} else if possible, ok := findPossibleLegacyLogin(ac, p); ok {
			acc.PossibleLoginID = possible.ID
			acc.PossibleLoginName = possible.Name
		}
		accounts = append(accounts, acc)

		if acc.LinkedLoginID != "" {
			summary.DuplicateRows++
			continue
		}
		if acc.IsSystem {
			summary.SystemPrincipals++
			continue
		}
		if acc.IsRole {
			summary.TotalRoles++
			continue
		}
		summary.TotalAccounts++
		if acc.Principal.IsDisabled {
			summary.DisabledAccounts++
		}
		if acc.Custody != nil && strings.TrimSpace(acc.Custody.AssignedTo) != "" {
			summary.DocumentedAccounts++
		} else {
			summary.UndocumentedAccounts++
		}
		switch acc.AccessLevel {
		case "admin":
			summary.AdminAccounts++
		case "write":
			summary.WriteAccounts++
		case "execute":
			summary.ExecuteAccounts++
		case "read":
			summary.ReadOnlyAccounts++
		}
	}

	sort.Slice(accounts, func(i, j int) bool {
		if accounts[i].IsSystem != accounts[j].IsSystem {
			return !accounts[i].IsSystem
		}
		ri, rj := accessLevelRank(accounts[i].AccessLevel), accessLevelRank(accounts[j].AccessLevel)
		if ri != rj {
			return ri < rj
		}
		if !strings.EqualFold(accounts[i].Principal.Name, accounts[j].Principal.Name) {
			return strings.ToLower(accounts[i].Principal.Name) < strings.ToLower(accounts[j].Principal.Name)
		}
		return accounts[i].DatabaseName < accounts[j].DatabaseName
	})

	return AccessGovernanceReport{
		ServerID:   ac.server.ID,
		ServerName: ac.server.Name,
		Engine:     string(ac.server.Engine),
		Visibility: visibility,
		Summary:    summary,
		Databases:  ac.databases,
		Accounts:   accounts,
	}, nil
}

// GetPrincipalAccessDetail returns the full access map (inherited roles, role members,
// per-database breakdown, associated SPs/functions, object permissions, and active sessions)
// for principalID on serverID.
func (s *Service) GetPrincipalAccessDetail(serverID, principalID string) (PrincipalAccessDetail, error) {
	if err := s.requireUnlocked(); err != nil {
		return PrincipalAccessDetail{}, err
	}
	trimmedSrv := strings.TrimSpace(serverID)
	trimmedPrin := strings.TrimSpace(principalID)
	if trimmedSrv == "" || trimmedPrin == "" {
		return PrincipalAccessDetail{}, errors.New("serverID and principalID are required")
	}

	ac, err := s.getAccessCatalogContext(s.baseContext(), trimmedSrv, true)
	if err != nil {
		return PrincipalAccessDetail{}, err
	}
	target, ok := ac.prinByID[trimmedPrin]
	if !ok {
		return PrincipalAccessDetail{}, fmt.Errorf("principal %q not found on server %q", trimmedPrin, trimmedSrv)
	}

	eval := resolvePrincipalEvaluation(ac, target, true)
	members := collectRoleMembers(ac, target.ID)
	eval.account.IsRole = isRolePrincipal(target)
	if eval.account.IsRole {
		eval.account.MemberCount = len(members)
	} else if target.DatabaseID == "" {
		eval.account.LinkedDBUserCount = countLinkedDBUsers(ac, target)
	} else if login, ok := findOwningLogin(ac, target); ok {
		eval.account.LinkedLoginID = login.ID
	} else if possible, ok := findPossibleLegacyLogin(ac, target); ok {
		eval.account.PossibleLoginID = possible.ID
		eval.account.PossibleLoginName = possible.Name
	}

	return PrincipalAccessDetail{
		Account:          eval.account,
		InheritedRoles:   eval.inheritedRoles,
		MemberPrincipals: members,
		DatabaseAccess:   eval.databaseAccess,
		Routines:         eval.routines,
		Objects:          eval.objects,
		Sessions:         eval.sessions,
	}, nil
}

// GetConsolidatedPrincipalAccessDetail aggregates effective access, databases, objects, routines,
// sessions, and role members across multiple unified principal IDs (e.g., identical DB-only users
// or database roles repeated across databases).
func (s *Service) GetConsolidatedPrincipalAccessDetail(serverID string, principalIDs []string) (PrincipalAccessDetail, error) {
	if err := s.requireUnlocked(); err != nil {
		return PrincipalAccessDetail{}, err
	}
	trimmedSrv := strings.TrimSpace(serverID)
	if trimmedSrv == "" || len(principalIDs) == 0 {
		return PrincipalAccessDetail{}, errors.New("serverID and principalIDs are required")
	}

	ac, err := s.getAccessCatalogContext(s.baseContext(), trimmedSrv, true)
	if err != nil {
		return PrincipalAccessDetail{}, err
	}

	seen := make(map[string]bool, len(principalIDs))
	resolved := make([]storage.PrincipalRecord, 0, len(principalIDs))
	for _, rawID := range principalIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || seen[id] {
			continue
		}
		if p, ok := ac.prinByID[id]; ok {
			seen[id] = true
			resolved = append(resolved, p)
		}
	}
	if len(resolved) == 0 {
		return PrincipalAccessDetail{}, fmt.Errorf("no matching principals found on server %q", trimmedSrv)
	}

	sort.Slice(resolved, func(i, j int) bool {
		if (resolved[i].DatabaseID == "") != (resolved[j].DatabaseID == "") {
			return resolved[i].DatabaseID == ""
		}
		di := strings.ToLower(ac.dbNameByID[resolved[i].DatabaseID])
		dj := strings.ToLower(ac.dbNameByID[resolved[j].DatabaseID])
		if di != dj {
			return di < dj
		}
		return resolved[i].ID < resolved[j].ID
	})

	primary := resolved[0]
	extraIDs := make([]string, 0, len(resolved)-1)
	for _, p := range resolved[1:] {
		extraIDs = append(extraIDs, p.ID)
	}

	eval := resolvePrincipalEvaluationWithSeeds(ac, primary, extraIDs, true)

	memberByID := make(map[string]storage.PrincipalRecord)
	for _, p := range resolved {
		for _, m := range collectRoleMembers(ac, p.ID) {
			memberByID[m.ID] = m
		}
	}
	members := make([]storage.PrincipalRecord, 0, len(memberByID))
	for _, m := range memberByID {
		members = append(members, m)
	}
	sort.Slice(members, func(i, j int) bool {
		ni, nj := strings.ToLower(members[i].Name), strings.ToLower(members[j].Name)
		if ni != nj {
			return ni < nj
		}
		return members[i].DatabaseID < members[j].DatabaseID
	})

	eval.account.IsRole = isRolePrincipal(primary)
	if eval.account.IsRole {
		eval.account.MemberCount = len(members)
	} else if primary.DatabaseID == "" {
		eval.account.LinkedDBUserCount = countLinkedDBUsers(ac, primary)
	}

	if len(resolved) > 1 && primary.DatabaseID != "" {
		dbScope := consolidatedCustodyDBScope(ac, primary)
		serverKey := storage.AnnotationKeyPrincipal(ac.server.ID, dbScope, primary.Name)
		eval.account.DatabaseName = dbScope
		eval.account.CustodyKey = serverKey
		if c := ac.custodyByKey[custodyMapKey(serverKey, ac.server.Engine)]; c != nil {
			eval.account.Custody = c
			eval.account.CustodyInherited = false
			eval.account.CustodySourceKey = ""
			eval.account.CustodySourceDatabase = ""
			eval.account.CustodySourcePrincipal = ""
		} else {
			eval.account.Custody = nil
			eval.account.CustodyInherited = false
			eval.account.CustodySourceKey = ""
			eval.account.CustodySourceDatabase = ""
			eval.account.CustodySourcePrincipal = ""
			for _, p := range resolved {
				dbName := ac.dbNameByID[p.DatabaseID]
				k := storage.AnnotationKeyPrincipal(ac.server.ID, dbName, p.Name)
				if c := ac.custodyByKey[custodyMapKey(k, ac.server.Engine)]; c != nil {
					eval.account.Custody = c
					eval.account.CustodyInherited = true
					eval.account.CustodySourceKey = k
					eval.account.CustodySourceDatabase = dbName
					eval.account.CustodySourcePrincipal = p.Name
					break
				}
			}
		}
	}

	return PrincipalAccessDetail{
		Account:          eval.account,
		InheritedRoles:   eval.inheritedRoles,
		MemberPrincipals: members,
		DatabaseAccess:   eval.databaseAccess,
		Routines:         eval.routines,
		Objects:          eval.objects,
		Sessions:         eval.sessions,
	}, nil
}

func countLinkedDBUsers(ac *accessCatalogContext, login storage.PrincipalRecord) int {
	if ac.server.Engine != storage.EngineMSSQL || login.DatabaseID != "" || isRolePrincipal(login) {
		return 0
	}
	sid, ok := principalSID(login)
	if !ok || sid == "" {
		return 0
	}
	count := 0
	for _, p := range ac.dbUsersBySID[strings.ToLower(sid)] {
		if loginOwnsDBUser(login, p) {
			count++
		}
	}
	return count
}

// SavePrincipalCustody persists (encrypted at rest via annotations) or clears ownership/delivery
// metadata for a scanned principal.
func (s *Service) SavePrincipalCustody(req SavePrincipalCustodyRequest) (PrincipalCustody, error) {
	if err := s.requireUnlocked(); err != nil {
		return PrincipalCustody{}, err
	}
	key := storage.AnnotationKeyPrincipal(req.ServerID, req.DatabaseName, req.PrincipalName)
	if key == "" {
		return PrincipalCustody{}, errors.New("server_id and principal_name are required")
	}

	custody := PrincipalCustody{
		AssignedTo: strings.TrimSpace(req.AssignedTo),
		OwnerArea:  strings.TrimSpace(req.OwnerArea),
		TicketRef:  strings.TrimSpace(req.TicketRef),
		GrantedAt:  strings.TrimSpace(req.GrantedAt),
		Purpose:    strings.TrimSpace(req.Purpose),
		Notes:      strings.TrimSpace(req.Notes),
	}

	ctx := s.baseContext()
	st := s.activeStore()

	if custody.AssignedTo == "" && custody.OwnerArea == "" && custody.TicketRef == "" &&
		custody.GrantedAt == "" && custody.Purpose == "" && custody.Notes == "" {
		serverPrefix := strings.TrimSpace(req.ServerID) + "/"
		engine := storage.EngineMSSQL
		if srv, sErr := st.GetServer(ctx, strings.TrimSpace(req.ServerID)); sErr == nil {
			engine = srv.Engine
		}
		existing, err := st.ListAnnotations(ctx, principalAnnotationKind, serverPrefix)
		if err != nil {
			return PrincipalCustody{}, err
		}
		clearSource := strings.TrimSpace(req.ClearSourceKey)
		// Validate clearSource stays strictly within this server's namespace.
		if clearSource != "" && !strings.HasPrefix(custodyMapKey(clearSource, engine), custodyMapKey(serverPrefix, engine)) {
			clearSource = ""
		}
		wantKey := custodyMapKey(key, engine)
		wantClear := custodyMapKey(clearSource, engine)
		for _, ann := range existing {
			annKey := custodyMapKey(ann.TargetKey, engine)
			if annKey == wantKey || (wantClear != "" && annKey == wantClear) {
				if err := st.DeleteAnnotation(ctx, ann.ID); err != nil {
					return PrincipalCustody{}, err
				}
			}
		}
		s.invalidateLogbookCache()
		return PrincipalCustody{}, nil
	}

	rawBytes, err := json.Marshal(custody)
	if err != nil {
		return PrincipalCustody{}, fmt.Errorf("encode principal custody: %w", err)
	}
	saved, err := st.UpsertAnnotation(ctx, storage.AnnotationRecord{
		TargetKind: principalAnnotationKind,
		TargetKey:  key,
		Notes:      string(rawBytes),
		Source:     "human",
	})
	if err != nil {
		return PrincipalCustody{}, err
	}
	custody.UpdatedAt = saved.UpdatedAt
	s.invalidateLogbookCache()
	return custody, nil
}

func (s *Service) getAccessCatalogContext(ctx context.Context, serverID string, needExecuteAs bool) (*accessCatalogContext, error) {
	// D20: capture workspaceID and accessEpoch BEFORE calling activeStore() so a concurrent
	// workspace switch cannot cache data from workspace A under workspace B's key.
	wsID := s.activeWorkspaceID()
	s.accessMu.Lock()
	startEpoch := s.accessEpoch
	s.accessMu.Unlock()

	st := s.activeStore()
	srv, err := st.GetServer(ctx, serverID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("server %q not found", serverID)
		}
		return nil, err
	}
	runs, err := st.ListScanRuns(ctx, serverID)
	if err != nil {
		return nil, err
	}
	runSig := latestScanRunSignature(runs)
	scanInProgress := s.isScanRunning(serverID) || (len(runs) > 0 && runs[0].Status == "running")

	var cached *accessCatalogContext
	if !scanInProgress {
		s.accessMu.Lock()
		if s.accessCache != nil && s.accessEpoch == startEpoch {
			if entry, ok := s.accessCache[serverID]; ok &&
				entry.workspaceID == wsID &&
				entry.epoch == startEpoch &&
				entry.lastScannedAt == srv.LastScannedAt &&
				entry.lastAuditJSON == srv.LastAuditJSON &&
				entry.latestRunSig == runSig {
				cached = entry.ac
			}
		}
		s.accessMu.Unlock()
	}

	ac := cached
	if ac == nil {
		ac, err = s.loadAccessCatalogContextFromLoaded(ctx, st, srv, runs)
		if err != nil {
			return nil, err
		}
		if !scanInProgress && !s.isScanRunning(serverID) {
			curWS := s.activeWorkspaceID()
			s.accessMu.Lock()
			if s.accessEpoch == startEpoch && curWS == wsID && s.vault != nil && s.vault.IsUnlocked() {
				if s.accessCache == nil {
					s.accessCache = make(map[string]*cachedAccessContext)
				}
				s.accessCache[serverID] = &cachedAccessContext{
					workspaceID:   wsID,
					epoch:         startEpoch,
					lastScannedAt: srv.LastScannedAt,
					lastAuditJSON: srv.LastAuditJSON,
					latestRunSig:  runSig,
					ac:            ac,
				}
			}
			s.accessMu.Unlock()
		}
	}

	if needExecuteAs {
		if err := s.ensureExecuteAsIndex(ctx, st, ac); err != nil {
			return nil, err
		}
	}
	return ac, nil
}

func (s *Service) ensureExecuteAsIndex(ctx context.Context, st *storage.Store, ac *accessCatalogContext) error {
	ac.executeAsMu.Lock()
	defer ac.executeAsMu.Unlock()
	if ac.executeAsLoaded {
		return nil
	}
	rts, err := st.ListRoutinesByServer(ctx, ac.server.ID)
	if err != nil {
		return err
	}
	idx := make(map[string][]executeAsHit)
	for _, rt := range rts {
		if rt.Definition == "" {
			continue
		}
		matches := executeAsRe.FindAllStringSubmatch(rt.Definition, -1)
		if len(matches) == 0 {
			continue
		}
		dbName := ac.dbNameByID[rt.DatabaseID]
		seenCand := make(map[string]bool, len(matches))
		for _, m := range matches {
			if len(m) < 2 {
				continue
			}
			cand := strings.ToLower(strings.TrimSpace(m[1]))
			if cand == "" || executeAsBuiltins[cand] || seenCand[cand] {
				continue
			}
			seenCand[cand] = true
			idx[cand] = append(idx[cand], executeAsHit{
				DatabaseID:   rt.DatabaseID,
				DatabaseName: dbName,
				RoutineID:    rt.ID,
				SchemaName:   rt.SchemaName,
				RoutineName:  rt.Name,
				RoutineType:  rt.RoutineType,
			})
		}
	}
	ac.executeAsByPrincipal = idx
	ac.executeAsLoaded = true
	return nil
}

func (s *Service) loadAccessCatalogContextFromLoaded(ctx context.Context, st *storage.Store, srv storage.ServerRecord, runs []storage.ScanRun) (*accessCatalogContext, error) {
	serverID := srv.ID
	dbs, err := st.ListDatabases(ctx, serverID)
	if err != nil {
		return nil, err
	}
	principals, err := st.ListPrincipals(ctx, serverID)
	if err != nil {
		return nil, err
	}
	memberships, err := st.ListMemberships(ctx, serverID)
	if err != nil {
		return nil, err
	}
	permissions, err := st.ListPermissions(ctx, serverID)
	if err != nil {
		return nil, err
	}
	sessions, err := st.ListSessionSnapshots(ctx, serverID)
	if err != nil {
		return nil, err
	}
	anns, err := st.ListAnnotations(ctx, principalAnnotationKind, serverID+"/")
	if err != nil {
		return nil, err
	}
	allRoutines, err := st.ListRoutinesMetadataByServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	allObjects, err := st.ListDBObjectsByServer(ctx, serverID)
	if err != nil {
		return nil, err
	}

	ac := &accessCatalogContext{
		server:               srv,
		databases:            dbs,
		dbNameByID:           make(map[string]string, len(dbs)),
		dbIDByNameCI:         make(map[string]string, len(dbs)),
		principals:           principals,
		prinByID:             make(map[string]storage.PrincipalRecord, len(principals)),
		loginByNameCI:      make(map[string]storage.PrincipalRecord),
		loginByName:        make(map[string]storage.PrincipalRecord),
		loginBySID:         make(map[string]storage.PrincipalRecord),
		dbUsersByNameCI:    make(map[string][]storage.PrincipalRecord),
		dbUsersBySID:       make(map[string][]storage.PrincipalRecord),
		pgServerRoleByName:        make(map[string]storage.PrincipalRecord),
		pgDBCopiesByName:          make(map[string][]storage.PrincipalRecord),
		publicDBRoleByDBID:        make(map[string]string),
		guestDBUserByDBID:         make(map[string]storage.PrincipalRecord),
		guestConnectEnabledByDBID: make(map[string]bool),
		pgSchemaPermsCapturedByDB: make(map[string]bool),
		rolesByMember:             make(map[string][]string),
		membershipsByMember:       make(map[string][]storage.MembershipRecord),
		membersByRole:             make(map[string][]string),
		permissions:         permissions,
		permsByPrin:         make(map[string][]storage.PermissionRecord),
		routinesByDB:        make(map[string][]storage.RoutineRecord, len(dbs)),
		routinesByDBLookup:  make(map[string]map[string]storage.RoutineRecord, len(dbs)),
		objectsByDB:         make(map[string][]storage.DBObjectRecord, len(dbs)),
		objectsByDBLookup:   make(map[string]map[string]storage.DBObjectRecord, len(dbs)),
		sessions:            sessions,
		sessionsByLogin:     make(map[string][]storage.SessionSnapshotRecord),
		custodyByKey:        make(map[string]*PrincipalCustody, len(anns)),
		scanWarnings:        extractLatestScanWarnings(runs),
	}

	for _, db := range dbs {
		ac.dbNameByID[db.ID] = db.Name
		ac.dbIDByNameCI[strings.ToLower(db.Name)] = db.ID
	}

	for _, rt := range allRoutines {
		ac.routinesByDB[rt.DatabaseID] = append(ac.routinesByDB[rt.DatabaseID], rt)
		m := ac.routinesByDBLookup[rt.DatabaseID]
		if m == nil {
			m = make(map[string]storage.RoutineRecord)
			ac.routinesByDBLookup[rt.DatabaseID] = m
		}
		q := strings.ToLower(storage.QualifiedObjectName(rt.SchemaName, rt.Name))
		m[q] = rt
		nameLow := strings.ToLower(rt.Name)
		if _, exists := m[nameLow]; !exists {
			m[nameLow] = rt
		}
	}

	for _, o := range allObjects {
		ac.objectsByDB[o.DatabaseID] = append(ac.objectsByDB[o.DatabaseID], o)
		m := ac.objectsByDBLookup[o.DatabaseID]
		if m == nil {
			m = make(map[string]storage.DBObjectRecord)
			ac.objectsByDBLookup[o.DatabaseID] = m
		}
		q := strings.ToLower(storage.QualifiedObjectName(o.SchemaName, o.Name))
		m[q] = o
		nameLow := strings.ToLower(o.Name)
		if _, exists := m[nameLow]; !exists {
			m[nameLow] = o
		}
	}

	for _, p := range principals {
		ac.prinByID[p.ID] = p
		key := strings.ToLower(strings.TrimSpace(p.Name))
		engKey := principalNameKey(p.Name, srv.Engine)
		if strings.EqualFold(strings.TrimSpace(p.Name), "public") {
			if p.DatabaseID == "" {
				ac.publicServerRoleID = p.ID
			} else {
				ac.publicDBRoleByDBID[p.DatabaseID] = p.ID
			}
		}
		if srv.Engine == storage.EngineMSSQL && p.DatabaseID != "" && strings.EqualFold(strings.TrimSpace(p.Name), "guest") && !isRolePrincipal(p) {
			ac.guestDBUserByDBID[p.DatabaseID] = p
		}
		if srv.Engine == storage.EnginePostgres {
			if p.DatabaseID == "" {
				ac.pgServerRoleByName[engKey] = p
			} else {
				ac.pgDBCopiesByName[engKey] = append(ac.pgDBCopiesByName[engKey], p)
			}
		}
		if !isRolePrincipal(p) {
			sid, hasSID := principalSID(p)
			if p.DatabaseID == "" {
				ac.loginByNameCI[key] = p
				ac.loginByName[engKey] = p
				if hasSID && sid != "" {
					ac.loginBySID[strings.ToLower(sid)] = p
				}
			} else {
				ac.dbUsersByNameCI[key] = append(ac.dbUsersByNameCI[key], p)
				if hasSID && sid != "" {
					ac.dbUsersBySID[strings.ToLower(sid)] = append(ac.dbUsersBySID[strings.ToLower(sid)], p)
				}
			}
		}
	}
	for _, m := range memberships {
		ac.rolesByMember[m.MemberPrincipalID] = append(ac.rolesByMember[m.MemberPrincipalID], m.RolePrincipalID)
		ac.membershipsByMember[m.MemberPrincipalID] = append(ac.membershipsByMember[m.MemberPrincipalID], m)
		ac.membersByRole[m.RolePrincipalID] = append(ac.membersByRole[m.RolePrincipalID], m.MemberPrincipalID)
	}
	for _, perm := range permissions {
		ac.permsByPrin[perm.PrincipalID] = append(ac.permsByPrin[perm.PrincipalID], perm)
		if srv.Engine == storage.EnginePostgres && perm.DatabaseID != "" && strings.EqualFold(strings.TrimSpace(perm.ScopeType), "SCHEMA") {
			ac.pgSchemaPermsCapturedByDB[perm.DatabaseID] = true
		}
	}
	if srv.Engine == storage.EngineMSSQL {
		for dbID, guestPrin := range ac.guestDBUserByDBID {
			hasGrant := false
			hasDeny := false
			for _, perm := range ac.permsByPrin[guestPrin.ID] {
				if strings.ToUpper(strings.TrimSpace(perm.ScopeType)) != "DATABASE" {
					continue
				}
				if normalizePermUS(perm.PermissionName) != "CONNECT" {
					continue
				}
				if classifyPermissionCategory(perm.State, perm.PermissionName) == "deny" {
					hasDeny = true
				} else {
					hasGrant = true
				}
			}
			ac.guestConnectEnabledByDBID[dbID] = hasGrant && !hasDeny
		}
	}
	for _, snap := range sessions {
		loginKey := principalNameKey(snap.LoginName, srv.Engine)
		if loginKey != "" {
			ac.sessionsByLogin[loginKey] = append(ac.sessionsByLogin[loginKey], snap)
		}
	}
	for _, ann := range anns {
		if c := decodePrincipalCustody(ann); c != nil {
			ac.custodyByKey[custodyMapKey(ann.TargetKey, srv.Engine)] = c
		}
	}

	return ac, nil
}

func decodePrincipalCustody(ann storage.AnnotationRecord) *PrincipalCustody {
	raw := strings.TrimSpace(ann.Notes)
	if raw == "" {
		return nil
	}
	var c PrincipalCustody
	if err := json.Unmarshal([]byte(raw), &c); err == nil {
		if c.AssignedTo != "" || c.OwnerArea != "" || c.TicketRef != "" ||
			c.GrantedAt != "" || c.Purpose != "" || c.Notes != "" {
			if c.UpdatedAt == "" {
				c.UpdatedAt = ann.UpdatedAt
			}
			return &c
		}
	}
	return &PrincipalCustody{
		Notes:     raw,
		UpdatedAt: ann.UpdatedAt,
	}
}

func extractLatestScanWarnings(runs []storage.ScanRun) []string {
	if len(runs) == 0 {
		return []string{}
	}
	// D20: while a new scan is running, keep the warnings from the most recent finished scan.
	chosen := runs[0]
	for _, r := range runs {
		if r.Status != "running" {
			chosen = r
			break
		}
	}
	raw := strings.TrimSpace(chosen.WarningsJSON)
	if raw == "" {
		return []string{}
	}
	var warnings []string
	if err := json.Unmarshal([]byte(raw), &warnings); err != nil || warnings == nil {
		return []string{}
	}
	return warnings
}

func computeAccessVisibility(ac *accessCatalogContext) AccessVisibilityStatus {
	status := AccessVisibilityStatus{
		Level:              "full",
		CanScanPrincipals:  true,
		CanScanPermissions: true,
		CanScanSessions:    true,
		LastScannedAt:      ac.server.LastScannedAt,
		Limitations:        make([]AccessLimitation, 0),
		Warnings:           make([]string, 0),
	}

	if strings.TrimSpace(ac.server.LastScannedAt) == "" {
		status.Level = "unscanned"
		status.CanScanPrincipals = false
		status.CanScanPermissions = false
		status.CanScanSessions = false
		status.Limitations = append(status.Limitations, AccessLimitation{
			Code:     "SERVER_NOT_SCANNED",
			Severity: "info",
			Scope:    "server",
			Message:  "Server has not been scanned yet. Run a catalog scan to inspect accounts and permissions.",
		})
		return status
	}

	addedCode := make(map[string]bool)
	addLimit := func(lim AccessLimitation) {
		key := lim.Code + "|" + lim.Scope
		if addedCode[key] {
			return
		}
		addedCode[key] = true
		status.Limitations = append(status.Limitations, lim)
	}

	// 1. Inspect stored Pre-Flight Audit findings.
	if rawAudit := strings.TrimSpace(ac.server.LastAuditJSON); rawAudit != "" {
		var rep scanner.AuditReport
		if err := json.Unmarshal([]byte(rawAudit), &rep); err == nil {
			for _, iss := range rep.Issues {
				switch iss.Code {
				case "MISSING_VIEW_ANY_DEFINITION":
					addLimit(AccessLimitation{
						Code:           iss.Code,
						Severity:       "red",
						Scope:          "server",
						Message:        iss.Message,
						RemediationSQL: "GRANT VIEW ANY DEFINITION TO [tejonmap_ro];",
					})
				case "MISSING_VIEW_DEFINITION":
					addLimit(AccessLimitation{
						Code:           iss.Code,
						Severity:       "red",
						Scope:          "database",
						Message:        iss.Message,
						RemediationSQL: "GRANT VIEW DEFINITION TO [tejonmap_ro];",
					})
				case "MISSING_VIEW_SERVER_STATE":
					status.CanScanSessions = false
					addLimit(AccessLimitation{
						Code:           iss.Code,
						Severity:       "amber",
						Scope:          "sessions",
						Message:        iss.Message,
						RemediationSQL: "GRANT VIEW SERVER STATE TO [tejonmap_ro];",
					})
				case "MISSING_PROCESS":
					status.CanScanSessions = false
					addLimit(AccessLimitation{
						Code:           iss.Code,
						Severity:       "amber",
						Scope:          "sessions",
						Message:        iss.Message,
						RemediationSQL: "GRANT PROCESS ON *.* TO 'tejonmap_ro'@'%';",
					})
				}
			}
		}
	}

	// 2. Inspect latest scan run warnings for skipped security/principal/session sections.
	for _, w := range ac.scanWarnings {
		wl := strings.ToLower(w)
		switch {
		case strings.Contains(wl, "server principals skipped") || strings.Contains(wl, "postgres roles skipped") || strings.Contains(wl, "mysql server principals skipped"):
			status.CanScanPrincipals = false
			status.Warnings = append(status.Warnings, w)
			addLimit(AccessLimitation{
				Code:           "PRINCIPALS_SCAN_SKIPPED",
				Severity:       "red",
				Scope:          "server",
				Message:        w,
				RemediationSQL: defaultPrincipalRemediation(ac.server.Engine),
			})
		case strings.Contains(wl, "server memberships skipped") || strings.Contains(wl, "postgres role memberships skipped") || strings.Contains(wl, "mysql role memberships skipped"):
			status.Warnings = append(status.Warnings, w)
			addLimit(AccessLimitation{
				Code:           "MEMBERSHIPS_SCAN_SKIPPED",
				Severity:       "amber",
				Scope:          "server",
				Message:        w,
				RemediationSQL: defaultPrincipalRemediation(ac.server.Engine),
			})
		case strings.Contains(wl, "server permissions skipped") || strings.Contains(wl, "postgres database acls skipped") || strings.Contains(wl, "mysql database grants skipped"):
			status.CanScanPermissions = false
			status.Warnings = append(status.Warnings, w)
			addLimit(AccessLimitation{
				Code:           "SERVER_PERMISSIONS_SKIPPED",
				Severity:       "red",
				Scope:          "server",
				Message:        w,
				RemediationSQL: defaultPrincipalRemediation(ac.server.Engine),
			})
		case strings.Contains(wl, "database permissions in") || strings.Contains(wl, "routine permissions in"):
			status.Warnings = append(status.Warnings, w)
			addLimit(AccessLimitation{
				Code:           "DB_PERMISSIONS_PARTIAL",
				Severity:       "amber",
				Scope:          "database",
				Message:        w,
				RemediationSQL: defaultDBRemediation(ac.server.Engine),
			})
		case strings.Contains(wl, "active sessions skipped") || strings.Contains(wl, "pg_stat_activity") || strings.Contains(wl, "mysql processlist sessions skipped"):
			status.CanScanSessions = false
			status.Warnings = append(status.Warnings, w)
			addLimit(AccessLimitation{
				Code:           "SESSIONS_SCAN_SKIPPED",
				Severity:       "amber",
				Scope:          "sessions",
				Message:        w,
				RemediationSQL: defaultSessionRemediation(ac.server.Engine),
			})
		}
	}

	// 3. SQL Server silent-truncation heuristic: without VIEW ANY DEFINITION,
	// sys.server_principals returns no error but silently hides other logins.
	if ac.server.Engine == storage.EngineMSSQL && status.CanScanPrincipals && !addedCode["MISSING_VIEW_ANY_DEFINITION|server"] {
		nonSysLogins := 0
		for _, p := range ac.principals {
			if p.DatabaseID != "" || isSystemPrincipalName(p.Name) {
				continue
			}
			pt := strings.ToUpper(strings.TrimSpace(p.PrincipalType))
			if strings.Contains(pt, "LOGIN") {
				nonSysLogins++
			}
		}
		if nonSysLogins <= 1 {
			addLimit(AccessLimitation{
				Code:           "MSSQL_SILENT_LOGIN_TRUNCATION",
				Severity:       "amber",
				Scope:          "server",
				Message:        "Only 0–1 non-system SQL Server logins were visible. Without VIEW ANY DEFINITION, SQL Server silently hides other logins.",
				RemediationSQL: "GRANT VIEW ANY DEFINITION TO [tejonmap_ro];",
			})
		}
	}

	switch {
	case !status.CanScanPrincipals || !status.CanScanPermissions:
		status.Level = "restricted"
	case len(status.Limitations) > 0:
		status.Level = "partial"
	default:
		status.Level = "full"
	}

	return status
}

func defaultPrincipalRemediation(engine storage.EngineKind) string {
	switch engine {
	case storage.EnginePostgres:
		return `GRANT pg_monitor TO "tejonmap_ro";`
	case storage.EngineMySQL, storage.EngineMariaDB:
		return "GRANT SELECT ON mysql.* TO 'tejonmap_ro'@'%';"
	default:
		return "GRANT VIEW ANY DEFINITION TO [tejonmap_ro];"
	}
}

func defaultDBRemediation(engine storage.EngineKind) string {
	switch engine {
	case storage.EnginePostgres:
		return `GRANT USAGE ON SCHEMA public TO "tejonmap_ro";`
	case storage.EngineMySQL, storage.EngineMariaDB:
		return "GRANT SELECT ON mysql.tables_priv, mysql.procs_priv TO 'tejonmap_ro'@'%';"
	default:
		return "GRANT VIEW DEFINITION TO [tejonmap_ro];"
	}
}

func defaultSessionRemediation(engine storage.EngineKind) string {
	switch engine {
	case storage.EnginePostgres:
		return `GRANT pg_read_all_stats TO "tejonmap_ro";`
	case storage.EngineMySQL, storage.EngineMariaDB:
		return "GRANT PROCESS ON *.* TO 'tejonmap_ro'@'%';"
	default:
		return "GRANT VIEW SERVER STATE TO [tejonmap_ro];"
	}
}

type principalEvaluation struct {
	account        AccessAccountSummary
	inheritedRoles []storage.PrincipalRecord
	effectivePerms []storage.PermissionRecord
	databaseAccess []PrincipalDatabaseAccess
	routines       []PrincipalRoutineAccess
	objects        []PrincipalObjectAccess
	sessions       []storage.SessionSnapshotRecord
}

type deniedPermEntry struct {
	dbID      string
	dbName    string
	scopeRank int
	objName   string
	permUS    string
}

func permScopeRank(scopeUp string) int {
	switch scopeUp {
	case "SERVER":
		return 0
	case "DATABASE":
		return 1
	case "SCHEMA":
		return 2
	case "COLUMN":
		return 4
	default:
		return 3
	}
}

func normalizePermUS(raw string) string {
	us := strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(raw)), " ", "_")
	if us == "EXEC" {
		return "EXECUTE"
	}
	return us
}

func isPermissionDenied(perm storage.PermissionRecord, dbID, dbName string, denies []deniedPermEntry) bool {
	if len(denies) == 0 {
		return false
	}
	grantRank := permScopeRank(strings.ToUpper(strings.TrimSpace(perm.ScopeType)))
	grantUS := normalizePermUS(perm.PermissionName)
	for _, d := range denies {
		if d.scopeRank > grantRank {
			continue
		}
		if d.permUS != grantUS && d.permUS != "CONTROL" && d.permUS != "ALL" && d.permUS != "ALL_PRIVILEGES" {
			continue
		}
		if d.permUS != grantUS && grantUS == "CONNECT" {
			continue
		}
		if d.scopeRank > 0 {
			if d.dbID != "" && dbID != "" {
				if d.dbID != dbID {
					continue
				}
			} else if d.dbName != "" && dbName != "" && !strings.EqualFold(d.dbName, dbName) {
				continue
			}
		}
		switch d.scopeRank {
		case 0, 1:
			return true
		case 2:
			if grantRank == 2 {
				if strings.EqualFold(strings.TrimSpace(perm.ObjectName), d.objName) {
					return true
				}
			} else if grantRank == 4 {
				// COLUMN permission format: "schema.table.column"
				obj := strings.TrimSpace(perm.ObjectName)
				sch := ""
				if dot := strings.IndexByte(obj, '.'); dot > 0 {
					sch = strings.TrimSpace(obj[:dot])
				}
				if strings.EqualFold(sch, d.objName) {
					return true
				}
			} else {
				sch, _ := splitQualifiedName(perm.ObjectName)
				if strings.EqualFold(strings.TrimSpace(sch), d.objName) {
					return true
				}
			}
		case 3:
			targetObj := perm.ObjectName
			if grantRank == 4 {
				if dot := strings.LastIndex(targetObj, "."); dot > 0 {
					targetObj = targetObj[:dot]
				}
			}
			if objectNameMatches(d.objName, targetObj) {
				return true
			}
		case 4:
			if grantRank == 4 && strings.EqualFold(strings.TrimSpace(d.objName), strings.TrimSpace(perm.ObjectName)) {
				return true
			}
		}
	}
	return false
}

func (ac *accessCatalogContext) ensurePGPublicCache() *pgPublicSummaryCache {
	ac.pgPublicCacheOnce.Do(func() {
		cache := &pgPublicSummaryCache{
			publicRoleName: "PUBLIC",
			byDB:           make(map[string]*pgPublicDBSummary, len(ac.databases)),
			allDBLevels:    make(map[string]string),
		}
		if pub, ok := ac.prinByID[ac.publicServerRoleID]; ok {
			copyPub := pub
			cache.publicRoleName = pub.Name
			cache.publicRoleRecord = &copyPub
		}
		ensureDB := func(dbID, dbName string) *pgPublicDBSummary {
			if dbName == "" && dbID != "" {
				dbName = ac.dbNameByID[dbID]
			}
			if dbID == "" && dbName != "" {
				dbID = ac.dbIDByNameCI[strings.ToLower(dbName)]
			}
			if dbID == "" || dbName == "" {
				return nil
			}
			st, ok := cache.byDB[dbID]
			if !ok {
				st = &pgPublicDBSummary{
					dbID:        dbID,
					dbName:      dbName,
					schemaUsage: make(map[string]bool),
					objKeys:     make(map[string]bool),
				}
				cache.byDB[dbID] = st
			}
			return st
		}

		// Collect server-level PUBLIC permissions and DB-level PUBLIC permissions.
		type pubPerm struct {
			perm storage.PermissionRecord
			dbID string
		}
		var allPerms []pubPerm
		if ac.publicServerRoleID != "" {
			for _, perm := range ac.permsByPrin[ac.publicServerRoleID] {
				allPerms = append(allPerms, pubPerm{perm: perm, dbID: perm.DatabaseID})
			}
		}
		for dbID, pubID := range ac.publicDBRoleByDBID {
			if pubID == "" {
				continue
			}
			for _, perm := range ac.permsByPrin[pubID] {
				allPerms = append(allPerms, pubPerm{perm: perm, dbID: dbID})
			}
		}
		if len(allPerms) > 0 {
			cache.hasAnyPerms = true
		}

		// First pass: schema USAGE granted to PUBLIC per database.
		for _, pp := range allPerms {
			perm := pp.perm
			if strings.ToUpper(strings.TrimSpace(perm.ScopeType)) != "SCHEMA" {
				continue
			}
			cat := classifyPermissionCategory(perm.State, perm.PermissionName)
			if cat == "deny" {
				continue
			}
			permUS := normalizePermUS(perm.PermissionName)
			if permUS == "USAGE" || permUS == "ALL" || permUS == "ALL_PRIVILEGES" {
				if st := ensureDB(pp.dbID, ""); st != nil {
					sch := strings.ToLower(strings.TrimSpace(perm.ObjectName))
					if sch != "" {
						st.schemaUsage[sch] = true
					}
				}
			}
		}

		// Second pass: aggregate PUBLIC permissions, object keys, routines, and levels per DB.
		globalObjKeys := make(map[string]bool)
		for _, pp := range allPerms {
			perm := pp.perm
			dbID := pp.dbID
			dbName := ac.dbNameByID[dbID]
			scopeUp := strings.ToUpper(strings.TrimSpace(perm.ScopeType))
			permUp := strings.ToUpper(strings.TrimSpace(perm.PermissionName))
			stateUp := strings.ToUpper(strings.TrimSpace(perm.State))
			if scopeUp == "DATABASE" && dbName == "" && perm.ObjectName != "" {
				dbName = perm.ObjectName
				dbID = ac.dbIDByNameCI[strings.ToLower(dbName)]
			}
			st := ensureDB(dbID, dbName)
			cache.totalPermCount++
			if st != nil {
				st.hasAnyPerm = true
				st.permCount++
			}
			cat := classifyPermissionCategory(perm.State, perm.PermissionName)
			if cat == "deny" {
				continue
			}

			// If PG schema USAGE is required and PUBLIC itself lacks USAGE on the object's schema,
			// defer evaluation so principals with their own USAGE still see it.
			if ac.pgSchemaPermsCapturedByDB[dbID] {
				if sch := pgPermSchemaName(perm); sch != "" && (st == nil || !st.schemaUsage[sch]) {
					permCopy := perm
					if permCopy.DatabaseID == "" {
						permCopy.DatabaseID = dbID
					}
					if st != nil {
						st.pendingSchemaPerms = append(st.pendingSchemaPerms, permCopy)
					}
					cache.pendingPerms = append(cache.pendingPerms, permCopy)
					continue
				}
			}

			if st != nil {
				switch cat {
				case "admin":
					st.isAdmin = true
					st.writeCnt++
				case "write":
					st.writeCnt++
				case "execute":
					st.execCnt++
				case "basic":
				default:
					st.readCnt++
				}
			}
			switch cat {
			case "admin":
				cache.hasAdmin = true
			case "write":
				cache.hasWrite = true
			case "execute":
				cache.hasExec = true
			case "basic":
			default:
				cache.hasRead = true
			}

			matchedRoutine := false
			if dbID != "" && perm.ObjectName != "" {
				if _, ok := ac.routinesByDBLookup[dbID][strings.ToLower(strings.TrimSpace(perm.ObjectName))]; ok {
					matchedRoutine = true
					cache.totalRtCount++
					if st != nil {
						st.rtCount++
					}
				}
			}
			if !matchedRoutine && scopeUp == "ROUTINE" {
				matchedRoutine = true
				cache.totalRtCount++
				if st != nil {
					st.rtCount++
				}
			}
			if !matchedRoutine {
				objKey := strings.ToLower(dbID + "|" + scopeUp + "|" + perm.ObjectName + "|" + permUp + "|" + stateUp + "|public")
				if st != nil {
					st.objKeys[objKey] = true
				}
				globalObjKeys[objKey] = true
			}
		}
		cache.totalObjCount = len(globalObjKeys)

		names := make([]string, 0, len(cache.byDB))
		for _, st := range cache.byDB {
			if st.hasAnyPerm {
				names = append(names, st.dbName)
			}
			st.dbLevel = classifyAccessLevel(st.isAdmin, st.writeCnt > 0, st.execCnt > 0 || st.rtCount > 0, st.readCnt > 0, false)
			if st.dbLevel != "none" {
				cache.allDBLevels[st.dbName] = st.dbLevel
			}
		}
		sort.Slice(names, func(i, j int) bool {
			return strings.ToLower(names[i]) < strings.ToLower(names[j])
		})
		cache.allDBNames = names
		ac.pgPublicCache = cache
	})
	return ac.pgPublicCache
}

func (ac *accessCatalogContext) isPGRolePowerful(serverRoleID string) bool {
	ac.pgRolePowerOnce.Do(func() {
		ac.pgRolePowerByID = make(map[string]bool)
		// Determine whether each cluster role has admin/write privileges strictly EXCLUDING PUBLIC.
		for _, p := range ac.principals {
			if ac.server.Engine != storage.EnginePostgres || p.DatabaseID != "" {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(p.Name), "public") {
				continue
			}
			visited := map[string]bool{p.ID: true}
			queue := []string{p.ID}
			for _, dbCopy := range ac.pgDBCopiesByName[principalNameKey(p.Name, ac.server.Engine)] {
				if !visited[dbCopy.ID] {
					visited[dbCopy.ID] = true
					queue = append(queue, dbCopy.ID)
				}
			}
			powerful := false
			for len(queue) > 0 && !powerful {
				curr := queue[0]
				queue = queue[1:]
				currPrin, ok := ac.prinByID[curr]
				if !ok {
					continue
				}
				low := strings.ToLower(strings.TrimSpace(currPrin.Name))
				if currPrin.IsSuperuserOrSysadmin || isAdminRoleForEngine(currPrin, ac.server.Engine) || pgHasDangerousAttr(currPrin) || low == "pg_write_all_data" {
					powerful = true
					break
				}
				for _, perm := range ac.permsByPrin[curr] {
					cat := classifyPermissionCategory(perm.State, perm.PermissionName)
					if cat == "admin" || cat == "write" {
						powerful = true
						break
					}
				}
				if powerful {
					break
				}
				for _, m := range ac.membershipsByMember[curr] {
					if !membershipInherits(m, currPrin, ac.server.Engine) {
						continue
					}
					roleID := m.RolePrincipalID
					if visited[roleID] {
						continue
					}
					rolePrin, exists := ac.prinByID[roleID]
					if !exists || strings.EqualFold(strings.TrimSpace(rolePrin.Name), "public") {
						continue
					}
					visited[roleID] = true
					queue = append(queue, roleID)
					if rolePrin.DatabaseID == "" {
						for _, dbCopy := range ac.pgDBCopiesByName[principalNameKey(rolePrin.Name, ac.server.Engine)] {
							if !visited[dbCopy.ID] {
								visited[dbCopy.ID] = true
								queue = append(queue, dbCopy.ID)
							}
						}
					}
				}
			}
			ac.pgRolePowerByID[p.ID] = powerful
		}
	})
	return ac.pgRolePowerByID[serverRoleID]
}

func computePGAssumablePowerfulRoles(ac *accessCatalogContext, target storage.PrincipalRecord, inheritedVisited map[string]bool) []string {
	if ac.server.Engine != storage.EnginePostgres || strings.EqualFold(strings.TrimSpace(target.Name), "public") {
		return nil
	}
	root := target
	if target.DatabaseID != "" {
		if srvRole, ok := ac.pgServerRoleByName[principalNameKey(target.Name, ac.server.Engine)]; ok {
			root = srvRole
		} else {
			return nil
		}
	}
	// Walk memberships reachable via SET ROLE (first edge requires set=true; inside an assumed role,
	// further inherited or settable roles become reachable too).
	type queueItem struct {
		id string
	}
	visited := map[string]bool{root.ID: true}
	var queue []queueItem
	var assumableSet = make(map[string]bool)

	for _, m := range ac.membershipsByMember[root.ID] {
		if !membershipCanSet(m, ac.server.Engine) {
			continue
		}
		roleID := m.RolePrincipalID
		if visited[roleID] {
			continue
		}
		rolePrin, ok := ac.prinByID[roleID]
		if !ok || strings.EqualFold(strings.TrimSpace(rolePrin.Name), "public") {
			continue
		}
		visited[roleID] = true
		queue = append(queue, queueItem{id: roleID})
	}

	targetHasSuper := root.IsSuperuserOrSysadmin
	targetHasDangerous := pgHasDangerousAttr(root)

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]
		rolePrin, ok := ac.prinByID[item.id]
		if !ok {
			continue
		}
		if ac.isPGRolePowerful(rolePrin.ID) {
			notInherited := !inheritedVisited[rolePrin.ID]
			extraNonInhAttr := (rolePrin.IsSuperuserOrSysadmin && !targetHasSuper) || (pgHasDangerousAttr(rolePrin) && !targetHasDangerous)
			if notInherited || extraNonInhAttr {
				assumableSet[rolePrin.Name] = true
			}
		}
		for _, m := range ac.membershipsByMember[item.id] {
			if !membershipInherits(m, rolePrin, ac.server.Engine) && !membershipCanSet(m, ac.server.Engine) {
				continue
			}
			nextID := m.RolePrincipalID
			if visited[nextID] {
				continue
			}
			nextPrin, exists := ac.prinByID[nextID]
			if !exists || strings.EqualFold(strings.TrimSpace(nextPrin.Name), "public") {
				continue
			}
			visited[nextID] = true
			queue = append(queue, queueItem{id: nextID})
		}
	}
	if len(assumableSet) == 0 {
		return nil
	}
	return mapKeysSorted(assumableSet)
}

func resolvePrincipalEvaluation(ac *accessCatalogContext, target storage.PrincipalRecord, fullDetail bool) principalEvaluation {
	return resolvePrincipalEvaluationWithSeedsMode(ac, target, nil, fullDetail, fullDetail)
}

func resolvePrincipalEvaluationWithPerms(ac *accessCatalogContext, target storage.PrincipalRecord, fullDetail bool) principalEvaluation {
	return resolvePrincipalEvaluationWithSeedsMode(ac, target, nil, fullDetail, true)
}

func resolvePrincipalEvaluationWithSeeds(ac *accessCatalogContext, target storage.PrincipalRecord, extraSeedIDs []string, fullDetail bool) principalEvaluation {
	return resolvePrincipalEvaluationWithSeedsMode(ac, target, extraSeedIDs, fullDetail, fullDetail)
}

func resolvePrincipalEvaluationWithSeedsMode(ac *accessCatalogContext, target storage.PrincipalRecord, extraSeedIDs []string, fullDetail, needEffectivePerms bool) principalEvaluation {
	// Seed principal IDs: target itself, any explicitly consolidated sibling IDs, plus
	// (for MSSQL server logins) any matching DB-level user with the same SID so server-login
	// views show complete cross-DB access.
	seedSeen := map[string]bool{target.ID: true}
	seedIDs := []string{target.ID}
	for _, id := range extraSeedIDs {
		if id != "" && !seedSeen[id] {
			seedSeen[id] = true
			seedIDs = append(seedIDs, id)
		}
	}
	ownedDBIDs := make(map[string]bool)
	if ac.server.Engine == storage.EngineMSSQL && target.DatabaseID == "" && !isRolePrincipal(target) {
		if sid, ok := principalSID(target); ok && sid != "" {
			for _, p := range ac.dbUsersBySID[strings.ToLower(sid)] {
				if loginOwnsDBUser(target, p) && !seedSeen[p.ID] {
					seedSeen[p.ID] = true
					seedIDs = append(seedIDs, p.ID)
					if p.DatabaseID != "" {
						ownedDBIDs[p.DatabaseID] = true
					}
				}
			}
		}
	} else if ac.server.Engine == storage.EnginePostgres && target.DatabaseID == "" {
		// Fold PG DB-level copies of this cluster-wide role so its DB table/routine/schema/column permissions are included.
		for _, p := range ac.pgDBCopiesByName[principalNameKey(target.Name, ac.server.Engine)] {
			if !seedSeen[p.ID] {
				seedSeen[p.ID] = true
				seedIDs = append(seedIDs, p.ID)
			}
		}
	}

	visited := make(map[string]bool, len(seedIDs)+4)
	viaRoleByID := make(map[string]string)
	queue := make([]string, 0, len(seedIDs)+4)
	for _, id := range seedIDs {
		if !visited[id] {
			visited[id] = true
			queue = append(queue, id)
		}
	}

	inheritedRoles := make([]storage.PrincipalRecord, 0)
	inheritedRoleNames := make([]string, 0)
	seenRoleName := make(map[string]bool)

	enqueueImplicitPublic := func(pubID string) {
		if pubID == "" || visited[pubID] {
			return
		}
		visited[pubID] = true
		queue = append(queue, pubID)
		if pubPrin, ok := ac.prinByID[pubID]; ok {
			viaRoleByID[pubID] = pubPrin.Name
			if len(ac.permsByPrin[pubID]) > 0 || len(ac.membershipsByMember[pubID]) > 0 {
				rnKey := principalNameKey(pubPrin.Name, ac.server.Engine)
				if !seenRoleName[rnKey] {
					seenRoleName[rnKey] = true
					inheritedRoleNames = append(inheritedRoleNames, pubPrin.Name)
					inheritedRoles = append(inheritedRoles, pubPrin)
				}
			}
		}
	}

	// G28: on PostgreSQL, compute PUBLIC summary once per catalog instead of traversing all 300+ PUBLIC nodes
	// for every account row when neither fullDetail nor raw effectivePerms is requested.
	usePGPublicCache := ac.server.Engine == storage.EnginePostgres &&
		!fullDetail && !needEffectivePerms &&
		!strings.EqualFold(strings.TrimSpace(target.Name), "public")
	var pgPubCache *pgPublicSummaryCache
	if usePGPublicCache {
		pgPubCache = ac.ensurePGPublicCache()
	}

	if !strings.EqualFold(strings.TrimSpace(target.Name), "public") {
		switch ac.server.Engine {
		case storage.EnginePostgres:
			if !usePGPublicCache {
				enqueueImplicitPublic(ac.publicServerRoleID)
				if target.DatabaseID != "" {
					enqueueImplicitPublic(ac.publicDBRoleByDBID[target.DatabaseID])
				} else {
					for _, pubID := range ac.publicDBRoleByDBID {
						enqueueImplicitPublic(pubID)
					}
				}
			}
		case storage.EngineMSSQL:
			for _, id := range seedIDs {
				sp, ok := ac.prinByID[id]
				if !ok || isRolePrincipal(sp) {
					continue
				}
				if sp.DatabaseID == "" {
					enqueueImplicitPublic(ac.publicServerRoleID)
				} else {
					enqueueImplicitPublic(ac.publicDBRoleByDBID[sp.DatabaseID])
				}
			}
			// G25.3: server logins without a SID-linked DB user inherit guest (when CONNECT is granted)
			// and that DB's public role.
			if target.DatabaseID == "" && !isRolePrincipal(target) {
				for dbID, guestPrin := range ac.guestDBUserByDBID {
					if ownedDBIDs[dbID] || !ac.guestConnectEnabledByDBID[dbID] {
						continue
					}
					if !visited[guestPrin.ID] {
						visited[guestPrin.ID] = true
						viaRoleByID[guestPrin.ID] = guestPrin.Name
						queue = append(queue, guestPrin.ID)
						if len(ac.permsByPrin[guestPrin.ID]) > 0 || len(ac.membershipsByMember[guestPrin.ID]) > 0 {
							gnKey := principalNameKey(guestPrin.Name, ac.server.Engine)
							if !seenRoleName[gnKey] {
								seenRoleName[gnKey] = true
								inheritedRoleNames = append(inheritedRoleNames, guestPrin.Name)
								inheritedRoles = append(inheritedRoles, guestPrin)
							}
						}
					}
					enqueueImplicitPublic(ac.publicDBRoleByDBID[dbID])
				}
			}
		}
	}

	// Track non-PUBLIC inherited roles for PG assumable-role computation.
	nonPublicInherited := make(map[string]bool, len(visited))
	for pid := range visited {
		nonPublicInherited[pid] = true
	}

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		currPrin := ac.prinByID[curr]
		for _, m := range ac.membershipsByMember[curr] {
			// D19: honor PostgreSQL NOINHERIT and PG 16+ per-membership inherit_option=false.
			if !membershipInherits(m, currPrin, ac.server.Engine) {
				continue
			}
			roleID := m.RolePrincipalID
			if visited[roleID] {
				continue
			}
			visited[roleID] = true
			nonPublicInherited[roleID] = true
			queue = append(queue, roleID)
			if rolePrin, exists := ac.prinByID[roleID]; exists {
				inheritedRoles = append(inheritedRoles, rolePrin)
				viaRoleByID[roleID] = rolePrin.Name
				roleKey := principalNameKey(rolePrin.Name, ac.server.Engine)
				if !seenRoleName[roleKey] {
					seenRoleName[roleKey] = true
					inheritedRoleNames = append(inheritedRoleNames, rolePrin.Name)
				}
				// For PostgreSQL inherited roles, also pull in their DB-level copies so inherited table/schema/column perms flow through.
				if ac.server.Engine == storage.EnginePostgres && rolePrin.DatabaseID == "" {
					if target.DatabaseID != "" {
						for _, dbCopy := range ac.pgDBCopiesByName[roleKey] {
							if dbCopy.DatabaseID == target.DatabaseID && !visited[dbCopy.ID] {
								visited[dbCopy.ID] = true
								nonPublicInherited[dbCopy.ID] = true
								viaRoleByID[dbCopy.ID] = rolePrin.Name
							}
						}
					} else {
						for _, dbCopy := range ac.pgDBCopiesByName[roleKey] {
							if !visited[dbCopy.ID] {
								visited[dbCopy.ID] = true
								nonPublicInherited[dbCopy.ID] = true
								viaRoleByID[dbCopy.ID] = rolePrin.Name
							}
						}
					}
				}
			}
		}
	}

	if usePGPublicCache && pgPubCache != nil && pgPubCache.hasAnyPerms {
		rnKey := principalNameKey(pgPubCache.publicRoleName, ac.server.Engine)
		if !seenRoleName[rnKey] {
			seenRoleName[rnKey] = true
			inheritedRoleNames = append(inheritedRoleNames, pgPubCache.publicRoleName)
			if pgPubCache.publicRoleRecord != nil {
				inheritedRoles = append(inheritedRoles, *pgPubCache.publicRoleRecord)
			}
		}
	}
	sort.Strings(inheritedRoleNames)

	// Collect effective permissions across all visited principal IDs.
	type effPerm struct {
		perm    storage.PermissionRecord
		viaRole string
	}
	effectivePerms := make([]effPerm, 0)
	var rawEffectivePerms []storage.PermissionRecord
	if needEffectivePerms {
		rawEffectivePerms = make([]storage.PermissionRecord, 0)
	}
	for pid := range visited {
		via := viaRoleByID[pid]
		for _, perm := range ac.permsByPrin[pid] {
			if ac.server.Engine == storage.EngineMSSQL && strings.EqualFold(via, "public") && isImplicitMSSQLPublicSystemPerm(perm) {
				continue
			}
			// For PG DB copies evaluated with fullDetail/needEffectivePerms, ignore server PUBLIC grants belonging to other DBs.
			if ac.server.Engine == storage.EnginePostgres && target.DatabaseID != "" && strings.EqualFold(via, "public") && perm.DatabaseID == "" && strings.EqualFold(strings.TrimSpace(perm.ScopeType), "DATABASE") {
				targetDBName := ac.dbNameByID[target.DatabaseID]
				if targetDBName != "" && !strings.EqualFold(strings.TrimSpace(perm.ObjectName), targetDBName) {
					continue
				}
			}
			effectivePerms = append(effectivePerms, effPerm{perm: perm, viaRole: via})
			if needEffectivePerms {
				rawEffectivePerms = append(rawEffectivePerms, perm)
			}
		}
	}

	// Reuse pre-built routine & object lookups per DB from accessCatalogContext.
	routinesByDBLookup := ac.routinesByDBLookup
	objectsByDBLookup := ac.objectsByDBLookup

	var routines []PrincipalRoutineAccess
	if fullDetail {
		routines = make([]PrincipalRoutineAccess, 0)
	}
	seenRoutine := make(map[string]bool)
	addRoutine := func(entry PrincipalRoutineAccess) {
		key := strings.ToLower(entry.DatabaseID + "|" + entry.SchemaName + "." + entry.RoutineName + "|" + entry.PermissionName + "|" + entry.State + "|" + entry.ViaRole + "|" + entry.AssociationKind)
		if seenRoutine[key] {
			return
		}
		seenRoutine[key] = true
		if fullDetail {
			routines = append(routines, entry)
		}
	}

	var objects []PrincipalObjectAccess
	if fullDetail {
		objects = make([]PrincipalObjectAccess, 0)
	}
	seenObject := make(map[string]bool)
	dbSet := make(map[string]bool)

	type dbStats struct {
		dbID      string
		dbName    string
		roles     map[string]bool
		permCount int
		rtCount   int
		writeCnt  int
		execCnt   int
		readCnt   int
		denyCnt   int
		isAdmin   bool
		isDBOwner bool
	}
	dbStatsMap := make(map[string]*dbStats)
	ensureDBStats := func(dbID, dbName string) *dbStats {
		if dbName == "" && dbID != "" {
			dbName = ac.dbNameByID[dbID]
		}
		if dbID == "" && dbName != "" {
			dbID = ac.dbIDByNameCI[strings.ToLower(dbName)]
		}
		if dbName == "" {
			return nil
		}
		k := strings.ToLower(dbName)
		dbSet[dbName] = true
		if st, ok := dbStatsMap[k]; ok {
			return st
		}
		st := &dbStats{dbID: dbID, dbName: dbName, roles: make(map[string]bool)}
		dbStatsMap[k] = st
		return st
	}

	// Build DENY precedence index (direct/inherited DENYs plus MSSQL db_deny* fixed roles).
	denies := make([]deniedPermEntry, 0)
	dbDenyReader := make(map[string]bool)
	dbDenyWriter := make(map[string]bool)
	for pid := range visited {
		if p, ok := ac.prinByID[pid]; ok && p.DatabaseID != "" {
			switch strings.ToLower(strings.TrimSpace(p.Name)) {
			case "db_denydatareader":
				dbDenyReader[p.DatabaseID] = true
				denies = append(denies, deniedPermEntry{dbID: p.DatabaseID, dbName: ac.dbNameByID[p.DatabaseID], scopeRank: 1, permUS: "SELECT"})
			case "db_denydatawriter":
				dbDenyWriter[p.DatabaseID] = true
				for _, w := range []string{"INSERT", "UPDATE", "DELETE"} {
					denies = append(denies, deniedPermEntry{dbID: p.DatabaseID, dbName: ac.dbNameByID[p.DatabaseID], scopeRank: 1, permUS: w})
				}
			}
		}
	}
	for _, ep := range effectivePerms {
		if classifyPermissionCategory(ep.perm.State, ep.perm.PermissionName) != "deny" {
			continue
		}
		dDBID := ep.perm.DatabaseID
		dDBName := ac.dbNameByID[dDBID]
		dScopeUp := strings.ToUpper(strings.TrimSpace(ep.perm.ScopeType))
		if dScopeUp == "DATABASE" && dDBName == "" && ep.perm.ObjectName != "" {
			dDBName = ep.perm.ObjectName
			dDBID = ac.dbIDByNameCI[strings.ToLower(dDBName)]
		}
		denies = append(denies, deniedPermEntry{
			dbID:      dDBID,
			dbName:    dDBName,
			scopeRank: permScopeRank(dScopeUp),
			objName:   strings.TrimSpace(ep.perm.ObjectName),
			permUS:    normalizePermUS(ep.perm.PermissionName),
		})
	}

	// Register databases where the principal (or linked DB users / inherited roles) exists.
	for pid := range visited {
		if p, ok := ac.prinByID[pid]; ok && p.DatabaseID != "" {
			ds := ensureDBStats(p.DatabaseID, ac.dbNameByID[p.DatabaseID])
			if ds != nil {
				low := strings.ToLower(strings.TrimSpace(p.Name))
				if (p.IsSuperuserOrSysadmin && ac.server.Engine != storage.EnginePostgres) || isAdminRoleForEngine(p, ac.server.Engine) {
					ds.isAdmin = true
				}
				if (p.IsSuperuserOrSysadmin && ac.server.Engine != storage.EnginePostgres) || (ac.server.Engine == storage.EngineMSSQL && low == "db_owner") {
					ds.isDBOwner = true
				}
				if writeRoleNames[low] && !(low == "db_datawriter" && dbDenyWriter[p.DatabaseID]) {
					ds.writeCnt++
				}
				if readRoleNames[low] && !(low == "db_datareader" && dbDenyReader[p.DatabaseID]) {
					ds.readCnt++
				}
				if low == "db_denydatareader" || low == "db_denydatawriter" {
					ds.denyCnt++
				}
				if strings.Contains(strings.ToUpper(p.PrincipalType), "ROLE") && p.ID != target.ID {
					ds.roles[p.Name] = true
				}
			}
		}
	}

	serverWideAllDBAdmin := (target.IsSuperuserOrSysadmin && (ac.server.Engine != storage.EngineMSSQL || target.DatabaseID == "")) ||
		isServerWideAdminRole(target, ac.server.Engine)
	hasAdmin := target.IsSuperuserOrSysadmin || isAdminRoleForEngine(target, ac.server.Engine) ||
		(ac.server.Engine == storage.EnginePostgres && pgHasDangerousAttr(target))
	hasWrite := false
	hasExecute := false
	hasRead := false
	hasDeny := len(dbDenyReader) > 0 || len(dbDenyWriter) > 0
	totalDenyCount := 0
	grantedRoutineCount := 0
	targetLow := strings.ToLower(strings.TrimSpace(target.Name))
	pgReadAll := targetLow == "pg_read_all_data"
	pgWriteAll := targetLow == "pg_write_all_data"
	if pgReadAll {
		hasRead = true
	}
	if pgWriteAll {
		hasWrite = true
	}
	// G25.4: fixed DB role rows themselves must reflect their built-in level (never "none").
	if ac.server.Engine == storage.EngineMSSQL && target.DatabaseID != "" {
		if writeRoleNames[targetLow] {
			hasWrite = true
		}
		if readRoleNames[targetLow] {
			hasRead = true
		}
		if targetLow == "db_denydatareader" || targetLow == "db_denydatawriter" {
			hasDeny = true
		}
	}
	schemaExpanded := 0

	for _, role := range inheritedRoles {
		low := strings.ToLower(strings.TrimSpace(role.Name))
		if isServerWideAdminRole(role, ac.server.Engine) {
			serverWideAllDBAdmin = true
			hasAdmin = true
		}
		// D19: in PostgreSQL, SUPERUSER (rolsuper) and role attributes are never inherited via membership.
		if isAdminRoleForEngine(role, ac.server.Engine) || (role.IsSuperuserOrSysadmin && ac.server.Engine != storage.EnginePostgres) {
			hasAdmin = true
		}
		if writeRoleNames[low] {
			if low == "pg_write_all_data" {
				pgWriteAll = true
				hasWrite = true
			} else if low != "db_datawriter" || role.DatabaseID == "" || !dbDenyWriter[role.DatabaseID] {
				hasWrite = true
			}
		}
		if readRoleNames[low] {
			if low == "pg_read_all_data" {
				pgReadAll = true
				hasRead = true
			} else if low != "db_datareader" || role.DatabaseID == "" || !dbDenyReader[role.DatabaseID] {
				hasRead = true
			}
		}
		if low == "db_denydatareader" || low == "db_denydatawriter" {
			hasDeny = true
		}
	}

	// G25.2: detect MSSQL server-level DENY CONNECT SQL on non-sysadmin logins and their SID-linked DB users.
	loginBlocked := false
	if ac.server.Engine == storage.EngineMSSQL && !serverWideAllDBAdmin {
		for _, ep := range effectivePerms {
			if isMSSQLDenyConnectSQL(ep.perm) {
				loginBlocked = true
				break
			}
		}
		if !loginBlocked && target.DatabaseID != "" && !isRolePrincipal(target) {
			if login, ok := findOwningLogin(ac, target); ok && !login.IsSuperuserOrSysadmin && !isServerWideAdminRole(login, ac.server.Engine) {
				for _, lp := range ac.permsByPrin[login.ID] {
					if isMSSQLDenyConnectSQL(lp) {
						loginBlocked = true
						break
					}
				}
			}
		}
	}

	// Pre-scan non-denied SERVER-level privileges to extend across all databases where applicable.
	type globalMySQLPerm struct {
		perm storage.PermissionRecord
		cat  string
	}
	var globalMySQLPerms []globalMySQLPerm
	mssqlSelectAllUserSec := false
	for _, ep := range effectivePerms {
		perm := ep.perm
		if strings.ToUpper(strings.TrimSpace(perm.ScopeType)) != "SERVER" {
			continue
		}
		cat := classifyPermissionCategory(perm.State, perm.PermissionName)
		if cat == "deny" || isPermissionDenied(perm, "", "", denies) {
			continue
		}
		permUS := normalizePermUS(perm.PermissionName)
		switch ac.server.Engine {
		case storage.EngineMSSQL:
			if permUS == "CONTROL_SERVER" {
				serverWideAllDBAdmin = true
				hasAdmin = true
			}
			if permUS == "SELECT_ALL_USER_SECURABLES" {
				mssqlSelectAllUserSec = true
				hasRead = true
			}
		case storage.EngineMySQL, storage.EngineMariaDB:
			if permUS == "SUPER" || permUS == "ALL" || permUS == "ALL_PRIVILEGES" {
				serverWideAllDBAdmin = true
				hasAdmin = true
			} else if cat == "admin" || cat == "write" || cat == "execute" || cat == "read" {
				switch permUS {
				case "PROCESS", "SHOW_DATABASES", "REPLICATION_CLIENT", "REPLICA_MONITOR", "SLAVE_MONITOR", "BINLOG_MONITOR":
				default:
					globalMySQLPerms = append(globalMySQLPerms, globalMySQLPerm{perm: perm, cat: cat})
				}
			}
		}
	}

	if serverWideAllDBAdmin || mssqlSelectAllUserSec || pgReadAll || pgWriteAll || len(globalMySQLPerms) > 0 {
		for _, db := range ac.databases {
			ds := ensureDBStats(db.ID, db.Name)
			if ds == nil {
				continue
			}
			if serverWideAllDBAdmin {
				ds.isAdmin = true
			}
			if mssqlSelectAllUserSec || pgReadAll {
				ds.readCnt++
			}
			if pgWriteAll {
				ds.writeCnt++
			}
			for _, gp := range globalMySQLPerms {
				// G27: honor MySQL 8.0 partial revokes (DATABASE-scoped DENY) per database.
				dbCopy := gp.perm
				dbCopy.ScopeType = "DATABASE"
				dbCopy.ObjectName = db.Name
				if isPermissionDenied(dbCopy, db.ID, db.Name, denies) {
					continue
				}
				switch gp.cat {
				case "admin":
					ds.isAdmin = true
					ds.writeCnt++
				case "write":
					ds.writeCnt++
				case "execute":
					ds.execCnt++
				case "read":
					ds.readCnt++
				}
			}
		}
	}

	// G26.2: collect PostgreSQL schema USAGE grants per database so object/routine/column grants
	// without USAGE on their schema do not count as effective access.
	var pgSchemaUsageByDB map[string]map[string]bool
	if ac.server.Engine == storage.EnginePostgres {
		pgSchemaUsageByDB = make(map[string]map[string]bool)
		addUsage := func(dbID, schemaName string) {
			if dbID == "" || schemaName == "" {
				return
			}
			if pgSchemaUsageByDB[dbID] == nil {
				pgSchemaUsageByDB[dbID] = make(map[string]bool)
			}
			pgSchemaUsageByDB[dbID][strings.ToLower(strings.TrimSpace(schemaName))] = true
		}
		for _, ep := range effectivePerms {
			if strings.ToUpper(strings.TrimSpace(ep.perm.ScopeType)) != "SCHEMA" {
				continue
			}
			if classifyPermissionCategory(ep.perm.State, ep.perm.PermissionName) == "deny" {
				continue
			}
			permUS := normalizePermUS(ep.perm.PermissionName)
			if permUS == "USAGE" || permUS == "ALL" || permUS == "ALL_PRIVILEGES" {
				addUsage(ep.perm.DatabaseID, ep.perm.ObjectName)
			}
		}
		if usePGPublicCache && pgPubCache != nil {
			if target.DatabaseID != "" {
				if pubDB := pgPubCache.byDB[target.DatabaseID]; pubDB != nil {
					for sch := range pubDB.schemaUsage {
						addUsage(target.DatabaseID, sch)
					}
				}
			} else {
				for dbID, pubDB := range pgPubCache.byDB {
					for sch := range pubDB.schemaUsage {
						addUsage(dbID, sch)
					}
				}
			}
		}
	}

	hasPGSchemaUsage := func(dbID string, perm storage.PermissionRecord) bool {
		if ac.server.Engine != storage.EnginePostgres || serverWideAllDBAdmin || !ac.pgSchemaPermsCapturedByDB[dbID] {
			return true
		}
		sch := pgPermSchemaName(perm)
		if sch == "" {
			return true
		}
		return pgSchemaUsageByDB[dbID][sch]
	}

	for _, ep := range effectivePerms {
		perm := ep.perm
		dbID := perm.DatabaseID
		dbName := ac.dbNameByID[dbID]
		scopeUp := strings.ToUpper(strings.TrimSpace(perm.ScopeType))
		permUp := strings.ToUpper(strings.TrimSpace(perm.PermissionName))
		stateUp := strings.ToUpper(strings.TrimSpace(perm.State))
		cat := classifyPermissionCategory(perm.State, perm.PermissionName)
		isDeny := cat == "deny"
		isWrite := !isDeny && cat == "write"
		isExec := !isDeny && cat == "execute"
		isAdminPerm := !isDeny && cat == "admin"
		isBasic := !isDeny && cat == "basic"

		if scopeUp == "DATABASE" && dbName == "" && perm.ObjectName != "" {
			dbName = perm.ObjectName
			dbID = ac.dbIDByNameCI[strings.ToLower(dbName)]
		}

		ds := ensureDBStats(dbID, dbName)
		suppressed := !isDeny && !(serverWideAllDBAdmin || (ds != nil && ds.isDBOwner)) && isPermissionDenied(perm, dbID, dbName, denies)
		if !suppressed && !isDeny && !hasPGSchemaUsage(dbID, perm) {
			suppressed = true
		}
		if ds != nil {
			ds.permCount++
			if isDeny {
				ds.denyCnt++
			} else if !suppressed {
				switch cat {
				case "admin":
					ds.isAdmin = true
					ds.writeCnt++
				case "write":
					ds.writeCnt++
				case "execute":
					ds.execCnt++
				case "basic":
				default:
					ds.readCnt++
				}
			}
		}

		if isDeny {
			hasDeny = true
			totalDenyCount++
		} else if !suppressed {
			switch cat {
			case "admin":
				hasAdmin = true
			case "write":
				hasWrite = true
			case "execute":
				hasExecute = true
			case "basic":
			default:
				hasRead = true
			}
		}

		// Check if permission maps directly to a cataloged routine.
		matchedRoutine := false
		if dbID != "" && perm.ObjectName != "" {
			if rt, ok := routinesByDBLookup[dbID][strings.ToLower(strings.TrimSpace(perm.ObjectName))]; ok {
				matchedRoutine = true
				assoc := "direct_permission"
				if ep.viaRole != "" {
					assoc = "role_permission"
				}
				addRoutine(PrincipalRoutineAccess{
					DatabaseID:      dbID,
					DatabaseName:    dbName,
					RoutineID:       rt.ID,
					SchemaName:      rt.SchemaName,
					RoutineName:     rt.Name,
					RoutineType:     rt.RoutineType,
					PermissionName:  perm.PermissionName,
					State:           perm.State,
					ViaRole:         ep.viaRole,
					AssociationKind: assoc,
				})
				if !isDeny && !suppressed {
					grantedRoutineCount++
					if ds != nil {
						ds.rtCount++
					}
				}
			}
		}

		if !matchedRoutine && scopeUp == "ROUTINE" {
			matchedRoutine = true
			schemaName, rtName := splitQualifiedName(perm.ObjectName)
			assoc := "direct_permission"
			if ep.viaRole != "" {
				assoc = "role_permission"
			}
			addRoutine(PrincipalRoutineAccess{
				DatabaseID:      dbID,
				DatabaseName:    dbName,
				RoutineID:       "",
				SchemaName:      schemaName,
				RoutineName:     rtName,
				RoutineType:     "ROUTINE",
				PermissionName:  perm.PermissionName,
				State:           perm.State,
				ViaRole:         ep.viaRole,
				AssociationKind: assoc,
			})
			if !isDeny && !suppressed {
				grantedRoutineCount++
				if ds != nil {
					ds.rtCount++
				}
			}
		}

		// Expand SCHEMA or DATABASE EXECUTE/CONTROL grants to cataloged routines (capped).
		if !isDeny && !suppressed && dbID != "" && (permUp == "EXECUTE" || permUp == "CONTROL") && (scopeUp == "SCHEMA" || scopeUp == "DATABASE") {
			for _, rt := range ac.routinesByDB[dbID] {
				if schemaExpanded >= maxSchemaExpandedSPs {
					break
				}
				if scopeUp == "SCHEMA" && !strings.EqualFold(rt.SchemaName, strings.TrimSpace(perm.ObjectName)) {
					continue
				}
				addRoutine(PrincipalRoutineAccess{
					DatabaseID:      dbID,
					DatabaseName:    dbName,
					RoutineID:       rt.ID,
					SchemaName:      rt.SchemaName,
					RoutineName:     rt.Name,
					RoutineType:     rt.RoutineType,
					PermissionName:  perm.PermissionName,
					State:           perm.State,
					ViaRole:         ep.viaRole,
					AssociationKind: "schema_permission",
				})
				schemaExpanded++
				grantedRoutineCount++
				if ds != nil {
					ds.rtCount++
				}
			}
		}

		_ = isAdminPerm
		_ = isExec
		_ = isBasic

		if !matchedRoutine {
			objType := scopeUp
			if dbID != "" && perm.ObjectName != "" {
				if o, ok := objectsByDBLookup[dbID][strings.ToLower(strings.TrimSpace(perm.ObjectName))]; ok {
					objType = strings.ToUpper(o.ObjectType)
				}
			}
			objKey := strings.ToLower(dbID + "|" + scopeUp + "|" + perm.ObjectName + "|" + permUp + "|" + stateUp + "|" + ep.viaRole)
			if !seenObject[objKey] {
				seenObject[objKey] = true
				if fullDetail {
					objects = append(objects, PrincipalObjectAccess{
						DatabaseID:     dbID,
						DatabaseName:   dbName,
						ScopeType:      perm.ScopeType,
						ObjectName:     perm.ObjectName,
						ObjectType:     objType,
						PermissionName: perm.PermissionName,
						State:          perm.State,
						ViaRole:        ep.viaRole,
						IsWrite:        isWrite,
					})
				}
			}
		}
	}

	// Fold precomputed PostgreSQL PUBLIC summary (G28) without re-traversing 300 DBs per account.
	extraPermCount := 0
	extraObjCount := 0
	if usePGPublicCache && pgPubCache != nil && pgPubCache.hasAnyPerms {
		applyPending := func(pending []storage.PermissionRecord) {
			for _, perm := range pending {
				if !hasPGSchemaUsage(perm.DatabaseID, perm) {
					continue
				}
				cat := classifyPermissionCategory(perm.State, perm.PermissionName)
				ds := ensureDBStats(perm.DatabaseID, ac.dbNameByID[perm.DatabaseID])
				if ds != nil {
					switch cat {
					case "admin":
						ds.isAdmin = true
						ds.writeCnt++
					case "write":
						ds.writeCnt++
					case "execute":
						ds.execCnt++
					case "basic":
					default:
						ds.readCnt++
					}
				}
				switch cat {
				case "admin":
					hasAdmin = true
				case "write":
					hasWrite = true
				case "execute":
					hasExecute = true
				case "basic":
				default:
					hasRead = true
				}
			}
		}
		if target.DatabaseID != "" {
			if pubDB := pgPubCache.byDB[target.DatabaseID]; pubDB != nil && pubDB.hasAnyPerm {
				ds := ensureDBStats(pubDB.dbID, pubDB.dbName)
				if ds != nil {
					ds.permCount += pubDB.permCount
					ds.rtCount += pubDB.rtCount
					ds.writeCnt += pubDB.writeCnt
					ds.execCnt += pubDB.execCnt
					ds.readCnt += pubDB.readCnt
					if pubDB.isAdmin {
						ds.isAdmin = true
					}
				}
				extraPermCount = pubDB.permCount
				extraObjCount = len(pubDB.objKeys)
				grantedRoutineCount += pubDB.rtCount
				if pubDB.isAdmin {
					hasAdmin = true
				}
				if pubDB.writeCnt > 0 {
					hasWrite = true
				}
				if pubDB.execCnt > 0 || pubDB.rtCount > 0 {
					hasExecute = true
				}
				if pubDB.readCnt > 0 {
					hasRead = true
				}
				applyPending(pubDB.pendingSchemaPerms)
			}
		} else {
			for _, name := range pgPubCache.allDBNames {
				dbSet[name] = true
			}
			extraPermCount = pgPubCache.totalPermCount
			extraObjCount = pgPubCache.totalObjCount
			grantedRoutineCount += pgPubCache.totalRtCount
			if pgPubCache.hasAdmin {
				hasAdmin = true
			}
			if pgPubCache.hasWrite {
				hasWrite = true
			}
			if pgPubCache.hasExec {
				hasExecute = true
			}
			if pgPubCache.hasRead {
				hasRead = true
			}
			applyPending(pgPubCache.pendingPerms)
		}
	}

	// On detail view, also include pre-indexed routines declaring EXECUTE AS <principal>.
	if fullDetail && len(ac.executeAsByPrincipal) > 0 {
		targetNames := make(map[string]bool, len(seedIDs))
		for _, id := range seedIDs {
			if p, ok := ac.prinByID[id]; ok {
				if low := strings.ToLower(strings.TrimSpace(p.Name)); low != "" {
					targetNames[low] = true
				}
			}
		}
		for cand := range targetNames {
			for _, hit := range ac.executeAsByPrincipal[cand] {
				addRoutine(PrincipalRoutineAccess{
					DatabaseID:      hit.DatabaseID,
					DatabaseName:    hit.DatabaseName,
					RoutineID:       hit.RoutineID,
					SchemaName:      hit.SchemaName,
					RoutineName:     hit.RoutineName,
					RoutineType:     hit.RoutineType,
					PermissionName:  "EXECUTE AS",
					State:           "GRANT",
					AssociationKind: "execute_as",
				})
				if ds := ensureDBStats(hit.DatabaseID, hit.DatabaseName); ds != nil {
					ds.rtCount++
				}
			}
		}
	}

	// Match active session snapshots for this login via O(1) index (including bare user part of MySQL user@host).
	var matchedSessions []storage.SessionSnapshotRecord
	if fullDetail {
		matchedSessions = make([]storage.SessionSnapshotRecord, 0)
	}
	totalSessionCount := 0
	appSet := make(map[string]bool)
	targetLoginKey := principalNameKey(target.Name, ac.server.Engine)
	targetBareUserKey := ""
	if ac.server.Engine == storage.EngineMySQL || ac.server.Engine == storage.EngineMariaDB {
		if userPart, _, hasAt := strings.Cut(targetLoginKey, "@"); hasAt {
			targetBareUserKey = strings.TrimSpace(userPart)
		}
	}
	processSession := func(snap storage.SessionSnapshotRecord) {
		if fullDetail {
			matchedSessions = append(matchedSessions, snap)
		}
		totalSessionCount += snap.SessionCount
		if app := strings.TrimSpace(snap.AppName); app != "" {
			appSet[app] = true
		}
		if snap.DatabaseName != "" {
			ensureDBStats(ac.dbIDByNameCI[strings.ToLower(snap.DatabaseName)], snap.DatabaseName)
		}
	}
	if targetBareUserKey == "" || targetBareUserKey == targetLoginKey {
		for _, snap := range ac.sessionsByLogin[targetLoginKey] {
			processSession(snap)
		}
	} else {
		seenSess := make(map[string]bool)
		for _, snap := range ac.sessionsByLogin[targetLoginKey] {
			seenSess[snap.ID] = true
			processSession(snap)
		}
		for _, snap := range ac.sessionsByLogin[targetBareUserKey] {
			if !seenSess[snap.ID] {
				seenSess[snap.ID] = true
				processSession(snap)
			}
		}
	}
	observedApps := mapKeysSorted(appSet)
	databases := mapKeysSorted(dbSet)

	// Compute overall access level.
	accessLevel := classifyAccessLevel(hasAdmin, hasWrite, hasExecute || grantedRoutineCount > 0, hasRead, hasDeny)
	if loginBlocked {
		accessLevel = "no_login"
	}

	// G29: compute per-database effective levels for both list filtering/export and detail breakdown.
	dbLevels := make(map[string]string)
	if usePGPublicCache && pgPubCache != nil && target.DatabaseID == "" {
		for dbName, pubLevel := range pgPubCache.allDBLevels {
			if pubLevel != "none" {
				dbLevels[dbName] = pubLevel
			}
		}
	}
	var dbAccess []PrincipalDatabaseAccess
	if fullDetail {
		dbAccess = make([]PrincipalDatabaseAccess, 0, len(dbStatsMap))
	}
	for _, ds := range dbStatsMap {
		dbLevel := classifyAccessLevel(ds.isAdmin || serverWideAllDBAdmin, ds.writeCnt > 0, ds.execCnt > 0 || ds.rtCount > 0, ds.readCnt > 0, ds.denyCnt > 0)
		if existingPub, ok := dbLevels[ds.dbName]; ok && accessLevelRank(existingPub) < accessLevelRank(dbLevel) {
			dbLevel = existingPub
		}
		if loginBlocked {
			dbLevel = "no_login"
		}
		if dbLevel != "none" {
			dbLevels[ds.dbName] = dbLevel
		}
		if fullDetail {
			dbAccess = append(dbAccess, PrincipalDatabaseAccess{
				DatabaseID:           ds.dbID,
				DatabaseName:         ds.dbName,
				AccessLevel:          dbLevel,
				Roles:                mapKeysSorted(ds.roles),
				PermissionCount:      ds.permCount,
				RoutineCount:         ds.rtCount,
				WritePermissionCount: ds.writeCnt,
				DenyCount:            ds.denyCnt,
			})
		}
	}

	// G26.3: compute PostgreSQL assumable powerful roles reachable via SET ROLE.
	var assumableRoles []string
	if ac.server.Engine == storage.EnginePostgres {
		assumableRoles = computePGAssumablePowerfulRoles(ac, target, nonPublicInherited)
	}

	// Build and sort detail slices only when fullDetail is requested.
	if fullDetail {
		sort.Slice(dbAccess, func(i, j int) bool {
			return strings.ToLower(dbAccess[i].DatabaseName) < strings.ToLower(dbAccess[j].DatabaseName)
		})

		sort.Slice(routines, func(i, j int) bool {
			if routines[i].DatabaseName != routines[j].DatabaseName {
				return strings.ToLower(routines[i].DatabaseName) < strings.ToLower(routines[j].DatabaseName)
			}
			return strings.ToLower(routines[i].SchemaName+"."+routines[i].RoutineName) <
				strings.ToLower(routines[j].SchemaName+"."+routines[j].RoutineName)
		})
		sort.Slice(objects, func(i, j int) bool {
			if objects[i].IsWrite != objects[j].IsWrite {
				return objects[i].IsWrite
			}
			if objects[i].DatabaseName != objects[j].DatabaseName {
				return strings.ToLower(objects[i].DatabaseName) < strings.ToLower(objects[j].DatabaseName)
			}
			return strings.ToLower(objects[i].ObjectName) < strings.ToLower(objects[j].ObjectName)
		})
	}

	ownDBName := ac.dbNameByID[target.DatabaseID]
	custodyKey := storage.AnnotationKeyPrincipal(ac.server.ID, ownDBName, target.Name)
	custody := ac.custodyByKey[custodyMapKey(custodyKey, ac.server.Engine)]
	custodyInherited := false
	custodySourceKey := ""
	custodySourceDB := ""
	custodySourcePrincipal := ""
	if custody == nil && len(seedIDs) > 1 {
		extraSeeds := make([]storage.PrincipalRecord, 0, len(seedIDs)-1)
		for _, sid := range seedIDs[1:] {
			if sp, ok := ac.prinByID[sid]; ok {
				extraSeeds = append(extraSeeds, sp)
			}
		}
		sort.Slice(extraSeeds, func(i, j int) bool {
			return strings.ToLower(ac.dbNameByID[extraSeeds[i].DatabaseID]) < strings.ToLower(ac.dbNameByID[extraSeeds[j].DatabaseID])
		})
		for _, sp := range extraSeeds {
			dbName := ac.dbNameByID[sp.DatabaseID]
			k := storage.AnnotationKeyPrincipal(ac.server.ID, dbName, sp.Name)
			if c := ac.custodyByKey[custodyMapKey(k, ac.server.Engine)]; c != nil {
				custody = c
				custodyInherited = true
				custodySourceKey = k
				custodySourceDB = dbName
				custodySourcePrincipal = sp.Name
				break
			}
		}
	}
	// N9/F26: never inherit _server custody onto a DB role or an orphan/contained DB user colliding with a server login;
	// instead honor scoped consolidated custody (_dbrole, _dbuser:<sid>, _dbuser) on reload.
	if custody == nil && target.DatabaseID != "" {
		scope := consolidatedCustodyDBScope(ac, target)
		if scope != "" {
			scopedKey := storage.AnnotationKeyPrincipal(ac.server.ID, scope, target.Name)
			if c := ac.custodyByKey[custodyMapKey(scopedKey, ac.server.Engine)]; c != nil {
				custody = c
				custodyInherited = true
				custodySourceKey = scopedKey
				custodySourceDB = scope
				custodySourcePrincipal = target.Name
			}
		} else {
			_, serverLoginExists := ac.loginByName[principalNameKey(target.Name, ac.server.Engine)]
			if !serverLoginExists {
				serverKey := storage.AnnotationKeyPrincipal(ac.server.ID, "", target.Name)
				if c := ac.custodyByKey[custodyMapKey(serverKey, ac.server.Engine)]; c != nil {
					custody = c
					custodyInherited = true
					custodySourceKey = serverKey
					custodySourceDB = "_server"
					custodySourcePrincipal = target.Name
				}
			}
		}
	}

	return principalEvaluation{
		account: AccessAccountSummary{
			Principal:              target,
			DatabaseName:           ownDBName,
			IsSystem:               isSystemPrincipalName(target.Name),
			LoginBlocked:           loginBlocked,
			AssumableRoles:         assumableRoles,
			AccessLevel:            accessLevel,
			DatabaseLevels:         dbLevels,
			InheritedRoles:         inheritedRoleNames,
			Databases:              databases,
			RoutineCount:           grantedRoutineCount,
			ObjectCount:            len(seenObject) + extraObjCount,
			PermissionCount:        len(effectivePerms) + extraPermCount,
			DenyCount:              totalDenyCount,
			ActiveSessionCount:     totalSessionCount,
			ObservedApps:           observedApps,
			CustodyKey:             custodyKey,
			Custody:                custody,
			CustodyInherited:       custodyInherited,
			CustodySourceKey:       custodySourceKey,
			CustodySourceDatabase:  custodySourceDB,
			CustodySourcePrincipal: custodySourcePrincipal,
		},
		inheritedRoles: inheritedRoles,
		effectivePerms: rawEffectivePerms,
		databaseAccess: dbAccess,
		routines:       routines,
		objects:        objects,
		sessions:       matchedSessions,
	}
}

func countRoleMembers(ac *accessCatalogContext, roleID string) int {
	direct := ac.membersByRole[roleID]
	if len(direct) == 0 {
		return 0
	}
	visited := map[string]bool{roleID: true}
	queue := []string{roleID}
	count := 0
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, memberID := range ac.membersByRole[curr] {
			if visited[memberID] {
				continue
			}
			visited[memberID] = true
			queue = append(queue, memberID)
			if _, ok := ac.prinByID[memberID]; ok {
				count++
			}
		}
	}
	return count
}

func collectRoleMembers(ac *accessCatalogContext, roleID string) []storage.PrincipalRecord {
	visited := map[string]bool{roleID: true}
	queue := []string{roleID}
	out := make([]storage.PrincipalRecord, 0)
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, memberID := range ac.membersByRole[curr] {
			if visited[memberID] {
				continue
			}
			visited[memberID] = true
			queue = append(queue, memberID)
			if m, ok := ac.prinByID[memberID]; ok {
				out = append(out, m)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func isSystemPrincipalName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	if systemPrincipalExact[lower] {
		return true
	}
	return strings.HasPrefix(lower, "pg_") ||
		strings.HasPrefix(lower, "db_") ||
		strings.HasPrefix(lower, "##") ||
		strings.HasPrefix(lower, `nt service\`) ||
		strings.HasPrefix(lower, `nt authority\`) ||
		strings.HasPrefix(lower, "mysql.") ||
		strings.HasPrefix(lower, "mariadb.")
}

func classifyAccessLevel(isAdmin, isWrite, isExec, isRead, isDeny bool) string {
	switch {
	case isAdmin:
		return "admin"
	case isWrite:
		return "write"
	case isExec:
		return "execute"
	case isRead:
		return "read"
	case isDeny:
		return "deny_only"
	default:
		return "none"
	}
}

func accessLevelRank(level string) int {
	switch level {
	case "admin":
		return 0
	case "write":
		return 1
	case "execute":
		return 2
	case "read":
		return 3
	case "no_login":
		return 4
	case "deny_only":
		return 5
	default:
		return 6
	}
}

func splitQualifiedName(qualified string) (schemaName, objName string) {
	trimmed := strings.TrimSpace(qualified)
	if idx := strings.LastIndexByte(trimmed, '.'); idx > 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx+1:])
	}
	return "", trimmed
}

func mapKeysSorted(m map[string]bool) []string {
	if len(m) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}
