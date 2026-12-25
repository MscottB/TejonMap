package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// ApplicationRecord represents a business application, platform, or service tracked in the workspace.
// Owner, RepoURL, and Notes are encrypted at rest in SQLite.
type ApplicationRecord struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Kind        string   `json:"kind"`
	Environment string   `json:"environment"`
	Criticality string   `json:"criticality"`
	Lifecycle   string   `json:"lifecycle"`
	Owner       string   `json:"owner"`
	RepoURL     string   `json:"repo_url"`
	Tags        []string `json:"tags"`
	Notes       string   `json:"notes"`
	AssetCount  int      `json:"asset_count"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// ApplicationAssetRecord links an application to a catalog or external asset using stable canonical keys.
// Notes is encrypted at rest in SQLite.
type ApplicationAssetRecord struct {
	ID            string `json:"id"`
	ApplicationID string `json:"application_id"`
	AssetKind     string `json:"asset_kind"` // server | database | object | routine | principal | external
	AssetKey      string `json:"asset_key"`
	DisplayName   string `json:"display_name"`
	UsageRole     string `json:"usage_role"` // uses | read | write | read_write | execute | owner | auth
	Notes         string `json:"notes"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// ApplicationFilter narrows ListApplications queries.
type ApplicationFilter struct {
	Kind        string `json:"kind,omitempty"`
	Environment string `json:"environment,omitempty"`
	Criticality string `json:"criticality,omitempty"`
	Lifecycle   string `json:"lifecycle,omitempty"`
	Tag         string `json:"tag,omitempty"`
	Search      string `json:"search,omitempty"`
}

// ApplicationBundleEntry groups an application and its mapped assets for portable .tejonmap export/import.
type ApplicationBundleEntry struct {
	Application ApplicationRecord        `json:"application"`
	Assets      []ApplicationAssetRecord `json:"assets"`
}

// NormalizeApplicationSlug produces a stable lowercase URL/merge slug from an application name.
func NormalizeApplicationSlug(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	prevDash := false
	writeDash := func() {
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	for _, r := range strings.ToLower(trimmed) {
		switch r {
		case '#':
			writeDash()
			b.WriteString("sharp")
			prevDash = false
			continue
		case '+':
			writeDash()
			b.WriteString("plus")
			prevDash = false
			continue
		}
		r = foldSimpleLatin(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else {
			writeDash()
		}
	}
	return strings.Trim(b.String(), "-")
}

func foldSimpleLatin(r rune) rune {
	switch r {
	case 'á', 'à', 'ä', 'â', 'ã':
		return 'a'
	case 'é', 'è', 'ë', 'ê':
		return 'e'
	case 'í', 'ì', 'ï', 'î':
		return 'i'
	case 'ó', 'ò', 'ö', 'ô', 'õ':
		return 'o'
	case 'ú', 'ù', 'ü', 'û':
		return 'u'
	case 'ñ':
		return 'n'
	case 'ç':
		return 'c'
	default:
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '-'
	}
}

// NormalizeApplicationKind maps unrecognized values to "application".
func NormalizeApplicationKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "platform", "service", "integration", "reporting", "other":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "application"
	}
}

// NormalizeApplicationEnvironment maps unrecognized values to "".
func NormalizeApplicationEnvironment(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "production", "staging", "development", "legacy", "shared":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

// NormalizeApplicationCriticality maps unrecognized values to "medium".
func NormalizeApplicationCriticality(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "critical", "high", "medium", "low":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "medium"
	}
}

// NormalizeApplicationLifecycle maps unrecognized values to "active".
func NormalizeApplicationLifecycle(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "active", "maintenance", "deprecated", "decommissioned", "planned":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "active"
	}
}

// NormalizeApplicationAssetKind validates and normalizes an application asset kind.
func NormalizeApplicationAssetKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "server", "database", "object", "routine", "principal", "external":
		return strings.ToLower(strings.TrimSpace(raw)), nil
	default:
		return "", fmt.Errorf("unsupported application asset_kind %q", raw)
	}
}

// NormalizeApplicationUsageRole maps unrecognized values to "uses".
func NormalizeApplicationUsageRole(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "uses", "read", "write", "read_write", "execute", "owner", "auth":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "uses"
	}
}

func cleanApplicationTags(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		k := strings.ToLower(trimmed)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func criticalitySortWeight(c string) int {
	switch strings.ToLower(strings.TrimSpace(c)) {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 4
	}
}

// SaveApplication creates or updates an application record, encrypting owner, repo_url, and notes.
func (s *Store) SaveApplication(ctx context.Context, rec ApplicationRecord) (ApplicationRecord, error) {
	rec.Name = strings.TrimSpace(rec.Name)
	if rec.Name == "" {
		return ApplicationRecord{}, errors.New("application name must not be empty")
	}
	slug := strings.TrimSpace(rec.Slug)
	if slug == "" {
		slug = NormalizeApplicationSlug(rec.Name)
	} else {
		slug = NormalizeApplicationSlug(slug)
	}
	if slug == "" {
		return ApplicationRecord{}, errors.New("application name must contain letters or digits")
	}
	rec.Slug = slug
	rec.Kind = NormalizeApplicationKind(rec.Kind)
	rec.Environment = NormalizeApplicationEnvironment(rec.Environment)
	rec.Criticality = NormalizeApplicationCriticality(rec.Criticality)
	rec.Lifecycle = NormalizeApplicationLifecycle(rec.Lifecycle)
	rec.Owner = strings.TrimSpace(rec.Owner)
	rec.RepoURL = strings.TrimSpace(rec.RepoURL)
	rec.Notes = strings.TrimSpace(rec.Notes)
	rec.Tags = cleanApplicationTags(rec.Tags)

	tagsBytes, err := json.Marshal(rec.Tags)
	if err != nil {
		return ApplicationRecord{}, fmt.Errorf("marshal application tags: %w", err)
	}

	now := nowUTC()
	if strings.TrimSpace(rec.UpdatedAt) == "" {
		rec.UpdatedAt = now
	}

	if err := s.withTx(ctx, "SaveApplication", func(tx sqlExecutor) error {
		ownerEnc, repoEnc, notesEnc := rec.Owner, rec.RepoURL, rec.Notes
		if err := encryptStrings(s.vault, &ownerEnc, &repoEnc, &notesEnc); err != nil {
			return fmt.Errorf("encrypt application metadata: %w", err)
		}
		var clashID, clashName string
		err := tx.QueryRowContext(ctx, `SELECT id, name FROM applications WHERE slug = ?`, rec.Slug).Scan(&clashID, &clashName)
		if err == nil && clashID != rec.ID {
			// G19.4: heal pre-N7 stale slugs (e.g. "C#" stored with slug "c") so a distinct app like "C" can be saved.
			canonClash := NormalizeApplicationSlug(clashName)
			if canonClash != "" && canonClash != rec.Slug {
				healedSlug := canonClash
				var takenID string
				if tErr := tx.QueryRowContext(ctx, `SELECT id FROM applications WHERE slug = ? AND id <> ?`, healedSlug, clashID).Scan(&takenID); tErr == nil {
					shortID := clashID
					if len(shortID) > 8 {
						shortID = shortID[:8]
					}
					healedSlug = canonClash + "-" + shortID
				}
				if _, uErr := tx.ExecContext(ctx, `UPDATE applications SET slug = ? WHERE id = ?`, healedSlug, clashID); uErr != nil {
					return fmt.Errorf("heal legacy application slug: %w", uErr)
				}
			} else {
				return fmt.Errorf("application %q already exists", rec.Name)
			}
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check application slug: %w", err)
		}
		err = tx.QueryRowContext(ctx, `SELECT id FROM applications WHERE LOWER(TRIM(name)) = LOWER(TRIM(?)) LIMIT 1`, rec.Name).Scan(&clashID)
		if err == nil && clashID != rec.ID {
			return fmt.Errorf("application %q already exists", rec.Name)
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check application name: %w", err)
		}

		if strings.TrimSpace(rec.ID) == "" {
			rec.ID = uuid.NewString()
			if strings.TrimSpace(rec.CreatedAt) == "" {
				rec.CreatedAt = now
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO applications (
					id, name, slug, kind, environment, criticality, lifecycle,
					owner, repo_url, tags_json, notes, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				rec.ID, rec.Name, rec.Slug, rec.Kind, rec.Environment, rec.Criticality, rec.Lifecycle,
				ownerEnc, repoEnc, string(tagsBytes), notesEnc, rec.CreatedAt, rec.UpdatedAt,
			); err != nil {
				return fmt.Errorf("insert application: %w", err)
			}
			rec.AssetCount = 0
			return nil
		}

		var existingCreatedAt string
		err = tx.QueryRowContext(ctx, `SELECT created_at FROM applications WHERE id = ?`, rec.ID).Scan(&existingCreatedAt)
		switch {
		case err == nil:
			rec.CreatedAt = existingCreatedAt
			if _, err := tx.ExecContext(ctx, `
				UPDATE applications
				SET name = ?, slug = ?, kind = ?, environment = ?, criticality = ?, lifecycle = ?,
				    owner = ?, repo_url = ?, tags_json = ?, notes = ?, updated_at = ?
				WHERE id = ?`,
				rec.Name, rec.Slug, rec.Kind, rec.Environment, rec.Criticality, rec.Lifecycle,
				ownerEnc, repoEnc, string(tagsBytes), notesEnc, rec.UpdatedAt, rec.ID,
			); err != nil {
				return fmt.Errorf("update application: %w", err)
			}
			_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM application_assets WHERE application_id = ?`, rec.ID).Scan(&rec.AssetCount)
		case errors.Is(err, sql.ErrNoRows):
			if strings.TrimSpace(rec.CreatedAt) == "" {
				rec.CreatedAt = now
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO applications (
					id, name, slug, kind, environment, criticality, lifecycle,
					owner, repo_url, tags_json, notes, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				rec.ID, rec.Name, rec.Slug, rec.Kind, rec.Environment, rec.Criticality, rec.Lifecycle,
				ownerEnc, repoEnc, string(tagsBytes), notesEnc, rec.CreatedAt, rec.UpdatedAt,
			); err != nil {
				return fmt.Errorf("insert application with preset id: %w", err)
			}
			rec.AssetCount = 0
		default:
			return fmt.Errorf("lookup application %s: %w", rec.ID, err)
		}
		return nil
	}); err != nil {
		return ApplicationRecord{}, err
	}
	return rec, nil
}

func (s *Store) scanApplicationRow(scanner interface{ Scan(dest ...any) error }) (ApplicationRecord, error) {
	var rec ApplicationRecord
	var tagsJSON string
	if err := scanner.Scan(
		&rec.ID, &rec.Name, &rec.Slug, &rec.Kind, &rec.Environment, &rec.Criticality, &rec.Lifecycle,
		&rec.Owner, &rec.RepoURL, &tagsJSON, &rec.Notes, &rec.CreatedAt, &rec.UpdatedAt, &rec.AssetCount,
	); err != nil {
		return ApplicationRecord{}, err
	}
	if err := decryptStrings(s.vault, &rec.Owner, &rec.RepoURL, &rec.Notes); err != nil {
		return ApplicationRecord{}, fmt.Errorf("decrypt application %s: %w", rec.ID, err)
	}
	if strings.TrimSpace(tagsJSON) != "" {
		_ = json.Unmarshal([]byte(tagsJSON), &rec.Tags)
	}
	if rec.Tags == nil {
		rec.Tags = []string{}
	}
	return rec, nil
}

const selectApplicationWithCountSQL = `
SELECT a.id, a.name, a.slug, a.kind, a.environment, a.criticality, a.lifecycle,
       a.owner, a.repo_url, a.tags_json, a.notes, a.created_at, a.updated_at,
       (SELECT COUNT(*) FROM application_assets aa WHERE aa.application_id = a.id) AS asset_count
FROM applications a`

// GetApplication fetches a single decrypted application by ID.
func (s *Store) GetApplication(ctx context.Context, id string) (ApplicationRecord, error) {
	if strings.TrimSpace(id) == "" {
		return ApplicationRecord{}, errors.New("application id must not be empty")
	}
	row := s.exec().QueryRowContext(ctx, selectApplicationWithCountSQL+` WHERE a.id = ?`, strings.TrimSpace(id))
	rec, err := s.scanApplicationRow(row)
	if err != nil {
		return ApplicationRecord{}, err
	}
	return rec, nil
}

// GetApplicationBySlug fetches a single decrypted application by normalized slug.
func (s *Store) GetApplicationBySlug(ctx context.Context, slug string) (ApplicationRecord, bool, error) {
	norm := NormalizeApplicationSlug(slug)
	if norm == "" {
		return ApplicationRecord{}, false, nil
	}
	row := s.exec().QueryRowContext(ctx, selectApplicationWithCountSQL+` WHERE a.slug = ?`, norm)
	rec, err := s.scanApplicationRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ApplicationRecord{}, false, nil
	}
	if err != nil {
		return ApplicationRecord{}, false, fmt.Errorf("get application by slug: %w", err)
	}
	return rec, true, nil
}

// FindApplicationMatch matches by case-insensitive trimmed name first, then canonical slug
// so pre-N7 legacy slugs (e.g. "C#" stored as "c") match "C#" without hijacking "C".
func (s *Store) FindApplicationMatch(ctx context.Context, name, slug string) (ApplicationRecord, bool, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		row := s.exec().QueryRowContext(ctx, selectApplicationWithCountSQL+` WHERE LOWER(TRIM(a.name)) = LOWER(TRIM(?)) LIMIT 1`, trimmed)
		rec, err := s.scanApplicationRow(row)
		if err == nil {
			return rec, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ApplicationRecord{}, false, fmt.Errorf("find application by name: %w", err)
		}
	}
	normQuery := NormalizeApplicationSlug(slug)
	if normQuery == "" {
		return ApplicationRecord{}, false, nil
	}
	rec, found, err := s.GetApplicationBySlug(ctx, normQuery)
	if err != nil || !found {
		return ApplicationRecord{}, false, err
	}
	if NormalizeApplicationSlug(rec.Name) != normQuery {
		return ApplicationRecord{}, false, nil
	}
	return rec, true, nil
}

// ListApplications returns decrypted applications matching filter, sorted by criticality then name.
func (s *Store) ListApplications(ctx context.Context, filter ApplicationFilter) ([]ApplicationRecord, error) {
	rows, err := s.exec().QueryContext(ctx, selectApplicationWithCountSQL+` ORDER BY lower(a.name) ASC, a.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list applications: %w", err)
	}
	defer rows.Close()

	kindFilter := strings.ToLower(strings.TrimSpace(filter.Kind))
	envFilter := strings.ToLower(strings.TrimSpace(filter.Environment))
	critFilter := strings.ToLower(strings.TrimSpace(filter.Criticality))
	lifeFilter := strings.ToLower(strings.TrimSpace(filter.Lifecycle))
	tagFilter := strings.ToLower(strings.TrimSpace(filter.Tag))
	searchNeedle := strings.ToLower(strings.TrimSpace(filter.Search))

	out := make([]ApplicationRecord, 0)
	for rows.Next() {
		rec, err := s.scanApplicationRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan application: %w", err)
		}
		if kindFilter != "" && strings.ToLower(rec.Kind) != kindFilter {
			continue
		}
		if envFilter != "" && strings.ToLower(rec.Environment) != envFilter {
			continue
		}
		if critFilter != "" && strings.ToLower(rec.Criticality) != critFilter {
			continue
		}
		if lifeFilter != "" && strings.ToLower(rec.Lifecycle) != lifeFilter {
			continue
		}
		if tagFilter != "" {
			matchedTag := false
			for _, tg := range rec.Tags {
				if strings.EqualFold(tg, tagFilter) {
					matchedTag = true
					break
				}
			}
			if !matchedTag {
				continue
			}
		}
		if searchNeedle != "" {
			haystack := strings.ToLower(rec.Name + " " + rec.Owner + " " + rec.Notes + " " + strings.Join(rec.Tags, " "))
			if !strings.Contains(haystack, searchNeedle) {
				continue
			}
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(out, func(i, j int) bool {
		wi, wj := criticalitySortWeight(out[i].Criticality), criticalitySortWeight(out[j].Criticality)
		if wi != wj {
			return wi < wj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// DeleteApplication removes an application and cascades deletion to its application_assets rows.
func (s *Store) DeleteApplication(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("application id must not be empty")
	}
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM applications WHERE id = ?`, strings.TrimSpace(id)); err != nil {
		return fmt.Errorf("delete application: %w", err)
	}
	return nil
}

func upsertApplicationAssetTx(ctx context.Context, tx sqlExecutor, vault *Store, rec ApplicationAssetRecord, createOnly bool) (ApplicationAssetRecord, error) {
	rec.ApplicationID = strings.TrimSpace(rec.ApplicationID)
	if rec.ApplicationID == "" {
		return ApplicationAssetRecord{}, errors.New("application_id must not be empty")
	}
	kind, err := NormalizeApplicationAssetKind(rec.AssetKind)
	if err != nil {
		return ApplicationAssetRecord{}, err
	}
	rec.AssetKind = kind
	rec.AssetKey = strings.TrimSpace(rec.AssetKey)
	if rec.AssetKey == "" {
		return ApplicationAssetRecord{}, errors.New("asset_key must not be empty")
	}
	rec.DisplayName = strings.TrimSpace(rec.DisplayName)
	if rec.DisplayName == "" {
		rec.DisplayName = rec.AssetKey
	}
	rec.UsageRole = NormalizeApplicationUsageRole(rec.UsageRole)
	rec.Notes = strings.TrimSpace(rec.Notes)

	now := nowUTC()
	if strings.TrimSpace(rec.UpdatedAt) == "" {
		rec.UpdatedAt = now
	}
	notesEnc := rec.Notes
	if err := encryptStrings(vault.vault, &notesEnc); err != nil {
		return ApplicationAssetRecord{}, fmt.Errorf("encrypt application asset notes: %w", err)
	}

	var existing ApplicationAssetRecord
	err = tx.QueryRowContext(ctx, `
		SELECT id, application_id, asset_kind, asset_key, display_name, usage_role, notes, created_at, updated_at
		FROM application_assets
		WHERE application_id = ? AND asset_kind = ? AND asset_key = ?`,
		rec.ApplicationID, rec.AssetKind, rec.AssetKey,
	).Scan(
		&existing.ID, &existing.ApplicationID, &existing.AssetKind, &existing.AssetKey,
		&existing.DisplayName, &existing.UsageRole, &existing.Notes, &existing.CreatedAt, &existing.UpdatedAt,
	)
	switch {
	case err == nil:
		if createOnly {
			if decErr := decryptStrings(vault.vault, &existing.Notes); decErr != nil {
				return ApplicationAssetRecord{}, fmt.Errorf("decrypt existing application asset %s: %w", existing.ID, decErr)
			}
			return existing, nil
		}
		rec.ID = existing.ID
		rec.CreatedAt = existing.CreatedAt
		if _, err := tx.ExecContext(ctx, `
			UPDATE application_assets
			SET display_name = ?, usage_role = ?, notes = ?, updated_at = ?
			WHERE id = ?`,
			rec.DisplayName, rec.UsageRole, notesEnc, rec.UpdatedAt, rec.ID,
		); err != nil {
			return ApplicationAssetRecord{}, fmt.Errorf("update application asset: %w", err)
		}
	case errors.Is(err, sql.ErrNoRows):
		if strings.TrimSpace(rec.ID) == "" {
			rec.ID = uuid.NewString()
		}
		if strings.TrimSpace(rec.CreatedAt) == "" {
			rec.CreatedAt = now
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO application_assets (
				id, application_id, asset_kind, asset_key, display_name, usage_role, notes, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.ApplicationID, rec.AssetKind, rec.AssetKey, rec.DisplayName, rec.UsageRole, notesEnc, rec.CreatedAt, rec.UpdatedAt,
		); err != nil {
			return ApplicationAssetRecord{}, fmt.Errorf("insert application asset: %w", err)
		}
	default:
		return ApplicationAssetRecord{}, fmt.Errorf("lookup application asset: %w", err)
	}
	return rec, nil
}

// UpsertApplicationAsset links or updates a single asset on an application.
func (s *Store) UpsertApplicationAsset(ctx context.Context, rec ApplicationAssetRecord) (ApplicationAssetRecord, error) {
	var saved ApplicationAssetRecord
	err := s.withTx(ctx, "UpsertApplicationAsset", func(tx sqlExecutor) error {
		var txErr error
		saved, txErr = upsertApplicationAssetTx(ctx, tx, s, rec, false)
		return txErr
	})
	if err != nil {
		return ApplicationAssetRecord{}, err
	}
	return saved, nil
}

// EnsureApplicationAsset creates a link only if it does not already exist, preserving existing role/name/notes.
func (s *Store) EnsureApplicationAsset(ctx context.Context, rec ApplicationAssetRecord) (ApplicationAssetRecord, error) {
	var saved ApplicationAssetRecord
	err := s.withTx(ctx, "EnsureApplicationAsset", func(tx sqlExecutor) error {
		var txErr error
		saved, txErr = upsertApplicationAssetTx(ctx, tx, s, rec, true)
		return txErr
	})
	if err != nil {
		return ApplicationAssetRecord{}, err
	}
	return saved, nil
}

// UpsertApplicationAssetsBatch atomically links or updates multiple assets on one application.
func (s *Store) UpsertApplicationAssetsBatch(ctx context.Context, appID string, items []ApplicationAssetRecord) ([]ApplicationAssetRecord, error) {
	return s.upsertApplicationAssetsBatchMode(ctx, appID, items, false)
}

// EnsureApplicationAssetsBatch atomically creates missing asset links without modifying existing links.
func (s *Store) EnsureApplicationAssetsBatch(ctx context.Context, appID string, items []ApplicationAssetRecord) ([]ApplicationAssetRecord, error) {
	return s.upsertApplicationAssetsBatchMode(ctx, appID, items, true)
}

func (s *Store) upsertApplicationAssetsBatchMode(ctx context.Context, appID string, items []ApplicationAssetRecord, createOnly bool) ([]ApplicationAssetRecord, error) {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return nil, errors.New("application_id must not be empty")
	}
	saved := make([]ApplicationAssetRecord, 0, len(items))
	if err := s.withTx(ctx, "UpsertApplicationAssetsBatch", func(tx sqlExecutor) error {
		for _, item := range items {
			item.ApplicationID = appID
			rec, err := upsertApplicationAssetTx(ctx, tx, s, item, createOnly)
			if err != nil {
				return err
			}
			saved = append(saved, rec)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return saved, nil
}

// ListApplicationAssets lists assets for one application (or all applications when appID is empty).
func (s *Store) ListApplicationAssets(ctx context.Context, appID string) ([]ApplicationAssetRecord, error) {
	query := `
		SELECT id, application_id, asset_kind, asset_key, display_name, usage_role, notes, created_at, updated_at
		FROM application_assets`
	var args []any
	if trimmed := strings.TrimSpace(appID); trimmed != "" {
		query += ` WHERE application_id = ?`
		args = append(args, trimmed)
	}
	query += ` ORDER BY asset_kind ASC, lower(display_name) ASC, id ASC`

	rows, err := s.exec().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list application assets: %w", err)
	}
	defer rows.Close()

	out := make([]ApplicationAssetRecord, 0)
	for rows.Next() {
		var rec ApplicationAssetRecord
		if err := rows.Scan(
			&rec.ID, &rec.ApplicationID, &rec.AssetKind, &rec.AssetKey, &rec.DisplayName,
			&rec.UsageRole, &rec.Notes, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan application asset: %w", err)
		}
		if err := decryptStrings(s.vault, &rec.Notes); err != nil {
			return nil, fmt.Errorf("decrypt application asset %s: %w", rec.ID, err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeleteApplicationAsset unlinks one asset from its application.
func (s *Store) DeleteApplicationAsset(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("application asset id must not be empty")
	}
	if _, err := s.exec().ExecContext(ctx, `DELETE FROM application_assets WHERE id = ?`, strings.TrimSpace(id)); err != nil {
		return fmt.Errorf("delete application asset: %w", err)
	}
	return nil
}

// DeleteApplicationAssetByKey unlinks one asset from an application by its canonical (asset_kind, asset_key).
func (s *Store) DeleteApplicationAssetByKey(ctx context.Context, appID, assetKind, assetKey string) error {
	appID = strings.TrimSpace(appID)
	if appID == "" {
		return errors.New("application_id must not be empty")
	}
	kind, err := NormalizeApplicationAssetKind(assetKind)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(assetKey)
	if key == "" {
		return errors.New("asset_key must not be empty")
	}
	if _, err := s.exec().ExecContext(ctx, `
		DELETE FROM application_assets
		WHERE application_id = ? AND asset_kind = ? AND lower(asset_key) = lower(?)`,
		appID, kind, key,
	); err != nil {
		return fmt.Errorf("delete application asset by key: %w", err)
	}
	return nil
}

// ListApplicationsForAsset returns all applications referencing the exact (asset_kind, asset_key).
func (s *Store) ListApplicationsForAsset(ctx context.Context, assetKind, assetKey string) ([]ApplicationRecord, error) {
	kind, err := NormalizeApplicationAssetKind(assetKind)
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(assetKey)
	if key == "" {
		return []ApplicationRecord{}, nil
	}
	rows, err := s.exec().QueryContext(ctx, selectApplicationWithCountSQL+`
		INNER JOIN application_assets filter_aa ON filter_aa.application_id = a.id
		WHERE filter_aa.asset_kind = ? AND lower(filter_aa.asset_key) = lower(?)
		ORDER BY lower(a.name) ASC`,
		kind, key,
	)
	if err != nil {
		return nil, fmt.Errorf("list applications for asset: %w", err)
	}
	defer rows.Close()

	out := make([]ApplicationRecord, 0)
	for rows.Next() {
		rec, err := s.scanApplicationRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan application for asset: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}
