package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/scanner/mssql"
	"tejonmap/internal/scanner/mysql"
	"tejonmap/internal/scanner/postgres"
	"tejonmap/internal/storage"
)

func TestLivePR4AccessGovernanceDocker(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEJONMAP_PR4_LIVE")) != "1" {
		t.Skip("set TEJONMAP_PR4_LIVE=1 to run live Docker PR 4 verification")
	}

	mssqlPW := os.Getenv("PR4_MSSQL_PW")
	pgPW := os.Getenv("PR4_PG_PW")
	mysqlPW := os.Getenv("PR4_MYSQL_PW")
	if mssqlPW == "" || pgPW == "" || mysqlPW == "" {
		t.Fatal("PR4_MSSQL_PW, PR4_PG_PW, and PR4_MYSQL_PW must be set when TEJONMAP_PR4_LIVE=1")
	}

	h := newTestHarness(t, mssql.New(), postgres.New(), mysql.New(storage.EngineMySQL))

	scanServer := func(t *testing.T, saveReq SaveServerRequest, pass string) string {
		t.Helper()
		srv, err := h.svc.SaveServer(saveReq)
		if err != nil {
			t.Fatalf("SaveServer(%s): %v", saveReq.Name, err)
		}
		rep, err := h.svc.TestAndAuditServer(srv.ID, pass)
		if err != nil {
			t.Fatalf("TestAndAuditServer(%s): %v", saveReq.Name, err)
		}
		if rep.Status == storage.AuditAmber {
			if _, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
				ServerID:               srv.ID,
				ConfirmServerName:      saveReq.Name,
				DurationMode:           AmberDuration24h,
				Reason:                 "PR 4 temporary Docker access governance verification",
				ResponsibilityAccepted: true,
			}); err != nil {
				t.Fatalf("GrantAmberOverride(%s): %v", saveReq.Name, err)
			}
		}
		runID, err := h.svc.StartScanWithOptions(StartScanRequest{
			ServerID:          srv.ID,
			EphemeralPassword: pass,
			LoadProfile:       ScanLoadProfileStandard,
			ForceFullScan:     true,
		})
		if err != nil {
			t.Fatalf("StartScanWithOptions(%s): %v", saveReq.Name, err)
		}
		done := waitForScanDoneByID(t, h, runID, 90*time.Second)
		t.Logf("%s scan: status=%s dbs=%d objs=%d routines=%d warnings=%v",
			saveReq.Name, done.Status, done.DBCount, done.ObjectCount, done.RoutineCount, done.Warnings)
		if done.Status != "completed" && done.Status != "partial" {
			t.Fatalf("%s scan failed: status=%s warnings=%v", saveReq.Name, done.Status, done.Warnings)
		}
		return srv.ID
	}

	findAccounts := func(t *testing.T, rep AccessGovernanceReport, name string, dbName string, caseSensitive bool) []AccessAccountSummary {
		t.Helper()
		var out []AccessAccountSummary
		for _, a := range rep.Accounts {
			matchName := strings.EqualFold(a.Principal.Name, name)
			if caseSensitive {
				matchName = a.Principal.Name == name
			}
			if !matchName {
				continue
			}
			if dbName == "*" || strings.EqualFold(a.DatabaseName, dbName) {
				out = append(out, a)
			}
		}
		return out
	}

	findOne := func(t *testing.T, rep AccessGovernanceReport, name string, dbName string, caseSensitive bool) AccessAccountSummary {
		t.Helper()
		got := findAccounts(t, rep, name, dbName, caseSensitive)
		if len(got) == 0 {
			t.Fatalf("account %q (db=%q) not found in report (total=%d)", name, dbName, len(rep.Accounts))
		}
		return got[0]
	}

	findDBLevel := func(t *testing.T, det PrincipalAccessDetail, dbName string) (PrincipalDatabaseAccess, bool) {
		t.Helper()
		for _, da := range det.DatabaseAccess {
			if strings.EqualFold(da.DatabaseName, dbName) {
				return da, true
			}
		}
		return PrincipalDatabaseAccess{}, false
	}

	t.Run("mssql", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:            "PR4-MSSQL-TMP",
			Engine:          storage.EngineMSSQL,
			Host:            "127.0.0.1",
			Port:            14335,
			DefaultDB:       "master",
			AuthMode:        storage.AuthSQL,
			Username:        "sa",
			TLSMode:         storage.TLSTrue,
			TrustServerCert: true,
		}, mssqlPW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(mssql): %v", err)
		}

		// F21: owner_d1 is db_owner in D1 and db_datareader in D2.
		ownerD1 := findOne(t, rep, "owner_d1", "", false)
		detOwner, err := h.svc.GetPrincipalAccessDetail(srvID, ownerD1.Principal.ID)
		if err != nil {
			t.Fatalf("detail owner_d1: %v", err)
		}
		d1, ok1 := findDBLevel(t, detOwner, "D1")
		d2, ok2 := findDBLevel(t, detOwner, "D2")
		if !ok1 || d1.AccessLevel != "admin" {
			t.Fatalf("F21 MSSQL owner_d1 expected D1 admin, got ok=%v %+v", ok1, d1)
		}
		if !ok2 || d2.AccessLevel != "read" {
			t.Fatalf("F21 MSSQL owner_d1 expected D2 read, got ok=%v %+v", ok2, d2)
		}

		// F22: deny_exec_u in D2 has DENY EXECUTE on dbo.Proc1 (no public user-table grants in D2);
		// role_plus_deny in D1 has GRANT INSERT via role + direct DENY INSERT.
		denyExec := findOne(t, rep, "deny_exec_u", "D2", false)
		if denyExec.AccessLevel != "deny_only" || denyExec.RoutineCount != 0 || denyExec.DenyCount < 1 || denyExec.ObjectCount > 1 {
			t.Fatalf("F22 MSSQL deny_exec_u mismatch: %+v", denyExec)
		}
		roleDeny := findOne(t, rep, "role_plus_deny", "D1", false)
		if roleDeny.AccessLevel == "write" || roleDeny.AccessLevel == "admin" {
			t.Fatalf("F22 MSSQL role_plus_deny expected suppressed write, got %+v", roleDeny)
		}

		// F23: ctrl_srv_u (CONTROL SERVER) -> admin in D1 and D2; pub_reader (via public) -> read in D1.
		ctrlSrv := findOne(t, rep, "ctrl_srv_u", "", false)
		detCtrl, err := h.svc.GetPrincipalAccessDetail(srvID, ctrlSrv.Principal.ID)
		if err != nil {
			t.Fatalf("detail ctrl_srv_u: %v", err)
		}
		cd1, okc1 := findDBLevel(t, detCtrl, "D1")
		cd2, okc2 := findDBLevel(t, detCtrl, "D2")
		if !okc1 || cd1.AccessLevel != "admin" || !okc2 || cd2.AccessLevel != "admin" {
			t.Fatalf("F23 MSSQL ctrl_srv_u expected admin in D1 & D2, got D1=(%v,%+v) D2=(%v,%+v)", okc1, cd1, okc2, cd2)
		}
		pubReader := findOne(t, rep, "pub_reader", "", false)
		detPub, err := h.svc.GetPrincipalAccessDetail(srvID, pubReader.Principal.ID)
		if err != nil {
			t.Fatalf("detail pub_reader: %v", err)
		}
		pd1, okp1 := findDBLevel(t, detPub, "D1")
		if !okp1 || pd1.AccessLevel != "read" {
			t.Fatalf("F23 MSSQL pub_reader expected read on D1 via public role, got ok=%v %+v", okp1, pd1)
		}

		// F24: sec_adm in securityadmin -> admin.
		secAdm := findOne(t, rep, "sec_adm", "", false)
		if secAdm.AccessLevel != "admin" {
			t.Fatalf("F24 MSSQL sec_adm expected admin, got %+v", secAdm)
		}

		// F26: login plain vs orphan DB users plain (WITHOUT LOGIN) in D1 and D2.
		plainLogin := findOne(t, rep, "plain", "", false)
		plainD1 := findOne(t, rep, "plain", "D1", false)
		plainD2 := findOne(t, rep, "plain", "D2", false)
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID:      srvID,
			PrincipalName: "plain",
			AssignedTo:    "Login Owner",
		}); err != nil {
			t.Fatalf("save login plain custody: %v", err)
		}
		consOrphan, err := h.svc.GetConsolidatedPrincipalAccessDetail(srvID, []string{plainD1.Principal.ID, plainD2.Principal.ID})
		if err != nil {
			t.Fatalf("consolidated orphan plain: %v", err)
		}
		if consOrphan.Account.Custody != nil {
			t.Fatalf("F26 MSSQL orphan plain must not inherit login custody, got %+v", consOrphan.Account.Custody)
		}
		if !strings.HasPrefix(consOrphan.Account.DatabaseName, "_dbuser") {
			t.Fatalf("F26 MSSQL orphan plain expected _dbuser scope, got %q", consOrphan.Account.DatabaseName)
		}
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID:      srvID,
			DatabaseName:  consOrphan.Account.DatabaseName,
			PrincipalName: "plain",
			AssignedTo:    "Orphan Owner",
		}); err != nil {
			t.Fatalf("save orphan plain custody: %v", err)
		}
		repAfter, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("reload mssql report: %v", err)
		}
		loginAfter := findOne(t, repAfter, "plain", "", false)
		orphanD1After := findOne(t, repAfter, "plain", "D1", false)
		if loginAfter.Custody == nil || loginAfter.Custody.AssignedTo != "Login Owner" || loginAfter.Principal.ID != plainLogin.Principal.ID {
			t.Fatalf("F26 MSSQL login plain custody corrupted: %+v", loginAfter)
		}
		if orphanD1After.Custody == nil || orphanD1After.Custody.AssignedTo != "Orphan Owner" {
			t.Fatalf("F26 MSSQL orphan plain custody missing after reload: %+v", orphanD1After)
		}

		// F27: sel_all_u in QueryTargetAccess for D1 / dbo.T1; QueryPrincipalAccess(owner_d1) includes SID-linked DB perms.
		ta, err := h.svc.QueryTargetAccess(srvID, "D1", "dbo.T1")
		if err != nil {
			t.Fatalf("QueryTargetAccess(D1, dbo.T1): %v", err)
		}
		foundSelAll := false
		for _, e := range ta.Entries {
			if strings.EqualFold(e.Principal.Name, "sel_all_u") && strings.EqualFold(e.Permission.PermissionName, "SELECT ALL USER SECURABLES") {
				foundSelAll = true
			}
		}
		if !foundSelAll {
			t.Fatalf("F27 MSSQL sel_all_u missing from QueryTargetAccess(D1, dbo.T1): %+v", ta.Entries)
		}
		pa, err := h.svc.QueryPrincipalAccess(ownerD1.Principal.ID)
		if err != nil {
			t.Fatalf("QueryPrincipalAccess(owner_d1): %v", err)
		}
		foundDBRole := false
		for _, r := range pa.InheritedRoles {
			if strings.EqualFold(r.Name, "db_owner") || strings.EqualFold(r.Name, "db_datareader") {
				foundDBRole = true
			}
		}
		if !foundDBRole {
			t.Fatalf("F27 MSSQL QueryPrincipalAccess(owner_d1) missing SID-linked DB roles: %+v", pa.InheritedRoles)
		}
	})

	t.Run("postgres", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:      "PR4-PG-TMP",
			Engine:    storage.EnginePostgres,
			Host:      "127.0.0.1",
			Port:      15435,
			DefaultDB: "postgres",
			AuthMode:  storage.AuthPGPassword,
			Username:  "postgres",
			TLSMode:   storage.TLSDisable,
		}, pgPW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(pg): %v", err)
		}

		// F23: postgres superuser admin across d1 and d2; plain_u gets read on d1 via PUBLIC.
		pgSup := findOne(t, rep, "postgres", "", true)
		detSup, err := h.svc.GetPrincipalAccessDetail(srvID, pgSup.Principal.ID)
		if err != nil {
			t.Fatalf("detail postgres: %v", err)
		}
		sd1, oks1 := findDBLevel(t, detSup, "d1")
		sd2, oks2 := findDBLevel(t, detSup, "d2")
		if !oks1 || sd1.AccessLevel != "admin" || !oks2 || sd2.AccessLevel != "admin" {
			t.Fatalf("F23 PG postgres superuser expected admin in d1 & d2, got d1=(%v,%+v) d2=(%v,%+v)", oks1, sd1, oks2, sd2)
		}
		plainU := findOne(t, rep, "plain_u", "", true)
		detPlainU, err := h.svc.GetPrincipalAccessDetail(srvID, plainU.Principal.ID)
		if err != nil {
			t.Fatalf("detail plain_u: %v", err)
		}
		pd1, okp1 := findDBLevel(t, detPlainU, "d1")
		if !okp1 || pd1.AccessLevel != "read" {
			t.Fatalf("F23 PG plain_u expected read on d1 via PUBLIC, got ok=%v %+v", okp1, pd1)
		}

		// F24: prog_u, cr_u, rls_u, repl_u -> admin.
		for _, roleName := range []string{"prog_u", "cr_u", "rls_u", "repl_u"} {
			acc := findOne(t, rep, roleName, "", true)
			if acc.AccessLevel != "admin" {
				t.Fatalf("F24 PG %s expected admin, got %+v", roleName, acc)
			}
		}

		// F25: "Alice" (read) vs "alice" (write) distinct + custody isolation.
		aliceUpper := findOne(t, rep, "Alice", "", true)
		aliceLower := findOne(t, rep, "alice", "", true)
		if aliceUpper.AccessLevel != "read" {
			t.Fatalf("F25 PG Alice expected read, got %+v", aliceUpper)
		}
		if aliceLower.AccessLevel != "write" {
			t.Fatalf("F25 PG alice expected write, got %+v", aliceLower)
		}
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID:      srvID,
			PrincipalName: "Alice",
			AssignedTo:    "Upper Team",
		}); err != nil {
			t.Fatalf("save custody Alice: %v", err)
		}
		repAfter, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("reload pg report: %v", err)
		}
		if got := findOne(t, repAfter, "Alice", "", true); got.Custody == nil || got.Custody.AssignedTo != "Upper Team" {
			t.Fatalf("F25 PG Alice custody missing: %+v", got)
		}
		if got := findOne(t, repAfter, "alice", "", true); got.Custody != nil {
			t.Fatalf("F25 PG alice leaked Alice custody: %+v", got)
		}

		// F27: NOINHERIT and PG16 WITH INHERIT FALSE must not inherit r_wr INSERT.
		for _, uName := range []string{"noinh_u", "inhfalse_u"} {
			acc := findOne(t, rep, uName, "", true)
			pa, err := h.svc.QueryPrincipalAccess(acc.Principal.ID)
			if err != nil {
				t.Fatalf("QueryPrincipalAccess(%s): %v", uName, err)
			}
			for _, perm := range pa.Permissions {
				if strings.EqualFold(perm.PermissionName, "INSERT") && strings.Contains(strings.ToLower(perm.ObjectName), "t1") {
					t.Fatalf("F27 PG %s must not inherit INSERT on t1: %+v", uName, pa.Permissions)
				}
			}
		}
	})

	t.Run("mysql", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:      "PR4-MYSQL-TMP",
			Engine:    storage.EngineMySQL,
			Host:      "127.0.0.1",
			Port:      13308,
			DefaultDB: "mysql",
			AuthMode:  storage.AuthSQL,
			Username:  "root",
			TLSMode:   storage.TLSDisable,
		}, mysqlPW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(mysql): %v", err)
		}

		// F23: glob_ro@% read in d1 & d2; glob_all@% admin in d1 & d2.
		globRO := findOne(t, rep, "glob_ro@%", "", true)
		detRO, err := h.svc.GetPrincipalAccessDetail(srvID, globRO.Principal.ID)
		if err != nil {
			t.Fatalf("detail glob_ro: %v", err)
		}
		rd1, okr1 := findDBLevel(t, detRO, "d1")
		rd2, okr2 := findDBLevel(t, detRO, "d2")
		if !okr1 || rd1.AccessLevel != "read" || !okr2 || rd2.AccessLevel != "read" {
			t.Fatalf("F23 MySQL glob_ro expected read in d1 & d2, got d1=(%v,%+v) d2=(%v,%+v)", okr1, rd1, okr2, rd2)
		}

		globAll := findOne(t, rep, "glob_all@%", "", true)
		detAll, err := h.svc.GetPrincipalAccessDetail(srvID, globAll.Principal.ID)
		if err != nil {
			t.Fatalf("detail glob_all: %v", err)
		}
		ad1, oka1 := findDBLevel(t, detAll, "d1")
		ad2, oka2 := findDBLevel(t, detAll, "d2")
		if !oka1 || ad1.AccessLevel != "admin" || !oka2 || ad2.AccessLevel != "admin" {
			t.Fatalf("F23 MySQL glob_all expected admin in d1 & d2, got d1=(%v,%+v) d2=(%v,%+v)", oka1, ad1, oka2, ad2)
		}

		// F25: Alice@% (read) vs alice@% (write) distinct + custody isolation.
		aliceU := findOne(t, rep, "Alice@%", "", true)
		aliceL := findOne(t, rep, "alice@%", "", true)
		if aliceU.AccessLevel != "read" {
			t.Fatalf("F25 MySQL Alice@%% expected read, got %+v", aliceU)
		}
		if aliceL.AccessLevel != "write" {
			t.Fatalf("F25 MySQL alice@%% expected write, got %+v", aliceL)
		}
		if _, err := h.svc.SavePrincipalCustody(SavePrincipalCustodyRequest{
			ServerID:      srvID,
			PrincipalName: "Alice@%",
			AssignedTo:    "MySQL Upper Team",
		}); err != nil {
			t.Fatalf("save custody Alice@%%: %v", err)
		}
		repAfter, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("reload mysql report: %v", err)
		}
		if got := findOne(t, repAfter, "Alice@%", "", true); got.Custody == nil || got.Custody.AssignedTo != "MySQL Upper Team" {
			t.Fatalf("F25 MySQL Alice@%% custody missing: %+v", got)
		}
		if got := findOne(t, repAfter, "alice@%", "", true); got.Custody != nil {
			t.Fatalf("F25 MySQL alice@%% leaked Alice@%% custody: %+v", got)
		}

		// F27: role_adm@% (CREATE ROLE, DROP ROLE, BINLOG_ADMIN) -> admin.
		roleAdm := findOne(t, rep, "role_adm@%", "", true)
		if roleAdm.AccessLevel != "admin" {
			t.Fatalf("F27 MySQL role_adm@%% expected admin, got %+v", roleAdm)
		}
	})
}
