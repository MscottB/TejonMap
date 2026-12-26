package app

import (
	"context"
	"testing"

	"tejonmap/internal/storage"
)

func TestPR6CascadeG30SetNocountOnAndG31PostgresCaseAndDollarBody(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	// 1. G30 SQL Server: SET NOCOUNT ON followed by UPDATE dbo.Orders without semicolon.
	msSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-MS-G30", Engine: storage.EngineMSSQL, Host: "10.9.9.10", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer mssql: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, msSrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-ms-g30", ServerID: msSrv.ID, Name: "ERP", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta mssql: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-ms-g30", storage.DatabaseSnapshot{
		ServerID: msSrv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-ms-orders", DatabaseID: "db-ms-g30", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-ms-upd", DatabaseID: "db-ms-g30", SchemaName: "dbo", Name: "sp_UpdateOrders", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.sp_UpdateOrders AS BEGIN\nSET NOCOUNT ON\nUPDATE dbo.Orders SET Status = 1 WHERE Id = 1\nEND",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot mssql: %v", err)
	}

	// Upstream from Orders (WritesOnly=true) must include sp_UpdateOrders with edgeKind="writes".
	upMS, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-ms-orders", Direction: "upstream", MaxDepth: 2, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade upstream mssql: %v", err)
	}
	foundUpWrite := false
	for _, e := range upMS.Edges {
		if e.Source == "rt:rt-ms-upd" && e.Target == "obj:obj-ms-orders" && e.EdgeKind == "writes" {
			foundUpWrite = true
		}
	}
	if !foundUpWrite {
		t.Fatalf("G30: expected upstream WRITE edge rt:rt-ms-upd -> obj:obj-ms-orders, got edges=%+v", upMS.Edges)
	}

	// Downstream from sp_UpdateOrders (WritesOnly=true) must include Orders with edgeKind="writes".
	downMS, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "rt-ms-upd", Direction: "downstream", MaxDepth: 2, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade downstream mssql: %v", err)
	}
	foundDownWrite := false
	for _, e := range downMS.Edges {
		if e.Source == "rt:rt-ms-upd" && e.Target == "obj:obj-ms-orders" && e.EdgeKind == "writes" {
			foundDownWrite = true
		}
	}
	if !foundDownWrite {
		t.Fatalf("G30: expected downstream WRITE edge rt:rt-ms-upd -> obj:obj-ms-orders, got edges=%+v", downMS.Edges)
	}

	// 2. G31 PostgreSQL: $function$ body updating quoted "Orders" must NOT match lowercase orders.
	pgSrv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-PG-G31", Engine: storage.EnginePostgres, Host: "10.9.9.11", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer postgres: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, pgSrv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-pg-g31", ServerID: pgSrv.ID, Name: "erp", State: "ONLINE", Accessible: true},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta postgres: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-pg-g31", storage.DatabaseSnapshot{
		ServerID: pgSrv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-pg-Orders", DatabaseID: "db-pg-g31", SchemaName: "public", Name: "Orders", ObjectType: "TABLE"},
			{ID: "obj-pg-orders", DatabaseID: "db-pg-g31", SchemaName: "public", Name: "orders", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-pg-fn", DatabaseID: "db-pg-g31", SchemaName: "public", Name: "fn_upd_orders", RoutineType: "FUNCTION",
				Definition: "CREATE OR REPLACE FUNCTION public.fn_upd_orders() RETURNS void LANGUAGE plpgsql AS $function$\nBEGIN\nUPDATE \"Orders\" SET status = 1;\nEND;\n$function$",
			},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot postgres: %v", err)
	}

	downPG, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "routine", RootID: "rt-pg-fn", Direction: "downstream", MaxDepth: 2, WritesOnly: true,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade downstream postgres: %v", err)
	}
	foundQuotedWrite := false
	for _, e := range downPG.Edges {
		if e.Target == "obj:obj-pg-Orders" && e.EdgeKind == "writes" {
			foundQuotedWrite = true
		}
		if e.Target == "obj:obj-pg-orders" {
			t.Fatalf("G31: quoted \"Orders\" update must NOT match lowercase public.orders: edges=%+v", downPG.Edges)
		}
	}
	if !foundQuotedWrite {
		t.Fatalf("G31: expected downstream WRITE edge to public.\"Orders\", got edges=%+v", downPG.Edges)
	}

	upPGLow, err := h.svc.GetExecutionCascade(CascadeRequest{
		RootKind: "object", RootID: "obj-pg-orders", Direction: "upstream", MaxDepth: 2, WritesOnly: false,
	})
	if err != nil {
		t.Fatalf("GetExecutionCascade upstream lowercase postgres: %v", err)
	}
	for _, e := range upPGLow.Edges {
		if e.Source == "rt:rt-pg-fn" {
			t.Fatalf("G31: upstream of lowercase public.orders must NOT include rt:rt-pg-fn: edges=%+v", upPGLow.Edges)
		}
	}
}
