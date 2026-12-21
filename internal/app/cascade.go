package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

const (
	defaultCascadeMaxDepth = 4
	minCascadeMaxDepth     = 1
	maxCascadeMaxDepth     = 6
	defaultCascadeMaxNodes = 120
	minCascadeMaxNodes     = 10
	maxCascadeMaxNodes     = 300
)

// CascadeRequest configures a multi-hop execution cascade query starting from a table/view or routine.
type CascadeRequest struct {
	RootKind   string `json:"root_kind"`   // "object" | "routine"
	RootID     string `json:"root_id"`
	Direction  string `json:"direction"`   // "downstream" | "upstream" | "both"
	MaxDepth   int    `json:"max_depth"`   // default 4, clamped 1..6
	WritesOnly bool   `json:"writes_only"` // true = pure domino/side-effect chain (triggers, calls, writes)
	MaxNodes   int    `json:"max_nodes"`   // default 120, clamped 10..300
}

// CascadeNode represents an object (table/view), routine (SP/function/trigger), or external target in the cascade graph.
type CascadeNode struct {
	ID            string                      `json:"id"`
	Kind          string                      `json:"kind"` // "object" | "routine" | "external"
	EntityID      string                      `json:"entity_id"`
	DatabaseID    string                      `json:"database_id"`
	DatabaseName  string                      `json:"database_name"`
	SchemaName    string                      `json:"schema_name"`
	Name          string                      `json:"name"`
	SubType       string                      `json:"sub_type"`
	Depth         int                         `json:"depth"`     // 0 root, +1..+N downstream, -1..-N upstream
	Direction     string                      `json:"direction"` // "root" | "downstream" | "upstream"
	CrossDB       bool                        `json:"cross_db"`
	HasDynamicSQL bool                        `json:"has_dynamic_sql,omitempty"`
	IsEncrypted   bool                        `json:"is_encrypted,omitempty"`
	TriggerEvent  string                      `json:"trigger_event,omitempty"`
	Activity      *storage.ActivityStatRecord `json:"activity,omitempty"`
	Applications  []ApplicationRef            `json:"applications,omitempty"`
}

// CascadeImpactedApp summarizes a tracked business application affected by one or more nodes in the cascade.
type CascadeImpactedApp struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Environment  string   `json:"environment,omitempty"`
	Criticality  string   `json:"criticality"`
	MatchScope   string   `json:"match_scope"` // "direct" | "database" | "server"
	MatchedNodes []string `json:"matched_nodes"`
}

// CascadeEdge represents a directed execution/data-flow hop in the cascade graph.
type CascadeEdge struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	EdgeKind string `json:"edge_kind"` // "triggers" | "calls" | "writes" | "reads"
	Label    string `json:"label"`
	CrossDB  bool   `json:"cross_db"`
	IsCycle  bool   `json:"is_cycle,omitempty"`
}

// CascadeSummary summarizes the scope, impact counts, and static-analysis caveats of a cascade result.
type CascadeSummary struct {
	TotalNodes      int  `json:"total_nodes"`
	TotalEdges      int  `json:"total_edges"`
	MaxDepthReached int  `json:"max_depth_reached"`
	TablesAffected  int  `json:"tables_affected"`
	TriggersHit     int  `json:"triggers_hit"`
	RoutinesHit     int  `json:"routines_hit"`
	CrossDBHops     int  `json:"cross_db_hops"`
	CyclesDetected  int  `json:"cycles_detected"`
	DynamicSQLCount   int  `json:"dynamic_sql_count"`
	EncryptedCount    int  `json:"encrypted_count"`
	ImpactedAppsCount int  `json:"impacted_apps_count"`
	Truncated         bool `json:"truncated"`
}

// CascadeResult is the complete multi-hop cascade graph returned to the UI.
type CascadeResult struct {
	RootID          string               `json:"root_id"`
	RootKind        string               `json:"root_kind"`
	ServerID        string               `json:"server_id"`
	ServerName      string               `json:"server_name"`
	Engine          string               `json:"engine"`
	Direction       string               `json:"direction"`
	MaxDepth        int                  `json:"max_depth"`
	WritesOnly      bool                 `json:"writes_only"`
	Nodes           []CascadeNode        `json:"nodes"`
	Edges           []CascadeEdge        `json:"edges"`
	ImpactedApps    []CascadeImpactedApp `json:"impacted_apps,omitempty"`
	Summary         CascadeSummary       `json:"summary"`
	TruncatedReason string               `json:"truncated_reason,omitempty"`
}

// GetExecutionCascade traces multi-hop Table <-> Trigger <-> SP/Function <-> Table chains
// locally from the encrypted catalog across one or more databases on the same server.
func (s *Service) GetExecutionCascade(req CascadeRequest) (CascadeResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return CascadeResult{}, err
	}
	rootKind := strings.ToLower(strings.TrimSpace(req.RootKind))
	rootID := strings.TrimSpace(req.RootID)
	if rootKind != "object" && rootKind != "routine" {
		return CascadeResult{}, fmt.Errorf("invalid root_kind %q (expected object or routine)", req.RootKind)
	}
	if rootID == "" {
		return CascadeResult{}, errors.New("root_id is required")
	}

	direction := strings.ToLower(strings.TrimSpace(req.Direction))
	if direction == "" {
		direction = "downstream"
	}
	if direction != "downstream" && direction != "upstream" && direction != "both" {
		return CascadeResult{}, fmt.Errorf("invalid direction %q (expected downstream, upstream, or both)", req.Direction)
	}

	maxDepth := req.MaxDepth
	if maxDepth == 0 {
		maxDepth = defaultCascadeMaxDepth
	}
	if maxDepth < minCascadeMaxDepth {
		maxDepth = minCascadeMaxDepth
	} else if maxDepth > maxCascadeMaxDepth {
		maxDepth = maxCascadeMaxDepth
	}

	maxNodes := req.MaxNodes
	if maxNodes == 0 {
		maxNodes = defaultCascadeMaxNodes
	}
	if maxNodes < minCascadeMaxNodes {
		maxNodes = minCascadeMaxNodes
	} else if maxNodes > maxCascadeMaxNodes {
		maxNodes = maxCascadeMaxNodes
	}

	ctx := s.baseContext()
	st := s.activeStore()

	var rootDBID string
	var rootObj storage.DBObjectRecord
	var rootRt storage.RoutineRecord
	if rootKind == "object" {
		obj, err := st.GetDBObjectByID(ctx, rootID)
		if err != nil {
			return CascadeResult{}, err
		}
		rootObj = obj
		rootDBID = obj.DatabaseID
	} else {
		rt, err := st.GetRoutineByID(ctx, rootID)
		if err != nil {
			return CascadeResult{}, err
		}
		rootRt = rt
		rootDBID = rt.DatabaseID
	}

	rootDB, err := st.GetDatabase(ctx, rootDBID)
	if err != nil {
		return CascadeResult{}, err
	}
	srv, err := st.GetServer(ctx, rootDB.ServerID)
	if err != nil {
		return CascadeResult{}, err
	}

	builder, err := newCascadeBuilder(ctx, st, srv, rootDB.ID, maxDepth, maxNodes, req.WritesOnly)
	if err != nil {
		return CascadeResult{}, err
	}
	if _, err := builder.loadDB(rootDB.ID); err != nil {
		return CascadeResult{}, err
	}

	var rootNodeID string
	if rootKind == "object" {
		rootNodeID = builder.addObjectNode(rootDB, rootObj, 0, "root")
	} else {
		rootNodeID = builder.addRoutineNode(rootDB, rootRt, 0, "root")
	}

	if direction == "downstream" || direction == "both" {
		if err := builder.traverseDownstream(rootNodeID); err != nil {
			return CascadeResult{}, err
		}
	}
	if direction == "upstream" || direction == "both" {
		if err := builder.traverseUpstream(rootNodeID); err != nil {
			return CascadeResult{}, err
		}
	}

	return builder.finalize(rootID, rootKind, direction), nil
}

type cascadeDBCache struct {
	db                        storage.DatabaseRecord
	objects                   []storage.DBObjectRecord
	objByID                   map[string]storage.DBObjectRecord
	routines                  []storage.RoutineRecord
	rtByID                    map[string]storage.RoutineRecord
	catalogFuncs              []storage.RoutineRecord
	triggersByObj             map[string][]storage.RoutineRecord
	unlinkedEncryptedTriggers []string
	analysisByRtID            map[string]analyzer.RoutineAnalysis
	refs                      []storage.CodeReferenceRecord
}

type cascadeBuilder struct {
	ctx        context.Context
	st         *storage.Store
	srv        storage.ServerRecord
	rootDBID   string
	maxDepth   int
	maxNodes   int
	writesOnly bool

	dbs                 []storage.DatabaseRecord
	dbByID              map[string]storage.DatabaseRecord
	dbByLowerName       map[string]storage.DatabaseRecord
	knownDBLowerSet     map[string]bool
	loadedDBs           map[string]*cascadeDBCache
	refsByDB            map[string][]storage.CodeReferenceRecord
	routineStat         map[string]*storage.ActivityStatRecord
	allRefsLoaded       bool
	crossRefSources     map[string]map[string]bool // lower(targetDB) -> set of sourceDBID

	nodes                map[string]CascadeNode
	edges                map[string]CascadeEdge
	unlinkedEncryptedIDs map[string]bool
	truncated            bool
	truncatedReason      string
	cyclesDetected       int
}

func newCascadeBuilder(ctx context.Context, st *storage.Store, srv storage.ServerRecord, rootDBID string, maxDepth, maxNodes int, writesOnly bool) (*cascadeBuilder, error) {
	dbs, err := st.ListDatabases(ctx, srv.ID)
	if err != nil {
		return nil, err
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(dbs))
	dbByLower := make(map[string]storage.DatabaseRecord, len(dbs))
	knownDBLower := make(map[string]bool, len(dbs))
	for _, d := range dbs {
		dbByID[d.ID] = d
		low := strings.ToLower(strings.TrimSpace(d.Name))
		dbByLower[low] = d
		if low != "" {
			knownDBLower[low] = true
		}
	}

	stats, err := st.ListActivityStats(ctx, srv.ID)
	if err != nil {
		return nil, err
	}
	rtStat := make(map[string]*storage.ActivityStatRecord)
	for i := range stats {
		a := &stats[i]
		if a.Kind != "job" {
			rtStat[strings.ToLower(a.DatabaseName+"|"+a.SchemaName+"|"+a.Name)] = a
		}
	}

	return &cascadeBuilder{
		ctx:             ctx,
		st:              st,
		srv:             srv,
		rootDBID:        rootDBID,
		maxDepth:        maxDepth,
		maxNodes:        maxNodes,
		writesOnly:      writesOnly,
		dbs:                  dbs,
		dbByID:               dbByID,
		dbByLowerName:        dbByLower,
		knownDBLowerSet:      knownDBLower,
		loadedDBs:            make(map[string]*cascadeDBCache),
		refsByDB:             make(map[string][]storage.CodeReferenceRecord),
		routineStat:          rtStat,
		crossRefSources:      make(map[string]map[string]bool),
		nodes:                make(map[string]CascadeNode),
		edges:                make(map[string]CascadeEdge),
		unlinkedEncryptedIDs: make(map[string]bool),
	}, nil
}

func (b *cascadeBuilder) ensureCrossRefIndex() error {
	if b.allRefsLoaded || b.srv.Engine == storage.EnginePostgres {
		b.allRefsLoaded = true
		return nil
	}
	for _, d := range b.dbs {
		refs, err := b.getRefs(d.ID)
		if err != nil {
			return err
		}
		for _, r := range refs {
			if r.TargetServerRaw != "" || r.TargetDBRaw == "" {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(r.TargetDBRaw))
			if strings.EqualFold(key, d.Name) {
				continue
			}
			if b.crossRefSources[key] == nil {
				b.crossRefSources[key] = make(map[string]bool)
			}
			b.crossRefSources[key][d.ID] = true
		}
	}
	b.allRefsLoaded = true
	return nil
}

func (b *cascadeBuilder) getRefs(dbID string) ([]storage.CodeReferenceRecord, error) {
	if v, ok := b.refsByDB[dbID]; ok {
		return v, nil
	}
	refs, err := b.st.ListCodeReferences(b.ctx, dbID)
	if err != nil {
		return nil, err
	}
	b.refsByDB[dbID] = refs
	return refs, nil
}

func (b *cascadeBuilder) loadDB(dbID string) (*cascadeDBCache, error) {
	if c, ok := b.loadedDBs[dbID]; ok {
		return c, nil
	}
	db, ok := b.dbByID[dbID]
	if !ok {
		return nil, fmt.Errorf("database %s not found on server %s", dbID, b.srv.ID)
	}
	objs, err := b.st.ListDBObjects(b.ctx, dbID)
	if err != nil {
		return nil, err
	}
	rts, err := b.st.ListRoutines(b.ctx, dbID)
	if err != nil {
		return nil, err
	}
	refs, err := b.getRefs(dbID)
	if err != nil {
		return nil, err
	}

	objByID := make(map[string]storage.DBObjectRecord, len(objs))
	for _, o := range objs {
		objByID[o.ID] = o
	}
	rtByID := make(map[string]storage.RoutineRecord, len(rts))
	var catalogFuncs []storage.RoutineRecord
	triggersByObj := make(map[string][]storage.RoutineRecord)
	var unlinkedEncTriggers []string
	for _, rt := range rts {
		rtByID[rt.ID] = rt
		if strings.Contains(strings.ToUpper(rt.RoutineType), "FUNCTION") {
			catalogFuncs = append(catalogFuncs, rt)
		}
		if analyzer.IsTriggerRoutine(rt) {
			meta := analyzer.ParseTriggerMetadata(b.srv.Engine, rt)
			if meta.TargetTable != "" {
				if owner, ok := matchObjectRecord(objs, meta.TargetSchema, meta.TargetTable); ok {
					triggersByObj[owner.ID] = append(triggersByObj[owner.ID], rt)
				}
			} else if rt.IsEncrypted {
				unlinkedEncTriggers = append(unlinkedEncTriggers, rt.ID)
			}
		}
	}

	c := &cascadeDBCache{
		db:                        db,
		objects:                   objs,
		objByID:                   objByID,
		routines:                  rts,
		rtByID:                    rtByID,
		catalogFuncs:              catalogFuncs,
		triggersByObj:             triggersByObj,
		unlinkedEncryptedTriggers: unlinkedEncTriggers,
		analysisByRtID:            make(map[string]analyzer.RoutineAnalysis),
		refs:                      refs,
	}
	b.loadedDBs[dbID] = c
	return c, nil
}

func (b *cascadeBuilder) analyzeRoutine(c *cascadeDBCache, rt storage.RoutineRecord) analyzer.RoutineAnalysis {
	if an, ok := c.analysisByRtID[rt.ID]; ok {
		return an
	}
	an := analyzer.AnalyzeRoutineExecution(b.srv.Engine, rt, c.catalogFuncs)
	c.analysisByRtID[rt.ID] = an
	return an
}

func objectNodeID(id string) string  { return "obj:" + id }
func routineNodeID(id string) string { return "rt:" + id }

func (b *cascadeBuilder) addObjectNode(db storage.DatabaseRecord, obj storage.DBObjectRecord, depth int, dir string) string {
	nid := objectNodeID(obj.ID)
	if _, exists := b.nodes[nid]; exists {
		return nid
	}
	if len(b.nodes) >= b.maxNodes {
		b.truncated = true
		b.truncatedReason = fmt.Sprintf("max_nodes (%d) reached", b.maxNodes)
		return ""
	}
	b.nodes[nid] = CascadeNode{
		ID:           nid,
		Kind:         "object",
		EntityID:     obj.ID,
		DatabaseID:   db.ID,
		DatabaseName: db.Name,
		SchemaName:   obj.SchemaName,
		Name:         obj.Name,
		SubType:      obj.ObjectType,
		Depth:        depth,
		Direction:    dir,
		CrossDB:      db.ID != b.rootDBID,
	}
	return nid
}

func (b *cascadeBuilder) addRoutineNode(db storage.DatabaseRecord, rt storage.RoutineRecord, depth int, dir string) string {
	nid := routineNodeID(rt.ID)
	if _, exists := b.nodes[nid]; exists {
		return nid
	}
	if len(b.nodes) >= b.maxNodes {
		b.truncated = true
		b.truncatedReason = fmt.Sprintf("max_nodes (%d) reached", b.maxNodes)
		return ""
	}
	c, _ := b.loadDB(db.ID)
	var an analyzer.RoutineAnalysis
	if c != nil {
		an = b.analyzeRoutine(c, rt)
	}
	b.nodes[nid] = CascadeNode{
		ID:            nid,
		Kind:          "routine",
		EntityID:      rt.ID,
		DatabaseID:    db.ID,
		DatabaseName:  db.Name,
		SchemaName:    rt.SchemaName,
		Name:          rt.Name,
		SubType:       strings.ToUpper(strings.TrimSpace(rt.RoutineType)),
		Depth:         depth,
		Direction:     dir,
		CrossDB:       db.ID != b.rootDBID,
		HasDynamicSQL: an.HasDynamicSQL,
		IsEncrypted:   rt.IsEncrypted,
		TriggerEvent:  an.Trigger.EventLabel,
		Activity:      b.routineStat[strings.ToLower(db.Name+"|"+rt.SchemaName+"|"+rt.Name)],
	}
	return nid
}

func (b *cascadeBuilder) addEdge(srcID, dstID, edgeKind, label string, crossDB, isCycle bool) {
	if srcID == "" || dstID == "" || srcID == dstID {
		return
	}
	eid := srcID + "|" + edgeKind + "|" + dstID
	if prev, ok := b.edges[eid]; ok {
		if isCycle && !prev.IsCycle {
			prev.IsCycle = true
			b.edges[eid] = prev
		}
		return
	}
	if isCycle {
		b.cyclesDetected++
	}
	b.edges[eid] = CascadeEdge{
		ID:       eid,
		Source:   srcID,
		Target:   dstID,
		EdgeKind: edgeKind,
		Label:    label,
		CrossDB:  crossDB,
		IsCycle:  isCycle,
	}
}

// hasDirectedPath reports whether targetID is reachable from startID over existing non-cycle edges.
// Cascade graphs are capped at <=150 nodes, so BFS is instantaneous and prevents DAG diamond
// convergences (two branches touching the same table or function) from being flagged as cycles.
func (b *cascadeBuilder) hasDirectedPath(startID, targetID string) bool {
	if startID == "" || targetID == "" {
		return false
	}
	if startID == targetID {
		return true
	}
	seen := map[string]bool{startID: true}
	q := []string{startID}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		for _, e := range b.edges {
			if e.IsCycle || e.Source != cur {
				continue
			}
			if e.Target == targetID {
				return true
			}
			if !seen[e.Target] {
				seen[e.Target] = true
				q = append(q, e.Target)
			}
		}
	}
	return false
}

type bfsItem struct {
	nodeID string
	depth  int
}

func (b *cascadeBuilder) markDepthTruncated() {
	b.truncated = true
	if b.truncatedReason == "" {
		b.truncatedReason = fmt.Sprintf("max_depth (%d) reached", b.maxDepth)
	}
}

func (b *cascadeBuilder) traverseDownstream(rootNodeID string) error {
	visited := map[string]bool{rootNodeID: true}
	queue := []bfsItem{{nodeID: rootNodeID, depth: 0}}
	var frontier []string

	enqueueOrCycle := func(srcID, dstID, edgeKind, label string, crossDB bool, nextDepth int) {
		if dstID == "" {
			return
		}
		if visited[dstID] {
			b.addEdge(srcID, dstID, edgeKind, label, crossDB, b.hasDirectedPath(dstID, srcID))
			return
		}
		b.addEdge(srcID, dstID, edgeKind, label, crossDB, false)
		visited[dstID] = true
		if nextDepth < b.maxDepth {
			queue = append(queue, bfsItem{nodeID: dstID, depth: nextDepth})
		} else {
			frontier = append(frontier, dstID)
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= b.maxDepth {
			continue
		}
		node, ok := b.nodes[cur.nodeID]
		if !ok {
			continue
		}
		nextDepth := cur.depth + 1
		c, err := b.loadDB(node.DatabaseID)
		if err != nil {
			return err
		}

		if node.Kind == "object" {
			obj, ok := c.objByID[node.EntityID]
			if !ok {
				continue
			}
			// 1. Triggers fired by modifying this object.
			for _, trigID := range c.unlinkedEncryptedTriggers {
				b.unlinkedEncryptedIDs[trigID] = true
			}
			for _, trg := range c.triggersByObj[obj.ID] {
				an := b.analyzeRoutine(c, trg)
				dstID := b.addRoutineNode(c.db, trg, nextDepth, "downstream")
				enqueueOrCycle(cur.nodeID, dstID, "triggers", an.Trigger.EventLabel, false, nextDepth)
			}
			// 2. If not writes-only, routines reading this object (same DB + cross-DB).
			if !b.writesOnly {
				if err := b.expandObjectReaders(c, obj, cur.nodeID, nextDepth, enqueueOrCycle); err != nil {
					return err
				}
			}
			continue
		}

		if node.Kind == "routine" {
			rt, ok := c.rtByID[node.EntityID]
			if !ok {
				continue
			}
			an := b.analyzeRoutine(c, rt)

			// 1. Outgoing routine calls (EXEC / CALL / PERFORM / trigger_fn / catalog functions).
			for _, call := range an.Calls {
				targetDB := c.db
				targetCache := c
				crossDB := false
				if call.TargetDB != "" && !strings.EqualFold(call.TargetDB, c.db.Name) {
					otherDB, found := b.dbByLowerName[strings.ToLower(call.TargetDB)]
					if !found {
						continue
					}
					otherCache, err := b.loadDB(otherDB.ID)
					if err != nil {
						return err
					}
					targetDB = otherDB
					targetCache = otherCache
					crossDB = true
				}
				callee, found := matchRoutineRecord(targetCache.routines, call.TargetSchema, call.TargetName)
				if !found || callee.ID == rt.ID {
					continue
				}
				dstID := b.addRoutineNode(targetDB, callee, nextDepth, "downstream")
				enqueueOrCycle(cur.nodeID, dstID, "calls", strings.ToUpper(call.CallKind), crossDB, nextDepth)
			}

			// 2. Tables/views written by this routine (same DB, with cross-DB refs masked).
			body := rt.Definition
			if an.Trigger.IsTrigger {
				body = an.Trigger.Body
			}
			if strings.TrimSpace(body) != "" {
				_, writes := analyzer.TableAccessForDB(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet, c.objects)
				for _, wObj := range writes {
					dstID := b.addObjectNode(c.db, wObj, nextDepth, "downstream")
					enqueueOrCycle(cur.nodeID, dstID, "writes", "WRITE", false, nextDepth)
				}

				// 3. Cross-DB writes on the same server (lazy-load only referenced target DBs).
				if err := b.expandRoutineCrossDBWrites(c, body, cur.nodeID, nextDepth, enqueueOrCycle); err != nil {
					return err
				}
			}
		}
	}
	if !b.truncated && len(frontier) > 0 {
		hasPending, err := b.hasPendingDownstream(frontier, visited)
		if err != nil {
			return err
		}
		if hasPending {
			b.markDepthTruncated()
		}
	}
	return nil
}

func (b *cascadeBuilder) hasPendingDownstream(frontier []string, visited map[string]bool) (bool, error) {
	for _, nid := range frontier {
		node, ok := b.nodes[nid]
		if !ok {
			continue
		}
		c, err := b.loadDB(node.DatabaseID)
		if err != nil {
			return false, err
		}
		if node.Kind == "object" {
			obj, ok := c.objByID[node.EntityID]
			if !ok {
				continue
			}
			for _, trg := range c.triggersByObj[obj.ID] {
				if !visited[routineNodeID(trg.ID)] {
					return true, nil
				}
			}
			if !b.writesOnly {
				target := qualifiedOrUniqueTarget(obj, c.objects)
				lowName := strings.ToLower(obj.Name)
				var cands []storage.RoutineRecord
				for _, rt := range c.routines {
					if visited[routineNodeID(rt.ID)] {
						continue
					}
					body := rt.Definition
					if analyzer.IsTriggerRoutine(rt) {
						body = b.analyzeRoutine(c, rt).Trigger.Body
					}
					if strings.Contains(strings.ToLower(body), lowName) {
						cp := rt
						cp.Definition = analyzer.MaskCrossDBReferences(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet)
						cands = append(cands, cp)
					}
				}
				for _, hit := range analyzer.FindRoutinesReferencing(target, "", cands) {
					if hit.AccessKind != "WRITE" && !visited[routineNodeID(hit.RoutineID)] {
						return true, nil
					}
				}
			}
			continue
		}
		if node.Kind == "routine" {
			rt, ok := c.rtByID[node.EntityID]
			if !ok {
				continue
			}
			an := b.analyzeRoutine(c, rt)
			for _, call := range an.Calls {
				targetCache := c
				if call.TargetDB != "" && !strings.EqualFold(call.TargetDB, c.db.Name) {
					otherDB, found := b.dbByLowerName[strings.ToLower(call.TargetDB)]
					if !found {
						continue
					}
					otherCache, err := b.loadDB(otherDB.ID)
					if err != nil {
						return false, err
					}
					targetCache = otherCache
				}
				if callee, found := matchRoutineRecord(targetCache.routines, call.TargetSchema, call.TargetName); found && callee.ID != rt.ID && !visited[routineNodeID(callee.ID)] {
					return true, nil
				}
			}
			body := rt.Definition
			if an.Trigger.IsTrigger {
				body = an.Trigger.Body
			}
			if strings.TrimSpace(body) != "" {
				_, writes := analyzer.TableAccessForDB(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet, c.objects)
				for _, wObj := range writes {
					if !visited[objectNodeID(wObj.ID)] {
						return true, nil
					}
				}
				if b.srv.Engine != storage.EnginePostgres {
					refs := analyzer.ParseCodeReferencesForEngine(b.srv.Engine, "", "", "", body)
					objsByDB := make(map[string][]storage.DBObjectRecord)
					for _, ref := range refs {
						if ref.TargetServerRaw != "" || ref.TargetDBRaw == "" || strings.EqualFold(ref.TargetDBRaw, c.db.Name) {
							continue
						}
						if otherDB, ok := b.dbByLowerName[strings.ToLower(strings.TrimSpace(ref.TargetDBRaw))]; ok {
							if _, loaded := objsByDB[otherDB.ID]; !loaded {
								otherCache, err := b.loadDB(otherDB.ID)
								if err != nil {
									return false, err
								}
								objsByDB[otherDB.ID] = otherCache.objects
							}
						}
					}
					if len(objsByDB) > 0 {
						_, xWrites := analyzer.CrossDBTableAccess(b.srv.Engine, body, c.db.Name, b.dbs, objsByDB)
						for _, w := range xWrites {
							if !visited[objectNodeID(w.Object.ID)] {
								return true, nil
							}
						}
					}
				}
			}
		}
	}
	return false, nil
}

func (b *cascadeBuilder) expandObjectReaders(
	c *cascadeDBCache,
	obj storage.DBObjectRecord,
	srcNodeID string,
	nextDepth int,
	emit func(srcID, dstID, edgeKind, label string, crossDB bool, nextDepth int),
) error {
	target := qualifiedOrUniqueTarget(obj, c.objects)
	lowName := strings.ToLower(obj.Name)
	var candidates []storage.RoutineRecord
	for _, rt := range c.routines {
		body := rt.Definition
		if analyzer.IsTriggerRoutine(rt) {
			body = b.analyzeRoutine(c, rt).Trigger.Body
		}
		if strings.Contains(strings.ToLower(body), lowName) {
			cp := rt
			cp.Definition = analyzer.MaskCrossDBReferences(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet)
			candidates = append(candidates, cp)
		}
	}
	for _, hit := range analyzer.FindRoutinesReferencing(target, "", candidates) {
		if hit.AccessKind == "WRITE" {
			continue
		}
		rt, ok := c.rtByID[hit.RoutineID]
		if !ok {
			continue
		}
		dstID := b.addRoutineNode(c.db, rt, nextDepth, "downstream")
		emit(srcNodeID, dstID, "reads", "READ", false, nextDepth)
	}

	if err := b.ensureCrossRefIndex(); err != nil {
		return err
	}
	for otherDBID := range b.crossRefSources[strings.ToLower(c.db.Name)] {
		otherCache, err := b.loadDB(otherDBID)
		if err != nil {
			return err
		}
		sources := matchingCrossRefRoutineSources(otherCache.refs, c.db.Name, obj)
		if len(sources) == 0 {
			continue
		}
		var subset []storage.RoutineRecord
		for _, rt := range otherCache.routines {
			if sources[strings.ToLower(storage.QualifiedObjectName(rt.SchemaName, rt.Name))] || sources[strings.ToLower(rt.Name)] {
				subset = append(subset, rt)
			}
		}
		otherDBs := make(map[string]bool, len(b.dbs))
		for _, d := range b.dbs {
			if d.ID != c.db.ID && !strings.EqualFold(d.Name, c.db.Name) {
				otherDBs[strings.ToLower(strings.TrimSpace(d.Name))] = true
			}
		}
		for _, hit := range analyzer.FindRoutinesReferencingForDB(b.srv.Engine, c.db.Name, otherDBs, obj.Name, "", subset) {
			if hit.AccessKind == "WRITE" {
				continue
			}
			rt, ok := otherCache.rtByID[hit.RoutineID]
			if !ok {
				continue
			}
			dstID := b.addRoutineNode(otherCache.db, rt, nextDepth, "downstream")
			emit(srcNodeID, dstID, "reads", "READ", true, nextDepth)
		}
	}
	return nil
}

func (b *cascadeBuilder) expandRoutineCrossDBWrites(
	c *cascadeDBCache,
	body string,
	srcNodeID string,
	nextDepth int,
	emit func(srcID, dstID, edgeKind, label string, crossDB bool, nextDepth int),
) error {
	if b.srv.Engine == storage.EnginePostgres {
		return nil
	}
	refs := analyzer.ParseCodeReferencesForEngine(b.srv.Engine, "", "", "", body)
	if len(refs) == 0 {
		return nil
	}
	targetDBIDs := map[string]bool{}
	for _, ref := range refs {
		if ref.TargetServerRaw != "" || ref.TargetDBRaw == "" || strings.EqualFold(ref.TargetDBRaw, c.db.Name) {
			continue
		}
		if otherDB, ok := b.dbByLowerName[strings.ToLower(ref.TargetDBRaw)]; ok {
			targetDBIDs[otherDB.ID] = true
		}
	}
	if len(targetDBIDs) == 0 {
		return nil
	}
	objsByDB := make(map[string][]storage.DBObjectRecord, len(targetDBIDs))
	for dbID := range targetDBIDs {
		otherCache, err := b.loadDB(dbID)
		if err != nil {
			return err
		}
		objsByDB[dbID] = otherCache.objects
	}
	_, writes := analyzer.CrossDBTableAccess(b.srv.Engine, body, c.db.Name, b.dbs, objsByDB)
	for _, w := range writes {
		otherDB := b.dbByID[w.DatabaseID]
		dstID := b.addObjectNode(otherDB, w.Object, nextDepth, "downstream")
		emit(srcNodeID, dstID, "writes", "WRITE", true, nextDepth)
	}
	return nil
}

func (b *cascadeBuilder) traverseUpstream(rootNodeID string) error {
	visited := map[string]bool{rootNodeID: true}
	queue := []bfsItem{{nodeID: rootNodeID, depth: 0}}
	var frontier []string

	// Note: in upstream traversal, edges keep their true execution direction (upstreamSource -> currentNode).
	enqueueOrCycle := func(upID, curID, edgeKind, label string, crossDB bool, nextAbsDepth int) {
		if upID == "" {
			return
		}
		if visited[upID] {
			b.addEdge(upID, curID, edgeKind, label, crossDB, b.hasDirectedPath(curID, upID))
			return
		}
		b.addEdge(upID, curID, edgeKind, label, crossDB, false)
		visited[upID] = true
		if nextAbsDepth < b.maxDepth {
			queue = append(queue, bfsItem{nodeID: upID, depth: nextAbsDepth})
		} else {
			frontier = append(frontier, upID)
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= b.maxDepth {
			continue
		}
		node, ok := b.nodes[cur.nodeID]
		if !ok {
			continue
		}
		nextAbs := cur.depth + 1
		negDepth := -nextAbs
		c, err := b.loadDB(node.DatabaseID)
		if err != nil {
			return err
		}

		if node.Kind == "object" {
			obj, ok := c.objByID[node.EntityID]
			if !ok {
				continue
			}
			if err := b.expandObjectWritersUpstream(c, obj, cur.nodeID, negDepth, nextAbs, enqueueOrCycle); err != nil {
				return err
			}
			continue
		}

		if node.Kind == "routine" {
			rt, ok := c.rtByID[node.EntityID]
			if !ok {
				continue
			}
			an := b.analyzeRoutine(c, rt)

			// 1. If trigger, its owner table fires it.
			if an.Trigger.IsTrigger && an.Trigger.TargetTable != "" {
				if owner, found := matchObjectRecord(c.objects, an.Trigger.TargetSchema, an.Trigger.TargetTable); found {
					upID := b.addObjectNode(c.db, owner, negDepth, "upstream")
					enqueueOrCycle(upID, cur.nodeID, "triggers", an.Trigger.EventLabel, false, nextAbs)
				}
			}

			// 2. Callers in the same DB (fast substring pre-filter before full call analysis).
			lowRtName := strings.ToLower(rt.Name)
			for _, cand := range c.routines {
				if cand.ID == rt.ID || !strings.Contains(strings.ToLower(cand.Definition), lowRtName) {
					continue
				}
				candAn := b.analyzeRoutine(c, cand)
				for _, call := range candAn.Calls {
					if call.TargetDB != "" && !strings.EqualFold(call.TargetDB, c.db.Name) {
						continue
					}
					if strings.EqualFold(call.TargetName, rt.Name) &&
						(call.TargetSchema == "" || rt.SchemaName == "" || strings.EqualFold(call.TargetSchema, rt.SchemaName)) {
						upID := b.addRoutineNode(c.db, cand, negDepth, "upstream")
						enqueueOrCycle(upID, cur.nodeID, "calls", strings.ToUpper(call.CallKind), false, nextAbs)
						break
					}
				}
			}

			// 3. Cross-DB callers on the same server.
			if err := b.ensureCrossRefIndex(); err != nil {
				return err
			}
			for otherDBID := range b.crossRefSources[strings.ToLower(c.db.Name)] {
				otherCache, err := b.loadDB(otherDBID)
				if err != nil {
					return err
				}
				for _, cand := range otherCache.routines {
					if !strings.Contains(strings.ToLower(cand.Definition), lowRtName) {
						continue
					}
					candAn := b.analyzeRoutine(otherCache, cand)
					for _, call := range candAn.Calls {
						if !strings.EqualFold(call.TargetDB, c.db.Name) || !strings.EqualFold(call.TargetName, rt.Name) {
							continue
						}
						if call.TargetSchema == "" || rt.SchemaName == "" || strings.EqualFold(call.TargetSchema, rt.SchemaName) {
							upID := b.addRoutineNode(otherCache.db, cand, negDepth, "upstream")
							enqueueOrCycle(upID, cur.nodeID, "calls", strings.ToUpper(call.CallKind), true, nextAbs)
							break
						}
					}
				}
			}

			// 4. If not writes-only, tables read by this routine.
			if !b.writesOnly {
				body := rt.Definition
				if an.Trigger.IsTrigger {
					body = an.Trigger.Body
				}
				if strings.TrimSpace(body) != "" {
					reads, _ := analyzer.TableAccessForDB(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet, c.objects)
					for _, rObj := range reads {
						upID := b.addObjectNode(c.db, rObj, negDepth, "upstream")
						enqueueOrCycle(upID, cur.nodeID, "reads", "READ", false, nextAbs)
					}
				}
			}
		}
	}
	if !b.truncated && len(frontier) > 0 {
		hasPending, err := b.hasPendingUpstream(frontier, visited)
		if err != nil {
			return err
		}
		if hasPending {
			b.markDepthTruncated()
		}
	}
	return nil
}

func (b *cascadeBuilder) hasPendingUpstream(frontier []string, visited map[string]bool) (bool, error) {
	for _, nid := range frontier {
		node, ok := b.nodes[nid]
		if !ok {
			continue
		}
		c, err := b.loadDB(node.DatabaseID)
		if err != nil {
			return false, err
		}
		if node.Kind == "object" {
			obj, ok := c.objByID[node.EntityID]
			if !ok {
				continue
			}
			target := qualifiedOrUniqueTarget(obj, c.objects)
			lowName := strings.ToLower(obj.Name)
			var cands []storage.RoutineRecord
			for _, rt := range c.routines {
				if visited[routineNodeID(rt.ID)] {
					continue
				}
				body := rt.Definition
				if analyzer.IsTriggerRoutine(rt) {
					body = b.analyzeRoutine(c, rt).Trigger.Body
				}
				if strings.Contains(strings.ToLower(body), lowName) {
					cp := rt
					cp.Definition = analyzer.MaskCrossDBReferences(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet)
					cands = append(cands, cp)
				}
			}
			for _, hit := range analyzer.FindRoutinesReferencing(target, "", cands) {
				if hit.AccessKind == "WRITE" && !visited[routineNodeID(hit.RoutineID)] {
					return true, nil
				}
			}
			continue
		}
		if node.Kind == "routine" {
			rt, ok := c.rtByID[node.EntityID]
			if !ok {
				continue
			}
			an := b.analyzeRoutine(c, rt)
			if an.Trigger.IsTrigger && an.Trigger.TargetTable != "" {
				if owner, found := matchObjectRecord(c.objects, an.Trigger.TargetSchema, an.Trigger.TargetTable); found && !visited[objectNodeID(owner.ID)] {
					return true, nil
				}
			}
			lowRtName := strings.ToLower(rt.Name)
			for _, cand := range c.routines {
				if cand.ID == rt.ID || visited[routineNodeID(cand.ID)] || !strings.Contains(strings.ToLower(cand.Definition), lowRtName) {
					continue
				}
				candAn := b.analyzeRoutine(c, cand)
				for _, call := range candAn.Calls {
					if call.TargetDB != "" && !strings.EqualFold(call.TargetDB, c.db.Name) {
						continue
					}
					if strings.EqualFold(call.TargetName, rt.Name) &&
						(call.TargetSchema == "" || rt.SchemaName == "" || strings.EqualFold(call.TargetSchema, rt.SchemaName)) {
						return true, nil
					}
				}
			}
			if !b.writesOnly {
				body := rt.Definition
				if an.Trigger.IsTrigger {
					body = an.Trigger.Body
				}
				if strings.TrimSpace(body) != "" {
					reads, _ := analyzer.TableAccessForDB(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet, c.objects)
					for _, rObj := range reads {
						if !visited[objectNodeID(rObj.ID)] {
							return true, nil
						}
					}
				}
			}
		}
	}
	return false, nil
}

func (b *cascadeBuilder) expandObjectWritersUpstream(
	c *cascadeDBCache,
	obj storage.DBObjectRecord,
	curNodeID string,
	negDepth int,
	nextAbs int,
	emit func(upID, curID, edgeKind, label string, crossDB bool, nextAbsDepth int),
) error {
	target := qualifiedOrUniqueTarget(obj, c.objects)
	lowName := strings.ToLower(obj.Name)
	var candidates []storage.RoutineRecord
	for _, rt := range c.routines {
		body := rt.Definition
		if analyzer.IsTriggerRoutine(rt) {
			body = b.analyzeRoutine(c, rt).Trigger.Body
		}
		if strings.Contains(strings.ToLower(body), lowName) {
			cp := rt
			cp.Definition = analyzer.MaskCrossDBReferences(b.srv.Engine, body, c.db.Name, b.knownDBLowerSet)
			candidates = append(candidates, cp)
		}
	}
	for _, hit := range analyzer.FindRoutinesReferencing(target, "", candidates) {
		if hit.AccessKind != "WRITE" {
			continue
		}
		rt, ok := c.rtByID[hit.RoutineID]
		if !ok {
			continue
		}
		upID := b.addRoutineNode(c.db, rt, negDepth, "upstream")
		emit(upID, curNodeID, "writes", "WRITE", false, nextAbs)
	}

	if err := b.ensureCrossRefIndex(); err != nil {
		return err
	}
	for otherDBID := range b.crossRefSources[strings.ToLower(c.db.Name)] {
		otherCache, err := b.loadDB(otherDBID)
		if err != nil {
			return err
		}
		sources := matchingCrossRefRoutineSources(otherCache.refs, c.db.Name, obj)
		if len(sources) == 0 {
			continue
		}
		objsMap := map[string][]storage.DBObjectRecord{c.db.ID: {obj}}
		for _, rt := range otherCache.routines {
			if !sources[strings.ToLower(storage.QualifiedObjectName(rt.SchemaName, rt.Name))] && !sources[strings.ToLower(rt.Name)] {
				continue
			}
			body := rt.Definition
			if analyzer.IsTriggerRoutine(rt) {
				body = b.analyzeRoutine(otherCache, rt).Trigger.Body
			}
			_, writes := analyzer.CrossDBTableAccess(b.srv.Engine, body, otherCache.db.Name, []storage.DatabaseRecord{c.db}, objsMap)
			for _, w := range writes {
				if w.Object.ID == obj.ID {
					upID := b.addRoutineNode(otherCache.db, rt, negDepth, "upstream")
					emit(upID, curNodeID, "writes", "WRITE", true, nextAbs)
					break
				}
			}
		}
	}
	return nil
}

func (b *cascadeBuilder) finalize(rootID, rootKind, direction string) CascadeResult {
	nodes := make([]CascadeNode, 0, len(b.nodes))
	summary := CascadeSummary{
		CyclesDetected: b.cyclesDetected,
		Truncated:      b.truncated,
	}
	for _, n := range b.nodes {
		nodes = append(nodes, n)
		absD := n.Depth
		if absD < 0 {
			absD = -absD
		}
		if absD > summary.MaxDepthReached {
			summary.MaxDepthReached = absD
		}
		if n.Depth != 0 {
			switch n.Kind {
			case "object":
				summary.TablesAffected++
			case "routine":
				if strings.EqualFold(n.SubType, "TRIGGER") {
					summary.TriggersHit++
				} else {
					summary.RoutinesHit++
				}
			}
		}
		if n.HasDynamicSQL {
			summary.DynamicSQLCount++
		}
		if n.IsEncrypted {
			summary.EncryptedCount++
		}
	}
	for encID := range b.unlinkedEncryptedIDs {
		if _, alreadyNode := b.nodes[routineNodeID(encID)]; !alreadyNode {
			summary.EncryptedCount++
		}
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Depth != nodes[j].Depth {
			return nodes[i].Depth < nodes[j].Depth
		}
		if nodes[i].DatabaseName != nodes[j].DatabaseName {
			return nodes[i].DatabaseName < nodes[j].DatabaseName
		}
		if nodes[i].SchemaName != nodes[j].SchemaName {
			return nodes[i].SchemaName < nodes[j].SchemaName
		}
		if nodes[i].Name != nodes[j].Name {
			return nodes[i].Name < nodes[j].Name
		}
		return nodes[i].ID < nodes[j].ID
	})

	edges := make([]CascadeEdge, 0, len(b.edges))
	for _, e := range b.edges {
		edges = append(edges, e)
		if e.CrossDB {
			summary.CrossDBHops++
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		return edges[i].ID < edges[j].ID
	})

	summary.TotalNodes = len(nodes)
	summary.TotalEdges = len(edges)
	impactedApps := resolveCascadeImpactedApps(b.ctx, b.st, b.srv, nodes)
	summary.ImpactedAppsCount = len(impactedApps)

	return CascadeResult{
		RootID:          rootID,
		RootKind:        rootKind,
		ServerID:        b.srv.ID,
		ServerName:      b.srv.Name,
		Engine:          string(b.srv.Engine),
		Direction:       direction,
		MaxDepth:        b.maxDepth,
		WritesOnly:      b.writesOnly,
		Nodes:           nodes,
		Edges:           edges,
		ImpactedApps:    impactedApps,
		Summary:         summary,
		TruncatedReason: b.truncatedReason,
	}
}

func qualifiedOrUniqueTarget(obj storage.DBObjectRecord, all []storage.DBObjectRecord) string {
	sameName := 0
	for _, o := range all {
		if strings.EqualFold(o.Name, obj.Name) {
			sameName++
		}
	}
	if sameName <= 1 {
		return obj.Name
	}
	return storage.QualifiedObjectName(obj.SchemaName, obj.Name)
}

func matchingCrossRefRoutineSources(refs []storage.CodeReferenceRecord, targetDBName string, obj storage.DBObjectRecord) map[string]bool {
	out := map[string]bool{}
	for _, r := range refs {
		if r.TargetServerRaw == "" && strings.EqualFold(r.TargetDBRaw, targetDBName) && strings.EqualFold(r.TargetObjectRaw, obj.Name) &&
			(r.TargetSchemaRaw == "" || obj.SchemaName == "" || strings.EqualFold(r.TargetSchemaRaw, obj.SchemaName)) {
			out[strings.ToLower(r.SourceRoutineOrObjectName)] = true
		}
	}
	return out
}

func matchObjectRecord(objs []storage.DBObjectRecord, schema, name string) (storage.DBObjectRecord, bool) {
	if schema != "" {
		for _, o := range objs {
			if strings.EqualFold(o.SchemaName, schema) && strings.EqualFold(o.Name, name) {
				return o, true
			}
		}
	}
	var cand storage.DBObjectRecord
	count := 0
	for _, o := range objs {
		if strings.EqualFold(o.Name, name) {
			cand = o
			count++
		}
	}
	if count == 1 {
		return cand, true
	}
	return storage.DBObjectRecord{}, false
}

func matchRoutineRecord(rts []storage.RoutineRecord, schema, name string) (storage.RoutineRecord, bool) {
	if schema != "" {
		for _, r := range rts {
			if strings.EqualFold(r.SchemaName, schema) && strings.EqualFold(r.Name, name) {
				return r, true
			}
		}
	}
	var cand storage.RoutineRecord
	count := 0
	for _, r := range rts {
		if strings.EqualFold(r.Name, name) {
			cand = r
			count++
		}
	}
	if count == 1 {
		return cand, true
	}
	return storage.RoutineRecord{}, false
}
