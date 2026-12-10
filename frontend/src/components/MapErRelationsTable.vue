<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowDownUp, Plus, Search } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { GraphEdge, GraphNode } from '../types/api'
import {
  buildErRelationRows,
  filterErRelationRows,
  type ErRelationDirection,
  type ErRelationRow,
  type ErRowDirection,
} from '../utils/erViews'

const props = defineProps<{
  nodes: GraphNode[]
  edges: GraphEdge[]
  selectedObjectIds: string[]
  selectedEdgeId: string | null
  /** FK relations in the whole database; undefined when the database totals are unknown. */
  databaseFkCount?: number
}>()

const PAGE_SIZE = 100

const emit = defineEmits<{
  (e: 'select-edge', edge: GraphEdge): void
  (e: 'select-node', node: GraphNode): void
  (e: 'add-focus-object', node: GraphNode): void
}>()

const { t } = useI18n()

const query = ref('')
const directionFilter = ref<ErRelationDirection>('all')
const sortBy = ref<'sourceLabel' | 'targetLabel' | 'constraintName'>('sourceLabel')
const sortAsc = ref(true)

const nodeById = computed(() => new Map(props.nodes.map((n) => [n.id, n])))
const selectedSet = computed(() => new Set(props.selectedObjectIds))

const allRows = computed(() =>
  buildErRelationRows(props.nodes, props.edges, props.selectedObjectIds)
)

const filteredRows = computed<ErRelationRow[]>(() => {
  const rows = filterErRelationRows(allRows.value, directionFilter.value, query.value)
  const field = sortBy.value
  const dir = sortAsc.value ? 1 : -1
  return [...rows].sort((a, b) => a[field].localeCompare(b[field]) * dir)
})

const page = ref(0)
const pageCount = computed(() => Math.max(1, Math.ceil(filteredRows.value.length / PAGE_SIZE)))
const pagedRows = computed(() =>
  filteredRows.value.slice(page.value * PAGE_SIZE, (page.value + 1) * PAGE_SIZE)
)
watch([query, directionFilter, () => allRows.value.length], () => {
  page.value = 0
})

function toggleSort(field: 'sourceLabel' | 'targetLabel' | 'constraintName'): void {
  if (sortBy.value === field) {
    sortAsc.value = !sortAsc.value
  } else {
    sortBy.value = field
    sortAsc.value = true
  }
}

function directionBadgeClass(dir: ErRowDirection): string {
  switch (dir) {
    case 'incoming':
      return 'bg-sky-50 text-sky-800 border-sky-200'
    case 'outgoing':
      return 'bg-emerald-50 text-emerald-800 border-emerald-200'
    case 'between_focus':
      return 'bg-indigo-50 text-indigo-800 border-indigo-200'
    default:
      return 'bg-slate-100 text-slate-600 border-slate-200'
  }
}

function directionBadgeLabel(dir: ErRowDirection): string {
  switch (dir) {
    case 'incoming':
      return t('map.erRelationsBadgeIncoming')
    case 'outgoing':
      return t('map.erRelationsBadgeOutgoing')
    case 'between_focus':
      return t('map.erRelationsBadgeBetween')
    default:
      return t('map.erRelationsBadgeNeighbor')
  }
}

function expandableNode(row: ErRelationRow): GraphNode | null {
  if (!selectedSet.value.has(row.sourceId)) {
    return nodeById.value.get(row.sourceId) ?? null
  }
  if (!selectedSet.value.has(row.targetId)) {
    return nodeById.value.get(row.targetId) ?? null
  }
  return null
}

function clickTable(tableId: string): void {
  const node = nodeById.value.get(tableId)
  if (node) emit('select-node', node)
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col bg-white">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-slate-50/70 px-3 py-2 text-xs">
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative">
          <Search class="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
          <input
            v-model="query"
            type="text"
            data-testid="er-relations-filter"
            :placeholder="t('map.erRelationsFilterPlaceholder')"
            class="w-56 rounded-md border border-slate-300 bg-white py-1 pl-7 pr-2 text-[11px] focus:border-tejon-emerald focus:outline-none sm:w-64"
          />
        </div>

        <div class="inline-flex overflow-hidden rounded-md border border-slate-300 bg-white text-[11px]">
          <button
            v-for="dir in (['all', 'incoming', 'outgoing'] as const)"
            :key="dir"
            type="button"
            :data-testid="`er-relations-dir-${dir}`"
            class="px-2.5 py-1 font-medium transition"
            :class="
              directionFilter === dir
                ? 'bg-tejon-navy text-white'
                : 'text-slate-600 hover:bg-slate-100'
            "
            @click="directionFilter = dir"
          >
            {{
              dir === 'all'
                ? t('map.erRelationsDirAll')
                : dir === 'incoming'
                  ? t('map.erRelationsDirIncoming')
                  : t('map.erRelationsDirOutgoing')
            }}
          </button>
        </div>
      </div>

      <span class="text-[11px] font-medium text-slate-500">
        {{ t('map.erRelationsCount', { shown: filteredRows.length, total: allRows.length }) }}
      </span>
    </div>

    <div class="min-h-0 flex-1 overflow-auto">
      <div
        v-if="filteredRows.length === 0"
        data-testid="er-relations-empty"
        class="flex h-full items-center justify-center px-6 text-center text-xs text-slate-500"
      >
        {{
          allRows.length > 0 || databaseFkCount === undefined
            ? t('map.erRelationsEmpty')
            : databaseFkCount === 0
              ? t('map.erNoFkInDatabase')
              : t('map.erNoFkInSelection', { fks: databaseFkCount })
        }}
      </div>

      <table
        v-else
        data-testid="er-relations-table"
        class="w-full border-collapse text-left text-xs"
      >
        <thead class="sticky top-0 z-10 border-b border-slate-200 bg-slate-50 text-[11px] font-semibold text-slate-600">
          <tr>
            <th class="px-3 py-2">{{ t('map.erRelationsColDirection') }}</th>
            <th class="px-3 py-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 hover:text-tejon-navy"
                @click="toggleSort('sourceLabel')"
              >
                {{ t('map.erRelationsColSource') }}
                <ArrowDownUp class="h-3 w-3 text-slate-400" />
              </button>
            </th>
            <th class="px-3 py-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 hover:text-tejon-navy"
                @click="toggleSort('targetLabel')"
              >
                {{ t('map.erRelationsColTarget') }}
                <ArrowDownUp class="h-3 w-3 text-slate-400" />
              </button>
            </th>
            <th class="px-3 py-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 hover:text-tejon-navy"
                @click="toggleSort('constraintName')"
              >
                {{ t('map.erRelationsColConstraint') }}
                <ArrowDownUp class="h-3 w-3 text-slate-400" />
              </button>
            </th>
            <th class="px-3 py-2 text-right">{{ t('map.erRelationsColActions') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr
            v-for="row in pagedRows"
            :key="row.id"
            :data-testid="`er-relation-row-${row.id}`"
            class="cursor-pointer transition hover:bg-emerald-50/40"
            :class="selectedEdgeId === row.id ? 'bg-emerald-50/70' : ''"
            @click="emit('select-edge', row.edge)"
          >
            <td class="whitespace-nowrap px-3 py-2">
              <span
                class="inline-flex rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                :class="directionBadgeClass(row.direction)"
              >
                {{ directionBadgeLabel(row.direction) }}
              </span>
            </td>
            <td class="px-3 py-2">
              <button
                type="button"
                class="font-semibold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                @click.stop="clickTable(row.sourceId)"
              >
                {{ row.sourceLabel }}
              </button>
              <span v-if="row.sourceColumn" class="ml-1.5 rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-700">
                {{ row.sourceColumn }}
              </span>
            </td>
            <td class="px-3 py-2">
              <span class="mr-1 text-slate-400">→</span>
              <button
                type="button"
                class="font-semibold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                @click.stop="clickTable(row.targetId)"
              >
                {{ row.targetLabel }}
              </button>
              <span v-if="row.targetColumn" class="ml-1.5 rounded bg-amber-50 px-1.5 py-0.5 font-mono text-[10px] text-amber-800">
                {{ row.targetColumn }}
              </span>
            </td>
            <td class="max-w-[220px] truncate px-3 py-2 font-mono text-[11px] text-slate-500" :title="row.constraintName">
              {{ row.constraintName || '—' }}
            </td>
            <td class="whitespace-nowrap px-3 py-2 text-right">
              <button
                v-if="expandableNode(row)"
                type="button"
                :data-testid="`er-relation-expand-${row.id}`"
                class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50 hover:text-tejon-emerald-dark"
                @click.stop="emit('add-focus-object', expandableNode(row)!)"
              >
                <Plus class="h-3 w-3" />
                {{ t('map.erRelationsExpandBtn') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-if="pageCount > 1"
      class="flex items-center justify-end gap-2 border-t border-slate-200 bg-slate-50/70 px-3 py-1.5 text-[11px] text-slate-600"
    >
      <button
        type="button"
        data-testid="er-relations-prev"
        class="rounded border border-slate-300 bg-white px-2 py-0.5 font-medium hover:bg-slate-100 disabled:opacity-40"
        :disabled="page === 0"
        @click="page -= 1"
      >
        {{ t('map.erPagePrev') }}
      </button>
      <span data-testid="er-relations-page">{{ t('map.erRelationsPage', { page: page + 1, pages: pageCount }) }}</span>
      <button
        type="button"
        data-testid="er-relations-next"
        class="rounded border border-slate-300 bg-white px-2 py-0.5 font-medium hover:bg-slate-100 disabled:opacity-40"
        :disabled="page >= pageCount - 1"
        @click="page += 1"
      >
        {{ t('map.erPageNext') }}
      </button>
    </div>
  </div>
</template>
