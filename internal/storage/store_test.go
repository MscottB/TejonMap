package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
	"tejonmap/internal/secrets"
)

type testKeyring struct {
	data map[string]string
}

func newTestKeyring() *testKeyring {
	return &testKeyring{data: make(map[string]string)}
}

func (k *testKeyring) Set(service, user, secret string) error {
	k.data[service+"\x00"+user] = secret
	return nil
}

func (k *testKeyring) Get(service, user string) (string, error) {
	v, ok := k.data[service+"\x00"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (k *testKeyring) Delete(service, user string) error {
	key := service + "\x00" + user
	if _, ok := k.data[key]; !ok {
		return keyring.ErrNotFound
	}
	delete(k.data, key)
	return nil
}

type testProtector struct{}

func (testProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ 0xA5
	}
	return out, nil
}

func (testProtector) Unprotect(cipher []byte) ([]byte, error) {
	return testProtector{}.Protect(cipher)
}

func openTestStore(t *testing.T) (*Store, string, *secrets.Vault) {
	t.Helper()
	dir := t.TempDir()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), newTestKeyring(), testProtector{})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	dbPath := filepath.Join(dir, "tejonmap.db")
	store, err := Open(dbPath, vault)
	if err != nil {
		t.Fatalf("Open store failed: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store, dbPath, vault
}

func TestStoreEncryptsSensitiveFieldsOnDisk(t *testing.T) {
	ctx := context.Background()
	store, dbPath, _ := openTestStore(t)

	srv := ServerRecord{
		ID:                "srv-1",
		Name:              "ERP Produccion",
		Engine:            EngineMSSQL,
		EngineVersion:     "15.0.2000.5",
		EngineMajorVersion: 15,
		EngineEdition:     "Standard Edition",
		Host:              "10.20.30.40",
		Port:              1433,
		DefaultDB:         "ERP",
		AuthMode:          AuthSQL,
		Username:          "svc_secret",
		TLSMode:           TLSTrue,
		TrustServerCert:   true,
		LastAuditStatus:   AuditGreen,
		LastAuditJSON:     `{"status":"green","secret_host":"10.20.30.40"}`,
	}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer failed: %v", err)
	}

	if err := store.CreateScanRun(ctx, ScanRun{
		ID:        "run-1",
		ServerID:  "srv-1",
		StartedAt: "2026-12-01T10:00:00Z",
		Status:    "running",
	}); err != nil {
		t.Fatalf("CreateScanRun failed: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{
				ID:         "db-1",
				ServerID:   "srv-1",
				Name:       "ERP",
				State:      "ONLINE",
				Accessible: true,
			},
		},
		ExternalLinks: []ExternalLinkRecord{
			{
				ID:             "lnk-1",
				SourceServerID: "srv-1",
				LinkType:       "linked_server",
				Name:           "LK_PG",
				Provider:       "MSDASQL",
				TargetRaw:      "Host=10.99.88.77;Database=Billing",
				TargetHost:     "10.99.88.77",
				TargetDB:       "Billing",
				MetadataJSON:   `{"dsn":"secret-dsn-node"}`,
			},
		},
		Sessions: []SessionSnapshotRecord{
			{
				ID:           "sess-1",
				ScanRunID:    "run-1",
				ServerID:     "srv-1",
				CapturedAt:   "2026-12-01T10:01:00Z",
				DatabaseName: "ERP",
				LoginName:    "payroll_login",
				ClientHost:   "WS-FIN-99",
				ClientIP:     "192.168.55.44",
				AppName:      "FacturaApp",
				SessionCount: 3,
			},
		},
		ScannedAt: "2026-12-01T10:02:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta failed: %v", err)
	}

	if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		Routines: []RoutineRecord{
			{
				ID:          "rt-1",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "usp_Calc",
				RoutineType: "procedure",
				Definition:  "SELECT * FROM dbo.NominaPrivada",
			},
		},
		CodeReferences: []CodeReferenceRecord{
			{
				ID:                        "ref-1",
				SourceDatabaseID:          "db-1",
				SourceRoutineOrObjectName: "dbo.usp_Calc",
				SourceType:                "procedure",
				TargetServerRaw:           "SRV_CONTABLE_OCULTO",
				TargetDBRaw:               "DB_CONFIDENCIAL",
				TargetSchemaRaw:           "privado",
				TargetObjectRaw:           "SalariosSecretos",
				RefKind:                   "4part",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot failed: %v", err)
	}

	savedAnn, err := store.UpsertAnnotation(ctx, AnnotationRecord{
		ID:         "ann-1",
		TargetKind: "object",
		TargetKey:  "srv-1/ERP/dbo/Facturas",
		Notes:      "Tabla crítica de cobranza",
		Source:     "human",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation failed: %v", err)
	}
	if savedAnn.Revision != 1 {
		t.Fatalf("expected initial revision 1, got %d", savedAnn.Revision)
	}

	// Verify decrypted reads before closing and after reopening.
	gotSrv, err := store.GetServer(ctx, "srv-1")
	if err != nil {
		t.Fatalf("GetServer failed: %v", err)
	}
	if gotSrv.Host != "10.20.30.40" || gotSrv.Username != "svc_secret" {
		t.Fatalf("unexpected server decrypted fields: %+v", gotSrv)
	}

	routines, err := store.ListRoutines(ctx, "db-1")
	if err != nil || len(routines) != 1 || routines[0].Definition != "SELECT * FROM dbo.NominaPrivada" {
		t.Fatalf("unexpected ListRoutines result: %+v, err=%v", routines, err)
	}

	anns, err := store.ListAnnotations(ctx, "object", "srv-1/")
	if err != nil || len(anns) != 1 || anns[0].Notes != "Tabla crítica de cobranza" {
		t.Fatalf("unexpected ListAnnotations result: %+v, err=%v", anns, err)
	}

	links, err := store.ListExternalLinks(ctx, "srv-1")
	if err != nil || len(links) != 1 || links[0].TargetHost != "10.99.88.77" {
		t.Fatalf("unexpected ListExternalLinks result: %+v, err=%v", links, err)
	}

	refs, err := store.ListCodeReferences(ctx, "db-1")
	if err != nil || len(refs) != 1 || refs[0].TargetObjectRaw != "SalariosSecretos" {
		t.Fatalf("unexpected ListCodeReferences result: %+v, err=%v", refs, err)
	}

	sessions, err := store.ListSessionSnapshots(ctx, "srv-1")
	if err != nil || len(sessions) != 1 || sessions[0].ClientIP != "192.168.55.44" || sessions[0].LoginName != "payroll_login" {
		t.Fatalf("unexpected ListSessionSnapshots result: %+v, err=%v", sessions, err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("ReadFile db failed: %v", err)
	}

	for _, secretText := range []string{
		"10.20.30.40",
		"svc_secret",
		"NominaPrivada",
		"cobranza",
		"10.99.88.77",
		"secret-dsn-node",
		"SRV_CONTABLE_OCULTO",
		"SalariosSecretos",
		"payroll_login",
		"WS-FIN-99",
		"192.168.55.44",
	} {
		if bytes.Contains(raw, []byte(secretText)) {
			t.Fatalf("raw SQLite database contains plaintext secret %q", secretText)
		}
	}
}

func TestReplaceDatabaseSnapshotPreservesOnFailureAndKeepsAnnotationsAndLinks(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	if err := store.UpsertServer(ctx, ServerRecord{
		ID:       "srv-1",
		Name:     "MainPG",
		Engine:   EnginePostgres,
		Host:     "10.0.0.10",
		Port:     5432,
		AuthMode: AuthPGPassword,
		Username: "ro_user",
		TLSMode:  TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer srv-1 failed: %v", err)
	}
	if err := store.UpsertServer(ctx, ServerRecord{
		ID:       "srv-2",
		Name:     "TargetPG",
		Engine:   EnginePostgres,
		Host:     "10.0.0.11",
		Port:     5432,
		AuthMode: AuthPGPassword,
		Username: "ro_user",
		TLSMode:  TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer srv-2 failed: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-a", ServerID: "srv-1", Name: "DB_A", State: "ONLINE", Accessible: true},
			{ID: "db-b", ServerID: "srv-1", Name: "DB_B", State: "ONLINE", Accessible: true},
		},
		ExternalLinks: []ExternalLinkRecord{
			{ID: "ext-1", SourceServerID: "srv-1", LinkType: "fdw", Name: "fdw_target", TargetHost: "10.0.0.11"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta failed: %v", err)
	}

	// Seed initial DB_A and DB_B snapshots.
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-a", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "obj-a1", DatabaseID: "db-a", SchemaName: "public", Name: "old_a", ObjectType: "table"},
		},
	}); err != nil {
		t.Fatalf("seed DB_A failed: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-b", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "obj-b1", DatabaseID: "db-b", SchemaName: "public", Name: "keep_me_b", ObjectType: "table"},
		},
		Columns: []ColumnRecord{
			{ID: "col-b1", ObjectID: "obj-b1", OrdinalPos: 1, Name: "id", DataType: "integer", IsPK: true},
		},
	}); err != nil {
		t.Fatalf("seed DB_B failed: %v", err)
	}

	// Create annotations, manual_links, context_presets, and bundle_imports.
	if _, err := store.UpsertAnnotation(ctx, AnnotationRecord{
		ID:         "ann-b1",
		TargetKind: "object",
		TargetKey:  "srv-1/DB_B/public/keep_me_b",
		Notes:      "Must survive rescan",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation failed: %v", err)
	}
	if err := store.SaveManualLink(ctx, ManualLinkRecord{
		ID:               "man-1",
		ExternalLinkID:   "ext-1",
		SourceServerID:   "srv-1",
		TargetServerID:   "srv-2",
		TargetDatabaseID: "db-b",
		Label:            "Manual bridge",
		Notes:            "Verified by DBA",
	}); err != nil {
		t.Fatalf("SaveManualLink failed: %v", err)
	}
	if err := store.SaveContextPreset(ctx, ContextPresetRecord{
		ID:            "pre-1",
		Name:          "Facturacion",
		Description:   "Core billing tables",
		SelectionJSON: `{"objects":["obj-b1"]}`,
		Format:        "markdown",
		RedactHosts:   true,
	}); err != nil {
		t.Fatalf("SaveContextPreset failed: %v", err)
	}
	if err := store.RecordBundleImport(ctx, BundleImportRecord{
		ID:            "imp-1",
		BundleID:      "bnd-1",
		ContentSHA256: "abc123",
		ExportedAt:    "2026-12-01T09:00:00Z",
		ExportedBy:    "alice",
		ImportedAt:    "2026-12-01T09:05:00Z",
		SummaryJSON:   `{"objects":1}`,
	}); err != nil {
		t.Fatalf("RecordBundleImport failed: %v", err)
	}

	// Replace DB_A cleanly (including partitioned table + child partition inserted out of order).
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-a", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "obj-a-part1", DatabaseID: "db-a", SchemaName: "public", Name: "events_2026", ObjectType: "table", ParentObjectID: "obj-a-parent"},
			{ID: "obj-a-parent", DatabaseID: "db-a", SchemaName: "public", Name: "events", ObjectType: "partitioned_table"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot DB_A failed: %v", err)
	}

	objsA, err := store.ListDBObjects(ctx, "db-a")
	if err != nil || len(objsA) != 2 {
		t.Fatalf("expected 2 objects in DB_A after replace, got %+v, err=%v", objsA, err)
	}

	// Trigger FK failure inside ReplaceDatabaseSnapshot for DB_B (foreign key pointing to non-existent dst_object_id).
	err = store.ReplaceDatabaseSnapshot(ctx, "db-b", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "obj-b2", DatabaseID: "db-b", SchemaName: "public", Name: "should_rollback", ObjectType: "table"},
		},
		ForeignKeys: []ForeignKeyRecord{
			{
				ID:             "fk-broken",
				DatabaseID:     "db-b",
				ConstraintName: "fk_bad",
				SrcObjectID:    "obj-b2",
				SrcColumn:      "x_id",
				DstObjectID:    "nonexistent-object",
				DstColumn:      "id",
			},
		},
	})
	if err == nil {
		t.Fatal("expected ReplaceDatabaseSnapshot for DB_B to fail on FK violation")
	}

	// Assert DB_B prior objects and columns remain intact.
	objsB, err := store.ListDBObjects(ctx, "db-b")
	if err != nil || len(objsB) != 1 || objsB[0].ID != "obj-b1" || objsB[0].Name != "keep_me_b" {
		t.Fatalf("expected DB_B prior objects preserved on failure, got %+v, err=%v", objsB, err)
	}
	colsB, err := store.ListColumns(ctx, "obj-b1")
	if err != nil || len(colsB) != 1 || colsB[0].Name != "id" {
		t.Fatalf("expected DB_B columns preserved on failure, got %+v, err=%v", colsB, err)
	}

	// Assert annotations, manual_links, context_presets, bundle_imports remain completely intact.
	anns, err := store.ListAnnotations(ctx, "", "")
	if err != nil || len(anns) != 1 || anns[0].Notes != "Must survive rescan" {
		t.Fatalf("expected annotations preserved, got %+v, err=%v", anns, err)
	}
	manuals, err := store.ListManualLinks(ctx)
	if err != nil || len(manuals) != 1 || manuals[0].ExternalLinkID != "ext-1" {
		t.Fatalf("expected manual_links preserved, got %+v, err=%v", manuals, err)
	}
	presets, err := store.ListContextPresets(ctx)
	if err != nil || len(presets) != 1 || presets[0].Name != "Facturacion" {
		t.Fatalf("expected context_presets preserved, got %+v, err=%v", presets, err)
	}
	hasHash, err := store.HasImportedBundleHash(ctx, "abc123")
	if err != nil || !hasHash {
		t.Fatalf("expected bundle_imports preserved, hasHash=%v, err=%v", hasHash, err)
	}
}

func TestAnnotationRevisionsSettingsAndCRUD(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	// App settings
	_, found, err := store.GetAppSetting(ctx, "disclaimer_accepted")
	if err != nil || found {
		t.Fatalf("expected missing setting, found=%v, err=%v", found, err)
	}
	if err := store.SetAppSetting(ctx, "disclaimer_accepted", `{"accepted":true}`); err != nil {
		t.Fatalf("SetAppSetting failed: %v", err)
	}
	val, found, err := store.GetAppSetting(ctx, "disclaimer_accepted")
	if err != nil || !found || val != `{"accepted":true}` {
		t.Fatalf("unexpected GetAppSetting result: val=%q, found=%v, err=%v", val, found, err)
	}

	// Annotation revision increment
	a1, err := store.UpsertAnnotation(ctx, AnnotationRecord{
		TargetKind: "column",
		TargetKey:  "srv1/db1/dbo/orders/status",
		Notes:      "Draft meaning",
		Source:     "ai_draft",
	})
	if err != nil || a1.Revision != 1 || a1.ID == "" {
		t.Fatalf("unexpected first UpsertAnnotation: %+v, err=%v", a1, err)
	}
	a2, err := store.UpsertAnnotation(ctx, AnnotationRecord{
		TargetKind: "column",
		TargetKey:  "srv1/db1/dbo/orders/status",
		Notes:      "Verified meaning",
		Source:     "ai_verified",
	})
	if err != nil || a2.Revision != 2 || a2.ID != a1.ID {
		t.Fatalf("expected revision 2 and preserved ID %q, got %+v, err=%v", a1.ID, a2, err)
	}

	if err := store.DeleteAnnotation(ctx, a2.ID); err != nil {
		t.Fatalf("DeleteAnnotation failed: %v", err)
	}
	anns, err := store.ListAnnotations(ctx, "column", "")
	if err != nil || len(anns) != 0 {
		t.Fatalf("expected 0 annotations after delete, got %+v, err=%v", anns, err)
	}
}

func TestStoreReadMethodsReopenAndWALMode(t *testing.T) {
	ctx := context.Background()
	store, dbPath, vault := openTestStore(t)

	// Verify WAL mode and foreign_keys pragma.
	var journalMode string
	if err := store.db.QueryRow(`PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode failed: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}
	var fkEnabled int
	if err := store.db.QueryRow(`PRAGMA foreign_keys;`).Scan(&fkEnabled); err != nil {
		t.Fatalf("query foreign_keys failed: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fkEnabled)
	}

	if err := store.UpsertServer(ctx, ServerRecord{
		ID:       "srv-1",
		Name:     "Alpha",
		Engine:   EngineMSSQL,
		Host:     "10.1.1.1",
		Port:     1433,
		AuthMode: AuthSQL,
		Username: "reader",
		TLSMode:  TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer failed: %v", err)
	}

	if err := store.CreateScanRun(ctx, ScanRun{
		ID:        "run-1",
		ServerID:  "srv-1",
		StartedAt: "2026-12-01T11:00:00Z",
		Status:    "running",
	}); err != nil {
		t.Fatalf("CreateScanRun failed: %v", err)
	}
	if err := store.FinishScanRun(ctx, ScanRun{
		ID:         "run-1",
		FinishedAt: "2026-12-01T11:01:00Z",
		Status:     "completed",
		StatsJSON:  `{"tables":2}`,
	}); err != nil {
		t.Fatalf("FinishScanRun failed: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "CoreDB", State: "ONLINE", Accessible: true},
		},
		Principals: []PrincipalRecord{
			{ID: "p-role-srv", Name: "srv_role", PrincipalType: "role"},
			{ID: "p-login", Name: "ro_login", PrincipalType: "login"},
		},
		Memberships: []MembershipRecord{
			{ID: "m-srv", MemberPrincipalID: "p-login", RolePrincipalID: "p-role-srv"},
		},
		Permissions: []PermissionRecord{
			{ID: "perm-srv", PrincipalID: "p-role-srv", ScopeType: "SERVER", PermissionName: "VIEW ANY DEFINITION", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta failed: %v", err)
	}

	if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "o-1", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
			{ID: "o-2", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Columns: []ColumnRecord{
			{ID: "c-1", ObjectID: "o-1", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
			{ID: "c-2", ObjectID: "o-2", OrdinalPos: 1, Name: "customer_id", DataType: "int", CheckOrEnumValues: "customer_id > 0"},
		},
		ForeignKeys: []ForeignKeyRecord{
			{ID: "fk-1", ConstraintName: "FK_Orders_Customers", SrcObjectID: "o-2", SrcColumn: "customer_id", DstObjectID: "o-1", DstColumn: "id"},
		},
		Principals: []PrincipalRecord{
			{ID: "p-db-user", Name: "db_reader", PrincipalType: "user"},
		},
		Permissions: []PermissionRecord{
			{ID: "perm-db", PrincipalID: "p-db-user", ScopeType: "OBJECT", ObjectName: "dbo.Customers", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot failed: %v", err)
	}

	// Verify list/read methods
	if srvs, err := store.ListServers(ctx); err != nil || len(srvs) != 1 || srvs[0].Host != "10.1.1.1" {
		t.Fatalf("ListServers unexpected: %+v, err=%v", srvs, err)
	}
	if runs, err := store.ListScanRuns(ctx, "srv-1"); err != nil || len(runs) != 1 || runs[0].Status != "completed" {
		t.Fatalf("ListScanRuns unexpected: %+v, err=%v", runs, err)
	}
	if dbs, err := store.ListDatabases(ctx, "srv-1"); err != nil || len(dbs) != 1 {
		t.Fatalf("ListDatabases unexpected: %+v, err=%v", dbs, err)
	}
	if allDBs, err := store.ListAllDatabases(ctx); err != nil || len(allDBs) != 1 {
		t.Fatalf("ListAllDatabases unexpected: %+v, err=%v", allDBs, err)
	}
	if fks, err := store.ListForeignKeys(ctx, "db-1"); err != nil || len(fks) != 1 || fks[0].ConstraintName != "FK_Orders_Customers" {
		t.Fatalf("ListForeignKeys unexpected: %+v, err=%v", fks, err)
	}
	if principals, err := store.ListPrincipals(ctx, "srv-1"); err != nil || len(principals) != 3 {
		t.Fatalf("ListPrincipals unexpected: %+v, err=%v", principals, err)
	}
	if memberships, err := store.ListMemberships(ctx, "srv-1"); err != nil || len(memberships) != 1 {
		t.Fatalf("ListMemberships unexpected: %+v, err=%v", memberships, err)
	}
	if perms, err := store.ListPermissions(ctx, "srv-1"); err != nil || len(perms) != 2 {
		t.Fatalf("ListPermissions unexpected: %+v, err=%v", perms, err)
	}

	// Verify cancelling context rolls back ReplaceDatabaseSnapshot cleanly.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.ReplaceDatabaseSnapshot(cancelCtx, "db-1", DatabaseSnapshot{
		Objects: []DBObjectRecord{{ID: "o-new", SchemaName: "dbo", Name: "Gone", ObjectType: "table"}},
	}); err == nil {
		t.Fatal("expected cancelled ReplaceDatabaseSnapshot to return error")
	}
	if objs, err := store.ListDBObjects(ctx, "db-1"); err != nil || len(objs) != 2 {
		t.Fatalf("expected prior objects preserved after cancel, got %+v, err=%v", objs, err)
	}

	// Verify manual links, context presets, and bundle imports delete/list.
	if err := store.SaveManualLink(ctx, ManualLinkRecord{ID: "ml-1", SourceServerID: "srv-1", TargetServerID: "srv-1", Label: "self"}); err != nil {
		t.Fatalf("SaveManualLink failed: %v", err)
	}
	if err := store.DeleteManualLink(ctx, "ml-1"); err != nil {
		t.Fatalf("DeleteManualLink failed: %v", err)
	}
	if mls, err := store.ListManualLinks(ctx); err != nil || len(mls) != 0 {
		t.Fatalf("expected 0 manual links, got %+v, err=%v", mls, err)
	}

	if err := store.SaveContextPreset(ctx, ContextPresetRecord{ID: "cp-1", Name: "Preset"}); err != nil {
		t.Fatalf("SaveContextPreset failed: %v", err)
	}
	if err := store.DeleteContextPreset(ctx, "cp-1"); err != nil {
		t.Fatalf("DeleteContextPreset failed: %v", err)
	}
	if cps, err := store.ListContextPresets(ctx); err != nil || len(cps) != 0 {
		t.Fatalf("expected 0 context presets, got %+v, err=%v", cps, err)
	}

	if err := store.RecordBundleImport(ctx, BundleImportRecord{ID: "bi-1", BundleID: "b-1", ContentSHA256: "hash1"}); err != nil {
		t.Fatalf("RecordBundleImport failed: %v", err)
	}
	if bis, err := store.ListBundleImports(ctx); err != nil || len(bis) != 1 {
		t.Fatalf("ListBundleImports unexpected: %+v, err=%v", bis, err)
	}

	// Close and reopen existing DB cleanly (migrations must be idempotent).
	if err := store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	reopened, err := Open(dbPath, vault)
	if err != nil {
		t.Fatalf("reopen store failed: %v", err)
	}
	defer reopened.Close()

	if err := reopened.DeleteServer(ctx, "srv-1"); err != nil {
		t.Fatalf("DeleteServer failed: %v", err)
	}
	if srvs, err := reopened.ListServers(ctx); err != nil || len(srvs) != 0 {
		t.Fatalf("expected 0 servers after delete, got %+v, err=%v", srvs, err)
	}
}

func TestStoreNonDestructiveMergeGetAnnotationLifecycleAndBundleTx(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	if err := store.UpsertServer(ctx, ServerRecord{
		ID:       "srv-1",
		Name:     "MainSQL",
		Engine:   EngineMSSQL,
		Host:     "10.0.0.10",
		Port:     1433,
		AuthMode: AuthSQL,
		Username: "ro",
		TLSMode:  TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	// 1. GetAnnotation: missing -> found -> decrypted.
	if _, found, err := store.GetAnnotation(ctx, "object", "srv-1/ERP/dbo.Orders"); err != nil || found {
		t.Fatalf("expected missing annotation, found=%v err=%v", found, err)
	}
	if _, err := store.UpsertAnnotation(ctx, AnnotationRecord{
		TargetKind: "object",
		TargetKey:  "srv-1/ERP/dbo.Orders",
		Notes:      "Primary order ledger",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	gotAnn, found, err := store.GetAnnotation(ctx, "object", "srv-1/ERP/dbo.Orders")
	if err != nil || !found || gotAnn.Notes != "Primary order ledger" || gotAnn.Revision != 1 {
		t.Fatalf("GetAnnotation mismatch: found=%v ann=%+v err=%v", found, gotAnn, err)
	}

	// 2. ReplaceServerMeta does NOT overwrite LastScannedAt; UpdateServerLastScannedAt updates it.
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "ERP", State: "ONLINE", Accessible: true},
			{ID: "db-old", ServerID: "srv-1", Name: "Legacy", State: "ONLINE", Accessible: true},
		},
		Principals: []PrincipalRecord{
			{ID: "sp-1", Name: "sa", PrincipalType: "SQL_LOGIN"},
			{ID: "sp-role", Name: "sysadmin", PrincipalType: "SERVER_ROLE"},
		},
		Memberships: []MembershipRecord{
			{ID: "sm-1", MemberPrincipalID: "sp-1", RolePrincipalID: "sp-role"},
		},
		Permissions: []PermissionRecord{
			{ID: "sperm-1", PrincipalID: "sp-1", ScopeType: "SERVER", PermissionName: "VIEW SERVER STATE", State: "GRANT"},
		},
		ExternalLinks: []ExternalLinkRecord{
			{ID: "slnk-1", SourceServerID: "srv-1", LinkType: "linked_server", Name: "LS_1", TargetHost: "10.0.0.50"},
		},
		ScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta seed: %v", err)
	}
	srvAfterMeta, err := store.GetServer(ctx, "srv-1")
	if err != nil || srvAfterMeta.LastScannedAt != "" {
		t.Fatalf("ReplaceServerMeta must not set LastScannedAt, got %q err=%v", srvAfterMeta.LastScannedAt, err)
	}
	if err := store.UpdateServerLastScannedAt(ctx, "srv-1", "2026-12-01T10:05:00Z"); err != nil {
		t.Fatalf("UpdateServerLastScannedAt: %v", err)
	}
	srvAfterUpdate, err := store.GetServer(ctx, "srv-1")
	if err != nil || srvAfterUpdate.LastScannedAt != "2026-12-01T10:05:00Z" {
		t.Fatalf("expected LastScannedAt updated, got %q err=%v", srvAfterUpdate.LastScannedAt, err)
	}

	// 3. PruneMissingDatabases + failed-section preservation in ReplaceServerMeta.
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "ERP", State: "ONLINE", Accessible: true},
		},
		PrincipalsFailed:      true,
		PermissionsFailed:     true,
		LinksFailed:           true,
		SessionsFailed:        true,
		PruneMissingDatabases: true,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta with failed flags: %v", err)
	}
	dbs, err := store.ListDatabases(ctx, "srv-1")
	if err != nil || len(dbs) != 1 || dbs[0].ID != "db-1" {
		t.Fatalf("expected db-old pruned leaving only db-1, got %+v err=%v", dbs, err)
	}
	if principals, err := store.ListPrincipals(ctx, "srv-1"); err != nil || len(principals) != 2 {
		t.Fatalf("expected principals preserved on PrincipalsFailed, got %+v err=%v", principals, err)
	}
	if perms, err := store.ListPermissions(ctx, "srv-1"); err != nil || len(perms) != 1 {
		t.Fatalf("expected permissions preserved on PermissionsFailed, got %+v err=%v", perms, err)
	}
	if links, err := store.ListExternalLinks(ctx, "srv-1"); err != nil || len(links) != 1 {
		t.Fatalf("expected links preserved on LinksFailed, got %+v err=%v", links, err)
	}

	// Also verify PreserveSecurity keeps principals/permissions when flags are false.
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "ERP", State: "ONLINE", Accessible: true},
		},
		PreserveSecurity: true,
		LinksFailed:      true,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta PreserveSecurity: %v", err)
	}
	if perms, err := store.ListPermissions(ctx, "srv-1"); err != nil || len(perms) != 1 {
		t.Fatalf("expected permissions preserved on PreserveSecurity, got %+v err=%v", perms, err)
	}

	// 4. Failed-section preservation in ReplaceDatabaseSnapshot.
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "o-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Routines: []RoutineRecord{
			{ID: "rt-1", SchemaName: "dbo", Name: "sp_Keep", RoutineType: "procedure", Definition: "SELECT 1"},
		},
		CodeReferences: []CodeReferenceRecord{
			{ID: "ref-1", SourceRoutineOrObjectName: "dbo.sp_Keep", SourceType: "procedure", TargetObjectRaw: "dbo.Orders", RefKind: "table"},
		},
		Principals: []PrincipalRecord{
			{ID: "dp-1", Name: "db_reader", PrincipalType: "SQL_USER"},
		},
		Permissions: []PermissionRecord{
			{ID: "dperm-1", PrincipalID: "dp-1", ScopeType: "OBJECT", ObjectName: "dbo.Orders", PermissionName: "SELECT", State: "GRANT"},
		},
		ExternalLinks: []ExternalLinkRecord{
			{ID: "dlnk-1", SourceServerID: "srv-1", LinkType: "synonym", Name: "dbo.syn_Orders", TargetHost: "SRV_2"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot seed: %v", err)
	}

	if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "o-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "o-2", SchemaName: "dbo", Name: "Invoices", ObjectType: "table"},
		},
		RoutinesFailed: true,
		SecurityFailed: true,
		LinksFailed:    true,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot with failed flags: %v", err)
	}
	if objs, err := store.ListDBObjects(ctx, "db-1"); err != nil || len(objs) != 2 {
		t.Fatalf("expected 2 updated objects, got %+v err=%v", objs, err)
	}
	if rts, err := store.ListRoutines(ctx, "db-1"); err != nil || len(rts) != 1 || rts[0].ID != "rt-1" {
		t.Fatalf("expected routine preserved on RoutinesFailed, got %+v err=%v", rts, err)
	}
	if refs, err := store.ListCodeReferences(ctx, "db-1"); err != nil || len(refs) != 1 {
		t.Fatalf("expected code reference preserved on RoutinesFailed, got %+v err=%v", refs, err)
	}
	if links, err := store.ListExternalLinks(ctx, "srv-1"); err != nil || len(links) != 2 {
		t.Fatalf("expected both server and db links preserved on LinksFailed, got %+v err=%v", links, err)
	}
	if perms, err := store.ListPermissions(ctx, "srv-1"); err != nil || len(perms) != 2 {
		t.Fatalf("expected db permissions preserved on SecurityFailed, got %+v err=%v", perms, err)
	}

	// 5. MarkInterruptedScanRuns transitions 'running' runs without touching 'completed' runs.
	if err := store.CreateScanRun(ctx, ScanRun{ID: "run-done", ServerID: "srv-1", Status: "completed", FinishedAt: "2026-12-01T10:00:00Z"}); err != nil {
		t.Fatalf("CreateScanRun run-done: %v", err)
	}
	if err := store.CreateScanRun(ctx, ScanRun{ID: "run-stale", ServerID: "srv-1", Status: "running"}); err != nil {
		t.Fatalf("CreateScanRun run-stale: %v", err)
	}
	if err := store.MarkInterruptedScanRuns(ctx); err != nil {
		t.Fatalf("MarkInterruptedScanRuns: %v", err)
	}
	runs, err := store.ListScanRuns(ctx, "srv-1")
	if err != nil || len(runs) != 2 {
		t.Fatalf("ListScanRuns: %+v err=%v", runs, err)
	}
	statusByID := map[string]ScanRun{}
	for _, r := range runs {
		statusByID[r.ID] = r
	}
	if statusByID["run-stale"].Status != "interrupted" || statusByID["run-stale"].FinishedAt == "" {
		t.Fatalf("expected run-stale interrupted with FinishedAt, got %+v", statusByID["run-stale"])
	}
	if statusByID["run-done"].Status != "completed" {
		t.Fatalf("expected run-done unchanged, got %+v", statusByID["run-done"])
	}

	// 6. ApplyBundleTx rolls back all writes on error and commits on nil.
	sentinel := errors.New("abort bundle")
	err = store.ApplyBundleTx(ctx, func(txStore *Store) error {
		if err := txStore.UpsertServer(ctx, ServerRecord{
			ID: "srv-tx", Name: "TxSrv", Engine: EnginePostgres, Host: "10.9.9.9", AuthMode: AuthPGPassword, Username: "ro", TLSMode: TLSTrue,
		}); err != nil {
			return err
		}
		if _, err := txStore.UpsertAnnotation(ctx, AnnotationRecord{
			TargetKind: "object", TargetKey: "srv-tx/db/public.t", Notes: "should rollback", Source: "human",
		}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error from ApplyBundleTx, got %v", err)
	}
	if srvs, err := store.ListServers(ctx); err != nil || len(srvs) != 1 {
		t.Fatalf("expected srv-tx rolled back, got %+v err=%v", srvs, err)
	}
	if _, found, err := store.GetAnnotation(ctx, "object", "srv-tx/db/public.t"); err != nil || found {
		t.Fatalf("expected annotation rolled back, found=%v err=%v", found, err)
	}

	if err := store.ApplyBundleTx(ctx, func(txStore *Store) error {
		return txStore.UpsertServer(ctx, ServerRecord{
			ID: "srv-tx", Name: "TxSrv", Engine: EnginePostgres, Host: "10.9.9.9", AuthMode: AuthPGPassword, Username: "ro", TLSMode: TLSTrue,
		})
	}); err != nil {
		t.Fatalf("ApplyBundleTx commit failed: %v", err)
	}
	if srvs, err := store.ListServers(ctx); err != nil || len(srvs) != 2 {
		t.Fatalf("expected srv-tx committed, got %+v err=%v", srvs, err)
	}
}
