package exporter

import (
	"fmt"
	"strings"
)

func renderMermaid(re *resolvedExport) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%%%% Privacy: 0 row data | known secret patterns redacted | hosts anonymized: %t\n", re.redactHosts))
	for _, srv := range re.servers {
		b.WriteString(fmt.Sprintf("%%%% Server: %s (%s, host: %s)\n", re.scrubHost(srv.Name), srv.Engine, re.scrubHost(srv.Host)))
	}
	b.WriteString("erDiagram\n")

	for _, obj := range re.objects {
		db := re.dbByID[obj.DatabaseID]
		srv := re.serverByID[db.ServerID]
		entityID := mermaidIdent(qualifiedName(obj.SchemaName, obj.Name))
		if obj.Description != "" {
			b.WriteString(fmt.Sprintf("    %%%% %s: %s\n", entityID, sanitizeMermaidComment(re.scrubText(obj.Description))))
		}
		for _, ann := range re.anns.forObject(obj, db, srv) {
			b.WriteString(fmt.Sprintf("    %%%% %s note: %s\n", entityID, sanitizeMermaidComment(formatAnnotation(ann, re.scrubText))))
		}

		b.WriteString(fmt.Sprintf("    %s {\n", entityID))
		for _, col := range re.colsByObj[obj.ID] {
			colType := mermaidType(col.DataType)
			pkFlag := ""
			if col.IsPK {
				pkFlag = " PK"
			}
			var meta []string
			if col.CheckOrEnumValues != "" {
				meta = append(meta, re.scrubText(col.CheckOrEnumValues))
			}
			if col.Description != "" {
				meta = append(meta, re.scrubText(col.Description))
			}
			for _, ann := range re.anns.forColumn(col, obj, db, srv) {
				meta = append(meta, formatAnnotation(ann, re.scrubText))
			}
			comment := ""
			if len(meta) > 0 {
				comment = fmt.Sprintf(` "%s"`, sanitizeMermaidString(strings.Join(meta, "; ")))
			}
			b.WriteString(fmt.Sprintf("        %s %s%s%s\n", colType, mermaidIdent(col.Name), pkFlag, comment))
		}
		b.WriteString("    }\n")
	}

	seenEdges := make(map[string]struct{}, len(re.allFKs))
	for _, fk := range re.allFKs {
		srcObj, srcOK := re.objByID[fk.SrcObjectID]
		dstObj, dstOK := re.objByID[fk.DstObjectID]
		if !srcOK || !dstOK {
			continue
		}
		srcID := mermaidIdent(qualifiedName(srcObj.SchemaName, srcObj.Name))
		dstID := mermaidIdent(qualifiedName(dstObj.SchemaName, dstObj.Name))
		seenEdges[strings.ToLower(fk.SrcObjectID+"|"+fk.SrcColumn+"|"+fk.DstObjectID+"|"+fk.DstColumn)] = struct{}{}
		b.WriteString(fmt.Sprintf("    %s }o--|| %s : \"%s -> %s\"\n",
			srcID, dstID, sanitizeMermaidString(fk.SrcColumn), sanitizeMermaidString(fk.DstColumn)))
	}

	for _, r := range re.inferredRelations {
		if _, sSel := re.selObjIDs[r.SrcObjectID]; !sSel {
			continue
		}
		if _, dSel := re.selObjIDs[r.DstObjectID]; !dSel {
			continue
		}
		srcObj, srcOK := re.objByID[r.SrcObjectID]
		dstObj, dstOK := re.objByID[r.DstObjectID]
		if !srcOK || !dstOK {
			continue
		}
		edgeKey := strings.ToLower(r.SrcObjectID + "|" + r.SrcColumn + "|" + r.DstObjectID + "|" + r.DstColumn)
		if _, dup := seenEdges[edgeKey]; dup {
			continue
		}
		seenEdges[edgeKey] = struct{}{}
		srcID := mermaidIdent(qualifiedName(srcObj.SchemaName, srcObj.Name))
		dstID := mermaidIdent(qualifiedName(dstObj.SchemaName, dstObj.Name))
		tag := r.Source
		if r.Source == "virtual" {
			tag = "virtual"
		} else if r.Source == "routine_join" || r.Source == "query_join" {
			tag = "JOIN"
		}
		colLabel := sanitizeMermaidString(re.scrubText(r.SrcColumn)) + " -> " + sanitizeMermaidString(re.scrubText(r.DstColumn))
		if r.SrcColumn == "" && r.DstColumn == "" {
			colLabel = tag
		} else {
			colLabel = fmt.Sprintf("%s (%s)", colLabel, tag)
		}
		b.WriteString(fmt.Sprintf("    %s }o..|| %s : \"%s\"\n", srcID, dstID, colLabel))
	}

	for _, rt := range re.routines {
		db := re.dbByID[rt.DatabaseID]
		srv := re.serverByID[db.ServerID]
		b.WriteString(fmt.Sprintf("%%%% Routine %s (%s)\n", qualifiedName(rt.SchemaName, rt.Name), rt.RoutineType))
		if rt.Description != "" {
			b.WriteString(fmt.Sprintf("%%%% Routine description: %s\n", sanitizeMermaidComment(re.scrubText(rt.Description))))
		}
		for _, ann := range re.anns.forRoutine(rt, db, srv) {
			b.WriteString(fmt.Sprintf("%%%% Routine note: %s\n", sanitizeMermaidComment(formatAnnotation(ann, re.scrubText))))
		}
		if re.routineMode == RoutineModeSummary {
			sum := summarizeRoutine(srv.Engine, rt, re.scrubText)
			b.WriteString(fmt.Sprintf("%%%% Routine summary: %s\n", sanitizeMermaidComment(formatRoutineSummaryCompact(sum))))
			continue
		}
		trimmedDef := strings.TrimSpace(re.scrubText(rt.Definition))
		if rt.IsEncrypted && trimmedDef == "" {
			b.WriteString("%% -- Definición encriptada en origen\n")
		} else if trimmedDef != "" {
			for _, line := range strings.Split(trimmedDef, "\n") {
				b.WriteString("%% " + line + "\n")
			}
		}
	}

	for _, lnk := range re.links {
		b.WriteString(fmt.Sprintf("%%%% Link %s (%s): target_host=%s target_db=%s raw=%s\n",
			sanitizeMermaidComment(re.scrubText(lnk.Name)), lnk.LinkType, re.scrubHost(lnk.TargetHost), sanitizeMermaidComment(re.scrubText(lnk.TargetDB)), sanitizeMermaidComment(re.scrubText(lnk.TargetRaw))))
	}

	return b.String()
}

func mermaidIdent(raw string) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' {
			b.WriteByte(ch)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "entity"
	}
	return b.String()
}

func mermaidType(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "string"
	}
	return strings.ReplaceAll(trimmed, " ", "_")
}

func sanitizeMermaidString(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.ReplaceAll(s, `"`, `'`)
}

func sanitizeMermaidComment(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.ReplaceAll(s, "\n", " ")
}
