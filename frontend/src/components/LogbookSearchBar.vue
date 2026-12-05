<script setup lang="ts">
import { Search, SlidersHorizontal, X } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from '../i18n'
import type {
  LogbookDatabaseSummary,
  LogbookEntityKind,
  ServerView,
} from '../types/api'
import { MARKER_TYPES } from '../utils/markers'

type MatchInOption = 'all' | 'notes' | 'dependency' | 'definition'

interface ActiveFilterChip {
  key: string
  label: string
  clear: () => void
}

const KIND_OPTIONS: readonly LogbookEntityKind[] = [
  'server',
  'database',
  'object',
  'column',
  'routine',
  'saved_query',
]

const DOC_STATUS_OPTIONS = ['all', 'documented', 'human_only', 'ai_draft', 'undocumented'] as const
const MULTI_KIND_SENTINEL = '__multi__'

const MATCH_IN_TO_FIELDS: Record<MatchInOption, string[]> = {
  all: [],
  notes: ['human_note', 'ai_draft', 'native_desc'],
  dependency: ['dependency'],
  definition: ['definition'],
}

const props = withDefaults(
  defineProps<{
    query: string
    serverId: string
    databaseId: string
    kind: string
    kinds?: string[]
    marker: string
    onlyDocumented: boolean
    docStatus: string
    hasDependencies: boolean
    schemaName: string
    dataType: string
    matchIn: string[] | string
    sortBy: string
    servers: ServerView[]
    databases: LogbookDatabaseSummary[]
    availableSchemas?: string[]
  }>(),
  {
    kinds: () => [],
    availableSchemas: () => [],
  }
)

const emit = defineEmits<{
  (e: 'update:query', val: string): void
  (e: 'update:serverId', val: string): void
  (e: 'update:databaseId', val: string): void
  (e: 'update:kind', val: string): void
  (e: 'update:kinds', val: string[]): void
  (e: 'update:marker', val: string): void
  (e: 'update:onlyDocumented', val: boolean): void
  (e: 'update:docStatus', val: string): void
  (e: 'update:hasDependencies', val: boolean): void
  (e: 'update:schemaName', val: string): void
  (e: 'update:dataType', val: string): void
  (e: 'update:matchIn', val: string[]): void
  (e: 'update:sortBy', val: string): void
  (e: 'submit'): void
  (e: 'reset-filters'): void
}>()

const { t } = useI18n()
const inputRef = ref<HTMLInputElement | null>(null)
const showMoreFilters = ref(false)

function focusInput(): void {
  inputRef.value?.focus()
}

defineExpose({ focusInput })

function toMatchInOption(val: string[] | string | undefined): MatchInOption {
  if (!val) return 'all'
  if (typeof val === 'string') {
    if (val === 'notes' || val === 'dependency' || val === 'definition') return val
    return 'all'
  }
  const norm = val.map((v) => v.trim().toLowerCase()).filter(Boolean)
  if (norm.length === 0) return 'all'
  if (norm.length === 1 && norm[0] === 'dependency') return 'dependency'
  if (norm.length === 1 && norm[0] === 'definition') return 'definition'
  if (norm.some((v) => v === 'human_note' || v === 'ai_draft' || v === 'native_desc')) return 'notes'
  return 'all'
}

const matchInOption = computed<MatchInOption>(() => toMatchInOption(props.matchIn))

function kindLabel(kind: string): string {
  const validKind = KIND_OPTIONS.includes(kind as LogbookEntityKind)
  return validKind ? t(`logbook.kindFilter_${kind as LogbookEntityKind}`) : kind
}

const effectiveKinds = computed<string[]>(() => {
  const list = (props.kinds ?? []).map((k) => k.trim()).filter(Boolean)
  if (list.length > 0) return Array.from(new Set(list))
  return props.kind ? [props.kind] : []
})

const isMultiKind = computed(() => effectiveKinds.value.length > 1)
const selectedKindValue = computed(() =>
  isMultiKind.value ? MULTI_KIND_SENTINEL : (effectiveKinds.value[0] ?? '')
)
const multiKindLabel = computed(() => effectiveKinds.value.map(kindLabel).join(', '))

const filteredDatabases = computed<LogbookDatabaseSummary[]>(() => {
  const list = props.serverId
    ? props.databases.filter((db) => db.server_id === props.serverId)
    : [...props.databases]
  return list.sort(
    (a, b) =>
      a.server_name.localeCompare(b.server_name) ||
      a.database_name.localeCompare(b.database_name)
  )
})

const schemaOptions = computed<string[]>(() => {
  const set = new Set<string>(props.availableSchemas.map((s) => s.trim()).filter(Boolean))
  if (props.schemaName.trim()) {
    set.add(props.schemaName.trim())
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const advancedFilterCount = computed<number>(() => {
  let count = 0
  if (props.docStatus && props.docStatus !== 'all') count++
  if (props.hasDependencies) count++
  if (props.schemaName.trim()) count++
  if (props.dataType.trim()) count++
  if (matchInOption.value !== 'all') count++
  if (props.sortBy && props.sortBy !== 'relevance') count++
  return count
})

const activeChips = computed<ActiveFilterChip[]>(() => {
  const chips: ActiveFilterChip[] = []
  if (props.serverId) {
    const srvName = props.servers.find((s) => s.id === props.serverId)?.name || props.serverId
    chips.push({
      key: 'server',
      label: t('logbook.activeFilterServer', { value: srvName }),
      clear: () => {
        emit('update:serverId', '')
        emit('update:databaseId', '')
      },
    })
  }
  if (props.databaseId) {
    const db = props.databases.find((d) => d.database_id === props.databaseId)
    const dbLabel = db
      ? props.serverId
        ? db.database_name
        : `${db.server_name} / ${db.database_name}`
      : props.databaseId
    chips.push({
      key: 'database',
      label: t('logbook.activeFilterDatabase', { value: dbLabel }),
      clear: () => emit('update:databaseId', ''),
    })
  }
  if (effectiveKinds.value.length > 0) {
    const labelValue = effectiveKinds.value.map(kindLabel).join(', ')
    chips.push({
      key: 'kind',
      label: t('logbook.activeFilterKind', { value: labelValue }),
      clear: () => {
        emit('update:kinds', [])
        emit('update:kind', '')
      },
    })
  }
  if (props.marker && props.marker !== 'all') {
    const markerValue =
      props.marker === 'any'
        ? t('logbook.filterMarkerAny')
        : MARKER_TYPES.includes(props.marker as (typeof MARKER_TYPES)[number])
          ? t(`bookmarks.marker_${props.marker as (typeof MARKER_TYPES)[number]}`)
          : props.marker
    chips.push({
      key: 'marker',
      label: t('logbook.activeFilterMarker', { value: markerValue }),
      clear: () => emit('update:marker', 'all'),
    })
  }
  if (props.docStatus && props.docStatus !== 'all') {
    const validStatus = DOC_STATUS_OPTIONS.includes(
      props.docStatus as (typeof DOC_STATUS_OPTIONS)[number]
    )
    const statusLabel = validStatus
      ? t(`logbook.docStatus_${props.docStatus as (typeof DOC_STATUS_OPTIONS)[number]}`)
      : props.docStatus
    chips.push({
      key: 'docStatus',
      label: t('logbook.activeFilterDocStatus', { value: statusLabel }),
      clear: () => emit('update:docStatus', 'all'),
    })
  } else if (props.onlyDocumented) {
    chips.push({
      key: 'onlyDocumented',
      label: t('logbook.activeFilterDocStatus', { value: t('logbook.onlyDocumentedChip') }),
      clear: () => emit('update:onlyDocumented', false),
    })
  }
  if (props.hasDependencies) {
    chips.push({
      key: 'hasDependencies',
      label: t('logbook.activeFilterWithDeps'),
      clear: () => emit('update:hasDependencies', false),
    })
  }
  if (props.schemaName.trim()) {
    chips.push({
      key: 'schemaName',
      label: t('logbook.activeFilterSchema', { value: props.schemaName.trim() }),
      clear: () => emit('update:schemaName', ''),
    })
  }
  if (props.dataType.trim()) {
    chips.push({
      key: 'dataType',
      label: t('logbook.activeFilterDataType', { value: props.dataType.trim() }),
      clear: () => emit('update:dataType', ''),
    })
  }
  if (matchInOption.value !== 'all') {
    chips.push({
      key: 'matchIn',
      label: t('logbook.activeFilterMatchIn', {
        value: t(`logbook.matchIn_${matchInOption.value}`),
      }),
      clear: () => emit('update:matchIn', []),
    })
  }
  return chips
})

const hasAnyResettableState = computed(
  () =>
    activeChips.value.length > 0 ||
    props.query.trim().length > 0 ||
    (Boolean(props.sortBy) && props.sortBy !== 'relevance')
)

function onServerChange(nextServerId: string): void {
  emit('update:serverId', nextServerId)
  emit('update:databaseId', '')
}

function onKindChange(val: string): void {
  if (val === MULTI_KIND_SENTINEL) return
  emit('update:kind', val)
  emit('update:kinds', val ? [val] : [])
}

function toggleOnlyDocumented(): void {
  emit('update:onlyDocumented', !props.onlyDocumented)
}

function onDocStatusChange(nextStatus: string): void {
  emit('update:docStatus', nextStatus)
}

function onMatchInChange(opt: string): void {
  const cleanOpt: MatchInOption =
    opt === 'notes' || opt === 'dependency' || opt === 'definition' ? opt : 'all'
  emit('update:matchIn', [...MATCH_IN_TO_FIELDS[cleanOpt]])
}

function clearSearchQuery(): void {
  emit('update:query', '')
  focusInput()
}
</script>

<template>
  <div class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-3.5 text-xs shadow-sm">
    <div class="flex flex-col gap-2 lg:flex-row lg:items-center">
      <div class="relative flex-1">
        <Search
          class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
          aria-hidden="true"
        />
        <input
          ref="inputRef"
          :value="query"
          type="text"
          data-testid="logbook-global-search-input"
          :placeholder="t('logbook.searchPlaceholder')"
          :aria-label="t('logbook.searchAria')"
          class="w-full rounded-lg border border-slate-300 bg-white py-2 pl-9 pr-24 text-xs text-slate-800 placeholder:text-slate-400 focus:border-tejon-emerald focus:outline-none"
          @input="emit('update:query', ($event.target as HTMLInputElement).value)"
          @keydown.enter.prevent="emit('submit')"
        />
        <div class="absolute right-2 top-1/2 flex -translate-y-1/2 items-center gap-1.5">
          <span
            v-if="!query"
            class="hidden rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 font-mono text-[10px] text-slate-500 sm:inline"
          >
            {{ t('logbook.searchShortcutHint') }}
          </span>
          <button
            v-else
            type="button"
            data-testid="logbook-search-clear-btn"
            :aria-label="t('logbook.searchClearAria')"
            class="rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
            @click="clearSearchQuery"
          >
            <X class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <select
          :value="serverId"
          data-testid="logbook-filter-server"
          :aria-label="t('logbook.serverFilterLabel')"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="onServerChange(($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('logbook.allServers') }}</option>
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">
            {{ srv.name }}
          </option>
        </select>

        <select
          :value="databaseId"
          data-testid="logbook-filter-database"
          :aria-label="t('logbook.databaseFilterLabel')"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:databaseId', ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('logbook.allDatabases') }}</option>
          <option v-for="db in filteredDatabases" :key="db.database_id" :value="db.database_id">
            {{ serverId ? db.database_name : `${db.server_name} / ${db.database_name}` }}
          </option>
        </select>

        <select
          :value="selectedKindValue"
          data-testid="logbook-filter-kind"
          :aria-label="t('logbook.kindFilterLabel')"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="onKindChange(($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('logbook.kindFilterAll') }}</option>
          <option v-if="isMultiKind" :value="MULTI_KIND_SENTINEL">
            {{ multiKindLabel }}
          </option>
          <option v-for="k in KIND_OPTIONS" :key="k" :value="k">
            {{ t(`logbook.kindFilter_${k}`) }}
          </option>
        </select>

        <select
          :value="marker || 'all'"
          data-testid="logbook-filter-marker"
          :aria-label="t('logbook.filterMarkerLabel')"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:marker', ($event.target as HTMLSelectElement).value)"
        >
          <option value="all">{{ t('logbook.filterMarkerAll') }}</option>
          <option value="any">{{ t('logbook.filterMarkerAny') }}</option>
          <option v-for="tier in MARKER_TYPES" :key="tier" :value="tier">
            {{ t(`bookmarks.marker_${tier}`) }}
          </option>
        </select>

        <button
          type="button"
          data-testid="logbook-only-documented-btn"
          :aria-pressed="onlyDocumented"
          class="rounded-lg border px-2.5 py-1.5 font-semibold transition"
          :class="
            onlyDocumented
              ? 'border-tejon-emerald-dark bg-emerald-50 text-tejon-emerald-dark'
              : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
          "
          @click="toggleOnlyDocumented"
        >
          {{ t('logbook.onlyDocumentedChip') }}
        </button>

        <button
          type="button"
          data-testid="logbook-more-filters-btn"
          :aria-expanded="showMoreFilters"
          class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 font-semibold transition"
          :class="
            showMoreFilters || advancedFilterCount > 0
              ? 'border-tejon-navy bg-slate-100 text-tejon-navy'
              : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
          "
          @click="showMoreFilters = !showMoreFilters"
        >
          <SlidersHorizontal class="h-3.5 w-3.5" aria-hidden="true" />
          {{
            advancedFilterCount > 0
              ? t('logbook.moreFiltersActiveBtn', { count: advancedFilterCount })
              : t('logbook.moreFiltersBtn')
          }}
        </button>
      </div>
    </div>

    <div
      v-if="showMoreFilters"
      data-testid="logbook-more-filters-panel"
      class="grid grid-cols-1 gap-2.5 rounded-lg border border-slate-200 bg-slate-50/80 p-3 sm:grid-cols-2 lg:grid-cols-6"
    >
      <label class="space-y-1">
        <span class="block text-[11px] font-semibold text-slate-600">{{ t('logbook.docStatusLabel') }}</span>
        <select
          :value="docStatus || 'all'"
          data-testid="logbook-filter-doc-status"
          class="w-full rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="onDocStatusChange(($event.target as HTMLSelectElement).value)"
        >
          <option v-for="st in DOC_STATUS_OPTIONS" :key="st" :value="st">
            {{ t(`logbook.docStatus_${st}`) }}
          </option>
        </select>
      </label>

      <label class="space-y-1">
        <span class="block text-[11px] font-semibold text-slate-600">{{ t('logbook.schemaFilterLabel') }}</span>
        <select
          :value="schemaName"
          data-testid="logbook-filter-schema"
          class="w-full rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:schemaName', ($event.target as HTMLSelectElement).value)"
        >
          <option value="">{{ t('logbook.allSchemas') }}</option>
          <option v-for="sc in schemaOptions" :key="sc" :value="sc">
            {{ sc }}
          </option>
        </select>
      </label>

      <label class="space-y-1">
        <span class="block text-[11px] font-semibold text-slate-600">{{ t('logbook.dataTypeFilterLabel') }}</span>
        <input
          :value="dataType"
          type="text"
          data-testid="logbook-filter-data-type"
          :placeholder="t('logbook.dataTypePlaceholder')"
          class="w-full rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @input="emit('update:dataType', ($event.target as HTMLInputElement).value)"
        />
      </label>

      <label class="space-y-1">
        <span class="block text-[11px] font-semibold text-slate-600">{{ t('logbook.matchInLabel') }}</span>
        <select
          :value="matchInOption"
          data-testid="logbook-filter-match-in"
          class="w-full rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="onMatchInChange(($event.target as HTMLSelectElement).value)"
        >
          <option value="all">{{ t('logbook.matchIn_all') }}</option>
          <option value="notes">{{ t('logbook.matchIn_notes') }}</option>
          <option value="dependency">{{ t('logbook.matchIn_dependency') }}</option>
          <option value="definition">{{ t('logbook.matchIn_definition') }}</option>
        </select>
      </label>

      <label class="space-y-1">
        <span class="block text-[11px] font-semibold text-slate-600">{{ t('logbook.sortByLabel') }}</span>
        <select
          :value="sortBy || 'relevance'"
          data-testid="logbook-filter-sort-by"
          class="w-full rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:sortBy', ($event.target as HTMLSelectElement).value)"
        >
          <option value="relevance">{{ t('logbook.sortBy_relevance') }}</option>
          <option value="updated_desc">{{ t('logbook.sortBy_updated_desc') }}</option>
          <option value="name_asc">{{ t('logbook.sortBy_name_asc') }}</option>
        </select>
      </label>

      <div class="flex items-end pb-1">
        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="hasDependencies"
            type="checkbox"
            data-testid="logbook-filter-has-deps"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:hasDependencies', ($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('logbook.filterWithDeps') }}</span>
        </label>
      </div>
    </div>

    <div
      v-if="activeChips.length > 0 || hasAnyResettableState"
      data-testid="logbook-active-filters"
      class="flex flex-wrap items-center gap-1.5"
    >
      <span
        v-for="chip in activeChips"
        :key="chip.key"
        :data-testid="`active-filter-chip-${chip.key}`"
        class="inline-flex items-center gap-1 rounded-full border border-slate-200 bg-slate-100 px-2.5 py-0.5 text-[11px] font-medium text-slate-700"
      >
        <span>{{ chip.label }}</span>
        <button
          type="button"
          :data-testid="`remove-filter-chip-${chip.key}`"
          :aria-label="t('logbook.removeFilterChipAria', { label: chip.label })"
          class="rounded-full p-0.5 text-slate-500 hover:bg-slate-200 hover:text-slate-900"
          @click="chip.clear()"
        >
          <X class="h-3 w-3" aria-hidden="true" />
        </button>
      </span>

      <button
        v-if="hasAnyResettableState"
        type="button"
        data-testid="logbook-clear-filters-btn"
        class="ml-auto rounded-md border border-slate-300 bg-white px-2.5 py-0.5 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
        @click="emit('reset-filters')"
      >
        {{ t('logbook.clearFiltersBtn') }}
      </button>
    </div>
  </div>
</template>
