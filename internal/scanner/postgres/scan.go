package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ScanDatabase extracts tables, partitioned tables, child partitions, views, materialized
// views, foreign tables, columns (with pg_description, CHECKs, and ENUMs), foreign keys,
// routines/triggers, code references, FDW external links (with secrets scrubbed), and table ACLs.
func (s *Scanner) ScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.DatabaseSnapshot, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openRunner(ctx, cfg, targetDB)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()

	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	return s.scanDatabaseWithRunner(ctx, ro, cfg, targetDB, verInfo.versionNum, scanner.ScanDatabaseOptions{})
}

// AuditAndScanDatabase audits per-DB privileges and scans the database catalog over a single
// PostgreSQL read-only session to halve logins, TLS handshakes, and version queries.
func (s *Scanner) AuditAndScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string, opts scanner.ScanDatabaseOptions) (scanner.AuditReport, scanner.DatabaseSnapshot, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openRunner(ctx, cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()

	verInfo, err := s.readServerVersion(ctx, ro)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}

	report := scanner.AuditReport{
		EngineVersion:      verInfo.version,
		EngineMajorVersion: verInfo.major,
		EngineEdition:      verInfo.edition,
	}
	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, targetDB, verInfo.versionNum)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}
	report.Issues = append(report.Issues, dbIssues...)
	report.Warnings = append(report.Warnings, dbWarnings...)
	report.Status = computeAuditStatus(report.Issues)
	report.AuditedAt = s.utcNow().Format(time.RFC3339)

	scriptCfg := cfg
	scriptCfg.DefaultDB = targetDB
	report.RecommendedROScript = s.GenerateReadOnlyScript(scriptCfg, report)

	for _, iss := range report.Issues {
		if iss.Code == "MISSING_DB_CONNECT" {
			return report, scanner.DatabaseSnapshot{}, nil
		}
	}
	if report.Status == storage.AuditAmber && !opts.AllowsAmber(report) {
		return report, scanner.DatabaseSnapshot{}, nil
	}

	closeIdle := func() { closeIdleRunner(ro) }
	if err := waitBeforeStep(ctx, opts, false, closeIdle); err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}

	activity, activityOK := s.readDBFunctionStats(ctx, ro, cfg.ID, effectiveServerKey(cfg), targetDB)
	if ctx.Err() != nil {
		return report, scanner.DatabaseSnapshot{}, ctx.Err()
	}
	usageStats, usageOK := s.readDBTableUsage(ctx, ro, cfg.ID, effectiveServerKey(cfg), targetDB, verInfo.versionNum)
	if ctx.Err() != nil {
		return report, scanner.DatabaseSnapshot{}, ctx.Err()
	}

	fp, fpErr := s.readDBSchemaFingerprint(ctx, ro)
	if fpErr == nil && opts.SkipIfUnchanged && opts.PreviousFingerprint != "" && fp != "" && fp == opts.PreviousFingerprint {
		snap := scanner.DatabaseSnapshot{
			Unchanged:         true,
			SchemaFingerprint: fp,
			Activity:          activity,
			ActivityCaptured:  activityOK,
			UsageStats:        usageStats,
			UsageCaptured:     usageOK,
		}
		// D16: always refresh DB principals and permissions even when schema structure is unchanged.
		if secErr := s.scanDBSecurity(ctx, ro, cfg.ID, effectiveServerKey(cfg), targetDB, &snap); secErr != nil {
			if ctx.Err() != nil {
				return report, scanner.DatabaseSnapshot{}, ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("database security in %q skipped: %v", targetDB, secErr))
		}
		if !cfg.LowImpact {
			seenAt := s.utcNow().Format(time.RFC3339)
			dbSizeMB, dbStorage, objUpdates, szWarnings, szErr := s.readDBStorageSizing(ctx, ro, seenAt)
			if szErr != nil {
				return report, scanner.DatabaseSnapshot{}, szErr
			}
			snap.Warnings = append(snap.Warnings, szWarnings...)
			snap.DatabaseSizeMB = dbSizeMB
			snap.DatabaseStorage = dbStorage
			snap.ObjectStorageUpdates = objUpdates
		}
		return report, snap, nil
	}

	snap, err := s.scanDatabaseWithRunner(ctx, ro, cfg, targetDB, verInfo.versionNum, opts)
	if err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}
	if fpErr == nil && fp != "" {
		snap.SchemaFingerprint = fp
	}
	snap.Activity, snap.ActivityCaptured = activity, activityOK
	snap.UsageStats, snap.UsageCaptured = usageStats, usageOK
	return report, snap, nil
}

func (s *Scanner) readDBSchemaFingerprint(ctx context.Context, ro queryRunner) (string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	var (
		objCount    int64
		maxObjOID   int64
		totalAttrs  int64
		maxObjXmin  int64
		procCount   int64
		maxProcXmin int64
		conCount    int64
		maxConOID   int64
		maxConXmin  int64
		rwCount     int64
		maxRwXmin   int64
		trgCount    int64
		maxTrgOID   int64
		maxTrgXmin  int64
		enmCount    int64
		maxEnmOID   int64
	)
	if err := ro.QueryRow(qCtx, queryDBSchemaFingerprint).Scan(
		&objCount,
		&maxObjOID,
		&totalAttrs,
		&maxObjXmin,
		&procCount,
		&maxProcXmin,
		&conCount,
		&maxConOID,
		&maxConXmin,
		&rwCount,
		&maxRwXmin,
		&trgCount,
		&maxTrgOID,
		&maxTrgXmin,
		&enmCount,
		&maxEnmOID,
	); err != nil {
		return "", err
	}
	return fmt.Sprintf("pgv2:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d",
		objCount, maxObjOID, totalAttrs, maxObjXmin,
		procCount, maxProcXmin,
		conCount, maxConOID, maxConXmin,
		rwCount, maxRwXmin,
		trgCount, maxTrgOID, maxTrgXmin,
		enmCount, maxEnmOID,
	), nil
}

func closeIdleRunner(ro queryRunner) {
	if c, ok := ro.(interface{ CloseIdle() }); ok {
		c.CloseIdle()
	}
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

func (s *Scanner) scanDatabaseWithRunner(ctx context.Context, ro queryRunner, cfg scanner.ServerConfig, targetDB string, versionNum int, opts scanner.ScanDatabaseOptions) (scanner.DatabaseSnapshot, error) {
	var snap scanner.DatabaseSnapshot
	serverKey := effectiveServerKey(cfg)
	seenAt := s.utcNow().Format(time.RFC3339)
	closeIdle := func() { closeIdleRunner(ro) }

	if err := waitBeforeStep(ctx, opts, false, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	objIDs, err := s.scanDBObjects(ctx, ro, versionNum, serverKey, targetDB, seenAt, &snap)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBColumnsChecksEnums(ctx, ro, versionNum, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBForeignKeys(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, closeIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBRoutines(ctx, ro, versionNum, serverKey, targetDB, seenAt, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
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
	if err := s.scanDBForeignServers(ctx, ro, cfg.ID, serverKey, targetDB, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.LinksFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("foreign servers in %q skipped: %v", targetDB, err))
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
	if !cfg.LowImpact {
		// Attach sizing strictly after scanDBObjects computed ContentHash so consecutive scans stay 0-diff.
		if err := s.scanDBStorageSizing(ctx, ro, seenAt, &snap); err != nil {
			if ctx.Err() != nil {
				return scanner.DatabaseSnapshot{}, ctx.Err()
			}
		}
	}

	return snap, nil
}

func (s *Scanner) readDBStorageSizing(ctx context.Context, ro queryRunner, measuredAt string) (float64, *storage.DatabaseStorageInfo, []scanner.ObjectStorageUpdate, []string, error) {
	idxByKey := make(map[string]int)
	var (
		updates  []scanner.ObjectStorageUpdate
		warnings []string
	)
	sawSizes := false

	qCtx, cancel := withQueryTimeout(ctx)
	rows, err := ro.Query(qCtx, queryDBObjectSizes)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		warnings = append(warnings, fmt.Sprintf("postgres object sizes skipped: %v", err))
	} else {
		var iterErr error
		for rows.Next() {
			var (
				schemaName, tableName           string
				dataMB, indexMB, lobMB, totalMB float64
			)
			if scanErr := rows.Scan(&schemaName, &tableName, &dataMB, &indexMB, &lobMB, &totalMB); scanErr != nil {
				iterErr = scanErr
				break
			}
			sawSizes = true
			if totalMB <= 0 {
				totalMB = dataMB + indexMB + lobMB
			}
			key := objectMapKey(schemaName, tableName)
			upd := scanner.ObjectStorageUpdate{
				SchemaName: schemaName,
				ObjectName: tableName,
				Storage: storage.ObjectStorageInfo{
					TotalMB: totalMB,
					DataMB:  dataMB,
					IndexMB: indexMB,
					LobMB:   lobMB,
				},
			}
			if idx, exists := idxByKey[key]; exists {
				updates[idx] = upd
			} else {
				idxByKey[key] = len(updates)
				updates = append(updates, upd)
			}
		}
		if rErr := rows.Err(); rErr != nil && iterErr == nil {
			iterErr = rErr
		}
		rows.Close()
		cancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		// G13: discard partial object-size results when query iteration fails mid-stream.
		if iterErr != nil {
			sawSizes = false
			updates = nil
			idxByKey = make(map[string]int)
			warnings = append(warnings, fmt.Sprintf("postgres object sizes skipped: %v", iterErr))
		}
	}

	wCtx, wCancel := withQueryTimeout(ctx)
	wRows, wErr := ro.Query(wCtx, queryDBColumnAvgWidths)
	if wErr != nil {
		wCancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		warnings = append(warnings, fmt.Sprintf("postgres column widths skipped: %v", wErr))
	} else {
		var wIterErr error
		widthEntries := make(map[string]map[string]int)
		for wRows.Next() {
			var (
				schemaName, tableName, colName string
				avgWidth                       int
			)
			if scanErr := wRows.Scan(&schemaName, &tableName, &colName, &avgWidth); scanErr != nil {
				wIterErr = scanErr
				break
			}
			if avgWidth <= 0 || strings.TrimSpace(colName) == "" {
				continue
			}
			key := objectMapKey(schemaName, tableName)
			if widthEntries[key] == nil {
				widthEntries[key] = make(map[string]int)
			}
			widthEntries[key][colName] = avgWidth
		}
		if rErr := wRows.Err(); rErr != nil && wIterErr == nil {
			wIterErr = rErr
		}
		wRows.Close()
		wCancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		if wIterErr != nil {
			warnings = append(warnings, fmt.Sprintf("postgres column widths skipped: %v", wIterErr))
		} else {
			for key, cols := range widthEntries {
				idx, exists := idxByKey[key]
				if !exists {
					parts := strings.SplitN(key, "\x00", 2)
					sName, tName := "", key
					if len(parts) == 2 {
						sName, tName = parts[0], parts[1]
					}
					idx = len(updates)
					idxByKey[key] = idx
					updates = append(updates, scanner.ObjectStorageUpdate{
						SchemaName: sName,
						ObjectName: tName,
					})
				}
				if updates[idx].Storage.ColumnAvgWidth == nil {
					updates[idx].Storage.ColumnAvgWidth = make(map[string]int, len(cols))
				}
				for c, w := range cols {
					updates[idx].Storage.ColumnAvgWidth[c] = w
				}
			}
		}
	}

	if !sawSizes {
		return 0, nil, updates, warnings, nil
	}
	// queryDBObjectSizes filters relkind IN ('r','m'), so every row is a leaf table/matview (no relkind='p' double-count).
	var sumData, sumIndex, sumLob, sumTotal float64
	for _, upd := range updates {
		sumData += upd.Storage.DataMB
		sumIndex += upd.Storage.IndexMB
		sumLob += upd.Storage.LobMB
		sumTotal += upd.Storage.TotalMB
	}
	var dbSizeMB float64
	if sumTotal > 0 {
		dbSizeMB = storage.RoundStorageMB(sumTotal)
	}
	return dbSizeMB, &storage.DatabaseStorageInfo{
		DataMB:     sumData + sumLob,
		IndexMB:    sumIndex,
		MeasuredAt: measuredAt,
	}, updates, warnings, nil
}

func (s *Scanner) scanDBStorageSizing(ctx context.Context, ro queryRunner, measuredAt string, snap *scanner.DatabaseSnapshot) error {
	if len(snap.Objects) == 0 {
		return nil
	}
	_, _, updates, warnings, err := s.readDBStorageSizing(ctx, ro, measuredAt)
	if err != nil {
		return err
	}
	snap.Warnings = append(snap.Warnings, warnings...)
	objIdxByKey := make(map[string]int, len(snap.Objects))
	objIdxByID := make(map[string]int, len(snap.Objects))
	for i := range snap.Objects {
		objIdxByKey[objectMapKey(snap.Objects[i].SchemaName, snap.Objects[i].Name)] = i
		objIdxByID[snap.Objects[i].ID] = i
	}

	storageByIdx := make(map[int]storage.ObjectStorageInfo, len(updates))
	sawSizes := false
	for _, upd := range updates {
		idx, ok := objIdxByKey[objectMapKey(upd.SchemaName, upd.ObjectName)]
		if !ok {
			continue
		}
		if upd.Storage.TotalMB > 0 || upd.Storage.DataMB > 0 || upd.Storage.IndexMB > 0 || upd.Storage.LobMB > 0 {
			sawSizes = true
		}
		storageByIdx[idx] = upd.Storage
	}

	if sawSizes {
		// Roll up leaf partition sizes through all ancestor partitioned_table nodes without double-counting in DB total.
		parentRollup := make(map[int]storage.ObjectStorageInfo)
		var sumData, sumIndex, sumLob, sumTotal float64
		for idx, info := range storageByIdx {
			obj := snap.Objects[idx]
			if obj.ObjectType == "partitioned_table" {
				continue
			}
			sumData += info.DataMB
			sumIndex += info.IndexMB
			sumLob += info.LobMB
			sumTotal += info.TotalMB
			parentID := obj.ParentObjectID
			if parentID == "" {
				continue
			}
			visited := map[string]struct{}{obj.ID: {}}
			for parentID != "" {
				if _, seen := visited[parentID]; seen {
					break
				}
				visited[parentID] = struct{}{}
				pIdx, ok := objIdxByID[parentID]
				if !ok {
					break
				}
				parentObj := snap.Objects[pIdx]
				if parentObj.ObjectType == "partitioned_table" {
					acc := parentRollup[pIdx]
					acc.DataMB += info.DataMB
					acc.IndexMB += info.IndexMB
					acc.LobMB += info.LobMB
					acc.TotalMB += info.TotalMB
					parentRollup[pIdx] = acc
				}
				parentID = parentObj.ParentObjectID
			}
		}
		for pIdx, acc := range parentRollup {
			existing := storageByIdx[pIdx]
			existing.DataMB = acc.DataMB
			existing.IndexMB = acc.IndexMB
			existing.LobMB = acc.LobMB
			existing.TotalMB = acc.TotalMB
			storageByIdx[pIdx] = existing
		}
		snap.DatabaseStorage = &storage.DatabaseStorageInfo{
			DataMB:     sumData + sumLob,
			IndexMB:    sumIndex,
			MeasuredAt: measuredAt,
		}
		if sumTotal > 0 {
			snap.DatabaseSizeMB = storage.RoundStorageMB(sumTotal)
		}
	}

	for idx, info := range storageByIdx {
		snap.Objects[idx].MetadataJSON = storage.WithObjectStorage(snap.Objects[idx].MetadataJSON, info)
	}
	return nil
}

func (s *Scanner) scanDBObjects(ctx context.Context, ro queryRunner, versionNum int, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) (map[string]string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	objQuery := queryDBObjects
	if versionNum > 0 && versionNum < 100000 {
		objQuery = queryDBObjectsLegacy
	}
	rows, err := ro.Query(qCtx, objQuery)
	if err != nil {
		return nil, fmt.Errorf("scan postgres objects in %q: %w", dbName, err)
	}
	defer rows.Close()

	type pendingParent struct {
		idx          int
		parentSchema string
		parentName   string
	}
	var pendingParents []pendingParent

	objIDs := make(map[string]string)
	for rows.Next() {
		var (
			schemaName, name, relkind, parentSchema, parentName, desc, viewDef string
			rowEst                                                             int64
		)
		if err := rows.Scan(&schemaName, &name, &relkind, &parentSchema, &parentName, &rowEst, &desc, &viewDef); err != nil {
			return nil, fmt.Errorf("scan postgres object row: %w", err)
		}
		if isSystemSchema(schemaName) {
			continue
		}
		objType := mapPGObjectType(relkind)
		id := makeStableID("obj", serverKey, dbName, schemaName, name)
		objIDs[objectMapKey(schemaName, name)] = id

		metaJSON := ""
		if objType == "view" || objType == "materialized_view" {
			if vh := storage.ComputeViewDefinitionHash(viewDef); vh != "" {
				metaJSON = storage.WithViewDefinitionHash("", vh)
			}
		}

		idx := len(snap.Objects)
		snap.Objects = append(snap.Objects, storage.DBObjectRecord{
			ID:           id,
			SchemaName:   schemaName,
			Name:         name,
			ObjectType:   objType,
			RowEstimate:  rowEst,
			Description:  desc,
			MetadataJSON: metaJSON,
			ContentHash:  hashStrings(schemaName, name, objType, parentSchema, parentName, strconv.FormatInt(rowEst, 10), desc, metaJSON),
			LastSeenAt:   seenAt,
		})
		if parentSchema != "" && parentName != "" && !isSystemSchema(parentSchema) {
			pendingParents = append(pendingParents, pendingParent{
				idx:          idx,
				parentSchema: parentSchema,
				parentName:   parentName,
			})
		}

		if cleanDef := scanner.SanitizeSecrets(viewDef); cleanDef != "" {
			refs := analyzer.ParseCodeReferencesForEngine(storage.EnginePostgres, "", schemaName+"."+name, objType, cleanDef)
			appendUniqueCodeRefs(snap, serverKey, dbName, objType, "", refs)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate postgres objects: %w", err)
	}

	for _, pp := range pendingParents {
		if parentID := objIDs[objectMapKey(pp.parentSchema, pp.parentName)]; parentID != "" {
			snap.Objects[pp.idx].ParentObjectID = parentID
		}
	}
	return objIDs, nil
}

func (s *Scanner) scanDBColumnsChecksEnums(ctx context.Context, ro queryRunner, versionNum int, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	colQuery := queryDBColumns
	if versionNum > 0 && versionNum < 100000 {
		colQuery = queryDBColumnsLegacy
	}
	rows, err := ro.Query(qCtx, colQuery)
	if err != nil {
		return fmt.Errorf("scan postgres columns in %q: %w", dbName, err)
	}
	defer rows.Close()

	colIndexByKey := make(map[string]int)
	colTypeOIDs := make(map[int]uint32)
	for rows.Next() {
		var (
			schemaName, tableName, colName, dataType, defaultExpr, desc string
			ordinalPos                                                  int
			isNullable, isPK                                            bool
			typeOID                                                     uint32
		)
		if err := rows.Scan(&schemaName, &tableName, &ordinalPos, &colName, &dataType, &isNullable, &isPK, &defaultExpr, &desc, &typeOID); err != nil {
			return fmt.Errorf("scan postgres column row: %w", err)
		}
		if isSystemSchema(schemaName) {
			continue
		}
		objID, ok := objIDs[objectMapKey(schemaName, tableName)]
		if !ok || objID == "" {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("column %s.%s.%s skipped: parent object not found in catalog", schemaName, tableName, colName))
			continue
		}
		idx := len(snap.Columns)
		snap.Columns = append(snap.Columns, storage.ColumnRecord{
			ID:          makeStableID("col", serverKey, dbName, schemaName, tableName, colName),
			ObjectID:    objID,
			OrdinalPos:  ordinalPos,
			Name:        colName,
			DataType:    dataType,
			IsNullable:  isNullable,
			IsPK:        isPK,
			DefaultExpr: defaultExpr,
			Description: desc,
		})
		colIndexByKey[columnMapKey(schemaName, tableName, colName)] = idx
		colTypeOIDs[idx] = typeOID
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate postgres columns: %w", err)
	}

	if err := s.attachCheckConstraints(ctx, ro, dbName, colIndexByKey, snap); err != nil {
		return err
	}
	if err := s.attachEnumValues(ctx, ro, dbName, colTypeOIDs, snap); err != nil {
		return err
	}
	return nil
}

func (s *Scanner) attachCheckConstraints(ctx context.Context, ro queryRunner, dbName string, colIndexByKey map[string]int, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDBCheckConstraints)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints in %q skipped: %v", dbName, err))
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var schemaName, tableName, colName, constraintName, def string
		if err := rows.Scan(&schemaName, &tableName, &colName, &constraintName, &def); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.ConstraintsFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraint row in %q skipped: %v", dbName, err))
			return nil
		}
		if isSystemSchema(schemaName) || colName == "" || def == "" {
			continue
		}
		if idx, ok := colIndexByKey[columnMapKey(schemaName, tableName, colName)]; ok {
			appendColumnConstraint(&snap.Columns[idx], def)
		}
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints iteration in %q skipped: %v", dbName, err))
	}
	return nil
}

func (s *Scanner) attachEnumValues(ctx context.Context, ro queryRunner, dbName string, colTypeOIDs map[int]uint32, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDBEnumValues)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("enum values in %q skipped: %v", dbName, err))
		return nil
	}
	defer rows.Close()

	enumsByType := make(map[uint32][]string)
	for rows.Next() {
		var (
			typeOID             uint32
			typeName, enumLabel string
		)
		if err := rows.Scan(&typeOID, &typeName, &enumLabel); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.ConstraintsFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("enum value row in %q skipped: %v", dbName, err))
			return nil
		}
		enumsByType[typeOID] = append(enumsByType[typeOID], "'"+strings.ReplaceAll(enumLabel, "'", "''")+"'")
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("enum values iteration in %q skipped: %v", dbName, err))
		return nil
	}

	for idx, typeOID := range colTypeOIDs {
		if labels := enumsByType[typeOID]; len(labels) > 0 {
			appendColumnConstraint(&snap.Columns[idx], "ENUM("+strings.Join(labels, ", ")+")")
		}
	}
	return nil
}

func appendColumnConstraint(col *storage.ColumnRecord, expr string) {
	if col.CheckOrEnumValues == "" {
		col.CheckOrEnumValues = expr
		return
	}
	col.CheckOrEnumValues += "; " + expr
}

func (s *Scanner) scanDBForeignKeys(ctx context.Context, ro queryRunner, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDBForeignKeys)
	if err != nil {
		return fmt.Errorf("scan postgres foreign keys in %q: %w", dbName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var constraintName, srcSchema, srcTable, srcCol, dstSchema, dstTable, dstCol string
		if err := rows.Scan(&constraintName, &srcSchema, &srcTable, &srcCol, &dstSchema, &dstTable, &dstCol); err != nil {
			return fmt.Errorf("scan postgres foreign key row: %w", err)
		}
		if isSystemSchema(srcSchema) || isSystemSchema(dstSchema) {
			continue
		}
		srcID, srcOK := objIDs[objectMapKey(srcSchema, srcTable)]
		dstID, dstOK := objIDs[objectMapKey(dstSchema, dstTable)]
		if !srcOK || srcID == "" || !dstOK || dstID == "" {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("foreign key %s (%s.%s -> %s.%s) skipped: referenced object not found in catalog", constraintName, srcSchema, srcTable, dstSchema, dstTable))
			continue
		}
		snap.ForeignKeys = append(snap.ForeignKeys, storage.ForeignKeyRecord{
			ID:             makeStableID("fk", serverKey, dbName, constraintName, srcSchema, srcTable, srcCol, dstSchema, dstTable, dstCol),
			ConstraintName: constraintName,
			SrcObjectID:    srcID,
			SrcColumn:      srcCol,
			DstObjectID:    dstID,
			DstColumn:      dstCol,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDBRoutines(ctx context.Context, ro queryRunner, versionNum int, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rtQuery := queryDBRoutines
	if versionNum > 0 && versionNum < 110000 {
		rtQuery = queryDBRoutinesLegacy
	}
	rows, err := ro.Query(qCtx, rtQuery)
	if err != nil {
		return fmt.Errorf("scan postgres routines in %q: %w", dbName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var schemaName, name, rType, sig, desc, def string
		if err := rows.Scan(&schemaName, &name, &rType, &sig, &desc, &def); err != nil {
			return fmt.Errorf("scan postgres routine row: %w", err)
		}
		if isSystemSchema(schemaName) {
			continue
		}
		cleanDef := scanner.SanitizeSecrets(def)
		formattedSig := sig
		if formattedSig != "" && !strings.HasPrefix(formattedSig, "(") {
			formattedSig = "(" + formattedSig + ")"
		}
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          makeStableID("rt", serverKey, dbName, schemaName, name, rType, formattedSig),
			SchemaName:  schemaName,
			Name:        name,
			RoutineType: rType,
			Signature:   formattedSig,
			Description: desc,
			Definition:  cleanDef,
			ContentHash: hashStrings(schemaName, name, rType, formattedSig, cleanDef, desc),
			LastSeenAt:  seenAt,
		})
		if cleanDef != "" {
			parseText := unwrapPGRoutineBody(cleanDef)
			refs := analyzer.ParseCodeReferencesForEngine(storage.EnginePostgres, "", schemaName+"."+name, rType, parseText)
			appendUniqueCodeRefs(snap, serverKey, dbName, rType, formattedSig, refs)
		}
	}
	return rows.Err()
}

func (s *Scanner) scanDBTriggers(ctx context.Context, ro queryRunner, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.Query(qCtx, queryDBTriggers)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var schemaName, tableName, triggerName, desc, def string
		if err := rows.Scan(&schemaName, &tableName, &triggerName, &desc, &def); err != nil {
			return err
		}
		if isSystemSchema(schemaName) {
			continue
		}
		cleanDef := scanner.SanitizeSecrets(def)
		fullName := tableName + "." + triggerName
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          makeStableID("trg", serverKey, dbName, schemaName, tableName, triggerName),
			SchemaName:  schemaName,
			Name:        fullName,
			RoutineType: "trigger",
			Description: desc,
			Definition:  cleanDef,
			ContentHash: hashStrings(schemaName, fullName, "trigger", cleanDef, desc),
			LastSeenAt:  seenAt,
		})
	}
	return rows.Err()
}

func appendUniqueCodeRefs(snap *scanner.DatabaseSnapshot, serverKey, dbName, sourceType, signature string, refs []storage.CodeReferenceRecord) {
	if len(refs) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(snap.CodeReferences)+len(refs))
	for _, existing := range snap.CodeReferences {
		seen[existing.ID] = struct{}{}
	}
	for _, ref := range refs {
		ref.ID = makeStableID("ref", serverKey, dbName, sourceType, signature, ref.ID)
		if _, dup := seen[ref.ID]; dup {
			continue
		}
		seen[ref.ID] = struct{}{}
		snap.CodeReferences = append(snap.CodeReferences, ref)
	}
}

func mapPGObjectType(relkind string) string {
	switch strings.ToLower(strings.TrimSpace(relkind)) {
	case "r":
		return "table"
	case "p":
		return "partitioned_table"
	case "v":
		return "view"
	case "m":
		return "materialized_view"
	case "f":
		return "foreign_table"
	case "s":
		return "sequence"
	default:
		return "table"
	}
}

// unwrapPGRoutineBody extracts the SQL/PLpgSQL body from a pg_get_functiondef
// dollar-quoted block (e.g. AS $function$ ... $function$) so analyzer.ParseCodeReferences
// inspects statements inside the routine rather than skipping the outer dollar-quote literal.
func unwrapPGRoutineBody(def string) string {
	upper := strings.ToUpper(def)
	searchFrom := 0
	for {
		idx := strings.Index(upper[searchFrom:], "AS")
		if idx < 0 {
			return def
		}
		pos := searchFrom + idx
		if (pos == 0 || !isIdentBytePG(def[pos-1])) && pos+2 < len(def) && isSpaceBytePG(def[pos+2]) {
			j := pos + 2
			for j < len(def) && isSpaceBytePG(def[j]) {
				j++
			}
			if j < len(def) && def[j] == '$' {
				if tag, ok := parsePGDollarTag(def[j:]); ok {
					bodyStart := j + len(tag)
					if endRel := strings.Index(def[bodyStart:], tag); endRel >= 0 {
						return def[bodyStart : bodyStart+endRel]
					}
				}
			}
		}
		searchFrom = pos + 2
	}
}

func parsePGDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !((s[1] >= 'a' && s[1] <= 'z') || (s[1] >= 'A' && s[1] <= 'Z') || s[1] == '_') {
		return "", false
	}
	for i := 2; i < len(s); i++ {
		if s[i] == '$' {
			return s[:i+1], true
		}
		if !isIdentBytePG(s[i]) {
			return "", false
		}
	}
	return "", false
}

func isSpaceBytePG(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func isIdentBytePG(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}
