package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"tejonmap/internal/secrets"
)

// ReplaceServerMeta atomically upserts databases (optionally pruning missing ones) and
// non-destructively replaces server-level principals, memberships, permissions, external links,
// and session snapshots unless flagged failed or PreserveSecurity is set.
func (s *Store) ReplaceServerMeta(ctx context.Context, serverID string, meta ServerMetaSnapshot) error {
	if serverID == "" {
		return errors.New("serverID must not be empty")
	}
	scannedAt := meta.ScannedAt
	if scannedAt == "" {
		scannedAt = nowUTC()
	}

	return s.withTx(ctx, "ReplaceServerMeta", func(tx sqlExecutor) error {
		keepDBIDs := make([]any, 0, len(meta.Databases)+1)
		keepDBIDs = append(keepDBIDs, serverID)
		for _, dbRec := range meta.Databases {
			if dbRec.ServerID == "" {
				dbRec.ServerID = serverID
			}
			if dbRec.LastSeenAt == "" {
				dbRec.LastSeenAt = scannedAt
			}
			keepDBIDs = append(keepDBIDs, dbRec.ID)
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO databases (id, server_id, name, state, accessible, owner, collation, size_mb, metadata_json, last_seen_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					name = excluded.name,
					state = excluded.state,
					accessible = excluded.accessible,
					owner = excluded.owner,
					collation = excluded.collation,
					size_mb = excluded.size_mb,
					metadata_json = excluded.metadata_json,
					last_seen_at = excluded.last_seen_at`,
				dbRec.ID, dbRec.ServerID, dbRec.Name, dbRec.State, boolToInt(dbRec.Accessible),
				dbRec.Owner, dbRec.Collation, dbRec.SizeMB, dbRec.MetadataJSON, dbRec.LastSeenAt); err != nil {
				return fmt.Errorf("upsert database %s: %w", dbRec.ID, err)
			}
		}

		if meta.PruneMissingDatabases {
			if len(meta.Databases) == 0 {
				if _, err := tx.ExecContext(ctx, `
					UPDATE databases
					SET state = ?, accessible = 0
					WHERE server_id = ?`,
					DatabaseStateNotVisibleInLastScan, serverID); err != nil {
					return fmt.Errorf("mark server databases not visible: %w", err)
				}
			} else {
				placeholders := strings.TrimSuffix(strings.Repeat("?,", len(meta.Databases)), ",")
				args := make([]any, 0, len(keepDBIDs)+1)
				args = append(args, DatabaseStateNotVisibleInLastScan)
				args = append(args, keepDBIDs...)
				query := fmt.Sprintf(`
					UPDATE databases
					SET state = ?, accessible = 0
					WHERE server_id = ? AND id NOT IN (%s)`, placeholders)
				if _, err := tx.ExecContext(ctx, query, args...); err != nil {
					return fmt.Errorf("mark missing databases not visible: %w", err)
				}
			}
		}

		if !meta.PreserveSecurity {
			skipFallbackServerSecurity := false
			if meta.PrincipalsFallbackOnly {
				var existingCount int
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM principals WHERE server_id = ? AND database_id IS NULL`, serverID).Scan(&existingCount); err != nil {
					return fmt.Errorf("count existing server principals: %w", err)
				}
				if existingCount > 0 {
					skipFallbackServerSecurity = true
				}
			}
			if !skipFallbackServerSecurity {
				if !meta.PrincipalsFailed {
					// Upsert/prune instead of DELETE+INSERT so SQLite ON DELETE CASCADE never wipes DB-level permissions attached to server principals (MySQL).
					if err := upsertPrincipalsAndPruneMissing(ctx, tx, serverID, "", meta.Principals); err != nil {
						return err
					}
					if !meta.PermissionsFailed {
						if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE server_id = ? AND database_id IS NULL`, serverID); err != nil {
							return fmt.Errorf("clear server permissions: %w", err)
						}
						if err := insertPermissions(ctx, tx, serverID, "", meta.Permissions); err != nil {
							return err
						}
					}
					if !meta.MembershipsFailed {
						if _, err := tx.ExecContext(ctx, `DELETE FROM principal_memberships WHERE server_id = ? AND database_id IS NULL`, serverID); err != nil {
							return fmt.Errorf("clear server memberships: %w", err)
						}
						if err := insertMemberships(ctx, tx, serverID, "", meta.Memberships); err != nil {
							return err
						}
					}
				} else if !meta.PermissionsFailed {
					if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE server_id = ? AND database_id IS NULL`, serverID); err != nil {
						return fmt.Errorf("clear server permissions: %w", err)
					}
					if err := insertPermissions(ctx, tx, serverID, "", meta.Permissions); err != nil {
						return err
					}
				}
			}
		}

		if !meta.LinksFailed {
			if meta.JobStepsFailed {
				if _, err := tx.ExecContext(ctx, `DELETE FROM external_links WHERE source_server_id = ? AND source_database_id IS NULL AND link_type != 'job_step'`, serverID); err != nil {
					return fmt.Errorf("clear non-job server external links: %w", err)
				}
			} else {
				if _, err := tx.ExecContext(ctx, `DELETE FROM external_links WHERE source_server_id = ? AND source_database_id IS NULL`, serverID); err != nil {
					return fmt.Errorf("clear server external links: %w", err)
				}
			}
			if err := insertExternalLinks(ctx, tx, s.vault, serverID, "", meta.ExternalLinks); err != nil {
				return err
			}
		}

		if !meta.SessionsFailed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM session_snapshots WHERE server_id = ?`, serverID); err != nil {
				return fmt.Errorf("clear server session snapshots: %w", err)
			}
			if err := insertSessions(ctx, tx, s.vault, serverID, meta.Sessions); err != nil {
				return err
			}
		}

		captured := map[string]bool{}
		recordCapture := func(kind, at string) error {
			captured[kind] = true
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO activity_captures (server_id, kind, captured_at, detail) VALUES (?, ?, ?, ?)`,
				serverID, kind, at, strings.Join(meta.ActivityNotes[kind], "\n")); err != nil {
				return fmt.Errorf("record activity capture (%s): %w", kind, err)
			}
			return nil
		}
		clearStats := func(kind string) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM activity_stats WHERE server_id = ? AND kind = ?`, serverID, kind); err != nil {
				return fmt.Errorf("clear activity stats (%s): %w", kind, err)
			}
			return nil
		}
		for _, kind := range meta.ActivityKinds {
			if err := clearStats(kind); err != nil {
				return err
			}
			if err := recordCapture(kind, scannedAt); err != nil {
				return err
			}
		}
		for _, kind := range meta.ActivityPerDB {
			// The rows come with each database scan; here only drop those of databases that are gone.
			if _, err := tx.ExecContext(ctx, `DELETE FROM activity_stats WHERE server_id = ? AND kind = ?
				AND database_name NOT IN (SELECT name FROM databases WHERE server_id = ?)`, serverID, kind, serverID); err != nil {
				return fmt.Errorf("prune activity stats (%s): %w", kind, err)
			}
			if err := recordCapture(kind, scannedAt); err != nil {
				return err
			}
		}
		for kind := range meta.ActivityNotes {
			if captured[kind] {
				continue
			}
			// A note without a capture: the server could not give this kind at all.
			if err := clearStats(kind); err != nil {
				return err
			}
			if err := recordCapture(kind, ""); err != nil {
				return err
			}
		}
		for _, a := range meta.Activity {
			if err := s.insertActivityStat(ctx, tx, serverID, a); err != nil {
				return err
			}
		}

		for _, u := range meta.UsageStats {
			if err := upsertObjectUsageStat(ctx, tx, serverID, u); err != nil {
				return err
			}
		}

		return nil
	})
}

func (s *Store) insertActivityStat(ctx context.Context, tx sqlExecutor, serverID string, a ActivityStatRecord) error {
	// Job error text can quote connection strings or data, so it is stored encrypted.
	if err := encryptStrings(s.vault, &a.LastError); err != nil {
		return fmt.Errorf("encrypt activity stat %s: %w", a.ID, err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO activity_stats (
			id, server_id, kind, database_name, schema_name, name, enabled, run_count, fail_count,
			window_seconds, last_run_at, last_status, last_failed_at, last_error, captured_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, serverID, a.Kind, a.DatabaseName, a.SchemaName, a.Name, a.Enabled, a.RunCount, a.FailCount,
		a.WindowSeconds, a.LastRunAt, a.LastStatus, a.LastFailedAt, a.LastError, a.CapturedAt); err != nil {
		return fmt.Errorf("insert activity stat %s: %w", a.ID, err)
	}
	return nil
}

// ReplaceDatabaseActivity replaces one database's activity rows of a kind, for engines that keep
// those counters per database (PostgreSQL function calls).
func (s *Store) ReplaceDatabaseActivity(ctx context.Context, serverID, dbName, kind string, stats []ActivityStatRecord) error {
	return s.withTx(ctx, "ReplaceDatabaseActivity", func(tx sqlExecutor) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM activity_stats WHERE server_id = ? AND kind = ? AND database_name = ?`, serverID, kind, dbName); err != nil {
			return fmt.Errorf("clear activity stats (%s/%s): %w", kind, dbName, err)
		}
		for _, a := range stats {
			if err := s.insertActivityStat(ctx, tx, serverID, a); err != nil {
				return err
			}
		}
		if len(stats) == 0 {
			return nil
		}
		// Counters exist, so someone's sessions do track calls even if the scan account's did not.
		_, err := tx.ExecContext(ctx, `
			INSERT INTO activity_captures (server_id, kind, captured_at, detail) VALUES (?, ?, ?, '')
			ON CONFLICT(server_id, kind) DO UPDATE SET captured_at = excluded.captured_at, detail = ''
			WHERE activity_captures.captured_at = ''`, serverID, kind, nowUTC())
		if err != nil {
			return fmt.Errorf("record activity capture (%s): %w", kind, err)
		}
		return nil
	})
}

// ReplaceDatabaseSnapshot atomically replaces catalog objects, columns, foreign keys,
// and non-destructively replaces routines/code references, DB-level security, and DB external links
// when their corresponding failure/preservation flags are false.
func (s *Store) ReplaceDatabaseSnapshot(ctx context.Context, dbID string, snap DatabaseSnapshot) error {
	if dbID == "" {
		return errors.New("dbID must not be empty")
	}

	return s.withTx(ctx, "ReplaceDatabaseSnapshot", func(tx sqlExecutor) error {
		var dbServerID string
		if err := tx.QueryRowContext(ctx, `SELECT server_id FROM databases WHERE id = ?`, dbID).Scan(&dbServerID); err != nil {
			return fmt.Errorf("lookup database %s: %w", dbID, err)
		}
		serverID := snap.ServerID
		if serverID == "" {
			serverID = dbServerID
		}
		if snap.DatabaseMetadataJSON != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE databases SET metadata_json = ? WHERE id = ?`, snap.DatabaseMetadataJSON, dbID); err != nil {
				return fmt.Errorf("update database metadata %s: %w", dbID, err)
			}
		}
		if snap.DatabaseSizeMB > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE databases SET size_mb = ? WHERE id = ?`, snap.DatabaseSizeMB, dbID); err != nil {
				return fmt.Errorf("update database size %s: %w", dbID, err)
			}
		}

		prevConstraints := make(map[string]string)
		prevObjStorage := make(map[string]ObjectStorageInfo)
		if !snap.PreserveObjects {
			if snap.PreserveObjectStorage {
				sRows, err := tx.QueryContext(ctx, `SELECT id, metadata_json FROM db_objects WHERE database_id = ? AND metadata_json != ''`, dbID)
				if err != nil {
					return fmt.Errorf("snapshot previous object storage: %w", err)
				}
				for sRows.Next() {
					var oid, meta string
					if err := sRows.Scan(&oid, &meta); err != nil {
						_ = sRows.Close()
						return fmt.Errorf("scan previous object storage: %w", err)
					}
					if info, ok := ExtractObjectStorage(meta); ok {
						prevObjStorage[oid] = info
					}
				}
				if err := sRows.Err(); err != nil {
					_ = sRows.Close()
					return fmt.Errorf("iterate previous object storage: %w", err)
				}
				_ = sRows.Close()
			}
			if snap.ConstraintsFailed {
				cRows, err := tx.QueryContext(ctx, `
					SELECT c.object_id, c.name, c.check_or_enum_values
					FROM columns c
					JOIN db_objects o ON o.id = c.object_id
					WHERE o.database_id = ? AND c.check_or_enum_values != ''`, dbID)
				if err != nil {
					return fmt.Errorf("snapshot previous column constraints: %w", err)
				}
				for cRows.Next() {
					var oid, colName, expr string
					if err := cRows.Scan(&oid, &colName, &expr); err != nil {
						_ = cRows.Close()
						return fmt.Errorf("scan previous column constraint: %w", err)
					}
					prevConstraints[oid+"\x00"+colName] = expr
				}
				if err := cRows.Err(); err != nil {
					_ = cRows.Close()
					return fmt.Errorf("iterate previous column constraints: %w", err)
				}
				_ = cRows.Close()
			}

			for _, stmt := range []string{
				`DELETE FROM foreign_keys WHERE database_id = ?`,
				`DELETE FROM columns WHERE object_id IN (SELECT id FROM db_objects WHERE database_id = ?)`,
				`DELETE FROM db_objects WHERE database_id = ?`,
			} {
				if _, err := tx.ExecContext(ctx, stmt, dbID); err != nil {
					return fmt.Errorf("clear database core catalog: %w", err)
				}
			}
		}

		if !snap.RoutinesFailed {
			for _, stmt := range []string{
				`DELETE FROM code_references WHERE source_database_id = ?`,
				`DELETE FROM routines WHERE database_id = ?`,
			} {
				if _, err := tx.ExecContext(ctx, stmt, dbID); err != nil {
					return fmt.Errorf("clear database routines: %w", err)
				}
			}
		}

		if !snap.LinksFailed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM external_links WHERE source_database_id = ?`, dbID); err != nil {
				return fmt.Errorf("clear database external links: %w", err)
			}
		}

		applySecurity := !snap.PreserveSecurity && !snap.SecurityFailed
		if applySecurity && snap.SecurityFallbackOnly {
			var existingSec int
			if err := tx.QueryRowContext(ctx, `
				SELECT (SELECT COUNT(*) FROM permissions WHERE database_id = ?)
				     + (SELECT COUNT(*) FROM principals WHERE database_id = ?)`, dbID, dbID).Scan(&existingSec); err != nil {
				return fmt.Errorf("count existing database security: %w", err)
			}
			if existingSec > 0 {
				applySecurity = false
			}
		}

		if !snap.PreserveObjects {
			for _, obj := range orderDBObjectsForInsert(snap.Objects) {
				if obj.DatabaseID == "" {
					obj.DatabaseID = dbID
				}
				if snap.PreserveObjectStorage {
					if _, hasIncoming := ExtractObjectStorage(obj.MetadataJSON); !hasIncoming {
						if prev, ok := prevObjStorage[obj.ID]; ok {
							obj.MetadataJSON = WithObjectStorage(obj.MetadataJSON, prev)
						}
					}
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO db_objects (
						id, database_id, schema_name, name, object_type, parent_object_id,
						row_estimate, description, is_encrypted, metadata_json, content_hash, last_seen_at
					) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(id) DO UPDATE SET
						database_id = excluded.database_id,
						schema_name = excluded.schema_name,
						name = excluded.name,
						object_type = excluded.object_type,
						parent_object_id = excluded.parent_object_id,
						row_estimate = excluded.row_estimate,
						description = excluded.description,
						is_encrypted = excluded.is_encrypted,
						metadata_json = excluded.metadata_json,
						content_hash = excluded.content_hash,
						last_seen_at = excluded.last_seen_at`,
					obj.ID, obj.DatabaseID, obj.SchemaName, obj.Name, obj.ObjectType, nullStr(obj.ParentObjectID),
					obj.RowEstimate, obj.Description, boolToInt(obj.IsEncrypted), obj.MetadataJSON, obj.ContentHash, obj.LastSeenAt); err != nil {
					return fmt.Errorf("insert db_object %s: %w", obj.ID, err)
				}
			}

			for _, col := range snap.Columns {
				checkExpr := col.CheckOrEnumValues
				if snap.ConstraintsFailed && checkExpr == "" {
					if prev := prevConstraints[col.ObjectID+"\x00"+col.Name]; prev != "" {
						checkExpr = prev
					}
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO columns (
						id, object_id, ordinal_pos, name, data_type, is_nullable,
						is_pk, default_expr, description, check_or_enum_values
					) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(id) DO UPDATE SET
						object_id = excluded.object_id,
						ordinal_pos = excluded.ordinal_pos,
						name = excluded.name,
						data_type = excluded.data_type,
						is_nullable = excluded.is_nullable,
						is_pk = excluded.is_pk,
						default_expr = excluded.default_expr,
						description = excluded.description,
						check_or_enum_values = excluded.check_or_enum_values`,
					col.ID, col.ObjectID, col.OrdinalPos, col.Name, col.DataType, boolToInt(col.IsNullable),
					boolToInt(col.IsPK), col.DefaultExpr, col.Description, checkExpr); err != nil {
					return fmt.Errorf("insert column %s: %w", col.ID, err)
				}
			}

			for _, fk := range snap.ForeignKeys {
				if fk.DatabaseID == "" {
					fk.DatabaseID = dbID
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO foreign_keys (id, database_id, constraint_name, src_object_id, src_column, dst_object_id, dst_column)
					VALUES (?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(id) DO UPDATE SET
						database_id = excluded.database_id,
						constraint_name = excluded.constraint_name,
						src_object_id = excluded.src_object_id,
						src_column = excluded.src_column,
						dst_object_id = excluded.dst_object_id,
						dst_column = excluded.dst_column`,
					fk.ID, fk.DatabaseID, fk.ConstraintName, fk.SrcObjectID, fk.SrcColumn, fk.DstObjectID, fk.DstColumn); err != nil {
					return fmt.Errorf("insert foreign_key %s: %w", fk.ID, err)
				}
			}
		}

		if !snap.RoutinesFailed {
			for _, rt := range snap.Routines {
				if rt.DatabaseID == "" {
					rt.DatabaseID = dbID
				}
				defEnc := rt.Definition
				if err := encryptStrings(s.vault, &defEnc); err != nil {
					return fmt.Errorf("encrypt routine %s: %w", rt.ID, err)
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO routines (
						id, database_id, schema_name, name, routine_type, signature,
						description, definition, is_encrypted, content_hash, last_seen_at
					) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(id) DO UPDATE SET
						database_id = excluded.database_id,
						schema_name = excluded.schema_name,
						name = excluded.name,
						routine_type = excluded.routine_type,
						signature = excluded.signature,
						description = excluded.description,
						definition = excluded.definition,
						is_encrypted = excluded.is_encrypted,
						content_hash = excluded.content_hash,
						last_seen_at = excluded.last_seen_at`,
					rt.ID, rt.DatabaseID, rt.SchemaName, rt.Name, rt.RoutineType, rt.Signature,
					rt.Description, defEnc, boolToInt(rt.IsEncrypted), rt.ContentHash, rt.LastSeenAt); err != nil {
					return fmt.Errorf("insert routine %s: %w", rt.ID, err)
				}
			}
			if err := insertCodeReferences(ctx, tx, s.vault, dbID, snap.CodeReferences); err != nil {
				return err
			}
		}

		if applySecurity {
			if err := replaceDatabaseSecurityTx(ctx, tx, serverID, dbID, snap.Principals, snap.Memberships, snap.Permissions, snap.SecurityFallbackOnly); err != nil {
				return err
			}
		}

		if !snap.LinksFailed {
			if err := insertExternalLinks(ctx, tx, s.vault, serverID, dbID, snap.ExternalLinks); err != nil {
				return err
			}
		}

		return nil
	})
}

// ReplaceDatabaseSecurity refreshes database-level principals, memberships, and permissions
// without touching catalog objects, columns, foreign keys, or routines (used on unchanged DBs).
func (s *Store) ReplaceDatabaseSecurity(
	ctx context.Context,
	serverID, dbID string,
	principals []PrincipalRecord,
	memberships []MembershipRecord,
	permissions []PermissionRecord,
	securityFailed, securityFallbackOnly bool,
) error {
	if dbID == "" || securityFailed {
		return nil
	}
	return s.withTx(ctx, "ReplaceDatabaseSecurity", func(tx sqlExecutor) error {
		if serverID == "" {
			if err := tx.QueryRowContext(ctx, `SELECT server_id FROM databases WHERE id = ?`, dbID).Scan(&serverID); err != nil {
				return fmt.Errorf("lookup database %s: %w", dbID, err)
			}
		}
		if securityFallbackOnly {
			var existingSec int
			if err := tx.QueryRowContext(ctx, `
				SELECT (SELECT COUNT(*) FROM permissions WHERE database_id = ?)
				     + (SELECT COUNT(*) FROM principals WHERE database_id = ?)`, dbID, dbID).Scan(&existingSec); err != nil {
				return fmt.Errorf("count existing database security: %w", err)
			}
			if existingSec > 0 {
				return nil
			}
		}
		return replaceDatabaseSecurityTx(ctx, tx, serverID, dbID, principals, memberships, permissions, securityFallbackOnly)
	})
}

func replaceDatabaseSecurityTx(
	ctx context.Context,
	tx sqlExecutor,
	serverID, dbID string,
	principals []PrincipalRecord,
	memberships []MembershipRecord,
	permissions []PermissionRecord,
	filterMissingPrincipals bool,
) error {
	if err := upsertPrincipalsAndPruneMissing(ctx, tx, serverID, dbID, principals); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM principal_memberships WHERE database_id = ?`, dbID); err != nil {
		return fmt.Errorf("clear database memberships: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE database_id = ?`, dbID); err != nil {
		return fmt.Errorf("clear database permissions: %w", err)
	}
	if err := insertMemberships(ctx, tx, serverID, dbID, memberships); err != nil {
		return err
	}
	permsToInsert := permissions
	if filterMissingPrincipals && len(permissions) > 0 {
		known := make(map[string]bool)
		rows, err := tx.QueryContext(ctx, `SELECT id FROM principals WHERE server_id = ?`, serverID)
		if err != nil {
			return fmt.Errorf("list known principals for fallback permissions: %w", err)
		}
		for rows.Next() {
			var pid string
			if err := rows.Scan(&pid); err != nil {
				_ = rows.Close()
				return err
			}
			known[pid] = true
		}
		_ = rows.Close()
		filtered := make([]PermissionRecord, 0, len(permissions))
		for _, perm := range permissions {
			if known[perm.PrincipalID] {
				filtered = append(filtered, perm)
			}
		}
		permsToInsert = filtered
	}
	return insertPermissions(ctx, tx, serverID, dbID, permsToInsert)
}

// HasDatabaseCatalog reports whether dbID already contains locally scanned objects or routines.
func (s *Store) HasDatabaseCatalog(ctx context.Context, dbID string) (bool, error) {
	if dbID == "" {
		return false, nil
	}
	var exists int
	err := s.exec().QueryRowContext(ctx, `
		SELECT CASE
			WHEN EXISTS (SELECT 1 FROM db_objects WHERE database_id = ?)
			  OR EXISTS (SELECT 1 FROM routines WHERE database_id = ?)
			THEN 1 ELSE 0 END`, dbID, dbID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check database catalog presence %s: %w", dbID, err)
	}
	return exists == 1, nil
}

func upsertPrincipalsAndPruneMissing(ctx context.Context, tx sqlExecutor, serverID, dbID string, items []PrincipalRecord) error {
	args := make([]any, 0, len(items)+2)
	args = append(args, serverID)
	if dbID != "" {
		args = append(args, dbID)
	}
	for _, p := range items {
		if p.ServerID == "" {
			p.ServerID = serverID
		}
		if p.DatabaseID == "" {
			p.DatabaseID = dbID
		}
		args = append(args, p.ID)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO principals (id, server_id, database_id, name, principal_type, is_superuser_or_sysadmin, is_disabled, metadata_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				principal_type = excluded.principal_type,
				is_superuser_or_sysadmin = excluded.is_superuser_or_sysadmin,
				is_disabled = excluded.is_disabled,
				metadata_json = excluded.metadata_json`,
			p.ID, p.ServerID, nullStr(p.DatabaseID), p.Name, p.PrincipalType,
			boolToInt(p.IsSuperuserOrSysadmin), boolToInt(p.IsDisabled), p.MetadataJSON); err != nil {
			return fmt.Errorf("upsert principal %s: %w", p.ID, err)
		}
	}
	if len(items) == 0 {
		if dbID == "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM principals WHERE server_id = ? AND database_id IS NULL`, serverID); err != nil {
				return fmt.Errorf("prune server principals: %w", err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, `DELETE FROM principals WHERE server_id = ? AND database_id = ?`, serverID, dbID); err != nil {
				return fmt.Errorf("prune database principals: %w", err)
			}
		}
		return nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(items)), ",")
	var query string
	if dbID == "" {
		query = fmt.Sprintf(`DELETE FROM principals WHERE server_id = ? AND database_id IS NULL AND id NOT IN (%s)`, placeholders)
	} else {
		query = fmt.Sprintf(`DELETE FROM principals WHERE server_id = ? AND database_id = ? AND id NOT IN (%s)`, placeholders)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("prune missing principals: %w", err)
	}
	return nil
}

func insertPrincipals(ctx context.Context, tx sqlExecutor, serverID, dbID string, items []PrincipalRecord) error {
	for _, p := range items {
		if p.ServerID == "" {
			p.ServerID = serverID
		}
		if p.DatabaseID == "" {
			p.DatabaseID = dbID
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO principals (id, server_id, database_id, name, principal_type, is_superuser_or_sysadmin, is_disabled, metadata_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				server_id = excluded.server_id,
				database_id = excluded.database_id,
				name = excluded.name,
				principal_type = excluded.principal_type,
				is_superuser_or_sysadmin = excluded.is_superuser_or_sysadmin,
				is_disabled = excluded.is_disabled,
				metadata_json = excluded.metadata_json`,
			p.ID, p.ServerID, nullStr(p.DatabaseID), p.Name, p.PrincipalType,
			boolToInt(p.IsSuperuserOrSysadmin), boolToInt(p.IsDisabled), p.MetadataJSON); err != nil {
			return fmt.Errorf("insert principal %s: %w", p.ID, err)
		}
	}
	return nil
}

func insertMemberships(ctx context.Context, tx sqlExecutor, serverID, dbID string, items []MembershipRecord) error {
	for _, m := range items {
		if m.ServerID == "" {
			m.ServerID = serverID
		}
		if m.DatabaseID == "" {
			m.DatabaseID = dbID
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO principal_memberships (id, server_id, database_id, member_principal_id, role_principal_id, metadata_json)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				server_id = excluded.server_id,
				database_id = excluded.database_id,
				member_principal_id = excluded.member_principal_id,
				role_principal_id = excluded.role_principal_id,
				metadata_json = excluded.metadata_json`,
			m.ID, m.ServerID, nullStr(m.DatabaseID), m.MemberPrincipalID, m.RolePrincipalID, m.MetadataJSON); err != nil {
			return fmt.Errorf("insert membership %s: %w", m.ID, err)
		}
	}
	return nil
}

func insertPermissions(ctx context.Context, tx sqlExecutor, serverID, dbID string, items []PermissionRecord) error {
	for _, p := range items {
		if p.ServerID == "" {
			p.ServerID = serverID
		}
		if p.DatabaseID == "" {
			p.DatabaseID = dbID
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO permissions (id, server_id, database_id, principal_id, scope_type, object_name, permission_name, state)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				server_id = excluded.server_id,
				database_id = excluded.database_id,
				principal_id = excluded.principal_id,
				scope_type = excluded.scope_type,
				object_name = excluded.object_name,
				permission_name = excluded.permission_name,
				state = excluded.state`,
			p.ID, p.ServerID, nullStr(p.DatabaseID), p.PrincipalID, p.ScopeType, p.ObjectName, p.PermissionName, p.State); err != nil {
			return fmt.Errorf("insert permission %s: %w", p.ID, err)
		}
	}
	return nil
}

func insertExternalLinks(ctx context.Context, tx sqlExecutor, vault *secrets.Vault, serverID, dbID string, items []ExternalLinkRecord) error {
	for _, l := range items {
		if l.SourceServerID == "" {
			l.SourceServerID = serverID
		}
		if l.SourceDatabaseID == "" {
			l.SourceDatabaseID = dbID
		}
		if err := encryptStrings(vault, &l.TargetRaw, &l.TargetHost, &l.MetadataJSON); err != nil {
			return fmt.Errorf("encrypt external link %s: %w", l.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO external_links (
				id, source_server_id, source_database_id, link_type, name, provider,
				target_raw, target_host, target_db, resolved_server_id, resolved_database_id, metadata_json
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				source_server_id = excluded.source_server_id,
				source_database_id = excluded.source_database_id,
				link_type = excluded.link_type,
				name = excluded.name,
				provider = excluded.provider,
				target_raw = excluded.target_raw,
				target_host = excluded.target_host,
				target_db = excluded.target_db,
				resolved_server_id = excluded.resolved_server_id,
				resolved_database_id = excluded.resolved_database_id,
				metadata_json = excluded.metadata_json`,
			l.ID, l.SourceServerID, nullStr(l.SourceDatabaseID), l.LinkType, l.Name, l.Provider,
			l.TargetRaw, l.TargetHost, l.TargetDB, nullStr(l.ResolvedServerID), nullStr(l.ResolvedDatabaseID), l.MetadataJSON); err != nil {
			return fmt.Errorf("insert external link %s: %w", l.ID, err)
		}
	}
	return nil
}

func insertCodeReferences(ctx context.Context, tx sqlExecutor, vault *secrets.Vault, dbID string, items []CodeReferenceRecord) error {
	for _, r := range items {
		if r.SourceDatabaseID == "" {
			r.SourceDatabaseID = dbID
		}
		if err := encryptStrings(vault, &r.TargetServerRaw, &r.TargetDBRaw, &r.TargetSchemaRaw, &r.TargetObjectRaw); err != nil {
			return fmt.Errorf("encrypt code reference %s: %w", r.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO code_references (
				id, source_database_id, source_routine_or_object_name, source_type,
				target_server_raw, target_db_raw, target_schema_raw, target_object_raw,
				ref_kind, resolved_server_id, resolved_database_id
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				source_database_id = excluded.source_database_id,
				source_routine_or_object_name = excluded.source_routine_or_object_name,
				source_type = excluded.source_type,
				target_server_raw = excluded.target_server_raw,
				target_db_raw = excluded.target_db_raw,
				target_schema_raw = excluded.target_schema_raw,
				target_object_raw = excluded.target_object_raw,
				ref_kind = excluded.ref_kind,
				resolved_server_id = excluded.resolved_server_id,
				resolved_database_id = excluded.resolved_database_id`,
			r.ID, r.SourceDatabaseID, r.SourceRoutineOrObjectName, r.SourceType,
			r.TargetServerRaw, r.TargetDBRaw, r.TargetSchemaRaw, r.TargetObjectRaw,
			r.RefKind, nullStr(r.ResolvedServerID), nullStr(r.ResolvedDatabaseID)); err != nil {
			return fmt.Errorf("insert code reference %s: %w", r.ID, err)
		}
	}
	return nil
}

func insertSessions(ctx context.Context, tx sqlExecutor, vault *secrets.Vault, serverID string, items []SessionSnapshotRecord) error {
	for _, ss := range items {
		if ss.ServerID == "" {
			ss.ServerID = serverID
		}
		if err := encryptStrings(vault, &ss.LoginName, &ss.ClientHost, &ss.ClientIP); err != nil {
			return fmt.Errorf("encrypt session %s: %w", ss.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO session_snapshots (
				id, scan_run_id, server_id, captured_at, database_name,
				login_name, client_host, client_ip, app_name, session_count
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				scan_run_id = excluded.scan_run_id,
				server_id = excluded.server_id,
				captured_at = excluded.captured_at,
				database_name = excluded.database_name,
				login_name = excluded.login_name,
				client_host = excluded.client_host,
				client_ip = excluded.client_ip,
				app_name = excluded.app_name,
				session_count = excluded.session_count`,
			ss.ID, ss.ScanRunID, ss.ServerID, ss.CapturedAt, ss.DatabaseName,
			ss.LoginName, ss.ClientHost, ss.ClientIP, ss.AppName, ss.SessionCount); err != nil {
			return fmt.Errorf("insert session snapshot %s: %w", ss.ID, err)
		}
	}
	return nil
}

// orderDBObjectsForInsert orders parent objects before child partitions so
// parent_object_id self-FK checks succeed regardless of input slice order.
func orderDBObjectsForInsert(objs []DBObjectRecord) []DBObjectRecord {
	if len(objs) <= 1 {
		return objs
	}
	inserted := make(map[string]bool, len(objs))
	ordered := make([]DBObjectRecord, 0, len(objs))
	remaining := append([]DBObjectRecord(nil), objs...)

	for len(remaining) > 0 {
		var next []DBObjectRecord
		progressed := false
		for _, o := range remaining {
			if o.ParentObjectID == "" || inserted[o.ParentObjectID] {
				ordered = append(ordered, o)
				inserted[o.ID] = true
				progressed = true
				continue
			}
			next = append(next, o)
		}
		if !progressed {
			ordered = append(ordered, next...)
			break
		}
		remaining = next
	}
	return ordered
}
