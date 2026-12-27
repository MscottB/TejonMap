<script setup lang="ts">
import { Archive, Calendar, Database, Eye, GitCompareArrows, History, Pencil, Plus, Search, Trash2, X } from 'lucide-vue-next'
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import BaselineComparePanel, { type ComparePreset } from '../components/BaselineComparePanel.vue'
import BaselineCreateModal from '../components/BaselineCreateModal.vue'
import BaselineDiffReport from '../components/BaselineDiffReport.vue'
import BaselineEditModal from '../components/BaselineEditModal.vue'
import BaselineInspector from '../components/BaselineInspector.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  api,
  type BaselineDetail,
  type BaselineRecord,
  type CompareBaselinesRequest,
  type DiffReport,
  type ServerView,
} from '../types/api'
import {
  BASELINE_CATEGORIES,
  baselineCategoryBadgeClass,
  baselineCategoryKey,
  formatBaselineBytes,
  formatBaselineDate,
  localDateBoundToRFC3339,
  shortHash,
} from '../utils/baselines'

const appStore = useAppStore()
const basketStore = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const servers = ref<ServerView[]>([])
const baselines = ref<BaselineRecord[]>([])
const allBaselines = ref<BaselineRecord[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const serversError = ref<string | null>(null)

const filterServerId = ref('')
const filterCategory = ref('')
const searchQuery = ref('')
const filterDateFrom = ref('')
const filterDateTo = ref('')

const showCreateModal = ref(false)
const createInitialServerId = ref('')
const createInitialDatabaseId = ref('')

const activeDetail = ref<BaselineDetail | null>(null)
const loadingDetail = ref(false)
const editTarget = ref<BaselineRecord | null>(null)
const deleteTarget = ref<BaselineRecord | null>(null)
const deleting = ref(false)

const activeMode = ref<'baselines' | 'compare'>('baselines')
const comparePreset = ref<ComparePreset | null>(null)
const lastCompareReq = ref<CompareBaselinesRequest | null>(null)
const diffReport = ref<DiffReport | null>(null)
const comparing = ref(false)
const exportingDiff = ref(false)
const notice = ref<string | null>(null)
const warningNotice = ref<string | null>(null)

const hasFilters = computed(() =>
  Boolean(
    filterServerId.value ||
      filterCategory.value ||
      searchQuery.value.trim() ||
      filterDateFrom.value ||
      filterDateTo.value
  )
)

function toLocalISODate(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

function dateRangeForDays(days: number): { from: string; to: string } {
  const end = new Date()
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - (days - 1))
  return { from: toLocalISODate(start), to: toLocalISODate(end) }
}

const activeDatePreset = computed<'7d' | '30d' | ''>(() => {
  if (!filterDateFrom.value || !filterDateTo.value) return ''
  const r7 = dateRangeForDays(7)
  if (filterDateFrom.value === r7.from && filterDateTo.value === r7.to) return '7d'
  const r30 = dateRangeForDays(30)
  if (filterDateFrom.value === r30.from && filterDateTo.value === r30.to) return '30d'
  return ''
})

function toggleDatePreset(days: 7 | 30): void {
  const key = days === 7 ? '7d' : '30d'
  if (activeDatePreset.value === key) {
    filterDateFrom.value = ''
    filterDateTo.value = ''
    return
  }
  const range = dateRangeForDays(days)
  filterDateFrom.value = range.from
  filterDateTo.value = range.to
}

let serversLoadPromise: Promise<void> | null = null
let compareSeq = 0
let baselinesSeq = 0

async function loadServers(): Promise<void> {
  if (serversLoadPromise) return serversLoadPromise
  serversLoadPromise = (async () => {
    try {
      const list = (await api.listServers()) ?? []
      servers.value = list
      serversError.value = null
    } catch (err) {
      servers.value = []
      serversError.value = err instanceof Error ? err.message : String(err)
    } finally {
      serversLoadPromise = null
    }
  })()
  return serversLoadPromise
}

async function loadBaselines(): Promise<void> {
  const seq = ++baselinesSeq
  loading.value = true
  error.value = null
  try {
    const filtered =
      (await api.listDatabaseBaselines({
        server_id: filterServerId.value || undefined,
        category: filterCategory.value || undefined,
        search: searchQuery.value.trim() || undefined,
        created_from: filterDateFrom.value ? localDateBoundToRFC3339(filterDateFrom.value, false) : undefined,
        created_to: filterDateTo.value ? localDateBoundToRFC3339(filterDateTo.value, true) : undefined,
      })) ?? []
    if (seq !== baselinesSeq) return
    baselines.value = filtered
    if (!hasFilters.value) {
      allBaselines.value = filtered
    } else if (allBaselines.value.length === 0) {
      const full = (await api.listDatabaseBaselines({})) ?? filtered
      if (seq !== baselinesSeq) return
      allBaselines.value = full
    }
  } catch (err) {
    if (seq !== baselinesSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === baselinesSeq) {
      loading.value = false
    }
  }
}

function consumeCaptureIntent(): void {
  const intent = appStore.consumePendingBaselineCapture()
  if (!intent) return
  createInitialServerId.value = intent.serverId
  createInitialDatabaseId.value = intent.databaseId
  showCreateModal.value = true
}

function openCreateFresh(): void {
  warningNotice.value = null
  createInitialServerId.value = filterServerId.value || ''
  createInitialDatabaseId.value = ''
  showCreateModal.value = true
}

function compareBaselineWithCurrent(rec: BaselineRecord): void {
  activeDetail.value = null
  activeMode.value = 'compare'
  comparePreset.value = rec.database_id
    ? {
        leftKind: 'baseline',
        leftId: rec.id,
        rightKind: 'current_db',
        rightServerId: rec.server_id,
        rightId: rec.database_id,
        autoRun: true,
      }
    : {
        leftKind: 'baseline',
        leftId: rec.id,
        rightKind: 'current_db',
        rightId: '',
        autoRun: false,
      }
}

async function handleRunCompare(req: CompareBaselinesRequest): Promise<void> {
  const seq = ++compareSeq
  comparing.value = true
  error.value = null
  notice.value = null
  const reqCopy: CompareBaselinesRequest = { ...req, options: { ...req.options } }
  try {
    const report = await api.compareDatabaseStates(reqCopy)
    if (seq !== compareSeq) return
    lastCompareReq.value = reqCopy
    diffReport.value = report
  } catch (err) {
    if (seq !== compareSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === compareSeq) {
      comparing.value = false
    }
  }
}

async function handleExportDiff(format: 'markdown' | 'html' | 'json'): Promise<void> {
  if (!lastCompareReq.value || !diffReport.value) return
  exportingDiff.value = true
  error.value = null
  notice.value = null
  try {
    const content = await api.formatDiffReport({
      ...lastCompareReq.value,
      format,
      redact_hosts: appStore.enterprisePolicy.enforce_host_redaction,
    })
    const ext = format === 'markdown' ? 'md' : format
    const filterName =
      format === 'markdown' ? 'Markdown (*.md)' : format === 'html' ? 'HTML Report (*.html)' : 'JSON (*.json)'
    const slug = `${diffReport.value.left.database_name}-vs-${diffReport.value.right.database_name}`
      .replace(/[^a-zA-Z0-9_-]+/g, '_')
      .slice(0, 64)
    const savedPath = await api.saveTextExportFile(
      `tejonmap-diff-${slug}.${ext}`,
      filterName,
      `*.${ext}`,
      content
    )
    if (savedPath) {
      notice.value = t('history.exportSavedNotice', { path: savedPath })
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    exportingDiff.value = false
  }
}

async function handleSendDiffToAI(): Promise<void> {
  if (!lastCompareReq.value || !diffReport.value) return
  exportingDiff.value = true
  error.value = null
  notice.value = null
  try {
    const snippet = await api.formatDiffReport({
      ...lastCompareReq.value,
      format: 'ai_markdown',
      redact_hosts: true,
    })
    const title = `${diffReport.value.left.database_name} → ${diffReport.value.right.database_name}`
    basketStore.setAttachedDiffContext(title, snippet)
    appStore.setActiveTab('context')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    exportingDiff.value = false
  }
}

async function openInspector(rec: BaselineRecord): Promise<void> {
  loadingDetail.value = true
  error.value = null
  try {
    activeDetail.value = await api.getDatabaseBaseline(rec.id)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingDetail.value = false
  }
}

function handleCreated(rec: BaselineRecord, warning?: string): void {
  showCreateModal.value = false
  warningNotice.value = warning || null
  baselines.value = [rec, ...baselines.value.filter((b) => b.id !== rec.id)]
  allBaselines.value = [rec, ...allBaselines.value.filter((b) => b.id !== rec.id)]
}

function handleUpdated(rec: BaselineRecord): void {
  editTarget.value = null
  baselines.value = baselines.value.map((b) => (b.id === rec.id ? rec : b))
  allBaselines.value = allBaselines.value.map((b) => (b.id === rec.id ? rec : b))
  if (activeDetail.value?.baseline.id === rec.id) {
    activeDetail.value = { ...activeDetail.value, baseline: rec }
  }
}

async function confirmDelete(): Promise<void> {
  if (!deleteTarget.value) return
  deleting.value = true
  error.value = null
  const id = deleteTarget.value.id
  try {
    await api.deleteDatabaseBaseline(id)
    baselines.value = baselines.value.filter((b) => b.id !== id)
    allBaselines.value = allBaselines.value.filter((b) => b.id !== id)
    if (activeDetail.value?.baseline.id === id) {
      activeDetail.value = null
    }
    if (comparePreset.value?.leftId === id || comparePreset.value?.rightId === id) {
      comparePreset.value = null
    }
    if (lastCompareReq.value?.left_id === id || lastCompareReq.value?.right_id === id) {
      lastCompareReq.value = null
      diffReport.value = null
    }
    deleteTarget.value = null
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    deleting.value = false
  }
}

function clearFilters(): void {
  filterServerId.value = ''
  filterCategory.value = ''
  searchQuery.value = ''
  filterDateFrom.value = ''
  filterDateTo.value = ''
}

onMounted(async () => {
  await loadServers()
  await loadBaselines()
  consumeCaptureIntent()
})

onActivated(async () => {
  await loadServers()
  void loadBaselines()
  consumeCaptureIntent()
})

watch([filterServerId, filterCategory, searchQuery, filterDateFrom, filterDateTo], () => {
  void loadBaselines()
})

watch(
  () => appStore.pendingBaselineCapture,
  (intent) => {
    if (intent) {
      void loadServers().then(() => consumeCaptureIntent())
    }
  }
)

watch(
  () => [appStore.activeWorkspaceId, serversStore.catalogVersion],
  () => {
    compareSeq++
    baselinesSeq++
    activeDetail.value = null
    diffReport.value = null
    comparePreset.value = null
    lastCompareReq.value = null
    warningNotice.value = null
    void loadServers()
    void loadBaselines()
  }
)
</script>

<template>
  <section data-testid="history-view" class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <div class="flex items-center gap-2">
          <History class="h-5 w-5 text-tejon-emerald-dark" />
          <h2 class="text-xl font-bold text-tejon-navy">{{ t('history.title') }}</h2>
        </div>
        <p class="mt-0.5 text-sm text-slate-600">{{ t('history.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div
          role="tablist"
          class="flex items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-xs"
        >
          <button
            type="button"
            role="tab"
            data-testid="history-mode-baselines"
            :aria-selected="activeMode === 'baselines'"
            class="rounded-lg px-3 py-1.5 font-semibold transition"
            :class="activeMode === 'baselines' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeMode = 'baselines'"
          >
            {{ t('history.modeBaselines') }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="history-mode-compare"
            :aria-selected="activeMode === 'compare'"
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
            :class="activeMode === 'compare' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeDetail = null; activeMode = 'compare'"
          >
            <GitCompareArrows class="h-3.5 w-3.5" />
            {{ t('history.modeCompare') }}
          </button>
        </div>

        <button
          type="button"
          data-testid="new-baseline-btn"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-2 text-xs font-semibold text-white shadow-xs hover:bg-slate-800"
          @click="openCreateFresh"
        >
          <Plus class="h-4 w-4" />
          {{ t('history.newBaselineBtn') }}
        </button>
      </div>
    </header>

    <p v-if="error || serversError" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs text-red-700">
      {{ error || serversError }}
    </p>

    <p v-if="notice" data-testid="history-notice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-xs text-emerald-800">
      {{ notice }}
    </p>

    <div
      v-if="warningNotice"
      data-testid="history-warning-banner"
      role="status"
      class="flex items-start justify-between gap-2 rounded-lg border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-950"
    >
      <p class="leading-snug">{{ warningNotice }}</p>
      <button
        type="button"
        data-testid="history-warning-dismiss-btn"
        :aria-label="t('common.close')"
        class="shrink-0 rounded p-0.5 text-amber-800 hover:bg-amber-100"
        @click="warningNotice = null"
      >
        <X class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>

    <template v-if="activeMode === 'compare'">
      <BaselineComparePanel
        :servers="servers"
        :baselines="allBaselines"
        :loading="comparing"
        :preset="comparePreset"
        @run="handleRunCompare"
        @preset-consumed="comparePreset = null"
      />
      <BaselineDiffReport
        v-if="diffReport"
        :report="diffReport"
        :exporting="exportingDiff"
        @export="handleExportDiff"
        @send-to-ai="handleSendDiffToAI"
      />
      <p
        v-else
        data-testid="compare-empty-prompt"
        class="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-xs text-slate-500"
      >
        {{ t('history.comparePromptEmpty') }}
      </p>
    </template>

    <BaselineInspector
      v-else-if="activeDetail"
      :detail="activeDetail"
      @back="activeDetail = null"
    />

    <template v-else>
      <div class="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 bg-white p-3 shadow-xs">
        <div class="relative min-w-[200px] flex-1">
          <Search class="pointer-events-none absolute top-2.5 left-2.5 h-3.5 w-3.5 text-slate-400" />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="history-search-input"
            :placeholder="t('history.searchPlaceholder')"
            class="w-full rounded-lg border border-slate-300 py-1.5 pr-3 pl-8 text-xs focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <select
          v-model="filterServerId"
          data-testid="history-filter-server"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="">{{ t('history.filterServerAll') }}</option>
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">
            {{ srv.name }}
          </option>
        </select>

        <select
          v-model="filterCategory"
          data-testid="history-filter-category"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="">{{ t('history.filterCategoryAll') }}</option>
          <option v-for="cat in BASELINE_CATEGORIES" :key="cat" :value="cat">
            {{ t(baselineCategoryKey(cat) as never) }}
          </option>
        </select>

        <button
          v-if="hasFilters"
          type="button"
          data-testid="history-clear-filters"
          class="rounded-lg border border-slate-300 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
          @click="clearFilters"
        >
          {{ t('history.clearFilters') }}
        </button>

        <div class="flex w-full flex-wrap items-center gap-2 border-t border-slate-100 pt-2 text-xs">
          <span class="inline-flex items-center gap-1 font-semibold text-slate-500">
            <Calendar class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            {{ t('history.filterDateFrom') }}
          </span>
          <input
            v-model="filterDateFrom"
            type="date"
            data-testid="history-filter-date-from"
            :aria-label="t('history.filterDateFrom')"
            class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          />
          <span class="font-semibold text-slate-500">{{ t('history.filterDateTo') }}</span>
          <input
            v-model="filterDateTo"
            type="date"
            data-testid="history-filter-date-to"
            :aria-label="t('history.filterDateTo')"
            class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
          />
          <button
            type="button"
            data-testid="history-preset-7d"
            class="rounded-full border px-2.5 py-1 text-[11px] font-semibold transition"
            :class="
              activeDatePreset === '7d'
                ? 'border-tejon-navy bg-tejon-navy text-white'
                : 'border-slate-300 bg-slate-50 text-slate-700 hover:bg-slate-100'
            "
            @click="toggleDatePreset(7)"
          >
            {{ t('history.presetLast7Days') }}
          </button>
          <button
            type="button"
            data-testid="history-preset-30d"
            class="rounded-full border px-2.5 py-1 text-[11px] font-semibold transition"
            :class="
              activeDatePreset === '30d'
                ? 'border-tejon-navy bg-tejon-navy text-white'
                : 'border-slate-300 bg-slate-50 text-slate-700 hover:bg-slate-100'
            "
            @click="toggleDatePreset(30)"
          >
            {{ t('history.presetLast30Days') }}
          </button>
        </div>
      </div>

      <p
        v-if="loading && baselines.length === 0"
        class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500"
      >
        {{ t('history.loading') }}
      </p>

      <div
        v-else-if="baselines.length === 0"
        data-testid="history-empty-state"
        class="rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center"
      >
        <History class="mx-auto h-8 w-8 text-slate-400" />
        <h3 class="mt-2 text-sm font-bold text-tejon-navy">
          {{ hasFilters ? t('history.emptyFiltered') : t('history.emptyTitle') }}
        </h3>
        <p v-if="!hasFilters" class="mx-auto mt-1 max-w-md text-xs text-slate-600">
          {{ t('history.emptyBody') }}
        </p>
        <button
          v-if="!hasFilters"
          type="button"
          class="mt-4 inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-2 text-xs font-semibold text-white hover:bg-slate-800"
          @click="openCreateFresh"
        >
          <Plus class="h-3.5 w-3.5" />
          {{ t('history.newBaselineBtn') }}
        </button>
      </div>

      <div v-else class="space-y-2.5">
        <article
          v-for="rec in baselines"
          :key="rec.id"
          :data-testid="`baseline-card-${rec.id}`"
          class="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs transition hover:border-slate-300"
        >
          <div class="min-w-0 flex-1 space-y-1.5">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="text-sm font-bold text-tejon-navy">{{ rec.label }}</h3>
              <span
                class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                :class="baselineCategoryBadgeClass(rec.category)"
              >
                {{ t(baselineCategoryKey(rec.category) as never) }}
              </span>
              <span
                v-if="!rec.database_id"
                class="inline-flex items-center gap-1 rounded border border-slate-300 bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600"
              >
                <Archive class="h-3 w-3" />
                {{ t('history.archivedBadge') }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-slate-600">
              <span class="inline-flex items-center gap-1 font-medium text-slate-800">
                <Database class="h-3.5 w-3.5 text-sky-600" />
                {{ rec.server_name }} / {{ rec.database_name }}
                <span class="uppercase text-slate-500">({{ rec.engine }})</span>
              </span>
              <span>{{ formatBaselineDate(rec.created_at) }}</span>
              <span class="font-mono text-[11px] text-slate-500">
                {{ t('history.hashLabel') }}: #{{ shortHash(rec.schema_hash) }}
              </span>
              <span class="text-[11px] text-slate-500">
                {{ t('history.sizeLabel', { size: formatBaselineBytes(rec.payload_bytes) }) }}
              </span>
            </div>

            <p class="text-[11px] text-slate-500">
              {{
                t('history.countsSummary', {
                  tables: rec.summary.tables,
                  views: rec.summary.views,
                  routines: rec.summary.routines,
                  permissions: rec.summary.permissions,
                })
              }}
            </p>

            <p v-if="rec.notes" class="line-clamp-2 text-xs text-slate-700">{{ rec.notes }}</p>
          </div>

          <div class="flex shrink-0 flex-wrap items-center gap-1.5">
            <button
              type="button"
              :data-testid="`baseline-compare-current-${rec.id}`"
              class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald/60 bg-emerald-50/70 px-2.5 py-1.5 text-xs font-semibold text-tejon-emerald-dark hover:bg-emerald-100/80"
              @click="compareBaselineWithCurrent(rec)"
            >
              <GitCompareArrows class="h-3.5 w-3.5" />
              {{ rec.database_id ? t('history.compareWithCurrentBtn') : t('history.compareBtn') }}
            </button>
            <button
              type="button"
              :data-testid="`baseline-inspect-${rec.id}`"
              :disabled="loadingDetail"
              class="inline-flex items-center gap-1 rounded-lg bg-tejon-navy px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
              @click="openInspector(rec)"
            >
              <Eye class="h-3.5 w-3.5" />
              {{ t('history.inspectBtn') }}
            </button>
            <button
              type="button"
              :data-testid="`baseline-edit-${rec.id}`"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              @click="editTarget = rec"
            >
              <Pencil class="h-3.5 w-3.5" />
              {{ t('history.editMetaBtn') }}
            </button>
            <button
              type="button"
              :data-testid="`baseline-delete-${rec.id}`"
              :aria-label="t('history.deleteTitle')"
              :title="t('history.deleteTitle')"
              class="inline-flex items-center gap-1 rounded-lg border border-red-200 bg-white px-2 py-1.5 text-xs font-semibold text-red-700 hover:bg-red-50"
              @click="deleteTarget = rec; error = null"
            >
              <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        </article>
      </div>
    </template>

    <BaselineCreateModal
      :open="showCreateModal"
      :servers="servers"
      :initial-server-id="createInitialServerId"
      :initial-database-id="createInitialDatabaseId"
      @close="showCreateModal = false"
      @created="handleCreated"
    />

    <BaselineEditModal
      :baseline="editTarget"
      @close="editTarget = null"
      @updated="handleUpdated"
    />

    <ConfirmDialog
      :open="Boolean(deleteTarget)"
      :title="t('history.deleteTitle')"
      :message="
        deleteTarget
          ? t('history.deleteBody', {
              label: deleteTarget.label,
              server: deleteTarget.server_name,
              db: deleteTarget.database_name,
            })
          : ''
      "
      :confirm-label="t('history.deleteConfirmBtn')"
      :loading="deleting"
      :error="error"
      variant="danger"
      test-id="baseline-delete-modal"
      confirm-test-id="confirm-delete-baseline-btn"
      cancel-test-id="cancel-delete-baseline-btn"
      @confirm="confirmDelete"
      @cancel="deleteTarget = null; error = null"
    />
  </section>
</template>
