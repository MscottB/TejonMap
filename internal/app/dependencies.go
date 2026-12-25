package app

import (
	"errors"
	"strings"

	"tejonmap/internal/storage"
)

var (
	allowedDependencySourceKinds = map[string]struct{}{
		"database": {},
		"object":   {},
		"routine":  {},
		"column":   {},
	}
	allowedDependencyTargetKinds = map[string]struct{}{
		"server":   {},
		"database": {},
		"object":   {},
		"routine":  {},
		"column":   {},
		"external": {},
	}
)

// UpsertCatalogDependencyRequest declares or updates a user dependency between catalog nodes or an external target.
type UpsertCatalogDependencyRequest struct {
	SourceKind string `json:"source_kind"`
	SourceKey  string `json:"source_key"`
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
}

// UpsertCatalogDependency validates and persists a user-authored dependency record.
func (s *Service) UpsertCatalogDependency(req UpsertCatalogDependencyRequest) (storage.CatalogDependencyRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.CatalogDependencyRecord{}, err
	}
	srcKind := strings.ToLower(strings.TrimSpace(req.SourceKind))
	srcKey := strings.TrimSpace(req.SourceKey)
	dstKind := strings.ToLower(strings.TrimSpace(req.TargetKind))
	dstKey := strings.TrimSpace(req.TargetKey)

	if _, ok := allowedDependencySourceKinds[srcKind]; !ok {
		return storage.CatalogDependencyRecord{}, errors.New("source_kind must be database, object, routine, or column")
	}
	if _, ok := allowedDependencyTargetKinds[dstKind]; !ok {
		return storage.CatalogDependencyRecord{}, errors.New("target_kind must be server, database, object, routine, column, or external")
	}
	if srcKey == "" || dstKey == "" {
		return storage.CatalogDependencyRecord{}, errors.New("source_key and target_key must not be empty")
	}
	if srcKind == dstKind && strings.EqualFold(srcKey, dstKey) {
		return storage.CatalogDependencyRecord{}, errors.New(msg(s.currentLocale(), "dep.self_not_allowed"))
	}

	ctx := s.baseContext()
	st := s.activeStore()
	notes := strings.TrimSpace(req.Notes)
	if notes == "" {
		existing, found, err := st.GetCatalogDependency(ctx, srcKind, srcKey, dstKind, dstKey)
		if err != nil {
			return storage.CatalogDependencyRecord{}, err
		}
		if found && strings.TrimSpace(existing.Notes) != "" {
			notes = existing.Notes
		}
	}
	rec, err := st.UpsertCatalogDependency(ctx, storage.CatalogDependencyRecord{
		SourceKind: srcKind,
		SourceKey:  srcKey,
		TargetKind: dstKind,
		TargetKey:  dstKey,
		Notes:      notes,
		Source:     "human",
	})
	if err != nil {
		return storage.CatalogDependencyRecord{}, err
	}
	s.invalidateLogbookCache()
	return rec, nil
}

// ListCatalogDependencies returns decrypted catalog dependencies optionally filtered by canonical key prefix.
func (s *Service) ListCatalogDependencies(keyPrefix string) ([]storage.CatalogDependencyRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListCatalogDependencies(s.baseContext(), keyPrefix)
}

// DeleteCatalogDependency removes a declared catalog dependency by ID.
func (s *Service) DeleteCatalogDependency(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return errors.New("dependency id must not be empty")
	}
	if err := s.activeStore().DeleteCatalogDependency(s.baseContext(), id); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}
