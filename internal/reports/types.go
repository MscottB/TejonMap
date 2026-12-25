package reports

import (
	"strings"

	"tejonmap/internal/exporter"
	"tejonmap/internal/storage"
)

// Supported report templates.
const (
	TemplateInventory = "inventory"
	TemplateMigration = "migration"
	TemplateCleanup   = "cleanup"
	TemplateCustom    = "custom"
)

// Supported scope modes.
const (
	ScopeAll           = "all"
	ScopeServers       = "servers"
	ScopeDatabases     = "databases"
	ScopeApplication   = "application"
	ScopeBookmarkGroup = "bookmark_group"
)

// Supported output formats.
const (
	FormatHTML     = "html"
	FormatCSV      = "csv"
	FormatMarkdown = "markdown"
)

// Supported CSV export tables.
const (
	CSVTargetInventory    = "inventory"
	CSVTargetTopTables    = "top_tables"
	CSVTargetCleanup      = "cleanup"
	CSVTargetBlockers     = "blockers"
	CSVTargetDependencies = "dependencies"
	CSVTargetAccounts     = "accounts"
	CSVTargetAccessRisks  = "access_risks"
	CSVTargetFailingJobs  = "failing_jobs"
)

// Supported database operational status values matching frontend db_status:* tags.
var validOperationalStatuses = map[string]bool{
	"active":         true,
	"testing":        true,
	"backup":         true,
	"unused":         true,
	"deprecated":     true,
	"decommissioned": true,
	"unclassified":   true,
}

// AllInventoryColumns lists every valid database inventory column in canonical display order.
var AllInventoryColumns = []string{
	"server",
	"server_host",
	"server_port",
	"server_instance",
	"engine",
	"database",
	"operational_status",
	"applications",
	"owner",
	"description",
	"size_total",
	"size_breakdown",
	"objects_count",
	"routines_count",
	"activity",
	"last_use",
	"days_inactive",
	"sessions",
	"last_scanned",
}

var validInventoryColSet = func() map[string]bool {
	m := make(map[string]bool, len(AllInventoryColumns))
	for _, c := range AllInventoryColumns {
		m[c] = true
	}
	return m
}()

// AllExecutiveKPIs lists every selectable KPI card in canonical display order.
var AllExecutiveKPIs = []string{
	"servers",
	"databases",
	"total_size",
	"identified",
	"cleanup",
	"reclaimable",
}

var validExecutiveKPISet = func() map[string]bool {
	m := make(map[string]bool, len(AllExecutiveKPIs))
	for _, k := range AllExecutiveKPIs {
		m[k] = true
	}
	return m
}()

// AllTopTablesColumns lists every selectable column in the heaviest tables section.
var AllTopTablesColumns = []string{
	"server",
	"database",
	"object",
	"rows",
	"total",
	"data",
	"indexes",
	"lob",
	"unused",
	"heavy_cols",
}

var validTopTablesColSet = func() map[string]bool {
	m := make(map[string]bool, len(AllTopTablesColumns))
	for _, c := range AllTopTablesColumns {
		m[c] = true
	}
	return m
}()

// DefaultInventoryColumns returns recommended default columns for each template.
func DefaultInventoryColumns(template string) []string {
	switch strings.ToLower(strings.TrimSpace(template)) {
	case TemplateMigration:
		return []string{"server", "engine", "database", "operational_status", "applications", "size_total", "size_breakdown", "objects_count", "routines_count", "activity", "last_use"}
	case TemplateCleanup:
		return []string{"server", "database", "operational_status", "applications", "size_total", "size_breakdown", "activity", "last_use", "days_inactive", "sessions", "last_scanned"}
	default:
		return []string{"server", "engine", "database", "operational_status", "applications", "owner", "description", "size_total", "size_breakdown", "objects_count", "routines_count", "activity", "last_use", "sessions"}
	}
}

// ReportScope selects which servers, databases, and filters enter the report.
type ReportScope struct {
	Mode                string   `json:"mode"`
	ServerIDs           []string `json:"server_ids"`
	DatabaseIDs         []string `json:"database_ids"`
	ApplicationID       string   `json:"application_id"`
	BookmarkGroup       string   `json:"bookmark_group"`
	OperationalStatuses []string `json:"operational_statuses"`
	OnlyUnmapped        bool     `json:"only_unmapped"`
	OnlyFavorites       bool     `json:"only_favorites"`
	IncludeSystemDBs    bool     `json:"include_system_dbs"`
	IncludeNotVisible   bool     `json:"include_not_visible"`
	MinInactiveDays     int      `json:"min_inactive_days"`
}

// CleanupCriteria configures which rules mark a database as a cleanup candidate.
type CleanupCriteria struct {
	IncludeLowStatus  bool    `json:"include_low_status"`
	IncludeIdle       bool    `json:"include_idle"`
	IdleDays          int     `json:"idle_days"`
	IncludeUnmapped   bool    `json:"include_unmapped"`
	IncludeNotVisible bool    `json:"include_not_visible"`
	IncludeHighSpace  bool    `json:"include_high_space"`
	MinReclaimMB      float64 `json:"min_reclaim_mb"`
}

// DefaultCleanupCriteria returns balanced default rules matching prior report behavior.
func DefaultCleanupCriteria() CleanupCriteria {
	return CleanupCriteria{
		IncludeLowStatus:  true,
		IncludeIdle:       true,
		IdleDays:          storage.DefaultActiveWindowDays,
		IncludeUnmapped:   false,
		IncludeNotVisible: true,
		IncludeHighSpace:  true,
		MinReclaimMB:      50,
	}
}

// ReportSections toggles individual sections and granular table options.
type ReportSections struct {
	ExecutiveKPIs     bool             `json:"executive_kpis"`
	KPIItems          []string         `json:"kpi_items,omitempty"`
	DatabaseInventory bool             `json:"database_inventory"`
	InventoryColumns  []string         `json:"inventory_columns"`
	TopTables         bool             `json:"top_tables"`
	TopTablesColumns  []string         `json:"top_tables_columns,omitempty"`
	TopTablesLimit    int              `json:"top_tables_limit"`
	MinTableSizeMB    float64          `json:"min_table_size_mb"`
	MigrationBlockers bool             `json:"migration_blockers"`
	CrossDependencies bool             `json:"cross_dependencies"`
	AccessAccounts    bool             `json:"access_accounts"`
	AccessRisks       bool             `json:"access_risks"`
	FailingJobs       bool             `json:"failing_jobs"`
	CleanupCandidates bool             `json:"cleanup_candidates"`
	CleanupCriteria   *CleanupCriteria `json:"cleanup_criteria,omitempty"`
}

// ReportBranding configures header identity, language, output format, and privacy redaction.
type ReportBranding struct {
	IncludeLogo  bool   `json:"include_logo"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle"`
	Locale       string `json:"locale"`
	Format       string `json:"format"`
	CSVTarget    string `json:"csv_target"`
	RedactHosts  bool   `json:"redact_hosts"`
	HideGlossary bool   `json:"hide_glossary,omitempty"`
}

// ReportRequest describes a customizable report preview or export request.
type ReportRequest struct {
	Template string         `json:"template"`
	Scope    ReportScope    `json:"scope"`
	Sections ReportSections `json:"sections"`
	Branding ReportBranding `json:"branding"`
}

// CatalogMeta supplies lightweight filter options to the Reports UI.
type CatalogMeta struct {
	Servers              []CatalogServerOption   `json:"servers"`
	Databases            []CatalogDatabaseOption `json:"databases"`
	Applications         []CatalogAppOption      `json:"applications"`
	BookmarkGroups       []string                `json:"bookmark_groups"`
	WorkspaceName        string                  `json:"workspace_name"`
	EnforceHostRedaction bool                    `json:"enforce_host_redaction"`
}

// CatalogServerOption describes one registered server for scope selection.
type CatalogServerOption struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Host          string  `json:"host,omitempty"`
	Port          int     `json:"port,omitempty"`
	InstanceName  string  `json:"instance_name,omitempty"`
	Engine        string  `json:"engine"`
	DatabaseCount     int     `json:"database_count"`
	TotalSizeMB       float64 `json:"total_size_mb"`
	UnmeasuredDBCount int     `json:"unmeasured_db_count,omitempty"`
}

// CatalogDatabaseOption describes one cataloged database for granular scope selection.
type CatalogDatabaseOption struct {
	ID                string  `json:"id"`
	ServerID          string  `json:"server_id"`
	ServerName        string  `json:"server_name"`
	ServerHost        string  `json:"server_host,omitempty"`
	Engine            string  `json:"engine"`
	Name              string  `json:"name"`
	State             string  `json:"state"`
	OperationalStatus string  `json:"operational_status"`
	SizeMB            float64 `json:"size_mb"`
	SizeMeasured      bool    `json:"size_measured"`
	HasApp            bool    `json:"has_app"`
	AppNames          string  `json:"app_names"`
	IsFavorite        bool    `json:"is_favorite"`
	IsSystem          bool    `json:"is_system"`
}

// CatalogAppOption describes one application for scope filtering.
type CatalogAppOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Criticality string `json:"criticality"`
	AssetCount  int    `json:"asset_count"`
}

// ReportSummary holds executive KPI aggregates for the scoped dataset.
type ReportSummary struct {
	ServersCount            int     `json:"servers_count"`
	DatabasesCount          int     `json:"databases_count"`
	TablesCount             int     `json:"tables_count"`
	TotalSizeMB             float64 `json:"total_size_mb"`
	UnmeasuredSizeDBCount   int     `json:"unmeasured_size_db_count,omitempty"`
	DataMB                  float64 `json:"data_mb"`
	IndexMB                 float64 `json:"index_mb"`
	LogMB                   float64 `json:"log_mb"`
	FreeMB                  float64 `json:"free_mb"`
	IdentifiedDBCount       int     `json:"identified_db_count"`
	IdentifiedSizeMB        float64 `json:"identified_size_mb"`
	UnmappedDBCount         int     `json:"unmapped_db_count"`
	UnmappedSizeMB          float64 `json:"unmapped_size_mb"`
	CleanupCandidateCount   int     `json:"cleanup_candidate_count"`
	CleanupCandidateMB      float64 `json:"cleanup_candidate_mb"`
	ReclaimableFreeAndLogMB float64 `json:"reclaimable_free_and_log_mb"`
	BlockerCount            int     `json:"blocker_count"`
	IdleDBCount             int     `json:"idle_db_count"`
	AccessRiskCount         int     `json:"access_risk_count"`
	FailingJobCount         int     `json:"failing_job_count"`
	Redacted                bool     `json:"redacted"`
	PolicyForcedRedaction   bool     `json:"policy_forced_redaction"`
	WorkspaceName           string   `json:"workspace_name,omitempty"`
	IncompleteData          bool     `json:"incomplete_data,omitempty"`
	Warnings                []string `json:"warnings,omitempty"`
	GeneratedAt             string   `json:"generated_at"`
}

// DatabaseRow represents one database in the master inventory table.
type DatabaseRow struct {
	ServerID          string  `json:"server_id"`
	ServerName        string  `json:"server_name"`
	ServerHost        string  `json:"server_host,omitempty"`
	ServerPort        int     `json:"server_port,omitempty"`
	ServerInstance    string  `json:"server_instance,omitempty"`
	Engine            string  `json:"engine"`
	EngineVersion     string  `json:"engine_version"`
	DatabaseID        string  `json:"database_id"`
	DatabaseName      string  `json:"database_name"`
	State             string  `json:"state"`
	OperationalStatus string  `json:"operational_status"`
	Applications      string  `json:"applications"`
	Owner             string  `json:"owner"`
	Description       string  `json:"description"`
	SizeMB            float64 `json:"size_mb"`
	SizeMeasured      bool    `json:"size_measured"`
	DataMB            float64 `json:"data_mb"`
	IndexMB           float64 `json:"index_mb"`
	LogMB             float64 `json:"log_mb"`
	FreeMB            float64 `json:"free_mb"`
	ObjectsCount      int     `json:"objects_count"`
	ViewsCount        int     `json:"views_count"`
	RoutinesCount     int     `json:"routines_count"`
	ReadOps               int64   `json:"read_ops"`
	WriteOps              int64   `json:"write_ops"`
	LastActivityAt        string  `json:"last_activity_at"`
	ActivityVerdict       string  `json:"activity_verdict,omitempty"`
	DaysSinceActivity     int     `json:"days_since_activity"`
	ObservationSince      string  `json:"observation_since,omitempty"`
	RestartedAfterLastUse bool    `json:"restarted_after_last_use,omitempty"`
	InboundRefs           int     `json:"inbound_refs"`
	ActiveSessions        int     `json:"active_sessions"`
	LastScannedAt         string  `json:"last_scanned_at"`
	IsFavorite            bool    `json:"is_favorite"`
}

// TableRow represents one heavy table or materialized/indexed view.
type TableRow struct {
	ServerName      string  `json:"server_name"`
	DatabaseName    string  `json:"database_name"`
	SchemaName      string  `json:"schema_name"`
	ObjectName      string  `json:"object_name"`
	ObjectType      string  `json:"object_type"`
	RowEstimate     int64   `json:"row_estimate"`
	TotalMB         float64 `json:"total_mb"`
	DataMB          float64 `json:"data_mb"`
	IndexMB         float64 `json:"index_mb"`
	LobMB           float64 `json:"lob_mb"`
	FreeMB          float64 `json:"free_mb"`
	HeavyColumns    int     `json:"heavy_columns"`
	HeavyColNames   string  `json:"heavy_col_names"`
	MaxPGColEstMB   float64 `json:"max_pg_col_est_mb"`
}

// BlockerRow represents one migration or portability risk item.
type BlockerRow struct {
	Severity     string  `json:"severity"`
	Category     string  `json:"category"`
	ServerName   string  `json:"server_name"`
	DatabaseName string  `json:"database_name"`
	ItemName     string  `json:"item_name"`
	Detail       string  `json:"detail"`
	SizeMB       float64 `json:"size_mb"`
}

// DependencyRow represents a cross-database link, external target, manual binding, or shared DB coupling.
type DependencyRow struct {
	Kind         string `json:"kind"`
	SourceServer string `json:"source_server"`
	SourceDB     string `json:"source_db"`
	SourceItem   string `json:"source_item"`
	TargetServer string `json:"target_server"`
	TargetDB     string `json:"target_db"`
	TargetDetail string `json:"target_detail"`
}

// AccountRow represents a login, database user, or role relevant to the scoped databases.
type AccountRow struct {
	ServerName    string `json:"server_name"`
	DatabaseName  string `json:"database_name"`
	PrincipalName string `json:"principal_name"`
	PrincipalType string `json:"principal_type"`
	IsPrivileged  bool   `json:"is_privileged"`
	IsDisabled    bool   `json:"is_disabled"`
	GrantCount    int    `json:"grant_count"`
	DenyCount     int    `json:"deny_count"`
	Custodian     string `json:"custodian"`
}

// CleanupRow identifies a database candidate for deprecation or storage reclamation.
type CleanupRow struct {
	ServerName            string  `json:"server_name"`
	DatabaseName          string  `json:"database_name"`
	Status                string  `json:"status"`
	Reason                string  `json:"reason"`
	InboundRefs           int     `json:"inbound_refs"`
	SizeMB                float64 `json:"size_mb"`
	SizeMeasured          bool    `json:"size_measured"`
	FreeMB                float64 `json:"free_mb"`
	ExcessLogMB           float64 `json:"excess_log_mb"`
	ReclaimableMB         float64 `json:"reclaimable_mb"`
	Applications          string  `json:"applications"`
	ActivityVerdict       string  `json:"activity_verdict,omitempty"`
	LastActivityAt        string  `json:"last_activity_at,omitempty"`
	DaysSinceActivity     int     `json:"days_since_activity"`
	ObservationSince      string  `json:"observation_since,omitempty"`
	RestartedAfterLastUse bool    `json:"restarted_after_last_use,omitempty"`
}

// AccessRiskRow describes a multi-server security or governance finding for a principal.
type AccessRiskRow struct {
	Severity      string `json:"severity"`
	RiskCode      string `json:"risk_code"`
	ServerName    string `json:"server_name"`
	DatabaseName  string `json:"database_name"`
	PrincipalName string `json:"principal_name"`
	PrincipalType string `json:"principal_type"`
	Detail        string `json:"detail"`
	GrantCount    int    `json:"grant_count"`
	DenyCount     int    `json:"deny_count"`
	Custodian     string `json:"custodian"`
}

// FailingJobRow reports a scheduled job with recorded failures across scoped servers.
type FailingJobRow struct {
	ServerName   string `json:"server_name"`
	JobName      string `json:"job_name"`
	Enabled      bool   `json:"enabled"`
	RunCount     int64  `json:"run_count"`
	FailCount    int64  `json:"fail_count"`
	FailRatePct  int    `json:"fail_rate_pct"`
	LastRunAt    string `json:"last_run_at"`
	LastFailedAt string `json:"last_failed_at"`
	LastStatus   string `json:"last_status"`
	LastError    string `json:"last_error"`
}

// ReportData contains all computed rows and their full counts (before preview truncation).
type ReportData struct {
	Databases         []DatabaseRow   `json:"databases"`
	TopTables         []TableRow      `json:"top_tables"`
	Blockers          []BlockerRow    `json:"blockers"`
	Dependencies      []DependencyRow `json:"dependencies"`
	Accounts          []AccountRow    `json:"accounts"`
	AccessRisks       []AccessRiskRow `json:"access_risks"`
	FailingJobs       []FailingJobRow `json:"failing_jobs"`
	Cleanup           []CleanupRow    `json:"cleanup"`
	TotalDatabases    int             `json:"total_databases"`
	TotalTopTables    int             `json:"total_top_tables"`
	TotalBlockers     int             `json:"total_blockers"`
	TotalDependencies int             `json:"total_dependencies"`
	TotalAccounts     int             `json:"total_accounts"`
	TotalAccessRisks  int             `json:"total_access_risks"`
	TotalFailingJobs  int             `json:"total_failing_jobs"`
	TotalCleanup      int             `json:"total_cleanup"`
}

// ReportPreview returns KPIs and capped preview rows for interactive UI rendering.
type ReportPreview struct {
	Summary      ReportSummary `json:"summary"`
	Data         ReportData    `json:"data"`
	ScopeLabel   string        `json:"scope_label"`
	PreviewLimit int           `json:"preview_limit"`
}

// GeneratedReport holds the final serialized report artifact ready to save or display.
type GeneratedReport struct {
	Format            string        `json:"format"`
	Content           string        `json:"content"`
	SuggestedFilename string        `json:"suggested_filename"`
	ByteSize          int           `json:"byte_size"`
	Summary           ReportSummary `json:"summary"`
}

// EvaluatedAccessAccount carries canonical effective-access and custody data computed by Access Governance.
type EvaluatedAccessAccount struct {
	ServerID      string
	DatabaseID    string
	DatabaseName  string
	PrincipalID   string
	PrincipalName string
	PrincipalType string
	AccessLevel   string
	IsRole        bool
	IsSystem      bool
	IsDisabled    bool
	LinkedLoginID string
	GrantCount     int
	DenyCount      int
	Custodian      string
	AssumableRoles []string
}

// Dataset holds all local catalog data required to build a report without hitting remote servers.
type Dataset struct {
	Servers               []storage.ServerRecord
	Databases             []storage.DatabaseRecord
	ObjectsByDB           map[string][]storage.DBObjectRecord
	ColumnsByObj          map[string][]storage.ColumnRecord
	RoutinesByDB          map[string][]storage.RoutineRecord
	ExternalLinks         []storage.ExternalLinkRecord
	CodeReferences        []storage.CodeReferenceRecord
	ManualLinks           []storage.ManualLinkRecord
	Sessions              []storage.SessionSnapshotRecord
	UsageStats            []storage.ObjectUsageStatRecord
	Applications          []storage.ApplicationRecord
	ApplicationAssets     []storage.ApplicationAssetRecord
	Bookmarks             []storage.CatalogBookmarkRecord
	Annotations           []storage.AnnotationRecord
	Principals            []storage.PrincipalRecord
	Permissions           []storage.PermissionRecord
	Memberships           []storage.MembershipRecord
	EvaluatedAccess       []EvaluatedAccessAccount
	ActivityByDBID        map[string]storage.DatabaseActivitySummary
	ActivityStats         []storage.ActivityStatRecord
	DataWarnings          []string
	Redactor              *exporter.Redactor
	WorkspaceName         string
	AppVersion            string
	PolicyForcedRedaction bool
	GeneratedAt           string
}

// NormalizeRequest validates and populates safe defaults for a ReportRequest.
func NormalizeRequest(req ReportRequest) ReportRequest {
	out := req
	out.Template = strings.ToLower(strings.TrimSpace(out.Template))
	switch out.Template {
	case TemplateInventory, TemplateMigration, TemplateCleanup, TemplateCustom:
	default:
		out.Template = TemplateInventory
	}

	out.Scope.Mode = strings.ToLower(strings.TrimSpace(out.Scope.Mode))
	switch out.Scope.Mode {
	case ScopeAll, ScopeServers, ScopeDatabases, ScopeApplication, ScopeBookmarkGroup:
	default:
		out.Scope.Mode = ScopeAll
	}
	out.Scope.ApplicationID = strings.TrimSpace(out.Scope.ApplicationID)
	out.Scope.BookmarkGroup = strings.TrimSpace(out.Scope.BookmarkGroup)
	if out.Scope.MinInactiveDays < 0 {
		out.Scope.MinInactiveDays = 0
	}
	if len(out.Scope.OperationalStatuses) > 0 {
		clean := make([]string, 0, len(out.Scope.OperationalStatuses))
		seen := make(map[string]bool)
		for _, raw := range out.Scope.OperationalStatuses {
			s := strings.ToLower(strings.TrimSpace(raw))
			if validOperationalStatuses[s] && !seen[s] {
				seen[s] = true
				clean = append(clean, s)
			}
		}
		out.Scope.OperationalStatuses = clean
	}

	out.Sections.KPIItems = normalizeList(out.Sections.KPIItems, AllExecutiveKPIs, validExecutiveKPISet)
	out.Sections.InventoryColumns = normalizeList(out.Sections.InventoryColumns, DefaultInventoryColumns(out.Template), validInventoryColSet)
	out.Sections.TopTablesColumns = normalizeList(out.Sections.TopTablesColumns, AllTopTablesColumns, validTopTablesColSet)
	if out.Sections.TopTablesLimit < 0 {
		out.Sections.TopTablesLimit = 0
	} else if out.Sections.TopTablesLimit > 5000 {
		out.Sections.TopTablesLimit = 5000
	}
	if out.Sections.MinTableSizeMB < 0 {
		out.Sections.MinTableSizeMB = 0
	}
	if out.Sections.CleanupCriteria == nil {
		crit := DefaultCleanupCriteria()
		out.Sections.CleanupCriteria = &crit
	} else {
		crit := *out.Sections.CleanupCriteria
		if crit.IdleDays < storage.DefaultActiveWindowDays {
			crit.IdleDays = storage.DefaultActiveWindowDays
		}
		if crit.MinReclaimMB < 0 {
			crit.MinReclaimMB = 0
		}
		out.Sections.CleanupCriteria = &crit
	}

	out.Branding.Title = strings.TrimSpace(out.Branding.Title)
	out.Branding.Subtitle = strings.TrimSpace(out.Branding.Subtitle)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(out.Branding.Locale)), "en") {
		out.Branding.Locale = "en"
	} else {
		out.Branding.Locale = "es"
	}
	out.Branding.Format = strings.ToLower(strings.TrimSpace(out.Branding.Format))
	switch out.Branding.Format {
	case FormatHTML, FormatCSV, FormatMarkdown:
	default:
		out.Branding.Format = FormatHTML
	}
	out.Branding.CSVTarget = strings.ToLower(strings.TrimSpace(out.Branding.CSVTarget))
	switch out.Branding.CSVTarget {
	case CSVTargetInventory, CSVTargetTopTables, CSVTargetCleanup, CSVTargetBlockers, CSVTargetDependencies, CSVTargetAccounts, CSVTargetAccessRisks, CSVTargetFailingJobs:
	default:
		out.Branding.CSVTarget = CSVTargetInventory
	}
	return out
}

func isEnglish(locale string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "en")
}
