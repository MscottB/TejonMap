package logbook

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"tejonmap/internal/storage"
)

type depLinkInfo struct {
	Record      storage.CatalogDependencyRecord
	SourceKind  string
	SourceKey   string
	SourceLabel string
	TargetKind  string
	TargetKey   string
	TargetLabel string
	Notes       string
	UpdatedAt   string
	IsExternal  bool
}

type docRecord struct {
	DocKey            string
	Kind              string
	EntityID          string
	CanonicalKey      string
	Title             string
	Breadcrumb        string
	ServerID          string
	ServerName        string
	ServerEngine      string
	DatabaseID        string
	DatabaseName      string
	ObjectID          string
	ObjectType        string
	SchemaName        string
	ObjectName        string
	ColumnName        string
	RoutineID         string
	RoutineType       string
	RoutineSignature  string
	SavedQueryID      string
	DataType          string
	IsPK              bool
	IsNullable        bool
	DefaultExpr       string
	CheckOrEnumValues string
	IsEncrypted       bool
	HumanNote         string
	AIDrafts          []storage.AnnotationRecord
	AIDraftText       string
	NativeDescription string
	Marker            string
	DBStatus          string
	DatabaseState     string
	MarkerTags        []string
	BookmarkGroup     string
	BookmarkNotes     string
	BookmarkAccount   string
	MarkerText        string
	OutgoingDeps      []depLinkInfo
	IncomingDeps      []depLinkInfo
	DepText           string
	NameText          string
	ColumnMetaText    string
	Definition        string
	UpdatedAt         string
	HasHumanNote      bool
	HasAIDraft        bool
	HasDeclaredDep    bool
}

func (d *docRecord) isDocumented() bool {
	return isDocumentedDoc(d)
}

func isDocumentedDoc(d *docRecord) bool {
	if d == nil {
		return false
	}
	return d.HasHumanNote || d.HasAIDraft || d.HasDeclaredDep || d.Marker != "" || d.DBStatus != "" || d.Kind == "saved_query"
}

func extractMarker(tags []string) string {
	for _, raw := range tags {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(clean, "marker:") {
			continue
		}
		tier := strings.TrimPrefix(clean, "marker:")
		switch tier {
		case "critical", "important", "review", "deprecated":
			return tier
		}
	}
	return ""
}

func extractDBStatus(tags []string) string {
	for _, raw := range tags {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if !strings.HasPrefix(clean, "db_status:") {
			continue
		}
		status := strings.TrimPrefix(clean, "db_status:")
		switch status {
		case "active", "testing", "backup", "unused", "deprecated", "decommissioned":
			return status
		}
	}
	return ""
}

func stripMarkerTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if strings.HasPrefix(lower, "marker:") || strings.HasPrefix(lower, "db_status:") {
			continue
		}
		// "app:<label>" is the free-text application label: index the label, not the prefix.
		if strings.HasPrefix(lower, "app:") {
			clean = strings.TrimSpace(clean[len("app:"):])
			if clean == "" {
				continue
			}
		}
		out = append(out, clean)
	}
	return out
}

func dbStatusBilingualTerms(status string) string {
	switch status {
	case "active":
		return "active activa produccion operativa"
	case "testing":
		return "testing pruebas qa desa desarrollo"
	case "backup":
		return "backup respaldo copia"
	case "unused":
		return "unused sin uso inactiva no se usa"
	case "deprecated":
		return "deprecated obsoleta retiro"
	case "decommissioned":
		return "decommissioned dada de baja no sirve baja retirada"
	default:
		return ""
	}
}

func markerBilingualTerms(marker string) string {
	switch marker {
	case "critical":
		return "critical crítico"
	case "important":
		return "important importante"
	case "review":
		return "review revisar"
	case "deprecated":
		return "deprecated obsoleto"
	default:
		return ""
	}
}

// Index holds an ephemeral in-memory FTS5 search index and decrypted metadata for one workspace.
type Index struct {
	mu             sync.RWMutex
	memDB          *sql.DB
	closed         bool
	servers        []storage.ServerRecord
	srvByID        map[string]storage.ServerRecord
	databases      []storage.DatabaseRecord
	dbByID         map[string]storage.DatabaseRecord
	objects        []storage.DBObjectRecord
	columnsByObjID map[string][]storage.ColumnRecord
	routinesByDBID map[string][]storage.RoutineRecord
	savedQueries   []storage.SavedQueryRecord
	dbActivityByID map[string]storage.DatabaseActivitySummary
	docs           []*docRecord
	byDocKey       map[string]*docRecord
}

// NewIndex builds an ephemeral :memory: SQLite FTS5 index from decrypted workspace records.
func NewIndex(ctx context.Context, ds Dataset) (*Index, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	idx := &Index{
		servers:        append([]storage.ServerRecord(nil), ds.Servers...),
		srvByID:        make(map[string]storage.ServerRecord, len(ds.Servers)),
		databases:      append([]storage.DatabaseRecord(nil), ds.Databases...),
		dbByID:         make(map[string]storage.DatabaseRecord, len(ds.Databases)),
		objects:        make([]storage.DBObjectRecord, 0, len(ds.Objects)),
		columnsByObjID: make(map[string][]storage.ColumnRecord),
		routinesByDBID: make(map[string][]storage.RoutineRecord),
		savedQueries:   append([]storage.SavedQueryRecord(nil), ds.SavedQueries...),
		dbActivityByID: make(map[string]storage.DatabaseActivitySummary, len(ds.DatabaseActivityByID)),
		docs:           make([]*docRecord, 0),
		byDocKey:       make(map[string]*docRecord),
	}
	for k, v := range ds.DatabaseActivityByID {
		idx.dbActivityByID[k] = v
	}

	b := newIndexBuilder(idx, ds)
	b.buildServerDocs()
	b.buildDatabaseDocs()
	b.buildObjectAndColumnDocs()
	b.buildRoutineDocs(ds.Routines)
	b.buildSavedQueryDocs()
	b.attachDependencies(ds.Dependencies)
	b.attachApplications(ds.Applications, ds.ApplicationAssets)

	memDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, fmt.Errorf("open logbook fts5 memory db: %w", err)
	}
	memDB.SetMaxOpenConns(1)

	if err := populateFTS5(ctx, memDB, idx.docs); err != nil {
		_ = memDB.Close()
		return nil, err
	}
	idx.memDB = memDB
	return idx, nil
}

func populateFTS5(ctx context.Context, memDB *sql.DB, docs []*docRecord) error {
	if _, err := memDB.ExecContext(ctx, `
		CREATE VIRTUAL TABLE logbook_docs USING fts5(
			doc_key UNINDEXED,
			name_col,
			human_note_col,
			ai_draft_col,
			native_desc_col,
			dep_col,
			marker_tags_col,
			column_meta_col,
			definition_col,
			tokenize = 'unicode61 remove_diacritics 2'
		)
	`); err != nil {
		return fmt.Errorf("create logbook_docs fts5 table: %w", err)
	}

	if len(docs) == 0 {
		return nil
	}

	tx, err := memDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin fts5 tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO logbook_docs (
			doc_key, name_col, human_note_col, ai_draft_col, native_desc_col,
			dep_col, marker_tags_col, column_meta_col, definition_col
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare fts5 insert: %w", err)
	}
	defer stmt.Close()

	for _, d := range docs {
		if _, err := stmt.ExecContext(ctx,
			d.DocKey,
			d.NameText,
			d.HumanNote,
			d.AIDraftText,
			d.NativeDescription,
			d.DepText,
			d.MarkerText,
			d.ColumnMetaText,
			d.Definition,
		); err != nil {
			return fmt.Errorf("insert fts5 doc %s: %w", d.DocKey, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit fts5 tx: %w", err)
	}
	return nil
}

// Close closes the in-memory FTS5 database and clears decrypted slices so RAM is released immediately.
func (idx *Index) Close() error {
	if idx == nil {
		return nil
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.closed {
		return nil
	}
	idx.closed = true
	var closeErr error
	if idx.memDB != nil {
		closeErr = idx.memDB.Close()
		idx.memDB = nil
	}
	idx.servers = nil
	idx.srvByID = nil
	idx.databases = nil
	idx.dbByID = nil
	idx.objects = nil
	idx.columnsByObjID = nil
	idx.routinesByDBID = nil
	idx.savedQueries = nil
	idx.dbActivityByID = nil
	idx.docs = nil
	idx.byDocKey = nil
	return closeErr
}
