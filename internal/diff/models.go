package diff

import "tejonmap/internal/storage"

const (
	SideKindBaseline  = "baseline"
	SideKindCurrentDB = "current_db"

	ChangeAdded    = "added"
	ChangeRemoved  = "removed"
	ChangeModified = "modified"

	SeverityBreaking = "breaking"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"
)

// DiffSideRef identifies one side of a comparison (either a frozen baseline or a live catalog DB).
type DiffSideRef struct {
	Kind         string             `json:"kind"`
	ID           string             `json:"id"`
	Label        string             `json:"label"`
	ServerName   string             `json:"server_name"`
	Engine       storage.EngineKind `json:"engine"`
	DatabaseName string             `json:"database_name"`
	CapturedAt   string             `json:"captured_at"`
	SchemaHash   string             `json:"schema_hash"`
	Category     string             `json:"category,omitempty"`
}

// DiffOptions configures normalization and scope when comparing two database states.
type DiffOptions struct {
	IgnoreSchema        bool `json:"ignore_schema"`
	IgnoreWhitespace    bool `json:"ignore_whitespace"`
	IgnoreComments      bool `json:"ignore_comments"`
	NormalizeSelfDBName bool `json:"normalize_self_db_name"`
	IncludePermissions  bool `json:"include_permissions"`
}

// ColumnDiff describes a column-level difference inside a modified table or view.
type ColumnDiff struct {
	ColumnName string                  `json:"column_name"`
	Change     string                  `json:"change"`
	Severity   string                  `json:"severity"`
	Reasons    []string                `json:"reasons"`
	Before     *storage.BaselineColumn `json:"before,omitempty"`
	After      *storage.BaselineColumn `json:"after,omitempty"`
}

// ObjectDiff describes a table or view that was added, removed, or modified.
type ObjectDiff struct {
	Key            string       `json:"key"`
	SchemaName     string       `json:"schema_name"`
	Name           string       `json:"name"`
	ObjectType     string       `json:"object_type"`
	BeforeSchema   string       `json:"before_schema,omitempty"`
	AfterSchema    string       `json:"after_schema,omitempty"`
	Change         string       `json:"change"`
	Severity       string       `json:"severity"`
	Reasons        []string     `json:"reasons"`
	ColumnDiffs    []ColumnDiff `json:"column_diffs"`
	BeforeColCount int          `json:"before_col_count"`
	AfterColCount  int          `json:"after_col_count"`
}

// ForeignKeyDiff describes a foreign key relationship added or removed.
type ForeignKeyDiff struct {
	Key            string                      `json:"key"`
	ConstraintName string                      `json:"constraint_name"`
	SrcTable       string                      `json:"src_table"`
	SrcColumn      string                      `json:"src_column"`
	DstTable       string                      `json:"dst_table"`
	DstColumn      string                      `json:"dst_column"`
	Change         string                      `json:"change"`
	Severity       string                      `json:"severity"`
	Before         *storage.BaselineForeignKey `json:"before,omitempty"`
	After          *storage.BaselineForeignKey `json:"after,omitempty"`
}

// DiffLine represents a single line inside a unified SQL routine diff hunk.
type DiffLine struct {
	Kind    string `json:"kind"` // "context" | "add" | "remove"
	OldLine int    `json:"old_line"`
	NewLine int    `json:"new_line"`
	Text    string `json:"text"`
}

// RoutineDiff describes a stored procedure, function, or trigger change with line-by-line hunks.
type RoutineDiff struct {
	Key             string     `json:"key"`
	SchemaName      string     `json:"schema_name"`
	Name            string     `json:"name"`
	RoutineType     string     `json:"routine_type"`
	BeforeSchema    string     `json:"before_schema,omitempty"`
	AfterSchema     string     `json:"after_schema,omitempty"`
	Change          string     `json:"change"`
	Severity        string     `json:"severity"`
	Reasons         []string   `json:"reasons"`
	SignatureBefore string     `json:"signature_before,omitempty"`
	SignatureAfter  string     `json:"signature_after,omitempty"`
	AddedLines      int        `json:"added_lines"`
	RemovedLines    int        `json:"removed_lines"`
	DiffTruncated   bool       `json:"diff_truncated,omitempty"`
	Hunks           []DiffLine `json:"hunks"`
}

// PermissionDiff describes an added, removed, or state-changed permission grant/deny.
type PermissionDiff struct {
	PrincipalName  string `json:"principal_name"`
	PrincipalType  string `json:"principal_type"`
	ScopeType      string `json:"scope_type"`
	ObjectName     string `json:"object_name"`
	PermissionName string `json:"permission_name"`
	StateBefore    string `json:"state_before,omitempty"`
	StateAfter     string `json:"state_after,omitempty"`
	Change         string `json:"change"`
	Severity       string `json:"severity"`
}

// RoleMembershipDiff describes a role membership added or removed.
type RoleMembershipDiff struct {
	MemberName string `json:"member_name"`
	RoleName   string `json:"role_name"`
	Scope      string `json:"scope"`
	Change     string `json:"change"`
	Severity   string `json:"severity"`
}

// DiffSummary aggregates counts and high-level comparison flags for KPI display.
type DiffSummary struct {
	TotalChanges        int  `json:"total_changes"`
	BreakingCount       int  `json:"breaking_count"`
	WarningCount        int  `json:"warning_count"`
	InfoCount           int  `json:"info_count"`
	ObjectsAdded        int  `json:"objects_added"`
	ObjectsRemoved      int  `json:"objects_removed"`
	ObjectsModified     int  `json:"objects_modified"`
	ObjectsUnchanged    int  `json:"objects_unchanged"`
	ColumnsAdded        int  `json:"columns_added"`
	ColumnsRemoved      int  `json:"columns_removed"`
	ColumnsModified     int  `json:"columns_modified"`
	ForeignKeysAdded    int  `json:"foreign_keys_added"`
	ForeignKeysRemoved  int  `json:"foreign_keys_removed"`
	RoutinesAdded       int  `json:"routines_added"`
	RoutinesRemoved     int  `json:"routines_removed"`
	RoutinesModified    int  `json:"routines_modified"`
	RoutinesUnchanged   int  `json:"routines_unchanged"`
	PermissionsAdded    int  `json:"permissions_added"`
	PermissionsRemoved  int  `json:"permissions_removed"`
	PermissionsModified int  `json:"permissions_modified"`
	MembershipsAdded    int  `json:"memberships_added"`
	MembershipsRemoved  int  `json:"memberships_removed"`
	SameSchemaHash      bool `json:"same_schema_hash"`
	CrossDatabase       bool `json:"cross_database"`
	CrossEngine         bool `json:"cross_engine"`
}

// ImpactedApplication summarizes a tracked business application affected by one or more changes in a diff report.
type ImpactedApplication struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Environment   string   `json:"environment,omitempty"`
	Criticality   string   `json:"criticality"`
	Lifecycle     string   `json:"lifecycle,omitempty"`
	Owner         string   `json:"owner,omitempty"`
	MatchScope    string   `json:"match_scope"` // "direct" | "database" | "server"
	MatchedAssets []string `json:"matched_assets"`
	BreakingHits  int      `json:"breaking_hits"`
	WarningHits   int      `json:"warning_hits"`
	InfoHits      int      `json:"info_hits"`
}

// DiffReport is the complete, deterministic comparison output between two database states.
type DiffReport struct {
	Left            DiffSideRef           `json:"left"`
	Right           DiffSideRef           `json:"right"`
	Options         DiffOptions           `json:"options"`
	GeneratedAt     string                `json:"generated_at"`
	Summary         DiffSummary           `json:"summary"`
	ImpactedApps    []ImpactedApplication `json:"impacted_apps,omitempty"`
	Objects         []ObjectDiff          `json:"objects"`
	ForeignKeys     []ForeignKeyDiff      `json:"foreign_keys"`
	Routines        []RoutineDiff         `json:"routines"`
	Permissions     []PermissionDiff      `json:"permissions"`
	RoleMemberships []RoleMembershipDiff  `json:"role_memberships"`
	Notes           []string              `json:"notes"`
}
