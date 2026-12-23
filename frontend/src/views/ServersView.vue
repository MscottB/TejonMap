<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  ChevronsDownUp,
  ChevronsUpDown,
  Plus,
  Search,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import AmberOverrideModal from '../components/AmberOverrideModal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ScanOptionsModal from '../components/ScanOptionsModal.vue'
import SecurityAuditLogModal from '../components/SecurityAuditLogModal.vue'
import ServerCard from '../components/ServerCard.vue'
import ServerFormModal from '../components/ServerFormModal.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  getApi,
  type AuditStatus,
  type GrantAmberOverrideRequest,
  type SaveServerRequest,
  type ServerView,
  type StartScanRequest,
} from '../types/api'
import { extractMarkerType, type MarkerType } from '../utils/markers'

type StatusFilter = 'all' | 'green' | 'amber' | 'red' | 'none'
type SortMode = 'name' | 'attention' | 'stale'

// Cards are heavy (audit panel + script), so the list is paged instead of rendering hundreds at once.
const PAGE_SIZE = 25
// Amber blocks scanning until approved, so it goes first; green needs nothing.
const ATTENTION_RANK: Record<string, number> = { amber: 0, red: 1, '': 2, green: 3 }

const appStore = useAppStore()
const store = useServersStore()
const basket = useContextBasketStore()
const { t } = useI18n()

const showFormModal = ref(false)
const editingServer = ref<ServerView | null>(null)
const formSaving = ref(false)
const formError = ref<string | null>(null)
const globalError = ref<string | null>(null)
const globalNotice = ref<string | null>(null)

const statusFilter = ref<StatusFilter>('all')
const engineFilter = ref<'all' | ServerView['engine']>('all')
const sortMode = ref<SortMode>('name')
const searchQuery = ref('')
const visibleLimit = ref(PAGE_SIZE)

const deleteTarget = ref<ServerView | null>(null)
const deletingServer = ref(false)
const deleteDialogError = ref<string | null>(null)

const amberConfirmServerId = ref<string | null>(null)
const amberConfirmTarget = computed(() =>
  amberConfirmServerId.value
    ? store.servers.find((s) => s.id === amberConfirmServerId.value) ?? null
    : null
)
const amberConfirmSaving = ref(false)
const amberConfirmError = ref<string | null>(null)
const showAuditLogModal = ref(false)
const scanOptionsTarget = ref<ServerView | null>(null)
const scanOptionsInitialDBs = ref<string[]>([])

const ephemeralPasswords = reactive<Record<string, string>>({})
const serverErrors = reactive<Record<string, string>>({})
const serverNotices = reactive<Record<string, string>>({})
const expandedMap = reactive<Record<string, boolean>>({})
const scriptExpandedMap = reactive<Record<string, boolean>>({})

const basketFeedbackId = ref<string | null>(null)
const serverMarkers = ref<Record<string, MarkerType | ''>>({})
let basketFeedbackTimer: ReturnType<typeof setTimeout> | null = null
let loadedCatalogVersion = 0
let markersSeq = 0

async function loadServerMarkers(): Promise<void> {
  const client = getApi()
  if (typeof client.listCatalogBookmarks !== 'function') return
  const seq = ++markersSeq
  try {
    const list = (await client.listCatalogBookmarks('server', '', '', false, '')) ?? []
    if (seq !== markersSeq) return
    const next: Record<string, MarkerType | ''> = {}
    for (const bm of list) {
      const tier = extractMarkerType(bm.tags)
      if (bm.target_id && tier) next[bm.target_id] = tier
    }
    serverMarkers.value = next
  } catch {
    // Non-fatal in server list badges
  }
}

function clearAllEphemeralPasswords(): void {
  for (const key of Object.keys(ephemeralPasswords)) {
    delete ephemeralPasswords[key]
  }
}

onMounted(() => {
  store.bindScanEvents()
  loadedCatalogVersion = store.catalogVersion
  void store.fetchServers()
  void loadServerMarkers()
})

onActivated(() => {
  store.bindScanEvents()
  void loadServerMarkers()
  if (store.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = store.catalogVersion
    void store.fetchServers()
  }
})

watch(
  () => store.catalogVersion,
  () => {
    void loadServerMarkers()
  }
)

onDeactivated(() => {
  clearAllEphemeralPasswords()
})

onUnmounted(() => {
  clearAllEphemeralPasswords()
  if (basketFeedbackTimer !== null) {
    clearTimeout(basketFeedbackTimer)
    basketFeedbackTimer = null
  }
})

const statusCounts = computed(() => {
  const counts = { all: store.servers.length, green: 0, amber: 0, red: 0, none: 0 }
  for (const srv of store.servers) {
    if (srv.last_audit_status === 'green') counts.green += 1
    else if (srv.last_audit_status === 'amber') counts.amber += 1
    else if (srv.last_audit_status === 'red') counts.red += 1
    else counts.none += 1
  }
  return counts
})

const filterPills = computed<Array<{ id: StatusFilter; label: string; activeClass: string }>>(() => [
  {
    id: 'all',
    label: t('servers.filterAll', { count: statusCounts.value.all }),
    activeClass: 'border-tejon-navy bg-tejon-navy text-white',
  },
  {
    id: 'green',
    label: t('servers.filterGreen', { count: statusCounts.value.green }),
    activeClass: 'border-emerald-700 bg-emerald-700 text-white',
  },
  {
    id: 'amber',
    label: t('servers.filterAmber', { count: statusCounts.value.amber }),
    activeClass: 'border-amber-800 bg-amber-800 text-white',
  },
  {
    id: 'red',
    label: t('servers.filterRed', { count: statusCounts.value.red }),
    activeClass: 'border-red-700 bg-red-700 text-white',
  },
  {
    id: 'none',
    label: t('servers.filterNone', { count: statusCounts.value.none }),
    activeClass: 'border-slate-700 bg-slate-700 text-white',
  },
])

const filteredServers = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  return store.servers.filter((srv) => {
    const matchesStatus =
      statusFilter.value === 'all' ||
      (statusFilter.value === 'none'
        ? !srv.last_audit_status
        : srv.last_audit_status === statusFilter.value)
    if (!matchesStatus) return false
    if (engineFilter.value !== 'all' && srv.engine !== engineFilter.value) return false
    if (!needle) return true
    return (
      srv.name.toLowerCase().includes(needle) ||
      srv.host.toLowerCase().includes(needle) ||
      srv.instance_name.toLowerCase().includes(needle) ||
      srv.username.toLowerCase().includes(needle) ||
      srv.default_db.toLowerCase().includes(needle)
    )
  })
})

const sortedServers = computed(() => {
  const byName = (a: ServerView, b: ServerView) =>
    a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' })
  const scanTime = (srv: ServerView) => Date.parse(srv.last_scanned_at) || 0
  return [...filteredServers.value].sort((a, b) => {
    if (sortMode.value === 'attention') {
      const diff =
        (ATTENTION_RANK[a.last_audit_status] ?? 2) - (ATTENTION_RANK[b.last_audit_status] ?? 2)
      if (diff !== 0) return diff
    } else if (sortMode.value === 'stale') {
      const diff = scanTime(a) - scanTime(b)
      if (diff !== 0) return diff
    }
    return byName(a, b)
  })
})

const visibleServers = computed(() => sortedServers.value.slice(0, visibleLimit.value))
const hiddenCount = computed(() => sortedServers.value.length - visibleServers.value.length)

const countSummary = computed(() => {
  const params = {
    shown: visibleServers.value.length,
    matched: sortedServers.value.length,
    total: store.servers.length,
  }
  return params.matched === params.total
    ? t('servers.countSummary', params)
    : t('servers.countSummaryFiltered', params)
})

watch([statusFilter, engineFilter, sortMode, searchQuery], () => {
  visibleLimit.value = PAGE_SIZE
})

const expandableServers = computed(() =>
  filteredServers.value.filter(
    (srv) => Boolean(srv.last_audit_status || store.auditReports[srv.id] || store.roScripts[srv.id])
  )
)

const allExpanded = computed(
  () =>
    expandableServers.value.length > 0 &&
    expandableServers.value.every((srv) => Boolean(expandedMap[srv.id]))
)

function toggleExpandAll(): void {
  const target = !allExpanded.value
  for (const srv of expandableServers.value) {
    expandedMap[srv.id] = target
  }
}

function clearFilters(): void {
  statusFilter.value = 'all'
  engineFilter.value = 'all'
  searchQuery.value = ''
}

// A new server can sort onto a later page or be excluded by the filters; search for it so it is on screen.
function revealServer(srv: ServerView): void {
  const idx = sortedServers.value.findIndex((s) => s.id === srv.id)
  if (idx >= 0 && idx < visibleLimit.value) return
  clearFilters()
  searchQuery.value = srv.name
}

function formatAuditStatusLabel(status: AuditStatus): string {
  if (status === 'green') return t('serverForm.trafficGreen')
  if (status === 'amber') return t('serverForm.trafficAmber')
  if (status === 'red') return t('serverForm.trafficRed')
  return t('serverForm.trafficNone')
}

function openCreateModal(): void {
  editingServer.value = null
  formError.value = null
  showFormModal.value = true
}

function openEditModal(srv: ServerView): void {
  editingServer.value = srv
  formError.value = null
  showFormModal.value = true
}

async function handleSaveServer(req: SaveServerRequest): Promise<void> {
  formSaving.value = true
  formError.value = null
  try {
    const saved = await store.saveServer(req)
    delete serverErrors[saved.id]
    if (saved.save_password || saved.auth_mode === 'windows_sspi') {
      delete ephemeralPasswords[saved.id]
    }
    showFormModal.value = false
    if (!req.id) revealServer(saved)
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    formSaving.value = false
  }
}

function requestDelete(srv: ServerView): void {
  globalError.value = null
  deleteDialogError.value = null
  delete serverErrors[srv.id]
  deleteTarget.value = srv
}

function cancelDelete(): void {
  if (deletingServer.value) return
  deleteTarget.value = null
  deleteDialogError.value = null
}

async function confirmDelete(): Promise<void> {
  const srv = deleteTarget.value
  if (!srv) return
  deletingServer.value = true
  deleteDialogError.value = null
  globalError.value = null
  try {
    const { basketCleared } = await store.deleteServer(srv.id)
    loadedCatalogVersion = store.catalogVersion
    delete ephemeralPasswords[srv.id]
    delete serverErrors[srv.id]
    delete serverNotices[srv.id]
    delete expandedMap[srv.id]
    delete scriptExpandedMap[srv.id]
    deleteTarget.value = null
    if (basketCleared) {
      globalNotice.value = t('servers.basketClearedOnDelete')
    }
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    deleteDialogError.value = msg
    globalError.value = msg
  } finally {
    deletingServer.value = false
  }
}

async function handleAudit(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  delete serverNotices[srv.id]
  try {
    const report = await store.testAndAuditServer(srv.id, ephemeralPasswords[srv.id] ?? '')
    serverNotices[srv.id] = t('servers.noticeAuditDone', {
      status: formatAuditStatusLabel(report.status),
    })
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

async function handleScan(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  delete serverNotices[srv.id]
  try {
    await store.startScan(srv.id, ephemeralPasswords[srv.id] ?? '')
    delete ephemeralPasswords[srv.id]
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

function failedDBsForServer(srv: ServerView): string[] {
  const done = store.lastScanDone[srv.id]
  return done ? (done.failed_databases ?? []) : (srv.last_scan_failed_dbs ?? [])
}

function openScanOptions(srv: ServerView, preselectedDBs: string[] = []): void {
  delete serverErrors[srv.id]
  scanOptionsInitialDBs.value = [...preselectedDBs]
  scanOptionsTarget.value = srv
}

async function handleRetryFailedDBs(srv: ServerView, databases: string[]): Promise<void> {
  if (databases.length === 0) return
  await handleStartScanWithOptions({
    server_id: srv.id,
    ephemeral_password: ephemeralPasswords[srv.id] ?? '',
    load_profile: 'ultra_low',
    include_system_dbs: false,
    target_databases: [...databases],
    force_full_scan: true,
  })
}

async function handleStartScanWithOptions(req: StartScanRequest): Promise<void> {
  const srvId = req.server_id
  scanOptionsTarget.value = null
  delete serverErrors[srvId]
  delete serverNotices[srvId]
  try {
    await store.startScanWithOptions(req)
    delete ephemeralPasswords[srvId]
  } catch (err) {
    serverErrors[srvId] = err instanceof Error ? err.message : String(err)
  }
}

async function handlePauseScan(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.pauseScan(srv.id)
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

async function handleResumeScan(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.resumeScan(srv.id)
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

async function handleCancelScan(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.cancelScan(srv.id)
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

const amberConfirmReport = computed(() =>
  amberConfirmTarget.value ? store.auditReports[amberConfirmTarget.value.id] ?? null : null
)

function requestAmberOverride(srv: ServerView): void {
  if (appStore.enterprisePolicy.block_amber_override) {
    serverErrors[srv.id] = t('servers.amberPolicyBlockedBanner')
    return
  }
  const report = store.auditReports[srv.id]
  if (!report) {
    serverErrors[srv.id] = t('servers.amberRequiresAudit')
    return
  }
  amberConfirmError.value = null
  amberConfirmServerId.value = srv.id
}

function cancelAmberOverride(): void {
  if (amberConfirmSaving.value) return
  amberConfirmServerId.value = null
  amberConfirmError.value = null
}

async function handleGrantAmberOverride(req: GrantAmberOverrideRequest): Promise<void> {
  amberConfirmSaving.value = true
  amberConfirmError.value = null
  delete serverErrors[req.server_id]
  try {
    await store.grantAmberOverride(req)
    serverNotices[req.server_id] = t('servers.noticeOverrideOn')
    amberConfirmServerId.value = null
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    amberConfirmError.value = msg
    serverErrors[req.server_id] = msg
  } finally {
    amberConfirmSaving.value = false
  }
}

async function handleRevokeAmberOverride(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.revokeAmberOverride(srv.id)
    serverNotices[srv.id] = t('servers.noticeOverrideOff')
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

async function handleRequestAmberScript(serverID: string): Promise<void> {
  try {
    await store.fetchReadOnlyScript(serverID)
  } catch {
    // Copy button in AmberOverrideModal handles error feedback if still needed
  }
}

async function handleRefreshScript(srv: ServerView): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.fetchReadOnlyScript(srv.id)
    expandedMap[srv.id] = true
    scriptExpandedMap[srv.id] = true
    serverNotices[srv.id] = t('servers.noticeScriptRefreshed')
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
  }
}

function handleOpenScript(srv: ServerView): void {
  expandedMap[srv.id] = true
  scriptExpandedMap[srv.id] = true
  if (!store.roScripts[srv.id]) {
    void handleRefreshScript(srv)
  }
}

function isScanDisabled(srv: ServerView): boolean {
  if (srv.scanning || store.busyServerIds[srv.id]) return true
  if (
    srv.last_audit_status === 'amber' &&
    (appStore.enterprisePolicy.block_amber_override || !srv.ro_override_allowed)
  ) {
    return true
  }
  return false
}

function addServerToBasket(srv: ServerView): void {
  basket.addServers([srv.id], { [srv.id]: srv.name })
  basketFeedbackId.value = srv.id
  if (basketFeedbackTimer !== null) {
    clearTimeout(basketFeedbackTimer)
  }
  basketFeedbackTimer = setTimeout(() => {
    basketFeedbackId.value = null
    basketFeedbackTimer = null
  }, 2000)
}
</script>

<template>
  <section class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('servers.title') }}</h2>
        <p class="text-sm text-slate-600">
          {{ t('servers.subtitle') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="open-security-audit-btn"
          class="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-semibold text-tejon-navy shadow-sm transition hover:bg-slate-50"
          @click="showAuditLogModal = true"
        >
          <ShieldCheck class="h-4 w-4 text-tejon-emerald-dark" />
          {{ t('servers.auditLogBtn') }}
        </button>
        <button
          type="button"
          data-testid="add-server-btn"
          class="inline-flex items-center gap-2 rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-[#07663E]"
          @click="openCreateModal"
        >
          <Plus class="h-4 w-4" />
          {{ t('servers.addBtn') }}
        </button>
      </div>
    </header>

    <div
      v-if="globalError || store.error"
      role="alert"
      data-testid="servers-global-error"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-xs text-red-800"
    >
      <span>{{ globalError || store.error }}</span>
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          class="shrink-0 rounded border border-red-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-800 hover:bg-red-100"
          @click="appStore.openHelpSection('servers')"
        >
          {{ t('nav.help') }}
        </button>
        <button
          type="button"
          class="rounded p-1 text-red-700 hover:bg-red-100"
          :aria-label="t('servers.dismissError')"
          :title="t('servers.dismissError')"
          @click="globalError = null; store.error = null"
        >
          <X class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>

    <div
      v-if="globalNotice"
      role="status"
      data-testid="servers-global-notice"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-900"
    >
      <span>{{ globalNotice }}</span>
      <button
        type="button"
        class="rounded p-1 text-emerald-800 hover:bg-emerald-100"
        :aria-label="t('common.close')"
        :title="t('common.close')"
        @click="globalNotice = null"
      >
        <X class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>

    <div
      v-if="store.servers.length > 0"
      data-testid="servers-toolbar"
      class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3 shadow-sm"
    >
      <div role="group" :aria-label="t('servers.filterStatusAria')" class="flex flex-wrap items-center gap-1.5">
        <button
          v-for="pill in filterPills"
          :key="pill.id"
          type="button"
          :data-testid="`servers-filter-${pill.id}`"
          :aria-pressed="statusFilter === pill.id"
          class="rounded-full border px-2.5 py-1 text-[11px] font-semibold transition"
          :class="
            statusFilter === pill.id
              ? pill.activeClass
              : 'border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100'
          "
          @click="statusFilter = pill.id"
        >
          {{ pill.label }}
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-[180px] flex-1 sm:flex-initial">
          <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
          <!-- type="search" gives a native clear button and Esc-to-clear -->
          <input
            v-model="searchQuery"
            type="search"
            data-testid="servers-search-input"
            :placeholder="t('servers.searchPlaceholder')"
            :aria-label="t('servers.searchPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none sm:w-64"
          />
        </div>

        <select
          v-model="engineFilter"
          data-testid="servers-engine-filter"
          :aria-label="t('servers.filterEngineAria')"
          class="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="all">{{ t('servers.engineAll') }}</option>
          <option value="mssql">{{ t('servers.engineMssql') }}</option>
          <option value="postgres">{{ t('serverForm.enginePostgres') }}</option>
          <option value="mysql">{{ t('serverForm.engineMysql') }}</option>
          <option value="mariadb">{{ t('serverForm.engineMariadb') }}</option>
        </select>

        <select
          v-model="sortMode"
          data-testid="servers-sort-select"
          :aria-label="t('servers.sortAria')"
          class="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="name">{{ t('servers.sortName') }}</option>
          <option value="attention">{{ t('servers.sortAttention') }}</option>
          <option value="stale">{{ t('servers.sortStale') }}</option>
        </select>

        <button
          v-if="expandableServers.length > 0"
          type="button"
          data-testid="servers-toggle-all-btn"
          :aria-expanded="allExpanded"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="toggleExpandAll"
        >
          <ChevronsDownUp v-if="allExpanded" class="h-3.5 w-3.5" />
          <ChevronsUpDown v-else class="h-3.5 w-3.5" />
          {{ allExpanded ? t('servers.collapseAllDetails') : t('servers.expandAllDetails') }}
        </button>
      </div>

      <p data-testid="servers-count-summary" role="status" class="w-full text-[11px] text-slate-500">
        {{ countSummary }}
      </p>
    </div>

    <div
      v-if="!store.loading && store.servers.length === 0"
      class="rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center"
    >
      <ShieldCheck class="mx-auto h-10 w-10 text-tejon-emerald" />
      <h3 class="mt-3 text-base font-semibold text-tejon-navy">{{ t('servers.emptyTitle') }}</h3>
      <p class="mt-1 text-sm text-slate-500">
        {{ t('servers.emptyDesc') }}
      </p>
      <button
        type="button"
        class="mt-4 inline-flex items-center gap-2 rounded-lg bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800"
        @click="openCreateModal"
      >
        <Plus class="h-4 w-4" />
        {{ t('servers.emptyBtn') }}
      </button>
    </div>

    <div
      v-else-if="!store.loading && filteredServers.length === 0"
      class="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-xs text-slate-600"
    >
      <p class="font-medium">{{ t('servers.noFilterMatches') }}</p>
      <button
        type="button"
        data-testid="servers-clear-filters-btn"
        class="mt-3 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50"
        @click="clearFilters"
      >
        {{ t('servers.clearFilters') }}
      </button>
    </div>

    <div class="space-y-3.5">
      <ServerCard
        v-for="srv in visibleServers"
        :key="srv.id"
        :server="srv"
        :report="store.auditReports[srv.id] ?? null"
        :script-text="store.roScripts[srv.id] ?? ''"
        :busy="Boolean(store.busyServerIds[srv.id])"
        :scan-disabled="isScanDisabled(srv)"
        :block-amber-override="appStore.enterprisePolicy.block_amber_override"
        :require-tls-strict="appStore.enterprisePolicy.require_tls_strict"
        :scan-progress="store.scanProgress[srv.id]"
        :scan-warnings="store.scanWarnings[srv.id]"
        :last-scan-done="store.lastScanDone[srv.id]"
        :scan-error="store.scanErrors[srv.id] ?? null"
        :server-note="store.serverNotes[srv.id]"
        :server-marker="serverMarkers[srv.id] ?? ''"
        :ephemeral-password="ephemeralPasswords[srv.id] ?? ''"
        :server-error="serverErrors[srv.id] ?? null"
        :server-notice="serverNotices[srv.id] ?? null"
        :basket-count="basket.totalCount"
        :just-added-basket="basketFeedbackId === srv.id"
        :expanded="Boolean(expandedMap[srv.id])"
        :script-expanded="Boolean(scriptExpandedMap[srv.id])"
        @audit="handleAudit(srv)"
        @scan="handleScan(srv)"
        @open-scan-options="openScanOptions(srv)"
        @retry-failed-dbs="(dbs) => handleRetryFailedDBs(srv, dbs)"
        @review-failed-dbs="(dbs) => openScanOptions(srv, dbs)"
        @pause-scan="handlePauseScan(srv)"
        @resume-scan="handleResumeScan(srv)"
        @cancel-scan="handleCancelScan(srv)"
        @edit="openEditModal(srv)"
        @delete="requestDelete(srv)"
        @add-basket="addServerToBasket(srv)"
        @open-logbook="appStore.openInLogbook({ kind: 'server', serverId: srv.id })"
        @open-map="appStore.setActiveTab('map')"
        @open-explorer="appStore.setActiveTab('explorer')"
        @open-queries="appStore.openQueriesForServer(srv.id)"
        @request-amber-override="requestAmberOverride(srv)"
        @revoke-amber-override="handleRevokeAmberOverride(srv)"
        @refresh-script="handleRefreshScript(srv)"
        @open-help="appStore.openHelpSection('servers')"
        @open-script="handleOpenScript(srv)"
        @dismiss-error="delete serverErrors[srv.id]"
        @dismiss-notice="delete serverNotices[srv.id]"
        @update:ephemeral-password="(val) => { ephemeralPasswords[srv.id] = val }"
        @update:expanded="(val) => { expandedMap[srv.id] = val }"
      />

      <div v-if="hiddenCount > 0" class="text-center">
        <button
          type="button"
          data-testid="servers-show-more-btn"
          class="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-semibold text-tejon-navy shadow-sm hover:bg-slate-50"
          @click="visibleLimit += PAGE_SIZE"
        >
          {{ t('servers.showMore', { count: Math.min(PAGE_SIZE, hiddenCount), remaining: hiddenCount }) }}
        </button>
      </div>
    </div>

    <ServerFormModal
      :open="showFormModal"
      :server="editingServer"
      :saving="formSaving"
      :error="formError"
      @close="showFormModal = false"
      @save="handleSaveServer"
    />

    <ConfirmDialog
      :open="Boolean(deleteTarget)"
      :title="t('servers.deleteModalTitle')"
      :confirm-label="deletingServer ? t('servers.deleting') : t('servers.deleteModalTitle')"
      :loading="deletingServer"
      :error="deleteDialogError"
      variant="danger"
      test-id="delete-server-modal"
      confirm-test-id="confirm-delete-server-btn"
      cancel-test-id="cancel-delete-server-btn"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    >
      <div v-if="deleteTarget" class="space-y-2 text-xs text-slate-700">
        <p>
          {{ t('servers.deleteConfirmQuestion') }}
          <strong class="text-tejon-navy">{{ deleteTarget.name }}</strong>?
        </p>
        <p class="rounded-lg border border-red-200 bg-red-50 p-3 text-red-800">
          {{ t('servers.deleteCascadeWarn') }}
        </p>
      </div>
    </ConfirmDialog>

    <AmberOverrideModal
      :open="Boolean(amberConfirmTarget)"
      :server="amberConfirmTarget"
      :report="amberConfirmReport"
      :script-text="amberConfirmTarget ? store.roScripts[amberConfirmTarget.id] ?? '' : ''"
      :require-ticket="appStore.enterprisePolicy.require_ticket_for_amber"
      :loading="amberConfirmSaving"
      :error="amberConfirmError"
      @close="cancelAmberOverride"
      @submit="handleGrantAmberOverride"
      @request-script="handleRequestAmberScript"
    />

    <ScanOptionsModal
      :open="Boolean(scanOptionsTarget)"
      :server="scanOptionsTarget"
      :ephemeral-password="scanOptionsTarget ? ephemeralPasswords[scanOptionsTarget.id] ?? '' : ''"
      :failed-databases="scanOptionsTarget ? failedDBsForServer(scanOptionsTarget) : []"
      :initial-selected-databases="scanOptionsInitialDBs"
      @close="scanOptionsTarget = null; scanOptionsInitialDBs = []"
      @start="handleStartScanWithOptions"
    />

    <SecurityAuditLogModal
      :open="showAuditLogModal"
      :servers="store.servers"
      @close="showAuditLogModal = false"
    />
  </section>
</template>
