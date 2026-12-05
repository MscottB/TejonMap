package app

import (
	"context"
	"errors"
	"time"

	"tejonmap/internal/logbook"
	"tejonmap/internal/secrets"
)

type cachedLogbookIndex struct {
	workspaceID string
	index       *logbook.Index
	builtAt     time.Time
}

// SearchLogbook executes an offline full-text and faceted search across the active workspace's logbook.
func (s *Service) SearchLogbook(req logbook.SearchRequest) (logbook.SearchResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return logbook.SearchResult{}, err
	}
	ctx := s.baseContext()
	idx, err := s.ensureLogbookIndex(ctx)
	if err != nil {
		return logbook.SearchResult{}, err
	}
	res, err := idx.Search(ctx, req)
	if lockErr := s.requireUnlocked(); lockErr != nil {
		return logbook.SearchResult{}, lockErr
	}
	if err != nil {
		return logbook.SearchResult{}, err
	}
	return res, nil
}

// GetLogbookOverview returns all workspace database summaries and the consolidated knowledge sheet
// for either databaseID or the highest-signal default database within serverID.
func (s *Service) GetLogbookOverview(serverID, databaseID string) (logbook.Overview, error) {
	if err := s.requireUnlocked(); err != nil {
		return logbook.Overview{}, err
	}
	ctx := s.baseContext()
	idx, err := s.ensureLogbookIndex(ctx)
	if err != nil {
		return logbook.Overview{}, err
	}
	ov := idx.Overview(serverID, databaseID)
	if lockErr := s.requireUnlocked(); lockErr != nil {
		return logbook.Overview{}, lockErr
	}
	return ov, nil
}

func (s *Service) clearLogbookCache() {
	s.logbookMu.Lock()
	s.logbookEpoch++
	old := s.logbookCache
	s.logbookCache = nil
	s.logbookMu.Unlock()

	if old != nil && old.index != nil {
		_ = old.index.Close()
	}
}

func (s *Service) invalidateLogbookCache() {
	s.clearLogbookCache()
}

func (s *Service) ensureLogbookIndex(ctx context.Context) (*logbook.Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}

	wsID := s.activeWorkspaceID()
	s.logbookMu.Lock()
	if s.logbookCache != nil && s.logbookCache.workspaceID == wsID && s.logbookCache.index != nil && s.vault != nil && s.vault.IsUnlocked() {
		idx := s.logbookCache.index
		s.logbookMu.Unlock()
		return idx, nil
	}
	startEpoch := s.logbookEpoch
	loader := s.logbookDatasetLoader
	s.logbookMu.Unlock()

	if loader == nil {
		loader = s.buildLogbookDataset
	}
	ds, err := loader(ctx)
	if err != nil {
		return nil, err
	}
	idx, err := logbook.NewIndex(ctx, ds)
	if err != nil {
		return nil, err
	}
	builtAt := s.currentTime()

	s.logbookMu.Lock()
	unlocked := s.vault != nil && s.vault.IsUnlocked()
	currentWS := s.activeWorkspaceID()
	if !unlocked || currentWS != wsID || s.logbookEpoch != startEpoch {
		s.logbookMu.Unlock()
		_ = idx.Close()
		if !unlocked {
			return nil, secrets.ErrVaultLocked
		}
		return nil, errors.New("logbook index invalidated during build")
	}
	if s.logbookCache != nil {
		if s.logbookCache.workspaceID == wsID && s.logbookCache.index != nil {
			winner := s.logbookCache.index
			s.logbookMu.Unlock()
			_ = idx.Close()
			return winner, nil
		}
		old := s.logbookCache
		s.logbookCache = &cachedLogbookIndex{
			workspaceID: wsID,
			index:       idx,
			builtAt:     builtAt,
		}
		s.logbookMu.Unlock()
		if old.index != nil {
			_ = old.index.Close()
		}
		return idx, nil
	}
	s.logbookCache = &cachedLogbookIndex{
		workspaceID: wsID,
		index:       idx,
		builtAt:     builtAt,
	}
	s.logbookMu.Unlock()
	return idx, nil
}

func (s *Service) buildLogbookDataset(ctx context.Context) (logbook.Dataset, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	st := s.activeStore()
	if st == nil {
		return logbook.Dataset{}, errors.New("store is not initialized")
	}
	servers, err := st.ListServers(ctx)
	if err != nil {
		return logbook.Dataset{}, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return logbook.Dataset{}, err
	}
	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return logbook.Dataset{}, err
	}
	deps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		return logbook.Dataset{}, err
	}
	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return logbook.Dataset{}, err
	}
	savedQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return logbook.Dataset{}, err
	}

	ds := logbook.Dataset{
		Servers:      servers,
		Databases:    dbs,
		Annotations:  anns,
		Dependencies: deps,
		Bookmarks:    bookmarks,
		SavedQueries: savedQueries,
	}

	allObjIDs := make([]string, 0)
	for _, db := range dbs {
		objs, err := st.ListDBObjects(ctx, db.ID)
		if err != nil {
			return logbook.Dataset{}, err
		}
		for _, obj := range objs {
			if obj.ParentObjectID != "" {
				continue
			}
			ds.Objects = append(ds.Objects, obj)
			allObjIDs = append(allObjIDs, obj.ID)
		}
		rts, err := st.ListRoutines(ctx, db.ID)
		if err != nil {
			return logbook.Dataset{}, err
		}
		ds.Routines = append(ds.Routines, rts...)
	}

	if len(allObjIDs) > 0 {
		cols, err := st.ListColumnsByObjectIDs(ctx, allObjIDs)
		if err != nil {
			return logbook.Dataset{}, err
		}
		ds.Columns = cols
	}
	return ds, nil
}
