package analyzer

import (
	"regexp"
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

// TriggerMetadata describes which table and DML event fires a trigger, plus its executable body
// (with the CREATE TRIGGER ... ON <table> header removed so TableAccess does not misclassify ON <table>).
type TriggerMetadata struct {
	IsTrigger           bool
	TargetSchema        string
	TargetTable         string
	Timing              string
	Events              []string
	EventLabel          string
	TargetRoutineSchema string
	TargetRoutineName   string
	Body                string
}

// RoutineCallRef represents a direct static invocation of another stored procedure or function.
type RoutineCallRef struct {
	TargetDB     string
	TargetSchema string
	TargetName   string
	CallKind     string // "exec" | "call" | "perform" | "trigger_fn" | "function"
}

// RoutineAnalysis holds static execution metadata for a procedure, function, or trigger.
type RoutineAnalysis struct {
	Trigger       TriggerMetadata
	Calls         []RoutineCallRef
	HasDynamicSQL bool
}

// CrossDBObjectHit represents a matched table/view in another database on the same server.
type CrossDBObjectHit struct {
	DatabaseID   string
	DatabaseName string
	Object       storage.DBObjectRecord
	AccessKind   string // "WRITE" | "READ"
}

const (
	qualifiedIdentRe            = identPart + `(?:\s*\.\s*` + identPart + `){0,2}`
	qualifiedIdentEmptyMiddleRe = identPart + `(?:\s*\.\s*(?:` + identPart + `)?\s*\.\s*` + identPart + `|\s*\.\s*` + identPart + `)?`
)

var (
	mysqlTriggerCommentRe = regexp.MustCompile(`(?im)^\s*--\s*(BEFORE|AFTER)\s+(INSERT|UPDATE|DELETE)\s+ON\s+([^\r\n]+?)\s*$`)
	mysqlCreateTriggerRe  = regexp.MustCompile(`(?is)\bCREATE\s+(?:DEFINER\s*=\s*\S+\s+)?TRIGGER\s+` + qualifiedIdentRe + `\s+(BEFORE|AFTER)\s+(INSERT|UPDATE|DELETE)\s+ON\s+(` + qualifiedIdentRe + `)\s+FOR\s+EACH\s+ROW\b`)
	pgCreateTriggerRe     = regexp.MustCompile(`(?is)\bCREATE\s+(?:OR\s+REPLACE\s+)?(?:CONSTRAINT\s+)?TRIGGER\s+` + qualifiedIdentRe + `\s+(BEFORE|AFTER|INSTEAD\s+OF)\s+(.+?)\s+ON\s+(` + qualifiedIdentRe + `)(?:\s|FOR\b|FROM\b|DEFERRABLE\b|NOT\b|INITIALLY\b|WHEN\b|EXECUTE\b|$)`)
	pgTriggerExecFnRe     = regexp.MustCompile(`(?is)\bEXECUTE\s+(?:FUNCTION|PROCEDURE)\s+(` + qualifiedIdentRe + `)\s*\(`)
	mssqlCreateTriggerRe  = regexp.MustCompile(`(?is)\b(?:CREATE|ALTER)\s+(?:OR\s+ALTER\s+)?TRIGGER\s+` + qualifiedIdentRe + `\s+ON\s+(` + qualifiedIdentRe + `)\s+(?:WITH\s+[^()]+?\s+)?(FOR|AFTER|INSTEAD\s+OF)\s+((?:INSERT|UPDATE|DELETE)(?:\s*,\s*(?:INSERT|UPDATE|DELETE))*)(?:\s+WITH\s+APPEND)?(?:\s+NOT\s+FOR\s+REPLICATION)?\s+AS\b`)
	mssqlTriggerSigRe     = regexp.MustCompile(`(?is)^\s*ON\s+(` + qualifiedIdentRe + `)\s+(AFTER|INSTEAD\s+OF|FOR)(?:\s+(.*))?$`)

	// Routine call patterns (evaluated against comment-stripped, string-blanked SQL).
	mssqlExecRe       = regexp.MustCompile(`(?i)\b(?:EXEC|EXECUTE)\s+(?:@[A-Za-z0-9_]+\s*=\s*)?(` + qualifiedIdentEmptyMiddleRe + `)`)
	sqlCallStmtRe     = regexp.MustCompile(`(?im)\bCALL\s+(` + qualifiedIdentRe + `)(?:\s*\(|\s*;|\s*$|\s+END\b)`)
	pgPerformRe       = regexp.MustCompile(`(?i)\bPERFORM\s+(` + qualifiedIdentRe + `)\s*\(`)
	mssqlDynExecParRe = regexp.MustCompile(`(?i)\b(?:EXEC|EXECUTE)\s*\(`)
	mssqlDynExecSpRe  = regexp.MustCompile(`(?i)\b(?:EXEC|EXECUTE)\s+(?:@[A-Za-z0-9_]+\s*=\s*)?(?:\[?dbo\]?\s*\.\s*)?\[?sp_executesql\]?\b`)
	mssqlDynExecVarRe = regexp.MustCompile(`(?i)\b(?:EXEC|EXECUTE)\s+@[A-Za-z0-9_]+`)
	pgDynExecuteRe    = regexp.MustCompile(`(?i)\bEXECUTE\s+(?:FORMAT\s*\(|USING\b|INTO\b|['$]|[A-Za-z_][A-Za-z0-9_]*)`)
	mysqlPrepareRe    = regexp.MustCompile(`(?i)\bPREPARE\s+[A-Za-z_][A-Za-z0-9_]*\s+FROM\b`)
	createRoutineHdr  = regexp.MustCompile(`(?is)^\s*(?:CREATE|ALTER)\s+(?:OR\s+REPLACE\s+|OR\s+ALTER\s+)?(?:DEFINER\s*=\s*\S+\s+)?(?:PROCEDURE|PROC|FUNCTION)\s+` + qualifiedIdentRe)
)

// IsTriggerRoutine reports whether a routine record represents a trigger in any supported engine.
func IsTriggerRoutine(rt storage.RoutineRecord) bool {
	return strings.EqualFold(rt.RoutineType, "TRIGGER") || strings.EqualFold(rt.RoutineType, "TR")
}

// ParseTriggerMetadata extracts the owner table, timing/events, PG target function, and body
// from a trigger routine definition across SQL Server, PostgreSQL, MySQL, and MariaDB.
func ParseTriggerMetadata(engine storage.EngineKind, rt storage.RoutineRecord) TriggerMetadata {
	if !IsTriggerRoutine(rt) {
		return TriggerMetadata{}
	}
	meta := TriggerMetadata{IsTrigger: true, Body: rt.Definition}
	raw := rt.Definition
	if strings.TrimSpace(raw) == "" {
		meta = fallbackTriggerFromName(engine, rt, meta)
		meta.EventLabel = formatTriggerEventLabel(meta.Timing, meta.Events)
		return meta
	}

	switch engine {
	case storage.EngineMySQL, storage.EngineMariaDB:
		if loc := mysqlTriggerCommentRe.FindStringSubmatchIndex(raw); loc != nil {
			meta.Timing = normalizeTiming(raw[loc[2]:loc[3]])
			meta.Events = normalizeEvents(raw[loc[4]:loc[5]])
			_, meta.TargetSchema, meta.TargetTable = splitQualified3(raw[loc[6]:loc[7]])
			meta.Body = strings.TrimSpace(raw[loc[1]:])
		} else {
			cleaned := StripSQLCommentsForEngine(engine, raw)
			if loc := mysqlCreateTriggerRe.FindStringSubmatchIndex(cleaned); loc != nil {
				meta.Timing = normalizeTiming(cleaned[loc[2]:loc[3]])
				meta.Events = normalizeEvents(cleaned[loc[4]:loc[5]])
				_, meta.TargetSchema, meta.TargetTable = splitQualified3(cleaned[loc[6]:loc[7]])
				meta.Body = strings.TrimSpace(cleaned[loc[1]:])
			}
		}
	case storage.EnginePostgres:
		cleaned := StripSQLCommentsForEngine(engine, raw)
		if m := pgCreateTriggerRe.FindStringSubmatch(cleaned); len(m) >= 4 {
			meta.Timing = normalizeTiming(m[1])
			meta.Events = normalizeEvents(m[2])
			_, meta.TargetSchema, meta.TargetTable = splitQualified3(m[3])
			if meta.TargetSchema == "" {
				meta.TargetSchema = rt.SchemaName
			}
		}
		if m := pgTriggerExecFnRe.FindStringSubmatch(cleaned); len(m) >= 2 {
			_, meta.TargetRoutineSchema, meta.TargetRoutineName = splitQualified3(m[1])
			if meta.TargetRoutineSchema == "" {
				meta.TargetRoutineSchema = rt.SchemaName
			}
			// PG triggers execute via their target function; the CREATE TRIGGER DDL has no DML body.
			meta.Body = ""
		}
	default: // SQL Server (and fallback)
		cleaned := StripSQLCommentsForEngine(storage.EngineMSSQL, raw)
		if loc := mssqlCreateTriggerRe.FindStringSubmatchIndex(cleaned); loc != nil {
			_, meta.TargetSchema, meta.TargetTable = splitQualified3(cleaned[loc[2]:loc[3]])
			if meta.TargetSchema == "" {
				meta.TargetSchema = rt.SchemaName
			}
			meta.Timing = normalizeTiming(cleaned[loc[4]:loc[5]])
			meta.Events = normalizeEvents(cleaned[loc[6]:loc[7]])
			meta.Body = strings.TrimSpace(cleaned[loc[1]:])
		}
	}

	meta = fallbackTriggerFromName(engine, rt, meta)
	meta.EventLabel = formatTriggerEventLabel(meta.Timing, meta.Events)
	return meta
}

func fallbackTriggerFromName(engine storage.EngineKind, rt storage.RoutineRecord, meta TriggerMetadata) TriggerMetadata {
	if meta.TargetTable == "" && engine == storage.EnginePostgres {
		// postgres/scan.go stores trigger Name as "tableName.triggerName".
		if tbl, _, ok := strings.Cut(rt.Name, "."); ok && strings.TrimSpace(tbl) != "" {
			meta.TargetTable = strings.TrimSpace(tbl)
			if meta.TargetSchema == "" {
				meta.TargetSchema = rt.SchemaName
			}
		}
	}
	if meta.TargetTable == "" && strings.TrimSpace(rt.Signature) != "" {
		// mssql/scan_db.go stores "ON [schema].[table] AFTER INSERT, UPDATE" in Signature for triggers
		// (including encrypted triggers whose Definition is empty).
		if m := mssqlTriggerSigRe.FindStringSubmatch(strings.TrimSpace(rt.Signature)); len(m) >= 3 {
			_, meta.TargetSchema, meta.TargetTable = splitQualified3(m[1])
			if meta.TargetSchema == "" {
				meta.TargetSchema = rt.SchemaName
			}
			if meta.Timing == "" {
				meta.Timing = normalizeTiming(m[2])
			}
			if len(meta.Events) == 0 && len(m) >= 4 {
				meta.Events = normalizeEvents(m[3])
			}
		}
	}
	return meta
}

func normalizeTiming(raw string) string {
	up := strings.ToUpper(strings.Join(strings.Fields(raw), " "))
	switch up {
	case "BEFORE", "AFTER", "INSTEAD OF", "FOR":
		return up
	default:
		return up
	}
}

var triggerEventTokenRe = regexp.MustCompile(`(?i)\b(INSERT|UPDATE|DELETE|TRUNCATE)\b`)

func normalizeEvents(raw string) []string {
	// Stop before PG `OF col1, col2` column list so column names like `delete_flag` are never matched.
	if idx := strings.Index(strings.ToUpper(raw), " OF "); idx >= 0 {
		raw = raw[:idx]
	}
	seen := make(map[string]bool, 4)
	for _, m := range triggerEventTokenRe.FindAllStringSubmatch(raw, -1) {
		seen[strings.ToUpper(m[1])] = true
	}
	order := []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE"}
	var out []string
	for _, ev := range order {
		if seen[ev] {
			out = append(out, ev)
		}
	}
	return out
}

func formatTriggerEventLabel(timing string, events []string) string {
	evStr := strings.Join(events, ", ")
	if timing != "" && evStr != "" {
		return timing + " " + evStr
	}
	if evStr != "" {
		return evStr
	}
	if timing != "" {
		return timing
	}
	return "TRIGGER"
}

// AnalyzeRoutineExecution extracts trigger metadata, outgoing routine calls, and dynamic SQL
// usage from a routine definition across SQL Server, PostgreSQL, MySQL, and MariaDB.
func AnalyzeRoutineExecution(engine storage.EngineKind, rt storage.RoutineRecord, catalogFunctions []storage.RoutineRecord) RoutineAnalysis {
	rt.Definition = strings.ToValidUTF8(rt.Definition, "")
	rt.Signature = strings.ToValidUTF8(rt.Signature, "")
	trig := ParseTriggerMetadata(engine, rt)
	analysis := RoutineAnalysis{Trigger: trig}

	if trig.IsTrigger && trig.TargetRoutineName != "" {
		analysis.Calls = append(analysis.Calls, RoutineCallRef{
			TargetSchema: trig.TargetRoutineSchema,
			TargetName:   trig.TargetRoutineName,
			CallKind:     "trigger_fn",
		})
	}

	bodyRaw := rt.Definition
	if trig.IsTrigger {
		bodyRaw = trig.Body
	}
	if strings.TrimSpace(bodyRaw) == "" {
		return analysis
	}

	cleaned := prepareSQLForAnalysis(engine, bodyRaw)
	if strings.TrimSpace(cleaned) == "" {
		return analysis
	}
	neutral := blankStringLiteralsForEngine(engine, cleaned)

	// Detect dynamic SQL patterns per engine.
	switch engine {
	case storage.EnginePostgres:
		if !trig.IsTrigger {
			// Check EXECUTE in PL/pgSQL body (ignore EXECUTE FUNCTION/PROCEDURE).
			analysis.HasDynamicSQL = detectPGDynamicSQL(cleaned)
		}
	case storage.EngineMySQL, storage.EngineMariaDB:
		analysis.HasDynamicSQL = mysqlPrepareRe.MatchString(neutral)
	default:
		analysis.HasDynamicSQL = mssqlDynExecParRe.MatchString(neutral) ||
			mssqlDynExecSpRe.MatchString(neutral) ||
			hasMSSQLDynamicVarExec(neutral)
	}

	seen := make(map[string]struct{})
	for _, existing := range analysis.Calls {
		seen[callDedupKey(existing)] = struct{}{}
	}
	addCall := func(ref RoutineCallRef) {
		ref.TargetDB = strings.TrimSpace(ref.TargetDB)
		ref.TargetSchema = strings.TrimSpace(ref.TargetSchema)
		ref.TargetName = strings.TrimSpace(ref.TargetName)
		if ref.TargetName == "" || isIgnoredSystemProc(ref.TargetName) {
			return
		}
		k := callDedupKey(ref)
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		analysis.Calls = append(analysis.Calls, ref)
	}

	// 1. SQL Server EXEC / EXECUTE statements.
	if engine == storage.EngineMSSQL || engine == "" {
		for _, m := range mssqlExecRe.FindAllStringSubmatch(neutral, -1) {
			rawTarget := strings.TrimSpace(m[1])
			if rawTarget == "" || strings.HasPrefix(rawTarget, "@") {
				continue
			}
			db, schema, name := splitQualified3(rawTarget)
			if isSQLControlKeyword(name) {
				continue
			}
			addCall(RoutineCallRef{TargetDB: db, TargetSchema: schema, TargetName: name, CallKind: "exec"})
		}
	}

	// 2. CALL proc(...) statements (MySQL, MariaDB, PostgreSQL).
	for _, m := range sqlCallStmtRe.FindAllStringSubmatch(neutral, -1) {
		rawTarget := strings.TrimSpace(m[1])
		db, schema, name := splitQualifiedForEngine(engine, rawTarget)
		if isSQLControlKeyword(name) {
			continue
		}
		addCall(RoutineCallRef{TargetDB: db, TargetSchema: schema, TargetName: name, CallKind: "call"})
	}

	// 3. PostgreSQL PERFORM func(...) statements.
	if engine == storage.EnginePostgres {
		for _, m := range pgPerformRe.FindAllStringSubmatch(neutral, -1) {
			rawTarget := strings.TrimSpace(m[1])
			_, schema, name := splitQualified3(rawTarget)
			if isSQLControlKeyword(name) {
				continue
			}
			addCall(RoutineCallRef{TargetSchema: schema, TargetName: name, CallKind: "perform"})
		}
	}

	// 4. Invocations of cataloged functions in the same database (e.g. SELECT dbo.fn_Calc(x)).
	if len(catalogFunctions) > 0 {
		scanBody := stripCreateRoutineHeader(neutral)
		lowerBody := strings.ToLower(scanBody)
		fnNameCount := make(map[string]int, len(catalogFunctions))
		for _, fn := range catalogFunctions {
			fnNameCount[strings.ToLower(fn.Name)]++
		}
		for _, fn := range catalogFunctions {
			if fn.ID == rt.ID || strings.TrimSpace(fn.Name) == "" {
				continue
			}
			lowName := strings.ToLower(fn.Name)
			if !strings.Contains(lowerBody, lowName) {
				continue
			}
			if matchesFunctionCall(scanBody, fn.SchemaName, fn.Name, fnNameCount[lowName] == 1) {
				addCall(RoutineCallRef{TargetSchema: fn.SchemaName, TargetName: fn.Name, CallKind: "function"})
			}
		}
	}

	sort.Slice(analysis.Calls, func(i, j int) bool {
		return callDedupKey(analysis.Calls[i]) < callDedupKey(analysis.Calls[j])
	})
	return analysis
}

// CrossDBTableAccess detects reads and writes targeting tables/views in OTHER databases
// on the same server (3-part names in SQL Server, 2-part names in MySQL/MariaDB).
func CrossDBTableAccess(
	engine storage.EngineKind,
	definition string,
	currentDBName string,
	dbs []storage.DatabaseRecord,
	objectsByDB map[string][]storage.DBObjectRecord,
) (reads, writes []CrossDBObjectHit) {
	definition = strings.ToValidUTF8(definition, "")
	if strings.TrimSpace(definition) == "" || engine == storage.EnginePostgres {
		return nil, nil
	}
	refs := ParseCodeReferencesForEngine(engine, "", "", "", definition)
	if len(refs) == 0 {
		return nil, nil
	}
	cleaned := blankStringLiteralsForEngine(engine, StripSQLCommentsForEngine(engine, definition))

	dbByLower := make(map[string]storage.DatabaseRecord, len(dbs))
	for _, d := range dbs {
		dbByLower[strings.ToLower(strings.TrimSpace(d.Name))] = d
	}

	seenWrite := make(map[string]bool)
	seenRead := make(map[string]bool)

	for _, ref := range refs {
		if ref.TargetServerRaw != "" || ref.TargetDBRaw == "" || ref.TargetObjectRaw == "" {
			continue
		}
		if strings.EqualFold(ref.TargetDBRaw, currentDBName) {
			continue
		}
		targetDB, ok := dbByLower[strings.ToLower(strings.TrimSpace(ref.TargetDBRaw))]
		if !ok {
			continue
		}
		objs := objectsByDB[targetDB.ID]
		if len(objs) == 0 {
			continue
		}
		matched, found := matchObjectInDB(objs, ref.TargetSchemaRaw, ref.TargetObjectRaw)
		if !found {
			continue
		}
		isWrite := isCrossDBWrite(engine, cleaned, ref.TargetDBRaw, ref.TargetSchemaRaw, ref.TargetObjectRaw)
		if isWrite {
			if !seenWrite[matched.ID] {
				seenWrite[matched.ID] = true
				writes = append(writes, CrossDBObjectHit{
					DatabaseID:   targetDB.ID,
					DatabaseName: targetDB.Name,
					Object:       matched,
					AccessKind:   "WRITE",
				})
			}
		} else {
			if !seenRead[matched.ID] && !seenWrite[matched.ID] {
				seenRead[matched.ID] = true
				reads = append(reads, CrossDBObjectHit{
					DatabaseID:   targetDB.ID,
					DatabaseName: targetDB.Name,
					Object:       matched,
					AccessKind:   "READ",
				})
			}
		}
	}
	// If an object was classified as both read and write, keep it in writes only.
	if len(seenWrite) > 0 && len(reads) > 0 {
		filtered := reads[:0]
		for _, r := range reads {
			if !seenWrite[r.Object.ID] {
				filtered = append(filtered, r)
			}
		}
		reads = filtered
	}
	return reads, writes
}

func matchObjectInDB(objs []storage.DBObjectRecord, schemaRaw, objRaw string) (storage.DBObjectRecord, bool) {
	if schemaRaw != "" {
		for _, o := range objs {
			if strings.EqualFold(o.SchemaName, schemaRaw) && strings.EqualFold(o.Name, objRaw) {
				return o, true
			}
		}
	}
	var candidate storage.DBObjectRecord
	matches := 0
	for _, o := range objs {
		if strings.EqualFold(o.Name, objRaw) {
			candidate = o
			matches++
		}
	}
	if matches == 1 {
		return candidate, true
	}
	return storage.DBObjectRecord{}, false
}

func isCrossDBWrite(engine storage.EngineKind, cleaned, dbName, schemaName, tableName string) bool {
	dbPart := identMatchToken(dbName)
	tblPart := identMatchToken(tableName)
	var qual string
	if strings.TrimSpace(schemaName) != "" {
		qual = dbPart + `\s*\.\s*` + identMatchToken(schemaName) + `\s*\.\s*` + tblPart
	} else {
		qual = dbPart + `\s*\.\s*(?:(?:` + identPart + `)?\s*\.\s*)?` + tblPart
	}
	endBound := `(?:[^\p{L}\p{N}_@$#]|$)`
	writeRe := regexp.MustCompile(`(?is)\b(?:INSERT\s+(?:LOW_PRIORITY\s+|DELAYED\s+|HIGH_PRIORITY\s+)?(?:IGNORE\s+)?(?:TOP\s*\([^)]*\)\s+)?(?:INTO\s+)?|REPLACE\s+(?:LOW_PRIORITY\s+|DELAYED\s+)?(?:INTO\s+)?|MERGE\s+(?:TOP\s*\([^)]*\)\s+)?(?:INTO\s+)?|DELETE\s+(?:LOW_PRIORITY\s+)?(?:QUICK\s+)?(?:IGNORE\s+)?(?:TOP\s*\([^)]*\)\s+)?(?:FROM\s+)?|UPDATE\s+(?:LOW_PRIORITY\s+)?(?:IGNORE\s+)?(?:ONLY\s+)?(?:TOP\s*\([^)]*\)\s+)?|TRUNCATE\s+(?:TABLE\s+)?|LOAD\s+DATA\b[^;]*?\bINTO\s+TABLE\s+)` + qual + endBound)
	intoRe := regexp.MustCompile(`(?is)\bINTO\s+(?:(?:TEMPORARY|TEMP|UNLOGGED|TABLE)\s+)*` + qual + endBound)
	fromKwRe := regexp.MustCompile(`(?i)\bFROM\b`)
	outputKwRe := regexp.MustCompile(`(?i)\bOUTPUT\b`)
	for _, stmt := range splitSQLStatementsForEngine(engine, cleaned) {
		if writeRe.MatchString(stmt) {
			return true
		}
		if intoLoc := intoRe.FindStringIndex(stmt); intoLoc != nil {
			trimStmt := strings.TrimSpace(stmt)
			if len(trimStmt) >= 6 && strings.EqualFold(trimStmt[:6], "SELECT") {
				if _, isId := isIdentAt(trimStmt, 6); !isId {
					fromLoc := fromKwRe.FindStringIndex(stmt)
					if fromLoc == nil || intoLoc[0] < fromLoc[0] {
						return true
					}
				}
			}
			if outLoc := outputKwRe.FindStringIndex(stmt); outLoc != nil && outLoc[0] < intoLoc[0] {
				return true
			}
		}
		// T-SQL `UPDATE alias SET ... FROM ... qual [AS] alias` and `DELETE alias FROM ... qual [AS] alias`.
		aliasStmtRe := regexp.MustCompile(`(?is)^(?:UPDATE\s+(?:LOW_PRIORITY\s+)?(?:IGNORE\s+)?(?:ONLY\s+)?|DELETE\s+(?:LOW_PRIORITY\s+)?(?:QUICK\s+)?(?:IGNORE\s+)?)(?:TOP\s*\([^)]*\)\s+)?(` + identPart + `)\s+(?:SET\b|FROM\b)`)
		if sm := aliasStmtRe.FindStringSubmatch(strings.TrimSpace(stmt)); len(sm) >= 2 {
			alias := unquoteIdent(sm[1])
			if alias != "" {
				qa := identMatchToken(alias)
				boundRe := regexp.MustCompile(`(?is)\b(?:FROM|JOIN)\s+` + qual + `\s+(?:AS\s+)?` + qa + endBound)
				if boundRe.MatchString(stmt) {
					return true
				}
			}
		}
		// MySQL multi-table `UPDATE t1 [a1] JOIN qual [AS] alias ... SET alias.col = ...`
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(stmt)), "UPDATE") && !strings.Contains(strings.ToUpper(stmt), " FROM ") {
			if mysqlMultiUpdateWritesTarget(engine, stmt, qual, endBound) {
				return true
			}
		}
	}
	return false
}

func mysqlMultiUpdateWritesTarget(engine storage.EngineKind, stmt, qualPattern, endBound string) bool {
	setIdx := findTopLevelSetIndexForEngine(engine, stmt)
	if setIdx < 0 {
		return false
	}
	fromPart := stmt[:setIdx]
	setPart := stmt[setIdx+3:]
	boundRe := regexp.MustCompile(`(?is)(?:\bUPDATE\s+(?:LOW_PRIORITY\s+)?(?:IGNORE\s+)?|\bJOIN\s+|,\s*)` + qualPattern + `(?:\s+(?:AS\s+)?(` + identPart + `))?` + endBound)
	for _, m := range boundRe.FindAllStringSubmatch(fromPart, -1) {
		alias := ""
		if len(m) >= 2 && m[1] != "" {
			cand := unquoteIdent(m[1])
			if !joinStopWord[strings.ToUpper(cand)] && !strings.EqualFold(cand, "SET") {
				alias = cand
			}
		}
		if alias != "" {
			assignRe := regexp.MustCompile(`(?i)(?:^|[,\s])` + identMatchToken(alias) + `\s*\.\s*` + identPart + `\s*=`)
			if assignRe.MatchString(setPart) {
				return true
			}
		}
		qualAssignRe := regexp.MustCompile(`(?i)(?:^|[,\s])` + qualPattern + `\s*\.\s*` + identPart + `\s*=`)
		if qualAssignRe.MatchString(setPart) {
			return true
		}
	}
	return false
}

func findTopLevelSetIndexForEngine(engine storage.EngineKind, stmt string) int {
	depth := 0
	for i := 0; i < len(stmt); {
		ch := stmt[i]
		if ch == '\'' {
			i = skipSingleQuotedForEngine(engine, stmt, i)
			continue
		}
		if ch == '[' {
			i = skipBracketed(stmt, i)
			continue
		}
		if ch == '"' {
			i = skipDoubleQuoted(stmt, i)
			continue
		}
		if ch == '`' {
			i = skipBackticked(stmt, i)
			continue
		}
		if ch == '(' {
			depth++
			i++
			continue
		}
		if ch == ')' {
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if _, ok := isIdentStartAt(stmt, i); ok {
			tok, end := readIdentToken(stmt, i)
			if depth == 0 && strings.EqualFold(tok, "SET") {
				return i
			}
			i = end
			continue
		}
		i++
	}
	return -1
}

func identMatchToken(name string) string {
	esc := regexp.QuoteMeta(strings.TrimSpace(name))
	return "(?:`?" + esc + "`?|\\[?" + esc + "\\]?|\"?" + esc + "\"?)"
}

func blankStringLiterals(cleaned string) string {
	return blankStringLiteralsForEngine("", cleaned)
}

func blankStringLiteralsForEngine(engine storage.EngineKind, cleaned string) string {
	buf := []byte(cleaned)
	for _, sp := range findLiteralAndCallSpansForEngine(engine, cleaned) {
		if sp.kind != spanLiteral {
			continue
		}
		for i := sp.start; i < sp.end && i < len(buf); i++ {
			if buf[i] != '\n' {
				buf[i] = ' '
			}
		}
	}
	return string(buf)
}

func detectPGDynamicSQL(cleaned string) bool {
	// Skip trigger DDL EXECUTE FUNCTION / EXECUTE PROCEDURE.
	masked := pgTriggerExecFnRe.ReplaceAllString(cleaned, " ")
	return pgDynExecuteRe.MatchString(masked)
}

func hasMSSQLDynamicVarExec(neutral string) bool {
	for _, loc := range mssqlDynExecVarRe.FindAllStringIndex(neutral, -1) {
		i := loc[1]
		for i < len(neutral) && (neutral[i] == ' ' || neutral[i] == '\t' || neutral[i] == '\r' || neutral[i] == '\n') {
			i++
		}
		// EXEC @rc = dbo.sp_Real is return-code assignment, not dynamic SQL.
		if i < len(neutral) && neutral[i] == '=' {
			continue
		}
		return true
	}
	return false
}

func stripCreateRoutineHeader(sqlText string) string {
	loc := createRoutineHdr.FindStringIndex(sqlText)
	if loc == nil {
		return sqlText
	}
	return sqlText[loc[1]:]
}

func matchesFunctionCall(body, schema, name string, allowBare bool) bool {
	escName := regexp.QuoteMeta(strings.TrimSpace(name))
	if strings.TrimSpace(schema) != "" {
		escSchema := regexp.QuoteMeta(strings.TrimSpace(schema))
		qualRe := regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_@#$])(?:` + identMatchToken(escSchema) + `\s*\.\s*)` + identMatchToken(escName) + `\s*\(`)
		if qualRe.MatchString(body) {
			return true
		}
	}
	if !allowBare {
		return false
	}
	bareRe := regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_@#$.])` + identMatchToken(escName) + `\s*\(`)
	return bareRe.MatchString(body)
}

func splitQualified3(raw string) (db, schema, name string) {
	parts := splitIdentParts(raw)
	switch len(parts) {
	case 0:
		return "", "", ""
	case 1:
		return "", "", parts[0]
	case 2:
		return "", parts[0], parts[1]
	default:
		n := len(parts)
		return parts[n-3], parts[n-2], parts[n-1]
	}
}

func splitQualifiedForEngine(engine storage.EngineKind, raw string) (db, schema, name string) {
	parts := splitIdentParts(raw)
	if engine == storage.EngineMySQL || engine == storage.EngineMariaDB {
		if len(parts) >= 2 {
			return parts[len(parts)-2], "", parts[len(parts)-1]
		}
		if len(parts) == 1 {
			return "", "", parts[0]
		}
		return "", "", ""
	}
	return splitQualified3(raw)
}

func splitIdentParts(raw string) []string {
	var parts []string
	cur := strings.Builder{}
	var quote byte
	hasContent := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if quote != 0 {
			if (quote == '[' && ch == ']') || (quote != '[' && ch == quote) {
				quote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		switch ch {
		case '[', '"', '`':
			quote = ch
			hasContent = true
		case '.':
			parts = append(parts, strings.TrimSpace(cur.String()))
			cur.Reset()
			hasContent = true
		default:
			cur.WriteByte(ch)
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" || (hasContent && len(parts) > 0) {
		parts = append(parts, s)
	}
	return parts
}

func callDedupKey(ref RoutineCallRef) string {
	return strings.ToLower(ref.TargetDB + "|" + ref.TargetSchema + "|" + ref.TargetName + "|" + ref.CallKind)
}

func isIgnoredSystemProc(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" {
		return true
	}
	if strings.HasPrefix(low, "xp_") || strings.HasPrefix(low, "sp_xml_") || strings.HasPrefix(low, "sp_oa") {
		return true
	}
	switch low {
	case "sp_executesql", "sp_execute", "sp_prepare", "sp_unprepare", "sp_cursoropen", "sp_cursorfetch", "sp_cursorclose":
		return true
	}
	return false
}

func isSQLControlKeyword(name string) bool {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "AS", "AT", "LOGIN", "USER", "CALLER", "SELF", "OWNER", "FUNCTION", "PROCEDURE":
		return true
	default:
		return false
	}
}
