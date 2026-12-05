package logbook

import "tejonmap/internal/storage"

// Dataset holds decrypted catalog, annotation, dependency, bookmark, and saved-query slices in memory.
type Dataset struct {
	Servers      []storage.ServerRecord
	Databases    []storage.DatabaseRecord
	Objects      []storage.DBObjectRecord
	Columns      []storage.ColumnRecord
	Routines     []storage.RoutineRecord
	Annotations  []storage.AnnotationRecord
	Dependencies []storage.CatalogDependencyRecord
	Bookmarks    []storage.CatalogBookmarkRecord
	SavedQueries []storage.SavedQueryRecord
}

// SearchRequest configures an offline full-text and faceted search across the active workspace logbook.
type SearchRequest struct {
	Query           string   `json:"query"`
	ServerID        string   `json:"server_id"`
	DatabaseID      string   `json:"database_id"`
	Kinds           []string `json:"kinds"`
	DocStatus       string   `json:"doc_status"`
	Marker          string   `json:"marker"`
	HasDependencies bool     `json:"has_dependencies"`
	SchemaName      string   `json:"schema_name"`
	DataType        string   `json:"data_type"`
	MatchIn         []string `json:"match_in"`
	SortBy          string   `json:"sort_by"`
	Limit           int      `json:"limit"`
	Offset          int      `json:"offset"`
}

// HighlightSegment represents one plain-text slice of a search snippet with a match flag.
// Callers must render Text with plain-text interpolation and <mark> elements rather than v-html.
type HighlightSegment struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}

// SearchHit describes one matched entity in logbook search results.
type SearchHit struct {
	Kind              string             `json:"kind"`
	CanonicalKey      string             `json:"canonical_key"`
	Title             string             `json:"title"`
	Breadcrumb        string             `json:"breadcrumb"`
	ServerID          string             `json:"server_id"`
	ServerName        string             `json:"server_name"`
	DatabaseID        string             `json:"database_id"`
	DatabaseName      string             `json:"database_name"`
	ObjectID          string             `json:"object_id"`
	SchemaName        string             `json:"schema_name"`
	ObjectName        string             `json:"object_name"`
	ColumnName        string             `json:"column_name"`
	RoutineID         string             `json:"routine_id"`
	RoutineType       string             `json:"routine_type"`
	SavedQueryID      string             `json:"saved_query_id"`
	DataType          string             `json:"data_type"`
	DocStatus         string             `json:"doc_status"`
	HasHumanNote      bool               `json:"has_human_note"`
	HasAIDraft        bool               `json:"has_ai_draft"`
	HumanNotePreview  string             `json:"human_note_preview"`
	NativeDescription string             `json:"native_description"`
	Marker            string             `json:"marker"`
	OutgoingDepCount  int                `json:"outgoing_dep_count"`
	IncomingDepCount  int                `json:"incoming_dep_count"`
	UpdatedAt         string             `json:"updated_at"`
	MatchedFields     []string           `json:"matched_fields"`
	SnippetField      string             `json:"snippet_field"`
	SnippetSegments   []HighlightSegment `json:"snippet_segments"`
	Score             float64            `json:"score"`
}

// SearchFacets holds aggregated counts and available schemas for the active scope.
type SearchFacets struct {
	ByKind            map[string]int `json:"by_kind"`
	ByMarker          map[string]int `json:"by_marker"`
	DocumentedCount   int            `json:"documented_count"`
	UndocumentedCount int            `json:"undocumented_count"`
	Schemas           []string       `json:"schemas"`
}

// SearchResult wraps paginated search hits, timing, relaxed OR fallback info, and facet summaries.
type SearchResult struct {
	Query        string       `json:"query"`
	Total        int          `json:"total"`
	HasMore      bool         `json:"has_more"`
	RelaxedMatch bool         `json:"relaxed_match"`
	TookMs       int64        `json:"took_ms"`
	Items        []SearchHit  `json:"items"`
	Facets       SearchFacets `json:"facets"`
}
