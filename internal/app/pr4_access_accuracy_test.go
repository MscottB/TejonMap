package app

import (
	"context"
	"testing"

	"tejonmap/internal/storage"
)

func TestPR4AccessAccuracyN1N9D17D18D19D20B17(t *testing.T) {
	ctx := context.Background()

	t.Run("N1_SIDLinking_DifferentNames_Orphans_WithoutLogin_And_LegacyNoSID", func(t *testing.T) {
		h := newTestHarness(t)
		srv := storage.ServerRecord{
			ID: "srv-n1", Name: "SQL-N1", Engine: storage.EngineMSSQL,
			Host: "10.0.0.1", Port: 1433, AuthMode: storage.AuthSQL, Username: "ro",
		}
		if err := h.store.UpsertServer(ctx, srv); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: srv.ID, Name: "AppDB", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				{ID: "l-ana", ServerID: srv.ID, Name: "Ana", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0xAA"}`},
				{ID: "l-real", ServerID: srv.ID, Name: `CORP\svc_erp`, PrincipalType: "WINDOWS_LOGIN", MetadataJSON: `{"sid":"0xCC"}`},
				{ID: "l-legacy-ok", ServerID: srv.ID, Name: "legacy_ok", PrincipalType: "SQL_LOGIN"},
				{ID: "l-legacy-bad", ServerID: srv.ID, Name: "legacy_bad", PrincipalType: "SQL_LOGIN"},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
			Objects: []storage.DBObjectRecord{{ID: "o-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Personas", ObjectType: "table"}},
			Principals: []storage.PrincipalRecord{
				// Same name as SQL_LOGIN Ana, but WINDOWS_USER with different SID -> MUST NOT link!
				{ID: "u-ana-win", ServerID: srv.ID, DatabaseID: "db-1", Name: "ana", PrincipalType: "WINDOWS_USER", MetadataJSON: `{"sid":"0xBB"}`},
				// WITHOUT LOGIN user with same name -> {"sid":""} -> MUST NOT link!
				{ID: "u-ana-nologin", ServerID: srv.ID, DatabaseID: "db-1", Name: "Ana", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":""}`},
				// Different name "erp_app" mapped to CORP\svc_erp by matching SID 0xCC -> MUST link!
				{ID: "u-alias", ServerID: srv.ID, DatabaseID: "db-1", Name: "erp_app", PrincipalType: "WINDOWS_USER", MetadataJSON: `{"sid":"0xCC"}`},
				// Legacy scan without SID, compatible type -> NOT hidden, marked PossibleLogin!
				{ID: "u-legacy-ok", ServerID: srv.ID, DatabaseID: "db-1", Name: "legacy_ok", PrincipalType: "SQL_USER"},
				// Legacy scan without SID, incompatible type (SQL_LOGIN vs WINDOWS_USER) -> NOT linked and NOT possible!
				{ID: "u-legacy-bad", ServerID: srv.ID, DatabaseID: "db-1", Name: "legacy_bad", PrincipalType: "WINDOWS_USER"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "p-col-deny", ServerID: srv.ID, DatabaseID: "db-1", PrincipalID: "u-alias", ScopeType: "COLUMN", ObjectName: "dbo.Personas.rut", PermissionName: "SELECT", State: "DENY"},
			},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		rep, err := h.svc.GetServerAccessGovernance(srv.ID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance: %v", err)
		}
		byID := map[string]AccessAccountSummary{}
		for _, a := range rep.Accounts {
			byID[a.Principal.ID] = a
		}
		if byID["u-ana-win"].LinkedLoginID != "" || byID["u-ana-win"].PossibleLoginID != "" {
			t.Fatalf("expected WINDOWS_USER ana with different SID unlinked, got %+v", byID["u-ana-win"])
		}
		if byID["u-ana-nologin"].LinkedLoginID != "" || byID["u-ana-nologin"].PossibleLoginID != "" {
			t.Fatalf("expected WITHOUT LOGIN user unlinked, got %+v", byID["u-ana-nologin"])
		}
		if byID["u-alias"].LinkedLoginID != "l-real" {
			t.Fatalf("expected different-name DB user erp_app linked by SID to l-real, got %+v", byID["u-alias"])
		}
		if byID["l-real"].LinkedDBUserCount != 1 || byID["l-real"].AccessLevel != "deny_only" {
			t.Fatalf("expected l-real to aggregate u-alias (count=1, deny_only), got %+v", byID["l-real"])
		}
		if byID["u-legacy-ok"].LinkedLoginID != "" || byID["u-legacy-ok"].PossibleLoginID != "l-legacy-ok" || byID["u-legacy-ok"].PossibleLoginName != "legacy_ok" {
			t.Fatalf("expected legacy compatible user visible with PossibleLogin, got %+v", byID["u-legacy-ok"])
		}
		if byID["u-legacy-bad"].LinkedLoginID != "" || byID["u-legacy-bad"].PossibleLoginID != "" {
			t.Fatalf("expected legacy incompatible user neither linked nor possible, got %+v", byID["u-legacy-bad"])
		}

		// D17: QueryTargetAccess on dbo.Personas must surface COLUMN permission dbo.Personas.rut and link to l-real by SID!
		ta, err := h.svc.QueryTargetAccess(srv.ID, "AppDB", "dbo.Personas")
		if err != nil {
			t.Fatalf("QueryTargetAccess: %v", err)
		}
		sawAlias, sawLogin := false, false
		for _, e := range ta.Entries {
			if e.Permission.ScopeType == "COLUMN" && e.Permission.ObjectName == "dbo.Personas.rut" && e.Permission.State == "DENY" {
				if e.Principal.ID == "u-alias" {
					sawAlias = true
				}
				if e.Principal.ID == "l-real" && e.LinkedByName {
					sawLogin = true
				}
			}
		}
		if !sawAlias || !sawLogin {
			t.Fatalf("expected COLUMN DENY for u-alias and SID-linked l-real, got %+v", ta.Entries)
		}
	})

	t.Run("N9_InheritedCustodySourceClear_And_NoRoleInheritance", func(t *testing.T) {
		h := newTestHarness(t)
		srv := storage.ServerRecord{
			ID: "srv-n9", Name: "SQL-N9", Engine: storage.EngineMSSQL,
			Host: "10.0.0.2", Port: 1433, AuthMode: storage.AuthSQL, Username: "ro",
		}
		if err := h.store.UpsertServer(ctx, srv); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: srv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				{ID: "l-app", ServerID: srv.ID, Name: "app_user", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x11"}`},
				{ID: "sr-ops", ServerID: srv.ID, Name: "ops_role", PrincipalType: "SERVER_ROLE"},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
			Principals: []storage.PrincipalRecord{
				{ID: "u-app", ServerID: srv.ID, DatabaseID: "db-1", Name: "app_user", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x11"}`},
				{ID: "dr-ops", ServerID: srv.ID, DatabaseID: "db-1", Name: "ops_role", PrincipalType: "DATABASE_ROLE"},
			},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}
		// Save custody on DB user CoreERP/app_user and on server role _server/ops_role.
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID: srv.ID, DatabaseName: "CoreERP", PrincipalName: "app_user", AssignedTo: "Team A",
		}); err != nil {
			t.Fatalf("SavePrincipalCustody DB user: %v", err)
		}
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID: srv.ID, DatabaseName: "", PrincipalName: "ops_role", AssignedTo: "Server Ops",
		}); err != nil {
			t.Fatalf("SavePrincipalCustody server role: %v", err)
		}

		detLogin, err := h.svc.GetPrincipalAccessDetail(srv.ID, "l-app")
		if err != nil {
			t.Fatalf("GetPrincipalAccessDetail login: %v", err)
		}
		if !detLogin.Account.CustodyInherited || detLogin.Account.CustodySourceDatabase != "CoreERP" || detLogin.Account.CustodySourceKey == "" {
			t.Fatalf("expected inherited custody metadata on login, got %+v", detLogin.Account)
		}
		// DB role MUST NOT inherit custody from same-name server role!
		detDBRole, err := h.svc.GetPrincipalAccessDetail(srv.ID, "dr-ops")
		if err != nil {
			t.Fatalf("GetPrincipalAccessDetail db role: %v", err)
		}
		if detDBRole.Account.Custody != nil {
			t.Fatalf("DB role must NOT inherit server role custody, got %+v", detDBRole.Account.Custody)
		}

		// Clear login custody passing confirmed ClearSourceKey -> must not resurrect on reload!
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID: srv.ID, DatabaseName: "", PrincipalName: "app_user",
			ClearSourceKey: detLogin.Account.CustodySourceKey,
		}); err != nil {
			t.Fatalf("clear custody: %v", err)
		}
		detAfter, err := h.svc.GetPrincipalAccessDetail(srv.ID, "l-app")
		if err != nil {
			t.Fatalf("GetPrincipalAccessDetail after clear: %v", err)
		}
		if detAfter.Account.Custody != nil {
			t.Fatalf("expected custody permanently cleared, got %+v", detAfter.Account.Custody)
		}
	})

	t.Run("D19_Postgres_NOINHERIT_And_PG16_InheritFalse_And_SuperuserNonInheritance", func(t *testing.T) {
		h := newTestHarness(t)
		srv := storage.ServerRecord{
			ID: "srv-pg", Name: "PG-16", Engine: storage.EnginePostgres,
			Host: "10.0.0.3", Port: 5432, AuthMode: storage.AuthSQL, Username: "ro",
		}
		if err := h.store.UpsertServer(ctx, srv); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-pg", ServerID: srv.ID, Name: "app", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				{ID: "sr-reader", ServerID: srv.ID, Name: "data_reader", PrincipalType: "GROUP_ROLE", MetadataJSON: `{"inherit":true}`},
				{ID: "sr-super", ServerID: srv.ID, Name: "super_grp", PrincipalType: "GROUP_ROLE", IsSuperuserOrSysadmin: true, MetadataJSON: `{"inherit":true}`},
				{ID: "sr-noinh", ServerID: srv.ID, Name: "noinh_user", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":false}`},
				{ID: "sr-pg16", ServerID: srv.ID, Name: "pg16_user", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
				{ID: "sr-inh", ServerID: srv.ID, Name: "inh_user", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			},
			Memberships: []storage.MembershipRecord{
				// NOINHERIT user -> no metadata_json -> falls back to member rolinherit=false
				{ID: "m-1", ServerID: srv.ID, MemberPrincipalID: "sr-noinh", RolePrincipalID: "sr-reader"},
				// PG 16+ user with inherit=false on edge despite rolinherit=true
				{ID: "m-2", ServerID: srv.ID, MemberPrincipalID: "sr-pg16", RolePrincipalID: "sr-reader", MetadataJSON: `{"inherit":false,"set":true,"admin":true}`},
				// Inheriting user in super_grp -> PG SUPERUSER is never inherited!
				{ID: "m-3", ServerID: srv.ID, MemberPrincipalID: "sr-inh", RolePrincipalID: "sr-super", MetadataJSON: `{"inherit":true,"set":true,"admin":false}`},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-pg", storage.DatabaseSnapshot{
			Objects: []storage.DBObjectRecord{{ID: "o-pg", DatabaseID: "db-pg", SchemaName: "app_sch", Name: "items", ObjectType: "table"}},
			Principals: []storage.PrincipalRecord{
				{ID: "dr-reader", ServerID: srv.ID, DatabaseID: "db-pg", Name: "data_reader", PrincipalType: "GROUP_ROLE"},
				{ID: "dr-pg16", ServerID: srv.ID, DatabaseID: "db-pg", Name: "pg16_user", PrincipalType: "LOGIN_ROLE"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "p-tbl", ServerID: srv.ID, DatabaseID: "db-pg", PrincipalID: "dr-reader", ScopeType: "TABLE", ObjectName: "app_sch.items", PermissionName: "SELECT", State: "GRANT"},
				{ID: "p-sch", ServerID: srv.ID, DatabaseID: "db-pg", PrincipalID: "dr-pg16", ScopeType: "SCHEMA", ObjectName: "app_sch", PermissionName: "USAGE", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		rep, err := h.svc.GetServerAccessGovernance(srv.ID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance: %v", err)
		}
		byID := map[string]AccessAccountSummary{}
		for _, a := range rep.Accounts {
			byID[a.Principal.ID] = a
		}
		if byID["sr-noinh"].AccessLevel != "none" || len(byID["sr-noinh"].InheritedRoles) != 0 {
			t.Fatalf("NOINHERIT role must not inherit data_reader, got %+v", byID["sr-noinh"])
		}
		// pg16_user has only USAGE on schema (basic operational -> "none") and inherit=false on data_reader!
		if byID["sr-pg16"].AccessLevel != "none" || len(byID["sr-pg16"].InheritedRoles) != 0 {
			t.Fatalf("PG 16 inherit=false edge must not inherit data_reader (and USAGE is basic), got %+v", byID["sr-pg16"])
		}
		if byID["sr-inh"].AccessLevel == "admin" {
			t.Fatalf("PG SUPERUSER must NOT be inherited via role membership, got %+v", byID["sr-inh"])
		}
		// QueryTargetAccess on app_sch.items must NOT list sr-noinh or sr-pg16!
		ta, err := h.svc.QueryTargetAccess(srv.ID, "app", "app_sch.items")
		if err != nil {
			t.Fatalf("QueryTargetAccess: %v", err)
		}
		for _, e := range ta.Entries {
			if e.Principal.ID == "sr-noinh" || e.Principal.ID == "sr-pg16" {
				t.Fatalf("non-inheriting PG role %q should not appear in QueryTargetAccess: %+v", e.Principal.Name, e)
			}
		}
	})

	t.Run("D18_D20_B17_MySQL_FileShutdownAdmin_NoCascadeWipe_MidScanNoCache", func(t *testing.T) {
		h := newTestHarness(t)
		srv := storage.ServerRecord{
			ID: "srv-my", Name: "MYSQL-8", Engine: storage.EngineMySQL,
			Host: "10.0.0.4", Port: 3306, AuthMode: storage.AuthSQL, Username: "ro",
		}
		if err := h.store.UpsertServer(ctx, srv); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-my", ServerID: srv.ID, Name: "shop", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				{ID: "p-file", ServerID: srv.ID, Name: "file_only@%", PrincipalType: "MYSQL_USER"},
				{ID: "p-shut", ServerID: srv.ID, Name: "shut_only@%", PrincipalType: "MYSQL_USER"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "pm-1", ServerID: srv.ID, PrincipalID: "p-file", ScopeType: "SERVER", ObjectName: "*", PermissionName: "FILE", State: "GRANT"},
				{ID: "pm-2", ServerID: srv.ID, PrincipalID: "p-shut", ScopeType: "SERVER", ObjectName: "*", PermissionName: "SHUTDOWN", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-my", storage.DatabaseSnapshot{
			Permissions: []storage.PermissionRecord{
				{ID: "pm-db-1", ServerID: srv.ID, DatabaseID: "db-my", PrincipalID: "p-file", ScopeType: "TABLE", ObjectName: "orders", PermissionName: "SELECT", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		// B17: Second ReplaceServerMeta must NOT cascade-wipe DB-level permissions attached to server principals!
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-my", ServerID: srv.ID, Name: "shop", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				{ID: "p-file", ServerID: srv.ID, Name: "file_only@%", PrincipalType: "MYSQL_USER"},
				{ID: "p-shut", ServerID: srv.ID, Name: "shut_only@%", PrincipalType: "MYSQL_USER"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "pm-1", ServerID: srv.ID, PrincipalID: "p-file", ScopeType: "SERVER", ObjectName: "*", PermissionName: "FILE", State: "GRANT"},
				{ID: "pm-2", ServerID: srv.ID, PrincipalID: "p-shut", ScopeType: "SERVER", ObjectName: "*", PermissionName: "SHUTDOWN", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta #2: %v", err)
		}
		perms, err := h.store.ListPermissions(ctx, srv.ID)
		if err != nil {
			t.Fatalf("ListPermissions: %v", err)
		}
		foundDBPerm := false
		for _, p := range perms {
			if p.ID == "pm-db-1" {
				foundDBPerm = true
			}
		}
		if !foundDBPerm {
			t.Fatalf("B17 regression: ReplaceServerMeta cascade-wiped MySQL DB permission pm-db-1!")
		}

		// B17: Fallback-only scan when accounts already exist must preserve saved accounts!
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
			Databases:              []storage.DatabaseRecord{{ID: "db-my", ServerID: srv.ID, Name: "shop", State: "ONLINE", Accessible: true}},
			Principals:             []storage.PrincipalRecord{{ID: "p-self", ServerID: srv.ID, Name: "ro@%", PrincipalType: "MYSQL_USER"}},
			PrincipalsFallbackOnly: true,
		}); err != nil {
			t.Fatalf("ReplaceServerMeta fallback: %v", err)
		}
		prins, err := h.store.ListPrincipals(ctx, srv.ID)
		if err != nil || len(prins) != 2 {
			t.Fatalf("expected saved 2 principals preserved on fallback-only scan, got %d (%v)", len(prins), err)
		}

		// D18: FILE-only and SHUTDOWN-only accounts must be classified as admin (not "none").
		rep, err := h.svc.GetServerAccessGovernance(srv.ID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance: %v", err)
		}
		for _, a := range rep.Accounts {
			if (a.Principal.ID == "p-file" || a.Principal.ID == "p-shut") && a.AccessLevel != "admin" {
				t.Fatalf("expected %s to have access_level=admin, got %q", a.Principal.Name, a.AccessLevel)
			}
		}

		// D20: While a scan is running, getAccessCatalogContext must NOT cache stale per-DB state!
		if err := h.store.CreateScanRun(ctx, storage.ScanRun{
			ID: "run-active", ServerID: srv.ID, StartedAt: "2026-12-16T10:00:00Z", Status: "running",
		}); err != nil {
			t.Fatalf("CreateScanRun: %v", err)
		}
		if _, err := h.svc.GetServerAccessGovernance(srv.ID); err != nil {
			t.Fatalf("GetServerAccessGovernance during scan: %v", err)
		}
		// Now mutate DB permissions mid-scan (simulating DB #2 finishing) -> refresh MUST see it immediately!
		if err := h.store.ReplaceDatabaseSecurity(ctx, srv.ID, "db-my", nil, nil, []storage.PermissionRecord{
			{ID: "pm-db-new", ServerID: srv.ID, DatabaseID: "db-my", PrincipalID: "p-shut", ScopeType: "TABLE", ObjectName: "orders", PermissionName: "SELECT", State: "GRANT"},
		}, false, false); err != nil {
			t.Fatalf("ReplaceDatabaseSecurity: %v", err)
		}
		repMid, err := h.svc.GetServerAccessGovernance(srv.ID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance mid-scan refresh: %v", err)
		}
		foundNewPerm := false
		for _, a := range repMid.Accounts {
			if a.Principal.ID == "p-shut" && a.PermissionCount >= 2 {
				foundNewPerm = true
			}
		}
		if !foundNewPerm {
			t.Fatalf("D20 regression: mid-scan refresh returned cached stale data instead of seeing new DB permission!")
		}
	})
}
