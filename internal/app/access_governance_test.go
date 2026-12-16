package app

import (
	"context"
	"encoding/json"
	"testing"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestAccessGovernanceVisibilityLimitationsAndCustody(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// 1. Unscanned server -> visibility.level == "unscanned"
	srvUnscanned := storage.ServerRecord{
		ID:       "srv-unscanned",
		Name:     "SQL-Pending",
		Engine:   storage.EngineMSSQL,
		Host:     "10.0.0.10",
		Port:     1433,
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
	}
	if err := h.store.UpsertServer(ctx, srvUnscanned); err != nil {
		t.Fatalf("UpsertServer unscanned: %v", err)
	}
	repUnscanned, err := h.svc.GetServerAccessGovernance(srvUnscanned.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance unscanned: %v", err)
	}
	if repUnscanned.Visibility.Level != "unscanned" || len(repUnscanned.Visibility.Limitations) != 1 || repUnscanned.Visibility.Limitations[0].Code != "SERVER_NOT_SCANNED" {
		t.Fatalf("unexpected unscanned visibility: %+v", repUnscanned.Visibility)
	}

	// 2. Scanned MSSQL server with audit limitation + full cross-DB login/user, SPs, and custody.
	auditJSON, _ := json.Marshal(scanner.AuditReport{
		Status: storage.AuditAmber,
		Issues: []scanner.AuditIssue{
			{Code: "MISSING_VIEW_SERVER_STATE", Severity: "red", Message: "Missing VIEW SERVER STATE server permission"},
		},
	})
	srv := storage.ServerRecord{
		ID:            "srv-erp",
		Name:          "SQL-ERP-PROD",
		Engine:        storage.EngineMSSQL,
		Host:          "10.0.0.20",
		Port:          1433,
		AuthMode:      storage.AuthSQL,
		Username:      "tejonmap_ro",
		LastScannedAt: "2026-12-09T10:00:00Z",
		LastAuditJSON: string(auditJSON),
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	warnJSON, _ := json.Marshal([]string{"active sessions skipped: permission denied"})
	if err := h.store.CreateScanRun(ctx, storage.ScanRun{
		ID:           "run-1",
		ServerID:     srv.ID,
		StartedAt:    "2026-12-09T10:00:00Z",
		FinishedAt:   "2026-12-09T10:01:00Z",
		Status:       "partial",
		WarningsJSON: string(warnJSON),
	}); err != nil {
		t.Fatalf("UpsertScanRun: %v", err)
	}

	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-erp", ServerID: srv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "p-login-ventas", ServerID: srv.ID, Name: "app_ventas", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x1001"}`},
			{ID: "p-login-bi", ServerID: srv.ID, Name: "svc_bi_ro", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x1002"}`},
			{ID: "p-login-old", ServerID: srv.ID, Name: "old_vendor", PrincipalType: "SQL_LOGIN", IsDisabled: true, MetadataJSON: `{"sid":"0x1003"}`},
			{ID: "p-sa", ServerID: srv.ID, Name: "sa", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true, MetadataJSON: `{"sid":"0x01"}`},
		},
		Sessions: []storage.SessionSnapshotRecord{
			{ID: "sess-1", ScanRunID: "run-1", ServerID: srv.ID, CapturedAt: "2026-12-09T10:00:00Z", DatabaseName: "CoreERP", LoginName: "app_ventas", ClientHost: "APP-01", ClientIP: "10.0.1.5", AppName: "VentasAPI", SessionCount: 4},
		},
	}); err != nil {
		t.Fatalf("SaveServerMetaSnapshot: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-erp", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-orders", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-create", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_CreateOrder", RoutineType: "PROCEDURE", Definition: "CREATE PROCEDURE dbo.sp_CreateOrder AS BEGIN SELECT 1 END"},
			{ID: "rt-audit", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_AuditSale", RoutineType: "PROCEDURE", Definition: "CREATE PROCEDURE dbo.sp_AuditSale WITH EXECUTE AS 'app_ventas' AS BEGIN SELECT 1 END"},
			{ID: "rt-report", DatabaseID: "db-erp", SchemaName: "rep", Name: "sp_DailySales", RoutineType: "PROCEDURE", Definition: "CREATE PROCEDURE rep.sp_DailySales AS BEGIN SELECT 1 END"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "dp-ventas", ServerID: srv.ID, DatabaseID: "db-erp", Name: "app_ventas", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x1001"}`},
			{ID: "dp-role-exec", ServerID: srv.ID, DatabaseID: "db-erp", Name: "rol_ventas_exec", PrincipalType: "DATABASE_ROLE"},
			{ID: "dp-bi", ServerID: srv.ID, DatabaseID: "db-erp", Name: "svc_bi_ro", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x1002"}`},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-ventas-role", ServerID: srv.ID, DatabaseID: "db-erp", MemberPrincipalID: "dp-ventas", RolePrincipalID: "dp-role-exec"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-1", ServerID: srv.ID, DatabaseID: "db-erp", PrincipalID: "dp-role-exec", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.sp_CreateOrder", PermissionName: "EXECUTE", State: "GRANT"},
			{ID: "perm-2", ServerID: srv.ID, DatabaseID: "db-erp", PrincipalID: "dp-ventas", ScopeType: "SCHEMA", ObjectName: "rep", PermissionName: "EXECUTE", State: "GRANT"},
			{ID: "perm-3", ServerID: srv.ID, DatabaseID: "db-erp", PrincipalID: "dp-ventas", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Orders", PermissionName: "INSERT", State: "GRANT"},
			{ID: "perm-4", ServerID: srv.ID, DatabaseID: "db-erp", PrincipalID: "dp-bi", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Orders", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("SaveDatabaseSnapshot: %v", err)
	}

	// Save custody for app_ventas (Bitácora-style ownership record).
	savedCustody, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		DatabaseName:  "",
		PrincipalName: "app_ventas",
		AssignedTo:    "Equipo Facturación",
		OwnerArea:     "Finanzas / ERP",
		TicketRef:     "INC-2026-441",
		GrantedAt:     "2026-05-10",
		Purpose:       "API de ventas y facturación",
		Notes:         "Rotar clave cada 90 días",
	})
	if err != nil {
		t.Fatalf("SavePrincipalCustody: %v", err)
	}
	if savedCustody.AssignedTo != "Equipo Facturación" || savedCustody.UpdatedAt == "" {
		t.Fatalf("unexpected saved custody: %+v", savedCustody)
	}

	// Fetch governance report.
	rep, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	if rep.Visibility.Level != "partial" || rep.Visibility.CanScanSessions {
		t.Fatalf("expected partial visibility with sessions disabled, got %+v", rep.Visibility)
	}
	if rep.Summary.DocumentedAccounts != 1 || rep.Summary.DisabledAccounts != 1 || rep.Summary.SystemPrincipals != 1 {
		t.Fatalf("unexpected summary counts: %+v", rep.Summary)
	}

	// Fetch detail for server login app_ventas -> must link across DB to dp-ventas, resolve SPs & EXECUTE AS.
	detail, err := h.svc.GetPrincipalAccessDetail(srv.ID, "p-login-ventas")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail: %v", err)
	}
	if detail.Account.AccessLevel != "write" {
		t.Fatalf("expected app_ventas access_level=write, got %q", detail.Account.AccessLevel)
	}
	if detail.Account.Custody == nil || detail.Account.Custody.AssignedTo != "Equipo Facturación" || detail.Account.Custody.TicketRef != "INC-2026-441" {
		t.Fatalf("expected custody attached to account, got %+v", detail.Account.Custody)
	}
	if detail.Account.ActiveSessionCount != 4 || len(detail.Sessions) != 1 {
		t.Fatalf("expected 4 active sessions, got count=%d sessions=%+v", detail.Account.ActiveSessionCount, detail.Sessions)
	}

	assocKinds := make(map[string]bool)
	for _, rt := range detail.Routines {
		assocKinds[rt.RoutineName+":"+rt.AssociationKind] = true
	}
	for _, want := range []string{"sp_CreateOrder:role_permission", "sp_DailySales:schema_permission", "sp_AuditSale:execute_as"} {
		if !assocKinds[want] {
			t.Fatalf("missing expected routine association %q in %+v", want, detail.Routines)
		}
	}

	// Fetch detail for role dp-role-exec -> must show dp-ventas as MemberPrincipals.
	roleDetail, err := h.svc.GetPrincipalAccessDetail(srv.ID, "dp-role-exec")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail role: %v", err)
	}
	if len(roleDetail.MemberPrincipals) != 1 || roleDetail.MemberPrincipals[0].Name != "app_ventas" {
		t.Fatalf("expected app_ventas in role members, got %+v", roleDetail.MemberPrincipals)
	}

	// Clearing custody with empty fields removes the stored annotation.
	cleared, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		DatabaseName:  "",
		PrincipalName: "app_ventas",
	})
	if err != nil {
		t.Fatalf("clear SavePrincipalCustody: %v", err)
	}
	if cleared.AssignedTo != "" {
		t.Fatalf("expected empty cleared custody, got %+v", cleared)
	}
	repAfterClear, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance after clear: %v", err)
	}
	if repAfterClear.Summary.DocumentedAccounts != 0 {
		t.Fatalf("expected 0 documented accounts after clear, got %+v", repAfterClear.Summary)
	}
}

func TestAccessGovernanceMSSQLSilentTruncationAndRestricted(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// Silent truncation: MSSQL scanned with only 1 non-system login (tejonmap_ro itself) and no audit issue.
	srv := storage.ServerRecord{
		ID:            "srv-silent",
		Name:          "SQL-Limited",
		Engine:        storage.EngineMSSQL,
		Host:          "10.0.0.30",
		Port:          1433,
		AuthMode:      storage.AuthSQL,
		Username:      "tejonmap_ro",
		LastScannedAt: "2026-12-09T10:00:00Z",
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "p-ro", ServerID: srv.ID, Name: "tejonmap_ro", PrincipalType: "SQL_LOGIN"},
			{ID: "p-sa", ServerID: srv.ID, Name: "sa", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true},
		},
	}); err != nil {
		t.Fatalf("SaveServerMetaSnapshot: %v", err)
	}

	rep, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance silent: %v", err)
	}
	if rep.Visibility.Level != "partial" {
		t.Fatalf("expected partial visibility on silent login truncation, got %+v", rep.Visibility)
	}
	foundTrunc := false
	for _, lim := range rep.Visibility.Limitations {
		if lim.Code == "MSSQL_SILENT_LOGIN_TRUNCATION" && lim.RemediationSQL != "" {
			foundTrunc = true
		}
	}
	if !foundTrunc {
		t.Fatalf("expected MSSQL_SILENT_LOGIN_TRUNCATION limitation, got %+v", rep.Visibility.Limitations)
	}

	// Restricted: scan_runs warning indicates server principals skipped.
	warnJSON, _ := json.Marshal([]string{"server principals skipped: permission denied"})
	if err := h.store.CreateScanRun(ctx, storage.ScanRun{
		ID:           "run-restricted",
		ServerID:     srv.ID,
		StartedAt:    "2026-12-09T11:00:00Z",
		FinishedAt:   "2026-12-09T11:01:00Z",
		Status:       "partial",
		WarningsJSON: string(warnJSON),
	}); err != nil {
		t.Fatalf("UpsertScanRun: %v", err)
	}
	repRestricted, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance restricted: %v", err)
	}
	if repRestricted.Visibility.Level != "restricted" || repRestricted.Visibility.CanScanPrincipals {
		t.Fatalf("expected restricted visibility when principals skipped, got %+v", repRestricted.Visibility)
	}
}

func TestAccessGovernanceFixedReadRoleCountsAsRead(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-roles", Name: "SQL-Roles", Engine: storage.EngineMSSQL, Host: "10.0.0.30", Port: 1433, AuthMode: storage.AuthSQL, Username: "tejonmap_ro", LastScannedAt: "2026-12-09T10:00:00Z"}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-r", ServerID: srv.ID, Name: "Ventas", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-r", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "dp-reader", ServerID: srv.ID, DatabaseID: "db-r", Name: "svc_reportes", PrincipalType: "SQL_USER"},
			{ID: "dp-datareader", ServerID: srv.ID, DatabaseID: "db-r", Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-reader", ServerID: srv.ID, DatabaseID: "db-r", MemberPrincipalID: "dp-reader", RolePrincipalID: "dp-datareader"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	detail, err := h.svc.GetPrincipalAccessDetail(srv.ID, "dp-reader")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail: %v", err)
	}
	if detail.Account.AccessLevel != "read" {
		t.Fatalf("member of db_datareader must be classified as read, got %q", detail.Account.AccessLevel)
	}
	if len(detail.DatabaseAccess) != 1 || detail.DatabaseAccess[0].AccessLevel != "read" {
		t.Fatalf("expected read access on Ventas, got %+v", detail.DatabaseAccess)
	}
}

func TestAccessGovernanceUnificationAndRoleSeparation(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// 1. MSSQL server with a server login linked to 2 DB users, an orphan DB-only user repeated in 2 DBs,
	//    and a custom DB role repeated in 2 DBs.
	srv := storage.ServerRecord{
		ID:            "srv-unify",
		Name:          "SQL-UNIFY",
		Engine:        storage.EngineMSSQL,
		Host:          "10.0.0.40",
		Port:          1433,
		AuthMode:      storage.AuthSQL,
		Username:      "tejonmap_ro",
		LastScannedAt: "2026-12-15T10:00:00Z",
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: srv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true},
			{ID: "db-2", ServerID: srv.ID, Name: "Reporting", State: "ONLINE", Accessible: true},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "p-login-ventas", ServerID: srv.ID, Name: "app_ventas", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2001"}`},
			{ID: "p-sa", ServerID: srv.ID, Name: "sa", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true, MetadataJSON: `{"sid":"0x01"}`},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Ventas", ObjectType: "table"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "dp-ventas-1", ServerID: srv.ID, DatabaseID: "db-1", Name: "app_ventas", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2001"}`},
			{ID: "dp-orphan-1", ServerID: srv.ID, DatabaseID: "db-1", Name: "svc_orphan", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x9991"}`},
			{ID: "dp-role-1", ServerID: srv.ID, DatabaseID: "db-1", Name: "rol_consulta", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-1", ServerID: srv.ID, DatabaseID: "db-1", MemberPrincipalID: "dp-orphan-1", RolePrincipalID: "dp-role-1"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-o1", ServerID: srv.ID, DatabaseID: "db-1", PrincipalID: "dp-orphan-1", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Ventas", PermissionName: "SELECT", State: "GRANT"},
			{ID: "perm-r1", ServerID: srv.ID, DatabaseID: "db-1", PrincipalID: "dp-role-1", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Ventas", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-2", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-2", DatabaseID: "db-2", SchemaName: "dbo", Name: "Resumen", ObjectType: "table"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "dp-ventas-2", ServerID: srv.ID, DatabaseID: "db-2", Name: "app_ventas", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2001"}`},
			{ID: "dp-orphan-2", ServerID: srv.ID, DatabaseID: "db-2", Name: "svc_orphan", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x9991"}`},
			{ID: "dp-role-2", ServerID: srv.ID, DatabaseID: "db-2", Name: "rol_consulta", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-2", ServerID: srv.ID, DatabaseID: "db-2", MemberPrincipalID: "dp-ventas-2", RolePrincipalID: "dp-role-2"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-o2", ServerID: srv.ID, DatabaseID: "db-2", PrincipalID: "dp-orphan-2", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Resumen", PermissionName: "INSERT", State: "GRANT"},
			{ID: "perm-r2", ServerID: srv.ID, DatabaseID: "db-2", PrincipalID: "dp-role-2", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Resumen", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-2: %v", err)
	}

	// Save custody ONLY on the DB-level user CoreERP/app_ventas -> must still be visible on parent server login.
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		DatabaseName:  "CoreERP",
		PrincipalName: "app_ventas",
		AssignedTo:    "Equipo Comercial",
	}); err != nil {
		t.Fatalf("SavePrincipalCustody DB user: %v", err)
	}
	// Save unified server-scoped custody for orphan user svc_orphan.
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		DatabaseName:  "",
		PrincipalName: "svc_orphan",
		AssignedTo:    "Integrador Legacy",
	}); err != nil {
		t.Fatalf("SavePrincipalCustody orphan: %v", err)
	}

	rep, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	if rep.Summary.DuplicateRows != 2 {
		t.Fatalf("expected DuplicateRows=2 (dp-ventas-1 & dp-ventas-2), got %+v", rep.Summary)
	}
	if rep.Summary.TotalRoles != 2 {
		t.Fatalf("expected TotalRoles=2 (dp-role-1 & dp-role-2), got %+v", rep.Summary)
	}
	if rep.Summary.TotalAccounts != 3 {
		t.Fatalf("expected TotalAccounts=3 (p-login-ventas, dp-orphan-1, dp-orphan-2), got %+v", rep.Summary)
	}

	byID := make(map[string]AccessAccountSummary, len(rep.Accounts))
	for _, a := range rep.Accounts {
		byID[a.Principal.ID] = a
	}
	loginAcc := byID["p-login-ventas"]
	if loginAcc.LinkedDBUserCount != 2 || loginAcc.IsRole {
		t.Fatalf("expected p-login-ventas LinkedDBUserCount=2 IsRole=false, got %+v", loginAcc)
	}
	if loginAcc.Custody == nil || loginAcc.Custody.AssignedTo != "Equipo Comercial" {
		t.Fatalf("expected server login to inherit DB user custody fallback, got %+v", loginAcc.Custody)
	}
	if byID["dp-ventas-1"].LinkedLoginID != "p-login-ventas" || byID["dp-ventas-2"].LinkedLoginID != "p-login-ventas" {
		t.Fatalf("expected linked_login_id=p-login-ventas on DB users, got %+v / %+v", byID["dp-ventas-1"], byID["dp-ventas-2"])
	}
	if !byID["dp-role-1"].IsRole || byID["dp-role-1"].MemberCount != 1 {
		t.Fatalf("expected dp-role-1 IsRole=true MemberCount=1, got %+v", byID["dp-role-1"])
	}

	// Consolidated detail for orphan DB-only user across both DBs.
	orphanDetail, err := h.svc.GetConsolidatedPrincipalAccessDetail(srv.ID, []string{"dp-orphan-1", "dp-orphan-2"})
	if err != nil {
		t.Fatalf("GetConsolidatedPrincipalAccessDetail orphan: %v", err)
	}
	if len(orphanDetail.DatabaseAccess) != 2 {
		t.Fatalf("expected 2 DBs in consolidated orphan detail, got %+v", orphanDetail.DatabaseAccess)
	}
	if orphanDetail.Account.AccessLevel != "write" {
		t.Fatalf("expected write level on consolidated orphan detail, got %q", orphanDetail.Account.AccessLevel)
	}
	if orphanDetail.Account.Custody == nil || orphanDetail.Account.Custody.AssignedTo != "Integrador Legacy" {
		t.Fatalf("expected unified custody on consolidated orphan detail, got %+v", orphanDetail.Account.Custody)
	}

	// Consolidated detail for same-name DB role across both DBs -> aggregates both DBs and both members.
	roleDetail, err := h.svc.GetConsolidatedPrincipalAccessDetail(srv.ID, []string{"dp-role-1", "dp-role-2"})
	if err != nil {
		t.Fatalf("GetConsolidatedPrincipalAccessDetail role: %v", err)
	}
	if len(roleDetail.DatabaseAccess) != 2 || len(roleDetail.MemberPrincipals) != 2 || roleDetail.Account.MemberCount != 2 {
		t.Fatalf("expected 2 DBs and 2 members on consolidated role detail, got dbs=%d members=%d count=%d",
			len(roleDetail.DatabaseAccess), len(roleDetail.MemberPrincipals), roleDetail.Account.MemberCount)
	}

	// 2. PostgreSQL LOGIN_ROLE must be classified as an account (IsRole=false), GROUP_ROLE as a role (IsRole=true).
	pgSrv := storage.ServerRecord{
		ID:            "srv-pg-roles",
		Name:          "PG-PROD",
		Engine:        storage.EnginePostgres,
		Host:          "10.0.0.50",
		Port:          5432,
		AuthMode:      storage.AuthSQL,
		Username:      "tejonmap_ro",
		LastScannedAt: "2026-12-15T10:00:00Z",
	}
	if err := h.store.UpsertServer(ctx, pgSrv); err != nil {
		t.Fatalf("UpsertServer pg: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, pgSrv.ID, storage.ServerMetaSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "pg-login", ServerID: pgSrv.ID, Name: "app_user", PrincipalType: "LOGIN_ROLE"},
			{ID: "pg-group", ServerID: pgSrv.ID, Name: "analytics_ro", PrincipalType: "GROUP_ROLE"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta pg: %v", err)
	}
	pgRep, err := h.svc.GetServerAccessGovernance(pgSrv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance pg: %v", err)
	}
	if pgRep.Summary.TotalAccounts != 1 || pgRep.Summary.TotalRoles != 1 {
		t.Fatalf("expected PG TotalAccounts=1 TotalRoles=1, got %+v", pgRep.Summary)
	}
	for _, a := range pgRep.Accounts {
		if a.Principal.ID == "pg-login" && a.IsRole {
			t.Fatalf("expected PG LOGIN_ROLE to have IsRole=false")
		}
		if a.Principal.ID == "pg-group" && !a.IsRole {
			t.Fatalf("expected PG GROUP_ROLE to have IsRole=true")
		}
	}
}

func TestAccessGovernanceCacheReuseInvalidationAndScale(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{
		ID:            "srv-scale",
		Name:          "SQL-SCALE-20DB",
		Engine:        storage.EngineMSSQL,
		Host:          "10.0.0.99",
		Port:          1433,
		AuthMode:      storage.AuthSQL,
		Username:      "tejonmap_ro",
		LastScannedAt: "2026-12-15T12:00:00Z",
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	const dbCount = 20
	dbs := make([]storage.DatabaseRecord, 0, dbCount)
	serverPrincipals := make([]storage.PrincipalRecord, 0, 12)
	for i := 0; i < 10; i++ {
		serverPrincipals = append(serverPrincipals, storage.PrincipalRecord{
			ID:            "srv-login-" + string(rune('a'+i)),
			ServerID:      srv.ID,
			Name:          "svc_app_" + string(rune('a'+i)),
			PrincipalType: "SQL_LOGIN",
			MetadataJSON:  `{"sid":"0x30` + string(rune('0'+i)) + `"}`,
		})
	}
	for d := 0; d < dbCount; d++ {
		dbID := "db-scale-" + string(rune('a'+d))
		dbs = append(dbs, storage.DatabaseRecord{
			ID:         dbID,
			ServerID:   srv.ID,
			Name:       "ScaleDB_" + string(rune('A'+d)),
			State:      "ONLINE",
			Accessible: true,
		})
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases:  dbs,
		Principals: serverPrincipals,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	for d, db := range dbs {
		objs := make([]storage.DBObjectRecord, 0, 10)
		rts := make([]storage.RoutineRecord, 0, 10)
		dbPrins := make([]storage.PrincipalRecord, 0, 10)
		perms := make([]storage.PermissionRecord, 0, 10)
		for i := 0; i < 10; i++ {
			objs = append(objs, storage.DBObjectRecord{
				ID:         db.ID + "-obj-" + string(rune('0'+i)),
				DatabaseID: db.ID,
				SchemaName: "dbo",
				Name:       "Table_" + string(rune('0'+i)),
				ObjectType: "table",
			})
			def := "CREATE PROCEDURE dbo.sp_Run AS BEGIN SELECT 1 END"
			if d == 0 && i == 0 {
				def = "CREATE PROCEDURE dbo.sp_Run WITH EXECUTE AS 'svc_app_a' AS BEGIN SELECT 1 END"
			}
			rts = append(rts, storage.RoutineRecord{
				ID:          db.ID + "-rt-" + string(rune('0'+i)),
				DatabaseID:  db.ID,
				SchemaName:  "dbo",
				Name:        "sp_Run_" + string(rune('0'+i)),
				RoutineType: "PROCEDURE",
				Definition:  def,
			})
			userID := db.ID + "-u-" + string(rune('a'+i))
			dbPrins = append(dbPrins, storage.PrincipalRecord{
				ID:            userID,
				ServerID:      srv.ID,
				DatabaseID:    db.ID,
				Name:          "svc_app_" + string(rune('a'+i)),
				PrincipalType: "SQL_USER",
				MetadataJSON:  `{"sid":"0x30` + string(rune('0'+i)) + `"}`,
			})
			perms = append(perms, storage.PermissionRecord{
				ID:             db.ID + "-perm-" + string(rune('0'+i)),
				ServerID:       srv.ID,
				DatabaseID:     db.ID,
				PrincipalID:    userID,
				ScopeType:      "OBJECT_OR_COLUMN",
				ObjectName:     "dbo.Table_" + string(rune('0'+i)),
				PermissionName: "SELECT",
				State:          "GRANT",
			})
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
			Objects:     objs,
			Routines:    rts,
			Principals:  dbPrins,
			Permissions: perms,
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot(%s): %v", db.ID, err)
		}
	}

	// 1) Initial report builds cache without decrypting routine definitions (executeAsLoaded == false).
	rep, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	if rep.Summary.TotalAccounts != 10 || rep.Summary.DuplicateRows != 200 {
		t.Fatalf("unexpected scale summary: %+v", rep.Summary)
	}
	h.svc.accessMu.Lock()
	cachedEntry := h.svc.accessCache[srv.ID]
	h.svc.accessMu.Unlock()
	if cachedEntry == nil || cachedEntry.ac == nil {
		t.Fatal("expected accessCache populated after GetServerAccessGovernance")
	}
	if cachedEntry.ac.executeAsLoaded {
		t.Fatal("expected executeAsLoaded == false before first detail call")
	}
	firstAC := cachedEntry.ac

	// 2) First detail call lazily builds executeAs index once and reuses the same cached context.
	detA, err := h.svc.GetPrincipalAccessDetail(srv.ID, "srv-login-a")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail a: %v", err)
	}
	if len(detA.DatabaseAccess) != dbCount {
		t.Fatalf("expected %d databases for svc_app_a, got %d", dbCount, len(detA.DatabaseAccess))
	}
	foundExecAs := false
	for _, rt := range detA.Routines {
		if rt.AssociationKind == "execute_as" && rt.RoutineName == "sp_Run_0" {
			foundExecAs = true
		}
	}
	if !foundExecAs {
		t.Fatalf("expected execute_as hit on sp_Run_0, got %+v", detA.Routines)
	}
	if !firstAC.executeAsLoaded {
		t.Fatal("expected executeAsLoaded == true after first detail call")
	}

	// 3) Second detail call reuses exact same *accessCatalogContext pointer (0 DB reloads, 0 SP decryptions).
	if _, err := h.svc.GetPrincipalAccessDetail(srv.ID, "srv-login-b"); err != nil {
		t.Fatalf("GetPrincipalAccessDetail b: %v", err)
	}
	h.svc.accessMu.Lock()
	reusedAC := h.svc.accessCache[srv.ID].ac
	h.svc.accessMu.Unlock()
	if reusedAC != firstAC {
		t.Fatal("expected second detail call to reuse cached accessCatalogContext")
	}

	// 4) SavePrincipalCustody invalidates cache and immediately reflects new custody.
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
		ServerID:      srv.ID,
		PrincipalName: "svc_app_a",
		AssignedTo:    "Equipo Plataforma",
	}); err != nil {
		t.Fatalf("SavePrincipalCustody: %v", err)
	}
	detAfterCustody, err := h.svc.GetPrincipalAccessDetail(srv.ID, "srv-login-a")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail after custody: %v", err)
	}
	if detAfterCustody.Account.Custody == nil || detAfterCustody.Account.Custody.AssignedTo != "Equipo Plataforma" {
		t.Fatalf("expected updated custody after invalidation, got %+v", detAfterCustody.Account.Custody)
	}

	// 5) Direct store scan-run write invalidates via fingerprint.
	if err := h.store.CreateScanRun(ctx, storage.ScanRun{
		ID:         "run-scale-new",
		ServerID:   srv.ID,
		StartedAt:  "2026-12-15T13:00:00Z",
		FinishedAt: "2026-12-15T13:01:00Z",
		Status:     "completed",
	}); err != nil {
		t.Fatalf("CreateScanRun: %v", err)
	}
	h.svc.accessMu.Lock()
	beforeRunAC := h.svc.accessCache[srv.ID].ac
	h.svc.accessMu.Unlock()
	if _, err := h.svc.GetServerAccessGovernance(srv.ID); err != nil {
		t.Fatalf("GetServerAccessGovernance after scan run: %v", err)
	}
	h.svc.accessMu.Lock()
	afterRunAC := h.svc.accessCache[srv.ID].ac
	h.svc.accessMu.Unlock()
	if afterRunAC == beforeRunAC {
		t.Fatal("expected new accessCatalogContext after scan_run fingerprint changed")
	}

	// 6) LockVault clears accessCache immediately.
	if err := h.svc.SetMasterPassphrase("test-passphrase-123"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	h.svc.accessMu.Lock()
	afterLock := h.svc.accessCache
	h.svc.accessMu.Unlock()
	if afterLock != nil {
		t.Fatalf("expected accessCache == nil after LockVault, got %+v", afterLock)
	}
}
