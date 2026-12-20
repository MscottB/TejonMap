package exporter

import (
	"fmt"
	"strings"

	"tejonmap/internal/storage"
)

func renderMSchema(re *resolvedExport) string {
	var b strings.Builder
	b.WriteString("# TejonMap M-Schema\n")
	b.WriteString(fmt.Sprintf("Privacy: 0 row data | known secret patterns redacted | hosts anonymized: %t\n", re.redactHosts))

	if rules := collectDialectRules(re.servers); len(rules) > 0 {
		b.WriteString("\n【Dialect Rules】\n")
		for _, r := range rules {
			b.WriteString("- " + r + "\n")
		}
	}

	if re.domainRules != "" {
		b.WriteString("\n【Domain & Business Rules】\n")
		b.WriteString(re.scrubText(re.domainRules) + "\n")
	}

	objsByDB := make(map[string][]storage.DBObjectRecord)
	for _, obj := range re.objects {
		objsByDB[obj.DatabaseID] = append(objsByDB[obj.DatabaseID], obj)
	}

	// Render each database section that has objects or was explicitly selected.
	renderedDB := make(map[string]struct{}, len(re.databases))
	for _, db := range re.databases {
		renderedDB[db.ID] = struct{}{}
		srv := re.serverByID[db.ServerID]
		metaParts := make([]string, 0, 3)
		if srv.ID != "" {
			metaParts = append(metaParts, "server: "+re.scrubHost(srv.Name))
			if engMeta := formatServerEngineMeta(srv, re.scrubText); engMeta != "" {
				metaParts = append(metaParts, "engine: "+engMeta)
			}
		}
		if col := strings.TrimSpace(db.Collation); col != "" {
			metaParts = append(metaParts, "collation: "+col)
		}
		if len(metaParts) > 0 {
			b.WriteString(fmt.Sprintf("\n【DB_ID】 %s (%s)\n", db.Name, strings.Join(metaParts, ", ")))
		} else {
			b.WriteString(fmt.Sprintf("\n【DB_ID】 %s\n", db.Name))
		}
		for _, ann := range re.anns.forDatabase(db, srv) {
			b.WriteString("-- " + formatAnnotation(ann, re.scrubText) + "\n")
		}
		b.WriteString(re.deps.formatMarkdownLines(re.deps.forDatabase(db, srv), "", re))

		dbObjs := objsByDB[db.ID]
		if len(dbObjs) > 0 {
			b.WriteString("【Schema】\n")
			for _, obj := range dbObjs {
				writeMSchemaObject(&b, re, obj, db, srv)
			}
			writeMSchemaDBForeignKeys(&b, re, dbObjs)
		}
	}

	// Fallback for objects whose database wasn't in re.databases.
	for _, obj := range re.objects {
		if _, ok := renderedDB[obj.DatabaseID]; ok {
			continue
		}
		db := re.dbByID[obj.DatabaseID]
		srv := re.serverByID[db.ServerID]
		writeMSchemaObject(&b, re, obj, db, srv)
	}

	if len(re.inferredRelations) > 0 {
		b.WriteString("\n【Inferred & Virtual Relationships】\n")
		for _, r := range re.inferredRelations {
			left := r.SrcObjectName
			if r.SrcColumn != "" {
				left += "." + r.SrcColumn
			}
			right := r.DstObjectName
			if r.DstColumn != "" {
				right += "." + r.DstColumn
			}
			line := fmt.Sprintf("%s ~= %s [%s|%s]", re.scrubText(left), re.scrubText(right), r.Source, r.Confidence)
			if ev := strings.TrimSpace(re.scrubText(r.Evidence)); ev != "" {
				line += " -- " + ev
			}
			b.WriteString(line + "\n")
		}
	}

	if len(re.commonJoinPatterns) > 0 {
		b.WriteString("\n【Common Join Patterns】\n")
		for _, snip := range re.commonJoinPatterns {
			b.WriteString("- " + re.scrubText(snip) + "\n")
		}
	}

	if len(re.routines) > 0 {
		b.WriteString("\n【Routines】\n")
		for _, rt := range re.routines {
			writeMSchemaRoutine(&b, re, rt)
		}
	}

	if len(re.savedQueries) > 0 {
		b.WriteString("\n【Saved Queries】\n")
		for _, sq := range re.savedQueries {
			b.WriteString(fmt.Sprintf("# Query: %s", re.scrubText(sq.Title)))
			if sq.DatabaseName != "" {
				b.WriteString(fmt.Sprintf(" (%s)", sq.DatabaseName))
			}
			b.WriteByte('\n')
			if sq.Description != "" {
				b.WriteString("-- " + re.scrubText(sq.Description) + "\n")
			}
			b.WriteString("```sql\n" + strings.TrimSpace(re.scrubText(sq.SQLText)) + "\n```\n")
		}
	}

	if len(re.links) > 0 {
		b.WriteString("\n【External Links】\n")
		for _, lnk := range re.links {
			b.WriteString(fmt.Sprintf("- %s (%s -> %s / %s)\n",
				re.scrubText(lnk.Name), lnk.LinkType, re.scrubHost(lnk.TargetHost), re.scrubText(lnk.TargetDB)))
		}
	}

	if len(re.permissions) > 0 {
		b.WriteString("\n【Permissions】\n")
		for _, p := range re.permissions {
			b.WriteString(fmt.Sprintf("- %s: %s %s ON %s %s\n",
				re.scrubLogin(p.PrincipalID), p.State, p.PermissionName, p.ScopeType, re.scrubText(p.ObjectName)))
		}
	}

	if re.userGoal != "" {
		b.WriteString("\n【User Goal】\n")
		b.WriteString(re.scrubText(re.userGoal) + "\n")
	}

	return b.String()
}

func writeMSchemaObject(b *strings.Builder, re *resolvedExport, obj storage.DBObjectRecord, db storage.DatabaseRecord, srv storage.ServerRecord) {
	objName := qualifiedName(obj.SchemaName, obj.Name)
	b.WriteString(fmt.Sprintf("# Table: %s (%s, rows~%d)", objName, obj.ObjectType, obj.RowEstimate))
	noteParts := make([]string, 0, 2)
	if obj.Description != "" {
		noteParts = append(noteParts, re.scrubText(obj.Description))
	}
	for _, ann := range re.anns.forObject(obj, db, srv) {
		noteParts = append(noteParts, formatAnnotation(ann, re.scrubText))
	}
	if len(noteParts) > 0 {
		b.WriteString(" -- " + strings.Join(noteParts, "; "))
	}
	b.WriteByte('\n')
	if !re.omitTargetKeys {
		b.WriteString(fmt.Sprintf("-- target_key: %s\n", re.scrubText(objectTargetKey(obj, db, srv))))
	}
	b.WriteString(re.deps.formatMarkdownLines(re.deps.forObject(obj, db, srv), "", re))

	cols := re.colsByObj[obj.ID]
	if len(cols) == 0 {
		return
	}
	b.WriteString("[\n")
	for i, col := range cols {
		parts := []string{fmt.Sprintf("%s:%s", col.Name, col.DataType)}
		if col.IsPK {
			parts = append(parts, "PK")
		}
		if col.IsNullable {
			parts = append(parts, "NULL")
		}
		if col.DefaultExpr != "" {
			parts = append(parts, "DEFAULT "+re.scrubText(col.DefaultExpr))
		}
		if col.CheckOrEnumValues != "" {
			parts = append(parts, re.scrubText(col.CheckOrEnumValues))
		}
		colNotes := make([]string, 0, 2)
		if col.Description != "" {
			colNotes = append(colNotes, re.scrubText(col.Description))
		}
		for _, ann := range re.anns.forColumn(col, obj, db, srv) {
			colNotes = append(colNotes, formatAnnotation(ann, re.scrubText))
		}
		if len(colNotes) > 0 {
			parts = append(parts, "-- "+strings.Join(colNotes, "; "))
		}
		suffix := ""
		if i < len(cols)-1 {
			suffix = ","
		}
		b.WriteString("(" + strings.Join(parts, ", ") + ")" + suffix + "\n")
	}
	b.WriteString("]\n")
}

func writeMSchemaDBForeignKeys(b *strings.Builder, re *resolvedExport, dbObjs []storage.DBObjectRecord) {
	seen := make(map[string]struct{})
	lines := make([]string, 0)
	addFK := func(fk storage.ForeignKeyRecord) {
		srcName := fk.SrcObjectID
		if srcObj, ok := re.objByID[fk.SrcObjectID]; ok {
			srcName = qualifiedName(srcObj.SchemaName, srcObj.Name)
		}
		dstName := fk.DstObjectID
		if dstObj, ok := re.objByID[fk.DstObjectID]; ok {
			dstName = qualifiedName(dstObj.SchemaName, dstObj.Name)
		}
		line := fmt.Sprintf("%s.%s = %s.%s", srcName, fk.SrcColumn, dstName, fk.DstColumn)
		key := strings.ToLower(line)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		lines = append(lines, line)
	}
	for _, obj := range dbObjs {
		for _, fk := range re.fksBySrc[obj.ID] {
			addFK(fk)
		}
		for _, fk := range re.fksByDst[obj.ID] {
			addFK(fk)
		}
	}
	if len(lines) == 0 {
		return
	}
	b.WriteString("【Foreign Keys】\n")
	for _, line := range lines {
		b.WriteString(line + "\n")
	}
}

func writeMSchemaRoutine(b *strings.Builder, re *resolvedExport, rt storage.RoutineRecord) {
	db := re.dbByID[rt.DatabaseID]
	srv := re.serverByID[db.ServerID]
	hdr := fmt.Sprintf("# %s (%s)", qualifiedName(rt.SchemaName, rt.Name), rt.RoutineType)
	if rt.Signature != "" {
		hdr += " " + re.scrubText(rt.Signature)
	}
	if db.Name != "" {
		hdr += fmt.Sprintf(" [%s]", db.Name)
	}
	b.WriteString(hdr + "\n")
	if !re.omitTargetKeys {
		b.WriteString(fmt.Sprintf("-- target_key: %s\n", re.scrubText(routineTargetKey(rt, db, srv))))
	}
	if rt.Description != "" {
		b.WriteString("-- " + re.scrubText(rt.Description) + "\n")
	}
	for _, ann := range re.anns.forRoutine(rt, db, srv) {
		b.WriteString("-- " + formatAnnotation(ann, re.scrubText) + "\n")
	}
	b.WriteString(re.deps.formatMarkdownLines(re.deps.forRoutine(rt, db, srv), "", re))
	if re.routineMode == RoutineModeSummary {
		sum := summarizeRoutine(srv.Engine, rt, re.scrubText)
		b.WriteString("summary: " + formatRoutineSummaryCompact(sum) + "\n")
		return
	}
	defText := strings.TrimSpace(re.scrubText(rt.Definition))
	if rt.IsEncrypted && defText == "" {
		defText = "-- Definición encriptada en origen"
	}
	b.WriteString("```sql\n" + defText + "\n```\n")
}
