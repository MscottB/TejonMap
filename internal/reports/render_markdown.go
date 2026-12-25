package reports

import (
	"fmt"
	"strings"
)

func mdCell(raw string) string {
	s := strings.ReplaceAll(strings.TrimSpace(raw), "|", "\\|")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func renderMarkdown(req ReportRequest, ds Dataset, summary ReportSummary, data ReportData, scopeLabel string) string {
	en := isEnglish(req.Branding.Locale)
	title := req.Branding.Title
	if title == "" {
		title = defaultReportTitle(req.Template, en)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", mdCell(title))
	if req.Branding.Subtitle != "" {
		fmt.Fprintf(&b, "> %s\n\n", mdCell(req.Branding.Subtitle))
	}
	if summary.WorkspaceName != "" {
		fmt.Fprintf(&b, "- **%s:** %s\n", tern(en, "Workspace", "Espacio"), mdCell(summary.WorkspaceName))
	}
	fmt.Fprintf(&b, "- **%s:** %s\n", tern(en, "Scope", "Alcance"), mdCell(scopeLabel))
	fmt.Fprintf(&b, "- **%s:** %s\n", tern(en, "Generated", "Generado"), summary.GeneratedAt)
	if ds.AppVersion != "" {
		fmt.Fprintf(&b, "- **TejonMap:** %s\n", ds.AppVersion)
	}
	fmt.Fprintf(&b, "- **%s:** 0 %s | %s: %t\n\n",
		tern(en, "Privacy", "Privacidad"),
		tern(en, "user rows (known secret patterns redacted)", "filas de usuario (secretos conocidos redactados)"),
		tern(en, "hosts anonymized", "hosts anonimizados"),
		summary.Redacted,
	)

	if summary.IncompleteData && len(summary.Warnings) > 0 {
		fmt.Fprintf(&b, "> **%s:** %s\n\n",
			tern(en, "Incomplete report data", "Datos incompletos en el reporte"),
			mdCell(strings.Join(summary.Warnings, " · ")))
	}
	if req.Sections.ExecutiveKPIs && len(req.Sections.KPIItems) > 0 {
		fmt.Fprintf(&b, "## %s\n\n", tern(en, "Executive Summary", "Resumen Ejecutivo"))
		fmt.Fprintf(&b, "| %s | %s |\n| --- | ---: |\n", tern(en, "Metric", "Métrica"), tern(en, "Value", "Valor"))
		for _, kpi := range req.Sections.KPIItems {
			switch kpi {
			case "servers":
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Servers", "Servidores"), summary.ServersCount)
			case "databases":
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Databases", "Bases de datos"), summary.DatabasesCount)
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Tables", "Tablas"), summary.TablesCount)
			case "total_size":
				if summary.TotalSizeMB <= 0 && summary.UnmeasuredSizeDBCount > 0 && summary.UnmeasuredSizeDBCount >= summary.DatabasesCount {
					fmt.Fprintf(&b, "| %s | %s |\n", tern(en, "Total size", "Peso total"), tern(en, "Not measured", "Sin medir"))
				} else {
					fmt.Fprintf(&b, "| %s | %s (%.4f MB) |\n", tern(en, "Total size", "Peso total"), formatSizeMB(summary.TotalSizeMB), summary.TotalSizeMB)
				}
				if summary.UnmeasuredSizeDBCount > 0 {
					fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Databases without measured size", "Bases sin tamaño medido"), summary.UnmeasuredSizeDBCount)
				}
				if breakdown := formatBreakdown(summary.DataMB, summary.IndexMB, summary.LogMB, summary.FreeMB, en); breakdown != "" {
					fmt.Fprintf(&b, "| %s | %s |\n", tern(en, "Storage breakdown", "Desglose (Datos / Índices / Log / Libre)"), mdCell(breakdown))
				}
			case "identified":
				fmt.Fprintf(&b, "| %s | %d / %d (%s) |\n", tern(en, "Identified databases", "Bases identificadas"), summary.IdentifiedDBCount, summary.DatabasesCount, formatSizeMB(summary.IdentifiedSizeMB))
			case "cleanup":
				fmt.Fprintf(&b, "| %s | %d (%s) |\n", tern(en, "Cleanup candidates", "Candidatas a limpieza"), summary.CleanupCandidateCount, formatSizeMB(summary.CleanupCandidateMB))
			case "reclaimable":
				fmt.Fprintf(&b, "| %s | %s |\n", tern(en, "Reclaimable free/log", "Libre / log excesivo"), formatSizeMB(summary.ReclaimableFreeAndLogMB))
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Idle databases", "Bases sin uso"), summary.IdleDBCount)
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Access risk findings", "Riesgos de acceso"), summary.AccessRiskCount)
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Failing scheduled jobs", "Jobs con fallos"), summary.FailingJobCount)
				fmt.Fprintf(&b, "| %s | %d |\n", tern(en, "Risk / blocker items", "Riesgos / bloqueadores"), summary.BlockerCount)
			}
		}
		b.WriteByte('\n')
	}

	if req.Sections.DatabaseInventory {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Database Inventory", "Inventario de Bases de Datos"), len(data.Databases))
		if len(data.Databases) == 0 {
			fmt.Fprintf(&b, "_%s_\n\n", tern(en, "No databases match the selected scope.", "Ninguna base coincide con el alcance."))
		} else {
			headers := make([]string, 0, len(req.Sections.InventoryColumns))
			seps := make([]string, 0, len(req.Sections.InventoryColumns))
			for _, col := range req.Sections.InventoryColumns {
				headers = append(headers, mdCell(inventoryColLabel(col, en)))
				if col == "server_port" || col == "size_total" || col == "objects_count" || col == "routines_count" || col == "days_inactive" || col == "sessions" {
					seps = append(seps, "---:")
				} else {
					seps = append(seps, "---")
				}
			}
			fmt.Fprintf(&b, "| %s |\n| %s |\n", strings.Join(headers, " | "), strings.Join(seps, " | "))
			for _, row := range data.Databases {
				vals := make([]string, 0, len(req.Sections.InventoryColumns))
				for _, col := range req.Sections.InventoryColumns {
					vals = append(vals, mdCell(inventoryColValue(row, col, en)))
				}
				fmt.Fprintf(&b, "| %s |\n", strings.Join(vals, " | "))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.TopTables {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Heaviest Tables", "Tablas más Pesadas"), len(data.TopTables))
		if hasItem(req.Sections.TopTablesColumns, "unused") {
			fmt.Fprintf(&b, "> **%s:** %s\n\n",
				tern(en, "Note", "Nota"),
				tern(en,
					"Unused (internal) = Total − Data − Indexes − LOB/TOAST (allocated inside the table, not OS disk free space).",
					"Sin usar (interno) = Total − Datos − Índices − LOB/TOAST (espacio reservado dentro de la tabla, no disco libre del servidor).",
				),
			)
		}
		if len(data.TopTables) > 0 {
			headers := make([]string, 0, len(req.Sections.TopTablesColumns))
			seps := make([]string, 0, len(req.Sections.TopTablesColumns))
			for _, col := range req.Sections.TopTablesColumns {
				headers = append(headers, mdCell(topTableColLabel(col, en)))
				if topTableColIsNum(col) {
					seps = append(seps, "---:")
				} else {
					seps = append(seps, "---")
				}
			}
			fmt.Fprintf(&b, "| %s |\n| %s |\n", strings.Join(headers, " | "), strings.Join(seps, " | "))
			for _, r := range data.TopTables {
				vals := make([]string, 0, len(req.Sections.TopTablesColumns))
				for _, col := range req.Sections.TopTablesColumns {
					switch col {
					case "server":
						vals = append(vals, mdCell(r.ServerName))
					case "database":
						vals = append(vals, mdCell(r.DatabaseName))
					case "object":
						vals = append(vals, mdCell(qualifiedName(r.SchemaName, r.ObjectName)))
					case "rows":
						vals = append(vals, fmt.Sprintf("%d", r.RowEstimate))
					case "total":
						vals = append(vals, formatSizeMB(r.TotalMB))
					case "data":
						vals = append(vals, formatSizeMB(r.DataMB))
					case "indexes":
						vals = append(vals, formatSizeMB(r.IndexMB))
					case "lob":
						vals = append(vals, formatSizeMB(r.LobMB))
					case "unused":
						vals = append(vals, formatSizeMB(r.FreeMB))
					case "heavy_cols":
						heavy := "—"
						if r.HeavyColumns > 0 {
							heavy = fmt.Sprintf("%d (%s)", r.HeavyColumns, r.HeavyColNames)
						}
						vals = append(vals, mdCell(heavy))
					}
				}
				fmt.Fprintf(&b, "| %s |\n", strings.Join(vals, " | "))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.MigrationBlockers {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Migration Blockers", "Bloqueadores de Migración"), len(data.Blockers))
		if len(data.Blockers) > 0 {
			b.WriteString("| Severity | Server | Database | Item | Detail | Size |\n")
			b.WriteString("| --- | --- | --- | --- | --- | ---: |\n")
			for _, r := range data.Blockers {
				sz := "—"
				if r.SizeMB > 0 {
					sz = formatSizeMB(r.SizeMB)
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
					strings.ToUpper(r.Severity), mdCell(r.ServerName), mdCell(r.DatabaseName), mdCell(r.ItemName), mdCell(r.Detail), sz)
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.CrossDependencies {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Cross Dependencies", "Dependencias Cruzadas"), len(data.Dependencies))
		if len(data.Dependencies) > 0 {
			b.WriteString("| Kind | Source | Item | Target | Detail |\n")
			b.WriteString("| --- | --- | --- | --- | --- |\n")
			for _, r := range data.Dependencies {
				fmt.Fprintf(&b, "| %s | %s / %s | %s | %s / %s | %s |\n",
					mdCell(r.Kind), mdCell(r.SourceServer), mdCell(r.SourceDB), mdCell(r.SourceItem), mdCell(r.TargetServer), mdCell(r.TargetDB), mdCell(r.TargetDetail))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.AccessAccounts {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Accounts & Privileges", "Cuentas y Privilegios"), len(data.Accounts))
		if len(data.Accounts) > 0 {
			b.WriteString("| Server | Database | Account | Type | Privileged | Disabled | GRANT | DENY | Custodian |\n")
			b.WriteString("| --- | --- | --- | --- | --- | --- | ---: | ---: | --- |\n")
			for _, r := range data.Accounts {
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %t | %t | %d | %d | %s |\n",
					mdCell(r.ServerName), mdCell(r.DatabaseName), mdCell(r.PrincipalName), mdCell(r.PrincipalType), r.IsPrivileged, r.IsDisabled, r.GrantCount, r.DenyCount, mdCell(r.Custodian))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.AccessRisks {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Access Risks", "Riesgos de Acceso"), len(data.AccessRisks))
		if len(data.AccessRisks) > 0 {
			b.WriteString("| Severity | Server | Database | Account | Type | Detail | GRANT | DENY | Custodian |\n")
			b.WriteString("| --- | --- | --- | --- | --- | --- | ---: | ---: | --- |\n")
			for _, r := range data.AccessRisks {
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %d | %d | %s |\n",
					strings.ToUpper(r.Severity), mdCell(r.ServerName), mdCell(r.DatabaseName), mdCell(r.PrincipalName),
					mdCell(r.PrincipalType), mdCell(r.Detail), r.GrantCount, r.DenyCount, mdCell(r.Custodian))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.FailingJobs {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Failing Scheduled Jobs", "Jobs Programados con Fallos"), len(data.FailingJobs))
		if len(data.FailingJobs) > 0 {
			b.WriteString("| Server | Job | Enabled | Failures | Runs | Fail % | Last Run | Last Failure | Last Error |\n")
			b.WriteString("| --- | --- | --- | ---: | ---: | ---: | --- | --- | --- |\n")
			for _, r := range data.FailingJobs {
				fmt.Fprintf(&b, "| %s | %s | %t | %d | %d | %d%% | %s | %s | %s |\n",
					mdCell(r.ServerName), mdCell(r.JobName), r.Enabled, r.FailCount, r.RunCount, r.FailRatePct,
					mdCell(r.LastRunAt), mdCell(r.LastFailedAt), mdCell(r.LastError))
			}
			b.WriteByte('\n')
		}
	}

	if req.Sections.CleanupCandidates {
		fmt.Fprintf(&b, "## %s (%d)\n\n", tern(en, "Cleanup Candidates", "Candidatas a Limpieza"), len(data.Cleanup))
		fmt.Fprintf(&b, "> **%s:** %s\n\n", tern(en, "Active criteria", "Criterios aplicados"), mdCell(formatCleanupCriteriaNote(req.Sections.CleanupCriteria, en)))
		if len(data.Cleanup) > 0 {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
				tern(en, "Server", "Servidor"), tern(en, "Database", "BD"), tern(en, "Status", "Estado"),
				tern(en, "Last use / Idle", "Último uso / Inact."), tern(en, "Reason", "Motivo"),
				tern(en, "Inbound", "Refs."), tern(en, "Size", "Peso"),
				tern(en, "Internal free", "Libre interno"), tern(en, "Excess Log", "Exceso log"), tern(en, "Reclaimable", "Recuperable"))
			b.WriteString("| --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: | ---: |\n")
			for _, r := range data.Cleanup {
				lastUse := formatLastUseCell(r.ActivityVerdict, r.LastActivityAt, r.ObservationSince, r.RestartedAfterLastUse, en)
				if r.DaysSinceActivity >= 0 && lastUse != "—" {
					lastUse += fmt.Sprintf(" (%d d)", r.DaysSinceActivity)
				}
				cleanupSize := formatSizeMB(r.SizeMB)
				if !r.SizeMeasured && r.SizeMB <= 0 {
					cleanupSize = tern(en, "Not measured", "Sin medir")
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %s | %s | %s | %s |\n",
					mdCell(r.ServerName), mdCell(r.DatabaseName), mdCell(statusLabel(r.Status, en)), mdCell(lastUse), mdCell(r.Reason), r.InboundRefs,
					cleanupSize, formatSizeMB(r.FreeMB), formatSizeMB(r.ExcessLogMB), formatSizeMB(r.ReclaimableMB))
			}
			b.WriteByte('\n')
		}
	}

	if !req.Branding.HideGlossary {
		if entries := buildReportGlossary(req, en); len(entries) > 0 {
			fmt.Fprintf(&b, "## %s\n\n", tern(en, "Metrics & Criteria Guide", "Guía de métricas y criterios"))
			for _, g := range entries {
				fmt.Fprintf(&b, "- **%s:** %s\n", mdCell(g.Term), mdCell(g.Desc))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
