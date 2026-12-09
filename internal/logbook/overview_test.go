package logbook

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"tejonmap/internal/storage"
)

func TestOverviewReturnsAllWorkspaceDatabasesAndSmartDefault(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "Alpha-SQL", Engine: storage.EngineMSSQL},
			{ID: "srv-2", Name: "Beta-PG", Engine: storage.EnginePostgres},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "EmptyA", State: "ONLINE", Accessible: true},
			{ID: "db-2", ServerID: "srv-2", Name: "CatalogedDB", State: "ONLINE", Accessible: true},
			{ID: "db-3", ServerID: "srv-1", Name: "EmptyB", State: "ONLINE", Accessible: true},
		},
		Objects: []storage.DBObjectRecord{
			{ID: "obj-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "BareTable", ObjectType: "table"},
			{ID: "obj-2", DatabaseID: "db-2", SchemaName: "public", Name: "Orders", ObjectType: "table"},
			{ID: "obj-3", DatabaseID: "db-3", SchemaName: "dbo", Name: "OtherBare", ObjectType: "table"},
		},
		Annotations: []storage.AnnotationRecord{
			{
				ID:         "ann-db2-orders",
				TargetKind: "object",
				TargetKey:  storage.AnnotationKeyObject("srv-2", "CatalogedDB", "public", "Orders"),
				Notes:      "Core orders ledger",
				Source:     "human",
				UpdatedAt:  "2026-12-03T10:00:00Z",
			},
		},
	}

	idx := openTestIndex(t, ds)

	// Empty serverID & databaseID returns all 3 DBs (sorted by server name, db name, db id)
	// and smart-selects the annotated second DB ("db-2") as ActiveDatabase.
	ov := idx.Overview("", "")
	if len(ov.Databases) != 3 {
		t.Fatalf("expected 3 databases in Overview.Databases, got %d", len(ov.Databases))
	}
	wantOrder := []string{"db-1", "db-3", "db-2"}
	for i, wantID := range wantOrder {
		if ov.Databases[i].DatabaseID != wantID {
			t.Fatalf("Databases[%d] = %s, want %s (order=%+v)", i, ov.Databases[i].DatabaseID, wantID, ov.Databases)
		}
	}
	if ov.ActiveDatabase == nil || ov.ActiveDatabase.DatabaseID != "db-2" {
		t.Fatalf("expected smart default ActiveDatabase=db-2, got %+v", ov.ActiveDatabase)
	}

	// Filtering by serverID="srv-1" still returns ALL 3 workspace DBs in Databases,
	// while restricting smart ActiveDatabase selection to srv-1 (deterministic tie-break -> EmptyA / db-1).
	ovSrv1 := idx.Overview("srv-1", "")
	if len(ovSrv1.Databases) != 3 {
		t.Fatalf("expected all 3 workspace DBs even with serverID filter, got %d", len(ovSrv1.Databases))
	}
	if ovSrv1.ActiveDatabase == nil || ovSrv1.ActiveDatabase.DatabaseID != "db-1" {
		t.Fatalf("expected ActiveDatabase=db-1 within srv-1, got %+v", ovSrv1.ActiveDatabase)
	}

	// Explicit databaseID selects that exact DB.
	ovExplicit := idx.Overview("srv-1", "db-3")
	if ovExplicit.ActiveDatabase == nil || ovExplicit.ActiveDatabase.DatabaseID != "db-3" {
		t.Fatalf("expected explicit ActiveDatabase=db-3, got %+v", ovExplicit.ActiveDatabase)
	}

	// Non-matching serverID still returns all workspace DBs and sets ActiveDatabase to nil.
	ovMissingSrv := idx.Overview("srv-unknown", "")
	if len(ovMissingSrv.Databases) != 3 {
		t.Fatalf("expected all 3 workspace DBs when serverID has no DBs, got %d", len(ovMissingSrv.Databases))
	}
	if ovMissingSrv.ActiveDatabase != nil {
		t.Fatalf("expected ActiveDatabase=nil for unknown serverID, got %+v", ovMissingSrv.ActiveDatabase)
	}

	// Empty workspace returns non-nil empty Databases slice and nil ActiveDatabase.
	emptyIdx := openTestIndex(t, Dataset{})
	emptyOv := emptyIdx.Overview("", "")
	if emptyOv.Databases == nil || len(emptyOv.Databases) != 0 || emptyOv.ActiveDatabase != nil {
		t.Fatalf("expected non-nil empty Databases and nil ActiveDatabase, got %+v", emptyOv)
	}

	// Concurrent Overview calls alongside Close must never race or panic.
	concIdx, err := NewIndex(context.Background(), ds)
	if err != nil {
		t.Fatalf("NewIndex failed: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				got := concIdx.Overview("", "")
				if got.Databases == nil {
					t.Errorf("concurrent Overview returned nil Databases")
				}
			}
		}()
	}
	if err := concIdx.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	wg.Wait()

	afterClose := concIdx.Overview("", "")
	if afterClose.Databases == nil || len(afterClose.Databases) != 0 || afterClose.ActiveDatabase != nil {
		t.Fatalf("expected clean empty Overview after Close, got %+v", afterClose)
	}
}

func TestOverviewConsolidatedDatabaseSheetAndInlineAnnotatedColumns(t *testing.T) {
	ds := buildTestDataset()

	// Add DB-level note, AI draft, marker, outgoing/incoming DB deps, routine annotation,
	// a table with only 1 annotated column (SelfDocumented == false), and a SavedQuery matched by DatabaseName fallback.
	ds.Annotations = append(ds.Annotations,
		storage.AnnotationRecord{
			ID:         "ann-db1-human",
			TargetKind: "database",
			TargetKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
			Notes:      "Base transaccional principal de ventas",
			Source:     "human",
			UpdatedAt:  "2026-12-04T08:00:00Z",
		},
		storage.AnnotationRecord{
			ID:         "ann-db1-draft",
			TargetKind: "database",
			TargetKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
			Notes:      "Borrador IA: contiene facturacion y ordenes.",
			Source:     "ai_draft",
			UpdatedAt:  "2026-12-04T09:00:00Z",
		},
		storage.AnnotationRecord{
			ID:         "ann-rt-emitir",
			TargetKind: "routine",
			TargetKey:  storage.AnnotationKeyRoutine("srv-1", "VentasDB", "dbo", "sp_EmitirDocumento"),
			Notes:      "Genera folio tributario y actualiza estado del documento.",
			Source:     "human",
			UpdatedAt:  "2026-12-04T10:00:00Z",
		},
		storage.AnnotationRecord{
			ID:         "ann-col-cliente-razon",
			TargetKind: "column",
			TargetKey:  storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Clientes", "RazonSocial"),
			Notes:      "Nombre legal registrado ante SII.",
			Source:     "human",
			UpdatedAt:  "2026-12-04T11:00:00Z",
		},
	)
	// Add a second column to Clientes with ONLY native description to ensure it is NOT included in AnnotatedColumns.
	ds.Columns = append(ds.Columns, storage.ColumnRecord{
		ID:          "col-cliente-giro",
		ObjectID:    "obj-clientes",
		OrdinalPos:  2,
		Name:        "GiroNativo",
		DataType:    "varchar(100)",
		Description: "Solo descripcion nativa sin anotacion",
	})

	ds.Bookmarks = append(ds.Bookmarks,
		storage.CatalogBookmarkRecord{
			ID:         "bm-db1",
			TargetKind: "database",
			TargetID:   "db-1",
			ServerID:   "srv-1",
			DatabaseID: "db-1",
			Tags:       []string{"marker:important", "core"},
			UpdatedAt:  "2026-12-04T07:00:00Z",
		},
		storage.CatalogBookmarkRecord{
			ID:         "bm-rt1",
			TargetKind: "routine",
			TargetID:   "rt-emitir",
			ServerID:   "srv-1",
			DatabaseID: "db-1",
			Tags:       []string{"marker:review"},
			UpdatedAt:  "2026-12-04T07:30:00Z",
		},
	)

	ds.Dependencies = append(ds.Dependencies,
		storage.CatalogDependencyRecord{
			ID:         "dep-db-out-int",
			SourceKind: "database",
			SourceKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
			TargetKind: "database",
			TargetKey:  storage.AnnotationKeyDatabase("srv-2", "AnalyticsDB"),
			Notes:      "Replica diaria hacia BI",
			UpdatedAt:  "2026-12-04T12:00:00Z",
		},
		storage.CatalogDependencyRecord{
			ID:         "dep-db-out-ext",
			SourceKind: "database",
			SourceKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
			TargetKind: "external",
			TargetKey:  "ERP Contable Externo",
			Notes:      "Exportacion contable",
			UpdatedAt:  "2026-12-04T12:05:00Z",
		},
		storage.CatalogDependencyRecord{
			ID:         "dep-db-in",
			SourceKind: "database",
			SourceKey:  storage.AnnotationKeyDatabase("srv-2", "AnalyticsDB"),
			TargetKind: "database",
			TargetKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
			Notes:      "Consulta de reconciliacion desde BI",
			UpdatedAt:  "2026-12-04T12:10:00Z",
		},
	)

	ds.SavedQueries = append(ds.SavedQueries,
		storage.SavedQueryRecord{
			ID:           "sq-fallback-name",
			ServerID:     "srv-1",
			DatabaseID:   "", // empty ID -> matches case-insensitively by ServerID + DatabaseName
			DatabaseName: "ventasdb",
			Title:        "Clientes activos",
			SQLText:      "SELECT TOP 10 RazonSocial FROM dbo.Clientes",
			UpdatedAt:    "2026-12-04T13:00:00Z",
		},
		storage.SavedQueryRecord{
			ID:           "sq-other-server-same-name",
			ServerID:     "srv-2",
			DatabaseID:   "",
			DatabaseName: "VentasDB",
			Title:        "No debe mezclarse con srv-1",
			SQLText:      "SELECT 1",
		},
	)

	idx := openTestIndex(t, ds)
	ov := idx.Overview("", "db-1")
	if ov.ActiveDatabase == nil {
		t.Fatalf("expected non-nil ActiveDatabase")
	}
	ad := ov.ActiveDatabase

	// Database summary must match DatabaseDetail counts & docRecord exactly.
	var db1Sum DatabaseSummary
	foundSum := false
	for _, s := range ov.Databases {
		if s.DatabaseID == "db-1" {
			db1Sum = s
			foundSum = true
			break
		}
	}
	if !foundSum {
		t.Fatalf("missing db-1 in Overview.Databases")
	}
	if db1Sum.HumanNote != "Base transaccional principal de ventas" || !db1Sum.HasAIDraft || db1Sum.Marker != "important" {
		t.Fatalf("unexpected db1Sum metadata: %+v", db1Sum)
	}
	if db1Sum.OutgoingDepCount != 2 || db1Sum.IncomingDepCount != 1 {
		t.Fatalf("expected db1Sum OutgoingDepCount=2 IncomingDepCount=1, got %d / %d", db1Sum.OutgoingDepCount, db1Sum.IncomingDepCount)
	}
	if db1Sum.SavedQueryCount != 2 {
		t.Fatalf("expected db1Sum SavedQueryCount=2, got %d", db1Sum.SavedQueryCount)
	}

	// DatabaseDetail metadata, AI drafts, marker.
	if ad.HumanNote != "Base transaccional principal de ventas" || ad.Marker != "important" {
		t.Fatalf("unexpected ActiveDatabase note/marker: %+v", ad)
	}
	if len(ad.AIDrafts) != 1 || ad.AIDrafts[0].ID != "ann-db1-draft" {
		t.Fatalf("expected 1 AI draft on ActiveDatabase, got %+v", ad.AIDrafts)
	}

	// Outgoing and incoming DB dependencies separated cleanly with readable labels.
	if len(ad.DatabaseDependencies) != 2 {
		t.Fatalf("expected 2 DatabaseDependencies, got %+v", ad.DatabaseDependencies)
	}
	seenExt, seenInt := false, false
	for _, d := range ad.DatabaseDependencies {
		if d.IsExternal && d.TargetLabel == "ERP Contable Externo" {
			seenExt = true
		}
		if !d.IsExternal && d.TargetLabel == "PG-BI / AnalyticsDB" {
			seenInt = true
		}
	}
	if !seenExt || !seenInt {
		t.Fatalf("expected both external and readable internal outgoing DB deps, got %+v", ad.DatabaseDependencies)
	}
	if len(ad.IncomingDependencies) != 1 || ad.IncomingDependencies[0].SourceLabel != "PG-BI / AnalyticsDB" {
		t.Fatalf("expected 1 readable incoming DB dep from PG-BI / AnalyticsDB, got %+v", ad.IncomingDependencies)
	}

	// DocumentedObjects: Facturas (SelfDocumented=true), Ordenes (SelfDocumented=true via note-less dep),
	// Clientes (SelfDocumented=false via 1 annotated column). Partition Facturas_2025 must NOT appear.
	if len(ad.DocumentedObjects) != 3 {
		t.Fatalf("expected 3 DocumentedObjects (Facturas, Ordenes, Clientes), got %d: %+v", len(ad.DocumentedObjects), ad.DocumentedObjects)
	}
	objByID := make(map[string]DocumentedObjectItem, len(ad.DocumentedObjects))
	for _, o := range ad.DocumentedObjects {
		objByID[o.ObjectID] = o
	}
	if _, hasPart := objByID["obj-facturas-part"]; hasPart {
		t.Fatalf("partition child must never appear in DocumentedObjects")
	}

	factItem, ok := objByID["obj-facturas"]
	if !ok || !factItem.SelfDocumented || factItem.Marker != "critical" {
		t.Fatalf("expected dbo.Facturas with SelfDocumented=true and Marker=critical, got %+v", factItem)
	}
	if len(factItem.AnnotatedColumns) != 2 {
		t.Fatalf("expected 2 annotated columns on Facturas (MontoTotal, RutCliente), got %+v", factItem.AnnotatedColumns)
	}
	if len(factItem.OutgoingDeps) != 2 || len(factItem.IncomingDeps) != 1 {
		t.Fatalf("expected 2 outgoing and 1 incoming deps on Facturas, got out=%d in=%d", len(factItem.OutgoingDeps), len(factItem.IncomingDeps))
	}

	clientesItem, ok := objByID["obj-clientes"]
	if !ok || clientesItem.SelfDocumented {
		t.Fatalf("expected dbo.Clientes with SelfDocumented=false (column-only annotation), got %+v", clientesItem)
	}
	if len(clientesItem.AnnotatedColumns) != 1 || clientesItem.AnnotatedColumns[0].ColumnName != "RazonSocial" {
		t.Fatalf("expected only RazonSocial in Clientes AnnotatedColumns (native-only GiroNativo excluded), got %+v", clientesItem.AnnotatedColumns)
	}
	if clientesItem.AnnotatedColumns[0].NativeDescription == "" || clientesItem.AnnotatedColumns[0].HumanNote == "" {
		t.Fatalf("expected both NativeDescription and HumanNote on RazonSocial, got %+v", clientesItem.AnnotatedColumns[0])
	}

	// DocumentedRoutines.
	if len(ad.DocumentedRoutines) != 1 || ad.DocumentedRoutines[0].RoutineID != "rt-emitir" {
		t.Fatalf("expected 1 DocumentedRoutine (rt-emitir), got %+v", ad.DocumentedRoutines)
	}
	if ad.DocumentedRoutines[0].Marker != "review" || ad.DocumentedRoutines[0].Signature == "" || ad.DocumentedRoutines[0].NativeDescription == "" {
		t.Fatalf("unexpected DocumentedRoutine fields: %+v", ad.DocumentedRoutines[0])
	}

	// SavedQueries associated by ID and fallback DatabaseName (excluding other server).
	if len(ad.SavedQueries) != 2 {
		t.Fatalf("expected 2 SavedQueries for db-1, got %+v", ad.SavedQueries)
	}
	sqIDs := map[string]bool{}
	for _, sq := range ad.SavedQueries {
		sqIDs[sq.ID] = true
	}
	if !sqIDs["sq-1"] || !sqIDs["sq-fallback-name"] || sqIDs["sq-other-server-same-name"] {
		t.Fatalf("unexpected SavedQueries association: %+v", sqIDs)
	}

	// JSON serialization check: no null slice fields in DatabaseDetail.
	rawJSON, err := json.Marshal(ov)
	if err != nil {
		t.Fatalf("json.Marshal(Overview) failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if strings.Contains(string(rawJSON), `"documented_objects":null`) ||
		strings.Contains(string(rawJSON), `"ai_drafts":null`) ||
		strings.Contains(string(rawJSON), `"outgoing_deps":null`) ||
		strings.Contains(string(rawJSON), `"incoming_deps":null`) ||
		strings.Contains(string(rawJSON), `"annotated_columns":null`) ||
		strings.Contains(string(rawJSON), `"saved_queries":null`) {
		t.Fatalf("JSON contains null slice where [] is required: %s", string(rawJSON))
	}
}

func TestOverviewUndocumentedCountMatchesSearchExactly(t *testing.T) {
	ds := buildTestDataset()
	// Annotate ONLY 1 column on Clientes (leaving Clientes itself undocumented),
	// plus add an undocumented routine to verify routine parity too.
	ds.Annotations = append(ds.Annotations, storage.AnnotationRecord{
		ID:         "ann-col-razon",
		TargetKind: "column",
		TargetKey:  storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Clientes", "RazonSocial"),
		Notes:      "Columna documentada sin documentar la tabla",
		Source:     "human",
		UpdatedAt:  "2026-12-04T10:00:00Z",
	})
	ds.Routines = append(ds.Routines, storage.RoutineRecord{
		ID:          "rt-undoc",
		DatabaseID:  "db-1",
		SchemaName:  "dbo",
		Name:        "sp_UndocumentedNative",
		RoutineType: "procedure",
		Description: "Descripcion nativa no cuenta como documentado",
	})

	idx := openTestIndex(t, ds)

	for _, db := range ds.Databases {
		ov := idx.Overview("", db.ID)
		if ov.ActiveDatabase == nil {
			t.Fatalf("expected ActiveDatabase for %s", db.ID)
		}
		ad := ov.ActiveDatabase

		if ad.DocumentedObjectCount+ad.UndocumentedObjectCount != ad.TotalObjects {
			t.Fatalf("%s: object counts inconsistent (%d + %d != %d)", db.ID, ad.DocumentedObjectCount, ad.UndocumentedObjectCount, ad.TotalObjects)
		}
		if ad.DocumentedRoutineCount+ad.UndocumentedRoutineCount != ad.TotalRoutines {
			t.Fatalf("%s: routine counts inconsistent (%d + %d != %d)", db.ID, ad.DocumentedRoutineCount, ad.UndocumentedRoutineCount, ad.TotalRoutines)
		}

		searchRes, err := idx.Search(context.Background(), SearchRequest{
			DatabaseID: db.ID,
			Kinds:      []string{"object", "routine"},
			DocStatus:  "undocumented",
			Limit:      200,
		})
		if err != nil {
			t.Fatalf("Search undocumented for %s failed: %v", db.ID, err)
		}

		overviewUndocTotal := ad.UndocumentedObjectCount + ad.UndocumentedRoutineCount
		if overviewUndocTotal != searchRes.Total || overviewUndocTotal != len(searchRes.Items) {
			t.Fatalf("%s: overview undocumented count (%d objects + %d routines = %d) != Search total=%d items=%d (%v)",
				db.ID, ad.UndocumentedObjectCount, ad.UndocumentedRoutineCount, overviewUndocTotal,
				searchRes.Total, len(searchRes.Items), hitKeys(searchRes.Items))
		}
	}

	// Specifically verify db-1: Clientes has SelfDocumented=false in DocumentedObjects AND is counted as undocumented.
	ov1 := idx.Overview("", "db-1")
	if ov1.ActiveDatabase.TotalObjects != 3 || ov1.ActiveDatabase.DocumentedObjectCount != 2 || ov1.ActiveDatabase.UndocumentedObjectCount != 1 {
		t.Fatalf("expected db-1 TotalObjects=3 DocumentedObjectCount=2 UndocumentedObjectCount=1, got %+v", ov1.ActiveDatabase)
	}
	if ov1.ActiveDatabase.TotalRoutines != 2 || ov1.ActiveDatabase.DocumentedRoutineCount != 0 || ov1.ActiveDatabase.UndocumentedRoutineCount != 2 {
		t.Fatalf("expected db-1 TotalRoutines=2 DocumentedRoutineCount=0 UndocumentedRoutineCount=2, got %+v", ov1.ActiveDatabase)
	}
	foundClientes := false
	for _, item := range ov1.ActiveDatabase.DocumentedObjects {
		if item.ObjectID == "obj-clientes" {
			foundClientes = true
			if item.SelfDocumented {
				t.Fatalf("expected Clientes SelfDocumented=false")
			}
			if len(item.AnnotatedColumns) != 1 {
				t.Fatalf("expected 1 AnnotatedColumn on Clientes, got %d", len(item.AnnotatedColumns))
			}
		}
	}
	if !foundClientes {
		t.Fatalf("expected Clientes to appear in DocumentedObjects via its annotated column")
	}
}

func TestOverviewNativeDescriptionsDoNotInflateDocumentedCoverage(t *testing.T) {
	ds := Dataset{
		Servers: []storage.ServerRecord{
			{ID: "srv-1", Name: "SQL-Scanned", Engine: storage.EngineMSSQL},
		},
		Databases: []storage.DatabaseRecord{
			{ID: "db-scanned", ServerID: "srv-1", Name: "LegacyERP", State: "ONLINE", Accessible: true},
		},
	}

	for i := 1; i <= 10; i++ {
		objID := fmt.Sprintf("obj-%d", i)
		ds.Objects = append(ds.Objects, storage.DBObjectRecord{
			ID:          objID,
			DatabaseID:  "db-scanned",
			SchemaName:  "dbo",
			Name:        fmt.Sprintf("Table%02d", i),
			ObjectType:  "table",
			Description: fmt.Sprintf("MS_Description autogenerada tabla %d", i),
		})
		ds.Columns = append(ds.Columns, storage.ColumnRecord{
			ID:          fmt.Sprintf("col-%d", i),
			ObjectID:    objID,
			OrdinalPos:  1,
			Name:        "Codigo",
			DataType:    "varchar(30)",
			Description: fmt.Sprintf("MS_Description autogenerada columna %d", i),
		})
	}
	for i := 1; i <= 3; i++ {
		ds.Routines = append(ds.Routines, storage.RoutineRecord{
			ID:          fmt.Sprintf("rt-%d", i),
			DatabaseID:  "db-scanned",
			SchemaName:  "dbo",
			Name:        fmt.Sprintf("sp_Proc%02d", i),
			RoutineType: "procedure",
			Description: fmt.Sprintf("Native routine comment %d", i),
		})
	}

	idx := openTestIndex(t, ds)
	ov := idx.Overview("", "")
	if len(ov.Databases) != 1 {
		t.Fatalf("expected 1 database summary, got %d", len(ov.Databases))
	}
	sum := ov.Databases[0]
	if sum.ObjectCount != 10 || sum.RoutineCount != 3 {
		t.Fatalf("expected ObjectCount=10 RoutineCount=3, got %+v", sum)
	}
	if sum.DocumentedObjects != 0 || sum.DocumentedColumns != 0 || sum.DocumentedRoutines != 0 {
		t.Fatalf("native descriptions must NOT inflate documented coverage: got %+v", sum)
	}

	ad := ov.ActiveDatabase
	if ad == nil {
		t.Fatalf("expected ActiveDatabase to select the only workspace DB for guided empty state")
	}
	if ad.DocumentedObjectCount != 0 || ad.UndocumentedObjectCount != 10 || ad.UndocumentedRoutineCount != 3 {
		t.Fatalf("unexpected ActiveDatabase counts: %+v", ad)
	}
	if ad.DocumentedObjects == nil || len(ad.DocumentedObjects) != 0 {
		t.Fatalf("expected non-nil empty DocumentedObjects slice, got %+v", ad.DocumentedObjects)
	}
	if ad.DocumentedRoutines == nil || len(ad.DocumentedRoutines) != 0 {
		t.Fatalf("expected non-nil empty DocumentedRoutines slice, got %+v", ad.DocumentedRoutines)
	}
	if ad.DatabaseDependencies == nil || ad.IncomingDependencies == nil || ad.SavedQueries == nil || ad.AIDrafts == nil {
		t.Fatalf("expected non-nil empty slices on ActiveDatabase for guided empty state, got %+v", ad)
	}
}

func TestOverviewAndSearchProjectDatabaseLifecycleStatus(t *testing.T) {
	ds := buildTestDataset()
	ds.Databases = append(ds.Databases, storage.DatabaseRecord{
		ID:       "db-legacy",
		ServerID: "srv-1",
		Name:     "LegacyStagingDB",
		State:    "ONLINE",
	})
	ds.Bookmarks = append(ds.Bookmarks, storage.CatalogBookmarkRecord{
		ID:         "bm-db-decomm",
		TargetKind: "database",
		TargetID:   "db-legacy",
		ServerID:   "srv-1",
		DatabaseID: "db-legacy",
		Label:      "LegacyStagingDB",
		Tags:       []string{"db_status:decommissioned", "legacy"},
		UpdatedAt:  "2026-12-09T12:00:00Z",
	})

	idx := openTestIndex(t, ds)
	ov := idx.Overview("", "db-legacy")
	if ov.ActiveDatabase == nil || ov.ActiveDatabase.DBStatus != "decommissioned" {
		t.Fatalf("expected ActiveDatabase DBStatus=decommissioned, got %+v", ov.ActiveDatabase)
	}

	foundSummary := false
	for _, s := range ov.Databases {
		if s.DatabaseID == "db-legacy" {
			foundSummary = true
			if s.DBStatus != "decommissioned" {
				t.Fatalf("expected DatabaseSummary DBStatus=decommissioned, got %+v", s)
			}
		}
	}
	if !foundSummary {
		t.Fatalf("expected db-legacy in overview summaries")
	}

	// Bilingual FTS5 search ("dada de baja" / "no sirve") matches db_status:decommissioned.
	res, err := idx.Search(context.Background(), SearchRequest{
		Query: "dada de baja",
		Kinds: []string{"database"},
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if res.Total != 1 || res.Items[0].DatabaseID != "db-legacy" || res.Items[0].DBStatus != "decommissioned" {
		t.Fatalf("expected db-legacy decommissioned hit for 'dada de baja', got %+v", res.Items)
	}
	if res.Items[0].DocStatus != "documented" {
		t.Fatalf("expected db with db_status to count as documented, got %+v", res.Items[0])
	}

	// Raw db_status:* must be stripped from MarkerTags.
	doc := idx.byDocKey["database|db-legacy"]
	if doc == nil {
		t.Fatalf("expected doc database|db-legacy in index")
	}
	for _, tag := range doc.MarkerTags {
		if strings.HasPrefix(strings.ToLower(tag), "db_status:") {
			t.Fatalf("raw db_status tag leaked into MarkerTags: %+v", doc.MarkerTags)
		}
	}
}
