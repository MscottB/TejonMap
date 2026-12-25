<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronDown, Copy, Download, FileCode2, HelpCircle, Layers, Printer, Table2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { ReportCSVTarget, ReportDatabaseRow, ReportFormat, ReportPreview, ReportRequest, ReportTableRow } from '../types/models'
import { formatLocalDateTime } from '../utils/dateFormat'
import {
  ALL_EXECUTIVE_KPIS,
  ALL_TOP_TABLE_COLUMNS,
  formatCleanupCriteriaText,
  getActiveSectionKeys,
  sectionLabelKey,
  statusDisplayLabel,
  type ReportSectionKey,
} from '../utils/reportOptions'
import { formatSizeMB } from '../utils/storageSizing'

const props = withDefaults(
  defineProps<{
    request: ReportRequest
    preview: ReportPreview | null
    htmlDoc: string
    loadingPreview: boolean
    loadingDoc: boolean
    exporting: boolean
    error: string | null
    notice: string | null
    exportSectionKeys?: ReportSectionKey[] | null
  }>(),
  {
    exportSectionKeys: null,
  },
)

const emit = defineEmits<{
  (e: 'update:csvTarget', target: ReportCSVTarget): void
  (e: 'update:exportSectionKeys', keys: ReportSectionKey[] | null): void
  (e: 'save-html'): void
  (e: 'save-csv'): void
  (e: 'save-md'): void
  (e: 'copy-md'): void
  (e: 'export-section', section: ReportSectionKey, format: ReportFormat): void
  (e: 'load-doc'): void
  (e: 'retry'): void
}>()

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const viewTab = ref<'summary' | 'document'>('summary')
const iframeRef = ref<HTMLIFrameElement | null>(null)
const glossaryOpen = ref(false)
const scopePopoverOpen = ref(false)
const scopePopoverRef = ref<HTMLElement | null>(null)

const activeSections = computed(() => getActiveSectionKeys(props.request.sections))
const effectiveExportSet = computed<Set<ReportSectionKey>>(() =>
  props.exportSectionKeys ? new Set(props.exportSectionKeys) : new Set(activeSections.value),
)
const exportScopeLabel = computed(() => {
  const total = activeSections.value.length
  const selected = props.exportSectionKeys ? effectiveExportSet.value.size : total
  if (!props.exportSectionKeys || selected >= total) {
    return t('reports.exportScopeAll', { total })
  }
  return t('reports.exportScopeSubset', { selected, total })
})

function toggleExportSection(key: ReportSectionKey): void {
  const active = activeSections.value
  const current = props.exportSectionKeys ? [...props.exportSectionKeys] : [...active]
  if (current.includes(key)) {
    if (current.length <= 1) return
    emit('update:exportSectionKeys', current.filter((k) => k !== key))
  } else {
    const next = active.filter((k) => k === key || current.includes(k))
    emit('update:exportSectionKeys', next.length === active.length ? null : next)
  }
}

function handleDocClick(ev: MouseEvent): void {
  if (!scopePopoverOpen.value) return
  if (scopePopoverRef.value && !scopePopoverRef.value.contains(ev.target as Node)) {
    scopePopoverOpen.value = false
  }
}

function handleDocKey(ev: KeyboardEvent): void {
  if (ev.key === 'Escape' && scopePopoverOpen.value) scopePopoverOpen.value = false
}

onMounted(() => {
  document.addEventListener('click', handleDocClick)
  document.addEventListener('keydown', handleDocKey)
})
onUnmounted(() => {
  document.removeEventListener('click', handleDocClick)
  document.removeEventListener('keydown', handleDocKey)
})

const effectiveKPIs = computed<string[]>(() =>
  props.request.sections.kpi_items?.length ? props.request.sections.kpi_items : [...ALL_EXECUTIVE_KPIS],
)

const effectiveTopTableCols = computed<string[]>(() =>
  props.request.sections.top_tables_columns?.length ? props.request.sections.top_tables_columns : [...ALL_TOP_TABLE_COLUMNS],
)

const cleanupCriteriaSummary = computed(() =>
  formatCleanupCriteriaText(props.request.sections.cleanup_criteria, t),
)

const csvOptions = computed<Array<{ id: ReportCSVTarget; label: string }>>(() => {
  const s = props.request.sections
  const opts: Array<{ id: ReportCSVTarget; label: string }> = []
  if (s.database_inventory) opts.push({ id: 'inventory', label: t('reports.secInventory') })
  if (s.top_tables) opts.push({ id: 'top_tables', label: t('reports.secTopTables') })
  if (s.cleanup_candidates) opts.push({ id: 'cleanup', label: t('reports.secCleanup') })
  if (s.migration_blockers) opts.push({ id: 'blockers', label: t('reports.secBlockers') })
  if (s.cross_dependencies) opts.push({ id: 'dependencies', label: t('reports.secDependencies') })
  if (s.access_accounts) opts.push({ id: 'accounts', label: t('reports.secAccounts') })
  if (s.access_risks) opts.push({ id: 'access_risks', label: t('reports.secAccessRisks') })
  if (s.failing_jobs) opts.push({ id: 'failing_jobs', label: t('reports.secFailingJobs') })
  if (opts.length === 0) opts.push({ id: 'inventory', label: t('reports.secInventory') })
  return opts
})

watch(csvOptions, (opts) => {
  if (!opts.some((o) => o.id === props.request.branding.csv_target) && opts[0]) {
    emit('update:csvTarget', opts[0].id)
  }
})

function switchToDocument(): void {
  viewTab.value = 'document'
  emit('load-doc')
}

function handlePrint(): void {
  if (viewTab.value !== 'document') {
    viewTab.value = 'document'
    emit('load-doc')
    setTimeout(() => iframeRef.value?.contentWindow?.print(), 250)
    return
  }
  iframeRef.value?.contentWindow?.print()
}

function severityBadge(sev: string): { label: string; cls: string } {
  const low = sev.toLowerCase()
  if (low === 'high' || low === 'critical') return { label: t('reports.severityHigh'), cls: 'border-rose-200 bg-rose-50 text-rose-800' }
  if (low === 'medium') return { label: t('reports.severityMedium'), cls: 'border-amber-200 bg-amber-50 text-amber-800' }
  return { label: t('reports.severityLow'), cls: 'border-sky-200 bg-sky-50 text-sky-800' }
}

function colHeader(col: string): string {
  switch (col) {
    case 'server': return t('reports.colServer')
    case 'server_host': return t('reports.colServerHost')
    case 'server_port': return t('reports.colServerPort')
    case 'server_instance': return t('reports.colServerInstance')
    case 'engine': return t('reports.colEngine')
    case 'database': return t('reports.colDatabase')
    case 'operational_status': return t('reports.colStatus')
    case 'applications': return t('reports.colApps')
    case 'owner': return t('reports.colOwner')
    case 'description': return t('reports.colDesc')
    case 'size_total': return t('reports.colSize')
    case 'size_breakdown': return t('reports.colBreakdown')
    case 'objects_count': return t('reports.colObjects')
    case 'routines_count': return t('reports.colRoutines')
    case 'activity': return t('reports.colActivity')
    case 'last_use': return t('reports.colLastUse')
    case 'days_inactive': return t('reports.colDaysInactive')
    case 'sessions': return t('reports.colSessions')
    case 'last_scanned': return t('reports.colLastScanned')
    default: return col
  }
}

function colHint(col: string): string | undefined {
  switch (col) {
    case 'server_host': return t('reports.colServerHostHint')
    case 'server_port': return t('reports.colServerPortHint')
    case 'server_instance': return t('reports.colServerInstanceHint')
    case 'routines_count': return t('reports.colRoutinesHint')
    case 'activity': return t('reports.colActivityHint')
    case 'last_use': return t('reports.colLastUseHint')
    case 'sessions': return t('reports.colSessionsHint')
    default: return undefined
  }
}

function formatReportLastUse(
  verdict: string | undefined,
  lastAt: string | undefined,
  obsSince: string | undefined,
  restarted: boolean | undefined,
  daysInactive: number | undefined,
  includeDays: boolean,
): string {
  const dt = fmtDate(lastAt)
  let base: string
  switch (verdict) {
    case 'active':
      base = dt || t('activity.verdict.active')
      break
    case 'quiet':
      if (dt) {
        base = dt
      } else if (obsSince) {
        base = `${t('activity.verdict.quiet')} (${fmtDate(obsSince) || obsSince})`
      } else {
        base = t('activity.verdict.quiet')
      }
      break
    case 'active_no_date':
      base = dt || t('activity.verdict.activeNoDate')
      break
    case 'short_window':
      base = t('activity.verdict.shortWindow')
      break
    default:
      base = dt || '—'
      break
  }
  if (restarted && base !== '—') base += ' ↺'
  if (includeDays && daysInactive !== undefined && daysInactive >= 0 && base !== '—') {
    base += ` (${daysInactive} d)`
  }
  return base
}

function colCell(row: ReportDatabaseRow, col: string): string {
  switch (col) {
    case 'server': return row.server_name
    case 'server_host': return row.server_host || '—'
    case 'server_port': return row.server_port && row.server_port > 0 ? String(row.server_port) : '—'
    case 'server_instance': return row.server_instance || '—'
    case 'engine': return row.engine.toUpperCase()
    case 'database': return row.database_name
    case 'operational_status': return statusDisplayLabel(row.operational_status, t)
    case 'applications': return row.applications
    case 'owner': return row.owner
    case 'description': return row.description
    case 'size_total':
      return row.size_measured === false && row.size_mb <= 0 ? t('storage.notMeasured') : (formatSizeMB(row.size_mb) || '0 MB')
    case 'size_breakdown': {
      const parts: string[] = []
      if (row.data_mb > 0) parts.push(`${t('storage.data')} ${formatSizeMB(row.data_mb)}`)
      if (row.index_mb > 0) parts.push(`${t('storage.indexes')} ${formatSizeMB(row.index_mb)}`)
      if (row.log_mb > 0) parts.push(`${t('storage.log')} ${formatSizeMB(row.log_mb)}`)
      if (row.free_mb > 0) parts.push(`${t('storage.free')} ${formatSizeMB(row.free_mb)}`)
      return parts.join(' · ')
    }
    case 'objects_count': return String(row.objects_count)
    case 'routines_count': return String(row.routines_count)
    case 'activity': return row.read_ops === 0 && row.write_ops === 0 ? '—' : `${row.read_ops} / ${row.write_ops}`
    case 'last_use':
      return formatReportLastUse(row.activity_verdict, row.last_activity_at, row.observation_since, row.restarted_after_last_use, row.days_since_activity, false)
    case 'days_inactive':
      return row.days_since_activity !== undefined && row.days_since_activity >= 0 ? String(row.days_since_activity) : '—'
    case 'sessions': return String(row.active_sessions)
    case 'last_scanned': return fmtDate(row.last_scanned_at) || row.last_scanned_at
    default: return ''
  }
}

function topTblHeader(col: string): string {
  switch (col) {
    case 'server': return t('reports.topTblColServer')
    case 'database': return t('reports.topTblColDatabase')
    case 'object': return t('reports.topTblColObject')
    case 'rows': return t('reports.topTblColRows')
    case 'total': return t('reports.topTblColTotal')
    case 'data': return t('reports.topTblColData')
    case 'indexes': return t('reports.topTblColIndexes')
    case 'lob': return t('reports.topTblColLob')
    case 'unused': return t('reports.topTblColUnused')
    case 'heavy_cols': return t('reports.topTblColHeavyCols')
    default: return col
  }
}

function topTblHint(col: string): string | undefined {
  switch (col) {
    case 'rows': return t('reports.topTblColRowsHint')
    case 'total': return t('reports.topTblColTotalHint')
    case 'data': return t('reports.topTblColDataHint')
    case 'indexes': return t('reports.topTblColIndexesHint')
    case 'lob': return t('reports.topTblColLobHint')
    case 'unused': return t('reports.topTblColUnusedHint')
    case 'heavy_cols': return t('reports.topTblColHeavyColsHint')
    default: return undefined
  }
}

function topTblIsNum(col: string): boolean {
  return col === 'rows' || col === 'total' || col === 'data' || col === 'indexes' || col === 'lob' || col === 'unused'
}

function topTblCell(r: ReportTableRow, col: string): string {
  switch (col) {
    case 'server': return r.server_name
    case 'database': return r.database_name
    case 'object': return r.schema_name ? `${r.schema_name}.${r.object_name}` : r.object_name
    case 'rows': return String(r.row_estimate)
    case 'total': return formatSizeMB(r.total_mb) || '0 MB'
    case 'data': return formatSizeMB(r.data_mb) || '—'
    case 'indexes': return formatSizeMB(r.index_mb) || '—'
    case 'lob': return formatSizeMB(r.lob_mb) || '—'
    case 'unused': return formatSizeMB(r.free_mb) || '—'
    case 'heavy_cols': {
      if (!r.heavy_columns) return '—'
      const base = `${r.heavy_columns} (${r.heavy_col_names})`
      return r.max_pg_col_est_mb > 0 ? `${base} · max ~${formatSizeMB(r.max_pg_col_est_mb)}` : base
    }
    default: return ''
  }
}

const totalBreakdown = computed(() => {
  const s = props.preview?.summary
  if (!s) return ''
  const parts: string[] = []
  if (s.data_mb > 0) parts.push(`${t('storage.data')} ${formatSizeMB(s.data_mb)}`)
  if (s.index_mb > 0) parts.push(`${t('storage.indexes')} ${formatSizeMB(s.index_mb)}`)
  if (s.log_mb > 0) parts.push(`${t('storage.log')} ${formatSizeMB(s.log_mb)}`)
  if (s.free_mb > 0) parts.push(`${t('storage.free')} ${formatSizeMB(s.free_mb)}`)
  return parts.join(' · ')
})

const identifiedPct = computed(() => {
  const s = props.preview?.summary
  if (!s || s.databases_count === 0) return 0
  return Math.round((s.identified_db_count * 100) / s.databases_count)
})

const glossaryItems = computed(() => [
  { term: t('reports.topTblColUnused'), desc: t('reports.topTblColUnusedHint') },
  { term: t('reports.topTblColLob'), desc: t('reports.topTblColLobHint') },
  { term: t('reports.kpiReclaimable'), desc: t('reports.kpiReclaimableHint') },
  { term: t('reports.cleanupColReclaimable'), desc: t('reports.cleanupReclaimableFormula') },
  { term: t('reports.colRoutines'), desc: t('reports.colRoutinesHint') },
  { term: t('reports.colSessions'), desc: t('reports.colSessionsHint') },
  { term: t('reports.colLastUse'), desc: t('reports.colLastUseHint') },
  { term: t('reports.cleanupCriteriaTitle'), desc: cleanupCriteriaSummary.value },
])
</script>

<template>
  <div class="min-w-0 space-y-4">
    <!-- Action bar -->
    <div class="sticky top-0 z-20 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white/95 p-3 shadow-sm backdrop-blur">
      <div class="flex flex-wrap items-center gap-2">
        <!-- Selective export scope popover -->
        <div v-if="activeSections.length >= 2" ref="scopePopoverRef" class="relative">
          <button
            type="button"
            data-testid="report-export-scope-btn"
            :aria-expanded="scopePopoverOpen"
            class="inline-flex items-center gap-1 rounded-lg border border-teal-300 bg-teal-50/80 px-2.5 py-1.5 text-xs font-medium text-teal-900 hover:bg-teal-100"
            @click="scopePopoverOpen = !scopePopoverOpen"
          >
            <Layers class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ exportScopeLabel }}</span>
            <ChevronDown class="h-3 w-3" aria-hidden="true" />
          </button>
          <div
            v-if="scopePopoverOpen"
            class="absolute left-0 top-full z-30 mt-1 w-64 rounded-xl border border-slate-200 bg-white p-3 shadow-lg"
          >
            <div class="mb-1 flex items-center justify-between gap-2">
              <span class="text-[11px] font-semibold text-slate-800">{{ t('reports.exportScopeTitle') }}</span>
              <button
                type="button"
                class="text-[10px] font-medium text-teal-700 hover:underline"
                @click="emit('update:exportSectionKeys', null)"
              >
                {{ t('reports.exportScopeSelectAll') }}
              </button>
            </div>
            <p class="mb-2 text-[10px] leading-snug text-slate-500">{{ t('reports.exportScopeHint') }}</p>
            <div class="max-h-60 space-y-1 overflow-y-auto text-xs text-slate-700">
              <label v-for="sec in activeSections" :key="sec" class="flex cursor-pointer items-center gap-2 rounded px-1 py-0.5 hover:bg-slate-50">
                <input
                  type="checkbox"
                  :data-testid="`report-export-sec-${sec}`"
                  :checked="effectiveExportSet.has(sec)"
                  class="rounded border-slate-300 text-teal-600"
                  @change="toggleExportSection(sec)"
                />
                <span class="truncate">{{ t(sectionLabelKey(sec)) }}</span>
              </label>
            </div>
          </div>
        </div>

        <button
          type="button"
          data-testid="report-save-html"
          :disabled="exporting"
          class="inline-flex items-center gap-1.5 rounded-lg bg-teal-700 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-teal-800 disabled:opacity-50"
          @click="emit('save-html')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('reports.exportSaveHTML') }}
        </button>
        <button
          type="button"
          data-testid="report-print-html"
          :disabled="exporting"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="handlePrint"
        >
          <Printer class="h-3.5 w-3.5" />
          {{ t('reports.exportPrint') }}
        </button>
        <div class="flex min-w-0 max-w-full items-center gap-1 rounded-lg border border-slate-200 bg-slate-50 py-0.5 pl-2 pr-1">
          <span class="shrink-0 text-[10px] font-medium text-slate-500">{{ t('reports.csvTargetLabel') }}</span>
          <select
            :value="request.branding.csv_target"
            data-testid="report-csv-target"
            class="min-w-0 max-w-[180px] truncate rounded bg-transparent px-1 py-0.5 text-xs text-slate-800 focus:outline-none"
            @change="emit('update:csvTarget', ($event.target as HTMLSelectElement).value as ReportCSVTarget)"
          >
            <option v-for="opt in csvOptions" :key="opt.id" :value="opt.id">{{ opt.label }}</option>
          </select>
          <button
            type="button"
            data-testid="report-save-csv"
            :disabled="exporting"
            class="rounded-md bg-slate-900 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            @click="emit('save-csv')"
          >
            {{ t('reports.exportSaveCSV') }}
          </button>
        </div>
        <button
          type="button"
          data-testid="report-save-md"
          :disabled="exporting"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('save-md')"
        >
          <FileCode2 class="h-3.5 w-3.5" />
          {{ t('reports.exportSaveMD') }}
        </button>
        <button
          type="button"
          data-testid="report-copy-md"
          :disabled="exporting"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('copy-md')"
        >
          <Copy class="h-3.5 w-3.5" />
          {{ t('reports.exportCopyMD') }}
        </button>
      </div>
      <div class="inline-flex rounded-lg border border-slate-200 bg-slate-100 p-0.5 text-xs">
        <button
          type="button"
          data-testid="report-tab-summary"
          class="inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition"
          :class="viewTab === 'summary' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'"
          @click="viewTab = 'summary'"
        >
          <Table2 class="h-3.5 w-3.5" />
          {{ t('reports.tabSummary') }}
        </button>
        <button
          type="button"
          data-testid="report-tab-document"
          class="inline-flex items-center gap-1 rounded-md px-2.5 py-1 font-medium transition"
          :class="viewTab === 'document' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'"
          @click="switchToDocument"
        >
          {{ t('reports.tabDocument') }}
        </button>
      </div>
    </div>

    <!-- Feedback banners -->
    <div v-if="error" class="flex items-center justify-between rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
      <span>{{ error }}</span>
      <button type="button" class="rounded border border-rose-300 bg-white px-2 py-0.5 text-[11px] font-medium hover:bg-rose-100" @click="emit('retry')">
        {{ t('common.retry') }}
      </button>
    </div>
    <div v-if="notice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900">
      {{ notice }}
    </div>

    <!-- HTML Document preview tab -->
    <div v-if="viewTab === 'document'" class="rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
      <div v-if="loadingDoc" class="py-12 text-center text-xs text-slate-500">{{ t('reports.loadingPreview') }}</div>
      <iframe
        v-else
        ref="iframeRef"
        data-testid="report-html-iframe"
        :srcdoc="htmlDoc"
        sandbox="allow-modals allow-same-origin"
        class="h-[65vh] min-h-[460px] max-h-[820px] w-full rounded-lg border border-slate-200 bg-slate-50"
      />
    </div>

    <!-- Structured summary preview tab -->
    <div v-else class="space-y-4">
      <div v-if="loadingPreview" class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500">
        {{ t('reports.loadingPreview') }}
      </div>
      <template v-else-if="preview">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="text-xs text-slate-500">{{ preview.scope_label }}</div>
          <button
            type="button"
            data-testid="report-glossary-toggle"
            :aria-expanded="glossaryOpen"
            class="inline-flex items-center gap-1 rounded-full border border-teal-200 bg-teal-50/70 px-2.5 py-1 text-[11px] font-medium text-teal-800 hover:bg-teal-100"
            @click="glossaryOpen = !glossaryOpen"
          >
            <HelpCircle class="h-3.5 w-3.5" aria-hidden="true" />
            {{ glossaryOpen ? t('reports.glossaryHide') : t('reports.glossaryToggle') }}
          </button>
        </div>

        <div
          v-if="glossaryOpen"
          data-testid="report-glossary-panel"
          class="rounded-xl border border-teal-200 bg-teal-50/50 p-3.5 shadow-sm"
        >
          <div class="text-xs font-semibold text-teal-950">{{ t('reports.glossaryTitle') }}</div>
          <p class="mb-2.5 text-[11px] text-teal-800">{{ t('reports.glossaryIntro') }}</p>
          <dl class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div v-for="item in glossaryItems" :key="item.term" class="rounded-lg border border-teal-100 bg-white/90 px-2.5 py-2">
              <dt class="text-[11px] font-semibold text-slate-900">{{ item.term }}</dt>
              <dd class="mt-0.5 text-[10.5px] leading-snug text-slate-600">{{ item.desc }}</dd>
            </div>
          </dl>
        </div>

        <div
          v-if="preview.summary.incomplete_data && preview.summary.warnings?.length"
          data-testid="report-incomplete-banner"
          class="rounded-xl border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-950 shadow-sm"
        >
          <span class="font-semibold">{{ t('reports.incompleteDataTitle') }}:</span>
          <span class="ml-1">{{ preview.summary.warnings.join(' · ') }}</span>
        </div>

        <div v-if="request.sections.executive_kpis && effectiveKPIs.length" class="grid grid-cols-1 gap-3 sm:grid-cols-2 2xl:grid-cols-3">
          <template v-for="kpi in effectiveKPIs" :key="kpi">
            <div v-if="kpi === 'servers'" data-testid="report-kpi-servers" class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiServers') }}</div>
              <div class="mt-1 text-xl font-bold text-slate-900">{{ preview.summary.servers_count }}</div>
            </div>
            <div v-else-if="kpi === 'databases'" data-testid="report-kpi-databases" class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiDatabases') }}</div>
              <div class="mt-1 text-xl font-bold text-slate-900">{{ preview.summary.databases_count }}</div>
              <div class="text-[11px] text-slate-500">{{ preview.summary.tables_count }} {{ t('reports.colObjects').toLowerCase() }}</div>
            </div>
            <div v-else-if="kpi === 'total_size'" data-testid="report-kpi-total_size" class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiTotalSize') }}</div>
              <div class="mt-1 text-xl font-bold text-teal-800">
                {{
                  preview.summary.total_size_mb <= 0 && (preview.summary.unmeasured_size_db_count ?? 0) > 0 && (preview.summary.unmeasured_size_db_count ?? 0) >= preview.summary.databases_count
                    ? t('storage.notMeasured')
                    : (formatSizeMB(preview.summary.total_size_mb) || '0 MB')
                }}
              </div>
              <div v-if="totalBreakdown" data-testid="report-kpi-total-breakdown" class="mt-0.5 break-words text-[10px] text-slate-500">{{ totalBreakdown }}</div>
              <div v-if="(preview.summary.unmeasured_size_db_count ?? 0) > 0" data-testid="report-kpi-unmeasured-count" class="mt-0.5 text-[10px] font-medium text-amber-800">
                {{ t('storage.unmeasuredCountHint', { count: preview.summary.unmeasured_size_db_count ?? 0 }) }}
              </div>
            </div>
            <div v-else-if="kpi === 'identified'" data-testid="report-kpi-identified" class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiIdentified') }}</div>
              <div class="mt-1 text-xl font-bold text-slate-900">{{ identifiedPct }}%</div>
              <div class="text-[11px] text-slate-500">{{ preview.summary.identified_db_count }} / {{ preview.summary.databases_count }}</div>
            </div>
            <div v-else-if="kpi === 'cleanup'" data-testid="report-kpi-cleanup" class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiCleanup') }}</div>
              <div class="mt-1 text-xl font-bold text-amber-700">{{ preview.summary.cleanup_candidate_count }}</div>
              <div class="text-[11px] text-slate-500">{{ formatSizeMB(preview.summary.cleanup_candidate_mb) || '0 MB' }}</div>
            </div>
            <div
              v-else-if="kpi === 'reclaimable'"
              data-testid="report-kpi-reclaimable"
              :title="t('reports.kpiReclaimableHint')"
              class="min-w-0 cursor-help rounded-xl border border-slate-200 bg-white p-3 shadow-sm"
            >
              <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500 underline decoration-dotted decoration-slate-400 underline-offset-2">{{ t('reports.kpiReclaimable') }}</div>
              <div class="mt-1 text-xl font-bold text-slate-900">{{ formatSizeMB(preview.summary.reclaimable_free_and_log_mb) || '0 MB' }}</div>
              <div class="text-[10px] font-medium text-teal-800">{{ t('reports.kpiReclaimableFormula') }}</div>
              <div
                v-if="(preview.summary.idle_db_count ?? 0) > 0 || (preview.summary.access_risk_count ?? 0) > 0 || (preview.summary.failing_job_count ?? 0) > 0"
                class="break-words text-[11px] text-slate-500"
              >
                {{ t('reports.kpiIdleDbs', { count: preview.summary.idle_db_count ?? 0 }) }} ·
                {{ t('reports.kpiAccessRisks', { count: preview.summary.access_risk_count ?? 0 }) }} ·
                {{ t('reports.kpiFailingJobs', { count: preview.summary.failing_job_count ?? 0 }) }}
              </div>
            </div>
          </template>
        </div>

        <!-- Inventory preview -->
        <section v-if="request.sections.database_inventory" data-testid="report-preview-database_inventory" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secInventory') }} ({{ preview.data.total_databases }})</h3>
              <p v-if="request.sections.inventory_columns.length >= 8 && preview.data.databases.length > 0" class="text-[10px] text-slate-500">
                {{ t('reports.scrollTableHint') }}
              </p>
            </div>
            <div class="flex flex-wrap items-center gap-1.5">
              <span v-if="preview.data.total_databases > preview.data.databases.length" class="text-[11px] text-amber-800">
                {{ t('reports.truncatedNotice', { shown: preview.data.databases.length, total: preview.data.total_databases }) }}
              </span>
              <button type="button" data-testid="report-only-inventory-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'database_inventory', 'html')">HTML</button>
              <button type="button" data-testid="report-only-inventory-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'database_inventory', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-inventory-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'database_inventory', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!preview.data.databases.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[460px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 bg-slate-50 text-left text-[11px] font-semibold text-slate-600">
                  <th
                    v-for="col in request.sections.inventory_columns"
                    :key="col"
                    :title="colHint(col)"
                    class="whitespace-nowrap px-2 py-1.5"
                    :class="colHint(col) ? 'cursor-help underline decoration-dotted decoration-slate-400 underline-offset-2' : ''"
                  >
                    {{ colHeader(col) }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in preview.data.databases" :key="row.database_id" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td
                    v-for="col in request.sections.inventory_columns"
                    :key="col"
                    class="px-2 py-1.5 align-top text-slate-700"
                    :class="col === 'description' || col === 'applications' || col === 'size_breakdown' ? 'max-w-[260px] break-words' : 'whitespace-nowrap'"
                  >
                    {{ colCell(row, col) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Top tables preview -->
        <section v-if="request.sections.top_tables" data-testid="report-preview-top_tables" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secTopTables') }} ({{ preview.data.total_top_tables }})</h3>
            <div class="flex flex-wrap items-center gap-1.5">
              <span v-if="preview.data.total_top_tables > preview.data.top_tables.length" class="text-[11px] text-amber-800">
                {{ t('reports.truncatedNotice', { shown: preview.data.top_tables.length, total: preview.data.total_top_tables }) }}
              </span>
              <button type="button" data-testid="report-only-top_tables-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'top_tables', 'html')">HTML</button>
              <button type="button" data-testid="report-only-top_tables-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'top_tables', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-top_tables-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'top_tables', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="effectiveTopTableCols.includes('unused')" class="mb-2 rounded-md border border-teal-100 bg-teal-50/70 px-2.5 py-1 text-[10.5px] text-teal-900">
            {{ t('reports.topTablesUnusedNote') }}
          </p>
          <p v-if="!preview.data.top_tables.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[460px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 bg-slate-50 text-left text-[11px] font-semibold text-slate-600">
                  <th
                    v-for="col in effectiveTopTableCols"
                    :key="col"
                    :title="topTblHint(col)"
                    class="whitespace-nowrap px-2 py-1.5"
                    :class="[topTblIsNum(col) ? 'text-right' : '', topTblHint(col) ? 'cursor-help underline decoration-dotted decoration-slate-400 underline-offset-2' : '']"
                  >
                    {{ topTblHeader(col) }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.top_tables" :key="`${r.server_name}-${r.database_name}-${r.object_name}-${idx}`" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td
                    v-for="col in effectiveTopTableCols"
                    :key="col"
                    class="px-2 py-1.5 align-top"
                    :class="[topTblIsNum(col) ? 'whitespace-nowrap text-right tabular-nums' : col === 'heavy_cols' ? 'max-w-[240px] break-words' : 'whitespace-nowrap', col === 'object' ? 'font-medium text-slate-800' : 'text-slate-700']"
                  >
                    {{ topTblCell(r, col) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Blockers preview -->
        <section v-if="request.sections.migration_blockers" data-testid="report-preview-blockers" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secBlockers') }} ({{ preview.data.total_blockers }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-blockers-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'migration_blockers', 'html')">HTML</button>
              <button type="button" data-testid="report-only-blockers-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'migration_blockers', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-blockers-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'migration_blockers', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!preview.data.blockers.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colSeverity') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colDatabase') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colItem') }}</th>
                  <th class="px-2 py-1.5">{{ t('reports.colDetail') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.colSize') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.blockers" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5"><span class="rounded-full border px-1.5 py-0.5 text-[10px] font-semibold" :class="severityBadge(r.severity).cls">{{ severityBadge(r.severity).label }}</span></td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.database_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-800">{{ r.item_name }}</td>
                  <td class="max-w-[280px] break-words px-2 py-1.5 text-slate-600">{{ r.detail }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.size_mb > 0 ? formatSizeMB(r.size_mb) : '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Dependencies preview -->
        <section v-if="request.sections.cross_dependencies" data-testid="report-preview-dependencies" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secDependencies') }} ({{ preview.data.total_dependencies }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-dependencies-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cross_dependencies', 'html')">HTML</button>
              <button type="button" data-testid="report-only-dependencies-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cross_dependencies', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-dependencies-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cross_dependencies', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!preview.data.dependencies.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colKind') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colSource') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colItem') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colTarget') }}</th>
                  <th class="px-2 py-1.5">{{ t('reports.colDetail') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.dependencies" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-700">{{ r.kind }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.source_server }} / {{ r.source_db }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.source_item }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.target_server }} / {{ r.target_db }}</td>
                  <td class="max-w-[260px] break-words px-2 py-1.5 text-slate-600">{{ r.target_detail }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Accounts preview -->
        <section v-if="request.sections.access_accounts" data-testid="report-preview-accounts" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secAccounts') }} ({{ preview.data.total_accounts }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-accounts-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_accounts', 'html')">HTML</button>
              <button type="button" data-testid="report-only-accounts-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_accounts', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-accounts-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_accounts', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!preview.data.accounts.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colDatabase') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colAccount') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colType') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colState') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">GRANT</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">DENY</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colCustodian') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.accounts" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.database_name || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-800">{{ r.principal_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.principal_type }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ [r.is_privileged ? t('reports.statusPrivileged') : '', r.is_disabled ? t('reports.statusDisabled') : ''].filter(Boolean).join(', ') || t('reports.statusStandard') }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.grant_count }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.deny_count }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.custodian || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Access risks preview -->
        <section v-if="request.sections.access_risks" data-testid="report-preview-access-risks" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secAccessRisks') }} ({{ preview.data.total_access_risks ?? 0 }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-access_risks-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_risks', 'html')">HTML</button>
              <button type="button" data-testid="report-only-access_risks-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_risks', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-access_risks-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'access_risks', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!(preview.data.access_risks ?? []).length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colSeverity') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colDatabase') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colAccount') }}</th>
                  <th class="px-2 py-1.5">{{ t('reports.colDetail') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">GRANT</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">DENY</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colCustodian') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.access_risks ?? []" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5"><span class="rounded-full border px-1.5 py-0.5 text-[10px] font-semibold" :class="severityBadge(r.severity).cls">{{ severityBadge(r.severity).label }}</span></td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.database_name || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-800">{{ r.principal_name }}</td>
                  <td class="max-w-[260px] break-words px-2 py-1.5 text-slate-600">{{ r.detail }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.grant_count }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.deny_count }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.custodian || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Failing jobs preview -->
        <section v-if="request.sections.failing_jobs" data-testid="report-preview-failing-jobs" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secFailingJobs') }} ({{ preview.data.total_failing_jobs ?? 0 }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-failing_jobs-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'failing_jobs', 'html')">HTML</button>
              <button type="button" data-testid="report-only-failing_jobs-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'failing_jobs', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-failing_jobs-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'failing_jobs', 'markdown')">MD</button>
            </div>
          </div>
          <p v-if="!(preview.data.failing_jobs ?? []).length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colJob') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colState') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.colFailures') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colLastFailure') }}</th>
                  <th class="px-2 py-1.5">{{ t('reports.colLastError') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.failing_jobs ?? []" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-800">{{ r.job_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.enabled ? t('reports.jobEnabled') : t('reports.jobDisabled') }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right font-semibold tabular-nums text-rose-700">{{ t('reports.jobFailuresLabel', { fails: r.fail_count, runs: r.run_count, rate: r.fail_rate_pct }) }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ fmtDate(r.last_failed_at) || r.last_failed_at || '—' }}</td>
                  <td class="max-w-[260px] break-words px-2 py-1.5 text-slate-600">{{ r.last_error || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Cleanup preview -->
        <section v-if="request.sections.cleanup_candidates" data-testid="report-preview-cleanup" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secCleanup') }} ({{ preview.data.total_cleanup }})</h3>
            <div class="flex items-center gap-1.5">
              <button type="button" data-testid="report-only-cleanup-html" :title="t('reports.exportOnlyHTML')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cleanup_candidates', 'html')">HTML</button>
              <button type="button" data-testid="report-only-cleanup-csv" :title="t('reports.exportOnlyCSV')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cleanup_candidates', 'csv')">CSV</button>
              <button type="button" data-testid="report-only-cleanup-md" :title="t('reports.exportOnlyMD')" :disabled="exporting" class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-700 hover:bg-teal-50 hover:text-teal-800 disabled:opacity-50" @click="emit('export-section', 'cleanup_candidates', 'markdown')">MD</button>
            </div>
          </div>
          <p data-testid="report-cleanup-criteria-summary" class="mb-2 rounded-md border border-teal-100 bg-teal-50/70 px-2.5 py-1 text-[10.5px] text-teal-900">
            {{ cleanupCriteriaSummary }}
          </p>
          <p v-if="!preview.data.cleanup.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colDatabase') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colStatus') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colLastUse') }}</th>
                  <th class="px-2 py-1.5">{{ t('reports.cleanupColReason') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.cleanupColInbound') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.colSize') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.cleanupColInternalFree') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.cleanupColExcessLog') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.cleanupColReclaimable') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.cleanup" :key="idx" class="border-b border-slate-100 hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-medium text-slate-800">{{ r.database_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ statusDisplayLabel(r.status, t) }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ formatReportLastUse(r.activity_verdict, r.last_activity_at, r.observation_since, r.restarted_after_last_use, r.days_since_activity, true) }}</td>
                  <td class="max-w-[240px] break-words px-2 py-1.5 text-slate-600">{{ r.reason }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.inbound_refs }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ r.size_measured === false && r.size_mb <= 0 ? t('storage.notMeasured') : (formatSizeMB(r.size_mb) || '0 MB') }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ formatSizeMB(r.free_mb) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ formatSizeMB(r.excess_log_mb) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right font-semibold tabular-nums text-amber-800">{{ formatSizeMB(r.reclaimable_mb) || '0 MB' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
      <div v-else class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500">
        {{ t('reports.selectScopeHint') }}
      </div>
    </div>
  </div>
</template>
