package mssql

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ListDatabases enumerates all databases on the server, marking offline or inaccessible ones
// with Accessible = false without failing the scan.
func (s *Scanner) ListDatabases(ctx context.Context, cfg scanner.ServerConfig) ([]scanner.DatabaseInfo, error) {
	ro, err := s.openReadOnly(cfg, cfg.DefaultDB)
	if err != nil {
		return nil, err
	}
	defer ro.Close()
	dbs, _, err := s.listDatabasesWithWarnings(ctx, ro)
	return dbs, err
}

func (s *Scanner) listDatabasesWithWarnings(ctx context.Context, ro *scanner.ReadOnlyDB) ([]scanner.DatabaseInfo, []string, error) {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDatabases)
	if err != nil {
		return nil, nil, fmt.Errorf("list mssql databases: %w", err)
	}
	defer rows.Close()

	var (
		out           []scanner.DatabaseInfo
		singleUserDBs []string
	)
	for rows.Next() {
		var (
			name, state, owner, collation, recovery, userAccess string
			accessible, isAutoClose                             bool
			sizeMB                                              float64
			compatLevel                                         int
		)
		if err := rows.Scan(&name, &state, &accessible, &owner, &collation, &sizeMB, &compatLevel, &recovery, &userAccess, &isAutoClose); err != nil {
			return nil, nil, fmt.Errorf("scan mssql database row: %w", err)
		}
		isSingleUser := strings.EqualFold(strings.TrimSpace(userAccess), "SINGLE_USER")
		if isSingleUser {
			accessible = false
		}
		metaMap := map[string]any{
			"compatibility_level": compatLevel,
			"recovery_model":      recovery,
			"user_access":         userAccess,
			"auto_close":          isAutoClose,
		}
		if strings.EqualFold(strings.TrimSpace(state), "ONLINE") && isSingleUser {
			metaMap["skip_reason"] = "SINGLE_USER"
			singleUserDBs = append(singleUserDBs, name)
		}
		metaBytes, _ := json.Marshal(metaMap)
		out = append(out, scanner.DatabaseInfo{
			Name:         name,
			State:        state,
			Accessible:   accessible,
			Owner:        owner,
			Collation:    collation,
			SizeMB:       sizeMB,
			MetadataJSON: string(metaBytes),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate mssql databases: %w", err)
	}
	var warnings []string
	if len(singleUserDBs) > 0 {
		warnings = append(warnings, fmt.Sprintf("mssql single_user databases skipped (%d): %s", len(singleUserDBs), strings.Join(singleUserDBs, ", ")))
	}
	return out, warnings, nil
}

// ScanServerMeta extracts databases, server principals/roles/permissions, linked servers,
// active sessions, and SQL Agent job steps (degrading gracefully on msdb/DMV denials).
func (s *Scanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	ro, err := s.openReadOnly(cfg, cfg.DefaultDB)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	defer ro.Close()

	var meta scanner.ServerMeta
	serverKey := effectiveServerKey(cfg)

	dbs, dbWarnings, err := s.listDatabasesWithWarnings(ctx, ro)
	if err != nil {
		return scanner.ServerMeta{}, err
	}
	meta.Databases = dbs
	meta.Warnings = append(meta.Warnings, dbWarnings...)

	principalMap := make(map[int]string)
	if err := s.scanServerPrincipals(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.PrincipalsFailed = true
		meta.PermissionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("server principals skipped: %v", err))
	} else {
		if err := s.scanServerMemberships(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
			if ctx.Err() != nil {
				return scanner.ServerMeta{}, ctx.Err()
			}
			meta.PrincipalsFailed = true
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("server memberships skipped: %v", err))
		}
		if err := s.scanServerPermissions(ctx, ro, cfg.ID, serverKey, &meta, principalMap); err != nil {
			if ctx.Err() != nil {
				return scanner.ServerMeta{}, ctx.Err()
			}
			meta.PermissionsFailed = true
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("server permissions skipped: %v", err))
		}
	}
	if err := s.scanLinkedServers(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.LinksFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("linked servers skipped: %v", err))
	}
	if err := s.scanSessions(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.SessionsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("active sessions skipped: %v", err))
	}
	if err := s.scanAgentJobSteps(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		if ctx.Err() != nil {
			return scanner.ServerMeta{}, ctx.Err()
		}
		meta.JobStepsFailed = true
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("msdb SQL Agent job steps skipped: %v", err))
	}
	if err := s.scanActivity(ctx, ro, cfg.ID, serverKey, &meta); err != nil {
		return scanner.ServerMeta{}, err
	}
	if err := s.scanDatabaseFileSizes(ctx, ro, &meta); err != nil {
		return scanner.ServerMeta{}, err
	}

	return meta, nil
}

var agentRunStatus = map[int]string{0: "failed", 1: "succeeded", 2: "retry", 3: "canceled", 4: "running"}

// scanActivity reads how often procedures ran and which Agent jobs failed. Both are optional:
// a denied DMV or msdb table only adds a warning. It returns an error only when ctx is done.
func (s *Scanner) scanActivity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	capturedAt := s.utcNow().Format(time.RFC3339)

	routines, err := func() ([]storage.ActivityStatRecord, error) {
		qCtx, cancel := withQueryTimeout(ctx)
		defer cancel()
		rows, err := ro.QueryContext(qCtx, queryRoutineExecStats)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []storage.ActivityStatRecord
		for rows.Next() {
			a := storage.ActivityStatRecord{ServerID: serverID, Kind: "routine", Enabled: true, CapturedAt: capturedAt}
			if err := rows.Scan(&a.DatabaseName, &a.SchemaName, &a.Name, &a.RunCount, &a.WindowSeconds, &a.LastRunAt); err != nil {
				return nil, err
			}
			if a.Name == "" { // dropped since it ran, or in a database this login cannot read
				continue
			}
			a.ID = makeStableID("actrt", serverKey, a.DatabaseName, a.SchemaName, a.Name)
			out = append(out, a)
		}
		return out, rows.Err()
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("routine execution stats skipped: %v", err))
	} else {
		meta.Activity = append(meta.Activity, routines...)
		meta.ActivityKinds = append(meta.ActivityKinds, "routine")
	}

	if !meta.JobStepsFailed { // same msdb permission; already reported once
		jobs, err := func() ([]storage.ActivityStatRecord, error) {
			qCtx, cancel := withQueryTimeout(ctx)
			defer cancel()
			rows, err := ro.QueryContext(qCtx, queryAgentJobHistory)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var out []storage.ActivityStatRecord
			for rows.Next() {
				a := storage.ActivityStatRecord{ServerID: serverID, Kind: "job", CapturedAt: capturedAt}
				var (
					jobID, failedStep, lastError string
					lastStatus                   int
				)
				if err := rows.Scan(&jobID, &a.Name, &a.Enabled, &a.RunCount, &a.FailCount, &a.WindowSeconds,
					&a.LastRunAt, &a.LastFailedAt, &lastStatus, &failedStep, &lastError); err != nil {
					return nil, err
				}
				a.ID = makeStableID("actjob", serverKey, jobID)
				a.LastStatus = agentRunStatus[lastStatus]
				a.LastError = scanner.SanitizeSecrets(lastError)
				if failedStep != "" && a.LastError != "" {
					a.LastError = failedStep + ": " + a.LastError
				}
				out = append(out, a)
			}
			return out, rows.Err()
		}()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("msdb SQL Agent job history skipped: %v", err))
		} else {
			meta.Activity = append(meta.Activity, jobs...)
			meta.ActivityKinds = append(meta.ActivityKinds, "job")
		}
	}

	if err := s.scanUsageActivity(ctx, ro, serverID, serverKey, capturedAt, meta); err != nil {
		return err
	}
	return nil
}

// scanUsageActivity reads read-only DML index usage DMVs and database creation dates.
// Missing VIEW SERVER STATE never fails the scan; it records an explanatory note instead.
func (s *Scanner) scanUsageActivity(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey, capturedAt string, meta *scanner.ServerMeta) error {
	var serverStartedAt string
	qCtx, cancel := withQueryTimeout(ctx)
	_ = ro.QueryRowContext(qCtx, queryServerStartTime).Scan(&serverStartedAt)
	cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	serverStartedAt = strings.TrimSpace(serverStartedAt)
	if serverStartedAt != "" {
		meta.AddActivityNote("usage", "server_started_at|"+serverStartedAt)
	}

	dbCreateDates := make(map[string]string)
	cCtx, cCancel := withQueryTimeout(ctx)
	cRows, cErr := ro.QueryContext(cCtx, queryDBCreateDates)
	if cErr == nil {
		for cRows.Next() {
			var dbName, createdAt string
			if err := cRows.Scan(&dbName, &createdAt); err == nil && strings.TrimSpace(dbName) != "" {
				dbCreateDates[strings.ToLower(strings.TrimSpace(dbName))] = strings.TrimSpace(createdAt)
			}
		}
		_ = cRows.Err()
		cRows.Close()
	}
	cCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	dbUsageByLower := make(map[string]storage.ObjectUsageStatRecord)
	for _, dbInfo := range meta.Databases {
		low := strings.ToLower(strings.TrimSpace(dbInfo.Name))
		if low == "" {
			continue
		}
		if createdAt := dbCreateDates[low]; createdAt != "" {
			dbUsageByLower[low] = storage.ObjectUsageStatRecord{
				ID:           makeStableID("usgdb", serverKey, low),
				ServerID:     serverID,
				Scope:        "database",
				DatabaseName: dbInfo.Name,
				CreatedAt:    createdAt,
				StatsSince:   serverStartedAt,
				CapturedAt:   capturedAt,
			}
		}
	}

	dCtx, dCancel := withQueryTimeout(ctx)
	dRows, dErr := ro.QueryContext(dCtx, queryIndexUsageByDB)
	if dErr != nil {
		dCancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lowErr := strings.ToLower(dErr.Error())
		if strings.Contains(lowErr, "permission") || strings.Contains(lowErr, "view server state") || strings.Contains(lowErr, "denied") {
			meta.AddActivityNote("usage", "mssql_usage_needs_view_server_state")
		} else {
			meta.AddActivityNote("usage", "mssql_usage_unavailable")
		}
		for _, rec := range dbUsageByLower {
			meta.UsageStats = append(meta.UsageStats, rec)
		}
		// B16: do NOT append "usage" to meta.ActivityKinds when DML index usage failed;
		// DDL create dates alone must not make the UI report "No activity".
		return nil
	}
	for dRows.Next() {
		var (
			dbName, lastRead, lastWrite string
			readOps, writeOps           int64
		)
		if err := dRows.Scan(&dbName, &lastRead, &lastWrite, &readOps, &writeOps); err != nil {
			continue
		}
		dbName = strings.TrimSpace(dbName)
		low := strings.ToLower(dbName)
		if low == "" {
			continue
		}
		rec := dbUsageByLower[low]
		if rec.ID == "" {
			rec.ID = makeStableID("usgdb", serverKey, low)
			rec.ServerID = serverID
			rec.Scope = "database"
			rec.DatabaseName = dbName
		}
		rec.LastReadAt = strings.TrimSpace(lastRead)
		rec.LastWriteAt = strings.TrimSpace(lastWrite)
		rec.ReadOps = readOps
		rec.WriteOps = writeOps
		rec.StatsSince = serverStartedAt
		rec.CapturedAt = capturedAt
		dbUsageByLower[low] = rec
	}
	dIterErr := dRows.Err()
	dRows.Close()
	dCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if dIterErr != nil {
		meta.AddActivityNote("usage", "mssql_usage_unavailable")
	}

	for _, rec := range dbUsageByLower {
		meta.UsageStats = append(meta.UsageStats, rec)
	}

	tCtx, tCancel := withQueryTimeout(ctx)
	tRows, tErr := ro.QueryContext(tCtx, queryIndexUsageByTable)
	if tErr == nil {
		const maxMSSQLUsageTables = 8000
		tblCount := 0
		for tRows.Next() {
			var (
				dbName, schemaName, objName, lastRead, lastWrite string
				readOps, writeOps                                int64
			)
			if err := tRows.Scan(&dbName, &schemaName, &objName, &lastRead, &lastWrite, &readOps, &writeOps); err != nil {
				continue
			}
			dbName = strings.TrimSpace(dbName)
			schemaName = strings.TrimSpace(schemaName)
			objName = strings.TrimSpace(objName)
			if dbName == "" || objName == "" {
				continue
			}
			if tblCount >= maxMSSQLUsageTables {
				meta.AddActivityNote("usage", "mssql_usage_table_cap_reached")
				break
			}
			tblCount++
			meta.UsageStats = append(meta.UsageStats, storage.ObjectUsageStatRecord{
				ID:           makeStableID("usgtbl", serverKey, strings.ToLower(dbName), strings.ToLower(schemaName), strings.ToLower(objName)),
				ServerID:     serverID,
				Scope:        "table",
				DatabaseName: dbName,
				SchemaName:   schemaName,
				ObjectName:   objName,
				LastReadAt:   strings.TrimSpace(lastRead),
				LastWriteAt:  strings.TrimSpace(lastWrite),
				ReadOps:      readOps,
				WriteOps:     writeOps,
				StatsSince:   serverStartedAt,
				CapturedAt:   capturedAt,
			})
		}
		if tIterErr := tRows.Err(); tIterErr != nil {
			meta.AddActivityNote("usage", "mssql_usage_table_unavailable")
		}
		tRows.Close()
	} else {
		meta.AddActivityNote("usage", "mssql_usage_table_unavailable")
	}
	tCancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if dIterErr == nil {
		meta.ActivityKinds = append(meta.ActivityKinds, "usage")
	}
	return nil
}

func (s *Scanner) scanServerPrincipals(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerPrincipals)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			pid                    int
			name, typeDesc, sidHex string
			isDisabled, isSysadmin bool
		)
		if err := rows.Scan(&pid, &name, &typeDesc, &isDisabled, &isSysadmin, &sidHex); err != nil {
			return err
		}
		id := makeStableID("sprin", serverKey, strconv.Itoa(pid), name)
		principalMap[pid] = id
		meta.Principals = append(meta.Principals, storage.PrincipalRecord{
			ID:                    id,
			ServerID:              serverID,
			Name:                  name,
			PrincipalType:         typeDesc,
			IsSuperuserOrSysadmin: isSysadmin,
			IsDisabled:            isDisabled,
			MetadataJSON:          marshalSIDMetadata(sidHex),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanServerMemberships(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerRoleMembers)
	if err != nil {
		return err
	}
	defer rows.Close()

	seen := make(map[string]struct{})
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
		id := makeStableID("smem", serverKey, memberID, roleID)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		meta.Memberships = append(meta.Memberships, storage.MembershipRecord{
			ID:                id,
			ServerID:          serverID,
			MemberPrincipalID: memberID,
			RolePrincipalID:   roleID,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanServerPermissions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta, principalMap map[int]string) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryServerPermissions)
	if err != nil {
		return err
	}
	defer rows.Close()

	seen := make(map[string]struct{})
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
		id := makeStableID("sperm", serverKey, granteeID, classDesc, objName, permName, stateDesc)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		meta.Permissions = append(meta.Permissions, storage.PermissionRecord{
			ID:             id,
			ServerID:       serverID,
			PrincipalID:    granteeID,
			ScopeType:      classDesc,
			ObjectName:     objName,
			PermissionName: permName,
			State:          stateDesc,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanLinkedServers(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryLinkedServers)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			name, product, provider, dataSource, catalog string
			dataAccess, rpcOut                           bool
		)
		if err := rows.Scan(&name, &product, &provider, &dataSource, &catalog, &dataAccess, &rpcOut); err != nil {
			return err
		}
		sanitizedTarget := scanner.SanitizeSecrets(dataSource)
		metaJSON, _ := json.Marshal(map[string]any{
			"product":             product,
			"data_access_enabled": dataAccess,
			"rpc_out_enabled":     rpcOut,
		})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("lnk", serverKey, name),
			SourceServerID: serverID,
			LinkType:       "linked_server",
			Name:           name,
			Provider:       provider,
			TargetRaw:      sanitizedTarget,
			TargetHost:     extractHostFromDataSource(sanitizedTarget),
			TargetDB:       catalog,
			MetadataJSON:   string(metaJSON),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanSessions(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, querySessions)
	if err != nil {
		return err
	}
	defer rows.Close()

	capturedAt := s.utcNow().Format(time.RFC3339Nano)
	idx := 0
	for rows.Next() {
		var (
			dbName, loginName, clientHost, clientIP, appName string
			count                                            int
		)
		if err := rows.Scan(&dbName, &loginName, &clientHost, &clientIP, &appName, &count); err != nil {
			return err
		}
		idx++
		meta.Sessions = append(meta.Sessions, storage.SessionSnapshotRecord{
			ID:           makeStableID("sess", serverKey, capturedAt, dbName, loginName, clientHost, clientIP, appName, strconv.Itoa(idx)),
			ServerID:     serverID,
			CapturedAt:   capturedAt,
			DatabaseName: dbName,
			LoginName:    loginName,
			ClientHost:   clientHost,
			ClientIP:     clientIP,
			AppName:      appName,
			SessionCount: count,
		})
	}
	return rows.Err()
}

func (s *Scanner) scanAgentJobSteps(ctx context.Context, ro *scanner.ReadOnlyDB, serverID, serverKey string, meta *scanner.ServerMeta) error {
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryAgentJobSteps)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			jobID, jobName, stepName, subsystem, dbName, command string
			enabled                                              bool
			stepID                                               int
		)
		if err := rows.Scan(&jobID, &jobName, &enabled, &stepID, &stepName, &subsystem, &dbName, &command); err != nil {
			return err
		}
		cleanCmd := scanner.SanitizeSecrets(command)
		metaJSON, _ := json.Marshal(map[string]any{
			"job_id":   jobID,
			"job_name": jobName,
			"step_id":  stepID,
			"enabled":  enabled,
		})
		meta.ExternalLinks = append(meta.ExternalLinks, storage.ExternalLinkRecord{
			ID:             makeStableID("jobstep", serverKey, jobID, strconv.Itoa(stepID)),
			SourceServerID: serverID,
			LinkType:       "job_step",
			Name:           fmt.Sprintf("%s / %s", jobName, stepName),
			Provider:       subsystem,
			TargetRaw:      cleanCmd,
			TargetDB:       dbName,
			MetadataJSON:   string(metaJSON),
		})
	}
	return rows.Err()
}

func (s *Scanner) scanDatabaseFileSizes(ctx context.Context, ro *scanner.ReadOnlyDB, meta *scanner.ServerMeta) error {
	if len(meta.Databases) == 0 {
		return nil
	}
	qCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := ro.QueryContext(qCtx, queryDatabaseFileSizes)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mssql database file sizes skipped: %v", err))
		return nil
	}
	defer rows.Close()

	type fileSizes struct {
		dataMB float64
		logMB  float64
	}
	byExact := make(map[string]fileSizes, len(meta.Databases))
	byLower := make(map[string]fileSizes, len(meta.Databases))
	lowerCount := make(map[string]int, len(meta.Databases))
	for rows.Next() {
		var (
			name          string
			dataMB, logMB float64
		)
		if err := rows.Scan(&name, &dataMB, &logMB); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("mssql database file sizes skipped: %v", err))
			return nil
		}
		exact := strings.TrimSpace(name)
		if exact != "" {
			fs := fileSizes{dataMB: dataMB, logMB: logMB}
			byExact[exact] = fs
			low := strings.ToLower(exact)
			lowerCount[low]++
			byLower[low] = fs
		}
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("mssql database file sizes skipped: %v", err))
		return nil
	}

	measuredAt := s.utcNow().Format(time.RFC3339)
	for i := range meta.Databases {
		exact := strings.TrimSpace(meta.Databases[i].Name)
		fs, ok := byExact[exact]
		if !ok {
			low := strings.ToLower(exact)
			if lowerCount[low] == 1 {
				fs, ok = byLower[low]
			}
		}
		if !ok {
			continue
		}
		info := storage.DatabaseStorageInfo{
			DataMB:     fs.dataMB,
			LogMB:      fs.logMB,
			MeasuredAt: measuredAt,
		}
		meta.Databases[i].MetadataJSON = storage.WithDatabaseStorage(meta.Databases[i].MetadataJSON, info)
		if meta.Databases[i].SizeMB <= 0 {
			meta.Databases[i].SizeMB = storage.RoundStorageMB(fs.dataMB + fs.logMB)
		}
	}
	return nil
}
