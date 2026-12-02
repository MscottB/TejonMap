<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import {
  ChevronsDownUp,
  ChevronsUpDown,
  Plus,
  Search,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import ServerCard from '../components/ServerCard.vue'
import ServerFormModal from '../components/ServerFormModal.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import type { AuditStatus, SaveServerRequest, ServerView } from '../types/api'

type StatusFilter = 'all' | 'green' | 'amber' | 'red' | 'none'

const appStore = useAppStore()
const store = useServersStore()
const basket = useContextBasketStore()
const { t } = useI18n()

const showFormModal = ref(false)
const editingServer = ref<ServerView | null>(null)
const formSaving = ref(false)
const formError = ref<string | null>(null)
const globalError = ref<string | null>(null)

const statusFilter = ref<StatusFilter>('all')
const searchQuery = ref('')

const deleteTarget = ref<ServerView | null>(null)
const deletingServer = ref(false)
const deleteModalRef = ref<HTMLElement | null>(null)

const ephemeralPasswords = reactive<Record<string, string>>({})
const serverErrors = reactive<Record<string, string>>({})
const serverNotices = reactive<Record<string, string>>({})
const expandedMap = reactive<Record<string, boolean>>({})
const scriptExpandedMap = reactive<Record<string, boolean>>({})

const basketFeedbackId = ref<string | null>(null)
let basketFeedbackTimer: ReturnType<typeof setTimeout> | null = null

useModalA11y({
  open: () => Boolean(deleteTarget.value),
  containerRef: deleteModalRef,
  dismissible: () => !deletingServer.value,
  onClose: cancelDelete,
})

onMounted(() => {
  store.bindScanEvents()
  void store.fetchServers()
})

onUnmounted(() => {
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
    activeClass: 'border-emerald-600 bg-emerald-600 text-white',
  },
  {
    id: 'amber',
    label: t('servers.filterAmber', { count: statusCounts.value.amber }),
    activeClass: 'border-amber-600 bg-amber-600 text-white',
  },
  {
    id: 'red',
    label: t('servers.filterRed', { count: statusCounts.value.red }),
    activeClass: 'border-red-600 bg-red-600 text-white',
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
    if (!needle) return true
    return (
      srv.name.toLowerCase().includes(needle) ||
      srv.host.toLowerCase().includes(needle) ||
      srv.engine.toLowerCase().includes(needle) ||
      srv.username.toLowerCase().includes(needle) ||
      srv.default_db.toLowerCase().includes(needle)
    )
  })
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
  searchQuery.value = ''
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
    showFormModal.value = false
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    formSaving.value = false
  }
}

function requestDelete(srv: ServerView): void {
  globalError.value = null
  delete serverErrors[srv.id]
  deleteTarget.value = srv
}

function cancelDelete(): void {
  if (deletingServer.value) return
  deleteTarget.value = null
}

async function confirmDelete(): Promise<void> {
  const srv = deleteTarget.value
  if (!srv) return
  deletingServer.value = true
  globalError.value = null
  try {
    await store.deleteServer(srv.id)
    delete ephemeralPasswords[srv.id]
    delete serverErrors[srv.id]
    delete serverNotices[srv.id]
    delete expandedMap[srv.id]
    delete scriptExpandedMap[srv.id]
    deleteTarget.value = null
  } catch (err) {
    globalError.value = err instanceof Error ? err.message : String(err)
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

async function handleToggleOverride(srv: ServerView, allowed: boolean): Promise<void> {
  delete serverErrors[srv.id]
  try {
    await store.toggleROOverride(srv, allowed)
    serverNotices[srv.id] = allowed ? t('servers.noticeOverrideOn') : t('servers.noticeOverrideOff')
  } catch (err) {
    serverErrors[srv.id] = err instanceof Error ? err.message : String(err)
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
  if (srv.last_audit_status === 'amber' && !srv.ro_override_allowed) return true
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
      <button
        type="button"
        data-testid="add-server-btn"
        class="inline-flex items-center gap-2 rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-[#07663E]"
        @click="openCreateModal"
      >
        <Plus class="h-4 w-4" />
        {{ t('servers.addBtn') }}
      </button>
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
          @click="appStore.showHelpModal = true"
        >
          {{ t('nav.help') }}
        </button>
        <button
          type="button"
          class="rounded p-1 text-red-700 hover:bg-red-100"
          :title="t('servers.dismissError')"
          @click="globalError = null; store.error = null"
        >
          <X class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>

    <div
      v-if="store.servers.length > 0"
      data-testid="servers-toolbar"
      class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 bg-white px-4 py-3 shadow-sm"
    >
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          v-for="pill in filterPills"
          :key="pill.id"
          type="button"
          :data-testid="`servers-filter-${pill.id}`"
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
        <div class="relative">
          <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="servers-search-input"
            :placeholder="t('servers.searchPlaceholder')"
            class="w-56 rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none sm:w-64"
          />
        </div>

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
        v-for="srv in filteredServers"
        :key="srv.id"
        :server="srv"
        :report="store.auditReports[srv.id] ?? null"
        :script-text="store.roScripts[srv.id] ?? ''"
        :busy="Boolean(store.busyServerIds[srv.id])"
        :scan-disabled="isScanDisabled(srv)"
        :scan-progress="store.scanProgress[srv.id]"
        :scan-warnings="store.scanWarnings[srv.id]"
        :last-scan-done="store.lastScanDone[srv.id]"
        :ephemeral-password="ephemeralPasswords[srv.id] ?? ''"
        :server-error="serverErrors[srv.id] ?? null"
        :server-notice="serverNotices[srv.id] ?? null"
        :basket-count="basket.totalCount"
        :just-added-basket="basketFeedbackId === srv.id"
        :expanded="Boolean(expandedMap[srv.id])"
        :script-expanded="Boolean(scriptExpandedMap[srv.id])"
        @audit="handleAudit(srv)"
        @scan="handleScan(srv)"
        @cancel-scan="handleCancelScan(srv)"
        @edit="openEditModal(srv)"
        @delete="requestDelete(srv)"
        @add-basket="addServerToBasket(srv)"
        @toggle-override="(allowed) => handleToggleOverride(srv, allowed)"
        @refresh-script="handleRefreshScript(srv)"
        @open-help="appStore.showHelpModal = true"
        @open-script="handleOpenScript(srv)"
        @dismiss-error="delete serverErrors[srv.id]"
        @dismiss-notice="delete serverNotices[srv.id]"
        @update:ephemeral-password="(val) => { ephemeralPasswords[srv.id] = val }"
        @update:expanded="(val) => { expandedMap[srv.id] = val }"
      />
    </div>

    <ServerFormModal
      :open="showFormModal"
      :server="editingServer"
      :saving="formSaving"
      :error="formError"
      @close="showFormModal = false"
      @save="handleSaveServer"
    />

    <div
      v-if="deleteTarget"
      ref="deleteModalRef"
      role="dialog"
      aria-modal="true"
      aria-labelledby="delete-server-modal-title"
      data-testid="delete-server-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
    >
      <div class="w-full max-w-md rounded-xl border border-slate-200 bg-white shadow-2xl">
        <div class="border-b border-slate-200 px-6 py-4">
          <h3 id="delete-server-modal-title" class="text-base font-bold text-tejon-navy">{{ t('servers.deleteModalTitle') }}</h3>
        </div>
        <div class="space-y-2 px-6 py-4 text-xs text-slate-700">
          <p>
            {{ t('servers.deleteConfirmQuestion') }}
            <strong class="text-tejon-navy">{{ deleteTarget.name }}</strong>?
          </p>
          <p class="rounded-lg border border-red-200 bg-red-50 p-3 text-red-800">
            {{ t('servers.deleteCascadeWarn') }}
          </p>
        </div>
        <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-3">
          <button
            type="button"
            data-testid="cancel-delete-server-btn"
            :disabled="deletingServer"
            class="rounded-lg border border-slate-300 px-4 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="cancelDelete"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="confirm-delete-server-btn"
            :disabled="deletingServer"
            class="rounded-lg bg-red-600 px-4 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-50"
            @click="confirmDelete"
          >
            {{ deletingServer ? t('servers.deleting') : t('servers.deleteModalTitle') }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
