<script setup lang="ts">
import { Handle, Position, VueFlow, type Edge, type Node } from '@vue-flow/core'
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import {
  Database,
  GitBranch,
  Layers,
  Link2,
  RefreshCw,
  Search,
  Server,
  Sparkles,
  Trash2,
} from 'lucide-vue-next'
import ManualLinkModal, { type ServerOption } from '../components/ManualLinkModal.vue'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  layoutGraphWithDagre,
  provenanceBadgeClass,
  type FlowEdgeData,
  type FlowNodeData,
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

const selectedNode = ref<GraphNode | null>(null)
const selectedEdge = ref<GraphEdge | null>(null)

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

const engineChoices: Array<{ value: EngineKind; label: string }> = [
  { value: 'mssql', label: 'SQL Server' },
  { value: 'postgres', label: 'PostgreSQL' },
  { value: 'mysql', label: 'MySQL' },
  { value: 'mariadb', label: 'MariaDB' },
  { value: 'oracle', label: 'Oracle' },
]

const provenanceChoices = ['catalog', 'code', 'session', 'manual']

const allDatabases = computed(() => {
  const out: Array<{ id: string; name: string; serverLabel: string }> = []
  for (const srv of knownServers.value) {
    for (const db of srv.databases) {
      out.push({ id: db.id, name: db.name, serverLabel: srv.label })
    }
  }
  return out
})

const level2TableNodes = computed(() =>
  payload.value.nodes.filter((n) => {
    const t = (n.type || '').toLowerCase()
    return t === 'table' || t === 'view' || t === 'foreign_table' || t === 'synonym' || Boolean(n.data?.object_id)
  })
)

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
    const laidOut = layoutGraphWithDagre(next)
    flowNodes.value = laidOut.nodes
    flowEdges.value = laidOut.edges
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

function goLevel1(): void {
  level.value = 1
  focusId.value = ''
  focusLabel.value = ''
  selectedNode.value = null
  selectedEdge.value = null
  void loadGraph()
}

function drillToDatabase(dbId: string, dbName: string): void {
  if (!dbId) return
  level.value = 2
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
    void loadGraph()
    return
  }
  if (level.value !== 3) {
    focusId.value = ''
    focusLabel.value = ''
  }
  level.value = 3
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

function nodeDatabases(node: GraphNode): Array<{ id: string; name: string; state: string }> {
  const raw = node.data?.databases
  if (!Array.isArray(raw)) return []
  return raw
    .map((item) => {
      const r = item as Record<string, unknown>
      return {
        id: typeof r.id === 'string' ? r.id : '',
        name: typeof r.name === 'string' ? r.name : '',
        state: typeof r.state === 'string' ? r.state : '',
      }
    })
    .filter((d) => d.id && d.name)
}

function nodeColumns(node: GraphNode): ColumnRecord[] {
  const raw = node.data?.columns
  return Array.isArray(raw) ? (raw as ColumnRecord[]) : []
}

function partitionCount(node: GraphNode): number {
  const raw = node.data?.partition_count
  return typeof raw === 'number' ? raw : 0
}

function nodeObjectId(node: GraphNode): string {
  const raw = node.data?.object_id
  return typeof raw === 'string' && raw ? raw : node.id
}
</script>

<template>
  <section class="flex h-[calc(100vh-3.5rem)] flex-col gap-4">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">Mapa de Arquitectura</h2>
        <p class="text-xs text-slate-600">
          Exploración progresiva en 3 niveles con layout automático y procedencia explícita en cada relación.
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
          Nivel 1: Topología
        </button>
        <button
          type="button"
          data-testid="level-btn-2"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === 2 ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(2)"
        >
          <Database class="h-3.5 w-3.5" />
          Nivel 2: Dependencias BD
        </button>
        <button
          type="button"
          data-testid="level-btn-3"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-semibold transition"
          :class="level === 3 ? 'bg-tejon-navy text-white' : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'"
          @click="switchToLevel(3)"
        >
          <Layers class="h-3.5 w-3.5" />
          Nivel 3: ER Enfocado
        </button>
        <button
          type="button"
          data-testid="map-refresh-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="loadGraph"
        >
          <RefreshCw class="h-3.5 w-3.5" />
          Reorganizar
        </button>
      </div>
    </header>

    <div class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs shadow-sm">
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-semibold text-slate-700">Motores:</span>
        <label
          v-for="eng in engineChoices"
          :key="eng.value"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.engines.includes(eng.value)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="toggleEngineFilter(eng.value)"
          />
          {{ eng.label }}
        </label>

        <span class="ml-2 font-semibold text-slate-700">Procedencia:</span>
        <label
          v-for="prov in provenanceChoices"
          :key="prov"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.provenances.includes(prov)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="toggleProvenanceFilter(prov)"
          />
          {{ prov }}
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-4">
        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            v-model="filter.show_unmapped_nodes"
            type="checkbox"
            data-testid="filter-unmapped-nodes"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="loadGraph"
          />
          Nodos externos sin mapear
        </label>

        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            v-model="filter.show_session_bridges"
            type="checkbox"
            data-testid="filter-session-bridges"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="loadGraph"
          />
          Puentes de sesión activos
        </label>
      </div>
    </div>

    <div
      v-if="level === 2 && allDatabases.length > 0"
      class="flex flex-wrap items-center gap-2 rounded-lg border border-slate-200 bg-slate-100/70 px-3 py-2 text-xs"
    >
      <span class="font-semibold text-slate-700">Base de datos activa:</span>
      <select
        :value="focusId"
        data-testid="level2-db-select"
        class="rounded border border-slate-300 bg-white px-2.5 py-1 text-xs"
        @change="drillToDatabase(($event.target as HTMLSelectElement).value, ($event.target as HTMLSelectElement).selectedOptions[0]?.text || '')"
      >
        <option v-for="db in allDatabases" :key="db.id" :value="db.id">
          {{ db.serverLabel }} / {{ db.name }}
        </option>
      </select>
    </div>

    <div
      v-if="level === 3"
      class="space-y-2 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs shadow-sm"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-slate-600">
          <span class="font-semibold text-tejon-navy">ER Enfocado:</span>
          solo muestra tablas seleccionadas y vecinos FK a 1 salto (particiones colapsadas en su tabla padre).
        </p>
        <button
          v-if="payload.nodes.length > 0"
          type="button"
          data-testid="add-er-to-basket-btn"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald px-3 py-1.5 font-semibold text-white hover:bg-emerald-600"
          @click="addVisibleERToBasket"
        >
          <Sparkles class="h-3.5 w-3.5" />
          Agregar selección al Constructor IA
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <input
          v-model="erSearchQuery"
          type="text"
          data-testid="er-search-input"
          placeholder="Buscar tabla para enfocar en ER..."
          class="w-64 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
          @keyup.enter="searchERObjects"
        />
        <button
          type="button"
          data-testid="er-search-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 font-medium text-slate-700 hover:bg-slate-50"
          @click="searchERObjects"
        >
          <Search class="h-3.5 w-3.5" />
          Buscar tabla
        </button>

        <span
          v-for="oid in selectedObjectIds"
          :key="oid"
          class="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-0.5 font-medium text-indigo-800 border border-indigo-200"
        >
          {{ oid }}
          <button type="button" class="text-indigo-500 hover:text-indigo-900" @click="removeERFocusObject(oid)">×</button>
        </span>
      </div>

      <div v-if="erSearchHits.length > 0" class="flex flex-wrap gap-1.5 pt-1">
        <button
          v-for="hit in erSearchHits"
          :key="hit.id"
          type="button"
          class="rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] hover:border-tejon-emerald hover:bg-emerald-50"
          @click="addERFocusObject(hit)"
        >
          + {{ hit.database_name }}.{{ hit.schema_name ? `${hit.schema_name}.` : '' }}{{ hit.name }}
        </button>
      </div>
    </div>

    <div
      v-if="error"
      role="alert"
      class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800"
    >
      {{ error }}
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-4">
      <div class="relative min-h-[420px] overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-3">
        <div
          v-if="loading"
          class="absolute inset-0 z-10 flex items-center justify-center bg-white/75 text-xs font-medium text-slate-600"
        >
          Calculando grafo y layout automático...
        </div>

        <VueFlow
          v-model:nodes="flowNodes"
          v-model:edges="flowEdges"
          :fit-view-on-init="true"
          class="h-full w-full"
          @node-click="onVueFlowNodeClick"
          @edge-click="onVueFlowEdgeClick"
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
              <Handle type="target" :position="Position.Left" />
              <Handle type="source" :position="Position.Right" />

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
                {{ data.node.data?.database_count ?? 0 }} bases · {{ data.node.data?.engine_version || 'Sin versión' }}
              </p>

              <p
                v-else-if="data.node.type === 'unmapped'"
                class="mt-1 text-[11px] font-medium text-amber-800"
              >
                Externo sin mapear · Vincular
              </p>

              <div v-if="level === 3" class="mt-2 space-y-1 border-t border-slate-200 pt-1.5">
                <p
                  v-if="partitionCount(data.node) > 0"
                  class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
                >
                  {{ partitionCount(data.node) }} particiones colapsadas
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

      <aside class="flex flex-col gap-3 overflow-y-auto rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <div class="border-b border-slate-200 pb-2">
          <h3 class="text-sm font-bold text-tejon-navy">Inspector de Grafo</h3>
          <p class="text-[11px] text-slate-500">
            Nivel {{ payload.level }} · {{ payload.nodes.length }} nodos · {{ payload.edges.length }} aristas
          </p>
        </div>

        <div v-if="selectedNode" class="space-y-3 text-xs">
          <div>
            <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
              {{ selectedNode.type }}
            </span>
            <h4 class="mt-1 text-sm font-bold text-tejon-navy">{{ selectedNode.label }}</h4>
          </div>

          <div v-if="selectedNode.type === 'unmapped'" class="space-y-2 rounded-lg border border-amber-200 bg-amber-50 p-3">
            <p class="text-amber-900">
              Este enlace externo aún no está asociado a un servidor catalogado.
            </p>
            <button
              type="button"
              data-testid="open-manual-link-btn"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald px-3 py-1.5 font-semibold text-white hover:bg-emerald-600"
              @click="openManualLinkModal(selectedNode)"
            >
              <Link2 class="h-3.5 w-3.5" />
              Vincular nodo externo
            </button>
          </div>

          <div v-if="selectedNode.type === 'server'" class="space-y-2">
            <p class="font-semibold text-slate-700">Bases de datos (click para Nivel 2):</p>
            <div v-if="nodeDatabases(selectedNode).length === 0" class="text-slate-500">
              Sin bases escaneadas en este servidor.
            </div>
            <button
              v-for="db in nodeDatabases(selectedNode)"
              :key="db.id"
              type="button"
              :data-testid="`drill-db-${db.id}`"
              class="flex w-full items-center justify-between rounded-lg border border-slate-200 px-2.5 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
              @click="drillToDatabase(db.id, db.name)"
            >
              <span class="font-medium text-tejon-navy">{{ db.name }}</span>
              <span class="text-[10px] text-slate-500">Nivel 2 →</span>
            </button>
          </div>

          <div
            v-if="level === 2 && (selectedNode.data?.object_id || selectedNode.type === 'table' || selectedNode.type === 'view')"
            class="space-y-2"
          >
            <button
              type="button"
              :data-testid="`drill-er-${nodeObjectId(selectedNode)}`"
              class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800"
              @click="drillToER(nodeObjectId(selectedNode))"
            >
              <GitBranch class="h-3.5 w-3.5" />
              Abrir ER 1 salto (Nivel 3)
            </button>
          </div>
        </div>

        <div v-else-if="selectedEdge" class="space-y-2 text-xs">
          <div class="flex items-center justify-between">
            <span class="font-bold text-tejon-navy">{{ selectedEdge.label || selectedEdge.id }}</span>
            <span
              class="rounded-full border px-2 py-0.5 text-[10px] font-semibold uppercase"
              :class="provenanceBadgeClass(selectedEdge.provenance)"
            >
              {{ selectedEdge.provenance }}
            </span>
          </div>
          <p class="text-slate-600">
            {{ selectedEdge.source }} → {{ selectedEdge.target }}
          </p>
          <p v-if="selectedEdge.data?.notes" class="rounded bg-slate-50 p-2 text-slate-700">
            {{ selectedEdge.data.notes }}
          </p>
          <button
            v-if="selectedEdge.provenance === 'manual' && typeof selectedEdge.data?.manual_link_id === 'string'"
            type="button"
            data-testid="delete-manual-link-btn"
            class="inline-flex items-center gap-1 rounded border border-red-200 bg-red-50 px-2.5 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-100"
            @click="handleDeleteManualLink(selectedEdge.data.manual_link_id)"
          >
            <Trash2 class="h-3.5 w-3.5" />
            Eliminar vínculo manual
          </button>
        </div>

        <div v-if="level === 2 && level2TableNodes.length > 0" class="space-y-1.5 border-t border-slate-200 pt-3 text-xs">
          <p class="font-semibold text-slate-700">Objetos en BD (saltar a Nivel 3 ER):</p>
          <button
            v-for="objNode in level2TableNodes"
            :key="objNode.id"
            type="button"
            :data-testid="`drill-er-${nodeObjectId(objNode)}`"
            class="flex w-full items-center justify-between rounded border border-slate-200 px-2.5 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
            @click="drillToER(nodeObjectId(objNode))"
          >
            <span class="truncate font-medium text-tejon-navy">{{ objNode.label }}</span>
            <span class="text-[10px] text-slate-500">ER →</span>
          </button>
        </div>

        <div class="space-y-1.5 border-t border-slate-200 pt-3 text-xs">
          <p class="font-semibold text-slate-700">Procedencia de aristas:</p>
          <p v-if="payload.edges.length === 0" class="text-slate-400">Sin aristas visibles en este nivel.</p>
          <div
            v-for="edge in payload.edges"
            :key="edge.id"
            class="flex items-center justify-between gap-2 rounded border border-slate-100 bg-slate-50 px-2 py-1"
          >
            <span class="truncate text-[11px] text-slate-700">{{ edge.label || edge.id }}</span>
            <span
              class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold"
              :class="provenanceBadgeClass(edge.provenance)"
            >
              {{ edge.provenance }}
            </span>
          </div>
        </div>
      </aside>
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
