# Prompt de segunda ronda — TejonMap

Copia todo lo que está debajo de la línea a la sesión del otro modelo, abierta en la raíz del repositorio.

---

## Tu tarea

Trabajas en TejonMap (app de escritorio Windows: Wails v2, backend Go, frontend Vue 3 + TypeScript + Pinia). Rama `feat/tejonmap-v1`, último commit `7a33d86`, con unos 85 archivos **sin commitear** de una primera ronda de correcciones. No los descartes: son tu punto de partida.

Esa primera ronda se revisó y el resultado fue:

- Build, lint y tests están en verde (Go 14 paquetes; Vitest 14 archivos, 83 tests).
- Los bloques 5, 6 y 7 de `docs/PROMPT-correcciones.md` se aplicaron, con defectos (Parte B).
- Los bloques 1 a 4 **no se aplicaron**, salvo fragmentos (Parte A). Son los de mayor riesgo.
- `README.md` y `SECURITY.md` describen como hechas protecciones que el código no tiene (Parte C).

Esta ronda tiene cuatro partes, en este orden: A (pendientes), B (defectos de la primera ronda), C (documentación veraz), D (función nueva: Bitácora + preguntas a la IA).

## Reglas de trabajo

1. Lee primero `AGENTS.md`, `docs/PROMPT-correcciones.md` y este archivo completos.
2. Las reglas del primer prompt siguen vigentes: verificar cada hallazgo en el código antes de tocarlo, test que falla primero, cambio mínimo, sin dependencias nuevas (Go ni npm), sin conectar a bases reales, paridad i18n es/en, no debilitar tests, sin `push`, sin tags, sin tocar `LICENSE`.
3. Marcas de confianza: `[V]` verificado leyendo el código, `[R]` reportado por un revisor sin segunda comprobación, `[S]` sospecha. Confirma `[R]` y `[S]` antes de arreglarlos y di cuáles resultaron falsos.
4. Las líneas citadas son del árbol de trabajo actual y pueden moverse: localiza por símbolo.
5. **No escribas en la documentación nada que el código no haga.** Cada frase de seguridad que añadas o conserves en `README.md`, `SECURITY.md`, `site/` o los textos de la app debe poder citarse con `archivo:símbolo` y un test en tu informe final.
6. **No declares hecho lo que no hiciste.** El informe final lleva una tabla con *todos* los puntos de las partes A a D y su estado: hecho, parcial (qué falta) o no hecho (por qué).
7. Todo SHA de una GitHub Action que fijes se comprueba con `git ls-remote https://github.com/<owner>/<repo> refs/tags/<tag>` y pegas la salida en el informe.
8. Tras cada parte: `go build ./... && go vet ./... && go test . ./internal/...` y, en `frontend/`, `npm run lint`, `npx vue-tsc --noEmit`, `npm test`. Además `node scripts/validate-site.mjs` y `node frontend/scripts/check-wails-bindings.mjs --from-go`.
9. No hagas commits salvo que el usuario lo pida. No te detengas a preguntar: anota cada suposición y sigue.

---

## Parte A — Bloques 1 a 4 pendientes

El detalle de cada punto (defecto, ubicación y arreglo) está en `docs/PROMPT-correcciones.md` y sigue vigente tal cual. Aquí va solo el estado real y las enmiendas.

| Punto | Estado hoy | Qué falta |
|---|---|---|
| 1.1 Compuerta de auditoría | Parcial `[V]` | Ver enmienda A1 |
| 1.2 Transacción con rollback en SQL Server | No hecho `[V]` | Todo. `internal/scanner/mssql/query_exec.go` sigue con `ro.QueryContext` en autocommit |
| 1.3 Filtro por dialecto | No hecho `[V]` | Todo. `readonly_guard.go` está intacto |
| 1.4 Drenado en pgx | No hecho | Todo |
| 1.5 Topes de carga | No hecho `[V]` | Todo |
| 1.6 Fidelidad de exportación | Parcial `[V]` | Ver enmienda A2 |
| 1.7 Importar y ejecutar consultas guardadas | No hecho `[V]` | Todo. `ImportSavedQueriesJSON` conserva IDs y no es atómico |
| 1.8 Textos públicos | Mal hecho `[V]` | Ver Parte C |
| 2.1 Clave de IA ligada a su URL | No hecho `[V]` | Todo. `resolveAIKey` sigue buscando solo por proveedor |
| 2.2 `applyPreset` | Hecho en parte `[V]` | Limpia `api_key`; falta subir `testSeq`/`modelsSeq` (B3) |
| 2.3 Redirecciones | No hecho `[V]` | Todo. No hay `CheckRedirect` en el repo |
| 2.4 Anonimización del export | Parcial `[V]` | Ver enmienda A3 |
| 2.5 Copiar con vista previa obsoleta | No hecho `[V]` | Todo (el informe anterior lo dio por hecho) |
| 2.6 Límites y validación de IA | No hecho | Todo |
| 2.7 Modelos por defecto | No hecho `[V]` | `frontend/src/utils/aiPresets.ts` sigue con `claude-3-7-sonnet-latest` |
| Bloque 3 completo | No hecho `[V]` | Todo |
| Bloque 4 completo | No hecho `[V]` | Todo, salvo `go test . ./internal/...` en CI |

### Enmienda A1 — compuerta de auditoría
Hoy `saved_queries.go` y `query_export.go` solo comparan `LastAuditStatus == storage.AuditAmber`. Sustituye ambas comprobaciones por un único helper `requireAdHocQueryAllowed(srv)`:

- `AuditNone` → error localizado que pide ejecutar la auditoría previa. Esto cierra además un hueco `[V]`: `SaveServer` pone el estado en `AuditNone` cuando cambia la conexión o se reescribe la contraseña, así que hoy editar un servidor ámbar lo desbloquea.
- `AuditAmber` → error, aunque `ROOverrideAllowed` esté activo.
- `AuditGreen` y `AuditRed` → permitido (rojo significa metadatos insuficientes, no escritura; confírmalo en `scan_runner.go` antes de darlo por bueno).

El test actual busca la cadena "ÁMBAR" en el error: cámbialo para comparar con `msg(locale, "query.blocked_amber")` y añade los casos `none`, `red`, `green` y "editar servidor ámbar".

### Enmienda A2 — CSV
La neutralización de fórmulas solo existe en `frontend/src/utils/queryExport.ts` (copiar y guardado de respaldo). La exportación a archivo real pasa por Go (`internal/app/query_export.go`, `formatCellText`) y no tiene neutralización, BOM ni escape Markdown completo `[V]`. Además la regla actual rompe datos `[V]`: antepone `'` a todo lo que empiece por `-` o `+`, así que `-5` sale como `'-5`.

Regla única, implementada igual en Go y en TypeScript:
- Solo se neutralizan celdas de tipo texto. Los números tipados nunca.
- Un texto que es un número con signo (`^[+-]?\d+([.,]\d+)?$`) no se toca.
- El resto de textos que empiecen por `=`, `+`, `-`, `@`, tabulador o retorno de carro llevan `'` delante.
- BOM solo en el archivo guardado, no en el texto copiado al portapapeles.
- `formatResultsJSON`: convierte `bigint` a cadena en el `replacer`, o quita la rama y su test si confirmas que Wails nunca entrega `bigint`.

Tests: `-5` numérico, `"-5"`, `"+34 600…"`, `"=1+1"`, `"@SUM(A1)"`, cabeceras, y el camino de Go.

### Enmienda A3 — anonimizador
El pre-registro (`NewRedactorWithLinks`) existe. La "frontera de dominio" que afirmó el informe anterior no existe `[V]`: `hasRedactBoundary` no trata el punto como parte del nombre.

- Lado izquierdo: si un FQDN registrado va precedido de `etiqueta.` (p. ej. `mail.srv.corp.local`), extiende la coincidencia hacia la izquierda y sustituye el nombre completo por un alias propio.
- Lado derecho de nombres cortos: no se puede distinguir léxicamente `srv.otra.local` de un nombre de cuatro partes `srv.db.dbo.tabla`, y este segundo caso debe seguir anonimizándose. Déjalo como está y documenta el límite con un comentario `shortcut:` y en `SECURITY.md`.
- Añade tests para ambos casos, IPv6, `host,puerto` y `host\instancia`.

### Enmienda A4 — PostgreSQL
`defaultAdHocPGQuery` (`internal/scanner/postgres/query_exec.go`) ejecuta `conn.Query` sin transacción; la sesión depende de `default_transaction_read_only=on`. Envuélvela en `BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})` con rollback en la limpieza, igual que ya hace `pgxRunner.Query` en `postgres.go`.

---

## Parte B — Defectos introducidos en la primera ronda

### B1. Release
- `[V]` Cuatro SHA de `.github/workflows/release.yml` no corresponden a su tag y no existen. Valores comprobados con `git ls-remote` el 2026-12-03; vuelve a comprobarlos:

| Acción | Tag | SHA correcto |
|---|---|---|
| `actions/attest-build-provenance` | v4.1.0 | `a2bbfa25375fe432b6a289bc6b6cd05ecd0c4c32` |
| `actions/upload-artifact` | v4.4.0 | `50769540e7f4bd5e21e526ee35c689e35e0d6874` |
| `actions/download-artifact` | v4.1.8 | `fa0a91b85d4f404e444e00e005971372dc801d16` |
| `softprops/action-gh-release` | v2.6.2 | `3bb12739c298aeb8a4eeaf626c5b8d85266b0e65` |

- `[V]` Hay un `node_modules/` en la raíz que `.gitignore` no cubre (solo `frontend/node_modules/`). Añade `node_modules/` al `.gitignore`. Comprueba que el directorio solo contiene caché de Vitest (`.vite`, `.cache`) y bórralo.
- `[R]` `scripts/build.ps1` usa `git status --porcelain` con `2>&1`: cuenta archivos sin seguimiento y mezcla avisos de git en el resultado. Usa `--untracked-files=no` y no redirijas stderr a la variable.
- `[R]` `internal/buildinfo/buildinfo_test.go` no compara `frontend/package-lock.json` (campo `version` superior y `packages[""].version`).
- `[R]` `frontend/tsconfig.node.json` quedó sin referencias: bórralo o restaura `references`, lo que deje `vue-tsc --noEmit` comprobando `vite.config.ts`.
- `[S]` `docker/playground/integration-seed/seed-postgres-integration.sql` usa `\connect tejon_demo;`. Quita el punto y coma.
- `[R]` `frontend/scripts/check-wails-bindings.mjs` cuenta mal la aridad con parámetros de tipo función. Deja un comentario `shortcut:` con el límite; no lo reescribas.

### B2. Bóveda y contraseñas (`internal/secrets/vault.go`, `internal/app/service.go`)
- `[V]` `SetMasterPassphrase` acepta una frase nueva con la bóveda desbloqueada sin pedir la actual ni pasar por el freno de intentos. Recházala cuando `passphraseEnabled` sea verdadero (error que remita a `ChangeMasterPassphrase`).
- `[V]` `DisableMasterPassphrase` llama a `persistProtectedDEK` y después a `writeVaultMeta`. Si el segundo falla, queda una copia de la clave sin frase mientras el metadato dice "protegida". **No inviertas el orden** (escribir primero el metadato y fallar después haría que el arranque genere una clave nueva y se pierdan los datos). Arreglo: si `writeVaultMeta` falla, deshaz `persistProtectedDEK` (borra `vault.key` y la entrada del llavero) y devuelve el error. Combínalo con la purga de restos al arrancar del bloque 3.
- `[R]` `applyNewPassphraseLocked`: tras la escritura atómica del metadato, actualiza `v.meta` y `v.passphraseEnabled` de inmediato. Si después falla el borrado de `vault.key` o del llavero, devuelve un error distinto ("frase cambiada, limpieza pendiente") en lugar de dejar memoria y disco desalineados.
- `[V]` `TestConnectionDraft`: cuando `GetServer` devuelve error cae en la rama que reutiliza la contraseña guardada. Devuelve el error.
- `[V]` `sameConnectionTarget` no compara `TLSMode` ni `TrustServerCert`. Añádelos. En el frontend, `targetChangedRequiringPassword` (`ServerFormModal.vue`) debe usar la misma regla: host e instancia sin distinguir mayúsculas, y solo exigir la contraseña cuando `save_password` esté marcado `[R]`.
- `[V]` `LockVault` solo llama a `vault.Lock()`. Antes de bloquear, cancela escaneos y exportaciones en curso reutilizando la lógica de `CancelScan` y `CancelQueryExport`.
- `[R]` El freno de intentos vive solo en memoria y se reinicia al reabrir la app. Se acepta: documéntalo en `SECURITY.md` y con un comentario `shortcut:`.
- `[R]` `UnlockModal.vue`: traduce `ErrUnlockRateLimited` a un mensaje localizado con los segundos de espera y limpia el error al cambiar de modo.

### B3. Guardas de respuestas obsoletas que dejan la interfaz bloqueada
Patrón común `[V en SmartContextPanel]`: el `finally` solo baja la bandera de carga si `seq === actual`, pero otro punto invalida la petición subiendo el contador sin bajar la bandera. Regla: quien sube el contador para invalidar baja la bandera en el mismo sitio.

- `[V]` `SmartContextPanel.vue`: el `watch` de entradas hace `searchSeq++`; añade `searching.value = false`. Hoy basta escribir mientras busca para que el panel no vuelva a buscar.
- `[R]` `ContextCatalogBrowser.vue` (`onServerChange`): baja `loadingCatalog`. Además, en la recarga por `catalogVersion`, conserva `selectedDatabaseId` si sigue existiendo.
- `[R]` `QueryRunnerModal.vue` (`clearSensitiveRunnerState`): baja `executing`.
- `[R]` `AISettingsModal.vue`: al cerrar baja `testing` y `loadingModels`; `applyPreset` debe subir `testSeq` y `modelsSeq` para que una respuesta tardía del proveedor anterior no aparezca bajo el nuevo.
- Un test por componente que reproduzca el bloqueo.

### B4. Regresiones de las vistas
- `[V]` `stores/servers.ts`, manejador de `scan:done`: borra `lastScanDone` cuando el estado no es `completed`/`partial`, así que un escaneo cancelado o fallido sin mensaje no muestra nada y las ramas `cancelled`/`failed` de `ServerScanStatusPanel.vue` son código muerto. Guarda `lastScanDone` siempre; sube `catalogVersion` solo en `completed`/`partial`.
- `[R]` `startScan` limpia progreso y resultado previo antes de que `api.startScan` responda. Límpialos después del éxito.
- `[V]` `ExplorerView.vue`, `refreshExplorerData` → `selectObject`: borra `colNoteDraft`, `colNoteTarget` y el borrador de nota de objeto cuando termina un escaneo o se vuelve a la pestaña. Separa la carga del detalle del reinicio de borradores: los borradores solo se reinician cuando cambia el id del objeto. Si hay un borrador sin guardar, recarga el detalle sin tocarlo.
- `[R]` `stores/servers.ts`: editar un servidor no sube `catalogVersion`. Súbelo en toda edición exitosa.
- `[R]` Borrar un servidor solo quita su id de la canasta; quedan bases, objetos, rutinas y consultas suyas. La canasta guarda listas planas sin servidor asociado, así que vacíala entera al borrar un servidor y avisa al usuario. Deja el comentario `shortcut: vacía toda la canasta; asociar cada entrada a su servidor si esto molesta`.
- `[R]` `MapView.vue`: la recarga por `catalogVersion` en niveles 2 y 3 no refresca `knownServers` ni `dbCatalogObjects`, y si el foco ya no existe solo muestra un error. Refresca ambos y vuelve al nivel 1 cuando el foco desaparezca.
- `[R]` `QueriesView.vue`: tras recargar, descarta `importTargetServerId` y el filtro de servidor si ese servidor ya no existe.
- `[R]` `useModalA11y.ts`: saca el modal de la pila también en `onDeactivated` (las vistas viven en `<KeepAlive>`).
- `[R]` `QueryResultsPanel.vue`: los botones del paginador no tienen nombre accesible.

### B5. Diálogo de excepción ámbar
- `[R]` Muestra `last_scanned_at` bajo el rótulo "Última auditoría registrada" cuando no hay marca en memoria. Causa raíz: el reporte de auditoría no guarda su fecha. Añade `audited_at` al reporte en el backend en el momento de auditar (va dentro de `LastAuditJSON`), elimina el mapa en memoria `auditTimestamps` y el recurso a `last_scanned_at`; si falta, muestra "fecha desconocida".
- `[R]` El diálogo permite confirmar con la lista de incidencias vacía o con un reporte que no es ámbar. Deshabilita "Confirmar" en ambos casos.
- `[R]` `ServerCard.vue`: con `ro_override_allowed` activo y sin reporte cargado, la casilla queda deshabilitada y no se puede revocar la excepción. Permite siempre desmarcarla.

### B6. Exportación desde el modal de ejecución
- `[R]` `QueryRunnerModal.vue` pasa el SQL del editor en ese momento a la exportación a archivo, no el que produjo los resultados visibles. Guarda el SQL ejecutado y exporta ese (es el punto 1.7 del primer prompt).

---

## Parte C — Documentación veraz

Hazla **después** de A y B, describiendo el código tal como quede.

- `[V]` `README.md` (viñeta de consultas ad-hoc) afirma "transacción con `ROLLBACK` forzado (SQL Server)" y "requieren auditoría VERDE". Hoy ninguna es cierta.
- `[V]` `README.md` (viñeta de auditoría previa) afirma que se revisan `ALTER ANY LOGIN/DATABASE` e `IMPERSONATE ANY LOGIN`. Esas comprobaciones no existen en `internal/scanner/mssql`. Impleméntalas (bloque 3, puntos ciegos de la auditoría MSSQL) o quita la frase.
- `[R]` `SECURITY.md` repite la afirmación de la transacción.
- `[V]` `site/index.html` (líneas 100 y 214) y `site/i18n/{es,en}.json` (claves `why.point1Desc`, `faq.a1`) siguen diciendo que nunca ejecuta consultas arbitrarias del usuario. Reescríbelas: existe una biblioteca de consultas de solo lectura escritas por el usuario, con filtro léxico de mejor esfuerzo, compuerta de auditoría, transacción de solo lectura o con rollback, y cuenta de privilegios mínimos como defensa real.
- Revisa con el mismo criterio los textos de la app (`frontend/src/i18n/locales/es.ts`, `en.ts`) y la especificación `docs/superpowers/specs/2026-12-01-tejonmap-design.md`.

---

## Parte D — Función nueva: Bitácora y preguntas a la IA

### Qué pide el usuario
Una bitácora dentro de la app donde describir cada servidor, base de datos, tabla y columna (para qué sirve, cómo reconocerla) y declarar de qué depende (otra columna, tabla o base). Esa información debe llegar a la IA para poder hacerle preguntas sobre consultas y sobre el contexto de la aplicación.

### Qué existe ya (reutilízalo, no lo dupliques)
- **Almacenamiento de descripciones:** tabla `annotations` (`target_kind`, `target_key`, `notes` cifrado, `source`, `revision`, `updated_at`). El backend ya admite los tipos `server`, `database`, `object`, `column` y `routine`: `Store.UpsertAnnotation`, `Service.UpsertAnnotation`, `Service.ListAnnotations`.
- **Consumo:** el exportador ya incluye notas de los cinco tipos (`annotationLookup.forServer/forDatabase/forObject/forColumn/forRoutine` en `internal/exporter/exporter.go`), el recuperador FTS5 ya las indexa (`annByKey` en `internal/rag/retriever.go`) y el paquete de equipo ya las transporta (`internal/bundle/payload.go`).
- **Borradores de IA:** `InferDescriptionsWithAI` ya propone notas con `source = "ai"` sin pisar las humanas.
- **Interfaz:** `ExplorerNotesCard.vue` edita notas de objeto y de columna. No hay interfaz para notas de servidor ni de base de datos.
- **Dependencias detectadas:** claves foráneas (`ForeignKeyRecord`) y referencias en código (`CodeReferenceRecord`). `manual_links` solo une servidores.
- **IA:** `internal/ai` solo sabe pedir borradores de anotaciones (`InferDescriptions`). No hay pregunta libre.
- **Navegación a consultas:** `openNewQueryDraft(QueryDraftIntent)` en `frontend/src/stores/app.ts`.

Por tanto faltan cuatro piezas: una vista, las dependencias declaradas, incluirlas en el contexto y la pregunta libre a la IA.

### Requisito previo
La Parte D va después de A y B. En concreto necesita: el constructor único de claves de anotación (bloque 3), la migración 003 (bloque 4), la limpieza de anotaciones al borrar servidor (bloque 4), y los arreglos de IA 2.1, 2.3 y 2.6 (no envíes la bitácora a un proveedor mientras la clave no esté ligada a su URL).

### D1. Descripciones en todos los niveles
- Sin tabla nueva. Usa `annotations` con las claves canónicas que ya reconoce el exportador: servidor = `server_id`; base = `server_id/nombre_bd`; objeto y columna = las del constructor único del bloque 3.
- El constructor de claves Go y su espejo TypeScript (`frontend/src/utils/annotations.ts`) deben cubrir `server` y `database`. Un test compartido de casos fija que ambos generan la misma clave.

### D2. Dependencias declaradas
Tabla nueva en la **misma** migración 003 del bloque 4:

```sql
CREATE TABLE IF NOT EXISTS catalog_dependencies (
    id           TEXT PRIMARY KEY,
    source_kind  TEXT NOT NULL,   -- database | object | column
    source_key   TEXT NOT NULL,   -- misma clave canónica que annotations
    target_kind  TEXT NOT NULL,   -- server | database | object | column | external
    target_key   TEXT NOT NULL,   -- clave canónica, o texto libre si es external
    notes        TEXT NOT NULL DEFAULT '',  -- cifrado igual que annotations.notes
    source       TEXT NOT NULL DEFAULT 'human',
    updated_at   TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_dependencies_pair
    ON catalog_dependencies(source_kind, source_key, target_kind, target_key);
CREATE INDEX IF NOT EXISTS idx_catalog_dependencies_target
    ON catalog_dependencies(target_kind, target_key);
```

- Claves por nombre, no por id de snapshot, para que sobrevivan a un re-escaneo, igual que las anotaciones.
- `external` cubre lo que no está escaneado ("depende del ERP", "lo alimenta un proceso nocturno").
- `Store`: `UpsertCatalogDependency`, `ListCatalogDependencies(keyPrefix)`, `DeleteCatalogDependency(id)`. Copia el patrón de `UpsertAnnotation`, incluido el cifrado de `notes`.
- `Service` (métodos enlazados, todos con `requireUnlocked`): los mismos tres, validando que origen y destino no sean el mismo y que los tipos estén en la lista permitida.
- Al borrar un servidor, borra sus dependencias en el mismo punto donde el bloque 4 limpia las anotaciones.
- Paquete de equipo: añade el campo `dependencies` al payload con la misma política de mezcla que las anotaciones (lo humano gana sobre `ai`). Un paquete antiguo sin el campo se importa como lista vacía.
- Las dependencias las escribe solo el usuario. La IA no las crea en esta versión.

### D3. La bitácora llega al contexto de IA
- `exporter.ExportDataset` gana `Dependencies`. En Markdown, bajo cada entidad: `Depende de: <destino legible> — <nota>`; en JSON, una lista por entidad.
- El destino se muestra con nombres (`servidor / base / esquema.tabla.columna`), nunca con ids, y pasa por el `Redactor` y `scrubText` como el resto del texto. Test: con anonimización activa no aparece ningún host ni nombre de servidor real en las dependencias.
- `rag.Dataset` gana `Dependencies`: la nota y el nombre del destino se añaden al cuerpo del documento del origen **y** del destino, para que "¿qué depende de X?" recupere ambos.
- Las notas de servidor y base ya se exportan; añade el test que lo fije.

### D4. Vista "Bitácora"
Pestaña nueva `logbook` en `NavTab` (`stores/app.ts`, `SidebarNav.vue`, `App.vue`), con `aria-current` como las demás.

- **Izquierda:** árbol servidor → base → objeto → columna, construido con los métodos existentes (`listServerDatabases`, `listDatabaseCatalog`, `getObjectDetail`). Cada nodo indica si tiene descripción. Filtros: texto, "sin descripción", "con dependencias".
- **Derecha, para el nodo elegido:**
  - Descripción (área de texto) guardada con `upsertAnnotation`. Reutiliza `ExplorerNotesCard.vue` si sus props encajan; si no, extrae de él el editor común en lugar de copiarlo.
  - Borradores de IA existentes para ese nodo, con "aceptar" y "descartar".
  - "Depende de": lista de dependencias declaradas con nota, alta y baja. El selector de destino usa `searchCatalog`; hay una opción de texto libre para `external`. La baja pasa por `ConfirmDialog.vue`.
  - Solo lectura: claves foráneas detectadas del objeto, para no volver a declararlas.
- Recarga con `catalogVersion` y `onActivated` como las otras vistas, **sin** tocar un borrador sin guardar (misma regla que B4).
- En `ExplorerView.vue`, un enlace "Abrir en bitácora" para el objeto seleccionado.
- Para "reconocer" de un vistazo: `ServerCard.vue` muestra la primera línea de la descripción del servidor, y los selectores de base de datos la usan como `title`.
- Todos los textos por i18n (es/en). Ningún archivo nuevo supera 800 líneas.

### D5. Preguntar a la IA
**Backend**
- `internal/ai`: extrae de `InferDescriptions` la parte común (validar URL, detectar protocolo, construir el endpoint, enviar con reintento, extraer el texto) a una función `Ask(ctx, cfg, apiKey, systemPrompt, userContent) (string, error)`. `InferDescriptions` pasa a ser `Ask` + `ParseAnnotationDraftsJSON`. Sin cliente HTTP nuevo: usa el compartido del punto 2.3.
- `Service.AskAIAboutCatalog(req AskAIRequest) (AskAIResult, error)`, con `requireUnlocked`:
  - `AskAIRequest`: `question`, `server_id`, `database_id`, `selection` (un `exporter.ExportRequest` opcional), `redact_hosts`.
  - Si `selection` viene vacío, llama a `SuggestSmartContext` con la pregunta (ya recupera por FTS5 objetos, rutinas y consultas guardadas) y arma la selección con sus aciertos.
  - Construye el contexto por el **mismo camino** que `PreviewAIContext`, para heredar anonimización, saneado de secretos y tope de tamaño.
  - Instrucciones de sistema: responder solo con el contexto dado; decir cuándo no alcanza; si propone SQL, una única sentencia `SELECT` de solo lectura para el motor del servidor, en un bloque de código; idioma según `resolveResponseLanguage`.
  - `AskAIResult`: `answer`, `used` (entidades incluidas), `privacy_summary`, `target_host`, `truncated`.
  - Nunca incluye filas de datos, resultados de consultas, contraseñas ni la clave de IA. Ni la pregunta ni la respuesta se guardan en SQLite ni en el log.
  - Límite de longitud para la pregunta y tiempo máximo según la configuración de IA.

**Frontend**
- Panel "Preguntar a la IA" en la vista Bitácora, con el nodo elegido como alcance por defecto.
- Antes de enviar muestra el host de destino y si la anonimización está activa, con el mismo aviso que ya usa el constructor de contexto.
- La respuesta se pinta como texto, **sin `v-html`**. Los bloques de código se detectan y llevan un botón "Abrir como consulta" que llama a `openNewQueryDraft` con el servidor y la base del alcance. La consulta nunca se ejecuta sola: entra como borrador y pasa por el filtro y la compuerta como cualquier otra.
- Una pregunta, una respuesta. Sin historial de conversación en esta versión (`shortcut: sin memoria entre preguntas; añadir historial en memoria si se pide`).
- Guarda de respuestas obsoletas siguiendo la regla de B3.

### D6. Tests mínimos
- Storage: alta, unicidad del par, listado por prefijo, borrado, cifrado de `notes`, limpieza al borrar servidor.
- Exportador: notas de servidor y base, dependencias en Markdown y JSON, anonimización aplicada al destino.
- Recuperador: una pregunta que solo coincide con la nota de una dependencia recupera origen y destino.
- Paquete: ida y vuelta con dependencias; importar un paquete sin el campo.
- `ai.Ask` contra `httptest` (como los tests actuales de `internal/ai`), incluido el caso de redirección.
- `AskAIAboutCatalog`: la carga enviada no contiene el host real con anonimización activa y respeta el tope de tamaño.
- Vitest: guardar descripción de servidor y de base, añadir y borrar una dependencia, borrador que sobrevive a una recarga por `catalogVersion`, "Abrir como consulta" crea el borrador y no ejecuta.
- `check-wails-bindings.mjs --from-go` debe reconocer los métodos nuevos; añade sus tipos en `frontend/src/types/api.ts` y en `mockApi.ts`.

### D7. Documentación de la función
Sección nueva en `README.md`: qué es la bitácora, que las descripciones y dependencias se guardan cifradas en el SQLite local, que viajan en el paquete de equipo, y que solo salen hacia el proveedor de IA por acción explícita del usuario y con la anonimización que él elija. Sujeta a la regla 5.

---

## Decisiones ya tomadas

- Consultas ad-hoc bloqueadas en servidores ámbar y en servidores sin auditar.
- La lista negra de funciones del filtro es de mejor esfuerzo; la defensa real es la cuenta de privilegios mínimos más la transacción.
- La anonimización es elección del usuario; no se fuerza en el backend.
- La bitácora no guarda historial de cambios: solo `revision` y `updated_at`, como hoy.
- Las dependencias las declara el usuario; la IA no las escribe.
- Pregunta a la IA sin memoria de conversación.
- Sin dependencias nuevas de Go ni de npm.
- No cambies `VERSION`. Si terminas la Parte D, propón `1.7.0` en el informe.

## Fuera de alcance

- Firma del `.exe` (requiere un certificado del autor; el paso queda en `if: false`).
- Dibujar las dependencias declaradas en el mapa.
- Motores distintos de SQL Server y PostgreSQL.
- Pruebas contra bases reales.

## Qué entregar al terminar

1. La tabla de estado de la regla 6, con todos los puntos de A, B, C y D.
2. Por cada punto hecho: archivos y símbolos tocados y el test que lo cubre.
3. Los `[R]` y `[S]` que resultaron falsos o imprecisos, con la evidencia.
4. Por cada afirmación de seguridad en la documentación: el `archivo:símbolo` y el test que la respaldan.
5. La salida de `git ls-remote` de cada SHA fijado.
6. Suposiciones tomadas.
7. La salida final exacta de todas las verificaciones de la regla 8.
