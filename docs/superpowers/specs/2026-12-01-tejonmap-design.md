# Diseño de Arquitectura y Producto: TejonMap

**Fecha:** 2026-12-01  
**Estado:** Borrador para aprobación  
**Logo:** `docs/assets/tejonmap-logo.jpg`

---

## 1. Propósito y Contexto

**TejonMap** nace para resolver un problema operativo concreto: un líder de proyecto cuyo equipo fue reducido y ahora debe involucrarse directamente en desarrollo y operación sobre un entorno heredado, con poca o nula documentación, que mezcla múltiples servidores **SQL Server** y **PostgreSQL**.

El objetivo central de trabajo es:
1. Conectarse de forma **segura y estrictamente de solo lectura** a servidores desconocidos para inventariar su estructura completa (servidores, bases de datos, esquemas, tablas, columnas, llaves primarias/foráneas, vistas, procedimientos almacenados/funciones/triggers, usuarios/roles/permisos, Linked Servers / FDW / `dblink` y una foto puntual de sesiones activas).
2. Guardar ese inventario en una **caché local offline en SQLite**, evitando volver a consultar producción durante el análisis diario.
3. Visualizar la topología, dependencias cruzadas (mismo motor y heterogéneas) y accesos en **diagramas interactivos**.
4. Seleccionar fragmentos específicos del mapa (por ejemplo, 3 tablas + 2 SPs + el Linked Server que tocan) y exportarlos en un formato limpio, compacto y sin datos de negocio para entregárselos a una **IA** y acelerar la creación de consultas o el análisis de impacto.

**Identidad visual:** basada en `docs/assets/tejonmap-logo.jpg`, con paleta principal azul pizarra oscuro (`#1E2B3C`), verde esmeralda (`#0FA968`) y superficies claras de alto contraste para lectura prolongada de diagramas y definiciones SQL.

---

## 2. Objetivos, No-Objetivos y Anti-Objetivos

### Objetivos (v1)
- Descubrimiento **cero riesgo** en solo lectura para SQL Server y PostgreSQL.
- **Detección automática e inventario de versión y edición exacta** de cada motor SQL Server y PostgreSQL (útil para levantamiento de obsolescencia/migración), adaptando las consultas de catálogo a motores nuevos y legacy.
- Auditoría previa de permisos (*Pre-Flight Audit*) antes de escanear, con generador automático de scripts SQL de permisos mínimos de solo lectura.
- **Seguridad local de la aplicación:** cifrado en reposo de metadatos sensibles en SQLite, cero telemetría o salidas a internet, higiene de logs/portapapeles y aviso de exención de responsabilidad (*AS-IS*) en el primer uso.
- Soporte objetivo v1 enfocado en **Windows 10/11** sobre conectividad directa o VPN corporativa.
- Inventario local persistente y consultable 100% offline en SQLite.
- Diagramas interactivos en 3 niveles de zoom con Vue Flow, incluyendo Linked Servers, FDW/`dblink`, referencias detectadas en código y puentes de aplicaciones activas.
- Explorador de estructura y matriz bidireccional de accesos (*¿a qué accede el usuario X?* / *¿quién accede al objeto Y?*).
- **Documentación y contexto de negocio en 3 capas:** extracción automática de descripciones nativas (`MS_Description` / `pg_description`), restricciones `CHECK` y `ENUM`; notas de negocio editables (`annotations`) persistentes entre re-escaneos; y ciclo asistido por IA (pegado manual de JSON o proveedor API opcional BYOK — incluyendo Ollama local — deshabilitado por defecto).
- **Exportación e importación versionada entre desarrolladores (`TejonMap Knowledge Bundle`):** paquetes `.tejonbundle.json` (con cifrado opcional por frase de paso) con hash `content_sha256` y guardias anti-duplicado (`no_changes`) y anti-downgrade (`downgrade_blocked`) para compartir inventario y anotaciones en equipo sin incluir credenciales.
- Constructor de Contexto para IA con estimador de tokens, opción de anonimización de hosts/IPs y presets guardados.
- Arquitectura modular por interfaz común de motor (`EngineScanner`) lista para incorporar MySQL, MariaDB y Oracle sin reescribir la UI ni el esquema SQLite.

### No-Objetivos (v1)
- No es un cliente SQL general para administrar, modificar o escribir datos/DDL (el módulo posterior de **Consultas RO** permite únicamente guardar y ejecutar consultas `SELECT` / `WITH` / `SHOW` de solo lectura bajo compuerta de auditoría VERDE o ROJA — bloqueada en ÁMBAR o sin auditar — filtro léxico por dialecto `ReadOnlyGuard`, transacción `READ ONLY` o con `ROLLBACK` forzado, tope de filas y cero persistencia de datos en SQLite, paquetes o contexto IA).
- No incluye demonio de monitoreo continuo por días/semanas en segundo plano (la v1 toma fotografías puntuales de sesiones bajo demanda; la recolección programada queda para Fase 2).
- No es un editor visual DDL / diseñador ER para modificar tablas o generar migraciones.
- No tiene backend en la nube, cuentas de usuario remotas ni sincronización multiusuario en v1.
- No realiza muestreo automático ni previsualización de filas de datos de negocio.
- Túneles SSH (*jumpbox*), certificados TLS de cliente en PostgreSQL (`sslcert`/`sslkey`) y empaquetado para macOS/Linux (diferidos a Fase 2).

### Anti-Objetivos (Condiciones de Fallo Crítico)
- **NUNCA** ejecutar `INSERT`, `UPDATE`, `DELETE`, `TRUNCATE`, `MERGE` ni comandos DDL (`CREATE`, `ALTER`, `DROP`, `GRANT`, etc.) en las bases de datos destino.
- **NUNCA** provocar bloqueos (*locks*) ni saturar CPU/I/O de servidores productivos durante el escaneo.
- **NUNCA** almacenar contraseñas en texto plano dentro de SQLite ni incluir credenciales o filas de negocio en exportaciones, contexto para IA o archivos de log.

---

## 3. Arquitectura de Seguridad "Solo Lectura"

La seguridad operativa es la prioridad número uno de TejonMap:

### 3.1 Superficie de Solo Lectura y Cortafuegos por Capas (`ReadOnlyGuard`)
Para el **inventario automático de catálogo** no se envían consultas escritas por el usuario; todas son plantillas SQL fijas. Para la **biblioteca opcional de Consultas RO** (añadida sobre el diseño inicial), el código escrito por el usuario pasa obligatoriamente por una compuerta de auditoría sin permisos de escritura (`VERDE` o `ROJO`, bloqueando servidores sin auditar y `ÁMBAR` incluso con excepción de catálogo activa) y se valida antes de llegar al driver. **TejonMap impone un esquema de defensa en profundidad en 4 capas**:

1. **Superficie Go de catálogo sin `Exec` (`ReadOnlyDB`):** el envoltorio `WrapReadOnlyDB` en `internal/scanner` expone únicamente `QueryContext`, `QueryRowContext` y `Close` — no existe método `Exec` ni `ExecContext` en los escáneres ni ejecutores de solo lectura.
2. **Cortafuegos léxico SQL por dialecto de mejor esfuerzo (`ValidateReadOnlyQueryForEngine`):** toda sentencia pasa antes de tocar el driver por un analizador léxico que elimina comentarios (`--`, `/* */`) y neutraliza literales (`'...'`, `$$...$$`, identificadores `[...]` y `"..."`), rechaza múltiples sentencias apiladas (`;`), exige que la sentencia principal empiece por `SELECT`, `WITH` o `SHOW`, bloquea en **ambos motores** las operaciones destructivas comunes y además bloquea palabras clave/funciones específicas del dialecto (por ejemplo `OPENROWSET`/`OPENDATASOURCE`/`XP_*` en MSSQL y `pg_terminate_backend`/`pg_read_file`/`set_config` en PostgreSQL). Es un filtro léxico de mejor esfuerzo; la defensa real frente al motor proviene de la cuenta de privilegios mínimos y la transacción.
3. **Bloqueo en sesión del motor:** las plantillas de catálogo y consultas RO en PostgreSQL corren dentro de transacciones `READ ONLY` (`BeginTx` con `AccessMode: pgx.ReadOnly`, `default_transaction_read_only=on`, `READ_ONLY` drenado); en SQL Server las consultas ad-hoc RO se ejecutan dentro de una transacción con `ROLLBACK` forzado en defer, `ApplicationIntent=ReadOnly` y `READ UNCOMMITTED`.
4. **Compuerta de pruebas + indicador visual permanente:** pruebas unitarias obligatorias verifican que el 100% de las plantillas de catálogo pasan `ValidateReadOnlyQuery` y que toda sentencia destructiva es bloqueada antes de llegar al driver; la barra lateral muestra en todo momento el escudo `"Escudo Solo Lectura: ACTIVO"`.

### 3.2 Auditoría Previa de Permisos (*Pre-Flight Audit*)
Antes de lanzar cualquier escaneo de catálogo, TejonMap evalúa los permisos efectivos de la credencial **consultando exclusivamente vistas de privilegios del motor** (jamás intentando escribir o borrar para "probar"):

- **SQL Server:**
  - Roles de servidor: `IS_SRVROLEMEMBER` para `sysadmin`, `serveradmin`, `dbcreator`, `securityadmin`, `bulkadmin`.
  - Roles por base accesible: `IS_MEMBER` para `db_owner`, `db_datawriter`, `db_ddladmin`, `db_securityadmin`.
  - Permisos efectivos en base: `fn_my_permissions(NULL, 'DATABASE')` buscando privilegios de escritura/DDL (`INSERT`, `UPDATE`, `DELETE`, `ALTER`, `CONTROL`, `TAKE OWNERSHIP`).
  - Capacidad de lectura de metadatos: comprobación de `VIEW ANY DEFINITION` y `VIEW SERVER STATE`.
- **PostgreSQL:**
  - Atributos de rol: `pg_roles` (`rolsuper`, `rolcreatedb`, `rolcreaterole`, `rolbypassrls`).
  - Capacidad de observabilidad: `pg_has_role(current_user, 'pg_monitor', 'MEMBER')`.
  - Privilegios de escritura en esquemas de usuario (excluyendo `pg_catalog` e `information_schema`): revisión en `information_schema.role_table_grants` y `has_schema_privilege` buscando `INSERT`, `UPDATE`, `DELETE`, `TRUNCATE`, `CREATE`.

**Los 3 estados de la Auditoría Previa:**
1. **Verde (Solo lectura verificado):** Sin privilegios de escritura ni administración, y con visibilidad suficiente de metadatos. El escaneo procede directamente.
2. **Ámbar (Permisos elevados detectados):** **Bloquea el escaneo por defecto.** Muestra el detalle exacto de los roles/permisos riesgosos detectados y genera un script SQL mínimo listo para copiar y pedir/crear una cuenta segura:
   - *SQL Server:* `CREATE LOGIN ...; GRANT VIEW ANY DEFINITION TO ...; GRANT VIEW SERVER STATE TO ...;` (y `CONNECT ANY DATABASE` si aplica en SQL 2014+).
   - *PostgreSQL:* `CREATE ROLE ... WITH LOGIN PASSWORD '...'; GRANT pg_monitor TO ...;` (más `GRANT USAGE ON SCHEMA ...` y `REVOKE CREATE ON SCHEMA public FROM PUBLIC` en PG ≤ 14 si aplica).
   - Para entornos legacy donde TI no puede crear el usuario de inmediato, ofrece una casilla de autorización explícita por servidor: *"Ejecutar únicamente las consultas fijas de catálogo en modo lectura"*.
3. **Rojo / Parcial (Permisos de metadatos insuficientes):** Indica exactamente qué bloques quedarán incompletos (por ejemplo, cuerpos de SPs o sesiones activas) y qué `GRANT` puntual falta, permitiendo ejecutar un escaneo parcial de lo que sí es accesible.

**Alcance por base de datos y precedencia de estados *(Decisión propuesta)*:**
- **En `TestAndAudit` (modal de conexión):** audita permisos de nivel servidor y de la base por defecto (`default_db`) para responder en pocos segundos sin recorrer 40+ bases sincrónicamente.
- **Durante `ScanDatabase`:** antes de leer objetos de cada base adicional, verifica sus permisos de escritura a nivel base (`db_owner`, `db_datawriter`, `fn_my_permissions` / `role_table_grants`). Si detecta permisos elevados en esa base sin autorización explícita (`ro_override_allowed`), la omite y la reporta en estado `Ámbar` dentro de `scan_runs.warnings_json`.
- **Precedencia:** si una cuenta combina permisos elevados de escritura y falta de permisos de metadatos, **Ámbar prevalece sobre Rojo/Parcial** (la seguridad de bloqueo va primero).
- **PostgreSQL ≤ 14 (`PUBLIC` sobre esquema `public`):** el permiso por defecto `CREATE` otorgado al pseudo-rol `PUBLIC` sobre `public` en PG ≤ 14 no bloqueará cuentas de solo lectura como falso positivo Ámbar; se mostrará como advertencia informativa recomendando `REVOKE CREATE ON SCHEMA public FROM PUBLIC;` en el script de endurecimiento.

### 3.3 Guardrails de Sesión y Protección de Carga en Producción
- **PostgreSQL (`pgx/v5`):**
  - Fuerza a nivel de parámetros de conexión/sesión: `default_transaction_read_only=on`, `statement_timeout=15000` (15s), `lock_timeout=2000` (2s) y `application_name=TejonMap_RO`.
  - Toda lectura corre dentro de transacciones `READ ONLY`.
- **SQL Server (`go-mssqldb`):**
  - Parámetros de cadena de conexión: `ApplicationIntent=ReadOnly`, `app name=TejonMap_RO`.
  - Al inicio de cada conexión/lote: `SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000;`.
  - Cada consulta de catálogo en Go usa `context.WithTimeout` de 15 segundos.
- **Control de concurrencia y cancelación:**
  - Límite estricto de `SetMaxOpenConns(2)` por servidor destino.
  - Recorrido secuencial de bases de datos (sin bombardeo paralelo de 50 bases simultáneas), con pausa breve opcional entre bases cuando el servidor supera 30 bases de datos.
  - Botón **Cancelar escaneo** inmediato en la UI conectado al `context.CancelFunc` raíz del trabajo.

### 3.4 Gestión Segura de Credenciales y Sanitización de Secretos
- Las contraseñas de conexión de TejonMap se guardan exclusivamente en el gestor nativo de credenciales del sistema operativo (**Windows Credential Manager** vía `zalando/go-keyring`), indexadas por el UUID del servidor.
- La base SQLite local **nunca** guarda contraseñas ni cadenas de conexión con secretos.
- Toggle opcional por servidor: *"No guardar contraseña (solicitar en cada escaneo)"*.
- **Sanitización en código/metadatos extraídos *(Decisión propuesta)*:** antes de guardar en SQLite opciones FDW, `sysjobsteps` o cuerpos de rutinas/vistas, el escáner enmascara (`***REDACTED***`) pares explícitos de secretos en cadenas de conexión embebidas (`password=...`, `pwd=...`, `secret=...` en `OPENROWSET`, `dblink`, `pg_user_mappings`). En el Constructor de Contexto para IA, activar la opción de anonimización reemplaza nombres de servidores, hosts, IPs y logins tanto en los encabezados/nodos como en IPs y cadenas de conexión coincidentes dentro del SQL exportado.

### 3.5 Seguridad de la Aplicación Local y Protección de Datos Sensibles
Dado que el inventario almacenado revela topología interna, IPs, cuentas, permisos y lógica de procedimientos almacenados, la aplicación protege el entorno local en cuatro capas:

- **Cifrado en reposo (AES-256-GCM, cero CGO):**
  - En el primer inicio se genera una clave maestra aleatoria de 256 bits (DEK) sellada con **Windows DPAPI** (`CryptProtectData`, vinculada al usuario de Windows actual) y respaldada en Windows Credential Manager — con opción de protegerla adicionalmente mediante una **Contraseña Maestra / PIN de desbloqueo** (derivada con Argon2id) para equipos compartidos o laptops en viaje.
  - Se cifran con AES-256-GCM antes de persistir en SQLite los campos sensibles: `servers.host`, `servers.username`, `servers.last_audit_json`, `routines.definition`, `external_links.target_raw`, `external_links.target_host`, `external_links.metadata_json`, referencias crudas de `code_references` y `session_snapshots` (`client_host`, `client_ip`, `login_name`).
  - La búsqueda sobre cuerpos de SPs se ejecuta en memoria sobre los registros descifrados mientras la app está abierta, manteniendo `modernc.org/sqlite` puro Go sin CGO/SQLCipher y sin texto plano sensible en disco.
- **Cero telemetría y aislamiento de red (con API BYOK estrictamente opcional):**
  - TejonMap no realiza telemetría, analíticas ni comprobaciones automáticas en internet. Por defecto, las únicas conexiones salientes son hacia los servidores de base de datos configurados.
  - Si el usuario habilita explícitamente un proveedor de IA opcional (*Bring Your Own Key* o **Ollama local** `http://localhost:11434/v1`), la API key se guarda solo en Windows Credential Manager (nunca en SQLite ni bundles) y el envío ocurre únicamente bajo acción explícita del usuario tras revisar el resumen previo de privacidad (`0 filas de datos · 0 contraseñas · Anonimización: ON/OFF`).
- **Higiene de archivos, logs y portapapeles:**
  - La carpeta `%APPDATA%\TejonMap\` se crea con permisos restringidos al usuario de Windows actual.
  - Los logs de diagnóstico jamás registran contraseñas, cadenas de conexión, cuerpos SQL ni direcciones IP.
  - Antes de copiar contexto para IA, el Constructor muestra un resumen previo de privacidad (`0 filas de datos · 0 contraseñas · Anonimización: ON/OFF`) y ofrece limpieza automática del portapapeles (opcional, por ejemplo tras 60 segundos).
- **Exención de responsabilidad en la app (*First-Run Disclaimer*):**
  - En el primer arranque (y accesible desde *Acerca de*), la app muestra un aviso claro indicando que se entrega tal cual (*AS-IS*), que el usuario es responsable de contar con autorización y cumplir políticas internas, y que se recomienda operar con cuentas de solo lectura; la fecha de aceptación se registra localmente en `app_settings`.

---

## 4. Enfoques Evaluados y Elección Tecnológica

Se evaluaron tres alternativas de arquitectura para la aplicación local:

| Enfoque | Descripción | Ventajas | Desventajas / Tradeoffs |
| :--- | :--- | :--- | :--- |
| **1. App Web Local en binario único (Go + Vue 3 + SQLite)** | Servidor HTTP local en `127.0.0.1` con Vue embebido (`go:embed`) abierto en el navegador. | Compilación muy rápida, soporte nativo de múltiples pestañas del navegador, fácil ejecución desde un *jumpbox*. | No se siente como ventana de escritorio nativa independiente. |
| **2. App de Escritorio Nativa con Wails v2 (Go + Vue 3 + SQLite) — ELEGIDA** | Ventana nativa de escritorio (WebView2 en Windows) controlada por backend Go, frontend Vue 3 y SQLite puro en Go. | UX nativa (ícono propio, diálogos nativos de guardado) **+** driver oficial de Microsoft para SQL Server (`go-mssqldb` con SSPI/Windows Auth e instancias nombradas), `pgx` para Postgres y cero CGO con `modernc.org/sqlite`. | Requiere CLI de Wails v2 y WebView2 (ya presente en Windows 10/11); una sola ventana principal en lugar de pestañas de navegador. |
| **3. App de Escritorio Nativa con Tauri v2 (Rust + Vue 3 + SQLite)** | Ventana nativa con backend en Rust (`tiberius` para MSSQL, `tokio-postgres`, `rusqlite`). | Binario muy liviano y ecosistema moderno en Rust. | El soporte de Rust para SQL Server corporativo legacy (`tiberius` comunitario frente a Windows Auth/SSPI, instancias nombradas y TLS antiguo) añade fricción y mayor tiempo de desarrollo para una sola persona. |

**Decisión:** **Opción 2 — Wails v2 (Go + Vue 3 + SQLite puro Go)**, elegida por combinar experiencia nativa de escritorio con máxima confiabilidad en drivers de bases empresariales.

---

## 5. Arquitectura del Sistema y Extensibilidad Multimotor

### 5.1 Capas del Sistema

```text
+-------------------------------------------------------------------+
| Frontend (Vue 3 + TypeScript + Pinia + Tailwind + Vue Flow)       |
|  - Servidores & Auditoría RO   - Mapa Interactivo (3 niveles)     |
|  - Explorador Estructura/Accesos - Constructor de Contexto IA     |
+---------------------------------+---------------------------------+
                                  | Wails Bindings & Events
+---------------------------------v---------------------------------+
| internal/app (Orquestación, Jobs de escaneo, Eventos progreso)    |
+-------+-------------------------+-------------------------+-------+
        |                         |                         |
+-------v--------+      +---------v--------+      +---------v--------+
| internal/      |      | internal/        |      | internal/        |
| scanner        |      | analyzer         |      | exporter         |
| - EngineScanner|      | - StripComments  |      | - Markdown/DDL   |
| - Registry     |      | - RefParser      |      | - Mermaid / JSON |
| - mssql        |      | - LinkResolver   |      | - TokenEstimator |
| - postgres     |      | - SessionBridge  |      | - Redactor       |
| - (mysql/ora)  |      +---------+--------+      +------------------+
+-------+--------+                |
        |                         |
+-------v-------------------------v--------+      +------------------+
| internal/storage (modernc.org/sqlite)    |      | internal/secrets |
| %APPDATA%\TejonMap\tejonmap.db (WAL)     |      | OS Keyring       |
+------------------------------------------+      +------------------+
```

### 5.2 Contrato Común de Escáner (`EngineScanner`)
Para desacoplar por completo la interfaz, el almacenamiento y el analizador de grafos respecto a cada motor de base de datos, cada motor implementa la interfaz `EngineScanner`:

- `EngineType() EngineKind`
- `TestAndAudit(ctx, ServerConfig) (AuditReport, error)` — el primer paso siempre es **detectar la versión y edición exacta del motor** (`@@VERSION` + `SERVERPROPERTY('ProductVersion')` + `SERVERPROPERTY('Edition')` en SQL Server; `SHOW server_version` + `SHOW server_version_num` en PostgreSQL) para seleccionar automáticamente el perfil de consultas compatible y registrar la versión en el inventario.
- `GenerateReadOnlyScript(ServerConfig, AuditReport) string`
- `ListDatabases(ctx, ServerConfig) ([]DatabaseInfo, error)`
- `ScanServerMeta(ctx, ServerConfig) (ServerMeta, error)` — principals de servidor, Linked Servers / FDW globales, Jobs y snapshot de sesiones activas.
- `ScanDatabase(ctx, ServerConfig, dbName string) (DatabaseSnapshot, error)` — esquemas, objetos, columnas, FKs, rutinas, roles/permisos de base y links a nivel de base.

**Implementaciones v1:**
- `internal/scanner/mssql` usando `github.com/microsoft/go-mssqldb`
- `internal/scanner/postgres` usando `github.com/jackc/pgx/v5`

**Extensibilidad futura (MySQL, MariaDB, Oracle):**
Al existir `EngineScanner` y un esquema SQLite normalizado independiente del motor, agregar nuevos motores requiere únicamente registrar un nuevo paquete en el registro de escáneres, sin tocar el modelo de SQLite, el motor de grafos ni el exportador de IA:
- **MySQL y MariaDB (`internal/scanner/mysql`):** driver `go-sql-driver/mysql`. Lectura de `information_schema` (`TABLES`, `COLUMNS`, `KEY_COLUMN_USAGE`, `ROUTINES`, `VIEWS`), `mysql.user` / `information_schema.USER_PRIVILEGES`, conexiones `FEDERATED` (`mysql.servers`) y `information_schema.PROCESSLIST` para sesiones activas. *(Requiere verificar diferencias menores en privilegios/roles entre MySQL 8 y MariaDB).*
- **Oracle (`internal/scanner/oracle`):** driver `sijms/go-ora` (100% Go puro, **sin necesidad de instalar Oracle Instant Client** en el equipo del usuario). Lectura de `ALL_TABLES` / `ALL_TAB_COLUMNS` / `ALL_CONSTRAINTS`, `ALL_SOURCE` para PL/SQL, `ALL_DB_LINKS` para enlaces entre instancias Oracle y `V$SESSION` (si cuenta con `SELECT_CATALOG_ROLE` / `SELECT ON V_$SESSION`) para sesiones activas.

*(Decisión propuesta para SQLite)*: La base SQLite por defecto se guardará en `%APPDATA%\TejonMap\tejonmap.db` en modo `WAL`, con soporte posterior para abrir o cambiar de archivo `.db` si se quieren separar clientes/entornos.

---

## 6. Modelo de Datos Normalizado en SQLite

Las migraciones SQL viven embebidas en Go y producen el siguiente esquema normalizado:

- **`servers`**: `id` (UUID), `name`, `engine` (`mssql` | `postgres` | futuro `mysql` | `mariadb` | `oracle`), `engine_version`, `engine_major_version`, `engine_edition`, `host` (cifrado AES-GCM), `port`, `instance_name`, `default_db`, `auth_mode` (`sql` | `windows_sspi` | `windows_ntlm` | `pg_password`), `username` (cifrado AES-GCM), `tls_mode`, `trust_server_cert`, `save_password`, `ro_override_allowed`, `last_audit_status`, `last_audit_json` (cifrado AES-GCM), `last_scanned_at`.
- **`scan_runs`**: `id`, `server_id`, `started_at`, `finished_at`, `status` (`running` | `completed` | `partial` | `cancelled` | `failed`), `stats_json`, `warnings_json`, `error_message`.
- **`databases`**: `id`, `server_id`, `name`, `state`, `accessible`, `owner`, `collation`, `size_mb`, `metadata_json`, `last_seen_at`.
- **`db_objects`**: `id`, `database_id`, `schema_name`, `name`, `object_type` (`table` | `view` | `matview` | `foreign_table` | `partitioned_table` | `synonym`), `parent_object_id` (nullable, para particiones), `row_estimate`, `description`, `is_encrypted`, `metadata_json`, `content_hash`, `last_seen_at`.
- **`columns`**: `id`, `object_id`, `ordinal_pos`, `name`, `data_type`, `is_nullable`, `is_pk`, `default_expr`, `description`, `check_or_enum_values`.
- **`foreign_keys`**: `id`, `database_id`, `constraint_name`, `src_object_id`, `src_column`, `dst_object_id`, `dst_column`.
- **`routines`**: `id`, `database_id`, `schema_name`, `name`, `routine_type` (`procedure` | `function` | `trigger`), `signature`, `description`, `definition`, `is_encrypted`, `content_hash`, `last_seen_at`.
- **`principals`**: `id`, `server_id`, `database_id` (nullable para nivel servidor), `name`, `principal_type` (`login` | `user` | `role`), `is_superuser_or_sysadmin`, `is_disabled`, `metadata_json`.
- **`principal_memberships`**: `id`, `server_id`, `database_id` (nullable), `member_principal_id`, `role_principal_id`.
- **`permissions`**: `id`, `server_id`, `database_id` (nullable), `principal_id`, `scope_type`, `object_name`, `permission_name`, `state` (`GRANT` | `DENY` | `GRANT_WITH_GRANT`).
- **`external_links`**: `id`, `source_server_id`, `source_database_id` (nullable), `link_type` (`linked_server` | `fdw` | `dblink` | `synonym` | `job_step`), `name`, `provider`, `target_raw`, `target_host`, `target_db`, `resolved_server_id` (nullable), `resolved_database_id` (nullable), `metadata_json`.
- **`code_references`**: `id`, `source_database_id`, `source_routine_or_object_name`, `source_type`, `target_server_raw`, `target_db_raw`, `target_schema_raw`, `target_object_raw`, `ref_kind` (`4part` | `3part` | `openquery` | `openrowset` | `dblink` | `synonym`), `resolved_server_id` (nullable), `resolved_database_id` (nullable).
- **`session_snapshots`**: `id`, `scan_run_id`, `server_id`, `captured_at`, `database_name`, `login_name`, `client_host`, `client_ip`, `app_name`, `session_count`.
- **`manual_links`**: `id`, `external_link_id` (nullable), `source_server_id`, `target_server_id`, `target_database_id` (nullable), `label`, `notes`.
- **`context_presets`**: `id`, `name`, `description`, `selection_json`, `format`, `redact_hosts`, `created_at`, `updated_at`.
- **`annotations`**: `id`, `target_kind` (`server` | `database` | `object` | `column` | `routine`), `target_key` (identificador canónico estable por servidor/BD/esquema/objeto/columna), `notes` (cifrado AES-GCM), `source` (`human` | `ai_draft` | `ai_verified`), `revision` (entero incremental), `updated_at`.
- **`bundle_imports`**: `id`, `bundle_id`, `content_sha256`, `exported_at`, `exported_by`, `imported_at`, `summary_json` — historial de paquetes intercambiados entre desarrolladores para evitar re-importaciones idénticas o downgrades.
- **`app_settings`**: `key` (PK), `value_json`, `updated_at` — preferencias locales de privacidad, aceptación del disclaimer *AS-IS*, bloqueo por PIN/contraseña maestra y configuración opcional de proveedor IA (sin API key).

**Política de limpieza en re-escaneo:** al completarse exitosamente un `scan_run` completo de una base o servidor, los registros previos de esa unidad se reemplazan dentro de una transacción atómica en SQLite (preservando `annotations`, `manual_links`, `context_presets` y `bundle_imports`), manteniendo el historial de ejecuciones en `scan_runs` y actualizando `last_seen_at`. Si el escaneo es cancelado o falla a mitad, no se borran los metadatos válidos anteriores de las bases no completadas.

---

## 7. Matriz de Casos Borde y Entornos Reales

### 7.1 SQL Server (compatibilidad adaptativa 2008 R2 / v10.50 hasta 2022+)
- **Detección de versión y perfiles adaptativos:** parseo seguro de `SERVERPROPERTY('ProductVersion')` (sin depender solo de `ProductMajorVersion`, ausente en 2008 R2 y 2012 RTM). Los scripts RO generados omiten `CONNECT ANY DATABASE` en versiones `< 12` (anteriores a SQL Server 2014) y las consultas de catálogo evitan DMVs o funciones introducidas en 2016+.
- **Instancias nombradas y puertos dinámicos:** soporte nativo para `SERVIDOR\INSTANCIA` (SQL Server Browser UDP 1434) y puerto explícito `SERVIDOR,1433`.
- **Autenticación por VPN / dominio:** SQL Authentication, Windows Authentication de la sesión actual (`windows_sspi`) y NTLM con credenciales explícitas `DOMINIO\usuario` + contraseña (`windows_ntlm`) para equipos conectados por VPN fuera del dominio.
- **TLS antiguo / certificados autofirmados:** opciones configurables de encriptación (`disable` | `true` | `strict` | `legacy_tls10` opt-in para instancias antiguas tras VPN, mostrando una insignia visible en la UI cuando esté activo) y `TrustServerCertificate`.
- **Bases inaccesibles o fuera de línea:** si `state_desc != 'ONLINE'` o `HAS_DBACCESS(name) = 0`, se registra la base con `accessible = false` y su estado (`OFFLINE`, `RESTORING`, `SUSPECT`, `NO_ACCESS`), sin abortar el escaneo del servidor.
- **Objetos encriptados (`WITH ENCRYPTION`):** cuando `sys.sql_modules.definition` llega como `NULL`, se marca `is_encrypted = true` y se muestra claramente en UI y en el exportador IA (*"Definición encriptada en origen"*).
- **Acceso denegado a `msdb`:** la lectura de `msdb.dbo.sysjobsteps` corre aislada; si el usuario no tiene permisos en `msdb`, se registra una advertencia en `scan_runs.warnings_json` y el resto del escaneo continúa.
- **Réplicas Always On:** el uso de `ApplicationIntent=ReadOnly` permite dirigir la lectura al secundario legible cuando el listener AG está configurado así.

### 7.2 PostgreSQL (compatibilidad adaptativa 9.5 hasta 17+)
- **Ramificación automática por versión (`server_version_num`):**
  - Si `< 100000` (PG 9.x): omite comprobación y script de `pg_monitor` (introducido en PG 10), advirtiendo que `pg_stat_activity` solo mostrará sesiones propias salvo superusuario, y omite la consulta de particionamiento declarativo `relkind = 'p'`.
  - Si `< 150000` (PG ≤ 14): aplica el manejo informativo para el permiso por defecto `CREATE` de `PUBLIC` sobre el esquema `public`.
- **Iteración por base de datos:** en Postgres las tablas/esquemas viven aislados por base; tras listar `pg_database`, el escáner omite `datistemplate = true` y `datallowconn = false`, verifica `has_database_privilege(datname, 'CONNECT')` y abre conexión temporal por cada base accesible.
- **Exclusión de ruido del sistema:** se omiten `pg_catalog`, `information_schema`, `pg_toast*` y esquemas internos de extensiones salvo que contengan objetos relevantes.
- **Tablas particionadas, vistas materializadas y foreign tables:** las particiones hijas (`pg_inherits`) se asocian mediante `parent_object_id` a su tabla padre (`relkind = 'p'`) para colapsarlas en el diagrama y no duplicar decenas de nodos mensuales/anuales.
- **Visibilidad de `pg_stat_activity`:** sin rol `pg_monitor` o superusuario, Postgres oculta el detalle de sesiones de otros usuarios; la auditoría previa avisa de esta limitación y la UI señala que la foto de sesiones es parcial.
- **Limpieza de secretos en FDW:** antes de guardar `pg_foreign_server` / `pg_user_mappings` en SQLite, el escáner filtra cualquier clave sensible (`password`, `pwd`, `secret`, `token`).

### 7.3 Enlaces Cruzados (Mismo Motor y Heterogéneos) y Análisis Estático
- **SQL Server → SQL Server:** detectado vía `sys.servers` (`is_linked = 1`), `sys.synonyms` y referencias de 4 partes (`Servidor.BD.esquema.Objeto`).
- **SQL Server → PostgreSQL / MySQL / Oracle (vía Linked Server / ODBC):** detectado en `sys.servers` (`MSDASQL`, `PGNP`, `OraOLEDB`, etc.) y llamadas `OPENQUERY` / `OPENROWSET`. Cuando el Linked Server apunta a un **DSN ODBC de Windows**, `sys.servers` solo expone el nombre del DSN y no la IP destino; en ese caso el analizador crea un **Nodo Externo sin asociar** (estilo punteado) que el usuario puede vincular manualmente al servidor Postgres correspondiente desde la UI (`manual_links`).
- **PostgreSQL → PostgreSQL / SQL Server:** detectado en `pg_foreign_server` (`postgres_fdw`, `tds_fdw`, `odbc_fdw`), `pg_foreign_table` y llamadas `dblink(...)` dentro de `pg_proc`.
- **Limpieza previa al parseo SQL:** antes de aplicar expresiones regulares para detectar nombres de 3 o 4 partes, `OPENQUERY`, `OPENROWSET` o `dblink`, `internal/analyzer` elimina comentarios de línea (`-- ...`) y de bloque (`/* ... */`) respetando literales de texto, evitando falsos positivos por código comentado antiguo.
- **Trazabilidad de origen (*Provenance*) en cada arista:** toda conexión dibujada en el mapa lleva una etiqueta clara de origen: `catálogo confirmado`, `detectado en código`, `sesión activa` o `enlace manual`.
- **Puentes de aplicaciones activas (*Session Bridge*):** al capturar `session_snapshots` de varios servidores, el correlacionador agrupa por `(client_host/client_ip, app_name)` para detectar aplicaciones, scripts o ETLs que se conectan simultáneamente a un SQL Server y a un PostgreSQL aunque no exista Linked Server ni FDW entre ambos.

### 7.4 Legibilidad de Diagramas a Escala
Para evitar diagramas ilegibles en servidores con cientos de tablas, el mapa usa **3 niveles de zoom progresivos**:
- **Nivel 1 — Topología de Servidores y Puentes:** Servidores, sus bases principales agrupadas, Linked Servers / FDW / `dblink`, nodos externos sin asociar y puentes opcionales de aplicaciones activas.
- **Nivel 2 — Dependencias y Accesos de Base de Datos:** Al hacer doble clic en una base, muestra referencias cruzadas entre bases/esquemas, SPs con dependencias externas y usuarios/roles con acceso a esa base.
- **Nivel 3 — Diagrama ER Focalizado:** Nunca carga 400 tablas de golpe; el usuario selecciona una o varias tablas clave y el lienzo dibuja únicamente esas tablas más sus vecinos directos a **1 salto de Foreign Key** (expandible bajo demanda).

---

## 8. Flujos de Usuario y Pantallas Principales

La interfaz se organiza en una barra lateral izquierda fija con la marca **TejonMap** y **4 vistas principales**:

1. **Servidores & Seguridad**
   - Lista de servidores registrados con motor, estado de último escaneo y semáforo de auditoría RO (`Verde` / `Ámbar` / `Rojo`).
   - Modal de alta/edición con prueba de conexión + Auditoría Previa inmediata.
   - Panel de script SQL mínimo de solo lectura copiable cuando hay permisos elevados o insuficientes, y casilla de autorización explícita de modo catálogo cuando sea necesario.
   - Barra de progreso en tiempo real por base de datos, botón de cancelación inmediata y panel de advertencias (`warnings`).

2. **Mapa Interactivo (Vue Flow + Layout Automático)**
   - Selector de los 3 niveles de visualización.
   - Barra de filtros: por motor, por tipo de evidencia (`catálogo`, `código`, `sesión activa`, `manual`), mostrar/ocultar puentes de aplicaciones y mostrar/ocultar nodos sin asociar.
   - Inspector lateral al hacer clic en un nodo o arista (detalle técnico, SPs implicados, sesiones capturadas).
   - Acción directa *"Vincular nodo externo"* para asociar un Linked Server ODBC DSN a un servidor real del inventario.

3. **Explorador de Estructura, Accesos y Anotaciones de Negocio**
   - Buscador instantáneo offline (sobre SQLite) por tabla, columna, vista, SP, sinónimo, usuario o nota de negocio.
   - Visor de código fuente de SPs/funciones/vistas con resaltado de referencias externas detectadas.
   - **Panel de contexto de negocio:** muestra descripciones nativas del motor (`MS_Description`/`pg_description`), valores `CHECK`/`ENUM` y notas editables por servidor/aplicación, base de datos, tabla, columna o SP (incluyendo **reglas condicionales o valores derivados de otras columnas/tablas mediante SPs o triggers**), con insignia `[borrador IA]` cuando provienen de inferencia hasta que el desarrollador las valide, más importador rápido pegando JSON.
   - **Rastreo de SPs y triggers que tocan una tabla/columna:** muestra qué procedimientos almacenados o triggers leen o escriben (`READ` / `WRITE`) esa tabla o columna, marcando aquellos con lógica condicional (`CASE WHEN`, `IF`, `UPDATE ... SET ... FROM`) para entender de dónde salen sus valores sin leer datos reales.
   - **Doble lente de permisos:**
     - *"¿A qué accede el usuario/rol X?"* (membresías heredadas + permisos efectivos).
     - *"¿Quién accede a la base/tabla Y?"* (logins, usuarios, roles y nivel de permiso).

4. **Constructor de Contexto para IA & Colaboración en Equipo**
   - Canasta lateral donde se agregan elementos desde el Explorador o el Mapa (servidores, bases, tablas, SPs, enlaces externos y permisos), incluyendo automáticamente las anotaciones de negocio y restricciones `CHECK`/`ENUM` en la salida.
   - Botón inteligente **"Agregar tablas relacionadas por FK (1 salto)"** y botón **"Agregar SPs/triggers que tocan estas tablas"** para incluir automáticamente la lógica de negocio condicional (reglas entre columnas y tablas vía SPs) antes de pedir una consulta o inferir significados con la IA.
   - **Estimador de tamaño:** contador en tiempo real de caracteres y tokens estimados (heurística `~caracteres / 4`, etiquetada explícitamente como aproximación).
   - **Toggle de privacidad:** anonimizar nombres de servidores, IPs reales y nombres de logins antes de copiar o enviar.
   - **Formatos de salida:** Markdown compacto / Pseudo-DDL optimizado para LLMs (por defecto), diagrama Mermaid o JSON estructurado.
   - Botones de **Copiar al portapapeles** (con limpieza opcional a 60s), **Guardar archivo `.md`**, **Inferir descripciones con IA** (solo si el usuario configuró un proveedor API opcional estilo OpenAI / Ollama) y gestión de **Presets guardados** (ej. *"Módulo Facturación"*, *"Cruce ERP-Postgres"*).
   - **Paquetes de Conocimiento Versionados (`.tejonbundle.json`):** exportación/importación entre desarrolladores con cifrado opcional por frase de paso, hash `content_sha256` y comparativa previa obligatoria que bloquea re-importaciones idénticas (`no_changes`) y downgrades de versiones más antiguas (`downgrade_blocked`).

---

## 9. Estrategia de Licenciamiento y Monetización Futura

Para que TejonMap pueda adoptarse gratis hoy (generando confianza en DBAs y equipos técnicos) pero conserve una ruta clara para monetizar si toma tracción:

| Modelo | Cómo funciona | Ventajas para TejonMap | Riesgos / Cuidados |
| :--- | :--- | :--- | :--- |
| **Opción A — Open-Core (Core Apache 2.0 + Edición Pro comercial)** | El núcleo local (SQL Server, Postgres, auditoría RO, mapa básico, exportador IA) es open-source bajo Apache 2.0. Las funciones avanzadas de empresa se venden en una edición comercial/Pro. | Máxima confianza de DBAs (pueden auditar las queries RO), adopción rápida en empresas y modelo probado (similar a DBeaver/n8n). | Alguien podría copiar el core si no se define bien la frontera Free vs Pro. |
| **Opción B — Source-Available (FSL-1.1-MIT — *Functional Source License*)** | El código es visible para auditoría y uso interno gratuito (incluso dentro de empresas), pero prohíbe a terceros venderlo como producto/SaaS competidor; tras 2 años cada versión pasa a MIT. | Permite que cualquier DBA revise las consultas de seguridad y use la app gratis en su trabajo, protegiendo al autor contra competidores directos mientras prepara la monetización. | No es OSI "Open Source" estricta, aunque es muy aceptada en herramientas dev modernas (ej. Sentry/Codecov). |
| **Opción C — Freemium Propietario (Binario gratuito + Licencia Pro)** | Binario cerrado gratuito para uso individual y funciones de pago para equipos/empresas. | Control total del código desde el día 1. | Menor confianza inicial en equipos de DBA que quieren inspeccionar qué ejecuta la herramienta contra producción. |

**Recomendación práctica y protección de responsabilidad:**
- **Licencia recomendada:** si el código será público en GitHub para ganar confianza de DBAs y adopción en empresas, usar **FSL-1.1-MIT** (protección frente a competidores y paso a MIT a los 2 años) u **Open-Core (Apache 2.0 + edición Pro comercial)** reservando para **TejonMap Pro** funciones corporativas avanzadas (conectores Oracle/SAP/DB2, monitoreo continuo con alertas de cambios, reportes ejecutivos de auditoría y sincronización cifrada en equipo).
- **Exención de responsabilidad (*AS-IS*):** tanto **FSL-1.1-MIT** como **Apache 2.0** incluyen cláusulas estándar explícitas de software entregado **"TAL CUAL" (*AS-IS*), sin garantías y con limitación de responsabilidad** frente a daños o reclamos derivados del uso. Para reforzar esa cobertura se aplican **3 capas prácticas**:
  1. Archivo `LICENSE` estándar (**FSL-1.1-MIT** o **Apache 2.0**).
  2. Advertencia explícita de uso bajo propio riesgo y buenas prácticas de solo lectura en `README.md`.
  3. **Modal obligatorio de aceptación *AS-IS* en el primer arranque** dentro de la app (registrado en `app_settings`).
- **Nota legal operativa:** registrar/mantener la marca **TejonMap** y exigir un CLA (*Contributor License Agreement*) si más adelante se aceptan contribuciones externas. Cuando exista monetización comercial/Pro hacia empresas, conviene formalizar un EULA / Términos de Servicio revisados por un abogado. *(La elección legal definitiva entre FSL y Apache 2.0 se toma antes de publicar el repositorio; no bloquea el desarrollo de la v1).*

---

## 10. Decisiones Delegadas al Implementador

Quedan a criterio del implementador durante la fase de planificación e implementación:
- Selección exacta de utilidades/componentes de UI sobre Tailwind CSS y personalización visual de nodos en `@vue-flow/core` y su motor de auto-layout (`@dagrejs/dagre` o `elkjs`).
- Estructura concreta de migraciones SQLite embebidas y helpers internos de acceso a datos.
- Generación del ícono de aplicación `.ico`/PNG multi-resolución para Wails a partir de `docs/assets/tejonmap-logo.jpg`.
- Detalle del arnés de pruebas unitarias (mocks SQL / SQLite en memoria) y pruebas de integración opcionales contra contenedores Docker de SQL Server y PostgreSQL.

---

## 11. Decisiones Cerradas de Alcance v1

1. **Detección automática y soporte adaptativo legacy:** `TestAndAudit` detecta e inventaría la versión y edición exacta de cada motor; las consultas y scripts RO se adaptan automáticamente desde **SQL Server 2008 R2+ (v10.50+)** (con soporte opt-in `legacy_tls10`) y **PostgreSQL 9.5+**.
2. **Sistema operativo objetivo v1:** **Windows 10/11** únicamente (WebView2, DPAPI, Windows Credential Manager, SSPI/NTLM, `.ico`). Soporte macOS/Linux diferido a Fase 2.
3. **Conectividad y autenticación v1:** acceso TCP/VPN directo usando usuario/contraseña de motor, Windows SSPI (sesión actual) o NTLM con credenciales explícitas (`DOMINIO\usuario`). Túneles SSH y certificados TLS de cliente en PostgreSQL quedan fuera de v1.
4. **Seguridad local de datos sensibles:** cifrado en reposo **AES-256-GCM** con clave sellada por **Windows DPAPI** (y PIN/contraseña maestra opcional), cero telemetría, API de IA estrictamente opcional bajo configuración explícita (incluyendo Ollama local), logs sin datos sensibles y limpieza opcional del portapapeles.
5. **Contexto de negocio y colaboración en equipo:** extracción de descripciones nativas + `CHECK`/`ENUM`, notas persistentes (`annotations`) entre re-escaneos e intercambio entre desarrolladores mediante paquetes `.tejonbundle.json` versionados con bloqueo de duplicados sin cambios y anti-downgrade.
6. **Licenciamiento, responsabilidad y ejecución:** modelo **FSL-1.1-MIT** u **Open-Core (Apache 2.0 + Pro)** respaldado por cláusulas *AS-IS* en `LICENSE`, `README.md` y aceptación explícita en el primer arranque; implementación en modo **Subagent-driven**.
