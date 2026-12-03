package bundle

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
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
				TargetKey:  "OrdersDB/dbo/Orders",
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

	t.Run("ExportBundle with passphrase encrypts payload and strips secrets", func(t *testing.T) {
		ds := sampleDataset()
		rawEnc, err := ExportBundle(ds, ExportOptions{
			ExportedBy: "alice",
			Passphrase: "team-secret-passphrase",
		})
		if err != nil {
			t.Fatalf("ExportBundle encrypted failed: %v", err)
		}

		// Raw encrypted bytes must never expose DB passwords, api_key, or plaintext schema names.
		forbidden := []string{
			"SuperSecretDBPass!",
			"HiddenRoutinePwd!",
			"LinkSecretPass!",
			"sk-live-secret-999",
			"sk-routine-secret",
			"sk-link-secret",
			"OrdersDB",
			"sp_CloseOrder",
		}
		for _, needle := range forbidden {
			if bytes.Contains(rawEnc, []byte(needle)) {
				t.Fatalf("encrypted bundle leaked %q in raw bytes", needle)
			}
		}

		var env Bundle
		if err := json.Unmarshal(rawEnc, &env); err != nil {
			t.Fatalf("unmarshal encrypted bundle: %v", err)
		}
		if env.SchemaVersion != SchemaVersion || !env.Encrypted || env.Payload != nil || env.EncryptedPayload == "" {
			t.Fatalf("unexpected encrypted bundle envelope: %+v", env)
		}

		// Wrong passphrase fails PreviewImport.
		if _, _, err := PreviewImport(rawEnc, "wrong-passphrase", LocalState{}); err == nil {
			t.Fatal("expected error when decrypting bundle with wrong passphrase")
		}

		// Unencrypted export also scrubs embedded DB passwords, api_key, and clears SavePassword.
		rawPlain, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle plain failed: %v", err)
		}
		for _, secret := range []string{"SuperSecretDBPass!", "HiddenRoutinePwd!", "LinkSecretPass!", "sk-live-secret-999", "sk-routine-secret", "sk-link-secret", "10.20.30.40", "10.20.30.50"} {
			if bytes.Contains(rawPlain, []byte(secret)) {
				t.Fatalf("unencrypted anonymized bundle leaked %q", secret)
			}
		}

		var plainEnv Bundle
		if err := json.Unmarshal(rawPlain, &plainEnv); err != nil {
			t.Fatalf("unmarshal plain bundle: %v", err)
		}
		if plainEnv.Payload.Servers[0].SavePassword {
			t.Fatal("expected SavePassword to be forced false in exported bundle")
		}

		// Deterministic ContentSHA256 across encrypted vs plain export (without host anonymization).
		rawPlainNoAnon, err := ExportBundle(ds, ExportOptions{ExportedBy: "bob"})
		if err != nil {
			t.Fatalf("ExportBundle plain no-anon failed: %v", err)
		}
		var plainNoAnonEnv Bundle
		_ = json.Unmarshal(rawPlainNoAnon, &plainNoAnonEnv)
		if env.ContentSHA256 == "" || env.ContentSHA256 != plainNoAnonEnv.ContentSHA256 {
			t.Fatalf("expected deterministic ContentSHA256 across exports, got enc=%q plain=%q", env.ContentSHA256, plainNoAnonEnv.ContentSHA256)
		}
	})

	t.Run("PreviewImport returns no_changes when ContentSHA256 already imported", func(t *testing.T) {
		ds := sampleDataset()
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		var env Bundle
		_ = json.Unmarshal(raw, &env)

		preview, _, err := PreviewImport(raw, "", LocalState{
			ImportedHashes: map[string]bool{env.ContentSHA256: true},
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "no_changes" {
			t.Fatalf("expected Status=no_changes, got %q", preview.Status)
		}
	})

	t.Run("PreviewImport returns no_changes when ContentSHA256 case differs", func(t *testing.T) {
		ds := sampleDataset()
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		var env Bundle
		_ = json.Unmarshal(raw, &env)
		upperHash := strings.ToUpper(env.ContentSHA256)
		env.ContentSHA256 = upperHash
		rawUpper, _ := json.Marshal(env)

		preview, _, err := PreviewImport(rawUpper, "", LocalState{
			ImportedHashes: map[string]bool{strings.ToLower(env.ContentSHA256): true},
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "no_changes" {
			t.Fatalf("expected Status=no_changes on uppercase ContentSHA256, got %q", preview.Status)
		}
	})

	t.Run("Anti-downgrade blocks older ScanTimestamp and older Annotation.UpdatedAt", func(t *testing.T) {
		store := openTestStore(t)
		// Seed newer local state in SQLite.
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
			TargetKey:  "OrdersDB/dbo/Orders",
			Notes:      "Newer local business rule",
			Source:     "human",
			UpdatedAt:  "2026-12-01T16:00:00Z",
		})
		if err != nil {
			t.Fatalf("UpsertAnnotation failed: %v", err)
		}

		// Bundle has older server scan time (11:00 < 15:00) and older annotation (11:30 < 16:00).
		raw, err := ExportBundle(sampleDataset(), ExportOptions{ExportedBy: "alice", Passphrase: "pw"})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		local := LocalState{
			ServerScanTimes: map[string]string{"srv-1": "2026-12-01T15:00:00Z"},
			ExistingServers: map[string]storage.ServerRecord{"srv-1": newerSrv},
			Annotations: map[string]storage.AnnotationRecord{
				"object|OrdersDB/dbo/Orders": newerAnn,
			},
		}
		preview, parsedBundle, err := PreviewImport(raw, "pw", local)
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "downgrade_blocked" {
			t.Fatalf("expected Status=downgrade_blocked, got %q", preview.Status)
		}
		if len(preview.Conflicts) != 2 {
			t.Fatalf("expected 2 downgrade conflicts (server + annotation), got %d: %+v", len(preview.Conflicts), preview.Conflicts)
		}

		// ApplyImport under reject_downgrade must error and preserve newer local state.
		if err := ApplyImport(ctx, store, preview, parsedBundle, ConflictRejectDowngrade); err == nil {
			t.Fatal("expected ApplyImport to refuse downgrade under reject_downgrade policy")
		}

		gotSrv, err := store.GetServer(ctx, "srv-1")
		if err != nil {
			t.Fatalf("GetServer failed: %v", err)
		}
		if gotSrv.LastScannedAt != "2026-12-01T15:00:00Z" {
			t.Fatalf("local server LastScannedAt was overwritten: %q", gotSrv.LastScannedAt)
		}
		gotAnns, err := store.ListAnnotations(ctx, "object", "OrdersDB/dbo/Orders")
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
		// Seed older local annotation so bundle annotation is newer.
		if _, err := store.UpsertAnnotation(ctx, storage.AnnotationRecord{
			TargetKind: "object",
			TargetKey:  "OrdersDB/dbo/Orders",
			Notes:      "Old local note",
			Source:     "ai_draft",
			UpdatedAt:  "2026-12-01T08:00:00Z",
		}); err != nil {
			t.Fatalf("seed annotation failed: %v", err)
		}

		ds := sampleDataset()
		// Add a brand new table + columns in the bundle.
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
			Passphrase: "shared-bundle-password",
		})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		local := LocalState{
			Annotations: map[string]storage.AnnotationRecord{
				"object|OrdersDB/dbo/Orders": {
					TargetKind: "object",
					TargetKey:  "OrdersDB/dbo/Orders",
					Notes:      "Old local note",
					UpdatedAt:  "2026-12-01T08:00:00Z",
				},
			},
		}
		preview, parsedBundle, err := PreviewImport(raw, "shared-bundle-password", local)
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

		// Verify new table and columns exist in store.
		objs, err := store.ListDBObjects(ctx, "db-1")
		if err != nil {
			t.Fatalf("ListDBObjects failed: %v", err)
		}
		if len(objs) != 2 {
			t.Fatalf("expected 2 objects in db-1, got %d", len(objs))
		}
		cols, err := store.ListColumns(ctx, "obj-invoices")
		if err != nil || len(cols) != 1 || cols[0].Name != "InvoiceID" {
			t.Fatalf("expected InvoiceID column on new table, got %+v, err=%v", cols, err)
		}

		// Verify newer annotation updated.
		anns, err := store.ListAnnotations(ctx, "object", "OrdersDB/dbo/Orders")
		if err != nil || len(anns) != 1 || anns[0].Notes != "Primary order ledger" {
			t.Fatalf("expected updated annotation, got %+v, err=%v", anns, err)
		}

		// Verify hash recorded in bundle_imports.
		recorded, err := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		if err != nil || !recorded {
			t.Fatalf("expected bundle hash %q to be recorded in bundle_imports (recorded=%v, err=%v)", preview.ContentSHA256, recorded, err)
		}

		// Re-importing the same bundle now previews as no_changes.
		imported, _ := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		rePreview, _, err := PreviewImport(raw, "shared-bundle-password", LocalState{
			ImportedHashes: map[string]bool{preview.ContentSHA256: imported},
		})
		if err != nil {
			t.Fatalf("re-preview failed: %v", err)
		}
		if rePreview.Status != "no_changes" {
			t.Fatalf("expected second PreviewImport Status=no_changes, got %q", rePreview.Status)
		}
	})

	t.Run("Tampered ContentSHA256 fails PreviewImport", func(t *testing.T) {
		raw, err := ExportBundle(sampleDataset(), ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}
		tampered := strings.Replace(string(raw), "Primary order ledger", "Tampered ledger", 1)
		if _, _, err := PreviewImport([]byte(tampered), "", LocalState{}); err == nil {
			t.Fatal("expected integrity error when bundle content does not match content_sha256")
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
			TargetKey:  "OrdersDB/dbo/Orders",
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
			TargetKey:  "OrdersDB/dbo/Orders/OrderID",
			Notes:      "Brand new column note",
			Source:     "human",
			UpdatedAt:  "2026-12-01T11:45:00Z",
		})
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle failed: %v", err)
		}

		preview, parsedBundle, err := PreviewImport(raw, "", LocalState{
			ServerScanTimes: map[string]string{"srv-1": "2026-12-01T15:00:00Z"},
			ExistingServers: map[string]storage.ServerRecord{"srv-1": newerSrv},
			Annotations: map[string]storage.AnnotationRecord{
				"object|OrdersDB/dbo/Orders": newerAnn,
			},
		})
		if err != nil {
			t.Fatalf("PreviewImport failed: %v", err)
		}
		if preview.Status != "downgrade_blocked" {
			t.Fatalf("expected downgrade_blocked preview, got %q", preview.Status)
		}

		if err := ApplyImport(ctx, store, preview, parsedBundle, ConflictKeepNewer); err != nil {
			t.Fatalf("ApplyImport with ConflictKeepNewer failed: %v", err)
		}

		gotSrv, _ := store.GetServer(ctx, "srv-1")
		if gotSrv.LastScannedAt != "2026-12-01T15:00:00Z" {
			t.Fatalf("expected newer server scan time preserved, got %q", gotSrv.LastScannedAt)
		}
		objAnns, _ := store.ListAnnotations(ctx, "object", "OrdersDB/dbo/Orders")
		if len(objAnns) != 1 || objAnns[0].Notes != "Newer local note" {
			t.Fatalf("expected newer annotation preserved, got %+v", objAnns)
		}
		colAnns, _ := store.ListAnnotations(ctx, "column", "OrdersDB/dbo/Orders/OrderID")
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
			TargetKey:  "OrdersDB/dbo/Orders",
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
				TargetKey:  "OrdersDB/dbo/Orders",
				Notes:      "AI draft overwrite attempt",
				Source:     "ai_draft",
				UpdatedAt:  "2026-12-01T12:00:00Z",
			},
		}

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, "", LocalState{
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
		if gotSrv.EngineVersion != "16.0.4105.2" || gotSrv.EngineMajorVersion != 16 || gotSrv.EngineEdition != "Enterprise Edition" {
			t.Fatalf("expected non-empty engine version/edition updated, got %+v", gotSrv)
		}

		dbs, err := store.ListDatabases(ctx, "srv-1")
		if err != nil || len(dbs) != 2 {
			t.Fatalf("expected local-only database preserved alongside imported DB, err=%v dbs=%+v", err, dbs)
		}
		prins, err := store.ListPrincipals(ctx, "srv-1")
		if err != nil || len(prins) != 2 {
			t.Fatalf("expected both server and DB principals preserved, err=%v prins=%+v", err, prins)
		}
		perms, err := store.ListPermissions(ctx, "srv-1")
		if err != nil || len(perms) != 2 {
			t.Fatalf("expected both server and DB permissions preserved, err=%v perms=%+v", err, perms)
		}
		gotAnn, found, err := store.GetAnnotation(ctx, "object", "OrdersDB/dbo/Orders")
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

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, "", LocalState{})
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
		// Force a foreign-key violation mid-import when saving manual link referencing a non-existent target server.
		ds.ManualLinks = []storage.ManualLinkRecord{
			{
				ID:             "ml-bad",
				SourceServerID: "srv-1",
				TargetServerID: "missing-server-id",
				Label:          "broken",
			},
		}
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, "", LocalState{})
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
		dbs, err := store.ListAllDatabases(ctx)
		if err != nil || len(dbs) != 0 {
			t.Fatalf("expected atomic rollback of databases, err=%v len=%d", err, len(dbs))
		}
		imported, err := store.HasImportedBundleHash(ctx, preview.ContentSHA256)
		if err != nil || imported {
			t.Fatalf("expected bundle_imports not recorded on rollback, imported=%v err=%v", imported, err)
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

		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle: %v", err)
		}
		for _, leaked := range []string{"sql-fin-secret.corp.local", "sql-fin-alt.corp.local", "sql-hr-hidden.corp.local"} {
			if bytes.Contains(raw, []byte(leaked)) {
				t.Fatalf("anonymized bundle leaked linked host %q in routine/payload", leaked)
			}
		}
	})

	t.Run("Import preserves local sessions and refuses anonymized overwrite of locally scanned routines/links unless force_overwrite", func(t *testing.T) {
		store := openTestStore(t)
		ds := sampleDataset()
		// Seed local scan for srv-1 + db-1 with real session and real local routine/link.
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
		raw, err := ExportBundle(anonDS, ExportOptions{ExportedBy: "alice", AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle anon: %v", err)
		}
		preview, parsed, err := PreviewImport(raw, "", LocalState{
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

	t.Run("D2: round-trips catalog dependencies with human-over-ai merge and imports legacy bundles missing dependencies", func(t *testing.T) {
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
		raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "alice", AnonymizeHosts: true})
		if err != nil {
			t.Fatalf("ExportBundle with deps: %v", err)
		}
		if bytes.Contains(raw, []byte("HiddenDepPwd!")) || bytes.Contains(raw, []byte("10.20.30.40")) {
			t.Fatalf("bundle leaked secret or IP in dependency")
		}
		preview, env, err := PreviewImport(raw, "", LocalState{})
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

		// Legacy bundle without "dependencies" JSON field imports cleanly without error.
		legacyDS := sampleDataset()
		legacyRaw, err := ExportBundle(legacyDS, ExportOptions{ExportedBy: "alice"})
		if err != nil {
			t.Fatalf("ExportBundle legacy: %v", err)
		}
		if bytes.Contains(legacyRaw, []byte(`"dependencies"`)) {
			t.Fatalf("expected empty dependencies to be omitted from JSON for legacy SHA compatibility")
		}
		legacyPreview, legacyEnv, err := PreviewImport(legacyRaw, "", LocalState{})
		if err != nil {
			t.Fatalf("PreviewImport legacy: %v", err)
		}
		if err := ApplyImport(ctx, openTestStore(t), legacyPreview, legacyEnv, ConflictKeepNewer); err != nil {
			t.Fatalf("ApplyImport legacy: %v", err)
		}
	})
}
