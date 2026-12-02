<script setup lang="ts">
import { Handle, Position, VueFlow, type Edge, type Node } from '@vue-flow/core'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import {
  Database,
  Layers,
  RefreshCw,
  Server,
} from 'lucide-vue-next'
import ManualLinkModal, { type ServerOption } from '../components/ManualLinkModal.vue'
import MapCanvasToolbar from '../components/MapCanvasToolbar.vue'
import MapFilterBar from '../components/MapFilterBar.vue'
import MapInspectorCard from '../components/MapInspectorCard.vue'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  filterGraphForView,
  layoutGraphWithDagre,
  type FlowEdgeData,
  type FlowNodeData,
  type LayoutDirection,
} from '../utils/graphLayout'
import {
  api,
  type BindManualLinkRequest,
  type ColumnRecord,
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

interface FlowViewportApi {
  fitView?: (opts?: { padding?: number; duration?: number }) => Promise<boolean> | void
  zoomIn?: () => Promise<boolean> | void
  zoomOut?: () => Promise<boolean> | void
  setCenter?: (x: number, y: number, opts?: { zoom?: number; duration?: number }) => Promise<boolean> | void
}

const flowInstance = ref<FlowViewportApi | null>(null)

function onPaneReady(instance: FlowViewportApi): void {
  flowInstance.value = instance
}

function safeFitView(): void {
  try {
    void flowInstance.value?.fitView?.({ padding: 0.16, duration: 150 })
  } catch {
    // Ignore viewport calls when ResizeObserver/canvas size is unavailable (e.g. jsdom)
  }
}

function safeZoomIn(): void {
  try {
    void flowInstance.value?.zoomIn?.()
  } catch {
    // ignore in jsdom
  }
}

function safeZoomOut(): void {
  try {
    void flowInstance.value?.zoomOut?.()
  } catch {
    // ignore in jsdom
  }
}

const manualModalOpen = ref(false)
const manualModalNode = ref<GraphNode | null>(null)
const manualSaving = ref(false)
const manualError = ref<string | null>(null)
const knownServers = ref<ServerOption[]>([])

const erSearchQuery = ref('')
const erSearchHits = ref<SearchObjectHit[]>([])
const erSearching = ref(false)

let loadSeq = 0
let erSearchSeq = 0

const allDatabases = computed(() => {
  const out: Array<{ id: string; name: string; serverLabel: string }> = []
  for (const srv of knownServers.value) {
    for (const db of srv.databases) {
      out.push({ id: db.id, name: db.name, serverLabel: srv.label })
    }
  }
  return out
})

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
    const t = (n.type || '').toLowerCase()
    return t === 'table' || t === 'view' || t === 'foreign_table' || t === 'synonym' || Boolean(n.data?.object_id)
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
  if (refit) {
    void nextTick(() => safeFitView())
  }
}

watch(
  [showPrincipals, hideSystemPrincipals, hideIsolatedNodes, direction],
  () => {
    if (loading.value) return
    applyLayout(true)
  }
)

watch(selectedNode, () => {
  if (loading.value) return
  applyLayout(false)
})

function captureServerOptions(graphPayload: GraphPayload): void {
  if (graphPayload.level !== 1) return
  const opts: ServerOption[] = []
  for (const n of graphPayload.nodes) {
    if (n.type !== 'server') continue
    const rawDBs = Array.isArray(n.data?.databases) ? n.data.databases : []
    const dbs = rawDBs
      .map((item) => {
        const rec = item as Record<string, unknown>
        return {
          id: typeof rec.id === 'string' ? rec.id : '',
          name: typeof rec.name === 'string' ? rec.name : '',
        }
      })
      .filter((d) => d.id && d.name)
    opts.push({
      id: n.id,
      label: n.label,
      databases: dbs,
    })
  }
  knownServers.value = opts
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
    applyLayout(true)
  } catch (err) {
    if (seq !== loadSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

onMounted(() => {
  void loadGraph()
})

onUnmounted(() => {
  if (basketNoticeTimer !== null) {
    clearTimeout(basketNoticeTimer)
    basketNoticeTimer = null
  }
})

function handleNodeSelect(node: GraphNode): void {
  selectedEdge.value = null
  selectedNode.value = node
  if (node.type === 'unmapped') {
    manualModalNode.value = node
    manualError.value = null
    manualModalOpen.value = true
  }
}

function onVueFlowNodeClick(evt: { node: Node }): void {
  const gNode = (evt.node?.data as FlowNodeData | undefined)?.node
  if (gNode) handleNodeSelect(gNode)
}

function onVueFlowEdgeClick(evt: { edge: Edge }): void {
  const gEdge = (evt.edge?.data as FlowEdgeData | undefined)?.edge
  if (gEdge) {
    selectedNode.value = null
    selectedEdge.value = gEdge
  }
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
  selectedNode.value = null
  selectedEdge.value = null
}

function toggleDirection(): void {
  direction.value = direction.value === 'LR' ? 'TB' : 'LR'
}

function focusAndCenterNode(node: GraphNode): void {
  handleNodeSelect(node)
  const laidOutNode = flowNodes.value.find((fn) => fn.id === node.id)
  if (laidOutNode) {
    try {
      void flowInstance.value?.setCenter?.(laidOutNode.position.x + 110, laidOutNode.position.y + 40, { zoom: 1, duration: 200 })
    } catch {
      // ignore in jsdom
    }
  }
}

function goLevel1(): void {
  level.value = 1
  direction.value = 'LR'
  focusId.value = ''
  focusLabel.value = ''
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function drillToDatabase(dbId: string, dbName: string): void {
  if (!dbId) return
  level.value = 2
  direction.value = 'LR'
  focusId.value = dbId
  focusLabel.value = dbName
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function drillToER(objectId: string): void {
  if (!objectId) return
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
  if (target === 1) {
    goLevel1()
    return
  }
  if (target === 2) {
    if (!focusId.value && allDatabases.value.length > 0) {
      focusId.value = allDatabases.value[0].id
      focusLabel.value = allDatabases.value[0].name
    }
    level.value = 2
    direction.value = 'LR'
    void loadGraph()
    return
  }
  if (level.value !== 3) {
    focusId.value = ''
    focusLabel.value = ''
  }
  level.value = 3
  direction.value = 'TB'
  void loadGraph()
}

async function searchERObjects(): Promise<void> {
  const seq = ++erSearchSeq
  const q = erSearchQuery.value.trim()
  if (!q) {
    erSearchHits.value = []
    erSearching.value = false
    return
  }
  erSearching.value = true
  try {
    const res = await api.searchCatalog(q)
    if (seq !== erSearchSeq) return
    erSearchHits.value = res.objects ?? []
  } catch (err) {
    if (seq !== erSearchSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === erSearchSeq) {
      erSearching.value = false
    }
  }
}

function addERFocusObject(hit: SearchObjectHit): void {
  if (!selectedObjectIds.value.includes(hit.id)) {
    if (selectedObjectIds.value.length === 0) {
      focusId.value = hit.database_id
    } else if (focusId.value && hit.database_id !== focusId.value) {
      focusId.value = ''
      focusLabel.value = ''
    }
    selectedObjectIds.value = [...selectedObjectIds.value, hit.id]
    void loadGraph()
  }
}

function removeERFocusObject(id: string): void {
  selectedObjectIds.value = selectedObjectIds.value.filter((item) => item !== id)
  void loadGraph()
}

function addVisibleERToBasket(): void {
  const ids: string[] = []
  const labelMap: Record<string, string> = {}
  for (const n of payload.value.nodes) {
    ids.push(n.id)
    labelMap[n.id] = n.label
  }
  basket.addObjects(ids, labelMap)
}

const basketNotice = ref<string | null>(null)
let basketNoticeTimer: ReturnType<typeof setTimeout> | null = null

function showBasketNotice(label: string): void {
  basketNotice.value = t('map.basketAddedNotice', { label, count: basket.totalCount })
  if (basketNoticeTimer !== null) {
    clearTimeout(basketNoticeTimer)
  }
  basketNoticeTimer = setTimeout(() => {
    basketNotice.value = null
    basketNoticeTimer = null
  }, 2200)
}

function addServerToBasket(id: string, label: string): void {
  basket.addServers([id], label ? { [id]: label } : undefined)
  showBasketNotice(label || id)
}

function addDatabaseToBasket(id: string, label: string): void {
  basket.addDatabases([id], label ? { [id]: label } : undefined)
  showBasketNotice(label || id)
}

function addLinkToBasket(id: string, label: string): void {
  basket.addLinks([id], label ? { [id]: label } : undefined)
  showBasketNotice(label || id)
}

function nodeColumns(node: GraphNode): ColumnRecord[] {
  const raw = node.data?.columns
  return Array.isArray(raw) ? (raw as ColumnRecord[]) : []
}

function partitionCount(node: GraphNode): number {
  const raw = node.data?.partition_count
  return typeof raw === 'number' ? raw : 0
}
</script>

<template>
  <section class="flex h-[calc(100vh-3.5rem)] flex-col gap-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('map.title') }}</h2>
        <p class="text-xs text-slate-600">
          {{ t('map.subtitle') }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="level-btn-1"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === 1 ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(1)"
        >
          <Server class="h-3.5 w-3.5" />
          {{ t('map.level1Btn') }}
        </button>
        <button
          type="button"
          data-testid="level-btn-2"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === 2 ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(2)"
        >
          <Database class="h-3.5 w-3.5" />
          {{ t('map.level2Btn') }}
        </button>
        <button
          type="button"
          data-testid="level-btn-3"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === 3 ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(3)"
        >
          <Layers class="h-3.5 w-3.5" />
          {{ t('map.level3Btn') }}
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

    <MapFilterBar
      :level="level"
      :filter="filter"
      :focus-id="focusId"
      :all-databases="allDatabases"
      :show-principals="showPrincipals"
      :hide-system-principals="hideSystemPrincipals"
      :hide-isolated-nodes="hideIsolatedNodes"
      :hidden-principal-count="filteredView.hiddenPrincipalCount"
      :has-payload-nodes="payload.nodes.length > 0"
      :er-search-query="erSearchQuery"
      :er-search-hits="erSearchHits"
      :selected-object-ids="selectedObjectIds"
      @toggle-engine="toggleEngineFilter"
      @toggle-provenance="toggleProvenanceFilter"
      @update:show-unmapped="(v) => { filter.show_unmapped_nodes = v; void loadGraph() }"
      @update:show-session="(v) => { filter.show_session_bridges = v; void loadGraph() }"
      @update:show-principals="(v) => { showPrincipals = v }"
      @update:hide-system-principals="(v) => { hideSystemPrincipals = v }"
      @update:hide-isolated-nodes="(v) => { hideIsolatedNodes = v }"
      @update:er-search-query="(v) => { erSearchQuery = v }"
      @drill-db="drillToDatabase"
      @search-er="searchERObjects"
      @add-er-hit="addERFocusObject"
      @remove-er-object="removeERFocusObject"
      @add-er-basket="addVisibleERToBasket"
    />

    <div
      v-if="error"
      role="alert"
      class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800"
    >
      {{ error }}
    </div>

    <div
      v-if="basketNotice"
      data-testid="map-basket-notice"
      class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs font-medium text-emerald-900"
    >
      {{ basketNotice }}
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-4">
      <div class="relative flex min-h-[420px] flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-3">
        <MapCanvasToolbar
          :nodes="filteredView.payload.nodes"
          :direction="direction"
          :has-focus="Boolean(selectedNode)"
          @toggle-direction="toggleDirection"
          @zoom-in="safeZoomIn"
          @zoom-out="safeZoomOut"
          @fit-view="safeFitView"
          @clear-focus="onVueFlowPaneClick"
          @focus-node="focusAndCenterNode"
        />

        <div class="relative min-h-0 flex-1">
          <div
            v-if="loading"
            class="absolute inset-0 z-10 flex items-center justify-center bg-white/75 text-xs font-medium text-slate-600"
          >
            {{ t('map.loading') }}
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
          >
            <template #node-tejon="{ data }">
              <div
                :data-testid="`map-node-${data.node.id}`"
                class="min-w-[195px] max-w-[255px] cursor-pointer rounded-xl border p-3 shadow-sm transition"
                :class="
                  data.node.type === 'unmapped'
                    ? 'border-dashed border-amber-500 bg-amber-50 hover:bg-amber-100'
                    : data.node.type === 'session_bridge'
                      ? 'border-sky-400 bg-sky-50 hover:bg-sky-100'
                      : selectedNode?.id === data.node.id
                        ? 'border-tejon-emerald bg-emerald-50/40 ring-2 ring-tejon-emerald/30'
                        : 'border-slate-300 bg-white hover:border-tejon-navy'
                "
                @click.stop="handleNodeSelect(data.node)"
              >
                <Handle type="target" :position="direction === 'TB' ? Position.Top : Position.Left" />
                <Handle type="source" :position="direction === 'TB' ? Position.Bottom : Position.Right" />

              <div class="flex items-center justify-between gap-2 text-[10px] font-semibold uppercase tracking-wide">
                <span
                  class="rounded px-1.5 py-0.5"
                  :class="
                    data.node.type === 'unmapped'
                      ? 'bg-amber-200 text-amber-900'
                      : 'bg-slate-100 text-slate-700'
                  "
                >
                  {{ data.node.type }}
                </span>
                <span v-if="data.node.engine" class="text-slate-500">{{ data.node.engine }}</span>
              </div>

              <p class="mt-1 truncate text-xs font-bold text-tejon-navy">{{ data.node.label }}</p>

              <p
                v-if="data.node.type === 'server'"
                class="mt-1 text-[11px] text-slate-500"
              >
                {{
                  t('map.serverSummary', {
                    count: String(data.node.data?.database_count ?? 0),
                    version: String(data.node.data?.engine_version || t('map.noVersion')),
                  })
                }}
              </p>

              <p
                v-else-if="data.node.type === 'unmapped'"
                class="mt-1 text-[11px] font-medium text-amber-800"
              >
                {{ t('map.unmappedHint') }}
              </p>

              <div v-if="level === 3" class="mt-2 space-y-1 border-t border-slate-200 pt-1.5">
                <p
                  v-if="partitionCount(data.node) > 0"
                  class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
                >
                  {{ t('map.collapsedPartitions', { count: partitionCount(data.node) }) }}
                </p>
                <div
                  v-for="col in nodeColumns(data.node).slice(0, 6)"
                  :key="col.id || col.name"
                  class="flex items-center justify-between gap-2 text-[10px] text-slate-600"
                >
                  <span class="truncate font-mono">
                    <strong v-if="col.is_pk" class="text-amber-700">PK </strong>{{ col.name }}
                  </span>
                  <span class="shrink-0 text-slate-400">{{ col.data_type }}</span>
                </div>
              </div>
            </div>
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
        @open-manual-link="openManualLinkModal"
        @drill-db="drillToDatabase"
        @drill-er="drillToER"
        @delete-manual-link="handleDeleteManualLink"
        @add-server-basket="addServerToBasket"
        @add-database-basket="addDatabaseToBasket"
        @add-link-basket="addLinkToBasket"
      />
    </div>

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
