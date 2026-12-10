package app

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/ai"
	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

const (
	searchResultCap        = 100
	routineSearchBatchSize = 50
)

// SearchCatalog performs an offline search across stored catalog metadata as well as
// lazily decrypted routine definitions and annotation notes, capped at searchResultCap per category.
func (s *Service) SearchCatalog(query string) (SearchResults, error) {
	if err := s.requireUnlocked(); err != nil {
		return SearchResults{}, err
	}
	res := SearchResults{
		Query:       query,
		Objects:     make([]SearchObjectHit, 0),
		Columns:     make([]SearchColumnHit, 0),
		Routines:    make([]SearchRoutineHit, 0),
		Annotations: make([]storage.AnnotationRecord, 0),
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return res, nil
	}

	ctx := s.baseContext()
	st := s.activeStore()

	objRows, err := st.SearchDBObjects(ctx, query, searchResultCap)
	if err != nil {
		return SearchResults{}, err
	}
	for _, row := range objRows {
		res.Objects = append(res.Objects, SearchObjectHit{
			DBObjectRecord: row.DBObjectRecord,
			ServerID:       row.ServerID,
			ServerName:     row.ServerName,
			DatabaseName:   row.DatabaseName,
		})
	}

	colRows, err := st.SearchColumns(ctx, query, searchResultCap)
	if err != nil {
		return SearchResults{}, err
	}
	for _, row := range colRows {
		res.Columns = append(res.Columns, SearchColumnHit{
			ColumnRecord: row.ColumnRecord,
			DatabaseID:   row.DatabaseID,
			DatabaseName: row.DatabaseName,
			SchemaName:   row.SchemaName,
			ObjectName:   row.ObjectName,
		})
	}

	servers, err := st.ListServers(ctx)
	if err != nil {
		return SearchResults{}, err
	}
	srvNameByID := make(map[string]string, len(servers))
	for _, srv := range servers {
		srvNameByID[srv.ID] = srv.Name
	}

	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return SearchResults{}, err
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(dbs))
	var nameMatchIDs []string
	var nonNameMatchIDs []string
	for _, db := range dbs {
		dbByID[db.ID] = db
		metaList, err := st.ListRoutinesMetadata(ctx, db.ID)
		if err != nil {
			return SearchResults{}, err
		}
		for _, rt := range metaList {
			nameMatch := containsCI(rt.Name, needle) || containsCI(rt.SchemaName, needle) ||
				containsCI(rt.Signature, needle) || containsCI(rt.Description, needle)
			if nameMatch {
				if len(nameMatchIDs) < searchResultCap {
					nameMatchIDs = append(nameMatchIDs, rt.ID)
				}
			} else if len(nameMatchIDs) < searchResultCap {
				nonNameMatchIDs = append(nonNameMatchIDs, rt.ID)
			}
		}
	}

	appendRoutineHit := func(rt storage.RoutineRecord, snippet string) {
		db := dbByID[rt.DatabaseID]
		res.Routines = append(res.Routines, SearchRoutineHit{
			ID:           rt.ID,
			DatabaseID:   rt.DatabaseID,
			ServerID:     db.ServerID,
			ServerName:   srvNameByID[db.ServerID],
			DatabaseName: db.Name,
			SchemaName:   rt.SchemaName,
			Name:         rt.Name,
			RoutineType:  rt.RoutineType,
			Signature:    rt.Signature,
			Description:  rt.Description,
			MatchSnippet: snippet,
		})
	}

	if len(nameMatchIDs) > 0 {
		rts, err := st.ListRoutinesByIDs(ctx, nameMatchIDs)
		if err != nil {
			return SearchResults{}, err
		}
		rtByID := make(map[string]storage.RoutineRecord, len(rts))
		for _, rt := range rts {
			rtByID[rt.ID] = rt
		}
		for _, id := range nameMatchIDs {
			rt, ok := rtByID[id]
			if !ok {
				continue
			}
			snippet := ""
			if containsCI(rt.Definition, needle) {
				snippet = extractMatchSnippet(rt.Definition, needle)
			}
			appendRoutineHit(rt, snippet)
		}
	}

	for start := 0; len(res.Routines) < searchResultCap && start < len(nonNameMatchIDs); start += routineSearchBatchSize {
		end := start + routineSearchBatchSize
		if end > len(nonNameMatchIDs) {
			end = len(nonNameMatchIDs)
		}
		batch := nonNameMatchIDs[start:end]
		rts, err := st.ListRoutinesByIDs(ctx, batch)
		if err != nil {
			return SearchResults{}, err
		}
		rtByID := make(map[string]storage.RoutineRecord, len(rts))
		for _, rt := range rts {
			rtByID[rt.ID] = rt
		}
		for _, id := range batch {
			rt, ok := rtByID[id]
			if !ok || !containsCI(rt.Definition, needle) {
				continue
			}
			appendRoutineHit(rt, extractMatchSnippet(rt.Definition, needle))
			if len(res.Routines) >= searchResultCap {
				break
			}
		}
	}

	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return SearchResults{}, err
	}
	for _, ann := range anns {
		if containsCI(ann.TargetKind, needle) || containsCI(ann.TargetKey, needle) || containsCI(ann.Notes, needle) {
			res.Annotations = append(res.Annotations, ann)
			if len(res.Annotations) >= searchResultCap {
				break
			}
		}
	}

	return res, nil
}

// GetObjectDetail returns full object, column, foreign-key, and annotation metadata.
func (s *Service) GetObjectDetail(objectID string) (ObjectDetail, error) {
	if err := s.requireUnlocked(); err != nil {
		return ObjectDetail{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	obj, err := st.GetDBObjectByID(ctx, objectID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ObjectDetail{}, fmt.Errorf("object %q not found", objectID)
		}
		return ObjectDetail{}, err
	}
	db, err := st.GetDatabase(ctx, obj.DatabaseID)
	if err != nil {
		return ObjectDetail{}, err
	}
	srv, err := st.GetServer(ctx, db.ServerID)
	if err != nil {
		return ObjectDetail{}, err
	}
	cols, err := st.ListColumns(ctx, obj.ID)
	if err != nil {
		return ObjectDetail{}, err
	}
	allFKs, err := st.ListForeignKeys(ctx, db.ID)
	if err != nil {
		return ObjectDetail{}, err
	}
	fks := make([]storage.ForeignKeyRecord, 0)
	for _, fk := range allFKs {
		if fk.SrcObjectID == obj.ID || fk.DstObjectID == obj.ID {
			fks = append(fks, fk)
		}
	}
	anns, err := s.matchingObjectAnnotations(obj, db, srv, cols)
	if err != nil {
		return ObjectDetail{}, err
	}
	colKeys := make(map[string]string, len(cols))
	for _, col := range cols {
		if k := storage.AnnotationKeyColumn(srv.ID, db.Name, obj.SchemaName, obj.Name, col.Name); k != "" {
			colKeys[col.Name] = k
		}
	}
	return ObjectDetail{
		Object:               obj,
		Database:             db,
		Server:               s.toServerView(srv, 0),
		Columns:              cols,
		ForeignKeys:          fks,
		Annotations:          anns,
		AnnotationKey:        storage.AnnotationKeyObject(srv.ID, db.Name, obj.SchemaName, obj.Name),
		ColumnAnnotationKeys: colKeys,
	}, nil
}

// GetRoutineDetail returns a single routine with its decrypted SQL definition.
func (s *Service) GetRoutineDetail(routineID string) (storage.RoutineRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.RoutineRecord{}, err
	}
	rt, err := s.activeStore().GetRoutineByID(s.baseContext(), routineID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return storage.RoutineRecord{}, fmt.Errorf("routine %q not found", routineID)
		}
		return storage.RoutineRecord{}, err
	}
	return rt, nil
}

// FindReferencingRoutines finds stored procedures, functions, and triggers referencing tableName/columnName.
func (s *Service) FindReferencingRoutines(databaseID, tableName, columnName string) ([]analyzer.RoutineHit, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	routines, err := s.activeStore().ListRoutines(s.baseContext(), databaseID)
	if err != nil {
		return nil, err
	}
	hits := analyzer.FindRoutinesReferencing(tableName, columnName, routines)
	if hits == nil {
		hits = make([]analyzer.RoutineHit, 0)
	}
	return hits, nil
}

// ListPrincipals returns stored principals matching query (on Name or PrincipalType, case-insensitive)
// for serverID, or across all servers when serverID is empty, capped at 100 entries.
func (s *Service) ListPrincipals(serverID, query string) ([]storage.PrincipalRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	trimmedServer := strings.TrimSpace(serverID)
	needle := strings.ToLower(strings.TrimSpace(query))

	var serverIDs []string
	if trimmedServer != "" {
		serverIDs = []string{trimmedServer}
	} else {
		servers, err := st.ListServers(ctx)
		if err != nil {
			return nil, err
		}
		for _, srv := range servers {
			serverIDs = append(serverIDs, srv.ID)
		}
	}

	out := make([]storage.PrincipalRecord, 0)
	for _, sid := range serverIDs {
		principals, err := st.ListPrincipals(ctx, sid)
		if err != nil {
			return nil, err
		}
		for _, p := range principals {
			if needle != "" && !containsCI(p.Name, needle) && !containsCI(p.PrincipalType, needle) {
				continue
			}
			out = append(out, p)
			if len(out) >= searchResultCap {
				return out, nil
			}
		}
	}
	return out, nil
}

// ListServerDatabases returns cataloged databases for serverID (or all servers when empty).
func (s *Service) ListServerDatabases(serverID string) ([]storage.DatabaseRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	trimmed := strings.TrimSpace(serverID)
	if trimmed == "" {
		return st.ListAllDatabases(ctx)
	}
	return st.ListDatabases(ctx, trimmed)
}

// ListDatabaseCatalog returns cataloged objects and routine metadata for a single database.
func (s *Service) ListDatabaseCatalog(databaseID string) (DatabaseCatalogView, error) {
	if err := s.requireUnlocked(); err != nil {
		return DatabaseCatalogView{}, err
	}
	trimmed := strings.TrimSpace(databaseID)
	if trimmed == "" {
		return DatabaseCatalogView{}, errors.New("databaseID is required")
	}
	ctx := s.baseContext()
	st := s.activeStore()
	db, err := st.GetDatabase(ctx, trimmed)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DatabaseCatalogView{}, fmt.Errorf("database %q not found", trimmed)
		}
		return DatabaseCatalogView{}, err
	}
	objects, err := st.ListDBObjects(ctx, trimmed)
	if err != nil {
		return DatabaseCatalogView{}, err
	}
	routines, err := st.ListRoutinesMetadata(ctx, trimmed)
	if err != nil {
		return DatabaseCatalogView{}, err
	}
	fks, err := st.ListForeignKeys(ctx, trimmed)
	if err != nil {
		return DatabaseCatalogView{}, err
	}
	return DatabaseCatalogView{
		Database:    db,
		Objects:     objects,
		Routines:    routines,
		ForeignKeys: fks,
	}, nil
}

// QueryPrincipalAccess resolves effective direct and role-inherited permissions for principalID.
func (s *Service) QueryPrincipalAccess(principalID string) (PrincipalAccessView, error) {
	if err := s.requireUnlocked(); err != nil {
		return PrincipalAccessView{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return PrincipalAccessView{}, err
	}

	for _, srv := range servers {
		principals, err := st.ListPrincipals(ctx, srv.ID)
		if err != nil {
			return PrincipalAccessView{}, err
		}
		prinByID := make(map[string]storage.PrincipalRecord, len(principals))
		for _, p := range principals {
			prinByID[p.ID] = p
		}
		target, ok := prinByID[principalID]
		if !ok {
			continue
		}

		memberships, err := st.ListMemberships(ctx, srv.ID)
		if err != nil {
			return PrincipalAccessView{}, err
		}
		rolesByMember := make(map[string][]string)
		for _, m := range memberships {
			rolesByMember[m.MemberPrincipalID] = append(rolesByMember[m.MemberPrincipalID], m.RolePrincipalID)
		}

		visited := map[string]bool{principalID: true}
		queue := []string{principalID}
		inherited := make([]storage.PrincipalRecord, 0)
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			for _, roleID := range rolesByMember[curr] {
				if visited[roleID] {
					continue
				}
				visited[roleID] = true
				queue = append(queue, roleID)
				if rolePrin, exists := prinByID[roleID]; exists {
					inherited = append(inherited, rolePrin)
				}
			}
		}

		perms, err := st.ListPermissions(ctx, srv.ID)
		if err != nil {
			return PrincipalAccessView{}, err
		}
		effectivePerms := make([]storage.PermissionRecord, 0)
		for _, perm := range perms {
			if visited[perm.PrincipalID] {
				effectivePerms = append(effectivePerms, perm)
			}
		}

		return PrincipalAccessView{
			Principal:      target,
			InheritedRoles: inherited,
			Permissions:    effectivePerms,
		}, nil
	}

	return PrincipalAccessView{}, fmt.Errorf("principal %q not found", principalID)
}

// QueryTargetAccess resolves all principals that hold direct or role-inherited access to a database/object.
func (s *Service) QueryTargetAccess(serverID, dbName, objectName string) (TargetAccessView, error) {
	if err := s.requireUnlocked(); err != nil {
		return TargetAccessView{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	principals, err := st.ListPrincipals(ctx, serverID)
	if err != nil {
		return TargetAccessView{}, err
	}
	memberships, err := st.ListMemberships(ctx, serverID)
	if err != nil {
		return TargetAccessView{}, err
	}
	permissions, err := st.ListPermissions(ctx, serverID)
	if err != nil {
		return TargetAccessView{}, err
	}
	dbs, err := st.ListDatabases(ctx, serverID)
	if err != nil {
		return TargetAccessView{}, err
	}

	dbNameByID := make(map[string]string, len(dbs))
	for _, db := range dbs {
		dbNameByID[db.ID] = db.Name
	}
	prinByID := make(map[string]storage.PrincipalRecord, len(principals))
	for _, p := range principals {
		prinByID[p.ID] = p
	}

	membersByRole := make(map[string][]string)
	for _, m := range memberships {
		membersByRole[m.RolePrincipalID] = append(membersByRole[m.RolePrincipalID], m.MemberPrincipalID)
	}

	view := TargetAccessView{
		ServerID:   serverID,
		DBName:     dbName,
		ObjectName: objectName,
		Entries:    make([]TargetAccessEntry, 0),
	}

	seen := make(map[string]struct{})
	addEntry := func(p storage.PrincipalRecord, perm storage.PermissionRecord, viaRole string) {
		key := p.ID + "|" + perm.ID + "|" + viaRole
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		view.Entries = append(view.Entries, TargetAccessEntry{
			Principal:  p,
			Permission: perm,
			ViaRole:    viaRole,
		})
	}

	for _, perm := range permissions {
		if !permissionMatchesTarget(perm, dbNameByID[perm.DatabaseID], dbName, objectName) {
			continue
		}
		holder, ok := prinByID[perm.PrincipalID]
		if !ok {
			continue
		}
		addEntry(holder, perm, "")

		visited := map[string]bool{holder.ID: true}
		queue := []string{holder.ID}
		for len(queue) > 0 {
			roleID := queue[0]
			queue = queue[1:]
			for _, memberID := range membersByRole[roleID] {
				if visited[memberID] {
					continue
				}
				visited[memberID] = true
				queue = append(queue, memberID)
				if member, exists := prinByID[memberID]; exists {
					addEntry(member, perm, holder.Name)
				}
			}
		}
	}

	sort.Slice(view.Entries, func(i, j int) bool {
		if view.Entries[i].Principal.Name != view.Entries[j].Principal.Name {
			return view.Entries[i].Principal.Name < view.Entries[j].Principal.Name
		}
		return view.Entries[i].Permission.ID < view.Entries[j].Permission.ID
	})
	return view, nil
}

// UpsertAnnotation creates or updates a persistent business annotation.
func (s *Service) UpsertAnnotation(req UpsertAnnotationRequest) (storage.AnnotationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.AnnotationRecord{}, err
	}
	rec, err := s.activeStore().UpsertAnnotation(s.baseContext(), storage.AnnotationRecord{
		TargetKind: strings.TrimSpace(req.TargetKind),
		TargetKey:  strings.TrimSpace(req.TargetKey),
		Notes:      req.Notes,
		Source:     strings.TrimSpace(req.Source),
	})
	if err != nil {
		return storage.AnnotationRecord{}, err
	}
	s.invalidateLogbookCache()
	return rec, nil
}

// ListAnnotations returns decrypted annotations matching the optional filters.
func (s *Service) ListAnnotations(targetKind, targetKeyPrefix string) ([]storage.AnnotationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListAnnotations(s.baseContext(), targetKind, targetKeyPrefix)
}

// DeleteAnnotation removes a stored annotation by ID (used e.g. to discard an AI draft).
func (s *Service) DeleteAnnotation(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return errors.New("annotation id must not be empty")
	}
	if err := s.activeStore().DeleteAnnotation(s.baseContext(), id); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// ImportAnnotationDraftsJSON parses pasted LLM JSON output and saves drafts with source="ai_draft".
func (s *Service) ImportAnnotationDraftsJSON(rawJSON string) ([]storage.AnnotationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	drafts, err := ai.ParseAnnotationDraftsJSON(rawJSON)
	if err != nil {
		return nil, err
	}
	return s.saveAnnotationDrafts(drafts)
}

func (s *Service) saveAnnotationDrafts(drafts []ai.AnnotationDraft) ([]storage.AnnotationRecord, error) {
	ctx := s.baseContext()
	records := make([]storage.AnnotationRecord, 0, len(drafts))
	for _, d := range drafts {
		records = append(records, storage.AnnotationRecord{
			TargetKind: d.TargetKind,
			TargetKey:  d.TargetKey,
			Notes:      d.Notes,
			Source:     "ai_draft",
		})
	}
	saved, err := s.activeStore().UpsertAIDraftAnnotationsTx(ctx, records)
	if err != nil {
		return nil, err
	}
	s.invalidateLogbookCache()
	return saved, nil
}

func (s *Service) matchingObjectAnnotations(
	obj storage.DBObjectRecord,
	db storage.DatabaseRecord,
	srv storage.ServerRecord,
	cols []storage.ColumnRecord,
) ([]storage.AnnotationRecord, error) {
	all, err := s.activeStore().ListAnnotations(s.baseContext(), "", "")
	if err != nil {
		return nil, err
	}
	qualifiedObj := storage.QualifiedObjectName(obj.SchemaName, obj.Name)

	scopedBases := make([]string, 0, 8)
	addBase := func(parts ...string) {
		for _, p := range parts {
			if strings.TrimSpace(p) == "" {
				return
			}
		}
		scopedBases = append(scopedBases, strings.ToLower(strings.Join(parts, "/")))
	}
	if obj.ID != "" {
		scopedBases = append(scopedBases, strings.ToLower(obj.ID))
	}
	if k := storage.AnnotationKeyObject(srv.ID, db.Name, obj.SchemaName, obj.Name); k != "" {
		scopedBases = append(scopedBases, strings.ToLower(k))
	}
	addBase(srv.ID, db.ID, qualifiedObj)
	addBase(srv.Name, db.Name, qualifiedObj)
	if obj.SchemaName != "" {
		addBase(srv.ID, db.Name, obj.SchemaName, obj.Name)
		addBase(srv.ID, db.ID, obj.SchemaName, obj.Name)
		addBase(srv.Name, db.Name, obj.SchemaName, obj.Name)
	}

	objKeyCandidates := make(map[string]bool, len(scopedBases))
	colPrefixes := make([]string, 0, len(scopedBases)*2)
	for _, base := range scopedBases {
		objKeyCandidates[base] = true
		colPrefixes = append(colPrefixes, base+".", base+"/")
	}

	colIDSet := make(map[string]bool, len(cols))
	for _, c := range cols {
		colIDSet[strings.ToLower(c.ID)] = true
	}

	out := make([]storage.AnnotationRecord, 0)
	for _, ann := range all {
		k := strings.ToLower(ann.TargetKey)
		switch strings.ToLower(ann.TargetKind) {
		case "object":
			if objKeyCandidates[k] {
				out = append(out, ann)
			}
		case "column":
			if colIDSet[k] {
				out = append(out, ann)
				continue
			}
			for _, prefix := range colPrefixes {
				if strings.HasPrefix(k, prefix) && len(k) > len(prefix) {
					out = append(out, ann)
					break
				}
			}
		}
	}
	return out, nil
}

func permissionMatchesTarget(perm storage.PermissionRecord, permDBName, targetDBName, targetObjectName string) bool {
	if targetDBName != "" {
		if !strings.EqualFold(perm.ScopeType, "SERVER") {
			if permDBName != "" && !strings.EqualFold(permDBName, targetDBName) {
				return false
			}
			if permDBName == "" && strings.EqualFold(perm.ScopeType, "DATABASE") && !strings.EqualFold(perm.ObjectName, targetDBName) {
				return false
			}
		}
	}
	if targetObjectName == "" {
		return true
	}
	if perm.ObjectName == "" || strings.EqualFold(perm.ScopeType, "SERVER") || strings.EqualFold(perm.ScopeType, "DATABASE") {
		return true
	}
	if strings.EqualFold(perm.ObjectName, targetObjectName) {
		return true
	}
	// Allow bare table match against schema.table.
	if idx := strings.LastIndexByte(perm.ObjectName, '.'); idx >= 0 {
		if strings.EqualFold(perm.ObjectName[idx+1:], targetObjectName) {
			return true
		}
	}
	if idx := strings.LastIndexByte(targetObjectName, '.'); idx >= 0 {
		if strings.EqualFold(perm.ObjectName, targetObjectName[idx+1:]) {
			return true
		}
	}
	return false
}

func containsCI(haystack, needleLower string) bool {
	if haystack == "" || needleLower == "" {
		return false
	}
	return strings.Contains(strings.ToLower(haystack), needleLower)
}

func extractMatchSnippet(text, needleLower string) string {
	lower := strings.ToLower(text)
	idx := strings.Index(lower, needleLower)
	if idx < 0 {
		return ""
	}
	start := idx - 40
	if start < 0 {
		start = 0
	}
	end := idx + len(needleLower) + 80
	if end > len(text) {
		end = len(text)
	}
	snippet := strings.Join(strings.Fields(text[start:end]), " ")
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(text) {
		snippet = snippet + "..."
	}
	return snippet
}
