package app

import (
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

const (
	maxMatcherTerms      = 80
	maxMatcherCandidates = 60
)

// MatchDatabasesRequest holds pasted identifiers from source code to match against the offline catalog.
type MatchDatabasesRequest struct {
	RawTerms string `json:"raw_terms"`
	ServerID string `json:"server_id"`
}

// DatabaseTermMatch describes a single identifier match inside a candidate database.
type DatabaseTermMatch struct {
	Term              string `json:"term"`
	Kind              string `json:"kind"` // "table" | "view" | "synonym" | "column" | "routine"
	MatchType         string `json:"match_type"` // "exact" | "partial"
	ObjectID          string `json:"object_id,omitempty"`
	RoutineID         string `json:"routine_id,omitempty"`
	SchemaName        string `json:"schema_name,omitempty"`
	ObjectName        string `json:"object_name,omitempty"`
	ColumnName        string `json:"column_name,omitempty"`
	DataType          string `json:"data_type,omitempty"`
	IsNullable        bool   `json:"is_nullable,omitempty"`
	IsPK              bool   `json:"is_pk,omitempty"`
	DefaultExpr       string `json:"default_expr,omitempty"`
	CheckOrEnumValues string `json:"check_or_enum_values,omitempty"`
}

// DatabaseMatchCandidate ranks one cataloged database by how many pasted identifiers it contains.
type DatabaseMatchCandidate struct {
	ServerID          string                        `json:"server_id"`
	ServerName        string                        `json:"server_name"`
	Engine            string                        `json:"engine"`
	DatabaseID        string                        `json:"database_id"`
	DatabaseName      string                        `json:"database_name"`
	MatchedTermsCount int                           `json:"matched_terms_count"`
	TotalTermsCount   int                           `json:"total_terms_count"`
	ExactMatchCount   int                           `json:"exact_match_count"`
	Score             int                           `json:"score"`
	CoveragePct       int                           `json:"coverage_pct"`
	Matches           []DatabaseTermMatch           `json:"matches"`
	MissingTerms      []string                      `json:"missing_terms"`
	Usage             *storage.ObjectUsageStatRecord `json:"usage,omitempty"`
}

// MatchDatabasesResult returns the parsed terms and ranked candidate databases.
type MatchDatabasesResult struct {
	Terms               []string                 `json:"terms"`
	Candidates          []DatabaseMatchCandidate `json:"candidates"`
	TermsTruncated      bool                     `json:"terms_truncated,omitempty"`
	TotalTermsInput     int                      `json:"total_terms_input,omitempty"`
	MaxTerms            int                      `json:"max_terms,omitempty"`
	CandidatesTruncated bool                     `json:"candidates_truncated,omitempty"`
	TotalCandidates     int                      `json:"total_candidates,omitempty"`
	MaxCandidates       int                      `json:"max_candidates,omitempty"`
}

// MatchDatabasesByIdentifiers matches pasted table, column, and routine names against the
// offline catalog to help identify which database(s) a source-code repository targets.
func (s *Service) MatchDatabasesByIdentifiers(req MatchDatabasesRequest) (MatchDatabasesResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return MatchDatabasesResult{}, err
	}
	terms, totalUniqueTerms := parseIdentifierTerms(req.RawTerms)
	if len(terms) == 0 {
		return MatchDatabasesResult{
			Terms:      []string{},
			Candidates: []DatabaseMatchCandidate{},
		}, nil
	}

	ctx := s.baseContext()
	st := s.activeStore()
	serverFilter := strings.TrimSpace(req.ServerID)

	catalog, err := st.ListMatcherCatalog(ctx, serverFilter)
	if err != nil {
		return MatchDatabasesResult{}, err
	}
	servers, err := st.ListServers(ctx)
	if err != nil {
		return MatchDatabasesResult{}, err
	}
	srvByID := make(map[string]storage.ServerRecord, len(servers))
	for _, srv := range servers {
		srvByID[srv.ID] = srv
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return MatchDatabasesResult{}, err
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(dbs))
	for _, db := range dbs {
		if serverFilter != "" && db.ServerID != serverFilter {
			continue
		}
		dbByID[db.ID] = db
	}
	usageList, err := st.ListAllDatabaseUsageStats(ctx)
	if err != nil {
		return MatchDatabasesResult{}, err
	}
	usageByKey := make(map[string]storage.ObjectUsageStatRecord, len(usageList))
	for _, u := range usageList {
		if serverFilter != "" && u.ServerID != serverFilter {
			continue
		}
		usageByKey[usageKey(u.ServerID, u.DatabaseName)] = u
	}

	// Group catalog items by database_id for fast per-database scoring.
	type dbBucket struct {
		serverID   string
		serverName string
		engine     string
		dbID       string
		dbName     string
		objects    []storage.MatcherObjectRow
		columns    []storage.MatcherColumnRow
		routines   []storage.MatcherRoutineRow
	}
	buckets := make(map[string]*dbBucket)
	ensureBucket := func(dbID string) *dbBucket {
		b, ok := buckets[dbID]
		if !ok {
			dbRec, hasDB := dbByID[dbID]
			if !hasDB {
				return nil
			}
			srv := srvByID[dbRec.ServerID]
			b = &dbBucket{
				serverID:   dbRec.ServerID,
				serverName: srv.Name,
				engine:     string(srv.Engine),
				dbID:       dbRec.ID,
				dbName:     dbRec.Name,
			}
			buckets[dbID] = b
		}
		return b
	}
	for _, o := range catalog.Objects {
		if b := ensureBucket(o.DatabaseID); b != nil {
			b.objects = append(b.objects, o)
		}
	}
	for _, c := range catalog.Columns {
		if b := ensureBucket(c.DatabaseID); b != nil {
			b.columns = append(b.columns, c)
		}
	}
	for _, r := range catalog.Routines {
		if b := ensureBucket(r.DatabaseID); b != nil {
			b.routines = append(b.routines, r)
		}
	}

	candidates := make([]DatabaseMatchCandidate, 0)
	for _, b := range buckets {
		var (
			matches    []DatabaseTermMatch
			missing    []string
			exactCount int
			score      int
		)
		for _, term := range terms {
			best, bestPts, matched := matchTermInBucket(term, b.dbName, b.engine, b.objects, b.columns, b.routines)
			if !matched {
				missing = append(missing, term)
				continue
			}
			matches = append(matches, best)
			score += bestPts
			if best.MatchType == "exact" {
				exactCount++
			}
		}
		if len(matches) == 0 {
			continue
		}
		if missing == nil {
			missing = []string{}
		}
		var usagePtr *storage.ObjectUsageStatRecord
		if u, ok := usageByKey[usageKey(b.serverID, b.dbName)]; ok {
			uCopy := u
			usagePtr = &uCopy
		}
		candidates = append(candidates, DatabaseMatchCandidate{
			ServerID:          b.serverID,
			ServerName:        b.serverName,
			Engine:            b.engine,
			DatabaseID:        b.dbID,
			DatabaseName:      b.dbName,
			MatchedTermsCount: len(matches),
			TotalTermsCount:   len(terms),
			ExactMatchCount:   exactCount,
			Score:             score,
			CoveragePct:       (len(matches) * 100) / len(terms),
			Matches:           matches,
			MissingTerms:      missing,
			Usage:             usagePtr,
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.MatchedTermsCount != b.MatchedTermsCount {
			return a.MatchedTermsCount > b.MatchedTermsCount
		}
		if a.ExactMatchCount != b.ExactMatchCount {
			return a.ExactMatchCount > b.ExactMatchCount
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		aAct := maxUsageTimestamp(a.Usage)
		bAct := maxUsageTimestamp(b.Usage)
		if aAct != bAct {
			return aAct > bAct
		}
		if a.ServerName != b.ServerName {
			return strings.ToLower(a.ServerName) < strings.ToLower(b.ServerName)
		}
		return strings.ToLower(a.DatabaseName) < strings.ToLower(b.DatabaseName)
	})

	totalCandidates := len(candidates)
	candidatesTruncated := false
	if len(candidates) > maxMatcherCandidates {
		candidates = candidates[:maxMatcherCandidates]
		candidatesTruncated = true
	}

	return MatchDatabasesResult{
		Terms:               terms,
		Candidates:          candidates,
		TermsTruncated:      totalUniqueTerms > len(terms),
		TotalTermsInput:     totalUniqueTerms,
		MaxTerms:            maxMatcherTerms,
		CandidatesTruncated: candidatesTruncated,
		TotalCandidates:     totalCandidates,
		MaxCandidates:       maxMatcherCandidates,
	}, nil
}

func usageKey(serverID, dbName string) string {
	return strings.TrimSpace(serverID) + "|" + strings.ToLower(strings.TrimSpace(dbName))
}

func maxUsageTimestamp(u *storage.ObjectUsageStatRecord) string {
	if u == nil {
		return ""
	}
	best := u.LastWriteAt
	if u.LastReadAt > best {
		best = u.LastReadAt
	}
	if u.DDLModifiedAt > best && best == "" {
		best = u.DDLModifiedAt
	}
	return best
}

func parseIdentifierTerms(raw string) ([]string, int) {
	parts := splitQuoteAwareTerms(raw)
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, min(len(parts), maxMatcherTerms))
	totalUnique := 0
	for _, p := range parts {
		cleaned := cleanIdentifierToken(p)
		if cleaned == "" {
			continue
		}
		low := strings.ToLower(cleaned)
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		totalUnique++
		if len(out) < maxMatcherTerms {
			out = append(out, cleaned)
		}
	}
	return out, totalUnique
}

// splitQuoteAwareTerms splits pasted identifier lists on commas, semicolons, and whitespace
// OUTSIDE of bracketed ([Order Details]), backticked (`order details`), or double-quoted
// ("Order Details") identifiers so spaces inside quoted names are preserved.
func splitQuoteAwareTerms(raw string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if quote != 0 {
			cur.WriteByte(ch)
			if (quote == '[' && ch == ']') || (quote != '[' && ch == quote) {
				quote = 0
			}
			continue
		}
		switch ch {
		case '[', '`', '"':
			quote = ch
			cur.WriteByte(ch)
		case ',', ';', '\n', '\r', '\t', ' ':
			flush()
		default:
			cur.WriteByte(ch)
		}
	}
	flush()
	return out
}

func cleanIdentifierToken(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Split on dots outside quotes while stripping surrounding quote delimiters per segment.
	var segs []string
	var cur strings.Builder
	var quote byte
	flushSeg := func() {
		seg := strings.TrimSpace(cur.String())
		seg = strings.Trim(seg, " []`\"'(),;:")
		if seg != "" {
			segs = append(segs, seg)
		}
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if (quote == '[' && ch == ']') || (quote != '[' && ch == quote) {
				quote = 0
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		switch ch {
		case '[', '`', '"':
			quote = ch
		case '.':
			flushSeg()
		default:
			cur.WriteByte(ch)
		}
	}
	flushSeg()
	return strings.Join(segs, ".")
}

func matchTermInBucket(
	term string,
	dbName string,
	engine string,
	objects []storage.MatcherObjectRow,
	columns []storage.MatcherColumnRow,
	routines []storage.MatcherRoutineRow,
) (DatabaseTermMatch, int, bool) {
	low := strings.ToLower(term)
	dbLow := strings.ToLower(strings.TrimSpace(dbName))
	isMySQL := strings.EqualFold(engine, string(storage.EngineMySQL)) || strings.EqualFold(engine, string(storage.EngineMariaDB))
	parts := strings.Split(low, ".")
	hasDot := len(parts) >= 2
	hasThree := len(parts) >= 3
	dbPart := ""
	leftPart := ""
	rightPart := low
	if hasDot {
		leftPart = parts[len(parts)-2]
		rightPart = parts[len(parts)-1]
	}
	if hasThree {
		dbPart = parts[len(parts)-3]
	}

	var (
		best    DatabaseTermMatch
		bestPts int
	)
	consider := func(m DatabaseTermMatch, pts int) {
		if pts > bestPts {
			best = m
			bestPts = pts
		}
	}

	for _, o := range objects {
		oName := strings.ToLower(o.Name)
		oSchema := strings.ToLower(o.SchemaName)
		kind := normalizeObjectKind(o.ObjectType)
		if hasThree {
			if dbLow == dbPart && (oSchema == leftPart || (oSchema == "" && isMySQL && leftPart == dbPart)) && oName == rightPart {
				consider(DatabaseTermMatch{
					Term:       term,
					Kind:       kind,
					MatchType:  "exact",
					ObjectID:   o.ID,
					SchemaName: o.SchemaName,
					ObjectName: o.Name,
				}, 105)
			}
			continue
		}
		if hasDot {
			if (oSchema == leftPart && oName == rightPart) ||
				((oSchema == "" || isMySQL) && dbLow == leftPart && oName == rightPart) {
				consider(DatabaseTermMatch{
					Term:       term,
					Kind:       kind,
					MatchType:  "exact",
					ObjectID:   o.ID,
					SchemaName: o.SchemaName,
					ObjectName: o.Name,
				}, 100)
			}
			continue
		}
		if oName == low {
			consider(DatabaseTermMatch{
				Term:       term,
				Kind:       kind,
				MatchType:  "exact",
				ObjectID:   o.ID,
				SchemaName: o.SchemaName,
				ObjectName: o.Name,
			}, 95)
		} else if len(low) >= 3 && strings.Contains(oName, low) {
			consider(DatabaseTermMatch{
				Term:       term,
				Kind:       kind,
				MatchType:  "partial",
				ObjectID:   o.ID,
				SchemaName: o.SchemaName,
				ObjectName: o.Name,
			}, 45)
		}
	}

	for _, r := range routines {
		rName := strings.ToLower(r.Name)
		rSchema := strings.ToLower(r.SchemaName)
		if hasThree {
			if dbLow == dbPart && (rSchema == leftPart || (rSchema == "" && isMySQL && leftPart == dbPart)) && rName == rightPart {
				consider(DatabaseTermMatch{
					Term:       term,
					Kind:       "routine",
					MatchType:  "exact",
					RoutineID:  r.ID,
					SchemaName: r.SchemaName,
					ObjectName: r.Name,
				}, 105)
			}
			continue
		}
		if hasDot {
			if (rSchema == leftPart && rName == rightPart) ||
				((rSchema == "" || isMySQL) && dbLow == leftPart && rName == rightPart) {
				consider(DatabaseTermMatch{
					Term:       term,
					Kind:       "routine",
					MatchType:  "exact",
					RoutineID:  r.ID,
					SchemaName: r.SchemaName,
					ObjectName: r.Name,
				}, 100)
			}
			continue
		}
		if rName == low {
			consider(DatabaseTermMatch{
				Term:       term,
				Kind:       "routine",
				MatchType:  "exact",
				RoutineID:  r.ID,
				SchemaName: r.SchemaName,
				ObjectName: r.Name,
			}, 95)
		} else if len(low) >= 3 && strings.Contains(rName, low) {
			consider(DatabaseTermMatch{
				Term:       term,
				Kind:       "routine",
				MatchType:  "partial",
				RoutineID:  r.ID,
				SchemaName: r.SchemaName,
				ObjectName: r.Name,
			}, 45)
		}
	}

	for _, c := range columns {
		cName := strings.ToLower(c.Name)
		tName := strings.ToLower(c.ObjectName)
		cSchema := strings.ToLower(c.SchemaName)
		if hasThree {
			if (cSchema == dbPart || ((cSchema == "" || isMySQL) && dbLow == dbPart)) && tName == leftPart && cName == rightPart {
				consider(DatabaseTermMatch{
					Term:              term,
					Kind:              "column",
					MatchType:         "exact",
					ObjectID:          c.ObjectID,
					SchemaName:        c.SchemaName,
					ObjectName:        c.ObjectName,
					ColumnName:        c.Name,
					DataType:          c.DataType,
					IsNullable:        c.IsNullable,
					IsPK:              c.IsPK,
					DefaultExpr:       c.DefaultExpr,
					CheckOrEnumValues: c.CheckOrEnumValues,
				}, 105)
			}
			continue
		}
		if hasDot {
			if tName == leftPart && cName == rightPart {
				consider(DatabaseTermMatch{
					Term:              term,
					Kind:              "column",
					MatchType:         "exact",
					ObjectID:          c.ObjectID,
					SchemaName:        c.SchemaName,
					ObjectName:        c.ObjectName,
					ColumnName:        c.Name,
					DataType:          c.DataType,
					IsNullable:        c.IsNullable,
					IsPK:              c.IsPK,
					DefaultExpr:       c.DefaultExpr,
					CheckOrEnumValues: c.CheckOrEnumValues,
				}, 100)
			}
			continue
		}
		if cName == low {
			consider(DatabaseTermMatch{
				Term:              term,
				Kind:              "column",
				MatchType:         "exact",
				ObjectID:          c.ObjectID,
				SchemaName:        c.SchemaName,
				ObjectName:        c.ObjectName,
				ColumnName:        c.Name,
				DataType:          c.DataType,
				IsNullable:        c.IsNullable,
				IsPK:              c.IsPK,
				DefaultExpr:       c.DefaultExpr,
				CheckOrEnumValues: c.CheckOrEnumValues,
			}, 85)
		} else if len(low) >= 3 && strings.Contains(cName, low) {
			consider(DatabaseTermMatch{
				Term:              term,
				Kind:              "column",
				MatchType:         "partial",
				ObjectID:          c.ObjectID,
				SchemaName:        c.SchemaName,
				ObjectName:        c.ObjectName,
				ColumnName:        c.Name,
				DataType:          c.DataType,
				IsNullable:        c.IsNullable,
				IsPK:              c.IsPK,
				DefaultExpr:       c.DefaultExpr,
				CheckOrEnumValues: c.CheckOrEnumValues,
			}, 35)
		}
	}

	return best, bestPts, bestPts > 0
}

func normalizeObjectKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "view", "materialized_view":
		return "view"
	case "synonym":
		return "synonym"
	default:
		return "table"
	}
}
