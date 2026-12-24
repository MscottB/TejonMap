package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tejonmap/internal/scanner"
)

func has(sub string) func(string) bool {
	return func(sql string) bool { return strings.Contains(sql, sub) }
}

func scanActivityWith(t *testing.T, defaultDB string, exps ...queryExpectation) (scanner.ServerMeta, []string) {
	t.Helper()
	var opened []string
	withDefault := append([]queryExpectation(nil), exps...)
	withDefault = append(withDefault, queryExpectation{match: has("pg_stat_database"), rows: [][]any{}})
	sc := newWithRunner(func(_ context.Context, _ scanner.ServerConfig, db string) (queryRunner, error) {
		opened = append(opened, db)
		if db == "locked" {
			return nil, errors.New("permission denied for database")
		}
		return &mockRunner{expectations: withDefault}, nil
	})
	cfg := scanner.ServerConfig{ID: "srv-pg", Host: "pg.internal", DefaultDB: defaultDB, Username: "tejonmap_ro"}
	var meta scanner.ServerMeta
	if err := sc.scanActivity(context.Background(), &mockRunner{expectations: withDefault}, cfg, effectiveServerKey(cfg), &meta); err != nil {
		t.Fatalf("scanActivity: %v", err)
	}
	return meta, opened
}

func TestScanActivitySaysWhatIsSwitchedOff(t *testing.T) {
	settings := func(track, cronDB string) queryExpectation {
		return queryExpectation{match: has("track_functions"), rows: [][]any{{track, cronDB, true, cronDB != ""}}}
	}
	probe := func(installed, usage, jobSel, runsSel, all bool) queryExpectation {
		return queryExpectation{match: has("sees_all_rows"), rows: [][]any{{installed, usage, jobSel, runsSel, all}}}
	}
	cases := []struct {
		name      string
		defaultDB string
		exps      []queryExpectation
		wantNotes map[string][]string
		wantPerDB []string
	}{
		{"nothing enabled", "postgres", []queryExpectation{settings("none", "")},
			map[string][]string{"routine": {"pg_track_functions_off"}, "job": {"pg_cron_missing"}}, nil},
		{"pg_cron hides its settings from a plain role", "postgres",
			[]queryExpectation{{match: has("track_functions"), rows: [][]any{{"pl", "", false, true}}}},
			map[string][]string{"job": {"pg_cron_setting_hidden"}}, []string{"routine"}},
		{"preloaded but extension not created", "postgres", []queryExpectation{settings("pl", "postgres"), probe(false, false, false, false, false)},
			map[string][]string{"job": {"pg_cron_not_created|postgres"}}, []string{"routine"}},
		{"no read permission", "postgres", []queryExpectation{settings("all", "postgres"), probe(true, true, false, false, false)},
			map[string][]string{"job": {"pg_cron_denied|postgres"}}, []string{"routine"}},
		{"cannot connect to the cron database", "app", []queryExpectation{settings("all", "locked")},
			map[string][]string{"job": {"pg_cron_no_connect|locked"}}, []string{"routine"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			meta, _ := scanActivityWith(t, tc.defaultDB, tc.exps...)
			if !reflect.DeepEqual(meta.ActivityNotes, tc.wantNotes) || !reflect.DeepEqual(meta.ActivityPerDB, tc.wantPerDB) {
				t.Fatalf("notes=%v perDB=%v, want notes=%v perDB=%v", meta.ActivityNotes, meta.ActivityPerDB, tc.wantNotes, tc.wantPerDB)
			}
			if len(meta.ActivityKinds) != 0 || len(meta.Activity) != 0 || len(meta.ExternalLinks) != 0 || meta.JobStepsFailed {
				t.Fatalf("nothing should be captured: %+v", meta)
			}
		})
	}
}

func TestScanActivityReadsCronJobsFromTheirDatabase(t *testing.T) {
	meta, opened := scanActivityWith(t, "app",
		queryExpectation{match: has("track_functions"), rows: [][]any{{"pl", "ops", true, true}}},
		queryExpectation{match: has("sees_all_rows"), rows: [][]any{{true, true, true, true, false}}},
		queryExpectation{match: has("FROM cron.job j"), rows: [][]any{
			{int64(1), "carga_nocturna", true, "0 3 * * *", "CALL etl.cargar_sabana()", "dwh"},
			{int64(2), "", false, "*/5 * * * *", "SELECT limpiar('password=hunter2')", "app"},
		}},
		queryExpectation{match: has("FROM cron.job_run_details d"), rows: [][]any{
			{int64(1), int64(30), int64(3), int64(2592000), "2026-12-10 03:00:00", "failed", "2026-12-10 03:00:00", "ERROR: deadlock detected"},
		}},
	)
	if !reflect.DeepEqual(opened, []string{"ops"}) {
		t.Fatalf("expected one extra connection, to the cron database; got %v", opened)
	}
	if !reflect.DeepEqual(meta.ActivityKinds, []string{"job"}) || !reflect.DeepEqual(meta.ActivityNotes, map[string][]string{"job": {"pg_cron_own_jobs_only"}}) {
		t.Fatalf("kinds=%v notes=%v", meta.ActivityKinds, meta.ActivityNotes)
	}
	if len(meta.Activity) != 2 || len(meta.ExternalLinks) != 2 {
		t.Fatalf("expected 2 jobs and 2 links, got %+v / %+v", meta.Activity, meta.ExternalLinks)
	}
	a := meta.Activity[0]
	if a.Kind != "job" || a.Name != "carga_nocturna" || !a.Enabled || a.RunCount != 30 || a.FailCount != 3 || a.LastStatus != "failed" || a.LastError != "ERROR: deadlock detected" {
		t.Fatalf("job with history: %+v", a)
	}
	if b := meta.Activity[1]; b.Enabled || b.RunCount != 0 || !strings.HasPrefix(b.Name, "#2 SELECT limpiar(") || strings.Contains(b.Name, "hunter2") {
		t.Fatalf("unnamed job without history: %+v", b)
	}
	link := meta.ExternalLinks[0]
	if link.LinkType != "job_step" || link.TargetRaw != "CALL etl.cargar_sabana()" || link.TargetDB != "dwh" || !strings.Contains(link.MetadataJSON, `"job_name":"carga_nocturna"`) {
		t.Fatalf("job link for lineage: %+v", link)
	}
	if strings.Contains(meta.ExternalLinks[1].TargetRaw, "hunter2") {
		t.Fatalf("command stored with a secret: %q", meta.ExternalLinks[1].TargetRaw)
	}
}

func TestReadDBFunctionStats(t *testing.T) {
	sc := newWithRunner(nil)
	stats, ok := sc.readDBFunctionStats(context.Background(), &mockRunner{expectations: []queryExpectation{
		{match: has("pg_stat_user_functions"), rows: [][]any{{"analytics", "fn_recalculate_commission", int64(42), int64(86400)}}},
	}}, "srv-pg", "key", "analytics_dwh")
	if !ok || len(stats) != 1 || stats[0].Kind != "routine" || stats[0].DatabaseName != "analytics_dwh" || stats[0].RunCount != 42 || stats[0].WindowSeconds != 86400 || stats[0].ServerID != "srv-pg" {
		t.Fatalf("ok=%v stats=%+v", ok, stats)
	}
	if _, ok := sc.readDBFunctionStats(context.Background(), &mockRunner{}, "srv-pg", "key", "x"); ok {
		t.Fatal("a failed read must not count as captured (it would wipe the previous counters)")
	}
}

func TestScanUsageStatsResetNullAndUnavailableB16(t *testing.T) {
	// 1. NULL stats_reset (empty string) must keep StatsSince empty, NOT substitute serverStartedAt.
	meta, _ := scanActivityWith(t, "app",
		queryExpectation{match: has("track_functions"), rows: [][]any{{"none", "", true, false}}},
		queryExpectation{match: has("pg_stat_database"), rows: [][]any{
			{"app", "2026-01-01 00:00:00", "", int64(42), int64(7), 160004},
		}},
	)
	if len(meta.UsageStats) != 1 {
		t.Fatalf("expected 1 PG usage stat, got %d", len(meta.UsageStats))
	}
	if meta.UsageStats[0].StatsSince != "" {
		t.Fatalf("B16 FAIL: NULL stats_reset must leave StatsSince empty, got %q", meta.UsageStats[0].StatsSince)
	}

	// 2. Query error on pg_stat_database must emit pg_usage_unavailable note and not mark usage captured.
	metaErr, _ := scanActivityWith(t, "app",
		queryExpectation{match: has("track_functions"), rows: [][]any{{"none", "", true, false}}},
		queryExpectation{match: has("pg_stat_database"), err: errors.New("permission denied for view pg_stat_database")},
	)
	if !reflect.DeepEqual(metaErr.ActivityNotes["usage"], []string{"pg_usage_unavailable"}) {
		t.Fatalf("B16 FAIL: expected pg_usage_unavailable note, got %v", metaErr.ActivityNotes)
	}
	for _, k := range metaErr.ActivityKinds {
		if k == "usage" {
			t.Fatalf("B16 FAIL: usage must not be in ActivityKinds on error")
		}
	}
}

func TestScanUsageG11IgnoresCatalogCountersAndRollsUpUserTables(t *testing.T) {
	meta, _ := scanActivityWith(t, "idle_db",
		queryExpectation{match: has("track_functions"), rows: [][]any{{"none", "", true, false}}},
		queryExpectation{match: has("pg_stat_database"), rows: [][]any{
			{"idle_db", "2026-01-01T00:00:00Z", "2026-10-01T00:00:00Z", int64(99999), int64(500), 160004},
		}},
	)
	if len(meta.UsageStats) != 1 {
		t.Fatalf("expected 1 PG usage stat, got %d", len(meta.UsageStats))
	}
	if meta.UsageStats[0].ReadOps != 0 || meta.UsageStats[0].WriteOps != 0 || !meta.UsageStats[0].PreserveCounters {
		t.Fatalf("G11 FAIL: pg_stat_database counters must not be stored (catalog scan noise): %+v", meta.UsageStats[0])
	}

	sc := newWithRunner(nil)
	stats, ok := sc.readDBTableUsage(context.Background(), &mockRunner{expectations: []queryExpectation{
		{match: has("pg_stat_user_tables"), rows: [][]any{
			{"public", "orders", "2026-12-20T10:00:00Z", int64(12), int64(3)},
			{"public", "items", "2026-12-21T15:00:00Z", int64(8), int64(1)},
		}},
	}}, "srv-pg", "key", "app_db", 160004)
	if !ok {
		t.Fatalf("readDBTableUsage failed")
	}
	var dbRowFound bool
	for _, r := range stats {
		if r.Scope == "database" {
			dbRowFound = true
			if r.ReadOps != 20 || r.WriteOps != 4 || r.LastReadAt != "2026-12-21T15:00:00Z" || r.PreserveCounters {
				t.Fatalf("G11 FAIL: unexpected user-table rollup row: %+v", r)
			}
		}
	}
	if !dbRowFound {
		t.Fatalf("G11 FAIL: expected database rollup row from pg_stat_user_tables")
	}
}
