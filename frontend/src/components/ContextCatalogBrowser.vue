<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import { AppWindow, Bookmark, Check, Database, FileCode2, FolderTree, Plus, Star } from 'lucide-vue-next'
import { useI18n, type MessageKey } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { dbStatusBadgeClass, dbStatusBilingualTerms, extractDatabaseStatus, type DatabaseStatus } from '../utils/dbStatus'
import { bookmarkSortRank, extractMarkerType, markerBadgeClass, markerDotClass, type MarkerType } from '../utils/markers'
import {
  getApi,
  type ApplicationRecord,
  type CatalogBookmarkRecord,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type DBObjectRecord,
  type RoutineRecord,
  type SavedQueryRecord,
  type ServerView,
} from '../types/api'

const SYSTEM_DB_NAMES = new Set([
  'master',
  'model',
  'msdb',
  'tempdb',
  'postgres',
  'template0',
  'template1',
  'information_schema',
  'mysql',
  'performance_schema',
  'sys',
])

const emit = defineEmits<{
  (e: 'added-feedback', count: number, dbName: string): void
  (e: 'important-added', count: number): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()

const servers = ref<ServerView[]>([])
const databases = ref<DatabaseRecord[]>([])
const selectedServerId = ref('')
const selectedDatabaseId = ref('')
const catalog = ref<DatabaseCatalogView | null>(null)
const savedQueries = ref<SavedQueryRecord[]>([])
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const applications = ref<ApplicationRecord[]>([])
const addingAppId = ref<string | null>(null)
const dbFilter = ref('')
const loadingCatalog = ref(false)
const filterText = ref('')
const schemaFilter = ref('')
const typeFilter = ref('')
const activeSection = ref<'objects' | 'routines' | 'queries' | 'bookmarks' | 'apps'>('objects')
const loadError = ref<string | null>(null)

// Rows rendered before "show more": a database with thousands of tables must not mount them all.
const RENDER_STEP = 200
const renderLimit = ref(RENDER_STEP)

let serversSeq = 0
let dbsSeq = 0
let catalogSeq = 0

function qualifiedName(schemaName: string, name: string): string {
  return schemaName ? `${schemaName}.${name}` : name
}

function markerLabel(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return t('bookmarks.marker_critical')
    case 'important':
      return t('bookmarks.marker_important')
    case 'review':
      return t('bookmarks.marker_review')
    case 'deprecated':
      return t('bookmarks.marker_deprecated')
  }
}

function dbStatusLabel(status: DatabaseStatus): string {
  return t(`logbook.dbStatus_${status}` as MessageKey)
}

const dbBookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of bookmarks.value) {
    if (b.target_kind === 'database' && b.target_id) {
      m.set(b.target_id, b)
    }
  }
  return m
})

function formatDbOption(db: DatabaseRecord): string {
  const bm = dbBookmarkMap.value.get(db.id)
  const marker = extractMarkerType(bm?.tags) as MarkerType | ''
  const status = extractDatabaseStatus(bm?.tags) as DatabaseStatus | ''
  const prefix = bm?.is_favorite ? '★ ' : marker ? '● ' : ''
  const suffix = status ? ` [${dbStatusLabel(status)}]` : ''
  return `${prefix}${db.name}${suffix}`
}

function matchesDbFilter(db: DatabaseRecord): boolean {
  const needle = dbFilter.value.trim().toLowerCase()
  if (!needle || db.id === selectedDatabaseId.value) return true
  const bm = dbBookmarkMap.value.get(db.id)
  const status = extractDatabaseStatus(bm?.tags) as DatabaseStatus | ''
  const note = serversStore.databaseNotes[annotationKeyDatabase(selectedServerId.value, db.name)] ?? ''
  const hay = `${db.name} ${dbStatusBilingualTerms(status)} ${note} ${(bm?.tags ?? []).join(' ')}`.toLowerCase()
  return hay.includes(needle)
}

function sortDbsMarkedFirst(list: DatabaseRecord[]): DatabaseRecord[] {
  return [...list].sort((a, b) => {
    const rankDiff = bookmarkSortRank(dbBookmarkMap.value.get(a.id)) - bookmarkSortRank(dbBookmarkMap.value.get(b.id))
    if (rankDiff !== 0) return rankDiff
    return a.name.localeCompare(b.name)
  })
}

const userDatabases = computed(() =>
  sortDbsMarkedFirst(
    databases.value.filter((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()) && matchesDbFilter(d))
  )
)

const systemDatabases = computed(() =>
  sortDbsMarkedFirst(
    databases.value.filter((d) => SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()) && matchesDbFilter(d))
  )
)

const selectedDbMeta = computed(() => {
  const db = databases.value.find((d) => d.id === selectedDatabaseId.value)
  if (!db) return null
  const bm = dbBookmarkMap.value.get(db.id)
  const marker = extractMarkerType(bm?.tags) as MarkerType | ''
  const status = extractDatabaseStatus(bm?.tags) as DatabaseStatus | ''
  const note = serversStore.databaseNotes[annotationKeyDatabase(selectedServerId.value, db.name)] ?? ''
  if (!marker && !status && !note) return null
  return { db, marker, status, note }
})

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of bookmarks.value) {
    m.set(`${b.target_kind}:${b.target_id}`, b)
  }
  return m
})

// Membership as Sets: every visible row asks "is it in the basket?" and the basket can hold a whole database.
const objectIdSet = computed(() => new Set(basket.objectIds))
const routineIdSet = computed(() => new Set(basket.routineIds))

const schemaOptions = computed(() => {
  const names = new Set<string>()
  for (const o of catalog.value?.objects ?? []) names.add(o.schema_name)
  for (const r of catalog.value?.routines ?? []) names.add(r.schema_name)
  names.delete('')
  return [...names].sort((a, b) => a.localeCompare(b))
})

const typeOptions = computed(() => {
  const types =
    activeSection.value === 'routines'
      ? (catalog.value?.routines ?? []).map((r) => r.routine_type)
      : (catalog.value?.objects ?? []).filter((o) => !o.parent_object_id).map((o) => o.object_type)
  return [...new Set(types.filter(Boolean))].sort()
})

// Matches the qualified name too, so typing "dbo.ord" finds dbo.Orders.
function matchesFilters(schemaName: string, name: string, type: string): boolean {
  if (schemaFilter.value && schemaName !== schemaFilter.value) return false
  if (typeFilter.value && type !== typeFilter.value) return false
  const needle = filterText.value.trim().toLowerCase()
  return (
    !needle ||
    qualifiedName(schemaName, name).toLowerCase().includes(needle) ||
    type.toLowerCase().includes(needle)
  )
}

const filteredObjects = computed(() =>
  (catalog.value?.objects ?? []).filter(
    (o) => !o.parent_object_id && matchesFilters(o.schema_name, o.name, o.object_type)
  )
)

const filteredRoutines = computed(() =>
  (catalog.value?.routines ?? []).filter((r) => matchesFilters(r.schema_name, r.name, r.routine_type))
)

const filteredQueries = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  return savedQueries.value.filter((q) => {
    if (selectedServerId.value && q.server_id && q.server_id !== selectedServerId.value) return false
    if (!needle) return true
    return (
      q.title.toLowerCase().includes(needle) ||
      q.database_name.toLowerCase().includes(needle) ||
      q.group_name.toLowerCase().includes(needle)
    )
  })
})

const itemBookmarks = computed(() =>
  bookmarks.value.filter(
    (b) => (b.target_kind === 'object' || b.target_kind === 'routine') && Boolean(b.target_id)
  )
)

const filteredBookmarks = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  return itemBookmarks.value.filter((b) => {
    if (selectedServerId.value && b.server_id && b.server_id !== selectedServerId.value) return false
    if (!needle) return true
    return (
      b.label.toLowerCase().includes(needle) ||
      b.group_name.toLowerCase().includes(needle) ||
      b.tags.some((tg) => tg.toLowerCase().includes(needle))
    )
  })
})

const importantBookmarks = computed(() =>
  filteredBookmarks.value.filter((b) => {
    const tier = extractMarkerType(b.tags)
    return b.is_favorite || tier === 'critical' || tier === 'important'
  })
)

const isFiltering = computed(
  () => Boolean(filterText.value.trim()) || Boolean(schemaFilter.value) || Boolean(typeFilter.value)
)

const filteredApplications = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  return applications.value.filter((a) => {
    if (!needle) return true
    return (
      a.name.toLowerCase().includes(needle) ||
      a.kind.toLowerCase().includes(needle) ||
      (a.owner || '').toLowerCase().includes(needle) ||
      (a.notes || '').toLowerCase().includes(needle) ||
      (a.tags ?? []).some((tg) => tg.toLowerCase().includes(needle))
    )
  })
})

const activeTotal = computed(
  () =>
    ({
      objects: filteredObjects.value.length,
      routines: filteredRoutines.value.length,
      queries: filteredQueries.value.length,
      bookmarks: filteredBookmarks.value.length,
      apps: filteredApplications.value.length,
    })[activeSection.value]
)

// Bulk add/remove only for the two lists that grow with the database (objects, routines).
const bulkList = computed(() =>
  activeSection.value === 'objects'
    ? filteredObjects.value
    : activeSection.value === 'routines'
      ? filteredRoutines.value
      : []
)

const bulkInBasket = computed(() => {
  const inBasket = activeSection.value === 'routines' ? routineIdSet.value : objectIdSet.value
  return bulkList.value.filter((it) => inBasket.has(it.id)).length
})

function addFiltered(): void {
  const list = bulkList.value
  const labels: Record<string, string> = {}
  for (const it of list) labels[it.id] = qualifiedName(it.schema_name, it.name)
  const ids = list.map((it) => it.id)
  const before = basket.totalCount
  if (activeSection.value === 'routines') basket.addRoutines(ids, labels)
  else basket.addObjects(ids, labels)
  emit('added-feedback', basket.totalCount - before, catalog.value?.database.name ?? '')
}

function removeFiltered(): void {
  const drop = new Set(bulkList.value.map((it) => it.id))
  if (activeSection.value === 'routines') {
    basket.routineIds = basket.routineIds.filter((id) => !drop.has(id))
  } else {
    basket.objectIds = basket.objectIds.filter((id) => !drop.has(id))
  }
}

watch(catalog, () => {
  schemaFilter.value = ''
  typeFilter.value = ''
})

watch(activeSection, () => {
  typeFilter.value = ''
})

watch([filterText, schemaFilter, typeFilter, activeSection, catalog], () => {
  renderLimit.value = RENDER_STEP
})

async function loadCatalog(dbId: string): Promise<void> {
  const seq = ++catalogSeq
  if (!dbId) {
    catalog.value = null
    loadingCatalog.value = false
    return
  }
  const client = getApi()
  if (typeof client.listDatabaseCatalog !== 'function') {
    catalog.value = null
    loadingCatalog.value = false
    return
  }
  loadingCatalog.value = true
  loadError.value = null
  try {
    const res = await client.listDatabaseCatalog(dbId)
    if (seq !== catalogSeq) return
    catalog.value = res
  } catch (err) {
    if (seq !== catalogSeq) return
    loadError.value = err instanceof Error ? err.message : String(err)
    catalog.value = null
  } finally {
    if (seq === catalogSeq) {
      loadingCatalog.value = false
    }
  }
}

async function onServerChange(serverId: string, preferredDbId = ''): Promise<void> {
  const seq = ++dbsSeq
  selectedServerId.value = serverId
  selectedDatabaseId.value = ''
  catalogSeq++
  loadingCatalog.value = false
  catalog.value = null
  loadError.value = null
  const client = getApi()
  if (!serverId || typeof client.listServerDatabases !== 'function') {
    databases.value = []
    return
  }
  try {
    const dbs = (await client.listServerDatabases(serverId)) ?? []
    if (seq !== dbsSeq) return
    databases.value = dbs
    const preferred = preferredDbId ? dbs.find((d) => d.id === preferredDbId) : undefined
    const firstUser = dbs.find((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
    const targetDb = preferred ?? firstUser ?? dbs[0]
    if (targetDb) {
      selectedDatabaseId.value = targetDb.id
      await loadCatalog(targetDb.id)
    }
  } catch (err) {
    if (seq !== dbsSeq) return
    loadError.value = err instanceof Error ? err.message : String(err)
    databases.value = []
  }
}

async function onDatabaseChange(dbId: string): Promise<void> {
  selectedDatabaseId.value = dbId
  await loadCatalog(dbId)
}

async function loadInitialCatalog(): Promise<void> {
  const seq = ++serversSeq
  const prevServerId = selectedServerId.value
  const prevDbId = selectedDatabaseId.value
  const client = getApi()
  loadError.value = null
  try {
    const [srvList, sqList, bmList, appList] = await Promise.all([
      client.listServers(),
      typeof client.listSavedQueries === 'function'
        ? client.listSavedQueries('', '', '', '', false, '')
        : Promise.resolve([]),
      typeof client.listCatalogBookmarks === 'function'
        ? client.listCatalogBookmarks('', '', '', false, '')
        : Promise.resolve([]),
      typeof client.listApplications === 'function'
        ? client.listApplications({})
        : Promise.resolve([]),
    ])
    if (seq !== serversSeq) return
    servers.value = srvList ?? []
    savedQueries.value = sqList ?? []
    bookmarks.value = bmList ?? []
    applications.value = appList ?? []
    const preferred = srvList.find((s) => s.id === prevServerId) ?? srvList[0]
    if (preferred) {
      await onServerChange(preferred.id, preferred.id === prevServerId ? prevDbId : '')
    } else {
      databases.value = []
      selectedServerId.value = ''
      selectedDatabaseId.value = ''
      catalog.value = null
    }
  } catch (err) {
    if (seq !== serversSeq) return
    servers.value = []
    loadError.value = err instanceof Error ? err.message : String(err)
  }
}

let wasDeactivated = false

onMounted(() => {
  void loadInitialCatalog()
})

onDeactivated(() => {
  wasDeactivated = true
})

onActivated(() => {
  if (!wasDeactivated) return
  wasDeactivated = false
  void loadInitialCatalog()
})

watch(
  () => [serversStore.catalogVersion, appStore.applicationsVersion],
  () => {
    void loadInitialCatalog()
  }
)

function toggleObject(obj: DBObjectRecord): void {
  if (objectIdSet.value.has(obj.id)) {
    basket.removeObject(obj.id)
  } else {
    basket.addObject(obj.id, qualifiedName(obj.schema_name, obj.name))
  }
}

function toggleRoutine(rt: RoutineRecord): void {
  if (routineIdSet.value.has(rt.id)) {
    basket.removeRoutine(rt.id)
  } else {
    basket.addRoutine(rt.id, qualifiedName(rt.schema_name, rt.name))
  }
}

function toggleSavedQuery(sq: SavedQueryRecord): void {
  if (basket.savedQueryIds.includes(sq.id)) {
    basket.removeSavedQuery(sq.id)
  } else {
    basket.addSavedQuery(sq.id, sq.title || sq.id)
  }
}

function toggleBookmarkItem(bm: CatalogBookmarkRecord): void {
  if (bm.target_kind === 'routine') {
    if (routineIdSet.value.has(bm.target_id)) basket.removeRoutine(bm.target_id)
    else basket.addRoutine(bm.target_id, bm.label || bm.target_id)
    return
  }
  if (objectIdSet.value.has(bm.target_id)) basket.removeObject(bm.target_id)
  else basket.addObject(bm.target_id, bm.label || bm.target_id)
}

function isBookmarkInBasket(bm: CatalogBookmarkRecord): boolean {
  return bm.target_kind === 'routine'
    ? routineIdSet.value.has(bm.target_id)
    : objectIdSet.value.has(bm.target_id)
}

function addImportantBookmarks(): void {
  const list = importantBookmarks.value
  if (list.length === 0) return
  const objLabels: Record<string, string> = {}
  const objIds: string[] = []
  const rtLabels: Record<string, string> = {}
  const rtIds: string[] = []
  for (const bm of list) {
    if (bm.target_kind === 'routine') {
      rtIds.push(bm.target_id)
      rtLabels[bm.target_id] = bm.label || bm.target_id
    } else {
      objIds.push(bm.target_id)
      objLabels[bm.target_id] = bm.label || bm.target_id
    }
  }
  if (objIds.length > 0) basket.addObjects(objIds, objLabels)
  if (rtIds.length > 0) basket.addRoutines(rtIds, rtLabels)
  emit('important-added', objIds.length + rtIds.length)
}

function addAllDatabase(): void {
  const c = catalog.value
  if (!c) return
  basket.addDatabase(c.database.id, c.database.name)
  const objLabels: Record<string, string> = {}
  const objIds = (c.objects ?? []).map((o) => {
    objLabels[o.id] = qualifiedName(o.schema_name, o.name)
    return o.id
  })
  const rtLabels: Record<string, string> = {}
  const rtIds = (c.routines ?? []).map((r) => {
    rtLabels[r.id] = qualifiedName(r.schema_name, r.name)
    return r.id
  })
  if (objIds.length > 0) basket.addObjects(objIds, objLabels)
  if (rtIds.length > 0) basket.addRoutines(rtIds, rtLabels)
  emit('added-feedback', objIds.length + rtIds.length + 1, c.database.name)
}

async function addApplicationFootprint(app: ApplicationRecord): Promise<void> {
  const client = getApi()
  if (typeof client.getApplicationDetail !== 'function') return
  addingAppId.value = app.id
  loadError.value = null
  try {
    const detail = await client.getApplicationDetail(app.id)
    let added = 0
    for (const a of detail.assets ?? []) {
      if (!a.resolved) continue
      if (a.asset_kind === 'server' && a.server_id) {
        basket.addServer(a.server_id, a.server_name || a.display_name)
        added++
      } else if (a.asset_kind === 'database' && a.database_id) {
        basket.addDatabase(a.database_id, a.database_name || a.display_name)
        added++
      } else if (a.asset_kind === 'object' && a.object_id) {
        basket.addObject(a.object_id, a.display_name)
        added++
      } else if (a.asset_kind === 'routine' && a.routine_id) {
        basket.addRoutine(a.routine_id, a.display_name)
        added++
      }
    }
    if (detail.application?.notes?.trim()) {
      basket.appendDomainRule(`${detail.application.name}: ${detail.application.notes.trim()}`)
    }
    emit('added-feedback', added, detail.application?.name || app.name)
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    addingAppId.value = null
  }
}

function addTablesOnly(): void {
  const c = catalog.value
  if (!c) return
  const tables = (c.objects ?? []).filter((o) => {
    const k = (o.object_type || '').toLowerCase()
    return !k || k.includes('table') || k === 'view' || k === 'synonym'
  })
  const labels: Record<string, string> = {}
  const ids = tables.map((o) => {
    labels[o.id] = qualifiedName(o.schema_name, o.name)
    return o.id
  })
  if (ids.length > 0) basket.addObjects(ids, labels)
  emit('added-feedback', ids.length, c.database.name)
}
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
    <div class="flex items-center gap-2">
      <FolderTree class="h-4 w-4 text-tejon-emerald-dark" />
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.catalogTitle') }}</h3>
    </div>

    <p
      v-if="loadError"
      role="alert"
      data-testid="catalog-load-error"
      class="whitespace-pre-wrap break-words rounded bg-red-50 px-2.5 py-1.5 text-[11px] text-red-700"
    >
      {{ loadError }}
    </p>

    <p
      v-if="servers.length === 0 && !loadError"
      class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-2 text-slate-500"
    >
      {{ t('context.catalogEmpty') }}
    </p>

    <div v-else-if="servers.length > 0" class="space-y-3">
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <div>
          <label for="context-catalog-server" class="block text-[11px] font-semibold text-slate-600">{{ t('context.catalogServerLabel') }}</label>
          <select
            id="context-catalog-server"
            :value="selectedServerId"
            data-testid="catalog-server-select"
            class="mt-1 w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            @change="onServerChange(($event.target as HTMLSelectElement).value)"
          >
            <option v-for="srv in servers" :key="srv.id" :value="srv.id">
              {{ srv.name }} ({{ srv.engine }})
            </option>
          </select>
        </div>

        <div>
          <label for="context-catalog-db" class="block text-[11px] font-semibold text-slate-600">{{ t('context.catalogDbLabel') }}</label>
          <input
            v-if="databases.length > 0"
            v-model="dbFilter"
            type="text"
            data-testid="catalog-db-filter"
            :aria-label="t('context.catalogDbFilterPlaceholder')"
            :placeholder="t('context.catalogDbFilterPlaceholder')"
            class="mt-1 w-full rounded border border-slate-300 bg-white px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
          />
          <select
            id="context-catalog-db"
            :value="selectedDatabaseId"
            data-testid="catalog-db-select"
            class="mt-1 w-full rounded border border-slate-300 bg-white px-2 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            @change="onDatabaseChange(($event.target as HTMLSelectElement).value)"
          >
            <optgroup v-if="userDatabases.length > 0" :label="t('context.catalogUserDbsGroup')">
              <option
                v-for="db in userDatabases"
                :key="db.id"
                :value="db.id"
                :title="serversStore.databaseNotes[annotationKeyDatabase(selectedServerId, db.name)] || undefined"
              >
                {{ formatDbOption(db) }}
              </option>
            </optgroup>
            <optgroup v-if="systemDatabases.length > 0" :label="t('context.catalogSystemDbsGroup')">
              <option
                v-for="db in systemDatabases"
                :key="db.id"
                :value="db.id"
                :title="serversStore.databaseNotes[annotationKeyDatabase(selectedServerId, db.name)] || undefined"
              >
                {{ formatDbOption(db) }}
              </option>
            </optgroup>
          </select>
          <div
            v-if="selectedDbMeta"
            data-testid="catalog-selected-db-meta"
            class="mt-1 flex flex-wrap items-center gap-1.5 text-[10px]"
          >
            <span
              v-if="selectedDbMeta.marker"
              class="inline-flex items-center gap-1 rounded border px-1.5 py-0.5 font-semibold"
              :class="markerBadgeClass(selectedDbMeta.marker)"
            >
              <span class="h-1.5 w-1.5 rounded-full" :class="markerDotClass(selectedDbMeta.marker)" />
              {{ markerLabel(selectedDbMeta.marker) }}
            </span>
            <span
              v-if="selectedDbMeta.status"
              class="rounded border px-1.5 py-0.5 font-semibold"
              :class="dbStatusBadgeClass(selectedDbMeta.status)"
            >
              {{ dbStatusLabel(selectedDbMeta.status) }}
            </span>
            <span v-if="selectedDbMeta.note" class="truncate text-slate-500" :title="selectedDbMeta.note">
              {{ selectedDbMeta.note }}
            </span>
          </div>
        </div>
      </div>

      <div v-if="catalog" class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="catalog-add-all-db"
          class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E]"
          @click="addAllDatabase"
        >
          <Database class="h-3 w-3" />
          {{ t('context.catalogAddAllDb') }}
        </button>
        <button
          type="button"
          data-testid="catalog-add-tables-only"
          class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
          @click="addTablesOnly"
        >
          <Plus class="h-3 w-3" />
          {{ t('context.catalogAddTablesOnly') }}
        </button>
        <button
          v-if="importantBookmarks.length > 0"
          type="button"
          data-testid="catalog-add-important-btn"
          class="inline-flex items-center gap-1 rounded-md border border-amber-300 bg-amber-50 px-2.5 py-1 text-[11px] font-semibold text-amber-900 hover:bg-amber-100"
          @click="addImportantBookmarks"
        >
          <Star class="h-3 w-3 fill-amber-400 text-amber-500" />
          {{ t('context.catalogAddImportantBtn', { count: importantBookmarks.length }) }}
        </button>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap rounded-md border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
          <button
            type="button"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'objects' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            :aria-pressed="activeSection === 'objects'"
            @click="activeSection = 'objects'"
          >
            {{ t('context.catalogObjectsTab', { count: filteredObjects.length }) }}
          </button>
          <button
            type="button"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'routines' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            :aria-pressed="activeSection === 'routines'"
            @click="activeSection = 'routines'"
          >
            {{ t('context.catalogRoutinesTab', { count: filteredRoutines.length }) }}
          </button>
          <button
            type="button"
            data-testid="catalog-tab-queries"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'queries' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            :aria-pressed="activeSection === 'queries'"
            @click="activeSection = 'queries'"
          >
            {{ t('context.catalogQueriesTab', { count: filteredQueries.length }) }}
          </button>
          <button
            type="button"
            data-testid="catalog-tab-bookmarks"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'bookmarks' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            :aria-pressed="activeSection === 'bookmarks'"
            @click="activeSection = 'bookmarks'"
          >
            {{ t('context.catalogBookmarksTab', { count: filteredBookmarks.length }) }}
          </button>
          <button
            type="button"
            data-testid="catalog-tab-apps"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'apps' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            :aria-pressed="activeSection === 'apps'"
            @click="activeSection = 'apps'"
          >
            {{ t('context.catalogAppsTab', { count: filteredApplications.length }) }}
          </button>
        </div>

        <input
          v-model="filterText"
          type="text"
          data-testid="catalog-filter-input"
          :aria-label="t('context.catalogFilterPlaceholder')"
          :placeholder="t('context.catalogFilterPlaceholder')"
          class="min-w-[9rem] flex-1 rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <div
        v-if="activeSection === 'objects' || activeSection === 'routines'"
        class="flex flex-wrap items-center gap-2 text-[11px]"
      >
        <select
          v-if="schemaOptions.length > 1"
          v-model="schemaFilter"
          data-testid="catalog-schema-filter"
          :aria-label="t('context.catalogSchemaAria')"
          class="max-w-[11rem] rounded border border-slate-300 bg-white px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
        >
          <option value="">{{ t('context.catalogSchemaAll', { count: schemaOptions.length }) }}</option>
          <option v-for="s in schemaOptions" :key="s" :value="s">{{ s }}</option>
        </select>
        <select
          v-if="typeOptions.length > 1"
          v-model="typeFilter"
          data-testid="catalog-type-filter"
          :aria-label="t('context.catalogTypeAria')"
          class="max-w-[11rem] rounded border border-slate-300 bg-white px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
        >
          <option value="">{{ t('context.catalogTypeAll') }}</option>
          <option v-for="ty in typeOptions" :key="ty" :value="ty">{{ ty }}</option>
        </select>
        <button
          v-if="bulkList.length > bulkInBasket"
          type="button"
          data-testid="catalog-add-filtered"
          class="rounded-md border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50"
          @click="addFiltered"
        >
          {{ t('context.catalogAddFiltered', { count: bulkList.length - bulkInBasket }) }}
        </button>
        <button
          v-if="bulkInBasket > 0"
          type="button"
          data-testid="catalog-remove-filtered"
          class="rounded-md border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-red-50 hover:text-red-700"
          @click="removeFiltered"
        >
          {{ t('context.catalogRemoveFiltered', { count: bulkInBasket }) }}
        </button>
      </div>

      <div v-if="loadingCatalog && (activeSection === 'objects' || activeSection === 'routines')" class="py-2 text-slate-500">
        {{ t('context.catalogLoading') }}
      </div>

      <div v-else class="max-h-64 space-y-1 overflow-y-auto rounded-lg border border-slate-100 bg-slate-50/70 p-1.5">
        <div v-if="activeSection === 'objects'" class="space-y-1">
          <p v-if="filteredObjects.length === 0" data-testid="catalog-list-empty" class="px-2 py-2 text-[11px] text-slate-500">
            {{ isFiltering ? t('context.catalogNoMatches') : t('context.catalogListEmpty') }}
          </p>
          <button
            v-for="obj in filteredObjects.slice(0, renderLimit)"
            :key="obj.id"
            type="button"
            :data-testid="`catalog-obj-${obj.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="objectIdSet.has(obj.id) ? 'bg-emerald-100/80 font-semibold text-emerald-950' : 'hover:bg-white'"
            :aria-pressed="objectIdSet.has(obj.id)"
            @click="toggleObject(obj)"
          >
            <span class="min-w-0 truncate">{{ qualifiedName(obj.schema_name, obj.name) }}</span>
            <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
              <span
                v-if="extractMarkerType(bookmarkMap.get(`object:${obj.id}`)?.tags)"
                class="rounded border px-1 py-0.5 text-[9px] font-bold"
                :class="markerBadgeClass(extractMarkerType(bookmarkMap.get(`object:${obj.id}`)?.tags) as MarkerType)"
              >
                {{ markerLabel(extractMarkerType(bookmarkMap.get(`object:${obj.id}`)?.tags) as MarkerType) }}
              </span>
              <span>{{ obj.object_type }}</span>
              <Check v-if="objectIdSet.has(obj.id)" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else-if="activeSection === 'routines'" class="space-y-1">
          <p v-if="filteredRoutines.length === 0" data-testid="catalog-list-empty" class="px-2 py-2 text-[11px] text-slate-500">
            {{ isFiltering ? t('context.catalogNoMatches') : t('context.catalogListEmpty') }}
          </p>
          <button
            v-for="rt in filteredRoutines.slice(0, renderLimit)"
            :key="rt.id"
            type="button"
            :data-testid="`catalog-rt-${rt.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="routineIdSet.has(rt.id) ? 'bg-indigo-100/80 font-semibold text-indigo-950' : 'hover:bg-white'"
            :aria-pressed="routineIdSet.has(rt.id)"
            @click="toggleRoutine(rt)"
          >
            <span class="min-w-0 truncate">{{ qualifiedName(rt.schema_name, rt.name) }}</span>
            <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
              <span
                v-if="extractMarkerType(bookmarkMap.get(`routine:${rt.id}`)?.tags)"
                class="rounded border px-1 py-0.5 text-[9px] font-bold"
                :class="markerBadgeClass(extractMarkerType(bookmarkMap.get(`routine:${rt.id}`)?.tags) as MarkerType)"
              >
                {{ markerLabel(extractMarkerType(bookmarkMap.get(`routine:${rt.id}`)?.tags) as MarkerType) }}
              </span>
              <span>{{ rt.routine_type }}</span>
              <Check v-if="routineIdSet.has(rt.id)" class="h-3.5 w-3.5 text-indigo-700" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else-if="activeSection === 'queries'" class="space-y-1">
          <p v-if="filteredQueries.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
            {{ t('context.catalogNoQueries') }}
          </p>
          <button
            v-for="sq in filteredQueries.slice(0, renderLimit)"
            :key="sq.id"
            type="button"
            :data-testid="`catalog-sq-${sq.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="basket.savedQueryIds.includes(sq.id) ? 'bg-teal-100/80 font-semibold text-teal-950' : 'hover:bg-white'"
            :aria-pressed="basket.savedQueryIds.includes(sq.id)"
            @click="toggleSavedQuery(sq)"
          >
            <span class="flex min-w-0 items-center gap-1.5">
              <FileCode2 class="h-3.5 w-3.5 shrink-0 text-teal-700" />
              <span class="truncate">{{ sq.title }}</span>
            </span>
            <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
              <span v-if="sq.database_name">{{ sq.database_name }}</span>
              <Check v-if="basket.savedQueryIds.includes(sq.id)" class="h-3.5 w-3.5 text-teal-700" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else-if="activeSection === 'bookmarks'" class="space-y-1">
          <p v-if="filteredBookmarks.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
            {{ t('context.catalogNoBookmarks') }}
          </p>
          <button
            v-for="bm in filteredBookmarks.slice(0, renderLimit)"
            :key="`${bm.target_kind}:${bm.target_id}`"
            type="button"
            :data-testid="`catalog-bm-${bm.target_id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="isBookmarkInBasket(bm) ? 'bg-amber-100/70 font-semibold text-tejon-navy' : 'hover:bg-white'"
            :aria-pressed="isBookmarkInBasket(bm)"
            @click="toggleBookmarkItem(bm)"
          >
            <span class="flex min-w-0 items-center gap-1.5">
              <Bookmark class="h-3.5 w-3.5 shrink-0 text-amber-600" />
              <span class="truncate">{{ bm.label || bm.target_id }}</span>
            </span>
            <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
              <span
                v-if="extractMarkerType(bm.tags)"
                class="rounded border px-1 py-0.5 text-[9px] font-bold"
                :class="markerBadgeClass(extractMarkerType(bm.tags) as MarkerType)"
              >
                {{ markerLabel(extractMarkerType(bm.tags) as MarkerType) }}
              </span>
              <Check v-if="isBookmarkInBasket(bm)" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else class="space-y-1">
          <p v-if="filteredApplications.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
            {{ t('context.catalogNoApps') }}
          </p>
          <div
            v-for="app in filteredApplications.slice(0, renderLimit)"
            :key="app.id"
            class="flex items-center justify-between gap-2 rounded border border-slate-200 bg-white px-2 py-1.5"
          >
            <div class="min-w-0">
              <p class="flex items-center gap-1.5 truncate font-semibold text-tejon-navy">
                <AppWindow class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
                <span class="truncate">{{ app.name }}</span>
              </p>
              <p class="truncate text-[10px] text-slate-500">
                {{ app.kind }} · {{ app.asset_count }} · {{ app.notes || app.owner || '—' }}
              </p>
            </div>
            <button
              type="button"
              :data-testid="`catalog-add-app-${app.id}`"
              :disabled="addingAppId === app.id"
              class="inline-flex shrink-0 items-center gap-1 rounded-md bg-tejon-navy px-2 py-1 text-[10px] font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
              @click="addApplicationFootprint(app)"
            >
              <Plus class="h-3 w-3" />
              {{ t('context.catalogAddAppBtn') }}
            </button>
          </div>
        </div>

        <p v-if="activeTotal > renderLimit" class="flex items-center justify-between gap-2 px-2 py-1 text-[11px] text-slate-500">
          <span>{{ t('context.listShowing', { shown: renderLimit, total: activeTotal }) }}</span>
          <button
            type="button"
            data-testid="catalog-show-more"
            class="font-semibold text-tejon-emerald-dark hover:underline"
            @click="renderLimit += RENDER_STEP"
          >
            {{ t('context.listShowMore') }}
          </button>
        </p>
      </div>
    </div>
  </div>
</template>
