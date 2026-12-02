package bundle

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

var (
	kvAPIKeyRe   = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?api_?key)\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s;'"]+)`)
	jsonSecretRe = regexp.MustCompile(`(?i)("([^"]*(?:password|pwd|secret|token|api_?key)[^"]*)"\s*:\s*)"([^"]*)"`)
)

func buildSanitizedPayload(ds BundleDataset, anonymizeHosts bool) BundlePayload {
	var redactor *exporter.Redactor
	if anonymizeHosts {
		redactor = exporter.NewRedactor(ds.Servers, nil)
		// Pre-register all external link hosts and code-reference target servers before
		// scrubbing routines, objects, columns, presets, and annotations so SQL bodies
		// referencing uncataloged linked servers are anonymized deterministically.
		linkHosts := make([]string, 0, len(ds.Links)*2+len(ds.Refs))
		for _, lnk := range ds.Links {
			if h := strings.TrimSpace(lnk.TargetHost); h != "" {
				linkHosts = append(linkHosts, h)
			}
			if h := extractHostFromTargetRaw(lnk.TargetRaw); h != "" {
				linkHosts = append(linkHosts, h)
			}
		}
		for _, ref := range ds.Refs {
			if h := strings.TrimSpace(ref.TargetServerRaw); h != "" {
				linkHosts = append(linkHosts, h)
			}
		}
		sort.Slice(linkHosts, func(i, j int) bool {
			li, lj := strings.ToLower(linkHosts[i]), strings.ToLower(linkHosts[j])
			if li != lj {
				return li < lj
			}
			return linkHosts[i] < linkHosts[j]
		})
		for _, h := range linkHosts {
			redactor.RegisterHost(h)
		}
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

	return BundlePayload{
		Servers:        servers,
		Databases:      databases,
		Objects:        objects,
		Columns:        columns,
		ForeignKeys:    fks,
		Routines:       routines,
		Links:          links,
		Refs:           refs,
		ManualLinks:    manualLinks,
		Presets:        presets,
		Annotations:    annotations,
		ScanTimestamps: scanTS,
	}
}

func marshalCanonicalPayload(p BundlePayload) ([]byte, error) {
	cp := BundlePayload{
		Servers:        nonNilSlice(p.Servers),
		Databases:      nonNilSlice(p.Databases),
		Objects:        nonNilSlice(p.Objects),
		Columns:        nonNilSlice(p.Columns),
		ForeignKeys:    nonNilSlice(p.ForeignKeys),
		Routines:       nonNilSlice(p.Routines),
		Links:          nonNilSlice(p.Links),
		Refs:           nonNilSlice(p.Refs),
		ManualLinks:    nonNilSlice(p.ManualLinks),
		Presets:        nonNilSlice(p.Presets),
		Annotations:    nonNilSlice(p.Annotations),
		ScanTimestamps: p.ScanTimestamps,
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

func sanitizeBundleText(s string) string {
	cleaned := scanner.SanitizeSecrets(s)
	cleaned = kvAPIKeyRe.ReplaceAllString(cleaned, "${1}${2}=***REDACTED***")
	cleaned = jsonSecretRe.ReplaceAllString(cleaned, `${1}"***REDACTED***"`)
	return cleaned
}

func extractHostFromTargetRaw(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, "=") || strings.Contains(trimmed, ";") {
		parts := strings.Split(trimmed, ";")
		if len(parts) == 1 && !strings.Contains(trimmed, ";") {
			parts = strings.Fields(trimmed)
		}
		for _, part := range parts {
			idx := strings.IndexByte(part, '=')
			if idx <= 0 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(part[:idx]))
			val := strings.Trim(strings.TrimSpace(part[idx+1:]), `"'`)
			switch key {
			case "server", "data source", "host", "hostaddr", "addr", "address", "network address":
				if isHostLike(val) {
					return val
				}
			}
		}
		return ""
	}
	if isHostLike(trimmed) {
		return trimmed
	}
	return ""
}

func isHostLike(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n;='\"()[]/*") {
		return false
	}
	return true
}
