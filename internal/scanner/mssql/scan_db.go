package mssql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ScanDatabase extracts tables, views, synonyms, columns (with MS_Description and CHECKs),
// foreign keys, routines, code references, and database-level principals/permissions.
func (s *Scanner) ScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.DatabaseSnapshot, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()
	return s.scanDatabaseWithDB(ctx, ro, cfg, targetDB, scanner.ScanDatabaseOptions{})
}

// AuditAndScanDatabase audits per-DB privileges, checks the optional schema fingerprint,
// and scans the database catalog over a single read-only SQL Server session.
func (s *Scanner) AuditAndScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string, opts scanner.ScanDatabaseOptions) (scanner.AuditReport, scanner.DatabaseSnapshot, error) {
	targetDB := effectiveDBName(dbName)
	ro, err := s.openReadOnly(cfg, targetDB)
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}
	defer ro.Close()

	var report scanner.AuditReport
	err = s.retryTransient(ctx, func(attempt int) error {
		timeout := defaultQueryTimeout
		if attempt > 0 {
			timeout = 2 * defaultQueryTimeout
		}
		rep, _, readErr := s.readServerVersionWithTimeout(ctx, ro, timeout)
		if readErr != nil {
			return readErr
		}
		report = rep
		return nil
	})
	if err != nil {
		return scanner.AuditReport{}, scanner.DatabaseSnapshot{}, err
	}
	dbIssues, dbWarnings, err := s.auditDBPrivileges(ctx, ro, targetDB)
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

	if err := waitBeforeStep(ctx, opts, false, ro.CloseIdle); err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}

	fp, maxModify, fpErr := s.readDBSchemaFingerprint(ctx, ro)
	ddlModifiedAt := normalizeMSSQLTimestamp(maxModify)
	dbDDLUsage := func() []storage.ObjectUsageStatRecord {
		if ddlModifiedAt == "" {
			return nil
		}
		return []storage.ObjectUsageStatRecord{{
			ID:               makeStableID("usgdb", effectiveServerKey(cfg), strings.ToLower(targetDB)),
			ServerID:         cfg.ID,
			Scope:            "database",
			DatabaseName:     targetDB,
			DDLModifiedAt:    ddlModifiedAt,
			CapturedAt:       s.utcNow().Format(time.RFC3339),
			PreserveCounters: true,
		}}
	}
	if fpErr == nil && opts.SkipIfUnchanged && opts.PreviousFingerprint != "" && fp != "" && fp == opts.PreviousFingerprint {
		usage := dbDDLUsage()
		snap := scanner.DatabaseSnapshot{
			Unchanged:         true,
			SchemaFingerprint: fp,
			UsageStats:        usage,
			UsageCaptured:     len(usage) > 0,
		}
		// D16: always refresh DB principals, role memberships, and permissions even when schema structure is unchanged.
		s.scanDBSecuritySection(ctx, ro, cfg.ID, effectiveServerKey(cfg), targetDB, &snap)
		if !cfg.LowImpact {
			now := s.utcNow().Format(time.RFC3339)
			dbSizeMB, dbStorage, objUpdates, szWarnings, szErr := s.readDBStorageSizing(ctx, ro, now)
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

	snap, err := s.scanDatabaseWithDB(ctx, ro, cfg, targetDB, opts)
	if err != nil {
		return report, scanner.DatabaseSnapshot{}, err
	}
	if fpErr == nil && fp != "" {
		snap.SchemaFingerprint = fp
	}
	if usage := dbDDLUsage(); len(usage) > 0 {
		snap.UsageStats = append(snap.UsageStats, usage...)
		snap.UsageCaptured = true
	}
	return report, snap, nil
}

func normalizeMSSQLTimestamp(raw string) string {
	ts := strings.TrimSpace(raw)
	if ts == "" {
		return ""
	}
	if _, err := time.Parse(time.RFC3339Nano, ts); err == nil {
		return ts
	}
	if _, err := time.Parse(time.RFC3339, ts); err == nil {
		return ts
	}
	ts = strings.ReplaceAll(ts, "T", " ")
	if len(ts) > 19 {
		ts = ts[:19]
	}
	return ts
}

func (s *Scanner) readDBSchemaFingerprint(ctx context.Context, ro *scanner.ReadOnlyDB) (string, string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	var (
		objCount  int
		maxModify string
	)
	if err := ro.QueryRowContext(qCtx, queryDBSchemaFingerprint).Scan(&objCount, &maxModify); err != nil {
		return "", "", err
	}
	trimmed := strings.TrimSpace(maxModify)
	return fmt.Sprintf("v2:%d:%s", objCount, trimmed), trimmed, nil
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

func (s *Scanner) scanDatabaseWithDB(ctx context.Context, ro *scanner.ReadOnlyDB, cfg scanner.ServerConfig, targetDB string, opts scanner.ScanDatabaseOptions) (scanner.DatabaseSnapshot, error) {
	var snap scanner.DatabaseSnapshot
	serverKey := effectiveServerKey(cfg)
	now := s.utcNow().Format(time.RFC3339)

	if err := waitBeforeStep(ctx, opts, false, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	objIDs, err := s.scanDBObjects(ctx, ro, serverKey, targetDB, now, &snap)
	if err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBColumnsAndChecks(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBForeignKeys(ctx, ro, serverKey, targetDB, objIDs, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBRoutinesAndParams(ctx, ro, serverKey, targetDB, now, &snap); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := waitBeforeStep(ctx, opts, true, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	if err := s.scanDBSynonyms(ctx, ro, cfg.ID, serverKey, targetDB, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.LinksFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("synonyms skipped: %v", err))
	}

	if err := waitBeforeStep(ctx, opts, true, ro.CloseIdle); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	dbPrincipalMap := make(map[int]string)
	if err := s.scanDBPrincipals(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("database principals skipped: %v", err))
	} else {
		if err := s.scanDBRoleMembers(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
			if ctx.Err() != nil {
				return scanner.DatabaseSnapshot{}, ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("database role memberships skipped: %v", err))
		}
		if err := s.scanDBPermissions(ctx, ro, cfg.ID, serverKey, targetDB, &snap, dbPrincipalMap); err != nil {
			if ctx.Err() != nil {
				return scanner.DatabaseSnapshot{}, ctx.Err()
			}
			snap.SecurityFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("database permissions skipped: %v", err))
		}
	}

	if err := s.scanDBTableDDLDates(ctx, ro, cfg.ID, serverKey, targetDB, now, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
	}
	// Attach sizing strictly after scanDBObjects computed ContentHash so consecutive scans stay 0-diff.
	if err := s.scanDBStorageSizing(ctx, ro, now, &snap); err != nil {
		if ctx.Err() != nil {
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
	}

	return snap, nil
}

func (s *Scanner) readDBStorageSizing(ctx context.Context, ro *scanner.ReadOnlyDB, measuredAt string) (float64, *storage.DatabaseStorageInfo, []scanner.ObjectStorageUpdate, []string, error) {
	var (
		sumDataMB   float64
		sumIndexMB  float64
		sumLobMB    float64
		sumUnusedMB float64
		sawObjects  bool
		updates     []scanner.ObjectStorageUpdate
		warnings    []string
	)

	qCtx, cancel := withQueryTimeout(ctx)
	rows, err := ro.QueryContext(qCtx, queryDBObjectSizes)
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		warnings = append(warnings, fmt.Sprintf("mssql object sizes skipped: %v", err))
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
			sawObjects = true
			usedSum := dataMB + indexMB + lobMB
			if totalMB <= 0 {
				totalMB = usedSum
			}
			unusedMB := totalMB - usedSum
			if unusedMB < 0 {
				unusedMB = 0
			}
			updates = append(updates, scanner.ObjectStorageUpdate{
				SchemaName: schemaName,
				ObjectName: tableName,
				Storage: storage.ObjectStorageInfo{
					TotalMB:    totalMB,
					DataMB:     dataMB,
					IndexMB:    indexMB,
					LobMB:      lobMB,
					DataFreeMB: unusedMB,
				},
			})
			sumDataMB += dataMB
			sumIndexMB += indexMB
			sumLobMB += lobMB
			sumUnusedMB += unusedMB
		}
		if rErr := rows.Err(); rErr != nil && iterErr == nil {
			iterErr = rErr
		}
		rows.Close()
		cancel()
		if ctx.Err() != nil {
			return 0, nil, nil, nil, ctx.Err()
		}
		// G13: discard partial object-size sums and file breakdown when query iteration fails mid-stream.
		if iterErr != nil {
			warnings = append(warnings, fmt.Sprintf("mssql object sizes skipped: %v", iterErr))
			return 0, nil, nil, warnings, nil
		}
	}

	var allocDataMB, usedDataMB, logMB float64
	sawFiles := false
	fCtx, fCancel := withQueryTimeout(ctx)
	if fErr := ro.QueryRowContext(fCtx, queryDBFileSizes).Scan(&allocDataMB, &usedDataMB, &logMB); fErr == nil && (allocDataMB > 0 || logMB > 0) {
		sawFiles = true
	}
	fCancel()
	if ctx.Err() != nil {
		return 0, nil, nil, nil, ctx.Err()
	}

	if sawFiles {
		if usedDataMB > allocDataMB {
			usedDataMB = allocDataMB
		}
		if usedDataMB < 0 {
			usedDataMB = 0
		}
		dataFreeMB := allocDataMB - usedDataMB
		indexMB := sumIndexMB
		if indexMB > usedDataMB {
			indexMB = usedDataMB
		}
		dataMB := usedDataMB - indexMB
		return storage.RoundStorageMB(allocDataMB + logMB), &storage.DatabaseStorageInfo{
			DataMB:     dataMB,
			IndexMB:    indexMB,
			LogMB:      logMB,
			DataFreeMB: dataFreeMB,
			MeasuredAt: measuredAt,
		}, updates, warnings, nil
	}
	if sawObjects {
		return 0, &storage.DatabaseStorageInfo{
			DataMB:     sumDataMB + sumLobMB,
			IndexMB:    sumIndexMB,
			DataFreeMB: sumUnusedMB,
			MeasuredAt: measuredAt,
		}, updates, warnings, nil
	}
	return 0, nil, updates, warnings, nil
}

func (s *Scanner) scanDBStorageSizing(ctx context.Context, ro *scanner.ReadOnlyDB, measuredAt string, snap *scanner.DatabaseSnapshot) error {
	dbSizeMB, dbStorage, updates, warnings, err := s.readDBStorageSizing(ctx, ro, measuredAt)
	if err != nil {
		return err
	}
	snap.Warnings = append(snap.Warnings, warnings...)
	objIdxByKey := make(map[string]int, len(snap.Objects))
	for i := range snap.Objects {
		objIdxByKey[objectMapKey(snap.Objects[i].SchemaName, snap.Objects[i].Name)] = i
	}
	for _, upd := range updates {
		idx, ok := objIdxByKey[objectMapKey(upd.SchemaName, upd.ObjectName)]
		if !ok {
			continue
		}
		snap.Objects[idx].MetadataJSON = storage.WithObjectStorage(snap.Objects[idx].MetadataJSON, upd.Storage)
	}
	if dbSizeMB > 0 {
		snap.DatabaseSizeMB = dbSizeMB
	}
	if dbStorage != nil {
		snap.DatabaseStorage = dbStorage
	}
	return nil
}

func (s *Scanner) scanDBTableDDLDates(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName, capturedAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()
	rows, err := ro.QueryContext(qCtx, queryDBTableDDLDates)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var schemaName, objName, createdAt, modifiedAt string
		if err := rows.Scan(&schemaName, &objName, &createdAt, &modifiedAt); err != nil {
			return err
		}
		schemaName = strings.TrimSpace(schemaName)
		objName = strings.TrimSpace(objName)
		if objName == "" {
			continue
		}
		snap.UsageStats = append(snap.UsageStats, storage.ObjectUsageStatRecord{
			ID:               makeStableID("usgtbl", serverKey, strings.ToLower(dbName), strings.ToLower(schemaName), strings.ToLower(objName)),
			ServerID:         serverID,
			Scope:            "table",
			DatabaseName:     dbName,
			SchemaName:       schemaName,
			ObjectName:       objName,
			CreatedAt:        strings.TrimSpace(createdAt),
			DDLModifiedAt:    strings.TrimSpace(modifiedAt),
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

func (s *Scanner) scanDBObjects(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) (map[string]string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBObjects)
	if err != nil {
		return nil, fmt.Errorf("scan mssql objects in %q: %w", dbName, err)
	}
	defer rows.Close()

	objIDs := make(map[string]string)
	for rows.Next() {
		var (
			schemaName, name, typeCode, desc, viewDef string
			rowEst                                    int64
			isEncrypted                               bool
		)
		if err := rows.Scan(&schemaName, &name, &typeCode, &rowEst, &desc, &isEncrypted, &viewDef); err != nil {
			return nil, fmt.Errorf("scan mssql object row: %w", err)
		}
		id := makeStableID("obj", serverKey, dbName, schemaName, name)
		objIDs[objectMapKey(schemaName, name)] = id
		objType := mapMSSQLObjectType(typeCode)
		metaJSON := ""
		if objType == "view" && !isEncrypted {
			if vh := storage.ComputeViewDefinitionHash(viewDef); vh != "" {
				metaJSON = storage.WithViewDefinitionHash("", vh)
			}
		}
		snap.Objects = append(snap.Objects, storage.DBObjectRecord{
			ID:           id,
			SchemaName:   schemaName,
			Name:         name,
			ObjectType:   objType,
			RowEstimate:  rowEst,
			Description:  desc,
			IsEncrypted:  isEncrypted,
			MetadataJSON: metaJSON,
			ContentHash:  hashStrings(schemaName, name, objType, strconv.FormatInt(rowEst, 10), desc, strconv.FormatBool(isEncrypted), metaJSON),
			LastSeenAt:   seenAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mssql objects: %w", err)
	}
	return objIDs, nil
}

func (s *Scanner) scanDBColumnsAndChecks(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBColumns)
	if err != nil {
		return fmt.Errorf("scan mssql columns in %q: %w", dbName, err)
	}
	defer rows.Close()

	colIndexByKey := make(map[string]int)
	for rows.Next() {
		var (
			schemaName, tableName, colName, dataType, defaultExpr, desc string
			ordinalPos, maxLen, precision, scale                        int
			isNullable, isPK                                            bool
		)
		if err := rows.Scan(&schemaName, &tableName, &ordinalPos, &colName, &dataType, &maxLen, &precision, &scale, &isNullable, &isPK, &defaultExpr, &desc); err != nil {
			return fmt.Errorf("scan mssql column row: %w", err)
		}
		objID, ok := objIDs[objectMapKey(schemaName, tableName)]
		if !ok || objID == "" {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("column %s.%s.%s skipped: parent object not found in catalog", schemaName, tableName, colName))
			continue
		}
		colID := makeStableID("col", serverKey, dbName, schemaName, tableName, colName)
		idx := len(snap.Columns)
		snap.Columns = append(snap.Columns, storage.ColumnRecord{
			ID:          colID,
			ObjectID:    objID,
			OrdinalPos:  ordinalPos,
			Name:        colName,
			DataType:    formatMSSQLType(dataType, maxLen, precision, scale),
			IsNullable:  isNullable,
			IsPK:        isPK,
			DefaultExpr: defaultExpr,
			Description: desc,
		})
		colIndexByKey[columnMapKey(schemaName, tableName, colName)] = idx
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate mssql columns: %w", err)
	}

	ccCtx, ccCancel := withQueryTimeout(ctx)
	defer ccCancel()
	ccRows, err := ro.QueryContext(ccCtx, queryDBCheckConstraints)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints in %q skipped: %v", dbName, err))
		return nil
	}
	defer ccRows.Close()

	for ccRows.Next() {
		var schemaName, tableName, colName, constraintName, def string
		if err := ccRows.Scan(&schemaName, &tableName, &colName, &constraintName, &def); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.ConstraintsFailed = true
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraint row in %q skipped: %v", dbName, err))
			return nil
		}
		if colName == "" || def == "" {
			continue
		}
		if idx, ok := colIndexByKey[columnMapKey(schemaName, tableName, colName)]; ok {
			existing := snap.Columns[idx].CheckOrEnumValues
			if existing == "" {
				snap.Columns[idx].CheckOrEnumValues = def
			} else {
				snap.Columns[idx].CheckOrEnumValues = existing + "; " + def
			}
		}
	}
	if err := ccRows.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.ConstraintsFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("check constraints iteration in %q skipped: %v", dbName, err))
	}
	return nil
}

func (s *Scanner) scanDBForeignKeys(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName string, objIDs map[string]string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBForeignKeys)
	if err != nil {
		return fmt.Errorf("scan mssql foreign keys in %q: %w", dbName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var constraintName, srcSchema, srcTable, srcCol, dstSchema, dstTable, dstCol string
		if err := rows.Scan(&constraintName, &srcSchema, &srcTable, &srcCol, &dstSchema, &dstTable, &dstCol); err != nil {
			return fmt.Errorf("scan mssql foreign key row: %w", err)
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

func (s *Scanner) scanDBRoutinesAndParams(ctx context.Context, ro *scanner.ReadOnlyDB, serverKey, dbName, seenAt string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBRoutines)
	if err != nil {
		return fmt.Errorf("scan mssql routines in %q: %w", dbName, err)
	}
	defer rows.Close()

	routineIdxByKey := make(map[string]int)
	for rows.Next() {
		var (
			schemaName, name, typeCode, desc string
			def                              sql.NullString
			parentSchema, parentTable        string
			isInsteadOf                      bool
			hasIns, hasUpd, hasDel           int
		)
		if err := rows.Scan(&schemaName, &name, &typeCode, &def, &desc, &parentSchema, &parentTable, &isInsteadOf, &hasIns, &hasUpd, &hasDel); err != nil {
			return fmt.Errorf("scan mssql routine row: %w", err)
		}
		rType := mapMSSQLRoutineType(typeCode)
		isEncrypted := !def.Valid
		cleanDef := ""
		if def.Valid {
			cleanDef = scanner.SanitizeSecrets(def.String)
		}
		sig := ""
		if rType == "trigger" && strings.TrimSpace(parentTable) != "" {
			sig = formatMSSQLTriggerSignature(parentSchema, parentTable, isInsteadOf, hasIns > 0, hasUpd > 0, hasDel > 0)
		}
		rtID := makeStableID("rt", serverKey, dbName, schemaName, name, rType)
		idx := len(snap.Routines)
		snap.Routines = append(snap.Routines, storage.RoutineRecord{
			ID:          rtID,
			SchemaName:  schemaName,
			Name:        name,
			RoutineType: rType,
			Signature:   sig,
			Description: desc,
			Definition:  cleanDef,
			IsEncrypted: isEncrypted,
			ContentHash: hashStrings(schemaName, name, rType, sig, cleanDef, desc, strconv.FormatBool(isEncrypted)),
			LastSeenAt:  seenAt,
		})
		routineIdxByKey[objectMapKey(schemaName, name)] = idx

		if cleanDef != "" {
			refs := analyzer.ParseCodeReferencesForEngine(storage.EngineMSSQL, "", schemaName+"."+name, rType, cleanDef)
			for i := range refs {
				refs[i].ID = makeStableID("ref", serverKey, dbName, refs[i].ID)
			}
			snap.CodeReferences = append(snap.CodeReferences, refs...)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate mssql routines: %w", err)
	}

	pCtx, pCancel := withQueryTimeout(ctx)
	defer pCancel()
	pRows, err := ro.QueryContext(pCtx, queryDBParameters)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine parameters in %q skipped: %v", dbName, err))
		return nil
	}
	defer pRows.Close()

	paramsByRoutine := make(map[string][]string)
	for pRows.Next() {
		var (
			schemaName, routineName, paramName, dataType string
			maxLen, precision, scale                     int
			isOutput                                     bool
		)
		if err := pRows.Scan(&schemaName, &routineName, &paramName, &dataType, &maxLen, &precision, &scale, &isOutput); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine parameter row in %q skipped: %v", dbName, err))
			return nil
		}
		if paramName == "" {
			continue
		}
		formatted := paramName + " " + formatMSSQLType(dataType, maxLen, precision, scale)
		if isOutput {
			formatted += " OUTPUT"
		}
		k := objectMapKey(schemaName, routineName)
		paramsByRoutine[k] = append(paramsByRoutine[k], formatted)
	}
	if err := pRows.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("routine parameters iteration in %q skipped: %v", dbName, err))
		return nil
	}
	for k, params := range paramsByRoutine {
		if idx, ok := routineIdxByKey[k]; ok {
			snap.Routines[idx].Signature = "(" + strings.Join(params, ", ") + ")"
		}
	}
	return nil
}

func formatMSSQLTriggerSignature(parentSchema, parentTable string, isInsteadOf, hasIns, hasUpd, hasDel bool) string {
	parentTable = strings.TrimSpace(parentTable)
	if parentTable == "" {
		return ""
	}
	target := quoteTSQLIdent(parentTable)
	if ps := strings.TrimSpace(parentSchema); ps != "" {
		target = quoteTSQLIdent(ps) + "." + target
	}
	timing := "AFTER"
	if isInsteadOf {
		timing = "INSTEAD OF"
	}
	var evs []string
	if hasIns {
		evs = append(evs, "INSERT")
	}
	if hasUpd {
		evs = append(evs, "UPDATE")
	}
	if hasDel {
		evs = append(evs, "DELETE")
	}
	if len(evs) == 0 {
		return fmt.Sprintf("ON %s %s", target, timing)
	}
	return fmt.Sprintf("ON %s %s %s", target, timing, strings.Join(evs, ", "))
}

func (s *Scanner) scanDBSynonyms(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDBSynonyms)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var schemaName, name, baseObj string
		if err := rows.Scan(&schemaName, &name, &baseObj); err != nil {
			return err
		}
		targetHost, targetDB := parseSynonymTarget(baseObj)
		snap.ExternalLinks = append(snap.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("syn", serverKey, dbName, schemaName, name),
			SourceServerID: serverID,
			LinkType:       "synonym",
			Name:           schemaName + "." + name,
			TargetRaw:      baseObj,
			TargetHost:     targetHost,
			TargetDB:       targetDB,
		})
	}
	return rows.Err()
}

func marshalSIDMetadata(sidHex string) string {
	b, _ := json.Marshal(struct {
		SID string `json:"sid"`
	}{SID: strings.TrimSpace(sidHex)})
	return string(b)
}

func (s *Scanner) scanDBSecuritySection(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot) {
	principalMap := make(map[int]string)
	if err := s.scanDBPrincipals(ctx, ro, serverID, serverKey, dbName, snap, principalMap); err != nil {
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("db principals skipped: %v", err))
		return
	}
	if err := s.scanDBRoleMembers(ctx, ro, serverID, serverKey, dbName, snap, principalMap); err != nil {
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("db role memberships skipped: %v", err))
	}
	if err := s.scanDBPermissions(ctx, ro, serverID, serverKey, dbName, snap, principalMap); err != nil {
		snap.SecurityFailed = true
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("db permissions skipped: %v", err))
	}
}

func (s *Scanner) scanDBPrincipals(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	var (
		collected   []storage.PrincipalRecord
		collectedID map[int]string
	)
	err := s.retryTransient(ctx, func(_ int) error {
		qCtx, cancel := withQueryTimeout(ctx)
		defer cancel()

		rows, err := ro.QueryContext(qCtx, queryDBPrincipals)
		if err != nil {
			return err
		}
		defer rows.Close()

		localRows := make([]storage.PrincipalRecord, 0)
		localMap := make(map[int]string)
		for rows.Next() {
			var (
				pid                    int
				name, typeDesc, sidHex string
			)
			if err := rows.Scan(&pid, &name, &typeDesc, &sidHex); err != nil {
				return err
			}
			id := makeStableID("dprin", serverKey, dbName, strconv.Itoa(pid), name)
			localMap[pid] = id
			localRows = append(localRows, storage.PrincipalRecord{
				ID:                    id,
				ServerID:              serverID,
				Name:                  name,
				PrincipalType:         typeDesc,
				IsSuperuserOrSysadmin: strings.EqualFold(name, "dbo") || strings.EqualFold(name, "db_owner"),
				MetadataJSON:          marshalSIDMetadata(sidHex),
			})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		collected = localRows
		collectedID = localMap
		return nil
	})
	if err != nil {
		return err
	}
	for pid, id := range collectedID {
		principalMap[pid] = id
	}
	snap.Principals = append(snap.Principals, collected...)
	return nil
}

func (s *Scanner) scanDBRoleMembers(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	var collected []storage.MembershipRecord
	err := s.retryTransient(ctx, func(_ int) error {
		qCtx, cancel := withQueryTimeout(ctx)
		defer cancel()

		rows, err := ro.QueryContext(qCtx, queryDBRoleMembers)
		if err != nil {
			return err
		}
		defer rows.Close()

		seen := make(map[string]struct{})
		localRows := make([]storage.MembershipRecord, 0)
		for rows.Next() {
			var memberPID, rolePID int
			if err := rows.Scan(&memberPID, &rolePID); err != nil {
				return err
			}
			memberID := principalMap[memberPID]
			roleID := principalMap[rolePID]
			if memberID == "" || roleID == "" {
				continue
			}
			id := makeStableID("dmem", serverKey, dbName, memberID, roleID)
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			localRows = append(localRows, storage.MembershipRecord{
				ID:                id,
				ServerID:          serverID,
				MemberPrincipalID: memberID,
				RolePrincipalID:   roleID,
			})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		collected = localRows
		return nil
	})
	if err != nil {
		return err
	}
	snap.Memberships = append(snap.Memberships, collected...)
	return nil
}

func (s *Scanner) scanDBPermissions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, dbName string, snap *scanner.DatabaseSnapshot, principalMap map[int]string) error {
	var collected []storage.PermissionRecord
	err := s.retryTransient(ctx, func(_ int) error {
		qCtx, cancel := withQueryTimeout(ctx)
		defer cancel()

		rows, err := ro.QueryContext(qCtx, queryDBPermissions)
		if err != nil {
			return err
		}
		defer rows.Close()

		seen := make(map[string]struct{})
		localRows := make([]storage.PermissionRecord, 0)
		for rows.Next() {
			var (
				granteePID                              int
				classDesc, objName, permName, stateDesc string
			)
			if err := rows.Scan(&granteePID, &classDesc, &objName, &permName, &stateDesc); err != nil {
				return err
			}
			granteeID := principalMap[granteePID]
			if granteeID == "" {
				continue
			}
			id := makeStableID("dperm", serverKey, dbName, granteeID, classDesc, objName, permName, stateDesc)
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			localRows = append(localRows, storage.PermissionRecord{
				ID:             id,
				ServerID:       serverID,
				PrincipalID:    granteeID,
				ScopeType:      classDesc,
				ObjectName:     objName,
				PermissionName: permName,
				State:          stateDesc,
			})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		collected = localRows
		return nil
	})
	if err != nil {
		return err
	}
	snap.Permissions = append(snap.Permissions, collected...)
	return nil
}
