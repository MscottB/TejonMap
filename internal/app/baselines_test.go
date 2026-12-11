package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func seedBaselineCatalog(t *testing.T, h *testHarness) (ServerView, string) {
	t.Helper()
	ctx := context.Background()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "PROD-ERP",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.1.50",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "tejonmap_ro",
		Password:     "ReadOnly!2026",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	dbID := "db-sales-1"
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: dbID, ServerID: srv.ID, Name: "SalesDB", State: "ONLINE", Accessible: true, Owner: "sa", Collation: "Modern_Spanish_CI_AS", SizeMB: 256},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "pr-srv-1", ServerID: srv.ID, Name: "bi_login", PrincipalType: "SQL_LOGIN"},
			{ID: "pr-srv-role", ServerID: srv.ID, Name: "sysadmin", PrincipalType: "SERVER_ROLE", IsSuperuserOrSysadmin: true},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "mem-srv-1", ServerID: srv.ID, MemberPrincipalID: "pr-srv-1", RolePrincipalID: "pr-srv-role"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-srv-1", ServerID: srv.ID, PrincipalID: "pr-srv-1", ScopeType: "SERVER", PermissionName: "VIEW SERVER STATE", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-cust", DatabaseID: dbID, SchemaName: "dbo", Name: "Customers", ObjectType: "table", RowEstimate: 500},
			{ID: "obj-ord", DatabaseID: dbID, SchemaName: "dbo", Name: "Orders", ObjectType: "table", RowEstimate: 12000, Description: "Sales orders"},
			{ID: "obj-vw", DatabaseID: dbID, SchemaName: "dbo", Name: "vw_OrderTotals", ObjectType: "view"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-c1", ObjectID: "obj-cust", OrdinalPos: 1, Name: "CustomerID", DataType: "int", IsPK: true},
			{ID: "col-o1", ObjectID: "obj-ord", OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsPK: true},
			{ID: "col-o2", ObjectID: "obj-ord", OrdinalPos: 2, Name: "CustomerID", DataType: "int", IsNullable: false},
			{ID: "col-v1", ObjectID: "obj-vw", OrdinalPos: 1, Name: "OrderID", DataType: "bigint"},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: dbID, ConstraintName: "FK_Orders_Customers", SrcObjectID: "obj-ord", SrcColumn: "CustomerID", DstObjectID: "obj-cust", DstColumn: "CustomerID"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", DatabaseID: dbID, SchemaName: "dbo", Name: "usp_ListOrders", RoutineType: "procedure", Signature: "@TopN int", Definition: "CREATE PROCEDURE dbo.usp_ListOrders AS SELECT * FROM dbo.Orders;"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "pr-db-user", ServerID: srv.ID, DatabaseID: dbID, Name: "app_sales", PrincipalType: "SQL_USER"},
			{ID: "pr-db-role", ServerID: srv.ID, DatabaseID: dbID, Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "mem-db-1", ServerID: srv.ID, DatabaseID: dbID, MemberPrincipalID: "pr-db-user", RolePrincipalID: "pr-db-role"},
		},
		Permissions: []storage.PermissionRecord{
			{ID: "perm-db-1", ServerID: srv.ID, DatabaseID: dbID, PrincipalID: "pr-db-user", ScopeType: "OBJECT", ObjectName: "dbo.Orders", PermissionName: "SELECT", State: "GRANT"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "database",
		TargetKey:  storage.AnnotationKeyDatabase(srv.ID, "SalesDB"),
		Notes:      "Critical ERP billing database",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation db: %v", err)
	}
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject(srv.ID, "SalesDB", "dbo", "Orders"),
		Notes:      "Immutable order ledger",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation obj: %v", err)
	}
	return srv, dbID
}

func TestBaselineServiceLifecycleAuditAndSurvival(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	srv, dbID := seedBaselineCatalog(t, h)

	created, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID:           srv.ID,
		DatabaseID:         dbID,
		Label:              "Pre-deploy Q4",
		Category:           storage.BaselineCategoryPreDeploy,
		Notes:              "Change ticket CHG-401",
		IncludeAnnotations: true,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline: %v", err)
	}
	if created.Summary.Tables != 2 || created.Summary.Views != 1 || created.Summary.ForeignKeys != 1 || created.Summary.Routines != 1 || created.Summary.Annotations != 2 {
		t.Fatalf("unexpected baseline summary: %+v", created.Summary)
	}
	if created.Summary.Permissions != 2 || created.Summary.RoleMemberships != 2 {
		t.Fatalf("expected DB + server permissions/memberships captured, got perms=%d memberships=%d", created.Summary.Permissions, created.Summary.RoleMemberships)
	}

	// Inspect decrypted payload
	detail, err := h.svc.GetDatabaseBaseline(created.ID)
	if err != nil {
		t.Fatalf("GetDatabaseBaseline: %v", err)
	}
	if len(detail.Payload.ForeignKeys) != 1 || detail.Payload.ForeignKeys[0].SrcTable != "Orders" || detail.Payload.ForeignKeys[0].DstTable != "Customers" {
		t.Fatalf("expected natural FK names, got %+v", detail.Payload.ForeignKeys)
	}
	if len(detail.Payload.Annotations) != 2 || detail.Payload.Annotations[0].RelativeKey == "" {
		t.Fatalf("expected frozen annotations with relative keys, got %+v", detail.Payload.Annotations)
	}

	// Update metadata only
	updated, err := h.svc.UpdateDatabaseBaselineMeta(UpdateBaselineMetaRequest{
		ID:       created.ID,
		Label:    "Pre-deploy Q4 (approved)",
		Category: storage.BaselineCategoryAudit,
		Notes:    "Approved by architecture",
	})
	if err != nil {
		t.Fatalf("UpdateDatabaseBaselineMeta: %v", err)
	}
	if updated.Label != "Pre-deploy Q4 (approved)" || updated.SchemaHash != created.SchemaHash {
		t.Fatalf("unexpected updated baseline: %+v", updated)
	}

	// Delete server -> baseline MUST survive with archived server_id/database_id = ""
	if err := h.svc.DeleteServer(srv.ID); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}
	survived, err := h.svc.GetDatabaseBaseline(created.ID)
	if err != nil {
		t.Fatalf("GetDatabaseBaseline after DeleteServer: %v", err)
	}
	if survived.Baseline.ServerID != "" || survived.Baseline.DatabaseID != "" || survived.Baseline.DatabaseName != "SalesDB" {
		t.Fatalf("expected archived baseline intact after DeleteServer, got %+v", survived.Baseline)
	}

	// Delete baseline & verify SHA-256 security audit chain
	if err := h.svc.DeleteDatabaseBaseline(created.ID); err != nil {
		t.Fatalf("DeleteDatabaseBaseline: %v", err)
	}
	auditPage, err := h.svc.ListSecurityAuditLog(storage.SecurityAuditFilter{Limit: 50})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog: %v", err)
	}
	var sawCreated, sawDeleted bool
	for _, ev := range auditPage.Entries {
		if ev.EventType == "baseline_created" {
			sawCreated = true
		}
		if ev.EventType == "baseline_deleted" {
			sawDeleted = true
		}
	}
	if !sawCreated || !sawDeleted {
		t.Fatalf("expected baseline_created and baseline_deleted in audit log, got created=%v deleted=%v", sawCreated, sawDeleted)
	}
	verify, err := h.svc.VerifySecurityAuditLog()
	if err != nil || !verify.Valid {
		t.Fatalf("VerifySecurityAuditLog failed: valid=%v detail=%q err=%v", verify.Valid, verify.Detail, err)
	}
}

func TestBaselineLockedVaultAndWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	srv, dbID := seedBaselineCatalog(t, h)
	created, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID:           srv.ID,
		DatabaseID:         dbID,
		Label:              "Default WS Baseline",
		IncludeAnnotations: false,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline: %v", err)
	}
	if created.Summary.Annotations != 0 {
		t.Fatalf("expected 0 annotations when IncludeAnnotations=false, got %d", created.Summary.Annotations)
	}

	// Create a second isolated workspace via bundle export + import, then switch to it.
	bundlePath := filepath.Join(t.TempDir(), "team.tejonmap")
	if _, err := h.svc.exportTeamBundleToPath(ExportBundleRequest{
		Passphrase: "BundlePass!1234",
		ExportedBy: "Tester",
	}, bundlePath); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}
	prev, err := h.svc.previewTeamBundleFromPath(bundlePath, PreviewBundleRequest{Passphrase: "BundlePass!1234"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	imp, err := h.svc.importTeamBundleFromPath(bundlePath, ImportTeamBundleRequest{
		Passphrase:     "BundlePass!1234",
		ExpectedSHA256: prev.ContentSHA256,
		ImportMode:     "separate_workspace",
		WorkspaceName:  "Isolated WS",
	})
	if err != nil {
		t.Fatalf("importTeamBundleFromPath: %v", err)
	}
	if imp.Workspace == nil {
		t.Fatalf("expected isolated workspace to be created")
	}
	if _, err := h.svc.SwitchWorkspace(imp.Workspace.ID); err != nil {
		t.Fatalf("SwitchWorkspace: %v", err)
	}

	otherList, err := h.svc.ListDatabaseBaselines(storage.BaselineFilter{})
	if err != nil {
		t.Fatalf("ListDatabaseBaselines in isolated workspace: %v", err)
	}
	if len(otherList) != 0 {
		t.Fatalf("expected 0 baselines in isolated workspace, got %d", len(otherList))
	}

	// Lock vault -> all baseline methods must return ErrVaultLocked
	if err := h.svc.SetMasterPassphrase("MasterPass!12345"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if _, err := h.svc.ListDatabaseBaselines(storage.BaselineFilter{}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked when vault locked, got %v", err)
	}
	if _, err := h.svc.GetDatabaseBaseline(created.ID); !errors.Is(err, secrets.ErrVaultLocked) && !strings.Contains(err.Error(), "locked") {
		t.Fatalf("expected ErrVaultLocked on GetDatabaseBaseline, got %v", err)
	}
}
