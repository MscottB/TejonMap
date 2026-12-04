package bundle

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func buildSanitizedPayload(ds BundleDataset, anonymizeHosts bool) BundlePayload {
	var redactor *exporter.Redactor
	if anonymizeHosts {
		redactor = exporter.NewRedactorWithTargets(ds.Servers, nil, ds.Links, ds.Refs)
	}

	scrubText := func(s string) string {
		if s == "" {
			return ""
		}
		cleaned := sanitizeBundleText(s)
		if redactor != nil {
			cleaned = redactor.RedactText(cleaned)
		}
		return cleaned
	}
	scrubHost := func(s string) string {
		if s == "" {
			return ""
		}
		cleaned := sanitizeBundleText(s)
		if redactor != nil {
			return redactor.AnonymizeHost(cleaned)
		}
		return cleaned
	}
	scrubLogin := func(s string) string {
		if s == "" {
			return ""
		}
		cleaned := sanitizeBundleText(s)
		if redactor != nil {
			return redactor.AnonymizeLogin(cleaned)
		}
		return cleaned
	}

	scanTS := make(map[string]string, len(ds.ScanTimestamps)+len(ds.Servers))
	for k, v := range ds.ScanTimestamps {
		if k != "" && v != "" {
			scanTS[k] = v
		}
	}

	servers := make([]storage.ServerRecord, len(ds.Servers))
	for i, s := range ds.Servers {
		s.SavePassword = false
		clearServerOverrideFields(&s)
		s.Host = scrubHost(s.Host)
		s.Username = scrubLogin(s.Username)
		s.LastAuditJSON = scrubText(s.LastAuditJSON)
		if redactor != nil {
			s.Name = redactor.AnonymizeHost(s.Name)
			s.InstanceName = scrubText(s.InstanceName)
		}
		if scanTS[s.ID] == "" && s.LastScannedAt != "" {
			scanTS[s.ID] = s.LastScannedAt
		}
		servers[i] = s
	}

	databases := append([]storage.DatabaseRecord(nil), ds.Databases...)
	for i := range databases {
		databases[i].Owner = scrubLogin(databases[i].Owner)
		databases[i].MetadataJSON = scrubText(databases[i].MetadataJSON)
	}

	objects := append([]storage.DBObjectRecord(nil), ds.Objects...)
	for i := range objects {
		objects[i].Description = scrubText(objects[i].Description)
		objects[i].MetadataJSON = scrubText(objects[i].MetadataJSON)
	}

	columns := append([]storage.ColumnRecord(nil), ds.Columns...)
	for i := range columns {
		columns[i].DefaultExpr = scrubText(columns[i].DefaultExpr)
		columns[i].Description = scrubText(columns[i].Description)
		columns[i].CheckOrEnumValues = scrubText(columns[i].CheckOrEnumValues)
	}

	fks := append([]storage.ForeignKeyRecord(nil), ds.ForeignKeys...)

	routines := append([]storage.RoutineRecord(nil), ds.Routines...)
	for i := range routines {
		routines[i].Signature = scrubText(routines[i].Signature)
		routines[i].Description = scrubText(routines[i].Description)
		routines[i].Definition = scrubText(routines[i].Definition)
	}

	links := append([]storage.ExternalLinkRecord(nil), ds.Links...)
	for i := range links {
		links[i].Name = scrubText(links[i].Name)
		links[i].TargetRaw = scrubText(links[i].TargetRaw)
		links[i].TargetHost = scrubHost(links[i].TargetHost)
		links[i].TargetDB = scrubText(links[i].TargetDB)
		links[i].MetadataJSON = scrubText(links[i].MetadataJSON)
	}

	refs := append([]storage.CodeReferenceRecord(nil), ds.Refs...)
	for i := range refs {
		refs[i].TargetServerRaw = scrubHost(refs[i].TargetServerRaw)
		refs[i].TargetDBRaw = scrubText(refs[i].TargetDBRaw)
		refs[i].TargetSchemaRaw = scrubText(refs[i].TargetSchemaRaw)
		refs[i].TargetObjectRaw = scrubText(refs[i].TargetObjectRaw)
	}

	manualLinks := append([]storage.ManualLinkRecord(nil), ds.ManualLinks...)
	for i := range manualLinks {
		manualLinks[i].Label = scrubText(manualLinks[i].Label)
		manualLinks[i].Notes = scrubText(manualLinks[i].Notes)
	}

	presets := append([]storage.ContextPresetRecord(nil), ds.Presets...)
	for i := range presets {
		presets[i].Description = scrubText(presets[i].Description)
		presets[i].SelectionJSON = scrubText(presets[i].SelectionJSON)
	}

	annotations := append([]storage.AnnotationRecord(nil), ds.Annotations...)
	for i := range annotations {
		annotations[i].TargetKey = scrubText(annotations[i].TargetKey)
		annotations[i].Notes = scrubText(annotations[i].Notes)
	}

	var dependencies []storage.CatalogDependencyRecord
	if len(ds.Dependencies) > 0 {
		dependencies = append([]storage.CatalogDependencyRecord(nil), ds.Dependencies...)
		for i := range dependencies {
			dependencies[i].Notes = scrubText(dependencies[i].Notes)
			if strings.EqualFold(dependencies[i].TargetKind, "external") {
				dependencies[i].TargetKey = scrubText(dependencies[i].TargetKey)
			}
		}
	}

	var bookmarks []storage.CatalogBookmarkRecord
	if len(ds.Bookmarks) > 0 {
		bookmarks = append([]storage.CatalogBookmarkRecord(nil), ds.Bookmarks...)
		for i := range bookmarks {
			bookmarks[i].RecommendedAccount = scrubLogin(bookmarks[i].RecommendedAccount)
			bookmarks[i].Notes = scrubText(bookmarks[i].Notes)
		}
	}

	var savedQueries []storage.SavedQueryRecord
	if len(ds.SavedQueries) > 0 {
		savedQueries = append([]storage.SavedQueryRecord(nil), ds.SavedQueries...)
		for i := range savedQueries {
			savedQueries[i].Description = scrubText(savedQueries[i].Description)
			savedQueries[i].SQLText = scrubText(savedQueries[i].SQLText)
			savedQueries[i].RecommendedAccount = scrubLogin(savedQueries[i].RecommendedAccount)
		}
	}

	return BundlePayload{
		AnonymizedHosts: anonymizeHosts,
		Servers:         servers,
		Databases:       databases,
		Objects:         objects,
		Columns:         columns,
		ForeignKeys:     fks,
		Routines:        routines,
		Links:           links,
		Refs:            refs,
		ManualLinks:     manualLinks,
		Presets:         presets,
		Annotations:     annotations,
		Dependencies:    dependencies,
		Bookmarks:       bookmarks,
		SavedQueries:    savedQueries,
		ScanTimestamps:  scanTS,
	}
}

func marshalCanonicalPayload(p BundlePayload) ([]byte, error) {
	cp := BundlePayload{
		AnonymizedHosts: p.AnonymizedHosts,
		Servers:         nonNilSlice(p.Servers),
		Databases:       nonNilSlice(p.Databases),
		Objects:         nonNilSlice(p.Objects),
		Columns:         nonNilSlice(p.Columns),
		ForeignKeys:     nonNilSlice(p.ForeignKeys),
		Routines:        nonNilSlice(p.Routines),
		Links:           nonNilSlice(p.Links),
		Refs:            nonNilSlice(p.Refs),
		ManualLinks:     nonNilSlice(p.ManualLinks),
		Presets:         nonNilSlice(p.Presets),
		Annotations:     nonNilSlice(p.Annotations),
		ScanTimestamps:  p.ScanTimestamps,
	}
	if len(p.Dependencies) > 0 {
		cp.Dependencies = nonNilSlice(p.Dependencies)
		sort.Slice(cp.Dependencies, func(i, j int) bool {
			if cp.Dependencies[i].SourceKind != cp.Dependencies[j].SourceKind {
				return cp.Dependencies[i].SourceKind < cp.Dependencies[j].SourceKind
			}
			if cp.Dependencies[i].SourceKey != cp.Dependencies[j].SourceKey {
				return cp.Dependencies[i].SourceKey < cp.Dependencies[j].SourceKey
			}
			if cp.Dependencies[i].TargetKind != cp.Dependencies[j].TargetKind {
				return cp.Dependencies[i].TargetKind < cp.Dependencies[j].TargetKind
			}
			return cp.Dependencies[i].TargetKey < cp.Dependencies[j].TargetKey
		})
	}
	if len(p.Bookmarks) > 0 {
		cp.Bookmarks = nonNilSlice(p.Bookmarks)
		sort.Slice(cp.Bookmarks, func(i, j int) bool {
			if cp.Bookmarks[i].TargetKind != cp.Bookmarks[j].TargetKind {
				return cp.Bookmarks[i].TargetKind < cp.Bookmarks[j].TargetKind
			}
			return cp.Bookmarks[i].TargetID < cp.Bookmarks[j].TargetID
		})
	}
	if len(p.SavedQueries) > 0 {
		cp.SavedQueries = nonNilSlice(p.SavedQueries)
		sort.Slice(cp.SavedQueries, func(i, j int) bool {
			if cp.SavedQueries[i].ServerID != cp.SavedQueries[j].ServerID {
				return cp.SavedQueries[i].ServerID < cp.SavedQueries[j].ServerID
			}
			return cp.SavedQueries[i].ID < cp.SavedQueries[j].ID
		})
	}
	if cp.ScanTimestamps == nil {
		cp.ScanTimestamps = map[string]string{}
	}

	sort.Slice(cp.Servers, func(i, j int) bool { return cp.Servers[i].ID < cp.Servers[j].ID })
	sort.Slice(cp.Databases, func(i, j int) bool { return cp.Databases[i].ID < cp.Databases[j].ID })
	sort.Slice(cp.Objects, func(i, j int) bool { return cp.Objects[i].ID < cp.Objects[j].ID })
	sort.Slice(cp.Columns, func(i, j int) bool { return cp.Columns[i].ID < cp.Columns[j].ID })
	sort.Slice(cp.ForeignKeys, func(i, j int) bool { return cp.ForeignKeys[i].ID < cp.ForeignKeys[j].ID })
	sort.Slice(cp.Routines, func(i, j int) bool { return cp.Routines[i].ID < cp.Routines[j].ID })
	sort.Slice(cp.Links, func(i, j int) bool { return cp.Links[i].ID < cp.Links[j].ID })
	sort.Slice(cp.Refs, func(i, j int) bool { return cp.Refs[i].ID < cp.Refs[j].ID })
	sort.Slice(cp.ManualLinks, func(i, j int) bool { return cp.ManualLinks[i].ID < cp.ManualLinks[j].ID })
	sort.Slice(cp.Presets, func(i, j int) bool { return cp.Presets[i].ID < cp.Presets[j].ID })
	sort.Slice(cp.Annotations, func(i, j int) bool {
		if cp.Annotations[i].TargetKind != cp.Annotations[j].TargetKind {
			return cp.Annotations[i].TargetKind < cp.Annotations[j].TargetKind
		}
		if cp.Annotations[i].TargetKey != cp.Annotations[j].TargetKey {
			return cp.Annotations[i].TargetKey < cp.Annotations[j].TargetKey
		}
		return cp.Annotations[i].ID < cp.Annotations[j].ID
	})

	raw, err := json.Marshal(cp)
	if err != nil {
		return nil, fmt.Errorf("marshal canonical bundle payload: %w", err)
	}
	return raw, nil
}

func nonNilSlice[T any](in []T) []T {
	out := make([]T, len(in))
	copy(out, in)
	return out
}

func clearServerOverrideFields(s *storage.ServerRecord) {
	s.ROOverrideAllowed = false
	s.ROOverrideMode = ""
	s.ROOverrideExpiresAt = ""
	s.ROOverrideReason = ""
	s.ROOverrideTicket = ""
	s.ROOverrideActor = ""
	s.ROOverrideAcceptedAt = ""
	s.ROOverrideAuditCodes = ""
}

func sanitizeBundleText(s string) string {
	return scanner.SanitizeSecrets(s)
}
