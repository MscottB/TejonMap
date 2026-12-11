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
			LastRunAt:    strings.TrimSpace(lastExecuted),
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
