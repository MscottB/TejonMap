package app

import (
	"context"
	"sort"
	"strings"

	"tejonmap/internal/diff"
	"tejonmap/internal/storage"
)

const (
	impactScopeDirect   = "direct"
	impactScopeDatabase = "database"
	impactScopeServer   = "server"

	maxMatchedAssetLabels = 8
)

type appAssetHit struct {
	app  storage.ApplicationRecord
	role string
}

type appAssetIndex struct {
	byAssetKey map[string][]appAssetHit
}

func loadAppAssetIndex(ctx context.Context, st *storage.Store) (*appAssetIndex, error) {
	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return nil, err
	}
	if len(apps) == 0 {
		return nil, nil
	}
	appByID := make(map[string]storage.ApplicationRecord, len(apps))
	for _, a := range apps {
		appByID[a.ID] = a
	}

	assets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return nil, err
	}
	if len(assets) == 0 {
		return nil, nil
	}

	byKey := make(map[string][]appAssetHit, len(assets))
	for _, a := range assets {
		owner, ok := appByID[a.ApplicationID]
		if !ok {
			continue
		}
		sig := strings.ToLower(strings.TrimSpace(a.AssetKind) + "|" + strings.TrimSpace(a.AssetKey))
		byKey[sig] = append(byKey[sig], appAssetHit{app: owner, role: a.UsageRole})
	}
	return &appAssetIndex{byAssetKey: byKey}, nil
}

func (idx *appAssetIndex) lookup(kind, key string) []appAssetHit {
	if idx == nil || key == "" {
		return nil
	}
	return idx.byAssetKey[strings.ToLower(strings.TrimSpace(kind)+"|"+strings.TrimSpace(key))]
}

func impactScopeRank(scope string) int {
	switch scope {
	case impactScopeDirect:
		return 0
	case impactScopeDatabase:
		return 1
	case impactScopeServer:
		return 2
	default:
		return 3
	}
}

func appCriticalityRank(c string) int {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 4
	}
}

func appendUniqueLabel(dst []string, label string, limit int) []string {
	label = strings.TrimSpace(label)
	if label == "" || len(dst) >= limit {
		return dst
	}
	for _, existing := range dst {
		if strings.EqualFold(existing, label) {
			return dst
		}
	}
	return append(dst, label)
}

func formatQualifiedNodeLabel(dbName, schemaName, name string) string {
	qualified := storage.QualifiedObjectName(schemaName, name)
	if strings.TrimSpace(dbName) != "" {
		return dbName + "." + qualified
	}
	return qualified
}

// resolveCascadeImpactedApps enriches CascadeNode.Applications (direct mappings) and computes
// the deduplicated CascadeImpactedApp list across direct, database, and server scopes.
func resolveCascadeImpactedApps(ctx context.Context, st *storage.Store, srv storage.ServerRecord, nodes []CascadeNode) []CascadeImpactedApp {
	idx, err := loadAppAssetIndex(ctx, st)
	if err != nil || idx == nil {
		return nil
	}

	type acc struct {
		app   CascadeImpactedApp
		scope int
	}
	impacted := make(map[string]*acc)

	recordHit := func(hit appAssetHit, scope, label string) {
		rank := impactScopeRank(scope)
		cur, exists := impacted[hit.app.ID]
		if !exists {
			cur = &acc{
				app: CascadeImpactedApp{
					ID:          hit.app.ID,
					Name:        hit.app.Name,
					Kind:        hit.app.Kind,
					Environment: hit.app.Environment,
					Criticality: hit.app.Criticality,
					MatchScope:  scope,
				},
				scope: rank,
			}
			impacted[hit.app.ID] = cur
		} else if rank < cur.scope {
			cur.scope = rank
			cur.app.MatchScope = scope
		}
		cur.app.MatchedNodes = appendUniqueLabel(cur.app.MatchedNodes, label, maxMatchedAssetLabels)
	}

	srvKey := storage.AnnotationKeyServer(srv.ID)
	srvHits := idx.lookup("server", srvKey)
	srvLabel := srv.Name
	if srvLabel == "" {
		srvLabel = srv.ID
	}

	for i := range nodes {
		n := &nodes[i]
		if n.Kind != "object" && n.Kind != "routine" {
			continue
		}

		nodeLabel := formatQualifiedNodeLabel(n.DatabaseName, n.SchemaName, n.Name)
		var directKey string
		if n.Kind == "object" {
			directKey = storage.AnnotationKeyObject(srv.ID, n.DatabaseName, n.SchemaName, n.Name)
		} else {
			directKey = storage.AnnotationKeyRoutine(srv.ID, n.DatabaseName, n.SchemaName, n.Name)
		}

		directHits := idx.lookup(n.Kind, directKey)
		if len(directHits) > 0 {
			seenNodeApp := make(map[string]struct{}, len(directHits))
			refs := make([]ApplicationRef, 0, len(directHits))
			for _, h := range directHits {
				recordHit(h, impactScopeDirect, nodeLabel)
				if _, dup := seenNodeApp[h.app.ID]; dup {
					continue
				}
				seenNodeApp[h.app.ID] = struct{}{}
				refs = append(refs, ApplicationRef{
					ID:          h.app.ID,
					Name:        h.app.Name,
					Criticality: h.app.Criticality,
					UsageRole:   h.role,
				})
			}
			sort.Slice(refs, func(a, b int) bool {
				ra, rb := appCriticalityRank(refs[a].Criticality), appCriticalityRank(refs[b].Criticality)
				if ra != rb {
					return ra < rb
				}
				return strings.ToLower(refs[a].Name) < strings.ToLower(refs[b].Name)
			})
			n.Applications = refs
		}

		if n.DatabaseName != "" {
			dbKey := storage.AnnotationKeyDatabase(srv.ID, n.DatabaseName)
			for _, h := range idx.lookup("database", dbKey) {
				recordHit(h, impactScopeDatabase, n.DatabaseName)
			}
		}
		for _, h := range srvHits {
			recordHit(h, impactScopeServer, srvLabel)
		}
	}

	if len(impacted) == 0 {
		return nil
	}
	out := make([]CascadeImpactedApp, 0, len(impacted))
	for _, entry := range impacted {
		out = append(out, entry.app)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := appCriticalityRank(out[i].Criticality), appCriticalityRank(out[j].Criticality)
		if ri != rj {
			return ri < rj
		}
		si, sj := impactScopeRank(out[i].MatchScope), impactScopeRank(out[j].MatchScope)
		if si != sj {
			return si < sj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

type diffImpactSide struct {
	serverID   string
	serverName string
	dbName     string
}

func uniqueDiffImpactSides(leftRef, rightRef diff.DiffSideRef, leftServerID, rightServerID string) []diffImpactSide {
	raw := []diffImpactSide{
		{serverID: strings.TrimSpace(leftServerID), serverName: strings.TrimSpace(leftRef.ServerName), dbName: strings.TrimSpace(leftRef.DatabaseName)},
		{serverID: strings.TrimSpace(rightServerID), serverName: strings.TrimSpace(rightRef.ServerName), dbName: strings.TrimSpace(rightRef.DatabaseName)},
	}
	seen := make(map[string]struct{}, 2)
	out := make([]diffImpactSide, 0, 2)
	for _, s := range raw {
		if s.serverID == "" {
			continue
		}
		k := strings.ToLower(s.serverID + "|" + s.dbName)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, s)
	}
	return out
}

func splitSchemaObjectName(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if idx := strings.LastIndex(trimmed, "."); idx > 0 && idx < len(trimmed)-1 {
		return trimmed[:idx], trimmed[idx+1:]
	}
	return "", trimmed
}

// resolveDiffImpactedApps maps changed objects, routines, FKs, and permissions in rep to tracked applications.
func resolveDiffImpactedApps(
	ctx context.Context,
	st *storage.Store,
	rep diff.DiffReport,
	leftServerID, rightServerID string,
) []diff.ImpactedApplication {
	if rep.Summary.TotalChanges == 0 {
		return nil
	}
	sides := uniqueDiffImpactSides(rep.Left, rep.Right, leftServerID, rightServerID)
	if len(sides) == 0 {
		return nil
	}
	idx, err := loadAppAssetIndex(ctx, st)
	if err != nil || idx == nil {
		return nil
	}

	type acc struct {
		app   diff.ImpactedApplication
		scope int
	}
	impacted := make(map[string]*acc)

	// Per-change helper ensures each diff item increments Breaking/Warning/Info at most once per application.
	applyChange := func(severity string, collect func(add func(hit appAssetHit, scope, label string))) {
		type hitCandidate struct {
			app   storage.ApplicationRecord
			scope string
			rank  int
			label string
		}
		perApp := make(map[string]*hitCandidate)
		add := func(hit appAssetHit, scope, label string) {
			rank := impactScopeRank(scope)
			cur, exists := perApp[hit.app.ID]
			if !exists {
				perApp[hit.app.ID] = &hitCandidate{app: hit.app, scope: scope, rank: rank, label: label}
			} else if rank < cur.rank {
				cur.scope = scope
				cur.rank = rank
				cur.label = label
			}
		}
		collect(add)

		for _, c := range perApp {
			cur, exists := impacted[c.app.ID]
			if !exists {
				cur = &acc{
					app: diff.ImpactedApplication{
						ID:          c.app.ID,
						Name:        c.app.Name,
						Kind:        c.app.Kind,
						Environment: c.app.Environment,
						Criticality: c.app.Criticality,
						Lifecycle:   c.app.Lifecycle,
						Owner:       c.app.Owner,
						MatchScope:  c.scope,
					},
					scope: c.rank,
				}
				impacted[c.app.ID] = cur
			} else if c.rank < cur.scope {
				cur.scope = c.rank
				cur.app.MatchScope = c.scope
			}
			cur.app.MatchedAssets = appendUniqueLabel(cur.app.MatchedAssets, c.label, maxMatchedAssetLabels)
			switch severity {
			case diff.SeverityBreaking:
				cur.app.BreakingHits++
			case diff.SeverityWarning:
				cur.app.WarningHits++
			default:
				cur.app.InfoHits++
			}
		}
	}

	addParentHits := func(side diffImpactSide, add func(appAssetHit, string, string)) {
		if side.dbName != "" {
			for _, h := range idx.lookup("database", storage.AnnotationKeyDatabase(side.serverID, side.dbName)) {
				add(h, impactScopeDatabase, side.dbName)
			}
		}
		srvLabel := side.serverName
		if srvLabel == "" {
			srvLabel = side.serverID
		}
		for _, h := range idx.lookup("server", storage.AnnotationKeyServer(side.serverID)) {
			add(h, impactScopeServer, srvLabel)
		}
	}

	for _, obj := range rep.Objects {
		schemas := uniqueNonEmptyStrings(obj.SchemaName, obj.BeforeSchema, obj.AfterSchema)
		if len(schemas) == 0 {
			schemas = []string{""}
		}
		applyChange(obj.Severity, func(add func(appAssetHit, string, string)) {
			for _, side := range sides {
				for _, sc := range schemas {
					key := storage.AnnotationKeyObject(side.serverID, side.dbName, sc, obj.Name)
					for _, h := range idx.lookup("object", key) {
						add(h, impactScopeDirect, storage.QualifiedObjectName(sc, obj.Name))
					}
				}
				addParentHits(side, add)
			}
		})
	}

	for _, rt := range rep.Routines {
		schemas := uniqueNonEmptyStrings(rt.SchemaName, rt.BeforeSchema, rt.AfterSchema)
		if len(schemas) == 0 {
			schemas = []string{""}
		}
		applyChange(rt.Severity, func(add func(appAssetHit, string, string)) {
			for _, side := range sides {
				for _, sc := range schemas {
					key := storage.AnnotationKeyRoutine(side.serverID, side.dbName, sc, rt.Name)
					for _, h := range idx.lookup("routine", key) {
						add(h, impactScopeDirect, storage.QualifiedObjectName(sc, rt.Name))
					}
				}
				addParentHits(side, add)
			}
		})
	}

	for _, fk := range rep.ForeignKeys {
		applyChange(fk.Severity, func(add func(appAssetHit, string, string)) {
			for _, side := range sides {
				for _, tbl := range []string{fk.SrcTable, fk.DstTable} {
					sc, name := splitSchemaObjectName(tbl)
					if name == "" {
						continue
					}
					key := storage.AnnotationKeyObject(side.serverID, side.dbName, sc, name)
					for _, h := range idx.lookup("object", key) {
						add(h, impactScopeDirect, storage.QualifiedObjectName(sc, name))
					}
				}
				addParentHits(side, add)
			}
		})
	}

	for _, perm := range rep.Permissions {
		applyChange(perm.Severity, func(add func(appAssetHit, string, string)) {
			for _, side := range sides {
				for _, dbScope := range []string{"", side.dbName} {
					key := storage.AnnotationKeyPrincipal(side.serverID, dbScope, perm.PrincipalName)
					for _, h := range idx.lookup("principal", key) {
						add(h, impactScopeDirect, perm.PrincipalName)
					}
				}
				addParentHits(side, add)
			}
		})
	}

	for _, mem := range rep.RoleMemberships {
		applyChange(mem.Severity, func(add func(appAssetHit, string, string)) {
			for _, side := range sides {
				for _, dbScope := range []string{"", side.dbName} {
					key := storage.AnnotationKeyPrincipal(side.serverID, dbScope, mem.MemberName)
					for _, h := range idx.lookup("principal", key) {
						add(h, impactScopeDirect, mem.MemberName)
					}
				}
				addParentHits(side, add)
			}
		})
	}

	if len(impacted) == 0 {
		return nil
	}
	out := make([]diff.ImpactedApplication, 0, len(impacted))
	for _, entry := range impacted {
		out = append(out, entry.app)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BreakingHits != out[j].BreakingHits {
			return out[i].BreakingHits > out[j].BreakingHits
		}
		ri, rj := appCriticalityRank(out[i].Criticality), appCriticalityRank(out[j].Criticality)
		if ri != rj {
			return ri < rj
		}
		if out[i].WarningHits != out[j].WarningHits {
			return out[i].WarningHits > out[j].WarningHits
		}
		si, sj := impactScopeRank(out[i].MatchScope), impactScopeRank(out[j].MatchScope)
		if si != sj {
			return si < sj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func uniqueNonEmptyStrings(vals ...string) []string {
	seen := make(map[string]struct{}, len(vals))
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		t := strings.TrimSpace(v)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, t)
	}
	return out
}
