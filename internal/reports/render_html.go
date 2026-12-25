package reports

import (
	"fmt"
	"html"
	"strings"
)

func esc(s string) string {
	return html.EscapeString(s)
}

func tern(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

func renderHTML(req ReportRequest, ds Dataset, summary ReportSummary, data ReportData, scopeLabel string) string {
	en := isEnglish(req.Branding.Locale)
	title := req.Branding.Title
	if title == "" {
		title = defaultReportTitle(req.Template, en)
	}
	lang := tern(en, "en", "es")
	privacyBadge := tern(en,
		"0 user rows · known secret patterns redacted",
		"0 filas de usuario · secretos conocidos redactados",
	)
	if summary.Redacted {
		privacyBadge += tern(en, " · hosts/accounts anonymized", " · hosts/cuentas anonimizados")
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="` + lang + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`)
	fmt.Fprintf(&b, "<title>%s — TejonMap</title>", esc(title))
	b.WriteString(`<style>
:root{--tm-teal:#0F766E;--tm-ink:#0F172A;--tm-muted:#475569;--tm-line:#CBD5E1;--tm-soft:#F8FAFC;--tm-teal-soft:#F0FDFA}
*{box-sizing:border-box}
body{margin:0;padding:24px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;color:var(--tm-ink);background:#F1F5F9;font-size:12px;line-height:1.45}
.sheet{max-width:1180px;margin:0 auto;background:#fff;border:1px solid #E2E8F0;border-radius:12px;padding:28px 32px;box-shadow:0 4px 18px rgba(15,23,42,.06)}
.hdr{display:flex;justify-content:space-between;align-items:flex-start;gap:20px;border-bottom:2px solid var(--tm-teal);padding-bottom:16px;margin-bottom:20px}
.hdr-left{display:flex;align-items:center;gap:16px;min-width:0}
.brand-logo{height:44px;width:auto;display:block;flex-shrink:0}
h1{margin:0;font-size:20px;color:var(--tm-ink);line-height:1.2}
.sub{margin:4px 0 0;color:var(--tm-muted);font-size:12px}
.meta{text-align:right;font-size:11px;color:var(--tm-muted);white-space:nowrap}
.meta strong{color:var(--tm-ink)}
.badge{display:inline-block;margin-top:6px;padding:2px 8px;border-radius:999px;border:1px solid #99F6E4;background:var(--tm-teal-soft);color:var(--tm-teal);font-size:10px;font-weight:600}
.kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(145px,1fr));gap:10px;margin-bottom:22px}
.kpi{border:1px solid #E2E8F0;background:var(--tm-soft);border-radius:8px;padding:10px 12px;break-inside:avoid}
.kpi .lbl{font-size:10px;text-transform:uppercase;letter-spacing:.04em;color:var(--tm-muted);font-weight:600}
.kpi .val{font-size:18px;font-weight:700;color:var(--tm-ink);margin-top:2px}
.kpi .hint{font-size:10px;color:var(--tm-muted);margin-top:2px}
section{margin-top:22px}
h2{margin:0 0 8px;font-size:14px;color:var(--tm-teal);border-bottom:1px solid #E2E8F0;padding-bottom:4px;display:flex;justify-content:space-between;align-items:center}
h2 span{font-size:11px;color:var(--tm-muted);font-weight:500}
.tbl-wrap{overflow-x:auto}
table{width:100%;border-collapse:collapse;font-size:11px;margin-top:4px}
thead{display:table-header-group}
th{background:var(--tm-ink);color:#fff;text-align:left;padding:6px 8px;font-weight:600;white-space:nowrap}
td{padding:5px 8px;border-bottom:1px solid #E2E8F0;vertical-align:top;overflow-wrap:break-word;word-break:normal}
tbody tr:nth-child(even){background:#F8FAFC}
tr{break-inside:avoid}
.num{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.nowrap{white-space:nowrap}
.note-box{margin:0 0 8px;padding:7px 10px;border:1px solid #CCFBF1;border-left:3px solid var(--tm-teal);border-radius:6px;background:var(--tm-teal-soft);color:#134E4A;font-size:10.5px;line-height:1.4}
.glossary-list{margin:0;padding:0;display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:8px 16px}
.glossary-item{border:1px solid #E2E8F0;border-radius:6px;padding:7px 10px;background:var(--tm-soft);break-inside:avoid}
.glossary-item dt{font-weight:700;font-size:10.5px;color:var(--tm-ink);margin:0 0 2px}
.glossary-item dd{margin:0;font-size:10px;color:var(--tm-muted);line-height:1.35}
.pill{display:inline-block;padding:1px 6px;border-radius:999px;font-size:10px;font-weight:600;border:1px solid #CBD5E1;background:#F8FAFC}
.sev-high{background:#FEF2F2;color:#991B1B;border-color:#FECACA}
.sev-medium{background:#FFFBEB;color:#92400E;border-color:#FDE68A}
.sev-low{background:#F0F9FF;color:#075985;border-color:#BAE6FD}
.empty{color:var(--tm-muted);font-style:italic;padding:8px 0}
footer{margin-top:26px;padding-top:10px;border-top:1px solid #E2E8F0;display:flex;justify-content:space-between;font-size:10px;color:var(--tm-muted)}
@media print{
  body{background:#fff;padding:0;font-size:10px}
  .sheet{box-shadow:none;border:none;border-radius:0;padding:0;max-width:none}
  th{background:#0F172A!important;color:#fff!important;-webkit-print-color-adjust:exact;print-color-adjust:exact}
  .kpi,.badge,.pill{-webkit-print-color-adjust:exact;print-color-adjust:exact}
  section{break-inside:auto}
}
</style></head><body><div class="sheet">`)

	// Header
	b.WriteString(`<header class="hdr"><div class="hdr-left">`)
	if req.Branding.IncludeLogo {
		fmt.Fprintf(&b, `<img class="brand-logo" src="%s" alt="TejonMap">`, LogoDataURI())
	}
	b.WriteString(`<div>`)
	fmt.Fprintf(&b, `<h1>%s</h1>`, esc(title))
	if req.Branding.Subtitle != "" {
		fmt.Fprintf(&b, `<p class="sub">%s</p>`, esc(req.Branding.Subtitle))
	}
	fmt.Fprintf(&b, `<div class="badge">%s</div></div></div>`, esc(privacyBadge))
	b.WriteString(`<div class="meta">`)
	if summary.WorkspaceName != "" {
		fmt.Fprintf(&b, `<div><strong>%s:</strong> %s</div>`, esc(tern(en, "Workspace", "Espacio")), esc(summary.WorkspaceName))
	}
	fmt.Fprintf(&b, `<div><strong>%s:</strong> %s</div>`, esc(tern(en, "Scope", "Alcance")), esc(scopeLabel))
	fmt.Fprintf(&b, `<div><strong>%s:</strong> %s</div>`, esc(tern(en, "Generated", "Generado")), esc(summary.GeneratedAt))
	if ds.AppVersion != "" {
		fmt.Fprintf(&b, `<div><strong>TejonMap:</strong> %s</div>`, esc(ds.AppVersion))
	}
	b.WriteString(`</div></header>`)

	// Executive KPIs
	if summary.IncompleteData && len(summary.Warnings) > 0 {
		fmt.Fprintf(&b, `<div class="note-box" style="border-color:#f59e0b;background:#fffbeb;color:#78350f"><strong>%s:</strong> %s</div>`,
			esc(tern(en, "Incomplete report data", "Datos incompletos en el reporte")),
			esc(strings.Join(summary.Warnings, " · ")))
	}
	if req.Sections.ExecutiveKPIs && len(req.Sections.KPIItems) > 0 {
		b.WriteString(`<div class="kpis">`)
		for _, kpi := range req.Sections.KPIItems {
			switch kpi {
			case "servers":
				writeKPI(&b, tern(en, "Servers", "Servidores"), fmt.Sprintf("%d", summary.ServersCount), "", "")
			case "databases":
				writeKPI(&b, tern(en, "Databases", "Bases de datos"), fmt.Sprintf("%d", summary.DatabasesCount), fmt.Sprintf("%d %s", summary.TablesCount, tern(en, "tables", "tablas")), "")
			case "total_size":
				sizeVal := formatSizeMB(summary.TotalSizeMB)
				sizeHint := formatBreakdown(summary.DataMB, summary.IndexMB, summary.LogMB, summary.FreeMB, en)
				if summary.UnmeasuredSizeDBCount > 0 {
					if summary.TotalSizeMB <= 0 && summary.UnmeasuredSizeDBCount >= summary.DatabasesCount {
						sizeVal = tern(en, "Not measured", "Sin medir")
					}
					umHint := tern(en,
						fmt.Sprintf("%d DB unmeasured", summary.UnmeasuredSizeDBCount),
						fmt.Sprintf("%d BD sin medir", summary.UnmeasuredSizeDBCount),
					)
					if sizeHint != "" {
						sizeHint += " · " + umHint
					} else {
						sizeHint = umHint
					}
				}
				writeKPI(&b, tern(en, "Total size", "Peso total"), sizeVal, sizeHint, "")
			case "identified":
				covPct := 0
				if summary.DatabasesCount > 0 {
					// G15: half-up rounding to match Math.round in ReportPreviewPanel.
					covPct = (summary.IdentifiedDBCount*100 + summary.DatabasesCount/2) / summary.DatabasesCount
				}
				writeKPI(&b, tern(en, "Identified", "Identificadas"), fmt.Sprintf("%d%%", covPct), fmt.Sprintf("%d / %d (%s)", summary.IdentifiedDBCount, summary.DatabasesCount, formatSizeMB(summary.IdentifiedSizeMB)), "")
			case "cleanup":
				writeKPI(&b, tern(en, "Cleanup candidates", "Candidatas limpieza"), fmt.Sprintf("%d", summary.CleanupCandidateCount), formatSizeMB(summary.CleanupCandidateMB), "")
			case "reclaimable":
				riskHint := fmt.Sprintf("%d %s", summary.BlockerCount, tern(en, "risk items", "riesgos"))
				if summary.IdleDBCount > 0 || summary.AccessRiskCount > 0 || summary.FailingJobCount > 0 {
					riskHint = fmt.Sprintf("%d %s · %d %s · %d %s",
						summary.IdleDBCount, tern(en, "idle", "sin uso"),
						summary.AccessRiskCount, tern(en, "access risks", "riesgos acc."),
						summary.FailingJobCount, tern(en, "failing jobs", "jobs fallidos"))
				}
				formulaHint := tern(en, "Internal free + Log > (Data + Idx)", "Libre interno + Log > (Datos + Índ.)") + " · " + riskHint
				reclaimTitle := tern(en,
					"Sums reserved internal free space plus log excess only when log exceeds data plus indexes (Log − (Data + Indexes)). PostgreSQL and MySQL/MariaDB do not report per-database log files; check Total size breakdown for total log.",
					"Suma el espacio libre interno reservado más el exceso de log únicamente cuando el log supera a datos más índices (Log − (Datos + Índices)). PostgreSQL y MySQL/MariaDB no reportan log por base; revisa el desglose bajo Peso total para ver el log total.",
				)
				writeKPI(&b, tern(en, "Reclaimable free/log", "Libre / log excesivo"), formatSizeMB(summary.ReclaimableFreeAndLogMB), formulaHint, reclaimTitle)
			}
		}
		b.WriteString(`</div>`)
	}

	// Database Inventory
	if req.Sections.DatabaseInventory {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Database Inventory", "Inventario de Bases de Datos")), len(data.Databases))
		if len(data.Databases) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No databases match the selected scope.", "Ninguna base de datos coincide con el alcance seleccionado.")))
		} else {
			b.WriteString(`<div class="tbl-wrap"><table><thead><tr>`)
			for _, col := range req.Sections.InventoryColumns {
				cls := ""
				if col == "server_port" || col == "size_total" || col == "objects_count" || col == "routines_count" || col == "days_inactive" || col == "sessions" {
					cls = ` class="num"`
				}
				titleAttr := ""
				if hint := inventoryColHint(col, en); hint != "" {
					titleAttr = fmt.Sprintf(` title="%s"`, esc(hint))
				}
				fmt.Fprintf(&b, `<th%s%s>%s</th>`, cls, titleAttr, esc(inventoryColLabel(col, en)))
			}
			b.WriteString(`</tr></thead><tbody>`)
			for _, row := range data.Databases {
				b.WriteString(`<tr>`)
				for _, col := range req.Sections.InventoryColumns {
					val := inventoryColValue(row, col, en)
					switch col {
					case "server_port", "size_total", "objects_count", "routines_count", "days_inactive", "sessions":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(val))
					case "server_host", "server_instance", "engine", "activity", "last_use", "last_scanned":
						fmt.Fprintf(&b, `<td class="nowrap">%s</td>`, esc(val))
					case "operational_status":
						fmt.Fprintf(&b, `<td><span class="pill">%s</span></td>`, esc(val))
					default:
						fmt.Fprintf(&b, `<td>%s</td>`, esc(val))
					}
				}
				b.WriteString(`</tr>`)
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Top Tables
	if req.Sections.TopTables {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Heaviest Tables & Materialized Views", "Tablas y Vistas Materializadas más Pesadas")), len(data.TopTables))
		if hasItem(req.Sections.TopTablesColumns, "unused") || hasItem(req.Sections.TopTablesColumns, "lob") {
			var notes []string
			if hasItem(req.Sections.TopTablesColumns, "unused") {
				notes = append(notes, tern(en,
					"Unused (internal) = Total − Data − Indexes − LOB/TOAST (allocated inside the table, not OS disk free space).",
					"Sin usar (interno) = Total − Datos − Índices − LOB/TOAST (espacio reservado dentro de la tabla, no disco libre del servidor).",
				))
			}
			if hasItem(req.Sections.TopTablesColumns, "lob") {
				notes = append(notes, tern(en,
					"LOB/TOAST = out-of-row large objects (BLOB, TEXT, XML, jsonb).",
					"LOB/TOAST = objetos grandes fuera de fila (BLOB, TEXT, XML, jsonb).",
				))
			}
			fmt.Fprintf(&b, `<div class="note-box">%s</div>`, esc(strings.Join(notes, " · ")))
		}
		if len(data.TopTables) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No tables match the current filter.", "No hay tablas para el filtro actual.")))
		} else {
			b.WriteString(`<div class="tbl-wrap"><table><thead><tr>`)
			for _, col := range req.Sections.TopTablesColumns {
				cls := ""
				if topTableColIsNum(col) {
					cls = ` class="num"`
				}
				titleAttr := ""
				if hint := topTableColHint(col, en); hint != "" {
					titleAttr = fmt.Sprintf(` title="%s"`, esc(hint))
				}
				fmt.Fprintf(&b, `<th%s%s>%s</th>`, cls, titleAttr, esc(topTableColLabel(col, en)))
			}
			b.WriteString(`</tr></thead><tbody>`)
			for _, r := range data.TopTables {
				b.WriteString(`<tr>`)
				for _, col := range req.Sections.TopTablesColumns {
					switch col {
					case "server":
						fmt.Fprintf(&b, `<td>%s</td>`, esc(r.ServerName))
					case "database":
						fmt.Fprintf(&b, `<td>%s</td>`, esc(r.DatabaseName))
					case "object":
						fmt.Fprintf(&b, `<td>%s</td>`, esc(qualifiedName(r.SchemaName, r.ObjectName)))
					case "rows":
						fmt.Fprintf(&b, `<td class="num">%d</td>`, r.RowEstimate)
					case "total":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(formatSizeMB(r.TotalMB)))
					case "data":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(formatSizeMB(r.DataMB)))
					case "indexes":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(formatSizeMB(r.IndexMB)))
					case "lob":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(formatSizeMB(r.LobMB)))
					case "unused":
						fmt.Fprintf(&b, `<td class="num">%s</td>`, esc(formatSizeMB(r.FreeMB)))
					case "heavy_cols":
						heavy := "—"
						if r.HeavyColumns > 0 {
							heavy = fmt.Sprintf("%d (%s)", r.HeavyColumns, r.HeavyColNames)
							if r.MaxPGColEstMB > 0 {
								heavy += fmt.Sprintf(" · max ~%s", formatSizeMB(r.MaxPGColEstMB))
							}
						}
						fmt.Fprintf(&b, `<td>%s</td>`, esc(heavy))
					}
				}
				b.WriteString(`</tr>`)
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Migration Blockers
	if req.Sections.MigrationBlockers {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Migration Blockers & Technical Risks", "Bloqueadores de Migración y Riesgos Técnicos")), len(data.Blockers))
		if len(data.Blockers) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No migration blockers detected.", "No se detectaron bloqueadores técnicos.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th class="num">%s</th></tr></thead><tbody>`,
				esc(tern(en, "Severity", "Severidad")), esc(tern(en, "Server", "Servidor")), esc(tern(en, "Database", "BD")),
				esc(tern(en, "Item", "Elemento")), esc(tern(en, "Detail", "Detalle")), esc(tern(en, "Size", "Peso")))
			for _, r := range data.Blockers {
				sevCls := "sev-low"
				if r.Severity == "high" {
					sevCls = "sev-high"
				} else if r.Severity == "medium" {
					sevCls = "sev-medium"
				}
				szStr := "—"
				if r.SizeMB > 0 {
					szStr = formatSizeMB(r.SizeMB)
				}
				fmt.Fprintf(&b, `<tr><td><span class="pill %s">%s</span></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td class="num">%s</td></tr>`,
					sevCls, esc(strings.ToUpper(r.Severity)), esc(r.ServerName), esc(r.DatabaseName), esc(r.ItemName), esc(r.Detail), esc(szStr))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Cross Dependencies
	if req.Sections.CrossDependencies {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Cross Dependencies & Shared Databases", "Dependencias Cruzadas y Bases Compartidas")), len(data.Dependencies))
		if len(data.Dependencies) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No cross dependencies found.", "Sin dependencias cruzadas registradas.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>`,
				esc(tern(en, "Kind", "Tipo")), esc(tern(en, "Source", "Origen")), esc(tern(en, "Object / Link", "Objeto / Enlace")),
				esc(tern(en, "Target", "Destino")), esc(tern(en, "Detail", "Detalle")))
			for _, r := range data.Dependencies {
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s / %s</td><td>%s</td><td>%s / %s</td><td>%s</td></tr>`,
					esc(r.Kind), esc(r.SourceServer), esc(r.SourceDB), esc(r.SourceItem), esc(r.TargetServer), esc(r.TargetDB), esc(r.TargetDetail))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Access Accounts
	if req.Sections.AccessAccounts {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Accounts, Roles & Privileges", "Cuentas, Roles y Privilegios")), len(data.Accounts))
		if len(data.Accounts) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No principals found for the selected scope.", "Sin cuentas ni roles en el alcance.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th class="num">GRANT</th><th class="num">DENY</th><th>%s</th></tr></thead><tbody>`,
				esc(tern(en, "Server", "Servidor")), esc(tern(en, "Database", "BD")), esc(tern(en, "Account / Role", "Cuenta / Rol")),
				esc(tern(en, "Type", "Tipo")), esc(tern(en, "Status", "Estado")), esc(tern(en, "Custodian", "Responsable")))
			for _, r := range data.Accounts {
				flags := make([]string, 0, 2)
				if r.IsPrivileged {
					flags = append(flags, tern(en, "Privileged", "Privilegiada"))
				}
				if r.IsDisabled {
					flags = append(flags, tern(en, "Disabled", "Deshabilitada"))
				}
				if len(flags) == 0 {
					flags = append(flags, tern(en, "Standard", "Estándar"))
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td class="num">%d</td><td class="num">%d</td><td>%s</td></tr>`,
					esc(r.ServerName), esc(r.DatabaseName), esc(r.PrincipalName), esc(r.PrincipalType), esc(strings.Join(flags, ", ")), r.GrantCount, r.DenyCount, esc(r.Custodian))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Access Risks
	if req.Sections.AccessRisks {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Access & Governance Risks", "Riesgos de Acceso y Gobernanza")), len(data.AccessRisks))
		if len(data.AccessRisks) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No access risks detected for the selected scope.", "No se detectaron riesgos de acceso en el alcance.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th class="num">GRANT</th><th class="num">DENY</th><th>%s</th></tr></thead><tbody>`,
				esc(tern(en, "Severity", "Severidad")), esc(tern(en, "Server", "Servidor")), esc(tern(en, "Database", "BD")),
				esc(tern(en, "Account", "Cuenta")), esc(tern(en, "Type", "Tipo")), esc(tern(en, "Finding", "Hallazgo")),
				esc(tern(en, "Custodian", "Responsable")))
			for _, r := range data.AccessRisks {
				sevCls := "sev-low"
				if r.Severity == "high" {
					sevCls = "sev-high"
				} else if r.Severity == "medium" {
					sevCls = "sev-medium"
				}
				fmt.Fprintf(&b, `<tr><td><span class="pill %s">%s</span></td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td class="num">%d</td><td class="num">%d</td><td>%s</td></tr>`,
					sevCls, esc(strings.ToUpper(r.Severity)), esc(r.ServerName), esc(r.DatabaseName), esc(r.PrincipalName),
					esc(r.PrincipalType), esc(r.Detail), r.GrantCount, r.DenyCount, esc(r.Custodian))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Failing Scheduled Jobs
	if req.Sections.FailingJobs {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Failing Scheduled Jobs", "Jobs Programados con Fallos")), len(data.FailingJobs))
		if len(data.FailingJobs) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No failing scheduled jobs recorded.", "No se registraron jobs programados con fallos.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th class="num">%s</th><th class="num">%s</th><th>%s</th><th>%s</th><th>%s</th></tr></thead><tbody>`,
				esc(tern(en, "Server", "Servidor")), esc(tern(en, "Job", "Job")), esc(tern(en, "State", "Estado")),
				esc(tern(en, "Failures / Runs", "Fallos / Ejec.")), esc(tern(en, "Fail %", "% Fallo")),
				esc(tern(en, "Last run", "Últ. ejec.")), esc(tern(en, "Last failure", "Últ. fallo")), esc(tern(en, "Last error", "Último error")))
			for _, r := range data.FailingJobs {
				state := tern(en, "Enabled", "Habilitado")
				if !r.Enabled {
					state = tern(en, "Disabled", "Deshabilitado")
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td class="num">%d / %d</td><td class="num">%d%%</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
					esc(r.ServerName), esc(r.JobName), esc(state), r.FailCount, r.RunCount, r.FailRatePct,
					esc(r.LastRunAt), esc(r.LastFailedAt), esc(r.LastError))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Cleanup Candidates
	if req.Sections.CleanupCandidates {
		fmt.Fprintf(&b, `<section><h2>%s<span>%d</span></h2>`, esc(tern(en, "Cleanup Candidates & Reclaimable Space", "Candidatas a Limpieza y Espacio Recuperable")), len(data.Cleanup))
		fmt.Fprintf(&b, `<div class="note-box"><strong>%s:</strong> %s</div>`, esc(tern(en, "Active criteria", "Criterios aplicados")), esc(formatCleanupCriteriaNote(req.Sections.CleanupCriteria, en)))
		if len(data.Cleanup) == 0 {
			fmt.Fprintf(&b, `<p class="empty">%s</p>`, esc(tern(en, "No cleanup candidates detected.", "No se detectaron candidatas a limpieza.")))
		} else {
			fmt.Fprintf(&b, `<div class="tbl-wrap"><table><thead><tr><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th>%s</th><th class="num">%s</th><th class="num">%s</th><th class="num">%s</th><th class="num">%s</th><th class="num">%s</th></tr></thead><tbody>`,
				esc(tern(en, "Server", "Servidor")), esc(tern(en, "Database", "BD")), esc(tern(en, "Status", "Estado")),
				esc(tern(en, "Last use / Idle", "Último uso / Inact.")), esc(tern(en, "Reason", "Motivo")),
				esc(tern(en, "Inbound refs", "Refs. entrantes")), esc(tern(en, "Size", "Peso")),
				esc(tern(en, "Internal free", "Libre interno")), esc(tern(en, "Excess log", "Exceso log")), esc(tern(en, "Reclaimable", "Recuperable")))
			for _, r := range data.Cleanup {
				lastUse := formatLastUseCell(r.ActivityVerdict, r.LastActivityAt, r.ObservationSince, r.RestartedAfterLastUse, en)
				if r.DaysSinceActivity >= 0 && lastUse != "—" {
					lastUse += fmt.Sprintf(" (%d d)", r.DaysSinceActivity)
				}
				cleanupSize := formatSizeMB(r.SizeMB)
				if !r.SizeMeasured && r.SizeMB <= 0 {
					cleanupSize = tern(en, "Not measured", "Sin medir")
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td><span class="pill">%s</span></td><td class="nowrap">%s</td><td>%s</td><td class="num">%d</td><td class="num">%s</td><td class="num">%s</td><td class="num">%s</td><td class="num">%s</td></tr>`,
					esc(r.ServerName), esc(r.DatabaseName), esc(statusLabel(r.Status, en)), esc(lastUse), esc(r.Reason), r.InboundRefs,
					esc(cleanupSize), esc(formatSizeMB(r.FreeMB)), esc(formatSizeMB(r.ExcessLogMB)), esc(formatSizeMB(r.ReclaimableMB)))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		b.WriteString(`</section>`)
	}

	// Metrics & Criteria Glossary
	if !req.Branding.HideGlossary {
		if entries := buildReportGlossary(req, en); len(entries) > 0 {
			fmt.Fprintf(&b, `<section><h2>%s</h2><dl class="glossary-list">`, esc(tern(en, "Metrics & Criteria Guide", "Guía de métricas y criterios")))
			for _, g := range entries {
				fmt.Fprintf(&b, `<div class="glossary-item"><dt>%s</dt><dd>%s</dd></div>`, esc(g.Term), esc(g.Desc))
			}
			b.WriteString(`</dl></section>`)
		}
	}

	fmt.Fprintf(&b, `<footer><span>%s</span><span>%s</span></footer></div></body></html>`,
		esc(tern(en, "Generated offline by TejonMap (Read-Only DB Discovery)", "Generado offline por TejonMap (Descubrimiento de Solo Lectura)")),
		esc(summary.GeneratedAt),
	)
	return b.String()
}

func writeKPI(b *strings.Builder, label, val, hint, title string) {
	if title != "" {
		fmt.Fprintf(b, `<div class="kpi" title="%s">`, esc(title))
	} else {
		b.WriteString(`<div class="kpi">`)
	}
	fmt.Fprintf(b, `<div class="lbl">%s</div><div class="val">%s</div>`, esc(label), esc(val))
	if hint != "" {
		fmt.Fprintf(b, `<div class="hint">%s</div>`, esc(hint))
	}
	b.WriteString(`</div>`)
}
