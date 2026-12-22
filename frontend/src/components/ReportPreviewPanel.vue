<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Copy, Download, FileCode2, Printer, Table2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { ReportCSVTarget, ReportDatabaseRow, ReportPreview, ReportRequest } from '../types/models'
import { formatLocalDateTime } from '../utils/dateFormat'
import { formatSizeMB } from '../utils/storageSizing'

const props = defineProps<{
  request: ReportRequest
  preview: ReportPreview | null
  htmlDoc: string
  loadingPreview: boolean
  loadingDoc: boolean
  exporting: boolean
  error: string | null
  notice: string | null
}>()

const emit = defineEmits<{
  (e: 'update:csvTarget', target: ReportCSVTarget): void
  (e: 'save-html'): void
  (e: 'save-csv'): void
  (e: 'save-md'): void
  (e: 'copy-md'): void
  (e: 'load-doc'): void
  (e: 'retry'): void
}>()

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const viewTab = ref<'summary' | 'document'>('summary')
const iframeRef = ref<HTMLIFrameElement | null>(null)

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

function colCell(row: ReportDatabaseRow, col: string): string {
  switch (col) {
    case 'server': return row.server_name
    case 'server_host': return row.server_host || '—'
    case 'server_port': return row.server_port && row.server_port > 0 ? String(row.server_port) : '—'
    case 'server_instance': return row.server_instance || '—'
    case 'engine': return row.engine.toUpperCase()
    case 'database': return row.database_name
    case 'operational_status': return row.operational_status
    case 'applications': return row.applications
    case 'owner': return row.owner
    case 'description': return row.description
    case 'size_total': return formatSizeMB(row.size_mb) || '0 MB'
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
    case 'last_use': {
      const dt = fmtDate(row.last_activity_at)
      const restart = row.restarted_after_last_use ? ' ↺' : ''
      if (dt) return `${dt}${restart}`
      if (row.activity_verdict === 'short_window') return t('activity.verdict.shortWindow')
      if (row.activity_verdict === 'active_no_date') return t('activity.verdict.activeNoDate')
      return '—'
    }
    case 'days_inactive':
      return row.days_since_activity !== undefined && row.days_since_activity >= 0 ? String(row.days_since_activity) : '—'
    case 'sessions': return String(row.active_sessions)
    case 'last_scanned': return row.last_scanned_at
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
</script>

<template>
  <div class="min-w-0 space-y-4">
    <!-- Action bar -->
    <div class="sticky top-0 z-20 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white/95 p-3 shadow-sm backdrop-blur">
      <div class="flex flex-wrap items-center gap-2">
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
        <div class="text-xs text-slate-500">{{ preview.scope_label }}</div>

        <div v-if="request.sections.executive_kpis" class="grid grid-cols-1 gap-3 sm:grid-cols-2 2xl:grid-cols-3">
          <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiServers') }}</div>
            <div class="mt-1 text-xl font-bold text-slate-900">{{ preview.summary.servers_count }}</div>
          </div>
          <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiDatabases') }}</div>
            <div class="mt-1 text-xl font-bold text-slate-900">{{ preview.summary.databases_count }}</div>
            <div class="text-[11px] text-slate-500">{{ preview.summary.tables_count }} {{ t('reports.colObjects').toLowerCase() }}</div>
          </div>
          <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiTotalSize') }}</div>
            <div class="mt-1 text-xl font-bold text-teal-800">{{ formatSizeMB(preview.summary.total_size_mb) || '0 MB' }}</div>
            <div v-if="totalBreakdown" data-testid="report-kpi-total-breakdown" class="mt-0.5 break-words text-[10px] text-slate-500">{{ totalBreakdown }}</div>
          </div>
          <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiIdentified') }}</div>
            <div class="mt-1 text-xl font-bold text-slate-900">{{ identifiedPct }}%</div>
            <div class="text-[11px] text-slate-500">{{ preview.summary.identified_db_count }} / {{ preview.summary.databases_count }}</div>
          </div>
          <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">{{ t('reports.kpiCleanup') }}</div>
            <div class="mt-1 text-xl font-bold text-amber-700">{{ preview.summary.cleanup_candidate_count }}</div>
            <div class="text-[11px] text-slate-500">{{ formatSizeMB(preview.summary.cleanup_candidate_mb) || '0 MB' }}</div>
          </div>
          <div
            data-testid="report-kpi-reclaimable"
            :title="t('reports.kpiReclaimableHint')"
            class="min-w-0 cursor-help rounded-xl border border-slate-200 bg-white p-3 shadow-sm"
          >
            <div class="text-[10px] font-semibold uppercase tracking-wide text-slate-500 underline decoration-dotted decoration-slate-400 underline-offset-2">{{ t('reports.kpiReclaimable') }}</div>
            <div class="mt-1 text-xl font-bold text-slate-900">{{ formatSizeMB(preview.summary.reclaimable_free_and_log_mb) || '0 MB' }}</div>
            <div
              v-if="(preview.summary.idle_db_count ?? 0) > 0 || (preview.summary.access_risk_count ?? 0) > 0 || (preview.summary.failing_job_count ?? 0) > 0"
              class="break-words text-[11px] text-slate-500"
            >
              {{ t('reports.kpiIdleDbs', { count: preview.summary.idle_db_count ?? 0 }) }} ·
              {{ t('reports.kpiAccessRisks', { count: preview.summary.access_risk_count ?? 0 }) }} ·
              {{ t('reports.kpiFailingJobs', { count: preview.summary.failing_job_count ?? 0 }) }}
            </div>
          </div>
        </div>

        <!-- Inventory preview -->
        <section v-if="request.sections.database_inventory" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secInventory') }} ({{ preview.data.total_databases }})</h3>
              <p v-if="request.sections.inventory_columns.length >= 8 && preview.data.databases.length > 0" class="text-[10px] text-slate-500">
                {{ t('reports.scrollTableHint') }}
              </p>
            </div>
            <span v-if="preview.data.total_databases > preview.data.databases.length" class="text-[11px] text-amber-800">
              {{ t('reports.truncatedNotice', { shown: preview.data.databases.length, total: preview.data.total_databases }) }}
            </span>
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
        <section v-if="request.sections.top_tables" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-slate-800">{{ t('reports.secTopTables') }} ({{ preview.data.total_top_tables }})</h3>
            <span v-if="preview.data.total_top_tables > preview.data.top_tables.length" class="text-[11px] text-amber-800">
              {{ t('reports.truncatedNotice', { shown: preview.data.top_tables.length, total: preview.data.total_top_tables }) }}
            </span>
          </div>
          <p v-if="!preview.data.top_tables.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <div v-else class="max-h-[460px] overflow-auto rounded-lg border border-slate-100">
            <table class="min-w-full border-collapse text-xs">
              <thead class="sticky top-0 z-10 bg-slate-50">
                <tr class="border-b border-slate-200 bg-slate-50 text-left text-[11px] font-semibold text-slate-600">
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colServer') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colDatabase') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5">{{ t('reports.colObjects') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('reports.colSize') }}</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">LOB/TOAST</th>
                  <th class="whitespace-nowrap px-2 py-1.5 text-right">{{ t('storage.free') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(r, idx) in preview.data.top_tables" :key="`${r.server_name}-${r.database_name}-${r.object_name}-${idx}`" class="border-b border-slate-100">
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.server_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5">{{ r.database_name }}</td>
                  <td class="px-2 py-1.5 font-medium text-slate-800">{{ r.schema_name ? `${r.schema_name}.${r.object_name}` : r.object_name }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ formatSizeMB(r.total_mb) || '0 MB' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ formatSizeMB(r.lob_mb) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-right tabular-nums">{{ formatSizeMB(r.free_mb) || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- Blockers preview -->
        <section v-if="request.sections.migration_blockers" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <h3 class="mb-2 text-sm font-semibold text-slate-800">{{ t('reports.secBlockers') }} ({{ preview.data.total_blockers }})</h3>
          <p v-if="!preview.data.blockers.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.blockers" :key="idx" class="flex flex-wrap items-center justify-between gap-2 py-1.5">
              <span class="min-w-0 flex-1 break-words"><strong class="uppercase">{{ r.severity }}</strong> · {{ r.database_name }} · {{ r.item_name }} — {{ r.detail }}</span>
              <span v-if="r.size_mb > 0" class="shrink-0 tabular-nums text-slate-500">{{ formatSizeMB(r.size_mb) }}</span>
            </li>
          </ul>
        </section>

        <!-- Dependencies preview -->
        <section v-if="request.sections.cross_dependencies" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <h3 class="mb-2 text-sm font-semibold text-slate-800">{{ t('reports.secDependencies') }} ({{ preview.data.total_dependencies }})</h3>
          <p v-if="!preview.data.dependencies.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.dependencies" :key="idx" class="break-words py-1.5">
              <span class="font-semibold text-slate-700">{{ r.kind }}</span>: {{ r.source_server }}/{{ r.source_db }} → {{ r.target_server }}/{{ r.target_db }} ({{ r.target_detail }})
            </li>
          </ul>
        </section>

        <!-- Accounts preview -->
        <section v-if="request.sections.access_accounts" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <h3 class="mb-2 text-sm font-semibold text-slate-800">{{ t('reports.secAccounts') }} ({{ preview.data.total_accounts }})</h3>
          <p v-if="!preview.data.accounts.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.accounts" :key="idx" class="flex flex-wrap items-center justify-between gap-2 py-1.5">
              <span class="min-w-0 flex-1 break-words"><strong>{{ r.principal_name }}</strong> ({{ r.server_name }}{{ r.database_name ? ` / ${r.database_name}` : '' }})</span>
              <span class="shrink-0 text-[11px] text-slate-500">GRANT {{ r.grant_count }} · DENY {{ r.deny_count }}</span>
            </li>
          </ul>
        </section>

        <!-- Access risks preview -->
        <section
          v-if="request.sections.access_risks"
          data-testid="report-preview-access-risks"
          class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm"
        >
          <h3 class="mb-2 text-sm font-semibold text-slate-800">
            {{ t('reports.secAccessRisks') }} ({{ preview.data.total_access_risks ?? 0 }})
          </h3>
          <p v-if="!(preview.data.access_risks ?? []).length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.access_risks ?? []" :key="idx" class="flex flex-wrap items-center justify-between gap-2 py-1.5">
              <span class="min-w-0 flex-1 break-words">
                <strong class="uppercase">{{ r.severity }}</strong> ·
                {{ r.principal_name }} ({{ r.server_name }}{{ r.database_name ? ` / ${r.database_name}` : '' }}) —
                {{ r.detail }}
              </span>
              <span class="shrink-0 text-[11px] text-slate-500">GRANT {{ r.grant_count }} · DENY {{ r.deny_count }}</span>
            </li>
          </ul>
        </section>

        <!-- Failing jobs preview -->
        <section
          v-if="request.sections.failing_jobs"
          data-testid="report-preview-failing-jobs"
          class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm"
        >
          <h3 class="mb-2 text-sm font-semibold text-slate-800">
            {{ t('reports.secFailingJobs') }} ({{ preview.data.total_failing_jobs ?? 0 }})
          </h3>
          <p v-if="!(preview.data.failing_jobs ?? []).length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.failing_jobs ?? []" :key="idx" class="space-y-0.5 py-1.5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="min-w-0 flex-1 break-words">
                  <strong>{{ r.job_name }}</strong> ({{ r.server_name }}) ·
                  {{ r.enabled ? t('reports.jobEnabled') : t('reports.jobDisabled') }}
                </span>
                <span class="shrink-0 font-semibold text-rose-700">
                  {{ t('reports.jobFailuresLabel', { fails: r.fail_count, runs: r.run_count, rate: r.fail_rate_pct }) }}
                </span>
              </div>
              <p v-if="r.last_error" class="break-words text-[11px] text-slate-600">{{ r.last_error }}</p>
            </li>
          </ul>
        </section>

        <!-- Cleanup preview -->
        <section v-if="request.sections.cleanup_candidates" class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <h3 class="mb-2 text-sm font-semibold text-slate-800">{{ t('reports.secCleanup') }} ({{ preview.data.total_cleanup }})</h3>
          <p v-if="!preview.data.cleanup.length" class="text-xs text-slate-500">{{ t('reports.emptySection') }}</p>
          <ul v-else class="divide-y divide-slate-100 text-xs">
            <li v-for="(r, idx) in preview.data.cleanup" :key="idx" class="flex flex-wrap items-center justify-between gap-2 py-1.5">
              <span class="min-w-0 flex-1 break-words">
                <strong>{{ r.database_name }}</strong> ({{ r.server_name }}) — {{ r.reason }} · refs: {{ r.inbound_refs }}
                <template v-if="r.last_activity_at"> · {{ fmtDate(r.last_activity_at) }}</template>
              </span>
              <span class="shrink-0 tabular-nums text-amber-800">{{ formatSizeMB(r.reclaimable_mb) || '0 MB' }}</span>
            </li>
          </ul>
        </section>
      </template>
      <div v-else class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500">
        {{ t('reports.selectScopeHint') }}
      </div>
    </div>
  </div>
</template>
