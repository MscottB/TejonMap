package app

import (
	"context"
	"errors"
	"strings"

	"tejonmap/internal/rag"
	"tejonmap/internal/storage"
)

// ListCatalogBookmarks returns catalog bookmarks filtered by target kind, group, tag, favorites, and search query.
func (s *Service) ListCatalogBookmarks(
	targetKind string,
	groupName string,
	tag string,
	onlyFavorites bool,
	search string,
) ([]storage.CatalogBookmarkRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	all, err := s.activeStore().ListCatalogBookmarks(s.baseContext())
	if err != nil {
		return nil, err
	}

	kindF := strings.ToLower(strings.TrimSpace(targetKind))
	grpF := strings.ToLower(strings.TrimSpace(groupName))
	tagF := strings.ToLower(strings.TrimSpace(tag))
	qF := strings.ToLower(strings.TrimSpace(search))

	out := make([]storage.CatalogBookmarkRecord, 0, len(all))
	for _, bm := range all {
		if kindF != "" && strings.ToLower(bm.TargetKind) != kindF {
			continue
		}
		if grpF != "" && strings.ToLower(strings.TrimSpace(bm.GroupName)) != grpF {
			continue
		}
		if onlyFavorites && !bm.IsFavorite {
			continue
		}
		if tagF != "" && !hasTagCI(bm.Tags, tagF) {
			continue
		}
		if qF != "" && !matchesBookmarkSearch(bm, qF) {
			continue
		}
		out = append(out, bm)
	}
	s.enrichBookmarkStorage(s.baseContext(), out)
	return out, nil
}

// UpsertCatalogBookmark saves or updates favorite status, group, tags, recommended account, and notes on a routine/object.
func (s *Service) UpsertCatalogBookmark(rec storage.CatalogBookmarkRecord) (storage.CatalogBookmarkRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.CatalogBookmarkRecord{}, err
	}
	rec.TargetKind = strings.ToLower(strings.TrimSpace(rec.TargetKind))
	rec.TargetID = strings.TrimSpace(rec.TargetID)
	rec.ServerID = strings.TrimSpace(rec.ServerID)
	if rec.TargetKind == "" || rec.TargetID == "" {
		return storage.CatalogBookmarkRecord{}, errors.New("target_kind and target_id are required")
	}
	if rec.ServerID == "" {
		return storage.CatalogBookmarkRecord{}, errors.New("server_id is required")
	}
	ctx := s.baseContext()
	saved, err := s.activeStore().UpsertCatalogBookmark(ctx, rec)
	if err != nil {
		return storage.CatalogBookmarkRecord{}, err
	}
	s.invalidateLogbookCache()
	enriched := []storage.CatalogBookmarkRecord{saved}
	s.enrichBookmarkStorage(ctx, enriched)
	return enriched[0], nil
}

func (s *Service) enrichBookmarkStorage(ctx context.Context, items []storage.CatalogBookmarkRecord) {
	if len(items) == 0 {
		return
	}
	needServers := false
	needDBs := false
	objIDs := make([]string, 0)
	for _, bm := range items {
		switch strings.ToLower(bm.TargetKind) {
		case "server":
			needServers = true
			needDBs = true
		case "database":
			needDBs = true
		case "object":
			if strings.TrimSpace(bm.TargetID) != "" {
				objIDs = append(objIDs, bm.TargetID)
			}
		}
	}
	if !needDBs && len(objIDs) == 0 {
		return
	}

	st := s.activeStore()
	dbByID := map[string]storage.DatabaseRecord{}
	type srvTotals struct {
		size, data, index, log, free float64
	}
	totalsBySrv := map[string]*srvTotals{}
	if needDBs {
		srvEngineByID := map[string]storage.EngineKind{}
		if needServers {
			if servers, err := st.ListServers(ctx); err == nil {
				for _, srv := range servers {
					srvEngineByID[srv.ID] = srv.Engine
				}
			}
		}
		if dbs, err := st.ListAllDatabases(ctx); err == nil {
			for _, db := range dbs {
				dbByID[strings.ToLower(db.ID)] = db
				if !needServers || db.State == storage.DatabaseStateNotVisibleInLastScan || isSystemDatabaseName(srvEngineByID[db.ServerID], db.Name) {
					continue
				}
				acc := totalsBySrv[db.ServerID]
				if acc == nil {
					acc = &srvTotals{}
					totalsBySrv[db.ServerID] = acc
				}
				if db.SizeMB > 0 {
					acc.size += db.SizeMB
				}
				if ds, ok := storage.ExtractDatabaseStorage(db.MetadataJSON); ok {
					acc.data += ds.DataMB
					acc.index += ds.IndexMB
					acc.log += ds.LogMB
					acc.free += ds.DataFreeMB
				}
			}
		}
	}

	objMetaByID := map[string]string{}
	if len(objIDs) > 0 {
		if m, err := st.ListObjectMetadataByIDs(ctx, objIDs); err == nil {
			objMetaByID = m
		}
	}

	for i := range items {
		bm := &items[i]
		switch strings.ToLower(bm.TargetKind) {
		case "server":
			if acc := totalsBySrv[bm.TargetID]; acc != nil {
				bm.SizeMB = storage.RoundStorageMB(acc.size)
				bm.StorageDataMB = storage.RoundStorageMB(acc.data)
				bm.StorageIndexMB = storage.RoundStorageMB(acc.index)
				bm.StorageLogMB = storage.RoundStorageMB(acc.log)
				bm.StorageFreeMB = storage.RoundStorageMB(acc.free)
			}
		case "database":
			if db, ok := dbByID[strings.ToLower(bm.TargetID)]; ok {
				bm.SizeMB = storage.RoundStorageMB(db.SizeMB)
				if ds, ok := storage.ExtractDatabaseStorage(db.MetadataJSON); ok {
					bm.StorageDataMB = storage.RoundStorageMB(ds.DataMB)
					bm.StorageIndexMB = storage.RoundStorageMB(ds.IndexMB)
					bm.StorageLogMB = storage.RoundStorageMB(ds.LogMB)
					bm.StorageFreeMB = storage.RoundStorageMB(ds.DataFreeMB)
				}
			}
		case "object":
			if meta, ok := objMetaByID[bm.TargetID]; ok {
				if osInfo, ok := storage.ExtractObjectStorage(meta); ok {
					total := osInfo.TotalMB
					if total <= 0 {
						total = osInfo.DataMB + osInfo.IndexMB + osInfo.LobMB
					}
					bm.SizeMB = storage.RoundStorageMB(total)
					bm.StorageDataMB = storage.RoundStorageMB(osInfo.DataMB)
					bm.StorageIndexMB = storage.RoundStorageMB(osInfo.IndexMB)
					bm.StorageLobMB = storage.RoundStorageMB(osInfo.LobMB)
					bm.StorageFreeMB = storage.RoundStorageMB(osInfo.DataFreeMB)
				}
			}
		}
	}
}

// DeleteCatalogBookmark deletes a bookmark identified by (targetKind, targetID).
func (s *Service) DeleteCatalogBookmark(targetKind, targetID string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if err := s.activeStore().DeleteCatalogBookmark(s.baseContext(), targetKind, targetID); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// SuggestSmartContext uses an ephemeral in-memory SQLite FTS5 index plus FK/routine/query graph expansion
// to select a concise, budget-bounded AI context slice without external vector DBs.
func (s *Service) SuggestSmartContext(req rag.SmartContextRequest) (rag.SmartContextResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return rag.SmartContextResult{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	servers, err := st.ListServers(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	allDBs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	deps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	savedQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}

	filterDBID := strings.TrimSpace(req.DatabaseID)
	filterSrvID := strings.TrimSpace(req.ServerID)

	var (
		objects     []storage.DBObjectRecord
		columns     []storage.ColumnRecord
		foreignKeys []storage.ForeignKeyRecord
		routines    []storage.RoutineRecord
	)

	if filterDBID != "" {
		objs, err := st.ListDBObjects(ctx, filterDBID)
		if err != nil {
			return rag.SmartContextResult{}, err
		}
		objects = objs
		objIDs := make([]string, 0, len(objs))
		for _, o := range objs {
			objIDs = append(objIDs, o.ID)
		}
		if len(objIDs) > 0 {
			cols, err := st.ListColumnsByObjectIDs(ctx, objIDs)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			columns = cols
		}
		fks, err := st.ListForeignKeys(ctx, filterDBID)
		if err != nil {
			return rag.SmartContextResult{}, err
		}
		foreignKeys = fks
		rts, err := st.ListRoutines(ctx, filterDBID)
		if err != nil {
			return rag.SmartContextResult{}, err
		}
		routines = rts
	} else if filterSrvID != "" {
		objs, err := st.ListDBObjectsByServer(ctx, filterSrvID)
		if err != nil {
			return rag.SmartContextResult{}, err
		}
		objects = objs
		objIDs := make([]string, 0, len(objs))
		for _, o := range objs {
			objIDs = append(objIDs, o.ID)
		}
		if len(objIDs) > 0 {
			cols, err := st.ListColumnsByObjectIDs(ctx, objIDs)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			columns = cols
		}
		srvDBIDs := make([]string, 0)
		for _, db := range allDBs {
			if db.ServerID == filterSrvID {
				srvDBIDs = append(srvDBIDs, db.ID)
			}
		}
		if len(srvDBIDs) > 0 {
			fks, err := st.ListForeignKeysByDatabaseIDs(ctx, srvDBIDs)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			foreignKeys = fks
		}
		rts, err := st.ListRoutinesByServer(ctx, filterSrvID)
		if err != nil {
			return rag.SmartContextResult{}, err
		}
		routines = rts
	} else {
		allDBIDs := make([]string, 0, len(allDBs))
		for _, db := range allDBs {
			allDBIDs = append(allDBIDs, db.ID)
			objs, err := st.ListDBObjects(ctx, db.ID)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			objects = append(objects, objs...)
			rts, err := st.ListRoutines(ctx, db.ID)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			routines = append(routines, rts...)
		}
		if len(allDBIDs) > 0 {
			fks, err := st.ListForeignKeysByDatabaseIDs(ctx, allDBIDs)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			foreignKeys = fks
		}
		objIDs := make([]string, 0, len(objects))
		for _, o := range objects {
			objIDs = append(objIDs, o.ID)
		}
		if len(objIDs) > 0 {
			cols, err := st.ListColumnsByObjectIDs(ctx, objIDs)
			if err != nil {
				return rag.SmartContextResult{}, err
			}
			columns = cols
		}
	}

	dismissed, err := s.loadDismissedRelationKeys(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	ds := rag.Dataset{
		Servers:               servers,
		Databases:             allDBs,
		Objects:               objects,
		Columns:               columns,
		ForeignKeys:           foreignKeys,
		Routines:              routines,
		Annotations:           anns,
		Dependencies:          deps,
		SavedQueries:          savedQueries,
		Bookmarks:             bookmarks,
		DismissedRelationKeys: dismissed,
	}
	return rag.Retrieve(ctx, ds, req)
}

func matchesBookmarkSearch(bm storage.CatalogBookmarkRecord, qLower string) bool {
	if strings.Contains(strings.ToLower(bm.Label), qLower) ||
		strings.Contains(strings.ToLower(bm.GroupName), qLower) ||
		strings.Contains(strings.ToLower(bm.RecommendedAccount), qLower) ||
		strings.Contains(strings.ToLower(bm.Notes), qLower) {
		return true
	}
	for _, t := range bm.Tags {
		if strings.Contains(strings.ToLower(t), qLower) {
			return true
		}
	}
	return false
}
