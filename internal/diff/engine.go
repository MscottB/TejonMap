package diff

import (
	"sort"
	"strings"
	"time"

	"tejonmap/internal/storage"
)

func severityRank(sev string) int {
	switch sev {
	case SeverityBreaking:
		return 0
	case SeverityWarning:
		return 1
	default:
		return 2
	}
}

func changeRank(ch string) int {
	switch ch {
	case ChangeRemoved:
		return 0
	case ChangeModified:
		return 1
	default:
		return 2
	}
}

func maxSeverity(a, b string) string {
	if severityRank(a) <= severityRank(b) {
		return a
	}
	return b
}

func qualified(schema, name string) string {
	if strings.TrimSpace(schema) == "" {
		return name
	}
	return schema + "." + name
}

func normLower(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func identNorm(caseSensitive bool, s string) string {
	if caseSensitive {
		return strings.TrimSpace(s)
	}
	return normLower(s)
}

func normSignature(s string) string {
	return normLower(strings.Join(strings.Fields(s), " "))
}

func isCaseSensitiveDiff(leftRef DiffSideRef, left storage.BaselinePayload, rightRef DiffSideRef, right storage.BaselinePayload) bool {
	le := leftRef.Engine
	if le == "" {
		le = left.Engine
	}
	re := rightRef.Engine
	if re == "" {
		re = right.Engine
	}
	if le != "" && re != "" && le != re {
		return false
	}
	return le == storage.EnginePostgres || re == storage.EnginePostgres
}

func isViewObjectType(objectType string) bool {
	switch normLower(objectType) {
	case "view", "materialized_view":
		return true
	default:
		return false
	}
}

func hasViewWithoutDefinitionHash(objs []storage.BaselineObject) bool {
	for _, o := range objs {
		if isViewObjectType(o.ObjectType) && strings.TrimSpace(o.ViewDefinitionHash) == "" {
			return true
		}
	}
	return false
}

// Compare computes a complete, deterministic DiffReport between two database metadata payloads.
func Compare(
	leftRef DiffSideRef,
	left storage.BaselinePayload,
	rightRef DiffSideRef,
	right storage.BaselinePayload,
	opts DiffOptions,
) DiffReport {
	storage.CanonicalizeBaselinePayload(&left)
	storage.CanonicalizeBaselinePayload(&right)

	report := DiffReport{
		Left:            leftRef,
		Right:           rightRef,
		Options:         opts,
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339Nano),
		Objects:         make([]ObjectDiff, 0),
		ForeignKeys:     make([]ForeignKeyDiff, 0),
		Routines:        make([]RoutineDiff, 0),
		Permissions:     make([]PermissionDiff, 0),
		RoleMemberships: make([]RoleMembershipDiff, 0),
		Notes:           make([]string, 0),
	}

	caseSensitive := isCaseSensitiveDiff(leftRef, left, rightRef, right)
	report.Summary.SameSchemaHash = leftRef.SchemaHash != "" && leftRef.SchemaHash == rightRef.SchemaHash
	if caseSensitive {
		report.Summary.CrossDatabase = strings.TrimSpace(leftRef.DatabaseName) != strings.TrimSpace(rightRef.DatabaseName) ||
			!strings.EqualFold(leftRef.ServerName, rightRef.ServerName)
	} else {
		report.Summary.CrossDatabase = !strings.EqualFold(leftRef.DatabaseName, rightRef.DatabaseName) ||
			!strings.EqualFold(leftRef.ServerName, rightRef.ServerName)
	}
	report.Summary.CrossEngine = leftRef.Engine != "" && rightRef.Engine != "" && leftRef.Engine != rightRef.Engine
	if report.Summary.CrossEngine {
		report.Notes = append(report.Notes, "cross_engine_comparison")
	}

	var schemaCollision bool
	compareObjects(left.Objects, right.Objects, opts, caseSensitive, &report, &schemaCollision)
	compareForeignKeys(left.ForeignKeys, right.ForeignKeys, opts, caseSensitive, &report)
	compareRoutines(leftRef, left.Routines, rightRef, right.Routines, opts, caseSensitive, &report, &schemaCollision)
	if opts.IncludePermissions {
		comparePermissions(left.Permissions, right.Permissions, caseSensitive, &report)
		compareRoleMemberships(left.RoleMemberships, right.RoleMemberships, caseSensitive, &report)
	}
	if schemaCollision {
		report.Notes = append(report.Notes, "schema_name_collision_when_ignored")
	}
	if hasViewWithoutDefinitionHash(left.Objects) || hasViewWithoutDefinitionHash(right.Objects) {
		report.Notes = append(report.Notes, "view_definitions_not_compared")
	}

	sortDiffReport(&report, caseSensitive)
	tallySummary(&report)
	return report
}

func buildObjectIndex(objs []storage.BaselineObject, ignoreSchema, caseSensitive bool) (map[string]storage.BaselineObject, bool) {
	if !ignoreSchema {
		m := make(map[string]storage.BaselineObject, len(objs))
		for _, o := range objs {
			key := identNorm(caseSensitive, o.SchemaName) + "|" + identNorm(caseSensitive, o.Name)
			m[key] = o
		}
		return m, false
	}

	counts := make(map[string]int, len(objs))
	for _, o := range objs {
		counts[identNorm(caseSensitive, o.Name)]++
	}
	collision := false
	m := make(map[string]storage.BaselineObject, len(objs))
	for _, o := range objs {
		base := identNorm(caseSensitive, o.Name)
		if counts[base] > 1 {
			collision = true
			m[identNorm(caseSensitive, o.SchemaName)+"|"+base] = o
		} else {
			m["|"+base] = o
		}
	}
	return m, collision
}

func compareObjects(
	leftObjs, rightObjs []storage.BaselineObject,
	opts DiffOptions,
	caseSensitive bool,
	report *DiffReport,
	collisionFlag *bool,
) {
	leftMap, cL := buildObjectIndex(leftObjs, opts.IgnoreSchema, caseSensitive)
	rightMap, cR := buildObjectIndex(rightObjs, opts.IgnoreSchema, caseSensitive)
	if cL || cR {
		*collisionFlag = true
	}

	for key, lo := range leftMap {
		ro, ok := rightMap[key]
		if !ok {
			report.Objects = append(report.Objects, ObjectDiff{
				Key:            qualified(lo.SchemaName, lo.Name),
				SchemaName:     lo.SchemaName,
				Name:           lo.Name,
				ObjectType:     lo.ObjectType,
				BeforeSchema:   lo.SchemaName,
				Change:         ChangeRemoved,
				Severity:       SeverityBreaking,
				Reasons:        []string{"object_removed"},
				ColumnDiffs:    make([]ColumnDiff, 0),
				BeforeColCount: len(lo.Columns),
			})
			report.Summary.ObjectsRemoved++
			continue
		}

		objDiff, changed := diffMatchedObject(lo, ro, caseSensitive)
		if !changed {
			report.Summary.ObjectsUnchanged++
			continue
		}
		report.Objects = append(report.Objects, objDiff)
		report.Summary.ObjectsModified++
	}

	for key, ro := range rightMap {
		if _, ok := leftMap[key]; ok {
			continue
		}
		report.Objects = append(report.Objects, ObjectDiff{
			Key:           qualified(ro.SchemaName, ro.Name),
			SchemaName:    ro.SchemaName,
			Name:          ro.Name,
			ObjectType:    ro.ObjectType,
			AfterSchema:   ro.SchemaName,
			Change:        ChangeAdded,
			Severity:      SeverityInfo,
			Reasons:       []string{"object_added"},
			ColumnDiffs:   make([]ColumnDiff, 0),
			AfterColCount: len(ro.Columns),
		})
		report.Summary.ObjectsAdded++
	}
}

func diffMatchedObject(lo, ro storage.BaselineObject, caseSensitive bool) (ObjectDiff, bool) {
	reasons := make([]string, 0)
	sev := SeverityInfo

	if !strings.EqualFold(strings.TrimSpace(lo.ObjectType), strings.TrimSpace(ro.ObjectType)) {
		reasons = append(reasons, "object_type_changed")
		sev = maxSeverity(sev, SeverityBreaking)
	}
	if strings.TrimSpace(lo.Description) != strings.TrimSpace(ro.Description) {
		reasons = append(reasons, "description_changed")
	}
	if isViewObjectType(lo.ObjectType) && isViewObjectType(ro.ObjectType) {
		lh := strings.TrimSpace(lo.ViewDefinitionHash)
		rh := strings.TrimSpace(ro.ViewDefinitionHash)
		if lh != "" && rh != "" && lh != rh {
			reasons = append(reasons, "view_definition_changed")
			sev = maxSeverity(sev, SeverityWarning)
		}
	}

	leftCols := make(map[string]storage.BaselineColumn, len(lo.Columns))
	for _, c := range lo.Columns {
		leftCols[identNorm(caseSensitive, c.Name)] = c
	}
	rightCols := make(map[string]storage.BaselineColumn, len(ro.Columns))
	for _, c := range ro.Columns {
		rightCols[identNorm(caseSensitive, c.Name)] = c
	}

	colDiffs := make([]ColumnDiff, 0)
	for ck, lc := range leftCols {
		rc, ok := rightCols[ck]
		if !ok {
			lcCopy := lc
			colDiffs = append(colDiffs, ColumnDiff{
				ColumnName: lc.Name,
				Change:     ChangeRemoved,
				Severity:   SeverityBreaking,
				Reasons:    []string{"column_removed"},
				Before:     &lcCopy,
			})
			sev = maxSeverity(sev, SeverityBreaking)
			continue
		}

		cReasons := make([]string, 0)
		cSev := SeverityInfo
		if normLower(lc.DataType) != normLower(rc.DataType) {
			cReasons = append(cReasons, "type_changed")
			cSev = maxSeverity(cSev, SeverityBreaking)
		}
		if lc.IsNullable && !rc.IsNullable {
			cReasons = append(cReasons, "nullability_tightened")
			cSev = maxSeverity(cSev, SeverityBreaking)
		} else if !lc.IsNullable && rc.IsNullable {
			cReasons = append(cReasons, "nullability_relaxed")
			cSev = maxSeverity(cSev, SeverityWarning)
		}
		if lc.IsPK != rc.IsPK {
			cReasons = append(cReasons, "pk_changed")
			cSev = maxSeverity(cSev, SeverityBreaking)
		}
		if strings.TrimSpace(lc.DefaultExpr) != strings.TrimSpace(rc.DefaultExpr) {
			cReasons = append(cReasons, "default_changed")
			cSev = maxSeverity(cSev, SeverityWarning)
		}
		if strings.TrimSpace(lc.CheckOrEnumValues) != strings.TrimSpace(rc.CheckOrEnumValues) {
			cReasons = append(cReasons, "check_changed")
			cSev = maxSeverity(cSev, SeverityWarning)
		}

		if len(cReasons) > 0 {
			lcCopy, rcCopy := lc, rc
			colDiffs = append(colDiffs, ColumnDiff{
				ColumnName: rc.Name,
				Change:     ChangeModified,
				Severity:   cSev,
				Reasons:    cReasons,
				Before:     &lcCopy,
				After:      &rcCopy,
			})
			sev = maxSeverity(sev, cSev)
		}
	}

	for ck, rc := range rightCols {
		if _, ok := leftCols[ck]; ok {
			continue
		}
		rcCopy := rc
		cSev := SeverityInfo
		cReasons := []string{"column_added"}
		if !rc.IsNullable && strings.TrimSpace(rc.DefaultExpr) == "" {
			cSev = SeverityWarning
			cReasons = append(cReasons, "not_null_without_default")
		}
		colDiffs = append(colDiffs, ColumnDiff{
			ColumnName: rc.Name,
			Change:     ChangeAdded,
			Severity:   cSev,
			Reasons:    cReasons,
			After:      &rcCopy,
		})
		sev = maxSeverity(sev, cSev)
	}

	if len(reasons) == 0 && len(colDiffs) == 0 {
		return ObjectDiff{}, false
	}
	if len(colDiffs) > 0 {
		reasons = append(reasons, "columns_changed")
	}

	sort.Slice(colDiffs, func(i, j int) bool {
		if severityRank(colDiffs[i].Severity) != severityRank(colDiffs[j].Severity) {
			return severityRank(colDiffs[i].Severity) < severityRank(colDiffs[j].Severity)
		}
		if changeRank(colDiffs[i].Change) != changeRank(colDiffs[j].Change) {
			return changeRank(colDiffs[i].Change) < changeRank(colDiffs[j].Change)
		}
		if normLower(colDiffs[i].ColumnName) != normLower(colDiffs[j].ColumnName) {
			return normLower(colDiffs[i].ColumnName) < normLower(colDiffs[j].ColumnName)
		}
		return colDiffs[i].ColumnName < colDiffs[j].ColumnName
	})

	return ObjectDiff{
		Key:            qualified(ro.SchemaName, ro.Name),
		SchemaName:     ro.SchemaName,
		Name:           ro.Name,
		ObjectType:     ro.ObjectType,
		BeforeSchema:   lo.SchemaName,
		AfterSchema:    ro.SchemaName,
		Change:         ChangeModified,
		Severity:       sev,
		Reasons:        reasons,
		ColumnDiffs:    colDiffs,
		BeforeColCount: len(lo.Columns),
		AfterColCount:  len(ro.Columns),
	}, true
}

func fkNaturalKey(fk storage.BaselineForeignKey, ignoreSchema, caseSensitive bool) string {
	srcSchema, dstSchema := identNorm(caseSensitive, fk.SrcSchema), identNorm(caseSensitive, fk.DstSchema)
	if ignoreSchema {
		srcSchema, dstSchema = "", ""
	}
	return strings.Join([]string{
		srcSchema, identNorm(caseSensitive, fk.SrcTable), identNorm(caseSensitive, fk.SrcColumn),
		dstSchema, identNorm(caseSensitive, fk.DstTable), identNorm(caseSensitive, fk.DstColumn),
	}, "|")
}

func compareForeignKeys(leftFKs, rightFKs []storage.BaselineForeignKey, opts DiffOptions, caseSensitive bool, report *DiffReport) {
	leftMap := make(map[string]storage.BaselineForeignKey, len(leftFKs))
	for _, fk := range leftFKs {
		leftMap[fkNaturalKey(fk, opts.IgnoreSchema, caseSensitive)] = fk
	}
	rightMap := make(map[string]storage.BaselineForeignKey, len(rightFKs))
	for _, fk := range rightFKs {
		rightMap[fkNaturalKey(fk, opts.IgnoreSchema, caseSensitive)] = fk
	}

	for key, lfk := range leftMap {
		if _, ok := rightMap[key]; ok {
			continue
		}
		lCopy := lfk
		report.ForeignKeys = append(report.ForeignKeys, ForeignKeyDiff{
			Key:            qualified(lfk.SrcSchema, lfk.SrcTable) + "." + lfk.SrcColumn + " -> " + qualified(lfk.DstSchema, lfk.DstTable) + "." + lfk.DstColumn,
			ConstraintName: lfk.ConstraintName,
			SrcTable:       qualified(lfk.SrcSchema, lfk.SrcTable),
			SrcColumn:      lfk.SrcColumn,
			DstTable:       qualified(lfk.DstSchema, lfk.DstTable),
			DstColumn:      lfk.DstColumn,
			Change:         ChangeRemoved,
			Severity:       SeverityBreaking,
			Before:         &lCopy,
		})
		report.Summary.ForeignKeysRemoved++
	}

	for key, rfk := range rightMap {
		if _, ok := leftMap[key]; ok {
			continue
		}
		rCopy := rfk
		report.ForeignKeys = append(report.ForeignKeys, ForeignKeyDiff{
			Key:            qualified(rfk.SrcSchema, rfk.SrcTable) + "." + rfk.SrcColumn + " -> " + qualified(rfk.DstSchema, rfk.DstTable) + "." + rfk.DstColumn,
			ConstraintName: rfk.ConstraintName,
			SrcTable:       qualified(rfk.SrcSchema, rfk.SrcTable),
			SrcColumn:      rfk.SrcColumn,
			DstTable:       qualified(rfk.DstSchema, rfk.DstTable),
			DstColumn:      rfk.DstColumn,
			Change:         ChangeAdded,
			Severity:       SeverityWarning,
			After:          &rCopy,
		})
		report.Summary.ForeignKeysAdded++
	}
}

func routineDisplayKey(r storage.BaselineRoutine, includeSignature bool) string {
	base := qualified(r.SchemaName, r.Name)
	if includeSignature && strings.TrimSpace(r.Signature) != "" {
		return base + strings.TrimSpace(r.Signature)
	}
	return base
}

func detectOverloadedRoutines(
	leftRoutines, rightRoutines []storage.BaselineRoutine,
	ignoreSchema, caseSensitive bool,
) (overloaded map[string]bool, schemaCollided map[string]bool) {
	overloaded = make(map[string]bool)
	schemaCollided = make(map[string]bool)

	scanSide := func(list []storage.BaselineRoutine) {
		if !ignoreSchema {
			counts := make(map[string]int, len(list))
			for _, r := range list {
				k := identNorm(caseSensitive, r.SchemaName) + "|" + identNorm(caseSensitive, r.Name) + "|" + normLower(r.RoutineType)
				counts[k]++
				if counts[k] > 1 {
					overloaded[k] = true
				}
			}
			return
		}
		schemasByBase := make(map[string]map[string]struct{}, len(list))
		countsByBase := make(map[string]int, len(list))
		countsBySchemaBase := make(map[string]int, len(list))
		for _, r := range list {
			sch := identNorm(caseSensitive, r.SchemaName)
			base := identNorm(caseSensitive, r.Name) + "|" + normLower(r.RoutineType)
			if schemasByBase[base] == nil {
				schemasByBase[base] = make(map[string]struct{})
			}
			schemasByBase[base][sch] = struct{}{}
			if len(schemasByBase[base]) > 1 {
				schemaCollided[base] = true
			}
			countsByBase[base]++
			sb := sch + "|" + base
			countsBySchemaBase[sb]++
			if countsBySchemaBase[sb] > 1 {
				overloaded[base] = true
				overloaded[sb] = true
			}
		}
	}

	scanSide(leftRoutines)
	scanSide(rightRoutines)
	return overloaded, schemaCollided
}

func buildRoutineIndex(
	routines []storage.BaselineRoutine,
	ignoreSchema, caseSensitive bool,
	overloaded, schemaCollided map[string]bool,
) (map[string]storage.BaselineRoutine, map[string]bool, bool) {
	m := make(map[string]storage.BaselineRoutine, len(routines))
	isOverloadedKey := make(map[string]bool)
	collision := false

	for _, r := range routines {
		sch := identNorm(caseSensitive, r.SchemaName)
		base := identNorm(caseSensitive, r.Name) + "|" + normLower(r.RoutineType)
		sb := sch + "|" + base

		var key string
		var ov bool
		if !ignoreSchema {
			key = sb
			if overloaded[sb] {
				ov = true
				key += "|" + normSignature(r.Signature)
			}
		} else {
			if schemaCollided[base] {
				collision = true
				key = sb
				if overloaded[sb] || overloaded[base] {
					ov = true
					key += "|" + normSignature(r.Signature)
				}
			} else {
				key = "|" + base
				if overloaded[base] || overloaded[sb] {
					ov = true
					key += "|" + normSignature(r.Signature)
				}
			}
		}
		m[key] = r
		if ov {
			isOverloadedKey[key] = true
		}
	}
	return m, isOverloadedKey, collision
}

func compareRoutines(
	leftRef DiffSideRef, leftRoutines []storage.BaselineRoutine,
	rightRef DiffSideRef, rightRoutines []storage.BaselineRoutine,
	opts DiffOptions,
	caseSensitive bool,
	report *DiffReport,
	collisionFlag *bool,
) {
	overloaded, schemaCollided := detectOverloadedRoutines(leftRoutines, rightRoutines, opts.IgnoreSchema, caseSensitive)
	leftMap, leftOv, cL := buildRoutineIndex(leftRoutines, opts.IgnoreSchema, caseSensitive, overloaded, schemaCollided)
	rightMap, rightOv, cR := buildRoutineIndex(rightRoutines, opts.IgnoreSchema, caseSensitive, overloaded, schemaCollided)
	if cL || cR {
		*collisionFlag = true
	}

	for key, lr := range leftMap {
		rr, ok := rightMap[key]
		if !ok {
			hunks, added, removed, trunc := ComputeLineDiff(lr.Definition, "", defaultContextLines)
			report.Routines = append(report.Routines, RoutineDiff{
				Key:             routineDisplayKey(lr, leftOv[key]),
				SchemaName:      lr.SchemaName,
				Name:            lr.Name,
				RoutineType:     lr.RoutineType,
				BeforeSchema:    lr.SchemaName,
				Change:          ChangeRemoved,
				Severity:        SeverityBreaking,
				Reasons:         []string{"routine_removed"},
				SignatureBefore: lr.Signature,
				AddedLines:      added,
				RemovedLines:    removed,
				DiffTruncated:   trunc,
				Hunks:           hunks,
			})
			report.Summary.RoutinesRemoved++
			continue
		}

		reasons := make([]string, 0)
		sev := SeverityInfo

		if normLower(lr.Signature) != normLower(rr.Signature) {
			reasons = append(reasons, "signature_changed")
			sev = maxSeverity(sev, SeverityBreaking)
		}
		if lr.IsEncrypted != rr.IsEncrypted {
			reasons = append(reasons, "encryption_changed")
			sev = maxSeverity(sev, SeverityWarning)
		}

		normLeft := NormalizeSQL(lr.Definition, leftRef.Engine, leftRef.DatabaseName, opts)
		normRight := NormalizeSQL(rr.Definition, rightRef.Engine, rightRef.DatabaseName, opts)
		var hunks []DiffLine
		var added, removed int
		var trunc bool
		if normLeft != normRight {
			reasons = append(reasons, "definition_changed")
			sev = maxSeverity(sev, SeverityWarning)
			// Show readable line numbers over raw SQL (or comment/self-DB normalized when options requested).
			displayLeft, displayRight := lr.Definition, rr.Definition
			if opts.IgnoreComments || opts.NormalizeSelfDBName {
				displayOpts := DiffOptions{
					IgnoreComments:      opts.IgnoreComments,
					NormalizeSelfDBName: opts.NormalizeSelfDBName,
					IgnoreWhitespace:    false,
				}
				displayLeft = NormalizeSQL(lr.Definition, leftRef.Engine, leftRef.DatabaseName, displayOpts)
				displayRight = NormalizeSQL(rr.Definition, rightRef.Engine, rightRef.DatabaseName, displayOpts)
			}
			hunks, added, removed, trunc = ComputeLineDiff(displayLeft, displayRight, defaultContextLines)
		}

		if len(reasons) == 0 {
			report.Summary.RoutinesUnchanged++
			continue
		}
		if hunks == nil {
			hunks = make([]DiffLine, 0)
		}
		report.Routines = append(report.Routines, RoutineDiff{
			Key:             routineDisplayKey(rr, leftOv[key] || rightOv[key]),
			SchemaName:      rr.SchemaName,
			Name:            rr.Name,
			RoutineType:     rr.RoutineType,
			BeforeSchema:    lr.SchemaName,
			AfterSchema:     rr.SchemaName,
			Change:          ChangeModified,
			Severity:        sev,
			Reasons:         reasons,
			SignatureBefore: lr.Signature,
			SignatureAfter:  rr.Signature,
			AddedLines:      added,
			RemovedLines:    removed,
			DiffTruncated:   trunc,
			Hunks:           hunks,
		})
		report.Summary.RoutinesModified++
	}

	for key, rr := range rightMap {
		if _, ok := leftMap[key]; ok {
			continue
		}
		hunks, added, removed, trunc := ComputeLineDiff("", rr.Definition, defaultContextLines)
		report.Routines = append(report.Routines, RoutineDiff{
			Key:            routineDisplayKey(rr, rightOv[key]),
			SchemaName:     rr.SchemaName,
			Name:           rr.Name,
			RoutineType:    rr.RoutineType,
			AfterSchema:    rr.SchemaName,
			Change:         ChangeAdded,
			Severity:       SeverityInfo,
			Reasons:        []string{"routine_added"},
			SignatureAfter: rr.Signature,
			AddedLines:     added,
			RemovedLines:   removed,
			DiffTruncated:  trunc,
			Hunks:          hunks,
		})
		report.Summary.RoutinesAdded++
	}
}

func permKey(p storage.BaselinePermission, caseSensitive bool) string {
	scope := normLower(p.ScopeType)
	objName := identNorm(caseSensitive, p.ObjectName)
	if scope == "database" {
		objName = ""
	}
	return strings.Join([]string{
		identNorm(caseSensitive, p.PrincipalName),
		scope,
		objName,
		normLower(p.PermissionName),
	}, "|")
}

func comparePermissions(leftPerms, rightPerms []storage.BaselinePermission, caseSensitive bool, report *DiffReport) {
	leftMap := make(map[string]storage.BaselinePermission, len(leftPerms))
	for _, p := range leftPerms {
		leftMap[permKey(p, caseSensitive)] = p
	}
	rightMap := make(map[string]storage.BaselinePermission, len(rightPerms))
	for _, p := range rightPerms {
		rightMap[permKey(p, caseSensitive)] = p
	}

	for key, lp := range leftMap {
		rp, ok := rightMap[key]
		if !ok {
			sev := SeverityBreaking
			if strings.EqualFold(strings.TrimSpace(lp.State), "DENY") {
				sev = SeverityWarning
			}
			report.Permissions = append(report.Permissions, PermissionDiff{
				PrincipalName:  lp.PrincipalName,
				PrincipalType:  lp.PrincipalType,
				ScopeType:      lp.ScopeType,
				ObjectName:     lp.ObjectName,
				PermissionName: lp.PermissionName,
				StateBefore:    lp.State,
				Change:         ChangeRemoved,
				Severity:       sev,
			})
			report.Summary.PermissionsRemoved++
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(lp.State), strings.TrimSpace(rp.State)) {
			sev := SeverityWarning
			if strings.EqualFold(strings.TrimSpace(rp.State), "DENY") {
				sev = SeverityBreaking
			}
			report.Permissions = append(report.Permissions, PermissionDiff{
				PrincipalName:  rp.PrincipalName,
				PrincipalType:  rp.PrincipalType,
				ScopeType:      rp.ScopeType,
				ObjectName:     rp.ObjectName,
				PermissionName: rp.PermissionName,
				StateBefore:    lp.State,
				StateAfter:     rp.State,
				Change:         ChangeModified,
				Severity:       sev,
			})
			report.Summary.PermissionsModified++
		}
	}

	for key, rp := range rightMap {
		if _, ok := leftMap[key]; ok {
			continue
		}
		sev := SeverityWarning
		if strings.EqualFold(strings.TrimSpace(rp.State), "DENY") {
			sev = SeverityBreaking
		}
		report.Permissions = append(report.Permissions, PermissionDiff{
			PrincipalName:  rp.PrincipalName,
			PrincipalType:  rp.PrincipalType,
			ScopeType:      rp.ScopeType,
			ObjectName:     rp.ObjectName,
			PermissionName: rp.PermissionName,
			StateAfter:     rp.State,
			Change:         ChangeAdded,
			Severity:       sev,
		})
		report.Summary.PermissionsAdded++
	}
}

func membershipKey(m storage.BaselineRoleMembership, caseSensitive bool) string {
	return normLower(m.Scope) + "|" + identNorm(caseSensitive, m.MemberName) + "|" + identNorm(caseSensitive, m.RoleName)
}

func compareRoleMemberships(leftM, rightM []storage.BaselineRoleMembership, caseSensitive bool, report *DiffReport) {
	leftMap := make(map[string]storage.BaselineRoleMembership, len(leftM))
	for _, m := range leftM {
		leftMap[membershipKey(m, caseSensitive)] = m
	}
	rightMap := make(map[string]storage.BaselineRoleMembership, len(rightM))
	for _, m := range rightM {
		rightMap[membershipKey(m, caseSensitive)] = m
	}

	for key, lm := range leftMap {
		if _, ok := rightMap[key]; ok {
			continue
		}
		report.RoleMemberships = append(report.RoleMemberships, RoleMembershipDiff{
			MemberName: lm.MemberName,
			RoleName:   lm.RoleName,
			Scope:      lm.Scope,
			Change:     ChangeRemoved,
			Severity:   SeverityWarning,
		})
		report.Summary.MembershipsRemoved++
	}
	for key, rm := range rightMap {
		if _, ok := leftMap[key]; ok {
			continue
		}
		report.RoleMemberships = append(report.RoleMemberships, RoleMembershipDiff{
			MemberName: rm.MemberName,
			RoleName:   rm.RoleName,
			Scope:      rm.Scope,
			Change:     ChangeAdded,
			Severity:   SeverityWarning,
		})
		report.Summary.MembershipsAdded++
	}
}

func sortDiffReport(r *DiffReport, caseSensitive bool) {
	sort.Slice(r.Objects, func(i, j int) bool {
		if severityRank(r.Objects[i].Severity) != severityRank(r.Objects[j].Severity) {
			return severityRank(r.Objects[i].Severity) < severityRank(r.Objects[j].Severity)
		}
		if changeRank(r.Objects[i].Change) != changeRank(r.Objects[j].Change) {
			return changeRank(r.Objects[i].Change) < changeRank(r.Objects[j].Change)
		}
		if normLower(r.Objects[i].Key) != normLower(r.Objects[j].Key) {
			return normLower(r.Objects[i].Key) < normLower(r.Objects[j].Key)
		}
		return r.Objects[i].Key < r.Objects[j].Key
	})

	sort.Slice(r.ForeignKeys, func(i, j int) bool {
		if severityRank(r.ForeignKeys[i].Severity) != severityRank(r.ForeignKeys[j].Severity) {
			return severityRank(r.ForeignKeys[i].Severity) < severityRank(r.ForeignKeys[j].Severity)
		}
		if changeRank(r.ForeignKeys[i].Change) != changeRank(r.ForeignKeys[j].Change) {
			return changeRank(r.ForeignKeys[i].Change) < changeRank(r.ForeignKeys[j].Change)
		}
		if normLower(r.ForeignKeys[i].Key) != normLower(r.ForeignKeys[j].Key) {
			return normLower(r.ForeignKeys[i].Key) < normLower(r.ForeignKeys[j].Key)
		}
		return r.ForeignKeys[i].Key < r.ForeignKeys[j].Key
	})

	sort.Slice(r.Routines, func(i, j int) bool {
		if severityRank(r.Routines[i].Severity) != severityRank(r.Routines[j].Severity) {
			return severityRank(r.Routines[i].Severity) < severityRank(r.Routines[j].Severity)
		}
		if changeRank(r.Routines[i].Change) != changeRank(r.Routines[j].Change) {
			return changeRank(r.Routines[i].Change) < changeRank(r.Routines[j].Change)
		}
		if normLower(r.Routines[i].Key) != normLower(r.Routines[j].Key) {
			return normLower(r.Routines[i].Key) < normLower(r.Routines[j].Key)
		}
		if r.Routines[i].Key != r.Routines[j].Key {
			return r.Routines[i].Key < r.Routines[j].Key
		}
		return r.Routines[i].RoutineType < r.Routines[j].RoutineType
	})

	sort.Slice(r.Permissions, func(i, j int) bool {
		if severityRank(r.Permissions[i].Severity) != severityRank(r.Permissions[j].Severity) {
			return severityRank(r.Permissions[i].Severity) < severityRank(r.Permissions[j].Severity)
		}
		if changeRank(r.Permissions[i].Change) != changeRank(r.Permissions[j].Change) {
			return changeRank(r.Permissions[i].Change) < changeRank(r.Permissions[j].Change)
		}
		ki := permKey(storage.BaselinePermission{
			PrincipalName: r.Permissions[i].PrincipalName, ScopeType: r.Permissions[i].ScopeType,
			ObjectName: r.Permissions[i].ObjectName, PermissionName: r.Permissions[i].PermissionName,
		}, caseSensitive)
		kj := permKey(storage.BaselinePermission{
			PrincipalName: r.Permissions[j].PrincipalName, ScopeType: r.Permissions[j].ScopeType,
			ObjectName: r.Permissions[j].ObjectName, PermissionName: r.Permissions[j].PermissionName,
		}, caseSensitive)
		if ki != kj {
			return ki < kj
		}
		return r.Permissions[i].PrincipalName < r.Permissions[j].PrincipalName
	})

	sort.Slice(r.RoleMemberships, func(i, j int) bool {
		if changeRank(r.RoleMemberships[i].Change) != changeRank(r.RoleMemberships[j].Change) {
			return changeRank(r.RoleMemberships[i].Change) < changeRank(r.RoleMemberships[j].Change)
		}
		li := r.RoleMemberships[i].MemberName + "|" + r.RoleMemberships[i].RoleName
		lj := r.RoleMemberships[j].MemberName + "|" + r.RoleMemberships[j].RoleName
		if normLower(li) != normLower(lj) {
			return normLower(li) < normLower(lj)
		}
		return li < lj
	})
}

func tallySummary(r *DiffReport) {
	bump := func(sev string) {
		r.Summary.TotalChanges++
		switch sev {
		case SeverityBreaking:
			r.Summary.BreakingCount++
		case SeverityWarning:
			r.Summary.WarningCount++
		default:
			r.Summary.InfoCount++
		}
	}

	for _, o := range r.Objects {
		bump(o.Severity)
		for _, c := range o.ColumnDiffs {
			switch c.Change {
			case ChangeAdded:
				r.Summary.ColumnsAdded++
			case ChangeRemoved:
				r.Summary.ColumnsRemoved++
			case ChangeModified:
				r.Summary.ColumnsModified++
			}
		}
	}
	for _, fk := range r.ForeignKeys {
		bump(fk.Severity)
	}
	for _, rt := range r.Routines {
		bump(rt.Severity)
	}
	for _, p := range r.Permissions {
		bump(p.Severity)
	}
	for _, m := range r.RoleMemberships {
		bump(m.Severity)
	}
}
