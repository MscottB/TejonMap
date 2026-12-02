package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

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
	srv, err := s.store.GetServer(ctx, id)
	if err != nil {
		return "", err
	}
	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return "", fmt.Errorf("no scanner registered for engine %q", srv.Engine)
	}

	if srv.LastAuditStatus == storage.AuditNone {
		if _, err := s.TestAndAuditServer(id, ephemeralPassword); err != nil {
			return "", err
		}
		srv, err = s.store.GetServer(ctx, id)
		if err != nil {
			return "", err
		}
	}

	if srv.LastAuditStatus == storage.AuditAmber && !srv.ROOverrideAllowed {
		return "", errors.New("scan blocked by pre-flight audit: excessive privileges detected (amber) without explicit override")
	}

	pw, err := s.resolveServerPassword(srv, ephemeralPassword)
	if err != nil {
		return "", err
	}
	cfg := scanner.ServerConfigFromRecord(srv, pw, defaultAuditTimeout)

	scanRunID := uuid.NewString()
	scanCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	s.mu.Lock()
	if _, alreadyRunning := s.activeScans[id]; alreadyRunning {
		s.mu.Unlock()
		cancel()
		return "", fmt.Errorf("scan already running for server %s", id)
	}
	s.activeScans[id] = &activeScan{cancel: cancel, done: done}
	s.mu.Unlock()

	if err := s.store.CreateScanRun(context.Background(), storage.ScanRun{
		ID:        scanRunID,
		ServerID:  id,
		StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Status:    "running",
	}); err != nil {
		s.clearActiveScan(id)
		close(done)
		cancel()
		return "", err
	}

	go s.runScan(scanCtx, cancel, done, scanRunID, srv, cfg, eng)
	return scanRunID, nil
}

// CancelScan aborts a running scan for the given server ID.
func (s *Service) CancelScan(id string) error {
	s.mu.Lock()
	active := s.activeScans[id]
	s.mu.Unlock()
	if active != nil && active.cancel != nil {
		active.cancel()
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
		stats              scanStats
		scannedAt          string
		finished           bool
		anyDBPartialFailed bool
	)

	addWarning := func(dbName, msg string) {
		clean := scanner.SanitizeSecrets(msg)
		warnings = append(warnings, clean)
		s.emitEvent("scan:warning", ScanWarningEvent{
			ScanRunID: scanRunID,
			ServerID:  srv.ID,
			Database:  dbName,
			Warning:   clean,
		})
	}

	finishRun := func(status, errMsg string) {
		if finished {
			return
		}
		finished = true
		if status == "completed" || status == "partial" {
			ts := scannedAt
			if ts == "" {
				ts = time.Now().UTC().Format(time.RFC3339Nano)
			}
			_ = s.store.UpdateServerLastScannedAt(context.Background(), srv.ID, ts)
		}
		statsBytes, _ := json.Marshal(stats)
		warnBytes, _ := json.Marshal(warnings)
		cleanErr := scanner.SanitizeSecrets(errMsg)
		_ = s.store.FinishScanRun(context.Background(), storage.ScanRun{
			ID:           scanRunID,
			ServerID:     srv.ID,
			FinishedAt:   time.Now().UTC().Format(time.RFC3339Nano),
			Status:       status,
			StatsJSON:    string(statsBytes),
			WarningsJSON: string(warnBytes),
			ErrorMessage: cleanErr,
		})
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

	defer func() {
		if r := recover(); r != nil {
			finishRun("failed", fmt.Sprintf("error inesperado durante el escaneo: %v", r))
		}
	}()

	if srv.LastAuditStatus == storage.AuditRed {
		var auditRep scanner.AuditReport
		emitted := false
		if srv.LastAuditJSON != "" && json.Unmarshal([]byte(srv.LastAuditJSON), &auditRep) == nil {
			for _, iss := range auditRep.Issues {
				if iss.Severity == string(storage.AuditRed) || iss.Severity == string(storage.AuditAmber) {
					addWarning("", fmt.Sprintf("advertencia de escaneo parcial [%s]: %s", iss.Code, iss.Message))
					emitted = true
				}
			}
		}
		if !emitted {
			addWarning("", "escaneo parcial: la auditoría previa está en estado rojo; algunos bloques del catálogo pueden quedar incompletos")
		}
	}

	s.emitEvent("scan:progress", ScanProgressEvent{
		ScanRunID: scanRunID,
		ServerID:  srv.ID,
		Phase:     "server_meta",
		Percent:   5,
		Message:   "Inspeccionando bases de datos, roles, enlaces y sesiones activas del servidor",
	})

	meta, err := eng.ScanServerMeta(scanCtx, cfg)
	if err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", "Escaneo cancelado")
			return
		}
		finishRun("failed", err.Error())
		return
	}

	for _, w := range meta.Warnings {
		addWarning("", w)
	}

	existingDBs, err := s.store.ListDatabases(scanCtx, srv.ID)
	if err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", "Escaneo cancelado")
			return
		}
		finishRun("failed", err.Error())
		return
	}
	existingByName := make(map[string]string, len(existingDBs))
	for _, db := range existingDBs {
		existingByName[strings.ToLower(db.Name)] = db.ID
	}

	scannedAt = time.Now().UTC().Format(time.RFC3339Nano)
	dbRecords := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	accessibleDBs := make([]storage.DatabaseRecord, 0, len(meta.Databases))
	for _, info := range meta.Databases {
		dbID := existingByName[strings.ToLower(info.Name)]
		if dbID == "" {
			dbID = stableDBID(srv.ID, info.Name)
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

	if err := s.store.ReplaceServerMeta(scanCtx, srv.ID, storage.ServerMetaSnapshot{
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
		SessionsFailed:        meta.SessionsFailed,
		PruneMissingDatabases: true,
	}); err != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", "Escaneo cancelado")
			return
		}
		finishRun("failed", err.Error())
		return
	}

	stats.DatabasesTotal = len(accessibleDBs)
	total := len(accessibleDBs)
	for i, db := range accessibleDBs {
		if scanCtx.Err() != nil {
			finishRun("cancelled", "Escaneo cancelado")
			return
		}
		if i > 0 && total > 30 && s.scanThrottleDelay > 0 {
			select {
			case <-time.After(s.scanThrottleDelay):
			case <-scanCtx.Done():
				finishRun("cancelled", "Escaneo cancelado")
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
			Message:   fmt.Sprintf("Auditando y escaneando base de datos %s (%d/%d)", db.Name, i+1, total),
		})

		dbAudit, err := eng.AuditDatabase(scanCtx, cfg, db.Name)
		if err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", "Escaneo cancelado")
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, fmt.Sprintf("Error al auditar la base de datos %s: %v", db.Name, err))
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
			addWarning(db.Name, fmt.Sprintf("Base de datos %s omitida: falta privilegio CONNECT (MISSING_DB_CONNECT)", db.Name))
			continue
		}
		if dbAudit.Status == storage.AuditAmber && !srv.ROOverrideAllowed {
			stats.DatabasesSkipped++
			addWarning(db.Name, fmt.Sprintf("Base de datos %s omitida: auditoría previa en ámbar sin autorización explícita", db.Name))
			continue
		}
		if dbAudit.Status == storage.AuditRed {
			emitted := false
			for _, iss := range dbAudit.Issues {
				if iss.Severity == string(storage.AuditRed) || iss.Severity == string(storage.AuditAmber) {
					addWarning(db.Name, fmt.Sprintf("advertencia de escaneo parcial [%s]: %s", iss.Code, iss.Message))
					emitted = true
				}
			}
			if !emitted {
				addWarning(db.Name, fmt.Sprintf("Escaneo parcial de base de datos %s: la auditoría previa está en estado rojo", db.Name))
			}
		}

		snap, err := eng.ScanDatabase(scanCtx, cfg, db.Name)
		if err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", "Escaneo cancelado")
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, fmt.Sprintf("Error al escanear la base de datos %s: %v", db.Name, err))
			continue
		}
		for _, w := range snap.Warnings {
			addWarning(db.Name, w)
		}

		if err := s.store.ReplaceDatabaseSnapshot(scanCtx, db.ID, storage.DatabaseSnapshot{
			ServerID:       srv.ID,
			Objects:        snap.Objects,
			Columns:        snap.Columns,
			ForeignKeys:    snap.ForeignKeys,
			Routines:       snap.Routines,
			Principals:     snap.Principals,
			Memberships:    snap.Memberships,
			Permissions:    snap.Permissions,
			ExternalLinks:  snap.ExternalLinks,
			CodeReferences: snap.CodeReferences,
			RoutinesFailed: snap.RoutinesFailed,
			SecurityFailed: snap.SecurityFailed,
			LinksFailed:    snap.LinksFailed,
		}); err != nil {
			if errors.Is(scanCtx.Err(), context.Canceled) {
				finishRun("cancelled", "Escaneo cancelado")
				return
			}
			stats.DatabasesSkipped++
			addWarning(db.Name, fmt.Sprintf("Error al guardar snapshot de %s: %v", db.Name, err))
			continue
		}

		if snap.RoutinesFailed || snap.SecurityFailed || snap.LinksFailed {
			anyDBPartialFailed = true
		}
		stats.DatabasesScanned++
		stats.ObjectsCount += len(snap.Objects)
		stats.RoutinesCount += len(snap.Routines)
	}

	if scanCtx.Err() != nil {
		if errors.Is(scanCtx.Err(), context.Canceled) {
			finishRun("cancelled", "Escaneo cancelado")
		} else {
			finishRun("failed", scanCtx.Err().Error())
		}
		return
	}

	if total > 0 && stats.DatabasesScanned == 0 {
		finishRun("failed", "no se pudo escanear ninguna base de datos")
		return
	}

	finalStatus := "completed"
	doneMessage := "Escaneo completado"
	if stats.DatabasesSkipped > 0 ||
		len(warnings) > 0 ||
		meta.PrincipalsFailed ||
		meta.PermissionsFailed ||
		meta.LinksFailed ||
		meta.SessionsFailed ||
		anyDBPartialFailed {
		finalStatus = "partial"
		doneMessage = "Escaneo completado con advertencias (parcial)"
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

func stableDBID(serverID, dbName string) string {
	sum := sha256.Sum256([]byte(serverID + "|" + strings.ToLower(strings.TrimSpace(dbName))))
	return "db-" + hex.EncodeToString(sum[:8])
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
