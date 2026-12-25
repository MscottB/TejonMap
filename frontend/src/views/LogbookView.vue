<script setup lang="ts">
import { AppWindow, BookOpen, X } from 'lucide-vue-next'
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, reactive, ref, watch, type Ref } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LogbookDatabaseOverview from '../components/LogbookDatabaseOverview.vue'
import LogbookInspectorPanel from '../components/LogbookInspectorPanel.vue'
import LogbookSearchBar from '../components/LogbookSearchBar.vue'
import LogbookSearchResults from '../components/LogbookSearchResults.vue'
import LogbookTreePanel from '../components/LogbookTreePanel.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore, type LogbookTargetIntent } from '../stores/app'
import { useServersStore } from '../stores/servers'
import {
  api, getApi, type AnnotationRecord, type ApplicationRecord, type AssetApplicationLink, type CatalogBookmarkRecord,
  type CatalogDependencyRecord, type ColumnRecord, type DatabaseActivitySummary, type DatabaseCatalogView, type DatabaseRecord,
  type DBObjectRecord, type LogbookDatabaseDetail, type LogbookOverview, type LogbookSearchHit, type LogbookSearchResult,
  type SavedQueryRecord, type ServerView,
} from '../types/api'
import { matchesParsedTarget, parseAnnotationKey } from '../utils/annotations'
import {
  applyOnlyDocumentedToggle, buildColumnNode, buildColumnNodeFromOverview, buildColumnSelectionFromObject,
  buildDatabaseNode, buildDatabaseNodeFromDetail, buildFallbackSavedQueryFromHit, buildLogbookSearchRequest,
  buildObjectNode, buildObjectNodeFromOverview, buildRoutineNode, buildRoutineNodeFromOverview,
  buildSelectionFromSearchHit, buildServerNode, clearIncompatibleTreeFilters, collectSchemasFromCatalogMap,
  createDefaultLogbookFilters, findBestAnnotationNote, formatDependencyTargetLabel, hasActiveSemanticFilters,
  isEditableKeyboardTarget, pruneStaleScopeFilters, resetFiltersForUndocumented, resolveSelectedColumnMeta,
  syncScopeFiltersForDb, type LogbookHubFilterState, type LogbookNodeSelection, type LogbookTreeExternalFilters,
} from '../utils/logbook'
import { extractAppLabel, type MarkerType } from '../utils/markers'

type HubMode = 'overview' | 'search' | 'tree'
const SEARCH_DEBOUNCE_MS = 220
const SEARCH_PAGE_LIMIT = 50
const appStore = useAppStore()
const serversStore = useServersStore()
const { t } = useI18n()

const isViewActive = ref(true)
let loadedCatalogVersion = -1
let loadedAppsVersion = -1
let inFlightCatalogVersion: number | null = null
let loadSeq = 0
let overviewSeq = 0
let searchSeq = 0
let detailSeq = 0
let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null
let keydownAttached = false

const searchBarRef = ref<InstanceType<typeof LogbookSearchBar> | null>(null)
const activeMode = ref<HubMode>('overview')
const inspectorTab = ref<'edit' | 'ask'>('edit')
const servers = ref<ServerView[]>([])
const databasesByServer = reactive<Record<string, DatabaseRecord[]>>({})
const catalogByDb = reactive<Record<string, DatabaseCatalogView>>({})
const columnsByObj = reactive<Record<string, ColumnRecord[]>>({})
const objectRecordsById = reactive<Record<string, DBObjectRecord>>({})
const annotations = ref<AnnotationRecord[]>([])
const dependencies = ref<CatalogDependencyRecord[]>([])
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const applications = ref<ApplicationRecord[]>([])
const assetAppLinks = ref<AssetApplicationLink[]>([])
const migratingLegacyApps = ref(false)
const legacyBannerDismissed = ref(false)
const LEGACY_APP_KINDS = new Set(['server', 'database', 'object', 'routine'])
const legacyAppLabelCount = computed(() =>
  bookmarks.value.filter(
    (bm) => LEGACY_APP_KINDS.has(bm.target_kind.toLowerCase()) && Boolean(extractAppLabel(bm.tags))
  ).length
)
const expandedServers = reactive<Record<string, boolean>>({})
const expandedDbs = reactive<Record<string, boolean>>({})
const expandedObjs = reactive<Record<string, boolean>>({})
const loadingDbs = reactive<Record<string, boolean>>({})
const loadingObjs = reactive<Record<string, boolean>>({})
const overview = ref<LogbookOverview | null>(null)
const overviewLoading = ref(false)
const activeOverviewDbId = ref('')
const searchLoading = ref(false)
const searchResult = ref<LogbookSearchResult | null>(null)
const filters = reactive<LogbookHubFilterState>(createDefaultLogbookFilters())
const loading = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)
const selectedNode = ref<LogbookNodeSelection | null>(null)
const selectedSavedQuery = ref<SavedQueryRecord | null>(null)
const descDraft = ref('')
const savedDescText = ref('')
const descSaved = ref(false)
const savingDesc = ref(false)
const savingDep = ref(false)
const deleteDepTarget = ref<CatalogDependencyRecord | null>(null)
const deletingDep = ref(false)
const deleteDbTarget = ref<{ id: string; name: string } | null>(null)
const deletingDb = ref(false)
const pendingDirtyAction = ref<(() => void | Promise<void>) | null>(null)
const unsavedModalRef = ref<HTMLElement | null>(null)
let activeSavePromise: Promise<void> | null = null
useModalA11y({
  open: () => Boolean(pendingDirtyAction.value),
  containerRef: unsavedModalRef,
  dismissible: () => !savingDesc.value,
  onClose: () => { pendingDirtyAction.value = null },
})

const filterKindSingle = computed(() => (filters.kinds.length === 1 ? (filters.kinds[0] ?? '') : ''))
const selectedCompoundKey = computed(() => (selectedNode.value ? `${selectedNode.value.kind}|${selectedNode.value.canonicalKey}` : ''))
const availableSchemas = computed(() => {
  const fromSearch = searchResult.value?.facets?.schemas ?? []
  return fromSearch.length > 0 ? fromSearch : collectSchemasFromCatalogMap(catalogByDb)
})
const treeServers = computed(() => (filters.serverId ? servers.value.filter((s) => s.id === filters.serverId) : servers.value))
const treeDatabasesByServer = computed(() => {
  if (!filters.databaseId) return databasesByServer
  return Object.fromEntries(Object.entries(databasesByServer).map(([sId, dbs]) => [sId, dbs.filter((d) => d.id === filters.databaseId)]))
})
const treeExternalFilters = computed<LogbookTreeExternalFilters>(() => ({
  searchText: filters.query,
  withoutDescOnly: filters.docStatus === 'undocumented',
  withDepsOnly: filters.hasDependencies,
  markerFilter: (filters.marker || 'all') as 'all' | 'any' | MarkerType,
}))
const selectedColumnRecord = computed(() => resolveSelectedColumnMeta(selectedNode.value, columnsByObj))
const selectedObjectRecord = computed<DBObjectRecord | null>(() => {
  const cur = selectedNode.value
  if (!cur || !cur.objectId) return null
  if (objectRecordsById[cur.objectId]) return objectRecordsById[cur.objectId] ?? null
  if (!cur.databaseId) return null
  return (catalogByDb[cur.databaseId]?.objects ?? []).find((o) => o.id === cur.objectId) ?? null
})
const selectedObjectColumns = computed<ColumnRecord[]>(() =>
  selectedNode.value?.kind === 'object' && selectedNode.value.objectId ? (columnsByObj[selectedNode.value.objectId] ?? []) : []
)
const activityByDbId = computed<Record<string, DatabaseActivitySummary>>(() => {
  const out: Record<string, DatabaseActivitySummary> = {}
  for (const d of overview.value?.databases ?? []) {
    if (d.activity) out[d.database_id] = d.activity
  }
  return out
})
const selectedDbActivity = computed<DatabaseActivitySummary | null>(() => {
  const cur = selectedNode.value
  if (!cur || cur.kind !== 'database' || !cur.databaseId) return null
  return activityByDbId.value[cur.databaseId] ?? null
})

const isDescDirty = () => Boolean(selectedNode.value && descDraft.value !== savedDescText.value)
const setErr = (err: unknown) => { error.value = err instanceof Error ? err.message : String(err) }

function isSameSelection(kind?: string, canonicalKey?: string): boolean {
  if (!selectedNode.value || !kind || !canonicalKey) return false
  return selectedNode.value.kind === kind && selectedNode.value.canonicalKey.toLowerCase() === canonicalKey.toLowerCase()
}

function trackSave(promise: Promise<void>): Promise<void> {
  activeSavePromise = promise
  void promise.finally(() => {
    if (activeSavePromise === promise) activeSavePromise = null
  })
  return promise
}

function waitForSaveOrPrompt(action: () => void | Promise<void>, switchTab = false): void {
  const inflight = activeSavePromise
  if (!inflight) {
    if (switchTab) appStore.setActiveTab('logbook')
    pendingDirtyAction.value = action
    return
  }
  void inflight.finally(() => {
    if (!error.value && !isDescDirty()) {
      void action()
    } else {
      if (switchTab) appStore.setActiveTab('logbook')
      pendingDirtyAction.value = action
    }
  })
}

function guardDirtySelection(target: { kind?: string; key?: string } | null, action: () => void | Promise<void>): void {
  if (target && isSameSelection(target.kind, target.key) && isDescDirty()) {
    return
  }
  if (savingDesc.value && activeSavePromise) {
    waitForSaveOrPrompt(action, false)
    return
  }
  if (!isDescDirty()) {
    void action()
    return
  }
  pendingDirtyAction.value = action
}

async function handleUnsavedSaveAndContinue(): Promise<void> {
  const action = pendingDirtyAction.value
  if (!action) return
  await saveDescription()
  if (error.value) return
  pendingDirtyAction.value = null
  await action()
}

async function handleUnsavedDiscardAndContinue(): Promise<void> {
  const action = pendingDirtyAction.value
  pendingDirtyAction.value = null
  descDraft.value = savedDescText.value
  if (action) await action()
}

function handleUnsavedCancel(): void {
  pendingDirtyAction.value = null
}

function selectNode(node: LogbookNodeSelection, preserveUnsaved = false): void {
  const sameKey = selectedNode.value?.kind === node.kind &&
    selectedNode.value.canonicalKey.toLowerCase() === node.canonicalKey.toLowerCase()
  const hadUnsaved = sameKey && descDraft.value !== savedDescText.value
  const freshSaved = findBestAnnotationNote(annotations.value, node.kind, node.canonicalKey)
  selectedSavedQuery.value = null
  selectedNode.value = node
  savedDescText.value = freshSaved
  if (!hadUnsaved) descDraft.value = freshSaved
  if (!preserveUnsaved && !hadUnsaved) { notice.value = null; descSaved.value = false }
}

function selectOverviewDbNode(dbDetail: LogbookDatabaseDetail): void {
  const srv = servers.value.find((s) => s.id === dbDetail.server_id)
  const dbRec = (databasesByServer[dbDetail.server_id] ?? []).find((d) => d.id === dbDetail.database_id)
  selectNode(buildDatabaseNodeFromDetail(dbDetail, srv, dbRec), false)
}

function applySelectedSavedQuery(sq: SavedQueryRecord): void {
  selectedNode.value = null
  selectedSavedQuery.value = sq
  savedDescText.value = ''
  descDraft.value = ''
  notice.value = null
}

async function ensureServerDatabasesLoaded(serverId: string): Promise<void> {
  if (!serverId) return
  try { databasesByServer[serverId] = (await api.listServerDatabases(serverId)) ?? [] } catch (err) { setErr(err) }
}

async function ensureDatabaseCatalogLoaded(dbId: string): Promise<void> {
  if (!dbId) return
  loadingDbs[dbId] = true
  try { catalogByDb[dbId] = await api.listDatabaseCatalog(dbId) } catch (err) { setErr(err) } finally { loadingDbs[dbId] = false }
}

async function ensureObjectDetailLoaded(objectId: string): Promise<void> {
  if (!objectId) return
  loadingObjs[objectId] = true
  try {
    const detail = await api.getObjectDetail(objectId)
    columnsByObj[objectId] = detail.columns ?? []
    if (detail.object?.id) objectRecordsById[detail.object.id] = detail.object
    if (selectedNode.value?.kind === 'object' && selectedNode.value.objectId === objectId) {
      selectedNode.value = { ...selectedNode.value, foreignKeys: detail.foreign_keys ?? [] }
    }
  } catch (err) { setErr(err) } finally { loadingObjs[objectId] = false }
}

async function ensureRoutineDetailLoaded(routineId: string, seqSnapshot?: number): Promise<void> {
  const client = getApi()
  if (!routineId || typeof client.getRoutineDetail !== 'function') return
  try {
    const rt = await client.getRoutineDetail(routineId)
    if ((seqSnapshot !== undefined && seqSnapshot !== detailSeq) ||
      selectedNode.value?.kind !== 'routine' || selectedNode.value.routineId !== routineId) return
    selectedNode.value = {
      ...selectedNode.value,
      routineType: rt.routine_type || selectedNode.value.routineType,
      routineSignature: rt.signature ?? selectedNode.value.routineSignature,
      routineDefinition: rt.definition ?? '',
      routineIsEncrypted: rt.is_encrypted,
    }
  } catch { /* Non-fatal when lightweight mocks omit routine details */ }
}

async function runSearch(offset = 0): Promise<void> {
  const client = getApi()
  if (typeof client.searchLogbook !== 'function') return
  const seq = ++searchSeq
  filters.offset = Math.max(0, offset)
  searchLoading.value = true
  try {
    const res = await client.searchLogbook(buildLogbookSearchRequest(filters, SEARCH_PAGE_LIMIT, filters.offset))
    if (seq === searchSeq) searchResult.value = res
  } catch (err) { if (seq === searchSeq) setErr(err) } finally { if (seq === searchSeq) searchLoading.value = false }
}

async function loadOverview(options: { syncSelection?: boolean; forceSelect?: boolean } = {}): Promise<void> {
  const client = getApi()
  if (typeof client.getLogbookOverview !== 'function') return
  const seq = ++overviewSeq
  overviewLoading.value = true
  try {
    const ov = await client.getLogbookOverview(filters.serverId, activeOverviewDbId.value || filters.databaseId)
    if (seq !== overviewSeq) return
    overview.value = ov
    activeOverviewDbId.value = ov.active_database?.database_id ?? ''
    if (ov.active_database?.server_id && !databasesByServer[ov.active_database.server_id]) {
      await ensureServerDatabasesLoaded(ov.active_database.server_id)
      if (seq !== overviewSeq) return
    }
    if (options.syncSelection && (options.forceSelect || !isDescDirty())) {
      if (ov.active_database) selectOverviewDbNode(ov.active_database)
      else if (filters.serverId) {
        const srv = servers.value.find((s) => s.id === filters.serverId)
        if (srv) selectNode(buildServerNode(srv), false)
      }
    }
  } catch (err) { if (seq === overviewSeq) setErr(err) } finally { if (seq === overviewSeq) overviewLoading.value = false }
}

function clearSearchDebounce(): void {
  if (searchDebounceTimer !== null) { clearTimeout(searchDebounceTimer); searchDebounceTimer = null }
}

function scheduleDebouncedSearch(): void {
  clearSearchDebounce()
  searchDebounceTimer = setTimeout(() => {
    searchDebounceTimer = null
    if (activeMode.value === 'overview') {
      if (!hasActiveSemanticFilters(filters)) return
      activeMode.value = 'search'
    }
    if (activeMode.value === 'search') void runSearch(0)
  }, SEARCH_DEBOUNCE_MS)
}

function applyImmediateFilter(mutate: () => void): void {
  mutate()
  clearSearchDebounce()
  if (activeMode.value === 'overview') activeMode.value = 'search'
  if (activeMode.value === 'search') void runSearch(0)
}

function handleUpdateServerId(nextServerId: string): void {
  filters.serverId = nextServerId
  filters.databaseId = ''
  activeOverviewDbId.value = ''
  filters.offset = 0
  if (activeMode.value === 'overview') void loadOverview({ syncSelection: true })
  else if (activeMode.value === 'search') void runSearch(0)
}

function handleUpdateDatabaseId(nextDbId: string): void {
  if (nextDbId === filters.databaseId) return
  filters.databaseId = nextDbId
  activeOverviewDbId.value = nextDbId
  filters.offset = 0
  if (activeMode.value === 'overview') void loadOverview({ syncSelection: true })
  else if (activeMode.value === 'search') void runSearch(0)
  else if (nextDbId) {
    const dbSummary = overview.value?.databases.find((d) => d.database_id === nextDbId)
    if (dbSummary) { expandedServers[dbSummary.server_id] = true; void ensureServerDatabasesLoaded(dbSummary.server_id) }
  }
}

function handleUpdateKinds(nextKinds: string[]): void {
  const clean = nextKinds.filter(Boolean)
  if (filters.kinds.length === clean.length && filters.kinds.every((k, i) => k === clean[i])) return
  applyImmediateFilter(() => { filters.kinds = clean })
}
function handleUpdateOnlyDocumented(next: boolean): void { applyImmediateFilter(() => { applyOnlyDocumentedToggle(filters, next) }) }
function handleUpdateDocStatus(nextStatus: string): void {
  const normalized = nextStatus || 'all'
  applyImmediateFilter(() => { filters.docStatus = normalized; filters.onlyDocumented = normalized === 'documented' })
}

function resetAllFilters(): void {
  clearSearchDebounce()
  Object.assign(filters, createDefaultLogbookFilters())
  if (activeMode.value === 'search') void runSearch(0)
  else if (activeMode.value === 'overview') void loadOverview({ syncSelection: false })
}

async function switchMode(mode: HubMode): Promise<void> {
  clearSearchDebounce()
  activeMode.value = mode
  if (mode === 'overview') { await loadOverview({ syncSelection: false }); return }
  if (mode === 'search') { await runSearch(filters.offset); return }
  const focusSrvId = selectedNode.value?.serverId || filters.serverId || servers.value[0]?.id || ''
  if (focusSrvId) {
    expandedServers[focusSrvId] = true
    if (!databasesByServer[focusSrvId]) await ensureServerDatabasesLoaded(focusSrvId)
  }
}

async function toggleServer(id: string): Promise<void> {
  expandedServers[id] = !expandedServers[id]
  if (expandedServers[id] && !databasesByServer[id]) await ensureServerDatabasesLoaded(id)
}
async function toggleDb(id: string): Promise<void> {
  expandedDbs[id] = !expandedDbs[id]
  if (expandedDbs[id] && !catalogByDb[id]) await ensureDatabaseCatalogLoaded(id)
}
async function toggleObject(id: string): Promise<void> {
  expandedObjs[id] = !expandedObjs[id]
  if (expandedObjs[id] && !columnsByObj[id]) await ensureObjectDetailLoaded(id)
}

async function handleSelectNode(node: LogbookNodeSelection): Promise<void> {
  const seq = ++detailSeq
  selectNode(node, false)
  if (node.serverId && !databasesByServer[node.serverId]) {
    await ensureServerDatabasesLoaded(node.serverId)
    if (seq !== detailSeq) return
  }
  if (node.kind === 'server' && node.serverId) expandedServers[node.serverId] = true
  else if (node.kind === 'database') {
    // Selecting a database shows its inspector sheet without auto-expanding its child catalog;
    // expansion is controlled explicitly by the tree chevron toggle, double-click, or "Open in tree".
  } else if (node.kind === 'object' && node.objectId) {
    expandedObjs[node.objectId] = true
    await ensureObjectDetailLoaded(node.objectId)
  } else if (node.kind === 'column' && node.objectId && !columnsByObj[node.objectId]) {
    await ensureObjectDetailLoaded(node.objectId)
  } else if (node.kind === 'routine' && node.routineId && !node.routineDefinition) {
    await ensureRoutineDetailLoaded(node.routineId, seq)
  }
}

async function selectObjectColumnFromList(col: ColumnRecord): Promise<void> {
  const cur = selectedNode.value
  if (!cur || cur.kind !== 'object' || !cur.serverId || !cur.databaseId || !cur.objectId) return
  const srv = servers.value.find((s) => s.id === cur.serverId)
  const db = (databasesByServer[cur.serverId] ?? []).find((d) => d.id === cur.databaseId)
  const obj = (catalogByDb[cur.databaseId]?.objects ?? []).find((o) => o.id === cur.objectId)
  await handleSelectNode(buildColumnSelectionFromObject(cur, col.name, srv, db, obj))
}

async function handleOverviewViewUndocumented(payload: { databaseId: string; kinds: string[]; docStatus: string }): Promise<void> {
  clearSearchDebounce()
  resetFiltersForUndocumented(filters, payload, overview.value)
  activeOverviewDbId.value = payload.databaseId
  activeMode.value = 'search'
  await runSearch(0)
}

async function handleSearchSelectHit(hit: LogbookSearchHit): Promise<void> {
  if (hit.kind !== 'saved_query') {
    const node = buildSelectionFromSearchHit(hit)
    if (node) await handleSelectNode(node)
    return
  }
  const seq = ++detailSeq
  const cached = overview.value?.active_database?.saved_queries.find((q) => q.id === hit.saved_query_id)
  if (cached) { applySelectedSavedQuery(cached); return }
  const fallback = buildFallbackSavedQueryFromHit(hit)
  const client = getApi()
  if (typeof client.listSavedQueries === 'function') {
    try {
      const list = await client.listSavedQueries(hit.server_id, hit.database_id, '', '', false, '')
      if (seq !== detailSeq) return
      applySelectedSavedQuery((list ?? []).find((q) => q.id === fallback.id) ?? fallback)
      return
    } catch { if (seq !== detailSeq) return }
  }
  applySelectedSavedQuery(fallback)
}

async function openNodeInTree(node: LogbookNodeSelection): Promise<void> {
  clearSearchDebounce()
  clearIncompatibleTreeFilters(filters, node, annotations.value, dependencies.value, bookmarks.value)
  await handleSelectNode(node)
  if (node.serverId) expandedServers[node.serverId] = true
  if (node.databaseId) {
    expandedDbs[node.databaseId] = true
    if (!catalogByDb[node.databaseId]) await ensureDatabaseCatalogLoaded(node.databaseId)
  }
  if ((node.kind === 'object' || node.kind === 'column') && node.objectId) {
    expandedObjs[node.objectId] = true
    if (!columnsByObj[node.objectId]) await ensureObjectDetailLoaded(node.objectId)
  }
  activeMode.value = 'tree'
}

async function handleOverviewExploreInTree(databaseId: string): Promise<void> {
  const summary = overview.value?.databases.find((d) => d.database_id === databaseId)
  if (summary) {
    const srv = servers.value.find((s) => s.id === summary.server_id)
    if (srv) {
      await ensureServerDatabasesLoaded(srv.id)
      const db = (databasesByServer[srv.id] ?? []).find((d) => d.id === databaseId)
      if (db) { await openNodeInTree(buildDatabaseNode(srv, db)); return }
    }
    expandedServers[summary.server_id] = true
  }
  expandedDbs[databaseId] = true
  await ensureDatabaseCatalogLoaded(databaseId)
  activeMode.value = 'tree'
}

function handleSelectOverviewDatabase(dbId: string): void {
  syncScopeFiltersForDb(filters, dbId, overview.value?.databases.find((d) => d.database_id === dbId)?.server_id)
  const cur = overview.value?.active_database
  if (dbId === activeOverviewDbId.value && cur?.database_id === dbId) {
    const same = selectedNode.value?.kind === 'database' && selectedNode.value.canonicalKey.toLowerCase() === cur.canonical_key.toLowerCase()
    if (!same && !isDescDirty()) selectOverviewDbNode(cur)
    return
  }
  activeOverviewDbId.value = dbId; void loadOverview({ syncSelection: true })
}

async function handleInspectorViewInDb(node: LogbookNodeSelection): Promise<void> {
  if (!node.databaseId) return
  clearSearchDebounce()
  syncScopeFiltersForDb(filters, node.databaseId, node.serverId)
  activeOverviewDbId.value = node.databaseId
  activeMode.value = 'overview'
  await loadOverview({ syncSelection: false })
}

async function selectCatalogTarget(params: {
  kind: string; serverId: string; databaseId?: string; databaseName?: string; objectId?: string;
  routineId?: string; columnName?: string; parsed?: ReturnType<typeof parseAnnotationKey>; preserveObjectFks?: boolean
}): Promise<void> {
  const srv = servers.value.find((s) => s.id === params.serverId)
  if (!srv) return
  expandedServers[srv.id] = true
  await ensureServerDatabasesLoaded(srv.id)
  if (params.kind === 'server' || (!params.databaseId && !params.databaseName)) { selectNode(buildServerNode(srv), false); return }
  const db = (databasesByServer[srv.id] ?? []).find((d) =>
    params.databaseId ? d.id === params.databaseId : d.name.toLowerCase() === (params.databaseName || '').toLowerCase()
  )
  if (!db) { selectNode(buildServerNode(srv), false); return }
  activeOverviewDbId.value = db.id
  if (activeMode.value === 'overview' && overview.value?.active_database?.database_id !== db.id) void loadOverview({ syncSelection: false })
  expandedDbs[db.id] = true
  await ensureDatabaseCatalogLoaded(db.id)
  const cat = catalogByDb[db.id]
  if (params.kind === 'routine') {
    const rt = (cat?.routines ?? []).find((r) =>
      params.routineId ? r.id === params.routineId : params.parsed ? matchesParsedTarget({ server_id: srv.id, database_name: db.name, schema_name: r.schema_name, name: r.name }, params.parsed) : false
    )
    selectNode(rt ? buildRoutineNode(srv, db, rt) : buildDatabaseNode(srv, db), false)
    return
  }
  if (params.kind === 'database' || (!params.objectId && !params.parsed)) { selectNode(buildDatabaseNode(srv, db), false); return }
  const obj = (cat?.objects ?? []).find((o) =>
    params.objectId ? o.id === params.objectId : params.parsed ? matchesParsedTarget({ server_id: srv.id, database_name: db.name, schema_name: o.schema_name, name: o.name }, params.parsed) : false
  )
  if (!obj) { selectNode(buildDatabaseNode(srv, db), false); return }
  expandedObjs[obj.id] = true
  await ensureObjectDetailLoaded(obj.id)
  if (params.kind === 'column' && params.columnName) { selectNode(buildColumnNode(srv, db, obj, params.columnName), false); return }
  selectNode(buildObjectNode(srv, db, obj, params.preserveObjectFks && selectedNode.value?.objectId === obj.id ? selectedNode.value.foreignKeys : undefined), false)
}

async function navigateToCanonicalTarget(kind: string, key: string): Promise<void> {
  const parsed = parseAnnotationKey(kind, key)
  if (parsed) await selectCatalogTarget({ kind: kind.toLowerCase(), serverId: parsed.serverId, databaseName: parsed.databaseName, columnName: parsed.columnName, parsed })
}

function isIntentSameAsSelected(intent: LogbookTargetIntent): boolean {
  const cur = selectedNode.value
  if (!cur || cur.kind !== intent.kind) return false
  if (cur.serverId !== intent.serverId) return false
  if (intent.kind === 'server') return true
  if (intent.databaseId && cur.databaseId && cur.databaseId !== intent.databaseId) return false
  if (intent.kind === 'database') return Boolean(intent.databaseId && cur.databaseId === intent.databaseId)
  if (intent.kind === 'routine') return Boolean(intent.routineId && cur.routineId === intent.routineId)
  if (intent.kind === 'object') return Boolean(intent.objectId && cur.objectId === intent.objectId)
  if (intent.kind === 'column') {
    return Boolean(
      intent.objectId && cur.objectId === intent.objectId &&
      intent.columnName && cur.columnName?.toLowerCase() === intent.columnName.toLowerCase()
    )
  }
  return false
}

async function applyPendingTargetIfPresent(): Promise<void> {
  const intent = appStore.consumePendingLogbookTarget()
  if (!intent) return
  if (isDescDirty() && !isIntentSameAsSelected(intent)) {
    guardDirtySelection(null, async () => {
      await selectCatalogTarget({ ...intent, preserveObjectFks: true })
      await applyPendingTargetIfPresent()
    })
    return
  }
  await selectCatalogTarget({ ...intent, preserveObjectFks: true })
  await applyPendingTargetIfPresent()
}

async function refreshAfterMutation(): Promise<void> {
  const tasks: Promise<void>[] = [loadOverview({ syncSelection: false })]
  if (activeMode.value === 'search') tasks.push(runSearch(filters.offset))
  await Promise.all(tasks)
}

async function loadApplicationsAndLinks(): Promise<void> {
  const client = getApi()
  try {
    const [appsList, linksList] = await Promise.all([
      typeof client.listApplications === 'function' ? client.listApplications({}) : Promise.resolve([]),
      typeof client.listAllApplicationAssetLinks === 'function' ? client.listAllApplicationAssetLinks() : Promise.resolve([]),
    ])
    applications.value = appsList ?? []
    assetAppLinks.value = linksList ?? []
    loadedAppsVersion = appStore.applicationsVersion
  } catch {
    // Non-fatal when mocks omit application endpoints
  }
}

async function handleAppsChanged(): Promise<void> {
  appStore.bumpApplicationsVersion()
  await loadApplicationsAndLinks()
  await refreshAfterMutation()
}

async function migrateLegacyAppLabels(): Promise<void> {
  const client = getApi()
  if (migratingLegacyApps.value || typeof client.migrateBookmarkAppLabelsToApplications !== 'function') return
  migratingLegacyApps.value = true
  error.value = null
  let res: Awaited<ReturnType<NonNullable<typeof client.migrateBookmarkAppLabelsToApplications>>> | null = null
  try {
    res = await client.migrateBookmarkAppLabelsToApplications()
  } catch (err) {
    setErr(err)
  } finally {
    try {
      if (typeof client.listCatalogBookmarks === 'function') {
        bookmarks.value = (await client.listCatalogBookmarks('', '', '', false, '')) ?? []
      }
      appStore.bumpApplicationsVersion()
      await loadApplicationsAndLinks()
      await refreshAfterMutation()
    } catch {
      // Keep primary error if reload also fails
    }
    if (res) {
      if (res.skipped_bookmarks > 0) {
        const details = (res.skipped_details ?? []).join(', ') || '—'
        notice.value = t('logbook.legacyMigratePartial', {
          linked: res.linked_assets,
          apps: res.created_apps,
          cleaned: res.cleaned_bookmarks,
          skipped: res.skipped_bookmarks,
          details,
        })
      } else {
        notice.value = t('logbook.legacyMigrateSuccess', {
          linked: res.linked_assets,
          apps: res.created_apps,
          cleaned: res.cleaned_bookmarks,
        })
      }
    }
    migratingLegacyApps.value = false
  }
}

async function loadAll(preserveUnsaved = false): Promise<void> {
  const seq = ++loadSeq, ovSeq = ++overviewSeq, targetVer = serversStore.catalogVersion
  inFlightCatalogVersion = targetVer; loading.value = true; overviewLoading.value = true; error.value = null
  try {
    const client = getApi()
    const fetchOv = () => typeof client.getLogbookOverview === 'function'
      ? client.getLogbookOverview(filters.serverId, activeOverviewDbId.value || filters.databaseId)
      : Promise.resolve({ databases: [], active_database: null } as LogbookOverview)
    const [srvList, annList, depList, bmList, initialOv] = await Promise.all([
      api.listServers(), api.listAnnotations('', ''), api.listCatalogDependencies(''),
      typeof client.listCatalogBookmarks === 'function' ? client.listCatalogBookmarks('', '', '', false, '') : Promise.resolve([]),
      fetchOv(),
    ])
    void loadApplicationsAndLinks()
    if (seq !== loadSeq) return
    servers.value = srvList ?? []; annotations.value = annList ?? []; dependencies.value = depList ?? []; bookmarks.value = bmList ?? []
    let ov = initialOv
    const pruned = pruneStaleScopeFilters(filters, activeOverviewDbId.value, servers.value, ovSeq === overviewSeq ? ov.databases : null)
    activeOverviewDbId.value = pruned.activeDbId
    if (ovSeq === overviewSeq && pruned.cleared && ov.databases.length > 0 && !ov.active_database) {
      ov = await fetchOv()
      if (seq !== loadSeq) return
    }
    if (ovSeq === overviewSeq) { overview.value = ov; activeOverviewDbId.value = ov.active_database?.database_id ?? '' }
    const activeOv = ovSeq === overviewSeq ? ov.active_database : null
    if (activeOv?.server_id && !databasesByServer[activeOv.server_id]) expandedServers[activeOv.server_id] = true
    for (const srv of servers.value) if (expandedServers[srv.id] || databasesByServer[srv.id]) await ensureServerDatabasesLoaded(srv.id)
    for (const dbId of Object.keys(expandedDbs)) if (expandedDbs[dbId]) await ensureDatabaseCatalogLoaded(dbId)
    for (const objId of Object.keys(expandedObjs)) if (expandedObjs[objId]) await ensureObjectDetailLoaded(objId)
    if (seq !== loadSeq) return

    if (selectedNode.value) selectNode(selectedNode.value, preserveUnsaved)
    else if (!selectedSavedQuery.value) {
      if (activeOv) selectOverviewDbNode(activeOv)
      else if (servers.value[0]) {
        expandedServers[servers.value[0].id] = true
        if (!databasesByServer[servers.value[0].id]) await ensureServerDatabasesLoaded(servers.value[0].id)
        selectNode(buildServerNode(servers.value[0]), false)
      }
    }
    loadedCatalogVersion = targetVer
    await applyPendingTargetIfPresent()
    if (activeMode.value === 'search') await runSearch(filters.offset)
  } catch (err) {
    if (seq === loadSeq) setErr(err)
  } finally {
    if (seq === loadSeq) { loading.value = false; inFlightCatalogVersion = null }
    if (ovSeq === overviewSeq) overviewLoading.value = false
  }
}

function handleWindowKeydown(evt: KeyboardEvent): void {
  if (!isViewActive.value) return
  if ((evt.ctrlKey || evt.metaKey) && !evt.altKey && !evt.shiftKey && evt.key.toLowerCase() === 'k') {
    evt.preventDefault(); searchBarRef.value?.focusInput(); return
  }
  if (evt.key === '/' && !evt.ctrlKey && !evt.metaKey && !evt.altKey &&
    !isEditableKeyboardTarget(evt.target) && !isEditableKeyboardTarget(document.activeElement)) {
    evt.preventDefault(); searchBarRef.value?.focusInput()
  }
}

function setKeydownListening(enabled: boolean): void {
  if (typeof window === 'undefined' || keydownAttached === enabled) return
  if (enabled) window.addEventListener('keydown', handleWindowKeydown)
  else window.removeEventListener('keydown', handleWindowKeydown)
  keydownAttached = enabled
}

function handleBeforeUnload(evt: BeforeUnloadEvent): void {
  if (!isDescDirty()) return
  evt.preventDefault()
  evt.returnValue = ''
}

function handleUnsavedGuard(proceed: () => void | Promise<void>): boolean {
  if (savingDesc.value && activeSavePromise) {
    waitForSaveOrPrompt(proceed, true)
    return true
  }
  if (!isDescDirty()) return false
  appStore.setActiveTab('logbook')
  pendingDirtyAction.value = proceed
  return true
}

watch(() => Boolean(pendingDirtyAction.value), (open) => {
  appStore.setUnsavedPromptActive(open)
}, { immediate: true })
watch(() => isDescDirty() || savingDesc.value, (dirty) => {
  appStore.setUnsavedState('logbook', dirty)
}, { immediate: true })

function reloadIfCatalogStale(ver = serversStore.catalogVersion): boolean {
  if (ver === loadedCatalogVersion) return false
  if (!loading.value || inFlightCatalogVersion !== ver) void loadAll(true)
  return true
}
onMounted(() => {
  setKeydownListening(true)
  if (typeof window !== 'undefined') window.addEventListener('beforeunload', handleBeforeUnload)
  appStore.registerUnsavedGuard('logbook', handleUnsavedGuard)
  void loadAll(false)
})
onActivated(() => {
  isViewActive.value = true
  setKeydownListening(true)
  if (!reloadIfCatalogStale() && !loading.value) {
    if (appStore.applicationsVersion !== loadedAppsVersion) void loadApplicationsAndLinks()
    void applyPendingTargetIfPresent()
  }
})
onDeactivated(() => { isViewActive.value = false; clearSearchDebounce(); setKeydownListening(false) })
onUnmounted(() => {
  clearSearchDebounce()
  setKeydownListening(false)
  if (typeof window !== 'undefined') window.removeEventListener('beforeunload', handleBeforeUnload)
  appStore.setUnsavedPromptActive(false)
  appStore.setUnsavedState('logbook', false)
  appStore.unregisterUnsavedGuard('logbook')
})
watch(() => serversStore.catalogVersion, (ver) => { if (isViewActive.value) reloadIfCatalogStale(ver) })
watch(() => appStore.pendingLogbookTarget, (target) => {
  if (target && isViewActive.value && !loading.value && serversStore.catalogVersion === loadedCatalogVersion) void applyPendingTargetIfPresent()
})

async function runMutation(busyFlag: Ref<boolean>, action: () => Promise<string>): Promise<void> {
  busyFlag.value = true; error.value = null
  try { notice.value = await action(); await refreshAfterMutation() } catch (err) { setErr(err) } finally { busyFlag.value = false }
}

function handleBookmarkSaved(rec: CatalogBookmarkRecord): void {
  bookmarks.value = [rec, ...bookmarks.value.filter((b) => !(b.target_kind.toLowerCase() === rec.target_kind.toLowerCase() && b.target_id.toLowerCase() === rec.target_id.toLowerCase()))]
  void refreshAfterMutation()
}
function handleBookmarkDeleted(targetKind: string, targetId: string): void {
  bookmarks.value = bookmarks.value.filter((b) => !(b.target_kind.toLowerCase() === targetKind.toLowerCase() && b.target_id.toLowerCase() === targetId.toLowerCase()))
  void refreshAfterMutation()
}

async function upsertHumanNote(kind: string, key: string, notes: string): Promise<AnnotationRecord> {
  const saved = await api.upsertAnnotation({ target_kind: kind, target_key: key, notes: notes.trim(), source: 'human' })
  annotations.value = [saved, ...annotations.value.filter((a) => !(a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() && a.target_key.toLowerCase() === saved.target_key.toLowerCase() && a.source !== 'ai_draft'))]
  void serversStore.refreshNotes()
  return saved
}

async function saveDescription(): Promise<void> {
  const cur = selectedNode.value
  if (!cur || savingDesc.value) return
  const targetKind = cur.kind
  const targetKey = cur.canonicalKey
  const draftToSave = descDraft.value
  await trackSave(runMutation(savingDesc, async () => {
    const saved = await upsertHumanNote(targetKind, targetKey, draftToSave)
    if (isSameSelection(targetKind, targetKey)) {
      savedDescText.value = saved.notes
      descDraft.value = saved.notes
      descSaved.value = true
    }
    return t('logbook.descSavedNotice')
  }))
}

// Inline column notes: no banner and no busy flag, so several columns can be saved back to back.
async function saveColumnDescription(payload: { target_key: string; notes: string }): Promise<void> {
  error.value = null
  try { await upsertHumanNote('column', payload.target_key, payload.notes); void refreshAfterMutation() } catch (err) { setErr(err) }
}

async function acceptDraft(draft: AnnotationRecord): Promise<void> {
  await trackSave(runMutation(savingDesc, async () => {
    const saved = await api.upsertAnnotation({ target_kind: draft.target_kind, target_key: draft.target_key, notes: draft.notes, source: 'human' })
    await api.deleteAnnotation(draft.id)
    annotations.value = [saved, ...annotations.value.filter((a) => a.id !== draft.id && a.id !== saved.id)]
    if (isSameSelection(draft.target_kind, draft.target_key)) {
      savedDescText.value = saved.notes
      descDraft.value = saved.notes
    }
    void serversStore.refreshNotes()
    return t('logbook.draftAcceptedNotice')
  }))
}

async function discardDraft(draft: AnnotationRecord): Promise<void> {
  await runMutation(savingDesc, async () => {
    await api.deleteAnnotation(draft.id)
    annotations.value = annotations.value.filter((a) => a.id !== draft.id)
    return t('logbook.draftDiscardedNotice')
  })
}

async function handleAddDependency(payload: { target_kind: string; target_key: string; notes: string }): Promise<void> {
  const cur = selectedNode.value
  if (!cur) return
  await runMutation(savingDep, async () => {
    const saved = await api.upsertCatalogDependency({ source_kind: cur.kind, source_key: cur.canonicalKey, ...payload })
    dependencies.value = [saved, ...dependencies.value.filter((d) => d.id !== saved.id)]
    return t('logbook.depSavedNotice')
  })
}

async function confirmDeleteDependency(): Promise<void> {
  const target = deleteDepTarget.value
  if (!target) return
  await runMutation(deletingDep, async () => {
    await api.deleteCatalogDependency(target.id)
    dependencies.value = dependencies.value.filter((d) => d.id !== target.id)
    deleteDepTarget.value = null
    return t('logbook.depDeletedNotice')
  })
}

async function confirmDeleteMissingDatabase(): Promise<void> {
  const target = deleteDbTarget.value
  if (!target || deletingDb.value) return
  deletingDb.value = true
  error.value = null
  try {
    await api.deleteDatabase(target.id)
    deleteDbTarget.value = null
    if (selectedNode.value?.databaseId === target.id) {
      selectedNode.value = null
      descDraft.value = ''
      savedDescText.value = ''
    }
    serversStore.bumpCatalogVersion()
    await loadAll(false)
    notice.value = t('logbook.deleteMissingDbNotice', { name: target.name })
  } catch (err) {
    setErr(err)
  } finally {
    deletingDb.value = false
  }
}
</script>

<template>
  <section class="flex flex-col gap-3 lg:h-[calc(100vh-4rem)] lg:min-h-[600px]">
    <header>
      <div class="flex items-center gap-2">
        <BookOpen class="h-5 w-5 text-tejon-emerald-dark" aria-hidden="true" />
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('logbook.title') }}</h2>
      </div>
      <p class="mt-0.5 text-xs text-slate-600">{{ t('logbook.subtitle') }}</p>
    </header>

    <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">{{ error }}</p>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs font-medium text-emerald-900">{{ notice }}</p>

    <div
      v-if="legacyAppLabelCount > 0 && !legacyBannerDismissed"
      data-testid="logbook-legacy-app-migrate-banner"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-indigo-200 bg-indigo-50/80 px-3 py-2 text-xs text-indigo-950"
    >
      <div class="flex items-center gap-2">
        <AppWindow class="h-4 w-4 shrink-0 text-indigo-600" aria-hidden="true" />
        <span>{{ t('logbook.legacyMigrateBanner', { count: legacyAppLabelCount }) }}</span>
      </div>
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          data-testid="logbook-legacy-app-migrate-btn"
          :disabled="migratingLegacyApps"
          class="rounded-md bg-tejon-navy px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          @click="migrateLegacyAppLabels"
        >
          {{ migratingLegacyApps ? t('logbook.legacyMigratingBtn') : t('logbook.legacyMigrateBtn') }}
        </button>
        <button
          type="button"
          :aria-label="t('common.close')"
          class="rounded p-1 text-indigo-700 hover:bg-indigo-100"
          @click="legacyBannerDismissed = true"
        >
          <X class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>

    <LogbookSearchBar
      ref="searchBarRef"
      :query="filters.query"
      :server-id="filters.serverId"
      :database-id="filters.databaseId"
      :kind="filterKindSingle"
      :kinds="filters.kinds"
      :marker="filters.marker"
      :only-documented="filters.onlyDocumented"
      :doc-status="filters.docStatus"
      :has-dependencies="filters.hasDependencies"
      :schema-name="filters.schemaName"
      :data-type="filters.dataType"
      :match-in="filters.matchIn"
      :sort-by="filters.sortBy"
      :servers="servers"
      :databases="overview?.databases ?? []"
      :available-schemas="availableSchemas"
      @update:query="filters.query = $event; if (activeMode !== 'tree') scheduleDebouncedSearch()"
      @update:server-id="handleUpdateServerId"
      @update:database-id="handleUpdateDatabaseId"
      @update:kind="handleUpdateKinds($event ? [$event] : [])"
      @update:kinds="handleUpdateKinds"
      @update:marker="applyImmediateFilter(() => { filters.marker = $event || 'all' })"
      @update:only-documented="handleUpdateOnlyDocumented"
      @update:doc-status="handleUpdateDocStatus"
      @update:has-dependencies="applyImmediateFilter(() => { filters.hasDependencies = $event })"
      @update:schema-name="applyImmediateFilter(() => { filters.schemaName = $event })"
      @update:data-type="filters.dataType = $event; if (activeMode !== 'tree') scheduleDebouncedSearch()"
      @update:match-in="applyImmediateFilter(() => { filters.matchIn = [...$event] })"
      @update:sort-by="applyImmediateFilter(() => { filters.sortBy = $event || 'relevance' })"
      @submit="clearSearchDebounce(); activeMode = 'search'; void runSearch(0)"
      @reset-filters="resetAllFilters"
    />

    <div
      data-testid="logbook-split-grid"
      class="grid grid-cols-1 gap-4 lg:min-h-[440px] lg:flex-1 lg:grid-cols-12 lg:grid-rows-[minmax(0,1fr)]"
    >
      <div
        data-testid="logbook-left-pane"
        class="flex flex-col gap-3 lg:col-span-7 lg:h-full lg:min-h-0 lg:min-w-0"
      >
        <div
          role="tablist"
          :aria-label="t('logbook.modeSwitcherAria')"
          class="flex shrink-0 flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-sm"
        >
          <button
            v-for="m in ([['overview', 'logbook.modeOverview'], ['search', 'logbook.modeSearch'], ['tree', 'logbook.modeTree']] as const)"
            :key="m[0]"
            type="button"
            role="tab"
            :data-testid="`logbook-mode-${m[0]}`"
            :aria-selected="activeMode === m[0]"
            class="flex-1 rounded-lg px-3 py-1.5 text-center font-semibold transition"
            :class="activeMode === m[0] ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
            @click="switchMode(m[0])"
          >{{ t(m[1]) }}</button>
        </div>

        <div class="flex min-h-0 flex-1 flex-col">
          <LogbookDatabaseOverview
            v-if="activeMode === 'overview'"
            :overview="overview"
            :server-id="filters.serverId"
            :loading="overviewLoading"
            :selected-key="selectedCompoundKey"
            :bookmarks="bookmarks"
            :asset-app-links="assetAppLinks"
            @select-database="guardDirtySelection(null, () => handleSelectOverviewDatabase($event))"
            @select-database-node="guardDirtySelection({ kind: 'database', key: $event.canonical_key }, () => selectOverviewDbNode($event))"
            @explore-in-tree="guardDirtySelection(null, () => handleOverviewExploreInTree($event))"
            @view-undocumented="handleOverviewViewUndocumented"
            @select-object="(obj, db) => { const n = buildObjectNodeFromOverview(obj, db); guardDirtySelection({ kind: n.kind, key: n.canonicalKey }, () => handleSelectNode(n)) }"
            @select-column="(col, obj, db) => { const n = buildColumnNodeFromOverview(col, obj, db); guardDirtySelection({ kind: n.kind, key: n.canonicalKey }, () => handleSelectNode(n)) }"
            @select-routine="(rt, db) => { const n = buildRoutineNodeFromOverview(rt, db); guardDirtySelection({ kind: n.kind, key: n.canonicalKey }, () => handleSelectNode(n)) }"
            @select-saved-query="guardDirtySelection(null, () => applySelectedSavedQuery($event))"
            @navigate-key="guardDirtySelection({ kind: $event.kind, key: $event.key }, () => navigateToCanonicalTarget($event.kind, $event.key))"
          />
          <LogbookSearchResults
            v-else-if="activeMode === 'search'"
            :result="searchResult"
            :loading="searchLoading"
            :active-kind="filterKindSingle"
            :selected-key="selectedCompoundKey"
            :limit="SEARCH_PAGE_LIMIT"
            :offset="filters.offset"
            @select-hit="guardDirtySelection({ kind: $event.kind, key: $event.canonical_key }, () => handleSearchSelectHit($event))"
            @open-in-tree="(hit) => { const n = buildSelectionFromSearchHit(hit); if (n) guardDirtySelection({ kind: n.kind, key: n.canonicalKey }, () => openNodeInTree(n)) }"
            @select-kind-facet="applyImmediateFilter(() => { filters.kinds = $event ? [$event] : [] })"
            @page-change="runSearch($event)"
          />
          <LogbookTreePanel
            v-else
            :servers="treeServers"
            :databases-by-server="treeDatabasesByServer"
            :catalog-by-db="catalogByDb"
            :columns-by-obj="columnsByObj"
            :annotations="annotations"
            :dependencies="dependencies"
            :bookmarks="bookmarks"
            :asset-app-links="assetAppLinks"
            :activity-by-db-id="activityByDbId"
            :expanded-servers="expandedServers"
            :expanded-dbs="expandedDbs"
            :expanded-objs="expandedObjs"
            :loading-dbs="loadingDbs"
            :loading-objs="loadingObjs"
            :selected-key="selectedCompoundKey"
            :loading="loading"
            :hide-local-filters="true"
            :external-filters="treeExternalFilters"
            @select="guardDirtySelection({ kind: $event.kind, key: $event.canonicalKey }, () => handleSelectNode($event))"
            @toggle-server="toggleServer"
            @toggle-db="toggleDb"
            @toggle-object="toggleObject"
          />
        </div>
      </div>

      <div
        data-testid="logbook-right-pane"
        class="flex flex-col lg:col-span-5 lg:h-full lg:min-h-0 lg:min-w-0"
      >
        <LogbookInspectorPanel
          :selected="selectedNode"
          :selected-saved-query="selectedSavedQuery"
          :servers="servers"
          :databases-by-server="databasesByServer"
          :annotations="annotations"
          :dependencies="dependencies"
          :bookmarks="bookmarks"
          :applications="applications"
          :asset-app-links="assetAppLinks"
          :selected-column-record="selectedColumnRecord"
          :selected-object-record="selectedObjectRecord"
          :selected-db-activity="selectedDbActivity"
          :selected-object-columns="selectedObjectColumns"
          :loading-object-columns="Boolean(selectedNode?.objectId && loadingObjs[selectedNode.objectId])"
          :desc-draft="descDraft"
          :desc-saved="descSaved"
          :saving-desc="savingDesc"
          :saving-dep="savingDep"
          :active-tab="inspectorTab"
          @update:desc-draft="descDraft = $event; descSaved = false"
          @update:active-tab="inspectorTab = $event"
          @save-desc="saveDescription"
          @save-column-desc="saveColumnDescription"
          @accept-draft="acceptDraft"
          @discard-draft="discardDraft"
          @add-dep="handleAddDependency"
          @request-delete-dep="deleteDepTarget = $event"
          @request-delete-db="deleteDbTarget = $event"
          @select-column="guardDirtySelection(null, () => selectObjectColumnFromList($event))"
          @bookmark-saved="handleBookmarkSaved"
          @bookmark-deleted="handleBookmarkDeleted"
          @apps-changed="handleAppsChanged"
          @view-in-db="handleInspectorViewInDb"
          @view-in-tree="guardDirtySelection({ kind: $event.kind, key: $event.canonicalKey }, () => openNodeInTree($event))"
          @go-to-source="guardDirtySelection({ kind: $event.source_kind, key: $event.source_key }, () => navigateToCanonicalTarget($event.source_kind, $event.source_key))"
        />
      </div>
    </div>

    <div
      v-if="pendingDirtyAction"
      ref="unsavedModalRef"
      role="dialog"
      aria-modal="true"
      data-testid="logbook-unsaved-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-md space-y-3 rounded-xl border border-slate-200 bg-white p-5 text-xs shadow-xl">
        <h3 class="text-sm font-bold text-tejon-navy">{{ t('logbook.unsavedTitle') }}</h3>
        <p class="text-slate-600">
          {{ t('logbook.unsavedMessage', { label: selectedNode?.label || '' }) }}
        </p>
        <div class="flex flex-wrap justify-end gap-2 pt-2">
          <button
            type="button"
            data-testid="logbook-unsaved-cancel-btn"
            :disabled="savingDesc"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="handleUnsavedCancel"
          >
            {{ t('logbook.unsavedCancel') }}
          </button>
          <button
            type="button"
            data-testid="logbook-unsaved-discard-btn"
            :disabled="savingDesc"
            class="rounded-lg border border-amber-300 bg-amber-50 px-3 py-1.5 font-semibold text-amber-900 hover:bg-amber-100 disabled:opacity-50"
            @click="handleUnsavedDiscardAndContinue"
          >
            {{ t('logbook.unsavedDiscard') }}
          </button>
          <button
            type="button"
            data-testid="logbook-unsaved-save-btn"
            :disabled="savingDesc"
            class="rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            @click="handleUnsavedSaveAndContinue"
          >
            {{ t('logbook.unsavedSaveAndContinue') }}
          </button>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="Boolean(deleteDbTarget)"
      :title="t('logbook.deleteMissingDbTitle')"
      :message="deleteDbTarget ? t('logbook.deleteMissingDbBody', { name: deleteDbTarget.name }) : ''"
      :confirm-label="t('logbook.deleteMissingDbConfirm')"
      :loading="deletingDb"
      :error="error"
      variant="danger"
      test-id="logbook-delete-db-modal"
      confirm-test-id="confirm-delete-db-btn"
      cancel-test-id="cancel-delete-db-btn"
      @confirm="confirmDeleteMissingDatabase"
      @cancel="deleteDbTarget = null; error = null"
    />

    <ConfirmDialog
      :open="Boolean(deleteDepTarget)"
      :title="t('logbook.deleteDepTitle')"
      :message="deleteDepTarget ? t('logbook.deleteDepBody', { target: formatDependencyTargetLabel(deleteDepTarget, servers) }) : ''"
      :confirm-label="t('logbook.deleteDepConfirmBtn')"
      :loading="deletingDep"
      :error="error"
      variant="danger"
      test-id="logbook-delete-dep-modal"
      confirm-test-id="confirm-delete-dep-btn"
      cancel-test-id="cancel-delete-dep-btn"
      @confirm="confirmDeleteDependency"
      @cancel="deleteDepTarget = null; error = null"
    />
  </section>
</template>
