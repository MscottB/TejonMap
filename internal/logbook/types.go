package logbook

import "tejonmap/internal/storage"

// Dataset holds decrypted catalog, annotation, dependency, bookmark, and saved-query slices in memory.
type Dataset struct {
	Servers           []storage.ServerRecord
	Databases         []storage.DatabaseRecord
	Objects           []storage.DBObjectRecord
	Columns           []storage.ColumnRecord
	Routines          []storage.RoutineRecord
	Annotations       []storage.AnnotationRecord
	Dependencies      []storage.CatalogDependencyRecord
	Bookmarks         []storage.CatalogBookmarkRecord
	SavedQueries      []storage.SavedQueryRecord
	Applications         []storage.ApplicationRecord
	ApplicationAssets    []storage.ApplicationAssetRecord
	DatabaseActivityByID map[string]storage.DatabaseActivitySummary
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
	DBStatus          string             `json:"db_status,omitempty"`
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

// DependencySummary describes a resolved declared dependency link in readable form.
type DependencySummary struct {
	ID          string `json:"id"`
	SourceKind  string `json:"source_kind"`
	SourceKey   string `json:"source_key"`
	SourceLabel string `json:"source_label"`
	TargetKind  string `json:"target_kind"`
	TargetKey   string `json:"target_key"`
	TargetLabel string `json:"target_label"`
	IsExternal  bool   `json:"is_external"`
	Notes       string `json:"notes"`
	UpdatedAt   string `json:"updated_at"`
}

// ObjectSizeItem summarizes read-only storage metrics for one table or materialized view.
type ObjectSizeItem struct {
	ObjectID    string  `json:"object_id"`
	SchemaName  string  `json:"schema_name"`
	ObjectName  string  `json:"object_name"`
	ObjectType  string  `json:"object_type"`
	RowEstimate int64   `json:"row_estimate"`
	TotalMB     float64 `json:"total_mb"`
	DataMB      float64 `json:"data_mb,omitempty"`
	IndexMB     float64 `json:"index_mb,omitempty"`
	LobMB       float64 `json:"lob_mb,omitempty"`
	DataFreeMB  float64 `json:"data_free_mb,omitempty"`
}

// DatabaseSummary summarizes documentation coverage and metadata for one cataloged database.
type DatabaseSummary struct {
	ServerID           string                       `json:"server_id"`
	ServerName         string                       `json:"server_name"`
	ServerEngine       string                       `json:"server_engine"`
	DatabaseID         string                       `json:"database_id"`
	DatabaseName       string                       `json:"database_name"`
	CanonicalKey       string                       `json:"canonical_key"`
	HumanNote          string                       `json:"human_note"`
	HasAIDraft         bool                         `json:"has_ai_draft"`
	Marker             string                       `json:"marker"`
	DBStatus           string                       `json:"db_status,omitempty"`
	DatabaseState      string                       `json:"database_state,omitempty"`
	SizeMB             float64                      `json:"size_mb,omitempty"`
	SizeMeasured       bool                         `json:"size_measured"`
	Storage            *storage.DatabaseStorageInfo `json:"storage,omitempty"`
	ObjectCount        int                          `json:"object_count"`
	RoutineCount       int                          `json:"routine_count"`
	DocumentedObjects  int                          `json:"documented_objects"`
	DocumentedColumns  int                          `json:"documented_columns"`
	DocumentedRoutines int                          `json:"documented_routines"`
	SavedQueryCount    int                          `json:"saved_query_count"`
	OutgoingDepCount   int                          `json:"outgoing_dep_count"`
	IncomingDepCount   int                          `json:"incoming_dep_count"`
	UpdatedAt          string                           `json:"updated_at"`
	Activity           *storage.DatabaseActivitySummary `json:"activity,omitempty"`
}

// DocumentedColumnItem describes an annotated, marked, or dependency-linked column shown inline under its table.
type DocumentedColumnItem struct {
	ColumnID          string                     `json:"column_id"`
	CanonicalKey      string                     `json:"canonical_key"`
	ColumnName        string                     `json:"column_name"`
	DataType          string                     `json:"data_type"`
	IsPK              bool                       `json:"is_pk"`
	IsNullable        bool                       `json:"is_nullable"`
	DefaultExpr       string                     `json:"default_expr"`
	CheckOrEnumValues string                     `json:"check_or_enum_values"`
	HumanNote         string                     `json:"human_note"`
	AIDrafts          []storage.AnnotationRecord `json:"ai_drafts"`
	HasAIDraft        bool                       `json:"has_ai_draft"`
	NativeDescription string                     `json:"native_description"`
	Marker            string                     `json:"marker"`
	UpdatedAt         string                     `json:"updated_at"`
	OutgoingDeps      []DependencySummary        `json:"outgoing_deps"`
	IncomingDeps      []DependencySummary        `json:"incoming_deps"`
}

// DocumentedObjectItem describes a table or view included in the consolidated database overview.
// Objects included solely because they have annotated columns carry SelfDocumented == false.
type DocumentedObjectItem struct {
	ObjectID          string                     `json:"object_id"`
	CanonicalKey      string                     `json:"canonical_key"`
	SchemaName        string                     `json:"schema_name"`
	ObjectName        string                     `json:"object_name"`
	ObjectType        string                     `json:"object_type"`
	Title             string                     `json:"title"`
	SelfDocumented    bool                       `json:"self_documented"`
	HumanNote         string                     `json:"human_note"`
	AIDrafts          []storage.AnnotationRecord `json:"ai_drafts"`
	HasAIDraft        bool                       `json:"has_ai_draft"`
	NativeDescription string                     `json:"native_description"`
	Marker            string                     `json:"marker"`
	UpdatedAt         string                     `json:"updated_at"`
	OutgoingDeps      []DependencySummary        `json:"outgoing_deps"`
	IncomingDeps      []DependencySummary        `json:"incoming_deps"`
	AnnotatedColumns  []DocumentedColumnItem     `json:"annotated_columns"`
}

// DocumentedRoutineItem describes a stored procedure, function, or trigger with registered knowledge.
type DocumentedRoutineItem struct {
	RoutineID         string                     `json:"routine_id"`
	CanonicalKey      string                     `json:"canonical_key"`
	SchemaName        string                     `json:"schema_name"`
	RoutineName       string                     `json:"routine_name"`
	Title             string                     `json:"title"`
	RoutineType       string                     `json:"routine_type"`
	Signature         string                     `json:"signature"`
	IsEncrypted       bool                       `json:"is_encrypted"`
	HumanNote         string                     `json:"human_note"`
	AIDrafts          []storage.AnnotationRecord `json:"ai_drafts"`
	HasAIDraft        bool                       `json:"has_ai_draft"`
	NativeDescription string                     `json:"native_description"`
	Marker            string                     `json:"marker"`
	UpdatedAt         string                     `json:"updated_at"`
	OutgoingDeps      []DependencySummary        `json:"outgoing_deps"`
	IncomingDeps      []DependencySummary        `json:"incoming_deps"`
}

// DatabaseDetail holds the consolidated knowledge sheet for the active database.
type DatabaseDetail struct {
	ServerID                 string                     `json:"server_id"`
	ServerName               string                     `json:"server_name"`
	ServerEngine             string                     `json:"server_engine"`
	DatabaseID               string                     `json:"database_id"`
	DatabaseName             string                     `json:"database_name"`
	CanonicalKey             string                     `json:"canonical_key"`
	HumanNote                string                     `json:"human_note"`
	AIDrafts                 []storage.AnnotationRecord `json:"ai_drafts"`
	Marker                   string                     `json:"marker"`
	DBStatus                 string                       `json:"db_status,omitempty"`
	DatabaseState            string                       `json:"database_state,omitempty"`
	SizeMB                   float64                      `json:"size_mb,omitempty"`
	SizeMeasured             bool                         `json:"size_measured"`
	Storage                  *storage.DatabaseStorageInfo `json:"storage,omitempty"`
	TopObjectsBySize         []ObjectSizeItem             `json:"top_objects_by_size,omitempty"`
	TotalObjects             int                          `json:"total_objects"`
	TotalRoutines            int                        `json:"total_routines"`
	DocumentedObjectCount    int                        `json:"documented_object_count"`
	DocumentedColumnCount    int                        `json:"documented_column_count"`
	DocumentedRoutineCount   int                        `json:"documented_routine_count"`
	UndocumentedObjectCount  int                        `json:"undocumented_object_count"`
	UndocumentedRoutineCount int                        `json:"undocumented_routine_count"`
	DocumentedObjects        []DocumentedObjectItem     `json:"documented_objects"`
	DocumentedRoutines       []DocumentedRoutineItem    `json:"documented_routines"`
	DatabaseDependencies     []DependencySummary        `json:"database_dependencies"`
	IncomingDependencies     []DependencySummary        `json:"incoming_dependencies"`
	SavedQueries             []storage.SavedQueryRecord       `json:"saved_queries"`
	Activity                 *storage.DatabaseActivitySummary `json:"activity,omitempty"`
}

// Overview bundles all workspace database summaries and the consolidated sheet for the active database.
type Overview struct {
	Databases      []DatabaseSummary `json:"databases"`
	ActiveDatabase *DatabaseDetail   `json:"active_database"`
}
