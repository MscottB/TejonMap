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
	FormatMSchema  ExportFormat = "mschema"
	FormatMermaid  ExportFormat = "mermaid"
	FormatJSON     ExportFormat = "json"
)

const (
	RoutineModeFull    = "full"
	RoutineModeSummary = "summary"
)

// PrivacySummary documents the privacy guarantees applied to an export.
type PrivacySummary struct {
	RowDataIncluded       bool   `json:"row_data_included"`
	SecretsRedacted       bool   `json:"secrets_redacted"`
	SecretsRedactionScope string `json:"secrets_redaction_scope,omitempty"`
	HostsAnonymized       bool   `json:"hosts_anonymized"`
}

// ExportRequest selects catalog items and formatting/redaction options for export.
type ExportRequest struct {
	ServerIDs          []string     `json:"server_ids"`
	DatabaseIDs        []string     `json:"database_ids"`
	ObjectIDs          []string     `json:"object_ids"`
	RoutineIDs         []string     `json:"routine_ids"`
	LinkIDs            []string     `json:"link_ids"`
	SavedQueryIDs            []string     `json:"saved_query_ids,omitempty"`
	IncludePermissions       bool         `json:"include_permissions"`
	IncludeInferredRelations bool         `json:"include_inferred_relations,omitempty"`
	RoutineMode              string       `json:"routine_mode,omitempty"`
	OmitTargetKeys           bool         `json:"omit_target_keys,omitempty"`
	DomainRules              string       `json:"domain_rules,omitempty"`
	UserGoal                 string       `json:"user_goal,omitempty"`
	Format                   ExportFormat `json:"format"`
	RedactHosts              bool         `json:"redact_hosts"`
	PromptPrefix             string       `json:"prompt_prefix,omitempty"`
}

// ExportDataset provides the catalog records needed to render an AI context export.
type ExportDataset struct {
	Servers        []storage.ServerRecord          `json:"servers"`
	Databases      []storage.DatabaseRecord        `json:"databases"`
	Objects        []storage.DBObjectRecord        `json:"objects"`
	Columns        []storage.ColumnRecord          `json:"columns"`
	ForeignKeys    []storage.ForeignKeyRecord      `json:"foreign_keys"`
	Routines       []storage.RoutineRecord         `json:"routines"`
	Links          []storage.ExternalLinkRecord    `json:"links"`
	AllLinks       []storage.ExternalLinkRecord    `json:"-"`
	CodeReferences []storage.CodeReferenceRecord   `json:"-"`
	Principals     []storage.PrincipalRecord       `json:"-"`
	Permissions    []storage.PermissionRecord      `json:"permissions"`
	Snapshots      []storage.SessionSnapshotRecord   `json:"snapshots"`
	Annotations    []storage.AnnotationRecord        `json:"annotations"`
	Dependencies      []storage.CatalogDependencyRecord `json:"dependencies,omitempty"`
	SavedQueries      []storage.SavedQueryRecord        `json:"saved_queries,omitempty"`
	InferredRelations []analyzer.InferredRelation       `json:"-"`
}

// ExportItemWeight estimates how many tokens a single selected item contributes to the export.
type ExportItemWeight struct {
	Kind            string `json:"kind"` // "object" | "routine" | "saved_query" | "link"
	ID              string `json:"id"`
	Label           string `json:"label"`
	EstimatedTokens int    `json:"estimated_tokens"`
	Percent         int    `json:"percent"`
}

// ExportHealth summarizes quality and token balance metrics for the rendered AI context.
type ExportHealth struct {
	TotalTables      int    `json:"total_tables"`
	TotalRoutines    int    `json:"total_routines"`
	TablesWithNotes  int    `json:"tables_with_notes"`
	DeclaredFKCount  int    `json:"declared_fk_count"`
	InferredRelCount int    `json:"inferred_rel_count"`
	RoutineTokenPct  int    `json:"routine_token_pct"`
	RoutineMode      string `json:"routine_mode"`
}

// ExportResult contains the rendered export content, size/token estimate, weights, health, and privacy metadata.
type ExportResult struct {
	Content         string             `json:"content"`
	CharCount       int                `json:"char_count"`
	EstimatedTokens int                `json:"estimated_tokens"`
	PrivacySummary  PrivacySummary     `json:"privacy_summary"`
	ItemWeights     []ExportItemWeight `json:"item_weights,omitempty"`
	Health          ExportHealth       `json:"health"`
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
	colsByObj          map[string][]storage.ColumnRecord
	fksBySrc           map[string][]storage.ForeignKeyRecord
	fksByDst           map[string][]storage.ForeignKeyRecord
	allFKs             []storage.ForeignKeyRecord
	inferredRelations  []analyzer.InferredRelation
	commonJoinPatterns []string
	selObjIDs          map[string]struct{}
	anns               *annotationLookup
	deps               *dependencyLookup
	redactor           *Redactor
	redactHosts        bool
	routineMode        string
	omitTargetKeys     bool
	domainRules        string
	userGoal           string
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
	case FormatMarkdown, FormatMSchema, FormatMermaid, FormatJSON:
	default:
		return ExportResult{}, fmt.Errorf("unsupported export format %q", req.Format)
	}

	re := prepareExport(req, data)

	var content string
	var err error
	switch format {
	case FormatMarkdown:
		content = renderMarkdown(re)
	case FormatMSchema:
		content = renderMSchema(re)
	case FormatMermaid:
		content = renderMermaid(re)
	case FormatJSON:
		content, err = renderJSON(re)
		if err != nil {
			return ExportResult{}, err
		}
	}

	totalTokens := (len(content) + 3) / 4
	weights, health := computeWeightsAndHealth(re, format, totalTokens)

	return ExportResult{
		Content:         content,
		CharCount:       len(content),
		EstimatedTokens: totalTokens,
		PrivacySummary: PrivacySummary{
			RowDataIncluded:       false,
			SecretsRedacted:       true,
			SecretsRedactionScope: "known_patterns",
			HostsAnonymized:       req.RedactHosts,
		},
		ItemWeights: weights,
		Health:      health,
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
	fksByDst := make(map[string][]storage.ForeignKeyRecord)
	allFKs := make([]storage.ForeignKeyRecord, 0)
	sortedFKs := append([]storage.ForeignKeyRecord(nil), data.ForeignKeys...)
	sort.Slice(sortedFKs, func(i, j int) bool {
		if sortedFKs[i].ConstraintName != sortedFKs[j].ConstraintName {
			return sortedFKs[i].ConstraintName < sortedFKs[j].ConstraintName
		}
		return sortedFKs[i].ID < sortedFKs[j].ID
	})
	for _, fk := range sortedFKs {
		_, srcOK := selObjIDs[fk.SrcObjectID]
		_, dstOK := selObjIDs[fk.DstObjectID]
		if srcOK {
			fksBySrc[fk.SrcObjectID] = append(fksBySrc[fk.SrcObjectID], fk)
			if dstOK {
				allFKs = append(allFKs, fk)
			}
		}
		if dstOK {
			fksByDst[fk.DstObjectID] = append(fksByDst[fk.DstObjectID], fk)
		}
	}

	var inferredRels []analyzer.InferredRelation
	var joinPatterns []string
	if req.IncludeInferredRelations && len(data.InferredRelations) > 0 {
		bothSel := make([]analyzer.InferredRelation, 0)
		oneSel := make([]analyzer.InferredRelation, 0)
		for _, r := range data.InferredRelations {
			if r.Source == "fk" {
				continue
			}
			_, sOK := selObjIDs[r.SrcObjectID]
			_, dOK := selObjIDs[r.DstObjectID]
			if sOK && dOK {
				bothSel = append(bothSel, r)
			} else if sOK || dOK {
				oneSel = append(oneSel, r)
			}
		}
		inferredRels = append(bothSel, oneSel...)
		seenSnip := make(map[string]struct{})
		for _, r := range inferredRels {
			snip := strings.TrimSpace(r.JoinSnippet)
			if snip == "" {
				continue
			}
			low := strings.ToLower(snip)
			if _, dup := seenSnip[low]; dup {
				continue
			}
			seenSnip[low] = struct{}{}
			joinPatterns = append(joinPatterns, snip)
			if len(joinPatterns) >= 10 {
				break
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

	preRegLinks := data.AllLinks
	if len(preRegLinks) == 0 {
		preRegLinks = data.Links
	} else if len(links) > 0 {
		preRegLinks = append(append([]storage.ExternalLinkRecord(nil), preRegLinks...), links...)
	}

	redactor := NewRedactorWithTargets(data.Servers, data.Snapshots, preRegLinks, data.CodeReferences)
	redactor.RegisterPrincipals(data.Principals)

	routineMode := RoutineModeFull
	if strings.EqualFold(strings.TrimSpace(req.RoutineMode), RoutineModeSummary) {
		routineMode = RoutineModeSummary
	}

	return &resolvedExport{
		servers:            servers,
		databases:          databases,
		objects:            objects,
		routines:           routines,
		links:              links,
		savedQueries:       savedQueries,
		permissions:        perms,
		serverByID:         serverByID,
		dbByID:             dbByID,
		objByID:            objByID,
		colsByObj:          colsByObj,
		fksBySrc:           fksBySrc,
		fksByDst:           fksByDst,
		allFKs:             allFKs,
		inferredRelations:  inferredRels,
		commonJoinPatterns: joinPatterns,
		selObjIDs:          selObjIDs,
		anns:               newAnnotationLookup(data.Annotations),
		deps:               newDependencyLookup(data.Dependencies, data.Servers),
		redactor:           redactor,
		redactHosts:        req.RedactHosts,
		routineMode:        routineMode,
		omitTargetKeys:     req.OmitTargetKeys,
		domainRules:        strings.TrimSpace(req.DomainRules),
		userGoal:           strings.TrimSpace(req.UserGoal),
	}
}

func renderMarkdown(re *resolvedExport) string {
	var b strings.Builder
	b.WriteString("# TejonMap AI Context\n\n")
	b.WriteString(fmt.Sprintf("Privacy: 0 row data | known secret patterns redacted | hosts anonymized: %t\n", re.redactHosts))

	if rules := collectDialectRules(re.servers); len(rules) > 0 {
		b.WriteString("\n## SQL Dialect & Environment\n")
		for _, r := range rules {
			b.WriteString("- " + r + "\n")
		}
	}

	if re.domainRules != "" {
		b.WriteString("\n## Domain & Business Rules\n")
		b.WriteString(re.scrubText(re.domainRules) + "\n")
	}

	if len(re.servers) > 0 {
		b.WriteString("\n## Servers\n")
		for _, srv := range re.servers {
			engMeta := formatServerEngineMeta(srv, re.scrubText)
			if engMeta == "" {
				engMeta = string(srv.Engine)
			}
			if re.omitTargetKeys {
				b.WriteString(fmt.Sprintf("- **%s** (`%s`, host: `%s`)\n",
					re.scrubHost(srv.Name), engMeta, re.scrubHost(srv.Host)))
			} else {
				b.WriteString(fmt.Sprintf("- **%s** (`%s`, host: `%s`, target_key: `%s`)\n",
					re.scrubHost(srv.Name), engMeta, re.scrubHost(srv.Host), re.scrubText(serverTargetKey(srv))))
			}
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
			dbMeta := []string{fmt.Sprintf("server: `%s`", srvLabel), fmt.Sprintf("state: `%s`", db.State)}
			if col := strings.TrimSpace(db.Collation); col != "" {
				dbMeta = append(dbMeta, fmt.Sprintf("collation: `%s`", col))
			}
			if !re.omitTargetKeys {
				dbMeta = append(dbMeta, fmt.Sprintf("target_key: `%s`", re.scrubText(databaseTargetKey(db, srv))))
			}
			b.WriteString(fmt.Sprintf("- **%s** (%s)\n", db.Name, strings.Join(dbMeta, ", ")))
			for _, ann := range re.anns.forDatabase(db, srv) {
				b.WriteString(fmt.Sprintf("  - Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
			b.WriteString(re.deps.formatMarkdownLines(re.deps.forDatabase(db, srv), "  ", re))
		}
	}

	if len(re.objects) > 0 {
		b.WriteString("\n## Tables & Views\n")
		for _, obj := range re.objects {
			db := re.dbByID[obj.DatabaseID]
			srv := re.serverByID[db.ServerID]
			objName := qualifiedName(obj.SchemaName, obj.Name)
			b.WriteString(fmt.Sprintf("\n### %s (`%s`, rows~%d)\n", objName, obj.ObjectType, obj.RowEstimate))
			if !re.omitTargetKeys {
				b.WriteString(fmt.Sprintf("Target key: `%s`\n", re.scrubText(objectTargetKey(obj, db, srv))))
			}
			if db.Name != "" {
				b.WriteString(fmt.Sprintf("Database: `%s` (server: `%s`)\n", db.Name, re.scrubHost(srv.Name)))
			}
			if obj.Description != "" {
				b.WriteString(fmt.Sprintf("Description: %s\n", re.scrubText(obj.Description)))
			}
			for _, ann := range re.anns.forObject(obj, db, srv) {
				b.WriteString(fmt.Sprintf("Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
			b.WriteString(re.deps.formatMarkdownLines(re.deps.forObject(obj, db, srv), "", re))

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
					if !re.omitTargetKeys {
						parts = append(parts, fmt.Sprintf("target_key: `%s`", re.scrubText(columnTargetKey(col, obj, db, srv))))
					}
					line := "- " + strings.Join(parts, " | ")
					if col.Description != "" {
						line += " — " + re.scrubText(col.Description)
					}
					b.WriteString(line + "\n")
					for _, ann := range re.anns.forColumn(col, obj, db, srv) {
						b.WriteString(fmt.Sprintf("  - Note: %s\n", formatAnnotation(ann, re.scrubText)))
					}
					b.WriteString(re.deps.formatMarkdownLines(re.deps.forColumn(col, obj, db, srv), "  ", re))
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

			inFKs := re.fksByDst[obj.ID]
			if len(inFKs) > 0 {
				b.WriteString("Referenced By (Incoming FKs):\n")
				for _, fk := range inFKs {
					srcName := fk.SrcObjectID
					if srcObj, ok := re.objByID[fk.SrcObjectID]; ok {
						srcName = qualifiedName(srcObj.SchemaName, srcObj.Name)
					}
					b.WriteString(fmt.Sprintf("- `%s`: `%s(%s)` -> `%s`\n",
						fk.ConstraintName, srcName, fk.SrcColumn, fk.DstColumn))
				}
			}
		}
	}

	if len(re.inferredRelations) > 0 {
		b.WriteString("\n## Inferred & Virtual Relationships (No Declared FK)\n")
		for _, r := range re.inferredRelations {
			left := r.SrcObjectName
			if r.SrcColumn != "" {
				left += "." + r.SrcColumn
			}
			right := r.DstObjectName
			if r.DstColumn != "" {
				right += "." + r.DstColumn
			}
			ev := re.scrubText(r.Evidence)
			if ev != "" {
				b.WriteString(fmt.Sprintf("- `%s` -> `%s` [%s | %s] — %s\n",
					re.scrubText(left), re.scrubText(right), r.Source, r.Confidence, ev))
			} else {
				b.WriteString(fmt.Sprintf("- `%s` -> `%s` [%s | %s]\n",
					re.scrubText(left), re.scrubText(right), r.Source, r.Confidence))
			}
		}
	}

	if len(re.commonJoinPatterns) > 0 {
		b.WriteString("\n## Common Join Patterns (from SPs & Saved Queries)\n```sql\n")
		for _, snip := range re.commonJoinPatterns {
			b.WriteString(re.scrubText(snip) + "\n")
		}
		b.WriteString("```\n")
	}

	if len(re.routines) > 0 {
		b.WriteString("\n## Routines\n")
		for _, rt := range re.routines {
			db := re.dbByID[rt.DatabaseID]
			srv := re.serverByID[db.ServerID]
			b.WriteString(fmt.Sprintf("\n### %s (`%s`)\n", qualifiedName(rt.SchemaName, rt.Name), rt.RoutineType))
			if !re.omitTargetKeys {
				b.WriteString(fmt.Sprintf("Target key: `%s`\n", re.scrubText(routineTargetKey(rt, db, srv))))
			}
			if rt.Signature != "" {
				b.WriteString(fmt.Sprintf("Signature: `%s`\n", re.scrubText(rt.Signature)))
			}
			if rt.Description != "" {
				b.WriteString(fmt.Sprintf("Description: %s\n", re.scrubText(rt.Description)))
			}
			for _, ann := range re.anns.forRoutine(rt, db, srv) {
				b.WriteString(fmt.Sprintf("Note: %s\n", formatAnnotation(ann, re.scrubText)))
			}
			b.WriteString(re.deps.formatMarkdownLines(re.deps.forRoutine(rt, db, srv), "", re))
			if re.routineMode == RoutineModeSummary {
				sum := summarizeRoutine(srv.Engine, rt, re.scrubText)
				b.WriteString(formatRoutineSummaryMarkdown(sum))
			} else {
				b.WriteString("```sql\n")
				defText := strings.TrimSpace(re.scrubText(rt.Definition))
				if rt.IsEncrypted && defText == "" {
					defText = "-- Definición encriptada en origen"
				}
				b.WriteString(defText)
				b.WriteString("\n```\n")
			}
		}
	}

	if len(re.links) > 0 {
		b.WriteString("\n## External Links\n")
		for _, lnk := range re.links {
			b.WriteString(fmt.Sprintf("- **%s** (`%s`, provider: `%s`, target_host: `%s`, target_db: `%s`, target_raw: `%s`)\n",
				re.scrubText(lnk.Name), lnk.LinkType, re.scrubText(lnk.Provider), re.scrubHost(lnk.TargetHost), re.scrubText(lnk.TargetDB), re.scrubText(lnk.TargetRaw)))
		}
	}

	if len(re.savedQueries) > 0 {
		b.WriteString("\n## Saved Read-Only Queries\n")
		for _, sq := range re.savedQueries {
			b.WriteString(fmt.Sprintf("\n### %s", re.scrubText(sq.Title)))
			if sq.DatabaseName != "" {
				b.WriteString(fmt.Sprintf(" (`%s`)", sq.DatabaseName))
			}
			b.WriteByte('\n')
			if sq.GroupName != "" || len(sq.Tags) > 0 {
				scrubbedTags := make([]string, len(sq.Tags))
				for i, tg := range sq.Tags {
					scrubbedTags[i] = re.scrubText(tg)
				}
				b.WriteString(fmt.Sprintf("Group: `%s` | Tags: `%s`\n", re.scrubText(sq.GroupName), strings.Join(scrubbedTags, ", ")))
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

	if re.userGoal != "" {
		b.WriteString("\n## User Question / Goal\n")
		b.WriteString(re.scrubText(re.userGoal) + "\n")
	}

	return b.String()
}

func computeWeightsAndHealth(re *resolvedExport, format ExportFormat, totalTokens int) ([]ExportItemWeight, ExportHealth) {
	weights := make([]ExportItemWeight, 0, len(re.objects)+len(re.routines)+len(re.savedQueries)+len(re.links))
	tablesWithNotes := 0
	declaredFKSet := make(map[string]struct{})
	routineTokens := 0

	for _, obj := range re.objects {
		db := re.dbByID[obj.DatabaseID]
		srv := re.serverByID[db.ServerID]
		if strings.TrimSpace(obj.Description) != "" || len(re.anns.forObject(obj, db, srv)) > 0 {
			tablesWithNotes++
		}
		for _, fk := range re.fksBySrc[obj.ID] {
			declaredFKSet[fk.ID] = struct{}{}
		}
		for _, fk := range re.fksByDst[obj.ID] {
			declaredFKSet[fk.ID] = struct{}{}
		}

		// Estimate rendered char footprint for this object.
		chars := len(obj.Name) + len(obj.SchemaName) + len(obj.Description) + 48
		for _, ann := range re.anns.forObject(obj, db, srv) {
			chars += len(ann.Notes) + 20
		}
		perColOverhead := 28
		if format == FormatMSchema {
			perColOverhead = 14
		} else if !re.omitTargetKeys {
			perColOverhead += 45
		}
		for _, col := range re.colsByObj[obj.ID] {
			chars += len(col.Name) + len(col.DataType) + len(col.DefaultExpr) + len(col.Description) + len(col.CheckOrEnumValues) + perColOverhead
			for _, ann := range re.anns.forColumn(col, obj, db, srv) {
				chars += len(ann.Notes) + 16
			}
		}
		chars += (len(re.fksBySrc[obj.ID]) + len(re.fksByDst[obj.ID])) * 48
		tok := (chars + 3) / 4
		weights = append(weights, ExportItemWeight{
			Kind:            "object",
			ID:              obj.ID,
			Label:           qualifiedName(obj.SchemaName, obj.Name),
			EstimatedTokens: tok,
		})
	}

	for _, rt := range re.routines {
		db := re.dbByID[rt.DatabaseID]
		srv := re.serverByID[db.ServerID]
		chars := len(rt.Name) + len(rt.SchemaName) + len(rt.Signature) + len(rt.Description) + 48
		for _, ann := range re.anns.forRoutine(rt, db, srv) {
			chars += len(ann.Notes) + 20
		}
		if re.routineMode == RoutineModeSummary {
			sum := summarizeRoutine(srv.Engine, rt, re.scrubText)
			if format == FormatMSchema || format == FormatMermaid {
				chars += len(formatRoutineSummaryCompact(sum)) + 20
			} else {
				chars += len(formatRoutineSummaryMarkdown(sum))
			}
		} else {
			chars += len(rt.Definition) + 16
		}
		tok := (chars + 3) / 4
		routineTokens += tok
		weights = append(weights, ExportItemWeight{
			Kind:            "routine",
			ID:              rt.ID,
			Label:           qualifiedName(rt.SchemaName, rt.Name),
			EstimatedTokens: tok,
		})
	}

	for _, sq := range re.savedQueries {
		chars := len(sq.Title) + len(sq.Description) + len(sq.SQLText) + 48
		tok := (chars + 3) / 4
		weights = append(weights, ExportItemWeight{
			Kind:            "saved_query",
			ID:              sq.ID,
			Label:           re.scrubText(sq.Title),
			EstimatedTokens: tok,
		})
	}

	for _, lnk := range re.links {
		chars := len(lnk.Name) + len(lnk.TargetHost) + len(lnk.TargetDB) + len(lnk.TargetRaw) + 48
		tok := (chars + 3) / 4
		weights = append(weights, ExportItemWeight{
			Kind:            "link",
			ID:              lnk.ID,
			Label:           re.scrubText(lnk.Name),
			EstimatedTokens: tok,
		})
	}

	denom := totalTokens
	sumItemTokens := 0
	for _, w := range weights {
		sumItemTokens += w.EstimatedTokens
	}
	if sumItemTokens > denom {
		denom = sumItemTokens
	}
	if denom <= 0 {
		denom = 1
	}
	for i := range weights {
		pct := (weights[i].EstimatedTokens * 100) / denom
		if pct > 100 {
			pct = 100
		}
		weights[i].Percent = pct
	}
	sort.Slice(weights, func(i, j int) bool {
		if weights[i].EstimatedTokens != weights[j].EstimatedTokens {
			return weights[i].EstimatedTokens > weights[j].EstimatedTokens
		}
		return weights[i].Label < weights[j].Label
	})

	routinePct := 0
	if routineTokens > 0 && denom > 0 {
		routinePct = (routineTokens * 100) / denom
		if routinePct > 100 {
			routinePct = 100
		}
	}

	health := ExportHealth{
		TotalTables:      len(re.objects),
		TotalRoutines:    len(re.routines),
		TablesWithNotes:  tablesWithNotes,
		DeclaredFKCount:  len(declaredFKSet),
		InferredRelCount: len(re.inferredRelations),
		RoutineTokenPct:  routinePct,
		RoutineMode:      re.routineMode,
	}
	return weights, health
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
	return storage.QualifiedObjectName(schema, name)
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
	if k := storage.AnnotationKeyServer(srv.ID); k != "" {
		return k
	}
	return srv.Name
}

func databaseTargetKey(db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := storage.AnnotationKeyDatabase(srv.ID, db.Name); k != "" {
		return k
	}
	return db.ID
}

func objectTargetKey(obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := storage.AnnotationKeyObject(srv.ID, db.Name, obj.SchemaName, obj.Name); k != "" {
		return k
	}
	return obj.ID
}

func columnTargetKey(col storage.ColumnRecord, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := storage.AnnotationKeyColumn(srv.ID, db.Name, obj.SchemaName, obj.Name, col.Name); k != "" {
		return k
	}
	return col.ID
}

func routineTargetKey(rt storage.RoutineRecord, db storage.DatabaseRecord, srv storage.ServerRecord) string {
	if k := storage.AnnotationKeyRoutine(srv.ID, db.Name, rt.SchemaName, rt.Name); k != "" {
		return k
	}
	return rt.ID
}
