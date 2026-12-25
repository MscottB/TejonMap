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

// SearchCatalog performs an offline substring search across stored catalog metadata as well as
// lazily decrypted routine definitions and annotation notes, capped at searchResultCap per category.
func (s *Service) SearchCatalog(query string) (SearchResults, error) {
	return s.SearchCatalogWithOptions(SearchCatalogRequest{
		Query:     query,
		MatchMode: "contains",
	})
}

// SearchCatalogWithOptions performs an offline search supporting "contains" (default) or "exact" word mode.
func (s *Service) SearchCatalogWithOptions(req SearchCatalogRequest) (SearchResults, error) {
	if err := s.requireUnlocked(); err != nil {
		return SearchResults{}, err
	}
	exact := strings.EqualFold(strings.TrimSpace(req.MatchMode), "exact")
	mode := "contains"
	if exact {
		mode = "exact"
	}
	res := SearchResults{
		Query:       req.Query,
		MatchMode:   mode,
		Objects:     make([]SearchObjectHit, 0),
		Columns:     make([]SearchColumnHit, 0),
		Routines:    make([]SearchRoutineHit, 0),
		Annotations: make([]storage.AnnotationRecord, 0),
		SearchCap:   searchResultCap,
	}
	trimmedQuery := strings.TrimSpace(req.Query)
	needle := strings.ToLower(trimmedQuery)
	if needle == "" {
		return res, nil
	}

	ctx := s.baseContext()
	st := s.activeStore()

	var (
		objRows []storage.SearchDBObjectRow
		colRows []storage.SearchColumnRow
		err     error
	)
	probeCap := searchResultCap + 1
	if exact {
		objRows, err = st.SearchDBObjectsExact(ctx, trimmedQuery, probeCap)
	} else {
		objRows, err = st.SearchDBObjects(ctx, trimmedQuery, probeCap)
	}
	if err != nil {
		return SearchResults{}, err
	}
	if len(objRows) > searchResultCap {
		res.ObjectsTruncated = true
		objRows = objRows[:searchResultCap]
	}
	for _, row := range objRows {
		res.Objects = append(res.Objects, SearchObjectHit{
			DBObjectRecord: row.DBObjectRecord,
			ServerID:       row.ServerID,
			ServerName:     row.ServerName,
			DatabaseName:   row.DatabaseName,
		})
	}

	if exact {
		colRows, err = st.SearchColumnsExact(ctx, trimmedQuery, probeCap)
	} else {
		colRows, err = st.SearchColumns(ctx, trimmedQuery, probeCap)
	}
	if err != nil {
		return SearchResults{}, err
	}
	if len(colRows) > searchResultCap {
		res.ColumnsTruncated = true
		colRows = colRows[:searchResultCap]
	}
	for _, row := range colRows {
		res.Columns = append(res.Columns, SearchColumnHit{
			ColumnRecord: row.ColumnRecord,
			ServerID:     row.ServerID,
			ServerName:   row.ServerName,
			DatabaseID:   row.DatabaseID,
			DatabaseName: row.DatabaseName,
			SchemaName:   row.SchemaName,
			ObjectName:   row.ObjectName,
		})
	}

	matchesField := func(haystack string) bool {
		if exact {
			return storage.MatchesExactWordCI(haystack, trimmedQuery)
		}
		return containsCI(haystack, needle)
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
			qualified := rt.Name
			if rt.SchemaName != "" {
				qualified = rt.SchemaName + "." + rt.Name
			}
			nameMatch := matchesField(rt.Name) || matchesField(rt.SchemaName) ||
				matchesField(qualified) || matchesField(rt.Signature) || matchesField(rt.Description)
			if nameMatch {
				if len(nameMatchIDs) < probeCap {
					nameMatchIDs = append(nameMatchIDs, rt.ID)
				}
			} else if len(nameMatchIDs) < searchResultCap {
				nonNameMatchIDs = append(nonNameMatchIDs, rt.ID)
			}
		}
	}
	if len(nameMatchIDs) > searchResultCap {
		res.RoutinesTruncated = true
		nameMatchIDs = nameMatchIDs[:searchResultCap]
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
			if matchesField(rt.Definition) {
				snippet = storage.ExtractMatchSnippet(rt.Definition, trimmedQuery, exact)
			}
			appendRoutineHit(rt, snippet)
		}
	}

	for start := 0; !res.RoutinesTruncated && start < len(nonNameMatchIDs); start += routineSearchBatchSize {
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
			if !ok || !matchesField(rt.Definition) {
				continue
			}
			if len(res.Routines) >= searchResultCap {
				res.RoutinesTruncated = true
				break
			}
			appendRoutineHit(rt, storage.ExtractMatchSnippet(rt.Definition, trimmedQuery, exact))
		}
	}

	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return SearchResults{}, err
	}
	for _, ann := range anns {
		if matchesField(ann.TargetKind) || matchesField(ann.TargetKey) || matchesField(ann.Notes) {
			if len(res.Annotations) >= searchResultCap {
				res.AnnotationsTruncated = true
				break
			}
			res.Annotations = append(res.Annotations, ann)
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
	var (
		usagePtr        *storage.ObjectUsageStatRecord
		usageCaptured   bool
		usageStatsSince string
	)
	if caps, cErr := st.ListActivityCaptures(ctx, srv.ID); cErr == nil {
		if capRec, ok := caps["usage"]; ok && capRec.CapturedAt != "" {
			usageCaptured = true
			for _, note := range capRec.Notes {
				if strings.HasPrefix(note, "server_started_at|") {
					usageStatsSince = strings.TrimSpace(strings.TrimPrefix(note, "server_started_at|"))
					break
				}
			}
		}
	}
	if uRec, uErr := st.GetObjectUsageStat(ctx, srv.ID, db.Name, obj.SchemaName, obj.Name); uErr == nil && uRec != nil {
		usagePtr = uRec
		usageCaptured = true
		if uRec.StatsSince != "" {
			usageStatsSince = uRec.StatsSince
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
		Usage:                usagePtr,
		UsageCaptured:        usageCaptured,
		UsageStatsSince:      usageStatsSince,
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
	ctx := s.baseContext()
	st := s.activeStore()
	routines, err := st.ListRoutines(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	var hits []analyzer.RoutineHit
	if databaseID != "" {
		if db, dbErr := st.GetDatabase(ctx, databaseID); dbErr == nil {
			engine := storage.EngineMSSQL
			if srv, srvErr := st.GetServer(ctx, db.ServerID); srvErr == nil && srv.Engine != "" {
				engine = srv.Engine
			}
			otherDBs := make(map[string]bool)
			if srvDBs, listErr := st.ListDatabases(ctx, db.ServerID); listErr == nil {
				for _, d := range srvDBs {
					if d.ID != db.ID && !strings.EqualFold(d.Name, db.Name) {
						otherDBs[strings.ToLower(strings.TrimSpace(d.Name))] = true
					}
				}
			}
			hits = analyzer.FindRoutinesReferencingForDB(engine, db.Name, otherDBs, tableName, columnName, routines)
		} else {
			hits = analyzer.FindRoutinesReferencing(tableName, columnName, routines)
		}
	} else {
		hits = analyzer.FindRoutinesReferencing(tableName, columnName, routines)
	}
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

// QueryPrincipalAccess resolves effective direct and role-inherited permissions for principalID
// reusing resolvePrincipalEvaluation so NOINHERIT, PG 16 inherit:false, SID links, PG DB copies,
// and PUBLIC/public match Access Governance.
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
		found := false
		for _, p := range principals {
			if p.ID == principalID {
				found = true
				break
			}
		}
		if !found {
			continue
		}

		ac, err := s.getAccessCatalogContext(ctx, srv.ID, false)
		if err != nil {
			return PrincipalAccessView{}, err
		}
		target, ok := ac.prinByID[principalID]
		if !ok {
			continue
		}
		eval := resolvePrincipalEvaluationWithPerms(ac, target, false)
		return PrincipalAccessView{
			Principal:      target,
			InheritedRoles: eval.inheritedRoles,
			Permissions:    eval.effectivePerms,
		}, nil
	}

	return PrincipalAccessView{}, fmt.Errorf("principal %q not found", principalID)
}

// accessTarget is what QueryTargetAccess was asked about. object is empty for a whole database.
type accessTarget struct {
	db, schema, object string
	kind               string // "object" | "routine" | ""
}

// QueryTargetAccess resolves who reaches a table, view or routine: grants on it, on its schema,
// database- or server-wide grants that cover its kind, fixed roles and superusers, each expanded
// to the members of the holder. With an empty objectName it lists every permission of the database.
func (s *Service) QueryTargetAccess(serverID, dbName, objectName string) (TargetAccessView, error) {
	if err := s.requireUnlocked(); err != nil {
		return TargetAccessView{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	srv, err := st.GetServer(ctx, serverID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TargetAccessView{}, fmt.Errorf("server %q not found", serverID)
		}
		return TargetAccessView{}, err
	}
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

	isPG := srv.Engine == storage.EnginePostgres
	isMySQL := srv.Engine == storage.EngineMySQL || srv.Engine == storage.EngineMariaDB
	dbNameByID := make(map[string]string, len(dbs))
	targetDBID := ""
	for _, db := range dbs {
		dbNameByID[db.ID] = db.Name
		if strings.EqualFold(db.Name, dbName) {
			targetDBID = db.ID
		}
	}
	prinByID := make(map[string]storage.PrincipalRecord, len(principals))
	// PostgreSQL roles are cluster-wide but stored once per scanned database plus once at server
	// level, and memberships only link the server-level copies: every copy folds into that one.
	pgServerRole := make(map[string]string)
	// SQL Server logins by SID, to list the login behind each database user accurately (N1).
	loginBySID := make(map[string]storage.PrincipalRecord)
	for _, p := range principals {
		prinByID[p.ID] = p
		if p.DatabaseID != "" {
			continue
		}
		if isPG {
			pgServerRole[strings.TrimSpace(p.Name)] = p.ID
		} else if !isRolePrincipal(p) {
			if sid, ok := principalSID(p); ok && sid != "" {
				loginBySID[strings.ToLower(sid)] = p
			}
		}
	}
	canon := func(id string) string {
		if isPG {
			if sid, ok := pgServerRole[strings.TrimSpace(prinByID[id].Name)]; ok {
				return sid
			}
		}
		return id
	}

	membershipsByRole := make(map[string][]storage.MembershipRecord)
	for _, m := range memberships {
		membershipsByRole[m.RolePrincipalID] = append(membershipsByRole[m.RolePrincipalID], m)
	}

	tgt := accessTarget{db: dbName, object: strings.TrimSpace(objectName)}
	if tgt.object != "" {
		tgt.kind = "object"
		tgt.schema, _ = splitQualifiedName(tgt.object)
		if targetDBID != "" {
			// shortcut: the kind comes from the name alone, so a PostgreSQL table that shares its
			// qualified name with a function is treated as a routine; take the kind from the caller if that shows up.
			routines, err := st.ListRoutinesMetadata(ctx, targetDBID)
			if err != nil {
				return TargetAccessView{}, err
			}
			for _, rt := range routines {
				if objectNameMatches(storage.QualifiedObjectName(rt.SchemaName, rt.Name), tgt.object) {
					tgt.kind = "routine"
					break
				}
			}
		}
	}

	view := TargetAccessView{
		ServerID:   serverID,
		DBName:     dbName,
		ObjectName: objectName,
		ObjectKind: tgt.kind,
		Entries:    make([]TargetAccessEntry, 0),
	}

	seen := make(map[string]struct{})
	// list adds p and, on SQL Server, the login that owns p when p is a database user.
	list := func(p storage.PrincipalRecord, perm storage.PermissionRecord, viaRole, scope string) {
		add := func(p storage.PrincipalRecord, linked bool) {
			key := p.ID + "|" + perm.ID + "|" + viaRole
			if _, exists := seen[key]; exists {
				return
			}
			seen[key] = struct{}{}
			view.Entries = append(view.Entries, TargetAccessEntry{
				Principal:    p,
				Permission:   perm,
				ViaRole:      viaRole,
				Scope:        scope,
				LinkedByName: linked,
			})
		}
		add(p, false)
		if !isPG && p.DatabaseID != "" {
			if sid, ok := principalSID(p); ok && sid != "" {
				if login, found := loginBySID[strings.ToLower(sid)]; found && loginOwnsDBUser(login, p) {
					add(login, true)
				}
			}
		}
	}
	// grant lists the holder of perm and every transitive member of it.
	grant := func(holderID string, perm storage.PermissionRecord, scope string) {
		holder, ok := prinByID[canon(holderID)]
		if !ok {
			return
		}
		list(holder, perm, "", scope)
		visited := map[string]bool{holder.ID: true}
		queue := []string{holder.ID}
		for len(queue) > 0 {
			roleID := queue[0]
			queue = queue[1:]
			for _, m := range membershipsByRole[roleID] {
				memberID := canon(m.MemberPrincipalID)
				if visited[memberID] {
					continue
				}
				member, exists := prinByID[memberID]
				if !exists {
					continue
				}
				// D19: honor PostgreSQL NOINHERIT and PG 16+ per-membership inherit_option=false.
				if !membershipInherits(m, member, srv.Engine) {
					continue
				}
				visited[memberID] = true
				queue = append(queue, memberID)
				list(member, perm, holder.Name, scope)
			}
		}
	}

	// Track bypassDeny (sysadmin/db_owner/dbo/superuser), connectBlocked (DENY CONNECT SQL),
	// and MSSQL SID mappings between login and DB user.
	dbUsersWithLoginInTarget := make(map[string]bool)
	loginToTargetDBUser := make(map[string]string)
	targetDBUserToLogin := make(map[string]string)
	bypassDeny := make(map[string]bool)
	connectBlocked := make(map[string]bool)
	pgHasSchemaPermsInDB := false
	var guestDBUser *storage.PrincipalRecord
	var publicDBRoleID string
	for i := range principals {
		p := principals[i]
		if isPG && p.DatabaseID == targetDBID && strings.EqualFold(strings.TrimSpace(p.Name), "PUBLIC") {
			publicDBRoleID = p.ID
		}
		if !isPG && !isMySQL && p.DatabaseID == targetDBID && strings.EqualFold(strings.TrimSpace(p.Name), "guest") && !isRolePrincipal(p) {
			cp := p
			guestDBUser = &cp
		}
		if !isPG && !isMySQL && p.DatabaseID == targetDBID && !isRolePrincipal(p) {
			if sid, ok := principalSID(p); ok && sid != "" {
				if login, found := loginBySID[strings.ToLower(sid)]; found && loginOwnsDBUser(login, p) {
					dbUsersWithLoginInTarget[login.ID] = true
					loginToTargetDBUser[login.ID] = p.ID
					targetDBUserToLogin[p.ID] = login.ID
				}
			}
		}
		if p.IsSuperuserOrSysadmin && (p.DatabaseID == "" || p.DatabaseID == targetDBID) {
			bypassDeny[canon(p.ID)] = true
		}
		if !isPG && !isMySQL && p.DatabaseID == "" && isServerWideAdminRole(p, srv.Engine) {
			bypassDeny[p.ID] = true
		}
	}
	if !isPG && !isMySQL {
		// Propagate sysadmin/db_owner through role memberships in this DB.
		for _, p := range principals {
			if p.DatabaseID == targetDBID && strings.EqualFold(strings.TrimSpace(p.Name), "db_owner") && isRolePrincipal(p) {
				q := []string{p.ID}
				seenAdm := map[string]bool{p.ID: true}
				bypassDeny[p.ID] = true
				for len(q) > 0 {
					rID := q[0]
					q = q[1:]
					for _, m := range membershipsByRole[rID] {
						if !seenAdm[m.MemberPrincipalID] {
							seenAdm[m.MemberPrincipalID] = true
							bypassDeny[m.MemberPrincipalID] = true
							q = append(q, m.MemberPrincipalID)
						}
					}
				}
			}
			if p.DatabaseID == "" && strings.EqualFold(strings.TrimSpace(p.Name), "sysadmin") && isRolePrincipal(p) {
				q := []string{p.ID}
				seenAdm := map[string]bool{p.ID: true}
				bypassDeny[p.ID] = true
				for len(q) > 0 {
					rID := q[0]
					q = q[1:]
					for _, m := range membershipsByRole[rID] {
						if !seenAdm[m.MemberPrincipalID] {
							seenAdm[m.MemberPrincipalID] = true
							bypassDeny[m.MemberPrincipalID] = true
							q = append(q, m.MemberPrincipalID)
						}
					}
				}
			}
		}
		for _, perm := range permissions {
			if strings.ToUpper(strings.TrimSpace(perm.ScopeType)) == "SERVER" &&
				normalizePermUS(perm.PermissionName) == "CONTROL_SERVER" &&
				classifyPermissionCategory(perm.State, perm.PermissionName) != "deny" {
				bypassDeny[perm.PrincipalID] = true
			}
		}
		for loginID, dbUserID := range loginToTargetDBUser {
			if bypassDeny[loginID] || bypassDeny[dbUserID] {
				bypassDeny[loginID] = true
				bypassDeny[dbUserID] = true
			}
		}
		for _, perm := range permissions {
			if isMSSQLDenyConnectSQL(perm) && !bypassDeny[perm.PrincipalID] {
				connectBlocked[perm.PrincipalID] = true
				if dbUID := loginToTargetDBUser[perm.PrincipalID]; dbUID != "" {
					connectBlocked[dbUID] = true
				}
			}
		}
	}

	// G26.2: compute which principals have USAGE on tgt.schema in PostgreSQL.
	pgHasSchemaUsage := make(map[string]bool)
	if isPG && tgt.object != "" && tgt.schema != "" && targetDBID != "" {
		for _, perm := range permissions {
			if perm.DatabaseID == targetDBID && strings.EqualFold(strings.TrimSpace(perm.ScopeType), "SCHEMA") {
				pgHasSchemaPermsInDB = true
				if classifyPermissionCategory(perm.State, perm.PermissionName) == "deny" {
					continue
				}
				if !strings.EqualFold(strings.TrimSpace(perm.ObjectName), tgt.schema) {
					continue
				}
				pUS := normalizePermUS(perm.PermissionName)
				if pUS != "USAGE" && pUS != "ALL" && pUS != "ALL_PRIVILEGES" {
					continue
				}
				holderID := canon(perm.PrincipalID)
				if holderID == publicDBRoleID || strings.EqualFold(strings.TrimSpace(prinByID[holderID].Name), "PUBLIC") {
					pgHasSchemaUsage["__PUBLIC__"] = true
					continue
				}
				pgHasSchemaUsage[holderID] = true
				q := []string{holderID}
				seenU := map[string]bool{holderID: true}
				for len(q) > 0 {
					rID := q[0]
					q = q[1:]
					for _, m := range membershipsByRole[rID] {
						memID := canon(m.MemberPrincipalID)
						if seenU[memID] {
							continue
						}
						memPrin, ok := prinByID[memID]
						if !ok || !membershipInherits(m, memPrin, srv.Engine) {
							continue
						}
						seenU[memID] = true
						pgHasSchemaUsage[memID] = true
						q = append(q, memID)
					}
				}
			}
		}
	}

	// G25.3: determine whether MSSQL guest CONNECT is enabled in targetDBID.
	guestConnectEnabled := false
	if guestDBUser != nil {
		hasG, hasD := false, false
		for _, perm := range permissions {
			if perm.PrincipalID == guestDBUser.ID && perm.DatabaseID == targetDBID &&
				strings.ToUpper(strings.TrimSpace(perm.ScopeType)) == "DATABASE" &&
				normalizePermUS(perm.PermissionName) == "CONNECT" {
				if classifyPermissionCategory(perm.State, perm.PermissionName) == "deny" {
					hasD = true
				} else {
					hasG = true
				}
			}
		}
		guestConnectEnabled = hasG && !hasD
	}

	for _, perm := range permissions {
		if scope := permissionScopeForTarget(perm, dbNameByID[perm.DatabaseID], tgt); scope != "" {
			grant(perm.PrincipalID, perm, scope)
		}
	}

	if tgt.object != "" {
		implicitPerm := func(id, name string, deny bool) storage.PermissionRecord {
			state := "GRANT"
			if deny {
				state = "DENY"
			}
			return storage.PermissionRecord{ID: "implicit:" + id, ServerID: serverID, ScopeType: "IMPLICIT", PermissionName: name, State: state}
		}
		for _, p := range principals {
			if p.DatabaseID != "" && p.DatabaseID != targetDBID {
				continue
			}
			low := strings.ToLower(p.Name)
			// pg_ is reserved for PostgreSQL's own roles; on SQL Server sysadmin is the only
			// server-level fixed role here and the db_ ones only exist inside a database.
			// MySQL and MariaDB have no built-in fixed data roles.
			isFixedRole := !isMySQL && isRolePrincipal(p) && strings.HasPrefix(low, "pg_") == isPG &&
				(isPG || (low == "sysadmin") == (p.DatabaseID == ""))
			if g, ok := implicitRoleGrants[low]; ok && isFixedRole && (g.routines || tgt.kind != "routine") {
				grant(p.ID, implicitPerm(low, g.perm, g.deny), "implicit_role")
			}
			if !p.IsSuperuserOrSysadmin {
				continue
			}
			if isPG || isMySQL {
				// The superuser/SUPER attribute is not inherited by members, so no expansion.
				list(prinByID[canon(p.ID)], implicitPerm("superuser", "ALL", false), "", "superuser")
			} else if !isRolePrincipal(p) {
				// The scanner flags sysadmin logins and the dbo user; both act through a fixed role.
				role := "db_owner"
				if p.DatabaseID == "" {
					role = "sysadmin"
				}
				list(p, implicitPerm(role, implicitRoleGrants[role].perm, false), role, "implicit_role")
			}
		}
	}

	// G25.3: when MSSQL guest has CONNECT in targetDBID, propagate guest's GRANTs on tgt to logins
	// that do not have their own DB user in targetDBID.
	if guestConnectEnabled && guestDBUser != nil && tgt.object != "" {
		var guestGrants []TargetAccessEntry
		for _, e := range view.Entries {
			if e.Principal.ID == guestDBUser.ID && !strings.Contains(strings.ToUpper(e.Permission.State), "DENY") {
				guestGrants = append(guestGrants, e)
			}
		}
		if len(guestGrants) > 0 {
			for _, p := range principals {
				if p.DatabaseID != "" || isRolePrincipal(p) || p.IsDisabled || isSystemPrincipalName(p.Name) ||
					dbUsersWithLoginInTarget[p.ID] || connectBlocked[p.ID] {
					continue
				}
				for _, ge := range guestGrants {
					list(p, ge.Permission, "guest", ge.Scope)
				}
			}
		}
	}

	// G25.1 / G25.2 / G26.2 / G27: filter GRANT entries suppressed by DENY, DENY CONNECT SQL,
	// or missing PostgreSQL schema USAGE (always retaining DENY entries themselves).
	if tgt.object != "" {
		splitVerbs := func(raw string) []string {
			parts := strings.Split(raw, ",")
			out := make([]string, 0, len(parts))
			for _, part := range parts {
				v := strings.TrimSpace(part)
				if v != "" {
					out = append(out, v)
				}
			}
			return out
		}
		denyCoversVerb := func(denyUS, grantUS string) bool {
			if denyUS == "CONTROL" || denyUS == "ALL" || denyUS == "ALL_PRIVILEGES" {
				return grantUS != "CONNECT"
			}
			if grantUS == "SELECT_ALL_USER_SECURABLES" {
				grantUS = "SELECT"
			}
			return denyUS == grantUS
		}

		// Collect non-COLUMN target DENYs per principal ID (sharing across SID-linked login/DB user).
		wholeTargetDeniesByPrin := make(map[string][]string)
		colDeniesByPrin := make(map[string]map[string][]string)
		addWholeDeny := func(pid, verbUS string) {
			wholeTargetDeniesByPrin[pid] = append(wholeTargetDeniesByPrin[pid], verbUS)
			if lID := targetDBUserToLogin[pid]; lID != "" {
				wholeTargetDeniesByPrin[lID] = append(wholeTargetDeniesByPrin[lID], verbUS)
			}
			if uID := loginToTargetDBUser[pid]; uID != "" {
				wholeTargetDeniesByPrin[uID] = append(wholeTargetDeniesByPrin[uID], verbUS)
			}
		}
		addColDeny := func(pid, objLower, verbUS string) {
			if colDeniesByPrin[pid] == nil {
				colDeniesByPrin[pid] = make(map[string][]string)
			}
			colDeniesByPrin[pid][objLower] = append(colDeniesByPrin[pid][objLower], verbUS)
		}
		for _, e := range view.Entries {
			if !strings.Contains(strings.ToUpper(e.Permission.State), "DENY") {
				continue
			}
			if strings.ToUpper(strings.TrimSpace(e.Permission.ScopeType)) == "COLUMN" {
				objLow := strings.ToLower(strings.TrimSpace(e.Permission.ObjectName))
				for _, v := range splitVerbs(e.Permission.PermissionName) {
					addColDeny(e.Principal.ID, objLow, normalizePermUS(v))
				}
				continue
			}
			for _, v := range splitVerbs(e.Permission.PermissionName) {
				addWholeDeny(e.Principal.ID, normalizePermUS(v))
			}
		}

		filtered := make([]TargetAccessEntry, 0, len(view.Entries))
		for _, e := range view.Entries {
			if strings.Contains(strings.ToUpper(e.Permission.State), "DENY") {
				filtered = append(filtered, e)
				continue
			}
			pid := e.Principal.ID
			if connectBlocked[pid] {
				continue
			}
			if isPG && pgHasSchemaPermsInDB && strings.ToUpper(strings.TrimSpace(e.Permission.ScopeType)) != "SCHEMA" {
				lowName := strings.ToLower(strings.TrimSpace(e.Principal.Name))
				if !bypassDeny[canon(pid)] &&
					lowName != "pg_read_all_data" && lowName != "pg_write_all_data" &&
					!strings.EqualFold(e.ViaRole, "pg_read_all_data") && !strings.EqualFold(e.ViaRole, "pg_write_all_data") &&
					!pgHasSchemaUsage["__PUBLIC__"] && !pgHasSchemaUsage[canon(pid)] {
					continue
				}
			}
			if bypassDeny[pid] || bypassDeny[canon(pid)] {
				filtered = append(filtered, e)
				continue
			}
			verbs := splitVerbs(e.Permission.PermissionName)
			if len(verbs) == 0 {
				filtered = append(filtered, e)
				continue
			}
			isColPerm := strings.ToUpper(strings.TrimSpace(e.Permission.ScopeType)) == "COLUMN"
			colObjLow := strings.ToLower(strings.TrimSpace(e.Permission.ObjectName))
			var kept []string
			for _, v := range verbs {
				vUS := normalizePermUS(v)
				denied := false
				for _, dUS := range wholeTargetDeniesByPrin[pid] {
					if denyCoversVerb(dUS, vUS) {
						denied = true
						break
					}
				}
				if !denied && isColPerm {
					for _, dUS := range colDeniesByPrin[pid][colObjLow] {
						if denyCoversVerb(dUS, vUS) {
							denied = true
							break
						}
					}
				}
				if !denied {
					kept = append(kept, v)
				}
			}
			if len(kept) == 0 {
				continue
			}
			if len(kept) < len(verbs) {
				e.Permission.PermissionName = strings.Join(kept, ", ")
			}
			filtered = append(filtered, e)
		}
		view.Entries = filtered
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

// permissionScopeForTarget says how a stored permission reaches the target: "object", "schema",
// "database" or "server", or "" when it does not. Wide grants only count when the permission
// itself opens objects of the target's kind, so CONNECT and the like never do.
func permissionScopeForTarget(perm storage.PermissionRecord, permDBName string, tgt accessTarget) string {
	scope := strings.ToUpper(strings.TrimSpace(perm.ScopeType))
	if scope == "SERVER" {
		if tgt.object == "" || strings.EqualFold(strings.TrimSpace(perm.PermissionName), "CONTROL SERVER") || permissionOpensKind(perm.PermissionName, tgt.kind) {
			return "server"
		}
		return ""
	}
	if tgt.db != "" {
		if permDBName != "" && !strings.EqualFold(permDBName, tgt.db) {
			return ""
		}
		if permDBName == "" && scope == "DATABASE" && !strings.EqualFold(perm.ObjectName, tgt.db) {
			return ""
		}
	}
	switch scope {
	case "DATABASE":
		if tgt.object == "" || permissionOpensKind(perm.PermissionName, tgt.kind) {
			return "database"
		}
		return ""
	case "SCHEMA":
		if tgt.object == "" || (strings.EqualFold(strings.TrimSpace(perm.ObjectName), tgt.schema) && permissionOpensKind(perm.PermissionName, tgt.kind)) {
			return "schema"
		}
		return ""
	}
	if tgt.object == "" {
		return "object"
	}
	// Other classes (TYPE, DATABASE_PRINCIPAL, ENDPOINT...) name things that are not catalog objects.
	switch scope {
	case "OBJECT_OR_COLUMN":
	case "COLUMN":
		if tgt.kind != "object" {
			return ""
		}
		// Column permissions store "schema.table.column" (MSSQL/PG) or "table.column" (MySQL).
		colObj := strings.TrimSpace(perm.ObjectName)
		if dot := strings.LastIndex(colObj, "."); dot > 0 {
			colObj = colObj[:dot]
		}
		if !objectNameMatches(colObj, tgt.object) {
			return ""
		}
		return "object"
	case "ROUTINE":
		if tgt.kind != "routine" {
			return ""
		}
	case "TABLE", "VIEW", "MATERIALIZED_VIEW", "FOREIGN_TABLE", "PARTITIONED_TABLE":
		if tgt.kind != "object" {
			return ""
		}
	default:
		return ""
	}
	if !objectNameMatches(perm.ObjectName, tgt.object) {
		return ""
	}
	return "object"
}

// permissionOpensKind reports whether a schema- or database-wide permission reaches objects of kind.
func permissionOpensKind(permName, kind string) bool {
	switch strings.ToUpper(strings.TrimSpace(permName)) {
	case "CONTROL", "ALTER", "VIEW DEFINITION", "ALL", "ALL PRIVILEGES", "SUPER":
		return true
	case "SELECT", "SELECT ALL USER SECURABLES", "INSERT", "UPDATE", "DELETE":
		return kind == "object"
	case "EXECUTE":
		return kind == "routine"
	}
	return false
}

// objectNameMatches compares two object names, letting a bare name match a schema-qualified one.
func objectNameMatches(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	if idx := strings.LastIndexByte(a, '.'); idx >= 0 && strings.EqualFold(a[idx+1:], b) {
		return true
	}
	if idx := strings.LastIndexByte(b, '.'); idx >= 0 && strings.EqualFold(a, b[idx+1:]) {
		return true
	}
	return false
}

func containsCI(haystack, needleLower string) bool {
	if haystack == "" || needleLower == "" {
		return false
	}
	return strings.Contains(strings.ToLower(haystack), needleLower)
}
