package app

import (
	"context"
	"testing"

	"tejonmap/internal/storage"
)

func TestSearchCatalogWithOptionsContainsVsExact(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-s", Name: "SRV-S", Engine: storage.EngineMSSQL, Host: "10.0.0.10", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db := storage.DatabaseRecord{ID: "db-s", ServerID: srv.ID, Name: "CoreERP", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db}})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-app", SchemaName: "dbo", Name: "App", ObjectType: "table"},
			{ID: "obj-subapp", SchemaName: "dbo", Name: "SubAppConfig", ObjectType: "table"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "obj-app", OrdinalPos: 1, Name: "app_id", DataType: "int", IsPK: true},
			{ID: "c2", ObjectID: "obj-subapp", OrdinalPos: 1, Name: "sub_app_id", DataType: "int"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-1", SchemaName: "dbo", Name: "sp_Exact", RoutineType: "procedure", Definition: "SELECT a.app_id FROM dbo.App a"},
			{ID: "rt-2", SchemaName: "dbo", Name: "sp_Partial", RoutineType: "procedure", Definition: "SELECT s.sub_app_id FROM dbo.SubAppConfig s"},
		},
	})
	_, _ = h.svc.UpsertAnnotation(UpsertAnnotationRequest{TargetKind: "object", TargetKey: "srv-s/CoreERP/dbo.App", Notes: "Usa app_id principal", Source: "human"})
	_, _ = h.svc.UpsertAnnotation(UpsertAnnotationRequest{TargetKind: "object", TargetKey: "srv-s/CoreERP/dbo.SubAppConfig", Notes: "Usa sub_app_id auxiliar", Source: "human"})

	containsRes, err := h.svc.SearchCatalogWithOptions(SearchCatalogRequest{Query: "app_id", MatchMode: "contains"})
	if err != nil {
		t.Fatalf("contains search: %v", err)
	}
	if len(containsRes.Columns) != 2 || len(containsRes.Routines) != 2 || len(containsRes.Annotations) != 2 {
		t.Fatalf("expected 2 hits per category in contains mode, got cols=%d rts=%d anns=%d",
			len(containsRes.Columns), len(containsRes.Routines), len(containsRes.Annotations))
	}

	exactRes, err := h.svc.SearchCatalogWithOptions(SearchCatalogRequest{Query: "app_id", MatchMode: "exact"})
	if err != nil {
		t.Fatalf("exact search: %v", err)
	}
	if exactRes.MatchMode != "exact" {
		t.Fatalf("expected match_mode=exact, got %q", exactRes.MatchMode)
	}
	if len(exactRes.Columns) != 1 || exactRes.Columns[0].ID != "c1" {
		t.Fatalf("expected only exact column c1, got %+v", exactRes.Columns)
	}
	if len(exactRes.Routines) != 1 || exactRes.Routines[0].ID != "rt-1" {
		t.Fatalf("expected only exact routine rt-1, got %+v", exactRes.Routines)
	}
	if len(exactRes.Annotations) != 1 || exactRes.Annotations[0].TargetKey != "srv-s/CoreERP/dbo.App" {
		t.Fatalf("expected only exact annotation, got %+v", exactRes.Annotations)
	}
}

func TestTraceColumnUsageResolvesFKsLookupsSharedColumnsAndRoutines(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	srv := storage.ServerRecord{ID: "srv-t", Name: "SRV-T", Engine: storage.EngineMSSQL, Host: "10.0.0.20", Port: 1433}
	_ = h.store.UpsertServer(ctx, srv)
	db1 := storage.DatabaseRecord{ID: "db-1", ServerID: srv.ID, Name: "CoreERP", Accessible: true}
	db2 := storage.DatabaseRecord{ID: "db-2", ServerID: srv.ID, Name: "AuditDB", Accessible: true}
	_ = h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{Databases: []storage.DatabaseRecord{db1, db2}})

	// Scenario: dbo.Registros has numeric column IdAplicacion with NO declared FK,
	// dbo.Aplicaciones has PK Id + Nombre/Descripcion (name match),
	// dbo.MaeSistemas has PK CodSis + NombreSistema (discovered via SP JOIN!),
	// dbo.Estados is linked via declared FK on IdEstado, and AuditDB.dbo.Eventos also has IdAplicacion.
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db1.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "o-reg", SchemaName: "dbo", Name: "Registros", ObjectType: "table", RowEstimate: 50000},
			{ID: "o-apps", SchemaName: "dbo", Name: "Aplicaciones", ObjectType: "table", RowEstimate: 25},
			{ID: "o-sis", SchemaName: "dbo", Name: "MaeSistemas", ObjectType: "table", RowEstimate: 12},
			{ID: "o-est", SchemaName: "dbo", Name: "Estados", ObjectType: "table", RowEstimate: 5},
			{ID: "o-det", SchemaName: "dbo", Name: "DetalleRegistros", ObjectType: "table", RowEstimate: 120000},
		},
		Columns: []storage.ColumnRecord{
			{ID: "cr-1", ObjectID: "o-reg", OrdinalPos: 1, Name: "IdRegistro", DataType: "int", IsPK: true},
			{ID: "cr-2", ObjectID: "o-reg", OrdinalPos: 2, Name: "IdAplicacion", DataType: "int", Description: "ID numerico de app"},
			{ID: "cr-3", ObjectID: "o-reg", OrdinalPos: 3, Name: "IdEstado", DataType: "int"},
			{ID: "ca-1", ObjectID: "o-apps", OrdinalPos: 1, Name: "Id", DataType: "int", IsPK: true},
			{ID: "ca-2", ObjectID: "o-apps", OrdinalPos: 2, Name: "Nombre", DataType: "nvarchar(100)"},
			{ID: "ca-3", ObjectID: "o-apps", OrdinalPos: 3, Name: "Descripcion", DataType: "nvarchar(255)"},
			{ID: "cs-1", ObjectID: "o-sis", OrdinalPos: 1, Name: "CodSis", DataType: "int", IsPK: true},
			{ID: "cs-2", ObjectID: "o-sis", OrdinalPos: 2, Name: "NombreSistema", DataType: "varchar(80)"},
			{ID: "ce-1", ObjectID: "o-est", OrdinalPos: 1, Name: "IdEstado", DataType: "int", IsPK: true},
			{ID: "ce-2", ObjectID: "o-est", OrdinalPos: 2, Name: "NombreEstado", DataType: "varchar(40)"},
			{ID: "cd-1", ObjectID: "o-det", OrdinalPos: 1, Name: "IdDetalle", DataType: "int", IsPK: true},
			{ID: "cd-2", ObjectID: "o-det", OrdinalPos: 2, Name: "IdAplicacion", DataType: "int"},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-est", ConstraintName: "FK_Reg_Estado", SrcObjectID: "o-reg", SrcColumn: "IdEstado", DstObjectID: "o-est", DstColumn: "IdEstado"},
		},
		Routines: []storage.RoutineRecord{
			{
				ID: "rt-join", SchemaName: "dbo", Name: "sp_ListarRegistros", RoutineType: "procedure",
				Definition: "CREATE PROC dbo.sp_ListarRegistros AS SELECT r.IdRegistro, s.NombreSistema, CASE WHEN r.IdAplicacion = 1 THEN 'Portal' END FROM dbo.Registros r INNER JOIN dbo.MaeSistemas s ON s.CodSis = r.IdAplicacion",
			},
		},
	})
	_ = h.store.ReplaceDatabaseSnapshot(ctx, db2.ID, storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "o-ev", SchemaName: "dbo", Name: "Eventos", ObjectType: "table"}},
		Columns:  []storage.ColumnRecord{{ID: "cev-1", ObjectID: "o-ev", OrdinalPos: 1, Name: "IdAplicacion", DataType: "int"}},
	})

	// 1. Trace IdAplicacion (no declared FK): must find MaeSistemas via routine_join AND Aplicaciones via table_name_match,
	// plus shared columns DetalleRegistros (same DB) & Eventos (other DB), plus sp_ListarRegistros!
	rep, err := h.svc.TraceColumnUsage("o-reg", "IdAplicacion")
	if err != nil {
		t.Fatalf("TraceColumnUsage IdAplicacion: %v", err)
	}
	if len(rep.LookupCandidates) < 2 {
		t.Fatalf("expected >= 2 lookup candidates (routine_join + table_name_match), got %+v", rep.LookupCandidates)
	}
	if rep.LookupCandidates[0].ObjectID != "o-sis" || rep.LookupCandidates[0].Reason != "routine_join" || len(rep.LookupCandidates[0].DescriptiveColumns) == 0 {
		t.Fatalf("expected MaeSistemas first via routine_join with descriptive cols, got %+v", rep.LookupCandidates[0])
	}
	foundApps := false
	for _, c := range rep.LookupCandidates {
		if c.ObjectID == "o-apps" && c.Reason == "table_name_match" && len(c.DescriptiveColumns) >= 2 {
			foundApps = true
		}
	}
	if !foundApps {
		t.Fatalf("expected Aplicaciones via table_name_match with Nombre/Descripcion, got %+v", rep.LookupCandidates)
	}
	if rep.TotalSharedColumns != 2 || len(rep.SharedColumns) != 2 || !rep.SharedColumns[0].SameDatabase || rep.SharedColumns[1].SameDatabase {
		t.Fatalf("expected 2 shared columns (same DB first), got total=%d %+v", rep.TotalSharedColumns, rep.SharedColumns)
	}
	if len(rep.RoutineHits) != 1 || !rep.RoutineHits[0].DirectTableMatch || !rep.RoutineHits[0].HasConditionalLogic {
		t.Fatalf("expected 1 direct routine hit with conditional logic, got %+v", rep.RoutineHits)
	}

	// 2. Trace IdEstado (declared FK): must report outgoing FK to dbo.Estados with NombreEstado descriptive column.
	repFK, err := h.svc.TraceColumnUsage("o-reg", "IdEstado")
	if err != nil {
		t.Fatalf("TraceColumnUsage IdEstado: %v", err)
	}
	if len(repFK.OutgoingFKs) != 1 || repFK.OutgoingFKs[0].ObjectID != "o-est" || len(repFK.OutgoingFKs[0].DescriptiveColumns) != 1 || repFK.OutgoingFKs[0].DescriptiveColumns[0] != "NombreEstado" {
		t.Fatalf("expected outgoing FK to Estados with NombreEstado, got %+v", repFK.OutgoingFKs)
	}
}
