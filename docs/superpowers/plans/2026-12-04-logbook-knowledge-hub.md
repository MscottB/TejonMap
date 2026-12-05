# Bitácora — Centro de Conocimiento Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Reestructurar el módulo **Bitácora** como un Centro de Conocimiento offline que permite leer de corrido todo lo documentado de cada base de datos (`Resumen por BD`), buscar rápidamente en descripciones, dependencias, marcadores y catálogo (`Búsqueda / Índice` con FTS5/BM25 en memoria y resaltado seguro), y conservar el `Árbol del catálogo` para registrar nuevos datos.

**Architecture:** Se introduce un motor puro `internal/logbook` que construye bajo demanda un índice SQLite `:memory:` FTS5 sobre el catálogo descifrado del workspace activo, soporta facetas multi-criterio, `AND` con fallback automático `OR`, resúmenes consolidados por BD y generación de segmentos resaltados sin HTML. `internal/app` expone exactamente 2 nuevos métodos RPC Wails (`SearchLogbook`, `GetLogbookOverview`) con caché por workspace borrada inmediatamente al bloquear bóveda o cambiar workspace; en frontend, `LogbookView.vue` orquesta una barra única de búsqueda/filtros, el conmutador de 3 modos (`Resumen por BD`, `Búsqueda / Índice`, `Árbol del catálogo`) y un inspector derecho fijo con pestañas `[Ficha y Edición]` y `[Preguntar a la IA]` montadas con `v-show`.

**Tech Stack:** Go 1.24 + `modernc.org/sqlite` (FTS5 `:memory:`), Wails v2, Vue 3 (`<script setup lang="ts">`), Pinia, Tailwind CSS, Lucide Icons, Vitest + `@vue/test-utils`.

**Spec:** [`docs/superpowers/specs/2026-12-04-logbook-knowledge-hub-design.md`](../specs/2026-12-04-logbook-knowledge-hub-design.md)

## Global Constraints

- Cero dependencias nuevas en `go.mod` ni en `frontend/package.json`.
- Operación 100% offline y cero telemetría; el índice FTS5 vive únicamente en SQLite `:memory:` y se cierra/limpia de RAM inmediatamente en `LockVault`, `SwitchWorkspace`, `DeleteWorkspace` y `Shutdown`.
- Cero `v-html` para fragmentos resaltados en UI (`[]HighlightSegment` renderizado con interpolación de texto plano Vue y `<mark>`).
- Exactamente **2** nuevos métodos exportados en `*Service` (`SearchLogbook`, `GetLogbookOverview`), verificando paridad Wails con `node frontend/scripts/check-wails-bindings.mjs --from-go` (`77` → `79` bindings).
- Paridad del 100% de claves y placeholders entre `frontend/src/i18n/locales/{es,logbook_es}.ts` y `{en,logbook_en}.ts` (`i18n.spec.ts`).
- Respetar políticas de Bloque 0 (`EnterprisePolicy`): bajo `disable_adhoc_queries: true`, inspeccionar `saved_query` existente vía `pendingSavedQueryId` en `Consultas RO` permanece habilitado en solo lectura, mientras `"Abrir como consulta RO"` (`openNewQueryDraft`) en `LogbookAskAIPanel` y toda ejecución/exportación directa siguen bloqueados; preservar `disable_remote_ai` y `enforce_host_redaction`.
- Regla Opción 1 de `doc_status`: `isDocumented` = conocimiento registrado en TejonMap (`hasHumanNote || hasAIDraft || hasDeclaredDep || hasMarker || kind == "saved_query"`), excluyendo descripciones nativas del motor del estado `documented` pero manteniéndolas indexadas en `native_desc_col` y visibles en fichas; `undocumented` = `!isDocumented` (sin incluir `saved_query`).
- Bump SemVer **MINOR** obligatorio (`2.2.0` → `2.3.0`) sincronizado en los 6 archivos validados por `TestDefaultBaseVersionMatchesRootVERSIONFile` (`VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` líneas 3 y 9, `site/version.json`).

## Review Focus

1. Sintaxis hostil FTS5 (`"a" AND OR * : ( ) ^ -`, comillas sin cerrar) y payloads `<img src=x onerror=alert(1)>` en notas/snippets nunca provocan errores de SQLite ni inyección HTML en `LogbookSearchResults.vue` / `LogbookInspectorPanel.vue`. *(Pinned in Task 1 & Task 5)*
2. Carrera entre construcción perezosa del índice (`buildLogbookDataset`) y `LockVault()` / `SwitchWorkspace()` concurrente: el `epoch` monotónico bajo `logbookMu` impide almacenar datos descifrados en `logbookCache` si el workspace se bloqueó o cambió durante la carga. *(Pinned in Task 3)*
3. Paridad numérica exacta entre `Overview` (`UndocumentedObjectCount + UndocumentedRoutineCount`) y `"Ver N sin documentar"` (`SearchLogbook` con `database_id`, `kinds: ["object","routine"]`, `doc_status: "undocumented"`), aun cuando existan tablas sin nota propia pero con columnas anotadas (`SelfDocumented: false`). *(Pinned in Task 2)*
4. Bases con comentarios nativos masivos (`MS_Description` / `COMMENT ON`) no inflan `documented` ni `Overview.DocumentedObjectCount`, pero sí aparecen al buscar texto con `MatchedFields: ["native_desc"]` y extracto resaltado. *(Pinned in Task 1 & Task 2)*
5. Preservación de borrador sin guardar (`preserveUnsaved`) ante `catalogVersion` y cambio de pestaña `[Ficha y Edición]` ↔ `[Preguntar a la IA]` (`v-show`), y comportamiento exacto bajo `disable_adhoc_queries: true`: `"Abrir en Consultas RO"` de un `saved_query` abre la consulta existente en solo lectura (`pendingSavedQueryId`), mientras `"Abrir como consulta RO"` de `LogbookAskAIPanel` sigue bloqueado. *(Pinned in Task 4, Task 5 & Task 6)*

## File Structure

- `internal/logbook/` *(nuevo paquete puro sin dependencias Wails)*
  - `types.go`: Contratos JSON (`Dataset`, `SearchRequest`, `SearchResult`, `SearchHit`, `SearchFacets`, `HighlightSegment`, `Overview`, `DatabaseSummary`, `DatabaseDetail`, `DocumentedObjectItem`, `DocumentedColumnItem`, `DocumentedRoutineItem`, `DependencySummary`).
  - `snippet.go`: Tokenización FTS5 segura (`BuildFTSPlan`), normalización sin acentos para ubicación de coincidencias, ventana ~180 runas y generación de `[]HighlightSegment`.
  - `index.go`: Construcción de `:memory:` FTS5 `logbook_docs` (`unicode61 remove_diacritics 2`), resolución de notas/borradores/marcadores/dependencias salientes+entrantes y `isDocumented` (Opción 1).
  - `search.go`: Ejecución de `(*Index).Search` (BM25 + `AND`/fallback `OR`, `match_in`, facetas combinadas, orden, paginación y `SearchFacets`).
  - `overview.go`: Cálculo de `(*Index).Overview(serverID, databaseID)` con `Databases` completas del workspace y ficha consolidada `ActiveDatabase`.
  - `logbook_test.go`, `overview_test.go`: Suite unitaria completa de búsqueda y resumen.
- `internal/app/`
  - `logbook.go`, `logbook_test.go`: `buildLogbookDataset`, `ensureLogbookIndex` con `logbookEpoch`, `clearLogbookCache`, `invalidateLogbookCache`, `SearchLogbook`, `GetLogbookOverview`.
  - `service.go`, `scan_runner.go`, `explorer.go`, `dependencies.go`, `bookmarks_rag.go`, `saved_queries.go`, `context_bundle.go`, `workspaces.go`: Limpieza e invalidación del caché.
- `frontend/src/`
  - `types/models.ts`, `types/api.ts`, `types/mockApi.ts`: Contratos TS, bindings Wails (`79`) y mocks realistas con búsqueda y overview funcionales en navegador.
  - `stores/app.ts`, `views/QueriesView.vue`, `views/QueriesView.spec.ts`: Deep-link de solo lectura `openSavedQueryById` / `pendingSavedQueryId`.
  - `i18n/locales/logbook_es.ts`, `i18n/locales/logbook_en.ts`: Textos 100% pareados `es`/`en`.
  - `utils/logbook.ts`: Helpers `buildNodeFromSearchHit` y constructores de selección para nodos de resumen/resultados.
  - `components/LogbookSearchBar.vue`, `LogbookDatabaseOverview.vue`, `LogbookSearchResults.vue`, `LogbookInspectorPanel.vue`, `LogbookKnowledgeHub.spec.ts`: Componentes modulares del Centro de Conocimiento.
  - `components/LogbookTreePanel.vue`: Consumir filtros unificados opcionales desde la barra superior sin duplicar controles.
  - `views/LogbookView.vue`, `views/LogbookView.spec.ts`: Orquestación de 3 modos, barra única, inspector `v-show`, atajos `/` / `Ctrl+K` y migración + ampliación de specs.
- Versionado `2.3.0`: `VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` (líneas 3 y 9), `site/version.json`.

*(Nota operativa Windows PowerShell para commits y pruebas: usar `;` en lugar de `&&`, pasar `-c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap"` en comandos `git`, y ejecutar `git add`/`git commit`, `npm.cmd --prefix frontend test`, `npm.cmd --prefix frontend run build` y `go test -count=1 . ./internal/...` con `BypassSandbox: true` cuando el sandbox bloquee locks de git, `.vite-temp` o sockets loopback de `internal/ai`.)*

---

### Task 1: `internal/logbook` — Dataset, `:memory:` FTS5 Index, Multi-Facet Search & Safe Highlight Snippets

**Files:**
- Create: `internal/logbook/types.go`
- Create: `internal/logbook/snippet.go`
- Create: `internal/logbook/index.go`
- Create: `internal/logbook/search.go`
- Create: `internal/logbook/logbook_test.go`

**Interfaces:**
- Consumes: `internal/storage` (`ServerRecord`, `DatabaseRecord`, `DBObjectRecord`, `ColumnRecord`, `RoutineRecord`, `AnnotationRecord`, `CatalogDependencyRecord`, `CatalogBookmarkRecord`, `SavedQueryRecord`, `ParseAnnotationKey`, `AnnotationKey*`, `QualifiedObjectName`), `"modernc.org/sqlite"`.
- Produces:
  - `type Dataset struct { Servers, Databases, Objects, Columns, Routines, Annotations, Dependencies, Bookmarks, SavedQueries }`
  - `type SearchRequest struct`, `type HighlightSegment struct { Text string; Match bool }`, `type SearchHit struct`, `type SearchFacets struct`, `type SearchResult struct` (con todos los tags `json:"snake_case"` de §5.2 del spec)
  - `type Index struct`
  - `func NewIndex(ctx context.Context, ds Dataset) (*Index, error)`
  - `func (idx *Index) Close() error`
  - `func (idx *Index) Search(ctx context.Context, req SearchRequest) (SearchResult, error)`
  - Helpers de paquete reutilizados por Task 2 (`docRecord`, `depLinkInfo`, `extractMarker`, `isDocumentedDoc`).

- [ ] **Step 1: Write the failing tests in `internal/logbook/logbook_test.go`**

Crear `internal/logbook/logbook_test.go` con un dataset fixture completo (2 servidores, 2 BDs, tablas con columnas y `MS_Description` nativo, SP con SQL, nota humana, borrador IA, dependencia declarada interna + externa, bookmark `marker:critical` y `saved_query`) probando:
1. `TestNewIndexAndFTS5SearchRankingAndDiacritics`: busca `"facturación"` con o sin tilde → rankea el nodo con nota humana por encima de un SP que solo menciona el término en SQL; excluye particiones (`parent_object_id != ""`).
2. `TestSearchANDFallbackToORAndQuotedPhrase`: 2+ palabras sin coincidencia conjunta activan fallback `OR` con `RelaxedMatch == true`; `"frase exacta"` entre comillas no hace fallback `OR` y exige frase exacta.
3. `TestSearchShortTokensAndHostileFTS5Syntax` *(Review Focus #1)*: `"id"`, `"fk"`, `"rut"` no se descartan; cadenas hostiles (`"\"AND OR * : ( ) ^ - '` y `<img src=x onerror=alert(1)>`) retornan resultado limpio sin error SQLite.
4. `TestSearchFacetsAndOption1DocStatusComplement` *(Review Focus #4)*: un objeto/columna solo con `Description` nativa devuelve `doc_status == "undocumented"` y NO sale con `DocStatus: "documented"`, mientras `DocStatus: "documented"` y `"undocumented"` suman exactamente el total de entidades de catálogo (excluyendo `saved_query` de `undocumented`), y `HasHumanNote` / `HasAIDraft` / `HasMarker` / `HasDeclaredDep` funcionan según la regla Opción 1.
5. `TestSearchMatchInAndSafeHighlightSegments`: `MatchIn: ["human_note"]` restringe al campo solicitado; `SnippetSegments` recorta ventana ~180 runas y separa texto normal y `Match: true` sin escapar ni modificar HTML peligroso en un HTML raw.
6. `TestSearchWithoutQueryByFacetsAndPagination`: con `Query: ""` combina `ServerID`, `DatabaseID`, `Kinds`, `Marker: "critical"`, `HasDependencies: true`, `SchemaName`, `DataType: "decimal"`, `SortBy: "name_asc"`, y pagina con `Limit` / `Offset` (`HasMore == true`).

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/logbook`  
Expected: FAIL (`package tejonmap/internal/logbook` / símbolos aún inexistentes).

- [ ] **Step 3: Implement `types.go`, `snippet.go`, `index.go`, and `search.go`**

1. `internal/logbook/types.go`: definir `Dataset`, `SearchRequest`, `HighlightSegment`, `SearchHit`, `SearchFacets`, `SearchResult` con tags JSON exactos al spec §5.2 (`kinds`, `doc_status`, `marker`, `has_dependencies`, `schema_name`, `data_type`, `match_in`, `sort_by`, `limit`, `offset`, etc.).
2. `internal/logbook/snippet.go`:
   - `buildFTSPlan(raw string)` extrayendo frases `"..."` y tokens alfanuméricos/`_`, conservando tokens cortos si quedarían vacíos tras filtrar stopwords, construyendo consulta `AND`, consulta `OR` y `[]HighlightToken` para matching insensible a acentos (`unicode.Mn` stripping vía iteración rune + folding básico sin dependencias externas).
   - `buildHighlightSnippet(fields orderedSnippetFields, queryTerms ...)` eligiendo el campo prioritario (`human_note`, `ai_draft`, `dependency`, `native_desc`, `marker`, `column_meta`, `definition`, `name`), extrayendo ventana <= 180 runas y produciendo `[]HighlightSegment` + `MatchedFields []string`.
3. `internal/logbook/index.go`:
   - `NewIndex(ctx, ds)`: indexar `server`, `database`, `object` (`ParentObjectID == ""`), `column`, `routine`, `saved_query`; resolver `humanNote`, `aiDrafts`, `marker` (`marker:` en `catalog_bookmarks`), dependencias salientes y entrantes (vía `ParseAnnotationKey`), `isDocumented` según Opción 1; crear tabla virtual `logbook_docs` FTS5 con `tokenize = 'unicode61 remove_diacritics 2'` y truncar `definition_col` a 8,000 runas; en `marker_tags_col` incluir tags de bookmark + nombres bilingües de marcador (`critical/crítico`, `important/importante`, `review/revisar`, `deprecated/obsoleto`) y `group_name`/`notes`; proteger `memDB` frente a `Close()` concurrente con un `sync.RWMutex` en `Index` (`RLock` durante `Search`, `Lock` al marcar cerrado y llamar `memDB.Close()`); cerrar `memDB` si ocurre error durante población.
4. `internal/logbook/search.go`:
   - Implementar `(*Index).Search(ctx, req)`: sanitizar `Limit` (`default 50`, `max 200`) y `Offset` (`>= 0`); construir consulta FTS5 restringida a columnas si `MatchIn` no está vacío (`{col1 col2} : (...)`), con pesos `(0.0, 8.0, 10.0, 4.0, 6.0, 5.0, 3.0, 1.5)` + `bm25(...)` en `ASC` y reintento `OR` cuando `AND` dé 0 sin frases entrecomilladas; aplicar filtros de facetas en Go (`ServerID`, `DatabaseID`, `Kinds`, `DocStatus`, `Marker`, `HasDependencies`, `SchemaName`, `DataType`), computar `SearchFacets` coherente sobre el conjunto filtrado base Server/BD/Query antes de paginar, ordenar según `SortBy` (`relevance`, `updated_desc`, `name_asc`) y retornar slices no nulos (`[]SearchHit{}`).

- [ ] **Step 4: Run `internal/logbook` tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 -v ./internal/logbook`  
Expected: PASS en todos los tests de `logbook_test.go`.

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add internal/logbook/types.go internal/logbook/snippet.go internal/logbook/index.go internal/logbook/search.go internal/logbook/logbook_test.go
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(logbook): add in-memory FTS5 search engine, facets, and safe snippets"
```

---

### Task 2: `internal/logbook` — Consolidated Database Overview (`(*Index).Overview`)

**Files:**
- Create: `internal/logbook/overview.go`
- Create: `internal/logbook/overview_test.go`
- Modify: `internal/logbook/types.go` (añadir structs `Overview`, `DatabaseSummary`, `DatabaseDetail`, `DocumentedObjectItem`, `DocumentedColumnItem`, `DocumentedRoutineItem`, `DependencySummary` si se agrupan ahí)

**Interfaces:**
- Consumes: Task 1 `Index` (`docRecord`, `depLinkInfo`, `isDocumented`), `storage.ParseAnnotationKey`.
- Produces:
  - `func (idx *Index) Overview(serverID, databaseID string) Overview`
  - Estructuras con tags JSON de §5.2: `Overview`, `DatabaseSummary`, `DatabaseDetail`, `DocumentedObjectItem` (`SelfDocumented bool`, `AnnotatedColumns []DocumentedColumnItem`, `OutgoingDeps`, `IncomingDeps`), `DocumentedColumnItem`, `DocumentedRoutineItem`, `DependencySummary`.

- [ ] **Step 1: Write the failing tests in `internal/logbook/overview_test.go`**

1. `TestOverviewReturnsAllWorkspaceDatabasesAndSmartDefault`: con 2 servidores y 3 BDs (solo la segunda BD tiene notas), `Overview("", "")` retorna las 3 BDs en `Databases` y elige automáticamente esa BD anotada como `ActiveDatabase`; `Overview("srv-1", "")` sigue devolviendo todas las BDs del workspace en `Databases` pero restringe la selección automática de `ActiveDatabase` a `srv-1`.
2. `TestOverviewConsolidatedDatabaseSheetAndInlineAnnotatedColumns`: verifica que `ActiveDatabase` incluya nota de BD, marcadores, borradores IA, dependencias salientes y entrantes separadas (internas con etiqueta legible y externas), `DocumentedRoutines`, `SavedQueries` asociadas por `DatabaseID`/`DatabaseName`, y tablas donde solo 1 columna tiene nota aparezcan con `SelfDocumented == false` y `AnnotatedColumns` poblada.
3. `TestOverviewUndocumentedCountMatchesSearchExactly` *(Review Focus #3)*: verifica que `ActiveDatabase.UndocumentedObjectCount + ActiveDatabase.UndocumentedRoutineCount` sea exactamente igual a `len(Search(dbID, kinds=[object,routine], doc_status="undocumented").Items)` — incluyendo el caso donde una tabla tiene 1 columna anotada pero ninguna nota/marcador/dep propio en la tabla.
4. `TestOverviewNativeDescriptionsDoNotInflateDocumentedCoverage` *(Review Focus #4)*: una BD recién escaneada con `MS_Description` en 10 tablas/columnas y 0 anotaciones humanas reporta `DocumentedObjects == 0` y `DocumentedColumns == 0` en `DatabaseSummary`, y `ActiveDatabase.DocumentedObjects` vacío con estado guiado listo.

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/logbook -run "TestOverview"`  
Expected: FAIL porque `(*Index).Overview` aún no existe.

- [ ] **Step 3: Implement `(*Index).Overview` in `internal/logbook/overview.go` & types in `types.go`**

Implementar `Overview`, `DatabaseSummary` (contando exactamente `isDocumented` por BD para `DocumentedObjects`, `DocumentedColumns`, `DocumentedRoutines`, `SavedQueryCount`, `OutgoingDepCount`, `IncomingDepCount`), selección determinística de `ActiveDatabase` cuando `databaseID == ""`, y construcción ordenada de `DocumentedObjects` (objetos con `isDocumented(obj) || len(AnnotatedColumns) > 0`, manteniendo `SelfDocumented = isDocumented(obj)` y asegurando `DocumentedObjectCount` + `UndocumentedObjectCount == TotalObjects`), `DocumentedRoutines`, `DatabaseDependencies`, `IncomingDependencies` y `SavedQueries` (asociadas por `sq.DatabaseID == db.ID`, o fallback `sq.ServerID == db.ServerID && strings.EqualFold(sq.DatabaseName, db.Name)` si `DatabaseID == ""`). Asegurar slices vacíos no nulos (`[]...{}`).

- [ ] **Step 4: Run all `internal/logbook` tests to verify they pass**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 -v ./internal/logbook`  
Expected: PASS en `logbook_test.go` y `overview_test.go`.

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add internal/logbook/types.go internal/logbook/overview.go internal/logbook/overview_test.go
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(logbook): add consolidated database overview and coverage summaries"
```

---

### Task 3: `internal/app` — Cached Index Lifecycle, Vault-Lock Wipe & Wails RPCs (`SearchLogbook`, `GetLogbookOverview`)

**Files:**
- Create: `internal/app/logbook.go`
- Create: `internal/app/logbook_test.go`
- Modify: `internal/app/service.go` (`Service` struct campos `logbookMu`/`logbookEpoch`/`logbookCache`, `Shutdown`, `LockVault`, `SaveServer`, `DeleteServer`)
- Modify: `internal/app/scan_runner.go` (`finishRun` cuando `status == "completed" || status == "partial"`)
- Modify: `internal/app/explorer.go` (`UpsertAnnotation`, `DeleteAnnotation`, `saveAnnotationDrafts`)
- Modify: `internal/app/dependencies.go` (`UpsertCatalogDependency`, `DeleteCatalogDependency`)
- Modify: `internal/app/bookmarks_rag.go` (`UpsertCatalogBookmark`, `DeleteCatalogBookmark`)
- Modify: `internal/app/saved_queries.go` (`SaveSavedQuery`, `DeleteSavedQuery`, `ImportSavedQueriesJSON`)
- Modify: `internal/app/context_bundle.go` (`importTeamBundleFromPath`)
- Modify: `internal/app/workspaces.go` (`SwitchWorkspace`, `DeleteWorkspace`, `createWorkspaceFromBundle`)

**Interfaces:**
- Consumes: `internal/logbook` (`Dataset`, `Index`, `NewIndex`, `SearchRequest`, `SearchResult`, `Overview`), `s.requireUnlocked()`, `s.activeStore()`, `s.activeWorkspaceID()`.
- Produces (exactamente 2 nuevos RPC Wails exportados en `*Service`):
  - `func (s *Service) SearchLogbook(req logbook.SearchRequest) (logbook.SearchResult, error)`
  - `func (s *Service) GetLogbookOverview(serverID, databaseID string) (logbook.Overview, error)`
- Produces (helpers internos unexported en `internal/app/logbook.go`):
  - `func (s *Service) clearLogbookCache()`
  - `func (s *Service) invalidateLogbookCache()`
  - `func (s *Service) ensureLogbookIndex(ctx context.Context) (*logbook.Index, error)`
  - `func (s *Service) buildLogbookDataset(ctx context.Context) (logbook.Dataset, error)`

- [ ] **Step 1: Write the failing tests in `internal/app/logbook_test.go`**

1. `TestLogbookRPCsRequireUnlockedVaultAndClearOnLock`: con bóveda bloqueada (`LockVault`), `SearchLogbook` y `GetLogbookOverview` retornan error de bóveda bloqueada; desbloqueada devuelven resultados; tras `LockVault()`, `s.logbookCache == nil` y el `Index` anterior quedó cerrado (`Close()`).
2. `TestLogbookCacheInvalidatesAcrossAllMutationsAndWorkspaceSwitch`: pobla caché llamando `SearchLogbook`, muta vía `UpsertAnnotation`, `DeleteAnnotation`, `UpsertCatalogDependency`, `UpsertCatalogBookmark`, `SaveSavedQuery`, `SaveServer`, `DeleteServer` y verifica que la siguiente búsqueda refleja inmediatamente cada cambio sin reiniciar el servicio; verifica también cambio/borrado de workspace (`SwitchWorkspace` / `DeleteWorkspace`) aislando índices por `workspace_id`.
3. `TestLogbookInFlightBuildRaceDoesNotRepopulateAfterLock` *(Review Focus #2)*: simula un hook o secuencia concurrente donde `LockVault()` / `SwitchWorkspace()` avanza `logbookEpoch` mientras `buildLogbookDataset` está en vuelo, y verifica que `ensureLogbookIndex` descarta el índice construido, lo cierra inmediatamente y nunca deja datos descifrados en `s.logbookCache`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `$env:CGO_ENABLED="0"; go test -buildvcs=false ./internal/app -run "TestLogbook"`  
Expected: FAIL porque `SearchLogbook` / `GetLogbookOverview` aún no existen.

- [ ] **Step 3: Implement `internal/app/logbook.go` and cache invalidation hooks**

1. Crear `internal/app/logbook.go`:
   - `buildLogbookDataset` leyendo únicamente `servers`, `databases`, `db_objects`, `columns`, `routines`, `annotations`, `catalog_dependencies`, `catalog_bookmarks`, `saved_queries` de `s.activeStore()` (sin permisos ni snapshots).
   - `ensureLogbookIndex(ctx)` capturando `(wsID, startEpoch := s.logbookEpoch)` bajo `logbookMu`, construyendo fuera del lock para no bloquear llamadas concurrentes y validando al re-adquirir `logbookMu` que `s.vault.IsUnlocked()`, `s.activeWorkspaceID() == wsID` y `s.logbookEpoch == startEpoch`; en caso contrario cerrar el nuevo índice y no guardarlo en caché.
   - Exportar únicamente `SearchLogbook` y `GetLogbookOverview` comprobando `s.requireUnlocked()` primero; gracias al `sync.RWMutex` de `*logbook.Index`, las lecturas concurrentes de `Search` / `Overview` no se rompen si otro goroutine llama `clearLogbookCache()` o `invalidateLogbookCache()`.
2. Conectar `clearLogbookCache()` en `LockVault`, `SwitchWorkspace`, `DeleteWorkspace`, `Shutdown` y `invalidateLogbookCache()` en todos los mutadores listados arriba (`service.go`, `scan_runner.go`, `explorer.go` incl. `saveAnnotationDrafts` compartido por `InferDescriptionsWithAI` e `ImportAnnotationDraftsJSON`, `dependencies.go`, `bookmarks_rag.go`, `saved_queries.go`, `context_bundle.go`, `workspaces.go`).

- [ ] **Step 4: Run Go verification to verify tests and vet pass**

Run:
- `$env:CGO_ENABLED="0"; go vet -buildvcs=false . ./internal/...`
- `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 ./internal/logbook ./internal/app`
Expected: PASS en todos los tests sin advertencias ni errores de `go vet`.

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add internal/app/logbook.go internal/app/logbook_test.go internal/app/service.go internal/app/scan_runner.go internal/app/explorer.go internal/app/dependencies.go internal/app/bookmarks_rag.go internal/app/saved_queries.go internal/app/context_bundle.go internal/app/workspaces.go
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(app): expose SearchLogbook and GetLogbookOverview with epoch-guarded memory cache"
```

---

### Task 4: Frontend Contracts, Wails Bindings (79), `pendingSavedQueryId` Deep-Link & i18n (`es`/`en`)

**Files:**
- Modify: `frontend/src/types/models.ts`
- Modify: `frontend/src/types/api.ts`
- Modify: `frontend/src/types/mockApi.ts`
- Modify: `frontend/src/stores/app.ts`
- Modify: `frontend/src/views/QueriesView.vue`
- Modify: `frontend/src/views/QueriesView.spec.ts`
- Modify: `frontend/src/i18n/locales/logbook_es.ts`
- Modify: `frontend/src/i18n/locales/logbook_en.ts`

**Interfaces:**
- Consumes: `*Service.SearchLogbook` y `*Service.GetLogbookOverview` de Task 3.
- Produces:
  - Tipos TS en `models.ts`: `LogbookEntityKind`, `LogbookDocStatus`, `LogbookSortBy`, `LogbookSearchRequest`, `LogbookHighlightSegment`, `LogbookSearchHit`, `LogbookSearchFacets`, `LogbookSearchResult`, `LogbookDependencySummary`, `LogbookDatabaseSummary`, `LogbookDocumentedColumnItem`, `LogbookDocumentedObjectItem`, `LogbookDocumentedRoutineItem`, `LogbookDatabaseDetail`, `LogbookOverview`.
  - Métodos en `TejonApi`, `WailsServiceProxy`, `wailsApi`, `createFallbackMockApi`: `searchLogbook(req: LogbookSearchRequest): Promise<LogbookSearchResult>` y `getLogbookOverview(serverID: string, databaseID: string): Promise<LogbookOverview>`.
  - Deep-link `appStore.pendingSavedQueryId`, `openSavedQueryById(savedQueryId: string)`, `consumePendingSavedQueryId(): string | null` (cambiando `activeTab = 'queries'` igual que `openQueriesForServer`).
  - Todas las claves nuevas en `logbook_es.ts` y `logbook_en.ts` para barra global, 3 modos, facetas, `relaxed_match`, resumen por BD, dependencias entrantes `"Usado por"`, ficha `saved_query` y atajos.

- [ ] **Step 1: Write the failing frontend tests in `QueriesView.spec.ts`**

Agregar prueba en `frontend/src/views/QueriesView.spec.ts` verificando que cuando `appStore.openSavedQueryById('sq-1')` se dispara con `disable_adhoc_queries: true`, `QueriesView` cambia/abre esa consulta existente (`sq-1`) en `QueryRunnerModal` (modo lectura sin `autoRun`, sin llamar `executeReadOnlyQuery` y sin duplicarla vía `openCreateModal` / `QueryFormModal`).

- [ ] **Step 2: Run targeted test to verify it fails**

Run: `npm.cmd --prefix frontend test -- src/views/QueriesView.spec.ts` (`BypassSandbox: true`)  
Expected: FAIL porque `openSavedQueryById` aún no existe.

- [ ] **Step 3: Implement TS contracts, Wails bindings, `pendingSavedQueryId`, `mockApi`, and `es`/`en` locales**

1. Añadir las interfaces de Task 1/2 en `frontend/src/types/models.ts` y cablear `SearchLogbook` (1 param) y `GetLogbookOverview` (2 params) en `WailsServiceProxy`, `wailsApi`, `TejonApi` (`frontend/src/types/api.ts`), además de implementar `searchLogbook` y `getLogbookOverview` en `frontend/src/types/mockApi.ts` sobre sus colecciones en memoria (incluyendo búsqueda por notas/nombres, filtros y overview).
2. Implementar `pendingSavedQueryId`, `openSavedQueryById` y `consumePendingSavedQueryId` en `frontend/src/stores/app.ts`; consumirlo en `QueriesView.vue` (`applyPendingSavedQueryIfPresent` en `fetchInitial`, `onActivated` y `watch(() => appStore.pendingSavedQueryId, ...)` llamando `openRunnerModal(found, false)`).
3. Agregar las claves i18n en `frontend/src/i18n/locales/logbook_es.ts` y `logbook_en.ts` manteniendo 100% de claves y placeholders `{...}` idénticos.

- [ ] **Step 4: Verify bindings, lint, and tests pass**

Run:
- `node frontend/scripts/check-wails-bindings.mjs --from-go` → `OK: Verified 79 Wails Service bindings (Go source).`
- `npm.cmd --prefix frontend run lint` → exit `0`
- `npm.cmd --prefix frontend test` (`BypassSandbox: true`) → PASS incluyendo `i18n.spec.ts` y `QueriesView.spec.ts`.

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add frontend/src/types/models.ts frontend/src/types/api.ts frontend/src/types/mockApi.ts frontend/src/stores/app.ts frontend/src/views/QueriesView.vue frontend/src/views/QueriesView.spec.ts frontend/src/i18n/locales/logbook_es.ts frontend/src/i18n/locales/logbook_en.ts
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(ui): add logbook search/overview bindings, saved query deep-link, and i18n keys"
```

---

### Task 5: Frontend Modular Knowledge Hub Components & Unified Tree Filter Bar

**Files:**
- Create: `frontend/src/components/LogbookSearchBar.vue`
- Create: `frontend/src/components/LogbookDatabaseOverview.vue`
- Create: `frontend/src/components/LogbookSearchResults.vue`
- Create: `frontend/src/components/LogbookInspectorPanel.vue`
- Create: `frontend/src/components/LogbookKnowledgeHub.spec.ts`
- Modify: `frontend/src/components/LogbookTreePanel.vue`
- Modify: `frontend/src/utils/logbook.ts`

**Interfaces:**
- Consumes: Task 4 TS types/API/i18n (`LogbookSearchRequest`, `LogbookSearchResult`, `LogbookOverview`, `LogbookSearchHit`, `appStore.openSavedQueryById`, `useModalA11y` si aplica).
- Produces:
  - `frontend/src/utils/logbook.ts`: `buildSelectionFromSearchHit(...)`, `LogbookTreeExternalFilters`.
  - `LogbookSearchBar.vue` (`query`, `serverId`, `databaseId`, `kind`, `marker`, `onlyDocumented`, `docStatus`, `hasDependencies`, `schemaName`, `dataType`, `matchIn`, `sortBy`, emisión `reset-filters`, ref `focusInput()`).
  - `LogbookDatabaseOverview.vue` (selector de tarjetas BD con cobertura, lectura corrida de nota BD, dependencias BD salientes/entrantes, tablas documentadas con `SelfDocumented: false` + `AnnotatedColumns` inline clicables, SPs documentados, consultas RO, enlace `"Ver N sin documentar"` y estado vacío guiado `"Documentar esta BD"` / `"Explorar estructura en Árbol"`).
  - `LogbookSearchResults.vue` (conteo + ms, pills de facetas por `ByKind`, aviso `relaxed_match`, tarjetas con `<mark>` seguro sobre `snippet_segments`, botón `"Ver en árbol"` y paginación Anterior/Siguiente).
  - `LogbookInspectorPanel.vue` (pestañas `[Ficha y Edición]` y `[Preguntar a la IA]` con `v-show`, sección `"Usado por (dependencias entrantes)"` con salto al origen, botones contextuales `"Ver en BD"` / `"Ver en árbol"`, ficha solo lectura para `saved_query` con `"Abrir en Consultas RO"` vía `appStore.openSavedQueryById` activo incluso bajo `disable_adhoc_queries`).
  - `LogbookTreePanel.vue`: soporta props opcionales `externalFilters` + `hideLocalFilters` para reutilizar la barra global única sin controles duplicados cuando se monta en `LogbookView`.

- [ ] **Step 1: Write the failing component tests in `frontend/src/components/LogbookKnowledgeHub.spec.ts`**

Cubrir todos los componentes nuevos:
1. `LogbookSearchResults.vue` *(Review Focus #1)*: renderiza `<mark>` únicamente en `seg.match === true` y escapa `<img src=x onerror=alert(1)>` como texto plano (`find('img').exists() === false`), muestra banner `relaxed_match`, facetas `ByKind` clicables y dispara `open-in-tree`.
2. `LogbookDatabaseOverview.vue` *(Review Focus #3)*: muestra barras de cobertura, tabla `SelfDocumented: false` etiquetada junto a su `AnnotatedColumns` clicable, y botón `"Ver N sin documentar"` emitiendo `{ databaseId, kinds: ['object', 'routine'], docStatus: 'undocumented' }`; muestra CTAs de estado vacío cuando `DocumentedObjects` y `DocumentedRoutines` están vacíos.
3. `LogbookInspectorPanel.vue` *(Review Focus #5)*: pestaña `[Preguntar a la IA]` usa `v-show` conservando `LogbookAskAIPanel` montado y visible tras volver de `[Ficha y Edición]`; renderiza sección `"Usado por"` con clic al origen; cuando selecciona `saved_query` muestra ficha solo lectura con `"Abrir en Consultas RO"` **habilitado** bajo `disable_adhoc_queries: true` llamando `appStore.openSavedQueryById(sq.id)`.
4. `LogbookSearchBar.vue`: expandir `"Más filtros"`, alternar `"Solo documentados"`, limpiar chips de filtros con 1 clic y propagación de scope `Servidor`/`BD`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `npm.cmd --prefix frontend test -- src/components/LogbookKnowledgeHub.spec.ts` (`BypassSandbox: true`)  
Expected: FAIL porque los componentes aún no existen.

- [ ] **Step 3: Implement the components and `utils/logbook.ts` / `LogbookTreePanel.vue` updates**

Implementar `utils/logbook.ts`, `LogbookSearchBar.vue`, `LogbookDatabaseOverview.vue`, `LogbookSearchResults.vue`, `LogbookInspectorPanel.vue` y las props opcionales en `LogbookTreePanel.vue` siguiendo exactamente los contratos y `data-testid`s existentes del editor (`logbook-desc-input`, `logbook-save-desc-btn`, `accept-draft-btn-*`, `discard-draft-btn-*`, `logbook-dep-form`, `logbook-column-meta`, `logbook-object-columns`, etc.). Verificar cero uso de `v-html` en toda la carpeta.

- [ ] **Step 4: Run frontend lint and tests to verify they pass**

Run:
- `npm.cmd --prefix frontend run lint`
- `npm.cmd --prefix frontend test` (`BypassSandbox: true`)
Expected: exit `0` y PASS completo en `LogbookKnowledgeHub.spec.ts` y toda la suite existente.

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add frontend/src/utils/logbook.ts frontend/src/components/LogbookTreePanel.vue frontend/src/components/LogbookSearchBar.vue frontend/src/components/LogbookDatabaseOverview.vue frontend/src/components/LogbookSearchResults.vue frontend/src/components/LogbookInspectorPanel.vue frontend/src/components/LogbookKnowledgeHub.spec.ts
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(ui): implement logbook knowledge hub components and unified tree filters"
```

---

### Task 6: `LogbookView.vue` Orchestration, `LogbookView.spec.ts` Migration, SemVer Bump (`2.3.0`) & Full Verification

**Files:**
- Modify: `frontend/src/views/LogbookView.vue`
- Modify: `frontend/src/views/LogbookView.spec.ts`
- Modify (SemVer `2.3.0`): `VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` (líneas 3 y 9 únicamente), `site/version.json`

**Interfaces:**
- Consumes: `LogbookSearchBar`, `LogbookDatabaseOverview`, `LogbookSearchResults`, `LogbookTreePanel`, `LogbookInspectorPanel`, `api.searchLogbook`, `api.getLogbookOverview`, `appStore.pendingLogbookTarget`, `serversStore.catalogVersion`.

- [ ] **Step 1: Write/migrate failing tests in `frontend/src/views/LogbookView.spec.ts`**

1. Migrar los mocks base de `LogbookView.spec.ts` para incluir `getLogbookOverview` y `searchLogbook` junto a los mocks existentes, actualizando la expectativa de selección inicial (`ActiveDatabase` por defecto, cambiando al nodo `srv-1` cuando corresponda en tests existentes, y conmutando al modo `Árbol del catálogo` / `Búsqueda` donde pruebe nodos del árbol o filtros unificados de barra superior).
2. Agregar nuevos casos TDD en `LogbookView.spec.ts` cubriendo:
   - Arranque por defecto en `Resumen por BD` con selección inicial del Inspector en la `ActiveDatabase`; cambiar `Servidor`/`BD` en `LogbookSearchBar` mantiene `Resumen por BD`; escribir en búsqueda (debounce / Enter) o activar `"Solo documentados"` conmuta automáticamente a `Búsqueda / Índice`.
   - Clic en `"Ver N sin documentar"` desde `Resumen por BD` salta a `Búsqueda / Índice` con `doc_status: 'undocumented'` y `kinds: ['object', 'routine']`; clic en `"Ver en árbol"` expande servidor/BD/tabla/columna y activa el modo `Árbol del catálogo`.
   - Atajo `/` enfoca el buscador cuando no hay input enfocado (e ignora `/` al escribir en `logbook-desc-input`).
   - Preserva borrador sin guardar (`preserveUnsaved`) en `catalogVersion` reload y tras conmutar entre modos (`Resumen`, `Búsqueda`, `Árbol`) o pestañas del inspector *(Review Focus #5)*.
   - Al guardar nota o dependencia en el Inspector, refresca `getLogbookOverview` / `searchLogbook` manteniendo el borrador limpio y la selección vigente.

- [ ] **Step 2: Run targeted tests to verify they fail**

Run: `npm.cmd --prefix frontend test -- src/views/LogbookView.spec.ts` (`BypassSandbox: true`)  
Expected: FAIL sobre los nuevos modos y orquestación de `LogbookView.vue`.

- [ ] **Step 3: Refactor `frontend/src/views/LogbookView.vue` and bump SemVer to `2.3.0`**

1. Reescribir la orquestación de `frontend/src/views/LogbookView.vue` uniendo `LogbookSearchBar`, conmutador explícito de 3 modos (`overview` | `search` | `tree`), `LogbookDatabaseOverview`, `LogbookSearchResults`, `LogbookTreePanel` (con `hide-local-filters` + `external-filters`), `LogbookInspectorPanel` (con pestañas `v-show`), debounce ~220ms con cancelación por secuencia monotónica (`searchSeq` / `overviewSeq`), escucha limpia de atajos `/` y `Ctrl+K` (desmontada en `onUnmounted`/`onDeactivated`), `pendingLogbookTarget`, refresco post-mutación y `ConfirmDialog` de eliminación de dependencias.
2. Actualizar versión MINOR `2.2.0` → `2.3.0` en `VERSION`, `internal/buildinfo/buildinfo.go`, `wails.json`, `frontend/package.json`, `frontend/package-lock.json` (**solo** líneas 3 y 9, sin ejecutar `npm install`) y `site/version.json`.

- [ ] **Step 4: Run complete backend, frontend, binding, and site verification suite**

Run every check cleanly and verify exit code `0`:
1. `$env:CGO_ENABLED="0"; go vet -buildvcs=false . ./internal/...`
2. `$env:CGO_ENABLED="0"; go test -buildvcs=false -count=1 . ./internal/...` (`BypassSandbox: true` por `internal/ai`)
3. `$env:CGO_ENABLED="0"; go test -buildvcs=false -v ./internal/buildinfo` (confirma `2.3.0` sincronizado en los 6 archivos)
4. `npm.cmd --prefix frontend run lint`
5. `npm.cmd --prefix frontend run build` (`BypassSandbox: true` si `.vite-temp` requiere acceso fuera de sandbox)
6. `npm.cmd --prefix frontend test` (`BypassSandbox: true`)
7. `node frontend/scripts/check-wails-bindings.mjs --from-go` (`OK: Verified 79 Wails Service bindings (Go source).`)
8. `node scripts/validate-site.mjs`

- [ ] **Step 5: Commit**

```powershell
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" add frontend/src/views/LogbookView.vue frontend/src/views/LogbookView.spec.ts VERSION internal/buildinfo/buildinfo.go wails.json frontend/package.json frontend/package-lock.json site/version.json
git -c "safe.directory=C:/Users/Administrator/Proyectos/TejonMap" commit -m "feat(logbook): launch knowledge hub view, unified search/overview UI, and bump v2.3.0"
```
