package graph

import (
	"testing"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

func TestGraphLevelsAndCollapsedPartitions(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "srv-mssql", Name: "SQL-ERP", Engine: storage.EngineMSSQL, EngineVersion: "15.0.2000", LastAuditStatus: storage.AuditGreen},
		{ID: "srv-pg", Name: "PG-BI", Engine: storage.EnginePostgres, EngineVersion: "16.2", LastAuditStatus: storage.AuditGreen},
	}
	dbs := []storage.DatabaseRecord{
		{ID: "db-erp", ServerID: "srv-mssql", Name: "ERP", State: "ONLINE", Accessible: true},
		{ID: "db-bi", ServerID: "srv-pg", Name: "BI", State: "ONLINE", Accessible: true},
	}
	links := []storage.ExternalLinkRecord{
		{
			ID:               "lnk-pg",
			SourceServerID:   "srv-mssql",
			LinkType:         "linked_server",
			Name:             "LS_PG_BI",
			Provider:         "PGNP",
			TargetHost:       "10.0.0.20",
			TargetDB:         "BI",
			ResolvedServerID: "srv-pg",
		},
		{
			ID:             "lnk-dsn",
			SourceServerID: "srv-mssql",
			LinkType:       "linked_server",
			Name:           "LS_ODBC_LEGACY",
			Provider:       "MSDASQL",
			TargetRaw:      "DSN=LEGACY_APP",
		},
	}
	refs := []storage.CodeReferenceRecord{
		{
			ID:                        "ref-1",
			SourceDatabaseID:          "db-erp",
			SourceRoutineOrObjectName: "dbo.sp_sync_bi",
			SourceType:                "procedure",
			TargetServerRaw:           "LS_PG_BI",
			TargetDBRaw:               "BI",
			TargetSchemaRaw:           "public",
			TargetObjectRaw:           "ventas",
			RefKind:                   "openquery",
			ResolvedServerID:          "srv-pg",
			ResolvedDatabaseID:        "db-bi",
		},
	}
	bridges := []analyzer.SessionBridge{
		{
			ClientHost:    "APP-FACTURACION",
			ClientIP:      "10.1.2.50",
			AppName:       "FacturacionSvc",
			ServerIDs:     []string{"srv-mssql", "srv-pg"},
			TotalSessions: 6,
		},
	}

	// Level 1 with unmapped nodes + session bridges enabled.
	l1On := BuildLevel1(servers, dbs, links, refs, nil, bridges, GraphFilter{
		ShowSessionBridges: true,
		ShowUnmappedNodes:  true,
	})
	if l1On.Level != 1 {
		t.Fatalf("expected Level 1, got %d", l1On.Level)
	}
	nodeTypes := map[string]int{}
	for _, n := range l1On.Nodes {
		nodeTypes[n.Type]++
	}
	if nodeTypes["server"] != 2 || nodeTypes["unmapped"] != 1 || nodeTypes["session_bridge"] != 1 {
		t.Fatalf("unexpected Level 1 node counts: %+v (nodes=%+v)", nodeTypes, l1On.Nodes)
	}
	provCount := map[string]int{}
	for _, e := range l1On.Edges {
		if e.Provenance == "" {
			t.Fatalf("edge missing Provenance: %+v", e)
		}
		provCount[e.Provenance]++
	}
	if provCount["catalog"] < 2 || provCount["code"] != 1 || provCount["session"] != 2 {
		t.Fatalf("unexpected Level 1 edge provenances: %+v", provCount)
	}

	// Level 1 with unmapped nodes + session bridges toggled off.
	l1Off := BuildLevel1(servers, dbs, links, refs, nil, bridges, GraphFilter{
		ShowSessionBridges: false,
		ShowUnmappedNodes:  false,
	})
	if len(l1Off.Nodes) != 2 {
		t.Fatalf("expected only 2 server nodes when toggles off, got %d: %+v", len(l1Off.Nodes), l1Off.Nodes)
	}
	for _, e := range l1Off.Edges {
		if e.Provenance == "session" {
			t.Fatalf("did not expect session edge when ShowSessionBridges=false: %+v", e)
		}
	}

	// Manual link binding the unmapped link replaces unmapped node with manual edge.
	manuals := []storage.ManualLinkRecord{
		{
			ID:             "man-1",
			ExternalLinkID: "lnk-dsn",
			SourceServerID: "srv-mssql",
			TargetServerID: "srv-pg",
			Label:          "Manual ODBC link",
		},
	}
	l1Manual := BuildLevel1(servers, dbs, links, refs, manuals, nil, GraphFilter{
		ShowUnmappedNodes: true,
	})
	hasManual := false
	for _, n := range l1Manual.Nodes {
		if n.Type == "unmapped" {
			t.Fatalf("expected bound external link not to emit unmapped node, got %+v", n)
		}
	}
	for _, e := range l1Manual.Edges {
		if e.Provenance == "manual" {
			hasManual = true
		}
	}
	if !hasManual {
		t.Fatalf("expected manual provenance edge in Level 1")
	}

	// Level 2: DB dependencies and access.
	routines := []storage.RoutineRecord{
		{ID: "rt-1", DatabaseID: "db-erp", SchemaName: "dbo", Name: "sp_sync_bi", RoutineType: "procedure"},
	}
	principals := []storage.PrincipalRecord{
		{ID: "pr-1", ServerID: "srv-mssql", DatabaseID: "db-erp", Name: "app_erp", PrincipalType: "sql_user"},
	}
	perms := []storage.PermissionRecord{
		{ID: "pm-1", ServerID: "srv-mssql", DatabaseID: "db-erp", PrincipalID: "pr-1", ScopeType: "DATABASE", PermissionName: "SELECT", State: "GRANT"},
	}
	l2 := BuildLevel2(dbs[0], nil, routines, refs, principals, perms)
	if l2.Level != 2 || len(l2.Nodes) < 3 || len(l2.Edges) < 2 {
		t.Fatalf("unexpected Level 2 payload: %+v", l2)
	}
	for _, e := range l2.Edges {
		if e.Provenance == "" {
			t.Fatalf("Level 2 edge missing Provenance: %+v", e)
		}
	}

	// Level 3 ER: only selected table + 1-hop FK neighbors, child partitions collapsed.
	objects := []storage.DBObjectRecord{
		{ID: "obj-orders", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders", ObjectType: "table", RowEstimate: 50000},
		{ID: "obj-orders-p1", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders_2025", ObjectType: "table", ParentObjectID: "obj-orders", RowEstimate: 25000},
		{ID: "obj-orders-p2", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders_2026", ObjectType: "table", ParentObjectID: "obj-orders", RowEstimate: 25000},
		{ID: "obj-customers", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
		{ID: "obj-items", DatabaseID: "db-erp", SchemaName: "dbo", Name: "OrderItems", ObjectType: "table"},
		{ID: "obj-countries", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Countries", ObjectType: "table"},
		{ID: "obj-audit", DatabaseID: "db-erp", SchemaName: "dbo", Name: "AuditLog", ObjectType: "table"},
	}
	columns := []storage.ColumnRecord{
		{ID: "c1", ObjectID: "obj-orders", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		{ID: "c2", ObjectID: "obj-orders", OrdinalPos: 2, Name: "customer_id", DataType: "int"},
		{ID: "c3", ObjectID: "obj-customers", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		{ID: "c4", ObjectID: "obj-customers", OrdinalPos: 2, Name: "country_id", DataType: "int"},
		{ID: "c5", ObjectID: "obj-items", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		{ID: "c6", ObjectID: "obj-items", OrdinalPos: 2, Name: "order_id", DataType: "int"},
	}
	fks := []storage.ForeignKeyRecord{
		{ID: "fk-1", DatabaseID: "db-erp", ConstraintName: "FK_Orders_Customers", SrcObjectID: "obj-orders", SrcColumn: "customer_id", DstObjectID: "obj-customers", DstColumn: "id"},
		{ID: "fk-2", DatabaseID: "db-erp", ConstraintName: "FK_Items_Orders", SrcObjectID: "obj-items", SrcColumn: "order_id", DstObjectID: "obj-orders", DstColumn: "id"},
		{ID: "fk-3", DatabaseID: "db-erp", ConstraintName: "FK_Customers_Countries", SrcObjectID: "obj-customers", SrcColumn: "country_id", DstObjectID: "obj-countries", DstColumn: "id"},
	}

	l3 := BuildLevel3ER([]string{"obj-orders"}, objects, columns, fks)
	if l3.Level != 3 {
		t.Fatalf("expected Level 3, got %d", l3.Level)
	}
	if len(l3.Nodes) != 3 {
		t.Fatalf("expected exactly 3 nodes (Orders + Customers + OrderItems), got %d: %+v", len(l3.Nodes), l3.Nodes)
	}
	nodeIDs := map[string]GraphNode{}
	for _, n := range l3.Nodes {
		nodeIDs[n.ID] = n
	}
	for _, want := range []string{"obj-orders", "obj-customers", "obj-items"} {
		if _, ok := nodeIDs[want]; !ok {
			t.Fatalf("expected node %s in Level 3 ER", want)
		}
	}
	for _, forbid := range []string{"obj-orders-p1", "obj-orders-p2", "obj-countries", "obj-audit"} {
		if _, ok := nodeIDs[forbid]; ok {
			t.Fatalf("forbidden node %s appeared in Level 3 ER", forbid)
		}
	}
	if partCount, _ := nodeIDs["obj-orders"].Data["partition_count"].(int); partCount != 2 {
		t.Fatalf("expected partition_count=2 on collapsed parent Orders, got %v", nodeIDs["obj-orders"].Data["partition_count"])
	}
	if len(l3.Edges) != 2 {
		t.Fatalf("expected 2 FK edges in Level 3 ER, got %d: %+v", len(l3.Edges), l3.Edges)
	}
	for _, e := range l3.Edges {
		if e.Provenance != "catalog" {
			t.Fatalf("expected catalog provenance on FK edge, got %q", e.Provenance)
		}
	}

	// Selecting a child partition ID directly resolves to its parent table.
	l3FromChild := BuildLevel3ER([]string{"obj-orders-p1"}, objects, columns, fks)
	if len(l3FromChild.Nodes) != 3 || l3FromChild.Nodes[0].ID == "obj-orders-p1" {
		t.Fatalf("expected child partition selection to collapse to parent, got %+v", l3FromChild.Nodes)
	}

	// Engine filter on Level 1 restricts servers and cross-server edges.
	l1PGOnly := BuildLevel1(servers, dbs, links, refs, nil, bridges, GraphFilter{
		Engines:            []storage.EngineKind{storage.EnginePostgres},
		ShowSessionBridges: true,
		ShowUnmappedNodes:  true,
	})
	if len(l1PGOnly.Nodes) != 1 || l1PGOnly.Nodes[0].ID != "srv-pg" {
		t.Fatalf("expected only srv-pg with postgres engine filter, got %+v", l1PGOnly.Nodes)
	}
}

func TestBuildLevel2IncomingCrossDBReferenceNoFalseContains(t *testing.T) {
	dbERP := storage.DatabaseRecord{ID: "db-erp", ServerID: "srv-mssql", Name: "ERP"}
	objects := []storage.DBObjectRecord{
		{ID: "obj-orders", DatabaseID: "db-erp", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
	}
	refs := []storage.CodeReferenceRecord{
		{
			ID:                        "ref-incoming",
			SourceDatabaseID:          "db-bi",
			SourceRoutineOrObjectName: "public.fn_etl_sync",
			SourceType:                "function",
			TargetDBRaw:               "ERP",
			TargetSchemaRaw:           "dbo",
			TargetObjectRaw:           "Orders",
			RefKind:                   "3part",
			ResolvedDatabaseID:        "db-erp",
		},
	}

	l2 := BuildLevel2(dbERP, objects, nil, refs, nil, nil)

	var extSrcID string
	for _, n := range l2.Nodes {
		if n.Label == "public.fn_etl_sync" {
			extSrcID = n.ID
			break
		}
	}
	if extSrcID == "" {
		t.Fatalf("expected external source node for incoming ref, got nodes=%+v", l2.Nodes)
	}

	hasRefEdge := false
	for _, e := range l2.Edges {
		if e.Source == dbERP.ID && e.Target == extSrcID && e.Label == "contains" {
			t.Fatalf("incoming cross-DB routine must NOT have a 'contains' edge from focus db: %+v", e)
		}
		if e.Source == extSrcID && e.Target == "obj-orders" && e.Provenance == "code" {
			hasRefEdge = true
		}
	}
	if !hasRefEdge {
		t.Fatalf("expected code reference edge from %s to obj-orders, got edges=%+v", extSrcID, l2.Edges)
	}
}

func TestBuildLevel1ReportsAvailableOverlayCountsWhenDisabled(t *testing.T) {
	servers := []storage.ServerRecord{
		{ID: "srv-1", Name: "SQL01", Engine: storage.EngineMSSQL},
		{ID: "srv-2", Name: "PG01", Engine: storage.EnginePostgres},
	}
	links := []storage.ExternalLinkRecord{
		{ID: "lnk-unmapped-1", SourceServerID: "srv-1", Name: "EXT_A", LinkType: "linked_server", TargetRaw: "10.9.9.1"},
		{ID: "lnk-unmapped-2", SourceServerID: "srv-2", Name: "EXT_B", LinkType: "fdw", TargetRaw: "10.9.9.2"},
		{ID: "lnk-resolved", SourceServerID: "srv-1", Name: "TO_PG", LinkType: "linked_server", ResolvedServerID: "srv-2"},
	}
	bridges := []analyzer.SessionBridge{
		{ClientHost: "app-host-1", ClientIP: "10.1.1.5", AppName: "Portal", ServerIDs: []string{"srv-1", "srv-2"}, TotalSessions: 4},
	}

	hidden := BuildLevel1(servers, nil, links, nil, nil, bridges, GraphFilter{
		ShowUnmappedNodes:  false,
		ShowSessionBridges: false,
	})
	if hidden.AvailableUnmappedCount != 2 || hidden.AvailableSessionBridgeCount != 1 {
		t.Fatalf("expected available counts (2, 1) when disabled, got (%d, %d)", hidden.AvailableUnmappedCount, hidden.AvailableSessionBridgeCount)
	}
	for _, n := range hidden.Nodes {
		if n.Type == "unmapped" || n.Type == "session_bridge" {
			t.Fatalf("expected no unmapped/session_bridge nodes when toggles disabled, got %+v", n)
		}
	}

	shown := BuildLevel1(servers, nil, links, nil, nil, bridges, GraphFilter{
		ShowUnmappedNodes:  true,
		ShowSessionBridges: true,
	})
	if shown.AvailableUnmappedCount != 2 || shown.AvailableSessionBridgeCount != 1 {
		t.Fatalf("expected available counts (2, 1) when enabled, got (%d, %d)", shown.AvailableUnmappedCount, shown.AvailableSessionBridgeCount)
	}
	if len(shown.Nodes) != 5 {
		t.Fatalf("expected 5 nodes (2 servers + 2 unmapped + 1 bridge), got %d", len(shown.Nodes))
	}
}
