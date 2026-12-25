package logbook

import (
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

type dbDocsBucket struct {
	dbDoc        *docRecord
	objects      []*docRecord
	colsByObjKey map[string][]*docRecord
	routines     []*docRecord
	savedQueries []storage.SavedQueryRecord
}

// Overview returns summaries for every workspace database and the consolidated knowledge sheet
// for either the requested databaseID or the smartest default within serverID (or workspace-wide).
func (idx *Index) Overview(serverID, databaseID string) Overview {
	empty := Overview{Databases: []DatabaseSummary{}}
	if idx == nil {
		return empty
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	if idx.closed {
		return empty
	}

	buckets := idx.groupDocsByDatabase()
	colOrdinalByKey := idx.buildColumnOrdinalMap()

	summaries := make([]DatabaseSummary, 0, len(idx.databases))
	for _, db := range idx.databases {
		summaries = append(summaries, idx.buildDatabaseSummary(db, buckets[db.ID]))
	}
	sortDatabaseSummaries(summaries)

	activeID := selectActiveDatabaseID(summaries, idx.dbByID, strings.TrimSpace(serverID), strings.TrimSpace(databaseID))
	var activeDetail *DatabaseDetail
	if activeID != "" {
		if db, ok := idx.dbByID[activeID]; ok {
			activeDetail = buildDatabaseDetail(db, findSummaryByID(summaries, activeID), buckets[activeID], colOrdinalByKey, idx.objects)
		}
	}

	return Overview{
		Databases:      summaries,
		ActiveDatabase: activeDetail,
	}
}

func (idx *Index) groupDocsByDatabase() map[string]*dbDocsBucket {
	buckets := make(map[string]*dbDocsBucket, len(idx.databases))
	ensureBucket := func(dbID string) *dbDocsBucket {
		b, ok := buckets[dbID]
		if !ok {
			b = &dbDocsBucket{colsByObjKey: make(map[string][]*docRecord)}
			buckets[dbID] = b
		}
		return b
	}

	for _, d := range idx.docs {
		if d.DatabaseID == "" {
			continue
		}
		b := ensureBucket(d.DatabaseID)
		switch d.Kind {
		case "database":
			b.dbDoc = d
		case "object":
			b.objects = append(b.objects, d)
		case "column":
			objRef := objectBucketKey(d)
			b.colsByObjKey[objRef] = append(b.colsByObjKey[objRef], d)
		case "routine":
			b.routines = append(b.routines, d)
		}
	}

	dbIDBySrvName := make(map[string]string, len(idx.databases))
	for _, db := range idx.databases {
		key := db.ServerID + "|" + strings.ToLower(strings.TrimSpace(db.Name))
		if _, exists := dbIDBySrvName[key]; !exists {
			dbIDBySrvName[key] = db.ID
		}
	}

	for _, sq := range idx.savedQueries {
		if targetDBID := resolveSavedQueryDBID(sq, idx.dbByID, dbIDBySrvName); targetDBID != "" {
			b := ensureBucket(targetDBID)
			b.savedQueries = append(b.savedQueries, copySavedQuery(sq))
		}
	}
	return buckets
}

func resolveSavedQueryDBID(
	sq storage.SavedQueryRecord,
	dbByID map[string]storage.DatabaseRecord,
	dbIDBySrvName map[string]string,
) string {
	if sqDBID := strings.TrimSpace(sq.DatabaseID); sqDBID != "" {
		if _, ok := dbByID[sqDBID]; ok {
			return sqDBID
		}
		return ""
	}
	srvID := strings.TrimSpace(sq.ServerID)
	dbName := strings.ToLower(strings.TrimSpace(sq.DatabaseName))
	if srvID == "" || dbName == "" {
		return ""
	}
	return dbIDBySrvName[srvID+"|"+dbName]
}

func (idx *Index) buildColumnOrdinalMap() map[string]int {
	objByID := make(map[string]storage.DBObjectRecord, len(idx.objects))
	for _, obj := range idx.objects {
		objByID[obj.ID] = obj
	}
	ordinals := make(map[string]int)
	for objID, cols := range idx.columnsByObjID {
		obj := objByID[objID]
		db := idx.dbByID[obj.DatabaseID]
		for _, col := range cols {
			colCanon := storage.AnnotationKeyColumn(db.ServerID, db.Name, obj.SchemaName, obj.Name, col.Name)
			ordinals[makeDocKey("column", col.ID, colCanon)] = col.OrdinalPos
		}
	}
	return ordinals
}

func (idx *Index) buildDatabaseSummary(db storage.DatabaseRecord, b *dbDocsBucket) DatabaseSummary {
	srv := idx.srvByID[db.ServerID]
	sum := DatabaseSummary{
		ServerID:     db.ServerID,
		ServerName:   firstNonEmpty(srv.Name, db.ServerID),
		ServerEngine: string(srv.Engine),
		DatabaseID:   db.ID,
		DatabaseName: db.Name,
		CanonicalKey: storage.AnnotationKeyDatabase(db.ServerID, db.Name),
		SizeMB:       storage.RoundStorageMB(db.SizeMB),
		SizeMeasured: storage.IsDatabaseSizeMeasured(db.SizeMB, db.MetadataJSON),
		UpdatedAt:    strings.TrimSpace(db.LastSeenAt),
	}
	if stInfo, ok := storage.ExtractDatabaseStorage(db.MetadataJSON); ok {
		infoCopy := stInfo
		sum.Storage = &infoCopy
	}
	if act, ok := idx.dbActivityByID[db.ID]; ok {
		actCopy := act
		sum.Activity = &actCopy
	}
	if b == nil {
		return sum
	}
	if b.dbDoc != nil {
		sum.ServerName = b.dbDoc.ServerName
		sum.ServerEngine = b.dbDoc.ServerEngine
		sum.CanonicalKey = b.dbDoc.CanonicalKey
		sum.HumanNote = b.dbDoc.HumanNote
		sum.HasAIDraft = b.dbDoc.HasAIDraft
		sum.Marker = b.dbDoc.Marker
		sum.DBStatus = b.dbDoc.DBStatus
		sum.DatabaseState = b.dbDoc.DatabaseState
		sum.OutgoingDepCount = len(b.dbDoc.OutgoingDeps)
		sum.IncomingDepCount = len(b.dbDoc.IncomingDeps)
		sum.UpdatedAt = maxTimestamp(sum.UpdatedAt, b.dbDoc.UpdatedAt)
	}
	tallyObjectAndColumnCoverage(&sum, b)
	tallyRoutineAndQueryCoverage(&sum, b)
	return sum
}

func tallyObjectAndColumnCoverage(sum *DatabaseSummary, b *dbDocsBucket) {
	sum.ObjectCount = len(b.objects)
	for _, obj := range b.objects {
		if obj.isDocumented() {
			sum.DocumentedObjects++
			sum.UpdatedAt = maxTimestamp(sum.UpdatedAt, obj.UpdatedAt)
		}
		for _, col := range b.colsByObjKey[objectBucketKey(obj)] {
			if col.isDocumented() {
				sum.DocumentedColumns++
				sum.UpdatedAt = maxTimestamp(sum.UpdatedAt, col.UpdatedAt)
			}
		}
	}
}

func tallyRoutineAndQueryCoverage(sum *DatabaseSummary, b *dbDocsBucket) {
	sum.RoutineCount = len(b.routines)
	for _, rt := range b.routines {
		if rt.isDocumented() {
			sum.DocumentedRoutines++
			sum.UpdatedAt = maxTimestamp(sum.UpdatedAt, rt.UpdatedAt)
		}
	}
	sum.SavedQueryCount = len(b.savedQueries)
	for _, sq := range b.savedQueries {
		sum.UpdatedAt = maxTimestamp(sum.UpdatedAt, sq.UpdatedAt, sq.CreatedAt)
	}
}

func buildDatabaseDetail(
	db storage.DatabaseRecord,
	sum DatabaseSummary,
	b *dbDocsBucket,
	colOrdinalByKey map[string]int,
	allObjects []storage.DBObjectRecord,
) *DatabaseDetail {
	detail := &DatabaseDetail{
		ServerID:                 sum.ServerID,
		ServerName:               sum.ServerName,
		ServerEngine:             sum.ServerEngine,
		DatabaseID:               db.ID,
		DatabaseName:             db.Name,
		CanonicalKey:             sum.CanonicalKey,
		HumanNote:                sum.HumanNote,
		AIDrafts:                 make([]storage.AnnotationRecord, 0),
		Marker:                   sum.Marker,
		DBStatus:                 sum.DBStatus,
		DatabaseState:            sum.DatabaseState,
		SizeMB:                   sum.SizeMB,
		SizeMeasured:             sum.SizeMeasured,
		Storage:                  sum.Storage,
		Activity:                 sum.Activity,
		TopObjectsBySize:         buildTopObjectsBySize(db.ID, allObjects, 15),
		TotalObjects:             sum.ObjectCount,
		TotalRoutines:            sum.RoutineCount,
		DocumentedObjectCount:    sum.DocumentedObjects,
		DocumentedColumnCount:    sum.DocumentedColumns,
		DocumentedRoutineCount:   sum.DocumentedRoutines,
		UndocumentedObjectCount:  sum.ObjectCount - sum.DocumentedObjects,
		UndocumentedRoutineCount: sum.RoutineCount - sum.DocumentedRoutines,
		DocumentedObjects:        make([]DocumentedObjectItem, 0),
		DocumentedRoutines:       make([]DocumentedRoutineItem, 0),
		DatabaseDependencies:     make([]DependencySummary, 0),
		IncomingDependencies:     make([]DependencySummary, 0),
		SavedQueries:             make([]storage.SavedQueryRecord, 0),
	}
	if b == nil {
		return detail
	}
	if b.dbDoc != nil {
		detail.AIDrafts = copyAnnotations(b.dbDoc.AIDrafts)
		detail.DatabaseDependencies = toDependencySummaries(b.dbDoc.OutgoingDeps, false)
		detail.IncomingDependencies = toDependencySummaries(b.dbDoc.IncomingDeps, true)
	}
	detail.DocumentedObjects = buildDocumentedObjectItems(b, colOrdinalByKey)
	detail.DocumentedRoutines = buildDocumentedRoutineItems(b.routines)
	detail.SavedQueries = sortSavedQueries(b.savedQueries)
	return detail
}

func buildDocumentedObjectItems(b *dbDocsBucket, colOrdinalByKey map[string]int) []DocumentedObjectItem {
	items := make([]DocumentedObjectItem, 0, len(b.objects))
	for _, obj := range b.objects {
		annotatedCols := buildAnnotatedColumns(b.colsByObjKey[objectBucketKey(obj)], colOrdinalByKey)
		selfDoc := obj.isDocumented()
		if !selfDoc && len(annotatedCols) == 0 {
			continue
		}
		items = append(items, DocumentedObjectItem{
			ObjectID:          obj.ObjectID,
			CanonicalKey:      obj.CanonicalKey,
			SchemaName:        obj.SchemaName,
			ObjectName:        obj.ObjectName,
			ObjectType:        obj.ObjectType,
			Title:             obj.Title,
			SelfDocumented:    selfDoc,
			HumanNote:         obj.HumanNote,
			AIDrafts:          copyAnnotations(obj.AIDrafts),
			HasAIDraft:        obj.HasAIDraft,
			NativeDescription: obj.NativeDescription,
			Marker:            obj.Marker,
			UpdatedAt:         obj.UpdatedAt,
			OutgoingDeps:      toDependencySummaries(obj.OutgoingDeps, false),
			IncomingDeps:      toDependencySummaries(obj.IncomingDeps, true),
			AnnotatedColumns:  annotatedCols,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		a, c := items[i], items[j]
		if cmp := compareFoldThenExact(a.Title, c.Title); cmp != 0 {
			return cmp < 0
		}
		if a.CanonicalKey != c.CanonicalKey {
			return a.CanonicalKey < c.CanonicalKey
		}
		return a.ObjectID < c.ObjectID
	})
	return items
}

func buildDocumentedRoutineItems(routines []*docRecord) []DocumentedRoutineItem {
	items := make([]DocumentedRoutineItem, 0, len(routines))
	for _, rt := range routines {
		if !rt.isDocumented() {
			continue
		}
		items = append(items, DocumentedRoutineItem{
			RoutineID:         rt.RoutineID,
			CanonicalKey:      rt.CanonicalKey,
			SchemaName:        rt.SchemaName,
			RoutineName:       rt.ObjectName,
			Title:             rt.Title,
			RoutineType:       rt.RoutineType,
			Signature:         rt.RoutineSignature,
			IsEncrypted:       rt.IsEncrypted,
			HumanNote:         rt.HumanNote,
			AIDrafts:          copyAnnotations(rt.AIDrafts),
			HasAIDraft:        rt.HasAIDraft,
			NativeDescription: rt.NativeDescription,
			Marker:            rt.Marker,
			UpdatedAt:         rt.UpdatedAt,
			OutgoingDeps:      toDependencySummaries(rt.OutgoingDeps, false),
			IncomingDeps:      toDependencySummaries(rt.IncomingDeps, true),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		a, c := items[i], items[j]
		if cmp := compareFoldThenExact(a.Title, c.Title); cmp != 0 {
			return cmp < 0
		}
		if a.CanonicalKey != c.CanonicalKey {
			return a.CanonicalKey < c.CanonicalKey
		}
		return a.RoutineID < c.RoutineID
	})
	return items
}

func sortSavedQueries(in []storage.SavedQueryRecord) []storage.SavedQueryRecord {
	out := make([]storage.SavedQueryRecord, len(in))
	copy(out, in)
	sort.Slice(out, func(i, j int) bool {
		a, c := out[i], out[j]
		if a.IsFavorite != c.IsFavorite {
			return a.IsFavorite
		}
		if cmp := compareFoldThenExact(a.Title, c.Title); cmp != 0 {
			return cmp < 0
		}
		return a.ID < c.ID
	})
	return out
}

func buildTopObjectsBySize(dbID string, allObjects []storage.DBObjectRecord, limit int) []ObjectSizeItem {
	items := make([]ObjectSizeItem, 0)
	for _, obj := range allObjects {
		if obj.DatabaseID != dbID || obj.ParentObjectID != "" {
			continue
		}
		info, ok := storage.ExtractObjectStorage(obj.MetadataJSON)
		if !ok {
			continue
		}
		totalMB := info.TotalMB
		if totalMB <= 0 {
			totalMB = storage.RoundStorageMB(info.DataMB + info.IndexMB + info.LobMB)
		}
		if totalMB <= 0 {
			continue
		}
		items = append(items, ObjectSizeItem{
			ObjectID:    obj.ID,
			SchemaName:  obj.SchemaName,
			ObjectName:  obj.Name,
			ObjectType:  obj.ObjectType,
			RowEstimate: obj.RowEstimate,
			TotalMB:     totalMB,
			DataMB:      info.DataMB,
			IndexMB:     info.IndexMB,
			LobMB:       info.LobMB,
			DataFreeMB:  info.DataFreeMB,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.TotalMB != b.TotalMB {
			return a.TotalMB > b.TotalMB
		}
		if a.RowEstimate != b.RowEstimate {
			return a.RowEstimate > b.RowEstimate
		}
		return compareFoldThenExact(a.SchemaName+"."+a.ObjectName, b.SchemaName+"."+b.ObjectName) < 0
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func buildAnnotatedColumns(colDocs []*docRecord, colOrdinalByKey map[string]int) []DocumentedColumnItem {
	type colEntry struct {
		ordinal int
		item    DocumentedColumnItem
	}
	entries := make([]colEntry, 0, len(colDocs))
	for _, col := range colDocs {
		if !col.isDocumented() {
			continue
		}
		entries = append(entries, colEntry{
			ordinal: colOrdinalByKey[col.DocKey],
			item: DocumentedColumnItem{
				ColumnID:          col.EntityID,
				CanonicalKey:      col.CanonicalKey,
				ColumnName:        col.ColumnName,
				DataType:          col.DataType,
				IsPK:              col.IsPK,
				IsNullable:        col.IsNullable,
				DefaultExpr:       col.DefaultExpr,
				CheckOrEnumValues: col.CheckOrEnumValues,
				HumanNote:         col.HumanNote,
				AIDrafts:          copyAnnotations(col.AIDrafts),
				HasAIDraft:        col.HasAIDraft,
				NativeDescription: col.NativeDescription,
				Marker:            col.Marker,
				UpdatedAt:         col.UpdatedAt,
				OutgoingDeps:      toDependencySummaries(col.OutgoingDeps, false),
				IncomingDeps:      toDependencySummaries(col.IncomingDeps, true),
			},
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		a, c := entries[i], entries[j]
		if a.ordinal != c.ordinal {
			return a.ordinal < c.ordinal
		}
		if cmp := compareFoldThenExact(a.item.ColumnName, c.item.ColumnName); cmp != 0 {
			return cmp < 0
		}
		return a.item.ColumnID < c.item.ColumnID
	})

	out := make([]DocumentedColumnItem, len(entries))
	for i, e := range entries {
		out[i] = e.item
	}
	return out
}

func sortDatabaseSummaries(summaries []DatabaseSummary) {
	sort.Slice(summaries, func(i, j int) bool {
		a, b := summaries[i], summaries[j]
		if cmp := compareFoldThenExact(a.ServerName, b.ServerName); cmp != 0 {
			return cmp < 0
		}
		if cmp := compareFoldThenExact(a.DatabaseName, b.DatabaseName); cmp != 0 {
			return cmp < 0
		}
		return a.DatabaseID < b.DatabaseID
	})
}

func selectActiveDatabaseID(
	sortedSummaries []DatabaseSummary,
	dbByID map[string]storage.DatabaseRecord,
	serverID, databaseID string,
) string {
	if databaseID != "" {
		if _, ok := dbByID[databaseID]; ok {
			return databaseID
		}
	}

	bestID := ""
	bestScore := -1
	for _, s := range sortedSummaries {
		if serverID != "" && s.ServerID != serverID {
			continue
		}
		score := databaseKnowledgeScore(s)
		if bestID == "" || score > bestScore {
			bestID = s.DatabaseID
			bestScore = score
		}
	}
	return bestID
}

func databaseKnowledgeScore(s DatabaseSummary) int {
	score := 0
	if s.HumanNote != "" {
		score += 3
	}
	if s.HasAIDraft {
		score += 2
	}
	if s.Marker != "" {
		score += 2
	}
	if s.DBStatus != "" {
		score += 2
	}
	score += (s.OutgoingDepCount + s.IncomingDepCount) * 2
	score += s.DocumentedObjects * 3
	score += s.DocumentedColumns
	score += s.DocumentedRoutines * 2
	score += s.SavedQueryCount * 2
	return score
}

func findSummaryByID(summaries []DatabaseSummary, databaseID string) DatabaseSummary {
	for _, s := range summaries {
		if s.DatabaseID == databaseID {
			return s
		}
	}
	return DatabaseSummary{}
}

func objectBucketKey(d *docRecord) string {
	if d.ObjectID != "" {
		return "id|" + d.ObjectID
	}
	return "name|" + strings.ToLower(d.SchemaName+"."+d.ObjectName)
}

func toDependencySummaries(links []depLinkInfo, bySource bool) []DependencySummary {
	out := make([]DependencySummary, 0, len(links))
	for _, l := range links {
		out = append(out, DependencySummary{
			ID:          l.Record.ID,
			SourceKind:  l.SourceKind,
			SourceKey:   l.SourceKey,
			SourceLabel: l.SourceLabel,
			TargetKind:  l.TargetKind,
			TargetKey:   l.TargetKey,
			TargetLabel: l.TargetLabel,
			IsExternal:  l.IsExternal,
			Notes:       l.Notes,
			UpdatedAt:   l.UpdatedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		labelA, labelB := a.TargetLabel, b.TargetLabel
		keyA, keyB := a.TargetKey, b.TargetKey
		if bySource {
			labelA, labelB = a.SourceLabel, b.SourceLabel
			keyA, keyB = a.SourceKey, b.SourceKey
		}
		if cmp := compareFoldThenExact(labelA, labelB); cmp != 0 {
			return cmp < 0
		}
		if keyA != keyB {
			return keyA < keyB
		}
		return a.ID < b.ID
	})
	return out
}

func copyAnnotations(in []storage.AnnotationRecord) []storage.AnnotationRecord {
	if len(in) == 0 {
		return make([]storage.AnnotationRecord, 0)
	}
	out := make([]storage.AnnotationRecord, len(in))
	copy(out, in)
	return out
}

func copySavedQuery(sq storage.SavedQueryRecord) storage.SavedQueryRecord {
	cp := sq
	if len(sq.Tags) == 0 {
		cp.Tags = make([]string, 0)
	} else {
		cp.Tags = append([]string(nil), sq.Tags...)
	}
	return cp
}

func compareFoldThenExact(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la < lb {
		return -1
	}
	if la > lb {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
