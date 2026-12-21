package app

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func seedPR4Server(t *testing.T, h *testHarness, srv storage.ServerRecord, dbs []storage.DatabaseRecord, srvPrins []storage.PrincipalRecord, srvMems []storage.MembershipRecord, srvPerms []storage.PermissionRecord, sessions []storage.SessionSnapshotRecord) {
	t.Helper()
	ctx := context.Background()
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer %s: %v", srv.ID, err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases:   dbs,
		Principals:  srvPrins,
		Memberships: srvMems,
		Permissions: srvPerms,
		Sessions:    sessions,
		ScannedAt:   srv.LastScannedAt,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta %s: %v", srv.ID, err)
	}
}

func dbAccessLevel(t *testing.T, det PrincipalAccessDetail, dbName string) (PrincipalDatabaseAccess, bool) {
	t.Helper()
	for _, da := range det.DatabaseAccess {
		if da.DatabaseName == dbName {
			return da, true
		}
	}
	return PrincipalDatabaseAccess{}, false
}

func TestF21DBOwnerDoesNotMarkOtherDBsAdmin(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-f21", Name: "SQL-F21", Engine: storage.EngineMSSQL, Host: "10.0.0.21", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	dbs := []storage.DatabaseRecord{
		{ID: "d1", ServerID: srv.ID, Name: "D1", State: "ONLINE", Accessible: true},
		{ID: "d2", ServerID: srv.ID, Name: "D2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, srv, dbs, []storage.PrincipalRecord{
		{ID: "l-owner", ServerID: srv.ID, Name: "owner_d1", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x0121"}`},
	}, nil, nil, nil)

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "d1", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "d1-u", ServerID: srv.ID, DatabaseID: "d1", Name: "owner_d1", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0121"}`},
			{ID: "d1-owner", ServerID: srv.ID, DatabaseID: "d1", Name: "db_owner", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-d1-own", ServerID: srv.ID, DatabaseID: "d1", MemberPrincipalID: "d1-u", RolePrincipalID: "d1-owner"},
		},
	}); err != nil {
		t.Fatalf("snap d1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "d2", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "d2-u", ServerID: srv.ID, DatabaseID: "d2", Name: "owner_d1", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0121"}`},
			{ID: "d2-rdr", ServerID: srv.ID, DatabaseID: "d2", Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-d2-rdr", ServerID: srv.ID, DatabaseID: "d2", MemberPrincipalID: "d2-u", RolePrincipalID: "d2-rdr"},
		},
	}); err != nil {
		t.Fatalf("snap d2: %v", err)
	}

	det, err := h.svc.GetPrincipalAccessDetail(srv.ID, "l-owner")
	if err != nil {
		t.Fatalf("GetPrincipalAccessDetail: %v", err)
	}
	if det.Account.AccessLevel != "admin" {
		t.Fatalf("expected overall access admin, got %q", det.Account.AccessLevel)
	}
	d1, ok := dbAccessLevel(t, det, "D1")
	if !ok || d1.AccessLevel != "admin" {
		t.Fatalf("expected D1 admin, got ok=%v %+v", ok, d1)
	}
	d2, ok := dbAccessLevel(t, det, "D2")
	if !ok || d2.AccessLevel != "read" {
		t.Fatalf("F21: expected D2 read (not admin from D1 db_owner), got ok=%v %+v", ok, d2)
	}
}

func TestF22DenyExecuteAndDenyOverridesGrant(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	srv := storage.ServerRecord{ID: "srv-f22", Name: "SQL-F22", Engine: storage.EngineMSSQL, Host: "10.0.0.22", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	dbs := []storage.DatabaseRecord{{ID: "d1", ServerID: srv.ID, Name: "ERP", State: "ONLINE", Accessible: true}}
	seedPR4Server(t, h, srv, dbs, nil, nil, nil, nil)

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "t1", DatabaseID: "d1", SchemaName: "dbo", Name: "T1", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt1", DatabaseID: "d1", SchemaName: "dbo", Name: "Proc1", RoutineType: "PROCEDURE"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "u-deny-exec", ServerID: srv.ID, DatabaseID: "d1", Name: "u_deny_exec", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0201"}`},
			{ID: "u-role-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_role_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0202"}`},
			{ID: "r-writer", ServerID: srv.ID, DatabaseID: "d1", Name: "r_writer", PrincipalType: "DATABASE_ROLE"},
			{ID: "u-sch-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_sch_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0203"}`},
			{ID: "u-col-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_col_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0204"}`},
			{ID: "u-fixed-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_fixed_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0205"}`},
			{ID: "u-create-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_create_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0206"}`},
			{ID: "u-create-exec-deny", ServerID: srv.ID, DatabaseID: "d1", Name: "u_create_exec_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0207"}`},
			{ID: "r-rdr", ServerID: srv.ID, DatabaseID: "d1", Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
			{ID: "r-deny-rdr", ServerID: srv.ID, DatabaseID: "d1", Name: "db_denydatareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m1", ServerID: srv.ID, DatabaseID: "d1", MemberPrincipalID: "u-role-deny", RolePrincipalID: "r-writer"},
			{ID: "m2", ServerID: srv.ID, DatabaseID: "d1", MemberPrincipalID: "u-fixed-deny", RolePrincipalID: "r-rdr"},
			{ID: "m3", ServerID: srv.ID, DatabaseID: "d1", MemberPrincipalID: "u-fixed-deny", RolePrincipalID: "r-deny-rdr"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "p1", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-deny-exec", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Proc1", PermissionName: "EXECUTE", State: "DENY"},
			{ID: "p2", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "r-writer", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p3", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-role-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "DENY"},
			{ID: "p4", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-role-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "SELECT", State: "GRANT"},
			{ID: "p5", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-sch-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p6", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-sch-deny", ScopeType: "SCHEMA", ObjectName: "dbo", PermissionName: "INSERT", State: "DENY"},
			{ID: "p7", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-col-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p8", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-col-deny", ScopeType: "COLUMN", ObjectName: "dbo.T1.secret", PermissionName: "INSERT", State: "DENY"},
			{ID: "p9", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-deny", ScopeType: "DATABASE", ObjectName: "ERP", PermissionName: "CREATE TABLE", State: "GRANT"},
			{ID: "p10", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p11", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "INSERT", State: "DENY"},
			{ID: "p12", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-exec-deny", ScopeType: "DATABASE", ObjectName: "ERP", PermissionName: "CREATE TABLE", State: "GRANT"},
			{ID: "p13", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-exec-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Proc1", PermissionName: "EXECUTE", State: "GRANT"},
			{ID: "p14", ServerID: srv.ID, DatabaseID: "d1", PrincipalID: "u-create-exec-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Proc1", PermissionName: "EXECUTE", State: "DENY"},
		},
	}); err != nil {
		t.Fatalf("snap d1: %v", err)
	}

	detExec, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-deny-exec")
	if err != nil {
		t.Fatalf("detExec: %v", err)
	}
	if detExec.Account.AccessLevel != "deny_only" || detExec.Account.RoutineCount != 0 || detExec.Account.DenyCount != 1 {
		t.Fatalf("F22 DENY EXECUTE mismatch: %+v", detExec.Account)
	}
	if da, _ := dbAccessLevel(t, detExec, "ERP"); da.AccessLevel != "deny_only" || da.RoutineCount != 0 || da.DenyCount != 1 {
		t.Fatalf("F22 DENY EXECUTE db level mismatch: %+v", da)
	}

	detRoleDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-role-deny")
	if err != nil {
		t.Fatalf("detRoleDeny: %v", err)
	}
	if detRoleDeny.Account.AccessLevel != "read" {
		t.Fatalf("F22 direct DENY INSERT must suppress role GRANT INSERT leaving read, got %q", detRoleDeny.Account.AccessLevel)
	}

	detSchDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-sch-deny")
	if err != nil {
		t.Fatalf("detSchDeny: %v", err)
	}
	if detSchDeny.Account.AccessLevel != "deny_only" {
		t.Fatalf("F22 SCHEMA DENY INSERT must suppress object GRANT INSERT, got %q", detSchDeny.Account.AccessLevel)
	}

	detColDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-col-deny")
	if err != nil {
		t.Fatalf("detColDeny: %v", err)
	}
	if detColDeny.Account.AccessLevel != "write" {
		t.Fatalf("F22 COLUMN DENY must not suppress table-level GRANT INSERT, got %q", detColDeny.Account.AccessLevel)
	}

	detFixedDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-fixed-deny")
	if err != nil {
		t.Fatalf("detFixedDeny: %v", err)
	}
	if detFixedDeny.Account.AccessLevel == "read" {
		t.Fatalf("F22 db_denydatareader must suppress db_datareader, got %q", detFixedDeny.Account.AccessLevel)
	}

	detCreateDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-create-deny")
	if err != nil {
		t.Fatalf("detCreateDeny: %v", err)
	}
	daCreateDeny, _ := dbAccessLevel(t, detCreateDeny, "ERP")
	if detCreateDeny.Account.DenyCount != 1 || daCreateDeny.DenyCount != 1 {
		t.Fatalf("F22 CREATE TABLE + DENY INSERT expected deny_count=1, got acct=%+v db=%+v", detCreateDeny.Account, daCreateDeny)
	}
	// Non-db_owner admin perm (CREATE TABLE) must not bypass DENY EXECUTE on Proc1.
	detCreateExecDeny, err := h.svc.GetPrincipalAccessDetail(srv.ID, "u-create-exec-deny")
	if err != nil {
		t.Fatalf("detCreateExecDeny: %v", err)
	}
	if detCreateExecDeny.Account.RoutineCount != 0 {
		t.Fatalf("F22 CREATE TABLE must not bypass DENY EXECUTE on Proc1 (expected routine_count=0), got %+v", detCreateExecDeny.Account)
	}
}

func TestF23ServerWidePrivilegesAndPublicRole(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// MSSQL: sysadmin, CONTROL SERVER, and DB public role.
	ms := storage.ServerRecord{ID: "srv-f23-ms", Name: "SQL-F23", Engine: storage.EngineMSSQL, Host: "10.0.0.23", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	msDBs := []storage.DatabaseRecord{
		{ID: "ms-d1", ServerID: ms.ID, Name: "D1", State: "ONLINE", Accessible: true},
		{ID: "ms-d2", ServerID: ms.ID, Name: "D2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, ms, msDBs, []storage.PrincipalRecord{
		{ID: "ms-sa", ServerID: ms.ID, Name: "sa_login", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true, MetadataJSON: `{"sid":"0x0301"}`},
		{ID: "ms-ctrl", ServerID: ms.ID, Name: "ctrl_srv_u", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x0302"}`},
		{ID: "ms-no-d1", ServerID: ms.ID, Name: "no_d1_user", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x0303"}`},
		{ID: "ms-with-d1", ServerID: ms.ID, Name: "with_d1_user", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x0304"}`},
		{ID: "ms-srv-pub", ServerID: ms.ID, Name: "public", PrincipalType: "SERVER_ROLE"},
	}, nil, []storage.PermissionRecord{
		{ID: "ms-p-ctrl", ServerID: ms.ID, PrincipalID: "ms-ctrl", ScopeType: "SERVER", PermissionName: "CONTROL SERVER", State: "GRANT"},
		{ID: "ms-p-vad", ServerID: ms.ID, PrincipalID: "ms-srv-pub", ScopeType: "SERVER", PermissionName: "VIEW ANY DATABASE", State: "GRANT"},
	}, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "ms-d1", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "ms-d1-pub", ServerID: ms.ID, DatabaseID: "ms-d1", Name: "public", PrincipalType: "DATABASE_ROLE"},
			{ID: "ms-d1-u", ServerID: ms.ID, DatabaseID: "ms-d1", Name: "with_d1_user", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0304"}`},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "ms-p-pub", ServerID: ms.ID, DatabaseID: "ms-d1", PrincipalID: "ms-d1-pub", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.PubTable", PermissionName: "SELECT", State: "GRANT"},
			{ID: "ms-p-sys", ServerID: ms.ID, DatabaseID: "ms-d1", PrincipalID: "ms-d1-pub", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "sys.all_columns", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ms snap d1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "ms-d2", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "ms-d2-pub", ServerID: ms.ID, DatabaseID: "ms-d2", Name: "public", PrincipalType: "DATABASE_ROLE"},
			{ID: "ms-d2-empty", ServerID: ms.ID, DatabaseID: "ms-d2", Name: "empty_d2_u", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x0305"}`},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "ms-p-d2-sys", ServerID: ms.ID, DatabaseID: "ms-d2", PrincipalID: "ms-d2-pub", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "sys.all_columns", PermissionName: "SELECT", State: "GRANT"},
			{ID: "ms-p-d2-is", ServerID: ms.ID, DatabaseID: "ms-d2", PrincipalID: "ms-d2-pub", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "INFORMATION_SCHEMA.TABLES", PermissionName: "SELECT", State: "GRANT"},
			{ID: "ms-p-d2-cek", ServerID: ms.ID, DatabaseID: "ms-d2", PrincipalID: "ms-d2-pub", ScopeType: "DATABASE", ObjectName: "", PermissionName: "VIEW ANY COLUMN ENCRYPTION KEY DEFINITION", State: "GRANT"},
			{ID: "ms-p-d2-cmk", ServerID: ms.ID, DatabaseID: "ms-d2", PrincipalID: "ms-d2-pub", ScopeType: "DATABASE", ObjectName: "", PermissionName: "VIEW ANY COLUMN MASTER KEY DEFINITION", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ms snap d2: %v", err)
	}

	for _, id := range []string{"ms-sa", "ms-ctrl"} {
		det, err := h.svc.GetPrincipalAccessDetail(ms.ID, id)
		if err != nil {
			t.Fatalf("ms detail %s: %v", id, err)
		}
		for _, dn := range []string{"D1", "D2"} {
			if da, ok := dbAccessLevel(t, det, dn); !ok || da.AccessLevel != "admin" {
				t.Fatalf("F23 MSSQL %s expected %s admin, got ok=%v %+v", id, dn, ok, da)
			}
		}
	}
	detWithD1, _ := h.svc.GetPrincipalAccessDetail(ms.ID, "ms-with-d1")
	if detWithD1.Account.AccessLevel != "read" {
		t.Fatalf("F23 MSSQL DB user must inherit D1 public SELECT, got %q", detWithD1.Account.AccessLevel)
	}
	if detWithD1.Account.ObjectCount != 1 {
		t.Fatalf("F23 MSSQL public sys.* and VIEW ANY DATABASE noise must be filtered, got object_count=%d", detWithD1.Account.ObjectCount)
	}
	detEmptyD2, _ := h.svc.GetPrincipalAccessDetail(ms.ID, "ms-d2-empty")
	if detEmptyD2.Account.AccessLevel != "none" || detEmptyD2.Account.ObjectCount != 0 {
		t.Fatalf("F23 MSSQL public sys.*/INFORMATION_SCHEMA.* must not turn empty user into read, got %+v", detEmptyD2.Account)
	}
	detNoD1, _ := h.svc.GetPrincipalAccessDetail(ms.ID, "ms-no-d1")
	if detNoD1.Account.AccessLevel == "read" {
		t.Fatalf("F23 MSSQL login without user in D1 must not inherit D1 public SELECT, got %q", detNoD1.Account.AccessLevel)
	}

	// PostgreSQL: superuser + PUBLIC grant.
	pg := storage.ServerRecord{ID: "srv-f23-pg", Name: "PG-F23", Engine: storage.EnginePostgres, Host: "10.0.0.24", Port: 5432, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	pgDBs := []storage.DatabaseRecord{
		{ID: "pg-d1", ServerID: pg.ID, Name: "d1", State: "ONLINE", Accessible: true},
		{ID: "pg-d2", ServerID: pg.ID, Name: "d2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, pg, pgDBs, []storage.PrincipalRecord{
		{ID: "pg-super", ServerID: pg.ID, Name: "postgres", PrincipalType: "LOGIN_ROLE", IsSuperuserOrSysadmin: true},
		{ID: "pg-plain", ServerID: pg.ID, Name: "u_plain", PrincipalType: "LOGIN_ROLE"},
		{ID: "pg-pub", ServerID: pg.ID, Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
	}, nil, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "pg-d1", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "pg-d1-pub", ServerID: pg.ID, DatabaseID: "pg-d1", Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "pg-p-pub", ServerID: pg.ID, DatabaseID: "pg-d1", PrincipalID: "pg-d1-pub", ScopeType: "TABLE", ObjectName: "public.pub_tbl", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("pg snap d1: %v", err)
	}
	detPGSuper, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-super")
	for _, dn := range []string{"d1", "d2"} {
		if da, ok := dbAccessLevel(t, detPGSuper, dn); !ok || da.AccessLevel != "admin" {
			t.Fatalf("F23 PG superuser expected %s admin, got ok=%v %+v", dn, ok, da)
		}
	}
	detPGPlain, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-plain")
	if detPGPlain.Account.AccessLevel != "read" {
		t.Fatalf("F23 PG u_plain must inherit PUBLIC SELECT, got %q", detPGPlain.Account.AccessLevel)
	}

	// MySQL: global SELECT and global ALL PRIVILEGES across all DBs.
	my := storage.ServerRecord{ID: "srv-f23-my", Name: "MY-F23", Engine: storage.EngineMySQL, Host: "10.0.0.25", Port: 3306, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	myDBs := []storage.DatabaseRecord{
		{ID: "my-d1", ServerID: my.ID, Name: "d1", State: "ONLINE", Accessible: true},
		{ID: "my-d2", ServerID: my.ID, Name: "d2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, my, myDBs, []storage.PrincipalRecord{
		{ID: "my-sel", ServerID: my.ID, Name: "reader@%", PrincipalType: "MYSQL_USER"},
		{ID: "my-all", ServerID: my.ID, Name: "full@%", PrincipalType: "MYSQL_USER"},
	}, nil, []storage.PermissionRecord{
		{ID: "my-p1", ServerID: my.ID, PrincipalID: "my-sel", ScopeType: "SERVER", ObjectName: "*.*", PermissionName: "SELECT", State: "GRANT"},
		{ID: "my-p2", ServerID: my.ID, PrincipalID: "my-all", ScopeType: "SERVER", ObjectName: "*.*", PermissionName: "ALL PRIVILEGES", State: "GRANT"},
	}, nil)
	detMySel, _ := h.svc.GetPrincipalAccessDetail(my.ID, "my-sel")
	for _, dn := range []string{"d1", "d2"} {
		if da, ok := dbAccessLevel(t, detMySel, dn); !ok || da.AccessLevel != "read" {
			t.Fatalf("F23 MySQL global SELECT expected %s read, got ok=%v %+v", dn, ok, da)
		}
	}
	detMyAll, _ := h.svc.GetPrincipalAccessDetail(my.ID, "my-all")
	for _, dn := range []string{"d1", "d2"} {
		if da, ok := dbAccessLevel(t, detMyAll, dn); !ok || da.AccessLevel != "admin" {
			t.Fatalf("F23 MySQL global ALL PRIVILEGES expected %s admin, got ok=%v %+v", dn, ok, da)
		}
	}
}

func TestF24DangerousRolesAndPGAttributes(t *testing.T) {
	h := newTestHarness(t)

	// MSSQL server admin roles.
	ms := storage.ServerRecord{ID: "srv-f24-ms", Name: "SQL-F24", Engine: storage.EngineMSSQL, Host: "10.0.0.26", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	seedPR4Server(t, h, ms, nil, []storage.PrincipalRecord{
		{ID: "r-sec", ServerID: ms.ID, Name: "securityadmin", PrincipalType: "SERVER_ROLE"},
		{ID: "r-srv", ServerID: ms.ID, Name: "serveradmin", PrincipalType: "SERVER_ROLE"},
		{ID: "r-stp", ServerID: ms.ID, Name: "setupadmin", PrincipalType: "SERVER_ROLE"},
		{ID: "l-sec", ServerID: ms.ID, Name: "u_sec", PrincipalType: "SQL_LOGIN"},
		{ID: "l-srv", ServerID: ms.ID, Name: "u_srv", PrincipalType: "SQL_LOGIN"},
		{ID: "l-stp", ServerID: ms.ID, Name: "u_stp", PrincipalType: "SQL_LOGIN"},
	}, []storage.MembershipRecord{
		{ID: "m1", ServerID: ms.ID, MemberPrincipalID: "l-sec", RolePrincipalID: "r-sec"},
		{ID: "m2", ServerID: ms.ID, MemberPrincipalID: "l-srv", RolePrincipalID: "r-srv"},
		{ID: "m3", ServerID: ms.ID, MemberPrincipalID: "l-stp", RolePrincipalID: "r-stp"},
	}, nil, nil)
	for _, id := range []string{"r-sec", "r-srv", "r-stp", "l-sec", "l-srv", "l-stp"} {
		det, err := h.svc.GetPrincipalAccessDetail(ms.ID, id)
		if err != nil || det.Account.AccessLevel != "admin" {
			t.Fatalf("F24 MSSQL %s expected admin, got %q err=%v", id, det.Account.AccessLevel, err)
		}
	}

	// PostgreSQL dangerous roles and role attributes (not inherited by members).
	pg := storage.ServerRecord{ID: "srv-f24-pg", Name: "PG-F24", Engine: storage.EnginePostgres, Host: "10.0.0.27", Port: 5432, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	seedPR4Server(t, h, pg, nil, []storage.PrincipalRecord{
		{ID: "pg-prog", ServerID: pg.ID, Name: "pg_execute_server_program", PrincipalType: "GROUP_ROLE"},
		{ID: "pg-rf", ServerID: pg.ID, Name: "pg_read_server_files", PrincipalType: "GROUP_ROLE"},
		{ID: "pg-wf", ServerID: pg.ID, Name: "pg_write_server_files", PrincipalType: "GROUP_ROLE"},
		{ID: "pg-u-prog", ServerID: pg.ID, Name: "u_prog", PrincipalType: "LOGIN_ROLE"},
		{ID: "pg-cr", ServerID: pg.ID, Name: "u_createrole", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"createrole":true}`},
		{ID: "pg-br", ServerID: pg.ID, Name: "u_bypassrls", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"bypassrls":true}`},
		{ID: "pg-rp", ServerID: pg.ID, Name: "u_repl", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"replication":true}`},
		{ID: "pg-mbr", ServerID: pg.ID, Name: "u_member_of_cr", PrincipalType: "LOGIN_ROLE"},
	}, []storage.MembershipRecord{
		{ID: "pm1", ServerID: pg.ID, MemberPrincipalID: "pg-u-prog", RolePrincipalID: "pg-prog"},
		{ID: "pm2", ServerID: pg.ID, MemberPrincipalID: "pg-mbr", RolePrincipalID: "pg-cr"},
	}, nil, nil)
	for _, id := range []string{"pg-prog", "pg-rf", "pg-wf", "pg-u-prog", "pg-cr", "pg-br", "pg-rp"} {
		det, err := h.svc.GetPrincipalAccessDetail(pg.ID, id)
		if err != nil || det.Account.AccessLevel != "admin" {
			t.Fatalf("F24 PG %s expected admin, got %q err=%v", id, det.Account.AccessLevel, err)
		}
	}
	detMbr, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-mbr")
	if detMbr.Account.AccessLevel == "admin" {
		t.Fatalf("F24 PG member of CREATEROLE role must not inherit CREATEROLE attribute as admin, got %q", detMbr.Account.AccessLevel)
	}
}

func TestF25CaseSensitivityOutsideMSSQL(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	pg := storage.ServerRecord{ID: "srv-f25-pg", Name: "PG-F25", Engine: storage.EnginePostgres, Host: "10.0.0.28", Port: 5432, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	pgDBs := []storage.DatabaseRecord{{ID: "pg25-d1", ServerID: pg.ID, Name: "app", State: "ONLINE", Accessible: true}}
	seedPR4Server(t, h, pg, pgDBs, []storage.PrincipalRecord{
		{ID: "pg-Alice", ServerID: pg.ID, Name: "Alice", PrincipalType: "LOGIN_ROLE"},
		{ID: "pg-alice", ServerID: pg.ID, Name: "alice", PrincipalType: "LOGIN_ROLE"},
	}, nil, nil, nil)
	if err := h.store.CreateScanRun(ctx, storage.ScanRun{ID: "run-1", ServerID: pg.ID, StartedAt: "2026-12-20T00:00:00Z", Status: "completed"}); err != nil {
		t.Fatalf("CreateScanRun: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, pg.ID, storage.ServerMetaSnapshot{
		Databases: pgDBs,
		Principals: []storage.PrincipalRecord{
			{ID: "pg-Alice", ServerID: pg.ID, Name: "Alice", PrincipalType: "LOGIN_ROLE"},
			{ID: "pg-alice", ServerID: pg.ID, Name: "alice", PrincipalType: "LOGIN_ROLE"},
		},
		Sessions: []storage.SessionSnapshotRecord{
			{ID: "s-alice", ServerID: pg.ID, ScanRunID: "run-1", LoginName: "alice", DatabaseName: "app", SessionCount: 3},
		},
		ScannedAt: pg.LastScannedAt,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta sessions: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "pg25-d1", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "pg-d1-Alice", ServerID: pg.ID, DatabaseID: "pg25-d1", Name: "Alice", PrincipalType: "LOGIN_ROLE"},
			{ID: "pg-d1-alice", ServerID: pg.ID, DatabaseID: "pg25-d1", Name: "alice", PrincipalType: "LOGIN_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "p-Alice", ServerID: pg.ID, DatabaseID: "pg25-d1", PrincipalID: "pg-d1-Alice", ScopeType: "TABLE", ObjectName: "public.orders", PermissionName: "SELECT", State: "GRANT"},
			{ID: "p-alice", ServerID: pg.ID, DatabaseID: "pg25-d1", PrincipalID: "pg-d1-alice", ScopeType: "TABLE", ObjectName: "public.orders", PermissionName: "DELETE", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("pg snap: %v", err)
	}

	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: pg.ID, PrincipalName: "Alice", AssignedTo: "Team Upper"}); err != nil {
		t.Fatalf("SavePrincipalCustody Alice: %v", err)
	}
	detUpper, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-Alice")
	detLower, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-alice")
	if detUpper.Account.AccessLevel != "read" || detUpper.Account.ActiveSessionCount != 0 {
		t.Fatalf("F25 PG Alice must be read with 0 sessions, got %+v", detUpper.Account)
	}
	if detLower.Account.AccessLevel != "write" || detLower.Account.ActiveSessionCount != 3 {
		t.Fatalf("F25 PG alice must be write with 3 sessions, got %+v", detLower.Account)
	}
	if detUpper.Account.Custody == nil || detUpper.Account.Custody.AssignedTo != "Team Upper" {
		t.Fatalf("F25 PG Alice missing custody: %+v", detUpper.Account.Custody)
	}
	if detLower.Account.Custody != nil {
		t.Fatalf("F25 PG alice must not inherit Alice custody: %+v", detLower.Account.Custody)
	}
	// Clearing Alice must leave alice intact if alice has its own custody.
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: pg.ID, PrincipalName: "alice", AssignedTo: "Team Lower"}); err != nil {
		t.Fatalf("SavePrincipalCustody alice: %v", err)
	}
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: pg.ID, PrincipalName: "Alice"}); err != nil {
		t.Fatalf("Clear Alice custody: %v", err)
	}
	detLower2, _ := h.svc.GetPrincipalAccessDetail(pg.ID, "pg-alice")
	if detLower2.Account.Custody == nil || detLower2.Account.Custody.AssignedTo != "Team Lower" {
		t.Fatalf("F25 clearing Alice deleted alice custody: %+v", detLower2.Account.Custody)
	}
}

func TestF26ConsolidatedDetailSIDAndRoleCustodyIsolation(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-f26", Name: "SQL-F26", Engine: storage.EngineMSSQL, Host: "10.0.0.29", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	dbs := []storage.DatabaseRecord{
		{ID: "d1", ServerID: srv.ID, Name: "D1", State: "ONLINE", Accessible: true},
		{ID: "d2", ServerID: srv.ID, Name: "D2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, srv, dbs, []storage.PrincipalRecord{
		{ID: "l-plain", ServerID: srv.ID, Name: "plain", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x01"}`},
		{ID: "sr-app", ServerID: srv.ID, Name: "app_role", PrincipalType: "SERVER_ROLE"},
	}, nil, nil, nil)
	for _, dbID := range []string{"d1", "d2"} {
		if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
			Principals: []storage.PrincipalRecord{
				{ID: dbID + "-plain", ServerID: srv.ID, DatabaseID: dbID, Name: "plain", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x99"}`},
				{ID: dbID + "-role", ServerID: srv.ID, DatabaseID: dbID, Name: "app_role", PrincipalType: "DATABASE_ROLE"},
			},
		}); err != nil {
			t.Fatalf("snap %s: %v", dbID, err)
		}
	}
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: srv.ID, PrincipalName: "plain", AssignedTo: "Dueño Login"}); err != nil {
		t.Fatalf("SavePrincipalCustody login plain: %v", err)
	}
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: srv.ID, PrincipalName: "app_role", AssignedTo: "Dueño Server Role"}); err != nil {
		t.Fatalf("SavePrincipalCustody server role: %v", err)
	}

	consOrphan, err := h.svc.GetConsolidatedPrincipalAccessDetail(srv.ID, []string{"d1-plain", "d2-plain"})
	if err != nil {
		t.Fatalf("GetConsolidatedPrincipalAccessDetail orphan: %v", err)
	}
	if consOrphan.Account.Custody != nil {
		t.Fatalf("F26 orphan plain users must not show login plain custody, got %+v", consOrphan.Account.Custody)
	}
	if strings.Contains(consOrphan.Account.CustodyKey, "/_server/") {
		t.Fatalf("F26 orphan plain users must not use _server custody key, got %q", consOrphan.Account.CustodyKey)
	}

	consRole, err := h.svc.GetConsolidatedPrincipalAccessDetail(srv.ID, []string{"d1-role", "d2-role"})
	if err != nil {
		t.Fatalf("GetConsolidatedPrincipalAccessDetail role: %v", err)
	}
	if consRole.Account.Custody != nil {
		t.Fatalf("F26 DB roles must not show server role custody, got %+v", consRole.Account.Custody)
	}
	if !strings.Contains(consRole.Account.CustodyKey, "/_dbrole/") {
		t.Fatalf("F26 DB roles must use _dbrole custody key, got %q", consRole.Account.CustodyKey)
	}

	// Save consolidated custody on orphan plain (_dbuser:0x99) and DB role (_dbrole), then verify reload returns it
	// on the orphans/DB roles and NOT on the server login plain or server role app_role.
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: srv.ID, DatabaseName: "_dbuser:0x99", PrincipalName: "plain", AssignedTo: "Dueño Huérfano"}); err != nil {
		t.Fatalf("SavePrincipalCustody orphan plain: %v", err)
	}
	if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{ServerID: srv.ID, DatabaseName: "_dbrole", PrincipalName: "app_role", AssignedTo: "Dueño DB Role"}); err != nil {
		t.Fatalf("SavePrincipalCustody db role: %v", err)
	}
	rep, err := h.svc.GetServerAccessGovernance(srv.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	byID := make(map[string]AccessAccountSummary, len(rep.Accounts))
	for _, a := range rep.Accounts {
		byID[a.Principal.ID] = a
	}
	if got := byID["l-plain"].Custody; got == nil || got.AssignedTo != "Dueño Login" {
		t.Fatalf("F26 server login plain custody overwritten: %+v", got)
	}
	for _, oid := range []string{"d1-plain", "d2-plain"} {
		if got := byID[oid].Custody; got == nil || got.AssignedTo != "Dueño Huérfano" {
			t.Fatalf("F26 orphan %s missing _dbuser:0x99 custody on reload: %+v", oid, byID[oid])
		}
	}
	for _, rid := range []string{"d1-role", "d2-role"} {
		if got := byID[rid].Custody; got == nil || got.AssignedTo != "Dueño DB Role" {
			t.Fatalf("F26 DB role %s missing _dbrole custody on reload: %+v", rid, byID[rid])
		}
	}
}

func TestF27BackendConsistency(t *testing.T) {
	// 1. Unified permission classification parity.
	for _, perm := range []string{"DROP ROLE", "CREATE ROLE", "BINLOG ADMIN", "CONNECTION ADMIN", "READ_ONLY ADMIN", "SET USER", "SET_ANY_DEFINER", "REPLICATION SLAVE ADMIN"} {
		if got := classifyPermissionCategory("GRANT", perm); got != "admin" {
			t.Fatalf("F27.1 %q expected admin, got %q", perm, got)
		}
	}
	if got := classifyPermissionCategory("DENY", "SELECT"); got != "deny" {
		t.Fatalf("F27.1 DENY SELECT expected deny, got %q", got)
	}
	if got := classifyPermissionCategory("GRANT", "DELETE HISTORY"); got != "write" {
		t.Fatalf("F27.1 DELETE HISTORY expected write, got %q", got)
	}

	// 2. QueryPrincipalAccess reuses resolvePrincipalEvaluation (PG NOINHERIT, PG16 inherit:false, MSSQL SID, PUBLIC).
	h := newTestHarness(t)
	ctx := context.Background()
	pg := storage.ServerRecord{ID: "srv-f27-pg", Name: "PG-F27", Engine: storage.EnginePostgres, Host: "10.0.0.30", Port: 5432, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	pgDBs := []storage.DatabaseRecord{{ID: "pg27-d1", ServerID: pg.ID, Name: "d1", State: "ONLINE", Accessible: true}}
	seedPR4Server(t, h, pg, pgDBs, []storage.PrincipalRecord{
		{ID: "pg-noinh", ServerID: pg.ID, Name: "u_noinh", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":false}`},
		{ID: "pg-pg16false", ServerID: pg.ID, Name: "u_pg16", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
		{ID: "pg-grp", ServerID: pg.ID, Name: "g_writers", PrincipalType: "GROUP_ROLE"},
		{ID: "pg-pub", ServerID: pg.ID, Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
	}, []storage.MembershipRecord{
		{ID: "m1", ServerID: pg.ID, MemberPrincipalID: "pg-noinh", RolePrincipalID: "pg-grp", MetadataJSON: `{"inherit":false}`},
		{ID: "m2", ServerID: pg.ID, MemberPrincipalID: "pg-pg16false", RolePrincipalID: "pg-grp", MetadataJSON: `{"inherit":false}`},
	}, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "pg27-d1", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{
			{ID: "pg-d1-grp", ServerID: pg.ID, DatabaseID: "pg27-d1", Name: "g_writers", PrincipalType: "GROUP_ROLE"},
			{ID: "pg-d1-pub", ServerID: pg.ID, DatabaseID: "pg27-d1", Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "p-grp", ServerID: pg.ID, DatabaseID: "pg27-d1", PrincipalID: "pg-d1-grp", ScopeType: "TABLE", ObjectName: "public.t", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p-pub", ServerID: pg.ID, DatabaseID: "pg27-d1", PrincipalID: "pg-d1-pub", ScopeType: "TABLE", ObjectName: "public.pub_t", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("pg27 snap: %v", err)
	}
	pa, err := h.svc.QueryPrincipalAccess("pg-noinh")
	if err != nil {
		t.Fatalf("QueryPrincipalAccess pg-noinh: %v", err)
	}
	for _, p := range pa.Permissions {
		if p.PermissionName == "INSERT" {
			t.Fatalf("F27.2 NOINHERIT user must not inherit INSERT from g_writers: %+v", pa.Permissions)
		}
	}
	foundPub := false
	for _, p := range pa.Permissions {
		if p.ObjectName == "public.pub_t" && p.PermissionName == "SELECT" {
			foundPub = true
		}
	}
	if !foundPub {
		t.Fatalf("F27.2 QueryPrincipalAccess must include PUBLIC grant: %+v", pa.Permissions)
	}

	// 3. QueryTargetAccess includes server-scoped SELECT ALL USER SECURABLES for table targets.
	ms := storage.ServerRecord{ID: "srv-f27-ms", Name: "SQL-F27", Engine: storage.EngineMSSQL, Host: "10.0.0.31", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-20T00:00:00Z"}
	msDBs := []storage.DatabaseRecord{{ID: "ms27-d1", ServerID: ms.ID, Name: "ERP", State: "ONLINE", Accessible: true}}
	seedPR4Server(t, h, ms, msDBs, []storage.PrincipalRecord{
		{ID: "ms-auditor", ServerID: ms.ID, Name: "auditor", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x0701"}`},
	}, nil, []storage.PermissionRecord{
		{ID: "ms-p-all", ServerID: ms.ID, PrincipalID: "ms-auditor", ScopeType: "SERVER", PermissionName: "SELECT ALL USER SECURABLES", State: "GRANT"},
	}, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "ms27-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "o1", DatabaseID: "ms27-d1", SchemaName: "dbo", Name: "Invoices", ObjectType: "table"}},
	}); err != nil {
		t.Fatalf("ms27 snap: %v", err)
	}
	ta, err := h.svc.QueryTargetAccess(ms.ID, "ERP", "dbo.Invoices")
	if err != nil {
		t.Fatalf("QueryTargetAccess: %v", err)
	}
	foundSecurables := false
	for _, e := range ta.Entries {
		if e.Principal.ID == "ms-auditor" && e.Permission.PermissionName == "SELECT ALL USER SECURABLES" {
			foundSecurables = true
		}
	}
	if !foundSecurables {
		t.Fatalf("F27.3 QueryTargetAccess must include SELECT ALL USER SECURABLES, got %+v", ta.Entries)
	}
}
