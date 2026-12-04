# Diseño de Arquitectura: Bloque 0 — Hardening de Solo Lectura y Gobernanza Empresarial

**Fecha:** 2026-12-04  
**Estado:** Borrador para aprobación  
**Titular / Empresa:** Pergamio (`TejonMap v2.2.0` objetivo)  
**Precede a:** Bloque #1 (Exportador de Reporte Ejecutivo Estático), Bloque #3 (Comparador de Snapshots y Entornos), Bloque #2 (Servidor MCP local offline) y Sección A (Licenciamiento Ed25519 / MSI / Authenticode)

---

## 1. Intención y Por qué

**TejonMap** evolucionó a un producto comercial propietario de **Pergamio** dirigido a DBAs, consultoras y equipos de TI en entornos regulados (banca, salud, seguros, gobierno, retail/logística). Incluso manteniendo el **EULA comercial con exención de garantías y tope de responsabilidad** (evolución de [DisclaimerModal.vue](../../../frontend/src/components/DisclaimerModal.vue)), la postura técnica frente a bases de datos productivas debe ser defendible ante áreas de Seguridad Informática / CISO y auditorías (ISO 27001 / SOC 2).

Al auditar `v2.1.1` se detectaron cuatro brechas concretas que **Bloque 0** resuelve antes de construir las funciones comerciales #1, #3 y #2:

1. **Consultas ad-hoc sin re-auditoría de la base destino:** tanto `ExecuteReadOnlyQuery` como `ExportReadOnlyQueryToFile` validan únicamente `srv.LastAuditStatus` (calculado sobre `DefaultDB`, p. ej. `master` o `postgres`). Un login puede ser *read-only* en `master` (**VERDE**) pero tener `db_owner` o `db_datawriter` en `ERP_Prod`, o haber recibido privilegios después de la última auditoría.
2. **Contención en SQL Server sin prioridad de víctima:** [queries.go](../../../internal/scanner/mssql/queries.go) fija `READ UNCOMMITTED` y `LOCK_TIMEOUT 2000`, pero aún no fija `SET DEADLOCK_PRIORITY LOW`.
3. **Excepción ÁMBAR permanente y visualmente engañosa:** hoy basta un checkbox en [ServersView.vue](../../../frontend/src/views/ServersView.vue) que queda activo indefinidamente sin vigencia, motivo, ticket ni actor, y [ServerCard.vue](../../../frontend/src/components/ServerCard.vue) muestra un badge verde (`bg-emerald-50`) cuando la excepción está activa.
4. **Falta de trazabilidad local auditable y candado corporativo para TI:** no existe un registro de auditoría local inmutable de operaciones ni mecanismos para que Seguridad TI imponga políticas no alterables por un usuario estándar en la estación de trabajo.

---

## 2. Objetivos, No-Objetivos y Anti-Objetivos

### Objetivos
1. Cerrar la brecha de consultas ad-hoc / exportación streaming mediante verificación en vivo por base destino y agregar `SET DEADLOCK_PRIORITY LOW` en SQL Server.
2. Reemplazar el checkbox permanente ÁMBAR por una **Compuerta de Responsabilidad ÁMBAR** temporal, con confirmación tipada, motivo/ticket, vigencia acotada (`single_scan`, `24h`, `7d`), revocación automática por expiración o escalación de privilegios, y badge ÁMBAR persistente (nunca verde).
3. Implementar un **Registro de Auditoría de Operaciones** local, cifrado en reposo y encadenado criptográficamente con SHA-256 (`security_audit_log` en la base primaria `rootStore`), con visor en UI, verificador de integridad y exportación CSV/JSON.
4. Implementar **Política Empresarial de solo lectura a nivel máquina** (`internal/policy`) leída desde el Registro de Windows (`HKLM\SOFTWARE\Policies\Pergamio\TejonMap`) con respaldo en `%PROGRAMDATA%\Pergamio\TejonMap\policy.json`, aplicada en el backend Go y reflejada visualmente en la UI.
5. Mantener **cero dependencias nuevas** en `go.mod` y `frontend/package.json` (`golang.org/x/sys` ya está presente), cero telemetría, operación 100% offline/air-gapped, paridad i18n `es`/`en` y migración compatible con bases y workspaces existentes.

### No-Objetivos
- Telemetría remota o envío automático hacia SIEM externos (la auditoría es 100% local y se exporta manualmente bajo demanda).
- Reescribir `ReadOnlyGuard` como parser AST completo de T-SQL o PL/pgSQL.
- Incluir `security_audit_log` o aprobaciones de excepción ÁMBAR dentro de paquetes `.tejonmap` (son locales a la estación de trabajo y nunca se exportan ni heredan al importar).
- Implementar en este bloque el Reporte Ejecutivo (#1), Comparador de Snapshots (#3), Servidor MCP (#2) ni Sección A (licenciamiento Ed25519 / MSI / Authenticode).

### Anti-Objetivos (Condiciones de Fallo Crítico)
- **NUNCA** permitir que un usuario estándar desactive o modifique la Política Empresarial desde la UI o editando `app_settings` en SQLite.
- **NUNCA** permitir que `SaveServer` active `ROOverrideAllowed = true` directamente saltándose `GrantAmberOverride`.
- **NUNCA** mostrar visualmente una excepción ÁMBAR en verde ni dejarla vigente sin vencimiento.
- **NUNCA** almacenar contraseñas, API keys ni filas de datos de negocio dentro de `security_audit_log` o en sus exportaciones.
- **NUNCA** permitir que eliminar un workspace aislado (`ws-<uuid>.db`) destruya el historial de auditoría de operaciones.

---

## 3. Restricciones Técnicas y Realidad del Motor

- **Stack:** Go `1.27+` (`CGO_ENABLED=0`), SQLite puro Go (`modernc.org/sqlite`), Wails v2 + Vue 3 + Pinia + Tailwind.
- **Cero dependencias nuevas:** la lectura del Registro de Windows usa `golang.org/x/sys/windows/registry`, ya disponible en `go.mod`.
- **Paridad obligatoria:** todas las claves/placeholders i18n (`es.ts` y `en.ts` validados por `i18n.spec.ts`), paridad de bindings Wails (`node frontend/scripts/check-wails-bindings.mjs --from-go`), y bump SemVer MINOR (`2.2.0` en `VERSION` y los 6 archivos verificados por `buildinfo_test.go`) al momento de implementar.
- **Transparencia técnica sobre SQL Server:** en un servidor primario *standalone* (sin Always On Availability Group con réplica de solo lectura), SQL Server ignora `ApplicationIntent=ReadOnly` y ningún cliente externo puede anular por sí solo permisos de un login `sysadmin` si se enviara SQL arbitrario. Por ello la seguridad real en entorno empresarial con cuentas elevadas se apoya en cuatro defensas simultáneas:
  1. Los escaneos de catálogo usan exclusivamente plantillas `SELECT` fijas compiladas detrás de `ReadOnlyDB` (sin `Exec`, `Begin` ni `Prepare`).
  2. Las consultas ad-hoc quedan **estrictamente bloqueadas** para cuentas ÁMBAR tanto a nivel servidor como en la base destino real.
  3. Toda excepción ÁMBAR para escaneo de catálogo es temporal, tipada, atribuida al operador y registrada en cadena SHA-256.
  4. Seguridad TI puede prohibir completamente excepciones ÁMBAR y/o consultas ad-hoc por GPO/Registro.

---

## 4. Enfoques Considerados

| Enfoque | Alcance | Tradeoffs | Decisión |
| :--- | :--- | :--- | :--- |
| **A — Hardening completo + ÁMBAR temporal + Audit Log SHA-256 + GPO/Registry** | Cierra brechas de lectura, agrega responsabilidad ÁMBAR con vencimiento, evidencia encadenada y candado TI. | Mayor alcance inicial antes de pasar a #1, pero evita reabrir el Reporte Ejecutivo (#1) después y cumple requisitos de Seguridad TI desde el día 1. | **Elegido** |
| **B — Solo hardening técnico + compuerta ÁMBAR** | Deja Audit Log y GPO para Sección A al final. | Obligaría a refactorizar Bloque #1 más tarde y dejaría el producto sin trazabilidad ni control TI intermedio. | Descartado |
| **C — Bloqueo duro ÁMBAR salvo GPO explícito** | Prohíbe cuentas ÁMBAR por defecto para todo usuario sin política de máquina. | Fricción excesiva para consultores independientes y PyMEs en levantamientos iniciales mientras tramitan `tejonmap_ro`. | Descartado |

---

## 5. Diseño Detallado por Pilar

### Pilar 1: Hardening Técnico de Solo Lectura

#### 1.1 Prioridad de deadlock en SQL Server
* En `internal/scanner/mssql/queries.go`, actualizar `sessionGuardrailsPrefix` a:
  ```sql
  SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; 
  ```
* En `internal/scanner/readonly_guard.go`, agregar `"SET DEADLOCK_PRIORITY LOW"` al mapa `allowlistedPragmas` para que todas las plantillas y ejecuciones en `ReadOnlyDB` lo validen sin romper pruebas existentes.

#### 1.2 Verificación en vivo por base destino en consultas ad-hoc y exportación streaming
Tanto `Service.ExecuteReadOnlyQuery` ([saved_queries.go](../../../internal/app/saved_queries.go)) como `Service.ExportReadOnlyQueryToFile` ([query_export.go](../../../internal/app/query_export.go)) deben invocar un helper compartido:

`verifyAdHocTargetReadOnly(ctx context.Context, srv storage.ServerRecord, cfg scanner.ServerConfig, eng scanner.EngineScanner, targetDB string) (scanner.AuditReport, error)`

Flujo obligatorio en orden:
1. **Política TI (`DisableAdHocQueries`):** si la política activa prohíbe consultas ad-hoc, rechazar de inmediato, registrar evento `adhoc_blocked_policy` en `security_audit_log` y devolver error localizado.
2. **Política TI (`RequireTLSStrict`):** validar que el servidor cumpla TLS estricto (ver §5.4). Si no cumple, registrar `policy_blocked_action` y rechazar.
3. **Compuerta de servidor (`requireAdHocQueryAllowed`):** rechazo inmediato si `srv.LastAuditStatus` es `AuditNone` o `AuditAmber` (ignorando siempre `ROOverrideAllowed`).
4. **Resolución de base destino (`effectiveTargetDB`):** normalizar `req.DatabaseName`, usando `srv.DefaultDB` o el default del motor (`master` en MSSQL, `postgres` en PostgreSQL) si viene vacío.
5. **Caché corta en memoria (Decisión de diseño):** verificar un caché por instancia en `Service` con TTL de **60 segundos** indexado por `(workspaceID, serverID, normalizedTargetDB, host, port, username, authMode)`.
   * Se invalida automáticamente al llamar `SaveServer`, `TestAndAuditServer`, `DeleteServer`, `LockVault` o cambiar de workspace.
   * **Regla fail-closed:** solo se cachean resultados no-ÁMBAR (`AuditGreen` o `AuditRed`). Si un chequeo devuelve `AuditAmber` o error, **nunca** se cachea como permitido.
   * *Justificación:* evita abrir una conexión extra de auditoría si el operador ejecuta 3 variantes de una consulta `SELECT` en menos de un minuto sobre la misma base, manteniendo detección rápida ante cambios de permisos.
6. **Auditoría en vivo del destino:** en ausencia de hit válido en caché, construir `targetCfg := cfg` con `targetCfg.DefaultDB = effectiveTargetDB` y timeout acotado (`defaultAuditTimeout`), y ejecutar `eng.TestAndAudit(auditCtx, targetCfg)`.
   * *Nota técnica:* usar `TestAndAudit` con `DefaultDB = effectiveTargetDB` en lugar de solo `AuditDatabase` garantiza validar en una sola conexión tanto privilegios a nivel servidor (ej. `sysadmin` / `SUPERUSER`) como permisos sobre la base destino real.
7. **Evaluación del resultado:**
   * Si `report.Status == storage.AuditAmber`: bloquear la consulta/exportación **aun cuando `srv.LastAuditStatus` fuera `green`**, registrar evento `adhoc_blocked_amber` en `security_audit_log` (incluyendo la base destino y códigos de issue), y devolver un error claro indicando la base y que las consultas ad-hoc requieren cuenta sin permisos de escritura.
   * Si `report.Status == storage.AuditRed` (sin permisos de escritura, únicamente ausencia de permisos opcionales de metadatos) o `AuditGreen`: permitir la ejecución y actualizar caché.
8. **Registro de auditoría de ejecución/exportación:**
   * `ExecuteReadOnlyQuery` registra `adhoc_query_executed` (exitosa) o `adhoc_blocked_guard` (si falló `ValidateReadOnlyQueryForEngine`).
   * `ExportReadOnlyQueryToFile` registra `adhoc_query_exported` al finalizar con éxito (incluyendo formato y conteo de filas, nunca datos).

---

### Pilar 2: Compuerta de Responsabilidad ÁMBAR (Temporal, Tipada y Nunca Verde)

#### 2.1 Modelo de datos (`004_security_governance.sql` en `servers`)
Agregar a la tabla `servers` en `internal/storage/migrations/004_security_governance.sql`:
- `ro_override_mode TEXT NOT NULL DEFAULT ''` — valores válidos: `""`, `"single_scan"`, `"24h"`, `"7d"`
- `ro_override_expires_at TEXT NOT NULL DEFAULT ''` — timestamp RFC3339 UTC
- `ro_override_reason TEXT NOT NULL DEFAULT ''` — cifrado en reposo con `vault.EncryptString`
- `ro_override_ticket TEXT NOT NULL DEFAULT ''` — cifrado en reposo con `vault.EncryptString`
- `ro_override_actor TEXT NOT NULL DEFAULT ''` — cifrado en reposo con `vault.EncryptString` (usuario SO resuelto vía `os/user.Current()`, con fallback a `USERNAME`/`USER`)
- `ro_override_accepted_at TEXT NOT NULL DEFAULT ''` — timestamp RFC3339 UTC
- `ro_override_audit_codes TEXT NOT NULL DEFAULT ''` — JSON array ordenado de huellas canónicas de privilegio (`"<Code>|<Message>"`) para cada `AuditIssue` con severidad `amber` presente al momento de aprobar (ej. `["EXCESSIVE_DB_ROLE|User belongs to write/admin role \"db_owner\" in ERP","EXCESSIVE_SERVER_ROLE|Login belongs to privileged server role \"sysadmin\""]`). **Decisión de diseño:** se conserva intacto el campo `AuditIssue.Code` actual de los escáneres (`EXCESSIVE_SERVER_ROLE`, `EXCESSIVE_DB_ROLE`, etc.) para no romper contratos ni tests existentes, usando `<Code>|<Message>` como huella exacta y detectar escalaciones dentro de una misma categoría (ej. `dbcreator` → `sysadmin`, `db_datawriter` → `db_owner`, `CREATEDB` → `SUPERUSER`).

**Regla de migración segura (fail-closed):** cualquier fila heredada con `ro_override_allowed = 1` pero `ro_override_mode = ''` o `ro_override_expires_at = ''` se evalúa como **no vigente / expirada** al leer/validar, obligando a renovar explícitamente bajo el nuevo flujo auditable.

#### 2.2 Ciclo de vida y validación de vigencia
Un override ÁMBAR se considera activo (`effectiveROOverrideActive(srv, now)`) únicamente si:
1. `!policy.BlockAmberOverride`
2. `srv.ROOverrideAllowed == true`
3. `srv.ROOverrideMode` ∈ `{"single_scan", "24h", "7d"}`
4. `srv.ROOverrideExpiresAt` parsea como RFC3339 válido y `now.Before(expiresAt)`

**Modos de vigencia (Decisión de diseño):**
- `"single_scan"` *(valor por defecto en UI)*: vence al terminar el próximo escaneo del servidor (en `finishRun` sin importar si terminó `completed`, `partial`, `failed` o `cancelled`), con tope duro de seguridad de `24h` desde la aprobación por si nunca se inicia el escaneo. Al consumirse tras un escaneo, se limpian los campos `ro_override_*` y se registra `amber_override_consumed_single_scan`.
- `"24h"`: vence exactamente a `acceptedAt + 24 horas`.
- `"7d"`: vence exactamente a `acceptedAt + 7 días`.

**Detección de expiración y escalación de privilegios en `StartScan`:**
1. Si `policy.BlockAmberOverride` está activo y `srv.LastAuditStatus == AuditAmber`, registrar `amber_override_denied_policy` y bloquear escaneo (incluso si había una excepción previa guardada antes de activarse la política).
2. `StartScan` corre `TestAndAuditServer` primero. Si el resultado es `AuditAmber`:
   - Si estaba vencida por fecha, limpiar `ro_override_*` en SQLite, registrar `amber_override_expired` y devolver error localizado.
   - Comparar el conjunto de huellas `<Code>|<Message>` de severidad `amber` recién detectadas por `TestAndAuditServer` contra `srv.ROOverrideAuditCodes`: si aparece **cualquier huella `amber` nueva** que no estaba en la aprobación original, revocar automáticamente los campos `ro_override_*` en SQLite, registrar `amber_override_revoked_escalation` y abortar `StartScan` con error explícito indicando escalación detectada.
3. En `ScanDatabase` (por base dentro de `runScan`): además de chequear `effectiveROOverrideActive`, se evalúan las bases individuales contra `AuditDatabase`: si el servidor no tenía excepción vigente o estaba bloqueado por política, se salta la base como hoy. **Decisión de diseño:** la comparación de huellas `amber` en `StartScan` aplica sobre los hallazgos devueltos por `TestAndAuditServer` (servidor + `DefaultDB`); en entornos donde `sysadmin` o `SUPERUSER` ya fueron aprobados explícitamente para el servidor, los permisos derivados en bases de usuario no disparan falsa escalación mientras no aparezca una huella superior nueva en `TestAndAuditServer`. *(Nota: una alternativa es auditar también cada base con `ro_override_audit_codes`, pero en cuentas `sysadmin` con decenas de bases generaría falsas revocaciones por nombres de base distintos en `Message`.)*

#### 2.3 Contratos API Wails (reemplazando activación directa en `SaveServer`)
* **`GrantAmberOverride(req GrantAmberOverrideRequest) (ServerView, error)`**
  ```go
  type GrantAmberOverrideRequest struct {
      ServerID             string `json:"server_id"`
      ConfirmServerName    string `json:"confirm_server_name"`
      DurationMode         string `json:"duration_mode"` // "single_scan" | "24h" | "7d"
      Reason               string `json:"reason"`
      TicketID             string `json:"ticket_id"`
      ResponsibilityAccepted bool `json:"responsibility_accepted"`
  }
  ```
  Validaciones estrictas:
  - Bóveda desbloqueada.
  - `!policy.BlockAmberOverride` (si está bloqueado, registra `amber_override_denied_policy` y falla).
  - `srv.LastAuditStatus == storage.AuditAmber` y el reporte en `srv.LastAuditJSON` tiene ≥ 1 issue de severidad `amber`.
  - `req.ResponsibilityAccepted == true`.
  - `strings.TrimSpace(req.ConfirmServerName) == strings.TrimSpace(srv.Name)` (coincidencia exacta del nombre del servidor).
  - `req.DurationMode` ∈ `{"single_scan", "24h", "7d"}`.
  - `utf8.RuneCountInString(ticket) <= 64`, `utf8.RuneCountInString(reason) <= 500`.
  - Si `policy.RequireTicketForAmber` es `true`, tanto `TicketID` como `Reason` (trimmed) son obligatorios. (Cuando no hay política TI, `TicketID` es opcional y `Reason` también opcional o breve — **Decisión de diseño:** exigir `Reason` no vacío ≥ 8 caracteres incluso sin GPO para que todo registro en `security_audit_log` tenga justificación mínima; `TicketID` obligatorio solo cuando `policy.RequireTicketForAmber` está activo).
  - Persiste en `servers` y registra `amber_override_granted` en `security_audit_log`.
* **`RevokeAmberOverride(serverID string) (ServerView, error)`**
  - Limpia `ROOverrideAllowed = false` y todos los campos `ROOverride*`, persiste y registra `amber_override_revoked`.
* **Blindaje de `SaveServer` y `SetServerROOverride`:**
  - `SaveServer`: nunca permite activar `ROOverrideAllowed = true` directamente (si es creación lo ignora; si es actualización conserva únicamente el estado previo vigente mientras `!connectionChanged`; si `connectionChanged`, limpia `ROOverrideAllowed` y todos los campos `ROOverride*`).
  - `SetServerROOverride(id string, allowed bool)`: si `allowed == true`, devuelve error exigiendo usar `GrantAmberOverride` (o delegar si existe un flujo explícito, pero **no** activar sin confirmación tipada/vigencia); si `allowed == false`, delega en `RevokeAmberOverride(id)`. *(Nota: revisar callers en `frontend` y tests existentes para migrar el flujo UI a `GrantAmberOverride` y `RevokeAmberOverride`).*
* **Aislamiento en `.tejonmap` (`internal/bundle`):**
  - `buildSanitizedPayload` y la importación (`apply.go`) limpian explícitamente `ROOverrideAllowed` y todos los campos `ROOverride*` para que una excepción local jamás viaje a otro equipo ni vuelva al reimportar.

#### 2.4 Cambios en UI (`ServerCard.vue`, `ServersView.vue`, `DisclaimerModal.vue`)
* **`ServerCard.vue`:**
  - **Prohibido badge verde** para cuentas ÁMBAR aprobadas. Cuando hay excepción ÁMBAR vigente:
    - Badge principal ÁMBAR (`bg-amber-100 border-amber-400 text-amber-950`): `"Solo catálogo · Excepción temporal"` + detalle visible de vigencia (`"Solo próximo escaneo"` o `"Expira: <fecha>"`).
    - Bloque explicativo dentro de la zona de estado mostrando: permisos excesivos detectados (`codes`), operador (`ro_override_actor`), ticket/motivo, aclaración explícita `"Consultas ad-hoc BLOQUEADAS · El operador asume la responsabilidad del uso con privilegios elevados"` y botón **"Revocar excepción"**.
  - Si la política `block_amber_override` está activa: ocultar/deshabilitar botón de aprobar excepción y mostrar banner claro `"Bloqueado por política TI: se requiere cuenta de solo lectura (tejonmap_ro)"`.
* **`ServersView.vue` (Modal de confirmación ÁMBAR):**
  - Muestra lista de issues ÁMBAR detectados y fecha de auditoría.
  - Incluye botón directo **"Copiar script `tejonmap_ro`"** dentro del propio modal para fomentar la creación de la cuenta mínima antes de aceptar riesgo.
  - Selector de vigencia con **Solo este próximo escaneo** preseleccionado (`24 horas` y `7 días` como alternativas).
  - Campos `Ticket / Referencia` (marcado `(Obligatorio por política TI)` cuando aplique) y `Motivo de uso temporal` (obligatorio).
  - Checkbox de asunción explícita de responsabilidad (sin responsabilidad para Pergamio ante credenciales con permisos de escritura/administración).
  - Input de confirmación tipada: exige escribir exactamente el nombre del servidor (`srv.name`) para habilitar el botón de confirmación.
* **`DisclaimerModal.vue` y `AboutModal.vue`:**
  - Evolucionar el texto del modal inicial (`es.ts` / `en.ts`) al marco **EULA Comercial y Uso Responsable de Pergamio**.
  - **Decisión de diseño (versionado de EULA y orden de arranque):** `disclaimer_accepted` en `app_settings` pasa a guardar `eula_version` (`"2026-12-pergamio-v1"`), exigiendo re-aceptación única al migrar desde versiones `2.1.x` sin EULA versionado. Se conserva el orden actual en `App.vue` (`DisclaimerModal` antes que `UnlockModal`, probado en `App.spec.ts`), por lo que si `AcceptDisclaimer()` corre mientras `vault.IsUnlocked() == false`, marca `pending_audit: true` en `disclaimer_accepted` y `UnlockVault()` vuelca el evento `disclaimer_accepted` a `security_audit_log` inmediatamente después de desbloquear la bóveda (cuando la bóveda ya está desbloqueada en el arranque por defecto DPAPI, se registra al instante en `AcceptDisclaimer`).

---

### Pilar 3: Registro de Auditoría de Operaciones Encadenado (`security_audit_log`)

#### 3.1 Ubicación y Esquema (`004_security_governance.sql`)
**Decisión de diseño:** `security_audit_log` se almacena exclusivamente en `s.rootStore` (`%APPDATA%\TejonMap\tejonmap.db`) con una columna `workspace_id`, nunca en los `.db` de workspaces aislados (`ws-<uuid>.db`), para garantizar que borrar un workspace importado no elimine el rastro de auditoría.
*(Nota para el constructor: dado que `004_security_governance.sql` corre también al abrir workspaces en `internal/app/workspaces.go`, la tabla puede existir vacía en archivos `ws-*.db` sin problema, pero toda lectura/escritura de auditoría en `Service` apunta siempre a `s.rootStore`.)*

Esquema SQL:
```sql
CREATE TABLE IF NOT EXISTS security_audit_log (
    seq           INTEGER PRIMARY KEY,
    id            TEXT NOT NULL UNIQUE,
    occurred_at   TEXT NOT NULL,
    event_type    TEXT NOT NULL,
    severity      TEXT NOT NULL,
    workspace_id  TEXT NOT NULL DEFAULT 'default',
    actor_os      TEXT NOT NULL DEFAULT '',
    server_id     TEXT NOT NULL DEFAULT '',
    server_name   TEXT NOT NULL DEFAULT '',
    database_name TEXT NOT NULL DEFAULT '',
    summary       TEXT NOT NULL DEFAULT '',
    details_json  TEXT NOT NULL DEFAULT '',
    prev_hash     TEXT NOT NULL,
    entry_hash    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_security_audit_occurred_at ON security_audit_log(occurred_at DESC, seq DESC);
CREATE INDEX IF NOT EXISTS idx_security_audit_server_id ON security_audit_log(server_id);
CREATE INDEX IF NOT EXISTS idx_security_audit_event_type ON security_audit_log(event_type);
```

#### 3.2 Cifrado en reposo y encadenamiento SHA-256 sin ambigüedad
* **Campos cifrados:** `actor_os`, `server_name`, `database_name`, `summary` y `details_json` pasan por `scanner.SanitizeSecrets` y se cifran con `vault.EncryptString` antes de persistir.
* **Cálculo determinístico de `seq` y `entry_hash`:** dentro de `rootStore.withTx` (que en archivos SQLite usa `_txlock=immediate` serializando escritores):
  1. Consultar `SELECT seq, entry_hash FROM security_audit_log ORDER BY seq DESC LIMIT 1`.
  2. Si no hay filas: `nextSeq = 1`, `prevHash = strings.Repeat("0", 64)`. Si hay fila previa: `nextSeq = lastSeq + 1`, `prevHash = lastEntryHash`.
  3. Construir la cadena canónica sobre los valores **en claro ya sanitizados** (usando codificación inequívoca, p. ej. JSON array canónico de los 14 campos `[ "v1", nextSeq, id, occurredAt, eventType, severity, workspaceID, actorOS, serverID, serverName, databaseName, summary, detailsJSON, prevHash ]` serializado con `encoding/json` — **Decisión de diseño:** usar `json.Marshal` de un slice/struct ordenado en lugar de concatenar con `"|"` evita colisiones si un texto libre como `summary` o `reason` contiene el carácter `|`).
  4. `entryHash = hex(sha256.Sum256(canonicalBytes))`.
  5. Cifrar campos sensibles e insertar con `seq = nextSeq` explícito.
* **Verificación de cadena (`VerifySecurityAuditLog`):** recorre todas las filas ordenadas por `seq ASC`, verifica que `seq` es consecutivo sin huecos (`1..N`), que `prev_hash` coincide con el `entry_hash` anterior (`0000...` para `seq=1`), descifra los campos y recalcula `entry_hash` con los valores en claro verificando coincidencia bit a bit. Si falla en alguna fila (manipulación en SQLite, borrado de fila o clave distinta), devuelve `valid: false` y `first_broken_seq`.
* **Comportamiento cuando la bóveda está bloqueada:** ningún evento puede cifrarse ni leerse en `security_audit_log` sin la DEK en memoria. Para preservar el flujo de arranque (`DisclaimerModal` → `UnlockModal` cuando hay frase maestra activa), `AcceptDisclaimer` registra el evento directamente si `vault.IsUnlocked()` es `true` o deja `pending_audit: true` en `app_settings["disclaimer_accepted"]` para que `UnlockVault` lo escriba de forma atómica al desbloquear. Cualquier otro evento operativo (`preflight_audit`, `amber_override_*`, `scan_*`, `adhoc_*`) ocurre siempre con bóveda desbloqueada.

#### 3.3 Catálogo de `event_type` y privacidad de `details_json`
Eventos registrados:
- `disclaimer_accepted` (`info`)
- `preflight_audit` (`info` si verde, `warning` si ámbar/rojo)
- `amber_override_granted` (`warning`)
- `amber_override_revoked` (`info`)
- `amber_override_revoked_escalation` (`critical`)
- `amber_override_expired` (`warning`)
- `amber_override_consumed_single_scan` (`info`)
- `amber_override_denied_policy` (`warning`)
- `scan_started` (`info`)
- `scan_completed` (`info`)
- `scan_partial` (`warning`)
- `scan_failed` (`warning`)
- `scan_cancelled` (`info`)
- `adhoc_query_executed` (`info`)
- `adhoc_query_exported` (`info`)
- `adhoc_blocked_amber` (`warning`)
- `adhoc_blocked_guard` (`warning`)
- `adhoc_blocked_policy` (`warning`)
- `policy_blocked_action` (`warning`)

**Invariante de privacidad en `details_json`:**
- Prohibido guardar contraseñas, API keys, cadenas DSN completas ni datos de filas devueltas por SQL.
- Para `adhoc_query_executed` / `adhoc_query_exported` / `adhoc_blocked_guard`: guardar únicamente `sql_sha256`, `sql_preview` (pasado por `SanitizeSecrets` y truncado a **500 runas**), `row_count`, `duration_ms`, `truncated`, `export_format` (si aplica) y `reason`.

#### 3.4 API Wails y UI del Registro de Auditoría
* `ListSecurityAuditLog(filter SecurityAuditFilter) (SecurityAuditPage, error)` — paginado (`limit` default 50, máx. 200, `offset`), filtros por `server_id`, `event_type`, `severity` y búsqueda de texto en memoria sobre registros descifrados.
* `VerifySecurityAuditLog() (SecurityAuditVerification, error)` — devuelve `{ valid, total_entries, first_broken_seq, detail }`.
* `ExportSecurityAuditLog(format string, filter SecurityAuditFilter) (string, error)` — diálogo nativo de guardado; soporta `csv` (reutilizando `sanitizeCSVFormulaValue` + BOM UTF-8 como en `query_export.go`) y `json` (incluyendo bloque `chain_verification` al inicio del sobre).
* **UI (`SecurityAuditLogModal.vue`):** accesible desde un botón **"Registro de Auditoría"** en la cabecera de `ServersView.vue` (mantiene limpia la barra lateral). Muestra estado de integridad de la cadena SHA-256, filtros por servidor/tipo/severidad/búsqueda, tabla cronológica descendente con detalle JSON colapsable y botones de exportación CSV / JSON.

---

### Pilar 4: Política Empresarial a Nivel Máquina (`internal/policy`)

#### 4.1 Fuentes, precedencia y formato
Nuevo paquete `internal/policy` con interfaz `Provider` inyectable en `Service` (por defecto `NewSystemProvider()`, en tests `NewStaticProvider(p)`):
1. **Registro de Windows (`policy_windows.go`, build tag `windows`):**
   - Lee de solo lectura (`registry.QUERY_VALUE`) en `HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Pergamio\TejonMap`.
   - Tipos admitidos: `REG_DWORD` (`!= 0` → `true`) para flags booleanos, y `REG_SZ` para `organization_name`.
   - Stub seguro en `policy_other.go` (`!windows`) que solo consulta el archivo JSON si existe.
2. **Archivo JSON a nivel máquina:**
   - `%PROGRAMDATA%\Pergamio\TejonMap\policy.json` (ubicado en directorio protegido por administradores en Windows).
3. **Regla de precedencia:**
   - Se carga primero el JSON de `%PROGRAMDATA%` (si existe y es válido; si está malformado, se registra aviso en `tejonmap.log` y se falla de forma conservadora o se reporta error de parseo en `policy_parse_error` sin romper el arranque — **Decisión de diseño:** si un archivo de política corporativa existe pero es JSON inválido, aplicar modo **fail-safe conservador** `block_amber_override = true` y `disable_adhoc_queries = true` exponiendo advertencia visible en `EnterprisePolicy`, para que un archivo corrupto nunca relaje controles).
   - Luego cada valor definido explícitamente en `HKLM\SOFTWARE\Policies\Pergamio\TejonMap` sobrescribe al JSON por campo.
   - TejonMap **nunca** escribe ni crea claves en `HKLM` ni archivos en `%PROGRAMDATA%`.

#### 4.2 Estructura `EnterprisePolicy` y Puntos de Aplicación (Enforcement)

```go
type EnterprisePolicy struct {
	Active               bool   `json:"active"`
	Source               string `json:"source"` // "none" | "registry" | "file" | "registry+file" | "invalid_file_failsafe"
	OrganizationName     string `json:"organization_name,omitempty"`
	BlockAmberOverride   bool   `json:"block_amber_override"`
	DisableAdHocQueries  bool   `json:"disable_adhoc_queries"`
	RequireTicketForAmber bool  `json:"require_ticket_for_amber"`
	RequireTLSStrict     bool   `json:"require_tls_strict"`
	DisableRemoteAI      bool   `json:"disable_remote_ai"`
	EnforceHostRedaction bool   `json:"enforce_host_redaction"`
	Warning              string `json:"warning,omitempty"`
}
```

| Bandera | Dónde se hace cumplir en Backend Go | Cómo se refleja en UI |
| :--- | :--- | :--- |
| `block_amber_override` | `GrantAmberOverride` y `StartScan` (cuando `AuditAmber`). Registra `amber_override_denied_policy`. | Deshabilita botón de excepción ÁMBAR en `ServerCard.vue` con aviso de política TI. |
| `disable_adhoc_queries` | `ExecuteReadOnlyQuery` y `ExportReadOnlyQueryToFile`. (**Decisión de diseño:** se conserva legible la biblioteca de consultas heredadas en modo solo lectura sin destruir datos locales, pero se bloquea toda ejecución y exportación registrando `adhoc_blocked_policy`.) | Deshabilita botón Ejecutar / Exportar en `QueriesView.vue`, `QueryRunnerModal.vue` y acceso rápido en `LogbookAskAIPanel.vue` con banner informativo. |
| `require_ticket_for_amber` | `GrantAmberOverride` exige `ticket_id` y `reason` no vacíos. | Marca campo Ticket como obligatorio en el modal de confirmación ÁMBAR. |
| `require_tls_strict` | `SaveServer`, `TestConnectionDraft`, `TestAndAuditServer`, `StartScan`, `ExecuteReadOnlyQuery`, `ExportReadOnlyQueryToFile` rechazan `tls_mode` ∈ `{"disable","legacy_tls10"}` o `trust_server_cert == true`. **Decisión de diseño:** se permiten tanto `tls_mode: "true"` con `trust_server_cert: false` (TLS cifrado con verificación de certificado para SQL Server 2008 R2–2022 y `sslmode=verify-full` en PostgreSQL) como `tls_mode: "strict"` (TDS 8.0 exclusivo de SQL Server 2022+ / `verify-full` en PostgreSQL), evitando romper conexiones válidas en SQL Server 2012–2019. Registra `policy_blocked_action`. | En `ServerFormModal.vue`, deshabilita las opciones `disable` y `legacy_tls10`, permite elegir entre `true` (TLS verificado) y `strict` (TDS 8.0), fuerza desmarcado y bloqueado `trust_server_cert = false`, y muestra aviso en `ServerCard.vue` si un servidor existente incumple. |
| `disable_remote_ai` | `SaveAIConfig`, `TestAIConnection`, `ListAIModels`, `InferDescriptionsWithAI`, `AskAIAboutCatalog` rechazan cualquier `BaseURL` cuyo host no sea loopback (`localhost`, `127.0.0.1`, `::1`). Registra `policy_blocked_action`. | En `AISettingsModal.vue`, deshabilita presets remotos (`openai`, `gemini`, `anthropic`, `azure`, `openrouter`) permitiendo solo `ollama`/`lmstudio`/`custom` loopback, y muestra banner. |
| `enforce_host_redaction` | `PreviewAIContext`, `SaveAIContextFile`, `BuildManualInferencePrompt`, `InferDescriptionsWithAI`, `AskAIAboutCatalog` fuerzan `RedactHosts = true`; `ExportTeamBundle` fuerza `AnonymizeHosts = true`. | Bloquea activado y en solo lectura el checkbox de anonimización de hosts en `ContextBuilderView.vue`, `LogbookAskAIPanel.vue` y `BundleModal.vue`. |

`GetAppStatus()` expone `enterprise_policy: EnterprisePolicy` en `AppStatus` para que `appStore` cargue y refresque la política activa en toda la UI (incluyendo un badge compacto `"Política TI"` en `SidebarNav.vue` y el detalle completo en `AboutModal.vue`).

Adicionalmente, al implementar se entregarán plantillas listas para administradores Windows en `docs/enterprise-policy.example.json` y `docs/enterprise-policy.example.reg`.

---

## 6. Lo que Queda a Criterio del Constructor

- Nombres de structs auxiliares internos (ej. estructura exacta de entradas de caché en memoria de 60s o paginación interna).
- Disposición visual exacta y copy secundario de `SecurityAuditLogModal.vue` y los banners de política TI, siempre respetando la paleta (`tejon-navy`, `tejon-emerald`, `amber-*`), accesibilidad (`useModalA11y`) y paridad `es`/`en`.
- Organización de los archivos de test Go y Vitest (siempre cubriendo: caché TTL e invalidación de ad-hoc, `AuditAmber` en base destino aunque `DefaultDB` sea verde, `DEADLOCK_PRIORITY LOW`, expiración/consumo `single_scan`/escalación en `StartScan`, bloqueo de `SaveServer`, integridad/corrupción de cadena SHA-256 en `security_audit_log`, exportación CSV con neutralización de fórmulas, precedencia Registry > JSON > fail-safe, y sanitización de overrides en `.tejonmap`).
