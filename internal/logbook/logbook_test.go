package logbook

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"tejonmap/internal/storage"
)

func buildTestDataset() Dataset {
	srv1 := storage.ServerRecord{
		ID:            "srv-1",
		Name:          "SQL-ERP",
		Engine:        storage.EngineMSSQL,
		Host:          "erp.internal",
		LastScannedAt: "2026-12-01T10:00:00Z",
	}
	srv2 := storage.ServerRecord{
		ID:            "srv-2",
		Name:          "PG-BI",
		Engine:        storage.EnginePostgres,
		Host:          "bi.internal",
		LastScannedAt: "2026-12-01T11:00:00Z",
	}

	db1 := storage.DatabaseRecord{
		ID:         "db-1",
		ServerID:   "srv-1",
		Name:       "VentasDB",
		State:      "ONLINE",
		Accessible: true,
		Owner:      "dbo",
		LastSeenAt: "2026-12-01T10:05:00Z",
	}
	db2 := storage.DatabaseRecord{
		ID:         "db-2",
		ServerID:   "srv-2",
		Name:       "AnalyticsDB",
		State:      "ONLINE",
		Accessible: true,
		Owner:      "postgres",
		LastSeenAt: "2026-12-01T11:05:00Z",
	}

	objFacturas := storage.DBObjectRecord{
		ID:          "obj-facturas",
		DatabaseID:  "db-1",
		SchemaName:  "dbo",
		Name:        "Facturas",
		ObjectType:  "table",
		Description: "Tabla operativa nativa de documentos",
		LastSeenAt:  "2026-12-01T10:06:00Z",
	}
	objPart := storage.DBObjectRecord{
		ID:             "obj-facturas-part",
		DatabaseID:     "db-1",
		SchemaName:     "dbo",
		Name:           "Facturas_2025",
		ObjectType:     "table",
		ParentObjectID: "obj-facturas",
		Description:    "Particion hija con facturación 2025",
		LastSeenAt:     "2026-12-01T10:06:00Z",
	}
	objClientes := storage.DBObjectRecord{
		ID:          "obj-clientes",
		DatabaseID:  "db-1",
		SchemaName:  "dbo",
		Name:        "Clientes",
		ObjectType:  "table",
		Description: "Maestro nativo de clientes corporativos",
		LastSeenAt:  "2026-12-01T10:06:00Z",
	}
	objWarehouse := storage.DBObjectRecord{
		ID:          "obj-dw-ventas",
		DatabaseID:  "db-2",
		SchemaName:  "public",
		Name:        "DW_Ventas",
		ObjectType:  "table",
		Description: "Tabla analitica consolidada",
		LastSeenAt:  "2026-12-01T11:06:00Z",
	}
	objOrdenes := storage.DBObjectRecord{
		ID:         "obj-ordenes",
		DatabaseID: "db-1",
		SchemaName: "ventas",
		Name:       "Ordenes",
		ObjectType: "table",
		LastSeenAt: "2026-12-01T10:07:00Z",
	}

	cols := []storage.ColumnRecord{
		{
			ID:         "col-factura-id",
			ObjectID:   "obj-facturas",
			OrdinalPos: 1,
			Name:       "id",
			DataType:   "bigint",
			IsPK:       true,
			IsNullable: false,
		},
		{
			ID:          "col-monto",
			ObjectID:    "obj-facturas",
			OrdinalPos:  2,
			Name:        "MontoTotal",
			DataType:    "decimal(18,2)",
			IsNullable:  false,
			Description: "Monto bruto MS_Description",
		},
		{
			ID:         "col-rut",
			ObjectID:   "obj-facturas",
			OrdinalPos: 3,
			Name:       "RutCliente",
			DataType:   "varchar(20)",
			IsNullable: false,
		},
		{
			ID:         "col-cliente-fk",
			ObjectID:   "obj-ordenes",
			OrdinalPos: 1,
			Name:       "fk_cliente",
			DataType:   "bigint",
			IsNullable: false,
		},
		{
			ID:          "col-cliente-nombre",
			ObjectID:    "obj-clientes",
			OrdinalPos:  1,
			Name:        "RazonSocial",
			DataType:    "nvarchar(200)",
			IsNullable:  false,
			Description: "Razon social nativa sin anotacion TejonMap",
		},
	}

	routines := []storage.RoutineRecord{
		{
			ID:          "rt-emitir",
			DatabaseID:  "db-1",
			SchemaName:  "dbo",
			Name:        "sp_EmitirDocumento",
			RoutineType: "procedure",
			Signature:   "(@FacturaId bigint)",
			Description: "SP nativo de emision",
			Definition:  "CREATE PROCEDURE dbo.sp_EmitirDocumento AS BEGIN SELECT * FROM dbo.Facturas; -- facturación automatica y año fiscal END",
			LastSeenAt:  "2026-12-01T10:08:00Z",
		},
	}

	annotations := []storage.AnnotationRecord{
		{
			ID:         "ann-1",
			TargetKind: "object",
			TargetKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas"),
			Notes:      "Maestro central de facturación electrónica y orden de compra para despacho en camión.",
			Source:     "human",
			UpdatedAt:  "2026-12-02T12:00:00Z",
		},
		{
			ID:         "ann-2",
			TargetKind: "column",
			TargetKey:  storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal"),
			Notes:      "Monto con IVA incluido en pesos chilenos y payload <img src=x onerror=alert(1)> de prueba.",
			Source:     "human",
			UpdatedAt:  "2026-12-03T12:00:00Z",
		},
		{
			ID:         "ann-3",
			TargetKind: "column",
			TargetKey:  storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "RutCliente"),
			Notes:      "RUT del receptor tributario validado ante SII",
			Source:     "ai_draft",
			UpdatedAt:  "2026-12-02T08:00:00Z",
		},
		{
			ID:         "ann-4",
			TargetKind: "object",
			TargetKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas_2025"),
			Notes:      "Particion que no debe indexarse para facturación",
			Source:     "human",
			UpdatedAt:  "2026-12-02T09:00:00Z",
		},
	}

	deps := []storage.CatalogDependencyRecord{
		{
			ID:         "dep-int",
			SourceKind: "object",
			SourceKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas"),
			TargetKind: "object",
			TargetKey:  storage.AnnotationKeyObject("srv-2", "AnalyticsDB", "public", "DW_Ventas"),
			Notes:      "ETL nocturno de conciliación contable",
			UpdatedAt:  "2026-12-02T15:00:00Z",
		},
		{
			ID:         "dep-ext",
			SourceKind: "object",
			SourceKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas"),
			TargetKind: "external",
			TargetKey:  "SII Factura API",
			Notes:      "Envio de DTE en linea",
			UpdatedAt:  "2026-12-02T16:00:00Z",
		},
		{
			ID:         "dep-empty-note",
			SourceKind: "object",
			SourceKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "ventas", "Ordenes"),
			TargetKind: "object",
			TargetKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas"),
			Notes:      "",
			UpdatedAt:  "2026-12-02T17:00:00Z",
		},
	}

	bookmarks := []storage.CatalogBookmarkRecord{
		{
			ID:         "bm-1",
			TargetKind: "object",
			TargetID:   "obj-facturas",
			ServerID:   "srv-1",
			DatabaseID: "db-1",
			Tags:       []string{"marker:critical", "tributario"},
			GroupName:  "Finanzas",
			Notes:      "Tabla nucleo de cobros",
			UpdatedAt:  "2026-12-02T18:00:00Z",
		},
		{
			ID:         "bm-2",
			TargetKind: "column",
			TargetID:   strings.ToUpper(storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal")),
			ServerID:   "srv-1",
			DatabaseID: "db-1",
			Tags:       []string{"marker:critical", "dinero"},
			GroupName:  "Finanzas",
			UpdatedAt:  "2026-12-03T18:00:00Z",
		},
		{
			ID:         "bm-3",
			TargetKind: "database",
			TargetID:   "db-2",
			ServerID:   "srv-2",
			DatabaseID: "db-2",
			Tags:       []string{"marker:review"},
			UpdatedAt:  "2026-12-01T18:00:00Z",
		},
	}

	savedQueries := []storage.SavedQueryRecord{
		{
			ID:           "sq-1",
			ServerID:     "srv-1",
			DatabaseID:   "db-1",
			DatabaseName: "VentasDB",
			Title:        "Facturas pendientes del día",
			Description:  "Consulta solo lectura de documentos abiertos",
			SQLText:      "SELECT TOP 50 id, MontoTotal FROM dbo.Facturas WHERE Estado = 'ABIERTA'",
			GroupName:    "Finanzas",
			Tags:         []string{"diario", "dte"},
			IsFavorite:   true,
			UpdatedAt:    "2026-12-02T19:00:00Z",
		},
	}

	return Dataset{
		Servers:      []storage.ServerRecord{srv1, srv2},
		Databases:    []storage.DatabaseRecord{db1, db2},
		Objects:      []storage.DBObjectRecord{objFacturas, objPart, objClientes, objWarehouse, objOrdenes},
		Columns:      cols,
		Routines:     routines,
		Annotations:  annotations,
		Dependencies: deps,
		Bookmarks:    bookmarks,
		SavedQueries: savedQueries,
	}
}

func openTestIndex(t *testing.T, ds Dataset) *Index {
	t.Helper()
	idx, err := NewIndex(context.Background(), ds)
	if err != nil {
		t.Fatalf("NewIndex failed: %v", err)
	}
	t.Cleanup(func() {
		_ = idx.Close()
	})
	return idx
}

func hitKeys(items []SearchHit) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Kind + ":" + it.CanonicalKey
	}
	return out
}

func findHit(items []SearchHit, kind, canonicalKey string) (SearchHit, bool) {
	for _, it := range items {
		if it.Kind == kind && strings.EqualFold(it.CanonicalKey, canonicalKey) {
			return it, true
		}
	}
	return SearchHit{}, false
}

func TestNewIndexAndFTS5SearchRankingAndDiacritics(t *testing.T) {
	idx := openTestIndex(t, buildTestDataset())

	// Diacritic-insensitive search ("facturacion" matches "facturación").
	res, err := idx.Search(context.Background(), SearchRequest{
		Query: "facturacion",
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if res.Total < 2 {
		t.Fatalf("expected at least 2 hits for facturacion, got %d (%v)", res.Total, hitKeys(res.Items))
	}

	facturasKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas")
	partKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas_2025")
	rtKey := storage.AnnotationKeyRoutine("srv-1", "VentasDB", "dbo", "sp_EmitirDocumento")

	// Partition child (parent_object_id != "") must never appear.
	if _, found := findHit(res.Items, "object", partKey); found {
		t.Fatalf("partition child %s must be excluded from index", partKey)
	}

	// Human note match on dbo.Facturas must rank above routine SQL definition match.
	factIdx, rtIdx := -1, -1
	for i, it := range res.Items {
		if it.Kind == "object" && it.CanonicalKey == facturasKey {
			factIdx = i
		}
		if it.Kind == "routine" && it.CanonicalKey == rtKey {
			rtIdx = i
		}
	}
	if factIdx < 0 || rtIdx < 0 {
		t.Fatalf("expected both %s and %s in results, got %v", facturasKey, rtKey, hitKeys(res.Items))
	}
	if factIdx >= rtIdx {
		t.Fatalf("expected human-noted table (%d, score=%.2f) to rank above routine SQL match (%d, score=%.2f)",
			factIdx, res.Items[factIdx].Score, rtIdx, res.Items[rtIdx].Score)
	}

	// Dependency search matches both outgoing source and incoming target, plus external names.
	depRes, err := idx.Search(context.Background(), SearchRequest{
		Query: "conciliacion",
	})
	if err != nil {
		t.Fatalf("Search dependency failed: %v", err)
	}
	dwKey := storage.AnnotationKeyObject("srv-2", "AnalyticsDB", "public", "DW_Ventas")
	if _, ok := findHit(depRes.Items, "object", facturasKey); !ok {
		t.Fatalf("expected outgoing dep source %s in results, got %v", facturasKey, hitKeys(depRes.Items))
	}
	if _, ok := findHit(depRes.Items, "object", dwKey); !ok {
		t.Fatalf("expected incoming dep target %s in results, got %v", dwKey, hitKeys(depRes.Items))
	}

	// Bilingual marker search ("crítico" finds marker:critical entities, including column keyed by canonicalKey).
	markerRes, err := idx.Search(context.Background(), SearchRequest{
		Query: "crítico",
	})
	if err != nil {
		t.Fatalf("Search marker failed: %v", err)
	}
	colMontoKey := storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal")
	if _, ok := findHit(markerRes.Items, "object", facturasKey); !ok {
		t.Fatalf("expected critical object %s, got %v", facturasKey, hitKeys(markerRes.Items))
	}
	if _, ok := findHit(markerRes.Items, "column", colMontoKey); !ok {
		t.Fatalf("expected critical column %s, got %v", colMontoKey, hitKeys(markerRes.Items))
	}
}

func TestSearchANDFallbackToORAndQuotedPhrase(t *testing.T) {
	idx := openTestIndex(t, buildTestDataset())

	// 2+ words with no single doc matching both -> falls back to OR with RelaxedMatch == true.
	relaxed, err := idx.Search(context.Background(), SearchRequest{
		Query: "conciliacion receptor",
	})
	if err != nil {
		t.Fatalf("Search relaxed failed: %v", err)
	}
	if !relaxed.RelaxedMatch {
		t.Fatalf("expected RelaxedMatch == true, got false (total=%d)", relaxed.Total)
	}
	if relaxed.Total < 2 {
		t.Fatalf("expected hits from both terms on OR fallback, got %d", relaxed.Total)
	}

	// Quoted phrase with non-adjacent words must NOT fall back to OR and must return 0.
	noPhrase, err := idx.Search(context.Background(), SearchRequest{
		Query: `"conciliacion receptor"`,
	})
	if err != nil {
		t.Fatalf("Search quoted miss failed: %v", err)
	}
	if noPhrase.RelaxedMatch {
		t.Fatalf("quoted phrase must not trigger RelaxedMatch")
	}
	if noPhrase.Total != 0 {
		t.Fatalf("expected 0 hits for non-matching exact phrase, got %d (%v)", noPhrase.Total, hitKeys(noPhrase.Items))
	}

	// Exact quoted phrase including stopword "de" must match contiguous text.
	exactPhrase, err := idx.Search(context.Background(), SearchRequest{
		Query: `"orden de compra"`,
	})
	if err != nil {
		t.Fatalf("Search exact phrase failed: %v", err)
	}
	if exactPhrase.RelaxedMatch {
		t.Fatalf("exact phrase match must have RelaxedMatch == false")
	}
	facturasKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas")
	if _, ok := findHit(exactPhrase.Items, "object", facturasKey); !ok {
		t.Fatalf("expected %s for exact phrase match, got %v", facturasKey, hitKeys(exactPhrase.Items))
	}
}

func TestSearchShortTokensAndHostileFTS5Syntax(t *testing.T) {
	idx := openTestIndex(t, buildTestDataset())

	// Short technical tokens must not be stripped.
	for _, tc := range []struct {
		query   string
		wantKey string
		kind    string
	}{
		{"id", storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "id"), "column"},
		{"fk", storage.AnnotationKeyColumn("srv-1", "VentasDB", "ventas", "Ordenes", "fk_cliente"), "column"},
		{"rut", storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "RutCliente"), "column"},
		{"iva", storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal"), "column"},
		{"sp", storage.AnnotationKeyRoutine("srv-1", "VentasDB", "dbo", "sp_EmitirDocumento"), "routine"},
	} {
		res, err := idx.Search(context.Background(), SearchRequest{Query: tc.query})
		if err != nil {
			t.Fatalf("Search(%q) failed: %v", tc.query, err)
		}
		if _, ok := findHit(res.Items, tc.kind, tc.wantKey); !ok {
			t.Fatalf("Search(%q) missing %s:%s; got %v", tc.query, tc.kind, tc.wantKey, hitKeys(res.Items))
		}
	}

	// Hostile FTS5 syntax & XSS strings must return clean results without SQLite error.
	hostileInputs := []string{
		`"AND OR * : ( ) ^ - '`,
		`<img src=x onerror=alert(1)>`,
		`*** ::: ((())) ^^^ --- '''`,
		`AND OR NOT NEAR`,
		`de la`,
	}
	for _, q := range hostileInputs {
		res, err := idx.Search(context.Background(), SearchRequest{Query: q})
		if err != nil {
			t.Fatalf("hostile query %q returned error: %v", q, err)
		}
		if res.Items == nil {
			t.Fatalf("hostile query %q returned nil Items slice", q)
		}
	}
}

func TestSearchFacetsAndOption1DocStatusComplement(t *testing.T) {
	idx := openTestIndex(t, buildTestDataset())

	allRes, err := idx.Search(context.Background(), SearchRequest{
		Limit: 200,
	})
	if err != nil {
		t.Fatalf("Search all failed: %v", err)
	}
	docRes, err := idx.Search(context.Background(), SearchRequest{
		DocStatus: "documented",
		Limit:     200,
	})
	if err != nil {
		t.Fatalf("Search documented failed: %v", err)
	}
	undocRes, err := idx.Search(context.Background(), SearchRequest{
		DocStatus: "undocumented",
		Limit:     200,
	})
	if err != nil {
		t.Fatalf("Search undocumented failed: %v", err)
	}

	// Complementarity: documented + undocumented == total, and facets match exact counts.
	if docRes.Total+undocRes.Total != allRes.Total {
		t.Fatalf("doc_status complement broken: documented(%d) + undocumented(%d) != all(%d)",
			docRes.Total, undocRes.Total, allRes.Total)
	}
	if allRes.Facets.DocumentedCount != docRes.Total || allRes.Facets.UndocumentedCount != undocRes.Total {
		t.Fatalf("facets counts mismatch: facets=(%d,%d), query=(%d,%d)",
			allRes.Facets.DocumentedCount, allRes.Facets.UndocumentedCount, docRes.Total, undocRes.Total)
	}

	// Native-description-only object & column must be undocumented, NOT documented, while retaining NativeDescription.
	clientesKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Clientes")
	razonKey := storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Clientes", "RazonSocial")
	if _, ok := findHit(docRes.Items, "object", clientesKey); ok {
		t.Fatalf("native-only object %s must NOT appear under DocStatus=documented", clientesKey)
	}
	clientesHit, ok := findHit(undocRes.Items, "object", clientesKey)
	if !ok {
		t.Fatalf("native-only object %s MUST appear under DocStatus=undocumented", clientesKey)
	}
	if clientesHit.DocStatus != "undocumented" || clientesHit.NativeDescription == "" {
		t.Fatalf("expected doc_status='undocumented' and non-empty NativeDescription, got %+v", clientesHit)
	}
	if _, ok := findHit(undocRes.Items, "column", razonKey); !ok {
		t.Fatalf("native-only column %s MUST appear under DocStatus=undocumented", razonKey)
	}

	// SavedQuery must appear in documented and never in undocumented.
	if _, ok := findHit(docRes.Items, "saved_query", "saved_query|sq-1"); !ok {
		t.Fatalf("saved_query must appear under DocStatus=documented")
	}
	if _, ok := findHit(undocRes.Items, "saved_query", "saved_query|sq-1"); ok {
		t.Fatalf("saved_query must NEVER appear under DocStatus=undocumented")
	}

	// Entity with only a note-less declared dependency (ventas.Ordenes) counts as documented.
	ordenesKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "ventas", "Ordenes")
	ordHit, ok := findHit(docRes.Items, "object", ordenesKey)
	if !ok || ordHit.OutgoingDepCount != 1 {
		t.Fatalf("note-less dependency entity %s must be documented with OutgoingDepCount=1, got ok=%v hit=%+v",
			ordenesKey, ok, ordHit)
	}

	// Database with only a marker (db-2 marker:review) counts as documented.
	db2Key := storage.AnnotationKeyDatabase("srv-2", "AnalyticsDB")
	if _, ok := findHit(docRes.Items, "database", db2Key); !ok {
		t.Fatalf("marker-only database %s must be documented", db2Key)
	}

	// human_only vs ai_draft.
	humanRes, err := idx.Search(context.Background(), SearchRequest{DocStatus: "human_only", Limit: 200})
	if err != nil {
		t.Fatalf("Search human_only failed: %v", err)
	}
	for _, it := range humanRes.Items {
		if !it.HasHumanNote {
			t.Fatalf("human_only returned item with HasHumanNote=false: %+v", it)
		}
	}
	aiRes, err := idx.Search(context.Background(), SearchRequest{DocStatus: "ai_draft", Limit: 200})
	if err != nil {
		t.Fatalf("Search ai_draft failed: %v", err)
	}
	rutKey := storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "RutCliente")
	if len(aiRes.Items) != 1 || aiRes.Items[0].CanonicalKey != rutKey {
		t.Fatalf("expected only %s under ai_draft, got %v", rutKey, hitKeys(aiRes.Items))
	}
}

func TestSearchMatchInAndSafeHighlightSegments(t *testing.T) {
	ds := buildTestDataset()
	longPrefix := strings.Repeat("Contexto previo de negocio año fiscal ", 6)
	longSuffix := strings.Repeat(" detalle adicional de auditoría", 6)
	ds.Annotations = append(ds.Annotations, storage.AnnotationRecord{
		ID:         "ann-long",
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject("srv-1", "VentasDB", "ventas", "Ordenes"),
		Notes:      longPrefix + "cálculo de facturación en camión año 2026" + longSuffix,
		Source:     "human",
		UpdatedAt:  "2026-12-04T09:00:00Z",
	})
	idx := openTestIndex(t, ds)

	// MatchIn: ["human_note"] must exclude SQL-only routine match and native-only descriptions.
	res, err := idx.Search(context.Background(), SearchRequest{
		Query:   "facturación",
		MatchIn: []string{"human_note"},
	})
	if err != nil {
		t.Fatalf("Search MatchIn failed: %v", err)
	}
	rtKey := storage.AnnotationKeyRoutine("srv-1", "VentasDB", "dbo", "sp_EmitirDocumento")
	if _, ok := findHit(res.Items, "routine", rtKey); ok {
		t.Fatalf("routine matching only in SQL definition must be excluded when MatchIn=[human_note]")
	}
	ordKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "ventas", "Ordenes")
	ordHit, ok := findHit(res.Items, "object", ordKey)
	if !ok {
		t.Fatalf("expected %s in MatchIn=[human_note] results, got %v", ordKey, hitKeys(res.Items))
	}
	if ordHit.SnippetField != "human_note" {
		t.Fatalf("expected SnippetField=human_note, got %q", ordHit.SnippetField)
	}

	// Verify window <= 180 runes and valid UTF-8 with non-ASCII diacritics.
	var reconstructed strings.Builder
	hasMatch := false
	for _, seg := range ordHit.SnippetSegments {
		if !utf8.ValidString(seg.Text) {
			t.Fatalf("invalid UTF-8 in snippet segment: %q", seg.Text)
		}
		if seg.Match {
			hasMatch = true
		}
		reconstructed.WriteString(seg.Text)
	}
	if !hasMatch {
		t.Fatalf("expected at least one highlighted segment, got %+v", ordHit.SnippetSegments)
	}
	if gotRunes := utf8.RuneCountInString(reconstructed.String()); gotRunes > 180 {
		t.Fatalf("expected snippet <= 180 runes, got %d: %q", gotRunes, reconstructed.String())
	}

	// Verify raw HTML characters in human note are NEVER HTML-escaped in SnippetSegments.
	xssRes, err := idx.Search(context.Background(), SearchRequest{
		Query:   "onerror",
		MatchIn: []string{"human_note"},
	})
	if err != nil {
		t.Fatalf("Search xss text failed: %v", err)
	}
	montoKey := storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal")
	montoHit, ok := findHit(xssRes.Items, "column", montoKey)
	if !ok {
		t.Fatalf("expected %s for raw HTML query, got %v", montoKey, hitKeys(xssRes.Items))
	}
	var rawSnippet strings.Builder
	for _, seg := range montoHit.SnippetSegments {
		rawSnippet.WriteString(seg.Text)
	}
	if !strings.Contains(rawSnippet.String(), "<img src=x onerror=alert(1)>") {
		t.Fatalf("expected unescaped raw text in SnippetSegments, got %q", rawSnippet.String())
	}
	if strings.Contains(rawSnippet.String(), "&lt;") || strings.Contains(rawSnippet.String(), "&gt;") {
		t.Fatalf("SnippetSegments must never HTML-encode text, got %q", rawSnippet.String())
	}
}

func TestSearchWithoutQueryByFacetsAndPagination(t *testing.T) {
	ds := buildTestDataset()
	// Add extra critical decimal columns to test pagination (Limit/Offset/HasMore).
	for i := 1; i <= 3; i++ {
		colName := fmt.Sprintf("ExtraDecimal%d", i)
		ds.Columns = append(ds.Columns, storage.ColumnRecord{
			ID:         fmt.Sprintf("col-extra-%d", i),
			ObjectID:   "obj-facturas",
			OrdinalPos: 10 + i,
			Name:       colName,
			DataType:   "decimal(12,4)",
		})
		ds.Bookmarks = append(ds.Bookmarks, storage.CatalogBookmarkRecord{
			ID:         fmt.Sprintf("bm-extra-%d", i),
			TargetKind: "column",
			TargetID:   storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", colName),
			ServerID:   "srv-1",
			DatabaseID: "db-1",
			Tags:       []string{"marker:critical"},
		})
	}
	// Attach a dependency to MontoTotal as well to verify HasDependencies=true combined filter.
	ds.Dependencies = append(ds.Dependencies, storage.CatalogDependencyRecord{
		ID:         "dep-monto",
		SourceKind: "column",
		SourceKey:  storage.AnnotationKeyColumn("srv-1", "VentasDB", "dbo", "Facturas", "MontoTotal"),
		TargetKind: "external",
		TargetKey:  "Contabilidad ERP",
	})

	idx := openTestIndex(t, ds)

	// Combined facet filter with empty Query.
	faceted, err := idx.Search(context.Background(), SearchRequest{
		ServerID:        "srv-1",
		DatabaseID:      "db-1",
		Kinds:           []string{"column"},
		Marker:          "critical",
		HasDependencies: true,
		SchemaName:      "dbo",
		DataType:        "decimal",
		SortBy:          "name_asc",
	})
	if err != nil {
		t.Fatalf("Search facets failed: %v", err)
	}
	if faceted.Total != 1 || faceted.Items[0].ColumnName != "MontoTotal" {
		t.Fatalf("expected only MontoTotal matching combined facets, got total=%d items=%+v", faceted.Total, faceted.Items)
	}

	// Pagination over all critical decimal columns (4 items total: ExtraDecimal1..3 + MontoTotal).
	page1, err := idx.Search(context.Background(), SearchRequest{
		ServerID:   "srv-1",
		DatabaseID: "db-1",
		Kinds:      []string{"column"},
		Marker:     "critical",
		SchemaName: "dbo",
		DataType:   "decimal",
		SortBy:     "name_asc",
		Limit:      2,
		Offset:     0,
	})
	if err != nil {
		t.Fatalf("Search page1 failed: %v", err)
	}
	if page1.Total != 4 || !page1.HasMore || len(page1.Items) != 2 {
		t.Fatalf("expected Total=4 HasMore=true len=2, got Total=%d HasMore=%v len=%d", page1.Total, page1.HasMore, len(page1.Items))
	}

	page2, err := idx.Search(context.Background(), SearchRequest{
		ServerID:   "srv-1",
		DatabaseID: "db-1",
		Kinds:      []string{"column"},
		Marker:     "critical",
		SchemaName: "dbo",
		DataType:   "decimal",
		SortBy:     "name_asc",
		Limit:      2,
		Offset:     2,
	})
	if err != nil {
		t.Fatalf("Search page2 failed: %v", err)
	}
	if page2.Total != 4 || page2.HasMore || len(page2.Items) != 2 {
		t.Fatalf("expected Total=4 HasMore=false len=2 on page2, got Total=%d HasMore=%v len=%d", page2.Total, page2.HasMore, len(page2.Items))
	}
	if page1.Items[0].Title >= page1.Items[1].Title || page1.Items[1].Title >= page2.Items[0].Title || page2.Items[0].Title >= page2.Items[1].Title {
		t.Fatalf("expected strict ascending name_asc order across pages, got [%s, %s, %s, %s]",
			page1.Items[0].Title, page1.Items[1].Title, page2.Items[0].Title, page2.Items[1].Title)
	}
}

func TestIndexConcurrentSearchAndClose(t *testing.T) {
	idx, err := NewIndex(context.Background(), buildTestDataset())
	if err != nil {
		t.Fatalf("NewIndex: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, _ = idx.Search(context.Background(), SearchRequest{Query: "facturacion"})
			}
		}()
	}
	if err := idx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	wg.Wait()

	if err := idx.Close(); err != nil {
		t.Fatalf("second Close must be idempotent, got: %v", err)
	}
	if _, err := idx.Search(context.Background(), SearchRequest{Query: "facturacion"}); err == nil {
		t.Fatalf("expected Search on closed Index to return error")
	}
}

func TestSearchMultiColumnMatchInNFDAndEmptyDataset(t *testing.T) {
	ds := buildTestDataset()
	ds.Annotations = append(ds.Annotations, storage.AnnotationRecord{
		ID:         "ann-nfd",
		TargetKind: "database",
		TargetKey:  storage.AnnotationKeyDatabase("srv-1", "VentasDB"),
		Notes:      "Registro de ruta en camio\u0301n blindado",
		Source:     "human",
		UpdatedAt:  "2026-12-04T20:00:00Z",
	})
	idx := openTestIndex(t, ds)

	// Multi-column MatchIn works cleanly in modernc.org/sqlite FTS5.
	multiRes, err := idx.Search(context.Background(), SearchRequest{
		Query:   "cómo funciona corporativos",
		MatchIn: []string{"human_note", "native_desc"},
	})
	if err != nil {
		t.Fatalf("multi-column MatchIn failed: %v", err)
	}
	// Note: "funciona" is not in the dataset so AND returns 0 -> OR fallback triggers for "corporativos" (without "cómo").
	clientesKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Clientes")
	if _, ok := findHit(multiRes.Items, "object", clientesKey); !ok {
		t.Fatalf("expected %s via native_desc in multi-column MatchIn, got %v", clientesKey, hitKeys(multiRes.Items))
	}

	// Multi-column MatchIn with quoted phrases restricts cleanly to requested fields.
	phraseNativeRes, err := idx.Search(context.Background(), SearchRequest{
		Query:   `"clientes corporativos"`,
		MatchIn: []string{"human_note", "native_desc"},
	})
	if err != nil {
		t.Fatalf("multi-column MatchIn quoted phrase (native_desc) failed: %v", err)
	}
	if _, ok := findHit(phraseNativeRes.Items, "object", clientesKey); !ok {
		t.Fatalf("expected %s for quoted phrase in native_desc, got %v", clientesKey, hitKeys(phraseNativeRes.Items))
	}
	phraseHumanRes, err := idx.Search(context.Background(), SearchRequest{
		Query:   `"orden de compra"`,
		MatchIn: []string{"human_note", "native_desc"},
	})
	if err != nil {
		t.Fatalf("multi-column MatchIn quoted phrase (human_note) failed: %v", err)
	}
	facturasKey := storage.AnnotationKeyObject("srv-1", "VentasDB", "dbo", "Facturas")
	if _, ok := findHit(phraseHumanRes.Items, "object", facturasKey); !ok {
		t.Fatalf("expected %s for quoted phrase in human_note, got %v", facturasKey, hitKeys(phraseHumanRes.Items))
	}
	phraseSQLMiss, err := idx.Search(context.Background(), SearchRequest{
		Query:   `"facturación automatica"`,
		MatchIn: []string{"human_note", "native_desc"},
	})
	if err != nil {
		t.Fatalf("multi-column MatchIn quoted phrase SQL exclusion failed: %v", err)
	}
	if phraseSQLMiss.Total != 0 {
		t.Fatalf("expected SQL-only quoted phrase to be excluded by MatchIn=[human_note, native_desc], got %v", hitKeys(phraseSQLMiss.Items))
	}

	// Unknown MatchIn field returns clean 0 hits without error.
	badMatchIn, err := idx.Search(context.Background(), SearchRequest{
		Query:   "facturacion",
		MatchIn: []string{"nonexistent_field"},
	})
	if err != nil {
		t.Fatalf("invalid MatchIn returned error: %v", err)
	}
	if badMatchIn.Total != 0 || len(badMatchIn.Items) != 0 {
		t.Fatalf("expected 0 hits for invalid MatchIn, got %+v", badMatchIn)
	}

	// Unquoted NFD queries must keep combining marks attached to the token and fold NFD stopwords.
	nfdUnquoted, err := idx.Search(context.Background(), SearchRequest{
		Query: "co\u0301mo facturacio\u0301n",
	})
	if err != nil {
		t.Fatalf("unquoted NFD query failed: %v", err)
	}
	if nfdUnquoted.RelaxedMatch {
		t.Fatalf("expected RelaxedMatch == false for unquoted NFD query, got true")
	}
	factHit, ok := findHit(nfdUnquoted.Items, "object", facturasKey)
	if !ok {
		t.Fatalf("expected %s for unquoted NFD query, got %v", facturasKey, hitKeys(nfdUnquoted.Items))
	}
	matchedFact := ""
	for _, seg := range factHit.SnippetSegments {
		if seg.Match {
			matchedFact = seg.Text
			break
		}
	}
	if matchedFact != "facturación" {
		t.Fatalf("expected NFC highlight %q for unquoted NFD query, got %q (%+v)", "facturación", matchedFact, factHit.SnippetSegments)
	}

	nfdCamionQuery, err := idx.Search(context.Background(), SearchRequest{
		Query: "camio\u0301n",
	})
	if err != nil {
		t.Fatalf("unquoted NFD camion query failed: %v", err)
	}
	if nfdCamionQuery.RelaxedMatch {
		t.Fatalf("expected RelaxedMatch == false for unquoted NFD camion query")
	}
	if _, ok := findHit(nfdCamionQuery.Items, "object", facturasKey); !ok {
		t.Fatalf("expected NFC %s for unquoted NFD query camio\\u0301n, got %v", facturasKey, hitKeys(nfdCamionQuery.Items))
	}

	// NFD decomposed text highlights base rune + combining mark together without slicing mid-grapheme.
	nfdRes, err := idx.Search(context.Background(), SearchRequest{
		Query: "camión",
	})
	if err != nil {
		t.Fatalf("NFD search failed: %v", err)
	}
	db1Key := storage.AnnotationKeyDatabase("srv-1", "VentasDB")
	db1Hit, ok := findHit(nfdRes.Items, "database", db1Key)
	if !ok {
		t.Fatalf("expected %s for NFD query, got %v", db1Key, hitKeys(nfdRes.Items))
	}
	matchedNFD := ""
	for _, seg := range db1Hit.SnippetSegments {
		if seg.Match {
			matchedNFD = seg.Text
		}
	}
	if matchedNFD != "camio\u0301n" {
		t.Fatalf("expected NFD matched segment %q, got %q (%+v)", "camio\u0301n", matchedNFD, db1Hit.SnippetSegments)
	}

	// Long match span (>174 runes) clipped right before a combining mark must not orphan the base rune.
	longRunes := []rune(strings.Repeat("a", 176) + "o\u0301xyz")
	longSegs := sliceWindowSegments(longRunes, []runeSpan{{start: 0, end: len(longRunes)}}, maxSnippetRunes)
	var longCombined strings.Builder
	for _, seg := range longSegs {
		longCombined.WriteString(seg.Text)
	}
	if !strings.HasSuffix(longCombined.String(), "...") {
		t.Fatalf("expected trailing ellipsis on clipped long span, got %q", longCombined.String())
	}
	if body := strings.TrimSuffix(longCombined.String(), "..."); body != strings.Repeat("a", 176) {
		t.Fatalf("expected clipped body without orphaned base rune before Mn, got len=%d (%q)", utf8.RuneCountInString(body), body)
	}

	// SortBy updated_desc puts most recently updated entity first.
	updRes, err := idx.Search(context.Background(), SearchRequest{
		SortBy: "updated_desc",
		Limit:  5,
	})
	if err != nil {
		t.Fatalf("updated_desc search failed: %v", err)
	}
	if len(updRes.Items) < 2 || updRes.Items[0].CanonicalKey != db1Key {
		t.Fatalf("expected %s first under updated_desc, got %v", db1Key, hitKeys(updRes.Items))
	}

	// Empty dataset works cleanly.
	emptyIdx := openTestIndex(t, Dataset{})
	emptyRes, err := emptyIdx.Search(context.Background(), SearchRequest{Query: "anything"})
	if err != nil {
		t.Fatalf("empty dataset search failed: %v", err)
	}
	if emptyRes.Total != 0 || emptyRes.Items == nil || emptyRes.Facets.Schemas == nil {
		t.Fatalf("expected clean non-nil empty result, got %+v", emptyRes)
	}
}

func TestSearchMatchesLinkedApplicationNames(t *testing.T) {
	ds := buildTestDataset()
	dbKey := storage.AnnotationKeyDatabase("srv-1", "VentasDB")
	ds.Applications = []storage.ApplicationRecord{
		{ID: "app-erp", Name: "Portal Omnicanal", Slug: "portal-omnicanal"},
	}
	ds.ApplicationAssets = []storage.ApplicationAssetRecord{
		{ID: "aa-1", ApplicationID: "app-erp", AssetKind: "database", AssetKey: dbKey, DisplayName: "VentasDB"},
	}

	idx := openTestIndex(t, ds)
	res, err := idx.Search(context.Background(), SearchRequest{Query: "Omnicanal"})
	if err != nil {
		t.Fatalf("Search by linked application name failed: %v", err)
	}
	if _, ok := findHit(res.Items, "database", dbKey); !ok {
		t.Fatalf("expected database %s to match linked application name, got %v", dbKey, hitKeys(res.Items))
	}
}
