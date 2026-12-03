package app

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"tejonmap/internal/ai"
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

// AppStatus summarizes onboarding disclaimer acceptance, vault lock state, build info, and locale.
type AppStatus struct {
	DisclaimerAccepted   bool   `json:"disclaimer_accepted"`
	DisclaimerAcceptedAt string `json:"disclaimer_accepted_at"`
	PassphraseEnabled    bool   `json:"passphrase_enabled"`
	VaultUnlocked        bool   `json:"vault_unlocked"`
	AppVersion           string `json:"app_version"`
	GitCommit            string `json:"git_commit"`
	BuildDate            string `json:"build_date"`
	Locale               string `json:"locale"`
}

// ServerView is the Wails-safe projection of a database server (never contains passwords).
type ServerView struct {
	ID                 string              `json:"id"`
	Name               string              `json:"name"`
	Engine             storage.EngineKind  `json:"engine"`
	EngineVersion      string              `json:"engine_version"`
	EngineMajorVersion int                 `json:"engine_major_version"`
	EngineEdition      string              `json:"engine_edition"`
	Host               string              `json:"host"`
	Port               int                 `json:"port"`
	InstanceName       string              `json:"instance_name"`
	DefaultDB          string              `json:"default_db"`
	AuthMode           storage.AuthMode    `json:"auth_mode"`
	Username           string              `json:"username"`
	TLSMode            storage.TLSMode     `json:"tls_mode"`
	TrustServerCert    bool                `json:"trust_server_cert"`
	SavePassword       bool                `json:"save_password"`
	HasSavedPassword   bool                `json:"has_saved_password"`
	ROOverrideAllowed  bool                `json:"ro_override_allowed"`
	LastAuditStatus    storage.AuditStatus `json:"last_audit_status"`
	LastAuditJSON      string              `json:"last_audit_json"`
	LastScannedAt      string              `json:"last_scanned_at"`
	DatabaseCount      int                 `json:"database_count"`
	Scanning           bool                `json:"scanning"`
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

// SearchResults groups offline catalog and decrypted text matches.
type SearchResults struct {
	Query       string                     `json:"query"`
	Objects     []SearchObjectHit          `json:"objects"`
	Columns     []SearchColumnHit          `json:"columns"`
	Routines    []SearchRoutineHit         `json:"routines"`
	Annotations []storage.AnnotationRecord `json:"annotations"`
}

// ObjectDetail returns full schema, FK, and annotation context for a single object.
type ObjectDetail struct {
	Object               storage.DBObjectRecord     `json:"object"`
	Database             storage.DatabaseRecord     `json:"database"`
	Server               ServerView                 `json:"server"`
	Columns              []storage.ColumnRecord     `json:"columns"`
	ForeignKeys          []storage.ForeignKeyRecord `json:"foreign_keys"`
	Annotations          []storage.AnnotationRecord `json:"annotations"`
	AnnotationKey        string                     `json:"annotation_key"`
	ColumnAnnotationKeys map[string]string          `json:"column_annotation_keys"`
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
}

// TargetAccessView answers "who can access target Y?".
type TargetAccessView struct {
	ServerID   string              `json:"server_id"`
	DBName     string              `json:"db_name"`
	ObjectName string              `json:"object_name"`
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

// ExportBundleRequest configures team knowledge bundle export options.
type ExportBundleRequest struct {
	ExportedBy     string `json:"exported_by"`
	Passphrase     string `json:"passphrase"`
	AnonymizeHosts bool   `json:"anonymize_hosts"`
}

// ScanProgressEvent is emitted on "scan:progress" while a server scan runs.
type ScanProgressEvent struct {
	ScanRunID string `json:"scan_run_id"`
	ServerID  string `json:"server_id"`
	Phase     string `json:"phase"`
	Database  string `json:"database,omitempty"`
	Current   int    `json:"current"`
	Total     int    `json:"total"`
	Percent   int    `json:"percent"`
	Message   string `json:"message"`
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
	ScanRunID    string   `json:"scan_run_id"`
	ServerID     string   `json:"server_id"`
	Status       string   `json:"status"`
	Warnings     []string `json:"warnings,omitempty"`
	ErrorMessage string   `json:"error_message,omitempty"`
	DBCount      int      `json:"db_count"`
	ObjectCount  int      `json:"object_count"`
	RoutineCount int      `json:"routine_count"`
}

// DatabaseCatalogView summarizes a database's objects and routines for Context Builder browsing.
type DatabaseCatalogView struct {
	Database storage.DatabaseRecord   `json:"database"`
	Objects  []storage.DBObjectRecord `json:"objects"`
	Routines []storage.RoutineRecord  `json:"routines"`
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
