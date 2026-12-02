package graph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

// GraphNode represents a Vue Flow node across any of the 3 zoom levels.
type GraphNode struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Label      string         `json:"label"`
	Engine     string         `json:"engine"`
	Provenance string         `json:"provenance"`
	Data       map[string]any `json:"data"`
}

// GraphEdge represents a directed Vue Flow edge carrying explicit provenance.
type GraphEdge struct {
	ID         string         `json:"id"`
	Source     string         `json:"source"`
	Target     string         `json:"target"`
	Label      string         `json:"label"`
	Provenance string         `json:"provenance"`
	Dashed     bool           `json:"dashed"`
	Data       map[string]any `json:"data"`
}

// GraphPayload is the complete node/edge graph returned to the frontend for a given level.
type GraphPayload struct {
	Level int         `json:"level"`
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// GraphFilter controls engine, provenance, and optional Level 1 overlay visibility.
type GraphFilter struct {
	Engines            []storage.EngineKind `json:"engines"`
	Provenances        []string             `json:"provenances"`
	ShowSessionBridges bool                 `json:"show_session_bridges"`
	ShowUnmappedNodes  bool                 `json:"show_unmapped_nodes"`
}

type graphAccumulator struct {
	level   int
	nodes   []GraphNode
	edges   []GraphEdge
	nodeIDs map[string]struct{}
	edgeIDs map[string]struct{}
}

func newGraphAccumulator(level int) *graphAccumulator {
	return &graphAccumulator{
		level:   level,
		nodes:   make([]GraphNode, 0),
		edges:   make([]GraphEdge, 0),
		nodeIDs: make(map[string]struct{}),
		edgeIDs: make(map[string]struct{}),
	}
}

func (g *graphAccumulator) addNode(n GraphNode) {
	if n.ID == "" {
		return
	}
	if _, exists := g.nodeIDs[n.ID]; exists {
		return
	}
	g.nodeIDs[n.ID] = struct{}{}
	if n.Data == nil {
		n.Data = map[string]any{}
	}
	g.nodes = append(g.nodes, n)
}

func (g *graphAccumulator) addEdge(e GraphEdge) {
	if e.ID == "" || e.Source == "" || e.Target == "" {
		return
	}
	if _, exists := g.edgeIDs[e.ID]; exists {
		return
	}
	g.edgeIDs[e.ID] = struct{}{}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	g.edges = append(g.edges, e)
}

func (g *graphAccumulator) payload() GraphPayload {
	return GraphPayload{
		Level: g.level,
		Nodes: g.nodes,
		Edges: g.edges,
	}
}

// BuildLevel1 builds the server topology graph including grouped databases,
// catalog external links, code cross-server references, manual links,
// optional unmapped external nodes, and optional active session bridges.
func BuildLevel1(
	servers []storage.ServerRecord,
	dbs []storage.DatabaseRecord,
	links []storage.ExternalLinkRecord,
	refs []storage.CodeReferenceRecord,
	manuals []storage.ManualLinkRecord,
	bridges []analyzer.SessionBridge,
	filter GraphFilter,
) GraphPayload {
	acc := newGraphAccumulator(1)
	engineAllowed := makeEngineFilter(filter.Engines)
	provAllowed := makeProvenanceFilter(filter.Provenances)

	sortedServers := append([]storage.ServerRecord(nil), servers...)
	sort.Slice(sortedServers, func(i, j int) bool {
		if sortedServers[i].Name != sortedServers[j].Name {
			return sortedServers[i].Name < sortedServers[j].Name
		}
		return sortedServers[i].ID < sortedServers[j].ID
	})

	dbsByServer := make(map[string][]map[string]any)
	dbServerMap := make(map[string]string, len(dbs))
	sortedDBs := append([]storage.DatabaseRecord(nil), dbs...)
	sort.Slice(sortedDBs, func(i, j int) bool {
		if sortedDBs[i].Name != sortedDBs[j].Name {
			return sortedDBs[i].Name < sortedDBs[j].Name
		}
		return sortedDBs[i].ID < sortedDBs[j].ID
	})
	for _, db := range sortedDBs {
		dbServerMap[db.ID] = db.ServerID
		dbsByServer[db.ServerID] = append(dbsByServer[db.ServerID], map[string]any{
			"id":         db.ID,
			"name":       db.Name,
			"state":      db.State,
			"accessible": db.Accessible,
			"size_mb":    db.SizeMB,
		})
	}

	includedServers := make(map[string]struct{})
	for _, srv := range sortedServers {
		if len(engineAllowed) > 0 {
			if _, ok := engineAllowed[strings.ToLower(string(srv.Engine))]; !ok {
				continue
			}
		}
		includedServers[srv.ID] = struct{}{}
		label := fallbackString(srv.Name, srv.Host, srv.ID)
		srvDBs := dbsByServer[srv.ID]
		if srvDBs == nil {
			srvDBs = make([]map[string]any, 0)
		}
		acc.addNode(GraphNode{
			ID:         srv.ID,
			Type:       "server",
			Label:      label,
			Engine:     string(srv.Engine),
			Provenance: "catalog",
			Data: map[string]any{
				"server_id":         srv.ID,
				"engine_version":    srv.EngineVersion,
				"engine_edition":    srv.EngineEdition,
				"last_audit_status": string(srv.LastAuditStatus),
				"database_count":    len(srvDBs),
				"databases":         srvDBs,
			},
		})
	}

	// Manual links supersede any unmapped external link they bind.
	sortedManuals := append([]storage.ManualLinkRecord(nil), manuals...)
	sort.Slice(sortedManuals, func(i, j int) bool { return sortedManuals[i].ID < sortedManuals[j].ID })
	boundExternalLinks := make(map[string]struct{})
	for _, m := range sortedManuals {
		if _, ok := includedServers[m.SourceServerID]; !ok {
			continue
		}
		if _, ok := includedServers[m.TargetServerID]; !ok {
			continue
		}
		if m.ExternalLinkID != "" {
			boundExternalLinks[m.ExternalLinkID] = struct{}{}
		}
		if !isProvenanceAllowed(provAllowed, "manual") {
			continue
		}
		acc.addEdge(GraphEdge{
			ID:         "edge:manual:" + m.ID,
			Source:     m.SourceServerID,
			Target:     m.TargetServerID,
			Label:      fallbackString(m.Label, "manual"),
			Provenance: "manual",
			Dashed:     false,
			Data: map[string]any{
				"manual_link_id":     m.ID,
				"external_link_id":   m.ExternalLinkID,
				"target_database_id": m.TargetDatabaseID,
				"notes":              m.Notes,
			},
		})
	}

	sortedLinks := append([]storage.ExternalLinkRecord(nil), links...)
	sort.Slice(sortedLinks, func(i, j int) bool { return sortedLinks[i].ID < sortedLinks[j].ID })
	for _, lnk := range sortedLinks {
		if _, bound := boundExternalLinks[lnk.ID]; bound {
			continue
		}
		if _, ok := includedServers[lnk.SourceServerID]; !ok {
			continue
		}
		if !isProvenanceAllowed(provAllowed, "catalog") {
			continue
		}
		if lnk.ResolvedServerID != "" {
			if _, ok := includedServers[lnk.ResolvedServerID]; !ok {
				continue
			}
			acc.addEdge(GraphEdge{
				ID:         "edge:link:" + lnk.ID,
				Source:     lnk.SourceServerID,
				Target:     lnk.ResolvedServerID,
				Label:      fallbackString(lnk.Name, lnk.LinkType),
				Provenance: "catalog",
				Dashed:     false,
				Data: map[string]any{
					"link_id":              lnk.ID,
					"link_type":            lnk.LinkType,
					"provider":             lnk.Provider,
					"target_db":            lnk.TargetDB,
					"resolved_database_id": lnk.ResolvedDatabaseID,
				},
			})
			continue
		}

		if !filter.ShowUnmappedNodes {
			continue
		}
		unmappedID := "unmapped:" + lnk.ID
		acc.addNode(GraphNode{
			ID:         unmappedID,
			Type:       "unmapped",
			Label:      fallbackString(lnk.Name, lnk.TargetRaw, lnk.TargetHost, lnk.ID),
			Engine:     "external",
			Provenance: "catalog",
			Data: map[string]any{
				"link_id":          lnk.ID,
				"source_server_id": lnk.SourceServerID,
				"link_type":        lnk.LinkType,
				"provider":         lnk.Provider,
				"target_raw":       lnk.TargetRaw,
				"target_host":      lnk.TargetHost,
				"target_db":        lnk.TargetDB,
			},
		})
		acc.addEdge(GraphEdge{
			ID:         "edge:unmapped:" + lnk.ID,
			Source:     lnk.SourceServerID,
			Target:     unmappedID,
			Label:      fallbackString(lnk.Provider, lnk.LinkType, "unmapped"),
			Provenance: "catalog",
			Dashed:     true,
			Data: map[string]any{
				"link_id":  lnk.ID,
				"unmapped": true,
			},
		})
	}

	if isProvenanceAllowed(provAllowed, "code") {
		sortedRefs := append([]storage.CodeReferenceRecord(nil), refs...)
		sort.Slice(sortedRefs, func(i, j int) bool { return sortedRefs[i].ID < sortedRefs[j].ID })
		for _, ref := range sortedRefs {
			srcSrvID := dbServerMap[ref.SourceDatabaseID]
			if srcSrvID == "" || ref.ResolvedServerID == "" || ref.ResolvedServerID == srcSrvID {
				continue
			}
			if _, ok := includedServers[srcSrvID]; !ok {
				continue
			}
			if _, ok := includedServers[ref.ResolvedServerID]; !ok {
				continue
			}
			acc.addEdge(GraphEdge{
				ID:         "edge:code:" + ref.ID,
				Source:     srcSrvID,
				Target:     ref.ResolvedServerID,
				Label:      fallbackString(ref.RefKind, "code"),
				Provenance: "code",
				Dashed:     true,
				Data: map[string]any{
					"ref_id":           ref.ID,
					"source_name":      ref.SourceRoutineOrObjectName,
					"target_db_raw":    ref.TargetDBRaw,
					"target_object":    ref.TargetObjectRaw,
					"resolved_db_id":   ref.ResolvedDatabaseID,
					"source_db_id":     ref.SourceDatabaseID,
					"target_server":    ref.TargetServerRaw,
					"source_type":      ref.SourceType,
					"target_schema":    ref.TargetSchemaRaw,
					"resolved_srv_id":  ref.ResolvedServerID,
				},
			})
		}
	}

	if filter.ShowSessionBridges && isProvenanceAllowed(provAllowed, "session") {
		for _, b := range bridges {
			activeServers := make([]string, 0, len(b.ServerIDs))
			for _, srvID := range b.ServerIDs {
				if _, ok := includedServers[srvID]; ok {
					activeServers = append(activeServers, srvID)
				}
			}
			sort.Strings(activeServers)
			if len(activeServers) < 2 {
				continue
			}
			hash := shortDeterministicHash(b.ClientHost + "|" + b.ClientIP + "|" + b.AppName)
			bridgeID := "bridge:" + hash
			hostOrIP := fallbackString(b.ClientHost, b.ClientIP)
			label := fallbackString(b.AppName, hostOrIP, bridgeID)
			if b.AppName != "" && hostOrIP != "" {
				label = fmt.Sprintf("%s (%s)", b.AppName, hostOrIP)
			}
			acc.addNode(GraphNode{
				ID:         bridgeID,
				Type:       "session_bridge",
				Label:      label,
				Engine:     "application",
				Provenance: "session",
				Data: map[string]any{
					"client_host":    b.ClientHost,
					"client_ip":      b.ClientIP,
					"app_name":       b.AppName,
					"total_sessions": b.TotalSessions,
					"server_ids":     activeServers,
				},
			})
			for _, srvID := range activeServers {
				acc.addEdge(GraphEdge{
					ID:         fmt.Sprintf("edge:session:%s:%s", hash, srvID),
					Source:     bridgeID,
					Target:     srvID,
					Label:      fmt.Sprintf("%d sessions", b.TotalSessions),
					Provenance: "session",
					Dashed:     true,
					Data: map[string]any{
						"app_name":       b.AppName,
						"total_sessions": b.TotalSessions,
					},
				})
			}
		}
	}

	return acc.payload()
}

// BuildLevel2 builds the database-level dependency and access graph showing
// routines/objects with cross-database/external references and principals with permissions.
func BuildLevel2(
	db storage.DatabaseRecord,
	objects []storage.DBObjectRecord,
	routines []storage.RoutineRecord,
	refs []storage.CodeReferenceRecord,
	principals []storage.PrincipalRecord,
	permissions []storage.PermissionRecord,
) GraphPayload {
	acc := newGraphAccumulator(2)
	acc.addNode(GraphNode{
		ID:         db.ID,
		Type:       "database",
		Label:      fallbackString(db.Name, db.ID),
		Provenance: "catalog",
		Data: map[string]any{
			"database_id": db.ID,
			"server_id":   db.ServerID,
			"state":       db.State,
			"accessible":  db.Accessible,
			"owner":       db.Owner,
		},
	})

	objByID := make(map[string]storage.DBObjectRecord, len(objects))
	objByName := make(map[string]storage.DBObjectRecord, len(objects)*2)
	for _, obj := range objects {
		if obj.DatabaseID != "" && obj.DatabaseID != db.ID {
			continue
		}
		objByID[obj.ID] = obj
		if obj.SchemaName != "" {
			objByName[strings.ToLower(obj.SchemaName+"."+obj.Name)] = obj
		}
		objByName[strings.ToLower(obj.Name)] = obj
		if obj.ObjectType == "foreign_table" || obj.ObjectType == "synonym" {
			acc.addNode(GraphNode{
				ID:         obj.ID,
				Type:       obj.ObjectType,
				Label:      qualifiedName(obj.SchemaName, obj.Name),
				Provenance: "catalog",
				Data: map[string]any{
					"object_id":   obj.ID,
					"schema_name": obj.SchemaName,
					"object_type": obj.ObjectType,
				},
			})
			acc.addEdge(GraphEdge{
				ID:         "edge:obj:" + obj.ID,
				Source:     db.ID,
				Target:     obj.ID,
				Label:      obj.ObjectType,
				Provenance: "catalog",
			})
		}
	}

	routineByName := make(map[string]storage.RoutineRecord, len(routines)*2)
	for _, rt := range routines {
		if rt.DatabaseID != "" && rt.DatabaseID != db.ID {
			continue
		}
		if rt.SchemaName != "" {
			routineByName[strings.ToLower(rt.SchemaName+"."+rt.Name)] = rt
		}
		routineByName[strings.ToLower(rt.Name)] = rt
	}

	sortedRefs := append([]storage.CodeReferenceRecord(nil), refs...)
	sort.Slice(sortedRefs, func(i, j int) bool { return sortedRefs[i].ID < sortedRefs[j].ID })
	for _, ref := range sortedRefs {
		if ref.SourceDatabaseID != "" && ref.SourceDatabaseID != db.ID && ref.ResolvedDatabaseID != db.ID {
			continue
		}

		isLocalSource := ref.SourceDatabaseID == "" || ref.SourceDatabaseID == db.ID
		srcKey := strings.ToLower(strings.TrimSpace(ref.SourceRoutineOrObjectName))
		var srcNodeID string
		if isLocalSource {
			if rt, ok := routineByName[srcKey]; ok {
				srcNodeID = rt.ID
				acc.addNode(GraphNode{
					ID:         rt.ID,
					Type:       fallbackString(rt.RoutineType, "routine"),
					Label:      qualifiedName(rt.SchemaName, rt.Name),
					Provenance: "catalog",
					Data: map[string]any{
						"routine_id":   rt.ID,
						"routine_type": rt.RoutineType,
						"schema_name":  rt.SchemaName,
					},
				})
			} else if obj, ok := objByName[srcKey]; ok {
				srcNodeID = obj.ID
				acc.addNode(GraphNode{
					ID:         obj.ID,
					Type:       fallbackString(obj.ObjectType, "object"),
					Label:      qualifiedName(obj.SchemaName, obj.Name),
					Provenance: "catalog",
					Data: map[string]any{
						"object_id":   obj.ID,
						"object_type": obj.ObjectType,
					},
				})
			} else {
				srcNodeID = "src:" + shortDeterministicHash(ref.SourceDatabaseID+"|"+ref.SourceRoutineOrObjectName)
				acc.addNode(GraphNode{
					ID:         srcNodeID,
					Type:       fallbackString(ref.SourceType, "routine"),
					Label:      fallbackString(ref.SourceRoutineOrObjectName, ref.ID),
					Provenance: "code",
				})
			}
			acc.addEdge(GraphEdge{
				ID:         "edge:contains:" + srcNodeID,
				Source:     db.ID,
				Target:     srcNodeID,
				Label:      "contains",
				Provenance: "catalog",
			})
		} else {
			srcNodeID = "extsrc:" + shortDeterministicHash(ref.SourceDatabaseID+"|"+ref.SourceRoutineOrObjectName)
			acc.addNode(GraphNode{
				ID:         srcNodeID,
				Type:       fallbackString(ref.SourceType, "external_routine"),
				Label:      fallbackString(ref.SourceRoutineOrObjectName, ref.ID),
				Provenance: "code",
				Data: map[string]any{
					"source_database_id": ref.SourceDatabaseID,
					"source_type":        ref.SourceType,
					"external":           true,
				},
			})
		}

		targetParts := make([]string, 0, 4)
		for _, part := range []string{ref.TargetServerRaw, ref.TargetDBRaw, ref.TargetSchemaRaw, ref.TargetObjectRaw} {
			if strings.TrimSpace(part) != "" {
				targetParts = append(targetParts, strings.TrimSpace(part))
			}
		}
		targetLabel := fallbackString(strings.Join(targetParts, "."), ref.RefKind, "external_target")
		targetID := "ext:" + shortDeterministicHash(strings.ToLower(targetLabel))
		targetResolvedLocal := false
		if ref.ResolvedDatabaseID == db.ID {
			if ref.TargetObjectRaw != "" {
				for _, cand := range []string{
					strings.ToLower(qualifiedName(ref.TargetSchemaRaw, ref.TargetObjectRaw)),
					strings.ToLower(ref.TargetObjectRaw),
				} {
					if matchedObj, ok := objByName[cand]; ok {
						targetID = matchedObj.ID
						targetResolvedLocal = true
						acc.addNode(GraphNode{
							ID:         matchedObj.ID,
							Type:       fallbackString(matchedObj.ObjectType, "table"),
							Label:      qualifiedName(matchedObj.SchemaName, matchedObj.Name),
							Provenance: "catalog",
						})
						acc.addEdge(GraphEdge{
							ID:         "edge:contains:" + matchedObj.ID,
							Source:     db.ID,
							Target:     matchedObj.ID,
							Label:      "contains",
							Provenance: "catalog",
						})
						break
					}
				}
			}
			if !targetResolvedLocal {
				targetID = db.ID
				targetResolvedLocal = true
			}
		}
		if !targetResolvedLocal {
			acc.addNode(GraphNode{
				ID:         targetID,
				Type:       "external_target",
				Label:      targetLabel,
				Provenance: "code",
				Data: map[string]any{
					"resolved_server_id":   ref.ResolvedServerID,
					"resolved_database_id": ref.ResolvedDatabaseID,
					"ref_kind":             ref.RefKind,
				},
			})
		}
		acc.addEdge(GraphEdge{
			ID:         "edge:ref:" + ref.ID,
			Source:     srcNodeID,
			Target:     targetID,
			Label:      fallbackString(ref.RefKind, "code"),
			Provenance: "code",
			Dashed:     true,
			Data: map[string]any{
				"ref_id": ref.ID,
			},
		})
	}

	permsByPrincipal := make(map[string][]storage.PermissionRecord)
	sortedPerms := append([]storage.PermissionRecord(nil), permissions...)
	sort.Slice(sortedPerms, func(i, j int) bool { return sortedPerms[i].ID < sortedPerms[j].ID })
	for _, perm := range sortedPerms {
		if perm.DatabaseID != "" && perm.DatabaseID != db.ID {
			continue
		}
		permsByPrincipal[perm.PrincipalID] = append(permsByPrincipal[perm.PrincipalID], perm)
	}

	sortedPrincipals := append([]storage.PrincipalRecord(nil), principals...)
	sort.Slice(sortedPrincipals, func(i, j int) bool {
		if sortedPrincipals[i].Name != sortedPrincipals[j].Name {
			return sortedPrincipals[i].Name < sortedPrincipals[j].Name
		}
		return sortedPrincipals[i].ID < sortedPrincipals[j].ID
	})
	for _, p := range sortedPrincipals {
		pPerms := permsByPrincipal[p.ID]
		if p.DatabaseID != db.ID && len(pPerms) == 0 && !p.IsSuperuserOrSysadmin {
			continue
		}
		acc.addNode(GraphNode{
			ID:         p.ID,
			Type:       "principal",
			Label:      fallbackString(p.Name, p.ID),
			Provenance: "catalog",
			Data: map[string]any{
				"principal_id":   p.ID,
				"principal_type": p.PrincipalType,
				"is_superuser":   p.IsSuperuserOrSysadmin,
				"is_disabled":    p.IsDisabled,
			},
		})

		if len(pPerms) == 0 {
			acc.addEdge(GraphEdge{
				ID:         "edge:principal:" + p.ID,
				Source:     p.ID,
				Target:     db.ID,
				Label:      fallbackString(p.PrincipalType, "member"),
				Provenance: "catalog",
			})
			continue
		}

		for _, perm := range pPerms {
			targetID := db.ID
			if perm.ObjectName != "" {
				if obj, ok := objByName[strings.ToLower(perm.ObjectName)]; ok {
					targetID = obj.ID
					acc.addNode(GraphNode{
						ID:         obj.ID,
						Type:       fallbackString(obj.ObjectType, "table"),
						Label:      qualifiedName(obj.SchemaName, obj.Name),
						Provenance: "catalog",
					})
					acc.addEdge(GraphEdge{
						ID:         "edge:db_obj:" + obj.ID,
						Source:     db.ID,
						Target:     obj.ID,
						Label:      "contains",
						Provenance: "catalog",
					})
				}
			}
			label := strings.TrimSpace(perm.State + " " + perm.PermissionName)
			acc.addEdge(GraphEdge{
				ID:         "edge:perm:" + perm.ID,
				Source:     p.ID,
				Target:     targetID,
				Label:      fallbackString(label, "access"),
				Provenance: "catalog",
				Data: map[string]any{
					"scope_type":      perm.ScopeType,
					"object_name":     perm.ObjectName,
					"permission_name": perm.PermissionName,
					"state":           perm.State,
				},
			})
		}
	}

	return acc.payload()
}

// BuildLevel3ER builds a focused ER diagram containing ONLY selected tables
// and their direct 1-hop FK neighbors, collapsing child partitions into their parent tables.
func BuildLevel3ER(
	selectedObjectIDs []string,
	objects []storage.DBObjectRecord,
	columns []storage.ColumnRecord,
	fks []storage.ForeignKeyRecord,
) GraphPayload {
	acc := newGraphAccumulator(3)
	if len(selectedObjectIDs) == 0 {
		return acc.payload()
	}

	objByID := make(map[string]storage.DBObjectRecord, len(objects))
	for _, obj := range objects {
		objByID[obj.ID] = obj
	}

	resolveRoot := func(id string) string {
		curr := id
		seen := make(map[string]struct{}, 4)
		for curr != "" {
			if _, loop := seen[curr]; loop {
				break
			}
			seen[curr] = struct{}{}
			obj, ok := objByID[curr]
			if !ok || obj.ParentObjectID == "" {
				return curr
			}
			curr = obj.ParentObjectID
		}
		return curr
	}

	partitionCount := make(map[string]int)
	for _, obj := range objects {
		if obj.ParentObjectID != "" {
			rootID := resolveRoot(obj.ParentObjectID)
			if rootID != "" && rootID != obj.ID {
				partitionCount[rootID]++
			}
		}
	}

	selectedSet := make(map[string]bool, len(selectedObjectIDs))
	includedSet := make(map[string]bool, len(selectedObjectIDs))
	for _, id := range selectedObjectIDs {
		rootID := resolveRoot(id)
		if rootID == "" {
			continue
		}
		selectedSet[rootID] = true
		includedSet[rootID] = true
	}

	sortedFKs := append([]storage.ForeignKeyRecord(nil), fks...)
	sort.Slice(sortedFKs, func(i, j int) bool {
		if sortedFKs[i].ConstraintName != sortedFKs[j].ConstraintName {
			return sortedFKs[i].ConstraintName < sortedFKs[j].ConstraintName
		}
		return sortedFKs[i].ID < sortedFKs[j].ID
	})

	for _, fk := range sortedFKs {
		src := resolveRoot(fk.SrcObjectID)
		dst := resolveRoot(fk.DstObjectID)
		if selectedSet[src] && dst != "" {
			includedSet[dst] = true
		}
		if selectedSet[dst] && src != "" {
			includedSet[src] = true
		}
	}

	colsByObj := make(map[string][]storage.ColumnRecord)
	for _, col := range columns {
		colsByObj[col.ObjectID] = append(colsByObj[col.ObjectID], col)
	}
	for objID := range colsByObj {
		cols := colsByObj[objID]
		sort.Slice(cols, func(i, j int) bool {
			if cols[i].OrdinalPos != cols[j].OrdinalPos {
				return cols[i].OrdinalPos < cols[j].OrdinalPos
			}
			if cols[i].Name != cols[j].Name {
				return cols[i].Name < cols[j].Name
			}
			return cols[i].ID < cols[j].ID
		})
	}

	sortedObjs := append([]storage.DBObjectRecord(nil), objects...)
	sort.Slice(sortedObjs, func(i, j int) bool {
		if sortedObjs[i].SchemaName != sortedObjs[j].SchemaName {
			return sortedObjs[i].SchemaName < sortedObjs[j].SchemaName
		}
		if sortedObjs[i].Name != sortedObjs[j].Name {
			return sortedObjs[i].Name < sortedObjs[j].Name
		}
		return sortedObjs[i].ID < sortedObjs[j].ID
	})

	emittedNodes := make(map[string]struct{})
	for _, obj := range sortedObjs {
		if obj.ParentObjectID != "" {
			continue
		}
		if !includedSet[obj.ID] {
			continue
		}
		emittedNodes[obj.ID] = struct{}{}
		cols := colsByObj[obj.ID]
		if cols == nil {
			cols = make([]storage.ColumnRecord, 0)
		}
		acc.addNode(GraphNode{
			ID:         obj.ID,
			Type:       fallbackString(obj.ObjectType, "table"),
			Label:      qualifiedName(obj.SchemaName, obj.Name),
			Provenance: "catalog",
			Data: map[string]any{
				"object_id":       obj.ID,
				"database_id":     obj.DatabaseID,
				"schema_name":     obj.SchemaName,
				"name":            obj.Name,
				"object_type":     obj.ObjectType,
				"row_estimate":    obj.RowEstimate,
				"description":     obj.Description,
				"columns":         cols,
				"partition_count": partitionCount[obj.ID],
				"selected":        selectedSet[obj.ID],
			},
		})
	}

	for _, fk := range sortedFKs {
		src := resolveRoot(fk.SrcObjectID)
		dst := resolveRoot(fk.DstObjectID)
		if _, ok := emittedNodes[src]; !ok {
			continue
		}
		if _, ok := emittedNodes[dst]; !ok {
			continue
		}
		colLabel := fmt.Sprintf("%s -> %s", fk.SrcColumn, fk.DstColumn)
		label := colLabel
		if fk.ConstraintName != "" {
			label = fmt.Sprintf("%s (%s)", fk.ConstraintName, colLabel)
		}
		acc.addEdge(GraphEdge{
			ID:         fallbackString(fk.ID, fmt.Sprintf("fk:%s:%s:%s", src, dst, fk.SrcColumn)),
			Source:     src,
			Target:     dst,
			Label:      label,
			Provenance: "catalog",
			Dashed:     false,
			Data: map[string]any{
				"fk_id":           fk.ID,
				"constraint_name": fk.ConstraintName,
				"src_column":      fk.SrcColumn,
				"dst_column":      fk.DstColumn,
			},
		})
	}

	return acc.payload()
}

func makeEngineFilter(engines []storage.EngineKind) map[string]struct{} {
	if len(engines) == 0 {
		return nil
	}
	m := make(map[string]struct{}, len(engines))
	for _, e := range engines {
		if norm := strings.ToLower(strings.TrimSpace(string(e))); norm != "" {
			m[norm] = struct{}{}
		}
	}
	return m
}

func makeProvenanceFilter(provs []string) map[string]struct{} {
	if len(provs) == 0 {
		return nil
	}
	m := make(map[string]struct{}, len(provs))
	for _, p := range provs {
		if norm := strings.ToLower(strings.TrimSpace(p)); norm != "" {
			m[norm] = struct{}{}
		}
	}
	return m
}

func isProvenanceAllowed(allowed map[string]struct{}, prov string) bool {
	if len(allowed) == 0 {
		return true
	}
	_, ok := allowed[strings.ToLower(prov)]
	return ok
}

func qualifiedName(schema, name string) string {
	if schema == "" {
		return name
	}
	if name == "" {
		return schema
	}
	return schema + "." + name
}

func fallbackString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func shortDeterministicHash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:6])
}
