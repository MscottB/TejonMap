<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Bookmark, Check, Database, FileCode2, FolderTree, Plus, Star } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { extractMarkerType, markerBadgeClass, type MarkerType } from '../utils/markers'
import {
  getApi,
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
])

const emit = defineEmits<{
  (e: 'added-feedback', count: number, dbName: string): void
  (e: 'important-added', count: number): void
}>()

const { t } = useI18n()
const basket = useContextBasketStore()
const serversStore = useServersStore()

const servers = ref<ServerView[]>([])
const databases = ref<DatabaseRecord[]>([])
const selectedServerId = ref('')
const selectedDatabaseId = ref('')
const catalog = ref<DatabaseCatalogView | null>(null)
const savedQueries = ref<SavedQueryRecord[]>([])
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const loadingCatalog = ref(false)
const filterText = ref('')
const activeSection = ref<'objects' | 'routines' | 'queries' | 'bookmarks'>('objects')
const loadError = ref<string | null>(null)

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

const userDatabases = computed(() =>
  [...databases.value]
    .filter((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
    .sort((a, b) => a.name.localeCompare(b.name))
)

const systemDatabases = computed(() =>
  [...databases.value]
    .filter((d) => SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
    .sort((a, b) => a.name.localeCompare(b.name))
)

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of bookmarks.value) {
    m.set(`${b.target_kind}:${b.target_id}`, b)
  }
  return m
})

const filteredObjects = computed(() => {
  const objs = (catalog.value?.objects ?? []).filter((o) => !o.parent_object_id)
  const needle = filterText.value.trim().toLowerCase()
  if (!needle) return objs
  return objs.filter(
    (o) =>
      o.name.toLowerCase().includes(needle) ||
      o.schema_name.toLowerCase().includes(needle) ||
      o.object_type.toLowerCase().includes(needle)
  )
})

const filteredRoutines = computed(() => {
  const rts = catalog.value?.routines ?? []
  const needle = filterText.value.trim().toLowerCase()
  if (!needle) return rts
  return rts.filter(
    (r) =>
      r.name.toLowerCase().includes(needle) ||
      r.schema_name.toLowerCase().includes(needle) ||
      r.routine_type.toLowerCase().includes(needle)
  )
})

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
  try {
    const [srvList, sqList, bmList] = await Promise.all([
      client.listServers(),
      typeof client.listSavedQueries === 'function'
        ? client.listSavedQueries('', '', '', '', false, '')
        : Promise.resolve([]),
      typeof client.listCatalogBookmarks === 'function'
        ? client.listCatalogBookmarks('', '', '', false, '')
        : Promise.resolve([]),
    ])
    if (seq !== serversSeq) return
    servers.value = srvList ?? []
    savedQueries.value = sqList ?? []
    bookmarks.value = bmList ?? []
    const preferred = srvList.find((s) => s.id === prevServerId) ?? srvList[0]
    if (preferred) {
      await onServerChange(preferred.id, preferred.id === prevServerId ? prevDbId : '')
    } else {
      databases.value = []
      selectedServerId.value = ''
      selectedDatabaseId.value = ''
      catalog.value = null
    }
  } catch {
    if (seq === serversSeq) servers.value = []
  }
}

onMounted(() => {
  void loadInitialCatalog()
})

watch(
  () => serversStore.catalogVersion,
  () => {
    void loadInitialCatalog()
  }
)

function toggleObject(obj: DBObjectRecord): void {
  if (basket.objectIds.includes(obj.id)) {
    basket.removeObject(obj.id)
  } else {
    basket.addObject(obj.id, qualifiedName(obj.schema_name, obj.name))
  }
}

function toggleRoutine(rt: RoutineRecord): void {
  if (basket.routineIds.includes(rt.id)) {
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
    if (basket.routineIds.includes(bm.target_id)) basket.removeRoutine(bm.target_id)
    else basket.addRoutine(bm.target_id, bm.label || bm.target_id)
    return
  }
  if (basket.objectIds.includes(bm.target_id)) basket.removeObject(bm.target_id)
  else basket.addObject(bm.target_id, bm.label || bm.target_id)
}

function isBookmarkInBasket(bm: CatalogBookmarkRecord): boolean {
  return bm.target_kind === 'routine'
    ? basket.routineIds.includes(bm.target_id)
    : basket.objectIds.includes(bm.target_id)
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

    <p v-if="servers.length === 0" class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-2 text-slate-500">
      {{ t('context.catalogEmpty') }}
    </p>

    <div v-else class="space-y-3">
      <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
        <div>
          <label class="block text-[11px] font-semibold text-slate-600">{{ t('context.catalogServerLabel') }}</label>
          <select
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
          <label class="block text-[11px] font-semibold text-slate-600">{{ t('context.catalogDbLabel') }}</label>
          <select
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
                {{ db.name }}
              </option>
            </optgroup>
            <optgroup v-if="systemDatabases.length > 0" :label="t('context.catalogSystemDbsGroup')">
              <option
                v-for="db in systemDatabases"
                :key="db.id"
                :value="db.id"
                :title="serversStore.databaseNotes[annotationKeyDatabase(selectedServerId, db.name)] || undefined"
              >
                {{ db.name }}
              </option>
            </optgroup>
          </select>
        </div>
      </div>

      <p v-if="loadError" class="rounded bg-red-50 px-2.5 py-1.5 text-[11px] text-red-700">
        {{ loadError }}
      </p>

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
            @click="activeSection = 'objects'"
          >
            {{ t('context.catalogObjectsTab', { count: filteredObjects.length }) }}
          </button>
          <button
            type="button"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'routines' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            @click="activeSection = 'routines'"
          >
            {{ t('context.catalogRoutinesTab', { count: filteredRoutines.length }) }}
          </button>
          <button
            type="button"
            data-testid="catalog-tab-queries"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'queries' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            @click="activeSection = 'queries'"
          >
            {{ t('context.catalogQueriesTab', { count: filteredQueries.length }) }}
          </button>
          <button
            type="button"
            data-testid="catalog-tab-bookmarks"
            class="rounded px-2 py-0.5 font-semibold"
            :class="activeSection === 'bookmarks' ? 'bg-white text-tejon-navy shadow-sm' : 'text-slate-600'"
            @click="activeSection = 'bookmarks'"
          >
            {{ t('context.catalogBookmarksTab', { count: filteredBookmarks.length }) }}
          </button>
        </div>

        <input
          v-model="filterText"
          type="text"
          data-testid="catalog-filter-input"
          :placeholder="t('context.catalogFilterPlaceholder')"
          class="w-36 rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <div v-if="loadingCatalog && (activeSection === 'objects' || activeSection === 'routines')" class="py-2 text-slate-500">
        {{ t('context.catalogLoading') }}
      </div>

      <div v-else class="max-h-40 space-y-1 overflow-y-auto rounded-lg border border-slate-100 bg-slate-50/70 p-1.5">
        <div v-if="activeSection === 'objects'" class="space-y-1">
          <button
            v-for="obj in filteredObjects"
            :key="obj.id"
            type="button"
            :data-testid="`catalog-obj-${obj.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="basket.objectIds.includes(obj.id) ? 'bg-emerald-100/80 font-semibold text-emerald-950' : 'hover:bg-white'"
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
              <Check v-if="basket.objectIds.includes(obj.id)" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else-if="activeSection === 'routines'" class="space-y-1">
          <button
            v-for="rt in filteredRoutines"
            :key="rt.id"
            type="button"
            :data-testid="`catalog-rt-${rt.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="basket.routineIds.includes(rt.id) ? 'bg-indigo-100/80 font-semibold text-indigo-950' : 'hover:bg-white'"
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
              <Check v-if="basket.routineIds.includes(rt.id)" class="h-3.5 w-3.5 text-indigo-700" />
              <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
            </span>
          </button>
        </div>

        <div v-else-if="activeSection === 'queries'" class="space-y-1">
          <p v-if="filteredQueries.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
            {{ t('context.catalogNoQueries') }}
          </p>
          <button
            v-for="sq in filteredQueries"
            :key="sq.id"
            type="button"
            :data-testid="`catalog-sq-${sq.id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="basket.savedQueryIds.includes(sq.id) ? 'bg-teal-100/80 font-semibold text-teal-950' : 'hover:bg-white'"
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

        <div v-else class="space-y-1">
          <p v-if="filteredBookmarks.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
            {{ t('context.catalogNoBookmarks') }}
          </p>
          <button
            v-for="bm in filteredBookmarks"
            :key="`${bm.target_kind}:${bm.target_id}`"
            type="button"
            :data-testid="`catalog-bm-${bm.target_id}`"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
            :class="isBookmarkInBasket(bm) ? 'bg-amber-100/70 font-semibold text-tejon-navy' : 'hover:bg-white'"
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
      </div>
    </div>
  </div>
</template>
