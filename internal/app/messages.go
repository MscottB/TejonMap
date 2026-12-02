package app

import (
	"fmt"
	"regexp"
	"strings"
)

const defaultLocale = "es"

var validLocaleRe = regexp.MustCompile(`^[a-z]{2}(?:-[a-z0-9]{2,4})?$`)

// NormalizeLocale normalizes a BCP-47 locale tag to lowercase base/short form,
// falling back to "es" when empty or invalid. Any valid short code (such as "en"
// or a future "pt-br") is preserved for extensible lookup with fallback to "es".
func NormalizeLocale(raw string) string {
	cleaned := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(raw, "_", "-")))
	if cleaned == "" || !validLocaleRe.MatchString(cleaned) {
		return defaultLocale
	}
	if _, exact := backendMessages[cleaned]; exact {
		return cleaned
	}
	if base, _, hasRegion := strings.Cut(cleaned, "-"); hasRegion {
		if _, baseKnown := backendMessages[base]; baseKnown {
			return base
		}
		return cleaned
	}
	return cleaned
}

var backendMessages = map[string]map[string]string{
	"es": {
		"scan.unexpected_error":        "error inesperado durante el escaneo: %v",
		"scan.partial_warning_issue":   "advertencia de escaneo parcial [%s]: %s",
		"scan.partial_warning_red":     "escaneo parcial: la auditoría previa está en estado rojo; algunos bloques del catálogo pueden quedar incompletos",
		"scan.phase_server_meta":       "Inspeccionando bases de datos, roles, enlaces y sesiones activas del servidor",
		"scan.cancelled":               "Escaneo cancelado",
		"scan.phase_database":          "Auditando y escaneando base de datos %s (%d/%d)",
		"scan.db_audit_error":          "Error al auditar la base de datos %s: %v",
		"scan.db_missing_connect":      "Base de datos %s omitida: falta privilegio CONNECT (MISSING_DB_CONNECT)",
		"scan.db_amber_blocked":        "Base de datos %s omitida: auditoría previa en ámbar sin autorización explícita",
		"scan.db_partial_red":          "Escaneo parcial de base de datos %s: la auditoría previa está en estado rojo",
		"scan.db_scan_error":           "Error al escanear la base de datos %s: %v",
		"scan.db_snapshot_error":       "Error al guardar snapshot de %s: %v",
		"scan.no_db_scanned":           "no se pudo escanear ninguna base de datos",
		"scan.completed":               "Escaneo completado",
		"scan.completed_partial":       "Escaneo completado con advertencias (parcial)",
		"scan.blocked_amber":           "Escaneo bloqueado por auditoría previa: la cuenta tiene privilegios elevados (ámbar). Revisa la auditoría para usar un rol de solo lectura o habilita la autorización explícita para continuar.",
		"scan.already_running":         "Ya hay un escaneo en ejecución para el servidor %s",
		"scan.unsupported_engine":      "No hay escáner registrado para el motor %q",
		"dialog.export_ai_title":       "Exportar contexto para IA",
		"dialog.select_bundle_title":   "Seleccionar paquete TejonMap",
		"dialog.export_bundle_title":   "Exportar paquete de equipo TejonMap",
	},
	"en": {
		"scan.unexpected_error":        "unexpected error during scan: %v",
		"scan.partial_warning_issue":   "partial scan warning [%s]: %s",
		"scan.partial_warning_red":     "partial scan: pre-flight audit status is red; some catalog sections may be incomplete",
		"scan.phase_server_meta":       "Inspecting server databases, roles, links, and active sessions",
		"scan.cancelled":               "Scan cancelled",
		"scan.phase_database":          "Auditing and scanning database %s (%d/%d)",
		"scan.db_audit_error":          "Error auditing database %s: %v",
		"scan.db_missing_connect":      "Database %s skipped: missing CONNECT privilege (MISSING_DB_CONNECT)",
		"scan.db_amber_blocked":        "Database %s skipped: amber pre-flight audit without explicit override",
		"scan.db_partial_red":          "Partial scan of database %s: pre-flight audit status is red",
		"scan.db_scan_error":           "Error scanning database %s: %v",
		"scan.db_snapshot_error":       "Error saving snapshot for %s: %v",
		"scan.no_db_scanned":           "no accessible databases could be scanned",
		"scan.completed":               "Scan completed",
		"scan.completed_partial":       "Scan completed with warnings (partial)",
		"scan.blocked_amber":           "Scan blocked by pre-flight audit: elevated privileges detected (amber). Review the audit to switch to a read-only role or enable the explicit override to proceed.",
		"scan.already_running":         "A scan is already running for server %s",
		"scan.unsupported_engine":      "No scanner registered for engine %q",
		"dialog.export_ai_title":       "Export AI context",
		"dialog.select_bundle_title":   "Select TejonMap bundle",
		"dialog.export_bundle_title":   "Export TejonMap team bundle",
	},
}

func msg(locale, key string, args ...any) string {
	norm := NormalizeLocale(locale)
	tmpl := ""
	if dict, ok := backendMessages[norm]; ok {
		tmpl = dict[key]
	}
	if tmpl == "" {
		if base, _, hasRegion := strings.Cut(norm, "-"); hasRegion {
			if dict, ok := backendMessages[base]; ok {
				tmpl = dict[key]
			}
		}
	}
	if tmpl == "" {
		tmpl = backendMessages[defaultLocale][key]
	}
	if tmpl == "" {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(tmpl, args...)
	}
	return tmpl
}
