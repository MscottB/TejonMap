package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"tejonmap/internal/storage"
)

func parseUsageCaptureMeta(caps map[string]storage.ActivityCapture, dbUsage []storage.ObjectUsageStatRecord) (capturedAt, serverStartedAt string, notes []string, unavailable bool) {
	rawNotes := caps["usage"].Notes
	notes = make([]string, 0, len(rawNotes))
	for _, note := range rawNotes {
		if strings.HasPrefix(note, "server_started_at|") {
			serverStartedAt = strings.TrimSpace(strings.TrimPrefix(note, "server_started_at|"))
			continue
		}
		notes = append(notes, note)
		switch strings.TrimSpace(strings.SplitN(note, "|", 2)[0]) {
		case "mssql_usage_needs_view_server_state", "mssql_usage_unavailable", "mysql_usage_unavailable", "pg_usage_unavailable":
			unavailable = true
		}
	}
	capturedAt = caps["usage"].CapturedAt
	if capturedAt == "" && !unavailable && len(dbUsage) > 0 {
		capturedAt = dbUsage[0].CapturedAt
	}
	return capturedAt, serverStartedAt, notes, unavailable
}

func countServerInboundDBRefs(ctx context.Context, st *storage.Store, serverID string, dbs []storage.DatabaseRecord) (map[string]int, []string) {
	inbound := make(map[string]int)
	var warnings []string
	if len(dbs) == 0 {
		return inbound, nil
	}
	dbIDByLower := make(map[string]string, len(dbs))
	for _, db := range dbs {
		low := strings.ToLower(strings.TrimSpace(db.Name))
		if low != "" {
			dbIDByLower[low] = db.ID
		}
	}
	for _, db := range dbs {
		refs, err := st.ListCodeReferences(ctx, db.ID)
		if err != nil {
			warnings = append(warnings, "code references unavailable for "+db.Name+": "+err.Error())
			continue
		}
		for _, r := range refs {
			if r.ResolvedDatabaseID != "" && r.ResolvedDatabaseID != db.ID {
				inbound[r.ResolvedDatabaseID]++
				continue
			}
			if r.TargetServerRaw != "" {
				continue
			}
			targetLow := strings.ToLower(strings.TrimSpace(r.TargetDBRaw))
			if targetLow == "" {
				continue
			}
			if targetID, ok := dbIDByLower[targetLow]; ok && targetID != db.ID {
				inbound[targetID]++
			}
		}
	}
	if links, err := st.ListExternalLinks(ctx, serverID); err == nil {
		for _, l := range links {
			if l.ResolvedDatabaseID != "" && l.ResolvedDatabaseID != l.SourceDatabaseID {
				inbound[l.ResolvedDatabaseID]++
				continue
			}
			if l.LinkType != "job_step" {
				continue
			}
			targetLow := strings.ToLower(strings.TrimSpace(l.TargetDB))
			if targetID, ok := dbIDByLower[targetLow]; ok {
				inbound[targetID]++
			}
		}
	} else {
		warnings = append(warnings, "external links unavailable for server "+serverID+": "+err.Error())
	}
	return inbound, warnings
}

func buildServerDatabaseActivityFromLoaded(
	ctx context.Context,
	st *storage.Store,
	serverID string,
	dbs []storage.DatabaseRecord,
	dbUsage []storage.ObjectUsageStatRecord,
	caps map[string]storage.ActivityCapture,
	now time.Time,
) (byDBID map[string]storage.DatabaseActivitySummary, byLowerName map[string]storage.DatabaseActivitySummary, warnings []string) {
	byDBID = make(map[string]storage.DatabaseActivitySummary, len(dbs))
	byLowerName = make(map[string]storage.DatabaseActivitySummary, len(dbs))

	capturedAt, serverStartedAt, notes, _ := parseUsageCaptureMeta(caps, dbUsage)
	sessByLower := make(map[string]int)
	sessCapByLower := make(map[string]string)
	if sessions, err := st.ListSessionSnapshots(ctx, serverID); err == nil {
		for _, s := range sessions {
			low := strings.ToLower(strings.TrimSpace(s.DatabaseName))
			if low == "" {
				continue
			}
			cnt := s.SessionCount
			if cnt <= 0 {
				cnt = 1
			}
			sessByLower[low] += cnt
			if sc := strings.TrimSpace(s.CapturedAt); sc != "" {
				sessCapByLower[low] = storage.MaxUsageTimestamp(sessCapByLower[low], sc)
			}
		}
	} else {
		warnings = append(warnings, "session snapshots unavailable for server "+serverID+": "+err.Error())
	}
	defaultSessCap := strings.TrimSpace(caps["sessions"].CapturedAt)
	inboundByID, inboundWarnings := countServerInboundDBRefs(ctx, st, serverID, dbs)
	warnings = append(warnings, inboundWarnings...)

	usageByLower := make(map[string]*storage.ObjectUsageStatRecord, len(dbUsage))
	for i := range dbUsage {
		low := strings.ToLower(strings.TrimSpace(dbUsage[i].DatabaseName))
		if low == "" {
			continue
		}
		prev, exists := usageByLower[low]
		if !exists || dbUsage[i].ReadOps+dbUsage[i].WriteOps >= prev.ReadOps+prev.WriteOps {
			usageByLower[low] = &dbUsage[i]
		}
	}

	for _, db := range dbs {
		low := strings.ToLower(strings.TrimSpace(db.Name))
		sessCap := sessCapByLower[low]
		if sessCap == "" {
			sessCap = defaultSessCap
		}
		summary := storage.ClassifyDatabaseActivity(now, usageByLower[low], storage.ActivityClassifyOptions{
			UsageCapturedAt:    capturedAt,
			UsageNotes:         notes,
			ServerStartedAt:    serverStartedAt,
			SessionsCapturedAt: sessCap,
			AutoClose:          storage.IsDatabaseAutoClose(db.MetadataJSON),
			ActiveSessions:     sessByLower[low],
			InboundRefs:        inboundByID[db.ID],
		})
		byDBID[db.ID] = summary
		if low != "" {
			byLowerName[low] = summary
		}
	}
	for low, rec := range usageByLower {
		if _, exists := byLowerName[low]; exists {
			continue
		}
		sessCap := sessCapByLower[low]
		if sessCap == "" {
			sessCap = defaultSessCap
		}
		byLowerName[low] = storage.ClassifyDatabaseActivity(now, rec, storage.ActivityClassifyOptions{
			UsageCapturedAt:    capturedAt,
			UsageNotes:         notes,
			ServerStartedAt:    serverStartedAt,
			SessionsCapturedAt: sessCap,
			ActiveSessions:     sessByLower[low],
		})
	}
	return byDBID, byLowerName, warnings
}

func loadAndBuildServerDatabaseActivity(
	ctx context.Context,
	st *storage.Store,
	serverID string,
	dbs []storage.DatabaseRecord,
	now time.Time,
) (map[string]storage.DatabaseActivitySummary, map[string]storage.DatabaseActivitySummary, []string, error) {
	caps, err := st.ListActivityCaptures(ctx, serverID)
	if err != nil {
		return nil, nil, nil, err
	}
	dbUsage, err := st.ListObjectUsageStats(ctx, serverID, "database")
	if err != nil {
		return nil, nil, nil, err
	}
	byDBID, byLowerName, warnings := buildServerDatabaseActivityFromLoaded(ctx, st, serverID, dbs, dbUsage, caps, now)
	return byDBID, byLowerName, warnings, nil
}

// ListServerDatabaseActivity returns restart-resilient last-use and inactivity verdicts keyed by database ID.
func (s *Service) ListServerDatabaseActivity(serverID string) (map[string]storage.DatabaseActivitySummary, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(serverID)
	if id == "" {
		return nil, errors.New("serverID is required")
	}
	ctx := s.baseContext()
	st := s.activeStore()
	dbs, err := st.ListDatabases(ctx, id)
	if err != nil {
		return nil, err
	}
	byDBID, _, _, err := loadAndBuildServerDatabaseActivity(ctx, st, id, dbs, s.currentTime())
	if err != nil {
		return nil, err
	}
	return byDBID, nil
}
