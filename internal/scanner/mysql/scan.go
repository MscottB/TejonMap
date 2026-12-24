package mysql

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var connectionOptionRe = regexp.MustCompile(`(?i)\bCONNECTION\s*=\s*'([^']+)'`)

const (
	mysqlDBSizesTimeout = 3 * time.Second
	maxDBsForSizeScan   = 100
)

// ListDatabases returns databases visible in information_schema.SCHEMATA without opening tables.
func (s *Scanner) ListDatabases(ctx context.Context, cfg scanner.ServerConfig) ([]scanner.DatabaseInfo, error) {
	ro, err := s.openReadOnly(cfg, "")
	if err != nil {
		return nil, err
	}
	defer ro.Close()
	return s.listDatabasesWithRO(ctx, ro)
}

func (s *Scanner) listDatabasesWithRO(ctx context.Context, ro *scanner.ReadOnlyDB) ([]scanner.DatabaseInfo, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDatabasesLowImpact)
	if err != nil {
		return nil, fmt.Errorf("list mysql databases: %w", err)
	}
	defer rows.Close()

	var out []scanner.DatabaseInfo
	for rows.Next() {
		var (
			name, collation, charset string
			sizeMB                   float64
		)
		if err := rows.Scan(&name, &collation, &charset, &sizeMB); err != nil {
			return nil, fmt.Errorf("scan mysql database row: %w", err)
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"charset": charset,
		})
		out = append(out, scanner.DatabaseInfo{
			Name:         name,
			State:        "ONLINE",
			Accessible:   true,
			Collation:    collation,
			SizeMB:       sizeMB,
			SizeUnknown:  true,
			MetadataJSON: string(metaBytes),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql databases: %w", err)
	}
	return out, nil
}

func (s *Scanner) loadDatabaseSizesWithRO(ctx context.Context, ro *scanner.ReadOnlyDB, dbs []scanner.DatabaseInfo) error {
	sizeCtx, cancel := context.WithTimeout(ctx, mysqlDBSizesTimeout)
	defer cancel()

	rows, err := ro.QueryContext(sizeCtx, queryDatabaseSizes)
	if err != nil {
		return err
	}
	defer rows.Close()

	byExact := make(map[string]int, len(dbs))
	byLower := make(map[string]int, len(dbs))
	lowerCount := make(map[string]int, len(dbs))
	for i := range dbs {
		exact := strings.TrimSpace(dbs[i].Name)
		low := strings.ToLower(exact)
		byExact[exact] = i
		lowerCount[low]++
		byLower[low] = i
	}
	sizes := make(map[int]float64, len(dbs))
	for rows.Next() {
		var (
			schema string
			sizeMB float64
		)
		if err := rows.Scan(&schema, &sizeMB); err != nil {
			return err
		}
		exact := strings.TrimSpace(schema)
		if idx, ok := byExact[exact]; ok {
			sizes[idx] = sizeMB
			continue
		}
		low := strings.ToLower(exact)
		if lowerCount[low] == 1 {
			if idx, ok := byLower[low]; ok {
				sizes[idx] = sizeMB
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range dbs {
		if isMySQLSystemDB(dbs[i].Name) {
			continue
		}
		dbs[i].SizeMB = sizes[i]
		dbs[i].SizeUnknown = false
	}
	return nil
}

// ScanServerMeta extracts visible databases and active client sessions from PROCESSLIST.
func (s *Scanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	ro, err := s.openReadOnly(cfg, "")
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	defer ro.Close()

	var meta scanner.ServerMeta
	serverKey := effectiveServerKey(cfg)

	dbs, err := s.listDatabasesWithRO(ctx, ro)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	meta.Databases = dbs

	if !cfg.LowImpact || cfg.MeasureMissingDBSizes {
		userDBCount := 0
		for _, d := range meta.Databases {
			if !isMySQLSystemDB(d.Name) {
				userDBCount++
			}
		}
		if userDBCount > maxDBsForSizeScan {
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql database sizes skipped: server has %d user databases (limit %d)", userDBCount, maxDBsForSizeScan))
		} else if userDBCount > 0 {
			if err := s.loadDatabaseSizesWithRO(ctx, ro, meta.Databases); err != nil {
				if ctx.Err() != nil {
					return scanner.ServerMeta{}, ctx.Err()
				}
				meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql database sizes skipped: %v", err))
			}
		}
	}

	if err := s.scanServerSecurity(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		return scanner.ServerMeta{}, err
	}

	if err := s.scanSessions(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.SessionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mysql PROCESSLIST sessions skipped: %v", err))
	}

	if err := s.scanActivity(ctx, ro, cfg, serverKey, &meta); err != nil {
		return scanner.ServerMeta{}, err
	}

	return meta, nil
}

func (s *Scanner) scanSessions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, querySessions)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id                                  int64
			user, host, dbName, command, status string
		)
		if err := rows.Scan(&id, &user, &host, &dbName, &command, &status); err != nil {
			return err
		}
		clientHost := stripHostPort(host)
		meta.Sessions = append(meta.Sessions, storage.SessionSnapshotRecord{
			ID:           makeStableID("sess", serverKey, strconv.FormatInt(id, 10), user, clientHost, dbName),
			ServerID:     serverID,
			CapturedAt:   s.utcNow().Format(time.RFC3339),
			DatabaseName: strings.TrimSpace(dbName),
			LoginName:    strings.TrimSpace(user),
			ClientHost:   clientHost,
			ClientIP:     strings.TrimSpace(host),
			AppName:      strings.TrimSpace(command),
			SessionCount: 1,
		})
	}
	return rows.Err()
}

func stripHostPort(host string) string {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndexByte(trimmed, ':'); idx > 0 && !strings.Contains(trimmed[idx+1:], "]") {
		return trimmed[:idx]
	}
	return trimmed
}

// ScanDatabase extracts tables, views, partitions, columns, foreign keys, routines,
// triggers, and FEDERATED/CONNECT external links for dbName using SchemaName="".
func (s *Scanner) ScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.DatabaseSnapshot, error) {
	targetDB := strings.TrimSpace(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()
	return s.scanDatabaseWithRO(ctx, ro, cfg, targetDB, scanner.ScanDatabaseOptions{})
}

// AuditAndScanDatabase audits per-DB privileges, checks incremental schema fingerprint,
// and scans the database catalog over a single read-only session.
func (s *Scanner) AuditAndScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string, opts scanner.ScanDatabaseOptions) (scanner.AuditReport, scanner.DatabaseSnapshot, error) {
	targetDB := strings.TrimSpace(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()

	report, err := s.auditDatabaseWithRO(ctx, ro, cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}

	for _, iss := range report.Issues {
		if iss.Code == "MISSING_DB_CONNECT" {
			return report, scanner.DatabaseSnapshot{}, nil
		}
	}
	if report.Status == storage.AuditAmber && !opts.AllowsAmber(report) {
		return report, scanner.DatabaseSnapshot{}, nil
	}

	closeIdle := func() { ro.CloseIdle() }
	if err := waitBeforeStep(ctx, opts, false, closeIdle); err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}

	fp, fpErr := s.readDBSchemaFingerprint(ctx, ro, targetDB)
	if fpErr == nil && opts.SkipIfUnchanged && opts.PreviousFingerprint != "" && fp != "" && fp == opts.PreviousFingerprint {
		snap := scanner.DatabaseSnapshot{
			Unchanged:         true,
			SchemaFingerprint: fp,
		}
		// D16: always refresh DB permissions even when schema structure is unchanged.
		if secErr := s.scanDBSecurity(ctx, ro, cfg.ID, effectiveServerKey(cfg), targetDB, &snap); secErr != nil {
			if ctx.Err() != nil {
				return report, scanner.DatabaseSnapshot{}, ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions in %q skipped: %v", targetDB, secErr))
		}
		if !cfg.LowImpact {
			seenAt := s.utcNow().Format(time.RFC3339)
			dbSizeMB, dbStorage, objUpdates, szErr := s.readDBObjectSizes(ctx, ro, targetDB, seenAt)
			if szErr != nil {
				if ctx.Err() != nil {
					return report, scanner.DatabaseSnapshot{}, ctx.Err()
				}
			} else {
				snap.DatabaseSizeMB = dbSizeMB
				snap.DatabaseStorage = dbStorage
				snap.ObjectStorageUpdates = objUpdates
			}
		}
		return report, snap, nil
	}

	snap, err := s.scanDatabaseWithRO(ctx, ro, cfg, targetDB, opts)
	if err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}
	if fpErr == nil && fp != "" {
		snap.SchemaFingerprint = fp
	}
	return report, snap, nil
}

func (s *Scanner) readDBSchemaFingerprint(ctx context.Context, ro *scanner.ReadOnlyDB, dbName string) (string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		objCount, colCount, rtCount, trigCount int64
		maxTblTS, maxRtTS                      string
		viewCount, viewCRC                     uint64
		maxTrigTS                              string
		trigCRC                                uint64
	)
	if err := ro.QueryRowContext(
		qCtx,
		queryDBSchemaFingerprint,
		dbName, dbName, dbName, dbName, dbName, dbName, dbName, dbName, dbName, dbName,
	).Scan(&objCount, &colCount, &rtCount, &trigCount, &maxTblTS, &maxRtTS, &viewCount, &viewCRC, &maxTrigTS, &trigCRC); err != nil {
		return "", err
	}
	permTok := s.readDBPermFingerprint(ctx, ro, dbName)
	return fmt.Sprintf("myv2:%d:%d:%d:%d:%s:%s:%d:%d:%s:%d:%s",
		objCount, colCount, rtCount, trigCount,
		strings.TrimSpace(maxTblTS), strings.TrimSpace(maxRtTS),
		viewCount, viewCRC, strings.TrimSpace(maxTrigTS), trigCRC,
		permTok,
	), nil
}

func (s *Scanner) readDBPermFingerprint(ctx context.Context, ro *scanner.ReadOnlyDB, dbName string) string {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	var tpCnt, ppCnt, cpCnt int64
	var tpCRC uint64
	if err := ro.QueryRowContext(qCtx, queryDBPermFingerprintMySQL, dbName, dbName, dbName, dbName).Scan(&tpCnt, &tpCRC, &ppCnt, &cpCnt); err == nil {
		return fmt.Sprintf("m:%d:%d:%d:%d", tpCnt, tpCRC, ppCnt, cpCnt)
	}
	qCtx2, cancel2 := withQueryTimeout(ctx)
	defer cancel2()
	var isTP, isCP int64
	if err := ro.QueryRowContext(qCtx2, queryDBPermFingerprintInfoSchema, dbName, dbName).Scan(&isTP, &isCP); err == nil {
		return fmt.Sprintf("i:%d:%d", isTP, isCP)
	}
	return "none"
}

func waitIfPausedStep(ctx context.Context, opts scanner.ScanDatabaseOptions, closeIdle func()) error {
	if opts.WaitIfPausedWithHook != nil {
		return opts.WaitIfPausedWithHook(ctx, closeIdle)
	}
	if opts.WaitIfPaused != nil {
		return opts.WaitIfPaused(ctx)
	}
	return nil
}

func waitBeforeStep(ctx context.Context, opts scanner.ScanDatabaseOptions, delay bool, closeIdle func()) error {
	if err := waitIfPausedStep(ctx, opts, closeIdle); err != nil {
		return err
	}
	if delay && opts.InterQueryDelay > 0 {
		select {
		case <-time.After(opts.InterQueryDelay):
		case <-ctx.Done():
			return ctx.Err()
		}
		if err := waitIfPausedStep(ctx, opts, closeIdle); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (s *Scanner) scanDatabaseWithRO(ctx context.Context, ro *scanner.ReadOnlyDB, cfg scanner.ServerConfig, targetDB string, opts scanner.ScanDatabaseOptions) (scanner.DatabaseSnapshot, error) {
	var snap scanner.DatabaseSnapshot
	serverKey := effectiveServerKey(cfg)
	seenAt := s.utcNow().Format(time.RFC3339)
	closeIdle := func() { ro.CloseIdle() }

	if err := waitBeforeStep(ctx, opts, false, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	objIDs, err := s.scanDBObjects(ctx, ro, cfg.ID, serverKey, targetDB, seenAt, &snap)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBPartitions(ctx, ro, serverKey, targetDB, seenAt, objIDs, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("partitions in %q skipped: %v", targetDB, err))
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBColumns(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBForeignKeys(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("foreign keys in %q skipped: %v", targetDB, err))
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBRoutines(ctx, ro, serverKey, targetDB, seenAt, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.RoutinesFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routines in %q skipped: %v", targetDB, err))
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBTriggers(ctx, ro, serverKey, targetDB, seenAt, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.RoutinesFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("triggers in %q skipped: %v", targetDB, err))
	}

	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBSecurity(ctx, ro, cfg.ID, serverKey, targetDB, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions in %q skipped: %v", targetDB, err))
	}

	if err := s.scanDBTableTimestamps(ctx, ro, cfg.ID, serverKey, targetDB, seenAt, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
	}
	if !cfg.LowImpact {
		// Attach sizing strictly after scanDBObjects computed ContentHash so consecutive scans stay 0-diff.
		if err := s.scanDBObjectSizes(ctx, ro, targetDB, seenAt, &snap); err != nil {
			if ctx.Err() != nil {
				return scanner.DatabaseSnapshot{}, ctx.Err()
			}
		}
	}

	return snap, nil
}

func (s *Scanner) readDBObjectSizes(ctx context.Context, ro *scanner.ReadOnlyDB, dbName, measuredAt string) (float64, *storage.DatabaseStorageInfo, []scanner.ObjectStorageUpdate, error) {
	filePerTable := true
	ftCtx, ftCancel := withQueryTimeout(ctx)
	var ftFlag int
	if ftErr := ro.QueryRowContext(ftCtx, queryInnodbFilePerTable).Scan(&ftFlag); ftErr == nil {
		filePerTable = ftFlag != 0
	}
	ftCancel()
	if ctx.Err() != nil {
		return 0, nil, nil, ctx.Err()
	}

	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBObjectSizes, dbName)
	if err != nil {
		return 0, nil, nil, err
	}
	defer rows.Close()

	var (
		sumData, sumIndex, sumFree, maxSharedFree float64
		sawAny                                    bool
		updates                                   []scanner.ObjectStorageUpdate
	)
	for rows.Next() {
		var (
			tableName, engine       string
			dataMB, indexMB, freeMB float64
		)
		if scanErr := rows.Scan(&tableName, &dataMB, &indexMB, &freeMB, &engine); scanErr != nil {
			return 0, nil, nil, scanErr
		}
		sawAny = true
		tableFree := freeMB
		if !filePerTable && strings.EqualFold(strings.TrimSpace(engine), "InnoDB") {
			// When innodb_file_per_table=0, DATA_FREE reports shared ibdata1 free space on every InnoDB table.
			if freeMB > maxSharedFree {
				maxSharedFree = freeMB
			}
			tableFree = 0
		} else {
			sumFree += freeMB
		}
		updates = append(updates, scanner.ObjectStorageUpdate{
			ObjectName: strings.TrimSpace(tableName),
			Storage: storage.ObjectStorageInfo{
				TotalMB:    dataMB + indexMB,
				DataMB:     dataMB,
				IndexMB:    indexMB,
				DataFreeMB: tableFree,
			},
		})
		sumData += dataMB
		sumIndex += indexMB
	}
	if err := rows.Err(); err != nil {
		return 0, nil, nil, err
	}
	if !sawAny {
		return 0, nil, updates, nil
	}
	var dbSizeMB float64
	if sumData+sumIndex > 0 {
		dbSizeMB = storage.RoundStorageMB(sumData + sumIndex)
	}
	return dbSizeMB, &storage.DatabaseStorageInfo{
		DataMB:     sumData,
		IndexMB:    sumIndex,
		DataFreeMB: sumFree + maxSharedFree,
		MeasuredAt: measuredAt,
	}, updates, nil
}

func (s *Scanner) scanDBObjectSizes(ctx context.Context, ro *scanner.ReadOnlyDB, dbName, measuredAt string, snap *scanner.DatabaseSnapshot) error {
	if len(snap.Objects) == 0 {
		return nil
	}
	dbSizeMB, dbStorage, updates, err := s.readDBObjectSizes(ctx, ro, dbName, measuredAt)
	if err != nil {
		return err
	}

	idxByExact := make(map[string]int, len(snap.Objects))
	lowerCount := make(map[string]int, len(snap.Objects))
	idxByLower := make(map[string]int, len(snap.Objects))
	for i := range snap.Objects {
		if snap.Objects[i].ParentObjectID != "" {
			continue
		}
		trimmed := strings.TrimSpace(snap.Objects[i].Name)
		low := objectMapKey(trimmed)
		idxByExact[trimmed] = i
		lowerCount[low]++
		idxByLower[low] = i
	}

	for _, upd := range updates {
		trimmed := strings.TrimSpace(upd.ObjectName)
		idx, ok := idxByExact[trimmed]
		if !ok {
			low := objectMapKey(trimmed)
			if lowerCount[low] == 1 {
				idx, ok = idxByLower[low]
			}
		}
		if !ok {
			continue
		}
		snap.Objects[idx].MetadataJSON = storage.WithObjectStorage(snap.Objects[idx].MetadataJSON, upd.Storage)
	}
	if dbStorage != nil {
		snap.DatabaseStorage = dbStorage
	}
	if dbSizeMB > 0 {
		snap.DatabaseSizeMB = dbSizeMB
	}
	return nil
}

func (s *Scanner) scanDBTableTimestamps(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName, capturedAt string, snap *scanner.DatabaseSnapshot) error {
	tzOffset := s.readServerTZOffset(ctx, ro)
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	rows, err := ro.QueryContext(qCtx, queryMySQLDBTableTimestamps, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tblName, createdAt, updatedAt string
		if scanErr := rows.Scan(&tblName, &createdAt, &updatedAt); scanErr != nil {
			return scanErr
		}
		tblName = strings.TrimSpace(tblName)
		if tblName == "" {
			continue
		}
		cTS := normalizeMySQLTimestampWithOffset(createdAt, tzOffset)
		uTS := normalizeMySQLTimestampWithOffset(updatedAt, tzOffset)
		if cTS == "" && uTS == "" {
			continue
		}
		snap.UsageStats = append(snap.UsageStats, storage.ObjectUsageStatRecord{
			ID:               makeStableID("usgtbl", serverKey, strings.ToLower(dbName), "", strings.ToLower(tblName)),
			ServerID:         serverID,
			Scope:            "table",
			DatabaseName:     dbName,
			SchemaName:       "",
			ObjectName:       tblName,
			LastWriteAt:      uTS,
			DDLModifiedAt:    cTS,
			CreatedAt:        cTS,
			CapturedAt:       capturedAt,
			PreserveCounters: true,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(snap.UsageStats) > 0 {
		snap.UsageCaptured = true
	}
	return nil
}

func (s *Scanner) scanDBObjects(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) (map[string]string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBObjects, dbName)
	if err != nil {
		return nil, fmt.Errorf("scan mysql objects in %q: %w", dbName, err)
	}
	defer rows.Close()

	type rawObj struct {
		name, tableType, engine, comment, createOpts, viewDef string
		rowEst                                                int64
	}
	var rawObjs []rawObj
	lowerCount := make(map[string]int)
	for rows.Next() {
		var r rawObj
		if err := rows.Scan(&r.name, &r.tableType, &r.engine, &r.rowEst, &r.comment, &r.createOpts, &r.viewDef); err != nil {
			return nil, fmt.Errorf("scan mysql object row: %w", err)
		}
		rawObjs = append(rawObjs, r)
		lowerCount[strings.ToLower(strings.TrimSpace(r.name))]++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mysql objects: %w", err)
	}

	objIDs := make(map[string]string, len(rawObjs)*2)
	claimedLegacyID := make(map[string]bool)
	for _, r := range rawObjs {
		objType := mapMySQLObjectType(r.tableType)
		trimmed := strings.TrimSpace(r.name)
		low := strings.ToLower(trimmed)
		id := makeStableID("obj", serverKey, dbName, "", r.name)
		if lowerCount[low] > 1 {
			if trimmed == low && !claimedLegacyID[id] {
				claimedLegacyID[id] = true
			} else {
				id = makeStableIDExact("objcs", serverKey, dbName, "", r.name)
			}
		}
		// Store exact-case key; also store lowercase key when unambiguous for CI lookups.
		objIDs[trimmed] = id
		if lowerCount[low] == 1 {
			objIDs[objectMapKey(r.name)] = id
		}

		cleanComment := scanner.SanitizeSecrets(strings.TrimSpace(r.comment))
		metaJSON := ""
		if strings.EqualFold(objType, "view") {
			if vh := storage.ComputeViewDefinitionHash(normalizeMySQLViewDefForHash(r.viewDef, dbName)); vh != "" {
				metaJSON = storage.WithViewDefinitionHash("", vh)
			}
		}
		snap.Objects = append(snap.Objects, storage.DBObjectRecord{
			ID:           id,
			SchemaName:   "",
			Name:         r.name,
			ObjectType:   objType,
			RowEstimate:  r.rowEst,
			Description:  cleanComment,
			MetadataJSON: metaJSON,
			ContentHash:  hashStrings("", r.name, objType, r.engine, strconv.FormatInt(r.rowEst, 10), cleanComment, metaJSON),
			LastSeenAt:   seenAt,
		})

		if cleanDef := scanner.SanitizeSecrets(strings.TrimSpace(r.viewDef)); cleanDef != "" {
			refs := analyzer.ParseCodeReferencesForEngine(s.EngineType(), "", r.name, objType, cleanDef)
			appendUniqueCodeRefs(snap, serverKey, dbName, objType, "", refs)
		}

		if extLink, ok := buildFederatedExternalLink(serverID, serverKey, dbName, r.name, r.engine, r.createOpts, r.comment); ok {
			snap.ExternalLinks = append(snap.ExternalLinks, extLink)
		}
	}
	return objIDs, nil
}

func normalizeMySQLViewDefForHash(viewDef, dbName string) string {
	trimmedDB := strings.TrimSpace(dbName)
	if strings.TrimSpace(viewDef) == "" || trimmedDB == "" {
		return viewDef
	}
	escaped := regexp.QuoteMeta(strings.ReplaceAll(trimmedDB, "`", "``"))
	re, err := regexp.Compile("(?i)`" + escaped + "`\\s*\\.\\s*")
	if err != nil {
		return viewDef
	}
	locs := re.FindAllStringIndex(viewDef, -1)
	if len(locs) == 0 {
		return viewDef
	}
	var b strings.Builder
	b.Grow(len(viewDef))
	prev := 0
	for _, loc := range locs {
		start, end := loc[0], loc[1]
		if start > 0 {
			ch := viewDef[start-1]
			if ch == '.' || ch == '`' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '$' {
				continue
			}
		}
		b.WriteString(viewDef[prev:start])
		prev = end
	}
	b.WriteString(viewDef[prev:])
	return b.String()
}

func lookupObjectID(objIDs map[string]string, name string) string {
	if id := objIDs[strings.TrimSpace(name)]; id != "" {
		return id
	}
	return objIDs[objectMapKey(name)]
}

func mapMySQLObjectType(tableType string) string {
	switch strings.ToUpper(strings.TrimSpace(tableType)) {
	case "VIEW":
		return "VIEW"
	default:
		return "TABLE"
	}
}

func buildFederatedExternalLink(serverID, serverKey, dbName, tableName, engine, createOpts, comment string) (storage.ExternalLinkRecord, bool) {
	engUpper := strings.ToUpper(strings.TrimSpace(engine))
	switch engUpper {
	case "FEDERATED", "CONNECT", "SPIDER":
	default:
		return storage.ExternalLinkRecord{}, false
	}

	rawConn := ""
	if m := connectionOptionRe.FindStringSubmatch(createOpts); len(m) >= 2 {
		rawConn = m[1]
	} else if m := connectionOptionRe.FindStringSubmatch(comment); len(m) >= 2 {
		rawConn = m[1]
	} else if strings.Contains(comment, "://") {
		rawConn = strings.TrimSpace(comment)
	}

	targetHost := ""
	targetCatalog := ""
	safeConn := scanner.SanitizeSecrets(rawConn)
	if rawConn != "" {
		if u, err := url.Parse(rawConn); err == nil && u.Host != "" {
			targetHost = u.Host
			pathParts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(pathParts) >= 1 && pathParts[0] != "" {
				targetCatalog = pathParts[0]
			}
			// Explicitly strip userinfo credentials before storing metadata.
			u.User = nil
			safeConn = scanner.SanitizeSecrets(u.String())
		}
	}

	metaBytes, _ := json.Marshal(map[string]any{
		"table":      tableName,
		"database":   dbName,
		"engine":     engUpper,
		"connection": safeConn,
	})

	return storage.ExternalLinkRecord{
		ID:             makeStableID("ext", serverKey, dbName, "federated", tableName),
		SourceServerID: serverID,
		LinkType:       "federated_table",
		Name:           dbName + "." + tableName,
		Provider:       engUpper,
		TargetRaw:      safeConn,
		TargetHost:     targetHost,
		TargetDB:       targetCatalog,
		MetadataJSON:   string(metaBytes),
	}, true
}

func (s *Scanner) scanDBPartitions(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBPartitions, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			tableName, partName, comment string
			rowEst                       int64
		)
		if err := rows.Scan(&tableName, &partName, &rowEst, &comment); err != nil {
			return err
		}
		parentID := lookupObjectID(objIDs, tableName)
		if parentID == "" {
			continue
		}
		name := fmt.Sprintf("%s__p_%s", tableName, partName)
		snap.Objects = append(snap.Objects, storage.DBObjectRecord{
			ID:             makeStableID("obj", serverKey, dbName, "partition", name),
			SchemaName:     "",
			Name:           name,
			ObjectType:     "PARTITION",
			ParentObjectID: parentID,
			RowEstimate:    rowEst,
			Description:    scanner.SanitizeSecrets(strings.TrimSpace(comment)),
			ContentHash:    hashStrings("PARTITION", tableName, partName, strconv.FormatInt(rowEst, 10)),
			LastSeenAt:     seenAt,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBColumns(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBColumns, dbName)
	if err != nil {
		return fmt.Errorf("scan mysql columns in %q: %w", dbName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			tableName, colName, dataType, defaultExpr, extra, comment string
			ordinalPos                                                int
			isNullable, isPK                                          bool
		)
		if err := rows.Scan(&tableName, &ordinalPos, &colName, &dataType, &isNullable, &isPK, &defaultExpr, &extra, &comment); err != nil {
			return fmt.Errorf("scan mysql column row: %w", err)
		}
		objID := lookupObjectID(objIDs, tableName)
		if objID == "" {
			continue
		}
		fullDefault := strings.TrimSpace(defaultExpr)
		if ex := strings.TrimSpace(extra); ex != "" {
			if fullDefault == "" {
				fullDefault = ex
			} else {
				fullDefault = fullDefault + " (" + ex + ")"
			}
		}
		snap.Columns = append(snap.Columns, storage.ColumnRecord{
			ID:          makeStableID("col", serverKey, dbName, "", tableName, colName),
			ObjectID:    objID,
			OrdinalPos:  ordinalPos,
			Name:        colName,
			DataType:    dataType,
			IsNullable:  isNullable,
			IsPK:        isPK,
			DefaultExpr: fullDefault,
			Description: scanner.SanitizeSecrets(strings.TrimSpace(comment)),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBForeignKeys(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBForeignKeys, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			fkName, srcTable, srcCol, refSchema, refTable, refCol, deleteRule, updateRule string
		)
		if err := rows.Scan(&fkName, &srcTable, &srcCol, &refSchema, &refTable, &refCol, &deleteRule, &updateRule); err != nil {
			return err
		}
		srcObjID := lookupObjectID(objIDs, srcTable)
		if srcObjID == "" {
			continue
		}

		// Cross-database FK in MySQL/MariaDB: record as a cross-DB code reference for Map Level 2.
		if refSchema != "" && !strings.EqualFold(refSchema, dbName) {
			snap.CodeReferences = append(snap.CodeReferences, storage.CodeReferenceRecord{
				ID:                        makeStableID("ref", serverKey, dbName, "fk", fkName, srcTable, refSchema, refTable),
				SourceRoutineOrObjectName: srcTable,
				SourceType:                "TABLE",
				TargetDBRaw:               refSchema,
				TargetObjectRaw:           refTable,
				RefKind:                   "cross_db_fk",
			})
			continue
		}

		tgtObjID := lookupObjectID(objIDs, refTable)
		if tgtObjID == "" {
			continue
		}
		snap.ForeignKeys = append(snap.ForeignKeys, storage.ForeignKeyRecord{
			ID:             makeStableID("fk", serverKey, dbName, fkName, srcTable, srcCol, refTable, refCol),
			ConstraintName: fkName,
			SrcObjectID:    srcObjID,
			SrcColumn:      srcCol,
			DstObjectID:    tgtObjID,
			DstColumn:      refCol,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBRoutines(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBRoutines, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name, rtType, def, comment string
		if err := rows.Scan(&name, &rtType, &def, &comment); err != nil {
			return err
		}
		cleanDef := scanner.SanitizeSecrets(def)
		rType := strings.ToUpper(strings.TrimSpace(rtType))
		if rType == "" {
			rType = "PROCEDURE"
		}
		rtID := makeStableID("rt", serverKey, dbName, rType, name)
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          rtID,
			SchemaName:  "",
			Name:        name,
			RoutineType: rType,
			Definition:  cleanDef,
			ContentHash: hashStrings("", name, rType, cleanDef),
			LastSeenAt:  seenAt,
		})
		if strings.TrimSpace(cleanDef) != "" {
			refs := analyzer.ParseCodeReferencesForEngine(s.EngineType(), "", name, rType, cleanDef)
			appendUniqueCodeRefs(snap, serverKey, dbName, rType, rtID, refs)
		}
	}
	return rows.Err()
}

func (s *Scanner) scanDBTriggers(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBTriggers, dbName)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var name, tableName, timing, event, body string
		if err := rows.Scan(&name, &tableName, &timing, &event, &body); err != nil {
			return err
		}
		header := fmt.Sprintf("-- %s %s ON %s\n", strings.TrimSpace(timing), strings.TrimSpace(event), strings.TrimSpace(tableName))
		cleanDef := scanner.SanitizeSecrets(header + body)
		rtID := makeStableID("rt", serverKey, dbName, "TRIGGER", name)
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          rtID,
			SchemaName:  "",
			Name:        name,
			RoutineType: "TRIGGER",
			Definition:  cleanDef,
			ContentHash: hashStrings("", name, "TRIGGER", cleanDef),
			LastSeenAt:  seenAt,
		})
		if strings.TrimSpace(body) != "" {
			refs := analyzer.ParseCodeReferencesForEngine(s.EngineType(), "", name, "TRIGGER", cleanDef)
			appendUniqueCodeRefs(snap, serverKey, dbName, "TRIGGER", rtID, refs)
		}
	}
	return rows.Err()
}

func appendUniqueCodeRefs(snap *scanner.DatabaseSnapshot, serverKey, dbName, sourceType, _ string, refs []storage.CodeReferenceRecord) {
	for _, ref := range refs {
		if ref.RefKind == "2part" && (strings.TrimSpace(ref.TargetDBRaw) == "" || strings.EqualFold(strings.TrimSpace(ref.TargetDBRaw), dbName)) {
			continue
		}
		ref.ID = makeStableID("ref", serverKey, dbName, sourceType, ref.SourceRoutineOrObjectName, ref.TargetServerRaw, ref.TargetDBRaw, ref.TargetSchemaRaw, ref.TargetObjectRaw, ref.RefKind)
		snap.CodeReferences = append(snap.CodeReferences, ref)
	}
}
