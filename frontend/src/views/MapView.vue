<script setup lang="ts">
import { VueFlow, type Edge, type EdgeMouseEvent, type Node } from '@vue-flow/core'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import { Database, Layers, RefreshCw, Server } from 'lucide-vue-next'
import ManualLinkModal, { type ServerOption } from '../components/ManualLinkModal.vue'
import MapCanvasToolbar from '../components/MapCanvasToolbar.vue'
import MapContextMenu, { type ContextMenuSection } from '../components/MapContextMenu.vue'
import MapFilterBar from '../components/MapFilterBar.vue'
import MapInspectorCard from '../components/MapInspectorCard.vue'
import MapNavBar from '../components/MapNavBar.vue'
import MapNodeCard from '../components/MapNodeCard.vue'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  extractServerDatabases,
  filterGraphForView,
  layoutGraphWithDagre,
  type FlowEdgeData,
  type FlowNodeData,
  type LayoutDirection,
} from '../utils/graphLayout'
import {
  buildEdgeContextMenuSections,
  buildNodeContextMenuSections,
  buildPaneContextMenuSections,
} from '../utils/mapContextActions'
import {
  api,
  type BindManualLinkRequest,
  type DBObjectRecord,
  type EngineKind,
  type GraphEdge,
  type GraphFilter,
  type GraphNode,
  type GraphPayload,
  type SearchObjectHit,
} from '../types/api'

const basket = useContextBasketStore()
const { t } = useI18n()

const level = ref<1 | 2 | 3>(1)
const focusId = ref('')
const focusLabel = ref('')
const selectedObjectIds = ref<string[]>([])
const selectedObjectLabels = ref<Record<string, string>>({})

const filter = reactive<GraphFilter>({
  engines: [],
  provenances: [],
  show_session_bridges: false,
  show_unmapped_nodes: true,
})

const payload = ref<GraphPayload>({ level: 1, nodes: [], edges: [] })
const flowNodes = shallowRef<Node[]>([])
const flowEdges = shallowRef<Edge[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const direction = ref<LayoutDirection>('LR')
const showPrincipals = ref(false)
const hideSystemPrincipals = ref(true)
const hideIsolatedNodes = ref(false)
const selectedNode = ref<GraphNode | null>(null)
const selectedEdge = ref<GraphEdge | null>(null)
const dbCatalogObjects = ref<DBObjectRecord[]>([])

interface FlowViewportApi {
  fitView?: (opts?: { padding?: number; duration?: number }) => Promise<boolean> | void
  zoomIn?: () => Promise<boolean> | void
  zoomOut?: () => Promise<boolean> | void
  setCenter?: (x: number, y: number, opts?: { zoom?: number; duration?: number }) => Promise<boolean> | void
}

const flowInstance = ref<FlowViewportApi | null>(null)
const manualModalOpen = ref(false)
const manualModalNode = ref<GraphNode | null>(null)
const manualSaving = ref(false)
const manualError = ref<string | null>(null)
const knownServers = ref<ServerOption[]>([])
const erSearchQuery = ref('')
const erSearchHits = ref<SearchObjectHit[]>([])

let loadSeq = 0
let erSearchSeq = 0
let catalogSeq = 0

function callViewport(fn: (() => Promise<boolean> | void) | undefined): void {
  try {
    void fn?.()
  } catch {
    // Ignore viewport calls when canvas size is unavailable (e.g. jsdom)
  }
}

const onPaneReady = (instance: FlowViewportApi) => { flowInstance.value = instance }
const safeFitView = () => callViewport(() => flowInstance.value?.fitView?.({ padding: 0.16, duration: 150 }))
const safeZoomIn = () => callViewport(() => flowInstance.value?.zoomIn?.())
const safeZoomOut = () => callViewport(() => flowInstance.value?.zoomOut?.())

const activeDbMeta = computed(() => {
  if (!focusId.value) return null
  for (const srv of knownServers.value) {
    const db = srv.databases.find((d) => d.id === focusId.value)
    if (db) return { id: db.id, name: db.name, serverLabel: srv.label }
  }
  return { id: focusId.value, name: focusLabel.value || focusId.value, serverLabel: '' }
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

const level2TableNodes = computed(() =>
  filteredView.value.payload.nodes.filter((n) => {
    const kind = (n.type || '').toLowerCase()
    return kind === 'table' || kind === 'view' || kind === 'foreign_table' || kind === 'synonym' || Boolean(n.data?.object_id)
  })
)

function applyLayout(refit = false): void {
  const laidOut = layoutGraphWithDagre(filteredView.value.payload, {
    direction: direction.value,
    selectedNodeId: selectedNode.value?.id ?? null,
    collapseParallelEdges: true,
  })
  flowNodes.value = laidOut.nodes
  flowEdges.value = laidOut.edges
  if (refit) void nextTick(() => safeFitView())
}

watch([showPrincipals, hideSystemPrincipals, hideIsolatedNodes, direction], () => {
  if (!loading.value) applyLayout(true)
})

watch(selectedNode, () => {
  if (!loading.value) applyLayout(false)
})

async function loadDatabaseCatalog(dbId: string): Promise<void> {
  const seq = ++catalogSeq
  if (!dbId || typeof api.listDatabaseCatalog !== 'function') {
    dbCatalogObjects.value = []
    return
  }
  try {
    const catalog = await api.listDatabaseCatalog(dbId)
    if (seq !== catalogSeq) return
    dbCatalogObjects.value = catalog.objects ?? []
    const labelMap: Record<string, string> = {}
    for (const obj of dbCatalogObjects.value) {
      labelMap[obj.id] = obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name
    }
    if (Object.keys(labelMap).length > 0) {
      selectedObjectLabels.value = { ...labelMap, ...selectedObjectLabels.value }
    }
  } catch {
    if (seq === catalogSeq) dbCatalogObjects.value = []
  }
}

watch([level, focusId], ([lvl, fId]) => {
  if (lvl >= 2 && fId) {
    void loadDatabaseCatalog(fId)
  } else {
    catalogSeq++
    dbCatalogObjects.value = []
  }
})

function captureServerOptions(graphPayload: GraphPayload): void {
  if (graphPayload.level !== 1 || (filter.engines.length > 0 && knownServers.value.length > 0)) return
  knownServers.value = graphPayload.nodes
    .filter((n) => n.type === 'server')
    .map((n) => ({
      id: n.id,
      label: n.label,
      databases: extractServerDatabases(n).map((d) => ({ id: d.id, name: d.name })),
    }))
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

onMounted(() => { void loadGraph() })

const mapNotice = ref<string | null>(null)
let mapNoticeTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  if (mapNoticeTimer !== null) {
    clearTimeout(mapNoticeTimer)
    mapNoticeTimer = null
  }
})

function showMapNotice(text: string): void {
  mapNotice.value = text
  if (mapNoticeTimer !== null) clearTimeout(mapNoticeTimer)
  mapNoticeTimer = setTimeout(() => {
    mapNotice.value = null
    mapNoticeTimer = null
  }, 2200)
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

async function handleDeleteManualLink(manualLinkId: string): Promise<void> {
  error.value = null
  try {
    await api.deleteManualLink(manualLinkId)
    selectedEdge.value = null
    await loadGraph()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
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

function drillToER(objectId: string, label?: string): void {
  if (!objectId) return
  closeContextMenu()
  if (label) selectedObjectLabels.value = { ...selectedObjectLabels.value, [objectId]: label }
  if (!selectedObjectIds.value.includes(objectId)) {
    selectedObjectIds.value = [...selectedObjectIds.value, objectId]
  }
  level.value = 3
  direction.value = 'TB'
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function switchToLevel(target: 1 | 2 | 3): void {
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

async function searchERObjects(): Promise<void> {
  const seq = ++erSearchSeq
  const q = erSearchQuery.value.trim()
  if (!q) {
    erSearchHits.value = []
    return
  }
  try {
    const res = await api.searchCatalog(q)
    if (seq === erSearchSeq) erSearchHits.value = res.objects ?? []
  } catch (err) {
    if (seq === erSearchSeq) error.value = err instanceof Error ? err.message : String(err)
  }
}

function selectErTableItem(id: string, databaseId: string, label: string, dbName: string): void {
  selectedObjectLabels.value = { ...selectedObjectLabels.value, [id]: label }
  if (selectedObjectIds.value.includes(id)) return
  if (selectedObjectIds.value.length === 0) {
    focusId.value = databaseId
    focusLabel.value = dbName
  } else if (focusId.value && databaseId !== focusId.value) {
    focusId.value = ''
    focusLabel.value = ''
  }
  selectedObjectIds.value = [...selectedObjectIds.value, id]
  void loadGraph()
}

function addERFocusObject(hit: SearchObjectHit): void {
  const label = hit.schema_name ? `${hit.schema_name}.${hit.name}` : hit.name
  selectErTableItem(hit.id, hit.database_id, label, hit.database_name)
}

function toggleERObject(obj: { id: string; database_id: string; label: string }): void {
  if (selectedObjectIds.value.includes(obj.id)) {
    removeERFocusObject(obj.id)
    return
  }
  selectErTableItem(obj.id, obj.database_id, obj.label, findDbName(obj.database_id) || focusLabel.value)
}

function removeERFocusObject(id: string): void {
  selectedObjectIds.value = selectedObjectIds.value.filter((item) => item !== id)
  void loadGraph()
}

function clearERFocusObjects(): void {
  selectedObjectIds.value = []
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

function addVisibleERToBasket(): void {
  const ids = payload.value.nodes.map((n) => n.id)
  const labelMap = Object.fromEntries(payload.value.nodes.map((n) => [n.id, n.label]))
  basket.addObjects(ids, labelMap)
  showMapNotice(t('map.basketAddedNotice', { label: `${ids.length}`, count: basket.totalCount }))
}

async function copyToClipboard(text: string): Promise<void> {
  if (!text) return
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    }
    showMapNotice(t('map.copiedNotice', { label: text }))
  } catch {
    showMapNotice(text)
  }
}

const ctxMenu = reactive<{
  open: boolean
  x: number
  y: number
  title: string
  subtitle: string
  targetNodeId: string | null
  sections: ContextMenuSection[]
}>({ open: false, x: 0, y: 0, title: '', subtitle: '', targetNodeId: null, sections: [] })

function closeContextMenu(): void {
  ctxMenu.open = false
  ctxMenu.targetNodeId = null
}

function openNodeContextMenuAt(x: number, y: number, node: GraphNode): void {
  ctxMenu.x = x
  ctxMenu.y = y
  ctxMenu.title = node.label
  ctxMenu.subtitle = node.engine ? `${node.type} · ${node.engine}` : node.type
  ctxMenu.targetNodeId = node.id
  ctxMenu.sections = buildNodeContextMenuSections(node, {
    t,
    level: level.value,
    selectedNodeId: selectedNode.value?.id ?? null,
    selectedObjectIds: selectedObjectIds.value,
    serverDatabases: extractServerDatabases(node).map((d) => ({ id: d.id, name: d.name })),
    onDrillDb: drillToDatabase,
    onDrillEr: drillToER,
    onRemoveFromEr: removeERFocusObject,
    onGoLevel1: goLevel1,
    onSwitchLevel3: () => switchToLevel(3),
    onFocusNode: focusAndCenterNode,
    onClearFocus: onVueFlowPaneClick,
    onOpenManualLink: openManualLinkModal,
    onAddServerBasket: (id, lbl) => addBasketItem('server', id, lbl),
    onAddDatabaseBasket: (id, lbl) => addBasketItem('database', id, lbl),
    onAddObjectBasket: (id, lbl) => addBasketItem('object', id, lbl),
    onAddRoutineBasket: (id, lbl) => addBasketItem('routine', id, lbl),
    onAddLinkBasket: (id, lbl) => addBasketItem('link', id, lbl),
    onCopyText: (txt) => void copyToClipboard(txt),
  })
  ctxMenu.open = true
}

function openNodeContextMenuFromButton(event: MouseEvent, node: GraphNode): void {
  const rect = (event.currentTarget as HTMLElement | null)?.getBoundingClientRect()
  openNodeContextMenuAt(rect ? rect.left : event.clientX, rect ? rect.bottom + 4 : event.clientY, node)
}

function onVueFlowEdgeContextMenu(evt: EdgeMouseEvent): void {
  evt.event.preventDefault?.()
  const gEdge = (evt.edge?.data as FlowEdgeData | undefined)?.edge
  if (!gEdge) return
  ctxMenu.x = 'clientX' in evt.event ? evt.event.clientX : 240
  ctxMenu.y = 'clientY' in evt.event ? evt.event.clientY : 200
  ctxMenu.title = gEdge.label || gEdge.id
  ctxMenu.subtitle = `${gEdge.provenance} · ${nodeLabelsById.value[gEdge.source] || gEdge.source} → ${nodeLabelsById.value[gEdge.target] || gEdge.target}`
  ctxMenu.targetNodeId = null
  ctxMenu.sections = buildEdgeContextMenuSections(gEdge, {
    t,
    onInspectEdge: selectGraphEdge,
    onAddLinkBasket: (id, lbl) => addBasketItem('link', id, lbl),
    onDeleteManualLink: (id) => void handleDeleteManualLink(id),
    onCopyText: (txt) => void copyToClipboard(txt),
  })
  ctxMenu.open = true
}

function onVueFlowPaneContextMenu(event: MouseEvent): void {
  event.preventDefault()
  ctxMenu.x = event.clientX
  ctxMenu.y = event.clientY
  ctxMenu.title = t('map.title')
  ctxMenu.subtitle = t(`map.level${level.value}Btn`)
  ctxMenu.targetNodeId = null
  ctxMenu.sections = buildPaneContextMenuSections({
    t,
    level: level.value,
    hasFocus: Boolean(selectedNode.value),
    servers: knownServers.value,
    onSwitchLevel: switchToLevel,
    onFitView: safeFitView,
    onToggleDirection: () => { direction.value = direction.value === 'LR' ? 'TB' : 'LR' },
    onRefreshGraph: () => void loadGraph(),
    onClearFocus: onVueFlowPaneClick,
  })
  ctxMenu.open = true
}

function handleNodeDblClick(event: MouseEvent, node: GraphNode): void {
  const kind = (node.type || '').toLowerCase()
  if (kind === 'server') {
    const dbs = extractServerDatabases(node)
    if (dbs.length === 1) drillToDatabase(dbs[0].id, dbs[0].name)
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
  <section class="flex h-[calc(100vh-3.5rem)] flex-col gap-3">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('map.title') }}</h2>
        <p class="text-xs text-slate-600">{{ t('map.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-for="lv in ([1, 2, 3] as const)"
          :key="lv"
          type="button"
          :data-testid="`level-btn-${lv}`"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === lv ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(lv)"
        >
          <Server v-if="lv === 1" class="h-3.5 w-3.5" />
          <Database v-else-if="lv === 2" class="h-3.5 w-3.5" />
          <Layers v-else class="h-3.5 w-3.5" />
          {{ t(`map.level${lv}Btn`) }}
        </button>
        <button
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
      :level="level"
      :filter="filter"
      :show-principals="showPrincipals"
      :hide-system-principals="hideSystemPrincipals"
      :hide-isolated-nodes="hideIsolatedNodes"
      :hidden-principal-count="filteredView.hiddenPrincipalCount"
      :has-payload-nodes="payload.nodes.length > 0"
      :er-search-query="erSearchQuery"
      :er-search-hits="erSearchHits"
      :selected-object-ids="selectedObjectIds"
      :selected-object-labels="selectedObjectLabels"
      :db-catalog-objects="dbCatalogObjects"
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
      @remove-er-object="removeERFocusObject"
      @clear-er-objects="clearERFocusObjects"
      @add-er-basket="addVisibleERToBasket"
    />

    <div v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800">
      {{ error }}
    </div>
    <div v-if="mapNotice" data-testid="map-basket-notice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs font-medium text-emerald-900">
      {{ mapNotice }}
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-4">
      <div
        class="relative flex min-h-[420px] flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-3"
        @contextmenu.prevent
      >
        <MapCanvasToolbar
          :nodes="filteredView.payload.nodes"
          :direction="direction"
          :has-focus="Boolean(selectedNode)"
          @toggle-direction="direction = direction === 'LR' ? 'TB' : 'LR'"
          @zoom-in="safeZoomIn"
          @zoom-out="safeZoomOut"
          @fit-view="safeFitView"
          @clear-focus="onVueFlowPaneClick"
          @focus-node="focusAndCenterNode"
        />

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

          <VueFlow
            v-model:nodes="flowNodes"
            v-model:edges="flowEdges"
            :fit-view-on-init="true"
            class="h-full w-full"
            @pane-ready="onPaneReady"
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
                :direction="direction"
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
        :level="level"
        :nodes-count="filteredView.payload.nodes.length"
        :edges="filteredView.payload.edges"
        :selected-node="selectedNode"
        :selected-edge="selectedEdge"
        :level2-table-nodes="level2TableNodes"
        :node-labels-by-id="nodeLabelsById"
        :db-catalog-objects="dbCatalogObjects"
        @open-manual-link="openManualLinkModal"
        @drill-db="drillToDatabase"
        @drill-er="drillToER"
        @delete-manual-link="handleDeleteManualLink"
        @add-server-basket="(id, lbl) => addBasketItem('server', id, lbl)"
        @add-database-basket="(id, lbl) => addBasketItem('database', id, lbl)"
        @add-object-basket="(id, lbl) => addBasketItem('object', id, lbl)"
        @add-link-basket="(id, lbl) => addBasketItem('link', id, lbl)"
        @select-edge="selectGraphEdge"
      />
    </div>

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
  </section>
</template>
