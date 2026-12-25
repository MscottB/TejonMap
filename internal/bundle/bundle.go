package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

// SchemaVersion is the current versioned .tejonmap binary package envelope schema.
const SchemaVersion = 2

// ConflictPolicy controls how ApplyImport resolves downgrade conflicts.
type ConflictPolicy string

const (
	ConflictRejectDowngrade ConflictPolicy = "reject_downgrade"
	ConflictKeepNewer       ConflictPolicy = "keep_newer"
	ConflictForceOverwrite  ConflictPolicy = "force_overwrite"
)

// AnnotationStrategy controls how conflicting human-authored Bitácora notes are merged.
type AnnotationStrategy string

const (
	AnnotationStrategyCombine   AnnotationStrategy = "combine"
	AnnotationStrategyKeepNewer AnnotationStrategy = "keep_newer"
	AnnotationStrategyOverwrite AnnotationStrategy = "overwrite"
)

// BundleDataset contains the local catalog, annotations, bookmarks, and saved queries to export
// into an encrypted .tejonmap package.
type BundleDataset struct {
	BundleID       string
	ExportedAt     string
	Servers        []storage.ServerRecord
	Databases      []storage.DatabaseRecord
	Principals     []storage.PrincipalRecord
	Objects        []storage.DBObjectRecord
	Columns        []storage.ColumnRecord
	ForeignKeys    []storage.ForeignKeyRecord
	Routines       []storage.RoutineRecord
	Links          []storage.ExternalLinkRecord
	Refs           []storage.CodeReferenceRecord
	ManualLinks    []storage.ManualLinkRecord
	Presets        []storage.ContextPresetRecord
	Annotations    []storage.AnnotationRecord
	Dependencies   []storage.CatalogDependencyRecord
	Bookmarks      []storage.CatalogBookmarkRecord
	SavedQueries   []storage.SavedQueryRecord
	Baselines      []storage.BaselineDetail
	Applications   []storage.ApplicationBundleEntry
	ScanTimestamps map[string]string
}

// ExportOptions configures bundle authorship, host anonymization, and mandatory encryption passphrase.
type ExportOptions struct {
	ExportedBy     string
	Passphrase     string
	AnonymizeHosts bool
}

// BundlePayload holds the sanitized, portable catalog and annotation records.
type BundlePayload struct {
	AnonymizedHosts bool                              `json:"anonymized_hosts,omitempty"`
	Servers         []storage.ServerRecord            `json:"servers"`
	Databases       []storage.DatabaseRecord          `json:"databases"`
	Objects         []storage.DBObjectRecord          `json:"objects"`
	Columns         []storage.ColumnRecord            `json:"columns"`
	ForeignKeys     []storage.ForeignKeyRecord        `json:"foreign_keys"`
	Routines        []storage.RoutineRecord           `json:"routines"`
	Links           []storage.ExternalLinkRecord      `json:"links"`
	Refs            []storage.CodeReferenceRecord     `json:"refs"`
	ManualLinks     []storage.ManualLinkRecord        `json:"manual_links"`
	Presets         []storage.ContextPresetRecord     `json:"presets"`
	Annotations     []storage.AnnotationRecord        `json:"annotations"`
	Dependencies    []storage.CatalogDependencyRecord `json:"dependencies,omitempty"`
	Bookmarks       []storage.CatalogBookmarkRecord   `json:"bookmarks,omitempty"`
	SavedQueries    []storage.SavedQueryRecord        `json:"saved_queries,omitempty"`
	Baselines       []storage.BaselineDetail          `json:"baselines,omitempty"`
	Applications    []storage.ApplicationBundleEntry  `json:"applications,omitempty"`
	ScanTimestamps  map[string]string                 `json:"scan_timestamps"`
}

// Bundle is the internal JSON envelope encrypted inside every .tejonmap package.
type Bundle struct {
	SchemaVersion int            `json:"schema_version"`
	BundleID      string         `json:"bundle_id"`
	ExportedAt    string         `json:"exported_at"`
	ExportedBy    string         `json:"exported_by"`
	ContentSHA256 string         `json:"content_sha256"`
	Payload       *BundlePayload `json:"payload"`
}

// DiffSummary summarizes additions and updates that a merge import will apply.
type DiffSummary struct {
	ServersAdded        int `json:"servers_added"`
	ServersUpdated      int `json:"servers_updated"`
	ObjectsAdded        int `json:"objects_added"`
	ObjectsUpdated      int `json:"objects_updated"`
	RoutinesAdded       int `json:"routines_added"`
	RoutinesUpdated     int `json:"routines_updated"`
	AnnotationsAdded    int `json:"annotations_added"`
	AnnotationsUpdated  int `json:"annotations_updated"`
	ManualLinksAdded    int `json:"manual_links_added"`
	PresetsAdded        int `json:"presets_added"`
	DependenciesAdded   int `json:"dependencies_added,omitempty"`
	DependenciesUpdated int `json:"dependencies_updated,omitempty"`
	BookmarksAdded      int `json:"bookmarks_added,omitempty"`
	BookmarksUpdated    int `json:"bookmarks_updated,omitempty"`
	SavedQueriesAdded   int `json:"saved_queries_added,omitempty"`
	SavedQueriesUpdated int `json:"saved_queries_updated,omitempty"`
	BaselinesAdded      int `json:"baselines_added,omitempty"`
	BaselinesSkipped    int `json:"baselines_skipped,omitempty"`
	ApplicationsAdded   int `json:"applications_added,omitempty"`
	ApplicationsUpdated int `json:"applications_updated,omitempty"`
}

// PackageSummary captures the raw contents inside a .tejonmap package regardless of target workspace.
type PackageSummary struct {
	Servers      int `json:"servers"`
	Databases    int `json:"databases"`
	Objects      int `json:"objects"`
	Routines     int `json:"routines"`
	Annotations  int `json:"annotations"`
	Dependencies int `json:"dependencies"`
	ManualLinks  int `json:"manual_links"`
	Presets      int `json:"presets"`
	Bookmarks    int `json:"bookmarks"`
	SavedQueries int `json:"saved_queries"`
	Baselines    int `json:"baselines,omitempty"`
	Applications int `json:"applications,omitempty"`
}

// ServerMatchCandidate describes an incoming bundle server and its suggested local match.
type ServerMatchCandidate struct {
	BundleServerID         string   `json:"bundle_server_id"`
	BundleServerName       string   `json:"bundle_server_name"`
	BundleEngine           string   `json:"bundle_engine"`
	BundleHost             string   `json:"bundle_host"`
	BundleDatabaseNames    []string `json:"bundle_database_names,omitempty"`
	SuggestedLocalServerID string   `json:"suggested_local_server_id,omitempty"`
	SuggestedLocalName     string   `json:"suggested_local_name,omitempty"`
	MatchReason            string   `json:"match_reason"`
}

// ImportConflict describes a single downgrade conflict where local state is newer
// than the incoming bundle record.
type ImportConflict struct {
	EntityKind      string `json:"entity_kind"`
	TargetKey       string `json:"target_key"`
	LocalTimestamp  string `json:"local_timestamp"`
	BundleTimestamp string `json:"bundle_timestamp"`
	Reason          string `json:"reason"`
}

// ImportPreview reports the package summary, server match suggestions, diff preview,
// and any downgrade conflicts detected against the target workspace.
type ImportPreview struct {
	Status               string                 `json:"status"`
	BundleID             string                 `json:"bundle_id"`
	ExportedAt           string                 `json:"exported_at"`
	ExportedBy           string                 `json:"exported_by"`
	ContentSHA256        string                 `json:"content_sha256"`
	DiffSummary          DiffSummary            `json:"diff_summary"`
	PackageSummary       PackageSummary         `json:"package_summary"`
	ServerMatches        []ServerMatchCandidate `json:"server_matches,omitempty"`
	AnnotationCollisions int                    `json:"annotation_collisions"`
	Conflicts            []ImportConflict       `json:"conflicts,omitempty"`
	Warnings             []string               `json:"warnings,omitempty"`
	BlockedReason        string                 `json:"blocked_reason,omitempty"`
}

// LocalState captures the existing local workspace state used to preview a package import.
type LocalState struct {
	ImportedHashes       map[string]bool
	ServerScanTimes      map[string]string
	Annotations          map[string]storage.AnnotationRecord
	Dependencies         map[string]storage.CatalogDependencyRecord
	ExistingServers             map[string]storage.ServerRecord
	ExistingServerLinksByServer map[string][]storage.ExternalLinkRecord
	ExistingDatabases           map[string][]storage.DatabaseRecord
	ExistingObjectsByDB  map[string][]storage.DBObjectRecord
	ExistingRoutinesByDB map[string][]storage.RoutineRecord
	ExistingObjects      map[string]bool
	ExistingRoutines     map[string]bool
	ExistingManualLinks  map[string]bool
	ExistingPresets      map[string]bool
	ExistingBookmarks      map[string]storage.CatalogBookmarkRecord
	ExistingSavedQueries   map[string]storage.SavedQueryRecord
	ExistingBaselineHashes map[string]bool
	ExistingApplications   map[string]storage.ApplicationRecord
}

// PreviewOptions configures server remapping and annotation conflict handling during preview.
type PreviewOptions struct {
	ServerMapping      map[string]string
	AnnotationStrategy AnnotationStrategy
}

// ApplyOptions configures merge policy, annotation strategy, and server mapping for ApplyImport.
type ApplyOptions struct {
	Policy             ConflictPolicy
	AnnotationStrategy AnnotationStrategy
	ServerMapping      map[string]string
}

func normalizeAnnotationStrategy(raw AnnotationStrategy) AnnotationStrategy {
	switch strings.ToLower(strings.TrimSpace(string(raw))) {
	case "", string(AnnotationStrategyCombine):
		return AnnotationStrategyCombine
	case string(AnnotationStrategyKeepNewer):
		return AnnotationStrategyKeepNewer
	case string(AnnotationStrategyOverwrite):
		return AnnotationStrategyOverwrite
	default:
		return AnnotationStrategy(raw)
	}
}

// ExportBundle builds a sanitized, compressed, and mandatorily encrypted .tejonmap package
// using Argon2id + AES-256-GCM.
func ExportBundle(dataset BundleDataset, opts ExportOptions) ([]byte, error) {
	payload := buildSanitizedPayload(dataset, opts.AnonymizeHosts)
	canonicalBytes, err := marshalCanonicalPayload(payload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(canonicalBytes)
	contentHash := hex.EncodeToString(sum[:])

	bundleID := strings.TrimSpace(dataset.BundleID)
	if bundleID == "" {
		bundleID = uuid.NewString()
	}
	exportedAt := strings.TrimSpace(dataset.ExportedAt)
	if exportedAt == "" {
		exportedAt = time.Now().UTC().Format(time.RFC3339Nano)
	}

	env := Bundle{
		SchemaVersion: SchemaVersion,
		BundleID:      bundleID,
		ExportedAt:    exportedAt,
		ExportedBy:    strings.TrimSpace(opts.ExportedBy),
		ContentSHA256: contentHash,
		Payload:       &payload,
	}

	envBytes, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("marshal bundle envelope: %w", err)
	}
	return secrets.SealTejonMapPackage(envBytes, opts.Passphrase)
}

// PreviewImport decodes, decrypts, verifies, and diffs a .tejonmap file against local state
// using default smart server matching and non-destructive annotation combining.
func PreviewImport(raw []byte, passphrase string, local LocalState) (ImportPreview, *Bundle, error) {
	return PreviewImportWithOptions(raw, passphrase, local, PreviewOptions{
		AnnotationStrategy: AnnotationStrategyCombine,
	})
}

// PreviewImportWithOptions decodes, decrypts, integrity-verifies, and diffs a .tejonmap package
// against local state using explicit server mapping and annotation merge strategy.
func PreviewImportWithOptions(raw []byte, passphrase string, local LocalState, opts PreviewOptions) (ImportPreview, *Bundle, error) {
	if len(raw) == 0 {
		return ImportPreview{}, nil, errors.New("bundle data is empty")
	}
	if !secrets.IsTejonMapPackage(raw) {
		return ImportPreview{}, nil, errors.New("invalid .tejonmap package format: plaintext JSON and legacy bundles are not accepted")
	}

	plainEnv, err := secrets.OpenTejonMapPackage(raw, passphrase)
	if err != nil {
		return ImportPreview{}, nil, fmt.Errorf("decrypt .tejonmap package: %w", err)
	}

	var env Bundle
	if err := json.Unmarshal(plainEnv, &env); err != nil {
		return ImportPreview{}, nil, fmt.Errorf("decode .tejonmap envelope: %w", err)
	}
	if env.SchemaVersion != SchemaVersion {
		return ImportPreview{}, nil, fmt.Errorf("unsupported .tejonmap schema_version %d", env.SchemaVersion)
	}
	if strings.TrimSpace(env.ContentSHA256) == "" {
		return ImportPreview{}, nil, errors.New("bundle content_sha256 must not be empty")
	}
	if env.Payload == nil {
		return ImportPreview{}, nil, errors.New("bundle payload is missing")
	}

	canonicalBytes, err := marshalCanonicalPayload(*env.Payload)
	if err != nil {
		return ImportPreview{}, nil, err
	}
	sum := sha256.Sum256(canonicalBytes)
	actualHash := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actualHash, env.ContentSHA256) {
		return ImportPreview{}, nil, fmt.Errorf("bundle content_sha256 mismatch: expected %s, got %s", env.ContentSHA256, actualHash)
	}

	matches := DetectServerMatches(*env.Payload, local)
	pkgSummary := PackageSummary{
		Servers:      len(env.Payload.Servers),
		Databases:    len(env.Payload.Databases),
		Objects:      len(env.Payload.Objects),
		Routines:     len(env.Payload.Routines),
		Annotations:  len(env.Payload.Annotations),
		Dependencies: len(env.Payload.Dependencies),
		ManualLinks:  len(env.Payload.ManualLinks),
		Presets:      len(env.Payload.Presets),
		Bookmarks:    len(env.Payload.Bookmarks),
		SavedQueries: len(env.Payload.SavedQueries),
		Baselines:    len(env.Payload.Baselines),
		Applications: len(env.Payload.Applications),
	}

	preview := ImportPreview{
		BundleID:       env.BundleID,
		ExportedAt:     env.ExportedAt,
		ExportedBy:     env.ExportedBy,
		ContentSHA256:  env.ContentSHA256,
		PackageSummary: pkgSummary,
		ServerMatches:  matches,
	}

	if local.ImportedHashes[strings.ToLower(actualHash)] {
		preview.Status = "no_changes"
		return preview, &env, nil
	}

	effectiveMapping := resolveEffectiveServerMapping(opts.ServerMapping, matches)
	if err := ValidateServerMapping(effectiveMapping); err != nil {
		return ImportPreview{}, nil, err
	}

	annStrategy := normalizeAnnotationStrategy(opts.AnnotationStrategy)
	switch annStrategy {
	case AnnotationStrategyCombine, AnnotationStrategyKeepNewer, AnnotationStrategyOverwrite:
	default:
		return ImportPreview{}, nil, fmt.Errorf("unsupported annotation strategy %q", opts.AnnotationStrategy)
	}

	diffPayload := RemapPayload(*env.Payload, effectiveMapping, local)
	summary, conflicts, warnings, annCollisions := computeMergeDiffAndConflicts(diffPayload, local, annStrategy)
	preview.DiffSummary = summary
	preview.AnnotationCollisions = annCollisions
	preview.Warnings = warnings

	if len(conflicts) > 0 {
		preview.Status = "downgrade_blocked"
		preview.Conflicts = conflicts
		preview.BlockedReason = fmt.Sprintf("%d downgrade conflict(s) detected", len(conflicts))
	} else {
		preview.Status = "ready_to_merge"
	}

	return preview, &env, nil
}

func resolveEffectiveServerMapping(explicit map[string]string, matches []ServerMatchCandidate) map[string]string {
	if explicit != nil {
		return explicit
	}
	out := make(map[string]string, len(matches))
	for _, m := range matches {
		if m.SuggestedLocalServerID != "" {
			out[m.BundleServerID] = m.SuggestedLocalServerID
		}
	}
	return out
}

func computeMergeDiffAndConflicts(p BundlePayload, local LocalState, annStrategy AnnotationStrategy) (DiffSummary, []ImportConflict, []string, int) {
	var (
		conflicts     []ImportConflict
		warnings      []string
		summary       DiffSummary
		annCollisions int
	)

	serverScanSeen := make(map[string]bool)
	for _, srv := range p.Servers {
		_, hasExistingSrv := local.ExistingServers[srv.ID]
		_, hasScanTime := local.ServerScanTimes[srv.ID]
		if hasExistingSrv || hasScanTime {
			summary.ServersUpdated++
		} else {
			summary.ServersAdded++
		}

		bundleTS := p.ScanTimestamps[srv.ID]
		if bundleTS == "" {
			bundleTS = srv.LastScannedAt
		}
		localTS := localScanTimeForServer(local, srv.ID)
		serverScanSeen[srv.ID] = true
		if localTS != "" && bundleTS != "" && isOlderTimestamp(bundleTS, localTS) {
			conflicts = append(conflicts, ImportConflict{
				EntityKind:      "server",
				TargetKey:       srv.ID,
				LocalTimestamp:  localTS,
				BundleTimestamp: bundleTS,
				Reason:          "bundle scan timestamp is older than local scan timestamp",
			})
		}

		// G19.1: warn when an incoming server omits locally stored linked servers or job steps.
		localLinks := local.ExistingServerLinksByServer[srv.ID]
		if len(localLinks) > 0 {
			localNonJob, localJob := 0, 0
			for _, lnk := range localLinks {
				if lnk.SourceDatabaseID != "" {
					continue
				}
				if lnk.LinkType == "job_step" {
					localJob++
				} else {
					localNonJob++
				}
			}
			inNonJob, inJob := 0, 0
			for _, lnk := range p.Links {
				if lnk.SourceServerID != srv.ID || lnk.SourceDatabaseID != "" {
					continue
				}
				if lnk.LinkType == "job_step" {
					inJob++
				} else {
					inNonJob++
				}
			}
			switch {
			case (localNonJob > 0 || localJob > 0) && inNonJob == 0 && inJob == 0:
				warnings = append(warnings, fmt.Sprintf(
					"Server %q: local linked servers and job steps (%d) preserved because the incoming bundle omits server-level links.",
					srv.Name, localNonJob+localJob,
				))
			case localJob > 0 && inJob == 0:
				warnings = append(warnings, fmt.Sprintf(
					"Server %q: local job steps (%d) preserved because the incoming bundle omits them.",
					srv.Name, localJob,
				))
			case localNonJob > 0 && inNonJob == 0:
				warnings = append(warnings, fmt.Sprintf(
					"Server %q: local linked servers (%d) preserved because the incoming bundle omits them.",
					srv.Name, localNonJob,
				))
			}
		}
	}

	var extraServerIDs []string
	for srvID := range p.ScanTimestamps {
		if !serverScanSeen[srvID] {
			extraServerIDs = append(extraServerIDs, srvID)
		}
	}
	sort.Strings(extraServerIDs)
	for _, srvID := range extraServerIDs {
		bundleTS := p.ScanTimestamps[srvID]
		localTS := localScanTimeForServer(local, srvID)
		if localTS != "" && bundleTS != "" && isOlderTimestamp(bundleTS, localTS) {
			conflicts = append(conflicts, ImportConflict{
				EntityKind:      "server",
				TargetKey:       srvID,
				LocalTimestamp:  localTS,
				BundleTimestamp: bundleTS,
				Reason:          "bundle scan timestamp is older than local scan timestamp",
			})
		}
	}

	for _, obj := range p.Objects {
		if local.ExistingObjects != nil && local.ExistingObjects[obj.ID] {
			summary.ObjectsUpdated++
		} else {
			summary.ObjectsAdded++
		}
	}
	for _, rt := range p.Routines {
		if local.ExistingRoutines != nil && local.ExistingRoutines[rt.ID] {
			summary.RoutinesUpdated++
		} else {
			summary.RoutinesAdded++
		}
	}
	for _, ml := range p.ManualLinks {
		if local.ExistingManualLinks == nil || !local.ExistingManualLinks[ml.ID] {
			summary.ManualLinksAdded++
		}
	}
	for _, pr := range p.Presets {
		if local.ExistingPresets == nil || !local.ExistingPresets[pr.ID] {
			summary.PresetsAdded++
		}
	}

	for _, ann := range p.Annotations {
		localAnn, found := lookupLocalAnnotation(local.Annotations, ann)
		if found {
			summary.AnnotationsUpdated++
			if localAnn.Source != "ai_draft" && ann.Source != "ai_draft" &&
				strings.TrimSpace(localAnn.Notes) != "" &&
				strings.TrimSpace(ann.Notes) != "" &&
				!strings.EqualFold(strings.TrimSpace(localAnn.Notes), strings.TrimSpace(ann.Notes)) {
				annCollisions++
			}
			if annStrategy == AnnotationStrategyKeepNewer && localAnn.UpdatedAt != "" && ann.UpdatedAt != "" && isOlderTimestamp(ann.UpdatedAt, localAnn.UpdatedAt) {
				conflicts = append(conflicts, ImportConflict{
					EntityKind:      "annotation",
					TargetKey:       ann.TargetKind + ":" + ann.TargetKey,
					LocalTimestamp:  localAnn.UpdatedAt,
					BundleTimestamp: ann.UpdatedAt,
					Reason:          "bundle annotation is older than local annotation",
				})
			}
		} else {
			summary.AnnotationsAdded++
		}
	}

	for _, dep := range p.Dependencies {
		depKey := strings.ToLower(dep.SourceKind + "|" + dep.SourceKey + "|" + dep.TargetKind + "|" + dep.TargetKey)
		if localDep, found := local.Dependencies[depKey]; found {
			summary.DependenciesUpdated++
			if localDep.UpdatedAt != "" && dep.UpdatedAt != "" && isOlderTimestamp(dep.UpdatedAt, localDep.UpdatedAt) {
				conflicts = append(conflicts, ImportConflict{
					EntityKind:      "dependency",
					TargetKey:       dep.SourceKind + ":" + dep.SourceKey + "->" + dep.TargetKey,
					LocalTimestamp:  localDep.UpdatedAt,
					BundleTimestamp: dep.UpdatedAt,
					Reason:          "bundle dependency is older than local dependency",
				})
			}
		} else {
			summary.DependenciesAdded++
		}
	}

	for _, bm := range p.Bookmarks {
		bmKey := strings.ToLower(strings.TrimSpace(bm.TargetKind) + "|" + strings.TrimSpace(bm.TargetID))
		if _, found := local.ExistingBookmarks[bmKey]; found {
			summary.BookmarksUpdated++
		} else {
			summary.BookmarksAdded++
		}
	}

	localQuerySig := make(map[string]bool, len(local.ExistingSavedQueries))
	for _, sq := range local.ExistingSavedQueries {
		localQuerySig[savedQuerySignature(sq)] = true
	}
	for _, q := range p.SavedQueries {
		if _, idMatch := local.ExistingSavedQueries[q.ID]; idMatch || localQuerySig[savedQuerySignature(q)] {
			summary.SavedQueriesUpdated++
		} else {
			summary.SavedQueriesAdded++
		}
	}

	for _, bl := range p.Baselines {
		hash := strings.ToLower(strings.TrimSpace(bl.Baseline.ContentHash))
		if hash != "" && local.ExistingBaselineHashes != nil && local.ExistingBaselineHashes[hash] {
			summary.BaselinesSkipped++
		} else {
			summary.BaselinesAdded++
		}
	}

	incomingObjsByDB := make(map[string]int, len(p.Databases))
	incomingRtsByDB := make(map[string]int, len(p.Databases))
	for _, obj := range p.Objects {
		if obj.DatabaseID != "" {
			incomingObjsByDB[obj.DatabaseID]++
		}
	}
	for _, rt := range p.Routines {
		if rt.DatabaseID != "" {
			incomingRtsByDB[rt.DatabaseID]++
		}
	}
	for _, db := range p.Databases {
		localObjs := len(local.ExistingObjectsByDB[db.ID])
		localRts := len(local.ExistingRoutinesByDB[db.ID])
		if localObjs == 0 && localRts == 0 {
			continue
		}
		inObjs := incomingObjsByDB[db.ID]
		inRts := incomingRtsByDB[db.ID]
		switch {
		case !db.Accessible || (inObjs == 0 && inRts == 0):
			warnings = append(warnings, fmt.Sprintf(
				"Database %q: local catalog preserved because the incoming bundle copy is empty, inaccessible, or only carries links/foreign keys.",
				db.Name,
			))
		case localObjs > 0 && inObjs == 0:
			warnings = append(warnings, fmt.Sprintf(
				"Database %q: local tables/objects (%d) preserved because the incoming bundle copy contains 0 objects.",
				db.Name, localObjs,
			))
		case localRts > 0 && inRts == 0:
			warnings = append(warnings, fmt.Sprintf(
				"Database %q: local routines (%d) preserved because the incoming bundle copy contains 0 routines.",
				db.Name, localRts,
			))
		case (localObjs > 0 && inObjs < localObjs) || (localRts > 0 && inRts < localRts):
			warnings = append(warnings, fmt.Sprintf(
				"Database %q: incoming bundle has fewer items than local catalog (objects: %d vs %d, routines: %d vs %d).",
				db.Name, inObjs, localObjs, inRts, localRts,
			))
		}
	}

	for _, entry := range p.Applications {
		slug := storage.NormalizeApplicationSlug(entry.Application.Name)
		if slug == "" {
			slug = storage.NormalizeApplicationSlug(entry.Application.Slug)
		}
		if slug != "" && local.ExistingApplications != nil {
			if _, exists := local.ExistingApplications[slug]; exists {
				summary.ApplicationsUpdated++
				continue
			}
		}
		summary.ApplicationsAdded++
	}

	return summary, conflicts, warnings, annCollisions
}

func savedQuerySignature(q storage.SavedQueryRecord) string {
	return strings.ToLower(strings.TrimSpace(q.ServerID) + "|" + strings.TrimSpace(q.Title) + "|" + strings.TrimSpace(q.SQLText))
}

func localScanTimeForServer(local LocalState, serverID string) string {
	if ts := strings.TrimSpace(local.ServerScanTimes[serverID]); ts != "" {
		return ts
	}
	if srv, ok := local.ExistingServers[serverID]; ok {
		return strings.TrimSpace(srv.LastScannedAt)
	}
	return ""
}

func lookupLocalAnnotation(m map[string]storage.AnnotationRecord, ann storage.AnnotationRecord) (storage.AnnotationRecord, bool) {
	if len(m) == 0 {
		return storage.AnnotationRecord{}, false
	}
	candidates := []string{
		ann.TargetKind + "|" + ann.TargetKey,
		ann.TargetKind + ":" + ann.TargetKey,
		ann.TargetKind + "/" + ann.TargetKey,
		ann.TargetKey,
		ann.ID,
	}
	for _, k := range candidates {
		if k == "" {
			continue
		}
		if rec, ok := m[k]; ok {
			return rec, true
		}
	}
	for _, rec := range m {
		if strings.EqualFold(rec.TargetKind, ann.TargetKind) && strings.EqualFold(rec.TargetKey, ann.TargetKey) {
			return rec, true
		}
	}
	return storage.AnnotationRecord{}, false
}

func isOlderTimestamp(candidate, baseline string) bool {
	ct, cOK := parseTimestamp(candidate)
	bt, bOK := parseTimestamp(baseline)
	if cOK && bOK {
		return ct.Before(bt)
	}
	return strings.TrimSpace(candidate) < strings.TrimSpace(baseline)
}

func parseTimestamp(s string) (time.Time, bool) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
