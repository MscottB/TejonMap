package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

var systemDatabaseNames = map[string]bool{
	"master":             true,
	"model":              true,
	"msdb":               true,
	"tempdb":             true,
	"postgres":           true,
	"template0":          true,
	"template1":          true,
	"information_schema": true,
	"mysql":              true,
	"performance_schema": true,
	"sys":                true,
}

func isSystemDBName(name string) bool {
	return systemDatabaseNames[strings.ToLower(strings.TrimSpace(name))]
}

func dbNameNormKey(engine storage.EngineKind, dbName string) string {
	trimmed := strings.TrimSpace(dbName)
	if engine == storage.EnginePostgres {
		return trimmed
	}
	return strings.ToLower(trimmed)
}

func effectiveServerPort(srv storage.ServerRecord) int {
	if srv.Port > 0 {
		return srv.Port
	}
	switch srv.Engine {
	case storage.EngineMSSQL:
		return 1433
	case storage.EnginePostgres:
		return 5432
	case storage.EngineMySQL, storage.EngineMariaDB:
		return 3306
	default:
		return 0
	}
}

func isAnonymizedHostLabel(host string) bool {
	upper := strings.ToUpper(strings.TrimSpace(host))
	return strings.HasPrefix(upper, "HOST_") || strings.HasPrefix(upper, "SRV_")
}

// DetectServerMatches inspects each incoming server in p and proposes the best matching
// local server from local.ExistingServers based on exact ID, endpoint, user database overlap, or name.
func DetectServerMatches(p BundlePayload, local LocalState) []ServerMatchCandidate {
	dbNamesByServer := make(map[string][]string)
	userDBsByServer := make(map[string]map[string]bool)
	for _, db := range p.Databases {
		dbNamesByServer[db.ServerID] = append(dbNamesByServer[db.ServerID], db.Name)
		if !isSystemDBName(db.Name) {
			if userDBsByServer[db.ServerID] == nil {
				userDBsByServer[db.ServerID] = make(map[string]bool)
			}
			userDBsByServer[db.ServerID][strings.ToLower(strings.TrimSpace(db.Name))] = true
		}
	}
	for k := range dbNamesByServer {
		sort.Strings(dbNamesByServer[k])
	}

	localUserDBs := make(map[string]map[string]bool, len(local.ExistingServers))
	for srvID, dbs := range local.ExistingDatabases {
		set := make(map[string]bool)
		for _, db := range dbs {
			if !isSystemDBName(db.Name) {
				set[strings.ToLower(strings.TrimSpace(db.Name))] = true
			}
		}
		localUserDBs[srvID] = set
	}

	// Deterministic local server order.
	localIDs := make([]string, 0, len(local.ExistingServers))
	for id := range local.ExistingServers {
		localIDs = append(localIDs, id)
	}
	sort.Strings(localIDs)

	out := make([]ServerMatchCandidate, len(p.Servers))
	claimedLocal := make(map[string]bool)

	for i, srv := range p.Servers {
		cand := ServerMatchCandidate{
			BundleServerID:      srv.ID,
			BundleServerName:    srv.Name,
			BundleEngine:        string(srv.Engine),
			BundleHost:          srv.Host,
			BundleDatabaseNames: dbNamesByServer[srv.ID],
			MatchReason:         "new",
		}

		// 1. Exact server ID match.
		if localSrv, ok := local.ExistingServers[srv.ID]; ok {
			cand.SuggestedLocalServerID = localSrv.ID
			cand.SuggestedLocalName = localSrv.Name
			cand.MatchReason = "exact_id"
			claimedLocal[localSrv.ID] = true
			out[i] = cand
			continue
		}

		// 2. Same endpoint (engine + host + normalized port + instance).
		bHost := strings.TrimSpace(srv.Host)
		if bHost != "" && !(p.AnonymizedHosts && isAnonymizedHostLabel(bHost)) {
			bPort := effectiveServerPort(srv)
			bInst := strings.TrimSpace(srv.InstanceName)
			for _, lid := range localIDs {
				if claimedLocal[lid] {
					continue
				}
				ls := local.ExistingServers[lid]
				if ls.Engine == srv.Engine &&
					strings.EqualFold(strings.TrimSpace(ls.Host), bHost) &&
					effectiveServerPort(ls) == bPort &&
					strings.EqualFold(strings.TrimSpace(ls.InstanceName), bInst) {
					cand.SuggestedLocalServerID = ls.ID
					cand.SuggestedLocalName = ls.Name
					cand.MatchReason = "endpoint"
					claimedLocal[ls.ID] = true
					break
				}
			}
			if cand.SuggestedLocalServerID != "" {
				out[i] = cand
				continue
			}
		}

		// 3. >= 50% non-system database overlap on the same engine.
		bDBs := userDBsByServer[srv.ID]
		if len(bDBs) > 0 {
			bestID := ""
			bestOverlap := 0
			bestScore := 0.0
			for _, lid := range localIDs {
				if claimedLocal[lid] {
					continue
				}
				ls := local.ExistingServers[lid]
				if ls.Engine != srv.Engine {
					continue
				}
				lDBs := localUserDBs[lid]
				if len(lDBs) == 0 {
					continue
				}
				overlap := 0
				for dbName := range bDBs {
					if lDBs[dbName] {
						overlap++
					}
				}
				if overlap == 0 {
					continue
				}
				denom := len(bDBs)
				if len(lDBs) < denom {
					denom = len(lDBs)
				}
				ratio := float64(overlap) / float64(denom)
				if ratio >= 0.5 && (overlap > bestOverlap || (overlap == bestOverlap && ratio > bestScore)) {
					bestID = lid
					bestOverlap = overlap
					bestScore = ratio
				}
			}
			if bestID != "" {
				ls := local.ExistingServers[bestID]
				cand.SuggestedLocalServerID = ls.ID
				cand.SuggestedLocalName = ls.Name
				cand.MatchReason = "databases"
				claimedLocal[ls.ID] = true
				out[i] = cand
				continue
			}
		}

		// 4. Same server display name & engine.
		bName := strings.TrimSpace(srv.Name)
		if bName != "" && !(p.AnonymizedHosts && isAnonymizedHostLabel(bName)) {
			for _, lid := range localIDs {
				if claimedLocal[lid] {
					continue
				}
				ls := local.ExistingServers[lid]
				if ls.Engine == srv.Engine && strings.EqualFold(strings.TrimSpace(ls.Name), bName) {
					cand.SuggestedLocalServerID = ls.ID
					cand.SuggestedLocalName = ls.Name
					cand.MatchReason = "name"
					claimedLocal[ls.ID] = true
					break
				}
			}
		}

		out[i] = cand
	}

	return out
}

// ValidateServerMapping ensures no two bundle servers map onto the same local server ID.
func ValidateServerMapping(mapping map[string]string) error {
	seen := make(map[string]string, len(mapping))
	for src, dst := range mapping {
		target := strings.TrimSpace(dst)
		if target == "" {
			continue
		}
		if prevSrc, dup := seen[target]; dup && prevSrc != src {
			return fmt.Errorf("duplicate server mapping target %q for bundle servers %q and %q", target, prevSrc, src)
		}
		seen[target] = src
	}
	return nil
}

func deterministicRemapID(prefix, key string) string {
	sum := sha256.Sum256([]byte(key))
	return prefix + "-" + hex.EncodeToString(sum[:8])
}

func remapID(m map[string]string, id string) string {
	if mapped, ok := m[id]; ok && mapped != "" {
		return mapped
	}
	return id
}

func remapOptional(m map[string]string, id string) string {
	if id == "" {
		return ""
	}
	return remapID(m, id)
}

func remapKeyServerPrefix(key string, srvMap map[string]string) (string, bool) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" || len(srvMap) == 0 {
		return key, false
	}
	if idx := strings.IndexByte(trimmed, '/'); idx > 0 {
		prefix := strings.TrimSpace(trimmed[:idx])
		if mapped, ok := srvMap[prefix]; ok && mapped != "" && mapped != prefix {
			return mapped + trimmed[idx:], true
		}
		return key, false
	}
	if mapped, ok := srvMap[trimmed]; ok && mapped != "" && mapped != trimmed {
		return mapped, true
	}
	return key, false
}

// RemapPayload returns a deep-copied BundlePayload with server IDs, child catalog IDs,
// canonical annotation/dependency keys, bookmarks, saved queries, and presets remapped
// onto local IDs according to serverMapping.
func RemapPayload(p BundlePayload, serverMapping map[string]string, local LocalState) BundlePayload {
	srvMap := make(map[string]string)
	for src, dst := range serverMapping {
		s := strings.TrimSpace(src)
		d := strings.TrimSpace(dst)
		if s != "" && d != "" && s != d {
			srvMap[s] = d
		}
	}
	if len(srvMap) == 0 {
		return p
	}

	srvEngine := make(map[string]storage.EngineKind, len(p.Servers)+len(local.ExistingServers))
	for _, s := range p.Servers {
		srvEngine[s.ID] = s.Engine
		if mapped := remapID(srvMap, s.ID); mapped != s.ID {
			if ls, ok := local.ExistingServers[mapped]; ok && ls.Engine != "" {
				srvEngine[mapped] = ls.Engine
			} else {
				srvEngine[mapped] = s.Engine
			}
		}
	}
	for id, ls := range local.ExistingServers {
		srvEngine[id] = ls.Engine
	}

	// Index local databases, objects, and routines for natural-key alignment.
	localDBByNatural := make(map[string]string)
	for srvID, dbs := range local.ExistingDatabases {
		eng := srvEngine[srvID]
		for _, db := range dbs {
			localDBByNatural[srvID+"|"+dbNameNormKey(eng, db.Name)] = db.ID
		}
	}
	localObjByNatural := make(map[string]string)
	for dbID, objs := range local.ExistingObjectsByDB {
		for _, o := range objs {
			k := strings.ToLower(dbID + "|" + o.SchemaName + "|" + o.Name)
			localObjByNatural[k] = o.ID
		}
	}
	localRtByNatural := make(map[string]string)
	for dbID, rts := range local.ExistingRoutinesByDB {
		for _, rt := range rts {
			k := strings.ToLower(dbID + "|" + rt.SchemaName + "|" + rt.Name)
			localRtByNatural[k] = rt.ID
		}
	}

	dbMap := make(map[string]string, len(p.Databases))
	for _, db := range p.Databases {
		newSrvID := remapID(srvMap, db.ServerID)
		if newSrvID == db.ServerID {
			continue
		}
		eng := srvEngine[newSrvID]
		nKey := dbNameNormKey(eng, db.Name)
		if existingID, ok := localDBByNatural[newSrvID+"|"+nKey]; ok && existingID != "" {
			dbMap[db.ID] = existingID
		} else {
			dbMap[db.ID] = deterministicRemapID("db", newSrvID+"|"+nKey)
		}
	}

	objMap := make(map[string]string, len(p.Objects))
	for _, o := range p.Objects {
		newDBID := remapID(dbMap, o.DatabaseID)
		if newDBID == o.DatabaseID {
			continue
		}
		k := strings.ToLower(newDBID + "|" + o.SchemaName + "|" + o.Name)
		if existingID, ok := localObjByNatural[k]; ok && existingID != "" {
			objMap[o.ID] = existingID
		} else {
			objMap[o.ID] = deterministicRemapID("obj", k)
		}
	}

	rtMap := make(map[string]string, len(p.Routines))
	for _, rt := range p.Routines {
		newDBID := remapID(dbMap, rt.DatabaseID)
		if newDBID == rt.DatabaseID {
			continue
		}
		k := strings.ToLower(newDBID + "|" + rt.SchemaName + "|" + rt.Name)
		if existingID, ok := localRtByNatural[k]; ok && existingID != "" {
			rtMap[rt.ID] = existingID
		} else {
			rtMap[rt.ID] = deterministicRemapID("rt", k)
		}
	}

	linkMap := make(map[string]string, len(p.Links))
	for _, lnk := range p.Links {
		newSrv := remapID(srvMap, lnk.SourceServerID)
		newDB := remapOptional(dbMap, lnk.SourceDatabaseID)
		if newSrv != lnk.SourceServerID || newDB != lnk.SourceDatabaseID {
			linkMap[lnk.ID] = deterministicRemapID("lnk", newSrv+"|"+newDB+"|"+lnk.ID)
		}
	}

	out := p

	out.Servers = make([]storage.ServerRecord, len(p.Servers))
	for i, s := range p.Servers {
		s.ID = remapID(srvMap, s.ID)
		out.Servers[i] = s
	}

	out.Databases = make([]storage.DatabaseRecord, len(p.Databases))
	for i, db := range p.Databases {
		db.ID = remapID(dbMap, db.ID)
		db.ServerID = remapID(srvMap, db.ServerID)
		out.Databases[i] = db
	}

	out.Objects = make([]storage.DBObjectRecord, len(p.Objects))
	for i, o := range p.Objects {
		o.ID = remapID(objMap, o.ID)
		o.DatabaseID = remapID(dbMap, o.DatabaseID)
		o.ParentObjectID = remapOptional(objMap, o.ParentObjectID)
		out.Objects[i] = o
	}

	out.Columns = make([]storage.ColumnRecord, len(p.Columns))
	for i, col := range p.Columns {
		newObjID := remapID(objMap, col.ObjectID)
		if newObjID != col.ObjectID {
			col.ObjectID = newObjID
			col.ID = deterministicRemapID("col", newObjID+"|"+strings.ToLower(col.Name))
		}
		out.Columns[i] = col
	}

	out.ForeignKeys = make([]storage.ForeignKeyRecord, len(p.ForeignKeys))
	for i, fk := range p.ForeignKeys {
		newDB := remapID(dbMap, fk.DatabaseID)
		newSrc := remapID(objMap, fk.SrcObjectID)
		newDst := remapID(objMap, fk.DstObjectID)
		if newDB != fk.DatabaseID || newSrc != fk.SrcObjectID || newDst != fk.DstObjectID {
			fk.ID = deterministicRemapID("fk", newDB+"|"+fk.ID)
			fk.DatabaseID = newDB
			fk.SrcObjectID = newSrc
			fk.DstObjectID = newDst
		}
		out.ForeignKeys[i] = fk
	}

	out.Routines = make([]storage.RoutineRecord, len(p.Routines))
	for i, rt := range p.Routines {
		rt.ID = remapID(rtMap, rt.ID)
		rt.DatabaseID = remapID(dbMap, rt.DatabaseID)
		out.Routines[i] = rt
	}

	out.Links = make([]storage.ExternalLinkRecord, len(p.Links))
	for i, lnk := range p.Links {
		lnk.ID = remapID(linkMap, lnk.ID)
		lnk.SourceServerID = remapID(srvMap, lnk.SourceServerID)
		lnk.SourceDatabaseID = remapOptional(dbMap, lnk.SourceDatabaseID)
		lnk.ResolvedServerID = remapOptional(srvMap, lnk.ResolvedServerID)
		lnk.ResolvedDatabaseID = remapOptional(dbMap, lnk.ResolvedDatabaseID)
		out.Links[i] = lnk
	}

	out.Refs = make([]storage.CodeReferenceRecord, len(p.Refs))
	for i, ref := range p.Refs {
		newSrcDB := remapID(dbMap, ref.SourceDatabaseID)
		if newSrcDB != ref.SourceDatabaseID {
			ref.ID = deterministicRemapID("ref", newSrcDB+"|"+ref.ID)
			ref.SourceDatabaseID = newSrcDB
		}
		ref.ResolvedServerID = remapOptional(srvMap, ref.ResolvedServerID)
		ref.ResolvedDatabaseID = remapOptional(dbMap, ref.ResolvedDatabaseID)
		out.Refs[i] = ref
	}

	out.ManualLinks = make([]storage.ManualLinkRecord, len(p.ManualLinks))
	for i, ml := range p.ManualLinks {
		newExt := remapOptional(linkMap, ml.ExternalLinkID)
		newSrc := remapID(srvMap, ml.SourceServerID)
		newTgt := remapID(srvMap, ml.TargetServerID)
		newTgtDB := remapOptional(dbMap, ml.TargetDatabaseID)
		if newExt != ml.ExternalLinkID || newSrc != ml.SourceServerID || newTgt != ml.TargetServerID || newTgtDB != ml.TargetDatabaseID {
			ml.ID = deterministicRemapID("ml", newSrc+"|"+newTgt+"|"+ml.ID)
			ml.ExternalLinkID = newExt
			ml.SourceServerID = newSrc
			ml.TargetServerID = newTgt
			ml.TargetDatabaseID = newTgtDB
		}
		out.ManualLinks[i] = ml
	}

	out.Annotations = make([]storage.AnnotationRecord, len(p.Annotations))
	for i, ann := range p.Annotations {
		if remappedKey, changed := remapKeyServerPrefix(ann.TargetKey, srvMap); changed {
			ann.TargetKey = remappedKey
			ann.ID = ""
		}
		out.Annotations[i] = ann
	}

	if len(p.Dependencies) > 0 {
		out.Dependencies = make([]storage.CatalogDependencyRecord, len(p.Dependencies))
		for i, dep := range p.Dependencies {
			changed := false
			if k, ok := remapKeyServerPrefix(dep.SourceKey, srvMap); ok {
				dep.SourceKey = k
				changed = true
			}
			if !strings.EqualFold(dep.TargetKind, "external") {
				if k, ok := remapKeyServerPrefix(dep.TargetKey, srvMap); ok {
					dep.TargetKey = k
					changed = true
				}
			}
			if changed {
				dep.ID = ""
			}
			out.Dependencies[i] = dep
		}
	}

	if len(p.Bookmarks) > 0 {
		out.Bookmarks = make([]storage.CatalogBookmarkRecord, len(p.Bookmarks))
		for i, bm := range p.Bookmarks {
			bm.ServerID = remapID(srvMap, bm.ServerID)
			bm.DatabaseID = remapOptional(dbMap, bm.DatabaseID)
			switch strings.ToLower(strings.TrimSpace(bm.TargetKind)) {
			case "server":
				bm.TargetID = remapID(srvMap, bm.TargetID)
			case "database":
				bm.TargetID = remapID(dbMap, bm.TargetID)
			case "object":
				bm.TargetID = remapID(objMap, bm.TargetID)
			case "routine":
				bm.TargetID = remapID(rtMap, bm.TargetID)
			}
			out.Bookmarks[i] = bm
		}
	}

	if len(p.SavedQueries) > 0 {
		out.SavedQueries = make([]storage.SavedQueryRecord, len(p.SavedQueries))
		for i, q := range p.SavedQueries {
			q.ServerID = remapID(srvMap, q.ServerID)
			q.DatabaseID = remapOptional(dbMap, q.DatabaseID)
			q.RelatedRoutineID = remapOptional(rtMap, q.RelatedRoutineID)
			out.SavedQueries[i] = q
		}
	}

	if len(p.Baselines) > 0 {
		out.Baselines = make([]storage.BaselineDetail, len(p.Baselines))
		for i, bl := range p.Baselines {
			bl.Baseline.ServerID = remapOptional(srvMap, bl.Baseline.ServerID)
			bl.Baseline.DatabaseID = remapOptional(dbMap, bl.Baseline.DatabaseID)
			out.Baselines[i] = bl
		}
	}

	if len(p.Applications) > 0 {
		out.Applications = make([]storage.ApplicationBundleEntry, len(p.Applications))
		for i, entry := range p.Applications {
			remappedAssets := make([]storage.ApplicationAssetRecord, len(entry.Assets))
			for j, asset := range entry.Assets {
				if !strings.EqualFold(asset.AssetKind, "external") {
					if remappedKey, changed := remapKeyServerPrefix(asset.AssetKey, srvMap); changed {
						asset.AssetKey = remappedKey
						asset.ID = ""
					}
				}
				remappedAssets[j] = asset
			}
			out.Applications[i] = storage.ApplicationBundleEntry{
				Application: entry.Application,
				Assets:      remappedAssets,
			}
		}
	}

	out.Presets = make([]storage.ContextPresetRecord, len(p.Presets))
	for i, pr := range p.Presets {
		pr.SelectionJSON = remapPresetSelectionJSON(pr.SelectionJSON, srvMap, dbMap, objMap, rtMap, linkMap)
		out.Presets[i] = pr
	}

	if len(p.ScanTimestamps) > 0 {
		scanTS := make(map[string]string, len(p.ScanTimestamps))
		for srvID, ts := range p.ScanTimestamps {
			target := remapID(srvMap, srvID)
			if prev, ok := scanTS[target]; !ok || (ts != "" && isOlderTimestamp(prev, ts)) {
				scanTS[target] = ts
			}
		}
		out.ScanTimestamps = scanTS
	}

	return out
}

func remapPresetSelectionJSON(raw string, srvMap, dbMap, objMap, rtMap, linkMap map[string]string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return raw
	}
	remapField := func(field string, m map[string]string) bool {
		arr, ok := doc[field].([]any)
		if !ok || len(arr) == 0 || len(m) == 0 {
			return false
		}
		changed := false
		out := make([]string, len(arr))
		for i, v := range arr {
			s, _ := v.(string)
			mapped := remapID(m, s)
			if mapped != s {
				changed = true
			}
			out[i] = mapped
		}
		if changed {
			doc[field] = out
		}
		return changed
	}

	changed := false
	changed = remapField("server_ids", srvMap) || changed
	changed = remapField("database_ids", dbMap) || changed
	changed = remapField("object_ids", objMap) || changed
	changed = remapField("objects", objMap) || changed
	changed = remapField("routine_ids", rtMap) || changed
	changed = remapField("link_ids", linkMap) || changed
	if !changed {
		return raw
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return raw
	}
	return string(encoded)
}

func combineAnnotationNotes(localNotes, incomingNotes, author, timestamp string) string {
	localTrim := strings.TrimSpace(localNotes)
	inTrim := strings.TrimSpace(incomingNotes)
	if inTrim == "" {
		return localNotes
	}
	if localTrim == "" {
		return incomingNotes
	}
	if strings.EqualFold(localTrim, inTrim) || strings.Contains(localTrim, inTrim) {
		return localNotes
	}

	dateStr := strings.TrimSpace(timestamp)
	if t, ok := parseTimestamp(dateStr); ok {
		dateStr = t.Format("2006-01-02")
	} else if len(dateStr) > 10 {
		dateStr = dateStr[:10]
	}

	who := strings.TrimSpace(author)
	var header string
	switch {
	case who != "" && dateStr != "":
		header = fmt.Sprintf("--- [%s · %s] ---", who, dateStr)
	case who != "":
		header = fmt.Sprintf("--- [%s] ---", who)
	case dateStr != "":
		header = fmt.Sprintf("--- [%s] ---", dateStr)
	default:
		header = "--- [Importado] ---"
	}

	return localTrim + "\n\n" + header + "\n" + inTrim
}

func mergeBookmarkRecords(existing, incoming storage.CatalogBookmarkRecord, author string) storage.CatalogBookmarkRecord {
	merged := existing
	if incoming.IsFavorite {
		merged.IsFavorite = true
	}
	if strings.TrimSpace(merged.Label) == "" {
		merged.Label = incoming.Label
	}
	if strings.TrimSpace(merged.GroupName) == "" {
		merged.GroupName = incoming.GroupName
	}
	if strings.TrimSpace(merged.RecommendedAccount) == "" {
		merged.RecommendedAccount = incoming.RecommendedAccount
	}

	seen := make(map[string]struct{}, len(existing.Tags)+len(incoming.Tags))
	tags := make([]string, 0, len(existing.Tags)+len(incoming.Tags))
	for _, t := range append(append([]string(nil), existing.Tags...), incoming.Tags...) {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" {
			continue
		}
		k := strings.ToLower(trimmed)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		tags = append(tags, trimmed)
	}
	merged.Tags = tags
	merged.Notes = combineAnnotationNotes(existing.Notes, incoming.Notes, author, incoming.UpdatedAt)
	return merged
}
