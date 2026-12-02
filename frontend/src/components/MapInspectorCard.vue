<script setup lang="ts">
import { computed, ref } from 'vue'
import { GitBranch, Link2, Sparkles, Trash2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { provenanceBadgeClass } from '../utils/graphLayout'
import type { DBObjectRecord, GraphEdge, GraphNode } from '../types/api'

const props = defineProps<{
  level: 1 | 2 | 3
  nodesCount: number
  edges: GraphEdge[]
  selectedNode: GraphNode | null
  selectedEdge: GraphEdge | null
  level2TableNodes: GraphNode[]
  nodeLabelsById: Record<string, string>
  dbCatalogObjects?: DBObjectRecord[]
}>()

const emit = defineEmits<{
  (e: 'open-manual-link', node: GraphNode): void
  (e: 'drill-db', dbId: string, dbName: string): void
  (e: 'drill-er', objectId: string, label?: string): void
  (e: 'delete-manual-link', manualLinkId: string): void
  (e: 'add-server-basket', id: string, label: string): void
  (e: 'add-database-basket', id: string, label: string): void
  (e: 'add-object-basket', id: string, label: string): void
  (e: 'add-link-basket', id: string, label: string): void
  (e: 'select-edge', edge: GraphEdge): void
}>()

const { t } = useI18n()
const objectFilter = ref('')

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
        <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
          {{ selectedNode.type }}
        </span>
        <h4 class="mt-1 text-sm font-bold text-tejon-navy">{{ selectedNode.label }}</h4>
      </div>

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

      <div v-if="selectedNode.type === 'server'" class="space-y-2">
        <button
          type="button"
          data-testid="map-add-server-basket-btn"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-server-basket', selectedNode.id, selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>

        <p class="font-semibold text-slate-700">{{ t('mapInspector.dbsHint') }}</p>
        <div v-if="nodeDatabases(selectedNode).length === 0" class="text-slate-500">
          {{ t('mapInspector.noDbs') }}
        </div>
        <div class="max-h-60 space-y-1.5 overflow-y-auto pr-0.5">
          <div
            v-for="db in nodeDatabases(selectedNode)"
            :key="db.id"
            class="flex items-center gap-1.5"
          >
            <button
              type="button"
              :data-testid="`drill-db-${db.id}`"
              class="flex flex-1 items-center justify-between rounded-lg border border-slate-200 px-2.5 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
              @click="emit('drill-db', db.id, db.name)"
            >
              <span class="truncate font-medium text-tejon-navy">{{ db.name }}</span>
              <span class="shrink-0 text-[10px] text-slate-500">{{ t('mapInspector.level2Arrow') }}</span>
            </button>
            <button
              type="button"
              :data-testid="`map-add-db-basket-${db.id}`"
              :title="t('mapInspector.addDbBasketTitle')"
              class="shrink-0 rounded-lg border border-tejon-emerald-dark bg-white px-2 py-1.5 text-[11px] font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
              @click="emit('add-database-basket', db.id, db.name)"
            >
              {{ t('common.addToContext') }}
            </button>
          </div>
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
          :data-testid="`map-add-object-basket-${nodeObjectId(selectedNode)}`"
          class="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-tejon-emerald-dark bg-white px-3 py-1.5 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
          @click="emit('add-object-basket', nodeObjectId(selectedNode), selectedNode.label)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('common.addToContext') }}
        </button>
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
          <span class="truncate text-[11px] text-slate-700">{{ edge.label || edge.id }}</span>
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
