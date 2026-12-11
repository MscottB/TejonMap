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
	Reads        []string                    `json:"reads"`
	Writes       []string                    `json:"writes"`
	External     []string                    `json:"external"`
	CalledBy     []string                    `json:"called_by"`
	Jobs         []LineageJob                `json:"jobs"`
	Activity     *storage.ActivityStatRecord `json:"activity"`
}

// ObjectLineage answers "what builds this table and what does it feed".
type ObjectLineage struct {
	ObjectID     string           `json:"object_id"`
	DatabaseName string           `json:"database_name"`
	SchemaName   string           `json:"schema_name"`
	Name         string           `json:"name"`
	Writers      []LineageRoutine `json:"writers"`
	Readers      []LineageRoutine `json:"readers"`
	// False when the last scan could not read that kind of statistics (permissions or engine).
	RoutineStatsCaptured bool `json:"routine_stats_captured"`
	JobStatsCaptured     bool `json:"job_stats_captured"`
}

// ServerActivity is what the last scans learned about routine executions and scheduled jobs.
// An empty *CapturedAt means that kind could not be read; *Notes carry codes ("code" or
// "code|parameter") saying why, or what is missing from what was read, so the UI can explain how
// to enable it.
type ServerActivity struct {
	Stats             []storage.ActivityStatRecord `json:"stats"`
	RoutineCapturedAt string                       `json:"routine_captured_at"`
	JobCapturedAt     string                       `json:"job_captured_at"`
	RoutineNotes      []string                     `json:"routine_notes"`
	JobNotes          []string                     `json:"job_notes"`
}

// GetServerActivity returns how often routines ran and which scheduled jobs failed, as captured by the last scan.
func (s *Service) GetServerActivity(serverID string) (ServerActivity, error) {
	if err := s.requireUnlocked(); err != nil {
		return ServerActivity{}, err
	}
	id := strings.TrimSpace(serverID)
	if id == "" {
		return ServerActivity{}, errors.New("serverID is required")
	}
	stats, err := s.activeStore().ListActivityStats(s.baseContext(), id)
	if err != nil {
		return ServerActivity{}, err
	}
	caps, err := s.activeStore().ListActivityCaptures(s.baseContext(), id)
	if err != nil {
		return ServerActivity{}, err
	}
	return ServerActivity{
		Stats:             stats,
		RoutineCapturedAt: caps["routine"].CapturedAt,
		JobCapturedAt:     caps["job"].CapturedAt,
		RoutineNotes:      caps["routine"].Notes,
		JobNotes:          caps["job"].Notes,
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
		Writers: []LineageRoutine{}, Readers: []LineageRoutine{},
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
	if err := add(db, analyzer.FindRoutinesReferencing(target, "", routines)); err != nil {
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
		if err := add(other, analyzer.FindRoutinesReferencing(obj.Name, "", subset)); err != nil {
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
		Reads: []string{}, Writes: []string{}, External: []string{}, CalledBy: []string{}, Jobs: []LineageJob{},
		Activity: lc.routineStat[strings.ToLower(db.Name+"|"+rt.SchemaName+"|"+rt.Name)],
	}
	objects, err := lc.objects(db.ID)
	if err != nil {
		return out, err
	}
	reads, writes := analyzer.TableAccess(rt.Definition, objects)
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
	all, err := lc.routines(db.ID)
	if err != nil {
		return out, err
	}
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
	sort.Strings(out.CalledBy)
	return out, nil
}
