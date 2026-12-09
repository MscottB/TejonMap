package logbook

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	defaultSearchLimit = 50
	maxSearchLimit     = 200
)

var matchInToFTSCol = map[string]string{
	"name":        "name_col",
	"human_note":  "human_note_col",
	"ai_draft":    "ai_draft_col",
	"native_desc": "native_desc_col",
	"dependency":  "dep_col",
	"marker":      "marker_tags_col",
	"column_meta": "column_meta_col",
	"definition":  "definition_col",
}

type scoredDoc struct {
	doc   *docRecord
	score float64
}

type searchFilterSpec struct {
	serverID        string
	databaseID      string
	kindSet         map[string]struct{}
	docStatus       string
	marker          string
	hasDependencies bool
	schemaName      string
	dataTypeLower   string
}

// Search executes an offline full-text and faceted search over the indexed workspace catalog.
func (idx *Index) Search(ctx context.Context, req SearchRequest) (SearchResult, error) {
	started := time.Now()
	if ctx == nil {
		ctx = context.Background()
	}
	trimmedQuery := strings.TrimSpace(req.Query)
	res := SearchResult{
		Query: trimmedQuery,
		Items: []SearchHit{},
		Facets: SearchFacets{
			ByKind:   map[string]int{},
			ByMarker: map[string]int{},
			Schemas:  []string{},
		},
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	if idx == nil {
		return res, errors.New("logbook index is nil")
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	if idx.closed || idx.memDB == nil {
		return res, errors.New("logbook index is closed")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	} else if limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	sortBy := strings.ToLower(strings.TrimSpace(req.SortBy))
	if sortBy == "" {
		sortBy = "relevance"
	}

	filters := parseSearchFilters(req)
	res.Facets.Schemas = idx.collectSchemasInScope(filters.serverID, filters.databaseID)

	ftsCols, allowedFields, invalidMatchIn := resolveMatchIn(req.MatchIn)
	if invalidMatchIn {
		res.TookMs = time.Since(started).Milliseconds()
		return res, nil
	}

	var (
		plan      ftsQueryPlan
		baseScope []scoredDoc
		filtered  []scoredDoc
	)

	if trimmedQuery != "" {
		plan = buildFTSPlan(trimmedQuery)
		if !plan.hasTerms() {
			res.TookMs = time.Since(started).Milliseconds()
			return res, nil
		}

		andExpr := wrapFTSColumns(plan.andExpr, ftsCols)
		andHits, err := idx.queryFTS5(ctx, andExpr)
		if err != nil {
			return res, err
		}
		baseScope = filterScopeOnly(andHits, filters.serverID, filters.databaseID)
		filtered = applyFacetFilters(baseScope, filters)

		if len(filtered) == 0 && plan.orExpr != "" {
			orExpr := wrapFTSColumns(plan.orExpr, ftsCols)
			orHits, err := idx.queryFTS5(ctx, orExpr)
			if err != nil {
				return res, err
			}
			orBaseScope := filterScopeOnly(orHits, filters.serverID, filters.databaseID)
			orFiltered := applyFacetFilters(orBaseScope, filters)
			if len(orFiltered) > 0 {
				baseScope = orBaseScope
				filtered = orFiltered
				res.RelaxedMatch = true
			}
		}
	} else {
		allDocs := make([]scoredDoc, 0, len(idx.docs))
		for _, d := range idx.docs {
			allDocs = append(allDocs, scoredDoc{doc: d, score: 0})
		}
		baseScope = filterScopeOnly(allDocs, filters.serverID, filters.databaseID)
		filtered = applyFacetFilters(baseScope, filters)
	}

	populateSearchFacets(&res.Facets, baseScope)
	sortScoredDocs(filtered, sortBy, trimmedQuery != "")

	res.Total = len(filtered)
	if offset >= res.Total {
		res.HasMore = false
		res.TookMs = time.Since(started).Milliseconds()
		return res, nil
	}

	end := offset + limit
	if end > res.Total {
		end = res.Total
	}
	res.HasMore = end < res.Total

	res.Items = make([]SearchHit, 0, end-offset)
	for _, item := range filtered[offset:end] {
		d := item.doc
		docStatus := "undocumented"
		if d.isDocumented() {
			docStatus = "documented"
		}

		matchedFields := []string{}
		snippetField := ""
		snippetSegments := []HighlightSegment{}
		if plan.hasTerms() {
			matchedFields, snippetField, snippetSegments = buildHighlightSnippet(docSnippetFields(d), allowedFields, plan)
		}

		res.Items = append(res.Items, SearchHit{
			Kind:              d.Kind,
			CanonicalKey:      d.CanonicalKey,
			Title:             d.Title,
			Breadcrumb:        d.Breadcrumb,
			ServerID:          d.ServerID,
			ServerName:        d.ServerName,
			DatabaseID:        d.DatabaseID,
			DatabaseName:      d.DatabaseName,
			ObjectID:          d.ObjectID,
			SchemaName:        d.SchemaName,
			ObjectName:        d.ObjectName,
			ColumnName:        d.ColumnName,
			RoutineID:         d.RoutineID,
			RoutineType:       d.RoutineType,
			SavedQueryID:      d.SavedQueryID,
			DataType:          d.DataType,
			DocStatus:         docStatus,
			HasHumanNote:      d.HasHumanNote,
			HasAIDraft:        d.HasAIDraft,
			HumanNotePreview:  previewRunes(d.HumanNote, 240),
			NativeDescription: d.NativeDescription,
			Marker:            d.Marker,
			DBStatus:          d.DBStatus,
			OutgoingDepCount:  len(d.OutgoingDeps),
			IncomingDepCount:  len(d.IncomingDeps),
			UpdatedAt:         d.UpdatedAt,
			MatchedFields:     matchedFields,
			SnippetField:      snippetField,
			SnippetSegments:   snippetSegments,
			Score:             item.score,
		})
	}

	res.TookMs = time.Since(started).Milliseconds()
	return res, nil
}

func (idx *Index) queryFTS5(ctx context.Context, matchExpr string) ([]scoredDoc, error) {
	rows, err := idx.memDB.QueryContext(ctx, `
		SELECT doc_key, bm25(logbook_docs, 0.0, 8.0, 10.0, 9.0, 4.0, 6.0, 5.0, 3.0, 1.5) AS rank
		FROM logbook_docs
		WHERE logbook_docs MATCH ?
		ORDER BY rank ASC, doc_key ASC
	`, matchExpr)
	if err != nil {
		return nil, fmt.Errorf("query logbook fts5: %w", err)
	}
	defer rows.Close()

	out := make([]scoredDoc, 0)
	for rows.Next() {
		var docKey string
		var rank float64
		if err := rows.Scan(&docKey, &rank); err != nil {
			return nil, fmt.Errorf("scan logbook fts5 hit: %w", err)
		}
		d, ok := idx.byDocKey[docKey]
		if !ok {
			continue
		}
		score := math.Round((-rank)*100) / 100
		if score <= 0 {
			score = 0.01
		}
		out = append(out, scoredDoc{doc: d, score: score})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate logbook fts5 rows: %w", err)
	}
	return out, nil
}

func (idx *Index) collectSchemasInScope(serverID, databaseID string) []string {
	seen := make(map[string]struct{})
	for _, d := range idx.docs {
		if serverID != "" && d.ServerID != serverID {
			continue
		}
		if databaseID != "" && d.DatabaseID != databaseID {
			continue
		}
		if s := strings.TrimSpace(d.SchemaName); s != "" {
			seen[s] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for s := range seen {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i]), strings.ToLower(out[j])
		if li != lj {
			return li < lj
		}
		return out[i] < out[j]
	})
	return out
}

func parseSearchFilters(req SearchRequest) searchFilterSpec {
	spec := searchFilterSpec{
		serverID:        strings.TrimSpace(req.ServerID),
		databaseID:      strings.TrimSpace(req.DatabaseID),
		docStatus:       strings.ToLower(strings.TrimSpace(req.DocStatus)),
		marker:          strings.ToLower(strings.TrimSpace(req.Marker)),
		hasDependencies: req.HasDependencies,
		schemaName:      strings.TrimSpace(req.SchemaName),
		dataTypeLower:   strings.ToLower(strings.TrimSpace(req.DataType)),
	}
	if len(req.Kinds) > 0 {
		set := make(map[string]struct{}, len(req.Kinds))
		for _, k := range req.Kinds {
			clean := strings.ToLower(strings.TrimSpace(k))
			if clean != "" {
				set[clean] = struct{}{}
			}
		}
		if len(set) > 0 {
			spec.kindSet = set
		}
	}
	return spec
}

func resolveMatchIn(matchIn []string) (ftsCols []string, allowedFields map[string]struct{}, invalid bool) {
	if len(matchIn) == 0 {
		return nil, nil, false
	}
	hasNonEmpty := false
	seen := make(map[string]struct{}, len(matchIn))
	allowedFields = make(map[string]struct{}, len(matchIn))
	for _, raw := range matchIn {
		field := strings.ToLower(strings.TrimSpace(raw))
		if field == "" {
			continue
		}
		hasNonEmpty = true
		col, ok := matchInToFTSCol[field]
		if !ok {
			continue
		}
		allowedFields[field] = struct{}{}
		if _, dup := seen[col]; !dup {
			seen[col] = struct{}{}
			ftsCols = append(ftsCols, col)
		}
	}
	if hasNonEmpty && len(ftsCols) == 0 {
		return nil, nil, true
	}
	return ftsCols, allowedFields, false
}

func filterScopeOnly(docs []scoredDoc, serverID, databaseID string) []scoredDoc {
	if serverID == "" && databaseID == "" {
		return docs
	}
	out := make([]scoredDoc, 0, len(docs))
	for _, item := range docs {
		if serverID != "" && item.doc.ServerID != serverID {
			continue
		}
		if databaseID != "" && item.doc.DatabaseID != databaseID {
			continue
		}
		out = append(out, item)
	}
	return out
}

func applyFacetFilters(docs []scoredDoc, f searchFilterSpec) []scoredDoc {
	out := make([]scoredDoc, 0, len(docs))
	for _, item := range docs {
		if matchesFacets(item.doc, f) {
			out = append(out, item)
		}
	}
	return out
}

func matchesFacets(d *docRecord, f searchFilterSpec) bool {
	if len(f.kindSet) > 0 {
		if _, ok := f.kindSet[d.Kind]; !ok {
			return false
		}
	}
	switch f.docStatus {
	case "", "all":
	case "documented":
		if !d.isDocumented() {
			return false
		}
	case "human_only":
		if !d.HasHumanNote {
			return false
		}
	case "ai_draft":
		if !d.HasAIDraft || d.HasHumanNote {
			return false
		}
	case "undocumented":
		if d.isDocumented() || d.Kind == "saved_query" {
			return false
		}
	default:
		return false
	}

	switch f.marker {
	case "", "all":
	case "any":
		if d.Marker == "" {
			return false
		}
	case "critical", "important", "review", "deprecated":
		if d.Marker != f.marker {
			return false
		}
	default:
		return false
	}

	if f.hasDependencies && !d.HasDeclaredDep {
		return false
	}
	if f.schemaName != "" && !strings.EqualFold(d.SchemaName, f.schemaName) {
		return false
	}
	if f.dataTypeLower != "" && !strings.Contains(strings.ToLower(d.DataType), f.dataTypeLower) {
		return false
	}
	return true
}

func populateSearchFacets(facets *SearchFacets, baseScope []scoredDoc) {
	for _, item := range baseScope {
		d := item.doc
		facets.ByKind[d.Kind]++
		if d.Marker != "" {
			facets.ByMarker[d.Marker]++
		}
		if d.isDocumented() {
			facets.DocumentedCount++
		} else if d.Kind != "saved_query" {
			facets.UndocumentedCount++
		}
	}
}

func sortScoredDocs(items []scoredDoc, sortBy string, hasQuery bool) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch sortBy {
		case "name_asc":
			return compareByNameAsc(a.doc, b.doc)
		case "updated_desc":
			if a.doc.UpdatedAt != b.doc.UpdatedAt {
				return a.doc.UpdatedAt > b.doc.UpdatedAt
			}
			if a.score != b.score {
				return a.score > b.score
			}
			return compareByNameAsc(a.doc, b.doc)
		default: // "relevance"
			if hasQuery {
				if a.score != b.score {
					return a.score > b.score
				}
				return compareByNameAsc(a.doc, b.doc)
			}
			aDoc, bDoc := a.doc.isDocumented(), b.doc.isDocumented()
			if aDoc != bDoc {
				return aDoc
			}
			if a.doc.UpdatedAt != b.doc.UpdatedAt {
				return a.doc.UpdatedAt > b.doc.UpdatedAt
			}
			return compareByNameAsc(a.doc, b.doc)
		}
	})
}

func compareByNameAsc(a, b *docRecord) bool {
	la, lb := strings.ToLower(a.Title), strings.ToLower(b.Title)
	if la != lb {
		return la < lb
	}
	if a.Title != b.Title {
		return a.Title < b.Title
	}
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	return a.CanonicalKey < b.CanonicalKey
}

func docSnippetFields(d *docRecord) map[string]string {
	return map[string]string{
		"human_note":  d.HumanNote,
		"ai_draft":    d.AIDraftText,
		"dependency":  d.DepText,
		"native_desc": d.NativeDescription,
		"marker":      d.MarkerText,
		"column_meta": d.ColumnMetaText,
		"definition":  d.Definition,
		"name":        d.NameText,
	}
}
