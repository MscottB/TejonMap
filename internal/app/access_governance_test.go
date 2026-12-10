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
			{ID: "p-login-ventas", ServerID: srv.ID, Name: "app_ventas", PrincipalType: "SQL_LOGIN"},
			{ID: "p-login-bi", ServerID: srv.ID, Name: "svc_bi_ro", PrincipalType: "SQL_LOGIN"},
			{ID: "p-login-old", ServerID: srv.ID, Name: "old_vendor", PrincipalType: "SQL_LOGIN", IsDisabled: true},
			{ID: "p-sa", ServerID: srv.ID, Name: "sa", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true},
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
			{ID: "dp-ventas", ServerID: srv.ID, DatabaseID: "db-erp", Name: "app_ventas", PrincipalType: "SQL_USER"},
			{ID: "dp-role-exec", ServerID: srv.ID, DatabaseID: "db-erp", Name: "rol_ventas_exec", PrincipalType: "DATABASE_ROLE"},
			{ID: "dp-bi", ServerID: srv.ID, DatabaseID: "db-erp", Name: "svc_bi_ro", PrincipalType: "SQL_USER"},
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
