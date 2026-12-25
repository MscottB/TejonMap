package app

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"tejonmap/internal/ai"
	"tejonmap/internal/analyzer"
	"tejonmap/internal/bundle"
	"tejonmap/internal/policy"
	"tejonmap/internal/storage"
)

// EventEmitter emits named events with optional payloads to the UI layer.
type EventEmitter func(ctx context.Context, eventName string, optionalData ...any)

// SaveFileDialogFunc prompts the user for a destination file path.
type SaveFileDialogFunc func(ctx context.Context, opts runtime.SaveDialogOptions) (string, error)

// OpenFileDialogFunc prompts the user to select an existing file path.
type OpenFileDialogFunc func(ctx context.Context, opts runtime.OpenDialogOptions) (string, error)

// AIInferFunc invokes an AI provider to produce annotation drafts from a context payload.
type AIInferFunc func(ctx context.Context, cfg ai.ProviderConfig, apiKey string, contextPayload string) ([]ai.AnnotationDraft, error)

// AIAskFunc invokes an AI provider for stateless Q&A over a catalog context payload.
type AIAskFunc func(ctx context.Context, cfg ai.ProviderConfig, apiKey string, systemPrompt string, userContent string) (string, error)

// AITestFunc checks live connectivity for a candidate AI provider config.
type AITestFunc func(ctx context.Context, cfg ai.ProviderConfig, apiKey string) ai.ConnectionTestResult

// AIListModelsFunc retrieves available model identifiers from a candidate AI provider.
type AIListModelsFunc func(ctx context.Context, cfg ai.ProviderConfig, apiKey string) ([]string, error)

// AppStatus summarizes onboarding disclaimer acceptance, vault lock state, build info, locale, and active workspace.
type AppStatus struct {
	DisclaimerAccepted   bool                    `json:"disclaimer_accepted"`
	DisclaimerAcceptedAt string                  `json:"disclaimer_accepted_at"`
	EULAVersion          string                  `json:"eula_version"`
	PassphraseEnabled    bool                    `json:"passphrase_enabled"`
	VaultUnlocked        bool                    `json:"vault_unlocked"`
	AppVersion           string                  `json:"app_version"`
	GitCommit            string                  `json:"git_commit"`
	BuildDate            string                  `json:"build_date"`
	Locale               string                  `json:"locale"`
	ActiveWorkspaceID    string                  `json:"active_workspace_id"`
	ActiveWorkspaceName  string                  `json:"active_workspace_name"`
	EnterprisePolicy     policy.EnterprisePolicy `json:"enterprise_policy"`
}

// ServerView is the Wails-safe projection of a database server (never contains passwords).
type ServerView struct {
	ID                   string              `json:"id"`
	Name                 string              `json:"name"`
	Engine               storage.EngineKind  `json:"engine"`
	EngineVersion        string              `json:"engine_version"`
	EngineMajorVersion   int                 `json:"engine_major_version"`
	EngineEdition        string              `json:"engine_edition"`
	Host                 string              `json:"host"`
	Port                 int                 `json:"port"`
	InstanceName         string              `json:"instance_name"`
	DefaultDB            string              `json:"default_db"`
	AuthMode             storage.AuthMode    `json:"auth_mode"`
	Username             string              `json:"username"`
	TLSMode              storage.TLSMode     `json:"tls_mode"`
	TrustServerCert      bool                `json:"trust_server_cert"`
	SavePassword         bool                `json:"save_password"`
	HasSavedPassword     bool                `json:"has_saved_password"`
	ROOverrideAllowed    bool                `json:"ro_override_allowed"`
	ROOverrideMode       string              `json:"ro_override_mode"`
	ROOverrideExpiresAt  string              `json:"ro_override_expires_at"`
	ROOverrideReason     string              `json:"ro_override_reason"`
	ROOverrideTicket     string              `json:"ro_override_ticket"`
	ROOverrideActor      string              `json:"ro_override_actor"`
	ROOverrideAcceptedAt string              `json:"ro_override_accepted_at"`
	ROOverrideAuditCodes []string            `json:"ro_override_audit_codes"`
	ROOverrideExpired    bool                `json:"ro_override_expired"`
	LastAuditStatus      storage.AuditStatus `json:"last_audit_status"`
	LastAuditJSON        string              `json:"last_audit_json"`
	LastScannedAt        string              `json:"last_scanned_at"`
	DatabaseCount        int                 `json:"database_count"`
	TotalSizeMB          float64             `json:"total_size_mb,omitempty"`
	UnmeasuredDBCount    int                 `json:"unmeasured_db_count,omitempty"`
	LastScanFailedDBs    []string            `json:"last_scan_failed_dbs,omitempty"`
	Scanning             bool                `json:"scanning"`
}

// GrantAmberOverrideRequest records an explicit, time-bounded responsibility gate approval for an AMBER server.
type GrantAmberOverrideRequest struct {
	ServerID               string `json:"server_id"`
	ConfirmServerName      string `json:"confirm_server_name"`
	DurationMode           string `json:"duration_mode"`
	Reason                 string `json:"reason"`
	TicketID               string `json:"ticket_id"`
	ResponsibilityAccepted bool   `json:"responsibility_accepted"`
}

// SaveServerRequest creates or updates a database server configuration.
type SaveServerRequest struct {
	ID                string             `json:"id"`
	Name              string             `json:"name"`
	Engine            storage.EngineKind `json:"engine"`
	Host              string             `json:"host"`
	Port              int                `json:"port"`
	InstanceName      string             `json:"instance_name"`
	DefaultDB         string             `json:"default_db"`
	AuthMode          storage.AuthMode   `json:"auth_mode"`
	Username          string             `json:"username"`
	Password          string             `json:"password"`
	TLSMode           storage.TLSMode    `json:"tls_mode"`
	TrustServerCert   bool               `json:"trust_server_cert"`
	SavePassword      bool               `json:"save_password"`
	ROOverrideAllowed bool               `json:"ro_override_allowed"`
}

// BindManualLinkRequest creates or updates a manual topology binding.
type BindManualLinkRequest struct {
	ID               string `json:"id"`
	ExternalLinkID   string `json:"external_link_id"`
	SourceServerID   string `json:"source_server_id"`
	TargetServerID   string `json:"target_server_id"`
	TargetDatabaseID string `json:"target_database_id"`
	Label            string `json:"label"`
	Notes            string `json:"notes"`
}

// SearchObjectHit describes a matched table, view, or synonym in offline search.
type SearchObjectHit struct {
	storage.DBObjectRecord
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseName string `json:"database_name"`
}

// SearchColumnHit describes a matched column in offline search.
type SearchColumnHit struct {
	storage.ColumnRecord
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	SchemaName   string `json:"schema_name"`
	ObjectName   string `json:"object_name"`
}

// SearchRoutineHit describes a matched routine (including matches inside encrypted definitions).
type SearchRoutineHit struct {
	ID           string `json:"id"`
	DatabaseID   string `json:"database_id"`
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseName string `json:"database_name"`
	SchemaName   string `json:"schema_name"`
	Name         string `json:"name"`
	RoutineType  string `json:"routine_type"`
	Signature    string `json:"signature"`
	Description  string `json:"description"`
	MatchSnippet string `json:"match_snippet,omitempty"`
}

// SearchCatalogRequest configures offline catalog search options.
type SearchCatalogRequest struct {
	Query     string `json:"query"`
	MatchMode string `json:"match_mode"` // "contains" (default) | "exact"
}

// SearchResults groups offline catalog and decrypted text matches.
type SearchResults struct {
	Query                string                     `json:"query"`
	MatchMode            string                     `json:"match_mode,omitempty"`
	Objects              []SearchObjectHit          `json:"objects"`
	Columns              []SearchColumnHit          `json:"columns"`
	Routines             []SearchRoutineHit         `json:"routines"`
	Annotations          []storage.AnnotationRecord `json:"annotations"`
	SearchCap            int                        `json:"search_cap,omitempty"`
	ObjectsTruncated     bool                       `json:"objects_truncated,omitempty"`
	ColumnsTruncated     bool                       `json:"columns_truncated,omitempty"`
	RoutinesTruncated    bool                       `json:"routines_truncated,omitempty"`
	AnnotationsTruncated bool                       `json:"annotations_truncated,omitempty"`
}

// ColumnFKRef describes a declared outgoing or incoming foreign key touching a traced column.
type ColumnFKRef struct {
	ConstraintName     string   `json:"constraint_name"`
	Direction          string   `json:"direction"` // "outgoing" | "incoming"
	ObjectID           string   `json:"object_id"`
	SchemaName         string   `json:"schema_name"`
	ObjectName         string   `json:"object_name"`
	ObjectType         string   `json:"object_type"`
	ColumnName         string   `json:"column_name"`
	RowEstimate        int64    `json:"row_estimate"`
	DescriptiveColumns []string `json:"descriptive_columns,omitempty"`
}

// ColumnLookupCandidate describes an inferred catalog/origin table for an ID or code column.
type ColumnLookupCandidate struct {
	ServerID           string   `json:"server_id"`
	ServerName         string   `json:"server_name"`
	DatabaseID         string   `json:"database_id"`
	DatabaseName       string   `json:"database_name"`
	ObjectID           string   `json:"object_id"`
	SchemaName         string   `json:"schema_name"`
	ObjectName         string   `json:"object_name"`
	ObjectType         string   `json:"object_type"`
	MatchedColumn      string   `json:"matched_column"`
	MatchedColumnType  string   `json:"matched_column_type"`
	MatchedColumnIsPK  bool     `json:"matched_column_is_pk"`
	RowEstimate        int64    `json:"row_estimate"`
	SameDatabase       bool     `json:"same_database"`
	DescriptiveColumns []string `json:"descriptive_columns,omitempty"`
	Reason             string   `json:"reason"`     // "routine_join" | "same_column_pk" | "table_name_match"
	Confidence         string   `json:"confidence"` // "high" | "medium"
	ViaRoutine         string   `json:"via_routine,omitempty"`
}

// ColumnSharedHit describes another table or view containing a column with the same name.
type ColumnSharedHit struct {
	ServerID     string `json:"server_id"`
	ServerName   string `json:"server_name"`
	DatabaseID   string `json:"database_id"`
	DatabaseName string `json:"database_name"`
	ObjectID     string `json:"object_id"`
	SchemaName   string `json:"schema_name"`
	ObjectName   string `json:"object_name"`
	ObjectType   string `json:"object_type"`
	ColumnName   string `json:"column_name"`
	DataType     string `json:"data_type"`
	IsPK         bool   `json:"is_pk"`
	Description  string `json:"description"`
	SameDatabase bool   `json:"same_database"`
	SameServer   bool   `json:"same_server"`
}

// ColumnRoutineUsageHit extends analyzer.RoutineHit with whether the routine also references the source table.
type ColumnRoutineUsageHit struct {
	analyzer.RoutineHit
	DirectTableMatch bool `json:"direct_table_match"`
}

// ColumnUsageReport summarizes offline FK references, inferred lookup/origin tables,
// sibling tables sharing the column, and referencing routines for a single column.
type ColumnUsageReport struct {
	ServerID           string                     `json:"server_id"`
	ServerName         string                     `json:"server_name"`
	DatabaseID         string                     `json:"database_id"`
	DatabaseName       string                     `json:"database_name"`
	ObjectID           string                     `json:"object_id"`
	SchemaName         string                     `json:"schema_name"`
	ObjectName         string                     `json:"object_name"`
	Column             storage.ColumnRecord       `json:"column"`
	Annotations        []storage.AnnotationRecord `json:"annotations"`
	OutgoingFKs        []ColumnFKRef              `json:"outgoing_fks"`
	IncomingFKs        []ColumnFKRef              `json:"incoming_fks"`
	LookupCandidates   []ColumnLookupCandidate    `json:"lookup_candidates"`
	SharedColumns      []ColumnSharedHit          `json:"shared_columns"`
	TotalSharedColumns int                        `json:"total_shared_columns"`
	RoutineHits        []ColumnRoutineUsageHit    `json:"routine_hits"`
	TotalRoutineHits   int                        `json:"total_routine_hits"`
}

// ObjectDetail returns full schema, FK, usage, and annotation context for a single object.
type ObjectDetail struct {
	Object               storage.DBObjectRecord         `json:"object"`
	Database             storage.DatabaseRecord         `json:"database"`
	Server               ServerView                     `json:"server"`
	Columns              []storage.ColumnRecord         `json:"columns"`
	ForeignKeys          []storage.ForeignKeyRecord     `json:"foreign_keys"`
	Annotations          []storage.AnnotationRecord     `json:"annotations"`
	AnnotationKey        string                         `json:"annotation_key"`
	ColumnAnnotationKeys map[string]string              `json:"column_annotation_keys"`
	Usage                *storage.ObjectUsageStatRecord `json:"usage,omitempty"`
	UsageCaptured        bool                           `json:"usage_captured"`
	UsageStatsSince      string                         `json:"usage_stats_since,omitempty"`
}

// PrincipalAccessView answers "what can principal X access?" including inherited role permissions.
type PrincipalAccessView struct {
	Principal      storage.PrincipalRecord    `json:"principal"`
	InheritedRoles []storage.PrincipalRecord  `json:"inherited_roles"`
	Permissions    []storage.PermissionRecord `json:"permissions"`
}

// TargetAccessEntry links a principal and permission (direct or inherited) to a queried target.
type TargetAccessEntry struct {
	Principal  storage.PrincipalRecord  `json:"principal"`
	Permission storage.PermissionRecord `json:"permission"`
	ViaRole    string                   `json:"via_role,omitempty"`
	// Scope says how the access arises: object | schema | database | server | implicit_role | superuser.
	// For implicit_role and superuser the Permission is synthetic (no stored row backs it).
	Scope string `json:"scope"`
	// LinkedByName marks a SQL Server login listed because a database user of the same name holds the access.
	LinkedByName bool `json:"linked_by_name,omitempty"`
}

// TargetAccessView answers "who can access target Y?".
type TargetAccessView struct {
	ServerID   string `json:"server_id"`
	DBName     string `json:"db_name"`
	ObjectName string `json:"object_name"`
	// ObjectKind is "object" (table, view, synonym), "routine", or "" when only a database was asked.
	ObjectKind string              `json:"object_kind"`
	Entries    []TargetAccessEntry `json:"entries"`
}

// UpsertAnnotationRequest creates or updates a persistent business annotation.
type UpsertAnnotationRequest struct {
	TargetKind string `json:"target_kind"`
	TargetKey  string `json:"target_key"`
	Notes      string `json:"notes"`
	Source     string `json:"source"`
}

// AIConfigView exposes non-secret AI provider configuration to the frontend.
type AIConfigView struct {
	Enabled           bool     `json:"enabled"`
	ProviderID        string   `json:"provider_id"`
	BaseURL           string   `json:"base_url"`
	Model             string   `json:"model"`
	TimeoutSeconds    int      `json:"timeout_seconds,omitempty"`
	ResponseLanguage  string   `json:"response_language,omitempty"`
	HasAPIKey         bool     `json:"has_api_key"`
	SavedKeyProviders []string `json:"saved_key_providers,omitempty"`
}

// ExportBundleRequest configures team knowledge package export options.
type ExportBundleRequest struct {
	ExportedBy       string `json:"exported_by"`
	Passphrase       string `json:"passphrase"`
	AnonymizeHosts   bool   `json:"anonymize_hosts"`
	IncludeBaselines bool   `json:"include_baselines,omitempty"`
}

// PreviewBundleRequest configures .tejonmap package decryption and merge preview options.
type PreviewBundleRequest struct {
	Passphrase         string            `json:"passphrase"`
	ServerMapping      map[string]string `json:"server_mapping,omitempty"`
	AnnotationStrategy string            `json:"annotation_strategy,omitempty"`
}

// ImportTeamBundleRequest configures Option C hybrid import (merge or separate workspace).
type ImportTeamBundleRequest struct {
	Passphrase         string            `json:"passphrase"`
	ExpectedSHA256     string            `json:"expected_sha256"`
	ImportMode         string            `json:"import_mode"`
	WorkspaceName      string            `json:"workspace_name,omitempty"`
	Policy             string            `json:"policy,omitempty"`
	AnnotationStrategy string            `json:"annotation_strategy,omitempty"`
	ServerMapping      map[string]string `json:"server_mapping,omitempty"`
}

// WorkspaceInfo describes either the default local workspace or an isolated imported .tejonmap workspace.
type WorkspaceInfo struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	IsDefault        bool   `json:"is_default"`
	IsActive         bool   `json:"is_active"`
	SourceAuthor     string `json:"source_author,omitempty"`
	SourceExportedAt string `json:"source_exported_at,omitempty"`
	ImportedAt       string `json:"imported_at,omitempty"`
	SourceFileName   string `json:"source_file_name,omitempty"`
	ContentSHA256    string `json:"content_sha256,omitempty"`
	ServerCount      int    `json:"server_count"`
	AnnotationCount  int    `json:"annotation_count"`
}

// ImportBundleResult returns the merge preview and, when imported separately, the created workspace metadata.
type ImportBundleResult struct {
	Preview           bundle.ImportPreview `json:"preview"`
	Workspace         *WorkspaceInfo       `json:"workspace,omitempty"`
	SwitchedWorkspace bool                 `json:"switched_workspace"`
}

// StartScanRequest configures a low-impact, selective, or incremental catalog scan.
type StartScanRequest struct {
	ServerID          string   `json:"server_id"`
	EphemeralPassword string   `json:"ephemeral_password"`
	LoadProfile       string   `json:"load_profile,omitempty"`
	IncludeSystemDBs  bool     `json:"include_system_dbs,omitempty"`
	TargetDatabases   []string `json:"target_databases,omitempty"`
	ForceFullScan     bool     `json:"force_full_scan,omitempty"`
}

// ScanProgressEvent is emitted on "scan:progress" while a server scan runs.
type ScanProgressEvent struct {
	ScanRunID      string `json:"scan_run_id"`
	ServerID       string `json:"server_id"`
	Phase          string `json:"phase"`
	Database       string `json:"database,omitempty"`
	Current        int    `json:"current"`
	Total          int    `json:"total"`
	Percent        int    `json:"percent"`
	Message        string `json:"message"`
	Paused         bool   `json:"paused,omitempty"`
	LoadProfile    string `json:"load_profile,omitempty"`
	ObjectsSoFar   int    `json:"objects_so_far,omitempty"`
	RoutinesSoFar  int    `json:"routines_so_far,omitempty"`
	UnchangedCount int    `json:"unchanged_count,omitempty"`
	SkippedCount   int    `json:"skipped_count,omitempty"`
}

// ScanWarningEvent is emitted on "scan:warning" for non-fatal per-DB audit or scan issues.
type ScanWarningEvent struct {
	ScanRunID string `json:"scan_run_id"`
	ServerID  string `json:"server_id"`
	Database  string `json:"database,omitempty"`
	Warning   string `json:"warning"`
}

// ScanDoneEvent is emitted on "scan:done" when a scan completes, is cancelled, or fails.
type ScanDoneEvent struct {
	ScanRunID      string   `json:"scan_run_id"`
	ServerID       string   `json:"server_id"`
	Status         string   `json:"status"`
	Warnings       []string `json:"warnings,omitempty"`
	ErrorMessage   string   `json:"error_message,omitempty"`
	DBCount        int      `json:"db_count"`
	ObjectCount    int      `json:"object_count"`
	RoutineCount   int      `json:"routine_count"`
	UnchangedCount  int      `json:"unchanged_count,omitempty"`
	SkippedCount    int      `json:"skipped_count,omitempty"`
	FailedDatabases []string `json:"failed_databases,omitempty"`
}

// DatabaseCatalogView summarizes a database's objects, routines, and foreign keys for browsing.
type DatabaseCatalogView struct {
	Database    storage.DatabaseRecord     `json:"database"`
	Objects     []storage.DBObjectRecord   `json:"objects"`
	Routines    []storage.RoutineRecord    `json:"routines"`
	ForeignKeys []storage.ForeignKeyRecord `json:"foreign_keys,omitempty"`
}

// ExecuteReadOnlyQueryRequest runs an ad-hoc bounded SELECT/WITH/SHOW query against a cataloged server.
type ExecuteReadOnlyQueryRequest struct {
	RunID             string `json:"run_id,omitempty"`
	ServerID          string `json:"server_id"`
	DatabaseName      string `json:"database_name"`
	SQLText           string `json:"sql_text"`
	EphemeralPassword string `json:"ephemeral_password"`
	MaxRows           int    `json:"max_rows"`
}

// ExportReadOnlyQueryRequest streams all rows of a read-only query directly to a local file.
type ExportReadOnlyQueryRequest struct {
	ExportID          string   `json:"export_id"`
	ServerID          string   `json:"server_id"`
	DatabaseName      string   `json:"database_name"`
	SQLText           string   `json:"sql_text"`
	EphemeralPassword string   `json:"ephemeral_password"`
	SelectedColumns   []string `json:"selected_columns"`
	Format            string   `json:"format"`
	DefaultFilename   string   `json:"default_filename"`
}

// ExportReadOnlyQueryResult summarizes a completed or cancelled streaming query file export.
type ExportReadOnlyQueryResult struct {
	ExportID   string `json:"export_id"`
	FilePath   string `json:"file_path"`
	Format     string `json:"format"`
	RowCount   int64  `json:"row_count"`
	Truncated  bool   `json:"truncated,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	Database   string `json:"database"`
	Cancelled  bool   `json:"cancelled"`
}

// QueryExportProgressEvent is emitted on "query_export:progress" during streaming exports.
type QueryExportProgressEvent struct {
	ExportID string `json:"export_id"`
	RowCount int64  `json:"row_count"`
	Done     bool   `json:"done"`
}

// UpdateSettings describes the user's update preferences, IT policy state, and current version.
type UpdateSettings struct {
	AutoCheckUpdates bool   `json:"auto_check_updates"`
	BlockedByPolicy  bool   `json:"blocked_by_policy"`
	CurrentVersion   string `json:"current_version"`
	InstallMode      string `json:"install_mode"`
	RepoURL          string `json:"repo_url"`
}

// UpdateCheckResult summarizes the result of checking GitHub Releases against the running version.
type UpdateCheckResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseNotes    string `json:"release_notes"`
	ReleaseURL      string `json:"release_url"`
	PublishedAt     string `json:"published_at"`
	InstallerName   string `json:"installer_name"`
	InstallerSize   int64  `json:"installer_size"`
	InstallMode     string `json:"install_mode"`
	CheckedAt       string `json:"checked_at"`
}

// UpdateProgressEvent is emitted on "update:progress" while downloading, verifying, or launching an update.
type UpdateProgressEvent struct {
	Phase           string `json:"phase"`
	Percent         int    `json:"percent"`
	DownloadedBytes int64  `json:"downloaded_bytes"`
	TotalBytes      int64  `json:"total_bytes"`
}

// UpdateActionResult reports the outcome of launching the verified Windows installer.
type UpdateActionResult struct {
	Launched      bool   `json:"launched"`
	TargetVersion string `json:"target_version"`
	InstallerName string `json:"installer_name"`
	SHA256        string `json:"sha256"`
	InstallMode   string `json:"install_mode"`
}
