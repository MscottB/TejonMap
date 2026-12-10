<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { AlertTriangle, ArrowDown, ArrowUp, ArrowUpDown, ChevronDown, ChevronUp, Copy, Download, ShieldCheck, X } from 'lucide-vue-next'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useI18n } from '../i18n'
import PolicyBanner from './PolicyBanner.vue'
import {
  formatResultsCSV,
  formatResultsJSON,
  formatResultsMarkdown,
  formatResultsTSV,
  formatRowJSON,
  formatRowTSV,
  stringifyCell,
} from '../utils/queryExport'
import {
  api,
  getApi,
  type QueryExportProgressEvent,
  type ReadOnlyQueryResult,
} from '../types/api'

interface ExportQueryContext {
  serverId: string
  databaseName: string
  sqlText: string
  ephemeralPassword: string
}

const COL_WINDOW_SIZE = 12
const MAX_DISPLAY_CELL_CHARS = 240
const EXPORT_FORMATS = ['csv', 'tsv', 'json', 'md'] as const
type ExportFmt = (typeof EXPORT_FORMATS)[number]

const props = defineProps<{
  result: ReadOnlyQueryResult | null
  title: string
  exportContext?: ExportQueryContext | null
  exportDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'exporting-change', exporting: boolean): void
}>()

const { t } = useI18n()
const enterprisePolicy = useEnterprisePolicy()
const exportLocked = computed(
  () => Boolean(props.exportDisabled) || enterprisePolicy.value.disable_adhoc_queries
)

const selectedColumns = ref<string[]>([])
const colFilter = ref('')
const showColumnPicker = ref(false)
const rowFilter = ref('')
const rowPage = ref(1)
const rowPageSize = ref(50)
const colPage = ref(1)
const showAllCols = ref(false)
const sortColIdx = ref<number | null>(null)
const sortDir = ref<'asc' | 'desc' | null>(null)
const inspectedCell = ref<{ rowIdx: number; colIdx: number; colName: string } | null>(null)

const exportNotice = ref<string | null>(null)
const exportError = ref<string | null>(null)
const streamingExport = ref(false)
const streamedRowCount = ref(0)
const activeExportId = ref('')
let unsubProgress: (() => void) | null = null

function cleanupProgressSub(): void {
  if (unsubProgress) {
    unsubProgress()
    unsubProgress = null
  }
}

watch(streamingExport, (val) => {
  emit('exporting-change', val)
})

onUnmounted(() => {
  cleanupProgressSub()
  emit('exporting-change', false)
})

watch(
  () => props.result,
  (next) => {
    selectedColumns.value = next ? [...next.columns] : []
    colFilter.value = ''
    rowFilter.value = ''
    rowPage.value = 1
    colPage.value = 1
    showAllCols.value = false
    sortColIdx.value = null
    sortDir.value = null
    inspectedCell.value = null
    exportNotice.value = null
    exportError.value = null
  },
  { immediate: true }
)

watch([rowFilter, selectedColumns, rowPageSize, sortColIdx, sortDir], () => {
  rowPage.value = 1
  inspectedCell.value = null
})

watch(selectedColumns, () => {
  colPage.value = 1
})

function columnTypeAt(idx: number): string {
  return (props.result?.column_types?.[idx] ?? '').trim()
}

const filteredColumnCheckboxes = computed(() => {
  const all = (props.result?.columns ?? []).map((name, idx) => ({
    idx,
    name,
    type: columnTypeAt(idx),
  }))
  const q = colFilter.value.trim().toLowerCase()
  if (!q) return all
  return all.filter((c) => c.name.toLowerCase().includes(q) || c.type.toLowerCase().includes(q))
})

const visibleColumnIndices = computed<Array<{ idx: number; name: string; type: string }>>(() => {
  if (!props.result) return []
  const wanted = new Set(selectedColumns.value)
  return props.result.columns
    .map((name, idx) => ({ idx, name, type: columnTypeAt(idx) }))
    .filter((item) => wanted.has(item.name))
})

const filteredRows = computed(() => {
  if (!props.result) return []
  const needle = rowFilter.value.trim().toLowerCase()
  if (!needle) return props.result.rows
  return props.result.rows.filter((row) =>
    visibleColumnIndices.value.some(({ idx }) => stringifyCell(row[idx]).toLowerCase().includes(needle))
  )
})

function compareCells(a: unknown, b: unknown): number {
  const aEmpty = a === null || a === undefined || (typeof a === 'string' && a.trim() === '')
  const bEmpty = b === null || b === undefined || (typeof b === 'string' && b.trim() === '')
  if (aEmpty && bEmpty) return 0
  if (aEmpty) return 1
  if (bEmpty) return -1

  const aStr = stringifyCell(a).trim()
  const bStr = stringifyCell(b).trim()
  const aNum = typeof a === 'number' ? a : Number(aStr)
  const bNum = typeof b === 'number' ? b : Number(bStr)
  if (aStr !== '' && bStr !== '' && Number.isFinite(aNum) && Number.isFinite(bNum)) {
    return aNum - bNum
  }
  return aStr.localeCompare(bStr, undefined, { numeric: true, sensitivity: 'base' })
}

const sortedRows = computed(() => {
  const rows = filteredRows.value
  const cIdx = sortColIdx.value
  const dir = sortDir.value
  if (cIdx === null || !dir) return rows
  const factor = dir === 'asc' ? 1 : -1
  return [...rows].sort((ra, rb) => {
    const a = ra[cIdx]
    const b = rb[cIdx]
    const aEmpty = a === null || a === undefined || (typeof a === 'string' && a.trim() === '')
    const bEmpty = b === null || b === undefined || (typeof b === 'string' && b.trim() === '')
    if (aEmpty && bEmpty) return 0
    if (aEmpty) return 1
    if (bEmpty) return -1
    return compareCells(a, b) * factor
  })
})

function toggleSort(colIdx: number): void {
  if (sortColIdx.value !== colIdx) {
    sortColIdx.value = colIdx
    sortDir.value = 'asc'
  } else if (sortDir.value === 'asc') {
    sortDir.value = 'desc'
  } else {
    sortColIdx.value = null
    sortDir.value = null
  }
}

function sortAriaLabel(colIdx: number, colName: string): string {
  if (sortColIdx.value !== colIdx) return t('queries.resultsSortAscAria', { column: colName })
  if (sortDir.value === 'asc') return t('queries.resultsSortDescAria', { column: colName })
  return t('queries.resultsSortClearAria', { column: colName })
}

const totalRowPages = computed(() => Math.max(1, Math.ceil(sortedRows.value.length / rowPageSize.value)))
const safeRowPage = computed(() => Math.min(Math.max(1, rowPage.value), totalRowPages.value))
const rowStartOffset = computed(() => (safeRowPage.value - 1) * rowPageSize.value)
const paginatedRows = computed(() =>
  sortedRows.value.slice(rowStartOffset.value, rowStartOffset.value + rowPageSize.value)
)
const rowRange = computed(() => {
  const total = sortedRows.value.length
  if (total === 0) return { start: 0, end: 0, total: 0 }
  const start = rowStartOffset.value + 1
  const end = Math.min(start + rowPageSize.value - 1, total)
  return { start, end, total }
})

const totalColPages = computed(() => Math.max(1, Math.ceil(visibleColumnIndices.value.length / COL_WINDOW_SIZE)))
const safeColPage = computed(() => Math.min(Math.max(1, colPage.value), totalColPages.value))
const windowedColumns = computed(() => {
  if (showAllCols.value || visibleColumnIndices.value.length <= COL_WINDOW_SIZE) {
    return visibleColumnIndices.value
  }
  const start = (safeColPage.value - 1) * COL_WINDOW_SIZE
  return visibleColumnIndices.value.slice(start, start + COL_WINDOW_SIZE)
})
const colRange = computed(() => {
  const total = visibleColumnIndices.value.length
  if (total === 0) return { start: 0, end: 0, total: 0 }
  if (showAllCols.value) return { start: 1, end: total, total }
  const start = (safeColPage.value - 1) * COL_WINDOW_SIZE + 1
  const end = Math.min(start + COL_WINDOW_SIZE - 1, total)
  return { start, end, total }
})

const inspectedDetails = computed(() => {
  const sel = inspectedCell.value
  if (!sel || !props.result) return null
  const row = sortedRows.value[sel.rowIdx]
  if (!row) return null
  const rawVal = row[sel.colIdx]
  const isNull = rawVal === null || rawVal === undefined
  let formattedText = isNull ? 'NULL' : stringifyCell(rawVal)
  if (!isNull && typeof rawVal === 'string') {
    const trimmed = rawVal.trim()
    if ((trimmed.startsWith('{') && trimmed.endsWith('}')) || (trimmed.startsWith('[') && trimmed.endsWith(']'))) {
      try {
        formattedText = JSON.stringify(JSON.parse(trimmed), null, 2)
      } catch {
        // Keep raw string
      }
    }
  } else if (!isNull && typeof rawVal === 'object') {
    try {
      formattedText = JSON.stringify(rawVal, null, 2)
    } catch {
      // Keep stringifyCell fallback
    }
  }
  return {
    rowNumber: sel.rowIdx + 1,
    colName: sel.colName,
    colType: columnTypeAt(sel.colIdx),
    isNull,
    rawVal,
    formattedText,
    row,
  }
})

function isNumericVal(val: unknown): boolean {
  return typeof val === 'number' || typeof val === 'bigint'
}

function formatCellDisplay(val: unknown): string {
  if (val === null || val === undefined) return 'NULL'
  const text = stringifyCell(val)
  if (text.length <= MAX_DISPLAY_CELL_CHARS) return text
  return `${text.slice(0, MAX_DISPLAY_CELL_CHARS)}…`
}

function toggleColumn(colName: string): void {
  if (selectedColumns.value.includes(colName)) {
    selectedColumns.value = selectedColumns.value.filter((c) => c !== colName)
  } else {
    selectedColumns.value = [...selectedColumns.value, colName]
  }
}

function buildExportContent(
  fmt: ExportFmt,
  includeBom = false
): { content: string; ext: string; filterName: string } {
  if (!props.result) return { content: '', ext: 'txt', filterName: 'Files' }
  if (fmt === 'csv') {
    return {
      content: formatResultsCSV(props.result.columns, sortedRows.value, selectedColumns.value, { includeBom }),
      ext: 'csv',
      filterName: 'CSV Files (*.csv)',
    }
  }
  if (fmt === 'tsv') {
    return {
      content: formatResultsTSV(props.result.columns, sortedRows.value, selectedColumns.value, { includeBom }),
      ext: 'tsv',
      filterName: 'TSV Files (*.tsv)',
    }
  }
  if (fmt === 'json') {
    return {
      content: formatResultsJSON(props.result.columns, sortedRows.value, selectedColumns.value),
      ext: 'json',
      filterName: 'JSON Files (*.json)',
    }
  }
  return {
    content: formatResultsMarkdown(props.result.columns, sortedRows.value, selectedColumns.value),
    ext: 'md',
    filterName: 'Markdown Files (*.md)',
  }
}

async function copyTextSafe(text: string, noticeMsg: string): Promise<void> {
  exportError.value = null
  if (!text) return
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    }
    exportNotice.value = noticeMsg
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  }
}

async function copyExport(fmt: ExportFmt): Promise<void> {
  const { content } = buildExportContent(fmt)
  await copyTextSafe(content, t('queries.copiedNotice', { format: fmt.toUpperCase() }))
}

async function copyInspectedCell(): Promise<void> {
  const d = inspectedDetails.value
  if (!d) return
  await copyTextSafe(d.formattedText, t('queries.resultsCellCopied'))
}

async function copyInspectedRow(fmt: 'json' | 'tsv'): Promise<void> {
  const d = inspectedDetails.value
  if (!d || !props.result) return
  const payload =
    fmt === 'json'
      ? formatRowJSON(props.result.columns, d.row, selectedColumns.value)
      : formatRowTSV(props.result.columns, d.row, selectedColumns.value)
  await copyTextSafe(payload, t('queries.resultsRowCopied', { format: fmt.toUpperCase() }))
}

async function cancelStreamingExport(): Promise<void> {
  if (!activeExportId.value) return
  try {
    const client = getApi()
    if (typeof client.cancelQueryExport === 'function') {
      await client.cancelQueryExport(activeExportId.value)
    }
  } catch {
    // Ignore cancellation race
  }
}

async function saveExport(fmt: ExportFmt): Promise<void> {
  if (exportLocked.value) return
  exportError.value = null
  exportNotice.value = null
  const slug = (props.title || 'consulta-sql')
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/gi, '_')
    .replace(/^_+|_+$/g, '')
  const filename = `${slug || 'consulta-sql'}.${fmt}`

  const client = getApi()
  if (props.exportContext && typeof client.exportReadOnlyQueryToFile === 'function') {
    const exportId = `exp-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
    activeExportId.value = exportId
    streamingExport.value = true
    streamedRowCount.value = 0
    cleanupProgressSub()
    if (typeof client.eventsOn === 'function') {
      unsubProgress = client.eventsOn<QueryExportProgressEvent>('query_export:progress', (ev) => {
        if (ev?.export_id === exportId) streamedRowCount.value = ev.row_count
      })
    }
    try {
      const res = await client.exportReadOnlyQueryToFile({
        export_id: exportId,
        server_id: props.exportContext.serverId,
        database_name: props.exportContext.databaseName,
        sql_text: props.exportContext.sqlText,
        ephemeral_password: props.exportContext.ephemeralPassword,
        selected_columns: [...selectedColumns.value],
        format: fmt,
        default_filename: filename,
      })
      if (res.cancelled) {
        exportNotice.value = t('queries.exportCancelledNotice')
      } else if (res.file_path) {
        exportNotice.value = res.truncated
          ? t('queries.exportedTruncatedNotice', { rows: res.row_count, path: res.file_path, ms: res.duration_ms })
          : t('queries.exportedFullNotice', { rows: res.row_count, path: res.file_path, ms: res.duration_ms })
      }
    } catch (err) {
      exportError.value = err instanceof Error ? err.message : String(err)
    } finally {
      streamingExport.value = false
      activeExportId.value = ''
      cleanupProgressSub()
    }
    return
  }

  const { content, filterName } = buildExportContent(fmt, true)
  if (!content) return
  try {
    const savedPath = await api.saveTextExportFile(filename, filterName, `*.${fmt}`, content)
    if (savedPath) exportNotice.value = t('queries.savedFileNotice', { path: savedPath })
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  }
}
</script>

<template>
  <!-- Fills the height its parent leaves: every block keeps its size and the grid takes the rest and scrolls.
       overflow-y-auto here only kicks in when the window is too short for the fixed blocks themselves. -->
  <div v-if="result" data-testid="query-results-panel" class="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto bg-white px-4 py-3">
    <div class="flex shrink-0 flex-wrap items-center justify-between gap-2">
      <p class="text-xs text-slate-500">
        <span class="mr-2 text-sm font-bold text-tejon-navy">{{ t('queries.resultsTitle') }}</span>
        {{ t('queries.resultsMeta', { rows: result.row_count, ms: result.duration_ms, db: result.database }) }}
      </p>
      <span class="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-800">
        <ShieldCheck class="h-3.5 w-3.5" />
        {{ t('queries.resultsMaxBadge', { max: result.max_rows }) }}
      </span>
    </div>

    <div
      v-if="result.truncated"
      role="status"
      data-testid="query-results-truncated"
      class="flex shrink-0 items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-1.5 text-xs text-amber-900"
    >
      <AlertTriangle class="h-4 w-4 shrink-0 text-amber-600" />
      <span>{{ t('queries.resultsTruncated', { max: result.max_rows }) }}</span>
    </div>

    <div class="shrink-0 space-y-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          <input
            v-model="rowFilter"
            type="text"
            data-testid="results-row-filter"
            :aria-label="t('queries.resultsFilterPlaceholder')"
            :placeholder="t('queries.resultsFilterPlaceholder')"
            class="w-56 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
          />
          <button
            type="button"
            data-testid="results-cols-toggle"
            :aria-expanded="showColumnPicker"
            aria-controls="results-column-picker"
            class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 font-semibold text-slate-700 hover:bg-slate-100"
            @click="showColumnPicker = !showColumnPicker"
          >
            <ChevronUp v-if="showColumnPicker" class="h-3 w-3" />
            <ChevronDown v-else class="h-3 w-3" />
            {{ t('queries.resultsColumnsLabel', { selected: selectedColumns.length, total: result.columns.length }) }}
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-1.5" :title="t('queries.exportFullHint')">
          <button
            v-for="fmt in EXPORT_FORMATS"
            :key="`copy-${fmt}`"
            type="button"
            :data-testid="`results-copy-${fmt}`"
            :disabled="visibleColumnIndices.length === 0"
            class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-45"
            @click="copyExport(fmt)"
          >
            <Copy class="h-3 w-3" />
            {{ t('queries.copyBtn') }} {{ fmt.toUpperCase() }}
          </button>
          <button
            v-for="fmt in EXPORT_FORMATS"
            :key="`save-${fmt}`"
            type="button"
            :data-testid="`results-save-${fmt}`"
            :disabled="visibleColumnIndices.length === 0 || streamingExport || exportLocked"
            class="inline-flex items-center gap-1 rounded bg-tejon-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
            @click="saveExport(fmt)"
          >
            <Download class="h-3 w-3" />
            {{ fmt.toUpperCase() }}
          </button>
        </div>
      </div>

      <!-- v-show, not v-if: the selection also drives the export while the picker is folded. -->
      <div v-show="showColumnPicker" id="results-column-picker" class="space-y-2 border-t border-slate-200 pt-2">
        <div class="flex flex-wrap items-center gap-2">
          <input
            v-if="result.columns.length > 8"
            v-model="colFilter"
            type="text"
            data-testid="results-col-filter"
            :aria-label="t('queries.resultsColFilterPlaceholder')"
            :placeholder="t('queries.resultsColFilterPlaceholder')"
            class="w-36 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] focus:border-tejon-emerald focus:outline-none"
          />
          <button
            type="button"
            data-testid="results-cols-all"
            class="font-medium text-tejon-emerald-dark hover:underline"
            @click="selectedColumns = [...result.columns]"
          >
            {{ t('queries.selectAllCols') }}
          </button>
          <button
            type="button"
            data-testid="results-cols-none"
            class="font-medium text-slate-600 hover:underline"
            @click="selectedColumns = []"
          >
            {{ t('queries.selectNoneCols') }}
          </button>
        </div>

        <div class="flex max-h-24 flex-wrap gap-1.5 overflow-y-auto">
          <label
            v-for="col in filteredColumnCheckboxes"
            :key="col.idx"
            class="inline-flex cursor-pointer items-center gap-1 rounded border px-2 py-0.5 font-mono text-[11px]"
            :class="
              selectedColumns.includes(col.name)
                ? 'border-tejon-emerald bg-emerald-50 text-tejon-emerald-dark'
                : 'border-slate-200 bg-white text-slate-500'
            "
          >
            <input
              type="checkbox"
              :checked="selectedColumns.includes(col.name)"
              :data-testid="`result-col-checkbox-${col.name}`"
              class="h-3 w-3 rounded border-slate-300 text-tejon-emerald"
              @change="toggleColumn(col.name)"
            />
            <span>{{ col.name }}</span>
            <span v-if="col.type" class="text-[10px] opacity-75">({{ col.type }})</span>
          </label>
        </div>

        <p class="text-[11px] text-slate-500">{{ t('queries.exportFullHint') }}</p>
      </div>

      <PolicyBanner
        v-if="enterprisePolicy.disable_adhoc_queries"
        test-id="results-policy-block-banner"
        :message="t('queries.adHocPolicyBanner')"
      />
    </div>

    <div
      v-if="streamingExport"
      data-testid="results-export-progress"
      class="flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs text-indigo-900"
    >
      <span class="font-medium">{{ t('queries.exportingProgress', { rows: streamedRowCount }) }}</span>
      <button
        type="button"
        data-testid="results-export-cancel-btn"
        class="inline-flex items-center gap-1 rounded border border-indigo-300 bg-white px-2 py-0.5 text-[11px] font-semibold text-indigo-900 hover:bg-indigo-100"
        @click="cancelStreamingExport"
      >
        <X class="h-3 w-3" />
        {{ t('queries.exportCancelBtn') }}
      </button>
    </div>

    <p v-if="exportError" role="alert" class="shrink-0 whitespace-pre-wrap break-words rounded bg-red-50 px-3 py-1.5 text-xs text-red-700">{{ exportError }}</p>
    <p v-if="exportNotice" role="status" class="shrink-0 rounded bg-emerald-50 px-3 py-1.5 text-xs text-emerald-800">{{ exportNotice }}</p>

    <div v-if="sortedRows.length === 0" data-testid="results-empty" class="py-4 text-center text-xs text-slate-500">
      {{ result.rows.length === 0 ? t('queries.resultsEmpty') : t('queries.resultsFilterNoMatch') }}
    </div>

    <div v-else class="flex min-h-0 flex-1 flex-col gap-2">
      <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 text-[11px] text-slate-600">
        <div class="flex flex-wrap items-center gap-2">
          <span data-testid="results-row-range" class="font-semibold text-slate-700">{{ t('queries.resultsPageStatus', rowRange) }}</span>
          <div v-if="totalRowPages > 1" data-testid="results-row-pagination" class="flex items-center gap-1.5">
            <button
              type="button"
              data-testid="results-rows-prev"
              :aria-label="t('queries.resultsRowsPrevAria')"
              :disabled="safeRowPage <= 1"
              class="rounded border border-slate-300 px-2 py-0.5 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
              @click="rowPage = safeRowPage - 1"
            >
              {{ t('queries.prevPage') }}
            </button>
            <button
              type="button"
              data-testid="results-rows-next"
              :aria-label="t('queries.resultsRowsNextAria')"
              :disabled="safeRowPage >= totalRowPages"
              class="rounded border border-slate-300 px-2 py-0.5 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
              @click="rowPage = safeRowPage + 1"
            >
              {{ t('queries.nextPage') }}
            </button>
          </div>
          <label class="inline-flex items-center gap-1 text-slate-500">
            <span>{{ t('queries.resultsRowsPerPage') }}:</span>
            <select
              v-model.number="rowPageSize"
              data-testid="results-page-size-select"
              class="rounded border border-slate-300 bg-white px-1.5 py-0.5 text-[11px]"
            >
              <option :value="25">25</option>
              <option :value="50">50</option>
              <option :value="100">100</option>
              <option :value="250">250</option>
              <option :value="500">500</option>
            </select>
          </label>
        </div>

        <div v-if="visibleColumnIndices.length > COL_WINDOW_SIZE" data-testid="results-col-pagination" class="flex flex-wrap items-center gap-1.5">
          <span>{{ t('queries.resultsColsWindow', colRange) }}</span>
          <button
            v-if="!showAllCols"
            type="button"
            data-testid="results-cols-prev"
            :aria-label="t('queries.resultsColsPrevAria')"
            :disabled="safeColPage <= 1"
            class="rounded border border-slate-300 px-2 py-0.5 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
            @click="colPage = safeColPage - 1"
          >
            {{ t('queries.prevPage') }}
          </button>
          <button
            v-if="!showAllCols"
            type="button"
            data-testid="results-cols-next"
            :aria-label="t('queries.resultsColsNextAria')"
            :disabled="safeColPage >= totalColPages"
            class="rounded border border-slate-300 px-2 py-0.5 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
            @click="colPage = safeColPage + 1"
          >
            {{ t('queries.nextPage') }}
          </button>
          <button
            type="button"
            data-testid="results-cols-toggle-all"
            class="rounded border border-slate-300 bg-white px-2 py-0.5 font-semibold text-tejon-navy hover:bg-slate-50"
            @click="showAllCols = !showAllCols"
          >
            {{ showAllCols ? t('queries.resultsPaginateCols') : t('queries.resultsShowAllCols', { count: visibleColumnIndices.length }) }}
          </button>
        </div>
      </div>

      <p class="shrink-0 text-[11px] text-slate-500">{{ t('queries.resultsClickCellHint') }}</p>

      <div data-testid="results-grid-scroll" class="min-h-[7rem] flex-1 overflow-auto rounded-lg border border-slate-200">
        <table class="min-w-full border-collapse text-left text-xs">
          <thead class="sticky top-0 z-10 bg-slate-100 text-[11px] font-semibold text-slate-700 shadow-xs">
            <tr>
              <th class="w-10 border-b border-r border-slate-200 bg-slate-100 px-2 py-2 text-right font-mono text-[10px] text-slate-500">
                #
              </th>
              <th v-for="col in windowedColumns" :key="col.idx" class="border-b border-slate-200 px-2.5 py-1.5 font-mono">
                <button
                  type="button"
                  :data-testid="`results-sort-${col.name}`"
                  :aria-label="sortAriaLabel(col.idx, col.name)"
                  class="inline-flex w-full items-center justify-between gap-1 rounded px-1 py-0.5 text-left hover:bg-slate-200/70"
                  @click="toggleSort(col.idx)"
                >
                  <span class="min-w-0 flex-1 text-left">
                    <span class="block truncate">{{ col.name }}</span>
                    <span
                      v-if="col.type"
                      :data-testid="`results-col-type-${col.name}`"
                      class="block truncate text-[10px] font-normal text-slate-500"
                    >{{ col.type }}</span>
                  </span>
                  <ArrowUp v-if="sortColIdx === col.idx && sortDir === 'asc'" class="h-3 w-3 shrink-0 text-tejon-emerald-dark" />
                  <ArrowDown v-else-if="sortColIdx === col.idx && sortDir === 'desc'" class="h-3 w-3 shrink-0 text-tejon-emerald-dark" />
                  <ArrowUpDown v-else class="h-3 w-3 shrink-0 text-slate-400" />
                </button>
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-for="(row, rIdx) in paginatedRows" :key="rIdx" class="even:bg-slate-50/50 hover:bg-emerald-50/35">
              <td class="border-r border-slate-100 px-2 py-1.5 text-right font-mono text-[10px] text-slate-400 select-none">
                {{ rowStartOffset + rIdx + 1 }}
              </td>
              <td
                v-for="col in windowedColumns"
                :key="col.idx"
                :data-testid="`result-cell-${rIdx}-${col.name}`"
                class="max-w-xs cursor-pointer truncate px-3 py-1.5 font-mono text-[11px]"
                :class="[
                  isNumericVal(row[col.idx]) ? 'text-right text-slate-800' : 'text-slate-700',
                  inspectedCell?.rowIdx === rowStartOffset + rIdx && inspectedCell?.colIdx === col.idx
                    ? 'bg-emerald-100/70 ring-1 ring-inset ring-tejon-emerald'
                    : '',
                ]"
                @click="inspectedCell = { rowIdx: rowStartOffset + rIdx, colIdx: col.idx, colName: col.name }"
              >
                <span
                  v-if="row[col.idx] === null || row[col.idx] === undefined"
                  class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] italic text-slate-500"
                >NULL</span>
                <span v-else>{{ formatCellDisplay(row[col.idx]) }}</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div
        v-if="inspectedDetails"
        data-testid="results-cell-inspector"
        class="shrink-0 space-y-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-mono font-bold text-tejon-navy">
              {{ t('queries.resultsCellInspectorTitle', { row: inspectedDetails.rowNumber, column: inspectedDetails.colName }) }}
            </span>
            <span
              v-if="inspectedDetails.colType"
              data-testid="results-inspector-col-type"
              class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-700 ring-1 ring-slate-200"
              :title="t('queries.resultsTypeLabel')"
            >{{ inspectedDetails.colType }}</span>
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              data-testid="results-inspector-copy-cell"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
              @click="copyInspectedCell"
            >
              <Copy class="h-3 w-3" />
              {{ t('queries.resultsCopyCellBtn') }}
            </button>
            <button
              type="button"
              data-testid="results-inspector-copy-row-json"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
              @click="copyInspectedRow('json')"
            >
              {{ t('queries.resultsCopyRowJsonBtn') }}
            </button>
            <button
              type="button"
              data-testid="results-inspector-copy-row-tsv"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
              @click="copyInspectedRow('tsv')"
            >
              {{ t('queries.resultsCopyRowTsvBtn') }}
            </button>
            <button
              type="button"
              :aria-label="t('common.close')"
              class="rounded p-1 text-slate-500 hover:bg-slate-200"
              @click="inspectedCell = null"
            >
              <X class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>
        <pre class="max-h-28 overflow-auto rounded border border-slate-200 bg-white p-2.5 font-mono text-[11px] whitespace-pre-wrap break-all text-slate-800">{{ inspectedDetails.formattedText }}</pre>
      </div>
    </div>
  </div>
</template>
