package storage

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"tejonmap/internal/secrets"
)

const (
	BaselineSchemaVersion = 1

	BaselineCategoryManual     = "manual"
	BaselineCategoryPreDeploy  = "pre_deploy"
	BaselineCategoryPostDeploy = "post_deploy"
	BaselineCategoryAudit      = "audit"
	BaselineCategoryMigration  = "migration"

	rawGzipPrefix                = "rawgz:v1:"
	maxBaselineDecompressedBytes = 128 << 20 // 128 MiB safety cap against corrupted/oversized gzip payloads.
)

// NormalizeBaselineCategory maps any unrecognized or empty category to "manual".
func NormalizeBaselineCategory(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case BaselineCategoryPreDeploy:
		return BaselineCategoryPreDeploy
	case BaselineCategoryPostDeploy:
		return BaselineCategoryPostDeploy
	case BaselineCategoryAudit:
		return BaselineCategoryAudit
	case BaselineCategoryMigration:
		return BaselineCategoryMigration
	default:
		return BaselineCategoryManual
	}
}

// BaselineColumn captures a table/view column using natural attributes (no SQLite UUIDs).
type BaselineColumn struct {
	OrdinalPos        int    `json:"ordinal_pos"`
	Name              string `json:"name"`
	DataType          string `json:"data_type"`
	IsNullable        bool   `json:"is_nullable"`
	IsPK              bool   `json:"is_pk"`
	DefaultExpr       string `json:"default_expr,omitempty"`
	Description       string `json:"description,omitempty"`
	CheckOrEnumValues string `json:"check_or_enum_values,omitempty"`
}

// BaselineObject captures a table, view, materialized view, partition, or synonym by natural key.
type BaselineObject struct {
	SchemaName         string           `json:"schema_name"`
	Name               string           `json:"name"`
	ObjectType         string           `json:"object_type"`
	ParentSchema       string           `json:"parent_schema,omitempty"`
	ParentName         string           `json:"parent_name,omitempty"`
	RowEstimate        int64            `json:"row_estimate"`
	Description        string           `json:"description,omitempty"`
	IsEncrypted        bool             `json:"is_encrypted,omitempty"`
	ContentHash        string           `json:"content_hash,omitempty"`
	ViewDefinitionHash string           `json:"view_definition_hash,omitempty"`
	Columns            []BaselineColumn `json:"columns"`
}

// ComputeViewDefinitionHash returns a deterministic SHA-256 hex digest of normalized view SQL,
// or "" when the definition is empty. Only the hash (never raw SQL) is stored in object metadata.
func ComputeViewDefinitionHash(def string) string {
	norm := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(def, "\r\n", "\n"), "\r", "\n")), " ")
	if norm == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// ExtractViewDefinitionHash reads view_def_hash from a DBObjectRecord.MetadataJSON string.
func ExtractViewDefinitionHash(metadataJSON string) string {
	raw := strings.TrimSpace(metadataJSON)
	if raw == "" {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return ""
	}
	if v, ok := m["view_def_hash"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// WithViewDefinitionHash merges view_def_hash into an object's MetadataJSON string.
func WithViewDefinitionHash(metadataJSON, hash string) string {
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return metadataJSON
	}
	m := map[string]any{}
	if raw := strings.TrimSpace(metadataJSON); raw != "" {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	m["view_def_hash"] = hash
	b, err := json.Marshal(m)
	if err != nil {
		return metadataJSON
	}
	return string(b)
}

// BaselineForeignKey captures a foreign-key constraint using natural table and column names.
type BaselineForeignKey struct {
	ConstraintName string `json:"constraint_name"`
	SrcSchema      string `json:"src_schema"`
	SrcTable       string `json:"src_table"`
	SrcColumn      string `json:"src_column"`
	DstSchema      string `json:"dst_schema"`
	DstTable       string `json:"dst_table"`
	DstColumn      string `json:"dst_column"`
}

// BaselineRoutine captures a stored procedure, function, or trigger definition by natural key.
type BaselineRoutine struct {
	SchemaName  string `json:"schema_name"`
	Name        string `json:"name"`
	RoutineType string `json:"routine_type"`
	Signature   string `json:"signature,omitempty"`
	Description string `json:"description,omitempty"`
	Definition  string `json:"definition,omitempty"`
	IsEncrypted bool   `json:"is_encrypted,omitempty"`
	ContentHash string `json:"content_hash,omitempty"`
}

// BaselinePermission captures an effective or explicit grant/deny keyed by natural principal and object names.
type BaselinePermission struct {
	PrincipalName         string `json:"principal_name"`
	PrincipalType         string `json:"principal_type"`
	IsSuperuserOrSysadmin bool   `json:"is_superuser_or_sysadmin,omitempty"`
	IsDisabled            bool   `json:"is_disabled,omitempty"`
	ScopeType             string `json:"scope_type"`
	ObjectName            string `json:"object_name,omitempty"`
	PermissionName        string `json:"permission_name"`
	State                 string `json:"state"`
}

// BaselineRoleMembership captures a principal-to-role membership keyed by natural names.
type BaselineRoleMembership struct {
	MemberName string `json:"member_name"`
	RoleName   string `json:"role_name"`
	Scope      string `json:"scope"`
}

// BaselineAnnotation captures a frozen Logbook note belonging to the baselined database.
type BaselineAnnotation struct {
	TargetKind  string `json:"target_kind"`
	TargetKey   string `json:"target_key"`
	RelativeKey string `json:"relative_key"`
	Notes       string `json:"notes"`
	Source      string `json:"source"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

// BaselinePayload is the immutable, natural-key metadata snapshot encrypted inside db_baselines.
type BaselinePayload struct {
	SchemaVersion   int                      `json:"schema_version"`
	CapturedAt      string                   `json:"captured_at"`
	ServerName      string                   `json:"server_name"`
	Engine          EngineKind               `json:"engine"`
	EngineVersion   string                   `json:"engine_version,omitempty"`
	DatabaseName    string                   `json:"database_name"`
	Owner           string                   `json:"owner,omitempty"`
	Collation       string                   `json:"collation,omitempty"`
	SizeMB          float64                  `json:"size_mb"`
	Objects         []BaselineObject         `json:"objects"`
	ForeignKeys     []BaselineForeignKey     `json:"foreign_keys"`
	Routines        []BaselineRoutine        `json:"routines"`
	Permissions     []BaselinePermission     `json:"permissions"`
	RoleMemberships []BaselineRoleMembership `json:"role_memberships"`
	Annotations     []BaselineAnnotation     `json:"annotations"`
}

// BaselineSummary holds lightweight aggregate counts stored alongside the encrypted payload.
type BaselineSummary struct {
	Tables            int `json:"tables"`
	Views             int `json:"views"`
	Columns           int `json:"columns"`
	ForeignKeys       int `json:"foreign_keys"`
	Routines          int `json:"routines"`
	Permissions       int `json:"permissions"`
	RoleMemberships   int `json:"role_memberships"`
	Annotations       int `json:"annotations"`
	UncompressedBytes int `json:"uncompressed_bytes"`
}

// BaselineRecord is the lightweight metadata row returned by list/create/update operations.
type BaselineRecord struct {
	ID           string          `json:"id"`
	ServerID     string          `json:"server_id"`
	DatabaseID   string          `json:"database_id"`
	ServerName   string          `json:"server_name"`
	Engine       EngineKind      `json:"engine"`
	DatabaseName string          `json:"database_name"`
	Label        string          `json:"label"`
	Category     string          `json:"category"`
	Notes        string          `json:"notes"`
	CreatedAt    string          `json:"created_at"`
	SchemaHash   string          `json:"schema_hash"`
	ContentHash  string          `json:"content_hash"`
	PayloadBytes int             `json:"payload_bytes"`
	Summary      BaselineSummary `json:"summary"`
}

// BaselineDetail pairs the lightweight record with its decrypted historical payload.
type BaselineDetail struct {
	Baseline BaselineRecord  `json:"baseline"`
	Payload  BaselinePayload `json:"payload"`
}

// BaselineFilter narrows ListBaselines queries.
type BaselineFilter struct {
	ServerID     string `json:"server_id,omitempty"`
	DatabaseID   string `json:"database_id,omitempty"`
	DatabaseName string `json:"database_name,omitempty"`
	Category     string `json:"category,omitempty"`
	Search       string `json:"search,omitempty"`
	CreatedFrom  string `json:"created_from,omitempty"`
	CreatedTo    string `json:"created_to,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
}

func compareCI(a, b string) int {
	la := strings.ToLower(a)
	lb := strings.ToLower(b)
	if la < lb {
		return -1
	}
	if la > lb {
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// CanonicalizeBaselinePayload guarantees non-nil slices and deterministic ordering across all collections.
func CanonicalizeBaselinePayload(p *BaselinePayload) {
	if p == nil {
		return
	}
	if p.SchemaVersion <= 0 {
		p.SchemaVersion = BaselineSchemaVersion
	}
	if p.Objects == nil {
		p.Objects = make([]BaselineObject, 0)
	}
	for i := range p.Objects {
		if p.Objects[i].Columns == nil {
			p.Objects[i].Columns = make([]BaselineColumn, 0)
		}
		sort.Slice(p.Objects[i].Columns, func(a, b int) bool {
			ca, cb := p.Objects[i].Columns[a], p.Objects[i].Columns[b]
			if ca.OrdinalPos != cb.OrdinalPos {
				return ca.OrdinalPos < cb.OrdinalPos
			}
			return compareCI(ca.Name, cb.Name) < 0
		})
	}
	sort.Slice(p.Objects, func(i, j int) bool {
		a, b := p.Objects[i], p.Objects[j]
		if c := compareCI(a.SchemaName, b.SchemaName); c != 0 {
			return c < 0
		}
		if c := compareCI(a.Name, b.Name); c != 0 {
			return c < 0
		}
		return compareCI(a.ObjectType, b.ObjectType) < 0
	})

	if p.ForeignKeys == nil {
		p.ForeignKeys = make([]BaselineForeignKey, 0)
	}
	sort.Slice(p.ForeignKeys, func(i, j int) bool {
		a, b := p.ForeignKeys[i], p.ForeignKeys[j]
		for _, pair := range [][2]string{
			{a.SrcSchema, b.SrcSchema},
			{a.SrcTable, b.SrcTable},
			{a.SrcColumn, b.SrcColumn},
			{a.DstSchema, b.DstSchema},
			{a.DstTable, b.DstTable},
			{a.DstColumn, b.DstColumn},
			{a.ConstraintName, b.ConstraintName},
		} {
			if c := compareCI(pair[0], pair[1]); c != 0 {
				return c < 0
			}
		}
		return false
	})

	if p.Routines == nil {
		p.Routines = make([]BaselineRoutine, 0)
	}
	sort.Slice(p.Routines, func(i, j int) bool {
		a, b := p.Routines[i], p.Routines[j]
		if c := compareCI(a.SchemaName, b.SchemaName); c != 0 {
			return c < 0
		}
		if c := compareCI(a.Name, b.Name); c != 0 {
			return c < 0
		}
		if c := compareCI(a.RoutineType, b.RoutineType); c != 0 {
			return c < 0
		}
		if c := compareCI(a.Signature, b.Signature); c != 0 {
			return c < 0
		}
		return a.Definition < b.Definition
	})

	if p.Permissions == nil {
		p.Permissions = make([]BaselinePermission, 0)
	}
	sort.Slice(p.Permissions, func(i, j int) bool {
		a, b := p.Permissions[i], p.Permissions[j]
		for _, pair := range [][2]string{
			{a.PrincipalName, b.PrincipalName},
			{a.ScopeType, b.ScopeType},
			{a.ObjectName, b.ObjectName},
			{a.PermissionName, b.PermissionName},
			{a.State, b.State},
		} {
			if c := compareCI(pair[0], pair[1]); c != 0 {
				return c < 0
			}
		}
		return false
	})

	if p.RoleMemberships == nil {
		p.RoleMemberships = make([]BaselineRoleMembership, 0)
	}
	sort.Slice(p.RoleMemberships, func(i, j int) bool {
		a, b := p.RoleMemberships[i], p.RoleMemberships[j]
		if c := compareCI(a.Scope, b.Scope); c != 0 {
			return c < 0
		}
		if c := compareCI(a.MemberName, b.MemberName); c != 0 {
			return c < 0
		}
		return compareCI(a.RoleName, b.RoleName) < 0
	})

	if p.Annotations == nil {
		p.Annotations = make([]BaselineAnnotation, 0)
	}
	sort.Slice(p.Annotations, func(i, j int) bool {
		a, b := p.Annotations[i], p.Annotations[j]
		if c := compareCI(a.TargetKind, b.TargetKind); c != 0 {
			return c < 0
		}
		return compareCI(a.TargetKey, b.TargetKey) < 0
	})
}

// ComputeBaselineSummary derives aggregate counts from a canonicalized payload.
func ComputeBaselineSummary(p BaselinePayload, uncompressedBytes int) BaselineSummary {
	var summary BaselineSummary
	summary.UncompressedBytes = uncompressedBytes
	for _, obj := range p.Objects {
		if strings.Contains(strings.ToLower(strings.TrimSpace(obj.ObjectType)), "view") {
			summary.Views++
		} else {
			summary.Tables++
		}
		summary.Columns += len(obj.Columns)
	}
	summary.ForeignKeys = len(p.ForeignKeys)
	summary.Routines = len(p.Routines)
	summary.Permissions = len(p.Permissions)
	summary.RoleMemberships = len(p.RoleMemberships)
	summary.Annotations = len(p.Annotations)
	return summary
}

type baselineSchemaDigest struct {
	Objects         []BaselineObject         `json:"objects"`
	ForeignKeys     []BaselineForeignKey     `json:"foreign_keys"`
	Routines        []BaselineRoutine        `json:"routines"`
	Permissions     []BaselinePermission     `json:"permissions"`
	RoleMemberships []BaselineRoleMembership `json:"role_memberships"`
}

// ComputeBaselineSchemaHash computes a deterministic SHA-256 over the structural schema,
// routines, FKs, and permissions, excluding volatile metadata (timestamps, row counts, server/DB names, notes)
// so structurally identical databases (e.g., DESA vs. PROD) produce the exact same hash.
func ComputeBaselineSchemaHash(p BaselinePayload) (string, error) {
	CanonicalizeBaselinePayload(&p)
	objs := make([]BaselineObject, len(p.Objects))
	for i, obj := range p.Objects {
		obj.RowEstimate = 0
		objs[i] = obj
	}
	digest := baselineSchemaDigest{
		Objects:         objs,
		ForeignKeys:     p.ForeignKeys,
		Routines:        p.Routines,
		Permissions:     p.Permissions,
		RoleMemberships: p.RoleMemberships,
	}
	raw, err := json.Marshal(digest)
	if err != nil {
		return "", fmt.Errorf("marshal baseline schema digest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func encodeBaselinePayload(vault *secrets.Vault, p BaselinePayload) (encText string, gzBytes int, uncompressedBytes int, contentHash string, err error) {
	CanonicalizeBaselinePayload(&p)
	rawJSON, err := json.Marshal(p)
	if err != nil {
		return "", 0, 0, "", fmt.Errorf("marshal baseline payload: %w", err)
	}
	sum := sha256.Sum256(rawJSON)
	contentHash = hex.EncodeToString(sum[:])
	uncompressedBytes = len(rawJSON)

	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if err != nil {
		return "", 0, 0, "", fmt.Errorf("create gzip writer: %w", err)
	}
	gz.ModTime = time.Unix(0, 0)
	if _, err := gz.Write(rawJSON); err != nil {
		_ = gz.Close()
		return "", 0, 0, "", fmt.Errorf("gzip baseline payload: %w", err)
	}
	if err := gz.Close(); err != nil {
		return "", 0, 0, "", fmt.Errorf("close gzip baseline payload: %w", err)
	}

	compressed := buf.Bytes()
	gzBytes = len(compressed)

	if vault != nil {
		encText, err = vault.Encrypt(string(compressed))
		if err != nil {
			return "", 0, 0, "", fmt.Errorf("encrypt baseline payload: %w", err)
		}
		return encText, gzBytes, uncompressedBytes, contentHash, nil
	}
	encText = rawGzipPrefix + base64.StdEncoding.EncodeToString(compressed)
	return encText, gzBytes, uncompressedBytes, contentHash, nil
}

func decodeBaselinePayload(vault *secrets.Vault, encText string) (BaselinePayload, error) {
	if encText == "" {
		return BaselinePayload{}, errors.New("empty baseline payload")
	}

	var compressed []byte
	if strings.HasPrefix(encText, rawGzipPrefix) {
		var err error
		compressed, err = base64.StdEncoding.DecodeString(strings.TrimPrefix(encText, rawGzipPrefix))
		if err != nil {
			return BaselinePayload{}, fmt.Errorf("decode raw gzip baseline: %w", err)
		}
	} else {
		if vault == nil {
			return BaselinePayload{}, errors.New("vault is required to decrypt baseline payload")
		}
		plain, err := vault.Decrypt(encText)
		if err != nil {
			return BaselinePayload{}, fmt.Errorf("decrypt baseline payload: %w", err)
		}
		compressed = []byte(plain)
	}

	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return BaselinePayload{}, fmt.Errorf("open gzip baseline payload: %w", err)
	}
	defer gz.Close()

	limited := io.LimitReader(gz, maxBaselineDecompressedBytes+1)
	rawJSON, err := io.ReadAll(limited)
	if err != nil {
		return BaselinePayload{}, fmt.Errorf("read gzip baseline payload: %w", err)
	}
	if len(rawJSON) > maxBaselineDecompressedBytes {
		return BaselinePayload{}, fmt.Errorf("baseline payload exceeds safety limit (%d bytes)", maxBaselineDecompressedBytes)
	}

	var payload BaselinePayload
	if err := json.Unmarshal(rawJSON, &payload); err != nil {
		return BaselinePayload{}, fmt.Errorf("unmarshal baseline payload: %w", err)
	}
	CanonicalizeBaselinePayload(&payload)
	return payload, nil
}

// CreateBaseline stores an immutable, gzip-compressed, vault-encrypted database metadata baseline.
func (s *Store) CreateBaseline(ctx context.Context, rec BaselineRecord, payload BaselinePayload) (BaselineRecord, error) {
	rec.ServerName = strings.TrimSpace(rec.ServerName)
	rec.DatabaseName = strings.TrimSpace(rec.DatabaseName)
	rec.Label = strings.TrimSpace(rec.Label)
	if rec.ServerName == "" {
		return BaselineRecord{}, errors.New("baseline server_name is required")
	}
	if rec.DatabaseName == "" {
		return BaselineRecord{}, errors.New("baseline database_name is required")
	}
	if rec.Label == "" {
		return BaselineRecord{}, errors.New("baseline label is required")
	}
	if rec.ID == "" {
		rec.ID = uuid.NewString()
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = nowUTC()
	}
	rec.Category = NormalizeBaselineCategory(rec.Category)
	if payload.CapturedAt == "" {
		payload.CapturedAt = rec.CreatedAt
	}
	if payload.ServerName == "" {
		payload.ServerName = rec.ServerName
	}
	if payload.Engine == "" {
		payload.Engine = rec.Engine
	}
	if payload.DatabaseName == "" {
		payload.DatabaseName = rec.DatabaseName
	}

	CanonicalizeBaselinePayload(&payload)
	schemaHash, err := ComputeBaselineSchemaHash(payload)
	if err != nil {
		return BaselineRecord{}, err
	}
	defer s.lockWrite()()
	payloadEnc, gzBytes, uncompressedBytes, contentHash, err := encodeBaselinePayload(s.vault, payload)
	if err != nil {
		return BaselineRecord{}, err
	}
	summary := ComputeBaselineSummary(payload, uncompressedBytes)
	summaryJSONBytes, err := json.Marshal(summary)
	if err != nil {
		return BaselineRecord{}, fmt.Errorf("marshal baseline summary: %w", err)
	}

	plainNotes := rec.Notes
	encNotes := plainNotes
	if s.vault != nil {
		if err := encryptStrings(s.vault, &encNotes); err != nil {
			return BaselineRecord{}, fmt.Errorf("encrypt baseline notes: %w", err)
		}
	}

	rec.SchemaHash = schemaHash
	rec.ContentHash = contentHash
	rec.PayloadBytes = gzBytes
	rec.Summary = summary

	_, err = s.exec().ExecContext(ctx, `
		INSERT INTO db_baselines (
			id, server_id, database_id, server_name, engine, database_name,
			label, category, notes, created_at, schema_hash, content_hash,
			payload_bytes, summary_json, payload_enc
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, nullStr(rec.ServerID), nullStr(rec.DatabaseID), rec.ServerName, string(rec.Engine), rec.DatabaseName,
		rec.Label, rec.Category, encNotes, rec.CreatedAt, rec.SchemaHash, rec.ContentHash,
		rec.PayloadBytes, string(summaryJSONBytes), payloadEnc,
	)
	if err != nil {
		return BaselineRecord{}, fmt.Errorf("insert baseline: %w", err)
	}
	rec.Notes = plainNotes
	return rec, nil
}

func parseBaselineDateBound(raw string, endOfDay bool) (string, bool, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", false, nil
	}
	if len(v) == len("2006-01-02") {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			if endOfDay {
				return t.AddDate(0, 0, 1).UTC().Format("2006-01-02") + "T00:00:00Z", true, nil
			}
			return t.UTC().Format("2006-01-02") + "T00:00:00Z", false, nil
		}
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return t.UTC().Format(time.RFC3339Nano), false, nil
	}
	return "", false, fmt.Errorf("invalid date filter %q (expected YYYY-MM-DD or RFC3339)", v)
}

// ListBaselines returns lightweight metadata for saved baselines without reading or decrypting payloads.
func (s *Store) ListBaselines(ctx context.Context, filter BaselineFilter) ([]BaselineRecord, error) {
	where := make([]string, 0, 7)
	args := make([]any, 0, 10)

	if v := strings.TrimSpace(filter.ServerID); v != "" {
		where = append(where, "server_id = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.DatabaseID); v != "" {
		where = append(where, "database_id = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.DatabaseName); v != "" {
		where = append(where, "unicode_lower(database_name) = unicode_lower(?)")
		args = append(args, v)
	}
	if v := strings.TrimSpace(filter.Category); v != "" {
		where = append(where, "category = ?")
		args = append(args, NormalizeBaselineCategory(v))
	}
	if v := strings.TrimSpace(filter.Search); v != "" {
		pat := escapeLikePattern(v)
		where = append(where, `(unicode_lower(label) LIKE ? ESCAPE '\' OR unicode_lower(database_name) LIKE ? ESCAPE '\' OR unicode_lower(server_name) LIKE ? ESCAPE '\' OR unicode_lower(schema_hash) LIKE ? ESCAPE '\')`)
		args = append(args, pat, pat, pat, pat)
	}
	if fromBound, _, err := parseBaselineDateBound(filter.CreatedFrom, false); err != nil {
		return nil, fmt.Errorf("list baselines created_from: %w", err)
	} else if fromBound != "" {
		where = append(where, "julianday(created_at) >= julianday(?)")
		args = append(args, fromBound)
	}
	if toBound, exclusive, err := parseBaselineDateBound(filter.CreatedTo, true); err != nil {
		return nil, fmt.Errorf("list baselines created_to: %w", err)
	} else if toBound != "" {
		if exclusive {
			where = append(where, "julianday(created_at) < julianday(?)")
		} else {
			where = append(where, "julianday(created_at) <= julianday(?)")
		}
		args = append(args, toBound)
	}

	limit := filter.Limit
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query := `
		SELECT id, server_id, database_id, server_name, engine, database_name,
		       label, category, notes, created_at, schema_hash, content_hash,
		       payload_bytes, summary_json
		FROM db_baselines`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC, id DESC"
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, limit, offset)
	} else if offset > 0 {
		query += " LIMIT -1 OFFSET ?"
		args = append(args, offset)
	}

	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list baselines: %w", err)
	}
	defer rows.Close()

	out := make([]BaselineRecord, 0)
	for rows.Next() {
		rec, err := s.scanBaselineRecord(rows)
		if err != nil {
			return nil, fmt.Errorf("scan baseline record: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetBaseline retrieves a baseline's metadata and decrypts its full immutable historical payload.
func (s *Store) GetBaseline(ctx context.Context, id string) (BaselineDetail, error) {
	var rec BaselineRecord
	var serverID, databaseID sql.NullString
	var engine, summaryJSON, payloadEnc string

	err := s.exec().QueryRowContext(ctx, `
		SELECT id, server_id, database_id, server_name, engine, database_name,
		       label, category, notes, created_at, schema_hash, content_hash,
		       payload_bytes, summary_json, payload_enc
		FROM db_baselines WHERE id = ?`, id).Scan(
		&rec.ID, &serverID, &databaseID, &rec.ServerName, &engine, &rec.DatabaseName,
		&rec.Label, &rec.Category, &rec.Notes, &rec.CreatedAt, &rec.SchemaHash, &rec.ContentHash,
		&rec.PayloadBytes, &summaryJSON, &payloadEnc,
	)
	if err != nil {
		return BaselineDetail{}, fmt.Errorf("get baseline %s: %w", id, err)
	}

	rec.ServerID = serverID.String
	rec.DatabaseID = databaseID.String
	rec.Engine = EngineKind(engine)
	if s.vault != nil {
		if err := decryptStrings(s.vault, &rec.Notes); err != nil {
			return BaselineDetail{}, fmt.Errorf("decrypt baseline notes %s: %w", id, err)
		}
	}
	if summaryJSON != "" {
		_ = json.Unmarshal([]byte(summaryJSON), &rec.Summary)
	}

	payload, err := decodeBaselinePayload(s.vault, payloadEnc)
	if err != nil {
		return BaselineDetail{}, fmt.Errorf("decode baseline payload %s: %w", id, err)
	}
	return BaselineDetail{Baseline: rec, Payload: payload}, nil
}

// UpdateBaselineMeta updates ONLY label, category, and notes. The frozen payload and hashes are strictly immutable.
func (s *Store) UpdateBaselineMeta(ctx context.Context, id, label, category, notes string) (BaselineRecord, error) {
	id = strings.TrimSpace(id)
	label = strings.TrimSpace(label)
	if id == "" {
		return BaselineRecord{}, errors.New("baseline id is required")
	}
	if label == "" {
		return BaselineRecord{}, errors.New("baseline label is required")
	}
	normCategory := NormalizeBaselineCategory(category)

	defer s.lockWrite()()
	encNotes := notes
	if s.vault != nil {
		if err := encryptStrings(s.vault, &encNotes); err != nil {
			return BaselineRecord{}, fmt.Errorf("encrypt baseline notes: %w", err)
		}
	}

	res, err := s.exec().ExecContext(ctx, `
		UPDATE db_baselines
		SET label = ?, category = ?, notes = ?
		WHERE id = ?`,
		label, normCategory, encNotes, id,
	)
	if err != nil {
		return BaselineRecord{}, fmt.Errorf("update baseline meta: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return BaselineRecord{}, fmt.Errorf("update baseline meta rows affected: %w", err)
	}
	if affected == 0 {
		return BaselineRecord{}, fmt.Errorf("update baseline meta %s: %w", id, sql.ErrNoRows)
	}

	row := s.exec().QueryRowContext(ctx, `
		SELECT id, server_id, database_id, server_name, engine, database_name,
		       label, category, notes, created_at, schema_hash, content_hash,
		       payload_bytes, summary_json
		FROM db_baselines WHERE id = ?`, id)
	rec, err := s.scanBaselineRecord(row)
	if err != nil {
		return BaselineRecord{}, fmt.Errorf("reload updated baseline %s: %w", id, err)
	}
	return rec, nil
}

// DeleteBaseline removes a baseline record by ID.
func (s *Store) DeleteBaseline(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("baseline id is required")
	}
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM db_baselines WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete baseline: %w", err)
	}
	return nil
}

// HasBaselineWithContentHash reports whether a baseline with the given full payload SHA-256 already exists.
func (s *Store) HasBaselineWithContentHash(ctx context.Context, contentHash string) (bool, error) {
	contentHash = strings.TrimSpace(contentHash)
	if contentHash == "" {
		return false, nil
	}
	var exists int
	err := s.exec().QueryRowContext(ctx, `SELECT 1 FROM db_baselines WHERE content_hash = ? LIMIT 1`, contentHash).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check baseline content hash: %w", err)
	}
	return true, nil
}

func (s *Store) scanBaselineRecord(row rowScanner) (BaselineRecord, error) {
	var rec BaselineRecord
	var serverID, databaseID sql.NullString
	var engine, summaryJSON string
	if err := row.Scan(
		&rec.ID, &serverID, &databaseID, &rec.ServerName, &engine, &rec.DatabaseName,
		&rec.Label, &rec.Category, &rec.Notes, &rec.CreatedAt, &rec.SchemaHash, &rec.ContentHash,
		&rec.PayloadBytes, &summaryJSON,
	); err != nil {
		return BaselineRecord{}, err
	}
	rec.ServerID = serverID.String
	rec.DatabaseID = databaseID.String
	rec.Engine = EngineKind(engine)
	if s.vault != nil {
		if err := decryptStrings(s.vault, &rec.Notes); err != nil {
			return BaselineRecord{}, fmt.Errorf("decrypt baseline notes %s: %w", rec.ID, err)
		}
	}
	if summaryJSON != "" {
		_ = json.Unmarshal([]byte(summaryJSON), &rec.Summary)
	}
	return rec, nil
}
