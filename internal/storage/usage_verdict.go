package storage

import (
	"encoding/json"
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
	CapturedAt            string `json:"captured_at,omitempty"`
	RestartedAfterLastUse bool   `json:"restarted_after_last_use,omitempty"`
	ReadOps               int64  `json:"read_ops"`
	WriteOps              int64  `json:"write_ops"`
	ActiveSessions        int    `json:"active_sessions"`
	InboundRefs           int    `json:"inbound_refs"`
}

// ActivityClassifyOptions supplies server-wide capture context alongside a database's usage row.
type ActivityClassifyOptions struct {
	UsageCapturedAt    string
	UsageNotes         []string
	ServerStartedAt    string
	SessionsCapturedAt string
	CreatedAt          string
	AutoClose          bool
	ActiveSessions     int
	InboundRefs        int
}

// IsDatabaseAutoClose reports whether a database's metadata_json records SQL Server AUTO_CLOSE=ON.
func IsDatabaseAutoClose(metadataJSON string) bool {
	raw := strings.TrimSpace(metadataJSON)
	if raw == "" {
		return false
	}
	var parsed struct {
		AutoClose bool `json:"auto_close"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return false
	}
	return parsed.AutoClose
}

var usageTimestampLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05Z07:00",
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
		createdAt     string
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
		createdAt = firstNonEmptyStr(stat.CreatedAt, opts.CreatedAt)
		capturedAt = firstNonEmptyStr(stat.CapturedAt, opts.UsageCapturedAt)
	} else {
		statsSince = strings.TrimSpace(opts.ServerStartedAt)
		createdAt = strings.TrimSpace(opts.CreatedAt)
		capturedAt = strings.TrimSpace(opts.UsageCapturedAt)
	}
	out.StatsSince = statsSince
	out.LastActivityAt = observedLast

	// G7: anchor all idle/observation day math to the capture timestamp, not wall-clock today.
	refTime := now
	if tCap, okCap := ParseUsageTimestamp(capturedAt); okCap {
		refTime = tCap
		out.CapturedAt = capturedAt
	}

	clampObsSince := func(base string) string {
		if createdAt == "" {
			return base
		}
		if base == "" {
			return createdAt
		}
		return MaxUsageTimestamp(base, createdAt)
	}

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

	// Active sessions guarantee current usage at the scan instant regardless of DMV timestamps or restarts.
	if opts.ActiveSessions > 0 {
		out.Verdict = ActivityVerdictActive
		out.DaysSinceActivity = 0
		if out.ActivitySource == "" {
			out.ActivitySource = "sessions"
		}
		if sc := strings.TrimSpace(opts.SessionsCapturedAt); sc != "" {
			out.CapturedAt = sc
			if tSC, okSC := ParseUsageTimestamp(sc); okSC {
				refTime = tSC
			}
		}
		obsSince := clampObsSince(firstNonEmptyStr(statsSince, firstObserved))
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(refTime, tObs)
		}
		return out
	}

	if observedLast != "" {
		obsSince := clampObsSince(firstNonEmptyStr(statsSince, firstObserved))
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(refTime, tObs)
		}
		if tLast, ok := ParseUsageTimestamp(observedLast); ok {
			days := daysBetweenUTC(refTime, tLast)
			out.DaysSinceActivity = days
			if days <= DefaultActiveWindowDays {
				out.Verdict = ActivityVerdictActive
			} else {
				// G9: AUTO_CLOSE drops DMV entries whenever the DB closes, so stale dates cannot prove inactivity.
				if opts.AutoClose {
					out.Verdict = ActivityVerdictUnknown
					out.DaysSinceActivity = -1
					return out
				}
				// G8: without read timestamps and with performance_schema unavailable, old write dates cannot prove inactivity.
				if mysqlCountersUnavailable && out.LastReadAt == "" {
					out.Verdict = ActivityVerdictUnknown
					out.DaysSinceActivity = -1
					return out
				}
				// G8: un-timestamped read counters with an old write date stay active_no_date until proven flat for >= 7d.
				if out.ReadOps > 0 && out.LastReadAt == "" {
					quietStart := firstObserved
					tQuiet, okQuiet := ParseUsageTimestamp(quietStart)
					if stat != nil && strings.TrimSpace(stat.LastObservedActivityAt) != "" {
						if tDelta, okDelta := ParseUsageTimestamp(stat.LastObservedActivityAt); okDelta && (!okQuiet || tDelta.After(tQuiet)) {
							quietStart = strings.TrimSpace(stat.LastObservedActivityAt)
							tQuiet = tDelta
							okQuiet = true
						}
					}
					if !okQuiet || refTime.Sub(tQuiet) < MinReliableObservationDays*24*time.Hour {
						out.Verdict = ActivityVerdictActiveNoDate
						out.DaysSinceActivity = -1
						return out
					}
					spanDays := daysBetweenUTC(refTime, tQuiet)
					out.Verdict = ActivityVerdictQuiet
					out.ObservationSince = quietStart
					out.ObservationDays = spanDays
					out.DaysSinceActivity = spanDays
					return out
				}
				out.Verdict = ActivityVerdictQuiet
			}
		} else {
			out.Verdict = ActivityVerdictActiveNoDate
		}
		return out
	}

	if out.ReadOps > 0 || out.WriteOps > 0 {
		if opts.AutoClose {
			out.Verdict = ActivityVerdictUnknown
			out.DaysSinceActivity = -1
			return out
		}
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
		obsSince := clampObsSince(firstNonEmptyStr(statsSince, firstObserved))
		out.Verdict = ActivityVerdictActiveNoDate
		out.ObservationSince = obsSince
		if tObs, ok := ParseUsageTimestamp(obsSince); ok {
			out.ObservationDays = daysBetweenUTC(refTime, tObs)
		}
		return out
	}

	// G9: AUTO_CLOSE databases lose DMV counters upon closing, so 0 rows never proves inactivity.
	if opts.AutoClose || usageUnavailable || mysqlCountersUnavailable || strings.TrimSpace(opts.UsageCapturedAt) == "" {
		out.Verdict = ActivityVerdictUnknown
		return out
	}

	// Strictly prefer the newer of stats_since and created_at so restarts or new DBs never inflate idle duration.
	obsSince := clampObsSince(firstNonEmptyStr(statsSince, firstObserved))
	out.ObservationSince = obsSince
	if tObs, ok := ParseUsageTimestamp(obsSince); ok {
		spanDays := daysBetweenUTC(refTime, tObs)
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
