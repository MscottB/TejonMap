package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tejonmap/internal/diff"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

func TestCompareDatabaseStatesBaselineVsCurrentAndCrossDB(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)
	defer h.svc.Shutdown(ctx)

	srv, dbID := seedBaselineCatalog(t, h)

	// 1. Freeze baseline A before mutating SalesDB.
	blA, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID:           srv.ID,
		DatabaseID:         dbID,
		Label:              "Before release",
		Category:           storage.BaselineCategoryPreDeploy,
		IncludeAnnotations: true,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline A: %v", err)
	}

	// 2. Mutate live SalesDB: drop vw_OrderTotals, add Status column to Orders, modify usp_ListOrders, revoke SELECT.
	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-cust", DatabaseID: dbID, SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
			{ID: "obj-ord", DatabaseID: dbID, SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-c1", ObjectID: "obj-cust", OrdinalPos: 1, Name: "CustomerID", DataType: "int", IsPK: true},
			{ID: "col-o1", ObjectID: "obj-ord", OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsPK: true},
			{ID: "col-o2", ObjectID: "obj-ord", OrdinalPos: 2, Name: "CustomerID", DataType: "bigint", IsNullable: false},
			{ID: "col-o3", ObjectID: "obj-ord", OrdinalPos: 3, Name: "Status", DataType: "varchar(20)", IsNullable: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: dbID, ConstraintName: "FK_Orders_Customers", SrcObjectID: "obj-ord", SrcColumn: "CustomerID", DstObjectID: "obj-cust", DstColumn: "CustomerID"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", DatabaseID: dbID, SchemaName: "dbo", Name: "usp_ListOrders", RoutineType: "procedure", Signature: "@TopN int", Definition: "CREATE PROCEDURE dbo.usp_ListOrders AS SELECT OrderID, Status FROM dbo.Orders;"},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "pr-db-user", ServerID: srv.ID, DatabaseID: dbID, Name: "app_sales", PrincipalType: "SQL_USER"},
			{ID: "pr-db-role", ServerID: srv.ID, DatabaseID: dbID, Name: "db_datareader", PrincipalType: "DATABASE_ROLE"},
		},
		Memberships: []storage.MembershipRecord{
			{ID: "mem-db-1", ServerID: srv.ID, DatabaseID: dbID, MemberPrincipalID: "pr-db-user", RolePrincipalID: "pr-db-role"},
		},
		Permissions: nil,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot mutated: %v", err)
	}

	// Compare Baseline A vs Current live SalesDB
	rep, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind:  diff.SideKindBaseline,
		LeftID:    blA.ID,
		RightKind: diff.SideKindCurrentDB,
		RightID:   dbID,
		Options: diff.DiffOptions{
			IgnoreWhitespace:   true,
			IgnoreComments:     true,
			IncludePermissions: true,
		},
	})
	if err != nil {
		t.Fatalf("CompareDatabaseStates baseline vs current: %v", err)
	}
	if rep.Summary.ObjectsRemoved != 1 || rep.Summary.ObjectsModified != 1 || rep.Summary.RoutinesModified != 1 || rep.Summary.PermissionsRemoved != 1 {
		t.Fatalf("unexpected diff summary: %+v", rep.Summary)
	}
	if rep.Summary.BreakingCount < 3 {
		t.Fatalf("expected >=3 breaking changes (removed view, altered column type, revoked SELECT), got %+v", rep.Summary)
	}

	// 3. Freeze Baseline B and compare Baseline A vs Baseline B
	blB, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID:   srv.ID,
		DatabaseID: dbID,
		Label:      "After release",
		Category:   storage.BaselineCategoryPostDeploy,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline B: %v", err)
	}
	repAB, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind:  diff.SideKindBaseline,
		LeftID:    blA.ID,
		RightKind: diff.SideKindBaseline,
		RightID:   blB.ID,
		Options:   diff.DiffOptions{IncludePermissions: true},
	})
	if err != nil {
		t.Fatalf("CompareDatabaseStates A vs B: %v", err)
	}
	if repAB.Summary.TotalChanges != rep.Summary.TotalChanges {
		t.Fatalf("expected A vs B to match A vs current, got %d vs %d", repAB.Summary.TotalChanges, rep.Summary.TotalChanges)
	}

	// 4. Cross-DB live comparison: add a second DB (SalesDB_DESA) with same schema under different schema name + self-DB ref
	dbDesaID := "db-sales-desa"
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: dbID, ServerID: srv.ID, Name: "SalesDB", State: "ONLINE", Accessible: true},
			{ID: dbDesaID, ServerID: srv.ID, Name: "SalesDB_DESA", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta add DESA: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbDesaID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-d-cust", DatabaseID: dbDesaID, SchemaName: "desa", Name: "Customers", ObjectType: "table"},
			{ID: "obj-d-ord", DatabaseID: dbDesaID, SchemaName: "desa", Name: "Orders", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "col-dc1", ObjectID: "obj-d-cust", OrdinalPos: 1, Name: "CustomerID", DataType: "int", IsPK: true},
			{ID: "col-do1", ObjectID: "obj-d-ord", OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsPK: true},
			{ID: "col-do2", ObjectID: "obj-d-ord", OrdinalPos: 2, Name: "CustomerID", DataType: "bigint", IsNullable: false},
			{ID: "col-do3", ObjectID: "obj-d-ord", OrdinalPos: 3, Name: "Status", DataType: "varchar(20)", IsNullable: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-d1", DatabaseID: dbDesaID, ConstraintName: "FK_DESA_Orders_Cust", SrcObjectID: "obj-d-ord", SrcColumn: "CustomerID", DstObjectID: "obj-d-cust", DstColumn: "CustomerID"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-d1", DatabaseID: dbDesaID, SchemaName: "desa", Name: "usp_ListOrders", RoutineType: "procedure", Signature: "@TopN int", Definition: "-- desa copy\nCREATE PROCEDURE dbo.usp_ListOrders AS SELECT OrderID, Status FROM dbo.Orders;"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot DESA: %v", err)
	}

	repCross, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind:  diff.SideKindCurrentDB,
		LeftID:    dbDesaID,
		RightKind: diff.SideKindCurrentDB,
		RightID:   dbID,
		Options: diff.DiffOptions{
			IgnoreSchema:        true,
			IgnoreWhitespace:    true,
			IgnoreComments:      true,
			NormalizeSelfDBName: true,
			IncludePermissions:  false,
		},
	})
	if err != nil {
		t.Fatalf("CompareDatabaseStates cross-DB: %v", err)
	}
	if !repCross.Summary.CrossDatabase || repCross.Summary.TotalChanges != 0 {
		t.Fatalf("expected CrossDatabase=true and 0 changes, got %+v", repCross.Summary)
	}

	// 4b. FormatDiffReport (markdown, json, html, ai_markdown)
	for _, fmtName := range []string{"markdown", "json", "html", "ai_markdown"} {
		out, err := h.svc.FormatDiffReport(FormatDiffReportRequest{
			LeftKind:    diff.SideKindBaseline,
			LeftID:      blA.ID,
			RightKind:   diff.SideKindCurrentDB,
			RightID:     dbID,
			Options:     diff.DiffOptions{IncludePermissions: true},
			Format:      fmtName,
			RedactHosts: true,
		})
		if err != nil || len(out) < 50 {
			t.Fatalf("FormatDiffReport(%s) failed: len=%d err=%v", fmtName, len(out), err)
		}
	}

	// 5. Locked vault returns ErrVaultLocked
	if err := h.svc.SetMasterPassphrase("SecretPass!9876"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if _, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind: diff.SideKindBaseline, LeftID: blA.ID,
		RightKind: diff.SideKindBaseline, RightID: blB.ID,
	}); !errors.Is(err, secrets.ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}

func TestCompareDatabaseStatesImpactedApplications(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PROD-ERP", Engine: storage.EngineMSSQL, Host: "10.0.0.50", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	dbID := "db-sales-impact"
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: dbID, ServerID: srv.ID, Name: "SalesDB", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "o-ord", DatabaseID: dbID, SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"}},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-ord", OrdinalPos: 1, Name: "OrderID", DataType: "int", IsPK: true},
			{ID: "c2", ObjectID: "o-ord", OrdinalPos: 2, Name: "LegacyCol", DataType: "varchar(50)"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "r1", DatabaseID: dbID, SchemaName: "dbo", Name: "usp_GetOrders", RoutineType: "PROCEDURE", Definition: "CREATE PROCEDURE dbo.usp_GetOrders AS SELECT OrderID FROM dbo.Orders;"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot initial: %v", err)
	}

	blBefore, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID: srv.ID, DatabaseID: dbID, Label: "Before deploy", Category: storage.BaselineCategoryPreDeploy,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline: %v", err)
	}

	// Map 2 apps: one directly on dbo.Orders, one on whole SalesDB
	appOrders, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "Checkout API", Kind: "service", Environment: "production", Criticality: "critical",
	})
	if err != nil {
		t.Fatalf("SaveApplication orders: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appOrders.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "object", AssetKey: storage.AnnotationKeyObject(srv.ID, "SalesDB", "dbo", "Orders"), DisplayName: "SalesDB.dbo.Orders", UsageRole: "read_write"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets orders: %v", err)
	}

	appSuite, err := h.svc.SaveApplication(SaveApplicationRequest{
		Name: "Sales Suite", Kind: "platform", Environment: "production", Criticality: "high",
	})
	if err != nil {
		t.Fatalf("SaveApplication suite: %v", err)
	}
	if _, err := h.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appSuite.ID,
		Items: []ApplicationAssetInput{
			{AssetKind: "database", AssetKey: storage.AnnotationKeyDatabase(srv.ID, "SalesDB"), DisplayName: "SalesDB", UsageRole: "owner"},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets suite: %v", err)
	}

	// Zero-change diff MUST return 0 impacted apps
	repZero, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind: diff.SideKindBaseline, LeftID: blBefore.ID,
		RightKind: diff.SideKindCurrentDB, RightID: dbID,
	})
	if err != nil {
		t.Fatalf("CompareDatabaseStates zero: %v", err)
	}
	if repZero.Summary.TotalChanges != 0 || len(repZero.ImpactedApps) != 0 {
		t.Fatalf("expected 0 changes and 0 impacted apps, got changes=%d apps=%+v", repZero.Summary.TotalChanges, repZero.ImpactedApps)
	}

	// Introduce breaking column drop on dbo.Orders + warning body change on dbo.usp_GetOrders
	if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "o-ord", DatabaseID: dbID, SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"}},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "o-ord", OrdinalPos: 1, Name: "OrderID", DataType: "int", IsPK: true},
		},
		Routines: []storage.RoutineRecord{
			{ID: "r1", DatabaseID: dbID, SchemaName: "dbo", Name: "usp_GetOrders", RoutineType: "PROCEDURE", Definition: "CREATE PROCEDURE dbo.usp_GetOrders AS SELECT OrderID FROM dbo.Orders ORDER BY OrderID DESC;"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot after: %v", err)
	}

	rep, err := h.svc.CompareDatabaseStates(CompareBaselinesRequest{
		LeftKind: diff.SideKindBaseline, LeftID: blBefore.ID,
		RightKind: diff.SideKindCurrentDB, RightID: dbID,
	})
	if err != nil {
		t.Fatalf("CompareDatabaseStates changed: %v", err)
	}
	if len(rep.ImpactedApps) != 2 {
		t.Fatalf("expected 2 impacted apps, got %+v", rep.ImpactedApps)
	}
	if rep.ImpactedApps[0].ID != appOrders.ID || rep.ImpactedApps[0].MatchScope != "direct" || rep.ImpactedApps[0].BreakingHits != 1 {
		t.Fatalf("expected Checkout API direct with 1 breaking hit first, got %+v", rep.ImpactedApps[0])
	}
	if rep.ImpactedApps[1].ID != appSuite.ID || rep.ImpactedApps[1].MatchScope != "database" || rep.ImpactedApps[1].BreakingHits != 1 || rep.ImpactedApps[1].WarningHits != 1 {
		t.Fatalf("expected Sales Suite database with 1 breaking + 1 warning second, got %+v", rep.ImpactedApps[1])
	}
}

func TestFormatDiffReportRedactsDeletedServerLinkedServersF12(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// Create server A with linked server referenced in an unchanged routine AND in a changed routine comment.
	srvOld := storage.ServerRecord{ID: "srv-old", Name: "SQL-OLD-01.corp.local", Engine: storage.EngineMSSQL, Host: "10.55.1.10", Port: 1433}
	srvNew := storage.ServerRecord{ID: "srv-new", Name: "SQL-NEW-02.corp.local", Engine: storage.EngineMSSQL, Host: "10.55.2.20", Port: 1433}
	if err := h.store.UpsertServer(ctx, srvOld); err != nil {
		t.Fatalf("UpsertServer old: %v", err)
	}
	if err := h.store.UpsertServer(ctx, srvNew); err != nil {
		t.Fatalf("UpsertServer new: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srvOld.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-old", ServerID: srvOld.ID, Name: "ERP", State: "ONLINE", Accessible: true}},
		ExternalLinks: []storage.ExternalLinkRecord{
			{ID: "lnk-old", SourceServerID: srvOld.ID, Name: "LEGACYLINK_HR", LinkType: "linked_server", TargetHost: "10.55.9.99"},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta old: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srvNew.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-new", ServerID: srvNew.ID, Name: "ERP", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta new: %v", err)
	}

	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-old", storage.DatabaseSnapshot{
		ServerID: srvOld.ID,
		Routines: []storage.RoutineRecord{
			{
				ID: "r-old-unchanged", DatabaseID: "db-old", SchemaName: "dbo", Name: "sp_Keep", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_Keep AS SELECT * FROM OPENQUERY(LEGACYLINK_HR, 'SELECT 1');",
			},
			{
				ID: "r-old-changed", DatabaseID: "db-old", SchemaName: "dbo", Name: "sp_Sync", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_Sync AS -- usa LEGACYLINK_HR\nSELECT 1;",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot old: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-new", storage.DatabaseSnapshot{
		ServerID: srvNew.ID,
		Routines: []storage.RoutineRecord{
			{
				ID: "r-new-unchanged", DatabaseID: "db-new", SchemaName: "dbo", Name: "sp_Keep", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_Keep AS SELECT * FROM OPENQUERY(LEGACYLINK_HR, 'SELECT 1');",
			},
			{
				ID: "r-new-changed", DatabaseID: "db-new", SchemaName: "dbo", Name: "sp_Sync", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_Sync AS -- ya sin enlace\nSELECT 2;",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot new: %v", err)
	}

	blOld, err := h.svc.CreateDatabaseBaseline(CreateBaselineRequest{DatabaseID: "db-old", Label: "Legacy baseline"})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline: %v", err)
	}

	// Delete the old server so its external_links are gone from the live catalog.
	if err := h.svc.DeleteServer(srvOld.ID); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}

	for _, fmtKind := range []string{"markdown", "html", "json", "ai_markdown"} {
		out, err := h.svc.FormatDiffReport(FormatDiffReportRequest{
			LeftKind:    diff.SideKindBaseline,
			LeftID:      blOld.ID,
			RightKind:   diff.SideKindCurrentDB,
			RightID:     "db-new",
			Format:      fmtKind,
			RedactHosts: true,
		})
		if err != nil {
			t.Fatalf("FormatDiffReport(%s): %v", fmtKind, err)
		}
		for _, leaked := range []string{"LEGACYLINK_HR", "SQL-OLD-01", "SQL-NEW-02"} {
			if strings.Contains(strings.ToLower(out), strings.ToLower(leaked)) {
				t.Fatalf("F12 FormatDiffReport(%s) leaked %q from deleted server:\n%s", fmtKind, leaked, out)
			}
		}
	}
}
