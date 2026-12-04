# Prompt: corregir TejonMap tras la segunda revisión (2026-12-03)

Copia todo lo que sigue a la sesión del modelo que hará las correcciones, abierta en la raíz del repositorio.

---

## Tu tarea

Vas a corregir los defectos encontrados en una revisión de código de **TejonMap** y aplicar las mejoras listadas. Trabajas en el repositorio `C:\Users\Administrator\Proyectos\TejonMap`, rama `feat/tejonmap-v1`, commit base `7a33d86`.

TejonMap es una app de escritorio para Windows (Wails v2, backend Go 1.27, frontend Vue 3 + TypeScript + Pinia + Tailwind + Vue Flow). Inventaría servidores SQL Server y PostgreSQL en solo lectura, guarda el catálogo en un SQLite local con campos cifrados (AES-GCM, `internal/secrets`), dibuja mapas de topología y exporta contexto anonimizado para LLMs. Sus promesas de producto son: nunca escribir en las bases destino, no causar bloqueos ni carga, no guardar ni exportar filas de negocio sin acción explícita del usuario, redactar secretos y hosts en lo que sale de la máquina, y cero telemetría.

El estado de partida está en verde: `go build`, `go vet`, `go test ./...` (14 paquetes), `vue-tsc`, ESLint y 72 tests de Vitest pasan. Debe seguir en verde al terminar cada bloque.

## Reglas de trabajo

1. Lee primero `AGENTS.md` (política de versión SemVer y prueba de deriva) y `docs/superpowers/specs/2026-12-01-tejonmap-design.md` (§2 y §3 son las promesas de seguridad).
2. **Verifica cada hallazgo antes de tocarlo.** Las referencias `archivo:línea` son del commit `7a33d86` y pueden haberse movido; localiza por símbolo. Cada hallazgo lleva una marca de confianza:
   - `[V]` verificado leyendo el código por el revisor principal.
   - `[R]` reportado por un revisor secundario, sin segunda comprobación.
   - `[S]` sospecha: depende de comportamiento del motor o del runtime que nadie ejecutó. Confírmala (leyendo el driver en la caché de módulos, o con un test) antes de arreglar. Si resulta falsa, no la arregles y dilo en el informe final.
3. **Primero el test que falla, luego el arreglo.** Para cada defecto con lógica (rama, parser, seguridad, pérdida de datos) escribe un test que falle con el código actual y pase con el arreglo. Los cambios triviales (texto, config) no necesitan test.
4. El cambio más pequeño que resuelva la causa raíz. Reutiliza lo que ya existe (helpers, componentes, patrones del propio repo). No añadas dependencias, abstracciones ni opciones de configuración que este documento no pida.
5. No conectes a ninguna base de datos real. Los tests de integración están protegidos por variables de entorno (`TEJONMAP_TEST_MSSQL_PORT`, `TEJONMAP_TEST_PG_PORT`); no las definas.
6. Todo texto visible al usuario va por i18n en español e inglés (`frontend/src/i18n/locales/*.ts`, `internal/app/messages.go`). Hay un test de paridad de claves: mantenlo en verde.
7. No debilites ni borres tests existentes para hacerlos pasar. Si un test fija un comportamiento que este documento declara defectuoso, corrígelo y explica por qué en el commit.
8. Un commit por bloque (o por sub-bloque si es grande), con mensaje `fix(área): …` o `feat(área): …`. No hagas `push`, no crees tags, no toques `LICENSE`.
9. Después de cada bloque ejecuta y deja en verde:
   - `go build ./... && go vet ./... && go test ./...`
   - en `frontend/`: `npm run lint`, `npx vue-tsc --noEmit`, `npm test`
10. Si algo de este documento contradice lo que ves en el código, gana el código: anótalo y sigue. No te detengas a preguntar; registra cada suposición en el informe final.

## Orden

Los bloques van por prioridad. Completa 1 y 2 antes de cualquier otro: son los que rompen promesas de seguridad. El bloque 7 (mejoras) es opcional y va al final.

---

## Bloque 1 — Consultas de solo lectura del usuario (crítico)

**Contexto.** El diseño original no tenía superficie para SQL del usuario: solo ~45 plantillas constantes pasaban por un filtro léxico (`ValidateReadOnlyQueryForEngine`, `internal/scanner/readonly_guard.go`). Ahora existe una biblioteca de consultas: el usuario (o un JSON importado, o una sugerencia de IA) aporta SQL que se ejecuta contra producción y se exporta a CSV/JSON/Markdown. El filtro pasó a ser una frontera de seguridad real y no lo aguanta.

Camino actual: `Service.ExecuteReadOnlyQuery` (`internal/app/saved_queries.go:109`) y `Service.ExportReadOnlyQueryToFile` (`internal/app/query_export.go:99`) → `ExecuteReadOnlyQuery` / `StreamReadOnlyQuery` de cada motor (`internal/scanner/mssql/query_exec.go`, `internal/scanner/postgres/query_exec.go`). Todos los caminos llaman al filtro; el problema es el filtro y lo que falta alrededor.

### 1.1 Compuerta de auditoría previa `[V]`
Ninguno de los dos puntos de entrada mira `LastAuditStatus`. Se puede consultar un servidor ámbar (cuenta con privilegios de escritura), con cuenta `sysadmin` o nunca auditado.

**Arreglo.** Un único helper en `internal/app` (p. ej. `requireAdHocQueryAllowed(srv)`) llamado desde ambos puntos de entrada antes de abrir conexión:
- estado `none` → error localizado pidiendo ejecutar la auditoría previa;
- estado ámbar → error localizado, **aunque** `ro_override_allowed` esté activo (esa excepción se aprobó solo para las plantillas fijas de catálogo);
- verde y rojo (rojo significa metadatos insuficientes, no escritura) → permitido.

En el frontend, `QueryRunnerModal.vue` debe mostrar motor, servidor, base y estado de auditoría en la cabecera y deshabilitar "Ejecutar" con el motivo cuando no esté permitido.

### 1.2 SQL Server: transacción que siempre se revierte `[V]`
`mssql/query_exec.go:119` y `:40` ejecutan `sessionGuardrailsPrefix + sql` en autocommit. `ApplicationIntent=ReadOnly` no impide escrituras en un primario o servidor independiente. Hoy solo el filtro y los permisos de la cuenta evitan una escritura.

**Arreglo.** Añade a `ReadOnlyDB` **un** método nuevo (p. ej. `QueryInRollbackTx(ctx, query) (*sql.Rows, func(), error)`) que: valide con el filtro, abra `BeginTx` sobre el `*sql.DB` interno, ejecute `tx.QueryContext`, y devuelva un cierre que haga `rows.Close()` y `tx.Rollback()` siempre. No expongas `Exec`, `Begin` ni `Commit`. Úsalo en `ExecuteReadOnlyQuery` y `StreamReadOnlyQuery` de MSSQL. Las plantillas de catálogo siguen como están.

Deja escrito en un comentario de una línea lo que el rollback **no** deshace: valores de secuencia, efectos remotos vía linked server.

### 1.3 Endurecer el filtro por dialecto `[V]`
`readonly_guard.go:186-203` solo comprueba que el primer token sea `SELECT`/`WITH`/`SHOW`, que no haya `;` y que ningún token esté en una lista negra. T-SQL no necesita `;` entre sentencias. Pasan hoy:

SQL Server:
- `SELECT 1 WAITFOR DELAY '0:0:19'`
- `SELECT 1 DECLARE @i BIGINT=0 WHILE 1=1 SET @i+=1`
- `SELECT 1 BEGIN TRAN SELECT * FROM dbo.t WITH (UPDLOCK,HOLDLOCK) WAITFOR DELAY '0:0:19'`
- `SELECT NEXT VALUE FOR dbo.Seq`
- `SELECT 1 DISABLE TRIGGER ALL ON dbo.t`
- `SELECT 1 RECEIVE TOP(1) * FROM dbo.q`
- `SELECT * FROM OPENQUERY(LS,'DELETE FROM x')` (también `OPENROWSET`, `OPENDATASOURCE`)
- `SELECT * FROM big WITH (TABLOCKX)`

PostgreSQL:
- `SELECT 1 AS a$x$, pg_terminate_backend(pid) AS b$x$ FROM pg_stat_activity` — `readonly_guard.go:282` abre un literal `$tag$` aunque el `$` esté en medio de un identificador (en PostgreSQL `a$x$` es un identificador válido), y oculta todo lo que hay entre los dos `$x$`.
- `SELECT U&"pg\005fterminate\005fbackend"(pid) FROM pg_stat_activity` — el identificador con escapes Unicode no coincide con la lista negra.
- Funciones con efecto que no están en la lista: `dblink`, `dblink_exec`, `pg_sleep`, `pg_advisory_lock`, `pg_read_file`, `pg_ls_dir`, `query_to_xml`, `pg_notify`, `pg_reload_conf`, `lo_creat`, `lowrite`…

**Arreglo.**
1. Separa la lista negra en dos: **sentencias** (se comparan solo contra tokens sin comillas) y **funciones** (se comparan también contra identificadores entre comillas o corchetes). Así `SELECT [open], "close" FROM t` vuelve a ser válido y `"pg_terminate_backend"(1)` sigue bloqueado.
2. Para MSSQL añade como sentencias prohibidas en cualquier posición posterior al primer token: `SET, DECLARE, WHILE, BEGIN, COMMIT, ROLLBACK, SAVE, WAITFOR, USE, GOTO, PRINT, RAISERROR, THROW, CHECKPOINT, OPEN, CLOSE, DEALLOCATE, READTEXT, RECEIVE, SEND, ENABLE, DISABLE, REVERT, SETUSER, OPENQUERY, OPENROWSET, OPENDATASOURCE, OPENXML`, y los *hints* `TABLOCK, TABLOCKX, XLOCK, UPDLOCK, HOLDLOCK, PAGLOCK, SERIALIZABLE, REPEATABLEREAD`.
   - Cuidado: `OFFSET n ROWS FETCH NEXT m ROWS ONLY` es paginación legítima. No prohíbas `FETCH` ni `NEXT` sueltos; prohíbe la secuencia `NEXT VALUE` y `FETCH` solo cuando no vaya seguido de `NEXT`/`FIRST`. Añade un test con esa paginación.
3. Para PostgreSQL:
   - abre una cita `$…$` solo si el byte anterior **no** es carácter de identificador ni `$`;
   - rechaza `U&"` y `U&'` directamente;
   - añade a las funciones prohibidas: `dblink`, `dblink_exec`, `dblink_connect`, `dblink_send_query`, `pg_sleep`, `pg_sleep_for`, `pg_sleep_until`, toda la familia `pg_advisory_*` y `pg_try_advisory_*`, `pg_read_file`, `pg_read_binary_file`, `pg_ls_dir`, `pg_stat_file`, `query_to_xml`, `query_to_xml_and_xmlschema`, `pg_logical_emit_message`, `pg_notify`, `pg_reload_conf`, `pg_rotate_logfile`, `pg_switch_wal`, `pg_switch_xlog`, `pg_promote`, `pg_stat_reset`, `lo_creat`, `lo_create`, `lo_open`, `lowrite`, `lo_put`, `lo_from_bytea`, `lo_truncate`, `nextval`, `setval`.
4. Las 45 plantillas de catálogo deben seguir pasando: hay tests que las recorren (`mssql_test.go`, `postgres_test.go`); ejecútalos.
5. Tests: cada cadena de arriba, con la construcción prohibida **incrustada** (nunca como primer token), por dialecto. Hoy se pueden borrar `MERGE`, `GRANT` o `EXEC` de la lista sin que falle ningún test; arréglalo con una tabla que pruebe `SELECT 1 <PALABRA> …` para cada entrada.

La lista de funciones es de mejor esfuerzo y nunca será completa. La protección real es: cuenta sin permisos de escritura (1.1), transacción de solo lectura en PostgreSQL (ya existe), transacción con rollback en SQL Server (1.2). Dilo así en la documentación (1.8).

### 1.4 PostgreSQL drena el resultado entero al cortar en 500 filas `[R]`
`postgres/query_exec.go:96-104`: el `defer` ejecuta `rows.Close()` antes que `cancel()`, y pgx lee todos los mensajes restantes hasta `CommandComplete`. Confirma el comportamiento en `pgconn` de la caché de módulos. **Arreglo:** al alcanzar el límite, llama a `cancel()` antes de `rows.Close()`.

### 1.5 Topes de carga `[R]`
- La exportación completa no tiene tope de filas ni de bytes, y `activeQueryExports` no limita la concurrencia. Añade constantes: una exportación a la vez (semáforo global), máximo de filas y de bytes; al llegar al tope, termina con un indicador `truncated` en el resultado y un aviso en la UI.
- Sin tope de tamaño por celda (`internal/scanner/query_exec.go:84-107`): 500 filas de `varbinary(max)` pueden ser gigabytes en memoria y en JSON hacia la UI. Trunca celdas por encima de ~64 KiB con un marcador visible.
- Sin longitud máxima del SQL ni del JSON importado: añade límites y errores localizados.

### 1.6 Fidelidad y seguridad de los datos exportados
- `[R]` Inyección de fórmulas en CSV: `internal/app/query_export.go:296,385` y `frontend/src/utils/queryExport.ts:20-25` escriben tal cual las celdas que empiezan por `=`, `+`, `-`, `@`, tabulador o retorno. Antepón `'`. Añade BOM UTF-8.
- `[S]` `internal/scanner/query_exec.go:105`: la rama por defecto usa `fmt.Sprint`, que para `pgtype.Numeric`, arrays, `jsonb` o intervalos imprime un volcado de struct. Confírmalo con un test y maneja `driver.Valuer`, `json.Marshaler` y `fmt.Stringer`.
- `[R]` `NaN`/`Inf` hacen fallar `json.Marshal` y abortan la exportación: conviértelos a cadena.
- `[R]` `bigint` por encima de 2^53 pierde precisión en JSON hacia la UI: envíalo como cadena.
- `[R]` Markdown (`queryExport.ts:27-29`) solo escapa `|` y saltos de línea: escapa primero `\`, luego `|`, acento grave, `<` y `>`.
- `[R]` `query_export.go:230-231` hace `os.Remove` y luego `os.Rename`: si falla el rename se pierde el archivo previo del usuario. Usa solo `os.Rename` (en Windows sustituye el destino).

### 1.7 Importación y ejecución de consultas guardadas
- `[V]` `saved_queries.go:214-229`: la importación conserva el `ID` del archivo y hace upsert, así que el archivo de un compañero puede sustituir en silencio el SQL de una consulta local de confianza. Regenera los IDs al importar y haz toda la importación en una transacción.
- `[R]` `QueriesView.vue:230-232,319-320`: el servidor destino de la importación se preselecciona con `servers[0]`. Déjalo vacío y obligatorio; muestra el nombre del servidor junto a cada consulta.
- `[R]` `QueryRunnerModal.vue:43-69`: no hay cancelación (el modal queda bloqueado mientras corre), no hay secuenciado (el resultado tardío de la consulta A puede aparecer bajo B) y "Guardar y ejecutar" / `autoRun` ejecutan sin mostrar el destino.
  - Backend: añade `run_id` a la petición y un `CancelReadOnlyQuery(runID)` con el mismo patrón que `CancelQueryExport`.
  - Frontend: botón Cancelar, contador de secuencia que descarte respuestas viejas, y un clic explícito tras mostrar `servidor (motor) / base`.
- `[R]` `QueryResultsPanel.vue:157-166`: la exportación completa usa el SQL del área de texto (`sqlDraft`), no el que produjo la vista previa. Guarda `executedSql`/`executedDb` de la última ejecución correcta y exporta esos; deshabilita exportar si el borrador cambió.
- `[R]` `QueryResultsPanel.vue:67-74,346`: usa `String(row[idx])` (muestra `[object Object]`); reutiliza `stringifyCell` y limita el texto mostrado por celda.
- `[R]` `QueryRunnerModal.vue:33,79`: resultados (filas reales) y contraseña efímera permanecen en memoria tras cerrar. Límpialos al cerrar y en `onDeactivated`.
- `[R]` `QueriesView.vue:194`: sufijo `(copia)` fijo en español → clave i18n.
- Añade un aviso de una línea en el ejecutor: los resultados son datos reales y, en SQL Server, la lectura es `READ UNCOMMITTED` (puede incluir datos no confirmados).

### 1.8 Textos públicos que ya no son ciertos `[V]`
Reescribe para que digan la verdad: el **escaneo de catálogo** usa solo plantillas fijas; las **consultas ad-hoc** son opcionales, se validan, exigen auditoría verde, corren en sesión de solo lectura (PostgreSQL) o transacción con rollback (SQL Server); las filas se muestran y exportan solo por acción del usuario y nunca se guardan en SQLite, bundles ni contexto de IA.

Lugares: `README.md:15` y `:17`; `site/index.html:100` y `:214`; `site/i18n/es.json` y `en.json` líneas 21, 23 y 50; `frontend/src/i18n/locales/en.ts` y `es.ts` líneas 52, 86, 91-92, 276 y 422; en el spec, líneas 40, 44, 50, 58, 63, 98 y 236 (añade una sección "Consultas ad-hoc" en vez de borrar historia, y corrige la afirmación de que `ApplicationIntent=ReadOnly` protege de escrituras).

---

## Bloque 2 — IA y privacidad (alto)

### 2.1 La clave guardada se envía a cualquier host `[V]`
`internal/app/ai_config.go:226` (`resolveAIKey`) recupera la clave del llavero solo por `ProviderID`. `TestAIConnection` y `ListAIModels` aceptan una `base_url` cualquiera desde la UI.
**Arreglo:** cuando la clave del borrador venga vacía, usa la guardada solo si la `BaseURL` normalizada de la petición coincide con la de la configuración guardada; si no, devuelve un error localizado "introduce la clave".

### 2.2 El modal conserva la clave al cambiar de proveedor `[V]`
`frontend/src/components/AISettingsModal.vue:111` (`applyPreset`) no limpia `form.api_key`, y con el preset `custom` tampoco `base_url` ni `model`.
**Arreglo:** en `applyPreset` vacía `api_key`, `showApiKey`, y fija siempre `base_url` y `model` (cadena vacía para `custom`). Limpia la clave al cerrar el modal. Añade secuenciado a "probar conexión" y "detectar modelos" (`:129-159`) para descartar respuestas de un proveedor anterior. El preset de Azure no debe poner el marcador `https://TU-RECURSO…` como valor real: déjalo vacío y úsalo solo como `placeholder`.

### 2.3 Redirecciones con la clave adjunta `[V]`
Los tres `http.Client` (`internal/ai/client.go:209`, `internal/ai/providers.go:261,329`) no definen `CheckRedirect`. Go solo quita `Authorization` en un salto entre hosts; `x-api-key` y `api-key` viajan, y el cuerpo se reenvía en 307/308.
**Arreglo:** un único constructor en `internal/ai` con `CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }`, usado en los tres sitios. Un 3xx pasa a ser un error claro.

### 2.4 La anonimización del export deja escapar hosts `[V]`
El bundle ya registra los hosts antes de limpiar rutinas (`internal/bundle/payload.go:21-49`), pero `exporter.Render` no: construye `NewRedactor(data.Servers, data.Snapshots)` (`internal/exporter/exporter.go:440`), limpia rutinas en `:559` y registra los hosts de los links después, en `:572`. Un `[ORA-PROD01].db.dbo.t` dentro de una rutina sale sin anonimizar.
**Arreglo:** mueve el pre-registro de `payload.go` al exportador (una función compartida) y llámalo antes de limpiar nada, con los hosts de **todos** los links y referencias de código de los servidores implicados, no solo los seleccionados. Además:
- `[R]` añade detección de IPv6, rutas UNC `\\host\recurso` y valores de `Server=` / `Data Source=` / `host=`;
- `[R]` `redactor.go:246-266` trata `.` como frontera: con un host corto `srv` registrado, `srv.corp.example.com` queda `HOST_01.corp.example.com`. Trata `.` seguido de letra como parte del token;
- `[R]` pasa por `scrubText` los campos que hoy salen crudos: título, grupo y etiquetas de consultas guardadas, y `Provider` de los links (`exporter.go:469,486,579-585`, `render_json.go:150,188,231`).

### 2.5 Copiar y la barra de privacidad `[R]`
- `frontend/src/views/ContextBuilderView.vue:100-111,197-209`: si el refresco de la vista previa falla (p. ej. tras activar la anonimización), `ensureFreshPreview` devuelve la vista **anterior** y Copiar la pone en el portapapeles. Devuelve `null` cuando la firma no coincida tras refrescar y aborta la copia con el error.
- `:346` y `en.ts:422`: la barra "0 filas de datos · 0 contraseñas" es un texto fijo. Píntala desde `preview.privacy_summary` y muestra "desconocido" si la vista previa falló o está desfasada.
- `frontend/src/stores/contextBasket.ts:42-66`: la auto-limpieza usa `navigator.clipboard.writeText('')`, que falla cuando la ventana no tiene foco (el usuario ya está en el LLM), traga el error, borra el portapapeles aunque su contenido haya cambiado y dice "copiado" aunque la API no exista. Usa `ClipboardSetText` / `ClipboardGetText` del runtime de Wails, borra solo si el contenido sigue siendo el copiado e informa del fallo. Corrige el test `ContextBuilderView.spec.ts:304`, que fija el borrado incondicional.
- `:238-248`: "Guardar archivo" escribe el export crudo mientras la vista previa y Copiar aplican la plantilla de prompt elegida. Que guarde lo mismo que se ve.

### 2.6 Envío al proveedor `[R]`
- `internal/app/ai_config.go:142-169`: no hay tope de tamaño antes de enviar. Rechaza por encima de un máximo de tokens estimados con un error que pida reducir la selección.
- `internal/ai/client.go:182-230`: `max_tokens` fijo y no se detecta truncado. Comprueba `stop_reason == "max_tokens"` / `finish_reason == "length"` y devuelve "respuesta truncada, selecciona menos".
- `client.go:102-116`: un borrador inválido descarta el lote entero y las claves no se validan. Salta los inválidos devolviendo un recuento, limita `target_kind` a `server|database|object|column|routine`, exige que `target_key` esté en el conjunto de claves exportadas en esa petición, y limita cantidad y longitud de notas.
- `client.go:353-379`: `ValidateBaseURL` acepta `https://user:pass@host` y parámetros de consulta, que acaban en claro en `app_settings`. Rechaza `u.User != nil` y admite solo el parámetro `api-version`.
- El aviso de privacidad del modal (`ai.privacyNotice`) debe nombrar el host de destino y las categorías que se envían (esquema, código de rutinas, SQL de consultas guardadas).

### 2.7 Identificadores de modelo obsoletos `[V]`
`frontend/src/utils/aiPresets.ts:41-42` usa `claude-3-7-sonnet-latest` y `claude-3-5-haiku-latest`. Los vigentes son `claude-sonnet-5-5` (por defecto), `claude-opus-5-5` y `claude-haiku-5-5`. Actualiza también `AISettingsModal.spec.ts:75-77` y `internal/ai/client_test.go:297`. Quita de OpenRouter la sugerencia `anthropic/claude-3.7-sonnet` (no inventes un sustituto). Si el usuario escribe `https://api.anthropic.com` sin `/v1`, `providers.go:80-82` produce un 404: añade `/v1` cuando la ruta esté vacía.

---

## Bloque 3 — Pendientes de la revisión anterior

### 3.1 Bóveda `[R]`
- `internal/secrets/vault.go:101-105`: si al activar la frase maestra falló el borrado de `vault.key` o de la copia en el llavero, nada lo reintenta y la frase se puede saltar con la sesión de Windows. Al arrancar con frase activa, borra ambos (mejor esfuerzo).

### 3.2 Claves de anotación
- `[R]` El formato `server_id/db/schema.obj[.col]` se construye en tres sitios (`internal/exporter/exporter.go:762-797`, `internal/app/explorer.go:577-650`, `frontend/src/utils/annotations.ts:8-37`) y los comparadores aceptan unas diez formas, dos de ellas sin servidor (`db/schema.obj`, `db.schema.obj`). **Arreglo:** un único constructor en Go usado por exportador y explorador; el backend devuelve las claves ya construidas en `ObjectDetail` (objeto y columnas) y el frontend deja de reconstruirlas; elimina de los comparadores las formas sin servidor.
- `[R]` `explorer.go:553-573` (`saveAnnotationDrafts`): lee y luego escribe sin transacción. Hazlo en una transacción con actualización condicional (`… WHERE source = 'ai_draft'`).
- `[R]` `frontend/src/views/ExplorerView.vue:177-216` (`openAnnotationHit`): sigue cayendo a `res.objects[0]` y resuelve por nombre suelto. Parsea la clave, casa por servidor y base, y nunca caigas al primer resultado.

### 3.3 Sanitizador `[R]`
- `"password": "x"` (JSON/YAML) no se redacta en `scanner.SanitizeSecrets`; solo el bundle lo hace (`internal/bundle/payload.go:15-16`). Mueve ese patrón a `SanitizeSecrets` y bórralo del bundle.
- `internal/analyzer/refs.go:196-214`: `OPENROWSET('prov','srv';'user';'pass', …)` guarda la contraseña en `code_references.TargetServerRaw`. Parte el argumento por `;` de primer nivel y quédate con el primer segmento.
- Sobre-redacción: `WHERE token = @t` queda `token = ***REDACTED***`. En la rama por defecto de `consumeSecretValue`, no redactes si el valor empieza por `@` o es una llamada a función.

### 3.4 Script de solo lectura generado `[R]`
- `internal/scanner/postgres/audit.go:107,124-128` y `mssql/audit.go:87,113-117` escriben `EngineVersion` y mensajes (que incluyen nombres de base) en líneas `--` sin escapar. Un nombre de base con salto de línea inyecta SQL en un script que un administrador pegará. Un helper que sustituya CR/LF y caracteres de control, usado en todas esas líneas.
- `mssql/audit.go:83-86`: con autenticación Windows emite `CREATE LOGIN [tejonmap_ro] FROM WINDOWS`, que es inválido. Emite un marcador `[DOMINIO\usuario_ro]`.

### 3.5 Analizador y resolución de enlaces `[R]`
- `internal/analyzer/refs.go:27-28`: `schema.tabla.columna`, métodos XML (`T.c.value(...)`) y `a..b` de PL/pgSQL se reportan como referencias entre bases. No detectes nombres de 3 partes en orígenes PostgreSQL; en T-SQL exige un token previo `FROM|JOIN|INTO|UPDATE|EXEC|EXECUTE|APPLY` (o `,` en una lista `FROM`) y descarta coincidencias seguidas de `(`.
- `internal/analyzer/resolver.go:72-81,175-196`: casa solo por host e ignora instancia, puerto y motor. Compara instancia y puerto cuando el destino los traiga; si quedan varios candidatos, prefiere el motor que corresponda al proveedor y, si no, deja el nodo sin asociar.

### 3.6 Mayúsculas y minúsculas `[R]`
- `internal/scanner/postgres/postgres.go:400-405`: las claves de mapa van en minúsculas; `"Orders"` y `orders` colisionan. Quita el `ToLower`.
- `internal/app/scan_runner.go:230-239,443-446`: `stableDBID` y `existingByName` pasan a minúsculas. Para PostgreSQL usa el nombre exacto. Las bases ya guardadas conservan su ID porque se buscan primero por nombre; cúbrelo con un test.

### 3.7 Auditoría previa `[R]`
- `scan_runner.go:41`: la auditoría solo se repite si el estado es `none`, así que un verde antiguo se da por bueno. Repítela al inicio de cada escaneo (son pocas consultas).
- `internal/scanner/mssql/queries.go:11-33`: no detecta `ALTER ANY LOGIN`, `ALTER ANY DATABASE`, `IMPERSONATE ANY LOGIN` ni concesiones de escritura a nivel de objeto. Añádelas (`HAS_PERMS_BY_NAME` y un `EXISTS` sobre `sys.database_permissions` clase 1).

### 3.8 Bundle `[R]`
- `internal/bundle/bundle.go:440-448`: `ApplyImport` llama a `ReplaceServerMeta` sin `SessionsFailed: true`, y borra las sesiones locales del servidor. Pásalo.
- `bundle.go:508-518`: un bundle anonimizado sustituye rutinas y links locales por copias con `HOST_01` / `***REDACTED***`. Para bases que ya tienen un escaneo local, fusiona solo anotaciones, presets y enlaces manuales, salvo política `force_overwrite`.
- `bundle.go:296-299`: `ObjectsAdded` etc. son el total del archivo, no una diferencia. Calcula la diferencia real o renombra los campos a totales (lo que sea menos código) y ajusta la UI.
- `internal/app/context_bundle.go:262,283`: `os.ReadFile` sin tope. Comprueba el tamaño con `Stat` antes de leer.
- `frontend/src/components/BundleModal.vue:119-149`: la vista previa no se invalida al cambiar la frase ni tiene secuenciado, y nada liga "aplicar" al archivo previsualizado. Añade secuenciado, invalida al cambiar frase o política, y envía el `content_sha256` de la vista previa para que el backend lo verifique.

### 3.9 Rutas desde JS y registro `[R]`
- `SaveAIContextFile`, `ExportTeamBundle`, `PreviewTeamBundle`, `ImportTeamBundle` siguen aceptando una ruta como parámetro (se ignora en modo escritorio, se respeta si `ctx == nil`). Quita el parámetro de las firmas enlazadas y deja variantes no exportadas para los tests.
- Solo `main.go` registra algo. Añade `log` en `internal/app` para los errores hoy descartados con `_ =` (`finishRun`, `MarkInterruptedScanRuns`) y los errores del escaneo, sin SQL, hosts ni secretos.

---

## Bloque 4 — Datos, almacenamiento y arranque

- `[S]` `main.go:54`: `io.MultiWriter(os.Stderr, f)` se detiene en el primer escritor que falla, y en un ejecutable sin consola `os.Stderr` es inválido, así que el archivo de log quedaría siempre vacío. Pon el archivo primero (`io.MultiWriter(f, os.Stderr)`) y añade un test con un primer escritor que falla.
- `[R]` `main.go:100-118`: no hay bloqueo de instancia única; una segunda instancia marca como `interrupted` el escaneo en curso de la primera. Añade `SingleInstanceLock` a las opciones de Wails y usa `INSERT OR IGNORE` al registrar migraciones.
- `[R]` `internal/scanner/mssql/scan_server.go` (bloque `scanAgentJobSteps`): un `msdb` denegado, normal en cuentas de solo lectura, activa `LinksFailed`, lo que congela para siempre los linked servers y deja cada escaneo como `partial`. Usa un indicador propio para job steps, o limita el borrado a `link_type != 'job_step'`.
- `[R]` `internal/storage/migrations/002_queries_bookmarks.sql:27`: `catalog_bookmarks.database_id` es `ON DELETE CASCADE`, así que los marcadores del usuario se borran si una base deja de aparecer en un escaneo (renombrado, pérdida de visibilidad). Nueva migración 003 que reconstruya la tabla con `ON DELETE SET NULL` y añada índices en `foreign_keys(src_object_id)`, `foreign_keys(dst_object_id)`, `catalog_bookmarks(database_id)`, `saved_queries(database_id)` y `external_links(resolved_server_id, resolved_database_id)`.
- `[S]` `internal/storage/store.go:49`: transacciones diferidas con un pool de 4 conexiones; leer y luego escribir puede dar `SQLITE_BUSY_SNAPSHOT`, que `busy_timeout` no reintenta. Confirma que el driver admite `_txlock=immediate` en el DSN y añádelo.
- `[S]` `internal/rag/retriever.go:379`: `bm25(docs, 8.0, 4.0, 1.5)` asigna los pesos por orden de columna y la tabla empieza con cuatro columnas `UNINDEXED`, así que el refuerzo del título no se aplica. Usa `bm25(docs, 0, 0, 0, 0, 8.0, 4.0, 1.5)`, ordena por `rank, doc_id` (hoy el empate es aleatorio) y fija `SetMaxOpenConns(1)` en la base en memoria. Test: un acierto en el título debe quedar por delante de uno en el cuerpo.
- `[R]` `internal/app/service.go:431-458`: borrar un servidor deja sus anotaciones (`<server_id>/…`) y borra la contraseña del llavero antes que la fila. Borra las anotaciones por prefijo en la misma transacción y la contraseña al final.
- `[R]` `internal/app/context_bundle.go:554-566` (usado por `bookmarks_rag.go:86`): `SuggestSmartContext` hace una consulta de columnas por objeto. Usa `ListColumnsByObjectIDs`.
- `[R]` `internal/scanner/postgres/scan.go:217,256` y `mssql/scan_db.go:~190`: si falla la consulta de `CHECK`/`ENUM` solo se añade una advertencia y las columnas se reemplazan, perdiendo los valores guardados. Conserva los valores anteriores cuando esa consulta falle.
- `[V]` `go test ./...` recoge un paquete Go dentro de `frontend/node_modules` (`flatted`). En CI y en el README usa `go test . ./internal/...`.

---

## Bloque 5 — Frontend

- `[R]` **Vistas desfasadas con KeepAlive.** `App.vue:171` mantiene las vistas vivas, pero todas cargan solo en `onMounted`. Tras escanear, importar o borrar, Mapa, Explorador, Constructor y Consultas muestran datos viejos. Añade un contador `catalogVersion` en el store de servidores, incrementado en `scan:done`, importación y borrado, y haz que cada vista recargue al cambiar o en `onActivated`. El *watcher* profundo de la canasta (`ContextBuilderView.vue:141-157`) no debe pedir vistas previas mientras la pestaña está oculta.
- `[R]` **Barra de progreso.** `stores/servers.ts:563-574` nunca limpia `scanProgress` ni `lastScanDone`. Bórralos al iniciar un escaneo y en un `scan:done` no completado; muestra la barra solo si `server.scanning`.
- `[R]` **Confirmaciones.** Borrar preset (`ContextBuilderView.vue:302-310`), borrar enlace manual (`MapView.vue:293-302`) e importar con `force_overwrite` (`BundleModal.vue:133-149`) actúan sin confirmar. Extrae el modal de confirmación que ya existe en `ServersView.vue:471-514` a un componente y reutilízalo. Deshabilita editar y borrar servidor mientras escanea (`ServerCard.vue:258-266`).
- `[R]` **Excepción ámbar.** `ServerCard.vue:367-378` permite activarla con un clic viendo solo "N incidencias". Al activar, abre una confirmación que liste los privilegios detectados y la fecha de la auditoría; deshabilítala si no hay informe. Si el guardado falla, devuelve la casilla a su estado real.
- `[R]` **Secretos en memoria.** `ServerFormModal.vue:64-103`, `UnlockModal.vue:33-42`, `BundleModal.vue:57-68` y `ServersView.vue:40` (`ephemeralPasswords`) conservan contraseñas y frases tras cerrar. Límpialas al cerrar y tras el éxito.
- `[R]` **Valores por defecto inseguros.** `ServerFormModal.vue:51,81`: un servidor nuevo nace con `trust_server_cert: true` y un `tls_mode` vacío cae a `'disable'`. Pon `false` y `'true'`.
- `[R]` **La contraseña guardada sigue al host.** Con `ServerFormModal.vue:148-159` e `internal/app/service.go:526-536`, editar el host y probar conexión sin reescribir la contraseña envía la guardada al host nuevo. En el backend, no uses la contraseña guardada si host, puerto, instancia, usuario o modo de autenticación difieren de lo guardado; en la UI, exige reescribirla.
- `[R]` **Modales.** `composables/useModalA11y.ts`: cada modal registra su propio `keydown` en `document`, así que Escape cierra dos modales apilados. Mantén una pila a nivel de módulo y deja que solo el superior gestione teclas. Asocia etiquetas e inputs (`for`/`id`) en `ServerFormModal`, `UnlockModal`, `ManualLinkModal`, `BundleModal`, `CatalogBookmarkControl`; añade `aria-labelledby` en `QueryRunnerModal`, `QueryFormModal` y los modales de `QueriesView`; no permitas cerrar con Escape mientras se guarda o importa.
- `[R]` **Carreras.** Añade secuenciado en `ContextCatalogBrowser.vue:60-107`, `SmartContextPanel.vue:30-82` (y bloquea Enter mientras busca; limpia `result` al cambiar parámetros), `PermissionLensPanel.vue:143-170` y `stores/servers.ts:480-492` (`fetchServers`).
- `[R]` **Mapa.** `MapView.vue:132-141` con `utils/graphLayout.ts:232-401`: cada clic recalcula todo el layout con dagre y deshace el arrastre manual. Calcula posiciones una vez por carga y aplica el atenuado como pase de estilos. `MapContextMenu.vue`: devuelve el foco al disparador al cerrar, limita la altura al viewport. `MapFilterBar.vue:42-48` lista MySQL, MariaDB y Oracle, que el producto no soporta: quítalos. `mapContextActions.ts:111,148` pasa el id como nombre visible de la base.
- `[R]` **Textos fijos.** `mapContextActions.ts:57` (`'Nivel 2 →'`), `ExplorerView.vue:285-301`, `ContextBuilderView.vue:346` (`'ON'/'OFF'`), `ServerCard.vue:187,507`, `PermissionLensPanel.vue:~245`, `types/api.ts:318,325`, marcadores en `aiPresets.ts` → claves i18n.
- `[R]` **Accesibilidad restante.** Contraste: blanco sobre `emerald-600`/`amber-600` a 11 px (`ServersView.vue:88,98`), `text-tejon-emerald` sobre blanco (`ExplorerView.vue:372`), `text-slate-400` a 10 px (`BundleModal.vue:274`, `ContextPresetsCard.vue:65`). Nombres accesibles en los botones "×" y "+" de la canasta y en editar/borrar de `ServerCard`; `aria-current` en la pestaña activa de `SidebarNav`.
- `[R]` **Arranque.** `App.vue:137-169` muestra el error de `getAppStatus` pero sin botón de reintento: añádelo.
- `[R]` **Borrar servidor** no lo quita de la canasta ni de las cachés por servidor (`stores/servers.ts:505-517`).

---

## Bloque 6 — Entrega, CI y documentación

- `[R]` `.github/workflows/ci.yml`: añade `permissions: contents: read`, `concurrency` con cancelación, `timeout-minutes`, `npm audit --omit=dev --audit-level=high`, fija la versión de `govulncheck` (`:38` usa `@latest`) y añade un trabajo en Windows que haga un `wails build` de humo.
- `[S]` `ci.yml:24-35`: el trabajo de Ubuntu compila el paquete raíz, que importa Wails, con `CGO_ENABLED=0`. No se comprobó si falla; revisa el último resultado de CI antes de cambiarlo.
- `[R]` `.github/workflows/release.yml`: fija `softprops/action-gh-release` (`:109`) y las demás acciones a un SHA de commit; pon `permissions: {}` a nivel de workflow y da `contents: write` solo a un trabajo de publicación separado; falla si el tag no coincide con `VERSION`; pasa `inputs.version_override` por `env:` en vez de interpolarlo (`:59,75`); falla si el SHA de git está vacío (`:77-84`); añade atestación de procedencia (`actions/attest-build-provenance`).
- `[R]` `scripts/build.ps1`: en un tag exacto no añadas el sufijo de commit (`:47-55`, contradice `AGENTS.md:12`), falla si git no responde (`:17-21`), añade `-trimpath`. `wails.json:6`: `npm ci` en vez de `npm install`.
- `[R]` Versiones: `VERSION` 1.6.0, `wails.json` 1.0.0, `frontend/package.json` 0.1.0, `site/version.json` 1.0.0-dev. Alinea y amplía `internal/buildinfo/buildinfo_test.go:112-124` para que falle si `frontend/package.json` o `site/version.json` no coinciden.
- `[R]` `README.md`: dice Go 1.25+ (`:27`) y `go.mod` exige 1.27; describe mal cómo `build.ps1` obtiene la versión (`:33`); los comandos de los tests de integración (`:86-95`) arrancan contenedores sin la base `TejonTestDB` ni los logins que los tests esperan, y usan el mismo puerto que el laboratorio. Corrige y añade un seed de pruebas en `docker/playground`.
- `[R]` Añade `SECURITY.md` (canal privado de reporte), `.github/dependabot.yml` (gomod, npm, github-actions) y en `.gitignore`: `/dist/`, `coverage/`.
- `[R]` `docker/playground`: fija las etiquetas de imagen, añade la cuenta `app_analytics_svc` a la tabla de credenciales del README y un aviso explícito de "solo laboratorio".
- `[R]` `frontend/tsconfig.json`: añade `noUnusedLocals` y `noUncheckedIndexedAccess`; incluye `vite.config.ts` en la comprobación de tipos.

---

## Bloque 7 — Mejoras (opcional, al final)

1. **Gestión de la frase maestra en la UI:** bloquear ahora, cambiar y quitar la frase (hoy solo existen `UnlockVault` y `SetMasterPassphrase` en `internal/app/service.go:283-296`), con espera creciente tras intentos fallidos.
2. **Guardia de deriva de tipos:** `frontend/wailsjs` está ignorado y `types/api.ts` se escribe a mano. Genera los bindings en CI y comprueba con un `satisfies` que cada método llamado existe con la misma aridad.
3. **Tests que faltan:** stores de Pinia, `useModalA11y` (trampa y restauración de foco), casos límite de los formateadores (fórmulas, BOM, NULL, números grandes), secuenciado y cancelación del ejecutor, validación de importación, y el caso de host solapado (`srv` frente a `srv.corp.local`) en el redactor.
4. **Dividir vistas grandes** por sus costuras naturales: `MapView.vue` (foco ER → `useErFocus`; menú contextual → `useMapContextMenu`), `ContextBuilderView.vue` (los seis bloques de chips → `ContextBasketCard`; vista previa y copia → `useContextPreview`), `ExplorerView.vue` (notas → `ExplorerNotesCard`), `ServerCard.vue` (avisos de estado y panel de progreso).
5. **Tabla de resultados:** paginación o virtualización por filas y columnas para resultados anchos.
6. **Firma de código del `.exe`:** requiere un certificado; deja el paso preparado y desactivado, y anótalo como pendiente del autor.
7. **Diseño del sitio:** bordes de acento laterales sobre tarjetas redondeadas en `site/index.html` (líneas 92, 127-145) y `site/styles.css:282`; cámbialos por borde completo o tinte de fondo.

---

## Decisiones ya tomadas (no preguntes; anótalas en el informe)

- Las consultas ad-hoc quedan bloqueadas en servidores ámbar aunque tengan la excepción de catálogo activa.
- La lista de funciones prohibidas es de mejor esfuerzo; la documentación debe decir que la protección real son los permisos de la cuenta y la transacción.
- El selector de anonimización sigue siendo decisión del usuario; no se fuerza en el backend, pero el aviso nombra el host de destino.
- No se añade ninguna dependencia nueva.

## Fuera de alcance

No añadas motores nuevos, no cambies el esquema de cifrado, no reescribas el filtro como parser completo de SQL y no toques la licencia.

## Qué entregar al terminar

Un informe breve con:
1. Por bloque: qué se corrigió, con `archivo:línea` y el test que lo cubre.
2. Hallazgos `[S]` o `[R]` que resultaron falsos al verificarlos, con la evidencia.
3. Lo que no se hizo y por qué.
4. Suposiciones tomadas.
5. Salida final de `go test ./...`, `npm run lint`, `npx vue-tsc --noEmit` y `npm test`.
6. Si el cambio amerita subir versión según `AGENTS.md`, propón el número; no lo cambies sin decirlo.
