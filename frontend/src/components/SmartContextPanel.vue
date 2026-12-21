<script setup lang="ts">
import { BrainCircuit, Search } from 'lucide-vue-next'
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import { useI18n, type MessageKey } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { CONTEXT_BUDGET_TIERS } from '../utils/contextPrompts'
import { dbStatusBilingualTerms, extractDatabaseStatus, type DatabaseStatus } from '../utils/dbStatus'
import { bookmarkSortRank, extractMarkerType, type MarkerType } from '../utils/markers'
import {
  getApi,
  type CatalogBookmarkRecord,
  type DatabaseRecord,
  type ServerView,
  type SmartContextHit,
  type SmartContextResult,
} from '../types/api'

const emit = defineEmits<{
  (e: 'apply', result: SmartContextResult, mode: 'replace' | 'merge'): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()

const queryText = ref('')
const mode = ref<'query' | 'sql_code'>('query')
const selectedDbId = ref('')
const dbFilter = ref('')
const includeFkNeighbors = ref(true)
const includeInferredRelations = ref(true)
const includeRoutines = ref(true)
const includeSavedQueries = ref(true)
const searching = ref(false)
const error = ref<string | null>(null)
const result = ref<SmartContextResult | null>(null)
const selectedItemKeys = ref<string[]>([])

const dbBookmarksById = ref<Record<string, CatalogBookmarkRecord>>({})
const dbOptions = ref<Array<{ id: string; label: string; serverId: string; dbName: string }>>([])
const dbOptionsError = ref<string | null>(null)
let dbOptionsSeq = 0
let searchSeq = 0

function itemKey(item: Pick<SmartContextHit, 'kind' | 'id'>): string {
  return `${item.kind}:${item.id}`
}

function dbStatusLabel(status: DatabaseStatus): string {
  return t(`logbook.dbStatus_${status}` as MessageKey)
}

function formatDbOptionLabel(opt: { id: string; label: string }): string {
  const bm = dbBookmarksById.value[opt.id]
  const marker = extractMarkerType(bm?.tags) as MarkerType | ''
  const status = extractDatabaseStatus(bm?.tags) as DatabaseStatus | ''
  const prefix = bm?.is_favorite ? '★ ' : marker ? '● ' : ''
  const suffix = status ? ` [${dbStatusLabel(status)}]` : ''
  return `${prefix}${opt.label}${suffix}`
}

const filteredDbOptions = computed(() => {
  const needle = dbFilter.value.trim().toLowerCase()
  const sorted = [...dbOptions.value].sort((a, b) => {
    const rankDiff = bookmarkSortRank(dbBookmarksById.value[a.id]) - bookmarkSortRank(dbBookmarksById.value[b.id])
    if (rankDiff !== 0) return rankDiff
    return a.label.localeCompare(b.label)
  })
  if (!needle) return sorted
  return sorted.filter((opt) => {
    if (opt.id === selectedDbId.value) return true
    const bm = dbBookmarksById.value[opt.id]
    const status = extractDatabaseStatus(bm?.tags) as DatabaseStatus | ''
    const note = serversStore.databaseNotes[annotationKeyDatabase(opt.serverId, opt.dbName)] ?? ''
    const hay = `${opt.label} ${dbStatusBilingualTerms(status)} ${note} ${(bm?.tags ?? []).join(' ')}`.toLowerCase()
    return hay.includes(needle)
  })
})

const selectedItems = computed(() => {
  if (!result.value) return []
  const set = new Set(selectedItemKeys.value)
  return result.value.items.filter((item) => set.has(itemKey(item)))
})

const selectedEstimatedTokens = computed(() =>
  selectedItems.value.reduce((acc, item) => acc + (item.estimated_tokens || 0), 0)
)

const allItemsSelected = computed(
  () => Boolean(result.value && result.value.items.length > 0 && selectedItemKeys.value.length === result.value.items.length)
)

function toggleItemKey(key: string): void {
  if (selectedItemKeys.value.includes(key)) {
    selectedItemKeys.value = selectedItemKeys.value.filter((k) => k !== key)
  } else {
    selectedItemKeys.value = [...selectedItemKeys.value, key]
  }
}

function toggleSelectAllItems(): void {
  if (!result.value) return
  if (allItemsSelected.value) {
    selectedItemKeys.value = []
  } else {
    selectedItemKeys.value = result.value.items.map((item) => itemKey(item))
  }
}

function applySelected(applyMode: 'replace' | 'merge'): void {
  if (!result.value || selectedItems.value.length === 0) return
  if (allItemsSelected.value) {
    emit('apply', result.value, applyMode)
    return
  }
  const kept = selectedItems.value
  const objectIds: string[] = []
  const routineIds: string[] = []
  const savedQueryIds: string[] = []
  const labels: Record<string, string> = {}
  for (const item of kept) {
    if (item.kind === 'object') objectIds.push(item.id)
    else if (item.kind === 'routine') routineIds.push(item.id)
    else if (item.kind === 'saved_query') savedQueryIds.push(item.id)
    const existingLabel = result.value.labels?.[item.id]
    if (existingLabel) {
      labels[item.id] = existingLabel
    } else if (item.label) {
      labels[item.id] = item.label
    }
  }
  emit(
    'apply',
    {
      ...result.value,
      object_ids: objectIds,
      routine_ids: routineIds,
      saved_query_ids: savedQueryIds,
      labels,
      items: kept,
      estimated_tokens: selectedEstimatedTokens.value,
    },
    applyMode
  )
}

async function loadDatabaseOptions(): Promise<void> {
  const seq = ++dbOptionsSeq
  const client = getApi()
  if (typeof client.listServers !== 'function' || typeof client.listServerDatabases !== 'function') return
  dbOptionsError.value = null
  try {
    const [srvs, bmList] = await Promise.all([
      client.listServers(),
      typeof client.listCatalogBookmarks === 'function'
        ? client.listCatalogBookmarks('database', '', '', false, '')
        : Promise.resolve([]),
    ])
    const perSrv = await Promise.all(
      (srvs ?? []).map(async (srv: ServerView) => {
        const dbs: DatabaseRecord[] = (await client.listServerDatabases?.(srv.id)) ?? []
        return dbs.map((db) => ({
          id: db.id,
          serverId: srv.id,
          dbName: db.name,
          label: `${srv.name} / ${db.name}`,
        }))
      })
    )
    if (seq === dbOptionsSeq) {
      dbOptions.value = perSrv.flat()
      const bmMap: Record<string, CatalogBookmarkRecord> = {}
      for (const bm of bmList ?? []) {
        if (bm.target_id) bmMap[bm.target_id] = bm
      }
      dbBookmarksById.value = bmMap
    }
  } catch (err) {
    if (seq === dbOptionsSeq) {
      dbOptionsError.value = err instanceof Error ? err.message : String(err)
    }
  }
}

let wasDeactivated = false

onMounted(() => {
  void loadDatabaseOptions()
})

onDeactivated(() => {
  wasDeactivated = true
})

onActivated(() => {
  if (!wasDeactivated) return
  wasDeactivated = false
  void loadDatabaseOptions()
})

watch(
  () => [serversStore.catalogVersion, appStore.applicationsVersion],
  () => {
    void loadDatabaseOptions()
  }
)

watch(
  [
    queryText,
    mode,
    selectedDbId,
    () => basket.tokenBudgetLimit,
    includeFkNeighbors,
    includeInferredRelations,
    includeRoutines,
    includeSavedQueries,
  ],
  () => {
    searchSeq++
    searching.value = false
    result.value = null
    selectedItemKeys.value = []
    error.value = null
  }
)

const selectedServerId = computed(() => {
  if (!selectedDbId.value) return ''
  return dbOptions.value.find((d) => d.id === selectedDbId.value)?.serverId ?? ''
})

async function runSmartSearch(): Promise<void> {
  if (searching.value) return
  const client = getApi()
  if (typeof client.suggestSmartContext !== 'function') return
  const q = queryText.value.trim()
  if (!q) return
  const seq = ++searchSeq
  searching.value = true
  error.value = null
  try {
    const res = await client.suggestSmartContext({
      query: q,
      mode: mode.value,
      server_id: selectedServerId.value,
      database_id: selectedDbId.value,
      token_budget: basket.tokenBudgetLimit,
      include_fk_neighbors: includeFkNeighbors.value,
      include_inferred_relations: includeInferredRelations.value,
      include_routines: includeRoutines.value,
      include_saved_queries: includeSavedQueries.value,
    })
    if (seq === searchSeq) {
      result.value = res
      selectedItemKeys.value = (res.items ?? []).map((item) => itemKey(item))
    }
  } catch (err) {
    if (seq === searchSeq) {
      result.value = null
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === searchSeq) {
      searching.value = false
    }
  }
}

function reasonLabel(reason: string): string {
  switch (reason) {
    case 'bm25_match':
      return t('smartContext.reason_bm25_match')
    case 'code_match':
      return t('smartContext.reason_code_match')
    case 'fk_neighbor':
      return t('smartContext.reason_fk_neighbor')
    case 'routine_table':
      return t('smartContext.reason_routine_table')
    case 'virtual_relation':
      return t('smartContext.reason_virtual_relation')
    case 'join_neighbor':
      return t('smartContext.reason_join_neighbor')
    case 'key_column_match':
      return t('smartContext.reason_key_column_match')
    case 'referencing_routine':
      return t('smartContext.reason_referencing_routine')
    case 'saved_query':
      return t('smartContext.reason_saved_query')
    default:
      return reason
  }
}

function reasonBadgeClass(reason: string): string {
  switch (reason) {
    case 'virtual_relation':
      return 'bg-emerald-100 text-emerald-800'
    case 'join_neighbor':
    case 'key_column_match':
      return 'bg-amber-100 text-amber-900'
    case 'routine_table':
      return 'bg-sky-100 text-sky-900'
    case 'code_match':
      return 'bg-violet-100 text-violet-900'
    default:
      return 'bg-indigo-100 text-indigo-800'
  }
}
</script>

<template>
  <div data-testid="smart-context-panel" class="space-y-3 rounded-xl border border-indigo-200 bg-white p-4 text-xs shadow-sm">
    <div class="flex items-start gap-2">
      <BrainCircuit class="mt-0.5 h-4 w-4 shrink-0 text-indigo-600" />
      <div>
        <h3 class="text-sm font-bold text-tejon-navy">{{ t('smartContext.title') }}</h3>
        <p class="text-[11px] text-slate-600">{{ t('smartContext.subtitle') }}</p>
      </div>
    </div>

    <div class="space-y-2">
      <div class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]" role="tablist">
        <button
          type="button"
          role="tab"
          data-testid="smart-context-mode-query"
          :aria-selected="mode === 'query'"
          class="rounded-md px-2.5 py-1 font-semibold transition"
          :class="mode === 'query' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
          @click="mode = 'query'"
        >
          {{ t('smartContext.modeQuery') }}
        </button>
        <button
          type="button"
          role="tab"
          data-testid="smart-context-mode-sql"
          :aria-selected="mode === 'sql_code'"
          class="rounded-md px-2.5 py-1 font-semibold transition"
          :class="mode === 'sql_code' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:text-tejon-navy'"
          @click="mode = 'sql_code'"
        >
          {{ t('smartContext.modeSqlCode') }}
        </button>
      </div>

      <div v-if="mode === 'query'" class="flex gap-2">
        <input
          v-model="queryText"
          type="text"
          data-testid="smart-context-query"
          :aria-label="t('smartContext.queryPlaceholder')"
          :placeholder="t('smartContext.queryPlaceholder')"
          class="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
          @keyup.enter="runSmartSearch"
        />
        <button
          type="button"
          data-testid="smart-context-search-btn"
          :disabled="searching || !queryText.trim()"
          class="inline-flex items-center gap-1 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
          @click="runSmartSearch"
        >
          <Search class="h-3.5 w-3.5" />
          {{ searching ? t('smartContext.searchingBtn') : t('smartContext.searchBtn') }}
        </button>
      </div>

      <div v-else class="space-y-1.5">
        <textarea
          v-model="queryText"
          rows="4"
          data-testid="smart-context-sql-input"
          :aria-label="t('smartContext.sqlPlaceholder')"
          :placeholder="t('smartContext.sqlPlaceholder')"
          class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 font-mono text-[11px] focus:border-tejon-emerald focus:outline-none"
          @keydown.ctrl.enter.prevent="runSmartSearch"
          @keydown.meta.enter.prevent="runSmartSearch"
        />
        <div class="flex items-center justify-between gap-2">
          <span class="text-[10px] text-slate-500">{{ t('smartContext.sqlHint') }}</span>
          <button
            type="button"
            data-testid="smart-context-search-btn"
            :disabled="searching || !queryText.trim()"
            class="inline-flex items-center gap-1 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
            @click="runSmartSearch"
          >
            <Search class="h-3.5 w-3.5" />
            {{ searching ? t('smartContext.searchingBtn') : t('smartContext.searchBtn') }}
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <div class="space-y-1">
          <input
            v-if="dbOptions.length > 0"
            v-model="dbFilter"
            type="text"
            data-testid="smart-context-db-filter"
            :aria-label="t('smartContext.dbFilterPlaceholder')"
            :placeholder="t('smartContext.dbFilterPlaceholder')"
            class="w-full rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:outline-none"
          />
          <select
            v-model="selectedDbId"
            data-testid="smart-context-db-select"
            :aria-label="t('context.catalogDbLabel')"
            class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs"
          >
            <option value="">{{ t('smartContext.allDbsOption') }}</option>
            <option
              v-for="opt in filteredDbOptions"
              :key="opt.id"
              :value="opt.id"
              :title="serversStore.databaseNotes[annotationKeyDatabase(opt.serverId, opt.dbName)] || undefined"
            >
              {{ formatDbOptionLabel(opt) }}
            </option>
          </select>
          <div
            v-if="dbOptionsError"
            data-testid="smart-context-db-error"
            role="alert"
            class="flex items-center justify-between gap-2 rounded bg-red-50 px-2 py-1 text-[10px] text-red-700"
          >
            <span class="min-w-0 break-words">{{ dbOptionsError }}</span>
            <button
              type="button"
              class="shrink-0 font-semibold underline hover:text-red-900"
              @click="loadDatabaseOptions"
            >
              {{ t('common.retry') }}
            </button>
          </div>
        </div>

        <div class="flex items-center gap-2">
          <label for="smart-context-budget" class="font-semibold text-slate-600">{{ t('smartContext.budgetLabel') }}:</label>
          <select
            id="smart-context-budget"
            v-model.number="basket.tokenBudgetLimit"
            data-testid="smart-context-budget-select"
            class="flex-1 rounded border border-slate-300 bg-white px-2 py-1 text-xs"
          >
            <option v-for="tier in CONTEXT_BUDGET_TIERS" :key="tier" :value="tier">
              {{ tier / 1000 }}k
            </option>
          </select>
          <div
            v-if="dbOptionsError"
            data-testid="smart-context-db-error"
            role="alert"
            class="flex items-center justify-between gap-2 rounded bg-red-50 px-2 py-1 text-[10px] text-red-700"
          >
            <span class="min-w-0 break-words">{{ dbOptionsError }}</span>
            <button
              type="button"
              class="shrink-0 font-semibold underline hover:text-red-900"
              @click="loadDatabaseOptions"
            >
              {{ t('common.retry') }}
            </button>
          </div>
        </div>
      </div>

      <div class="flex flex-wrap gap-3 pt-0.5 text-[11px] text-slate-700">
        <label class="inline-flex cursor-pointer items-center gap-1">
          <input v-model="includeFkNeighbors" type="checkbox" class="rounded border-slate-300 text-tejon-emerald" />
          <span>{{ t('smartContext.includeFk') }}</span>
        </label>
        <label class="inline-flex cursor-pointer items-center gap-1">
          <input
            v-model="includeInferredRelations"
            type="checkbox"
            data-testid="smart-context-include-inferred"
            class="rounded border-slate-300 text-tejon-emerald"
          />
          <span>{{ t('smartContext.includeInferred') }}</span>
        </label>
        <label class="inline-flex cursor-pointer items-center gap-1">
          <input v-model="includeRoutines" type="checkbox" class="rounded border-slate-300 text-tejon-emerald" />
          <span>{{ t('smartContext.includeRoutines') }}</span>
        </label>
        <label class="inline-flex cursor-pointer items-center gap-1">
          <input v-model="includeSavedQueries" type="checkbox" class="rounded border-slate-300 text-tejon-emerald" />
          <span>{{ t('smartContext.includeQueries') }}</span>
        </label>
      </div>
    </div>

    <p v-if="error" role="alert" class="whitespace-pre-wrap break-words rounded bg-red-50 px-2.5 py-1.5 text-[11px] text-red-700">
      {{ error }}
    </p>

    <div v-if="result" class="space-y-2 border-t border-slate-200 pt-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
        <span class="font-semibold text-tejon-navy">
          {{ t('smartContext.summary', { count: result.items.length, tokens: result.estimated_tokens, budget: result.token_budget }) }}
        </span>
        <span v-if="result.omitted_count > 0" class="text-amber-700">
          {{ t('smartContext.omittedNote', { omitted: result.omitted_count }) }}
        </span>
      </div>

      <p
        v-if="result.identifiers_truncated"
        data-testid="smart-context-identifiers-truncated"
        role="status"
        class="rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900"
      >
        {{
          t('smartContext.identifiersTruncatedWarn', {
            max: result.max_identifiers ?? 80,
            total: result.total_identifiers_input ?? 80,
          })
        }}
      </p>

      <p v-if="result.items.length === 0" class="text-slate-500">
        {{ t('smartContext.emptyNotice') }}
      </p>

      <template v-else>
        <div class="flex items-center justify-between gap-2 text-[11px]">
          <span data-testid="smart-selected-summary" class="text-slate-600">
            {{
              t('smartContext.selectedSummary', {
                selected: selectedItems.length,
                total: result.items.length,
                tokens: selectedEstimatedTokens,
              })
            }}
          </span>
          <button
            type="button"
            data-testid="smart-select-all-btn"
            class="font-semibold text-tejon-emerald-dark hover:underline"
            @click="toggleSelectAllItems"
          >
            {{ allItemsSelected ? t('smartContext.selectNone') : t('smartContext.selectAll') }}
          </button>
        </div>

        <div class="max-h-44 space-y-1 overflow-y-auto pr-0.5">
          <label
            v-for="item in result.items"
            :key="itemKey(item)"
            class="flex cursor-pointer items-center justify-between gap-2 rounded border border-slate-200 bg-slate-50 px-2 py-1 hover:bg-indigo-50/40"
          >
            <div class="flex min-w-0 items-center gap-2">
              <input
                type="checkbox"
                :data-testid="`smart-item-check-${item.kind}-${item.id}`"
                :checked="selectedItemKeys.includes(itemKey(item))"
                class="rounded border-slate-300 text-tejon-emerald"
                @change="toggleItemKey(itemKey(item))"
              />
              <div class="min-w-0">
                <p class="truncate font-semibold text-tejon-navy">{{ item.label }}</p>
                <p class="truncate text-[10px] text-slate-500">{{ item.database_name }} · ~{{ item.estimated_tokens }} tok</p>
              </div>
            </div>
            <span
              class="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold"
              :class="reasonBadgeClass(item.reason)"
            >
              {{ reasonLabel(item.reason) }}
            </span>
          </label>
        </div>

        <div class="flex flex-wrap gap-2 pt-1">
          <button
            type="button"
            data-testid="smart-context-replace-btn"
            :disabled="selectedItems.length === 0"
            class="rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
            @click="applySelected('replace')"
          >
            {{ t('smartContext.replaceBtn') }}
          </button>
          <button
            type="button"
            data-testid="smart-context-merge-btn"
            :disabled="selectedItems.length === 0"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
            @click="applySelected('merge')"
          >
            {{ t('smartContext.mergeBtn') }}
          </button>
        </div>
      </template>
    </div>
  </div>
</template>
