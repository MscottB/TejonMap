# Novedades / Release Notes

## v2.40.7

### Español
- **Novedades siempre visibles al actualizar:** cuando GitHub limita temporalmente las consultas de la API, el diálogo de actualización ahora extrae automáticamente las novedades y la fecha de publicación desde la página oficial de la versión, limpia el formato Markdown para una lectura clara y también muestra las novedades de la versión actual.
- **Errores reales de descarga visibles en Windows:** los cortes de red en Windows ya no se ocultan como si fueran una cancelación del usuario.
- **Favoritos con más de 50 elementos:** las carpetas muestran siempre todas las carpetas, sus conteos y sus pesos totales reales antes de expandir filas.
- **Explorador y Reportes más rápidos:** ordenar y filtrar catálogos grandes (10.000+ tablas) es mucho más fluido, y Reportes reutiliza los datos cargados mientras no cambie el catálogo ni se modifique una opción que afecte la vista previa.
- **Avisos de error y totales claros:** las acciones de copiar al portapapeles avisan claramente si fallan, Historial & Cambios descarta respuestas tardías y muestra errores al cargar servidores, y el buscador de Cascada SQL muestra el total real de coincidencias y permite expandir más de 12 resultados.

### English
- **Release notes always visible when updating:** when GitHub temporarily rate-limits API requests, the update dialog now extracts the release notes and publication date from the official release page, formats inline Markdown cleanly as plain text, and also displays release notes for the current version.
- **Real download errors surfaced on Windows:** Windows network drops are no longer swallowed as user-cancelled downloads.
- **Accurate bookmark folders above 50 items:** all folders stay visible with their true item counts and total sizes before expanding rows.
- **Faster Explorer and Reports:** sorting and filtering large catalogs (10,000+ tables) is noticeably smoother, and Reports reuses cached catalog data until a write occurs or a preview-affecting option changes.
- **Clear error notices and search totals:** clipboard copy actions report errors explicitly when copying fails, History & Changes discards stale responses and surfaces server-loading errors, and the SQL Cascade root search displays real match counts and lets you expand past 12 results.

## v2.40.6

### Español
- **Escrituras reales en SQL Server tras `SET NOCOUNT ON`:** las sentencias `UPDATE`, `INSERT`, `DELETE` o `MERGE` escritas sin punto y coma después de `SET NOCOUNT ON` (o `SET XACT_ABORT ON`) ahora se detectan correctamente como escritura en el linaje, la cascada SQL y el rastreo de columnas.
- **Análisis más preciso en PostgreSQL:** el contenido de funciones y procedimientos PL/pgSQL (`$function$` / `$$`) se analiza correctamente sin ignorar sus sentencias internas ni cruzar alias entre sentencias; el texto dentro de cadenas ya no inventa lecturas o escrituras; y las tablas entre comillas con mayúsculas (`"Orders"`) se distinguen con exactitud de sus homónimas en minúsculas (`orders`).
- **Mejor clasificación de sentencias SQL complejas:** se reconocen como escritura los CTEs actualizables (`WITH c AS (...) UPDATE/DELETE`), los bloques `MERGE ... WHEN MATCHED THEN UPDATE SET`, los `UPDATE` con sugerencias de tabla (`WITH (ROWLOCK, UPDLOCK)`), los destinos de `SELECT ... INTO` y `OUTPUT ... INTO`, las asignaciones cualificadas en `UPDATE ... JOIN` de MySQL, las comillas escapadas con barra invertida en MySQL/MariaDB (`'it\'s'`), los nombres con tildes o `ñ`, y las llamadas a la función `REPLACE(...)` dejan de cortar la sentencia; además, `INSERT ... VALUES` seguido de `SELECT` sin punto y coma se analiza como dos sentencias separadas.

### English
- **Accurate SQL Server writes after `SET NOCOUNT ON`:** `UPDATE`, `INSERT`, `DELETE`, and `MERGE` statements written without a semicolon after `SET NOCOUNT ON` (or `SET XACT_ABORT ON`) are now properly classified as writes in lineage, SQL Cascade, and column tracing.
- **More accurate PostgreSQL analysis:** PL/pgSQL function and procedure bodies (`$function$` / `$$`) are unwrapped and analyzed statement by statement so aliases do not bleed across statements; SQL inside string literals no longer invents reads or writes; and double-quoted mixed-case identifiers (`"Orders"`) stay distinct from lowercase tables (`orders`).
- **Better classification of complex SQL statements:** detects writes through updatable CTEs (`WITH c AS (...) UPDATE/DELETE`), keeps `MERGE ... WHEN MATCHED THEN UPDATE SET` intact for column tracing, recognizes `UPDATE` table hints (`WITH (ROWLOCK, UPDLOCK)`), `SELECT ... INTO` and `OUTPUT ... INTO` targets, qualified multi-table MySQL `UPDATE ... JOIN ... SET` assignments, backslash-escaped quotes in MySQL/MariaDB (`'it\'s'`), and accented identifiers; treats `REPLACE(...)` calls as expressions instead of statement boundaries; and separates `INSERT ... VALUES` from a following `SELECT` without a semicolon.

## v2.40.5

### Español
- **Dueños visibles en PostgreSQL y SQL Server:** las cuentas dueñas de tablas, vistas, secuencias (PostgreSQL) o de esquemas y objetos explícitos (SQL Server) ahora muestran su nivel de acceso real en lugar de *Sin permisos*.
- **Reglas de acceso más exactas en SQL Server:** «Quién tiene acceso» excluye permisos bloqueados por `DENY`, los logins con `DENY CONNECT SQL` se muestran como *Sin inicio de sesión* (en lugar de *Escritura*), el acceso de `guest` se aplica a logins sin usuario propio cuando `guest` tiene `CONNECT`, y las filas de roles fijos como `db_datawriter` reflejan su nivel real.
- **Permisos y riesgos de escalamiento en PostgreSQL:** `CREATE` en esquema se clasifica como *Escritura* (evitando que las cuentas de PostgreSQL 14 aparezcan como *Admin*), los permisos sobre tablas o rutinas sin `USAGE` en su esquema ya no se muestran como *Solo lectura*, y las membresías `NOINHERIT` o `SET ROLE` hacia roles privilegiados muestran el aviso *Puede asumir el rol* y se incluyen en los riesgos de acceso de Reportes.
- **Revocaciones parciales y roles obligatorios en MySQL 8:** ahora se leen `partial_revokes` (las revocaciones por base anulan permisos globales en esa base) y `mandatory_roles`.
- **Carga mucho más rápida y nivel por base al filtrar o exportar:** el módulo de Accesos & Cuentas carga decenas de veces más rápido en servidores PostgreSQL con cientos de bases, y al filtrar o exportar por una base concreta se muestra el nivel real en esa base en lugar del nivel global.

### English
- **Visible owners on PostgreSQL and SQL Server:** accounts that own tables, views, or sequences (PostgreSQL) or schemas and explicit objects (SQL Server) now reflect their real access level instead of *No permissions*.
- **More accurate SQL Server access rules:** "Who has access" excludes grants blocked by `DENY`, logins with `DENY CONNECT SQL` appear as *No sign-in* instead of *Write*, `guest` grants apply to logins without their own database user when `guest` has `CONNECT`, and fixed role rows such as `db_datawriter` show their real level.
- **PostgreSQL schema rules and escalation risks:** schema `CREATE` classifies as *Write* instead of *Admin* (preventing PostgreSQL 14 accounts from appearing as administrators), table or routine grants without schema `USAGE` no longer appear as *Read-only*, and `NOINHERIT` or `SET ROLE` memberships in powerful roles display a *Can assume role* warning and appear under Access Risks in Reports.
- **MySQL 8 partial revokes and mandatory roles:** reads `partial_revokes` (database-scoped revocations override global grants on that database) and `mandatory_roles`.
- **Much faster loading and per-database level on filter/export:** Access & Accounts loads dramatically faster on PostgreSQL servers with hundreds of databases, and filtering or exporting by a specific database shows that database's effective access level instead of the global level.

## v2.40.4

### Español
- **Detección más precisa de secretos en código SQL:** oculta contraseñas y claves en `dblink_connect`, declaraciones `DECLARE ... AS` o con tipos entre corchetes, concatenaciones `CONCAT`, funciones de cifrado (`ENCRYPTBYPASSPHRASE`, `AES_ENCRYPT`, `pgp_sym_encrypt`, `PWDENCRYPT`), `INSERT ... SELECT`, `password_hash`, `curl -u` y `mysqladmin -p`; a la vez deja intacto SQL legítimo como `NEWID()`, `HASHBYTES`, llamadas a funciones, columnas asignadas entre sí y actualizaciones no sensibles.
- **Reportes anonimizados y exportaciones más seguras:** al activar la anonimización también se ocultan el nombre del espacio de trabajo, los puertos de servidor y los servidores o cuentas citados dentro de errores de tareas programadas; los reportes Markdown escapan etiquetas HTML (`<` y `>`) y los archivos CSV entrecomillan valores con `;` para abrirse correctamente en Excel en español.

### English
- **More accurate secret redaction in SQL code:** masks passwords and keys in `dblink_connect`, `DECLARE ... AS` or bracketed type declarations, `CONCAT` expressions, crypto functions (`ENCRYPTBYPASSPHRASE`, `AES_ENCRYPT`, `pgp_sym_encrypt`, `PWDENCRYPT`), `INSERT ... SELECT`, `password_hash`, `curl -u`, and `mysqladmin -p`, while leaving legitimate SQL such as `NEWID()`, `HASHBYTES`, function calls, column-to-column assignments, and non-secret updates untouched.
- **Complete report anonymization and safer exports:** enabling anonymization now also masks the workspace name, server ports, and server or account names inside scheduled job error messages; Markdown exports escape HTML angle brackets (`<` and `>`), and CSV exports quote values containing `;` for clean parsing in localized Excel.

## v2.40.3

### Español
- **Importación de paquetes más segura:** al fusionar un paquete `.tejonmap` se conservan tus servidores vinculados, pasos de jobs, claves locales de metadatos (huella y desglose de tamaño) y notas de dependencias cuando el paquete no los incluye o los trae vacíos, con aviso en la vista previa; además, las aplicaciones «C» y «C#» antiguas ya no se mezclan ni chocan por su identificador.
- **Protección de notas sin guardar:** la Bitácora pide confirmación o espera al guardado en curso antes de bloquear la bóveda, importar un paquete en un espacio nuevo, instalar una actualización, cambiar de espacio de trabajo o cerrar la ventana (con diálogo nativo que siempre permite salir).
- **Resguardo de datos y re-escaneo selectivo:** volver a agregar una dependencia sin nota conserva la nota existente, los controles de favoritos respetan el nombre personalizado del marcador, «Re-escanear fallidas» ya no agrega bases de sistema vacías ni mantiene bases eliminadas como fallidas, y eliminar una base en PostgreSQL solo borra el historial que coincide exactamente con sus mayúsculas y minúsculas.

### English
- **Safer `.tejonmap` bundle merges:** merging a bundle preserves local linked servers, job steps, local database metadata keys (fingerprint and size breakdown), and dependency notes when the package omits them or carries empty notes, with warnings in the preview; legacy "C#" applications no longer collide or merge with a separate "C" application.
- **Unsaved Logbook note protection:** the Logbook prompts or waits for an in-flight save before locking the vault, importing a bundle into a new workspace, installing an update, switching workspaces, or closing the app window (via a native confirmation dialog that always lets you exit).
- **Data integrity and selective retries:** re-adding a dependency with empty notes preserves the existing note, bookmark controls keep custom labels, retrying failed databases no longer adds empty system databases or leaves dropped databases stuck as failed, and deleting a database on PostgreSQL only clears usage/activity stats matching its exact case.

## v2.40.2

### Español
- **Veredictos de uso más fiables antes de dar de baja una base:** los días sin uso se calculan hasta la fecha del escaneo (no hasta hoy), las bases recién creadas cuentan su antigüedad desde su creación, las bases con `AUTO_CLOSE` o sin medición de lecturas (`performance_schema` desactivado) muestran *Sin datos* en lugar de *Sin uso*, se evita que el propio escaneo de PostgreSQL cuente como actividad real, los contadores se actualizan correctamente tras reinicios o recreación de bases y las fechas conservan la zona horaria del servidor.
- **Peso inicial en modo ligero y estado «Sin medir»:** incluso con el perfil ligero, TejonMap mide el tamaño total por base en PostgreSQL, MySQL y MariaDB cuando aún no existe medición; las bases todavía sin tamaño muestran *Sin medir* (con el conteo de pendientes junto a cada total) en vez de `0 MB`, y se descartan resultados parciales de tamaño si una consulta se interrumpe.
- **Reportes más coherentes y transparentes:** *Log excesivo* compara el log contra la suma de datos e índices (`Log − (Datos + Índices)`), los riesgos de acceso y responsables coinciden con el módulo de Accesos, el resumen ejecutivo calcula los riesgos aunque esa sección no se exporte, el CSV incluye la tabla elegida aunque su sección no esté marcada, las bases no visibles pueden evaluarse en limpieza, se igualan vista previa y HTML, se avisa si el reporte quedó incompleto por errores de lectura y la exportación anonimizada se detiene con error si no puede construir el mapa de alias.

### English
- **More reliable usage verdicts before decommissioning databases:** idle days are counted up to the scan capture date (not today), newly created databases start their observation window at creation time, `AUTO_CLOSE` databases and servers without read counters (`performance_schema` off) report *No data* instead of *Idle*, PostgreSQL catalog scans no longer count as real usage, counters recover cleanly after restarts or database recreation, and timestamps preserve server time zones.
- **Initial sizing in light mode and honest "Not measured" state:** even under the light profile, TejonMap measures total per-database size on PostgreSQL, MySQL, and MariaDB when no size has been captured yet; unmeasured databases display *Not measured* (with the pending count beneath totals) instead of `0 MB`, and truncated sizing queries are discarded with a warning.
- **More consistent and transparent reports:** *Excess log* compares the log against data plus indexes (`Log − (Data + Indexes)`), access risks and owners match Access Governance, executive risks are computed even when that section is omitted, CSV exports include the selected table even if its section toggle is off, non-visible databases can be evaluated for cleanup, preview and HTML outputs match, incomplete reads trigger a clear warning banner, and anonymized exports fail closed if the alias map cannot be built.

## v2.40.1

### Español
- **Activación de frase maestra resistente a cortes:** si la aplicación o el equipo se interrumpen al activar la frase maestra y renovar la clave interna, al volver a desbloquear se completa automáticamente la rotación pendiente y todos tus espacios de trabajo, respaldos previos y credenciales siguen accesibles.
- **Protección de solo lectura reforzada:** bloquea en SQL Server sentencias pegadas a literales numéricos (`0x...`, `1e0...`) y referencias de 4 partes en uniones ODBC `{ oj ... }` o tras alias llamados `offset`/`window`/`fetch`; en MySQL/MariaDB bloquea funciones peligrosas después de `FROM` (como dentro de `EXTRACT`/`TRIM`), audita correctamente permisos bajo `ANSI_QUOTES` con comillas dobles y permite columnas válidas como `flush`, `status`, `start`, `slave`, `reset` y `query`.
- **Excepción ÁMBAR más estricta:** detecta y revoca automáticamente la excepción ante privilegios nuevos en otras bases, detiene un escaneo en curso si se revoca la autorización, conserva los hallazgos de las bases no incluidas en un escaneo selectivo y limpia la aceptación en el diálogo si cambian los hallazgos mientras está abierto.

### English
- **Crash-resilient master passphrase activation:** if the app or machine stops while enabling the master passphrase and rotating the internal key, unlocking resumes and completes the pending rotation automatically so all workspaces, pre-migration backups, and saved credentials stay readable.
- **Hardened read-only protection:** blocks SQL Server statements glued to numeric literals (`0x...`, `1e0...`) and 4-part linked-server references inside ODBC `{ oj ... }` joins or after aliases named `offset`/`window`/`fetch`; on MySQL/MariaDB blocks dangerous functions placed after `FROM` (such as inside `EXTRACT`/`TRIM`), accurately parses double-quoted `ANSI_QUOTES` grants, and allows valid column names such as `flush`, `status`, `start`, `slave`, `reset`, and `query`.
- **Stricter AMBER override enforcement:** detects and automatically revokes overrides when new privileges appear in another database, cancels in-progress scans if the override is revoked, preserves AMBER findings for databases omitted from selective scans, and resets confirmation checkboxes when findings change while the dialog is open.

## v2.40.0

### Español
- **Reportes autoexplicativos con guía integrada:** ahora cada sección muestra una breve descripción, los criterios activos y la fórmula exacta de *Recuperable* aparecen visibles sobre *Candidatas a limpieza*, *Libre / log excesivo* muestra su regla (`Libre interno + Log > Datos`), y la antigua columna *Libre* en tablas pesadas pasa a llamarse *Sin usar (interno)* con su fórmula (`Total − Datos − Índices − LOB/TOAST`). Incluye el botón *¿Qué significa cada métrica?* en pantalla y una sección opcional *Guía de métricas y criterios* al final de los documentos HTML y Markdown.
- **KPIs y columnas de tablas pesadas personalizables:** puedes elegir qué tarjetas del resumen ejecutivo aparecen en el reporte y qué columnas incluir en *Top tablas y vistas pesadas* (en HTML, CSV y Markdown), manteniendo compatibilidad con presets ya guardados.
- **Exportación selectiva y en un clic por sección:** cuando hay dos o más secciones activas puedes elegir cuáles exportar sin cambiar la configuración en pantalla ni la vista previa, o exportar una sola sección directamente en HTML, CSV o Markdown desde su encabezado.
- **Mejor presentación e impresión a PDF:** las direcciones *Host / IP*, instancias y fechas ya no parten el último dígito en otra línea al imprimir o guardar HTML/PDF, el estado operativo aparece traducido en la vista previa del inventario y las secciones secundarias pasan a tablas compactas con encabezados fijos.

### English
- **Self-explanatory reports with a built-in guide:** every section now includes a short description, active cleanup rules and the *Reclaimable* formula are shown directly above *Cleanup candidates*, *Free / excess log* displays its formula (`Internal free + Log > Data`), and *Free* in heaviest tables is renamed *Unused (internal)* with its formula (`Total − Data − Indexes − LOB/TOAST`). Includes an inline *What does each metric mean?* guide plus an optional *Metrics & Criteria Guide* appended to HTML and Markdown exports.
- **Customizable KPIs and top-table columns:** choose which executive summary cards appear and which columns are included in *Top heaviest tables & views* (across HTML, CSV, and Markdown), while preserving full compatibility with saved presets.
- **Selective and one-click per-section export:** when two or more sections are active, pick a subset to export without changing your on-screen preview or configuration, or export any single section directly as HTML, CSV, or Markdown from its header.
- **Cleaner layout and PDF printing:** *Host / IP* addresses, instances, and dates no longer wrap their trailing digit onto a new line when printing or saving HTML/PDF, inventory operational status is translated in the preview, and secondary preview sections now render as compact tables with sticky headers.

## v2.39.0

### Español
- **Re-escaneo en un clic de bases fallidas o con avisos:** cada tarjeta de servidor conserva y muestra la lista de bases que tuvieron errores o permisos pendientes en el último escaneo, con los botones *Re-escanear fallidas (N)* (reintento completo sin omitir por huella) y *Ajustar selección*, sin alterar el catálogo de las demás bases.
- **Selección visible de bases de datos (*Elegir BDs*):** el acceso a opciones de escaneo ahora muestra la etiqueta *Elegir BDs* junto al botón *Escanear*; dentro del selector las bases con fallos aparecen primero marcadas como *Con fallo*, se incluyen aunque aún no figuren en el catálogo y cuentan con el atajo *Solo fallidas (N)*.
- **Lectura de permisos más resiliente en SQL Server:** reduce los errores de tiempo de espera por bloqueo al consultar permisos de base de datos y añade un reintento automático breve ante demoras transitorias de versión inicial, usuarios, roles o permisos.

### English
- **One-click retry for failed or partial databases:** each server card persists and displays databases that hit errors or pending permission reads in the last scan, with *Retry failed DBs (N)* (full retry without fingerprint skipping) and *Adjust selection* buttons while keeping the rest of the catalog intact.
- **Visible database selector (*Select DBs*):** the scan-options control next to *Scan* now shows a clear *Select DBs* label; inside the modal, failed databases are prioritized at the top with a *Failed* badge, remain selectable even if missing from the catalog, and have a *Failed only (N)* shortcut.
- **More resilient SQL Server permission scanning:** avoids schema-lock timeouts when reading database permissions and performs a brief automatic retry on transient timeouts for server version, principals, roles, or permissions.

## v2.38.4

### Español
- **Captura real del módulo Reportes y renovación de las 12 capturas:** el Centro de Ayuda integrado y el sitio web público muestran ahora la captura real de *Reportes* (con vista ampliable) y las otras 11 capturas actualizadas a la interfaz actual (peso estimado en GB/MB, desglose de almacenamiento, estado de inactividad y Constructor de Contexto IA).
- **Pestaña «Reportes» en la vista previa principal del sitio:** la galería del encabezado en la página pública incorpora acceso directo a la captura del generador de reportes offline.

### English
- **Real Reports screenshot and refresh of all 12 module screenshots:** the in-app Help Center and public website now display a real screenshot of *Reports* (with zoom lightbox) alongside 11 refreshed screenshots matching the current interface (estimated storage sizing, breakdowns, inactivity status, and current AI Context Builder).
- **"Reports" tab in the website hero preview:** the landing-page preview switcher now includes a direct tab for the offline Reports module screenshot.

## v2.38.3

### Español
- **Autorización ÁMBAR cuando el servidor sale VERDE/ROJO pero otras bases tienen permisos elevados:** al detectar bases de datos ÁMBAR durante un escaneo, el servidor ahora queda marcado en ÁMBAR con esos hallazgos para que puedas autorizar la excepción de catálogo desde su tarjeta y re-escanear todas las bases, manteniendo la revocación automática si aparecen privilegios nuevos o si en un escaneo completo posterior ya no existen bases ÁMBAR.
- **Ventana de excepción ÁMBAR más clara y confiable:** explica exactamente qué requisitos faltan para habilitar el botón de autorización (incluidos errores de mayúsculas/minúsculas en el nombre del servidor, motivo corto o ticket obligatorio), muestra un aviso visible cuando faltan hallazgos ÁMBAR verificables o cuando se requiere re-auditar la tarjeta, agrupa listas extensas de hallazgos con *Mostrar todos*, conserva la contraseña temporal tras auditar hasta iniciar el escaneo y evita falsas escalaciones de privilegios al ocultar patrones de secretos en el reporte de auditoría.

### English
- **AMBER override when the initial database is GREEN/RED but other databases hold elevated privileges:** when a scan finds databases in AMBER state, the server is now promoted to AMBER with those findings so you can authorize the catalog-only override from its card and re-scan every database, while keeping automatic revocation if new privileges appear or once a subsequent full scan sees no AMBER databases left.
- **Clearer, more reliable AMBER authorization modal:** clearly lists what is still required to enable the authorize button (including case-sensitive server name mismatches, short reasons, or policy-required tickets), warns when verifiable AMBER findings are missing or the server card needs a re-audit, paginates long finding lists with *Show all*, preserves the ephemeral password after auditing until the scan starts, and prevents false privilege-escalation revocations when redacting secret patterns inside audit reports.

## v2.38.2

### Español
- **Sitio web y Centro de Ayuda actualizados (ES/EN):** se agregó la guía completa del módulo *Reportes* (plantillas rápidas, reportes guardados, alcance granular, columnas separadas, criterios de limpieza, riesgos de acceso, tareas con fallos, exportación HTML/CSV/Markdown con logo opcional y controles de privacidad) tanto en el sitio público como en el Centro de Ayuda de la aplicación.
- **Documentación al día sobre inactividad y peso estimado:** actualiza las secciones de capacidades, recorrido, preguntas frecuentes, procesos paso a paso y glosario con el último uso resistente a reinicios, la detección de actividad entre escaneos y las mejoras de precisión en almacenamiento de SQL Server, PostgreSQL y MySQL/MariaDB.
- **Diseño limpio en guías sin captura:** la nueva guía de *Reportes* en el Centro de Ayuda ahora aprovecha todo el ancho disponible cuando un módulo aún no incluye captura de pantalla.

### English
- **Updated website and Help Center (ES/EN):** added full documentation for the *Reports* module (quick templates, saved presets, granular scope, separate columns, cleanup criteria, access risks, failing scheduled tasks, HTML/CSV/Markdown exports with optional logo, and privacy controls) across both the public website and the in-app Help Center.
- **Up-to-date inactivity and storage sizing docs:** refreshes capabilities, product tour, FAQ, step-by-step workflows, and glossary with restart-resilient last use, scan-to-scan activity detection, and storage sizing accuracy improvements for SQL Server, PostgreSQL, and MySQL/MariaDB.
- **Cleaner layout for screenshot-less guides:** the new *Reports* guide inside the Help Center now spans the full card width when a module has no screenshot attached.

## v2.38.1

### Español
- **Módulo Reportes completamente adaptable y más cómodo de usar:** corrige el recorte horizontal en pantallas medianas y compactas, incorpora barra de acciones fija al desplazarse, paneles desplegables independientes en la configuración (Plantillas, Reportes guardados, Alcance, Secciones y Privacidad), selector compacto de plantillas y botón para *Ocultar / Mostrar configuración* y ver la vista previa a ancho completo.
- **Tablas y listas sin desbordes:** la vista previa de tablas ahora incluye encabezados fijos, desplazamiento interno limpio, aviso cuando hay muchas columnas y ajuste de texto en listas de bloqueadores, dependencias, riesgos de acceso, jobs con fallos y candidatas a limpieza.
- **Correcciones de diseño adaptable en toda la aplicación:** evita el desborde horizontal global en el contenedor principal y mejora la distribución en ventanas angostas para *Accesos & Cuentas*, *Aplicaciones & Servicios*, *Mapa*, *Consultas*, *Servidores* y *Centro de Ayuda*.

### English
- **Fully responsive, easier-to-use Reports module:** fixes horizontal clipping on compact and medium screens, adds a sticky action bar while scrolling, collapsible configuration sections (Templates, Saved reports, Scope, Sections, and Branding), a compact template selector, and a *Hide / Show config* toggle for full-width previews.
- **Overflow-safe tables and lists:** preview tables now feature sticky headers, smooth internal scrolling, a subtle scroll hint for wide column sets, and clean text wrapping across blockers, dependencies, access risks, failing jobs, and cleanup lists.
- **Responsive layout fixes across all modules:** prevents horizontal shell overflow on the main workspace container and improves narrow-window layouts in *Access & Accounts*, *Applications & Services*, *Map*, *Queries*, *Servers*, and *Help Center*.

## v2.38.0

### Español
- **Plantillas guardadas en Reportes (Fase 2):** guarda, reutiliza y elimina configuraciones de reporte completas (alcance, secciones, columnas, formato y opciones de privacidad) para emitir informes recurrentes con un clic, respetando siempre la anonimización obligatoria si la política corporativa está activa.
- **Criterios configurables de limpieza e inactividad:** filtra por un mínimo de días sin uso (30, 60, 90 o 180 días), incluye *Último uso* por defecto en *Inventario Maestro* y *Ficha de Migración* junto con *Días sin uso*, y personaliza qué reglas marcan una candidata a limpieza (estado de baja, inactividad confirmada con días ajustables, sin aplicación asignada, no visible y umbral de espacio libre/log excesivo en MB), sin señalar bases con ventana corta o sin datos.
- **Desglose real de almacenamiento y alcance dinámico:** el resumen ejecutivo ahora muestra el desglose *Datos · Índices · Log · Libre* bajo *Peso total* (vista previa y Markdown/HTML), explica en tooltip qué suma *Libre / log excesivo*, y refleja todos los filtros activos en la etiqueta de alcance (con botón rápido para limpiar filtros).
- **Columnas separadas de conexión y ayuda contextual:** agrega columnas independientes seleccionables para *Host / IP*, *Puerto* e *Instancia* (anonimizadas automáticamente al activar privacidad), renombra *Actividad* a *Lecturas / Escrituras* y añade descripciones emergentes en columnas clave como *Rutinas* y *Sesiones*.
- **Selección combinada de servidores y bases exactas:** permite filtrar por uno, varios o todos los servidores (mostrando su endpoint y cantidad de bases) y pasar directamente a elegir bases exactas combinándolas entre múltiples servidores.
- **Sección de riesgos de acceso multiservidor:** incorpora un bloque opcional con cuentas y roles que poseen privilegios elevados o acceso de escritura en los servidores analizados, junto con su conteo resumido en el reporte.
- **Sección de tareas programadas con fallos:** agrega un bloque opcional con los jobs que registran errores recientes, su tasa de fallo y el último mensaje de error con los patrones de secretos conocidos ocultos.
- **Nuevas tablas CSV exportables:** exporta directamente en CSV (UTF-8 con BOM para Excel) las tablas de *Riesgos de acceso* y *Jobs con fallos*, e incorpora el último uso, los días de inactividad y el inicio de observación en la exportación de candidatas a limpieza.

### English
- **Saved presets in Reports (Phase 2):** save, reload, and delete full report configurations (scope, sections, columns, format, and privacy options) to produce recurring reports in one click, always honoring mandatory host anonymization when corporate policy requires it.
- **Configurable cleanup criteria and inactivity:** filter reports by minimum idle days (30, 60, 90, or 180 days), enable *Last use* by default in *Master Inventory* and *Migration Sheet* alongside *Idle days*, and customize cleanup candidate rules (decommission status, confirmed inactivity with adjustable days, unmapped databases, not visible, and free/excess-log MB threshold) without flagging short-window or unknown databases.
- **Storage breakdown & dynamic scope summary:** the executive summary now displays the *Data · Indexes · Log · Free* breakdown under *Total size* (preview, HTML, and Markdown), clarifies *Free / excess log* via tooltip, and lists all active filters in the scope label (with a one-click reset button).
- **Separate connection columns & column tooltips:** adds independent selectable columns for *Host / IP*, *Port*, and *Instance* (automatically redacted when privacy is enabled), renames *Activity* to *Reads / Writes*, and adds helpful tooltips on key columns such as *Routines* and *Sessions*.
- **Combined server and exact database selection:** filter by one, several, or all servers (showing endpoint details and database counts) and refine directly into exact database picks across multiple servers.
- **Multi-server access risks section:** adds an optional section highlighting accounts with privileged or write access across scanned servers, reflected in the report summary counts.
- **Failing scheduled jobs section:** adds an optional section listing jobs with recent execution failures, failure rates, and last error messages with known secret patterns redacted.
- **New exportable CSV tables:** export *Access risks* and *Failing jobs* directly to CSV (UTF-8 with BOM for Excel), and include last activity, idle days, and observation window start in the cleanup candidates CSV.

## v2.37.0

### Español
- **Historial de último uso resistente a reinicios:** TejonMap conserva la fecha más reciente de lectura, escritura y actividad observada de cada base de datos y tabla aunque el servidor se reinicie y ponga sus estadísticas en cero.
- **Detección de actividad por variación entre escaneos:** en motores sin fecha nativa de último uso (como PostgreSQL anterior a 16 y MySQL/MariaDB), ahora detecta actividad comparando el crecimiento de contadores entre escaneos consecutivos y la muestra como última actividad observada.
- **Estado de inactividad confiable y advertencias previas a la baja:** cada base de datos muestra una clasificación clara (*Activa*, *Sin uso · N días*, *Con actividad*, *Ventana corta* o *Sin datos*) junto con la fecha desde la cual se observa, aviso si el servidor se reinició después del último uso y conteo de referencias entrantes desde procedimientos almacenados o jobs.
- **Visible y ordenable en Bitácora, Explorador y Actividad:** ahora puedes ver el estado de último uso y ordenar las bases de datos por *Más tiempo sin uso* desde *Servidores → Actividad*, la *Bitácora* (vista general, árbol e inspector) y el catálogo rápido del *Explorador*.

### English
- **Restart-resilient last-use history:** TejonMap now preserves the latest known read, write, and observed activity timestamps for each database and table even after a server restart clears engine statistics.
- **Activity detection from scan-to-scan counter deltas:** on engines without native last-use dates (such as PostgreSQL < 16 and MySQL/MariaDB), activity is now detected when operation counters grow between consecutive scans and surfaced as the last observed activity date.
- **Confidence-graded inactivity status & decommission warnings:** each database displays an honest status (*Active*, *Idle · Nd*, *Activity seen*, *Short window*, or *No data*) alongside the observation window, a notice when the engine restarted after the last recorded use, and the count of inbound references from stored procedures or jobs.
- **Visible and sortable in Logbook, Explorer, and Activity:** view last-use details and sort databases by *Longest unused* directly in *Servers → Activity*, *Logbook* (overview, tree, and inspector), and the *Explorer* quick catalog.

## v2.36.0

### Español
- **Nuevo módulo Reportes (Fase 1):** permite generar reportes ejecutivos y técnicos 100% offline desde el menú lateral con tres plantillas rápidas (*Inventario Maestro*, *Ficha de Migración / Port* y *Cobertura y Limpieza*) o configuración personalizada.
- **Alcance y columnas granulares:** filtra por todo el espacio de trabajo, servidores específicos, selección manual de bases de datos (con buscador y paginación), una aplicación o un grupo de favoritos; además puedes combinar estados operativos, bases sin asignar, favoritas, activar o desactivar cada sección y elegir exactamente qué columnas incluir (con atajos *Todas*, *Ejecutivo* y *Técnico*).
- **Logo de TejonMap embebido y exportación multipropósito:** los reportes HTML autocontenidos muestran el logo oficial de TejonMap (opcional), título y proyecto editables, vista previa en documento lista para imprimir a PDF, y exportación a CSV (UTF-8 con BOM para Excel, según tabla elegida) y Markdown (guardar o copiar).
- **Privacidad estricta en reportes:** redacta patrones de secretos conocidos, aplica anonimización de hosts, IPs, servidores vinculados y cuentas bajo demanda, y la impone automáticamente cuando la política TI corporativa así lo exige.

### English
- **New Reports module (Phase 1):** build 100% offline executive and technical reports from the sidebar using three quick templates (*Master Inventory*, *Migration / Port Sheet*, and *Coverage & Cleanup*) or custom configurations.
- **Granular scope and column selection:** scope by entire workspace, selected servers, manual database picks (searchable and paginated), an application, or a bookmark group; combine operational statuses, unmapped/favorite filters, toggle each section on or off, and choose exact inventory columns (with *All*, *Executive*, and *Technical* presets).
- **Embedded TejonMap logo & multi-format export:** self-contained HTML reports include the embedded TejonMap logo (toggleable), editable title and project metadata, an in-app document preview ready to print to PDF, plus CSV (UTF-8 with BOM for Excel, per chosen table) and Markdown (save or copy).
- **Strict report privacy:** redacts known secret patterns, supports on-demand anonymization of hosts, IPs, linked servers, and accounts, and enforces it automatically when corporate IT policy requires it.

## v2.35.1

### Español
- **Cálculo de almacenamiento más preciso en SQL Server:** se corrigió el doble conteo de índices en el desglose de archivos de base de datos usando el espacio realmente ocupado, se agregó el espacio sin usar por tabla y base de datos, y se incluyeron las vistas indexadas.
- **Tamaños reales en PostgreSQL y MySQL/MariaDB:** PostgreSQL ahora separa el espacio real de columnas TOAST de los mapas de página, pondera el ancho estimado de cada columna según sus valores no nulos y suma correctamente tablas particionadas multinivel. MySQL/MariaDB incluye tablas versionadas del sistema y evita multiplicar el espacio libre compartido cuando `innodb_file_per_table` está desactivado.
- **Mayor exactitud y actualización continua sin falsos cambios:** el redondeo ahora conserva hasta 4 decimales (~0,1 KB) para tablas pequeñas, los escaneos normales refrescan y preservan los pesos aunque el esquema no haya cambiado (sin generar diferencias falsas), los escaneos de bajo impacto mantienen los tamaños previos y los totales excluyen bases no visibles en el último escaneo.
- **Mejoras en exportación y clasificación de columnas:** las exportaciones CSV de tamaños ahora incluyen BOM UTF-8 para abrir tildes correctamente en Excel y excluyen vistas o sinónimos vacíos; además se mejoró la detección de tipos pesados y anchos fijos para `character varying`, `nvarchar`, `timestamp`, `datetime2`, `datetimeoffset` y `float`.

### English
- **More accurate SQL Server storage sizing:** fixed index double-counting in the database file breakdown by reading actual used space, added unused space per table and database, and included indexed views.
- **Accurate PostgreSQL and MySQL/MariaDB sizing:** PostgreSQL now separates true TOAST storage from page maps, weights estimated column widths by non-null rows, and rolls up multi-level partitioned tables properly. MySQL/MariaDB includes system-versioned tables and avoids multiplying shared free space when `innodb_file_per_table` is disabled.
- **Higher precision and ongoing updates without false diffs:** rounding now preserves 4 decimals (~0.1 KB) for small tables, standard scans refresh and keep sizing even when schemas are unchanged (with zero false diffs), low-impact scans preserve previously captured table sizes, and server totals exclude databases not visible in the latest scan.
- **Improved sizing exports and column hints:** sizing CSV exports now include a UTF-8 BOM for clean Excel accents and omit zero-size views or synonyms; heavy-type detection and fixed row-width estimates now cover `character varying`, `nvarchar`, `timestamp`, `datetime2`, `datetimeoffset`, and `float`.

## v2.35.0

### Español
- **Peso estimado en Favoritos y Marcadores (Explorador):** cada servidor, base de datos y tabla o vista materializada marcada muestra su tamaño en KB, MB, GB o TB con el desglose (datos, índices, log/LOB y espacio libre), además del total deduplicado en la cabecera y por grupo, y una nueva opción para ordenar por `Tamaño ↓`.
- **Peso en el árbol del catálogo de la Bitácora:** servidores, bases de datos y tablas muestran su tamaño estimado con desglose; las columnas señalan tipos pesados/LOB, el ancho fijo teórico y, en PostgreSQL con estadísticas, el ancho medio por fila y su peso estimado. El selector de orden agrega `Tamaño ↓` (recordado entre sesiones).
- **Resumen de almacenamiento en el Inspector de la Bitácora:** al seleccionar un servidor, base de datos, tabla o columna se muestra su tarjeta compacta de almacenamiento estimado y las alertas de peso directamente en el panel lateral y en la lista de columnas.

### English
- **Estimated storage in Favorites & Bookmarks (Explorer):** every bookmarked server, database, table, or materialized view now displays its size in KB, MB, GB, or TB with breakdown tooltips (data, indexes, log/LOB, and free space), deduplicated panel and group totals, and a new `Size ↓` sort option.
- **Sizing inside the Logbook catalog tree:** servers, databases, and tables display estimated sizes with breakdown tooltips; columns surface heavy/LOB badges, theoretical fixed row widths, and PostgreSQL `avg_width` plus estimated column size when stats are available. The tree sort selector adds `Size ↓` (persisted across sessions).
- **Storage summary in the Logbook Inspector:** selecting a server, database, table, or column now shows a compact estimated-storage strip and column sizing hints directly in the inspector panel and column list.

## v2.34.2

### Español
- **Sitio web y Centro de Ayuda actualizados (ES/EN):** se incorporó la documentación del cálculo de peso estimado de bases de datos, tablas y columnas (sin leer filas de usuario) en la página principal, la tabla de capacidades, las guías de módulos (Servidores, Mapa, Explorador, Bitácora y Aplicaciones & Servicios), las preguntas frecuentes y el glosario.
- **Información de seguridad y actualizador al día:** el sitio y el Centro de Ayuda ahora describen la renovación de la clave interna al activar la frase maestra, los límites reales de la bóveda (metadatos estructurales sin cifrar y alcance con la bóveda bloqueada), la protección anti-reenvío del actualizador y que los ejecutables aún no cuentan con firma Authenticode de Microsoft.

### English
- **Updated website and Help Center (ES/EN):** added documentation for metadata-only database, table, and column storage sizing (0 user rows read) across the landing page, capabilities table, module guides (Servers, Map, Explorer, Logbook, and Applications & Services), FAQ, and glossary.
- **Up-to-date security and updater details:** the website and Help Center now explain encryption key rotation when enabling the master passphrase, real vault boundaries (unencrypted structural metadata and locked-state memory scope), updater anti-replay checks, and that executables are not yet Microsoft Authenticode-signed.

## v2.34.1

### Español
- **Renovación automática de la clave de cifrado al activar la frase maestra:** al activar la frase maestra, TejonMap genera una nueva clave de cifrado interna y re-cifra de forma atómica los datos protegidos de todos los espacios de trabajo y las credenciales guardadas, de modo que cualquier copia previa del archivo de clave local no pueda descifrar tu información.
- **Documentación de seguridad más precisa:** se aclararon los límites reales de la protección por frase maestra (metadatos estructurales sin cifrar y alcance mientras la bóveda está desbloqueada), la ausencia de firma Authenticode en el ejecutable y el comportamiento del actualizador.

### English
- **Automatic encryption key rotation when enabling the master passphrase:** enabling the master passphrase now generates a fresh internal encryption key and atomically re-encrypts protected data across all workspaces and saved credentials so any prior local key-file copy cannot decrypt your information.
- **More accurate security documentation:** clarified real boundaries of master passphrase protection (unencrypted structural catalog metadata and unlocked-state memory behavior), lack of Authenticode signing on the executable, and updater behavior.

## v2.34.0

### Español
- **Peso de bases de datos, tablas y columnas para planificar migraciones:** TejonMap estima ahora el tamaño en KB, MB, GB o TB usando exclusivamente metadatos del motor (sin leer filas de usuario), con desglose de datos, índices, log y espacio libre en SQL Server, PostgreSQL y MySQL/MariaDB.
- **Ordenamiento, ranking de tablas más pesadas y exportación CSV/Markdown:** en el Explorador puedes ordenar bases y tablas por tamaño y exportar el reporte de almacenamiento (respetando la anonimización de hosts cuando está activa); la Bitácora muestra las tablas más pesadas de cada base con barras proporcionales.
- **Alertas de columnas pesadas/LOB y ancho medio en PostgreSQL:** al inspeccionar una tabla se señalan columnas de texto grande, binarias/LOB, JSON/XML y tipos complejos, se muestra el ancho fijo teórico por fila y, en PostgreSQL, el ancho medio estimado por estadísticas del motor.
- **Peso estimado en Servidores, Mapa y Aplicaciones:** las tarjetas de servidor, el inspector y menú contextual del Mapa y el portafolio de Aplicaciones & Servicios muestran el peso acumulado deduplicado (sin contar dos veces tablas de una base ya vinculada ni bases de un servidor ya vinculado).

### English
- **Database, table, and column sizing for migration planning:** TejonMap now estimates sizes in KB, MB, GB, or TB strictly from engine metadata (zero user rows read), including data, index, log, and free-space breakdowns across SQL Server, PostgreSQL, and MySQL/MariaDB.
- **Sort by size, heaviest-tables ranking, and CSV/Markdown export:** sort databases and tables by size in the Explorer and export a sizing report (honoring host redaction when enforced); the Logbook displays the heaviest tables per database with proportional bars.
- **Heavy/LOB column flags and PostgreSQL average width:** table inspection flags large-text, binary/LOB, JSON/XML, and complex columns, shows theoretical fixed byte widths per row, and surfaces PostgreSQL average column width estimates from engine statistics.
- **Estimated storage in Servers, Map, and Applications:** server cards, the Map inspector and context menu, and Applications & Services display deduplicated estimated storage (without double-counting tables inside linked databases or databases inside linked servers).

## v2.33.7

### Español
- **Etiquetas de estado traducidas en Constructor de Contexto IA:** las bases marcadas como obsoletas, en pruebas, respaldo o dadas de baja ahora muestran su etiqueta traducida en español e inglés en el catálogo y en el selector de Contexto Inteligente.
- **Copia en partes (1/N) más confiable:** al copiar una parte tras modificar la cesta, la vista se actualiza primero, avisa si cambió el total o si la parte dejó de existir, cierra y reabre bloques de código (` ``` `) en cada corte y evita partir emojis compuestos o caracteres acentuados.
- **Catálogo y ventanas sincronizados al volver a una pestaña:** el explorador del Constructor de Contexto IA y Contexto Inteligente recargan sus datos al regresar a la pestaña y al actualizar aplicaciones; además, las ventanas modales abiertas recuperan correctamente el foco, `Tab` y `Escape` al volver a la vista.
- **Errores visibles y cancelación limpia de descargas:** los fallos al cargar listas en la Lente de Permisos, Contexto Inteligente o marcadores del Explorador muestran un aviso con opción de reintento; los errores al copiar al portapapeles se informan de forma clara sin ocultar el contenido; y cancelar la descarga de una actualización deja de mostrar un error en rojo.
- **Paginación en el panel de relaciones detectadas:** tablas, procedimientos, consultas y vínculos se muestran de 50 en 50 con botón «Mostrar más» para mantener la interfaz ágil en catálogos extensos.

### English
- **Translated database status labels in AI Context Builder:** databases tagged as deprecated, testing, backup, or decommissioned now show translated labels in both the catalog browser and Smart Context selector.
- **More reliable split copy (1/N):** copying a part after basket changes refreshes the preview first, warns if the total changed or the requested part no longer exists, closes and reopens fenced code blocks (` ``` `) across splits, and avoids splitting composite emojis or combining characters.
- **Synced catalog and modal focus when returning to a tab:** the AI Context Builder catalog browser and Smart Context refresh when returning to the tab and after application updates; open modals also regain focus, `Tab` trapping, and `Escape` handling when switching back to a kept-alive view.
- **Visible errors and clean update cancellation:** load failures in Permission Lens, Smart Context, and Explorer bookmarks now display an error with a retry action; clipboard failures report a clear notice without hiding content; and cancelling an update download no longer shows a red error.
- **Pagination in the detected relations drawer:** tables, routines, queries, and inferred edges render in batches of 50 with a "Show more" button to keep large catalogs responsive.

## v2.33.6

### Español
- **Análisis de relaciones más rápido y preciso:** descubrir relaciones en catálogos grandes (decenas de miles de tablas y columnas) ahora termina en segundos, acota las rutinas muy extensas a los primeros 512 KB con un aviso visible, aísla los alias por sentencia SQL para no mezclar tablas distintas, evita usar consultas guardadas de otro servidor con el mismo nombre de base y exige claves primarias simples con tipo de dato compatible (con confianza media) para las coincidencias por nombre de columna.
- **Clasificación exacta de lecturas, escrituras y rastreo de columnas:** separa correctamente las sentencias SQL sin arrastrar alias entre ellas; reconoce escrituras en `INSERT IGNORE`, `REPLACE`, `UPDATE LOW_PRIORITY`/`IGNORE`/`ONLY`, `COPY ... FROM`, `LOAD DATA`, `DELETE alias FROM` y `UPDATE ... JOIN ... SET`; descarta tablas temporales, CTEs y referencias a otras bases del catálogo local; respeta mayúsculas y minúsculas en identificadores entrecomillados de PostgreSQL; y en el rastreo de columnas exige que la tabla y la columna aparezcan en la misma sentencia, respeta el esquema y asigna confianza baja a nombres genéricos (como `Id` o `Codigo`).
- **Búsqueda Unicode en español y contadores de uso más estables:** buscar en modo «contiene» o «palabra exacta» ahora encuentra nombres con mayúsculas acentuadas y eñes (como `ÁREAS`, `Áreas` o `AÑO`); los contadores de lectura y escritura de MySQL/MariaDB toleran pequeñas variaciones en el tiempo de actividad del servidor sin ponerse en cero ni congelarse; y las definiciones con SQL malformado o texto UTF-8 inválido dejan de provocar cierres inesperados.
- **Comparación de vistas MySQL/MariaDB y avisos de límite claros:** las vistas de MySQL y MariaDB ahora guardan su huella SQL normalizando el nombre de la propia base para detectar cambios reales entre ambientes (por ejemplo, DESA y PROD); el Explorador avisa únicamente cuando realmente se supera el límite de resultados por categoría; el Contexto Inteligente avisa cuando el código SQL pegado supera los 80 identificadores únicos; y las advertencias de re-escaneo parcial permanecen visibles tanto si falla el guardado como después de crear la línea base.

### English
- **Faster and more accurate relationship discovery:** discovering relationships on large catalogs (tens of thousands of tables and columns) now finishes in seconds, caps oversized routines at the first 512 KB with a visible warning, isolates SQL aliases per statement so distinct tables are never mixed, excludes saved queries from other servers sharing the same database name, and requires single-column primary keys with compatible data types (reported as medium confidence) for matching-PK hints.
- **Accurate read/write classification and column tracing:** cleanly splits SQL statements without bleeding aliases across them; recognizes writes in `INSERT IGNORE`, `REPLACE`, `UPDATE LOW_PRIORITY`/`IGNORE`/`ONLY`, `COPY ... FROM`, `LOAD DATA`, `DELETE alias FROM`, and multi-table `UPDATE ... JOIN ... SET`; excludes temporary tables, CTEs, and cross-database references from local matches; respects quoted identifier case in PostgreSQL; and in column tracing requires table and column in the same statement, respects schema qualifiers, and lowers confidence on generic PK names (such as `Id` or `Codigo`).
- **Unicode Spanish search and steadier usage counters:** contains and exact-word searches now match accented uppercase/lowercase Spanish names (such as `ÁREAS`, `Áreas`, or `AÑO`); MySQL/MariaDB read/write usage counters tolerate small server-uptime jitter without resetting to zero or freezing updates; and malformed SQL or invalid UTF-8 input no longer crashes analysis.
- **MySQL/MariaDB view SQL comparison and accurate truncation notices:** MySQL and MariaDB views now store a normalized SQL hash without the view's own database prefix so real changes are detected across environments (such as DEV vs. PROD); Explorer only shows the cap notice when results actually exceed the per-category limit; Smart Context warns when pasted SQL exceeds 80 unique identifiers; and partial re-scan warnings remain visible both when saving fails and after a baseline is created.

## v2.33.5

### Español
- **Cálculo real de permisos por base de datos y denegaciones (`DENY`):** ser `db_owner` en una base ya no marca al inicio de sesión como administrador en las demás bases; las denegaciones `DENY` sobre ejecución dejan de contar procedimientos como ejecutables; las denegaciones directas o por esquema prevalecen sobre concesiones heredadas (sin afectar `DENY` por columna ni dejar que permisos administrativos distintos de `db_owner` las omitan); y los permisos de servidor de amplio alcance (`sysadmin`, `CONTROL SERVER`, superusuario en PostgreSQL y permisos globales en MySQL/MariaDB) junto con el rol implícito `PUBLIC`/`public` se reflejan correctamente en cada base sin llenar la vista con permisos internos del sistema de SQL Server.
- **Roles de alto riesgo y atributos de PostgreSQL bien clasificados:** los roles `securityadmin`, `serveradmin`, `setupadmin`, `pg_execute_server_program`, `pg_read_server_files` y `pg_write_server_files`, así como los atributos `CREATEROLE`, `BYPASSRLS` y `REPLICATION` de PostgreSQL, ahora aparecen con nivel administrativo.
- **Separación estricta por mayúsculas fuera de SQL Server:** en PostgreSQL, MySQL y MariaDB las cuentas que solo difieren en mayúsculas (por ejemplo, `Alice` y `alice`) ya no se mezclan ni en permisos ni en responsables guardados, y los usuarios huérfanos o roles de base de datos consolidados conservan su propio responsable separado del login o rol de servidor homónimo.
- **Coherencia entre Accesos, Lente de Permisos, Explorador y exportaciones:** todas las vistas comparten la misma clasificación de permisos (incluidos `DROP ROLE`, `CREATE ROLE`, `BINLOG ADMIN`, `SET USER`, `SET_ANY_DEFINER` y `DELETE HISTORY`); la Lente de Permisos respeta `NOINHERIT`, `inherit=false` de PostgreSQL 16, vínculos por SID y `PUBLIC`/`public`, avisa si la lista alcanza el límite de 100 cuentas y se actualiza tras nuevos escaneos; «Quién puede leer esta tabla» incluye `SELECT ALL USER SECURABLES`; la exportación CSV/Markdown de Accesos agrega el conteo y total de `DENY`; y las tarjetas de detalle de objetos y rutinas muestran las descripciones de roles según el motor real del servidor.

### English
- **Accurate per-database access levels and `DENY` precedence:** being `db_owner` in one database no longer marks the login as an admin on other databases; `DENY EXECUTE` grants stop counting routines as executable; direct and schema-level `DENY` overrides inherited `GRANT`s (without hiding column-level `DENY`s or letting non-`db_owner` admin permissions bypass them); and server-wide privileges (`sysadmin`, `CONTROL SERVER`, PostgreSQL superuser, MySQL/MariaDB global grants) plus implicit `PUBLIC`/`public` grants now apply accurately across databases without cluttering SQL Server views with built-in system-catalog noise.
- **High-risk roles and PostgreSQL role attributes properly classified:** `securityadmin`, `serveradmin`, `setupadmin`, `pg_execute_server_program`, `pg_read_server_files`, and `pg_write_server_files`, as well as PostgreSQL `CREATEROLE`, `BYPASSRLS`, and `REPLICATION` attributes, now surface with admin access level.
- **Case-sensitive identity separation outside SQL Server:** on PostgreSQL, MySQL, and MariaDB, accounts that differ only in letter case (such as `Alice` and `alice`) stay completely distinct across permissions and custody records, and consolidated orphan database users or database roles preserve their own custody separate from same-named server logins or roles.
- **Consistent classification across Access Governance, Permission Lens, Explorer, and exports:** every view shares the same permission classification table (including `DROP ROLE`, `CREATE ROLE`, `BINLOG ADMIN`, `SET USER`, `SET_ANY_DEFINER`, and `DELETE HISTORY`); Permission Lens honors `NOINHERIT`, PostgreSQL 16 `inherit=false`, SID links, and `PUBLIC`/`public`, warns when capped at 100 principals, and refreshes after scans; "Who can access this object" includes `SELECT ALL USER SECURABLES`; CSV/Markdown Access exports include `DENY` counts and totals; and object/routine detail cards show role descriptions for the actual server engine.

## v2.33.4

### Español
- **Importación de paquetes `.tejonmap` sin vaciar ni perder metadatos locales:** ahora conserva propietario, intercalación, tamaño, metadatos y fecha de última vista de tus bases locales, evita reemplazar tablas o procedimientos locales cuando un paquete solo trae procedimientos, claves foráneas o vínculos externos, y muestra advertencias en la vista previa si el paquete contiene menos información que tu catálogo local.
- **Bóveda y Frase Maestra más seguras:** al desactivar la frase maestra, si falla la restauración de una credencial se revierten las ya restauradas y la frase sigue activa; si falla el borrado del archivo de credenciales, se vacía para que no queden secretos obsoletos; al activarla se migran igualmente las contraseñas guardadas (incluidas referencias históricas de servidores eliminados) e informa si algún espacio de trabajo o credencial no pudo migrarse; además, guardar un servidor persiste primero los datos antes de actualizar la contraseña.
- **Protección de notas sin guardar en Bitácora:** evita perder cambios al volver a hacer clic en el mismo elemento, al abrir otro elemento desde otra pantalla, al cambiar o eliminar un espacio de trabajo o al intentar cerrar la aplicación con notas pendientes.
- **Conservación de datos y compatibilidad con registros antiguos:** confirmar una relación virtual preserva notas y origen existentes; un error al leer relaciones descartadas ya no borra las anteriores; al cambiar de proveedor de IA se vincula correctamente una clave antigua a su dirección actual; cambiar el estado o etiquetas de una base en Bitácora conserva el nombre personalizado del marcador; y las aplicaciones creadas con identificadores antiguos (como `C#`) se reconocen sin duplicarse al unificar o importar.
- **Diálogo claro al quitar la frase maestra:** muestra un texto y advertencia específicos explicando que las contraseñas de servidores y claves de IA vuelven al Administrador de Credenciales de Windows y Windows DPAPI, y unifica la terminología a «Frase maestra» en toda la aplicación.

### English
- **Safer `.tejonmap` bundle imports that preserve local data:** keeps local database owner, collation, size, metadata, and last-seen timestamps intact, prevents partial bundles containing only routines, foreign keys, or external links from wiping local tables or routines, and displays preview warnings whenever the incoming copy has less content than your local catalog.
- **Hardened vault and Master Passphrase lifecycle:** disabling the passphrase rolls back any restored credentials if a later restore fails and scrubs the encrypted credentials file if deletion fails so stale secrets never remain; enabling it still migrates saved passwords (including historical references from deleted servers) and reports any unreadable workspace or unmigrated credential; saving a server now writes the server record before mutating the stored password.
- **Unsaved Logbook notes protection:** prevents losing drafts when re-selecting the same item, jumping in from another module, switching or deleting workspaces, or closing the app with unsaved changes.
- **Preserved metadata and legacy app compatibility:** confirming a virtual relation keeps existing notes and source; read errors on dismissed relations no longer wipe prior entries; switching to another AI provider binds legacy unbound keys to its current URL; updating database status or tags preserves custom bookmark labels; and apps created with legacy slugs (such as `C#`) match without duplicating during unification or import.
- **Clearer passphrase removal dialog:** displays a dedicated subtitle and warning explaining that saved server passwords and AI keys return to Windows Credential Manager and Windows DPAPI, and unifies Spanish UI wording to "Frase maestra".

## v2.33.3

### Español
- **Relaciones inferidas sin filtrar rutinas ni literales no seleccionados en Constructor de Contexto IA:** al generar o copiar contexto (Markdown, M-Schema, JSON y Mermaid) o al inferir descripciones con IA, solo se usan las rutinas y consultas guardadas que elegiste en la canasta, y los valores literales en fragmentos `JOIN` se reemplazan siempre por `?`.
- **Ocultación de secretos más completa y sin dañar código SQL válido:** ahora oculta contraseñas y claves en declaraciones `DECLARE`, sentencias `INSERT`/`UPDATE`, `SET PASSWORD`, `IDENTIFIED VIA/WITH`, llamadas `sp_addlogin`/`sp_password`, variables `PGPASSWORD=`, comandos `net use`, encabezados `X-Api-Key` y `Cookie`, asignaciones `:=`, etiquetas en español (`contraseña`, `clave`) y tokens con prefijos conocidos (`sk-`, `ghp_`, `xoxb-`, `AKIA` y JWT), manteniendo intactas las comparaciones normales entre columnas SQL (como `a.token = b.token`, `a.sig = b.sig` o `secret_key = k.secret_key`).
- **Anonimización reforzada en exportaciones, paquetes `.tejonmap` y reportes de cambios:** oculta también servidores referenciados en 4 partes (`[host].bd.dbo.obj`), comandos `-S`, URIs con usuario y host (`jdbc:postgresql://...`, `mysql://u@host/db`), nombres cortos de servidores registrados por FQDN, nombres de instancia en paquetes `.tejonmap` y servidores vinculados presentes en líneas base de servidores eliminados; además, la barra y cabecera de privacidad indican con precisión que se ocultan patrones de secretos conocidos.
- **Resumen compacto en Mermaid y aviso de alias por sección en diffs adjuntos:** el formato Mermaid ahora respeta el modo «Resumen compacto» de rutinas sin volcar el SQL completo, y al adjuntar un reporte de cambios al contexto Markdown se indica expresamente que los alias (`HOST_XX`, `IP_XX`, `LOGIN_XX`) se numeran de forma independiente por sección.

### English
- **No leakage of unselected routines or SQL literals in AI Context Builder:** when previewing, copying, exporting (Markdown, M-Schema, JSON, Mermaid), or running AI description inference, inferred relationships only use routines and saved queries you selected in the basket, and literal values inside `JOIN` snippets are always replaced with `?`.
- **Broader secret redaction without corrupting valid SQL:** now redacts secrets in `DECLARE` defaults, `INSERT`/`UPDATE` statements, `SET PASSWORD`, `IDENTIFIED VIA/WITH`, `sp_addlogin`/`sp_password`, `PGPASSWORD=`, `net use` commands, `X-Api-Key` and `Cookie` headers, `:=` assignments, Spanish keys (`contraseña`, `clave`), and well-known token prefixes (`sk-`, `ghp_`, `xoxb-`, `AKIA`, JWTs), while leaving normal SQL column comparisons (`a.token = b.token`, `a.sig = b.sig`, `secret_key = k.secret_key`) completely untouched.
- **Stronger anonymization across exports, `.tejonmap` bundles, and change reports:** also anonymizes 4-part remote host references (`[host].db.dbo.obj`), CLI `-S` hosts, URI userinfo and hosts (`jdbc:postgresql://...`, `mysql://u@host/db`), short hostnames of FQDN-registered servers, server instance names in `.tejonmap` bundles, and linked servers referenced in baselines of deleted servers; privacy headers and UI copy now accurately state that known secret patterns are redacted.
- **Compact routine summaries in Mermaid and per-section alias note for attached diffs:** Mermaid exports now honor the compact routine summary mode instead of outputting full SQL bodies, and attaching a change report to Markdown context explicitly notes that `HOST_XX`, `IP_XX`, and `LOGIN_XX` aliases are numbered independently per section.

## v2.33.2

### Español
- **Protección de solo lectura más precisa y sin falsos bloqueos:** ahora bloquea intentos de evasión con caracteres de control antes de funciones, `sys.fn_dump_dblog` en SQL Server y funciones administrativas adicionales de MySQL/MariaDB (`version_token_*`, `service_get_*`, `service_release_*`, firewall y enmascaramiento), al tiempo que permite consultas legítimas con nombres con tildes o eñe (`año`, `descripción`), columnas calificadas en 4 partes y métodos XML en SQL Server, CTEs o `JOIN` con prefijos en MySQL, `USE INDEX` y columnas sin comillas llamadas `start`, `begin`, `reset`, `change` o `flush`.
- **Escaneo de bases con `AUTO_CLOSE` en SQL Server Express:** las bases de datos con `AUTO_CLOSE` activado vuelven a escanearse por defecto sin marcar el escaneo como parcial, mientras se siguen omitiendo con aviso las bases en modo `SINGLE_USER`.
- **Escaneo y auditoría de MySQL, MariaDB, Aurora MySQL y PostgreSQL corregidos:** tolera servidores que rechazan límites de tiempo de sesión opcionales manteniendo el modo solo lectura estricto, detecta correctamente versiones de Aurora MySQL (`8.0` y `5.7`), corrige el análisis de `GRANT` cuando una columna entre comillas invertidas contiene `ON`, completa los permisos opcionales en el script recomendado, evita marcar como parcial el modo esperado de permisos propios, conserva el tamaño previo de cada base cuando no se recalcula, evita recorrer todas las tablas en perfil de carga mínima y vuelve a capturar los permisos sobre secuencias en PostgreSQL junto con permisos administrativos globales de MySQL 8 y MariaDB 10.5+.
- **Actualizador protegido contra reenvío de versiones anteriores:** exige que el nombre del instalador coincida exactamente con la versión anunciada antes de descargarlo y verificar su firma digital Ed25519.

### English
- **Tighter read-only protection with fewer false positives:** blocks control-character smuggling before function calls, `sys.fn_dump_dblog` on SQL Server, and additional MySQL/MariaDB side-effect functions (`version_token_*`, `service_get_*`, `service_release_*`, firewall, and masking), while allowing valid queries with accented Unicode identifiers, 4-part column references and XML methods on SQL Server, MySQL CTEs/`JOIN`s with reserved prefixes, `USE INDEX`, and unquoted columns named `start`, `begin`, `reset`, `change`, or `flush`.
- **SQL Server Express `AUTO_CLOSE` databases scanned by default:** databases with `AUTO_CLOSE` enabled are now scanned by default without flagging the scan as partial, while `SINGLE_USER` databases continue to be skipped safely with a warning.
- **Improved MySQL, MariaDB, Aurora MySQL, and PostgreSQL scanning & auditing:** tolerates servers rejecting optional session query timeouts while keeping read-only mode strict, recognizes Aurora MySQL versions (`8.0` and `5.7`), fixes `GRANT` auditing when backticked column names contain `ON`, completes optional security grants in the recommended setup script, reports expected own-account fallback as a note instead of partial status, preserves previous database sizes when skipped, avoids server-wide table scans under low-impact mode, and restores PostgreSQL sequence privilege capture plus global admin privileges on MySQL 8 and MariaDB 10.5+.
- **Updater replay protection:** requires the exact version-matched Windows installer filename for the announced release before downloading and verifying its Ed25519 signature.

## v2.33.1

### Español
- **Centro de Ayuda integrado y sitio web actualizados (ES/EN):** se actualizaron las guías de módulos, el Proceso 4 y el glosario A–Z (en la aplicación y en el sitio web) para documentar las mejoras recientes del Constructor de Contexto IA (relaciones inferidas/virtuales, modo «Pegar SQL o código», M-Schema compacto, compresión de SPs, Barra de salud, recetas 1-clic, reglas de negocio, pestaña Apps y copia dividida `1/N`), el Mapa de Arquitectura, el cifrado de credenciales en bóveda con frase maestra y la verificación de actualizaciones con firma digital Ed25519.

### English
- **Updated in-app Help Center and website documentation (ES/EN):** refreshed module guides, Process 4, and the A–Z glossary (both inside the app and on the website) to cover the recent AI Context Builder upgrades (inferred/virtual relationships, "Paste SQL or code" mode, Compact M-Schema, SP compression, Context Health Strip, 1-click recipes, domain business rules, Catalog Apps tab, and `1/N` split copy), Architecture Map enhancements, master-passphrase credential encryption in the vault, and Ed25519 digital signature update verification.

## v2.33.0

### Español
- **Selección granular en Sugerir IA y presupuesto de tokens unificado:** ahora puedes marcar o desmarcar cada tabla, procedimiento o consulta sugerida antes de agregarla a la cesta, viendo en vivo cuántos elementos y tokens vas a incluir; el presupuesto de tokens (`4k` a `128k`) se sincroniza automáticamente entre Sugerir IA y la barra de vista previa.
- **Recetas 1-clic, objetivo personalizado y reglas de negocio:** agrega 4 recetas rápidas (`Consulta SQL segura`, `Depurar SP / lógica`, `Entender modelo` y `Revisar permisos`) y un panel desplegable para escribir tu pregunta para la IA y tus reglas de negocio o dominio (que se guardan con los presets y siempre pasan por redacción de secretos y anonimización de hosts al exportar).
- **Pestaña «Apps» en el Catálogo y selector de bases buscable con estado y marcadores:** ahora puedes agregar todos los activos de una aplicación registrada (y sus notas de dominio) directamente desde el Catálogo del Constructor IA, además de filtrar el selector de bases de datos por nombre, estado operativo (`Activa`, `Pruebas`, etc.), marcador o nota.
- **Copia dividida automática (`1/N`) para contextos extensos:** cuando el contexto supera el presupuesto activo, aparece una barra con botones `Parte 1/N`, `Parte 2/N`, … que divide el contenido limpiamente por secciones y tablas con encabezados de continuación, marcando con ✓ las partes ya copiadas.

### English
- **Selective checkboxes in AI Suggest & unified token budget:** you can now check or uncheck individual suggested tables, routines, or queries before adding them to the basket with a live selected token count, and the token budget (`4k` to `128k`) stays synchronized between AI Suggest and the preview budget bar.
- **One-click recipes, custom user goal & domain business rules:** adds 4 quick recipes (`Safe SQL query`, `Debug SP / logic`, `Understand model`, `Review permissions`) plus a collapsible panel for your AI question and domain/business rules (persisted with presets and automatically scrubbed for secrets and anonymized hosts on export).
- **Applications tab in Catalog & searchable DB selector with status and markers:** add any registered application's mapped footprint (along with its domain notes) directly from the AI Context Catalog, and filter database pickers by name, operational status, marker, or note.
- **Automatic multi-part copy (`1/N`) for large contexts:** whenever a context exceeds the active token budget, a split-copy bar offers `Part 1/N`, `Part 2/N`, … buttons that break cleanly at section/table boundaries with continuation headers and checkmarks for copied parts.

## v2.32.0

### Español
- **Nuevo formato compacto M-Schema en el Constructor de Contexto IA:** agrega una representación de esquema optimizada para ahorrar tokens sin perder columnas, claves primarias, tipos, notas, claves foráneas ni relaciones inferidas/virtuales.
- **Reglas del dialecto SQL, versión del motor e intercalación incluidas automáticamente:** los contextos exportados en Markdown, M-Schema y JSON incluyen ahora la versión del motor, la intercalación de cada base y las reglas básicas del dialecto (`TOP` vs `LIMIT`, delimitadores de identificadores y funciones nulas) para evitar consultas incompatibles generadas por la IA.
- **Compresión de SPs y rutinas («Resumen compacto» vs «Código SQL completo»):** permite exportar los procedimientos almacenados como un resumen estructurado (tablas leídas y escritas, rutinas llamadas, aviso de SQL dinámico y patrones de `JOIN`) en lugar del cuerpo SQL completo, reduciendo drásticamente el consumo de tokens; además, las copias normales omiten identificadores internos innecesarios manteniendo intacta la inferencia automática de descripciones.
- **Barra de salud del contexto y pesos de tokens por elemento:** muestra cuántas tablas tienen notas, el balance de FKs declaradas frente a inferidas, el porcentaje de tokens que consumen los SPs, botones de un clic para comprimir SPs o cambiar a M-Schema, un desglose de los elementos más pesados (con eliminación directa) y el peso aproximado de tokens en cada chip de la cesta.
- **Constructor de Contexto IA más ágil en catálogos grandes:** las búsquedas de Sugerir IA filtradas por base o servidor, la expansión de rutinas referenciantes, la resolución de etiquetas en lote y la vista previa con espera inteligente responden mucho más rápido al trabajar con decenas de bases de datos.

### English
- **New compact M-Schema format in the AI Context Builder:** adds a token-efficient schema format that preserves columns, primary keys, types, notes, foreign keys, and inferred/virtual relationships while cutting prompt size.
- **SQL dialect rules, engine version, and collation included automatically:** Markdown, M-Schema, and JSON exports now include each server's engine version, database collation, and concise SQL dialect rules (`TOP` vs `LIMIT`, identifier quoting, and null-handling functions) so AI assistants generate dialect-accurate SQL.
- **SP & routine compression ("Compact summary" vs "Full SQL body"):** lets you export stored procedures as a compact structured summary (tables read/written, called routines, dynamic SQL flag, and key `JOIN` patterns) instead of full SQL definitions to save tokens, while normal copies omit internal target keys without affecting automatic AI description inference.
- **Context Health Strip & per-item token weights:** displays table documentation coverage, declared vs inferred relationship counts, SP token share, one-click actions to compress SPs or switch to M-Schema, a collapsible top-heaviest items breakdown with quick removal, and approximate token badges on basket chips.
- **Faster AI Context Builder on large catalogs:** database/server-scoped AI Suggest searches, referencing-routine expansion, batch label resolution, and debounced live previews make working with large multi-database servers significantly snappier.

## v2.31.0

### Español
- **Detección offline de relaciones inferidas y virtuales en el Constructor de Contexto IA:** cuando una base de datos no tiene claves foráneas declaradas (o tiene pocas), TejonMap ahora detecta automáticamente relaciones reales a partir de `JOIN`s en procedimientos almacenados, vistas y consultas guardadas, columnas PK compartidas y coincidencias de claves por nombre, mostrando la evidencia encontrada.
- **Panel interactivo de «Relaciones detectadas» y relaciones virtuales confirmadas:** desde la cesta puedes revisar tablas relacionadas filtradas por dirección (`Padres FK`, `Hijas FK`, `Inferidas / JOIN`, `De SPs`), procedimientos y consultas vinculadas, agregarlas con un clic, confirmar relaciones virtuales para que se guarden en tu catálogo y viajen en paquetes de equipo, o descartar falsos positivos (con opción de restaurarlos).
- **Aviso inmediato al partir desde un SP:** si agregas un procedimiento almacenado a la cesta y sus tablas aún no están incluidas, aparece un aviso con botón de un clic para sumarlas al instante.
- **Modo «Pegar SQL o código» en Sugerir IA:** además de describir lo que necesitas en lenguaje natural, ahora puedes pegar una consulta SQL, un error o un fragmento de código para detectar localmente las tablas, procedimientos y vecinos relacionados por `JOIN` o clave compartida.
- **Contexto exportado más completo para IA:** los contextos en Markdown, JSON y Mermaid incluyen ahora las referencias entrantes (`Referenced By`), las relaciones inferidas/virtuales (como líneas punteadas en Mermaid) y los patrones de `JOIN` observados en SPs y consultas guardadas, respetando siempre la anonimización y redacción de secretos (con opción para activar o desactivar relaciones inferidas).

### English
- **Offline detection of inferred and virtual relationships in the AI Context Builder:** when a database has few or no declared foreign keys, TejonMap now automatically infers real relationships from `JOIN` clauses in stored procedures, views, and saved queries, shared primary-key columns, and key-name matches, showing the supporting evidence.
- **Interactive "Detected relations" drawer & confirmed virtual relationships:** right from the basket you can browse related tables filtered by direction (`FK Parents`, `FK Children`, `Inferred / JOIN`, `From SPs`), related routines, and saved queries, add them in one click, confirm virtual relationships so they persist in your catalog and travel in team bundles, or dismiss false positives (with an option to restore them).
- **One-click alert when starting from an SP:** if you add a stored procedure to the basket and its referenced tables are not included yet, a banner lets you add all missing tables in a single click.
- **"Paste SQL or code" mode in AI Suggest:** in addition to natural-language descriptions, you can now paste a SQL query, error message, or code snippet to locally detect matching tables, routines, and neighbors linked via `JOIN`s or shared key columns.
- **Richer AI context exports:** Markdown, JSON, and Mermaid exports now include incoming foreign-key references (`Referenced By`), inferred/virtual relationships (rendered as dashed lines in Mermaid), and common `JOIN` patterns observed in SPs and saved queries, always respecting host anonymization and secret redaction (with a toggle to include or exclude inferred relations).

## v2.30.0

### Español
- **Actualizaciones protegidas con firma digital Ed25519:** cada publicación oficial incluye ahora una firma criptográfica Ed25519 que respalda las sumas de verificación SHA-256. Antes de descargar o ejecutar cualquier actualización, TejonMap verifica esta firma contra la clave pública oficial incrustada en la aplicación y bloquea automáticamente cualquier publicación sin firma o alterada.

### English
- **Updates protected with Ed25519 digital signatures:** every official release now includes an Ed25519 cryptographic signature backing its SHA-256 checksums. Before downloading or launching any update, TejonMap verifies the signature against the official public key embedded in the application and automatically blocks any unsigned or tampered release.

## v2.29.0

### Español
- **Estado operativo, marcadores y aplicaciones en las listas de bases del Mapa de Arquitectura:** tanto el menú contextual de cada servidor («Abrir base de datos») como el panel del Inspector de Grafo ahora muestran el estado operativo (`Activa`, `Pruebas`, `Respaldo`, `Sin uso`, `Obsoleta`, `Dada de baja`), el punto de color de marcador, las aplicaciones vinculadas y el indicador de descripción, igual que en la Bitácora. Las bases marcadas aparecen primero y el buscador también filtra por aplicación, estado o nota.
- **Filtros opcionales del Mapa desactivados por defecto con indicador de disponibilidad:** las opciones **Nodos externos sin mapear**, **Puentes de sesión activos** y **Ocultar nodos sueltos** inician desactivadas para mostrar una vista limpia desde el principio. Cuando existe información disponible para activar en cualquiera de esas opciones, aparece una insignia de color con la cantidad exacta para que sepas al instante cuándo conviene activarla.

### English
- **Operational status, markers, and linked apps in Architecture Map database lists:** both the server context menu ("Open database") and the Graph Inspector sidebar now show each database's operational status (`Active`, `Testing`, `Backup`, `Unused`, `Deprecated`, `Decommissioned`), colored marker dot, linked applications, and description indicator, matching the Logbook tree. Marked databases are sorted first and the search box also matches application names, status labels, and notes.
- **Map overlay and isolation toggles off by default with availability badges:** **Unmapped external nodes**, **Active session bridges**, and **Hide isolated nodes** now start unchecked for a cleaner initial view. Whenever there is data available to reveal or hide, a colored badge with the exact count appears next to the toggle so you can see at a glance which options have information to show.

## v2.28.0

### Español
- **Contraseñas de servidores y claves de IA protegidas con la frase maestra:** cuando activas la frase maestra, tus contraseñas de servidores guardadas y claves de IA pasan a guardarse cifradas dentro de la bóveda local y se eliminan automáticamente del Administrador de Credenciales de Windows. Al bloquear TejonMap ningún otro programa del mismo usuario puede leerlas; si ya tenías frase maestra activa, la migración ocurre automáticamente al desbloquear. Si más adelante desactivas la frase maestra, tus credenciales se restauran de forma segura antes de quitar la protección.

### English
- **Server passwords and AI API keys protected by the master passphrase:** when a master passphrase is enabled, saved database server passwords and AI API keys are now stored encrypted inside the local vault and automatically removed from Windows Credential Manager. While TejonMap is locked, no other program running under the same user account can read them; existing passphrase users are migrated automatically on unlock. If you later disable the master passphrase, your saved credentials are safely restored before protection is removed.

## v2.27.0

### Español
- **Búsqueda exacta o parcial en el Explorador:** ahora puedes alternar entre **Contiene** (búsqueda parcial) y **Palabra exacta** (coincidencia de identificador o palabra completa, evitando que `app_id` traiga `sub_app_id`) sobre tablas, columnas, rutinas SQL y notas.
- **Rastreo de origen y uso de columnas:** desde cualquier columna en el detalle de una tabla o en los resultados de búsqueda del Explorador puedes abrir **Rastrear** para ver al instante sus claves foráneas, posibles tablas catálogo/origen inferidas sin FK (por `JOIN` en procedimientos, PK coincidente o nombre de tabla similar, destacando sus columnas descriptivas como `Nombre` o `Descripcion`), otras tablas que comparten la columna y las rutinas que la utilizan.
- **Lista de bases de datos enriquecida en el Explorador:** la lista con buscador del Explorador ahora muestra en cada base de datos su estado operativo (Activa, Pruebas, Respaldo, Sin uso, Obsoleta, Dada de baja), las aplicaciones vinculadas y el indicador de descripción, y permite filtrar también por estado, aplicación o nota.
- **Clic más cómodo en el árbol de la Bitácora:** hacer clic sobre una base de datos en el árbol del catálogo selecciona su ficha a la derecha sin desplegar automáticamente sus tablas y rutinas; para expandir o contraer el contenido basta usar la flecha o hacer doble clic.

### English
- **Exact-word and contains search in Explorer:** you can now switch between **Contains** (substring match) and **Exact word** (whole identifier or word match, so searching `app_id` does not return `sub_app_id`) across tables, columns, SQL routines, and notes.
- **Column origin and usage tracing:** click **Trace** on any column in Explorer's table detail or search results to inspect declared foreign keys, likely lookup/origin tables even without FKs (detected via `JOIN` clauses in routines, matching primary keys, or similar table names, highlighting descriptive columns such as `Name` or `Description`), sibling tables sharing the column, and referencing routines.
- **Richer database list in Explorer:** Explorer's searchable database list now displays each database's operational status (Active, Testing, Backup, Unused, Deprecated, Decommissioned), linked applications, and description indicator, and lets you filter by status, application name, or note text.
- **Cleaner database clicks in the Logbook tree:** single-clicking a database in the Logbook catalog tree now selects its sheet on the right without auto-expanding its tables and routines; use the chevron or double-click whenever you want to expand its contents.

## v2.26.7

### Español
- **Pantallas grandes más fluidas y sin cortes silenciosos:** el árbol del catálogo en la Bitácora y la Lente de Permisos en el Explorador ahora muestran 200 elementos por sección con botón «Mostrar más» y cálculos memorizados para evitar bloqueos con miles de tablas o cuentas; además se agregaron botones «Mostrar más» e indicadores `+N` en reportes de cambios, visor histórico de líneas base, selector de aplicaciones de la Bitácora y resumen por base de datos.
- **Accesibilidad, teclado y confirmaciones seguras:** todos los diálogos pendientes (formularios de Aplicaciones, selector de activos, creación/edición de líneas base, opciones de escaneo, importación de borradores, vista ampliada de capturas y Vista rápida del Mapa) ahora cierran con `Esc` y gestionan el foco correctamente; el selector «Vincular aplicación» en la Bitácora responde a flechas, `Enter` y `Tab`; los botones de solo icono y carpetas de favoritos muestran etiquetas y ayudas accesibles; y quitar un activo, desvincular una aplicación desde la Bitácora o borrar la clave de IA ahora piden confirmación y muestran errores dentro del diálogo.
- **Diagramas, fechas locales y detalles de interfaz corregidos:** las fechas en Actividad del servidor, detalle de objeto, banner de espacio importado y Accesos & Cuentas se muestran en tu horario local; «Compartido ×N» en Cascada cuenta orígenes distintos y no flechas repetidas; la exportación PNG/SVG ya no recorta nombres largos a 30 caracteres, traduce sus etiquetas y leyendas, avisa en la imagen cuando la cascada está recortada y recomienda SVG si el PNG pierde nitidez; «Identificar BD desde código» conserva el texto pegado al abrir un resultado; las criticidades y roles de uso aparecen traducidos; el Constructor de Contexto IA omite el resumen Markdown en formatos JSON o Mermaid y actualiza sus textos a las pestañas actuales; y en Aplicaciones se corrigen el estado vacío con filtros, el selector de Cobertura y el botón «+ Contexto IA» cuando solo hay cuentas.
- **Ayuda actualizada y sitio adaptado a móvil:** el Centro de Ayuda integrado y la guía web se actualizaron con las pestañas de Accesos & Cuentas, grupos de favoritos, permisos agrupados, Vista rápida, exportación PNG/SVG, aplicaciones vinculadas y conversión de etiquetas desde la Bitácora, y cuándo conviene un escaneo completo; y el sitio web ya no desborda horizontalmente en pantallas de teléfono (375 px).

### English
- **Smoother large views with no silent truncation:** the Logbook catalog tree and Explorer Permission Lens now paginate at 200 items per section with "Show more" buttons and memoized calculations to avoid freezes with thousands of tables or accounts; and "Show more" buttons or `+N` overflow badges were added across diff reports, the baseline inspector, the Logbook app picker, and the database overview.
- **Accessibility, keyboard navigation, and safe confirmations:** all remaining modals (Applications form, asset picker, baseline create/edit, scan options, draft import, help screenshot lightbox, and Map Quick Peek) now support `Esc` and proper focus management; the Logbook "Link application" picker supports arrow keys, `Enter`, and `Tab`; icon-only buttons and bookmark folders include accessible labels and tooltips; and removing an asset, unlinking an app from Logbook, or deleting an AI API key now ask for confirmation and surface errors inside the dialog.
- **Diagrams, local timestamps, and UI polish:** timestamps in Server Activity, Object Detail, imported workspace banners, and Access & Accounts now render in local time; "Shared ×N" in Cascade counts distinct source nodes rather than parallel edges; PNG/SVG diagram export preserves long names without 30-character clipping, localizes labels and legends, shows a truncation banner when a cascade is capped, and recommends SVG if a huge PNG is scaled down; "Identify DB from code" preserves pasted text when opening a match; criticality and usage roles are translated; AI Context Builder omits Markdown diffs in JSON/Mermaid formats and updates stale step copy to match the current tabs; and Applications fixes filtered empty states, unfiltered Coverage pickers, and "+ AI Context" for account-only apps.
- **Updated Help Center and mobile-friendly website:** both the in-app Help Center and web guide now document Access & Accounts tabs, bookmark groups, grouped permissions, Quick Peek, PNG/SVG export, Logbook app linking and label conversion, and when to run a full scan; and the website header now fits cleanly on 375 px mobile screens without horizontal overflow.

## v2.26.6

### Español
- **Comparaciones más fieles entre líneas base y ambientes:** ahora se distinguen las funciones sobrecargadas de PostgreSQL (con igual nombre y distinta firma), se respetan mayúsculas y minúsculas en PostgreSQL y en bases/tablas sensibles a mayúsculas de MySQL en Linux y SQL Server sin alterar identificadores previos, se evitan falsos cambios críticos en permisos a nivel de base (`CONNECT`) al comparar ambientes distintos (como DESA vs. PROD), se detectan cambios en el SQL de vistas mediante hash de definición (mostrando aviso cuando se comparan líneas base anteriores sin hash) y se corrigió un cierre inesperado al comparar código con caracteres Unicode especiales.
- **Cascada de ejecución y referencias entre bases más precisas:** se detectan correctamente escrituras entre bases en SQL Server (`INSERT INTO B.dbo.T(col)`, `MERGE`, `DELETE`, `B..T`, `TRUNCATE TABLE`) y llamadas `EXEC B..sp`, se eliminaron las escrituras falsas sobre tablas locales con el mismo nombre, se corrigen triggers con nombres entre comillas en PostgreSQL, identificadores especiales y `CALL` sin paréntesis en MySQL/MariaDB y triggers cifrados en SQL Server, y se muestra un aviso claro y traducido cuando la cascada se recorta por límite de nodos o profundidad.
- **Historial, uso real y búsqueda desde código sin pérdidas ni cortes silenciosos:** los filtros de fecha y las etiquetas sugeridas de líneas base ahora usan el día local completo en vez de UTC; «Guardar línea base» desde la Bitácora abre preseleccionado desde la primera vez; «Re-escanear y luego guardar» acepta escaneos parciales con aviso y no queda esperando en escaneos rápidos; volver desde «Líneas base» ya no reemplaza la comparación actual; los contadores de uso conservan el máximo dentro del mismo periodo y solo reinician a cero cuando hay un reinicio más reciente del servidor; las estadísticas no leídas se muestran como «Uso desconocido» en lugar de «Sin actividad»; «Identificar BD desde código» reconoce `base.tabla` en MySQL, conserva nombres entre corchetes con espacios y avisa cuando alcanza los topes; y se eliminaron los límites silenciosos en la lista y exportación de líneas base y en la búsqueda de código largo en la Bitácora.
- **Preguntar a la IA y Consultas siempre sincronizados:** las respuestas de la IA en la Bitácora quedan asociadas a su base/objeto de origen al cambiar de elemento o abrir una consulta, sin descartar respuestas en curso si editas la pregunta mientras espera; y el módulo de Consultas refleja de inmediato el estado de auditoría actualizado tras auditar un servidor.

### English
- **More accurate baseline and environment comparisons:** PostgreSQL overloaded routines (same name, different signature) are now tracked distinctly; case sensitivity is respected in PostgreSQL and in case-sensitive MySQL on Linux / SQL Server catalogs without changing existing IDs; comparing different environments (such as DEV vs. PROD) no longer flags identical database-level permissions (`CONNECT`) as breaking changes; view SQL changes are detected via definition hashes (with a clear notice when comparing legacy baselines without hashes); and a crash when diffing SQL with special Unicode characters has been fixed.
- **More accurate execution cascades and cross-database references:** SQL Server cross-database writes (`INSERT INTO B.dbo.T(col)`, `MERGE`, `DELETE`, `B..T`, `TRUNCATE TABLE`) and `EXEC B..sp` calls are now detected; false writes on same-named local tables are eliminated; PostgreSQL quoted trigger tables, MySQL/MariaDB special identifiers and parentheseless `CALL`, and encrypted SQL Server triggers are now handled properly; and cascade truncation by node or depth limit now shows a clear localized warning in both the panel and the map.
- **Reliable history, usage stats, and code-based DB matching without silent caps:** baseline date filters and suggested labels now use your local day instead of UTC; "Save baseline" from Logbook pre-fills cleanly on the first open; "Re-scan and save" accepts partial scans with a warning and no longer hangs on fast scans; returning from Baselines no longer overwrites your current comparison; usage counters preserve the maximum within the same period and only reset to zero after a newer server reset; unreadable usage stats now show as "Usage unknown" rather than "No activity"; "Identify DB from code" matches MySQL `db.table`, preserves bracketed names with spaces, and warns when limits are reached; and silent caps on baseline listing, bundle exports, and long routine search in Logbook have been removed.
- **Ask AI and Queries stay in sync:** AI answers in Logbook stay bound to their originating database/object when switching nodes or opening SQL as a query, without discarding in-flight responses if you edit the prompt while waiting; and the Queries module immediately reflects updated server audit status after auditing a server.

## v2.26.5

### Español
- **Identidades de cuentas y roles más precisas en Accesos & Cuentas:** en SQL Server los usuarios de base de datos ahora se vinculan a su login real mediante su identificador interno (SID), incluso si tienen nombres distintos, evitando unir cuentas diferentes, huérfanas o sin login solo por coincidencia de nombre; los escaneos anteriores sin SID muestran un aviso para volver a escanear; la agrupación distingue tipo, SID y mayúsculas/minúsculas fuera de SQL Server; y las explicaciones de roles ahora respetan el motor y el ámbito (advirtiendo expresamente que `securityadmin` y `db_securityadmin` permiten escalar privilegios).
- **Visibilidad completa y clasificación fiel de permisos:** los permisos `DENY` ya nunca quedan ocultos por el límite de 200 filas ni en la vista agrupada ni en la tabla detallada (con contadores sobre el total real); los privilegios sensibles como `FILE`, `RELOAD`, `SHUTDOWN`, `PROXY`, `BACKUP DATABASE`, `UNMASK` o `EXECUTE ANY EXTERNAL SCRIPT` ahora se clasifican en su nivel real en vez de aparecer como «acceso operativo básico», y cualquier permiso no reconocido se señala para revisión manual; además ahora se capturan permisos por columna en SQL Server, PostgreSQL y MySQL/MariaDB, permisos por esquema y reglas `NOINHERIT` / opciones `INHERIT`, `SET` y `ADMIN` de PostgreSQL 16+, y permisos globales, dinámicos y de proxy en MySQL.
- **Catálogo de accesos siempre actualizado y resguardado:** los escaneos normales ahora actualizan siempre usuarios, roles y permisos de cada base aunque no haya cambiado la estructura de tablas, y la detección de cambios reconoce también vistas redefinidas, triggers reemplazados, enums, restricciones y permisos por tabla; en MySQL un error temporal o una cuenta con permisos limitados ya no borra las cuentas guardadas; la vista abierta de Accesos & Cuentas se refresca automáticamente al terminar un escaneo o importación sin servir caché desactualizada; y al borrar un responsable heredado se muestra su origen con confirmación y ya no se hereda incorrectamente entre roles de servidor y de base.
- **Errores claros en vez de listas vacías y protección ante respuestas tardías:** la Vista rápida del mapa, el código fuente de rutinas, las consultas, la comparación de líneas base y las opciones de escaneo ahora muestran un mensaje de error con botón «Reintentar» cuando falla la carga en vez de aparentar que no hay datos; y en Accesos & Cuentas se evita que respuestas lentas o guardados de responsable sobrescriban la cuenta seleccionada actualmente.

### English
- **More accurate account and role identities in Access & Accounts:** SQL Server database users are now linked to their real server login by internal SID even when names differ, preventing unrelated, orphaned, or loginless accounts from being merged by name alone; older scans without SID show a prompt to re-scan; grouping now accounts for principal type, SID, and case sensitivity outside SQL Server; and role explanations now depend on the engine and scope (explicitly warning that `securityadmin` and `db_securityadmin` allow privilege escalation).
- **Complete permission visibility and accurate classification:** `DENY` entries are never hidden behind the 200-row cap in either grouped or detailed table views (with counts reflecting the full total); high-impact privileges such as `FILE`, `RELOAD`, `SHUTDOWN`, `PROXY`, `BACKUP DATABASE`, `UNMASK`, and `EXECUTE ANY EXTERNAL SCRIPT` are now classified in their real risk group instead of «basic operational access», with unrecognized permissions clearly flagged for manual review; and scans now capture column-level permissions in SQL Server, PostgreSQL, and MySQL/MariaDB, schema permissions plus `NOINHERIT` and PostgreSQL 16+ `INHERIT`/`SET`/`ADMIN` options, and MySQL global, dynamic, and proxy privileges.
- **Always up-to-date access catalog and safe fallbacks:** normal scans now always refresh database users, roles, and permissions even when table structure is unchanged, and change detection now covers redefined views, replaced triggers, enums, constraints, and table permissions; in MySQL, timeouts or restricted-account fallbacks no longer wipe previously saved accounts or permissions; open Access & Accounts views refresh automatically after scans or imports without serving stale cache; and clearing an inherited owner shows its origin with confirmation and stops incorrectly inheriting custody from server roles onto database roles.
- **Clear error feedback instead of empty states and stale-response protection:** map quick-peek, routine source, query editor, baseline comparison, and scan options now display an error banner with a Retry button on load failures instead of showing an empty list; and Access & Accounts prevents slow responses or custody saves from overwriting the currently selected account.

## v2.26.4

### Español
- **Protección del catálogo local frente a paquetes vacíos y escaneos limitados:** importar un paquete con una base vacía o inaccesible ya no sobrescribe el catálogo local (y muestra una advertencia en la vista previa), y escanear con una cuenta que ve menos bases (o ninguna) ya no borra el catálogo existente sino que marca las bases ausentes como no visibles en el último escaneo y permite eliminarlas solo con confirmación explícita.
- **Respaldos de actualización atómicos y limpieza completa de espacios:** el respaldo previo a una migración de la bóveda se escribe de forma atómica, aborta la actualización con un error claro si el respaldo falla y limpia sus archivos de respaldo previos cuando eliminas un espacio de trabajo.
- **Edición segura en Bitácora, Explorador, Consultas y grupos de favoritos:** la Bitácora pregunta antes de descartar cambios sin guardar y evita que un guardado lento o la conversión de etiquetas afecte a otro elemento seleccionado; el Explorador protege las notas ante cambios rápidos y permite borrar una nota existente dejándola vacía; el botón «Editar» desde el ejecutor de consultas conserva el SQL modificado; y renombrar grupos de favoritos pide confirmación antes de fusionar o desagrupar e informa resultados parciales.
- **Vínculos de Aplicaciones & Servicios más confiables:** unificar etiquetas antiguas o fusionar paquetes ya no sobrescribe roles, nombres ni notas de vínculos existentes, distingue correctamente nombres como `C#` y `C++`, reutiliza aplicaciones existentes al variar solo tildes, informa etiquetas omitidas, evita guardar en la aplicación equivocada ante respuestas tardías y en el selector de activos limpia resultados anteriores, muestra errores reales, indica totales exactos más allá de 120 elementos y marca los activos ya vinculados.

### English
- **Local catalog protection against empty bundles and narrower scans:** importing a bundle with an empty or inaccessible database no longer wipes your local catalog (and warns in the preview), and scanning with an account that sees fewer databases (or none) no longer deletes existing catalog data—instead marking missing databases as not visible in the last scan with explicit confirmation to remove them.
- **Atomic pre-migration backups and cleaner workspace removal:** vault pre-migration backups are now written atomically, abort the migration with a clear error if backup creation fails, and are cleaned up automatically when deleting a workspace.
- **Safer editing across Logbook, Explorer, Queries, and bookmark groups:** Logbook prompts before discarding unsaved edits and prevents slow saves or label promotions from modifying another selected item; Explorer protects notes across rapid switches and lets you clear an existing note by saving it empty; clicking Edit from the query runner keeps your modified SQL; and renaming bookmark groups asks for confirmation before merging or ungrouping while reporting partial progress.
- **More reliable Applications & Services links:** unifying legacy labels or merging bundles no longer overwrites existing asset roles, display names, or notes, keeps names like `C#` and `C++` distinct, matches accent-equivalent existing applications, reports skipped labels, prevents writing into the wrong application on slow responses, and updates the asset picker to clear stale rows, surface load errors, show accurate totals past 120 items, and mark already-linked assets.

## v2.26.3

### Español
- **Limpieza más completa de secretos y contraseñas:** al consultar a la IA, exportar paquetes, generar reportes o guardar auditorías, ahora también se ocultan contraseñas en `IDENTIFIED WITH ... BY`, bloques `$$...$$` de PostgreSQL, `sp_addlinkedsrvlogin`, banderas `-P` de comandos, encabezados `Authorization: Bearer`, claves `AccountKey` / `sig` / `secret_key` / `private_key` / `passphrase` y valores de credenciales dentro de `INSERT`.
- **Anonimización sin fugas en paquetes, reportes de cambios, preguntas a la IA y exportaciones:** al anonimizar hosts o con la política corporativa activa, los paquetes `.tejonmap`, los reportes de cambios (Markdown, HTML, JSON y fragmento IA), las preguntas a la IA, los reportes de Aplicaciones & Servicios, las consultas guardadas exportadas y las exportaciones de Accesos & Cuentas ahora ocultan también nombres de servidores vinculados, cuentas de dominio (`DOMINIO\usuario`), `EXECUTE AS`, correos, etiquetas, marcadores, presets y cuentas de líneas base, manteniendo intacta la correspondencia al importar.
- **Protección más segura de políticas corporativas, claves de IA y enlaces de actualización:** si el archivo o registro de política corporativa es inválido, el modo seguro ahora activa también el bloqueo de IA remota, la anonimización obligatoria de hosts y TLS estricto; la clave de IA queda ligada a su dirección normalizada para no enviarse nunca a otro servidor si se cambia la URL; y la validación de enlaces de publicación rechaza rutas manipuladas con `/../` o codificaciones equivalentes.

### English
- **More thorough secret and password redaction:** when asking AI, exporting packages, generating reports, or recording audits, TejonMap now also scrubs passwords in `IDENTIFIED WITH ... BY`, PostgreSQL `$$...$$` literals, `sp_addlinkedsrvlogin`, CLI `-P` flags, `Authorization: Bearer` headers, `AccountKey` / `sig` / `secret_key` / `private_key` / `passphrase` values, and credential literals inside `INSERT` statements.
- **Leak-free anonymization across packages, diff reports, AI questions, and exports:** when host anonymization or enterprise redaction policy is active, `.tejonmap` packages, diff reports (Markdown, HTML, JSON, and AI brief), AI catalog questions, Applications & Services reports, exported saved queries, and Access & Accounts exports now also redact linked server names, domain accounts (`DOMAIN\user`), `EXECUTE AS` principals, emails, tags, bookmarks, presets, and baseline accounts while keeping keys aligned on import.
- **Stronger enterprise policy fail-safe, AI key binding, and release URL checks:** an invalid enterprise policy file or registry entry now also enables remote AI blocking, mandatory host redaction, and strict TLS; saved AI API keys stay bound to their normalized base URL so changing the endpoint never sends the previous key to a different server; and release page URL validation rejects `/../` and encoded path-traversal sequences.

## v2.26.2

### Español
- **Protección de solo lectura más estricta en MySQL, MariaDB y SQL Server:** se reforzó el filtro de consultas para bloquear trucos con comentarios y caracteres nulos, funciones administrativas o de lectura de archivos del servidor, incrementos de secuencias y referencias de 4 partes a servidores vinculados, a la vez que se permiten consultas normales con columnas llamadas `lock`, `backup` o `dblink_conn` y se muestra un aviso más claro cuando una palabra reservada requiere comillas.
- **Límite de tiempo en el servidor y sesión en modo solo lectura para MySQL y MariaDB:** las consultas pesadas ahora se detienen también del lado del servidor al cumplirse el tiempo límite, evitando que queden consumiendo recursos en segundo plano.
- **Auditoría de cuentas y script recomendado corregidos en MySQL y MariaDB:** las cuentas con privilegios administrativos o con roles de escritura ya no aparecen como seguras en verde, el script recomendado genera sentencias válidas por tabla escapando `_` y `%` en nombres de bases, y ya no exige permisos inexistentes en MySQL 8.0.0–8.0.19 ni marca error cuando la cuenta ya tiene `SELECT` global.
- **Escaneo más seguro y liviano en SQL Server, MySQL y MariaDB:** en SQL Server ahora se omiten por defecto las bases en modo `SINGLE_USER` o con `AUTO_CLOSE` activo (con aviso claro) para no ocupar su única conexión ni despertarlas; en MySQL y MariaDB la lista de bases ya no abre todas las tablas al listar y calcula los tamaños aparte con límite de tiempo.

### English
- **Stricter read-only protection across MySQL, MariaDB, and SQL Server:** strengthened the query guard to block comment-smuggling tricks, null bytes, server-side administrative or file-reading functions, sequence increments, and 4-part linked-server references, while allowing normal queries with columns named `lock`, `backup`, or `dblink_conn` and giving clearer guidance when a reserved word needs quoting.
- **Server-side timeout and read-only session mode for MySQL and MariaDB:** heavy queries are now also aborted on the server when the timeout is reached, preventing runaway queries from continuing in the background.
- **More accurate account audit and recommended script for MySQL and MariaDB:** accounts holding administrative privileges or write-capable roles are no longer reported as safe green, the recommended script now emits valid per-table statements escaping `_` and `%` in database names, and it no longer asks for nonexistent tables on MySQL 8.0.0–8.0.19 or flags missing routine permissions when global `SELECT` is already granted.
- **Safer, lighter scanning on SQL Server, MySQL, and MariaDB:** SQL Server scans now skip `SINGLE_USER` and `AUTO_CLOSE` databases by default (with a clear warning) to avoid taking their only connection or waking them; MySQL and MariaDB database listing no longer opens every table and loads database sizes separately with a bounded timeout.

## v2.26.1

### Español
- **Carga y navegación mucho más rápidas en Accesos & Cuentas:** al abrir servidores con decenas o cientos de bases de datos y miles de procedimientos almacenados, la lista de cuentas y roles aparece casi al instante y cambiar entre cuentas para revisar sus bases, permisos y SPs responde en milisegundos sin releer todo el servidor en cada clic.

### English
- **Much faster loading and switching in Access & Accounts:** on servers with dozens or hundreds of databases and thousands of stored procedures, the accounts and roles list now appears almost immediately and switching between accounts to inspect their databases, permissions, and stored procedures responds in milliseconds without re-reading the whole server on every click.

## v2.26.0

### Español
- **Unificación de aplicaciones entre Bitácora y Aplicaciones & Servicios (sin repetir datos):** en la ficha de cualquier servidor, base de datos, tabla o procedimiento de la **Bitácora**, ahora dispones de un bloque **Aplicaciones vinculadas** conectado directamente a **Aplicaciones & Servicios**. Puedes vincular aplicaciones existentes, crear y vincular una nueva en el momento, desvincularla o hacer clic en su insignia para abrir su ficha completa, mientras conservas por separado el campo **Etiqueta corta (opcional)** para alias locales.
- **Sincronización automática en el árbol, resumen, búsqueda y selectores de BD:** las aplicaciones vinculadas aparecen automáticamente en el árbol del catálogo, en las tarjetas de **Resumen por BD**, en la búsqueda de la **Bitácora** y junto al nombre de cada base en los selectores de **Consultas** (sin duplicar si ya existía una etiqueta idéntica).
- **Conversión en un clic de etiquetas antiguas:** si ya tenías elementos marcados con el campo anterior de aplicación en la **Bitácora**, puedes convertirlos individualmente o en lote con un solo clic en vínculos reales de **Aplicaciones & Servicios**, conservando tus favoritos, marcadores, estados y notas.

### English
- **Unified Applications across Logbook and Applications & Services (no duplicate entry):** in the **Logbook** inspector for any server, database, table, or routine, a dedicated **Linked applications** section now connects directly to **Applications & Services**. Link existing applications, create and link a new one on the fly, unlink it, or click its badge to jump straight to its full profile—while keeping the **Short label (optional)** field separate for local aliases.
- **Automatic sync across tree, overview, search, and DB pickers:** linked applications now show up automatically in the catalog tree, **Database Overview** cards, **Logbook** full-text search, and next to database names in **Queries** dropdowns (deduplicated against matching short labels).
- **One-click upgrade for legacy labels:** existing Logbook items tagged with legacy application labels can be promoted individually or unified in one click into real **Applications & Services** links while preserving all favorites, markers, statuses, and notes.

## v2.25.0

### Español
- **Cascada SQL más limpia y sin falsos ciclos:** cuando varios procedimientos almacenados o ramas tocan la misma tabla o función sin formar una recursión real, ya no se marcan erróneamente como `(CICLO)` y ahora muestran una insignia **`Compartido ×N`**. Además, el diagrama usa curvas suaves con mayor separación entre tarjetas y oculta automáticamente las etiquetas repetitivas en grafos densos (con interruptor **Etiquetas** para mostrarlas todas cuando lo necesites).
- **Vista rápida emergente con clic derecho en el Mapa y en Cascada SQL:** al hacer clic derecho (o usar el botón `⋮`) sobre cualquier tabla, vista, procedimiento, función o trigger en el **Mapa de Arquitectura** o en **Cascada SQL**, puedes abrir una **Vista rápida** en ventana emergente para revisar sus columnas, llaves primarias y foráneas, código SQL con buscador, cuentas con acceso agrupadas y notas de la Bitácora, sin salir ni alterar tu diagrama actual.
- **Exportar diagramas como imagen PNG y SVG 100% offline:** tanto el **Mapa de Arquitectura** (Niveles 1, 2 y 3) como **Cascada SQL** incluyen ahora botones **PNG** y **SVG** en su barra superior para guardar el diagrama completo sin recortes, con título y leyenda, listo para compartir en documentación o reportes.

### English
- **Cleaner SQL Cascade without false cycles:** when multiple stored procedures or branches touch the same table or function without forming an actual loop, those links are no longer falsely labeled `(CYCLE)` and instead display a **`Shared ×N`** badge. The diagram now uses smooth bezier curves with wider card spacing and automatically hides repetitive edge labels on dense graphs (with a **Labels** toggle to reveal them all on demand).
- **Right-click Quick-Peek pop-up in Architecture Map and SQL Cascade:** right-clicking (or clicking the `⋮` menu button on) any table, view, stored procedure, function, or trigger in the **Architecture Map** or **SQL Cascade** lets you open a **Quick Peek** modal to inspect its columns, primary and foreign keys, searchable SQL definition, grouped account permissions, and Logbook notes—without leaving or disturbing your current diagram view.
- **100% offline PNG and SVG diagram export:** both the **Architecture Map** (Levels 1, 2, and 3) and **SQL Cascade** now include **PNG** and **SVG** buttons in their toolbar to save the full unclipped diagram with title and legend, ready for documentation and reports.

## v2.24.0

### Español
- **Favoritos y marcados organizados por grupos en el Explorador:** cuando guardas muchos favoritos o marcados, ahora se agrupan en carpetas colapsables con contador, chips rápidos para filtrar por grupo y control de **Expandir todo / Colapsar todo**. Desde el mismo panel puedes renombrar un grupo completo en un clic, mover un elemento a otro grupo sin abrirlo y aprovechar el autocompletado de grupos existentes al marcar nuevas tablas o procedimientos.
- **Cuentas y roles ordenados con permisos agrupados y explicación clara:** en la **Lente de Permisos** y en la ficha de procedimientos almacenados del **Explorador**, las cuentas y roles se separan con claridad y los permisos se agrupan automáticamente por tipo de acceso (**Bloqueos DENY**, **Administración y control**, **Escritura de datos**, **Ejecución de SPs**, **Solo lectura** y **Conexión**), mostrando en lenguaje simple qué implica cada grupo y qué otorga cada rol estándar (como `db_datareader`, `db_datawriter`, `db_owner`, `sysadmin` o `pg_monitor`), con interruptor opcional para volver a la tabla detallada.

### English
- **Grouped Favorites & Bookmarks in the Explorer:** large bookmark collections are now organized into collapsible group folders with counts, quick group filter chips, and an **Expand all / Collapse all** toggle. You can rename an entire group in one click, move individual items between groups inline, and use autocomplete for existing groups when bookmarking tables or routines.
- **Cleaner Accounts & Roles with grouped permissions and plain-language meanings:** in the Explorer's **Permission Lens** and stored procedure viewer, accounts and roles are clearly separated and permissions are grouped by access category (**Explicit DENY blocks**, **Administration & control**, **Data write**, **SP & function execution**, **Read-only**, and **Connection**), explaining what each access group and built-in role (such as `db_datareader`, `db_datawriter`, `db_owner`, `sysadmin`, or `pg_monitor`) grants, with an optional toggle to switch back to the detailed flat table.

## v2.23.0

### Español
- **Credenciales repetidas unificadas y distinción clara entre Login y Usuario de BD:** en **Accesos & Cuentas**, TejonMap ahora agrupa automáticamente los usuarios de base de datos bajo su Login de servidor homónimo y unifica credenciales idénticas repetidas en múltiples bases (con un interruptor opcional si necesitas revisar las filas individuales por base), mostrando con etiquetas claras qué es un **Login de servidor** y qué es un **Usuario de BD**.
- **Cuentas y Roles en pestañas separadas con significado en lenguaje simple:** el módulo ahora divide la consulta en **Cuentas**, **Roles** y **Por objeto**. En la pestaña **Roles** ves cuántos miembros pertenecen a cada rol y qué nivel de acceso otorga cada rol estándar (como `db_datareader`, `db_datawriter`, `db_owner`, `sysadmin` o `pg_monitor`).
- **Contadores claros de total frente a filtradas:** la barra superior de resultados muestra siempre el total real de cuentas o roles y, al aplicar filtros, indica exactamente cuántas quedan visibles, cuántas quedaron ocultas por filtro y cuántas repetidas fueron unificadas.
- **Nuevo panel «Bases» para servidores con más de 100 bases de datos:** el desglose de acceso por base de datos cuenta ahora con su propia pestaña ordenada con resumen por nivel de acceso, buscador rápido, ordenamiento y tabla compacta; al hacer clic en una base se filtran directamente sus permisos y procedimientos asociados.

### English
- **Unified duplicate credentials and clear Login vs. DB User distinction:** in **Access & Accounts**, TejonMap now automatically folds database users under their matching server login and consolidates identical repeated credentials across multiple databases (with an optional toggle when you want to inspect raw per-database rows), clearly labeling **Server login** vs. **DB user**.
- **Separate Accounts and Roles tabs with plain-language role meanings:** the view now separates **Accounts**, **Roles**, and **By object**. The **Roles** tab shows member counts and explains in plain language what access each built-in role grants (such as `db_datareader`, `db_datawriter`, `db_owner`, `sysadmin`, or `pg_monitor`).
- **Clear total vs. filtered counters:** the summary bar always shows the unfiltered total of accounts or roles and, when filters are active, displays how many remain, how many were filtered out, and how many duplicate rows were unified.
- **Redesigned "Databases" breakdown for servers with 100+ databases:** per-database access now lives in its own dedicated tab with level summary pills, instant search, sorting, and a compact scrollable table; clicking any database filters that account's permissions and stored procedures directly.

## v2.22.1

### Español
- **Buscador rápido de bases de datos al vincular activos en «Aplicaciones & Servicios»:** al vincular activos desde un servidor con decenas o cientos de bases de datos, ahora dispones de un mini buscador instantáneo y una lista rápida con casillas para filtrar por nombre, marcar varias bases completas en un clic o abrir directamente sus tablas y procedimientos.

### English
- **Quick database search when linking assets in "Applications & Services":** when linking assets from a server with dozens or hundreds of databases, you now have an instant mini search box and quick-pick list with checkboxes to filter by name, link multiple whole databases in one click, or jump straight into browsing their tables and routines.

## v2.22.0

### Español
- **Aplicaciones impactadas en Cascada SQL:** al trazar una cadena multi-salto desde el **Explorador** o el **Mapa de Arquitectura**, TejonMap ahora muestra automáticamente qué aplicaciones y servicios mapeados se ven afectados (tanto por vínculo directo sobre tablas o rutinas como por base de datos o servidor), con insignias clicables para abrir directamente su ficha en **Aplicaciones & Servicios**.
- **Aplicaciones impactadas en Historial & Cambios y sus exportaciones:** al comparar dos líneas base o contrastar un ambiente contra otro (ej. DESA vs. PROD), el reporte muestra un bloque de **Aplicaciones impactadas** con el conteo de cambios críticos y de atención por servicio, e incluye automáticamente esta sección en las exportaciones a **Markdown**, **HTML autocontenido**, **JSON** y **Constructor de Contexto IA** (respetando la anonimización de hosts).
- **Filtro por rango de fechas en Historial & Cambios:** filtra tus líneas base guardadas con selectores explícitos **Desde / Hasta** o con los accesos rápidos **Últimos 7 días** y **Últimos 30 días**, manteniendo siempre todas tus líneas base disponibles en el comparador.
- **Capturas reales actualizadas de los 11 módulos:** el **Centro de Ayuda** integrado y el sitio web oficial incorporan capturas actualizadas de toda la interfaz, incluyendo el nuevo módulo **Aplicaciones & Servicios**, los paneles reorganizados con pestañas y los filtros por fecha.

### English
- **Impacted applications in SQL Cascade:** when tracing a multi-hop execution chain from the **Explorer** or the **Architecture Map**, TejonMap now automatically surfaces which mapped applications and services are affected (by direct table/routine link, database, or server), with clickable badges that jump straight to their profile in **Applications & Services**.
- **Impacted applications in History & Drift and exported reports:** when comparing baselines or cross-checking environments (e.g. DEV vs. PROD), the diff report displays an **Impacted applications** panel with per-service breaking and warning counts, and automatically includes this breakdown in **Markdown**, **standalone HTML**, **JSON**, and **AI Context Builder** exports (respecting host anonymization).
- **Date-range filtering in History & Drift:** narrow saved baselines with explicit **From / To** date pickers or one-click **Last 7 days** and **Last 30 days** presets while keeping the full baseline catalog available in the comparator.
- **Refreshed real UI screenshots across all 11 modules:** the built-in **Help Center** and official website now feature updated screenshots across the entire app, including the new **Applications & Services** module, redesigned tabbed views, and date-range filters.

## v2.21.0

### Español
- **Nuevo módulo «Aplicaciones & Servicios»:** categoriza y documenta qué servidores, bases de datos, tablas, vistas, procedimientos, cuentas y sistemas externos utiliza cada aplicación, plataforma o servicio — aunque estén repartidos en múltiples servidores y motores. Incluye clasificación por tipo, entorno, criticidad, ciclo de vida, responsable, repositorio, etiquetas y notas cifradas localmente, además de roles de uso por activo que sobreviven a re-escaneos.
- **Descubrimiento 100 % offline de activos sugeridos:** dentro de cada aplicación, la pestaña **Descubrir sugerencias** analiza el catálogo local, las notas existentes de la Bitácora, la custodia de cuentas y las sesiones capturadas para proponer activos relacionados y vincularlos en lote en un clic.
- **Matriz de activos compartidos, cobertura y acciones rápidas:** la pestaña **Activos compartidos & Cobertura** muestra qué tablas, rutinas o BDs son utilizadas por 2 o más aplicaciones (radio de impacto compartido) y qué bases de usuario aún no tienen aplicación asignada. Desde cualquier aplicación puedes enviar su huella completa al **Constructor de Contexto IA** en un clic, exportar su ficha en Markdown y ver chips clicables de aplicaciones asociadas en el Explorador.
- **Portabilidad en Paquetes de Equipo (`.tejonmap`):** tus aplicaciones y activos mapeados se exportan (respetando la anonimización de hosts), se remapean automáticamente al importar en otro equipo y se fusionan sin sobrescribir notas locales.
- **Actualizaciones más seguras y correcciones visuales:** antes de aplicar migraciones tras saltar entre versiones, TejonMap crea un respaldo automático de seguridad de tu base local; en el **Explorador**, hacer clic en un marcador de base de datos o servidor abre directamente su catálogo sin mostrar `not found`, las alertas de error ahora se pueden cerrar con un botón y ofrecen quitar marcadores obsoletos en un clic; y en el **Constructor de Contexto IA**, el panel de vista previa se ajusta dentro de su tarjeta sin desbordar en pantallas compactas.

### English
- **New "Applications & Services" module:** categorize and document which servers, databases, tables, views, routines, accounts, and external systems belong to each application, platform, or service — even across multiple servers and engines. Supports type, environment, criticality, lifecycle, owner, repository, tags, locally encrypted notes, and per-asset usage roles that survive rescans.
- **100% offline asset discovery suggestions:** inside each application, the **Discover suggestions** tab scans the local catalog, existing Logbook notes, account custody records, and captured sessions to propose matching assets and link them in bulk in one click.
- **Shared assets, coverage matrix, and quick actions:** the **Shared Assets & Coverage** tab highlights tables, routines, or databases shared by 2+ applications (shared blast radius) and surfaces user databases still missing an assigned application. From any application you can send its full footprint to the **AI Context Builder** in one click, export a Markdown sheet, and jump from clickable application chips shown in the Explorer.
- **Portable in Team Bundles (`.tejonmap`):** mapped applications and assets are exported (respecting host anonymization), automatically remapped when imported into another workspace, and merged non-destructively without overwriting local notes.
- **Safer version jumps and UI polish:** before applying migrations across non-sequential version upgrades, TejonMap now creates an automatic safety backup of your local database; in the **Explorer**, clicking a database or server bookmark opens its catalog directly instead of throwing `not found`, error alerts are now dismissible and offer one-click removal for stale bookmarks; and in the **AI Context Builder**, the live preview pane stays cleanly contained inside its card on compact screens.

## v2.20.0

### Español
- **Explorador reorganizado con pestañas y paneles de desplazamiento independiente:** separa claramente **Catálogo & Búsqueda**, **Actividad & Último uso** (a pantalla completa, sin acordeón colapsado), **Identificar BD desde código** y **Lente de Permisos** en una barra superior unificada. Dentro de cada tabla, **Columnas & FKs**, **Linaje & Cascada**, **Rutinas** y **Notas** ahora usan sub-pestañas con contador para evitar el desplazamiento vertical largo, e *Importar borradores JSON* se abre en un modal limpio.
- **Constructor de Contexto IA con panel partido fijo:** la columna izquierda organiza **Sugerir IA**, **Catálogo**, **Canasta** y **Presets** en pestañas con desplazamiento propio (conservando tu selección al cambiar de pestaña), mientras la columna derecha mantiene siempre visibles el formato, plantilla, switches de privacidad y la vista previa a altura completa.
- **Accesos & Cuentas alineado al estándar visual:** unifica el estilo de las pestañas **Por cuenta / Por objeto**, añade desplazamiento independiente al panel de detalle y custodia para acompañar la lista de cuentas, y compacta las advertencias largas de visibilidad parcial.

### English
- **Tabbed Explorer with independent scrolling panes:** separates **Catalog & Search**, **Activity & Last Use** (full-width, no collapsed accordion), **Identify DB from code**, and **Permission Lens** in a unified top tab bar. Inside any table, **Columns & FKs**, **Lineage & Cascade**, **Routines**, and **Notes** now live in counted sub-tabs instead of a tall vertical stack, and *Import JSON drafts* opens in a clean modal.
- **Fixed split-pane AI Context Builder:** the left pane groups **AI Suggest**, **Catalog**, **Basket**, and **Presets** into independently scrollable tabs (preserving selections when switching tabs), while the right pane keeps format, prompt template, privacy switches, and the full-height live preview permanently in view.
- **Access & Accounts visual alignment:** unifies the **By account / By object** tab bar style, adds independent scrolling to the right detail & custody pane alongside the accounts table, and makes long partial-visibility notices collapsible.

## v2.19.0

### Español
- **Último uso (DML) y cambios de estructura (DDL) por base de datos y tabla en los 4 motores:** al escanear SQL Server, PostgreSQL, MySQL o MariaDB, TejonMap ahora registra las fechas y conteos de última lectura/escritura y última modificación de estructura sin leer ni una sola fila de negocio. En **Actividad del servidor** puedes abrir las nuevas pestañas **Uso por BD** y **Uso por tabla**, ver desde qué fecha el motor guarda estadísticas, ordenar por bases sin actividad, consultar el detalle de una tabla al hacer clic en una BD y **tachar** las bases descartadas.
- **Nuevo panel «Identificar BD desde código» en el Explorador:** pega nombres de tablas, columnas (o `tabla.columna`) y procedimientos tomados de tu código fuente para rankear qué bases escaneadas coinciden por cobertura (%), revisar qué términos faltan, inspeccionar los tipos de dato exactos (`PK`, `NULL`, `DEFAULT`, `CHECK/ENUM`) y sus fechas de último uso, y ocultar las bases que ya tachaste.
- **Mayor contexto en el Explorador:** los resultados de búsqueda de columnas ahora muestran servidor, base de datos y tipo de dato, las rutinas muestran su base de datos, y la ficha de cada tabla incluye una franja compacta con sus fechas de última escritura, lectura y cambio estructural.
- **Documentación y Centro de Ayuda actualizados:** guía offline integrada, sitio web oficial y manual principal actualizados con la Cascada SQL multi-salto, el último uso DML/DDL, el identificador de BD desde código, nuevos procesos paso a paso y entradas de glosario en español e inglés.

### English
- **Database and table last-use (DML) and structural change (DDL) tracking across all 4 engines:** scanning SQL Server, PostgreSQL, MySQL, or MariaDB now captures read/write timestamps, operation counts, and structural modification dates while reading zero business rows. In **Server activity**, use the new **DB usage** and **Table usage** tabs to see the server's stats window, sort unused databases first, drill into table-level usage, and **cross off** ruled-out databases.
- **New "Identify DB from code" panel in the Explorer:** paste table, column (or `table.column`), and stored-procedure names from your source code to rank matching databases by coverage (%), see missing terms, inspect exact column data types (`PK`, `NULL`, `DEFAULT`, `CHECK/ENUM`) alongside last-use dates, and hide databases you have already crossed off.
- **Richer Explorer context:** column search hits now display server, database, and data type, routine hits show their database, and each table detail view includes a compact strip with its last write, last read, and DDL modification dates.
- **Updated documentation and Help Center:** in-app offline Help Center, official website, and project guide updated to cover multi-hop SQL Cascade, DML/DDL last-use tracking, the offline DB Matcher, new step-by-step processes, and glossary entries in both Spanish and English.

## v2.18.0

### Español
- **Linaje y Cascada multi-salto rediseñados en el Explorador:** ahora las tablas muestran sus **triggers** en una sección propia (separados de lectores) y cada rutina muestra a qué otras rutinas llama y si usa SQL dinámico. La nueva pestaña **Cascada multi-salto** despliega la cadena paso a paso con etiquetas `DISPARA`, `LLAMA`, `ESCRIBE` y `LEE`, filtro *Solo efecto dominó (escrituras)*, avisos de SQL dinámico, cifrado o ciclos, y botón para enviar toda la cadena directo al Constructor de Contexto IA.
- **Nueva vista interactiva «Cascada SQL» en el Mapa de Arquitectura:** visualiza el efecto dominó completo de cualquier tabla, trigger, procedimiento o función en un grafo interactivo con buscador rápido, dirección de análisis (impacto, origen o ambas), profundidad configurable (1 a 6 saltos), inspector de saltos entrantes/salientes, botón para re-centrar la cascada en cualquier nodo y navegación bidireccional Explorador ⇄ Mapa.

### English
- **Redesigned Lineage and Multi-Hop Cascade in the Explorer:** tables now show attached **triggers** in their own section (separate from readers), and routines show direct routine calls plus dynamic-SQL indicators. The new **Multi-hop cascade** tab lists the chain hop by hop with `TRIGGERS`, `CALLS`, `WRITES`, and `READS` badges, a *Domino effect only (writes)* filter, dynamic-SQL/encrypted/cycle warnings, and one-click export of the whole chain to the AI Context Builder.
- **New interactive "SQL Cascade" view in the Architecture Map:** visualize the full domino chain of any table, trigger, procedure, or function in an interactive graph with quick root search, impact/origin/both traversal direction, configurable depth (1–6 hops), incoming/outgoing hop inspector, one-click re-centering on any node, and two-way Explorer ⇄ Map navigation.

## v2.17.0

### Español
- **Motor de cascada multi-salto para triggers, procedimientos y tablas (SQL Server, PostgreSQL, MySQL y MariaDB):** ahora TejonMap analiza cadenas completas de efecto dominó (por ejemplo, modificar una tabla dispara un trigger que llama a uno o varios procedimientos y termina modificando otras tablas, incluso entre bases de datos del mismo servidor), con profundidad configurable, modo solo escrituras, dirección hacia adelante o hacia atrás y detección automática de ciclos.
- **Análisis de triggers y llamadas entre rutinas mejorado:** identifica explícitamente qué tabla y evento (`INSERT`, `UPDATE`, `DELETE`) dispara cada trigger en los 4 motores, separa los triggers del listado de lectores en el linaje, rastrea llamadas directas (`EXEC`, `CALL`, `PERFORM`, `EXECUTE FUNCTION` y funciones) y señala con claridad rutinas cifradas o con SQL dinámico no trazable estáticamente.

### English
- **Multi-hop execution cascade engine for triggers, stored procedures, and tables (SQL Server, PostgreSQL, MySQL, and MariaDB):** TejonMap now traces full domino chains (such as editing a table that fires a trigger calling one or more procedures that modify other tables, including across databases on the same server), with configurable depth, writes-only mode, downstream/upstream traversal, and automatic cycle detection.
- **Enhanced trigger and routine-call lineage:** explicitly identifies each trigger's owner table and DML event (`INSERT`, `UPDATE`, `DELETE`) across all 4 engines, separates triggers from regular table readers in lineage, extracts direct routine calls (`EXEC`, `CALL`, `PERFORM`, `EXECUTE FUNCTION`, and catalog functions), and flags encrypted routines or dynamic SQL that cannot be traced statically.

## v2.16.1

### Español
- **Sitio web oficial renovado con las funciones recientes:** recorridos dedicados para **Accesos & Cuentas** y **Historial & Cambios**, pestaña de «Historial & Cambios» en la vista previa principal, detalles actualizados de escaneo de carga mínima en producción (`MaxOpenConns=1`, `MAXDOP 1`, incremental y pausa/reanudar), Mapa ER con 3 vistas y preguntas frecuentes ampliadas en español e inglés.
- **Capturas reales actualizadas (10 módulos) en el sitio web y en el Centro de Ayuda:** nuevas capturas con SQL Server, PostgreSQL, MySQL y MariaDB, incluyendo pantallas reales de **Accesos & Cuentas** y **Historial & Cambios**.
- **Centro de Ayuda y glosario más completos:** guía dedicada de 10 módulos en la aplicación y en la web, proceso de Actividad del servidor ampliado a MySQL/MariaDB, glosario actualizado para los 4 motores y soluciones frecuentes para VPN corporativa (`HTTP 403`) y visibilidad parcial de accesos.

### English
- **Refreshed official website covering recent releases:** dedicated product spotlights for **Access & Accounts** and **History & Drift**, a new "History & Drift" tab in the hero preview, updated production low-impact scanning details (`MaxOpenConns=1`, `MAXDOP 1`, incremental scans, pause/resume), 3-view Focused ER highlights, and expanded bilingual FAQs.
- **Updated real UI screenshots (10 modules) across website and Help Center:** freshly captured screens showcasing SQL Server, PostgreSQL, MySQL, and MariaDB, including real **Access & Accounts** and **History & Drift** views.
- **Expanded Help Center and glossary:** 10 visual module guides in both the desktop app and website, Server Activity steps updated for MySQL/MariaDB, 4-engine glossary definitions, and troubleshooting entries for corporate VPN updates (`HTTP 403`) and partial access visibility.

## v2.16.0

### Español
- **Exportación de reportes de cambios (Markdown, HTML autocontenido y JSON):** descarga cualquier comparación de «Historial & Cambios» como reporte listo para auditoría, tickets o revisiones de equipo, con cero filas de datos y anonimización automática de servidores cuando aplica política TI.
- **Envío directo de cambios al Constructor de Contexto IA:** pulsa **Enviar cambios al Constructor IA** para adjuntar un resumen anonimizado de los cambios (0 filas de datos) y revisar riesgos críticos o planes de despliegue con tu asistente de IA.
- **Líneas base opcionales en Paquetes de Equipo (`.tejonmap`):** ahora puedes incluir tus líneas base cifradas al exportar un paquete `.tejonmap`; al importar, TejonMap las deduplica automáticamente por huella SHA-256 para nunca duplicar ni sobrescribir tus líneas base locales.
- **Centro de Ayuda, sitio web y documentación actualizados:** guías completas de «Historial & Cambios», proceso paso a paso para líneas base y cruces `DESA` vs. `PROD`, y términos nuevos en el glosario offline y en la web oficial.

### English
- **Change report exports (Markdown, standalone HTML, and JSON):** save any "History & Drift" comparison as a shareable report for audits, change tickets, or team reviews, with zero data rows and automatic server anonymization when enforced by IT policy.
- **Send changes straight to AI Context Builder:** click **Send changes to AI Context Builder** to attach an anonymized change brief (0 data rows) and review breaking risks or rollout plans with your AI assistant.
- **Optional baselines in Team Bundles (`.tejonmap`):** include your encrypted baselines when exporting a `.tejonmap` package; on import, TejonMap deduplicates them by SHA-256 digest so local baselines are never duplicated or overwritten.
- **Updated Help Center, website, and documentation:** complete guides for "History & Drift", a step-by-step workflow for baselines and `DEV` vs. `PROD` comparisons, and new glossary entries in both the offline Help Center and official website.

## v2.15.0

### Español
- **Comparador de cambios en «Historial & Cambios»:** ahora puedes comparar cualquier línea base contra el estado actual de la base de datos (en un clic desde **Comparar con actual**), dos líneas base entre sí o dos bases de datos distintas (por ejemplo **DESA vs. PROD**), todo 100 % local y sin conectarse a los servidores.
- **Clasificación automática de cambios críticos (Breaking Changes):** destaca con severidad **Crítico**, **Atención** o **Informativo** tablas o columnas eliminadas, cambios de tipo de dato, endurecimiento a `NOT NULL`, cambios de clave primaria, claves foráneas removidas, cambios de firma en procedimientos y permisos revocados o denegados.
- **Diff SQL línea a línea y opciones para cruces entre ambientes:** revisa diferencias exactas en procedimientos, funciones y triggers con líneas agregadas y eliminadas coloreadas, pudiendo ignorar espacios, comentarios SQL, nombres de esquema o normalizar el nombre propio de cada base de datos en cruces entre ambientes.

### English
- **Change comparator in "History & Drift":** compare any saved baseline against the database's live catalog state (one click via **Compare with current**), two baselines against each other, or two distinct databases (such as **DEV vs. PROD**), 100% locally without querying target servers.
- **Automatic Breaking Changes classification:** highlights dropped tables or columns, data-type changes, `NOT NULL` tightening, primary-key changes, removed foreign keys, routine signature changes, and revoked or denied permissions across **Breaking**, **Warning**, and **Info** severities.
- **Line-by-line SQL diff and cross-environment options:** inspect exact changes in stored procedures, functions, and triggers with color-coded added/removed lines, with options to ignore whitespace, SQL comments, schema names, or normalize each database's own name during cross-environment comparisons.

## v2.14.0

### Español
- **Nuevo módulo «Historial & Cambios» (Líneas base inmutables de bases de datos):** ahora puedes congelar fotografías de metadatos de cualquier base de datos analizada (tablas, vistas, columnas, claves foráneas, procedimientos, funciones, triggers, permisos, roles y notas de Bitácora; siempre con cero filas de datos), cifradas y comprimidas dentro de tu bóveda local y completamente aisladas del catálogo actual y de futuros escaneos.
- **Captura instantánea o con re-escaneo focalizado:** crea líneas base al instante desde el catálogo local sin tocar el servidor, o elige re-escanear únicamente esa base de datos en modo solo lectura justo antes de congelarla, con categorías (`Pre-despliegue`, `Post-despliegue`, `Auditoría`, `Migración`, `Manual`) y accesos directos **Guardar línea base** desde el Explorador y la Bitácora.
- **Visor histórico de solo lectura y conservación ante eliminaciones:** inspecciona cualquier línea base con un aviso claro de vista histórica, revisa columnas, claves foráneas, código SQL de rutinas, permisos y notas congeladas, y conserva tus líneas base intactas incluso si la base o el servidor se re-escanean o eliminan del catálogo.

### English
- **New "History & Drift" module (immutable database baselines):** freeze metadata snapshots of any scanned database (tables, views, columns, foreign keys, procedures, functions, triggers, permissions, roles, and Logbook notes; always zero data rows), compressed and encrypted inside your local vault and completely isolated from the live catalog and future scans.
- **Instant local capture or focused single-DB re-scan:** save baselines immediately from the local catalog without querying the server, or re-scan only that single database in read-only mode right before freezing it, with categories (`Pre-deploy`, `Post-deploy`, `Audit`, `Migration`, `Manual`) and **Save baseline** quick buttons in Explorer and Logbook.
- **Read-only historical viewer and archival preservation:** inspect any baseline under a clear read-only historical banner, browse columns, foreign keys, routine SQL definitions, permissions, and frozen notes, and keep historical baselines intact even if the database or server is re-scanned or removed from the catalog.

## v2.13.1

### Español
- **Nueva identidad corporativa (Inkun Software):** actualización del nombre del fabricante, aviso legal, licencia comercial, instalador de Windows, Centro de Ayuda y sitio web oficial a **Inkun Software**, incorporando el nuevo logotipo oficial.
- **Políticas TI corporativas bajo Inkun:** las rutas de política corporativa de máquina y Registro de Windows pasan a **Inkun** (`%PROGRAMDATA%\Inkun\TejonMap\policy.json` y `HKLM\SOFTWARE\Policies\Inkun\TejonMap`), junto con la revisión actualizada del EULA comercial.

### English
- **New corporate identity (Inkun Software):** updated publisher branding, legal notices, commercial license, Windows installer, Help Center, and official website to **Inkun Software**, featuring the new official logo.
- **Enterprise IT policies under Inkun:** machine-level policy and Windows Registry paths now use **Inkun** (`%PROGRAMDATA%\Inkun\TejonMap\policy.json` and `HKLM\SOFTWARE\Policies\Inkun\TejonMap`), alongside the updated commercial EULA revision.

## v2.13.0

### Español
- **Accesos y Cuentas para MySQL y MariaDB:** ahora se escanean cuentas `usuario@host`, roles, membresías, permisos globales, por base (incluyendo comodines), por tabla y por rutina, junto con el modo **Por objeto** («Quién tiene acceso») y avisos claros con SQL recomendado cuando la cuenta no puede leer el catálogo de usuarios del servidor.
- **Linaje completo entre bases en MySQL y MariaDB:** el análisis de código reconoce identificadores entre backticks, comentarios `#` y referencias entre bases del mismo servidor (`otra_bd.tabla` y llamadas `CALL`), enlazando también los eventos programados con los procedimientos que invocan.
- **Actividad del servidor para MySQL y MariaDB:** muestra la frecuencia de ejecución de procedimientos, funciones y triggers desde `performance_schema` y los eventos programados con su última ejecución desde el catálogo de eventos, indicando exactamente qué activar cuando alguna métrica está apagada o restringida.
- **Ayuda integrada y sitio web completos:** la tabla de capacidades dentro de la aplicación y en el sitio web ahora incluye la columna completa de **MySQL / MariaDB** con sus requisitos y límites reales.

### English
- **Access & Accounts for MySQL and MariaDB:** scans `user@host` accounts, roles, memberships, global, database (including wildcards), table, and routine grants, plus **By object** ("Who has access") inspection and clear guidance when the scan account cannot read server-wide user tables.
- **Cross-database lineage for MySQL and MariaDB:** code analysis now understands backtick identifiers, `#` comments, and cross-database references on the same server (`other_db.table` and `CALL` statements), linking scheduled events to the procedures they invoke.
- **Server activity for MySQL and MariaDB:** displays procedure, function, and trigger execution counts from `performance_schema` alongside scheduled events and their last run time, explaining what to enable whenever statistics are turned off or restricted.
- **Complete in-app Help and website:** both the offline Help Center and the website capabilities matrix now include the full **MySQL / MariaDB** column with real requirements and limits.

## v2.12.0

### Español
- **Soporte para MySQL y MariaDB:** ahora puedes registrar, auditar y escanear servidores **MySQL (5.7–8.4)** y **MariaDB (10.6–11)** desde opciones separadas en Servidores, con auditoría previa de privilegios de solo lectura, semáforo de seguridad y generador de script mínimo `tejonmap_ro` adaptado a cada versión.
- **Escaneo completo de catálogo en solo lectura:** descubre bases de datos, tablas, vistas, particiones, columnas, llaves foráneas, procedimientos, funciones, triggers, sesiones activas y enlaces externos (`FEDERATED`, `CONNECT` y `SPIDER` sin credenciales), con huella incremental para omitir bases sin cambios y exclusión por defecto de las bases internas del sistema (`information_schema`, `mysql`, `performance_schema`, `sys`).
- **Consultas SQL protegidas para MySQL y MariaDB:** ejecuta consultas `SELECT` y `WITH` dentro de transacciones de solo lectura con `ROLLBACK` forzado, límite configurable de filas, exportación por streaming y Escudo de Solo Lectura reforzado contra comentarios ejecutables y funciones o cláusulas bloqueantes.
- **Filtros por motor y sitio web actualizado:** nuevos filtros para MySQL y MariaDB en Servidores y Mapa de Arquitectura, plantillas SQL con backticks y sitio web actualizado con las nuevas capacidades y límites por motor.

### English
- **MySQL and MariaDB support:** register, audit, and scan **MySQL (5.7–8.4)** and **MariaDB (10.6–11)** servers as separate engine choices in Servers, with read-only pre-flight privilege auditing, traffic-light status, and a version-aware `tejonmap_ro` least-privilege script generator.
- **Read-only catalog discovery:** inspect databases, tables, views, partitions, columns, foreign keys, procedures, functions, triggers, active sessions, and sanitized external links (`FEDERATED`, `CONNECT`, and `SPIDER`), with incremental schema fingerprinting to skip unchanged databases and default exclusion of system catalogs (`information_schema`, `mysql`, `performance_schema`, `sys`).
- **Protected SQL Queries for MySQL and MariaDB:** run `SELECT` and `WITH` queries inside read-only transactions with forced `ROLLBACK`, configurable row limits, streaming export, and a hardened Read-Only Shield blocking executable conditional comments and locking or administrative clauses.
- **Engine filters and updated website:** dedicated MySQL and MariaDB filters in Servers and Architecture Map, backtick-quoted SQL templates, and an updated website reflecting the new engine support and per-engine capabilities.

## v2.11.0

### Español
- **Actividad de PostgreSQL y `pg_cron`:** ahora se muestra en Actividad del servidor y en el linaje la frecuencia de ejecución de funciones y el estado de los jobs programados de `pg_cron` (ejecuciones, fallos y último error); cuando falta activar un ajuste o un permiso, la aplicación indica cuál y el comando SQL recomendado.
- **Accesos y Cuentas a gran escala y vista «Por objeto»:** filtros por rol heredado, sesiones activas, búsqueda ampliada (incluyendo aplicaciones observadas y notas de entrega) y orden para miles de cuentas, además del nuevo modo **Por objeto** para consultar quién puede acceder a una tabla, vista o procedimiento (incluyendo permisos por esquema/base y roles fijos implícitos).
- **Bitácora más detallada:** tablas, vistas y sinónimos en secciones separadas con insignias para vistas materializadas, particiones y tablas externas, tipo real en el encabezado y sección plegable «Quién tiene acceso» en la ficha.
- **Mapa de Arquitectura (Nivel 3) para bases completas:** botones para marcar o desmarcar todas las tablas, opción «Ver toda la base», indicador claro del alcance visible (vista completa, parcial o base sin claves foráneas) y paginación en las vistas de Relaciones FK e Impacto.
- **Ayuda ampliada en la aplicación y en el sitio web:** índice interactivo «¿Qué quieres hacer?», matriz de capacidades por motor (con requisitos y límites), nuevos procesos guiados y entradas adicionales en el glosario.

### English
- **PostgreSQL activity and `pg_cron`:** Server activity and lineage now display function execution frequency and scheduled `pg_cron` jobs (runs, failures, and latest error); whenever a setting or privilege is missing, TejonMap identifies it and suggests the exact read-only SQL to enable it.
- **Access & Accounts at scale plus "By object" mode:** filter thousands of accounts by inherited role, active sessions, expanded search (including observed apps and custody notes), and sorting, plus a new **By object** mode showing who can reach any table, view, or procedure (including schema/database grants and implicit fixed roles).
- **Richer Catalog Logbook:** separate sections for tables, views, and synonyms with badges for materialized views, partitions, and foreign tables, real object type in the inspector header, and a collapsible "Who has access" section.
- **Full-database Architecture Map (Level 3):** select-all and clear-all table actions, a "Show whole database" view, a clear scope indicator (whole DB, subset, or DB with no foreign keys), and paging in FK Relations and Impact views.
- **Expanded Help in the app and website:** interactive "What do you want to do?" task index, per-engine capabilities and requirements matrix, additional step-by-step guides, and new glossary entries.

## v2.10.0

### Español
- **Linaje de tablas y procedimientos:** en el Explorador, cada tabla y procedimiento muestra qué rutinas lo forman, de dónde toman los datos y a qué alimentan, incluso entre bases del mismo servidor.
- **Actividad del servidor:** en SQL Server se muestra cada cuánto se ejecuta cada procedimiento y qué jobs programados fallan, con su último error.
- **Consultas SQL con variables y mayor límite de filas:** el módulo pasa a llamarse **Consultas SQL**, en SQL Server ahora se aceptan `DECLARE` y `SET` de variables locales antes del `SELECT`, y el límite configurable sube hasta 10.000 filas.
- **Bloqueos explicados y escudo reforzado:** al rechazar una consulta se indica si la detuvo el Escudo de Solo Lectura o un error del servidor y por qué; además se amplía la detección de funciones restringidas, bloqueos de fila y roles elevados en SQL Server y PostgreSQL.
- **Catálogo de la Bitácora más cómodo:** orden con favoritas y marcadas primero, etiqueta libre de aplicación junto al nombre, edición rápida con `Ctrl+Enter` e indicador de cambios y editor dedicado por columna.
- **Selector de bases con marcas:** al elegir base de datos en Consultas SQL se muestran su etiqueta, estado operativo y marcadores.
- **Interfaz más fluida en entornos grandes:** paginación progresiva, filtros y orden en Servidores, Explorador (incluyendo numeración y copia directa de código SQL), Accesos y Cuentas (permisos agrupados por objeto) y Constructor de Contexto IA, además de ocultar/mostrar los filtros del Mapa para ganar espacio.
- **Corregido:** franja clara sobre el fondo de las ventanas emergentes, menú de acciones recortado en Consultas SQL, resumen de auditoría que truncaba permisos y un escaneo de PostgreSQL que podía quedarse detenido.

### English
- **Table and procedure lineage:** in the Explorer, each table and procedure shows which routines build it, where they read from, and what they feed, including across databases on the same server.
- **Server activity:** on SQL Server, see how often each stored procedure runs and which scheduled jobs fail, along with their latest error.
- **SQL Queries with variables and higher row limit:** renamed to **SQL Queries**, SQL Server now accepts `DECLARE` and `SET` local variables before the `SELECT`, and the configurable row limit increases up to 10,000 rows.
- **Explained blocks and hardened shield:** rejected queries clearly indicate whether the Read-Only Shield or a server error stopped them and why, with broader detection of restricted functions, row-locking clauses, and privileged roles on SQL Server and PostgreSQL.
- **More comfortable Logbook catalog:** favorites and marked items sorted first, free application label next to each name, `Ctrl+Enter` save with unsaved-changes indicator, and a dedicated per-column notes editor.
- **Database picker with marks:** selecting a database in SQL Queries shows its application label, lifecycle status, and markers.
- **Smoother UI at large scale:** incremental pagination, filters, and sorting in Servers, Explorer (plus SQL line numbers and one-click copy), Access & Accounts (permissions grouped per object), and AI Context Builder, plus a collapsible Map filter bar for extra canvas room.
- **Fixed:** light strip above modal backdrops, clipped action menu in SQL Queries, audit summary truncating permission names, and a PostgreSQL scan that could stall.

## v2.9.2

### Español
- **Registro de diagnóstico más útil:** cada arranque anota la versión de TejonMap, el modo de renderizado y las versiones de Windows y WebView2, junto con los errores de la interfaz y los eventos de suspensión y reanudación del equipo, para facilitar el soporte.
- **Versión visible en las propiedades del ejecutable:** Windows y las herramientas de inventario ahora muestran correctamente la versión y el fabricante de TejonMap.
- **Notas de versiones anteriores corregidas:** las medidas de 2.8.1 a 2.8.3 ante bloqueos de la barra de tareas se describen ahora como experimentales, porque aún no se ha confirmado que resuelvan el problema.

### English
- **More useful diagnostic log:** each launch records the TejonMap version, render mode, and Windows and WebView2 versions, along with interface errors and system suspend/resume events, to make support easier.
- **Version visible in the executable's properties:** Windows and inventory tools now correctly show TejonMap's version and publisher.
- **Corrected earlier release notes:** the 2.8.1–2.8.3 measures for taskbar lockups are now described as experimental, since they have not yet been confirmed to resolve the issue.

## v2.9.1

### Español
- **Alineación de pestañas y paneles en Bitácora:** se alinearon a la misma altura las barras de pestañas izquierda (**Resumen por BD**, **Búsqueda / Índice**, **Árbol del catálogo**) y derecha (**Ficha y Edición**, **Preguntar a la IA**), así como el borde superior y derecho de sus tarjetas de contenido.

### English
- **Catalog Logbook tab and panel alignment:** aligned the left tab bar (**DB Overview**, **Search / Index**, **Catalog Tree**) and right tab bar (**Details & Edit**, **Ask AI**) to the exact same vertical baseline, along with the top and right edges of their content cards.

## v2.9.0

### Español
- **Nuevas vistas para ER Enfocado (Nivel 3):** además del diagrama visual interactivo, ahora puedes alternar a **Relaciones FK** (tabla buscable, ordenable y filtrable por relaciones entrantes o salientes con cada columna y restricción) y a **Impacto** (tablero de 3 columnas que separa las tablas hijas que apuntan hacia tu selección, las tablas enfocadas y las tablas padre referenciadas).
- **Distribución y densidad ajustables en el diagrama ER:** elige entre distribución **Jerárquica**, **Radial** (ideal para tablas centrales con muchas relaciones) o **Por esquema**, y ajusta la densidad de las tarjetas entre **Compacto** (solo claves primarias y conteo de columnas), **Estándar** y **Completo** (todas las columnas con insignias PK y FK).
- **Selector rápido mejorado para bases de datos con muchas tablas:** filtra tablas al instante por nombre, esquema o solo tablas con llaves foráneas, revisa cuántas FKs tiene cada tabla y agrega en un clic las tablas más conectadas o el grupo filtrado.
- **Carga más rápida del ER Enfocado:** el mapa carga únicamente las columnas de las tablas seleccionadas y sus vecinos directos a 1 salto en lugar de leer toda la base de datos.

### English
- **New Focused ER (Level 3) views:** alongside the interactive ER diagram, switch anytime to **FK Relations** (a searchable, sortable table filterable by incoming or outgoing relationships showing every FK/PK column and constraint) or **Impact** (a 3-column board separating child tables pointing in, focused tables, and referenced parent tables).
- **Adjustable ER diagram layouts and card density:** switch between **Hierarchical**, **Radial** (ideal for hub tables with many foreign keys), and **By schema** layouts, and adjust table card density across **Compact** (PKs and column count only), **Standard**, and **Full** (all columns with PK and FK badges).
- **Smarter table picker for large databases:** filter tables instantly by name, schema, or foreign-key presence, see each table's FK count, and batch-add the most connected tables or your filtered subset in one click.
- **Faster Focused ER loading:** loads columns only for the selected tables and their direct 1-hop FK neighbors instead of reading every table in large databases.

## v2.8.3

### Español
- **Medida experimental ante bloqueos de la barra de tareas en Windows 11:** se bloquea el arrastre nativo innecesario del visor, el desplazamiento automático con el botón central del mouse y el zoom táctil por pellizco en paneles táctiles de notebooks, y se cierran automáticamente los menús flotantes al cambiar de ventana. Es una mitigación preventiva: aún no se ha confirmado que resuelva el bloqueo, cuya causa sigue en investigación.

### English
- **Experimental measure for Windows 11 taskbar lockups:** blocks unnecessary native browser drag-and-drop sessions, middle-click autoscroll capture, and laptop touchpad pinch-zoom gestures, and automatically dismisses floating menus when switching windows. This is a preventive mitigation: it has not yet been confirmed to resolve the lockup, whose cause is still under investigation.

## v2.8.2

### Español
- **Cierre inmediato de conexiones a bases de datos inactivas:** TejonMap ahora cierra de inmediato cualquier sesión abierta al pausar un escaneo, al suspender el equipo o al detener/truncar consultas y pruebas de conexión, garantizando que no queden sesiones abiertas contra SQL Server ni PostgreSQL cuando no se está leyendo activamente.
- **Tiempos límite acotados ante cortes de red o VPN:** todas las conexiones, cancelaciones y cierres de sesión en SQL Server y PostgreSQL usan ahora tiempos máximos estrictos para evitar esperas prolongadas si cae la VPN o el servidor deja de responder.
- **Medida experimental de estabilidad en notebooks con Windows 10 y 11:** se activa el renderizado por software por defecto y se simplifican los fondos de ventanas modales como mitigación preventiva ante bloqueos de la barra de tareas o del Explorador de Windows en equipos portátiles (con o sin VPN). Aún no se ha confirmado que resuelva esos bloqueos.

### English
- **Immediate disconnect for idle database sessions:** TejonMap now drops open database sessions immediately when pausing a scan, when Windows suspends/sleeps, or when cancelling/truncating queries and connection tests, ensuring zero lingering connections to SQL Server or PostgreSQL while idle.
- **Bounded connection and cleanup timeouts on VPN or network drops:** all SQL Server and PostgreSQL dials, cancellations, and session rollbacks/closes now enforce strict timeouts so dropped VPN links never leave stalled sessions.
- **Experimental Windows 10 and 11 laptop stability measure:** enables software rendering by default and removes heavy modal backdrop blur as a preventive mitigation for taskbar or Explorer freezes on laptops (with or without VPN). It has not yet been confirmed to resolve those freezes.

## v2.8.1

### Español
- **Comprobación de actualizaciones compatible con VPN corporativa:** cuando la API pública de GitHub responde con error `HTTP 403` (límite compartido por IP en redes VPN), TejonMap ahora cambia automáticamente a una verificación oficial alternativa sin límite de API, manteniendo intacta la validación criptográfica SHA-256 antes de instalar.
- **Tildes y símbolos corregidos en el instalador de Windows:** se corrigió la codificación de caracteres del asistente de instalación y actualización para mostrar correctamente acentos, eñes y flechas en español.
- **Ajustes del instalador y del escritorio en Windows 10/11:** los accesos directos ahora usan un icono independiente como medida preventiva (no confirmada) ante bloqueos del Explorador de Windows, el lanzamiento final de la aplicación se realiza de forma desacoplada, la caché de WebView2 se aísla en `LocalAppData` con mejor compatibilidad con antivirus corporativos, los diálogos de archivos abren en una carpeta segura por defecto y volver a abrir TejonMap enfoca automáticamente la ventana ya abierta.

### English
- **VPN-friendly update checks:** when the unauthenticated GitHub API returns `HTTP 403` (shared-IP rate limit on corporate VPNs), TejonMap now automatically falls back to an official non-rate-limited release check while preserving full SHA-256 verification before launching the installer.
- **Fixed accented characters and symbols in the Windows installer:** corrected installer character encoding so Spanish accents and UI symbols render cleanly during installation and updates.
- **Windows 10/11 installer and desktop shell adjustments:** shortcuts now reference a standalone icon file as a preventive (unconfirmed) measure against Windows Explorer stalls, post-install launch runs detached via Windows Shell, WebView2 cache is isolated in `LocalAppData` with improved enterprise antivirus compatibility, file dialogs default to a safe folder, and re-launching TejonMap focuses the existing window.

## v2.8.0

### Español
- **Bitácora con paneles de desplazamiento independiente:** las vistas de **Resumen por BD**, **Búsqueda / Índice** y **Árbol del catálogo** ahora tienen scroll propio, mientras el panel derecho (**Ficha y Edición** y **Preguntar a la IA**) permanece fijo a la vista con desplazamiento interno para documentar y consultar sin subir ni bajar la página completa.
- **Estado operativo de bases de datos:** ahora puedes clasificar cualquier base de datos desde la Bitácora como **Activa**, **Pruebas / QA**, **Respaldo / Backup**, **Sin uso**, **Obsoleta** o **Dada de baja**, con filtro rápido por nombre y estado en Resumen por BD, insignias visibles en el árbol y búsqueda bilingüe instantánea (y sincronizada al exportar paquetes `.tejonmap`).
- **Menú lateral reorganizado sin scroll:** la barra izquierda compacta herramientas, configuración, idioma y escudo de solo lectura para caber completa en pantalla sin barra de desplazamiento, y agrupa automáticamente cualquier módulo adicional futuro en un menú flotante **Más** si el alto de la ventana se reduce.

### English
- **Independent-scroll Catalog Logbook workspace:** **DB Overview**, **Search / Index**, and **Catalog Tree** now each scroll independently inside the left pane, while the right inspector (**Details & Edit** and **Ask AI**) stays pinned in view with its own internal scroll so you never have to scroll the whole page up and down.
- **Database operational lifecycle status:** classify any database directly from the Logbook as **Active**, **Testing / QA**, **Backup**, **Unused**, **Deprecated**, or **Decommissioned**, with quick name/status filtering in DB Overview, status badges in the tree, instant bilingual search, and automatic sync in `.tejonmap` team bundles.
- **Zero-scroll adaptive sidebar menu:** reorganized settings, tools, language selector, and read-only shield into a compact layout that fits without vertical scrolling, automatically folding any extra future modules into a floating **More** menu when vertical space is tight.

## v2.7.0

### Español
- Escaneo de carga mínima para producción (100% solo lectura): máximo 1 conexión simultánea, ejecución acotada a 1 núcleo (`MAXDOP 1` en SQL Server), sesión única por base de datos y consultas de catálogo optimizadas para reducir el impacto en instancias con decenas o cientos de bases.
- Nuevas **Opciones de escaneo** por servidor: perfil **Ultra-ligero** (por defecto) o **Estándar**, selección puntual de bases de datos sin borrar el resto del catálogo, modo incremental para omitir bases sin cambios de esquema en SQL Server y PostgreSQL, y exclusión automática de bases de sistema (`master`, `model`, `msdb`, `tempdb`) con opción para incluirlas.
- Controles de **Pausar** y **Reanudar** durante escaneos largos con contadores en vivo (bases, objetos, rutinas y bases sin cambios) y consolidación de advertencias repetidas para mantener visibles los errores reales.
- Mejoras en el **Mapa de Arquitectura** para entornos masivos: buscador instantáneo dentro del menú de bases de datos, centrado automático confiable del cuadro de la base al entrar en Nivel 2, apertura más rápida y protección contra congelamiento de interfaz en diagramas grandes (incluyendo la opción `--disable-gpu` en Windows si el controlador gráfico del equipo presenta bloqueos).

### English
- Production-friendly low-impact catalog scanning (100% read-only): at most 1 concurrent connection, single-core query execution (`MAXDOP 1` on SQL Server), a single session per database, and optimized catalog queries designed for servers with dozens or hundreds of databases.
- New per-server **Scan Options**: **Ultra-low** (default) or **Standard** load profile, selective database scanning without losing other cataloged databases, incremental mode to skip unchanged databases on both SQL Server and PostgreSQL, and automatic exclusion of SQL Server system databases (`master`, `model`, `msdb`, `tempdb`) with an opt-in toggle.
- **Pause** and **Resume** controls during long scans with live counters (databases, objects, routines, and unchanged count) plus grouped repetitive warnings so real errors stay clearly visible.
- **Architecture Map** improvements for large environments: instant search inside the database selector popover, reliable automatic centering of the database node when entering Level 2, faster opening, and UI anti-freeze protection on very large graphs (plus `--disable-gpu` support on Windows for problematic laptop GPU drivers).

## v2.6.2

### Español
- Nuevo módulo dedicado **Accesos & Cuentas** para revisar quién tiene acceso a cada base de datos escaneada, filtrado por servidor, base de datos, nivel de acceso (Admin, Escritura, Ejecución SP, Solo lectura) y cuentas deshabilitadas.
- Diagnóstico explícito de visibilidad y limitaciones de permisos por servidor, indicando el permiso mínimo de solo lectura sugerido cuando la visibilidad es parcial o restringida.
- Registro cifrado de custodia y entrega de cuentas (persona/equipo/aplicación, área/sistema, ticket, fecha, propósito y notas), exportable a CSV y Markdown y compartible en paquetes `.tejonmap` sin contraseñas.
- Mapeo por cuenta de procedimientos almacenados (SPs) y funciones asociadas (permiso directo, vía rol, por esquema, cláusula `EXECUTE AS` y permisos de rutinas en PostgreSQL), tablas/objetos y sesiones activas.
- Publicación automática de nuevos releases oficiales para Windows al integrar cambios versionados y mejoras de estabilidad en la validación para Windows.

### English
- New dedicated **Access & Accounts** module to inspect who has access to each scanned database, filterable by server, database, access level (Admin, Write, SP Execute, Read-only), and disabled accounts.
- Explicit per-server visibility and permission-limitation diagnostics with suggested least-privilege read-only grants whenever visibility is partial or restricted.
- Encrypted account delivery & custody registry (assignee, area/system, ticket, date, purpose, and notes), exportable to CSV and Markdown and shareable via `.tejonmap` team bundles without passwords.
- Per-account mapping of associated stored procedures (SPs) and functions (direct, role-inherited, schema-level, `EXECUTE AS`, and PostgreSQL routine permissions), tables/objects, and active sessions.
- Automatic publishing of official Windows releases when versioned changes are integrated, plus improved Windows validation stability.

## v2.6.1

### Español
- Mejoras de estabilidad y resiliencia en la validación automatizada para Windows.

### English
- Improved stability and resilience of automated Windows validation.

## v2.6.0

### Español
- Nuevo módulo dedicado **Accesos & Cuentas** para visualizar quién tiene acceso a cada base de datos escaneada, filtrado por servidor, base de datos, nivel de acceso (Admin, Escritura, Ejecución SP, Solo lectura) y cuentas deshabilitadas.
- Diagnóstico explícito de visibilidad y limitaciones de permisos por servidor, indicando qué datos pudieron o no leerse y el permiso mínimo de solo lectura sugerido cuando la visibilidad es parcial o restringida.
- Registro cifrado de custodia y entrega de cuentas (persona/equipo/aplicación asignada, área/sistema, ticket, fecha de entrega, propósito y notas), exportable a CSV y Markdown y compartible en paquetes `.tejonmap` sin contraseñas.
- Mapeo detallado por cuenta de procedimientos almacenados (SPs) y funciones asociadas (permiso directo, vía rol, por esquema o cláusula `EXECUTE AS`), permisos sobre tablas/vistas/esquemas y sesiones activas observadas, incluyendo permisos de ejecución de rutinas en PostgreSQL.

### English
- New dedicated **Access & Accounts** module to inspect who has access to each scanned database, filterable by server, database, access level (Admin, Write, SP Execute, Read-only), and disabled accounts.
- Explicit per-server visibility and permission-limitation diagnostics showing which account/permission data was readable and the suggested least-privilege read-only grant whenever visibility is partial or restricted.
- Encrypted account delivery & custody registry (assigned person/team/app, area/system, ticket, delivery date, purpose, and notes), exportable to CSV and Markdown and shareable via `.tejonmap` team bundles without passwords.
- Detailed per-account mapping of associated stored procedures (SPs) and functions (direct, role-inherited, schema-level, or `EXECUTE AS` clause), table/view/schema permissions, and observed active sessions, including PostgreSQL routine execution ACLs.

## v2.5.8

### Español
- Rediseño integral del sitio web oficial y Centro de Ayuda con paleta dual (clara y oscura) basada en el logotipo de TejonMap, capturas reales interactivas, banda de seguridad de solo lectura en 4 capas y visor ampliable.
- Documentación pública y sitio web enfocados exclusivamente en la descarga, instalación y verificación de integridad (SHA-256) para usuarios de Windows 10/11.
- Actualización de dependencias de interfaz, mejoras de estabilidad multiplataforma y mantenimiento general de seguridad.

### English
- Full redesign of the official website and Help Center featuring a dual theme (light and dark) derived from the TejonMap logo, interactive real screenshots, 4-layer read-only security overview, and zoom lightbox.
- Public documentation and website focused exclusively on download, installation, and SHA-256 integrity verification for Windows 10/11 users.
- UI dependency updates, cross-platform stability improvements, and general security maintenance.

## v2.5.7

### Español
- Actualización de la verificación automática de vulnerabilidades para total compatibilidad con Go 1.27.

### English
- Updated automated vulnerability scanning for full Go 1.27 compatibility.

## v2.5.6

### Español
- Mayor confiabilidad en la compilación y validación automatizada frente a intermitencias de red y gestión más segura de actualizaciones de dependencias.

### English
- Improved automated build and validation reliability against transient network errors and safer dependency update management.

## v2.5.5

### Español
- Mejoras de estabilidad en pruebas multiplataforma y limpieza general de documentación del repositorio.

### English
- Cross-platform test stability improvements and general repository documentation cleanup.

## v2.5.4

### Español
- Rediseño integral del sitio web oficial con identidad propia de TejonMap: portada asimétrica con capturas reales interactivas de la aplicación, banda de seguridad de solo lectura en 4 capas, recorridos visuales por módulo con visor ampliable y paleta dual basada en el logotipo.

### English
- Full redesign of the official website with TejonMap's own product-first identity: asymmetric hero with interactive real application screenshots, 4-layer read-only security band, visual module spotlights with zoom lightbox, and logo-derived dual theme.

## v2.5.3

### Español
- Nueva paleta visual dual (clara por defecto y oscura) en el sitio web oficial y Centro de Ayuda online inspirada directamente en los colores del logotipo de TejonMap (pizarra profunda, blanco frío y acentos verde jade/menta).

### English
- New dual-theme visual palette (light default and dark) across the official website and online Help Center inspired directly by the TejonMap logo's deep slate, crisp white, and jade/mint accents.

## v2.5.2

### Español
- Instalador oficial para Windows 10 y 11 (64 bits, por usuario y sin permisos de administrador) con actualización integrada verificada mediante SHA-256 y limpieza automática de temporales.
- Centro de Ayuda completo integrado offline dentro de TejonMap y publicado en el sitio web oficial (`mscottb.github.io/TejonMap/ayuda.html`), con capturas reales, procesos paso a paso, glosario A–Z y solución de problemas.
- Enlaces directos al sitio web oficial, Centro de Ayuda online y repositorio desde la ventana **Acerca de**.
- Licencia propietaria *source-available* (Pergamio) y preparación del lanzamiento público sin entorno de pruebas local.

### English
- Official Windows 10 & 11 (64-bit) per-user installer requiring no administrator privileges, with built-in SHA-256 verified updates and automatic temporary file cleanup.
- Full Help Center integrated offline inside TejonMap and published on the official website (`mscottb.github.io/TejonMap/ayuda.html`), featuring real UI screenshots, step-by-step workflows, A–Z glossary, and troubleshooting.
- Direct links to the official website, online Help Center, and repository inside the **About** dialog.
- Source-available proprietary commercial license (Pergamio) and public release cleanup without local test database fixtures.

## v2.5.1

### Español
- Enlaces directos al sitio web oficial, Centro de Ayuda online y repositorio de GitHub dentro de la ventana **Acerca de**.
- Documentación principal del repositorio actualizada con vista previa visual, guía rápida de descarga e instalación para Windows 10/11 y enlaces directos al Centro de Ayuda.

### English
- Direct links to the official website, online Help Center, and GitHub repository inside the **About** dialog.
- Updated repository documentation featuring visual previews, Windows 10/11 download and installation guide, and direct Help Center links.

## v2.5.0

### Español
- Nuevo Centro de Ayuda offline integrado dentro de TejonMap con guías visuales de los 8 módulos, capturas reales ampliables, procesos paso a paso, glosario A–Z, atajos de teclado y solución de problemas.
- Búsqueda instantánea dentro de la ayuda para encontrar módulos, procesos o términos técnicos sin conexión a internet.
- Nuevo Centro de Ayuda público en el sitio web oficial (disponible en español e inglés, tema oscuro y claro) enlazado desde la navegación principal.

### English
- New offline Help Center built into TejonMap with visual guides for all 8 modules, zoomable real screenshots, step-by-step workflows, A–Z glossary, keyboard shortcuts, and troubleshooting.
- Instant offline search inside the Help Center to locate modules, processes, or technical terms quickly.
- New public Help Center on the official website (bilingual Spanish/English, dark and light themes) linked from the main navigation.

## v2.4.1

### Español
- Sitio web oficial rediseñado con tema oscuro y claro, vistas previas interactivas de los módulos y descargas directas para Windows 10 y 11.

### English
- Redesigned official website featuring dark and light themes, interactive module previews, and direct downloads for Windows 10 and 11.

## v2.4.0

### Español
- Instalador oficial personalizado para Windows 10 y 11 (64 bits) sin requerir permisos de administrador.
- Modo diferenciado para instalar, actualizar (mostrando versión actual y nueva) o reinstalar, conservando intactos tus datos locales.
- Comprobación y descarga de actualizaciones integrada dentro de TejonMap con verificación SHA-256 y limpieza automática de archivos temporales.
- Nueva política corporativa `disable_update_checks` para deshabilitar actualizaciones en entornos gestionados por TI.

### English
- Custom branded Windows 10 & 11 (64-bit) installer with per-user setup requiring no administrator privileges.
- Distinct install, update (showing current and target versions), and reinstall flows that preserve your local data intact.
- Built-in update check and download inside TejonMap with mandatory SHA-256 verification and automatic temporary file cleanup.
- New enterprise policy `disable_update_checks` to disable update checks in IT-managed environments.
