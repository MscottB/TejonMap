package app

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

const (
	columnTraceSharedCap  = 100
	columnTraceRoutineCap = 50
	columnTraceLookupCap  = 15
)

var (
	keyAffixTokens = map[string]bool{
		"id": true, "fk": true, "pk": true, "cod": true, "codigo": true, "code": true,
		"num": true, "nro": true, "key": true, "ref": true, "cd": true, "co": true, "nu": true,
	}
	genericNonLookupStems = map[string]bool{
		"id": true, "codigo": true, "code": true, "fecha": true, "date": true,
		"estado": true, "status": true, "activo": true, "active": true,
		"nombre": true, "name": true, "valor": true, "value": true, "tipo": true, "type": true,
	}
	commonTablePrefixes = []string{
		"tbl_", "tb_", "t_", "cat_", "dim_", "mae_", "maestro_", "cfg_", "sys_", "adm_",
	}
	descriptiveColTokens = []string{
		"nombre", "name", "desc", "titulo", "title", "label", "etiqueta",
		"codigo", "code", "alias", "sigla", "razon", "glosa",
	}
)

// TraceColumnUsage inspects offline catalog metadata, FKs, sibling tables, and routines
// to answer who else uses columnName and which catalog/lookup table likely defines its values.
func (s *Service) TraceColumnUsage(objectID, columnName string) (ColumnUsageReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return ColumnUsageReport{}, err
	}
	trimmedObjID := strings.TrimSpace(objectID)
	trimmedCol := strings.TrimSpace(columnName)
	if trimmedObjID == "" || trimmedCol == "" {
		return ColumnUsageReport{}, errors.New("objectID and columnName are required")
	}

	ctx := s.baseContext()
	st := s.activeStore()

	obj, err := st.GetDBObjectByID(ctx, trimmedObjID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ColumnUsageReport{}, fmt.Errorf("object %q not found", trimmedObjID)
		}
		return ColumnUsageReport{}, err
	}
	db, err := st.GetDatabase(ctx, obj.DatabaseID)
	if err != nil {
		return ColumnUsageReport{}, err
	}
	srv, err := st.GetServer(ctx, db.ServerID)
	if err != nil {
		return ColumnUsageReport{}, err
	}
	cols, err := st.ListColumns(ctx, obj.ID)
	if err != nil {
		return ColumnUsageReport{}, err
	}

	var targetCol storage.ColumnRecord
	foundCol := false
	for _, c := range cols {
		if strings.EqualFold(c.Name, trimmedCol) {
			targetCol = c
			foundCol = true
			break
		}
	}
	if !foundCol {
		return ColumnUsageReport{}, fmt.Errorf("column %q not found on object %q", trimmedCol, obj.Name)
	}

	// Column annotations (human/AI notes scoped to this column).
	colAnns := make([]storage.AnnotationRecord, 0)
	if allObjAnns, aErr := s.matchingObjectAnnotations(obj, db, srv, []storage.ColumnRecord{targetCol}); aErr == nil {
		colKey := storage.AnnotationKeyColumn(srv.ID, db.Name, obj.SchemaName, obj.Name, targetCol.Name)
		for _, ann := range allObjAnns {
			if strings.EqualFold(ann.TargetKind, "column") &&
				(strings.EqualFold(ann.TargetKey, colKey) || strings.HasSuffix(strings.ToLower(ann.TargetKey), "."+strings.ToLower(targetCol.Name))) {
				colAnns = append(colAnns, ann)
			}
		}
	}

	dbObjects, err := st.ListDBObjects(ctx, db.ID)
	if err != nil {
		return ColumnUsageReport{}, err
	}
	objByID := make(map[string]storage.DBObjectRecord, len(dbObjects))
	for _, o := range dbObjects {
		objByID[o.ID] = o
	}

	allFKs, err := st.ListForeignKeys(ctx, db.ID)
	if err != nil {
		return ColumnUsageReport{}, err
	}

	outgoingFKs := make([]ColumnFKRef, 0)
	incomingFKs := make([]ColumnFKRef, 0)
	outgoingObjIDs := make(map[string]bool)
	colsNeededObjIDs := make(map[string]bool)

	for _, fk := range allFKs {
		if fk.SrcObjectID == obj.ID && strings.EqualFold(fk.SrcColumn, targetCol.Name) {
			dst, ok := objByID[fk.DstObjectID]
			if !ok {
				continue
			}
			outgoingObjIDs[dst.ID] = true
			colsNeededObjIDs[dst.ID] = true
			outgoingFKs = append(outgoingFKs, ColumnFKRef{
				ConstraintName: fk.ConstraintName,
				Direction:      "outgoing",
				ObjectID:       dst.ID,
				SchemaName:     dst.SchemaName,
				ObjectName:     dst.Name,
				ObjectType:     dst.ObjectType,
				ColumnName:     fk.DstColumn,
				RowEstimate:    dst.RowEstimate,
			})
		}
		if fk.DstObjectID == obj.ID && strings.EqualFold(fk.DstColumn, targetCol.Name) {
			src, ok := objByID[fk.SrcObjectID]
			if !ok {
				continue
			}
			incomingFKs = append(incomingFKs, ColumnFKRef{
				ConstraintName: fk.ConstraintName,
				Direction:      "incoming",
				ObjectID:       src.ID,
				SchemaName:     src.SchemaName,
				ObjectName:     src.Name,
				ObjectType:     src.ObjectType,
				ColumnName:     fk.SrcColumn,
				RowEstimate:    src.RowEstimate,
			})
		}
	}

	// Shared columns across all databases (same DB -> same server -> other servers, PK first).
	sharedRows, totalShared, err := st.FindColumnsByExactName(ctx, targetCol.Name, obj.ID, db.ID, srv.ID, columnTraceSharedCap)
	if err != nil {
		return ColumnUsageReport{}, err
	}
	sharedHits := make([]ColumnSharedHit, 0, len(sharedRows))
	for _, row := range sharedRows {
		sharedHits = append(sharedHits, ColumnSharedHit{
			ServerID:     row.ServerID,
			ServerName:   row.ServerName,
			DatabaseID:   row.DatabaseID,
			DatabaseName: row.DatabaseName,
			ObjectID:     row.ObjectID,
			SchemaName:   row.SchemaName,
			ObjectName:   row.ObjectName,
			ObjectType:   row.ObjectType,
			ColumnName:   row.Name,
			DataType:     row.DataType,
			IsPK:         row.IsPK,
			Description:  row.Description,
			SameDatabase: row.DatabaseID == db.ID,
			SameServer:   row.ServerID == srv.ID,
		})
	}

	// Routines in the same database touching this table+column (plus column-only fallback for non-trivial names).
	routines, err := st.ListRoutines(ctx, db.ID)
	if err != nil {
		return ColumnUsageReport{}, err
	}
	rtByID := make(map[string]storage.RoutineRecord, len(routines))
	for _, rt := range routines {
		rtByID[rt.ID] = rt
	}

	directHits := analyzer.FindRoutinesReferencing(obj.Name, targetCol.Name, routines)
	directIDs := make(map[string]bool, len(directHits))
	allRoutineHits := make([]ColumnRoutineUsageHit, 0, len(directHits))
	for _, h := range directHits {
		directIDs[h.RoutineID] = true
		allRoutineHits = append(allRoutineHits, ColumnRoutineUsageHit{
			RoutineHit:       h,
			DirectTableMatch: true,
		})
	}
	if len(targetCol.Name) >= 3 && !strings.EqualFold(targetCol.Name, "id") {
		colOnly := analyzer.FindRoutinesReferencingColumn(targetCol.Name, routines, directIDs)
		for _, h := range colOnly {
			allRoutineHits = append(allRoutineHits, ColumnRoutineUsageHit{
				RoutineHit:       h,
				DirectTableMatch: false,
			})
		}
	}
	totalRoutineHits := len(allRoutineHits)
	if len(allRoutineHits) > columnTraceRoutineCap {
		allRoutineHits = allRoutineHits[:columnTraceRoutineCap]
	}

	// Inferred lookup/origin candidates (excluding source object & declared outgoing FKs).
	candidates := make([]ColumnLookupCandidate, 0)
	seenCandObj := make(map[string]bool)
	for id := range outgoingObjIDs {
		seenCandObj[id] = true
	}
	seenCandObj[obj.ID] = true

	// Priority 1: JOIN partners discovered in referencing routines' SQL.
	for _, hit := range allRoutineHits {
		if len(candidates) >= columnTraceLookupCap {
			break
		}
		rt, ok := rtByID[hit.RoutineID]
		if !ok {
			continue
		}
		joins := analyzer.ExtractJoinLookupPartners(rt.Definition, targetCol.Name)
		for _, jm := range joins {
			if len(candidates) >= columnTraceLookupCap {
				break
			}
			matchedObj, found := findObjectByName(dbObjects, jm.SchemaName, jm.TableName, obj.ID)
			if !found || seenCandObj[matchedObj.ID] {
				continue
			}
			seenCandObj[matchedObj.ID] = true
			colsNeededObjIDs[matchedObj.ID] = true
			rtLabel := rt.Name
			if rt.SchemaName != "" {
				rtLabel = rt.SchemaName + "." + rt.Name
			}
			candidates = append(candidates, ColumnLookupCandidate{
				ServerID:      srv.ID,
				ServerName:    srv.Name,
				DatabaseID:    db.ID,
				DatabaseName:  db.Name,
				ObjectID:      matchedObj.ID,
				SchemaName:    matchedObj.SchemaName,
				ObjectName:    matchedObj.Name,
				ObjectType:    matchedObj.ObjectType,
				MatchedColumn: jm.JoinedColumn,
				RowEstimate:   matchedObj.RowEstimate,
				SameDatabase:  true,
				Reason:        "routine_join",
				Confidence:    "high",
				ViaRoutine:    rtLabel,
			})
		}
	}

	// Priority 2: Other tables on the same server where the exact same column is a Primary Key.
	for _, sh := range sharedHits {
		if len(candidates) >= columnTraceLookupCap {
			break
		}
		if !sh.IsPK || !sh.SameServer || seenCandObj[sh.ObjectID] {
			continue
		}
		seenCandObj[sh.ObjectID] = true
		colsNeededObjIDs[sh.ObjectID] = true
		var rowEst int64
		if o, ok := objByID[sh.ObjectID]; ok {
			rowEst = o.RowEstimate
		}
		candidates = append(candidates, ColumnLookupCandidate{
			ServerID:          sh.ServerID,
			ServerName:        sh.ServerName,
			DatabaseID:        sh.DatabaseID,
			DatabaseName:      sh.DatabaseName,
			ObjectID:          sh.ObjectID,
			SchemaName:        sh.SchemaName,
			ObjectName:        sh.ObjectName,
			ObjectType:        sh.ObjectType,
			MatchedColumn:     sh.ColumnName,
			MatchedColumnType: sh.DataType,
			MatchedColumnIsPK: true,
			RowEstimate:       rowEst,
			SameDatabase:      sh.SameDatabase,
			Reason:            "same_column_pk",
			Confidence:        "high",
		})
	}

	// Priority 3: Table name matching the stem of the ID/code column in the same database (must have a PK).
	stems := extractLookupStems(targetCol.Name)
	nameMatchObjs := make([]storage.DBObjectRecord, 0)
	if len(stems) > 0 && len(candidates) < columnTraceLookupCap {
		for _, o := range dbObjects {
			if seenCandObj[o.ID] || o.ParentObjectID != "" {
				continue
			}
			if !tableMatchesLookupStems(o.Name, stems) {
				continue
			}
			nameMatchObjs = append(nameMatchObjs, o)
			colsNeededObjIDs[o.ID] = true
		}
	}

	// Batch-load columns for outgoing FKs, lookup candidates, and name-match candidates.
	batchIDs := make([]string, 0, len(colsNeededObjIDs))
	for id := range colsNeededObjIDs {
		batchIDs = append(batchIDs, id)
	}
	colsByObjID := make(map[string][]storage.ColumnRecord)
	if len(batchIDs) > 0 {
		loadedCols, cErr := st.ListColumnsByObjectIDs(ctx, batchIDs)
		if cErr != nil {
			return ColumnUsageReport{}, cErr
		}
		for _, c := range loadedCols {
			colsByObjID[c.ObjectID] = append(colsByObjID[c.ObjectID], c)
		}
	}

	// Promote name-match tables that actually have a PK column.
	for _, o := range nameMatchObjs {
		if len(candidates) >= columnTraceLookupCap {
			break
		}
		if seenCandObj[o.ID] {
			continue
		}
		oCols := colsByObjID[o.ID]
		var pkCol *storage.ColumnRecord
		for i := range oCols {
			if oCols[i].IsPK {
				pkCol = &oCols[i]
				break
			}
		}
		if pkCol == nil {
			continue
		}
		seenCandObj[o.ID] = true
		candidates = append(candidates, ColumnLookupCandidate{
			ServerID:          srv.ID,
			ServerName:        srv.Name,
			DatabaseID:        db.ID,
			DatabaseName:      db.Name,
			ObjectID:          o.ID,
			SchemaName:        o.SchemaName,
			ObjectName:        o.Name,
			ObjectType:        o.ObjectType,
			MatchedColumn:     pkCol.Name,
			MatchedColumnType: pkCol.DataType,
			MatchedColumnIsPK: true,
			RowEstimate:       o.RowEstimate,
			SameDatabase:      true,
			Reason:            "table_name_match",
			Confidence:        "medium",
		})
	}

	// Enrich outgoing FKs and lookup candidates with matched column metadata & descriptive columns.
	for i := range outgoingFKs {
		outgoingFKs[i].DescriptiveColumns = extractDescriptiveColumns(colsByObjID[outgoingFKs[i].ObjectID], outgoingFKs[i].ColumnName)
	}
	for i := range candidates {
		cCols := colsByObjID[candidates[i].ObjectID]
		if candidates[i].MatchedColumn != "" && candidates[i].MatchedColumnType == "" {
			for _, cc := range cCols {
				if strings.EqualFold(cc.Name, candidates[i].MatchedColumn) {
					candidates[i].MatchedColumn = cc.Name
					candidates[i].MatchedColumnType = cc.DataType
					candidates[i].MatchedColumnIsPK = cc.IsPK
					break
				}
			}
		}
		candidates[i].DescriptiveColumns = extractDescriptiveColumns(cCols, candidates[i].MatchedColumn)
	}

	return ColumnUsageReport{
		ServerID:           srv.ID,
		ServerName:         srv.Name,
		DatabaseID:         db.ID,
		DatabaseName:       db.Name,
		ObjectID:           obj.ID,
		SchemaName:         obj.SchemaName,
		ObjectName:         obj.Name,
		Column:             targetCol,
		Annotations:        colAnns,
		OutgoingFKs:        outgoingFKs,
		IncomingFKs:        incomingFKs,
		LookupCandidates:   candidates,
		SharedColumns:      sharedHits,
		TotalSharedColumns: totalShared,
		RoutineHits:        allRoutineHits,
		TotalRoutineHits:   totalRoutineHits,
	}, nil
}

func findObjectByName(objects []storage.DBObjectRecord, schema, table, excludeID string) (storage.DBObjectRecord, bool) {
	var fallback *storage.DBObjectRecord
	for i := range objects {
		o := objects[i]
		if o.ID == excludeID || !strings.EqualFold(o.Name, table) {
			continue
		}
		if schema != "" && strings.EqualFold(o.SchemaName, schema) {
			return o, true
		}
		if fallback == nil {
			cp := o
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return storage.DBObjectRecord{}, false
}

func splitIdentTokens(name string) []string {
	var tokens []string
	var cur []rune
	runes := []rune(strings.TrimSpace(name))
	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && len(cur) > 0 {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return tokens
}

// extractLookupStems derives candidate catalog table stems from an ID/code column name
// (e.g. "IdAplicacion", "app_id", "cod_tipo_cliente" -> ["aplicacion", ...]).
func extractLookupStems(colName string) []string {
	tokens := splitIdentTokens(colName)
	if len(tokens) < 2 {
		return nil
	}
	hasKeyAffix := false
	core := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if keyAffixTokens[tok] {
			hasKeyAffix = true
			continue
		}
		core = append(core, tok)
	}
	if !hasKeyAffix || len(core) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	var stems []string
	addStem := func(s string) {
		s = strings.TrimSpace(strings.ToLower(s))
		if len([]rune(s)) < 3 || genericNonLookupStems[s] {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		stems = append(stems, s)
	}

	joined := strings.Join(core, "")
	underscored := strings.Join(core, "_")
	addStem(joined)
	if underscored != joined {
		addStem(underscored)
	}
	if len(core) > 1 {
		addStem(core[0])
		addStem(core[len(core)-1])
	}
	return stems
}

func stemVariants(stem string) []string {
	variants := []string{stem}
	if strings.HasSuffix(stem, "s") && len(stem) > 3 {
		variants = append(variants, strings.TrimSuffix(stem, "s"))
	} else {
		variants = append(variants, stem+"s")
	}
	if strings.HasSuffix(stem, "es") && len(stem) > 4 {
		variants = append(variants, strings.TrimSuffix(stem, "es"))
	} else {
		variants = append(variants, stem+"es")
	}
	if strings.HasSuffix(stem, "y") && len(stem) > 3 {
		variants = append(variants, strings.TrimSuffix(stem, "y")+"ies")
	}
	if strings.HasSuffix(stem, "ies") && len(stem) > 4 {
		variants = append(variants, strings.TrimSuffix(stem, "ies")+"y")
	}
	return variants
}

func normalizeTableNameForLookup(tableName string) string {
	lower := strings.ToLower(strings.TrimSpace(tableName))
	for _, p := range commonTablePrefixes {
		if strings.HasPrefix(lower, p) && len(lower) > len(p)+2 {
			lower = strings.TrimPrefix(lower, p)
			break
		}
	}
	return lower
}

func tableMatchesLookupStems(tableName string, stems []string) bool {
	norm := normalizeTableNameForLookup(tableName)
	compact := strings.ReplaceAll(norm, "_", "")
	for _, stem := range stems {
		for _, v := range stemVariants(stem) {
			if norm == v || compact == v {
				return true
			}
		}
	}
	return false
}

func extractDescriptiveColumns(cols []storage.ColumnRecord, excludeCol string) []string {
	const maxCols = 5
	preferred := make([]string, 0, maxCols)
	secondary := make([]string, 0, maxCols)
	for _, c := range cols {
		if strings.EqualFold(c.Name, excludeCol) || c.IsPK {
			continue
		}
		lowerName := strings.ToLower(c.Name)
		lowerType := strings.ToLower(c.DataType)
		isNamedDesc := false
		for _, tok := range descriptiveColTokens {
			if strings.Contains(lowerName, tok) {
				isNamedDesc = true
				break
			}
		}
		if isNamedDesc {
			preferred = append(preferred, c.Name)
			continue
		}
		if strings.Contains(lowerType, "char") || strings.Contains(lowerType, "text") || strings.Contains(lowerType, "string") {
			secondary = append(secondary, c.Name)
		}
	}
	out := make([]string, 0, maxCols)
	for _, n := range preferred {
		if len(out) >= maxCols {
			break
		}
		out = append(out, n)
	}
	for _, n := range secondary {
		if len(out) >= maxCols {
			break
		}
		out = append(out, n)
	}
	return out
}
