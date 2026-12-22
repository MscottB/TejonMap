package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// SaveReportPreset creates or updates a reusable report configuration preset.
func (s *Store) SaveReportPreset(ctx context.Context, preset ReportPresetRecord) (ReportPresetRecord, error) {
	preset.Name = strings.TrimSpace(preset.Name)
	preset.Description = strings.TrimSpace(preset.Description)
	preset.ConfigJSON = strings.TrimSpace(preset.ConfigJSON)
	if preset.Name == "" {
		return ReportPresetRecord{}, errors.New("report preset name must not be empty")
	}
	if preset.ConfigJSON == "" {
		return ReportPresetRecord{}, errors.New("report preset config_json must not be empty")
	}
	if strings.TrimSpace(preset.ID) == "" {
		preset.ID = uuid.NewString()
	}
	now := nowUTC()
	if preset.CreatedAt == "" {
		preset.CreatedAt = now
	}
	preset.UpdatedAt = now

	_, err := s.exec().ExecContext(ctx, `
		INSERT INTO report_presets (id, name, description, config_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			config_json = excluded.config_json,
			updated_at = excluded.updated_at`,
		preset.ID, preset.Name, preset.Description, preset.ConfigJSON, preset.CreatedAt, preset.UpdatedAt,
	)
	if err != nil {
		return ReportPresetRecord{}, fmt.Errorf("save report preset: %w", err)
	}
	var saved ReportPresetRecord
	if err := s.exec().QueryRowContext(ctx, `
		SELECT id, name, description, config_json, created_at, updated_at
		FROM report_presets WHERE id = ?`, preset.ID).
		Scan(&saved.ID, &saved.Name, &saved.Description, &saved.ConfigJSON, &saved.CreatedAt, &saved.UpdatedAt); err != nil {
		return ReportPresetRecord{}, fmt.Errorf("reload report preset: %w", err)
	}
	return saved, nil
}

// ListReportPresets returns all saved report presets ordered case-insensitively by name.
func (s *Store) ListReportPresets(ctx context.Context) ([]ReportPresetRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, name, description, config_json, created_at, updated_at
		FROM report_presets
		ORDER BY LOWER(name) ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list report presets: %w", err)
	}
	defer rows.Close()

	out := make([]ReportPresetRecord, 0)
	for rows.Next() {
		var p ReportPresetRecord
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.ConfigJSON, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan report preset: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeleteReportPreset deletes a saved report preset by ID.
func (s *Store) DeleteReportPreset(ctx context.Context, id string) error {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return errors.New("report preset id must not be empty")
	}
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM report_presets WHERE id = ?`, trimmed); err != nil {
		return fmt.Errorf("delete report preset: %w", err)
	}
	return nil
}
