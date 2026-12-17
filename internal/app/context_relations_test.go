package app

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

func seedContextRelationsTestDB(t *testing.T, withFK bool) (*testHarness, string, map[string]string) {
	t.Helper()
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{
		ID:     "srv-pacs",
		Name:   "srv-pacs-01",
		Engine: storage.EngineMSSQL,
		Host:   "10.18.18.147",
		Port:   1433,
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	db := storage.DatabaseRecord{
		ID:         "db-pacs",
		ServerID:   srv.ID,
		Name:       "PACS",
		State:      "ONLINE",
		Accessible: true,
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{db},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	objs := []storage.DBObjectRecord{
		{ID: "o-marcas", DatabaseID: db.ID, SchemaName: "dbo", Name: "Marcas", ObjectType: "table"},
		{ID: "o-personas", DatabaseID: db.ID, SchemaName: "dbo", Name: "Personas", ObjectType: "table"},
		{ID: "o-casinos", DatabaseID: db.ID, SchemaName: "dbo", Name: "Casinos", ObjectType: "table"},
		{ID: "o-turnos", DatabaseID: db.ID, SchemaName: "dbo", Name: "Turnos", ObjectType: "table"},
		{ID: "o-detalle", DatabaseID: db.ID, SchemaName: "dbo", Name: "MarcasDetalle", ObjectType: "table"},
	}
	cols := []storage.ColumnRecord{
		{ID: "c1", ObjectID: "o-marcas", OrdinalPos: 1, Name: "id_marca", DataType: "int", IsPK: true},
		{ID: "c2", ObjectID: "o-marcas", OrdinalPos: 2, Name: "id_persona", DataType: "int"},
		{ID: "c3", ObjectID: "o-marcas", OrdinalPos: 3, Name: "cod_casino", DataType: "varchar(10)"},
		{ID: "c4", ObjectID: "o-marcas", OrdinalPos: 4, Name: "id_turno", DataType: "int"},
		{ID: "c5", ObjectID: "o-personas", OrdinalPos: 1, Name: "id_persona", DataType: "int", IsPK: true},
		{ID: "c6", ObjectID: "o-casinos", OrdinalPos: 1, Name: "cod_casino", DataType: "varchar(10)", IsPK: true},
		{ID: "c7", ObjectID: "o-turnos", OrdinalPos: 1, Name: "id_turno", DataType: "int", IsPK: true},
		{ID: "c8", ObjectID: "o-detalle", OrdinalPos: 1, Name: "id_det", DataType: "int", IsPK: true},
		{ID: "c9", ObjectID: "o-detalle", OrdinalPos: 2, Name: "id_marca", DataType: "int"},
	}
	var fks []storage.ForeignKeyRecord
	if withFK {
		fks = []storage.ForeignKeyRecord{
			{ID: "fk-1", DatabaseID: db.ID, ConstraintName: "FK_Marcas_Personas", SrcObjectID: "o-marcas", SrcColumn: "id_persona", DstObjectID: "o-personas", DstColumn: "id_persona"},
			{ID: "fk-2", DatabaseID: db.ID, ConstraintName: "FK_Detalle_Marcas", SrcObjectID: "o-detalle", SrcColumn: "id_marca", DstObjectID: "o-marcas", DstColumn: "id_marca"},
		}
	}
	routines := []storage.RoutineRecord{
		{
			ID: "rt-gen", DatabaseID: db.ID, SchemaName: "dbo", Name: "sp_Genera_Marcas", RoutineType: "procedure",
			Definition: "CREATE PROC dbo.sp_Genera_Marcas AS BEGIN INSERT INTO dbo.Marcas SELECT m.id_persona FROM dbo.Marcas m JOIN dbo.Personas p ON m.id_persona = p.id_persona; EXEC dbo.sp_Helper_Turno; END",
		},
		{
			ID: "rt-helper", DatabaseID: db.ID, SchemaName: "dbo", Name: "sp_Helper_Turno", RoutineType: "procedure",
			Definition: "CREATE PROC dbo.sp_Helper_Turno AS SELECT * FROM dbo.Turnos",
		},
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID:    srv.ID,
		Objects:     objs,
		Columns:     cols,
		ForeignKeys: fks,
		Routines:    routines,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := h.store.SaveSavedQuery(ctx, storage.SavedQueryRecord{
		ID:           "sq-casinos",
		ServerID:     srv.ID,
		DatabaseID:   db.ID,
		DatabaseName: db.Name,
		Title:        "Marcas por casino",
		SQLText:      "SELECT m.id_marca, c.cod_casino FROM dbo.Marcas m JOIN dbo.Casinos c ON m.cod_casino = c.cod_casino",
	}); err != nil {
		t.Fatalf("SaveSavedQuery: %v", err)
	}

	return h, db.ID, map[string]string{
		"srv":      srv.ID,
		"marcas":   "o-marcas",
		"personas": "o-personas",
		"casinos":  "o-casinos",
		"turnos":   "o-turnos",
		"detalle":  "o-detalle",
		"rtGen":    "rt-gen",
		"rtHelper": "rt-helper",
		"sq":       "sq-casinos",
	}
}

func TestDiscoverContextRelationsZeroFKConfirmAndDismiss(t *testing.T) {
	h, _, ids := seedContextRelationsTestDB(t, false)

	// 1. Starting from a table with ZERO FKs discovers routine_join, query_join, pk_match, routines, and saved queries.
	res, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{
		ObjectIDs: []string{ids["marcas"]},
	})
	if err != nil {
		t.Fatalf("DiscoverContextRelations(marcas): %v", err)
	}
	groupByTable := make(map[string]string)
	for _, tbl := range res.RelatedTables {
		groupByTable[tbl.ID] = tbl.Group
	}
	if groupByTable[ids["personas"]] != "routine_join" {
		t.Fatalf("expected personas via routine_join, got %+v", res.RelatedTables)
	}
	if groupByTable[ids["casinos"]] != "query_join" {
		t.Fatalf("expected casinos via query_join, got %+v", res.RelatedTables)
	}
	if groupByTable[ids["turnos"]] != "pk_match" {
		t.Fatalf("expected turnos via pk_match, got %+v", res.RelatedTables)
	}
	if len(res.RelatedRoutines) == 0 || res.RelatedRoutines[0].ID != ids["rtGen"] {
		t.Fatalf("expected sp_Genera_Marcas in RelatedRoutines, got %+v", res.RelatedRoutines)
	}
	if len(res.RelatedQueries) != 1 || res.RelatedQueries[0].ID != ids["sq"] {
		t.Fatalf("expected saved query in RelatedQueries, got %+v", res.RelatedQueries)
	}

	// 2. Starting ONLY from a routine discovers missing routine tables AND called routines!
	rtRes, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{
		RoutineIDs: []string{ids["rtGen"]},
	})
	if err != nil {
		t.Fatalf("DiscoverContextRelations(rtGen): %v", err)
	}
	if len(rtRes.MissingRoutineTables) < 2 {
		t.Fatalf("expected missing routine tables (Marcas + Personas), got %+v", rtRes.MissingRoutineTables)
	}
	foundHelper := false
	for _, rr := range rtRes.RelatedRoutines {
		if rr.ID == ids["rtHelper"] && rr.Reason == "called_by_routine" {
			foundHelper = true
		}
	}
	if !foundHelper {
		t.Fatalf("expected called routine sp_Helper_Turno, got %+v", rtRes.RelatedRoutines)
	}

	// 3. Confirm inferred relation as persistent virtual FK and verify PreviewAIContext exports it.
	var turnosEdge *ContextRelationEdge
	for i := range res.Relations {
		if res.Relations[i].DstObjectID == ids["turnos"] {
			turnosEdge = &res.Relations[i]
			break
		}
	}
	if turnosEdge == nil {
		t.Fatalf("expected inferred edge to Turnos in %+v", res.Relations)
	}
	dep, err := h.svc.ConfirmVirtualRelation(VirtualRelationRequest{
		RelationKey:   turnosEdge.Key,
		ServerID:      ids["srv"],
		DatabaseName:  "PACS",
		SrcObjectName: turnosEdge.SrcObjectName,
		SrcColumn:     turnosEdge.SrcColumn,
		DstObjectName: turnosEdge.DstObjectName,
		DstColumn:     turnosEdge.DstColumn,
		Notes:         "Relación confirmada de turno",
	})
	if err != nil {
		t.Fatalf("ConfirmVirtualRelation: %v", err)
	}

	afterConfirm, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{
		ObjectIDs: []string{ids["marcas"]},
	})
	if err != nil {
		t.Fatalf("DiscoverContextRelations after confirm: %v", err)
	}
	confirmedTurnos := false
	for _, e := range afterConfirm.Relations {
		if e.DstObjectID == ids["turnos"] && e.Confirmed && e.Source == "virtual" && e.DependencyID == dep.ID {
			confirmedTurnos = true
		}
	}
	if !confirmedTurnos {
		t.Fatalf("expected confirmed virtual edge for Turnos, got %+v", afterConfirm.Relations)
	}

	// 4. Dismiss an inferred relation and verify it disappears, then reset restores it.
	var casinosKey string
	for _, e := range afterConfirm.Relations {
		if e.DstObjectID == ids["casinos"] {
			casinosKey = e.Key
			break
		}
	}
	if err := h.svc.DismissInferredRelation(casinosKey); err != nil {
		t.Fatalf("DismissInferredRelation: %v", err)
	}
	afterDismiss, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{
		ObjectIDs: []string{ids["marcas"]},
	})
	if err != nil {
		t.Fatalf("DiscoverContextRelations after dismiss: %v", err)
	}
	if afterDismiss.DismissedCount != 1 {
		t.Fatalf("expected DismissedCount=1, got %d", afterDismiss.DismissedCount)
	}
	for _, e := range afterDismiss.Relations {
		if e.DstObjectID == ids["casinos"] {
			t.Fatalf("dismissed casinos edge should not appear")
		}
	}
	if err := h.svc.ResetDismissedRelations(); err != nil {
		t.Fatalf("ResetDismissedRelations: %v", err)
	}

	// 5. PreviewAIContext with IncludeInferredRelations=true renders inferred & join sections.
	expRes, err := h.svc.PreviewAIContext(exporter.ExportRequest{
		ObjectIDs:                []string{ids["marcas"], ids["personas"], ids["turnos"]},
		Format:                   exporter.FormatMarkdown,
		IncludeInferredRelations: true,
	})
	if err != nil {
		t.Fatalf("PreviewAIContext: %v", err)
	}
	for _, want := range []string{
		"## Inferred & Virtual Relationships (No Declared FK)",
		"Relación confirmada de turno",
		"## Common Join Patterns (from SPs & Saved Queries)",
		"JOIN dbo.Personas",
	} {
		if !strings.Contains(expRes.Content, want) {
			t.Errorf("PreviewAIContext missing %q in:\n%s", want, expRes.Content)
		}
	}
}

func TestDiscoverContextRelationsNormalFKDirection(t *testing.T) {
	h, _, ids := seedContextRelationsTestDB(t, true)
	res, err := h.svc.DiscoverContextRelations(ContextRelationDiscoveryRequest{
		ObjectIDs: []string{ids["marcas"]},
	})
	if err != nil {
		t.Fatalf("DiscoverContextRelations(with FK): %v", err)
	}
	groupByTable := make(map[string]string)
	for _, tbl := range res.RelatedTables {
		groupByTable[tbl.ID] = tbl.Group
	}
	if groupByTable[ids["personas"]] != "fk_parent" {
		t.Fatalf("expected personas as fk_parent, got %q", groupByTable[ids["personas"]])
	}
	if groupByTable[ids["detalle"]] != "fk_child" {
		t.Fatalf("expected detalle as fk_child, got %q", groupByTable[ids["detalle"]])
	}
}
