package scanner

import (
	"context"
	"sort"
	"sync"
	"time"

	"tejonmap/internal/storage"
)

// ServerConfig holds runtime connection parameters derived from a storage.ServerRecord.
type ServerConfig struct {
	ID                string
	Name              string
	Engine            storage.EngineKind
	Host              string
	Port              int
	InstanceName      string
	DefaultDB         string
	AuthMode          storage.AuthMode
	Username          string
	Password          string
	TLSMode           storage.TLSMode
	TrustServerCert   bool
	ROOverrideAllowed     bool
	LowImpact             bool
	MeasureMissingDBSizes bool
	Timeout               time.Duration
}

// ServerConfigFromRecord maps a persisted ServerRecord and runtime credentials into ServerConfig.
func ServerConfigFromRecord(rec storage.ServerRecord, password string, timeout time.Duration) ServerConfig {
	return ServerConfig{
		ID:                rec.ID,
		Name:              rec.Name,
		Engine:            rec.Engine,
		Host:              rec.Host,
		Port:              rec.Port,
		InstanceName:      rec.InstanceName,
		DefaultDB:         rec.DefaultDB,
		AuthMode:          rec.AuthMode,
		Username:          rec.Username,
		Password:          password,
		TLSMode:           rec.TLSMode,
		TrustServerCert:   rec.TrustServerCert,
		ROOverrideAllowed: rec.ROOverrideAllowed,
		Timeout:           timeout,
	}
}

// AuditIssue describes a single permission, connectivity, or compatibility finding.
type AuditIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Detail   string `json:"detail"`
	Scope    string `json:"scope,omitempty"`
	Database string `json:"database,omitempty"`
}

// AuditReport summarizes the pre-flight read-only permission and version check.
type AuditReport struct {
	Status              storage.AuditStatus `json:"status"`
	AuditedAt           string              `json:"audited_at"`
	EngineVersion       string              `json:"engine_version"`
	EngineMajorVersion  int                 `json:"engine_major_version"`
	EngineEdition       string              `json:"engine_edition"`
	Issues              []AuditIssue        `json:"issues"`
	Warnings            []string            `json:"warnings"`
	RecommendedROScript string              `json:"recommended_ro_script"`
}

// DatabaseInfo describes a cataloged database discovered on a server.
type DatabaseInfo struct {
	Name         string  `json:"name"`
	State        string  `json:"state"`
	Accessible   bool    `json:"accessible"`
	Owner        string  `json:"owner"`
	Collation    string  `json:"collation"`
	SizeMB       float64 `json:"size_mb"`
	SizeUnknown  bool    `json:"-"`
	MetadataJSON string  `json:"metadata_json"`
}

// ServerMeta holds server-level catalog, security, link, and session data returned by a scan.
type ServerMeta struct {
	Databases             []DatabaseInfo
	Principals            []storage.PrincipalRecord
	Memberships           []storage.MembershipRecord
	Permissions           []storage.PermissionRecord
	ExternalLinks         []storage.ExternalLinkRecord
	Sessions              []storage.SessionSnapshotRecord
	Activity              []storage.ActivityStatRecord
	ActivityKinds         []string
	ActivityPerDB         []string            // kinds whose rows arrive with each database scan
	ActivityNotes         map[string][]string // kind -> codes: why it could not be read, or caveats
	UsageStats            []storage.ObjectUsageStatRecord
	Warnings               []string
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

// AddActivityNote records why a kind of activity could not be read, or a caveat about what was read.
func (m *ServerMeta) AddActivityNote(kind, code string) {
	if m.ActivityNotes == nil {
		m.ActivityNotes = map[string][]string{}
	}
	m.ActivityNotes[kind] = append(m.ActivityNotes[kind], code)
}

// DatabaseSnapshot holds database-level schema, routine, security, and reference data.
// ObjectStorageUpdate carries per-object storage metadata collected during an incremental scan.
type ObjectStorageUpdate struct {
	SchemaName string
	ObjectName string
	Storage    storage.ObjectStorageInfo
}

// DatabaseSnapshot is the full catalog and security state captured for one database.
type DatabaseSnapshot struct {
	Activity             []storage.ActivityStatRecord // routine run counts, filled even when Unchanged
	ActivityCaptured     bool
	UsageStats           []storage.ObjectUsageStatRecord // DB/table last-use & DDL stats
	UsageCaptured        bool
	Objects              []storage.DBObjectRecord
	Columns              []storage.ColumnRecord
	ForeignKeys          []storage.ForeignKeyRecord
	Routines             []storage.RoutineRecord
	Principals           []storage.PrincipalRecord
	Memberships          []storage.MembershipRecord
	Permissions          []storage.PermissionRecord
	ExternalLinks        []storage.ExternalLinkRecord
	CodeReferences       []storage.CodeReferenceRecord
	Warnings             []string
	ConstraintsFailed    bool
	RoutinesFailed       bool
	SecurityFailed       bool
	SecurityFallbackOnly bool
	LinksFailed          bool
	PreserveSecurity     bool
	Unchanged            bool
	SchemaFingerprint    string
	DatabaseSizeMB       float64
	DatabaseStorage      *storage.DatabaseStorageInfo
	ObjectStorageUpdates []ObjectStorageUpdate
}

// ScanDatabaseOptions tunes single-session database audit+scan pacing, pause/resume,
// and incremental schema fingerprint checks.
type ScanDatabaseOptions struct {
	AllowAmber           bool
	IsAmberAllowed       func(AuditReport) bool
	SkipIfUnchanged      bool
	PreviousFingerprint  string
	InterQueryDelay      time.Duration
	WaitIfPaused         func(ctx context.Context) error
	WaitIfPausedWithHook func(ctx context.Context, onPaused func()) error
}

// AllowsAmber reports whether scanning may proceed when a per-database audit returns AMBER.
func (o ScanDatabaseOptions) AllowsAmber(report AuditReport) bool {
	if !o.AllowAmber {
		return false
	}
	if o.IsAmberAllowed != nil {
		return o.IsAmberAllowed(report)
	}
	return true
}

// SingleSessionDatabaseScanner combines per-DB audit, optional schema fingerprint check,
// and catalog extraction over a single read-only session to cut logins and TLS handshakes in half.
type SingleSessionDatabaseScanner interface {
	AuditAndScanDatabase(ctx context.Context, cfg ServerConfig, dbName string, opts ScanDatabaseOptions) (AuditReport, DatabaseSnapshot, error)
}

// EngineScanner defines the database-agnostic catalog scanning contract implemented by each engine driver.
type EngineScanner interface {
	EngineType() storage.EngineKind
	TestAndAudit(ctx context.Context, cfg ServerConfig) (AuditReport, error)
	AuditDatabase(ctx context.Context, cfg ServerConfig, dbName string) (AuditReport, error)
	GenerateReadOnlyScript(cfg ServerConfig, report AuditReport) string
	ListDatabases(ctx context.Context, cfg ServerConfig) ([]DatabaseInfo, error)
	ScanServerMeta(ctx context.Context, cfg ServerConfig) (ServerMeta, error)
	ScanDatabase(ctx context.Context, cfg ServerConfig, dbName string) (DatabaseSnapshot, error)
}

// Registry stores EngineScanner implementations keyed by EngineKind.
type Registry struct {
	mu       sync.RWMutex
	scanners map[storage.EngineKind]EngineScanner
}

// NewRegistry creates an empty EngineScanner registry.
func NewRegistry() *Registry {
	return &Registry{
		scanners: make(map[storage.EngineKind]EngineScanner),
	}
}

// Register adds or replaces an EngineScanner for its EngineType.
func (r *Registry) Register(s EngineScanner) {
	if r == nil || s == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scanners[s.EngineType()] = s
}

// Get retrieves the EngineScanner registered for kind.
func (r *Registry) Get(kind storage.EngineKind) (EngineScanner, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.scanners[kind]
	return s, ok
}

// SupportedEngines returns the sorted list of registered EngineKind values.
func (r *Registry) SupportedEngines() []storage.EngineKind {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]storage.EngineKind, 0, len(r.scanners))
	for k := range r.scanners {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i] < out[j]
	})
	return out
}
