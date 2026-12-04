# Bloque 0 — Hardening de Solo Lectura y Gobernanza Empresarial Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cerrar las brechas de auditoría en vivo por base destino y prioridad de deadlock en SQL Server, reemplazar la excepción ÁMBAR permanente por una compuerta de responsabilidad temporal con confirmación tipada, incorporar un registro local de auditoría cifrado y encadenado con SHA-256, e imponer políticas empresariales de solo lectura a nivel máquina (Registro de Windows + JSON en `%PROGRAMDATA%`).

**Architecture:** Endurecimiento por capas en Go (`internal/policy`, `internal/scanner`, `internal/storage`, `internal/app`, `internal/bundle`) respaldado por la migración SQLite `004_security_governance.sql` (`security_audit_log` alojada exclusivamente en `rootStore` y columnas `ro_override_*` cifradas en `servers`), más compuertas e indicadores consistentes en Vue 3 / Pinia con paridad de bindings Wails e i18n `es`/`en`.

**Tech Stack:** Go 1.27+ (`CGO_ENABLED=0`), `modernc.org/sqlite`, `golang.org/x/sys/windows/registry` (ya presente en `go.mod`), `crypto/sha256`, Wails v2, Vue 3, TypeScript, Pinia, Tailwind CSS, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-04-bloque0-hardening-governance-design.md`

---

## Global Constraints

- Cero dependencias nuevas en `go.mod` ni en `frontend/package.json` (`golang.org/x/sys` ya es dependencia directa).
- Operación 100% offline y cero telemetría; nunca persistir contraseñas de BD, API keys de IA ni filas de datos en `security_audit_log`, SQLite ni exportaciones.
- El árbol de trabajo actual contiene cambios sin commitear de `2.1.x`: **NO ejecutar `git commit`, `git tag` ni `git push`** durante la ejecución de las tareas salvo instrucción explícita del usuario.
- Paridad del 100% de claves y placeholders entre `frontend/src/i18n/locales/es.ts` y `en.ts` (`i18n.spec.ts`), y paridad de bindings Wails (`node frontend/scripts/check-wails-bindings.mjs --from-go`).
- Bump SemVer **MINOR** obligatorio (`2.1.1` → `2.2.0`) sincronizado en los 6 archivos validados por `TestDefaultBaseVersionMatchesRootVERSIONFile` (`VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` líneas 3 y 9, `site/version.json`).
- `security_audit_log` reside exclusivamente en `s.rootStore` (`%APPDATA%\TejonMap\tejonmap.db`) registrando `workspace_id` en cada fila.
- Conservar intactos los valores agrupados de `AuditIssue.Code` en los escáneres (`EXCESSIVE_SERVER_ROLE`, `EXCESSIVE_DB_ROLE`, etc.) y comparar huellas canónicas `<Code>|<Message>` para detectar escalación de privilegios.

## Review Focus

1. **Desfase de privilegios en base secundaria o escalación post-auditoría en consultas ad-hoc:** un servidor auditado `green` en `master` ejecuta `ExecuteReadOnlyQuery` o `ExportReadOnlyQueryToFile` apuntando a `ERP_Prod` donde el login es `db_owner` (o adquiere `sysadmin` tras vencer el TTL de 60s o re-auditar) → debe bloquearse con `adhoc_blocked_amber` y nunca cachearse como permitido *(verificado en Task 6)*.
2. **Escalación de privilegios dentro de una misma categoría `AuditIssue.Code`:** cuenta aprobada originalmente con `dbcreator` (`EXCESSIVE_SERVER_ROLE`) o `db_datawriter` (`EXCESSIVE_DB_ROLE`) que asciende a `sysadmin` o `db_owner` antes del siguiente `StartScan` → debe auto-revocar la excepción registrando `amber_override_revoked_escalation` *(verificado en Task 5)*.
3. **Archivo `policy.json` corrupto y manipulación o borrado en `security_audit_log`:** JSON inválido en `%PROGRAMDATA%\Pergamio\TejonMap\policy.json` debe activar el modo conservador *fail-safe* (`block_amber_override=true`, `disable_adhoc_queries=true`, `source="invalid_file_failsafe"`, con `Warning`); alterar o borrar cualquier fila de `security_audit_log` debe hacer que `VerifySecurityAuditChain` devuelva `valid=false` con `first_broken_seq` exacto *(verificado en Tasks 2 y 3)*.
4. **Excepción permanente heredada (`v2.1.x`) y contrabando en paquetes `.tejonmap`:** fila preexistente con `ro_override_allowed=1` y `ro_override_mode=''`, o paquete `.tejonmap` importado con `ro_override_allowed=true`, debe fallar cerrado (inactiva/limpiada) y jamás habilitar escaneos ÁMBAR sin nueva aprobación tipada *(verificado en Tasks 3 y 5)*.
5. **Aceptación de EULA con bóveda bloqueada y supervivencia del Audit Log al eliminar workspace:** aceptar el EULA cuando `passphrase_enabled=true` y `vault_unlocked=false` debe guardar `pending_audit=true` sin fallar y escribir `disclaimer_accepted` al completar `UnlockVault`; eliminar un workspace aislado `ws-<uuid>.db` debe conservar intactas todas sus entradas en `security_audit_log` dentro de `rootStore` *(verificado en Task 4)*.

---

## File Structure

| Archivo | Responsabilidad |
| :--- | :--- |
| `internal/scanner/readonly_guard.go`, `mssql/queries.go` | Permitir `SET DEADLOCK_PRIORITY LOW` en `allowlistedPragmas` y anteponerlo en `sessionGuardrailsPrefix`. |
| `internal/policy/policy.go`, `policy_windows.go`, `policy_other.go` | Cargar políticas de máquina *read-only* (`HKLM\SOFTWARE\Policies\Pergamio\TejonMap` > `%PROGRAMDATA%\Pergamio\TejonMap\policy.json`), modo *fail-safe*, helpers `ValidateStrictTLS` / `IsLoopbackURL`. |
| `docs/enterprise-policy.example.json`, `docs/enterprise-policy.example.reg` | Plantillas de despliegue para administradores Windows (Intune/GPO). |
| `internal/storage/migrations/004_security_governance.sql` | Columnas `ro_override_*` en `servers` + tabla `security_audit_log` e índices. |
| `internal/storage/models.go`, `store.go`, `security_audit.go` | Persistencia cifrada de `ro_override_*`, append/list/verify de cadena SHA-256 en `security_audit_log`. |
| `internal/bundle/payload.go`, `apply.go` | Limpiar `ROOverrideAllowed` y `ROOverride*` al exportar e importar paquetes `.tejonmap`. |
| `internal/app/security_audit.go`, `amber_override.go`, `adhoc_guard.go` | Registro central de auditoría en `rootStore`, ciclo de vida ÁMBAR (`Grant`/`Revoke`/expiración/escalación) y verificación en vivo por base destino con caché TTL 60s. |
| `internal/app/service.go`, `types.go`, `scan_runner.go`, `saved_queries.go`, `query_export.go`, `ai_config.go`, `ai_ask.go`, `context_export.go`, `context_bundle.go`, `workspaces.go`, `messages.go`, `main.go` | Cableado de `policy.Provider`, EULA versionado (`pending_audit`), enforcement en backend, emisión de eventos de auditoría y actualización de bindings. |
| `frontend/src/types/{models,api,mockApi}.ts`, `stores/{app,servers}.ts`, `i18n/locales/{es,en}.ts` | Tipos TS, proxy Wails, mocks, estado de `enterprise_policy`, acciones ÁMBAR y diccionarios `es`/`en`. |
| `frontend/src/components/{SecurityAuditLogModal,ServerCard,DisclaimerModal,AboutModal,SidebarNav,ServerFormModal,QueryRunnerModal,AISettingsModal,BundleModal,LogbookAskAIPanel}.vue`, `views/{ServersView,QueriesView,ContextBuilderView}.vue` | Visor/exportador de auditoría, compuerta ÁMBAR con badge ámbar, aviso EULA Pergamio y candados UI de política empresarial. |

---

### Task 1: SQL Server `SET DEADLOCK_PRIORITY LOW` & `ReadOnlyGuard` Allowlist

**Files:**
- Modify: `internal/scanner/readonly_guard.go:18-22`
- Modify: `internal/scanner/readonly_guard_test.go:81-96`
- Modify: `internal/scanner/mssql/queries.go:3`
- Modify: `internal/scanner/mssql/mssql_test.go:434,897,1009`

**Interfaces:**
- Produces: entrada `"SET DEADLOCK_PRIORITY LOW"` en `allowlistedPragmas` y `sessionGuardrailsPrefix = "SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; "`.

- [ ] **Step 1: Write the failing test**

En `internal/scanner/readonly_guard_test.go`, agregar un caso en `allowed` y otro en `blocked`:
```go
// En blocked:
{"mssql_deadlock_high", "SET DEADLOCK_PRIORITY HIGH; SELECT 1"},
// En allowed:
{"allowlisted_mssql_pragmas_deadlock_low", "SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; SELECT name FROM sys.databases"},
```

- [ ] **Step 2: Run test to verify it fails**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -v ./internal/scanner -run TestValidateReadOnlyQueryBlocksDestructiveSQL`  
Expected: FAIL en `allowed_allowlisted_mssql_pragmas_deadlock_low` con `disallowed multi-statement or pragma`.

- [ ] **Step 3: Implement `SET DEADLOCK_PRIORITY LOW` allowlist & MSSQL prefix**

1. En `internal/scanner/readonly_guard.go`, agregar `"SET DEADLOCK_PRIORITY LOW": {}` a `allowlistedPragmas`.
2. En `internal/scanner/mssql/queries.go`, actualizar `sessionGuardrailsPrefix` a `"SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; "`.
3. En `internal/scanner/mssql/mssql_test.go` (líneas `434`, `897`, `1009`), actualizar `const prefix` para incluir `SET DEADLOCK_PRIORITY LOW; `.

- [ ] **Step 4: Run scanner tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/scanner/...`  
Expected: PASS en `internal/scanner`, `internal/scanner/mssql` y `internal/scanner/postgres`.

---

### Task 2: Machine-Level Enterprise Policy (`internal/policy`) & IT Templates

**Files:**
- Create: `internal/policy/policy.go`
- Create: `internal/policy/policy_windows.go`
- Create: `internal/policy/policy_other.go`
- Create: `internal/policy/policy_test.go`
- Create: `docs/enterprise-policy.example.json`
- Create: `docs/enterprise-policy.example.reg`

**Interfaces:**
- Produces:
  - `type EnterprisePolicy struct` (`Active`, `Source`, `OrganizationName`, `BlockAmberOverride`, `DisableAdHocQueries`, `RequireTicketForAmber`, `RequireTLSStrict`, `DisableRemoteAI`, `EnforceHostRedaction`, `Warning` con tags JSON en `snake_case`)
  - `type RegistryValues struct` (punteros `*bool` por cada flag y `*string` para `OrganizationName`, para distinguir ausente de `false`)
  - `type RegistryReader interface { Read() (RegistryValues, error) }`
  - `type Provider interface { Current() EnterprisePolicy }`
  - `NewSystemProvider() Provider`, `NewStaticProvider(p EnterprisePolicy) Provider`
  - `LoadFromSources(filePath string, regReader RegistryReader) EnterprisePolicy`
  - `ValidateStrictTLS(tlsMode storage.TLSMode, trustCert bool) error`
  - `IsLoopbackURL(rawURL string) bool`

- [ ] **Step 1: Write the failing tests**

Crear `internal/policy/policy_test.go` con pruebas para:
1. `TestLoadFromSourcesEmptyReturnsInactive`: archivo inexistente y `RegistryReader` vacío → `Active == false`, `Source == "none"`.
2. `TestLoadFromSourcesPrecedenceRegistryOverFile`: archivo JSON con `block_amber_override: false, disable_adhoc_queries: true, organization_name: "JSON Org"` + registro mock con `BlockAmberOverride: true, OrganizationName: "Reg Org"` → `Active == true`, `Source == "registry+file"`, `BlockAmberOverride == true`, `DisableAdHocQueries == true`, `OrganizationName == "Reg Org"`.
3. `TestLoadFromSourcesInvalidJSONActivatesFailSafe` *(Review Focus #3)*: archivo JSON malformado `{bad` → `Active == true`, `Source == "invalid_file_failsafe"`, `BlockAmberOverride == true`, `DisableAdHocQueries == true`, `Warning != ""`.
4. `TestValidateStrictTLS`: acepta `("true", false)` y `("strict", false)`; rechaza `("disable", false)`, `("legacy_tls10", false)`, `("true", true)`, `("strict", true)`.
5. `TestIsLoopbackURL`: acepta `http://localhost:11434`, `http://127.0.0.1:1234/v1`, `http://[::1]:11434`; rechaza `https://api.openai.com/v1`, `https://10.0.0.5/v1`, `""`.

- [ ] **Step 2: Run test to verify it fails**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/policy`  
Expected: FAIL (`package tejonmap/internal/policy is not in std` / no existe aún).

- [ ] **Step 3: Implement `internal/policy` and IT example templates**

1. `internal/policy/policy.go`: definir `EnterprisePolicy`, `RegistryValues`, `RegistryReader`, `Provider`, `NewStaticProvider`, `LoadFromSources` (si `filePath` falla al parsear JSON aplica `BlockAmberOverride=true`, `DisableAdHocQueries=true`, `Source="invalid_file_failsafe"` y luego aplica overrides del Registro encima si existen), `ValidateStrictTLS`, `IsLoopbackURL` (parseo URL + `net.ParseIP` `IsLoopback()` / `strings.EqualFold(host, "localhost")`), y `DefaultPolicyFilePath()` (`%PROGRAMDATA%\Pergamio\TejonMap\policy.json`).
2. `internal/policy/policy_windows.go` (`//go:build windows`): `NewSystemProvider()` usando `golang.org/x/sys/windows/registry` con `registry.OpenKey(registry.LOCAL_MACHINE, "SOFTWARE\\Policies\\Pergamio\\TejonMap", registry.QUERY_VALUE)` leyendo `REG_DWORD` y `REG_SZ` únicamente (nunca escribir).
3. `internal/policy/policy_other.go` (`//go:build !windows`): stub seguro de solo lectura que lee únicamente `DefaultPolicyFilePath()`.
4. Crear `docs/enterprise-policy.example.json` y `docs/enterprise-policy.example.reg` documentando todas las claves `HKLM\SOFTWARE\Policies\Pergamio\TejonMap`.

- [ ] **Step 4: Run policy tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 -v ./internal/policy`  
Expected: PASS en todos los tests de `internal/policy`.

---

### Task 3: Migration `004`, Extended `ServerRecord`, `security_audit_log` Chain & Bundle Isolation

**Files:**
- Create: `internal/storage/migrations/004_security_governance.sql`
- Create: `internal/storage/security_audit.go`
- Create: `internal/storage/security_audit_test.go`
- Modify: `internal/storage/models.go:44-67`
- Modify: `internal/storage/store.go:245-330,812-837`
- Modify: `internal/storage/store_test.go`
- Modify: `internal/bundle/payload.go:58-72`
- Modify: `internal/bundle/apply.go` (limpieza explícita de `ROOverride*` al mapear/insertar `ServerRecord`)
- Modify: `internal/bundle/bundle_test.go`

**Interfaces:**
- Produces:
  - En `storage.ServerRecord`: `ROOverrideMode string`, `ROOverrideExpiresAt string`, `ROOverrideReason string`, `ROOverrideTicket string`, `ROOverrideActor string`, `ROOverrideAcceptedAt string`, `ROOverrideAuditCodes string`.
  - Tipos `storage.SecurityAuditRecord`, `storage.SecurityAuditFilter` (`ServerID`, `EventType`, `Severity`, `Search`, `Limit`, `Offset`), `storage.SecurityAuditPage` (`Entries`, `Total`), `storage.SecurityAuditVerification` (`Valid`, `TotalEntries`, `FirstBrokenSeq`, `Detail`).
  - Métodos `(*Store)`: `AppendSecurityAuditEvent(ctx context.Context, rec SecurityAuditRecord) (SecurityAuditRecord, error)`, `ListSecurityAuditEvents(ctx context.Context, filter SecurityAuditFilter) (SecurityAuditPage, error)`, `VerifySecurityAuditChain(ctx context.Context) (SecurityAuditVerification, error)`.

- [ ] **Step 1: Write the failing tests**

1. En `internal/storage/store_test.go`: `TestServerOverrideFieldsEncryptedRoundTrip` verifica que `ROOverrideMode`, `ROOverrideExpiresAt`, `ROOverrideReason`, `ROOverrideTicket`, `ROOverrideActor`, `ROOverrideAcceptedAt`, `ROOverrideAuditCodes` se persisten, que `ro_override_reason`/`ro_override_ticket`/`ro_override_actor` quedan con prefijo `enc:v1:` en SQLite crudo y se descifran al leer con `GetServer`/`ListServers`.
2. Crear `internal/storage/security_audit_test.go` con:
   - `TestSecurityAuditChainAppendAndVerify`: anexa 3 eventos, verifica `seq` 1..3, cifrado `enc:v1:` en columnas sensibles en SQLite crudo y `VerifySecurityAuditChain` → `Valid == true, TotalEntries == 3`.
   - `TestSecurityAuditChainDetectsTamperingAndDeletedRow` *(Review Focus #3)*: (a) `UPDATE` directo en SQLite modificando `summary` → `VerifySecurityAuditChain` devuelve `Valid == false, FirstBrokenSeq == 2`; (b) `DELETE` directo de la fila `seq = 2` → devuelve `Valid == false, FirstBrokenSeq == 2`.
   - `TestSecurityAuditListPaginationAndSearch`: filtra por `ServerID`, `EventType`, `Severity` y `Search` sobre texto descifrado con paginación `Limit`/`Offset`.
3. En `internal/bundle/bundle_test.go`: `TestBundleStripsAMBEROverrideOnExportAndImport` *(Review Focus #4)* exporta un `ServerRecord` con `ROOverrideAllowed: true` y `ROOverrideMode: "7d"`, verifica que el payload desencriptado tiene `ROOverrideAllowed == false` y todos los `ROOverride* == ""`, e importa un paquete forzado manualmente con `ROOverrideAllowed = true` verificando que al persistir queda limpio en `false` / `""`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/storage ./internal/bundle`  
Expected: FAIL de compilación por campos/métodos inexistentes.

- [ ] **Step 3: Implement migration `004`, `store.go`, `security_audit.go`, and bundle stripping**

1. Crear `internal/storage/migrations/004_security_governance.sql` con los `ALTER TABLE servers ADD COLUMN ...` de las 7 columnas `ro_override_*` y el `CREATE TABLE IF NOT EXISTS security_audit_log (...)` + 3 índices definidos en §5.2 y §5.3 de la spec.
2. Actualizar `internal/storage/models.go` y `internal/storage/store.go` (`UpsertServer`, `GetServer`, `ListServers`, `scanServer`) cifrando/descifrando `ROOverrideReason`, `ROOverrideTicket`, `ROOverrideActor`.
3. Crear `internal/storage/security_audit.go` implementando `AppendSecurityAuditEvent` (calculando `nextSeq = lastSeq + 1` y `entry_hash = hex(SHA256(json.Marshal(...)))` sobre valores en claro dentro de `s.withTx`, génesis `0`×64, cifrado AES-256-GCM antes de insertar), `ListSecurityAuditEvents` (clamping `Limit` default 50 máx. 200) y `VerifySecurityAuditChain`. *(Nota: `storage` no importa `scanner` para evitar dependencia circular; la sanitización con `scanner.SanitizeSecrets` ocurre en `internal/app.recordAuditEvent` antes de invocar `AppendSecurityAuditEvent`.)*
4. Limpiar `ROOverrideAllowed = false` y todos los `ROOverride* = ""` en `internal/bundle/payload.go` (`buildSanitizedPayload`) e `internal/bundle/apply.go` al aplicar servidores importados.

- [ ] **Step 4: Run storage & bundle tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/storage ./internal/bundle`  
Expected: PASS completo en `./internal/storage` y `./internal/bundle`.

---

### Task 4: Service Policy Wiring, EULA Versioning (`pending_audit`) & `security_audit_log` Wails API

**Files:**
- Create: `internal/app/security_audit.go`
- Create: `internal/app/governance_test.go`
- Modify: `internal/app/service.go` (`Service` struct, `NewService`, `GetAppStatus`, `AcceptDisclaimer`, `UnlockVault`, `SaveServer`, `TestConnectionDraft`)
- Modify: `internal/app/types.go` (`AppStatus`, nuevas estructuras si hiciera falta)
- Modify: `internal/app/ai_config.go` (`SaveAIConfig`, `TestAIConnection`, `ListAIModels`, `InferDescriptionsWithAI`)
- Modify: `internal/app/ai_ask.go` (`AskAIAboutCatalog`)
- Modify: `internal/app/context_export.go` (`PreviewAIContext`, `SaveAIContextFile`, `BuildManualInferencePrompt`)
- Modify: `internal/app/context_bundle.go` (`exportTeamBundleToPath`)
- Modify: `internal/app/query_export.go` (exportar helper `sanitizeCSVFormulaValue` / reutilizar en `security_audit.go`)
- Modify: `internal/app/messages.go` (mensajes `es`/`en` para errores de política, TLS estricto, IA remota bloqueada y exportación audit log)
- Modify: `main.go` (inyectar `policy.NewSystemProvider()`)

**Interfaces:**
- Consumes: `internal/policy`, `storage.Store` (`AppendSecurityAuditEvent`, `ListSecurityAuditEvents`, `VerifySecurityAuditChain`).
- Produces:
  - `CurrentEULAVersion = "2026-12-pergamio-v1"`
  - `AppStatus.EnterprisePolicy policy.EnterprisePolicy`, `AppStatus.EULAVersion string`
  - `(*Service).SetPolicyProvider(p policy.Provider)`
  - `(*Service).ListSecurityAuditLog(filter storage.SecurityAuditFilter) (storage.SecurityAuditPage, error)`
  - `(*Service).VerifySecurityAuditLog() (storage.SecurityAuditVerification, error)`
  - `(*Service).ExportSecurityAuditLog(format string, filter storage.SecurityAuditFilter) (string, error)`
  - Helper `(*Service).recordAuditEvent(ctx context.Context, eventType, severity, serverID, serverName, dbName, summary string, details map[string]any)` (escribe siempre en `s.rootStore` con `s.activeWorkspaceID()` y actor SO `resolveOSActor()`).

- [ ] **Step 1: Write the failing tests**

Crear `internal/app/governance_test.go` cubriendo:
1. `TestEULAVersioningAndPendingAuditWhileLocked` *(Review Focus #5)*:
   - `app_settings["disclaimer_accepted"]` heredado sin `eula_version` hace que `GetAppStatus().DisclaimerAccepted == false`.
   - Con bóveda protegida por frase maestra y bloqueada (`vault.IsUnlocked() == false`), `AcceptDisclaimer()` responde `nil`, deja `GetAppStatus().DisclaimerAccepted == true`, y al llamar `UnlockVault(pass)` se inserta automáticamente la entrada `disclaimer_accepted` en `security_audit_log` de `rootStore` (verificado luego con `ListSecurityAuditLog`).
2. `TestAuditLogSurvivesWorkspaceDeletion` *(Review Focus #5)*: crea/cambia a un workspace aislado `ws-...`, registra eventos con `recordAuditEvent`, elimina el workspace vía `DeleteWorkspace`, y verifica en `ListSecurityAuditLog` que las entradas de ese `workspace_id` permanecen intactas y con cadena válida en `rootStore`.
3. `TestExportSecurityAuditLogCSVAndJSON` & `TestRecordAuditEventScrubsSecrets`: verifica que `recordAuditEvent` limpia `Password=Secret!` / DSNs vía `scanner.SanitizeSecrets` antes de persistir, y que `ExportSecurityAuditLog` exporta CSV (neutralizando `'=CMD()` vía `sanitizeCSVFormulaValue` y BOM UTF-8) y JSON (`chain_verification.valid == true`).
4. `TestEnterprisePolicyEnforcement`:
   - `RequireTLSStrict`: rechaza `disable`, `legacy_tls10` y `trust_server_cert=true` en `SaveServer` / `TestConnectionDraft`; permite `tls_mode="true"` + `trust_server_cert=false` y `tls_mode="strict"` + `trust_server_cert=false`; registra `policy_blocked_action`.
   - `DisableRemoteAI`: bloquea `https://api.openai.com/v1` en `SaveAIConfig`, `TestAIConnection`, `ListAIModels`, `InferDescriptionsWithAI`, `AskAIAboutCatalog`; permite `http://127.0.0.1:11434`.
   - `EnforceHostRedaction`: fuerza `hosts_anonymized == true` en `PreviewAIContext` / `AskAIAboutCatalog` / `ExportTeamBundle` aunque la request pida `false`.

- [ ] **Step 2: Run test to verify it fails**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/app -run "Test(EULAVersioning|AuditLogSurvives|ExportSecurityAudit|EnterprisePolicy)"`  
Expected: FAIL por símbolos/métodos aún no definidos.

- [ ] **Step 3: Implement policy wiring, EULA pending_audit, and audit API**

1. Crear `internal/app/security_audit.go` con `resolveOSActor()`, `recordAuditEvent` (pasando campos por `scanner.SanitizeSecrets` antes de `s.rootStore.AppendSecurityAuditEvent`), `ListSecurityAuditLog`, `VerifySecurityAuditLog` y `ExportSecurityAuditLog` (`csv` con `sanitizeCSVFormulaValue` / `json` con `chain_verification` y diálogo nativo).
2. Actualizar `internal/app/service.go`, `types.go` y `main.go`: inyectar `policyProvider` (default `policy.NewSystemProvider()`), exponer `enterprise_policy` y `eula_version` en `GetAppStatus`, actualizar `disclaimerSetting` con `EULAVersion` y `PendingAudit` y vaciarlo en `UnlockVault`, aplicar `RequireTLSStrict` en `SaveServer` y `TestConnectionDraft`.
3. Aplicar `DisableRemoteAI` y `EnforceHostRedaction` en `ai_config.go`, `ai_ask.go`, `context_export.go`, `context_bundle.go`, y registrar `policy_blocked_action` al rechazar por política.

- [ ] **Step 4: Run app governance tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/app -run "Test(EULAVersioning|AuditLogSurvives|ExportSecurityAudit|EnterprisePolicy)"`  
Expected: PASS en todos los nuevos tests de `governance_test.go`.

---

### Task 5: AMBER Responsibility Gate (`GrantAmberOverride` / `RevokeAmberOverride`) & Scan Escalation/Expiration

**Files:**
- Create: `internal/app/amber_override.go`
- Create: `internal/app/amber_override_test.go`
- Modify: `internal/app/service.go` (`SaveServer`, `toServerView`, `TestAndAuditServer`)
- Modify: `internal/app/scan_runner.go` (`StartScan`, `runScan`, `finishRun`)
- Modify: `internal/app/types.go` (`GrantAmberOverrideRequest`, campos en `ServerView`)
- Modify: `internal/app/messages.go`
- Modify: `internal/app/locale_version_test.go:161-177` (migrar fixture de `SaveServer{ROOverrideAllowed: true}` a `GrantAmberOverride`)
- Modify: `internal/app/service_test.go:2461-2620` (actualizar tests de override directo para validar el nuevo flujo `GrantAmberOverride` / bloqueo desde `SaveServer`)

**Interfaces:**
- Consumes: `policy.Provider`, `(*Service).recordAuditEvent`, `storage.ServerRecord`.
- Produces:
  - `GrantAmberOverrideRequest` (`ServerID`, `ConfirmServerName`, `DurationMode`, `Reason`, `TicketID`, `ResponsibilityAccepted`)
  - Campos añadidos a `ServerView`: `ROOverrideMode`, `ROOverrideExpiresAt`, `ROOverrideReason`, `ROOverrideTicket`, `ROOverrideActor`, `ROOverrideAcceptedAt`, `ROOverrideAuditCodes []string`, `ROOverrideExpired bool`
  - `(*Service).GrantAmberOverride(req GrantAmberOverrideRequest) (ServerView, error)`
  - `(*Service).RevokeAmberOverride(serverID string) (ServerView, error)`
  - `effectiveROOverrideActive(srv storage.ServerRecord, pol policy.EnterprisePolicy, now time.Time) bool`
  - `extractAmberFingerprints(report scanner.AuditReport) []string` (formato `"<Code>|<Message>"` ordenado y deduplicado)

- [ ] **Step 1: Write the failing tests**

Crear `internal/app/amber_override_test.go` cubriendo:
1. `TestSaveServerCannotDirectlyEnableROOverride`: llamar `SaveServer` con `ROOverrideAllowed: true` no activa la excepción ni en creación ni en actualización; cuando `connectionChanged`, limpia todos los campos `ROOverride*`.
2. `TestLegacyPermanentOverrideFailsClosed` *(Review Focus #4)*: insertar directamente en SQLite un `ServerRecord` con `ro_override_allowed = 1` y `ro_override_mode = ''`; verificar `toServerView` devuelve `ROOverrideAllowed == false, ROOverrideExpired == true` y `StartScan` rechaza el escaneo.
3. `TestGrantAmberOverrideValidationMatrix`: rechaza nombre tipado distinto, `ResponsibilityAccepted == false`, `Reason` < 8 runas, `DurationMode` inválido, servidor en estado `green`/`red`/`none`, falta de `TicketID` cuando `RequireTicketForAmber == true`, y bloqueo con registro `amber_override_denied_policy` cuando `BlockAmberOverride == true`.
4. `TestSingleScanOverrideConsumedAfterScan`: aprobar `single_scan`, completar escaneo → `finishRun` limpia `ROOverride*` y registra `amber_override_consumed_single_scan`; el segundo escaneo vuelve a exigir aprobación (y verifica también consumo si el escaneo falla/se cancela).
5. `TestExpiredOverrideAutoRevokesOnStartScan`: aprobar `24h`, avanzar reloj inyectable `s.now` +25h → `StartScan` revoca campos en SQLite, registra `amber_override_expired` y bloquea.
6. `TestIntraCategoryPrivilegeEscalationRevokesOverride` *(Review Focus #2)*: aprobar servidor con `EXCESSIVE_SERVER_ROLE` (`dbcreator`), luego el escáner en `StartScan` devuelve `EXCESSIVE_SERVER_ROLE` (`sysadmin`) → revoca automáticamente, registra `amber_override_revoked_escalation` y aborta `StartScan`.
7. `TestScanAndAuditLifecycleEventsAndStrictTLS`: `TestAndAuditServer` registra `preflight_audit`; `StartScan` registra `scan_started` y `scan_completed`/`scan_partial`/`scan_failed`/`scan_cancelled`; cuando `RequireTLSStrict` está activo, tanto `TestAndAuditServer` como `StartScan` rechazan servidores con `disable`/`legacy_tls10`/`trust_server_cert=true` y registran `policy_blocked_action`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/app -run "Test(SaveServerCannotDirectly|LegacyPermanentOverride|GrantAmberOverride|SingleScanOverride|ExpiredOverride|IntraCategoryPrivilege|ScanAndAuditLifecycle)"`  
Expected: FAIL porque `GrantAmberOverride` / `RevokeAmberOverride` aún no existen.

- [ ] **Step 3: Implement `amber_override.go`, `scan_runner.go` lifecycle, and migrate existing tests**

1. Crear `internal/app/amber_override.go` con `GrantAmberOverride`, `RevokeAmberOverride`, `clearServerROOverrideFields`, `effectiveROOverrideActive`, `extractAmberFingerprints`, `detectAmberEscalation`.
2. Actualizar `internal/app/service.go` (`SaveServer` ignora activación directa y limpia `ROOverride*` en `connectionChanged`; `toServerView` evalúa vigencia real y `ROOverrideExpired`; `TestAndAuditServer` aplica `RequireTLSStrict` y registra `preflight_audit`).
3. Actualizar `internal/app/scan_runner.go` (`StartScan` aplica `RequireTLSStrict`, verifica política `BlockAmberOverride`, expiración y escalación tras `TestAndAuditServer`; registra `scan_started` y en `finishRun` consume `single_scan` registrando `amber_override_consumed_single_scan` además de `scan_completed`/`scan_partial`/`scan_failed`/`scan_cancelled`).
4. Migrar `internal/app/locale_version_test.go` y `internal/app/service_test.go` donde simulaban override por `SaveServer` para usar `GrantAmberOverride` (o verificar explícitamente que `SaveServer` no lo activa).

- [ ] **Step 4: Run full `internal/app` tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/app`  
Expected: PASS completo en `./internal/app`.

---

### Task 6: Live Target-DB Pre-Flight Verification for Ad-Hoc Queries & Streaming Exports

**Files:**
- Create: `internal/app/adhoc_guard.go`
- Create: `internal/app/adhoc_guard_test.go`
- Modify: `internal/app/service.go` (inicializar mapa caché y `now`, invalidar en `SaveServer`/`TestAndAuditServer`/`DeleteServer`/`LockVault`)
- Modify: `internal/app/saved_queries.go` (`ExecuteReadOnlyQuery`)
- Modify: `internal/app/query_export.go` (`ExportReadOnlyQueryToFile`)
- Modify: `internal/app/workspaces.go` (invalidar caché en `SwitchWorkspace`)
- Modify: `internal/app/messages.go`

**Interfaces:**
- Consumes: `policy.Provider`, `(*Service).recordAuditEvent`, `scanner.EngineScanner.TestAndAudit`.
- Produces:
  - `(*Service).verifyAdHocTargetReadOnly(ctx context.Context, srv storage.ServerRecord, cfg scanner.ServerConfig, eng scanner.EngineScanner, targetDB string) (scanner.AuditReport, error)`
  - `(*Service).invalidateAdHocAuditCache(serverID string)` (vacía si `serverID == ""`).

- [ ] **Step 1: Write the failing tests**

Crear `internal/app/adhoc_guard_test.go` cubriendo:
1. `TestAdHocBlocksSecondaryAmberDatabaseWhenServerGreen` *(Review Focus #1)*: servidor auditado `green` en `master`, pero al llamar `ExecuteReadOnlyQuery` y `ExportReadOnlyQueryToFile` contra `dbName="ERP_Prod"` el escáner mock devuelve `AuditAmber` → ambas operaciones fallan citando `ERP_Prod`, nunca ejecutan SQL de consulta y registran `adhoc_blocked_amber`.
2. `TestAdHocAuditCacheTTLAndInvalidation` *(Review Focus #1)*: dos ejecuciones seguidas en `t=0s` y `t=30s` sobre base `green` solo invocan `TestAndAudit` una vez; en `t=61s` vuelve a invocar `TestAndAudit`; tras `SaveServer` / `TestAndAuditServer` / `LockVault` / `SwitchWorkspace` se invalida al instante; si devuelve `AuditAmber`, una segunda llamada inmediata vuelve a verificar y bloquear (nunca cachea `AuditAmber`).
3. `TestAdHocAllowsAuditRedOnTargetDB`: si `targetDB` devuelve `AuditRed` (sin permisos de escritura), permite ejecutar `ExecuteReadOnlyQuery`.
4. `TestAdHocPolicyAndAuditTrail`: verifica `DisableAdHocQueries` → `adhoc_blocked_policy`; `RequireTLSStrict` → `policy_blocked_action`; `ValidateReadOnlyQueryForEngine` bloqueado → `adhoc_blocked_guard`; ejecución exitosa → `adhoc_query_executed` (`sql_sha256`, `sql_preview <= 500` runas sanitizado, `row_count`, `duration_ms`, **cero valores de filas**); export exitoso → `adhoc_query_exported`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/app -run "TestAdHoc"`  
Expected: FAIL por ausencia de `verifyAdHocTargetReadOnly`.

- [ ] **Step 3: Implement `adhoc_guard.go` and wire into `saved_queries.go` & `query_export.go`**

1. Crear `internal/app/adhoc_guard.go`:
   - Caché protegida por mutex `adHocCacheMu` con clave `(workspaceID, serverID, normalizedTargetDB, host, port, username, authMode)`, TTL 60s vía `s.currentTime()`.
   - Orden exacto de `verifyAdHocTargetReadOnly`: `policy.DisableAdHocQueries` → `policy.RequireTLSStrict` → `requireAdHocQueryAllowed(srv)` → lookup caché → `eng.TestAndAudit(auditCtx, targetCfg)` con `targetCfg.DefaultDB = targetDB` → si `AuditAmber`, registrar `adhoc_blocked_amber` y rechazar; si `Green`/`Red`, guardar en caché.
   - Helper `buildSQLAuditDetails(sqlText string, extra map[string]any) map[string]any` (SHA-256 + `sql_preview` truncado a 500 runas tras `SanitizeSecrets`).
2. Integrar `verifyAdHocTargetReadOnly` y registro de eventos (`adhoc_query_executed`, `adhoc_query_exported`, `adhoc_blocked_guard`) en `saved_queries.go` y `query_export.go`, e invalidar caché en `service.go` (`SaveServer`, `TestAndAuditServer`, `DeleteServer`, `LockVault`) y `workspaces.go` (`SwitchWorkspace`).

- [ ] **Step 4: Run full `internal/app` tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/app`  
Expected: PASS completo en `./internal/app`.

---

### Task 7: Frontend Contracts, AMBER Responsibility UI, EULA Notice & `SecurityAuditLogModal.vue`

**Files:**
- Create: `frontend/src/components/SecurityAuditLogModal.vue`
- Create: `frontend/src/components/SecurityAuditLogModal.spec.ts`
- Modify: `frontend/src/types/models.ts`
- Modify: `frontend/src/types/api.ts`
- Modify: `frontend/src/types/mockApi.ts`
- Modify: `frontend/src/stores/app.ts`
- Modify: `frontend/src/stores/servers.ts`
- Modify: `frontend/src/stores/servers.spec.ts`
- Modify: `frontend/src/i18n/locales/es.ts`, `frontend/src/i18n/locales/en.ts`
- Modify: `frontend/src/components/ServerCard.vue`, `frontend/src/views/ServersView.vue`, `frontend/src/views/ServersView.spec.ts`
- Modify: `frontend/src/components/DisclaimerModal.vue`, `frontend/src/components/AboutModal.vue`, `frontend/src/components/SidebarNav.vue`, `frontend/src/App.spec.ts`

**Interfaces:**
- Consumes: bindings Go `GrantAmberOverride`, `RevokeAmberOverride`, `ListSecurityAuditLog`, `VerifySecurityAuditLog`, `ExportSecurityAuditLog` y `AppStatus.enterprise_policy`.
- Produces:
  - TS interfaces en `models.ts`: `EnterprisePolicy`, `AmberDurationMode`, `GrantAmberOverrideRequest`, `SecurityAuditRecord`, `SecurityAuditFilter`, `SecurityAuditPage`, `SecurityAuditVerification`.
  - Métodos en `WailsServiceProxy` y `TejonApi`: `grantAmberOverride`, `revokeAmberOverride`, `listSecurityAuditLog`, `verifySecurityAuditLog`, `exportSecurityAuditLog`.
  - Store helpers: `appStore.enterprisePolicy`, `serversStore.grantAmberOverride`, `serversStore.revokeAmberOverride`.

- [ ] **Step 1: Write the failing frontend tests**

1. Actualizar `frontend/src/views/ServersView.spec.ts` y `frontend/src/stores/servers.spec.ts`:
   - Cuando un servidor tiene excepción ÁMBAR activa, `ServerCard` NO renderiza clases verdes (`bg-emerald-*`) en el badge de excepción, muestra badge ÁMBAR (`Solo catálogo · Excepción temporal`), operador, ticket, expiración, leyenda de responsabilidad + ad-hoc bloqueadas, y botón `Revocar excepción` llamando a `revokeAmberOverride`.
   - El modal ÁMBAR exige escribir exactamente `srv.name`, marcar checkbox de responsabilidad, `reason >= 8` caracteres, incluye botón para copiar script `tejonmap_ro`, preselecciona `single_scan`, exige `ticket_id` cuando `require_ticket_for_amber` está activo, y llama a `grantAmberOverride`.
   - Cuando `block_amber_override` está activo, el control de excepción queda deshabilitado con aviso de política TI.
2. Crear `frontend/src/components/SecurityAuditLogModal.spec.ts`:
   - Carga entradas vía `listSecurityAuditLog` y cadena vía `verifySecurityAuditLog`, muestra badge válido vs cadena comprometida (`first_broken_seq`), aplica filtros (evento/severidad/búsqueda) y dispara `exportSecurityAuditLog('csv' | 'json', ...)`.
3. Actualizar `frontend/src/App.spec.ts`:
   - Verifica el aviso EULA comercial de Pergamio en `DisclaimerModal.vue`, badge `"Política TI"` en `SidebarNav.vue` y bloque de política activa en `AboutModal.vue` cuando `enterprise_policy.active === true`.

- [ ] **Step 2: Run frontend tests to verify they fail**

Run: `npm.cmd --prefix frontend test`  
Expected: FAIL en las nuevas aserciones.

- [ ] **Step 3: Implement TS contracts, stores, i18n, and Vue components**

1. Actualizar `models.ts` (marcando los nuevos campos en `AppStatus` y `ServerView` como opcionales `?:` en TS para mantener compatibilidad con fixtures parciales de tests existentes sin romper `vue-tsc`), `api.ts` (incluyendo `WailsServiceProxy`), `mockApi.ts` (poblando los nuevos campos por defecto), `stores/app.ts` (`enterprisePolicy` computed) y `stores/servers.ts` (`grantAmberOverride` / `revokeAmberOverride`).
2. Agregar todas las claves nuevas en `es.ts` y `en.ts` manteniendo paridad exacta.
3. Actualizar `ServerCard.vue`, `ServersView.vue` (modal ÁMBAR + botón `"Registro de Auditoría"`), `DisclaimerModal.vue`, `SidebarNav.vue`, `AboutModal.vue`, y crear `SecurityAuditLogModal.vue` usando `useModalA11y`.

- [ ] **Step 4: Verify bindings parity, lint, and frontend tests pass**

Run:
- `node frontend/scripts/check-wails-bindings.mjs --from-go` → `OK: Verified ... Wails Service bindings (Go source).`
- `npm.cmd --prefix frontend run lint` → exit 0
- `npm.cmd --prefix frontend test` → PASS en todos los archivos incluyendo `i18n.spec.ts` y `SecurityAuditLogModal.spec.ts`.

---

### Task 8: Frontend Enterprise Policy Controls, SemVer Bump (`2.2.0`) & Full Verification

**Files:**
- Modify: `frontend/src/components/ServerFormModal.vue`
- Modify: `frontend/src/views/QueriesView.vue`
- Modify: `frontend/src/components/QueryRunnerModal.vue`
- Modify: `frontend/src/components/AISettingsModal.vue`
- Modify: `frontend/src/views/ContextBuilderView.vue`
- Modify: `frontend/src/components/BundleModal.vue`
- Modify: `frontend/src/components/LogbookAskAIPanel.vue`
- Modify: `frontend/src/i18n/locales/{es,en}.ts` (si falta alguna etiqueta de banner TI)
- Modify: `frontend/src/components/AISettingsModal.spec.ts`, `BundleModal.spec.ts`, `QueriesView.spec.ts`, `ContextBuilderView.spec.ts`, `LogbookView.spec.ts`, `ServersView.spec.ts`
- Modify (SemVer `2.2.0`): `VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` (líneas 3 y 9), `site/version.json`

**Interfaces:**
- Consumes: `appStore.enterprisePolicy` (`require_tls_strict`, `disable_adhoc_queries`, `disable_remote_ai`, `enforce_host_redaction`) de Task 7.

- [ ] **Step 1: Write the failing frontend policy tests**

Agregar pruebas Vitest en los specs correspondientes verificando:
1. `ServerFormModal` con `require_tls_strict: true`: deshabilita `disable` y `legacy_tls10` en el selector TLS, mantiene seleccionables `true` y `strict`, y fuerza `trust_server_cert = false` deshabilitado (e impide guardar si un servidor existente incumple).
2. `QueriesView`, `QueryRunnerModal` y `LogbookAskAIPanel` con `disable_adhoc_queries: true`: muestran consultas guardadas en solo lectura pero deshabilitan ejecutar/exportar con banner de política TI.
3. `AISettingsModal` con `disable_remote_ai: true`: deshabilita presets remotos (`openai`, `gemini`, `anthropic`, `azure`, `openrouter`), permitiendo solo loopback (`ollama`, `lmstudio`, `custom` local) con banner informativo.
4. `ContextBuilderView`, `BundleModal` y `LogbookAskAIPanel` con `enforce_host_redaction: true`: fuerzan los checkboxes de anonimización de hosts a `checked = true` y `disabled = true`.

- [ ] **Step 2: Run frontend tests to verify they fail**

Run: `npm.cmd --prefix frontend test`  
Expected: FAIL en los nuevos casos de política TI.

- [ ] **Step 3: Implement UI policy locks & synchronize SemVer `2.2.0`**

1. Implementar restricciones y banners de política en `ServerFormModal.vue`, `QueriesView.vue`, `QueryRunnerModal.vue`, `AISettingsModal.vue`, `ContextBuilderView.vue`, `BundleModal.vue` y `LogbookAskAIPanel.vue` (reutilizando un badge/banner consistente).
2. Sincronizar versión MINOR `2.2.0` en `VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` (solo línea 3 y línea 9) y `site/version.json`.

- [ ] **Step 4: Run complete backend, frontend, binding, and site verification suite**

Run every command below and confirm all pass with exit code `0`:
1. `$env:CGO_ENABLED="0"; go vet -buildvcs=false . ./internal/...`
2. `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 . ./internal/...`
3. `npm.cmd --prefix frontend run lint`
4. `npm.cmd --prefix frontend run build`
5. `npm.cmd --prefix frontend test`
6. `node frontend/scripts/check-wails-bindings.mjs --from-go`
7. `node scripts/validate-site.mjs`
