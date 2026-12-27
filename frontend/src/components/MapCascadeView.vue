<script setup lang="ts">
import { VueFlow, type Edge, type Node } from '@vue-flow/core'
import {
  AlertTriangle,
  AppWindow,
  ArrowLeftRight,
  ArrowUpDown,
  Crosshair,
  Download,
  ExternalLink,
  Eye,
  GitFork,
  Lock,
  Maximize2,
  Repeat,
  Search,
  Sparkles,
  Tag,
  ZoomIn,
  ZoomOut,
} from 'lucide-vue-next'
import { computed, nextTick, onUnmounted, reactive, ref, shallowRef, watch } from 'vue'
import MapCascadeNodeCard from './MapCascadeNodeCard.vue'
import MapContextMenu, { type ContextMenuSection } from './MapContextMenu.vue'
import MapQuickPeekModal, { type QuickPeekTarget } from './MapQuickPeekModal.vue'
import { useI18n } from '../i18n'
import { useAppStore, type ExplorerTargetIntent, type MapCascadeIntent } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  api,
  getApi,
  type CascadeDirection,
  type CascadeEdge,
  type CascadeNode,
  type CascadeResult,
  type SearchObjectHit,
  type SearchRoutineHit,
} from '../types/api'
import { describeFrequency } from '../utils/activity'
import {
  cascadeEdgeMeta,
  cascadeNodeDisplayName,
  collectCascadeBasketItems,
  formatCascadeTruncatedReason,
  layoutCascadeWithDagre,
  type CascadeFlowEdgeData,
  type CascadeFlowNodeData,
} from '../utils/cascadeGraph'
import type { LayoutDirection } from '../utils/graphLayout'
import { exportDiagramImage } from '../utils/mapImageExport'

interface FlowViewportApi {
  fitView?: (opts?: { padding?: number; maxZoom?: number; duration?: number }) => Promise<boolean> | void
  zoomIn?: () => Promise<boolean> | void
  zoomOut?: () => Promise<boolean> | void
}

const props = defineProps<{
  initialIntent: MapCascadeIntent | null
}>()

const emit = defineEmits<{
  (e: 'open-explorer', intent: ExplorerTargetIntent): void
  (e: 'basket-notice', text: string): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const basket = useContextBasketStore()

function appCritBadgeClass(crit: string): string {
  switch (crit) {
    case 'critical':
      return 'border-red-300 bg-red-50 text-red-900 hover:bg-red-100'
    case 'high':
      return 'border-amber-300 bg-amber-50 text-amber-900 hover:bg-amber-100'
    default:
      return 'border-indigo-200 bg-indigo-50 text-indigo-900 hover:bg-indigo-100'
  }
}

function cascadeScopeLabel(scope: string): string {
  if (scope === 'direct') return t('cascade.scope_direct')
  if (scope === 'database') return t('cascade.scope_database')
  if (scope === 'server') return t('cascade.scope_server')
  return scope
}

const rootKind = ref<'object' | 'routine'>('object')
const rootId = ref('')
const rootLabel = ref('')
const direction = ref<CascadeDirection>('downstream')
const maxDepth = ref<number>(4)
const writesOnly = ref<boolean>(true)
const layoutDir = ref<LayoutDirection>('LR')
const showAllEdgeLabels = ref<boolean>(false)
const exportingImage = ref<boolean>(false)

const quickPeekOpen = ref(false)
const quickPeekTarget = ref<QuickPeekTarget | null>(null)

const ctxMenu = reactive<{
  open: boolean
  x: number
  y: number
  title: string
  subtitle: string
  targetNodeId: string | null
  sections: ContextMenuSection[]
}>({ open: false, x: 0, y: 0, title: '', subtitle: '', targetNodeId: null, sections: [] })

const SEARCH_PAGE_SIZE = 12
const searchQuery = ref('')
const searching = ref(false)
const allSearchObjects = ref<SearchObjectHit[]>([])
const allSearchRoutines = ref<SearchRoutineHit[]>([])
const searchObjectsTruncated = ref(false)
const searchRoutinesTruncated = ref(false)
const searchObjLimit = ref(SEARCH_PAGE_SIZE)
const searchRtLimit = ref(SEARCH_PAGE_SIZE)
const searchObjects = computed(() => allSearchObjects.value.slice(0, searchObjLimit.value))
const searchRoutines = computed(() => allSearchRoutines.value.slice(0, searchRtLimit.value))
const searchOpen = ref(false)

const loading = ref(false)
const error = ref<string | null>(null)
const result = ref<CascadeResult | null>(null)
const selectedNode = ref<CascadeNode | null>(null)
const selectedEdge = ref<CascadeEdge | null>(null)

const flowNodes = shallowRef<Node[]>([])
const flowEdges = shallowRef<Edge[]>([])
const flowInstance = ref<FlowViewportApi | null>(null)

let loadSeq = 0
let searchSeq = 0
let fitTimer: ReturnType<typeof setTimeout> | null = null

onUnmounted(() => {
  if (fitTimer !== null) {
    clearTimeout(fitTimer)
    fitTimer = null
  }
})

function safeFitView(): void {
  try {
    void flowInstance.value?.fitView?.({ padding: 0.22, maxZoom: 1.15, duration: 150 })
  } catch {
    // Ignore when viewport size is unavailable (e.g., happy-dom)
  }
}

function scheduleFitView(): void {
  if (fitTimer !== null) clearTimeout(fitTimer)
  void nextTick(() => {
    fitTimer = setTimeout(() => {
      fitTimer = null
      safeFitView()
    }, 60)
  })
}

const edgeLabelMap = computed<Record<string, string>>(() => ({
  triggers: t('cascade.edge.triggers'),
  calls: t('cascade.edge.calls'),
  writes: t('cascade.edge.writes'),
  reads: t('cascade.edge.reads'),
}))

function rebuildLayout(refit = false): void {
  if (!result.value) {
    flowNodes.value = []
    flowEdges.value = []
    return
  }
  const laid = layoutCascadeWithDagre(result.value, {
    direction: layoutDir.value,
    selectedNodeId: selectedNode.value?.id ?? null,
    edgeLabels: edgeLabelMap.value,
    cycleSuffix: t('cascade.cycleBadge'),
    showAllEdgeLabels: showAllEdgeLabels.value,
  })
  flowNodes.value = laid.nodes
  flowEdges.value = laid.edges
  if (refit) scheduleFitView()
}

async function loadCascade(): Promise<void> {
  if (!rootId.value) {
    result.value = null
    selectedNode.value = null
    selectedEdge.value = null
    rebuildLayout(false)
    return
  }
  const fn = getApi().getExecutionCascade
  if (typeof fn !== 'function') {
    error.value = t('cascade.unsupported')
    return
  }
  const current = ++loadSeq
  loading.value = true
  error.value = null
  selectedNode.value = null
  selectedEdge.value = null
  try {
    const res = await fn({
      root_kind: rootKind.value,
      root_id: rootId.value,
      direction: direction.value,
      max_depth: maxDepth.value,
      writes_only: writesOnly.value,
      max_nodes: 150,
    })
    if (current !== loadSeq) return
    result.value = res
    const rootNode = res.nodes.find((n) => n.direction === 'root' || n.depth === 0)
    if (rootNode) {
      rootLabel.value = cascadeNodeDisplayName(rootNode, true)
    }
    rebuildLayout(true)
  } catch (err) {
    if (current === loadSeq) {
      result.value = null
      rebuildLayout(false)
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (current === loadSeq) loading.value = false
  }
}

watch(
  () => props.initialIntent,
  (intent) => {
    if (!intent?.rootId) return
    rootKind.value = intent.rootKind
    rootId.value = intent.rootId
    rootLabel.value = intent.rootLabel ?? ''
    if (intent.direction) direction.value = intent.direction
    if (typeof intent.writesOnly === 'boolean') writesOnly.value = intent.writesOnly
    void loadCascade()
  },
  { immediate: true }
)

watch([direction, maxDepth, writesOnly], () => {
  if (rootId.value) void loadCascade()
})

watch(layoutDir, () => rebuildLayout(true))
watch(selectedNode, () => rebuildLayout(false))
watch(showAllEdgeLabels, () => rebuildLayout(false))

async function runRootSearch(): Promise<void> {
  const q = searchQuery.value.trim()
  if (!q) {
    allSearchObjects.value = []
    allSearchRoutines.value = []
    searchObjectsTruncated.value = false
    searchRoutinesTruncated.value = false
    searchObjLimit.value = SEARCH_PAGE_SIZE
    searchRtLimit.value = SEARCH_PAGE_SIZE
    searchOpen.value = false
    return
  }
  const current = ++searchSeq
  searching.value = true
  searchOpen.value = true
  searchObjLimit.value = SEARCH_PAGE_SIZE
  searchRtLimit.value = SEARCH_PAGE_SIZE
  try {
    const res = await api.searchCatalog(q)
    if (current !== searchSeq) return
    allSearchObjects.value = res.objects ?? []
    allSearchRoutines.value = res.routines ?? []
    searchObjectsTruncated.value = Boolean(res.objects_truncated)
    searchRoutinesTruncated.value = Boolean(res.routines_truncated)
  } catch (err) {
    if (current === searchSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (current === searchSeq) searching.value = false
  }
}

function pickRootObject(hit: SearchObjectHit): void {
  searchOpen.value = false
  searchQuery.value = ''
  rootKind.value = 'object'
  rootId.value = hit.id
  rootLabel.value = `${hit.database_name}.${hit.schema_name ? `${hit.schema_name}.` : ''}${hit.name}`
  void loadCascade()
}

function pickRootRoutine(hit: SearchRoutineHit): void {
  searchOpen.value = false
  searchQuery.value = ''
  rootKind.value = 'routine'
  rootId.value = hit.id
  rootLabel.value = `${hit.database_name}.${hit.schema_name ? `${hit.schema_name}.` : ''}${hit.name}`
  void loadCascade()
}

function selectNode(node: CascadeNode): void {
  selectedEdge.value = null
  selectedNode.value = node
}

function onVueFlowNodeClick(evt: { node: Node }): void {
  const data = evt.node?.data as CascadeFlowNodeData | undefined
  if (data?.node) selectNode(data.node)
}

function onVueFlowEdgeClick(evt: { edge: Edge }): void {
  const data = evt.edge?.data as CascadeFlowEdgeData | undefined
  if (data?.edge) {
    selectedNode.value = null
    selectedEdge.value = data.edge
  }
}

function onVueFlowPaneClick(): void {
  closeNodeMenu()
  selectedNode.value = null
  selectedEdge.value = null
}

function closeNodeMenu(): void {
  ctxMenu.open = false
  ctxMenu.targetNodeId = null
}

function openQuickPeek(node: CascadeNode): void {
  if (!node.entity_id || node.kind === 'external') return
  quickPeekTarget.value = {
    kind: node.kind === 'routine' ? 'routine' : 'object',
    id: node.entity_id,
    label: cascadeNodeDisplayName(node, true),
    serverId: result.value?.server_id || '',
    databaseId: node.database_id,
    databaseName: node.database_name,
  }
  quickPeekOpen.value = true
}

function handleQuickPeekExplorer(target: QuickPeekTarget): void {
  quickPeekOpen.value = false
  emit('open-explorer', {
    kind: target.kind,
    id: target.id,
    serverId: target.serverId || result.value?.server_id || '',
    databaseId: target.databaseId || '',
    databaseName: target.databaseName || '',
  })
}

function handleQuickPeekBasket(target: QuickPeekTarget): void {
  if (target.kind === 'routine') {
    basket.addRoutine(target.id, target.label)
  } else {
    basket.addObject(target.id, target.label)
  }
  emit('basket-notice', t('map.basketAddedNotice', { label: target.label, count: basket.totalCount }))
}

async function copyNodeLabel(text: string): Promise<void> {
  if (!text) return
  try {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(text)
    error.value = null
    emit('basket-notice', t('map.copiedNotice', { label: text }))
  } catch {
    error.value = t('common.clipboardCopyFailed')
  }
}

function openNodeMenuAt(x: number, y: number, node: CascadeNode): void {
  const canInspect = Boolean(node.entity_id && node.kind !== 'external')
  const displayName = cascadeNodeDisplayName(node, true)
  const peekLabel = node.kind === 'routine' ? t('mapMenu.quickPeekRoutine') : t('mapMenu.quickPeekTable')

  const primaryItems = [
    canInspect
      ? {
          id: 'quick-peek',
          label: peekLabel,
          tone: 'primary' as const,
          onSelect: () => openQuickPeek(node),
        }
      : {
          id: 'quick-peek-unavailable',
          label: t('mapMenu.quickPeekUnavailable'),
          disabled: true,
          onSelect: () => {},
        },
    ...(canInspect
      ? [
          {
            id: 'reroot',
            label: t('cascade.rerootBtn'),
            onSelect: () => rerootOnNode(node),
          },
          {
            id: 'open-explorer',
            label: t('cascade.openExplorerBtn'),
            onSelect: () => openNodeInExplorer(node),
          },
        ]
      : []),
  ]

  const utilItems = [
    ...(canInspect
      ? [
          {
            id: 'add-basket',
            label: t('common.addToContext'),
            onSelect: () => addNodeToBasket(node),
          },
        ]
      : []),
    {
      id: 'copy-name',
      label: t('mapMenu.copyName'),
      onSelect: () => void copyNodeLabel(displayName),
    },
  ]

  ctxMenu.x = x
  ctxMenu.y = y
  ctxMenu.title = displayName
  ctxMenu.subtitle = [node.sub_type || node.kind, node.database_name].filter(Boolean).join(' · ')
  ctxMenu.targetNodeId = node.id
  ctxMenu.sections = [{ items: primaryItems }, { items: utilItems }]
  ctxMenu.open = true
}

function openNodeMenuFromButton(event: MouseEvent, node: CascadeNode): void {
  const rect = (event.currentTarget as HTMLElement | null)?.getBoundingClientRect()
  openNodeMenuAt(rect ? rect.left : event.clientX, rect ? rect.bottom + 4 : event.clientY, node)
}

async function exportCascadeImage(format: 'png' | 'svg'): Promise<void> {
  if (!result.value || flowNodes.value.length === 0 || exportingImage.value) return
  exportingImage.value = true
  error.value = null
  try {
    const baseName = `tejonmap-cascade-${rootLabel.value || result.value.root_id || 'diagram'}`
    const res = await exportDiagramImage({
      format,
      filenameBase: baseName,
      title: rootLabel.value || t('map.cascadeBtn'),
      subtitle: `${t(`cascade.dir.${direction.value}`)} · ${t('cascade.summary.tables', { count: result.value.summary.tables_affected })} · ${t('cascade.summary.routines', { count: result.value.summary.routines_hit })}`,
      warningBanner: result.value.summary.truncated
        ? formatCascadeTruncatedReason(result.value.truncated_reason, t)
        : undefined,
      labels: {
        rootBadge: t('cascade.rootBadge'),
        dbPrefix: t('map.exportDbPrefix'),
        databasesCount: (count) => t('map.exportDatabasesCount', { count }),
        moreColumns: (count) => t('map.exportMoreColumns', { count }),
      },
      nodes: flowNodes.value,
      edges: flowEdges.value,
      direction: layoutDir.value,
      legendItems: [
        { label: t('cascade.edge.triggers'), color: '#d97706' },
        { label: t('cascade.edge.calls'), color: '#4f46e5' },
        { label: t('cascade.edge.writes'), color: '#e11d48' },
        { label: t('cascade.edge.reads'), color: '#64748b', dashed: true },
      ],
    })
    if (res.path) {
      emit(
        'basket-notice',
        res.lowReadability
          ? t('map.exportPngLowResWarning', { path: res.path })
          : t('map.exportedImageNotice', { path: res.path })
      )
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    exportingImage.value = false
  }
}

function onPaneReady(inst: FlowViewportApi): void {
  flowInstance.value = inst
  safeFitView()
}

const nodeById = computed(() => {
  const m = new Map<string, CascadeNode>()
  for (const n of result.value?.nodes ?? []) m.set(n.id, n)
  return m
})

const selectedIncoming = computed(() => {
  if (!selectedNode.value || !result.value) return []
  return result.value.edges
    .filter((e) => e.target === selectedNode.value!.id)
    .map((edge) => ({ edge, peer: nodeById.value.get(edge.source) ?? null }))
})

const selectedOutgoing = computed(() => {
  if (!selectedNode.value || !result.value) return []
  return result.value.edges
    .filter((e) => e.source === selectedNode.value!.id)
    .map((edge) => ({ edge, peer: nodeById.value.get(edge.target) ?? null }))
})

function rerootOnNode(node: CascadeNode): void {
  if (!node.entity_id || node.kind === 'external') return
  rootKind.value = node.kind === 'routine' ? 'routine' : 'object'
  rootId.value = node.entity_id
  rootLabel.value = cascadeNodeDisplayName(node, true)
  void loadCascade()
}

function openNodeInExplorer(node: CascadeNode): void {
  if (!node.entity_id || node.kind === 'external') return
  emit('open-explorer', {
    kind: node.kind === 'routine' ? 'routine' : 'object',
    id: node.entity_id,
    serverId: result.value?.server_id || '',
    databaseId: node.database_id,
    databaseName: node.database_name,
  })
}

function addNodeToBasket(node: CascadeNode): void {
  if (!node.entity_id || node.kind === 'external') return
  const lbl = cascadeNodeDisplayName(node, true)
  if (node.kind === 'routine') {
    basket.addRoutine(node.entity_id, lbl)
  } else {
    basket.addObject(node.entity_id, lbl)
  }
  emit('basket-notice', t('map.basketAddedNotice', { label: lbl, count: basket.totalCount }))
}

function sendWholeCascadeToBasket(): void {
  if (!result.value) return
  const collected = collectCascadeBasketItems(result.value)
  if (collected.objectIds.length > 0) basket.addObjects(collected.objectIds, collected.labels)
  if (collected.routineIds.length > 0) basket.addRoutines(collected.routineIds, collected.labels)
  emit(
    'basket-notice',
    t('cascade.basketAdded', {
      objects: collected.objectIds.length,
      routines: collected.routineIds.length,
    })
  )
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-2" data-testid="map-cascade-view">
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs shadow-sm">
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative">
          <div class="flex items-center gap-1">
            <div class="relative">
              <Search class="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
              <input
                v-model="searchQuery"
                type="text"
                data-testid="map-cascade-search-input"
                :placeholder="t('cascade.searchRootPlaceholder')"
                class="w-56 rounded-md border border-slate-300 bg-white py-1 pl-7 pr-2 text-xs focus:border-tejon-emerald focus:outline-none sm:w-64"
                @keyup.enter="runRootSearch"
              />
            </div>
            <button
              type="button"
              data-testid="map-cascade-search-btn"
              :disabled="searching"
              class="rounded-md bg-tejon-navy px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
              @click="runRootSearch"
            >
              {{ t('common.search') }}
            </button>
          </div>

          <div
            v-if="searchOpen"
            data-testid="map-cascade-search-dropdown"
            class="absolute left-0 top-full z-30 mt-1 max-h-72 w-80 overflow-y-auto rounded-lg border border-slate-200 bg-white p-1.5 shadow-lg"
          >
            <p v-if="searching" class="px-2 py-1.5 text-[11px] text-slate-500">{{ t('common.searching') }}</p>
            <p
              v-else-if="searchObjects.length === 0 && searchRoutines.length === 0"
              class="px-2 py-1.5 text-[11px] text-slate-500"
            >
              {{ t('map.searchNoMatches') }}
            </p>
            <template v-else>
              <div v-if="allSearchObjects.length > 0" class="mb-1.5">
                <p class="px-2 py-0.5 text-[10px] font-bold uppercase text-slate-400">
                  {{ t('explorer.tablesViews', { count: searchObjectsTruncated ? `${allSearchObjects.length}+` : allSearchObjects.length }) }}
                </p>
                <button
                  v-for="obj in searchObjects"
                  :key="obj.id"
                  type="button"
                  :data-testid="`cascade-pick-obj-${obj.id}`"
                  class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-[11px] hover:bg-emerald-50"
                  @click="pickRootObject(obj)"
                >
                  <span class="truncate font-mono font-medium text-tejon-navy">
                    {{ obj.schema_name ? `${obj.schema_name}.` : '' }}{{ obj.name }}
                  </span>
                  <span class="shrink-0 text-[10px] text-slate-500">{{ obj.database_name }}</span>
                </button>
                <div
                  v-if="allSearchObjects.length > searchObjects.length || searchObjectsTruncated"
                  class="mt-1 flex items-center justify-between gap-2 px-2 text-[10px] text-slate-500"
                >
                  <span>
                    {{
                      searchObjectsTruncated
                        ? t('cascade.searchShowingCapMore', { shown: searchObjects.length, total: allSearchObjects.length })
                        : t('cascade.searchShowingCap', { shown: searchObjects.length, total: allSearchObjects.length })
                    }}
                  </span>
                  <button
                    v-if="allSearchObjects.length > searchObjects.length"
                    type="button"
                    data-testid="cascade-search-objects-more"
                    class="font-semibold text-tejon-emerald-dark hover:underline"
                    @click="searchObjLimit += SEARCH_PAGE_SIZE"
                  >
                    {{ t('cascade.searchShowMore', { remaining: allSearchObjects.length - searchObjects.length }) }}
                  </button>
                </div>
              </div>
              <div v-if="allSearchRoutines.length > 0">
                <p class="px-2 py-0.5 text-[10px] font-bold uppercase text-slate-400">
                  {{ t('explorer.sqlRoutines', { count: searchRoutinesTruncated ? `${allSearchRoutines.length}+` : allSearchRoutines.length }) }}
                </p>
                <button
                  v-for="rt in searchRoutines"
                  :key="rt.id"
                  type="button"
                  :data-testid="`cascade-pick-rt-${rt.id}`"
                  class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-[11px] hover:bg-indigo-50"
                  @click="pickRootRoutine(rt)"
                >
                  <span class="truncate font-mono font-medium text-tejon-navy">
                    {{ rt.schema_name ? `${rt.schema_name}.` : '' }}{{ rt.name }}
                  </span>
                  <span class="shrink-0 text-[10px] text-slate-500">{{ rt.database_name }} · {{ rt.routine_type }}</span>
                </button>
                <div
                  v-if="allSearchRoutines.length > searchRoutines.length || searchRoutinesTruncated"
                  class="mt-1 flex items-center justify-between gap-2 px-2 text-[10px] text-slate-500"
                >
                  <span>
                    {{
                      searchRoutinesTruncated
                        ? t('cascade.searchShowingCapMore', { shown: searchRoutines.length, total: allSearchRoutines.length })
                        : t('cascade.searchShowingCap', { shown: searchRoutines.length, total: allSearchRoutines.length })
                    }}
                  </span>
                  <button
                    v-if="allSearchRoutines.length > searchRoutines.length"
                    type="button"
                    data-testid="cascade-search-routines-more"
                    class="font-semibold text-indigo-700 hover:underline"
                    @click="searchRtLimit += SEARCH_PAGE_SIZE"
                  >
                    {{ t('cascade.searchShowMore', { remaining: allSearchRoutines.length - searchRoutines.length }) }}
                  </button>
                </div>
              </div>
            </template>
          </div>
        </div>

        <div class="inline-flex overflow-hidden rounded-md border border-slate-300 bg-white text-[11px]" role="group">
          <button
            v-for="dir in (['downstream', 'upstream', 'both'] as const)"
            :key="dir"
            type="button"
            :data-testid="`map-cascade-dir-${dir}`"
            class="px-2.5 py-1 font-semibold transition"
            :class="direction === dir ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
            @click="direction = dir"
          >
            {{ t(`cascade.dir.${dir}`) }}
          </button>
        </div>

        <label class="inline-flex items-center gap-1 text-[11px] font-medium text-slate-700">
          <span>{{ t('cascade.depthLabel') }}</span>
          <select
            v-model.number="maxDepth"
            data-testid="map-cascade-depth"
            class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-tejon-navy"
          >
            <option v-for="d in [1, 2, 3, 4, 5, 6]" :key="d" :value="d">{{ d }}</option>
          </select>
        </label>

        <label class="inline-flex cursor-pointer items-center gap-1.5 text-[11px] font-medium text-slate-700">
          <input
            v-model="writesOnly"
            type="checkbox"
            data-testid="map-cascade-writes-only"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('cascade.writesOnlyLabel') }}</span>
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          data-testid="map-cascade-layout-dir"
          class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="layoutDir = layoutDir === 'LR' ? 'TB' : 'LR'"
        >
          <ArrowLeftRight v-if="layoutDir === 'LR'" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          <ArrowUpDown v-else class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ layoutDir === 'LR' ? t('map.directionLR') : t('map.directionTB') }}
        </button>

        <button
          type="button"
          data-testid="map-cascade-edge-labels-toggle"
          :aria-pressed="showAllEdgeLabels"
          class="inline-flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] font-medium transition"
          :class="showAllEdgeLabels ? 'border-tejon-navy bg-slate-100 text-tejon-navy' : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'"
          @click="showAllEdgeLabels = !showAllEdgeLabels"
        >
          <Tag class="h-3 w-3 text-tejon-emerald-dark" />
          {{ t('cascade.edgeLabelsToggle') }}
        </button>

        <div class="inline-flex items-center rounded-md border border-slate-300 bg-white">
          <button type="button" :title="t('map.zoomIn')" class="px-1.5 py-1 text-slate-600 hover:bg-slate-100" @click="flowInstance?.zoomIn?.()">
            <ZoomIn class="h-3.5 w-3.5" />
          </button>
          <button type="button" :title="t('map.zoomOut')" class="border-x border-slate-200 px-1.5 py-1 text-slate-600 hover:bg-slate-100" @click="flowInstance?.zoomOut?.()">
            <ZoomOut class="h-3.5 w-3.5" />
          </button>
          <button type="button" :title="t('map.fitView')" class="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100" @click="safeFitView">
            <Maximize2 class="h-3 w-3" />
            {{ t('map.fitView') }}
          </button>
        </div>

        <div class="inline-flex items-center overflow-hidden rounded-md border border-slate-300 bg-white">
          <button
            type="button"
            data-testid="map-cascade-export-png"
            :disabled="!result || flowNodes.length === 0 || exportingImage"
            :title="t('map.exportPngTitle')"
            class="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
            @click="exportCascadeImage('png')"
          >
            <Download class="h-3 w-3 text-tejon-emerald-dark" />
            {{ t('map.exportPngBtn') }}
          </button>
          <button
            type="button"
            data-testid="map-cascade-export-svg"
            :disabled="!result || flowNodes.length === 0 || exportingImage"
            :title="t('map.exportSvgTitle')"
            class="border-l border-slate-200 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
            @click="exportCascadeImage('svg')"
          >
            {{ t('map.exportSvgBtn') }}
          </button>
        </div>

        <button
          type="button"
          data-testid="map-cascade-send-basket-btn"
          :disabled="!result || result.nodes.length === 0"
          class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          @click="sendWholeCascadeToBasket"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('cascade.sendBasketBtn') }}
        </button>
      </div>
    </div>

    <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
      {{ error }}
    </p>

    <div
      v-if="result"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/90 px-3 py-1.5 text-[11px]"
      data-testid="map-cascade-summary"
    >
      <div class="flex flex-wrap items-center gap-1.5">
        <span v-if="rootLabel" class="font-mono font-bold text-tejon-navy">{{ rootLabel }}</span>
        <span class="rounded-full bg-emerald-50 px-2 py-0.5 font-semibold text-emerald-900 ring-1 ring-emerald-200">
          {{ t('cascade.summary.tables', { count: result.summary.tables_affected }) }}
        </span>
        <span class="rounded-full bg-amber-50 px-2 py-0.5 font-semibold text-amber-900 ring-1 ring-amber-200">
          {{ t('cascade.summary.triggers', { count: result.summary.triggers_hit }) }}
        </span>
        <span class="rounded-full bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-900 ring-1 ring-indigo-200">
          {{ t('cascade.summary.routines', { count: result.summary.routines_hit }) }}
        </span>
        <span
          v-if="result.summary.cross_db_hops > 0"
          class="rounded-full bg-sky-50 px-2 py-0.5 font-semibold text-sky-900 ring-1 ring-sky-200"
        >
          {{ t('cascade.summary.crossDb', { count: result.summary.cross_db_hops }) }}
        </span>
        <span
          v-if="result.summary.dynamic_sql_count > 0"
          class="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 font-semibold text-amber-950"
        >
          <AlertTriangle class="h-3 w-3" />
          {{ t('cascade.warn.dynamicSqlShort', { count: result.summary.dynamic_sql_count }) }}
        </span>
        <span
          v-if="result.summary.encrypted_count > 0"
          class="inline-flex items-center gap-1 rounded-full bg-slate-200 px-2 py-0.5 font-semibold text-slate-800"
        >
          <Lock class="h-3 w-3" />
          {{ t('cascade.warn.encryptedShort', { count: result.summary.encrypted_count }) }}
        </span>
        <span
          v-if="result.summary.cycles_detected > 0"
          class="inline-flex items-center gap-1 rounded-full bg-purple-100 px-2 py-0.5 font-semibold text-purple-900"
        >
          <Repeat class="h-3 w-3" />
          {{ t('cascade.warn.cyclesShort', { count: result.summary.cycles_detected }) }}
        </span>
        <span
          v-if="result.summary.truncated"
          data-testid="map-cascade-truncated-warning"
          class="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 font-semibold text-amber-950 ring-1 ring-amber-300"
        >
          <AlertTriangle class="h-3 w-3" />
          {{ formatCascadeTruncatedReason(result.truncated_reason, t) }}
        </span>
      </div>

      <div class="hidden items-center gap-2 text-[10px] font-bold xl:flex">
        <span class="inline-flex items-center gap-1 text-amber-900"><i class="h-2 w-2 rounded-full bg-amber-600" />{{ t('cascade.edge.triggers') }}</span>
        <span class="inline-flex items-center gap-1 text-indigo-900"><i class="h-2 w-2 rounded-full bg-indigo-600" />{{ t('cascade.edge.calls') }}</span>
        <span class="inline-flex items-center gap-1 text-rose-900"><i class="h-2 w-2 rounded-full bg-rose-600" />{{ t('cascade.edge.writes') }}</span>
        <span class="inline-flex items-center gap-1 text-slate-600"><i class="h-2 w-2 rounded-full bg-slate-500" />{{ t('cascade.edge.reads') }}</span>
      </div>
    </div>

    <div
      v-if="result && result.impacted_apps && result.impacted_apps.length > 0"
      data-testid="map-cascade-impacted-apps"
      class="flex flex-wrap items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50/55 px-3 py-1.5 text-[11px]"
    >
      <span class="inline-flex items-center gap-1 font-bold text-tejon-navy">
        <AppWindow class="h-3.5 w-3.5 text-indigo-600" />
        {{ t('cascade.impactedAppsTitle', { count: result.impacted_apps.length }) }}:
      </span>
      <button
        v-for="app in result.impacted_apps"
        :key="app.id"
        type="button"
        :data-testid="`map-cascade-impacted-app-${app.id}`"
        class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold transition"
        :class="appCritBadgeClass(app.criticality)"
        :title="app.matched_nodes.join(', ')"
        @click="appStore.openApplication(app.id)"
      >
        <span>{{ app.name }}</span>
        <span class="text-[10px] opacity-75">· {{ cascadeScopeLabel(app.match_scope) }}</span>
      </button>
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12">
      <div
        class="relative flex min-h-[400px] flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-8 xl:col-span-9"
        @contextmenu.prevent
      >
        <div v-if="loading" class="absolute inset-0 z-10 flex items-center justify-center bg-white/75 text-xs font-medium text-slate-600">
          {{ t('lineage.loading') }}
        </div>
        <div
          v-else-if="!rootId"
          data-testid="map-cascade-empty-prompt"
          class="flex h-full flex-col items-center justify-center gap-2 px-6 text-center text-xs text-slate-500"
        >
          <GitFork class="h-8 w-8 text-slate-300" />
          <p class="font-semibold text-slate-700">{{ t('cascade.mapEmptyTitle') }}</p>
          <p class="max-w-md">{{ t('cascade.mapEmptyBody') }}</p>
        </div>

        <VueFlow
          v-else
          v-model:nodes="flowNodes"
          v-model:edges="flowEdges"
          :fit-view-on-init="true"
          :min-zoom="0.15"
          :max-zoom="2"
          class="h-full w-full"
          @pane-ready="onPaneReady"
          @node-click="onVueFlowNodeClick"
          @edge-click="onVueFlowEdgeClick"
          @pane-click="onVueFlowPaneClick"
        >
          <template #node-cascade="{ data }">
            <MapCascadeNodeCard
              :node="data.node"
              :is-root="data.isRoot"
              :direction="layoutDir"
              :selected="selectedNode?.id === data.node.id"
              :shared-count="data.sharedIncomingCount"
              :menu-open="ctxMenu.open && ctxMenu.targetNodeId === data.node.id"
              @select="selectNode"
              @contextmenu="(e, n) => openNodeMenuAt(e.clientX, e.clientY, n)"
              @menu-button="openNodeMenuFromButton"
            />
          </template>
        </VueFlow>
      </div>

      <aside
        data-testid="map-cascade-inspector"
        class="flex min-w-0 flex-col gap-3 overflow-y-auto rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm lg:col-span-4 xl:col-span-3"
      >
        <h3 class="text-sm font-bold text-tejon-navy">{{ t('cascade.inspectorTitle') }}</h3>

        <template v-if="selectedNode">
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                {{ selectedNode.sub_type || selectedNode.kind }}
              </span>
              <span v-if="selectedNode.database_name" class="rounded bg-sky-50 px-1.5 py-0.5 text-[10px] font-semibold text-sky-900">
                {{ selectedNode.database_name }}
              </span>
              <span v-if="selectedNode.trigger_event" class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900">
                {{ selectedNode.trigger_event }}
              </span>
            </div>
            <p class="break-all font-mono text-sm font-bold text-tejon-navy">
              {{ cascadeNodeDisplayName(selectedNode, true) }}
            </p>
            <p v-if="selectedNode.activity" class="text-[11px] text-slate-600">
              <span class="font-semibold">{{ t('lineage.runs') }}</span>
              {{ describeFrequency(selectedNode.activity, t) }}
            </p>
            <div v-if="selectedNode.applications && selectedNode.applications.length > 0" class="pt-1">
              <p class="mb-1 text-[10px] font-bold uppercase text-slate-500">{{ t('cascade.nodeAppsLabel') }}</p>
              <div class="flex flex-wrap gap-1">
                <button
                  v-for="appRef in selectedNode.applications"
                  :key="appRef.id"
                  type="button"
                  :data-testid="`map-cascade-inspector-app-${appRef.id}`"
                  class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold transition"
                  :class="appCritBadgeClass(appRef.criticality)"
                  @click="appStore.openApplication(appRef.id)"
                >
                  <AppWindow class="h-3 w-3" />
                  {{ appRef.name }}
                </button>
              </div>
            </div>
          </div>

          <div v-if="selectedNode.kind !== 'external' && selectedNode.entity_id" class="space-y-1.5">
            <button
              type="button"
              data-testid="map-cascade-quick-peek-btn"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
              @click="openQuickPeek(selectedNode)"
            >
              <Eye class="h-3.5 w-3.5" />
              {{ t('cascade.quickPeekBtn') }}
            </button>
            <button
              type="button"
              data-testid="map-cascade-reroot-btn"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800"
              @click="rerootOnNode(selectedNode)"
            >
              <Crosshair class="h-3.5 w-3.5" />
              {{ t('cascade.rerootBtn') }}
            </button>
            <button
              type="button"
              data-testid="map-cascade-open-explorer-btn"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50"
              @click="openNodeInExplorer(selectedNode)"
            >
              <ExternalLink class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              {{ t('cascade.openExplorerBtn') }}
            </button>
            <button
              type="button"
              data-testid="map-cascade-add-node-basket-btn"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-tejon-emerald-dark bg-white px-3 py-1.5 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
              @click="addNodeToBasket(selectedNode)"
            >
              <Sparkles class="h-3.5 w-3.5" />
              {{ t('common.addToContext') }}
            </button>
          </div>

          <div v-if="selectedIncoming.length > 0" class="space-y-1">
            <p class="text-[11px] font-bold uppercase text-slate-500">
              {{ t('cascade.incomingHops', { count: selectedIncoming.length }) }}
            </p>
            <button
              v-for="item in selectedIncoming"
              :key="item.edge.id"
              type="button"
              class="flex w-full items-center justify-between gap-1.5 rounded border border-slate-200 px-2 py-1 text-left hover:bg-slate-50"
              @click="item.peer && selectNode(item.peer)"
            >
              <span class="truncate font-mono text-[11px] text-tejon-navy">
                {{ item.peer ? cascadeNodeDisplayName(item.peer, true) : item.edge.source }}
              </span>
              <span class="shrink-0 rounded border px-1 text-[10px] font-bold" :class="cascadeEdgeMeta(item.edge.edge_kind).badgeClass">
                {{ t(cascadeEdgeMeta(item.edge.edge_kind).labelKey) }}
              </span>
            </button>
          </div>

          <div v-if="selectedOutgoing.length > 0" class="space-y-1">
            <p class="text-[11px] font-bold uppercase text-slate-500">
              {{ t('cascade.outgoingHops', { count: selectedOutgoing.length }) }}
            </p>
            <button
              v-for="item in selectedOutgoing"
              :key="item.edge.id"
              type="button"
              class="flex w-full items-center justify-between gap-1.5 rounded border border-slate-200 px-2 py-1 text-left hover:bg-slate-50"
              @click="item.peer && selectNode(item.peer)"
            >
              <span class="truncate font-mono text-[11px] text-tejon-navy">
                {{ item.peer ? cascadeNodeDisplayName(item.peer, true) : item.edge.target }}
              </span>
              <span class="shrink-0 rounded border px-1 text-[10px] font-bold" :class="cascadeEdgeMeta(item.edge.edge_kind).badgeClass">
                {{ t(cascadeEdgeMeta(item.edge.edge_kind).labelKey) }}
              </span>
            </button>
          </div>
        </template>

        <template v-else-if="selectedEdge">
          <span
            class="inline-flex w-fit rounded border px-2 py-0.5 text-[10px] font-bold uppercase"
            :class="cascadeEdgeMeta(selectedEdge.edge_kind).badgeClass"
          >
            {{ t(cascadeEdgeMeta(selectedEdge.edge_kind).labelKey) }}
          </span>
          <p class="rounded border border-slate-200 bg-slate-50 p-2 font-mono text-[11px] text-slate-800">
            {{ nodeById.get(selectedEdge.source) ? cascadeNodeDisplayName(nodeById.get(selectedEdge.source)!, true) : selectedEdge.source }}
            →
            {{ nodeById.get(selectedEdge.target) ? cascadeNodeDisplayName(nodeById.get(selectedEdge.target)!, true) : selectedEdge.target }}
          </p>
          <p v-if="selectedEdge.is_cycle" class="rounded border border-purple-200 bg-purple-50 px-2 py-1 text-[11px] font-medium text-purple-900">
            {{ t('cascade.cycleEdgeNote') }}
          </p>
        </template>

        <template v-else-if="result && result.nodes.length > 0">
          <p class="text-[11px] text-slate-600">{{ t('cascade.inspectorHint') }}</p>
          <div class="space-y-1">
            <button
              v-for="n in result.nodes.slice(0, 30)"
              :key="n.id"
              type="button"
              class="flex w-full items-center justify-between gap-2 rounded border border-slate-200 px-2 py-1 text-left hover:bg-slate-50"
              @click="selectNode(n)"
            >
              <span class="truncate font-mono text-[11px] text-tejon-navy">{{ cascadeNodeDisplayName(n, true) }}</span>
              <span class="shrink-0 rounded bg-slate-100 px-1 text-[10px] uppercase text-slate-500">{{ n.sub_type || n.kind }}</span>
            </button>
          </div>
        </template>

        <p v-else class="text-[11px] text-slate-500">{{ t('cascade.inspectorEmpty') }}</p>
      </aside>
    </div>

    <MapContextMenu
      :open="ctxMenu.open"
      :x="ctxMenu.x"
      :y="ctxMenu.y"
      :title="ctxMenu.title"
      :subtitle="ctxMenu.subtitle"
      :sections="ctxMenu.sections"
      @close="closeNodeMenu"
    />

    <MapQuickPeekModal
      :open="quickPeekOpen"
      :target="quickPeekTarget"
      @close="quickPeekOpen = false"
      @open-explorer="handleQuickPeekExplorer"
      @add-to-basket="handleQuickPeekBasket"
    />
  </div>
</template>
