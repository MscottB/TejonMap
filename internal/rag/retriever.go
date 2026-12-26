package rag

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

const (
	defaultTokenBudget = 6000
	minTokenBudget     = 1000
	maxTokenBudget     = 32000
	maxSeedHits        = 12
)

// SmartContextRequest configures an in-memory FTS5 + Graph-RAG context retrieval query.
type SmartContextRequest struct {
	Query                    string `json:"query"`
	Mode                     string `json:"mode,omitempty"` // "query" (default) | "sql_code"
	ServerID                 string `json:"server_id"`
	DatabaseID               string `json:"database_id"`
	TokenBudget              int    `json:"token_budget"`
	IncludeFKNeighbors       bool   `json:"include_fk_neighbors"`
	IncludeInferredRelations bool   `json:"include_inferred_relations,omitempty"`
	IncludeRoutines          bool   `json:"include_routines"`
	IncludeSavedQueries      bool   `json:"include_saved_queries"`
}

// SmartContextHit describes one item recommended by FTS5 BM25 or graph expansion.
type SmartContextHit struct {
	Kind            string  `json:"kind"` // "object" | "routine" | "saved_query"
	ID              string  `json:"id"`
	Label           string  `json:"label"`
	ServerID        string  `json:"server_id"`
	DatabaseID      string  `json:"database_id"`
	DatabaseName    string  `json:"database_name"`
	Reason          string  `json:"reason"` // "bm25_match" | "fk_neighbor" | "referencing_routine" | "saved_query"
	Score           float64 `json:"score"`
	EstimatedTokens int     `json:"estimated_tokens"`
}

// SmartContextResult returns selected IDs, labels, transparent provenance reasons, and token estimates.
type SmartContextResult struct {
	Query                 string            `json:"query"`
	ServerIDs             []string          `json:"server_ids"`
	DatabaseIDs           []string          `json:"database_ids"`
	ObjectIDs             []string          `json:"object_ids"`
	RoutineIDs            []string          `json:"routine_ids"`
	SavedQueryIDs         []string          `json:"saved_query_ids"`
	Labels                map[string]string `json:"labels"`
	Items                 []SmartContextHit `json:"items"`
	EstimatedTokens       int               `json:"estimated_tokens"`
	TokenBudget           int               `json:"token_budget"`
	OmittedCount          int               `json:"omitted_count"`
	IdentifiersTruncated  bool              `json:"identifiers_truncated,omitempty"`
	TotalIdentifiersInput int               `json:"total_identifiers_input,omitempty"`
	MaxIdentifiers        int               `json:"max_identifiers,omitempty"`
}

// Dataset holds decrypted catalog, annotation, dependency, bookmark, and saved-query slices in memory.
type Dataset struct {
	Servers      []storage.ServerRecord
	Databases    []storage.DatabaseRecord
	Objects      []storage.DBObjectRecord
	Columns      []storage.ColumnRecord
	ForeignKeys  []storage.ForeignKeyRecord
	Routines     []storage.RoutineRecord
	Annotations  []storage.AnnotationRecord
	Dependencies []storage.CatalogDependencyRecord
	SavedQueries          []storage.SavedQueryRecord
	Bookmarks             []storage.CatalogBookmarkRecord
	DismissedRelationKeys map[string]bool
}

var stopWords = map[string]struct{}{
	"a": {}, "al": {}, "algo": {}, "and": {}, "are": {}, "como": {}, "con": {}, "cual": {},
	"cuales": {}, "de": {}, "del": {}, "desde": {}, "donde": {}, "el": {}, "ella": {}, "en": {},
	"entre": {}, "es": {}, "esa": {}, "ese": {}, "esta": {}, "este": {}, "esto": {}, "for": {},
	"from": {}, "how": {}, "in": {}, "into": {}, "is": {}, "la": {}, "las": {}, "le": {},
	"lo": {}, "los": {}, "me": {}, "mi": {}, "of": {}, "on": {}, "or": {}, "para": {},
	"por": {}, "que": {}, "quien": {}, "se": {}, "si": {}, "sin": {}, "sobre": {}, "su": {},
	"sus": {}, "the": {}, "to": {}, "un": {}, "una": {}, "unas": {}, "uno": {}, "unos": {},
	"what": {}, "where": {}, "which": {}, "with": {}, "y": {}, "o": {},
}

func clampTokenBudget(budget int) int {
	if budget <= 0 {
		return defaultTokenBudget
	}
	if budget < minTokenBudget {
		return minTokenBudget
	}
	if budget > maxTokenBudget {
		return maxTokenBudget
	}
	return budget
}

func estimateTokens(charCount int) int {
	if charCount <= 0 {
		return 20
	}
	tokens := (charCount + 3) / 4
	if tokens < 20 {
		return 20
	}
	return tokens
}

// BuildSafeFTSQuery converts arbitrary user prose into a syntax-safe FTS5 prefix OR query.
func BuildSafeFTSQuery(raw string) string {
	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := strings.ToLower(cur.String())
		cur.Reset()
		if len([]rune(tok)) < 2 {
			return
		}
		if _, skip := stopWords[tok]; skip {
			return
		}
		tokens = append(tokens, tok)
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()

	if len(tokens) == 0 {
		return ""
	}
	seen := make(map[string]struct{}, len(tokens))
	parts := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		parts = append(parts, `"`+tok+`"*`)
		if len(parts) >= 16 {
			break
		}
	}
	return strings.Join(parts, " OR ")
}

type indexedDoc struct {
	id           string
	kind         string
	label        string
	serverID     string
	databaseID   string
	databaseName string
	title        string
	tags         string
	body         string
	tokens       int
	tableName    string
}

// Retrieve builds an ephemeral in-memory SQLite FTS5 index, ranks relevant entities via BM25,
// expands 1-hop FKs / referencing routines / matching saved queries, and packs into TokenBudget.
func Retrieve(ctx context.Context, ds Dataset, req SmartContextRequest) (SmartContextResult, error) {
	budget := clampTokenBudget(req.TokenBudget)
	res := SmartContextResult{
		Query:         strings.TrimSpace(req.Query),
		ServerIDs:     []string{},
		DatabaseIDs:   []string{},
		ObjectIDs:     []string{},
		RoutineIDs:    []string{},
		SavedQueryIDs: []string{},
		Labels:        map[string]string{},
		Items:         []SmartContextHit{},
		TokenBudget:   budget,
	}

	isSQLCodeMode := strings.EqualFold(strings.TrimSpace(req.Mode), "sql_code")
	ftsExpr := BuildSafeFTSQuery(req.Query)
	if !isSQLCodeMode && ftsExpr == "" {
		return res, nil
	}
	var codeIdents []string
	if isSQLCodeMode {
		var totalIdents int
		codeIdents, totalIdents = analyzer.ExtractSQLCodeIdentifiersWithStats(req.Query)
		if totalIdents > len(codeIdents) {
			res.IdentifiersTruncated = true
			res.TotalIdentifiersInput = totalIdents
			res.MaxIdentifiers = analyzer.MaxSQLCodeIdentifiers
		}
		if len(codeIdents) == 0 && ftsExpr == "" {
			return res, nil
		}
	}

	dbByID := make(map[string]storage.DatabaseRecord, len(ds.Databases))
	for _, d := range ds.Databases {
		dbByID[d.ID] = d
	}

	colsByObj := make(map[string][]storage.ColumnRecord)
	for _, c := range ds.Columns {
		colsByObj[c.ObjectID] = append(colsByObj[c.ObjectID], c)
	}

	bmByTarget := make(map[string]storage.CatalogBookmarkRecord)
	for _, bm := range ds.Bookmarks {
		bmByTarget[strings.ToLower(bm.TargetKind)+"|"+bm.TargetID] = bm
	}

	annByKey := make(map[string][]string)
	for _, ann := range ds.Annotations {
		if strings.TrimSpace(ann.Notes) != "" {
			k := strings.ToLower(ann.TargetKey)
			annByKey[k] = append(annByKey[k], ann.Notes)
		}
	}

	srvByID := make(map[string]storage.ServerRecord, len(ds.Servers))
	for _, srv := range ds.Servers {
		srvByID[srv.ID] = srv
	}
	depByObjKey := make(map[string][]string)
	depByRoutineKey := make(map[string][]string)
	depByDBKey := make(map[string][]string)
	formatReadableKey := func(kind, rawKey string) string {
		if strings.EqualFold(kind, "external") {
			return rawKey
		}
		parsed, ok := storage.ParseAnnotationKey(kind, rawKey)
		if !ok {
			return rawKey
		}
		srvName := parsed.ServerID
		if srv, exists := srvByID[parsed.ServerID]; exists && srv.Name != "" {
			srvName = srv.Name
		}
		parts := []string{srvName}
		if parsed.DatabaseName != "" {
			parts = append(parts, parsed.DatabaseName)
		}
		if parsed.ObjectOrRoutine != "" {
			qObj := qualifiedName(parsed.SchemaName, parsed.ObjectOrRoutine)
			if parsed.ColumnName != "" {
				qObj += "." + parsed.ColumnName
			}
			parts = append(parts, qObj)
		}
		return strings.Join(parts, " ")
	}
	attachDepText := func(kind, key, text string) {
		parsed, ok := storage.ParseAnnotationKey(kind, key)
		if !ok || parsed.ServerID == "" || parsed.DatabaseName == "" {
			return
		}
		switch strings.ToLower(strings.TrimSpace(kind)) {
		case "database":
			k := strings.ToLower(parsed.ServerID + "/" + parsed.DatabaseName)
			depByDBKey[k] = append(depByDBKey[k], text)
		case "routine":
			qRt := qualifiedName(parsed.SchemaName, parsed.ObjectOrRoutine)
			k := strings.ToLower(parsed.ServerID + "/" + parsed.DatabaseName + "/" + qRt)
			depByRoutineKey[k] = append(depByRoutineKey[k], text)
		case "object", "column":
			qObj := qualifiedName(parsed.SchemaName, parsed.ObjectOrRoutine)
			k := strings.ToLower(parsed.ServerID + "/" + parsed.DatabaseName + "/" + qObj)
			depByObjKey[k] = append(depByObjKey[k], text)
		}
	}
	for _, dep := range ds.Dependencies {
		depText := strings.TrimSpace(
			formatReadableKey(dep.SourceKind, dep.SourceKey) + " " +
				formatReadableKey(dep.TargetKind, dep.TargetKey) + " " +
				dep.Notes,
		)
		if depText == "" {
			continue
		}
		attachDepText(dep.SourceKind, dep.SourceKey, depText)
		if !strings.EqualFold(dep.TargetKind, "external") {
			attachDepText(dep.TargetKind, dep.TargetKey, depText)
		}
	}

	docs := make(map[string]indexedDoc)
	scopeDB := strings.TrimSpace(req.DatabaseID)
	scopeSrv := strings.TrimSpace(req.ServerID)
	inScope := func(srvID, dbID string) bool {
		if scopeDB != "" && dbID != scopeDB {
			return false
		}
		if scopeSrv != "" && srvID != scopeSrv {
			return false
		}
		return true
	}

	for _, obj := range ds.Objects {
		if obj.ParentObjectID != "" {
			continue
		}
		db := dbByID[obj.DatabaseID]
		if !inScope(db.ServerID, obj.DatabaseID) {
			continue
		}
		qName := qualifiedName(obj.SchemaName, obj.Name)
		keyFull := strings.ToLower(fmt.Sprintf("%s/%s/%s", db.ServerID, db.Name, qName))
		dbKey := strings.ToLower(fmt.Sprintf("%s/%s", db.ServerID, db.Name))
		var bodyParts []string
		if obj.Description != "" {
			bodyParts = append(bodyParts, obj.Description)
		}
		bodyParts = append(bodyParts, annByKey[keyFull]...)
		bodyParts = append(bodyParts, depByObjKey[keyFull]...)
		bodyParts = append(bodyParts, depByDBKey[dbKey]...)
		for _, col := range colsByObj[obj.ID] {
			colLine := col.Name + " " + col.DataType
			if col.Description != "" {
				colLine += " " + col.Description
			}
			bodyParts = append(bodyParts, colLine)
			bodyParts = append(bodyParts, annByKey[keyFull+"."+strings.ToLower(col.Name)]...)
		}
		bm := bmByTarget["object|"+obj.ID]
		if bm.Notes != "" {
			bodyParts = append(bodyParts, bm.Notes)
		}
		tags := strings.Join(append([]string{bm.GroupName, obj.ObjectType}, bm.Tags...), " ")
		body := strings.Join(bodyParts, "\n")
		docID := "object|" + obj.ID
		docs[docID] = indexedDoc{
			id:           obj.ID,
			kind:         "object",
			label:        qName,
			serverID:     db.ServerID,
			databaseID:   obj.DatabaseID,
			databaseName: db.Name,
			title:        qName + " " + obj.Name,
			tags:         tags,
			body:         body,
			tokens:       estimateTokens(len(qName) + len(body) + 80),
			tableName:    strings.ToLower(obj.Name),
		}
	}

	for _, rt := range ds.Routines {
		db := dbByID[rt.DatabaseID]
		if !inScope(db.ServerID, rt.DatabaseID) {
			continue
		}
		qName := qualifiedName(rt.SchemaName, rt.Name)
		keyFull := strings.ToLower(fmt.Sprintf("%s/%s/%s", db.ServerID, db.Name, qName))
		dbKey := strings.ToLower(fmt.Sprintf("%s/%s", db.ServerID, db.Name))
		var bodyParts []string
		if rt.Signature != "" {
			bodyParts = append(bodyParts, rt.Signature)
		}
		if rt.Description != "" {
			bodyParts = append(bodyParts, rt.Description)
		}
		bodyParts = append(bodyParts, annByKey[keyFull]...)
		bodyParts = append(bodyParts, depByRoutineKey[keyFull]...)
		bodyParts = append(bodyParts, depByDBKey[dbKey]...)
		bm := bmByTarget["routine|"+rt.ID]
		if bm.Notes != "" {
			bodyParts = append(bodyParts, bm.Notes)
		}
		if rt.Definition != "" {
			def := rt.Definition
			if len(def) > 6000 {
				def = def[:6000]
			}
			bodyParts = append(bodyParts, def)
		}
		tags := strings.Join(append([]string{bm.GroupName, rt.RoutineType, bm.RecommendedAccount}, bm.Tags...), " ")
		body := strings.Join(bodyParts, "\n")
		docID := "routine|" + rt.ID
		docs[docID] = indexedDoc{
			id:           rt.ID,
			kind:         "routine",
			label:        qName,
			serverID:     db.ServerID,
			databaseID:   rt.DatabaseID,
			databaseName: db.Name,
			title:        qName + " " + rt.Name,
			tags:         tags,
			body:         body,
			tokens:       estimateTokens(len(qName) + len(rt.Signature) + minInt(len(rt.Definition), 3000) + 60),
		}
	}

	for _, sq := range ds.SavedQueries {
		if !inScope(sq.ServerID, sq.DatabaseID) {
			continue
		}
		dbName := sq.DatabaseName
		if dbName == "" && sq.DatabaseID != "" {
			dbName = dbByID[sq.DatabaseID].Name
		}
		tags := strings.Join(append([]string{sq.GroupName, sq.RecommendedAccount}, sq.Tags...), " ")
		body := strings.TrimSpace(sq.Description + "\n" + sq.SQLText)
		docID := "saved_query|" + sq.ID
		docs[docID] = indexedDoc{
			id:           sq.ID,
			kind:         "saved_query",
			label:        sq.Title,
			serverID:     sq.ServerID,
			databaseID:   sq.DatabaseID,
			databaseName: dbName,
			title:        sq.Title,
			tags:         tags,
			body:         body,
			tokens:       estimateTokens(len(sq.Title) + len(body) + 60),
		}
	}

	if len(docs) == 0 {
		return res, nil
	}

	memDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return res, fmt.Errorf("open fts5 memory db: %w", err)
	}
	memDB.SetMaxOpenConns(1)
	defer memDB.Close()

	if _, err := memDB.ExecContext(ctx, `
		CREATE VIRTUAL TABLE docs USING fts5(
			doc_id UNINDEXED,
			kind UNINDEXED,
			server_id UNINDEXED,
			database_id UNINDEXED,
			title,
			tags,
			body,
			tokenize = 'unicode61 remove_diacritics 2'
		)
	`); err != nil {
		return res, fmt.Errorf("create fts5 table: %w", err)
	}

	insertStmt, err := memDB.PrepareContext(ctx, `INSERT INTO docs(doc_id, kind, server_id, database_id, title, tags, body) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return res, fmt.Errorf("prepare fts5 insert: %w", err)
	}
	for docID, doc := range docs {
		if _, err := insertStmt.ExecContext(ctx, docID, doc.kind, doc.serverID, doc.databaseID, doc.title, doc.tags, doc.body); err != nil {
			_ = insertStmt.Close()
			return res, fmt.Errorf("insert fts5 doc %s: %w", docID, err)
		}
	}
	_ = insertStmt.Close()

	type rankedHit struct {
		doc    indexedDoc
		reason string
		score  float64
	}
	candidates := make([]rankedHit, 0)
	seenDoc := make(map[string]bool)
	seedObjIDs := make([]string, 0)
	seedRoutineIDs := make([]string, 0)
	addSeedObj := func(id string) {
		for _, existing := range seedObjIDs {
			if existing == id {
				return
			}
		}
		seedObjIDs = append(seedObjIDs, id)
	}

	if isSQLCodeMode && len(codeIdents) > 0 {
		identSet := make(map[string]bool, len(codeIdents))
		for _, idt := range codeIdents {
			identSet[strings.ToLower(idt)] = true
		}
		type codeScored struct {
			doc   indexedDoc
			score float64
		}
		matched := make([]codeScored, 0)
		for _, obj := range ds.Objects {
			if obj.ParentObjectID != "" {
				continue
			}
			docID := "object|" + obj.ID
			doc, ok := docs[docID]
			if !ok {
				continue
			}
			qLow := strings.ToLower(qualifiedName(obj.SchemaName, obj.Name))
			nLow := strings.ToLower(obj.Name)
			score := 0.0
			if identSet[qLow] {
				score += 10.0
			} else if identSet[nLow] {
				score += 8.0
			}
			for _, col := range colsByObj[obj.ID] {
				cLow := strings.ToLower(col.Name)
				if identSet[nLow+"."+cLow] {
					score += 4.0
				} else if len([]rune(cLow)) >= 4 && identSet[cLow] {
					score += 1.5
				}
			}
			if score > 0 {
				matched = append(matched, codeScored{doc: doc, score: score})
			}
		}
		for _, rt := range ds.Routines {
			docID := "routine|" + rt.ID
			doc, ok := docs[docID]
			if !ok {
				continue
			}
			qLow := strings.ToLower(qualifiedName(rt.SchemaName, rt.Name))
			nLow := strings.ToLower(rt.Name)
			if identSet[qLow] || identSet[nLow] {
				score := 9.0
				if identSet[qLow] {
					score = 10.0
				}
				matched = append(matched, codeScored{doc: doc, score: score})
			}
		}
		sort.Slice(matched, func(i, j int) bool {
			if matched[i].score != matched[j].score {
				return matched[i].score > matched[j].score
			}
			return matched[i].doc.label < matched[j].doc.label
		})
		for _, m := range matched {
			if len(candidates) >= maxSeedHits {
				break
			}
			docID := m.doc.kind + "|" + m.doc.id
			if seenDoc[docID] {
				continue
			}
			seenDoc[docID] = true
			candidates = append(candidates, rankedHit{doc: m.doc, reason: "code_match", score: m.score})
			if m.doc.kind == "object" {
				addSeedObj(m.doc.id)
			} else if m.doc.kind == "routine" {
				seedRoutineIDs = append(seedRoutineIDs, m.doc.id)
			}
		}
	}

	if len(candidates) == 0 && ftsExpr != "" {
		rows, err := memDB.QueryContext(ctx, `
			SELECT doc_id, bm25(docs, 0.0, 0.0, 0.0, 0.0, 8.0, 4.0, 1.5) AS rank
			FROM docs
			WHERE docs MATCH ?
			ORDER BY rank ASC, doc_id ASC
			LIMIT ?
		`, ftsExpr, maxSeedHits)
		if err != nil {
			return res, fmt.Errorf("query fts5: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var docID string
			var rank float64
			if err := rows.Scan(&docID, &rank); err != nil {
				return res, fmt.Errorf("scan fts5 hit: %w", err)
			}
			doc, ok := docs[docID]
			if !ok || seenDoc[docID] {
				continue
			}
			seenDoc[docID] = true
			reason := "bm25_match"
			if doc.kind == "saved_query" {
				reason = "saved_query"
			}
			score := math.Round((-rank)*100) / 100
			if score <= 0 {
				score = 0.01
			}
			candidates = append(candidates, rankedHit{doc: doc, reason: reason, score: score})
			if doc.kind == "object" {
				addSeedObj(doc.id)
			} else if doc.kind == "routine" {
				seedRoutineIDs = append(seedRoutineIDs, doc.id)
			}
		}
		if err := rows.Err(); err != nil {
			return res, err
		}
	}

	// Bidirectional expansion: when seed routines matched, pull in the tables they read/write.
	if len(seedRoutineIDs) > 0 {
		rtByID := make(map[string]storage.RoutineRecord, len(ds.Routines))
		for _, rt := range ds.Routines {
			rtByID[rt.ID] = rt
		}
		objsByDB := make(map[string][]storage.DBObjectRecord)
		for _, o := range ds.Objects {
			if o.ParentObjectID == "" {
				objsByDB[o.DatabaseID] = append(objsByDB[o.DatabaseID], o)
			}
		}
		otherDBsBySrv := make(map[string]map[string]bool)
		for _, d := range ds.Databases {
			if otherDBsBySrv[d.ServerID] == nil {
				otherDBsBySrv[d.ServerID] = make(map[string]bool)
			}
			otherDBsBySrv[d.ServerID][strings.ToLower(strings.TrimSpace(d.Name))] = true
		}
		for _, rtID := range seedRoutineIDs {
			rt, ok := rtByID[rtID]
			if !ok || strings.TrimSpace(rt.Definition) == "" {
				continue
			}
			db := dbByID[rt.DatabaseID]
			engine := storage.EngineMSSQL
			if srv, okSrv := srvByID[db.ServerID]; okSrv && srv.Engine != "" {
				engine = srv.Engine
			}
			otherDBs := make(map[string]bool, len(otherDBsBySrv[db.ServerID]))
			for n := range otherDBsBySrv[db.ServerID] {
				if !strings.EqualFold(n, db.Name) {
					otherDBs[n] = true
				}
			}
			reads, writes := analyzer.TableAccessForDB(engine, rt.Definition, db.Name, otherDBs, objsByDB[rt.DatabaseID])
			for _, touched := range append(writes, reads...) {
				docID := "object|" + touched.ID
				if seenDoc[docID] {
					continue
				}
				if doc, ok := docs[docID]; ok && inScope(doc.serverID, doc.databaseID) {
					seenDoc[docID] = true
					candidates = append(candidates, rankedHit{doc: doc, reason: "routine_table", score: 0.75})
					addSeedObj(touched.ID)
				}
			}
		}
	}

	if req.IncludeFKNeighbors && len(seedObjIDs) > 0 {
		for _, objID := range exporter.ExpandOneHopFK(seedObjIDs, ds.ForeignKeys) {
			docID := "object|" + objID
			if seenDoc[docID] {
				continue
			}
			if doc, ok := docs[docID]; ok && inScope(doc.serverID, doc.databaseID) {
				seenDoc[docID] = true
				candidates = append(candidates, rankedHit{doc: doc, reason: "fk_neighbor", score: 0.5})
			}
		}
	}

	if req.IncludeInferredRelations && len(seedObjIDs) > 0 {
		seedDBSet := make(map[string]bool)
		seedObjSet := make(map[string]bool, len(seedObjIDs))
		for _, id := range seedObjIDs {
			seedObjSet[id] = true
			if doc, ok := docs["object|"+id]; ok && doc.databaseID != "" {
				seedDBSet[doc.databaseID] = true
			}
		}
		for dbID := range seedDBSet {
			db, ok := dbByID[dbID]
			if !ok {
				continue
			}
			var dbObjs []storage.DBObjectRecord
			var dbCols []storage.ColumnRecord
			var dbFKs []storage.ForeignKeyRecord
			var dbRts []storage.RoutineRecord
			for _, o := range ds.Objects {
				if o.DatabaseID == dbID && o.ParentObjectID == "" {
					dbObjs = append(dbObjs, o)
					dbCols = append(dbCols, colsByObj[o.ID]...)
				}
			}
			for _, fk := range ds.ForeignKeys {
				if fk.DatabaseID == dbID {
					dbFKs = append(dbFKs, fk)
				}
			}
			for _, rt := range ds.Routines {
				if rt.DatabaseID == dbID {
					dbRts = append(dbRts, rt)
				}
			}
			var srvEngine storage.EngineKind
			if srv, okSrv := srvByID[db.ServerID]; okSrv {
				srvEngine = srv.Engine
			}
			rels := analyzer.InferDatabaseRelations(analyzer.InferRelationsInput{
				Engine:         srvEngine,
				ServerID:       db.ServerID,
				Database:       db,
				Objects:        dbObjs,
				Columns:        dbCols,
				ForeignKeys:    dbFKs,
				Routines:       dbRts,
				SavedQueries:   ds.SavedQueries,
				Dependencies:   ds.Dependencies,
				DismissedKeys:  ds.DismissedRelationKeys,
				FocusObjectIDs: seedObjSet,
			})
			for _, rel := range rels {
				if rel.Source == "fk" {
					continue
				}
				neighborID := ""
				if seedObjSet[rel.SrcObjectID] && !seedObjSet[rel.DstObjectID] {
					neighborID = rel.DstObjectID
				} else if seedObjSet[rel.DstObjectID] && !seedObjSet[rel.SrcObjectID] {
					neighborID = rel.SrcObjectID
				}
				if neighborID == "" {
					continue
				}
				docID := "object|" + neighborID
				if seenDoc[docID] {
					continue
				}
				doc, ok := docs[docID]
				if !ok || !inScope(doc.serverID, doc.databaseID) {
					continue
				}
				seenDoc[docID] = true
				reason := "key_column_match"
				score := 0.38
				switch rel.Source {
				case "virtual":
					reason = "virtual_relation"
					score = 0.65
				case "routine_join", "query_join":
					reason = "join_neighbor"
					score = 0.55
				}
				candidates = append(candidates, rankedHit{doc: doc, reason: reason, score: score})
			}
		}
	}

	if req.IncludeRoutines && len(seedObjIDs) > 0 {
		for _, rtID := range exporter.ExpandReferencingRoutines(seedObjIDs, ds.Objects, ds.Routines) {
			docID := "routine|" + rtID
			if seenDoc[docID] {
				continue
			}
			if doc, ok := docs[docID]; ok && inScope(doc.serverID, doc.databaseID) {
				seenDoc[docID] = true
				candidates = append(candidates, rankedHit{doc: doc, reason: "referencing_routine", score: 0.4})
			}
		}
	}

	if req.IncludeSavedQueries && len(seedObjIDs) > 0 {
		seedNames := make([]string, 0, len(seedObjIDs))
		for _, id := range seedObjIDs {
			if doc, ok := docs["object|"+id]; ok && doc.tableName != "" {
				seedNames = append(seedNames, doc.tableName)
			}
		}
		for _, sq := range ds.SavedQueries {
			docID := "saved_query|" + sq.ID
			if seenDoc[docID] {
				continue
			}
			doc, ok := docs[docID]
			if !ok {
				continue
			}
			for _, tbl := range seedNames {
				if analyzer.Mentions(sq.SQLText, tbl) {
					seenDoc[docID] = true
					candidates = append(candidates, rankedHit{doc: doc, reason: "saved_query", score: 0.35})
					break
				}
			}
		}
	}

	objSet := make(map[string]struct{})
	rtSet := make(map[string]struct{})
	sqSet := make(map[string]struct{})
	dbSet := make(map[string]struct{})
	srvSet := make(map[string]struct{})

	for _, c := range candidates {
		if len(res.Items) > 0 && res.EstimatedTokens+c.doc.tokens > budget {
			res.OmittedCount++
			continue
		}
		res.EstimatedTokens += c.doc.tokens
		res.Items = append(res.Items, SmartContextHit{
			Kind:            c.doc.kind,
			ID:              c.doc.id,
			Label:           c.doc.label,
			ServerID:        c.doc.serverID,
			DatabaseID:      c.doc.databaseID,
			DatabaseName:    c.doc.databaseName,
			Reason:          c.reason,
			Score:           c.score,
			EstimatedTokens: c.doc.tokens,
		})
		if c.doc.label != "" {
			res.Labels[c.doc.id] = c.doc.label
		}
		if c.doc.databaseID != "" {
			dbSet[c.doc.databaseID] = struct{}{}
			if c.doc.databaseName != "" {
				res.Labels[c.doc.databaseID] = c.doc.databaseName
			}
		}
		if c.doc.serverID != "" {
			srvSet[c.doc.serverID] = struct{}{}
		}
		switch c.doc.kind {
		case "object":
			objSet[c.doc.id] = struct{}{}
		case "routine":
			rtSet[c.doc.id] = struct{}{}
		case "saved_query":
			sqSet[c.doc.id] = struct{}{}
		}
	}

	res.ObjectIDs = sortedKeys(objSet)
	res.RoutineIDs = sortedKeys(rtSet)
	res.SavedQueryIDs = sortedKeys(sqSet)
	res.DatabaseIDs = sortedKeys(dbSet)
	res.ServerIDs = sortedKeys(srvSet)
	return res, nil
}

func qualifiedName(schema, name string) string {
	if schema == "" {
		return name
	}
	if name == "" {
		return schema
	}
	return schema + "." + name
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
