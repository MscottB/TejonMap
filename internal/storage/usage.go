package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// MatcherObjectRow is a lightweight catalog table/view row for offline DB identification.
type MatcherObjectRow struct {
	ID         string
	DatabaseID string
	SchemaName string
	Name       string
	ObjectType string
}

// MatcherColumnRow is a lightweight column row with exact data type and constraints for offline DB identification.
type MatcherColumnRow struct {
	ID                string
	ObjectID          string
	DatabaseID        string
	SchemaName        string
	ObjectName        string
	Name              string
	DataType          string
	IsNullable        bool
	IsPK              bool
	DefaultExpr       string
	CheckOrEnumValues string
}

// MatcherRoutineRow is a lightweight routine metadata row (no encrypted definition decryption needed).
type MatcherRoutineRow struct {
	ID          string
	DatabaseID  string
	SchemaName  string
	Name        string
	RoutineType string
}

// MatcherCatalog bundles all lightweight identifiers for fast offline multi-term DB matching.
type MatcherCatalog struct {
	Objects  []MatcherObjectRow
	Columns  []MatcherColumnRow
	Routines []MatcherRoutineRow
}

func maxTsSQL(a, b string) string {
	return fmt.Sprintf(
		`CASE WHEN (%[1]s) = '' THEN (%[2]s) WHEN (%[2]s) = '' THEN (%[1]s) WHEN julianday(%[2]s) IS NOT NULL AND julianday(%[1]s) IS NOT NULL THEN CASE WHEN julianday(%[2]s) >= julianday(%[1]s) THEN (%[2]s) ELSE (%[1]s) END WHEN (%[2]s) >= (%[1]s) THEN (%[2]s) ELSE (%[1]s) END`,
		a, b,
	)
}

func minTsSQL(a, b string) string {
	return fmt.Sprintf(
		`CASE WHEN (%[1]s) = '' THEN (%[2]s) WHEN (%[2]s) = '' THEN (%[1]s) WHEN julianday(%[2]s) IS NOT NULL AND julianday(%[1]s) IS NOT NULL THEN CASE WHEN julianday(%[2]s) <= julianday(%[1]s) THEN (%[2]s) ELSE (%[1]s) END WHEN (%[2]s) <= (%[1]s) THEN (%[2]s) ELSE (%[1]s) END`,
		a, b,
	)
}

func upsertObjectUsageStat(ctx context.Context, tx sqlExecutor, serverID string, rec ObjectUsageStatRecord) error {
	if strings.TrimSpace(rec.ID) == "" || strings.TrimSpace(rec.Scope) == "" {
		return nil
	}
	if rec.ServerID == "" {
		rec.ServerID = serverID
	}
	if rec.CapturedAt == "" {
		rec.CapturedAt = nowUTC()
	}
	if rec.FirstObservedAt == "" {
		rec.FirstObservedAt = rec.CapturedAt
	}
	// Do not stamp CapturedAt on initial insert solely from pre-existing counter totals.
	rec.LastObservedActivityAt = MaxUsageTimestamp(rec.LastObservedActivityAt, rec.LastReadAt, rec.LastWriteAt)
	preserveFlag := "0"
	if rec.PreserveCounters {
		preserveFlag = "1"
	}
	const (
		recreatedCond = `(excluded.created_at <> '' AND object_usage_stats.created_at <> '' AND ((julianday(excluded.created_at) IS NOT NULL AND julianday(object_usage_stats.created_at) IS NOT NULL AND julianday(excluded.created_at) > julianday(object_usage_stats.created_at)) OR ((julianday(excluded.created_at) IS NULL OR julianday(object_usage_stats.created_at) IS NULL) AND excluded.created_at > object_usage_stats.created_at)))`
		// Symmetric ±60s period change check covers restarts, failovers to replicas with older stats_since,
		// and preserves the F33 ±1s MySQL uptime drift tolerance.
		periodChangedCond = `((excluded.stats_since <> '' AND object_usage_stats.stats_since <> '' AND ((julianday(excluded.stats_since) IS NOT NULL AND julianday(object_usage_stats.stats_since) IS NOT NULL AND ABS((julianday(excluded.stats_since) - julianday(object_usage_stats.stats_since)) * 86400.0) > 60.0) OR ((julianday(excluded.stats_since) IS NULL OR julianday(object_usage_stats.stats_since) IS NULL) AND excluded.stats_since <> object_usage_stats.stats_since))) OR (excluded.stats_since <> '' AND object_usage_stats.stats_since = '' AND (excluded.read_ops < object_usage_stats.read_ops OR excluded.write_ops < object_usage_stats.write_ops)))`
		sameNonEmptyPeriod = `(excluded.stats_since <> '' AND object_usage_stats.stats_since <> '' AND NOT (` + periodChangedCond + `))`
		f33ZeroDriftRow    = `(` + sameNonEmptyPeriod + ` AND excluded.read_ops = 0 AND excluded.write_ops = 0)`
		hasBaselineCond    = `(object_usage_stats.stats_since <> '' OR object_usage_stats.read_ops > 0 OR object_usage_stats.write_ops > 0 OR object_usage_stats.captured_at <> '')`
		readDeltaNoNative  = `(excluded.read_ops > object_usage_stats.read_ops AND (excluded.last_read_at = '' OR excluded.last_read_at = object_usage_stats.last_read_at))`
		writeDeltaNoNative = `(excluded.write_ops > object_usage_stats.write_ops AND (excluded.last_write_at = '' OR excluded.last_write_at = object_usage_stats.last_write_at))`
		restartDeltaNoNative = `((excluded.read_ops > 0 AND excluded.last_read_at = '') OR (excluded.write_ops > 0 AND excluded.last_write_at = ''))`
	)
	isDateOnlyRow := `(` + preserveFlag + ` = 1 OR (excluded.read_ops = 0 AND excluded.write_ops = 0 AND excluded.stats_since = '' AND (excluded.last_read_at <> '' OR excluded.last_write_at <> '' OR excluded.ddl_modified_at <> '' OR excluded.created_at <> '')))`
	counterDroppedCond := `(NOT ` + isDateOnlyRow + ` AND NOT ` + f33ZeroDriftRow + ` AND (excluded.read_ops < object_usage_stats.read_ops OR excluded.write_ops < object_usage_stats.write_ops))`
	newPeriodCond := `(` + periodChangedCond + ` OR ` + counterDroppedCond + `)`
	deltaCond := `(NOT ` + isDateOnlyRow + ` AND ((` + hasBaselineCond + ` AND NOT ` + newPeriodCond + ` AND (` + readDeltaNoNative + ` OR ` + writeDeltaNoNative + `)) OR (` + newPeriodCond + ` AND ` + restartDeltaNoNative + `)))`

	lastReadExpr := `CASE WHEN ` + recreatedCond + ` THEN excluded.last_read_at ELSE ` + maxTsSQL("object_usage_stats.last_read_at", "excluded.last_read_at") + ` END`
	lastWriteExpr := `CASE WHEN ` + recreatedCond + ` THEN excluded.last_write_at ELSE ` + maxTsSQL("object_usage_stats.last_write_at", "excluded.last_write_at") + ` END`
	ddlModExpr := `CASE WHEN ` + recreatedCond + ` THEN excluded.ddl_modified_at ELSE ` + maxTsSQL("object_usage_stats.ddl_modified_at", "excluded.ddl_modified_at") + ` END`
	deltaTsExpr := `CASE WHEN ` + deltaCond + ` THEN excluded.captured_at ELSE '' END`
	lastObservedExpr := `CASE WHEN ` + recreatedCond + ` THEN excluded.last_observed_activity_at ELSE ` + maxTsSQL(
		maxTsSQL("object_usage_stats.last_observed_activity_at", "excluded.last_observed_activity_at"),
		deltaTsExpr,
	) + ` END`
	firstObservedExpr := `CASE WHEN ` + recreatedCond + ` THEN excluded.first_observed_at ELSE ` + minTsSQL(
		minTsSQL("object_usage_stats.first_observed_at", "object_usage_stats.captured_at"),
		"excluded.first_observed_at",
	) + ` END`
	_, err := tx.ExecContext(ctx, `
		INSERT INTO object_usage_stats (
			id, server_id, scope, database_name, schema_name, object_name,
			last_read_at, last_write_at, ddl_modified_at, created_at,
			read_ops, write_ops, stats_since, captured_at,
			last_observed_activity_at, first_observed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			database_name             = excluded.database_name,
			schema_name               = excluded.schema_name,
			object_name               = excluded.object_name,
			last_read_at              = `+lastReadExpr+`,
			last_write_at             = `+lastWriteExpr+`,
			ddl_modified_at           = `+ddlModExpr+`,
			created_at                = CASE WHEN excluded.created_at <> '' THEN excluded.created_at ELSE object_usage_stats.created_at END,
			read_ops                  = CASE
				WHEN `+recreatedCond+` THEN excluded.read_ops
				WHEN `+periodChangedCond+` THEN excluded.read_ops
				WHEN `+isDateOnlyRow+` OR `+f33ZeroDriftRow+` THEN object_usage_stats.read_ops
				WHEN `+counterDroppedCond+` THEN excluded.read_ops
				ELSE MAX(object_usage_stats.read_ops, excluded.read_ops)
			END,
			write_ops                 = CASE
				WHEN `+recreatedCond+` THEN excluded.write_ops
				WHEN `+periodChangedCond+` THEN excluded.write_ops
				WHEN `+isDateOnlyRow+` OR `+f33ZeroDriftRow+` THEN object_usage_stats.write_ops
				WHEN `+counterDroppedCond+` THEN excluded.write_ops
				ELSE MAX(object_usage_stats.write_ops, excluded.write_ops)
			END,
			stats_since               = CASE
				WHEN `+recreatedCond+` THEN excluded.stats_since
				WHEN excluded.stats_since <> '' AND (object_usage_stats.stats_since = '' OR `+periodChangedCond+`) THEN excluded.stats_since
				ELSE object_usage_stats.stats_since
			END,
			captured_at               = CASE
				WHEN `+recreatedCond+` THEN excluded.captured_at
				WHEN `+isDateOnlyRow+` AND object_usage_stats.captured_at <> '' THEN object_usage_stats.captured_at
				ELSE excluded.captured_at
			END,
			last_observed_activity_at = `+lastObservedExpr+`,
			first_observed_at         = `+firstObservedExpr,
		rec.ID, rec.ServerID, rec.Scope, rec.DatabaseName, rec.SchemaName, rec.ObjectName,
		rec.LastReadAt, rec.LastWriteAt, rec.DDLModifiedAt, rec.CreatedAt,
		rec.ReadOps, rec.WriteOps, rec.StatsSince, rec.CapturedAt,
		rec.LastObservedActivityAt, rec.FirstObservedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert object usage stat %s: %w", rec.ID, err)
	}
	return nil
}

// UpsertDatabaseUsageStats merges database- and table-level usage/DDL stats for dbName
// without erasing previously captured DML timestamps during incremental scans.
func (s *Store) UpsertDatabaseUsageStats(ctx context.Context, serverID, dbName string, stats []ObjectUsageStatRecord) error {
	if serverID == "" || len(stats) == 0 {
		return nil
	}
	return s.withTx(ctx, "UpsertDatabaseUsageStats", func(tx sqlExecutor) error {
		hasDMLMetrics := false
		for _, rec := range stats {
			if rec.DatabaseName == "" {
				rec.DatabaseName = dbName
			}
			if rec.ReadOps > 0 || rec.WriteOps > 0 || rec.LastReadAt != "" || rec.LastWriteAt != "" {
				hasDMLMetrics = true
			}
			if err := upsertObjectUsageStat(ctx, tx, serverID, rec); err != nil {
				return err
			}
		}
		if hasDMLMetrics {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO activity_captures (server_id, kind, captured_at, detail) VALUES (?, 'usage', ?, '')
				ON CONFLICT(server_id, kind) DO UPDATE SET captured_at = excluded.captured_at
				WHERE activity_captures.captured_at = ''`, serverID, nowUTC()); err != nil {
				return fmt.Errorf("record usage activity capture: %w", err)
			}
		}
		return nil
	})
}

// ListObjectUsageStats returns stored usage/DDL stats for serverID, optionally filtered by scope ("database" or "table").
func (s *Store) ListObjectUsageStats(ctx context.Context, serverID, scope string) ([]ObjectUsageStatRecord, error) {
	query := `
		SELECT id, server_id, scope, database_name, schema_name, object_name,
		       last_read_at, last_write_at, ddl_modified_at, created_at,
		       read_ops, write_ops, stats_since, captured_at,
		       last_observed_activity_at, first_observed_at
		FROM object_usage_stats
		WHERE server_id = ?`
	args := []any{serverID}
	if strings.TrimSpace(scope) != "" {
		query += ` AND scope = ?`
		args = append(args, strings.TrimSpace(scope))
	}
	query += ` ORDER BY LOWER(database_name) ASC, LOWER(schema_name) ASC, LOWER(object_name) ASC`

	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list object usage stats: %w", err)
	}
	defer rows.Close()

	out := make([]ObjectUsageStatRecord, 0)
	for rows.Next() {
		var r ObjectUsageStatRecord
		if err := rows.Scan(
			&r.ID, &r.ServerID, &r.Scope, &r.DatabaseName, &r.SchemaName, &r.ObjectName,
			&r.LastReadAt, &r.LastWriteAt, &r.DDLModifiedAt, &r.CreatedAt,
			&r.ReadOps, &r.WriteOps, &r.StatsSince, &r.CapturedAt,
			&r.LastObservedActivityAt, &r.FirstObservedAt,
		); err != nil {
			return nil, fmt.Errorf("scan object usage stat: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetObjectUsageStat looks up a table-level usage/DDL record case-insensitively.
func (s *Store) GetObjectUsageStat(ctx context.Context, serverID, dbName, schemaName, objectName string) (*ObjectUsageStatRecord, error) {
	var r ObjectUsageStatRecord
	err := s.exec().QueryRowContext(ctx, `
		SELECT id, server_id, scope, database_name, schema_name, object_name,
		       last_read_at, last_write_at, ddl_modified_at, created_at,
		       read_ops, write_ops, stats_since, captured_at,
		       last_observed_activity_at, first_observed_at
		FROM object_usage_stats
		WHERE server_id = ?
		  AND scope = 'table'
		  AND LOWER(database_name) = LOWER(?)
		  AND LOWER(schema_name) = LOWER(?)
		  AND LOWER(object_name) = LOWER(?)
		LIMIT 1`,
		serverID, dbName, schemaName, objectName,
	).Scan(
		&r.ID, &r.ServerID, &r.Scope, &r.DatabaseName, &r.SchemaName, &r.ObjectName,
		&r.LastReadAt, &r.LastWriteAt, &r.DDLModifiedAt, &r.CreatedAt,
		&r.ReadOps, &r.WriteOps, &r.StatsSince, &r.CapturedAt,
		&r.LastObservedActivityAt, &r.FirstObservedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get object usage stat: %w", err)
	}
	return &r, nil
}

// ListAllDatabaseUsageStats returns all database-level usage/DDL records across the active workspace.
func (s *Store) ListAllDatabaseUsageStats(ctx context.Context) ([]ObjectUsageStatRecord, error) {
	rows, err := s.exec().QueryContext(ctx, `
		SELECT id, server_id, scope, database_name, schema_name, object_name,
		       last_read_at, last_write_at, ddl_modified_at, created_at,
		       read_ops, write_ops, stats_since, captured_at,
		       last_observed_activity_at, first_observed_at
		FROM object_usage_stats
		WHERE scope = 'database'
		ORDER BY server_id ASC, LOWER(database_name) ASC`)
	if err != nil {
		return nil, fmt.Errorf("list all database usage stats: %w", err)
	}
	defer rows.Close()

	out := make([]ObjectUsageStatRecord, 0)
	for rows.Next() {
		var r ObjectUsageStatRecord
		if err := rows.Scan(
			&r.ID, &r.ServerID, &r.Scope, &r.DatabaseName, &r.SchemaName, &r.ObjectName,
			&r.LastReadAt, &r.LastWriteAt, &r.DDLModifiedAt, &r.CreatedAt,
			&r.ReadOps, &r.WriteOps, &r.StatsSince, &r.CapturedAt,
			&r.LastObservedActivityAt, &r.FirstObservedAt,
		); err != nil {
			return nil, fmt.Errorf("scan database usage stat: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListMatcherCatalog loads lightweight object, column, and routine metadata for offline DB matching.
func (s *Store) ListMatcherCatalog(ctx context.Context, serverID string) (MatcherCatalog, error) {
	cat := MatcherCatalog{
		Objects:  make([]MatcherObjectRow, 0),
		Columns:  make([]MatcherColumnRow, 0),
		Routines: make([]MatcherRoutineRow, 0),
	}
	srvFilter := strings.TrimSpace(serverID)

	objQuery := `
		SELECT o.id, o.database_id, o.schema_name, o.name, o.object_type
		FROM db_objects o
		JOIN databases d ON d.id = o.database_id`
	var objArgs []any
	if srvFilter != "" {
		objQuery += ` WHERE d.server_id = ?`
		objArgs = append(objArgs, srvFilter)
	}
	objRows, err := s.exec().QueryContext(ctx, objQuery, objArgs...)
	if err != nil {
		return MatcherCatalog{}, fmt.Errorf("list matcher objects: %w", err)
	}
	for objRows.Next() {
		var r MatcherObjectRow
		if err := objRows.Scan(&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.ObjectType); err != nil {
			objRows.Close()
			return MatcherCatalog{}, fmt.Errorf("scan matcher object: %w", err)
		}
		cat.Objects = append(cat.Objects, r)
	}
	if err := objRows.Err(); err != nil {
		objRows.Close()
		return MatcherCatalog{}, err
	}
	objRows.Close()

	colQuery := `
		SELECT c.id, c.object_id, o.database_id, o.schema_name, o.name, c.name, c.data_type,
		       c.is_nullable, c.is_pk, c.default_expr, c.check_or_enum_values
		FROM columns c
		JOIN db_objects o ON o.id = c.object_id
		JOIN databases d ON d.id = o.database_id`
	var colArgs []any
	if srvFilter != "" {
		colQuery += ` WHERE d.server_id = ?`
		colArgs = append(colArgs, srvFilter)
	}
	colRows, err := s.exec().QueryContext(ctx, colQuery, colArgs...)
	if err != nil {
		return MatcherCatalog{}, fmt.Errorf("list matcher columns: %w", err)
	}
	for colRows.Next() {
		var r MatcherColumnRow
		var nullable, pk int
		if err := colRows.Scan(
			&r.ID, &r.ObjectID, &r.DatabaseID, &r.SchemaName, &r.ObjectName, &r.Name, &r.DataType,
			&nullable, &pk, &r.DefaultExpr, &r.CheckOrEnumValues,
		); err != nil {
			colRows.Close()
			return MatcherCatalog{}, fmt.Errorf("scan matcher column: %w", err)
		}
		r.IsNullable = nullable != 0
		r.IsPK = pk != 0
		cat.Columns = append(cat.Columns, r)
	}
	if err := colRows.Err(); err != nil {
		colRows.Close()
		return MatcherCatalog{}, err
	}
	colRows.Close()

	rtQuery := `
		SELECT r.id, r.database_id, r.schema_name, r.name, r.routine_type
		FROM routines r
		JOIN databases d ON d.id = r.database_id`
	var rtArgs []any
	if srvFilter != "" {
		rtQuery += ` WHERE d.server_id = ?`
		rtArgs = append(rtArgs, srvFilter)
	}
	rtRows, err := s.exec().QueryContext(ctx, rtQuery, rtArgs...)
	if err != nil {
		return MatcherCatalog{}, fmt.Errorf("list matcher routines: %w", err)
	}
	for rtRows.Next() {
		var r MatcherRoutineRow
		if err := rtRows.Scan(&r.ID, &r.DatabaseID, &r.SchemaName, &r.Name, &r.RoutineType); err != nil {
			rtRows.Close()
			return MatcherCatalog{}, fmt.Errorf("scan matcher routine: %w", err)
		}
		cat.Routines = append(cat.Routines, r)
	}
	if err := rtRows.Err(); err != nil {
		rtRows.Close()
		return MatcherCatalog{}, err
	}
	rtRows.Close()

	return cat, nil
}
