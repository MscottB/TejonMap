package reports

import (
	"fmt"
	"strings"
)

type glossaryEntry struct {
	Term string
	Desc string
}

func hasItem(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func normalizeList(raw, defaults []string, valid map[string]bool) []string {
	if len(raw) == 0 {
		out := make([]string, len(defaults))
		copy(out, defaults)
		return out
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		k := strings.ToLower(strings.TrimSpace(item))
		if valid[k] && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		fallback := make([]string, len(defaults))
		copy(fallback, defaults)
		return fallback
	}
	return out
}

func topTableColLabel(col string, en bool) string {
	switch col {
	case "server":
		return tern(en, "Server", "Servidor")
	case "database":
		return tern(en, "Database", "BD")
	case "object":
		return tern(en, "Object", "Objeto")
	case "rows":
		return tern(en, "Rows (est.)", "Filas (est.)")
	case "total":
		return "Total"
	case "data":
		return tern(en, "Data", "Datos")
	case "indexes":
		return tern(en, "Indexes", "Índices")
	case "lob":
		return "LOB/TOAST"
	case "unused":
		return tern(en, "Unused (internal)", "Sin usar (interno)")
	case "heavy_cols":
		return tern(en, "Heavy columns", "Columnas pesadas")
	default:
		return col
	}
}

func topTableColHint(col string, en bool) string {
	switch col {
	case "rows":
		return tern(en, "Approximate row count from engine statistics (no full table scan).", "Conteo aproximado de filas según estadísticas del motor.")
	case "total":
		return tern(en, "Total space allocated to the table or view inside the database.", "Espacio total reservado por la tabla o vista dentro de la base.")
	case "data":
		return tern(en, "Pages currently holding table row data.", "Páginas ocupadas actualmente por los datos de las filas.")
	case "indexes":
		return tern(en, "Pages used by clustered and secondary indexes.", "Páginas ocupadas por índices.")
	case "lob":
		return tern(en, "Out-of-row large objects (BLOB, TEXT, XML, jsonb, varbinary(max), TOAST).", "Objetos grandes fuera de fila (BLOB, TEXT, XML, jsonb, varbinary(max), TOAST).")
	case "unused":
		return tern(en, "Reserved pages inside the table not yet holding data or indexes (Total − Data − Indexes − LOB/TOAST). Not OS disk free space.", "Espacio reservado dentro de la tabla aún sin usar por datos ni índices (Total − Datos − Índices − LOB/TOAST). No es el espacio libre del disco del servidor.")
	case "heavy_cols":
		return tern(en, "Columns with potentially large types or high estimated average width in PostgreSQL.", "Columnas con tipos potencialmente extensos o ancho promedio alto en PostgreSQL.")
	default:
		return ""
	}
}

func topTableColIsNum(col string) bool {
	switch col {
	case "rows", "total", "data", "indexes", "lob", "unused":
		return true
	default:
		return false
	}
}

func formatCleanupCriteriaNote(crit *CleanupCriteria, en bool) string {
	c := DefaultCleanupCriteria()
	if crit != nil {
		c = *crit
	}
	var rules []string
	if c.IncludeLowStatus {
		rules = append(rules, tern(en, "status Unused / Deprecated / Decommissioned", "estado Sin uso / Obsoleta / Dada de baja"))
	}
	if c.IncludeIdle {
		rules = append(rules, tern(en, fmt.Sprintf("idle ≥ %d days", c.IdleDays), fmt.Sprintf("inactiva ≥ %d días", c.IdleDays)))
	}
	if c.IncludeUnmapped {
		rules = append(rules, tern(en, "no mapped application", "sin aplicación asignada"))
	}
	if c.IncludeNotVisible {
		rules = append(rules, tern(en, "not visible in last scan", "no visible en último escaneo"))
	}
	if c.IncludeHighSpace {
		rules = append(rules, tern(en,
			fmt.Sprintf("internal free or excess log ≥ %s", formatSizeMB(c.MinReclaimMB)),
			fmt.Sprintf("libre interno o exceso de log ≥ %s", formatSizeMB(c.MinReclaimMB)),
		))
	}
	prefix := tern(en, "Flagged when at least one rule matches: ", "Se marca si cumple al menos una regla: ")
	if len(rules) == 0 {
		return tern(en,
			"No cleanup rules active (0 candidates by criteria). Reclaimable = 100% for low status when enabled; otherwise Internal free + max(0, Log − (Data + Indexes)).",
			"Ninguna regla de limpieza activa (0 candidatas por criterio). Recuperable = 100 % si aplica estado bajo; en otro caso, Libre interno + máx(0, Log − (Datos + Índices)).",
		)
	}
	suffix := tern(en,
		". Reclaimable = 100% for low status (when active); otherwise Internal free + max(0, Log − (Data + Indexes)).",
		". Recuperable = 100 % si tiene estado bajo (si la regla está activa); si no, Libre interno + máx(0, Log − (Datos + Índices)).",
	)
	return prefix + strings.Join(rules, "; ") + suffix
}

func buildReportGlossary(req ReportRequest, en bool) []glossaryEntry {
	var out []glossaryEntry
	if req.Sections.ExecutiveKPIs {
		if hasItem(req.Sections.KPIItems, "reclaimable") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Reclaimable free/log", "Libre / log excesivo"),
				Desc: tern(en,
					"Sums reserved internal free space plus log excess only when log exceeds data plus indexes (Log − (Data + Indexes)). PostgreSQL and MySQL/MariaDB do not report per-database log files.",
					"Suma el espacio libre interno reservado más el exceso de log únicamente cuando el log supera a datos más índices (Log − (Datos + Índices)). PostgreSQL y MySQL/MariaDB no reportan log por base.",
				),
			})
		}
		if hasItem(req.Sections.KPIItems, "cleanup") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Cleanup candidates", "Candidatas a limpieza"),
				Desc: tern(en,
					"Databases matching at least one active cleanup rule in the report configuration.",
					"Bases que cumplen al menos una regla activa en los criterios de limpieza configurados.",
				),
			})
		}
	}
	if req.Sections.DatabaseInventory {
		if hasItem(req.Sections.InventoryColumns, "routines_count") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Routines", "Rutinas"),
				Desc: tern(en,
					"Stored procedures, functions, and triggers cataloged in each database.",
					"Procedimientos almacenados (SPs), funciones y triggers catalogados en cada base.",
				),
			})
		}
		if hasItem(req.Sections.InventoryColumns, "sessions") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Sessions", "Sesiones"),
				Desc: tern(en,
					"Active connections observed at the time of the last scan.",
					"Conexiones activas hacia la base capturadas durante el último escaneo.",
				),
			})
		}
		if hasItem(req.Sections.InventoryColumns, "activity") || hasItem(req.Sections.InventoryColumns, "last_use") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Reads / Writes & Last use", "Lecturas / Escrituras y último uso"),
				Desc: tern(en,
					"Cumulative engine counters since the last restart. The ↺ symbol marks a server restart after the last observed activity.",
					"Contadores acumulados desde el último reinicio del motor. El símbolo ↺ indica que el motor se reinició después del último uso observado.",
				),
			})
		}
	}
	if req.Sections.TopTables {
		if hasItem(req.Sections.TopTablesColumns, "unused") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Unused (internal)", "Sin usar (interno)"),
				Desc: tern(en,
					"Space already allocated to the table inside the database file that is not currently used by rows, indexes, or LOBs (Total − Data − Indexes − LOB/TOAST). Not OS disk free space.",
					"Espacio ya reservado para la tabla dentro del archivo de base de datos que aún no ocupan las filas, índices ni LOBs (Total − Datos − Índices − LOB/TOAST). No es el espacio libre del disco del servidor.",
				),
			})
		}
		if hasItem(req.Sections.TopTablesColumns, "lob") {
			out = append(out, glossaryEntry{
				Term: "LOB / TOAST",
				Desc: tern(en,
					"Out-of-row large objects (varbinary(max), TEXT, BLOB, XML, jsonb, or PostgreSQL TOAST pages).",
					"Objetos grandes fuera de fila (varbinary(max), TEXT, BLOB, XML, jsonb o páginas TOAST en PostgreSQL).",
				),
			})
		}
		if hasItem(req.Sections.TopTablesColumns, "heavy_cols") {
			out = append(out, glossaryEntry{
				Term: tern(en, "Heavy columns", "Columnas pesadas"),
				Desc: tern(en,
					"Columns whose data types allow large payloads or whose PostgreSQL average width suggests checking portability impact.",
					"Columnas con tipos que permiten gran volumen de datos o con ancho promedio elevado en PostgreSQL.",
				),
			})
		}
	}
	if req.Sections.CleanupCandidates {
		out = append(out, glossaryEntry{
			Term: tern(en, "Reclaimable (cleanup)", "Recuperable (limpieza)"),
			Desc: tern(en,
				"100% of database size when low-status rule matches (Unused, Deprecated, or Decommissioned); otherwise Internal free + max(0, Log − (Data + Indexes)).",
				"100 % del tamaño de la base si aplica la regla de estado bajo (Sin uso, Obsoleta o Dada de baja); en los demás casos, Libre interno + máx(0, Log − (Datos + Índices)).",
			),
		})
	}
	if req.Sections.MigrationBlockers {
		out = append(out, glossaryEntry{
			Term: tern(en, "Migration blockers", "Bloqueadores de migración"),
			Desc: tern(en,
				"Objects or conditions that may require review or refactoring when porting (encrypted routines, triggers, LOBs, or high internal free space).",
				"Objetos o condiciones que requieren revisión durante un port o migración (rutinas cifradas, triggers, LOBs o espacio libre interno elevado).",
			),
		})
	}
	if req.Sections.CrossDependencies {
		out = append(out, glossaryEntry{
			Term: tern(en, "Cross dependencies", "Dependencias cruzadas"),
			Desc: tern(en,
				"Detected links between databases, external targets, manual mappings, or databases shared by two or more applications.",
				"Vínculos entre bases, destinos externos, enlaces manuales o bases compartidas por dos o más aplicaciones.",
			),
		})
	}
	if req.Sections.AccessAccounts || req.Sections.AccessRisks {
		out = append(out, glossaryEntry{
			Term: "GRANT / DENY",
			Desc: tern(en,
				"Explicit permission grants and denials recorded for each principal during the last security scan.",
				"Cantidad de permisos concedidos (GRANT) y denegados explícitamente (DENY) en la última lectura de seguridad.",
			),
		})
	}
	if req.Sections.FailingJobs {
		out = append(out, glossaryEntry{
			Term: tern(en, "Failing scheduled jobs", "Jobs programados con fallos"),
			Desc: tern(en,
				"Scheduled engine jobs (e.g., SQL Server Agent) with recorded failed executions.",
				"Tareas programadas del motor (por ejemplo SQL Server Agent) que registran ejecuciones con fallo.",
			),
		})
	}
	return out
}
