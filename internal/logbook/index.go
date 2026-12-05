package logbook

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"tejonmap/internal/storage"
)

const maxDefinitionRunes = 8000

type depLinkInfo struct {
	Record      storage.CatalogDependencyRecord
	SourceKind  string
	SourceKey   string
	SourceLabel string
	TargetKind  string
	TargetKey   string
	TargetLabel string
	Notes       string
	UpdatedAt   string
	IsExternal  bool
}

type docRecord struct {
	DocKey            string
	Kind              string
	EntityID          string
	CanonicalKey      string
	Title             string
	Breadcrumb        string
	ServerID          string
	ServerName        string
	ServerEngine      string
	DatabaseID        string
	DatabaseName      string
	ObjectID          string
	ObjectType        string
	SchemaName        string
	ObjectName        string
	ColumnName        string
	RoutineID         string
	RoutineType       string
	RoutineSignature  string
	SavedQueryID      string
	DataType          string
	IsPK              bool
	IsNullable        bool
	DefaultExpr       string
	CheckOrEnumValues string
	IsEncrypted       bool
	HumanNote         string
	AIDrafts          []storage.AnnotationRecord
	AIDraftText       string
	NativeDescription string
	Marker            string
	MarkerTags        []string
	BookmarkGroup     string
	BookmarkNotes     string
	BookmarkAccount   string
	MarkerText        string
	OutgoingDeps      []depLinkInfo
	IncomingDeps      []depLinkInfo
	DepText           string
	NameText          string
	ColumnMetaText    string
	Definition        string
	UpdatedAt         string
	HasHumanNote      bool
	HasAIDraft        bool
	HasDeclaredDep    bool
}

func (d *docRecord) isDocumented() bool {
	return isDocumentedDoc(d)
}

func isDocumentedDoc(d *docRecord) bool {
	if d == nil {
		return false
	}
	return d.HasHumanNote || d.HasAIDraft || d.HasDeclaredDep || d.Marker != "" || d.Kind == "saved_query"
}

func extractMarker(tags []string) string {
	for _, raw := range tags {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(clean, "marker:") {
			continue
		}
		tier := strings.TrimPrefix(clean, "marker:")
		switch tier {
		case "critical", "important", "review", "deprecated":
			return tier
		}
	}
	return ""
}

func stripMarkerTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(clean), "marker:") {
			continue
		}
		out = append(out, clean)
	}
	return out
}

func markerBilingualTerms(marker string) string {
	switch marker {
	case "critical":
		return "critical crítico"
	case "important":
		return "important importante"
	case "review":
		return "review revisar"
	case "deprecated":
		return "deprecated obsoleto"
	default:
		return ""
	}
}

// Index holds an ephemeral in-memory FTS5 search index and decrypted metadata for one workspace.
type Index struct {
	mu             sync.RWMutex
	memDB          *sql.DB
	closed         bool
	servers        []storage.ServerRecord
	srvByID        map[string]storage.ServerRecord
	databases      []storage.DatabaseRecord
	dbByID         map[string]storage.DatabaseRecord
	objects        []storage.DBObjectRecord
	columnsByObjID map[string][]storage.ColumnRecord
	routinesByDBID map[string][]storage.RoutineRecord
	savedQueries   []storage.SavedQueryRecord
	docs           []*docRecord
	byDocKey       map[string]*docRecord
}

// NewIndex builds an ephemeral :memory: SQLite FTS5 index from decrypted workspace records.
func NewIndex(ctx context.Context, ds Dataset) (*Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	idx := &Index{
		servers:        append([]storage.ServerRecord(nil), ds.Servers...),
		srvByID:        make(map[string]storage.ServerRecord, len(ds.Servers)),
		databases:      append([]storage.DatabaseRecord(nil), ds.Databases...),
		dbByID:         make(map[string]storage.DatabaseRecord, len(ds.Databases)),
		objects:        make([]storage.DBObjectRecord, 0, len(ds.Objects)),
		columnsByObjID: make(map[string][]storage.ColumnRecord),
		routinesByDBID: make(map[string][]storage.RoutineRecord),
		savedQueries:   append([]storage.SavedQueryRecord(nil), ds.SavedQueries...),
		docs:           make([]*docRecord, 0),
		byDocKey:       make(map[string]*docRecord),
	}

	srvNameCount := make(map[string]int, len(idx.servers))
	for _, srv := range idx.servers {
		idx.srvByID[srv.ID] = srv
		if n := strings.ToLower(strings.TrimSpace(srv.Name)); n != "" {
			srvNameCount[n]++
		}
	}
	uniqueServerName := func(srv storage.ServerRecord) bool {
		n := strings.ToLower(strings.TrimSpace(srv.Name))
		return n != "" && srvNameCount[n] == 1
	}

	for _, db := range idx.databases {
		idx.dbByID[db.ID] = db
	}

	objByID := make(map[string]storage.DBObjectRecord, len(ds.Objects))
	for _, obj := range ds.Objects {
		if obj.ParentObjectID != "" {
			continue
		}
		idx.objects = append(idx.objects, obj)
		objByID[obj.ID] = obj
	}

	for _, col := range ds.Columns {
		if _, ok := objByID[col.ObjectID]; !ok {
			continue
		}
		idx.columnsByObjID[col.ObjectID] = append(idx.columnsByObjID[col.ObjectID], col)
	}

	for _, rt := range ds.Routines {
		idx.routinesByDBID[rt.DatabaseID] = append(idx.routinesByDBID[rt.DatabaseID], rt)
	}

	annLookup := newLogbookAnnotationLookup(ds.Annotations)
	bmLookup := newLogbookBookmarkLookup(ds.Bookmarks)
	docAliasLookup := make(map[string]*docRecord)

	registerDoc := func(d *docRecord) {
		idx.docs = append(idx.docs, d)
		idx.byDocKey[d.DocKey] = d
		if d.Kind != "saved_query" {
			if d.CanonicalKey != "" {
				docAliasLookup[strings.ToLower(d.Kind+"|"+strings.TrimSpace(d.CanonicalKey))] = d
			}
			if d.EntityID != "" {
				k := strings.ToLower(d.Kind + "|" + strings.TrimSpace(d.EntityID))
				if _, exists := docAliasLookup[k]; !exists {
					docAliasLookup[k] = d
				}
			}
		}
	}

	// 1. Servers
	for _, srv := range idx.servers {
		canon := storage.AnnotationKeyServer(srv.ID)
		title := firstNonEmpty(srv.Name, srv.ID)
		var candKeys []string
		candKeys = append(candKeys, canon)
		if uniqueServerName(srv) {
			candKeys = append(candKeys, srv.Name)
		}
		humanNote, aiDrafts, aiDraftText, annUpdated := annLookup.collect("server", candKeys...)
		bm, hasBM := bmLookup.find("server", srv.ID, canon)
		marker, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		d := &docRecord{
			DocKey:          makeDocKey("server", srv.ID, canon),
			Kind:            "server",
			EntityID:        srv.ID,
			CanonicalKey:    canon,
			Title:           title,
			Breadcrumb:      title,
			ServerID:        srv.ID,
			ServerName:      title,
			ServerEngine:    string(srv.Engine),
			HumanNote:       humanNote,
			AIDrafts:        aiDrafts,
			AIDraftText:     aiDraftText,
			Marker:          marker,
			MarkerTags:      markerTags,
			BookmarkGroup:   bm.GroupName,
			BookmarkNotes:   bm.Notes,
			BookmarkAccount: bm.RecommendedAccount,
			MarkerText:      markerText,
			NameText:        title,
			ColumnMetaText:  joinNonEmptySpace(string(srv.Engine), srv.Host, srv.InstanceName, srv.DefaultDB),
			UpdatedAt:       maxTimestamp(srv.LastScannedAt, annUpdated, bmUpdated),
			HasHumanNote:    humanNote != "",
			HasAIDraft:      aiDraftText != "",
		}
		registerDoc(d)
	}

	// 2. Databases
	for _, db := range idx.databases {
		srv := idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		canon := storage.AnnotationKeyDatabase(db.ServerID, db.Name)
		candKeys := []string{canon, db.ID, joinScopedSlash(db.ServerID, db.ID)}
		if uniqueServerName(srv) {
			candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name))
		}
		humanNote, aiDrafts, aiDraftText, annUpdated := annLookup.collect("database", candKeys...)
		bm, hasBM := bmLookup.find("database", db.ID, canon)
		marker, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		title := firstNonEmpty(db.Name, db.ID)
		d := &docRecord{
			DocKey:          makeDocKey("database", db.ID, canon),
			Kind:            "database",
			EntityID:        db.ID,
			CanonicalKey:    canon,
			Title:           title,
			Breadcrumb:      joinNonEmptyBreadcrumb(srvName, title),
			ServerID:        db.ServerID,
			ServerName:      srvName,
			ServerEngine:    string(srv.Engine),
			DatabaseID:      db.ID,
			DatabaseName:    db.Name,
			HumanNote:       humanNote,
			AIDrafts:        aiDrafts,
			AIDraftText:     aiDraftText,
			Marker:          marker,
			MarkerTags:      markerTags,
			BookmarkGroup:   bm.GroupName,
			BookmarkNotes:   bm.Notes,
			BookmarkAccount: bm.RecommendedAccount,
			MarkerText:      markerText,
			NameText:        title,
			ColumnMetaText:  joinNonEmptySpace(db.State, db.Owner, db.Collation),
			UpdatedAt:       maxTimestamp(db.LastSeenAt, annUpdated, bmUpdated),
			HasHumanNote:    humanNote != "",
			HasAIDraft:      aiDraftText != "",
		}
		registerDoc(d)
	}

	// 3. Objects (top-level only) & 4. Columns
	for _, obj := range idx.objects {
		db := idx.dbByID[obj.DatabaseID]
		srv := idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		qName := storage.QualifiedObjectName(obj.SchemaName, obj.Name)
		canon := storage.AnnotationKeyObject(db.ServerID, db.Name, obj.SchemaName, obj.Name)

		candKeys := []string{
			canon,
			obj.ID,
			joinScopedSlash(db.ServerID, db.ID, qName),
		}
		if obj.SchemaName != "" {
			candKeys = append(candKeys,
				joinScopedSlash(db.ServerID, db.Name, obj.SchemaName, obj.Name),
				joinScopedSlash(db.ServerID, db.ID, obj.SchemaName, obj.Name),
			)
		}
		if uniqueServerName(srv) {
			candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name, qName))
			if obj.SchemaName != "" {
				candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name, obj.SchemaName, obj.Name))
			}
		}

		humanNote, aiDrafts, aiDraftText, annUpdated := annLookup.collect("object", candKeys...)
		bm, hasBM := bmLookup.find("object", obj.ID, canon)
		marker, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		objDoc := &docRecord{
			DocKey:            makeDocKey("object", obj.ID, canon),
			Kind:              "object",
			EntityID:          obj.ID,
			CanonicalKey:      canon,
			Title:             qName,
			Breadcrumb:        joinNonEmptyBreadcrumb(srvName, db.Name, qName),
			ServerID:          db.ServerID,
			ServerName:        srvName,
			ServerEngine:      string(srv.Engine),
			DatabaseID:        obj.DatabaseID,
			DatabaseName:      db.Name,
			ObjectID:          obj.ID,
			ObjectType:        obj.ObjectType,
			SchemaName:        obj.SchemaName,
			ObjectName:        obj.Name,
			HumanNote:         humanNote,
			AIDrafts:          aiDrafts,
			AIDraftText:       aiDraftText,
			NativeDescription: strings.TrimSpace(obj.Description),
			Marker:            marker,
			MarkerTags:        markerTags,
			BookmarkGroup:     bm.GroupName,
			BookmarkNotes:     bm.Notes,
			BookmarkAccount:   bm.RecommendedAccount,
			MarkerText:        markerText,
			NameText:          qName,
			ColumnMetaText:    strings.TrimSpace(obj.ObjectType),
			UpdatedAt:         maxTimestamp(obj.LastSeenAt, annUpdated, bmUpdated),
			HasHumanNote:      humanNote != "",
			HasAIDraft:        aiDraftText != "",
		}
		registerDoc(objDoc)

		for _, col := range idx.columnsByObjID[obj.ID] {
			colCanon := storage.AnnotationKeyColumn(db.ServerID, db.Name, obj.SchemaName, obj.Name, col.Name)
			qCol := qName + "." + col.Name
			colCandKeys := []string{
				colCanon,
				col.ID,
				joinScopedSlash(db.ServerID, db.ID, qCol),
				joinScopedSlash(obj.ID, col.Name),
			}
			if obj.SchemaName != "" {
				colCandKeys = append(colCandKeys,
					joinScopedSlash(db.ServerID, db.Name, obj.SchemaName, obj.Name, col.Name),
					joinScopedSlash(db.ServerID, db.ID, obj.SchemaName, obj.Name, col.Name),
				)
			}
			if uniqueServerName(srv) {
				colCandKeys = append(colCandKeys, joinScopedSlash(srv.Name, db.Name, qCol))
				if obj.SchemaName != "" {
					colCandKeys = append(colCandKeys, joinScopedSlash(srv.Name, db.Name, obj.SchemaName, obj.Name, col.Name))
				}
			}

			cHuman, cDrafts, cDraftText, cAnnUpdated := annLookup.collect("column", colCandKeys...)
			// Columns use canonicalKey as target_id in catalog_bookmarks, with UUID fallback.
			cBM, cHasBM := bmLookup.find("column", colCanon, col.ID)
			cMarker, cMarkerTags, cMarkerText, cBMUpdated := resolveBookmarkData(cBM, cHasBM)

			nullTag := "NOT NULL"
			if col.IsNullable {
				nullTag = "NULL nullable"
			}
			pkTag := ""
			if col.IsPK {
				pkTag = "PK primary_key"
			}

			colDoc := &docRecord{
				DocKey:            makeDocKey("column", col.ID, colCanon),
				Kind:              "column",
				EntityID:          col.ID,
				CanonicalKey:      colCanon,
				Title:             qCol,
				Breadcrumb:        joinNonEmptyBreadcrumb(srvName, db.Name, qCol),
				ServerID:          db.ServerID,
				ServerName:        srvName,
				ServerEngine:      string(srv.Engine),
				DatabaseID:        obj.DatabaseID,
				DatabaseName:      db.Name,
				ObjectID:          obj.ID,
				ObjectType:        obj.ObjectType,
				SchemaName:        obj.SchemaName,
				ObjectName:        obj.Name,
				ColumnName:        col.Name,
				DataType:          col.DataType,
				IsPK:              col.IsPK,
				IsNullable:        col.IsNullable,
				DefaultExpr:       col.DefaultExpr,
				CheckOrEnumValues: col.CheckOrEnumValues,
				HumanNote:         cHuman,
				AIDrafts:          cDrafts,
				AIDraftText:       cDraftText,
				NativeDescription: strings.TrimSpace(col.Description),
				Marker:            cMarker,
				MarkerTags:        cMarkerTags,
				BookmarkGroup:     cBM.GroupName,
				BookmarkNotes:     cBM.Notes,
				BookmarkAccount:   cBM.RecommendedAccount,
				MarkerText:        cMarkerText,
				NameText:          col.Name,
				ColumnMetaText:    joinNonEmptySpace(qName, col.DataType, pkTag, nullTag, col.DefaultExpr, col.CheckOrEnumValues),
				UpdatedAt:         maxTimestamp(obj.LastSeenAt, cAnnUpdated, cBMUpdated),
				HasHumanNote:      cHuman != "",
				HasAIDraft:        cDraftText != "",
			}
			registerDoc(colDoc)
		}
	}

	// 5. Routines
	for _, rt := range ds.Routines {
		db := idx.dbByID[rt.DatabaseID]
		srv := idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		qName := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
		canon := storage.AnnotationKeyRoutine(db.ServerID, db.Name, rt.SchemaName, rt.Name)

		candKeys := []string{
			canon,
			rt.ID,
			joinScopedSlash(db.ServerID, db.ID, qName),
		}
		if rt.SchemaName != "" {
			candKeys = append(candKeys,
				joinScopedSlash(db.ServerID, db.Name, rt.SchemaName, rt.Name),
				joinScopedSlash(db.ServerID, db.ID, rt.SchemaName, rt.Name),
			)
		}
		if uniqueServerName(srv) {
			candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name, qName))
			if rt.SchemaName != "" {
				candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name, rt.SchemaName, rt.Name))
			}
		}

		humanNote, aiDrafts, aiDraftText, annUpdated := annLookup.collect("routine", candKeys...)
		bm, hasBM := bmLookup.find("routine", rt.ID, canon)
		marker, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		rtDoc := &docRecord{
			DocKey:            makeDocKey("routine", rt.ID, canon),
			Kind:              "routine",
			EntityID:          rt.ID,
			CanonicalKey:      canon,
			Title:             qName,
			Breadcrumb:        joinNonEmptyBreadcrumb(srvName, db.Name, qName),
			ServerID:          db.ServerID,
			ServerName:        srvName,
			ServerEngine:      string(srv.Engine),
			DatabaseID:        rt.DatabaseID,
			DatabaseName:      db.Name,
			SchemaName:        rt.SchemaName,
			ObjectName:        rt.Name,
			RoutineID:         rt.ID,
			RoutineType:       rt.RoutineType,
			RoutineSignature:  rt.Signature,
			IsEncrypted:       rt.IsEncrypted,
			HumanNote:         humanNote,
			AIDrafts:          aiDrafts,
			AIDraftText:       aiDraftText,
			NativeDescription: strings.TrimSpace(rt.Description),
			Marker:            marker,
			MarkerTags:        markerTags,
			BookmarkGroup:     bm.GroupName,
			BookmarkNotes:     bm.Notes,
			BookmarkAccount:   bm.RecommendedAccount,
			MarkerText:        markerText,
			NameText:          qName,
			ColumnMetaText:    joinNonEmptySpace(rt.RoutineType, rt.Signature),
			Definition:        truncateRunes(rt.Definition, maxDefinitionRunes),
			UpdatedAt:         maxTimestamp(rt.LastSeenAt, annUpdated, bmUpdated),
			HasHumanNote:      humanNote != "",
			HasAIDraft:        aiDraftText != "",
		}
		registerDoc(rtDoc)
	}

	// 6. Saved queries
	for _, sq := range idx.savedQueries {
		srvID := strings.TrimSpace(sq.ServerID)
		srv := idx.srvByID[srvID]
		srvName := firstNonEmpty(srv.Name, srvID)

		dbID := strings.TrimSpace(sq.DatabaseID)
		dbName := strings.TrimSpace(sq.DatabaseName)
		if dbID != "" {
			if db, ok := idx.dbByID[dbID]; ok {
				if dbName == "" {
					dbName = db.Name
				}
				if srvID == "" {
					srvID = db.ServerID
					srv = idx.srvByID[srvID]
					srvName = firstNonEmpty(srv.Name, srvID)
				}
			}
		} else if srvID != "" && dbName != "" {
			for _, db := range idx.databases {
				if db.ServerID == srvID && strings.EqualFold(db.Name, dbName) {
					dbID = db.ID
					dbName = db.Name
					break
				}
			}
		}

		canon := "saved_query|" + sq.ID
		title := firstNonEmpty(sq.Title, sq.ID)
		markerParts := make([]string, 0, len(sq.Tags)+2)
		if sq.GroupName != "" {
			markerParts = append(markerParts, sq.GroupName)
		}
		markerParts = append(markerParts, sq.Tags...)

		sqDoc := &docRecord{
			DocKey:            canon,
			Kind:              "saved_query",
			EntityID:          sq.ID,
			CanonicalKey:      canon,
			Title:             title,
			Breadcrumb:        joinNonEmptyBreadcrumb(srvName, dbName, title),
			ServerID:          srvID,
			ServerName:        srvName,
			ServerEngine:      string(srv.Engine),
			DatabaseID:        dbID,
			DatabaseName:      dbName,
			SavedQueryID:      sq.ID,
			NativeDescription: strings.TrimSpace(sq.Description),
			MarkerTags:        append([]string(nil), sq.Tags...),
			BookmarkGroup:     sq.GroupName,
			BookmarkAccount:   sq.RecommendedAccount,
			MarkerText:        strings.Join(markerParts, " "),
			NameText:          title,
			ColumnMetaText:    joinNonEmptySpace(dbName, sq.RecommendedAccount),
			Definition:        truncateRunes(sq.SQLText, maxDefinitionRunes),
			UpdatedAt:         maxTimestamp(sq.UpdatedAt, sq.CreatedAt),
		}
		registerDoc(sqDoc)
	}

	// 7. Attach outgoing and incoming declared dependencies in deterministic order.
	sortedDeps := append([]storage.CatalogDependencyRecord(nil), ds.Dependencies...)
	sort.Slice(sortedDeps, func(i, j int) bool {
		if sortedDeps[i].SourceKind != sortedDeps[j].SourceKind {
			return sortedDeps[i].SourceKind < sortedDeps[j].SourceKind
		}
		if sortedDeps[i].SourceKey != sortedDeps[j].SourceKey {
			return sortedDeps[i].SourceKey < sortedDeps[j].SourceKey
		}
		if sortedDeps[i].TargetKind != sortedDeps[j].TargetKind {
			return sortedDeps[i].TargetKind < sortedDeps[j].TargetKind
		}
		if sortedDeps[i].TargetKey != sortedDeps[j].TargetKey {
			return sortedDeps[i].TargetKey < sortedDeps[j].TargetKey
		}
		return sortedDeps[i].ID < sortedDeps[j].ID
	})

	depTextByDocKey := make(map[string][]string)
	for _, dep := range sortedDeps {
		link := depLinkInfo{
			Record:      dep,
			SourceKind:  strings.ToLower(strings.TrimSpace(dep.SourceKind)),
			SourceKey:   strings.TrimSpace(dep.SourceKey),
			SourceLabel: formatReadableEndpoint(dep.SourceKind, dep.SourceKey, idx.srvByID),
			TargetKind:  strings.ToLower(strings.TrimSpace(dep.TargetKind)),
			TargetKey:   strings.TrimSpace(dep.TargetKey),
			TargetLabel: formatReadableEndpoint(dep.TargetKind, dep.TargetKey, idx.srvByID),
			Notes:       strings.TrimSpace(dep.Notes),
			UpdatedAt:   strings.TrimSpace(dep.UpdatedAt),
			IsExternal:  strings.EqualFold(strings.TrimSpace(dep.TargetKind), "external"),
		}

		if srcDoc, ok := docAliasLookup[strings.ToLower(link.SourceKind+"|"+link.SourceKey)]; ok {
			srcDoc.OutgoingDeps = append(srcDoc.OutgoingDeps, link)
			srcDoc.HasDeclaredDep = true
			srcDoc.UpdatedAt = maxTimestamp(srcDoc.UpdatedAt, link.UpdatedAt)
			if txt := joinNonEmptySpace(link.TargetLabel, link.Notes); txt != "" {
				depTextByDocKey[srcDoc.DocKey] = append(depTextByDocKey[srcDoc.DocKey], "-> "+txt)
			}
		}
		if !link.IsExternal {
			if dstDoc, ok := docAliasLookup[strings.ToLower(link.TargetKind+"|"+link.TargetKey)]; ok {
				dstDoc.IncomingDeps = append(dstDoc.IncomingDeps, link)
				dstDoc.HasDeclaredDep = true
				dstDoc.UpdatedAt = maxTimestamp(dstDoc.UpdatedAt, link.UpdatedAt)
				if txt := joinNonEmptySpace(link.SourceLabel, link.Notes); txt != "" {
					depTextByDocKey[dstDoc.DocKey] = append(depTextByDocKey[dstDoc.DocKey], "<- "+txt)
				}
			}
		}
	}
	for docKey, lines := range depTextByDocKey {
		if d, ok := idx.byDocKey[docKey]; ok {
			d.DepText = strings.Join(lines, "\n")
		}
	}

	// 8. Build ephemeral :memory: SQLite FTS5 index.
	memDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("open logbook fts5 memory db: %w", err)
	}
	memDB.SetMaxOpenConns(1)

	if err := populateFTS5(ctx, memDB, idx.docs); err != nil {
		_ = memDB.Close()
		return nil, err
	}
	idx.memDB = memDB
	return idx, nil
}

func populateFTS5(ctx context.Context, memDB *sql.DB, docs []*docRecord) error {
	if _, err := memDB.ExecContext(ctx, `
		CREATE VIRTUAL TABLE logbook_docs USING fts5(
			doc_key UNINDEXED,
			name_col,
			human_note_col,
			ai_draft_col,
			native_desc_col,
			dep_col,
			marker_tags_col,
			column_meta_col,
			definition_col,
			tokenize = 'unicode61 remove_diacritics 2'
		)
	`); err != nil {
		return fmt.Errorf("create logbook_docs fts5 table: %w", err)
	}

	if len(docs) == 0 {
		return nil
	}

	tx, err := memDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin fts5 tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO logbook_docs (
			doc_key, name_col, human_note_col, ai_draft_col, native_desc_col,
			dep_col, marker_tags_col, column_meta_col, definition_col
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare fts5 insert: %w", err)
	}
	defer stmt.Close()

	for _, d := range docs {
		if _, err := stmt.ExecContext(ctx,
			d.DocKey,
			d.NameText,
			d.HumanNote,
			d.AIDraftText,
			d.NativeDescription,
			d.DepText,
			d.MarkerText,
			d.ColumnMetaText,
			d.Definition,
		); err != nil {
			return fmt.Errorf("insert fts5 doc %s: %w", d.DocKey, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit fts5 tx: %w", err)
	}
	return nil
}

// Close closes the in-memory FTS5 database and clears decrypted slices so RAM is released immediately.
func (idx *Index) Close() error {
	if idx == nil {
		return nil
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.closed {
		return nil
	}
	idx.closed = true
	var closeErr error
	if idx.memDB != nil {
		closeErr = idx.memDB.Close()
		idx.memDB = nil
	}
	idx.servers = nil
	idx.srvByID = nil
	idx.databases = nil
	idx.dbByID = nil
	idx.objects = nil
	idx.columnsByObjID = nil
	idx.routinesByDBID = nil
	idx.savedQueries = nil
	idx.docs = nil
	idx.byDocKey = nil
	return closeErr
}

type logbookAnnotationLookup struct {
	byKindKey map[string][]storage.AnnotationRecord
}

func newLogbookAnnotationLookup(anns []storage.AnnotationRecord) *logbookAnnotationLookup {
	l := &logbookAnnotationLookup{
		byKindKey: make(map[string][]storage.AnnotationRecord, len(anns)),
	}
	for _, a := range anns {
		k := strings.ToLower(strings.TrimSpace(a.TargetKind)) + "|" + strings.ToLower(strings.TrimSpace(a.TargetKey))
		l.byKindKey[k] = append(l.byKindKey[k], a)
	}
	return l
}

func (l *logbookAnnotationLookup) collect(kind string, candidateKeys ...string) (
	humanNote string,
	aiDrafts []storage.AnnotationRecord,
	aiDraftText string,
	latestUpdatedAt string,
) {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	seen := make(map[string]struct{})
	var humanParts []string
	var aiParts []string

	for _, rawKey := range candidateKeys {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if k == "" {
			continue
		}
		for _, a := range l.byKindKey[normKind+"|"+k] {
			uniq := a.ID
			if uniq == "" {
				uniq = a.TargetKind + "|" + a.TargetKey + "|" + a.Source + "|" + a.Notes
			}
			if _, ok := seen[uniq]; ok {
				continue
			}
			seen[uniq] = struct{}{}
			latestUpdatedAt = maxTimestamp(latestUpdatedAt, a.UpdatedAt)
			notes := strings.TrimSpace(a.Notes)
			if notes == "" {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(a.Source), "ai_draft") {
				aiDrafts = append(aiDrafts, a)
				aiParts = append(aiParts, notes)
			} else {
				humanParts = append(humanParts, notes)
			}
		}
	}
	return strings.Join(humanParts, "\n"), aiDrafts, strings.Join(aiParts, "\n"), latestUpdatedAt
}

type logbookBookmarkLookup struct {
	byTarget map[string]storage.CatalogBookmarkRecord
}

func newLogbookBookmarkLookup(bookmarks []storage.CatalogBookmarkRecord) *logbookBookmarkLookup {
	l := &logbookBookmarkLookup{
		byTarget: make(map[string]storage.CatalogBookmarkRecord, len(bookmarks)),
	}
	for _, bm := range bookmarks {
		k := strings.ToLower(strings.TrimSpace(bm.TargetKind)) + "|" + strings.ToLower(strings.TrimSpace(bm.TargetID))
		if _, exists := l.byTarget[k]; !exists {
			l.byTarget[k] = bm
		}
	}
	return l
}

func (l *logbookBookmarkLookup) find(kind string, candidateIDs ...string) (storage.CatalogBookmarkRecord, bool) {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	for _, rawID := range candidateIDs {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if id == "" {
			continue
		}
		if bm, ok := l.byTarget[normKind+"|"+id]; ok {
			return bm, true
		}
	}
	return storage.CatalogBookmarkRecord{}, false
}

func resolveBookmarkData(bm storage.CatalogBookmarkRecord, ok bool) (marker string, tags []string, markerText string, updatedAt string) {
	if !ok {
		return "", nil, "", ""
	}
	marker = extractMarker(bm.Tags)
	tags = stripMarkerTags(bm.Tags)
	var parts []string
	if bilingual := markerBilingualTerms(marker); bilingual != "" {
		parts = append(parts, bilingual)
	}
	parts = append(parts, tags...)
	if g := strings.TrimSpace(bm.GroupName); g != "" {
		parts = append(parts, g)
	}
	if acct := strings.TrimSpace(bm.RecommendedAccount); acct != "" {
		parts = append(parts, acct)
	}
	if n := strings.TrimSpace(bm.Notes); n != "" {
		parts = append(parts, n)
	}
	return marker, tags, strings.Join(parts, " "), strings.TrimSpace(bm.UpdatedAt)
}

func formatReadableEndpoint(kind, rawKey string, srvByID map[string]storage.ServerRecord) string {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	trimmedKey := strings.TrimSpace(rawKey)
	if normKind == "external" || trimmedKey == "" {
		return trimmedKey
	}
	parsed, ok := storage.ParseAnnotationKey(normKind, trimmedKey)
	if !ok {
		return trimmedKey
	}
	srvName := parsed.ServerID
	if srv, exists := srvByID[parsed.ServerID]; exists && strings.TrimSpace(srv.Name) != "" {
		srvName = srv.Name
	}
	parts := []string{srvName}
	if parsed.DatabaseName != "" {
		parts = append(parts, parsed.DatabaseName)
	}
	if parsed.ObjectOrRoutine != "" {
		qObj := storage.QualifiedObjectName(parsed.SchemaName, parsed.ObjectOrRoutine)
		if parsed.ColumnName != "" {
			qObj += "." + parsed.ColumnName
		}
		parts = append(parts, qObj)
	}
	return strings.Join(parts, " / ")
}

func makeDocKey(kind, entityID, canonicalKey string) string {
	id := strings.TrimSpace(entityID)
	if id != "" {
		return kind + "|" + id
	}
	return kind + "|" + canonicalKey
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}

func joinScopedSlash(parts ...string) string {
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			return ""
		}
		clean = append(clean, t)
	}
	return strings.Join(clean, "/")
}

func joinNonEmptySpace(parts ...string) string {
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, " ")
}

func joinNonEmptyBreadcrumb(parts ...string) string {
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, " / ")
}

func maxTimestamp(vals ...string) string {
	best := ""
	for _, v := range vals {
		t := strings.TrimSpace(v)
		if t != "" && t > best {
			best = t
		}
	}
	return best
}
