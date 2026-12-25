package storage

import (
	"context"
	"encoding/json"
	"errors"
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

// RoundStorageMB clamps non-finite or non-positive values to 0 and rounds to 4 decimal places (~0.1 KB precision).
func RoundStorageMB(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0
	}
	return math.Round(v*10000) / 10000
}

// ObjectStorageEntry identifies a database object by schema/name for incremental sizing updates.
type ObjectStorageEntry struct {
	SchemaName string
	ObjectName string
	Storage    ObjectStorageInfo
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

// IsDatabaseSizeMeasured reports whether a database's size has actually been measured
// (non-zero size_mb, explicit size_measured=true, or a recorded storage.measured_at timestamp).
func IsDatabaseSizeMeasured(sizeMB float64, metadataJSON string) bool {
	if sizeMB > 0 {
		return true
	}
	raw := strings.TrimSpace(metadataJSON)
	if raw == "" {
		return false
	}
	var envelope struct {
		SizeMeasured *bool                `json:"size_measured"`
		Storage      *DatabaseStorageInfo `json:"storage"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return false
	}
	if envelope.SizeMeasured != nil {
		return *envelope.SizeMeasured
	}
	return envelope.Storage != nil && strings.TrimSpace(envelope.Storage.MeasuredAt) != ""
}

// WithDatabaseSizeMeasured records whether a database's size has been measured in MetadataJSON.
func WithDatabaseSizeMeasured(metadataJSON string, measured bool) string {
	m := map[string]any{}
	if raw := strings.TrimSpace(metadataJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	m["size_measured"] = measured
	b, err := json.Marshal(m)
	if err != nil {
		return metadataJSON
	}
	return string(b)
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

// UpdateDatabaseStorageSizing refreshes database and object storage metadata in place without altering content_hash.
func (s *Store) UpdateDatabaseStorageSizing(
	ctx context.Context,
	dbID string,
	engine EngineKind,
	dbSizeMB float64,
	dbStorage *DatabaseStorageInfo,
	updates []ObjectStorageEntry,
) error {
	if dbID == "" {
		return errors.New("dbID must not be empty")
	}
	if dbStorage == nil && dbSizeMB <= 0 && len(updates) == 0 {
		return nil
	}
	return s.withTx(ctx, "UpdateDatabaseStorageSizing", func(tx sqlExecutor) error {
		if dbStorage != nil {
			var existingMeta string
			if err := tx.QueryRowContext(ctx, `SELECT metadata_json FROM databases WHERE id = ?`, dbID).Scan(&existingMeta); err != nil {
				return fmt.Errorf("read database metadata %s: %w", dbID, err)
			}
			nextMeta := WithDatabaseStorage(existingMeta, *dbStorage)
			if dbSizeMB > 0 || dbStorage.MeasuredAt != "" {
				nextMeta = WithDatabaseSizeMeasured(nextMeta, true)
			}
			if nextMeta != existingMeta {
				if _, err := tx.ExecContext(ctx, `UPDATE databases SET metadata_json = ? WHERE id = ?`, nextMeta, dbID); err != nil {
					return fmt.Errorf("update database storage metadata %s: %w", dbID, err)
				}
			}
		}
		if dbSizeMB > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE databases SET size_mb = ? WHERE id = ?`, RoundStorageMB(dbSizeMB), dbID); err != nil {
				return fmt.Errorf("update database size %s: %w", dbID, err)
			}
			if dbStorage == nil {
				var existingMeta string
				if err := tx.QueryRowContext(ctx, `SELECT metadata_json FROM databases WHERE id = ?`, dbID).Scan(&existingMeta); err == nil {
					nextMeta := WithDatabaseSizeMeasured(existingMeta, true)
					if nextMeta != existingMeta {
						_, _ = tx.ExecContext(ctx, `UPDATE databases SET metadata_json = ? WHERE id = ?`, nextMeta, dbID)
					}
				}
			}
		}
		if len(updates) == 0 {
			return nil
		}

		type objRow struct {
			id             string
			schemaName     string
			name           string
			objectType     string
			parentObjectID string
			metadataJSON   string
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT id, schema_name, name, object_type, COALESCE(parent_object_id, ''), metadata_json
			FROM db_objects
			WHERE database_id = ?`, dbID)
		if err != nil {
			return fmt.Errorf("list db_objects for sizing %s: %w", dbID, err)
		}
		var objs []objRow
		byID := make(map[string]int)
		exactIdx := make(map[string]int)
		lowerIdx := make(map[string]int)
		lowerCount := make(map[string]int)
		for rows.Next() {
			var o objRow
			if err := rows.Scan(&o.id, &o.schemaName, &o.name, &o.objectType, &o.parentObjectID, &o.metadataJSON); err != nil {
				_ = rows.Close()
				return fmt.Errorf("scan db_object for sizing: %w", err)
			}
			idx := len(objs)
			objs = append(objs, o)
			byID[o.id] = idx
			exactKey := strings.TrimSpace(o.schemaName) + "\x00" + strings.TrimSpace(o.name)
			exactIdx[exactKey] = idx
			if engine != EnginePostgres {
				lowKey := strings.ToLower(exactKey)
				lowerCount[lowKey]++
				lowerIdx[lowKey] = idx
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return fmt.Errorf("iterate db_objects for sizing: %w", err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("close db_objects for sizing: %w", err)
		}
		if len(objs) == 0 {
			return nil
		}

		storageByID := make(map[string]ObjectStorageInfo, len(updates))
		for _, upd := range updates {
			norm := normalizeObjectStorage(upd.Storage)
			if norm.isEmpty() {
				continue
			}
			exactKey := strings.TrimSpace(upd.SchemaName) + "\x00" + strings.TrimSpace(upd.ObjectName)
			idx, ok := exactIdx[exactKey]
			if !ok && engine != EnginePostgres {
				lowKey := strings.ToLower(exactKey)
				if lowerCount[lowKey] == 1 {
					idx, ok = lowerIdx[lowKey]
				}
			}
			if !ok {
				continue
			}
			storageByID[objs[idx].id] = norm
		}
		if len(storageByID) == 0 {
			return nil
		}

		// Roll up leaf partition sizes through the entire ancestor chain without double-counting.
		parentRollup := make(map[string]ObjectStorageInfo)
		for _, o := range objs {
			if strings.EqualFold(o.objectType, "partitioned_table") {
				continue
			}
			leafInfo, ok := storageByID[o.id]
			if !ok {
				continue
			}
			parentID := o.parentObjectID
			if parentID == "" {
				continue
			}
			visited := map[string]struct{}{o.id: {}}
			for parentID != "" {
				if _, seen := visited[parentID]; seen {
					break
				}
				visited[parentID] = struct{}{}
				pIdx, exists := byID[parentID]
				if !exists {
					break
				}
				parentObj := objs[pIdx]
				if strings.EqualFold(parentObj.objectType, "partitioned_table") {
					acc := parentRollup[parentObj.id]
					acc.DataMB += leafInfo.DataMB
					acc.IndexMB += leafInfo.IndexMB
					acc.LobMB += leafInfo.LobMB
					acc.DataFreeMB += leafInfo.DataFreeMB
					acc.TotalMB += leafInfo.TotalMB
					parentRollup[parentObj.id] = acc
				}
				parentID = parentObj.parentObjectID
			}
		}
		for pID, acc := range parentRollup {
			existing := storageByID[pID]
			existing.DataMB = acc.DataMB
			existing.IndexMB = acc.IndexMB
			existing.LobMB = acc.LobMB
			existing.DataFreeMB = acc.DataFreeMB
			existing.TotalMB = acc.TotalMB
			storageByID[pID] = existing
		}

		for id, info := range storageByID {
			o := objs[byID[id]]
			nextMeta := WithObjectStorage(o.metadataJSON, info)
			if nextMeta == o.metadataJSON {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE db_objects SET metadata_json = ? WHERE id = ?`, nextMeta, id); err != nil {
				return fmt.Errorf("update db_object sizing %s: %w", id, err)
			}
		}
		return nil
	})
}
