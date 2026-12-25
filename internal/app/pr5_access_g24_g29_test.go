package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"tejonmap/internal/reports"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func BenchmarkG28PostgresAccessGovernance40Roles300DBs(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	kr := newMemKeyring()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), kr, xorProtector{mask: 0x5A})
	if err != nil {
		b.Fatalf("NewVault: %v", err)
	}
	store, err := storage.Open(filepath.Join(dir, "tejonmap.db"), vault)
	if err != nil {
		b.Fatalf("storage.Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	svc := NewService(store, vault, scanner.NewRegistry())

	const (
		roleCount = 40
		dbCount   = 300
	)
	srv := storage.ServerRecord{
		ID:            "srv-g28",
		Name:          "PG-G28",
		Engine:        storage.EnginePostgres,
		Host:          "10.0.0.28",
		Port:          5432,
		AuthMode:      storage.AuthPGPassword,
		Username:      "ro",
		LastScannedAt: "2026-12-25T00:00:00Z",
	}
	if err := store.UpsertServer(ctx, srv); err != nil {
		b.Fatalf("UpsertServer: %v", err)
	}

	dbs := make([]storage.DatabaseRecord, 0, dbCount)
	srvPrins := make([]storage.PrincipalRecord, 0, roleCount+1)
	srvPerms := make([]storage.PermissionRecord, 0, dbCount*2)

	srvPubID := "sprin-public"
	srvPrins = append(srvPrins, storage.PrincipalRecord{
		ID:            srvPubID,
		ServerID:      srv.ID,
		Name:          "PUBLIC",
		PrincipalType: "PSEUDO_ROLE",
	})
	roleNames := make([]string, roleCount)
	for i := 0; i < roleCount; i++ {
		pType := "LOGIN_ROLE"
		if i%5 == 0 {
			pType = "GROUP_ROLE"
		}
		name := fmt.Sprintf("role_%02d", i)
		roleNames[i] = name
		srvPrins = append(srvPrins, storage.PrincipalRecord{
			ID:            fmt.Sprintf("sprin-%02d", i),
			ServerID:      srv.ID,
			Name:          name,
			PrincipalType: pType,
			MetadataJSON:  `{"inherit":true}`,
		})
	}
	for d := 0; d < dbCount; d++ {
		dbID := fmt.Sprintf("db-%03d", d)
		dbName := fmt.Sprintf("db_%03d", d)
		dbs = append(dbs, storage.DatabaseRecord{
			ID:         dbID,
			ServerID:   srv.ID,
			Name:       dbName,
			State:      "ONLINE",
			Accessible: true,
		})
		srvPerms = append(srvPerms,
			storage.PermissionRecord{
				ID:             fmt.Sprintf("sperm-conn-%03d", d),
				ServerID:       srv.ID,
				PrincipalID:    srvPubID,
				ScopeType:      "DATABASE",
				ObjectName:     dbName,
				PermissionName: "CONNECT",
				State:          "GRANT",
			},
			storage.PermissionRecord{
				ID:             fmt.Sprintf("sperm-temp-%03d", d),
				ServerID:       srv.ID,
				PrincipalID:    srvPubID,
				ScopeType:      "DATABASE",
				ObjectName:     dbName,
				PermissionName: "TEMPORARY",
				State:          "GRANT",
			},
		)
	}
	if err := store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases:   dbs,
		Principals:  srvPrins,
		Permissions: srvPerms,
		ScannedAt:   srv.LastScannedAt,
	}); err != nil {
		b.Fatalf("ReplaceServerMeta: %v", err)
	}

	for d := 0; d < dbCount; d++ {
		dbID := dbs[d].ID
		dbPrins := make([]storage.PrincipalRecord, 0, roleCount+1)
		dbPubID := fmt.Sprintf("dprin-%03d-public", d)
		dbPrins = append(dbPrins, storage.PrincipalRecord{
			ID:            dbPubID,
			ServerID:      srv.ID,
			DatabaseID:    dbID,
			Name:          "PUBLIC",
			PrincipalType: "PSEUDO_ROLE",
		})
		for i := 0; i < roleCount; i++ {
			pType := "LOGIN_ROLE"
			if i%5 == 0 {
				pType = "GROUP_ROLE"
			}
			dbPrins = append(dbPrins, storage.PrincipalRecord{
				ID:            fmt.Sprintf("dprin-%03d-%02d", d, i),
				ServerID:      srv.ID,
				DatabaseID:    dbID,
				Name:          roleNames[i],
				PrincipalType: pType,
				MetadataJSON:  `{"inherit":true}`,
			})
		}
		dbPerms := []storage.PermissionRecord{
			{
				ID:             fmt.Sprintf("dperm-%03d-sch-usage", d),
				ServerID:       srv.ID,
				DatabaseID:     dbID,
				PrincipalID:    dbPubID,
				ScopeType:      "SCHEMA",
				ObjectName:     "public",
				PermissionName: "USAGE",
				State:          "GRANT",
			},
			{
				ID:             fmt.Sprintf("dperm-%03d-tbl-sel", d),
				ServerID:       srv.ID,
				DatabaseID:     dbID,
				PrincipalID:    dbPubID,
				ScopeType:      "TABLE",
				ObjectName:     "public.shared_cfg",
				PermissionName: "SELECT",
				State:          "GRANT",
			},
			{
				ID:             fmt.Sprintf("dperm-%03d-fn1", d),
				ServerID:       srv.ID,
				DatabaseID:     dbID,
				PrincipalID:    dbPubID,
				ScopeType:      "ROUTINE",
				ObjectName:     "public.fn_one",
				PermissionName: "EXECUTE",
				State:          "GRANT",
			},
			{
				ID:             fmt.Sprintf("dperm-%03d-fn2", d),
				ServerID:       srv.ID,
				DatabaseID:     dbID,
				PrincipalID:    dbPubID,
				ScopeType:      "ROUTINE",
				ObjectName:     "public.fn_two",
				PermissionName: "EXECUTE",
				State:          "GRANT",
			},
		}
		if err := store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
			Principals:  dbPrins,
			Permissions: dbPerms,
		}); err != nil {
			b.Fatalf("ReplaceDatabaseSnapshot(%s): %v", dbID, err)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		svc.clearAccessCache()
		b.StartTimer()
		rep, err := svc.GetServerAccessGovernance(srv.ID)
		if err != nil {
			b.Fatalf("GetServerAccessGovernance: %v", err)
		}
		if len(rep.Accounts) != (roleCount+1)*(dbCount+1) {
			b.Fatalf("unexpected account count: %d", len(rep.Accounts))
		}
	}
}

func TestG24OwnersGrantEffectiveAccess(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// PostgreSQL: table owner via acldefault (no explicit GRANT row beyond what scanner emits).
	pg := storage.ServerRecord{ID: "srv-g24-pg", Name: "PG-G24", Engine: storage.EnginePostgres, Host: "10.0.0.24", Port: 5432, AuthMode: storage.AuthPGPassword, LastScannedAt: "2026-12-25T00:00:00Z"}
	seedPR4Server(t, h, pg, []storage.DatabaseRecord{{ID: "pg24-d1", ServerID: pg.ID, Name: "d1", State: "ONLINE", Accessible: true}},
		[]storage.PrincipalRecord{{ID: "pg24-own", ServerID: pg.ID, Name: "tbl_owner", PrincipalType: "LOGIN_ROLE"}}, nil, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "pg24-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "pg24-t1", DatabaseID: "pg24-d1", SchemaName: "public", Name: "owned_tbl", ObjectType: "table"}},
		Principals: []storage.PrincipalRecord{
			{ID: "pg24-d-own", ServerID: pg.ID, DatabaseID: "pg24-d1", Name: "tbl_owner", PrincipalType: "LOGIN_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "pg24-p-usage", ServerID: pg.ID, DatabaseID: "pg24-d1", PrincipalID: "pg24-d-own", ScopeType: "SCHEMA", ObjectName: "public", PermissionName: "USAGE", State: "GRANT"},
			{ID: "pg24-p-ins", ServerID: pg.ID, DatabaseID: "pg24-d1", PrincipalID: "pg24-d-own", ScopeType: "TABLE", ObjectName: "public.owned_tbl", PermissionName: "INSERT", State: "GRANT"},
			{ID: "pg24-p-sel", ServerID: pg.ID, DatabaseID: "pg24-d1", PrincipalID: "pg24-d-own", ScopeType: "TABLE", ObjectName: "public.owned_tbl", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("pg snap: %v", err)
	}
	detPG, err := h.svc.GetPrincipalAccessDetail(pg.ID, "pg24-own")
	if err != nil || detPG.Account.AccessLevel != "write" {
		t.Fatalf("G24 PG owner expected write, got %+v err=%v", detPG.Account, err)
	}

	// MSSQL: schema owner & explicit object owner emitted as CONTROL.
	ms := storage.ServerRecord{ID: "srv-g24-ms", Name: "MS-G24", Engine: storage.EngineMSSQL, Host: "10.0.0.25", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-25T00:00:00Z"}
	seedPR4Server(t, h, ms, []storage.DatabaseRecord{{ID: "ms24-d1", ServerID: ms.ID, Name: "D1", State: "ONLINE", Accessible: true}},
		[]storage.PrincipalRecord{
			{ID: "ms24-l-sch", ServerID: ms.ID, Name: "sch_owner", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2401"}`},
			{ID: "ms24-l-obj", ServerID: ms.ID, Name: "obj_owner", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2402"}`},
		}, nil, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "ms24-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "ms24-o1", DatabaseID: "ms24-d1", SchemaName: "sales", Name: "Orders", ObjectType: "table"},
			{ID: "ms24-o2", DatabaseID: "ms24-d1", SchemaName: "dbo", Name: "SecretTbl", ObjectType: "table"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "ms24-u-sch", ServerID: ms.ID, DatabaseID: "ms24-d1", Name: "sch_owner", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2401"}`},
			{ID: "ms24-u-obj", ServerID: ms.ID, DatabaseID: "ms24-d1", Name: "obj_owner", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2402"}`},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "ms24-p-sch", ServerID: ms.ID, DatabaseID: "ms24-d1", PrincipalID: "ms24-u-sch", ScopeType: "SCHEMA", ObjectName: "sales", PermissionName: "CONTROL", State: "GRANT"},
			{ID: "ms24-p-obj", ServerID: ms.ID, DatabaseID: "ms24-d1", PrincipalID: "ms24-u-obj", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.SecretTbl", PermissionName: "CONTROL", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ms snap: %v", err)
	}
	for _, id := range []string{"ms24-l-sch", "ms24-l-obj"} {
		det, err := h.svc.GetPrincipalAccessDetail(ms.ID, id)
		if err != nil || det.Account.AccessLevel != "admin" {
			t.Fatalf("G24 MSSQL %s expected admin, got %+v err=%v", id, det.Account, err)
		}
	}
	ta, err := h.svc.QueryTargetAccess(ms.ID, "D1", "sales.Orders")
	if err != nil {
		t.Fatalf("QueryTargetAccess sales.Orders: %v", err)
	}
	foundSchOwner := false
	for _, e := range ta.Entries {
		if e.Principal.Name == "sch_owner" && e.Permission.PermissionName == "CONTROL" && e.Permission.State == "GRANT" {
			foundSchOwner = true
		}
	}
	if !foundSchOwner {
		t.Fatalf("G24 MSSQL sch_owner missing from QueryTargetAccess(sales.Orders): %+v", ta.Entries)
	}
}

func TestG25MSSQLDenyConnectSQLGuestAndFixedRoleRows(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	ms := storage.ServerRecord{ID: "srv-g25", Name: "SQL-G25", Engine: storage.EngineMSSQL, Host: "10.0.0.25", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-25T00:00:00Z"}
	dbs := []storage.DatabaseRecord{
		{ID: "g25-d1", ServerID: ms.ID, Name: "D1", State: "ONLINE", Accessible: true},
		{ID: "g25-d2", ServerID: ms.ID, Name: "D2", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, ms, dbs, []storage.PrincipalRecord{
		{ID: "l-sa", ServerID: ms.ID, Name: "sa_u", PrincipalType: "SQL_LOGIN", IsSuperuserOrSysadmin: true, MetadataJSON: `{"sid":"0x2501"}`},
		{ID: "l-nologin", ServerID: ms.ID, Name: "blocked_login", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2502"}`},
		{ID: "l-outside", ServerID: ms.ID, Name: "outside_login", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2503"}`},
		{ID: "l-hasuser", ServerID: ms.ID, Name: "hasuser_login", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2504"}`},
		{ID: "l-denied-rdr", ServerID: ms.ID, Name: "denied_rdr", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2505"}`},
		{ID: "l-denied-del", ServerID: ms.ID, Name: "denied_del", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2506"}`},
		{ID: "l-sel-all-deny", ServerID: ms.ID, Name: "sel_all_deny", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2507"}`},
	}, nil, []storage.PermissionRecord{
		{ID: "p-deny-cs", ServerID: ms.ID, PrincipalID: "l-nologin", ScopeType: "SERVER", PermissionName: "CONNECT SQL", State: "DENY"},
		{ID: "p-sa-deny-cs", ServerID: ms.ID, PrincipalID: "l-sa", ScopeType: "SERVER", PermissionName: "CONNECT SQL", State: "DENY"},
		{ID: "p-sel-all", ServerID: ms.ID, PrincipalID: "l-sel-all-deny", ScopeType: "SERVER", PermissionName: "SELECT ALL USER SECURABLES", State: "GRANT"},
	}, nil)

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g25-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "g25-t1", DatabaseID: "g25-d1", SchemaName: "dbo", Name: "T1", ObjectType: "table"},
			{ID: "g25-gt", DatabaseID: "g25-d1", SchemaName: "dbo", Name: "GuestTbl", ObjectType: "table"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "d1-sa", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "sa_u", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2501"}`},
			{ID: "d1-nologin", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "blocked_login", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2502"}`},
			{ID: "d1-hasuser", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "hasuser_login", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2504"}`},
			{ID: "d1-denied-rdr", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "denied_rdr", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2505"}`},
			{ID: "d1-denied-del", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "denied_del", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2506"}`},
			{ID: "d1-sel-all-deny", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "sel_all_deny", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2507"}`},
			{ID: "d1-guest", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "guest", PrincipalType: "SQL_USER"},
			{ID: "d1-pub", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "public", PrincipalType: "DATABASE_ROLE"},
			{ID: "d1-dw", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "db_datawriter", PrincipalType: "DATABASE_ROLE"},
			{ID: "d1-dr", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
			{ID: "d1-ddl", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "db_ddladmin", PrincipalType: "DATABASE_ROLE"},
			{ID: "d1-denyr", ServerID: ms.ID, DatabaseID: "g25-d1", Name: "db_denydatareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "m-nl-dw", ServerID: ms.ID, DatabaseID: "g25-d1", MemberPrincipalID: "d1-nologin", RolePrincipalID: "d1-dw"},
			{ID: "m-rdr", ServerID: ms.ID, DatabaseID: "g25-d1", MemberPrincipalID: "d1-denied-rdr", RolePrincipalID: "d1-dr"},
			{ID: "m-del", ServerID: ms.ID, DatabaseID: "g25-d1", MemberPrincipalID: "d1-denied-del", RolePrincipalID: "d1-dw"},
			{ID: "m-sa-dr", ServerID: ms.ID, DatabaseID: "g25-d1", MemberPrincipalID: "d1-sa", RolePrincipalID: "d1-dr"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "p-g-conn", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-guest", ScopeType: "DATABASE", ObjectName: "", PermissionName: "CONNECT", State: "GRANT"},
			{ID: "p-g-sel", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-guest", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.GuestTbl", PermissionName: "SELECT", State: "GRANT"},
			{ID: "p-deny-rdr-t1", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-denied-rdr", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "SELECT", State: "DENY"},
			{ID: "p-deny-del-t1", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-denied-del", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "DELETE", State: "DENY"},
			{ID: "p-deny-sa-t1", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-sa", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "SELECT", State: "DENY"},
			{ID: "p-deny-selall-t1", ServerID: ms.ID, DatabaseID: "g25-d1", PrincipalID: "d1-sel-all-deny", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.T1", PermissionName: "SELECT", State: "DENY"},
		},
	}); err != nil {
		t.Fatalf("snap g25-d1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g25-d2", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "g25-d2-t", DatabaseID: "g25-d2", SchemaName: "dbo", Name: "ClosedGuest", ObjectType: "table"}},
		Principals: []storage.PrincipalRecord{
			{ID: "d2-guest", ServerID: ms.ID, DatabaseID: "g25-d2", Name: "guest", PrincipalType: "SQL_USER"},
		},
		Permissions: []storage.PermissionRecord{
			// guest has SELECT but lacks CONNECT in D2 -> logins without DB user must NOT gain access.
			{ID: "p-d2-g-sel", ServerID: ms.ID, DatabaseID: "g25-d2", PrincipalID: "d2-guest", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.ClosedGuest", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("snap g25-d2: %v", err)
	}

	rep, err := h.svc.GetServerAccessGovernance(ms.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	byID := map[string]AccessAccountSummary{}
	for _, a := range rep.Accounts {
		byID[a.Principal.ID] = a
	}

	// G25.1 QueryTargetAccess strips GRANTs shadowed by DENY (and keeps DENY), splits db_datawriter on DENY DELETE, bypasses DENY for sysadmin.
	ta, err := h.svc.QueryTargetAccess(ms.ID, "D1", "dbo.T1")
	if err != nil {
		t.Fatalf("QueryTargetAccess D1/dbo.T1: %v", err)
	}
	for _, e := range ta.Entries {
		isDeny := strings.Contains(strings.ToUpper(e.Permission.State), "DENY")
		if e.Principal.Name == "denied_rdr" && !isDeny {
			t.Fatalf("G25.1 denied_rdr must NOT keep GRANT SELECT in QueryTargetAccess: %+v", e)
		}
		if e.Principal.Name == "sel_all_deny" && !isDeny {
			t.Fatalf("G25.1 sel_all_deny must NOT keep SELECT ALL USER SECURABLES GRANT in QueryTargetAccess: %+v", e)
		}
		if e.Principal.Name == "blocked_login" && !isDeny {
			t.Fatalf("G25.1 blocked_login (DENY CONNECT SQL) must NOT keep GRANT in QueryTargetAccess: %+v", e)
		}
		if e.Principal.Name == "denied_del" && !isDeny && strings.Contains(strings.ToUpper(e.Permission.PermissionName), "DELETE") {
			t.Fatalf("G25.1 denied_del must drop DELETE from db_datawriter GRANT: %+v", e)
		}
	}
	foundDeniedRdrDeny := false
	foundDeniedDelInsUpd := false
	foundSAGrant := false
	for _, e := range ta.Entries {
		if e.Principal.Name == "denied_rdr" && e.Permission.State == "DENY" {
			foundDeniedRdrDeny = true
		}
		if e.Principal.Name == "denied_del" && e.Permission.State == "GRANT" && strings.Contains(e.Permission.PermissionName, "INSERT") && strings.Contains(e.Permission.PermissionName, "UPDATE") {
			foundDeniedDelInsUpd = true
		}
		if e.Principal.Name == "sa_u" && e.Permission.State == "GRANT" {
			foundSAGrant = true
		}
	}
	if !foundDeniedRdrDeny || !foundDeniedDelInsUpd || !foundSAGrant {
		t.Fatalf("G25.1 missing expected rows: deny=%v insUpd=%v sa=%v entries=%+v", foundDeniedRdrDeny, foundDeniedDelInsUpd, foundSAGrant, ta.Entries)
	}

	// G25.2 DENY CONNECT SQL -> no_login (not write), sysadmin unaffected.
	if nl := byID["l-nologin"]; nl.AccessLevel != "no_login" || !nl.LoginBlocked || nl.DatabaseLevels["D1"] != "no_login" {
		t.Fatalf("G25.2 blocked_login expected no_login & LoginBlocked=true, got %+v", nl)
	}
	if sa := byID["l-sa"]; sa.AccessLevel != "admin" || sa.LoginBlocked {
		t.Fatalf("G25.2 sysadmin must remain admin despite DENY CONNECT SQL, got %+v", sa)
	}

	// G25.3 guest applies ONLY to logins without a DB user in D1 (where guest has CONNECT), never in D2 (no CONNECT).
	if out := byID["l-outside"]; out.DatabaseLevels["D1"] != "read" || out.DatabaseLevels["D2"] != "" {
		t.Fatalf("G25.3 outside_login expected D1=read and no D2 via guest, got %+v", out)
	}
	if hu := byID["l-hasuser"]; hu.DatabaseLevels["D1"] != "" {
		t.Fatalf("G25.3 hasuser_login with own DB user must NOT inherit guest, got %+v", hu)
	}
	taGuest, err := h.svc.QueryTargetAccess(ms.ID, "D1", "dbo.GuestTbl")
	if err != nil {
		t.Fatalf("QueryTargetAccess GuestTbl: %v", err)
	}
	foundOutsideViaGuest := false
	for _, e := range taGuest.Entries {
		if e.Principal.Name == "hasuser_login" {
			t.Fatalf("G25.3 hasuser_login must not appear on GuestTbl via guest: %+v", e)
		}
		if e.Principal.Name == "outside_login" && e.ViaRole == "guest" {
			foundOutsideViaGuest = true
		}
	}
	if !foundOutsideViaGuest {
		t.Fatalf("G25.3 outside_login missing from QueryTargetAccess(GuestTbl) via guest: %+v", taGuest.Entries)
	}

	// G25.4 Fixed DB role rows themselves must not say "none".
	if got := byID["d1-dw"].AccessLevel; got != "write" {
		t.Fatalf("G25.4 db_datawriter role row expected write, got %q", got)
	}
	if got := byID["d1-dr"].AccessLevel; got != "read" {
		t.Fatalf("G25.4 db_datareader role row expected read, got %q", got)
	}
	if got := byID["d1-ddl"].AccessLevel; got != "write" {
		t.Fatalf("G25.4 db_ddladmin role row expected write, got %q", got)
	}
	if got := byID["d1-denyr"].AccessLevel; got != "deny_only" {
		t.Fatalf("G25.4 db_denydatareader role row expected deny_only, got %q", got)
	}
}

func TestG26PostgresCreateUsageAndAssumablePowerfulRoles(t *testing.T) {
	// G26.1: bare CREATE is write, CREATE ROLE/USER/DATABASE/TABLESPACE remain admin.
	if got := classifyPermissionCategory("GRANT", "CREATE"); got != "write" {
		t.Fatalf("G26.1 bare CREATE expected write, got %q", got)
	}
	for _, perm := range []string{"CREATE ROLE", "CREATE USER", "CREATE DATABASE", "CREATE TABLESPACE"} {
		if got := classifyPermissionCategory("GRANT", perm); got != "admin" {
			t.Fatalf("G26.1 %q expected admin, got %q", perm, got)
		}
	}

	h := newTestHarness(t)
	ctx := context.Background()
	pg := storage.ServerRecord{ID: "srv-g26", Name: "PG-G26", Engine: storage.EnginePostgres, Host: "10.0.0.26", Port: 5432, AuthMode: storage.AuthPGPassword, LastScannedAt: "2026-12-25T00:00:00Z"}
	seedPR4Server(t, h, pg, []storage.DatabaseRecord{{ID: "g26-d1", ServerID: pg.ID, Name: "d1", State: "ONLINE", Accessible: true}},
		[]storage.PrincipalRecord{
			{ID: "pg-pub", ServerID: pg.ID, Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
			{ID: "pg-plain", ServerID: pg.ID, Name: "u_plain", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-nousage", ServerID: pg.ID, Name: "u_nousage", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-withusage", ServerID: pg.ID, Name: "u_withusage", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-noinh", ServerID: pg.ID, Name: "u_noinh", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":false}`},
			{ID: "pg-inhfalse-settrue", ServerID: pg.ID, Name: "u_set_true", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-inhfalse-setfalse", ServerID: pg.ID, Name: "u_set_false", PrincipalType: "LOGIN_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-prog", ServerID: pg.ID, Name: "pg_execute_server_program", PrincipalType: "GROUP_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-pwr", ServerID: pg.ID, Name: "r_powerful", PrincipalType: "GROUP_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-ro", ServerID: pg.ID, Name: "r_readonly", PrincipalType: "GROUP_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-empty", ServerID: pg.ID, Name: "r_empty", PrincipalType: "GROUP_ROLE", MetadataJSON: `{"inherit":true}`},
			{ID: "pg-sup", ServerID: pg.ID, Name: "postgres", PrincipalType: "LOGIN_ROLE", IsSuperuserOrSysadmin: true, MetadataJSON: `{"inherit":true}`},
		},
		[]storage.MembershipRecord{
			{ID: "m1", ServerID: pg.ID, MemberPrincipalID: "pg-noinh", RolePrincipalID: "pg-prog", MetadataJSON: `{"inherit":false,"set":true}`},
			{ID: "m2", ServerID: pg.ID, MemberPrincipalID: "pg-noinh", RolePrincipalID: "pg-ro", MetadataJSON: `{"inherit":false,"set":true}`},
			{ID: "m3", ServerID: pg.ID, MemberPrincipalID: "pg-noinh", RolePrincipalID: "pg-empty", MetadataJSON: `{"inherit":false,"set":true}`},
			{ID: "m4", ServerID: pg.ID, MemberPrincipalID: "pg-inhfalse-settrue", RolePrincipalID: "pg-pwr", MetadataJSON: `{"inherit":false,"set":true}`},
			{ID: "m5", ServerID: pg.ID, MemberPrincipalID: "pg-inhfalse-setfalse", RolePrincipalID: "pg-pwr", MetadataJSON: `{"inherit":false,"set":false}`},
		}, nil, nil)

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g26-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "o-priv", DatabaseID: "g26-d1", SchemaName: "priv", Name: "secret", ObjectType: "table"},
			{ID: "o-pub", DatabaseID: "g26-d1", SchemaName: "public", Name: "t1", ObjectType: "table"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "d-pub", ServerID: pg.ID, DatabaseID: "g26-d1", Name: "PUBLIC", PrincipalType: "PSEUDO_ROLE"},
			{ID: "d-nousage", ServerID: pg.ID, DatabaseID: "g26-d1", Name: "u_nousage", PrincipalType: "LOGIN_ROLE"},
			{ID: "d-withusage", ServerID: pg.ID, DatabaseID: "g26-d1", Name: "u_withusage", PrincipalType: "LOGIN_ROLE"},
			{ID: "d-pwr", ServerID: pg.ID, DatabaseID: "g26-d1", Name: "r_powerful", PrincipalType: "GROUP_ROLE"},
			{ID: "d-ro", ServerID: pg.ID, DatabaseID: "g26-d1", Name: "r_readonly", PrincipalType: "GROUP_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			// PG 14 default: PUBLIC has CREATE + USAGE on public.
			{ID: "p-pub-cre", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-pub", ScopeType: "SCHEMA", ObjectName: "public", PermissionName: "CREATE", State: "GRANT"},
			{ID: "p-pub-usg", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-pub", ScopeType: "SCHEMA", ObjectName: "public", PermissionName: "USAGE", State: "GRANT"},
			// SELECT on priv.secret without USAGE on priv.
			{ID: "p-nu-sel", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-nousage", ScopeType: "TABLE", ObjectName: "priv.secret", PermissionName: "SELECT", State: "GRANT"},
			// SELECT on priv.secret WITH USAGE on priv.
			{ID: "p-wu-usg", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-withusage", ScopeType: "SCHEMA", ObjectName: "priv", PermissionName: "USAGE", State: "GRANT"},
			{ID: "p-wu-sel", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-withusage", ScopeType: "TABLE", ObjectName: "priv.secret", PermissionName: "SELECT", State: "GRANT"},
			// r_powerful writes public.t1; r_readonly only reads public.t1.
			{ID: "p-pwr-ins", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-pwr", ScopeType: "TABLE", ObjectName: "public.t1", PermissionName: "INSERT", State: "GRANT"},
			{ID: "p-ro-sel", ServerID: pg.ID, DatabaseID: "g26-d1", PrincipalID: "d-ro", ScopeType: "TABLE", ObjectName: "public.t1", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("snap g26-d1: %v", err)
	}

	rep, err := h.svc.GetServerAccessGovernance(pg.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	byID := map[string]AccessAccountSummary{}
	for _, a := range rep.Accounts {
		byID[a.Principal.ID] = a
	}

	// PG 14 PUBLIC CREATE must classify u_plain as write, NOT admin.
	if got := byID["pg-plain"].AccessLevel; got != "write" {
		t.Fatalf("G26.1 PG14 PUBLIC CREATE expected u_plain=write (not admin), got %q", got)
	}
	// G26.2 SELECT on priv.secret without schema USAGE must NOT grant read (even on d1 where PUBLIC has CREATE on public,
	// test a separate schema-only case directly on a PG 16-style DB).
	if got := byID["pg-nousage"].AccessLevel; got == "read" || got == "admin" {
		t.Fatalf("G26.2 u_nousage lacking USAGE on schema priv must not get read/admin, got %+v", byID["pg-nousage"])
	}
	// Also test on a PG 16-style DB without PUBLIC CREATE so u_nousage must be exactly "none".
	pg16 := storage.ServerRecord{ID: "srv-g26-16", Name: "PG-16-USG", Engine: storage.EnginePostgres, Host: "10.0.0.27", Port: 5432, AuthMode: storage.AuthPGPassword, LastScannedAt: "2026-12-25T00:00:00Z"}
	seedPR4Server(t, h, pg16, []storage.DatabaseRecord{{ID: "g26-16-d1", ServerID: pg16.ID, Name: "d1", State: "ONLINE", Accessible: true}},
		[]storage.PrincipalRecord{
			{ID: "pg16-nu", ServerID: pg16.ID, Name: "u_nousage", PrincipalType: "LOGIN_ROLE"},
			{ID: "pg16-wu", ServerID: pg16.ID, Name: "u_withusage", PrincipalType: "LOGIN_ROLE"},
		}, nil, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g26-16-d1", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "o16-priv", DatabaseID: "g26-16-d1", SchemaName: "priv", Name: "secret", ObjectType: "table"}},
		Principals: []storage.PrincipalRecord{
			{ID: "d16-nu", ServerID: pg16.ID, DatabaseID: "g26-16-d1", Name: "u_nousage", PrincipalType: "LOGIN_ROLE"},
			{ID: "d16-wu", ServerID: pg16.ID, DatabaseID: "g26-16-d1", Name: "u_withusage", PrincipalType: "LOGIN_ROLE"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "p16-nu-sel", ServerID: pg16.ID, DatabaseID: "g26-16-d1", PrincipalID: "d16-nu", ScopeType: "TABLE", ObjectName: "priv.secret", PermissionName: "SELECT", State: "GRANT"},
			{ID: "p16-wu-usg", ServerID: pg16.ID, DatabaseID: "g26-16-d1", PrincipalID: "d16-wu", ScopeType: "SCHEMA", ObjectName: "priv", PermissionName: "USAGE", State: "GRANT"},
			{ID: "p16-wu-sel", ServerID: pg16.ID, DatabaseID: "g26-16-d1", PrincipalID: "d16-wu", ScopeType: "TABLE", ObjectName: "priv.secret", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("snap g26-16-d1: %v", err)
	}
	rep16, err := h.svc.GetServerAccessGovernance(pg16.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance pg16: %v", err)
	}
	for _, a := range rep16.Accounts {
		if a.Principal.ID == "pg16-nu" && a.AccessLevel != "none" {
			t.Fatalf("G26.2 PG16 u_nousage lacking schema USAGE expected none, got %+v", a)
		}
		if a.Principal.ID == "pg16-wu" && a.AccessLevel != "read" {
			t.Fatalf("G26.2 PG16 u_withusage with schema USAGE expected read, got %+v", a)
		}
	}
	if got := byID["pg-withusage"].AccessLevel; got != "write" && got != "read" {
		// note: u_withusage also gets PUBLIC CREATE on public (write) -> check QueryTargetAccess specifically for priv.secret!
		t.Fatalf("G26.2 u_withusage unexpected level: %+v", byID["pg-withusage"])
	}
	taPriv, err := h.svc.QueryTargetAccess(pg.ID, "d1", "priv.secret")
	if err != nil {
		t.Fatalf("QueryTargetAccess priv.secret: %v", err)
	}
	foundWithUsage, foundSup := false, false
	for _, e := range taPriv.Entries {
		if e.Principal.Name == "u_nousage" {
			t.Fatalf("G26.2 u_nousage lacking schema USAGE must NOT appear in QueryTargetAccess(priv.secret): %+v", e)
		}
		if e.Principal.Name == "u_withusage" {
			foundWithUsage = true
		}
		if e.Principal.Name == "postgres" {
			foundSup = true
		}
	}
	if !foundWithUsage || !foundSup {
		t.Fatalf("G26.2 missing u_withusage(%v) or postgres(%v) on priv.secret", foundWithUsage, foundSup)
	}

	// G26.3 NOINHERIT / set=true assumable powerful roles.
	noinh := byID["pg-noinh"]
	if strings.Join(noinh.AssumableRoles, ",") != "pg_execute_server_program" {
		t.Fatalf("G26.3 u_noinh expected assumable=[pg_execute_server_program] (not r_readonly or r_empty), got %+v", noinh.AssumableRoles)
	}
	setTrue := byID["pg-inhfalse-settrue"]
	if strings.Join(setTrue.AssumableRoles, ",") != "r_powerful" {
		t.Fatalf("G26.3 u_set_true expected assumable=[r_powerful], got %+v", setTrue.AssumableRoles)
	}
	if len(byID["pg-inhfalse-setfalse"].AssumableRoles) != 0 {
		t.Fatalf("G26.3 u_set_false (set=false) must have no assumable roles, got %+v", byID["pg-inhfalse-setfalse"].AssumableRoles)
	}

	// Verify reports.BuildReportPreview surfaces assumable_powerful_role risk.
	evalAccess, err := h.svc.evaluateServerAccessForReport(ctx, pg.ID)
	if err != nil {
		t.Fatalf("evaluateServerAccessForReport: %v", err)
	}
	prev := reports.BuildReportPreview(reports.Dataset{
		Servers:         []storage.ServerRecord{pg},
		Databases:       []storage.DatabaseRecord{{ID: "g26-d1", ServerID: pg.ID, Name: "d1", State: "ONLINE", Accessible: true}},
		EvaluatedAccess: evalAccess,
	}, reports.ReportRequest{
		Scope:    reports.ReportScope{Mode: reports.ScopeAll},
		Sections: reports.ReportSections{AccessRisks: true},
	})
	foundAssumableRisk := false
	for _, rr := range prev.Data.AccessRisks {
		if rr.PrincipalName == "u_noinh" && rr.RiskCode == "assumable_powerful_role" && strings.Contains(rr.Detail, "pg_execute_server_program") {
			foundAssumableRisk = true
		}
	}
	if !foundAssumableRisk {
		t.Fatalf("G26.3 expected assumable_powerful_role risk for u_noinh, got %+v", prev.Data.AccessRisks)
	}
}

func TestG27MySQLPartialRevokesEvalAndTargetAccess(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	my := storage.ServerRecord{ID: "srv-g27", Name: "MY-G27", Engine: storage.EngineMySQL, Host: "10.0.0.27", Port: 3306, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-25T00:00:00Z"}
	dbs := []storage.DatabaseRecord{
		{ID: "my27-hr", ServerID: my.ID, Name: "hr", State: "ONLINE", Accessible: true},
		{ID: "my27-sales", ServerID: my.ID, Name: "sales", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, my, dbs, []storage.PrincipalRecord{
		{ID: "my-app", ServerID: my.ID, Name: "app_ro@%", PrincipalType: "MYSQL_USER"},
	}, nil, []storage.PermissionRecord{
		{ID: "p-srv-sel", ServerID: my.ID, PrincipalID: "my-app", ScopeType: "SERVER", ObjectName: "*", PermissionName: "SELECT", State: "GRANT"},
		{ID: "p-rev-hr", ServerID: my.ID, PrincipalID: "my-app", ScopeType: "DATABASE", ObjectName: "hr", PermissionName: "SELECT", State: "DENY"},
	}, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "my27-hr", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "hr-emp", DatabaseID: "my27-hr", Name: "employees", ObjectType: "table"}},
	}); err != nil {
		t.Fatalf("snap hr: %v", err)
	}

	rep, err := h.svc.GetServerAccessGovernance(my.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	var app AccessAccountSummary
	for _, a := range rep.Accounts {
		if a.Principal.ID == "my-app" {
			app = a
		}
	}
	if app.DatabaseLevels["sales"] != "read" || app.DatabaseLevels["hr"] != "deny_only" {
		t.Fatalf("G27 expected sales=read hr=deny_only, got %+v", app.DatabaseLevels)
	}
	ta, err := h.svc.QueryTargetAccess(my.ID, "hr", "employees")
	if err != nil {
		t.Fatalf("QueryTargetAccess hr/employees: %v", err)
	}
	for _, e := range ta.Entries {
		if e.Principal.Name == "app_ro@%" && e.Permission.State == "GRANT" {
			t.Fatalf("G27 partial revoke on hr must strip SERVER SELECT GRANT in QueryTargetAccess: %+v", e)
		}
	}
}

func TestG29PerDatabaseLevelsOnAccountSummary(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()
	ms := storage.ServerRecord{ID: "srv-g29", Name: "SQL-G29", Engine: storage.EngineMSSQL, Host: "10.0.0.29", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-25T00:00:00Z"}
	dbs := []storage.DatabaseRecord{
		{ID: "g29-d1", ServerID: ms.ID, Name: "D1", State: "ONLINE", Accessible: true},
		{ID: "g29-d2", ServerID: ms.ID, Name: "D2", State: "ONLINE", Accessible: true},
		{ID: "g29-d3", ServerID: ms.ID, Name: "D3", State: "ONLINE", Accessible: true},
	}
	seedPR4Server(t, h, ms, dbs, []storage.PrincipalRecord{
		{ID: "l-own", ServerID: ms.ID, Name: "owner_d1", PrincipalType: "SQL_LOGIN", MetadataJSON: `{"sid":"0x2901"}`},
	}, nil, nil, nil)
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g29-d1", storage.DatabaseSnapshot{
		Principals:  []storage.PrincipalRecord{{ID: "d1-u", ServerID: ms.ID, DatabaseID: "g29-d1", Name: "owner_d1", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2901"}`}, {ID: "d1-o", ServerID: ms.ID, DatabaseID: "g29-d1", Name: "db_owner", PrincipalType: "DATABASE_ROLE"}},
		Memberships: []storage.MembershipRecord{{ID: "m1", ServerID: ms.ID, DatabaseID: "g29-d1", MemberPrincipalID: "d1-u", RolePrincipalID: "d1-o"}},
	}); err != nil {
		t.Fatalf("d1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g29-d2", storage.DatabaseSnapshot{
		Principals:  []storage.PrincipalRecord{{ID: "d2-u", ServerID: ms.ID, DatabaseID: "g29-d2", Name: "owner_d1", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2901"}`}, {ID: "d2-r", ServerID: ms.ID, DatabaseID: "g29-d2", Name: "db_datareader", PrincipalType: "DATABASE_ROLE"}},
		Memberships: []storage.MembershipRecord{{ID: "m2", ServerID: ms.ID, DatabaseID: "g29-d2", MemberPrincipalID: "d2-u", RolePrincipalID: "d2-r"}},
	}); err != nil {
		t.Fatalf("d2: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "g29-d3", storage.DatabaseSnapshot{
		Principals: []storage.PrincipalRecord{{ID: "d3-u", ServerID: ms.ID, DatabaseID: "g29-d3", Name: "owner_d1", PrincipalType: "SQL_USER", MetadataJSON: `{"sid":"0x2901"}`}},
	}); err != nil {
		t.Fatalf("d3: %v", err)
	}
	rep, err := h.svc.GetServerAccessGovernance(ms.ID)
	if err != nil {
		t.Fatalf("GetServerAccessGovernance: %v", err)
	}
	for _, a := range rep.Accounts {
		if a.Principal.ID == "l-own" {
			if a.AccessLevel != "admin" || a.DatabaseLevels["D1"] != "admin" || a.DatabaseLevels["D2"] != "read" || a.DatabaseLevels["D3"] != "" {
				t.Fatalf("G29 expected D1=admin D2=read D3 absent, got level=%q map=%+v", a.AccessLevel, a.DatabaseLevels)
			}
			return
		}
	}
	t.Fatal("G29 l-own not found")
}
