package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"tejonmap/internal/logbook"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

const maxLogbookAcquireRetries = 3

var errLogbookIndexInvalidated = errors.New("logbook index invalidated during build")

type cachedLogbookIndex struct {
	workspaceID string
	index       *logbook.Index
	builtAt     time.Time
	wg          sync.WaitGroup
	ephemeral   bool
}

func (c *cachedLogbookIndex) release() {
	if c == nil {
		return
	}
	if c.ephemeral {
		if c.index != nil {
			_ = c.index.Close()
		}
		return
	}
	c.wg.Done()
}

// SearchLogbook executes an offline full-text and faceted search across the active workspace's logbook.
func (s *Service) SearchLogbook(req logbook.SearchRequest) (logbook.SearchResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return logbook.SearchResult{}, err
	}
	ctx := s.baseContext()
	entry, err := s.acquireLogbookIndex(ctx)
	if err != nil {
		return logbook.SearchResult{}, err
	}
	defer entry.release()

	res, err := entry.index.Search(ctx, req)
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
	entry, err := s.acquireLogbookIndex(ctx)
	if err != nil {
		return logbook.Overview{}, err
	}
	defer entry.release()

	ov := entry.index.Overview(serverID, databaseID)
	if lockErr := s.requireUnlocked(); lockErr != nil {
		return logbook.Overview{}, lockErr
	}
	return ov, nil
}

func (s *Service) clearLogbookCache() {
	s.clearAccessCache()
	s.logbookMu.Lock()
	s.logbookEpoch++
	old := s.logbookCache
	s.logbookCache = nil
	s.logbookMu.Unlock()

	if old != nil {
		old.wg.Wait()
		if old.index != nil {
			_ = old.index.Close()
		}
	}
}

func (s *Service) invalidateLogbookCache() {
	s.clearLogbookCache()
}

func (s *Service) acquireLogbookIndex(ctx context.Context) (*cachedLogbookIndex, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for attempt := 0; attempt <= maxLogbookAcquireRetries; attempt++ {
		if err := s.requireUnlocked(); err != nil {
			return nil, err
		}
		allowFallback := attempt == maxLogbookAcquireRetries
		entry, err := s.ensureLogbookEntry(ctx, allowFallback)
		if err == nil {
			return entry, nil
		}
		if lockErr := s.requireUnlocked(); lockErr != nil {
			return nil, lockErr
		}
		if !errors.Is(err, errLogbookIndexInvalidated) || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, errLogbookIndexInvalidated
}

func (s *Service) ensureLogbookIndex(ctx context.Context) (*logbook.Index, error) {
	entry, err := s.ensureLogbookEntry(ctx, false)
	if err != nil {
		return nil, err
	}
	idx := entry.index
	entry.release()
	return idx, nil
}

func (s *Service) ensureLogbookEntry(ctx context.Context, allowStaleEpochFallback bool) (*cachedLogbookIndex, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}

	wsID := s.activeWorkspaceID()
	s.logbookMu.Lock()
	if s.logbookCache != nil && s.logbookCache.workspaceID == wsID && s.logbookCache.index != nil && s.vault != nil && s.vault.IsUnlocked() {
		entry := s.logbookCache
		entry.wg.Add(1)
		s.logbookMu.Unlock()
		return entry, nil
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
	if !unlocked || currentWS != wsID {
		s.logbookMu.Unlock()
		_ = idx.Close()
		if !unlocked {
			return nil, secrets.ErrVaultLocked
		}
		return nil, errLogbookIndexInvalidated
	}
	if s.logbookEpoch != startEpoch {
		if allowStaleEpochFallback {
			// Vault is still unlocked on the same workspace after exhausting retries:
			// serve this snapshot once without caching it so the next call rebuilds fresh.
			s.logbookMu.Unlock()
			return &cachedLogbookIndex{
				workspaceID: wsID,
				index:       idx,
				builtAt:     builtAt,
				ephemeral:   true,
			}, nil
		}
		s.logbookMu.Unlock()
		_ = idx.Close()
		return nil, errLogbookIndexInvalidated
	}
	var old *cachedLogbookIndex
	if s.logbookCache != nil {
		if s.logbookCache.workspaceID == wsID && s.logbookCache.index != nil {
			winner := s.logbookCache
			winner.wg.Add(1)
			s.logbookMu.Unlock()
			_ = idx.Close()
			return winner, nil
		}
		old = s.logbookCache
	}
	entry := &cachedLogbookIndex{
		workspaceID: wsID,
		index:       idx,
		builtAt:     builtAt,
	}
	entry.wg.Add(1)
	s.logbookCache = entry
	s.logbookMu.Unlock()
	if old != nil {
		old.wg.Wait()
		if old.index != nil {
			_ = old.index.Close()
		}
	}
	return entry, nil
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
	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return logbook.Dataset{}, err
	}
	appAssets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return logbook.Dataset{}, err
	}

	ds := logbook.Dataset{
		Servers:              servers,
		Databases:            dbs,
		Annotations:          anns,
		Dependencies:         deps,
		Bookmarks:            bookmarks,
		SavedQueries:         savedQueries,
		Applications:         apps,
		ApplicationAssets:    appAssets,
		DatabaseActivityByID: make(map[string]storage.DatabaseActivitySummary, len(dbs)),
	}

	dbsBySrv := make(map[string][]storage.DatabaseRecord, len(servers))
	for _, db := range dbs {
		dbsBySrv[db.ServerID] = append(dbsBySrv[db.ServerID], db)
	}
	now := s.currentTime()
	for srvID, srvDBs := range dbsBySrv {
		byID, _, _, actErr := loadAndBuildServerDatabaseActivity(ctx, st, srvID, srvDBs, now)
		if actErr != nil {
			continue
		}
		for dbID, summary := range byID {
			ds.DatabaseActivityByID[dbID] = summary
		}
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
