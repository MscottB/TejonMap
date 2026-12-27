<script setup lang="ts">
import { ChevronDown, ChevronRight, Code2, Database, Download, FileText, HardDrive, History, Lock, Search, Server, Star, Table2, X } from 'lucide-vue-next'
import { computed, onMounted, ref, watch } from 'vue'
import CatalogMarkerFilter from './CatalogMarkerFilter.vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { annotationKeyDatabase } from '../utils/annotations'
import { assetLinkLookupKey, indexAppLinksByAsset, mergeAppAndShortLabels } from '../utils/assetAppLinks'
import {
  buildDatabaseSizingCSV,
  buildDatabaseSizingMarkdown,
  formatSizeMB,
  isDatabaseSizeMeasured,
  parseDatabaseStorage,
  parseObjectStorage,
  roundMB,
} from '../utils/storageSizing'
import { formatLocalDateTime } from '../utils/dateFormat'
import {
  activityBadgeClass,
  compareActivityIdleFirst,
  formatActivityShortLabel,
  formatActivityTooltip,
} from '../utils/dbActivity'
import {
  dbStatusBadgeClass,
  dbStatusBilingualTerms,
  extractDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import {
  countMarkerFilters,
  extractAppLabel,
  extractMarkerType,
  markerBadgeClass,
  markerDotClass,
  matchesMarkerFilter,
  type MarkerFilter,
  type MarkerType,
} from '../utils/markers'
import {
  getApi,
  type AssetApplicationLink,
  type CatalogBookmarkRecord,
  type DatabaseActivitySummary,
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
  'information_schema',
  'mysql',
  'performance_schema',
  'sys',
])

// Rendered rows per section; a database with thousands of objects must not mount them all at once.
const PAGE_SIZE = 100
// Above this many database chips, a name filter is offered.
const DB_FILTER_MIN = 12

const props = defineProps<{
  bookmarks?: CatalogBookmarkRecord[]
  assetAppLinks?: AssetApplicationLink[]
  focusRequest?: { serverId: string; databaseId?: string; databaseName?: string; nonce: number } | null
}>()

const emit = defineEmits<{
  (e: 'select-object', id: string): void
  (
    e: 'open-routine',
    id: string,
    ctx: { serverId: string; databaseId: string; databaseName: string }
  ): void
}>()

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const appStore = useAppStore()
const serversStore = useServersStore()
const enterprisePolicy = useEnterprisePolicy()

const servers = ref<ServerView[]>([])
const selectedServerId = ref('')
const databases = ref<DatabaseRecord[]>([])
const dbActivityById = ref<Record<string, DatabaseActivitySummary>>({})
const selectedDbId = ref('')
const showSystemDbs = ref(false)
const catalog = ref<DatabaseCatalogView | null>(null)
const filterText = ref('')
const dbFilterText = ref('')
const dbSortBy = ref<'name' | 'size_desc' | 'idle_desc'>('name')
const objectSortBy = ref<'name' | 'size_desc' | 'rows_desc'>('name')
const typeFilter = ref<'' | 'table' | 'view' | 'routine'>('')
const schemaFilter = ref('')
const markerFilter = ref<MarkerFilter>('')
const objLimit = ref(PAGE_SIZE)
const rtLimit = ref(PAGE_SIZE)
const loading = ref(false)
const loadError = ref<string | null>(null)
const exportNotice = ref<string | null>(null)

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of props.bookmarks ?? []) {
    m.set(`${b.target_kind.toLowerCase()}:${b.target_id.toLowerCase()}`, b)
  }
  return m
})

const appLinksByAsset = computed(() => indexAppLinksByAsset(props.assetAppLinks ?? []))

const dbNotesLowerMap = computed(() => {
  const m = new Map<string, string>()
  for (const [k, v] of Object.entries(serversStore.databaseNotes ?? {})) {
    if (v && v.trim()) m.set(k.toLowerCase(), v.trim())
  }
  return m
})

function dbBookmark(dbId: string): CatalogBookmarkRecord | undefined {
  return bookmarkMap.value.get(`database:${dbId.toLowerCase()}`)
}

function dbStatus(dbId: string): DatabaseStatus | '' {
  return extractDatabaseStatus(dbBookmark(dbId)?.tags)
}

function dbMarker(dbId: string): MarkerType | '' {
  return extractMarkerType(dbBookmark(dbId)?.tags)
}

function dbLinkedAppSuffix(db: DatabaseRecord): string {
  const canonicalKey = annotationKeyDatabase(selectedServerId.value, db.name)
  const linked = (appLinksByAsset.value.get(assetLinkLookupKey('database', canonicalKey)) ?? []).map(
    (l) => l.application_name
  )
  const shortLabel = extractAppLabel(dbBookmark(db.id)?.tags)
  const { appNames, extraShortLabel } = mergeAppAndShortLabels(linked, shortLabel)
  return [...appNames, ...(extraShortLabel ? [extraShortLabel] : [])].join(', ')
}

function dbNotePreview(db: DatabaseRecord): string {
  const canonicalKey = annotationKeyDatabase(selectedServerId.value, db.name)
  return dbNotesLowerMap.value.get(canonicalKey.toLowerCase()) ?? ''
}

function dbChipTooltip(db: DatabaseRecord): string {
  const parts = [db.name]
  const apps = dbLinkedAppSuffix(db)
  if (apps) parts.push(`(${apps})`)
  const sz = formatSizeMB(db.size_mb)
  if (sz) parts.push(`[${sz}]`)
  const st = dbStatus(db.id)
  if (st) parts.push(`[${t(`logbook.dbStatus_${st}`)}]`)
  const actTip = formatActivityTooltip(dbActivityById.value[db.id], t, locale.value)
  if (actTip) parts.push(`(${actTip})`)
  const note = dbNotePreview(db)
  if (note) parts.push(`— ${note}`)
  return parts.join(' ')
}

function markerForItem(kind: 'object' | 'routine', id: string): MarkerType | '' {
  return extractMarkerType(bookmarkMap.value.get(`${kind}:${id.toLowerCase()}`)?.tags)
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
  [...databases.value].sort((a, b) => {
    if (dbSortBy.value === 'idle_desc') {
      return compareActivityIdleFirst(dbActivityById.value[a.id], dbActivityById.value[b.id], a.name, b.name)
    }
    if (dbSortBy.value === 'size_desc' && (b.size_mb ?? 0) !== (a.size_mb ?? 0)) {
      return (b.size_mb ?? 0) - (a.size_mb ?? 0)
    }
    return a.name.localeCompare(b.name)
  })
)

const hasAnyDbSize = computed(() => userDatabases.value.some((d) => (d.size_mb ?? 0) > 0))
const hasAnyDbActivity = computed(() =>
  userDatabases.value.some((d) => {
    const v = dbActivityById.value[d.id]?.verdict
    return Boolean(v && v !== 'unknown')
  })
)
const selectedDbActivity = computed<DatabaseActivitySummary | null>(() =>
  selectedDb.value ? (dbActivityById.value[selectedDb.value.id] ?? null) : null
)

const selectedDbStorage = computed(() =>
  selectedDb.value ? parseDatabaseStorage(selectedDb.value.metadata_json) : null
)

const selectedServerName = computed(
  () => servers.value.find((s) => s.id === selectedServerId.value)?.name ?? ''
)

const hasAnyObjectSize = computed(() =>
  indexedPrimaryObjects.value.some((e) => e.totalSizeMB > 0)
)

const showDbStorageBar = computed(() =>
  Boolean(selectedDb.value && ((selectedDb.value.size_mb ?? 0) > 0 || selectedDbStorage.value || hasAnyObjectSize.value))
)

function objectSizeMB(objId: string): number {
  return objectMetricsById.value.get(objId)?.totalSizeMB ?? 0
}

function objectSizeTooltip(objId: string): string {
  const info = objectMetricsById.value.get(objId)?.storage
  if (!info) return ''
  const parts: string[] = []
  if ((info.data_mb ?? 0) > 0) parts.push(`${t('storage.data')}: ${formatSizeMB(info.data_mb)}`)
  if ((info.index_mb ?? 0) > 0) parts.push(`${t('storage.indexes')}: ${formatSizeMB(info.index_mb)}`)
  if ((info.lob_mb ?? 0) > 0) parts.push(`${t('storage.lob')}: ${formatSizeMB(info.lob_mb)}`)
  if ((info.data_free_mb ?? 0) > 0) parts.push(`${t('storage.free')}: ${formatSizeMB(info.data_free_mb)}`)
  return parts.join(' · ')
}

async function exportSizingReport(format: 'csv' | 'md'): Promise<void> {
  if (!selectedDb.value) return
  exportNotice.value = null
  loadError.value = null
  const client = getApi()
  if (typeof client.saveTextExportFile !== 'function') return
  const payload = {
    serverName: selectedServerName.value,
    databaseName: selectedDb.value.name,
    databaseSizeMB: selectedDb.value.size_mb ?? 0,
    databaseStorage: selectedDbStorage.value,
    objects: catalog.value?.objects ?? [],
  }
  const opts = { redactHosts: enterprisePolicy.value.enforce_host_redaction }
  const content = format === 'csv'
    ? buildDatabaseSizingCSV(payload, opts)
    : buildDatabaseSizingMarkdown(payload, opts)
  const safeName = selectedDb.value.name.replace(/[^A-Za-z0-9_-]+/g, '_') || 'database'
  try {
    const path = await client.saveTextExportFile(
      `tejonmap-sizing-${safeName}.${format}`,
      format === 'csv' ? 'CSV (*.csv)' : 'Markdown (*.md)',
      `*.${format}`,
      content
    )
    if (path) {
      exportNotice.value = t('storage.exportSaved', { path })
    }
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err)
  }
}

const userDatabases = computed(() =>
  sortedDatabases.value.filter((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

const systemDatabases = computed(() =>
  sortedDatabases.value.filter((d) => SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
)

const visibleUserDatabases = computed(() => {
  const q = dbFilterText.value.trim().toLowerCase()
  if (!q) return userDatabases.value
  // The selected database stays visible so the user never loses track of what is loaded below.
  return userDatabases.value.filter((d) => {
    if (d.id === selectedDbId.value) return true
    if (d.name.toLowerCase().includes(q)) return true
    if (dbLinkedAppSuffix(d).toLowerCase().includes(q)) return true
    const st = dbStatus(d.id)
    if (st) {
      if (t(`logbook.dbStatus_${st}`).toLowerCase().includes(q)) return true
      if (dbStatusBilingualTerms(st).toLowerCase().includes(q)) return true
    }
    if (dbNotePreview(d).toLowerCase().includes(q)) return true
    return false
  })
})

const selectedDb = computed(
  () => databases.value.find((d) => d.id === selectedDbId.value) ?? null
)

const indexedPrimaryObjects = computed(() =>
  (catalog.value?.objects ?? [])
    .filter((o) => !o.parent_object_id)
    .map((obj) => {
      const storage = parseObjectStorage(obj.metadata_json)
      const totalSizeMB = storage
        ? (storage.total_mb ?? 0) > 0
          ? storage.total_mb ?? 0
          : roundMB((storage.data_mb ?? 0) + (storage.index_mb ?? 0) + (storage.lob_mb ?? 0))
        : 0
      const qualified = `${obj.schema_name}.${obj.name}`
      return {
        obj,
        isView: isView(obj),
        storage,
        totalSizeMB,
        qualified,
        searchHaystack: `${qualified} ${obj.description || ''}`.toLowerCase(),
      }
    })
    .sort((a, b) => a.qualified.localeCompare(b.qualified))
)

const objectMetricsById = computed(() => {
  const m = new Map<string, { storage: ReturnType<typeof parseObjectStorage>; totalSizeMB: number }>()
  for (const entry of indexedPrimaryObjects.value) {
    m.set(entry.obj.id, { storage: entry.storage, totalSizeMB: entry.totalSizeMB })
  }
  return m
})

const primaryObjects = computed<DBObjectRecord[]>(() =>
  indexedPrimaryObjects.value.map((e) => e.obj)
)

const sortedRoutines = computed<RoutineRecord[]>(() =>
  [...(catalog.value?.routines ?? [])].sort((a, b) =>
    `${a.schema_name}.${a.name}`.localeCompare(`${b.schema_name}.${b.name}`)
  )
)

function isView(o: DBObjectRecord): boolean {
  return (o.object_type || '').trim().toLowerCase().includes('view')
}

const typeCounts = computed(() => {
  const views = primaryObjects.value.filter(isView).length
  return {
    table: primaryObjects.value.length - views,
    view: views,
    routine: sortedRoutines.value.length,
  }
})

const schemaOptions = computed(() => {
  const counts = new Map<string, number>()
  for (const item of [...primaryObjects.value, ...sortedRoutines.value]) {
    if (item.schema_name) counts.set(item.schema_name, (counts.get(item.schema_name) ?? 0) + 1)
  }
  return [...counts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => a.name.localeCompare(b.name))
})

const markerCounts = computed(() => {
  const inDb: CatalogBookmarkRecord[] = []
  for (const o of primaryObjects.value) {
    const bm = bookmarkMap.value.get(`object:${o.id}`)
    if (bm) inDb.push(bm)
  }
  for (const r of sortedRoutines.value) {
    const bm = bookmarkMap.value.get(`routine:${r.id}`)
    if (bm) inDb.push(bm)
  }
  return countMarkerFilters(inDb)
})

const hasActiveFilters = computed(() =>
  Boolean(filterText.value.trim() || typeFilter.value || schemaFilter.value || markerFilter.value)
)

const filteredObjects = computed(() => {
  if (typeFilter.value === 'routine') return []
  const q = filterText.value.trim().toLowerCase()
  const rows = indexedPrimaryObjects.value.filter((entry) => {
    if (typeFilter.value && (typeFilter.value === 'view') !== entry.isView) return false
    if (schemaFilter.value && entry.obj.schema_name !== schemaFilter.value) return false
    if (!matchesMarkerFilter(bookmarkMap.value.get(`object:${entry.obj.id}`), markerFilter.value)) return false
    if (!q) return true
    return entry.searchHaystack.includes(q)
  })
  if (objectSortBy.value === 'size_desc') {
    return [...rows]
      .sort((a, b) => {
        const diff = b.totalSizeMB - a.totalSizeMB
        if (diff !== 0) return diff
        if ((b.obj.row_estimate ?? 0) !== (a.obj.row_estimate ?? 0)) {
          return (b.obj.row_estimate ?? 0) - (a.obj.row_estimate ?? 0)
        }
        return a.qualified.localeCompare(b.qualified)
      })
      .map((e) => e.obj)
  }
  if (objectSortBy.value === 'rows_desc') {
    return [...rows]
      .sort((a, b) => {
        if ((b.obj.row_estimate ?? 0) !== (a.obj.row_estimate ?? 0)) {
          return (b.obj.row_estimate ?? 0) - (a.obj.row_estimate ?? 0)
        }
        return a.qualified.localeCompare(b.qualified)
      })
      .map((e) => e.obj)
  }
  return rows.map((e) => e.obj)
})

const filteredRoutines = computed(() => {
  if (typeFilter.value && typeFilter.value !== 'routine') return []
  const q = filterText.value.trim().toLowerCase()
  return sortedRoutines.value.filter((r) => {
    if (schemaFilter.value && r.schema_name !== schemaFilter.value) return false
    if (!matchesMarkerFilter(bookmarkMap.value.get(`routine:${r.id}`), markerFilter.value)) return false
    if (!q) return true
    return `${r.schema_name}.${r.name} ${r.routine_type} ${r.description || ''}`.toLowerCase().includes(q)
  })
})

watch([filterText, typeFilter, schemaFilter, markerFilter, catalog], () => {
  objLimit.value = PAGE_SIZE
  rtLimit.value = PAGE_SIZE
  // A rescan can drop the selected schema; an orphan value would leave the select blank.
  if (schemaFilter.value && !schemaOptions.value.some((s) => s.name === schemaFilter.value)) {
    schemaFilter.value = ''
  }
})

function clearFilters(): void {
  filterText.value = ''
  typeFilter.value = ''
  schemaFilter.value = ''
  markerFilter.value = ''
}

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

async function loadDatabases(
  serverId: string,
  preferredDbId?: string,
  preferredDbName?: string
): Promise<void> {
  const client = getApi()
  if (!serverId || typeof client.listServerDatabases !== 'function') {
    databases.value = []
    dbActivityById.value = {}
    selectedDbId.value = ''
    catalog.value = null
    return
  }
  const seq = ++dbsSeq
  loading.value = true
  loadError.value = null
  dbActivityById.value = {}
  try {
    const list = (await client.listServerDatabases(serverId)) ?? []
    if (seq !== dbsSeq) return
    databases.value = list
    if (typeof client.listServerDatabaseActivity === 'function') {
      client
        .listServerDatabaseActivity(serverId)
        .then((res) => {
          if (seq === dbsSeq) dbActivityById.value = res ?? {}
        })
        .catch(() => {
          if (seq === dbsSeq) dbActivityById.value = {}
        })
    }
    let targetDb: DatabaseRecord | undefined
    if (preferredDbId) {
      targetDb = list.find((d) => d.id === preferredDbId)
    }
    if (!targetDb && preferredDbName) {
      const needle = preferredDbName.trim().toLowerCase()
      targetDb = list.find((d) => d.name.trim().toLowerCase() === needle)
    }
    if (targetDb) {
      selectedDbId.value = targetDb.id
      if (SYSTEM_DB_NAMES.has(targetDb.name.trim().toLowerCase())) {
        showSystemDbs.value = true
      }
    } else {
      const stillValid = list.some((d) => d.id === selectedDbId.value)
      if (!stillValid) {
        const sorted = [...list].sort((a, b) => a.name.localeCompare(b.name))
        const firstUser = sorted.find((d) => !SYSTEM_DB_NAMES.has(d.name.trim().toLowerCase()))
        const picked = firstUser ?? sorted[0] ?? null
        selectedDbId.value = picked ? picked.id : ''
        showSystemDbs.value = Boolean(picked && !firstUser)
      }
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
  dbActivityById.value = {}
  dbFilterText.value = ''
  clearFilters()
  void loadDatabases(selectedServerId.value)
}

function selectDatabase(dbId: string): void {
  selectedDbId.value = dbId
  clearFilters()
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

watch(
  () => props.focusRequest?.nonce,
  () => {
    const req = props.focusRequest
    if (!req?.serverId) return
    selectedServerId.value = req.serverId
    dbFilterText.value = ''
    clearFilters()
    void loadDatabases(req.serverId, req.databaseId, req.databaseName)
  },
  { immediate: true }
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

      <div v-if="servers.length > 0" class="flex flex-wrap items-center gap-1.5">
        <button
          v-if="selectedDb"
          type="button"
          data-testid="quick-catalog-capture-baseline-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
          @click="
            appStore.openBaselineCapture({
              serverId: selectedServerId,
              databaseId: selectedDb.id,
              databaseName: selectedDb.name,
            })
          "
        >
          <History class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('history.quickCaptureBtn') }}
        </button>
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
        <div v-if="userDatabases.length > DB_FILTER_MIN || hasAnyDbSize || hasAnyDbActivity" class="flex flex-wrap items-center gap-2">
          <input
            v-if="userDatabases.length > DB_FILTER_MIN"
            v-model="dbFilterText"
            type="text"
            data-testid="quick-catalog-db-filter-input"
            :placeholder="t('explorer.quickCatalogDbFilterPlaceholder', { count: userDatabases.length })"
            :aria-label="t('explorer.quickCatalogDbFilterPlaceholder', { count: userDatabases.length })"
            class="w-full max-w-xs rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
          />
          <select
            v-if="hasAnyDbSize || hasAnyDbActivity"
            v-model="dbSortBy"
            data-testid="quick-catalog-db-sort"
            :aria-label="t('activity.usage.sortLabel')"
            class="rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 text-[11px] font-semibold text-slate-700 focus:border-tejon-emerald focus:outline-none"
          >
            <option value="name">{{ t('storage.sortDbByName') }}</option>
            <option v-if="hasAnyDbSize" value="size_desc">{{ t('storage.sortDbBySize') }}</option>
            <option v-if="hasAnyDbActivity" value="idle_desc">{{ t('activity.verdict.sortIdleFirst') }}</option>
          </select>
        </div>
        <div v-if="userDatabases.length > 0" class="flex max-h-32 flex-wrap gap-1.5 overflow-y-auto pr-0.5">
          <button
            v-for="db in visibleUserDatabases"
            :key="db.id"
            type="button"
            :data-testid="`quick-catalog-db-${db.id}`"
            :title="dbChipTooltip(db)"
            class="inline-flex max-w-full items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-semibold transition"
            :class="
              selectedDbId === db.id
                ? 'border-tejon-navy bg-tejon-navy text-white shadow-sm'
                : 'border-slate-200 bg-slate-50 text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50/50'
            "
            @click="selectDatabase(db.id)"
          >
            <Database class="h-3 w-3 shrink-0" />
            <span class="truncate">
              {{ db.name }}<span
                v-if="dbLinkedAppSuffix(db)"
                :data-testid="`quick-catalog-db-apps-${db.id}`"
                class="font-normal opacity-80"
              >{{ ` (${dbLinkedAppSuffix(db)})` }}</span>
            </span>
            <span
              v-if="formatSizeMB(db.size_mb)"
              :data-testid="`quick-catalog-db-size-${db.id}`"
              class="shrink-0 rounded px-1 py-0 font-mono text-[10px] font-semibold"
              :class="selectedDbId === db.id ? 'bg-white/20 text-white' : 'bg-white text-slate-600 ring-1 ring-slate-200'"
            >
              {{ formatSizeMB(db.size_mb) }}
            </span>
            <span
              v-else-if="!isDatabaseSizeMeasured(db.size_mb, db.metadata_json)"
              :data-testid="`quick-catalog-db-size-unmeasured-${db.id}`"
              class="shrink-0 rounded px-1 py-0 text-[9px]"
              :class="selectedDbId === db.id ? 'bg-white/15 text-slate-200' : 'bg-slate-200/80 text-slate-500'"
            >
              {{ t('storage.notMeasured') }}
            </span>
            <span
              v-if="dbActivityById[db.id]?.verdict === 'quiet'"
              :data-testid="`quick-catalog-db-activity-${db.id}`"
              class="shrink-0 rounded border px-1 py-0 text-[9px] font-bold"
              :class="activityBadgeClass(dbActivityById[db.id]!)"
            >
              {{ formatActivityShortLabel(dbActivityById[db.id], t) }}
            </span>
            <span
              v-if="dbStatus(db.id)"
              :data-testid="`quick-catalog-db-status-${db.id}`"
              class="shrink-0 rounded border px-1 py-0 text-[9px] font-bold"
              :class="dbStatusBadgeClass(dbStatus(db.id) as DatabaseStatus)"
            >
              {{ t(`logbook.dbStatus_${dbStatus(db.id) as DatabaseStatus}`) }}
            </span>
            <span
              v-if="dbMarker(db.id)"
              class="h-2 w-2 shrink-0 rounded-full"
              :class="markerDotClass(dbMarker(db.id) as MarkerType)"
              :title="markerLabel(dbMarker(db.id) as MarkerType)"
            />
            <FileText
              v-if="dbNotePreview(db)"
              :data-testid="`quick-catalog-db-desc-${db.id}`"
              class="h-3 w-3 shrink-0"
              :class="selectedDbId === db.id ? 'text-emerald-300' : 'text-tejon-emerald'"
              :title="dbNotePreview(db)"
            />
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
              :title="dbChipTooltip(db)"
              class="inline-flex max-w-full items-center gap-1 rounded-lg border px-2.5 py-1 text-xs font-medium transition"
              :class="
                selectedDbId === db.id
                  ? 'border-tejon-navy bg-tejon-navy text-white shadow-sm'
                  : 'border-slate-200 bg-slate-50 text-slate-600 hover:border-slate-300 hover:bg-slate-100'
              "
              @click="selectDatabase(db.id)"
            >
              <span class="truncate">
                {{ db.name }}<span
                  v-if="dbLinkedAppSuffix(db)"
                  :data-testid="`quick-catalog-db-apps-${db.id}`"
                  class="font-normal opacity-80"
                >{{ ` (${dbLinkedAppSuffix(db)})` }}</span>
              </span>
              <span
                v-if="dbStatus(db.id)"
                :data-testid="`quick-catalog-db-status-${db.id}`"
                class="shrink-0 rounded border px-1 py-0 text-[9px] font-bold"
                :class="dbStatusBadgeClass(dbStatus(db.id) as DatabaseStatus)"
              >
                {{ t(`logbook.dbStatus_${dbStatus(db.id) as DatabaseStatus}`) }}
              </span>
              <FileText
                v-if="dbNotePreview(db)"
                :data-testid="`quick-catalog-db-desc-${db.id}`"
                class="h-3 w-3 shrink-0"
                :class="selectedDbId === db.id ? 'text-emerald-300' : 'text-tejon-emerald'"
                :title="dbNotePreview(db)"
              />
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
        <div
          v-if="selectedDb && selectedDbActivity && (selectedDbActivity.verdict !== 'unknown' || selectedDbActivity.inbound_refs > 0)"
          data-testid="quick-catalog-db-activity-bar"
          class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-1.5 text-[11px] text-slate-700"
        >
          <span class="font-semibold text-tejon-navy">{{ t('activity.verdict.title') }}:</span>
          <span
            v-if="formatActivityShortLabel(selectedDbActivity, t, locale)"
            class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
            :class="activityBadgeClass(selectedDbActivity)"
          >
            {{ formatActivityShortLabel(selectedDbActivity, t, locale) }}
          </span>
          <span v-if="selectedDbActivity.last_activity_at">
            {{
              selectedDbActivity.activity_source === 'delta'
                ? t('activity.verdict.lastUseDelta', { at: fmtDate(selectedDbActivity.last_activity_at) })
                : t('activity.verdict.lastUseAt', { at: fmtDate(selectedDbActivity.last_activity_at) })
            }}
          </span>
          <span v-if="selectedDbActivity.observation_since" class="text-[10px] text-slate-500">
            {{ t('activity.verdict.observedSince', { since: fmtDate(selectedDbActivity.observation_since) }) }}
          </span>
          <span v-if="selectedDbActivity.restarted_after_last_use" class="text-[10px] text-amber-800">
            ↺ {{ t('activity.verdict.restartedCaveat') }}
          </span>
          <span
            v-if="selectedDbActivity.inbound_refs > 0"
            class="rounded border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
          >
            {{ t('activity.verdict.inboundRefsWarn', { count: selectedDbActivity.inbound_refs }) }}
          </span>
        </div>
        <div
          v-if="showDbStorageBar && selectedDb"
          data-testid="quick-catalog-db-storage-bar"
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-2 text-[11px] text-slate-700"
          :title="t('storage.readOnlyMetaHint')"
        >
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span class="inline-flex items-center gap-1.5 font-semibold text-tejon-navy">
              <HardDrive class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
              {{ t('storage.sizeLabel') }}:
              <span class="font-mono">{{ formatSizeMB(selectedDb.size_mb) || '—' }}</span>
            </span>
            <span v-if="selectedDbStorage?.data_mb" class="font-mono text-slate-600">
              {{ t('storage.data') }}: {{ formatSizeMB(selectedDbStorage.data_mb) }}
            </span>
            <span v-if="selectedDbStorage?.index_mb" class="font-mono text-slate-600">
              {{ t('storage.indexes') }}: {{ formatSizeMB(selectedDbStorage.index_mb) }}
            </span>
            <span v-if="selectedDbStorage?.log_mb" class="font-mono text-slate-600">
              {{ t('storage.log') }}: {{ formatSizeMB(selectedDbStorage.log_mb) }}
            </span>
            <span v-if="selectedDbStorage?.data_free_mb" class="font-mono text-slate-500">
              {{ t('storage.free') }}: {{ formatSizeMB(selectedDbStorage.data_free_mb) }}
            </span>
          </div>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              data-testid="quick-catalog-export-sizing-csv"
              :title="t('storage.exportSizingTitle')"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-700 hover:bg-slate-100"
              @click="exportSizingReport('csv')"
            >
              <Download class="h-3 w-3" aria-hidden="true" />
              {{ t('storage.exportCsv') }}
            </button>
            <button
              type="button"
              data-testid="quick-catalog-export-sizing-md"
              :title="t('storage.exportSizingTitle')"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-slate-700 hover:bg-slate-100"
              @click="exportSizingReport('md')"
            >
              <Download class="h-3 w-3" aria-hidden="true" />
              {{ t('storage.exportMd') }}
            </button>
          </div>
        </div>
        <p v-if="exportNotice" class="rounded-lg bg-emerald-50 px-3 py-1.5 text-[11px] text-emerald-800">
          {{ exportNotice }}
        </p>

        <div class="flex flex-wrap items-center gap-2">
          <div class="relative min-w-[200px] flex-1">
            <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="filterText"
              type="text"
              data-testid="quick-catalog-filter-input"
              :placeholder="t('explorer.quickCatalogFilterPlaceholder', { db: selectedDb?.name || '' })"
              :aria-label="t('explorer.quickCatalogFilterPlaceholder', { db: selectedDb?.name || '' })"
              class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>
          <select
            v-model="typeFilter"
            data-testid="quick-catalog-type-filter"
            :aria-label="t('explorer.quickCatalogTypeAria')"
            class="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs text-tejon-navy focus:border-tejon-emerald focus:outline-none"
          >
            <option value="">{{ t('explorer.quickCatalogTypeAll') }}</option>
            <option value="table">{{ t('explorer.quickCatalogTypeTables', { count: typeCounts.table }) }}</option>
            <option value="view">{{ t('explorer.quickCatalogTypeViews', { count: typeCounts.view }) }}</option>
            <option value="routine">{{ t('explorer.quickCatalogTypeRoutines', { count: typeCounts.routine }) }}</option>
          </select>
          <select
            v-if="schemaOptions.length > 1"
            v-model="schemaFilter"
            data-testid="quick-catalog-schema-filter"
            :aria-label="t('explorer.quickCatalogSchemaAria')"
            class="max-w-[200px] rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs text-tejon-navy focus:border-tejon-emerald focus:outline-none"
          >
            <option value="">{{ t('explorer.quickCatalogSchemaAll', { count: schemaOptions.length }) }}</option>
            <option v-for="sch in schemaOptions" :key="sch.name" :value="sch.name">
              {{ sch.name }} ({{ sch.count }})
            </option>
          </select>
          <select
            v-model="objectSortBy"
            data-testid="quick-catalog-sort-select"
            :aria-label="t('storage.sizeLabel')"
            class="rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-xs text-tejon-navy focus:border-tejon-emerald focus:outline-none"
          >
            <option value="name">{{ t('storage.sortByName') }}</option>
            <option value="size_desc">{{ t('storage.sortBySize') }}</option>
            <option value="rows_desc">{{ t('storage.sortByRows') }}</option>
          </select>
          <button
            v-if="hasActiveFilters"
            type="button"
            data-testid="quick-catalog-clear-filters"
            class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
            @click="clearFilters"
          >
            <X class="h-3.5 w-3.5" aria-hidden="true" />
            {{ t('explorer.quickCatalogClearFilters') }}
          </button>
        </div>

        <CatalogMarkerFilter v-model="markerFilter" :counts="markerCounts" test-id-prefix="quick-catalog" />

        <p
          v-if="filteredObjects.length === 0 && filteredRoutines.length === 0"
          data-testid="quick-catalog-no-hits"
          class="rounded-lg bg-slate-50 p-4 text-center text-xs text-slate-500"
        >
          {{
            filterText.trim()
              ? t('explorer.quickCatalogNoFilterHits', { query: filterText.trim() })
              : t('explorer.quickCatalogNoFilterHitsGeneric')
          }}
        </p>

        <div v-if="filteredObjects.length > 0" class="space-y-2">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
            {{ t('explorer.quickCatalogTablesSection', { count: filteredObjects.length }) }}
          </h4>
          <div class="grid max-h-64 grid-cols-1 gap-2 overflow-y-auto pr-0.5 sm:grid-cols-2">
            <button
              v-for="obj in filteredObjects.slice(0, objLimit)"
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
                  <span
                    v-if="formatSizeMB(objectSizeMB(obj.id))"
                    :data-testid="`quick-catalog-obj-size-${obj.id}`"
                    :title="objectSizeTooltip(obj.id)"
                    class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark ring-1 ring-emerald-200"
                  >
                    {{ formatSizeMB(objectSizeMB(obj.id)) }}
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
          <ExplorerShowMoreButton
            :shown="objLimit"
            :total="filteredObjects.length"
            test-id="quick-catalog-obj-more"
            @more="objLimit += PAGE_SIZE"
          />
        </div>

        <div v-if="filteredRoutines.length > 0" class="space-y-2">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
            {{ t('explorer.quickCatalogRoutinesSection', { count: filteredRoutines.length }) }}
          </h4>
          <div class="grid max-h-64 grid-cols-1 gap-2 overflow-y-auto pr-0.5 sm:grid-cols-2">
            <button
              v-for="rt in filteredRoutines.slice(0, rtLimit)"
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
          <ExplorerShowMoreButton
            :shown="rtLimit"
            :total="filteredRoutines.length"
            test-id="quick-catalog-rt-more"
            @more="rtLimit += PAGE_SIZE"
          />
        </div>
      </div>
    </div>
  </div>
</template>
