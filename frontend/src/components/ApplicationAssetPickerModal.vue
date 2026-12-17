<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Database, Globe, KeyRound, Plus, Search, X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useModalA11y } from '../composables/useModalA11y'
import {
  api,
  type ApplicationAssetInput,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type PrincipalRecord,
  type ResolvedApplicationAsset,
  type ServerView,
} from '../types/api'
import {
  annotationKeyDatabase,
  annotationKeyObject,
  annotationKeyRoutine,
} from '../utils/annotations'

const props = defineProps<{
  open: boolean
  applicationId: string
  applicationName: string
  servers: ServerView[]
  existingAssets?: ResolvedApplicationAsset[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'linked'): void
}>()

const { t } = useI18n()

const pickerTab = ref<'catalog' | 'principals' | 'external'>('catalog')
const selectedServerId = ref('')
const databases = ref<DatabaseRecord[]>([])
const selectedDatabaseId = ref('')
const catalog = ref<DatabaseCatalogView | null>(null)
const principals = ref<PrincipalRecord[]>([])
const loadingList = ref(false)
const dbSearchText = ref('')
const searchText = ref('')
const usageRole = ref('uses')
const notes = ref('')
const saving = ref(false)
const error = ref<string | null>(null)

const externalName = ref('')
const selectedItems = ref<Record<string, ApplicationAssetInput>>({})

const selectedCount = computed(() => Object.keys(selectedItems.value).length)

const selectedServer = computed(() =>
  props.servers.find((s) => s.id === selectedServerId.value) ?? null
)
const selectedDatabase = computed(() =>
  databases.value.find((d) => d.id === selectedDatabaseId.value) ?? null
)

const sortedDatabases = computed(() =>
  [...databases.value].sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }))
)

const filteredDatabases = computed(() => {
  const q = dbSearchText.value.trim().toLowerCase()
  if (!q) return sortedDatabases.value
  return sortedDatabases.value.filter((d) => d.name.toLowerCase().includes(q))
})

const selectDatabases = computed(() => {
  const cur = selectedDatabase.value
  if (!cur) return filteredDatabases.value
  if (filteredDatabases.value.some((d) => d.id === cur.id)) return filteredDatabases.value
  return [cur, ...filteredDatabases.value]
})

const showDatabaseQuickList = computed(() =>
  Boolean(selectedServer.value && databases.value.length > 0 && (!selectedDatabaseId.value || dbSearchText.value.trim().length > 0))
)

function principalKey(serverId: string, dbName: string, principalName: string): string {
  const scope = dbName.trim() || '_server'
  return `${serverId}/${scope}/${principalName.trim()}`
}

const PAGE_SIZE = 120
const objectLimit = ref(PAGE_SIZE)
const routineLimit = ref(PAGE_SIZE)
const principalLimit = ref(PAGE_SIZE)
let serverSeq = 0
let catalogSeq = 0

const existingAssetKeySet = computed(() => {
  const set = new Set<string>()
  for (const a of props.existingAssets ?? []) {
    set.add(`${a.asset_kind}|${a.asset_key}`.toLowerCase())
  }
  return set
})

function isAlreadyLinked(kind: string, key: string): boolean {
  return existingAssetKeySet.value.has(`${kind}|${key}`.toLowerCase())
}

function toggleItem(item: ApplicationAssetInput): void {
  const sig = `${item.asset_kind}|${item.asset_key}`.toLowerCase()
  if (existingAssetKeySet.value.has(sig)) return
  if (selectedItems.value[sig]) {
    const next = { ...selectedItems.value }
    delete next[sig]
    selectedItems.value = next
  } else {
    selectedItems.value = { ...selectedItems.value, [sig]: item }
  }
}

function isSelected(kind: string, key: string): boolean {
  return Boolean(selectedItems.value[`${kind}|${key}`.toLowerCase()])
}

const allFilteredObjects = computed(() => {
  const list = catalog.value?.objects ?? []
  const q = searchText.value.trim().toLowerCase()
  if (!q) return list
  return list.filter((o) => `${o.schema_name}.${o.name} ${o.object_type}`.toLowerCase().includes(q))
})

const filteredObjects = computed(() => allFilteredObjects.value.slice(0, objectLimit.value))

const allFilteredRoutines = computed(() => {
  const list = catalog.value?.routines ?? []
  const q = searchText.value.trim().toLowerCase()
  if (!q) return list
  return list.filter((r) => `${r.schema_name}.${r.name} ${r.routine_type}`.toLowerCase().includes(q))
})

const filteredRoutines = computed(() => allFilteredRoutines.value.slice(0, routineLimit.value))

const allFilteredPrincipals = computed(() => {
  const q = searchText.value.trim().toLowerCase()
  const list = principals.value
  if (!q) return list
  return list.filter((p) => `${p.name} ${p.principal_type}`.toLowerCase().includes(q))
})

const filteredPrincipals = computed(() => allFilteredPrincipals.value.slice(0, principalLimit.value))

async function loadServerData(): Promise<void> {
  const seq = ++serverSeq
  catalogSeq++
  const srvId = selectedServerId.value
  dbSearchText.value = ''
  databases.value = []
  selectedDatabaseId.value = ''
  catalog.value = null
  principals.value = []
  objectLimit.value = PAGE_SIZE
  routineLimit.value = PAGE_SIZE
  principalLimit.value = PAGE_SIZE
  error.value = null
  if (!srvId) {
    loadingList.value = false
    return
  }
  loadingList.value = true
  try {
    const [dbsRes, prinsRes] = await Promise.allSettled([
      api.listServerDatabases(srvId),
      api.listPrincipals(srvId, ''),
    ])
    if (seq !== serverSeq || selectedServerId.value !== srvId) return
    const errs: string[] = []
    if (dbsRes.status === 'fulfilled') {
      databases.value = dbsRes.value ?? []
    } else {
      errs.push(dbsRes.reason instanceof Error ? dbsRes.reason.message : String(dbsRes.reason))
    }
    if (prinsRes.status === 'fulfilled') {
      principals.value = prinsRes.value ?? []
    } else {
      errs.push(prinsRes.reason instanceof Error ? prinsRes.reason.message : String(prinsRes.reason))
    }
    if (errs.length > 0) {
      error.value = errs.join(' · ')
    }
  } finally {
    if (seq === serverSeq) {
      loadingList.value = false
    }
  }
}

async function loadDatabaseCatalog(): Promise<void> {
  const seq = ++catalogSeq
  const dbId = selectedDatabaseId.value
  catalog.value = null
  objectLimit.value = PAGE_SIZE
  routineLimit.value = PAGE_SIZE
  error.value = null
  if (!dbId) {
    loadingList.value = false
    return
  }
  loadingList.value = true
  try {
    const res = await api.listDatabaseCatalog(dbId)
    if (seq !== catalogSeq || selectedDatabaseId.value !== dbId) return
    catalog.value = res
  } catch (err) {
    if (seq !== catalogSeq || selectedDatabaseId.value !== dbId) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === catalogSeq) {
      loadingList.value = false
    }
  }
}

function selectDatabase(dbId: string): void {
  selectedDatabaseId.value = dbId
  searchText.value = ''
  void loadDatabaseCatalog()
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return
    error.value = null
    dbSearchText.value = ''
    searchText.value = ''
    notes.value = ''
    externalName.value = ''
    selectedItems.value = {}
    pickerTab.value = 'catalog'
    usageRole.value = 'uses'
    if (props.servers.length > 0) {
      selectedServerId.value = props.servers[0]?.id ?? ''
      void loadServerData()
    } else {
      selectedServerId.value = ''
      databases.value = []
      principals.value = []
      catalog.value = null
    }
  }
)

watch(pickerTab, (tab) => {
  if (tab === 'principals' && usageRole.value === 'uses') {
    usageRole.value = 'auth'
  }
})

function addExternalToSelection(): void {
  const name = externalName.value.trim()
  if (!name) return
  toggleItem({
    asset_kind: 'external',
    asset_key: name,
    display_name: name,
    usage_role: usageRole.value,
    notes: notes.value.trim(),
  })
  externalName.value = ''
}

async function handleSave(): Promise<void> {
  const items = Object.values(selectedItems.value).map((it) => ({
    ...it,
    usage_role: it.usage_role || usageRole.value,
    notes: it.notes || notes.value.trim(),
  }))
  if (pickerTab.value === 'external' && externalName.value.trim()) {
    const ext = externalName.value.trim()
    items.push({
      asset_kind: 'external',
      asset_key: ext,
      display_name: ext,
      usage_role: usageRole.value,
      notes: notes.value.trim(),
    })
  }
  if (items.length === 0) return

  saving.value = true
  error.value = null
  try {
    await api.saveApplicationAssets({
      application_id: props.applicationId,
      create_only: true,
      items,
    })
    emit('linked')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: dialogRef,
  dismissible: () => !saving.value,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    data-testid="app-asset-picker-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="app-asset-picker-title"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    @click.self="!saving && emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="flex max-h-[85vh] w-full max-w-2xl flex-col rounded-2xl border border-slate-200 bg-white shadow-xl">
      <div class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
        <div>
          <h2 id="app-asset-picker-title" class="text-sm font-bold text-slate-900">{{ t('apps.picker.title') }}</h2>
          <p class="text-[11px] text-slate-500">{{ applicationName }}</p>
        </div>
        <button
          type="button"
          class="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-700"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Tabs -->
      <div class="flex gap-1 border-b border-slate-200 bg-slate-50 px-5 py-2 text-xs">
        <button
          type="button"
          data-testid="picker-tab-catalog"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="pickerTab === 'catalog' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-200/70'"
          @click="pickerTab = 'catalog'"
        >
          <Database class="h-3.5 w-3.5" />
          {{ t('apps.picker.tabCatalog') }}
        </button>
        <button
          type="button"
          data-testid="picker-tab-principals"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="pickerTab === 'principals' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-200/70'"
          @click="pickerTab = 'principals'"
        >
          <KeyRound class="h-3.5 w-3.5" />
          {{ t('apps.picker.tabPrincipals') }}
        </button>
        <button
          type="button"
          data-testid="picker-tab-external"
          class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
          :class="pickerTab === 'external' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-200/70'"
          @click="pickerTab = 'external'"
        >
          <Globe class="h-3.5 w-3.5" />
          {{ t('apps.picker.tabExternal') }}
        </button>
      </div>

      <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4 text-xs">
        <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-red-700">
          {{ error }}
        </p>

        <!-- Role + Note defaults -->
        <div class="grid grid-cols-1 gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3 sm:grid-cols-2">
          <div>
            <label for="picker-role" class="block text-[11px] font-semibold text-slate-600">
              {{ t('apps.picker.roleLabel') }}
            </label>
            <select
              id="picker-role"
              v-model="usageRole"
              data-testid="picker-role-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="uses">{{ t('apps.role.uses') }}</option>
              <option value="owner">{{ t('apps.role.owner') }}</option>
              <option value="read_write">{{ t('apps.role.read_write') }}</option>
              <option value="read">{{ t('apps.role.read') }}</option>
              <option value="write">{{ t('apps.role.write') }}</option>
              <option value="execute">{{ t('apps.role.execute') }}</option>
              <option value="auth">{{ t('apps.role.auth') }}</option>
            </select>
          </div>
          <div>
            <label for="picker-note" class="block text-[11px] font-semibold text-slate-600">
              {{ t('apps.picker.noteLabel') }}
            </label>
            <input
              id="picker-note"
              v-model="notes"
              type="text"
              :placeholder="t('apps.picker.notePlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>
        </div>

        <!-- Tab 1: Catalog -->
        <template v-if="pickerTab === 'catalog'">
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div>
              <label for="picker-server" class="block font-semibold text-slate-700">
                {{ t('apps.picker.serverLabel') }}
              </label>
              <select
                id="picker-server"
                v-model="selectedServerId"
                data-testid="picker-server-select"
                class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                @change="loadServerData"
              >
                <option value="">{{ t('apps.picker.selectServer') }}</option>
                <option v-for="srv in servers" :key="srv.id" :value="srv.id">
                  {{ srv.name }} ({{ srv.engine.toUpperCase() }})
                </option>
              </select>
            </div>
            <div>
              <label for="picker-db" class="flex items-center justify-between font-semibold text-slate-700">
                <span>{{ t('apps.picker.databaseLabel') }}</span>
                <span v-if="databases.length > 0" class="text-[10px] font-medium text-slate-500">
                  {{ filteredDatabases.length }}/{{ databases.length }}
                </span>
              </label>
              <div class="relative mt-1">
                <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
                <input
                  v-model="dbSearchText"
                  type="search"
                  data-testid="picker-db-search"
                  :disabled="!selectedServerId || databases.length === 0"
                  :placeholder="t('apps.picker.filterDbPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none disabled:opacity-50"
                />
              </div>
              <select
                id="picker-db"
                v-model="selectedDatabaseId"
                data-testid="picker-db-select"
                :disabled="!selectedServerId"
                class="mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs disabled:opacity-50"
                @change="loadDatabaseCatalog"
              >
                <option value="">{{ t('apps.picker.selectDatabase') }}</option>
                <option v-for="db in selectDatabases" :key="db.id" :value="db.id">
                  {{ db.name }}
                </option>
              </select>
            </div>
          </div>

          <!-- Quick link entire server or selected database -->
          <div v-if="selectedServer" class="flex flex-wrap gap-2">
            <button
              type="button"
              data-testid="picker-toggle-server"
              :disabled="isAlreadyLinked('server', selectedServer.id)"
              class="rounded-lg border px-2.5 py-1 font-semibold transition disabled:cursor-not-allowed disabled:opacity-60"
              :class="
                isAlreadyLinked('server', selectedServer.id)
                  ? 'border-slate-200 bg-slate-100 text-slate-500'
                  : isSelected('server', selectedServer.id)
                    ? 'border-tejon-emerald bg-emerald-50 text-emerald-800'
                    : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
              "
              @click="
                toggleItem({
                  asset_kind: 'server',
                  asset_key: selectedServer.id,
                  display_name: selectedServer.name,
                  usage_role: usageRole,
                  notes: notes.trim(),
                })
              "
            >
              + {{ t('apps.picker.linkWholeServer', { name: selectedServer.name }) }}
              <span v-if="isAlreadyLinked('server', selectedServer.id)" class="ml-1 text-[10px]">({{ t('apps.picker.alreadyLinkedBadge') }})</span>
            </button>

            <button
              v-if="selectedDatabase"
              type="button"
              data-testid="picker-toggle-db"
              :disabled="isAlreadyLinked('database', annotationKeyDatabase(selectedServer.id, selectedDatabase.name))"
              class="rounded-lg border px-2.5 py-1 font-semibold transition disabled:cursor-not-allowed disabled:opacity-60"
              :class="
                isAlreadyLinked('database', annotationKeyDatabase(selectedServer.id, selectedDatabase.name))
                  ? 'border-slate-200 bg-slate-100 text-slate-500'
                  : isSelected('database', annotationKeyDatabase(selectedServer.id, selectedDatabase.name))
                    ? 'border-tejon-emerald bg-emerald-50 text-emerald-800'
                    : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
              "
              @click="
                toggleItem({
                  asset_kind: 'database',
                  asset_key: annotationKeyDatabase(selectedServer.id, selectedDatabase.name),
                  display_name: selectedDatabase.name,
                  usage_role: usageRole,
                  notes: notes.trim(),
                })
              "
            >
              + {{ t('apps.picker.linkWholeDb', { name: selectedDatabase.name }) }}
              <span
                v-if="isAlreadyLinked('database', annotationKeyDatabase(selectedServer.id, selectedDatabase.name))"
                class="ml-1 text-[10px]"
              >({{ t('apps.picker.alreadyLinkedBadge') }})</span>
            </button>
          </div>

          <!-- Quick-pick scrollable database list for fast filtering/multi-DB linking -->
          <div
            v-if="showDatabaseQuickList"
            data-testid="picker-db-quicklist"
            class="rounded-xl border border-slate-200 p-2.5"
          >
            <p class="mb-1.5 text-[11px] font-semibold text-slate-600">
              {{ t('apps.picker.dbQuickListTitle', { shown: Math.min(filteredDatabases.length, 120), total: databases.length }) }}
            </p>
            <div class="max-h-40 space-y-1 overflow-y-auto">
              <div
                v-for="db in filteredDatabases.slice(0, 120)"
                :key="db.id"
                class="flex items-center justify-between gap-2 rounded px-1.5 py-1 hover:bg-slate-50"
              >
                <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
                  <input
                    type="checkbox"
                    :data-testid="`picker-db-check-${db.id}`"
                    :disabled="isAlreadyLinked('database', annotationKeyDatabase(selectedServer!.id, db.name))"
                    :checked="
                      isAlreadyLinked('database', annotationKeyDatabase(selectedServer!.id, db.name)) ||
                      isSelected('database', annotationKeyDatabase(selectedServer!.id, db.name))
                    "
                    class="rounded text-tejon-emerald focus:ring-tejon-emerald disabled:opacity-50"
                    @change="
                      toggleItem({
                        asset_kind: 'database',
                        asset_key: annotationKeyDatabase(selectedServer!.id, db.name),
                        display_name: db.name,
                        usage_role: usageRole,
                        notes: notes.trim(),
                      })
                    "
                  />
                  <span class="truncate font-mono text-[11px] text-slate-800">{{ db.name }}</span>
                  <span
                    v-if="isAlreadyLinked('database', annotationKeyDatabase(selectedServer!.id, db.name))"
                    class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-500"
                  >
                    {{ t('apps.picker.alreadyLinkedBadge') }}
                  </span>
                  <span
                    v-if="selectedDatabaseId === db.id"
                    class="shrink-0 rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-800"
                  >
                    {{ t('apps.picker.selectedDbBadge') }}
                  </span>
                </label>
                <button
                  type="button"
                  :data-testid="`picker-db-browse-${db.id}`"
                  class="shrink-0 rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[10px] font-semibold text-tejon-navy hover:border-tejon-emerald hover:text-tejon-emerald-dark"
                  @click="selectDatabase(db.id)"
                >
                  {{ t('apps.picker.browseDbObjects') }}
                </button>
              </div>
              <p v-if="filteredDatabases.length === 0" class="py-2 text-center text-[11px] text-slate-400">
                {{ t('apps.picker.noMatches') }}
              </p>
            </div>
          </div>

          <div v-if="selectedDatabase && catalog" class="space-y-2">
            <div class="relative">
              <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
              <input
                v-model="searchText"
                type="search"
                data-testid="picker-catalog-search"
                :placeholder="t('apps.picker.filterPlaceholder')"
                class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
              />
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div class="rounded-xl border border-slate-200 p-2.5">
                <p class="mb-1.5 font-semibold text-slate-700" data-testid="picker-objects-header">
                  {{ t('apps.picker.objectsTitle') }} ({{ filteredObjects.length }}/{{ allFilteredObjects.length }})
                </p>
                <div class="max-h-52 space-y-1 overflow-y-auto">
                  <label
                    v-for="obj in filteredObjects"
                    :key="obj.id"
                    class="flex items-center gap-2 rounded px-1.5 py-1 hover:bg-slate-50"
                    :class="
                      isAlreadyLinked('object', annotationKeyObject(selectedServer!.id, selectedDatabase.name, obj.schema_name, obj.name))
                        ? 'cursor-not-allowed opacity-65'
                        : 'cursor-pointer'
                    "
                  >
                    <input
                      type="checkbox"
                      :disabled="
                        isAlreadyLinked('object', annotationKeyObject(selectedServer!.id, selectedDatabase.name, obj.schema_name, obj.name))
                      "
                      :checked="
                        isAlreadyLinked('object', annotationKeyObject(selectedServer!.id, selectedDatabase.name, obj.schema_name, obj.name)) ||
                        isSelected('object', annotationKeyObject(selectedServer!.id, selectedDatabase.name, obj.schema_name, obj.name))
                      "
                      class="rounded text-tejon-emerald focus:ring-tejon-emerald"
                      @change="
                        toggleItem({
                          asset_kind: 'object',
                          asset_key: annotationKeyObject(
                            selectedServer!.id,
                            selectedDatabase.name,
                            obj.schema_name,
                            obj.name
                          ),
                          display_name: obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name,
                          usage_role: usageRole,
                          notes: notes.trim(),
                        })
                      "
                    />
                    <span class="min-w-0 flex-1 truncate font-mono text-[11px] text-slate-800">
                      {{ obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name }}
                    </span>
                    <span
                      v-if="isAlreadyLinked('object', annotationKeyObject(selectedServer!.id, selectedDatabase.name, obj.schema_name, obj.name))"
                      class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-500"
                    >
                      {{ t('apps.picker.alreadyLinkedBadge') }}
                    </span>
                  </label>
                  <button
                    v-if="filteredObjects.length < allFilteredObjects.length"
                    type="button"
                    data-testid="picker-objects-more-btn"
                    class="mt-1 w-full rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                    @click="objectLimit += PAGE_SIZE"
                  >
                    {{ t('apps.picker.showMoreBtn', { remaining: allFilteredObjects.length - filteredObjects.length }) }}
                  </button>
                  <p v-if="filteredObjects.length === 0" class="py-2 text-center text-[11px] text-slate-400">
                    {{ t('apps.picker.noMatches') }}
                  </p>
                </div>
              </div>

              <div class="rounded-xl border border-slate-200 p-2.5">
                <p class="mb-1.5 font-semibold text-slate-700" data-testid="picker-routines-header">
                  {{ t('apps.picker.routinesTitle') }} ({{ filteredRoutines.length }}/{{ allFilteredRoutines.length }})
                </p>
                <div class="max-h-52 space-y-1 overflow-y-auto">
                  <label
                    v-for="rt in filteredRoutines"
                    :key="rt.id"
                    class="flex items-center gap-2 rounded px-1.5 py-1 hover:bg-slate-50"
                    :class="
                      isAlreadyLinked('routine', annotationKeyRoutine(selectedServer!.id, selectedDatabase.name, rt.schema_name, rt.name))
                        ? 'cursor-not-allowed opacity-65'
                        : 'cursor-pointer'
                    "
                  >
                    <input
                      type="checkbox"
                      :disabled="
                        isAlreadyLinked('routine', annotationKeyRoutine(selectedServer!.id, selectedDatabase.name, rt.schema_name, rt.name))
                      "
                      :checked="
                        isAlreadyLinked('routine', annotationKeyRoutine(selectedServer!.id, selectedDatabase.name, rt.schema_name, rt.name)) ||
                        isSelected('routine', annotationKeyRoutine(selectedServer!.id, selectedDatabase.name, rt.schema_name, rt.name))
                      "
                      class="rounded text-tejon-emerald focus:ring-tejon-emerald"
                      @change="
                        toggleItem({
                          asset_kind: 'routine',
                          asset_key: annotationKeyRoutine(
                            selectedServer!.id,
                            selectedDatabase.name,
                            rt.schema_name,
                            rt.name
                          ),
                          display_name: rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name,
                          usage_role: usageRole === 'uses' ? 'execute' : usageRole,
                          notes: notes.trim(),
                        })
                      "
                    />
                    <span class="min-w-0 flex-1 truncate font-mono text-[11px] text-slate-800">
                      {{ rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name }}
                    </span>
                    <span
                      v-if="isAlreadyLinked('routine', annotationKeyRoutine(selectedServer!.id, selectedDatabase.name, rt.schema_name, rt.name))"
                      class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-500"
                    >
                      {{ t('apps.picker.alreadyLinkedBadge') }}
                    </span>
                  </label>
                  <button
                    v-if="filteredRoutines.length < allFilteredRoutines.length"
                    type="button"
                    data-testid="picker-routines-more-btn"
                    class="mt-1 w-full rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                    @click="routineLimit += PAGE_SIZE"
                  >
                    {{ t('apps.picker.showMoreBtn', { remaining: allFilteredRoutines.length - filteredRoutines.length }) }}
                  </button>
                  <p v-if="filteredRoutines.length === 0" class="py-2 text-center text-[11px] text-slate-400">
                    {{ t('apps.picker.noMatches') }}
                  </p>
                </div>
              </div>
            </div>
          </div>
        </template>

        <!-- Tab 2: Principals -->
        <template v-else-if="pickerTab === 'principals'">
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <select
              v-model="selectedServerId"
              class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
              @change="loadServerData"
            >
              <option value="">{{ t('apps.picker.selectServer') }}</option>
              <option v-for="srv in servers" :key="srv.id" :value="srv.id">
                {{ srv.name }} ({{ srv.engine.toUpperCase() }})
              </option>
            </select>
            <input
              v-model="searchText"
              type="search"
              :placeholder="t('apps.picker.filterPrincipalsPlaceholder')"
              class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div class="max-h-64 space-y-1 overflow-y-auto rounded-xl border border-slate-200 p-2.5">
            <label
              v-for="pr in filteredPrincipals"
              :key="pr.id"
              class="flex items-center justify-between gap-2 rounded px-2 py-1 hover:bg-slate-50"
              :class="
                isAlreadyLinked(
                  'principal',
                  principalKey(selectedServerId, databases.find((d) => d.id === pr.database_id)?.name || '', pr.name)
                )
                  ? 'cursor-not-allowed opacity-65'
                  : 'cursor-pointer'
              "
            >
              <span class="flex min-w-0 items-center gap-2">
                <input
                  type="checkbox"
                  :disabled="
                    isAlreadyLinked(
                      'principal',
                      principalKey(selectedServerId, databases.find((d) => d.id === pr.database_id)?.name || '', pr.name)
                    )
                  "
                  :checked="
                    isAlreadyLinked(
                      'principal',
                      principalKey(selectedServerId, databases.find((d) => d.id === pr.database_id)?.name || '', pr.name)
                    ) ||
                    isSelected(
                      'principal',
                      principalKey(
                        selectedServerId,
                        databases.find((d) => d.id === pr.database_id)?.name || '',
                        pr.name
                      )
                    )
                  "
                  class="rounded text-tejon-emerald focus:ring-tejon-emerald"
                  @change="
                    toggleItem({
                      asset_kind: 'principal',
                      asset_key: principalKey(
                        selectedServerId,
                        databases.find((d) => d.id === pr.database_id)?.name || '',
                        pr.name
                      ),
                      display_name: pr.name,
                      usage_role: usageRole,
                      notes: notes.trim(),
                    })
                  "
                />
                <span class="truncate font-mono text-[11px] font-semibold text-slate-800">{{ pr.name }}</span>
                <span
                  v-if="
                    isAlreadyLinked(
                      'principal',
                      principalKey(selectedServerId, databases.find((d) => d.id === pr.database_id)?.name || '', pr.name)
                    )
                  "
                  class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-500"
                >
                  {{ t('apps.picker.alreadyLinkedBadge') }}
                </span>
              </span>
              <span class="shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                {{ pr.principal_type }}
              </span>
            </label>
            <button
              v-if="filteredPrincipals.length < allFilteredPrincipals.length"
              type="button"
              data-testid="picker-principals-more-btn"
              class="mt-1 w-full rounded border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
              @click="principalLimit += PAGE_SIZE"
            >
              {{ t('apps.picker.showMoreBtn', { remaining: allFilteredPrincipals.length - filteredPrincipals.length }) }}
            </button>
            <p v-if="filteredPrincipals.length === 0" class="py-4 text-center text-[11px] text-slate-400">
              {{ loadingList ? t('common.searching') : t('apps.picker.noMatches') }}
            </p>
          </div>
        </template>

        <!-- Tab 3: External -->
        <template v-else>
          <div class="space-y-2 rounded-xl border border-slate-200 p-3">
            <label for="picker-external-name" class="block font-semibold text-slate-700">
              {{ t('apps.picker.externalLabel') }}
            </label>
            <div class="flex gap-2">
              <input
                id="picker-external-name"
                v-model="externalName"
                data-testid="picker-external-input"
                type="text"
                :placeholder="t('apps.picker.externalPlaceholder')"
                class="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                @keyup.enter.prevent="addExternalToSelection"
              />
              <button
                type="button"
                data-testid="picker-add-external-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
                @click="addExternalToSelection"
              >
                <Plus class="h-3.5 w-3.5" />
                {{ t('apps.picker.addToQueue') }}
              </button>
            </div>
            <p class="text-[11px] text-slate-500">{{ t('apps.picker.externalHint') }}</p>
          </div>
        </template>
      </div>

      <div class="flex items-center justify-between border-t border-slate-200 px-5 py-3 text-xs">
        <span class="font-semibold text-slate-600">
          {{ t('apps.picker.selectedCount', { count: selectedCount }) }}
        </span>
        <div class="flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-slate-300 px-3.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="picker-save-btn"
            :disabled="saving || (selectedCount === 0 && !(pickerTab === 'external' && externalName.trim()))"
            class="rounded-lg bg-tejon-emerald px-4 py-1.5 font-semibold text-white hover:bg-emerald-600 disabled:opacity-50"
            @click="handleSave"
          >
            {{ saving ? t('common.saving') : t('apps.picker.linkSelectedBtn') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
