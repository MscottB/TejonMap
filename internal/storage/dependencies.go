package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// CatalogDependencyRecord stores a user-declared dependency between catalog entities
// or an external system (keyed by canonical annotation keys so it survives rescans).
type CatalogDependencyRecord struct {
	ID         string `json:"id"`
	SourceKind string `json:"source_kind"` // database | object | column
	SourceKey  string `json:"source_key"`
	TargetKind string `json:"target_kind"` // server | database | object | column | external
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
	Source     string `json:"source"`
	UpdatedAt  string `json:"updated_at"`
}

// UpsertCatalogDependency saves a declared dependency (encrypting notes) keyed by
// (source_kind, source_key, target_kind, target_key).
func (s *Store) UpsertCatalogDependency(ctx context.Context, dep CatalogDependencyRecord) (CatalogDependencyRecord, error) {
	dep.SourceKind = strings.ToLower(strings.TrimSpace(dep.SourceKind))
	dep.SourceKey = strings.TrimSpace(dep.SourceKey)
	dep.TargetKind = strings.ToLower(strings.TrimSpace(dep.TargetKind))
	dep.TargetKey = strings.TrimSpace(dep.TargetKey)
	dep.Source = strings.TrimSpace(dep.Source)
	if dep.SourceKind == "" || dep.SourceKey == "" || dep.TargetKind == "" || dep.TargetKey == "" {
		return CatalogDependencyRecord{}, errors.New("source_kind, source_key, target_kind, and target_key must not be empty")
	}
	if dep.Source == "" {
		dep.Source = "human"
	}
	if dep.UpdatedAt == "" {
		dep.UpdatedAt = nowUTC()
	}

	notesEnc := dep.Notes
	if err := encryptStrings(s.vault, &notesEnc); err != nil {
		return CatalogDependencyRecord{}, fmt.Errorf("encrypt catalog dependency notes: %w", err)
	}

	if err := s.withTx(ctx, "UpsertCatalogDependency", func(tx sqlExecutor) error {
		var existingID string
		err := tx.QueryRowContext(ctx, `
			SELECT id FROM catalog_dependencies
			WHERE source_kind = ? AND source_key = ? AND target_kind = ? AND target_key = ?`,
			dep.SourceKind, dep.SourceKey, dep.TargetKind, dep.TargetKey,
		).Scan(&existingID)
		switch {
		case err == nil:
			dep.ID = existingID
			if _, err := tx.ExecContext(ctx, `
				UPDATE catalog_dependencies
				SET notes = ?, source = ?, updated_at = ?
				WHERE id = ?`,
				notesEnc, dep.Source, dep.UpdatedAt, dep.ID); err != nil {
				return fmt.Errorf("update catalog dependency: %w", err)
			}
		case errors.Is(err, sql.ErrNoRows):
			if dep.ID == "" {
				dep.ID = uuid.NewString()
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO catalog_dependencies (id, source_kind, source_key, target_kind, target_key, notes, source, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				dep.ID, dep.SourceKind, dep.SourceKey, dep.TargetKind, dep.TargetKey, notesEnc, dep.Source, dep.UpdatedAt,
			); err != nil {
				return fmt.Errorf("insert catalog dependency: %w", err)
			}
		default:
			return fmt.Errorf("lookup catalog dependency: %w", err)
		}
		return nil
	}); err != nil {
		return CatalogDependencyRecord{}, err
	}
	return dep, nil
}

// GetCatalogDependency looks up one dependency by its unique (source_kind, source_key, target_kind, target_key) pair.
func (s *Store) GetCatalogDependency(ctx context.Context, sourceKind, sourceKey, targetKind, targetKey string) (CatalogDependencyRecord, bool, error) {
	var dep CatalogDependencyRecord
	err := s.exec().QueryRowContext(ctx, `
		SELECT id, source_kind, source_key, target_kind, target_key, notes, source, updated_at
		FROM catalog_dependencies
		WHERE source_kind = ? AND source_key = ? AND target_kind = ? AND target_key = ?`,
		strings.ToLower(strings.TrimSpace(sourceKind)),
		strings.TrimSpace(sourceKey),
		strings.ToLower(strings.TrimSpace(targetKind)),
		strings.TrimSpace(targetKey),
	).Scan(&dep.ID, &dep.SourceKind, &dep.SourceKey, &dep.TargetKind, &dep.TargetKey, &dep.Notes, &dep.Source, &dep.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return CatalogDependencyRecord{}, false, nil
	}
	if err != nil {
		return CatalogDependencyRecord{}, false, fmt.Errorf("get catalog dependency: %w", err)
	}
	if err := decryptStrings(s.vault, &dep.Notes); err != nil {
		return CatalogDependencyRecord{}, false, fmt.Errorf("decrypt catalog dependency %s: %w", dep.ID, err)
	}
	return dep, true, nil
}

// ListCatalogDependencies returns decrypted catalog dependencies optionally filtered by canonical key prefix
// matching either source_key or target_key (with boundary '/' or '.' to prevent srv-1 matching srv-10).
func (s *Store) ListCatalogDependencies(ctx context.Context, keyPrefix string) ([]CatalogDependencyRecord, error) {
	query := `SELECT id, source_kind, source_key, target_kind, target_key, notes, source, updated_at FROM catalog_dependencies`
	var args []any
	if prefix := strings.TrimSpace(keyPrefix); prefix != "" {
		slash := prefix + "/"
		dot := prefix + "."
		query += ` WHERE source_key = ? OR substr(source_key, 1, length(?)) = ? OR substr(source_key, 1, length(?)) = ?
		              OR target_key = ? OR substr(target_key, 1, length(?)) = ? OR substr(target_key, 1, length(?)) = ?`
		args = append(args,
			prefix, slash, slash, dot, dot,
			prefix, slash, slash, dot, dot,
		)
	}
	query += ` ORDER BY updated_at DESC, id ASC`

	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list catalog dependencies: %w", err)
	}
	defer rows.Close()

	out := make([]CatalogDependencyRecord, 0)
	for rows.Next() {
		var dep CatalogDependencyRecord
		if err := rows.Scan(&dep.ID, &dep.SourceKind, &dep.SourceKey, &dep.TargetKind, &dep.TargetKey, &dep.Notes, &dep.Source, &dep.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan catalog dependency: %w", err)
		}
		if err := decryptStrings(s.vault, &dep.Notes); err != nil {
			return nil, fmt.Errorf("decrypt catalog dependency %s: %w", dep.ID, err)
		}
		out = append(out, dep)
	}
	return out, rows.Err()
}

// DeleteCatalogDependency removes a declared dependency by ID.
func (s *Store) DeleteCatalogDependency(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("dependency id must not be empty")
	}
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM catalog_dependencies WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete catalog dependency: %w", err)
	}
	return nil
}
