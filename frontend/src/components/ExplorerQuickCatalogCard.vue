<script setup lang="ts">
import { ChevronDown, ChevronRight, Code2, Database, Lock, Search, Server, Star, Table2 } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { extractMarkerType, markerBadgeClass, type MarkerType } from '../utils/markers'
import {
  getApi,
  type CatalogBookmarkRecord,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type DBObjectRecord,
  type RoutineRecord,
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

const props = defineProps<{
  bookmarks?: CatalogBookmarkRecord[]
}>()

const emit = defineEmits<{
  (e: 'select-object', id: string): void
  (
    e: 'open-routine',
    id: string,
    ctx: { serverId: string; databaseId: string; databaseName: string }
  ): void
}>()

const { t } = useI18n()
const serversStore = useServersStore()

const servers = ref<ServerView[]>([])
const selectedServerId = ref('')
const databases = ref<DatabaseRecord[]>([])
const selectedDbId = ref('')
const showSystemDbs = ref(false)
const catalog = ref<DatabaseCatalogView | null>(null)
const filterText = ref('')
const markedOnly = ref(false)
const loading = ref(false)
const loadError = ref<string | null>(null)

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of props.bookmarks ?? []) {
    m.set(`${b.target_kind}:${b.target_id}`, b)
  }
  return m
})

function markerForItem(kind: 'object' | 'routine', id: string): MarkerType | '' {
  return extractMarkerType(bookmarkMap.value.get(`${kind}:${id}`)?.tags)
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

let serversSeq = 0
let dbsSeq = 0
let catalogSeq = 0

const sortedDatabases = computed(() =>
  [...databases.value].sort((a, b) => a.name.localeCompare(b.name))
)

const userDatabases = computed(() =>
  sortedDatabases.value.filter((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

const systemDatabases = computed(() =>
  sortedDatabases.value.filter((d) => SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

const selectedDb = computed(
  () => databases.value.find((d) => d.id === selectedDbId.value) ?? null
)

const primaryObjects = computed<DBObjectRecord[]>(() =>
  [...(catalog.value?.objects ?? [])]
    .filter((o) => !o.parent_object_id)
    .sort((a, b) => `${a.schema_name}.${a.name}`.localeCompare(`${b.schema_name}.${b.name}`))
)

const sortedRoutines = computed<RoutineRecord[]>(() =>
  [...(catalog.value?.routines ?? [])].sort((a, b) =>
    `${a.schema_name}.${a.name}`.localeCompare(`${b.schema_name}.${b.name}`)
  )
)

const markedCountInDb = computed(() => {
  let count = 0
  for (const o of primaryObjects.value) {
    if (bookmarkMap.value.has(`object:${o.id}`)) count++
  }
  for (const r of sortedRoutines.value) {
    if (bookmarkMap.value.has(`routine:${r.id}`)) count++
  }
  return count
})

const filteredObjects = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  return primaryObjects.value.filter((o) => {
    if (markedOnly.value && !bookmarkMap.value.has(`object:${o.id}`)) return false
    if (!q) return true
    return `${o.schema_name}.${o.name} ${o.description || ''}`.toLowerCase().includes(q)
  })
})

const filteredRoutines = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  return sortedRoutines.value.filter((r) => {
    if (markedOnly.value && !bookmarkMap.value.has(`routine:${r.id}`)) return false
    if (!q) return true
    return `${r.schema_name}.${r.name} ${r.routine_type} ${r.description || ''}`.toLowerCase().includes(q)
  })
})

function qualifiedName(schemaName: string, name: string): string {
  return schemaName ? `${schemaName}.${name}` : name
}

function objectTypeLabel(rawType: string): string {
  const norm = (rawType || '').trim().toLowerCase()
  if (norm === 'view') return t('explorer.objectTypeView')
  if (norm === 'materialized_view') return t('explorer.objectTypeMatView')
  return t('explorer.objectTypeTable')
}

function routineShortBadge(rawType: string): string {
  const norm = (rawType || '').trim().toLowerCase()
  if (norm.includes('trigger')) return 'TRG'
  if (norm.includes('func')) return 'FN'
  return 'SP'
}

async function loadCatalog(dbId: string): Promise<void> {
  const client = getApi()
  if (!dbId || typeof client.listDatabaseCatalog !== 'function') {
    catalog.value = null
    return
  }
  const seq = ++catalogSeq
  loading.value = true
  loadError.value = null
  try {
    const view = await client.listDatabaseCatalog(dbId)
    if (seq !== catalogSeq) return
    catalog.value = view
  } catch (err) {
    if (seq !== catalogSeq) return
    catalog.value = null
    loadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === catalogSeq) {
      loading.value = false
    }
  }
}

async function loadDatabases(serverId: string): Promise<void> {
  const client = getApi()
  if (!serverId || typeof client.listServerDatabases !== 'function') {
    databases.value = []
    selectedDbId.value = ''
    catalog.value = null
    return
  }
  const seq = ++dbsSeq
  loading.value = true
  loadError.value = null
  try {
    const list = (await client.listServerDatabases(serverId)) ?? []
    if (seq !== dbsSeq) return
    databases.value = list
    const stillValid = list.some((d) => d.id === selectedDbId.value)
    if (!stillValid) {
      const sorted = [...list].sort((a, b) => a.name.localeCompare(b.name))
      const firstUser = sorted.find((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
      const picked = firstUser ?? sorted[0] ?? null
      selectedDbId.value = picked ? picked.id : ''
      showSystemDbs.value = Boolean(picked && !firstUser)
    }
    if (selectedDbId.value) {
      await loadCatalog(selectedDbId.value)
    } else {
      catalog.value = null
    }
  } catch (err) {
    if (seq !== dbsSeq) return
    databases.value = []
    selectedDbId.value = ''
    catalog.value = null
    loadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === dbsSeq && !selectedDbId.value) {
      loading.value = false
    }
  }
}

async function loadServers(): Promise<void> {
  const client = getApi()
  if (typeof client.listServers !== 'function') return
  const seq = ++serversSeq
  try {
    const list = (await client.listServers()) ?? []
    if (seq !== serversSeq) return
    servers.value = list
    const stillValid = list.some((s) => s.id === selectedServerId.value)
    if (!stillValid) {
      selectedServerId.value = list[0]?.id ?? ''
    }
    if (selectedServerId.value) {
      await loadDatabases(selectedServerId.value)
    } else {
      databases.value = []
      selectedDbId.value = ''
      catalog.value = null
    }
  } catch (err) {
    if (seq !== serversSeq) return
    loadError.value = err instanceof Error ? err.message : String(err)
  }
}

function handleServerChange(): void {
  selectedDbId.value = ''
  filterText.value = ''
  markedOnly.value = false
  void loadDatabases(selectedServerId.value)
}

function selectDatabase(dbId: string): void {
  selectedDbId.value = dbId
  filterText.value = ''
  markedOnly.value = false
  void loadCatalog(dbId)
}

onMounted(() => {
  void loadServers()
})

watch(
  () => serversStore.catalogVersion,
  () => {
    void loadServers()
  }
)
</script>

<template>
  <div
    data-testid="explorer-quick-catalog"
    class="space-y-4 rounded-xl border border-slate-200 bg-white p-5 shadow-sm"
  >
    <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 pb-3">
      <div class="min-w-0">
        <div class="flex items-center gap-2">
          <Database class="h-4 w-4 shrink-0 text-tejon-emerald" />
          <h3 class="text-base font-bold text-tejon-navy">{{ t('explorer.quickCatalogTitle') }}</h3>
        </div>
        <p class="mt-0.5 text-xs text-slate-600">{{ t('explorer.quickCatalogSubtitle') }}</p>
      </div>

      <div v-if="servers.length > 0" class="flex items-center gap-1.5">
        <Server class="h-3.5 w-3.5 shrink-0 text-slate-500" />
        <select
          v-model="selectedServerId"
          data-testid="quick-catalog-server-select"
          :aria-label="t('explorer.quickCatalogServerAria')"
          class="max-w-[230px] rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-tejon-navy focus:border-tejon-emerald focus:outline-none"
          @change="handleServerChange"
        >
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">
            {{ srv.name }}
          </option>
        </select>
      </div>
    </div>

    <p v-if="loadError" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-xs text-red-700">
      {{ loadError }}
    </p>

    <div
      v-if="servers.length === 0"
      class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 p-6 text-center text-xs text-slate-500"
    >
      {{ t('explorer.quickCatalogNoServers') }}
    </div>

    <div
      v-else-if="databases.length === 0 && !loading"
      class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 p-6 text-center text-xs text-slate-500"
    >
      {{ t('explorer.quickCatalogNoDatabases') }}
    </div>

    <div v-else class="space-y-4">
      <div class="space-y-2">
        <div v-if="userDatabases.length > 0" class="flex flex-wrap gap-1.5">
          <button
            v-for="db in userDatabases"
            :key="db.id"
            type="button"
            :data-testid="`quick-catalog-db-${db.id}`"
            class="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-semibold transition"
            :class="
              selectedDbId === db.id
                ? 'border-tejon-navy bg-tejon-navy text-white shadow-sm'
                : 'border-slate-200 bg-slate-50 text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50/50'
            "
            @click="selectDatabase(db.id)"
          >
            <Database class="h-3 w-3 shrink-0" />
            <span class="truncate">{{ db.name }}</span>
          </button>
        </div>

        <div v-if="systemDatabases.length > 0" class="space-y-1.5">
          <button
            type="button"
            data-testid="quick-catalog-system-dbs-toggle"
            class="inline-flex items-center gap-1 text-[11px] font-semibold text-slate-600 hover:text-tejon-navy"
            @click="showSystemDbs = !showSystemDbs"
          >
            <ChevronDown v-if="showSystemDbs" class="h-3.5 w-3.5" />
            <ChevronRight v-else class="h-3.5 w-3.5" />
            {{ t('explorer.quickCatalogSystemDbs', { count: systemDatabases.length }) }}
          </button>
          <div v-if="showSystemDbs" class="flex flex-wrap gap-1.5">
            <button
              v-for="db in systemDatabases"
              :key="db.id"
              type="button"
              :data-testid="`quick-catalog-db-${db.id}`"
              class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1 text-xs font-medium transition"
              :class="
                selectedDbId === db.id
                  ? 'border-tejon-navy bg-tejon-navy text-white shadow-sm'
                  : 'border-slate-200 bg-slate-50 text-slate-600 hover:border-slate-300 hover:bg-slate-100'
              "
              @click="selectDatabase(db.id)"
            >
              <span class="truncate">{{ db.name }}</span>
            </button>
          </div>
        </div>
      </div>

      <div v-if="loading" class="rounded-lg bg-slate-50 p-6 text-center text-xs text-slate-500">
        {{ t('explorer.quickCatalogLoading') }}
      </div>

      <div
        v-else-if="primaryObjects.length === 0 && sortedRoutines.length === 0"
        class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 p-6 text-center text-xs text-slate-500"
      >
        {{ t('explorer.quickCatalogEmptyDb') }}
      </div>

      <div v-else class="space-y-4">
        <div class="flex flex-wrap items-center gap-2">
          <div class="relative min-w-[200px] flex-1">
            <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="filterText"
              type="text"
              data-testid="quick-catalog-filter-input"
              :placeholder="t('explorer.quickCatalogFilterPlaceholder', { db: selectedDb?.name || '' })"
              class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>
          <button
            v-if="markedCountInDb > 0"
            type="button"
            data-testid="quick-catalog-marked-only"
            class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-[11px] font-semibold transition"
            :class="
              markedOnly
                ? 'border-amber-400 bg-amber-50 text-amber-900'
                : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
            "
            @click="markedOnly = !markedOnly"
          >
            <Star class="h-3.5 w-3.5" :class="markedOnly ? 'fill-amber-400 text-amber-500' : 'text-slate-400'" />
            {{ t('explorer.quickCatalogMarkedOnly', { count: markedCountInDb }) }}
          </button>
        </div>

        <p
          v-if="filteredObjects.length === 0 && filteredRoutines.length === 0"
          class="rounded-lg bg-slate-50 p-4 text-center text-xs text-slate-500"
        >
          {{ t('explorer.quickCatalogNoFilterHits', { query: filterText.trim() }) }}
        </p>

        <div v-if="filteredObjects.length > 0" class="space-y-2">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
            {{ t('explorer.quickCatalogTablesSection', { count: filteredObjects.length }) }}
          </h4>
          <div class="grid max-h-64 grid-cols-1 gap-2 overflow-y-auto pr-0.5 sm:grid-cols-2">
            <button
              v-for="obj in filteredObjects"
              :key="obj.id"
              type="button"
              :data-testid="`quick-catalog-obj-${obj.id}`"
              class="min-w-0 rounded-lg border border-slate-200 bg-slate-50/50 p-2.5 text-left transition hover:border-tejon-emerald hover:bg-emerald-50/40"
              @click="emit('select-object', obj.id)"
            >
              <div class="flex items-center justify-between gap-2">
                <span class="flex min-w-0 items-center gap-1.5 font-mono text-xs font-semibold text-tejon-navy">
                  <Table2 class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
                  <span class="truncate" :title="qualifiedName(obj.schema_name, obj.name)">
                    {{ qualifiedName(obj.schema_name, obj.name) }}
                  </span>
                </span>
                <div class="flex shrink-0 items-center gap-1">
                  <Star v-if="bookmarkMap.get(`object:${obj.id}`)?.is_favorite" class="h-3 w-3 fill-amber-400 text-amber-500" />
                  <span
                    v-if="markerForItem('object', obj.id)"
                    class="rounded border px-1.5 py-0.5 text-[9px] font-bold"
                    :class="markerBadgeClass(markerForItem('object', obj.id) as MarkerType)"
                  >
                    {{ markerLabel(markerForItem('object', obj.id) as MarkerType) }}
                  </span>
                  <span class="rounded bg-white px-1.5 py-0.5 text-[10px] font-semibold text-slate-600 ring-1 ring-slate-200">
                    {{ objectTypeLabel(obj.object_type) }}
                  </span>
                </div>
              </div>
              <p class="mt-1 truncate text-[11px] text-slate-500">
                {{ t('explorer.rowsEstimate', { count: obj.row_estimate }) }}
                <span v-if="obj.description"> · {{ obj.description }}</span>
              </p>
            </button>
          </div>
        </div>

        <div v-if="filteredRoutines.length > 0" class="space-y-2">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
            {{ t('explorer.quickCatalogRoutinesSection', { count: filteredRoutines.length }) }}
          </h4>
          <div class="grid max-h-64 grid-cols-1 gap-2 overflow-y-auto pr-0.5 sm:grid-cols-2">
            <button
              v-for="rt in filteredRoutines"
              :key="rt.id"
              type="button"
              :data-testid="`quick-catalog-rt-${rt.id}`"
              class="min-w-0 rounded-lg border border-slate-200 bg-slate-50/50 p-2.5 text-left transition hover:border-indigo-400 hover:bg-indigo-50/40"
              @click="
                emit('open-routine', rt.id, {
                  serverId: selectedServerId,
                  databaseId: selectedDbId,
                  databaseName: selectedDb?.name || '',
                })
              "
            >
              <div class="flex items-center justify-between gap-2">
                <span class="flex min-w-0 items-center gap-1.5 font-mono text-xs font-semibold text-tejon-navy">
                  <Code2 class="h-3.5 w-3.5 shrink-0 text-indigo-600" />
                  <span class="truncate" :title="qualifiedName(rt.schema_name, rt.name)">
                    {{ qualifiedName(rt.schema_name, rt.name) }}
                  </span>
                </span>
                <div class="flex shrink-0 items-center gap-1">
                  <Star v-if="bookmarkMap.get(`routine:${rt.id}`)?.is_favorite" class="h-3 w-3 fill-amber-400 text-amber-500" />
                  <span
                    v-if="markerForItem('routine', rt.id)"
                    class="rounded border px-1.5 py-0.5 text-[9px] font-bold"
                    :class="markerBadgeClass(markerForItem('routine', rt.id) as MarkerType)"
                  >
                    {{ markerLabel(markerForItem('routine', rt.id) as MarkerType) }}
                  </span>
                  <Lock v-if="rt.is_encrypted" class="h-3 w-3 text-amber-600" />
                  <span class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-bold text-indigo-800">
                    {{ routineShortBadge(rt.routine_type) }}
                  </span>
                </div>
              </div>
              <p v-if="rt.description" class="mt-1 truncate text-[11px] text-slate-500">
                {{ rt.description }}
              </p>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
