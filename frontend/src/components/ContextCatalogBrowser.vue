<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Check, Database, FolderTree, Plus } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import {
  getApi,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type DBObjectRecord,
  type RoutineRecord,
  type ServerView,
} from '../types/api'

const emit = defineEmits<{
  (e: 'added-feedback', count: number, dbName: string): void
}>()

const { t } = useI18n()
const basket = useContextBasketStore()
const serversStore = useServersStore()

const servers = ref<ServerView[]>([])
const databases = ref<DatabaseRecord[]>([])
const selectedServerId = ref('')
const selectedDatabaseId = ref('')
const catalog = ref<DatabaseCatalogView | null>(null)
const loadingCatalog = ref(false)
const filterText = ref('')
const activeSection = ref<'objects' | 'routines'>('objects')
const loadError = ref<string | null>(null)

let serversSeq = 0
let dbsSeq = 0
let catalogSeq = 0

function qualifiedName(schemaName: string, name: string): string {
  return schemaName ? `${schemaName}.${name}` : name
}

const filteredObjects = computed(() => {
  const objs = catalog.value?.objects ?? []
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
    const targetDb = (preferredDbId ? dbs.find((d) => d.id === preferredDbId) : undefined) ?? dbs[0]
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
    const srvList = (await client.listServers()) ?? []
    if (seq !== serversSeq) return
    servers.value = srvList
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

    <template v-else>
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
            <option
              v-for="db in databases"
              :key="db.id"
              :value="db.id"
              :title="serversStore.databaseNotes[annotationKeyDatabase(selectedServerId, db.name)] || undefined"
            >
              {{ db.name }}
            </option>
          </select>
        </div>
      </div>

      <p v-if="loadError" class="rounded bg-red-50 px-2.5 py-1.5 text-[11px] text-red-700">
        {{ loadError }}
      </p>

      <div v-if="loadingCatalog" class="py-2 text-slate-500">
        {{ t('context.catalogLoading') }}
      </div>

      <template v-else-if="catalog">
        <div class="flex flex-wrap items-center gap-2">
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
        </div>

        <div class="flex items-center justify-between gap-2">
          <div class="inline-flex rounded-md border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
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
          </div>

          <input
            v-model="filterText"
            type="text"
            data-testid="catalog-filter-input"
            :placeholder="t('context.catalogFilterPlaceholder')"
            class="w-36 rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div class="max-h-36 space-y-1 overflow-y-auto rounded-lg border border-slate-100 bg-slate-50/70 p-1.5">
          <template v-if="activeSection === 'objects'">
            <button
              v-for="obj in filteredObjects"
              :key="obj.id"
              type="button"
              :data-testid="`catalog-obj-${obj.id}`"
              class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
              :class="basket.objectIds.includes(obj.id) ? 'bg-emerald-100/80 font-semibold text-emerald-950' : 'hover:bg-white'"
              @click="toggleObject(obj)"
            >
              <span class="truncate">{{ qualifiedName(obj.schema_name, obj.name) }}</span>
              <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
                <span>{{ obj.object_type }}</span>
                <Check v-if="basket.objectIds.includes(obj.id)" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
                <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
              </span>
            </button>
          </template>
          <template v-else>
            <button
              v-for="rt in filteredRoutines"
              :key="rt.id"
              type="button"
              :data-testid="`catalog-rt-${rt.id}`"
              class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
              :class="basket.routineIds.includes(rt.id) ? 'bg-indigo-100/80 font-semibold text-indigo-950' : 'hover:bg-white'"
              @click="toggleRoutine(rt)"
            >
              <span class="truncate">{{ qualifiedName(rt.schema_name, rt.name) }}</span>
              <span class="flex shrink-0 items-center gap-1 text-[10px] text-slate-500">
                <span>{{ rt.routine_type }}</span>
                <Check v-if="basket.routineIds.includes(rt.id)" class="h-3.5 w-3.5 text-indigo-700" />
                <Plus v-else class="h-3.5 w-3.5 text-slate-400" />
              </span>
            </button>
          </template>
        </div>
      </template>
    </template>
  </div>
</template>
