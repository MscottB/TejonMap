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

type scanStats struct {
	DatabasesTotal   int `json:"databases_total"`
	DatabasesScanned int `json:"databases_scanned"`
	DatabasesSkipped int `json:"databases_skipped"`
	ObjectsCount     int `json:"objects_count"`
	RoutinesCount    int `json:"routines_count"`
}

// StartScan enforces the Pre-Flight Audit gate and launches a cancellable background scan.
func (s *Service) StartScan(id string, ephemeralPassword string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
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

	report, err := s.TestAndAuditServer(id, ephemeralPassword)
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

	pw, err := s.resolveServerPassword(srv, ephemeralPassword)
	if err != nil {
		return "", err
	}
	cfg := scanner.ServerConfigFromRecord(srv, pw, defaultAuditTimeout)
	cfg.ROOverrideAllowed = effectiveROOverrideActive(srv, pol, now)

	scanRunID := uuid.NewString()
	scanCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	s.mu.Lock()
	if _, alreadyRunning := s.activeScans[id]; alreadyRunning {
		s.mu.Unlock()
		cancel()
		return "", errors.New(msg(loc, "scan.already_running", id))
	}
	s.activeScans[id] = &activeScan{cancel: cancel, done: done}
	s.mu.Unlock()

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
		},
	); err != nil {
		log.Printf("scan[%s] server=%s: record scan_started failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
	}

	go s.runScan(scanCtx, cancel, done, targetStore, scanRunID, srv, cfg, eng)
	return scanRunID, nil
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
	targetStore *storage.Store,
	scanRunID string,
	srv storage.ServerRecord,
	cfg scanner.ServerConfig,
	eng scanner.EngineScanner,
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
	)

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
		if status == "completed" || status == "partial" {
			ts := scannedAt
			if ts == "" {
				ts = s.currentTime().Format(time.RFC3339Nano)
			}
			if err := targetStore.UpdateServerLastScannedAt(context.Background(), srv.ID, ts); err != nil {
				log.Printf("scan[%s] server=%s: update last_scanned_at failed: %s", scanRunID, srv.ID, scanner.SanitizeSecrets(err.Error()))
			}
		}
		if status == "completed" || status == "partial" || catalogMutated {
			s.invalidateLogbookCache()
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
		s.emitEvent("scan:done", ScanDoneEvent{
			ScanRunID:    scanRunID,
			ServerID:     srv.ID,
			Status:       status,
			Warnings:     warnings,
			ErrorMessage: cleanErr,
			DBCount:      stats.DatabasesScanned,
			ObjectCount:  stats.ObjectsCount,
			RoutineCount: stats.RoutinesCount,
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

	s.emitEvent("scan:progress", ScanProgressEvent{
		ScanRunID: scanRunID,
		ServerID:  srv.ID,
		Phase:     "server_meta",
		Percent:   5,
		Message:   msg(loc, "scan.phase_server_meta"),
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

	for _, w := range meta.Warnings {
		countsPartial := !(meta.JobStepsFailed && strings.Contains(strings.ToLower(w), "msdb sql agent job steps skipped"))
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
	existingByName := make(map[string]string, len(existingDBs))
	for _, db := range existingDBs {
		existingByName[dbNameLookupKey(srv.Engine, db.Name)] = db.ID
	}

	scannedAt = s.currentTime().Format(time.RFC3339Nano)
	dbRecords := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	accessibleDBs := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	for _, info := range meta.Databases {
		dbID := existingByName[dbNameLookupKey(srv.Engine, info.Name)]
		if dbID == "" {
			dbID = stableDBID(srv.Engine, srv.ID, info.Name)
		}
		rec := storage.DatabaseRecord{
			ID:           dbID,
			ServerID:     srv.ID,
			Name:         info.Name,
			State:        info.State,
			Accessible:   info.Accessible,
			Owner:        info.Owner,
			Collation:    info.Collation,
			SizeMB:       info.SizeMB,
			MetadataJSON: info.MetadataJSON,
			LastSeenAt:   scannedAt,
		}
		dbRecords = append(dbRecords, rec)
		if rec.Accessible {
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
		ScannedAt:             scannedAt,
		PrincipalsFailed:      meta.PrincipalsFailed,
		PermissionsFailed:     meta.PermissionsFailed,
		LinksFailed:           meta.LinksFailed,
		JobStepsFailed:        meta.JobStepsFailed,
		SessionsFailed:        meta.SessionsFailed,
		PruneMissingDatabases: true,
	}); err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		finishRun("failed", err.Error())
		return
	}
	catalogMutated = true

	stats.DatabasesTotal = len(accessibleDBs)
	total := len(accessibleDBs)
	for i, db := range accessibleDBs {
		if scanCtx.Err() != nil {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
			return
		}
		if i > 0 && total > 30 && s.scanThrottleDelay > 0 {
			select {
			case <-time.After(s.scanThrottleDelay):
			case <-scanCtx.Done():
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
		}

		pct := 10 + ((i+1)*85)/maxInt(total, 1)
		s.emitEvent("scan:progress", ScanProgressEvent{
			ScanRunID: scanRunID,
			ServerID:  srv.ID,
			Phase:     "database",
			Database:  db.Name,
			Current:   i + 1,
			Total:     total,
			Percent:   pct,
			Message:   msg(loc, "scan.phase_database", db.Name, i+1, total),
		})

		dbAudit, err := eng.AuditDatabase(scanCtx, cfg, db.Name)
		if err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, msg(loc, "scan.db_audit_error", db.Name, err))
			continue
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
			addWarning(db.Name, msg(loc, "scan.db_missing_connect", db.Name))
			continue
		}
		if dbAudit.Status == storage.AuditAmber && !effectiveROOverrideActive(srv, s.currentPolicy(), s.currentTime()) {
			stats.DatabasesSkipped++
			addWarning(db.Name, msg(loc, "scan.db_amber_blocked", db.Name))
			continue
		}
		if dbAudit.Status == storage.AuditRed {
			emitted := false
			for _, iss := range dbAudit.Issues {
				if iss.Severity == string(storage.AuditRed) || iss.Severity == string(storage.AuditAmber) {
					addWarning(db.Name, msg(loc, "scan.partial_warning_issue", iss.Code, iss.Message))
					emitted = true
				}
			}
			if !emitted {
				addWarning(db.Name, msg(loc, "scan.db_partial_red", db.Name))
			}
		}

		snap, err := eng.ScanDatabase(scanCtx, cfg, db.Name)
		if err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, msg(loc, "scan.db_scan_error", db.Name, err))
			continue
		}
		for _, w := range snap.Warnings {
			addWarning(db.Name, localizeScannerWarning(loc, w))
		}

		if err := targetStore.ReplaceDatabaseSnapshot(scanCtx, db.ID, storage.DatabaseSnapshot{
			ServerID:       srv.ID,
			Objects:        snap.Objects,
			Columns:        snap.Columns,
			ForeignKeys:    snap.ForeignKeys,
			Routines:       snap.Routines,
			Principals:     snap.Principals,
			Memberships:    snap.Memberships,
			Permissions:    snap.Permissions,
			ExternalLinks:  snap.ExternalLinks,
			CodeReferences:    snap.CodeReferences,
			ConstraintsFailed: snap.ConstraintsFailed,
			RoutinesFailed:    snap.RoutinesFailed,
			SecurityFailed:    snap.SecurityFailed,
			LinksFailed:       snap.LinksFailed,
		}); err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", msg(loc, "scan.cancelled"))
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, msg(loc, "scan.db_snapshot_error", db.Name, err))
			continue
		}
		catalogMutated = true

		if snap.RoutinesFailed || snap.SecurityFailed || snap.LinksFailed || snap.ConstraintsFailed {
			anyDBPartialFailed = true
		}
		stats.DatabasesScanned++
		stats.ObjectsCount += len(snap.Objects)
		stats.RoutinesCount += len(snap.Routines)
	}

	if scanCtx.Err() != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", msg(loc, "scan.cancelled"))
		} else {
			finishRun("failed", scanCtx.Err().Error())
		}
		return
	}

	if total > 0 && stats.DatabasesScanned == 0 {
		finishRun("failed", msg(loc, "scan.no_db_scanned"))
		return
	}

	finalStatus := "completed"
	doneMessage := msg(loc, "scan.completed")
	if stats.DatabasesSkipped > 0 ||
		hasPartialWarning ||
		meta.PrincipalsFailed ||
		meta.PermissionsFailed ||
		meta.LinksFailed ||
		meta.SessionsFailed ||
		anyDBPartialFailed {
		finalStatus = "partial"
		doneMessage = msg(loc, "scan.completed_partial")
	}

	s.emitEvent("scan:progress", ScanProgressEvent{
		ScanRunID: scanRunID,
		ServerID:  srv.ID,
		Phase:     "done",
		Current:   total,
		Total:     total,
		Percent:   100,
		Message:   doneMessage,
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

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
