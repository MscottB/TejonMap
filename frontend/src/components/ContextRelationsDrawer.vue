<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  GitBranch,
  Link2,
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
  X,
} from 'lucide-vue-next'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import type {
  ContextRelationDiscoveryResult,
  ContextRelationEdge,
  RelatedTableSuggestion,
} from '../types/api'

const props = defineProps<{
  discovery: ContextRelationDiscoveryResult | null
  loading: boolean
  busy?: boolean
  error?: string | null
  hasSelection: boolean
}>()

const emit = defineEmits<{
  (e: 'add-tables', items: Array<{ id: string; label: string }>): void
  (e: 'add-routines', items: Array<{ id: string; label: string }>): void
  (e: 'add-queries', items: Array<{ id: string; label: string }>): void
  (e: 'confirm-relation', edge: ContextRelationEdge): void
  (e: 'remove-virtual-relation', edge: ContextRelationEdge): void
  (e: 'dismiss-relation', edge: ContextRelationEdge): void
  (e: 'reset-dismissed'): void
  (e: 'refresh'): void
}>()

const { t } = useI18n()

const PAGE_SIZE = 50
const expanded = ref(false)
const activeTab = ref<'tables' | 'routines' | 'queries' | 'edges'>('tables')
const tableFilter = ref<'all' | 'fk_parent' | 'fk_child' | 'inferred' | 'routine_table'>('all')
const limits = reactive({ tables: PAGE_SIZE, routines: PAGE_SIZE, queries: PAGE_SIZE, edges: PAGE_SIZE })

const selectedTableIds = ref<string[]>([])
const selectedRoutineIds = ref<string[]>([])
const selectedQueryIds = ref<string[]>([])

const INFERRED_GROUPS = new Set(['virtual', 'routine_join', 'query_join', 'pk_match', 'name_match'])

const missingRoutineTables = computed(() => props.discovery?.missing_routine_tables ?? [])
const relatedTables = computed(() => props.discovery?.related_tables ?? [])
const relatedRoutines = computed(() => props.discovery?.related_routines ?? [])
const relatedQueries = computed(() => props.discovery?.related_queries ?? [])
const relationEdges = computed(() => props.discovery?.relations ?? [])
const dismissedCount = computed(() => props.discovery?.dismissed_count ?? 0)
const warnings = computed(() => props.discovery?.warnings ?? [])

function formatWarning(raw: string): string {
  if (raw.startsWith('join_parse_truncated|')) {
    const [, name = '', kb = '512'] = raw.split('|')
    return t('context.relationsJoinTruncatedWarn', { name, kb: kb || '512' })
  }
  return raw
}

const totalSuggestionsCount = computed(
  () => relatedTables.value.length + relatedRoutines.value.length + relatedQueries.value.length
)

const tableCounts = computed(() => {
  let fkParent = 0
  let fkChild = 0
  let inferred = 0
  let routineTable = 0
  for (const item of relatedTables.value) {
    if (item.group === 'fk_parent') fkParent++
    else if (item.group === 'fk_child') fkChild++
    else if (item.group === 'routine_table') routineTable++
    else if (INFERRED_GROUPS.has(item.group)) inferred++
  }
  return {
    all: relatedTables.value.length,
    fk_parent: fkParent,
    fk_child: fkChild,
    inferred,
    routine_table: routineTable,
  }
})

const filteredTables = computed<RelatedTableSuggestion[]>(() => {
  if (tableFilter.value === 'all') return relatedTables.value
  if (tableFilter.value === 'inferred') {
    return relatedTables.value.filter((item) => INFERRED_GROUPS.has(item.group))
  }
  return relatedTables.value.filter((item) => item.group === tableFilter.value)
})

watch(
  () => props.discovery,
  () => {
    limits.tables = limits.routines = limits.queries = limits.edges = PAGE_SIZE
    const validTables = new Set(relatedTables.value.map((x) => x.id))
    selectedTableIds.value = selectedTableIds.value.filter((id) => validTables.has(id))
    const validRoutines = new Set(relatedRoutines.value.map((x) => x.id))
    selectedRoutineIds.value = selectedRoutineIds.value.filter((id) => validRoutines.has(id))
    const validQueries = new Set(relatedQueries.value.map((x) => x.id))
    selectedQueryIds.value = selectedQueryIds.value.filter((id) => validQueries.has(id))
  }
)

watch(tableFilter, () => {
  limits.tables = PAGE_SIZE
})

function toggleId(list: string[], id: string): string[] {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id]
}

function toggleAllVisibleTables(): void {
  const visibleIds = filteredTables.value.slice(0, limits.tables).map((item) => item.id)
  if (visibleIds.length === 0) return
  const allSelected = visibleIds.every((id) => selectedTableIds.value.includes(id))
  if (allSelected) {
    const visibleSet = new Set(visibleIds)
    selectedTableIds.value = selectedTableIds.value.filter((id) => !visibleSet.has(id))
  } else {
    const merged = new Set([...selectedTableIds.value, ...visibleIds])
    selectedTableIds.value = Array.from(merged)
  }
}

function handleAddMissingRoutineTables(): void {
  const items = missingRoutineTables.value.map((item) => ({ id: item.id, label: item.label }))
  if (items.length > 0) {
    emit('add-tables', items)
  }
}

function handleAddSelectedTables(): void {
  const selectedSet = new Set(selectedTableIds.value)
  const items = relatedTables.value
    .filter((item) => selectedSet.has(item.id))
    .map((item) => ({ id: item.id, label: item.label }))
  if (items.length > 0) {
    emit('add-tables', items)
    selectedTableIds.value = []
  }
}

function handleAddSelectedRoutines(): void {
  const selectedSet = new Set(selectedRoutineIds.value)
  const items = relatedRoutines.value
    .filter((item) => selectedSet.has(item.id))
    .map((item) => ({ id: item.id, label: item.label }))
  if (items.length > 0) {
    emit('add-routines', items)
    selectedRoutineIds.value = []
  }
}

function handleAddSelectedQueries(): void {
  const selectedSet = new Set(selectedQueryIds.value)
  const items = relatedQueries.value
    .filter((item) => selectedSet.has(item.id))
    .map((item) => ({ id: item.id, label: item.title }))
  if (items.length > 0) {
    emit('add-queries', items)
    selectedQueryIds.value = []
  }
}

function groupLabel(group: string): string {
  switch (group) {
    case 'fk_parent':
      return t('context.relationsGroupFkParent')
    case 'fk_child':
      return t('context.relationsGroupFkChild')
    case 'virtual':
      return t('context.relationsGroupVirtual')
    case 'routine_join':
      return t('context.relationsGroupRoutineJoin')
    case 'query_join':
      return t('context.relationsGroupQueryJoin')
    case 'pk_match':
      return t('context.relationsGroupPkMatch')
    case 'name_match':
      return t('context.relationsGroupNameMatch')
    case 'routine_table':
      return t('context.relationsGroupRoutineTable')
    default:
      return group
  }
}

function groupBadgeClass(group: string): string {
  switch (group) {
    case 'fk_parent':
    case 'fk_child':
      return 'bg-indigo-100 text-indigo-800'
    case 'virtual':
      return 'bg-emerald-100 text-emerald-800'
    case 'routine_table':
      return 'bg-sky-100 text-sky-900'
    default:
      return 'bg-amber-100 text-amber-900'
  }
}

function routineReasonLabel(reason: string): string {
  switch (reason) {
    case 'references_table':
      return t('context.relationsRoutineRefsTable')
    case 'called_by_routine':
      return t('context.relationsRoutineCalledBy')
    case 'calls_routine':
      return t('context.relationsRoutineCalls')
    default:
      return reason
  }
}

function edgeSourceLabel(source: string): string {
  switch (source) {
    case 'virtual':
      return t('context.relationsGroupVirtual')
    case 'routine_join':
      return t('context.relationsGroupRoutineJoin')
    case 'query_join':
      return t('context.relationsGroupQueryJoin')
    case 'pk_match':
      return t('context.relationsGroupPkMatch')
    case 'name_match':
      return t('context.relationsGroupNameMatch')
    default:
      return source
  }
}
</script>

<template>
  <div class="space-y-2 border-t border-slate-200 pt-3 text-xs">
    <div
      v-if="warnings.length > 0"
      data-testid="relations-warnings-banner"
      role="status"
      class="space-y-1 rounded-lg border border-amber-300 bg-amber-50 p-2.5 text-[11px] text-amber-950"
    >
      <div v-for="(w, idx) in warnings" :key="`${idx}-${w}`" class="flex items-start gap-1.5">
        <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-700" aria-hidden="true" />
        <p class="leading-snug">{{ formatWarning(w) }}</p>
      </div>
    </div>

    <!-- Missing SP tables 1-click banner -->
    <div
      v-if="missingRoutineTables.length > 0"
      data-testid="missing-routine-tables-banner"
      class="space-y-1.5 rounded-lg border border-amber-300 bg-amber-50 p-2.5 text-[11px] text-amber-950"
    >
      <div class="flex items-start gap-1.5">
        <AlertTriangle class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-700" aria-hidden="true" />
        <p class="leading-snug">
          {{ t('context.relationsMissingSpTablesNotice', { count: missingRoutineTables.length }) }}
        </p>
      </div>
      <button
        type="button"
        data-testid="add-missing-routine-tables-btn"
        :disabled="busy"
        class="inline-flex items-center gap-1 rounded-md bg-amber-700 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-amber-800 disabled:opacity-45"
        @click="handleAddMissingRoutineTables"
      >
        <Plus class="h-3 w-3" aria-hidden="true" />
        {{ t('context.relationsAddMissingSpTablesBtn', { count: missingRoutineTables.length }) }}
      </button>
    </div>

    <!-- Collapsible Relations Drawer -->
    <div class="rounded-lg border border-slate-200 bg-slate-50/70">
      <div class="flex items-center justify-between gap-1 px-2.5 py-2">
        <button
          type="button"
          data-testid="toggle-relations-panel-btn"
          :disabled="!hasSelection"
          :aria-expanded="expanded"
          :title="!hasSelection ? t('context.relationsNeedsSelection') : undefined"
          class="flex min-w-0 flex-1 items-center gap-1.5 text-left font-semibold text-tejon-navy disabled:cursor-not-allowed disabled:opacity-45"
          @click="expanded = !expanded"
        >
          <ChevronDown v-if="expanded" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <ChevronRight v-else class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <GitBranch class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
          <span class="truncate">
            {{ t('context.relationsDrawerTitle', { count: totalSuggestionsCount }) }}
          </span>
          <span
            v-if="relationEdges.length > 0"
            class="shrink-0 rounded-full bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-800"
          >
            {{ relationEdges.length }} {{ t('context.relationsEdgesShort') }}
          </span>
        </button>

        <button
          v-if="hasSelection"
          type="button"
          data-testid="refresh-relations-btn"
          :disabled="loading"
          :aria-label="t('context.relationsRefreshAria')"
          :title="t('context.relationsRefreshAria')"
          class="rounded p-1 text-slate-500 hover:bg-slate-200 hover:text-tejon-navy disabled:opacity-45"
          @click="emit('refresh')"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="loading ? 'animate-spin' : ''" aria-hidden="true" />
        </button>
      </div>

      <div v-if="expanded && hasSelection" data-testid="relations-drawer-body" class="space-y-2 border-t border-slate-200 bg-white p-2.5">
        <p v-if="error" role="alert" class="rounded bg-red-50 px-2 py-1 text-[11px] text-red-700">
          {{ error }}
        </p>

        <p v-else-if="loading && !discovery" class="py-2 text-center text-[11px] text-slate-500">
          {{ t('context.relationsLoading') }}
        </p>

        <template v-else>
          <!-- Sub-tabs -->
          <div class="grid grid-cols-4 gap-1 rounded-lg bg-slate-100 p-0.5 text-[11px]" role="tablist">
            <button
              type="button"
              role="tab"
              data-testid="relations-tab-tables"
              :aria-selected="activeTab === 'tables'"
              class="rounded-md px-1.5 py-1 text-center font-semibold transition"
              :class="activeTab === 'tables' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
              @click="activeTab = 'tables'"
            >
              {{ t('context.relationsTabTables', { count: relatedTables.length }) }}
            </button>
            <button
              type="button"
              role="tab"
              data-testid="relations-tab-routines"
              :aria-selected="activeTab === 'routines'"
              class="rounded-md px-1.5 py-1 text-center font-semibold transition"
              :class="activeTab === 'routines' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
              @click="activeTab = 'routines'"
            >
              {{ t('context.relationsTabRoutines', { count: relatedRoutines.length }) }}
            </button>
            <button
              type="button"
              role="tab"
              data-testid="relations-tab-queries"
              :aria-selected="activeTab === 'queries'"
              class="rounded-md px-1.5 py-1 text-center font-semibold transition"
              :class="activeTab === 'queries' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
              @click="activeTab = 'queries'"
            >
              {{ t('context.relationsTabQueries', { count: relatedQueries.length }) }}
            </button>
            <button
              type="button"
              role="tab"
              data-testid="relations-tab-edges"
              :aria-selected="activeTab === 'edges'"
              class="rounded-md px-1.5 py-1 text-center font-semibold transition"
              :class="activeTab === 'edges' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
              @click="activeTab = 'edges'"
            >
              {{ t('context.relationsTabEdges', { count: relationEdges.length }) }}
            </button>
          </div>

          <!-- Tab: Tables -->
          <div v-if="activeTab === 'tables'" class="space-y-2">
            <div class="flex flex-wrap gap-1 text-[10px]">
              <button
                v-for="pill in [
                  { id: 'all', label: t('context.relationsFilterAll'), count: tableCounts.all },
                  { id: 'fk_parent', label: t('context.relationsFilterFkParent'), count: tableCounts.fk_parent },
                  { id: 'fk_child', label: t('context.relationsFilterFkChild'), count: tableCounts.fk_child },
                  { id: 'inferred', label: t('context.relationsFilterInferred'), count: tableCounts.inferred },
                  { id: 'routine_table', label: t('context.relationsFilterRoutineTable'), count: tableCounts.routine_table },
                ]"
                :key="pill.id"
                type="button"
                :data-testid="`relations-filter-${pill.id}`"
                class="rounded-full border px-2 py-0.5 font-semibold transition"
                :class="
                  tableFilter === pill.id
                    ? 'border-tejon-navy bg-tejon-navy text-white'
                    : 'border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100'
                "
                @click="tableFilter = pill.id as typeof tableFilter"
              >
                {{ pill.label }} ({{ pill.count }})
              </button>
            </div>

            <p v-if="filteredTables.length === 0" class="py-2 text-center text-[11px] text-slate-500">
              {{ t('context.relationsNoTables') }}
            </p>

            <template v-else>
              <div class="flex items-center justify-between gap-2 text-[11px]">
                <button
                  type="button"
                  data-testid="relations-select-all-tables-btn"
                  class="font-semibold text-tejon-emerald-dark hover:underline"
                  @click="toggleAllVisibleTables"
                >
                  {{ t('context.relationsSelectAllVisible') }}
                </button>
                <button
                  type="button"
                  data-testid="add-selected-related-tables-btn"
                  :disabled="busy || selectedTableIds.length === 0"
                  class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
                  @click="handleAddSelectedTables"
                >
                  <Plus class="h-3 w-3" aria-hidden="true" />
                  {{ t('context.relationsAddSelectedBtn', { count: selectedTableIds.length }) }}
                </button>
              </div>

              <div class="max-h-52 space-y-1 overflow-y-auto pr-0.5">
                <label
                  v-for="item in filteredTables.slice(0, limits.tables)"
                  :key="`${item.id}:${item.group}`"
                  class="flex cursor-pointer items-start gap-2 rounded border border-slate-200 bg-slate-50/70 px-2 py-1.5 hover:bg-emerald-50/40"
                >
                  <input
                    type="checkbox"
                    :checked="selectedTableIds.includes(item.id)"
                    class="mt-0.5 rounded border-slate-300 text-tejon-emerald"
                    @change="selectedTableIds = toggleId(selectedTableIds, item.id)"
                  />
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center justify-between gap-1">
                      <span class="truncate font-semibold text-tejon-navy">{{ item.label }}</span>
                      <span
                        class="shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-semibold"
                        :class="groupBadgeClass(item.group)"
                      >
                        {{ groupLabel(item.group) }}
                      </span>
                    </div>
                    <p class="truncate text-[10px] text-slate-500">
                      {{ item.database_name }}<span v-if="item.evidence"> · {{ item.evidence }}</span>
                    </p>
                  </div>
                </label>
                <ExplorerShowMoreButton
                  :shown="limits.tables"
                  :total="filteredTables.length"
                  test-id="relations-more-tables"
                  @more="limits.tables += PAGE_SIZE"
                />
              </div>
            </template>
          </div>

          <!-- Tab: Routines -->
          <div v-else-if="activeTab === 'routines'" class="space-y-2">
            <p v-if="relatedRoutines.length === 0" class="py-2 text-center text-[11px] text-slate-500">
              {{ t('context.relationsNoRoutines') }}
            </p>
            <template v-else>
              <div class="flex justify-end">
                <button
                  type="button"
                  data-testid="add-selected-related-routines-btn"
                  :disabled="busy || selectedRoutineIds.length === 0"
                  class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
                  @click="handleAddSelectedRoutines"
                >
                  <Plus class="h-3 w-3" aria-hidden="true" />
                  {{ t('context.relationsAddSelectedBtn', { count: selectedRoutineIds.length }) }}
                </button>
              </div>
              <div class="max-h-52 space-y-1 overflow-y-auto pr-0.5">
                <label
                  v-for="rt in relatedRoutines.slice(0, limits.routines)"
                  :key="rt.id"
                  class="flex cursor-pointer items-start gap-2 rounded border border-slate-200 bg-slate-50/70 px-2 py-1.5 hover:bg-indigo-50/40"
                >
                  <input
                    type="checkbox"
                    :checked="selectedRoutineIds.includes(rt.id)"
                    class="mt-0.5 rounded border-slate-300 text-tejon-emerald"
                    @change="selectedRoutineIds = toggleId(selectedRoutineIds, rt.id)"
                  />
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-1">
                      <span class="truncate font-semibold text-tejon-navy">{{ rt.label }}</span>
                      <span class="shrink-0 rounded-full bg-indigo-100 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800">
                        {{ routineReasonLabel(rt.reason) }}
                      </span>
                    </div>
                    <p class="truncate text-[10px] text-slate-500">
                      {{ rt.database_name }} · {{ rt.routine_type }}<span v-if="rt.evidence"> · {{ rt.evidence }}</span>
                    </p>
                  </div>
                </label>
                <ExplorerShowMoreButton
                  :shown="limits.routines"
                  :total="relatedRoutines.length"
                  test-id="relations-more-routines"
                  @more="limits.routines += PAGE_SIZE"
                />
              </div>
            </template>
          </div>

          <!-- Tab: Saved Queries -->
          <div v-else-if="activeTab === 'queries'" class="space-y-2">
            <p v-if="relatedQueries.length === 0" class="py-2 text-center text-[11px] text-slate-500">
              {{ t('context.relationsNoQueries') }}
            </p>
            <template v-else>
              <div class="flex justify-end">
                <button
                  type="button"
                  data-testid="add-selected-related-queries-btn"
                  :disabled="busy || selectedQueryIds.length === 0"
                  class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
                  @click="handleAddSelectedQueries"
                >
                  <Plus class="h-3 w-3" aria-hidden="true" />
                  {{ t('context.relationsAddSelectedBtn', { count: selectedQueryIds.length }) }}
                </button>
              </div>
              <div class="max-h-52 space-y-1 overflow-y-auto pr-0.5">
                <label
                  v-for="sq in relatedQueries.slice(0, limits.queries)"
                  :key="sq.id"
                  class="flex cursor-pointer items-start gap-2 rounded border border-slate-200 bg-slate-50/70 px-2 py-1.5 hover:bg-teal-50/40"
                >
                  <input
                    type="checkbox"
                    :checked="selectedQueryIds.includes(sq.id)"
                    class="mt-0.5 rounded border-slate-300 text-tejon-emerald"
                    @change="selectedQueryIds = toggleId(selectedQueryIds, sq.id)"
                  />
                  <div class="min-w-0 flex-1">
                    <p class="truncate font-semibold text-tejon-navy">{{ sq.title }}</p>
                    <p class="truncate text-[10px] text-slate-500">
                      {{ sq.database_name }} · {{ sq.matched_table }}
                    </p>
                  </div>
                </label>
                <ExplorerShowMoreButton
                  :shown="limits.queries"
                  :total="relatedQueries.length"
                  test-id="relations-more-queries"
                  @more="limits.queries += PAGE_SIZE"
                />
              </div>
            </template>
          </div>

          <!-- Tab: Inferred / Virtual Relation Edges -->
          <div v-else class="space-y-2">
            <p v-if="relationEdges.length === 0" class="py-2 text-center text-[11px] text-slate-500">
              {{ t('context.relationsNoEdges') }}
            </p>
            <div v-else class="max-h-56 space-y-1.5 overflow-y-auto pr-0.5">
              <div
                v-for="edge in relationEdges.slice(0, limits.edges)"
                :key="edge.key"
                class="space-y-1 rounded border p-2 text-[11px]"
                :class="edge.confirmed ? 'border-emerald-200 bg-emerald-50/40' : 'border-slate-200 bg-slate-50/70'"
              >
                <div class="flex flex-wrap items-center justify-between gap-1">
                  <span class="inline-flex items-center gap-1 font-mono text-[10px] font-semibold text-tejon-navy">
                    <Link2 class="h-3 w-3 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
                    {{ edge.src_object_name }}.{{ edge.src_column }} → {{ edge.dst_object_name }}.{{ edge.dst_column }}
                  </span>
                  <span
                    class="rounded-full px-1.5 py-0.5 text-[10px] font-semibold"
                    :class="edge.confirmed ? 'bg-emerald-100 text-emerald-800' : 'bg-amber-100 text-amber-900'"
                  >
                    {{ edgeSourceLabel(edge.source) }} · {{ edge.confidence }}
                  </span>
                </div>

                <p v-if="edge.evidence" class="text-[10px] text-slate-600">{{ edge.evidence }}</p>
                <p v-if="edge.join_snippet" class="truncate rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-700">
                  {{ edge.join_snippet }}
                </p>

                <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
                  <template v-if="!edge.confirmed">
                    <button
                      type="button"
                      :data-testid="`confirm-virtual-rel-${edge.key}`"
                      :disabled="busy"
                      class="inline-flex items-center gap-1 rounded border border-emerald-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-emerald-800 hover:bg-emerald-50 disabled:opacity-45"
                      @click="emit('confirm-relation', edge)"
                    >
                      <Check class="h-3 w-3" aria-hidden="true" />
                      {{ t('context.relationsConfirmVirtualBtn') }}
                    </button>
                    <button
                      type="button"
                      :data-testid="`dismiss-inferred-rel-${edge.key}`"
                      :disabled="busy"
                      class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-600 hover:bg-red-50 hover:text-red-700 disabled:opacity-45"
                      @click="emit('dismiss-relation', edge)"
                    >
                      <X class="h-3 w-3" aria-hidden="true" />
                      {{ t('context.relationsDismissBtn') }}
                    </button>
                  </template>
                  <template v-else>
                    <span class="inline-flex items-center gap-1 text-[10px] font-semibold text-emerald-800">
                      <Check class="h-3 w-3" aria-hidden="true" />
                      {{ t('context.relationsConfirmedBadge') }}
                    </span>
                    <button
                      v-if="edge.dependency_id"
                      type="button"
                      :data-testid="`remove-virtual-rel-${edge.key}`"
                      :disabled="busy"
                      class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-600 hover:bg-red-50 hover:text-red-700 disabled:opacity-45"
                      @click="emit('remove-virtual-relation', edge)"
                    >
                      <Trash2 class="h-3 w-3" aria-hidden="true" />
                      {{ t('context.relationsRemoveVirtualBtn') }}
                    </button>
                  </template>
                </div>
              </div>
              <ExplorerShowMoreButton
                :shown="limits.edges"
                :total="relationEdges.length"
                test-id="relations-more-edges"
                @more="limits.edges += PAGE_SIZE"
              />
            </div>

            <div
              v-if="dismissedCount > 0"
              class="flex items-center justify-between gap-2 border-t border-slate-200 pt-1.5 text-[11px]"
            >
              <span class="text-slate-500">
                {{ t('context.relationsDismissedCount', { count: dismissedCount }) }}
              </span>
              <button
                type="button"
                data-testid="reset-dismissed-rels-btn"
                :disabled="busy"
                class="inline-flex items-center gap-1 font-semibold text-tejon-navy hover:underline disabled:opacity-45"
                @click="emit('reset-dismissed')"
              >
                <RotateCcw class="h-3 w-3" aria-hidden="true" />
                {{ t('context.relationsResetDismissedBtn') }}
              </button>
            </div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>
