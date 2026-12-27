package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func marshalTagsJSON(tags []string) string {
	clean := normalizeTags(tags)
	raw, err := json.Marshal(clean)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func unmarshalTagsJSON(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return []string{}
	}
	return normalizeTags(tags)
}

// SaveSavedQuery inserts or updates a read-only SQL query in SQLite, encrypting sql_text at rest.
func (s *Store) SaveSavedQuery(ctx context.Context, rec SavedQueryRecord) (SavedQueryRecord, error) {
	defer s.lockWrite()()
	return s.saveSavedQueryWithExec(ctx, s.exec(), rec)
}

// SaveSavedQueriesTx inserts multiple saved queries inside a single atomic SQLite transaction.
func (s *Store) SaveSavedQueriesTx(ctx context.Context, records []SavedQueryRecord) ([]SavedQueryRecord, error) {
	defer s.lockWrite()()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin saved queries tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	out := make([]SavedQueryRecord, 0, len(records))
	for _, rec := range records {
		saved, err := s.saveSavedQueryWithExec(ctx, tx, rec)
		if err != nil {
			return nil, err
		}
		out = append(out, saved)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit saved queries tx: %w", err)
	}
	if s.writeSeq != nil {
		s.writeSeq.Add(1)
	}
	return out, nil
}

func (s *Store) saveSavedQueryWithExec(ctx context.Context, exec sqlExecutor, rec SavedQueryRecord) (SavedQueryRecord, error) {
	rec.Title = strings.TrimSpace(rec.Title)
	rec.ServerID = strings.TrimSpace(rec.ServerID)
	rec.DatabaseID = strings.TrimSpace(rec.DatabaseID)
	rec.DatabaseName = strings.TrimSpace(rec.DatabaseName)
	rec.Description = strings.TrimSpace(rec.Description)
	rec.SQLText = strings.TrimSpace(rec.SQLText)
	rec.GroupName = strings.TrimSpace(rec.GroupName)
	rec.RelatedRoutineID = strings.TrimSpace(rec.RelatedRoutineID)
	rec.RecommendedAccount = strings.TrimSpace(rec.RecommendedAccount)
	rec.Tags = normalizeTags(rec.Tags)

	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	now := nowUTC()
	if rec.CreatedAt == "" {
		var existingCreated string
		if err := exec.QueryRowContext(ctx, `SELECT created_at FROM saved_queries WHERE id = ?`, rec.ID).Scan(&existingCreated); err == nil && existingCreated != "" {
			rec.CreatedAt = existingCreated
		} else {
			rec.CreatedAt = now
		}
	}
	rec.UpdatedAt = now

	encSQL := rec.SQLText
	if err := encryptStrings(s.vault, &encSQL); err != nil {
		return SavedQueryRecord{}, fmt.Errorf("encrypt saved query sql: %w", err)
	}

	_, err := exec.ExecContext(ctx, `
		INSERT INTO saved_queries (
			id, server_id, database_id, database_name, title, description, sql_text,
			group_name, tags_json, is_favorite, related_routine_id, recommended_account,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			server_id = excluded.server_id,
			database_id = excluded.database_id,
			database_name = excluded.database_name,
			title = excluded.title,
			description = excluded.description,
			sql_text = excluded.sql_text,
			group_name = excluded.group_name,
			tags_json = excluded.tags_json,
			is_favorite = excluded.is_favorite,
			related_routine_id = excluded.related_routine_id,
			recommended_account = excluded.recommended_account,
			updated_at = excluded.updated_at
	`,
		rec.ID, rec.ServerID, nullStr(rec.DatabaseID), rec.DatabaseName, rec.Title, rec.Description, encSQL,
		rec.GroupName, marshalTagsJSON(rec.Tags), boolToInt(rec.IsFavorite), rec.RelatedRoutineID, rec.RecommendedAccount,
		rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return SavedQueryRecord{}, fmt.Errorf("save query %s: %w", rec.ID, err)
	}
	return rec, nil
}

// GetSavedQuery retrieves a single decrypted SavedQueryRecord by ID.
func (s *Store) GetSavedQuery(ctx context.Context, id string) (SavedQueryRecord, error) {
	row := s.exec().QueryRowContext(ctx, `
		SELECT id, server_id, COALESCE(database_id, ''), database_name, title, description, sql_text,
		       group_name, tags_json, is_favorite, related_routine_id, recommended_account,
		       created_at, updated_at
		FROM saved_queries WHERE id = ?`, id)
	rec, err := s.scanSavedQuery(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SavedQueryRecord{}, err
		}
		return SavedQueryRecord{}, fmt.Errorf("get saved query: %w", err)
	}
	return rec, nil
}

// ListSavedQueries returns all decrypted saved queries sorted by favorite status, group, and title.
func (s *Store) ListSavedQueries(ctx context.Context) ([]SavedQueryRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, COALESCE(database_id, ''), database_name, title, description, sql_text,
		       group_name, tags_json, is_favorite, related_routine_id, recommended_account,
		       created_at, updated_at
		FROM saved_queries
		ORDER BY is_favorite DESC, group_name ASC, title ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list saved queries: %w", err)
	}
	defer rows.Close()

	out := make([]SavedQueryRecord, 0)
	for rows.Next() {
		rec, err := s.scanSavedQuery(rows)
		if err != nil {
			return nil, fmt.Errorf("scan saved query: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteSavedQuery removes a saved query by ID.
func (s *Store) DeleteSavedQuery(ctx context.Context, id string) error {
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM saved_queries WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete saved query: %w", err)
	}
	return nil
}

func (s *Store) scanSavedQuery(row rowScanner) (SavedQueryRecord, error) {
	var rec SavedQueryRecord
	var tagsRaw string
	var fav int
	err := row.Scan(
		&rec.ID, &rec.ServerID, &rec.DatabaseID, &rec.DatabaseName, &rec.Title, &rec.Description, &rec.SQLText,
		&rec.GroupName, &tagsRaw, &fav, &rec.RelatedRoutineID, &rec.RecommendedAccount,
		&rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return SavedQueryRecord{}, err
	}
	rec.IsFavorite = fav != 0
	rec.Tags = unmarshalTagsJSON(tagsRaw)
	if err := decryptStrings(s.vault, &rec.SQLText); err != nil {
		return SavedQueryRecord{}, fmt.Errorf("decrypt saved query %s: %w", rec.ID, err)
	}
	return rec, nil
}

// UpsertCatalogBookmark creates or updates a bookmark on a cataloged SP/function/table/view by (target_kind, target_id).
func (s *Store) UpsertCatalogBookmark(ctx context.Context, rec CatalogBookmarkRecord) (CatalogBookmarkRecord, error) {
	rec.TargetKind = strings.ToLower(strings.TrimSpace(rec.TargetKind))
	rec.TargetID = strings.TrimSpace(rec.TargetID)
	rec.ServerID = strings.TrimSpace(rec.ServerID)
	rec.DatabaseID = strings.TrimSpace(rec.DatabaseID)
	rec.Label = strings.TrimSpace(rec.Label)
	rec.GroupName = strings.TrimSpace(rec.GroupName)
	rec.RecommendedAccount = strings.TrimSpace(rec.RecommendedAccount)
	rec.Notes = strings.TrimSpace(rec.Notes)
	rec.Tags = normalizeTags(rec.Tags)

	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	now := nowUTC()
	var existingID, existingCreated string
	err := s.exec().QueryRowContext(
		ctx,
		`SELECT id, created_at FROM catalog_bookmarks WHERE target_kind = ? AND target_id = ?`,
		rec.TargetKind, rec.TargetID,
	).Scan(&existingID, &existingCreated)
	if err == nil && existingID != "" {
		rec.ID = existingID
		if existingCreated != "" {
			rec.CreatedAt = existingCreated
		}
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = now
	}
	rec.UpdatedAt = now

	defer s.lockWrite()()
	encNotes := rec.Notes
	if err := encryptStrings(s.vault, &encNotes); err != nil {
		return CatalogBookmarkRecord{}, fmt.Errorf("encrypt bookmark notes: %w", err)
	}

	_, err = s.exec().ExecContext(ctx, `
		INSERT INTO catalog_bookmarks (
			id, target_kind, target_id, server_id, database_id, label,
			group_name, tags_json, is_favorite, recommended_account, notes,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(target_kind, target_id) DO UPDATE SET
			server_id = excluded.server_id,
			database_id = excluded.database_id,
			label = excluded.label,
			group_name = excluded.group_name,
			tags_json = excluded.tags_json,
			is_favorite = excluded.is_favorite,
			recommended_account = excluded.recommended_account,
			notes = excluded.notes,
			updated_at = excluded.updated_at
	`,
		rec.ID, rec.TargetKind, rec.TargetID, rec.ServerID, nullStr(rec.DatabaseID), rec.Label,
		rec.GroupName, marshalTagsJSON(rec.Tags), boolToInt(rec.IsFavorite), rec.RecommendedAccount, encNotes,
		rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return CatalogBookmarkRecord{}, fmt.Errorf("upsert bookmark (%s, %s): %w", rec.TargetKind, rec.TargetID, err)
	}
	return rec, nil
}

// ListCatalogBookmarks returns all catalog bookmarks ordered by favorite status, group, and label.
func (s *Store) ListCatalogBookmarks(ctx context.Context) ([]CatalogBookmarkRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, target_kind, target_id, server_id, COALESCE(database_id, ''), label,
		       group_name, tags_json, is_favorite, recommended_account, notes,
		       created_at, updated_at
		FROM catalog_bookmarks
		ORDER BY is_favorite DESC, group_name ASC, label ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list catalog bookmarks: %w", err)
	}
	defer rows.Close()

	out := make([]CatalogBookmarkRecord, 0)
	for rows.Next() {
		var rec CatalogBookmarkRecord
		var tagsRaw string
		var fav int
		if err := rows.Scan(
			&rec.ID, &rec.TargetKind, &rec.TargetID, &rec.ServerID, &rec.DatabaseID, &rec.Label,
			&rec.GroupName, &tagsRaw, &fav, &rec.RecommendedAccount, &rec.Notes,
			&rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan catalog bookmark: %w", err)
		}
		rec.IsFavorite = fav != 0
		rec.Tags = unmarshalTagsJSON(tagsRaw)
		if err := decryptStrings(s.vault, &rec.Notes); err != nil {
			return nil, fmt.Errorf("decrypt catalog bookmark %s: %w", rec.ID, err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteCatalogBookmark removes a bookmark identified by (target_kind, target_id).
func (s *Store) DeleteCatalogBookmark(ctx context.Context, targetKind, targetID string) error {
	_, err := s.exec().ExecContext(
		ctx,
		`DELETE FROM catalog_bookmarks WHERE target_kind = ? AND target_id = ?`,
		strings.ToLower(strings.TrimSpace(targetKind)),
		strings.TrimSpace(targetID),
	)
	if err != nil {
		return fmt.Errorf("delete catalog bookmark: %w", err)
	}
	return nil
}
