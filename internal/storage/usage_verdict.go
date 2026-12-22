package storage

import (
	"strings"
	"time"
)

const (
	ActivityVerdictActive       = "active"
	ActivityVerdictQuiet        = "quiet"
	ActivityVerdictActiveNoDate = "active_no_date"
	ActivityVerdictShortWindow  = "short_window"
	ActivityVerdictUnknown      = "unknown"

	DefaultActiveWindowDays    = 30
	MinReliableObservationDays = 7
)

// DatabaseActivitySummary summarizes restart-resilient last-use evidence and an honest
// confidence-graded verdict so users avoid treating recent restarts or missing permissions as unused DBs.
type DatabaseActivitySummary struct {
	Verdict               string `json:"verdict"`
	LastActivityAt        string `json:"last_activity_at,omitempty"`
	LastReadAt            string `json:"last_read_at,omitempty"`
	LastWriteAt           string `json:"last_write_at,omitempty"`
	DDLModifiedAt         string `json:"ddl_modified_at,omitempty"`
	ActivitySource        string `json:"activity_source,omitempty"` // "native" | "delta" | "sessions" | "counters" | ""
	DaysSinceActivity     int    `json:"days_since_activity"`
	ObservationSince      string `json:"observation_since,omitempty"`
	ObservationDays       int    `json:"observation_days"`
	StatsSince            string `json:"stats_since,omitempty"`
	RestartedAfterLastUse bool   `json:"restarted_after_last_use,omitempty"`
	ReadOps               int64  `json:"read_ops"`
	WriteOps              int64  `json:"write_ops"`
	ActiveSessions        int    `json:"active_sessions"`
	InboundRefs           int    `json:"inbound_refs"`
}

// ActivityClassifyOptions supplies server-wide capture context alongside a database's usage row.
type ActivityClassifyOptions struct {
	UsageCapturedAt string
	UsageNotes      []string
	ServerStartedAt string
	ActiveSessions  int
	InboundRefs     int
}

var usageTimestampLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// ParseUsageTimestamp parses UTC/engine-formatted usage timestamps stored in object_usage_stats.
func ParseUsageTimestamp(raw string) (time.Time, bool) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return time.Time{}, false
	}
	for _, layout := range usageTimestampLayouts {
		if t, err := time.Parse(layout, clean); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// MaxUsageTimestamp returns the newest non-empty timestamp among values, parsing when possible.
func MaxUsageTimestamp(values ...string) string {
	best := ""
	var bestTime time.Time
	bestParsed := false
	for _, raw := range values {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		if best == "" {
			best = clean
			bestTime, bestParsed = ParseUsageTimestamp(clean)
			continue
		}
		t, parsed := ParseUsageTimestamp(clean)
		if parsed && bestParsed {
			if t.After(bestTime) {
				best = clean
				bestTime = t
			}
		} else if clean > best {
			best = clean
			bestTime = t
			bestParsed = parsed
		}
	}
	return best
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if c := strings.TrimSpace(v); c != "" {
			return c
		}
	}
	return ""
}

func daysBetweenUTC(end, start time.Time) int {
	diff := end.UTC().Sub(start.UTC())
	if diff <= 0 {
		return 0
	}
	return int(diff / (24 * time.Hour))
}

func parseUsageAvailability(notes []string) (usageUnavailable, mysqlCountersUnavailable bool) {
	for _, raw := range notes {
		code := strings.TrimSpace(strings.SplitN(raw, "|", 2)[0])
		switch code {
		case "mssql_usage_needs_view_server_state", "mssql_usage_unavailable", "mysql_usage_unavailable", "pg_usage_unavailable":
			usageUnavailable = true
		case "mysql_usage_perf_schema_off", "mysql_usage_table_io_unavailable":
			mysqlCountersUnavailable = true
		}
	}
	return usageUnavailable, mysqlCountersUnavailable
}

// ClassifyDatabaseActivity produces an honest confidence-graded verdict from stored telemetry.
func ClassifyDatabaseActivity(now time.Time, stat *ObjectUsageStatRecord, opts ActivityClassifyOptions) DatabaseActivitySummary {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}

	out := DatabaseActivitySummary{
		Verdict:           ActivityVerdictUnknown,
		DaysSinceActivity: -1,
		ObservationDays:   -1,
		ActiveSessions:    opts.ActiveSessions,
		InboundRefs:       opts.InboundRefs,
	}

	usageUnavailable, mysqlCountersUnavailable := parseUsageAvailability(opts.UsageNotes)

	var (
		nativeLast    string
		observedLast  string
		statsSince    string
		firstObserved string
		capturedAt    string
	)
	if stat != nil {
		out.LastReadAt = strings.TrimSpace(stat.LastReadAt)
		out.LastWriteAt = strings.TrimSpace(stat.LastWriteAt)
		out.DDLModifiedAt = strings.TrimSpace(stat.DDLModifiedAt)
		out.ReadOps = stat.ReadOps
		out.WriteOps = stat.WriteOps
		nativeLast = MaxUsageTimestamp(stat.LastReadAt, stat.LastWriteAt)
		observedLast = MaxUsageTimestamp(nativeLast, stat.LastObservedActivityAt)
		statsSince = firstNonEmptyStr(stat.StatsSince, opts.ServerStartedAt)
		firstObserved = firstNonEmptyStr(stat.FirstObservedAt, stat.CapturedAt)
		capturedAt = strings.TrimSpace(stat.CapturedAt)
	} else {
		statsSince = strings.TrimSpace(opts.ServerStartedAt)
	}
	out.StatsSince = statsSince
	out.LastActivityAt = observedLast

	if tObsLast, okObs := ParseUsageTimestamp(observedLast); okObs {
		if tStats, okStats := ParseUsageTimestamp(statsSince); okStats && tStats.Sub(tObsLast) > 60*time.Second {
			out.RestartedAfterLastUse = true
		}
	}

	if observedLast != "" {
		if nativeLast != "" && observedLast == nativeLast {
			out.ActivitySource = "native"
		} else {
			out.ActivitySource = "delta"
		}
	}

	// Active sessions guarantee current usage regardless of DMV timestamps or restarts.
	if opts.ActiveSessions > 0 {
		out.Verdict = ActivityVerdictActive
		out.DaysSinceActivity = 0
		if out.ActivitySource == "" {
			out.ActivitySource = "sessions"
		}
		obsSince := firstNonEmptyStr(statsSince, firstObserved)
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(now, tObs)
		}
		return out
	}

	if observedLast != "" {
		obsSince := firstNonEmptyStr(statsSince, firstObserved)
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(now, tObs)
		}
		if tLast, ok := ParseUsageTimestamp(observedLast); ok {
			days := daysBetweenUTC(now, tLast)
			out.DaysSinceActivity = days
			if days <= DefaultActiveWindowDays {
				out.Verdict = ActivityVerdictActive
			} else {
				out.Verdict = ActivityVerdictQuiet
			}
		} else {
			out.Verdict = ActivityVerdictActiveNoDate
		}
		return out
	}

	if out.ReadOps > 0 || out.WriteOps > 0 {
		out.ActivitySource = "counters"
		tFirst, okFirst := ParseUsageTimestamp(firstObserved)
		tCap, okCap := ParseUsageTimestamp(capturedAt)
		if okFirst && okCap && tCap.Sub(tFirst) >= MinReliableObservationDays*24*time.Hour {
			spanDays := daysBetweenUTC(tCap, tFirst)
			out.Verdict = ActivityVerdictQuiet
			out.ObservationSince = firstObserved
			out.ObservationDays = spanDays
			out.DaysSinceActivity = spanDays
			return out
		}
		obsSince := firstNonEmptyStr(statsSince, firstObserved)
		out.Verdict = ActivityVerdictActiveNoDate
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(now, tObs)
		}
		return out
	}

	if usageUnavailable || mysqlCountersUnavailable || strings.TrimSpace(opts.UsageCapturedAt) == "" {
		out.Verdict = ActivityVerdictUnknown
		return out
	}

	// Strictly prefer stats_since so a recent restart never inflates idle duration.
	obsSince := firstNonEmptyStr(statsSince, firstObserved)
	out.ObservationSince = obsSince
	tEnd := now
	if tCap, ok := ParseUsageTimestamp(capturedAt); ok {
		tEnd = tCap
	} else if tUCap, ok := ParseUsageTimestamp(opts.UsageCapturedAt); ok {
		tEnd = tUCap
	}
	if tObs, ok := ParseUsageTimestamp(obsSince); ok {
		spanDays := daysBetweenUTC(tEnd, tObs)
		out.ObservationDays = spanDays
		if spanDays >= MinReliableObservationDays {
			out.Verdict = ActivityVerdictQuiet
			out.DaysSinceActivity = spanDays
			return out
		}
	}
	out.Verdict = ActivityVerdictShortWindow
	return out
}
