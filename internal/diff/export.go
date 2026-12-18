package diff

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"tejonmap/internal/exporter"
	"tejonmap/internal/scanner"
)

// RenderOptions configures language and host-anonymization for exported diff reports.
type RenderOptions struct {
	Locale      string
	RedactHosts bool
	Redactor    *exporter.Redactor
}

func isEnglish(loc string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(loc)), "en")
}

func sanitizeReportForExport(rep DiffReport, opts RenderOptions) DiffReport {
	out := rep
	var red *exporter.Redactor
	if opts.RedactHosts {
		red = opts.Redactor
		if red == nil {
			red = exporter.NewRedactor(nil, nil)
		}
		// Pre-register the report's own servers and accounts (including deleted ones).
		if strings.TrimSpace(rep.Left.ServerName) != "" {
			red.RegisterHost(rep.Left.ServerName)
		}
		if strings.TrimSpace(rep.Right.ServerName) != "" {
			red.RegisterHost(rep.Right.ServerName)
		}
		loginSet := make(map[string]struct{})
		for _, p := range rep.Permissions {
			if n := strings.TrimSpace(p.PrincipalName); n != "" {
				loginSet[n] = struct{}{}
			}
		}
		for _, m := range rep.RoleMemberships {
			if n := strings.TrimSpace(m.MemberName); n != "" {
				loginSet[n] = struct{}{}
			}
			if n := strings.TrimSpace(m.RoleName); n != "" && !exporter.IsBuiltInSQLRole(n) {
				loginSet[n] = struct{}{}
			}
		}
		if len(loginSet) > 0 {
			logins := make([]string, 0, len(loginSet))
			for l := range loginSet {
				logins = append(logins, l)
			}
			sort.Slice(logins, func(i, j int) bool {
				li, lj := strings.ToLower(logins[i]), strings.ToLower(logins[j])
				if li != lj {
					return li < lj
				}
				return logins[i] < logins[j]
			})
			for _, l := range logins {
				red.RegisterLogin(l)
			}
		}
		// Pre-register linked servers / embedded remote targets from routine SQL hunks (covers deleted servers).
		for _, rt := range rep.Routines {
			red.PreRegisterFromSQL(rt.SignatureBefore)
			red.PreRegisterFromSQL(rt.SignatureAfter)
			for _, dl := range rt.Hunks {
				red.PreRegisterFromSQL(dl.Text)
			}
		}
	}

	scrubText := func(s string) string {
		if s == "" {
			return ""
		}
		if red != nil {
			return red.RedactText(s)
		}
		return scanner.SanitizeSecrets(s)
	}
	scrubLogin := func(s string) string {
		if s == "" {
			return ""
		}
		if red != nil {
			return red.AnonymizeLogin(scanner.SanitizeSecrets(s))
		}
		return scanner.SanitizeSecrets(s)
	}

	if red != nil {
		if strings.TrimSpace(rep.Left.ServerName) != "" {
			out.Left.ServerName = red.AnonymizeHost(rep.Left.ServerName)
		} else {
			out.Left.ServerName = "HOST_01"
		}
		if strings.TrimSpace(rep.Right.ServerName) != "" {
			out.Right.ServerName = red.AnonymizeHost(rep.Right.ServerName)
		} else {
			out.Right.ServerName = "HOST_02"
		}
	}
	out.Left.Label = scrubText(out.Left.Label)
	out.Right.Label = scrubText(out.Right.Label)

	if len(rep.Objects) > 0 {
		objs := make([]ObjectDiff, len(rep.Objects))
		for i, o := range rep.Objects {
			oCopy := o
			if len(o.ColumnDiffs) > 0 {
				cols := make([]ColumnDiff, len(o.ColumnDiffs))
				for j, c := range o.ColumnDiffs {
					cCopy := c
					if c.Before != nil {
						bc := *c.Before
						bc.DefaultExpr = scrubText(bc.DefaultExpr)
						bc.CheckOrEnumValues = scrubText(bc.CheckOrEnumValues)
						cCopy.Before = &bc
					}
					if c.After != nil {
						ac := *c.After
						ac.DefaultExpr = scrubText(ac.DefaultExpr)
						ac.CheckOrEnumValues = scrubText(ac.CheckOrEnumValues)
						cCopy.After = &ac
					}
					if len(c.Reasons) > 0 {
						rs := make([]string, len(c.Reasons))
						for k, r := range c.Reasons {
							rs[k] = scrubText(r)
						}
						cCopy.Reasons = rs
					}
					cols[j] = cCopy
				}
				oCopy.ColumnDiffs = cols
			}
			objs[i] = oCopy
		}
		out.Objects = objs
	}

	routines := make([]RoutineDiff, len(rep.Routines))
	for i, rt := range rep.Routines {
		rtCopy := rt
		rtCopy.SignatureBefore = scrubText(rt.SignatureBefore)
		rtCopy.SignatureAfter = scrubText(rt.SignatureAfter)
		if len(rt.Hunks) > 0 {
			hunks := make([]DiffLine, len(rt.Hunks))
			for j, dl := range rt.Hunks {
				dl.Text = scrubText(dl.Text)
				hunks[j] = dl
			}
			rtCopy.Hunks = hunks
		}
		routines[i] = rtCopy
	}
	out.Routines = routines

	if len(rep.Permissions) > 0 {
		perms := make([]PermissionDiff, len(rep.Permissions))
		for i, p := range rep.Permissions {
			pCopy := p
			pCopy.PrincipalName = scrubLogin(p.PrincipalName)
			pCopy.ObjectName = scrubText(p.ObjectName)
			perms[i] = pCopy
		}
		out.Permissions = perms
	}

	if len(rep.RoleMemberships) > 0 {
		rms := make([]RoleMembershipDiff, len(rep.RoleMemberships))
		for i, m := range rep.RoleMemberships {
			mCopy := m
			mCopy.MemberName = scrubLogin(m.MemberName)
			if red != nil && !exporter.IsBuiltInSQLRole(m.RoleName) {
				mCopy.RoleName = scrubLogin(m.RoleName)
			} else {
				mCopy.RoleName = scrubText(m.RoleName)
			}
			rms[i] = mCopy
		}
		out.RoleMemberships = rms
	}

	if len(rep.ImpactedApps) > 0 {
		apps := make([]ImpactedApplication, len(rep.ImpactedApps))
		for i, a := range rep.ImpactedApps {
			aCopy := a
			aCopy.Name = scrubText(a.Name)
			aCopy.Owner = scrubText(a.Owner)
			if len(a.MatchedAssets) > 0 {
				assets := make([]string, len(a.MatchedAssets))
				for j, asset := range a.MatchedAssets {
					assets[j] = scrubText(asset)
				}
				aCopy.MatchedAssets = assets
			}
			apps[i] = aCopy
		}
		out.ImpactedApps = apps
	}
	return out
}

func impactScopeLabel(scope string, en bool) string {
	switch scope {
	case "direct":
		return tern(en, "Direct asset", "Activo directo")
	case "database":
		return tern(en, "Database", "Base de datos")
	case "server":
		return tern(en, "Server", "Servidor")
	default:
		return scope
	}
}

func mdEscapeCell(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(v), "|", "\\|"), "\n", " ")
}

func sideDisplayName(ref DiffSideRef, en bool) string {
	base := fmt.Sprintf("%s / %s", ref.ServerName, ref.DatabaseName)
	if ref.Kind == SideKindBaseline && strings.TrimSpace(ref.Label) != "" {
		return fmt.Sprintf("%s (%s)", ref.Label, base)
	}
	if ref.Kind == SideKindCurrentDB {
		if en {
			return fmt.Sprintf("Current state (%s)", base)
		}
		return fmt.Sprintf("Estado actual (%s)", base)
	}
	return base
}

func sevLabel(sev string, en bool) string {
	switch sev {
	case SeverityBreaking:
		if en {
			return "BREAKING"
		}
		return "CRÍTICO"
	case SeverityWarning:
		if en {
			return "WARNING"
		}
		return "ATENCIÓN"
	default:
		if en {
			return "INFO"
		}
		return "INFORMATIVO"
	}
}

func changeLabel(ch string, en bool) string {
	switch ch {
	case ChangeRemoved:
		if en {
			return "REMOVED"
		}
		return "ELIMINADO"
	case ChangeAdded:
		if en {
			return "ADDED"
		}
		return "AGREGADO"
	default:
		if en {
			return "MODIFIED"
		}
		return "MODIFICADO"
	}
}

// RenderJSON serializes the sanitized DiffReport as formatted JSON.
func RenderJSON(rep DiffReport, opts RenderOptions) (string, error) {
	clean := sanitizeReportForExport(rep, opts)
	b, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal diff report json: %w", err)
	}
	return string(b) + "\n", nil
}

func formatDiffNoteText(note string, en bool) string {
	switch note {
	case "view_definitions_not_compared":
		if en {
			return "One or both sides contain views without a stored SQL definition hash (legacy baseline): changes inside view SQL that do not alter output columns are not detected."
		}
		return "Uno o ambos lados contienen vistas sin hash de definición SQL guardado (línea base anterior): los cambios en el SQL interno de una vista que no alteren sus columnas no se detectan."
	case "cross_engine_comparison":
		if en {
			return "Cross-engine comparison: type names and SQL dialects may differ between engines."
		}
		return "Comparación entre motores distintos: los tipos de datos y dialectos SQL pueden diferir."
	case "schema_name_collision_when_ignored":
		if en {
			return "Schema names were kept for objects/routines that collide across schemas even with Ignore Schema enabled."
		}
		return "Se conservaron los nombres de esquema en objetos o rutinas que colisionan entre esquemas aunque «Ignorar esquema» esté activo."
	default:
		return note
	}
}

// RenderMarkdown builds a complete, human-readable Markdown change report (0 data rows).
func RenderMarkdown(rep DiffReport, opts RenderOptions) string {
	en := isEnglish(opts.Locale)
	clean := sanitizeReportForExport(rep, opts)
	var b strings.Builder

	if en {
		b.WriteString("# TejonMap — Database Change Report\n\n")
		fmt.Fprintf(&b, "- **Source (A):** %s\n", sideDisplayName(clean.Left, true))
		fmt.Fprintf(&b, "- **Target (B):** %s\n", sideDisplayName(clean.Right, true))
		fmt.Fprintf(&b, "- **Generated at:** %s\n", clean.GeneratedAt)
		fmt.Fprintf(&b, "- **Privacy:** 0 data rows included · Hosts anonymized: %v\n\n", opts.RedactHosts)
		b.WriteString("## Summary\n\n")
		b.WriteString("| Metric | Count |\n| --- | ---: |\n")
		fmt.Fprintf(&b, "| Total changes | %d |\n", clean.Summary.TotalChanges)
		fmt.Fprintf(&b, "| Breaking | %d |\n", clean.Summary.BreakingCount)
		fmt.Fprintf(&b, "| Warning | %d |\n", clean.Summary.WarningCount)
		fmt.Fprintf(&b, "| Info | %d |\n", clean.Summary.InfoCount)
		fmt.Fprintf(&b, "| Objects (+ / ~ / -) | +%d / ~%d / -%d |\n", clean.Summary.ObjectsAdded, clean.Summary.ObjectsModified, clean.Summary.ObjectsRemoved)
		fmt.Fprintf(&b, "| Routines (+ / ~ / -) | +%d / ~%d / -%d |\n", clean.Summary.RoutinesAdded, clean.Summary.RoutinesModified, clean.Summary.RoutinesRemoved)
		fmt.Fprintf(&b, "| Foreign Keys (+ / -) | +%d / -%d |\n", clean.Summary.ForeignKeysAdded, clean.Summary.ForeignKeysRemoved)
		fmt.Fprintf(&b, "| Permissions (+ / ~ / -) | +%d / ~%d / -%d |\n\n", clean.Summary.PermissionsAdded, clean.Summary.PermissionsModified, clean.Summary.PermissionsRemoved)
	} else {
		b.WriteString("# TejonMap — Reporte de Cambios de Base de Datos\n\n")
		fmt.Fprintf(&b, "- **Origen (A):** %s\n", sideDisplayName(clean.Left, false))
		fmt.Fprintf(&b, "- **Destino (B):** %s\n", sideDisplayName(clean.Right, false))
		fmt.Fprintf(&b, "- **Generado el:** %s\n", clean.GeneratedAt)
		fmt.Fprintf(&b, "- **Privacidad:** 0 filas de datos · Hosts anonimizados: %v\n\n", opts.RedactHosts)
		b.WriteString("## Resumen\n\n")
		b.WriteString("| Métrica | Cantidad |\n| --- | ---: |\n")
		fmt.Fprintf(&b, "| Total cambios | %d |\n", clean.Summary.TotalChanges)
		fmt.Fprintf(&b, "| Críticos (Breaking) | %d |\n", clean.Summary.BreakingCount)
		fmt.Fprintf(&b, "| Atención | %d |\n", clean.Summary.WarningCount)
		fmt.Fprintf(&b, "| Informativos | %d |\n", clean.Summary.InfoCount)
		fmt.Fprintf(&b, "| Tablas y vistas (+ / ~ / -) | +%d / ~%d / -%d |\n", clean.Summary.ObjectsAdded, clean.Summary.ObjectsModified, clean.Summary.ObjectsRemoved)
		fmt.Fprintf(&b, "| Rutinas y triggers (+ / ~ / -) | +%d / ~%d / -%d |\n", clean.Summary.RoutinesAdded, clean.Summary.RoutinesModified, clean.Summary.RoutinesRemoved)
		fmt.Fprintf(&b, "| Claves foráneas (+ / -) | +%d / -%d |\n", clean.Summary.ForeignKeysAdded, clean.Summary.ForeignKeysRemoved)
		fmt.Fprintf(&b, "| Permisos (+ / ~ / -) | +%d / ~%d / -%d |\n\n", clean.Summary.PermissionsAdded, clean.Summary.PermissionsModified, clean.Summary.PermissionsRemoved)
	}

	if len(clean.Notes) > 0 {
		if en {
			b.WriteString("## Notes\n\n")
		} else {
			b.WriteString("## Avisos de comparación\n\n")
		}
		for _, n := range clean.Notes {
			fmt.Fprintf(&b, "- %s\n", formatDiffNoteText(n, en))
		}
		b.WriteString("\n")
	}

	if clean.Summary.TotalChanges == 0 {
		if en {
			b.WriteString("_No differences detected under the active comparison options._\n")
		} else {
			b.WriteString("_No se detectaron diferencias con las opciones de comparación activas._\n")
		}
		return b.String()
	}

	if len(clean.ImpactedApps) > 0 {
		if en {
			fmt.Fprintf(&b, "## Impacted Applications (%d)\n\n", len(clean.ImpactedApps))
			b.WriteString("| Application | Criticality | Scope | Breaking / Warning / Info | Matched assets |\n")
			b.WriteString("| --- | --- | --- | --- | --- |\n")
		} else {
			fmt.Fprintf(&b, "## Aplicaciones impactadas (%d)\n\n", len(clean.ImpactedApps))
			b.WriteString("| Aplicación | Criticidad | Alcance | Críticos / Atención / Info | Activos coincidentes |\n")
			b.WriteString("| --- | --- | --- | --- | --- |\n")
		}
		for _, app := range clean.ImpactedApps {
			fmt.Fprintf(&b, "| %s | %s | %s | %d / %d / %d | %s |\n",
				mdEscapeCell(app.Name),
				mdEscapeCell(strings.ToUpper(app.Criticality)),
				mdEscapeCell(impactScopeLabel(app.MatchScope, en)),
				app.BreakingHits, app.WarningHits, app.InfoHits,
				mdEscapeCell(strings.Join(app.MatchedAssets, ", ")),
			)
		}
		b.WriteString("\n")
	}

	if len(clean.Objects) > 0 {
		if en {
			b.WriteString("## Tables & Views\n\n")
		} else {
			b.WriteString("## Tablas y Vistas\n\n")
		}
		for _, obj := range clean.Objects {
			fmt.Fprintf(&b, "### [%s · %s] `%s` (%s)\n\n", sevLabel(obj.Severity, en), changeLabel(obj.Change, en), obj.Key, obj.ObjectType)
			for _, col := range obj.ColumnDiffs {
				typeDesc := ""
				if col.Before != nil && col.After != nil {
					typeDesc = fmt.Sprintf(" (`%s` -> `%s`)", col.Before.DataType, col.After.DataType)
				} else if col.Before != nil {
					typeDesc = fmt.Sprintf(" (`%s`)", col.Before.DataType)
				} else if col.After != nil {
					typeDesc = fmt.Sprintf(" (`%s`)", col.After.DataType)
				}
				fmt.Fprintf(&b, "- **[%s · %s]** `%s`%s — %s\n", sevLabel(col.Severity, en), changeLabel(col.Change, en), col.ColumnName, typeDesc, strings.Join(col.Reasons, ", "))
			}
			b.WriteString("\n")
		}
	}

	if len(clean.ForeignKeys) > 0 {
		if en {
			b.WriteString("## Foreign Keys\n\n")
		} else {
			b.WriteString("## Claves Foráneas\n\n")
		}
		for _, fk := range clean.ForeignKeys {
			fmt.Fprintf(&b, "- **[%s · %s]** `%s` (%s)\n", sevLabel(fk.Severity, en), changeLabel(fk.Change, en), fk.Key, fk.ConstraintName)
		}
		b.WriteString("\n")
	}

	if len(clean.Routines) > 0 {
		if en {
			b.WriteString("## Routines & Triggers\n\n")
		} else {
			b.WriteString("## Rutinas y Triggers\n\n")
		}
		for _, rt := range clean.Routines {
			fmt.Fprintf(&b, "### [%s · %s] `%s` (%s) · +%d / -%d\n\n", sevLabel(rt.Severity, en), changeLabel(rt.Change, en), rt.Key, rt.RoutineType, rt.AddedLines, rt.RemovedLines)
			if rt.SignatureBefore != rt.SignatureAfter && (rt.SignatureBefore != "" || rt.SignatureAfter != "") {
				fmt.Fprintf(&b, "- Signature: `%s` -> `%s`\n\n", rt.SignatureBefore, rt.SignatureAfter)
			}
			if len(rt.Hunks) > 0 {
				b.WriteString("```diff\n")
				for _, dl := range rt.Hunks {
					prefix := " "
					if dl.Kind == "add" {
						prefix = "+"
					} else if dl.Kind == "remove" {
						prefix = "-"
					}
					fmt.Fprintf(&b, "%s%s\n", prefix, dl.Text)
				}
				b.WriteString("```\n\n")
			}
		}
	}

	if len(clean.Permissions) > 0 || len(clean.RoleMemberships) > 0 {
		if en {
			b.WriteString("## Permissions & Roles\n\n")
		} else {
			b.WriteString("## Permisos y Roles\n\n")
		}
		for _, p := range clean.Permissions {
			state := p.StateAfter
			if p.StateBefore != "" && p.StateAfter != "" {
				state = p.StateBefore + " -> " + p.StateAfter
			} else if p.StateBefore != "" {
				state = p.StateBefore
			}
			fmt.Fprintf(&b, "- **[%s · %s]** `%s` · %s `%s` · `%s` (%s)\n", sevLabel(p.Severity, en), changeLabel(p.Change, en), p.PrincipalName, p.ScopeType, p.ObjectName, p.PermissionName, state)
		}
		for _, m := range clean.RoleMemberships {
			fmt.Fprintf(&b, "- **[%s · %s]** `%s` -> `%s` (%s)\n", sevLabel(m.Severity, en), changeLabel(m.Change, en), m.MemberName, m.RoleName, m.Scope)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// BuildAIContextSnippet produces a concise, anonymized Markdown diff brief ready to paste or attach
// inside TejonMap's AI Context Builder (always 0 data rows, with hosts anonymized when requested).
func BuildAIContextSnippet(rep DiffReport, opts RenderOptions) string {
	en := isEnglish(opts.Locale)
	md := RenderMarkdown(rep, opts)
	var b strings.Builder
	if en {
		b.WriteString("<!-- TejonMap AI Change Context: 0 data rows · metadata diff only -->\n")
		b.WriteString("## Database Drift Context for AI Review\n\n")
		b.WriteString("Analyze the schema, routine SQL, and permission changes below. Highlight breaking risks, migration impacts, and rollback recommendations.\n\n")
	} else {
		b.WriteString("<!-- Contexto de Cambios TejonMap IA: 0 filas de datos · solo diff de metadatos -->\n")
		b.WriteString("## Contexto de Cambios de BD para Revisión con IA\n\n")
		b.WriteString("Analiza los cambios de esquema, código SQL de rutinas y permisos a continuación. Identifica riesgos críticos (breaking changes), impacto en aplicaciones y recomendaciones de despliegue o rollback.\n\n")
	}
	b.WriteString(md)
	return b.String()
}

// RenderHTML builds a standalone, self-contained HTML5 report with strict HTML escaping (zero external links or JS).
func RenderHTML(rep DiffReport, opts RenderOptions) string {
	en := isEnglish(opts.Locale)
	clean := sanitizeReportForExport(rep, opts)
	esc := html.EscapeString

	title := "TejonMap — Reporte de Cambios de BD"
	if en {
		title = "TejonMap — Database Change Report"
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"")
	if en {
		b.WriteString("en")
	} else {
		b.WriteString("es")
	}
	b.WriteString("\">\n<head>\n<meta charset=\"utf-8\" />\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />\n<title>")
	b.WriteString(esc(title))
	b.WriteString("</title>\n<style>")
	b.WriteString(`
body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;margin:0;padding:24px;background:#f8fafc;color:#0f172a;line-height:1.5}
.wrap{max-width:1040px;margin:0 auto}
header{background:#0f1f38;color:#fff;padding:20px 24px;border-radius:12px;margin-bottom:20px}
header h1{margin:0 0 6px;font-size:20px}
header p{margin:3px 0;font-size:13px;color:#cbd5e1}
.kpis{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-bottom:20px}
.kpi{background:#fff;border:1px solid #e2e8f0;border-radius:10px;padding:12px 14px}
.kpi .lbl{font-size:11px;text-transform:uppercase;color:#64748b;font-weight:700}
.kpi .val{font-size:22px;font-weight:800;margin-top:2px}
.kpi.brk .val{color:#b91c1c}.kpi.wrn .val{color:#b45309}.kpi.inf .val{color:#0369a1}
section{background:#fff;border:1px solid #e2e8f0;border-radius:10px;padding:16px 20px;margin-bottom:16px}
h2{margin:0 0 12px;font-size:15px;color:#0f1f38;border-bottom:1px solid #e2e8f0;padding-bottom:6px}
.card{border:1px solid #e2e8f0;border-radius:8px;padding:12px;margin-bottom:10px}
.badge{display:inline-block;padding:2px 7px;border-radius:4px;font-size:11px;font-weight:700;margin-right:6px}
.sev-breaking{background:#fee2e2;color:#991b1b}.sev-warning{background:#fef3c7;color:#92400e}.sev-info{background:#e0f2fe;color:#075985}
.chg-removed{background:#fecaca;color:#7f1d1d}.chg-added{background:#d1fae5;color:#065f46}.chg-modified{background:#fde68a;color:#78350f}
code,pre{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
table{width:100%;border-collapse:collapse;font-size:12px;margin-top:8px}
th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #f1f5f9}
th{color:#64748b;font-size:11px;text-transform:uppercase}
.diff{background:#0b1220;color:#e2e8f0;border-radius:8px;padding:10px;overflow-x:auto;font-size:12px;margin-top:8px}
.dl{white-space:pre;padding:1px 6px}.dl-add{background:#064e3b;color:#a7f3d0}.dl-remove{background:#7f1d1d;color:#fecaca}
footer{text-align:center;font-size:11px;color:#64748b;margin-top:24px}
`)
	b.WriteString("</style>\n</head>\n<body>\n<div class=\"wrap\">\n<header>\n<h1>")
	b.WriteString(esc(title))
	b.WriteString("</h1>\n")
	fmt.Fprintf(&b, "<p><strong>%s:</strong> %s &rarr; <strong>%s:</strong> %s</p>\n",
		esc(tern(en, "Source (A)", "Origen (A)")), esc(sideDisplayName(clean.Left, en)),
		esc(tern(en, "Target (B)", "Destino (B)")), esc(sideDisplayName(clean.Right, en)),
	)
	fmt.Fprintf(&b, "<p>%s · %s</p>\n</header>\n",
		esc(clean.GeneratedAt),
		esc(tern(en, "0 data rows included · generated offline by TejonMap", "0 filas de datos · generado offline por TejonMap")),
	)

	b.WriteString("<div class=\"kpis\">\n")
	fmt.Fprintf(&b, "<div class=\"kpi\"><div class=\"lbl\">%s</div><div class=\"val\">%d</div></div>\n", esc(tern(en, "Total", "Total cambios")), clean.Summary.TotalChanges)
	fmt.Fprintf(&b, "<div class=\"kpi brk\"><div class=\"lbl\">%s</div><div class=\"val\">%d</div></div>\n", esc(tern(en, "Breaking", "Críticos")), clean.Summary.BreakingCount)
	fmt.Fprintf(&b, "<div class=\"kpi wrn\"><div class=\"lbl\">%s</div><div class=\"val\">%d</div></div>\n", esc(tern(en, "Warning", "Atención")), clean.Summary.WarningCount)
	fmt.Fprintf(&b, "<div class=\"kpi inf\"><div class=\"lbl\">%s</div><div class=\"val\">%d</div></div>\n", esc(tern(en, "Info", "Informativos")), clean.Summary.InfoCount)
	b.WriteString("</div>\n")

	if len(clean.Notes) > 0 {
		b.WriteString("<section>\n")
		fmt.Fprintf(&b, "<h2>%s</h2>\n<ul>\n", esc(tern(en, "Comparison notes", "Avisos de comparación")))
		for _, n := range clean.Notes {
			fmt.Fprintf(&b, "<li>%s</li>\n", esc(formatDiffNoteText(n, en)))
		}
		b.WriteString("</ul>\n</section>\n")
	}

	if clean.Summary.TotalChanges == 0 {
		fmt.Fprintf(&b, "<section><p>%s</p></section>\n", esc(tern(en, "No differences detected.", "No se detectaron diferencias.")))
	} else {
		if len(clean.ImpactedApps) > 0 {
			fmt.Fprintf(&b, "<section><h2>%s (%d)</h2><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>\n",
				esc(tern(en, "Impacted Applications", "Aplicaciones impactadas")),
				len(clean.ImpactedApps),
				esc(tern(en, "Application", "Aplicación")),
				esc(tern(en, "Criticality", "Criticidad")),
				esc(tern(en, "Scope", "Alcance")),
				esc(tern(en, "Breaking / Warning / Info", "Críticos / Atención / Info")),
				esc(tern(en, "Matched assets", "Activos coincidentes")),
			)
			for _, app := range clean.ImpactedApps {
				fmt.Fprintf(&b, "<tr><td><strong>%s</strong></td><td>%s</td><td>%s</td><td>%d / %d / %d</td><td><code>%s</code></td></tr>\n",
					esc(app.Name),
					esc(strings.ToUpper(app.Criticality)),
					esc(impactScopeLabel(app.MatchScope, en)),
					app.BreakingHits, app.WarningHits, app.InfoHits,
					esc(strings.Join(app.MatchedAssets, ", ")),
				)
			}
			b.WriteString("</tbody></table></section>\n")
		}
		if len(clean.Objects) > 0 {
			fmt.Fprintf(&b, "<section><h2>%s (%d)</h2>\n", esc(tern(en, "Tables & Views", "Tablas y Vistas")), len(clean.Objects))
			for _, obj := range clean.Objects {
				fmt.Fprintf(&b, "<div class=\"card\"><span class=\"badge chg-%s\">%s</span><span class=\"badge sev-%s\">%s</span><strong><code>%s</code></strong> (%s)",
					esc(obj.Change), esc(changeLabel(obj.Change, en)), esc(obj.Severity), esc(sevLabel(obj.Severity, en)), esc(obj.Key), esc(obj.ObjectType))
				if len(obj.ColumnDiffs) > 0 {
					b.WriteString("<table><tbody>")
					for _, col := range obj.ColumnDiffs {
						td := ""
						if col.Before != nil && col.After != nil {
							td = col.Before.DataType + " -> " + col.After.DataType
						} else if col.Before != nil {
							td = col.Before.DataType
						} else if col.After != nil {
							td = col.After.DataType
						}
						fmt.Fprintf(&b, "<tr><td><span class=\"badge chg-%s\">%s</span></td><td><code>%s</code></td><td><code>%s</code></td><td>%s</td></tr>",
							esc(col.Change), esc(changeLabel(col.Change, en)), esc(col.ColumnName), esc(td), esc(strings.Join(col.Reasons, ", ")))
					}
					b.WriteString("</tbody></table>")
				}
				b.WriteString("</div>\n")
			}
			b.WriteString("</section>\n")
		}

		if len(clean.ForeignKeys) > 0 {
			fmt.Fprintf(&b, "<section><h2>%s (%d)</h2><ul>\n", esc(tern(en, "Foreign Keys", "Claves Foráneas")), len(clean.ForeignKeys))
			for _, fk := range clean.ForeignKeys {
				fmt.Fprintf(&b, "<li><span class=\"badge chg-%s\">%s</span><span class=\"badge sev-%s\">%s</span><code>%s</code> (%s)</li>\n",
					esc(fk.Change), esc(changeLabel(fk.Change, en)), esc(fk.Severity), esc(sevLabel(fk.Severity, en)), esc(fk.Key), esc(fk.ConstraintName))
			}
			b.WriteString("</ul></section>\n")
		}

		if len(clean.Routines) > 0 {
			fmt.Fprintf(&b, "<section><h2>%s (%d)</h2>\n", esc(tern(en, "Routines & Triggers", "Rutinas y Triggers")), len(clean.Routines))
			for _, rt := range clean.Routines {
				fmt.Fprintf(&b, "<div class=\"card\"><span class=\"badge chg-%s\">%s</span><span class=\"badge sev-%s\">%s</span><strong><code>%s</code></strong> (%s · +%d/-%d)",
					esc(rt.Change), esc(changeLabel(rt.Change, en)), esc(rt.Severity), esc(sevLabel(rt.Severity, en)), esc(rt.Key), esc(rt.RoutineType), rt.AddedLines, rt.RemovedLines)
				if len(rt.Hunks) > 0 {
					b.WriteString("<div class=\"diff\">")
					for _, dl := range rt.Hunks {
						cls := "dl"
						prefix := " "
						if dl.Kind == "add" {
							cls = "dl dl-add"
							prefix = "+"
						} else if dl.Kind == "remove" {
							cls = "dl dl-remove"
							prefix = "-"
						}
						fmt.Fprintf(&b, "<div class=\"%s\">%s%s</div>", cls, prefix, esc(dl.Text))
					}
					b.WriteString("</div>")
				}
				b.WriteString("</div>\n")
			}
			b.WriteString("</section>\n")
		}

		if len(clean.Permissions) > 0 || len(clean.RoleMemberships) > 0 {
			fmt.Fprintf(&b, "<section><h2>%s</h2><table><tbody>\n", esc(tern(en, "Permissions & Roles", "Permisos y Roles")))
			for _, p := range clean.Permissions {
				st := p.StateAfter
				if p.StateBefore != "" && p.StateAfter != "" {
					st = p.StateBefore + " -> " + p.StateAfter
				} else if p.StateBefore != "" {
					st = p.StateBefore
				}
				fmt.Fprintf(&b, "<tr><td><span class=\"badge chg-%s\">%s</span></td><td>%s</td><td>%s</td><td><code>%s</code></td><td><code>%s</code></td><td>%s</td></tr>\n",
					esc(p.Change), esc(changeLabel(p.Change, en)), esc(p.PrincipalName), esc(p.ScopeType), esc(p.ObjectName), esc(p.PermissionName), esc(st))
			}
			for _, m := range clean.RoleMemberships {
				fmt.Fprintf(&b, "<tr><td><span class=\"badge chg-%s\">%s</span></td><td>%s</td><td>%s</td><td colspan=\"3\"><code>%s</code></td></tr>\n",
					esc(m.Change), esc(changeLabel(m.Change, en)), esc(m.MemberName), esc(m.Scope), esc(m.RoleName))
			}
			b.WriteString("</tbody></table></section>\n")
		}
	}

	b.WriteString("<footer>TejonMap · Inkun Software</footer>\n</div>\n</body>\n</html>\n")
	return b.String()
}

func tern(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
