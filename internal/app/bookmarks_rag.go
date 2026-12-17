package app

import (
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
	saved, err := s.activeStore().UpsertCatalogBookmark(s.baseContext(), rec)
	if err != nil {
		return storage.CatalogBookmarkRecord{}, err
	}
	s.invalidateLogbookCache()
	return saved, nil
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
	expDS, err := s.buildExportDataset(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	st := s.activeStore()
	savedQueries, err := st.ListSavedQueries(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}
	bookmarks, err := st.ListCatalogBookmarks(ctx)
	if err != nil {
		return rag.SmartContextResult{}, err
	}

	ds := rag.Dataset{
		Servers:               expDS.Servers,
		Databases:             expDS.Databases,
		Objects:               expDS.Objects,
		Columns:               expDS.Columns,
		ForeignKeys:           expDS.ForeignKeys,
		Routines:              expDS.Routines,
		Annotations:           expDS.Annotations,
		Dependencies:          expDS.Dependencies,
		SavedQueries:          savedQueries,
		Bookmarks:             bookmarks,
		DismissedRelationKeys: s.loadDismissedRelationKeys(ctx),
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
