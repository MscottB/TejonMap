package logbook

import (
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

type indexBuilder struct {
	idx            *Index
	srvNameCount   map[string]int
	annLookup      *logbookAnnotationLookup
	bmLookup       *logbookBookmarkLookup
	docAliasLookup map[string]*docRecord
}

func newIndexBuilder(idx *Index, ds Dataset) *indexBuilder {
	b := &indexBuilder{
		idx:            idx,
		srvNameCount:   make(map[string]int, len(idx.servers)),
		annLookup:      newLogbookAnnotationLookup(ds.Annotations),
		bmLookup:       newLogbookBookmarkLookup(ds.Bookmarks),
		docAliasLookup: make(map[string]*docRecord),
	}

	for _, srv := range idx.servers {
		idx.srvByID[srv.ID] = srv
		if n := strings.ToLower(strings.TrimSpace(srv.Name)); n != "" {
			b.srvNameCount[n]++
		}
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
	return b
}

func (b *indexBuilder) uniqueServerName(srv storage.ServerRecord) bool {
	n := strings.ToLower(strings.TrimSpace(srv.Name))
	return n != "" && b.srvNameCount[n] == 1
}

func (b *indexBuilder) registerDoc(d *docRecord) {
	b.idx.docs = append(b.idx.docs, d)
	b.idx.byDocKey[d.DocKey] = d
	if d.Kind == "saved_query" {
		return
	}
	if d.CanonicalKey != "" {
		b.docAliasLookup[strings.ToLower(d.Kind+"|"+strings.TrimSpace(d.CanonicalKey))] = d
	}
	if d.EntityID != "" {
		k := strings.ToLower(d.Kind + "|" + strings.TrimSpace(d.EntityID))
		if _, exists := b.docAliasLookup[k]; !exists {
			b.docAliasLookup[k] = d
		}
	}
}

func (b *indexBuilder) buildServerDocs() {
	for _, srv := range b.idx.servers {
		canon := storage.AnnotationKeyServer(srv.ID)
		title := firstNonEmpty(srv.Name, srv.ID)
		candKeys := []string{canon}
		if b.uniqueServerName(srv) {
			candKeys = append(candKeys, srv.Name)
		}
		humanNote, aiDrafts, aiDraftText, annUpdated := b.annLookup.collect("server", candKeys...)
		bm, hasBM := b.bmLookup.find("server", srv.ID, canon)
		marker, _, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		b.registerDoc(&docRecord{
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
		})
	}
}

func (b *indexBuilder) buildDatabaseDocs() {
	for _, db := range b.idx.databases {
		srv := b.idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		canon := storage.AnnotationKeyDatabase(db.ServerID, db.Name)
		candKeys := []string{canon, db.ID, joinScopedSlash(db.ServerID, db.ID)}
		if b.uniqueServerName(srv) {
			candKeys = append(candKeys, joinScopedSlash(srv.Name, db.Name))
		}
		humanNote, aiDrafts, aiDraftText, annUpdated := b.annLookup.collect("database", candKeys...)
		bm, hasBM := b.bmLookup.find("database", db.ID, canon)
		marker, dbStatus, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		title := firstNonEmpty(db.Name, db.ID)
		b.registerDoc(&docRecord{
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
			DBStatus:        dbStatus,
			DatabaseState:   db.State,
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
		})
	}
}

func (b *indexBuilder) buildObjectAndColumnDocs() {
	for _, obj := range b.idx.objects {
		db := b.idx.dbByID[obj.DatabaseID]
		srv := b.idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		qName := storage.QualifiedObjectName(obj.SchemaName, obj.Name)
		canon := storage.AnnotationKeyObject(db.ServerID, db.Name, obj.SchemaName, obj.Name)
		uniqueSrv := b.uniqueServerName(srv)

		candKeys := scopedEntityCandidateKeys(canon, obj.ID, db, srv, uniqueSrv, qName, obj.SchemaName, obj.Name, "")
		humanNote, aiDrafts, aiDraftText, annUpdated := b.annLookup.collect("object", candKeys...)
		bm, hasBM := b.bmLookup.find("object", obj.ID, canon)
		marker, _, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		b.registerDoc(&docRecord{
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
		})

		for _, col := range b.idx.columnsByObjID[obj.ID] {
			b.registerDoc(b.buildColumnDoc(obj, db, srv, srvName, qName, uniqueSrv, col))
		}
	}
}

func (b *indexBuilder) buildColumnDoc(
	obj storage.DBObjectRecord,
	db storage.DatabaseRecord,
	srv storage.ServerRecord,
	srvName, qName string,
	uniqueSrv bool,
	col storage.ColumnRecord,
) *docRecord {
	colCanon := storage.AnnotationKeyColumn(db.ServerID, db.Name, obj.SchemaName, obj.Name, col.Name)
	qCol := qName + "." + col.Name
	candKeys := scopedEntityCandidateKeys(colCanon, col.ID, db, srv, uniqueSrv, qCol, obj.SchemaName, obj.Name, col.Name)
	candKeys = append(candKeys, joinScopedSlash(obj.ID, col.Name))

	cHuman, cDrafts, cDraftText, cAnnUpdated := b.annLookup.collect("column", candKeys...)
	// Columns use canonicalKey as target_id in catalog_bookmarks, with UUID fallback.
	cBM, cHasBM := b.bmLookup.find("column", colCanon, col.ID)
	cMarker, _, cMarkerTags, cMarkerText, cBMUpdated := resolveBookmarkData(cBM, cHasBM)

	nullTag := "NOT NULL"
	if col.IsNullable {
		nullTag = "NULL nullable"
	}
	pkTag := ""
	if col.IsPK {
		pkTag = "PK primary_key"
	}

	return &docRecord{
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
}

func (b *indexBuilder) buildRoutineDocs(routines []storage.RoutineRecord) {
	for _, rt := range routines {
		db := b.idx.dbByID[rt.DatabaseID]
		srv := b.idx.srvByID[db.ServerID]
		srvName := firstNonEmpty(srv.Name, db.ServerID)
		qName := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
		canon := storage.AnnotationKeyRoutine(db.ServerID, db.Name, rt.SchemaName, rt.Name)

		candKeys := scopedEntityCandidateKeys(canon, rt.ID, db, srv, b.uniqueServerName(srv), qName, rt.SchemaName, rt.Name, "")
		humanNote, aiDrafts, aiDraftText, annUpdated := b.annLookup.collect("routine", candKeys...)
		bm, hasBM := b.bmLookup.find("routine", rt.ID, canon)
		marker, _, markerTags, markerText, bmUpdated := resolveBookmarkData(bm, hasBM)

		b.registerDoc(&docRecord{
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
		})
	}
}

func (b *indexBuilder) buildSavedQueryDocs() {
	for _, sq := range b.idx.savedQueries {
		srvID := strings.TrimSpace(sq.ServerID)
		srv := b.idx.srvByID[srvID]
		srvName := firstNonEmpty(srv.Name, srvID)

		dbID := strings.TrimSpace(sq.DatabaseID)
		dbName := strings.TrimSpace(sq.DatabaseName)
		if dbID != "" {
			if db, ok := b.idx.dbByID[dbID]; ok {
				if dbName == "" {
					dbName = db.Name
				}
				if srvID == "" {
					srvID = db.ServerID
					srv = b.idx.srvByID[srvID]
					srvName = firstNonEmpty(srv.Name, srvID)
				}
			}
		} else if srvID != "" && dbName != "" {
			for _, db := range b.idx.databases {
				if db.ServerID == srvID && strings.EqualFold(db.Name, dbName) {
					dbID = db.ID
					dbName = db.Name
					break
				}
			}
		}

		canon := "saved_query|" + sq.ID
		title := firstNonEmpty(sq.Title, sq.ID)
		markerParts := make([]string, 0, len(sq.Tags)+1)
		if sq.GroupName != "" {
			markerParts = append(markerParts, sq.GroupName)
		}
		markerParts = append(markerParts, sq.Tags...)

		b.registerDoc(&docRecord{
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
		})
	}
}

func (b *indexBuilder) attachDependencies(deps []storage.CatalogDependencyRecord) {
	sortedDeps := append([]storage.CatalogDependencyRecord(nil), deps...)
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
			SourceLabel: formatReadableEndpoint(dep.SourceKind, dep.SourceKey, b.idx.srvByID),
			TargetKind:  strings.ToLower(strings.TrimSpace(dep.TargetKind)),
			TargetKey:   strings.TrimSpace(dep.TargetKey),
			TargetLabel: formatReadableEndpoint(dep.TargetKind, dep.TargetKey, b.idx.srvByID),
			Notes:       strings.TrimSpace(dep.Notes),
			UpdatedAt:   strings.TrimSpace(dep.UpdatedAt),
			IsExternal:  strings.EqualFold(strings.TrimSpace(dep.TargetKind), "external"),
		}

		if srcDoc, ok := b.docAliasLookup[strings.ToLower(link.SourceKind+"|"+link.SourceKey)]; ok {
			srcDoc.OutgoingDeps = append(srcDoc.OutgoingDeps, link)
			srcDoc.HasDeclaredDep = true
			srcDoc.UpdatedAt = maxTimestamp(srcDoc.UpdatedAt, link.UpdatedAt)
			if txt := joinNonEmptySpace(link.TargetLabel, link.Notes); txt != "" {
				depTextByDocKey[srcDoc.DocKey] = append(depTextByDocKey[srcDoc.DocKey], "-> "+txt)
			}
		}
		if !link.IsExternal {
			if dstDoc, ok := b.docAliasLookup[strings.ToLower(link.TargetKind+"|"+link.TargetKey)]; ok {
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
		if d, ok := b.idx.byDocKey[docKey]; ok {
			d.DepText = strings.Join(lines, "\n")
		}
	}
}

func (b *indexBuilder) attachApplications(apps []storage.ApplicationRecord, assets []storage.ApplicationAssetRecord) {
	if len(apps) == 0 || len(assets) == 0 {
		return
	}
	appNameByID := make(map[string]string, len(apps))
	for _, a := range apps {
		if name := strings.TrimSpace(a.Name); name != "" {
			appNameByID[a.ID] = name
		}
	}
	for _, asset := range assets {
		appName, ok := appNameByID[asset.ApplicationID]
		if !ok {
			continue
		}
		lookup := strings.ToLower(strings.TrimSpace(asset.AssetKind) + "|" + strings.TrimSpace(asset.AssetKey))
		doc, exists := b.docAliasLookup[lookup]
		if !exists {
			continue
		}
		already := false
		for _, existing := range doc.MarkerTags {
			if strings.EqualFold(strings.TrimSpace(existing), appName) {
				already = true
				break
			}
		}
		if !already {
			doc.MarkerTags = append(doc.MarkerTags, appName)
		}
		doc.MarkerText = joinNonEmptySpace(doc.MarkerText, appName)
	}
}

func scopedEntityCandidateKeys(
	canon, entityID string,
	db storage.DatabaseRecord,
	srv storage.ServerRecord,
	uniqueSrv bool,
	qualifiedName, schema, name, colName string,
) []string {
	keys := []string{
		canon,
		entityID,
		joinScopedSlash(db.ServerID, db.ID, qualifiedName),
	}
	if schema != "" {
		if colName != "" {
			keys = append(keys,
				joinScopedSlash(db.ServerID, db.Name, schema, name, colName),
				joinScopedSlash(db.ServerID, db.ID, schema, name, colName),
			)
		} else {
			keys = append(keys,
				joinScopedSlash(db.ServerID, db.Name, schema, name),
				joinScopedSlash(db.ServerID, db.ID, schema, name),
			)
		}
	}
	if uniqueSrv {
		keys = append(keys, joinScopedSlash(srv.Name, db.Name, qualifiedName))
		if schema != "" {
			if colName != "" {
				keys = append(keys, joinScopedSlash(srv.Name, db.Name, schema, name, colName))
			} else {
				keys = append(keys, joinScopedSlash(srv.Name, db.Name, schema, name))
			}
		}
	}
	return keys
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

func resolveBookmarkData(bm storage.CatalogBookmarkRecord, ok bool) (marker string, dbStatus string, tags []string, markerText string, updatedAt string) {
	if !ok {
		return "", "", nil, "", ""
	}
	marker = extractMarker(bm.Tags)
	dbStatus = extractDBStatus(bm.Tags)
	tags = stripMarkerTags(bm.Tags)
	var parts []string
	if bilingual := markerBilingualTerms(marker); bilingual != "" {
		parts = append(parts, bilingual)
	}
	if statusTerms := dbStatusBilingualTerms(dbStatus); statusTerms != "" {
		parts = append(parts, statusTerms)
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
	return marker, dbStatus, tags, strings.Join(parts, " "), strings.TrimSpace(bm.UpdatedAt)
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
