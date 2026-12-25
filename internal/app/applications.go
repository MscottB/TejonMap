package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// SaveApplicationRequest creates or updates an application/service record.
type SaveApplicationRequest struct {
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Environment string   `json:"environment"`
	Criticality string   `json:"criticality"`
	Lifecycle   string   `json:"lifecycle"`
	Owner       string   `json:"owner"`
	RepoURL     string   `json:"repo_url"`
	Tags        []string `json:"tags"`
	Notes       string   `json:"notes"`
}

// ApplicationAssetInput describes one asset to link or update on an application.
type ApplicationAssetInput struct {
	AssetKind   string `json:"asset_kind"`
	AssetKey    string `json:"asset_key"`
	DisplayName string `json:"display_name"`
	UsageRole   string `json:"usage_role"`
	Notes       string `json:"notes"`
}

// SaveApplicationAssetsRequest links or updates one or more assets on an application in one transaction.
type SaveApplicationAssetsRequest struct {
	ApplicationID string                  `json:"application_id"`
	Items         []ApplicationAssetInput `json:"items"`
	CreateOnly    bool                    `json:"create_only,omitempty"`
}

// ApplicationRef is a lightweight reference to another application sharing an asset.
type ApplicationRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Criticality string `json:"criticality"`
	UsageRole   string `json:"usage_role,omitempty"`
}

// AssetApplicationLink maps a canonical catalog asset to a linked application for fast UI badges & pickers.
type AssetApplicationLink struct {
	ApplicationID   string `json:"application_id"`
	ApplicationName string `json:"application_name"`
	Criticality     string `json:"criticality"`
	AssetKind       string `json:"asset_kind"`
	AssetKey        string `json:"asset_key"`
	UsageRole       string `json:"usage_role"`
	DatabaseID      string `json:"database_id,omitempty"`
	TargetID        string `json:"target_id,omitempty"`
}

// MigrateAppLabelsResult reports the outcome of converting legacy bookmark app:<label> tags into formal applications.
type MigrateAppLabelsResult struct {
	FoundBookmarks   int      `json:"found_bookmarks"`
	CreatedApps      int      `json:"created_apps"`
	LinkedAssets     int      `json:"linked_assets"`
	CleanedBookmarks int      `json:"cleaned_bookmarks"`
	SkippedBookmarks int      `json:"skipped_bookmarks"`
	SkippedDetails   []string `json:"skipped_details,omitempty"`
}

// ResolvedApplicationAsset pairs a persisted asset link with live catalog resolution and shared-app visibility.
type ResolvedApplicationAsset struct {
	storage.ApplicationAssetRecord
	Resolved       bool             `json:"resolved"`
	ServerID       string           `json:"server_id,omitempty"`
	ServerName     string           `json:"server_name,omitempty"`
	Engine         string           `json:"engine,omitempty"`
	DatabaseID     string           `json:"database_id,omitempty"`
	DatabaseName   string           `json:"database_name,omitempty"`
	ObjectID       string           `json:"object_id,omitempty"`
	ObjectType     string           `json:"object_type,omitempty"`
	RoutineID      string           `json:"routine_id,omitempty"`
	RoutineType    string           `json:"routine_type,omitempty"`
	PrincipalID    string           `json:"principal_id,omitempty"`
	PrincipalType  string           `json:"principal_type,omitempty"`
	SizeMB         float64          `json:"size_mb,omitempty"`
	SharedWithApps []ApplicationRef `json:"shared_with_apps"`
}

// ApplicationFootprintSummary aggregates counts of mapped assets for one application.
type ApplicationFootprintSummary struct {
	TotalAssets      int     `json:"total_assets"`
	ServerCount      int     `json:"server_count"`
	DatabaseCount    int     `json:"database_count"`
	ObjectCount      int     `json:"object_count"`
	RoutineCount     int     `json:"routine_count"`
	PrincipalCount   int     `json:"principal_count"`
	ExternalCount    int     `json:"external_count"`
	UnresolvedCount  int     `json:"unresolved_count"`
	SharedAssetCount int     `json:"shared_asset_count"`
	EstimatedSizeMB  float64 `json:"estimated_size_mb,omitempty"`
}

// ApplicationDetailView is the full detail payload for one application.
type ApplicationDetailView struct {
	Application storage.ApplicationRecord  `json:"application"`
	Assets      []ResolvedApplicationAsset `json:"assets"`
	Summary     ApplicationFootprintSummary `json:"summary"`
}

// ApplicationAssetSuggestion proposes a catalog asset discovered offline from names, Logbook notes, custody, or sessions.
type ApplicationAssetSuggestion struct {
	AssetKind     string `json:"asset_kind"`
	AssetKey      string `json:"asset_key"`
	DisplayName   string `json:"display_name"`
	ServerName    string `json:"server_name,omitempty"`
	DatabaseName  string `json:"database_name,omitempty"`
	SuggestedRole string `json:"suggested_role"`
	Confidence    string `json:"confidence"` // high | medium
	ReasonCode    string `json:"reason_code"` // annotation_match | custody_match | session_app_match | name_match
	ReasonDetail  string `json:"reason_detail"`
}

// SharedAssetEntry identifies an asset referenced by 2 or more applications.
type SharedAssetEntry struct {
	AssetKind    string           `json:"asset_kind"`
	AssetKey     string           `json:"asset_key"`
	DisplayName  string           `json:"display_name"`
	ServerName   string           `json:"server_name,omitempty"`
	DatabaseName string           `json:"database_name,omitempty"`
	Resolved     bool             `json:"resolved"`
	Applications []ApplicationRef `json:"applications"`
}

// UnmappedDatabaseEntry identifies a scanned non-system database with no application assigned yet.
type UnmappedDatabaseEntry struct {
	ServerID     string  `json:"server_id"`
	ServerName   string  `json:"server_name"`
	Engine       string  `json:"engine"`
	DatabaseID   string  `json:"database_id"`
	DatabaseName string  `json:"database_name"`
	AssetKey     string  `json:"asset_key"`
	SizeMB       float64 `json:"size_mb,omitempty"`
}

// ApplicationCoverageReport summarizes portfolio coverage, shared blast-radius assets, and unmapped databases.
type ApplicationCoverageReport struct {
	TotalApplications      int                     `json:"total_applications"`
	TotalMappedAssets      int                     `json:"total_mapped_assets"`
	SharedAssetsCount      int                     `json:"shared_assets_count"`
	TotalUserDatabases     int                     `json:"total_user_databases"`
	CoveredUserDatabases   int                     `json:"covered_user_databases"`
	UncoveredUserDatabases int                     `json:"uncovered_user_databases"`
	ByKind                 map[string]int          `json:"by_kind"`
	ByEnvironment          map[string]int          `json:"by_environment"`
	ByCriticality          map[string]int          `json:"by_criticality"`
	ByLifecycle            map[string]int          `json:"by_lifecycle"`
	SharedAssets           []SharedAssetEntry      `json:"shared_assets"`
	UnmappedDatabases      []UnmappedDatabaseEntry `json:"unmapped_databases"`
}

var appSuggestionStopWords = map[string]struct{}{
	"app": {}, "apps": {}, "sistema": {}, "system": {}, "servicio": {}, "service": {},
	"api": {}, "web": {}, "bd": {}, "db": {}, "data": {}, "datos": {},
	"prod": {}, "produccion": {}, "desa": {}, "desarrollo": {}, "dev": {}, "test": {},
	"plataforma": {}, "platform": {}, "portal": {}, "modulo": {}, "module": {},
	"para": {}, "con": {}, "del": {}, "los": {}, "las": {}, "the": {}, "and": {}, "for": {},
}

var appSystemDBNames = map[string]struct{}{
	"master": {}, "model": {}, "msdb": {}, "tempdb": {},
	"postgres": {}, "template0": {}, "template1": {},
	"information_schema": {}, "mysql": {}, "performance_schema": {}, "sys": {},
}

// ListApplications returns all tracked applications matching filter.
func (s *Service) ListApplications(filter storage.ApplicationFilter) ([]storage.ApplicationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListApplications(s.baseContext(), filter)
}

// SaveApplication creates or updates an application record.
func (s *Service) SaveApplication(req SaveApplicationRequest) (storage.ApplicationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return storage.ApplicationRecord{}, err
	}
	saved, err := s.activeStore().SaveApplication(s.baseContext(), storage.ApplicationRecord{
		ID:          strings.TrimSpace(req.ID),
		Name:        req.Name,
		Kind:        req.Kind,
		Environment: req.Environment,
		Criticality: req.Criticality,
		Lifecycle:   req.Lifecycle,
		Owner:       req.Owner,
		RepoURL:     req.RepoURL,
		Tags:        req.Tags,
		Notes:       req.Notes,
	})
	if err != nil {
		return storage.ApplicationRecord{}, err
	}
	s.invalidateLogbookCache()
	return saved, nil
}

// DeleteApplication removes an application and all of its mapped assets.
func (s *Service) DeleteApplication(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if err := s.activeStore().DeleteApplication(s.baseContext(), id); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// SaveApplicationAssets links or updates one or more assets on an application in one transaction.
func (s *Service) SaveApplicationAssets(req SaveApplicationAssetsRequest) ([]storage.ApplicationAssetRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	appID := strings.TrimSpace(req.ApplicationID)
	if appID == "" {
		return nil, errors.New("application_id must not be empty")
	}
	if _, err := s.activeStore().GetApplication(s.baseContext(), appID); err != nil {
		return nil, fmt.Errorf("application not found: %w", err)
	}
	items := make([]storage.ApplicationAssetRecord, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, storage.ApplicationAssetRecord{
			ApplicationID: appID,
			AssetKind:     it.AssetKind,
			AssetKey:      it.AssetKey,
			DisplayName:   it.DisplayName,
			UsageRole:     it.UsageRole,
			Notes:         it.Notes,
		})
	}
	var (
		saved []storage.ApplicationAssetRecord
		err   error
	)
	if req.CreateOnly {
		saved, err = s.activeStore().EnsureApplicationAssetsBatch(s.baseContext(), appID, items)
	} else {
		saved, err = s.activeStore().UpsertApplicationAssetsBatch(s.baseContext(), appID, items)
	}
	if err != nil {
		return nil, err
	}
	s.invalidateLogbookCache()
	return saved, nil
}

// DeleteApplicationAsset unlinks one asset from its application.
func (s *Service) DeleteApplicationAsset(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if err := s.activeStore().DeleteApplicationAsset(s.baseContext(), id); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// UnlinkApplicationAsset unlinks an asset from an application by canonical (asset_kind, asset_key).
func (s *Service) UnlinkApplicationAsset(applicationID, assetKind, assetKey string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	if err := s.activeStore().DeleteApplicationAssetByKey(s.baseContext(), applicationID, assetKind, assetKey); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// ListAllApplicationAssetLinks returns a lightweight list of all application-to-asset links for Logbook and DB pickers.
func (s *Service) ListAllApplicationAssetLinks() ([]AssetApplicationLink, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return nil, err
	}
	appByID := make(map[string]storage.ApplicationRecord, len(apps))
	for _, a := range apps {
		appByID[a.ID] = a
	}

	assets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return nil, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return nil, err
	}
	dbIDByKey := make(map[string]string, len(dbs))
	for _, db := range dbs {
		dbIDByKey[strings.ToLower(storage.AnnotationKeyDatabase(db.ServerID, db.Name))] = db.ID
	}

	out := make([]AssetApplicationLink, 0, len(assets))
	for _, asset := range assets {
		owner, ok := appByID[asset.ApplicationID]
		if !ok {
			continue
		}
		link := AssetApplicationLink{
			ApplicationID:   owner.ID,
			ApplicationName: owner.Name,
			Criticality:     owner.Criticality,
			AssetKind:       asset.AssetKind,
			AssetKey:        asset.AssetKey,
			UsageRole:       asset.UsageRole,
		}
		if asset.AssetKind == "database" {
			if dbID, exists := dbIDByKey[strings.ToLower(asset.AssetKey)]; exists {
				link.DatabaseID = dbID
				link.TargetID = dbID
			}
		} else if asset.AssetKind == "server" {
			link.TargetID = asset.AssetKey
		}
		out = append(out, link)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].AssetKind != out[j].AssetKind {
			return out[i].AssetKind < out[j].AssetKind
		}
		ki, kj := strings.ToLower(out[i].AssetKey), strings.ToLower(out[j].AssetKey)
		if ki != kj {
			return ki < kj
		}
		return strings.ToLower(out[i].ApplicationName) < strings.ToLower(out[j].ApplicationName)
	})
	return out, nil
}

// MigrateBookmarkAppLabelsToApplications converts legacy "app:<name>" bookmark tags into formal
// Applications & Services links and removes the redundant "app:" tag while preserving all other bookmark metadata.
func (s *Service) MigrateBookmarkAppLabelsToApplications() (MigrateAppLabelsResult, error) {
	if err := s.requireUnlocked(); err != nil {
		return MigrateAppLabelsResult{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	var res MigrateAppLabelsResult
	if err := st.RunInTx(ctx, "MigrateBookmarkAppLabelsToApplications", func(txStore *storage.Store) error {
		bookmarks, err := txStore.ListCatalogBookmarks(ctx)
		if err != nil {
			return err
		}
		apps, err := txStore.ListApplications(ctx, storage.ApplicationFilter{})
		if err != nil {
			return err
		}
		srvs, err := txStore.ListServers(ctx)
		if err != nil {
			return err
		}
		dbs, err := txStore.ListAllDatabases(ctx)
		if err != nil {
			return err
		}

		appByName := make(map[string]storage.ApplicationRecord, len(apps))
		appBySlug := make(map[string]storage.ApplicationRecord, len(apps)*2)
		for _, a := range apps {
			nameKey := strings.ToLower(strings.TrimSpace(a.Name))
			if nameKey != "" {
				appByName[nameKey] = a
			}
			normSlug := strings.ToLower(storage.NormalizeApplicationSlug(a.Name))
			if a.Slug != "" && strings.EqualFold(a.Slug, normSlug) {
				appBySlug[strings.ToLower(a.Slug)] = a
			}
			if normSlug != "" {
				if _, exists := appBySlug[normSlug]; !exists {
					appBySlug[normSlug] = a
				}
			}
		}
		srvByID := make(map[string]storage.ServerRecord, len(srvs))
		for _, srv := range srvs {
			srvByID[srv.ID] = srv
		}
		dbByID := make(map[string]storage.DatabaseRecord, len(dbs))
		for _, db := range dbs {
			dbByID[db.ID] = db
		}

		for _, bm := range bookmarks {
			type appTagEntry struct {
				raw   string
				label string
			}
			var appTags []appTagEntry
			var remainingTags []string
			for _, rawTag := range bm.Tags {
				trimmed := strings.TrimSpace(rawTag)
				if strings.HasPrefix(strings.ToLower(trimmed), "app:") {
					if lbl := strings.TrimSpace(trimmed[4:]); lbl != "" {
						appTags = append(appTags, appTagEntry{raw: rawTag, label: lbl})
					}
					continue
				}
				remainingTags = append(remainingTags, rawTag)
			}
			if len(appTags) == 0 {
				continue
			}
			res.FoundBookmarks++

			kind := strings.ToLower(strings.TrimSpace(bm.TargetKind))
			var assetKind, assetKey, displayName, usageRole string
			resolved := false

			switch kind {
			case "server":
				if srv, ok := srvByID[bm.TargetID]; ok {
					assetKind, assetKey, displayName, usageRole, resolved = "server", srv.ID, srv.Name, "uses", true
				}
			case "database":
				if db, ok := dbByID[bm.TargetID]; ok {
					assetKind = "database"
					assetKey = storage.AnnotationKeyDatabase(db.ServerID, db.Name)
					displayName = db.Name
					usageRole = "uses"
					resolved = true
				}
			case "object":
				if obj, err := txStore.GetDBObjectByID(ctx, bm.TargetID); err == nil {
					if db, ok := dbByID[obj.DatabaseID]; ok {
						assetKind = "object"
						assetKey = storage.AnnotationKeyObject(db.ServerID, db.Name, obj.SchemaName, obj.Name)
						displayName = storage.QualifiedObjectName(obj.SchemaName, obj.Name)
						usageRole = "uses"
						resolved = true
					}
				}
			case "routine":
				if rt, err := txStore.GetRoutineByID(ctx, bm.TargetID); err == nil {
					if db, ok := dbByID[rt.DatabaseID]; ok {
						assetKind = "routine"
						assetKey = storage.AnnotationKeyRoutine(db.ServerID, db.Name, rt.SchemaName, rt.Name)
						displayName = storage.QualifiedObjectName(rt.SchemaName, rt.Name)
						usageRole = "execute"
						resolved = true
					}
				}
			}

			bmDesc := strings.TrimSpace(bm.Label)
			if bmDesc == "" {
				bmDesc = bm.TargetID
			}
			if !resolved || strings.TrimSpace(assetKey) == "" {
				res.SkippedBookmarks++
				res.SkippedDetails = append(res.SkippedDetails, fmt.Sprintf("%s (%s)", bmDesc, appTags[0].label))
				continue
			}

			linkedAny := false
			var unmigratedLabels []string
			for _, entry := range appTags {
				slug := strings.ToLower(storage.NormalizeApplicationSlug(entry.label))
				if slug == "" {
					remainingTags = append(remainingTags, entry.raw)
					unmigratedLabels = append(unmigratedLabels, entry.label)
					continue
				}
				nameKey := strings.ToLower(strings.TrimSpace(entry.label))
				appRec, exists := appByName[nameKey]
				if !exists {
					appRec, exists = appBySlug[slug]
				}
				if !exists {
					created, err := txStore.SaveApplication(ctx, storage.ApplicationRecord{
						Name:        entry.label,
						Kind:        "application",
						Criticality: "medium",
						Lifecycle:   "active",
					})
					if err != nil {
						return err
					}
					appRec = created
					if nameKey != "" {
						appByName[nameKey] = appRec
					}
					appBySlug[slug] = appRec
					res.CreatedApps++
				}
				if _, err := txStore.EnsureApplicationAsset(ctx, storage.ApplicationAssetRecord{
					ApplicationID: appRec.ID,
					AssetKind:     assetKind,
					AssetKey:      assetKey,
					DisplayName:   displayName,
					UsageRole:     usageRole,
				}); err != nil {
					return err
				}
				res.LinkedAssets++
				linkedAny = true
			}

			if len(unmigratedLabels) > 0 {
				res.SkippedBookmarks++
				res.SkippedDetails = append(res.SkippedDetails, fmt.Sprintf("%s (%s)", bmDesc, strings.Join(unmigratedLabels, ", ")))
			}
			if !linkedAny {
				continue
			}

			updatedBM := bm
			if remainingTags == nil {
				remainingTags = []string{}
			}
			updatedBM.Tags = remainingTags
			if _, err := txStore.UpsertCatalogBookmark(ctx, updatedBM); err != nil {
				return err
			}
			res.CleanedBookmarks++
		}
		return nil
	}); err != nil {
		return MigrateAppLabelsResult{}, err
	}

	if res.CreatedApps > 0 || res.LinkedAssets > 0 || res.CleanedBookmarks > 0 {
		s.invalidateLogbookCache()
	}
	return res, nil
}

// ListApplicationsForAsset returns all applications referencing the given canonical asset key.
func (s *Service) ListApplicationsForAsset(assetKind, assetKey string) ([]storage.ApplicationRecord, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	return s.activeStore().ListApplicationsForAsset(s.baseContext(), assetKind, assetKey)
}

type catalogResolver struct {
	servers            map[string]storage.ServerRecord
	dbsByKey           map[string]storage.DatabaseRecord
	objsByKey          map[string]storage.DBObjectRecord
	rtsByKey           map[string]storage.RoutineRecord
	prinsByKey         map[string]storage.PrincipalRecord
	allDBs             []storage.DatabaseRecord
	objsByDB           map[string][]storage.DBObjectRecord
	rtsByDB            map[string][]storage.RoutineRecord
	prinsBySrv         map[string][]storage.PrincipalRecord
	userDBSizeByServer map[string]float64
}

func loadCatalogResolver(ctx context.Context, st *storage.Store) (*catalogResolver, error) {
	srvs, err := st.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return nil, err
	}

	res := &catalogResolver{
		servers:            make(map[string]storage.ServerRecord, len(srvs)),
		dbsByKey:           make(map[string]storage.DatabaseRecord, len(dbs)),
		objsByKey:          make(map[string]storage.DBObjectRecord),
		rtsByKey:           make(map[string]storage.RoutineRecord),
		prinsByKey:         make(map[string]storage.PrincipalRecord),
		allDBs:             dbs,
		objsByDB:           make(map[string][]storage.DBObjectRecord, len(dbs)),
		rtsByDB:            make(map[string][]storage.RoutineRecord, len(dbs)),
		prinsBySrv:         make(map[string][]storage.PrincipalRecord, len(srvs)),
		userDBSizeByServer: make(map[string]float64, len(srvs)),
	}
	dbNameByID := make(map[string]string, len(dbs))
	for _, srv := range srvs {
		res.servers[srv.ID] = srv
	}
	for _, db := range dbs {
		dbNameByID[db.ID] = db.Name
		res.dbsByKey[strings.ToLower(storage.AnnotationKeyDatabase(db.ServerID, db.Name))] = db
		if db.SizeMB > 0 && db.State != storage.DatabaseStateNotVisibleInLastScan && !isSystemDatabaseName(res.servers[db.ServerID].Engine, db.Name) {
			res.userDBSizeByServer[db.ServerID] += db.SizeMB
		}
		objs, err := st.ListDBObjects(ctx, db.ID)
		if err != nil {
			return nil, err
		}
		res.objsByDB[db.ID] = objs
		for _, obj := range objs {
			k := strings.ToLower(storage.AnnotationKeyObject(db.ServerID, db.Name, obj.SchemaName, obj.Name))
			res.objsByKey[k] = obj
		}
		rts, err := st.ListRoutinesMetadata(ctx, db.ID)
		if err != nil {
			return nil, err
		}
		res.rtsByDB[db.ID] = rts
		for _, rt := range rts {
			k := strings.ToLower(storage.AnnotationKeyRoutine(db.ServerID, db.Name, rt.SchemaName, rt.Name))
			res.rtsByKey[k] = rt
		}
	}
	for _, srv := range srvs {
		prins, err := st.ListPrincipals(ctx, srv.ID)
		if err != nil {
			return nil, err
		}
		res.prinsBySrv[srv.ID] = prins
		for _, pr := range prins {
			dbName := ""
			if pr.DatabaseID != "" {
				dbName = dbNameByID[pr.DatabaseID]
			}
			k := strings.ToLower(storage.AnnotationKeyPrincipal(srv.ID, dbName, pr.Name))
			res.prinsByKey[k] = pr
		}
	}
	return res, nil
}

func (r *catalogResolver) resolveAsset(rec storage.ApplicationAssetRecord, shared []ApplicationRef) ResolvedApplicationAsset {
	out := ResolvedApplicationAsset{
		ApplicationAssetRecord: rec,
		SharedWithApps:         shared,
	}
	if out.SharedWithApps == nil {
		out.SharedWithApps = []ApplicationRef{}
	}
	if rec.AssetKind == "external" {
		out.Resolved = true
		return out
	}

	parsed, ok := storage.ParseAnnotationKey(rec.AssetKind, rec.AssetKey)
	if !ok {
		return out
	}
	if srv, exists := r.servers[parsed.ServerID]; exists {
		out.ServerID = srv.ID
		out.ServerName = srv.Name
		out.Engine = string(srv.Engine)
	}
	if parsed.DatabaseName != "" {
		if db, exists := r.dbsByKey[strings.ToLower(storage.AnnotationKeyDatabase(parsed.ServerID, parsed.DatabaseName))]; exists {
			out.DatabaseID = db.ID
			out.DatabaseName = db.Name
		} else {
			out.DatabaseName = parsed.DatabaseName
		}
	}

	switch rec.AssetKind {
	case "server":
		out.Resolved = out.ServerID != ""
		if out.Resolved {
			out.SizeMB = storage.RoundStorageMB(r.userDBSizeByServer[out.ServerID])
		}
	case "database":
		if db, exists := r.dbsByKey[strings.ToLower(storage.AnnotationKeyDatabase(parsed.ServerID, parsed.DatabaseName))]; exists {
			out.SizeMB = storage.RoundStorageMB(db.SizeMB)
		}
		out.Resolved = out.DatabaseID != ""
	case "object":
		if obj, exists := r.objsByKey[strings.ToLower(rec.AssetKey)]; exists {
			out.ObjectID = obj.ID
			out.ObjectType = obj.ObjectType
			out.SizeMB = storage.ObjectTotalSizeMB(obj.MetadataJSON)
			out.Resolved = true
		}
	case "routine":
		if rt, exists := r.rtsByKey[strings.ToLower(rec.AssetKey)]; exists {
			out.RoutineID = rt.ID
			out.RoutineType = rt.RoutineType
			out.Resolved = true
		}
	case "principal":
		if pr, exists := r.prinsByKey[strings.ToLower(rec.AssetKey)]; exists {
			out.PrincipalID = pr.ID
			out.PrincipalType = pr.PrincipalType
			out.Resolved = true
		}
	}
	return out
}

// GetApplicationDetail returns an application with live-resolved assets, shared-app references, and footprint summary.
func (s *Service) GetApplicationDetail(id string) (ApplicationDetailView, error) {
	if err := s.requireUnlocked(); err != nil {
		return ApplicationDetailView{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	appRec, err := st.GetApplication(ctx, id)
	if err != nil {
		return ApplicationDetailView{}, err
	}
	allApps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return ApplicationDetailView{}, err
	}
	appByID := make(map[string]storage.ApplicationRecord, len(allApps))
	for _, a := range allApps {
		appByID[a.ID] = a
	}

	allAssets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return ApplicationDetailView{}, err
	}
	appsByAssetKey := make(map[string][]ApplicationRef)
	appAssets := make([]storage.ApplicationAssetRecord, 0)
	for _, a := range allAssets {
		sig := strings.ToLower(a.AssetKind + "|" + a.AssetKey)
		if ownerApp, ok := appByID[a.ApplicationID]; ok {
			appsByAssetKey[sig] = append(appsByAssetKey[sig], ApplicationRef{
				ID:          ownerApp.ID,
				Name:        ownerApp.Name,
				Criticality: ownerApp.Criticality,
				UsageRole:   a.UsageRole,
			})
		}
		if a.ApplicationID == appRec.ID {
			appAssets = append(appAssets, a)
		}
	}

	resolver, err := loadCatalogResolver(ctx, st)
	if err != nil {
		return ApplicationDetailView{}, err
	}

	resolved := make([]ResolvedApplicationAsset, 0, len(appAssets))
	var summary ApplicationFootprintSummary
	for _, a := range appAssets {
		sig := strings.ToLower(a.AssetKind + "|" + a.AssetKey)
		others := make([]ApplicationRef, 0)
		for _, ref := range appsByAssetKey[sig] {
			if ref.ID != appRec.ID {
				others = append(others, ref)
			}
		}
		sort.Slice(others, func(i, j int) bool {
			return strings.ToLower(others[i].Name) < strings.ToLower(others[j].Name)
		})
		item := resolver.resolveAsset(a, others)
		resolved = append(resolved, item)

		summary.TotalAssets++
		switch item.AssetKind {
		case "server":
			summary.ServerCount++
		case "database":
			summary.DatabaseCount++
		case "object":
			summary.ObjectCount++
		case "routine":
			summary.RoutineCount++
		case "principal":
			summary.PrincipalCount++
		case "external":
			summary.ExternalCount++
		}
		if !item.Resolved {
			summary.UnresolvedCount++
		}
		if len(item.SharedWithApps) > 0 {
			summary.SharedAssetCount++
		}
	}

	// Sum estimated storage without double-counting tables inside a linked DB or DBs inside a linked server.
	countedServers := make(map[string]bool)
	countedDBs := make(map[string]bool)
	countedObjs := make(map[string]bool)
	var totalMB float64
	for _, item := range resolved {
		if item.Resolved && item.AssetKind == "server" && item.ServerID != "" && !countedServers[item.ServerID] {
			countedServers[item.ServerID] = true
			totalMB += item.SizeMB
		}
	}
	for _, item := range resolved {
		if item.Resolved && item.AssetKind == "database" && item.DatabaseID != "" && !countedServers[item.ServerID] && !countedDBs[item.DatabaseID] {
			countedDBs[item.DatabaseID] = true
			totalMB += item.SizeMB
		}
	}
	for _, item := range resolved {
		if item.Resolved && item.AssetKind == "object" && item.ObjectID != "" && !countedServers[item.ServerID] && !countedDBs[item.DatabaseID] && !countedObjs[item.ObjectID] {
			countedObjs[item.ObjectID] = true
			totalMB += item.SizeMB
		}
	}
	summary.EstimatedSizeMB = storage.RoundStorageMB(totalMB)

	return ApplicationDetailView{
		Application: appRec,
		Assets:      resolved,
		Summary:     summary,
	}, nil
}

func extractApplicationSearchTokens(appRec storage.ApplicationRecord) []string {
	rawParts := append([]string{appRec.Name}, appRec.Tags...)
	seen := make(map[string]struct{})
	tokens := make([]string, 0)
	addToken := func(tok string) {
		norm := normalizeToken(tok)
		if len(norm) < 3 {
			return
		}
		if _, stop := appSuggestionStopWords[norm]; stop {
			return
		}
		if _, dup := seen[norm]; dup {
			return
		}
		seen[norm] = struct{}{}
		tokens = append(tokens, norm)
	}

	for _, part := range rawParts {
		for _, word := range strings.FieldsFunc(part, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			addToken(word)
		}
	}
	return tokens
}

func normalizeToken(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch r {
		case 'á', 'à', 'ä', 'â', 'ã':
			b.WriteByte('a')
		case 'é', 'è', 'ë', 'ê':
			b.WriteByte('e')
		case 'í', 'ì', 'ï', 'î':
			b.WriteByte('i')
		case 'ó', 'ò', 'ö', 'ô', 'õ':
			b.WriteByte('o')
		case 'ú', 'ù', 'ü', 'û':
			b.WriteByte('u')
		case 'ñ':
			b.WriteByte('n')
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func matchAnyToken(text string, tokens []string) (string, bool) {
	norm := normalizeToken(text)
	if norm == "" {
		return "", false
	}
	for _, tok := range tokens {
		if strings.Contains(norm, tok) {
			return tok, true
		}
	}
	return "", false
}

// SuggestApplicationAssets discovers candidate assets 100% offline from catalog names, Logbook notes,
// principal custody records, and captured session app_names.
func (s *Service) SuggestApplicationAssets(appID string) ([]ApplicationAssetSuggestion, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	appRec, err := st.GetApplication(ctx, appID)
	if err != nil {
		return nil, err
	}
	tokens := extractApplicationSearchTokens(appRec)
	if len(tokens) == 0 {
		return []ApplicationAssetSuggestion{}, nil
	}

	existingAssets, err := st.ListApplicationAssets(ctx, appRec.ID)
	if err != nil {
		return nil, err
	}
	alreadyLinked := make(map[string]bool, len(existingAssets))
	for _, a := range existingAssets {
		alreadyLinked[strings.ToLower(a.AssetKind+"|"+a.AssetKey)] = true
	}

	resolver, err := loadCatalogResolver(ctx, st)
	if err != nil {
		return nil, err
	}

	candidates := make(map[string]ApplicationAssetSuggestion)
	addCandidate := func(cand ApplicationAssetSuggestion) {
		sig := strings.ToLower(cand.AssetKind + "|" + cand.AssetKey)
		if alreadyLinked[sig] {
			return
		}
		if prev, exists := candidates[sig]; exists {
			// Prefer high-confidence signals (custody/session/annotation) over plain name matches.
			if prev.Confidence == "high" || cand.Confidence != "high" {
				return
			}
		}
		candidates[sig] = cand
	}

	// 1. Existing Logbook annotations & principal custody records.
	anns, err := st.ListAnnotations(ctx, "", "")
	if err != nil {
		return nil, err
	}
	for _, ann := range anns {
		kind := strings.ToLower(strings.TrimSpace(ann.TargetKind))
		if kind == "principal" {
			var custody PrincipalCustody
			if err := json.Unmarshal([]byte(ann.Notes), &custody); err == nil {
				combined := custody.AssignedTo + " " + custody.OwnerArea + " " + custody.Purpose + " " + custody.Notes
				if tok, ok := matchAnyToken(combined, tokens); ok {
					parsed, pOK := storage.ParseAnnotationKey("principal", ann.TargetKey)
					srvName := ""
					dbName := ""
					disp := ann.TargetKey
					if pOK {
						srvName = resolver.servers[parsed.ServerID].Name
						dbName = parsed.DatabaseName
						disp = parsed.ObjectOrRoutine
					}
					addCandidate(ApplicationAssetSuggestion{
						AssetKind:     "principal",
						AssetKey:      ann.TargetKey,
						DisplayName:   disp,
						ServerName:    srvName,
						DatabaseName:  dbName,
						SuggestedRole: "auth",
						Confidence:    "high",
						ReasonCode:    "custody_match",
						ReasonDetail:  tok,
					})
				}
			}
			continue
		}
		if kind != "server" && kind != "database" && kind != "object" && kind != "routine" {
			continue
		}
		if tok, ok := matchAnyToken(ann.Notes, tokens); ok {
			parsed, pOK := storage.ParseAnnotationKey(kind, ann.TargetKey)
			srvName, dbName, disp := "", "", ann.TargetKey
			if pOK {
				srvName = resolver.servers[parsed.ServerID].Name
				dbName = parsed.DatabaseName
				switch kind {
				case "server":
					disp = srvName
				case "database":
					disp = parsed.DatabaseName
				default:
					disp = storage.QualifiedObjectName(parsed.SchemaName, parsed.ObjectOrRoutine)
				}
			}
			role := "uses"
			if kind == "routine" {
				role = "execute"
			}
			addCandidate(ApplicationAssetSuggestion{
				AssetKind:     kind,
				AssetKey:      ann.TargetKey,
				DisplayName:   disp,
				ServerName:    srvName,
				DatabaseName:  dbName,
				SuggestedRole: role,
				Confidence:    "high",
				ReasonCode:    "annotation_match",
				ReasonDetail:  tok,
			})
		}
	}

	// 2. Captured active session snapshots (app_name -> database & login).
	for srvID, srv := range resolver.servers {
		snaps, err := st.ListSessionSnapshots(ctx, srvID)
		if err != nil {
			continue
		}
		for _, sn := range snaps {
			if tok, ok := matchAnyToken(sn.AppName, tokens); ok {
				if strings.TrimSpace(sn.DatabaseName) != "" {
					key := storage.AnnotationKeyDatabase(srvID, sn.DatabaseName)
					addCandidate(ApplicationAssetSuggestion{
						AssetKind:     "database",
						AssetKey:      key,
						DisplayName:   sn.DatabaseName,
						ServerName:    srv.Name,
						DatabaseName:  sn.DatabaseName,
						SuggestedRole: "uses",
						Confidence:    "high",
						ReasonCode:    "session_app_match",
						ReasonDetail:  sn.AppName + " (" + tok + ")",
					})
				}
				if strings.TrimSpace(sn.LoginName) != "" {
					key := storage.AnnotationKeyPrincipal(srvID, "", sn.LoginName)
					addCandidate(ApplicationAssetSuggestion{
						AssetKind:     "principal",
						AssetKey:      key,
						DisplayName:   sn.LoginName,
						ServerName:    srv.Name,
						SuggestedRole: "auth",
						Confidence:    "high",
						ReasonCode:    "session_app_match",
						ReasonDetail:  sn.AppName + " (" + tok + ")",
					})
				}
			}
		}
	}

	// 3. Direct name matching across databases, objects, routines, and principals.
	for _, db := range resolver.allDBs {
		srv := resolver.servers[db.ServerID]
		if tok, ok := matchAnyToken(db.Name, tokens); ok {
			addCandidate(ApplicationAssetSuggestion{
				AssetKind:     "database",
				AssetKey:      storage.AnnotationKeyDatabase(db.ServerID, db.Name),
				DisplayName:   db.Name,
				ServerName:    srv.Name,
				DatabaseName:  db.Name,
				SuggestedRole: "owner",
				Confidence:    "high",
				ReasonCode:    "name_match",
				ReasonDetail:  tok,
			})
		}
		for _, obj := range resolver.objsByDB[db.ID] {
			if tok, ok := matchAnyToken(obj.Name, tokens); ok {
				addCandidate(ApplicationAssetSuggestion{
					AssetKind:     "object",
					AssetKey:      storage.AnnotationKeyObject(db.ServerID, db.Name, obj.SchemaName, obj.Name),
					DisplayName:   storage.QualifiedObjectName(obj.SchemaName, obj.Name),
					ServerName:    srv.Name,
					DatabaseName:  db.Name,
					SuggestedRole: "read_write",
					Confidence:    "medium",
					ReasonCode:    "name_match",
					ReasonDetail:  tok,
				})
			}
		}
		for _, rt := range resolver.rtsByDB[db.ID] {
			if tok, ok := matchAnyToken(rt.Name, tokens); ok {
				addCandidate(ApplicationAssetSuggestion{
					AssetKind:     "routine",
					AssetKey:      storage.AnnotationKeyRoutine(db.ServerID, db.Name, rt.SchemaName, rt.Name),
					DisplayName:   storage.QualifiedObjectName(rt.SchemaName, rt.Name),
					ServerName:    srv.Name,
					DatabaseName:  db.Name,
					SuggestedRole: "execute",
					Confidence:    "medium",
					ReasonCode:    "name_match",
					ReasonDetail:  tok,
				})
			}
		}
	}
	for srvID, prins := range resolver.prinsBySrv {
		srv := resolver.servers[srvID]
		for _, pr := range prins {
			if tok, ok := matchAnyToken(pr.Name, tokens); ok {
				dbName := ""
				for _, db := range resolver.allDBs {
					if db.ID == pr.DatabaseID {
						dbName = db.Name
						break
					}
				}
				addCandidate(ApplicationAssetSuggestion{
					AssetKind:     "principal",
					AssetKey:      storage.AnnotationKeyPrincipal(srvID, dbName, pr.Name),
					DisplayName:   pr.Name,
					ServerName:    srv.Name,
					DatabaseName:  dbName,
					SuggestedRole: "auth",
					Confidence:    "medium",
					ReasonCode:    "name_match",
					ReasonDetail:  tok,
				})
			}
		}
	}

	out := make([]ApplicationAssetSuggestion, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Confidence != out[j].Confidence {
			return out[i].Confidence == "high"
		}
		if out[i].AssetKind != out[j].AssetKind {
			return out[i].AssetKind < out[j].AssetKind
		}
		return strings.ToLower(out[i].DisplayName) < strings.ToLower(out[j].DisplayName)
	})
	if len(out) > 60 {
		out = out[:60]
	}
	return out, nil
}

// GetApplicationCoverageMatrix computes shared-asset blast radius and unmapped user databases across the workspace.
func (s *Service) GetApplicationCoverageMatrix() (ApplicationCoverageReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return ApplicationCoverageReport{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()

	apps, err := st.ListApplications(ctx, storage.ApplicationFilter{})
	if err != nil {
		return ApplicationCoverageReport{}, err
	}
	assets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		return ApplicationCoverageReport{}, err
	}
	resolver, err := loadCatalogResolver(ctx, st)
	if err != nil {
		return ApplicationCoverageReport{}, err
	}

	report := ApplicationCoverageReport{
		TotalApplications: len(apps),
		TotalMappedAssets: len(assets),
		ByKind:            map[string]int{},
		ByEnvironment:     map[string]int{},
		ByCriticality:     map[string]int{},
		ByLifecycle:       map[string]int{},
		SharedAssets:      []SharedAssetEntry{},
		UnmappedDatabases: []UnmappedDatabaseEntry{},
	}

	appByID := make(map[string]storage.ApplicationRecord, len(apps))
	for _, a := range apps {
		appByID[a.ID] = a
		report.ByKind[a.Kind]++
		if a.Environment != "" {
			report.ByEnvironment[a.Environment]++
		}
		report.ByCriticality[a.Criticality]++
		report.ByLifecycle[a.Lifecycle]++
	}

	type groupedAsset struct {
		sample storage.ApplicationAssetRecord
		refs   []ApplicationRef
	}
	bySig := make(map[string]*groupedAsset)
	coveredServers := make(map[string]bool)
	coveredDBKeys := make(map[string]bool)

	for _, a := range assets {
		sig := strings.ToLower(a.AssetKind + "|" + a.AssetKey)
		g, exists := bySig[sig]
		if !exists {
			g = &groupedAsset{sample: a}
			bySig[sig] = g
		}
		if ownerApp, ok := appByID[a.ApplicationID]; ok {
			g.refs = append(g.refs, ApplicationRef{
				ID:          ownerApp.ID,
				Name:        ownerApp.Name,
				Criticality: ownerApp.Criticality,
				UsageRole:   a.UsageRole,
			})
		}

		if a.AssetKind != "external" {
			if parsed, ok := storage.ParseAnnotationKey(a.AssetKind, a.AssetKey); ok {
				if a.AssetKind == "server" {
					coveredServers[parsed.ServerID] = true
				}
				if parsed.ServerID != "" && parsed.DatabaseName != "" {
					coveredDBKeys[strings.ToLower(storage.AnnotationKeyDatabase(parsed.ServerID, parsed.DatabaseName))] = true
				}
			}
		}
	}

	for _, g := range bySig {
		if len(g.refs) < 2 {
			continue
		}
		resolved := resolver.resolveAsset(g.sample, nil)
		sort.Slice(g.refs, func(i, j int) bool {
			return strings.ToLower(g.refs[i].Name) < strings.ToLower(g.refs[j].Name)
		})
		report.SharedAssets = append(report.SharedAssets, SharedAssetEntry{
			AssetKind:    g.sample.AssetKind,
			AssetKey:     g.sample.AssetKey,
			DisplayName:  g.sample.DisplayName,
			ServerName:   resolved.ServerName,
			DatabaseName: resolved.DatabaseName,
			Resolved:     resolved.Resolved,
			Applications: g.refs,
		})
	}
	sort.Slice(report.SharedAssets, func(i, j int) bool {
		if len(report.SharedAssets[i].Applications) != len(report.SharedAssets[j].Applications) {
			return len(report.SharedAssets[i].Applications) > len(report.SharedAssets[j].Applications)
		}
		return strings.ToLower(report.SharedAssets[i].DisplayName) < strings.ToLower(report.SharedAssets[j].DisplayName)
	})
	report.SharedAssetsCount = len(report.SharedAssets)

	for _, db := range resolver.allDBs {
		if _, isSys := appSystemDBNames[strings.ToLower(strings.TrimSpace(db.Name))]; isSys {
			continue
		}
		report.TotalUserDatabases++
		dbKey := storage.AnnotationKeyDatabase(db.ServerID, db.Name)
		if coveredServers[db.ServerID] || coveredDBKeys[strings.ToLower(dbKey)] {
			report.CoveredUserDatabases++
			continue
		}
		srv := resolver.servers[db.ServerID]
		report.UnmappedDatabases = append(report.UnmappedDatabases, UnmappedDatabaseEntry{
			ServerID:     db.ServerID,
			ServerName:   srv.Name,
			Engine:       string(srv.Engine),
			DatabaseID:   db.ID,
			DatabaseName: db.Name,
			AssetKey:     dbKey,
			SizeMB:       storage.RoundStorageMB(db.SizeMB),
		})
	}
	sort.Slice(report.UnmappedDatabases, func(i, j int) bool {
		if report.UnmappedDatabases[i].ServerName != report.UnmappedDatabases[j].ServerName {
			return strings.ToLower(report.UnmappedDatabases[i].ServerName) < strings.ToLower(report.UnmappedDatabases[j].ServerName)
		}
		return strings.ToLower(report.UnmappedDatabases[i].DatabaseName) < strings.ToLower(report.UnmappedDatabases[j].DatabaseName)
	})
	report.UncoveredUserDatabases = len(report.UnmappedDatabases)

	return report, nil
}

// FormatApplicationReport renders an application's footprint as Markdown or JSON, respecting host redaction policy.
func (s *Service) FormatApplicationReport(appID, format string) (string, error) {
	detail, err := s.GetApplicationDetail(appID)
	if err != nil {
		return "", err
	}

	var redactor *exporter.Redactor
	if s.currentPolicy().EnforceHostRedaction {
		var rErr error
		redactor, rErr = s.buildCatalogRedactor(s.baseContext())
		if rErr != nil {
			return "", fmt.Errorf("cannot build anonymization redactor: %w", rErr)
		}
		for _, item := range detail.Assets {
			if item.ServerName != "" {
				_ = redactor.AnonymizeHost(scanner.SanitizeSecrets(item.ServerName))
			}
			switch strings.ToLower(strings.TrimSpace(item.AssetKind)) {
			case "server":
				if item.DisplayName != "" {
					_ = redactor.AnonymizeHost(scanner.SanitizeSecrets(item.DisplayName))
				}
			case "principal":
				if item.DisplayName != "" {
					redactor.RegisterLogin(scanner.SanitizeSecrets(item.DisplayName))
				}
				if parsed, ok := storage.ParseAnnotationKey("principal", item.AssetKey); ok && parsed.ObjectOrRoutine != "" {
					redactor.RegisterLogin(scanner.SanitizeSecrets(parsed.ObjectOrRoutine))
				}
			}
		}
	}
	clean := func(v string) string {
		if v == "" {
			return v
		}
		if redactor != nil {
			return redactor.RedactText(v)
		}
		return scanner.SanitizeSecrets(v)
	}
	cleanHost := func(v string) string {
		if v == "" {
			return v
		}
		if redactor != nil {
			return redactor.AnonymizeHost(scanner.SanitizeSecrets(v))
		}
		return scanner.SanitizeSecrets(v)
	}
	cleanLogin := func(v string) string {
		if v == "" {
			return v
		}
		if redactor != nil {
			return redactor.AnonymizeLogin(scanner.SanitizeSecrets(v))
		}
		return scanner.SanitizeSecrets(v)
	}
	cleanKey := func(kind, key string) string {
		if key == "" {
			return key
		}
		if strings.EqualFold(strings.TrimSpace(kind), "principal") {
			if parsed, ok := storage.ParseAnnotationKey("principal", key); ok {
				return storage.AnnotationKeyPrincipal(clean(parsed.ServerID), clean(parsed.DatabaseName), cleanLogin(parsed.ObjectOrRoutine))
			}
		}
		return clean(key)
	}

	detail.Application.Name = clean(detail.Application.Name)
	if redactor != nil {
		if slug := storage.NormalizeApplicationSlug(detail.Application.Name); slug != "" {
			detail.Application.Slug = slug
		} else {
			detail.Application.Slug = clean(detail.Application.Slug)
		}
	}
	detail.Application.Owner = clean(detail.Application.Owner)
	detail.Application.RepoURL = clean(detail.Application.RepoURL)
	detail.Application.Notes = clean(detail.Application.Notes)
	if len(detail.Application.Tags) > 0 {
		tags := make([]string, len(detail.Application.Tags))
		for i, tag := range detail.Application.Tags {
			tags[i] = clean(tag)
		}
		detail.Application.Tags = tags
	}
	for i := range detail.Assets {
		detail.Assets[i].ServerName = cleanHost(detail.Assets[i].ServerName)
		detail.Assets[i].DatabaseName = clean(detail.Assets[i].DatabaseName)
		detail.Assets[i].AssetKey = cleanKey(detail.Assets[i].AssetKind, detail.Assets[i].AssetKey)
		switch strings.ToLower(strings.TrimSpace(detail.Assets[i].AssetKind)) {
		case "server":
			detail.Assets[i].DisplayName = cleanHost(detail.Assets[i].DisplayName)
		case "principal":
			detail.Assets[i].DisplayName = cleanLogin(detail.Assets[i].DisplayName)
		default:
			detail.Assets[i].DisplayName = clean(detail.Assets[i].DisplayName)
		}
		detail.Assets[i].Notes = clean(detail.Assets[i].Notes)
		if len(detail.Assets[i].SharedWithApps) > 0 {
			shared := make([]ApplicationRef, len(detail.Assets[i].SharedWithApps))
			for j, ref := range detail.Assets[i].SharedWithApps {
				ref.Name = clean(ref.Name)
				shared[j] = ref
			}
			detail.Assets[i].SharedWithApps = shared
		}
	}

	if strings.EqualFold(strings.TrimSpace(format), "json") {
		raw, err := json.MarshalIndent(detail, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal application report json: %w", err)
		}
		return string(raw) + "\n", nil
	}

	var b strings.Builder
	a := detail.Application
	fmt.Fprintf(&b, "# %s\n\n", a.Name)
	fmt.Fprintf(&b, "- **Kind:** %s\n", a.Kind)
	if a.Environment != "" {
		fmt.Fprintf(&b, "- **Environment:** %s\n", a.Environment)
	}
	fmt.Fprintf(&b, "- **Criticality:** %s\n", a.Criticality)
	fmt.Fprintf(&b, "- **Lifecycle:** %s\n", a.Lifecycle)
	if a.Owner != "" {
		fmt.Fprintf(&b, "- **Owner:** %s\n", a.Owner)
	}
	if a.RepoURL != "" {
		fmt.Fprintf(&b, "- **Repository / URL:** %s\n", a.RepoURL)
	}
	if len(a.Tags) > 0 {
		fmt.Fprintf(&b, "- **Tags:** %s\n", strings.Join(a.Tags, ", "))
	}
	if detail.Summary.EstimatedSizeMB > 0 {
		fmt.Fprintf(&b, "- **Estimated Storage:** %.2f MB\n", detail.Summary.EstimatedSizeMB)
	}
	if a.Notes != "" {
		fmt.Fprintf(&b, "\n## Notes\n\n%s\n", a.Notes)
	}

	fmt.Fprintf(&b, "\n## Mapped Assets (%d)\n\n", len(detail.Assets))
	if len(detail.Assets) == 0 {
		b.WriteString("_No assets mapped yet._\n")
		return b.String(), nil
	}
	b.WriteString("| Kind | Asset | Server | Database | Role | Size | Shared With | Notes |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, item := range detail.Assets {
		sharedNames := make([]string, 0, len(item.SharedWithApps))
		for _, ref := range item.SharedWithApps {
			sharedNames = append(sharedNames, ref.Name)
		}
		sizeStr := ""
		if item.SizeMB > 0 {
			sizeStr = fmt.Sprintf("%.2f MB", item.SizeMB)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
			item.AssetKind,
			mdCell(item.DisplayName),
			mdCell(item.ServerName),
			mdCell(item.DatabaseName),
			item.UsageRole,
			sizeStr,
			mdCell(strings.Join(sharedNames, ", ")),
			mdCell(item.Notes),
		)
	}
	return b.String(), nil
}

func mdCell(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|"), "\n", " ")
}
