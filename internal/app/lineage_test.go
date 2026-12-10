package app

import (
	"context"
	"reflect"
	"testing"

	"tejonmap/internal/storage"
)

// A "sabana" master table: one procedure builds it from two tables, a nightly job runs that
// procedure through a wrapper, and it feeds a report table and another database.
func TestObjectLineageShowsWhatBuildsAndWhatItFeeds(t *testing.T) {
	h := newTestHarness(t)
	srv, err := h.svc.SaveServer(SaveServerRequest{Name: "SRV-DWH", Engine: storage.EngineMSSQL, Host: "10.1.1.9", AuthMode: storage.AuthSQL, Username: "ro"})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	ctx := context.Background()
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-dwh", ServerID: srv.ID, Name: "DWH", State: "ONLINE", Accessible: true},
			{ID: "db-stg", ServerID: srv.ID, Name: "Staging", State: "ONLINE", Accessible: true},
		},
		ExternalLinks: []storage.ExternalLinkRecord{{
			ID: "job-1", SourceServerID: srv.ID, LinkType: "job_step", Name: "Carga nocturna / Paso 1",
			TargetRaw: "EXEC dbo.usp_Nocturno", TargetDB: "DWH", MetadataJSON: `{"job_name":"Carga nocturna","step_id":1}`,
		}},
		Activity: []storage.ActivityStatRecord{
			{ID: "a1", Kind: "routine", DatabaseName: "DWH", SchemaName: "dbo", Name: "usp_CargaSabana", Enabled: true, RunCount: 24, WindowSeconds: 86400},
			{ID: "a2", Kind: "job", Name: "Carga nocturna", Enabled: true, RunCount: 30, FailCount: 2, WindowSeconds: 2592000, LastStatus: "failed", LastError: "Paso 1: Timeout expired"},
		},
		ActivityKinds: []string{"routine", "job"},
		ScannedAt:     "2026-12-10T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-dwh", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects: []storage.DBObjectRecord{
			{ID: "obj-sab", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "Sabana", ObjectType: "TABLE"},
			{ID: "obj-ven", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "Ventas", ObjectType: "TABLE"},
			{ID: "obj-cli", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "Clientes", ObjectType: "TABLE"},
			{ID: "obj-rep", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "Reporte", ObjectType: "TABLE"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-carga", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "usp_CargaSabana", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.usp_CargaSabana AS\nINSERT INTO dbo.Sabana (a, b)\nSELECT v.a, c.b FROM dbo.Ventas v JOIN Clientes c ON c.id = v.cliente_id"},
			{ID: "rt-noct", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "usp_Nocturno", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.usp_Nocturno AS EXEC dbo.usp_CargaSabana"},
			{ID: "rt-rep", DatabaseID: "db-dwh", SchemaName: "dbo", Name: "usp_Reporte", RoutineType: "PROCEDURE",
				Definition: "CREATE PROCEDURE dbo.usp_Reporte AS INSERT INTO dbo.Reporte SELECT * FROM dbo.Sabana"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot DWH: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-stg", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Routines: []storage.RoutineRecord{{ID: "rt-exp", DatabaseID: "db-stg", SchemaName: "dbo", Name: "usp_Exporta", RoutineType: "PROCEDURE",
			Definition: "CREATE PROCEDURE dbo.usp_Exporta AS SELECT * FROM DWH.dbo.Sabana"}},
		CodeReferences: []storage.CodeReferenceRecord{{ID: "ref-1", SourceDatabaseID: "db-stg", SourceRoutineOrObjectName: "dbo.usp_Exporta",
			SourceType: "PROCEDURE", TargetDBRaw: "DWH", TargetSchemaRaw: "dbo", TargetObjectRaw: "Sabana", RefKind: "3part"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot Staging: %v", err)
	}

	lin, err := h.svc.GetObjectLineage("obj-sab")
	if err != nil {
		t.Fatalf("GetObjectLineage: %v", err)
	}
	if !lin.RoutineStatsCaptured || !lin.JobStatsCaptured {
		t.Fatalf("expected captured stats flags, got %+v", lin)
	}
	if len(lin.Writers) != 1 || lin.Writers[0].Name != "usp_CargaSabana" {
		t.Fatalf("expected usp_CargaSabana as the only writer, got %+v", lin.Writers)
	}
	w := lin.Writers[0]
	if !reflect.DeepEqual(w.Reads, []string{"dbo.Clientes", "dbo.Ventas"}) || len(w.Writes) != 0 {
		t.Fatalf("writer sources: reads=%v writes=%v", w.Reads, w.Writes)
	}
	if w.Activity == nil || w.Activity.RunCount != 24 {
		t.Fatalf("writer activity missing: %+v", w.Activity)
	}
	if !reflect.DeepEqual(w.CalledBy, []string{"dbo.usp_Nocturno"}) {
		t.Fatalf("writer callers: %v", w.CalledBy)
	}
	if len(w.Jobs) != 1 || w.Jobs[0].Name != "Carga nocturna" || w.Jobs[0].Via != "dbo.usp_Nocturno" || w.Jobs[0].Activity == nil || w.Jobs[0].Activity.FailCount != 2 {
		t.Fatalf("writer jobs: %+v", w.Jobs)
	}
	if len(lin.Readers) != 2 {
		t.Fatalf("expected two readers, got %+v", lin.Readers)
	}
	byName := map[string]LineageRoutine{}
	for _, r := range lin.Readers {
		byName[r.Name] = r
	}
	if rep := byName["usp_Reporte"]; !reflect.DeepEqual(rep.Writes, []string{"dbo.Reporte"}) || rep.DatabaseName != "DWH" {
		t.Fatalf("report reader: %+v", rep)
	}
	if exp := byName["usp_Exporta"]; exp.DatabaseName != "Staging" || !reflect.DeepEqual(exp.External, []string{"DWH.dbo.Sabana"}) {
		t.Fatalf("cross-database reader: %+v", exp)
	}

	rl, err := h.svc.GetRoutineLineage("rt-carga")
	if err != nil || !reflect.DeepEqual(rl.Writes, []string{"dbo.Sabana"}) || !reflect.DeepEqual(rl.Reads, []string{"dbo.Clientes", "dbo.Ventas"}) {
		t.Fatalf("GetRoutineLineage: err=%v lineage=%+v", err, rl)
	}
	act, err := h.svc.GetServerActivity(srv.ID)
	if err != nil || len(act.Stats) != 2 || act.Stats[0].Kind != "job" || act.Stats[0].LastError != "Paso 1: Timeout expired" || act.JobCapturedAt == "" {
		t.Fatalf("GetServerActivity: err=%v activity=%+v", err, act)
	}
}
