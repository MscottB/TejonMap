<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Search, Sparkles } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { DBObjectRecord, EngineKind, ForeignKeyRecord, GraphFilter, SearchObjectHit } from '../types/api'
import { computeCatalogFkCounts, rankConnectedCatalogTables } from '../utils/erViews'

const MAX_RENDERED_QUICK_TABLES = 80
// Two rows at most, so marking a whole database does not push the diagram off the screen.
const MAX_RENDERED_SELECTED_CHIPS = 12

const props = defineProps<{
  level: 1 | 2 | 3
  filter: GraphFilter
  showPrincipals: boolean
  hideSystemPrincipals: boolean
  hideIsolatedNodes: boolean
  hideGlobalFilters?: boolean
  hiddenPrincipalCount: number
  availableUnmappedCount?: number
  availableSessionBridgeCount?: number
  availableIsolatedCount?: number
  hasPayloadNodes: boolean
  erSearchQuery: string
  erSearchHits: SearchObjectHit[]
  selectedObjectIds: string[]
  selectedObjectLabels: Record<string, string>
  dbCatalogObjects: DBObjectRecord[]
  dbCatalogForeignKeys?: ForeignKeyRecord[]
  activeDbName: string
}>()

const emit = defineEmits<{
  (e: 'toggle-engine', engine: EngineKind): void
  (e: 'toggle-provenance', prov: string): void
  (e: 'update:showUnmapped', val: boolean): void
  (e: 'update:showSession', val: boolean): void
  (e: 'update:showPrincipals', val: boolean): void
  (e: 'update:hideSystemPrincipals', val: boolean): void
  (e: 'update:hideIsolatedNodes', val: boolean): void
  (e: 'update:erSearchQuery', val: string): void
  (e: 'search-er'): void
  (e: 'add-er-hit', hit: SearchObjectHit): void
  (e: 'toggle-er-object', obj: { id: string; database_id: string; label: string }): void
  (e: 'add-er-batch', items: Array<{ id: string; database_id: string; label: string }>): void
  (e: 'remove-er-object', id: string): void
  (e: 'clear-er-objects'): void
  (e: 'add-er-basket'): void
}>()

const { t } = useI18n()

const engineChoices: Array<{ value: EngineKind; label: string }> = [
  { value: 'mssql', label: 'SQL Server' },
  { value: 'postgres', label: 'PostgreSQL' },
  { value: 'mysql', label: 'MySQL' },
  { value: 'mariadb', label: 'MariaDB' },
]

const provenanceChoices = ['catalog', 'code', 'session', 'manual']

const quickFilter = ref('')
const quickSchema = ref('')
const onlyWithFk = ref(false)

watch(
  () => props.activeDbName,
  () => {
    quickFilter.value = ''
    quickSchema.value = ''
    onlyWithFk.value = false
  }
)

const fkCountsByObject = computed(() =>
  computeCatalogFkCounts(props.dbCatalogObjects, props.dbCatalogForeignKeys ?? [])
)

const hasAnyCatalogFk = computed(() => Object.keys(fkCountsByObject.value).length > 0)

const quickPickTables = computed(() =>
  props.dbCatalogObjects
    .filter((obj) => !obj.parent_object_id)
    .map((obj) => ({
      id: obj.id,
      database_id: obj.database_id,
      schema: obj.schema_name || '',
      label: obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name,
      fkCount: fkCountsByObject.value[obj.id] ?? 0,
    }))
)

const availableSchemas = computed(() => {
  const set = new Set<string>()
  for (const obj of quickPickTables.value) {
    if (obj.schema) set.add(obj.schema)
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const filteredQuickTables = computed(() => {
  const needle = quickFilter.value.trim().toLowerCase()
  return quickPickTables.value.filter((obj) => {
    if (quickSchema.value && obj.schema !== quickSchema.value) return false
    if (onlyWithFk.value && obj.fkCount === 0) return false
    if (needle && !obj.label.toLowerCase().includes(needle)) return false
    return true
  })
})

const visibleQuickTables = computed(() =>
  filteredQuickTables.value.slice(0, MAX_RENDERED_QUICK_TABLES)
)

const isQuickFilterActive = computed(
  () => quickFilter.value.trim().length > 0 || quickSchema.value.length > 0 || onlyWithFk.value
)

function addTopConnectedTables(): void {
  const top = rankConnectedCatalogTables(
    props.dbCatalogObjects,
    props.dbCatalogForeignKeys ?? [],
    6
  ).map((obj) => ({
    id: obj.id,
    database_id: obj.database_id,
    label: obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name,
  }))
  if (top.length > 0) emit('add-er-batch', top)
}

function selectAllFilteredTables(): void {
  const batch = filteredQuickTables.value.map((obj) => ({
    id: obj.id,
    database_id: obj.database_id,
    label: obj.label,
  }))
  if (batch.length > 0) emit('add-er-batch', batch)
}
</script>

<template>
  <div class="space-y-2">
    <div v-if="!hideGlobalFilters" data-testid="map-global-filters" class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs shadow-sm">
      <div class="flex flex-wrap items-center gap-3">
        <span class="font-semibold text-slate-700">{{ t('map.enginesLabel') }}</span>
        <label
          v-for="eng in engineChoices"
          :key="eng.value"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.engines.includes(eng.value)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('toggle-engine', eng.value)"
          />
          {{ eng.label }}
        </label>

        <span class="ml-2 font-semibold text-slate-700">{{ t('map.provenanceLabel') }}</span>
        <label
          v-for="prov in provenanceChoices"
          :key="prov"
          class="inline-flex cursor-pointer items-center gap-1 text-slate-600"
        >
          <input
            type="checkbox"
            :checked="filter.provenances.includes(prov)"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('toggle-provenance', prov)"
          />
          {{ prov }}
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-4">
        <label
          class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700"
          :title="(availableUnmappedCount ?? 0) > 0 ? t('map.unmappedAvailableHint', { count: availableUnmappedCount ?? 0 }) : undefined"
        >
          <input
            :checked="filter.show_unmapped_nodes"
            type="checkbox"
            data-testid="filter-unmapped-nodes"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showUnmapped', ($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('map.unmappedToggle') }}</span>
          <span
            v-if="(availableUnmappedCount ?? 0) > 0"
            data-testid="filter-unmapped-available"
            class="inline-flex items-center gap-1 rounded-full border border-amber-200 bg-amber-50 px-1.5 py-0 text-[10px] font-semibold text-amber-800"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-amber-500" aria-hidden="true" />
            {{ availableUnmappedCount }}
          </span>
        </label>

        <label
          class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700"
          :title="(availableSessionBridgeCount ?? 0) > 0 ? t('map.sessionAvailableHint', { count: availableSessionBridgeCount ?? 0 }) : undefined"
        >
          <input
            :checked="filter.show_session_bridges"
            type="checkbox"
            data-testid="filter-session-bridges"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showSession', ($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('map.sessionToggle') }}</span>
          <span
            v-if="(availableSessionBridgeCount ?? 0) > 0"
            data-testid="filter-session-available"
            class="inline-flex items-center gap-1 rounded-full border border-sky-200 bg-sky-50 px-1.5 py-0 text-[10px] font-semibold text-sky-800"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-sky-500" aria-hidden="true" />
            {{ availableSessionBridgeCount }}
          </span>
        </label>

        <label
          class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700"
          :title="(availableIsolatedCount ?? 0) > 0 ? t('map.isolatedAvailableHint', { count: availableIsolatedCount ?? 0 }) : undefined"
        >
          <input
            :checked="hideIsolatedNodes"
            type="checkbox"
            data-testid="toggle-hide-isolated"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:hideIsolatedNodes', ($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('map.hideIsolatedNodes') }}</span>
          <span
            v-if="(availableIsolatedCount ?? 0) > 0"
            data-testid="filter-isolated-available"
            class="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-1.5 py-0 text-[10px] font-semibold text-emerald-800"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
            {{ availableIsolatedCount }}
          </span>
        </label>
      </div>
    </div>

    <div
      v-if="level === 2"
      class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-100/70 px-3 py-2 text-xs"
    >
      <div class="flex flex-wrap items-center gap-3">
        <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
          <input
            :checked="showPrincipals"
            type="checkbox"
            data-testid="toggle-show-principals"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:showPrincipals', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.showPrincipals', { count: hiddenPrincipalCount }) }}
        </label>

        <label
          v-if="showPrincipals"
          class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-600"
        >
          <input
            :checked="hideSystemPrincipals"
            type="checkbox"
            data-testid="toggle-hide-system-principals"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="emit('update:hideSystemPrincipals', ($event.target as HTMLInputElement).checked)"
          />
          {{ t('map.hideSystemPrincipals') }}
        </label>
      </div>

      <span class="text-[11px] text-slate-500">{{ t('map.dblClickHintLevel2') }}</span>
    </div>

    <div
      v-if="level === 3"
      class="space-y-2 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs shadow-sm"
    >
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-slate-600">
          <span class="font-semibold text-tejon-navy">{{ t('map.erFocusedPrefix') }}</span>
          {{ t('map.erFocusedDesc') }}
        </p>
        <div class="flex flex-wrap items-center gap-2">
          <button
            v-if="selectedObjectIds.length > 0"
            type="button"
            data-testid="clear-er-objects-btn"
            class="rounded-lg border border-slate-300 px-2.5 py-1.5 text-[11px] font-medium text-slate-600 hover:bg-slate-50"
            @click="emit('clear-er-objects')"
          >
            <span data-testid="er-clear-all-btn">{{ t('map.erClearSelection') }}</span>
          </button>
          <button
            v-if="hasPayloadNodes"
            type="button"
            data-testid="add-er-to-basket-btn"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E]"
            @click="emit('add-er-basket')"
          >
            <Sparkles class="h-3.5 w-3.5" />
            {{ t('map.addErBasketBtn') }}
          </button>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <input
          :value="erSearchQuery"
          type="text"
          data-testid="er-search-input"
          :placeholder="t('map.erSearchPlaceholder')"
          class="w-64 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
          @input="emit('update:erSearchQuery', ($event.target as HTMLInputElement).value)"
          @keyup.enter="emit('search-er')"
        />
        <button
          type="button"
          data-testid="er-search-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('search-er')"
        >
          <Search class="h-3.5 w-3.5" />
          {{ t('map.erSearchBtn') }}
        </button>

        <span
          v-for="oid in selectedObjectIds.slice(0, MAX_RENDERED_SELECTED_CHIPS)"
          :key="oid"
          :data-testid="`er-selected-chip-${oid}`"
          class="inline-flex items-center gap-1 rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 font-medium text-indigo-800"
        >
          {{ selectedObjectLabels[oid] || oid }}
          <button type="button" class="text-indigo-500 hover:text-indigo-900" @click="emit('remove-er-object', oid)">
            ×
          </button>
        </span>
        <span
          v-if="selectedObjectIds.length > MAX_RENDERED_SELECTED_CHIPS"
          data-testid="er-selected-more"
          class="font-medium text-slate-500"
        >
          {{ t('map.erSelectedMore', { count: selectedObjectIds.length - MAX_RENDERED_SELECTED_CHIPS }) }}
        </span>
      </div>

      <div
        v-if="quickPickTables.length > 0"
        class="space-y-1.5 border-t border-slate-100 pt-2"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <p class="text-[11px] font-semibold text-slate-600">
              {{ t('map.erQuickTablesLabel', { db: activeDbName }) }}
              <span class="font-normal text-slate-400">({{ filteredQuickTables.length }}/{{ quickPickTables.length }})</span>
            </p>
            <input
              v-model="quickFilter"
              type="text"
              data-testid="er-quick-filter-input"
              :placeholder="t('map.erQuickFilterPlaceholder')"
              class="w-40 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:outline-none sm:w-48"
            />
            <select
              v-if="availableSchemas.length > 1"
              v-model="quickSchema"
              data-testid="er-quick-schema-select"
              class="rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] text-slate-700 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="">{{ t('map.erQuickAllSchemas') }}</option>
              <option v-for="sc in availableSchemas" :key="sc" :value="sc">{{ sc }}</option>
            </select>
            <label
              v-if="hasAnyCatalogFk"
              class="inline-flex cursor-pointer items-center gap-1 text-[11px] font-medium text-slate-600"
            >
              <input
                v-model="onlyWithFk"
                type="checkbox"
                data-testid="er-quick-only-fk"
                class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
              />
              {{ t('map.erQuickOnlyFk') }}
            </label>
          </div>

          <div class="flex flex-wrap items-center gap-1.5">
            <button
              v-if="quickPickTables.length > 1"
              type="button"
              data-testid="er-quick-top-connected-btn"
              class="rounded border border-indigo-200 bg-indigo-50 px-2 py-0.5 text-[11px] font-semibold text-indigo-800 hover:bg-indigo-100"
              @click="addTopConnectedTables"
            >
              {{ t('map.erQuickTopConnectedBtn') }}
            </button>
            <button
              v-if="filteredQuickTables.length > 0"
              type="button"
              data-testid="er-select-all-btn"
              class="rounded border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-tejon-emerald-dark hover:bg-emerald-100"
              @click="selectAllFilteredTables"
            >
              {{ t(isQuickFilterActive ? 'map.erSelectFilteredBtn' : 'map.erSelectAllBtn', { count: filteredQuickTables.length }) }}
            </button>
          </div>
        </div>

        <p v-if="filteredQuickTables.length === 0" class="text-[11px] text-slate-400">
          {{ t('map.erQuickNoMatch') }}
        </p>

        <div v-else class="flex max-h-24 flex-wrap gap-1.5 overflow-y-auto pr-1">
          <button
            v-for="obj in visibleQuickTables"
            :key="obj.id"
            type="button"
            :data-testid="`er-quick-table-${obj.id}`"
            class="inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[11px] transition"
            :class="
              selectedObjectIds.includes(obj.id)
                ? 'border-tejon-emerald-dark bg-emerald-50 font-semibold text-tejon-emerald-dark'
                : 'border-slate-200 bg-slate-50 text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50/50'
            "
            @click="emit('toggle-er-object', obj)"
          >
            <span>{{ selectedObjectIds.includes(obj.id) ? '✓ ' : '+ ' }}{{ obj.label }}</span>
            <span
              v-if="obj.fkCount > 0"
              class="rounded bg-slate-200/70 px-1 text-[9px] font-semibold text-slate-600"
            >
              {{ obj.fkCount }} FK
            </span>
          </button>
        </div>

        <p
          v-if="filteredQuickTables.length > MAX_RENDERED_QUICK_TABLES"
          class="text-[10px] text-slate-400"
        >
          {{ t('map.erQuickShowingCap', { shown: MAX_RENDERED_QUICK_TABLES, total: filteredQuickTables.length }) }}
        </p>
      </div>

      <div v-if="erSearchHits.length > 0" class="flex flex-wrap gap-1.5 pt-1">
        <button
          v-for="hit in erSearchHits"
          :key="hit.id"
          type="button"
          class="rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] hover:border-tejon-emerald hover:bg-emerald-50"
          @click="emit('add-er-hit', hit)"
        >
          + {{ hit.database_name }}.{{ hit.schema_name ? `${hit.schema_name}.` : '' }}{{ hit.name }}
        </button>
      </div>
    </div>
  </div>
</template>
