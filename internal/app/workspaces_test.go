package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tejonmap/internal/ai"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestIsolatedWorkspacesOptionCAndSmartMerge(t *testing.T) {
	ctx := context.Background()

	// Source instance builds a complete catalog with bookmarks, annotations, and saved queries.
	hSrc := newTestHarness(t)
	defer hSrc.svc.Shutdown(ctx)
	srcSrv, err := hSrc.svc.SaveServer(SaveServerRequest{
		Name:         "Core-SQL-B",
		Engine:       storage.EngineMSSQL,
		Host:         "10.77.88.99",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "ro_user_b",
		Password:     "RemoteSecret!99",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("src SaveServer: %v", err)
	}
	if err := hSrc.store.ReplaceServerMeta(ctx, srcSrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-src-erp", ServerID: srcSrv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("src ReplaceServerMeta: %v", err)
	}
	if err := hSrc.store.ReplaceDatabaseSnapshot(ctx, "db-src-erp", storage.DatabaseSnapshot{
		ServerID: srcSrv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-src-inv", DatabaseID: "db-src-erp", SchemaName: "dbo", Name: "Invoices", ObjectType: "TABLE"},
		},
	}); err != nil {
		t.Fatalf("src ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := hSrc.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject(srcSrv.ID, "CoreERP", "dbo", "Invoices"),
		Notes:      "Nota de Ana: facturas mensuales",
		Source:     "human",
	}); err != nil {
		t.Fatalf("src UpsertAnnotation: %v", err)
	}
	if _, err := hSrc.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind: "object",
		TargetID:   "obj-src-inv",
		ServerID:   srcSrv.ID,
		DatabaseID: "db-src-erp",
		Label:      "Invoices",
		Tags:       []string{"critico"},
		IsFavorite: true,
	}); err != nil {
		t.Fatalf("src UpsertCatalogBookmark: %v", err)
	}
	if _, err := hSrc.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID:     srcSrv.ID,
		DatabaseID:   "db-src-erp",
		DatabaseName: "CoreERP",
		Title:        "Top Facturas",
		SQLText:      "SELECT TOP 10 InvoiceID FROM dbo.Invoices",
	}); err != nil {
		t.Fatalf("src SaveSavedQuery: %v", err)
	}

	pkgPath := filepath.Join(hSrc.dir, "ana-erp.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy: "ana",
		Passphrase: "ana-strong-password",
	}, pkgPath); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}

	// Destination instance already has its own local catalog on the same SQL host (different UUID!) + global AI config.
	hDst := newTestHarness(t)
	defer hDst.svc.Shutdown(ctx)
	if _, err := hDst.svc.SetLocale("es"); err != nil {
		t.Fatalf("SetLocale: %v", err)
	}
	if err := hDst.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://api.example.invalid/v1",
		Model:      "gpt-4o-mini",
	}, "sk-global-key"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}
	localSrv, err := hDst.svc.SaveServer(SaveServerRequest{
		Name:         "Mi Core-SQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.77.88.99",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "local_ro",
		Password:     "LocalSecret!11",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("dst SaveServer: %v", err)
	}
	if err := hDst.store.ReplaceServerMeta(ctx, localSrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-local-erp", ServerID: localSrv.ID, Name: "CoreERP", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("dst ReplaceServerMeta: %v", err)
	}
	if err := hDst.store.ReplaceDatabaseSnapshot(ctx, "db-local-erp", storage.DatabaseSnapshot{
		ServerID: localSrv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-local-inv", DatabaseID: "db-local-erp", SchemaName: "dbo", Name: "Invoices", ObjectType: "TABLE"},
		},
	}); err != nil {
		t.Fatalf("dst ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := hDst.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject(localSrv.ID, "CoreERP", "dbo", "Invoices"),
		Notes:      "Mi nota local: no modificar importes",
		Source:     "human",
	}); err != nil {
		t.Fatalf("dst UpsertAnnotation: %v", err)
	}

	// 1. Import into a SEPARATE isolated workspace first; verify default workspace is untouched.
	prev, err := hDst.svc.previewTeamBundleFromPath(pkgPath, PreviewBundleRequest{Passphrase: "ana-strong-password"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	if len(prev.ServerMatches) != 1 || prev.ServerMatches[0].SuggestedLocalServerID != localSrv.ID {
		t.Fatalf("expected smart match to localSrv %s, got %+v", localSrv.ID, prev.ServerMatches)
	}
	if prev.AnnotationCollisions != 1 {
		t.Fatalf("expected 1 annotation collision, got %d", prev.AnnotationCollisions)
	}

	sepRes, err := hDst.svc.importTeamBundleFromPath(pkgPath, ImportTeamBundleRequest{
		Passphrase:     "ana-strong-password",
		ExpectedSHA256: prev.ContentSHA256,
		ImportMode:     "separate_workspace",
		WorkspaceName:  "Paquete de Ana",
	})
	if err != nil {
		t.Fatalf("importTeamBundleFromPath separate_workspace: %v", err)
	}
	if !sepRes.SwitchedWorkspace || sepRes.Workspace == nil || sepRes.Workspace.Name != "Paquete de Ana" {
		t.Fatalf("unexpected separate workspace result: %+v", sepRes)
	}

	wsList, err := hDst.svc.ListWorkspaces()
	if err != nil || len(wsList) != 2 {
		t.Fatalf("expected 2 workspaces (default + imported), got %+v err=%v", wsList, err)
	}
	statusWS, err := hDst.svc.GetAppStatus()
	if err != nil || statusWS.ActiveWorkspaceID != sepRes.Workspace.ID || statusWS.ActiveWorkspaceName != "Paquete de Ana" {
		t.Fatalf("unexpected AppStatus in imported workspace: %+v err=%v", statusWS, err)
	}

	// Global AI config must still be readable in the imported workspace!
	aiCfgWS, err := hDst.svc.GetAIConfig()
	if err != nil || !aiCfgWS.Enabled || !aiCfgWS.HasAPIKey {
		t.Fatalf("expected global AI config preserved across workspace switch, got %+v err=%v", aiCfgWS, err)
	}

	// Imported workspace has Ana's server with stripped saved password (isolated keyring!).
	wsSrvs, err := hDst.svc.ListServers()
	if err != nil || len(wsSrvs) != 1 || wsSrvs[0].ID != srcSrv.ID || wsSrvs[0].HasSavedPassword {
		t.Fatalf("expected isolated server without default keyring password, got %+v err=%v", wsSrvs, err)
	}
	// If user saves a password for that same server ID inside imported workspace, default workspace's password is untouched.
	wsSrvs[0].SavePassword = true
	if _, err := hDst.svc.SaveServer(SaveServerRequest{
		ID:           srcSrv.ID,
		Name:         wsSrvs[0].Name,
		Engine:       wsSrvs[0].Engine,
		Host:         wsSrvs[0].Host,
		Port:         wsSrvs[0].Port,
		AuthMode:     wsSrvs[0].AuthMode,
		Username:     wsSrvs[0].Username,
		Password:     "WorkspaceOnly!55",
		TLSMode:      wsSrvs[0].TLSMode,
		SavePassword: true,
	}); err != nil {
		t.Fatalf("SaveServer in imported workspace: %v", err)
	}

	// Switch back to default workspace; original local catalog and annotation must be completely untouched.
	if _, err := hDst.svc.SwitchWorkspace(DefaultWorkspaceID); err != nil {
		t.Fatalf("SwitchWorkspace default: %v", err)
	}
	defAnns, err := hDst.svc.ListAnnotations("object", storage.AnnotationKeyObject(localSrv.ID, "CoreERP", "dbo", "Invoices"))
	if err != nil || len(defAnns) != 1 || defAnns[0].Notes != "Mi nota local: no modificar importes" {
		t.Fatalf("default workspace annotation was modified unexpectedly: %+v err=%v", defAnns, err)
	}
	if gotDefPW, err := hDst.vault.GetServerPassword(hDst.svc.serverPasswordKey(localSrv.ID)); err != nil || gotDefPW != "LocalSecret!11" {
		t.Fatalf("default workspace password changed: %q err=%v", gotDefPW, err)
	}

	// Rename & delete isolated workspace cleanly.
	renamed, err := hDst.svc.RenameWorkspace(sepRes.Workspace.ID, "Auditoría Q4 Ana")
	if err != nil || renamed.Name != "Auditoría Q4 Ana" {
		t.Fatalf("RenameWorkspace failed: %+v err=%v", renamed, err)
	}
	if _, err := hDst.svc.SwitchWorkspace(sepRes.Workspace.ID); err != nil {
		t.Fatalf("SwitchWorkspace back to imported: %v", err)
	}
	if err := hDst.svc.DeleteWorkspace(sepRes.Workspace.ID); err != nil {
		t.Fatalf("DeleteWorkspace failed: %v", err)
	}
	if hDst.svc.activeWorkspaceID() != DefaultWorkspaceID {
		t.Fatalf("expected active workspace reset to default after deleting active workspace, got %q", hDst.svc.activeWorkspaceID())
	}
	wsDBPath := filepath.Join(hDst.vault.AppDir(), "workspaces", sepRes.Workspace.ID+".db")
	if _, statErr := os.Stat(wsDBPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected deleted workspace DB file removed: %v", statErr)
	}

	// 2. Now smart-merge into default workspace mapping srcSrv -> localSrv and combining annotations.
	mergePrev, err := hDst.svc.previewTeamBundleFromPath(pkgPath, PreviewBundleRequest{
		Passphrase:         "ana-strong-password",
		AnnotationStrategy: "combine",
	})
	if err != nil {
		t.Fatalf("preview for merge: %v", err)
	}
	mergeRes, err := hDst.svc.importTeamBundleFromPath(pkgPath, ImportTeamBundleRequest{
		Passphrase:         "ana-strong-password",
		ExpectedSHA256:     mergePrev.ContentSHA256,
		ImportMode:         "merge",
		Policy:             "keep_newer",
		AnnotationStrategy: "combine",
		ServerMapping:      map[string]string{srcSrv.ID: localSrv.ID},
	})
	if err != nil || mergeRes.SwitchedWorkspace {
		t.Fatalf("smart merge failed: %+v err=%v", mergeRes, err)
	}

	mergedSrvs, err := hDst.svc.ListServers()
	if err != nil || len(mergedSrvs) != 1 || mergedSrvs[0].ID != localSrv.ID {
		t.Fatalf("expected zero duplicate servers after smart merge, got %+v err=%v", mergedSrvs, err)
	}
	mergedAnns, err := hDst.svc.ListAnnotations("object", storage.AnnotationKeyObject(localSrv.ID, "CoreERP", "dbo", "Invoices"))
	if err != nil || len(mergedAnns) != 1 ||
		!strings.Contains(mergedAnns[0].Notes, "Mi nota local") ||
		!strings.Contains(mergedAnns[0].Notes, "Nota de Ana") {
		t.Fatalf("expected combined annotation after smart merge, got %+v err=%v", mergedAnns, err)
	}
	mergedBMs, err := hDst.svc.ListCatalogBookmarks("", "", "", false, "")
	if err != nil || len(mergedBMs) != 1 || mergedBMs[0].TargetID != "obj-local-inv" || !mergedBMs[0].IsFavorite {
		t.Fatalf("expected remapped bookmark on obj-local-inv, got %+v err=%v", mergedBMs, err)
	}
	mergedSQs, err := hDst.svc.ListSavedQueries("", "", "", "", false, "")
	if err != nil || len(mergedSQs) != 1 || mergedSQs[0].ServerID != localSrv.ID || mergedSQs[0].DatabaseID != "db-local-erp" {
		t.Fatalf("expected remapped saved query, got %+v err=%v", mergedSQs, err)
	}

	// Verify deleting/renaming default workspace is rejected.
	if err := hDst.svc.DeleteWorkspace(DefaultWorkspaceID); err == nil {
		t.Fatal("expected DeleteWorkspace(default) to fail")
	}
	if _, err := hDst.svc.RenameWorkspace(DefaultWorkspaceID, "Nope"); err == nil {
		t.Fatal("expected RenameWorkspace(default) to fail")
	}
}

func TestWorkspaceSwitchBlockedDuringActiveScan(t *testing.T) {
	started := make(chan string, 1)
	fake := &fakeScanner{
		engine:        storage.EnginePostgres,
		serverAudit:   scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.8"},
		meta:          scanner.ServerMeta{Databases: []scanner.DatabaseInfo{{Name: "db1", State: "ONLINE", Accessible: true}}},
		startedDBScan: started,
		scanDelay:     5 * time.Second,
	}
	h := newTestHarness(t, fake)
	defer h.svc.Shutdown(context.Background())
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "PG-BUSY",
		Engine:   storage.EnginePostgres,
		Host:     "127.0.0.1",
		Port:     5432,
		AuthMode: storage.AuthPGPassword,
		Username: "ro",
		Password: "pw",
		TLSMode:  storage.TLSTrue,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	<-started
	if _, err := h.svc.SwitchWorkspace("ws-00000000-0000-0000-0000-000000000001"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "escaneos") {
		_ = h.svc.CancelScan(srv.ID)
		t.Fatalf("expected workspace switch to be blocked while scan active, got %v", err)
	}
	_ = h.svc.CancelScan(srv.ID)
}

func TestCleanupWorkspaceFilesRemovesPreMigrateBackupsA7(t *testing.T) {
	dir := t.TempDir()
	wsPath := filepath.Join(dir, "ws-test.db")
	files := []string{
		wsPath,
		wsPath + "-wal",
		wsPath + "-shm",
		wsPath + ".pre-migrate-20261216-100000.000.bak",
		wsPath + ".pre-migrate-20261216-100001.000.bak",
		wsPath + ".pre-migrate-20261216-100002.000.bak.tmp",
	}
	for _, f := range files {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", f, err)
		}
	}
	otherFile := filepath.Join(dir, "ws-other.db.pre-migrate-20261216-100000.000.bak")
	if err := os.WriteFile(otherFile, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write other: %v", err)
	}

	cleanupWorkspaceFiles(wsPath)

	for _, f := range files {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("A7: expected %s to be deleted by cleanupWorkspaceFiles, err=%v", f, err)
		}
	}
	if _, err := os.Stat(otherFile); err != nil {
		t.Fatalf("A7: unrelated workspace backup should not be deleted: %v", err)
	}
}
