package app

import (
	"context"
	"strings"
	"testing"

	"tejonmap/internal/ai"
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

	// 5. PreviewAIContext with IncludeInferredRelations=true renders inferred & join sections for selected items.
	expRes, err := h.svc.PreviewAIContext(exporter.ExportRequest{
		ObjectIDs:                []string{ids["marcas"], ids["personas"], ids["turnos"]},
		RoutineIDs:               []string{ids["rtGen"]},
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

func TestPreviewAndInferAIContextNoUnselectedRoutineLeakF10(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{
		ID:     "srv-hr",
		Name:   "srv-hr-01",
		Engine: storage.EngineMSSQL,
		Host:   "10.40.1.10",
		Port:   1433,
	}
	if err := h.store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	db := storage.DatabaseRecord{
		ID:         "db-hr",
		ServerID:   srv.ID,
		Name:       "HR",
		State:      "ONLINE",
		Accessible: true,
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{db},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	objs := []storage.DBObjectRecord{
		{ID: "o-emp", DatabaseID: db.ID, SchemaName: "dbo", Name: "Employees", ObjectType: "table"},
		{ID: "o-sal", DatabaseID: db.ID, SchemaName: "dbo", Name: "Salaries", ObjectType: "table"},
	}
	cols := []storage.ColumnRecord{
		{ID: "c-e1", ObjectID: "o-emp", OrdinalPos: 1, Name: "emp_id", DataType: "int", IsPK: true},
		{ID: "c-e2", ObjectID: "o-emp", OrdinalPos: 2, Name: "login", DataType: "varchar(60)"},
		{ID: "c-s1", ObjectID: "o-sal", OrdinalPos: 1, Name: "sal_id", DataType: "int", IsPK: true},
		{ID: "c-s2", ObjectID: "o-sal", OrdinalPos: 2, Name: "emp_ref", DataType: "int"},
		{ID: "c-s3", ObjectID: "o-sal", OrdinalPos: 3, Name: "amount", DataType: "int"},
		{ID: "c-s4", ObjectID: "o-sal", OrdinalPos: 4, Name: "note", DataType: "varchar(100)"},
	}
	routines := []storage.RoutineRecord{
		{
			ID:          "rt-secret",
			DatabaseID:  db.ID,
			SchemaName:  "dbo",
			Name:        "proc_hr_salary_secret",
			RoutineType: "procedure",
			Definition:  "CREATE PROC dbo.proc_hr_salary_secret AS SELECT * FROM dbo.Employees e JOIN dbo.Salaries s ON e.emp_id = s.emp_ref AND e.login = 'ceo-ana-garcia' AND s.note = 'salary 250000' AND s.amount >= 250000",
		},
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  objs,
		Columns:  cols,
		Routines: routines,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := h.store.SaveSavedQuery(ctx, storage.SavedQueryRecord{
		ID:           "sq-secret",
		ServerID:     srv.ID,
		DatabaseID:   db.ID,
		DatabaseName: db.Name,
		Title:        "Secret Exec Audit",
		SQLText:      "SELECT * FROM dbo.Employees e JOIN dbo.Salaries s ON e.emp_id = s.emp_ref AND e.login = 'secret-query-lit'",
	}); err != nil {
		t.Fatalf("SaveSavedQuery: %v", err)
	}

	// 1. With unselected routine & saved query, NO format (full or summary) may leak name or literals.
	leaks := []string{"proc_hr_salary_secret", "ceo-ana-garcia", "salary 250000", "250000", "Secret Exec Audit", "secret-query-lit"}
	formats := []exporter.ExportFormat{
		exporter.FormatMarkdown,
		exporter.FormatMSchema,
		exporter.FormatJSON,
		exporter.FormatMermaid,
	}
	for _, fmtKind := range formats {
		for _, mode := range []string{exporter.RoutineModeFull, exporter.RoutineModeSummary} {
			res, err := h.svc.PreviewAIContext(exporter.ExportRequest{
				ObjectIDs:                []string{"o-emp", "o-sal"},
				Format:                   fmtKind,
				RoutineMode:              mode,
				IncludeInferredRelations: true,
				RedactHosts:              true,
			})
			if err != nil {
				t.Fatalf("PreviewAIContext(%s/%s): %v", fmtKind, mode, err)
			}
			for _, bad := range leaks {
				if strings.Contains(res.Content, bad) {
					t.Fatalf("F10 %s/%s leaked %q from unselected routine/query:\n%s", fmtKind, mode, bad, res.Content)
				}
			}
		}
	}

	// 2. InferDescriptionsWithAI must also never receive unselected routine name or literals.
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "custom",
		BaseURL:    "http://127.0.0.1:11434/v1",
		Model:      "local-model",
	}, "test-key"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}
	var inferPayload string
	h.svc.setAIInferFunc(func(_ context.Context, _ ai.ProviderConfig, _ string, contextPayload string) ([]ai.AnnotationDraft, error) {
		inferPayload = contextPayload
		return nil, nil
	})
	if _, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{
		ObjectIDs:                []string{"o-emp", "o-sal"},
		Format:                   exporter.FormatMarkdown,
		RoutineMode:              exporter.RoutineModeSummary,
		IncludeInferredRelations: true,
		RedactHosts:              true,
	}); err != nil {
		t.Fatalf("InferDescriptionsWithAI: %v", err)
	}
	for _, bad := range leaks {
		if strings.Contains(inferPayload, bad) {
			t.Fatalf("F10 InferDescriptionsWithAI leaked %q:\n%s", bad, inferPayload)
		}
	}

	// 3. When the routine IS explicitly selected in summary mode, its JOIN snippet must neutralize literals to '?'.
	selRes, err := h.svc.PreviewAIContext(exporter.ExportRequest{
		ObjectIDs:                []string{"o-emp", "o-sal"},
		RoutineIDs:               []string{"rt-secret"},
		Format:                   exporter.FormatMarkdown,
		RoutineMode:              exporter.RoutineModeSummary,
		IncludeInferredRelations: true,
		RedactHosts:              true,
	})
	if err != nil {
		t.Fatalf("PreviewAIContext(selected summary): %v", err)
	}
	for _, bad := range []string{"ceo-ana-garcia", "salary 250000", "250000"} {
		if strings.Contains(selRes.Content, bad) {
			t.Fatalf("F10 selected summary mode leaked literal %q:\n%s", bad, selRes.Content)
		}
	}
	if !strings.Contains(selRes.Content, "JOIN dbo.Salaries") || !strings.Contains(selRes.Content, "= ?") {
		t.Fatalf("F10 expected neutralized JOIN pattern when routine is selected, got:\n%s", selRes.Content)
	}
}
