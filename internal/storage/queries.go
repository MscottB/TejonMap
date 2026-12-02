package storage

import (
	"context"
	"database/sql"
	"fmt"

	"tejonmap/internal/secrets"
)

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
		var d DatabaseRecord
		var acc int
		if err := rows.Scan(&d.ID, &d.ServerID, &d.Name, &d.State, &acc, &d.Owner, &d.Collation, &d.SizeMB, &d.MetadataJSON, &d.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan database: %w", err)
		}
		d.Accessible = acc != 0
		out = append(out, d)
	}
	return out, rows.Err()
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
		var o DBObjectRecord
		var parent sql.NullString
		var enc int
		if err := rows.Scan(&o.ID, &o.DatabaseID, &o.SchemaName, &o.Name, &o.ObjectType, &parent,
			&o.RowEstimate, &o.Description, &enc, &o.MetadataJSON, &o.ContentHash, &o.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan db object: %w", err)
		}
		o.ParentObjectID = parent.String
		o.IsEncrypted = enc != 0
		out = append(out, o)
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
		var c ColumnRecord
		var nullable, pk int
		if err := rows.Scan(&c.ID, &c.ObjectID, &c.OrdinalPos, &c.Name, &c.DataType,
			&nullable, &pk, &c.DefaultExpr, &c.Description, &c.CheckOrEnumValues); err != nil {
			return nil, fmt.Errorf("scan column: %w", err)
		}
		c.IsNullable = nullable != 0
		c.IsPK = pk != 0
		out = append(out, c)
	}
	return out, rows.Err()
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
		var f ForeignKeyRecord
		if err := rows.Scan(&f.ID, &f.DatabaseID, &f.ConstraintName, &f.SrcObjectID, &f.SrcColumn, &f.DstObjectID, &f.DstColumn); err != nil {
			return nil, fmt.Errorf("scan foreign key: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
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
		var r RoutineRecord
		var enc int
		if err := rows.Scan(&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.RoutineType, &r.Signature,
			&r.Description, &r.Definition, &enc, &r.ContentHash, &r.LastSeenAt); err != nil {
			return nil, fmt.Errorf("scan routine: %w", err)
		}
		r.IsEncrypted = enc != 0
		if err := decryptStrings(s.vault, &r.Definition); err != nil {
			return nil, fmt.Errorf("decrypt routine %s: %w", r.ID, err)
		}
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
		SELECT id, server_id, database_id, member_principal_id, role_principal_id
		FROM principal_memberships WHERE server_id = ? ORDER BY id ASC`, serverID)
	if err != nil {
		return nil, fmt.Errorf("list memberships: %w", err)
	}
	defer rows.Close()

	out := make([]MembershipRecord, 0)
	for rows.Next() {
		var m MembershipRecord
		var dbID sql.NullString
		if err := rows.Scan(&m.ID, &m.ServerID, &dbID, &m.MemberPrincipalID, &m.RolePrincipalID); err != nil {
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
