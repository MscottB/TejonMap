package exporter

import (
	"fmt"
	"sort"
	"strings"

	"tejonmap/internal/analyzer"
	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

// ExportFormat identifies the rendered output format for AI context exports.
type ExportFormat string

const (
	FormatMarkdown ExportFormat = "markdown"
	FormatMermaid  ExportFormat = "mermaid"
	FormatJSON     ExportFormat = "json"
)

// PrivacySummary documents the privacy guarantees applied to an export.
type PrivacySummary struct {
	RowDataIncluded bool `json:"row_data_included"`
	SecretsRedacted bool `json:"secrets_redacted"`
	HostsAnonymized bool `json:"hosts_anonymized"`
}

// ExportRequest selects catalog items and formatting/redaction options for export.
type ExportRequest struct {
	ServerIDs          []string     `json:"server_ids"`
	DatabaseIDs        []string     `json:"database_ids"`
	ObjectIDs          []string     `json:"object_ids"`
	RoutineIDs         []string     `json:"routine_ids"`
	LinkIDs            []string     `json:"link_ids"`
	SavedQueryIDs      []string     `json:"saved_query_ids,omitempty"`
	IncludePermissions bool         `json:"include_permissions"`
	Format             ExportFormat `json:"format"`
	RedactHosts        bool         `json:"redact_hosts"`
}

// ExportDataset provides the catalog records needed to render an AI context export.
type ExportDataset struct {
	Servers      []storage.ServerRecord          `json:"servers"`
	Databases    []storage.DatabaseRecord        `json:"databases"`
	Objects      []storage.DBObjectRecord        `json:"objects"`
	Columns      []storage.ColumnRecord          `json:"columns"`
	ForeignKeys  []storage.ForeignKeyRecord      `json:"foreign_keys"`
	Routines     []storage.RoutineRecord         `json:"routines"`
	Links        []storage.ExternalLinkRecord    `json:"links"`
	Permissions  []storage.PermissionRecord      `json:"permissions"`
	Snapshots    []storage.SessionSnapshotRecord `json:"snapshots"`
	Annotations  []storage.AnnotationRecord      `json:"annotations"`
	SavedQueries []storage.SavedQueryRecord      `json:"saved_queries,omitempty"`
}

// ExportResult contains the rendered export content, size/token estimate, and privacy metadata.
type ExportResult struct {
	Content         string         `json:"content"`
	CharCount       int            `json:"char_count"`
	EstimatedTokens int            `json:"estimated_tokens"`
	PrivacySummary  PrivacySummary `json:"privacy_summary"`
}

// ExpandOneHopFK returns selectedObjectIDs plus all direct 1-hop foreign-key neighbor object IDs.
func ExpandOneHopFK(selectedObjectIDs []string, fks []storage.ForeignKeyRecord) []string {
	selected := make(map[string]struct{}, len(selectedObjectIDs))
	result := make([]string, 0, len(selectedObjectIDs))
	for _, id := range selectedObjectIDs {
		if id == "" {
			continue
		}
		if _, exists := selected[id]; exists {
			continue
		}
		selected[id] = struct{}{}
		result = append(result, id)
	}

	neighborSet := make(map[string]struct{})
	for _, fk := range fks {
		_, srcSelected := selected[fk.SrcObjectID]
		_, dstSelected := selected[fk.DstObjectID]
		if srcSelected && fk.DstObjectID != "" {
			if _, exists := selected[fk.DstObjectID]; !exists {
				neighborSet[fk.DstObjectID] = struct{}{}
			}
		}
		if dstSelected && fk.SrcObjectID != "" {
			if _, exists := selected[fk.SrcObjectID]; !exists {
				neighborSet[fk.SrcObjectID] = struct{}{}
			}
		}
	}

	neighbors := make([]string, 0, len(neighborSet))
	for id := range neighborSet {
		neighbors = append(neighbors, id)
	}
	sort.Strings(neighbors)
	return append(result, neighbors...)
}

// ExpandReferencingRoutines returns IDs of stored procedures, functions, or triggers
// that reference any of selectedObjectIDs (ignoring SQL comments).
func ExpandReferencingRoutines(
	selectedObjectIDs []string,
	objects []storage.DBObjectRecord,
	routines []storage.RoutineRecord,
) []string {
	if len(selectedObjectIDs) == 0 || len(objects) == 0 || len(routines) == 0 {
		return []string{}
	}

	objByID := make(map[string]storage.DBObjectRecord, len(objects))
	for _, obj := range objects {
		objByID[obj.ID] = obj
	}

	matched := make(map[string]struct{})
	for _, objID := range selectedObjectIDs {
		obj, ok := objByID[objID]
		if !ok || obj.Name == "" {
			continue
		}

		dbRoutines := make([]storage.RoutineRecord, 0, len(routines))
		sameSchemaRoutines := make([]storage.RoutineRecord, 0, len(routines))
		for _, rt := range routines {
			if obj.DatabaseID != "" && rt.DatabaseID != "" && rt.DatabaseID != obj.DatabaseID {
				continue
			}
			dbRoutines = append(dbRoutines, rt)
			if obj.SchemaName == "" || rt.SchemaName == "" || strings.EqualFold(rt.SchemaName, obj.SchemaName) {
				sameSchemaRoutines = append(sameSchemaRoutines, rt)
			}
		}

		if obj.SchemaName != "" {
			for _, hit := range analyzer.FindRoutinesReferencing(obj.SchemaName+"."+obj.Name, "", dbRoutines) {
				matched[hit.RoutineID] = struct{}{}
			}
			for _, hit := range analyzer.FindRoutinesReferencing(obj.Name, "", sameSchemaRoutines) {
				matched[hit.RoutineID] = struct{}{}
			}
		} else {
			for _, hit := range analyzer.FindRoutinesReferencing(obj.Name, "", dbRoutines) {
				matched[hit.RoutineID] = struct{}{}
			}
		}
	}

	out := make([]string, 0, len(matched))
	for id := range matched {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

type resolvedExport struct {
	servers      []storage.ServerRecord
	databases    []storage.DatabaseRecord
	objects      []storage.DBObjectRecord
	routines     []storage.RoutineRecord
	links        []storage.ExternalLinkRecord
	savedQueries []storage.SavedQueryRecord
	permissions  []storage.PermissionRecord
	serverByID  map[string]storage.ServerRecord
	dbByID      map[string]storage.DatabaseRecord
	objByID     map[string]storage.DBObjectRecord
	colsByObj   map[string][]storage.ColumnRecord
	fksBySrc    map[string][]storage.ForeignKeyRecord
	allFKs      []storage.ForeignKeyRecord
	anns        *annotationLookup
	redactor    *Redactor
	redactHosts bool
}

func (re *resolvedExport) scrubText(s string) string {
	if s == "" {
		return ""
	}
	if re.redactHosts {
		return re.redactor.RedactText(s)
	}
	return scanner.SanitizeSecrets(s)
}

func (re *resolvedExport) scrubHost(s string) string {
	if s == "" {
		return ""
	}
	if re.redactHosts {
		return re.redactor.AnonymizeHost(s)
	}
	return s
}

func (re *resolvedExport) scrubLogin(s string) string {
	if s == "" {
		return ""
	}
	if re.redactHosts {
		return re.redactor.AnonymizeLogin(s)
	}
	return s
}

// Render builds a privacy-safe AI context export in Markdown/DDL, Mermaid, or JSON format.
func Render(req ExportRequest, data ExportDataset) (ExportResult, error) {
	format := req.Format
	if format == "" {
		format = FormatMarkdown
	}
	switch format {
	case FormatMarkdown, FormatMermaid, FormatJSON:
	default:
		return ExportResult{}, fmt.Errorf("unsupported export format %q", req.Format)
	}

	re := prepareExport(req, data)

	var content string
	var err error
	switch format {
	case FormatMarkdown:
		content = renderMarkdown(re)
	case FormatMermaid:
		content = renderMermaid(re)
	case FormatJSON:
		content, err = renderJSON(re)
		if err != nil {
			return ExportResult{}, err
		}
	}

	return ExportResult{
		Content:         content,
		CharCount:       len(content),
		EstimatedTokens: (len(content) + 3) / 4,
		PrivacySummary: PrivacySummary{
			RowDataIncluded: false,
			SecretsRedacted: true,
			HostsAnonymized: req.RedactHosts,
		},
	}, nil
}

func prepareExport(req ExportRequest, data ExportDataset) *resolvedExport {
	serverByID := make(map[string]storage.ServerRecord, len(data.Servers))
	for _, s := range data.Servers {
		serverByID[s.ID] = s
	}
	dbByID := make(map[string]storage.DatabaseRecord, len(data.Databases))
	for _, d := range data.Databases {
		dbByID[d.ID] = d
	}
	objByID := make(map[string]storage.DBObjectRecord, len(data.Objects))
	for _, o := range data.Objects {
		objByID[o.ID] = o
	}

	selObjIDs := toSet(req.ObjectIDs)
	selRtIDs := toSet(req.RoutineIDs)
	selLinkIDs := toSet(req.LinkIDs)
	selSQIDs := toSet(req.SavedQueryIDs)
	selDBIDs := toSet(req.DatabaseIDs)
	selSrvIDs := toSet(req.ServerIDs)

	objects := make([]storage.DBObjectRecord, 0, len(selObjIDs))
	for _, o := range data.Objects {
		if _, ok := selObjIDs[o.ID]; ok {
			objects = append(objects, o)
			if o.DatabaseID != "" {
				selDBIDs[o.DatabaseID] = struct{}{}
			}
		}
	}
	sort.Slice(objects, func(i, j int) bool {
		if objects[i].SchemaName != objects[j].SchemaName {
			return objects[i].SchemaName < objects[j].SchemaName
		}
		if objects[i].Name != objects[j].Name {
			return objects[i].Name < objects[j].Name
		}
		return objects[i].ID < objects[j].ID
	})

	routines := make([]storage.RoutineRecord, 0, len(selRtIDs))
	for _, rt := range data.Routines {
		if _, ok := selRtIDs[rt.ID]; ok {
			routines = append(routines, rt)
			if rt.DatabaseID != "" {
				selDBIDs[rt.DatabaseID] = struct{}{}
			}
		}
	}
	sort.Slice(routines, func(i, j int) bool {
		if routines[i].SchemaName != routines[j].SchemaName {
			return routines[i].SchemaName < routines[j].SchemaName
		}
		if routines[i].Name != routines[j].Name {
			return routines[i].Name < routines[j].Name
		}
		return routines[i].ID < routines[j].ID
	})

	links := make([]storage.ExternalLinkRecord, 0, len(selLinkIDs))
	for _, l := range data.Links {
		if _, ok := selLinkIDs[l.ID]; ok {
			links = append(links, l)
			if l.SourceDatabaseID != "" {
				selDBIDs[l.SourceDatabaseID] = struct{}{}
			}
			if l.SourceServerID != "" {
				selSrvIDs[l.SourceServerID] = struct{}{}
			}
		}
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].Name != links[j].Name {
			return links[i].Name < links[j].Name
		}
		return links[i].ID < links[j].ID
	})

	savedQueries := make([]storage.SavedQueryRecord, 0, len(selSQIDs))
	for _, sq := range data.SavedQueries {
		if _, ok := selSQIDs[sq.ID]; ok {
			savedQueries = append(savedQueries, sq)
			if sq.DatabaseID != "" {
				selDBIDs[sq.DatabaseID] = struct{}{}
			}
			if sq.ServerID != "" {
				selSrvIDs[sq.ServerID] = struct{}{}
			}
		}
	}
	sort.Slice(savedQueries, func(i, j int) bool {
		if savedQueries[i].Title != savedQueries[j].Title {
			return savedQueries[i].Title < savedQueries[j].Title
		}
		return savedQueries[i].ID < savedQueries[j].ID
	})

	databases := make([]storage.DatabaseRecord, 0, len(selDBIDs))
	for _, db := range data.Databases {
		if _, ok := selDBIDs[db.ID]; ok {
			databases = append(databases, db)
			if db.ServerID != "" {
				selSrvIDs[db.ServerID] = struct{}{}
			}
		}
	}
	sort.Slice(databases, func(i, j int) bool {
		if databases[i].Name != databases[j].Name {
			return databases[i].Name < databases[j].Name
		}
		return databases[i].ID < databases[j].ID
	})

	servers := make([]storage.ServerRecord, 0, len(selSrvIDs))
	for _, srv := range data.Servers {
		if _, ok := selSrvIDs[srv.ID]; ok {
			servers = append(servers, srv)
		}
	}
	sort.Slice(servers, func(i, j int) bool {
		if servers[i].Name != servers[j].Name {
			return servers[i].Name < servers[j].Name
		}
		return servers[i].ID < servers[j].ID
	})

	colsByObj := make(map[string][]storage.ColumnRecord)
	for _, col := range data.Columns {
		if _, ok := selObjIDs[col.ObjectID]; ok {
			colsByObj[col.ObjectID] = append(colsByObj[col.ObjectID], col)
		}
	}
	for objID := range colsByObj {
		cols := colsByObj[objID]
		sort.Slice(cols, func(i, j int) bool {
			if cols[i].OrdinalPos != cols[j].OrdinalPos {
				return cols[i].OrdinalPos < cols[j].OrdinalPos
			}
			if cols[i].Name != cols[j].Name {
				return cols[i].Name < cols[j].Name
			}
			return cols[i].ID < cols[j].ID
		})
	}

	fksBySrc := make(map[string][]storage.ForeignKeyRecord)
	allFKs := make([]storage.ForeignKeyRecord, 0)
	sortedFKs := append([]storage.ForeignKeyRecord(nil), data.ForeignKeys...)
	sort.Slice(sortedFKs, func(i, j int) bool {
		if sortedFKs[i].ConstraintName != sortedFKs[j].ConstraintName {
			return sortedFKs[i].ConstraintName < sortedFKs[j].ConstraintName
		}
		return sortedFKs[i].ID < sortedFKs[j].ID
	})
	for _, fk := range sortedFKs {
		if _, ok := selObjIDs[fk.SrcObjectID]; ok {
			fksBySrc[fk.SrcObjectID] = append(fksBySrc[fk.SrcObjectID], fk)
			if _, dstOK := selObjIDs[fk.DstObjectID]; dstOK {
				allFKs = append(allFKs, fk)
			}
		}
	}

	var perms []storage.PermissionRecord
	if req.IncludePermissions {
		for _, p := range data.Permissions {
			_, srvOK := selSrvIDs[p.ServerID]
			_, dbOK := selDBIDs[p.DatabaseID]
			if srvOK || dbOK {
				perms = append(perms, p)
			}
		}
		sort.Slice(perms, func(i, j int) bool { return perms[i].ID < perms[j].ID })
	}

	return &resolvedExport{
		servers:      servers,
		databases:    databases,
		objects:      objects,
		routines:     routines,
		links:        links,
		savedQueries: savedQueries,
		permissions:  perms,
		serverByID:  serverByID,
		dbByID:      dbByID,
		objByID:     objByID,
		colsByObj:   colsByObj,
		fksBySrc:    fksBySrc,
		allFKs:      allFKs,
		anns:        newAnnotationLookup(data.Annotations),
		redactor:    NewRedactor(data.Servers, data.Snapshots),
		redactHosts: req.RedactHosts,
	}
}

func renderMarkdown(re *resolvedExport) string {
	var b strings.Builder
	b.WriteString("# TejonMap AI Context\n\n")
	b.WriteString(fmt.Sprintf("Privacy: 0 row data | secrets redacted | hosts anonymized: %t\n", re.redactHosts))

	if len(re.servers) > 0 {
		b.WriteString("\n## Servers\n")
		for _, srv := range re.servers {
			b.WriteString(fmt.Sprintf("- **%s** (`%s`, host: `%s`, target_key: `%s`)\n",
				re.scrubHost(srv.Name), srv.Engine, re.scrubHost(srv.Host), re.scrubText(serverTargetKey(srv))))
			for _, ann := range re.anns.forServer(srv) {
				b.WriteString(fmt.Sprintf("  - Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
		}
	}

	if len(re.databases) > 0 {
		b.WriteString("\n## Databases\n")
		for _, db := range re.databases {
			srv := re.serverByID[db.ServerID]
			srvLabel := db.ServerID
			if srv.ID != "" {
				srvLabel = re.scrubHost(srv.Name)
			}
			b.WriteString(fmt.Sprintf("- **%s** (server: `%s`, state: `%s`, target_key: `%s`)\n",
				db.Name, srvLabel, db.State, re.scrubText(databaseTargetKey(db, srv))))
			for _, ann := range re.anns.forDatabase(db, srv) {
				b.WriteString(fmt.Sprintf("  - Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
		}
	}

	if len(re.objects) > 0 {
		b.WriteString("\n## Tables & Views\n")
		for _, obj := range re.objects {
			db := re.dbByID[obj.DatabaseID]
			srv := re.serverByID[db.ServerID]
			objName := qualifiedName(obj.SchemaName, obj.Name)
			b.WriteString(fmt.Sprintf("\n### %s (`%s`, rows~%d)\n", objName, obj.ObjectType, obj.RowEstimate))
			b.WriteString(fmt.Sprintf("Target key: `%s`\n", re.scrubText(objectTargetKey(obj, db, srv))))
			if db.Name != "" {
				b.WriteString(fmt.Sprintf("Database: `%s` (server: `%s`)\n", db.Name, re.scrubHost(srv.Name)))
			}
			if obj.Description != "" {
				b.WriteString(fmt.Sprintf("Description: %s\n", re.scrubText(obj.Description)))
			}
			for _, ann := range re.anns.forObject(obj, db, srv) {
				b.WriteString(fmt.Sprintf("Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}

			cols := re.colsByObj[obj.ID]
			if len(cols) > 0 {
				b.WriteString("Columns:\n")
				for _, col := range cols {
					var parts []string
					parts = append(parts, fmt.Sprintf("`%s` %s", col.Name, col.DataType))
					if col.IsPK {
						parts = append(parts, "PK")
					}
					if col.IsNullable {
						parts = append(parts, "NULL")
					} else {
						parts = append(parts, "NOT NULL")
					}
					if col.DefaultExpr != "" {
						parts = append(parts, "DEFAULT "+re.scrubText(col.DefaultExpr))
					}
					if col.CheckOrEnumValues != "" {
						parts = append(parts, re.scrubText(col.CheckOrEnumValues))
					}
					parts = append(parts, fmt.Sprintf("target_key: `%s`", re.scrubText(columnTargetKey(col, obj, db, srv))))
					line := "- " + strings.Join(parts, " | ")
					if col.Description != "" {
						line += " — " + re.scrubText(col.Description)
					}
					b.WriteString(line + "\n")
					for _, ann := range re.anns.forColumn(col, obj, db, srv) {
						b.WriteString(fmt.Sprintf("  - Note: %s\n", formatAnnotation(ann, re.scrubText)))
					}
				}
			}

			fks := re.fksBySrc[obj.ID]
			if len(fks) > 0 {
				b.WriteString("Foreign Keys:\n")
				for _, fk := range fks {
					dstName := fk.DstObjectID
					if dstObj, ok := re.objByID[fk.DstObjectID]; ok {
						dstName = qualifiedName(dstObj.SchemaName, dstObj.Name)
					}
					b.WriteString(fmt.Sprintf("- `%s`: `%s` -> `%s(%s)`\n",
						fk.ConstraintName, fk.SrcColumn, dstName, fk.DstColumn))
				}
			}
		}
	}

	if len(re.routines) > 0 {
		b.WriteString("\n## Routines\n")
		for _, rt := range re.routines {
			db := re.dbByID[rt.DatabaseID]
			srv := re.serverByID[db.ServerID]
			b.WriteString(fmt.Sprintf("\n### %s (`%s`)\n", qualifiedName(rt.SchemaName, rt.Name), rt.RoutineType))
			b.WriteString(fmt.Sprintf("Target key: `%s`\n", re.scrubText(routineTargetKey(rt, db, srv))))
			if rt.Signature != "" {
				b.WriteString(fmt.Sprintf("Signature: `%s`\n", re.scrubText(rt.Signature)))
			}
			if rt.Description != "" {
				b.WriteString(fmt.Sprintf("Description: %s\n", re.scrubText(rt.Description)))
			}
			for _, ann := range re.anns.forRoutine(rt, db, srv) {
				b.WriteString(fmt.Sprintf("Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
			b.WriteString("```sql\n")
			defText := strings.TrimSpace(re.scrubText(rt.Definition))
			if rt.IsEncrypted && defText == "" {
				defText = "-- Definición encriptada en origen"
			}
			b.WriteString(defText)
			b.WriteString("\n```\n")
		}
	}

	if len(re.links) > 0 {
		b.WriteString("\n## External Links\n")
		for _, lnk := range re.links {
			b.WriteString(fmt.Sprintf("- **%s** (`%s`, provider: `%s`, target_host: `%s`, target_db: `%s`, target_raw: `%s`)\n",
				re.scrubText(lnk.Name), lnk.LinkType, lnk.Provider, re.scrubHost(lnk.TargetHost), re.scrubText(lnk.TargetDB), re.scrubText(lnk.TargetRaw)))
		}
	}

	if len(re.savedQueries) > 0 {
		b.WriteString("\n## Saved Read-Only Queries\n")
		for _, sq := range re.savedQueries {
			b.WriteString(fmt.Sprintf("\n### %s", sq.Title))
			if sq.DatabaseName != "" {
				b.WriteString(fmt.Sprintf(" (`%s`)", sq.DatabaseName))
			}
			b.WriteByte('\n')
			if sq.GroupName != "" || len(sq.Tags) > 0 {
				b.WriteString(fmt.Sprintf("Group: `%s` | Tags: `%s`\n", sq.GroupName, strings.Join(sq.Tags, ", ")))
			}
			if sq.Description != "" {
				b.WriteString(fmt.Sprintf("Description: %s\n", re.scrubText(sq.Description)))
			}
			b.WriteString("```sql\n")
			b.WriteString(strings.TrimSpace(re.scrubText(sq.SQLText)))
			b.WriteString("\n```\n")
		}
	}

	if len(re.permissions) > 0 {
		b.WriteString("\n## Permissions\n")
		for _, p := range re.permissions {
			b.WriteString(fmt.Sprintf("- principal `%s`: `%s %s` on `%s %s`\n",
				re.scrubLogin(p.PrincipalID), p.State, p.PermissionName, p.ScopeType, re.scrubText(p.ObjectName)))
		}
	}

	return b.String()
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
	return l.match("server", srv.ID, srv.Name)
}

func (l *annotationLookup) forDatabase(db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	return l.match("database",
		db.ID,
		joinScoped("/", srv.ID, db.Name),
		joinScoped("/", srv.ID, db.ID),
		joinScoped("/", srv.Name, db.Name),
	)
}

func (l *annotationLookup) forObject(obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	qName := qualifiedName(obj.SchemaName, obj.Name)
	return l.match("object",
		obj.ID,
		joinScoped("/", srv.ID, db.Name, qName),
		joinScoped("/", srv.ID, db.Name, obj.SchemaName, obj.Name),
		joinScoped("/", srv.ID, db.ID, qName),
		joinScoped("/", srv.ID, db.ID, obj.SchemaName, obj.Name),
		joinScoped("/", srv.Name, db.Name, qName),
		joinScoped("/", srv.Name, db.Name, obj.SchemaName, obj.Name),
	)
}

func (l *annotationLookup) forColumn(col storage.ColumnRecord, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) []storage.AnnotationRecord {
	qCol := qualifiedName(obj.SchemaName, obj.Name)
	if col.Name != "" {
		qCol = joinScoped(".", qCol, col.Name)
	}
	return l.match("column",
		col.ID,
		joinScoped("/", srv.ID, db.Name, qCol),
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
	qName := qualifiedName(rt.SchemaName, rt.Name)
	return l.match("routine",
		rt.ID,
		joinScoped("/", srv.ID, db.Name, qName),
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

func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item != "" {
			m[item] = struct{}{}
		}
	}
	return m
}

func qualifiedName(schema, name string) string {
	if schema == "" {
		return name
	}
	if name == "" {
		return schema
	}
	return schema + "." + name
}

func joinScoped(sep string, parts ...string) string {
	trimmed := make([]string, 0, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v == "" {
			return ""
		}
		trimmed = append(trimmed, v)
	}
	return strings.Join(trimmed, sep)
}

func serverTargetKey(srv storage.ServerRecord) string {
	if srv.ID != "" {
		return srv.ID
	}
	return srv.Name
}

func databaseTargetKey(db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := joinScoped("/", srv.ID, db.Name); k != "" {
		return k
	}
	return db.ID
}

func objectTargetKey(obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := joinScoped("/", srv.ID, db.Name, qualifiedName(obj.SchemaName, obj.Name)); k != "" {
		return k
	}
	return obj.ID
}

func columnTargetKey(col storage.ColumnRecord, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if qObj := qualifiedName(obj.SchemaName, obj.Name); qObj != "" && col.Name != "" {
		if k := joinScoped("/", srv.ID, db.Name, qObj+"."+col.Name); k != "" {
			return k
		}
	}
	return col.ID
}

func routineTargetKey(rt storage.RoutineRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := joinScoped("/", srv.ID, db.Name, qualifiedName(rt.SchemaName, rt.Name)); k != "" {
		return k
	}
	return rt.ID
}
