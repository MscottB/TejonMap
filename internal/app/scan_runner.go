package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	ScanLoadProfileUltraLow = "ultra_low"
	ScanLoadProfileStandard = "standard"

	ultraLowDBDelay    = 300 * time.Millisecond
	ultraLowQueryDelay = 40 * time.Millisecond
)

type scanStats struct {
	DatabasesTotal     int      `json:"databases_total"`
	DatabasesScanned   int      `json:"databases_scanned"`
	DatabasesUnchanged int      `json:"databases_unchanged"`
	DatabasesSkipped   int      `json:"databases_skipped"`
	ObjectsCount       int      `json:"objects_count"`
	RoutinesCount      int      `json:"routines_count"`
	FailedDatabases    []string `json:"failed_databases,omitempty"`
}

func extractFailedDatabasesFromStatsJSON(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var st scanStats
	if err := json.Unmarshal([]byte(trimmed), &st); err != nil || len(st.FailedDatabases) == 0 {
		return nil
	}
	out := make([]string, 0, len(st.FailedDatabases))
	seen := make(map[string]bool, len(st.FailedDatabases))
	for _, name := range st.FailedDatabases {
		clean := strings.TrimSpace(name)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isFinishedScanStatus(status string) bool {
	switch status {
	case "completed", "partial", "failed", "cancelled":
		return true
	}
	return false
}

func normalizeScanLoadProfile(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ScanLoadProfileStandard:
		return ScanLoadProfileStandard
	default:
		return ScanLoadProfileUltraLow
	}
}

func isSystemDatabaseName(engine storage.EngineKind, name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	switch engine {
	case storage.EngineMSSQL:
		switch low {
		case "master", "model", "msdb", "tempdb":
			return true
		}
	case storage.EnginePostgres:
		switch low {
		case "template0", "template1":
			return true
		}
	case storage.EngineMySQL, storage.EngineMariaDB:
		switch low {
		case "information_schema", "mysql", "performance_schema", "sys":
			return true
		}
	}
	return false
}

func extractMetadataString(rawJSON, key string) string {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func mergeMetadataJSON(existingJSON, freshJSON string, extra map[string]any) string {
	merged := make(map[string]any)
	if strings.TrimSpace(existingJSON) != "" {
		_ = json.Unmarshal([]byte(existingJSON), &merged)
	}
	if strings.TrimSpace(freshJSON) != "" {
		var fresh map[string]any
		if err := json.Unmarshal([]byte(freshJSON), &fresh); err == nil {
			for k, v := range fresh {
				merged[k] = v
			}
		}
	}
	for k, v := range extra {
		if s, ok := v.(string); ok && s == "" {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	if len(merged) == 0 {
		return ""
	}
	b, err := json.Marshal(merged)
	if err != nil {
		return freshJSON
	}
	return string(b)
}

func formatDBSampleList(names []string, maxShow int) string {
	if len(names) <= maxShow {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s +%d", strings.Join(names[:maxShow], ", "), len(names)-maxShow)
}

// StartScan enforces the Pre-Flight Audit gate and launches a cancellable low-impact background scan.
func (s *Service) StartScan(id string, ephemeralPassword string) (string, error) {
	return s.StartScanWithOptions(StartScanRequest{
		ServerID:          id,
		EphemeralPassword: ephemeralPassword,
	})
}

// StartScanWithOptions enforces the Pre-Flight Audit gate and launches a configurable low-impact,
// selective, or incremental background catalog scan.
func (s *Service) StartScanWithOptions(req StartScanRequest) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	if s.isRotationInProgress() {
		return "", errors.New("key rotation in progress")
	}
	id := strings.TrimSpace(req.ServerID)
	if id == "" {
		return "", errors.New("server_id is required")
	}
	req.ServerID = id
	req.LoadProfile = normalizeScanLoadProfile(req.LoadProfile)

	ctx := s.baseContext()
	targetStore := s.activeStore()
	srv, err := targetStore.GetServer(ctx, id)
	if err != nil {
		return "", err
	}
	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return "", errors.New(msg(s.currentLocale(), "scan.unsupported_engine", srv.Engine))
	}
	if err := s.enforceStrictTLSPolicy(ctx, "StartScan", srv.ID, srv.Name, srv.DefaultDB, srv.TLSMode, srv.TrustServerCert); err != nil {
		return "", err
	}

	report, err := s.TestAndAuditServer(id, req.EphemeralPassword)
	if err != nil {
		return "", err
	}
	srv, err = targetStore.GetServer(ctx, id)
	if err != nil {
		return "", err
	}

	loc := s.currentLocale()
	pol := s.currentPolicy()
	now := s.currentTime()
	if err := s.validateAmberScanGate(ctx, targetStore, &srv, report, pol, now, loc); err != nil {
		return "", err
	}

	pw, err := s.resolveServerPassword(srv, req.EphemeralPassword)
	if err != nil {
		return "", err
	}
	cfg := scanner.ServerConfigFromRecord(srv, pw, defaultAuditTimeout)
	cfg.ROOverrideAllowed = effectiveROOverrideActive(srv, pol, now)
	cfg.LowImpact = req.LoadProfile == ScanLoadProfileUltraLow
	if cfg.LowImpact {
		if existingForSizing, listErr := targetStore.ListDatabases(ctx, srv.ID); listErr == nil {
			needsMeasure := len(existingForSizing) == 0
			if !needsMeasure {
				userCount := 0
				for _, edb := range existingForSizing {
					if edb.State == storage.DatabaseStateNotVisibleInLastScan || isSystemDatabaseName(srv.Engine, edb.Name) {
						continue
					}
					userCount++
					if !storage.IsDatabaseSizeMeasured(edb.SizeMB, edb.MetadataJSON) {
						needsMeasure = true
						break
					}
				}
				if userCount == 0 {
					needsMeasure = true
				}
			}
			cfg.MeasureMissingDBSizes = needsMeasure
		}
	}

	scanRunID := uuid.NewString()
	scanCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	active := &activeScan{cancel: cancel, done: done}

	s.mu.Lock()
	if _, alreadyRunning := s.activeScans[id]; alreadyRunning {
		s.mu.Unlock()
		cancel()
		return "", errors.New(msg(loc, "scan.already_running", id))
	}
	s.activeScans[id] = active
	s.mu.Unlock()
	s.clearAccessCache()

	if err := targetStore.CreateScanRun(context.Background(), storage.ScanRun{
		ID:        scanRunID,
		ServerID:  id,
		StartedAt: now.Format(time.RFC3339Nano),
		Status:    "running",
	}); err != nil {
		s.clearActiveScan(id)
		close(done)
		cancel()
		return "", err
	}

	if err := s.recordAuditEvent(
		ctx,
		"scan_started",
		"info",
		srv.ID,
		srv.Name,
		srv.DefaultDB,
		fmt.Sprintf("Started catalog scan %s for %s", scanRunID, srv.Name),
		map[string]any{
			"scan_run_id":        scanRunID,
			"engine":             string(srv.Engine),
			"audit_status":       string(srv.LastAuditStatus),
			"ro_override_active": cfg.ROOverrideAllowed,
			"ro_override_mode":   srv.ROOverrideMode,
			"load_profile":       req.LoadProfile,
			"include_system_dbs": req.IncludeSystemDBs,
			"force_full_scan":    req.ForceFullScan,
			"target_db_count":    len(req.TargetDatabases),
		},
	); err != nil {
		log.Printf("scan[%s] server=%s: record scan_started failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
	}

	go s.runScan(scanCtx, cancel, done, active, targetStore, scanRunID, srv, cfg, eng, req)
	return scanRunID, nil
}

// PauseScan pauses a running scan between queries/databases without losing cataloged progress.
func (s *Service) PauseScan(id string) error {
	s.mu.Lock()
	active := s.activeScans[strings.TrimSpace(id)]
	s.mu.Unlock()
	if active == nil {
		return errors.New(msg(s.currentLocale(), "scan.not_running", id))
	}
	if active.pause() {
		evt := active.snapshotLastProgress()
		evt.ServerID = strings.TrimSpace(id)
		evt.Paused = true
		evt.Message = msg(s.currentLocale(), "scan.paused", evt.Current, evt.Total)
		active.setLastProgress(evt)
		s.emitEvent("scan:progress", evt)
	}
	return nil
}

// ResumeScan resumes a paused scan.
func (s *Service) ResumeScan(id string) error {
	s.mu.Lock()
	active := s.activeScans[strings.TrimSpace(id)]
	s.mu.Unlock()
	if active == nil {
		return errors.New(msg(s.currentLocale(), "scan.not_running", id))
	}
	if active.resume() {
		evt := active.snapshotLastProgress()
		evt.ServerID = strings.TrimSpace(id)
		evt.Paused = false
		if evt.Database != "" && evt.Total > 0 {
			evt.Message = msg(s.currentLocale(), "scan.phase_database", evt.Database, evt.Current, evt.Total)
		}
		active.setLastProgress(evt)
		s.emitEvent("scan:progress", evt)
	}
	return nil
}

func (s *Service) validateAmberScanGate(
	ctx context.Context,
	targetStore *storage.Store,
	srv *storage.ServerRecord,
	report scanner.AuditReport,
	pol policy.EnterprisePolicy,
	now time.Time,
	loc string,
) error {
	if srv.LastAuditStatus != storage.AuditAmber {
		return nil
	}
	if pol.BlockAmberOverride {
		_ = s.recordAuditEvent(
			ctx,
			"amber_override_denied_policy",
			"warning",
			srv.ID,
			srv.Name,
			srv.DefaultDB,
			fmt.Sprintf("Blocked AMBER scan for %s by enterprise policy", srv.Name),
			map[string]any{
				"operation":   "StartScan",
				"policy_flag": "block_amber_override",
			},
		)
		return errors.New(msg(loc, "amber.denied_policy"))
	}
	if !srv.ROOverrideAllowed {
		return errors.New(msg(loc, "scan.blocked_amber"))
	}
	if isROOverrideExpired(*srv, now) {
		prevMode := srv.ROOverrideMode
		prevExpires := srv.ROOverrideExpiresAt
		prevTicket := srv.ROOverrideTicket
		prevAccepted := srv.ROOverrideAcceptedAt
		clearServerROOverrideFields(srv)
		if err := targetStore.UpsertServer(ctx, *srv); err != nil {
			return err
		}
		_ = s.recordAuditEvent(
			ctx,
			"amber_override_expired",
			"warning",
			srv.ID,
			srv.Name,
			srv.DefaultDB,
			fmt.Sprintf("Expired or legacy AMBER override revoked for %s", srv.Name),
			map[string]any{
				"previous_mode":        prevMode,
				"previous_expires_at":  prevExpires,
				"previous_accepted_at": prevAccepted,
				"previous_ticket_id":   prevTicket,
				"legacy_unbounded":     !isValidAmberDurationMode(prevMode),
			},
		)
		return errors.New(msg(loc, "scan.amber_override_expired"))
	}
	if escalated, newFPs := detectAmberEscalation(srv.ROOverrideAuditCodes, report); escalated {
		prevMode := srv.ROOverrideMode
		prevTicket := srv.ROOverrideTicket
		prevAccepted := srv.ROOverrideAcceptedAt
		prevCodes := parseROOverrideAuditCodes(srv.ROOverrideAuditCodes)
		clearServerROOverrideFields(srv)
		if err := targetStore.UpsertServer(ctx, *srv); err != nil {
			return err
		}
		_ = s.recordAuditEvent(
			ctx,
			"amber_override_revoked_escalation",
			"critical",
			srv.ID,
			srv.Name,
			srv.DefaultDB,
			fmt.Sprintf("Revoked AMBER override due to privilege escalation on %s", srv.Name),
			map[string]any{
				"new_fingerprints":     newFPs,
				"approved_codes":       prevCodes,
				"previous_mode":        prevMode,
				"previous_ticket_id":   prevTicket,
				"previous_accepted_at": prevAccepted,
			},
		)
		return errors.New(msg(loc, "scan.amber_escalation_revoked", strings.Join(newFPs, ", ")))
	}
	return nil
}

// CancelScan aborts a running scan for the given server ID (or all active scans if empty).
func (s *Service) CancelScan(id string) error {
	s.mu.Lock()
	var cancels []context.CancelFunc
	if id == "" {
		for _, active := range s.activeScans {
			if active != nil && active.cancel != nil {
				cancels = append(cancels, active.cancel)
			}
		}
	} else if active := s.activeScans[id]; active != nil && active.cancel != nil {
		cancels = append(cancels, active.cancel)
	}
	s.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	return nil
}

func (s *Service) clearActiveScan(serverID string) {
	s.mu.Lock()
	delete(s.activeScans, serverID)
	s.mu.Unlock()
}

func (s *Service) runScan(
	scanCtx context.Context,
	cancel context.CancelFunc,
	done chan struct{},
	active *activeScan,
	targetStore *storage.Store,
	scanRunID string,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	eng scanner.EngineScanner,
	req StartScanRequest,
) {
	defer close(done)
	defer cancel()
	defer s.clearActiveScan(srv.ID)

	var (
		warnings           []string
		hasPartialWarning  bool
		stats              scanStats
		scannedAt          string
		finished           bool
		anyDBPartialFailed bool
		catalogMutated     bool
		isSelective        bool
		metaLoaded         bool
		discoveredDBKeys   = make(map[string]bool)
		priorFailedDBs     []string
		attemptedDBKeys    = make(map[string]bool)
		failedDBs          []string
		failedDBSeen       = make(map[string]bool)
	)

	markDBFailed := func(name string) {
		clean := strings.TrimSpace(name)
		if clean == "" {
			return
		}
		key := dbNameLookupKey(srv.Engine, clean)
		if failedDBSeen[key] {
			return
		}
		failedDBSeen[key] = true
		failedDBs = append(failedDBs, clean)
	}

	if runs, err := targetStore.ListScanRuns(scanCtx, srv.ID); err == nil {
		for _, r := range runs {
			if isFinishedScanStatus(r.Status) {
				priorFailedDBs = extractFailedDatabasesFromStatsJSON(r.StatsJSON)
				break
			}
		}
	}

	emitProgress := func(evt ScanProgressEvent) {
		evt.ScanRunID = scanRunID
		evt.ServerID = srv.ID
		evt.LoadProfile = req.LoadProfile
		evt.ObjectsSoFar = stats.ObjectsCount
		evt.RoutinesSoFar = stats.RoutinesCount
		evt.UnchangedCount = stats.DatabasesUnchanged
		evt.SkippedCount = stats.DatabasesSkipped
		active.setLastProgress(evt)
		s.emitEvent("scan:progress", evt)
	}

	recordWarning := func(dbName, msg string, countsPartial bool) {
		clean := scanner.SanitizeSecrets(msg)
		warnings = append(warnings, clean)
		if countsPartial {
			hasPartialWarning = true
		}
		s.emitEvent("scan:warning", ScanWarningEvent{
			ScanRunID: scanRunID,
			ServerID:  srv.ID,
			Database:  dbName,
			Warning:   clean,
		})
	}
	addWarning := func(dbName, msg string) {
		recordWarning(dbName, msg, true)
	}

	finishRun := func(status, errMsg string) {
		if finished {
			return
		}
		finished = true
		if isSelective {
			combined := make([]string, 0, len(priorFailedDBs)+len(failedDBs))
			seen := make(map[string]bool, len(priorFailedDBs)+len(failedDBs))
			for _, prev := range priorFailedDBs {
				key := dbNameLookupKey(srv.Engine, prev)
				if attemptedDBKeys[key] || seen[key] {
					continue
				}
				// G21.3: clear previously failed DBs that no longer exist on the server.
				if metaLoaded && len(discoveredDBKeys) > 0 && !discoveredDBKeys[key] {
					continue
				}
				seen[key] = true
				combined = append(combined, prev)
			}
			for _, cur := range failedDBs {
				key := dbNameLookupKey(srv.Engine, cur)
				if seen[key] {
					continue
				}
				seen[key] = true
				combined = append(combined, cur)
			}
			stats.FailedDatabases = combined
		} else if len(attemptedDBKeys) == 0 && len(failedDBs) == 0 && (status == "failed" || status == "cancelled") {
			stats.FailedDatabases = priorFailedDBs
		} else {
			stats.FailedDatabases = failedDBs
		}
		if status == "completed" || status == "partial" {
			ts := scannedAt
			if ts == "" {
				ts = s.currentTime().Format(time.RFC3339Nano)
			}
			if err := targetStore.UpdateServerLastScannedAt(context.Background(), srv.ID, ts); err != nil {
				log.Printf("scan[%s] server=%s: update last_scanned_at failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
			}
		}
		statsBytes, _ := json.Marshal(stats)
		warnBytes, _ := json.Marshal(warnings)
		cleanErr := scanner.SanitizeSecrets(errMsg)
		if status == "failed" && cleanErr != "" {
			log.Printf("scan[%s] server=%s failed: %s", scanRunID, srv.ID, cleanErr)
		}
		if err := targetStore.FinishScanRun(context.Background(), storage.ScanRun{
			ID:           scanRunID,
			ServerID:     srv.ID,
			FinishedAt:   s.currentTime().Format(time.RFC3339Nano),
			Status:       status,
			StatsJSON:    string(statsBytes),
			WarningsJSON: string(warnBytes),
			ErrorMessage: cleanErr,
		}); err != nil {
			log.Printf("scan[%s] server=%s: finish scan run persistence failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
		}
		s.recordScanOutcomeAuditEvent(scanRunID, srv, status, stats, len(warnings), cleanErr)
		s.consumeSingleScanAmberOverride(targetStore, scanRunID, srv, status)
		s.clearActiveScan(srv.ID)
		if status == "completed" || status == "partial" || catalogMutated {
			s.invalidateLogbookCache()
		}
		s.emitEvent("scan:done", ScanDoneEvent{
			ScanRunID:       scanRunID,
			ServerID:        srv.ID,
			Status:          status,
			Warnings:        warnings,
			ErrorMessage:    cleanErr,
			DBCount:         stats.DatabasesScanned,
			ObjectCount:     stats.ObjectsCount,
			RoutineCount:    stats.RoutinesCount,
			UnchangedCount:  stats.DatabasesUnchanged,
			SkippedCount:    stats.DatabasesSkipped,
			FailedDatabases: stats.FailedDatabases,
		})
	}

	loc := s.currentLocale()

	defer func() {
		if r := recover(); r != nil {
			finishRun("failed", msg(loc, "scan.unexpected_error", r))
		}
	}()

	if srv.LastAuditStatus == storage.AuditRed {
		var auditRep scanner.AuditReport
		emitted := false
		if srv.LastAuditJSON != "" && json.Unmarshal([]byte(srv.LastAuditJSON), &auditRep) == nil {
			for _, iss := range auditRep.Issues {
				if iss.Severity == string(storage.AuditRed) || iss.Severity == string(storage.AuditAmber) {
					addWarning("", msg(loc, "scan.partial_warning_issue", iss.Code, iss.Message))
					emitted = true
				}
			}
		}
		if !emitted {
			addWarning("", msg(loc, "scan.partial_warning_red"))
		}
	}

	emitProgress(ScanProgressEvent{
		Phase:   "server_meta",
		Percent: 5,
		Message: msg(loc, "scan.phase_server_meta"),
	})

	meta, err := eng.ScanServerMeta(scanCtx, cfg)
	if err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		finishRun("failed", err.Error())
		return
	}
	metaLoaded = true
	for _, info := range meta.Databases {
		if clean := strings.TrimSpace(info.Name); clean != "" {
			discoveredDBKeys[dbNameLookupKey(srv.Engine, clean)] = true
		}
	}

	for _, w := range meta.Warnings {
		lw := strings.ToLower(w)
		// Execution statistics, Agent job data, optional DB sizes, and expected MySQL own-account
		// fallback are informational notes: they do not make the catalog scan partial.
		countsPartial := !(meta.JobStepsFailed && strings.Contains(lw, "msdb sql agent job steps skipped")) &&
			!strings.Contains(lw, "routine execution stats skipped") && !strings.Contains(lw, "msdb sql agent job history skipped") &&
			!strings.Contains(lw, "mysql database sizes skipped:") &&
			!strings.Contains(lw, "postgres database sizes skipped:") &&
			!(meta.PrincipalsFallbackOnly && strings.Contains(lw, "account lacks select on mysql.user"))
		recordWarning("", localizeScannerWarning(loc, w), countsPartial)
	}

	existingDBs, err := targetStore.ListDatabases(scanCtx, srv.ID)
	if err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		finishRun("failed", err.Error())
		return
	}
	existingByExact := make(map[string]storage.DatabaseRecord, len(existingDBs))
	existingByLower := make(map[string][]storage.DatabaseRecord, len(existingDBs))
	existingMetaByDBID := make(map[string]string, len(existingDBs))
	for _, db := range existingDBs {
		trimmed := strings.TrimSpace(db.Name)
		existingByExact[trimmed] = db
		low := strings.ToLower(trimmed)
		existingByLower[low] = append(existingByLower[low], db)
		existingMetaByDBID[db.ID] = db.MetadataJSON
	}

	// D21: detect case-colliding database names returned by the server (e.g. App & app on MySQL Linux or MSSQL CS).
	discoveredByLower := make(map[string]int, len(meta.Databases))
	for _, info := range meta.Databases {
		discoveredByLower[strings.ToLower(strings.TrimSpace(info.Name))]++
	}
	claimedExistingIDs := make(map[string]bool, len(existingDBs))
	claimedStableIDs := make(map[string]bool, len(meta.Databases))

	targetSetExact := make(map[string]bool, len(req.TargetDatabases))
	targetSetLower := make(map[string]bool, len(req.TargetDatabases))
	for _, rawName := range req.TargetDatabases {
		if trimmed := strings.TrimSpace(rawName); trimmed != "" {
			targetSetExact[trimmed] = true
			targetSetLower[strings.ToLower(trimmed)] = true
		}
	}
	isSelective = len(targetSetExact) > 0

	scannedAt = s.currentTime().Format(time.RFC3339Nano)
	dbRecords := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	accessibleDBs := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	skippedSystemNames := make([]string, 0, 4)

	for _, info := range meta.Databases {
		trimmedName := strings.TrimSpace(info.Name)
		lowerName := strings.ToLower(trimmedName)
		collidesInScan := discoveredByLower[lowerName] > 1

		var prevRec storage.DatabaseRecord
		hasPrev := false
		if exactRec, ok := existingByExact[trimmedName]; ok && !claimedExistingIDs[exactRec.ID] {
			prevRec = exactRec
			hasPrev = true
		} else if srv.Engine != storage.EnginePostgres && !collidesInScan {
			if cands := existingByLower[lowerName]; len(cands) == 1 && !claimedExistingIDs[cands[0].ID] {
				prevRec = cands[0]
				hasPrev = true
			}
		}
		if hasPrev {
			claimedExistingIDs[prevRec.ID] = true
		}

		inTarget := !isSelective || targetSetExact[trimmedName] || (srv.Engine != storage.EnginePostgres && !collidesInScan && targetSetLower[lowerName])
		if !req.IncludeSystemDBs && isSystemDatabaseName(srv.Engine, info.Name) && !(isSelective && inTarget) {
			if !isSelective {
				skippedSystemNames = append(skippedSystemNames, info.Name)
			}
			if hasPrev {
				// Preserve previously cataloged system DB without scanning or marking it missing.
				dbRecords = append(dbRecords, prevRec)
			}
			continue
		}

		dbID := prevRec.ID
		if dbID == "" {
			if collidesInScan && srv.Engine != storage.EnginePostgres {
				legacyID := stableDBID(srv.Engine, srv.ID, info.Name)
				if trimmedName == lowerName && !claimedStableIDs[legacyID] {
					dbID = legacyID
				} else {
					dbID = stableDBIDCaseSensitive(srv.ID, trimmedName)
				}
			} else {
				dbID = stableDBID(srv.Engine, srv.ID, info.Name)
			}
		}
		claimedStableIDs[dbID] = true
		mergedMeta := info.MetadataJSON
		if hasPrev {
			prevFP := extractMetadataString(prevRec.MetadataJSON, "schema_fingerprint")
			if prevFP != "" {
				mergedMeta = mergeMetadataJSON("", info.MetadataJSON, map[string]any{
					"schema_fingerprint": prevFP,
				})
			}
		}
		sizeMB := info.SizeMB
		if info.SizeUnknown {
			if hasPrev && storage.IsDatabaseSizeMeasured(prevRec.SizeMB, prevRec.MetadataJSON) {
				if prevRec.SizeMB > 0 {
					sizeMB = prevRec.SizeMB
				}
				if prevStorage, ok := storage.ExtractDatabaseStorage(prevRec.MetadataJSON); ok {
					mergedMeta = storage.WithDatabaseStorage(mergedMeta, prevStorage)
				}
				mergedMeta = storage.WithDatabaseSizeMeasured(mergedMeta, true)
			} else {
				sizeMB = 0
				mergedMeta = storage.WithDatabaseSizeMeasured(mergedMeta, false)
			}
		} else {
			if hasPrev {
				if prevStorage, hasPrevSt := storage.ExtractDatabaseStorage(prevRec.MetadataJSON); hasPrevSt {
					nextStorage, hasNextSt := storage.ExtractDatabaseStorage(info.MetadataJSON)
					if !hasNextSt {
						// Preserve prior DB breakdown when server-level meta lacks one (PostgreSQL, MySQL).
						mergedMeta = storage.WithDatabaseStorage(mergedMeta, prevStorage)
					} else if (prevStorage.IndexMB > 0 || prevStorage.DataFreeMB > 0) &&
						nextStorage.IndexMB == 0 && nextStorage.DataFreeMB == 0 &&
						storage.RoundStorageMB(prevRec.SizeMB) == storage.RoundStorageMB(sizeMB) {
						// Preserve richer per-DB breakdown when server-level file scan only has data+log at the same total size.
						mergedMeta = storage.WithDatabaseStorage(mergedMeta, prevStorage)
					}
				}
			}
			mergedMeta = storage.WithDatabaseSizeMeasured(mergedMeta, true)
		}
		rec := storage.DatabaseRecord{
			ID:           dbID,
			ServerID:     srv.ID,
			Name:         info.Name,
			State:        info.State,
			Accessible:   info.Accessible,
			Owner:        info.Owner,
			Collation:    info.Collation,
			SizeMB:       sizeMB,
			MetadataJSON: mergedMeta,
			LastSeenAt:   scannedAt,
		}
		dbRecords = append(dbRecords, rec)
		if rec.Accessible && inTarget {
			accessibleDBs = append(accessibleDBs, rec)
		}
	}

	sessions := make([]storage.SessionSnapshotRecord, len(meta.Sessions))
	copy(sessions, meta.Sessions)
	for i := range sessions {
		sessions[i].ScanRunID = scanRunID
		sessions[i].ServerID = srv.ID
	}

	if err := targetStore.ReplaceServerMeta(scanCtx, srv.ID, storage.ServerMetaSnapshot{
		Databases:             dbRecords,
		Principals:            meta.Principals,
		Memberships:           meta.Memberships,
		Permissions:           meta.Permissions,
		ExternalLinks:         meta.ExternalLinks,
		Sessions:              sessions,
		Activity:              meta.Activity,
		ActivityKinds:         meta.ActivityKinds,
		ActivityPerDB:         meta.ActivityPerDB,
		ActivityNotes:         meta.ActivityNotes,
		UsageStats:            meta.UsageStats,
		ScannedAt:              scannedAt,
		PrincipalsFailed:       meta.PrincipalsFailed,
		PrincipalsFallbackOnly: meta.PrincipalsFallbackOnly,
		MembershipsFailed:      meta.MembershipsFailed,
		PermissionsFailed:      meta.PermissionsFailed,
		LinksFailed:            meta.LinksFailed,
		JobStepsFailed:         meta.JobStepsFailed,
		SessionsFailed:         meta.SessionsFailed,
		PruneMissingDatabases:  !isSelective,
	}); err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		finishRun("failed", err.Error())
		return
	}
	catalogMutated = true

	if !isSelective && len(existingDBs) > 0 {
		seenIDs := make(map[string]bool, len(dbRecords))
		for _, rec := range dbRecords {
			seenIDs[rec.ID] = true
		}
		missingCount := 0
		for _, prev := range existingDBs {
			if !seenIDs[prev.ID] {
				missingCount++
			}
		}
		if len(meta.Databases) == 0 {
			recordWarning("", msg(loc, "scan.empty_db_list_preserved", len(existingDBs)), true)
		} else if missingCount > 0 {
			recordWarning("", msg(loc, "scan.missing_dbs_marked", missingCount), false)
		}
	}

	stats.DatabasesTotal = len(accessibleDBs)
	total := len(accessibleDBs)

	if total == 0 && len(skippedSystemNames) > 0 {
		recordWarning("", msg(loc, "scan.only_system_dbs_skipped", len(skippedSystemNames), strings.Join(skippedSystemNames, ", ")), false)
	}

	dbDelay := time.Duration(0)
	interQueryDelay := time.Duration(0)
	if s.scanThrottleDelay != defaultScanThrottleDelay {
		if total > 30 && s.scanThrottleDelay > 0 {
			dbDelay = s.scanThrottleDelay
		}
	} else if req.LoadProfile == ScanLoadProfileUltraLow {
		if total > 1 {
			dbDelay = ultraLowDBDelay
		}
		interQueryDelay = ultraLowQueryDelay
	} else if total > 30 && s.scanThrottleDelay > 0 {
		dbDelay = s.scanThrottleDelay
	}

	singleSessionScanner, hasSingleSession := eng.(scanner.SingleSessionDatabaseScanner)

	var (
		missingViewDefDBs  []string
		missingConnectDBs  []string
		amberBlockedDBs    []string
		amberBlockedIssues []scanner.AuditIssue
		amberBlockedSeen   = make(map[string]bool)
		auditedDBKeys      = make(map[string]bool)
		observedAnyDBAmber bool
	)
	recordDBAmberIssues := func(dbName string, issues []scanner.AuditIssue) {
		for _, iss := range issues {
			if !strings.EqualFold(strings.TrimSpace(iss.Severity), string(storage.AuditAmber)) {
				continue
			}
			key := strings.TrimSpace(iss.Code) + "|" + strings.TrimSpace(dbName) + "|" + strings.TrimSpace(iss.Message)
			if amberBlockedSeen[key] {
				continue
			}
			amberBlockedSeen[key] = true
			iss.Scope = auditIssueScopeDBScan
			iss.Database = dbName
			amberBlockedIssues = append(amberBlockedIssues, iss)
		}
	}
	reconcileAmber := func(clearLegacy bool) {
		if len(auditedDBKeys) > 0 || len(amberBlockedIssues) > 0 || clearLegacy {
			s.reconcilePerDBAmberFindings(targetStore, srv.Engine, srv.ID, auditedDBKeys, amberBlockedIssues, clearLegacy)
		}
	}

	for i, db := range accessibleDBs {
		if err := active.waitIfPaused(scanCtx); err != nil {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		if i > 0 && dbDelay > 0 {
			select {
			case <-time.After(dbDelay):
			case <-scanCtx.Done():
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
			if err := active.waitIfPaused(scanCtx); err != nil {
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
		}

		pct := 10 + ((i+1)*85)/maxInt(total, 1)
		attemptedDBKeys[dbNameLookupKey(srv.Engine, db.Name)] = true
		emitProgress(ScanProgressEvent{
			Phase:    "database",
			Database: db.Name,
			Current:  i + 1,
			Total:    total,
			Percent:  pct,
			Message:  msg(loc, "scan.phase_database", db.Name, i+1, total),
		})

		curSrv := srv
		if latestSrv, gErr := targetStore.GetServer(scanCtx, srv.ID); gErr == nil {
			curSrv = latestSrv
		}
		allowAmber := effectiveROOverrideActive(curSrv, s.currentPolicy(), s.currentTime())
		approvedCodesRaw := curSrv.ROOverrideAuditCodes
		if cfg.ROOverrideAllowed && !allowAmber {
			reconcileAmber(false)
			addWarning("", msg(loc, "scan.amber_override_revoked_during_scan"))
			finishRun("cancelled", msg(loc, "scan.amber_override_revoked_during_scan"))
			return
		}
		prevFP := extractMetadataString(existingMetaByDBID[db.ID], "schema_fingerprint")

		var (
			dbAudit scanner.AuditReport
			snap    scanner.DatabaseSnapshot
			scanErr error
		)

		if hasSingleSession {
			dbAudit, snap, scanErr = singleSessionScanner.AuditAndScanDatabase(scanCtx, cfg, db.Name, scanner.ScanDatabaseOptions{
				AllowAmber: allowAmber,
				IsAmberAllowed: func(rep scanner.AuditReport) bool {
					esc, _ := detectPerDBAmberEscalation(approvedCodesRaw, rep)
					return !esc
				},
				SkipIfUnchanged:      !req.ForceFullScan,
				PreviousFingerprint:  prevFP,
				InterQueryDelay:      interQueryDelay,
				WaitIfPaused:         active.waitIfPaused,
				WaitIfPausedWithHook: active.waitIfPausedWithHook,
			})
			if scanErr != nil {
				if errors.Is(scanCtx.Err(), context.Canceled) {
					finishRun("cancelled", msg(loc, "scan.cancelled"))
					return
				}
				stats.DatabasesSkipped++
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_scan_error", db.Name, scanErr))
				continue
			}
		} else {
			dbAudit, err = eng.AuditDatabase(scanCtx, cfg, db.Name)
			if err != nil {
				if errors.Is(scanCtx.Err(), context.Canceled) {
					finishRun("cancelled", msg(loc, "scan.cancelled"))
					return
				}
				stats.DatabasesSkipped++
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_audit_error", db.Name, err))
				continue
			}
		}

		hasMissingConnect := false
		for _, iss := range dbAudit.Issues {
			if iss.Code == "MISSING_DB_CONNECT" {
				hasMissingConnect = true
				break
			}
		}
		if hasMissingConnect {
			stats.DatabasesSkipped++
			missingConnectDBs = append(missingConnectDBs, db.Name)
			continue
		}
		auditedDBKeys[dbNameLookupKey(srv.Engine, db.Name)] = true
		if dbAudit.Status == storage.AuditAmber {
			observedAnyDBAmber = true
			if allowAmber {
				if escalated, newFPs := detectPerDBAmberEscalation(approvedCodesRaw, dbAudit); escalated {
					prevMode := curSrv.ROOverrideMode
					prevTicket := curSrv.ROOverrideTicket
					prevAccepted := curSrv.ROOverrideAcceptedAt
					prevCodes := parseROOverrideAuditCodes(approvedCodesRaw)
					clearServerROOverrideFields(&curSrv)
					if uErr := targetStore.UpsertServer(context.Background(), curSrv); uErr != nil {
						log.Printf("scan[%s] server=%s: revoke escalated override failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(uErr.Error()))
					}
					_ = s.recordAuditEvent(
						context.Background(),
						"amber_override_revoked_escalation",
						"critical",
						curSrv.ID,
						curSrv.Name,
						db.Name,
						fmt.Sprintf("Revoked AMBER override due to per-DB privilege escalation on %s (%s)", curSrv.Name, db.Name),
						map[string]any{
							"database":             db.Name,
							"new_fingerprints":     newFPs,
							"approved_codes":       prevCodes,
							"previous_mode":        prevMode,
							"previous_ticket_id":   prevTicket,
							"previous_accepted_at": prevAccepted,
						},
					)
					stats.DatabasesSkipped++
					markDBFailed(db.Name)
					recordDBAmberIssues(db.Name, dbAudit.Issues)
					addWarning(db.Name, msg(loc, "scan.amber_escalation_revoked", strings.Join(newFPs, ", ")))
					continue
				}
				if !approvedCoversAllDatabases(approvedCodesRaw) {
					recordDBAmberIssues(db.Name, dbAudit.Issues)
				}
			} else {
				stats.DatabasesSkipped++
				markDBFailed(db.Name)
				amberBlockedDBs = append(amberBlockedDBs, db.Name)
				recordDBAmberIssues(db.Name, dbAudit.Issues)
				continue
			}
		}
		if dbAudit.Status == storage.AuditRed {
			emittedOther := false
			sawMissingViewDef := false
			for _, iss := range dbAudit.Issues {
				if iss.Code == "MISSING_VIEW_DEFINITION" {
					sawMissingViewDef = true
					continue
				}
				if iss.Severity == string(storage.AuditRed) || iss.Severity == string(storage.AuditAmber) {
					addWarning(db.Name, msg(loc, "scan.partial_warning_issue", iss.Code, iss.Message))
					emittedOther = true
				}
			}
			if sawMissingViewDef {
				missingViewDefDBs = append(missingViewDefDBs, db.Name)
			} else if !emittedOther {
				addWarning(db.Name, msg(loc, "scan.db_partial_red", db.Name))
			}
		}

		if snap.ActivityCaptured { // run counters change even when the schema did not
			if err := targetStore.ReplaceDatabaseActivity(scanCtx, srv.ID, db.Name, "routine", snap.Activity); err != nil {
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
			}
		}
		if snap.UsageCaptured && len(snap.UsageStats) > 0 {
			if err := targetStore.UpsertDatabaseUsageStats(scanCtx, srv.ID, db.Name, snap.UsageStats); err != nil {
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
			}
		}

		if hasSingleSession && snap.Unchanged {
			for _, w := range snap.Warnings {
				isFallbackNote := snap.SecurityFallbackOnly && strings.Contains(strings.ToLower(w), "account lacks select on mysql.tables_priv")
				recordWarning(db.Name, localizeScannerWarning(loc, w), !isFallbackNote)
			}
			// D16: always refresh DB users, roles, and permissions even when schema structure is unchanged.
			if err := targetStore.ReplaceDatabaseSecurity(
				scanCtx,
				srv.ID,
				db.ID,
				snap.Principals,
				snap.Memberships,
				snap.Permissions,
				snap.SecurityFailed,
				snap.SecurityFallbackOnly,
			); err != nil {
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
			} else {
				catalogMutated = true
			}
			if snap.DatabaseStorage != nil || len(snap.ObjectStorageUpdates) > 0 || (snap.DatabaseSizeMB > 0 && (db.SizeMB <= 0 || srv.Engine != storage.EnginePostgres)) {
				objUpdates := make([]storage.ObjectStorageEntry, 0, len(snap.ObjectStorageUpdates))
				for _, u := range snap.ObjectStorageUpdates {
					objUpdates = append(objUpdates, storage.ObjectStorageEntry{
						SchemaName: u.SchemaName,
						ObjectName: u.ObjectName,
						Storage:    u.Storage,
					})
				}
				updateSizeMB := 0.0
				if snap.DatabaseSizeMB > 0 && (db.SizeMB <= 0 || srv.Engine != storage.EnginePostgres) {
					updateSizeMB = snap.DatabaseSizeMB
				}
				if err := targetStore.UpdateDatabaseStorageSizing(scanCtx, db.ID, srv.Engine, updateSizeMB, snap.DatabaseStorage, objUpdates); err != nil {
					markDBFailed(db.Name)
					addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
				}
			}
			if snap.SecurityFailed {
				anyDBPartialFailed = true
				markDBFailed(db.Name)
			}
			stats.DatabasesUnchanged++
			continue
		}

		if !hasSingleSession {
			snap, err = eng.ScanDatabase(scanCtx, cfg, db.Name)
			if err != nil {
				if errors.Is(scanCtx.Err(), context.Canceled) {
					finishRun("cancelled", msg(loc, "scan.cancelled"))
					return
				}
				stats.DatabasesSkipped++
				markDBFailed(db.Name)
				addWarning(db.Name, msg(loc, "scan.db_scan_error", db.Name, err))
				continue
			}
		}

		for _, w := range snap.Warnings {
			isFallbackNote := snap.SecurityFallbackOnly && strings.Contains(strings.ToLower(w), "account lacks select on mysql.tables_priv")
			recordWarning(db.Name, localizeScannerWarning(loc, w), !isFallbackNote)
		}

		nextDBMeta := ""
		saveFP := snap.SchemaFingerprint != "" &&
			!snap.RoutinesFailed &&
			!snap.SecurityFailed &&
			!snap.ConstraintsFailed &&
			!snap.LinksFailed &&
			dbAudit.Status != storage.AuditRed
		if saveFP {
			nextDBMeta = mergeMetadataJSON(db.MetadataJSON, "", map[string]any{
				"schema_fingerprint": snap.SchemaFingerprint,
			})
		}
		if snap.DatabaseStorage != nil {
			baseMeta := nextDBMeta
			if baseMeta == "" {
				baseMeta = db.MetadataJSON
			}
			nextDBMeta = storage.WithDatabaseStorage(baseMeta, *snap.DatabaseStorage)
			nextDBMeta = storage.WithDatabaseSizeMeasured(nextDBMeta, true)
		} else if snap.DatabaseSizeMB > 0 {
			baseMeta := nextDBMeta
			if baseMeta == "" {
				baseMeta = db.MetadataJSON
			}
			nextDBMeta = storage.WithDatabaseSizeMeasured(baseMeta, true)
		}
		dbSizeMB := 0.0
		if snap.DatabaseSizeMB > 0 && (db.SizeMB <= 0 || srv.Engine != storage.EnginePostgres) {
			dbSizeMB = snap.DatabaseSizeMB
		}

		hasObjStorage := false
		for i := range snap.Objects {
			if _, ok := storage.ExtractObjectStorage(snap.Objects[i].MetadataJSON); ok {
				hasObjStorage = true
				break
			}
		}
		if err := targetStore.ReplaceDatabaseSnapshot(scanCtx, db.ID, storage.DatabaseSnapshot{
			ServerID:              srv.ID,
			Objects:               snap.Objects,
			Columns:               snap.Columns,
			ForeignKeys:           snap.ForeignKeys,
			Routines:              snap.Routines,
			Principals:            snap.Principals,
			Memberships:           snap.Memberships,
			Permissions:           snap.Permissions,
			ExternalLinks:         snap.ExternalLinks,
			CodeReferences:        snap.CodeReferences,
			PreserveObjectStorage: !hasObjStorage,
			ConstraintsFailed:     snap.ConstraintsFailed,
			RoutinesFailed:        snap.RoutinesFailed,
			SecurityFailed:        snap.SecurityFailed,
			SecurityFallbackOnly:  snap.SecurityFallbackOnly,
			LinksFailed:           snap.LinksFailed,
			DatabaseMetadataJSON:  nextDBMeta,
			DatabaseSizeMB:        dbSizeMB,
		}); err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
			stats.DatabasesSkipped++
			markDBFailed(db.Name)
			addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
			continue
		}
		catalogMutated = true

		if snap.RoutinesFailed || snap.SecurityFailed || snap.LinksFailed || snap.ConstraintsFailed {
			anyDBPartialFailed = true
			markDBFailed(db.Name)
		}
		stats.DatabasesScanned++
		stats.ObjectsCount += len(snap.Objects)
		stats.RoutinesCount += len(snap.Routines)
	}

	if len(missingViewDefDBs) >= 3 {
		addWarning("", msg(loc, "scan.grouped_missing_view_def", len(missingViewDefDBs), formatDBSampleList(missingViewDefDBs, 5)))
	} else {
		for _, dbName := range missingViewDefDBs {
			addWarning(dbName, msg(loc, "scan.partial_warning_issue", "MISSING_VIEW_DEFINITION", "Missing VIEW DEFINITION permission in "+dbName))
		}
	}
	if len(missingConnectDBs) >= 3 {
		addWarning("", msg(loc, "scan.grouped_missing_connect", len(missingConnectDBs), formatDBSampleList(missingConnectDBs, 5)))
	} else {
		for _, dbName := range missingConnectDBs {
			addWarning(dbName, msg(loc, "scan.db_missing_connect", dbName))
		}
	}
	if len(amberBlockedDBs) >= 3 {
		addWarning("", msg(loc, "scan.grouped_amber_blocked", len(amberBlockedDBs), formatDBSampleList(amberBlockedDBs, 5)))
	} else {
		for _, dbName := range amberBlockedDBs {
			addWarning(dbName, msg(loc, "scan.db_amber_blocked", dbName))
		}
	}

	if scanCtx.Err() != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
		} else {
			finishRun("failed", scanCtx.Err().Error())
		}
		return
	}

	reconcileAmber(!observedAnyDBAmber && len(req.TargetDatabases) == 0 && stats.DatabasesSkipped == 0)

	if total > 0 && stats.DatabasesScanned == 0 && stats.DatabasesUnchanged == 0 {
		finishRun("failed", msg(loc, "scan.no_db_scanned"))
		return
	}

	finalStatus := "completed"
	doneMessage := msg(loc, "scan.completed")
	if stats.DatabasesSkipped > 0 ||
		hasPartialWarning ||
		meta.PrincipalsFailed ||
		meta.MembershipsFailed ||
		meta.PermissionsFailed ||
		meta.LinksFailed ||
		meta.SessionsFailed ||
		anyDBPartialFailed {
		finalStatus = "partial"
		doneMessage = msg(loc, "scan.completed_partial")
	}

	emitProgress(ScanProgressEvent{
		Phase:   "done",
		Current: total,
		Total:   total,
		Percent: 100,
		Message: doneMessage,
	})
	finishRun(finalStatus, "")
}

func dbNameLookupKey(engine storage.EngineKind, dbName string) string {
	trimmed := strings.TrimSpace(dbName)
	if engine == storage.EnginePostgres {
		return trimmed
	}
	return strings.ToLower(trimmed)
}

func stableDBID(engine storage.EngineKind, serverID, dbName string) string {
	sum := sha256.Sum256([]byte(serverID + "|" + dbNameLookupKey(engine, dbName)))
	return "db-" + hex.EncodeToString(sum[:8])
}

func stableDBIDCaseSensitive(serverID, dbName string) string {
	sum := sha256.Sum256([]byte(serverID + "|cs|" + strings.TrimSpace(dbName)))
	return "db-" + hex.EncodeToString(sum[:8])
}

func (s *Service) recordScanOutcomeAuditEvent(
	scanRunID string,
	srv storage.ServerRecord,
	status string,
	stats scanStats,
	warningCount int,
	cleanErr string,
) {
	eventType := "scan_" + status
	severity := "warning"
	switch status {
	case "completed":
		severity = "info"
	case "partial":
		severity = "warning"
	case "failed":
		severity = "warning"
	case "cancelled":
		severity = "info"
	}
	details := map[string]any{
		"scan_run_id":       scanRunID,
		"status":            status,
		"databases_total":   stats.DatabasesTotal,
		"databases_scanned": stats.DatabasesScanned,
		"databases_skipped": stats.DatabasesSkipped,
		"objects_count":     stats.ObjectsCount,
		"routines_count":    stats.RoutinesCount,
		"warning_count":     warningCount,
	}
	if cleanErr != "" {
		details["error_message"] = cleanErr
	}
	summary := fmt.Sprintf("Catalog scan %s %s for %s", scanRunID, status, srv.Name)
	if err := s.recordAuditEvent(context.Background(), eventType, severity, srv.ID, srv.Name, srv.DefaultDB, summary, details); err != nil {
		log.Printf("scan[%s] server=%s: record %s failed: %s", scanRunID, srv.ID, eventType, scanner.SanitizeSecrets(err.Error()))
	}
}

func (s *Service) consumeSingleScanOverridesOnLockTimeout(serverIDs []string) {
	st := s.activeStore()
	if st == nil {
		return
	}
	for _, serverID := range serverIDs {
		s.consumeSingleScanAmberOverride(st, "", storage.ServerRecord{ID: serverID}, "cancelled")
	}
}

func (s *Service) consumeSingleScanAmberOverride(targetStore *storage.Store, scanRunID string, srv storage.ServerRecord, status string) {
	ctx := context.Background()
	latestSrv, err := targetStore.GetServer(ctx, srv.ID)
	if err != nil {
		return
	}
	if !latestSrv.ROOverrideAllowed || latestSrv.ROOverrideMode != AmberDurationSingleScan {
		return
	}
	prevTicket := latestSrv.ROOverrideTicket
	prevAccepted := latestSrv.ROOverrideAcceptedAt
	prevExpires := latestSrv.ROOverrideExpiresAt
	clearServerROOverrideFields(&latestSrv)
	if err := targetStore.UpsertServer(ctx, latestSrv); err != nil {
		log.Printf("scan[%s] server=%s: consume single_scan override upsert failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
		return
	}
	details := map[string]any{
		"scan_status":          status,
		"previous_ticket_id":   prevTicket,
		"previous_accepted_at": prevAccepted,
		"previous_expires_at":  prevExpires,
	}
	if scanRunID != "" {
		details["scan_run_id"] = scanRunID
	} else {
		details["reason"] = "vault_lock_timeout"
	}
	summary := fmt.Sprintf("Consumed single_scan AMBER override after %s scan %s for %s", status, scanRunID, latestSrv.Name)
	if scanRunID == "" {
		summary = fmt.Sprintf("Consumed single_scan AMBER override during vault lock timeout for %s", latestSrv.Name)
	}
	if err := s.recordAuditEvent(
		ctx,
		"amber_override_consumed_single_scan",
		"info",
		latestSrv.ID,
		latestSrv.Name,
		latestSrv.DefaultDB,
		summary,
		details,
	); err != nil {
		log.Printf("scan[%s] server=%s: record amber_override_consumed_single_scan failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
	}
}

func (s *Service) reconcilePerDBAmberFindings(
	targetStore *storage.Store,
	engine storage.EngineKind,
	serverID string,
	auditedDBKeys map[string]bool,
	newDBIssues []scanner.AuditIssue,
	clearLegacy bool,
) {
	ctx := context.Background()
	latestSrv, err := targetStore.GetServer(ctx, serverID)
	if err != nil {
		return
	}
	var rep scanner.AuditReport
	if strings.TrimSpace(latestSrv.LastAuditJSON) != "" {
		_ = json.Unmarshal([]byte(latestSrv.LastAuditJSON), &rep)
	}
	kept := make([]scanner.AuditIssue, 0, len(rep.Issues))
	removedAny := false
	for _, iss := range rep.Issues {
		if iss.Scope != auditIssueScopeDBScan {
			kept = append(kept, iss)
			continue
		}
		if strings.TrimSpace(iss.Database) != "" {
			if auditedDBKeys[dbNameLookupKey(engine, iss.Database)] {
				removedAny = true
				continue
			}
			kept = append(kept, iss)
			continue
		}
		if clearLegacy {
			removedAny = true
			continue
		}
		kept = append(kept, iss)
	}
	if !removedAny && len(newDBIssues) == 0 {
		return
	}
	rep.Issues = mergeAuditIssues(kept, newDBIssues)
	rep.Status = computeAuditStatusFromIssues(rep.Issues)
	if strings.TrimSpace(rep.AuditedAt) == "" {
		rep.AuditedAt = s.currentTime().UTC().Format(time.RFC3339)
	}
	rep = sanitizeAuditReport(rep)
	raw, err := json.Marshal(rep)
	if err != nil {
		return
	}
	latestSrv.LastAuditStatus = rep.Status
	latestSrv.LastAuditJSON = string(raw)
	if rep.Status != storage.AuditAmber && hasAnyROOverrideState(latestSrv) {
		clearServerROOverrideFields(&latestSrv)
	}
	if err := targetStore.UpsertServer(ctx, latestSrv); err != nil {
		log.Printf("scan server=%s: reconcile per-DB AMBER findings failed: %s", serverID, scanner.SanitizeSecrets(err.Error()))
	}
}

func (s *Service) mergePerDBAmberFindings(targetStore *storage.Store, serverID string, dbIssues []scanner.AuditIssue) {
	ctx := context.Background()
	latestSrv, err := targetStore.GetServer(ctx, serverID)
	if err != nil {
		return
	}
	var rep scanner.AuditReport
	if strings.TrimSpace(latestSrv.LastAuditJSON) != "" {
		_ = json.Unmarshal([]byte(latestSrv.LastAuditJSON), &rep)
	}
	kept := make([]scanner.AuditIssue, 0, len(rep.Issues))
	for _, iss := range rep.Issues {
		if iss.Scope != auditIssueScopeDBScan {
			kept = append(kept, iss)
		}
	}
	rep.Issues = mergeAuditIssues(kept, dbIssues)
	rep.Status = computeAuditStatusFromIssues(rep.Issues)
	if strings.TrimSpace(rep.AuditedAt) == "" {
		rep.AuditedAt = s.currentTime().UTC().Format(time.RFC3339)
	}
	rep = sanitizeAuditReport(rep)
	raw, err := json.Marshal(rep)
	if err != nil {
		return
	}
	latestSrv.LastAuditStatus = rep.Status
	latestSrv.LastAuditJSON = string(raw)
	if err := targetStore.UpsertServer(ctx, latestSrv); err != nil {
		log.Printf("scan server=%s: persist per-DB AMBER findings failed: %s", serverID, scanner.SanitizeSecrets(err.Error()))
	}
}

func (s *Service) clearStalePerDBAmberFindings(targetStore *storage.Store, serverID string) {
	ctx := context.Background()
	latestSrv, err := targetStore.GetServer(ctx, serverID)
	if err != nil || strings.TrimSpace(latestSrv.LastAuditJSON) == "" {
		return
	}
	var rep scanner.AuditReport
	if err := json.Unmarshal([]byte(latestSrv.LastAuditJSON), &rep); err != nil {
		return
	}
	kept := make([]scanner.AuditIssue, 0, len(rep.Issues))
	removed := false
	for _, iss := range rep.Issues {
		if iss.Scope == auditIssueScopeDBScan {
			removed = true
			continue
		}
		kept = append(kept, iss)
	}
	if !removed {
		return
	}
	rep.Issues = kept
	rep.Status = computeAuditStatusFromIssues(rep.Issues)
	rep = sanitizeAuditReport(rep)
	raw, err := json.Marshal(rep)
	if err != nil {
		return
	}
	latestSrv.LastAuditStatus = rep.Status
	latestSrv.LastAuditJSON = string(raw)
	if rep.Status != storage.AuditAmber && hasAnyROOverrideState(latestSrv) {
		clearServerROOverrideFields(&latestSrv)
	}
	if err := targetStore.UpsertServer(ctx, latestSrv); err != nil {
		log.Printf("scan server=%s: clear stale per-DB AMBER findings failed: %s", serverID, scanner.SanitizeSecrets(err.Error()))
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
