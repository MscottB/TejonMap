<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { AlertTriangle, Copy, Download, ShieldCheck, X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import {
  formatResultsCSV,
  formatResultsJSON,
  formatResultsMarkdown,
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

const ROW_PAGE_SIZE = 50
const COL_WINDOW_SIZE = 12
const MAX_DISPLAY_CELL_CHARS = 240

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

const selectedColumns = ref<string[]>([])
const rowFilter = ref('')
const rowPage = ref(1)
const colPage = ref(1)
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
    rowFilter.value = ''
    rowPage.value = 1
    colPage.value = 1
    exportNotice.value = null
    exportError.value = null
  },
  { immediate: true }
)

watch([rowFilter, selectedColumns], () => {
  rowPage.value = 1
})

watch(selectedColumns, () => {
  colPage.value = 1
})

const visibleColumnIndices = computed<Array<{ idx: number; name: string }>>(() => {
  if (!props.result) return []
  const wanted = new Set(selectedColumns.value)
  return props.result.columns
    .map((name, idx) => ({ idx, name }))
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

const totalRowPages = computed(() => Math.max(1, Math.ceil(filteredRows.value.length / ROW_PAGE_SIZE)))
const safeRowPage = computed(() => Math.min(Math.max(1, rowPage.value), totalRowPages.value))
const paginatedRows = computed(() => {
  const start = (safeRowPage.value - 1) * ROW_PAGE_SIZE
  return filteredRows.value.slice(start, start + ROW_PAGE_SIZE)
})
const rowRange = computed(() => {
  const total = filteredRows.value.length
  if (total === 0) return { start: 0, end: 0, total: 0 }
  const start = (safeRowPage.value - 1) * ROW_PAGE_SIZE + 1
  const end = Math.min(start + ROW_PAGE_SIZE - 1, total)
  return { start, end, total }
})

const totalColPages = computed(() => Math.max(1, Math.ceil(visibleColumnIndices.value.length / COL_WINDOW_SIZE)))
const safeColPage = computed(() => Math.min(Math.max(1, colPage.value), totalColPages.value))
const windowedColumns = computed(() => {
  if (visibleColumnIndices.value.length <= COL_WINDOW_SIZE) return visibleColumnIndices.value
  const start = (safeColPage.value - 1) * COL_WINDOW_SIZE
  return visibleColumnIndices.value.slice(start, start + COL_WINDOW_SIZE)
})
const colRange = computed(() => {
  const total = visibleColumnIndices.value.length
  if (total === 0) return { start: 0, end: 0, total: 0 }
  const start = (safeColPage.value - 1) * COL_WINDOW_SIZE + 1
  const end = Math.min(start + COL_WINDOW_SIZE - 1, total)
  return { start, end, total }
})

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
  fmt: 'csv' | 'json' | 'md',
  includeCsvBom = false
): { content: string; ext: string; filterName: string } {
  if (!props.result) return { content: '', ext: 'txt', filterName: 'Files' }
  if (fmt === 'csv') {
    return {
      content: formatResultsCSV(props.result.columns, filteredRows.value, selectedColumns.value, {
        includeBom: includeCsvBom,
      }),
      ext: 'csv',
      filterName: 'CSV Files (*.csv)',
    }
  }
  if (fmt === 'json') {
    return {
      content: formatResultsJSON(props.result.columns, filteredRows.value, selectedColumns.value),
      ext: 'json',
      filterName: 'JSON Files (*.json)',
    }
  }
  return {
    content: formatResultsMarkdown(props.result.columns, filteredRows.value, selectedColumns.value),
    ext: 'md',
    filterName: 'Markdown Files (*.md)',
  }
}

async function copyExport(fmt: 'csv' | 'json' | 'md'): Promise<void> {
  exportError.value = null
  const { content } = buildExportContent(fmt)
  if (!content) return
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(content)
    }
    exportNotice.value = t('queries.copiedNotice', { format: fmt.toUpperCase() })
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  }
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

async function saveExport(fmt: 'csv' | 'json' | 'md'): Promise<void> {
  exportError.value = null
  exportNotice.value = null
  const slug = (props.title || 'consulta-ro')
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/gi, '_')
    .replace(/^_+|_+$/g, '')
  const filename = `${slug || 'consulta-ro'}.${fmt}`

  const client = getApi()
  if (props.exportContext && typeof client.exportReadOnlyQueryToFile === 'function') {
    const exportId = `exp-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
    activeExportId.value = exportId
    streamingExport.value = true
    streamedRowCount.value = 0
    cleanupProgressSub()
    if (typeof client.eventsOn === 'function') {
      unsubProgress = client.eventsOn<QueryExportProgressEvent>('query_export:progress', (ev) => {
        if (ev?.export_id === exportId) {
          streamedRowCount.value = ev.row_count
        }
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
          ? t('queries.exportedTruncatedNotice', {
              rows: res.row_count,
              path: res.file_path,
              ms: res.duration_ms,
            })
          : t('queries.exportedFullNotice', {
              rows: res.row_count,
              path: res.file_path,
              ms: res.duration_ms,
            })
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
    if (savedPath) {
      exportNotice.value = t('queries.savedFileNotice', { path: savedPath })
    }
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  }
}
</script>

<template>
  <div v-if="result" data-testid="query-results-panel" class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2.5">
      <div>
        <h4 class="text-sm font-bold text-tejon-navy">{{ t('queries.resultsTitle') }}</h4>
        <p class="text-xs text-slate-500">
          {{ t('queries.resultsMeta', { rows: result.row_count, ms: result.duration_ms, db: result.database }) }}
        </p>
      </div>
      <span class="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-800">
        <ShieldCheck class="h-3.5 w-3.5" />
        {{ t('queries.resultsMaxBadge', { max: result.max_rows }) }}
      </span>
    </div>

    <div
      v-if="result.truncated"
      data-testid="query-results-truncated"
      class="flex items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900"
    >
      <AlertTriangle class="h-4 w-4 shrink-0 text-amber-600" />
      <span>{{ t('queries.resultsTruncated', { max: result.max_rows }) }}</span>
    </div>

    <div class="space-y-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <span class="font-semibold text-slate-700">
          {{ t('queries.resultsColumnsLabel', { selected: selectedColumns.length, total: result.columns.length }) }}
        </span>
        <div class="flex items-center gap-2">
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
      </div>

      <div class="flex max-h-24 flex-wrap gap-1.5 overflow-y-auto">
        <label
          v-for="col in result.columns"
          :key="col"
          class="inline-flex cursor-pointer items-center gap-1 rounded border px-2 py-0.5 font-mono text-[11px]"
          :class="
            selectedColumns.includes(col)
              ? 'border-tejon-emerald bg-emerald-50 text-tejon-emerald-dark'
              : 'border-slate-200 bg-white text-slate-500'
          "
        >
          <input
            type="checkbox"
            :checked="selectedColumns.includes(col)"
            :data-testid="`result-col-checkbox-${col}`"
            class="h-3 w-3 rounded border-slate-300 text-tejon-emerald"
            @change="toggleColumn(col)"
          />
          {{ col }}
        </label>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 pt-2">
        <input
          v-model="rowFilter"
          type="text"
          data-testid="results-row-filter"
          :placeholder="t('queries.resultsFilterPlaceholder')"
          class="w-56 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
        />

        <div class="flex flex-wrap items-center gap-1.5">
          <button
            v-for="fmt in (['csv', 'json', 'md'] as const)"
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
            v-for="fmt in (['csv', 'json', 'md'] as const)"
            :key="`save-${fmt}`"
            type="button"
            :data-testid="`results-save-${fmt}`"
            :disabled="visibleColumnIndices.length === 0 || streamingExport || Boolean(exportDisabled)"
            class="inline-flex items-center gap-1 rounded bg-tejon-navy px-2 py-1 text-[11px] font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
            @click="saveExport(fmt)"
          >
            <Download class="h-3 w-3" />
            {{ fmt.toUpperCase() }}
          </button>
        </div>
      </div>

      <p class="text-[11px] text-slate-500">{{ t('queries.exportFullHint') }}</p>
    </div>

    <div
      v-if="streamingExport"
      data-testid="results-export-progress"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs text-indigo-900"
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

    <p v-if="exportError" role="alert" class="rounded bg-red-50 px-3 py-1.5 text-xs text-red-700">{{ exportError }}</p>
    <p v-if="exportNotice" role="status" class="rounded bg-emerald-50 px-3 py-1.5 text-xs text-emerald-800">{{ exportNotice }}</p>

    <div v-if="filteredRows.length === 0" class="py-4 text-center text-xs text-slate-500">
      {{ t('queries.resultsEmpty') }}
    </div>

    <div v-else class="space-y-2">
      <div
        v-if="totalRowPages > 1 || visibleColumnIndices.length > COL_WINDOW_SIZE"
        class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-600"
      >
        <div v-if="totalRowPages > 1" data-testid="results-row-pagination" class="flex items-center gap-1.5">
          <span>{{ t('queries.resultsPageStatus', rowRange) }}</span>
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

        <div v-if="visibleColumnIndices.length > COL_WINDOW_SIZE" data-testid="results-col-pagination" class="flex items-center gap-1.5">
          <span>{{ t('queries.resultsColsWindow', colRange) }}</span>
          <button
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
            type="button"
            data-testid="results-cols-next"
            :aria-label="t('queries.resultsColsNextAria')"
            :disabled="safeColPage >= totalColPages"
            class="rounded border border-slate-300 px-2 py-0.5 font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
            @click="colPage = safeColPage + 1"
          >
            {{ t('queries.nextPage') }}
          </button>
        </div>
      </div>

      <div class="max-h-[46vh] overflow-auto rounded-lg border border-slate-200">
        <table class="min-w-full border-collapse text-left text-xs">
          <thead class="sticky top-0 bg-slate-100 text-[11px] font-semibold text-slate-700">
            <tr>
              <th v-for="col in windowedColumns" :key="col.name" class="border-b border-slate-200 px-3 py-2 font-mono">
                {{ col.name }}
              </th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100">
            <tr v-for="(row, rIdx) in paginatedRows" :key="rIdx" class="hover:bg-slate-50">
              <td v-for="col in windowedColumns" :key="`${rIdx}-${col.name}`" class="max-w-xs truncate px-3 py-1.5 font-mono text-[11px] text-slate-700">
                {{ formatCellDisplay(row[col.idx]) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
