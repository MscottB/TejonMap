package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// DatabaseStorageInfo holds optional read-only storage breakdown metrics for a database.
// Stored under MetadataJSON["storage"] so no SQLite migration is required and baseline diffs stay invariant.
type DatabaseStorageInfo struct {
	DataMB     float64 `json:"data_mb,omitempty"`
	IndexMB    float64 `json:"index_mb,omitempty"`
	LogMB      float64 `json:"log_mb,omitempty"`
	DataFreeMB float64 `json:"data_free_mb,omitempty"`
	MeasuredAt string  `json:"measured_at,omitempty"`
}

// ObjectStorageInfo holds optional read-only storage breakdown metrics for a table or materialized view.
// Stored under MetadataJSON["storage"] strictly after ContentHash is computed so consecutive scans stay 0-diff.
type ObjectStorageInfo struct {
	TotalMB        float64        `json:"total_mb,omitempty"`
	DataMB         float64        `json:"data_mb,omitempty"`
	IndexMB        float64        `json:"index_mb,omitempty"`
	LobMB          float64        `json:"lob_mb,omitempty"`
	DataFreeMB     float64        `json:"data_free_mb,omitempty"`
	ColumnAvgWidth map[string]int `json:"col_avg_width,omitempty"`
}

// RoundStorageMB clamps non-finite or non-positive values to 0 and rounds to 2 decimal places.
func RoundStorageMB(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	return math.Round(v*100) / 100
}

func normalizeDatabaseStorage(info DatabaseStorageInfo) DatabaseStorageInfo {
	return DatabaseStorageInfo{
		DataMB:     RoundStorageMB(info.DataMB),
		IndexMB:    RoundStorageMB(info.IndexMB),
		LogMB:      RoundStorageMB(info.LogMB),
		DataFreeMB: RoundStorageMB(info.DataFreeMB),
		MeasuredAt: strings.TrimSpace(info.MeasuredAt),
	}
}

func normalizeObjectStorage(info ObjectStorageInfo) ObjectStorageInfo {
	out := ObjectStorageInfo{
		TotalMB:    RoundStorageMB(info.TotalMB),
		DataMB:     RoundStorageMB(info.DataMB),
		IndexMB:    RoundStorageMB(info.IndexMB),
		LobMB:      RoundStorageMB(info.LobMB),
		DataFreeMB: RoundStorageMB(info.DataFreeMB),
	}
	if len(info.ColumnAvgWidth) > 0 {
		filtered := make(map[string]int, len(info.ColumnAvgWidth))
		for col, width := range info.ColumnAvgWidth {
			name := strings.TrimSpace(col)
			if name != "" && width > 0 {
				filtered[name] = width
			}
		}
		if len(filtered) > 0 {
			out.ColumnAvgWidth = filtered
		}
	}
	return out
}

func (i DatabaseStorageInfo) isEmpty() bool {
	return i.DataMB <= 0 && i.IndexMB <= 0 && i.LogMB <= 0 && i.DataFreeMB <= 0 && i.MeasuredAt == ""
}

func (i ObjectStorageInfo) isEmpty() bool {
	return i.TotalMB <= 0 && i.DataMB <= 0 && i.IndexMB <= 0 && i.LobMB <= 0 && i.DataFreeMB <= 0 && len(i.ColumnAvgWidth) == 0
}

// ExtractDatabaseStorage reads DatabaseStorageInfo from MetadataJSON["storage"].
func ExtractDatabaseStorage(metadataJSON string) (DatabaseStorageInfo, bool) {
	raw := strings.TrimSpace(metadataJSON)
	if raw == "" {
		return DatabaseStorageInfo{}, false
	}
	var envelope struct {
		Storage *DatabaseStorageInfo `json:"storage"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil || envelope.Storage == nil {
		return DatabaseStorageInfo{}, false
	}
	norm := normalizeDatabaseStorage(*envelope.Storage)
	if norm.isEmpty() {
		return DatabaseStorageInfo{}, false
	}
	return norm, true
}

// WithDatabaseStorage merges DatabaseStorageInfo into MetadataJSON["storage"] while preserving all other keys.
func WithDatabaseStorage(metadataJSON string, info DatabaseStorageInfo) string {
	norm := normalizeDatabaseStorage(info)
	if norm.isEmpty() {
		return metadataJSON
	}
	m := map[string]any{}
	if raw := strings.TrimSpace(metadataJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	m["storage"] = norm
	b, err := json.Marshal(m)
	if err != nil {
		return metadataJSON
	}
	return string(b)
}

// ExtractObjectStorage reads ObjectStorageInfo from MetadataJSON["storage"].
func ExtractObjectStorage(metadataJSON string) (ObjectStorageInfo, bool) {
	raw := strings.TrimSpace(metadataJSON)
	if raw == "" {
		return ObjectStorageInfo{}, false
	}
	var envelope struct {
		Storage *ObjectStorageInfo `json:"storage"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil || envelope.Storage == nil {
		return ObjectStorageInfo{}, false
	}
	norm := normalizeObjectStorage(*envelope.Storage)
	if norm.isEmpty() {
		return ObjectStorageInfo{}, false
	}
	return norm, true
}

// WithObjectStorage merges ObjectStorageInfo into MetadataJSON["storage"] while preserving view_def_hash and other keys.
func WithObjectStorage(metadataJSON string, info ObjectStorageInfo) string {
	norm := normalizeObjectStorage(info)
	if norm.isEmpty() {
		return metadataJSON
	}
	m := map[string]any{}
	if raw := strings.TrimSpace(metadataJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	m["storage"] = norm
	b, err := json.Marshal(m)
	if err != nil {
		return metadataJSON
	}
	return string(b)
}

// ObjectTotalSizeMB returns total_mb if positive, otherwise the rounded sum of data_mb + index_mb + lob_mb.
func ObjectTotalSizeMB(metadataJSON string) float64 {
	info, ok := ExtractObjectStorage(metadataJSON)
	if !ok {
		return 0
	}
	if info.TotalMB > 0 {
		return info.TotalMB
	}
	return RoundStorageMB(info.DataMB + info.IndexMB + info.LobMB)
}

// ListObjectMetadataByIDs returns metadata_json values for the requested db_objects IDs in 500-ID chunks.
func (s *Store) ListObjectMetadataByIDs(ctx context.Context, ids []string) (map[string]string, error) {
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		uniq = append(uniq, trimmed)
	}
	out := make(map[string]string, len(uniq))
	if len(uniq) == 0 {
		return out, nil
	}

	const chunkSize = 500
	for start := 0; start < len(uniq); start += chunkSize {
		end := start + chunkSize
		if end > len(uniq) {
			end = len(uniq)
		}
		chunk := uniq[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := s.exec().QueryContext(ctx, `SELECT id, metadata_json FROM db_objects WHERE id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("list object metadata by ids: %w", err)
		}
		for rows.Next() {
			var id, meta string
			if err := rows.Scan(&id, &meta); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan object metadata: %w", err)
			}
			out[id] = meta
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("iterate object metadata: %w", err)
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("close object metadata rows: %w", err)
		}
	}
	return out, nil
}
