package storage

import (
	"testing"
	"time"
)

func TestClassifyDatabaseActivity(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name              string
		stat              *ObjectUsageStatRecord
		opts              ActivityClassifyOptions
		wantVerdict       string
		wantSource        string
		wantDays          int
		wantRestarted     bool
		wantInboundRefs   int
	}{
		{
			name: "active native read within 30d",
			stat: &ObjectUsageStatRecord{
				LastReadAt:      "2026-12-17 12:00:00",
				ReadOps:         100,
				StatsSince:      "2026-10-01 00:00:00",
				CapturedAt:      "2026-12-22T12:00:00Z",
				FirstObservedAt: "2026-10-05T00:00:00Z",
			},
			opts:            ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z", InboundRefs: 2},
			wantVerdict:     ActivityVerdictActive,
			wantSource:      "native",
			wantDays:        5,
			wantInboundRefs: 2,
		},
		{
			name: "quiet historical native preserved after server restart",
			stat: &ObjectUsageStatRecord{
				LastWriteAt:            "2026-10-01 12:00:00",
				LastObservedActivityAt: "2026-10-01 12:00:00",
				ReadOps:                0,
				WriteOps:               0,
				StatsSince:             "2026-12-20 08:00:00",
				CapturedAt:             "2026-12-22T12:00:00Z",
			},
			opts:          ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"},
			wantVerdict:   ActivityVerdictQuiet,
			wantSource:    "native",
			wantDays:      82,
			wantRestarted: true,
		},
		{
			name: "delta-detected activity within window",
			stat: &ObjectUsageStatRecord{
				LastObservedActivityAt: "2026-12-19T12:00:00Z",
				ReadOps:                620,
				StatsSince:             "2026-09-01 00:00:00",
				CapturedAt:             "2026-12-22T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"},
			wantVerdict: ActivityVerdictActive,
			wantSource:  "delta",
			wantDays:    3,
		},
		{
			name: "active sessions override idle timestamp",
			stat: &ObjectUsageStatRecord{
				LastWriteAt: "2026-08-01 00:00:00",
				ReadOps:     10,
				StatsSince:  "2026-12-21 00:00:00",
			},
			opts:          ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T11:00:00Z", ActiveSessions: 3},
			wantVerdict:   ActivityVerdictActive,
			wantSource:    "native",
			wantDays:      0,
			wantRestarted: true,
		},
		{
			name: "active sessions with no timestamp use sessions source",
			stat: &ObjectUsageStatRecord{ReadOps: 0, WriteOps: 0},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T11:00:00Z", ActiveSessions: 1},
			wantVerdict: ActivityVerdictActive,
			wantSource:  "sessions",
			wantDays:    0,
		},
		{
			name: "single scan with counters 40d ago is active_no_date, NOT quiet",
			stat: &ObjectUsageStatRecord{
				ReadOps:         500,
				WriteOps:        20,
				StatsSince:      "2026-09-01 00:00:00",
				FirstObservedAt: "2026-11-12T12:00:00Z",
				CapturedAt:      "2026-11-12T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-11-12T12:00:00Z"},
			wantVerdict: ActivityVerdictActiveNoDate,
			wantSource:  "counters",
			wantDays:    -1,
		},
		{
			name: "frozen counters across two scans >=7d apart classify quiet",
			stat: &ObjectUsageStatRecord{
				ReadOps:         500,
				WriteOps:        20,
				StatsSince:      "2026-09-01 00:00:00",
				FirstObservedAt: "2026-12-01T12:00:00Z",
				CapturedAt:      "2026-12-22T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"},
			wantVerdict: ActivityVerdictQuiet,
			wantSource:  "counters",
			wantDays:    21,
		},
		{
			name: "zero ops with stats_since 2 days ago is short_window",
			stat: &ObjectUsageStatRecord{
				ReadOps:         0,
				WriteOps:        0,
				StatsSince:      "2026-12-20 12:00:00",
				FirstObservedAt: "2026-11-01T12:00:00Z",
				CapturedAt:      "2026-12-22T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"},
			wantVerdict: ActivityVerdictShortWindow,
			wantSource:  "",
			wantDays:    -1,
		},
		{
			name: "zero ops with stats_since 14 days ago is quiet",
			stat: &ObjectUsageStatRecord{
				ReadOps:    0,
				WriteOps:   0,
				StatsSince: "2026-12-08 12:00:00",
				CapturedAt: "2026-12-22T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"},
			wantVerdict: ActivityVerdictQuiet,
			wantSource:  "",
			wantDays:    14,
		},
		{
			name: "mysql perf_schema_off without timestamps is unknown",
			stat: &ObjectUsageStatRecord{
				ReadOps:    0,
				WriteOps:   0,
				StatsSince: "2026-10-01 00:00:00",
				CapturedAt: "2026-12-22T12:00:00Z",
			},
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z", UsageNotes: []string{"mysql_usage_perf_schema_off"}},
			wantVerdict: ActivityVerdictUnknown,
			wantSource:  "",
			wantDays:    -1,
		},
		{
			name:        "missing view server state without row is unknown",
			stat:        nil,
			opts:        ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z", UsageNotes: []string{"mssql_usage_needs_view_server_state"}},
			wantVerdict: ActivityVerdictUnknown,
			wantSource:  "",
			wantDays:    -1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyDatabaseActivity(now, tc.stat, tc.opts)
			if got.Verdict != tc.wantVerdict {
				t.Fatalf("Verdict = %q, want %q (%+v)", got.Verdict, tc.wantVerdict, got)
			}
			if got.ActivitySource != tc.wantSource {
				t.Fatalf("ActivitySource = %q, want %q", got.ActivitySource, tc.wantSource)
			}
			if got.DaysSinceActivity != tc.wantDays {
				t.Fatalf("DaysSinceActivity = %d, want %d", got.DaysSinceActivity, tc.wantDays)
			}
			if got.RestartedAfterLastUse != tc.wantRestarted {
				t.Fatalf("RestartedAfterLastUse = %v, want %v", got.RestartedAfterLastUse, tc.wantRestarted)
			}
			if got.InboundRefs != tc.wantInboundRefs {
				t.Fatalf("InboundRefs = %d, want %d", got.InboundRefs, tc.wantInboundRefs)
			}
		})
	}
}

func TestClassifyDatabaseActivityG7G8G9(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

	t.Run("G7 counts idle days up to capturedAt not today", func(t *testing.T) {
		capAt := "2026-06-25T12:00:00Z" // 180 days before now
		got := ClassifyDatabaseActivity(now, &ObjectUsageStatRecord{
			LastWriteAt: capAt,
			WriteOps:    40,
			StatsSince:  "2026-01-01T00:00:00Z",
			CapturedAt:  capAt,
		}, ActivityClassifyOptions{UsageCapturedAt: capAt})
		if got.Verdict != ActivityVerdictActive || got.DaysSinceActivity != 0 {
			t.Fatalf("G7 FAIL: want active/0d relative to capturedAt, got %+v", got)
		}
	})

	t.Run("G8 mysql reads with old write date and short observation is active_no_date", func(t *testing.T) {
		got := ClassifyDatabaseActivity(now, &ObjectUsageStatRecord{
			LastWriteAt:     "2026-09-13T12:00:00Z", // 100d old
			ReadOps:         1000000,
			WriteOps:        10,
			StatsSince:      "2026-08-01T00:00:00Z",
			FirstObservedAt: "2026-12-20T12:00:00Z", // only 2d observed
			CapturedAt:      "2026-12-22T12:00:00Z",
		}, ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"})
		if got.Verdict != ActivityVerdictActiveNoDate {
			t.Fatalf("G8 FAIL: want active_no_date when reads exist without >=7d flat window, got %+v", got)
		}
	})

	t.Run("G8 mysql perf_schema off with old write date and no read date is unknown", func(t *testing.T) {
		got := ClassifyDatabaseActivity(now, &ObjectUsageStatRecord{
			LastWriteAt: "2026-09-13T12:00:00Z",
			StatsSince:  "2026-08-01T00:00:00Z",
			CapturedAt:  "2026-12-22T12:00:00Z",
		}, ActivityClassifyOptions{
			UsageCapturedAt: "2026-12-22T12:00:00Z",
			UsageNotes:      []string{"mysql_usage_perf_schema_off"},
		})
		if got.Verdict != ActivityVerdictUnknown {
			t.Fatalf("G8 FAIL: want unknown when perf_schema is off and no read date, got %+v", got)
		}
	})

	t.Run("G9 newly created DB does not inherit 200d server start window", func(t *testing.T) {
		got := ClassifyDatabaseActivity(now, &ObjectUsageStatRecord{
			CreatedAt:  "2026-12-21T12:00:00Z", // yesterday
			StatsSince: "2026-06-05T12:00:00Z", // 200d ago
			CapturedAt: "2026-12-22T12:00:00Z",
		}, ActivityClassifyOptions{UsageCapturedAt: "2026-12-22T12:00:00Z"})
		if got.Verdict != ActivityVerdictShortWindow || got.ObservationDays != 1 {
			t.Fatalf("G9 FAIL: want short_window/1d for DB created yesterday, got %+v", got)
		}
	})
}
