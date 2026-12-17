package diff

import (
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestPR5_D22_ReplaceSelfDBReferencesUnicode(t *testing.T) {
	// Turkish dotted capital 'İ' (U+0130, 2 UTF-8 bytes -> "i\u0307", 3 UTF-8 bytes)
	// and Kelvin sign 'K' (U+212A, 3 UTF-8 bytes -> "k", 1 UTF-8 byte) previously
	// caused slice-bounds panics or corrupted byte offsets in replaceSelfDBReferences.
	cases := []struct {
		name string
		sql  string
		db   string
		want string
	}{
		{
			name: "turkish dotted I before DB name",
			sql:  "SELECT 'İstanbul', * FROM Sales.dbo.Orders WHERE x = 'İ'",
			db:   "Sales",
			want: "SELECT 'İstanbul', * FROM <SELF_DB>.dbo.Orders WHERE x = 'İ'",
		},
		{
			name: "kelvin sign shrinking UTF-8 length",
			sql:  "SELECT 'KKK', * FROM [Sales].dbo.Orders",
			db:   "Sales",
			want: "SELECT 'KKK', * FROM <SELF_DB>.dbo.Orders",
		},
		{
			name: "multibyte letter boundary does not split identifier",
			sql:  "SELECT * FROM AñoSales.dbo.Orders JOIN Sales.dbo.Orders ON 1=1",
			db:   "Sales",
			want: "SELECT * FROM AñoSales.dbo.Orders JOIN <SELF_DB>.dbo.Orders ON 1=1",
		},
		{
			name: "quoted forms",
			sql:  `SELECT * FROM "Sales".dbo.A JOIN ` + "`Sales`" + `.B ON 1=1`,
			db:   "Sales",
			want: "SELECT * FROM <SELF_DB>.dbo.A JOIN <SELF_DB>.B ON 1=1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := replaceSelfDBReferences(tc.sql, tc.db)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPR5_B4_OverloadedRoutinesBothBranches(t *testing.T) {
	left := storage.BaselinePayload{
		Engine: storage.EnginePostgres,
		Routines: []storage.BaselineRoutine{
			{SchemaName: "public", Name: "calc", RoutineType: "function", Signature: "(integer)", Definition: "SELECT $1 + 1"},
			{SchemaName: "public", Name: "calc", RoutineType: "function", Signature: "(text)", Definition: "SELECT length($1)"},
		},
	}
	right := storage.BaselinePayload{
		Engine: storage.EnginePostgres,
		Routines: []storage.BaselineRoutine{
			{SchemaName: "public", Name: "calc", RoutineType: "function", Signature: "(text)", Definition: "SELECT length($1)"},
		},
	}
	refL := DiffSideRef{Engine: storage.EnginePostgres, DatabaseName: "app"}
	refR := DiffSideRef{Engine: storage.EnginePostgres, DatabaseName: "app"}

	for _, ignoreSchema := range []bool{false, true} {
		rep := Compare(refL, left, refR, right, DiffOptions{IgnoreSchema: ignoreSchema})
		if rep.Summary.RoutinesRemoved != 1 || rep.Summary.RoutinesUnchanged != 1 {
			t.Fatalf("ignoreSchema=%v: want 1 removed and 1 unchanged, got summary=%+v routines=%+v", ignoreSchema, rep.Summary, rep.Routines)
		}
		if rep.Routines[0].SignatureBefore != "(integer)" {
			t.Fatalf("ignoreSchema=%v: expected calc(integer) removed, got %+v", ignoreSchema, rep.Routines[0])
		}
	}
}

func TestPR5_B5_ViewDefinitionHashAndLegacyNotice(t *testing.T) {
	ref := DiffSideRef{Engine: storage.EngineMSSQL, DatabaseName: "erp"}

	// Legacy baselines without view_definition_hash -> emit notice and no false diff.
	legacyL := storage.BaselinePayload{
		Engine:  storage.EngineMSSQL,
		Objects: []storage.BaselineObject{{SchemaName: "dbo", Name: "v_sales", ObjectType: "view", Columns: []storage.BaselineColumn{{Name: "id", DataType: "int"}}}},
	}
	legacyR := legacyL
	repLegacy := Compare(ref, legacyL, ref, legacyR, DiffOptions{})
	if repLegacy.Summary.TotalChanges != 0 {
		t.Fatalf("expected 0 changes on legacy view baseline, got %d", repLegacy.Summary.TotalChanges)
	}
	hasNote := false
	for _, n := range repLegacy.Notes {
		if n == "view_definitions_not_compared" {
			hasNote = true
		}
	}
	if !hasNote {
		t.Fatalf("expected view_definitions_not_compared note, got %+v", repLegacy.Notes)
	}
	md := RenderMarkdown(repLegacy, RenderOptions{Locale: "es"})
	if !strings.Contains(md, "hash de definición SQL") {
		t.Fatalf("expected Markdown export to render view definition notice, got:\n%s", md)
	}

	// New baselines with view_definition_hash -> detect view SQL change!
	newL := storage.BaselinePayload{
		Engine: storage.EngineMSSQL,
		Objects: []storage.BaselineObject{{
			SchemaName: "dbo", Name: "v_sales", ObjectType: "view",
			ViewDefinitionHash: storage.ComputeViewDefinitionHash("SELECT id FROM dbo.orders WHERE active = 1"),
			Columns:            []storage.BaselineColumn{{Name: "id", DataType: "int"}},
		}},
	}
	newR := storage.BaselinePayload{
		Engine: storage.EngineMSSQL,
		Objects: []storage.BaselineObject{{
			SchemaName: "dbo", Name: "v_sales", ObjectType: "view",
			ViewDefinitionHash: storage.ComputeViewDefinitionHash("SELECT id FROM dbo.orders WHERE active = 0"),
			Columns:            []storage.BaselineColumn{{Name: "id", DataType: "int"}},
		}},
	}
	repNew := Compare(ref, newL, ref, newR, DiffOptions{})
	if repNew.Summary.ObjectsModified != 1 || len(repNew.Objects) != 1 || repNew.Objects[0].Reasons[0] != "view_definition_changed" {
		t.Fatalf("expected view_definition_changed diff, got summary=%+v objects=%+v", repNew.Summary, repNew.Objects)
	}
}

func TestPR5_B6_DatabaseScopePermissionIgnoresObjectName(t *testing.T) {
	left := storage.BaselinePayload{
		Engine: storage.EngineMSSQL,
		Permissions: []storage.BaselinePermission{
			{PrincipalName: "app_ro", PrincipalType: "SQL_USER", ScopeType: "DATABASE", ObjectName: "ERP_DESA", PermissionName: "CONNECT", State: "GRANT"},
		},
	}
	right := storage.BaselinePayload{
		Engine: storage.EngineMSSQL,
		Permissions: []storage.BaselinePermission{
			{PrincipalName: "app_ro", PrincipalType: "SQL_USER", ScopeType: "DATABASE", ObjectName: "ERP_PROD", PermissionName: "CONNECT", State: "GRANT"},
		},
	}
	rep := Compare(
		DiffSideRef{Engine: storage.EngineMSSQL, DatabaseName: "ERP_DESA"}, left,
		DiffSideRef{Engine: storage.EngineMSSQL, DatabaseName: "ERP_PROD"}, right,
		DiffOptions{IncludePermissions: true},
	)
	if rep.Summary.TotalChanges != 0 {
		t.Fatalf("expected 0 false permission diffs between DESA and PROD CONNECT, got %+v", rep.Permissions)
	}
}

func TestPR5_D21_PostgresCaseSensitiveDiff(t *testing.T) {
	left := storage.BaselinePayload{
		Engine: storage.EnginePostgres,
		Objects: []storage.BaselineObject{
			{SchemaName: "public", Name: "Orders", ObjectType: "table"},
			{SchemaName: "public", Name: "orders", ObjectType: "table"},
		},
	}
	right := storage.BaselinePayload{
		Engine: storage.EnginePostgres,
		Objects: []storage.BaselineObject{
			{SchemaName: "public", Name: "orders", ObjectType: "table"},
		},
	}
	ref := DiffSideRef{Engine: storage.EnginePostgres, DatabaseName: "shop"}
	rep := Compare(ref, left, ref, right, DiffOptions{})
	if rep.Summary.ObjectsRemoved != 1 || rep.Summary.ObjectsUnchanged != 1 {
		t.Fatalf("expected PG diff to distinguish Orders vs orders (1 removed, 1 unchanged), got summary=%+v objs=%+v", rep.Summary, rep.Objects)
	}
	if rep.Objects[0].Name != "Orders" {
		t.Fatalf("expected removed table 'Orders', got %q", rep.Objects[0].Name)
	}
}
