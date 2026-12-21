package app

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/storage"
)

// LineageJob is a scheduled job whose step text calls a routine (directly or through Via).
type LineageJob struct {
	Name     string                      `json:"name"`
	StepName string                      `json:"step_name"`
	Via      string                      `json:"via"`
	Activity *storage.ActivityStatRecord `json:"activity"`
}

// LineageRoutine says where a routine takes data from, where it puts it and how often it runs.
type LineageRoutine struct {
	RoutineID    string                      `json:"routine_id"`
	DatabaseID   string                      `json:"database_id"`
	DatabaseName string                      `json:"database_name"`
	SchemaName   string                      `json:"schema_name"`
	Name         string                      `json:"name"`
	RoutineType  string                      `json:"routine_type"`
	Reads         []string                    `json:"reads"`
	Writes        []string                    `json:"writes"`
	External      []string                    `json:"external"`
	Calls         []string                    `json:"calls"`
	CalledBy      []string                    `json:"called_by"`
	TriggeredBy   string                      `json:"triggered_by,omitempty"`
	TriggerEvent  string                      `json:"trigger_event,omitempty"`
	HasDynamicSQL bool                        `json:"has_dynamic_sql,omitempty"`
	Jobs          []LineageJob                `json:"jobs"`
	Activity      *storage.ActivityStatRecord `json:"activity"`
}

// ObjectLineage answers "what builds this table and what does it feed".
type ObjectLineage struct {
	ObjectID     string           `json:"object_id"`
	DatabaseName string           `json:"database_name"`
	SchemaName   string           `json:"schema_name"`
	Name         string           `json:"name"`
	Writers      []LineageRoutine `json:"writers"`
	Readers      []LineageRoutine `json:"readers"`
	Triggers     []LineageRoutine `json:"triggers"`
	// False when the last scan could not read that kind of statistics (permissions or engine).
	RoutineStatsCaptured bool `json:"routine_stats_captured"`
	JobStatsCaptured     bool `json:"job_stats_captured"`
}

// ServerActivity is what the last scans learned about routine executions and scheduled jobs.
// An empty *CapturedAt means that kind could not be read; *Notes carry codes ("code" or
// "code|parameter") saying why, or what is missing from what was read, so the UI can explain how
// to enable it.
type ServerActivity struct {
	Stats             []storage.ActivityStatRecord    `json:"stats"`
	RoutineCapturedAt string                          `json:"routine_captured_at"`
	JobCapturedAt     string                          `json:"job_captured_at"`
	RoutineNotes      []string                        `json:"routine_notes"`
	JobNotes          []string                        `json:"job_notes"`
	DatabaseUsage     []storage.ObjectUsageStatRecord `json:"database_usage"`
	TableUsage        []storage.ObjectUsageStatRecord `json:"table_usage"`
	UsageCapturedAt   string                          `json:"usage_captured_at"`
	UsageNotes        []string                        `json:"usage_notes"`
	ServerStartedAt   string                          `json:"server_started_at"`
}

// GetServerActivity returns how often routines ran, which scheduled jobs failed, and
// database/table last-use (DML) and structural change (DDL) statistics from the last scan.
func (s *Service) GetServerActivity(serverID string) (ServerActivity, error) {
	if err := s.requireUnlocked(); err != nil {
		return ServerActivity{}, err
	}
	id := strings.TrimSpace(serverID)
	if id == "" {
		return ServerActivity{}, errors.New("serverID is required")
	}
	ctx := s.baseContext()
	st := s.activeStore()
	stats, err := st.ListActivityStats(ctx, id)
	if err != nil {
		return ServerActivity{}, err
	}
	caps, err := st.ListActivityCaptures(ctx, id)
	if err != nil {
		return ServerActivity{}, err
	}
	dbUsage, err := st.ListObjectUsageStats(ctx, id, "database")
	if err != nil {
		return ServerActivity{}, err
	}
	tblUsage, err := st.ListObjectUsageStats(ctx, id, "table")
	if err != nil {
		return ServerActivity{}, err
	}

	var serverStartedAt string
	usageNotes := make([]string, 0, len(caps["usage"].Notes))
	for _, note := range caps["usage"].Notes {
		if strings.HasPrefix(note, "server_started_at|") {
			serverStartedAt = strings.TrimSpace(strings.TrimPrefix(note, "server_started_at|"))
			continue
		}
		usageNotes = append(usageNotes, note)
	}

	usageUnavailable := false
	for _, note := range usageNotes {
		switch note {
		case "mssql_usage_needs_view_server_state", "mssql_usage_unavailable", "mysql_usage_unavailable", "pg_usage_unavailable":
			usageUnavailable = true
		}
	}

	usageCapturedAt := caps["usage"].CapturedAt
	if usageCapturedAt == "" && !usageUnavailable && len(dbUsage) > 0 {
		usageCapturedAt = dbUsage[0].CapturedAt
	}

	// Ensure every cataloged database appears in DatabaseUsage when DML usage capture actually succeeded,
	// so databases with zero recorded reads/writes are explicitly visible for discarding.
	if usageCapturedAt != "" && !usageUnavailable {
		dbs, dbErr := st.ListDatabases(ctx, id)
		if dbErr == nil && len(dbs) > 0 {
			seen := make(map[string]bool, len(dbUsage))
			for _, u := range dbUsage {
				seen[strings.ToLower(strings.TrimSpace(u.DatabaseName))] = true
			}
			for _, db := range dbs {
				low := strings.ToLower(strings.TrimSpace(db.Name))
				if low == "" || seen[low] {
					continue
				}
				seen[low] = true
				dbUsage = append(dbUsage, storage.ObjectUsageStatRecord{
					ID:           "usgdb-empty-" + db.ID,
					ServerID:     id,
					Scope:        "database",
					DatabaseName: db.Name,
					StatsSince:   serverStartedAt,
					CapturedAt:   usageCapturedAt,
				})
			}
			sort.Slice(dbUsage, func(i, j int) bool {
				return strings.ToLower(dbUsage[i].DatabaseName) < strings.ToLower(dbUsage[j].DatabaseName)
			})
		}
	}

	if dbUsage == nil {
		dbUsage = []storage.ObjectUsageStatRecord{}
	}
	if tblUsage == nil {
		tblUsage = []storage.ObjectUsageStatRecord{}
	}

	return ServerActivity{
		Stats:             stats,
		RoutineCapturedAt: caps["routine"].CapturedAt,
		JobCapturedAt:     caps["job"].CapturedAt,
		RoutineNotes:      caps["routine"].Notes,
		JobNotes:          caps["job"].Notes,
		DatabaseUsage:     dbUsage,
		TableUsage:        tblUsage,
		UsageCapturedAt:   usageCapturedAt,
		UsageNotes:        usageNotes,
		ServerStartedAt:   serverStartedAt,
	}, nil
}

// GetObjectLineage lists the routines that write a table (what builds it) and the ones that read it
// (what it feeds), including routines of other databases on the same server that reference it.
func (s *Service) GetObjectLineage(objectID string) (ObjectLineage, error) {
	if err := s.requireUnlocked(); err != nil {
		return ObjectLineage{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	obj, err := st.GetDBObjectByID(ctx, strings.TrimSpace(objectID))
	if err != nil {
		return ObjectLineage{}, err
	}
	db, err := st.GetDatabase(ctx, obj.DatabaseID)
	if err != nil {
		return ObjectLineage{}, err
	}
	lc, err := newLineageContext(ctx, st, db.ServerID)
	if err != nil {
		return ObjectLineage{}, err
	}
	out := ObjectLineage{
		ObjectID: obj.ID, DatabaseName: db.Name, SchemaName: obj.SchemaName, Name: obj.Name,
		Writers: []LineageRoutine{}, Readers: []LineageRoutine{}, Triggers: []LineageRoutine{},
		RoutineStatsCaptured: lc.routineStats, JobStatsCaptured: lc.jobStats,
	}

	add := func(srcDB storage.DatabaseRecord, hits []analyzer.RoutineHit) error {
		for _, hit := range hits {
			rt, err := lc.routine(srcDB.ID, hit.RoutineID)
			if err != nil {
				return err
			}
			lr, err := lc.describe(srcDB, rt, obj.ID)
			if err != nil {
				return err
			}
			if hit.AccessKind == "WRITE" {
				out.Writers = append(out.Writers, lr)
			} else {
				out.Readers = append(out.Readers, lr)
			}
		}
		return nil
	}

	objects, err := lc.objects(db.ID)
	if err != nil {
		return ObjectLineage{}, err
	}
	target := storage.QualifiedObjectName(obj.SchemaName, obj.Name)
	sameName := 0
	for _, o := range objects {
		if strings.EqualFold(o.Name, obj.Name) {
			sameName++
		}
	}
	if sameName <= 1 { // unique name: unqualified references are safe to count
		target = obj.Name
	}
	routines, err := lc.routines(db.ID)
	if err != nil {
		return ObjectLineage{}, err
	}
	// Separate triggers attached to obj and analyze trigger bodies without their ON <table> header.
	triggerOnObj := map[string]bool{}
	scanRoutines := make([]storage.RoutineRecord, 0, len(routines))
	for _, rt := range routines {
		if analyzer.IsTriggerRoutine(rt) {
			meta := analyzer.ParseTriggerMetadata(lc.engine, rt)
			if meta.TargetTable != "" && strings.EqualFold(meta.TargetTable, obj.Name) &&
				(meta.TargetSchema == "" || obj.SchemaName == "" || strings.EqualFold(meta.TargetSchema, obj.SchemaName)) {
				triggerOnObj[rt.ID] = true
				lr, err := lc.describe(db, rt, obj.ID)
				if err != nil {
					return ObjectLineage{}, err
				}
				out.Triggers = append(out.Triggers, lr)
			}
			rtCopy := rt
			rtCopy.Definition = meta.Body
			scanRoutines = append(scanRoutines, rtCopy)
			continue
		}
		scanRoutines = append(scanRoutines, rt)
	}
	otherDBs := make(map[string]bool, len(lc.dbs))
	for _, d := range lc.dbs {
		if d.ID != db.ID && !strings.EqualFold(d.Name, db.Name) {
			otherDBs[strings.ToLower(strings.TrimSpace(d.Name))] = true
		}
	}
	hits := analyzer.FindRoutinesReferencingForDB(lc.engine, db.Name, otherDBs, target, "", scanRoutines)
	filteredHits := make([]analyzer.RoutineHit, 0, len(hits))
	for _, h := range hits {
		if triggerOnObj[h.RoutineID] && h.AccessKind != "WRITE" {
			continue
		}
		filteredHits = append(filteredHits, h)
	}
	if err := add(db, filteredHits); err != nil {
		return ObjectLineage{}, err
	}

	// Other databases: only routines with a parsed db-qualified reference to this object.
	for _, other := range lc.dbs {
		if other.ID == db.ID {
			continue
		}
		refs, err := st.ListCodeReferences(ctx, other.ID)
		if err != nil {
			return ObjectLineage{}, err
		}
		sources := map[string]bool{}
		for _, r := range refs {
			if r.TargetServerRaw == "" && strings.EqualFold(r.TargetDBRaw, db.Name) && strings.EqualFold(r.TargetObjectRaw, obj.Name) &&
				(r.TargetSchemaRaw == "" || strings.EqualFold(r.TargetSchemaRaw, obj.SchemaName)) {
				sources[strings.ToLower(r.SourceRoutineOrObjectName)] = true
			}
		}
		if len(sources) == 0 {
			continue
		}
		all, err := lc.routines(other.ID)
		if err != nil {
			return ObjectLineage{}, err
		}
		var subset []storage.RoutineRecord
		for _, rt := range all {
			if sources[strings.ToLower(storage.QualifiedObjectName(rt.SchemaName, rt.Name))] || sources[strings.ToLower(rt.Name)] {
				subset = append(subset, rt)
			}
		}
		if err := add(other, analyzer.FindRoutinesReferencingForDB(lc.engine, db.Name, otherDBs, obj.Name, "", subset)); err != nil {
			return ObjectLineage{}, err
		}
	}
	return out, nil
}

// GetRoutineLineage says what a routine reads, what it writes, who calls it and how often it runs.
func (s *Service) GetRoutineLineage(routineID string) (LineageRoutine, error) {
	if err := s.requireUnlocked(); err != nil {
		return LineageRoutine{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	rt, err := st.GetRoutineByID(ctx, strings.TrimSpace(routineID))
	if err != nil {
		return LineageRoutine{}, err
	}
	db, err := st.GetDatabase(ctx, rt.DatabaseID)
	if err != nil {
		return LineageRoutine{}, err
	}
	lc, err := newLineageContext(ctx, st, db.ServerID)
	if err != nil {
		return LineageRoutine{}, err
	}
	return lc.describe(db, rt, "")
}

type lineageJobStep struct {
	jobName, stepName, command, targetDB string
}

// lineageContext caches the per-server catalog pieces a lineage answer needs.
type lineageContext struct {
	ctx          context.Context
	st           *storage.Store
	engine       storage.EngineKind
	dbs          []storage.DatabaseRecord
	objectsByDB  map[string][]storage.DBObjectRecord
	routinesByDB map[string][]storage.RoutineRecord
	refsByDB     map[string][]storage.CodeReferenceRecord
	routineStat  map[string]*storage.ActivityStatRecord // lower(db|schema|name)
	jobStat      map[string]*storage.ActivityStatRecord // lower(job name)
	jobSteps     []lineageJobStep
	routineStats bool
	jobStats     bool
}

func newLineageContext(ctx context.Context, st *storage.Store, serverID string) (*lineageContext, error) {
	lc := &lineageContext{
		ctx: ctx, st: st,
		objectsByDB:  map[string][]storage.DBObjectRecord{},
		routinesByDB: map[string][]storage.RoutineRecord{},
		refsByDB:     map[string][]storage.CodeReferenceRecord{},
		routineStat:  map[string]*storage.ActivityStatRecord{},
		jobStat:      map[string]*storage.ActivityStatRecord{},
	}
	if srv, err := st.GetServer(ctx, serverID); err == nil {
		lc.engine = srv.Engine
	}
	var err error
	if lc.dbs, err = st.ListDatabases(ctx, serverID); err != nil {
		return nil, err
	}
	stats, err := st.ListActivityStats(ctx, serverID)
	if err != nil {
		return nil, err
	}
	for i := range stats {
		a := &stats[i]
		if a.Kind == "job" {
			lc.jobStat[strings.ToLower(a.Name)] = a
		} else {
			lc.routineStat[strings.ToLower(a.DatabaseName+"|"+a.SchemaName+"|"+a.Name)] = a
		}
	}
	caps, err := st.ListActivityCaptures(ctx, serverID)
	if err != nil {
		return nil, err
	}
	lc.routineStats, lc.jobStats = caps["routine"].CapturedAt != "", caps["job"].CapturedAt != ""
	links, err := st.ListExternalLinks(ctx, serverID)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		if l.LinkType != "job_step" {
			continue
		}
		var meta struct {
			JobName string `json:"job_name"`
		}
		_ = json.Unmarshal([]byte(l.MetadataJSON), &meta)
		step := lineageJobStep{jobName: meta.JobName, stepName: l.Name, command: l.TargetRaw, targetDB: l.TargetDB}
		if step.jobName == "" {
			step.jobName, _, _ = strings.Cut(l.Name, " / ")
		}
		lc.jobSteps = append(lc.jobSteps, step)
	}
	return lc, nil
}

func (lc *lineageContext) objects(dbID string) ([]storage.DBObjectRecord, error) {
	if v, ok := lc.objectsByDB[dbID]; ok {
		return v, nil
	}
	v, err := lc.st.ListDBObjects(lc.ctx, dbID)
	if err == nil {
		lc.objectsByDB[dbID] = v
	}
	return v, err
}

func (lc *lineageContext) routines(dbID string) ([]storage.RoutineRecord, error) {
	if v, ok := lc.routinesByDB[dbID]; ok {
		return v, nil
	}
	v, err := lc.st.ListRoutines(lc.ctx, dbID)
	if err == nil {
		lc.routinesByDB[dbID] = v
	}
	return v, err
}

func (lc *lineageContext) routine(dbID, routineID string) (storage.RoutineRecord, error) {
	all, err := lc.routines(dbID)
	if err != nil {
		return storage.RoutineRecord{}, err
	}
	for _, rt := range all {
		if rt.ID == routineID {
			return rt, nil
		}
	}
	return storage.RoutineRecord{}, errors.New("routine not found: " + routineID)
}

func (lc *lineageContext) refs(dbID string) ([]storage.CodeReferenceRecord, error) {
	if v, ok := lc.refsByDB[dbID]; ok {
		return v, nil
	}
	v, err := lc.st.ListCodeReferences(lc.ctx, dbID)
	if err == nil {
		lc.refsByDB[dbID] = v
	}
	return v, err
}

// jobsCalling returns the job steps whose command names the routine in this database.
func (lc *lineageContext) jobsCalling(db storage.DatabaseRecord, routineName, via string) []LineageJob {
	var out []LineageJob
	for _, step := range lc.jobSteps {
		if !analyzer.Mentions(step.command, routineName) {
			continue
		}
		if step.targetDB != "" && !strings.EqualFold(step.targetDB, db.Name) && !analyzer.Mentions(step.command, db.Name) {
			continue
		}
		out = append(out, LineageJob{Name: step.jobName, StepName: step.stepName, Via: via, Activity: lc.jobStat[strings.ToLower(step.jobName)]})
	}
	return out
}

// describe builds the lineage of one routine; focusObjectID is left out of its read/write lists.
func (lc *lineageContext) describe(db storage.DatabaseRecord, rt storage.RoutineRecord, focusObjectID string) (LineageRoutine, error) {
	out := LineageRoutine{
		RoutineID: rt.ID, DatabaseID: db.ID, DatabaseName: db.Name, SchemaName: rt.SchemaName, Name: rt.Name, RoutineType: rt.RoutineType,
		Reads: []string{}, Writes: []string{}, External: []string{}, Calls: []string{}, CalledBy: []string{}, Jobs: []LineageJob{},
		Activity: lc.routineStat[strings.ToLower(db.Name+"|"+rt.SchemaName+"|"+rt.Name)],
	}
	objects, err := lc.objects(db.ID)
	if err != nil {
		return out, err
	}
	all, err := lc.routines(db.ID)
	if err != nil {
		return out, err
	}
	var catalogFuncs []storage.RoutineRecord
	for _, r := range all {
		if strings.Contains(strings.ToUpper(r.RoutineType), "FUNCTION") {
			catalogFuncs = append(catalogFuncs, r)
		}
	}
	an := analyzer.AnalyzeRoutineExecution(lc.engine, rt, catalogFuncs)
	out.HasDynamicSQL = an.HasDynamicSQL
	if an.Trigger.IsTrigger {
		if an.Trigger.TargetTable != "" {
			out.TriggeredBy = storage.QualifiedObjectName(an.Trigger.TargetSchema, an.Trigger.TargetTable)
		}
		out.TriggerEvent = an.Trigger.EventLabel
	}
	callSeen := map[string]bool{}
	for _, c := range an.Calls {
		parts := []string{}
		for _, p := range []string{c.TargetDB, c.TargetSchema, c.TargetName} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		label := strings.Join(parts, ".")
		if label != "" && !callSeen[strings.ToLower(label)] {
			callSeen[strings.ToLower(label)] = true
			out.Calls = append(out.Calls, label)
		}
	}

	accessBody := rt.Definition
	if an.Trigger.IsTrigger {
		accessBody = an.Trigger.Body
	}
	otherDBs := make(map[string]bool, len(lc.dbs))
	for _, d := range lc.dbs {
		if d.ID != db.ID && !strings.EqualFold(d.Name, db.Name) {
			otherDBs[strings.ToLower(strings.TrimSpace(d.Name))] = true
		}
	}
	reads, writes := analyzer.TableAccessForDB(lc.engine, accessBody, db.Name, otherDBs, objects)
	for _, o := range reads {
		if o.ID != focusObjectID {
			out.Reads = append(out.Reads, storage.QualifiedObjectName(o.SchemaName, o.Name))
		}
	}
	for _, o := range writes {
		if o.ID != focusObjectID {
			out.Writes = append(out.Writes, storage.QualifiedObjectName(o.SchemaName, o.Name))
		}
	}

	refs, err := lc.refs(db.ID)
	if err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, r := range refs {
		src := r.SourceRoutineOrObjectName
		if !strings.EqualFold(src, rt.SchemaName+"."+rt.Name) && !strings.EqualFold(src, rt.Name) {
			continue
		}
		parts := []string{}
		for _, p := range []string{r.TargetServerRaw, r.TargetDBRaw, r.TargetSchemaRaw, r.TargetObjectRaw} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		target := strings.Join(parts, ".")
		if target != "" && !seen[strings.ToLower(target)] {
			seen[strings.ToLower(target)] = true
			out.External = append(out.External, target)
		}
	}

	out.Jobs = lc.jobsCalling(db, rt.Name, "")
	for _, caller := range all {
		if caller.ID == rt.ID || !analyzer.Mentions(analyzer.StripSQLComments(caller.Definition), rt.Name) {
			continue
		}
		name := storage.QualifiedObjectName(caller.SchemaName, caller.Name)
		out.CalledBy = append(out.CalledBy, name)
		// One level up is enough to find the job behind a wrapper procedure.
		out.Jobs = append(out.Jobs, lc.jobsCalling(db, caller.Name, name)...)
	}
	sort.Strings(out.Reads)
	sort.Strings(out.Writes)
	sort.Strings(out.Calls)
	sort.Strings(out.CalledBy)
	return out, nil
}
