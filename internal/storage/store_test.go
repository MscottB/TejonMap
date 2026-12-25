package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
		ID:                 "srv-1",
		Name:               "ERP Produccion",
		Engine:             EngineMSSQL,
		EngineVersion:      "15.0.2000.5",
		EngineMajorVersion: 15,
		EngineEdition:      "Standard Edition",
		Host:               "10.20.30.40",
		Port:               1433,
		DefaultDB:          "ERP",
		AuthMode:           AuthSQL,
		Username:           "svc_secret",
		TLSMode:            TLSTrue,
		TrustServerCert:    true,
		LastAuditStatus:    AuditGreen,
		LastAuditJSON:      `{"status":"green","secret_host":"10.20.30.40"}`,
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
	if err != nil || len(dbs) != 2 {
		t.Fatalf("D12: expected both db-1 and db-old preserved (db-old marked not visible), got %+v err=%v", dbs, err)
	}
	var dbOldFound bool
	for _, d := range dbs {
		if d.ID == "db-old" {
			dbOldFound = true
			if d.State != DatabaseStateNotVisibleInLastScan || d.Accessible {
				t.Fatalf("D12: expected db-old marked NOT_VISIBLE_IN_LAST_SCAN & inaccessible, got %+v", d)
			}
		}
	}
	if !dbOldFound {
		t.Fatalf("D12: expected db-old preserved, got %+v", dbs)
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

func TestReplaceServerMetaReplacesLatestSessionSnapshots(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	if err := store.UpsertServer(ctx, ServerRecord{
		ID: "srv-1", Name: "SQL-1", Engine: EngineMSSQL, Host: "10.0.0.10", AuthMode: AuthSQL, Username: "ro", TLSMode: TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.CreateScanRun(ctx, ScanRun{ID: "run-1", ServerID: "srv-1", Status: "completed"}); err != nil {
		t.Fatalf("CreateScanRun run-1: %v", err)
	}
	if err := store.CreateScanRun(ctx, ScanRun{ID: "run-2", ServerID: "srv-1", Status: "completed"}); err != nil {
		t.Fatalf("CreateScanRun run-2: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Sessions: []SessionSnapshotRecord{
			{ID: "sess-old", ScanRunID: "run-1", ServerID: "srv-1", ClientHost: "HOST-OLD", ClientIP: "10.1.1.1", AppName: "OldApp", SessionCount: 2},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta 1: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Sessions: []SessionSnapshotRecord{
			{ID: "sess-new", ScanRunID: "run-2", ServerID: "srv-1", ClientHost: "HOST-NEW", ClientIP: "10.1.1.2", AppName: "NewApp", SessionCount: 5},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta 2: %v", err)
	}

	snaps, err := store.ListSessionSnapshots(ctx, "srv-1")
	if err != nil || len(snaps) != 1 || snaps[0].ID != "sess-new" {
		t.Fatalf("expected only latest session snapshot sess-new, got %+v err=%v", snaps, err)
	}

	// SessionsFailed preserves existing session snapshots.
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		SessionsFailed: true,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta 3 (SessionsFailed): %v", err)
	}
	snaps, err = store.ListSessionSnapshots(ctx, "srv-1")
	if err != nil || len(snaps) != 1 || snaps[0].ID != "sess-new" {
		t.Fatalf("expected sess-new preserved on SessionsFailed, got %+v err=%v", snaps, err)
	}
}

func TestStoreDiskPoolForeignKeysAndCascadeDelete(t *testing.T) {
	ctx := context.Background()
	store, _, vault := openTestStore(t)

	// Hold 4 concurrent connections open simultaneously to verify DSN PRAGMAs apply to every pooled conn.
	conns := make([]*sql.Conn, 4)
	for i := range conns {
		c, err := store.db.Conn(ctx)
		if err != nil {
			t.Fatalf("acquire conn %d: %v", i, err)
		}
		conns[i] = c
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(conns))
	for i, c := range conns {
		wg.Add(1)
		go func(idx int, conn *sql.Conn) {
			defer wg.Done()
			var fk int
			if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys;`).Scan(&fk); err != nil {
				errs <- fmt.Errorf("conn %d query foreign_keys: %w", idx, err)
				return
			}
			if fk != 1 {
				errs <- fmt.Errorf("conn %d foreign_keys = %d, want 1", idx, fk)
			}
		}(i, c)
	}
	wg.Wait()
	for _, c := range conns {
		_ = c.Close()
	}
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	// Verify :memory: and custom file: DSNs also enforce foreign_keys.
	memStore, err := Open(":memory:", vault)
	if err != nil {
		t.Fatalf("Open :memory:: %v", err)
	}
	var memFK int
	if err := memStore.db.QueryRow(`PRAGMA foreign_keys;`).Scan(&memFK); err != nil || memFK != 1 {
		_ = memStore.Close()
		t.Fatalf(":memory: foreign_keys = %d, err=%v", memFK, err)
	}
	_ = memStore.Close()

	// Verify ON DELETE CASCADE from server -> databases -> db_objects -> columns.
	if err := store.UpsertServer(ctx, ServerRecord{
		ID: "srv-c", Name: "CascadeSrv", Engine: EnginePostgres, Host: "10.0.0.5", AuthMode: AuthPGPassword, Username: "ro", TLSMode: TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-c", ServerMetaSnapshot{
		Databases: []DatabaseRecord{{ID: "db-c", ServerID: "srv-c", Name: "DB_C", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-c", DatabaseSnapshot{
		Objects: []DBObjectRecord{{ID: "obj-c", DatabaseID: "db-c", SchemaName: "public", Name: "items", ObjectType: "table"}},
		Columns: []ColumnRecord{{ID: "col-c", ObjectID: "obj-c", OrdinalPos: 1, Name: "id", DataType: "int"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	if err := store.DeleteServer(ctx, "srv-c"); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	if _, err := store.GetDatabase(ctx, "db-c"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected db-c cascaded out, got err=%v", err)
	}
	if _, err := store.GetDBObjectByID(ctx, "obj-c"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected obj-c cascaded out, got err=%v", err)
	}
	if cols, err := store.ListColumns(ctx, "obj-c"); err != nil || len(cols) != 0 {
		t.Fatalf("expected columns cascaded out, got %+v err=%v", cols, err)
	}
}

func TestStoreTargetedQueriesSearchAndBatchLoaders(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	if err := store.UpsertServer(ctx, ServerRecord{
		ID: "srv-1", Name: "ERP-Prod", Engine: EngineMSSQL, Host: "10.0.0.10", AuthMode: AuthSQL, Username: "ro", TLSMode: TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "BillingDB", State: "ONLINE", Accessible: true},
			{ID: "db-2", ServerID: "srv-1", Name: "AuditDB", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	// Build >450 objects/columns/routines across db-1 and db-2 to test batch chunking (>400).
	const totalObjs = 460
	objs1 := make([]DBObjectRecord, 0, totalObjs)
	cols1 := make([]ColumnRecord, 0, totalObjs)
	rts1 := make([]RoutineRecord, 0, totalObjs)
	objIDs := make([]string, 0, totalObjs)
	rtIDs := make([]string, 0, totalObjs)
	for i := 0; i < totalObjs; i++ {
		oid := fmt.Sprintf("obj-%03d", i)
		oname := fmt.Sprintf("Table_%03d", i)
		desc := ""
		if i == 5 {
			oname = "Invoices_100%_Match"
			desc = "Master billing ledger"
		}
		objs1 = append(objs1, DBObjectRecord{
			ID: oid, DatabaseID: "db-1", SchemaName: "dbo", Name: oname, ObjectType: "table", Description: desc,
		})
		cols1 = append(cols1, ColumnRecord{
			ID: fmt.Sprintf("col-%03d", i), ObjectID: oid, OrdinalPos: 1, Name: fmt.Sprintf("col_%03d", i),
			DataType: "varchar(50)", CheckOrEnumValues: fmt.Sprintf("val_%03d", i),
		})
		rid := fmt.Sprintf("rt-%03d", i)
		rts1 = append(rts1, RoutineRecord{
			ID: rid, DatabaseID: "db-1", SchemaName: "dbo", Name: fmt.Sprintf("usp_Proc_%03d", i),
			RoutineType: "procedure", Definition: fmt.Sprintf("SELECT %d FROM dbo.%s", i, oname),
		})
		objIDs = append(objIDs, oid)
		rtIDs = append(rtIDs, rid)
	}
	fks1 := []ForeignKeyRecord{
		{ID: "fk-1", DatabaseID: "db-1", ConstraintName: "FK_1_0", SrcObjectID: "obj-001", SrcColumn: "col_001", DstObjectID: "obj-000", DstColumn: "col_000"},
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		Objects:     objs1,
		Columns:     cols1,
		ForeignKeys: fks1,
		Routines:    rts1,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-1: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-2", DatabaseSnapshot{
		Objects: []DBObjectRecord{
			{ID: "obj-d2", DatabaseID: "db-2", SchemaName: "audit", Name: "AuditLog", ObjectType: "table"},
			{ID: "obj-d2-ref", DatabaseID: "db-2", SchemaName: "audit", Name: "AuditBatch", ObjectType: "table"},
		},
		Columns: []ColumnRecord{
			{ID: "col-d2", ObjectID: "obj-d2", OrdinalPos: 1, Name: "invoice_status", DataType: "char(1)", Description: "Invoice state code"},
		},
		ForeignKeys: []ForeignKeyRecord{
			{ID: "fk-2", DatabaseID: "db-2", ConstraintName: "FK_Audit", SrcObjectID: "obj-d2", SrcColumn: "id", DstObjectID: "obj-d2-ref", DstColumn: "id"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db-2: %v", err)
	}

	// Single-record getters.
	dbRec, err := store.GetDatabase(ctx, "db-1")
	if err != nil || dbRec.Name != "BillingDB" {
		t.Fatalf("GetDatabase: %+v err=%v", dbRec, err)
	}
	if _, err := store.GetDatabase(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected ErrNoRows for missing database, got %v", err)
	}

	objRec, err := store.GetDBObjectByID(ctx, "obj-005")
	if err != nil || objRec.Name != "Invoices_100%_Match" {
		t.Fatalf("GetDBObjectByID: %+v err=%v", objRec, err)
	}
	if _, err := store.GetDBObjectByID(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected ErrNoRows for missing object, got %v", err)
	}

	rtRec, err := store.GetRoutineByID(ctx, "rt-005")
	if err != nil || rtRec.Definition != "SELECT 5 FROM dbo.Invoices_100%_Match" {
		t.Fatalf("GetRoutineByID: %+v err=%v", rtRec, err)
	}
	if _, err := store.GetRoutineByID(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected ErrNoRows for missing routine, got %v", err)
	}

	// ListRoutinesMetadata skips decrypting definitions.
	metaRts, err := store.ListRoutinesMetadata(ctx, "db-1")
	if err != nil || len(metaRts) != totalObjs {
		t.Fatalf("ListRoutinesMetadata count=%d err=%v", len(metaRts), err)
	}
	for _, r := range metaRts {
		if r.Definition != "" {
			t.Fatalf("expected empty Definition from ListRoutinesMetadata, got %q", r.Definition)
		}
	}

	// SearchDBObjects escapes % / _ and joins server/database names.
	objHits, err := store.SearchDBObjects(ctx, "100%_match", 10)
	if err != nil || len(objHits) != 1 || objHits[0].ID != "obj-005" || objHits[0].ServerName != "ERP-Prod" || objHits[0].DatabaseName != "BillingDB" {
		t.Fatalf("SearchDBObjects unexpected: %+v err=%v", objHits, err)
	}
	limitedHits, err := store.SearchDBObjects(ctx, "Table_", 5)
	if err != nil || len(limitedHits) != 5 {
		t.Fatalf("SearchDBObjects limit=5 expected 5 hits, got %d err=%v", len(limitedHits), err)
	}

	// SearchColumns joins db_objects and databases.
	colHits, err := store.SearchColumns(ctx, "invoice_status", 10)
	if err != nil || len(colHits) != 1 || colHits[0].ObjectName != "AuditLog" || colHits[0].DatabaseName != "AuditDB" || colHits[0].SchemaName != "audit" {
		t.Fatalf("SearchColumns unexpected: %+v err=%v", colHits, err)
	}

	// Batch loaders across >450 IDs (chunked <= 400).
	gotObjs, err := store.ListDBObjectsByIDs(ctx, objIDs)
	if err != nil || len(gotObjs) != totalObjs {
		t.Fatalf("ListDBObjectsByIDs len=%d err=%v", len(gotObjs), err)
	}
	gotCols, err := store.ListColumnsByObjectIDs(ctx, objIDs)
	if err != nil || len(gotCols) != totalObjs {
		t.Fatalf("ListColumnsByObjectIDs len=%d err=%v", len(gotCols), err)
	}
	gotRts, err := store.ListRoutinesByIDs(ctx, rtIDs)
	if err != nil || len(gotRts) != totalObjs || gotRts[5].Definition != "SELECT 5 FROM dbo.Invoices_100%_Match" {
		t.Fatalf("ListRoutinesByIDs len=%d rt5=%q err=%v", len(gotRts), gotRts[5].Definition, err)
	}
	gotFKs, err := store.ListForeignKeysByDatabaseIDs(ctx, []string{"db-1", "db-2"})
	if len(gotFKs) != 2 {
		t.Fatalf("ListForeignKeysByDatabaseIDs len=%d err=%v", len(gotFKs), err)
	}
}

func TestDuplicatePermissionAndMembershipIDsDoNotFailSnapshot(t *testing.T) {
	store, _, _ := openTestStore(t)
	defer store.Close()

	ctx := context.Background()
	if err := store.UpsertServer(ctx, ServerRecord{
		ID:     "srv-dup",
		Name:   "SQL-DUP",
		Engine: EngineMSSQL,
		Host:   "localhost",
		Port:   1433,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}

	if err := store.ReplaceServerMeta(ctx, "srv-dup", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-dup", Name: "GSYS_Estacionamientos", State: "ONLINE", Accessible: true},
		},
		Principals: []PrincipalRecord{
			{ID: "sprin-2", Name: "public", PrincipalType: "SERVER_ROLE"},
			{ID: "sprin-3", Name: "sysadmin", PrincipalType: "SERVER_ROLE", IsSuperuserOrSysadmin: true},
		},
		Memberships: []MembershipRecord{
			{ID: "smem-1", MemberPrincipalID: "sprin-2", RolePrincipalID: "sprin-3"},
			{ID: "smem-1", MemberPrincipalID: "sprin-2", RolePrincipalID: "sprin-3"},
		},
		Permissions: []PermissionRecord{
			{ID: "sperm-dup", PrincipalID: "sprin-2", ScopeType: "ENDPOINT", ObjectName: "TSQL Local Machine", PermissionName: "CONNECT", State: "GRANT"},
			{ID: "sperm-dup", PrincipalID: "sprin-2", ScopeType: "ENDPOINT", ObjectName: "TSQL Local Machine", PermissionName: "CONNECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta with duplicate IDs failed: %v", err)
	}

	if err := store.ReplaceDatabaseSnapshot(ctx, "db-dup", DatabaseSnapshot{
		Principals: []PrincipalRecord{
			{ID: "dprin-1", Name: "dbo", PrincipalType: "SQL_USER"},
		},
		Permissions: []PermissionRecord{
			{ID: "dperm-dup", PrincipalID: "dprin-1", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Tickets", PermissionName: "SELECT", State: "GRANT"},
			{ID: "dperm-dup", PrincipalID: "dprin-1", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Tickets", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot with duplicate IDs failed: %v", err)
	}

	perms, err := store.ListPermissions(ctx, "srv-dup")
	if err != nil || len(perms) != 2 {
		t.Fatalf("ListPermissions expected 2 deduplicated rows (1 server + 1 db), got %d err=%v", len(perms), err)
	}
}

func TestSavedQueriesAndCatalogBookmarksLifecycle(t *testing.T) {
	store, dbPath, _ := openTestStore(t)
	defer store.Close()

	ctx := context.Background()
	if err := store.UpsertServer(ctx, ServerRecord{
		ID:     "srv-q",
		Name:   "ProdSQL",
		Engine: EngineMSSQL,
		Host:   "10.0.0.5",
		Port:   1433,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-q", ServerMetaSnapshot{
		Databases: []DatabaseRecord{{ID: "db-q", Name: "ERP", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	// 1. SavedQuery encrypts sql_text at rest, normalizes tags, sorts favorites first, preserves created_at.
	q1, err := store.SaveSavedQuery(ctx, SavedQueryRecord{
		ServerID:           "srv-q",
		DatabaseID:         "db-q",
		DatabaseName:       "ERP",
		Title:              "Ordenes abiertas",
		Description:        "Consulta de pendientes",
		SQLText:            "SELECT TOP 50 id, status FROM dbo.Orders WHERE status = 'OPEN'",
		GroupName:          "Cobros",
		Tags:               []string{"ejemplo", "Cobros", "EJEMPLO"},
		IsFavorite:         false,
		RelatedRoutineID:   "rt-1",
		RecommendedAccount: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery q1: %v", err)
	}
	if q1.ID == "" || len(q1.Tags) != 2 {
		t.Fatalf("unexpected q1 normalized fields: %+v", q1)
	}

	q2, err := store.SaveSavedQuery(ctx, SavedQueryRecord{
		ServerID:     "srv-q",
		DatabaseID:   "db-q",
		DatabaseName: "ERP",
		Title:        "Resumen diario",
		SQLText:      "SELECT COUNT(*) AS total FROM dbo.Orders",
		GroupName:    "Reportes",
		IsFavorite:   true,
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery q2: %v", err)
	}

	// Raw SQLite inspection confirms sql_text is encrypted with enc: prefix and never plaintext SELECT.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	defer rawDB.Close()
	var rawSQL string
	if err := rawDB.QueryRow(`SELECT sql_text FROM saved_queries WHERE id = ?`, q1.ID).Scan(&rawSQL); err != nil {
		t.Fatalf("scan raw sql_text: %v", err)
	}
	if !strings.HasPrefix(rawSQL, "enc:") || strings.Contains(rawSQL, "SELECT TOP 50") {
		t.Fatalf("expected encrypted sql_text at rest, got %q", rawSQL)
	}

	gotQ1, err := store.GetSavedQuery(ctx, q1.ID)
	if err != nil || gotQ1.SQLText != q1.SQLText {
		t.Fatalf("GetSavedQuery mismatch: got=%+v err=%v", gotQ1, err)
	}

	// Update q1 and check created_at preserved.
	q1Updated, err := store.SaveSavedQuery(ctx, SavedQueryRecord{
		ID:           q1.ID,
		ServerID:     "srv-q",
		DatabaseID:   "db-q",
		DatabaseName: "ERP",
		Title:        "Ordenes abiertas v2",
		SQLText:      "SELECT id FROM dbo.Orders",
		IsFavorite:   false,
	})
	if err != nil || q1Updated.CreatedAt != q1.CreatedAt {
		t.Fatalf("expected created_at %q preserved, got %+v err=%v", q1.CreatedAt, q1Updated, err)
	}

	listQ, err := store.ListSavedQueries(ctx)
	if err != nil || len(listQ) != 2 || listQ[0].ID != q2.ID {
		t.Fatalf("expected favorite q2 first in ListSavedQueries, got %+v err=%v", listQ, err)
	}

	if err := store.DeleteSavedQuery(ctx, q1.ID); err != nil {
		t.Fatalf("DeleteSavedQuery: %v", err)
	}
	if _, err := store.GetSavedQuery(ctx, q1.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows after DeleteSavedQuery, got %v", err)
	}

	// 2. CatalogBookmark upserts uniquely by (target_kind, target_id) and encrypts notes at rest.
	bm1, err := store.UpsertCatalogBookmark(ctx, CatalogBookmarkRecord{
		TargetKind:         "ROUTINE",
		TargetID:           "rt-close",
		ServerID:           "srv-q",
		DatabaseID:         "db-q",
		Label:              "dbo.sp_CloseOrder",
		GroupName:          "Ejemplos SP",
		Tags:               []string{"ejemplo", "EJEMPLO", "cierre"},
		IsFavorite:         true,
		RecommendedAccount: "app_writer",
		Notes:              "Ejecutar al cierre de turno con @CajaId",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogBookmark insert: %v", err)
	}

	var rawNotes string
	if err := rawDB.QueryRow(`SELECT notes FROM catalog_bookmarks WHERE id = ?`, bm1.ID).Scan(&rawNotes); err != nil {
		t.Fatalf("scan raw bookmark notes: %v", err)
	}
	if !strings.HasPrefix(rawNotes, "enc:") || strings.Contains(rawNotes, "CajaId") {
		t.Fatalf("expected encrypted bookmark notes at rest, got %q", rawNotes)
	}

	bmUpdated, err := store.UpsertCatalogBookmark(ctx, CatalogBookmarkRecord{
		TargetKind:         "routine",
		TargetID:           "rt-close",
		ServerID:           "srv-q",
		DatabaseID:         "db-q",
		Label:              "dbo.sp_CloseOrder",
		GroupName:          "Cierre",
		Tags:               []string{"critico"},
		IsFavorite:         false,
		RecommendedAccount: "tejonmap_ro",
		Notes:              "Actualizado",
	})
	if err != nil || bmUpdated.ID != bm1.ID {
		t.Fatalf("expected upsert same ID %q, got %+v err=%v", bm1.ID, bmUpdated, err)
	}
	bms, err := store.ListCatalogBookmarks(ctx)
	if err != nil || len(bms) != 1 || bms[0].Notes != "Actualizado" {
		t.Fatalf("unexpected ListCatalogBookmarks: %+v err=%v", bms, err)
	}
	if err := store.DeleteCatalogBookmark(ctx, "routine", "rt-close"); err != nil {
		t.Fatalf("DeleteCatalogBookmark: %v", err)
	}
	if afterDel, err := store.ListCatalogBookmarks(ctx); err != nil || len(afterDel) != 0 {
		t.Fatalf("expected 0 bookmarks after delete, got %+v err=%v", afterDel, err)
	}
}

func TestMigration003BookmarksSetNullDeleteServerCleansAnnotationsAndPreservesConstraints(t *testing.T) {
	store, _, _ := openTestStore(t)
	defer store.Close()

	ctx := context.Background()
	if err := store.UpsertServer(ctx, ServerRecord{
		ID: "srv-m3", Name: "SQL-M3", Engine: EngineMSSQL, Host: "10.0.0.1", Port: 1433, AuthMode: AuthSQL, TLSMode: TLSTrue,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-m3", ServerMetaSnapshot{
		Databases: []DatabaseRecord{{ID: "db-m3", Name: "CoreERP", State: "ONLINE", Accessible: true}},
		ExternalLinks: []ExternalLinkRecord{
			{ID: "lnk-linked", SourceServerID: "srv-m3", LinkType: "linked_server", Name: "LS_1", TargetHost: "10.0.0.2"},
			{ID: "lnk-job", SourceServerID: "srv-m3", LinkType: "job_step", Name: "Job_Nightly", TargetHost: "ERP"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta 1: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-m3", DatabaseSnapshot{
		ServerID: "srv-m3",
		Objects:  []DBObjectRecord{{ID: "obj-m3", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}},
		Columns:  []ColumnRecord{{ID: "col-m3", ObjectID: "obj-m3", OrdinalPos: 1, Name: "Status", DataType: "varchar(20)", CheckOrEnumValues: "('OPEN','CLOSED')"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot 1: %v", err)
	}

	// Bookmark with database_id must survive database pruning with database_id SET NULL.
	if _, err := store.UpsertCatalogBookmark(ctx, CatalogBookmarkRecord{
		TargetKind: "object",
		TargetID:   "obj-m3",
		ServerID:   "srv-m3",
		DatabaseID: "db-m3",
		Label:      "dbo.Orders",
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}

	// ConstraintsFailed preserves previous check_or_enum_values.
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-m3", DatabaseSnapshot{
		ServerID:          "srv-m3",
		Objects:           []DBObjectRecord{{ID: "obj-m3", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}},
		Columns:           []ColumnRecord{{ID: "col-m3", ObjectID: "obj-m3", OrdinalPos: 1, Name: "Status", DataType: "varchar(20)", CheckOrEnumValues: ""}},
		ConstraintsFailed: true,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot 2 ConstraintsFailed: %v", err)
	}
	cols, err := store.ListColumns(ctx, "obj-m3")
	if err != nil || len(cols) != 1 || cols[0].CheckOrEnumValues != "('OPEN','CLOSED')" {
		t.Fatalf("expected CheckOrEnumValues preserved on ConstraintsFailed, got %+v err=%v", cols, err)
	}

	// JobStepsFailed preserves job_step links while replacing linked_server links.
	if err := store.ReplaceServerMeta(ctx, "srv-m3", ServerMetaSnapshot{
		Databases:      []DatabaseRecord{{ID: "db-m3", Name: "CoreERP", State: "ONLINE", Accessible: true}},
		ExternalLinks:  []ExternalLinkRecord{{ID: "lnk-linked-2", SourceServerID: "srv-m3", LinkType: "linked_server", Name: "LS_2", TargetHost: "10.0.0.3"}},
		JobStepsFailed: true,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta 2 JobStepsFailed: %v", err)
	}
	links, err := store.ListExternalLinks(ctx, "srv-m3")
	if err != nil || len(links) != 2 {
		t.Fatalf("expected both new linked_server and preserved job_step link, got %+v err=%v", links, err)
	}

	// Empty database list must NOT delete existing databases (marks them NOT_VISIBLE_IN_LAST_SCAN instead).
	if err := store.ReplaceServerMeta(ctx, "srv-m3", ServerMetaSnapshot{
		Databases:             nil,
		PruneMissingDatabases: true,
		PreserveSecurity:      true,
	}); err != nil {
		t.Fatalf("ReplaceServerMeta mark missing DBs: %v", err)
	}
	if m3DBs, err := store.ListDatabases(ctx, "srv-m3"); err != nil || len(m3DBs) != 1 || m3DBs[0].State != DatabaseStateNotVisibleInLastScan {
		t.Fatalf("D12: expected db-m3 preserved as NOT_VISIBLE_IN_LAST_SCAN on empty list, got %+v err=%v", m3DBs, err)
	}
	// Explicit DeleteDatabase removes the database while preserving bookmark with NULL database_id!
	if err := store.DeleteDatabase(ctx, "db-m3"); err != nil {
		t.Fatalf("DeleteDatabase: %v", err)
	}
	bms, err := store.ListCatalogBookmarks(ctx)
	if err != nil || len(bms) != 1 || bms[0].DatabaseID != "" {
		t.Fatalf("expected bookmark preserved with empty DatabaseID after DB delete, got %+v err=%v", bms, err)
	}

	// Check indexes created by migration 003.
	var idxCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name IN ('idx_foreign_keys_src_object_id','idx_foreign_keys_dst_object_id','idx_catalog_bookmarks_database_id','idx_saved_queries_database_id','idx_external_links_resolved')`).Scan(&idxCount); err != nil || idxCount != 5 {
		t.Fatalf("expected 5 migration 003 performance indexes, got %d (err=%v)", idxCount, err)
	}

	// DeleteServer removes server annotations in the same transaction.
	if _, err := store.UpsertAnnotation(ctx, AnnotationRecord{TargetKind: "server", TargetKey: "srv-m3", Notes: "Srv note", Source: "human"}); err != nil {
		t.Fatalf("UpsertAnnotation server: %v", err)
	}
	if _, err := store.UpsertAnnotation(ctx, AnnotationRecord{TargetKind: "object", TargetKey: "srv-m3/CoreERP/dbo.Orders", Notes: "Obj note", Source: "human"}); err != nil {
		t.Fatalf("UpsertAnnotation obj: %v", err)
	}
	if _, err := store.UpsertAnnotation(ctx, AnnotationRecord{TargetKind: "object", TargetKey: "srv-other/CoreERP/dbo.Orders", Notes: "Keep other", Source: "human"}); err != nil {
		t.Fatalf("UpsertAnnotation other: %v", err)
	}
	if err := store.DeleteServer(ctx, "srv-m3"); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	anns, err := store.ListAnnotations(ctx, "", "")
	if err != nil || len(anns) != 1 || anns[0].TargetKey != "srv-other/CoreERP/dbo.Orders" {
		t.Fatalf("expected srv-m3 annotations cleaned on DeleteServer, remaining: %+v err=%v", anns, err)
	}
}

func TestG21DeleteDatabaseCaseSensitiveOnPostgres(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)
	defer store.Close()

	if err := store.UpsertServer(ctx, ServerRecord{
		ID: "srv-pg-cs", Name: "PG", Engine: EnginePostgres, Host: "10.0.0.2", Port: 5432,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-pg-cs", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-lower", ServerID: "srv-pg-cs", Name: "app", State: "ONLINE", Accessible: true},
			{ID: "db-upper", ServerID: "srv-pg-cs", Name: "App", State: "ONLINE", Accessible: true},
		},
		UsageStats: []ObjectUsageStatRecord{
			{ID: "u-lower", ServerID: "srv-pg-cs", Scope: "database", DatabaseName: "app", ReadOps: 5, CapturedAt: "2026-12-01T00:00:00Z"},
			{ID: "u-upper", ServerID: "srv-pg-cs", Scope: "database", DatabaseName: "App", ReadOps: 99, CapturedAt: "2026-12-01T00:00:00Z"},
		},
		Activity: []ActivityStatRecord{
			{ID: "a-lower", ServerID: "srv-pg-cs", Kind: "routine", DatabaseName: "app", Name: "fn1", RunCount: 1, CapturedAt: "2026-12-01T00:00:00Z"},
			{ID: "a-upper", ServerID: "srv-pg-cs", Kind: "routine", DatabaseName: "App", Name: "fn2", RunCount: 42, CapturedAt: "2026-12-01T00:00:00Z"},
		},
		ActivityKinds: []string{"routine"},
		ScannedAt:     "2026-12-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	if err := store.DeleteDatabase(ctx, "db-lower"); err != nil {
		t.Fatalf("DeleteDatabase(db-lower): %v", err)
	}
	usage, err := store.ListObjectUsageStats(ctx, "srv-pg-cs", "database")
	if err != nil {
		t.Fatalf("ListObjectUsageStats: %v", err)
	}
	if len(usage) != 1 || usage[0].DatabaseName != "App" {
		t.Fatalf("G21.4 expected App usage stats preserved after deleting app, got %+v", usage)
	}
	act, err := store.ListActivityStats(ctx, "srv-pg-cs")
	if err != nil {
		t.Fatalf("ListActivityStats: %v", err)
	}
	if len(act) != 1 || act[0].DatabaseName != "App" {
		t.Fatalf("G21.4 expected App activity stats preserved after deleting app, got %+v", act)
	}
}

func TestServerOverrideFieldsEncryptedRoundTrip(t *testing.T) {
	ctx := context.Background()
	store, dbPath, _ := openTestStore(t)

	srv := ServerRecord{
		ID:                   "srv-amber-1",
		Name:                 "Prod-Amber",
		Engine:               EngineMSSQL,
		Host:                 "10.30.40.50",
		Port:                 1433,
		AuthMode:             AuthSQL,
		Username:             "sa_audit",
		TLSMode:              TLSTrue,
		ROOverrideAllowed:    true,
		ROOverrideMode:       "24h",
		ROOverrideExpiresAt:  "2026-12-05T12:00:00Z",
		ROOverrideReason:     "Incident INC-9988 emergency catalog inspection",
		ROOverrideTicket:     "CHG-2026-441",
		ROOverrideActor:      `CORP\dba_operator`,
		ROOverrideAcceptedAt: "2026-12-04T12:00:00Z",
		ROOverrideAuditCodes: `["EXCESSIVE_SERVER_ROLE|Login belongs to sysadmin"]`,
		LastAuditStatus:      AuditAmber,
		LastAuditJSON:        `{"status":"amber"}`,
	}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer failed: %v", err)
	}

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite failed: %v", err)
	}
	defer rawDB.Close()

	var rawReason, rawTicket, rawActor, rawMode, rawExpires, rawAccepted, rawCodes string
	if err := rawDB.QueryRow(`
		SELECT ro_override_mode, ro_override_expires_at, ro_override_reason,
		       ro_override_ticket, ro_override_actor, ro_override_accepted_at, ro_override_audit_codes
		FROM servers WHERE id = ?`, srv.ID).Scan(
		&rawMode, &rawExpires, &rawReason, &rawTicket, &rawActor, &rawAccepted, &rawCodes,
	); err != nil {
		t.Fatalf("query raw server override columns failed: %v", err)
	}

	for name, val := range map[string]string{
		"ro_override_reason": rawReason,
		"ro_override_ticket": rawTicket,
		"ro_override_actor":  rawActor,
	} {
		if !strings.HasPrefix(val, "enc:v1:") {
			t.Fatalf("expected %s to be encrypted with enc:v1: prefix, got %q", name, val)
		}
	}
	if strings.Contains(rawReason, "INC-9988") || strings.Contains(rawTicket, "CHG-2026-441") || strings.Contains(rawActor, "dba_operator") {
		t.Fatalf("raw SQLite columns leaked plaintext override metadata")
	}
	if rawMode != "24h" || rawExpires != srv.ROOverrideExpiresAt || rawAccepted != srv.ROOverrideAcceptedAt || rawCodes != srv.ROOverrideAuditCodes {
		t.Fatalf("unexpected non-encrypted override columns: mode=%q expires=%q accepted=%q codes=%q", rawMode, rawExpires, rawAccepted, rawCodes)
	}

	got, err := store.GetServer(ctx, srv.ID)
	if err != nil {
		t.Fatalf("GetServer failed: %v", err)
	}
	if !got.ROOverrideAllowed ||
		got.ROOverrideMode != srv.ROOverrideMode ||
		got.ROOverrideExpiresAt != srv.ROOverrideExpiresAt ||
		got.ROOverrideReason != srv.ROOverrideReason ||
		got.ROOverrideTicket != srv.ROOverrideTicket ||
		got.ROOverrideActor != srv.ROOverrideActor ||
		got.ROOverrideAcceptedAt != srv.ROOverrideAcceptedAt ||
		got.ROOverrideAuditCodes != srv.ROOverrideAuditCodes {
		t.Fatalf("GetServer override mismatch: got %+v, want %+v", got, srv)
	}

	listed, err := store.ListServers(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListServers failed: len=%d err=%v", len(listed), err)
	}
	if listed[0] != got {
		t.Fatalf("ListServers[0] mismatch: got %+v, want %+v", listed[0], got)
	}
}

func TestPreMigrationBackupAtomicAndAbortsOnErrorA7(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "vault.db")
	if err := os.WriteFile(dbPath, []byte("sqlite-payload-v1"), 0o600); err != nil {
		t.Fatalf("write dummy db: %v", err)
	}

	// 1. Create 4 backups -> atomic rename leaves no .tmp and rotates to keep maxPreMigrateBackups (3).
	for i := 0; i < 4; i++ {
		if err := backupDatabaseBeforeMigration(dbPath); err != nil {
			t.Fatalf("backupDatabaseBeforeMigration #%d: %v", i, err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	baks, err := filepath.Glob(dbPath + ".pre-migrate-*.bak")
	if err != nil || len(baks) != maxPreMigrateBackups {
		t.Fatalf("A7: expected %d rotated backups, got %d (%v) err=%v", maxPreMigrateBackups, len(baks), baks, err)
	}
	tmps, _ := filepath.Glob(dbPath + ".pre-migrate-*.bak.tmp")
	if len(tmps) != 0 {
		t.Fatalf("A7: expected zero leftover .tmp files, got %v", tmps)
	}

	// 2. Empty DB file must fail explicitly without deleting existing good backups.
	emptyDB := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(emptyDB, nil, 0o600); err != nil {
		t.Fatalf("write empty db: %v", err)
	}
	if err := backupDatabaseBeforeMigration(emptyDB); err == nil {
		t.Fatalf("A7: expected error when backing up empty database file")
	}

	// 3. When backup fails during applyMigrations(), migration must abort instead of applying pending SQL.
	st, _, _ := openTestStore(t)

	// Delete the last migration record so a pending migration exists on next migrate() call.
	var lastVer string
	if err := st.db.QueryRow(`SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1`).Scan(&lastVer); err != nil {
		t.Fatalf("read last migration: %v", err)
	}
	if _, err := st.db.Exec(`DELETE FROM schema_migrations WHERE version = ?`, lastVer); err != nil {
		t.Fatalf("delete last migration row: %v", err)
	}

	prevHook := preMigrateBackupFn
	preMigrateBackupFn = func(_ string) error {
		return errors.New("disk full")
	}
	defer func() { preMigrateBackupFn = prevHook }()

	if err := st.applyMigrations(context.Background()); err == nil || !strings.Contains(err.Error(), "migration aborted") {
		t.Fatalf("A7: expected applyMigrations() to abort on backup error, got %v", err)
	}
	// Verify pending migration was NOT applied after backup failure.
	var count int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, lastVer).Scan(&count); err != nil || count != 0 {
		t.Fatalf("A7: pending migration %q should not have been applied after backup failure (count=%d err=%v)", lastVer, count, err)
	}
}
