<script setup lang="ts">
import { ChevronDown, ChevronRight, Trash2 } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from '../i18n'
import type {
  CatalogServerOption,
  ReportCatalogMeta,
  ReportCleanupCriteria,
  ReportPresetRecord,
  ReportRequest,
  ReportScopeMode,
  ReportTemplate,
} from '../types/models'
import { dbStatusDotClass, isDatabaseStatus } from '../utils/dbStatus'
import { ALL_EXECUTIVE_KPIS, ALL_TOP_TABLE_COLUMNS, statusDisplayLabel } from '../utils/reportOptions'
import { formatSizeMB } from '../utils/storageSizing'

const props = withDefaults(
  defineProps<{
    modelValue: ReportRequest
    meta: ReportCatalogMeta | null
    presets?: ReportPresetRecord[]
    savingPreset?: boolean
  }>(),
  {
    presets: () => [],
    savingPreset: false,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', next: ReportRequest): void
  (e: 'select-template', tpl: ReportTemplate): void
  (e: 'save-preset', payload: { name: string; description: string }): void
  (e: 'apply-preset', preset: ReportPresetRecord): void
  (e: 'delete-preset', preset: ReportPresetRecord): void
}>()

const { t } = useI18n()

const dbSearch = ref('')
const dbVisibleCap = ref(100)
const dbServerFilter = ref<string[]>([])
const showPresetForm = ref(false)
const presetName = ref('')
const presetDesc = ref('')
const openPanels = ref({
  presets: true,
  scope: true,
  sections: true,
  branding: true,
})

const selectedTemplateDesc = computed(() =>
  templates.value.find((tpl) => tpl.id === props.modelValue.template)?.desc ?? ''
)

const activeSectionsCount = computed(() => {
  const s = props.modelValue.sections
  return [
    s.executive_kpis,
    s.database_inventory,
    s.top_tables,
    s.migration_blockers,
    s.cross_dependencies,
    s.access_accounts,
    Boolean(s.access_risks),
    Boolean(s.failing_jobs),
    s.cleanup_candidates,
  ].filter(Boolean).length
})

function togglePresetSaveForm(): void {
  openPanels.value.presets = true
  showPresetForm.value = !showPresetForm.value
}

function formatServerEndpoint(srv: CatalogServerOption): string {
  const host = srv.host?.trim() ?? ''
  if (!host) return srv.instance_name?.trim() ?? ''
  let out = host
  if (srv.port && srv.port > 0) out += `:${srv.port}`
  if (srv.instance_name?.trim()) out += `\\${srv.instance_name.trim()}`
  return out
}

function selectAllServers(): void {
  patchScope({ server_ids: (props.meta?.servers ?? []).map((s) => s.id) })
}

function refineDatabasesFromServers(): void {
  dbServerFilter.value = [...props.modelValue.scope.server_ids]
  dbVisibleCap.value = 100
  patchScope({ mode: 'databases' })
}

function toggleDbServerFilter(id: string): void {
  const cur = dbServerFilter.value
  dbServerFilter.value = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]
  dbVisibleCap.value = 100
}

function clearDbServerFilter(): void {
  dbServerFilter.value = []
  dbVisibleCap.value = 100
}

const activeFilterCount = computed(() => {
  const s = props.modelValue.scope
  let n = 0
  if (s.operational_statuses.length > 0) n++
  if (s.only_unmapped) n++
  if (s.only_favorites) n++
  if (s.include_system_dbs) n++
  if (s.include_not_visible) n++
  if ((s.min_inactive_days ?? 0) > 0) n++
  return n
})

function resetScopeFilters(): void {
  patchScope({
    operational_statuses: [],
    only_unmapped: false,
    only_favorites: false,
    include_system_dbs: false,
    include_not_visible: false,
    min_inactive_days: 0,
  })
}

const cleanupCriteria = computed<ReportCleanupCriteria>(() => ({
  include_low_status: props.modelValue.sections.cleanup_criteria?.include_low_status ?? true,
  include_idle: props.modelValue.sections.cleanup_criteria?.include_idle ?? true,
  idle_days: props.modelValue.sections.cleanup_criteria?.idle_days ?? 30,
  include_unmapped: props.modelValue.sections.cleanup_criteria?.include_unmapped ?? false,
  include_not_visible: props.modelValue.sections.cleanup_criteria?.include_not_visible ?? true,
  include_high_space: props.modelValue.sections.cleanup_criteria?.include_high_space ?? true,
  min_reclaim_mb: props.modelValue.sections.cleanup_criteria?.min_reclaim_mb ?? 50,
}))

function patchCleanupCriteria(partial: Partial<ReportCleanupCriteria>): void {
  patchSections({
    cleanup_criteria: { ...cleanupCriteria.value, ...partial },
  })
}

function submitPreset(): void {
  const clean = presetName.value.trim()
  if (!clean) return
  emit('save-preset', { name: clean, description: presetDesc.value.trim() })
  presetName.value = ''
  presetDesc.value = ''
  showPresetForm.value = false
}

const ALL_STATUSES = ['active', 'testing', 'backup', 'unused', 'deprecated', 'decommissioned', 'unclassified'] as const

const kpiItemDefs = computed<Array<{ id: string; label: string; desc: string }>>(() => [
  { id: 'servers', label: t('reports.kpiServers'), desc: t('reports.kpiServersDesc') },
  { id: 'databases', label: t('reports.kpiDatabases'), desc: t('reports.kpiDatabasesDesc') },
  { id: 'total_size', label: t('reports.kpiTotalSize'), desc: t('reports.kpiTotalSizeDesc') },
  { id: 'identified', label: t('reports.kpiIdentified'), desc: t('reports.kpiIdentifiedDesc') },
  { id: 'cleanup', label: t('reports.kpiCleanup'), desc: t('reports.kpiCleanupDesc') },
  { id: 'reclaimable', label: t('reports.kpiReclaimable'), desc: t('reports.kpiReclaimableDesc') },
])

const topTableColumnDefs = computed<Array<{ id: string; label: string; hint?: string }>>(() => [
  { id: 'server', label: t('reports.topTblColServer') },
  { id: 'database', label: t('reports.topTblColDatabase') },
  { id: 'object', label: t('reports.topTblColObject') },
  { id: 'rows', label: t('reports.topTblColRows'), hint: t('reports.topTblColRowsHint') },
  { id: 'total', label: t('reports.topTblColTotal'), hint: t('reports.topTblColTotalHint') },
  { id: 'data', label: t('reports.topTblColData'), hint: t('reports.topTblColDataHint') },
  { id: 'indexes', label: t('reports.topTblColIndexes'), hint: t('reports.topTblColIndexesHint') },
  { id: 'lob', label: t('reports.topTblColLob'), hint: t('reports.topTblColLobHint') },
  { id: 'unused', label: t('reports.topTblColUnused'), hint: t('reports.topTblColUnusedHint') },
  { id: 'heavy_cols', label: t('reports.topTblColHeavyCols'), hint: t('reports.topTblColHeavyColsHint') },
])

const selectedKPIs = computed<string[]>(() =>
  props.modelValue.sections.kpi_items?.length ? props.modelValue.sections.kpi_items : [...ALL_EXECUTIVE_KPIS],
)

const selectedTopTableCols = computed<string[]>(() =>
  props.modelValue.sections.top_tables_columns?.length ? props.modelValue.sections.top_tables_columns : [...ALL_TOP_TABLE_COLUMNS],
)

function toggleKPIItem(kpiId: string): void {
  const cur = selectedKPIs.value
  let next: string[]
  if (cur.includes(kpiId)) {
    if (cur.length <= 1) return
    next = cur.filter((k) => k !== kpiId)
  } else {
    const order = [...ALL_EXECUTIVE_KPIS] as string[]
    next = [...cur, kpiId].sort((a, b) => order.indexOf(a) - order.indexOf(b))
  }
  patchSections({ kpi_items: next })
}

function toggleTopTableCol(colId: string): void {
  const cur = selectedTopTableCols.value
  let next: string[]
  if (cur.includes(colId)) {
    if (cur.length <= 1) return
    next = cur.filter((c) => c !== colId)
  } else {
    const order = [...ALL_TOP_TABLE_COLUMNS] as string[]
    next = [...cur, colId].sort((a, b) => order.indexOf(a) - order.indexOf(b))
  }
  patchSections({ top_tables_columns: next })
}

const inventoryColumnDefs = computed<Array<{ id: string; label: string; hint?: string }>>(() => [
  { id: 'server', label: t('reports.colServer') },
  { id: 'server_host', label: t('reports.colServerHost'), hint: t('reports.colServerHostHint') },
  { id: 'server_port', label: t('reports.colServerPort'), hint: t('reports.colServerPortHint') },
  { id: 'server_instance', label: t('reports.colServerInstance'), hint: t('reports.colServerInstanceHint') },
  { id: 'engine', label: t('reports.colEngine') },
  { id: 'database', label: t('reports.colDatabase') },
  { id: 'operational_status', label: t('reports.colStatus') },
  { id: 'applications', label: t('reports.colApps') },
  { id: 'owner', label: t('reports.colOwner') },
  { id: 'description', label: t('reports.colDesc') },
  { id: 'size_total', label: t('reports.colSize') },
  { id: 'size_breakdown', label: t('reports.colBreakdown') },
  { id: 'objects_count', label: t('reports.colObjects') },
  { id: 'routines_count', label: t('reports.colRoutines'), hint: t('reports.colRoutinesHint') },
  { id: 'activity', label: t('reports.colActivity'), hint: t('reports.colActivityHint') },
  { id: 'last_use', label: t('reports.colLastUse'), hint: t('reports.colLastUseHint') },
  { id: 'days_inactive', label: t('reports.colDaysInactive') },
  { id: 'sessions', label: t('reports.colSessions'), hint: t('reports.colSessionsHint') },
  { id: 'last_scanned', label: t('reports.colLastScanned') },
])

const templates = computed<Array<{ id: ReportTemplate; title: string; desc: string }>>(() => [
  { id: 'inventory', title: t('reports.templateInventory'), desc: t('reports.templateInventoryDesc') },
  { id: 'migration', title: t('reports.templateMigration'), desc: t('reports.templateMigrationDesc') },
  { id: 'cleanup', title: t('reports.templateCleanup'), desc: t('reports.templateCleanupDesc') },
])

const scopeModes = computed<Array<{ id: ReportScopeMode; label: string }>>(() => [
  { id: 'all', label: t('reports.scopeModeAll') },
  { id: 'servers', label: t('reports.scopeModeServers') },
  { id: 'databases', label: t('reports.scopeModeDatabases') },
  { id: 'application', label: t('reports.scopeModeApplication') },
  { id: 'bookmark_group', label: t('reports.scopeModeBookmarkGroup') },
])

const filteredDBs = computed(() => {
  const all = props.meta?.databases ?? []
  const needle = dbSearch.value.trim().toLowerCase()
  return all.filter((db) => {
    if (!props.modelValue.scope.include_system_dbs && db.is_system) return false
    if (!props.modelValue.scope.include_not_visible && db.state === 'NOT_VISIBLE_IN_LAST_SCAN') return false
    if (dbServerFilter.value.length > 0 && !dbServerFilter.value.includes(db.server_id)) return false
    if (!needle) return true
    return `${db.server_name} ${db.server_host ?? ''} ${db.name} ${db.app_names}`.toLowerCase().includes(needle)
  })
})

const visibleDBs = computed(() => filteredDBs.value.slice(0, dbVisibleCap.value))
const redactLocked = computed(() => Boolean(props.meta?.enforce_host_redaction))

function statusText(status: string): string {
  return statusDisplayLabel(status, t)
}

function patchScope(partial: Partial<ReportRequest['scope']>): void {
  emit('update:modelValue', {
    ...props.modelValue,
    scope: { ...props.modelValue.scope, ...partial },
  })
}

function patchSections(partial: Partial<ReportRequest['sections']>, markCustom = true): void {
  emit('update:modelValue', {
    ...props.modelValue,
    template: markCustom ? 'custom' : props.modelValue.template,
    sections: { ...props.modelValue.sections, ...partial },
  })
}

function patchBranding(partial: Partial<ReportRequest['branding']>): void {
  emit('update:modelValue', {
    ...props.modelValue,
    branding: { ...props.modelValue.branding, ...partial },
  })
}

function toggleServer(id: string): void {
  const cur = props.modelValue.scope.server_ids
  const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]
  patchScope({ server_ids: next })
}

function toggleDatabase(id: string): void {
  const cur = props.modelValue.scope.database_ids
  const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]
  patchScope({ database_ids: next })
}

function selectVisibleDatabases(): void {
  const next = new Set(props.modelValue.scope.database_ids)
  for (const db of filteredDBs.value) next.add(db.id)
  patchScope({ database_ids: [...next] })
}

function toggleStatusFilter(status: string): void {
  const cur = props.modelValue.scope.operational_statuses
  const next = cur.includes(status) ? cur.filter((x) => x !== status) : [...cur, status]
  patchScope({ operational_statuses: next })
}

function toggleColumn(colId: string): void {
  const cur = props.modelValue.sections.inventory_columns
  let next: string[]
  if (cur.includes(colId)) {
    if (cur.length <= 1) return
    next = cur.filter((c) => c !== colId)
  } else {
    const order = inventoryColumnDefs.value.map((d) => d.id)
    next = [...cur, colId].sort((a, b) => order.indexOf(a) - order.indexOf(b))
  }
  patchSections({ inventory_columns: next })
}

function applyColumnPreset(preset: 'all' | 'exec' | 'tech'): void {
  if (preset === 'all') {
    patchSections({ inventory_columns: inventoryColumnDefs.value.map((c) => c.id) })
  } else if (preset === 'exec') {
    patchSections({ inventory_columns: ['server', 'database', 'operational_status', 'applications', 'size_total'] })
  } else {
    patchSections({
      inventory_columns: ['server', 'server_host', 'server_port', 'server_instance', 'engine', 'database', 'operational_status', 'size_total', 'size_breakdown', 'objects_count', 'routines_count', 'activity', 'last_use', 'sessions'],
    })
  }
}
</script>

<template>
  <aside class="min-w-0 space-y-3">
    <!-- Quick templates -->
    <section class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm">
      <div class="mb-2 flex items-center justify-between gap-2">
        <h2 class="text-xs font-semibold uppercase tracking-wide text-slate-600">{{ t('reports.templatesTitle') }}</h2>
        <span
          v-if="modelValue.template === 'custom'"
          class="rounded-full border border-teal-200 bg-teal-50 px-2 py-0.5 text-[10px] font-semibold text-teal-800"
        >
          {{ t('reports.templateCustomBadge') }}
        </span>
      </div>
      <div class="grid grid-cols-3 gap-1.5">
        <button
          v-for="tpl in templates"
          :key="tpl.id"
          type="button"
          :data-testid="`report-tpl-${tpl.id}`"
          :title="tpl.desc"
          class="min-w-0 rounded-lg border px-2 py-2 text-center transition"
          :class="modelValue.template === tpl.id
            ? 'border-teal-600 bg-teal-50 text-teal-950 ring-1 ring-teal-500/30'
            : 'border-slate-200 bg-slate-50/60 text-slate-700 hover:border-slate-300 hover:bg-white'"
          @click="emit('select-template', tpl.id)"
        >
          <div class="line-clamp-2 text-[11px] font-semibold leading-tight">{{ tpl.title }}</div>
        </button>
      </div>
      <p v-if="selectedTemplateDesc" class="mt-2 truncate text-[11px] text-slate-500" :title="selectedTemplateDesc">
        {{ selectedTemplateDesc }}
      </p>
    </section>

    <!-- Saved report presets -->
    <section class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          data-testid="report-accordion-presets"
          :aria-expanded="openPanels.presets"
          class="flex min-w-0 items-center gap-1.5 text-left text-xs font-semibold uppercase tracking-wide text-slate-600 hover:text-slate-900"
          @click="openPanels.presets = !openPanels.presets"
        >
          <ChevronDown v-if="openPanels.presets" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <ChevronRight v-else class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ t('reports.presetsTitle') }}</span>
          <span v-if="presets.length" class="rounded-full bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
            {{ presets.length }}
          </span>
        </button>
        <button
          type="button"
          data-testid="report-preset-toggle-save"
          class="text-[11px] font-semibold text-teal-700 hover:underline"
          @click="togglePresetSaveForm"
        >
          {{ showPresetForm ? t('reports.presetCancelBtn') : t('reports.presetSaveToggle') }}
        </button>
      </div>
      <div v-show="openPanels.presets" class="space-y-2.5">
        <form v-if="showPresetForm" class="space-y-2 rounded-lg border border-slate-200 bg-slate-50 p-2.5" @submit.prevent="submitPreset">
        <input
          v-model="presetName"
          type="text"
          data-testid="report-preset-name"
          :placeholder="t('reports.presetNamePlaceholder')"
          class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs focus:border-teal-600 focus:outline-none"
        />
        <input
          v-model="presetDesc"
          type="text"
          :placeholder="t('reports.presetDescPlaceholder')"
          class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs focus:border-teal-600 focus:outline-none"
        />
        <button
          type="submit"
          data-testid="report-preset-save-btn"
          :disabled="savingPreset || !presetName.trim()"
          class="w-full rounded bg-teal-700 px-2.5 py-1 text-xs font-semibold text-white hover:bg-teal-800 disabled:opacity-50"
        >
          {{ t('reports.presetSaveBtn') }}
        </button>
      </form>
      <p v-if="!presets.length" class="text-[11px] text-slate-500">{{ t('reports.presetEmpty') }}</p>
      <ul v-else class="max-h-40 space-y-1 overflow-y-auto">
        <li
          v-for="p in presets"
          :key="p.id"
          :data-testid="`report-preset-item-${p.id}`"
          class="flex items-center justify-between gap-1 rounded-md border border-slate-200 bg-slate-50/70 px-2 py-1"
        >
          <button
            type="button"
            class="min-w-0 flex-1 text-left"
            @click="emit('apply-preset', p)"
          >
            <div class="truncate text-xs font-semibold text-slate-800 hover:text-teal-800">{{ p.name }}</div>
            <div v-if="p.description" class="truncate text-[10px] text-slate-500">{{ p.description }}</div>
          </button>
          <button
            type="button"
            :data-testid="`report-preset-delete-${p.id}`"
            :aria-label="t('reports.presetDeleteAria', { name: p.name })"
            :title="t('reports.presetDeleteAria', { name: p.name })"
            class="shrink-0 rounded p-1 text-slate-400 hover:bg-rose-50 hover:text-rose-700"
            @click="emit('delete-preset', p)"
          >
            <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </li>
      </ul>
      </div>
    </section>

    <!-- Granular scope -->
    <section class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          data-testid="report-accordion-scope"
          :aria-expanded="openPanels.scope"
          class="flex min-w-0 items-center gap-1.5 text-left text-xs font-semibold uppercase tracking-wide text-slate-600 hover:text-slate-900"
          @click="openPanels.scope = !openPanels.scope"
        >
          <ChevronDown v-if="openPanels.scope" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <ChevronRight v-else class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ t('reports.scopeTitle') }}</span>
        </button>
        <div v-if="activeFilterCount > 0" class="flex items-center gap-2 text-[10px]">
          <span class="rounded-full border border-teal-200 bg-teal-50 px-1.5 py-0.5 font-medium text-teal-800">
            {{ t('reports.scopeActiveFilters', { count: activeFilterCount }) }}
          </span>
          <button
            type="button"
            data-testid="report-scope-reset-filters"
            class="font-medium text-slate-600 hover:text-slate-900 hover:underline"
            @click="resetScopeFilters"
          >
            {{ t('reports.scopeResetFilters') }}
          </button>
        </div>
      </div>
      <div v-show="openPanels.scope" class="space-y-3">
      <div class="flex flex-wrap gap-1.5">
        <button
          v-for="mode in scopeModes"
          :key="mode.id"
          type="button"
          :data-testid="`report-scope-${mode.id}`"
          class="rounded-md border px-2.5 py-1 text-[11px] font-medium transition"
          :class="modelValue.scope.mode === mode.id
            ? 'border-slate-900 bg-slate-900 text-white'
            : 'border-slate-200 bg-white text-slate-700 hover:bg-slate-50'"
          @click="patchScope({ mode: mode.id })"
        >
          {{ mode.label }}
        </button>
      </div>

      <!-- Servers picker -->
      <div v-if="modelValue.scope.mode === 'servers'" class="space-y-2">
        <div v-if="meta?.servers?.length" class="flex items-center justify-between text-[11px] text-slate-600">
          <span>
            {{
              modelValue.scope.server_ids.length === 0
                ? t('reports.scopeServersAllActive', { total: meta.servers.length })
                : t('reports.scopeServersSelected', { selected: modelValue.scope.server_ids.length, total: meta.servers.length })
            }}
          </span>
          <div class="flex gap-2">
            <button type="button" data-testid="report-servers-select-all" class="text-teal-700 hover:underline" @click="selectAllServers">
              {{ t('reports.scopeServersAll') }}
            </button>
            <button type="button" data-testid="report-servers-clear" class="text-slate-500 hover:underline" @click="patchScope({ server_ids: [] })">
              {{ t('reports.scopeClearSelection') }}
            </button>
          </div>
        </div>
        <div class="max-h-44 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2">
          <p v-if="!(meta?.servers?.length)" class="text-xs text-slate-500">{{ t('reports.scopeNoServers') }}</p>
          <label
            v-for="srv in meta?.servers ?? []"
            :key="srv.id"
            class="flex cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-xs hover:bg-slate-50"
          >
            <span class="flex min-w-0 items-center gap-2">
              <input
                type="checkbox"
                :data-testid="`report-srv-${srv.id}`"
                :checked="modelValue.scope.server_ids.includes(srv.id)"
                class="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                @change="toggleServer(srv.id)"
              />
              <span class="min-w-0">
                <span class="block truncate font-medium text-slate-800">{{ srv.name }}</span>
                <span v-if="formatServerEndpoint(srv) || srv.database_count" class="block truncate text-[10px] text-slate-500">
                  {{ [formatServerEndpoint(srv), `${srv.database_count} BD`].filter(Boolean).join(' · ') }}
                </span>
              </span>
            </span>
            <span class="shrink-0 text-right text-[11px] text-slate-500">
              <span class="block">{{ formatSizeMB(srv.total_size_mb) || ((srv.unmeasured_db_count ?? 0) > 0 ? t('storage.notMeasured') : '0 MB') }}</span>
              <span v-if="(srv.unmeasured_db_count ?? 0) > 0 && formatSizeMB(srv.total_size_mb)" class="block text-[9px] text-amber-800">
                {{ t('storage.unmeasuredCountHint', { count: srv.unmeasured_db_count ?? 0 }) }}
              </span>
            </span>
          </label>
        </div>
        <button
          v-if="meta?.servers?.length"
          type="button"
          data-testid="report-servers-refine-dbs"
          class="w-full rounded-md border border-teal-200 bg-teal-50/70 px-2.5 py-1 text-[11px] font-medium text-teal-800 hover:bg-teal-100"
          @click="refineDatabasesFromServers"
        >
          {{ t('reports.scopeRefineDBs') }}
        </button>
      </div>

      <!-- Databases picker -->
      <div v-if="modelValue.scope.mode === 'databases'" class="space-y-2">
        <div v-if="meta?.servers?.length" class="space-y-1">
          <div class="text-[10px] font-medium text-slate-500">{{ t('reports.scopeFilterByServers') }}</div>
          <div class="flex flex-wrap gap-1">
            <button
              type="button"
              data-testid="report-db-srv-filter-all"
              class="rounded-full border px-2 py-0.5 text-[10px] font-medium transition"
              :class="dbServerFilter.length === 0
                ? 'border-teal-600 bg-teal-50 text-teal-900'
                : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'"
              @click="clearDbServerFilter"
            >
              {{ t('reports.scopeServersAll') }}
            </button>
            <button
              v-for="srv in meta.servers"
              :key="srv.id"
              type="button"
              :data-testid="`report-db-srv-filter-${srv.id}`"
              :title="formatServerEndpoint(srv) || srv.name"
              class="max-w-[140px] truncate rounded-full border px-2 py-0.5 text-[10px] font-medium transition"
              :class="dbServerFilter.includes(srv.id)
                ? 'border-teal-600 bg-teal-50 text-teal-900'
                : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'"
              @click="toggleDbServerFilter(srv.id)"
            >
              {{ srv.name }}
            </button>
          </div>
        </div>
        <input
          v-model="dbSearch"
          type="text"
          :placeholder="t('reports.scopeSearchDB')"
          class="w-full rounded-md border border-slate-300 px-2.5 py-1.5 text-xs focus:border-teal-600 focus:outline-none"
        />
        <div class="flex items-center justify-between text-[11px] text-slate-600">
          <span>{{ t('reports.scopeSelectedCount', { count: modelValue.scope.database_ids.length }) }}</span>
          <div class="flex gap-2">
            <button type="button" class="text-teal-700 hover:underline" @click="selectVisibleDatabases">{{ t('reports.scopeSelectVisible') }}</button>
            <button type="button" class="text-slate-500 hover:underline" @click="patchScope({ database_ids: [] })">{{ t('reports.scopeClearSelection') }}</button>
          </div>
        </div>
        <div class="max-h-52 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2">
          <label
            v-for="db in visibleDBs"
            :key="db.id"
            class="flex cursor-pointer items-center justify-between gap-2 rounded px-2 py-1 text-xs hover:bg-slate-50"
          >
            <span class="flex min-w-0 items-center gap-2">
              <input
                type="checkbox"
                :data-testid="`report-db-${db.id}`"
                :checked="modelValue.scope.database_ids.includes(db.id)"
                class="rounded border-slate-300 text-teal-600 focus:ring-teal-500"
                @change="toggleDatabase(db.id)"
              />
              <span
                class="h-2 w-2 shrink-0 rounded-full"
                :class="isDatabaseStatus(db.operational_status) ? dbStatusDotClass(db.operational_status) : 'bg-slate-300'"
              />
              <span class="truncate">
                <span class="font-medium text-slate-800">{{ db.name }}</span>
                <span class="ml-1 text-[10px] text-slate-500">{{ db.server_name }}</span>
              </span>
            </span>
            <span class="shrink-0 text-[10px] text-slate-500">{{ db.size_measured === false ? t('storage.notMeasured') : (formatSizeMB(db.size_mb) || '0 MB') }}</span>
          </label>
          <button
            v-if="filteredDBs.length > visibleDBs.length"
            type="button"
            class="mt-1 w-full rounded border border-slate-200 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
            @click="dbVisibleCap += 100"
          >
            {{ t('reports.scopeShowMore', { shown: visibleDBs.length, total: filteredDBs.length }) }}
          </button>
        </div>
      </div>

      <!-- Application picker -->
      <div v-if="modelValue.scope.mode === 'application'">
        <p v-if="!(meta?.applications?.length)" class="text-xs text-slate-500">{{ t('reports.scopeNoApps') }}</p>
        <select
          v-else
          :value="modelValue.scope.application_id"
          class="w-full rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-teal-600 focus:outline-none"
          @change="patchScope({ application_id: ($event.target as HTMLSelectElement).value })"
        >
          <option value="">{{ t('reports.scopeChooseApp') }}</option>
          <option v-for="app in meta.applications" :key="app.id" :value="app.id">{{ app.name }}</option>
        </select>
      </div>

      <!-- Bookmark group picker -->
      <div v-if="modelValue.scope.mode === 'bookmark_group'">
        <p v-if="!(meta?.bookmark_groups?.length)" class="text-xs text-slate-500">{{ t('reports.scopeNoGroups') }}</p>
        <select
          v-else
          :value="modelValue.scope.bookmark_group"
          class="w-full rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-teal-600 focus:outline-none"
          @change="patchScope({ bookmark_group: ($event.target as HTMLSelectElement).value })"
        >
          <option value="">{{ t('reports.scopeChooseGroup') }}</option>
          <option v-for="g in meta.bookmark_groups" :key="g" :value="g">{{ g }}</option>
        </select>
      </div>

      <!-- Operational statuses -->
      <div>
        <div class="mb-1.5 text-[11px] font-medium text-slate-600">{{ t('reports.scopeStatusFilter') }}</div>
        <div class="flex flex-wrap gap-1">
          <button
            v-for="st in ALL_STATUSES"
            :key="st"
            type="button"
            class="flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-medium transition"
            :class="modelValue.scope.operational_statuses.includes(st)
              ? 'border-teal-600 bg-teal-50 text-teal-900'
              : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'"
            @click="toggleStatusFilter(st)"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="isDatabaseStatus(st) ? dbStatusDotClass(st) : 'bg-slate-300'" />
            {{ statusText(st) }}
          </button>
        </div>
      </div>

      <!-- Boolean scope toggles -->
      <div class="space-y-1.5 border-t border-slate-100 pt-2 text-xs text-slate-700">
        <label class="flex cursor-pointer items-center gap-2">
          <input type="checkbox" :checked="modelValue.scope.only_unmapped" class="rounded border-slate-300 text-teal-600" @change="patchScope({ only_unmapped: ($event.target as HTMLInputElement).checked })" />
          {{ t('reports.filterOnlyUnmapped') }}
        </label>
        <label class="flex cursor-pointer items-center gap-2">
          <input type="checkbox" :checked="modelValue.scope.only_favorites" class="rounded border-slate-300 text-teal-600" @change="patchScope({ only_favorites: ($event.target as HTMLInputElement).checked })" />
          {{ t('reports.filterOnlyFavorites') }}
        </label>
        <label class="flex cursor-pointer items-center gap-2">
          <input type="checkbox" :checked="modelValue.scope.include_system_dbs" class="rounded border-slate-300 text-teal-600" @change="patchScope({ include_system_dbs: ($event.target as HTMLInputElement).checked })" />
          {{ t('reports.filterIncludeSystem') }}
        </label>
        <label class="flex cursor-pointer items-center gap-2">
          <input type="checkbox" :checked="modelValue.scope.include_not_visible" class="rounded border-slate-300 text-teal-600" @change="patchScope({ include_not_visible: ($event.target as HTMLInputElement).checked })" />
          {{ t('reports.filterIncludeNotVisible') }}
        </label>
        <label class="flex items-center justify-between gap-2 pt-1 text-[11px] text-slate-600">
          <span>{{ t('reports.minInactiveLabel') }}</span>
          <select
            data-testid="report-min-inactive-days"
            :value="modelValue.scope.min_inactive_days ?? 0"
            class="rounded border border-slate-300 bg-white px-2 py-0.5 text-xs text-slate-800 focus:border-teal-600 focus:outline-none"
            @change="patchScope({ min_inactive_days: Number(($event.target as HTMLSelectElement).value) || 0 })"
          >
            <option :value="0">{{ t('reports.minInactiveAny') }}</option>
            <option :value="30">{{ t('reports.minInactiveDays', { days: 30 }) }}</option>
            <option :value="60">{{ t('reports.minInactiveDays', { days: 60 }) }}</option>
            <option :value="90">{{ t('reports.minInactiveDays', { days: 90 }) }}</option>
            <option :value="180">{{ t('reports.minInactiveDays', { days: 180 }) }}</option>
          </select>
        </label>
      </div>
      </div>
    </section>

    <!-- Sections & columns -->
    <section class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          data-testid="report-accordion-sections"
          :aria-expanded="openPanels.sections"
          class="flex min-w-0 items-center gap-1.5 text-left text-xs font-semibold uppercase tracking-wide text-slate-600 hover:text-slate-900"
          @click="openPanels.sections = !openPanels.sections"
        >
          <ChevronDown v-if="openPanels.sections" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <ChevronRight v-else class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ t('reports.sectionsTitle') }}</span>
        </button>
        <span class="rounded-full bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
          {{ t('reports.sectionsSummaryBadge', { sections: activeSectionsCount, cols: modelValue.sections.inventory_columns.length }) }}
        </span>
      </div>
      <div v-show="openPanels.sections" class="space-y-3">
      <div class="space-y-2 text-xs text-slate-700">
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-executive_kpis" :checked="modelValue.sections.executive_kpis" class="rounded border-slate-300 text-teal-600" @change="patchSections({ executive_kpis: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secKPIs') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secKPIsDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-database_inventory" :checked="modelValue.sections.database_inventory" class="rounded border-slate-300 text-teal-600" @change="patchSections({ database_inventory: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secInventory') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secInventoryDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-top_tables" :checked="modelValue.sections.top_tables" class="rounded border-slate-300 text-teal-600" @change="patchSections({ top_tables: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secTopTables') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secTopTablesDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-migration_blockers" :checked="modelValue.sections.migration_blockers" class="rounded border-slate-300 text-teal-600" @change="patchSections({ migration_blockers: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secBlockers') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secBlockersDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-cross_dependencies" :checked="modelValue.sections.cross_dependencies" class="rounded border-slate-300 text-teal-600" @change="patchSections({ cross_dependencies: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secDependencies') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secDependenciesDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-access_accounts" :checked="modelValue.sections.access_accounts" class="rounded border-slate-300 text-teal-600" @change="patchSections({ access_accounts: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secAccounts') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secAccountsDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-access-risks" :checked="Boolean(modelValue.sections.access_risks)" class="rounded border-slate-300 text-teal-600" @change="patchSections({ access_risks: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secAccessRisks') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secAccessRisksDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-failing-jobs" :checked="Boolean(modelValue.sections.failing_jobs)" class="rounded border-slate-300 text-teal-600" @change="patchSections({ failing_jobs: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secFailingJobs') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secFailingJobsDesc') }}</p>
        </div>
        <div>
          <label class="flex cursor-pointer items-center gap-2 font-medium text-slate-800">
            <input type="checkbox" data-testid="report-sec-cleanup" :checked="modelValue.sections.cleanup_candidates" class="rounded border-slate-300 text-teal-600" @change="patchSections({ cleanup_candidates: ($event.target as HTMLInputElement).checked })" />
            {{ t('reports.secCleanup') }}
          </label>
          <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.secCleanupDesc') }}</p>
        </div>
      </div>

      <!-- Executive KPI selector -->
      <div v-if="modelValue.sections.executive_kpis" class="border-t border-slate-100 pt-2.5">
        <div class="mb-2 text-[11px] font-medium text-slate-600">{{ t('reports.kpiItemsTitle') }}</div>
        <div class="space-y-1 text-[11px] text-slate-700">
          <div v-for="kpi in kpiItemDefs" :key="kpi.id">
            <label class="flex cursor-pointer items-center gap-1.5 font-medium">
              <input
                type="checkbox"
                :data-testid="`report-kpi-opt-${kpi.id}`"
                :checked="selectedKPIs.includes(kpi.id)"
                class="rounded border-slate-300 text-teal-600"
                @change="toggleKPIItem(kpi.id)"
              />
              <span>{{ kpi.label }}</span>
            </label>
            <p class="pl-5 text-[10px] leading-snug text-slate-500">{{ kpi.desc }}</p>
          </div>
        </div>
      </div>

      <!-- Inventory columns -->
      <div v-if="modelValue.sections.database_inventory" class="border-t border-slate-100 pt-2.5">
        <div class="mb-2 flex items-center justify-between">
          <span class="text-[11px] font-medium text-slate-600">{{ t('reports.columnsTitle') }}</span>
          <div class="flex gap-1.5 text-[10px]">
            <button type="button" class="text-teal-700 hover:underline" @click="applyColumnPreset('all')">{{ t('reports.presetAllCols') }}</button>
            <button type="button" class="text-teal-700 hover:underline" @click="applyColumnPreset('exec')">{{ t('reports.presetExecCols') }}</button>
            <button type="button" class="text-teal-700 hover:underline" @click="applyColumnPreset('tech')">{{ t('reports.presetTechCols') }}</button>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-1 text-[11px] text-slate-700 sm:grid-cols-3 xl:grid-cols-2">
          <label v-for="col in inventoryColumnDefs" :key="col.id" :title="col.hint" class="flex cursor-pointer items-center gap-1.5">
            <input
              type="checkbox"
              :data-testid="`report-col-${col.id}`"
              :checked="modelValue.sections.inventory_columns.includes(col.id)"
              class="rounded border-slate-300 text-teal-600"
              @change="toggleColumn(col.id)"
            />
            <span class="truncate" :class="col.hint ? 'underline decoration-dotted decoration-slate-400 underline-offset-2' : ''">{{ col.label }}</span>
          </label>
        </div>
      </div>

      <!-- Top tables tuning & columns -->
      <div v-if="modelValue.sections.top_tables" class="space-y-2 border-t border-slate-100 pt-2.5 text-[11px]">
        <div class="grid grid-cols-2 gap-2">
          <label class="space-y-1">
            <span class="text-slate-600">{{ t('reports.topTablesLimit') }}</span>
            <select
              :value="modelValue.sections.top_tables_limit"
              class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-xs"
              @change="patchSections({ top_tables_limit: Number(($event.target as HTMLSelectElement).value) })"
            >
              <option :value="10">10</option>
              <option :value="25">25</option>
              <option :value="50">50</option>
              <option :value="100">100</option>
              <option :value="0">{{ t('reports.topTablesAll') }}</option>
            </select>
          </label>
          <label class="space-y-1">
            <span class="text-slate-600">{{ t('reports.minTableMB') }}</span>
            <input
              type="number"
              min="0"
              step="1"
              :value="modelValue.sections.min_table_size_mb"
              class="w-full rounded border border-slate-300 px-2 py-1 text-xs"
              @input="patchSections({ min_table_size_mb: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })"
            />
          </label>
        </div>
        <div>
          <div class="mb-1.5 font-medium text-slate-600">{{ t('reports.topTablesColsTitle') }}</div>
          <div class="grid grid-cols-2 gap-1 text-slate-700 sm:grid-cols-3 xl:grid-cols-2">
            <label v-for="col in topTableColumnDefs" :key="col.id" :title="col.hint" class="flex cursor-pointer items-center gap-1.5">
              <input
                type="checkbox"
                :data-testid="`report-toptbl-col-${col.id}`"
                :checked="selectedTopTableCols.includes(col.id)"
                class="rounded border-slate-300 text-teal-600"
                @change="toggleTopTableCol(col.id)"
              />
              <span class="truncate" :class="col.hint ? 'underline decoration-dotted decoration-slate-400 underline-offset-2' : ''">{{ col.label }}</span>
            </label>
          </div>
          <p class="mt-1.5 rounded border border-teal-100 bg-teal-50/70 px-2 py-1 text-[10px] leading-snug text-teal-900">
            {{ t('reports.topTablesUnusedNote') }}
          </p>
        </div>
      </div>

      <!-- Configurable cleanup criteria -->
      <div v-if="modelValue.sections.cleanup_candidates" class="space-y-1.5 border-t border-slate-100 pt-2.5 text-[11px] text-slate-700">
        <div class="font-medium text-slate-600">{{ t('reports.cleanupCriteriaTitle') }}</div>
        <p class="rounded border border-teal-100 bg-teal-50/70 px-2 py-1 text-[10px] leading-snug text-teal-900">
          {{ t('reports.cleanupCriteriaModeHint') }} {{ t('reports.cleanupReclaimableFormula') }}
        </p>
        <label class="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            data-testid="report-cleanup-low-status"
            :checked="cleanupCriteria.include_low_status"
            class="rounded border-slate-300 text-teal-600"
            @change="patchCleanupCriteria({ include_low_status: ($event.target as HTMLInputElement).checked })"
          />
          <span>{{ t('reports.cleanupIncludeLowStatus') }}</span>
        </label>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <label class="flex cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              data-testid="report-cleanup-idle"
              :checked="cleanupCriteria.include_idle"
              class="rounded border-slate-300 text-teal-600"
              @change="patchCleanupCriteria({ include_idle: ($event.target as HTMLInputElement).checked })"
            />
            <span>{{ t('reports.cleanupIncludeIdle') }}</span>
          </label>
          <select
            data-testid="report-cleanup-idle-days"
            :disabled="!cleanupCriteria.include_idle"
            :value="cleanupCriteria.idle_days"
            class="rounded border border-slate-300 bg-white px-1.5 py-0.5 text-[11px] text-slate-800 disabled:opacity-50"
            @change="patchCleanupCriteria({ idle_days: Number(($event.target as HTMLSelectElement).value) || 30 })"
          >
            <option :value="30">{{ t('reports.minInactiveDays', { days: 30 }) }}</option>
            <option :value="60">{{ t('reports.minInactiveDays', { days: 60 }) }}</option>
            <option :value="90">{{ t('reports.minInactiveDays', { days: 90 }) }}</option>
            <option :value="180">{{ t('reports.minInactiveDays', { days: 180 }) }}</option>
          </select>
        </div>
        <label class="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            data-testid="report-cleanup-unmapped"
            :checked="cleanupCriteria.include_unmapped"
            class="rounded border-slate-300 text-teal-600"
            @change="patchCleanupCriteria({ include_unmapped: ($event.target as HTMLInputElement).checked })"
          />
          <span>{{ t('reports.cleanupIncludeUnmapped') }}</span>
        </label>
        <label class="flex cursor-pointer items-center gap-2">
          <input
            type="checkbox"
            data-testid="report-cleanup-not-visible"
            :checked="cleanupCriteria.include_not_visible"
            class="rounded border-slate-300 text-teal-600"
            @change="patchCleanupCriteria({ include_not_visible: ($event.target as HTMLInputElement).checked })"
          />
          <span>{{ t('reports.cleanupIncludeNotVisible') }}</span>
        </label>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <label class="flex cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              data-testid="report-cleanup-high-space"
              :checked="cleanupCriteria.include_high_space"
              class="rounded border-slate-300 text-teal-600"
              @change="patchCleanupCriteria({ include_high_space: ($event.target as HTMLInputElement).checked })"
            />
            <span>{{ t('reports.cleanupIncludeHighSpace') }}</span>
          </label>
          <input
            type="number"
            min="0"
            step="10"
            data-testid="report-cleanup-min-mb"
            :disabled="!cleanupCriteria.include_high_space"
            :value="cleanupCriteria.min_reclaim_mb"
            class="w-16 rounded border border-slate-300 px-1.5 py-0.5 text-[11px] disabled:opacity-50"
            @input="patchCleanupCriteria({ min_reclaim_mb: Math.max(0, Number(($event.target as HTMLInputElement).value) || 0) })"
          />
        </div>
      </div>
      </div>
    </section>

    <!-- Branding & privacy -->
    <section class="rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm space-y-2.5">
      <button
        type="button"
        data-testid="report-accordion-branding"
        :aria-expanded="openPanels.branding"
        class="flex w-full min-w-0 items-center gap-1.5 text-left text-xs font-semibold uppercase tracking-wide text-slate-600 hover:text-slate-900"
        @click="openPanels.branding = !openPanels.branding"
      >
        <ChevronDown v-if="openPanels.branding" class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        <ChevronRight v-else class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        <span class="truncate">{{ t('reports.brandingTitle') }}</span>
      </button>
      <div v-show="openPanels.branding" class="space-y-2.5">
      <label class="flex cursor-pointer items-center gap-2 text-xs text-slate-700">
        <input
          type="checkbox"
          data-testid="report-include-logo"
          :checked="modelValue.branding.include_logo"
          class="rounded border-slate-300 text-teal-600"
          @change="patchBranding({ include_logo: ($event.target as HTMLInputElement).checked })"
        />
        {{ t('reports.includeLogo') }}
      </label>
      <div>
        <label class="flex cursor-pointer items-center gap-2 text-xs text-slate-700">
          <input
            type="checkbox"
            data-testid="report-include-glossary"
            :checked="!modelValue.branding.hide_glossary"
            class="rounded border-slate-300 text-teal-600"
            @change="patchBranding({ hide_glossary: !($event.target as HTMLInputElement).checked })"
          />
          {{ t('reports.includeGlossary') }}
        </label>
        <p class="pl-6 text-[10px] leading-snug text-slate-500">{{ t('reports.includeGlossaryHint') }}</p>
      </div>
      <label class="block space-y-1 text-[11px] text-slate-600">
        <span>{{ t('reports.customTitleLabel') }}</span>
        <input
          type="text"
          :value="modelValue.branding.title"
          :placeholder="t('reports.customTitlePlaceholder')"
          class="w-full rounded-md border border-slate-300 px-2.5 py-1.5 text-xs text-slate-800 focus:border-teal-600 focus:outline-none"
          @input="patchBranding({ title: ($event.target as HTMLInputElement).value })"
        />
      </label>
      <label class="block space-y-1 text-[11px] text-slate-600">
        <span>{{ t('reports.subtitleLabel') }}</span>
        <input
          type="text"
          :value="modelValue.branding.subtitle"
          :placeholder="t('reports.subtitlePlaceholder')"
          class="w-full rounded-md border border-slate-300 px-2.5 py-1.5 text-xs text-slate-800 focus:border-teal-600 focus:outline-none"
          @input="patchBranding({ subtitle: ($event.target as HTMLInputElement).value })"
        />
      </label>
      <div class="border-t border-slate-100 pt-2">
        <label class="flex items-center gap-2 text-xs text-slate-700" :class="redactLocked ? 'opacity-80' : 'cursor-pointer'">
          <input
            type="checkbox"
            data-testid="report-redact-hosts"
            :checked="redactLocked ? true : modelValue.branding.redact_hosts"
            :disabled="redactLocked"
            class="rounded border-slate-300 text-teal-600"
            @change="patchBranding({ redact_hosts: ($event.target as HTMLInputElement).checked })"
          />
          {{ t('reports.redactHosts') }}
        </label>
        <p v-if="redactLocked" class="mt-1 text-[11px] font-medium text-amber-800">
          {{ t('reports.policyForcedNotice') }}
        </p>
      </div>
      </div>
    </section>
  </aside>
</template>
