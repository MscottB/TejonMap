package exporter

import (
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

type jsonDependency struct {
	TargetKind string `json:"target_kind"`
	Target     string `json:"target"`
	Notes      string `json:"notes,omitempty"`
}

type dependencyLookup struct {
	bySourceKey map[string][]storage.CatalogDependencyRecord
	allServers  map[string]storage.ServerRecord
}

func newDependencyLookup(deps []storage.CatalogDependencyRecord, allServers []storage.ServerRecord) *dependencyLookup {
	l := &dependencyLookup{
		bySourceKey: make(map[string][]storage.CatalogDependencyRecord, len(deps)),
		allServers:  make(map[string]storage.ServerRecord, len(allServers)),
	}
	for _, srv := range allServers {
		l.allServers[srv.ID] = srv
	}
	sorted := append([]storage.CatalogDependencyRecord(nil), deps...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].SourceKind != sorted[j].SourceKind {
			return sorted[i].SourceKind < sorted[j].SourceKind
		}
		if sorted[i].SourceKey != sorted[j].SourceKey {
			return sorted[i].SourceKey < sorted[j].SourceKey
		}
		if sorted[i].TargetKind != sorted[j].TargetKind {
			return sorted[i].TargetKind < sorted[j].TargetKind
		}
		if sorted[i].TargetKey != sorted[j].TargetKey {
			return sorted[i].TargetKey < sorted[j].TargetKey
		}
		return sorted[i].ID < sorted[j].ID
	})
	for _, d := range sorted {
		k := strings.ToLower(strings.TrimSpace(d.SourceKind)) + "|" + strings.ToLower(strings.TrimSpace(d.SourceKey))
		l.bySourceKey[k] = append(l.bySourceKey[k], d)
	}
	return l
}

func (l *dependencyLookup) match(kind string, candidateKeys ...string) []storage.CatalogDependencyRecord {
	if l == nil {
		return nil
	}
	var out []storage.CatalogDependencyRecord
	seen := make(map[string]struct{})
	normKind := strings.ToLower(strings.TrimSpace(kind))
	for _, rawKey := range candidateKeys {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if k == "" {
			continue
		}
		for _, dep := range l.bySourceKey[normKind+"|"+k] {
			uniq := dep.ID
			if uniq == "" {
				uniq = dep.SourceKind + "|" + dep.SourceKey + "|" + dep.TargetKind + "|" + dep.TargetKey
			}
			if _, ok := seen[uniq]; ok {
				continue
			}
			seen[uniq] = struct{}{}
			out = append(out, dep)
		}
	}
	return out
}

func (l *dependencyLookup) forDatabase(db storage.DatabaseRecord, srv storage.ServerRecord) []storage.CatalogDependencyRecord {
	return l.match("database", storage.AnnotationKeyDatabase(srv.ID, db.Name), db.ID)
}

func (l *dependencyLookup) forObject(obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.CatalogDependencyRecord {
	return l.match("object", storage.AnnotationKeyObject(srv.ID, db.Name, obj.SchemaName, obj.Name), obj.ID)
}

func (l *dependencyLookup) forColumn(col storage.ColumnRecord, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.CatalogDependencyRecord {
	return l.match("column", storage.AnnotationKeyColumn(srv.ID, db.Name, obj.SchemaName, obj.Name, col.Name), col.ID)
}

func (l *dependencyLookup) forRoutine(rt storage.RoutineRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.CatalogDependencyRecord {
	return l.match("routine", storage.AnnotationKeyRoutine(srv.ID, db.Name, rt.SchemaName, rt.Name), rt.ID)
}

// formatDependencyTarget resolves a canonical target key into a human-readable
// label ("server / db / schema.table.col") and runs host anonymization/secret redaction.
func (l *dependencyLookup) formatDependencyTarget(dep storage.CatalogDependencyRecord, re *resolvedExport) string {
	kind := strings.ToLower(strings.TrimSpace(dep.TargetKind))
	rawKey := strings.TrimSpace(dep.TargetKey)
	if kind == "external" || rawKey == "" {
		return re.scrubText(rawKey)
	}
	parsed, ok := storage.ParseAnnotationKey(kind, rawKey)
	if !ok {
		return re.scrubText(rawKey)
	}
	srvName := parsed.ServerID
	if srv, exists := l.allServers[parsed.ServerID]; exists && strings.TrimSpace(srv.Name) != "" {
		srvName = re.scrubHost(srv.Name)
	} else {
		srvName = re.scrubHost(srvName)
	}
	parts := []string{srvName}
	if parsed.DatabaseName != "" {
		parts = append(parts, re.scrubText(parsed.DatabaseName))
	}
	if parsed.ObjectOrRoutine != "" {
		qObj := storage.QualifiedObjectName(parsed.SchemaName, parsed.ObjectOrRoutine)
		if parsed.ColumnName != "" {
			qObj += "." + parsed.ColumnName
		}
		parts = append(parts, re.scrubText(qObj))
	}
	return strings.Join(parts, " / ")
}

func (l *dependencyLookup) formatMarkdownLines(deps []storage.CatalogDependencyRecord, indent string, re *resolvedExport) string {
	if len(deps) == 0 {
		return ""
	}
	var b strings.Builder
	for _, dep := range deps {
		target := l.formatDependencyTarget(dep, re)
		note := re.scrubText(strings.TrimSpace(dep.Notes))
		if note != "" {
			b.WriteString(fmt.Sprintf("%s- Depende de: %s — %s\n", indent, target, note))
		} else {
			b.WriteString(fmt.Sprintf("%s- Depende de: %s\n", indent, target))
		}
	}
	return b.String()
}

func (l *dependencyLookup) toJSONDependencies(deps []storage.CatalogDependencyRecord, re *resolvedExport) []jsonDependency {
	if len(deps) == 0 {
		return nil
	}
	out := make([]jsonDependency, 0, len(deps))
	for _, dep := range deps {
		out = append(out, jsonDependency{
			TargetKind: dep.TargetKind,
			Target:     l.formatDependencyTarget(dep, re),
			Notes:      re.scrubText(strings.TrimSpace(dep.Notes)),
		})
	}
	return out
}

type annotationLookup struct {
	byKindKey map[string][]storage.AnnotationRecord
}

func newAnnotationLookup(anns []storage.AnnotationRecord) *annotationLookup {
	l := &annotationLookup{
		byKindKey: make(map[string][]storage.AnnotationRecord, len(anns)),
	}
	for _, a := range anns {
		k := strings.ToLower(strings.TrimSpace(a.TargetKind)) + "|" + strings.ToLower(strings.TrimSpace(a.TargetKey))
		l.byKindKey[k] = append(l.byKindKey[k], a)
	}
	return l
}

func (l *annotationLookup) match(kind string, candidateKeys ...string) []storage.AnnotationRecord {
	var out []storage.AnnotationRecord
	seen := make(map[string]struct{})
	normKind := strings.ToLower(kind)
	for _, key := range candidateKeys {
		trimmed := strings.ToLower(strings.TrimSpace(key))
		if trimmed == "" {
			continue
		}
		for _, a := range l.byKindKey[normKind+"|"+trimmed] {
			idKey := a.ID
			if idKey == "" {
				idKey = a.TargetKind + "|" + a.TargetKey + "|" + a.Notes
			}
			if _, ok := seen[idKey]; ok {
				continue
			}
			seen[idKey] = struct{}{}
			out = append(out, a)
		}
	}
	return out
}

func (l *annotationLookup) forServer(srv storage.ServerRecord) []storage.AnnotationRecord {
	return l.match("server", storage.AnnotationKeyServer(srv.ID), srv.Name)
}

func (l *annotationLookup) forDatabase(db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	return l.match("database",
		db.ID,
		storage.AnnotationKeyDatabase(srv.ID, db.Name),
		joinScoped("/", srv.ID, db.ID),
		joinScoped("/", srv.Name, db.Name),
	)
}

func (l *annotationLookup) forObject(obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	qName := storage.QualifiedObjectName(obj.SchemaName, obj.Name)
	return l.match("object",
		obj.ID,
		storage.AnnotationKeyObject(srv.ID, db.Name, obj.SchemaName, obj.Name),
		joinScoped("/", srv.ID, db.Name, obj.SchemaName, obj.Name),
		joinScoped("/", srv.ID, db.ID, qName),
		joinScoped("/", srv.ID, db.ID, obj.SchemaName, obj.Name),
		joinScoped("/", srv.Name, db.Name, qName),
		joinScoped("/", srv.Name, db.Name, obj.SchemaName, obj.Name),
	)
}

func (l *annotationLookup) forColumn(col storage.ColumnRecord, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	qCol := storage.QualifiedObjectName(obj.SchemaName, obj.Name)
	if col.Name != "" {
		qCol = joinScoped(".", qCol, col.Name)
	}
	return l.match("column",
		col.ID,
		storage.AnnotationKeyColumn(srv.ID, db.Name, obj.SchemaName, obj.Name, col.Name),
		joinScoped("/", srv.ID, db.Name, obj.SchemaName, obj.Name, col.Name),
		joinScoped("/", srv.ID, db.ID, qCol),
		joinScoped("/", srv.ID, db.ID, obj.SchemaName, obj.Name, col.Name),
		joinScoped("/", srv.Name, db.Name, qCol),
		joinScoped("/", srv.Name, db.Name, obj.SchemaName, obj.Name, col.Name),
		joinScoped("/", obj.ID, col.Name),
		joinScoped(".", obj.ID, col.Name),
	)
}

func (l *annotationLookup) forRoutine(rt storage.RoutineRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	qName := storage.QualifiedObjectName(rt.SchemaName, rt.Name)
	return l.match("routine",
		rt.ID,
		storage.AnnotationKeyRoutine(srv.ID, db.Name, rt.SchemaName, rt.Name),
		joinScoped("/", srv.ID, db.Name, rt.SchemaName, rt.Name),
		joinScoped("/", srv.ID, db.ID, qName),
		joinScoped("/", srv.ID, db.ID, rt.SchemaName, rt.Name),
		joinScoped("/", srv.Name, db.Name, qName),
		joinScoped("/", srv.Name, db.Name, rt.SchemaName, rt.Name),
	)
}

func formatAnnotation(ann storage.AnnotationRecord, scrub func(string) string) string {
	notes := scrub(ann.Notes)
	if ann.Source == "ai_draft" {
		return "[borrador IA] " + notes
	}
	return notes
}

func toJSONAnnotations(anns []storage.AnnotationRecord, scrub func(string) string) []jsonAnnotation {
	out := make([]jsonAnnotation, 0, len(anns))
	for _, a := range anns {
		tag := ""
		if a.Source == "ai_draft" {
			tag = "[borrador IA]"
		}
		out = append(out, jsonAnnotation{
			TargetKind: a.TargetKind,
			TargetKey:  scrub(a.TargetKey),
			Source:     a.Source,
			Tag:        tag,
			Notes:      scrub(a.Notes),
			Display:    formatAnnotation(a, scrub),
		})
	}
	return out
}
