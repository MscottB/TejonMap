package storage

// EngineKind identifies a supported or planned database engine.
type EngineKind string

const (
	EngineMSSQL    EngineKind = "mssql"
	EnginePostgres EngineKind = "postgres"
	EngineMySQL    EngineKind = "mysql"
	EngineMariaDB  EngineKind = "mariadb"
	EngineOracle   EngineKind = "oracle"
)

// AuthMode identifies how TejonMap authenticates to a database server.
type AuthMode string

const (
	AuthSQL         AuthMode = "sql"
	AuthWindowsSSPI AuthMode = "windows_sspi"
	AuthWindowsNTLM AuthMode = "windows_ntlm"
	AuthPGPassword  AuthMode = "pg_password"
)

// TLSMode configures transport encryption when connecting to a database server.
type TLSMode string

const (
	TLSDisable     TLSMode = "disable"
	TLSTrue        TLSMode = "true"
	TLSStrict      TLSMode = "strict"
	TLSLegacyTLS10 TLSMode = "legacy_tls10"
)

// AuditStatus represents the pre-flight read-only permission audit state.
type AuditStatus string

const (
	AuditNone  AuditStatus = ""
	AuditGreen AuditStatus = "green"
	AuditAmber AuditStatus = "amber"
	AuditRed   AuditStatus = "red"
)

// ServerRecord stores connection metadata and last audit state for a server.
// Host, Username, LastAuditJSON, ROOverrideReason, ROOverrideTicket, and ROOverrideActor are encrypted at rest in SQLite.
type ServerRecord struct {
	ID                   string      `json:"id"`
	Name                 string      `json:"name"`
	Engine               EngineKind  `json:"engine"`
	EngineVersion        string      `json:"engine_version"`
	EngineMajorVersion   int         `json:"engine_major_version"`
	EngineEdition        string      `json:"engine_edition"`
	Host                 string      `json:"host"`
	Port                 int         `json:"port"`
	InstanceName         string      `json:"instance_name"`
	DefaultDB            string      `json:"default_db"`
	AuthMode             AuthMode    `json:"auth_mode"`
	Username             string      `json:"username"`
	TLSMode              TLSMode     `json:"tls_mode"`
	TrustServerCert      bool        `json:"trust_server_cert"`
	SavePassword         bool        `json:"save_password"`
	ROOverrideAllowed    bool        `json:"ro_override_allowed"`
	ROOverrideMode       string      `json:"ro_override_mode"`
	ROOverrideExpiresAt  string      `json:"ro_override_expires_at"`
	ROOverrideReason     string      `json:"ro_override_reason"`
	ROOverrideTicket     string      `json:"ro_override_ticket"`
	ROOverrideActor      string      `json:"ro_override_actor"`
	ROOverrideAcceptedAt string      `json:"ro_override_accepted_at"`
	ROOverrideAuditCodes string      `json:"ro_override_audit_codes"`
	LastAuditStatus      AuditStatus `json:"last_audit_status"`
	LastAuditJSON        string      `json:"last_audit_json"`
	LastScannedAt        string      `json:"last_scanned_at"`
}

// ScanRun tracks the lifecycle, stats, and warnings of a server scan.
type ScanRun struct {
	ID           string `json:"id"`
	ServerID     string `json:"server_id"`
	StartedAt    string `json:"started_at"`
	FinishedAt   string `json:"finished_at"`
	Status       string `json:"status"`
	StatsJSON    string `json:"stats_json"`
	WarningsJSON string `json:"warnings_json"`
	ErrorMessage string `json:"error_message"`
}

// DatabaseStateNotVisibleInLastScan marks a previously cataloged database that was not
// returned by the most recent server scan. Its catalog is preserved until explicitly removed.
const DatabaseStateNotVisibleInLastScan = "NOT_VISIBLE_IN_LAST_SCAN"

// DatabaseRecord represents a cataloged database inside a server.
type DatabaseRecord struct {
	ID           string  `json:"id"`
	ServerID     string  `json:"server_id"`
	Name         string  `json:"name"`
	State        string  `json:"state"`
	Accessible   bool    `json:"accessible"`
	Owner        string  `json:"owner"`
	Collation    string  `json:"collation"`
	SizeMB       float64 `json:"size_mb"`
	MetadataJSON string  `json:"metadata_json"`
	LastSeenAt   string  `json:"last_seen_at"`
}

// DBObjectRecord represents a table, view, materialized view, foreign table, partitioned table, or synonym.
type DBObjectRecord struct {
	ID             string `json:"id"`
	DatabaseID     string `json:"database_id"`
	SchemaName     string `json:"schema_name"`
	Name           string `json:"name"`
	ObjectType     string `json:"object_type"`
	ParentObjectID string `json:"parent_object_id"`
	RowEstimate    int64  `json:"row_estimate"`
	Description    string `json:"description"`
	IsEncrypted    bool   `json:"is_encrypted"`
	MetadataJSON   string `json:"metadata_json"`
	ContentHash    string `json:"content_hash"`
	LastSeenAt     string `json:"last_seen_at"`
}

// ColumnRecord represents a column belonging to a DBObjectRecord.
type ColumnRecord struct {
	ID                string `json:"id"`
	ObjectID          string `json:"object_id"`
	OrdinalPos        int    `json:"ordinal_pos"`
	Name              string `json:"name"`
	DataType          string `json:"data_type"`
	IsNullable        bool   `json:"is_nullable"`
	IsPK              bool   `json:"is_pk"`
	DefaultExpr       string `json:"default_expr"`
	Description       string `json:"description"`
	CheckOrEnumValues string `json:"check_or_enum_values"`
}

// ForeignKeyRecord represents a foreign-key relationship inside a database.
type ForeignKeyRecord struct {
	ID             string `json:"id"`
	DatabaseID     string `json:"database_id"`
	ConstraintName string `json:"constraint_name"`
	SrcObjectID    string `json:"src_object_id"`
	SrcColumn      string `json:"src_column"`
	DstObjectID    string `json:"dst_object_id"`
	DstColumn      string `json:"dst_column"`
}

// RoutineRecord represents a stored procedure, function, or trigger.
// Definition is encrypted at rest in SQLite.
type RoutineRecord struct {
	ID          string `json:"id"`
	DatabaseID  string `json:"database_id"`
	SchemaName  string `json:"schema_name"`
	Name        string `json:"name"`
	RoutineType string `json:"routine_type"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
	Definition  string `json:"definition"`
	IsEncrypted bool   `json:"is_encrypted"`
	ContentHash string `json:"content_hash"`
	LastSeenAt  string `json:"last_seen_at"`
}

// PrincipalRecord represents a server login, database user, or role.
type PrincipalRecord struct {
	ID                    string `json:"id"`
	ServerID              string `json:"server_id"`
	DatabaseID            string `json:"database_id"`
	Name                  string `json:"name"`
	PrincipalType         string `json:"principal_type"`
	IsSuperuserOrSysadmin bool   `json:"is_superuser_or_sysadmin"`
	IsDisabled            bool   `json:"is_disabled"`
	MetadataJSON          string `json:"metadata_json"`
}

// MembershipRecord links a member principal to a role principal.
type MembershipRecord struct {
	ID                string `json:"id"`
	ServerID          string `json:"server_id"`
	DatabaseID        string `json:"database_id"`
	MemberPrincipalID string `json:"member_principal_id"`
	RolePrincipalID   string `json:"role_principal_id"`
	MetadataJSON      string `json:"metadata_json,omitempty"`
}

// PermissionRecord captures an effective or explicit permission grant/deny.
type PermissionRecord struct {
	ID             string `json:"id"`
	ServerID       string `json:"server_id"`
	DatabaseID     string `json:"database_id"`
	PrincipalID    string `json:"principal_id"`
	ScopeType      string `json:"scope_type"`
	ObjectName     string `json:"object_name"`
	PermissionName string `json:"permission_name"`
	State          string `json:"state"`
}

// ExternalLinkRecord represents a linked server, FDW, dblink, synonym, or job step reference.
// TargetRaw, TargetHost, and MetadataJSON are encrypted at rest in SQLite.
type ExternalLinkRecord struct {
	ID                 string `json:"id"`
	SourceServerID     string `json:"source_server_id"`
	SourceDatabaseID   string `json:"source_database_id"`
	LinkType           string `json:"link_type"`
	Name               string `json:"name"`
	Provider           string `json:"provider"`
	TargetRaw          string `json:"target_raw"`
	TargetHost         string `json:"target_host"`
	TargetDB           string `json:"target_db"`
	ResolvedServerID   string `json:"resolved_server_id"`
	ResolvedDatabaseID string `json:"resolved_database_id"`
	MetadataJSON       string `json:"metadata_json"`
}

// CodeReferenceRecord represents an external reference parsed from SQL code.
// TargetServerRaw, TargetDBRaw, TargetSchemaRaw, and TargetObjectRaw are encrypted at rest in SQLite.
type CodeReferenceRecord struct {
	ID                        string `json:"id"`
	SourceDatabaseID          string `json:"source_database_id"`
	SourceRoutineOrObjectName string `json:"source_routine_or_object_name"`
	SourceType                string `json:"source_type"`
	TargetServerRaw           string `json:"target_server_raw"`
	TargetDBRaw               string `json:"target_db_raw"`
	TargetSchemaRaw           string `json:"target_schema_raw"`
	TargetObjectRaw           string `json:"target_object_raw"`
	RefKind                   string `json:"ref_kind"`
	ResolvedServerID          string `json:"resolved_server_id"`
	ResolvedDatabaseID        string `json:"resolved_database_id"`
}

// SessionSnapshotRecord stores a point-in-time client session snapshot.
// LoginName, ClientHost, and ClientIP are encrypted at rest in SQLite.
type SessionSnapshotRecord struct {
	ID           string `json:"id"`
	ScanRunID    string `json:"scan_run_id"`
	ServerID     string `json:"server_id"`
	CapturedAt   string `json:"captured_at"`
	DatabaseName string `json:"database_name"`
	LoginName    string `json:"login_name"`
	ClientHost   string `json:"client_host"`
	ClientIP     string `json:"client_ip"`
	AppName      string `json:"app_name"`
	SessionCount int    `json:"session_count"`
}

// ManualLinkRecord binds an unmapped external link or server edge manually.
type ManualLinkRecord struct {
	ID               string `json:"id"`
	ExternalLinkID   string `json:"external_link_id"`
	SourceServerID   string `json:"source_server_id"`
	TargetServerID   string `json:"target_server_id"`
	TargetDatabaseID string `json:"target_database_id"`
	Label            string `json:"label"`
	Notes            string `json:"notes"`
}

// ContextPresetRecord saves a reusable AI context selection and export configuration.
type ContextPresetRecord struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	SelectionJSON string `json:"selection_json"`
	Format        string `json:"format"`
	RedactHosts   bool   `json:"redact_hosts"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// ReportPresetRecord stores a reusable custom report configuration (scope, sections, columns, branding).
type ReportPresetRecord struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ConfigJSON  string `json:"config_json"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// AnnotationRecord stores persistent business context notes for a catalog entity.
// Notes is encrypted at rest in SQLite.
type AnnotationRecord struct {
	ID         string `json:"id"`
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
	Source     string `json:"source"`
	Revision   int    `json:"revision"`
	UpdatedAt  string `json:"updated_at"`
}

// BundleImportRecord records a previously imported team knowledge bundle hash.
type BundleImportRecord struct {
	ID            string `json:"id"`
	BundleID      string `json:"bundle_id"`
	ContentSHA256 string `json:"content_sha256"`
	ExportedAt    string `json:"exported_at"`
	ExportedBy    string `json:"exported_by"`
	ImportedAt    string `json:"imported_at"`
	SummaryJSON   string `json:"summary_json"`
}

// ServerMetaSnapshot holds server-level metadata replaced atomically after a scan.
// ActivityStatRecord says how often a routine or scheduled job ran, as reported by the server.
// RunCount/FailCount cover the last WindowSeconds only (plan cache age or retained job history).
type ActivityStatRecord struct {
	ID            string `json:"id"`
	ServerID      string `json:"server_id"`
	Kind          string `json:"kind"` // "routine" | "job"
	DatabaseName  string `json:"database_name"`
	SchemaName    string `json:"schema_name"`
	Name          string `json:"name"`
	Enabled       bool   `json:"enabled"`
	RunCount      int64  `json:"run_count"`
	FailCount     int64  `json:"fail_count"`
	WindowSeconds int64  `json:"window_seconds"`
	LastRunAt     string `json:"last_run_at"`
	LastStatus    string `json:"last_status"`
	LastFailedAt  string `json:"last_failed_at"`
	LastError     string `json:"last_error"`
	CapturedAt    string `json:"captured_at"`
}

// ActivityCapture is when a kind of activity was last read ("" = never) and the codes explaining
// why not, or what is missing from it.
type ActivityCapture struct {
	CapturedAt string
	Notes      []string
}

// ObjectUsageStatRecord stores read-only last-use (DML) and structural change (DDL) metadata
// captured from system catalogs/DMVs for a database or table (0 user rows read).
type ObjectUsageStatRecord struct {
	ID            string `json:"id"`
	ServerID      string `json:"server_id"`
	Scope         string `json:"scope"` // "database" | "table"
	DatabaseName  string `json:"database_name"`
	SchemaName    string `json:"schema_name"`
	ObjectName    string `json:"object_name"`
	LastReadAt    string `json:"last_read_at"`
	LastWriteAt   string `json:"last_write_at"`
	DDLModifiedAt string `json:"ddl_modified_at"`
	CreatedAt     string `json:"created_at"`
	ReadOps       int64  `json:"read_ops"`
	WriteOps      int64  `json:"write_ops"`
	StatsSince             string `json:"stats_since"`
	CapturedAt             string `json:"captured_at"`
	LastObservedActivityAt string `json:"last_observed_activity_at"`
	FirstObservedAt        string `json:"first_observed_at"`
	PreserveCounters       bool   `json:"-"` // partial DDL/meta-only upsert: never zero or overwrite existing DML counters
}

type ServerMetaSnapshot struct {
	Databases             []DatabaseRecord
	Principals            []PrincipalRecord
	Memberships           []MembershipRecord
	Permissions           []PermissionRecord
	ExternalLinks         []ExternalLinkRecord
	Sessions              []SessionSnapshotRecord
	Activity              []ActivityStatRecord
	ActivityKinds         []string // kinds captured by this scan; only those are replaced
	ActivityPerDB         []string // kinds captured per database (see ReplaceDatabaseActivity)
	ActivityNotes         map[string][]string
	UsageStats            []ObjectUsageStatRecord
	ScannedAt              string
	PrincipalsFailed       bool
	PrincipalsFallbackOnly bool
	MembershipsFailed      bool
	PermissionsFailed      bool
	LinksFailed            bool
	JobStepsFailed         bool
	SessionsFailed         bool
	PreserveSecurity       bool
	PruneMissingDatabases  bool
}

// DatabaseSnapshot holds database-level metadata replaced atomically after a scan.
type DatabaseSnapshot struct {
	ServerID          string
	Objects           []DBObjectRecord
	Columns           []ColumnRecord
	ForeignKeys       []ForeignKeyRecord
	Routines          []RoutineRecord
	Principals        []PrincipalRecord
	Memberships       []MembershipRecord
	Permissions       []PermissionRecord
	ExternalLinks     []ExternalLinkRecord
	CodeReferences        []CodeReferenceRecord
	PreserveObjects       bool
	PreserveObjectStorage bool
	ConstraintsFailed     bool
	RoutinesFailed       bool
	SecurityFailed       bool
	SecurityFallbackOnly bool
	LinksFailed          bool
	PreserveSecurity     bool
	DatabaseMetadataJSON string
	DatabaseSizeMB       float64
}

// SearchDBObjectRow represents a database object search match with server and database context.
type SearchDBObjectRow struct {
	DBObjectRecord
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseName string `json:"database_name"`
}

// SearchColumnRow represents a column search match with parent object, server, and database context.
type SearchColumnRow struct {
	ColumnRecord
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	SchemaName   string `json:"schema_name"`
	ObjectName   string `json:"object_name"`
	ObjectType   string `json:"object_type,omitempty"`
}

// SavedQueryRecord stores a reusable read-only SQL query scoped to a registered server/database.
// SQLText is encrypted at rest in SQLite.
type SavedQueryRecord struct {
	ID                 string   `json:"id"`
	ServerID           string   `json:"server_id"`
	DatabaseID         string   `json:"database_id"`
	DatabaseName       string   `json:"database_name"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	SQLText            string   `json:"sql_text"`
	GroupName          string   `json:"group_name"`
	Tags               []string `json:"tags"`
	IsFavorite         bool     `json:"is_favorite"`
	RelatedRoutineID   string   `json:"related_routine_id"`
	RecommendedAccount string   `json:"recommended_account"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
}

// CatalogBookmarkRecord stores user favorites, grouping, tags, recommended account, and notes
// for cataloged SPs, functions, tables, or views. Notes is encrypted at rest in SQLite.
type CatalogBookmarkRecord struct {
	ID                 string   `json:"id"`
	TargetKind         string   `json:"target_kind"`
	TargetID           string   `json:"target_id"`
	ServerID           string   `json:"server_id"`
	DatabaseID         string   `json:"database_id"`
	Label              string   `json:"label"`
	GroupName          string   `json:"group_name"`
	Tags               []string `json:"tags"`
	IsFavorite         bool     `json:"is_favorite"`
	RecommendedAccount string   `json:"recommended_account"`
	Notes              string   `json:"notes"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
	// Transient read-time storage metrics populated by Service; not stored in SQLite or exported in .tejonmap bundles.
	SizeMB         float64 `json:"size_mb,omitempty"`
	StorageDataMB  float64 `json:"storage_data_mb,omitempty"`
	StorageIndexMB float64 `json:"storage_index_mb,omitempty"`
	StorageLogMB   float64 `json:"storage_log_mb,omitempty"`
	StorageLobMB   float64 `json:"storage_lob_mb,omitempty"`
	StorageFreeMB  float64 `json:"storage_free_mb,omitempty"`
}
