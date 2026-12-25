package reports

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

const (
	// DefaultPreviewLimit caps rows returned for interactive UI preview while preserving full totals.
	DefaultPreviewLimit = 100
	dbStatusTagPrefix   = "db_status:"
)

var (
	heavyBinaryRe  = regexp.MustCompile(`\b(image|bytea|longblob|mediumblob|tinyblob|blob|bfile|long\s+raw|raw)\b|\bvarbinary\s*\(\s*(?:max|-1|[4-9]\d{3}|\d{5,})\s*\)`)
	heavyJsonXMLRe = regexp.MustCompile(`\b(xml|jsonb|json)\b`)
	heavyComplexRe = regexp.MustCompile(`\b(geography|geometry|hierarchyid|sql_variant)\b|\[\s*\]`)
	heavyTextRe    = regexp.MustCompile(`\b(ntext|text|longtext|mediumtext|clob|nclob)\b|\bn?varchar2?\s*\(\s*(?:max|-1)\s*\)|^character varying(?:\s*\(\s*max\s*\))?$`)
	charVaryingRe  = regexp.MustCompile(`^character varying\s*\(\s*(\d+)\s*\)$`)
	varcharLenRe   = regexp.MustCompile(`\b(n?varchar2?)\s*\(\s*(\d+)\s*\)`)

	privilegedRoleSet = map[string]bool{
		"sysadmin":                  true,
		"securityadmin":             true,
		"serveradmin":               true,
		"setupadmin":                true,
		"db_owner":                  true,
		"db_securityadmin":          true,
		"db_accessadmin":            true,
		"db_ddladmin":               true,
		"rds_superuser":             true,
		"cloudsqlsuperuser":         true,
		"pg_execute_server_program": true,
		"pg_read_server_files":      true,
		"pg_write_server_files":     true,
	}

	writeRoleSet = map[string]bool{
		"db_datawriter":     true,
		"pg_write_all_data": true,
	}

	writePermissionKeywords = []string{
		"INSERT", "UPDATE", "DELETE", "ALTER", "CONTROL", "CREATE", "DROP",
		"SUPER", "FILE", "SHUTDOWN", "RELOAD", "TRUNCATE", "TRIGGER",
	}
)

// IsSystemDatabase matches server-engine system database conventions used across TejonMap.
func IsSystemDatabase(engine storage.EngineKind, name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	switch engine {
	case storage.EngineMSSQL:
		return low == "master" || low == "model" || low == "msdb" || low == "tempdb"
	case storage.EnginePostgres:
		return low == "template0" || low == "template1"
	case storage.EngineMySQL, storage.EngineMariaDB:
		return low == "information_schema" || low == "mysql" || low == "performance_schema" || low == "sys"
	default:
		return false
	}
}

func extractOperationalStatus(tags []string) string {
	for _, raw := range tags {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(clean, dbStatusTagPrefix) {
			continue
		}
		st := strings.TrimPrefix(clean, dbStatusTagPrefix)
		if validOperationalStatuses[st] && st != "unclassified" {
			return st
		}
	}
	return "unclassified"
}

func isHeavyColumnType(dataType string) bool {
	low := strings.ToLower(strings.TrimSpace(dataType))
	if low == "" {
		return false
	}
	if heavyBinaryRe.MatchString(low) || heavyJsonXMLRe.MatchString(low) || heavyComplexRe.MatchString(low) || heavyTextRe.MatchString(low) {
		return true
	}
	if m := charVaryingRe.FindStringSubmatch(low); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 4000 {
			return true
		}
	}
	if m := varcharLenRe.FindStringSubmatch(low); len(m) == 3 {
		if n, err := strconv.Atoi(m[2]); err == nil {
			threshold := 4000
			if m[1] == "nvarchar" {
				threshold = 2000
			}
			if n >= threshold {
				return true
			}
		}
	}
	return false
}

type indexedContext struct {
	srvByID       map[string]storage.ServerRecord
	dbByID        map[string]storage.DatabaseRecord
	dbStatusByID  map[string]string
	favDBIDs      map[string]bool
	favObjIDs     map[string]bool
	bmGroupsByDB  map[string]map[string]bool
	bmGroupsSet   map[string]bool
	appsByID      map[string]storage.ApplicationRecord
	appsByDBID    map[string][]string
	appRefsByDBID map[string][]string
	appIDsByDBID  map[string]map[string]bool
	appDBIDsByApp map[string]map[string]bool
	appSrvIDs     map[string]map[string]bool
	appObjDBIDs   map[string]map[string]bool
	noteByDBKey   map[string]string
	custodianByPK map[string]string
	usageByDBKey  map[string]storage.ObjectUsageStatRecord
	sessByDBKey   map[string]int
}

func buildIndexedContext(ds Dataset) *indexedContext {
	ic := &indexedContext{
		srvByID:       make(map[string]storage.ServerRecord, len(ds.Servers)),
		dbByID:        make(map[string]storage.DatabaseRecord, len(ds.Databases)),
		dbStatusByID:  make(map[string]string, len(ds.Databases)),
		favDBIDs:      make(map[string]bool),
		favObjIDs:     make(map[string]bool),
		bmGroupsByDB:  make(map[string]map[string]bool),
		bmGroupsSet:   make(map[string]bool),
		appsByID:      make(map[string]storage.ApplicationRecord, len(ds.Applications)),
		appsByDBID:    make(map[string][]string),
		appRefsByDBID: make(map[string][]string),
		appIDsByDBID:  make(map[string]map[string]bool),
		appDBIDsByApp: make(map[string]map[string]bool),
		appSrvIDs:     make(map[string]map[string]bool),
		appObjDBIDs:   make(map[string]map[string]bool),
		noteByDBKey:   make(map[string]string),
		custodianByPK: make(map[string]string),
		usageByDBKey:  make(map[string]storage.ObjectUsageStatRecord),
		sessByDBKey:   make(map[string]int),
	}
	for _, s := range ds.Servers {
		ic.srvByID[s.ID] = s
	}
	dbBySrvName := make(map[string]storage.DatabaseRecord, len(ds.Databases))
	for _, d := range ds.Databases {
		ic.dbByID[d.ID] = d
		ic.dbStatusByID[d.ID] = "unclassified"
		dbBySrvName[strings.ToLower(d.ServerID+"|"+strings.TrimSpace(d.Name))] = d
	}
	for _, a := range ds.Applications {
		ic.appsByID[a.ID] = a
	}

	addDBApp := func(dbID string, appRec storage.ApplicationRecord) {
		if ic.appIDsByDBID[dbID] == nil {
			ic.appIDsByDBID[dbID] = make(map[string]bool)
		}
		if ic.appIDsByDBID[dbID][appRec.ID] {
			return
		}
		ic.appIDsByDBID[dbID][appRec.ID] = true
		ic.appsByDBID[dbID] = append(ic.appsByDBID[dbID], appRec.Name)
		label := appRec.Name
		if appRec.Criticality != "" {
			label = fmt.Sprintf("%s (%s)", appRec.Name, appRec.Criticality)
		}
		ic.appRefsByDBID[dbID] = append(ic.appRefsByDBID[dbID], label)
	}

	for _, asset := range ds.ApplicationAssets {
		appRec, ok := ic.appsByID[asset.ApplicationID]
		if !ok {
			continue
		}
		parsed, ok := storage.ParseAnnotationKey(asset.AssetKind, asset.AssetKey)
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(asset.AssetKind)) {
		case "server":
			if ic.appSrvIDs[appRec.ID] == nil {
				ic.appSrvIDs[appRec.ID] = make(map[string]bool)
			}
			ic.appSrvIDs[appRec.ID][parsed.ServerID] = true
			for _, d := range ds.Databases {
				if d.ServerID == parsed.ServerID && !IsSystemDatabase(ic.srvByID[d.ServerID].Engine, d.Name) {
					addDBApp(d.ID, appRec)
					if ic.appDBIDsByApp[appRec.ID] == nil {
						ic.appDBIDsByApp[appRec.ID] = make(map[string]bool)
					}
					ic.appDBIDsByApp[appRec.ID][d.ID] = true
				}
			}
		case "database":
			if db, exists := dbBySrvName[strings.ToLower(parsed.ServerID+"|"+strings.TrimSpace(parsed.DatabaseName))]; exists {
				addDBApp(db.ID, appRec)
				if ic.appDBIDsByApp[appRec.ID] == nil {
					ic.appDBIDsByApp[appRec.ID] = make(map[string]bool)
				}
				ic.appDBIDsByApp[appRec.ID][db.ID] = true
			}
		case "object", "routine":
			if db, exists := dbBySrvName[strings.ToLower(parsed.ServerID+"|"+strings.TrimSpace(parsed.DatabaseName))]; exists {
				if ic.appObjDBIDs[appRec.ID] == nil {
					ic.appObjDBIDs[appRec.ID] = make(map[string]bool)
				}
				ic.appObjDBIDs[appRec.ID][db.ID] = true
				addDBApp(db.ID, appRec)
			}
		}
	}
	for dbID := range ic.appsByDBID {
		sort.Strings(ic.appsByDBID[dbID])
		sort.Strings(ic.appRefsByDBID[dbID])
	}

	for _, bm := range ds.Bookmarks {
		grp := strings.TrimSpace(bm.GroupName)
		if grp != "" {
			ic.bmGroupsSet[grp] = true
		}
		switch strings.ToLower(strings.TrimSpace(bm.TargetKind)) {
		case "database":
			if bm.IsFavorite {
				ic.favDBIDs[bm.TargetID] = true
			}
			if st := extractOperationalStatus(bm.Tags); st != "unclassified" {
				ic.dbStatusByID[bm.TargetID] = st
			}
			if grp != "" {
				if ic.bmGroupsByDB[bm.TargetID] == nil {
					ic.bmGroupsByDB[bm.TargetID] = make(map[string]bool)
				}
				ic.bmGroupsByDB[bm.TargetID][grp] = true
			}
		case "object":
			if bm.IsFavorite {
				ic.favObjIDs[bm.TargetID] = true
			}
			if bm.DatabaseID != "" && grp != "" {
				if ic.bmGroupsByDB[bm.DatabaseID] == nil {
					ic.bmGroupsByDB[bm.DatabaseID] = make(map[string]bool)
				}
				ic.bmGroupsByDB[bm.DatabaseID][grp] = true
			}
		case "server":
			if grp != "" {
				for _, d := range ds.Databases {
					if d.ServerID == bm.TargetID {
						if ic.bmGroupsByDB[d.ID] == nil {
							ic.bmGroupsByDB[d.ID] = make(map[string]bool)
						}
						ic.bmGroupsByDB[d.ID][grp] = true
					}
				}
			}
		}
	}

	for _, ann := range ds.Annotations {
		if strings.TrimSpace(ann.Notes) == "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(ann.TargetKind))
		key := strings.ToLower(strings.TrimSpace(ann.TargetKey))
		if kind == "database" && ann.Source != "ai_draft" {
			ic.noteByDBKey[key] = strings.TrimSpace(ann.Notes)
		}
		if kind == "principal" {
			raw := strings.TrimSpace(ann.Notes)
			if strings.HasPrefix(raw, "{") {
				var c struct {
					AssignedTo string `json:"assigned_to"`
				}
				if err := json.Unmarshal([]byte(raw), &c); err == nil {
					if a := strings.TrimSpace(c.AssignedTo); a != "" {
						ic.custodianByPK[key] = a
					}
					continue
				}
			}
			ic.custodianByPK[key] = raw
		}
	}

	for _, u := range ds.UsageStats {
		if strings.ToLower(strings.TrimSpace(u.Scope)) != "database" {
			continue
		}
		k := strings.ToLower(u.ServerID + "|" + strings.TrimSpace(u.DatabaseName))
		prev, exists := ic.usageByDBKey[k]
		if !exists || u.ReadOps+u.WriteOps > prev.ReadOps+prev.WriteOps {
			ic.usageByDBKey[k] = u
		}
	}
	for _, s := range ds.Sessions {
		k := strings.ToLower(s.ServerID + "|" + strings.TrimSpace(s.DatabaseName))
		count := s.SessionCount
		if count <= 0 {
			count = 1
		}
		ic.sessByDBKey[k] += count
	}
	return ic
}

// BuildCatalogMeta constructs lightweight options for the Reports builder UI.
func BuildCatalogMeta(ds Dataset) CatalogMeta {
	ic := buildIndexedContext(ds)
	meta := CatalogMeta{
		Servers:              make([]CatalogServerOption, 0, len(ds.Servers)),
		Databases:            make([]CatalogDatabaseOption, 0, len(ds.Databases)),
		Applications:         make([]CatalogAppOption, 0, len(ds.Applications)),
		BookmarkGroups:       make([]string, 0, len(ic.bmGroupsSet)),
		WorkspaceName:        ds.WorkspaceName,
		EnforceHostRedaction: ds.PolicyForcedRedaction,
	}

	dbCountBySrv := make(map[string]int, len(ds.Servers))
	dbSizeBySrv := make(map[string]float64, len(ds.Servers))
	dbUnmeasuredBySrv := make(map[string]int, len(ds.Servers))
	for _, db := range ds.Databases {
		srv := ic.srvByID[db.ServerID]
		isSys := IsSystemDatabase(srv.Engine, db.Name)
		measured := storage.IsDatabaseSizeMeasured(db.SizeMB, db.MetadataJSON)
		dbCountBySrv[db.ServerID]++
		if !isSys && db.State != storage.DatabaseStateNotVisibleInLastScan {
			if measured {
				if db.SizeMB > 0 {
					dbSizeBySrv[db.ServerID] += db.SizeMB
				}
			} else {
				dbUnmeasuredBySrv[db.ServerID]++
			}
		}
		appNames := strings.Join(ic.appsByDBID[db.ID], ", ")
		meta.Databases = append(meta.Databases, CatalogDatabaseOption{
			ID:                db.ID,
			ServerID:          db.ServerID,
			ServerName:        srv.Name,
			ServerHost:        srv.Host,
			Engine:            string(srv.Engine),
			Name:              db.Name,
			State:             db.State,
			OperationalStatus: ic.dbStatusByID[db.ID],
			SizeMB:            storage.RoundStorageMB(db.SizeMB),
			SizeMeasured:      measured,
			HasApp:            len(ic.appsByDBID[db.ID]) > 0,
			AppNames:          appNames,
			IsFavorite:        ic.favDBIDs[db.ID],
			IsSystem:          isSys,
		})
	}
	sort.Slice(meta.Databases, func(i, j int) bool {
		if meta.Databases[i].ServerName != meta.Databases[j].ServerName {
			return strings.ToLower(meta.Databases[i].ServerName) < strings.ToLower(meta.Databases[j].ServerName)
		}
		return strings.ToLower(meta.Databases[i].Name) < strings.ToLower(meta.Databases[j].Name)
	})

	for _, srv := range ds.Servers {
		meta.Servers = append(meta.Servers, CatalogServerOption{
			ID:                srv.ID,
			Name:              srv.Name,
			Host:              srv.Host,
			Port:              srv.Port,
			InstanceName:      srv.InstanceName,
			Engine:            string(srv.Engine),
			DatabaseCount:     dbCountBySrv[srv.ID],
			TotalSizeMB:       storage.RoundStorageMB(dbSizeBySrv[srv.ID]),
			UnmeasuredDBCount: dbUnmeasuredBySrv[srv.ID],
		})
	}
	sort.Slice(meta.Servers, func(i, j int) bool {
		return strings.ToLower(meta.Servers[i].Name) < strings.ToLower(meta.Servers[j].Name)
	})

	for _, app := range ds.Applications {
		meta.Applications = append(meta.Applications, CatalogAppOption{
			ID:          app.ID,
			Name:        app.Name,
			Criticality: app.Criticality,
			AssetCount:  app.AssetCount,
		})
	}
	sort.Slice(meta.Applications, func(i, j int) bool {
		return strings.ToLower(meta.Applications[i].Name) < strings.ToLower(meta.Applications[j].Name)
	})

	for g := range ic.bmGroupsSet {
		meta.BookmarkGroups = append(meta.BookmarkGroups, g)
	}
	sort.Strings(meta.BookmarkGroups)
	return meta
}

// BuildReportPreview computes KPIs and capped preview rows with honest total counts.
func BuildReportPreview(ds Dataset, req ReportRequest) ReportPreview {
	norm := NormalizeRequest(req)
	summary, data, scopeLabel, _ := buildReportModel(ds, norm)
	data.TotalDatabases = len(data.Databases)
	data.TotalTopTables = len(data.TopTables)
	data.TotalBlockers = len(data.Blockers)
	data.TotalDependencies = len(data.Dependencies)
	data.TotalAccounts = len(data.Accounts)
	data.TotalAccessRisks = len(data.AccessRisks)
	data.TotalFailingJobs = len(data.FailingJobs)
	data.TotalCleanup = len(data.Cleanup)

	limit := DefaultPreviewLimit
	if len(data.Databases) > limit {
		data.Databases = data.Databases[:limit]
	}
	if len(data.TopTables) > limit {
		data.TopTables = data.TopTables[:limit]
	}
	if len(data.Blockers) > limit {
		data.Blockers = data.Blockers[:limit]
	}
	if len(data.Dependencies) > limit {
		data.Dependencies = data.Dependencies[:limit]
	}
	if len(data.Accounts) > limit {
		data.Accounts = data.Accounts[:limit]
	}
	if len(data.AccessRisks) > limit {
		data.AccessRisks = data.AccessRisks[:limit]
	}
	if len(data.FailingJobs) > limit {
		data.FailingJobs = data.FailingJobs[:limit]
	}
	if len(data.Cleanup) > limit {
		data.Cleanup = data.Cleanup[:limit]
	}

	return ReportPreview{
		Summary:      summary,
		Data:         data,
		ScopeLabel:   scopeLabel,
		PreviewLimit: limit,
	}
}

// GenerateReport builds the full scoped report, applies privacy redaction, and renders HTML, CSV, or Markdown.
func GenerateReport(ds Dataset, req ReportRequest) GeneratedReport {
	norm := NormalizeRequest(req)
	// G15: CSV export must always populate the selected csv_target even if export filtering omitted its section.
	if norm.Branding.Format == FormatCSV {
		ensureCSVTargetSectionEnabled(&norm.Sections, norm.Branding.CSVTarget)
	}
	summary, data, scopeLabel, red := buildReportModel(ds, norm)
	data.TotalDatabases = len(data.Databases)
	data.TotalTopTables = len(data.TopTables)
	data.TotalBlockers = len(data.Blockers)
	data.TotalDependencies = len(data.Dependencies)
	data.TotalAccounts = len(data.Accounts)
	data.TotalAccessRisks = len(data.AccessRisks)
	data.TotalFailingJobs = len(data.FailingJobs)
	data.TotalCleanup = len(data.Cleanup)

	title := norm.Branding.Title
	subtitle := norm.Branding.Subtitle
	if summary.Redacted {
		title = scrubText(red, title)
		subtitle = scrubText(red, subtitle)
	} else {
		title = scanner.SanitizeSecrets(title)
		subtitle = scanner.SanitizeSecrets(subtitle)
	}
	norm.Branding.Title = title
	norm.Branding.Subtitle = subtitle

	var content, ext string
	switch norm.Branding.Format {
	case FormatCSV:
		content = renderCSV(norm, data)
		ext = "csv"
	case FormatMarkdown:
		content = renderMarkdown(norm, ds, summary, data, scopeLabel)
		ext = "md"
	default:
		content = renderHTML(norm, ds, summary, data, scopeLabel)
		ext = "html"
	}

	stamp := time.Now().Format("20060102")
	base := "tejonmap-report"
	if norm.Template != "" && norm.Template != TemplateCustom {
		base += "-" + norm.Template
	}
	if norm.Branding.Format == FormatCSV {
		base += "-" + norm.Branding.CSVTarget
	}
	return GeneratedReport{
		Format:            norm.Branding.Format,
		Content:           content,
		SuggestedFilename: fmt.Sprintf("%s-%s.%s", base, stamp, ext),
		ByteSize:          len([]byte(content)),
		Summary:           summary,
	}
}

func buildReportRedactor(ds Dataset) *exporter.Redactor {
	red := ds.Redactor
	if red == nil {
		red = exporter.NewRedactorWithTargets(ds.Servers, ds.Sessions, ds.ExternalLinks, ds.CodeReferences)
	}
	for _, srv := range ds.Servers {
		red.RegisterHost(srv.Name)
		red.RegisterHost(srv.Host)
		red.RegisterHost(srv.InstanceName)
		red.RegisterLogin(srv.Username)
	}
	for _, lnk := range ds.ExternalLinks {
		red.RegisterHost(lnk.Name)
		red.RegisterHost(lnk.TargetHost)
		red.PreRegisterFromSQL(lnk.TargetRaw)
	}
	for _, p := range ds.Principals {
		if !exporter.IsBuiltInSQLRole(p.Name) {
			red.RegisterLogin(p.Name)
		}
	}
	for _, db := range ds.Databases {
		if o := strings.TrimSpace(db.Owner); o != "" && !exporter.IsBuiltInSQLRole(o) {
			red.RegisterLogin(o)
		}
	}
	for _, a := range ds.Applications {
		if o := strings.TrimSpace(a.Owner); o != "" {
			red.RegisterLogin(o)
		}
	}
	for _, s := range ds.Sessions {
		red.RegisterHost(s.ClientIP)
		red.RegisterHost(s.ClientHost)
		red.RegisterLogin(s.LoginName)
	}
	for _, a := range ds.ActivityStats {
		red.PreRegisterFromSQL(a.LastError)
		red.PreRegisterFromSQL(a.Name)
	}
	for _, ref := range ds.CodeReferences {
		red.RegisterHost(ref.TargetServerRaw)
		red.PreRegisterFromSQL(ref.TargetObjectRaw)
	}
	return red
}

func scrubText(red *exporter.Redactor, v string) string {
	if v == "" {
		return ""
	}
	if red != nil {
		return red.RedactText(v)
	}
	return scanner.SanitizeSecrets(v)
}

func scrubHost(red *exporter.Redactor, v string) string {
	if v == "" {
		return ""
	}
	if red != nil {
		return red.AnonymizeHost(scanner.SanitizeSecrets(v))
	}
	return scanner.SanitizeSecrets(v)
}

func scrubLogin(red *exporter.Redactor, v string) string {
	if v == "" {
		return ""
	}
	if red != nil {
		if exporter.IsBuiltInSQLRole(v) {
			return v
		}
		return red.AnonymizeLogin(scanner.SanitizeSecrets(v))
	}
	return scanner.SanitizeSecrets(v)
}

func buildReportModel(ds Dataset, req ReportRequest) (ReportSummary, ReportData, string, *exporter.Redactor) {
	ic := buildIndexedContext(ds)
	en := isEnglish(req.Branding.Locale)
	genAt := strings.TrimSpace(ds.GeneratedAt)
	if genAt == "" {
		genAt = time.Now().Format(time.RFC3339)
	}
	nowTime, okNow := storage.ParseUsageTimestamp(genAt)
	if !okNow {
		nowTime = time.Now().UTC()
	}

	// Build inbound cross-reference counts early so both activity verdicts and cleanup candidates share them.
	inboundCount := make(map[string]int)
	dbByLowerName := make(map[string][]storage.DatabaseRecord)
	for _, d := range ds.Databases {
		low := strings.ToLower(strings.TrimSpace(d.Name))
		dbByLowerName[low] = append(dbByLowerName[low], d)
	}
	for _, ref := range ds.CodeReferences {
		srcDB, ok := ic.dbByID[ref.SourceDatabaseID]
		if !ok {
			continue
		}
		if ref.ResolvedDatabaseID != "" && ref.ResolvedDatabaseID != srcDB.ID {
			inboundCount[ref.ResolvedDatabaseID]++
		} else if t := strings.ToLower(strings.TrimSpace(ref.TargetDBRaw)); t != "" && t != strings.ToLower(strings.TrimSpace(srcDB.Name)) {
			for _, cand := range dbByLowerName[t] {
				if cand.ID != srcDB.ID {
					inboundCount[cand.ID]++
				}
			}
		}
	}
	for _, lnk := range ds.ExternalLinks {
		if lnk.ResolvedDatabaseID != "" && lnk.ResolvedDatabaseID != lnk.SourceDatabaseID {
			inboundCount[lnk.ResolvedDatabaseID]++
		}
	}

	activityByDBID := make(map[string]storage.DatabaseActivitySummary, len(ds.Databases))
	for _, db := range ds.Databases {
		activityByDBID[db.ID] = resolveDBActivity(ds, ic, inboundCount, db, nowTime)
	}

	scopedDBs, notVisibleForCleanup, scopeLabel := filterDatabases(ds, ic, req.Scope, activityByDBID, en)
	scopedDBSet := make(map[string]bool, len(scopedDBs))
	scopedSrvSet := make(map[string]bool)
	for _, db := range scopedDBs {
		scopedDBSet[db.ID] = true
		scopedSrvSet[db.ServerID] = true
	}

	data := ReportData{
		Databases:    []DatabaseRow{},
		TopTables:    []TableRow{},
		Blockers:     []BlockerRow{},
		Dependencies: []DependencyRow{},
		Accounts:     []AccountRow{},
		AccessRisks:  []AccessRiskRow{},
		FailingJobs:  []FailingJobRow{},
		Cleanup:      []CleanupRow{},
	}

	summary := ReportSummary{
		ServersCount:          len(scopedSrvSet),
		DatabasesCount:        len(scopedDBs),
		Redacted:              req.Branding.RedactHosts || ds.PolicyForcedRedaction,
		PolicyForcedRedaction: ds.PolicyForcedRedaction,
		WorkspaceName:         ds.WorkspaceName,
		IncompleteData:        len(ds.DataWarnings) > 0,
		Warnings:              append([]string(nil), ds.DataWarnings...),
		GeneratedAt:           genAt,
	}

	crit := DefaultCleanupCriteria()
	if req.Sections.CleanupCriteria != nil {
		crit = *req.Sections.CleanupCriteria
	}

	var allTables []TableRow
	var allBlockers []BlockerRow
	for _, db := range scopedDBs {
		srv := ic.srvByID[db.ServerID]
		objs := ds.ObjectsByDB[db.ID]
		rts := ds.RoutinesByDB[db.ID]
		stInfo, hasSt := storage.ExtractDatabaseStorage(db.MetadataJSON)
		usageKey := strings.ToLower(db.ServerID + "|" + strings.TrimSpace(db.Name))
		usage := ic.usageByDBKey[usageKey]
		sessions := ic.sessByDBKey[usageKey]

		tblCount, viewCount, trigCount, encObjCount := 0, 0, 0, 0
		for _, o := range objs {
			if o.ParentObjectID != "" {
				continue
			}
			t := strings.ToLower(strings.TrimSpace(o.ObjectType))
			switch t {
			case "view", "materialized_view":
				viewCount++
			case "synonym":
			default:
				tblCount++
			}
			if o.IsEncrypted {
				encObjCount++
			}

			objSt, _ := storage.ExtractObjectStorage(o.MetadataJSON)
			totalMB := storage.ObjectTotalSizeMB(o.MetadataJSON)
			isPhysical := t != "view" && t != "synonym"
			if isPhysical || totalMB > 0 {
				cols := ds.ColumnsByObj[o.ID]
				hasPK := false
				heavyNames := make([]string, 0, 4)
				maxPGColMB := 0.0
				for _, c := range cols {
					if c.IsPK {
						hasPK = true
					}
					if isHeavyColumnType(c.DataType) {
						heavyNames = append(heavyNames, c.Name)
					}
					if w := objSt.ColumnAvgWidth[c.Name]; w > 0 && o.RowEstimate > 0 {
						est := (float64(w) * float64(o.RowEstimate)) / 1048576.0
						if est > maxPGColMB {
							maxPGColMB = est
						}
					}
				}
				if totalMB >= req.Sections.MinTableSizeMB {
					shownHeavy := heavyNames
					if len(shownHeavy) > 5 {
						shownHeavy = append(append([]string(nil), heavyNames[:5]...), fmt.Sprintf("+%d", len(heavyNames)-5))
					}
					allTables = append(allTables, TableRow{
						ServerName:    srv.Name,
						DatabaseName:  db.Name,
						SchemaName:    o.SchemaName,
						ObjectName:    o.Name,
						ObjectType:    o.ObjectType,
						RowEstimate:   o.RowEstimate,
						TotalMB:       storage.RoundStorageMB(totalMB),
						DataMB:        storage.RoundStorageMB(objSt.DataMB),
						IndexMB:       storage.RoundStorageMB(objSt.IndexMB),
						LobMB:         storage.RoundStorageMB(objSt.LobMB),
						FreeMB:        storage.RoundStorageMB(objSt.DataFreeMB),
						HeavyColumns:  len(heavyNames),
						HeavyColNames: strings.Join(shownHeavy, ", "),
						MaxPGColEstMB: storage.RoundStorageMB(maxPGColMB),
					})
				}
				if t == "table" && len(cols) > 0 && !hasPK {
					detail := "Tabla sin clave primaria (PK)"
					if en {
						detail = "Table without primary key (PK)"
					}
					allBlockers = append(allBlockers, BlockerRow{
						Severity:     "medium",
						Category:     "missing_pk",
						ServerName:   srv.Name,
						DatabaseName: db.Name,
						ItemName:     qualifiedName(o.SchemaName, o.Name),
						Detail:       detail,
						SizeMB:       storage.RoundStorageMB(totalMB),
					})
				}
			}
		}
		summary.TablesCount += tblCount

		encRtCount := 0
		for _, rt := range rts {
			rtType := strings.ToLower(strings.TrimSpace(rt.RoutineType))
			if rtType == "trigger" {
				trigCount++
			}
			if rt.IsEncrypted {
				encRtCount++
				detail := "Definición cifrada (sin código fuente legible)"
				if en {
					detail = "Encrypted definition (source code unavailable)"
				}
				allBlockers = append(allBlockers, BlockerRow{
					Severity:     "high",
					Category:     "encrypted_routine",
					ServerName:   srv.Name,
					DatabaseName: db.Name,
					ItemName:     qualifiedName(rt.SchemaName, rt.Name),
					Detail:       detail,
				})
			}
		}
		if trigCount > 0 {
			detail := fmt.Sprintf("%d trigger(s) activo(s) a validar en destino", trigCount)
			if en {
				detail = fmt.Sprintf("%d trigger(s) to verify on target", trigCount)
			}
			allBlockers = append(allBlockers, BlockerRow{
				Severity:     "medium",
				Category:     "triggers",
				ServerName:   srv.Name,
				DatabaseName: db.Name,
				ItemName:     db.Name,
				Detail:       detail,
			})
		}
		if encObjCount > 0 {
			detail := fmt.Sprintf("%d vista(s)/objeto(s) cifrado(s)", encObjCount)
			if en {
				detail = fmt.Sprintf("%d encrypted view(s)/object(s)", encObjCount)
			}
			allBlockers = append(allBlockers, BlockerRow{
				Severity:     "high",
				Category:     "encrypted_object",
				ServerName:   srv.Name,
				DatabaseName: db.Name,
				ItemName:     db.Name,
				Detail:       detail,
			})
		}
		// G14: compare log size against Data + Indexes (not Data alone).
		dataPlusIdx := stInfo.DataMB + stInfo.IndexMB
		if hasSt && stInfo.LogMB > dataPlusIdx && stInfo.LogMB >= 50 {
			detail := fmt.Sprintf("Log %.2f MB supera a datos+índices %.2f MB", stInfo.LogMB, dataPlusIdx)
			if en {
				detail = fmt.Sprintf("Log %.2f MB exceeds data+indexes %.2f MB", stInfo.LogMB, dataPlusIdx)
			}
			allBlockers = append(allBlockers, BlockerRow{
				Severity:     "medium",
				Category:     "bloated_log",
				ServerName:   srv.Name,
				DatabaseName: db.Name,
				ItemName:     db.Name,
				Detail:       detail,
				SizeMB:       storage.RoundStorageMB(stInfo.LogMB),
			})
		}
		if hasSt && stInfo.DataFreeMB >= 50 {
			detail := fmt.Sprintf("Espacio libre reservado: %.2f MB", stInfo.DataFreeMB)
			if en {
				detail = fmt.Sprintf("Reserved free space: %.2f MB", stInfo.DataFreeMB)
			}
			allBlockers = append(allBlockers, BlockerRow{
				Severity:     "low",
				Category:     "free_space",
				ServerName:   srv.Name,
				DatabaseName: db.Name,
				ItemName:     db.Name,
				Detail:       detail,
				SizeMB:       storage.RoundStorageMB(stInfo.DataFreeMB),
			})
		}

		// Totals & governance KPIs
		sz := storage.RoundStorageMB(db.SizeMB)
		sizeMeasured := storage.IsDatabaseSizeMeasured(db.SizeMB, db.MetadataJSON)
		if !sizeMeasured {
			summary.UnmeasuredSizeDBCount++
		}
		summary.TotalSizeMB += sz
		summary.DataMB += stInfo.DataMB
		summary.IndexMB += stInfo.IndexMB
		summary.LogMB += stInfo.LogMB
		summary.FreeMB += stInfo.DataFreeMB
		hasApp := len(ic.appsByDBID[db.ID]) > 0
		if hasApp {
			summary.IdentifiedDBCount++
			summary.IdentifiedSizeMB += sz
		} else {
			summary.UnmappedDBCount++
			summary.UnmappedSizeMB += sz
		}
		excessLog := 0.0
		if hasSt && stInfo.LogMB > dataPlusIdx {
			excessLog = stInfo.LogMB - dataPlusIdx
		}
		summary.ReclaimableFreeAndLogMB += stInfo.DataFreeMB + excessLog

		opStatus := ic.dbStatusByID[db.ID]
		act := activityByDBID[db.ID]
		if act.Verdict == storage.ActivityVerdictQuiet {
			summary.IdleDBCount++
		}
		lastAct := act.LastActivityAt
		if lastAct == "" {
			lastAct = storage.MaxUsageTimestamp(usage.LastWriteAt, usage.LastReadAt, usage.LastObservedActivityAt)
		}
		dbNoteKey := strings.ToLower(storage.AnnotationKeyDatabase(db.ServerID, db.Name))
		data.Databases = append(data.Databases, DatabaseRow{
			ServerID:              db.ServerID,
			ServerName:            srv.Name,
			ServerHost:            srv.Host,
			ServerPort:            srv.Port,
			ServerInstance:        srv.InstanceName,
			Engine:                string(srv.Engine),
			EngineVersion:         srv.EngineVersion,
			DatabaseID:            db.ID,
			DatabaseName:          db.Name,
			State:                 db.State,
			OperationalStatus:     opStatus,
			Applications:          strings.Join(ic.appRefsByDBID[db.ID], ", "),
			Owner:                 db.Owner,
			Description:           ic.noteByDBKey[dbNoteKey],
			SizeMB:                sz,
			SizeMeasured:          sizeMeasured,
			DataMB:                storage.RoundStorageMB(stInfo.DataMB),
			IndexMB:               storage.RoundStorageMB(stInfo.IndexMB),
			LogMB:                 storage.RoundStorageMB(stInfo.LogMB),
			FreeMB:                storage.RoundStorageMB(stInfo.DataFreeMB),
			ObjectsCount:          tblCount,
			ViewsCount:            viewCount,
			RoutinesCount:         len(rts),
			ReadOps:               usage.ReadOps,
			WriteOps:              usage.WriteOps,
			LastActivityAt:        lastAct,
			ActivityVerdict:       act.Verdict,
			DaysSinceActivity:     act.DaysSinceActivity,
			ObservationSince:      act.ObservationSince,
			RestartedAfterLastUse: act.RestartedAfterLastUse,
			InboundRefs:           act.InboundRefs,
			ActiveSessions:        sessions,
			LastScannedAt:         db.LastSeenAt,
			IsFavorite:            ic.favDBIDs[db.ID],
		})

		// Cleanup candidates (honest verdict: never flag short_window/unknown as idle).
		var reasons []string
		isStatusCandidate := opStatus == "unused" || opStatus == "deprecated" || opStatus == "decommissioned"
		if crit.IncludeLowStatus && isStatusCandidate {
			if en {
				reasons = append(reasons, "status: "+statusLabel(opStatus, true))
			} else {
				reasons = append(reasons, "estado: "+statusLabel(opStatus, false))
			}
		}
		if crit.IncludeIdle && act.Verdict == storage.ActivityVerdictQuiet && act.DaysSinceActivity >= crit.IdleDays {
			reason := fmt.Sprintf("sin uso hace %d d", act.DaysSinceActivity)
			if en {
				reason = fmt.Sprintf("idle for %dd", act.DaysSinceActivity)
			}
			if act.ObservationSince != "" {
				if en {
					reason += " since " + act.ObservationSince
				} else {
					reason += " desde " + act.ObservationSince
				}
			}
			if act.RestartedAfterLastUse {
				if en {
					reason += " (engine restarted)"
				} else {
					reason += " (motor reiniciado)"
				}
			}
			reasons = append(reasons, reason)
		}
		if crit.IncludeUnmapped && !hasApp {
			if en {
				reasons = append(reasons, "unmapped (no application)")
			} else {
				reasons = append(reasons, "sin aplicación asignada")
			}
		}
		if crit.IncludeNotVisible && db.State == storage.DatabaseStateNotVisibleInLastScan {
			if en {
				reasons = append(reasons, "not visible in last scan")
			} else {
				reasons = append(reasons, "no visible en último escaneo")
			}
		}
		reclaim := stInfo.DataFreeMB + excessLog
		if crit.IncludeLowStatus && isStatusCandidate {
			reclaim = sz
		}
		highSpace := crit.IncludeHighSpace && hasSt && (stInfo.DataFreeMB > 0 || excessLog > 0) && (stInfo.DataFreeMB >= crit.MinReclaimMB || excessLog >= crit.MinReclaimMB)
		if len(reasons) > 0 || highSpace {
			if len(reasons) == 0 {
				if en {
					reasons = append(reasons, "high free/log space")
				} else {
					reasons = append(reasons, "espacio libre/log elevado")
				}
			}
			summary.CleanupCandidateCount++
			summary.CleanupCandidateMB += sz
			if req.Sections.CleanupCandidates {
				data.Cleanup = append(data.Cleanup, CleanupRow{
					ServerName:            srv.Name,
					DatabaseName:          db.Name,
					Status:                opStatus,
					Reason:                strings.Join(reasons, " · "),
					InboundRefs:           act.InboundRefs,
					SizeMB:                sz,
					SizeMeasured:          sizeMeasured,
					FreeMB:                storage.RoundStorageMB(stInfo.DataFreeMB),
					ExcessLogMB:           storage.RoundStorageMB(excessLog),
					ReclaimableMB:         storage.RoundStorageMB(reclaim),
					Applications:          strings.Join(ic.appsByDBID[db.ID], ", "),
					ActivityVerdict:       act.Verdict,
					LastActivityAt:        act.LastActivityAt,
					DaysSinceActivity:     act.DaysSinceActivity,
					ObservationSince:      act.ObservationSince,
					RestartedAfterLastUse: act.RestartedAfterLastUse,
				})
			}
		}

		// Shared DB dependency note
		if req.Sections.CrossDependencies && len(ic.appsByDBID[db.ID]) >= 2 {
			detail := fmt.Sprintf("Compartida por %d apps: %s", len(ic.appsByDBID[db.ID]), strings.Join(ic.appsByDBID[db.ID], ", "))
			if en {
				detail = fmt.Sprintf("Shared by %d apps: %s", len(ic.appsByDBID[db.ID]), strings.Join(ic.appsByDBID[db.ID], ", "))
			}
			data.Dependencies = append(data.Dependencies, DependencyRow{
				Kind:         "shared_database",
				SourceServer: srv.Name,
				SourceDB:     db.Name,
				SourceItem:   db.Name,
				TargetServer: srv.Name,
				TargetDB:     db.Name,
				TargetDetail: detail,
			})
		}
		_ = encRtCount
	}

	// G15: evaluate databases marked NOT_VISIBLE_IN_LAST_SCAN for cleanup even when excluded from inventory scope.
	if crit.IncludeNotVisible && len(notVisibleForCleanup) > 0 {
		for _, db := range notVisibleForCleanup {
			srv := ic.srvByID[db.ServerID]
			stInfo, hasSt := storage.ExtractDatabaseStorage(db.MetadataJSON)
			sz := storage.RoundStorageMB(db.SizeMB)
			sizeMeasured := storage.IsDatabaseSizeMeasured(db.SizeMB, db.MetadataJSON)
			dataPlusIdx := stInfo.DataMB + stInfo.IndexMB
			excessLog := 0.0
			if hasSt && stInfo.LogMB > dataPlusIdx {
				excessLog = stInfo.LogMB - dataPlusIdx
			}
			reclaim := stInfo.DataFreeMB + excessLog
			act := activityByDBID[db.ID]
			summary.CleanupCandidateCount++
			summary.CleanupCandidateMB += sz
			if req.Sections.CleanupCandidates {
				data.Cleanup = append(data.Cleanup, CleanupRow{
					ServerName:            srv.Name,
					DatabaseName:          db.Name,
					Status:                ic.dbStatusByID[db.ID],
					Reason:                tern(en, "not visible in last scan", "no visible en último escaneo"),
					InboundRefs:           act.InboundRefs,
					SizeMB:                sz,
					SizeMeasured:          sizeMeasured,
					FreeMB:                storage.RoundStorageMB(stInfo.DataFreeMB),
					ExcessLogMB:           storage.RoundStorageMB(excessLog),
					ReclaimableMB:         storage.RoundStorageMB(reclaim),
					Applications:          strings.Join(ic.appsByDBID[db.ID], ", "),
					ActivityVerdict:       act.Verdict,
					LastActivityAt:        act.LastActivityAt,
					DaysSinceActivity:     act.DaysSinceActivity,
					ObservationSince:      act.ObservationSince,
					RestartedAfterLastUse: act.RestartedAfterLastUse,
				})
			}
		}
	}

	// Sort inventory largest first, then server/name.
	sort.Slice(data.Databases, func(i, j int) bool {
		if data.Databases[i].SizeMB != data.Databases[j].SizeMB {
			return data.Databases[i].SizeMB > data.Databases[j].SizeMB
		}
		if data.Databases[i].ServerName != data.Databases[j].ServerName {
			return strings.ToLower(data.Databases[i].ServerName) < strings.ToLower(data.Databases[j].ServerName)
		}
		return strings.ToLower(data.Databases[i].DatabaseName) < strings.ToLower(data.Databases[j].DatabaseName)
	})

	if req.Sections.TopTables {
		sort.Slice(allTables, func(i, j int) bool {
			if allTables[i].TotalMB != allTables[j].TotalMB {
				return allTables[i].TotalMB > allTables[j].TotalMB
			}
			if allTables[i].RowEstimate != allTables[j].RowEstimate {
				return allTables[i].RowEstimate > allTables[j].RowEstimate
			}
			return strings.ToLower(allTables[i].ObjectName) < strings.ToLower(allTables[j].ObjectName)
		})
		if req.Sections.TopTablesLimit > 0 && len(allTables) > req.Sections.TopTablesLimit {
			allTables = allTables[:req.Sections.TopTablesLimit]
		}
		data.TopTables = allTables
	}

	if req.Sections.CrossDependencies {
		buildCrossDependencies(ds, ic, scopedDBSet, scopedSrvSet, &data.Dependencies)
	}
	if req.Sections.AccessAccounts {
		buildAccounts(ds, ic, scopedDBSet, scopedSrvSet, &data.Accounts)
	}
	var allRisks []AccessRiskRow
	buildAccessRisks(ds, ic, scopedDBSet, scopedSrvSet, en, &allRisks)
	summary.AccessRiskCount = len(allRisks)
	if req.Sections.AccessRisks {
		data.AccessRisks = allRisks
	}
	var allFailingJobs []FailingJobRow
	buildFailingJobs(ds, ic, scopedSrvSet, &allFailingJobs)
	summary.FailingJobCount = len(allFailingJobs)
	if req.Sections.FailingJobs {
		data.FailingJobs = allFailingJobs
	}
	if req.Sections.CleanupCandidates {
		sort.Slice(data.Cleanup, func(i, j int) bool {
			if data.Cleanup[i].ReclaimableMB != data.Cleanup[j].ReclaimableMB {
				return data.Cleanup[i].ReclaimableMB > data.Cleanup[j].ReclaimableMB
			}
			return data.Cleanup[i].SizeMB > data.Cleanup[j].SizeMB
		})
	}
	summary.BlockerCount = len(allBlockers)
	if req.Sections.MigrationBlockers {
		data.Blockers = allBlockers
		sevRank := map[string]int{"high": 0, "medium": 1, "low": 2}
		sort.Slice(data.Blockers, func(i, j int) bool {
			if sevRank[data.Blockers[i].Severity] != sevRank[data.Blockers[j].Severity] {
				return sevRank[data.Blockers[i].Severity] < sevRank[data.Blockers[j].Severity]
			}
			return data.Blockers[i].SizeMB > data.Blockers[j].SizeMB
		})
	}

	summary.TotalSizeMB = storage.RoundStorageMB(summary.TotalSizeMB)
	summary.DataMB = storage.RoundStorageMB(summary.DataMB)
	summary.IndexMB = storage.RoundStorageMB(summary.IndexMB)
	summary.LogMB = storage.RoundStorageMB(summary.LogMB)
	summary.FreeMB = storage.RoundStorageMB(summary.FreeMB)
	summary.IdentifiedSizeMB = storage.RoundStorageMB(summary.IdentifiedSizeMB)
	summary.UnmappedSizeMB = storage.RoundStorageMB(summary.UnmappedSizeMB)
	summary.CleanupCandidateMB = storage.RoundStorageMB(summary.CleanupCandidateMB)
	summary.ReclaimableFreeAndLogMB = storage.RoundStorageMB(summary.ReclaimableFreeAndLogMB)

	if !req.Sections.DatabaseInventory {
		data.Databases = []DatabaseRow{}
	}
	if !req.Sections.TopTables {
		data.TopTables = []TableRow{}
	}
	if !req.Sections.MigrationBlockers {
		data.Blockers = []BlockerRow{}
	}
	if !req.Sections.CrossDependencies {
		data.Dependencies = []DependencyRow{}
	}
	if !req.Sections.AccessAccounts {
		data.Accounts = []AccountRow{}
	}
	if !req.Sections.AccessRisks {
		data.AccessRisks = []AccessRiskRow{}
	}
	if !req.Sections.FailingJobs {
		data.FailingJobs = []FailingJobRow{}
	}
	if !req.Sections.CleanupCandidates {
		data.Cleanup = []CleanupRow{}
	}

	var red *exporter.Redactor
	if summary.Redacted {
		red = buildReportRedactor(ds)
	}
	scrubReport(red, &summary, &scopeLabel, &data)
	if len(summary.Warnings) > 0 {
		for i := range summary.Warnings {
			summary.Warnings[i] = scrubText(red, summary.Warnings[i])
		}
	}
	return summary, data, scopeLabel, red
}

func ensureCSVTargetSectionEnabled(sec *ReportSections, target string) {
	switch target {
	case CSVTargetTopTables:
		sec.TopTables = true
	case CSVTargetCleanup:
		sec.CleanupCandidates = true
	case CSVTargetBlockers:
		sec.MigrationBlockers = true
	case CSVTargetDependencies:
		sec.CrossDependencies = true
	case CSVTargetAccounts:
		sec.AccessAccounts = true
	case CSVTargetAccessRisks:
		sec.AccessRisks = true
	case CSVTargetFailingJobs:
		sec.FailingJobs = true
	default:
		sec.DatabaseInventory = true
	}
}

func buildCrossDependencies(ds Dataset, ic *indexedContext, scopedDBSet, scopedSrvSet map[string]bool, out *[]DependencyRow) {
	seen := make(map[string]bool)
	add := func(row DependencyRow) {
		k := strings.ToLower(row.Kind + "|" + row.SourceServer + "|" + row.SourceDB + "|" + row.SourceItem + "|" + row.TargetServer + "|" + row.TargetDB + "|" + row.TargetDetail)
		if seen[k] {
			return
		}
		seen[k] = true
		*out = append(*out, row)
	}
	for _, lnk := range ds.ExternalLinks {
		if !scopedDBSet[lnk.SourceDatabaseID] && !scopedDBSet[lnk.ResolvedDatabaseID] && !(lnk.SourceDatabaseID == "" && scopedSrvSet[lnk.SourceServerID]) {
			continue
		}
		srcSrv := ic.srvByID[lnk.SourceServerID].Name
		srcDB := ic.dbByID[lnk.SourceDatabaseID].Name
		dstSrv := lnk.TargetHost
		if lnk.ResolvedServerID != "" {
			dstSrv = ic.srvByID[lnk.ResolvedServerID].Name
		}
		dstDB := lnk.TargetDB
		if lnk.ResolvedDatabaseID != "" {
			dstDB = ic.dbByID[lnk.ResolvedDatabaseID].Name
		}
		detail := lnk.Name
		if detail == "" {
			detail = lnk.TargetRaw
		}
		add(DependencyRow{
			Kind:         lnk.LinkType,
			SourceServer: srcSrv,
			SourceDB:     srcDB,
			SourceItem:   lnk.Name,
			TargetServer: dstSrv,
			TargetDB:     dstDB,
			TargetDetail: detail,
		})
	}
	for _, ref := range ds.CodeReferences {
		if !scopedDBSet[ref.SourceDatabaseID] && !scopedDBSet[ref.ResolvedDatabaseID] {
			continue
		}
		srcDB := ic.dbByID[ref.SourceDatabaseID]
		srcSrv := ic.srvByID[srcDB.ServerID].Name
		if ref.TargetDBRaw == "" && ref.TargetServerRaw == "" && ref.ResolvedDatabaseID == "" {
			continue
		}
		if ref.ResolvedDatabaseID == ref.SourceDatabaseID && ref.TargetServerRaw == "" {
			continue
		}
		dstSrv := ref.TargetServerRaw
		if ref.ResolvedServerID != "" {
			dstSrv = ic.srvByID[ref.ResolvedServerID].Name
		}
		dstDB := ref.TargetDBRaw
		if ref.ResolvedDatabaseID != "" {
			dstDB = ic.dbByID[ref.ResolvedDatabaseID].Name
		}
		add(DependencyRow{
			Kind:         "code_ref:" + ref.RefKind,
			SourceServer: srcSrv,
			SourceDB:     srcDB.Name,
			SourceItem:   ref.SourceRoutineOrObjectName,
			TargetServer: dstSrv,
			TargetDB:     dstDB,
			TargetDetail: qualifiedName(ref.TargetSchemaRaw, ref.TargetObjectRaw),
		})
	}
	for _, ml := range ds.ManualLinks {
		if !scopedSrvSet[ml.SourceServerID] && !scopedSrvSet[ml.TargetServerID] && !scopedDBSet[ml.TargetDatabaseID] {
			continue
		}
		add(DependencyRow{
			Kind:         "manual_link",
			SourceServer: ic.srvByID[ml.SourceServerID].Name,
			TargetServer: ic.srvByID[ml.TargetServerID].Name,
			TargetDB:     ic.dbByID[ml.TargetDatabaseID].Name,
			TargetDetail: ml.Label,
		})
	}
}

func buildAccounts(ds Dataset, ic *indexedContext, scopedDBSet, scopedSrvSet map[string]bool, out *[]AccountRow) {
	if len(ds.EvaluatedAccess) > 0 {
		for _, ev := range ds.EvaluatedAccess {
			if ev.LinkedLoginID != "" {
				continue
			}
			if ev.DatabaseID != "" && !scopedDBSet[ev.DatabaseID] {
				continue
			}
			if ev.DatabaseID == "" && !scopedSrvSet[ev.ServerID] {
				continue
			}
			srv := ic.srvByID[ev.ServerID]
			*out = append(*out, AccountRow{
				ServerName:    srv.Name,
				DatabaseName:  ev.DatabaseName,
				PrincipalName: ev.PrincipalName,
				PrincipalType: ev.PrincipalType,
				IsPrivileged:  ev.AccessLevel == "admin",
				IsDisabled:    ev.IsDisabled,
				GrantCount:    ev.GrantCount,
				DenyCount:     ev.DenyCount,
				Custodian:     ev.Custodian,
			})
		}
		sort.Slice(*out, func(i, j int) bool {
			a, b := (*out)[i], (*out)[j]
			if a.IsPrivileged != b.IsPrivileged {
				return a.IsPrivileged
			}
			if a.DenyCount != b.DenyCount {
				return a.DenyCount > b.DenyCount
			}
			if a.ServerName != b.ServerName {
				return strings.ToLower(a.ServerName) < strings.ToLower(b.ServerName)
			}
			return strings.ToLower(a.PrincipalName) < strings.ToLower(b.PrincipalName)
		})
		return
	}
	grantsByPr := make(map[string]int)
	deniesByPr := make(map[string]int)
	for _, perm := range ds.Permissions {
		if strings.EqualFold(strings.TrimSpace(perm.State), "DENY") {
			deniesByPr[perm.PrincipalID]++
		} else {
			grantsByPr[perm.PrincipalID]++
		}
	}
	privViaRole, _ := computeTransitiveRoles(ds.Principals, ds.Memberships)

	for _, p := range ds.Principals {
		if p.DatabaseID != "" && !scopedDBSet[p.DatabaseID] {
			continue
		}
		if p.DatabaseID == "" && !scopedSrvSet[p.ServerID] {
			continue
		}
		srv := ic.srvByID[p.ServerID]
		dbName := ""
		if p.DatabaseID != "" {
			dbName = ic.dbByID[p.DatabaseID].Name
		}
		isPriv := p.IsSuperuserOrSysadmin || privViaRole[p.ID] || privilegedRoleSet[strings.ToLower(strings.TrimSpace(p.Name))]
		custodian := lookupFallbackCustodian(ic, p.ServerID, dbName, p.Name, isPureRoleDefinition(p))
		*out = append(*out, AccountRow{
			ServerName:    srv.Name,
			DatabaseName:  dbName,
			PrincipalName: p.Name,
			PrincipalType: p.PrincipalType,
			IsPrivileged:  isPriv,
			IsDisabled:    p.IsDisabled,
			GrantCount:    grantsByPr[p.ID],
			DenyCount:     deniesByPr[p.ID],
			Custodian:     custodian,
		})
	}
	sort.Slice(*out, func(i, j int) bool {
		a, b := (*out)[i], (*out)[j]
		if a.IsPrivileged != b.IsPrivileged {
			return a.IsPrivileged
		}
		if a.DenyCount != b.DenyCount {
			return a.DenyCount > b.DenyCount
		}
		if a.ServerName != b.ServerName {
			return strings.ToLower(a.ServerName) < strings.ToLower(b.ServerName)
		}
		return strings.ToLower(a.PrincipalName) < strings.ToLower(b.PrincipalName)
	})
}

func computeTransitiveRoles(principals []storage.PrincipalRecord, memberships []storage.MembershipRecord) (privViaRole, writeViaRole map[string]bool) {
	prByID := make(map[string]storage.PrincipalRecord, len(principals))
	for _, p := range principals {
		prByID[p.ID] = p
	}
	rolesByMember := make(map[string][]string, len(memberships))
	for _, m := range memberships {
		rolesByMember[m.MemberPrincipalID] = append(rolesByMember[m.MemberPrincipalID], m.RolePrincipalID)
	}
	privViaRole = make(map[string]bool)
	writeViaRole = make(map[string]bool)
	for _, p := range principals {
		visited := map[string]bool{p.ID: true}
		queue := []string{p.ID}
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			for _, roleID := range rolesByMember[curr] {
				if visited[roleID] {
					continue
				}
				visited[roleID] = true
				queue = append(queue, roleID)
				role, ok := prByID[roleID]
				if !ok {
					continue
				}
				low := strings.ToLower(strings.TrimSpace(role.Name))
				if role.IsSuperuserOrSysadmin || privilegedRoleSet[low] {
					privViaRole[p.ID] = true
				}
				if writeRoleSet[low] {
					writeViaRole[p.ID] = true
				}
			}
		}
	}
	return privViaRole, writeViaRole
}

func lookupFallbackCustodian(ic *indexedContext, serverID, dbName, principalName string, isRole bool) string {
	cKey := strings.ToLower(storage.AnnotationKeyPrincipal(serverID, dbName, principalName))
	if c := ic.custodianByPK[cKey]; c != "" {
		return c
	}
	if dbName != "" {
		scope := "_dbuser"
		if isRole {
			scope = "_dbrole"
		}
		if c := ic.custodianByPK[strings.ToLower(storage.AnnotationKeyPrincipal(serverID, scope, principalName))]; c != "" {
			return c
		}
		if !isRole {
			if c := ic.custodianByPK[strings.ToLower(storage.AnnotationKeyPrincipal(serverID, "", principalName))]; c != "" {
				return c
			}
		}
	}
	return ""
}

func resolveDBActivity(ds Dataset, ic *indexedContext, inboundCount map[string]int, db storage.DatabaseRecord, now time.Time) storage.DatabaseActivitySummary {
	if act, ok := ds.ActivityByDBID[db.ID]; ok {
		if inboundCount[db.ID] > act.InboundRefs {
			act.InboundRefs = inboundCount[db.ID]
		}
		return act
	}
	key := strings.ToLower(db.ServerID + "|" + strings.TrimSpace(db.Name))
	var usagePtr *storage.ObjectUsageStatRecord
	if u, ok := ic.usageByDBKey[key]; ok {
		copyU := u
		usagePtr = &copyU
	}
	capturedAt := ""
	if usagePtr != nil {
		capturedAt = usagePtr.CapturedAt
	}
	return storage.ClassifyDatabaseActivity(now, usagePtr, storage.ActivityClassifyOptions{
		UsageCapturedAt: capturedAt,
		AutoClose:       storage.IsDatabaseAutoClose(db.MetadataJSON),
		ActiveSessions:  ic.sessByDBKey[key],
		InboundRefs:     inboundCount[db.ID],
	})
}

func isPureRoleDefinition(p storage.PrincipalRecord) bool {
	pt := strings.ToUpper(strings.TrimSpace(p.PrincipalType))
	if pt != "SERVER_ROLE" && pt != "DATABASE_ROLE" && pt != "ROLE" {
		return false
	}
	if p.IsSuperuserOrSysadmin {
		return false
	}
	meta := strings.ToLower(p.MetadataJSON)
	return !strings.Contains(meta, `"can_login":true`) && !strings.Contains(meta, `"rolcanlogin":true`) && !strings.Contains(meta, `"login":true`)
}

func isWritePermissionName(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" {
		return false
	}
	// G16: never treat SELECT ALL USER SECURABLES (read-only) as a write permission.
	if upper == "SELECT ALL USER SECURABLES" {
		return false
	}
	if upper == "ALL" || upper == "ALL PRIVILEGES" {
		return true
	}
	for _, kw := range writePermissionKeywords {
		if strings.Contains(upper, kw) {
			return true
		}
	}
	return false
}

func appendAccessRiskRow(out *[]AccessRiskRow, en bool, serverName, dbName, principalName, principalType string, isDisabled, isPriv, isWrite bool, grants, denies int, custodian string) {
	var sev, code, detail string
	switch {
	case isDisabled && isPriv:
		sev, code = "low", "disabled_privileged"
		detail = tern(en, "Disabled account still holds privileged role/flags", "Cuenta deshabilitada que aún conserva privilegios elevados")
	case isPriv && custodian == "":
		sev, code = "high", "privileged_no_custodian"
		detail = tern(en, "Privileged account without assigned custodian", "Cuenta privilegiada sin responsable asignado")
	case isPriv:
		sev, code = "medium", "privileged_account"
		detail = tern(en, "Privileged account (custodian recorded)", "Cuenta privilegiada (con responsable registrado)")
	case isWrite && custodian == "":
		sev, code = "medium", "write_no_custodian"
		detail = tern(en, "Write/DDL permissions without assigned custodian", "Permisos de escritura/DDL sin responsable asignado")
	case denies > 0:
		sev, code = "medium", "deny_override"
		detail = tern(en, fmt.Sprintf("%d explicit DENY rule(s) active", denies), fmt.Sprintf("%d regla(s) DENY explícita(s) activa(s)", denies))
	default:
		return
	}
	if code != "deny_override" && denies > 0 {
		detail += tern(en, fmt.Sprintf(" · %d DENY", denies), fmt.Sprintf(" · %d DENY", denies))
	}
	*out = append(*out, AccessRiskRow{
		Severity:      sev,
		RiskCode:      code,
		ServerName:    serverName,
		DatabaseName:  dbName,
		PrincipalName: principalName,
		PrincipalType: principalType,
		Detail:        detail,
		GrantCount:    grants,
		DenyCount:     denies,
		Custodian:     custodian,
	})
}

func sortAccessRiskRows(out *[]AccessRiskRow) {
	sevRank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.Slice(*out, func(i, j int) bool {
		a, b := (*out)[i], (*out)[j]
		if sevRank[a.Severity] != sevRank[b.Severity] {
			return sevRank[a.Severity] < sevRank[b.Severity]
		}
		if a.ServerName != b.ServerName {
			return strings.ToLower(a.ServerName) < strings.ToLower(b.ServerName)
		}
		return strings.ToLower(a.PrincipalName) < strings.ToLower(b.PrincipalName)
	})
}

func buildAccessRisks(ds Dataset, ic *indexedContext, scopedDBSet, scopedSrvSet map[string]bool, en bool, out *[]AccessRiskRow) {
	// G16: prefer canonical effective access levels computed by Access Governance when supplied.
	if len(ds.EvaluatedAccess) > 0 {
		for _, ev := range ds.EvaluatedAccess {
			if ev.IsRole || ev.IsSystem || ev.LinkedLoginID != "" {
				continue
			}
			if ev.DatabaseID != "" && !scopedDBSet[ev.DatabaseID] {
				continue
			}
			if ev.DatabaseID == "" && !scopedSrvSet[ev.ServerID] {
				continue
			}
			srv := ic.srvByID[ev.ServerID]
			isPriv := ev.AccessLevel == "admin"
			isWrite := ev.AccessLevel == "write"
			appendAccessRiskRow(out, en, srv.Name, ev.DatabaseName, ev.PrincipalName, ev.PrincipalType, ev.IsDisabled, isPriv, isWrite, ev.GrantCount, ev.DenyCount, ev.Custodian)
			if len(ev.AssumableRoles) > 0 {
				sev := "high"
				if strings.TrimSpace(ev.Custodian) != "" {
					sev = "medium"
				}
				rolesText := strings.Join(ev.AssumableRoles, ", ")
				detail := tern(
					en,
					fmt.Sprintf("Can assume powerful role(s) via SET ROLE: %s", rolesText),
					fmt.Sprintf("Puede asumir rol(es) privilegiado(s) vía SET ROLE: %s", rolesText),
				)
				*out = append(*out, AccessRiskRow{
					Severity:      sev,
					RiskCode:      "assumable_powerful_role",
					ServerName:    srv.Name,
					DatabaseName:  ev.DatabaseName,
					PrincipalName: ev.PrincipalName,
					PrincipalType: ev.PrincipalType,
					Detail:        detail,
					GrantCount:    ev.GrantCount,
					DenyCount:     ev.DenyCount,
					Custodian:     ev.Custodian,
				})
			}
		}
		sortAccessRiskRows(out)
		return
	}

	grantsByPr := make(map[string]int)
	deniesByPr := make(map[string]int)
	writeByPr := make(map[string]bool)
	for _, perm := range ds.Permissions {
		if strings.EqualFold(strings.TrimSpace(perm.State), "DENY") {
			deniesByPr[perm.PrincipalID]++
		} else {
			grantsByPr[perm.PrincipalID]++
			if isWritePermissionName(perm.PermissionName) {
				writeByPr[perm.PrincipalID] = true
			}
		}
	}
	privViaRole, writeViaRole := computeTransitiveRoles(ds.Principals, ds.Memberships)

	for _, p := range ds.Principals {
		if isPureRoleDefinition(p) {
			continue
		}
		if p.DatabaseID != "" && !scopedDBSet[p.DatabaseID] {
			continue
		}
		if p.DatabaseID == "" && !scopedSrvSet[p.ServerID] {
			continue
		}
		srv := ic.srvByID[p.ServerID]
		dbName := ""
		if p.DatabaseID != "" {
			dbName = ic.dbByID[p.DatabaseID].Name
		}
		low := strings.ToLower(strings.TrimSpace(p.Name))
		isPriv := p.IsSuperuserOrSysadmin || privViaRole[p.ID] || privilegedRoleSet[low]
		isWrite := writeByPr[p.ID] || writeViaRole[p.ID] || writeRoleSet[low]
		custodian := lookupFallbackCustodian(ic, p.ServerID, dbName, p.Name, false)
		appendAccessRiskRow(out, en, srv.Name, dbName, p.Name, p.PrincipalType, p.IsDisabled, isPriv, isWrite, grantsByPr[p.ID], deniesByPr[p.ID], custodian)
	}
	sortAccessRiskRows(out)
}

func buildFailingJobs(ds Dataset, ic *indexedContext, scopedSrvSet map[string]bool, out *[]FailingJobRow) {
	for _, a := range ds.ActivityStats {
		if !strings.EqualFold(strings.TrimSpace(a.Kind), "job") {
			continue
		}
		if !scopedSrvSet[a.ServerID] {
			continue
		}
		if a.FailCount <= 0 && !strings.EqualFold(strings.TrimSpace(a.LastStatus), "failed") {
			continue
		}
		rate := 0
		if a.RunCount > 0 {
			rate = int((a.FailCount*100 + a.RunCount/2) / a.RunCount)
			if rate > 100 {
				rate = 100
			}
		}
		*out = append(*out, FailingJobRow{
			ServerName:   ic.srvByID[a.ServerID].Name,
			JobName:      a.Name,
			Enabled:      a.Enabled,
			RunCount:     a.RunCount,
			FailCount:    a.FailCount,
			FailRatePct:  rate,
			LastRunAt:    a.LastRunAt,
			LastFailedAt: a.LastFailedAt,
			LastStatus:   a.LastStatus,
			LastError:    a.LastError,
		})
	}
	sort.Slice(*out, func(i, j int) bool {
		a, b := (*out)[i], (*out)[j]
		if a.FailCount != b.FailCount {
			return a.FailCount > b.FailCount
		}
		if a.LastFailedAt != b.LastFailedAt {
			return a.LastFailedAt > b.LastFailedAt
		}
		if a.ServerName != b.ServerName {
			return strings.ToLower(a.ServerName) < strings.ToLower(b.ServerName)
		}
		return strings.ToLower(a.JobName) < strings.ToLower(b.JobName)
	})
}

func formatLastUseCell(verdict, lastAt, obsSince string, restarted, en bool) string {
	switch verdict {
	case storage.ActivityVerdictActive:
		if lastAt != "" {
			if restarted {
				return lastAt + " ↺"
			}
			return lastAt
		}
		return tern(en, "Active", "Activa")
	case storage.ActivityVerdictQuiet:
		label := tern(en, "Idle", "Sin uso")
		if lastAt != "" {
			label = lastAt
		} else if obsSince != "" {
			label = tern(en, "Idle since ", "Sin uso desde ") + obsSince
		}
		if restarted {
			label += " ↺"
		}
		return label
	case storage.ActivityVerdictActiveNoDate:
		return tern(en, "Activity seen", "Con actividad")
	case storage.ActivityVerdictShortWindow:
		return tern(en, "Short window", "Ventana corta")
	default:
		return "—"
	}
}

func filterDatabases(ds Dataset, ic *indexedContext, scope ReportScope, activityByDBID map[string]storage.DatabaseActivitySummary, en bool) ([]storage.DatabaseRecord, []storage.DatabaseRecord, string) {
	srvSet := toSet(scope.ServerIDs)
	dbSet := toSet(scope.DatabaseIDs)
	statusSet := toSet(scope.OperationalStatuses)

	parts := make([]string, 0, 7)
	baseLabel := "Todo el espacio de trabajo"
	if en {
		baseLabel = "Entire workspace"
	}
	switch scope.Mode {
	case ScopeServers:
		if len(srvSet) == 0 {
			if en {
				baseLabel = "All servers"
			} else {
				baseLabel = "Todos los servidores"
			}
		} else if len(srvSet) <= 3 {
			names := make([]string, 0, len(srvSet))
			for id := range srvSet {
				if srv, ok := ic.srvByID[id]; ok && strings.TrimSpace(srv.Name) != "" {
					names = append(names, srv.Name)
				} else {
					names = append(names, id)
				}
			}
			sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
			if len(names) == 1 {
				if en {
					baseLabel = "Server: " + names[0]
				} else {
					baseLabel = "Servidor: " + names[0]
				}
			} else if en {
				baseLabel = "Servers: " + strings.Join(names, ", ")
			} else {
				baseLabel = "Servidores: " + strings.Join(names, ", ")
			}
		} else if en {
			baseLabel = fmt.Sprintf("Selected servers (%d)", len(srvSet))
		} else {
			baseLabel = fmt.Sprintf("Servidores seleccionados (%d)", len(srvSet))
		}
	case ScopeDatabases:
		if len(dbSet) == 0 {
			if en {
				baseLabel = "No databases selected"
			} else {
				baseLabel = "Sin bases seleccionadas"
			}
		} else if len(dbSet) <= 3 {
			names := make([]string, 0, len(dbSet))
			for id := range dbSet {
				if db, ok := ic.dbByID[id]; ok && strings.TrimSpace(db.Name) != "" {
					names = append(names, db.Name)
				} else {
					names = append(names, id)
				}
			}
			sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
			if len(names) == 1 {
				if en {
					baseLabel = "Database: " + names[0]
				} else {
					baseLabel = "Base: " + names[0]
				}
			} else if en {
				baseLabel = "Databases: " + strings.Join(names, ", ")
			} else {
				baseLabel = "Bases: " + strings.Join(names, ", ")
			}
		} else if en {
			baseLabel = fmt.Sprintf("Selected databases (%d)", len(dbSet))
		} else {
			baseLabel = fmt.Sprintf("Bases seleccionadas (%d)", len(dbSet))
		}
	case ScopeApplication:
		name := ic.appsByID[scope.ApplicationID].Name
		if name == "" {
			name = scope.ApplicationID
		}
		if en {
			baseLabel = "Application: " + name
		} else {
			baseLabel = "Aplicación: " + name
		}
	case ScopeBookmarkGroup:
		if en {
			baseLabel = "Bookmark group: " + scope.BookmarkGroup
		} else {
			baseLabel = "Grupo de favoritos: " + scope.BookmarkGroup
		}
	}
	parts = append(parts, baseLabel)
	if len(statusSet) > 0 {
		labels := make([]string, 0, len(statusSet))
		for st := range statusSet {
			labels = append(labels, statusLabel(st, en))
		}
		sort.Slice(labels, func(i, j int) bool { return strings.ToLower(labels[i]) < strings.ToLower(labels[j]) })
		if en {
			parts = append(parts, "Statuses: "+strings.Join(labels, ", "))
		} else {
			parts = append(parts, "Estados: "+strings.Join(labels, ", "))
		}
	}
	if scope.OnlyUnmapped {
		if en {
			parts = append(parts, "Unmapped only")
		} else {
			parts = append(parts, "Solo sin app")
		}
	}
	if scope.OnlyFavorites {
		if en {
			parts = append(parts, "Favorites only")
		} else {
			parts = append(parts, "Solo favoritas")
		}
	}
	if scope.MinInactiveDays > 0 {
		if en {
			parts = append(parts, fmt.Sprintf("Idle ≥ %dd", scope.MinInactiveDays))
		} else {
			parts = append(parts, fmt.Sprintf("Sin uso ≥ %d d", scope.MinInactiveDays))
		}
	}
	if scope.IncludeSystemDBs {
		if en {
			parts = append(parts, "+System DBs")
		} else {
			parts = append(parts, "+BD sistema")
		}
	}
	if scope.IncludeNotVisible {
		if en {
			parts = append(parts, "+Not visible")
		} else {
			parts = append(parts, "+No visibles")
		}
	}
	label := strings.Join(parts, " · ")

	out := make([]storage.DatabaseRecord, 0, len(ds.Databases))
	var notVisible []storage.DatabaseRecord
	for _, db := range ds.Databases {
		srv := ic.srvByID[db.ServerID]
		if !scope.IncludeSystemDBs && IsSystemDatabase(srv.Engine, db.Name) {
			continue
		}
		switch scope.Mode {
		case ScopeServers:
			if len(srvSet) > 0 && !srvSet[db.ServerID] {
				continue
			}
		case ScopeDatabases:
			if !dbSet[db.ID] {
				continue
			}
		case ScopeApplication:
			if scope.ApplicationID == "" || !ic.appIDsByDBID[db.ID][scope.ApplicationID] {
				continue
			}
		case ScopeBookmarkGroup:
			if scope.BookmarkGroup == "" || !ic.bmGroupsByDB[db.ID][scope.BookmarkGroup] {
				continue
			}
		}
		if len(statusSet) > 0 && !statusSet[ic.dbStatusByID[db.ID]] {
			continue
		}
		if scope.OnlyUnmapped && len(ic.appsByDBID[db.ID]) > 0 {
			continue
		}
		if scope.OnlyFavorites && !ic.favDBIDs[db.ID] {
			continue
		}
		if scope.MinInactiveDays > 0 {
			act := activityByDBID[db.ID]
			if act.Verdict != storage.ActivityVerdictQuiet || act.DaysSinceActivity < scope.MinInactiveDays {
				continue
			}
		}
		if !scope.IncludeNotVisible && db.State == storage.DatabaseStateNotVisibleInLastScan {
			notVisible = append(notVisible, db)
			continue
		}
		out = append(out, db)
	}
	return out, notVisible, label
}

func scrubReport(red *exporter.Redactor, summary *ReportSummary, scopeLabel *string, data *ReportData) {
	if red != nil {
		if strings.TrimSpace(summary.WorkspaceName) != "" {
			summary.WorkspaceName = "WORKSPACE_01"
		}
	} else {
		summary.WorkspaceName = scanner.SanitizeSecrets(summary.WorkspaceName)
	}
	*scopeLabel = scrubText(red, *scopeLabel)
	for i := range data.Databases {
		r := &data.Databases[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.ServerHost = scrubHost(red, r.ServerHost)
		r.ServerInstance = scrubHost(red, r.ServerInstance)
		if red != nil {
			r.ServerPort = 0
		}
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.Applications = scrubText(red, r.Applications)
		r.Owner = scrubLogin(red, r.Owner)
		r.Description = scrubText(red, r.Description)
	}
	for i := range data.TopTables {
		r := &data.TopTables[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.SchemaName = scrubText(red, r.SchemaName)
		r.ObjectName = scrubText(red, r.ObjectName)
		r.HeavyColNames = scrubText(red, r.HeavyColNames)
	}
	for i := range data.Blockers {
		r := &data.Blockers[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.ItemName = scrubText(red, r.ItemName)
		r.Detail = scrubText(red, r.Detail)
	}
	for i := range data.Dependencies {
		r := &data.Dependencies[i]
		r.SourceServer = scrubHost(red, r.SourceServer)
		r.SourceDB = scrubText(red, r.SourceDB)
		r.SourceItem = scrubText(red, r.SourceItem)
		r.TargetServer = scrubHost(red, r.TargetServer)
		r.TargetDB = scrubText(red, r.TargetDB)
		r.TargetDetail = scrubText(red, r.TargetDetail)
	}
	for i := range data.Accounts {
		r := &data.Accounts[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.PrincipalName = scrubLogin(red, r.PrincipalName)
		r.Custodian = scrubText(red, r.Custodian)
	}
	for i := range data.AccessRisks {
		r := &data.AccessRisks[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.PrincipalName = scrubLogin(red, r.PrincipalName)
		r.Detail = scrubText(red, r.Detail)
		r.Custodian = scrubText(red, r.Custodian)
	}
	for i := range data.FailingJobs {
		r := &data.FailingJobs[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.JobName = scrubText(red, r.JobName)
		r.LastError = scrubText(red, r.LastError)
	}
	for i := range data.Cleanup {
		r := &data.Cleanup[i]
		r.ServerName = scrubHost(red, r.ServerName)
		r.DatabaseName = scrubText(red, r.DatabaseName)
		r.Reason = scrubText(red, r.Reason)
		r.Applications = scrubText(red, r.Applications)
	}
}

func qualifiedName(schema, name string) string {
	s := strings.TrimSpace(schema)
	n := strings.TrimSpace(name)
	if s == "" {
		return n
	}
	return s + "." + n
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		if t := strings.TrimSpace(s); t != "" {
			m[t] = true
		}
	}
	return m
}

func formatSizeMB(mb float64) string {
	if mb <= 0 {
		return "0 MB"
	}
	if mb < 0.1 {
		kb := mb * 1024
		if kb < 1 {
			return "< 1 KB"
		}
		return fmt.Sprintf("%.0f KB", kb)
	}
	if mb < 10 {
		return fmt.Sprintf("%.2f MB", mb)
	}
	if mb < 1024 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	gb := mb / 1024
	if gb < 1024 {
		return fmt.Sprintf("%.2f GB", gb)
	}
	return fmt.Sprintf("%.2f TB", gb/1024)
}

func formatBreakdown(dataMB, indexMB, logMB, freeMB float64, en bool) string {
	parts := make([]string, 0, 4)
	if dataMB > 0 {
		if en {
			parts = append(parts, "Data "+formatSizeMB(dataMB))
		} else {
			parts = append(parts, "Datos "+formatSizeMB(dataMB))
		}
	}
	if indexMB > 0 {
		if en {
			parts = append(parts, "Idx "+formatSizeMB(indexMB))
		} else {
			parts = append(parts, "Índ "+formatSizeMB(indexMB))
		}
	}
	if logMB > 0 {
		parts = append(parts, "Log "+formatSizeMB(logMB))
	}
	if freeMB > 0 {
		if en {
			parts = append(parts, "Free "+formatSizeMB(freeMB))
		} else {
			parts = append(parts, "Libre "+formatSizeMB(freeMB))
		}
	}
	return strings.Join(parts, " · ")
}

func statusLabel(status string, en bool) string {
	switch status {
	case "active":
		if en {
			return "Active"
		}
		return "Activa"
	case "testing":
		if en {
			return "Testing"
		}
		return "Pruebas"
	case "backup":
		if en {
			return "Backup"
		}
		return "Respaldo"
	case "unused":
		if en {
			return "Unused"
		}
		return "Sin uso"
	case "deprecated":
		if en {
			return "Deprecated"
		}
		return "Obsoleta"
	case "decommissioned":
		if en {
			return "Decommissioned"
		}
		return "Dada de baja"
	default:
		if en {
			return "Unclassified"
		}
		return "Sin clasificar"
	}
}

func defaultReportTitle(template string, en bool) string {
	switch template {
	case TemplateMigration:
		if en {
			return "Migration & Port Readiness Sheet"
		}
		return "Ficha de Migración / Port"
	case TemplateCleanup:
		if en {
			return "Coverage & Cleanup Candidates Report"
		}
		return "Reporte de Cobertura y Candidatas a Limpieza"
	case TemplateCustom:
		if en {
			return "Custom Catalog Report"
		}
		return "Reporte Personalizado de Catálogo"
	default:
		if en {
			return "Master Database Inventory & Capacity Report"
		}
		return "Inventario Maestro de Bases de Datos y Capacidad"
	}
}

func inventoryColLabel(col string, en bool) string {
	switch col {
	case "server":
		if en {
			return "Server"
		}
		return "Servidor"
	case "server_host":
		return "Host / IP"
	case "server_port":
		if en {
			return "Port"
		}
		return "Puerto"
	case "server_instance":
		if en {
			return "Instance"
		}
		return "Instancia"
	case "engine":
		if en {
			return "Engine"
		}
		return "Motor"
	case "database":
		if en {
			return "Database"
		}
		return "Base de datos"
	case "operational_status":
		if en {
			return "Status"
		}
		return "Estado"
	case "applications":
		if en {
			return "Applications"
		}
		return "Aplicaciones"
	case "owner":
		if en {
			return "Owner"
		}
		return "Propietario"
	case "description":
		if en {
			return "Description"
		}
		return "Descripción"
	case "size_total":
		if en {
			return "Size"
		}
		return "Peso"
	case "size_breakdown":
		if en {
			return "Breakdown"
		}
		return "Desglose"
	case "objects_count":
		if en {
			return "Tables"
		}
		return "Tablas"
	case "routines_count":
		if en {
			return "Routines"
		}
		return "Rutinas"
	case "activity":
		if en {
			return "Reads / Writes"
		}
		return "Lecturas / Escrituras"
	case "last_use":
		if en {
			return "Last use"
		}
		return "Último uso"
	case "days_inactive":
		if en {
			return "Idle days"
		}
		return "Días sin uso"
	case "sessions":
		if en {
			return "Sessions"
		}
		return "Sesiones"
	case "last_scanned":
		if en {
			return "Last seen"
		}
		return "Último escaneo"
	default:
		return col
	}
}

func inventoryColHint(col string, en bool) string {
	switch col {
	case "server_host":
		if en {
			return "Registered server hostname or IP address (anonymized when host redaction is active)."
		}
		return "Nombre de host o dirección IP registrada del servidor (se anonimiza al activar privacidad)."
	case "server_port":
		if en {
			return "Configured TCP port for the server connection."
		}
		return "Puerto TCP configurado para la conexión al servidor."
	case "server_instance":
		if en {
			return "Named database instance when configured (e.g. SQL Server named instance)."
		}
		return "Instancia con nombre configurada (por ejemplo en SQL Server)."
	case "routines_count":
		if en {
			return "Total stored procedures, functions, and triggers cataloged in this database."
		}
		return "Cantidad total de procedimientos almacenados (SPs), funciones y triggers catalogados en la base."
	case "activity":
		if en {
			return "Cumulative read and write counters reported by the engine since the last restart."
		}
		return "Contadores acumulados de lecturas y escrituras reportados por el motor desde el último reinicio."
	case "last_use":
		if en {
			return "Latest read, write, or scan-to-scan observed activity timestamp (↺ marks a later engine restart)."
		}
		return "Última fecha de lectura, escritura o actividad observada entre escaneos (↺ indica reinicio del motor posterior)."
	case "sessions":
		if en {
			return "Active connections to this database captured at the time of the last scan."
		}
		return "Conexiones activas hacia esta base de datos capturadas en el momento del último escaneo."
	default:
		return ""
	}
}

func inventoryColValue(row DatabaseRow, col string, en bool) string {
	switch col {
	case "server":
		return row.ServerName
	case "server_host":
		return row.ServerHost
	case "server_port":
		if row.ServerPort <= 0 {
			return "—"
		}
		return strconv.Itoa(row.ServerPort)
	case "server_instance":
		return row.ServerInstance
	case "engine":
		return strings.ToUpper(row.Engine)
	case "database":
		return row.DatabaseName
	case "operational_status":
		return statusLabel(row.OperationalStatus, en)
	case "applications":
		return row.Applications
	case "owner":
		return row.Owner
	case "description":
		return row.Description
	case "size_total":
		if !row.SizeMeasured && row.SizeMB <= 0 {
			return tern(en, "Not measured", "Sin medir")
		}
		return formatSizeMB(row.SizeMB)
	case "size_breakdown":
		return formatBreakdown(row.DataMB, row.IndexMB, row.LogMB, row.FreeMB, en)
	case "objects_count":
		return strconv.Itoa(row.ObjectsCount)
	case "routines_count":
		return strconv.Itoa(row.RoutinesCount)
	case "activity":
		if row.ReadOps == 0 && row.WriteOps == 0 {
			return "—"
		}
		return fmt.Sprintf("%d / %d", row.ReadOps, row.WriteOps)
	case "last_use":
		return formatLastUseCell(row.ActivityVerdict, row.LastActivityAt, row.ObservationSince, row.RestartedAfterLastUse, en)
	case "days_inactive":
		if row.DaysSinceActivity < 0 {
			return "—"
		}
		return strconv.Itoa(row.DaysSinceActivity)
	case "sessions":
		return strconv.Itoa(row.ActiveSessions)
	case "last_scanned":
		return row.LastScannedAt
	default:
		return ""
	}
}
