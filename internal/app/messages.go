package app

import (
	"fmt"
	"regexp"
	"strings"

	"tejonmap/internal/scanner"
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
		"scan.db_amber_blocked":        "Base de datos %s omitida: auditoría previa en ámbar sin autorización explícita. El servidor quedó marcado en ÁMBAR para que puedas autorizar la excepción desde su tarjeta.",
		"scan.db_partial_red":          "Escaneo parcial de base de datos %s: la auditoría previa está en estado rojo",
		"scan.db_scan_error":           "Error al escanear la base de datos %s: %v",
		"scan.db_snapshot_error":       "Error al guardar snapshot de %s: %v",
		"scan.no_db_scanned":           "no se pudo escanear ninguna base de datos",
		"scan.completed":               "Escaneo completado",
		"scan.completed_partial":       "Escaneo completado con advertencias (parcial)",
		"scan.blocked_amber":              "Escaneo bloqueado por auditoría previa: la cuenta tiene privilegios elevados (ámbar). Revisa la auditoría para usar un rol de solo lectura o habilita la autorización explícita para continuar.",
		"scan.amber_override_expired":     "La excepción ÁMBAR del servidor expiró o pertenece a una versión anterior sin vigencia acotada y fue revocada automáticamente. Renueva la autorización explícita o cambia a una cuenta de solo lectura.",
		"scan.amber_escalation_revoked":       "Escaneo abortado por escalación de privilegios: se detectaron permisos ÁMBAR nuevos (%s) que no estaban en la aprobación original. La excepción fue revocada automáticamente.",
		"scan.amber_override_revoked_during_scan": "Escaneo cancelado porque la excepción ÁMBAR del servidor fue revocada o expiró durante la ejecución.",
		"scan.already_running":            "Ya hay un escaneo en ejecución para el servidor %s",
		"scan.not_running":                "No hay un escaneo activo para el servidor %s",
		"scan.paused":                     "Escaneo en pausa (%d/%d bases)",
		"scan.only_system_dbs_skipped":    "Se omitieron %d bases de sistema (%s). Habilita «Incluir bases de sistema» en Opciones de escaneo si deseas inspeccionarlas.",
		"scan.empty_db_list_preserved":    "El servidor no devolvió bases de datos en este escaneo; se conservaron las %d bases ya catalogadas marcadas como «no visibles en el último escaneo».",
		"scan.missing_dbs_marked":         "%d base(s) previamente catalogada(s) no aparecieron en este escaneo; se conservaron sus datos y quedaron marcadas como «no visibles en el último escaneo».",
		"scan.grouped_missing_view_def":   "Falta permiso VIEW DEFINITION en %d bases de datos (%s). En SQL Server se resuelve en un solo paso otorgando GRANT VIEW ANY DEFINITION a nivel de servidor.",
		"scan.grouped_missing_connect":    "Se omitieron %d bases de datos por falta de privilegio CONNECT (%s).",
		"scan.grouped_amber_blocked":      "Se omitieron %d bases de datos por auditoría ÁMBAR sin autorización explícita (%s). El servidor quedó marcado en ÁMBAR con esos hallazgos para que puedas autorizar la excepción desde su tarjeta.",
		"scan.unsupported_engine":         "No hay escáner registrado para el motor %q",
		"dialog.export_ai_title":       "Exportar contexto para IA",
		"dialog.select_bundle_title":   "Seleccionar paquete .tejonmap",
		"dialog.export_bundle_title":   "Exportar paquete cifrado .tejonmap",
		"bundle.passphrase_min":        "La frase de paso es obligatoria y debe tener al menos 8 caracteres para cifrar el paquete .tejonmap.",
		"bundle.invalid_format":        "El archivo no es un paquete cifrado .tejonmap válido.",
		"workspace.default_name":       "Mi espacio local",
		"workspace.busy_switch":        "Espera o cancela los escaneos, consultas o exportaciones activos antes de cambiar o borrar espacios.",
		"workspace.not_found":          "No se encontró el espacio de trabajo solicitado.",
		"workspace.cannot_delete_default": "El espacio local principal no se puede eliminar.",
		"workspace.cannot_rename_default": "El espacio local principal no se puede renombrar.",
		"workspace.name_required":      "El nombre del espacio de trabajo es obligatorio.",
		"workspace.name_too_long":      "El nombre del espacio de trabajo supera el máximo de 80 caracteres.",
		"ai.test_ok":                   "Conexión verificada correctamente.",
		"ai.test_ok_unverified_model":  "Endpoint accesible, pero no se pudo confirmar el modelo \"%s\".",
		"ai.hint_unverified_model":     "Verifica que el ID del modelo exista en tu proveedor o usa \"Detectar modelos\".",
		"ai.disabled_error":            "La inferencia directa con IA está desactivada en Configuración IA.",
		"ai.err_invalid_url":           "La Base URL no es válida o usa HTTP sin cifrar fuera de localhost.",
		"ai.hint_invalid_url":          "Usa https:// para endpoints remotos o http://localhost:<puerto> para Ollama/LM Studio.",
		"ai.err_missing_api_key":       "Este proveedor requiere una API Key para conectarse.",
		"ai.hint_missing_api_key":      "Ingresa tu API Key (o guarda una previamente en el llavero local) antes de probar.",
		"ai.err_auth_failed":           "Autenticación rechazada por el proveedor (401/403).",
		"ai.hint_auth_failed":          "Revisa que la API Key corresponda al proveedor seleccionado y no esté expirada o sin permisos.",
		"ai.err_not_found":             "El endpoint o modelo solicitado no existe (HTTP 404).",
		"ai.hint_not_found":            "Comprueba la Base URL (por ejemplo /v1 o deployment de Azure) y el nombre exacto del modelo.",
		"ai.err_rate_limited":          "Límite de tasa o cuota excedida (HTTP 429).",
		"ai.hint_rate_limited":         "Espera unos segundos o verifica los créditos/cuota de tu cuenta.",
		"ai.err_timeout":               "Tiempo de espera agotado al contactar el proveedor.",
		"ai.hint_timeout":              "Aumenta el timeout en Opciones avanzadas o verifica que el servicio local esté activo.",
		"ai.err_unreachable":           "No se pudo conectar con el servidor del proveedor.",
		"ai.hint_unreachable":          "Verifica la URL, red/proxy, o que Ollama/LM Studio esté en ejecución.",
		"ai.err_server_error":          "El servidor del proveedor devolvió un error interno (HTTP 5xx).",
		"ai.hint_server_error":         "Intenta nuevamente más tarde o prueba con otro modelo/endpoint.",
		"ai.err_bad_response":          "El proveedor devolvió una respuesta inesperada.",
		"ai.hint_bad_response":         "Verifica que el endpoint sea compatible con OpenAI, Anthropic o Azure OpenAI.",
		"ai.context_too_large":         "La selección supera el límite máximo de contexto para envío a IA (%d tokens estimados). Reduce el número de tablas o rutinas seleccionadas.",
		"query.blocked_write":             "Bloqueada por el Escudo Solo Lectura de TejonMap, no por los permisos de la credencial. Motivo: %s. Solo se permite una consulta de lectura (SELECT, WITH o SHOW; en SQL Server también DECLARE y SET de variables @). Los nombres con acentos o ñ deben ir entre comillas dobles o corchetes.",
		"query.server_error":              "La consulta pasó el Escudo de TejonMap, pero el servidor de base de datos devolvió un error (permisos de la credencial, sintaxis o tiempo de espera): %s",
		"query.blocked_unaudited":         "Debes auditar el servidor antes de ejecutar o exportar consultas en vivo.",
		"query.blocked_amber":             "Las consultas solo lectura en vivo y sus exportaciones están bloqueadas en servidores con semáforo ÁMBAR, incluso con la excepción de catálogo activa. Usa una cuenta de solo lectura dedicada (VERDE).",
		"query.blocked_target_amber":      "Consultas solo lectura bloqueadas para la base %q: la auditoría en vivo detectó permisos elevados (ÁMBAR). Usa una cuenta sin permisos de escritura o administración en esa base.",
		"query.target_audit_failed":       "No se pudo verificar permisos de solo lectura en la base destino %q",
		"query.unsupported_engine":        "El motor %q no soporta ejecución directa de consultas solo lectura.",
		"query.invalid_export_format":     "Formato de exportación no soportado: %q (usa csv, json o md).",
		"query.export_already_running":    "Ya hay una exportación de consulta en curso; espera o cancélala antes de iniciar otra.",
		"query.sql_too_long":              "La consulta SQL excede el límite máximo permitido (%d bytes).",
		"query.import_too_large":          "El archivo o JSON de consultas excede el tamaño máximo permitido (%d bytes).",
		"server.password_reentry_required": "Cambiaste el destino o las credenciales del servidor (host, puerto, instancia, usuario o autenticación); vuelve a ingresar la contraseña.",
		"dialog.export_file_title":        "Guardar archivo exportado",
		"dep.self_not_allowed":            "Una entidad no puede depender de sí misma.",
		"ai.question_empty":               "Escribe una pregunta antes de consultar a la IA.",
		"ai.question_too_long":            "La pregunta supera el límite máximo permitido (%d caracteres).",
		"dialog.export_audit_title":       "Exportar registro de auditoría de seguridad",
		"audit.invalid_export_format":     "Formato de exportación de auditoría no soportado: %q (usa csv o json).",
		"policy.tls_strict_required":      "Bloqueado por política TI: se requiere TLS verificado (\"true\" o \"strict\") sin omitir la validación del certificado.",
		"policy.adhoc_disabled":           "Bloqueado por política TI: las consultas y exportaciones ad-hoc están deshabilitadas en este equipo.",
		"policy.remote_ai_disabled":       "Bloqueado por política TI: los proveedores de IA remotos están deshabilitados (solo se permiten endpoints locales en localhost, 127.0.0.1 o ::1).",
		"amber.server_id_required":        "El identificador del servidor es obligatorio.",
		"amber.denied_policy":             "Bloqueado por política TI: las excepciones ÁMBAR están prohibidas; usa una cuenta de solo lectura dedicada (por ejemplo, tejonmap_ro).",
		"amber.requires_amber_status":     "Solo se puede autorizar una excepción ÁMBAR cuando la auditoría previa del servidor está en estado ÁMBAR.",
		"amber.missing_amber_issues":      "La última auditoría previa no contiene hallazgos ÁMBAR verificables; vuelve a auditar el servidor antes de autorizar la excepción.",
		"amber.responsibility_required":   "Debes aceptar explícitamente la responsabilidad del uso con privilegios elevados antes de autorizar la excepción.",
		"amber.confirm_name_mismatch":     "El nombre de servidor escrito (%q) no coincide exactamente con %q.",
		"amber.invalid_duration_mode":     "Modo de vigencia ÁMBAR inválido %q (usa single_scan, 24h o 7d).",
		"amber.reason_too_short":          "El motivo de la excepción ÁMBAR es obligatorio y debe tener al menos %d caracteres.",
		"amber.reason_too_long":           "El motivo de la excepción ÁMBAR supera el límite máximo de %d caracteres.",
		"amber.ticket_too_long":           "El ticket o referencia ÁMBAR supera el límite máximo de %d caracteres.",
		"amber.ticket_required_by_policy": "La política TI exige indicar un ticket o referencia de cambio para autorizar una excepción ÁMBAR.",
		"policy.updates_disabled":         "Bloqueado por política TI: la comprobación y descarga de actualizaciones está deshabilitada en este equipo.",
		"update.busy_active_work":         "Espera o cancela los escaneos, consultas o exportaciones activos antes de actualizar TejonMap.",
		"update.already_downloading":      "Ya hay una descarga de actualización en curso.",
		"update.up_to_date":               "TejonMap ya está en la versión más reciente.",
		"update.unsupported_platform":     "El instalador automático solo está disponible en Windows 10/11.",
		"update.invalid_url":              "La URL del release no pertenece al repositorio oficial de TejonMap.",
		"update.checksum_failed":          "La verificación de integridad SHA-256 del instalador falló. El archivo temporal fue eliminado por seguridad.",
		"update.signature_missing":        "Este release no incluye la firma digital Ed25519 (SHA256SUMS.txt.sig). La actualización fue bloqueada por seguridad.",
		"update.signature_failed":         "La firma digital Ed25519 de SHA256SUMS.txt no es válida o fue alterada. La actualización fue bloqueada por seguridad.",
		"update.check_failed":             "No se pudo comprobar si existen actualizaciones: %v",
		"update.download_cancelled":       "Descarga de actualización cancelada.",
		"update.missing_installer":        "Este release todavía no incluye el instalador oficial para Windows con su archivo SHA256SUMS.txt.",
		"before_close.title":              "Cambios sin guardar",
		"before_close.message":            "Tienes notas sin guardar en la Bitácora. ¿Quieres salir igualmente y descartarlas?",
		"before_close.exit_btn":           "Salir sin guardar",
		"before_close.stay_btn":           "Volver a la app",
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
		"scan.db_amber_blocked":        "Database %s skipped: amber pre-flight audit without explicit override. The server was marked AMBER so you can authorize the override from its card.",
		"scan.db_partial_red":          "Partial scan of database %s: pre-flight audit status is red",
		"scan.db_scan_error":           "Error scanning database %s: %v",
		"scan.db_snapshot_error":       "Error saving snapshot for %s: %v",
		"scan.no_db_scanned":           "no accessible databases could be scanned",
		"scan.completed":               "Scan completed",
		"scan.completed_partial":       "Scan completed with warnings (partial)",
		"scan.blocked_amber":              "Scan blocked by pre-flight audit: elevated privileges detected (amber). Review the audit to switch to a read-only role or enable the explicit override to proceed.",
		"scan.amber_override_expired":     "The server's AMBER override expired or is a legacy unbounded override and has been revoked automatically. Renew explicit authorization or switch to a read-only account.",
		"scan.amber_escalation_revoked":       "Scan aborted due to privilege escalation: new AMBER privileges (%s) were detected outside the original approval. The override has been revoked automatically.",
		"scan.amber_override_revoked_during_scan": "Scan cancelled because the server's AMBER override was revoked or expired while the scan was running.",
		"scan.already_running":            "A scan is already running for server %s",
		"scan.not_running":                "No active scan is running for server %s",
		"scan.paused":                     "Scan paused (%d/%d databases)",
		"scan.only_system_dbs_skipped":    "Skipped %d system databases (%s). Enable \"Include system databases\" in Scan Options if you want to inspect them.",
		"scan.empty_db_list_preserved":    "The server returned no databases in this scan; all %d previously cataloged databases were preserved and marked as \"not visible in last scan\".",
		"scan.missing_dbs_marked":         "%d previously cataloged database(s) were not visible in this scan; their catalog data was preserved and marked as \"not visible in last scan\".",
		"scan.grouped_missing_view_def":   "Missing VIEW DEFINITION permission in %d databases (%s). On SQL Server, grant VIEW ANY DEFINITION once at server level to resolve all of them.",
		"scan.grouped_missing_connect":    "Skipped %d databases due to missing CONNECT privilege (%s).",
		"scan.grouped_amber_blocked":      "Skipped %d databases due to AMBER audit without explicit override (%s). The server was marked AMBER with these findings so you can authorize the override from its card.",
		"scan.unsupported_engine":         "No scanner registered for engine %q",
		"dialog.export_ai_title":       "Export AI context",
		"dialog.select_bundle_title":   "Select .tejonmap package",
		"dialog.export_bundle_title":   "Export encrypted .tejonmap package",
		"bundle.passphrase_min":        "Passphrase is required and must be at least 8 characters to encrypt a .tejonmap package.",
		"bundle.invalid_format":        "File is not a valid encrypted .tejonmap package.",
		"workspace.default_name":       "My local workspace",
		"workspace.busy_switch":        "Wait for or cancel active scans, queries, or exports before switching or deleting workspaces.",
		"workspace.not_found":          "Requested workspace was not found.",
		"workspace.cannot_delete_default": "The default local workspace cannot be deleted.",
		"workspace.cannot_rename_default": "The default local workspace cannot be renamed.",
		"workspace.name_required":      "Workspace name is required.",
		"workspace.name_too_long":      "Workspace name exceeds the 80-character limit.",
		"ai.test_ok":                   "Connection verified successfully.",
		"ai.test_ok_unverified_model":  "Endpoint reachable, but model \"%s\" could not be verified.",
		"ai.hint_unverified_model":     "Double-check the model ID with your provider or click \"Detect models\".",
		"ai.disabled_error":            "Direct AI inference is disabled in AI Settings.",
		"ai.err_invalid_url":           "Base URL is invalid or uses plain HTTP on a remote host.",
		"ai.hint_invalid_url":          "Use https:// for remote endpoints or http://localhost:<port> for Ollama/LM Studio.",
		"ai.err_missing_api_key":       "An API key is required for this provider.",
		"ai.hint_missing_api_key":      "Enter an API key (or rely on a previously saved keyring entry) before testing.",
		"ai.err_auth_failed":           "Authentication rejected by the provider (401/403).",
		"ai.hint_auth_failed":          "Verify that the API key matches this provider and has active permissions/quota.",
		"ai.err_not_found":             "Requested endpoint or model was not found (HTTP 404).",
		"ai.hint_not_found":            "Check the Base URL path (such as /v1 or Azure deployment URL) and exact model name.",
		"ai.err_rate_limited":          "Provider rate limit or quota exceeded (HTTP 429).",
		"ai.hint_rate_limited":         "Wait a few seconds or check account quota/billing.",
		"ai.err_timeout":               "Connection timed out waiting for the AI provider.",
		"ai.hint_timeout":              "Increase timeout under Advanced options or verify local inference server status.",
		"ai.err_unreachable":           "Could not reach the AI provider endpoint.",
		"ai.hint_unreachable":          "Check the URL, network/proxy, or confirm Ollama/LM Studio is running.",
		"ai.err_server_error":          "AI provider returned an internal server error (HTTP 5xx).",
		"ai.hint_server_error":         "Retry shortly or switch to another model/endpoint.",
		"ai.err_bad_response":          "AI provider returned an unexpected response.",
		"ai.hint_bad_response":         "Verify the endpoint speaks OpenAI, Anthropic, or Azure OpenAI format.",
		"ai.context_too_large":         "Selected context exceeds the maximum AI payload limit (%d estimated tokens). Select fewer tables or routines.",
		"query.blocked_write":             "Blocked by TejonMap's Read-Only Shield, not by the credential's permissions. Reason: %s. Only a single read statement (SELECT, WITH, or SHOW; on SQL Server also DECLARE and SET of @variables) is allowed. Names with accents or other non-ASCII letters must be double-quoted or bracketed.",
		"query.server_error":              "The query passed TejonMap's Shield, but the database server returned an error (credential permissions, syntax, or timeout): %s",
		"query.blocked_unaudited":         "Audit the server before running or exporting live read-only queries.",
		"query.blocked_amber":             "Ad-hoc read-only queries and exports are blocked on AMBER servers even when the catalog override is enabled. Switch to a dedicated read-only account (GREEN).",
		"query.blocked_target_amber":      "Ad-hoc read-only queries blocked for database %q: live target audit detected elevated permissions (AMBER). Use an account without write or admin permissions on that database.",
		"query.target_audit_failed":       "Could not verify read-only permissions on target database %q",
		"query.unsupported_engine":        "Engine %q does not support direct read-only query execution.",
		"query.invalid_export_format":     "Unsupported export format %q (expected csv, json, or md).",
		"query.export_already_running":    "Another query export is already running; wait or cancel it before starting a new one.",
		"query.sql_too_long":              "SQL query exceeds the maximum allowed size (%d bytes).",
		"query.import_too_large":          "Saved queries JSON payload exceeds the maximum allowed size (%d bytes).",
		"server.password_reentry_required": "Server target or login fields (host, port, instance, username, or auth mode) changed; please re-enter the password.",
		"dialog.export_file_title":        "Save exported file",
		"dep.self_not_allowed":            "An entity cannot depend on itself.",
		"ai.question_empty":               "Enter a question before asking the AI provider.",
		"ai.question_too_long":            "Question exceeds the maximum allowed length (%d characters).",
		"dialog.export_audit_title":       "Export security audit log",
		"audit.invalid_export_format":     "Unsupported security audit export format %q (expected csv or json).",
		"policy.tls_strict_required":      "Blocked by IT enterprise policy: verified TLS (\"true\" or \"strict\") without trusting unverified certificates is required.",
		"policy.adhoc_disabled":           "Blocked by IT enterprise policy: ad-hoc queries and exports are disabled on this workstation.",
		"policy.remote_ai_disabled":       "Blocked by IT enterprise policy: remote AI providers are disabled (only local loopback endpoints on localhost, 127.0.0.1, or ::1 are permitted).",
		"amber.server_id_required":        "Server ID is required.",
		"amber.denied_policy":             "Blocked by IT enterprise policy: AMBER overrides are disabled; use a dedicated read-only account (for example, tejonmap_ro).",
		"amber.requires_amber_status":     "An AMBER override can only be granted when the server's pre-flight audit status is AMBER.",
		"amber.missing_amber_issues":      "The latest pre-flight audit does not contain verifiable AMBER findings; re-audit the server before granting an override.",
		"amber.responsibility_required":   "You must explicitly accept responsibility for elevated-privilege usage before granting an override.",
		"amber.confirm_name_mismatch":     "Typed server name (%q) does not exactly match %q.",
		"amber.invalid_duration_mode":     "Invalid AMBER duration mode %q (expected single_scan, 24h, or 7d).",
		"amber.reason_too_short":          "The AMBER override reason is required and must be at least %d characters.",
		"amber.reason_too_long":           "The AMBER override reason exceeds the maximum length of %d characters.",
		"amber.ticket_too_long":           "The AMBER override ticket or reference exceeds the maximum length of %d characters.",
		"amber.ticket_required_by_policy": "IT enterprise policy requires a ticket or change reference to grant an AMBER override.",
		"policy.updates_disabled":         "Blocked by IT enterprise policy: update checks and downloads are disabled on this workstation.",
		"update.busy_active_work":         "Wait for or cancel active scans, queries, or exports before updating TejonMap.",
		"update.already_downloading":      "An update download is already in progress.",
		"update.up_to_date":               "TejonMap is already up to date.",
		"update.unsupported_platform":     "The automatic installer is only supported on Windows 10/11.",
		"update.invalid_url":              "The release URL does not belong to the official TejonMap repository.",
		"update.checksum_failed":          "Installer SHA-256 integrity verification failed. The temporary file was deleted for safety.",
		"update.signature_missing":        "This release does not include the required Ed25519 signature (SHA256SUMS.txt.sig). The update was blocked for safety.",
		"update.signature_failed":         "The Ed25519 digital signature for SHA256SUMS.txt is invalid or tampered. The update was blocked for safety.",
		"update.check_failed":             "Could not check for updates: %v",
		"update.download_cancelled":       "Update download cancelled.",
		"update.missing_installer":        "This release does not yet include the official Windows installer and its SHA256SUMS.txt checksum.",
		"before_close.title":              "Unsaved changes",
		"before_close.message":            "You have unsaved notes in the Logbook. Do you want to exit anyway and discard them?",
		"before_close.exit_btn":           "Exit without saving",
		"before_close.stay_btn":           "Return to app",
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

type warningPrefixRule struct {
	rawPrefix string
	esPrefix  string
}

var simpleWarningPrefixes = []warningPrefixRule{
	{"server principals skipped:", "Inicios de sesión y roles del servidor omitidos:"},
	{"server memberships skipped:", "Membresías de roles del servidor omitidas:"},
	{"server permissions skipped:", "Permisos a nivel de servidor omitidos:"},
	{"linked servers skipped:", "Linked Servers omitidos:"},
	{"active sessions skipped:", "Sesiones activas omitidas:"},
	{"synonyms skipped:", "Sinónimos omitidos:"},
	{"database principals skipped:", "Usuarios y roles de la base de datos omitidos:"},
	{"database role memberships skipped:", "Membresías de roles de la base omitidas:"},
	{"database permissions skipped:", "Permisos a nivel de base omitidos:"},
	{"postgres roles skipped:", "Roles de PostgreSQL omitidos:"},
	{"postgres role memberships skipped:", "Membresías de roles de PostgreSQL omitidas:"},
	{"postgres database ACLs skipped:", "Permisos de bases en PostgreSQL omitidos:"},
	{"pg_stat_activity sessions skipped:", "Sesiones de pg_stat_activity omitidas:"},
}

var dbScopedWarningPrefixes = []warningPrefixRule{
	{"check constraints in ", "Restricciones CHECK en "},
	{"enum values in ", "Valores ENUM en "},
	{"routine parameters in ", "Parámetros de rutinas en "},
	{"triggers in ", "Triggers en "},
	{"foreign servers in ", "Servidores externos en "},
	{"user mappings in ", "Mapeos de usuario en "},
}

func localizeScannerWarning(locale, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	norm := NormalizeLocale(locale)
	isEN := norm == "en"
	lower := strings.ToLower(trimmed)

	if strings.HasPrefix(lower, "msdb sql agent job steps skipped:") {
		if isEN {
			return "Optional: SQL Server Agent scheduled jobs in msdb were skipped (the read-only account lacks SELECT on msdb.dbo.sysjobs; your SPs, tables, and views are still scanned in full)."
		}
		return "Opcional: se omitieron los jobs programados de SQL Server Agent en msdb (la cuenta de solo lectura no tiene SELECT en msdb.dbo.sysjobs; tus SPs, tablas y vistas sí se escanean completos)."
	}
	if strings.HasPrefix(lower, "routine execution stats skipped:") {
		if isEN {
			return "Optional: procedure execution counts were skipped (the account cannot read sys.dm_exec_procedure_stats; grant VIEW SERVER STATE to see how often each procedure runs)."
		}
		return "Opcional: se omitieron los conteos de ejecución de procedimientos (la cuenta no puede leer sys.dm_exec_procedure_stats; otorga VIEW SERVER STATE para ver cada cuánto corre cada procedimiento)."
	}
	if strings.HasPrefix(lower, "msdb sql agent job history skipped:") {
		if isEN {
			return "Optional: SQL Server Agent job history was skipped (the account lacks SELECT on msdb.dbo.sysjobhistory), so job runs and failures are not shown."
		}
		return "Opcional: se omitió el historial de jobs de SQL Server Agent (la cuenta no tiene SELECT en msdb.dbo.sysjobhistory), por lo que no se muestran sus ejecuciones ni fallos."
	}
	if strings.HasPrefix(lower, "mssql single_user databases skipped (") {
		rest := trimmed[len("mssql single_user databases skipped ("):]
		if countPart, names, ok := strings.Cut(rest, "):"); ok {
			if isEN {
				return fmt.Sprintf("Skipped %s database(s) in SINGLE_USER mode (%s) to avoid taking their only connection.", strings.TrimSpace(countPart), strings.TrimSpace(names))
			}
			return fmt.Sprintf("Bases omitidas por estar en modo SINGLE_USER (%s): %s (evita ocupar su única conexión).", strings.TrimSpace(countPart), strings.TrimSpace(names))
		}
	}
	if strings.HasPrefix(lower, "mssql auto_close databases skipped (") {
		rest := trimmed[len("mssql auto_close databases skipped ("):]
		if countPart, names, ok := strings.Cut(rest, "):"); ok {
			if isEN {
				return fmt.Sprintf("Skipped %s database(s) with AUTO_CLOSE enabled (%s) to avoid waking them during scan.", strings.TrimSpace(countPart), strings.TrimSpace(names))
			}
			return fmt.Sprintf("Bases omitidas por tener AUTO_CLOSE activado (%s): %s (evita despertarlas durante el escaneo).", strings.TrimSpace(countPart), strings.TrimSpace(names))
		}
	}
	if strings.HasPrefix(lower, "mysql database sizes skipped:") {
		detail := strings.TrimSpace(trimmed[len("mysql database sizes skipped:"):])
		if isEN {
			return "Optional: MySQL/MariaDB database sizes were skipped (" + detail + ")."
		}
		return "Opcional: se omitieron los tamaños de bases de datos en MySQL/MariaDB (" + detail + ")."
	}
	if strings.Contains(lower, "account lacks select on mysql.user") {
		if isEN {
			return "Note: the scan account lacks SELECT on mysql.user; showing only its own privileges via information_schema (run the optional GRANTs in the recommended script to audit all accounts)."
		}
		return "Nota: la cuenta de escaneo no tiene SELECT en mysql.user; se muestran solo sus propios permisos vía information_schema (aplica los GRANT opcionales del script recomendado para auditar todas las cuentas)."
	}
	if strings.Contains(lower, "account lacks select on mysql.tables_priv") {
		if isEN {
			return "Note: the scan account lacks SELECT on mysql.tables_priv/procs_priv; showing only its own table/column permissions via information_schema."
		}
		return "Nota: la cuenta de escaneo no tiene SELECT en mysql.tables_priv/procs_priv; se muestran solo sus propios permisos de tablas y columnas vía information_schema."
	}
	if isEN {
		return trimmed
	}

	if strings.HasPrefix(lower, "postgresql < 10 detected:") {
		return "PostgreSQL < 10 detectado: pg_monitor no está disponible, por lo que pg_stat_activity solo muestra sesiones del rol conectado."
	}
	if strings.HasPrefix(lower, "database ") && strings.Contains(lower, `schema "public" grants create to public`) {
		rest := trimmed[len("Database "):]
		if dbPart, _, ok := strings.Cut(rest, " schema "); ok {
			return fmt.Sprintf("La base %s otorga CREATE a PUBLIC en el esquema \"public\" (PostgreSQL <= 14); se recomienda ejecutar: REVOKE CREATE ON SCHEMA public FROM PUBLIC;", dbPart)
		}
	}
	if strings.HasPrefix(lower, "column ") && strings.HasSuffix(lower, " skipped: parent object not found in catalog") {
		col := strings.TrimSuffix(strings.TrimPrefix(trimmed, "column "), " skipped: parent object not found in catalog")
		return fmt.Sprintf("Columna %s omitida: no se encontró su tabla o vista padre en el catálogo.", col)
	}
	if strings.HasPrefix(lower, "foreign key ") && strings.HasSuffix(lower, " skipped: referenced object not found in catalog") {
		fk := strings.TrimSuffix(strings.TrimPrefix(trimmed, "foreign key "), " skipped: referenced object not found in catalog")
		return fmt.Sprintf("Clave foránea %s omitida: el objeto referenciado no está en el catálogo.", fk)
	}

	for _, rule := range simpleWarningPrefixes {
		if strings.HasPrefix(lower, strings.ToLower(rule.rawPrefix)) {
			detail := strings.TrimSpace(trimmed[len(rule.rawPrefix):])
			if detail == "" {
				return strings.TrimSuffix(rule.esPrefix, ":")
			}
			return rule.esPrefix + " " + detail
		}
	}

	for _, rule := range dbScopedWarningPrefixes {
		if strings.HasPrefix(lower, strings.ToLower(rule.rawPrefix)) {
			rest := trimmed[len(rule.rawPrefix):]
			if dbName, detail, ok := strings.Cut(rest, " skipped:"); ok {
				return fmt.Sprintf("%s%s omitidos: %s", rule.esPrefix, strings.TrimSpace(dbName), strings.TrimSpace(detail))
			}
		}
		iterPrefix := strings.TrimSuffix(rule.rawPrefix, " in ") + " iteration in "
		if strings.HasPrefix(lower, strings.ToLower(iterPrefix)) {
			rest := trimmed[len(iterPrefix):]
			if dbName, detail, ok := strings.Cut(rest, " skipped:"); ok {
				return fmt.Sprintf("%s%s omitidos al iterar: %s", rule.esPrefix, strings.TrimSpace(dbName), strings.TrimSpace(detail))
			}
		}
		rowPrefix := strings.TrimSuffix(strings.TrimSuffix(rule.rawPrefix, " in "), "s") + " row in "
		if strings.HasPrefix(lower, strings.ToLower(rowPrefix)) {
			rest := trimmed[len(rowPrefix):]
			if dbName, detail, ok := strings.Cut(rest, " skipped:"); ok {
				return fmt.Sprintf("Fila de %s%s omitida: %s", strings.ToLower(strings.TrimSuffix(rule.esPrefix, " en ")), " en "+strings.TrimSpace(dbName), strings.TrimSpace(detail))
			}
		}
	}
	return trimmed
}

// blockedQueryError says who rejected a query (TejonMap's shield, not the server) and why.
func blockedQueryError(locale string, err error) error {
	detail := strings.TrimPrefix(err.Error(), scanner.ErrWriteQueryBlocked.Error()+": ")
	return fmt.Errorf("%s (%w)", msg(locale, "query.blocked_write", guardReason(locale, detail)), err)
}

var guardReasonsES = []struct{ prefix, suffix, format string }{
	{"forbidden MSSQL keyword ", "", "la palabra %s no está permitida en SQL Server (si es una columna o tabla, escríbela entre corchetes o comillas)"},
	{"forbidden MySQL/MariaDB keyword ", "", "la palabra %s no está permitida en MySQL/MariaDB (si es una columna o tabla, escríbela entre comillas invertidas)"},
	{"forbidden keyword ", "", "la palabra %s no está permitida (si es una columna o tabla, escríbela entre comillas o corchetes)"},
	{"forbidden function ", "", "la función %s no está permitida"},
	{"system function ", " is not on the read-only allow list", "la función de sistema %s no está en la lista permitida"},
	{"statement must start with SELECT, WITH, or SHOW (got ", ")", "la consulta debe empezar con SELECT, WITH o SHOW y empieza con %s"},
	{"row-locking clause ", "", "la cláusula de bloqueo de filas %s no está permitida"},
}

func guardReason(locale, detail string) string {
	if NormalizeLocale(locale) == "en" {
		if strings.HasPrefix(detail, "forbidden MSSQL keyword ") ||
			strings.HasPrefix(detail, "forbidden MySQL/MariaDB keyword ") ||
			strings.HasPrefix(detail, "forbidden keyword ") {
			return detail + " (if this is a column or table name, quote it)"
		}
		return detail
	}
	switch detail {
	case "disallowed multi-statement or pragma":
		return "no se permiten varias sentencias separadas por punto y coma"
	case "variable declarations must be followed by a SELECT":
		return "después de declarar variables debe venir un SELECT"
	case "non-ASCII characters are only allowed inside string literals, quoted identifiers and comments":
		return "hay letras con acento o caracteres especiales fuera de comillas"
	case "NUL byte is not allowed in SQL queries":
		return "no se permiten caracteres nulos (NUL) en la consulta SQL"
	case "4-part linked-server object references are not allowed":
		return "las referencias de 4 partes a servidores vinculados no están permitidas"
	case "NEXT VALUE sequence increment is blocked":
		return "el incremento de secuencia NEXT VALUE no está permitido"
	}
	for _, r := range guardReasonsES {
		if strings.HasPrefix(detail, r.prefix) && strings.HasSuffix(detail, r.suffix) {
			return fmt.Sprintf(r.format, strings.TrimSuffix(strings.TrimPrefix(detail, r.prefix), r.suffix))
		}
	}
	return detail
}
