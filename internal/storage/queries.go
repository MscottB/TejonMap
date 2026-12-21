package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"tejonmap/internal/secrets"
)

// GetDatabase retrieves a single database record by ID.
func (s *Store) GetDatabase(ctx context.Context, id string) (DatabaseRecord, error) {
	row := s.exec().QueryRowContext(ctx, `
		SELECT id, server_id, name, state, accessible, owner, collation, size_mb, metadata_json, last_seen_at
		FROM databases WHERE id = ?`, id)
	d, err := scanDatabase(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DatabaseRecord{}, err
		}
		return DatabaseRecord{}, fmt.Errorf("get database: %w", err)
	}
	return d, nil
}

// ListDatabases returns all databases belonging to serverID.
func (s *Store) ListDatabases(ctx context.Context, serverID string) ([]DatabaseRecord, error) {
	return s.queryDatabases(ctx, `
		SELECT id, server_id, name, state, accessible, owner, collation, size_mb, metadata_json, last_seen_at
		FROM databases WHERE server_id = ? ORDER BY name ASC, id ASC`, serverID)
}

// ListAllDatabases returns all databases across all servers.
func (s *Store) ListAllDatabases(ctx context.Context) ([]DatabaseRecord, error) {
	return s.queryDatabases(ctx, `
		SELECT id, server_id, name, state, accessible, owner, collation, size_mb, metadata_json, last_seen_at
		FROM databases ORDER BY server_id ASC, name ASC, id ASC`)
}

func (s *Store) queryDatabases(ctx context.Context, query string, args ...any) ([]DatabaseRecord, error) {
	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list databases: %w", err)
	}
	defer rows.Close()

	out := make([]DatabaseRecord, 0)
	for rows.Next() {
		d, err := scanDatabase(rows)
		if err != nil {
			return nil, fmt.Errorf("scan database: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDBObjectByID retrieves a single database object record by ID.
func (s *Store) GetDBObjectByID(ctx context.Context, id string) (DBObjectRecord, error) {
	row := s.exec().QueryRowContext(ctx, `
		SELECT id, database_id, schema_name, name, object_type, parent_object_id,
		       row_estimate, description, is_encrypted, metadata_json, content_hash, last_seen_at
		FROM db_objects WHERE id = ?`, id)
	o, err := scanDBObject(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return DBObjectRecord{}, err
		}
		return DBObjectRecord{}, fmt.Errorf("get db object: %w", err)
	}
	return o, nil
}

// ListDBObjects returns all objects belonging to databaseID.
func (s *Store) ListDBObjects(ctx context.Context, databaseID string) ([]DBObjectRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, database_id, schema_name, name, object_type, parent_object_id,
		       row_estimate, description, is_encrypted, metadata_json, content_hash, last_seen_at
		FROM db_objects WHERE database_id = ? ORDER BY schema_name ASC, name ASC, id ASC`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("list db objects: %w", err)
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

// SearchDBObjects performs a case-insensitive LIKE search across object name, schema, and description.
func (s *Store) SearchDBObjects(ctx context.Context, needle string, limit int) ([]SearchDBObjectRow, error) {
	trimmed := strings.TrimSpace(needle)
	if trimmed == "" {
		return []SearchDBObjectRow{}, nil
	}
	if limit <= 0 {
		limit = -1
	}
	pattern := escapeLikePattern(trimmed)
	rows, err := s.exec().QueryContext(ctx, `
		SELECT o.id, o.database_id, o.schema_name, o.name, o.object_type, o.parent_object_id,
		       o.row_estimate, o.description, o.is_encrypted, o.metadata_json, o.content_hash, o.last_seen_at,
		       d.server_id, s.name, d.name
		FROM db_objects o
		JOIN databases d ON d.id = o.database_id
		JOIN servers s ON s.id = d.server_id
		WHERE (unicode_lower(o.name) LIKE ? ESCAPE '\'
		    OR unicode_lower(o.schema_name) LIKE ? ESCAPE '\'
		    OR unicode_lower(o.description) LIKE ? ESCAPE '\')
		ORDER BY s.name ASC, d.name ASC, o.schema_name ASC, o.name ASC, o.id ASC
		LIMIT ?`, pattern, pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search db objects: %w", err)
	}
	defer rows.Close()

	out := make([]SearchDBObjectRow, 0)
	for rows.Next() {
		var r SearchDBObjectRow
		var parent sql.NullString
		var enc int
		if err := rows.Scan(
			&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.ObjectType, &parent,
			&r.RowEstimate, &r.Description, &enc, &r.MetadataJSON, &r.ContentHash, &r.LastSeenAt,
			&r.ServerID, &r.ServerName, &r.DatabaseName,
		); err != nil {
			return nil, fmt.Errorf("scan search db object: %w", err)
		}
		r.ParentObjectID = parent.String
		r.IsEncrypted = enc != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// SearchDBObjectsExact performs a case-insensitive exact-word search across object name,
// schema, schema.name, and description without applying a premature SQL LIMIT before filtering.
func (s *Store) SearchDBObjectsExact(ctx context.Context, needle string, limit int) ([]SearchDBObjectRow, error) {
	trimmed := strings.TrimSpace(needle)
	if trimmed == "" {
		return []SearchDBObjectRow{}, nil
	}
	lowerNeedle := strings.ToLower(trimmed)
	pattern := escapeLikePattern(trimmed)
	rows, err := s.exec().QueryContext(ctx, `
		SELECT o.id, o.database_id, o.schema_name, o.name, o.object_type, o.parent_object_id,
		       o.row_estimate, o.description, o.is_encrypted, o.metadata_json, o.content_hash, o.last_seen_at,
		       d.server_id, s.name, d.name
		FROM db_objects o
		JOIN databases d ON d.id = o.database_id
		JOIN servers s ON s.id = d.server_id
		WHERE (unicode_lower(o.name) LIKE ? ESCAPE '\'
		    OR unicode_lower(o.schema_name) LIKE ? ESCAPE '\'
		    OR unicode_lower(o.schema_name || '.' || o.name) LIKE ? ESCAPE '\'
		    OR unicode_lower(o.description) LIKE ? ESCAPE '\')
		ORDER BY
		    CASE
		      WHEN unicode_lower(o.name) = ? THEN 0
		      WHEN unicode_lower(o.schema_name || '.' || o.name) = ? THEN 1
		      ELSE 2
		    END,
		    s.name ASC, d.name ASC, o.schema_name ASC, o.name ASC, o.id ASC`,
		pattern, pattern, pattern, pattern, lowerNeedle, lowerNeedle)
	if err != nil {
		return nil, fmt.Errorf("search db objects exact: %w", err)
	}
	defer rows.Close()

	out := make([]SearchDBObjectRow, 0)
	for rows.Next() {
		var r SearchDBObjectRow
		var parent sql.NullString
		var enc int
		if err := rows.Scan(
			&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.ObjectType, &parent,
			&r.RowEstimate, &r.Description, &enc, &r.MetadataJSON, &r.ContentHash, &r.LastSeenAt,
			&r.ServerID, &r.ServerName, &r.DatabaseName,
		); err != nil {
			return nil, fmt.Errorf("scan search db object exact: %w", err)
		}
		r.ParentObjectID = parent.String
		r.IsEncrypted = enc != 0
		qualified := r.Name
		if r.SchemaName != "" {
			qualified = r.SchemaName + "." + r.Name
		}
		if !MatchesExactWordCI(r.Name, trimmed) &&
			!MatchesExactWordCI(r.SchemaName, trimmed) &&
			!MatchesExactWordCI(qualified, trimmed) &&
			!MatchesExactWordCI(r.Description, trimmed) {
			continue
		}
		out = append(out, r)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

// ListColumns returns all columns belonging to objectID ordered by ordinal position.
func (s *Store) ListColumns(ctx context.Context, objectID string) ([]ColumnRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, object_id, ordinal_pos, name, data_type, is_nullable,
		       is_pk, default_expr, description, check_or_enum_values
		FROM columns WHERE object_id = ? ORDER BY ordinal_pos ASC, name ASC, id ASC`, objectID)
	if err != nil {
		return nil, fmt.Errorf("list columns: %w", err)
	}
	defer rows.Close()

	out := make([]ColumnRecord, 0)
	for rows.Next() {
		c, err := scanColumn(rows)
		if err != nil {
			return nil, fmt.Errorf("scan column: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SearchColumns performs a case-insensitive LIKE search across column name, data type, description, and check values.
func (s *Store) SearchColumns(ctx context.Context, needle string, limit int) ([]SearchColumnRow, error) {
	trimmed := strings.TrimSpace(needle)
	if trimmed == "" {
		return []SearchColumnRow{}, nil
	}
	if limit <= 0 {
		limit = -1
	}
	pattern := escapeLikePattern(trimmed)
	rows, err := s.exec().QueryContext(ctx, `
		SELECT c.id, c.object_id, c.ordinal_pos, c.name, c.data_type, c.is_nullable,
		       c.is_pk, c.default_expr, c.description, c.check_or_enum_values,
		       d.server_id, s.name, o.database_id, d.name, o.schema_name, o.name
		FROM columns c
		JOIN db_objects o ON o.id = c.object_id
		JOIN databases d ON d.id = o.database_id
		JOIN servers s ON s.id = d.server_id
		WHERE (unicode_lower(c.name) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.data_type) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.description) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.check_or_enum_values) LIKE ? ESCAPE '\')
		ORDER BY s.name ASC, d.name ASC, o.schema_name ASC, o.name ASC, c.ordinal_pos ASC, c.name ASC, c.id ASC
		LIMIT ?`, pattern, pattern, pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search columns: %w", err)
	}
	defer rows.Close()

	out := make([]SearchColumnRow, 0)
	for rows.Next() {
		var r SearchColumnRow
		var nullable, pk int
		if err := rows.Scan(
			&r.ID, &r.ObjectID, &r.OrdinalPos, &r.Name, &r.DataType,
			&nullable, &pk, &r.DefaultExpr, &r.Description, &r.CheckOrEnumValues,
			&r.ServerID, &r.ServerName, &r.DatabaseID, &r.DatabaseName, &r.SchemaName, &r.ObjectName,
		); err != nil {
			return nil, fmt.Errorf("scan search column: %w", err)
		}
		r.IsNullable = nullable != 0
		r.IsPK = pk != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// SearchColumnsExact performs a case-insensitive exact-word search across column name,
// data type, description, and check/enum values without premature SQL truncation.
func (s *Store) SearchColumnsExact(ctx context.Context, needle string, limit int) ([]SearchColumnRow, error) {
	trimmed := strings.TrimSpace(needle)
	if trimmed == "" {
		return []SearchColumnRow{}, nil
	}
	lowerNeedle := strings.ToLower(trimmed)
	pattern := escapeLikePattern(trimmed)
	rows, err := s.exec().QueryContext(ctx, `
		SELECT c.id, c.object_id, c.ordinal_pos, c.name, c.data_type, c.is_nullable,
		       c.is_pk, c.default_expr, c.description, c.check_or_enum_values,
		       d.server_id, s.name, o.database_id, d.name, o.schema_name, o.name, o.object_type
		FROM columns c
		JOIN db_objects o ON o.id = c.object_id
		JOIN databases d ON d.id = o.database_id
		JOIN servers s ON s.id = d.server_id
		WHERE (unicode_lower(c.name) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.data_type) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.description) LIKE ? ESCAPE '\'
		    OR unicode_lower(c.check_or_enum_values) LIKE ? ESCAPE '\')
		ORDER BY
		    CASE WHEN unicode_lower(c.name) = ? THEN 0 ELSE 1 END,
		    s.name ASC, d.name ASC, o.schema_name ASC, o.name ASC, c.ordinal_pos ASC, c.name ASC, c.id ASC`,
		pattern, pattern, pattern, pattern, lowerNeedle)
	if err != nil {
		return nil, fmt.Errorf("search columns exact: %w", err)
	}
	defer rows.Close()

	out := make([]SearchColumnRow, 0)
	for rows.Next() {
		var r SearchColumnRow
		var nullable, pk int
		if err := rows.Scan(
			&r.ID, &r.ObjectID, &r.OrdinalPos, &r.Name, &r.DataType,
			&nullable, &pk, &r.DefaultExpr, &r.Description, &r.CheckOrEnumValues,
			&r.ServerID, &r.ServerName, &r.DatabaseID, &r.DatabaseName, &r.SchemaName, &r.ObjectName, &r.ObjectType,
		); err != nil {
			return nil, fmt.Errorf("scan search column exact: %w", err)
		}
		r.IsNullable = nullable != 0
		r.IsPK = pk != 0
		if !MatchesExactWordCI(r.Name, trimmed) &&
			!MatchesExactWordCI(r.DataType, trimmed) &&
			!MatchesExactWordCI(r.Description, trimmed) &&
			!MatchesExactWordCI(r.CheckOrEnumValues, trimmed) {
			continue
		}
		out = append(out, r)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

// FindColumnsByExactName finds all columns with the exact same name (case-insensitive)
// across the vault excluding excludeObjectID, prioritizing same database, then same server, then PKs.
// Returns the capped slice alongside the total matching count.
func (s *Store) FindColumnsByExactName(ctx context.Context, columnName, excludeObjectID, preferDatabaseID, preferServerID string, limit int) ([]SearchColumnRow, int, error) {
	trimmed := strings.TrimSpace(columnName)
	if trimmed == "" {
		return []SearchColumnRow{}, 0, nil
	}
	lowerName := strings.ToLower(trimmed)

	var total int
	if err := s.exec().QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM columns c
		JOIN db_objects o ON o.id = c.object_id
		WHERE unicode_lower(c.name) = ? AND c.object_id != ?`, lowerName, excludeObjectID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count columns by exact name: %w", err)
	}
	if total == 0 {
		return []SearchColumnRow{}, 0, nil
	}
	sqlLimit := limit
	if sqlLimit <= 0 {
		sqlLimit = -1
	}

	rows, err := s.exec().QueryContext(ctx, `
		SELECT c.id, c.object_id, c.ordinal_pos, c.name, c.data_type, c.is_nullable,
		       c.is_pk, c.default_expr, c.description, c.check_or_enum_values,
		       d.server_id, s.name, o.database_id, d.name, o.schema_name, o.name, o.object_type
		FROM columns c
		JOIN db_objects o ON o.id = c.object_id
		JOIN databases d ON d.id = o.database_id
		JOIN servers s ON s.id = d.server_id
		WHERE unicode_lower(c.name) = ? AND c.object_id != ?
		ORDER BY
		    CASE
		      WHEN o.database_id = ? THEN 0
		      WHEN d.server_id = ? THEN 1
		      ELSE 2
		    END,
		    c.is_pk DESC,
		    s.name ASC, d.name ASC, o.schema_name ASC, o.name ASC, c.ordinal_pos ASC, c.id ASC
		LIMIT ?`, lowerName, excludeObjectID, preferDatabaseID, preferServerID, sqlLimit)
	if err != nil {
		return nil, 0, fmt.Errorf("find columns by exact name: %w", err)
	}
	defer rows.Close()

	out := make([]SearchColumnRow, 0)
	for rows.Next() {
		var r SearchColumnRow
		var nullable, pk int
		if err := rows.Scan(
			&r.ID, &r.ObjectID, &r.OrdinalPos, &r.Name, &r.DataType,
			&nullable, &pk, &r.DefaultExpr, &r.Description, &r.CheckOrEnumValues,
			&r.ServerID, &r.ServerName, &r.DatabaseID, &r.DatabaseName, &r.SchemaName, &r.ObjectName, &r.ObjectType,
		); err != nil {
			return nil, 0, fmt.Errorf("scan column by exact name: %w", err)
		}
		r.IsNullable = nullable != 0
		r.IsPK = pk != 0
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// ListForeignKeys returns all foreign keys belonging to databaseID.
func (s *Store) ListForeignKeys(ctx context.Context, databaseID string) ([]ForeignKeyRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, database_id, constraint_name, src_object_id, src_column, dst_object_id, dst_column
		FROM foreign_keys WHERE database_id = ? ORDER BY constraint_name ASC, id ASC`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("list foreign keys: %w", err)
	}
	defer rows.Close()

	out := make([]ForeignKeyRecord, 0)
	for rows.Next() {
		f, err := scanForeignKey(rows)
		if err != nil {
			return nil, fmt.Errorf("scan foreign key: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetRoutineByID retrieves and decrypts a single routine record by ID.
func (s *Store) GetRoutineByID(ctx context.Context, id string) (RoutineRecord, error) {
	row := s.exec().QueryRowContext(ctx, `
		SELECT id, database_id, schema_name, name, routine_type, signature,
		       description, definition, is_encrypted, content_hash, last_seen_at
		FROM routines WHERE id = ?`, id)
	r, err := s.scanRoutine(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RoutineRecord{}, err
		}
		return RoutineRecord{}, fmt.Errorf("get routine: %w", err)
	}
	return r, nil
}

// ListRoutines returns all routines belonging to databaseID with definitions decrypted.
func (s *Store) ListRoutines(ctx context.Context, databaseID string) ([]RoutineRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, database_id, schema_name, name, routine_type, signature,
		       description, definition, is_encrypted, content_hash, last_seen_at
		FROM routines WHERE database_id = ? ORDER BY schema_name ASC, name ASC, id ASC`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("list routines: %w", err)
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

// ListRoutinesMetadata returns routine metadata for databaseID without decrypting definitions.
func (s *Store) ListRoutinesMetadata(ctx context.Context, databaseID string) ([]RoutineRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, database_id, schema_name, name, routine_type, signature,
		       description, is_encrypted, content_hash, last_seen_at
		FROM routines WHERE database_id = ? ORDER BY schema_name ASC, name ASC, id ASC`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("list routines metadata: %w", err)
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

// ListPrincipals returns all server- and database-level principals for serverID.
func (s *Store) ListPrincipals(ctx context.Context, serverID string) ([]PrincipalRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, database_id, name, principal_type, is_superuser_or_sysadmin, is_disabled, metadata_json
		FROM principals WHERE server_id = ? ORDER BY name ASC, id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list principals: %w", err)
	}
	defer rows.Close()

	out := make([]PrincipalRecord, 0)
	for rows.Next() {
		var p PrincipalRecord
		var dbID sql.NullString
		var super, disabled int
		if err := rows.Scan(&p.ID, &p.ServerID, &dbID, &p.Name, &p.PrincipalType, &super, &disabled, &p.MetadataJSON); err != nil {
			return nil, fmt.Errorf("scan principal: %w", err)
		}
		p.DatabaseID = dbID.String
		p.IsSuperuserOrSysadmin = super != 0
		p.IsDisabled = disabled != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListMemberships returns all principal memberships for serverID.
func (s *Store) ListMemberships(ctx context.Context, serverID string) ([]MembershipRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, database_id, member_principal_id, role_principal_id, metadata_json
		FROM principal_memberships WHERE server_id = ? ORDER BY id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}
	defer rows.Close()

	out := make([]MembershipRecord, 0)
	for rows.Next() {
		var m MembershipRecord
		var dbID sql.NullString
		if err := rows.Scan(&m.ID, &m.ServerID, &dbID, &m.MemberPrincipalID, &m.RolePrincipalID, &m.MetadataJSON); err != nil {
			return nil, fmt.Errorf("scan membership: %w", err)
		}
		m.DatabaseID = dbID.String
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListPermissions returns all permissions for serverID.
func (s *Store) ListPermissions(ctx context.Context, serverID string) ([]PermissionRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, database_id, principal_id, scope_type, object_name, permission_name, state
		FROM permissions WHERE server_id = ? ORDER BY id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", err)
	}
	defer rows.Close()

	out := make([]PermissionRecord, 0)
	for rows.Next() {
		var p PermissionRecord
		var dbID sql.NullString
		if err := rows.Scan(&p.ID, &p.ServerID, &dbID, &p.PrincipalID, &p.ScopeType, &p.ObjectName, &p.PermissionName, &p.State); err != nil {
			return nil, fmt.Errorf("scan permission: %w", err)
		}
		p.DatabaseID = dbID.String
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListExternalLinks returns all external links originating from serverID with sensitive fields decrypted.
func (s *Store) ListExternalLinks(ctx context.Context, serverID string) ([]ExternalLinkRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, source_server_id, source_database_id, link_type, name, provider,
		       target_raw, target_host, target_db, resolved_server_id, resolved_database_id, metadata_json
		FROM external_links WHERE source_server_id = ? ORDER BY name ASC, id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list external links: %w", err)
	}
	defer rows.Close()

	out := make([]ExternalLinkRecord, 0)
	for rows.Next() {
		var l ExternalLinkRecord
		var srcDB, resSrv, resDB sql.NullString
		if err := rows.Scan(&l.ID, &l.SourceServerID, &srcDB, &l.LinkType, &l.Name, &l.Provider,
			&l.TargetRaw, &l.TargetHost, &l.TargetDB, &resSrv, &resDB, &l.MetadataJSON); err != nil {
			return nil, fmt.Errorf("scan external link: %w", err)
		}
		l.SourceDatabaseID = srcDB.String
		l.ResolvedServerID = resSrv.String
		l.ResolvedDatabaseID = resDB.String
		if err := decryptStrings(s.vault, &l.TargetRaw, &l.TargetHost, &l.MetadataJSON); err != nil {
			return nil, fmt.Errorf("decrypt external link %s: %w", l.ID, err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ListCodeReferences returns all code references for databaseID with raw target fields decrypted.
func (s *Store) ListCodeReferences(ctx context.Context, databaseID string) ([]CodeReferenceRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, source_database_id, source_routine_or_object_name, source_type,
		       target_server_raw, target_db_raw, target_schema_raw, target_object_raw,
		       ref_kind, resolved_server_id, resolved_database_id
		FROM code_references WHERE source_database_id = ? ORDER BY id ASC`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("list code references: %w", err)
	}
	defer rows.Close()

	out := make([]CodeReferenceRecord, 0)
	for rows.Next() {
		var r CodeReferenceRecord
		var resSrv, resDB sql.NullString
		if err := rows.Scan(&r.ID, &r.SourceDatabaseID, &r.SourceRoutineOrObjectName, &r.SourceType,
			&r.TargetServerRaw, &r.TargetDBRaw, &r.TargetSchemaRaw, &r.TargetObjectRaw,
			&r.RefKind, &resSrv, &resDB); err != nil {
			return nil, fmt.Errorf("scan code reference: %w", err)
		}
		r.ResolvedServerID = resSrv.String
		r.ResolvedDatabaseID = resDB.String
		if err := decryptStrings(s.vault, &r.TargetServerRaw, &r.TargetDBRaw, &r.TargetSchemaRaw, &r.TargetObjectRaw); err != nil {
			return nil, fmt.Errorf("decrypt code reference %s: %w", r.ID, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListSessionSnapshots returns all session snapshots for serverID with client identity fields decrypted.
func (s *Store) ListSessionSnapshots(ctx context.Context, serverID string) ([]SessionSnapshotRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, scan_run_id, server_id, captured_at, database_name,
		       login_name, client_host, client_ip, app_name, session_count
		FROM session_snapshots WHERE server_id = ? ORDER BY captured_at DESC, id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list session snapshots: %w", err)
	}
	defer rows.Close()

	out := make([]SessionSnapshotRecord, 0)
	for rows.Next() {
		var ss SessionSnapshotRecord
		if err := rows.Scan(&ss.ID, &ss.ScanRunID, &ss.ServerID, &ss.CapturedAt, &ss.DatabaseName,
			&ss.LoginName, &ss.ClientHost, &ss.ClientIP, &ss.AppName, &ss.SessionCount); err != nil {
			return nil, fmt.Errorf("scan session snapshot: %w", err)
		}
		if err := decryptStrings(s.vault, &ss.LoginName, &ss.ClientHost, &ss.ClientIP); err != nil {
			return nil, fmt.Errorf("decrypt session snapshot %s: %w", ss.ID, err)
		}
		out = append(out, ss)
	}
	return out, rows.Err()
}

// ListActivityStats returns routine execution and job history statistics for a server.
func (s *Store) ListActivityStats(ctx context.Context, serverID string) ([]ActivityStatRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, kind, database_name, schema_name, name, enabled, run_count, fail_count,
		       window_seconds, last_run_at, last_status, last_failed_at, last_error, captured_at
		FROM activity_stats WHERE server_id = ? ORDER BY kind, fail_count DESC, run_count DESC, name`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list activity stats: %w", err)
	}
	defer rows.Close()

	out := make([]ActivityStatRecord, 0)
	for rows.Next() {
		var a ActivityStatRecord
		if err := rows.Scan(&a.ID, &a.ServerID, &a.Kind, &a.DatabaseName, &a.SchemaName, &a.Name, &a.Enabled, &a.RunCount, &a.FailCount,
			&a.WindowSeconds, &a.LastRunAt, &a.LastStatus, &a.LastFailedAt, &a.LastError, &a.CapturedAt); err != nil {
			return nil, fmt.Errorf("scan activity stat: %w", err)
		}
		if err := decryptStrings(s.vault, &a.LastError); err != nil {
			return nil, fmt.Errorf("decrypt activity stat %s: %w", a.ID, err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListActivityCaptures returns, per kind ("routine", "job"), when the last scan read it successfully
// and the notes explaining what could not be read.
func (s *Store) ListActivityCaptures(ctx context.Context, serverID string) (map[string]ActivityCapture, error) {
	rows, err := s.exec().QueryContext(ctx, `SELECT kind, captured_at, detail FROM activity_captures WHERE server_id = ?`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list activity captures: %w", err)
	}
	defer rows.Close()
	out := map[string]ActivityCapture{}
	for rows.Next() {
		var kind, at, detail string
		if err := rows.Scan(&kind, &at, &detail); err != nil {
			return nil, fmt.Errorf("scan activity capture: %w", err)
		}
		c := ActivityCapture{CapturedAt: at}
		if detail != "" {
			c.Notes = strings.Split(detail, "\n")
		}
		out[kind] = c
	}
	return out, rows.Err()
}

func encryptStrings(vault *secrets.Vault, ptrs ...*string) error {
	for _, p := range ptrs {
		enc, err := vault.Encrypt(*p)
		if err != nil {
			return err
		}
		*p = enc
	}
	return nil
}

func decryptStrings(vault *secrets.Vault, ptrs ...*string) error {
	for _, p := range ptrs {
		dec, err := vault.Decrypt(*p)
		if err != nil {
			return err
		}
		*p = dec
	}
	return nil
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(s)) + "%"
}

func scanDatabase(row rowScanner) (DatabaseRecord, error) {
	var d DatabaseRecord
	var acc int
	if err := row.Scan(&d.ID, &d.ServerID, &d.Name, &d.State, &acc, &d.Owner, &d.Collation, &d.SizeMB, &d.MetadataJSON, &d.LastSeenAt); err != nil {
		return DatabaseRecord{}, err
	}
	d.Accessible = acc != 0
	return d, nil
}

func scanDBObject(row rowScanner) (DBObjectRecord, error) {
	var o DBObjectRecord
	var parent sql.NullString
	var enc int
	if err := row.Scan(&o.ID, &o.DatabaseID, &o.SchemaName, &o.Name, &o.ObjectType, &parent,
		&o.RowEstimate, &o.Description, &enc, &o.MetadataJSON, &o.ContentHash, &o.LastSeenAt); err != nil {
		return DBObjectRecord{}, err
	}
	o.ParentObjectID = parent.String
	o.IsEncrypted = enc != 0
	return o, nil
}

func scanColumn(row rowScanner) (ColumnRecord, error) {
	var c ColumnRecord
	var nullable, pk int
	if err := row.Scan(&c.ID, &c.ObjectID, &c.OrdinalPos, &c.Name, &c.DataType,
		&nullable, &pk, &c.DefaultExpr, &c.Description, &c.CheckOrEnumValues); err != nil {
		return ColumnRecord{}, err
	}
	c.IsNullable = nullable != 0
	c.IsPK = pk != 0
	return c, nil
}

func scanForeignKey(row rowScanner) (ForeignKeyRecord, error) {
	var f ForeignKeyRecord
	if err := row.Scan(&f.ID, &f.DatabaseID, &f.ConstraintName, &f.SrcObjectID, &f.SrcColumn, &f.DstObjectID, &f.DstColumn); err != nil {
		return ForeignKeyRecord{}, err
	}
	return f, nil
}

// ListHistoricalServerIDs returns distinct non-empty server IDs referenced by current servers
// or historical records so orphaned keyring credentials can be migrated and purged safely.
func (s *Store) ListHistoricalServerIDs(ctx context.Context) ([]string, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT DISTINCT id FROM (
			SELECT id FROM servers
			UNION
			SELECT server_id AS id FROM db_baselines WHERE server_id IS NOT NULL
			UNION
			SELECT server_id AS id FROM security_audit_log
			UNION
			SELECT server_id AS id FROM catalog_bookmarks
			UNION
			SELECT source_server_id AS id FROM manual_links
			UNION
			SELECT target_server_id AS id FROM manual_links
			UNION
			SELECT asset_key AS id FROM application_assets WHERE asset_kind = 'server'
		)
		WHERE TRIM(id) != ''
		ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list historical server ids: %w", err)
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan historical server id: %w", err)
		}
		out = append(out, strings.TrimSpace(id))
	}
	return out, rows.Err()
}

func (s *Store) scanRoutine(row rowScanner) (RoutineRecord, error) {
	var r RoutineRecord
	var enc int
	if err := row.Scan(&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.RoutineType, &r.Signature,
		&r.Description, &r.Definition, &enc, &r.ContentHash, &r.LastSeenAt); err != nil {
		return RoutineRecord{}, err
	}
	r.IsEncrypted = enc != 0
	if err := decryptStrings(s.vault, &r.Definition); err != nil {
		return RoutineRecord{}, fmt.Errorf("decrypt routine %s: %w", r.ID, err)
	}
	return r, nil
}
