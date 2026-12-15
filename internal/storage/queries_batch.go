package storage

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

const maxSQLiteInBatch = 400

// ListDBObjectsByIDs loads database objects matching ids in bounded SQLite IN batches.
func (s *Store) ListDBObjectsByIDs(ctx context.Context, ids []string) ([]DBObjectRecord, error) {
	chunks := chunkStrings(ids, maxSQLiteInBatch)
	if len(chunks) == 0 {
		return []DBObjectRecord{}, nil
	}

	out := make([]DBObjectRecord, 0, len(ids))
	for _, chunk := range chunks {
		placeholders, args := inPlaceholdersAndArgs(chunk)
		query := fmt.Sprintf(`
			SELECT id, database_id, schema_name, name, object_type, parent_object_id,
			       row_estimate, description, is_encrypted, metadata_json, content_hash, last_seen_at
			FROM db_objects WHERE id IN (%s)
			ORDER BY schema_name ASC, name ASC, id ASC`, placeholders)
		rows, err := s.exec().QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("list db objects by ids: %w", err)
		}
		for rows.Next() {
			o, err := scanDBObject(rows)
			if err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan db object: %w", err)
			}
			out = append(out, o)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	if len(chunks) > 1 {
		sort.Slice(out, func(i, j int) bool {
			if out[i].SchemaName != out[j].SchemaName {
				return out[i].SchemaName < out[j].SchemaName
			}
			if out[i].Name != out[j].Name {
				return out[i].Name < out[j].Name
			}
			return out[i].ID < out[j].ID
		})
	}
	return out, nil
}

// ListColumnsByObjectIDs loads columns for the given objectIDs in bounded SQLite IN batches.
func (s *Store) ListColumnsByObjectIDs(ctx context.Context, objectIDs []string) ([]ColumnRecord, error) {
	chunks := chunkStrings(objectIDs, maxSQLiteInBatch)
	if len(chunks) == 0 {
		return []ColumnRecord{}, nil
	}

	out := make([]ColumnRecord, 0)
	for _, chunk := range chunks {
		placeholders, args := inPlaceholdersAndArgs(chunk)
		query := fmt.Sprintf(`
			SELECT id, object_id, ordinal_pos, name, data_type, is_nullable,
			       is_pk, default_expr, description, check_or_enum_values
			FROM columns WHERE object_id IN (%s)
			ORDER BY object_id ASC, ordinal_pos ASC, name ASC, id ASC`, placeholders)
		rows, err := s.exec().QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("list columns by object ids: %w", err)
		}
		for rows.Next() {
			c, err := scanColumn(rows)
			if err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan column: %w", err)
			}
			out = append(out, c)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	if len(chunks) > 1 {
		sort.Slice(out, func(i, j int) bool {
			if out[i].ObjectID != out[j].ObjectID {
				return out[i].ObjectID < out[j].ObjectID
			}
			if out[i].OrdinalPos != out[j].OrdinalPos {
				return out[i].OrdinalPos < out[j].OrdinalPos
			}
			if out[i].Name != out[j].Name {
				return out[i].Name < out[j].Name
			}
			return out[i].ID < out[j].ID
		})
	}
	return out, nil
}

// ListRoutinesByIDs loads and decrypts routines matching ids in bounded SQLite IN batches.
func (s *Store) ListRoutinesByIDs(ctx context.Context, ids []string) ([]RoutineRecord, error) {
	chunks := chunkStrings(ids, maxSQLiteInBatch)
	if len(chunks) == 0 {
		return []RoutineRecord{}, nil
	}

	out := make([]RoutineRecord, 0, len(ids))
	for _, chunk := range chunks {
		placeholders, args := inPlaceholdersAndArgs(chunk)
		query := fmt.Sprintf(`
			SELECT id, database_id, schema_name, name, routine_type, signature,
			       description, definition, is_encrypted, content_hash, last_seen_at
			FROM routines WHERE id IN (%s)
			ORDER BY schema_name ASC, name ASC, id ASC`, placeholders)
		rows, err := s.exec().QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("list routines by ids: %w", err)
		}
		for rows.Next() {
			r, err := s.scanRoutine(rows)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	if len(chunks) > 1 {
		sort.Slice(out, func(i, j int) bool {
			if out[i].SchemaName != out[j].SchemaName {
				return out[i].SchemaName < out[j].SchemaName
			}
			if out[i].Name != out[j].Name {
				return out[i].Name < out[j].Name
			}
			return out[i].ID < out[j].ID
		})
	}
	return out, nil
}

// ListForeignKeysByDatabaseIDs loads foreign keys for the given dbIDs in bounded SQLite IN batches.
func (s *Store) ListForeignKeysByDatabaseIDs(ctx context.Context, dbIDs []string) ([]ForeignKeyRecord, error) {
	chunks := chunkStrings(dbIDs, maxSQLiteInBatch)
	if len(chunks) == 0 {
		return []ForeignKeyRecord{}, nil
	}

	out := make([]ForeignKeyRecord, 0)
	for _, chunk := range chunks {
		placeholders, args := inPlaceholdersAndArgs(chunk)
		query := fmt.Sprintf(`
			SELECT id, database_id, constraint_name, src_object_id, src_column, dst_object_id, dst_column
			FROM foreign_keys WHERE database_id IN (%s)
			ORDER BY constraint_name ASC, id ASC`, placeholders)
		rows, err := s.exec().QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("list foreign keys by database ids: %w", err)
		}
		for rows.Next() {
			f, err := scanForeignKey(rows)
			if err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("scan foreign key: %w", err)
			}
			out = append(out, f)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}

	if len(chunks) > 1 {
		sort.Slice(out, func(i, j int) bool {
			if out[i].ConstraintName != out[j].ConstraintName {
				return out[i].ConstraintName < out[j].ConstraintName
			}
			return out[i].ID < out[j].ID
		})
	}
	return out, nil
}

// ListDBObjectsByServer loads all cataloged objects across every database of serverID in a single query.
func (s *Store) ListDBObjectsByServer(ctx context.Context, serverID string) ([]DBObjectRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT o.id, o.database_id, o.schema_name, o.name, o.object_type, o.parent_object_id,
		       o.row_estimate, o.description, o.is_encrypted, o.metadata_json, o.content_hash, o.last_seen_at
		FROM db_objects o
		INNER JOIN databases d ON d.id = o.database_id
		WHERE d.server_id = ?
		ORDER BY o.database_id ASC, o.schema_name ASC, o.name ASC, o.id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list db objects by server: %w", err)
	}
	defer rows.Close()

	out := make([]DBObjectRecord, 0)
	for rows.Next() {
		o, err := scanDBObject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan db object: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListRoutinesMetadataByServer loads routine metadata across every database of serverID without decrypting definitions.
func (s *Store) ListRoutinesMetadataByServer(ctx context.Context, serverID string) ([]RoutineRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT r.id, r.database_id, r.schema_name, r.name, r.routine_type, r.signature,
		       r.description, r.is_encrypted, r.content_hash, r.last_seen_at
		FROM routines r
		INNER JOIN databases d ON d.id = r.database_id
		WHERE d.server_id = ?
		ORDER BY r.database_id ASC, r.schema_name ASC, r.name ASC, r.id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list routines metadata by server: %w", err)
	}
	defer rows.Close()

	out := make([]RoutineRecord, 0)
	for rows.Next() {
		var r RoutineRecord
		var enc int
		if err := rows.Scan(&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.RoutineType, &r.Signature,
			&r.Description, &enc, &r.ContentHash, &r.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan routine metadata: %w", err)
		}
		r.IsEncrypted = enc != 0
		r.Definition = ""
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRoutinesByServer loads and decrypts all routines across every database of serverID in a single query.
func (s *Store) ListRoutinesByServer(ctx context.Context, serverID string) ([]RoutineRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT r.id, r.database_id, r.schema_name, r.name, r.routine_type, r.signature,
		       r.description, r.definition, r.is_encrypted, r.content_hash, r.last_seen_at
		FROM routines r
		INNER JOIN databases d ON d.id = r.database_id
		WHERE d.server_id = ?
		ORDER BY r.database_id ASC, r.schema_name ASC, r.name ASC, r.id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list routines by server: %w", err)
	}
	defer rows.Close()

	out := make([]RoutineRecord, 0)
	for rows.Next() {
		r, err := s.scanRoutine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func chunkStrings(items []string, size int) [][]string {
	seen := make(map[string]struct{}, len(items))
	unique := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		unique = append(unique, item)
	}
	if len(unique) == 0 {
		return nil
	}
	chunks := make([][]string, 0, (len(unique)+size-1)/size)
	for start := 0; start < len(unique); start += size {
		end := start + size
		if end > len(unique) {
			end = len(unique)
		}
		chunks = append(chunks, unique[start:end])
	}
	return chunks
}

func inPlaceholdersAndArgs(chunk []string) (string, []any) {
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
	args := make([]any, len(chunk))
	for i, v := range chunk {
		args[i] = v
	}
	return placeholders, args
}
