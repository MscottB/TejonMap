<script setup lang="ts">
import {
  ChevronsDownUp,
  ChevronsUpDown,
  Download,
  FolderKanban,
  LayoutGrid,
  List,
  Plus,
  Search,
  ShieldCheck,
  Star,
  Upload,
  X,
} from 'lucide-vue-next'
import { computed, onActivated, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import PolicyBanner from '../components/PolicyBanner.vue'
import QueryFormModal from '../components/QueryFormModal.vue'
import QueryLibraryList from '../components/QueryLibraryList.vue'
import QueryRunnerModal from '../components/QueryRunnerModal.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { api, getApi, type CatalogBookmarkRecord, type SavedQueryRecord, type ServerView } from '../types/api'
import {
  dbOptionText,
  groupMarkedFirst,
  indexDbAppNames,
  indexDbBookmarks,
  isMarkedDb,
  type DbAppNames,
  type DbBookmarks,
} from '../utils/dbPickerMarks'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()
const adHocDisabled = computed(() => appStore.enterprisePolicy.disable_adhoc_queries)

const isViewActive = ref(true)
const initialLoaded = ref(false)
let loadedCatalogVersion = 0

const servers = computed<ServerView[]>(() => serversStore.servers)
const queries = ref<SavedQueryRecord[]>([])
const dbBookmarks = ref<DbBookmarks>(new Map())
const dbAppNames = ref<DbAppNames>(new Map())
const loading = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)

const searchQuery = ref('')
const selectedGroup = ref('')
const selectedServerFilter = ref('')
const selectedEngineFilter = ref('')
const selectedDatabaseFilter = ref('')
const selectedTag = ref('')
const onlyFavorites = ref(false)
const sortMode = ref<'default' | 'title' | 'updated' | 'server'>('default')
const GROUP_PILL_CAP = 12
const showAllGroupPills = ref(false)

const viewMode = ref<'table' | 'cards'>('table')
const groupByFolder = ref(true)
const expandedGroups = reactive<Record<string, boolean>>({})
const page = ref(1)
const pageSize = ref(25)

const showFormModal = ref(false)
const editingQuery = ref<SavedQueryRecord | null>(null)
const formDraft = ref<Partial<SavedQueryRecord> | null>(null)
const savingForm = ref(false)
const formError = ref<string | null>(null)

const showRunnerModal = ref(false)
const runnerQuery = ref<SavedQueryRecord | null>(null)
const runnerAutoRun = ref(false)

const showImportModal = ref(false)
const importRawJSON = ref('')
const importTargetServerId = ref('')
const importing = ref(false)
const importModalRef = ref<HTMLElement | null>(null)

const deleteTarget = ref<SavedQueryRecord | null>(null)
const deleting = ref(false)
const deleteModalRef = ref<HTMLElement | null>(null)

useModalA11y({
  open: () => showImportModal.value,
  containerRef: importModalRef,
  dismissible: () => !importing.value,
  onClose: () => { showImportModal.value = false },
})

useModalA11y({
  open: () => Boolean(deleteTarget.value),
  containerRef: deleteModalRef,
  dismissible: () => !deleting.value,
  onClose: () => { deleteTarget.value = null },
})

const groupCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const q of queries.value) {
    const grp = q.group_name.trim()
    if (!grp) continue
    counts.set(grp, (counts.get(grp) ?? 0) + 1)
  }
  return Array.from(counts.entries())
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, count]) => ({ name, count }))
})

const existingGroups = computed(() => groupCounts.value.map((g) => g.name))

const availableTags = computed(() => {
  const set = new Set<string>()
  for (const q of queries.value) {
    for (const tag of q.tags ?? []) {
      if (tag.trim()) set.add(tag.trim())
    }
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

const serverById = computed(() => new Map(servers.value.map((s) => [s.id, s])))

const availableEngines = computed(() => Array.from(new Set(servers.value.map((s) => s.engine))).sort())

const availableDatabases = computed(() => {
  const set = new Set<string>()
  for (const q of queries.value) {
    if (selectedServerFilter.value && q.server_id !== selectedServerFilter.value) continue
    if (q.database_name) set.add(q.database_name)
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
})

// The filter lists database names; the catalog marks hang from the database id of the queries using them.
const bookmarkByDbName = computed(() => {
  const map = new Map<string, CatalogBookmarkRecord>()
  for (const q of queries.value) {
    if (selectedServerFilter.value && q.server_id !== selectedServerFilter.value) continue
    const bm = dbBookmarks.value.get((q.database_id || '').toLowerCase())
    // Same name on two servers: a marked one wins over an unmarked one.
    if (bm && !isMarkedDb(map.get(q.database_name))) map.set(q.database_name, bm)
  }
  return map
})

const appNamesByDbName = computed(() => {
  const map = new Map<string, string[]>()
  for (const q of queries.value) {
    if (selectedServerFilter.value && q.server_id !== selectedServerFilter.value) continue
    const names = dbAppNames.value.get((q.database_id || '').toLowerCase())
    if (!names?.length) continue
    const prev = map.get(q.database_name) ?? []
    const merged = Array.from(new Set([...prev, ...names]))
    map.set(q.database_name, merged)
  }
  return map
})

const databaseFilterGroups = computed(() =>
  groupMarkedFirst(availableDatabases.value, (name) => bookmarkByDbName.value.get(name))
)

const filteredQueries = computed(() => {
  const needle = searchQuery.value.trim().toLowerCase()
  return queries.value.filter((q) => {
    const srv = serverById.value.get(q.server_id)
    if (onlyFavorites.value && !q.is_favorite) return false
    if (selectedServerFilter.value && q.server_id !== selectedServerFilter.value) return false
    if (selectedEngineFilter.value && srv?.engine !== selectedEngineFilter.value) return false
    if (selectedDatabaseFilter.value && q.database_name !== selectedDatabaseFilter.value) return false
    if (selectedGroup.value && q.group_name.trim() !== selectedGroup.value) return false
    if (selectedTag.value && !(q.tags ?? []).some((tg) => tg.toLowerCase() === selectedTag.value.toLowerCase())) {
      return false
    }
    if (!needle) return true
    return (
      q.title.toLowerCase().includes(needle) ||
      q.description.toLowerCase().includes(needle) ||
      q.sql_text.toLowerCase().includes(needle) ||
      q.database_name.toLowerCase().includes(needle) ||
      q.group_name.toLowerCase().includes(needle) ||
      (srv?.name ?? '').toLowerCase().includes(needle) ||
      (srv?.engine ?? '').includes(needle) ||
      (q.tags ?? []).some((tg) => tg.toLowerCase().includes(needle))
    )
  })
})

const sortedQueries = computed(() => {
  const list = [...filteredQueries.value]
  const srvName = (q: SavedQueryRecord): string => serverById.value.get(q.server_id)?.name ?? q.server_id
  if (sortMode.value === 'title') list.sort((a, b) => a.title.localeCompare(b.title))
  else if (sortMode.value === 'updated') list.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
  else if (sortMode.value === 'server') list.sort((a, b) => srvName(a).localeCompare(srvName(b)) || a.title.localeCompare(b.title))
  if (groupByFolder.value) {
    // Folders are built per page: keep each one contiguous across pages (stable sort keeps the chosen order inside it).
    list.sort((a, b) => {
      const ga = a.group_name.trim()
      const gb = b.group_name.trim()
      if (!ga !== !gb) return ga ? -1 : 1
      return ga.localeCompare(gb)
    })
  }
  return list
})

const hasActiveFilters = computed(
  () =>
    Boolean(searchQuery.value.trim()) ||
    Boolean(selectedGroup.value) ||
    Boolean(selectedServerFilter.value) ||
    Boolean(selectedEngineFilter.value) ||
    Boolean(selectedDatabaseFilter.value) ||
    Boolean(selectedTag.value) ||
    onlyFavorites.value
)

const runnerServer = computed(() =>
  runnerQuery.value ? servers.value.find((s) => s.id === runnerQuery.value?.server_id) ?? null : null
)

watch(
  [searchQuery, selectedGroup, selectedServerFilter, selectedEngineFilter, selectedDatabaseFilter, selectedTag, onlyFavorites, sortMode, groupByFolder, pageSize],
  () => {
    page.value = 1
  }
)

watch(availableDatabases, (list) => {
  if (selectedDatabaseFilter.value && !list.includes(selectedDatabaseFilter.value)) selectedDatabaseFilter.value = ''
})

watch(
  () => [filteredQueries.value.length, pageSize.value] as const,
  ([total, size]) => {
    const maxPage = Math.max(1, Math.ceil(total / size))
    if (page.value > maxPage) page.value = maxPage
  }
)

function clearFilters(): void {
  searchQuery.value = ''
  selectedGroup.value = ''
  selectedServerFilter.value = ''
  selectedEngineFilter.value = ''
  selectedDatabaseFilter.value = ''
  selectedTag.value = ''
  onlyFavorites.value = false
}

function toggleGroupExpanded(key: string): void {
  expandedGroups[key] = expandedGroups[key] === false
}

function setAllGroupsExpanded(expanded: boolean): void {
  for (const q of filteredQueries.value) {
    const key = q.group_name.trim() || '__ungrouped__'
    expandedGroups[key] = expanded
  }
}

function openCreateModal(draftOverride?: Partial<SavedQueryRecord>): void {
  editingQuery.value = null
  formDraft.value = draftOverride ?? {
    server_id: selectedServerFilter.value || servers.value[0]?.id || '',
    group_name: selectedGroup.value,
  }
  formError.value = null
  showFormModal.value = true
}

function openEditModal(rec: SavedQueryRecord): void {
  showRunnerModal.value = false
  editingQuery.value = rec
  formDraft.value = null
  formError.value = null
  showFormModal.value = true
}

function openDuplicateModal(rec: SavedQueryRecord): void {
  editingQuery.value = null
  formDraft.value = {
    ...rec,
    id: '',
    title: rec.title ? t('queries.copySuffix', { title: rec.title }) : '',
  }
  formError.value = null
  showFormModal.value = true
}

function openRunnerModal(rec: SavedQueryRecord, autoRun: boolean): void {
  runnerQuery.value = rec
  runnerAutoRun.value = autoRun && !adHocDisabled.value
  showRunnerModal.value = true
}

function applyPendingServerFilterIfPresent(): void {
  const srvId = appStore.consumePendingQueriesServerId()
  if (!srvId) return
  if (servers.value.some((s) => s.id === srvId)) {
    selectedServerFilter.value = srvId
  }
}

function applyPendingDraftIfPresent(): void {
  const draft = appStore.consumePendingQueryDraft()
  if (!draft) return
  openCreateModal({
    server_id: draft.serverId || servers.value[0]?.id || '',
    database_id: draft.databaseId,
    database_name: draft.databaseName,
    title: draft.title,
    related_routine_id: draft.relatedRoutineId || '',
    recommended_account: draft.recommendedAccount || '',
    sql_text: draft.sqlText || '',
  })
}

function applyPendingSavedQueryIfPresent(): void {
  if (!initialLoaded.value) return
  const savedQueryId = appStore.consumePendingSavedQueryId()
  if (!savedQueryId) return
  const found = queries.value.find((q) => q.id === savedQueryId)
  if (!found) return
  showFormModal.value = false
  showImportModal.value = false
  deleteTarget.value = null
  openRunnerModal(found, false)
}

async function loadDbBookmarks(): Promise<void> {
  try {
    dbBookmarks.value = indexDbBookmarks((await api.listCatalogBookmarks('database', '', '', false, '')) ?? [])
  } catch {
    // Marks only decorate the database pickers; they keep working without them.
  }
  try {
    const client = getApi()
    if (typeof client.listAllApplicationAssetLinks === 'function') {
      dbAppNames.value = indexDbAppNames((await client.listAllApplicationAssetLinks()) ?? [])
    }
  } catch {
    // Non-fatal decoration
  }
}

async function fetchInitial(): Promise<void> {
  void loadDbBookmarks()
  loading.value = true
  error.value = null
  try {
    const [, qList] = await Promise.all([
      serversStore.fetchServers(),
      api.listSavedQueries('', '', '', '', false, ''),
    ])
    if (serversStore.error) {
      throw new Error(serversStore.error)
    }
    queries.value = qList ?? []
    if (importTargetServerId.value && !servers.value.some((s) => s.id === importTargetServerId.value)) {
      importTargetServerId.value = ''
    }
    if (selectedServerFilter.value && !servers.value.some((s) => s.id === selectedServerFilter.value)) {
      selectedServerFilter.value = ''
    }
    initialLoaded.value = true
    loading.value = false
    applyPendingServerFilterIfPresent()
    applyPendingDraftIfPresent()
    applyPendingSavedQueryIfPresent()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

watch(servers, (list) => {
  if (importTargetServerId.value && !list.some((s) => s.id === importTargetServerId.value)) {
    importTargetServerId.value = ''
  }
  if (selectedServerFilter.value && !list.some((s) => s.id === selectedServerFilter.value)) {
    selectedServerFilter.value = ''
  }
})

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  void fetchInitial()
})

onActivated(() => {
  isViewActive.value = true
  // A failed first load would otherwise never be retried while the catalog version stays the same.
  if ((!initialLoaded.value && !loading.value) || serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    void fetchInitial()
  } else {
    // Marks are edited in other tabs (Bitácora) without bumping the catalog version.
    void loadDbBookmarks()
    applyPendingServerFilterIfPresent()
    applyPendingDraftIfPresent()
    if (!loading.value) {
      applyPendingSavedQueryIfPresent()
    }
  }
})

onDeactivated(() => {
  isViewActive.value = false
})

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      void fetchInitial()
    }
  }
)

watch(
  () => appStore.pendingQueryDraft,
  (draft) => {
    if (draft) applyPendingDraftIfPresent()
  }
)

watch(
  () => appStore.pendingQueriesServerId,
  (srvId) => {
    if (srvId) applyPendingServerFilterIfPresent()
  }
)

watch(
  () => appStore.pendingSavedQueryId,
  (savedQueryId) => {
    if (savedQueryId && isViewActive.value && initialLoaded.value && !loading.value) {
      applyPendingSavedQueryIfPresent()
    }
  }
)

async function handleSaveForm(rec: SavedQueryRecord, runAfter: boolean): Promise<void> {
  savingForm.value = true
  formError.value = null
  notice.value = null
  try {
    const saved = await api.saveSavedQuery(rec)
    const exists = queries.value.some((q) => q.id === saved.id)
    queries.value = exists
      ? queries.value.map((q) => (q.id === saved.id ? saved : q))
      : [saved, ...queries.value]
    showFormModal.value = false
    notice.value = t('queries.savedNotice', { title: saved.title })
    if (runAfter && !adHocDisabled.value) {
      openRunnerModal(saved, true)
    }
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingForm.value = false
  }
}

async function handleToggleFavorite(rec: SavedQueryRecord): Promise<void> {
  error.value = null
  try {
    const updated = await api.saveSavedQuery({ ...rec, is_favorite: !rec.is_favorite })
    queries.value = queries.value.map((q) => (q.id === updated.id ? updated : q))
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleCopySQL(sql: string): Promise<void> {
  if (!sql) return
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(sql)
    }
    notice.value = t('queries.sqlCopiedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

function handleAddToBasket(rec: SavedQueryRecord): void {
  basket.addSavedQuery(rec.id, rec.title || rec.id)
  notice.value = t('map.basketAddedNotice', { label: rec.title || rec.id, count: basket.totalCount })
}

async function handleExportJSON(ids: string[], defaultFilename: string): Promise<void> {
  error.value = null
  try {
    const raw = await api.exportSavedQueriesJSON(ids)
    const path = await api.saveTextExportFile(defaultFilename, 'JSON Files (*.json)', '*.json', raw)
    if (path) {
      notice.value = t('queries.exportedLibNotice', { path })
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

const importJsonPreview = computed(() => {
  const raw = importRawJSON.value.trim()
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as unknown
    const list = Array.isArray(parsed)
      ? parsed
      : parsed && typeof parsed === 'object' && Array.isArray((parsed as { queries?: unknown[] }).queries)
        ? (parsed as { queries: unknown[] }).queries
        : null
    if (!list) return { valid: false, count: 0, dbs: '' }
    const dbNames = Array.from(
      new Set(
        list
          .map((item) =>
            item && typeof item === 'object' && typeof (item as { database_name?: unknown }).database_name === 'string'
              ? (item as { database_name: string }).database_name.trim()
              : ''
          )
          .filter(Boolean)
      )
    )
    return {
      valid: true,
      count: list.length,
      dbs: dbNames.length > 0 ? dbNames.join(', ') : t('queries.databasePlaceholder'),
    }
  } catch {
    return { valid: false, count: 0, dbs: '' }
  }
})

async function handleImportLibrary(): Promise<void> {
  if (!importTargetServerId.value || !importRawJSON.value.trim()) return
  importing.value = true
  error.value = null
  try {
    const imported = await api.importSavedQueriesJSON(importRawJSON.value, importTargetServerId.value)
    queries.value = await api.listSavedQueries('', '', '', '', false, '')
    showImportModal.value = false
    importRawJSON.value = ''
    importTargetServerId.value = ''
    notice.value = t('queries.importedNotice', { count: imported.length })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    importing.value = false
  }
}

async function confirmDelete(): Promise<void> {
  if (!deleteTarget.value) return
  deleting.value = true
  error.value = null
  try {
    await api.deleteSavedQuery(deleteTarget.value.id)
    queries.value = queries.value.filter((q) => q.id !== deleteTarget.value?.id)
    if (runnerQuery.value?.id === deleteTarget.value.id) {
      showRunnerModal.value = false
      runnerQuery.value = null
    }
    deleteTarget.value = null
    notice.value = t('queries.deletedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <section class="space-y-4">
    <header class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('queries.title') }}</h2>
        <p class="max-w-2xl text-xs text-slate-600">{{ t('queries.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <span class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1 text-[11px] font-semibold text-emerald-900">
          <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
          {{ t('queries.privacyBanner') }}
        </span>
        <button
          type="button"
          data-testid="query-import-lib-btn"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="error = null; showImportModal = true"
        >
          <Upload class="h-3.5 w-3.5" />
          {{ t('queries.importBtn') }}
        </button>
        <button
          type="button"
          data-testid="query-export-lib-btn"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50"
          @click="handleExportJSON([], 'tejonmap-consultas.json')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('queries.exportLibBtn') }}
        </button>
        <button
          type="button"
          data-testid="query-new-btn"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3.5 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-[#07663E]"
          @click="openCreateModal()"
        >
          <Plus class="h-3.5 w-3.5" />
          {{ t('queries.newBtn') }}
        </button>
      </div>
    </header>

    <PolicyBanner
      v-if="adHocDisabled"
      test-id="queries-policy-banner"
      :message="t('queries.adHocPolicyBanner')"
    />

    <div v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-800">
      {{ error }}
    </div>
    <div v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs text-emerald-900">
      {{ notice }}
    </div>

    <div class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-3.5 text-xs shadow-sm">
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-[180px] flex-1">
          <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
          <input
            v-model="searchQuery"
            type="text"
            data-testid="query-search-input"
            :placeholder="t('queries.searchPlaceholder')"
            class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <select v-model="selectedServerFilter" data-testid="query-server-filter" class="min-w-0 max-w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="">{{ t('queries.allServers') }}</option>
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }}</option>
        </select>

        <select v-if="availableEngines.length > 1" v-model="selectedEngineFilter" data-testid="query-engine-filter" class="min-w-0 max-w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="">{{ t('queries.allEngines') }}</option>
          <option v-for="eng in availableEngines" :key="eng" :value="eng">{{ eng }}</option>
        </select>

        <select v-if="availableDatabases.length > 1" v-model="selectedDatabaseFilter" data-testid="query-database-filter" class="min-w-0 max-w-[18rem] rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="">{{ t('queries.allDatabases') }}</option>
          <optgroup v-for="grp in databaseFilterGroups" :key="grp.label" :label="grp.label">
            <option v-for="db in grp.items" :key="db" :value="db">{{ dbOptionText(db, bookmarkByDbName.get(db), appNamesByDbName.get(db)) }}</option>
          </optgroup>
          <template v-if="databaseFilterGroups.length === 0">
            <option v-for="db in availableDatabases" :key="db" :value="db">{{ dbOptionText(db, bookmarkByDbName.get(db), appNamesByDbName.get(db)) }}</option>
          </template>
        </select>

        <select v-model="selectedGroup" data-testid="query-group-filter" class="min-w-0 max-w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="">{{ t('queries.allGroups') }}</option>
          <option v-for="grp in existingGroups" :key="grp" :value="grp">{{ grp }}</option>
        </select>

        <select v-if="availableTags.length > 0" v-model="selectedTag" data-testid="query-tag-filter" class="min-w-0 max-w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="">{{ t('queries.allTags') }}</option>
          <option v-for="tg in availableTags" :key="tg" :value="tg">#{{ tg }}</option>
        </select>

        <select v-model="sortMode" data-testid="query-sort-select" :aria-label="t('queries.sortAria')" class="min-w-0 max-w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs">
          <option value="default">{{ t('queries.sortDefault') }}</option>
          <option value="title">{{ t('queries.sortTitle') }}</option>
          <option value="updated">{{ t('queries.sortUpdated') }}</option>
          <option value="server">{{ t('queries.sortServer') }}</option>
        </select>

        <label class="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-slate-300 px-2.5 py-1.5 font-medium text-slate-700 hover:bg-slate-50">
          <input v-model="onlyFavorites" type="checkbox" data-testid="query-favorites-filter" class="rounded border-slate-300 text-amber-500" />
          <Star class="h-3.5 w-3.5 fill-amber-400 text-amber-500" />
          {{ t('queries.favoritesOnly') }}
        </label>

        <div class="inline-flex overflow-hidden rounded-lg border border-slate-300">
          <button
            type="button"
            data-testid="query-view-table"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 font-medium"
            :class="viewMode === 'table' ? 'bg-tejon-navy text-white' : 'bg-white text-slate-700 hover:bg-slate-50'"
            @click="viewMode = 'table'"
          >
            <List class="h-3.5 w-3.5" />
            {{ t('queries.viewTable') }}
          </button>
          <button
            type="button"
            data-testid="query-view-cards"
            class="inline-flex items-center gap-1 border-l border-slate-300 px-2.5 py-1.5 font-medium"
            :class="viewMode === 'cards' ? 'bg-tejon-navy text-white' : 'bg-white text-slate-700 hover:bg-slate-50'"
            @click="viewMode = 'cards'"
          >
            <LayoutGrid class="h-3.5 w-3.5" />
            {{ t('queries.viewCards') }}
          </button>
        </div>

        <button
          type="button"
          data-testid="query-groupby-toggle"
          class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 font-medium"
          :class="groupByFolder ? 'border-tejon-emerald bg-emerald-50 text-tejon-emerald-dark' : 'border-slate-300 bg-white text-slate-700'"
          @click="groupByFolder = !groupByFolder"
        >
          <FolderKanban class="h-3.5 w-3.5" />
          {{ t('queries.groupByFolder') }}
        </button>

        <template v-if="groupByFolder && groupCounts.length > 0">
          <button type="button" class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2 py-1.5 text-slate-600 hover:bg-slate-50" :title="t('queries.expandGroups')" @click="setAllGroupsExpanded(true)">
            <ChevronsUpDown class="h-3.5 w-3.5" />
          </button>
          <button type="button" class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2 py-1.5 text-slate-600 hover:bg-slate-50" :title="t('queries.collapseGroups')" @click="setAllGroupsExpanded(false)">
            <ChevronsDownUp class="h-3.5 w-3.5" />
          </button>
        </template>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2">
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            data-testid="query-pill-all"
            class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
            :class="!selectedGroup ? 'border-tejon-navy bg-tejon-navy text-white' : 'border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100'"
            @click="selectedGroup = ''"
          >
            {{ t('queries.allGroupsPill', { count: queries.length }) }}
          </button>
          <button
            v-for="grp in showAllGroupPills ? groupCounts : groupCounts.slice(0, GROUP_PILL_CAP)"
            :key="grp.name"
            type="button"
            :data-testid="`query-pill-${grp.name}`"
            class="rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
            :class="selectedGroup === grp.name ? 'border-tejon-emerald bg-tejon-emerald-dark text-white' : 'border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100'"
            @click="selectedGroup = selectedGroup === grp.name ? '' : grp.name"
          >
            {{ grp.name }} ({{ grp.count }})
          </button>
          <button
            v-if="groupCounts.length > GROUP_PILL_CAP"
            type="button"
            data-testid="query-pills-toggle"
            class="rounded-full px-2 py-0.5 text-[11px] font-semibold text-tejon-emerald-dark hover:underline"
            @click="showAllGroupPills = !showAllGroupPills"
          >
            {{ showAllGroupPills ? t('queries.showFewerGroups') : t('queries.showMoreGroups', { count: groupCounts.length - GROUP_PILL_CAP }) }}
          </button>
        </div>

        <div class="flex items-center gap-3 text-[11px] text-slate-500">
          <span>{{ t('queries.showingCount', { shown: filteredQueries.length, total: queries.length }) }}</span>
          <button v-if="hasActiveFilters" type="button" data-testid="queries-clear-filters" class="font-semibold text-tejon-emerald-dark hover:underline" @click="clearFilters">
            {{ t('queries.clearFilters') }}
          </button>
        </div>
      </div>
    </div>

    <QueryLibraryList
      v-if="initialLoaded"
      :queries="sortedQueries"
      :servers="servers"
      :view-mode="viewMode"
      :group-by-folder="groupByFolder"
      :expanded-groups="expandedGroups"
      :page="page"
      :page-size="pageSize"
      :total-filtered="filteredQueries.length"
      :ad-hoc-disabled="adHocDisabled"
      @run="openRunnerModal($event, false)"
      @inspect="openRunnerModal($event, false)"
      @edit="openEditModal"
      @duplicate="openDuplicateModal"
      @toggle-favorite="handleToggleFavorite"
      @add-basket="handleAddToBasket"
      @copy-sql="handleCopySQL($event.sql_text)"
      @export-one="handleExportJSON([$event.id], 'consulta-sql.json')"
      @request-delete="error = null; deleteTarget = $event"
      @toggle-group="toggleGroupExpanded"
      @update:page="page = $event"
      @update:page-size="pageSize = $event"
    />

    <QueryFormModal
      :open="showFormModal"
      :editing="editingQuery"
      :draft="formDraft"
      :servers="servers"
      :existing-groups="existingGroups"
      :existing-tags="availableTags"
      :db-bookmarks="dbBookmarks"
      :db-app-names="dbAppNames"
      :saving="savingForm"
      :error="formError"
      :ad-hoc-disabled="adHocDisabled"
      @close="showFormModal = false"
      @save="handleSaveForm"
    />

    <QueryRunnerModal
      :open="showRunnerModal"
      :query="runnerQuery"
      :server="runnerServer"
      :db-bookmarks="dbBookmarks"
      :db-app-names="dbAppNames"
      :auto-run="runnerAutoRun"
      @close="showRunnerModal = false"
      @edit="openEditModal"
      @add-basket="handleAddToBasket"
      @copy-sql="handleCopySQL"
    />

    <div
      v-if="showImportModal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="query-import-modal-title"
      data-testid="query-import-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
      @click.self="!importing && (showImportModal = false)"
    >
      <div ref="importModalRef" tabindex="-1" class="w-full max-w-lg space-y-3 rounded-2xl border border-slate-200 bg-white p-5 shadow-2xl">
        <div class="flex items-center justify-between">
          <h3 id="query-import-modal-title" class="text-sm font-bold text-tejon-navy">{{ t('queries.importTitle') }}</h3>
          <button
            type="button"
            :disabled="importing"
            :aria-label="t('common.close')"
            class="rounded p-1 text-slate-500 hover:text-slate-700 disabled:opacity-45"
            @click="showImportModal = false"
          >
            <X class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
        <div class="text-xs">
          <label for="import-target-srv" class="block font-semibold text-slate-700">{{ t('queries.importTargetServerLabel') }}</label>
          <select id="import-target-srv" v-model="importTargetServerId" class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5">
            <option value="">{{ t('queries.importSelectServerOption') }}</option>
            <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }} ({{ srv.engine }})</option>
          </select>
        </div>
        <p v-if="importJsonPreview" class="text-[11px]" :class="importJsonPreview.valid ? 'text-slate-600' : 'text-amber-700'">
          {{
            importJsonPreview.valid
              ? t('queries.importPreviewSummary', { count: importJsonPreview.count, dbs: importJsonPreview.dbs })
              : t('queries.importPreviewInvalid')
          }}
        </p>
        <textarea
          v-model="importRawJSON"
          rows="8"
          data-testid="query-import-textarea"
          :aria-label="t('queries.importPlaceholder')"
          :placeholder="t('queries.importPlaceholder')"
          class="w-full rounded-lg border border-slate-300 p-2.5 font-mono text-xs focus:border-tejon-emerald focus:outline-none"
        />
        <!-- The page-level alert sits behind this overlay; repeat it here so a rejected import is readable. -->
        <p v-if="error" role="alert" data-testid="query-import-error" class="whitespace-pre-wrap break-words rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <button type="button" :disabled="importing" class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50" @click="showImportModal = false">
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="query-import-apply-btn"
            :disabled="importing || !importTargetServerId || !importRawJSON.trim()"
            class="rounded-lg bg-tejon-emerald-dark px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
            @click="handleImportLibrary"
          >
            {{ t('queries.importApplyBtn') }}
          </button>
        </div>
      </div>
    </div>

    <div
      v-if="deleteTarget"
      role="dialog"
      aria-modal="true"
      aria-labelledby="query-delete-modal-title"
      data-testid="query-delete-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
      @click.self="!deleting && (deleteTarget = null)"
    >
      <div ref="deleteModalRef" tabindex="-1" class="w-full max-w-md space-y-3 rounded-2xl border border-slate-200 bg-white p-5 shadow-2xl">
        <h3 id="query-delete-modal-title" class="text-sm font-bold text-tejon-navy">{{ t('queries.deleteConfirmTitle') }}</h3>
        <p class="text-xs text-slate-600">{{ t('queries.deleteConfirmBody', { title: deleteTarget.title }) }}</p>
        <p v-if="error" role="alert" class="break-words rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">{{ error }}</p>
        <div class="flex justify-end gap-2 pt-1">
          <button type="button" :disabled="deleting" class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50" @click="deleteTarget = null">
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="query-delete-confirm-btn"
            :disabled="deleting"
            class="rounded-lg bg-red-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-45"
            @click="confirmDelete"
          >
            {{ t('queries.deleteConfirmBtn') }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
