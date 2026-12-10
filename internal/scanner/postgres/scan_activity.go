package postgres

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

// pg_cron writes free text here; anything not listed is shown without a status.
var cronRunStatus = map[string]string{
	"succeeded": "succeeded", "failed": "failed",
	"starting": "running", "running": "running", "sending": "running", "connecting": "running",
}

// scanActivity records whether the server counts function calls and reads the pg_cron jobs.
// Both are optional server features: the scan never fails over them, and meta.ActivityNotes
// carries a code for whatever is switched off or unreadable so the UI can say how to enable it.
func (s *Scanner) scanActivity(ctx context.Context, ro queryRunner, cfg scanner.ServerConfig, serverKey string, meta *scanner.ServerMeta) error {
	var trackFunctions, cronDB string
	var readsAllSettings, cronPackaged bool
	qCtx, cancel := withQueryTimeout(ctx)
	err := ro.QueryRow(qCtx, queryActivitySettings).Scan(&trackFunctions, &cronDB, &readsAllSettings, &cronPackaged)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		meta.JobStepsFailed = true // nothing learned: the previous capture stays as it was
		return nil
	}

	if strings.EqualFold(strings.TrimSpace(trackFunctions), "none") {
		meta.AddActivityNote("routine", "pg_track_functions_off")
	} else {
		meta.ActivityPerDB = append(meta.ActivityPerDB, "routine") // the rows come from each database scan
	}

	cronDB = strings.TrimSpace(cronDB)
	if cronDB == "" { // the setting only exists once pg_cron is in shared_preload_libraries
		if cronPackaged && !readsAllSettings { // installed, but pg_cron hides its settings from this role
			meta.AddActivityNote("job", "pg_cron_setting_hidden")
		} else {
			meta.AddActivityNote("job", "pg_cron_missing")
		}
		return nil
	}
	cron := ro
	if cronDB != effectiveDBName(cfg.DefaultDB) {
		// pg_cron keeps its tables in one database only, so this connects there even when that
		// database is not part of the scan.
		cron, err = s.openRunner(ctx, cfg, cronDB)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			meta.AddActivityNote("job", "pg_cron_no_connect|"+cronDB)
			return nil
		}
		defer cron.Close()
	}
	if err := s.scanCronJobs(ctx, cron, cfg.ID, serverKey, cronDB, cron != ro, meta); err != nil {
		return err
	}
	return ctx.Err()
}

type cronJob struct {
	id                                int64
	name, schedule, command, database string
	active                            bool
}

// scanCronJobs returns an error only when ctx is done.
func (s *Scanner) scanCronJobs(ctx context.Context, ro queryRunner, serverID, serverKey, cronDB string, otherDB bool, meta *scanner.ServerMeta) error {
	var installed, schemaUsage, jobSelect, runsSelect, seesAllRows bool
	qCtx, cancel := withQueryTimeout(ctx)
	err := ro.QueryRow(qCtx, queryCronProbe).Scan(&installed, &schemaUsage, &jobSelect, &runsSelect, &seesAllRows)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch {
	case err != nil && otherDB: // the connection is only opened by its first query
		meta.AddActivityNote("job", "pg_cron_no_connect|"+cronDB)
		return nil
	case err != nil:
		meta.JobStepsFailed = true
		return nil
	case !installed:
		meta.AddActivityNote("job", "pg_cron_not_created|"+cronDB)
		return nil
	case !schemaUsage || !jobSelect:
		meta.AddActivityNote("job", "pg_cron_denied|"+cronDB)
		return nil
	}

	jobs, err := s.readCronJobs(ctx, ro)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		meta.AddActivityNote("job", "pg_cron_denied|"+cronDB)
		return nil
	}
	history := map[int64]storage.ActivityStatRecord{}
	if runsSelect {
		history, err = s.readCronHistory(ctx, ro)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		runsSelect = err == nil
	}

	capturedAt := s.utcNow().Format(time.RFC3339)
	for _, job := range jobs {
		cleanCmd := scanner.SanitizeSecrets(job.command)
		name := strings.TrimSpace(job.name)
		if name == "" { // jobs scheduled without a name: show what they run instead
			name = fmt.Sprintf("#%d %s", job.id, truncateRunes(cleanCmd, 60))
		}
		jobID := strconv.FormatInt(job.id, 10)

		a := history[job.id]
		a.ID = makeStableID("actjob", serverKey, "pg_cron", jobID)
		a.ServerID, a.Kind, a.Name, a.Enabled, a.CapturedAt = serverID, "job", name, job.active, capturedAt
		a.LastStatus = cronRunStatus[strings.ToLower(a.LastStatus)]
		a.LastError = scanner.SanitizeSecrets(a.LastError)
		meta.Activity = append(meta.Activity, a)

		// Same shape as a SQL Server Agent step, so lineage can tell which job calls a routine.
		metaJSON, _ := json.Marshal(map[string]any{"job_id": jobID, "job_name": name, "enabled": job.active, "schedule": job.schedule})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("jobstep", serverKey, "pg_cron", jobID),
			SourceServerID: serverID,
			LinkType:       "job_step",
			Name:           fmt.Sprintf("%s / %s", name, job.schedule),
			Provider:       "pg_cron",
			TargetRaw:      cleanCmd,
			TargetDB:       job.database,
			MetadataJSON:   string(metaJSON),
		})
	}
	meta.ActivityKinds = append(meta.ActivityKinds, "job")
	if !runsSelect {
		meta.AddActivityNote("job", "pg_cron_no_history")
	}
	if !seesAllRows { // row-level security shows a plain role only the jobs that run as itself
		meta.AddActivityNote("job", "pg_cron_own_jobs_only")
	}
	return nil
}

func (s *Scanner) readCronJobs(ctx context.Context, ro queryRunner) ([]cronJob, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	rows, err := ro.Query(qCtx, queryCronJobs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []cronJob
	for rows.Next() {
		var j cronJob
		if err := rows.Scan(&j.id, &j.name, &j.active, &j.schedule, &j.command, &j.database); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Scanner) readCronHistory(ctx context.Context, ro queryRunner) (map[int64]storage.ActivityStatRecord, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	rows, err := ro.Query(qCtx, queryCronRunHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]storage.ActivityStatRecord{}
	for rows.Next() {
		var (
			jobID int64
			a     storage.ActivityStatRecord
		)
		if err := rows.Scan(&jobID, &a.RunCount, &a.FailCount, &a.WindowSeconds, &a.LastRunAt, &a.LastStatus, &a.LastFailedAt, &a.LastError); err != nil {
			return nil, err
		}
		out[jobID] = a
	}
	return out, rows.Err()
}

// readDBFunctionStats returns how many times each function of this database ran, as counted by the
// server when track_functions is on. PostgreSQL keeps no "last run" time. ok is false when the
// counters could not be read; the catalog scan goes on either way.
func (s *Scanner) readDBFunctionStats(ctx context.Context, ro queryRunner, serverID, serverKey, dbName string) (stats []storage.ActivityStatRecord, ok bool) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	rows, err := ro.Query(qCtx, queryDBFunctionStats)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	capturedAt := s.utcNow().Format(time.RFC3339)
	for rows.Next() {
		a := storage.ActivityStatRecord{ServerID: serverID, Kind: "routine", DatabaseName: dbName, Enabled: true, CapturedAt: capturedAt}
		if err := rows.Scan(&a.SchemaName, &a.Name, &a.RunCount, &a.WindowSeconds); err != nil {
			return nil, false
		}
		a.ID = makeStableID("actrt", serverKey, dbName, a.SchemaName, a.Name)
		stats = append(stats, a)
	}
	if rows.Err() != nil {
		return nil, false
	}
	return stats, true
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
