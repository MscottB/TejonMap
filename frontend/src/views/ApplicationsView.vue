<script setup lang="ts">
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import {
  AlertTriangle,
  BookOpen,
  Download,
  ExternalLink,
  GitBranch,
  Layers,
  Pencil,
  Plus,
  Search,
  Share2,
  Sparkles,
  Trash2,
  Wand2,
} from 'lucide-vue-next'
import ApplicationAssetPickerModal from '../components/ApplicationAssetPickerModal.vue'
import ApplicationCoveragePanel from '../components/ApplicationCoveragePanel.vue'
import ApplicationFormModal from '../components/ApplicationFormModal.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  api,
  type ApplicationAssetSuggestion,
  type ApplicationCoverageReport,
  type ApplicationDetailView,
  type ApplicationRecord,
  type ResolvedApplicationAsset,
  type UnmappedDatabaseEntry,
} from '../types/api'
import { formatSizeMB } from '../utils/storageSizing'

const appStore = useAppStore()
const basketStore = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const viewMode = ref<'catalog' | 'coverage'>('catalog')
const detailTab = ref<'assets' | 'discover' | 'overview'>('assets')

const applications = ref<ApplicationRecord[]>([])
const allApplications = ref<ApplicationRecord[]>([])
const loadingList = ref(false)
const listError = ref<string | null>(null)

const searchQuery = ref('')
const filterKind = ref('')
const filterEnv = ref('')
const filterCriticality = ref('')

const hasActiveAppFilters = computed(() =>
  Boolean(searchQuery.value.trim() || filterKind.value || filterEnv.value || filterCriticality.value)
)

function clearAppFilters(): void {
  searchQuery.value = ''
  filterKind.value = ''
  filterEnv.value = ''
  filterCriticality.value = ''
}

const selectedAppId = ref<string | null>(null)
const detail = ref<ApplicationDetailView | null>(null)
const loadingDetail = ref(false)
const detailError = ref<string | null>(null)
const assetKindFilter = ref('')

const suggestions = ref<ApplicationAssetSuggestion[]>([])
const loadingSuggestions = ref(false)
const selectedSuggestionKeys = ref<Record<string, boolean>>({})
const applyingSuggestions = ref(false)

const coverageReport = ref<ApplicationCoverageReport | null>(null)
const loadingCoverage = ref(false)

const showFormModal = ref(false)
const editingApp = ref<ApplicationRecord | null>(null)
const showPickerModal = ref(false)
const deleteTarget = ref<ApplicationRecord | null>(null)
const deleting = ref(false)
const deleteAppError = ref<string | null>(null)
const removeAssetTarget = ref<ResolvedApplicationAsset | null>(null)
const removingAsset = ref(false)
const removeAssetError = ref<string | null>(null)
const notice = ref<string | null>(null)

let loadedCatalogVersion = 0
let loadedAppsVersion = 0
let listSeq = 0
let detailSeq = 0
let suggestSeq = 0

const filteredAssets = computed(() => {
  const list = detail.value?.assets ?? []
  if (!assetKindFilter.value) return list
  return list.filter((a) => a.asset_kind === assetKindFilter.value)
})

const selectedSuggestionsList = computed(() =>
  suggestions.value.filter((s) => selectedSuggestionKeys.value[`${s.asset_kind}|${s.asset_key}`])
)

const resolvedContextCount = computed(() => {
  if (!detail.value) return 0
  return detail.value.assets.filter(
    (a) =>
      a.resolved &&
      a.asset_kind !== 'principal' &&
      Boolean(a.server_id || a.database_id || a.object_id || a.routine_id)
  ).length
})

function criticalityBadgeClass(crit: string): string {
  switch (crit) {
    case 'critical':
      return 'bg-red-100 text-red-800 border-red-200'
    case 'high':
      return 'bg-amber-100 text-amber-800 border-amber-200'
    case 'low':
      return 'bg-slate-100 text-slate-600 border-slate-200'
    default:
      return 'bg-sky-100 text-sky-800 border-sky-200'
  }
}

function lifecycleBadgeClass(life: string): string {
  switch (life) {
    case 'active':
      return 'bg-emerald-50 text-emerald-800 border-emerald-200'
    case 'maintenance':
      return 'bg-amber-50 text-amber-800 border-amber-200'
    case 'deprecated':
    case 'decommissioned':
      return 'bg-rose-50 text-rose-800 border-rose-200'
    default:
      return 'bg-slate-100 text-slate-700 border-slate-200'
  }
}

async function loadApplications(selectId?: string): Promise<void> {
  const seq = ++listSeq
  loadingList.value = true
  listError.value = null
  try {
    const [list, unfiltered] = await Promise.all([
      api.listApplications({
        kind: filterKind.value || undefined,
        environment: filterEnv.value || undefined,
        criticality: filterCriticality.value || undefined,
        search: searchQuery.value.trim() || undefined,
      }),
      hasActiveAppFilters.value ? api.listApplications({}) : Promise.resolve(null),
    ])
    if (seq !== listSeq) return
    const safeList = list ?? []
    applications.value = safeList
    allApplications.value = unfiltered ?? safeList
    const targetId = selectId ?? selectedAppId.value
    if (targetId && safeList.some((a) => a.id === targetId)) {
      await selectApplication(targetId)
    } else if (safeList.length > 0 && !selectedAppId.value) {
      await selectApplication(safeList[0]!.id)
    } else if (safeList.length === 0) {
      detailSeq++
      suggestSeq++
      selectedAppId.value = null
      detail.value = null
      suggestions.value = []
      selectedSuggestionKeys.value = {}
    }
  } catch (err) {
    if (seq === listSeq) {
      listError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === listSeq) {
      loadingList.value = false
    }
  }
}

async function selectApplication(appId: string): Promise<void> {
  const seq = ++detailSeq
  suggestSeq++
  const switching = selectedAppId.value !== appId
  selectedAppId.value = appId
  if (switching) {
    detail.value = null
  }
  loadingDetail.value = true
  detailError.value = null
  suggestions.value = []
  selectedSuggestionKeys.value = {}
  loadingSuggestions.value = false
  try {
    const res = await api.getApplicationDetail(appId)
    if (seq !== detailSeq || selectedAppId.value !== appId) return
    detail.value = res
  } catch (err) {
    if (seq !== detailSeq || selectedAppId.value !== appId) return
    detailError.value = err instanceof Error ? err.message : String(err)
    detail.value = null
  } finally {
    if (seq === detailSeq) {
      loadingDetail.value = false
    }
  }
}

async function loadCoverage(): Promise<void> {
  loadingCoverage.value = true
  listError.value = null
  try {
    coverageReport.value = await api.getApplicationCoverageMatrix()
  } catch (err) {
    listError.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingCoverage.value = false
  }
}

function openCreateModal(): void {
  editingApp.value = null
  showFormModal.value = true
}

function openEditModal(rec: ApplicationRecord): void {
  editingApp.value = rec
  showFormModal.value = true
}

async function handleAppSaved(saved: ApplicationRecord): Promise<void> {
  showFormModal.value = false
  editingApp.value = null
  notice.value = null
  appStore.bumpApplicationsVersion()
  loadedAppsVersion = appStore.applicationsVersion
  await loadApplications(saved.id)
  if (viewMode.value === 'coverage') {
    await loadCoverage()
  }
}

async function confirmDeleteApp(): Promise<void> {
  if (!deleteTarget.value) return
  deleting.value = true
  deleteAppError.value = null
  const id = deleteTarget.value.id
  try {
    await api.deleteApplication(id)
    deleteTarget.value = null
    if (selectedAppId.value === id) {
      selectedAppId.value = null
      detail.value = null
    }
    appStore.bumpApplicationsVersion()
    loadedAppsVersion = appStore.applicationsVersion
    await loadApplications()
    if (viewMode.value === 'coverage') {
      await loadCoverage()
    }
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    deleteAppError.value = msg
    detailError.value = msg
  } finally {
    deleting.value = false
  }
}

async function handleAssetsLinked(): Promise<void> {
  showPickerModal.value = false
  appStore.bumpApplicationsVersion()
  loadedAppsVersion = appStore.applicationsVersion
  if (selectedAppId.value) {
    await loadApplications(selectedAppId.value)
  }
  if (viewMode.value === 'coverage') {
    await loadCoverage()
  }
}

async function handleUpdateAssetRole(asset: ResolvedApplicationAsset, nextRole: string): Promise<void> {
  const appId = detail.value?.application.id
  if (!appId) return
  try {
    await api.saveApplicationAssets({
      application_id: appId,
      items: [
        {
          asset_kind: asset.asset_kind,
          asset_key: asset.asset_key,
          display_name: asset.display_name,
          usage_role: nextRole,
          notes: asset.notes,
        },
      ],
    })
    appStore.bumpApplicationsVersion()
    loadedAppsVersion = appStore.applicationsVersion
    if (selectedAppId.value === appId) {
      await selectApplication(appId)
    }
  } catch (err) {
    if (selectedAppId.value === appId) {
      detailError.value = err instanceof Error ? err.message : String(err)
    }
  }
}

function requestRemoveAsset(asset: ResolvedApplicationAsset): void {
  removeAssetError.value = null
  removeAssetTarget.value = asset
}

async function confirmRemoveAsset(): Promise<void> {
  const asset = removeAssetTarget.value
  const appId = detail.value?.application.id
  if (!asset || !appId || removingAsset.value) return
  removingAsset.value = true
  removeAssetError.value = null
  try {
    await api.deleteApplicationAsset(asset.id)
    removeAssetTarget.value = null
    appStore.bumpApplicationsVersion()
    loadedAppsVersion = appStore.applicationsVersion
    await loadApplications(selectedAppId.value ?? undefined)
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    removeAssetError.value = msg
    if (selectedAppId.value === appId) {
      detailError.value = msg
    }
  } finally {
    removingAsset.value = false
  }
}

async function runDiscoverSuggestions(): Promise<void> {
  const appId = detail.value?.application.id ?? selectedAppId.value
  if (!appId) return
  const seq = ++suggestSeq
  loadingSuggestions.value = true
  detailError.value = null
  selectedSuggestionKeys.value = {}
  try {
    const res = (await api.suggestApplicationAssets(appId)) ?? []
    if (seq !== suggestSeq || selectedAppId.value !== appId) return
    suggestions.value = res
  } catch (err) {
    if (seq !== suggestSeq || selectedAppId.value !== appId) return
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === suggestSeq) {
      loadingSuggestions.value = false
    }
  }
}

function toggleAllSuggestions(checked: boolean): void {
  const next: Record<string, boolean> = {}
  if (checked) {
    for (const s of suggestions.value) {
      next[`${s.asset_kind}|${s.asset_key}`] = true
    }
  }
  selectedSuggestionKeys.value = next
}

async function applySelectedSuggestions(): Promise<void> {
  const appId = detail.value?.application.id
  const chosen = [...selectedSuggestionsList.value]
  if (!appId || chosen.length === 0) return
  applyingSuggestions.value = true
  detailError.value = null
  try {
    await api.saveApplicationAssets({
      application_id: appId,
      create_only: true,
      items: chosen.map((s) => ({
        asset_kind: s.asset_kind,
        asset_key: s.asset_key,
        display_name: s.display_name,
        usage_role: s.suggested_role || 'uses',
        notes: '',
      })),
    })
    appStore.bumpApplicationsVersion()
    loadedAppsVersion = appStore.applicationsVersion
    if (selectedAppId.value === appId) {
      detailTab.value = 'assets'
      await loadApplications(appId)
    }
  } catch (err) {
    if (selectedAppId.value === appId) {
      detailError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    applyingSuggestions.value = false
  }
}

function sendFootprintToAIContext(): void {
  if (!detail.value) return
  let added = 0
  for (const a of detail.value.assets) {
    if (!a.resolved) continue
    if (a.asset_kind === 'server' && a.server_id) {
      basketStore.addServer(a.server_id, a.server_name || a.display_name)
      added++
    } else if (a.asset_kind === 'database' && a.database_id) {
      basketStore.addDatabase(a.database_id, a.database_name || a.display_name)
      added++
    } else if (a.asset_kind === 'object' && a.object_id) {
      basketStore.addObject(a.object_id, a.display_name)
      added++
    } else if (a.asset_kind === 'routine' && a.routine_id) {
      basketStore.addRoutine(a.routine_id, a.display_name)
      added++
    }
  }
  if (detail.value.application.notes?.trim()) {
    basketStore.appendDomainRule(`${detail.value.application.name}: ${detail.value.application.notes.trim()}`)
  }
  if (added > 0) {
    appStore.setActiveTab('context')
  }
}

async function exportMarkdownReport(): Promise<void> {
  if (!detail.value) return
  try {
    const content = await api.formatApplicationReport(detail.value.application.id, 'markdown')
    const slug = detail.value.application.slug || 'application'
    const savedPath = await api.saveTextExportFile(
      `tejonmap-app-${slug}.md`,
      'Markdown (*.md)',
      '*.md',
      content
    )
    if (savedPath) {
      notice.value = t('apps.exportSavedNotice', { path: savedPath })
    }
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  }
}

function jumpToExplorer(asset: ResolvedApplicationAsset): void {
  if (asset.asset_kind === 'object' && asset.object_id) {
    appStore.openInExplorer({
      kind: 'object',
      id: asset.object_id,
      serverId: asset.server_id,
      databaseId: asset.database_id,
      databaseName: asset.database_name,
    })
  } else if (asset.asset_kind === 'routine' && asset.routine_id) {
    appStore.openInExplorer({
      kind: 'routine',
      id: asset.routine_id,
      serverId: asset.server_id,
      databaseId: asset.database_id,
      databaseName: asset.database_name,
    })
  }
}

function jumpToCascade(asset: ResolvedApplicationAsset): void {
  if (asset.asset_kind === 'object' && asset.object_id) {
    appStore.openInMapCascade({
      rootKind: 'object',
      rootId: asset.object_id,
      rootLabel: asset.display_name,
      databaseId: asset.database_id,
      databaseName: asset.database_name,
    })
  } else if (asset.asset_kind === 'routine' && asset.routine_id) {
    appStore.openInMapCascade({
      rootKind: 'routine',
      rootId: asset.routine_id,
      rootLabel: asset.display_name,
      databaseId: asset.database_id,
      databaseName: asset.database_name,
    })
  }
}

function jumpToLogbook(asset: ResolvedApplicationAsset): void {
  if (!asset.server_id) return
  if (asset.asset_kind === 'server') {
    appStore.openInLogbook({ kind: 'server', serverId: asset.server_id })
  } else if (asset.asset_kind === 'database' && asset.database_id) {
    appStore.openInLogbook({ kind: 'database', serverId: asset.server_id, databaseId: asset.database_id })
  } else if (asset.asset_kind === 'object' && asset.object_id) {
    appStore.openInLogbook({
      kind: 'object',
      serverId: asset.server_id,
      databaseId: asset.database_id,
      objectId: asset.object_id,
    })
  } else if (asset.asset_kind === 'routine' && asset.routine_id) {
    appStore.openInLogbook({
      kind: 'routine',
      serverId: asset.server_id,
      databaseId: asset.database_id,
      routineId: asset.routine_id,
    })
  }
}

async function openAppFromReference(appId: string): Promise<void> {
  viewMode.value = 'catalog'
  detailTab.value = 'assets'
  await selectApplication(appId)
}

async function handleAssignUnmappedDb(payload: { appId: string; db: UnmappedDatabaseEntry }): Promise<void> {
  try {
    await api.saveApplicationAssets({
      application_id: payload.appId,
      items: [
        {
          asset_kind: 'database',
          asset_key: payload.db.asset_key,
          display_name: payload.db.database_name,
          usage_role: 'owner',
          notes: '',
        },
      ],
    })
    appStore.bumpApplicationsVersion()
    loadedAppsVersion = appStore.applicationsVersion
    await Promise.all([loadApplications(payload.appId), loadCoverage()])
  } catch (err) {
    listError.value = err instanceof Error ? err.message : String(err)
  }
}

function consumePendingApp(): void {
  const pending = appStore.consumePendingApplicationId()
  if (pending) {
    viewMode.value = 'catalog'
    void selectApplication(pending)
  }
}

watch(viewMode, (mode) => {
  if (mode === 'coverage') {
    void loadCoverage()
  }
})

watch([filterKind, filterEnv, filterCriticality], () => {
  void loadApplications()
})

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      void loadApplications()
      if (viewMode.value === 'coverage') {
        void loadCoverage()
      }
    }
  }
)

watch(
  () => appStore.pendingApplicationId,
  (pending) => {
    if (pending) consumePendingApp()
  }
)

onMounted(async () => {
  loadedCatalogVersion = serversStore.catalogVersion
  loadedAppsVersion = appStore.applicationsVersion
  if (serversStore.servers.length === 0) {
    void serversStore.fetchServers()
  }
  const pending = appStore.consumePendingApplicationId()
  await loadApplications(pending || undefined)
})

onActivated(() => {
  const catalogChanged = serversStore.catalogVersion !== loadedCatalogVersion
  const appsChanged = appStore.applicationsVersion !== loadedAppsVersion
  if (catalogChanged || appsChanged) {
    loadedCatalogVersion = serversStore.catalogVersion
    loadedAppsVersion = appStore.applicationsVersion
    void loadApplications()
    if (viewMode.value === 'coverage') {
      void loadCoverage()
    }
  }
  consumePendingApp()
})
</script>

<template>
  <div
    data-testid="applications-view"
    class="flex flex-col gap-3 lg:h-[calc(100vh-4rem)] lg:min-h-[600px] lg:overflow-hidden"
  >
    <!-- Header + Mode Switcher -->
    <div class="flex shrink-0 flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-xl font-bold tracking-tight text-slate-900">{{ t('apps.title') }}</h1>
        <p class="text-xs text-slate-600">{{ t('apps.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <div
          role="tablist"
          class="inline-flex rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-sm"
        >
          <button
            type="button"
            role="tab"
            data-testid="apps-mode-catalog"
            :aria-selected="viewMode === 'catalog'"
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
            :class="
              viewMode === 'catalog'
                ? 'bg-tejon-navy text-white shadow-sm'
                : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'
            "
            @click="viewMode = 'catalog'"
          >
            <Layers class="h-3.5 w-3.5" />
            {{ t('apps.mode.catalog') }} ({{ applications.length }})
          </button>
          <button
            type="button"
            role="tab"
            data-testid="apps-mode-coverage"
            :aria-selected="viewMode === 'coverage'"
            class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
            :class="
              viewMode === 'coverage'
                ? 'bg-tejon-navy text-white shadow-sm'
                : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'
            "
            @click="viewMode = 'coverage'"
          >
            <Share2 class="h-3.5 w-3.5" />
            {{ t('apps.mode.coverage') }}
          </button>
        </div>

        <button
          type="button"
          data-testid="apps-new-btn"
          class="inline-flex items-center gap-1.5 rounded-xl bg-tejon-emerald px-3.5 py-2 text-xs font-semibold text-white shadow-sm hover:bg-emerald-600"
          @click="openCreateModal"
        >
          <Plus class="h-3.5 w-3.5" />
          {{ t('apps.newAppBtn') }}
        </button>
      </div>
    </div>

    <p v-if="listError || detailError" role="alert" class="shrink-0 rounded-lg bg-red-50 px-3.5 py-2 text-xs text-red-700">
      {{ listError || detailError }}
    </p>
    <p v-if="notice" class="shrink-0 rounded-lg bg-emerald-50 px-3.5 py-2 text-xs text-emerald-800">
      {{ notice }}
    </p>

    <!-- Mode 1: Split-pane Application Catalog -->
    <div
      v-if="viewMode === 'catalog'"
      class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-[280px_minmax(0,1fr)] xl:grid-cols-[330px_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)]"
    >
      <!-- Left pane: filters + application list -->
      <aside class="flex min-h-0 min-w-0 flex-col gap-2.5 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
        <div class="flex shrink-0 gap-1.5">
          <div class="relative flex-1">
            <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="searchQuery"
              type="search"
              data-testid="apps-search-input"
              :placeholder="t('apps.searchPlaceholder')"
              class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @keyup.enter="loadApplications()"
            />
          </div>
          <button
            type="button"
            class="rounded-lg bg-tejon-navy px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-slate-800"
            @click="loadApplications()"
          >
            {{ t('common.search') }}
          </button>
        </div>

        <div class="grid shrink-0 grid-cols-3 gap-1.5 text-[11px]">
          <select v-model="filterKind" class="min-w-0 rounded-lg border border-slate-200 bg-slate-50 px-1.5 py-1">
            <option value="">{{ t('apps.filter.allKinds') }}</option>
            <option value="application">{{ t('apps.kind.application') }}</option>
            <option value="platform">{{ t('apps.kind.platform') }}</option>
            <option value="service">{{ t('apps.kind.service') }}</option>
            <option value="integration">{{ t('apps.kind.integration') }}</option>
            <option value="reporting">{{ t('apps.kind.reporting') }}</option>
            <option value="other">{{ t('apps.kind.other') }}</option>
          </select>
          <select v-model="filterEnv" class="min-w-0 rounded-lg border border-slate-200 bg-slate-50 px-1.5 py-1">
            <option value="">{{ t('apps.filter.allEnvs') }}</option>
            <option value="production">{{ t('apps.env.production') }}</option>
            <option value="staging">{{ t('apps.env.staging') }}</option>
            <option value="development">{{ t('apps.env.development') }}</option>
            <option value="legacy">{{ t('apps.env.legacy') }}</option>
            <option value="shared">{{ t('apps.env.shared') }}</option>
          </select>
          <select v-model="filterCriticality" class="min-w-0 rounded-lg border border-slate-200 bg-slate-50 px-1.5 py-1">
            <option value="">{{ t('apps.filter.allCriticalities') }}</option>
            <option value="critical">{{ t('apps.criticality.critical') }}</option>
            <option value="high">{{ t('apps.criticality.high') }}</option>
            <option value="medium">{{ t('apps.criticality.medium') }}</option>
            <option value="low">{{ t('apps.criticality.low') }}</option>
          </select>
        </div>

        <div class="min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-0.5">
          <button
            v-for="item in applications"
            :key="item.id"
            type="button"
            :data-testid="`app-list-item-${item.id}`"
            class="w-full rounded-xl border p-2.5 text-left transition"
            :class="
              selectedAppId === item.id
                ? 'border-tejon-emerald bg-emerald-50/70 shadow-sm'
                : 'border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50'
            "
            @click="selectApplication(item.id)"
          >
            <div class="flex items-start justify-between gap-2">
              <p class="truncate text-xs font-bold text-slate-900">{{ item.name }}</p>
              <span class="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-[10px] font-bold text-slate-700">
                {{ item.asset_count }}
              </span>
            </div>
            <div class="mt-1.5 flex flex-wrap gap-1">
              <span class="rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
                {{ t(`apps.kind.${item.kind}` as any) }}
              </span>
              <span
                class="rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                :class="criticalityBadgeClass(item.criticality)"
              >
                {{ t(`apps.criticality.${item.criticality}` as any) }}
              </span>
              <span
                v-if="item.environment"
                class="rounded border border-slate-200 bg-white px-1.5 py-0.5 text-[10px] text-slate-600"
              >
                {{ t(`apps.env.${item.environment}` as any) }}
              </span>
            </div>
            <p v-if="item.owner" class="mt-1 truncate text-[11px] text-slate-500">
              {{ item.owner }}
            </p>
          </button>

          <div
            v-if="!loadingList && applications.length === 0"
            data-testid="apps-empty-state"
            class="rounded-xl border border-dashed border-slate-300 p-6 text-center text-xs text-slate-500"
          >
            <Layers class="mx-auto mb-2 h-6 w-6 text-slate-400" />
            <template v-if="hasActiveAppFilters">
              <p class="font-semibold text-slate-700">{{ t('apps.filteredEmptyTitle') }}</p>
              <p class="mt-1 text-[11px]">{{ t('apps.filteredEmptySubtitle') }}</p>
              <button
                type="button"
                data-testid="apps-clear-filters-btn"
                class="mt-2.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
                @click="clearAppFilters"
              >
                {{ t('apps.clearFiltersBtn') }}
              </button>
            </template>
            <template v-else>
              <p class="font-semibold text-slate-700">{{ t('apps.emptyTitle') }}</p>
              <p class="mt-1 text-[11px]">{{ t('apps.emptySubtitle') }}</p>
            </template>
          </div>
        </div>
      </aside>

      <!-- Right pane: detail & sub-tabs -->
      <section class="flex min-h-0 min-w-0 flex-col gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <div v-if="loadingDetail" class="py-12 text-center text-xs text-slate-500">
          {{ t('common.searching') }}
        </div>

        <template v-else-if="detail">
          <!-- Detail header -->
          <div class="shrink-0 space-y-2.5 border-b border-slate-200 pb-3">
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <h2 data-testid="app-detail-title" class="text-base font-bold text-slate-900">
                    {{ detail.application.name }}
                  </h2>
                  <span
                    class="rounded-full border px-2 py-0.5 text-[10px] font-semibold"
                    :class="criticalityBadgeClass(detail.application.criticality)"
                  >
                    {{ t(`apps.criticality.${detail.application.criticality}` as any) }}
                  </span>
                  <span
                    class="rounded-full border px-2 py-0.5 text-[10px] font-semibold"
                    :class="lifecycleBadgeClass(detail.application.lifecycle)"
                  >
                    {{ t(`apps.lifecycle.${detail.application.lifecycle}` as any) }}
                  </span>
                  <span
                    v-if="detail.application.environment"
                    class="rounded-full border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] text-slate-600"
                  >
                    {{ t(`apps.env.${detail.application.environment}` as any) }}
                  </span>
                </div>
                <p v-if="detail.application.owner" class="mt-0.5 text-xs text-slate-600">
                  {{ t('apps.form.ownerLabel') }}: <strong>{{ detail.application.owner }}</strong>
                </p>
              </div>

              <div class="flex flex-wrap items-center gap-1.5 text-xs">
                <button
                  type="button"
                  data-testid="app-send-context-btn"
                  :disabled="resolvedContextCount === 0"
                  :title="
                    resolvedContextCount === 0 && detail.assets.length > 0
                      ? t('apps.sendContextOnlyAccountsHint')
                      : undefined
                  "
                  class="inline-flex items-center gap-1 rounded-lg bg-tejon-navy px-2.5 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-40"
                  @click="sendFootprintToAIContext"
                >
                  <Sparkles class="h-3.5 w-3.5" />
                  {{ t('apps.sendToContextBtn') }}
                </button>
                <button
                  type="button"
                  data-testid="app-export-md-btn"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
                  @click="exportMarkdownReport"
                >
                  <Download class="h-3.5 w-3.5" />
                  {{ t('apps.exportMdBtn') }}
                </button>
                <button
                  type="button"
                  data-testid="app-edit-btn"
                  class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
                  @click="openEditModal(detail.application)"
                >
                  <Pencil class="h-3.5 w-3.5" />
                  {{ t('apps.editBtn') }}
                </button>
                <button
                  type="button"
                  data-testid="app-delete-btn"
                  :aria-label="t('apps.deleteConfirmTitle')"
                  :title="t('apps.deleteConfirmTitle')"
                  class="inline-flex items-center gap-1 rounded-lg border border-red-200 bg-red-50 px-2.5 py-1.5 font-semibold text-red-700 hover:bg-red-100"
                  @click="deleteAppError = null; deleteTarget = detail.application"
                >
                  <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </div>
            </div>

            <!-- Compact KPI strip -->
            <div class="flex flex-wrap gap-1.5 text-[11px]">
              <span class="rounded-md bg-slate-100 px-2 py-0.5 font-semibold text-slate-700">
                {{ t('apps.assetKind.database') }}: {{ detail.summary.database_count }}
              </span>
              <span class="rounded-md bg-slate-100 px-2 py-0.5 font-semibold text-slate-700">
                {{ t('apps.assetKind.object') }}: {{ detail.summary.object_count }}
              </span>
              <span class="rounded-md bg-slate-100 px-2 py-0.5 font-semibold text-slate-700">
                {{ t('apps.assetKind.routine') }}: {{ detail.summary.routine_count }}
              </span>
              <span class="rounded-md bg-slate-100 px-2 py-0.5 font-semibold text-slate-700">
                {{ t('apps.assetKind.principal') }}: {{ detail.summary.principal_count }}
              </span>
              <span class="rounded-md bg-slate-100 px-2 py-0.5 font-semibold text-slate-700">
                {{ t('apps.assetKind.external') }}: {{ detail.summary.external_count }}
              </span>
              <span
                v-if="detail.summary.shared_asset_count > 0"
                class="rounded-md bg-amber-100 px-2 py-0.5 font-semibold text-amber-900"
              >
                {{ t('apps.kpi.shared') }}: {{ detail.summary.shared_asset_count }}
              </span>
              <span
                v-if="detail.summary.unresolved_count > 0"
                class="rounded-md bg-rose-100 px-2 py-0.5 font-semibold text-rose-800"
              >
                {{ t('apps.kpi.unresolved') }}: {{ detail.summary.unresolved_count }}
              </span>
              <span
                v-if="formatSizeMB(detail.summary.estimated_size_mb)"
                data-testid="app-kpi-estimated-size"
                :title="t('storage.estimatedFootprintTooltip')"
                class="rounded-md bg-emerald-50 px-2 py-0.5 font-mono font-semibold text-tejon-emerald-dark ring-1 ring-emerald-200"
              >
                {{ t('storage.estimatedFootprint', { size: formatSizeMB(detail.summary.estimated_size_mb) }) }}
              </span>
            </div>

            <!-- Sub-tabs bar -->
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="inline-flex rounded-lg bg-slate-100 p-0.5 text-xs">
                <button
                  type="button"
                  data-testid="app-tab-assets"
                  class="rounded-md px-3 py-1 font-semibold transition"
                  :class="detailTab === 'assets' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-slate-900'"
                  @click="detailTab = 'assets'"
                >
                  {{ t('apps.tab.assets') }} ({{ detail.assets.length }})
                </button>
                <button
                  type="button"
                  data-testid="app-tab-discover"
                  class="inline-flex items-center gap-1 rounded-md px-3 py-1 font-semibold transition"
                  :class="detailTab === 'discover' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-slate-900'"
                  @click="detailTab = 'discover'"
                >
                  <Wand2 class="h-3 w-3" />
                  {{ t('apps.tab.discover') }}
                </button>
                <button
                  type="button"
                  data-testid="app-tab-overview"
                  class="rounded-md px-3 py-1 font-semibold transition"
                  :class="detailTab === 'overview' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-slate-900'"
                  @click="detailTab = 'overview'"
                >
                  {{ t('apps.tab.overview') }}
                </button>
              </div>

              <button
                v-if="detailTab === 'assets'"
                type="button"
                data-testid="app-link-assets-btn"
                class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-600"
                @click="showPickerModal = true"
              >
                <Plus class="h-3.5 w-3.5" />
                {{ t('apps.linkAssetsBtn') }}
              </button>
            </div>
          </div>

          <!-- Sub-tab 1: Mapped Assets -->
          <div v-if="detailTab === 'assets'" class="flex min-h-0 flex-1 flex-col gap-2">
            <div class="flex shrink-0 flex-wrap gap-1 text-[11px]">
              <button
                v-for="k in ['', 'server', 'database', 'object', 'routine', 'principal', 'external']"
                :key="k || 'all'"
                type="button"
                class="rounded-full border px-2.5 py-0.5 font-semibold transition"
                :class="
                  assetKindFilter === k
                    ? 'border-tejon-navy bg-tejon-navy text-white'
                    : 'border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100'
                "
                @click="assetKindFilter = k"
              >
                {{ k ? t(`apps.assetKind.${k}` as any) : t('apps.filter.allAssetKinds') }}
              </button>
            </div>

            <div class="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
              <div
                v-for="asset in filteredAssets"
                :key="asset.id"
                data-testid="app-asset-row"
                class="rounded-xl border border-slate-200 bg-slate-50/60 p-3 text-xs"
              >
                <div class="flex flex-wrap items-start justify-between gap-2">
                  <div class="min-w-0">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                        {{ t(`apps.assetKind.${asset.asset_kind}` as any) }}
                      </span>
                      <span class="font-mono font-bold text-slate-900">{{ asset.display_name }}</span>
                      <span
                        v-if="asset.resolved && formatSizeMB(asset.size_mb)"
                        class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark ring-1 ring-emerald-200"
                      >
                        {{ formatSizeMB(asset.size_mb) }}
                      </span>
                      <span
                        v-if="!asset.resolved"
                        class="inline-flex items-center gap-1 rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-semibold text-rose-800"
                      >
                        <AlertTriangle class="h-3 w-3" />
                        {{ t('apps.unresolvedBadge') }}
                      </span>
                    </div>
                    <p v-if="asset.server_name || asset.database_name" class="mt-0.5 text-[11px] text-slate-500">
                      {{ [asset.server_name, asset.database_name, asset.object_type || asset.routine_type || asset.principal_type].filter(Boolean).join(' · ') }}
                    </p>
                    <p v-if="asset.notes" class="mt-1 text-[11px] text-slate-600">{{ asset.notes }}</p>
                  </div>

                  <div class="flex flex-wrap items-center gap-1.5">
                    <select
                      :value="asset.usage_role"
                      class="rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700"
                      @change="handleUpdateAssetRole(asset, ($event.target as HTMLSelectElement).value)"
                    >
                      <option value="uses">{{ t('apps.role.uses') }}</option>
                      <option value="owner">{{ t('apps.role.owner') }}</option>
                      <option value="read_write">{{ t('apps.role.read_write') }}</option>
                      <option value="read">{{ t('apps.role.read') }}</option>
                      <option value="write">{{ t('apps.role.write') }}</option>
                      <option value="execute">{{ t('apps.role.execute') }}</option>
                      <option value="auth">{{ t('apps.role.auth') }}</option>
                    </select>

                    <button
                      v-if="asset.resolved && (asset.object_id || asset.routine_id)"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                      :title="t('apps.jumpExplorer')"
                      :aria-label="t('apps.jumpExplorer')"
                      @click="jumpToExplorer(asset)"
                    >
                      <ExternalLink class="h-3 w-3" aria-hidden="true" />
                    </button>
                    <button
                      v-if="asset.resolved && (asset.object_id || asset.routine_id)"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                      :title="t('apps.jumpCascade')"
                      :aria-label="t('apps.jumpCascade')"
                      @click="jumpToCascade(asset)"
                    >
                      <GitBranch class="h-3 w-3" aria-hidden="true" />
                    </button>
                    <button
                      v-if="asset.resolved && asset.server_id && asset.asset_kind !== 'principal'"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                      :title="t('apps.jumpLogbook')"
                      :aria-label="t('apps.jumpLogbook')"
                      @click="jumpToLogbook(asset)"
                    >
                      <BookOpen class="h-3 w-3" aria-hidden="true" />
                    </button>
                    <button
                      type="button"
                      :data-testid="`app-remove-asset-${asset.id}`"
                      class="rounded-md border border-red-200 bg-white px-2 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-50"
                      :title="t('apps.removeAssetBtn')"
                      :aria-label="t('apps.removeAssetBtn')"
                      @click="requestRemoveAsset(asset)"
                    >
                      <Trash2 class="h-3 w-3" aria-hidden="true" />
                    </button>
                  </div>
                </div>

                <div
                  v-if="asset.shared_with_apps.length > 0"
                  class="mt-2 flex flex-wrap items-center gap-1 border-t border-slate-200/70 pt-2 text-[11px]"
                >
                  <span class="font-semibold text-amber-800">{{ t('apps.sharedWithLabel') }}:</span>
                  <button
                    v-for="other in asset.shared_with_apps"
                    :key="other.id"
                    type="button"
                    class="rounded-full border border-amber-200 bg-amber-50 px-2 py-0.5 text-[10px] font-semibold text-amber-900 hover:bg-amber-100"
                    @click="openAppFromReference(other.id)"
                  >
                    {{ other.name }}
                  </button>
                </div>
              </div>

              <div
                v-if="filteredAssets.length === 0"
                class="rounded-xl border border-dashed border-slate-300 p-8 text-center text-xs text-slate-500"
              >
                <p class="font-semibold text-slate-700">{{ t('apps.noAssetsTitle') }}</p>
                <p class="mt-1 text-[11px]">{{ t('apps.noAssetsSubtitle') }}</p>
              </div>
            </div>
          </div>

          <!-- Sub-tab 2: Offline Discovery Suggestions -->
          <div v-else-if="detailTab === 'discover'" class="flex min-h-0 flex-1 flex-col gap-3 text-xs">
            <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3">
              <p class="max-w-xl text-[11px] text-slate-600">{{ t('apps.discover.hint') }}</p>
              <button
                type="button"
                data-testid="app-run-discover-btn"
                :disabled="loadingSuggestions"
                class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
                @click="runDiscoverSuggestions"
              >
                <Wand2 class="h-3.5 w-3.5" />
                {{ loadingSuggestions ? t('common.searching') : t('apps.discover.runBtn') }}
              </button>
            </div>

            <div v-if="suggestions.length > 0" class="flex shrink-0 items-center justify-between gap-2">
              <div class="flex gap-2 text-[11px]">
                <button
                  type="button"
                  class="font-semibold text-tejon-navy hover:underline"
                  @click="toggleAllSuggestions(true)"
                >
                  {{ t('apps.discover.selectAll') }}
                </button>
                <button
                  type="button"
                  class="font-semibold text-slate-500 hover:underline"
                  @click="toggleAllSuggestions(false)"
                >
                  {{ t('apps.discover.clearSelection') }}
                </button>
              </div>
              <button
                type="button"
                data-testid="app-apply-suggestions-btn"
                :disabled="applyingSuggestions || selectedSuggestionsList.length === 0"
                class="rounded-lg bg-tejon-emerald px-3 py-1.5 font-semibold text-white hover:bg-emerald-600 disabled:opacity-50"
                @click="applySelectedSuggestions"
              >
                {{ t('apps.discover.linkSelectedBtn', { count: selectedSuggestionsList.length }) }}
              </button>
            </div>

            <div class="min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-1">
              <label
                v-for="sg in suggestions"
                :key="`${sg.asset_kind}|${sg.asset_key}`"
                data-testid="app-suggestion-row"
                class="flex cursor-pointer items-start justify-between gap-2 rounded-xl border border-slate-200 bg-white p-2.5 hover:bg-slate-50"
              >
                <span class="flex min-w-0 items-start gap-2.5">
                  <input
                    v-model="selectedSuggestionKeys[`${sg.asset_kind}|${sg.asset_key}`]"
                    type="checkbox"
                    class="mt-0.5 rounded text-tejon-emerald focus:ring-tejon-emerald"
                  />
                  <span class="min-w-0">
                    <span class="mr-1.5 rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                      {{ t(`apps.assetKind.${sg.asset_kind}` as any) }}
                    </span>
                    <span class="font-mono font-semibold text-slate-900">{{ sg.display_name }}</span>
                    <span v-if="sg.server_name || sg.database_name" class="block text-[11px] text-slate-500">
                      {{ [sg.server_name, sg.database_name].filter(Boolean).join(' · ') }}
                    </span>
                  </span>
                </span>
                <span class="shrink-0 text-right">
                  <span
                    class="inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold"
                    :class="
                      sg.confidence === 'high'
                        ? 'bg-emerald-100 text-emerald-800'
                        : 'bg-slate-100 text-slate-700'
                    "
                  >
                    {{ t(`apps.discover.reason.${sg.reason_code}` as any) }}
                  </span>
                  <span class="mt-0.5 block font-mono text-[10px] text-slate-400">{{ sg.reason_detail }}</span>
                </span>
              </label>

              <p
                v-if="!loadingSuggestions && suggestions.length === 0"
                class="py-8 text-center text-xs text-slate-500"
              >
                {{ t('apps.discover.empty') }}
              </p>
            </div>
          </div>

          <!-- Sub-tab 3: Overview & Notes -->
          <div v-else class="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1 text-xs">
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
                <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.form.ownerLabel') }}</p>
                <p class="mt-0.5 font-semibold text-slate-900">
                  {{ detail.application.owner || t('common.none') }}
                </p>
              </div>
              <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
                <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.form.repoLabel') }}</p>
                <p class="mt-0.5 break-all font-mono text-[11px] text-slate-800">
                  {{ detail.application.repo_url || t('common.none') }}
                </p>
              </div>
            </div>

            <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
              <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.form.tagsLabel') }}</p>
              <div v-if="detail.application.tags.length > 0" class="mt-1.5 flex flex-wrap gap-1.5">
                <span
                  v-for="tag in detail.application.tags"
                  :key="tag"
                  class="rounded-full bg-white px-2.5 py-0.5 text-[11px] font-semibold text-slate-700 ring-1 ring-slate-200"
                >
                  #{{ tag }}
                </span>
              </div>
              <p v-else class="mt-0.5 text-slate-500">{{ t('common.none') }}</p>
            </div>

            <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3">
              <p class="text-[11px] font-semibold text-slate-500">{{ t('apps.form.notesLabel') }}</p>
              <p class="mt-1 whitespace-pre-wrap text-slate-800">
                {{ detail.application.notes || t('apps.overview.noNotes') }}
              </p>
            </div>
          </div>
        </template>

        <div v-else class="flex flex-1 items-center justify-center text-xs text-slate-500">
          {{ t('apps.selectPrompt') }}
        </div>
      </section>
    </div>

    <!-- Mode 2: Shared Assets & Coverage -->
    <ApplicationCoveragePanel
      v-else
      :report="coverageReport"
      :applications="allApplications"
      :loading="loadingCoverage"
      @refresh="loadCoverage"
      @open-app="openAppFromReference"
      @assign-db="handleAssignUnmappedDb"
      @create-app="openCreateModal"
    />

    <!-- Modals -->
    <ApplicationFormModal
      :open="showFormModal"
      :initial="editingApp"
      @close="showFormModal = false"
      @saved="handleAppSaved"
    />

    <ApplicationAssetPickerModal
      v-if="detail"
      :open="showPickerModal"
      :application-id="detail.application.id"
      :application-name="detail.application.name"
      :servers="serversStore.servers"
      :existing-assets="detail.assets"
      @close="showPickerModal = false"
      @linked="handleAssetsLinked"
    />

    <ConfirmDialog
      :open="Boolean(deleteTarget)"
      :title="t('apps.deleteConfirmTitle')"
      :message="t('apps.deleteConfirmMessage', { name: deleteTarget?.name || '' })"
      :confirm-label="t('apps.deleteConfirmBtn')"
      :loading="deleting"
      :error="deleteAppError"
      @cancel="deleteTarget = null; deleteAppError = null"
      @confirm="confirmDeleteApp"
    />

    <ConfirmDialog
      :open="Boolean(removeAssetTarget)"
      :title="t('apps.removeAssetConfirmTitle')"
      :message="t('apps.removeAssetConfirmMessage', { name: removeAssetTarget?.display_name || '' })"
      :confirm-label="t('apps.removeAssetBtn')"
      :loading="removingAsset"
      :error="removeAssetError"
      test-id="confirm-remove-asset-dialog"
      confirm-test-id="confirm-remove-asset-btn"
      cancel-test-id="cancel-remove-asset-btn"
      @cancel="removeAssetTarget = null; removeAssetError = null"
      @confirm="confirmRemoveAsset"
    />
  </div>
</template>
