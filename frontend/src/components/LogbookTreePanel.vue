<script setup lang="ts">
import { ChevronDown, ChevronRight, Columns3, Database, Eye, FileCode2, FileText, GitFork, Link2, Server, Table2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n, type MessageKey } from '../i18n'
import type {
  AnnotationRecord,
  AssetApplicationLink,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  ColumnRecord,
  DatabaseActivitySummary,
  DatabaseCatalogView,
  DatabaseRecord,
  DBObjectRecord,
  RoutineRecord,
  ServerView,
} from '../types/api'
import {
  annotationKeyDatabase,
  annotationKeyObject,
  annotationKeyRoutine,
  annotationKeyServer,
} from '../utils/annotations'
import { assetLinkLookupKey, indexAppLinksByAsset, mergeAppAndShortLabels } from '../utils/assetAppLinks'
import {
  buildColumnNode,
  buildDatabaseNode,
  buildObjectNode,
  buildRoutineNode,
  buildServerNode,
  isViewObjectType,
  type LogbookNodeSelection,
  type LogbookTreeExternalFilters,
} from '../utils/logbook'
import {
  activityBadgeClass,
  compareActivityIdleFirst,
  formatActivityShortLabel,
  formatActivityTooltip,
} from '../utils/dbActivity'
import {
  dbStatusBadgeClass,
  extractDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import {
  bookmarkSortRank,
  extractAppLabel,
  extractMarkerType,
  MARKER_TYPES,
  markerBadgeClass,
  markerDotClass,
  UNMARKED_SORT_RANK,
  type MarkerType,
} from '../utils/markers'
import {
  analyzeColumnSizing,
  columnWeightBadgeClass,
  columnWeightLabelKey,
  formatSizeMB,
  isDatabaseSizeMeasured,
  objectTotalSizeMB,
  parseDatabaseStorage,
  parseObjectStorage,
  type ColumnSizeHint,
} from '../utils/storageSizing'

type TreeSortMode = 'marked' | 'alpha' | 'size' | 'idle'
const SORT_STORAGE_KEY = 'tejonmap.logbook.treeSort'

function readStoredSort(): TreeSortMode {
  try {
    const raw = window.localStorage.getItem(SORT_STORAGE_KEY)
    if (raw === 'alpha' || raw === 'size' || raw === 'idle') return raw
    return 'marked'
  } catch {
    return 'marked'
  }
}

const props = defineProps<{
  servers: ServerView[]
  databasesByServer: Record<string, DatabaseRecord[]>
  catalogByDb: Record<string, DatabaseCatalogView>
  columnsByObj: Record<string, ColumnRecord[]>
  annotations: AnnotationRecord[]
  dependencies: CatalogDependencyRecord[]
  bookmarks: CatalogBookmarkRecord[]
  assetAppLinks?: AssetApplicationLink[]
  activityByDbId?: Record<string, DatabaseActivitySummary>
  expandedServers: Record<string, boolean>
  expandedDbs: Record<string, boolean>
  expandedObjs: Record<string, boolean>
  loadingDbs: Record<string, boolean>
  loadingObjs: Record<string, boolean>
  selectedKey: string
  loading: boolean
  externalFilters?: LogbookTreeExternalFilters
  hideLocalFilters?: boolean
}>()

const emit = defineEmits<{
  (e: 'select', node: LogbookNodeSelection): void
  (e: 'toggle-server', serverId: string): void
  (e: 'toggle-db', dbId: string): void
  (e: 'toggle-object', objectId: string): void
}>()

const { t, locale } = useI18n()

function dbActivity(dbId: string): DatabaseActivitySummary | undefined {
  return props.activityByDbId?.[dbId]
}

const searchText = ref('')
const withoutDescOnly = ref(false)
const withDepsOnly = ref(false)
const markerFilter = ref<'all' | 'any' | MarkerType>('all')
const sortMode = ref<TreeSortMode>(readStoredSort())
watch(sortMode, (mode) => {
  try {
    window.localStorage.setItem(SORT_STORAGE_KEY, mode)
  } catch {
    // Storage unavailable: the choice still applies for this session.
  }
})

const effectiveFilters = computed<LogbookTreeExternalFilters>(() =>
  props.externalFilters ?? {
    searchText: searchText.value,
    withoutDescOnly: withoutDescOnly.value,
    withDepsOnly: withDepsOnly.value,
    markerFilter: markerFilter.value,
  }
)

const depCountByKey = computed(() => {
  const counts = new Map<string, number>()
  for (const dep of props.dependencies) {
    const k = `${dep.source_kind.toLowerCase()}|${dep.source_key.toLowerCase()}`
    counts.set(k, (counts.get(k) ?? 0) + 1)
  }
  return counts
})

const markerByTarget = computed(() => {
  const map = new Map<string, MarkerType>()
  for (const bm of props.bookmarks) {
    const tier = extractMarkerType(bm.tags)
    if (!tier) continue
    map.set(`${bm.target_kind.toLowerCase()}|${bm.target_id.toLowerCase()}`, tier)
  }
  return map
})

const dbStatusByDbId = computed(() => {
  const map = new Map<string, DatabaseStatus>()
  for (const bm of props.bookmarks) {
    if (bm.target_kind.toLowerCase() !== 'database') continue
    const status = extractDatabaseStatus(bm.tags)
    if (!status) continue
    map.set(bm.target_id.toLowerCase(), status)
  }
  return map
})

// Only favorites/markers are stored, so an empty map means "nothing to reorder".
const sortRankByTarget = computed(() => {
  const map = new Map<string, number>()
  for (const bm of props.bookmarks) {
    const rank = bookmarkSortRank(bm)
    if (rank !== UNMARKED_SORT_RANK) map.set(`${bm.target_kind.toLowerCase()}|${bm.target_id.toLowerCase()}`, rank)
  }
  return map
})

const appLabelByTarget = computed(() => {
  const map = new Map<string, string>()
  for (const bm of props.bookmarks) {
    const label = extractAppLabel(bm.tags)
    if (label) map.set(`${bm.target_kind.toLowerCase()}|${bm.target_id.toLowerCase()}`, label)
  }
  return map
})

const appLinksByAsset = computed(() => indexAppLinksByAsset(props.assetAppLinks ?? []))

function nodeLinkedAppNames(kind: LogbookNodeSelection['kind'], canonicalKey: string): string[] {
  if (!canonicalKey || kind === 'column') return []
  return (appLinksByAsset.value.get(assetLinkLookupKey(kind, canonicalKey)) ?? []).map((l) => l.application_name)
}

function nodeCombinedAppSuffix(kind: LogbookNodeSelection['kind'], markerIdOrKey: string, canonicalKey: string): string {
  const { appNames, extraShortLabel } = mergeAppAndShortLabels(
    nodeLinkedAppNames(kind, canonicalKey),
    nodeAppLabel(kind, markerIdOrKey)
  )
  const parts = [...appNames, ...(extraShortLabel ? [extraShortLabel] : [])]
  return parts.join(', ')
}

// Stable bucket pass, O(n): the catalog already arrives alphabetical, so that order survives inside each rank.
function sortSiblings<T extends { id: string }>(kind: LogbookNodeSelection['kind'], items: T[]): T[] {
  const ranks = sortRankByTarget.value
  if (sortMode.value !== 'marked' || ranks.size === 0) return items
  const buckets: T[][] = []
  for (const item of items) {
    const rank = ranks.get(`${kind}|${item.id.toLowerCase()}`) ?? UNMARKED_SORT_RANK
    ;(buckets[rank] ??= []).push(item)
  }
  return buckets.flat()
}

function nodeAppLabel(kind: LogbookNodeSelection['kind'], markerIdOrKey: string): string {
  if (!markerIdOrKey) return ''
  return appLabelByTarget.value.get(`${kind}|${markerIdOrKey.toLowerCase()}`) ?? ''
}

function nodeDbStatus(dbId: string): DatabaseStatus | '' {
  if (!dbId) return ''
  return dbStatusByDbId.value.get(dbId.toLowerCase()) ?? ''
}

const SECTION_PAGE_SIZE = 200
const sectionLimits = ref<Record<string, number>>({})

function getSectionLimit(key: string): number {
  return sectionLimits.value[key] ?? SECTION_PAGE_SIZE
}

function showMoreInSection(key: string): void {
  sectionLimits.value = {
    ...sectionLimits.value,
    [key]: getSectionLimit(key) + SECTION_PAGE_SIZE,
  }
}

watch([effectiveFilters, sortMode], () => {
  sectionLimits.value = {}
}, { deep: true })

const notedKeys = computed(() => {
  const set = new Set<string>()
  for (const ann of props.annotations) {
    if ((ann.notes || '').trim().length === 0) continue
    set.add(`${ann.target_kind.toLowerCase()}|${ann.target_key.toLowerCase()}`)
  }
  return set
})

function hasNote(kind: string, key: string): boolean {
  return notedKeys.value.has(`${kind.toLowerCase()}|${key.toLowerCase()}`)
}

function depCount(kind: string, key: string): number {
  return depCountByKey.value.get(`${kind.toLowerCase()}|${key.toLowerCase()}`) ?? 0
}

function nodeMarker(kind: LogbookNodeSelection['kind'], markerIdOrKey: string): MarkerType | '' {
  if (!markerIdOrKey) return ''
  return markerByTarget.value.get(`${kind}|${markerIdOrKey.toLowerCase()}`) ?? ''
}

function markerLabel(kind: LogbookNodeSelection['kind'], markerIdOrKey: string): string {
  const tier = nodeMarker(kind, markerIdOrKey)
  return tier ? t(`bookmarks.marker_${tier}`) : ''
}

function matchesEntityFilters(
  kind: LogbookNodeSelection['kind'],
  key: string,
  label: string,
  markerIdOrKey: string
): boolean {
  const filters = effectiveFilters.value
  const needle = filters.searchText.trim().toLowerCase()
  if (
    needle &&
    !label.toLowerCase().includes(needle) &&
    !key.toLowerCase().includes(needle) &&
    !nodeAppLabel(kind, markerIdOrKey).toLowerCase().includes(needle) &&
    !nodeLinkedAppNames(kind, key).some((n) => n.toLowerCase().includes(needle))
  ) {
    return false
  }
  if (filters.withoutDescOnly && hasNote(kind, key)) {
    return false
  }
  if (filters.withDepsOnly && depCount(kind, key) === 0) {
    return false
  }
  if (filters.markerFilter !== 'all') {
    const m = nodeMarker(kind, markerIdOrKey)
    if (filters.markerFilter === 'any') {
      if (!m) return false
    } else if (m !== filters.markerFilter) {
      return false
    }
  }
  return true
}

function dbSizeTooltip(db: DatabaseRecord): string {
  const st = parseDatabaseStorage(db.metadata_json)
  if (!st) return t('storage.readOnlyMetaHint')
  const parts: string[] = []
  if ((st.data_mb ?? 0) > 0) parts.push(`${t('storage.data')}: ${formatSizeMB(st.data_mb)}`)
  if ((st.index_mb ?? 0) > 0) parts.push(`${t('storage.indexes')}: ${formatSizeMB(st.index_mb)}`)
  if ((st.log_mb ?? 0) > 0) parts.push(`${t('storage.log')}: ${formatSizeMB(st.log_mb)}`)
  if ((st.data_free_mb ?? 0) > 0) parts.push(`${t('storage.free')}: ${formatSizeMB(st.data_free_mb)}`)
  return parts.length > 0 ? parts.join(' · ') : t('storage.readOnlyMetaHint')
}

function objSizeTooltip(obj: DBObjectRecord): string {
  const st = parseObjectStorage(obj.metadata_json)
  const parts: string[] = []
  if ((st?.data_mb ?? 0) > 0) parts.push(`${t('storage.data')}: ${formatSizeMB(st?.data_mb)}`)
  if ((st?.index_mb ?? 0) > 0) parts.push(`${t('storage.indexes')}: ${formatSizeMB(st?.index_mb)}`)
  if ((st?.lob_mb ?? 0) > 0) parts.push(`${t('storage.lob')}: ${formatSizeMB(st?.lob_mb)}`)
  if ((st?.data_free_mb ?? 0) > 0) parts.push(`${t('storage.free')}: ${formatSizeMB(st?.data_free_mb)}`)
  if ((obj.row_estimate ?? 0) > 0) parts.push(t('explorer.rowsEstimate', { count: obj.row_estimate }))
  return parts.length > 0 ? parts.join(' · ') : t('storage.readOnlyMetaHint')
}

function filteredObjects(srv: ServerView, db: DatabaseRecord): DBObjectRecord[] {
  const objs = props.catalogByDb[db.id]?.objects ?? []
  const filtered = objs.filter((obj) => {
    if (obj.parent_object_id) return false
    const node = buildObjectNode(srv, db, obj)
    const selfOk = matchesEntityFilters('object', node.canonicalKey, node.label, obj.id)
    if (selfOk) return true
    const cols = props.columnsByObj[obj.id] ?? []
    return cols.some((col) => {
      const colNode = buildColumnNode(srv, db, obj, col.name)
      return matchesEntityFilters('column', colNode.canonicalKey, `${colNode.label} ${col.data_type || ''}`, colNode.canonicalKey)
    })
  })
  if (sortMode.value === 'size') {
    return [...filtered].sort((a, b) => {
      const diff = objectTotalSizeMB(b) - objectTotalSizeMB(a)
      return diff !== 0 ? diff : a.name.localeCompare(b.name)
    })
  }
  return sortSiblings('object', filtered)
}

type ObjectSectionKey = 'tables' | 'views' | 'synonyms'
const OBJECT_SECTION_KEYS: ObjectSectionKey[] = ['tables', 'views', 'synonyms']
const OBJECT_TYPE_BADGES: Record<string, string> = {
  materialized_view: 'MAT',
  partitioned_table: 'PART',
  foreign_table: 'FDW',
}

function objectTypeBadge(objectType: string): string {
  return OBJECT_TYPE_BADGES[(objectType || '').toLowerCase()] ?? ''
}

// Unknown or empty types stay with tables.
function objectSectionKey(objectType: string): ObjectSectionKey {
  if (isViewObjectType(objectType)) return 'views'
  return (objectType || '').toLowerCase() === 'synonym' ? 'synonyms' : 'tables'
}

function filteredRoutines(srv: ServerView, db: DatabaseRecord): RoutineRecord[] {
  const routines = props.catalogByDb[db.id]?.routines ?? []
  return sortSiblings('routine', routines.filter((rt) => {
    const node = buildRoutineNode(srv, db, rt)
    return matchesEntityFilters('routine', node.canonicalKey, node.label, rt.id)
  }))
}

function filteredColumns(srv: ServerView, db: DatabaseRecord, obj: DBObjectRecord): ColumnRecord[] {
  const cols = props.columnsByObj[obj.id] ?? []
  return cols.filter((col) => {
    const colNode = buildColumnNode(srv, db, obj, col.name)
    return matchesEntityFilters('column', colNode.canonicalKey, `${colNode.label} ${col.data_type || ''}`, colNode.canonicalKey)
  })
}

interface PrecomputedObjectRow {
  obj: DBObjectRecord
  node: LogbookNodeSelection
  selectKey: string
  displayName: string
  appSuffix: string
  sizeLabel: string
  sizeTooltip: string
  colAvgWidth: Record<string, number>
  marker: MarkerType | ''
  markerTitle: string
  hasNote: boolean
  depCount: number
  typeBadge: string
}

function columnSizeHint(col: ColumnRecord, row: PrecomputedObjectRow): ColumnSizeHint {
  return analyzeColumnSizing(col, {
    rowEstimate: row.obj.row_estimate,
    pgAvgWidth: row.colAvgWidth[col.name],
  })
}

function columnSizeBadgeLabel(hint: ColumnSizeHint): string {
  if (hint.pgAvgWidth) {
    const base = t('storage.pgAvgWidthHint', { bytes: hint.pgAvgWidth })
    if (hint.estimatedColumnMB != null && hint.estimatedColumnMB >= 0.1) {
      return `${base} · ${formatSizeMB(hint.estimatedColumnMB)}`
    }
    return base
  }
  if (hint.fixedBytes) {
    return t('storage.fixedBytesHint', { bytes: hint.fixedBytes })
  }
  return ''
}

function columnSizeBadgeTooltip(hint: ColumnSizeHint): string {
  if (hint.pgAvgWidth) {
    return t('storage.pgEstColSize', {
      bytes: hint.pgAvgWidth,
      size: formatSizeMB(hint.estimatedColumnMB) || '—',
    })
  }
  if (hint.fixedBytes) {
    return t('storage.fixedBytesTooltip', { bytes: hint.fixedBytes })
  }
  return ''
}

interface PrecomputedRoutineRow {
  rt: RoutineRecord
  node: LogbookNodeSelection
  selectKey: string
  displayName: string
  appSuffix: string
  marker: MarkerType | ''
  markerTitle: string
  hasNote: boolean
  depCount: number
  shortBadge: string
}

interface PrecomputedDbTree {
  sections: { key: ObjectSectionKey; items: PrecomputedObjectRow[] }[]
  routines: PrecomputedRoutineRow[]
  totalCount: number
}

// Memoized per expanded DB and independent of `selectedKey`, so clicking a node never re-filters 10k objects.
const dbTreeDataByDbId = computed<Record<string, PrecomputedDbTree>>(() => {
  const out: Record<string, PrecomputedDbTree> = {}
  for (const srv of props.servers) {
    const dbs = props.databasesByServer[srv.id] ?? []
    for (const db of dbs) {
      if (!props.expandedDbs[db.id]) continue
      const objs = filteredObjects(srv, db)
      const byKey: Record<ObjectSectionKey, PrecomputedObjectRow[]> = { tables: [], views: [], synonyms: [] }
      for (const obj of objs) {
        const node = buildObjectNode(srv, db, obj)
        const secKey = objectSectionKey(obj.object_type)
        const marker = nodeMarker('object', obj.id)
        const objStorage = parseObjectStorage(obj.metadata_json)
        byKey[secKey].push({
          obj,
          node,
          selectKey: `object|${node.canonicalKey}`,
          displayName: obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name,
          appSuffix: nodeCombinedAppSuffix('object', obj.id, annotationKeyObject(srv.id, db.name, obj.schema_name, obj.name)),
          sizeLabel: formatSizeMB(objectTotalSizeMB(obj)),
          sizeTooltip: objSizeTooltip(obj),
          colAvgWidth: objStorage?.col_avg_width ?? {},
          marker,
          markerTitle: marker ? t(`bookmarks.marker_${marker}`) : '',
          hasNote: hasNote('object', node.canonicalKey),
          depCount: depCount('object', node.canonicalKey),
          typeBadge: objectTypeBadge(obj.object_type),
        })
      }
      const sections = OBJECT_SECTION_KEYS.map((key) => ({ key, items: byKey[key] })).filter((s) => s.items.length > 0)
      const routines = filteredRoutines(srv, db).map((rt): PrecomputedRoutineRow => {
        const node = buildRoutineNode(srv, db, rt)
        const marker = nodeMarker('routine', rt.id)
        return {
          rt,
          node,
          selectKey: `routine|${node.canonicalKey}`,
          displayName: rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name,
          appSuffix: nodeCombinedAppSuffix('routine', rt.id, annotationKeyRoutine(srv.id, db.name, rt.schema_name, rt.name)),
          marker,
          markerTitle: marker ? t(`bookmarks.marker_${marker}`) : '',
          hasNote: hasNote('routine', node.canonicalKey),
          depCount: depCount('routine', node.canonicalKey),
          shortBadge: routineShortBadge(rt.routine_type),
        }
      })
      out[db.id] = { sections, routines, totalCount: objs.length + routines.length }
    }
  }
  return out
})

const filteredDbsByServerId = computed<Record<string, DatabaseRecord[]>>(() => {
  const out: Record<string, DatabaseRecord[]> = {}
  for (const srv of props.servers) {
    const dbs = props.databasesByServer[srv.id] ?? []
    const matched = dbs.filter((db) => {
      const node = buildDatabaseNode(srv, db)
      if (matchesEntityFilters('database', node.canonicalKey, node.label, db.id)) return true
      return filteredObjects(srv, db).length > 0 || filteredRoutines(srv, db).length > 0
    })
    if (sortMode.value === 'size') {
      out[srv.id] = [...matched].sort((a, b) => {
        const diff = (b.size_mb ?? 0) - (a.size_mb ?? 0)
        return diff !== 0 ? diff : a.name.localeCompare(b.name)
      })
    } else if (sortMode.value === 'idle') {
      out[srv.id] = [...matched].sort((a, b) =>
        compareActivityIdleFirst(dbActivity(a.id), dbActivity(b.id), a.name, b.name)
      )
    } else {
      out[srv.id] = sortSiblings('database', matched)
    }
  }
  return out
})

function filteredDbs(srv: ServerView): DatabaseRecord[] {
  return filteredDbsByServerId.value[srv.id] ?? []
}

const visibleServers = computed(() => {
  const matched = props.servers.filter((srv) => {
    const node = buildServerNode(srv)
    if (matchesEntityFilters('server', node.canonicalKey, node.label, srv.id)) return true
    return (filteredDbsByServerId.value[srv.id] ?? []).length > 0
  })
  if (sortMode.value === 'size') {
    return [...matched].sort((a, b) => {
      const diff = (b.total_size_mb ?? 0) - (a.total_size_mb ?? 0)
      return diff !== 0 ? diff : a.name.localeCompare(b.name)
    })
  }
  return sortSiblings('server', matched)
})

function routineShortBadge(routineType: string): string {
  const norm = routineType.trim().toLowerCase()
  if (norm.includes('trig')) return 'TRG'
  if (norm.includes('func')) return 'FN'
  return 'SP'
}
</script>

<template>
  <div class="flex flex-col gap-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm lg:h-full lg:min-h-0">
    <div class="flex shrink-0 flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('logbook.treeTitle') }}</h3>
      <label class="inline-flex items-center gap-1.5 text-[11px]">
        <span class="font-medium text-slate-600">{{ t('logbook.treeSortLabel') }}:</span>
        <select
          v-model="sortMode"
          data-testid="logbook-tree-sort"
          class="rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="marked">{{ t('logbook.treeSortMarked') }}</option>
          <option value="alpha">{{ t('logbook.treeSortAlpha') }}</option>
          <option value="size">{{ t('logbook.treeSortSize') }}</option>
          <option value="idle">{{ t('logbook.treeSortIdle') }}</option>
        </select>
      </label>
    </div>

    <template v-if="!hideLocalFilters">
      <input
        v-model="searchText"
        type="text"
        data-testid="logbook-tree-search"
        :placeholder="t('logbook.treeSearchPlaceholder')"
        :aria-label="t('logbook.treeSearchPlaceholder')"
        class="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
      />

      <div class="flex flex-wrap items-center gap-3 text-[11px] text-slate-700">
        <label class="inline-flex cursor-pointer items-center gap-1.5">
          <input
            v-model="withoutDescOnly"
            type="checkbox"
            data-testid="logbook-filter-no-desc"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('logbook.filterWithoutDesc') }}</span>
        </label>
        <label class="inline-flex cursor-pointer items-center gap-1.5">
          <input
            v-model="withDepsOnly"
            type="checkbox"
            data-testid="logbook-filter-with-deps"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('logbook.filterWithDeps') }}</span>
        </label>
        <label class="inline-flex items-center gap-1.5">
          <span class="font-medium text-slate-600">{{ t('logbook.filterMarkerLabel') }}:</span>
          <select
            v-model="markerFilter"
            data-testid="logbook-filter-marker"
            :aria-label="t('logbook.filterMarkerLabel')"
            class="rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] text-slate-700 focus:border-tejon-emerald focus:outline-none"
          >
            <option value="all">{{ t('logbook.filterMarkerAll') }}</option>
            <option value="any">{{ t('logbook.filterMarkerAny') }}</option>
            <option v-for="tier in MARKER_TYPES" :key="tier" :value="tier">
              {{ t(`bookmarks.marker_${tier}`) }}
            </option>
          </select>
        </label>
      </div>
    </template>

    <p v-if="loading && servers.length === 0" class="py-4 text-center text-slate-500">
      {{ t('logbook.loadingTree') }}
    </p>
    <p v-else-if="visibleServers.length === 0" class="rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-center text-slate-500">
      {{ t('logbook.emptyTree') }}
    </p>

    <div
      v-else
      data-testid="logbook-tree-scroll"
      class="max-h-[65vh] space-y-1 overflow-y-auto pr-1 lg:min-h-0 lg:max-h-none lg:flex-1"
    >
      <div v-for="srv in visibleServers" :key="srv.id" class="space-y-0.5">
        <div class="flex items-center gap-1">
          <button
            type="button"
            :data-testid="`logbook-toggle-srv-${srv.id}`"
            :aria-label="srv.name"
            :aria-expanded="Boolean(expandedServers[srv.id])"
            class="rounded p-1 text-slate-500 hover:bg-slate-100"
            @click="emit('toggle-server', srv.id)"
          >
            <ChevronDown v-if="expandedServers[srv.id]" class="h-3.5 w-3.5" />
            <ChevronRight v-else class="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            :data-testid="`logbook-node-server-${srv.id}`"
            class="flex flex-1 items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left transition"
            :class="selectedKey === `server|${srv.id}` ? 'bg-tejon-navy text-white' : 'hover:bg-slate-100 text-slate-800'"
            @click="emit('select', buildServerNode(srv))"
          >
            <span class="flex min-w-0 items-center gap-1.5 font-semibold">
              <Server class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
              <span class="truncate">
                {{ srv.name }}<span v-if="nodeCombinedAppSuffix('server', srv.id, annotationKeyServer(srv.id))" class="font-normal opacity-75">{{ ` (${nodeCombinedAppSuffix('server', srv.id, annotationKeyServer(srv.id))})` }}</span>
              </span>
            </span>
            <span class="flex shrink-0 items-center gap-1">
              <span
                v-if="formatSizeMB(srv.total_size_mb)"
                :data-testid="`logbook-tree-srv-size-${srv.id}`"
                :title="t('storage.serverTotalSizeTooltip')"
                class="rounded px-1 py-0 font-mono text-[9px] font-semibold"
                :class="
                  selectedKey === `server|${srv.id}`
                    ? 'bg-white/20 text-white'
                    : 'bg-emerald-50 text-tejon-emerald-dark ring-1 ring-emerald-200'
                "
              >
                {{ formatSizeMB(srv.total_size_mb) }}
              </span>
              <span
                v-else-if="(srv.unmeasured_db_count ?? 0) > 0"
                class="rounded bg-slate-100 px-1 py-0 text-[9px] text-slate-500"
              >
                {{ t('storage.notMeasured') }}
              </span>
              <span
                v-if="nodeMarker('server', srv.id)"
                class="h-2 w-2 rounded-full"
                :class="markerDotClass(nodeMarker('server', srv.id) as MarkerType)"
                :title="markerLabel('server', srv.id)"
              />
              <span
                v-if="hasNote('server', srv.id)"
                class="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold"
                :class="selectedKey === `server|${srv.id}` ? 'bg-white/20 text-white' : 'bg-emerald-50 text-tejon-emerald-dark'"
              >
                <FileText class="h-2.5 w-2.5" />
                {{ t('logbook.hasDescBadge') }}
              </span>
            </span>
          </button>
        </div>

        <div v-if="expandedServers[srv.id]" class="ml-4 space-y-0.5 border-l border-slate-200 pl-2">
          <div v-for="db in filteredDbs(srv)" :key="db.id" class="space-y-0.5">
            <div class="flex items-center gap-1">
              <button
                type="button"
                :data-testid="`logbook-toggle-db-${db.id}`"
                :aria-label="db.name"
                :aria-expanded="Boolean(expandedDbs[db.id])"
                class="rounded p-1 text-slate-500 hover:bg-slate-100"
                @click="emit('toggle-db', db.id)"
              >
                <ChevronDown v-if="expandedDbs[db.id]" class="h-3.5 w-3.5" />
                <ChevronRight v-else class="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                :data-testid="`logbook-node-database-${db.id}`"
                class="flex flex-1 items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                :class="
                  selectedKey === `database|${srv.id}/${db.name}`
                    ? 'bg-tejon-navy text-white'
                    : 'hover:bg-slate-100 text-slate-700'
                "
                @click="emit('select', buildDatabaseNode(srv, db))"
                @dblclick="emit('toggle-db', db.id)"
              >
                <span class="flex min-w-0 items-center gap-1.5 font-medium">
                  <Database class="h-3.5 w-3.5 shrink-0 text-sky-600" />
                  <span class="truncate">
                    {{ db.name }}<span v-if="nodeCombinedAppSuffix('database', db.id, annotationKeyDatabase(srv.id, db.name))" class="font-normal opacity-75">{{ ` (${nodeCombinedAppSuffix('database', db.id, annotationKeyDatabase(srv.id, db.name))})` }}</span>
                  </span>
                </span>
                <span class="flex shrink-0 items-center gap-1">
                  <span
                    v-if="formatSizeMB(db.size_mb)"
                    :data-testid="`logbook-tree-db-size-${db.id}`"
                    :title="dbSizeTooltip(db)"
                    class="rounded px-1 py-0 font-mono text-[9px] font-semibold"
                    :class="
                      selectedKey === `database|${srv.id}/${db.name}`
                        ? 'bg-white/20 text-white'
                        : 'bg-emerald-50 text-tejon-emerald-dark ring-1 ring-emerald-200'
                    "
                  >
                    {{ formatSizeMB(db.size_mb) }}
                  </span>
                  <span
                    v-else-if="!isDatabaseSizeMeasured(db.size_mb, db.metadata_json)"
                    :data-testid="`logbook-tree-db-size-unmeasured-${db.id}`"
                    class="rounded px-1 py-0 text-[9px] text-slate-500"
                    :class="selectedKey === `database|${srv.id}/${db.name}` ? 'bg-white/15 text-slate-200' : 'bg-slate-100'"
                  >
                    {{ t('storage.notMeasured') }}
                  </span>
                  <span
                    v-if="dbActivity(db.id)?.verdict === 'quiet'"
                    :data-testid="`logbook-tree-db-activity-${db.id}`"
                    :title="formatActivityTooltip(dbActivity(db.id), t, locale)"
                    class="rounded border px-1 py-0 text-[9px] font-bold"
                    :class="activityBadgeClass(dbActivity(db.id)!)"
                  >
                    {{ formatActivityShortLabel(dbActivity(db.id), t) }}
                  </span>
                  <span
                    v-if="nodeDbStatus(db.id)"
                    :data-testid="`logbook-tree-db-status-${db.id}`"
                    class="rounded border px-1 py-0 text-[9px] font-bold"
                    :class="dbStatusBadgeClass(nodeDbStatus(db.id) as DatabaseStatus)"
                  >
                    {{ t(`logbook.dbStatus_${nodeDbStatus(db.id) as DatabaseStatus}`) }}
                  </span>
                  <span
                    v-if="nodeMarker('database', db.id)"
                    class="h-2 w-2 rounded-full"
                    :class="markerDotClass(nodeMarker('database', db.id) as MarkerType)"
                    :title="markerLabel('database', db.id)"
                  />
                  <FileText v-if="hasNote('database', `${srv.id}/${db.name}`)" class="h-3 w-3 text-tejon-emerald" />
                  <span
                    v-if="depCount('database', `${srv.id}/${db.name}`) > 0"
                    class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                  >
                    <GitFork class="h-2.5 w-2.5" />
                    {{ depCount('database', `${srv.id}/${db.name}`) }}
                  </span>
                </span>
              </button>
            </div>

            <div v-if="expandedDbs[db.id]" class="ml-4 space-y-1.5 border-l border-slate-200 pl-2">
              <p v-if="loadingDbs[db.id] && !catalogByDb[db.id]" class="py-1 text-[11px] text-slate-500">
                {{ t('logbook.loadingDbCatalog') }}
              </p>
              <p
                v-else-if="(dbTreeDataByDbId[db.id]?.totalCount ?? 0) === 0"
                class="py-1 text-[11px] text-slate-500"
              >
                {{ t('logbook.emptyDbCatalog') }}
              </p>

              <template v-else>
                <div
                  v-for="section in dbTreeDataByDbId[db.id]?.sections ?? []"
                  :key="section.key"
                  :data-testid="`logbook-section-${section.key}-${db.id}`"
                  class="space-y-0.5 pt-0.5"
                >
                  <p
                    class="px-1 text-[10px] font-semibold uppercase tracking-wide text-slate-400"
                    :title="section.key === 'views' ? t('logbook.viewsSectionHint') : undefined"
                  >
                    {{ t(`logbook.objectsSection_${section.key}`, { count: section.items.length }) }}
                  </p>
                  <div
                    v-for="row in section.items.slice(0, getSectionLimit(`${db.id}:${section.key}`))"
                    :key="row.obj.id"
                    class="space-y-0.5"
                  >
                    <div class="flex items-center gap-1">
                      <button
                        type="button"
                        :data-testid="`logbook-toggle-obj-${row.obj.id}`"
                        :aria-label="row.obj.name"
                        :aria-expanded="Boolean(expandedObjs[row.obj.id])"
                        class="rounded p-1 text-slate-500 hover:bg-slate-100"
                        @click="emit('toggle-object', row.obj.id)"
                      >
                        <ChevronDown v-if="expandedObjs[row.obj.id]" class="h-3 w-3" />
                        <ChevronRight v-else class="h-3 w-3" />
                      </button>
                      <button
                        type="button"
                        :data-testid="`logbook-node-object-${row.obj.id}`"
                        class="flex flex-1 items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                        :class="
                          selectedKey === row.selectKey
                            ? 'bg-tejon-navy text-white'
                            : 'hover:bg-slate-100 text-slate-700'
                        "
                        @click="emit('select', row.node)"
                      >
                        <span class="flex min-w-0 items-center gap-1.5">
                          <Eye v-if="section.key === 'views'" class="h-3 w-3 shrink-0 text-teal-600" />
                          <Link2 v-else-if="section.key === 'synonyms'" class="h-3 w-3 shrink-0 text-slate-500" />
                          <Table2 v-else class="h-3 w-3 shrink-0 text-amber-600" />
                          <span
                            v-if="row.typeBadge"
                            :data-testid="`logbook-obj-badge-${row.obj.id}`"
                            class="shrink-0 rounded bg-teal-100 px-1 text-[9px] font-bold text-teal-900"
                            :title="t(`logbook.objectType_${row.obj.object_type.toLowerCase()}` as MessageKey)"
                          >
                            {{ row.typeBadge }}
                          </span>
                          <span class="truncate font-mono text-[11px]">
                            {{ row.displayName }}<span v-if="row.appSuffix" class="font-sans opacity-75">{{ ` (${row.appSuffix})` }}</span>
                          </span>
                        </span>
                        <span class="flex shrink-0 items-center gap-1">
                          <span
                            v-if="row.sizeLabel"
                            :data-testid="`logbook-tree-obj-size-${row.obj.id}`"
                            :title="row.sizeTooltip"
                            class="rounded px-1 py-0 font-mono text-[9px] font-semibold"
                            :class="
                              selectedKey === row.selectKey
                                ? 'bg-white/20 text-white'
                                : 'bg-emerald-50 text-tejon-emerald-dark ring-1 ring-emerald-200'
                            "
                          >
                            {{ row.sizeLabel }}
                          </span>
                          <span
                            v-if="row.marker"
                            class="rounded border px-1 py-0 text-[9px] font-bold"
                            :class="markerBadgeClass(row.marker)"
                          >
                            {{ row.markerTitle }}
                          </span>
                          <FileText v-if="row.hasNote" class="h-3 w-3 text-tejon-emerald" />
                          <span
                            v-if="row.depCount > 0"
                            class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                          >
                            <GitFork class="h-2.5 w-2.5" />
                            {{ row.depCount }}
                          </span>
                        </span>
                      </button>
                    </div>

                    <div v-if="expandedObjs[row.obj.id]" class="ml-4 space-y-0.5 border-l border-slate-200 pl-2">
                      <p v-if="loadingObjs[row.obj.id] && !columnsByObj[row.obj.id]" class="py-0.5 text-[10px] text-slate-500">
                        {{ t('logbook.loadingColumns') }}
                      </p>
                      <p v-else-if="filteredColumns(srv, db, row.obj).length === 0" class="py-0.5 text-[10px] text-slate-500">
                        {{ t('logbook.emptyColumns') }}
                      </p>
                      <button
                        v-for="col in filteredColumns(srv, db, row.obj)"
                        :key="col.id"
                        type="button"
                        :data-testid="`logbook-node-column-${col.id}`"
                        class="flex w-full items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                        :class="
                          selectedKey === `column|${buildColumnNode(srv, db, row.obj, col.name).canonicalKey}`
                            ? 'bg-tejon-navy text-white'
                            : 'hover:bg-slate-100 text-slate-600'
                        "
                        @click="emit('select', buildColumnNode(srv, db, row.obj, col.name))"
                      >
                        <span class="flex min-w-0 items-center gap-1.5">
                          <Columns3 class="h-3 w-3 shrink-0 text-slate-400" />
                          <span
                            v-if="col.is_pk"
                            class="shrink-0 rounded bg-amber-100 px-1 text-[9px] font-bold text-amber-800"
                          >PK</span>
                          <span class="truncate font-mono text-[11px]">{{ col.name }}</span>
                        </span>
                        <span class="flex shrink-0 items-center gap-1">
                          <span
                            v-if="columnSizeHint(col, row).category"
                            :data-testid="`logbook-col-heavy-${col.id}`"
                            :title="t('storage.heavyColTooltip')"
                            class="rounded border px-1 py-0 text-[9px] font-semibold"
                            :class="columnWeightBadgeClass(columnSizeHint(col, row).category!)"
                          >
                            {{ t(columnWeightLabelKey(columnSizeHint(col, row).category!)) }}
                          </span>
                          <span
                            v-if="columnSizeBadgeLabel(columnSizeHint(col, row))"
                            :data-testid="`logbook-col-size-${col.id}`"
                            :title="columnSizeBadgeTooltip(columnSizeHint(col, row))"
                            class="rounded px-1 py-0 font-mono text-[9px]"
                            :class="
                              selectedKey === `column|${buildColumnNode(srv, db, row.obj, col.name).canonicalKey}`
                                ? 'bg-white/20 text-slate-100'
                                : columnSizeHint(col, row).pgAvgWidth
                                  ? 'bg-emerald-50 font-semibold text-tejon-emerald-dark'
                                  : 'bg-slate-100 text-slate-500'
                            "
                          >
                            {{ columnSizeBadgeLabel(columnSizeHint(col, row)) }}
                          </span>
                          <span
                            v-if="col.data_type"
                            :data-testid="`logbook-col-type-${col.id}`"
                            class="rounded px-1 py-0.2 font-mono text-[10px]"
                            :class="
                              selectedKey === `column|${buildColumnNode(srv, db, row.obj, col.name).canonicalKey}`
                                ? 'bg-white/15 text-slate-100'
                                : 'bg-slate-100 text-slate-600'
                            "
                            :title="`${col.data_type} (${col.is_nullable ? 'NULL' : 'NOT NULL'})`"
                          >{{ col.data_type }}</span>
                          <span
                            v-if="nodeMarker('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey)"
                            class="h-2 w-2 rounded-full"
                            :class="markerDotClass(nodeMarker('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey) as MarkerType)"
                            :title="markerLabel('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey)"
                          />
                          <FileText v-if="hasNote('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey)" class="h-3 w-3 text-tejon-emerald" />
                          <span
                            v-if="depCount('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey) > 0"
                            class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                          >
                            {{ depCount('column', buildColumnNode(srv, db, row.obj, col.name).canonicalKey) }}
                          </span>
                        </span>
                      </button>
                    </div>
                  </div>
                  <ExplorerShowMoreButton
                    v-if="section.items.length > getSectionLimit(`${db.id}:${section.key}`)"
                    :shown="getSectionLimit(`${db.id}:${section.key}`)"
                    :total="section.items.length"
                    :test-id="`logbook-more-${section.key}-${db.id}`"
                    @more="showMoreInSection(`${db.id}:${section.key}`)"
                  />
                </div>

                <div v-if="(dbTreeDataByDbId[db.id]?.routines.length ?? 0) > 0" class="space-y-0.5 pt-1">
                  <p class="px-1 text-[10px] font-semibold uppercase tracking-wide text-slate-400">
                    {{ t('logbook.routinesSection', { count: dbTreeDataByDbId[db.id]?.routines.length ?? 0 }) }}
                  </p>
                  <button
                    v-for="row in (dbTreeDataByDbId[db.id]?.routines ?? []).slice(0, getSectionLimit(`${db.id}:routines`))"
                    :key="row.rt.id"
                    type="button"
                    :data-testid="`logbook-node-routine-${row.rt.id}`"
                    class="flex w-full items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                    :class="
                      selectedKey === row.selectKey
                        ? 'bg-tejon-navy text-white'
                        : 'hover:bg-slate-100 text-slate-700'
                    "
                    @click="emit('select', row.node)"
                  >
                    <span class="flex min-w-0 items-center gap-1.5">
                      <FileCode2 class="h-3 w-3 shrink-0 text-indigo-500" />
                      <span class="rounded bg-indigo-100 px-1 text-[9px] font-bold text-indigo-900">
                        {{ row.shortBadge }}
                      </span>
                      <span class="truncate font-mono text-[11px]">
                        {{ row.displayName }}<span v-if="row.appSuffix" class="font-sans opacity-75">{{ ` (${row.appSuffix})` }}</span>
                      </span>
                    </span>
                    <span class="flex shrink-0 items-center gap-1">
                      <span
                        v-if="row.marker"
                        class="rounded border px-1 py-0 text-[9px] font-bold"
                        :class="markerBadgeClass(row.marker)"
                      >
                        {{ row.markerTitle }}
                      </span>
                      <FileText v-if="row.hasNote" class="h-3 w-3 text-tejon-emerald" />
                      <span
                        v-if="row.depCount > 0"
                        class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                      >
                        <GitFork class="h-2.5 w-2.5" />
                        {{ row.depCount }}
                      </span>
                    </span>
                  </button>
                  <ExplorerShowMoreButton
                    v-if="(dbTreeDataByDbId[db.id]?.routines.length ?? 0) > getSectionLimit(`${db.id}:routines`)"
                    :shown="getSectionLimit(`${db.id}:routines`)"
                    :total="dbTreeDataByDbId[db.id]?.routines.length ?? 0"
                    :test-id="`logbook-more-routines-${db.id}`"
                    @more="showMoreInSection(`${db.id}:routines`)"
                  />
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
