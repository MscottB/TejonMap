package analyzer

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"tejonmap/internal/storage"
)

func TestStripSQLCommentsAndParseRefs(t *testing.T) {
	sqlText := `
-- SELECT * FROM SRV_OLD.DB.dbo.Tabla
/* OPENQUERY(PG_OLD, 'SELECT * FROM ventas') */
SELECT 'texto OPENQUERY(NO_ES_REF, ''SELECT 1'')' AS nota,
       $$-- not a comment SRV_FAKE.DB.dbo.T$$ AS pg_lit,
       [col--name] AS keep_bracket
FROM [SRV_FIN].[Contabilidad].dbo.Asientos
`
	stripped := StripSQLComments(sqlText)
	if strings.Contains(stripped, "SRV_OLD") || strings.Contains(stripped, "PG_OLD") {
		t.Fatalf("StripSQLComments left comments behind: %s", stripped)
	}
	if !strings.Contains(stripped, "NO_ES_REF") || !strings.Contains(stripped, "$$-- not a comment SRV_FAKE.DB.dbo.T$$") || !strings.Contains(stripped, "[col--name]") {
		t.Fatalf("StripSQLComments corrupted literals or bracketed identifiers: %s", stripped)
	}

	refs := ParseCodeReferences("db-local", "dbo.sp_cierre", "procedure", sqlText)
	if len(refs) != 1 {
		t.Fatalf("expected exactly 1 ref, got %d: %+v", len(refs), refs)
	}
	ref := refs[0]
	if ref.RefKind != "4part" ||
		ref.TargetServerRaw != "SRV_FIN" ||
		ref.TargetDBRaw != "Contabilidad" ||
		ref.TargetSchemaRaw != "dbo" ||
		ref.TargetObjectRaw != "Asientos" {
		t.Fatalf("unexpected ref parsed: %+v", ref)
	}
}

func TestResolveLinksCreatesUnmappedForODBCDSN(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "srv-mssql", Name: "SQL-ERP", Engine: storage.EngineMSSQL, Host: "10.0.0.10", Port: 1433},
		{ID: "srv-pg", Name: "PG-BI", Engine: storage.EnginePostgres, Host: "10.0.0.20", Port: 5432},
	}
	dbs := []storage.DatabaseRecord{
		{ID: "db-erp", ServerID: "srv-mssql", Name: "ERP"},
		{ID: "db-bi", ServerID: "srv-pg", Name: "Contabilidad"},
	}
	links := []storage.ExternalLinkRecord{
		{
			ID:             "lnk-dsn",
			SourceServerID: "srv-mssql",
			LinkType:       "linked_server",
			Name:           "LS_PG_VENTAS",
			Provider:       "MSDASQL",
			TargetRaw:      "data_source=DSN_PG_VENTAS",
			TargetHost:     "DSN_PG_VENTAS",
		},
		{
			ID:             "lnk-pg",
			SourceServerID: "srv-mssql",
			LinkType:       "linked_server",
			Name:           "SRV_FIN",
			Provider:       "SQLNCLI",
			TargetRaw:      "10.0.0.20",
			TargetHost:     "10.0.0.20",
			TargetDB:       "Contabilidad",
		},
	}
	refs := []storage.CodeReferenceRecord{
		{
			ID:                        "ref-1",
			SourceDatabaseID:          "db-erp",
			SourceRoutineOrObjectName: "dbo.sp_cierre",
			SourceType:                "procedure",
			TargetServerRaw:           "SRV_FIN",
			TargetDBRaw:               "Contabilidad",
			TargetSchemaRaw:           "dbo",
			TargetObjectRaw:           "Asientos",
			RefKind:                   "4part",
		},
	}

	resolvedLinks, resolvedRefs, unmapped := ResolveLinks(servers, dbs, links, refs)

	if len(unmapped) != 1 {
		t.Fatalf("expected 1 unmapped node, got %d: %+v", len(unmapped), unmapped)
	}
	if unmapped[0].LinkID != "lnk-dsn" || unmapped[0].Provider != "MSDASQL" {
		t.Fatalf("unexpected unmapped node: %+v", unmapped[0])
	}

	if resolvedLinks[0].ResolvedServerID != "" {
		t.Fatalf("expected ODBC DSN link to stay unresolved, got %q", resolvedLinks[0].ResolvedServerID)
	}
	if resolvedLinks[1].ResolvedServerID != "srv-pg" || resolvedLinks[1].ResolvedDatabaseID != "db-bi" {
		t.Fatalf("expected second link to resolve to srv-pg/db-bi, got %+v", resolvedLinks[1])
	}
	if resolvedRefs[0].ResolvedServerID != "srv-pg" || resolvedRefs[0].ResolvedDatabaseID != "db-bi" {
		t.Fatalf("expected code ref via SRV_FIN to resolve to srv-pg/db-bi, got %+v", resolvedRefs[0])
	}
}

func TestCorrelateSessionBridges(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "srv-mssql", Name: "SQL-ERP", Engine: storage.EngineMSSQL, Host: "10.0.0.10"},
		{ID: "srv-pg", Name: "PG-BI", Engine: storage.EnginePostgres, Host: "10.0.0.20"},
	}
	snapshots := []storage.SessionSnapshotRecord{
		{
			ID:           "s1",
			ServerID:     "srv-mssql",
			DatabaseName: "ERP",
			ClientHost:   "APP-FACTURACION",
			ClientIP:     "10.1.2.50",
			AppName:      "FacturacionSvc",
			SessionCount: 4,
		},
		{
			ID:           "s2",
			ServerID:     "srv-pg",
			DatabaseName: "BI",
			ClientHost:   "APP-FACTURACION",
			ClientIP:     "10.1.2.50",
			AppName:      "FacturacionSvc",
			SessionCount: 2,
		},
		{
			ID:           "s3",
			ServerID:     "srv-mssql",
			DatabaseName: "ERP",
			ClientHost:   "WORKSTATION-1",
			ClientIP:     "10.1.2.99",
			AppName:      "SSMS",
			SessionCount: 1,
		},
	}

	bridges := CorrelateSessionBridges(servers, snapshots)
	if len(bridges) != 1 {
		t.Fatalf("expected 1 session bridge, got %d: %+v", len(bridges), bridges)
	}
	b := bridges[0]
	if b.ClientHost != "APP-FACTURACION" || b.ClientIP != "10.1.2.50" || b.TotalSessions != 6 {
		t.Fatalf("unexpected bridge metadata: %+v", b)
	}
	if len(b.ServerIDs) != 2 {
		t.Fatalf("expected 2 linked servers, got %+v", b.ServerIDs)
	}
}

func TestFindRoutinesReferencingConditionalColumn(t *testing.T) {
	routines := []storage.RoutineRecord{
		{
			ID:          "rt-commented",
			DatabaseID:  "db-erp",
			SchemaName:  "dbo",
			Name:        "sp_old",
			RoutineType: "procedure",
			Definition:  "/* UPDATE dbo.Documentos SET flg_estado = 'X' */\n-- SELECT flg_estado FROM dbo.Documentos",
		},
		{
			ID:          "rt-active",
			DatabaseID:  "db-erp",
			SchemaName:  "dbo",
			Name:        "sp_actualiza_estado",
			RoutineType: "procedure",
			Definition: `CREATE PROCEDURE dbo.sp_actualiza_estado AS
BEGIN
	UPDATE d SET d.flg_estado = CASE WHEN c.saldo > 0 THEN 'P' ELSE 'N' END FROM dbo.Documentos d JOIN dbo.Clientes c ON d.cliente_id = c.id
END`,
		},
	}

	hits := FindRoutinesReferencing("Documentos", "flg_estado", routines)
	if len(hits) != 1 {
		t.Fatalf("expected 1 hit (commented SP excluded), got %d: %+v", len(hits), hits)
	}
	h := hits[0]
	if h.RoutineID != "rt-active" || h.AccessKind != "WRITE" || !h.HasConditionalLogic {
		t.Fatalf("unexpected hit: %+v", h)
	}
	hasCaseWhen := false
	for _, s := range h.Snippets {
		if strings.Contains(strings.ToUpper(s), "CASE WHEN") {
			hasCaseWhen = true
			break
		}
	}
	if !hasCaseWhen {
		t.Fatalf("expected snippet containing CASE WHEN, got %+v", h.Snippets)
	}

	// Reading Clientes.saldo inside CASE WHEN on an UPDATE targeting Documentos must classify as READ.
	readHits := FindRoutinesReferencing("Clientes", "saldo", routines)
	if len(readHits) != 1 || readHits[0].AccessKind != "READ" {
		t.Fatalf("expected Clientes.saldo to be READ, got %+v", readHits)
	}
}

func TestParseCodeReferencesAllKindsAndSecretScrubbing(t *testing.T) {
	sqlText := `
SELECT * FROM Contabilidad.dbo.Asientos;
SELECT * FROM OPENQUERY(SRV_PG, 'SELECT * FROM public.ventas');
SELECT * FROM OPENROWSET('SQLNCLI', 'Server=10.0.0.30;Database=ERP;Pwd=VerySecret!;', 'SELECT 1');
SELECT * FROM dblink('host=10.0.0.40 dbname=bi user=ro password=SuperPGSecret', 'SELECT 1') AS t(id int);
`
	refs := ParseCodeReferences("db-erp", "dbo.sp_sync", "procedure", sqlText)
	if len(refs) != 4 {
		t.Fatalf("expected 4 refs (3part, openquery, openrowset, dblink), got %d: %+v", len(refs), refs)
	}
	byKind := map[string]storage.CodeReferenceRecord{}
	for _, r := range refs {
		byKind[r.RefKind] = r
		if strings.Contains(r.TargetServerRaw+r.TargetDBRaw, "VerySecret") ||
			strings.Contains(r.TargetServerRaw+r.TargetDBRaw, "SuperPGSecret") {
			t.Fatalf("secret leaked in code reference: %+v", r)
		}
	}
	if byKind["3part"].TargetDBRaw != "Contabilidad" || byKind["3part"].TargetObjectRaw != "Asientos" {
		t.Fatalf("unexpected 3part ref: %+v", byKind["3part"])
	}
	if byKind["openquery"].TargetServerRaw != "SRV_PG" {
		t.Fatalf("unexpected openquery ref: %+v", byKind["openquery"])
	}
	if byKind["openrowset"].TargetServerRaw != "10.0.0.30" || byKind["openrowset"].TargetDBRaw != "ERP" {
		t.Fatalf("unexpected openrowset ref: %+v", byKind["openrowset"])
	}
	if byKind["dblink"].TargetServerRaw != "10.0.0.40" || byKind["dblink"].TargetDBRaw != "bi" {
		t.Fatalf("unexpected dblink ref: %+v", byKind["dblink"])
	}
}

func TestParseCodeReferencesOpenRowsetUnicodeLiterals(t *testing.T) {
	sqlText := `SELECT * FROM OPENROWSET('SQLNCLI', N'Server=10.0.0.30;Database=ERP;Pwd=TopSecret!;', N'SELECT 1');`
	refs := ParseCodeReferences("db-erp", "dbo.sp_unicode_rowset", "procedure", sqlText)
	if len(refs) != 1 {
		t.Fatalf("expected 1 openrowset ref, got %d: %+v", len(refs), refs)
	}
	r := refs[0]
	if r.RefKind != "openrowset" ||
		r.TargetServerRaw != "10.0.0.30" ||
		r.TargetDBRaw != "ERP" ||
		r.TargetObjectRaw != "" {
		t.Fatalf("unexpected openrowset ref for N'...' literals: %+v", r)
	}
	if strings.Contains(r.TargetServerRaw+r.TargetDBRaw+r.TargetObjectRaw, "TopSecret") {
		t.Fatalf("secret leaked in openrowset ref: %+v", r)
	}
}

func TestCompactSnippetUTF8SafeTruncation(t *testing.T) {
	longUTF8 := "SELECT " + strings.Repeat("áéíóú", 60) + " FROM dbo.Orders"
	out := compactSnippet(longUTF8)
	if !utf8.ValidString(out) {
		t.Fatalf("expected valid UTF-8 after compactSnippet truncation, got invalid string")
	}
	if !strings.HasSuffix(out, "...") {
		t.Fatalf("expected ellipsis suffix, got %q", out)
	}
	if len([]rune(out)) != 200 {
		t.Fatalf("expected 200 runes after truncation, got %d", len([]rune(out)))
	}
}

func TestParseCodeReferencesLargeRoutinePerformance(t *testing.T) {
	stmt := "SELECT col_a, col_b, col_c, fn_calc(x, y, z) FROM dbo.LocalOrders WHERE status = 'OPEN' AND amount > 0;\n"
	var b strings.Builder
	b.Grow(170 * 1024)
	for b.Len() < 160*1024 {
		b.WriteString(stmt)
	}
	b.WriteString("SELECT * FROM OPENQUERY(SRV_REPORTING, 'SELECT 1');\n")
	sqlText := b.String()
	if len(sqlText) <= 150*1024 {
		t.Fatalf("expected test SQL > 150 KB, got %d bytes", len(sqlText))
	}

	start := time.Now()
	refs := ParseCodeReferences("db-erp", "dbo.usp_huge", "procedure", sqlText)
	elapsed := time.Since(start)

	if elapsed >= 200*time.Millisecond {
		t.Fatalf("ParseCodeReferences took %v on %d-byte SQL (expected < 200ms)", elapsed, len(sqlText))
	}
	if len(refs) != 1 || refs[0].RefKind != "openquery" || refs[0].TargetServerRaw != "SRV_REPORTING" {
		t.Fatalf("unexpected refs from large SQL: %+v", refs)
	}
}

func TestCorrelateSessionBridgesFiltersTejonMapAndLocalhost(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "srv-1", Name: "SQL-1"},
		{ID: "srv-2", Name: "PG-2"},
	}
	snapshots := []storage.SessionSnapshotRecord{
		// TejonMap's own sessions must be ignored.
		{ID: "t1", ServerID: "srv-1", ClientHost: "ADMIN-PC", ClientIP: "10.0.0.5", AppName: "TejonMap_RO", SessionCount: 2},
		{ID: "t2", ServerID: "srv-2", ClientHost: "ADMIN-PC", ClientIP: "10.0.0.5", AppName: "TejonMap_RO", SessionCount: 2},
		{ID: "t3", ServerID: "srv-1", ClientHost: "ADMIN-PC", ClientIP: "10.0.0.5", AppName: "TejonMap Scanner", SessionCount: 1},
		{ID: "t4", ServerID: "srv-2", ClientHost: "ADMIN-PC", ClientIP: "10.0.0.5", AppName: "tejonmap", SessionCount: 1},
		// Local machine placeholders with empty or loopback IP must be ignored.
		{ID: "l1", ServerID: "srv-1", ClientHost: "<local machine>", ClientIP: "", AppName: "psql", SessionCount: 1},
		{ID: "l2", ServerID: "srv-2", ClientHost: "<local machine>", ClientIP: "127.0.0.1", AppName: "psql", SessionCount: 1},
		{ID: "l3", ServerID: "srv-1", ClientHost: "localhost", ClientIP: "::1", AppName: "sqlcmd", SessionCount: 1},
		{ID: "l4", ServerID: "srv-2", ClientHost: "local", ClientIP: "", AppName: "sqlcmd", SessionCount: 1},
		{ID: "l5", ServerID: "srv-1", ClientHost: "[::1]", ClientIP: "::1", AppName: "app", SessionCount: 1},
		{ID: "l6", ServerID: "srv-2", ClientHost: "127.0.0.1", ClientIP: "127.0.0.1", AppName: "app", SessionCount: 1},
		// Loopback IP alone with empty host must be ignored.
		{ID: "ip1", ServerID: "srv-1", ClientHost: "", ClientIP: "127.0.0.1", AppName: "worker", SessionCount: 1},
		{ID: "ip2", ServerID: "srv-2", ClientHost: "", ClientIP: "::1", AppName: "worker", SessionCount: 1},
		// Placeholder host with a real non-loopback IP should still correlate by IP.
		{ID: "r1", ServerID: "srv-1", ClientHost: "<local machine>", ClientIP: "10.1.2.50", AppName: "BillingSvc", SessionCount: 3},
		{ID: "r2", ServerID: "srv-2", ClientHost: "<local machine>", ClientIP: "10.1.2.50", AppName: "BillingSvc", SessionCount: 2},
	}

	bridges := CorrelateSessionBridges(servers, snapshots)
	if len(bridges) != 1 {
		t.Fatalf("expected exactly 1 real bridge, got %d: %+v", len(bridges), bridges)
	}
	if bridges[0].AppName != "BillingSvc" || bridges[0].ClientIP != "10.1.2.50" || bridges[0].TotalSessions != 5 {
		t.Fatalf("unexpected bridge: %+v", bridges[0])
	}
}

