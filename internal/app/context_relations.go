package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

const settingDismissedRelations = "context.dismissed_relations"

// ContextRelationDiscoveryRequest specifies current basket selections to discover related catalog items.
type ContextRelationDiscoveryRequest struct {
	ObjectIDs     []string `json:"object_ids"`
	RoutineIDs    []string `json:"routine_ids"`
	SavedQueryIDs []string `json:"saved_query_ids"`
}

// RelatedTableSuggestion describes a candidate table related to the current basket selection.
type RelatedTableSuggestion struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	ServerID     string `json:"server_id"`
	Group        string `json:"group"` // "fk_parent" | "fk_child" | "virtual" | "routine_join" | "query_join" | "pk_match" | "name_match" | "routine_table"
	Confidence   string `json:"confidence"`
	Evidence     string `json:"evidence"`
	AccessKind   string `json:"access_kind,omitempty"` // "READ" | "WRITE" for routine_table
}

// RelatedRoutineSuggestion describes a routine related to the current basket tables or routines.
type RelatedRoutineSuggestion struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	RoutineType  string `json:"routine_type"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	Reason       string `json:"reason"` // "references_table" | "called_by_routine" | "calls_routine"
	Evidence     string `json:"evidence"`
}

// RelatedQuerySuggestion describes a saved query mentioning one or more tables in the basket.
type RelatedQuerySuggestion struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	MatchedTable string `json:"matched_table"`
}

// ContextRelationEdge describes an inferred or confirmed virtual column relationship touching the basket.
type ContextRelationEdge struct {
	Key           string `json:"key"`
	ServerID      string `json:"server_id"`
	DatabaseID    string `json:"database_id"`
	DatabaseName  string `json:"database_name"`
	SrcObjectID   string `json:"src_object_id"`
	SrcObjectName string `json:"src_object_name"`
	SrcColumn     string `json:"src_column"`
	DstObjectID   string `json:"dst_object_id"`
	DstObjectName string `json:"dst_object_name"`
	DstColumn     string `json:"dst_column"`
	Source        string `json:"source"`
	Confidence    string `json:"confidence"`
	Evidence      string `json:"evidence"`
	JoinSnippet   string `json:"join_snippet,omitempty"`
	Confirmed     bool   `json:"confirmed"`
	DependencyID  string `json:"dependency_id,omitempty"`
}

// ContextRelationDiscoveryResult summarizes all related tables, routines, queries, and inferred edges.
type ContextRelationDiscoveryResult struct {
	RelatedTables        []RelatedTableSuggestion   `json:"related_tables"`
	MissingRoutineTables []RelatedTableSuggestion   `json:"missing_routine_tables"`
	RelatedRoutines      []RelatedRoutineSuggestion `json:"related_routines"`
	RelatedQueries       []RelatedQuerySuggestion   `json:"related_queries"`
	Relations            []ContextRelationEdge      `json:"relations"`
	DismissedCount       int                        `json:"dismissed_count"`
	Warnings             []string                   `json:"warnings,omitempty"`
}

// VirtualRelationRequest persists an inferred relationship as a confirmed virtual FK in catalog_dependencies.
type VirtualRelationRequest struct {
	RelationKey   string `json:"relation_key"`
	ServerID      string `json:"server_id"`
	DatabaseName  string `json:"database_name"`
	SrcObjectName string `json:"src_object_name"`
	SrcColumn     string `json:"src_column"`
	DstObjectName string `json:"dst_object_name"`
	DstColumn     string `json:"dst_column"`
	Notes         string `json:"notes"`
}

func (s *Service) loadDismissedRelationKeys(ctx context.Context) (map[string]bool, error) {
	out := make(map[string]bool)
	st := s.activeStore()
	if st == nil {
		return out, nil
	}
	raw, ok, err := st.GetAppSetting(ctx, settingDismissedRelations)
	if err != nil {
		return nil, err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return out, nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil, err
	}
	for _, k := range list {
		norm := strings.ToLower(strings.TrimSpace(k))
		if norm != "" {
			out[norm] = true
		}
	}
	return out, nil
}

func (s *Service) saveDismissedRelationKeys(ctx context.Context, keys map[string]bool) error {
	list := make([]string, 0, len(keys))
	for k, v := range keys {
		if v && strings.TrimSpace(k) != "" {
			list = append(list, strings.ToLower(strings.TrimSpace(k)))
		}
	}
	sort.Strings(list)
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.activeStore().SetAppSetting(ctx, settingDismissedRelations, string(raw))
}

// ConfirmVirtualRelation saves an inferred relation as a persistent virtual FK in catalog_dependencies.
func (s *Service) ConfirmVirtualRelation(req VirtualRelationRequest) (storage.CatalogDependencyRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.CatalogDependencyRecord{}, err
	}
	srvID := strings.TrimSpace(req.ServerID)
	dbName := strings.TrimSpace(req.DatabaseName)
	srcObj := strings.TrimSpace(req.SrcObjectName)
	dstObj := strings.TrimSpace(req.DstObjectName)
	srcCol := strings.TrimSpace(req.SrcColumn)
	dstCol := strings.TrimSpace(req.DstColumn)
	if srvID == "" || dbName == "" || srcObj == "" || dstObj == "" {
		return storage.CatalogDependencyRecord{}, errors.New("server_id, database_name, src_object_name, and dst_object_name are required")
	}

	srcSchema, srcTable := splitQualifiedSchemaObject(srcObj)
	dstSchema, dstTable := splitQualifiedSchemaObject(dstObj)
	srcKind := "object"
	srcKey := storage.AnnotationKeyObject(srvID, dbName, srcSchema, srcTable)
	if srcCol != "" {
		srcKind = "column"
		srcKey = storage.AnnotationKeyColumn(srvID, dbName, srcSchema, srcTable, srcCol)
	}
	dstKind := "object"
	dstKey := storage.AnnotationKeyObject(srvID, dbName, dstSchema, dstTable)
	if dstCol != "" {
		dstKind = "column"
		dstKey = storage.AnnotationKeyColumn(srvID, dbName, dstSchema, dstTable, dstCol)
	}
	if strings.EqualFold(srcKind, dstKind) && strings.EqualFold(srcKey, dstKey) {
		return storage.CatalogDependencyRecord{}, errors.New(msg(s.currentLocale(), "dep.self_not_allowed"))
	}

	ctx := s.baseContext()
	st := s.activeStore()
	notes := strings.TrimSpace(req.Notes)
	source := "virtual_fk"
	if existing, found, err := st.GetCatalogDependency(ctx, srcKind, srcKey, dstKind, dstKey); err != nil {
		return storage.CatalogDependencyRecord{}, err
	} else if found {
		if notes == "" {
			notes = existing.Notes
		}
		if strings.TrimSpace(existing.Source) != "" {
			source = existing.Source
		}
	}
	if notes == "" {
		notes = "Relación virtual confirmada"
	}
	rec, err := st.UpsertCatalogDependency(ctx, storage.CatalogDependencyRecord{
		SourceKind: srcKind,
		SourceKey:  srcKey,
		TargetKind: dstKind,
		TargetKey:  dstKey,
		Notes:      notes,
		Source:     source,
	})
	if err != nil {
		return storage.CatalogDependencyRecord{}, err
	}

	if normKey := strings.ToLower(strings.TrimSpace(req.RelationKey)); normKey != "" {
		dismissed, dErr := s.loadDismissedRelationKeys(ctx)
		if dErr != nil {
			log.Printf("app: load dismissed relations during ConfirmVirtualRelation: %v", dErr)
		} else if dismissed[normKey] {
			delete(dismissed, normKey)
			_ = s.saveDismissedRelationKeys(ctx, dismissed)
		}
	}
	s.invalidateLogbookCache()
	return rec, nil
}

// DismissInferredRelation hides an inferred relation false positive from future discovery and exports.
func (s *Service) DismissInferredRelation(relationKey string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	norm := strings.ToLower(strings.TrimSpace(relationKey))
	if norm == "" {
		return errors.New("relation_key is required")
	}
	ctx := s.baseContext()
	dismissed, err := s.loadDismissedRelationKeys(ctx)
	if err != nil {
		return err
	}
	dismissed[norm] = true
	return s.saveDismissedRelationKeys(ctx, dismissed)
}

// ResetDismissedRelations clears all previously dismissed inferred relations.
func (s *Service) ResetDismissedRelations() error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	return s.saveDismissedRelationKeys(s.baseContext(), map[string]bool{})
}

// DiscoverContextRelations discovers related tables, routines, saved queries, and inferred/virtual
// column edges for the current AI Context basket selection, scoped strictly to target databases.
func (s *Service) DiscoverContextRelations(req ContextRelationDiscoveryRequest) (ContextRelationDiscoveryResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return ContextRelationDiscoveryResult{}, err
	}
	out := ContextRelationDiscoveryResult{
		RelatedTables:        []RelatedTableSuggestion{},
		MissingRoutineTables: []RelatedTableSuggestion{},
		RelatedRoutines:      []RelatedRoutineSuggestion{},
		RelatedQueries:       []RelatedQuerySuggestion{},
		Relations:            []ContextRelationEdge{},
	}
	ctx := s.baseContext()
	dismissed, err := s.loadDismissedRelationKeys(ctx)
	if err != nil {
		return ContextRelationDiscoveryResult{}, err
	}
	out.DismissedCount = len(dismissed)

	if len(req.ObjectIDs) == 0 && len(req.RoutineIDs) == 0 {
		return out, nil
	}

	st := s.activeStore()
	selObjSet := make(map[string]bool, len(req.ObjectIDs))
	for _, id := range req.ObjectIDs {
		if id != "" {
			selObjSet[id] = true
		}
	}
	selRtSet := make(map[string]bool, len(req.RoutineIDs))
	for _, id := range req.RoutineIDs {
		if id != "" {
			selRtSet[id] = true
		}
	}
	selSQSet := make(map[string]bool, len(req.SavedQueryIDs))
	for _, id := range req.SavedQueryIDs {
		if id != "" {
			selSQSet[id] = true
		}
	}

	targetDBSet := make(map[string]bool)
	if len(req.ObjectIDs) > 0 {
		selObjs, err := st.ListDBObjectsByIDs(ctx, req.ObjectIDs)
		if err != nil {
			return out, err
		}
		for _, o := range selObjs {
			if o.DatabaseID != "" {
				targetDBSet[o.DatabaseID] = true
			}
		}
	}
	var selRoutines []storage.RoutineRecord
	if len(req.RoutineIDs) > 0 {
		rts, err := st.ListRoutinesByIDs(ctx, req.RoutineIDs)
		if err != nil {
			return out, err
		}
		selRoutines = rts
		for _, rt := range rts {
			if rt.DatabaseID != "" {
				targetDBSet[rt.DatabaseID] = true
			}
		}
	}
	if len(targetDBSet) == 0 {
		return out, nil
	}

	servers, err := st.ListServers(ctx)
	if err != nil {
		return out, err
	}
	srvByID := make(map[string]storage.ServerRecord, len(servers))
	for _, srv := range servers {
		srvByID[srv.ID] = srv
	}
	allDBs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return out, err
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(allDBs))
	otherDBNamesBySrv := make(map[string]map[string]bool)
	for _, d := range allDBs {
		dbByID[d.ID] = d
		if otherDBNamesBySrv[d.ServerID] == nil {
			otherDBNamesBySrv[d.ServerID] = make(map[string]bool)
		}
		otherDBNamesBySrv[d.ServerID][strings.ToLower(d.Name)] = true
	}

	allDeps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return out, err
	}
	allQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return out, err
	}

	seenRelTable := make(map[string]bool)
	seenMissingTable := make(map[string]bool)
	seenRelRoutine := make(map[string]bool)
	seenRelQuery := make(map[string]bool)
	seenEdge := make(map[string]bool)

	for dbID := range targetDBSet {
		db, ok := dbByID[dbID]
		if !ok {
			continue
		}
		srv := srvByID[db.ServerID]
		dbObjs, err := st.ListDBObjects(ctx, dbID)
		if err != nil {
			return out, err
		}
		objByID := make(map[string]storage.DBObjectRecord, len(dbObjs))
		objIDs := make([]string, 0, len(dbObjs))
		for _, o := range dbObjs {
			if o.ParentObjectID != "" {
				continue
			}
			objByID[o.ID] = o
			objIDs = append(objIDs, o.ID)
		}
		cols, err := st.ListColumnsByObjectIDs(ctx, objIDs)
		if err != nil {
			return out, err
		}
		fks, err := st.ListForeignKeys(ctx, dbID)
		if err != nil {
			return out, err
		}
		dbRoutines, err := st.ListRoutines(ctx, dbID)
		if err != nil {
			return out, err
		}
		rtByID := make(map[string]storage.RoutineRecord, len(dbRoutines))
		for _, rt := range dbRoutines {
			rtByID[rt.ID] = rt
		}

		dbQueries := make([]storage.SavedQueryRecord, 0)
		for _, sq := range allQueries {
			if sq.ServerID != "" && db.ServerID != "" && sq.ServerID != db.ServerID {
				continue
			}
			if sq.DatabaseID == dbID || (sq.DatabaseID == "" && strings.EqualFold(sq.DatabaseName, db.Name)) {
				dbQueries = append(dbQueries, sq)
			}
		}

		// 1. Missing tables read/written by selected routines in this DB.
		otherDBs := make(map[string]bool, len(otherDBNamesBySrv[db.ServerID]))
		for n := range otherDBNamesBySrv[db.ServerID] {
			if !strings.EqualFold(n, db.Name) {
				otherDBs[n] = true
			}
		}
		for _, rt := range selRoutines {
			if rt.DatabaseID != dbID || strings.TrimSpace(rt.Definition) == "" {
				continue
			}
			rtLabel := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
			reads, writes := analyzer.TableAccessForDB(srv.Engine, rt.Definition, db.Name, otherDBs, dbObjs)
			addRtObj := func(o storage.DBObjectRecord, accessKind string) {
				if selObjSet[o.ID] || o.ParentObjectID != "" {
					return
				}
				sug := RelatedTableSuggestion{
					ID:           o.ID,
					Label:        storage.QualifiedObjectName(o.SchemaName, o.Name),
					DatabaseID:   db.ID,
					DatabaseName: db.Name,
					ServerID:     db.ServerID,
					Group:        "routine_table",
					Confidence:   "high",
					Evidence:     rtLabel,
					AccessKind:   accessKind,
				}
				if !seenMissingTable[o.ID] {
					seenMissingTable[o.ID] = true
					out.MissingRoutineTables = append(out.MissingRoutineTables, sug)
				}
				if !seenRelTable[o.ID] {
					seenRelTable[o.ID] = true
					out.RelatedTables = append(out.RelatedTables, sug)
				}
			}
			for _, w := range writes {
				addRtObj(w, "WRITE")
			}
			for _, r := range reads {
				addRtObj(r, "READ")
			}
		}

		// 2. Declared FKs, virtual relations, JOINs, PK matches, and stem matches for selected objects.
		dbFocusObjs := make(map[string]bool)
		dbFocusObjSlice := make([]string, 0)
		for id := range selObjSet {
			if _, ok := objByID[id]; ok {
				dbFocusObjs[id] = true
				dbFocusObjSlice = append(dbFocusObjSlice, id)
			}
		}

		if len(dbFocusObjs) > 0 {
			rels, relWarnings := analyzer.InferDatabaseRelationsWithWarnings(analyzer.InferRelationsInput{
				Engine:         srv.Engine,
				ServerID:       db.ServerID,
				Database:       db,
				Objects:        dbObjs,
				Columns:        cols,
				ForeignKeys:    fks,
				Routines:       dbRoutines,
				SavedQueries:   dbQueries,
				Dependencies:   allDeps,
				DismissedKeys:  dismissed,
				FocusObjectIDs: dbFocusObjs,
			})
			for _, w := range relWarnings {
				dup := false
				for _, existing := range out.Warnings {
					if existing == w {
						dup = true
						break
					}
				}
				if !dup {
					out.Warnings = append(out.Warnings, w)
				}
			}
			for _, r := range rels {
				if r.Source != "fk" && !seenEdge[r.Key] {
					seenEdge[r.Key] = true
					out.Relations = append(out.Relations, ContextRelationEdge{
						Key:           r.Key,
						ServerID:      db.ServerID,
						DatabaseID:    db.ID,
						DatabaseName:  db.Name,
						SrcObjectID:   r.SrcObjectID,
						SrcObjectName: r.SrcObjectName,
						SrcColumn:     r.SrcColumn,
						DstObjectID:   r.DstObjectID,
						DstObjectName: r.DstObjectName,
						DstColumn:     r.DstColumn,
						Source:        r.Source,
						Confidence:    r.Confidence,
						Evidence:      r.Evidence,
						JoinSnippet:   r.JoinSnippet,
						Confirmed:     r.Source == "virtual",
						DependencyID:  r.DependencyID,
					})
				}

				// Determine neighbor table outside current basket.
				neighborID := ""
				neighborLabel := ""
				group := r.Source
				if selObjSet[r.SrcObjectID] && !selObjSet[r.DstObjectID] {
					neighborID = r.DstObjectID
					neighborLabel = r.DstObjectName
					if r.Source == "fk" {
						group = "fk_parent"
					}
				} else if selObjSet[r.DstObjectID] && !selObjSet[r.SrcObjectID] {
					neighborID = r.SrcObjectID
					neighborLabel = r.SrcObjectName
					if r.Source == "fk" {
						group = "fk_child"
					}
				}
				if neighborID != "" && !seenRelTable[neighborID] {
					seenRelTable[neighborID] = true
					out.RelatedTables = append(out.RelatedTables, RelatedTableSuggestion{
						ID:           neighborID,
						Label:        neighborLabel,
						DatabaseID:   db.ID,
						DatabaseName: db.Name,
						ServerID:     db.ServerID,
						Group:        group,
						Confidence:   r.Confidence,
						Evidence:     r.Evidence,
					})
				}
			}

			// 3. Routines referencing selected objects in this DB.
			refRtIDs := exporter.ExpandReferencingRoutines(dbFocusObjSlice, dbObjs, dbRoutines)
			for _, rtID := range refRtIDs {
				if selRtSet[rtID] || seenRelRoutine[rtID] {
					continue
				}
				rt, ok := rtByID[rtID]
				if !ok {
					continue
				}
				seenRelRoutine[rtID] = true
				out.RelatedRoutines = append(out.RelatedRoutines, RelatedRoutineSuggestion{
					ID:           rt.ID,
					Label:        storage.QualifiedObjectName(rt.SchemaName, rt.Name),
					RoutineType:  rt.RoutineType,
					DatabaseID:   db.ID,
					DatabaseName: db.Name,
					Reason:       "references_table",
					Evidence:     db.Name,
				})
			}

			// 4. Saved queries mentioning selected objects in this DB.
			for _, sq := range dbQueries {
				if selSQSet[sq.ID] || seenRelQuery[sq.ID] {
					continue
				}
				for _, oid := range dbFocusObjSlice {
					o := objByID[oid]
					if analyzer.Mentions(sq.SQLText, o.Name) {
						seenRelQuery[sq.ID] = true
						out.RelatedQueries = append(out.RelatedQueries, RelatedQuerySuggestion{
							ID:           sq.ID,
							Title:        sq.Title,
							DatabaseID:   db.ID,
							DatabaseName: db.Name,
							MatchedTable: storage.QualifiedObjectName(o.SchemaName, o.Name),
						})
						break
					}
				}
			}
		}

		// 5. Routines called by selected routines in this DB.
		for _, rt := range selRoutines {
			if rt.DatabaseID != dbID || strings.TrimSpace(rt.Definition) == "" {
				continue
			}
			analysis := analyzer.AnalyzeRoutineExecution(srv.Engine, rt, dbRoutines)
			rtLabel := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
			for _, call := range analysis.Calls {
				if call.TargetDB != "" && !strings.EqualFold(call.TargetDB, db.Name) {
					continue
				}
				for _, cand := range dbRoutines {
					if selRtSet[cand.ID] || seenRelRoutine[cand.ID] || cand.ID == rt.ID {
						continue
					}
					if !strings.EqualFold(cand.Name, call.TargetName) {
						continue
					}
					if call.TargetSchema != "" && cand.SchemaName != "" && !strings.EqualFold(cand.SchemaName, call.TargetSchema) {
						continue
					}
					seenRelRoutine[cand.ID] = true
					out.RelatedRoutines = append(out.RelatedRoutines, RelatedRoutineSuggestion{
						ID:           cand.ID,
						Label:        storage.QualifiedObjectName(cand.SchemaName, cand.Name),
						RoutineType:  cand.RoutineType,
						DatabaseID:   db.ID,
						DatabaseName: db.Name,
						Reason:       "called_by_routine",
						Evidence:     rtLabel,
					})
					break
				}
			}
		}
	}

	sort.Slice(out.RelatedTables, func(i, j int) bool {
		if out.RelatedTables[i].Group != out.RelatedTables[j].Group {
			return out.RelatedTables[i].Group < out.RelatedTables[j].Group
		}
		return strings.ToLower(out.RelatedTables[i].Label) < strings.ToLower(out.RelatedTables[j].Label)
	})
	sort.Slice(out.MissingRoutineTables, func(i, j int) bool {
		return strings.ToLower(out.MissingRoutineTables[i].Label) < strings.ToLower(out.MissingRoutineTables[j].Label)
	})
	sort.Slice(out.RelatedRoutines, func(i, j int) bool {
		return strings.ToLower(out.RelatedRoutines[i].Label) < strings.ToLower(out.RelatedRoutines[j].Label)
	})
	sort.Slice(out.RelatedQueries, func(i, j int) bool {
		return strings.ToLower(out.RelatedQueries[i].Title) < strings.ToLower(out.RelatedQueries[j].Title)
	})
	return out, nil
}

func splitQualifiedSchemaObject(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.IndexByte(trimmed, '.'); idx > 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx+1:])
	}
	return "", trimmed
}
