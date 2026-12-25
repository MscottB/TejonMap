package bundle

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ApplyImport merges a previewed Bundle into store according to policy using default
// annotation combine behavior and suggested server matching.
func ApplyImport(ctx context.Context, store *storage.Store, preview ImportPreview, bundle *Bundle, policy ConflictPolicy) error {
	return ApplyImportWithOptions(ctx, store, preview, bundle, ApplyOptions{
		Policy:             policy,
		AnnotationStrategy: AnnotationStrategyCombine,
	})
}

// ApplyImportWithOptions merges a previewed Bundle into store atomically, supporting
// server ID remapping, non-destructive annotation combining, bookmarks, and read-only validated saved queries.
func ApplyImportWithOptions(ctx context.Context, store *storage.Store, preview ImportPreview, bnd *Bundle, opts ApplyOptions) error {
	if store == nil {
		return errors.New("store must not be nil")
	}
	if preview.Status == "no_changes" {
		return nil
	}
	if bnd == nil || bnd.Payload == nil {
		return errors.New("bundle payload must not be nil")
	}

	policy := opts.Policy
	if policy == "" {
		policy = ConflictRejectDowngrade
	}
	switch policy {
	case ConflictRejectDowngrade, ConflictKeepNewer, ConflictForceOverwrite:
	default:
		return fmt.Errorf("unsupported conflict policy %q", policy)
	}

	annStrategy := normalizeAnnotationStrategy(opts.AnnotationStrategy)
	switch annStrategy {
	case AnnotationStrategyCombine, AnnotationStrategyKeepNewer, AnnotationStrategyOverwrite:
	default:
		return fmt.Errorf("unsupported annotation strategy %q", opts.AnnotationStrategy)
	}
	if policy == ConflictForceOverwrite {
		annStrategy = AnnotationStrategyOverwrite
	}

	if (preview.Status == "downgrade_blocked" || len(preview.Conflicts) > 0) && policy == ConflictRejectDowngrade {
		reason := preview.BlockedReason
		if reason == "" {
			reason = "downgrade conflict detected"
		}
		return fmt.Errorf("bundle import blocked: %s", reason)
	}

	skippedServers := make(map[string]bool)
	skippedAnnotations := make(map[string]bool)
	skippedDeps := make(map[string]bool)
	if policy == ConflictKeepNewer {
		for _, c := range preview.Conflicts {
			switch c.EntityKind {
			case "server":
				skippedServers[c.TargetKey] = true
			case "annotation":
				skippedAnnotations[strings.ToLower(c.TargetKey)] = true
			case "dependency":
				skippedDeps[strings.ToLower(c.TargetKey)] = true
			}
		}
	}

	return store.ApplyBundleTx(ctx, func(txStore *storage.Store) error {
		localInTx, err := loadTxLocalState(ctx, txStore)
		if err != nil {
			return err
		}
		effectiveMapping := resolveEffectiveServerMapping(opts.ServerMapping, preview.ServerMatches)
		if err := ValidateServerMapping(effectiveMapping); err != nil {
			return err
		}
		p := RemapPayload(*bnd.Payload, effectiveMapping, localInTx)

		dbsByServer := make(map[string][]storage.DatabaseRecord)
		dbServerMap := make(map[string]string)
		for _, db := range p.Databases {
			dbsByServer[db.ServerID] = append(dbsByServer[db.ServerID], db)
			dbServerMap[db.ID] = db.ServerID
		}

		serverLinksByServer := make(map[string][]storage.ExternalLinkRecord)
		dbLinksByDB := make(map[string][]storage.ExternalLinkRecord)
		for _, lnk := range p.Links {
			if lnk.SourceDatabaseID == "" {
				serverLinksByServer[lnk.SourceServerID] = append(serverLinksByServer[lnk.SourceServerID], lnk)
			} else {
				dbLinksByDB[lnk.SourceDatabaseID] = append(dbLinksByDB[lnk.SourceDatabaseID], lnk)
			}
		}

		anonymizedPreserveLocal := p.AnonymizedHosts && policy != ConflictForceOverwrite
		localDBHasScan := make(map[string]bool)
		serverHasLocalScan := make(map[string]bool)
		if anonymizedPreserveLocal {
			for _, db := range p.Databases {
				hasScan, err := txStore.HasDatabaseCatalog(ctx, db.ID)
				if err != nil {
					return err
				}
				if hasScan {
					localDBHasScan[db.ID] = true
					serverHasLocalScan[db.ServerID] = true
				}
			}
			for _, obj := range p.Objects {
				if localDBHasScan[obj.DatabaseID] {
					continue
				}
				hasScan, err := txStore.HasDatabaseCatalog(ctx, obj.DatabaseID)
				if err != nil {
					return err
				}
				if hasScan {
					localDBHasScan[obj.DatabaseID] = true
					if srvID := dbServerMap[obj.DatabaseID]; srvID != "" {
						serverHasLocalScan[srvID] = true
					}
				}
			}
		}

		prevDBByID := make(map[string]storage.DatabaseRecord)
		for _, list := range localInTx.ExistingDatabases {
			for _, prevDB := range list {
				prevDBByID[prevDB.ID] = prevDB
			}
		}

		objsByDB := make(map[string][]storage.DBObjectRecord)
		objDBMap := make(map[string]string, len(p.Objects))
		dbIDSet := make(map[string]bool)
		dbAccessibleMap := make(map[string]bool, len(p.Databases))
		for _, db := range p.Databases {
			dbIDSet[db.ID] = true
			dbAccessibleMap[db.ID] = db.Accessible
		}
		for _, obj := range p.Objects {
			objsByDB[obj.DatabaseID] = append(objsByDB[obj.DatabaseID], obj)
			objDBMap[obj.ID] = obj.DatabaseID
			dbIDSet[obj.DatabaseID] = true
		}
		colsByDB := make(map[string][]storage.ColumnRecord)
		for _, col := range p.Columns {
			if dbID := objDBMap[col.ObjectID]; dbID != "" {
				colsByDB[dbID] = append(colsByDB[dbID], col)
			}
		}
		fksByDB := make(map[string][]storage.ForeignKeyRecord)
		for _, fk := range p.ForeignKeys {
			dbID := fk.DatabaseID
			if dbID == "" {
				dbID = objDBMap[fk.SrcObjectID]
			}
			if dbID != "" {
				fksByDB[dbID] = append(fksByDB[dbID], fk)
				dbIDSet[dbID] = true
			}
		}
		rtsByDB := make(map[string][]storage.RoutineRecord)
		for _, rt := range p.Routines {
			rtsByDB[rt.DatabaseID] = append(rtsByDB[rt.DatabaseID], rt)
			dbIDSet[rt.DatabaseID] = true
		}
		refsByDB := make(map[string][]storage.CodeReferenceRecord)
		for _, ref := range p.Refs {
			refsByDB[ref.SourceDatabaseID] = append(refsByDB[ref.SourceDatabaseID], ref)
			dbIDSet[ref.SourceDatabaseID] = true
		}
		for dbID := range dbLinksByDB {
			dbIDSet[dbID] = true
		}

		for _, srv := range p.Servers {
			if skippedServers[srv.ID] {
				continue
			}
			bundleScanTS := srv.LastScannedAt
			if ts := p.ScanTimestamps[srv.ID]; ts != "" {
				bundleScanTS = ts
			}

			existingSrv, err := txStore.GetServer(ctx, srv.ID)
			switch {
			case err == nil:
				merged := existingSrv
				if merged.Name == "" && srv.Name != "" {
					merged.Name = srv.Name
				}
				if srv.EngineVersion != "" {
					merged.EngineVersion = srv.EngineVersion
				}
				if srv.EngineMajorVersion != 0 {
					merged.EngineMajorVersion = srv.EngineMajorVersion
				}
				if srv.EngineEdition != "" {
					merged.EngineEdition = srv.EngineEdition
				}
				if bundleScanTS != "" && !(anonymizedPreserveLocal && serverHasLocalScan[srv.ID]) {
					merged.LastScannedAt = bundleScanTS
				}
				srv = merged
			case errors.Is(err, sql.ErrNoRows):
				srv.SavePassword = false
				clearServerOverrideFields(&srv)
				srv.LastAuditStatus = storage.AuditNone
				srv.LastAuditJSON = ""
				if bundleScanTS != "" {
					srv.LastScannedAt = bundleScanTS
				}
			default:
				return fmt.Errorf("lookup server %s: %w", srv.ID, err)
			}

			if err := txStore.UpsertServer(ctx, srv); err != nil {
				return fmt.Errorf("apply server %s: %w", srv.ID, err)
			}
			serverDBs := make([]storage.DatabaseRecord, 0, len(dbsByServer[srv.ID]))
			for _, db := range dbsByServer[srv.ID] {
				prevDB, hasPrev := prevDBByID[db.ID]
				if hasPrev {
					localObjCount := len(localInTx.ExistingObjectsByDB[db.ID])
					localRtCount := len(localInTx.ExistingRoutinesByDB[db.ID])
					hasLocal := localObjCount > 0 || localRtCount > 0
					preserveLocalCatalog := hasLocal && ((anonymizedPreserveLocal && localDBHasScan[db.ID]) || !db.Accessible || (len(objsByDB[db.ID]) == 0 && len(rtsByDB[db.ID]) == 0))
					if preserveLocalCatalog {
						db.State = prevDB.State
						db.Accessible = prevDB.Accessible
						db.Owner = prevDB.Owner
						db.Collation = prevDB.Collation
						db.SizeMB = prevDB.SizeMB
						db.MetadataJSON = prevDB.MetadataJSON
						db.LastSeenAt = prevDB.LastSeenAt
					} else {
						if db.State == "" {
							db.State = prevDB.State
						}
						if db.Owner == "" {
							db.Owner = prevDB.Owner
						}
						if db.Collation == "" {
							db.Collation = prevDB.Collation
						}
						if db.SizeMB <= 0 {
							db.SizeMB = prevDB.SizeMB
						}
						db.MetadataJSON = mergeDatabaseMetadataJSON(prevDB.MetadataJSON, db.MetadataJSON, prevDB.SizeMB, db.SizeMB)
						if db.LastSeenAt == "" {
							db.LastSeenAt = prevDB.LastSeenAt
						}
					}
				}
				serverDBs = append(serverDBs, db)
			}
			serverLinks := serverLinksByServer[srv.ID]
			linksFailed := anonymizedPreserveLocal && serverHasLocalScan[srv.ID]
			jobStepsFailed := false
			if policy != ConflictForceOverwrite && !linksFailed {
				if len(serverLinks) == 0 {
					linksFailed = true
				} else {
					hasIncomingJob := false
					hasIncomingNonJob := false
					seenLinkIDs := make(map[string]bool, len(serverLinks))
					for _, lnk := range serverLinks {
						seenLinkIDs[lnk.ID] = true
						if lnk.LinkType == "job_step" {
							hasIncomingJob = true
						} else {
							hasIncomingNonJob = true
						}
					}
					if !hasIncomingJob {
						jobStepsFailed = true
					}
					if !hasIncomingNonJob {
						for _, ex := range localInTx.ExistingServerLinksByServer[srv.ID] {
							if ex.SourceDatabaseID != "" || ex.LinkType == "job_step" || seenLinkIDs[ex.ID] {
								continue
							}
							serverLinks = append(serverLinks, ex)
							seenLinkIDs[ex.ID] = true
						}
					}
				}
			}
			if len(serverDBs) > 0 || (len(serverLinks) > 0 && !linksFailed) {
				if err := txStore.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
					Databases:             serverDBs,
					ExternalLinks:         serverLinks,
					ScannedAt:             srv.LastScannedAt,
					LinksFailed:           linksFailed,
					JobStepsFailed:        jobStepsFailed,
					SessionsFailed:        true,
					PreserveSecurity:      true,
					PruneMissingDatabases: false,
				}); err != nil {
					return fmt.Errorf("apply server meta %s: %w", srv.ID, err)
				}
			}
		}

		dbIDs := make([]string, 0, len(dbIDSet))
		for dbID := range dbIDSet {
			if dbID != "" {
				dbIDs = append(dbIDs, dbID)
			}
		}
		sort.Strings(dbIDs)

		for _, dbID := range dbIDs {
			srvID := dbServerMap[dbID]
			if skippedServers[srvID] {
				continue
			}
			if anonymizedPreserveLocal {
				hasScan := localDBHasScan[dbID]
				if !hasScan {
					hasScan, err = txStore.HasDatabaseCatalog(ctx, dbID)
					if err != nil {
						return err
					}
				}
				if hasScan {
					continue
				}
			}
			localObjCount := len(localInTx.ExistingObjectsByDB[dbID])
			localRtCount := len(localInTx.ExistingRoutinesByDB[dbID])
			hasLocalCatalog := localObjCount > 0 || localRtCount > 0
			incomingAccessible, hasDBRecord := dbAccessibleMap[dbID]
			if hasDBRecord && !incomingAccessible && hasLocalCatalog {
				continue
			}
			incomingHasObjs := len(objsByDB[dbID]) > 0
			incomingHasRts := len(rtsByDB[dbID]) > 0
			incomingHasLinks := len(dbLinksByDB[dbID]) > 0
			if !incomingHasObjs && !incomingHasRts && !incomingHasLinks && hasLocalCatalog {
				continue
			}
			preserveObjects := !incomingHasObjs && localObjCount > 0
			routinesFailed := !incomingHasRts && localRtCount > 0
			linksFailed := !incomingHasLinks
			if preserveObjects && routinesFailed && linksFailed {
				continue
			}
			snap := storage.DatabaseSnapshot{
				ServerID:         srvID,
				Objects:          objsByDB[dbID],
				Columns:          colsByDB[dbID],
				ForeignKeys:      fksByDB[dbID],
				Routines:         rtsByDB[dbID],
				ExternalLinks:    dbLinksByDB[dbID],
				CodeReferences:   refsByDB[dbID],
				PreserveObjects:  preserveObjects,
				RoutinesFailed:   routinesFailed,
				LinksFailed:      linksFailed,
				PreserveSecurity: true,
			}
			if err := txStore.ReplaceDatabaseSnapshot(ctx, dbID, snap); err != nil {
				return fmt.Errorf("apply database snapshot %s: %w", dbID, err)
			}
		}

		for _, ml := range p.ManualLinks {
			if skippedServers[ml.SourceServerID] || skippedServers[ml.TargetServerID] {
				continue
			}
			if err := txStore.SaveManualLink(ctx, ml); err != nil {
				return fmt.Errorf("apply manual link %s: %w", ml.ID, err)
			}
		}

		for _, preset := range p.Presets {
			if err := txStore.SaveContextPreset(ctx, preset); err != nil {
				return fmt.Errorf("apply context preset %s: %w", preset.ID, err)
			}
		}

		for _, ann := range p.Annotations {
			key := strings.ToLower(ann.TargetKind + ":" + ann.TargetKey)
			if skippedAnnotations[key] && annStrategy == AnnotationStrategyKeepNewer {
				continue
			}
			existing, found, err := txStore.GetAnnotation(ctx, ann.TargetKind, ann.TargetKey)
			if err != nil {
				return fmt.Errorf("lookup annotation %s:%s: %w", ann.TargetKind, ann.TargetKey, err)
			}
			if found {
				if existing.Source != "ai_draft" && ann.Source == "ai_draft" && policy != ConflictForceOverwrite {
					continue
				}
				if annStrategy == AnnotationStrategyCombine && existing.Source != "ai_draft" && ann.Source != "ai_draft" {
					ann.Notes = combineAnnotationNotes(existing.Notes, ann.Notes, bnd.ExportedBy, ann.UpdatedAt)
				}
			}
			if _, err := txStore.UpsertAnnotation(ctx, ann); err != nil {
				return fmt.Errorf("apply annotation %s:%s: %w", ann.TargetKind, ann.TargetKey, err)
			}
		}

		for _, dep := range p.Dependencies {
			conflictKey := strings.ToLower(dep.SourceKind + ":" + dep.SourceKey + "->" + dep.TargetKey)
			if skippedDeps[conflictKey] {
				continue
			}
			if policy != ConflictForceOverwrite {
				existing, found, err := txStore.GetCatalogDependency(ctx, dep.SourceKind, dep.SourceKey, dep.TargetKind, dep.TargetKey)
				if err != nil {
					return fmt.Errorf("lookup dependency %s->%s: %w", dep.SourceKey, dep.TargetKey, err)
				}
				if found {
					isBundleAI := dep.Source == "ai" || dep.Source == "ai_draft"
					isLocalHuman := existing.Source != "ai" && existing.Source != "ai_draft"
					if isLocalHuman && isBundleAI {
						continue
					}
					if strings.TrimSpace(dep.Notes) == "" {
						dep.Notes = existing.Notes
					} else if annStrategy == AnnotationStrategyCombine && strings.TrimSpace(existing.Notes) != "" {
						dep.Notes = combineAnnotationNotes(existing.Notes, dep.Notes, bnd.ExportedBy, dep.UpdatedAt)
					} else if annStrategy == AnnotationStrategyKeepNewer && strings.TrimSpace(existing.Notes) != "" && existing.UpdatedAt != "" && dep.UpdatedAt != "" && isOlderTimestamp(dep.UpdatedAt, existing.UpdatedAt) {
						dep.Notes = existing.Notes
					}
				}
			}
			if _, err := txStore.UpsertCatalogDependency(ctx, dep); err != nil {
				return fmt.Errorf("apply dependency %s->%s: %w", dep.SourceKey, dep.TargetKey, err)
			}
		}

		allDBs, err := txStore.ListAllDatabases(ctx)
		if err != nil {
			return fmt.Errorf("list post-merge databases: %w", err)
		}
		validDBs := make(map[string]bool, len(allDBs))
		for _, db := range allDBs {
			validDBs[db.ID] = true
		}
		allSrvs, err := txStore.ListServers(ctx)
		if err != nil {
			return fmt.Errorf("list post-merge servers: %w", err)
		}
		srvEngines := make(map[string]storage.EngineKind, len(allSrvs))
		for _, srv := range allSrvs {
			srvEngines[srv.ID] = srv.Engine
		}

		existingBMs, err := txStore.ListCatalogBookmarks(ctx)
		if err != nil {
			return fmt.Errorf("list bookmarks in tx: %w", err)
		}
		bmMap := make(map[string]storage.CatalogBookmarkRecord, len(existingBMs))
		for _, bm := range existingBMs {
			bmMap[strings.ToLower(bm.TargetKind+"|"+bm.TargetID)] = bm
		}
		for _, bm := range p.Bookmarks {
			if _, srvOK := srvEngines[bm.ServerID]; !srvOK {
				continue
			}
			if bm.DatabaseID != "" && !validDBs[bm.DatabaseID] {
				bm.DatabaseID = ""
			}
			k := strings.ToLower(strings.TrimSpace(bm.TargetKind) + "|" + strings.TrimSpace(bm.TargetID))
			if cur, found := bmMap[k]; found {
				bm = mergeBookmarkRecords(cur, bm, bnd.ExportedBy)
			}
			savedBM, err := txStore.UpsertCatalogBookmark(ctx, bm)
			if err != nil {
				return fmt.Errorf("apply bookmark %s: %w", k, err)
			}
			bmMap[k] = savedBM
		}

		existingSQs, err := txStore.ListSavedQueries(ctx)
		if err != nil {
			return fmt.Errorf("list saved queries in tx: %w", err)
		}
		sqByID := make(map[string]storage.SavedQueryRecord, len(existingSQs))
		sqSigs := make(map[string]bool, len(existingSQs))
		for _, sq := range existingSQs {
			sqByID[sq.ID] = sq
			sqSigs[savedQuerySignature(sq)] = true
		}
		for _, q := range p.SavedQueries {
			engine, srvOK := srvEngines[q.ServerID]
			if !srvOK {
				continue
			}
			if err := scanner.ValidateReadOnlyQueryForEngine(engine, q.SQLText); err != nil {
				return fmt.Errorf("bundle saved query %q failed read-only validation: %w", q.Title, err)
			}
			if q.DatabaseID != "" && !validDBs[q.DatabaseID] {
				q.DatabaseID = ""
			}
			sig := savedQuerySignature(q)
			if sqSigs[sig] {
				continue
			}
			if cur, taken := sqByID[q.ID]; taken && cur.ServerID != q.ServerID {
				q.ID = uuid.NewString()
			}
			savedQ, err := txStore.SaveSavedQuery(ctx, q)
			if err != nil {
				return fmt.Errorf("apply saved query %q: %w", q.Title, err)
			}
			sqByID[savedQ.ID] = savedQ
			sqSigs[sig] = true
		}

		for _, bl := range p.Baselines {
			contentHash := strings.TrimSpace(bl.Baseline.ContentHash)
			if contentHash != "" {
				exists, err := txStore.HasBaselineWithContentHash(ctx, contentHash)
				if err != nil {
					return fmt.Errorf("check baseline hash %s: %w", contentHash, err)
				}
				if exists {
					// Deduplicate by SHA-256: never overwrite or duplicate local baselines.
					continue
				}
			}
			rec := bl.Baseline
			rec.ID = uuid.NewString()
			if rec.ServerID != "" {
				if _, ok := srvEngines[rec.ServerID]; !ok {
					rec.ServerID = ""
				}
			}
			if rec.DatabaseID != "" && !validDBs[rec.DatabaseID] {
				rec.DatabaseID = ""
			}
			if _, err := txStore.CreateBaseline(ctx, rec, bl.Payload); err != nil {
				return fmt.Errorf("apply baseline %q: %w", rec.Label, err)
			}
		}

		for _, entry := range p.Applications {
			inApp := entry.Application
			slug := storage.NormalizeApplicationSlug(inApp.Name)
			if slug == "" {
				slug = storage.NormalizeApplicationSlug(inApp.Slug)
			}
			if slug == "" {
				continue
			}
			inApp.Slug = slug
			existingApp, found, err := txStore.FindApplicationMatch(ctx, inApp.Name, slug)
			if err != nil {
				return fmt.Errorf("lookup application %q: %w", inApp.Name, err)
			}
			targetApp := inApp
			if found {
				if policy == ConflictForceOverwrite {
					targetApp.ID = existingApp.ID
					targetApp.CreatedAt = existingApp.CreatedAt
				} else {
					targetApp = existingApp
					if targetApp.Slug != slug {
						if _, slugTaken, sErr := txStore.GetApplicationBySlug(ctx, slug); sErr == nil && !slugTaken {
							targetApp.Slug = slug
						}
					}
					if strings.TrimSpace(targetApp.Owner) == "" {
						targetApp.Owner = inApp.Owner
					}
					if strings.TrimSpace(targetApp.RepoURL) == "" {
						targetApp.RepoURL = inApp.RepoURL
					}
					if strings.TrimSpace(targetApp.Environment) == "" {
						targetApp.Environment = inApp.Environment
					}
					targetApp.Tags = append(append([]string(nil), existingApp.Tags...), inApp.Tags...)
					targetApp.Notes = combineAnnotationNotes(existingApp.Notes, inApp.Notes, bnd.ExportedBy, inApp.UpdatedAt)
				}
			} else {
				targetApp.ID = ""
			}
			savedApp, err := txStore.SaveApplication(ctx, targetApp)
			if err != nil {
				return fmt.Errorf("apply application %q: %w", inApp.Name, err)
			}
			if len(entry.Assets) > 0 {
				var existingAssetsByKey map[string]storage.ApplicationAssetRecord
				if policy != ConflictForceOverwrite {
					existingList, err := txStore.ListApplicationAssets(ctx, savedApp.ID)
					if err != nil {
						return fmt.Errorf("list existing assets for application %q: %w", savedApp.Name, err)
					}
					existingAssetsByKey = make(map[string]storage.ApplicationAssetRecord, len(existingList))
					for _, ex := range existingList {
						k := strings.ToLower(strings.TrimSpace(ex.AssetKind) + "|" + strings.TrimSpace(ex.AssetKey))
						existingAssetsByKey[k] = ex
					}
				}
				batch := make([]storage.ApplicationAssetRecord, 0, len(entry.Assets))
				for _, a := range entry.Assets {
					a.ID = ""
					a.ApplicationID = savedApp.ID
					if policy != ConflictForceOverwrite && existingAssetsByKey != nil {
						k := strings.ToLower(strings.TrimSpace(a.AssetKind) + "|" + strings.TrimSpace(a.AssetKey))
						if ex, ok := existingAssetsByKey[k]; ok {
							if strings.TrimSpace(ex.DisplayName) != "" {
								a.DisplayName = ex.DisplayName
							}
							if strings.TrimSpace(ex.UsageRole) != "" {
								a.UsageRole = ex.UsageRole
							}
							a.Notes = combineAnnotationNotes(ex.Notes, a.Notes, bnd.ExportedBy, a.UpdatedAt)
						}
					}
					batch = append(batch, a)
				}
				if _, err := txStore.UpsertApplicationAssetsBatch(ctx, savedApp.ID, batch); err != nil {
					return fmt.Errorf("apply assets for application %q: %w", savedApp.Name, err)
				}
			}
		}

		summaryBytes, err := json.Marshal(preview.DiffSummary)
		if err != nil {
			return fmt.Errorf("marshal diff summary: %w", err)
		}
		if err := txStore.RecordBundleImport(ctx, storage.BundleImportRecord{
			BundleID:      bnd.BundleID,
			ContentSHA256: bnd.ContentSHA256,
			ExportedAt:    bnd.ExportedAt,
			ExportedBy:    bnd.ExportedBy,
			SummaryJSON:   string(summaryBytes),
		}); err != nil {
			return fmt.Errorf("record bundle import: %w", err)
		}

		return nil
	})
}

func mergeDatabaseMetadataJSON(localJSON, incomingJSON string, prevSizeMB, incomingSizeMB float64) string {
	var localMap map[string]any
	var incomingMap map[string]any
	hasLocal := strings.TrimSpace(localJSON) != "" && json.Unmarshal([]byte(localJSON), &localMap) == nil
	hasIncoming := strings.TrimSpace(incomingJSON) != "" && json.Unmarshal([]byte(incomingJSON), &incomingMap) == nil
	switch {
	case !hasLocal && !hasIncoming:
		if strings.TrimSpace(incomingJSON) != "" {
			return incomingJSON
		}
		return localJSON
	case !hasIncoming:
		return localJSON
	case !hasLocal:
		return incomingJSON
	}
	merged := make(map[string]any, len(incomingMap)+len(localMap))
	for k, v := range incomingMap {
		merged[k] = v
	}
	localUnmeasured, _ := localMap["size_measured"].(bool)
	_, hasLocalMeasured := localMap["size_measured"]
	incomingMeasured, _ := incomingMap["size_measured"].(bool)
	upgradeSizeMeasured := hasLocalMeasured && !localUnmeasured && prevSizeMB <= 0 && (incomingSizeMB > 0 || incomingMeasured)
	for k, v := range localMap {
		if k == "size_measured" && upgradeSizeMeasured {
			continue
		}
		merged[k] = v
	}
	if upgradeSizeMeasured {
		merged["size_measured"] = true
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return localJSON
	}
	return string(raw)
}

func loadTxLocalState(ctx context.Context, txStore *storage.Store) (LocalState, error) {
	srvs, err := txStore.ListServers(ctx)
	if err != nil {
		return LocalState{}, err
	}
	existingServers := make(map[string]storage.ServerRecord, len(srvs))
	existingServerLinks := make(map[string][]storage.ExternalLinkRecord, len(srvs))
	for _, srv := range srvs {
		existingServers[srv.ID] = srv
		links, lErr := txStore.ListExternalLinks(ctx, srv.ID)
		if lErr != nil {
			return LocalState{}, lErr
		}
		for _, lnk := range links {
			if lnk.SourceDatabaseID == "" {
				existingServerLinks[srv.ID] = append(existingServerLinks[srv.ID], lnk)
			}
		}
	}
	dbs, err := txStore.ListAllDatabases(ctx)
	if err != nil {
		return LocalState{}, err
	}
	existingDBs := make(map[string][]storage.DatabaseRecord)
	existingObjsByDB := make(map[string][]storage.DBObjectRecord)
	existingRtsByDB := make(map[string][]storage.RoutineRecord)
	for _, db := range dbs {
		existingDBs[db.ServerID] = append(existingDBs[db.ServerID], db)
		objs, err := txStore.ListDBObjects(ctx, db.ID)
		if err != nil {
			return LocalState{}, err
		}
		existingObjsByDB[db.ID] = objs
		rts, err := txStore.ListRoutines(ctx, db.ID)
		if err != nil {
			return LocalState{}, err
		}
		existingRtsByDB[db.ID] = rts
	}
	return LocalState{
		ExistingServers:             existingServers,
		ExistingServerLinksByServer: existingServerLinks,
		ExistingDatabases:           existingDBs,
		ExistingObjectsByDB:         existingObjsByDB,
		ExistingRoutinesByDB:        existingRtsByDB,
	}, nil
}
