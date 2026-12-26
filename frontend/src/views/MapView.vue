<script setup lang="ts">
import { VueFlow, type Edge, type Node } from '@vue-flow/core'
import { computed, nextTick, onActivated, onDeactivated, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { Database, GitFork, Layers, RefreshCw, Server, SlidersHorizontal } from 'lucide-vue-next'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ManualLinkModal, { type ServerOption } from '../components/ManualLinkModal.vue'
import MapCanvasToolbar from '../components/MapCanvasToolbar.vue'
import MapCascadeView from '../components/MapCascadeView.vue'
import MapContextMenu from '../components/MapContextMenu.vue'
import MapErImpactBoard from '../components/MapErImpactBoard.vue'
import MapErRelationsTable from '../components/MapErRelationsTable.vue'
import MapFilterBar from '../components/MapFilterBar.vue'
import MapInspectorCard from '../components/MapInspectorCard.vue'
import MapNavBar from '../components/MapNavBar.vue'
import MapNodeCard from '../components/MapNodeCard.vue'
import MapQuickPeekModal, { type QuickPeekTarget } from '../components/MapQuickPeekModal.vue'
import { useErFocus } from '../composables/useErFocus'
import { useMapContextMenu } from '../composables/useMapContextMenu'
import { useI18n } from '../i18n'
import { useAppStore, type ExplorerTargetIntent, type MapCascadeIntent } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  capErDiagram,
  collectFkColumnsByTable,
  computeErScope,
  type ErCardDensity,
  type ErLayoutMode,
  type ErViewMode,
} from '../utils/erViews'
import {
  applyGraphFocusStyles,
  extractServerDatabases,
  filterGraphForView,
  layoutGraphWithDagre,
  type FlowEdgeData,
  type FlowNodeData,
  type LayoutDirection,
} from '../utils/graphLayout'
import { exportDiagramImage } from '../utils/mapImageExport'
import {
  api,
  getApi,
  type AssetApplicationLink,
  type BindManualLinkRequest,
  type CatalogBookmarkRecord,
  type DBObjectRecord,
  type EngineKind,
  type ForeignKeyRecord,
  type GraphEdge,
  type GraphFilter,
  type GraphNode,
  type GraphPayload,
} from '../types/api'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const mapMode = ref<'architecture' | 'cascade'>('architecture')
const cascadeIntent = ref<MapCascadeIntent | null>(null)
const level = ref<1 | 2 | 3>(1)
const focusId = ref('')
const focusLabel = ref('')
const selectedObjectIds = ref<string[]>([])
const selectedObjectLabels = ref<Record<string, string>>({})

const filter = reactive<GraphFilter>({
  engines: [],
  provenances: [],
  show_session_bridges: false,
  show_unmapped_nodes: false,
})

const payload = ref<GraphPayload>({ level: 1, nodes: [], edges: [] })
const flowNodes = shallowRef<Node[]>([])
const flowEdges = shallowRef<Edge[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const direction = ref<LayoutDirection>('LR')
const erViewMode = ref<ErViewMode>('diagram')
const erLayoutMode = ref<ErLayoutMode>('hierarchy')
const erCardDensity = ref<ErCardDensity>('standard')
const showPrincipals = ref(false)
const hideSystemPrincipals = ref(true)
const hideIsolatedNodes = ref(false)
// Remembered so the canvas keeps the extra room between sessions.
const FILTERS_HIDDEN_KEY = 'tejonmap.map.filtersHidden'
const showGlobalFilters = ref(window.localStorage.getItem(FILTERS_HIDDEN_KEY) !== '1')
watch(showGlobalFilters, (shown) => window.localStorage.setItem(FILTERS_HIDDEN_KEY, shown ? '0' : '1'))
const selectedNode = ref<GraphNode | null>(null)
const selectedEdge = ref<GraphEdge | null>(null)
const dbCatalogObjects = ref<DBObjectRecord[]>([])
const dbCatalogForeignKeys = ref<ForeignKeyRecord[]>([])

interface FlowViewportApi {
  fitView?: (opts?: { padding?: number; maxZoom?: number; duration?: number }) => Promise<boolean> | void
  zoomIn?: () => Promise<boolean> | void
  zoomOut?: () => Promise<boolean> | void
  setCenter?: (x: number, y: number, opts?: { zoom?: number; duration?: number }) => Promise<boolean> | void
}

const flowInstance = ref<FlowViewportApi | null>(null)
const manualModalOpen = ref(false)
const manualModalNode = ref<GraphNode | null>(null)
const manualSaving = ref(false)
const manualError = ref<string | null>(null)
const deleteLinkTargetId = ref<string | null>(null)
const deletingLink = ref(false)
const deleteLinkError = ref<string | null>(null)
const knownServers = ref<ServerOption[]>([])
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const assetAppLinks = ref<AssetApplicationLink[]>([])
const quickPeekOpen = ref(false)
const quickPeekTarget = ref<QuickPeekTarget | null>(null)
const exportingImage = ref(false)

let loadSeq = 0
let catalogSeq = 0
let dbMetaSeq = 0
let pendingFitView = false
let fitTimer: ReturnType<typeof setTimeout> | null = null
const isViewActive = ref(true)
let loadedCatalogVersion = 0
let loadedAppsVersion = 0

function callViewport(fn: (() => Promise<boolean> | void) | undefined): void {
  try {
    void fn?.()
  } catch {
    // Ignore viewport calls when canvas size is unavailable (e.g. jsdom)
  }
}

const onPaneReady = (instance: FlowViewportApi) => {
  flowInstance.value = instance
  if (pendingFitView) {
    pendingFitView = false
    safeFitView()
  }
}

function safeFitView(): void {
  const inst = flowInstance.value
  if (!inst) return
  if (flowNodes.value.length === 1) {
    const only = flowNodes.value[0]
    if (only && typeof inst.setCenter === 'function') {
      callViewport(() =>
        inst.setCenter?.(only.position.x + 116, only.position.y + 42, { zoom: 1, duration: 150 })
      )
      return
    }
    callViewport(() => inst.fitView?.({ padding: 0.35, maxZoom: 1, duration: 150 }))
    return
  }
  callViewport(() => inst.fitView?.({ padding: 0.2, maxZoom: 1.15, duration: 150 }))
}

function onNodesInitialized(): void {
  if (!pendingFitView) return
  pendingFitView = false
  if (fitTimer !== null) {
    clearTimeout(fitTimer)
    fitTimer = null
  }
  safeFitView()
}

function scheduleFitView(): void {
  pendingFitView = true
  if (fitTimer !== null) {
    clearTimeout(fitTimer)
    fitTimer = null
  }
  void nextTick(() => {
    if (typeof requestAnimationFrame === 'function') {
      requestAnimationFrame(() => safeFitView())
    } else {
      safeFitView()
    }
    fitTimer = setTimeout(() => {
      fitTimer = null
      if (pendingFitView) {
        pendingFitView = false
        safeFitView()
      }
    }, 80)
  })
}

const safeZoomIn = () => callViewport(() => flowInstance.value?.zoomIn?.())
const safeZoomOut = () => callViewport(() => flowInstance.value?.zoomOut?.())

const activeDbMeta = computed(() => {
  if (!focusId.value) return null
  for (const srv of knownServers.value) {
    const db = srv.databases.find((d) => d.id === focusId.value)
    if (db) return { id: db.id, name: db.name, serverLabel: srv.label, serverId: srv.id }
  }
  return { id: focusId.value, name: focusLabel.value || focusId.value, serverLabel: '', serverId: '' }
})

const activeServerLabel = computed(() => activeDbMeta.value?.serverLabel ?? '')
const activeDbName = computed(() => focusLabel.value || activeDbMeta.value?.name || '')

const nodeLabelsById = computed<Record<string, string>>(() =>
  Object.fromEntries(payload.value.nodes.map((n) => [n.id, n.label]))
)

const filteredView = computed(() =>
  filterGraphForView(payload.value, {
    level: level.value,
    showPrincipals: showPrincipals.value,
    hideSystemPrincipals: hideSystemPrincipals.value,
    hideIsolatedNodes: hideIsolatedNodes.value,
  })
)

const availableUnmappedCount = computed(() =>
  level.value === 1 ? (payload.value.available_unmapped_count ?? 0) : 0
)
const availableSessionBridgeCount = computed(() =>
  level.value === 1 ? (payload.value.available_session_bridge_count ?? 0) : 0
)
const availableIsolatedCount = computed(() => filteredView.value.availableIsolatedCount)

const level2TableNodes = computed(() =>
  filteredView.value.payload.nodes.filter((n) => {
    const kind = (n.type || '').toLowerCase()
    return kind === 'table' || kind === 'view' || kind === 'foreign_table' || kind === 'synonym' || Boolean(n.data?.object_id)
  })
)

const fkColumnsByTable = computed<Record<string, string[]>>(() =>
  level.value === 3 ? collectFkColumnsByTable(filteredView.value.payload.edges) : {}
)

const effectiveNodeDirection = computed<LayoutDirection>(() =>
  level.value === 3 && erLayoutMode.value !== 'hierarchy' ? 'LR' : direction.value
)

// What level 3 shows versus the whole selected database, so a partial view is never mistaken for "no FK".
const erScope = computed(() =>
  level.value === 3 && focusId.value && dbCatalogObjects.value.length > 0
    ? computeErScope(
        dbCatalogObjects.value,
        dbCatalogForeignKeys.value,
        filteredView.value.payload.nodes,
        filteredView.value.payload.edges
      )
    : null
)

const erScopeText = computed(() => {
  const sc = erScope.value
  if (!sc) return ''
  const params = { tables: sc.totalTables, fks: sc.totalFks, shownTables: sc.shownTables, shownFks: sc.shownFks }
  if (sc.state === 'no_fk') return `${t('map.erNoFkInDatabase')} ${t('map.erScopeNoFkTables', params)}`
  return t(sc.state === 'complete' ? 'map.erScopeComplete' : 'map.erScopePartial', params)
})

// Only the diagram is capped; the Relaciones FK and Impacto tabs keep every table and relation.
const diagramPayload = computed<GraphPayload>(() => {
  const view = filteredView.value.payload
  return view.level === 3
    ? { ...view, ...capErDiagram(view.nodes, view.edges, selectedObjectIds.value) }
    : view
})

// shortcut: loads every table with its columns from the backend; fine for a few thousand tables, build the payload from the catalog if this gets slow.
function showWholeDatabase(): void {
  hideIsolatedNodes.value = false
  selectedObjectIds.value = dbCatalogObjects.value.filter((o) => !o.parent_object_id).map((o) => o.id)
  void loadGraph()
}

function applyLayout(refit = false): void {
  const laidOut = layoutGraphWithDagre(diagramPayload.value, {
    direction: direction.value,
    selectedNodeId: selectedNode.value?.id ?? null,
    collapseParallelEdges: true,
    erLayoutMode: erLayoutMode.value,
    erCardDensity: erCardDensity.value,
  })
  flowNodes.value = laidOut.nodes
  flowEdges.value = laidOut.edges
  if (refit) scheduleFitView()
}

function applyFocusOnly(): void {
  const styled = applyGraphFocusStyles(flowNodes.value, flowEdges.value, selectedNode.value?.id ?? null)
  flowNodes.value = styled.nodes
  flowEdges.value = styled.edges
}

watch([showPrincipals, hideSystemPrincipals, hideIsolatedNodes, direction, erLayoutMode, erCardDensity], () => {
  if (!loading.value) applyLayout(true)
})

watch(erViewMode, (mode) => {
  if (mode === 'diagram' && !loading.value) {
    scheduleFitView()
  }
})

watch(selectedNode, () => {
  if (!loading.value) applyFocusOnly()
})

async function loadDatabaseCatalog(dbId: string): Promise<void> {
  const seq = ++catalogSeq
  if (!dbId || typeof api.listDatabaseCatalog !== 'function') {
    dbCatalogObjects.value = []
    dbCatalogForeignKeys.value = []
    return
  }
  try {
    const catalog = await api.listDatabaseCatalog(dbId)
    if (seq !== catalogSeq) return
    dbCatalogObjects.value = catalog.objects ?? []
    dbCatalogForeignKeys.value = catalog.foreign_keys ?? []
    const labelMap: Record<string, string> = {}
    for (const obj of dbCatalogObjects.value) {
      labelMap[obj.id] = obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name
    }
    if (Object.keys(labelMap).length > 0) {
      selectedObjectLabels.value = { ...labelMap, ...selectedObjectLabels.value }
    }
  } catch {
    if (seq === catalogSeq) {
      dbCatalogObjects.value = []
      dbCatalogForeignKeys.value = []
    }
  }
}

watch([level, focusId], ([lvl, fId]) => {
  if (lvl >= 2 && fId) {
    void loadDatabaseCatalog(fId)
  } else {
    catalogSeq++
    dbCatalogObjects.value = []
    dbCatalogForeignKeys.value = []
  }
})

function captureServerOptions(graphPayload: GraphPayload, force = false): void {
  if (graphPayload.level !== 1 || (!force && filter.engines.length > 0 && knownServers.value.length > 0)) return
  knownServers.value = graphPayload.nodes
    .filter((n) => n.type === 'server')
    .map((n) => ({
      id: n.id,
      label: n.label,
      databases: extractServerDatabases(n).map((d) => ({ id: d.id, name: d.name })),
    }))
}

async function reloadOnCatalogChange(): Promise<void> {
  if (level.value >= 2) {
    try {
      const top = await api.getGraph(1, '', [], {
        engines: [],
        provenances: [],
        show_session_bridges: false,
        show_unmapped_nodes: false,
      })
      captureServerOptions(top, true)
      if (focusId.value) {
        const dbStillExists = knownServers.value.some((s) =>
          s.databases.some((d) => d.id === focusId.value)
        )
        if (!dbStillExists) {
          goLevel1()
          return
        }
      }
    } catch {
      // Fall through to normal loadGraph if level-1 refresh fails
    }
    if (focusId.value) {
      void loadDatabaseCatalog(focusId.value)
    }
  }
  await loadGraph()
}

async function loadGraph(): Promise<void> {
  const seq = ++loadSeq
  loading.value = true
  error.value = null
  try {
    const next = await api.getGraph(
      level.value,
      focusId.value,
      level.value === 3 ? [...selectedObjectIds.value] : [],
      {
        engines: [...filter.engines],
        provenances: [...filter.provenances],
        show_session_bridges: filter.show_session_bridges,
        show_unmapped_nodes: filter.show_unmapped_nodes,
      }
    )
    if (seq !== loadSeq) return
    payload.value = next
    captureServerOptions(next)
    if (next.level === 3 && next.nodes.length > 0) {
      const updates: Record<string, string> = {}
      for (const n of next.nodes) {
        if (selectedObjectIds.value.includes(n.id) && n.label) updates[n.id] = n.label
      }
      if (Object.keys(updates).length > 0) {
        selectedObjectLabels.value = { ...selectedObjectLabels.value, ...updates }
      }
    }
    applyLayout(true)
  } catch (err) {
    if (seq === loadSeq) error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

function openCascadeMode(intent?: MapCascadeIntent): void {
  closeContextMenu()
  if (intent) {
    cascadeIntent.value = { ...intent }
  }
  mapMode.value = 'cascade'
}

function openCascadeForObject(objectId: string, label: string, databaseId: string, databaseName: string): void {
  openCascadeMode({
    rootKind: 'object',
    rootId: objectId,
    rootLabel: label,
    databaseId,
    databaseName,
    direction: 'downstream',
    writesOnly: true,
  })
}

function handleOpenExplorerFromCascade(intent: ExplorerTargetIntent): void {
  appStore.openInExplorer(intent)
}

function applyPendingMapCascade(): void {
  const intent = appStore.consumePendingMapCascade()
  if (intent) {
    openCascadeMode(intent)
  }
}

async function loadDbMetadata(): Promise<void> {
  const seq = ++dbMetaSeq
  const client = getApi()
  const bmPromise =
    typeof client.listCatalogBookmarks === 'function'
      ? client.listCatalogBookmarks('', '', '', false, '').catch(() => [])
      : Promise.resolve<CatalogBookmarkRecord[]>([])
  const appPromise =
    typeof client.listAllApplicationAssetLinks === 'function'
      ? client.listAllApplicationAssetLinks().catch(() => [])
      : Promise.resolve<AssetApplicationLink[]>([])
  const [bms, links] = await Promise.all([bmPromise, appPromise])
  if (seq !== dbMetaSeq) return
  bookmarks.value = bms ?? []
  assetAppLinks.value = links ?? []
}

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  loadedAppsVersion = appStore.applicationsVersion
  void loadGraph()
  void loadDbMetadata()
  applyPendingMapCascade()
})

onActivated(() => {
  isViewActive.value = true
  if (serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    void reloadOnCatalogChange()
  }
  loadedAppsVersion = appStore.applicationsVersion
  void loadDbMetadata()
  applyPendingMapCascade()
})

watch(
  () => appStore.pendingMapCascade,
  (intent) => {
    if (isViewActive.value && intent) {
      applyPendingMapCascade()
    }
  }
)

onDeactivated(() => {
  isViewActive.value = false
  closeContextMenu()
})

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      void reloadOnCatalogChange()
      void loadDbMetadata()
    }
  }
)

watch(
  () => appStore.applicationsVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedAppsVersion) {
      loadedAppsVersion = ver
      void loadDbMetadata()
    }
  }
)

const mapNotice = ref<string | null>(null)
let mapNoticeTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  if (mapNoticeTimer !== null) {
    clearTimeout(mapNoticeTimer)
    mapNoticeTimer = null
  }
  if (fitTimer !== null) {
    clearTimeout(fitTimer)
    fitTimer = null
  }
})

function showMapNotice(text: string, durationMs = 2200): void {
  mapNotice.value = text
  if (mapNoticeTimer !== null) clearTimeout(mapNoticeTimer)
  mapNoticeTimer = setTimeout(() => {
    mapNotice.value = null
    mapNoticeTimer = null
  }, durationMs)
}

function handleNodeSelect(node: GraphNode): void {
  selectedEdge.value = null
  selectedNode.value = node
  if (node.type === 'unmapped') openManualLinkModal(node)
}

const onVueFlowNodeClick = (evt: { node: Node }) => {
  const gNode = (evt.node?.data as FlowNodeData | undefined)?.node
  if (gNode) handleNodeSelect(gNode)
}

function selectGraphEdge(gEdge: GraphEdge): void {
  selectedNode.value = null
  selectedEdge.value = gEdge
}

const onVueFlowEdgeClick = (evt: { edge: Edge }) => {
  const gEdge = (evt.edge?.data as FlowEdgeData | undefined)?.edge
  if (gEdge) selectGraphEdge(gEdge)
}

function openManualLinkModal(node: GraphNode): void {
  manualModalNode.value = node
  manualError.value = null
  manualModalOpen.value = true
}

async function handleSaveManualLink(req: BindManualLinkRequest): Promise<void> {
  manualSaving.value = true
  manualError.value = null
  try {
    await api.bindManualLink(req)
    manualModalOpen.value = false
    selectedNode.value = null
    await loadGraph()
  } catch (err) {
    manualError.value = err instanceof Error ? err.message : String(err)
  } finally {
    manualSaving.value = false
  }
}

function requestDeleteManualLink(manualLinkId: string): void {
  deleteLinkError.value = null
  deleteLinkTargetId.value = manualLinkId
}

function cancelDeleteManualLink(): void {
  if (deletingLink.value) return
  deleteLinkTargetId.value = null
  deleteLinkError.value = null
}

async function confirmDeleteManualLink(): Promise<void> {
  const manualLinkId = deleteLinkTargetId.value
  if (!manualLinkId) return
  deletingLink.value = true
  deleteLinkError.value = null
  error.value = null
  try {
    await api.deleteManualLink(manualLinkId)
    deleteLinkTargetId.value = null
    selectedEdge.value = null
    await loadGraph()
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    deleteLinkError.value = msg
    error.value = msg
  } finally {
    deletingLink.value = false
  }
}

function toggleEngineFilter(engine: EngineKind): void {
  filter.engines = filter.engines.includes(engine)
    ? filter.engines.filter((e) => e !== engine)
    : [...filter.engines, engine]
  void loadGraph()
}

function toggleProvenanceFilter(prov: string): void {
  filter.provenances = filter.provenances.includes(prov)
    ? filter.provenances.filter((p) => p !== prov)
    : [...filter.provenances, prov]
  void loadGraph()
}

function onVueFlowPaneClick(): void {
  closeContextMenu()
  selectedNode.value = null
  selectedEdge.value = null
}

function focusAndCenterNode(node: GraphNode): void {
  handleNodeSelect(node)
  const laidOutNode = flowNodes.value.find((fn) => fn.id === node.id)
  if (laidOutNode) {
    callViewport(() => flowInstance.value?.setCenter?.(laidOutNode.position.x + 110, laidOutNode.position.y + 40, { zoom: 1, duration: 200 }))
  }
}

function findDbName(dbId: string): string {
  for (const srv of knownServers.value) {
    const found = srv.databases.find((d) => d.id === dbId)
    if (found) return found.name
  }
  return ''
}

function goLevel1(): void {
  closeContextMenu()
  level.value = 1
  direction.value = 'LR'
  focusId.value = ''
  focusLabel.value = ''
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function drillToDatabase(dbId: string, dbName?: string): void {
  if (!dbId) return
  closeContextMenu()
  level.value = 2
  direction.value = 'LR'
  focusId.value = dbId
  focusLabel.value = dbName || findDbName(dbId) || dbId
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function handleNavSelectDb(dbId: string, dbName: string): void {
  if (!dbId) return
  if (level.value === 3) {
    closeContextMenu()
    focusId.value = dbId
    focusLabel.value = dbName || findDbName(dbId) || dbId
    if (selectedObjectIds.value.length > 0) void loadGraph()
    return
  }
  drillToDatabase(dbId, dbName)
}

function handleNavClearDb(): void {
  if (level.value !== 3) return
  focusId.value = ''
  focusLabel.value = ''
  void loadGraph()
}

const {
  erSearchQuery,
  erSearchHits,
  searchERObjects,
  addERFocusObject,
  addERFocusObjectsBatch,
  toggleERObject,
  removeERFocusObject,
  clearERFocusObjects,
  drillToER,
  addVisibleERToBasket,
} = useErFocus({
  level,
  focusId,
  focusLabel,
  selectedNode,
  selectedEdge,
  selectedObjectIds,
  selectedObjectLabels,
  payload,
  direction,
  findDbName,
  loadGraph,
  closeContextMenu: () => closeContextMenu(),
  onError: (msg) => {
    error.value = msg
  },
  onAddErBasket: (ids, labelMap) => {
    basket.addObjects(ids, labelMap)
    showMapNotice(t('map.basketAddedNotice', { label: `${ids.length}`, count: basket.totalCount }))
  },
})

function handleAddErBatch(items: Array<{ id: string; database_id: string; label: string }>): void {
  const added = addERFocusObjectsBatch(items)
  if (added > 0) {
    showMapNotice(t('map.erQuickBatchAddedNotice', { count: added }))
  }
}

function handleAddErFocusFromNode(node: GraphNode): void {
  const objId = typeof node.data?.object_id === 'string' && node.data.object_id ? node.data.object_id : node.id
  const dbId = typeof node.data?.database_id === 'string' ? node.data.database_id : focusId.value
  addERFocusObjectsBatch([{ id: objId, database_id: dbId, label: node.label }])
}

function switchToLevel(target: 1 | 2 | 3): void {
  mapMode.value = 'architecture'
  closeContextMenu()
  if (target === 1) {
    goLevel1()
    return
  }
  if (target === 2) {
    if (!focusId.value) {
      const first = knownServers.value.find((s) => s.databases.length > 0)?.databases[0]
      if (first) {
        focusId.value = first.id
        focusLabel.value = first.name
      }
    }
    level.value = 2
    direction.value = 'LR'
    selectedNode.value = null
    selectedEdge.value = null
    void loadGraph()
    return
  }
  if (level.value === 1) {
    focusId.value = ''
    focusLabel.value = ''
  }
  level.value = 3
  direction.value = 'TB'
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function addBasketItem(kind: 'server' | 'database' | 'object' | 'routine' | 'link', id: string, label: string): void {
  const map = label ? { [id]: label } : undefined
  if (kind === 'server') basket.addServers([id], map)
  else if (kind === 'database') basket.addDatabases([id], map)
  else if (kind === 'object') basket.addObjects([id], map)
  else if (kind === 'routine') basket.addRoutines([id], map)
  else basket.addLinks([id], map)
  showMapNotice(t('map.basketAddedNotice', { label: label || id, count: basket.totalCount }))
}

async function copyToClipboard(text: string): Promise<void> {
  if (!text) return
  try {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(text)
    error.value = null
    showMapNotice(t('map.copiedNotice', { label: text }))
  } catch {
    error.value = t('common.clipboardCopyFailed')
  }
}

function openQuickPeekForGraphNode(node: GraphNode): void {
  const routineId = typeof node.data?.routine_id === 'string' ? node.data.routine_id : ''
  const objectId = typeof node.data?.object_id === 'string' ? node.data.object_id : ''
  const dbId =
    (typeof node.data?.database_id === 'string' && node.data.database_id) ||
    (typeof node.data?.resolved_database_id === 'string' && node.data.resolved_database_id) ||
    focusId.value ||
    ''
  const dbName =
    (typeof node.data?.database_name === 'string' && node.data.database_name) ||
    (dbId ? findDbName(dbId) : '') ||
    activeDbName.value ||
    ''
  const srvId =
    (typeof node.data?.server_id === 'string' && node.data.server_id) ||
    knownServers.value.find((s) => s.databases.some((d) => d.id === dbId))?.id ||
    activeDbMeta.value?.serverId ||
    ''

  if (routineId) {
    quickPeekTarget.value = {
      kind: 'routine',
      id: routineId,
      label: node.label,
      serverId: srvId,
      databaseId: dbId,
      databaseName: dbName,
    }
    quickPeekOpen.value = true
    return
  }

  const targetObjId = objectId || node.id
  if (!targetObjId) return
  quickPeekTarget.value = {
    kind: 'object',
    id: targetObjId,
    label: node.label,
    serverId: srvId,
    databaseId: dbId,
    databaseName: dbName,
  }
  quickPeekOpen.value = true
}

function handleQuickPeekExplorer(target: QuickPeekTarget): void {
  quickPeekOpen.value = false
  appStore.openInExplorer({
    kind: target.kind,
    id: target.id,
    serverId: target.serverId || '',
    databaseId: target.databaseId || '',
    databaseName: target.databaseName || '',
  })
}

function handleQuickPeekBasket(target: QuickPeekTarget): void {
  addBasketItem(target.kind === 'routine' ? 'routine' : 'object', target.id, target.label)
}

async function exportMapImage(format: 'png' | 'svg'): Promise<void> {
  if (flowNodes.value.length === 0 || exportingImage.value) return
  exportingImage.value = true
  error.value = null
  try {
    const levelTag = `L${level.value}`
    const title = activeDbName.value
      ? `${t('map.title')} · ${t(`map.level${level.value}Btn`)} · ${activeDbName.value}`
      : `${t('map.title')} · ${t(`map.level${level.value}Btn`)}`
    const filenameBase = `tejonmap-${levelTag}-${activeDbName.value || 'architecture'}`
    const res = await exportDiagramImage({
      format,
      filenameBase,
      title,
      subtitle: activeServerLabel.value || undefined,
      labels: {
        rootBadge: t('cascade.rootBadge'),
        dbPrefix: t('map.exportDbPrefix'),
        databasesCount: (count) => t('map.exportDatabasesCount', { count }),
        moreColumns: (count) => t('map.exportMoreColumns', { count }),
      },
      nodes: flowNodes.value,
      edges: flowEdges.value,
      direction: effectiveNodeDirection.value,
      legendItems: [
        { label: t('map.provenance.catalog'), color: '#475569' },
        { label: t('map.provenance.code'), color: '#059669' },
        { label: t('map.provenance.session'), color: '#0284c7', dashed: true },
        { label: t('map.provenance.manual'), color: '#d97706' },
      ],
    })
    if (res.path) {
      if (res.lowReadability) {
        showMapNotice(t('map.exportPngLowResWarning', { path: res.path }), 6000)
      } else {
        showMapNotice(t('map.exportedImageNotice', { path: res.path }))
      }
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    exportingImage.value = false
  }
}

const {
  ctxMenu,
  closeContextMenu,
  openNodeContextMenuAt,
  openNodeContextMenuFromButton,
  onVueFlowEdgeContextMenu,
  onVueFlowPaneContextMenu,
} = useMapContextMenu({
  t,
  level,
  direction,
  selectedNode,
  selectedObjectIds,
  knownServers,
  bookmarks,
  assetAppLinks,
  nodeLabelsById,
  findDbName,
  drillToDatabase,
  drillToER,
  onQuickPeek: openQuickPeekForGraphNode,
  openCascadeForObject,
  removeERFocusObject,
  goLevel1,
  switchToLevel,
  focusAndCenterNode,
  clearFocus: onVueFlowPaneClick,
  openManualLinkModal,
  selectGraphEdge,
  requestDeleteManualLink,
  addBasketItem,
  copyToClipboard,
  fitView: safeFitView,
  refreshGraph: () => void loadGraph(),
})

function handleNodeDblClick(event: MouseEvent, node: GraphNode): void {
  const kind = (node.type || '').toLowerCase()
  if (kind === 'server') {
    const dbs = extractServerDatabases(node)
    const onlyDb = dbs[0]
    if (dbs.length === 1 && onlyDb) drillToDatabase(onlyDb.id, onlyDb.name)
    else if (dbs.length > 1) openNodeContextMenuAt(event.clientX, event.clientY, node)
    return
  }
  if (kind === 'database') { switchToLevel(3); return }
  if (kind === 'unmapped') { openManualLinkModal(node); return }
  if (Boolean(node.data?.object_id) || kind === 'table' || kind === 'view' || kind === 'foreign_table' || kind === 'synonym') {
    const objId = typeof node.data?.object_id === 'string' && node.data.object_id ? node.data.object_id : node.id
    drillToER(objId, node.label)
  }
}
</script>

<template>
  <section class="flex h-[calc(100vh-4rem)] flex-col gap-2">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-[14rem] flex-1">
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('map.title') }}</h2>
        <p class="truncate text-xs text-slate-600" :title="t('map.subtitle')">{{ t('map.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-for="lv in ([1, 2, 3] as const)"
          :key="lv"
          type="button"
          :data-testid="`level-btn-${lv}`"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="mapMode === 'architecture' && level === lv ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(lv)"
        >
          <Server v-if="lv === 1" class="h-3.5 w-3.5" />
          <Database v-else-if="lv === 2" class="h-3.5 w-3.5" />
          <Layers v-else class="h-3.5 w-3.5" />
          {{ t(`map.level${lv}Btn`) }}
        </button>
        <button
          type="button"
          data-testid="level-btn-cascade"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="mapMode === 'cascade' ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="openCascadeMode()"
        >
          <GitFork class="h-3.5 w-3.5" />
          {{ t('map.cascadeBtn') }}
        </button>
        <button
          v-if="mapMode === 'architecture'"
          type="button"
          data-testid="map-toggle-filters-btn"
          :aria-pressed="showGlobalFilters"
          class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-xs font-medium"
          :class="showGlobalFilters ? 'border-tejon-navy bg-slate-100 text-tejon-navy' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="showGlobalFilters = !showGlobalFilters"
        >
          <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
          {{ t('map.toggleFiltersBtn') }}
          <span
            v-if="!showGlobalFilters && filter.engines.length + filter.provenances.length > 0"
            class="rounded-full bg-tejon-emerald-dark px-1.5 text-[10px] font-bold text-white"
          >
            {{ filter.engines.length + filter.provenances.length }}
          </span>
        </button>
        <button
          v-if="mapMode === 'architecture'"
          type="button"
          data-testid="map-refresh-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="loadGraph"
        >
          <RefreshCw class="h-3.5 w-3.5" />
          {{ t('map.refreshBtn') }}
        </button>
      </div>
    </header>

    <div v-if="mapNotice" data-testid="map-basket-notice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs font-medium text-emerald-900">
      {{ mapNotice }}
    </div>

    <MapCascadeView
      v-if="mapMode === 'cascade'"
      :initial-intent="cascadeIntent"
      @open-explorer="handleOpenExplorerFromCascade"
      @basket-notice="showMapNotice"
    />

    <template v-else>
    <MapNavBar
      :level="level"
      :servers="knownServers"
      :focus-id="focusId"
      :active-server-label="activeServerLabel"
      :active-db-name="activeDbName"
      :selected-object-count="selectedObjectIds.length"
      @go-level1="goLevel1"
      @select-db="handleNavSelectDb"
      @clear-db="handleNavClearDb"
    />

    <MapFilterBar
      v-if="level !== 1 || showGlobalFilters"
      :hide-global-filters="!showGlobalFilters"
      :level="level"
      :filter="filter"
      :show-principals="showPrincipals"
      :hide-system-principals="hideSystemPrincipals"
      :hide-isolated-nodes="hideIsolatedNodes"
      :hidden-principal-count="filteredView.hiddenPrincipalCount"
      :available-unmapped-count="availableUnmappedCount"
      :available-session-bridge-count="availableSessionBridgeCount"
      :available-isolated-count="availableIsolatedCount"
      :has-payload-nodes="payload.nodes.length > 0"
      :er-search-query="erSearchQuery"
      :er-search-hits="erSearchHits"
      :selected-object-ids="selectedObjectIds"
      :selected-object-labels="selectedObjectLabels"
      :db-catalog-objects="dbCatalogObjects"
      :db-catalog-foreign-keys="dbCatalogForeignKeys"
      :active-db-name="activeDbName"
      @toggle-engine="toggleEngineFilter"
      @toggle-provenance="toggleProvenanceFilter"
      @update:show-unmapped="(v) => { filter.show_unmapped_nodes = v; void loadGraph() }"
      @update:show-session="(v) => { filter.show_session_bridges = v; void loadGraph() }"
      @update:show-principals="(v) => { showPrincipals = v }"
      @update:hide-system-principals="(v) => { hideSystemPrincipals = v }"
      @update:hide-isolated-nodes="(v) => { hideIsolatedNodes = v }"
      @update:er-search-query="(v) => { erSearchQuery = v }"
      @search-er="searchERObjects"
      @add-er-hit="addERFocusObject"
      @toggle-er-object="toggleERObject"
      @add-er-batch="handleAddErBatch"
      @remove-er-object="removeERFocusObject"
      @clear-er-objects="clearERFocusObjects"
      @add-er-basket="addVisibleERToBasket"
    />

    <div v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800">
      {{ error }}
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12">
      <div
        class="relative flex min-h-[420px] min-w-0 flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-8 xl:col-span-9"
        @contextmenu.prevent
      >
        <MapCanvasToolbar
          :nodes="filteredView.payload.nodes"
          :direction="direction"
          :has-focus="Boolean(selectedNode)"
          :level="level"
          :er-view-mode="erViewMode"
          :er-layout-mode="erLayoutMode"
          :er-card-density="erCardDensity"
          @toggle-direction="direction = direction === 'LR' ? 'TB' : 'LR'"
          @zoom-in="safeZoomIn"
          @zoom-out="safeZoomOut"
          @fit-view="safeFitView"
          @clear-focus="onVueFlowPaneClick"
          @focus-node="focusAndCenterNode"
          @update:er-view-mode="(v) => { erViewMode = v }"
          @update:er-layout-mode="(v) => { erLayoutMode = v }"
          @update:er-card-density="(v) => { erCardDensity = v }"
          @export-image="exportMapImage"
        />

        <div
          v-if="erScope"
          data-testid="er-scope-status"
          :data-state="erScope.state"
          class="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-slate-200 px-3 py-1.5 text-[11px]"
          :class="erScope.state === 'complete' ? 'bg-emerald-50 text-emerald-900' : 'bg-amber-50 text-amber-900'"
        >
          <span class="font-semibold">{{ erScopeText }}</span>
          <span v-if="erScope.state !== 'no_fk' && erScope.tablesWithoutFk > 0">
            {{ t('map.erScopeIsolated', { count: erScope.tablesWithoutFk }) }}
          </span>
          <button
            v-if="erScope.shownTables < erScope.totalTables"
            type="button"
            data-testid="er-overview-btn"
            class="rounded-md bg-tejon-navy px-2 py-0.5 font-semibold text-white hover:bg-slate-800"
            @click="showWholeDatabase"
          >
            {{ t('map.erOverviewBtn') }}
          </button>
        </div>
        <p
          v-if="level === 3 && erViewMode === 'diagram' && diagramPayload.nodes.length < filteredView.payload.nodes.length"
          data-testid="er-diagram-cap-banner"
          class="border-b border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] font-medium text-amber-900"
        >
          {{ t('map.erDiagramCapBanner', { shown: diagramPayload.nodes.length, total: filteredView.payload.nodes.length }) }}
        </p>

        <div class="relative min-h-0 flex-1">
          <div v-if="loading" class="absolute inset-0 z-10 flex items-center justify-center bg-white/75 text-xs font-medium text-slate-600">
            {{ t('map.loading') }}
          </div>
          <div
            v-else-if="level === 3 && filteredView.payload.nodes.length === 0 && !error"
            class="pointer-events-none absolute inset-0 z-10 flex items-center justify-center px-6 text-center text-xs text-slate-500"
          >
            {{ t('map.erQuickTablesEmpty') }}
          </div>

          <MapErRelationsTable
            v-if="level === 3 && erViewMode === 'relations' && filteredView.payload.nodes.length > 0"
            :nodes="filteredView.payload.nodes"
            :edges="filteredView.payload.edges"
            :selected-object-ids="selectedObjectIds"
            :selected-edge-id="selectedEdge?.id ?? null"
            :database-fk-count="erScope?.totalFks"
            @select-edge="selectGraphEdge"
            @select-node="handleNodeSelect"
            @add-focus-object="handleAddErFocusFromNode"
          />

          <MapErImpactBoard
            v-else-if="level === 3 && erViewMode === 'impact' && filteredView.payload.nodes.length > 0"
            :nodes="filteredView.payload.nodes"
            :edges="filteredView.payload.edges"
            :selected-object-ids="selectedObjectIds"
            :selected-node-id="selectedNode?.id ?? null"
            :database-fk-count="erScope?.totalFks"
            @select-node="handleNodeSelect"
            @add-focus-object="handleAddErFocusFromNode"
            @remove-focus-object="removeERFocusObject"
            @add-object-basket="(id, lbl) => addBasketItem('object', id, lbl)"
          />

          <VueFlow
            v-else
            v-model:nodes="flowNodes"
            v-model:edges="flowEdges"
            :fit-view-on-init="true"
            :min-zoom="0.15"
            :max-zoom="2"
            class="h-full w-full"
            @pane-ready="onPaneReady"
            @nodes-initialized="onNodesInitialized"
            @node-click="onVueFlowNodeClick"
            @edge-click="onVueFlowEdgeClick"
            @pane-click="onVueFlowPaneClick"
            @edge-context-menu="onVueFlowEdgeContextMenu"
            @pane-context-menu="onVueFlowPaneContextMenu"
          >
            <template #node-tejon="{ data }">
              <MapNodeCard
                :node="data.node"
                :level="level"
                :direction="effectiveNodeDirection"
                :er-density="erCardDensity"
                :fk-columns="fkColumnsByTable[data.node.id]"
                :selected="selectedNode?.id === data.node.id"
                :menu-open="ctxMenu.open && ctxMenu.targetNodeId === data.node.id"
                @select="handleNodeSelect"
                @dblclick="handleNodeDblClick"
                @contextmenu="(e, n) => openNodeContextMenuAt(e.clientX, e.clientY, n)"
                @menu-button="openNodeContextMenuFromButton"
              />
            </template>
          </VueFlow>
        </div>
      </div>

      <MapInspectorCard
        class="min-w-0 lg:col-span-4 xl:col-span-3"
        :level="level"
        :nodes-count="filteredView.payload.nodes.length"
        :edges="filteredView.payload.edges"
        :selected-node="selectedNode"
        :selected-edge="selectedEdge"
        :level2-table-nodes="level2TableNodes"
        :node-labels-by-id="nodeLabelsById"
        :db-catalog-objects="dbCatalogObjects"
        :active-context="activeDbMeta"
        :bookmarks="bookmarks"
        :asset-app-links="assetAppLinks"
        @open-manual-link="openManualLinkModal"
        @drill-db="drillToDatabase"
        @drill-er="drillToER"
        @open-cascade="openCascadeForObject"
        @delete-manual-link="requestDeleteManualLink"
        @add-server-basket="(id, lbl) => addBasketItem('server', id, lbl)"
        @add-database-basket="(id, lbl) => addBasketItem('database', id, lbl)"
        @add-object-basket="(id, lbl) => addBasketItem('object', id, lbl)"
        @add-link-basket="(id, lbl) => addBasketItem('link', id, lbl)"
        @select-edge="selectGraphEdge"
      />
    </div>
    </template>

    <MapContextMenu
      :open="ctxMenu.open"
      :x="ctxMenu.x"
      :y="ctxMenu.y"
      :title="ctxMenu.title"
      :subtitle="ctxMenu.subtitle"
      :sections="ctxMenu.sections"
      @close="closeContextMenu"
    />

    <ManualLinkModal
      :open="manualModalOpen"
      :unmapped-node="manualModalNode"
      :servers="knownServers"
      :saving="manualSaving"
      :error="manualError"
      @close="manualModalOpen = false"
      @save="handleSaveManualLink"
    />

    <ConfirmDialog
      :open="Boolean(deleteLinkTargetId)"
      :title="t('map.deleteLinkTitle')"
      :message="t('map.deleteLinkBody')"
      :confirm-label="t('mapMenu.deleteManualLink')"
      :loading="deletingLink"
      :error="deleteLinkError"
      variant="danger"
      test-id="delete-manual-link-modal"
      confirm-test-id="confirm-delete-manual-link-btn"
      cancel-test-id="cancel-delete-manual-link-btn"
      @confirm="confirmDeleteManualLink"
      @cancel="cancelDeleteManualLink"
    />

    <MapQuickPeekModal
      :open="quickPeekOpen"
      :target="quickPeekTarget"
      @close="quickPeekOpen = false"
      @open-explorer="handleQuickPeekExplorer"
      @add-to-basket="handleQuickPeekBasket"
    />
  </section>
</template>
