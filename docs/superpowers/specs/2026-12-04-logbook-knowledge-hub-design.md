# Diseño: Reestructuración de Bitácora como Centro de Conocimiento (Enfoque A)

**Fecha:** 2026-12-04  
**Estado:** Revisado (*Builder Check* resuelto — listo para aprobación)  
**Versión objetivo:** `2.3.0` (bump SemVer `MINOR` al implementar, desde `2.2.0`)

---

## 1. Propósito y Contexto (*Intent & Why*)

El catálogo actual de TejonMap resuelve bien el alta y escaneo de servidores y bases de datos, pero consultar el conocimiento ya registrado en **Bitácora** presenta dos fricciones importantes:

1. **Navegación obligatoria nodo a nodo:** hoy [`LogbookTreePanel.vue`](file:///c:/Users/Administrator/Proyectos/TejonMap/frontend/src/components/LogbookTreePanel.vue) carga bases, tablas y columnas bajo demanda al expandir el árbol. Para revisar todo lo documentado de una base de datos hay que abrir carpeta por carpeta y tabla por tabla.
2. **Buscador limitado a nombres ya expandidos:** la caja de filtro actual solo compara el texto contra `label` y `canonicalKey` de nodos ya cargados en memoria del árbol. No busca por el contenido de las **descripciones humanas**, **borradores IA**, **notas de dependencias**, **descripciones nativas**, **tipos/reglas de columna**, **marcadores** ni **definiciones SQL de SPs**.

La nueva **Bitácora** mantiene el árbol del catálogo intacto para **agregar y registrar** nuevas notas/dependencias, pero reestructura la experiencia alrededor de ambos escenarios de lectura en pie de igualdad:
- **Resumen consolidado por BD ("diccionario vivo"):** ver de corrido todo lo registrado para una base de datos seleccionada sin expandir árbol.
- **Buscador global offline con facetas y extractos resaltados:** encontrar cualquier entidad por su descripción u otros parámetros entre todos los servidores y bases de datos del workspace activo.

---

## 2. Objetivos, No-Objetivos y Anti-Objetivos

### Objetivos (*Goals*)
- Permitir leer de corrido todo el conocimiento documentado de una BD (nota de BD, tablas con sus columnas documentadas inline, SPs/rutinas, dependencias salientes/entrantes y consultas guardadas RO) con indicadores de cobertura.
- Ofrecer búsqueda rápida **100% offline** con ranking BM25, tolerancia a acentos (`unicode61 remove_diacritics 2`), búsqueda multi-palabra y extractos resaltados de forma segura, con acceso directo al toggle `"Solo documentados"` y facetas combinables.
- Reorganizar [`LogbookView.vue`](file:///c:/Users/Administrator/Proyectos/TejonMap/frontend/src/views/LogbookView.vue) en un layout de **Centro de Conocimiento** (barra global superior + área principal conmutando entre `Resumen por BD`, `Búsqueda / Índice` y `Árbol del catálogo` + inspector derecho fijo con pestañas `[Ficha y Edición]` y `[Preguntar a la IA]`).
- Preservar al 100% los flujos existentes de edición de notas, borradores IA, marcadores, dependencias declaradas, `pendingLogbookTarget` (desde Mapa, Explorador y Servidores), preservación de borradores locales ante recargas y todas las restricciones de seguridad de Bloque 0.

### No-Objetivos (*Non-Goals*)
- No reemplazar ni fusionar **Explorador** (`ExplorerView.vue`) ni **Mapa** (`MapView.vue`).
- No implementar exportador estático HTML/Markdown ni servidor MCP (corresponde al Bloque #1 del roadmap comercial).
- No agregar nuevas dependencias externas en `go.mod` ni en `frontend/package.json`.
- No crear nuevas migraciones SQLite (`005`); todo se apoya en las tablas y columnas cifradas existentes (`001`–`004`).

### Anti-Objetivos (*Anti-Goals*)
- **Jamás persistir el índice FTS5 en texto plano en disco** ni dejar datos descifrados en RAM cuando la bóveda se bloquea (`LockVault`), se cambia/elimina workspace o se cierra la app.
- **Jamás usar `v-html`** para resaltar coincidencias del buscador (previene XSS ante contenido de esquemas/notas arbitrarias).
- **Jamás perder cambios sin guardar** en el editor de descripciones ante recargas reactivas de `catalogVersion` ni al conmutar entre modos (`Resumen`, `Búsqueda`, `Árbol`).
- **Jamás exponer o relajar políticas empresariales (`EnterprisePolicy`)** en consultas guardadas RO, botón `"Abrir como consulta RO"` ni `Preguntar a la IA`.

---

## 3. Restricciones (*Constraints*)

- **Cero dependencias nuevas:** usar únicamente `modernc.org/sqlite` (`fts5` ya compilado y probado en [`internal/rag/retriever.go`](file:///c:/Users/Administrator/Proyectos/TejonMap/internal/rag/retriever.go)), stdlib de Go y librerías ya presentes en `frontend/package.json` (Vue 3, Pinia, Tailwind, Lucide).
- **100% offline y cero telemetría:** todo el indexado ocurre localmente en RAM (`:memory:`) sobre el catálogo descifrado del workspace activo mientras `s.vault.IsUnlocked()` sea verdadero.
- **Paridad de bindings Wails:** exactamente **2** nuevos métodos exportados en `*Service` (`SearchLogbook`, `GetLogbookOverview`), elevando el total verificado por `node frontend/scripts/check-wails-bindings.mjs --from-go` de `77` a `79`. Cualquier tipo auxiliar nuevo permanece en `internal/logbook` o unexported.
- **Paridad i18n 100%:** toda clave y placeholder agregados en `es.ts`/`logbook_es.ts` deben existir en `en.ts`/`logbook_en.ts` (`i18n.spec.ts`).
- **Compatibilidad de políticas Bloque 0 (`EnterprisePolicy`):**
  - `disable_adhoc_queries`: sigue permitiendo consultar definiciones SQL de `saved_queries` en solo lectura en el inspector y abrir una consulta existente en `Consultas RO` en modo inspección de solo lectura (vía `pendingSavedQueryId`, coherente con `QueriesView.vue`); lo que permanece bloqueado bajo esta política es crear nuevos borradores ad-hoc (`openNewQueryDraft` en `"Abrir como consulta RO"` dentro de `LogbookAskAIPanel.vue`) y cualquier ejecución o exportación directa.
  - `disable_remote_ai` y `enforce_host_redaction`: preservados íntegramente dentro de `LogbookAskAIPanel.vue` en la pestaña `[Preguntar a la IA]`.

---

## 4. Enfoques Evaluados (*Approaches*)

1. **Enfoque A — Centro de Conocimiento con barra global, 3 modos y inspector fijo *(Seleccionado)***:
   Barra fija de búsqueda y filtros arriba, área principal conmutando entre `Resumen por BD`, `Búsqueda / Índice` y `Árbol del catálogo`, más inspector derecho fijo con pestañas `[Ficha y Edición]` y `[Preguntar a la IA]`.
   - *Trade-off:* Requiere un nuevo motor indexador en memoria (`internal/logbook`) y refactorizar el layout de `LogbookView`, pero da espacio cómodo a ambos escenarios principales sin esconder el árbol ni enterrar el panel IA al fondo.
2. **Enfoque B — Evolución conservadora en 2 columnas actuales (`4/12` izquierda, `8/12` derecha)**:
   Alterna la barra izquierda entre lista de resultados y árbol, y la derecha entre resumen de BD y editor.
   - *Descartado:* En `4/12` de ancho los filtros multi-criterio y los extractos de descripción quedan muy apretados y dificultan comparar resultados entre múltiples bases.
3. **Enfoque C — Catálogo tabular con facetas + drawer superpuesto**:
   Tabla plana a ancho completo con filtros laterales y cajón deslizable de edición.
   - *Descartado:* Bueno para listas planas, pero incómodo para leer de corrido todo lo documentado de una BD agrupado por tabla → columnas anotadas → SPs → dependencias, y editar notas seguidas con drawer modal es más lento.

---

## 5. Diseño Técnico y Contratos

### 5.1 Backend: Paquete `internal/logbook`

Nuevo paquete puro en Go sin dependencias de Wails ni `internal/app` (siguiendo el mismo patrón desacoplado de `internal/rag`):

#### A. Entidades indexadas y fuentes de verdad
Se indexan **6 tipos de entidad** (`kind`) construidos desde los datos descifrados del workspace activo:
1. `server`: `ServerRecord` (`ID`, `Name`, `Engine`, `Host`), clave canónica `AnnotationKeyServer(srv.ID)`.
2. `database`: `DatabaseRecord` (`ID`, `ServerID`, `Name`, `State`, `Owner`), clave canónica `AnnotationKeyDatabase(srv.ID, db.Name)`.
3. `object`: `DBObjectRecord` excluyendo particiones hijas (`obj.ParentObjectID != ""`), conservando el mismo criterio que `LogbookTreePanel.vue` y `Graph`. Clave `AnnotationKeyObject(...)`.
4. `column`: `ColumnRecord` ligada a su objeto padre (`data_type`, `is_pk`, `is_nullable`, `default_expr`, `check_or_enum_values`, `description`). Clave `AnnotationKeyColumn(...)`.
5. `routine`: `RoutineRecord` (`schema_name`, `name`, `routine_type`, `signature`, `description`, `definition`, `is_encrypted`). Clave `AnnotationKeyRoutine(...)`.
6. `saved_query`: `SavedQueryRecord` (`id`, `server_id`, `database_id`, `database_name`, `title`, `description`, `sql_text`, `group_name`, `tags`, `is_favorite`, `recommended_account`). Clave canónica propia `saved_query|<id>` (solo para identificación única en UI/búsqueda; las anotaciones siguen aplicando a los 5 tipos de nodo del catálogo).

**Marcadores, notas y regla exacta de `doc_status` *(decisión confirmada con el usuario: Opción 1)*:**
- Marcador (`MarkerType`): reutiliza exactamente `catalog_bookmarks.tags` con el prefijo existente `marker:` (`critical`, `important`, `review`, `deprecated`, acorde a `frontend/src/utils/markers.ts`). Para `server`, `database`, `object` y `routine` el `target_id` del bookmark es su UUID; para `column` es su `canonicalKey`.
- Notas humanas vs borradores IA: se separan explícitamente por `AnnotationRecord.Source`: `hasHumanNote` (`source != "ai_draft"` con texto no vacío) y `hasAIDraft` (`source == "ai_draft"` con texto no vacío).
- Regla única `isDocumented(entity)` (conocimiento registrado en TejonMap):
  `hasHumanNote || hasAIDraft || hasDeclaredDep (saliente o entrante, incluso con notes vacío) || hasMarker || kind == "saved_query"`.
  Las **descripciones nativas del motor** (`db_objects.description`, `columns.description`, `routines.description`) **no** cuentan dentro de `isDocumented` para evitar ruido el día 1 en BDs con `MS_Description`/`COMMENT ON` autogenerados, aunque **sí** se indexan en FTS5 (`native_desc_col`) y se muestran en las fichas y resultados.
- Valores mutuamente consistentes de `doc_status`:
  - `all`: todas las entidades.
  - `documented`: `isDocumented(entity) == true`.
  - `human_only`: `hasHumanNote == true`.
  - `ai_draft`: `hasAIDraft == true && !hasHumanNote`.
  - `undocumented`: `!isDocumented(entity)` (estrictamente complementario a `documented`; nunca incluye `saved_query`).

#### B. Índice SQLite `:memory:` con FTS5 y ponderación BM25
Cada índice de memoria vive en `memDB, _ := sql.Open("sqlite", ":memory:")` (`MaxOpenConns(1)`, cerrado con `Close()` al invalidarse o bloquearse la bóveda), con una tabla virtual:

```sql
CREATE VIRTUAL TABLE logbook_docs USING fts5(
    doc_key UNINDEXED,
    name_col,
    human_note_col,
    native_desc_col,
    dep_col,
    marker_tags_col,
    column_meta_col,
    definition_col,
    tokenize = 'unicode61 remove_diacritics 2'
);
```

- **Pesos BM25 por campo** (el signo en `bm25(...)` en SQLite es negativo, orden `ASC`):
  `human_note_col` (`10.0`) > `name_col` (`8.0`) > `dep_col` (`6.0`) > `marker_tags_col` (`5.0`) > `native_desc_col` (`4.0`) > `column_meta_col` (`3.0`) > `definition_col` (`1.5`).
- En `dep_col` se indexan tanto dependencias **salientes** como **entrantes** del nodo, resolviendo etiquetas legibles (`servidor / base / esquema.objeto`, nombre de sistema externo y `notes` de la dependencia) y prefijos de texto para nombres de marcador (`critical` / `crítico`, `important` / `importante`, `review` / `revisar`, `deprecated` / `obsoleto`) junto a etiquetas de bookmark.
- **Límite seguro en `definition_col`:** definiciones de SP / `sql_text` truncadas a 8,000 caracteres al indexar en FTS5 para acotar memoria sin perder firmas ni referencias principales.

#### C. Tokenización inteligente, filtros por columna (`match_in`) y `relaxed_match`
- Al parsear `req.Query`:
  - Frases entre comillas dobles `"..."` se emiten como literales FTS5 exactos (`"mi frase exacta"`).
  - Palabras sueltas se convierten en prefijos FTS5 sanitizados (`"tok"*`).
  - Se filtran stopwords bilingües (`de`, `la`, `the`, `for`, etc.) **únicamente si tras filtrarlas queda al menos 1 token**. Tokens técnicos cortos (`id`, `fk`, `sp`, `ip`, `db`, `rut`, `iva`, `pk`) **nunca se descartan**.
  - Con 2+ tokens se consulta primero con **`AND`**; si devuelve `0` coincidencias totales y no se exigió una frase entre comillas, se reintenta automáticamente con **`OR`** marcando `RelaxedMatch: true` en la respuesta para mostrarlo con transparencia en la UI.
  - Si `req.MatchIn` especifica campos concretos (ej. `["human_note", "dependency"]`), las cláusulas FTS5 se restringen con filtros por columna (`{human_note_col dep_col} : (...)`).
- **Cuando `req.Query` está vacío pero hay filtros activos** (`ServerID`, `DatabaseID`, `Kinds`, `DocStatus`, `Marker`, `HasDependencies`, `SchemaName`, `DataType`): el buscador opera directamente sobre la metadata en memoria sin `MATCH`, permitiendo explorar por facetas combinadas (por ejemplo: *"todo lo `documented` con marcador `critical` en servidor X"* o *"todas las tablas `undocumented` de la BD Y"* o *"todas las columnas tipo `numeric`"*).

#### D. Resaltado seguro (`[]HighlightSegment`) sin `v-html`
Para cada hit de búsqueda con query no vacía:
- El backend evalúa los campos visibles en orden de prioridad (`human_note` → `ai_draft` → `dependency` → `native_desc` → `marker` → `column_meta` → `definition` → `name`) y elige el primer campo que contenga coincidencia de algún token/frase (sin distinguir acentos ni mayúsculas), devolviendo también `MatchedFields []string` con todos los campos que hicieron match.
- Recorta una ventana de contexto de **hasta ~180 runas** alrededor del primer match (con `...` si recorta inicio o fin) y devuelve `SnippetSegments []HighlightSegment` (`{ Text string, Match bool }`) más `SnippetField string`.
- El frontend renderiza cada segmento dentro de `<span>` / `<mark>` usando interpolación de texto plano Vue (`{{ seg.text }}`), **cero `v-html`**.

#### E. Caché en memoria y ciclo de vida en `Service`
En `Service` (`internal/app/service.go` + `internal/app/logbook.go`):
- `logbookMu sync.Mutex` protege `logbookCache *cachedLogbookIndex` (`workspaceID string`, `index *logbook.Index`, `builtAt time.Time`).
- Construcción perezosa (*lazy*) en la primera llamada a `SearchLogbook` o `GetLogbookOverview`, usando un cargador dedicado `buildLogbookDataset(ctx)` que lee solo las tablas necesarias (`servers`, `databases`, `db_objects`, `columns`, `routines`, `annotations`, `catalog_dependencies`, `catalog_bookmarks`, `saved_queries`) sin consultar permisos ni sesiones.
- **Limpieza inmediata de seguridad (bóveda):** `LockVault`, `SwitchWorkspace`, `DeleteWorkspace` y `Shutdown` llaman `s.clearLogbookCache()`, que cierra `memDB` y asigna `nil` a `logbookCache` en RAM.
- **Invalidación automática tras mutaciones:** `invalidateLogbookCache()` se invoca cuando cambian datos del catálogo o conocimiento: `SaveServer`, `DeleteServer`, `finishRun` de escaneo (si persistió catálogo), `UpsertAnnotation`, `DeleteAnnotation`, `ImportAnnotationDraftsJSON`, `UpsertCatalogDependency`, `DeleteCatalogDependency`, `UpsertCatalogBookmark`, `DeleteCatalogBookmark`, `SaveSavedQuery`, `DeleteSavedQuery`, `ImportTeamBundle` / `applyImport`.

---

### 5.2 Contratos RPC Wails (`internal/app/logbook.go` → `*Service`)

Solo **2** métodos nuevos exportados en `*Service` (validando `s.requireUnlocked()` al inicio):

1. **`SearchLogbook(req logbook.SearchRequest) (logbook.SearchResult, error)`**
   - `SearchRequest`:
     - `Query string` (`json:"query"`)
     - `ServerID string` (`json:"server_id"`)
     - `DatabaseID string` (`json:"database_id"`)
     - `Kinds []string` (`json:"kinds"` — vacío = todos; subconjunto de `server`, `database`, `object`, `column`, `routine`, `saved_query`)
     - `DocStatus string` (`json:"doc_status"` — `""` / `"all"` | `"documented"` | `"human_only"` | `"ai_draft"` | `"undocumented"`)
     - `Marker string` (`json:"marker"` — `""` / `"all"` | `"any"` | `"critical"` | `"important"` | `"review"` | `"deprecated"`)
     - `HasDependencies bool` (`json:"has_dependencies"`)
     - `SchemaName string` (`json:"schema_name"`)
     - `DataType string` (`json:"data_type"`)
     - `MatchIn []string` (`json:"match_in"` — opcional: `name`, `human_note`, `native_desc`, `dependency`, `marker`, `column_meta`, `definition`)
     - `SortBy string` (`json:"sort_by"` — `""` / `"relevance"` | `"updated_desc"` | `"name_asc"`)
     - `Limit int` (`json:"limit"` — default `50`, máx `200`)
     - `Offset int` (`json:"offset"` — `>= 0`)
   - `SearchResult`:
     - `Query string`, `Total int`, `HasMore bool`, `RelaxedMatch bool`, `TookMs int64`
     - `Items []SearchHit`: cada hit incluye `Kind`, `CanonicalKey`, `Title`, `Breadcrumb`, `ServerID`, `ServerName`, `DatabaseID`, `DatabaseName`, `ObjectID`, `SchemaName`, `ObjectName`, `ColumnName`, `RoutineID`, `RoutineType`, `SavedQueryID`, `DataType`, `HasHumanNote`, `HasAIDraft`, `HumanNotePreview`, `NativeDescription`, `Marker`, `OutgoingDepCount`, `IncomingDepCount`, `UpdatedAt`, `MatchedFields []string`, `SnippetField string`, `SnippetSegments []HighlightSegment`, `Score float64`
     - `Facets SearchFacets`: `ByKind map[string]int`, `ByMarker map[string]int`, `DocumentedCount int`, `UndocumentedCount int`, `Schemas []string` (esquemas disponibles en el alcance Server/BD para llenar el filtro rápido de esquema).

2. **`GetLogbookOverview(serverID, databaseID string) (logbook.Overview, error)`**
   - `Overview.Databases []DatabaseSummary` **siempre devuelve todas las BDs del workspace** (sin recortar por `serverID`) para poblar de forma completa el selector global de BD en `LogbookSearchBar` y `LogbookDependenciesPanel`. El parámetro `serverID` acota la selección automática de `ActiveDatabase`: si `databaseID == ""`, elige dentro de `serverID` (o globalmente si `serverID == ""`) la BD con mayor conocimiento registrado, o la primera alfabéticamente si ninguna tiene notas aún.
   - Devuelve `Overview`:
     - `Databases []DatabaseSummary`: `ServerID`, `ServerName`, `ServerEngine`, `DatabaseID`, `DatabaseName`, `CanonicalKey`, `HumanNote`, `HasAIDraft`, `Marker`, `ObjectCount`, `RoutineCount`, `DocumentedObjects` (objetos con `isDocumented == true`), `DocumentedColumns`, `DocumentedRoutines` (rutinas con `isDocumented == true`), `SavedQueryCount`, `OutgoingDepCount`, `IncomingDepCount`, `UpdatedAt`.
     - `ActiveDatabase *DatabaseDetail`: consolidado listo para leer de corrido de la BD seleccionada:
       - Metadatos de servidor y BD (`ServerID`, `ServerName`, `DatabaseID`, `DatabaseName`, `CanonicalKey`, `HumanNote`, `AIDrafts []storage.AnnotationRecord`, `Marker`, `TotalObjects`, `TotalRoutines`, `DocumentedObjectCount`, `UndocumentedObjectCount` = `TotalObjects - DocumentedObjectCount`, `UndocumentedRoutineCount` = `TotalRoutines - DocumentedRoutineCount`).
       - `DocumentedObjects []DocumentedObjectItem`: cada tabla/vista donde `isDocumented(obj) || len(AnnotatedColumns) > 0` (para poder leer sus columnas documentadas inline), con bandera `SelfDocumented bool` para distinguir tablas sin nota propia que aparecen solo por tener columnas anotadas; incluye `AnnotatedColumns []DocumentedColumnItem` inline (tipo de dato, PK/NULL, nota humana/borrador/nativa, marcador, deps), `OutgoingDeps` e `IncomingDeps`.
       - `DocumentedRoutines []DocumentedRoutineItem`: SPs/funciones/triggers donde `isDocumented(rt) == true` (firma, nota humana, borrador, descripción nativa, marcador, deps).
       - `DatabaseDependencies []DependencySummary` e `IncomingDependencies []DependencySummary` (tanto internas de otras BDs/tablas como externas, con etiqueta legible resuelta vía `ParseAnnotationKey`).
       - `SavedQueries []storage.SavedQueryRecord`: consultas guardadas RO asociadas a esa BD.
       - Botón directo `"Ver N sin documentar"` (`N = UndocumentedObjectCount + UndocumentedRoutineCount`) que cambia a `Búsqueda / Índice` prefiltrado con `{ database_id: activeDb.id, kinds: ['object', 'routine'], doc_status: 'undocumented' }`, garantizando coincidencia exacta del conteo `N`.

---

### 5.3 Reestructuración Frontend (`frontend/src/views/LogbookView.vue` y componentes)

1. **`LogbookSearchBar.vue` (barra superior fija):**
   - Campo principal de búsqueda con placeholder claro (`"Buscar en descripciones, tablas, columnas, tipos, SPs o dependencias..."`), debounce ~220ms, envío inmediato con `Enter`, botón de limpiar y atajos de teclado `/` o `Ctrl+K` (solo cuando el foco no esté en un `<input>`/`<textarea>`/`<select>`).
   - **Filtros primarios siempre visibles en 1 línea:** `Servidor`, `Base de datos` (dependiente del servidor elegido si aplica), `Tipo` (`Todos`, `BD`, `Tabla/Vista`, `Columna`, `SP/Rutina`, `Consulta RO`, `Servidor`), `Marcador` (`Todos`, `Con cualquiera`, `critical`, `important`, `review`, `deprecated`) y **chip/toggle rápido `"Solo documentados"`**.
   - **Interacción de alcance (`Servidor`/`BD`) con `Resumen por BD` *(decisión técnica)*:** cambiar `Servidor` o `Base de datos` en la barra superior mientras se está en `Resumen por BD` (sin texto de búsqueda ni filtros semánticos activos) mantiene al usuario en `Resumen por BD` filtrando las tarjetas de BD y cambiando la BD activa vía `GetLogbookOverview`; escribir texto o activar cualquier filtro semántico (`Tipo`, `Marcador`, `Solo documentados`, `Estado doc`, `Con dependencias`, `Esquema`, `Tipo de dato`, `Buscar en`) conmuta automáticamente a `Búsqueda / Índice`.
   - **Panel desplegable `"Más filtros"`:** `Estado de documentación` (`Todos`, `Con conocimiento registrado`, `Solo nota humana`, `Solo borrador IA`, `Sin documentar`), checkbox `Con dependencias`, `Esquema`, `Tipo de dato` (ej. `varchar`, `decimal`, `uuid`), `Buscar en` (cualquier campo / solo descripciones / dependencias / definición SP) y `Orden` (`Relevancia`, `Actualización reciente`, `Nombre A-Z`).
   - **Chips de filtros activos** con botón `"Limpiar filtros"` en 1 clic.

2. **Área principal (`7/12` cols en `lg`) con conmutador explícito de 3 modos:**
   - **Modo 1 — `Resumen por BD` *(vista inicial por defecto cuando no hay búsqueda ni filtros semánticos activos)*:**
     - Selector compacto de BDs con métricas (`X tablas doc.`, `Y cols doc.`, `Z deps`) para cambiar de base en 1 clic sin expandir árbol.
     - Ficha continua ("diccionario vivo") organizada en secciones escaneables: Propósito de la BD, Dependencias de nivel BD (salientes y entrantes), Tablas documentadas (con sus columnas anotadas desplegadas inline y clicables para abrir en inspector), SPs/Rutinas documentadas y Consultas RO asociadas a la BD.
     - Incluye aviso de entidades aún sin documentar con botón directo `"Ver N sin documentar"` (`kinds: ['object', 'routine']`, `doc_status: 'undocumented'`) para facilitar completar huecos.
     - **Estado vacío guiado:** si la BD aún no tiene documentación registrada, muestra el resumen básico + botones rápidos `"Documentar esta BD"` (selecciona la BD en el inspector) y `"Explorar estructura en Árbol"`.
   - **Modo 2 — `Búsqueda / Índice` *(se activa automáticamente al escribir texto o activar cualquier filtro semántico, con botón manual para alternar)*:**
     - Franja superior de conteo (`N resultados en X ms`), facetas rápidas por tipo (`ByKind` clicables) y banner informativo si `relaxed_match === true` (*"Sin coincidencia exacta con todas las palabras; mostrando coincidencias parciales"*).
     - Lista de tarjetas de resultado con: badge de tipo y marcador, ruta `Servidor / BD / Objeto`, badge de campo coincidente (`Nota humana`, `Dependencia`, `Columna`, `SP`, etc.), extracto con `<mark>` sobre segmentos de texto plano, conteo de dependencias salientes/entrantes, clic en tarjeta → abre en Inspector derecho, más botón secundario `"Ver en árbol"` (expande y enfoca en Modo 3). Paginación al pie (`limit = 50`).
   - **Modo 3 — `Árbol del catálogo` *(mantiene [`LogbookTreePanel.vue`](file:///c:/Users/Administrator/Proyectos/TejonMap/frontend/src/components/LogbookTreePanel.vue) con barra unificada)*:**
     - Conserva intacta la navegación jerárquica perezosa Servidor → BD → Tabla/SP → Columna para **registrar y agregar** documentación nueva en nodos aún no documentados, sincronizada bidireccionalmente al pulsar `"Ver en árbol"` desde Resumen o Búsqueda.
     - *Decisión técnica:* para no duplicar controles visuales en pantalla, `LogbookTreePanel.vue` recibe los filtros activos (`searchText`, `docStatus`, `withDepsOnly`, `markerFilter`) directamente desde la única `LogbookSearchBar` superior (conservando sus propios defaults solo si se monta de forma aislada).

3. **Inspector lateral derecho (`LogbookInspectorPanel.vue`, `5/12` cols en `lg`, sticky):**
   - **Selección inicial y pestañas *(decisión técnica)*:** al cargar `Resumen por BD` sin `pendingLogbookTarget`, el Inspector selecciona automáticamente la **`ActiveDatabase`** del resumen (o `servers[0]` si el servidor no tiene BDs, o `null` si no hay servidores). Ambas pestañas del Inspector (`[Ficha y Edición]` y `[Preguntar a la IA]`) usan **`v-show`** para mantener vivo el estado de preguntas/respuestas IA y sus nodos de DOM sin reiniciar al cambiar de pestaña.
   - **Pestaña `[Ficha y Edición]`:** conserva todos los `data-testid` y comportamientos actuales (`logbook-desc-input`, `logbook-save-desc-btn`, borradores IA, `CatalogBookmarkControl`, `CatalogColumnMetaList`, `LogbookDependenciesPanel`, FKs detectadas, definición SQL de SP), y agrega:
     - Sección **"Usado por (dependencias entrantes)"** mostrando quién declaró depender del nodo seleccionado, con botón para navegar directo a ese origen.
     - Cuando el usuario selecciona un resultado de tipo `saved_query`, muestra una **ficha de solo lectura** (título, descripción, etiquetas, BD, vista SQL segura) y botón `"Abrir en Consultas RO"` que navega a `QueriesView` abriendo esa consulta por ID en modo lectura mediante `appStore.openSavedQueryById(id)` / `pendingSavedQueryId` (habilitado incluso con `disable_adhoc_queries: true`, sin duplicarla como borrador nuevo).
     - Mantiene botones contextuales rápidos dentro de Bitácora (`"Ver en BD"` y `"Ver en árbol"`).
   - **Pestaña `[Preguntar a la IA]`:** aloja [`LogbookAskAIPanel.vue`](file:///c:/Users/Administrator/Proyectos/TejonMap/frontend/src/components/LogbookAskAIPanel.vue) con indicador visible del contexto seleccionado (`Nodo`, `BD` o `Todo el catálogo`), evitando que quede escondido debajo de listas largas.

4. **Compatibilidad, Estado Local y Contrato de Pruebas:**
   - Al entrar vía `appStore.pendingLogbookTarget` (Mapa, Explorador, Servidores), `LogbookView` carga y selecciona ese nodo en el Inspector, sitúa `activeOverviewDbId` en su BD (si estaba en `Resumen por BD`) o expande la ruta en `Árbol` (si estaba en `Árbol`).
   - Al mutar una nota, borrador, marcador o dependencia desde el Inspector, se refrescan tanto el Inspector como el `Overview` o resultados visibles sin perder texto sin guardar (`preserveUnsaved`).
   - El selector de `databases` para el filtro de barra y el panel de dependencias se apoya en las BDs retornadas por `GetLogbookOverview` para que la barra de búsqueda tenga la lista completa de BDs desde el montaje inicial sin depender de expandir servidores manualmente.
   - En la fase de implementación se actualizarán los mocks y aserciones de `frontend/src/views/LogbookView.spec.ts` para incluir `getLogbookOverview` / `searchLogbook`, cubrir selección inicial en `ActiveDatabase` + modo Árbol/filtros unificados, y mantener cobertura completa de políticas y seguridad; asimismo se cubrirá `pendingSavedQueryId` en `QueriesView.spec.ts`.

---

## 6. Qué Queda a Criterio del Implementador (*Left to the Builder*)

- Diseño visual exacto (clases Tailwind, micro-espaciado, breakpoints responsive `< lg`) manteniendo la paleta actual `tejon-navy` / `tejon-emerald` / `amber` / `slate`.
- Subdivisión interna de helpers y tests unitarios en `internal/logbook` y composables/componentes hijos de frontend (sin añadir nuevos archivos complejos innecesarios).
- Implementación exacta de paginación (`Cargar más` vs botones Anterior/Siguiente) siempre que use `limit` + `offset` de `SearchLogbook`.
- Estrategia exacta de invalidación/sincronización del refresco UI tras guardar en el inspector (`await refreshCurrentMode()` preservando foco y scroll).
