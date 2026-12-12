package diff

import (
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func baseTestPayload(dbName string) storage.BaselinePayload {
	return storage.BaselinePayload{
		SchemaVersion: storage.BaselineSchemaVersion,
		ServerName:    "SRV-1",
		Engine:        storage.EngineMSSQL,
		DatabaseName:  dbName,
		Objects: []storage.BaselineObject{
			{
				SchemaName: "dbo",
				Name:       "Orders",
				ObjectType: "table",
				Columns: []storage.BaselineColumn{
					{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsNullable: false, IsPK: true},
					{OrdinalPos: 2, Name: "CustomerID", DataType: "int", IsNullable: false},
					{OrdinalPos: 3, Name: "Total", DataType: "decimal(12,2)", IsNullable: true},
					{OrdinalPos: 4, Name: "LegacyCode", DataType: "varchar(20)", IsNullable: true},
				},
			},
			{
				SchemaName: "dbo",
				Name:       "ObsoleteLog",
				ObjectType: "table",
				Columns: []storage.BaselineColumn{
					{OrdinalPos: 1, Name: "LogID", DataType: "int", IsPK: true},
				},
			},
		},
		ForeignKeys: []storage.BaselineForeignKey{
			{ConstraintName: "FK_Orders_Customers", SrcSchema: "dbo", SrcTable: "Orders", SrcColumn: "CustomerID", DstSchema: "dbo", DstTable: "Customers", DstColumn: "CustomerID"},
		},
		Routines: []storage.BaselineRoutine{
			{
				SchemaName:  "dbo",
				Name:        "usp_GetOrders",
				RoutineType: "procedure",
				Signature:   "@CustomerID int",
				Definition:  "CREATE PROCEDURE dbo.usp_GetOrders\nAS\nBEGIN\n  SELECT OrderID, Total\n  FROM dbo.Orders;\nEND",
			},
		},
		Permissions: []storage.BaselinePermission{
			{PrincipalName: "app_sales", PrincipalType: "SQL_USER", ScopeType: "OBJECT", ObjectName: "dbo.Orders", PermissionName: "SELECT", State: "GRANT"},
		},
		RoleMemberships: []storage.BaselineRoleMembership{
			{MemberName: "app_sales", RoleName: "db_datareader", Scope: "database"},
		},
	}
}

func TestCompareIdenticalPayloads(t *testing.T) {
	p := baseTestPayload("SalesDB")
	ref := DiffSideRef{Kind: SideKindBaseline, ID: "b1", ServerName: "SRV-1", Engine: storage.EngineMSSQL, DatabaseName: "SalesDB", SchemaHash: "abc123"}
	rep := Compare(ref, p, ref, p, DiffOptions{IncludePermissions: true, IgnoreWhitespace: true, IgnoreComments: true})
	if rep.Summary.TotalChanges != 0 || !rep.Summary.SameSchemaHash || rep.Summary.CrossDatabase {
		t.Fatalf("expected 0 changes & same_schema_hash=true, got %+v", rep.Summary)
	}
	if rep.Summary.ObjectsUnchanged != 2 || rep.Summary.RoutinesUnchanged != 1 {
		t.Fatalf("unexpected unchanged counts: %+v", rep.Summary)
	}
}

func TestCompareBreakingWarningAndInfoDetection(t *testing.T) {
	left := baseTestPayload("SalesDB")
	right := baseTestPayload("SalesDB")

	// 1. Remove ObsoleteLog (breaking) + add AuditEvents (info)
	right.Objects = []storage.BaselineObject{
		{
			SchemaName: "dbo",
			Name:       "Orders",
			ObjectType: "table",
			Columns: []storage.BaselineColumn{
				{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsNullable: false, IsPK: true},
				{OrdinalPos: 2, Name: "CustomerID", DataType: "bigint", IsNullable: false},               // type changed (breaking)
				{OrdinalPos: 3, Name: "Total", DataType: "decimal(12,2)", IsNullable: false},             // nullability tightened (breaking)
				{OrdinalPos: 5, Name: "Currency", DataType: "char(3)", IsNullable: false},                // NOT NULL without default (warning)
				{OrdinalPos: 6, Name: "Notes", DataType: "nvarchar(200)", IsNullable: true},              // nullable added (info)
				// LegacyCode removed (breaking)
			},
		},
		{
			SchemaName: "dbo",
			Name:       "AuditEvents",
			ObjectType: "table",
			Columns:    []storage.BaselineColumn{{OrdinalPos: 1, Name: "ID", DataType: "int", IsPK: true}},
		},
	}
	// 2. Remove FK (breaking)
	right.ForeignKeys = nil
	// 3. Modify SP body (warning)
	right.Routines[0].Definition = "CREATE PROCEDURE dbo.usp_GetOrders\nAS\nBEGIN\n  SELECT OrderID, Total, Currency\n  FROM dbo.Orders\n  WHERE Total > 0;\nEND"
	// 4. Change GRANT -> DENY (breaking) + add membership (warning)
	right.Permissions[0].State = "DENY"
	right.RoleMemberships = append(right.RoleMemberships, storage.BaselineRoleMembership{MemberName: "bi_ro", RoleName: "db_datareader", Scope: "database"})

	leftRef := DiffSideRef{Kind: SideKindBaseline, ID: "b1", ServerName: "SRV-1", Engine: storage.EngineMSSQL, DatabaseName: "SalesDB", SchemaHash: "h1"}
	rightRef := DiffSideRef{Kind: SideKindCurrentDB, ID: "db1", ServerName: "SRV-1", Engine: storage.EngineMSSQL, DatabaseName: "SalesDB", SchemaHash: "h2"}

	rep := Compare(leftRef, left, rightRef, right, DiffOptions{IncludePermissions: true})

	if rep.Summary.BreakingCount < 4 {
		t.Fatalf("expected >=4 breaking changes (removed table, modified Orders, removed FK, DENY perm), got %+v", rep.Summary)
	}
	if rep.Summary.ObjectsRemoved != 1 || rep.Summary.ObjectsAdded != 1 || rep.Summary.ObjectsModified != 1 {
		t.Fatalf("unexpected object counts: %+v", rep.Summary)
	}
	if rep.Summary.ColumnsRemoved != 1 || rep.Summary.ColumnsAdded != 2 || rep.Summary.ColumnsModified != 2 {
		t.Fatalf("unexpected column counts: %+v", rep.Summary)
	}
	if rep.Summary.RoutinesModified != 1 || len(rep.Routines) != 1 {
		t.Fatalf("expected 1 modified routine, got %+v", rep.Routines)
	}
	if rep.Routines[0].AddedLines == 0 || rep.Routines[0].RemovedLines == 0 || len(rep.Routines[0].Hunks) == 0 {
		t.Fatalf("expected non-empty SQL diff hunks, got %+v", rep.Routines[0])
	}
	if rep.Summary.PermissionsModified != 1 || rep.Permissions[0].Severity != SeverityBreaking {
		t.Fatalf("expected breaking DENY permission diff, got %+v", rep.Permissions)
	}
	if rep.Summary.MembershipsAdded != 1 {
		t.Fatalf("expected 1 added membership, got %+v", rep.RoleMemberships)
	}
}

func TestCompareCrossDBDesaVsProdNormalization(t *testing.T) {
	desa := storage.BaselinePayload{
		SchemaVersion: storage.BaselineSchemaVersion,
		ServerName:    "DEV-MYSQL",
		Engine:        storage.EngineMySQL,
		DatabaseName:  "Sales_DESA",
		Objects: []storage.BaselineObject{
			{
				SchemaName: "desa",
				Name:       "Orders",
				ObjectType: "table",
				Columns: []storage.BaselineColumn{
					{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsPK: true},
				},
			},
		},
		Routines: []storage.BaselineRoutine{
			{
				SchemaName:  "desa",
				Name:        "sp_sync",
				RoutineType: "procedure",
				Definition:  "# comment in desa\nSELECT * FROM `Sales_DESA`.Orders; -- trailing",
			},
		},
	}
	prod := storage.BaselinePayload{
		SchemaVersion: storage.BaselineSchemaVersion,
		ServerName:    "PROD-MYSQL",
		Engine:        storage.EngineMySQL,
		DatabaseName:  "Sales_PROD",
		Objects: []storage.BaselineObject{
			{
				SchemaName: "dbo",
				Name:       "Orders",
				ObjectType: "table",
				Columns: []storage.BaselineColumn{
					{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsPK: true},
				},
			},
		},
		Routines: []storage.BaselineRoutine{
			{
				SchemaName:  "dbo",
				Name:        "sp_sync",
				RoutineType: "procedure",
				Definition:  "  SELECT   *   FROM   `Sales_PROD`.Orders;\r\n",
			},
		},
	}

	leftRef := DiffSideRef{Kind: SideKindCurrentDB, ID: "d1", ServerName: "DEV-MYSQL", Engine: storage.EngineMySQL, DatabaseName: "Sales_DESA"}
	rightRef := DiffSideRef{Kind: SideKindCurrentDB, ID: "d2", ServerName: "PROD-MYSQL", Engine: storage.EngineMySQL, DatabaseName: "Sales_PROD"}

	rep := Compare(leftRef, desa, rightRef, prod, DiffOptions{
		IgnoreSchema:        true,
		IgnoreWhitespace:    true,
		IgnoreComments:      true,
		NormalizeSelfDBName: true,
		IncludePermissions:  false,
	})
	if !rep.Summary.CrossDatabase {
		t.Fatalf("expected CrossDatabase=true")
	}
	if rep.Summary.TotalChanges != 0 {
		t.Fatalf("expected 0 false positives across DESA vs PROD with normalization, got %+v (objs=%+v routines=%+v)", rep.Summary, rep.Objects, rep.Routines)
	}
}

func TestCompareIgnoreSchemaCollisionSafety(t *testing.T) {
	left := storage.BaselinePayload{
		Objects: []storage.BaselineObject{
			{SchemaName: "sales", Name: "Items", ObjectType: "table"},
			{SchemaName: "warehouse", Name: "Items", ObjectType: "table"},
		},
	}
	right := storage.BaselinePayload{
		Objects: []storage.BaselineObject{
			{SchemaName: "sales", Name: "Items", ObjectType: "table"},
			{SchemaName: "warehouse", Name: "Items", ObjectType: "table"},
		},
	}
	rep := Compare(DiffSideRef{}, left, DiffSideRef{}, right, DiffOptions{IgnoreSchema: true})
	if rep.Summary.TotalChanges != 0 || rep.Summary.ObjectsUnchanged != 2 {
		t.Fatalf("expected both colliding schema objects matched safely, got %+v", rep.Summary)
	}
	foundNote := false
	for _, n := range rep.Notes {
		if n == "schema_name_collision_when_ignored" {
			foundNote = true
		}
	}
	if !foundNote {
		t.Fatalf("expected schema_name_collision_when_ignored note, got %v", rep.Notes)
	}
}

func TestReplaceSelfDBReferencesRespectsWordBoundaries(t *testing.T) {
	got := replaceSelfDBReferences("SELECT * FROM [Sales].dbo.SalesOrders WHERE db = 'Sales'", "Sales")
	if !strings.Contains(got, "<SELF_DB>.dbo.SalesOrders") {
		t.Fatalf("expected SalesOrders untouched and [Sales] replaced, got %q", got)
	}
}
