package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestStorageSizingPersistenceAndLowImpactPreservation(t *testing.T) {
	sc := &fakeScanner{
		engine:      storage.EngineMySQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "ventas", State: "ONLINE", Accessible: true, SizeMB: 120.5, MetadataJSON: `{"charset":"utf8mb4"}`},
				{Name: "mysql", State: "ONLINE", Accessible: true, SizeMB: 50.0, MetadataJSON: `{"charset":"utf8mb4"}`},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"ventas": {
				SchemaFingerprint: "myv2:1:1:0:0:::0:0::0:none",
				DatabaseSizeMB:    142.25,
				DatabaseStorage: &storage.DatabaseStorageInfo{
					DataMB:     110.25,
					IndexMB:    32.0,
					DataFreeMB: 5.5,
					MeasuredAt: "2026-12-21T18:00:00Z",
				},
				Objects: []storage.DBObjectRecord{
					{
						ID:           "obj-orders",
						Name:         "orders",
						ObjectType:   "TABLE",
						RowEstimate:  100000,
						MetadataJSON: storage.WithObjectStorage(storage.WithViewDefinitionHash("", "vh1"), storage.ObjectStorageInfo{TotalMB: 100.0, DataMB: 80.0, IndexMB: 20.0}),
						ContentHash:  "hash-orders",
					},
				},
			},
		},
	}
	h := newTestHarness(t, sc)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "mysql-prod-01", Engine: storage.EngineMySQL, Host: "10.10.20.30", Port: 3306,
		AuthMode: storage.AuthSQL, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("scan status = %q, warnings=%v err=%s", done.Status, done.Warnings, done.ErrorMessage)
	}

	// ServerView.TotalSizeMB must sum only non-system DBs (142.25 MB, not +50 mysql).
	views, err := h.svc.ListServers()
	if err != nil || len(views) != 1 {
		t.Fatalf("ListServers: %v (len=%d)", err, len(views))
	}
	if views[0].TotalSizeMB != 142.25 {
		t.Fatalf("ServerView.TotalSizeMB = %v, want 142.25", views[0].TotalSizeMB)
	}

	dbs, err := h.store.ListDatabases(h.svc.baseContext(), srv.ID)
	if err != nil {
		t.Fatalf("ListDatabases: %v", err)
	}
	var ventas storage.DatabaseRecord
	for _, d := range dbs {
		if d.Name == "ventas" {
			ventas = d
		}
	}
	if ventas.SizeMB != 142.25 {
		t.Fatalf("ventas.SizeMB = %v, want 142.25", ventas.SizeMB)
	}
	dbStorage, ok := storage.ExtractDatabaseStorage(ventas.MetadataJSON)
	if !ok || dbStorage.DataMB != 110.25 || dbStorage.IndexMB != 32.0 || dbStorage.DataFreeMB != 5.5 {
		t.Fatalf("ventas storage metadata missing: ok=%v info=%+v raw=%s", ok, dbStorage, ventas.MetadataJSON)
	}
	if fp := extractMetadataString(ventas.MetadataJSON, "schema_fingerprint"); fp != "myv2:1:1:0:0:::0:0::0:none" {
		t.Fatalf("schema_fingerprint lost: %q", fp)
	}

	// Subsequent LowImpact scan with SizeUnknown=true must preserve SizeMB and storage breakdown.
	sc.mu.Lock()
	sc.meta.Databases = []scanner.DatabaseInfo{
		{Name: "ventas", State: "ONLINE", Accessible: true, SizeMB: 0, SizeUnknown: true, MetadataJSON: `{"charset":"utf8mb4"}`},
	}
	sc.dbSnaps["ventas"] = scanner.DatabaseSnapshot{
		Objects: sc.dbSnaps["ventas"].Objects,
	}
	sc.mu.Unlock()
	if _, err := h.svc.StartScanWithOptions(StartScanRequest{
		ServerID: srv.ID, LoadProfile: ScanLoadProfileUltraLow, ForceFullScan: true,
	}); err != nil {
		t.Fatalf("StartScanWithOptions(ultra_low): %v", err)
	}
	done2 := h.waitForScanDone(t, 5*time.Second)
	if done2.Status != "completed" {
		t.Fatalf("low-impact scan status = %q, warnings=%v", done2.Status, done2.Warnings)
	}
	dbs2, err := h.store.ListDatabases(h.svc.baseContext(), srv.ID)
	if err != nil {
		t.Fatalf("ListDatabases after low-impact: %v", err)
	}
	var ventas2 storage.DatabaseRecord
	for _, d := range dbs2 {
		if d.Name == "ventas" {
			ventas2 = d
		}
	}
	if ventas2.SizeMB != 142.25 {
		t.Fatalf("LowImpact scan overwrote SizeMB: got %v, want 142.25", ventas2.SizeMB)
	}
	if info2, ok := storage.ExtractDatabaseStorage(ventas2.MetadataJSON); !ok || info2.DataMB != 110.25 {
		t.Fatalf("LowImpact scan lost DatabaseStorageInfo: ok=%v info=%+v", ok, info2)
	}
}

func TestLogbookTopObjectsAndApplicationSizeDeduplication(t *testing.T) {
	h := newTestHarness(t)
	ctx := h.svc.baseContext()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "sql-erp-prod", Engine: storage.EngineMSSQL, Host: "10.0.0.50", Port: 1433,
		AuthMode: storage.AuthSQL, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	db1 := storage.DatabaseRecord{
		ID: "db-erp", ServerID: srv.ID, Name: "ERP", State: "ONLINE", Accessible: true, SizeMB: 500,
		MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 400, IndexMB: 60, LogMB: 100}),
	}
	db2 := storage.DatabaseRecord{
		ID: "db-log", ServerID: srv.ID, Name: "AuditLog", State: "ONLINE", Accessible: true, SizeMB: 300,
	}
	dbSys := storage.DatabaseRecord{
		ID: "db-master", ServerID: srv.ID, Name: "master", State: "ONLINE", Accessible: true, SizeMB: 999,
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{db1, db2, dbSys},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	objs1 := make([]storage.DBObjectRecord, 0, 17)
	for i := 1; i <= 16; i++ {
		objs1 = append(objs1, storage.DBObjectRecord{
			ID:           fmt.Sprintf("obj-%02d", i),
			DatabaseID:   db1.ID,
			SchemaName:   "dbo",
			Name:         fmt.Sprintf("Table%02d", i),
			ObjectType:   "table",
			RowEstimate:  int64(i * 100),
			MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: float64(i * 10), DataMB: float64(i * 8), IndexMB: float64(i * 2)}),
		})
	}
	// Partition child must be excluded from TopObjectsBySize.
	objs1 = append(objs1, storage.DBObjectRecord{
		ID:             "obj-part",
		DatabaseID:     db1.ID,
		SchemaName:     "dbo",
		Name:           "Table16_p1",
		ObjectType:     "partition",
		ParentObjectID: "obj-16",
		MetadataJSON:   storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 999}),
	})
	if err := h.store.ReplaceDatabaseSnapshot(ctx, db1.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  objs1,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db1: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, db2.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{
				ID:           "obj-events",
				DatabaseID:   db2.ID,
				SchemaName:   "dbo",
				Name:         "Events",
				ObjectType:   "table",
				MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 75.5}),
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot db2: %v", err)
	}

	ov, err := h.svc.GetLogbookOverview(srv.ID, db1.ID)
	if err != nil {
		t.Fatalf("GetLogbookOverview: %v", err)
	}
	if ov.ActiveDatabase == nil || ov.ActiveDatabase.SizeMB != 500 || ov.ActiveDatabase.Storage == nil || ov.ActiveDatabase.Storage.LogMB != 100 {
		t.Fatalf("unexpected ActiveDatabase sizing: %+v", ov.ActiveDatabase)
	}
	if len(ov.ActiveDatabase.TopObjectsBySize) != 15 {
		t.Fatalf("TopObjectsBySize len = %d, want 15", len(ov.ActiveDatabase.TopObjectsBySize))
	}
	if ov.ActiveDatabase.TopObjectsBySize[0].ObjectName != "Table16" || ov.ActiveDatabase.TopObjectsBySize[0].TotalMB != 160 {
		t.Fatalf("expected Table16 (160 MB) first, got %+v", ov.ActiveDatabase.TopObjectsBySize[0])
	}

	// App links DB1 (500 MB) + Table16 inside DB1 (160 MB, must NOT double-count) + Events in DB2 (75.5 MB, MUST add).
	appRec, err := h.svc.SaveApplication(SaveApplicationRequest{Name: "Portal Ventas", Kind: "application", Criticality: "high", Lifecycle: "active"})
	if err != nil {
		t.Fatalf("SaveApplication: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appRec.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase(srv.ID, "ERP"), DisplayName: "ERP", UsageRole: "owner"},
			{AssetKind: "object", AssetKey: storage.AnnotationKeyObject(srv.ID, "ERP", "dbo", "Table16"), DisplayName: "dbo.Table16", UsageRole: "read_write"},
			{AssetKind: "object", AssetKey: storage.AnnotationKeyObject(srv.ID, "ERP", "dbo", "Table01"), DisplayName: "dbo.Table01", UsageRole: "read"},
			{AssetKind: "object", AssetKey: storage.AnnotationKeyObject(srv.ID, "AuditLog", "dbo", "Events"), DisplayName: "dbo.Events", UsageRole: "write"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets: %v", err)
	}
	detail, err := h.svc.GetApplicationDetail(appRec.ID)
	if err != nil {
		t.Fatalf("GetApplicationDetail: %v", err)
	}
	if detail.Summary.EstimatedSizeMB != 575.5 {
		t.Fatalf("EstimatedSizeMB = %v, want 575.5 (500 DB1 + 75.5 Events, no double-count)", detail.Summary.EstimatedSizeMB)
	}

	// FormatApplicationReport must include storage and still honor EnforceHostRedaction.
	h.svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:               true,
		Source:               policy.SourceFile,
		EnforceHostRedaction: true,
	}))
	md, err := h.svc.FormatApplicationReport(appRec.ID, "markdown")
	if err != nil {
		t.Fatalf("FormatApplicationReport: %v", err)
	}
	if !strings.Contains(md, "575.50 MB") || strings.Contains(md, "sql-erp-prod") || strings.Contains(md, "10.0.0.50") {
		t.Fatalf("unexpected redacted markdown report:\n%s", md)
	}
}

func TestCatalogBookmarksEnrichStorageSizes(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SizingSrv", Engine: storage.EngineMSSQL, Host: "10.0.0.60", Port: 1433, AuthMode: storage.AuthSQL,
		Username: "tejon_ro", Password: "pw", TLSMode: storage.TLSTrue, SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	userDB := storage.DatabaseRecord{
		ID: "db-user", ServerID: srv.ID, Name: "Billing", State: "ONLINE", Accessible: true, SizeMB: 1024,
		MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 700, IndexMB: 200, LogMB: 100, DataFreeMB: 24}),
	}
	sysDB := storage.DatabaseRecord{
		ID: "db-master", ServerID: srv.ID, Name: "master", State: "ONLINE", Accessible: true, SizeMB: 500,
		MetadataJSON: storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 400, LogMB: 100}),
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{userDB, sysDB},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, userDB.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{
				ID: "obj-inv", DatabaseID: userDB.ID, SchemaName: "dbo", Name: "Invoices", ObjectType: "table",
				MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{DataMB: 250, IndexMB: 50, LobMB: 100, DataFreeMB: 10}),
			},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-close", DatabaseID: userDB.ID, SchemaName: "dbo", Name: "usp_Close", RoutineType: "procedure"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	upSrv, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "server", TargetID: srv.ID, ServerID: srv.ID, Label: srv.Name, IsFavorite: true,
	})
	if err != nil {
		t.Fatalf("Upsert server bookmark: %v", err)
	}
	if upSrv.SizeMB != 1024 || upSrv.StorageDataMB != 700 || upSrv.StorageIndexMB != 200 || upSrv.StorageLogMB != 100 || upSrv.StorageFreeMB != 24 {
		t.Fatalf("expected server bookmark to sum user DBs only, got %+v", upSrv)
	}
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "database", TargetID: userDB.ID, ServerID: srv.ID, DatabaseID: userDB.ID, Label: "Billing",
	}); err != nil {
		t.Fatalf("Upsert database bookmark: %v", err)
	}
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "object", TargetID: "obj-inv", ServerID: srv.ID, DatabaseID: userDB.ID, Label: "dbo.Invoices",
	}); err != nil {
		t.Fatalf("Upsert object bookmark: %v", err)
	}
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "routine", TargetID: "rt-close", ServerID: srv.ID, DatabaseID: userDB.ID, Label: "dbo.usp_Close",
	}); err != nil {
		t.Fatalf("Upsert routine bookmark: %v", err)
	}

	raw, err := h.store.ListCatalogBookmarks(ctx)
	if err != nil {
		t.Fatalf("Store.ListCatalogBookmarks: %v", err)
	}
	for _, r := range raw {
		if r.SizeMB != 0 {
			t.Fatalf("expected raw Store bookmark SizeMB=0 (transient only), got %+v", r)
		}
	}

	list, err := h.svc.ListCatalogBookmarks("", "", "", false, "")
	if err != nil {
		t.Fatalf("Service.ListCatalogBookmarks: %v", err)
	}
	byKind := map[string]storage.CatalogBookmarkRecord{}
	for _, item := range list {
		byKind[item.TargetKind] = item
	}
	if got := byKind["server"]; got.SizeMB != 1024 || got.StorageLogMB != 100 {
		t.Fatalf("unexpected server bookmark sizing: %+v", got)
	}
	if got := byKind["database"]; got.SizeMB != 1024 || got.StorageDataMB != 700 || got.StorageFreeMB != 24 {
		t.Fatalf("unexpected database bookmark sizing: %+v", got)
	}
	if got := byKind["object"]; got.SizeMB != 400 || got.StorageDataMB != 250 || got.StorageIndexMB != 50 || got.StorageLobMB != 100 || got.StorageFreeMB != 10 {
		t.Fatalf("unexpected object bookmark sizing: %+v", got)
	}
	if got := byKind["routine"]; got.SizeMB != 0 {
		t.Fatalf("expected routine bookmark SizeMB=0, got %+v", got)
	}
}

type sizingSingleSessionFakeScanner struct {
	singleSessionFakeScanner
	unchangedSizing map[string]scanner.DatabaseSnapshot
}

func (f *sizingSingleSessionFakeScanner) AuditAndScanDatabase(
	ctx context.Context,
	cfg scanner.ServerConfig,
	dbName string,
	opts scanner.ScanDatabaseOptions,
) (scanner.AuditReport, scanner.DatabaseSnapshot, error) {
	rep, snap, err := f.singleSessionFakeScanner.AuditAndScanDatabase(ctx, cfg, dbName, opts)
	if err != nil || !snap.Unchanged {
		return rep, snap, err
	}
	if upd, ok := f.unchangedSizing[dbName]; ok {
		snap.DatabaseSizeMB = upd.DatabaseSizeMB
		snap.DatabaseStorage = upd.DatabaseStorage
		snap.ObjectStorageUpdates = upd.ObjectStorageUpdates
	}
	return rep, snap, nil
}

func TestStorageSizingUnchangedRefreshLowImpactAndHiddenDBs(t *testing.T) {
	for _, tc := range []struct {
		name           string
		engine         storage.EngineKind
		dbName         string
		metaSize1      float64
		snapSize1      float64
		metaSize2      float64
		snapSize2      float64
		wantSize2      float64
		metaHasStorage bool
	}{
		{name: "mssql", engine: storage.EngineMSSQL, dbName: "ERP", metaSize1: 100, snapSize1: 100, metaSize2: 120, snapSize2: 120, wantSize2: 120, metaHasStorage: true},
		{name: "postgres", engine: storage.EnginePostgres, dbName: "analytics", metaSize1: 50, snapSize1: 42, metaSize2: 55, snapSize2: 44, wantSize2: 55},
		{name: "mysql", engine: storage.EngineMySQL, dbName: "ventas", metaSize1: 80, snapSize1: 80, metaSize2: 90, snapSize2: 90, wantSize2: 90},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metaJSON1 := `{}`
			if tc.metaHasStorage {
				metaJSON1 = storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 80, LogMB: 20})
			}
			sc := &sizingSingleSessionFakeScanner{
				singleSessionFakeScanner: singleSessionFakeScanner{
					fakeScanner: fakeScanner{
						engine:      tc.engine,
						serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
						meta: scanner.ServerMeta{
							Databases: []scanner.DatabaseInfo{
								{Name: tc.dbName, State: "ONLINE", Accessible: true, SizeMB: tc.metaSize1, MetadataJSON: metaJSON1},
							},
						},
						dbSnaps: map[string]scanner.DatabaseSnapshot{
							tc.dbName: {
								DatabaseSizeMB: tc.snapSize1,
								DatabaseStorage: &storage.DatabaseStorageInfo{
									DataMB: 30, IndexMB: 10, LogMB: 20, DataFreeMB: 5, MeasuredAt: "2026-12-22T10:00:00Z",
								},
								Objects: []storage.DBObjectRecord{
									{
										ID: "obj-1", SchemaName: "public", Name: "orders", ObjectType: "table", ContentHash: "h-stable",
										MetadataJSON: storage.WithObjectStorage("", storage.ObjectStorageInfo{TotalMB: 25, DataMB: 20, IndexMB: 5}),
									},
								},
							},
						},
					},
					fingerprints: map[string]string{tc.dbName: "fp-v1"},
				},
				unchangedSizing: map[string]scanner.DatabaseSnapshot{
					tc.dbName: {
						DatabaseSizeMB: tc.snapSize2,
						DatabaseStorage: &storage.DatabaseStorageInfo{
							DataMB: 35, IndexMB: 12, LogMB: 20, DataFreeMB: 6, MeasuredAt: "2026-12-22T11:00:00Z",
						},
						ObjectStorageUpdates: []scanner.ObjectStorageUpdate{
							{SchemaName: "public", ObjectName: "orders", Storage: storage.ObjectStorageInfo{TotalMB: 31.5, DataMB: 25, IndexMB: 6.5}},
						},
					},
				},
			}
			h := newTestHarness(t, sc)
			srv, err := h.svc.SaveServer(SaveServerRequest{
				Name: "srv-" + tc.name, Engine: tc.engine, Host: "10.0.0.70", Port: 5432,
				AuthMode: storage.AuthSQL, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
			})
			if err != nil {
				t.Fatalf("SaveServer: %v", err)
			}
			run1, err := h.svc.StartScan(srv.ID, "")
			if err != nil {
				t.Fatalf("StartScan 1: %v", err)
			}
			if done := waitForScanDoneByID(t, h, run1, 5*time.Second); done.Status != "completed" {
				t.Fatalf("scan 1 status=%q warnings=%v err=%s", done.Status, done.Warnings, done.ErrorMessage)
			}

			// 2nd normal scan: schema unchanged, sizing updated incrementally without mutating ContentHash.
			sc.fakeScanner.mu.Lock()
			metaJSON2 := `{}`
			if tc.metaHasStorage {
				metaJSON2 = storage.WithDatabaseStorage("", storage.DatabaseStorageInfo{DataMB: 100, LogMB: 20})
			}
			sc.fakeScanner.meta.Databases = []scanner.DatabaseInfo{
				{Name: tc.dbName, State: "ONLINE", Accessible: true, SizeMB: tc.metaSize2, MetadataJSON: metaJSON2},
			}
			sc.fakeScanner.mu.Unlock()
			run2, err := h.svc.StartScan(srv.ID, "")
			if err != nil {
				t.Fatalf("StartScan 2: %v", err)
			}
			if done := waitForScanDoneByID(t, h, run2, 5*time.Second); done.Status != "completed" {
				t.Fatalf("scan 2 status=%q warnings=%v err=%s", done.Status, done.Warnings, done.ErrorMessage)
			}
			dbs, err := h.store.ListDatabases(h.svc.baseContext(), srv.ID)
			if err != nil || len(dbs) != 1 {
				t.Fatalf("ListDatabases: %v len=%d", err, len(dbs))
			}
			if dbs[0].SizeMB != tc.wantSize2 {
				t.Fatalf("unchanged scan SizeMB = %v, want %v", dbs[0].SizeMB, tc.wantSize2)
			}
			dbSt, ok := storage.ExtractDatabaseStorage(dbs[0].MetadataJSON)
			if !ok || dbSt.DataMB != 35 || dbSt.IndexMB != 12 {
				t.Fatalf("unchanged scan lost/failed to refresh DatabaseStorage: ok=%v info=%+v", ok, dbSt)
			}
			objs, err := h.store.ListDBObjects(h.svc.baseContext(), dbs[0].ID)
			if err != nil || len(objs) != 1 {
				t.Fatalf("ListDBObjects: %v len=%d", err, len(objs))
			}
			if objs[0].ContentHash != "h-stable" {
				t.Fatalf("ContentHash mutated: %q", objs[0].ContentHash)
			}
			objSt, ok := storage.ExtractObjectStorage(objs[0].MetadataJSON)
			if !ok || objSt.TotalMB != 31.5 {
				t.Fatalf("expected refreshed object sizing 31.5 MB, got ok=%v info=%+v", ok, objSt)
			}

			// 3rd scan: LowImpact + ForceFullScan with objects lacking storage must preserve prior 31.5 MB sizing.
			sc.fakeScanner.mu.Lock()
			sc.fakeScanner.dbSnaps[tc.dbName] = scanner.DatabaseSnapshot{
				Objects: []storage.DBObjectRecord{
					{ID: "obj-1", SchemaName: "public", Name: "orders", ObjectType: "table", ContentHash: "h-stable"},
				},
			}
			sc.fakeScanner.mu.Unlock()
			run3, err := h.svc.StartScanWithOptions(StartScanRequest{
				ServerID: srv.ID, LoadProfile: ScanLoadProfileUltraLow, ForceFullScan: true,
			})
			if err != nil {
				t.Fatalf("StartScanWithOptions low impact: %v", err)
			}
			if done := waitForScanDoneByID(t, h, run3, 5*time.Second); done.Status != "completed" {
				t.Fatalf("scan 3 status=%q warnings=%v err=%s", done.Status, done.Warnings, done.ErrorMessage)
			}
			objsAfter, err := h.store.ListDBObjects(h.svc.baseContext(), dbs[0].ID)
			if err != nil || len(objsAfter) != 1 {
				t.Fatalf("ListDBObjects after low-impact: %v len=%d", err, len(objsAfter))
			}
			objStAfter, ok := storage.ExtractObjectStorage(objsAfter[0].MetadataJSON)
			if !ok || objStAfter.TotalMB != 31.5 {
				t.Fatalf("LowImpact full scan lost prior object sizing: ok=%v info=%+v", ok, objStAfter)
			}
		})
	}

	// Verify NOT_VISIBLE_IN_LAST_SCAN DBs are excluded from server totals across ListServers, bookmarks, and applications.
	h := newTestHarness(t)
	ctx := h.svc.baseContext()
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "pg-totals", Engine: storage.EnginePostgres, Host: "10.0.0.80", Port: 5432,
		AuthMode: storage.AuthPGPassword, Username: "ro", Password: "pw", TLSMode: storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-visible", ServerID: srv.ID, Name: "analytics", State: "ONLINE", Accessible: true, SizeMB: 120},
			{ID: "db-hidden", ServerID: srv.ID, Name: "dropped_db", State: storage.DatabaseStateNotVisibleInLastScan, Accessible: false, SizeMB: 500},
			{ID: "db-pg", ServerID: srv.ID, Name: "postgres", State: "ONLINE", Accessible: true, SizeMB: 7.5},
			{ID: "db-tmpl", ServerID: srv.ID, Name: "template1", State: "ONLINE", Accessible: true, SizeMB: 7.5},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	views, err := h.svc.ListServers()
	if err != nil || len(views) != 1 || views[0].TotalSizeMB != 127.5 {
		t.Fatalf("ListServers TotalSizeMB = %v, want 127.5 (analytics + postgres, excluding dropped_db and template1)", views)
	}
	bm, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "server", TargetID: srv.ID, ServerID: srv.ID, Label: srv.Name,
	})
	if err != nil || bm.SizeMB != 127.5 {
		t.Fatalf("bookmark server SizeMB = %v, want 127.5 (err=%v)", bm.SizeMB, err)
	}
	appRec, err := h.svc.SaveApplication(SaveApplicationRequest{Name: "Data Platform", Kind: "application", Criticality: "high", Lifecycle: "active"})
	if err != nil {
		t.Fatalf("SaveApplication: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appRec.ID,
		Items:         []ApplicationAssetInput{{AssetKind: "server", AssetKey: storage.AnnotationKeyServer(srv.ID), DisplayName: srv.Name, UsageRole: "owner"}},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets: %v", err)
	}
	detail, err := h.svc.GetApplicationDetail(appRec.ID)
	if err != nil || detail.Summary.EstimatedSizeMB != 127.5 {
		t.Fatalf("application EstimatedSizeMB = %v, want 127.5 (err=%v)", detail.Summary.EstimatedSizeMB, err)
	}
}
