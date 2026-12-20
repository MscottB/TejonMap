package bundle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

const testBundlePassphrase = "team-secret-passphrase"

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

func openTestStore(t *testing.T) *storage.Store {
	t.Helper()
	dir := t.TempDir()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), newTestKeyring(), testProtector{})
	if err != nil {
		t.Fatalf("NewVault failed: %v", err)
	}
	store, err := storage.Open(filepath.Join(dir, "tejonmap.db"), vault)
	if err != nil {
		t.Fatalf("Open store failed: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store
}

func sampleDataset() BundleDataset {
	return BundleDataset{
		ExportedAt: "2026-12-01T12:00:00Z",
		Servers: []storage.ServerRecord{
			{
				ID:            "srv-1",
				Name:          "prod-sql-01",
				Engine:        storage.EngineMSSQL,
				Host:          "10.20.30.40",
				Port:          1433,
				AuthMode:      storage.AuthSQL,
				Username:      "sa_reader",
				TLSMode:       storage.TLSStrict,
				SavePassword:  true,
				LastAuditJSON: `{"connection":"Server=10.20.30.40;Password=SuperSecretDBPass!;api_key=sk-live-secret-999"}`,
				LastScannedAt: "2026-12-01T11:00:00Z",
			},
		},
		Databases: []storage.DatabaseRecord{
			{
				ID:         "db-1",
				ServerID:   "srv-1",
				Name:       "OrdersDB",
				State:      "ONLINE",
				Accessible: true,
			},
		},
		Objects: []storage.DBObjectRecord{
			{
				ID:          "obj-orders",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "Orders",
				ObjectType:  "TABLE",
				RowEstimate: 1200,
				Description: "Customer orders",
			},
		},
		Columns: []storage.ColumnRecord{
			{
				ID:         "col-orders-id",
				ObjectID:   "obj-orders",
				OrdinalPos: 1,
				Name:       "OrderID",
				DataType:   "INT",
				IsPK:       true,
			},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          "rt-1",
				DatabaseID:  "db-1",
				SchemaName:  "dbo",
				Name:        "sp_CloseOrder",
				RoutineType: "PROCEDURE",
				Definition:  "CREATE PROCEDURE dbo.sp_CloseOrder AS UPDATE o SET Status='CLOSED' FROM dbo.Orders o; -- pwd=HiddenRoutinePwd! api_key=sk-routine-secret",
			},
		},
		Links: []storage.ExternalLinkRecord{
			{
				ID:             "lnk-1",
				SourceServerID: "srv-1",
				LinkType:       "linked_server",
				Name:           "FINANCE_LINK",
				TargetHost:     "10.20.30.50",
				TargetDB:       "FinanceDB",
				TargetRaw:      "Server=10.20.30.50;Password=LinkSecretPass!;api_key=sk-link-secret",
			},
		},
		ManualLinks: []storage.ManualLinkRecord{
			{
				ID:             "ml-1",
				SourceServerID: "srv-1",
				TargetServerID: "srv-1",
				Label:          "self-ref",
				Notes:          "Internal flow",
			},
		},
		Presets: []storage.ContextPresetRecord{
			{
				ID:            "preset-1",
				Name:          "Orders core",
				SelectionJSON: `{"object_ids":["obj-orders"]}`,
				Format:        "markdown",
			},
		},
		Annotations: []storage.AnnotationRecord{
			{
				ID:         "ann-1",
				TargetKind: "object",
				TargetKey:  "srv-1/OrdersDB/dbo.Orders",
				Notes:      "Primary order ledger",
				Source:     "human",
				Revision:   2,
				UpdatedAt:  "2026-12-01T11:30:00Z",
			},
		},
		ScanTimestamps: map[string]string{
			"srv-1": "2026-12-01T11:00:00Z",
		},
	}
}

func TestBundleNoOpAndAntiDowngradeGuard(t *testing.T) {
	ctx := context.Background()

	t.Run("ExportBundle enforces mandatory passphrase and produces opaque .tejonmap container", func(t *testing.T) {
		ds := sampleDataset()
		if _, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: ""}); err == nil {
			t.Fatal("expected ExportBundle to reject empty passphrase")
		}
		if _, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: "short"}); err == nil {
			t.Fatal("expected ExportBundle to reject passphrase shorter than 8 characters")
		}

		rawEnc, err := ExportBundle(ds, ExportOptions{
			ExportedBy:     "alice-secret-author",
			Passphrase:     testBundlePassphrase,
			AnonymizeHosts: true,
		})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		if !secrets.IsTejonMapPackage(rawEnc) {
			t.Fatal("expected ExportBundle output to start with TEJONMAP binary header")
		}
		var dummy any
		if json.Unmarshal(rawEnc, &dummy) == nil {
			t.Fatal("raw .tejonmap bytes must never parse as JSON")
		}

		// Raw encrypted bytes must never expose envelope metadata, DB passwords, api_key, hosts, or schema names.
		forbidden := []string{
			"alice-secret-author",
			"schema_version",
			"content_sha256",
			"SuperSecretDBPass!",
			"HiddenRoutinePwd!",
			"LinkSecretPass!",
			"sk-live-secret-999",
			"sk-routine-secret",
			"sk-link-secret",
			"10.20.30.40",
			"10.20.30.50",
			"OrdersDB",
			"sp_CloseOrder",
		}
		for _, needle := range forbidden {
			if bytes.Contains(rawEnc, []byte(needle)) {
				t.Fatalf(".tejonmap package leaked %q in raw bytes", needle)
			}
		}

		// Wrong passphrase fails PreviewImport.
		if _, _, err := PreviewImport(rawEnc, "wrong-passphrase", LocalState{}); err == nil {
			t.Fatal("expected error when decrypting .tejonmap with wrong passphrase")
		}

		// Legacy plaintext JSON bundle is rejected cleanly.
		if _, _, err := PreviewImport([]byte(`{"schema_version":1,"encrypted":false}`), testBundlePassphrase, LocalState{}); err == nil {
			t.Fatal("expected legacy JSON bundle to be rejected")
		}

		preview, parsed, err := PreviewImport(rawEnc, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport valid .tejonmap failed: %v", err)
		}
		if parsed.Payload.Servers[0].SavePassword {
			t.Fatal("expected SavePassword to be forced false in exported bundle")
		}
		if preview.PackageSummary.Servers != 1 || preview.PackageSummary.Objects != 1 || preview.PackageSummary.Routines != 1 {
			t.Fatalf("unexpected PackageSummary: %+v", preview.PackageSummary)
		}

		// Deterministic ContentSHA256 across different authors/exports without anonymization.
		rawA, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle A failed: %v", err)
		}
		rawB, err := ExportBundle(ds, ExportOptions{ExportedBy: "bob", Passphrase: "another-passphrase"})
		if err != nil {
			t.Fatalf("ExportBundle B failed: %v", err)
		}
		prevA, _, err := PreviewImport(rawA, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport A failed: %v", err)
		}
		prevB, _, err := PreviewImport(rawB, "another-passphrase", LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport B failed: %v", err)
		}
		if prevA.ContentSHA256 == "" || prevA.ContentSHA256 != prevB.ContentSHA256 {
			t.Fatalf("expected deterministic ContentSHA256 across exports, got %q vs %q", prevA.ContentSHA256, prevB.ContentSHA256)
		}
	})

	t.Run("PreviewImport returns no_changes when ContentSHA256 already imported", func(t *testing.T) {
		ds := sampleDataset()
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		initialPrev, _, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport initial failed: %v", err)
		}

		preview, _, err := PreviewImport(raw, testBundlePassphrase, LocalState{
			ImportedHashes: map[string]bool{strings.ToLower(initialPrev.ContentSHA256): true},
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "no_changes" {
			t.Fatalf("expected Status=no_changes, got %q", preview.Status)
		}
		if preview.PackageSummary.Servers != 1 {
			t.Fatalf("expected PackageSummary populated on no_changes for workspace import, got %+v", preview.PackageSummary)
		}
	})

	t.Run("Anti-downgrade blocks older ScanTimestamp and older Annotation under keep_newer strategy", func(t *testing.T) {
		store := openTestStore(t)
		newerSrv := storage.ServerRecord{
			ID:            "srv-1",
			Name:          "prod-sql-01",
			Engine:        storage.EngineMSSQL,
			Host:          "10.20.30.40",
			Port:          1433,
			AuthMode:      storage.AuthSQL,
			TLSMode:       storage.TLSStrict,
			LastScannedAt: "2026-12-01T15:00:00Z",
		}
		if err := store.UpsertServer(ctx, newerSrv); err != nil {
			t.Fatalf("UpsertServer failed: %v", err)
		}
		newerAnn, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
			TargetKind: "object",
			TargetKey:  "srv-1/OrdersDB/dbo.Orders",
			Notes:      "Newer local business rule",
			Source:     "human",
			UpdatedAt:  "2026-12-01T16:00:00Z",
		})
		if err != nil {
			t.Fatalf("UpsertAnnotation failed: %v", err)
		}

		raw, err := ExportBundle(sampleDataset(), ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		local := LocalState{
			ServerScanTimes: map[string]string{"srv-1": "2026-12-01T15:00:00Z"},
			ExistingServers: map[string]storage.ServerRecord{"srv-1": newerSrv},
			Annotations: map[string]storage.AnnotationRecord{
				"object|srv-1/OrdersDB/dbo.Orders": newerAnn,
			},
		}
		preview, parsedBundle, err := PreviewImportWithOptions(raw, testBundlePassphrase, local, PreviewOptions{
			AnnotationStrategy: AnnotationStrategyKeepNewer,
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "downgrade_blocked" {
			t.Fatalf("expected Status=downgrade_blocked, got %q", preview.Status)
		}
		if len(preview.Conflicts) != 2 {
			t.Fatalf("expected 2 downgrade conflicts (server + annotation), got %d: %+v", len(preview.Conflicts), preview.Conflicts)
		}

		if err := ApplyImportWithOptions(ctx, store, preview, parsedBundle, ApplyOptions{
			Policy:             ConflictRejectDowngrade,
			AnnotationStrategy: AnnotationStrategyKeepNewer,
		}); err == nil {
			t.Fatal("expected ApplyImport to refuse downgrade under reject_downgrade policy")
		}

		gotSrv, err := store.GetServer(ctx, "srv-1")
		if err != nil {
			t.Fatalf("GetServer failed: %v", err)
		}
		if gotSrv.LastScannedAt != "2026-12-01T15:00:00Z" {
			t.Fatalf("local server LastScannedAt was overwritten: %q", gotSrv.LastScannedAt)
		}
		gotAnns, err := store.ListAnnotations(ctx, "object", "srv-1/OrdersDB/dbo.Orders")
		if err != nil || len(gotAnns) != 1 || gotAnns[0].Notes != "Newer local business rule" {
			t.Fatalf("local annotation was overwritten or missing: %+v, err=%v", gotAnns, err)
		}
		imported, err := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		if err != nil || imported {
			t.Fatalf("blocked bundle hash should not be recorded in bundle_imports (imported=%v, err=%v)", imported, err)
		}
	})

	t.Run("PreviewImport and ApplyImport merge newer annotation and new table and record hash", func(t *testing.T) {
		store := openTestStore(t)
		if _, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
			TargetKind: "object",
			TargetKey:  "srv-1/OrdersDB/dbo.Orders",
			Notes:      "Old local note",
			Source:     "ai_draft",
			UpdatedAt:  "2026-12-01T08:00:00Z",
		}); err != nil {
			t.Fatalf("seed annotation failed: %v", err)
		}

		ds := sampleDataset()
		ds.Objects = append(ds.Objects, storage.DBObjectRecord{
			ID:          "obj-invoices",
			DatabaseID:  "db-1",
			SchemaName:  "dbo",
			Name:        "Invoices",
			ObjectType:  "TABLE",
			RowEstimate: 900,
			Description: "Billing invoices",
		})
		ds.Columns = append(ds.Columns, storage.ColumnRecord{
			ID:         "col-inv-id",
			ObjectID:   "obj-invoices",
			OrdinalPos: 1,
			Name:       "InvoiceID",
			DataType:   "INT",
			IsPK:       true,
		})

		raw, err := ExportBundle(ds, ExportOptions{
			ExportedBy: "alice",
			Passphrase: testBundlePassphrase,
		})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		local := LocalState{
			Annotations: map[string]storage.AnnotationRecord{
				"object|srv-1/OrdersDB/dbo.Orders": {
					TargetKind: "object",
					TargetKey:  "srv-1/OrdersDB/dbo.Orders",
					Notes:      "Old local note",
					Source:     "ai_draft",
					UpdatedAt:  "2026-12-01T08:00:00Z",
				},
			},
		}
		preview, parsedBundle, err := PreviewImport(raw, testBundlePassphrase, local)
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "ready_to_merge" {
			t.Fatalf("expected Status=ready_to_merge, got %q (blocked=%q, conflicts=%+v)", preview.Status, preview.BlockedReason, preview.Conflicts)
		}
		if preview.DiffSummary.ObjectsAdded != 2 || preview.DiffSummary.AnnotationsUpdated != 1 {
			t.Fatalf("unexpected DiffSummary: %+v", preview.DiffSummary)
		}

		if err := ApplyImport(ctx, store, preview, parsedBundle, ConflictRejectDowngrade); err != nil {
			t.Fatalf("ApplyImport failed: %v", err)
		}

		objs, err := store.ListDBObjects(ctx, "db-1")
		if err != nil || len(objs) != 2 {
			t.Fatalf("expected 2 objects in db-1, got %d err=%v", len(objs), err)
		}
		cols, err := store.ListColumns(ctx, "obj-invoices")
		if err != nil || len(cols) != 1 || cols[0].Name != "InvoiceID" {
			t.Fatalf("expected InvoiceID column on new table, got %+v, err=%v", cols, err)
		}

		anns, err := store.ListAnnotations(ctx, "object", "srv-1/OrdersDB/dbo.Orders")
		if err != nil || len(anns) != 1 || anns[0].Notes != "Primary order ledger" {
			t.Fatalf("expected updated annotation replacing ai_draft, got %+v, err=%v", anns, err)
		}

		recorded, err := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		if err != nil || !recorded {
			t.Fatalf("expected bundle hash %q to be recorded", preview.ContentSHA256)
		}
	})

	t.Run("Tampered .tejonmap ciphertext fails PreviewImport", func(t *testing.T) {
		raw, err := ExportBundle(sampleDataset(), ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		tampered := append([]byte(nil), raw...)
		tampered[len(tampered)-5] ^= 0xFF
		if _, _, err := PreviewImport(tampered, testBundlePassphrase, LocalState{}); err == nil {
			t.Fatal("expected authentication error when .tejonmap ciphertext is tampered")
		}
	})

	t.Run("ConflictKeepNewer skips older conflicts while merging new items", func(t *testing.T) {
		store := openTestStore(t)
		newerSrv := storage.ServerRecord{
			ID:            "srv-1",
			Name:          "prod-sql-01",
			Engine:        storage.EngineMSSQL,
			Host:          "10.20.30.40",
			Port:          1433,
			AuthMode:      storage.AuthSQL,
			TLSMode:       storage.TLSStrict,
			LastScannedAt: "2026-12-01T15:00:00Z",
		}
		if err := store.UpsertServer(ctx, newerSrv); err != nil {
			t.Fatalf("UpsertServer failed: %v", err)
		}
		newerAnn, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
			TargetKind: "object",
			TargetKey:  "srv-1/OrdersDB/dbo.Orders",
			Notes:      "Newer local note",
			Source:     "human",
			UpdatedAt:  "2026-12-01T16:00:00Z",
		})
		if err != nil {
			t.Fatalf("UpsertAnnotation failed: %v", err)
		}

		ds := sampleDataset()
		ds.Annotations = append(ds.Annotations, storage.AnnotationRecord{
			ID:         "ann-2",
			TargetKind: "column",
			TargetKey:  "srv-1/OrdersDB/dbo.Orders.OrderID",
			Notes:      "Brand new column note",
			Source:     "human",
			UpdatedAt:  "2026-12-01T11:45:00Z",
		})
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		preview, parsedBundle, err := PreviewImportWithOptions(raw, testBundlePassphrase, LocalState{
			ServerScanTimes: map[string]string{"srv-1": "2026-12-01T15:00:00Z"},
			ExistingServers: map[string]storage.ServerRecord{"srv-1": newerSrv},
			Annotations: map[string]storage.AnnotationRecord{
				"object|srv-1/OrdersDB/dbo.Orders": newerAnn,
			},
		}, PreviewOptions{
			AnnotationStrategy: AnnotationStrategyKeepNewer,
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "downgrade_blocked" {
			t.Fatalf("expected downgrade_blocked preview, got %q", preview.Status)
		}

		if err := ApplyImportWithOptions(ctx, store, preview, parsedBundle, ApplyOptions{
			Policy:             ConflictKeepNewer,
			AnnotationStrategy: AnnotationStrategyKeepNewer,
		}); err != nil {
			t.Fatalf("ApplyImport with ConflictKeepNewer failed: %v", err)
		}

		gotSrv, _ := store.GetServer(ctx, "srv-1")
		if gotSrv.LastScannedAt != "2026-12-01T15:00:00Z" {
			t.Fatalf("expected newer server scan time preserved, got %q", gotSrv.LastScannedAt)
		}
		objAnns, _ := store.ListAnnotations(ctx, "object", "srv-1/OrdersDB/dbo.Orders")
		if len(objAnns) != 1 || objAnns[0].Notes != "Newer local note" {
			t.Fatalf("expected newer annotation preserved, got %+v", objAnns)
		}
		colAnns, _ := store.ListAnnotations(ctx, "column", "srv-1/OrdersDB/dbo.Orders.OrderID")
		if len(colAnns) != 1 || colAnns[0].Notes != "Brand new column note" {
			t.Fatalf("expected non-conflicting annotation merged, got %+v", colAnns)
		}
	})

	t.Run("Existing local server connection, security, databases, and human annotations survive anonymized bundle import", func(t *testing.T) {
		store := openTestStore(t)
		localSrv := storage.ServerRecord{
			ID:                "srv-1",
			Name:              "Local Prod SQL",
			Engine:            storage.EngineMSSQL,
			Host:              "10.20.30.40",
			Port:              1433,
			InstanceName:      "PROD01",
			DefaultDB:         "master",
			AuthMode:          storage.AuthSQL,
			Username:          "local_ro",
			TLSMode:           storage.TLSStrict,
			TrustServerCert:   false,
			SavePassword:      true,
			ROOverrideAllowed: true,
			LastAuditStatus:   storage.AuditGreen,
			LastAuditJSON:     `{"status":"green"}`,
			LastScannedAt:     "2026-12-01T09:00:00Z",
		}
		if err := store.UpsertServer(ctx, localSrv); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := store.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{
				{ID: "db-1", ServerID: "srv-1", Name: "OrdersDB", State: "ONLINE", Accessible: true},
				{ID: "db-local-only", ServerID: "srv-1", Name: "LocalOnlyDB", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				{ID: "p-srv-1", ServerID: "srv-1", Name: "local_admin", PrincipalType: "SQL_LOGIN"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "perm-srv-1", ServerID: "srv-1", PrincipalID: "p-srv-1", ScopeType: "SERVER", PermissionName: "VIEW SERVER STATE", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
			ServerID: "srv-1",
			Principals: []storage.PrincipalRecord{
				{ID: "p-db-1", ServerID: "srv-1", DatabaseID: "db-1", Name: "db_owner_local", PrincipalType: "DATABASE_ROLE"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "perm-db-1", ServerID: "srv-1", DatabaseID: "db-1", PrincipalID: "p-db-1", ScopeType: "OBJECT", ObjectName: "dbo.Orders", PermissionName: "SELECT", State: "GRANT"},
			},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}
		if _, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
			TargetKind: "object",
			TargetKey:  "srv-1/OrdersDB/dbo.Orders",
			Notes:      "Human validated note",
			Source:     "human",
			UpdatedAt:  "2026-12-01T10:00:00Z",
		}); err != nil {
			t.Fatalf("UpsertAnnotation: %v", err)
		}

		ds := sampleDataset()
		ds.Servers[0].EngineVersion = "16.0.4105.2"
		ds.Servers[0].EngineMajorVersion = 16
		ds.Servers[0].EngineEdition = "Enterprise Edition"
		ds.Annotations = []storage.AnnotationRecord{
			{
				ID:         "ann-ai",
				TargetKind: "object",
				TargetKey:  "srv-1/OrdersDB/dbo.Orders",
				Notes:      "AI draft overwrite attempt",
				Source:     "ai_draft",
				UpdatedAt:  "2026-12-01T12:00:00Z",
			},
		}

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase, AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{
			ExistingServers: map[string]storage.ServerRecord{"srv-1": localSrv},
			ServerScanTimes: map[string]string{"srv-1": localSrv.LastScannedAt},
		})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
			t.Fatalf("ApplyImport: %v", err)
		}

		gotSrv, err := store.GetServer(ctx, "srv-1")
		if err != nil {
			t.Fatalf("GetServer: %v", err)
		}
		if gotSrv.Host != "10.20.30.40" || gotSrv.Name != "Local Prod SQL" || gotSrv.InstanceName != "PROD01" ||
			gotSrv.Username != "local_ro" || !gotSrv.SavePassword || !gotSrv.ROOverrideAllowed ||
			gotSrv.LastAuditStatus != storage.AuditGreen || gotSrv.LastAuditJSON != `{"status":"green"}` {
			t.Fatalf("local server connection/security fields were clobbered: %+v", gotSrv)
		}
		gotAnn, found, err := store.GetAnnotation(ctx, "object", "srv-1/OrdersDB/dbo.Orders")
		if err != nil || !found || gotAnn.Source != "human" || gotAnn.Notes != "Human validated note" {
			t.Fatalf("expected human annotation protected from ai_draft overwrite, got %+v found=%v err=%v", gotAnn, found, err)
		}
	})

	t.Run("New server from bundle strips ROOverrideAllowed and LastAuditStatus", func(t *testing.T) {
		store := openTestStore(t)
		ds := sampleDataset()
		ds.Servers[0].ROOverrideAllowed = true
		ds.Servers[0].LastAuditStatus = storage.AuditGreen
		ds.Servers[0].LastAuditJSON = `{"status":"green"}`
		ds.Servers[0].SavePassword = true

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
			t.Fatalf("ApplyImport: %v", err)
		}

		gotSrv, err := store.GetServer(ctx, "srv-1")
		if err != nil {
			t.Fatalf("GetServer: %v", err)
		}
		if gotSrv.SavePassword || gotSrv.ROOverrideAllowed || gotSrv.LastAuditStatus != storage.AuditNone || gotSrv.LastAuditJSON != "" {
			t.Fatalf("expected unsafe trust/audit flags stripped on new imported server, got %+v", gotSrv)
		}
	})

	t.Run("Mid-import error rolls back all changes atomically", func(t *testing.T) {
		store := openTestStore(t)
		ds := sampleDataset()
		ds.ManualLinks = []storage.ManualLinkRecord{
			{
				ID:             "ml-bad",
				SourceServerID: "srv-1",
				TargetServerID: "missing-server-id",
				Label:          "broken",
			},
		}
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err == nil {
			t.Fatal("expected ApplyImport to fail on invalid manual link FK")
		}

		servers, err := store.ListServers(ctx)
		if err != nil || len(servers) != 0 {
			t.Fatalf("expected atomic rollback of servers, err=%v len=%d", err, len(servers))
		}
		imported, err := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		if err != nil || imported {
			t.Fatalf("expected bundle_imports not recorded on rollback")
		}
	})

	t.Run("Routine SQL referencing uncataloged linked server host is anonymized", func(t *testing.T) {
		ds := sampleDataset()
		ds.Links = append(ds.Links,
			storage.ExternalLinkRecord{
				ID:             "lnk-host",
				SourceServerID: "srv-1",
				LinkType:       "linked_server",
				Name:           "EXT_CORP_FIN",
				TargetHost:     "sql-fin-secret.corp.local",
				TargetRaw:      "Data Source=sql-fin-alt.corp.local,1433;Password=secret",
			},
		)
		ds.Refs = append(ds.Refs, storage.CodeReferenceRecord{
			ID:               "ref-1",
			SourceDatabaseID: "db-1",
			TargetServerRaw:  "sql-hr-hidden.corp.local",
			RefKind:          "4part",
		})
		ds.Routines[0].Definition = "CREATE PROCEDURE dbo.sp_Sync AS SELECT * FROM [sql-fin-secret.corp.local].Fin.dbo.Ledger; SELECT * FROM [sql-fin-alt.corp.local].Fin.dbo.Audit; SELECT * FROM [sql-hr-hidden.corp.local].HR.dbo.Staff;"

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase, AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		_, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		def := parsed.Payload.Routines[0].Definition
		for _, leaked := range []string{"sql-fin-secret.corp.local", "sql-fin-alt.corp.local", "sql-hr-hidden.corp.local"} {
			if strings.Contains(def, leaked) {
				t.Fatalf("anonymized routine definition leaked linked host %q: %s", leaked, def)
			}
		}
	})

	t.Run("Import preserves local sessions and refuses anonymized overwrite unless force_overwrite", func(t *testing.T) {
		store := openTestStore(t)
		ds := sampleDataset()
		if err := store.UpsertServer(ctx, storage.ServerRecord{
			ID: "srv-1", Name: "RealProdSQL", Engine: storage.EngineMSSQL, Host: "10.20.30.40", Port: 1433, AuthMode: storage.AuthSQL, TLSMode: storage.TLSTrue,
		}); err != nil {
			t.Fatalf("UpsertServer: %v", err)
		}
		if err := store.CreateScanRun(ctx, storage.ScanRun{ID: "run-keep", ServerID: "srv-1", StartedAt: "2026-12-01T10:00:00Z", Status: "completed"}); err != nil {
			t.Fatalf("CreateScanRun: %v", err)
		}
		if err := store.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
			Databases: ds.Databases,
			Sessions: []storage.SessionSnapshotRecord{
				{ID: "sess-keep", ScanRunID: "run-keep", ServerID: "srv-1", ClientHost: "APP-01", SessionCount: 4},
			},
		}); err != nil {
			t.Fatalf("ReplaceServerMeta: %v", err)
		}
		if err := store.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
			ServerID: "srv-1",
			Objects:  ds.Objects,
			Columns:  ds.Columns,
			Routines: []storage.RoutineRecord{{ID: "rt-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Real", RoutineType: "procedure", Definition: "SELECT * FROM [10.99.99.99].Fin.dbo.Ledger"}},
		}); err != nil {
			t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
		}

		anonDS := sampleDataset()
		anonDS.Routines = []storage.RoutineRecord{{ID: "rt-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Real", RoutineType: "procedure", Definition: "SELECT * FROM [HOST_01].Fin.dbo.Ledger"}}
		raw, err := ExportBundle(anonDS, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase, AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle anon: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{
			ExistingServers:  map[string]storage.ServerRecord{"srv-1": {ID: "srv-1"}},
			ExistingObjects:  map[string]bool{anonDS.Objects[0].ID: true},
			ExistingRoutines: map[string]bool{anonDS.Routines[0].ID: true},
		})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if preview.DiffSummary.ObjectsUpdated != 1 || preview.DiffSummary.ObjectsAdded != 0 || preview.DiffSummary.RoutinesUpdated != 1 {
			t.Fatalf("expected real diff counts for existing objects/routines, got %+v", preview.DiffSummary)
		}

		if err := ApplyImport(ctx, store, preview, parsed, ConflictKeepNewer); err != nil {
			t.Fatalf("ApplyImport keep_newer: %v", err)
		}
		sess, err := store.ListSessionSnapshots(ctx, "srv-1")
		if err != nil || len(sess) != 1 || sess[0].ID != "sess-keep" {
			t.Fatalf("expected local session snapshots preserved across import, got %+v err=%v", sess, err)
		}
		rts, err := store.ListRoutines(ctx, "db-1")
		if err != nil || len(rts) != 1 || !strings.Contains(rts[0].Definition, "10.99.99.99") {
			t.Fatalf("expected anonymized bundle not to overwrite local scanned routine under keep_newer, got %+v err=%v", rts, err)
		}
	})

	t.Run("D2: round-trips catalog dependencies with human-over-ai merge", func(t *testing.T) {
		store := openTestStore(t)
		ds := sampleDataset()
		ds.Dependencies = []storage.CatalogDependencyRecord{
			{
				ID:         "dep-1",
				SourceKind: "object",
				SourceKey:  "srv-1/ERP/dbo.Orders",
				TargetKind: "external",
				TargetKey:  "CRM 10.20.30.40",
				Notes:      "Alimentado desde ERP password=HiddenDepPwd!",
				Source:     "human",
				UpdatedAt:  "2026-12-03T10:00:00Z",
			},
		}
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase, AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle with deps: %v", err)
		}
		preview, env, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport: %v", err)
		}
		if preview.DiffSummary.DependenciesAdded != 1 {
			t.Fatalf("expected DependenciesAdded=1, got %+v", preview.DiffSummary)
		}
		if err := ApplyImport(ctx, store, preview, env, ConflictKeepNewer); err != nil {
			t.Fatalf("ApplyImport with deps: %v", err)
		}
		gotDeps, err := store.ListCatalogDependencies(ctx, "")
		if err != nil || len(gotDeps) != 1 || gotDeps[0].Source != "human" {
			t.Fatalf("expected 1 human dependency after round-trip, got %+v err=%v", gotDeps, err)
		}
	})
}

func TestBundleStripsAMBEROverrideOnExportAndImport(t *testing.T) {
	ctx := context.Background()

	// 1. Exporting a server with active AMBER override metadata strips ROOverrideAllowed and all ROOverride* fields.
	ds := sampleDataset()
	ds.Servers[0].ROOverrideAllowed = true
	ds.Servers[0].ROOverrideMode = "7d"
	ds.Servers[0].ROOverrideExpiresAt = "2026-12-11T12:00:00Z"
	ds.Servers[0].ROOverrideReason = "Temporary migration audit"
	ds.Servers[0].ROOverrideTicket = "CHG-5544"
	ds.Servers[0].ROOverrideActor = `CORP\admin_user`
	ds.Servers[0].ROOverrideAcceptedAt = "2026-12-04T12:00:00Z"
	ds.Servers[0].ROOverrideAuditCodes = `["EXCESSIVE_SERVER_ROLE|sysadmin"]`

	raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}
	_, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
	if err != nil {
		t.Fatalf("PreviewImport failed: %v", err)
	}
	expSrv := parsed.Payload.Servers[0]
	if expSrv.ROOverrideAllowed ||
		expSrv.ROOverrideMode != "" ||
		expSrv.ROOverrideExpiresAt != "" ||
		expSrv.ROOverrideReason != "" ||
		expSrv.ROOverrideTicket != "" ||
		expSrv.ROOverrideActor != "" ||
		expSrv.ROOverrideAcceptedAt != "" ||
		expSrv.ROOverrideAuditCodes != "" {
		t.Fatalf("expected exported server payload to strip all ROOverride* fields, got %+v", expSrv)
	}

	// 2. Even if an incoming .tejonmap package is crafted manually with ROOverrideAllowed=true and ROOverride* set,
	// ApplyImport strips them before persisting to SQLite.
	forgedPayload := BundlePayload{
		Servers: []storage.ServerRecord{
			{
				ID:                   "srv-forged",
				Name:                 "Forged-Amber-Srv",
				Engine:               storage.EngineMSSQL,
				Host:                 "10.88.88.88",
				Port:                 1433,
				AuthMode:             storage.AuthSQL,
				Username:             "sa",
				TLSMode:              storage.TLSTrue,
				SavePassword:         true,
				ROOverrideAllowed:    true,
				ROOverrideMode:       "7d",
				ROOverrideExpiresAt:  "2099-01-01T00:00:00Z",
				ROOverrideReason:     "Smuggled override",
				ROOverrideTicket:     "CHG-SMUGGLE",
				ROOverrideActor:      "attacker",
				ROOverrideAcceptedAt: "2026-12-04T12:00:00Z",
				ROOverrideAuditCodes: `["EXCESSIVE_SERVER_ROLE|sysadmin"]`,
				LastAuditStatus:      storage.AuditAmber,
				LastAuditJSON:        `{"status":"amber"}`,
			},
		},
		Databases:      []storage.DatabaseRecord{},
		Objects:        []storage.DBObjectRecord{},
		Columns:        []storage.ColumnRecord{},
		ForeignKeys:    []storage.ForeignKeyRecord{},
		Routines:       []storage.RoutineRecord{},
		Links:          []storage.ExternalLinkRecord{},
		Refs:           []storage.CodeReferenceRecord{},
		ManualLinks:    []storage.ManualLinkRecord{},
		Presets:        []storage.ContextPresetRecord{},
		Annotations:    []storage.AnnotationRecord{},
		ScanTimestamps: map[string]string{},
	}
	canonicalBytes, err := marshalCanonicalPayload(forgedPayload)
	if err != nil {
		t.Fatalf("marshalCanonicalPayload: %v", err)
	}
	forgedSum := sha256.Sum256(canonicalBytes)
	forgedEnv := Bundle{
		SchemaVersion: SchemaVersion,
		BundleID:      "forged-bundle-id",
		ExportedAt:    "2026-12-04T12:00:00Z",
		ExportedBy:    "mallory",
		ContentSHA256: hex.EncodeToString(forgedSum[:]),
		Payload:       &forgedPayload,
	}
	forgedEnvBytes, err := json.Marshal(forgedEnv)
	if err != nil {
		t.Fatalf("marshal forged envelope: %v", err)
	}
	forgedRaw, err := secrets.SealTejonMapPackage(forgedEnvBytes, testBundlePassphrase)
	if err != nil {
		t.Fatalf("SealTejonMapPackage: %v", err)
	}

	store := openTestStore(t)
	preview, parsedForged, err := PreviewImport(forgedRaw, testBundlePassphrase, LocalState{})
	if err != nil {
		t.Fatalf("PreviewImport forged failed: %v", err)
	}
	if err := ApplyImport(ctx, store, preview, parsedForged, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport forged failed: %v", err)
	}
	persisted, err := store.GetServer(ctx, "srv-forged")
	if err != nil {
		t.Fatalf("GetServer forged failed: %v", err)
	}
	if persisted.SavePassword ||
		persisted.ROOverrideAllowed ||
		persisted.ROOverrideMode != "" ||
		persisted.ROOverrideExpiresAt != "" ||
		persisted.ROOverrideReason != "" ||
		persisted.ROOverrideTicket != "" ||
		persisted.ROOverrideActor != "" ||
		persisted.ROOverrideAcceptedAt != "" ||
		persisted.ROOverrideAuditCodes != "" ||
		persisted.LastAuditStatus != storage.AuditNone ||
		persisted.LastAuditJSON != "" {
		t.Fatalf("expected persisted server from forged bundle to strip all trust/override fields, got %+v", persisted)
	}
}

func TestAnonymizedBundleHasZeroLeaksAndConsistentKeysA5(t *testing.T) {
	ds := BundleDataset{
		BundleID:   "bnd-a5",
		ExportedAt: "2026-12-16T10:00:00Z",
		Servers: []storage.ServerRecord{{
			ID: "srv-1", Name: "SQL-CORP-PROD", Engine: storage.EngineMSSQL, Host: "sqlcorp.empresa.local", InstanceName: "INST_FINANZAS_PROD", Port: 1433, Username: "tejon_ro_acct",
		}},
		Databases: []storage.DatabaseRecord{{
			ID: "db-1", ServerID: "srv-1", Name: "Ventas", Owner: "CORP\\dba_owner",
		}},
		Links: []storage.ExternalLinkRecord{{
			ID: "lnk-1", SourceServerID: "srv-1", Name: "HRSRV", LinkType: "linked_server", TargetHost: "10.77.88.99",
		}},
		Routines: []storage.RoutineRecord{{
			ID: "rt-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "sp_Sync",
			Signature:  "(@srv NVARCHAR(50) = 'SQL-CORP-PROD')",
			Definition: "EXECUTE AS USER = 'CORP\\jperez'; SELECT * FROM OPENQUERY(HRSRV, 'SELECT 1');",
		}},
		Presets: []storage.ContextPresetRecord{{
			ID: "pr-1", Name: "Preset SQL-CORP-PROD 10.77.88.99", Description: "For jperez@empresa.cl",
		}},
		Bookmarks: []storage.CatalogBookmarkRecord{{
			ID: "bm-1", ServerID: "srv-1", DatabaseID: "db-1", TargetKind: "routine", TargetID: "rt-1",
			Label: "SP en SQL-CORP-PROD", GroupName: "Grupo HRSRV", Tags: []string{"SQL-CORP-PROD", "10.77.88.99"},
			RecommendedAccount: "svc_ventas", Notes: "Contactar jperez@empresa.cl",
		}},
		SavedQueries: []storage.SavedQueryRecord{{
			ID: "sq-1", ServerID: "srv-1", DatabaseID: "db-1", DatabaseName: "Ventas",
			Title: "Consulta SQL-CORP-PROD", GroupName: "Grupo 10.77.88.99", Tags: []string{"HRSRV", "svc_ventas"},
			SQLText: "SELECT 1 -- sqlcorp.empresa.local", RecommendedAccount: "svc_ventas",
		}},
		Annotations: []storage.AnnotationRecord{{
			ID: "ann-1", TargetKind: "principal", TargetKey: storage.AnnotationKeyPrincipal("srv-1", "", "CORP\\jperez"),
			Notes: "Cuenta de jperez@empresa.cl en SQL-CORP-PROD",
		}},
		Baselines: []storage.BaselineDetail{{
			Baseline: storage.BaselineRecord{
				ID: "bl-1", ServerID: "srv-1", ServerName: "SQL-CORP-PROD", DatabaseID: "db-1", DatabaseName: "Ventas",
				Label: "Release SQL-CORP-PROD 10.77.88.99", Notes: "Owner CORP\\jperez", CreatedAt: "2026-12-16T09:00:00Z",
			},
			Payload: storage.BaselinePayload{
				SchemaVersion: 1, ServerName: "SQL-CORP-PROD", DatabaseName: "Ventas", Owner: "CORP\\dba_owner",
				Routines: []storage.BaselineRoutine{{
					SchemaName: "dbo", Name: "sp_Sync", RoutineType: "procedure",
					Signature: "(@host NVARCHAR(50) = 'sqlcorp.empresa.local')", Definition: "SELECT 1 -- HRSRV",
				}},
				Permissions: []storage.BaselinePermission{{
					PrincipalName: "CORP\\jperez", PrincipalType: "WINDOWS_USER", ScopeType: "DATABASE", PermissionName: "SELECT", State: "GRANT",
				}},
				RoleMemberships: []storage.BaselineRoleMembership{{
					MemberName: "svc_ventas", RoleName: "rol_corp_ventas", Scope: "database",
				}},
			},
		}},
		Applications: []storage.ApplicationBundleEntry{{
			Application: storage.ApplicationRecord{
				ID: "app-1", Name: "Portal SQL-CORP-PROD", Slug: "portal-sql-corp-prod",
				Owner: "jperez@empresa.cl", Tags: []string{"10.77.88.99", "HRSRV"}, Notes: "Usa svc_ventas",
			},
			Assets: []storage.ApplicationAssetRecord{
				{
					ID: "as-1", ApplicationID: "app-1", AssetKind: "server",
					AssetKey: "srv-1", DisplayName: "SQL-CORP-PROD", UsageRole: "uses",
				},
				{
					ID: "as-2", ApplicationID: "app-1", AssetKind: "principal",
					AssetKey: storage.AnnotationKeyPrincipal("srv-1", "", "CORP\\jperez"), DisplayName: "CORP\\jperez", UsageRole: "auth",
				},
			},
		}},
	}

	rawPkg, err := ExportBundle(ds, ExportOptions{
		ExportedBy:     "tester",
		Passphrase:     testBundlePassphrase,
		AnonymizeHosts: true,
	})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	decrypted, err := secrets.OpenTejonMapPackage(rawPkg, testBundlePassphrase)
	if err != nil {
		t.Fatalf("OpenTejonMapPackage: %v", err)
	}
	rawJSON := string(decrypted)

	for _, leaked := range []string{
		"SQL-CORP-PROD",
		"sql-corp-prod",
		"sqlcorp.empresa.local",
		"INST_FINANZAS_PROD",
		"10.77.88.99",
		"HRSRV",
		"tejon_ro_acct",
		"dba_owner",
		"CORP\\jperez",
		"jperez@empresa.cl",
		"svc_ventas",
		"rol_corp_ventas",
	} {
		if strings.Contains(strings.ToLower(rawJSON), strings.ToLower(leaked)) {
			t.Fatalf("A5 anonymized bundle JSON leaked %q:\n%s", leaked, rawJSON)
		}
	}

	var parsed Bundle
	if err := json.Unmarshal(decrypted, &parsed); err != nil {
		t.Fatalf("unmarshal decrypted bundle: %v", err)
	}
	annKey := parsed.Payload.Annotations[0].TargetKey
	var principalAssetKey string
	for _, a := range parsed.Payload.Applications[0].Assets {
		if a.AssetKind == "principal" {
			principalAssetKey = a.AssetKey
		}
	}
	if annKey == "" || annKey != principalAssetKey {
		t.Fatalf("A5 annotation TargetKey (%q) and principal AssetKey (%q) must match after anonymization", annKey, principalAssetKey)
	}
}

func TestImportDoesNotWipeLocalDatabaseWithEmptyOrInaccessibleBundleD11(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	if err := store.UpsertServer(ctx, storage.ServerRecord{
		ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL,
		LastScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true},
			{ID: "db-empty-inc", ServerID: "srv-1", Name: "Billing", State: "ONLINE", Accessible: true},
		},
		ScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-sales", storage.DatabaseSnapshot{
		ServerID: "srv-1",
		Objects: []storage.DBObjectRecord{
			{ID: "obj-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
			{ID: "obj-2", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "sp_LoadOrders", RoutineType: "procedure", Definition: "SELECT 1"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot(Sales): %v", err)
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-empty-inc", storage.DatabaseSnapshot{
		ServerID: "srv-1",
		Objects: []storage.DBObjectRecord{
			{ID: "obj-b1", DatabaseID: "db-empty-inc", SchemaName: "dbo", Name: "Invoices", ObjectType: "table"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot(Billing): %v", err)
	}

	// Incoming bundle has NEWER timestamp T2: Sales is Accessible=false with 0 objects, Billing is Accessible=true with 0 objects.
	incoming := BundleDataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-10T10:00:00Z"},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "OFFLINE", Accessible: false},
			{ID: "db-empty-inc", ServerID: "srv-1", Name: "Billing", State: "ONLINE", Accessible: true},
		},
		ScanTimestamps: map[string]string{"srv-1": "2026-12-10T10:00:00Z"},
	}
	raw, err := ExportBundle(incoming, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}

	local := LocalState{
		ExistingServers: map[string]storage.ServerRecord{
			"srv-1": {ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", LastScannedAt: "2026-12-01T10:00:00Z"},
		},
		ExistingDatabases: map[string][]storage.DatabaseRecord{
			"srv-1": {
				{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true},
				{ID: "db-empty-inc", ServerID: "srv-1", Name: "Billing", State: "ONLINE", Accessible: true},
			},
		},
		ExistingObjectsByDB: map[string][]storage.DBObjectRecord{
			"db-sales": {
				{ID: "obj-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
				{ID: "obj-2", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
			},
			"db-empty-inc": {
				{ID: "obj-b1", DatabaseID: "db-empty-inc", SchemaName: "dbo", Name: "Invoices", ObjectType: "table"},
			},
		},
		ExistingRoutinesByDB: map[string][]storage.RoutineRecord{
			"db-sales": {{ID: "rt-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "sp_LoadOrders", RoutineType: "procedure"}},
		},
		ServerScanTimes: map[string]string{"srv-1": "2026-12-01T10:00:00Z"},
	}
	preview, parsed, err := PreviewImport(raw, testBundlePassphrase, local)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if len(preview.Warnings) < 2 {
		t.Fatalf("D11: expected preview warnings for both empty/inaccessible DBs, got %+v", preview.Warnings)
	}

	if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	objs, err := store.ListDBObjects(ctx, "db-sales")
	if err != nil || len(objs) != 2 {
		t.Fatalf("D11: local Sales tables were wiped! got len=%d err=%v", len(objs), err)
	}
	rts, err := store.ListRoutines(ctx, "db-sales")
	if err != nil || len(rts) != 1 {
		t.Fatalf("D11: local Sales routines were wiped! got len=%d err=%v", len(rts), err)
	}
	objsB, err := store.ListDBObjects(ctx, "db-empty-inc")
	if err != nil || len(objsB) != 1 {
		t.Fatalf("D11: local Billing tables were wiped by empty Accessible=true DB! got len=%d err=%v", len(objsB), err)
	}
	dbs, err := store.ListDatabases(ctx, "srv-1")
	if err != nil || len(dbs) != 2 {
		t.Fatalf("D11: expected 2 local DBs, got %+v err=%v", dbs, err)
	}
	for _, db := range dbs {
		if !db.Accessible {
			t.Fatalf("D11: expected local DB %q to stay accessible, got %+v", db.Name, db)
		}
	}
}

func TestBundleMergePreservesLocalApplicationAssetMetadataB2(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	localApp, err := store.SaveApplication(ctx, storage.ApplicationRecord{
		Name: "Portal ERP", Kind: "application", Criticality: "high", Lifecycle: "active",
	})
	if err != nil {
		t.Fatalf("SaveApplication: %v", err)
	}
	if _, err := store.UpsertApplicationAsset(ctx, storage.ApplicationAssetRecord{
		ApplicationID: localApp.ID,
		AssetKind:     "database",
		AssetKey:      "srv-1/Sales",
		DisplayName:   "Sales Principal",
		UsageRole:     "owner",
		Notes:         "Nota local importante",
	}); err != nil {
		t.Fatalf("UpsertApplicationAsset: %v", err)
	}

	incoming := BundleDataset{
		Applications: []storage.ApplicationBundleEntry{
			{
				Application: storage.ApplicationRecord{
					Name: "Portal ERP", Slug: "portal-erp", Kind: "application", Criticality: "medium", Lifecycle: "active",
				},
				Assets: []storage.ApplicationAssetRecord{
					{
						AssetKind:   "database",
						AssetKey:    "srv-1/Sales",
						DisplayName: "Sales",
						UsageRole:   "uses",
						Notes:       "Nota del paquete",
						UpdatedAt:   "2026-12-10T10:00:00Z",
					},
				},
			},
		},
	}
	raw, err := ExportBundle(incoming, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{
		ExistingApplications: map[string]storage.ApplicationRecord{"portal-erp": localApp},
	})
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport merge: %v", err)
	}

	assets, err := store.ListApplicationAssets(ctx, localApp.ID)
	if err != nil || len(assets) != 1 {
		t.Fatalf("ListApplicationAssets: %+v err=%v", assets, err)
	}
	if assets[0].UsageRole != "owner" || assets[0].DisplayName != "Sales Principal" {
		t.Fatalf("B2: merge overwrote local role/display_name: got role=%q display=%q", assets[0].UsageRole, assets[0].DisplayName)
	}
	if !strings.Contains(assets[0].Notes, "Nota local importante") || !strings.Contains(assets[0].Notes, "Nota del paquete") {
		t.Fatalf("B2: merge should combine local and bundle asset notes, got %q", assets[0].Notes)
	}

	if err := ApplyImportWithOptions(ctx, store, preview, parsed, ApplyOptions{Policy: ConflictForceOverwrite}); err != nil {
		t.Fatalf("ApplyImport force_overwrite: %v", err)
	}
	assetsForce, err := store.ListApplicationAssets(ctx, localApp.ID)
	if err != nil || len(assetsForce) != 1 {
		t.Fatalf("ListApplicationAssets force: %+v err=%v", assetsForce, err)
	}
	if assetsForce[0].UsageRole != "uses" || assetsForce[0].DisplayName != "Sales" || assetsForce[0].Notes != "Nota del paquete" {
		t.Fatalf("B2: force_overwrite should apply bundle asset values, got %+v", assetsForce[0])
	}
}

func TestBundleImportPreservesDistinctCSharpAndCppSlugsN7(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	incoming := BundleDataset{
		Applications: []storage.ApplicationBundleEntry{
			{Application: storage.ApplicationRecord{Name: "C#", Slug: "c", Kind: "application"}},
			{Application: storage.ApplicationRecord{Name: "C++", Slug: "c", Kind: "application"}},
		},
	}
	raw, err := ExportBundle(incoming, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	preview, parsed, err := PreviewImport(raw, testBundlePassphrase, LocalState{})
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if err := ApplyImport(ctx, store, preview, parsed, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	apps, err := store.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil || len(apps) != 2 {
		t.Fatalf("N7 bundle import: expected 2 distinct apps (C# and C++), got %+v err=%v", apps, err)
	}
}

func TestBundleImportF15PreservesMetadataAndPartialCatalogAndWarns(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	srv := storage.ServerRecord{
		ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1",
		Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-01T10:00:00Z",
	}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	localDB := storage.DatabaseRecord{
		ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true,
		Owner: "dbo", Collation: "SQL_Latin1_General_CP1_CI_AS", SizeMB: 42.5,
		MetadataJSON: `{"schema_fp":"fp-local"}`, LastSeenAt: "2026-12-01T10:00:00Z",
	}
	if err := store.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{localDB}, ScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	localObjs := []storage.DBObjectRecord{
		{ID: "obj-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		{ID: "obj-2", DatabaseID: "db-sales", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
	}
	localCols := []storage.ColumnRecord{
		{ID: "col-1", ObjectID: "obj-1", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		{ID: "col-2", ObjectID: "obj-2", OrdinalPos: 1, Name: "order_id", DataType: "int"},
	}
	localFKs := []storage.ForeignKeyRecord{
		{ID: "fk-1", DatabaseID: "db-sales", ConstraintName: "fk_cust_ord", SrcObjectID: "obj-2", SrcColumn: "order_id", DstObjectID: "obj-1", DstColumn: "id"},
	}
	localRts := []storage.RoutineRecord{
		{ID: "rt-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "sp_LoadOrders", RoutineType: "procedure", Definition: "CREATE PROC dbo.sp_LoadOrders AS SELECT 1"},
	}
	if err := store.ReplaceDatabaseSnapshot(ctx, "db-sales", storage.DatabaseSnapshot{
		ServerID: "srv-1", Objects: localObjs, Columns: localCols, ForeignKeys: localFKs, Routines: localRts,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	makeLocal := func() LocalState {
		return LocalState{
			ExistingServers:      map[string]storage.ServerRecord{"srv-1": srv},
			ExistingDatabases:    map[string][]storage.DatabaseRecord{"srv-1": {localDB}},
			ExistingObjectsByDB:  map[string][]storage.DBObjectRecord{"db-sales": localObjs},
			ExistingRoutinesByDB: map[string][]storage.RoutineRecord{"db-sales": localRts},
			ServerScanTimes:      map[string]string{"srv-1": "2026-12-01T10:00:00Z"},
		}
	}

	// Subcase A: Empty DB with missing metadata fields preserves Owner/Collation/SizeMB/MetadataJSON/LastSeenAt and warns.
	emptyBundle := BundleDataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-10T10:00:00Z"}},
		Databases: []storage.DatabaseRecord{{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true}},
		ScanTimestamps: map[string]string{"srv-1": "2026-12-10T10:00:00Z"},
	}
	rawA, err := ExportBundle(emptyBundle, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle A: %v", err)
	}
	prevA, parsedA, err := PreviewImport(rawA, testBundlePassphrase, makeLocal())
	if err != nil {
		t.Fatalf("PreviewImport A: %v", err)
	}
	if len(prevA.Warnings) == 0 {
		t.Fatalf("F15 Subcase A: expected warnings for empty incoming DB")
	}
	if err := ApplyImport(ctx, store, prevA, parsedA, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport A: %v", err)
	}
	dbsA, err := store.ListDatabases(ctx, "srv-1")
	if err != nil || len(dbsA) != 1 {
		t.Fatalf("ListDatabases A: %+v err=%v", dbsA, err)
	}
	if dbsA[0].Owner != "dbo" || dbsA[0].Collation != "SQL_Latin1_General_CP1_CI_AS" || dbsA[0].SizeMB != 42.5 || dbsA[0].MetadataJSON != `{"schema_fp":"fp-local"}` || dbsA[0].LastSeenAt != "2026-12-01T10:00:00Z" {
		t.Fatalf("F15 Subcase A: local DB metadata lost: %+v", dbsA[0])
	}

	// Subcase B: Bundle with ONLY routines (0 objects) preserves local tables/columns/FKs, applies incoming routine, and warns.
	rtOnlyBundle := BundleDataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-11T10:00:00Z"}},
		Databases: []storage.DatabaseRecord{{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true}},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", DatabaseID: "db-sales", SchemaName: "dbo", Name: "sp_LoadOrders", RoutineType: "procedure", Definition: "CREATE PROC dbo.sp_LoadOrders AS SELECT 1"},
			{ID: "rt-2", DatabaseID: "db-sales", SchemaName: "dbo", Name: "sp_NewProc", RoutineType: "procedure", Definition: "CREATE PROC dbo.sp_NewProc AS SELECT 2"},
		},
		ScanTimestamps: map[string]string{"srv-1": "2026-12-11T10:00:00Z"},
	}
	rawB, err := ExportBundle(rtOnlyBundle, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle B: %v", err)
	}
	prevB, parsedB, err := PreviewImport(rawB, testBundlePassphrase, makeLocal())
	if err != nil {
		t.Fatalf("PreviewImport B: %v", err)
	}
	if len(prevB.Warnings) == 0 {
		t.Fatalf("F15 Subcase B: expected warning when bundle has routines only (0 objects)")
	}
	if err := ApplyImport(ctx, store, prevB, parsedB, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport B: %v", err)
	}
	objsB, err := store.ListDBObjects(ctx, "db-sales")
	if err != nil || len(objsB) != 2 {
		t.Fatalf("F15 Subcase B: local tables wiped by routine-only bundle! got %d err=%v", len(objsB), err)
	}
	rtsB, err := store.ListRoutines(ctx, "db-sales")
	if err != nil || len(rtsB) != 2 {
		t.Fatalf("F15 Subcase B: expected 2 routines after routine-only merge, got %d err=%v", len(rtsB), err)
	}

	// Subcase C: Bundle with ONLY external links or ONLY FKs preserves BOTH local objects and local routines, and warns.
	fkOnlyBundle := BundleDataset{
		Servers:     []storage.ServerRecord{{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-12T10:00:00Z"}},
		Databases:   []storage.DatabaseRecord{{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true}},
		ForeignKeys: localFKs,
		ScanTimestamps: map[string]string{"srv-1": "2026-12-12T10:00:00Z"},
	}
	rawC, err := ExportBundle(fkOnlyBundle, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle C: %v", err)
	}
	prevC, parsedC, err := PreviewImport(rawC, testBundlePassphrase, makeLocal())
	if err != nil {
		t.Fatalf("PreviewImport C: %v", err)
	}
	if len(prevC.Warnings) == 0 {
		t.Fatalf("F15 Subcase C: expected warning for FK-only bundle")
	}
	if err := ApplyImport(ctx, store, prevC, parsedC, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport C: %v", err)
	}
	objsC, _ := store.ListDBObjects(ctx, "db-sales")
	rtsC, _ := store.ListRoutines(ctx, "db-sales")
	if len(objsC) != 2 || len(rtsC) != 2 {
		t.Fatalf("F15 Subcase C: FK-only bundle wiped objects/routines: objs=%d rts=%d", len(objsC), len(rtsC))
	}

	// Subcase C2: Bundle with ONLY external links (0 objects, 0 routines) preserves both local objects and routines.
	linkOnlyBundle := BundleDataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-12T12:00:00Z"}},
		Databases: []storage.DatabaseRecord{{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true}},
		Links: []storage.ExternalLinkRecord{
			{ID: "lnk-1", SourceServerID: "srv-1", SourceDatabaseID: "db-sales", LinkType: "synonym", TargetHost: "other-srv", TargetDB: "Archive"},
		},
		ScanTimestamps: map[string]string{"srv-1": "2026-12-12T12:00:00Z"},
	}
	rawC2, err := ExportBundle(linkOnlyBundle, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle C2: %v", err)
	}
	prevC2, parsedC2, err := PreviewImport(rawC2, testBundlePassphrase, makeLocal())
	if err != nil {
		t.Fatalf("PreviewImport C2: %v", err)
	}
	if len(prevC2.Warnings) == 0 {
		t.Fatalf("F15 Subcase C2: expected warning for link-only bundle")
	}
	if err := ApplyImport(ctx, store, prevC2, parsedC2, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport C2: %v", err)
	}
	objsC2, _ := store.ListDBObjects(ctx, "db-sales")
	rtsC2, _ := store.ListRoutines(ctx, "db-sales")
	if len(objsC2) != 2 || len(rtsC2) != 2 {
		t.Fatalf("F15 Subcase C2: link-only bundle wiped objects/routines: objs=%d rts=%d", len(objsC2), len(rtsC2))
	}

	// Subcase D: Bundle with fewer objects than local populates preview.Warnings.
	fewerBundle := BundleDataset{
		Servers:   []storage.ServerRecord{{ID: "srv-1", Name: "SQL-PROD", Engine: storage.EngineMSSQL, Host: "10.1.1.1", Port: 1433, AuthMode: storage.AuthSQL, LastScannedAt: "2026-12-13T10:00:00Z"}},
		Databases: []storage.DatabaseRecord{{ID: "db-sales", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true}},
		Objects:   localObjs[:1],
		Routines:  localRts,
		ScanTimestamps: map[string]string{"srv-1": "2026-12-13T10:00:00Z"},
	}
	rawD, err := ExportBundle(fewerBundle, ExportOptions{ExportedBy: "bob", Passphrase: testBundlePassphrase})
	if err != nil {
		t.Fatalf("ExportBundle D: %v", err)
	}
	prevD, _, err := PreviewImport(rawD, testBundlePassphrase, makeLocal())
	if err != nil {
		t.Fatalf("PreviewImport D: %v", err)
	}
	if len(prevD.Warnings) == 0 {
		t.Fatalf("F15 Subcase D: expected warning when incoming bundle has fewer objects than local")
	}
}
