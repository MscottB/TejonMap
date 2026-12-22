<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { BookOpen, ChevronRight, Database, FileCode2, FileText, GitBranch, GitFork, Link2, Search, Sparkles, Trash2 } from 'lucide-vue-next'
import CatalogColumnMetaList from './CatalogColumnMetaList.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { provenanceBadgeClass } from '../utils/graphLayout'
import { enrichAndSortMapDatabases } from '../utils/mapDbDisplay'
import { buildSelectTableSQL } from '../utils/queryExport'
import { formatSizeMB } from '../utils/storageSizing'
import {
  api,
  type AssetApplicationLink,
  type CatalogBookmarkRecord,
  type ColumnRecord,
  type DBObjectRecord,
  type GraphEdge,
  type GraphNode,
} from '../types/api'

const SYSTEM_DB_NAMES = new Set([
  'master',
  'model',
  'msdb',
  'tempdb',
  'postgres',
  'template0',
  'template1',
  'information_schema',
  'mysql',
  'performance_schema',
  'sys',
])

const props = defineProps<{
  level: 1 | 2 | 3
  nodesCount: number
  edges: GraphEdge[]
  selectedNode: GraphNode | null
  selectedEdge: GraphEdge | null
  level2TableNodes: GraphNode[]
  nodeLabelsById: Record<string, string>
  dbCatalogObjects?: DBObjectRecord[]
  activeContext?: { id: string; name: string; serverLabel: string; serverId: string } | null
  bookmarks?: CatalogBookmarkRecord[]
  assetAppLinks?: AssetApplicationLink[]
}>()

const emit = defineEmits<{
  (e: 'open-manual-link', node: GraphNode): void
  (e: 'drill-db', dbId: string, dbName: string): void
  (e: 'drill-er', objectId: string, label?: string): void
  (e: 'open-cascade', objectId: string, label: string, databaseId: string, databaseName: string): void
  (e: 'delete-manual-link', manualLinkId: string): void
  (e: 'add-server-basket', id: string, label: string): void
  (e: 'add-database-basket', id: string, label: string): void
  (e: 'add-object-basket', id: string, label: string): void
  (e: 'add-link-basket', id: string, label: string): void
  (e: 'select-edge', edge: GraphEdge): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const serversStore = useServersStore()
const objectFilter = ref('')
const dbFilter = ref('')

watch(
  () => props.selectedNode?.id,
  () => {
    dbFilter.value = ''
  }
)

function nodeDatabases(node: GraphNode): Array<{ id: string; name: string; state: string; size_mb?: number }> {
  const raw = node.data?.databases
  if (!Array.isArray(raw)) return []
  return raw
    .map((item) => {
      const r = item as Record<string, unknown>
      return {
        id: typeof r.id === 'string' ? r.id : '',
        name: typeof r.name === 'string' ? r.name : '',
        state: typeof r.state === 'string' ? r.state : '',
        size_mb: typeof r.size_mb === 'number' ? r.size_mb : 0,
      }
    })
    .filter((d) => d.id && d.name)
    .sort((a, b) => a.name.localeCompare(b.name))
}

function normalizeSearch(value: string): string {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
}

const serverDatabasesAll = computed(() =>
  props.selectedNode?.type === 'server'
    ? enrichAndSortMapDatabases(
        props.selectedNode.id,
        nodeDatabases(props.selectedNode),
        props.bookmarks ?? [],
        props.assetAppLinks ?? [],
        serversStore.databaseNotes,
        t
      )
    : []
)

const filteredServerDatabases = computed(() => {
  const q = normalizeSearch(dbFilter.value.trim())
  if (!q) return serverDatabasesAll.value
  return serverDatabasesAll.value.filter((d) => normalizeSearch(d.searchText).includes(q))
})

const userDatabases = computed(() =>
  filteredServerDatabases.value.filter((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

const systemDatabases = computed(() =>
  filteredServerDatabases.value.filter((d) => SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

function nodeObjectId(node: GraphNode): string {
  const raw = node.data?.object_id
  return typeof raw === 'string' && raw ? raw : node.id
}

function unmappedLinkId(node: GraphNode): string {
  const raw = node.data?.link_id
  return typeof raw === 'string' && raw ? raw : node.id
}

const isTableLikeSelected = computed(() => {
  const node = props.selectedNode
  if (!node) return false
  const kind = (node.type || '').toLowerCase()
  return Boolean(node.data?.object_id) || kind === 'table' || kind === 'view' || kind === 'foreign_table' || kind === 'synonym'
})

function extractNodeColumns(node: GraphNode | null): ColumnRecord[] {
  const raw = node?.data?.columns
  if (!Array.isArray(raw)) return []
  return raw.filter(
    (c): c is ColumnRecord => Boolean(c) && typeof c === 'object' && typeof (c as ColumnRecord).name === 'string'
  )
}

const fetchedTableColumns = ref<ColumnRecord[]>([])
const loadingTableColumns = ref(false)
let tableColsSeq = 0

const selectedTableColumns = computed<ColumnRecord[]>(() => {
  const embedded = extractNodeColumns(props.selectedNode)
  return embedded.length > 0 ? embedded : fetchedTableColumns.value
})

watch(
  () => [props.selectedNode?.id, props.level, isTableLikeSelected.value],
  async () => {
    const seq = ++tableColsSeq
    fetchedTableColumns.value = []
    loadingTableColumns.value = false
    if (!isTableLikeSelected.value || !props.selectedNode) return
    if (extractNodeColumns(props.selectedNode).length > 0) return
    const objId = nodeObjectId(props.selectedNode)
    if (!objId) return
    loadingTableColumns.value = true
    try {
      const detail = await api.getObjectDetail(objId)
      if (seq === tableColsSeq) {
        fetchedTableColumns.value = detail.columns ?? []
      }
    } catch {
      if (seq === tableColsSeq) {
        fetchedTableColumns.value = []
      }
    } finally {
      if (seq === tableColsSeq) {
        loadingTableColumns.value = false
      }
    }
  },
  { immediate: true }
)

const selectedEdgeLinkId = computed<string>(() => {
  const edge = props.selectedEdge
  if (!edge) return ''
  if (typeof edge.data?.link_id === 'string' && edge.data.link_id) return edge.data.link_id
  if (typeof edge.data?.manual_link_id === 'string' && edge.data.manual_link_id) {
    return edge.data.manual_link_id
  }
  return edge.id
})

const selectedEdgeGroupedLabels = computed<string[]>(() => {
  const raw = props.selectedEdge?.data?.grouped_labels
  if (!Array.isArray(raw)) return []
  return raw.filter((v): v is string => typeof v === 'string' && v.trim().length > 0)
})

const selectedEdgeFkSummary = computed<{ columns: string; constraint: string } | null>(() => {
  const edge = props.selectedEdge
  if (!edge) return null
  const srcCol = typeof edge.data?.src_column === 'string' ? edge.data.src_column : ''
  const dstCol = typeof edge.data?.dst_column === 'string' ? edge.data.dst_column : ''
  const constraint = typeof edge.data?.constraint_name === 'string' ? edge.data.constraint_name : ''
  if (!srcCol || !dstCol) return null
  return {
    columns: `${srcCol} → ${dstCol}`,
    constraint,
  }
})

const resolvedLevel2Objects = computed<Array<{ id: string; label: string }>>(() => {
  const seen = new Set<string>()
  const out: Array<{ id: string; label: string }> = []
  for (const n of props.level2TableNodes) {
    const id = nodeObjectId(n)
    if (!id || seen.has(id)) continue
    seen.add(id)
    out.push({ id, label: n.label })
  }
  for (const obj of props.dbCatalogObjects ?? []) {
    if (obj.parent_object_id || seen.has(obj.id)) continue
    seen.add(obj.id)
    out.push({
      id: obj.id,
      label: obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name,
    })
  }
  return out
})

const filteredLevel2Objects = computed(() => {
  const q = objectFilter.value.trim().toLowerCase()
  if (!q) return resolvedLevel2Objects.value
  return resolvedLevel2Objects.value.filter((item) => item.label.toLowerCase().includes(q))
})

function resolveNodeName(nodeId: string): string {
  return props.nodeLabelsById[nodeId] || nodeId
}

function getStrData(node: GraphNode | null, key: string): string {
  const val = node?.data?.[key]
  return typeof val === 'string' ? val : ''
}

const selectedNodeNote = computed(() => {
  const node = props.selectedNode
  if (!node) return ''
  if (node.type === 'server') {
    return serversStore.serverNotes[node.id] ?? ''
  }
  if (node.type === 'database') {
    const srvId = getStrData(node, 'server_id') || props.activeContext?.serverId || ''
    return srvId ? (serversStore.databaseNotes[annotationKeyDatabase(srvId, node.label)] ?? '') : ''
  }
  return ''
})

const canOpenSelectedInLogbook = computed(() => {
  const node = props.selectedNode
  if (!node) return false
  if (node.type === 'server') return Boolean(node.id)
  if (node.type === 'database') {
    return Boolean(getStrData(node, 'server_id') || props.activeContext?.serverId)
  }
  if (isTableLikeSelected.value) {
    return Boolean(getStrData(node, 'server_id') || props.activeContext?.serverId)
  }
  return false
})

function openSelectedInLogbook(): void {
  const node = props.selectedNode
  if (!node) return
  if (node.type === 'server') {
    appStore.openInLogbook({ kind: 'server', serverId: node.id })
    return
  }
  if (node.type === 'database') {
    const serverId = getStrData(node, 'server_id') || props.activeContext?.serverId || ''
    if (!serverId) return
    appStore.openInLogbook({ kind: 'database', serverId, databaseId: node.id })
    return
  }
  if (isTableLikeSelected.value) {
    const serverId = getStrData(node, 'server_id') || props.activeContext?.serverId || ''
    const databaseId = getStrData(node, 'database_id') || props.activeContext?.id || ''
    if (!serverId || !databaseId) return
    appStore.openInLogbook({
      kind: 'object',
      serverId,
      databaseId,
      objectId: nodeObjectId(node),
    })
  }
}

const canQuerySelectedTable = computed(() => {
  if (!isTableLikeSelected.value || !props.selectedNode) return false
  return Boolean(getStrData(props.selectedNode, 'server_id') || props.activeContext?.serverId)
})

function splitQualifiedLabel(raw: string): { schema: string; name: string } {
  const cleaned = raw.trim()
  const idx = cleaned.indexOf('.')
  if (idx > 0) {
    return { schema: cleaned.slice(0, idx), name: cleaned.slice(idx + 1) }
  }
  return { schema: '', name: cleaned }
}

function querySelectedTable(): void {
  const node = props.selectedNode
  if (!node || !isTableLikeSelected.value) return
  const serverId = getStrData(node, 'server_id') || props.activeContext?.serverId || ''
  if (!serverId) return
  const databaseId = getStrData(node, 'database_id') || props.activeContext?.id || ''
  const databaseName = getStrData(node, 'database_name') || props.activeContext?.name || ''
  const { schema, name } = splitQualifiedLabel(node.label)
  appStore.openNewQueryDraft({
    serverId,
    databaseId,
    databaseName,
    title: t('explorer.queryDraftTitle', { name: node.label }),
    sqlText: buildSelectTableSQL(node.engine, schema, name),
  })
}
</script>

<template>
  <aside class="flex flex-col gap-3 overflow-y-auto rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="border-b border-slate-200 pb-2">
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('mapInspector.title') }}</h3>
      <p class="text-[11px] text-slate-500">
        {{ t('mapInspector.stats', { level, nodes: nodesCount, edges: edges.length }) }}
      </p>
    </div>

    <div v-if="selectedNode" class="space-y-3 text-xs">
      <div>
        <div class="flex flex-wrap items-center gap-1.5">
          <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
            {{ selectedNode.type }}
          </span>
          <span
            v-if="selectedNode.type === 'server' && formatSizeMB(selectedNode.data?.total_size_mb as number)"
            class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark"
          >
            {{ formatSizeMB(selectedNode.data?.total_size_mb as number) }}
          </span>
          <span
            v-else-if="selectedNode.type !== 'server' && formatSizeMB(selectedNode.data?.size_mb as number)"
            class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark"
          >
            {{ formatSizeMB(selectedNode.data?.size_mb as number) }}
          </span>
        </div>
        <h4 class="mt-1 text-sm font-bold text-tejon-navy">{{ selectedNode.label }}</h4>
        <p v-if="selectedNodeNote" class="mt-1 flex items-center gap-1 text-[11px] text-slate-600">
          <BookOpen class="h-3 w-3 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
          <span class="line-clamp-2">{{ selectedNodeNote }}</span>
        </p>
      </div>

      <button
        v-if="canOpenSelectedInLogbook"
        type="button"
        data-testid="map-open-logbook-btn"
        class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50"
        @click="openSelectedInLogbook"
      >
        <BookOpen class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('mapInspector.openLogbookBtn') }}
      </button>

      <div v-if="selectedNode.type === 'unmapped'" class="space-y-2 rounded-lg border border-amber-200 bg-amber-50 p-3">
        <p class="text-amber-900">
          {{ t('mapInspector.unmappedNotice') }}
        </p>
        <button
          type="button"
          data-testid="open-manual-link-btn"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
          @click="emit('open-manual-link', selectedNode)"
        >
          <Link2 class="h-3.5 w-3.5" />
          {{ t('mapInspector.linkExternalBtn') }}
        </button>
        <button
          type="button"
          data-testid="map-add-link-basket-btn"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-tejon-emerald-dark bg-white px-3 py-1.5 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
          @click="emit('add-link-basket', unmappedLinkId(selectedNode), selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>
      </div>

      <div v-if="selectedNode.type === 'server'" class="space-y-2.5">
        <button
          type="button"
          data-testid="map-add-server-basket-btn"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-server-basket', selectedNode.id, selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>

        <div class="flex items-center justify-between gap-2 pt-0.5">
          <p class="font-semibold text-slate-700">{{ t('mapInspector.dbsHint') }}</p>
          <span class="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-semibold text-slate-600">
            {{ serverDatabasesAll.length }}
          </span>
        </div>

        <div v-if="serverDatabasesAll.length > 4" class="relative">
          <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
          <input
            v-model="dbFilter"
            type="text"
            data-testid="inspector-db-filter"
            :placeholder="t('mapInspector.filterDbsPlaceholder')"
            :aria-label="t('mapInspector.filterDbsPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div v-if="serverDatabasesAll.length === 0" class="text-slate-500">
          {{ t('mapInspector.noDbs') }}
        </div>
        <div v-else-if="filteredServerDatabases.length === 0" class="rounded-lg border border-dashed border-slate-200 bg-slate-50 p-3 text-center text-[11px] text-slate-500">
          {{ t('mapInspector.noDbsFiltered') }}
        </div>
        <div v-else class="max-h-72 space-y-2 overflow-x-hidden overflow-y-auto pr-1">
          <div class="space-y-1.5">
            <div
              v-for="db in userDatabases"
              :key="db.id"
              class="flex min-w-0 items-center gap-1.5"
            >
              <button
                type="button"
                :data-testid="`drill-db-${db.id}`"
                :title="db.tooltip"
                class="group flex min-w-0 flex-1 items-center gap-2 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-left transition hover:border-tejon-emerald hover:bg-emerald-50/50"
                @click="emit('drill-db', db.id, db.name)"
              >
                <Database class="h-3.5 w-3.5 shrink-0 text-sky-600" aria-hidden="true" />
                <div class="min-w-0 flex-1">
                  <div class="flex min-w-0 items-center gap-1">
                    <span class="truncate font-semibold text-tejon-navy">{{ db.name }}</span>
                    <span
                      v-if="db.appSuffix"
                      :data-testid="`inspector-db-app-${db.id}`"
                      class="truncate text-[10px] font-normal text-slate-500"
                    >({{ db.appSuffix }})</span>
                  </div>
                  <div v-if="db.notePreview" class="truncate text-[10px] text-slate-500">
                    {{ db.notePreview }}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <span
                    v-if="db.sizeLabel"
                    class="rounded bg-slate-100 px-1 py-0 font-mono text-[9px] font-semibold leading-4 text-slate-600"
                  >{{ db.sizeLabel }}</span>
                  <span
                    v-if="db.statusLabel"
                    :data-testid="`inspector-db-status-${db.id}`"
                    class="rounded border px-1 py-0 text-[9px] font-semibold leading-4"
                    :class="db.statusBadgeClass"
                  >{{ db.statusLabel }}</span>
                  <span
                    v-if="db.markerDotClass"
                    :data-testid="`inspector-db-marker-${db.id}`"
                    class="inline-block h-2 w-2 rounded-full"
                    :class="db.markerDotClass"
                    :title="db.markerLabel"
                  />
                  <FileText
                    v-if="db.hasNote"
                    :data-testid="`inspector-db-note-${db.id}`"
                    class="h-3 w-3 text-tejon-emerald-dark"
                    aria-hidden="true"
                  />
                  <ChevronRight class="h-3.5 w-3.5 text-slate-400 group-hover:text-tejon-emerald-dark" aria-hidden="true" />
                </div>
              </button>
              <button
                type="button"
                :data-testid="`map-add-db-basket-${db.id}`"
                :title="t('mapInspector.addDbBasketTitle')"
                :aria-label="t('mapInspector.addDbBasketAria', { name: db.name })"
                class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-tejon-emerald-dark bg-white text-tejon-emerald-dark hover:bg-emerald-50"
                @click="emit('add-database-basket', db.id, db.name)"
              >
                <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </div>
          </div>

          <details
            v-if="systemDatabases.length > 0"
            :open="Boolean(dbFilter.trim()) || userDatabases.length === 0"
            class="rounded-lg border border-slate-200 bg-slate-50/80 p-2"
          >
            <summary class="cursor-pointer select-none text-[11px] font-semibold text-slate-600">
              {{ t('mapInspector.systemDbsSummary', { count: systemDatabases.length }) }}
            </summary>
            <div class="mt-1.5 space-y-1.5">
              <div
                v-for="db in systemDatabases"
                :key="db.id"
                class="flex min-w-0 items-center gap-1.5"
              >
                <button
                  type="button"
                  :data-testid="`drill-db-${db.id}`"
                  :title="db.tooltip"
                  class="group flex min-w-0 flex-1 items-center gap-2 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-left transition hover:border-tejon-emerald hover:bg-emerald-50/50"
                  @click="emit('drill-db', db.id, db.name)"
                >
                  <Database class="h-3.5 w-3.5 shrink-0 text-slate-400" aria-hidden="true" />
                  <div class="min-w-0 flex-1">
                    <div class="flex min-w-0 items-center gap-1">
                      <span class="truncate font-medium text-slate-700">{{ db.name }}</span>
                      <span
                        v-if="db.appSuffix"
                        :data-testid="`inspector-db-app-${db.id}`"
                        class="truncate text-[10px] font-normal text-slate-500"
                      >({{ db.appSuffix }})</span>
                    </div>
                    <div v-if="db.notePreview" class="truncate text-[10px] text-slate-500">
                      {{ db.notePreview }}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-1">
                    <span
                      v-if="db.sizeLabel"
                      class="rounded bg-slate-100 px-1 py-0 font-mono text-[9px] font-semibold leading-4 text-slate-600"
                    >{{ db.sizeLabel }}</span>
                    <span
                      v-if="db.statusLabel"
                      :data-testid="`inspector-db-status-${db.id}`"
                      class="rounded border px-1 py-0 text-[9px] font-semibold leading-4"
                      :class="db.statusBadgeClass"
                    >{{ db.statusLabel }}</span>
                    <span
                      v-if="db.markerDotClass"
                      :data-testid="`inspector-db-marker-${db.id}`"
                      class="inline-block h-2 w-2 rounded-full"
                      :class="db.markerDotClass"
                      :title="db.markerLabel"
                    />
                    <FileText
                      v-if="db.hasNote"
                      :data-testid="`inspector-db-note-${db.id}`"
                      class="h-3 w-3 text-tejon-emerald-dark"
                      aria-hidden="true"
                    />
                    <ChevronRight class="h-3.5 w-3.5 text-slate-400 group-hover:text-tejon-emerald-dark" aria-hidden="true" />
                  </div>
                </button>
                <button
                  type="button"
                  :data-testid="`map-add-db-basket-${db.id}`"
                  :title="t('mapInspector.addDbBasketTitle')"
                  :aria-label="t('mapInspector.addDbBasketAria', { name: db.name })"
                  class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-tejon-emerald-dark bg-white text-tejon-emerald-dark hover:bg-emerald-50"
                  @click="emit('add-database-basket', db.id, db.name)"
                >
                  <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </div>
            </div>
          </details>
        </div>
      </div>

      <div v-if="selectedNode.type === 'database'" class="space-y-2">
        <button
          type="button"
          :data-testid="`map-add-db-basket-${selectedNode.id}`"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-database-basket', selectedNode.id, selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>
      </div>

      <div
        v-if="isTableLikeSelected"
        class="space-y-2"
      >
        <button
          type="button"
          :data-testid="`drill-er-${nodeObjectId(selectedNode)}`"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800"
          @click="emit('drill-er', nodeObjectId(selectedNode), selectedNode.label)"
        >
          <GitBranch class="h-3.5 w-3.5" />
          {{ t('mapInspector.openErBtn') }}
        </button>
        <button
          type="button"
          :data-testid="`open-cascade-${nodeObjectId(selectedNode)}`"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-amber-400 bg-amber-50 px-3 py-1.5 font-semibold text-amber-950 hover:bg-amber-100"
          @click="
            emit(
              'open-cascade',
              nodeObjectId(selectedNode),
              selectedNode.label,
              getStrData(selectedNode, 'database_id') || activeContext?.id || '',
              getStrData(selectedNode, 'database_name') || activeContext?.name || ''
            )
          "
        >
          <GitFork class="h-3.5 w-3.5" />
          {{ t('mapInspector.openCascadeBtn') }}
        </button>
        <button
          type="button"
          :data-testid="`map-add-object-basket-${nodeObjectId(selectedNode)}`"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-tejon-emerald-dark bg-white px-3 py-1.5 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
          @click="emit('add-object-basket', nodeObjectId(selectedNode), selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>
        <button
          v-if="canQuerySelectedTable"
          type="button"
          data-testid="map-create-query-btn"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50"
          @click="querySelectedTable"
        >
          <FileCode2 class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
          {{ t('mapInspector.queryTableBtn') }}
        </button>
        <CatalogColumnMetaList
          :columns="selectedTableColumns"
          :loading="loadingTableColumns"
          test-id="map-inspector-columns"
        />
      </div>
    </div>

    <div v-else-if="selectedEdge" class="space-y-2 text-xs">
      <div class="flex items-center justify-between gap-2">
        <span class="truncate font-bold text-tejon-navy">{{ selectedEdge.label || selectedEdge.id }}</span>
        <span
          class="shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold uppercase"
          :class="provenanceBadgeClass(selectedEdge.provenance)"
        >
          {{ selectedEdge.provenance }}
        </span>
      </div>
      <p class="rounded border border-slate-100 bg-slate-50 px-2.5 py-1.5 font-medium text-slate-700">
        {{ resolveNodeName(selectedEdge.source) }} → {{ resolveNodeName(selectedEdge.target) }}
      </p>
      <div
        v-if="selectedEdgeFkSummary"
        class="space-y-0.5 rounded border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-[11px]"
      >
        <p class="font-mono font-semibold text-tejon-navy">
          {{ t('mapInspector.fkColumnsLabel') }}: {{ selectedEdgeFkSummary.columns }}
        </p>
        <p v-if="selectedEdgeFkSummary.constraint" class="truncate text-slate-500">
          {{ t('mapInspector.fkConstraintLabel') }}: {{ selectedEdgeFkSummary.constraint }}
        </p>
      </div>
      <p v-if="selectedEdge.data?.notes" class="rounded bg-slate-50 p-2 text-slate-700">
        {{ selectedEdge.data.notes }}
      </p>
      <div
        v-if="selectedEdgeGroupedLabels.length > 1"
        data-testid="edge-grouped-labels"
        class="space-y-1 rounded border border-slate-200 bg-slate-50 p-2"
      >
        <p class="font-semibold text-slate-700">
          {{ t('mapInspector.groupedEdgesTitle', { count: selectedEdgeGroupedLabels.length }) }}
        </p>
        <ul class="list-disc space-y-0.5 pl-4 text-[11px] text-slate-600">
          <li v-for="(lbl, idx) in selectedEdgeGroupedLabels" :key="`gl-${idx}`">
            {{ lbl }}
          </li>
        </ul>
      </div>
      <button
        v-if="selectedEdgeLinkId"
        type="button"
        data-testid="map-add-edge-link-basket-btn"
        class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
        @click="emit('add-link-basket', selectedEdgeLinkId, selectedEdge.label || selectedEdgeLinkId)"
      >
        <Sparkles class="h-3.5 w-3.5" />
        {{ t('common.addToContext') }}
      </button>
      <button
        v-if="selectedEdge.provenance === 'manual' && typeof selectedEdge.data?.manual_link_id === 'string'"
        type="button"
        data-testid="delete-manual-link-btn"
        class="inline-flex items-center gap-1 rounded border border-red-200 bg-red-50 px-2.5 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-100"
        @click="emit('delete-manual-link', selectedEdge.data.manual_link_id)"
      >
        <Trash2 class="h-3.5 w-3.5" />
        {{ t('mapInspector.deleteManualLinkBtn') }}
      </button>
    </div>

    <div v-if="level === 2 && resolvedLevel2Objects.length > 0" class="space-y-1.5 border-t border-slate-200 pt-3 text-xs">
      <p class="font-semibold text-slate-700">{{ t('mapInspector.level2ObjectsHint') }}</p>
      <input
        v-if="resolvedLevel2Objects.length > 8"
        v-model="objectFilter"
        type="text"
        data-testid="inspector-objects-filter"
        :placeholder="t('mapInspector.filterObjectsPlaceholder')"
        class="w-full rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
      />
      <div class="max-h-48 space-y-1 overflow-y-auto pr-0.5">
        <button
          v-for="objNode in filteredLevel2Objects"
          :key="objNode.id"
          type="button"
          :data-testid="`drill-er-${objNode.id}`"
          class="flex w-full items-center justify-between rounded border border-slate-200 px-2.5 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
          @click="emit('drill-er', objNode.id, objNode.label)"
        >
          <span class="truncate font-medium text-tejon-navy">{{ objNode.label }}</span>
          <span class="shrink-0 text-[10px] text-slate-500">ER →</span>
        </button>
      </div>
    </div>

    <div class="space-y-1.5 border-t border-slate-200 pt-3 text-xs">
      <p class="font-semibold text-slate-700">{{ t('mapInspector.edgeProvenanceTitle') }}</p>
      <p v-if="edges.length === 0" class="text-slate-400">{{ t('mapInspector.noEdges') }}</p>
      <div class="max-h-48 space-y-1 overflow-y-auto pr-0.5">
        <button
          v-for="edge in edges"
          :key="edge.id"
          type="button"
          class="flex w-full items-center justify-between gap-2 rounded border border-slate-100 bg-slate-50 px-2 py-1 text-left transition hover:border-slate-300 hover:bg-slate-100"
          @click="emit('select-edge', edge)"
        >
          <span class="min-w-0 break-words text-[11px] text-slate-700">{{ edge.label || edge.id }}</span>
          <span
            class="shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold"
            :class="provenanceBadgeClass(edge.provenance)"
          >
            {{ edge.provenance }}
          </span>
        </button>
      </div>
    </div>
  </aside>
</template>
