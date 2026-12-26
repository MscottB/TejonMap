package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/reports"
	"tejonmap/internal/scanner/mssql"
	"tejonmap/internal/scanner/mysql"
	"tejonmap/internal/scanner/postgres"
	"tejonmap/internal/storage"
)

func TestLivePR5AccessGovernanceDocker(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEJONMAP_PR5_LIVE")) != "1" {
		t.Skip("set TEJONMAP_PR5_LIVE=1 to run live Docker PR 5 verification")
	}

	mssqlPW := os.Getenv("PR5_MSSQL_PW")
	pg14PW := os.Getenv("PR5_PG14_PW")
	pg16PW := os.Getenv("PR5_PG16_PW")
	mysqlPW := os.Getenv("PR5_MYSQL_PW")
	if mssqlPW == "" || pg14PW == "" || pg16PW == "" || mysqlPW == "" {
		t.Fatal("PR5_MSSQL_PW, PR5_PG14_PW, PR5_PG16_PW, and PR5_MYSQL_PW must be set when TEJONMAP_PR5_LIVE=1")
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
				Reason:                 "PR 5 temporary Docker access verification",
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

	findOne := func(t *testing.T, rep AccessGovernanceReport, name, dbName string, caseSensitive bool) AccessAccountSummary {
		t.Helper()
		for _, a := range rep.Accounts {
			match := strings.EqualFold(a.Principal.Name, name)
			if caseSensitive {
				match = a.Principal.Name == name
			}
			if !match {
				continue
			}
			if dbName == "*" || strings.EqualFold(a.DatabaseName, dbName) {
				return a
			}
		}
		t.Fatalf("account %q (db=%q) not found (total=%d)", name, dbName, len(rep.Accounts))
		return AccessAccountSummary{}
	}

	t.Run("mssql", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:            "PR5-MSSQL-TMP",
			Engine:          storage.EngineMSSQL,
			Host:            "127.0.0.1",
			Port:            14336,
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

		// G24: schema owner u_sch_owner and explicit object owner u_obj_owner -> admin (CONTROL).
		if got := findOne(t, rep, "u_sch_owner", "D1", false); got.AccessLevel != "admin" {
			t.Fatalf("G24 MSSQL u_sch_owner expected admin, got %+v", got)
		}
		if got := findOne(t, rep, "u_obj_owner", "D1", false); got.AccessLevel != "admin" {
			t.Fatalf("G24 MSSQL u_obj_owner expected admin, got %+v", got)
		}
		taSch, err := h.svc.QueryTargetAccess(srvID, "D1", "sales.Orders")
		if err != nil {
			t.Fatalf("QueryTargetAccess sales.Orders: %v", err)
		}
		foundSchOwner := false
		for _, e := range taSch.Entries {
			if strings.EqualFold(e.Principal.Name, "u_sch_owner") && strings.EqualFold(e.Permission.PermissionName, "CONTROL") {
				foundSchOwner = true
			}
		}
		if !foundSchOwner {
			t.Fatalf("G24 MSSQL u_sch_owner missing CONTROL on sales.Orders: %+v", taSch.Entries)
		}

		// G25.1: l_denied_rdr (db_datareader + DENY SELECT on dbo.T1) keeps DENY only in QueryTargetAccess.
		taT1, err := h.svc.QueryTargetAccess(srvID, "D1", "dbo.T1")
		if err != nil {
			t.Fatalf("QueryTargetAccess D1/dbo.T1: %v", err)
		}
		sawDeny := false
		for _, e := range taT1.Entries {
			if strings.EqualFold(e.Principal.Name, "l_denied_rdr") {
				if strings.Contains(strings.ToUpper(e.Permission.State), "DENY") {
					sawDeny = true
				} else {
					t.Fatalf("G25.1 MSSQL l_denied_rdr must not keep GRANT SELECT on dbo.T1: %+v", e)
				}
			}
		}
		if !sawDeny {
			t.Fatalf("G25.1 MSSQL l_denied_rdr DENY missing on dbo.T1: %+v", taT1.Entries)
		}

		// G25.2: l_nologin (db_datawriter + DENY CONNECT SQL) -> no_login.
		nl := findOne(t, rep, "l_nologin", "", false)
		if nl.AccessLevel != "no_login" || !nl.LoginBlocked {
			t.Fatalf("G25.2 MSSQL l_nologin expected no_login & LoginBlocked=true, got %+v", nl)
		}

		// G25.3: l_outside inherits guest in D1 (guest CONNECT enabled), not in D2.
		out := findOne(t, rep, "l_outside", "", false)
		if out.DatabaseLevels["D1"] != "read" || out.DatabaseLevels["D2"] != "" {
			t.Fatalf("G25.3 MSSQL l_outside expected D1=read and no D2, got %+v", out.DatabaseLevels)
		}

		// G25.4: db_datawriter role row reports write.
		dw := findOne(t, rep, "db_datawriter", "D1", false)
		if dw.AccessLevel != "write" {
			t.Fatalf("G25.4 MSSQL db_datawriter expected write, got %+v", dw)
		}

		// G29: l_owner_d1 is db_owner in D1 and db_datareader in D2.
		own := findOne(t, rep, "l_owner_d1", "", false)
		if own.DatabaseLevels["D1"] != "admin" || own.DatabaseLevels["D2"] != "read" {
			t.Fatalf("G29 MSSQL l_owner_d1 expected D1=admin D2=read, got %+v", own.DatabaseLevels)
		}
	})

	t.Run("postgres14", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:      "PR5-PG14-TMP",
			Engine:    storage.EnginePostgres,
			Host:      "127.0.0.1",
			Port:      15436,
			DefaultDB: "postgres",
			AuthMode:  storage.AuthPGPassword,
			Username:  "postgres",
			TLSMode:   storage.TLSDisable,
		}, pg14PW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(pg14): %v", err)
		}

		// G24: u_owner owns public.owned_tbl with relacl IS NULL -> write (not none) and table-level SELECT/INSERT via acldefault.
		owner := findOne(t, rep, "u_owner", "", true)
		if owner.AccessLevel != "write" {
			t.Fatalf("G24 PG14 u_owner expected write, got %+v", owner)
		}
		taOwned, err := h.svc.QueryTargetAccess(srvID, "d1", "public.owned_tbl")
		if err != nil {
			t.Fatalf("QueryTargetAccess d1/public.owned_tbl: %v", err)
		}
		sawSel, sawIns := false, false
		for _, e := range taOwned.Entries {
			if e.Principal.Name == "u_owner" && e.Permission.ScopeType == "TABLE" {
				if strings.EqualFold(e.Permission.PermissionName, "SELECT") {
					sawSel = true
				}
				if strings.EqualFold(e.Permission.PermissionName, "INSERT") {
					sawIns = true
				}
			}
		}
		if !sawSel || !sawIns {
			t.Fatalf("G24 PG14 u_owner missing default table SELECT(%v)/INSERT(%v) on public.owned_tbl: %+v", sawSel, sawIns, taOwned.Entries)
		}
		// G26.1: PG 14 default PUBLIC CREATE on public must make u_plain write (NOT admin).
		plain := findOne(t, rep, "u_plain", "", true)
		if plain.AccessLevel != "write" {
			t.Fatalf("G26.1 PG14 u_plain expected write (not admin), got %+v", plain)
		}
	})

	t.Run("postgres16", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:      "PR5-PG16-TMP",
			Engine:    storage.EnginePostgres,
			Host:      "127.0.0.1",
			Port:      15437,
			DefaultDB: "postgres",
			AuthMode:  storage.AuthPGPassword,
			Username:  "postgres",
			TLSMode:   storage.TLSDisable,
		}, pg16PW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(pg16): %v", err)
		}

		// G24: u_owner owns app.owned_tbl (relacl IS NULL) -> write.
		owner := findOne(t, rep, "u_owner", "", true)
		if owner.AccessLevel != "write" {
			t.Fatalf("G24 PG16 u_owner expected write, got %+v", owner)
		}

		// G26.2: u_nousage has SELECT on priv.secret without USAGE on priv -> none in both screens.
		nu := findOne(t, rep, "u_nousage", "", true)
		if nu.DatabaseLevels["d1"] != "" && nu.DatabaseLevels["d1"] != "none" {
			t.Fatalf("G26.2 PG16 u_nousage expected no effective access in d1, got %+v", nu)
		}
		taPriv, err := h.svc.QueryTargetAccess(srvID, "d1", "priv.secret")
		if err != nil {
			t.Fatalf("QueryTargetAccess d1/priv.secret: %v", err)
		}
		for _, e := range taPriv.Entries {
			if e.Principal.Name == "u_nousage" {
				t.Fatalf("G26.2 PG16 u_nousage must not appear on priv.secret without USAGE: %+v", e)
			}
		}

		// G26.3: NOINHERIT member of pg_execute_server_program & PG16 inherit=false,set=true member of r_powerful.
		noinh := findOne(t, rep, "u_noinh", "", true)
		if noinh.AccessLevel != "none" || !containsStr(noinh.AssumableRoles, "pg_execute_server_program") {
			t.Fatalf("G26.3 PG16 u_noinh expected none + assumable pg_execute_server_program, got %+v", noinh)
		}
		pg16Set := findOne(t, rep, "u_pg16_set", "", true)
		if pg16Set.AccessLevel != "none" || !containsStr(pg16Set.AssumableRoles, "r_powerful") {
			t.Fatalf("G26.3 PG16 u_pg16_set expected none + assumable r_powerful, got %+v", pg16Set)
		}
		evalAccess, err := h.svc.evaluateServerAccessForReport(context.Background(), srvID)
		if err != nil {
			t.Fatalf("evaluateServerAccessForReport: %v", err)
		}
		srvs, _ := h.store.ListServers(context.Background())
		dbs, _ := h.store.ListDatabases(context.Background(), srvID)
		prev := reports.BuildReportPreview(reports.Dataset{
			Servers:         srvs,
			Databases:       dbs,
			EvaluatedAccess: evalAccess,
		}, reports.ReportRequest{
			Scope:    reports.ReportScope{Mode: reports.ScopeAll},
			Sections: reports.ReportSections{AccessRisks: true},
		})
		sawNoInh, sawSetTrue := false, false
		for _, rr := range prev.Data.AccessRisks {
			if rr.RiskCode == "assumable_powerful_role" && rr.PrincipalName == "u_noinh" {
				sawNoInh = true
			}
			if rr.RiskCode == "assumable_powerful_role" && rr.PrincipalName == "u_pg16_set" {
				sawSetTrue = true
			}
		}
		if !sawNoInh || !sawSetTrue {
			t.Fatalf("G26.3 PG16 reports missing assumable risks (noinh=%v setTrue=%v): %+v", sawNoInh, sawSetTrue, prev.Data.AccessRisks)
		}
	})

	t.Run("mysql84", func(t *testing.T) {
		srvID := scanServer(t, SaveServerRequest{
			Name:      "PR5-MYSQL84-TMP",
			Engine:    storage.EngineMySQL,
			Host:      "127.0.0.1",
			Port:      13309,
			DefaultDB: "mysql",
			AuthMode:  storage.AuthSQL,
			Username:  "root",
			TLSMode:   storage.TLSDisable,
		}, mysqlPW)

		rep, err := h.svc.GetServerAccessGovernance(srvID)
		if err != nil {
			t.Fatalf("GetServerAccessGovernance(mysql84): %v", err)
		}

		// G27.1: app_ro@% has global SELECT with partial revoke on hr.
		appRo := findOne(t, rep, "app_ro@%", "", false)
		if appRo.DatabaseLevels["sales"] != "read" || appRo.DatabaseLevels["hr"] != "deny_only" {
			t.Fatalf("G27.1 MySQL 8.4 app_ro@%% expected sales=read hr=deny_only, got %+v", appRo.DatabaseLevels)
		}
		taHR, err := h.svc.QueryTargetAccess(srvID, "hr", "employees")
		if err != nil {
			t.Fatalf("QueryTargetAccess hr/employees: %v", err)
		}
		for _, e := range taHR.Entries {
			if e.Principal.Name == "app_ro@%" && !strings.Contains(strings.ToUpper(e.Permission.State), "DENY") {
				t.Fatalf("G27.1 MySQL 8.4 app_ro@%% must not keep GRANT SELECT on hr.employees: %+v", e)
			}
		}

		// G27.2: u_plain@% inherits mandatory role role_mand@% (SELECT on sales).
		plain := findOne(t, rep, "u_plain@%", "", false)
		if plain.DatabaseLevels["sales"] != "read" || !containsStr(plain.InheritedRoles, "role_mand@%") {
			t.Fatalf("G27.2 MySQL 8.4 u_plain@%% expected sales=read via role_mand@%%, got %+v", plain)
		}
	})
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
