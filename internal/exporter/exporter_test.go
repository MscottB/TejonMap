package exporter

import (
	"encoding/json"
	"strings"
	"testing"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

func TestExpandReferencingRoutines(t *testing.T) {
	objects := []storage.DBObjectRecord{
		{ID: "obj-fact", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Facturas", ObjectType: "table"},
		{ID: "obj-cli", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Clientes", ObjectType: "table"},
		{ID: "obj-other", DatabaseID: "db-other", SchemaName: "dbo", Name: "Facturas", ObjectType: "table"},
	}
	fks := []storage.ForeignKeyRecord{
		{ID: "fk-1", DatabaseID: "db-erp", ConstraintName: "FK_Fact_Cli", SrcObjectID: "obj-fact", SrcColumn: "cliente_id", DstObjectID: "obj-cli", DstColumn: "id"},
		{ID: "fk-2", DatabaseID: "db-erp", ConstraintName: "FK_Cli_Pais", SrcObjectID: "obj-cli", SrcColumn: "pais_id", DstObjectID: "obj-pais", DstColumn: "id"},
	}
	routines := []storage.RoutineRecord{
		{
			ID:          "rt-commented",
			DatabaseID:  "db-erp",
			SchemaName:  "dbo",
			Name:        "sp_legacy_comment",
			RoutineType: "procedure",
			Definition:  "/* SELECT * FROM dbo.Facturas */\n-- UPDATE dbo.Facturas SET total = 0",
		},
		{
			ID:          "rt-active",
			DatabaseID:  "db-erp",
			SchemaName:  "dbo",
			Name:        "sp_cerrar_factura",
			RoutineType: "procedure",
			Definition:  "CREATE PROCEDURE dbo.sp_cerrar_factura AS BEGIN UPDATE dbo.Facturas SET flg_estado = 'C' END",
		},
		{
			ID:          "rt-unqualified",
			DatabaseID:  "db-erp",
			SchemaName:  "dbo",
			Name:        "tr_facturas_audit",
			RoutineType: "trigger",
			Definition:  "CREATE TRIGGER dbo.tr_facturas_audit ON Facturas AFTER INSERT AS BEGIN SELECT 1 END",
		},
		{
			ID:          "rt-other-db",
			DatabaseID:  "db-other",
			SchemaName:  "dbo",
			Name:        "sp_other_db",
			RoutineType: "procedure",
			Definition:  "SELECT * FROM dbo.Facturas",
		},
	}

	expandedObjs := ExpandOneHopFK([]string{"obj-fact"}, fks)
	if len(expandedObjs) != 2 || expandedObjs[0] != "obj-fact" || expandedObjs[1] != "obj-cli" {
		t.Fatalf("unexpected ExpandOneHopFK result: %+v", expandedObjs)
	}

	rtIDs := ExpandReferencingRoutines([]string{"obj-fact"}, objects, routines)
	if len(rtIDs) != 2 {
		t.Fatalf("expected 2 active referencing routines in db-erp, got %d: %+v", len(rtIDs), rtIDs)
	}
	joined := strings.Join(rtIDs, ",")
	if !strings.Contains(joined, "rt-active") || !strings.Contains(joined, "rt-unqualified") {
		t.Fatalf("missing expected routines: %+v", rtIDs)
	}
	if strings.Contains(joined, "rt-commented") || strings.Contains(joined, "rt-other-db") {
		t.Fatalf("unexpected commented or cross-db routine included: %+v", rtIDs)
	}
}

func TestExporterMarkdownAndRedactionDeterminism(t *testing.T) {
	dataset := ExportDataset{
		Servers: []storage.ServerRecord{
			{
				ID:       "srv-erp",
				Name:     "srv-erp-prod.local",
				Engine:   storage.EngineMSSQL,
				Host:     "10.50.8.22",
				Port:     1433,
				Username: "sa_erp",
			},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-erp", ServerID: "srv-erp", Name: "ERP", State: "ONLINE", Accessible: true},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-fact", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Facturas", ObjectType: "table", RowEstimate: 12000, Description: "Cabecera de comprobantes"},
			{ID: "obj-cli", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Clientes", ObjectType: "table", RowEstimate: 4500},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-f-id", ObjectID: "obj-fact", OrdinalPos: 1, Name: "id", DataType: "bigint", IsPK: true},
			{
				ID:                "col-f-est",
				ObjectID:          "obj-fact",
				OrdinalPos:        2,
				Name:              "flg_estado",
				DataType:          "char(1)",
				Description:       "Estado contable del comprobante",
				CheckOrEnumValues: "CHECK (flg_estado IN ('P','A','N'))",
			},
			{ID: "col-f-cli", ObjectID: "obj-fact", OrdinalPos: 3, Name: "cliente_id", DataType: "bigint"},
			{ID: "col-c-id", ObjectID: "obj-cli", OrdinalPos: 1, Name: "id", DataType: "bigint", IsPK: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: "db-erp", ConstraintName: "FK_Facturas_Clientes", SrcObjectID: "obj-fact", SrcColumn: "cliente_id", DstObjectID: "obj-cli", DstColumn: "id"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-sync",
				DatabaseID:  "db-erp",
				SchemaName:  "dbo",
				Name:        "sp_sync_erp",
				RoutineType: "procedure",
				Signature:   "dbo.sp_sync_erp(@id bigint)",
				Definition: `CREATE PROCEDURE dbo.sp_sync_erp(@id bigint) AS
BEGIN
	-- Sync via srv-erp-prod.local and 10.50.8.22
	SELECT * FROM OPENROWSET('SQLNCLI', 'Server=10.50.8.22;Database=ERP;Uid=sa_erp;Pwd=TopSecretPassword!', 'SELECT id FROM srv-erp-prod.local.ERP.dbo.Facturas');
END`,
			},
		},
		Annotations: []storage.AnnotationRecord{
			{
				ID:         "ann-1",
				TargetKind: "column",
				TargetKey:  "srv-erp/ERP/dbo/Facturas/flg_estado",
				Notes:      "P=Pendiente, A=Aprobada por sp_sync_erp cuando saldo > 0, N=Anulada",
				Source:     "ai_draft",
				Revision:   1,
			},
		},
	}

	req := ExportRequest{
		ObjectIDs:   []string{"obj-fact", "obj-cli"},
		RoutineIDs:  []string{"rt-sync"},
		Format:      FormatMarkdown,
		RedactHosts: true,
	}

	res, err := Render(req, dataset)
	if err != nil {
		t.Fatalf("Render markdown failed: %v", err)
	}

	if res.PrivacySummary.RowDataIncluded {
		t.Fatalf("RowDataIncluded must always be false")
	}
	if !res.PrivacySummary.SecretsRedacted || !res.PrivacySummary.HostsAnonymized {
		t.Fatalf("unexpected PrivacySummary: %+v", res.PrivacySummary)
	}
	if res.CharCount != len(res.Content) {
		t.Fatalf("CharCount mismatch: got %d, want %d", res.CharCount, len(res.Content))
	}
	wantTokens := (len(res.Content) + 3) / 4
	if res.EstimatedTokens != wantTokens {
		t.Fatalf("EstimatedTokens mismatch: got %d, want %d", res.EstimatedTokens, wantTokens)
	}

	for _, forbidden := range []string{"10.50.8.22", "srv-erp-prod.local", "sa_erp", "TopSecretPassword!"} {
		if strings.Contains(res.Content, forbidden) {
			t.Fatalf("forbidden sensitive value %q leaked in exported content:\n%s", forbidden, res.Content)
		}
	}

	// Same IP & host must receive identical deterministic aliases across headers and SQL body.
	redactor := NewRedactor(dataset.Servers, dataset.Snapshots)
	ipAlias := redactor.AnonymizeHost("10.50.8.22")
	hostAlias := redactor.AnonymizeHost("srv-erp-prod.local")
	if ipAlias == "10.50.8.22" || hostAlias == "srv-erp-prod.local" {
		t.Fatalf("expected anonymized aliases, got ip=%q host=%q", ipAlias, hostAlias)
	}
	if strings.Count(res.Content, ipAlias) < 2 {
		t.Fatalf("expected deterministic IP alias %q in both header and SQL body, got content:\n%s", ipAlias, res.Content)
	}
	if strings.Count(res.Content, hostAlias) < 2 {
		t.Fatalf("expected deterministic host alias %q in both header and SQL body, got content:\n%s", hostAlias, res.Content)
	}

	// Native description, CHECK/ENUM, and [borrador IA] annotation must be present.
	for _, required := range []string{
		"Estado contable del comprobante",
		"CHECK (flg_estado IN ('P','A','N'))",
		"[borrador IA]",
		"P=Pendiente, A=Aprobada por sp_sync_erp",
	} {
		if !strings.Contains(res.Content, required) {
			t.Fatalf("expected %q in exported markdown:\n%s", required, res.Content)
		}
	}

	// Verify Mermaid format.
	mermaidRes, err := Render(ExportRequest{
		ObjectIDs:   []string{"obj-fact", "obj-cli"},
		RoutineIDs:  []string{"rt-sync"},
		Format:      FormatMermaid,
		RedactHosts: true,
	}, dataset)
	if err != nil {
		t.Fatalf("Render mermaid failed: %v", err)
	}
	if !strings.Contains(mermaidRes.Content, "erDiagram") || !strings.Contains(mermaidRes.Content, "[borrador IA]") {
		t.Fatalf("unexpected mermaid output:\n%s", mermaidRes.Content)
	}
	if strings.Contains(mermaidRes.Content, "10.50.8.22") || strings.Contains(mermaidRes.Content, "srv-erp-prod.local") || strings.Contains(mermaidRes.Content, "TopSecretPassword!") {
		t.Fatalf("sensitive value leaked in mermaid output:\n%s", mermaidRes.Content)
	}

	// Verify JSON format.
	jsonRes, err := Render(ExportRequest{
		ObjectIDs:   []string{"obj-fact", "obj-cli"},
		RoutineIDs:  []string{"rt-sync"},
		Format:      FormatJSON,
		RedactHosts: true,
	}, dataset)
	if err != nil {
		t.Fatalf("Render json failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(jsonRes.Content), &parsed); err != nil {
		t.Fatalf("Render json produced invalid JSON: %v\n%s", err, jsonRes.Content)
	}
	if strings.Contains(jsonRes.Content, "10.50.8.22") || strings.Contains(jsonRes.Content, "srv-erp-prod.local") || strings.Contains(jsonRes.Content, "TopSecretPassword!") {
		t.Fatalf("sensitive value leaked in json output:\n%s", jsonRes.Content)
	}
	if !strings.Contains(jsonRes.Content, "[borrador IA]") || !strings.Contains(jsonRes.Content, "CHECK (flg_estado IN ('P','A','N'))") {
		t.Fatalf("expected annotation tag and CHECK in json output:\n%s", jsonRes.Content)
	}

	// When RedactHosts is false, hosts are preserved while passwords remain redacted.
	noRedactRes, err := Render(ExportRequest{
		ObjectIDs:   []string{"obj-fact"},
		RoutineIDs:  []string{"rt-sync"},
		Format:      FormatMarkdown,
		RedactHosts: false,
	}, dataset)
	if err != nil {
		t.Fatalf("Render markdown with RedactHosts=false failed: %v", err)
	}
	if noRedactRes.PrivacySummary.HostsAnonymized || !noRedactRes.PrivacySummary.SecretsRedacted || noRedactRes.PrivacySummary.RowDataIncluded {
		t.Fatalf("unexpected PrivacySummary for RedactHosts=false: %+v", noRedactRes.PrivacySummary)
	}
	if strings.Contains(noRedactRes.Content, "TopSecretPassword!") {
		t.Fatalf("secret leaked even when RedactHosts=false:\n%s", noRedactRes.Content)
	}
	if !strings.Contains(noRedactRes.Content, "10.50.8.22") {
		t.Fatalf("expected real host preserved when RedactHosts=false:\n%s", noRedactRes.Content)
	}
}

func TestRedactorWordBoundariesAndDeterminism(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "s2", Name: "db-b", Host: "10.0.0.2", Username: "sa"},
		{ID: "s1", Name: "db-a", Host: "10.0.0.1", Username: "app"},
	}
	snapshots := []storage.SessionSnapshotRecord{
		{ID: "ss1", ServerID: "s1", ClientHost: "etl-worker-01", ClientIP: "192.168.10.5", LoginName: "in"},
	}

	r1 := NewRedactor(servers, snapshots)
	r2 := NewRedactor([]storage.ServerRecord{servers[1], servers[0]}, snapshots)

	if r1.AnonymizeHost("10.0.0.1") != r2.AnonymizeHost("10.0.0.1") {
		t.Fatalf("redactor must be deterministic regardless of server input slice order")
	}
	if r1.AnonymizeLogin("sa") != r2.AnonymizeLogin("sa") {
		t.Fatalf("login alias must be deterministic")
	}

	sql := "SELECT sa_flag, status FROM dbo.TRANSACTION WHERE host = '10.0.0.1' AND usr = 'sa' AND node = '10.0.0.20'"
	redacted := r1.RedactText(sql)
	if !strings.Contains(redacted, "SELECT") || !strings.Contains(redacted, "TRANSACTION") || !strings.Contains(redacted, "sa_flag") {
		t.Fatalf("word boundaries violated in RedactText: %s", redacted)
	}
	if strings.Contains(redacted, "10.0.0.1") || strings.Contains(redacted, "10.0.0.20") || strings.Contains(redacted, "'sa'") {
		t.Fatalf("expected hosts and login redacted: %s", redacted)
	}
}

func TestRedactorUnicodeByteLengthSafety(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "s1", Name: "srv-erp-prod.local", Host: "10.50.8.22", Username: "sa_erp"},
	}
	r := NewRedactor(servers, nil)

	// U+212A (Kelvin sign K, 3 bytes -> 'k' 1 byte in strings.ToLower) and
	// U+0130 (Latin capital I with dot above İ, 2 bytes -> "i\u0307" 3 bytes)
	// previously caused slice-bounds panics or offset drift in RedactText.
	input := "-- KKK İİİ prefix\nSELECT * FROM OPENROWSET('SQLNCLI', 'Server=10.50.8.22;Uid=sa_erp;', 'SELECT 1 FROM srv-erp-prod.local.ERP.dbo.Facturas') -- Kİ suffix 10.50.8.22"
	got := r.RedactText(input)

	for _, forbidden := range []string{"10.50.8.22", "srv-erp-prod.local", "sa_erp"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("expected %q redacted in Unicode-safe RedactText, got: %s", forbidden, got)
		}
	}
	if !strings.Contains(got, "KKK İİİ prefix") || !strings.Contains(got, "Kİ suffix") {
		t.Fatalf("expected non-ASCII characters preserved intact, got: %s", got)
	}
	ipAlias := r.AnonymizeHost("10.50.8.22")
	if strings.Count(got, ipAlias) != 2 {
		t.Fatalf("expected 2 occurrences of %q, got: %s", ipAlias, got)
	}
}

func TestEncryptedRoutinePlaceholderInMarkdownAndMermaid(t *testing.T) {
	dataset := ExportDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-01", Engine: storage.EngineMSSQL, Host: "10.0.0.10"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "CoreDB", State: "ONLINE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-enc",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "sp_Secreto",
				RoutineType: "procedure",
				Description: "Cálculo interno protegido",
				Definition:  "",
				IsEncrypted: true,
			},
			{
				ID:          "rt-empty-unenc",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "sp_Empty",
				RoutineType: "procedure",
				Definition:  "",
				IsEncrypted: false,
			},
		},
	}

	mdRes, err := Render(ExportRequest{
		RoutineIDs: []string{"rt-enc"},
		Format:     FormatMarkdown,
	}, dataset)
	if err != nil {
		t.Fatalf("Render markdown failed: %v", err)
	}
	if !strings.Contains(mdRes.Content, "-- Definición encriptada en origen") {
		t.Fatalf("expected encrypted placeholder in Markdown export:\n%s", mdRes.Content)
	}

	mmdRes, err := Render(ExportRequest{
		RoutineIDs: []string{"rt-enc", "rt-empty-unenc"},
		Format:     FormatMermaid,
	}, dataset)
	if err != nil {
		t.Fatalf("Render mermaid failed: %v", err)
	}
	if !strings.Contains(mmdRes.Content, "%% -- Definición encriptada en origen") {
		t.Fatalf("expected encrypted placeholder in Mermaid export:\n%s", mmdRes.Content)
	}
	if !strings.Contains(mmdRes.Content, "%% Routine description: Cálculo interno protegido") {
		t.Fatalf("expected routine description comment in Mermaid export:\n%s", mmdRes.Content)
	}
	for _, line := range strings.Split(mmdRes.Content, "\n") {
		if line == "%% " {
			t.Fatalf("unexpected empty trailing %% line in Mermaid export:\n%s", mmdRes.Content)
		}
	}
}

func TestRedactorRegisterHostAndScopedAnnotations(t *testing.T) {
	r := NewRedactor(nil, nil)
	r.RegisterHost("10.88.77.66,1433")
	r.RegisterHost("LS_EXTERNAL.corp.local")

	scrubbed := r.RedactText("SELECT * FROM [LS_EXTERNAL.corp.local].ERP.dbo.Orders WHERE ip = '10.88.77.66'")
	if strings.Contains(scrubbed, "10.88.77.66") || strings.Contains(scrubbed, "LS_EXTERNAL.corp.local") {
		t.Fatalf("RegisterHost failed to scrub pre-registered hosts: %s", scrubbed)
	}
	if !strings.Contains(scrubbed, r.AnonymizeHost("10.88.77.66")) || !strings.Contains(scrubbed, r.AnonymizeHost("LS_EXTERNAL.corp.local")) {
		t.Fatalf("expected deterministic aliases from RegisterHost, got: %s", scrubbed)
	}

	dataset := ExportDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-A", Engine: storage.EngineMSSQL, Host: "10.0.0.1"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "ERP_A", State: "ONLINE"},
			{ID: "db-2", ServerID: "srv-1", Name: "ERP_B", State: "ONLINE"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-a", DatabaseID: "db-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "obj-b", DatabaseID: "db-2", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-a", ObjectID: "obj-a", OrdinalPos: 1, Name: "status", DataType: "varchar(10)"},
			{ID: "col-b", ObjectID: "obj-b", OrdinalPos: 1, Name: "status", DataType: "varchar(10)"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-a", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Sync", RoutineType: "procedure", Definition: "SELECT 1"},
		},
		Annotations: []storage.AnnotationRecord{
			{ID: "ann-bare-obj", TargetKind: "object", TargetKey: "dbo.Orders", Notes: "BARE_UNSCOPED_OBJ", Source: "human"},
			{ID: "ann-bare-col", TargetKind: "column", TargetKey: "dbo.Orders.status", Notes: "BARE_UNSCOPED_COL", Source: "human"},
			{ID: "ann-bare-rt", TargetKind: "routine", TargetKey: "dbo.sp_Sync", Notes: "BARE_UNSCOPED_RT", Source: "human"},
			{ID: "ann-dbonly-obj", TargetKind: "object", TargetKey: "ERP_A/dbo.Orders", Notes: "DB_ONLY_UNSCOPED_OBJ", Source: "human"},
			{ID: "ann-scoped-a", TargetKind: "object", TargetKey: "srv-1/ERP_A/dbo.Orders", Notes: "SCOPED_ERP_A_ORDERS", Source: "human"},
			{ID: "ann-scoped-col-a", TargetKind: "column", TargetKey: "srv-1/ERP_A/dbo.Orders.status", Notes: "SCOPED_ERP_A_STATUS", Source: "human"},
			{ID: "ann-scoped-rt-a", TargetKind: "routine", TargetKey: "srv-1/ERP_A/dbo.sp_Sync", Notes: "SCOPED_ERP_A_ROUTINE", Source: "human"},
		},
	}

	mdRes, err := Render(ExportRequest{
		ObjectIDs:  []string{"obj-a", "obj-b"},
		RoutineIDs: []string{"rt-a"},
		Format:     FormatMarkdown,
	}, dataset)
	if err != nil {
		t.Fatalf("Render markdown failed: %v", err)
	}

	for _, forbidden := range []string{"BARE_UNSCOPED_OBJ", "BARE_UNSCOPED_COL", "BARE_UNSCOPED_RT", "DB_ONLY_UNSCOPED_OBJ"} {
		if strings.Contains(mdRes.Content, forbidden) {
			t.Fatalf("unscoped annotation %q should not match:\n%s", forbidden, mdRes.Content)
		}
	}
	for _, required := range []string{
		"Target key: `srv-1/ERP_A/dbo.Orders`",
		"Target key: `srv-1/ERP_B/dbo.Orders`",
		"target_key: `srv-1/ERP_A/dbo.Orders.status`",
		"Target key: `srv-1/ERP_A/dbo.sp_Sync`",
		"SCOPED_ERP_A_ORDERS",
		"SCOPED_ERP_A_STATUS",
		"SCOPED_ERP_A_ROUTINE",
	} {
		if !strings.Contains(mdRes.Content, required) {
			t.Fatalf("expected %q in markdown:\n%s", required, mdRes.Content)
		}
	}
	if strings.Count(mdRes.Content, "SCOPED_ERP_A_ORDERS") != 1 {
		t.Fatalf("expected SCOPED_ERP_A_ORDERS only once (not leaked onto ERP_B), got:\n%s", mdRes.Content)
	}

	jsonRes, err := Render(ExportRequest{
		ObjectIDs:  []string{"obj-a"},
		RoutineIDs: []string{"rt-a"},
		Format:     FormatJSON,
	}, dataset)
	if err != nil {
		t.Fatalf("Render json failed: %v", err)
	}
	var payload struct {
		Objects []struct {
			TargetKey string `json:"target_key"`
			Columns   []struct {
				TargetKey string `json:"target_key"`
			} `json:"columns"`
		} `json:"objects"`
		Routines []struct {
			TargetKey string `json:"target_key"`
		} `json:"routines"`
	}
	if err := json.Unmarshal([]byte(jsonRes.Content), &payload); err != nil {
		t.Fatalf("unmarshal json export: %v", err)
	}
	if len(payload.Objects) != 1 || payload.Objects[0].TargetKey != "srv-1/ERP_A/dbo.Orders" {
		t.Fatalf("unexpected JSON object target_key: %+v", payload.Objects)
	}
	if len(payload.Objects[0].Columns) != 1 || payload.Objects[0].Columns[0].TargetKey != "srv-1/ERP_A/dbo.Orders.status" {
		t.Fatalf("unexpected JSON column target_key: %+v", payload.Objects[0].Columns)
	}
	if len(payload.Routines) != 1 || payload.Routines[0].TargetKey != "srv-1/ERP_A/dbo.sp_Sync" {
		t.Fatalf("unexpected JSON routine target_key: %+v", payload.Routines)
	}
}

func TestRedactorOverlappingHostsSrvVsFQDNAndLinkPreRegistration(t *testing.T) {
	r := NewRedactor([]storage.ServerRecord{
		{ID: "s1", Name: "srv", Host: "srv"},
	}, nil)
	r.RegisterHost("srv.corp.local")

	text := "SELECT * FROM OPENQUERY(srv, 'SELECT 1'); EXEC [srv.corp.local].ERP.dbo.SyncData"
	scrubbed := r.RedactText(text)
	aliasShort := r.AnonymizeHost("srv")
	aliasFQDN := r.AnonymizeHost("srv.corp.local")
	if aliasShort == aliasFQDN {
		t.Fatalf("expected distinct aliases for srv (%s) and srv.corp.local (%s)", aliasShort, aliasFQDN)
	}
	if strings.Contains(scrubbed, "srv.corp.local") || strings.Contains(scrubbed, "corp.local") {
		t.Fatalf("expected full FQDN srv.corp.local redacted cleanly without partial domain leak, got: %s", scrubbed)
	}
	if !strings.Contains(scrubbed, aliasShort) || !strings.Contains(scrubbed, aliasFQDN) {
		t.Fatalf("expected both %s and %s in scrubbed SQL, got: %s", aliasShort, aliasFQDN, scrubbed)
	}

	// End-to-end Export pre-registers linked target host srv.corp.local before scrubbing routine SQL.
	ds := ExportDataset{
		Servers:   []storage.ServerRecord{{ID: "s1", Name: "srv", Engine: storage.EngineMSSQL, Host: "srv"}},
		Databases: []storage.DatabaseRecord{{ID: "d1", ServerID: "s1", Name: "ERP"}},
		Routines: []storage.RoutineRecord{{
			ID: "r1", DatabaseID: "d1", SchemaName: "dbo", Name: "sp_Call", RoutineType: "procedure",
			Definition: "CREATE PROCEDURE dbo.sp_Call AS SELECT * FROM [srv.corp.local].ERP.dbo.T; SELECT * FROM [srv].ERP.dbo.L",
		}},
		Links: []storage.ExternalLinkRecord{{
			ID: "l1", SourceServerID: "s1", LinkType: "linked_server", TargetHost: "srv.corp.local",
		}},
	}
	exp, err := Render(ExportRequest{
		RoutineIDs:  []string{"r1"},
		LinkIDs:     []string{"l1"},
		Format:      FormatMarkdown,
		RedactHosts: true,
	}, ds)
	if err != nil {
		t.Fatalf("Render overlapping hosts failed: %v", err)
	}
	if strings.Contains(exp.Content, "corp.local") {
		t.Fatalf("linked FQDN leaked domain suffix when overlapping short host srv exists:\n%s", exp.Content)
	}
}

func TestRedactorEnmiendaA3AndScrubbedMetadata(t *testing.T) {
	// 1. Pre-registration via NewRedactorWithTargets + IPv6, UNC, connection strings, left-side FQDN extension.
	r := NewRedactorWithTargets(
		[]storage.ServerRecord{
			{ID: "s1", Name: "ERPProdSQL", Host: "srv.corp.local"},
			{ID: "s2", Name: "srv", Host: "srv"},
		},
		nil,
		[]storage.ExternalLinkRecord{
			{ID: "l-unsel", SourceServerID: "s1", Name: "ORA-PROD01", TargetHost: "ORA-PROD01"},
		},
		[]storage.CodeReferenceRecord{
			{ID: "cr-1", TargetServerRaw: "sqlstage.corp.local,1433"},
		},
	)

	sqlBody := strings.Join([]string{
		"SELECT * FROM [ORA-PROD01].ERP.dbo.Invoices;",
		"SELECT * FROM [sqlstage.corp.local,1433].dbo.T;",
		"EXEC xp_cmdshell 'dir \\\\filesrv01\\backups';",
		"SELECT 'Server=sqlconn01,1433;Data Source=sqlconn02\\INST2;host=pgprod.corp.local;Endpoint=https://[2001:db8::1]:443';",
		"SELECT 'mail.srv.corp.local' AS fqdn_left;",
		"SELECT * FROM srv.db.dbo.Orders;",
	}, "\n")

	scrubbed := r.RedactText(sqlBody)
	for _, secretHost := range []string{
		"ORA-PROD01",
		"sqlstage.corp.local",
		"filesrv01",
		"sqlconn01",
		"sqlconn02\\INST2",
		"pgprod.corp.local",
		"2001:db8::1",
		"mail.srv.corp.local",
		"corp.local",
	} {
		if strings.Contains(strings.ToLower(scrubbed), strings.ToLower(secretHost)) {
			t.Fatalf("expected %q to be redacted, got:\n%s", secretHost, scrubbed)
		}
	}
	if strings.Contains(scrubbed, "mail.") {
		t.Fatalf("left-side FQDN label 'mail.' leaked in redacted text:\n%s", scrubbed)
	}
	if !strings.Contains(scrubbed, r.AnonymizeHost("srv")+".db.dbo.Orders") {
		t.Fatalf("expected short 4-part SQL prefix anonymized preserving .db.dbo.Orders, got:\n%s", scrubbed)
	}

	// 2. Render Markdown & JSON pre-register AllLinks/CodeReferences even when LinkIDs is empty, and scrub Provider/Title/GroupName/Tags.
	ds := ExportDataset{
		Servers:   []storage.ServerRecord{{ID: "s1", Name: "ERPProdSQL", Engine: storage.EngineMSSQL, Host: "10.10.0.20"}},
		Databases: []storage.DatabaseRecord{{ID: "d1", ServerID: "s1", Name: "ERP"}},
		Routines: []storage.RoutineRecord{{
			ID: "r1", DatabaseID: "d1", SchemaName: "dbo", Name: "sp_Sync", RoutineType: "procedure",
			Definition: "CREATE PROCEDURE dbo.sp_Sync AS SELECT * FROM [ORA-PROD01].db.dbo.t",
		}},
		Links: []storage.ExternalLinkRecord{{
			ID: "l1", SourceServerID: "s1", Name: "Link ERPProdSQL", LinkType: "linked_server",
			Provider: "MSOLEDBSQL@ERPProdSQL", TargetHost: "ORA-PROD01",
		}},
		AllLinks: []storage.ExternalLinkRecord{{
			ID: "l1", SourceServerID: "s1", Name: "Link ERPProdSQL", LinkType: "linked_server",
			Provider: "MSOLEDBSQL@ERPProdSQL", TargetHost: "ORA-PROD01",
		}},
		CodeReferences: []storage.CodeReferenceRecord{{
			ID: "cr1", SourceDatabaseID: "d1", TargetServerRaw: "10.10.0.99",
		}},
		SavedQueries: []storage.SavedQueryRecord{{
			ID: "sq1", ServerID: "s1", DatabaseID: "d1", DatabaseName: "ERP",
			Title:     "Ventas ERPProdSQL 10.10.0.20",
			GroupName: "Grupo 10.10.0.20",
			Tags:      []string{"prod", "ERPProdSQL"},
			SQLText:   "SELECT 1 FROM dbo.Orders",
		}},
	}
	for _, fmtKind := range []ExportFormat{FormatMarkdown, FormatJSON} {
		out, err := Render(ExportRequest{
			RoutineIDs:    []string{"r1"},
			LinkIDs:       []string{"l1"},
			SavedQueryIDs: []string{"sq1"},
			Format:        fmtKind,
			RedactHosts:   true,
		}, ds)
		if err != nil {
			t.Fatalf("Render(%s): %v", fmtKind, err)
		}
		for _, leaked := range []string{"ORA-PROD01", "ERPProdSQL", "10.10.0.20"} {
			if strings.Contains(out.Content, leaked) {
				t.Fatalf("Format %s leaked %q:\n%s", fmtKind, leaked, out.Content)
			}
		}
	}
}

func TestD3ServerDBAnnotationsAndDeclaredDependenciesWithAnonymization(t *testing.T) {
	ds := ExportDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-src-uuid", Name: "SQL-VENTAS-REAL", Engine: storage.EngineMSSQL, Host: "10.50.1.10"},
			{ID: "srv-dst-uuid", Name: "PG-COBRO-REAL", Engine: storage.EnginePostgres, Host: "10.50.2.20"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-src", ServerID: "srv-src-uuid", Name: "VentasDB", State: "ONLINE"},
			{ID: "db-dst", ServerID: "srv-dst-uuid", Name: "CobrosDB", State: "ONLINE"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-ped", DatabaseID: "db-src", SchemaName: "dbo", Name: "Pedidos", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-total", ObjectID: "obj-ped", OrdinalPos: 1, Name: "Total", DataType: "decimal"},
		},
		Annotations: []storage.AnnotationRecord{
			{ID: "a-srv", TargetKind: "server", TargetKey: "srv-src-uuid", Notes: "Servidor principal de ventas", Source: "human"},
			{ID: "a-db", TargetKind: "database", TargetKey: "srv-src-uuid/VentasDB", Notes: "BD operativa de pedidos", Source: "human"},
		},
		Dependencies: []storage.CatalogDependencyRecord{
			{
				ID:         "d-db",
				SourceKind: "database",
				SourceKey:  "srv-src-uuid/VentasDB",
				TargetKind: "database",
				TargetKey:  "srv-dst-uuid/CobrosDB",
				Notes:      "Replica conciliación hacia PG-COBRO-REAL (10.50.2.20)",
				Source:     "human",
			},
			{
				ID:         "d-obj",
				SourceKind: "object",
				SourceKey:  "srv-src-uuid/VentasDB/dbo.Pedidos",
				TargetKind: "object",
				TargetKey:  "srv-dst-uuid/CobrosDB/public.facturas",
				Notes:      "Alimenta facturas por ETL nocturno",
				Source:     "human",
			},
			{
				ID:         "d-col",
				SourceKind: "column",
				SourceKey:  "srv-src-uuid/VentasDB/dbo.Pedidos.Total",
				TargetKind: "external",
				TargetKey:  "ERP Externo 10.50.2.20",
				Notes:      "Tarifa enviada desde PG-COBRO-REAL",
				Source:     "human",
			},
		},
	}

	ds.Routines = []storage.RoutineRecord{
		{ID: "rt-ped", DatabaseID: "db-src", SchemaName: "dbo", Name: "usp_CerrarPedidos", RoutineType: "procedure", Definition: "SELECT 1"},
	}
	ds.Dependencies = append(ds.Dependencies, storage.CatalogDependencyRecord{
		ID:         "d-rt",
		SourceKind: "routine",
		SourceKey:  "srv-src-uuid/VentasDB/dbo.usp_CerrarPedidos",
		TargetKind: "database",
		TargetKey:  "srv-dst-uuid/CobrosDB",
		Notes:      "Notifica cierre hacia PG-COBRO-REAL",
		Source:     "human",
	})

	req := ExportRequest{
		ServerIDs:   []string{"srv-src-uuid"},
		DatabaseIDs: []string{"db-src"},
		ObjectIDs:   []string{"obj-ped"},
		RoutineIDs:  []string{"rt-ped"},
		Format:      FormatMarkdown,
		RedactHosts: false,
	}
	mdPlain, err := Render(req, ds)
	if err != nil {
		t.Fatalf("Render plain Markdown: %v", err)
	}
	for _, want := range []string{
		"Servidor principal de ventas",
		"BD operativa de pedidos",
		"Depende de: PG-COBRO-REAL / CobrosDB — Replica conciliación",
		"Depende de: PG-COBRO-REAL / CobrosDB / public.facturas — Alimenta facturas por ETL nocturno",
		"Depende de: ERP Externo 10.50.2.20 — Tarifa enviada",
		"Depende de: PG-COBRO-REAL / CobrosDB — Notifica cierre",
	} {
		if !strings.Contains(mdPlain.Content, want) {
			t.Fatalf("expected %q in plain markdown:\n%s", want, mdPlain.Content)
		}
	}
	if strings.Contains(mdPlain.Content, "Depende de: srv-dst-uuid") {
		t.Fatalf("dependency target must render readable server name, not UUID:\n%s", mdPlain.Content)
	}

	// With RedactHosts=true, neither real hosts nor real server names may appear in Markdown or JSON dependencies.
	for _, fmtKind := range []ExportFormat{FormatMarkdown, FormatJSON} {
		reqAnon := req
		reqAnon.Format = fmtKind
		reqAnon.RedactHosts = true
		outAnon, err := Render(reqAnon, ds)
		if err != nil {
			t.Fatalf("Render anonymized %s: %v", fmtKind, err)
		}
		for _, leaked := range []string{"SQL-VENTAS-REAL", "PG-COBRO-REAL", "10.50.1.10", "10.50.2.20", "srv-dst-uuid"} {
			if strings.Contains(outAnon.Content, leaked) {
				t.Fatalf("anonymized %s leaked %q:\n%s", fmtKind, leaked, outAnon.Content)
			}
		}
	}
}

func TestRedactorLinkedServerPrincipalsDomainExecuteAsEmailsD7(t *testing.T) {
	r := NewRedactorWithTargets(
		[]storage.ServerRecord{{ID: "s1", Name: "SQL-PROD", Host: "10.1.2.3", Username: "tejon_ro"}},
		nil,
		[]storage.ExternalLinkRecord{{
			ID: "l1", SourceServerID: "s1", Name: "HRSRV", LinkType: "linked_server", TargetHost: "10.9.9.9",
		}},
		nil,
	)
	r.RegisterPrincipals([]storage.PrincipalRecord{
		{ID: "p1", Name: "dbo", PrincipalType: "SQL_USER"},
		{ID: "p2", Name: "public", PrincipalType: "DATABASE_ROLE"},
		{ID: "p3", Name: "svc_payroll", PrincipalType: "SQL_LOGIN"},
		{ID: "p4", Name: "app_bi@10.5.5.5", PrincipalType: "MYSQL_USER"},
	})

	sqlText := strings.Join([]string{
		"SELECT * FROM OPENQUERY(HRSRV, 'SELECT * FROM dbo.Employees');",
		"EXECUTE AS USER = 'CORP\\jperez';",
		"EXECUTE AS LOGIN = 'svc_etl_hidden';",
		"-- Owner: jperez@empresa.cl, backup path C:\\Users\\admin\\erp.bak",
		"GRANT SELECT ON dbo.Orders TO svc_payroll; -- user app_bi",
	}, "\n")

	got := r.RedactText(sqlText)
	for _, leaked := range []string{"HRSRV", "CORP\\jperez", "jperez", "svc_etl_hidden", "jperez@empresa.cl", "svc_payroll", "app_bi"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(leaked)) {
			t.Fatalf("D7 RedactText leaked %q in:\n%s", leaked, got)
		}
	}
	// Built-in schema dbo and Windows file path must remain intact.
	if !strings.Contains(got, "dbo.Employees") || !strings.Contains(got, "dbo.Orders") {
		t.Fatalf("built-in schema dbo must not be redacted:\n%s", got)
	}
	if !strings.Contains(got, `C:\Users\admin\erp.bak`) {
		t.Fatalf("Windows file path must not be misidentified as DOMAIN\\user:\n%s", got)
	}
}

func TestRenderIncomingFKsInferredRelationsJoinPatternsAndRedaction(t *testing.T) {
	ds := ExportDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "srv-secret-01.corp.local", Engine: storage.EngineMSSQL, Host: "10.18.18.147"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "PACS", State: "ONLINE"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "o-marcas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Marcas", ObjectType: "table"},
			{ID: "o-personas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Personas", ObjectType: "table"},
			{ID: "o-casinos", DatabaseID: "db-1", SchemaName: "dbo", Name: "Casinos", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-marcas", Name: "id_persona", DataType: "int"},
			{ID: "c2", ObjectID: "o-marcas", Name: "cod_casino", DataType: "varchar(10)"},
			{ID: "c3", ObjectID: "o-personas", Name: "id_persona", DataType: "int", IsPK: true},
			{ID: "c4", ObjectID: "o-casinos", Name: "cod_casino", DataType: "varchar(10)", IsPK: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: "db-1", ConstraintName: "FK_Marcas_Personas", SrcObjectID: "o-marcas", SrcColumn: "id_persona", DstObjectID: "o-personas", DstColumn: "id_persona"},
		},
		InferredRelations: []analyzer.InferredRelation{
			{
				Key:           "db-1|o-marcas|cod_casino|o-casinos|cod_casino",
				DatabaseID:    "db-1",
				SrcObjectID:   "o-marcas",
				SrcObjectName: "dbo.Marcas",
				SrcColumn:     "cod_casino",
				DstObjectID:   "o-casinos",
				DstObjectName: "dbo.Casinos",
				DstColumn:     "cod_casino",
				Source:        "routine_join",
				Confidence:    "high",
				Evidence:      "JOIN en dbo.sp_Marcas (srv-secret-01.corp.local)",
				JoinSnippet:   "JOIN dbo.Casinos c ON m.cod_casino = c.cod_casino -- host 10.18.18.147 Pwd=TopSecret!",
			},
		},
	}

	// Markdown
	mdRes, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas", "o-personas", "o-casinos"},
		Format:                   FormatMarkdown,
		RedactHosts:              true,
		IncludeInferredRelations: true,
	}, ds)
	if err != nil {
		t.Fatalf("Render markdown: %v", err)
	}
	for _, want := range []string{
		"Referenced By (Incoming FKs):",
		"`FK_Marcas_Personas`: `dbo.Marcas(id_persona)` -> `id_persona`",
		"## Inferred & Virtual Relationships (No Declared FK)",
		"`dbo.Marcas.cod_casino` -> `dbo.Casinos.cod_casino` [routine_join | high]",
		"## Common Join Patterns (from SPs & Saved Queries)",
		"JOIN dbo.Casinos c ON m.cod_casino = c.cod_casino",
	} {
		if !strings.Contains(mdRes.Content, want) {
			t.Errorf("markdown missing %q in:\n%s", want, mdRes.Content)
		}
	}
	for _, leak := range []string{"srv-secret-01.corp.local", "10.18.18.147", "TopSecret!"} {
		if strings.Contains(mdRes.Content, leak) {
			t.Errorf("markdown leaked %q in:\n%s", leak, mdRes.Content)
		}
	}

	// Mermaid dashed line for inferred relation + solid line for FK
	mmdRes, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas", "o-personas", "o-casinos"},
		Format:                   FormatMermaid,
		RedactHosts:              true,
		IncludeInferredRelations: true,
	}, ds)
	if err != nil {
		t.Fatalf("Render mermaid: %v", err)
	}
	if !strings.Contains(mmdRes.Content, `dbo_Marcas }o--|| dbo_Personas : "id_persona -> id_persona"`) {
		t.Errorf("mermaid missing solid FK line:\n%s", mmdRes.Content)
	}
	if !strings.Contains(mmdRes.Content, `dbo_Marcas }o..|| dbo_Casinos : "cod_casino -> cod_casino (JOIN)"`) {
		t.Errorf("mermaid missing dashed inferred line:\n%s", mmdRes.Content)
	}

	// JSON
	jsonRes, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas", "o-personas", "o-casinos"},
		Format:                   FormatJSON,
		RedactHosts:              true,
		IncludeInferredRelations: true,
	}, ds)
	if err != nil {
		t.Fatalf("Render json: %v", err)
	}
	for _, want := range []string{`"incoming_foreign_keys"`, `"inferred_relationships"`, `"common_join_patterns"`} {
		if !strings.Contains(jsonRes.Content, want) {
			t.Errorf("json missing %s", want)
		}
	}
	for _, leak := range []string{"srv-secret-01.corp.local", "10.18.18.147", "TopSecret!"} {
		if strings.Contains(jsonRes.Content, leak) {
			t.Errorf("json leaked %q", leak)
		}
	}
}

func TestRenderMSchemaRoutineSummaryOmitTargetKeysAndWeightsHealth(t *testing.T) {
	bigDef := "CREATE PROCEDURE dbo.sp_BigSync AS\nBEGIN\n" +
		"  INSERT INTO dbo.Marcas (id_persona, cod_casino)\n" +
		"  SELECT p.id_persona, c.cod_casino FROM dbo.Personas p JOIN dbo.Casinos c ON p.cod_casino = c.cod_casino;\n" +
		"  EXEC dbo.sp_AuditLog;\n" +
		"  DECLARE @sql NVARCHAR(MAX) = 'SELECT 1'; EXEC sp_executesql @sql;\n" +
		"  -- pwd=SuperSecret99 host=10.18.18.147\n" +
		strings.Repeat("  SELECT 1 AS padding_line_for_compression_test;\n", 40) +
		"END"

	ds := ExportDataset{
		Servers: []storage.ServerRecord{
			{
				ID:            "srv-1",
				Name:          "srv-prod.corp.local",
				Engine:        storage.EngineMSSQL,
				EngineVersion: "Microsoft SQL Server 2019 (RTM)",
				EngineEdition: "Enterprise Edition",
				Host:          "10.18.18.147",
			},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "PACS", State: "ONLINE", Collation: "Modern_Spanish_CI_AS"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "o-marcas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Marcas", ObjectType: "table", RowEstimate: 5000, Description: "Registros de marcaje"},
			{ID: "o-personas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Personas", ObjectType: "table", RowEstimate: 1200},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-marcas", OrdinalPos: 1, Name: "id_marca", DataType: "bigint", IsPK: true},
			{ID: "c2", ObjectID: "o-marcas", OrdinalPos: 2, Name: "id_persona", DataType: "int", IsNullable: false},
			{ID: "c3", ObjectID: "o-personas", OrdinalPos: 1, Name: "id_persona", DataType: "int", IsPK: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: "db-1", ConstraintName: "FK_Marcas_Personas", SrcObjectID: "o-marcas", SrcColumn: "id_persona", DstObjectID: "o-personas", DstColumn: "id_persona"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-big", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_BigSync", RoutineType: "procedure", Definition: bigDef},
		},
		InferredRelations: []analyzer.InferredRelation{
			{
				Key:           "db-1:dbo.marcas.cod_casino->dbo.casinos.cod_casino",
				DatabaseID:    "db-1",
				SrcObjectID:   "o-marcas",
				SrcObjectName: "dbo.Marcas",
				SrcColumn:     "cod_casino",
				DstObjectID:   "o-casinos",
				DstObjectName: "dbo.Casinos",
				DstColumn:     "cod_casino",
				Source:        "routine_join",
				Confidence:    "alta",
				Evidence:      "JOIN en sp_BigSync",
				JoinSnippet:   "p.cod_casino = c.cod_casino",
			},
		},
	}

	// 1. Markdown with OmitTargetKeys=true & RoutineMode=full vs M-Schema & RoutineMode=summary
	mdFull, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas", "o-personas"},
		RoutineIDs:               []string{"rt-big"},
		Format:                   FormatMarkdown,
		RedactHosts:              true,
		IncludeInferredRelations: true,
		OmitTargetKeys:           true,
		RoutineMode:              RoutineModeFull,
	}, ds)
	if err != nil {
		t.Fatalf("Render mdFull: %v", err)
	}
	if strings.Contains(mdFull.Content, "target_key:") || strings.Contains(mdFull.Content, "Target key:") {
		t.Errorf("expected OmitTargetKeys=true to omit target keys in Markdown:\n%s", mdFull.Content)
	}
	for _, want := range []string{"## SQL Dialect & Environment", "T-SQL (SQL Server)", "Modern_Spanish_CI_AS", "Microsoft SQL Server 2019"} {
		if !strings.Contains(mdFull.Content, want) {
			t.Errorf("mdFull missing %q:\n%s", want, mdFull.Content)
		}
	}
	if mdFull.Health.TotalTables != 2 || mdFull.Health.TablesWithNotes != 1 || mdFull.Health.DeclaredFKCount != 1 || mdFull.Health.InferredRelCount != 1 {
		t.Errorf("unexpected health metrics: %+v", mdFull.Health)
	}
	if mdFull.Health.RoutineTokenPct < 50 {
		t.Errorf("expected full routine to dominate token share, got %d%%", mdFull.Health.RoutineTokenPct)
	}
	if len(mdFull.ItemWeights) != 3 || mdFull.ItemWeights[0].ID != "rt-big" {
		t.Errorf("expected rt-big as heaviest item, got %+v", mdFull.ItemWeights)
	}

	// 2. M-Schema with RoutineMode=summary should be dramatically smaller and scrub secrets/hosts
	msSum, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas", "o-personas"},
		RoutineIDs:               []string{"rt-big"},
		Format:                   FormatMSchema,
		RedactHosts:              true,
		IncludeInferredRelations: true,
		OmitTargetKeys:           true,
		RoutineMode:              RoutineModeSummary,
	}, ds)
	if err != nil {
		t.Fatalf("Render mschema summary: %v", err)
	}
	if msSum.EstimatedTokens >= mdFull.EstimatedTokens {
		t.Errorf("expected M-Schema + summary (%d tok) < Markdown + full (%d tok)", msSum.EstimatedTokens, mdFull.EstimatedTokens)
	}
	for _, want := range []string{"【Dialect Rules】", "【DB_ID】 PACS", "Modern_Spanish_CI_AS", "【Schema】", "# Table: dbo.Marcas", "【Foreign Keys】", "dbo.Marcas.id_persona = dbo.Personas.id_persona", "【Inferred & Virtual Relationships】", "writes: dbo.Marcas", "calls: dbo.sp_AuditLog", "dynamic_sql"} {
		if !strings.Contains(msSum.Content, want) {
			t.Errorf("mschema missing %q:\n%s", want, msSum.Content)
		}
	}
	for _, leak := range []string{"srv-prod.corp.local", "10.18.18.147", "SuperSecret99", "padding_line_for_compression_test"} {
		if strings.Contains(msSum.Content, leak) {
			t.Errorf("mschema leaked or did not compress %q", leak)
		}
	}

	// 3. JSON with RoutineMode=summary & OmitTargetKeys=true
	jsonSum, err := Render(ExportRequest{
		ObjectIDs:                []string{"o-marcas"},
		RoutineIDs:               []string{"rt-big"},
		Format:                   FormatJSON,
		RedactHosts:              true,
		OmitTargetKeys:           true,
		RoutineMode:              RoutineModeSummary,
	}, ds)
	if err != nil {
		t.Fatalf("Render json summary: %v", err)
	}
	if strings.Contains(jsonSum.Content, `"target_key"`) {
		t.Errorf("expected JSON with OmitTargetKeys=true to omit target_key:\n%s", jsonSum.Content)
	}
	for _, want := range []string{`"dialect_rules"`, `"collation": "Modern_Spanish_CI_AS"`, `"summary"`, `"tables_written"`} {
		if !strings.Contains(jsonSum.Content, want) {
			t.Errorf("jsonSum missing %s:\n%s", want, jsonSum.Content)
		}
	}
}

func TestRenderDomainRulesAndUserGoalScrubbing(t *testing.T) {
	ds := ExportDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "srv-prod.corp.local", Engine: storage.EngineMSSQL, Host: "10.18.18.147"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "PACS", State: "ONLINE"},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "o-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Marcas", ObjectType: "table"},
		},
	}

	rules := "Solo registros con estado='V' en srv-prod.corp.local (10.18.18.147), password=UltraSecret123"
	goal := "¿Por qué falla el cierre en 10.18.18.147 con pwd=AnotherSecret99?"

	for _, tc := range []struct {
		format    ExportFormat
		wantRules string
		wantGoal  string
	}{
		{FormatMarkdown, "## Domain & Business Rules", "## User Question / Goal"},
		{FormatMSchema, "【Domain & Business Rules】", "【User Goal】"},
		{FormatJSON, `"domain_rules"`, `"user_goal"`},
	} {
		res, err := Render(ExportRequest{
			ObjectIDs:   []string{"o-1"},
			Format:      tc.format,
			RedactHosts: true,
			DomainRules: rules,
			UserGoal:    goal,
		}, ds)
		if err != nil {
			t.Fatalf("Render %s: %v", tc.format, err)
		}
		if !strings.Contains(res.Content, tc.wantRules) || !strings.Contains(res.Content, tc.wantGoal) {
			t.Errorf("%s missing expected sections:\n%s", tc.format, res.Content)
		}
		for _, leak := range []string{"srv-prod.corp.local", "10.18.18.147", "UltraSecret123", "AnotherSecret99"} {
			if strings.Contains(res.Content, leak) {
				t.Errorf("%s leaked %q:\n%s", tc.format, leak, res.Content)
			}
		}
	}

	// Mermaid must remain pure erDiagram without prose sections.
	mmd, err := Render(ExportRequest{
		ObjectIDs:   []string{"o-1"},
		Format:      FormatMermaid,
		RedactHosts: true,
		DomainRules: rules,
		UserGoal:    goal,
	}, ds)
	if err != nil {
		t.Fatalf("Render mermaid: %v", err)
	}
	if strings.Contains(mmd.Content, "Domain & Business Rules") || strings.Contains(mmd.Content, "User Question") {
		t.Errorf("mermaid should not include prose domain rules or user goal:\n%s", mmd.Content)
	}
}

func TestRedactorUnregisteredHostsURIsCLIShortFQDNF12(t *testing.T) {
	r := NewRedactorWithTargets(
		[]storage.ServerRecord{
			{ID: "s1", Name: "fin-sql-01.corp.local", Engine: storage.EngineMSSQL, Host: "fin-sql-01.corp.local", InstanceName: "INST_FIN_PROD"},
		},
		nil,
		nil,
		nil,
	)

	input := strings.Join([]string{
		"SELECT * FROM [hr-sql-02].db.dbo.p;",
		"EXEC xp_cmdshell 'sqlcmd -S fin-sql-07 -U sa -P Secret99';",
		"-- jdbc:postgresql://pg-main:5432/x",
		"-- mysql://u@my-host/db and mysql://ro_user:Secret2@db-rep.internal:3306/sales",
		"-- short name of registered FQDN: fin-sql-01 and instance INST_FIN_PROD",
		"SELECT u.id, dbo.t.doc.value('x', 'int') FROM dbo.users u;",
	}, "\n")

	got := r.RedactText(input)
	for _, leaked := range []string{
		"hr-sql-02",
		"fin-sql-07",
		"pg-main",
		"my-host",
		"mysql://u@",
		"ro_user",
		"db-rep.internal",
		"fin-sql-01",
		"INST_FIN_PROD",
		"Secret99",
		"Secret2",
	} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(leaked)) {
			t.Fatalf("F12 RedactText leaked %q in:\n%s", leaked, got)
		}
	}
	// Single-char username 'u' in mysql://u@my-host/db must not corrupt SQL alias 'u' in SELECT u.id ... FROM dbo.users u.
	if !strings.Contains(got, "SELECT u.id") || !strings.Contains(got, "FROM dbo.users u;") {
		t.Fatalf("F12 single-char URI user corrupted SQL alias 'u':\n%s", got)
	}
	if !strings.Contains(got, "dbo.t.doc.value(") {
		t.Fatalf("F12 XML method call should not be misidentified as a 4-part linked server:\n%s", got)
	}

	// Privacy header honesty across Markdown, M-Schema, Mermaid, and JSON.
	ds := ExportDataset{
		Servers:   []storage.ServerRecord{{ID: "s1", Name: "fin-sql-01.corp.local", Engine: storage.EngineMSSQL, Host: "10.1.1.1"}},
		Databases: []storage.DatabaseRecord{{ID: "d1", ServerID: "s1", Name: "ERP"}},
		Objects:   []storage.DBObjectRecord{{ID: "o1", DatabaseID: "d1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}},
	}
	for _, fmtKind := range []ExportFormat{FormatMarkdown, FormatMSchema, FormatMermaid} {
		res, err := Render(ExportRequest{ObjectIDs: []string{"o1"}, Format: fmtKind, RedactHosts: true}, ds)
		if err != nil {
			t.Fatalf("Render %s: %v", fmtKind, err)
		}
		if !strings.Contains(res.Content, "known secret patterns redacted") {
			t.Fatalf("F12 %s header must say 'known secret patterns redacted', got:\n%s", fmtKind, res.Content)
		}
		if res.PrivacySummary.SecretsRedactionScope != "known_patterns" {
			t.Fatalf("F12 %s PrivacySummary.SecretsRedactionScope = %q, want known_patterns", fmtKind, res.PrivacySummary.SecretsRedactionScope)
		}
	}
	jsonRes, err := Render(ExportRequest{ObjectIDs: []string{"o1"}, Format: FormatJSON, RedactHosts: true}, ds)
	if err != nil {
		t.Fatalf("Render json: %v", err)
	}
	if !strings.Contains(jsonRes.Content, `"secrets_redaction_scope": "known_patterns"`) {
		t.Fatalf("F12 JSON export missing secrets_redaction_scope=known_patterns:\n%s", jsonRes.Content)
	}
}

func TestMermaidRoutineSummaryModeF13(t *testing.T) {
	bigDef := "CREATE PROCEDURE dbo.sp_BigSync AS\nBEGIN\n" +
		"  INSERT INTO dbo.Marcas (id_persona) SELECT p.id_persona FROM dbo.Personas p JOIN dbo.Casinos c ON p.cod_casino = c.cod_casino AND p.login = 'ceo-hidden';\n" +
		"  EXEC dbo.sp_AuditLog;\n" +
		"  SELECT 'INTERNAL_BODY_LINE_MUST_BE_OMITTED_IN_SUMMARY' AS secret_marker;\n" +
		"END"

	ds := ExportDataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "srv-prod.corp.local", Engine: storage.EngineMSSQL, Host: "10.18.18.147"}},
		Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: "srv-1", Name: "PACS", State: "ONLINE"}},
		Objects:   []storage.DBObjectRecord{{ID: "o-marcas", DatabaseID: "db-1", SchemaName: "dbo", Name: "Marcas", ObjectType: "table"}},
		Routines: []storage.RoutineRecord{
			{ID: "rt-big", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_BigSync", RoutineType: "procedure", Definition: bigDef},
			{ID: "rt-enc", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Enc", RoutineType: "procedure", IsEncrypted: true},
		},
	}

	res, err := Render(ExportRequest{
		ObjectIDs:   []string{"o-marcas"},
		RoutineIDs:  []string{"rt-big", "rt-enc"},
		Format:      FormatMermaid,
		RoutineMode: RoutineModeSummary,
		RedactHosts: true,
	}, ds)
	if err != nil {
		t.Fatalf("Render mermaid summary: %v", err)
	}
	if strings.Contains(res.Content, "INTERNAL_BODY_LINE_MUST_BE_OMITTED_IN_SUMMARY") || strings.Contains(res.Content, "ceo-hidden") {
		t.Fatalf("F13 Mermaid routine_mode=summary must omit full SQL body and literals, got:\n%s", res.Content)
	}
	for _, want := range []string{
		"%% Routine dbo.sp_BigSync (procedure)",
		"%% Routine summary:",
		"writes: dbo.Marcas",
		"calls: dbo.sp_AuditLog",
		"%% Routine dbo.sp_Enc (procedure)",
		"%% Routine summary: encrypted",
	} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("F13 Mermaid summary missing %q in:\n%s", want, res.Content)
		}
	}
}

func TestRedactorJobErrorHostsAndUsersG23(t *testing.T) {
	red := NewRedactor(nil, nil)
	raw := `Executed as user: CORP\svc_etl. Login failed for user 'sa_batch'. OLE DB provider for linked server "HR-SQL-02" (sql-prod.corp.local) failed. Access denied for user 'app_rw'@'app-node.corp.local'.`
	out := red.RedactText(raw)
	for _, leaked := range []string{`CORP\svc_etl`, "svc_etl", "sa_batch", "HR-SQL-02", "sql-prod.corp.local", "app_rw", "app-node.corp.local"} {
		if strings.Contains(strings.ToLower(out), strings.ToLower(leaked)) {
			t.Fatalf("G23 leaked %q in redacted job error: %s", leaked, out)
		}
	}
}
