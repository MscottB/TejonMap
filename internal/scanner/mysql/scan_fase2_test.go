package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestScanServerSecurityFullWithRolesAndWildcards(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM information_schema\.SCHEMATA`).
		WillReturnRows(sqlmock.NewRows([]string{"name", "collation", "charset", "size"}).
			AddRow("app_prod", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0).
			AddRow("app_desa", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0).
			AddRow("billing", "utf8mb4_0900_ai_ci", "utf8mb4", 0.0))

	mock.ExpectQuery(`FROM information_schema\.TABLES`).
		WillReturnRows(sqlmock.NewRows([]string{"schema", "size"}).
			AddRow("app_prod", 12.5).
			AddRow("app_desa", 4.0).
			AddRow("billing", 8.0))

	userCols := []string{
		"User", "Host", "Super", "Grant", "Locked", "IsRole",
		"Sel", "Ins", "Upd", "Del", "Cre", "Drp", "Alt", "Exe",
		"Proc", "ShowV", "Trg", "Evt", "CreR", "AltR",
		"File", "Reload", "Shut", "Ref", "Idx", "Tmp", "Lock",
		"RepS", "RepC", "CreV", "CreU", "ShowDB",
		"CreTS", "CreRole", "DrpRole", "DelHist",
	}
	mock.ExpectQuery(`FROM mysql\.user`).
		WillReturnRows(sqlmock.NewRows(userCols).
			AddRow("root", "localhost", "Y", "Y", "N", "N", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "Y", "N").
			AddRow("role_readers", "%", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N").
			AddRow("analyst", "10.0.%", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N"))

	mock.ExpectQuery(`FROM mysql\.role_edges`).
		WillReturnRows(sqlmock.NewRows([]string{"fu", "fh", "tu", "th"}).
			AddRow("role_readers", "%", "analyst", "10.0.%"))

	mock.ExpectQuery(`@@mandatory_roles`).
		WillReturnRows(sqlmock.NewRows([]string{"mr"}).AddRow(""))

	mock.ExpectQuery(`FROM mysql\.global_grants`).
		WillReturnRows(sqlmock.NewRows([]string{"u", "h", "p", "g"}).
			AddRow("analyst", "10.0.%", "BACKUP_ADMIN", "N"))

	mock.ExpectQuery(`FROM mysql\.proxies_priv`).
		WillReturnRows(sqlmock.NewRows([]string{"h", "u", "ph", "pu", "g"}).
			AddRow("localhost", "root", "", "", 1))

	dbCols := []string{
		"Host", "Db", "User",
		"Sel", "Ins", "Upd", "Del", "Cre", "Drp", "Alt", "Exe",
		"Gnt", "Trg", "Evt", "CVw", "SVw", "CRt", "ARt",
		"Ref", "Idx", "Tmp", "Lock",
	}
	mock.ExpectQuery(`FROM mysql\.db`).
		WillReturnRows(sqlmock.NewRows(dbCols).
			AddRow("%", "app_%", "role_readers", "Y", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "N", "Y", "N", "N", "N", "N", "N", "N"))

	mock.ExpectQuery(`User_attributes`).
		WillReturnRows(sqlmock.NewRows([]string{"u", "h", "r"}))

	mock.ExpectQuery(`FROM information_schema\.PROCESSLIST`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user", "host", "db", "cmd", "state"}))

	// Activity: performance_schema ON + 1 routine stat + 1 scheduled event.
	mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("1"))
	mock.ExpectQuery(`SHOW GLOBAL STATUS LIKE 'Uptime'`).
		WillReturnRows(sqlmock.NewRows([]string{"Variable_name", "Value"}).AddRow("Uptime", "86400"))
	mock.ExpectQuery(`FROM performance_schema\.events_statements_summary_by_program`).
		WillReturnRows(sqlmock.NewRows([]string{"schema", "name", "cnt"}).
			AddRow("app_prod", "sp_nightly_sync", int64(24)))
	mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("ON"))
	mock.ExpectQuery(`FROM information_schema\.EVENTS`).
		WillReturnRows(sqlmock.NewRows([]string{"s", "n", "st", "et", "iv", "if", "le", "def"}).
			AddRow("app_prod", "ev_nightly", "ENABLED", "RECURRING", "1", "DAY", "2026-12-10 03:00:00", "CALL `sp_nightly_sync`();"))

	sc := newWithOpener(storage.EngineMySQL, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	sc.now = func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) }

	meta, err := sc.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-my", Host: "db.local", Username: "tejonmap_ro"})
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	if len(meta.Principals) != 3 {
		t.Fatalf("expected 3 principals, got %d", len(meta.Principals))
	}
	roleFound := false
	for _, p := range meta.Principals {
		if p.Name == "role_readers@%" && p.PrincipalType == "MYSQL_ROLE" {
			roleFound = true
		}
	}
	if !roleFound {
		t.Fatalf("expected role_readers@%% to be promoted to MYSQL_ROLE, got %+v", meta.Principals)
	}
	if len(meta.Memberships) != 1 {
		t.Fatalf("expected 1 role membership, got %d", len(meta.Memberships))
	}
	// Wildcard "app_%" must expand to app_prod and app_desa (2 DBs * 2 grants = 4 DB permissions).
	dbPermDBs := map[string]bool{}
	for _, perm := range meta.Permissions {
		if perm.ScopeType == "DATABASE" {
			dbPermDBs[perm.ObjectName] = true
		}
	}
	if !dbPermDBs["app_prod"] || !dbPermDBs["app_desa"] || dbPermDBs["billing"] {
		t.Fatalf("unexpected wildcard DB grant expansion: %+v", dbPermDBs)
	}

	// Activity stats: 1 routine + 1 scheduled event + 1 job_step external link.
	if len(meta.Activity) != 2 {
		t.Fatalf("expected 2 activity rows (routine + event), got %+v", meta.Activity)
	}
	if len(meta.ExternalLinks) != 1 || meta.ExternalLinks[0].LinkType != "job_step" || meta.ExternalLinks[0].Provider != "mysql_event" {
		t.Fatalf("expected 1 mysql_event job_step link, got %+v", meta.ExternalLinks)
	}
	if notes := strings.Join(meta.ActivityNotes["job"], ","); !strings.Contains(notes, "mysql_events_no_error_history") {
		t.Fatalf("expected mysql_events_no_error_history caveat note, got %v", meta.ActivityNotes["job"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestScanActivityPerfSchemaOffAndDeniedFallback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SELECT CAST\(@@performance_schema AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"ps"}).AddRow("OFF"))
	mock.ExpectQuery(`SELECT CAST\(@@event_scheduler AS CHAR\)`).
		WillReturnRows(sqlmock.NewRows([]string{"es"}).AddRow("OFF"))
	mock.ExpectQuery(`FROM information_schema\.EVENTS`).
		WillReturnError(errors.New("access denied"))

	sc := newWithOpener(storage.EngineMariaDB, func(_ scanner.ServerConfig, _ string) (*sql.DB, error) { return db, nil })
	ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMariaDB)
	var meta scanner.ServerMeta
	if err := sc.scanActivity(context.Background(), ro, scanner.ServerConfig{ID: "srv-maria"}, "srv-maria", &meta); err != nil {
		t.Fatalf("scanActivity: %v", err)
	}
	if got := strings.Join(meta.ActivityNotes["routine"], ","); !strings.Contains(got, "mysql_perf_schema_off") {
		t.Fatalf("expected mysql_perf_schema_off, got %v", meta.ActivityNotes["routine"])
	}
	if got := strings.Join(meta.ActivityNotes["job"], ","); !strings.Contains(got, "mysql_event_scheduler_off") || !strings.Contains(got, "mysql_events_denied") {
		t.Fatalf("expected scheduler_off + events_denied, got %v", meta.ActivityNotes["job"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestMySQLBackticksHashCommentsAndTwoPartCrossDBRefs(t *testing.T) {
	sqlBody := `
# comment referencing fake_db.fake_tbl should be ignored
BEGIN
	INSERT INTO ` + "`billing`" + `.` + "`invoices`" + ` (order_id)
	SELECT o.id FROM ` + "`sales`" + `.` + "`orders`" + ` o
	JOIN archive_db.customers c ON c.id = o.customer_id
	WHERE o.status = 'paid';
	CALL reporting_db.sp_refresh_kpi();
END`

	refs := analyzer.ParseCodeReferencesForEngine(storage.EngineMySQL, "db-sales", "sp_bill", "PROCEDURE", sqlBody)
	got := map[string]string{}
	for _, r := range refs {
		got[r.TargetDBRaw+"."+r.TargetObjectRaw] = r.RefKind
	}
	if got["billing.invoices"] != "2part" || got["archive_db.customers"] != "2part" || got["reporting_db.sp_refresh_kpi"] != "2part" {
		t.Fatalf("expected 2-part MySQL cross-DB refs, got %+v", got)
	}
	if _, leaked := got["fake_db.fake_tbl"]; leaked {
		t.Fatalf("hash comment leaked into code references: %+v", got)
	}
	if _, leaked := got["o.id"]; leaked {
		t.Fatalf("column alias o.id leaked into code references: %+v", got)
	}

	objs := []storage.DBObjectRecord{
		{ID: "o1", Name: "orders", ObjectType: "TABLE"},
		{ID: "o2", Name: "invoices", ObjectType: "TABLE"},
	}
	reads, writes := analyzer.TableAccess(sqlBody, objs)
	if len(writes) != 1 || writes[0].Name != "invoices" {
		t.Fatalf("expected write to invoices, got %+v", writes)
	}
	if len(reads) != 1 || reads[0].Name != "orders" {
		t.Fatalf("expected read from orders, got %+v", reads)
	}
	if !analyzer.Mentions("CALL `sp_nightly_sync`();", "sp_nightly_sync") {
		t.Fatalf("expected Mentions to match backticked routine name")
	}
}
