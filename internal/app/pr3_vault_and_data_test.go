package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
	"tejonmap/internal/ai"
	"tejonmap/internal/bundle"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

type failingSetOrDeleteKeyring struct {
	*memKeyring
	setErr    error
	deleteErr error
}

func (f *failingSetOrDeleteKeyring) Set(service, user, secret string) error {
	if f.setErr != nil {
		return f.setErr
	}
	return f.memKeyring.Set(service, user, secret)
}

func (f *failingSetOrDeleteKeyring) Delete(service, user string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return f.memKeyring.Delete(service, user)
}

func TestServiceF16PassphraseCleanupMigrationAndSaveServerOrder(t *testing.T) {
	ctx := context.Background()

	// Case 1: SetMasterPassphrase still migrates credentials even when DEK cleanup returns pending cleanup.
	dir := t.TempDir()
	fkr := &failingSetOrDeleteKeyring{memKeyring: newMemKeyring()}
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), fkr, xorProtector{mask: 0x3C})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	store, err := storage.Open(filepath.Join(dir, "tejonmap.db"), vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := NewService(store, vault, nil)

	if err := store.UpsertServer(ctx, storage.ServerRecord{
		ID: "srv-live", Name: "Live", Engine: storage.EngineMSSQL, Host: "10.0.0.1", Port: 1433, AuthMode: storage.AuthSQL, SavePassword: true,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := fkr.Set("TejonMap", "server:srv-live", "live-pw"); err != nil {
		t.Fatalf("seed srv-live pw: %v", err)
	}
	if err := fkr.Set("TejonMap", "ai:openai", "sk-test-ai"); err != nil {
		t.Fatalf("seed ai key: %v", err)
	}
	// Seed a historical deleted server ID in security_audit_log with an orphaned keyring credential.
	if _, err := store.AppendSecurityAuditEvent(ctx, storage.SecurityAuditRecord{
		ID: "aud-1", EventType: "scan_completed", Severity: "info", ServerID: "srv-deleted", Summary: "old scan",
	}); err != nil {
		t.Fatalf("AppendSecurityAuditEvent: %v", err)
	}
	if err := fkr.Set("TejonMap", "server:srv-deleted", "orphan-pw"); err != nil {
		t.Fatalf("seed orphan pw: %v", err)
	}
	// Seed an unreadable secondary workspace DB to verify migration reports it instead of silently skipping.
	badWSID := "ws-11111111-1111-1111-1111-111111111111"
	wsPath, pErr := svc.workspaceDBPath(badWSID)
	if pErr != nil {
		t.Fatalf("workspaceDBPath: %v", pErr)
	}
	if err := os.MkdirAll(filepath.Dir(wsPath), 0o700); err != nil {
		t.Fatalf("MkdirAll ws: %v", err)
	}
	if err := os.WriteFile(wsPath, []byte("not-a-valid-sqlite-database"), 0o600); err != nil {
		t.Fatalf("write corrupt ws db: %v", err)
	}
	regRaw, _ := json.Marshal([]workspaceRegistryEntry{{ID: badWSID, Name: "Corrupt WS"}})
	if err := store.SetAppSetting(ctx, settingWorkspacesRegistry, string(regRaw)); err != nil {
		t.Fatalf("SetAppSetting workspaces: %v", err)
	}

	// First verify an unreadable secondary workspace DB aborts DEK rotation cleanly before enabling passphrase.
	fkr.deleteErr = errors.New("keyring busy")
	err = svc.SetMasterPassphrase("strong-pass-123")
	if err == nil {
		t.Fatal("expected error when secondary workspace DB cannot be opened")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "workspace") {
		t.Fatalf("expected error to report unreadable workspace, got %v", err)
	}
	if vault.IsPassphraseEnabled() {
		t.Fatal("expected passphrase to remain disabled when workspace preflight fails")
	}

	// Remove the corrupt workspace DB and verify pending keyring cleanup still enables passphrase
	// and migrates live, deleted (via audit history), and AI credentials into credentials.vault.enc.
	if err := os.Remove(wsPath); err != nil {
		t.Fatalf("remove corrupt ws db: %v", err)
	}
	err = svc.SetMasterPassphrase("strong-pass-123")
	if err == nil {
		t.Fatal("expected pending cleanup error from SetMasterPassphrase")
	}
	if !errors.Is(err, secrets.ErrPendingKeyringCleanup) {
		t.Fatalf("expected ErrPendingKeyringCleanup, got %v", err)
	}
	if !vault.IsPassphraseEnabled() {
		t.Fatal("expected passphrase enabled")
	}
	// Even with pending cleanup on DEK backup, credentials must already be encrypted inside credentials.vault.enc.
	fkr.deleteErr = nil
	_ = fkr.Delete("TejonMap", "server:srv-live")
	_ = fkr.Delete("TejonMap", "server:srv-deleted")
	_ = fkr.Delete("TejonMap", "ai:openai")
	if pw, gErr := vault.GetServerPassword("srv-live"); gErr != nil || pw != "live-pw" {
		t.Fatalf("expected srv-live migrated despite DEK cleanup error, got %q err=%v", pw, gErr)
	}
	if pw, gErr := vault.GetServerPassword("srv-deleted"); gErr != nil || pw != "orphan-pw" {
		t.Fatalf("expected orphaned srv-deleted migrated via audit history, got %q err=%v", pw, gErr)
	}
	if key, gErr := vault.GetAIAPIKey("openai"); gErr != nil || key != "sk-test-ai" {
		t.Fatalf("expected openai key migrated despite DEK cleanup error, got %q err=%v", key, gErr)
	}

	// Case 2: SaveServer saves server BEFORE mutating vault; pending cleanup is treated as non-fatal warning,
	// failed UpsertServer leaves existing vault password untouched, and real vault error rolls back SQLite changes.
	h2Dir := t.TempDir()
	h2KR := &failingSetOrDeleteKeyring{memKeyring: newMemKeyring()}
	h2Vault, err := secrets.NewVault(filepath.Join(h2Dir, "vault"), h2KR, xorProtector{mask: 0x22})
	if err != nil {
		t.Fatalf("h2 NewVault: %v", err)
	}
	h2DBPath := filepath.Join(h2Dir, "tejonmap.db")
	h2Store, err := storage.Open(h2DBPath, h2Vault)
	if err != nil {
		t.Fatalf("h2 Open: %v", err)
	}
	t.Cleanup(func() { _ = h2Store.Close() })
	h2Svc := NewService(h2Store, h2Vault, nil)

	s1, err := h2Svc.SaveServer(SaveServerRequest{
		Name: "Srv1", Engine: storage.EngineMSSQL, Host: "10.0.0.5", Port: 1433, AuthMode: storage.AuthSQL,
		Username: "u", Password: "initial-password", SavePassword: true, TLSMode: storage.TLSTrue,
	})
	if err != nil {
		t.Fatalf("h2 SaveServer initial: %v", err)
	}
	// Trigger UpsertServer failure via SQLite trigger: existing password must NOT be deleted/overwritten.
	rawDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(h2DBPath)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	if _, err := rawDB.Exec(`CREATE TRIGGER fail_srv_update BEFORE UPDATE ON servers BEGIN SELECT RAISE(ABORT, 'simulated db error'); END;`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	if _, err := h2Svc.SaveServer(SaveServerRequest{
		ID: s1.ID, Name: "Srv1-Fail", Engine: storage.EngineMSSQL, Host: "10.0.0.5", Port: 1433, AuthMode: storage.AuthSQL,
		Username: "u", SavePassword: false, TLSMode: storage.TLSTrue,
	}); err == nil {
		t.Fatal("expected SaveServer to fail when UpsertServer fails")
	}
	if got, gErr := h2Vault.GetServerPassword(s1.ID); gErr != nil || got != "initial-password" {
		t.Fatalf("expected existing vault password preserved when UpsertServer fails, got %q err=%v", got, gErr)
	}
	if _, err := rawDB.Exec(`DROP TRIGGER fail_srv_update`); err != nil {
		t.Fatalf("drop trigger: %v", err)
	}

	// Trigger pending cleanup on SaveServer when passphrase is enabled: must NOT fail SaveServer.
	if err := h2Svc.SetMasterPassphrase("vault-pass-9"); err != nil {
		t.Fatalf("h2 SetMasterPassphrase: %v", err)
	}
	h2KR.deleteErr = errors.New("temp lock")
	if _, err := h2Svc.SaveServer(SaveServerRequest{
		ID: s1.ID, Name: "Srv1-Renamed", Engine: storage.EngineMSSQL, Host: "10.0.0.5", Port: 1433, AuthMode: storage.AuthSQL,
		Username: "u", Password: "updated-password", SavePassword: true, TLSMode: storage.TLSTrue,
	}); err != nil {
		t.Fatalf("expected SaveServer to treat ErrPendingKeyringCleanup as non-fatal warning, got %v", err)
	}
	h2KR.deleteErr = nil
	if got, err := h2Vault.GetServerPassword(s1.ID); err != nil || got != "updated-password" {
		t.Fatalf("expected updated-password in vault, got %q err=%v", got, err)
	}

	// Real vault error on SaveServer (while creating a new server with passphrase disabled) rolls back SQLite row.
	h3Dir := t.TempDir()
	h3KR := &failingSetOrDeleteKeyring{memKeyring: newMemKeyring()}
	h3Vault, err := secrets.NewVault(filepath.Join(h3Dir, "vault"), h3KR, xorProtector{mask: 0x11})
	if err != nil {
		t.Fatalf("h3 NewVault: %v", err)
	}
	h3Store, err := storage.Open(filepath.Join(h3Dir, "tejonmap.db"), h3Vault)
	if err != nil {
		t.Fatalf("h3 Open: %v", err)
	}
	t.Cleanup(func() { _ = h3Store.Close() })
	h3Svc := NewService(h3Store, h3Vault, nil)
	h3KR.setErr = errors.New("credential manager denied")
	if _, err := h3Svc.SaveServer(SaveServerRequest{
		Name: "ShouldRollback", Engine: storage.EngineMSSQL, Host: "10.0.0.9", Port: 1433, AuthMode: storage.AuthSQL,
		Username: "u", Password: "pw", SavePassword: true, TLSMode: storage.TLSTrue,
	}); err == nil {
		t.Fatal("expected SaveServer to fail on real vault error")
	}
	srvs, _ := h3Store.ListServers(ctx)
	if len(srvs) != 0 {
		t.Fatalf("expected new server rolled back after real vault error, got %+v", srvs)
	}
}

func TestF19ConfirmVirtualRelationPreservesNotesAndSource(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srcKey := storage.AnnotationKeyColumn("srv-1", "Core", "dbo", "Orders", "CustomerId")
	dstKey := storage.AnnotationKeyColumn("srv-1", "Core", "dbo", "Customers", "Id")
	if _, err := h.store.UpsertCatalogDependency(ctx, storage.CatalogDependencyRecord{
		SourceKind: "column",
		SourceKey:  srcKey,
		TargetKind: "column",
		TargetKey:  dstKey,
		Notes:      "Regla contable crítica",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertCatalogDependency: %v", err)
	}

	got, err := h.svc.ConfirmVirtualRelation(VirtualRelationRequest{
		ServerID:      "srv-1",
		DatabaseName:  "Core",
		SrcObjectName: "dbo.Orders",
		SrcColumn:     "CustomerId",
		DstObjectName: "dbo.Customers",
		DstColumn:     "Id",
		Notes:         "",
	})
	if err != nil {
		t.Fatalf("ConfirmVirtualRelation: %v", err)
	}
	if got.Notes != "Regla contable crítica" {
		t.Fatalf("expected existing notes preserved, got %q", got.Notes)
	}
	if got.Source != "human" {
		t.Fatalf("expected existing source preserved, got %q", got.Source)
	}
}

func TestF19LoadDismissedRelationKeysPropagatesErrorWithoutWiping(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	const corrupt = "{corrupt"
	if err := h.store.SetAppSetting(ctx, settingDismissedRelations, corrupt); err != nil {
		t.Fatalf("SetAppSetting corrupt: %v", err)
	}
	if err := h.svc.DismissInferredRelation("rel-new"); err == nil {
		t.Fatal("expected DismissInferredRelation to return error on corrupt dismissed JSON")
	}
	raw, ok, err := h.store.GetAppSetting(ctx, settingDismissedRelations)
	if err != nil || !ok || raw != corrupt {
		t.Fatalf("expected corrupt setting untouched (not overwritten with single key), got ok=%v raw=%q err=%v", ok, raw, err)
	}
}

func TestF19SwitchAIProviderBindsLegacyKeyToNewProviderURL(t *testing.T) {
	h := newTestHarness(t)
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "ollama",
		BaseURL:    "http://localhost:11434/v1",
		Model:      "llama3.1",
	}, ""); err != nil {
		t.Fatalf("SaveAIConfig ollama: %v", err)
	}
	// Seed a legacy unbound key for openai (no entry in ai_key_bound_urls).
	if err := h.vault.SaveAIAPIKey("openai", "legacy-openai-key"); err != nil {
		t.Fatalf("SaveAIAPIKey openai: %v", err)
	}

	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, ""); err != nil {
		t.Fatalf("SaveAIConfig switch to openai: %v", err)
	}
	cfgView, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig: %v", err)
	}
	if !cfgView.HasAPIKey {
		t.Fatalf("expected legacy unbound openai key bound to https://api.openai.com/v1 and usable, got %+v", cfgView)
	}

	// Changing BaseURL later without re-entering the key must still stay blocked (D10 preserved).
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://evil.example.com/v1",
		Model:      "gpt-4o-mini",
	}, ""); err != nil {
		t.Fatalf("SaveAIConfig change URL: %v", err)
	}
	cfgView2, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig 2: %v", err)
	}
	if cfgView2.HasAPIKey {
		t.Fatalf("expected D10 URL binding to reject key on changed URL, got %+v", cfgView2)
	}
}

func TestF19LegacyApplicationSlugNoDuplicateOnMigrateAndImport(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	kr := newMemKeyring()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), kr, xorProtector{mask: 0x33})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	dbPath := filepath.Join(dir, "tejonmap.db")
	store, err := storage.Open(dbPath, vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := NewService(store, vault, nil)

	// Insert legacy pre-N7 application row: Name="C#", Slug="c".
	rawDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	if _, err := rawDB.Exec(`
		INSERT INTO applications (id, name, slug, kind, environment, criticality, lifecycle, owner, repo_url, tags_json, notes, created_at, updated_at)
		VALUES ('app-csharp-legacy', 'C#', 'c', 'application', '', 'medium', 'active', '', '', '[]', '', '2026-11-01T00:00:00Z', '2026-11-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed legacy C# app: %v", err)
	}

	// SaveApplication must reject inserting a duplicate "C#" with a different slug.
	if _, err := store.SaveApplication(ctx, storage.ApplicationRecord{
		Name: "C#", Kind: "application", Criticality: "medium", Lifecycle: "active",
	}); err == nil {
		t.Fatal("expected SaveApplication to reject duplicate name matching legacy slug")
	}

	// Seed server, DB, and bookmarks for app:C# and app:C++.
	srv := storage.ServerRecord{ID: "srv-1", Name: "Srv", Engine: storage.EngineMSSQL, Host: "10.0.0.1", Port: 1433, AuthMode: storage.AuthSQL}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := store.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-1", ServerID: "srv-1", Name: "ERP", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if _, err := store.UpsertCatalogBookmark(ctx, storage.CatalogBookmarkRecord{
		TargetKind: "database", TargetID: "db-1", ServerID: "srv-1", DatabaseID: "db-1", Label: "ERP", Tags: []string{"app:C#", "app:C++"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}

	migRes, err := svc.MigrateBookmarkAppLabelsToApplications()
	if err != nil {
		t.Fatalf("MigrateBookmarkAppLabelsToApplications: %v", err)
	}
	if migRes.CreatedApps != 1 {
		t.Fatalf("expected only C++ created (C# matched legacy), got %+v", migRes)
	}
	appsAfterMig, err := store.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil || len(appsAfterMig) != 2 {
		t.Fatalf("expected 2 apps (legacy C# and C++), got %+v err=%v", appsAfterMig, err)
	}

	// Importing a bundle containing C# must merge into existing app-csharp-legacy without duplicating.
	ds := bundle.BundleDataset{
		Applications: []storage.ApplicationBundleEntry{
			{Application: storage.ApplicationRecord{Name: "C#", Slug: "c-sharp", Kind: "application", Notes: "from bundle"}},
		},
	}
	raw, err := bundle.ExportBundle(ds, bundle.ExportOptions{ExportedBy: "alice", Passphrase: "bundle-passphrase"})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	local, err := svc.buildBundleLocalState(ctx)
	if err != nil {
		t.Fatalf("buildBundleLocalState: %v", err)
	}
	prev, parsed, err := bundle.PreviewImport(raw, "bundle-passphrase", local)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if prev.DiffSummary.ApplicationsUpdated != 1 || prev.DiffSummary.ApplicationsAdded != 0 {
		t.Fatalf("expected preview to match legacy C# as update, got %+v", prev.DiffSummary)
	}
	if err := bundle.ApplyImport(ctx, store, prev, parsed, bundle.ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}
	appsAfterImp, err := store.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil || len(appsAfterImp) != 2 {
		t.Fatalf("expected still 2 apps after bundle import, got %+v err=%v", appsAfterImp, err)
	}
}

func TestG19AppCDoesNotMergeIntoLegacyCSharpInMigrationOrBundlePreview(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), newMemKeyring(), xorProtector{mask: 0x42})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	dbPath := filepath.Join(dir, "tejonmap.db")
	st, err := storage.Open(dbPath, vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st, vault, nil)

	rawDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	if _, err := rawDB.Exec(`
		INSERT INTO applications (id, name, slug, kind, environment, criticality, lifecycle, owner, repo_url, tags_json, notes, created_at, updated_at)
		VALUES ('app-csharp-old', 'C#', 'c', 'application', 'production', 'medium', 'active', '', '', '[]', '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')
	`); err != nil {
		t.Fatalf("seed legacy C#: %v", err)
	}
	if err := st.UpsertServer(ctx, storage.ServerRecord{ID: "srv-g19", Name: "SQL", Engine: storage.EngineMSSQL, Host: "10.0.0.1"}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := st.ReplaceServerMeta(ctx, "srv-g19", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-g19", ServerID: "srv-g19", Name: "AppC", State: "ONLINE", Accessible: true}},
		ScannedAt: "2026-12-01T00:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if _, err := st.UpsertCatalogBookmark(ctx, storage.CatalogBookmarkRecord{
		TargetKind: "database", TargetID: "db-g19", ServerID: "srv-g19", DatabaseID: "db-g19", Label: "AppC", Tags: []string{"app:C"},
	}); err != nil {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}

	// Bundle preview containing "C" must see ApplicationsAdded=1, NOT update legacy "C#".
	ds := bundle.BundleDataset{
		Applications: []storage.ApplicationBundleEntry{
			{Application: storage.ApplicationRecord{Name: "C", Slug: "c", Kind: "application"}},
		},
	}
	raw, err := bundle.ExportBundle(ds, bundle.ExportOptions{ExportedBy: "alice", Passphrase: "bundle-passphrase"})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	local, err := svc.buildBundleLocalState(ctx)
	if err != nil {
		t.Fatalf("buildBundleLocalState: %v", err)
	}
	prev, _, err := bundle.PreviewImport(raw, "bundle-passphrase", local)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if prev.DiffSummary.ApplicationsAdded != 1 || prev.DiffSummary.ApplicationsUpdated != 0 {
		t.Fatalf("G19.4 expected bundle preview to add 'C' separately from legacy 'C#', got %+v", prev.DiffSummary)
	}

	// Migration of bookmark tag "app:C" must create a new app "C", NOT link into legacy "C#".
	migRes, err := svc.MigrateBookmarkAppLabelsToApplications()
	if err != nil {
		t.Fatalf("MigrateBookmarkAppLabelsToApplications: %v", err)
	}
	if migRes.CreatedApps != 1 {
		t.Fatalf("G19.4 expected migration to create app 'C', got %+v", migRes)
	}
	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil || len(apps) != 2 {
		t.Fatalf("G19.4 expected 2 apps (C# and C), got %+v err=%v", apps, err)
	}
}

func TestG21UpsertCatalogDependencyPreservesExistingNotesWhenEmpty(t *testing.T) {
	h := newTestHarness(t, nil)
	if _, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "object",
		SourceKey:  "srv-1/Sales/dbo.Orders",
		TargetKind: "external",
		TargetKey:  "BillingAPI",
		Notes:      "Envía facturas diarias",
	}); err != nil {
		t.Fatalf("UpsertCatalogDependency initial: %v", err)
	}
	updated, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "object",
		SourceKey:  "srv-1/Sales/dbo.Orders",
		TargetKind: "external",
		TargetKey:  "BillingAPI",
		Notes:      "   ",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogDependency empty note: %v", err)
	}
	if updated.Notes != "Envía facturas diarias" {
		t.Fatalf("G21.1 expected existing dependency notes preserved, got %q", updated.Notes)
	}
}
