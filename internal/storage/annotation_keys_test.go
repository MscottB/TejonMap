package storage

import "testing"

func TestAnnotationKeyBuildersAndParse(t *testing.T) {
	if got := AnnotationKeyServer(" srv-1 "); got != "srv-1" {
		t.Fatalf("server key = %q", got)
	}
	if got := AnnotationKeyDatabase("srv-1", "CoreERP"); got != "srv-1/CoreERP" {
		t.Fatalf("database key = %q", got)
	}
	if got := AnnotationKeyObject("srv-1", "CoreERP", "dbo", "Orders"); got != "srv-1/CoreERP/dbo.Orders" {
		t.Fatalf("object key = %q", got)
	}
	if got := AnnotationKeyObject("srv-1", "CoreERP", "", "Orders"); got != "srv-1/CoreERP/Orders" {
		t.Fatalf("schemaless object key = %q", got)
	}
	if got := AnnotationKeyColumn("srv-1", "CoreERP", "dbo", "Orders", "Status"); got != "srv-1/CoreERP/dbo.Orders.Status" {
		t.Fatalf("column key = %q", got)
	}
	if got := AnnotationKeyRoutine("srv-1", "CoreERP", "dbo", "sp_Close"); got != "srv-1/CoreERP/dbo.sp_Close" {
		t.Fatalf("routine key = %q", got)
	}
	if got := AnnotationKeyPrincipal("srv-1", "", "app_ventas"); got != "srv-1/_server/app_ventas" {
		t.Fatalf("server principal key = %q", got)
	}
	if got := AnnotationKeyPrincipal("srv-1", "CoreERP", "svc_reportes"); got != "srv-1/CoreERP/svc_reportes" {
		t.Fatalf("db principal key = %q", got)
	}
	if got := AnnotationKeyPrincipal("srv-1", "", ""); got != "" {
		t.Fatalf("expected empty principal key when name missing, got %q", got)
	}
	if got := AnnotationKeyColumn("srv-1", "", "dbo", "Orders", "Status"); got != "" {
		t.Fatalf("expected empty key when db missing, got %q", got)
	}

	cases := []struct {
		kind   string
		key    string
		wantOK bool
		srv    string
		db     string
		schema string
		obj    string
		col    string
	}{
		{kind: "server", key: "srv-1", wantOK: true, srv: "srv-1"},
		{kind: "database", key: "srv-1/CoreERP", wantOK: true, srv: "srv-1", db: "CoreERP"},
		{kind: "object", key: "srv-1/CoreERP/dbo.Orders", wantOK: true, srv: "srv-1", db: "CoreERP", schema: "dbo", obj: "Orders"},
		{kind: "object", key: "srv-1/CoreERP/Orders", wantOK: true, srv: "srv-1", db: "CoreERP", schema: "", obj: "Orders"},
		{kind: "column", key: "srv-1/CoreERP/dbo.Orders.Status", wantOK: true, srv: "srv-1", db: "CoreERP", schema: "dbo", obj: "Orders", col: "Status"},
		{kind: "routine", key: "srv-1/CoreERP/dbo.sp_Close", wantOK: true, srv: "srv-1", db: "CoreERP", schema: "dbo", obj: "sp_Close"},
		{kind: "principal", key: "srv-1/_server/app_ventas", wantOK: true, srv: "srv-1", db: "", obj: "app_ventas"},
		{kind: "principal", key: "srv-1/CoreERP/svc_reportes", wantOK: true, srv: "srv-1", db: "CoreERP", obj: "svc_reportes"},
		{kind: "principal", key: "srv-1/app_ventas", wantOK: false},
		// Server-less legacy keys must NOT parse as scoped canonical keys.
		{kind: "object", key: "CoreERP/dbo.Orders", wantOK: false},
		{kind: "object", key: "dbo.Orders", wantOK: false},
		{kind: "database", key: "CoreERP", wantOK: false},
		{kind: "column", key: "srv-1/CoreERP/Orders", wantOK: false},
	}

	for _, tc := range cases {
		parsed, ok := ParseAnnotationKey(tc.kind, tc.key)
		if ok != tc.wantOK {
			t.Fatalf("ParseAnnotationKey(%q, %q) ok=%v, want %v", tc.kind, tc.key, ok, tc.wantOK)
		}
		if !tc.wantOK {
			continue
		}
		if parsed.ServerID != tc.srv || parsed.DatabaseName != tc.db || parsed.SchemaName != tc.schema ||
			parsed.ObjectOrRoutine != tc.obj || parsed.ColumnName != tc.col {
			t.Fatalf("ParseAnnotationKey(%q, %q) = %+v, want (%q,%q,%q,%q,%q)",
				tc.kind, tc.key, parsed, tc.srv, tc.db, tc.schema, tc.obj, tc.col)
		}
	}
}
