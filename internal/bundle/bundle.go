package bundle

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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

// SchemaVersion is the current versioned .tejonbundle.json envelope schema.
const SchemaVersion = 1

// ConflictPolicy controls how ApplyImport resolves downgrade conflicts.
type ConflictPolicy string

const (
	ConflictRejectDowngrade ConflictPolicy = "reject_downgrade"
	ConflictKeepNewer       ConflictPolicy = "keep_newer"
	ConflictForceOverwrite  ConflictPolicy = "force_overwrite"
)

// BundleDataset contains the local catalog, annotations, and metadata to export
// into a portable team knowledge bundle.
type BundleDataset struct {
	BundleID       string
	ExportedAt     string
	Servers        []storage.ServerRecord
	Databases      []storage.DatabaseRecord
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
	ScanTimestamps map[string]string
}

// ExportOptions configures bundle authorship, host anonymization, and optional encryption.
type ExportOptions struct {
	ExportedBy     string
	Passphrase     string
	AnonymizeHosts bool
}

// BundlePayload holds the sanitized, portable catalog and annotation records.
type BundlePayload struct {
	AnonymizedHosts bool                          `json:"anonymized_hosts,omitempty"`
	Servers         []storage.ServerRecord        `json:"servers"`
	Databases      []storage.DatabaseRecord      `json:"databases"`
	Objects        []storage.DBObjectRecord      `json:"objects"`
	Columns        []storage.ColumnRecord        `json:"columns"`
	ForeignKeys    []storage.ForeignKeyRecord    `json:"foreign_keys"`
	Routines       []storage.RoutineRecord       `json:"routines"`
	Links          []storage.ExternalLinkRecord  `json:"links"`
	Refs           []storage.CodeReferenceRecord `json:"refs"`
	ManualLinks    []storage.ManualLinkRecord       `json:"manual_links"`
	Presets        []storage.ContextPresetRecord    `json:"presets"`
	Annotations    []storage.AnnotationRecord       `json:"annotations"`
	Dependencies   []storage.CatalogDependencyRecord `json:"dependencies,omitempty"`
	ScanTimestamps map[string]string                `json:"scan_timestamps"`
}

// Bundle is the versioned .tejonbundle.json file envelope.
type Bundle struct {
	SchemaVersion    int            `json:"schema_version"`
	BundleID         string         `json:"bundle_id"`
	ExportedAt       string         `json:"exported_at"`
	ExportedBy       string         `json:"exported_by"`
	ContentSHA256    string         `json:"content_sha256"`
	Encrypted        bool           `json:"encrypted"`
	Payload          *BundlePayload `json:"payload,omitempty"`
	EncryptedPayload string         `json:"encrypted_payload,omitempty"`
}

// DiffSummary summarizes additions and updates that an import will apply.
type DiffSummary struct {
	ServersAdded       int `json:"servers_added"`
	ServersUpdated     int `json:"servers_updated"`
	ObjectsAdded       int `json:"objects_added"`
	ObjectsUpdated     int `json:"objects_updated"`
	RoutinesAdded      int `json:"routines_added"`
	RoutinesUpdated    int `json:"routines_updated"`
	AnnotationsAdded   int `json:"annotations_added"`
	AnnotationsUpdated int `json:"annotations_updated"`
	ManualLinksAdded    int `json:"manual_links_added"`
	PresetsAdded        int `json:"presets_added"`
	DependenciesAdded   int `json:"dependencies_added,omitempty"`
	DependenciesUpdated int `json:"dependencies_updated,omitempty"`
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

// ImportPreview reports whether a bundle is a no-op, blocked by anti-downgrade
// guards, or ready to merge into local storage.
type ImportPreview struct {
	Status        string           `json:"status"`
	BundleID      string           `json:"bundle_id"`
	ExportedAt    string           `json:"exported_at"`
	ExportedBy    string           `json:"exported_by"`
	ContentSHA256 string           `json:"content_sha256"`
	DiffSummary   DiffSummary      `json:"diff_summary"`
	Conflicts     []ImportConflict `json:"conflicts,omitempty"`
	BlockedReason string           `json:"blocked_reason,omitempty"`
}

// LocalState captures the existing local hashes, server scan timestamps,
// annotations, servers, and catalog entity IDs used to preview a bundle import.
type LocalState struct {
	ImportedHashes      map[string]bool
	ServerScanTimes     map[string]string
	Annotations         map[string]storage.AnnotationRecord
	Dependencies        map[string]storage.CatalogDependencyRecord
	ExistingServers     map[string]storage.ServerRecord
	ExistingObjects     map[string]bool
	ExistingRoutines    map[string]bool
	ExistingManualLinks map[string]bool
	ExistingPresets     map[string]bool
}

// ExportBundle builds a sanitized, deterministic .tejonbundle.json payload, optionally
// encrypted with opts.Passphrase via Argon2id + AES-256-GCM.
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
	}

	if opts.Passphrase != "" {
		enc, err := secrets.EncryptWithPassphrase(canonicalBytes, opts.Passphrase)
		if err != nil {
			return nil, fmt.Errorf("encrypt bundle payload: %w", err)
		}
		env.Encrypted = true
		env.EncryptedPayload = base64.StdEncoding.EncodeToString(enc)
	} else {
		env.Encrypted = false
		env.Payload = &payload
	}

	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal bundle envelope: %w", err)
	}
	return raw, nil
}

// PreviewImport decodes, optionally decrypts, integrity-verifies, and diffs a
// .tejonbundle.json file against local state, flagging identical hashes ("no_changes")
// and older timestamps ("downgrade_blocked").
func PreviewImport(raw []byte, passphrase string, local LocalState) (ImportPreview, *Bundle, error) {
	if len(raw) == 0 {
		return ImportPreview{}, nil, errors.New("bundle data is empty")
	}

	var env Bundle
	if err := json.Unmarshal(raw, &env); err != nil {
		return ImportPreview{}, nil, fmt.Errorf("decode bundle envelope: %w", err)
	}
	if env.SchemaVersion != SchemaVersion {
		return ImportPreview{}, nil, fmt.Errorf("unsupported bundle schema_version %d", env.SchemaVersion)
	}
	if strings.TrimSpace(env.ContentSHA256) == "" {
		return ImportPreview{}, nil, errors.New("bundle content_sha256 must not be empty")
	}

	if env.Encrypted {
		if passphrase == "" {
			return ImportPreview{}, nil, errors.New("passphrase required to decrypt bundle")
		}
		cipherBytes, err := base64.StdEncoding.DecodeString(env.EncryptedPayload)
		if err != nil {
			return ImportPreview{}, nil, fmt.Errorf("decode encrypted_payload: %w", err)
		}
		plain, err := secrets.DecryptWithPassphrase(cipherBytes, passphrase)
		if err != nil {
			return ImportPreview{}, nil, fmt.Errorf("decrypt bundle payload: %w", err)
		}
		var payload BundlePayload
		if err := json.Unmarshal(plain, &payload); err != nil {
			return ImportPreview{}, nil, fmt.Errorf("decode decrypted bundle payload: %w", err)
		}
		env.Payload = &payload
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

	preview := ImportPreview{
		BundleID:      env.BundleID,
		ExportedAt:    env.ExportedAt,
		ExportedBy:    env.ExportedBy,
		ContentSHA256: env.ContentSHA256,
	}

	if local.ImportedHashes[actualHash] {
		preview.Status = "no_changes"
		return preview, &env, nil
	}

	var conflicts []ImportConflict
	var summary DiffSummary

	serverScanSeen := make(map[string]bool)
	for _, srv := range env.Payload.Servers {
		_, hasExistingSrv := local.ExistingServers[srv.ID]
		_, hasScanTime := local.ServerScanTimes[srv.ID]
		if hasExistingSrv || hasScanTime {
			summary.ServersUpdated++
		} else {
			summary.ServersAdded++
		}

		bundleTS := env.Payload.ScanTimestamps[srv.ID]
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
	}

	// Check any ScanTimestamps whose server was omitted from Servers.
	var extraServerIDs []string
	for srvID := range env.Payload.ScanTimestamps {
		if !serverScanSeen[srvID] {
			extraServerIDs = append(extraServerIDs, srvID)
		}
	}
	sort.Strings(extraServerIDs)
	for _, srvID := range extraServerIDs {
		bundleTS := env.Payload.ScanTimestamps[srvID]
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

	for _, obj := range env.Payload.Objects {
		if local.ExistingObjects != nil && local.ExistingObjects[obj.ID] {
			summary.ObjectsUpdated++
		} else {
			summary.ObjectsAdded++
		}
	}
	for _, rt := range env.Payload.Routines {
		if local.ExistingRoutines != nil && local.ExistingRoutines[rt.ID] {
			summary.RoutinesUpdated++
		} else {
			summary.RoutinesAdded++
		}
	}
	for _, ml := range env.Payload.ManualLinks {
		if local.ExistingManualLinks == nil || !local.ExistingManualLinks[ml.ID] {
			summary.ManualLinksAdded++
		}
	}
	for _, pr := range env.Payload.Presets {
		if local.ExistingPresets == nil || !local.ExistingPresets[pr.ID] {
			summary.PresetsAdded++
		}
	}

	for _, ann := range env.Payload.Annotations {
		localAnn, found := lookupLocalAnnotation(local.Annotations, ann)
		if found {
			summary.AnnotationsUpdated++
			if localAnn.UpdatedAt != "" && ann.UpdatedAt != "" && isOlderTimestamp(ann.UpdatedAt, localAnn.UpdatedAt) {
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

	for _, dep := range env.Payload.Dependencies {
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

	preview.DiffSummary = summary
	if len(conflicts) > 0 {
		preview.Status = "downgrade_blocked"
		preview.Conflicts = conflicts
		preview.BlockedReason = fmt.Sprintf("%d downgrade conflict(s) detected", len(conflicts))
	} else {
		preview.Status = "ready_to_merge"
	}

	return preview, &env, nil
}

// ApplyImport merges a previewed Bundle into store according to policy and records
// the bundle hash in bundle_imports.
func ApplyImport(ctx context.Context, store *storage.Store, preview ImportPreview, bundle *Bundle, policy ConflictPolicy) error {
	if store == nil {
		return errors.New("store must not be nil")
	}
	if preview.Status == "no_changes" {
		return nil
	}
	if bundle == nil || bundle.Payload == nil {
		return errors.New("bundle payload must not be nil")
	}

	if policy == "" {
		policy = ConflictRejectDowngrade
	}
	switch policy {
	case ConflictRejectDowngrade, ConflictKeepNewer, ConflictForceOverwrite:
	default:
		return fmt.Errorf("unsupported conflict policy %q", policy)
	}

	if (preview.Status == "downgrade_blocked" || len(preview.Conflicts) > 0) && policy == ConflictRejectDowngrade {
		reason := preview.BlockedReason
		if reason == "" {
			reason = "downgrade conflict detected"
		}
		return fmt.Errorf("bundle import blocked: %s", reason)
	}

	skippedServers := make(map[string]bool)
	skippedAnnotations := make(map[string]bool)
	skippedDeps := make(map[string]bool)
	if policy == ConflictKeepNewer {
		for _, c := range preview.Conflicts {
			switch c.EntityKind {
			case "server":
				skippedServers[c.TargetKey] = true
			case "annotation":
				skippedAnnotations[strings.ToLower(c.TargetKey)] = true
			case "dependency":
				skippedDeps[strings.ToLower(c.TargetKey)] = true
			}
		}
	}

	p := bundle.Payload
	dbsByServer := make(map[string][]storage.DatabaseRecord)
	dbServerMap := make(map[string]string)
	for _, db := range p.Databases {
		dbsByServer[db.ServerID] = append(dbsByServer[db.ServerID], db)
		dbServerMap[db.ID] = db.ServerID
	}

	serverLinksByServer := make(map[string][]storage.ExternalLinkRecord)
	dbLinksByDB := make(map[string][]storage.ExternalLinkRecord)
	for _, lnk := range p.Links {
		if lnk.SourceDatabaseID == "" {
			serverLinksByServer[lnk.SourceServerID] = append(serverLinksByServer[lnk.SourceServerID], lnk)
		} else {
			dbLinksByDB[lnk.SourceDatabaseID] = append(dbLinksByDB[lnk.SourceDatabaseID], lnk)
		}
	}

	return store.ApplyBundleTx(ctx, func(txStore *storage.Store) error {
		anonymizedPreserveLocal := p.AnonymizedHosts && policy != ConflictForceOverwrite
		localDBHasScan := make(map[string]bool)
		serverHasLocalScan := make(map[string]bool)
		if anonymizedPreserveLocal {
			for _, db := range p.Databases {
				hasScan, err := txStore.HasDatabaseCatalog(ctx, db.ID)
				if err != nil {
					return err
				}
				if hasScan {
					localDBHasScan[db.ID] = true
					serverHasLocalScan[db.ServerID] = true
				}
			}
			for _, obj := range p.Objects {
				if localDBHasScan[obj.DatabaseID] {
					continue
				}
				hasScan, err := txStore.HasDatabaseCatalog(ctx, obj.DatabaseID)
				if err != nil {
					return err
				}
				if hasScan {
					localDBHasScan[obj.DatabaseID] = true
					if srvID := dbServerMap[obj.DatabaseID]; srvID != "" {
						serverHasLocalScan[srvID] = true
					}
				}
			}
		}

		for _, srv := range p.Servers {
			if skippedServers[srv.ID] {
				continue
			}
			bundleScanTS := srv.LastScannedAt
			if ts := p.ScanTimestamps[srv.ID]; ts != "" {
				bundleScanTS = ts
			}

			existingSrv, err := txStore.GetServer(ctx, srv.ID)
			switch {
			case err == nil:
				merged := existingSrv
				if merged.Name == "" && srv.Name != "" {
					merged.Name = srv.Name
				}
				if srv.EngineVersion != "" {
					merged.EngineVersion = srv.EngineVersion
				}
				if srv.EngineMajorVersion != 0 {
					merged.EngineMajorVersion = srv.EngineMajorVersion
				}
				if srv.EngineEdition != "" {
					merged.EngineEdition = srv.EngineEdition
				}
				if bundleScanTS != "" && !(anonymizedPreserveLocal && serverHasLocalScan[srv.ID]) {
					merged.LastScannedAt = bundleScanTS
				}
				srv = merged
			case errors.Is(err, sql.ErrNoRows):
				srv.SavePassword = false
				srv.ROOverrideAllowed = false
				srv.LastAuditStatus = storage.AuditNone
				srv.LastAuditJSON = ""
				if bundleScanTS != "" {
					srv.LastScannedAt = bundleScanTS
				}
			default:
				return fmt.Errorf("lookup server %s: %w", srv.ID, err)
			}

			if err := txStore.UpsertServer(ctx, srv); err != nil {
				return fmt.Errorf("apply server %s: %w", srv.ID, err)
			}
			serverDBs := dbsByServer[srv.ID]
			serverLinks := serverLinksByServer[srv.ID]
			linksFailed := anonymizedPreserveLocal && serverHasLocalScan[srv.ID]
			if len(serverDBs) > 0 || (len(serverLinks) > 0 && !linksFailed) {
				if err := txStore.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
					Databases:             serverDBs,
					ExternalLinks:         serverLinks,
					ScannedAt:             srv.LastScannedAt,
					LinksFailed:           linksFailed,
					SessionsFailed:        true,
					PreserveSecurity:      true,
					PruneMissingDatabases: false,
				}); err != nil {
					return fmt.Errorf("apply server meta %s: %w", srv.ID, err)
				}
			}
		}

		// Group database-scoped records by database ID.
		objsByDB := make(map[string][]storage.DBObjectRecord)
		objDBMap := make(map[string]string, len(p.Objects))
		dbIDSet := make(map[string]bool)
		for _, db := range p.Databases {
			dbIDSet[db.ID] = true
		}
		for _, obj := range p.Objects {
			objsByDB[obj.DatabaseID] = append(objsByDB[obj.DatabaseID], obj)
			objDBMap[obj.ID] = obj.DatabaseID
			dbIDSet[obj.DatabaseID] = true
		}
		colsByDB := make(map[string][]storage.ColumnRecord)
		for _, col := range p.Columns {
			if dbID := objDBMap[col.ObjectID]; dbID != "" {
				colsByDB[dbID] = append(colsByDB[dbID], col)
			}
		}
		fksByDB := make(map[string][]storage.ForeignKeyRecord)
		for _, fk := range p.ForeignKeys {
			dbID := fk.DatabaseID
			if dbID == "" {
				dbID = objDBMap[fk.SrcObjectID]
			}
			if dbID != "" {
				fksByDB[dbID] = append(fksByDB[dbID], fk)
				dbIDSet[dbID] = true
			}
		}
		rtsByDB := make(map[string][]storage.RoutineRecord)
		for _, rt := range p.Routines {
			rtsByDB[rt.DatabaseID] = append(rtsByDB[rt.DatabaseID], rt)
			dbIDSet[rt.DatabaseID] = true
		}
		refsByDB := make(map[string][]storage.CodeReferenceRecord)
		for _, ref := range p.Refs {
			refsByDB[ref.SourceDatabaseID] = append(refsByDB[ref.SourceDatabaseID], ref)
			dbIDSet[ref.SourceDatabaseID] = true
		}
		for dbID := range dbLinksByDB {
			dbIDSet[dbID] = true
		}

		dbIDs := make([]string, 0, len(dbIDSet))
		for dbID := range dbIDSet {
			if dbID != "" {
				dbIDs = append(dbIDs, dbID)
			}
		}
		sort.Strings(dbIDs)

		for _, dbID := range dbIDs {
			srvID := dbServerMap[dbID]
			if skippedServers[srvID] {
				continue
			}
			if anonymizedPreserveLocal {
				hasScan := localDBHasScan[dbID]
				if !hasScan {
					var err error
					hasScan, err = txStore.HasDatabaseCatalog(ctx, dbID)
					if err != nil {
						return err
					}
				}
				if hasScan {
					continue
				}
			}
			snap := storage.DatabaseSnapshot{
				ServerID:         srvID,
				Objects:          objsByDB[dbID],
				Columns:          colsByDB[dbID],
				ForeignKeys:      fksByDB[dbID],
				Routines:         rtsByDB[dbID],
				ExternalLinks:    dbLinksByDB[dbID],
				CodeReferences:   refsByDB[dbID],
				PreserveSecurity: true,
			}
			if err := txStore.ReplaceDatabaseSnapshot(ctx, dbID, snap); err != nil {
				return fmt.Errorf("apply database snapshot %s: %w", dbID, err)
			}
		}

		for _, ml := range p.ManualLinks {
			if skippedServers[ml.SourceServerID] || skippedServers[ml.TargetServerID] {
				continue
			}
			if err := txStore.SaveManualLink(ctx, ml); err != nil {
				return fmt.Errorf("apply manual link %s: %w", ml.ID, err)
			}
		}

		for _, preset := range p.Presets {
			if err := txStore.SaveContextPreset(ctx, preset); err != nil {
				return fmt.Errorf("apply context preset %s: %w", preset.ID, err)
			}
		}

		for _, ann := range p.Annotations {
			key := strings.ToLower(ann.TargetKind + ":" + ann.TargetKey)
			if skippedAnnotations[key] {
				continue
			}
			if policy != ConflictForceOverwrite {
				existing, found, err := txStore.GetAnnotation(ctx, ann.TargetKind, ann.TargetKey)
				if err != nil {
					return fmt.Errorf("lookup annotation %s:%s: %w", ann.TargetKind, ann.TargetKey, err)
				}
				if found && existing.Source != "ai_draft" && ann.Source == "ai_draft" {
					continue
				}
			}
			if _, err := txStore.UpsertAnnotation(ctx, ann); err != nil {
				return fmt.Errorf("apply annotation %s:%s: %w", ann.TargetKind, ann.TargetKey, err)
			}
		}

		for _, dep := range p.Dependencies {
			conflictKey := strings.ToLower(dep.SourceKind + ":" + dep.SourceKey + "->" + dep.TargetKey)
			if skippedDeps[conflictKey] {
				continue
			}
			if policy != ConflictForceOverwrite {
				existing, found, err := txStore.GetCatalogDependency(ctx, dep.SourceKind, dep.SourceKey, dep.TargetKind, dep.TargetKey)
				if err != nil {
					return fmt.Errorf("lookup dependency %s->%s: %w", dep.SourceKey, dep.TargetKey, err)
				}
				isBundleAI := dep.Source == "ai" || dep.Source == "ai_draft"
				isLocalHuman := existing.Source != "ai" && existing.Source != "ai_draft"
				if found && isLocalHuman && isBundleAI {
					continue
				}
			}
			if _, err := txStore.UpsertCatalogDependency(ctx, dep); err != nil {
				return fmt.Errorf("apply dependency %s->%s: %w", dep.SourceKey, dep.TargetKey, err)
			}
		}

		summaryBytes, err := json.Marshal(preview.DiffSummary)
		if err != nil {
			return fmt.Errorf("marshal diff summary: %w", err)
		}
		if err := txStore.RecordBundleImport(ctx, storage.BundleImportRecord{
			BundleID:      bundle.BundleID,
			ContentSHA256: bundle.ContentSHA256,
			ExportedAt:    bundle.ExportedAt,
			ExportedBy:    bundle.ExportedBy,
			SummaryJSON:   string(summaryBytes),
		}); err != nil {
			return fmt.Errorf("record bundle import: %w", err)
		}

		return nil
	})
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
