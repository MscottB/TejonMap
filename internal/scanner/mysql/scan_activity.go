package mysql

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// scanActivity captures optional routine execution counts from performance_schema and
// scheduled events from information_schema.EVENTS. Missing permissions or disabled server
// features never fail the catalog scan; meta.ActivityNotes explains what is off or denied.
func (s *Scanner) scanActivity(ctx context.Context, ro *scanner.ReadOnlyDB, cfg scanner.ServerConfig, serverKey string, meta *scanner.ServerMeta) error {
	if err := s.scanRoutineActivity(ctx, ro, cfg.ID, serverKey, meta); err != nil {
		return err
	}
	if err := s.scanScheduledEvents(ctx, ro, cfg.ID, serverKey, meta); err != nil {
		return err
	}
	if err := s.scanUsageActivity(ctx, ro, cfg.ID, serverKey, cfg.LowImpact, meta); err != nil {
		return err
	}
	return ctx.Err()
}

func (s *Scanner) scanRoutineActivity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	var perfSchemaRaw string
	qCtx, cancel := withQueryTimeout(ctx)
	err := ro.QueryRowContext(qCtx, queryPerfSchemaSetting).Scan(&perfSchemaRaw)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		meta.AddActivityNote("routine", "mysql_perf_schema_denied")
		return nil
	}

	psVal := strings.ToUpper(strings.TrimSpace(perfSchemaRaw))
	if psVal == "0" || psVal == "OFF" || psVal == "FALSE" {
		meta.AddActivityNote("routine", "mysql_perf_schema_off")
		return nil
	}

	var uptimeSecs int64
	uCtx, uCancel := withQueryTimeout(ctx)
	var statusName, statusVal string
	if uErr := ro.QueryRowContext(uCtx, queryServerUptime).Scan(&statusName, &statusVal); uErr == nil {
		if parsed, pErr := strconv.ParseInt(strings.TrimSpace(statusVal), 10, 64); pErr == nil && parsed > 0 {
			uptimeSecs = parsed
		}
	}
	uCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	rCtx, rCancel := withQueryTimeout(ctx)
	rows, err := ro.QueryContext(rCtx, queryPerfSchemaProgramStats)
	if err != nil {
		rCancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.AddActivityNote("routine", "mysql_perf_schema_denied")
		return nil
	}
	defer rCancel()
	defer rows.Close()

	capturedAt := s.utcNow().Format(time.RFC3339)
	for rows.Next() {
		var (
			dbName, name string
			runCount     int64
		)
		if scanErr := rows.Scan(&dbName, &name, &runCount); scanErr != nil {
			return nil
		}
		if isMySQLSystemDB(dbName) || strings.TrimSpace(name) == "" {
			continue
		}
		meta.Activity = append(meta.Activity, storage.ActivityStatRecord{
			ID:            makeStableID("actrt", serverKey, dbName, "", name),
			ServerID:      serverID,
			Kind:          "routine",
			DatabaseName:  dbName,
			SchemaName:    "",
			Name:          name,
			RunCount:      runCount,
			WindowSeconds: uptimeSecs,
			Enabled:       true,
			CapturedAt:    capturedAt,
		})
	}
	if rows.Err() != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.AddActivityNote("routine", "mysql_perf_schema_denied")
		return nil
	}
	meta.ActivityKinds = append(meta.ActivityKinds, "routine")
	return nil
}

func (s *Scanner) scanScheduledEvents(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	var schedulerState string
	sCtx, sCancel := withQueryTimeout(ctx)
	if err := ro.QueryRowContext(sCtx, queryEventSchedulerSetting).Scan(&schedulerState); err == nil {
		st := strings.ToUpper(strings.TrimSpace(schedulerState))
		if st == "OFF" || st == "DISABLED" || st == "0" {
			meta.AddActivityNote("job", "mysql_event_scheduler_off")
		}
	}
	sCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	eCtx, eCancel := withQueryTimeout(ctx)
	tzOffset := s.readServerTZOffset(ctx, ro)
	rows, err := ro.QueryContext(eCtx, queryScheduledEvents)
	if err != nil {
		eCancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.AddActivityNote("job", "mysql_events_denied")
		return nil
	}
	defer eCancel()
	defer rows.Close()

	capturedAt := s.utcNow().Format(time.RFC3339)
	for rows.Next() {
		var (
			schema, name, status, eventType, intervalVal, intervalField, lastExecuted, def string
		)
		if scanErr := rows.Scan(&schema, &name, &status, &eventType, &intervalVal, &intervalField, &lastExecuted, &def); scanErr != nil {
			return nil
		}
		if isMySQLSystemDB(schema) || strings.TrimSpace(name) == "" {
			continue
		}
		fullName := schema + "." + name
		enabled := strings.EqualFold(strings.TrimSpace(status), "ENABLED")
		schedule := formatEventSchedule(eventType, intervalVal, intervalField)
		cleanDef := scanner.SanitizeSecrets(strings.TrimSpace(def))

		meta.Activity = append(meta.Activity, storage.ActivityStatRecord{
			ID:           makeStableID("actjob", serverKey, "mysql_event", schema, name),
			ServerID:     serverID,
			Kind:         "job",
			DatabaseName: schema,
			Name:         fullName,
			LastRunAt:    normalizeMySQLTimestampWithOffset(lastExecuted, tzOffset),
			Enabled:      enabled,
			CapturedAt:   capturedAt,
		})

		metaJSON, _ := json.Marshal(map[string]any{
			"job_name": fullName,
			"enabled":  enabled,
			"schedule": schedule,
		})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("jobstep", serverKey, "mysql_event", schema, name),
			SourceServerID: serverID,
			LinkType:       "job_step",
			Name:           fmt.Sprintf("%s / %s", fullName, schedule),
			Provider:       "mysql_event",
			TargetRaw:      cleanDef,
			TargetDB:       schema,
			MetadataJSON:   string(metaJSON),
		})
	}
	if rows.Err() != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.AddActivityNote("job", "mysql_events_denied")
		return nil
	}

	meta.ActivityKinds = append(meta.ActivityKinds, "job")
	meta.AddActivityNote("job", "mysql_events_no_error_history")
	return nil
}

func formatEventSchedule(eventType, intervalVal, intervalField string) string {
	val := strings.TrimSpace(intervalVal)
	field := strings.TrimSpace(intervalField)
	if val != "" && field != "" {
		return fmt.Sprintf("EVERY %s %s", val, field)
	}
	if et := strings.TrimSpace(eventType); et != "" {
		return et
	}
	return "SCHEDULED"
}

// scanUsageActivity reads database-level CREATE_TIME/UPDATE_TIME/LAST_ALTERED from information_schema
// and optional table read/write counts from performance_schema.table_io_waits_summary_by_table.
func (s *Scanner) scanUsageActivity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, lowImpact bool, meta *scanner.ServerMeta) error {
	var serverStartedAt string
	tzOffset := s.readServerTZOffset(ctx, ro)
	uCtx, uCancel := withQueryTimeout(ctx)
	var statusName, statusVal string
	uErr := ro.QueryRowContext(uCtx, queryServerUptime).Scan(&statusName, &statusVal)
	now := s.utcNow()
	capturedAt := now.Format(time.RFC3339)
	if uErr == nil {
		if parsed, pErr := strconv.ParseInt(strings.TrimSpace(statusVal), 10, 64); pErr == nil && parsed > 0 {
			serverStartedAt = now.Add(-time.Duration(parsed) * time.Second).UTC().Format(time.RFC3339)
		}
	}
	uCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	dbUsageOK := false
	dbMap := make(map[string]storage.ObjectUsageStatRecord)
	if !lowImpact {
		tCtx, tCancel := withQueryTimeout(ctx)
		rows, err := ro.QueryContext(tCtx, queryMySQLDBUsage)
		if err == nil {
			for rows.Next() {
				var dbName, createdAt, lastWriteAt, ddlMod string
				if scanErr := rows.Scan(&dbName, &createdAt, &lastWriteAt, &ddlMod); scanErr != nil {
					continue
				}
				dbName = strings.TrimSpace(dbName)
				if dbName == "" || isMySQLSystemDB(dbName) {
					continue
				}
				dbMap[strings.ToLower(dbName)] = storage.ObjectUsageStatRecord{
					ID:            makeStableID("usgdb", serverKey, strings.ToLower(dbName)),
					ServerID:      serverID,
					Scope:         "database",
					DatabaseName:  dbName,
					LastWriteAt:   normalizeMySQLTimestampWithOffset(lastWriteAt, tzOffset),
					DDLModifiedAt: normalizeMySQLTimestampWithOffset(ddlMod, tzOffset),
					CreatedAt:     normalizeMySQLTimestampWithOffset(createdAt, tzOffset),
					StatsSince:    serverStartedAt,
					CapturedAt:    capturedAt,
				}
			}
			if rIterErr := rows.Err(); rIterErr == nil {
				dbUsageOK = true
			}
			rows.Close()
		}
		tCancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !dbUsageOK && err != nil {
			meta.AddActivityNote("usage", "mysql_usage_unavailable")
		}
	}

	rCtx, rCancel := withQueryTimeout(ctx)
	rRows, rErr := ro.QueryContext(rCtx, queryMySQLRoutineDDLByDB)
	if rErr == nil {
		for rRows.Next() {
			var dbName, ddlMod string
			if scanErr := rRows.Scan(&dbName, &ddlMod); scanErr != nil {
				continue
			}
			dbName = strings.TrimSpace(dbName)
			ddlMod = normalizeMySQLTimestampWithOffset(ddlMod, tzOffset)
			if dbName == "" || ddlMod == "" || isMySQLSystemDB(dbName) {
				continue
			}
			low := strings.ToLower(dbName)
			rec, ok := dbMap[low]
			if !ok {
				rec = storage.ObjectUsageStatRecord{
					ID:           makeStableID("usgdb", serverKey, low),
					ServerID:     serverID,
					Scope:        "database",
					DatabaseName: dbName,
					StatsSince:   serverStartedAt,
					CapturedAt:   capturedAt,
				}
			}
			if ddlMod > rec.DDLModifiedAt {
				rec.DDLModifiedAt = ddlMod
			}
			dbMap[low] = rec
		}
		_ = rRows.Err()
		rRows.Close()
	}
	rCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var tableIOStats []storage.ObjectUsageStatRecord
	perfSchemaOff := false
	psCtx, psCancel := withQueryTimeout(ctx)
	var psVal string
	if psErr := ro.QueryRowContext(psCtx, queryPerfSchemaSetting).Scan(&psVal); psErr == nil {
		norm := strings.ToUpper(strings.TrimSpace(psVal))
		if norm == "0" || norm == "OFF" || norm == "FALSE" {
			perfSchemaOff = true
			meta.AddActivityNote("usage", "mysql_usage_perf_schema_off")
		}
	}
	psCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if !perfSchemaOff {
		pCtx, pCancel := withQueryTimeout(ctx)
		pRows, pErr := ro.QueryContext(pCtx, queryMySQLPerfSchemaTableIO)
		if pErr == nil {
			const maxMySQLUsageTables = 8000
			for pRows.Next() {
				var (
					dbName, tblName   string
					readOps, writeOps int64
				)
				if scanErr := pRows.Scan(&dbName, &tblName, &readOps, &writeOps); scanErr != nil {
					continue
				}
				dbName = strings.TrimSpace(dbName)
				tblName = strings.TrimSpace(tblName)
				if dbName == "" || tblName == "" || isMySQLSystemDB(dbName) {
					continue
				}
				if len(tableIOStats) >= maxMySQLUsageTables {
					meta.AddActivityNote("usage", "mysql_usage_table_cap_reached")
					break
				}
				low := strings.ToLower(dbName)
				rec, ok := dbMap[low]
				if !ok {
					rec = storage.ObjectUsageStatRecord{
						ID:           makeStableID("usgdb", serverKey, low),
						ServerID:     serverID,
						Scope:        "database",
						DatabaseName: dbName,
						StatsSince:   serverStartedAt,
						CapturedAt:   capturedAt,
					}
				}
				rec.ReadOps += readOps
				rec.WriteOps += writeOps
				dbMap[low] = rec

				tableIOStats = append(tableIOStats, storage.ObjectUsageStatRecord{
					ID:           makeStableID("usgtbl", serverKey, low, "", strings.ToLower(tblName)),
					ServerID:     serverID,
					Scope:        "table",
					DatabaseName: dbName,
					SchemaName:   "",
					ObjectName:   tblName,
					ReadOps:      readOps,
					WriteOps:     writeOps,
					StatsSince:   serverStartedAt,
					CapturedAt:   capturedAt,
				})
			}
			if pIterErr := pRows.Err(); pIterErr != nil {
				meta.AddActivityNote("usage", "mysql_usage_table_io_unavailable")
			}
			pRows.Close()
		} else {
			meta.AddActivityNote("usage", "mysql_usage_table_io_unavailable")
		}
		pCancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}

	if len(dbMap) == 0 && len(tableIOStats) == 0 {
		return nil
	}
	for _, rec := range dbMap {
		meta.UsageStats = append(meta.UsageStats, rec)
	}
	meta.UsageStats = append(meta.UsageStats, tableIOStats...)
	if serverStartedAt != "" {
		meta.AddActivityNote("usage", "server_started_at|"+serverStartedAt)
	}
	meta.AddActivityNote("usage", "mysql_usage_update_time_caveat")
	if dbUsageOK || len(tableIOStats) > 0 {
		meta.ActivityKinds = append(meta.ActivityKinds, "usage")
	}
	return nil
}

func (s *Scanner) readServerTZOffset(ctx context.Context, ro *scanner.ReadOnlyDB) string {
	tCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	var diffSec int64
	if err := ro.QueryRowContext(tCtx, queryServerTZOffsetSeconds).Scan(&diffSec); err != nil {
		return ""
	}
	return formatOffsetISO(diffSec)
}

func formatOffsetISO(offsetSeconds int64) string {
	// Round to nearest minute so clock jitter between UTC_TIMESTAMP() and NOW() never yields ±00:01.
	mins := int64(0)
	if offsetSeconds >= 0 {
		mins = (offsetSeconds + 30) / 60
	} else {
		mins = (offsetSeconds - 30) / 60
	}
	if mins == 0 {
		return "Z"
	}
	sign := "+"
	if mins < 0 {
		sign = "-"
		mins = -mins
	}
	return fmt.Sprintf("%s%02d:%02d", sign, mins/60, mins%60)
}

func normalizeMySQLTimestampWithOffset(raw, offset string) string {
	base := normalizeMySQLTimestamp(raw)
	if base == "" || offset == "" {
		return base
	}
	if len(base) == 19 && base[10] == ' ' {
		return base[:10] + "T" + base[11:] + offset
	}
	return base
}

func normalizeMySQLTimestamp(raw string) string {
	ts := strings.TrimSpace(raw)
	if ts == "" || strings.HasPrefix(ts, "0000-00-00") {
		return ""
	}
	ts = strings.ReplaceAll(ts, "T", " ")
	if len(ts) > 19 {
		ts = ts[:19]
	}
	return ts
}
