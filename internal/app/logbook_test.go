package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tejonmap/internal/logbook"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func seedLogbookTestCatalog(t *testing.T, h *testHarness, nameSuffix string) (ServerView, string, string, string) {
	t.Helper()
	ctx := context.Background()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "LogbookSQL-" + nameSuffix,
		Engine:       storage.EngineMSSQL,
		Host:         "10.50.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "ro_user",
		Password:     "Secret!123",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	dbID := "db-lb-" + strings.ToLower(nameSuffix)
	objID := "obj-lb-" + strings.ToLower(nameSuffix)
	colID := "col-lb-" + strings.ToLower(nameSuffix)
	rtID := "rt-lb-" + strings.ToLower(nameSuffix)
	dbName := "Billing_" + nameSuffix

	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: dbID, ServerID: srv.ID, Name: dbName, State: "ONLINE", Accessible: true, Owner: "sa"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{
				ID:          objID,
				DatabaseID:  dbID,
				SchemaName:  "dbo",
				Name:        "Invoices_" + nameSuffix,
				ObjectType:  "TABLE",
				Description: "Native invoices ledger table",
			},
		},
		Columns: []storage.ColumnRecord{
			{
				ID:         colID,
				ObjectID:   objID,
				OrdinalPos: 1,
				Name:       "GrossAmount",
				DataType:   "decimal(18,2)",
				IsNullable: false,
				IsPK:       false,
			},
		},
		Routines: []storage.RoutineRecord{
			{
				ID:          rtID,
				DatabaseID:  dbID,
				SchemaName:  "dbo",
				Name:        "usp_CloseCycle_" + nameSuffix,
				RoutineType: "PROCEDURE",
				Signature:   "()",
				Definition:  "CREATE PROCEDURE dbo.usp_CloseCycle AS SELECT 1",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	objKey := storage.AnnotationKeyObject(srv.ID, dbName, "dbo", "Invoices_"+nameSuffix)
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  objKey,
		Notes:      "Facturacion consolidada de clientes " + nameSuffix,
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}

	return srv, dbID, objID, objKey
}

func TestLogbookRPCsRequireUnlockedVaultAndClearOnLock(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	const passphrase = "vault-logbook-pass-123"
	if err := h.svc.SetMasterPassphrase(passphrase); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}

	srv, dbID, _, _ := seedLogbookTestCatalog(t, h, "Alpha")

	// Unlocked RPCs work and populate the cached in-memory FTS5 index.
	res1, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Facturacion"})
	if err != nil {
		t.Fatalf("SearchLogbook unlocked: %v", err)
	}
	if res1.Total != 1 || len(res1.Items) != 1 || res1.Items[0].ServerID != srv.ID {
		t.Fatalf("unexpected SearchLogbook result: %+v", res1)
	}

	ov1, err := h.svc.GetLogbookOverview(srv.ID, "")
	if err != nil {
		t.Fatalf("GetLogbookOverview unlocked: %v", err)
	}
	if len(ov1.Databases) != 1 || ov1.ActiveDatabase == nil || ov1.ActiveDatabase.DatabaseID != dbID {
		t.Fatalf("unexpected GetLogbookOverview result: %+v", ov1)
	}

	h.svc.logbookMu.Lock()
	cached := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if cached == nil || cached.index == nil {
		t.Fatal("expected populated logbookCache after unlocked SearchLogbook/GetLogbookOverview")
	}
	prevIdx := cached.index

	// Second call reuses the exact cached *logbook.Index instance.
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Billing_Alpha"}); err != nil {
		t.Fatalf("second SearchLogbook: %v", err)
	}
	h.svc.logbookMu.Lock()
	cachedAfterSecond := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if cachedAfterSecond == nil || cachedAfterSecond.index != prevIdx {
		t.Fatalf("expected second SearchLogbook to reuse cached index")
	}

	// LockVault must wipe logbookCache and close the previous Index immediately.
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}

	h.svc.logbookMu.Lock()
	afterLock := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if afterLock != nil {
		t.Fatalf("expected logbookCache == nil after LockVault, got %+v", afterLock)
	}
	if _, err := prevIdx.Search(ctx, logbook.SearchRequest{Query: "Facturacion"}); err == nil {
		t.Fatal("expected previous logbook Index to be closed after LockVault")
	}
	if ovClosed := prevIdx.Overview("", ""); len(ovClosed.Databases) != 0 {
		t.Fatalf("expected closed logbook Index overview to be empty, got %+v", ovClosed)
	}

	// Both RPCs must fail closed with ErrVaultLocked while vault is locked.
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Facturacion"}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked from SearchLogbook while locked, got %v", err)
	}
	if _, err := h.svc.GetLogbookOverview(srv.ID, dbID); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked from GetLogbookOverview while locked, got %v", err)
	}

	// UnlockVault restores access and builds a fresh index cleanly.
	if err := h.svc.UnlockVault(passphrase); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}
	res2, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Facturacion"})
	if err != nil {
		t.Fatalf("SearchLogbook after UnlockVault: %v", err)
	}
	if res2.Total != 1 {
		t.Fatalf("expected 1 hit after UnlockVault, got %+v", res2)
	}
	h.svc.logbookMu.Lock()
	rebuilt := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if rebuilt == nil || rebuilt.index == nil || rebuilt.index == prevIdx {
		t.Fatalf("expected fresh logbookCache index after UnlockVault")
	}

	// Shutdown must also clear and close the cached index.
	rebuiltIdx := rebuilt.index
	h.svc.Shutdown(ctx)
	h.svc.logbookMu.Lock()
	afterShutdown := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if afterShutdown != nil {
		t.Fatalf("expected logbookCache == nil after Shutdown, got %+v", afterShutdown)
	}
	if _, err := rebuiltIdx.Search(ctx, logbook.SearchRequest{Query: "Facturacion"}); err == nil {
		t.Fatal("expected cached index closed after Shutdown")
	}
}

func TestLogbookCacheInvalidatesAcrossAllMutationsAndWorkspaceSwitch(t *testing.T) {
	ctx := context.Background()
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "ScannedDB", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"ScannedDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-scanned-orders", SchemaName: "dbo", Name: "ScannedOrdersToken", ObjectType: "TABLE"},
				},
			},
		},
	}

	h := newTestHarness(t, fake)
	defer h.svc.Shutdown(ctx)

	srv, dbID, objID, objKey := seedLogbookTestCatalog(t, h, "Mutate")
	dbName := "Billing_Mutate"

	// Warm cache.
	warm, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Facturacion"})
	if err != nil || warm.Total != 1 {
		t.Fatalf("warm SearchLogbook failed: total=%d err=%v", warm.Total, err)
	}

	// 1. UpsertAnnotation
	ann, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "column",
		TargetKey:  storage.AnnotationKeyColumn(srv.ID, dbName, "dbo", "Invoices_Mutate", "GrossAmount"),
		Notes:      "UniqueColumnNoteToken99",
		Source:     "human",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "UniqueColumnNoteToken99"}); err != nil || r.Total != 1 {
		t.Fatalf("expected UpsertAnnotation reflected in SearchLogbook, got total=%d err=%v", r.Total, err)
	}

	// 2. DeleteAnnotation
	if err := h.svc.DeleteAnnotation(ann.ID); err != nil {
		t.Fatalf("DeleteAnnotation: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "UniqueColumnNoteToken99"}); err != nil || r.Total != 0 {
		t.Fatalf("expected DeleteAnnotation reflected in SearchLogbook, got total=%d err=%v", r.Total, err)
	}

	// 3. ImportAnnotationDraftsJSON (via saveAnnotationDrafts)
	colKey := storage.AnnotationKeyColumn(srv.ID, dbName, "dbo", "Invoices_Mutate", "GrossAmount")
	if _, err := h.svc.ImportAnnotationDraftsJSON(fmt.Sprintf(
		`[{"target_kind":"column","target_key":%q,"notes":"DraftTokenXYZ42"}]`,
		colKey,
	)); err != nil {
		t.Fatalf("ImportAnnotationDraftsJSON: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "DraftTokenXYZ42", DocStatus: "ai_draft"}); err != nil || r.Total != 1 {
		t.Fatalf("expected AI draft reflected in SearchLogbook, got total=%d err=%v", r.Total, err)
	}

	// 4. UpsertCatalogDependency & DeleteCatalogDependency
	dep, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "object",
		SourceKey:  objKey,
		TargetKind: "external",
		TargetKey:  "SapErpSync",
		Notes:      "DepNoteToken77",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogDependency: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "DepNoteToken77"}); err != nil || r.Total != 1 {
		t.Fatalf("expected UpsertCatalogDependency reflected, got total=%d err=%v", r.Total, err)
	}
	if err := h.svc.DeleteCatalogDependency(dep.ID); err != nil {
		t.Fatalf("DeleteCatalogDependency: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "DepNoteToken77"}); err != nil || r.Total != 0 {
		t.Fatalf("expected DeleteCatalogDependency reflected, got total=%d err=%v", r.Total, err)
	}

	// 5. UpsertCatalogBookmark & DeleteCatalogBookmark
	if _, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "object",
		TargetID:   objID,
		ServerID:   srv.ID,
		DatabaseID: dbID,
		Label:      "Invoices_Mutate",
		Tags:       []string{"marker:critical", "BookmarkTagToken88"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "BookmarkTagToken88", Marker: "critical"}); err != nil || r.Total != 1 {
		t.Fatalf("expected UpsertCatalogBookmark reflected, got total=%d err=%v", r.Total, err)
	}
	if err := h.svc.DeleteCatalogBookmark("object", objID); err != nil {
		t.Fatalf("DeleteCatalogBookmark: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "BookmarkTagToken88"}); err != nil || r.Total != 0 {
		t.Fatalf("expected DeleteCatalogBookmark reflected, got total=%d err=%v", r.Total, err)
	}

	// 6. SaveSavedQuery, DeleteSavedQuery & ImportSavedQueriesJSON
	sq, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID:     srv.ID,
		DatabaseID:   dbID,
		DatabaseName: dbName,
		Title:        "SavedQueryToken55",
		SQLText:      "SELECT 1 AS ok",
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "SavedQueryToken55", Kinds: []string{"saved_query"}}); err != nil || r.Total != 1 {
		t.Fatalf("expected SaveSavedQuery reflected, got total=%d err=%v", r.Total, err)
	}
	if err := h.svc.DeleteSavedQuery(sq.ID); err != nil {
		t.Fatalf("DeleteSavedQuery: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "SavedQueryToken55", Kinds: []string{"saved_query"}}); err != nil || r.Total != 0 {
		t.Fatalf("expected DeleteSavedQuery reflected, got total=%d err=%v", r.Total, err)
	}
	if _, err := h.svc.ImportSavedQueriesJSON(fmt.Sprintf(
		`[{"server_id":%q,"database_id":%q,"title":"ImportedQueryToken66","sql_text":"SELECT 2 AS ok"}]`,
		srv.ID, dbID,
	), srv.ID); err != nil {
		t.Fatalf("ImportSavedQueriesJSON: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "ImportedQueryToken66", Kinds: []string{"saved_query"}}); err != nil || r.Total != 1 {
		t.Fatalf("expected ImportSavedQueriesJSON reflected, got total=%d err=%v", r.Total, err)
	}

	// 7. SaveServer (create & update) & DeleteServer
	extraSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "ExtraServerToken11",
		Engine:   storage.EngineMSSQL,
		Host:     "10.50.0.99",
		Port:     1433,
		AuthMode: storage.AuthSQL,
		Username: "ro",
		Password: "pw",
		TLSMode:  storage.TLSTrue,
	})
	if err != nil {
		t.Fatalf("SaveServer create extra: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "ExtraServerToken11", Kinds: []string{"server"}}); err != nil || r.Total != 1 {
		t.Fatalf("expected SaveServer create reflected, got total=%d err=%v", r.Total, err)
	}
	if _, err := h.svc.SaveServer(SaveServerRequest{
		ID:       extraSrv.ID,
		Name:     "RenamedServerToken22",
		Engine:   storage.EngineMSSQL,
		Host:     "10.50.0.99",
		Port:     1433,
		AuthMode: storage.AuthSQL,
		Username: "ro",
		TLSMode:  storage.TLSTrue,
	}); err != nil {
		t.Fatalf("SaveServer rename extra: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "RenamedServerToken22", Kinds: []string{"server"}}); err != nil || r.Total != 1 {
		t.Fatalf("expected SaveServer update reflected, got total=%d err=%v", r.Total, err)
	}

	// 8. Scan finishRun invalidation
	if _, err := h.svc.StartScan(extraSrv.ID, "pw"); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected scan completed, got %+v", done)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "ScannedOrdersToken"}); err != nil || r.Total != 1 {
		t.Fatalf("expected scan finishRun to invalidate cache and expose ScannedOrdersToken, got total=%d err=%v", r.Total, err)
	}

	if err := h.svc.DeleteServer(extraSrv.ID); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "RenamedServerToken22"}); err != nil || r.Total != 0 {
		t.Fatalf("expected DeleteServer reflected, got total=%d err=%v", r.Total, err)
	}

	// 9. Team bundle export -> merge & separate_workspace + SwitchWorkspace + DeleteWorkspace
	hTeam := newTestHarness(t)
	defer hTeam.svc.Shutdown(ctx)
	teamSrv, _, _, _ := seedLogbookTestCatalog(t, hTeam, "TeamOnly")
	teamPkg := filepath.Join(hTeam.dir, "team.tejonmap")
	if _, err := hTeam.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy: "teammate",
		Passphrase: "team-bundle-pass-99",
	}, teamPkg); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}

	// Warm cache on default workspace right before separate_workspace import.
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Facturacion"}); err != nil {
		t.Fatalf("warm before separate_workspace: %v", err)
	}

	sepPrev, err := h.svc.previewTeamBundleFromPath(teamPkg, PreviewBundleRequest{Passphrase: "team-bundle-pass-99"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath separate: %v", err)
	}
	sepRes, err := h.svc.importTeamBundleFromPath(teamPkg, ImportTeamBundleRequest{
		Passphrase:     "team-bundle-pass-99",
		ExpectedSHA256: sepPrev.ContentSHA256,
		ImportMode:     "separate_workspace",
		WorkspaceName:  "TeamWS",
	})
	if err != nil || sepRes.Workspace == nil {
		t.Fatalf("importTeamBundleFromPath separate_workspace: %+v err=%v", sepRes, err)
	}
	wsID := sepRes.Workspace.ID

	// Active workspace is now TeamWS: sees TeamOnly, NOT Mutate.
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "TeamOnly"}); err != nil || r.Total == 0 {
		t.Fatalf("expected TeamOnly in isolated workspace, got total=%d err=%v", r.Total, err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Invoices_Mutate"}); err != nil || r.Total != 0 {
		t.Fatalf("did not expect default workspace data in TeamWS, got total=%d err=%v", r.Total, err)
	}
	h.svc.logbookMu.Lock()
	wsCached := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if wsCached == nil || wsCached.workspaceID != wsID {
		t.Fatalf("expected cache workspaceID=%q, got %+v", wsID, wsCached)
	}

	// SwitchWorkspace back to default: must isolate back to default catalog.
	if _, err := h.svc.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatalf("SwitchWorkspace default: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "TeamOnly"}); err != nil || r.Total != 0 {
		t.Fatalf("did not expect TeamOnly after switching back to default, got total=%d err=%v", r.Total, err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Invoices_Mutate"}); err != nil || r.Total == 0 {
		t.Fatalf("expected default catalog after switching back, got total=%d err=%v", r.Total, err)
	}

	// Switch back to TeamWS, then DeleteWorkspace(wsID) -> clears cache and switches to default.
	if _, err := h.svc.SwitchWorkspace(wsID); err != nil {
		t.Fatalf("SwitchWorkspace TeamWS: %v", err)
	}
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "TeamOnly"}); err != nil {
		t.Fatalf("warm TeamWS before delete: %v", err)
	}
	if err := h.svc.DeleteWorkspace(wsID); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	h.svc.logbookMu.Lock()
	afterDelWS := h.svc.logbookCache
	h.svc.logbookMu.Unlock()
	if afterDelWS != nil {
		t.Fatalf("expected logbookCache == nil right after DeleteWorkspace, got %+v", afterDelWS)
	}

	// Merge bundle into default workspace -> invalidateLogbookCache exposes merged team server.
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Invoices_Mutate"}); err != nil {
		t.Fatalf("warm default before merge: %v", err)
	}
	mergePrev, err := h.svc.previewTeamBundleFromPath(teamPkg, PreviewBundleRequest{Passphrase: "team-bundle-pass-99"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath merge: %v", err)
	}
	if _, err := h.svc.importTeamBundleFromPath(teamPkg, ImportTeamBundleRequest{
		Passphrase:     "team-bundle-pass-99",
		ExpectedSHA256: mergePrev.ContentSHA256,
		ImportMode:     "merge",
		Policy:         "keep_newer",
	}); err != nil {
		t.Fatalf("importTeamBundleFromPath merge: %v", err)
	}
	if r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "TeamOnly"}); err != nil || r.Total == 0 {
		t.Fatalf("expected merged TeamOnly (%s) searchable immediately, got total=%d err=%v", teamSrv.ID, r.Total, err)
	}
}

func TestLogbookInFlightBuildRaceDoesNotRepopulateAfterLock(t *testing.T) {
	ctx := context.Background()

	t.Run("LockVault during in-flight dataset build", func(t *testing.T) {
		h := newTestHarness(t)
		defer h.svc.Shutdown(ctx)

		if err := h.svc.SetMasterPassphrase("race-pass-123"); err != nil {
			t.Fatalf("SetMasterPassphrase: %v", err)
		}
		seedLogbookTestCatalog(t, h, "RaceLock")

		started := make(chan struct{})
		proceed := make(chan struct{})
		h.svc.logbookMu.Lock()
		h.svc.logbookDatasetLoader = func(loadCtx context.Context) (logbook.Dataset, error) {
			ds, err := h.svc.buildLogbookDataset(loadCtx)
			close(started)
			<-proceed
			return ds, err
		}
		h.svc.logbookMu.Unlock()

		type buildOutcome struct {
			idx *logbook.Index
			err error
		}
		doneCh := make(chan buildOutcome, 1)
		go func() {
			idx, err := h.svc.ensureLogbookIndex(ctx)
			doneCh <- buildOutcome{idx: idx, err: err}
		}()

		<-started
		if err := h.svc.LockVault(); err != nil {
			t.Fatalf("LockVault while build in flight: %v", err)
		}
		close(proceed)

		out := <-doneCh
		if !errors.Is(out.err, secrets.ErrVaultLocked) {
			t.Fatalf("expected ErrVaultLocked when LockVault raced in-flight build, got idx=%v err=%v", out.idx, out.err)
		}
		if out.idx != nil {
			t.Fatalf("expected nil index when LockVault raced in-flight build")
		}
		h.svc.logbookMu.Lock()
		cached := h.svc.logbookCache
		h.svc.logbookMu.Unlock()
		if cached != nil {
			t.Fatalf("expected logbookCache == nil after LockVault race, got %+v", cached)
		}
	})

	t.Run("SwitchWorkspace during in-flight dataset build", func(t *testing.T) {
		h := newTestHarness(t)
		defer h.svc.Shutdown(ctx)
		seedLogbookTestCatalog(t, h, "DefaultWS")

		// Create a second isolated workspace via bundle import, then return to default.
		hOther := newTestHarness(t)
		defer hOther.svc.Shutdown(ctx)
		seedLogbookTestCatalog(t, hOther, "OtherWS")
		pkgPath := filepath.Join(hOther.dir, "other-ws.tejonmap")
		if _, err := hOther.svc.exportTeamBundleToPath(ExportBundleRequest{
			ExportedBy: "other",
			Passphrase: "other-ws-pass-99",
		}, pkgPath); err != nil {
			t.Fatalf("exportTeamBundleToPath: %v", err)
		}
		prev, err := h.svc.previewTeamBundleFromPath(pkgPath, PreviewBundleRequest{Passphrase: "other-ws-pass-99"})
		if err != nil {
			t.Fatalf("previewTeamBundleFromPath: %v", err)
		}
		sep, err := h.svc.importTeamBundleFromPath(pkgPath, ImportTeamBundleRequest{
			Passphrase:     "other-ws-pass-99",
			ExpectedSHA256: prev.ContentSHA256,
			ImportMode:     "separate_workspace",
			WorkspaceName:  "OtherWS",
		})
		if err != nil || sep.Workspace == nil {
			t.Fatalf("importTeamBundleFromPath separate_workspace: %v", err)
		}
		otherWSID := sep.Workspace.ID

		if _, err := h.svc.SwitchWorkspace(DefaultWorkspaceID); err != nil {
			t.Fatalf("SwitchWorkspace default: %v", err)
		}

		started := make(chan struct{})
		proceed := make(chan struct{})
		h.svc.logbookMu.Lock()
		h.svc.logbookDatasetLoader = func(loadCtx context.Context) (logbook.Dataset, error) {
			ds, err := h.svc.buildLogbookDataset(loadCtx)
			close(started)
			<-proceed
			return ds, err
		}
		h.svc.logbookMu.Unlock()

		type buildOutcome struct {
			idx *logbook.Index
			err error
		}
		doneCh := make(chan buildOutcome, 1)
		go func() {
			idx, err := h.svc.ensureLogbookIndex(ctx)
			doneCh <- buildOutcome{idx: idx, err: err}
		}()

		<-started
		if _, err := h.svc.SwitchWorkspace(otherWSID); err != nil {
			t.Fatalf("SwitchWorkspace while build in flight: %v", err)
		}
		close(proceed)

		out := <-doneCh
		if out.err == nil || out.idx != nil {
			t.Fatalf("expected in-flight build to abort when SwitchWorkspace raced, got idx=%v err=%v", out.idx, out.err)
		}
		h.svc.logbookMu.Lock()
		cached := h.svc.logbookCache
		h.svc.logbookMu.Unlock()
		if cached != nil {
			t.Fatalf("expected logbookCache == nil after SwitchWorkspace race (no stale default index cached), got %+v", cached)
		}

		// Clear hook and verify subsequent SearchLogbook builds cleanly for otherWSID only.
		h.svc.logbookMu.Lock()
		h.svc.logbookDatasetLoader = nil
		h.svc.logbookMu.Unlock()

		resOther, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "OtherWS"})
		if err != nil || resOther.Total == 0 {
			t.Fatalf("expected OtherWS results after switch, got total=%d err=%v", resOther.Total, err)
		}
		resDefault, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "DefaultWS"})
		if err != nil || resDefault.Total != 0 {
			t.Fatalf("did not expect DefaultWS results in OtherWS, got total=%d err=%v", resDefault.Total, err)
		}
	})

	t.Run("Concurrent cold builds converge on single cached winner", func(t *testing.T) {
		h := newTestHarness(t)
		defer h.svc.Shutdown(ctx)
		seedLogbookTestCatalog(t, h, "Concurrent")

		bothStarted := make(chan struct{}, 2)
		release := make(chan struct{})
		h.svc.logbookMu.Lock()
		h.svc.logbookDatasetLoader = func(loadCtx context.Context) (logbook.Dataset, error) {
			ds, err := h.svc.buildLogbookDataset(loadCtx)
			bothStarted <- struct{}{}
			<-release
			return ds, err
		}
		h.svc.logbookMu.Unlock()

		type outcome struct {
			res logbook.SearchResult
			err error
		}
		results := make(chan outcome, 2)
		for range 2 {
			go func() {
				r, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Invoices_Concurrent", Kinds: []string{"object"}})
				results <- outcome{res: r, err: err}
			}()
		}

		<-bothStarted
		<-bothStarted
		close(release)

		for range 2 {
			out := <-results
			if out.err != nil || out.res.Total != 1 {
				t.Fatalf("expected concurrent cold SearchLogbook to succeed with 1 hit, got total=%d err=%v", out.res.Total, out.err)
			}
		}
		h.svc.logbookMu.Lock()
		cached := h.svc.logbookCache
		h.svc.logbookMu.Unlock()
		if cached == nil || cached.index == nil {
			t.Fatal("expected single valid cached index after concurrent cold builds")
		}
	})

	t.Run("Unlocked cold build retries cleanly when invalidated mid-build", func(t *testing.T) {
		h := newTestHarness(t)
		defer h.svc.Shutdown(ctx)
		srv, _, _, objKey := seedLogbookTestCatalog(t, h, "Retry")

		var calls atomic.Int32
		h.svc.logbookMu.Lock()
		h.svc.logbookDatasetLoader = func(loadCtx context.Context) (logbook.Dataset, error) {
			ds, err := h.svc.buildLogbookDataset(loadCtx)
			if err != nil {
				return ds, err
			}
			if calls.Add(1) == 1 {
				// Simulate a concurrent unlocked annotation save invalidating the epoch while cold build is in flight.
				if _, upErr := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
					TargetKind: "object",
					TargetKey:  objKey,
					Notes:      "UpdatedDuringColdBuildToken",
					Source:     "human",
				}); upErr != nil {
					return logbook.Dataset{}, upErr
				}
			}
			return ds, nil
		}
		h.svc.logbookMu.Unlock()

		res, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "UpdatedDuringColdBuildToken"})
		if err != nil {
			t.Fatalf("expected SearchLogbook to retry and succeed after unlocked mid-build invalidation, got err=%v", err)
		}
		if res.Total != 1 || len(res.Items) != 1 || res.Items[0].ServerID != srv.ID {
			t.Fatalf("expected refreshed hit after retry, got %+v", res)
		}
		if calls.Load() < 2 {
			t.Fatalf("expected at least 2 loader calls on retry, got %d", calls.Load())
		}
	})
}

func TestLogbookConcurrentReadersAndInvalidationsNoClosedErrors(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	srv, dbID, _, objKey := seedLogbookTestCatalog(t, h, "Stress")

	// Warm initial index so readers and writers exercise both cache-hit WaitGroup draining and cold rebuild retries.
	if _, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Billing_Stress"}); err != nil {
		t.Fatalf("initial SearchLogbook: %v", err)
	}

	const (
		numReaders       = 4
		readerIterations = 20
	)

	var (
		errMu sync.Mutex
		errs  []string
	)
	recordErr := func(msg string) {
		errMu.Lock()
		errs = append(errs, msg)
		errMu.Unlock()
	}

	stopWriters := make(chan struct{})
	var writerWG sync.WaitGroup

	// Writer 1: continuously updates annotations (mutating SQLite + invalidating cache).
	writerWG.Add(1)
	go func() {
		defer writerWG.Done()
		for i := 0; ; i++ {
			select {
			case <-stopWriters:
				return
			default:
			}
			if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
				TargetKind: "object",
				TargetKey:  objKey,
				Notes:      fmt.Sprintf("Facturacion consolidada Stress rev %d", i),
				Source:     "human",
			}); err != nil {
				recordErr(fmt.Sprintf("UpsertAnnotation[%d]: %v", i, err))
				return
			}
			time.Sleep(35 * time.Millisecond)
		}
	}()

	// Writer 2: triggers periodic cache invalidations alongside readers.
	writerWG.Add(1)
	go func() {
		defer writerWG.Done()
		for {
			select {
			case <-stopWriters:
				return
			default:
			}
			h.svc.invalidateLogbookCache()
			time.Sleep(45 * time.Millisecond)
		}
	}()

	var readerWG sync.WaitGroup
	for r := 0; r < numReaders; r++ {
		readerWG.Add(1)
		go func(readerID int) {
			defer readerWG.Done()
			for i := 0; i < readerIterations; i++ {
				res, err := h.svc.SearchLogbook(logbook.SearchRequest{Query: "Billing_Stress"})
				if err != nil {
					recordErr(fmt.Sprintf("reader[%d] iter[%d] SearchLogbook err: %v", readerID, i, err))
					return
				}
				if res.Total < 1 {
					recordErr(fmt.Sprintf("reader[%d] iter[%d] SearchLogbook returned 0 hits: %+v", readerID, i, res))
					return
				}

				ov, err := h.svc.GetLogbookOverview(srv.ID, dbID)
				if err != nil {
					recordErr(fmt.Sprintf("reader[%d] iter[%d] GetLogbookOverview err: %v", readerID, i, err))
					return
				}
				if len(ov.Databases) != 1 || ov.ActiveDatabase == nil || ov.ActiveDatabase.DatabaseID != dbID {
					recordErr(fmt.Sprintf("reader[%d] iter[%d] GetLogbookOverview returned empty/unexpected overview: %+v", readerID, i, ov))
					return
				}
			}
		}(r)
	}

	readerWG.Wait()
	close(stopWriters)
	writerWG.Wait()

	if len(errs) > 0 {
		t.Fatalf("concurrent reader/invalidator errors:\n%s", strings.Join(errs, "\n"))
	}
}

func TestLogbookInvalidateWaitsForPinnedReaderBeforeClosingIndex(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	seedLogbookTestCatalog(t, h, "Pinned")

	entry, err := h.svc.acquireLogbookIndex(ctx)
	if err != nil {
		t.Fatalf("acquireLogbookIndex: %v", err)
	}
	pinnedIdx := entry.index

	invalidated := make(chan struct{})
	go func() {
		h.svc.invalidateLogbookCache()
		close(invalidated)
	}()

	// Give the invalidator time to enter old.wg.Wait(); it must not close pinnedIdx while pinned.
	select {
	case <-invalidated:
		t.Fatal("expected invalidateLogbookCache to wait while reader holds entry.wg")
	case <-time.After(30 * time.Millisecond):
	}

	res, err := pinnedIdx.Search(ctx, logbook.SearchRequest{Query: "Billing_Pinned"})
	if err != nil || res.Total != 1 {
		t.Fatalf("expected pinned index to stay open while WaitGroup is held, got total=%d err=%v", res.Total, err)
	}

	entry.release()
	select {
	case <-invalidated:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for invalidateLogbookCache after entry.wg.Done()")
	}

	if _, err := pinnedIdx.Search(ctx, logbook.SearchRequest{Query: "Billing_Pinned"}); err == nil {
		t.Fatal("expected pinnedIdx to be closed once invalidateLogbookCache finished")
	}
}
