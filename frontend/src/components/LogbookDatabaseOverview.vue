<script setup lang="ts">
import {
  AppWindow,
  BookOpen,
  Columns3,
  Database,
  FileCode2,
  FolderTree,
  GitFork,
  History,
  Lock,
  Pencil,
  Sparkles,
  Star,
  Table2,
} from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import type {
  AssetApplicationLink,
  CatalogBookmarkRecord,
  LogbookDatabaseDetail,
  LogbookDatabaseSummary,
  LogbookDocumentedColumnItem,
  LogbookDocumentedObjectItem,
  LogbookDocumentedRoutineItem,
  LogbookOverview,
  SavedQueryRecord,
} from '../types/api'
import { appCriticalityPillClass, assetLinkLookupKey, indexAppLinksByAsset } from '../utils/assetAppLinks'
import { formatLocalDateTime } from '../utils/dateFormat'
import {
  activityBadgeClass,
  compareActivityIdleFirst,
  formatActivityShortLabel,
  formatActivityTooltip,
} from '../utils/dbActivity'
import {
  DATABASE_STATUSES,
  dbStatusBadgeClass,
  extractDatabaseStatus,
  isDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import { MARKER_TYPES, markerBadgeClass, type MarkerType } from '../utils/markers'
import { formatSizeMB } from '../utils/storageSizing'

const props = withDefaults(
  defineProps<{
    overview: LogbookOverview | null
    serverId?: string
    loading?: boolean
    selectedKey?: string
    bookmarks?: CatalogBookmarkRecord[]
    assetAppLinks?: AssetApplicationLink[]
  }>(),
  {
    serverId: '',
    loading: false,
    selectedKey: '',
    bookmarks: () => [],
    assetAppLinks: () => [],
  }
)

const emit = defineEmits<{
  (e: 'select-database', databaseId: string): void
  (e: 'select-database-node', db: LogbookDatabaseDetail): void
  (e: 'explore-in-tree', databaseId: string): void
  (e: 'view-undocumented', payload: { databaseId: string; kinds: string[]; docStatus: string }): void
  (e: 'select-object', obj: LogbookDocumentedObjectItem, db: LogbookDatabaseDetail): void
  (e: 'select-column', col: LogbookDocumentedColumnItem, obj: LogbookDocumentedObjectItem, db: LogbookDatabaseDetail): void
  (e: 'select-routine', rt: LogbookDocumentedRoutineItem, db: LogbookDatabaseDetail): void
  (e: 'select-saved-query', sq: SavedQueryRecord): void
  (e: 'navigate-key', payload: { kind: string; key: string }): void
}>()

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const appStore = useAppStore()

const dbQuickFilter = ref('')
const dbStatusFilter = ref<'all' | 'unclassified' | DatabaseStatus>('all')
const dbSortMode = ref<'default' | 'idle' | 'size'>('default')

const appLinksByAsset = computed(() => indexAppLinksByAsset(props.assetAppLinks ?? []))

function dbLinkedApps(canonicalKey: string): AssetApplicationLink[] {
  if (!canonicalKey) return []
  return appLinksByAsset.value.get(assetLinkLookupKey('database', canonicalKey)) ?? []
}

const activeDbLinkedApps = computed(() => (activeDb.value ? dbLinkedApps(activeDb.value.canonical_key) : []))

const bookmarkStatusByDbId = computed(() => {
  const map = new Map<string, DatabaseStatus>()
  for (const bm of props.bookmarks ?? []) {
    if (bm.target_kind.toLowerCase() !== 'database') continue
    const st = extractDatabaseStatus(bm.tags)
    if (st) map.set(bm.target_id.toLowerCase(), st)
  }
  return map
})

function resolveDbStatus(dbId: string, serverStatus?: string): DatabaseStatus | '' {
  const fromBookmark = bookmarkStatusByDbId.value.get(dbId.toLowerCase())
  if (fromBookmark) return fromBookmark
  if (isDatabaseStatus(serverStatus)) return serverStatus
  return ''
}

function dbStatusLabel(status: DatabaseStatus): string {
  return t(`logbook.dbStatus_${status}`)
}

const filteredDatabases = computed<LogbookDatabaseSummary[]>(() => {
  const dbs = props.overview?.databases ?? []
  if (!props.serverId) return dbs
  return dbs.filter((db) => db.server_id === props.serverId)
})

const visibleDatabases = computed<LogbookDatabaseSummary[]>(() => {
  const needle = dbQuickFilter.value.trim().toLowerCase()
  const statusFilter = dbStatusFilter.value
  const list = filteredDatabases.value.filter((db) => {
    if (needle) {
      const hay = `${db.database_name} ${db.server_name}`.toLowerCase()
      if (!hay.includes(needle)) return false
    }
    if (statusFilter !== 'all') {
      const st = resolveDbStatus(db.database_id, db.db_status)
      if (statusFilter === 'unclassified') {
        if (st) return false
      } else if (st !== statusFilter) {
        return false
      }
    }
    return true
  })
  if (dbSortMode.value === 'idle') {
    return [...list].sort((a, b) =>
      compareActivityIdleFirst(a.activity, b.activity, a.database_name, b.database_name)
    )
  }
  if (dbSortMode.value === 'size') {
    return [...list].sort((a, b) => {
      const diff = (b.size_mb ?? 0) - (a.size_mb ?? 0)
      return diff !== 0 ? diff : a.database_name.localeCompare(b.database_name)
    })
  }
  return list
})

const activeDbStatus = computed<DatabaseStatus | ''>(() => {
  const db = activeDb.value
  if (!db) return ''
  return resolveDbStatus(db.database_id, db.db_status)
})

const activeDb = computed<LogbookDatabaseDetail | null>(() => {
  const db = props.overview?.active_database ?? null
  if (!db) return null
  if (props.serverId && db.server_id !== props.serverId) return null
  return db
})

const undocumentedCount = computed(() => {
  const db = activeDb.value
  if (!db) return 0
  return Math.max(0, (db.undocumented_object_count ?? 0) + (db.undocumented_routine_count ?? 0))
})

const hasEmptyKnowledge = computed(() => {
  const db = activeDb.value
  if (!db) return false
  return db.documented_objects.length === 0 && db.documented_routines.length === 0
})

function coverageStats(db: LogbookDatabaseSummary): { documented: number; total: number; percent: number } {
  const documented = (db.documented_objects ?? 0) + (db.documented_routines ?? 0)
  const total = (db.object_count ?? 0) + (db.routine_count ?? 0)
  const percent = total > 0 ? Math.min(100, Math.round((documented / total) * 100)) : 0
  return { documented, total, percent }
}

function markerLabel(marker: string): string {
  const clean = marker.trim().toLowerCase()
  if (MARKER_TYPES.includes(clean as MarkerType)) {
    return t(`bookmarks.marker_${clean as MarkerType}`)
  }
  return marker
}

function isSelected(kind: string, canonicalKey: string): boolean {
  if (!props.selectedKey) return false
  return props.selectedKey.toLowerCase() === `${kind}|${canonicalKey}`.toLowerCase()
}

function formatDbStorageTooltip(sizeMB?: number, st?: { data_mb?: number; index_mb?: number; log_mb?: number; data_free_mb?: number } | null): string {
  const parts: string[] = []
  if (formatSizeMB(sizeMB)) parts.push(`${t('storage.total')}: ${formatSizeMB(sizeMB)}`)
  if (st?.data_mb) parts.push(`${t('storage.data')}: ${formatSizeMB(st.data_mb)}`)
  if (st?.index_mb) parts.push(`${t('storage.indexes')}: ${formatSizeMB(st.index_mb)}`)
  if (st?.log_mb) parts.push(`${t('storage.log')}: ${formatSizeMB(st.log_mb)}`)
  if (st?.data_free_mb) parts.push(`${t('storage.free')}: ${formatSizeMB(st.data_free_mb)}`)
  return parts.join(' · ')
}

const maxTopObjectMB = computed(() => {
  const items = activeDb.value?.top_objects_by_size ?? []
  return items.reduce((m, it) => (it.total_mb > m ? it.total_mb : m), 0)
})

function routineBadge(routineType: string): string {
  const norm = routineType.trim().toLowerCase()
  if (norm.includes('trig')) return 'TRG'
  if (norm.includes('func')) return 'FN'
  return 'SP'
}
</script>

<template>
  <div class="flex flex-col gap-3 text-xs lg:h-full lg:min-h-0">
    <p
      v-if="loading && (!overview || overview.databases.length === 0)"
      class="rounded-xl border border-slate-200 bg-white p-6 text-center text-slate-500 shadow-sm"
    >
      {{ t('logbook.overviewLoading') }}
    </p>

    <p
      v-else-if="!overview || filteredDatabases.length === 0"
      data-testid="overview-empty-workspace"
      class="rounded-xl border border-dashed border-slate-300 bg-white p-6 text-center text-slate-500"
    >
      {{ t('logbook.overviewEmptyWorkspace') }}
    </p>

    <template v-else>
      <section class="shrink-0 space-y-2 rounded-xl border border-slate-200 bg-white p-3.5 shadow-sm">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-xs font-bold uppercase tracking-wide text-slate-600">
            {{ t('logbook.overviewDbsTitle', { count: filteredDatabases.length }) }}
          </h3>
          <div class="flex flex-1 flex-wrap items-center justify-end gap-1.5 sm:flex-none">
            <input
              v-model="dbQuickFilter"
              type="text"
              data-testid="overview-db-quick-filter"
              :placeholder="t('logbook.overviewDbQuickFilterPlaceholder')"
              :aria-label="t('logbook.overviewDbQuickFilterPlaceholder')"
              class="w-40 rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] text-slate-700 placeholder:text-slate-400 focus:border-tejon-emerald focus:outline-none sm:w-44"
            />
            <select
              v-model="dbStatusFilter"
              data-testid="overview-db-status-filter"
              :aria-label="t('logbook.overviewDbStatusFilterAria')"
              class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] text-slate-700 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="all">{{ t('logbook.overviewDbStatusAll') }}</option>
              <option value="unclassified">{{ t('logbook.overviewDbStatusUnclassified') }}</option>
              <option v-for="st in DATABASE_STATUSES" :key="st" :value="st">
                {{ dbStatusLabel(st) }}
              </option>
            </select>
            <select
              v-model="dbSortMode"
              data-testid="overview-db-sort"
              :aria-label="t('logbook.overviewDbSortAria')"
              class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] text-slate-700 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="default">{{ t('logbook.overviewDbSortDefault') }}</option>
              <option value="idle">{{ t('logbook.overviewDbSortIdle') }}</option>
              <option value="size">{{ t('logbook.overviewDbSortSize') }}</option>
            </select>
          </div>
        </div>

        <p
          v-if="visibleDatabases.length === 0"
          data-testid="overview-db-filtered-empty"
          class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-3 text-center text-[11px] text-slate-500"
        >
          {{ t('logbook.overviewFilteredEmpty') }}
        </p>

        <div
          v-else
          data-testid="overview-db-list-scroll"
          class="grid max-h-44 grid-cols-1 gap-2 overflow-y-auto pr-1 sm:grid-cols-2 lg:max-h-52"
        >
          <button
            v-for="db in visibleDatabases"
            :key="db.database_id"
            type="button"
            :data-testid="`overview-db-card-${db.database_id}`"
            class="space-y-1.5 rounded-lg border p-2.5 text-left transition"
            :class="
              activeDb?.database_id === db.database_id
                ? 'border-tejon-navy bg-slate-50 ring-1 ring-tejon-navy'
                : resolveDbStatus(db.database_id, db.db_status) === 'decommissioned' ||
                    resolveDbStatus(db.database_id, db.db_status) === 'unused'
                  ? 'border-slate-200 bg-slate-50/70 opacity-85 hover:border-tejon-emerald hover:opacity-100'
                  : 'border-slate-200 bg-white hover:border-tejon-emerald hover:bg-emerald-50/20'
            "
            @click="emit('select-database', db.database_id)"
          >
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="flex items-center gap-1.5">
                  <Database class="h-3.5 w-3.5 shrink-0 text-sky-600" aria-hidden="true" />
                  <span class="truncate font-bold text-tejon-navy">{{ db.database_name }}</span>
                </div>
                <p class="truncate text-[11px] text-slate-500">
                  {{ db.server_name }}
                  <span v-if="db.server_engine" class="uppercase">· {{ db.server_engine }}</span>
                </p>
              </div>
              <div class="flex shrink-0 flex-wrap items-center justify-end gap-1">
                <span
                  v-for="appLink in dbLinkedApps(db.canonical_key).slice(0, 2)"
                  :key="appLink.application_id"
                  :data-testid="`overview-db-app-badge-${db.database_id}-${appLink.application_id}`"
                  class="inline-flex items-center gap-0.5 rounded border px-1.5 py-0.5 text-[9px] font-bold"
                  :class="appCriticalityPillClass(appLink.criticality)"
                >
                  <AppWindow class="h-2.5 w-2.5" aria-hidden="true" />
                  {{ appLink.application_name }}
                </span>
                <span
                  v-if="dbLinkedApps(db.canonical_key).length > 2"
                  :data-testid="`overview-db-apps-overflow-${db.database_id}`"
                  :title="dbLinkedApps(db.canonical_key).map((a) => a.application_name).join(', ')"
                  class="rounded border border-slate-300 bg-slate-100 px-1.5 py-0.5 text-[9px] font-bold text-slate-700"
                >
                  +{{ dbLinkedApps(db.canonical_key).length - 2 }}
                </span>
                <span
                  v-if="formatSizeMB(db.size_mb)"
                  :data-testid="`overview-db-size-badge-${db.database_id}`"
                  :title="formatDbStorageTooltip(db.size_mb, db.storage)"
                  class="rounded border border-emerald-200 bg-emerald-50 px-1.5 py-0.5 font-mono text-[9px] font-bold text-tejon-emerald-dark"
                >
                  {{ formatSizeMB(db.size_mb) }}
                </span>
                <span
                  v-else-if="db.size_measured === false"
                  :data-testid="`overview-db-size-unmeasured-${db.database_id}`"
                  class="rounded border border-slate-200 bg-slate-100 px-1.5 py-0.5 text-[9px] text-slate-500"
                >
                  {{ t('storage.notMeasured') }}
                </span>
                <span
                  v-if="db.database_state === 'NOT_VISIBLE_IN_LAST_SCAN'"
                  :data-testid="`overview-db-not-visible-badge-${db.database_id}`"
                  class="rounded border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-[9px] font-bold text-amber-900"
                >
                  {{ t('logbook.dbNotVisibleBadge') }}
                </span>
                <span
                  v-if="resolveDbStatus(db.database_id, db.db_status)"
                  :data-testid="`overview-db-status-badge-${db.database_id}`"
                  class="rounded border px-1.5 py-0.5 text-[9px] font-bold"
                  :class="dbStatusBadgeClass(resolveDbStatus(db.database_id, db.db_status) as DatabaseStatus)"
                >
                  {{ dbStatusLabel(resolveDbStatus(db.database_id, db.db_status) as DatabaseStatus) }}
                </span>
                <span
                  v-if="db.activity && formatActivityShortLabel(db.activity, t, locale)"
                  :data-testid="`overview-db-activity-badge-${db.database_id}`"
                  :title="formatActivityTooltip(db.activity, t, locale)"
                  class="rounded border px-1.5 py-0.5 text-[9px] font-bold"
                  :class="activityBadgeClass(db.activity)"
                >
                  {{ formatActivityShortLabel(db.activity, t) }}
                </span>
                <span
                  v-if="db.marker"
                  class="rounded border px-1.5 py-0.5 text-[9px] font-bold"
                  :class="markerBadgeClass((db.marker as MarkerType) || 'review')"
                >
                  {{ markerLabel(db.marker) }}
                </span>
              </div>
            </div>

            <div class="space-y-1">
              <div class="flex items-center justify-between text-[10px] text-slate-600">
                <span>
                  {{
                    t('logbook.overviewCoverageSummary', {
                      documented: coverageStats(db).documented,
                      total: coverageStats(db).total,
                    })
                  }}
                </span>
                <span class="font-semibold">{{ coverageStats(db).percent }}%</span>
              </div>
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
                <div
                  class="h-full rounded-full bg-tejon-emerald transition-all"
                  :style="{ width: `${coverageStats(db).percent}%` }"
                />
              </div>
            </div>

            <div
              v-if="db.documented_objects + db.documented_columns + db.documented_routines + db.outgoing_dep_count + db.incoming_dep_count + db.saved_query_count > 0"
              class="flex flex-wrap gap-1.5 text-[10px] text-slate-600"
            >
              <span class="rounded bg-slate-100 px-1.5 py-0.5">
                {{ t('logbook.overviewTablesMetric', { count: db.documented_objects }) }}
              </span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5">
                {{ t('logbook.overviewColsMetric', { count: db.documented_columns }) }}
              </span>
              <span v-if="db.documented_routines > 0" class="rounded bg-slate-100 px-1.5 py-0.5">
                {{ t('logbook.overviewRoutinesMetric', { count: db.documented_routines }) }}
              </span>
              <span
                v-if="db.outgoing_dep_count + db.incoming_dep_count > 0"
                class="rounded bg-indigo-50 px-1.5 py-0.5 text-indigo-800"
              >
                {{ t('logbook.overviewDepsMetric', { count: db.outgoing_dep_count + db.incoming_dep_count }) }}
              </span>
              <span v-if="db.saved_query_count > 0" class="rounded bg-emerald-50 px-1.5 py-0.5 text-tejon-emerald-dark">
                {{ t('logbook.overviewQueriesMetric', { count: db.saved_query_count }) }}
              </span>
            </div>
          </button>
        </div>
      </section>

      <section
        v-if="activeDb"
        data-testid="overview-active-database-sheet"
        class="flex flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:min-h-0 lg:flex-1"
      >
        <div class="flex shrink-0 flex-wrap items-start justify-between gap-2 border-b border-slate-100 p-4 pb-3">
          <div class="space-y-0.5">
            <div class="flex flex-wrap items-center gap-2">
              <Database class="h-4 w-4 text-sky-600" aria-hidden="true" />
              <h3 class="text-sm font-bold text-tejon-navy">
                {{ activeDb.server_name }} / {{ activeDb.database_name }}
              </h3>
              <span
                v-if="formatSizeMB(activeDb.size_mb)"
                data-testid="overview-active-db-size-badge"
                :title="formatDbStorageTooltip(activeDb.size_mb, activeDb.storage)"
                class="rounded border border-emerald-200 bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-bold text-tejon-emerald-dark"
              >
                {{ formatSizeMB(activeDb.size_mb) }}
              </span>
              <span
                v-if="activeDbStatus"
                data-testid="overview-active-db-status-badge"
                class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                :class="dbStatusBadgeClass(activeDbStatus)"
              >
                {{ dbStatusLabel(activeDbStatus) }}
              </span>
              <span
                v-if="activeDb.marker"
                class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                :class="markerBadgeClass((activeDb.marker as MarkerType) || 'review')"
              >
                {{ markerLabel(activeDb.marker) }}
              </span>
              <button
                v-for="appLink in activeDbLinkedApps"
                :key="appLink.application_id"
                type="button"
                :data-testid="`overview-active-db-app-badge-${appLink.application_id}`"
                :title="t('logbook.openAppTitle', { name: appLink.application_name })"
                class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10px] font-semibold transition"
                :class="appCriticalityPillClass(appLink.criticality)"
                @click="appStore.openApplication(appLink.application_id)"
              >
                <AppWindow class="h-3 w-3" aria-hidden="true" />
                {{ appLink.application_name }}
              </button>
            </div>
            <p class="break-all font-mono text-[11px] text-slate-500">{{ activeDb.canonical_key }}</p>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              v-if="undocumentedCount > 0"
              type="button"
              data-testid="overview-view-undocumented-btn"
              class="rounded-lg border border-amber-300 bg-amber-50 px-2.5 py-1 text-[11px] font-semibold text-amber-950 hover:bg-amber-100"
              @click="
                emit('view-undocumented', {
                  databaseId: activeDb.database_id,
                  kinds: ['object', 'routine'],
                  docStatus: 'undocumented',
                })
              "
            >
              {{ t('logbook.overviewViewUndocumentedBtn', { count: undocumentedCount }) }}
            </button>
            <button
              type="button"
              data-testid="overview-capture-baseline-btn"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
              @click="
                appStore.openBaselineCapture({
                  serverId: activeDb.server_id,
                  databaseId: activeDb.database_id,
                  databaseName: activeDb.database_name,
                })
              "
            >
              <History class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
              {{ t('history.quickCaptureBtn') }}
            </button>
            <button
              type="button"
              data-testid="overview-edit-db-btn"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
              @click="emit('select-database-node', activeDb)"
            >
              <Pencil class="h-3 w-3" aria-hidden="true" />
              {{ t('logbook.overviewEditDbNoteBtn') }}
            </button>
          </div>
        </div>

        <div
          data-testid="overview-sheet-scroll"
          class="space-y-4 overflow-y-auto p-4 pt-3 lg:min-h-0 lg:flex-1"
        >
        <div
          v-if="activeDb.activity && (activeDb.activity.verdict !== 'unknown' || activeDb.activity.inbound_refs > 0)"
          data-testid="overview-active-db-activity-strip"
          class="flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-lg border border-slate-200 bg-slate-50/80 px-2.5 py-1.5 text-[11px] text-slate-700"
        >
          <span
            v-if="formatActivityShortLabel(activeDb.activity, t)"
            class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
            :class="activityBadgeClass(activeDb.activity)"
          >
            {{ formatActivityShortLabel(activeDb.activity, t) }}
          </span>
          <span v-if="activeDb.activity.last_activity_at">
            {{
              activeDb.activity.activity_source === 'delta'
                ? t('activity.verdict.lastUseDelta', { at: fmtDate(activeDb.activity.last_activity_at) })
                : t('activity.verdict.lastUseAt', { at: fmtDate(activeDb.activity.last_activity_at) })
            }}
          </span>
          <span v-if="activeDb.activity.observation_since" class="text-slate-500">
            {{ t('activity.verdict.observedSince', { since: fmtDate(activeDb.activity.observation_since) }) }}
          </span>
          <span v-if="activeDb.activity.restarted_after_last_use" class="text-amber-800">
            ↺ {{ t('activity.verdict.restartedCaveat') }}
          </span>
          <span
            v-if="activeDb.activity.inbound_refs > 0"
            class="rounded border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
          >
            {{ t('activity.verdict.inboundRefsWarn', { count: activeDb.activity.inbound_refs }) }}
          </span>
        </div>

        <div class="space-y-2">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
            {{ t('logbook.overviewPurposeTitle') }}
          </h4>
          <p v-if="activeDb.human_note" class="whitespace-pre-wrap leading-relaxed text-slate-800">
            {{ activeDb.human_note }}
          </p>
          <p v-else class="italic text-slate-500">
            {{ t('logbook.overviewNoDbNote') }}
          </p>
          <div v-if="activeDb.ai_drafts?.length" class="space-y-1.5">
            <div
              v-for="draft in activeDb.ai_drafts"
              :key="draft.id"
              class="rounded-lg border border-amber-200 bg-amber-50/80 px-2.5 py-1.5 text-[11px] text-amber-950"
            >
              <span class="mr-1.5 font-bold">{{ t('explorer.aiDraftBadge') }}</span>
              <span>{{ draft.notes }}</span>
            </div>
          </div>
        </div>

        <div
          v-if="activeDb.top_objects_by_size && activeDb.top_objects_by_size.length > 0"
          data-testid="overview-heaviest-tables"
          class="space-y-2 border-t border-slate-100 pt-3"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
              {{ t('storage.heaviestTables') }} ({{ activeDb.top_objects_by_size.length }})
            </h4>
            <span class="text-[10px] text-slate-400">{{ t('storage.readOnlyMetaHint') }}</span>
          </div>
          <div class="space-y-1.5">
            <div
              v-for="item in activeDb.top_objects_by_size.slice(0, 10)"
              :key="item.object_id"
              class="rounded-lg border border-slate-100 bg-slate-50/70 px-2.5 py-1.5"
            >
              <div class="flex items-center justify-between gap-2 text-[11px]">
                <span class="truncate font-mono font-semibold text-tejon-navy">
                  {{ item.schema_name ? `${item.schema_name}.${item.object_name}` : item.object_name }}
                </span>
                <span class="shrink-0 font-mono font-semibold text-tejon-emerald-dark">
                  {{ formatSizeMB(item.total_mb) }}
                </span>
              </div>
              <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-slate-200">
                <div
                  class="h-full rounded-full bg-tejon-emerald"
                  :style="{ width: `${maxTopObjectMB > 0 ? Math.max(2, Math.round((item.total_mb / maxTopObjectMB) * 100)) : 0}%` }"
                />
              </div>
              <div class="mt-1 flex flex-wrap gap-x-3 text-[10px] text-slate-500">
                <span v-if="item.data_mb">{{ t('storage.data') }}: {{ formatSizeMB(item.data_mb) }}</span>
                <span v-if="item.index_mb">{{ t('storage.indexes') }}: {{ formatSizeMB(item.index_mb) }}</span>
                <span v-if="item.lob_mb">{{ t('storage.lob') }}: {{ formatSizeMB(item.lob_mb) }}</span>
                <span v-if="item.row_estimate > 0">{{ t('explorer.rowsEstimate', { count: item.row_estimate }) }}</span>
              </div>
            </div>
          </div>
        </div>

        <div
          v-if="activeDb.database_dependencies.length > 0 || activeDb.incoming_dependencies.length > 0"
          class="grid grid-cols-1 gap-3 border-t border-slate-100 pt-3 md:grid-cols-2"
        >
          <div v-if="activeDb.database_dependencies.length > 0" class="space-y-1.5">
            <h4 class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-500">
              <GitFork class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
              {{ t('logbook.overviewDbDepsTitle', { count: activeDb.database_dependencies.length }) }}
            </h4>
            <div class="space-y-1.5">
              <div
                v-for="dep in activeDb.database_dependencies"
                :key="dep.id"
                class="rounded-lg border border-slate-200 bg-slate-50 p-2"
              >
                <div class="flex flex-wrap items-center gap-1.5">
                  <span
                    v-if="dep.is_external"
                    class="rounded bg-amber-100 px-1.5 py-0.5 text-[9px] font-bold uppercase text-amber-900"
                  >
                    {{ t('logbook.incomingDepExternalBadge') }}
                  </span>
                  <span v-else class="rounded bg-indigo-100 px-1.5 py-0.5 text-[9px] font-bold uppercase text-indigo-900">
                    {{ dep.target_kind }}
                  </span>
                  <span v-if="dep.is_external" class="font-semibold text-tejon-navy">
                    {{ dep.target_label || dep.target_key }}
                  </span>
                  <button
                    v-else
                    type="button"
                    class="font-semibold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                    @click="emit('navigate-key', { kind: dep.target_kind, key: dep.target_key })"
                  >
                    {{ dep.target_label || dep.target_key }}
                  </button>
                </div>
                <p v-if="dep.notes" class="mt-0.5 text-[11px] text-slate-600">{{ dep.notes }}</p>
              </div>
            </div>
          </div>

          <div v-if="activeDb.incoming_dependencies.length > 0" class="space-y-1.5">
            <h4 class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-500">
              <GitFork class="h-3.5 w-3.5 text-purple-600" aria-hidden="true" />
              {{ t('logbook.overviewDbIncomingTitle', { count: activeDb.incoming_dependencies.length }) }}
            </h4>
            <div class="space-y-1.5">
              <div
                v-for="dep in activeDb.incoming_dependencies"
                :key="dep.id"
                class="rounded-lg border border-slate-200 bg-slate-50 p-2"
              >
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="rounded bg-purple-100 px-1.5 py-0.5 text-[9px] font-bold uppercase text-purple-900">
                    {{ dep.source_kind }}
                  </span>
                  <span v-if="dep.source_kind.toLowerCase() === 'external'" class="font-semibold text-tejon-navy">
                    {{ dep.source_label || dep.source_key }}
                  </span>
                  <button
                    v-else
                    type="button"
                    class="font-semibold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                    @click="emit('navigate-key', { kind: dep.source_kind, key: dep.source_key })"
                  >
                    {{ dep.source_label || dep.source_key }}
                  </button>
                </div>
                <p v-if="dep.notes" class="mt-0.5 text-[11px] text-slate-600">{{ dep.notes }}</p>
              </div>
            </div>
          </div>
        </div>

        <div
          v-if="hasEmptyKnowledge"
          data-testid="overview-empty-knowledge"
          class="space-y-3 rounded-xl border border-dashed border-slate-300 bg-slate-50/70 p-5 text-center"
        >
          <BookOpen class="mx-auto h-6 w-6 text-slate-400" aria-hidden="true" />
          <div class="space-y-1">
            <p class="font-bold text-tejon-navy">{{ t('logbook.overviewEmptyKnowledgeTitle') }}</p>
            <p class="text-[11px] text-slate-500">{{ t('logbook.overviewEmptyKnowledgeHint') }}</p>
          </div>
          <div class="flex flex-wrap items-center justify-center gap-2">
            <button
              type="button"
              data-testid="overview-empty-document-db-btn"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800"
              @click="emit('select-database-node', activeDb)"
            >
              <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
              {{ t('logbook.overviewDocumentDbBtn') }}
            </button>
            <button
              type="button"
              data-testid="overview-empty-explore-tree-btn"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 hover:bg-slate-100"
              @click="emit('explore-in-tree', activeDb.database_id)"
            >
              <FolderTree class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
              {{ t('logbook.overviewExploreTreeBtn') }}
            </button>
          </div>
        </div>

        <template v-else>
          <div v-if="activeDb.documented_objects.length > 0" class="space-y-2.5 border-t border-slate-100 pt-3">
            <h4 class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-600">
              <Table2 class="h-3.5 w-3.5 text-amber-600" aria-hidden="true" />
              {{ t('logbook.overviewDocObjectsTitle', { count: activeDb.documented_objects.length }) }}
            </h4>

            <div class="space-y-2.5">
              <article
                v-for="obj in activeDb.documented_objects"
                :key="obj.object_id"
                :data-testid="`overview-object-card-${obj.object_id}`"
                class="space-y-2 rounded-lg border p-3 transition"
                :class="
                  isSelected('object', obj.canonical_key)
                    ? 'border-tejon-navy bg-slate-50 ring-1 ring-tejon-navy'
                    : 'border-slate-200 bg-white'
                "
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <button
                      type="button"
                      :data-testid="`overview-select-object-${obj.object_id}`"
                      class="font-mono text-xs font-bold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                      @click="emit('select-object', obj, activeDb)"
                    >
                      {{ obj.title }}
                    </button>
                    <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-slate-600">
                      {{ obj.object_type }}
                    </span>
                    <span
                      v-if="!obj.self_documented"
                      :data-testid="`overview-columns-only-badge-${obj.object_id}`"
                      class="rounded border border-sky-200 bg-sky-50 px-1.5 py-0.5 text-[10px] font-semibold text-sky-900"
                    >
                      {{ t('logbook.overviewColumnsOnlyBadge') }}
                    </span>
                    <span
                      v-if="obj.marker"
                      class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                      :class="markerBadgeClass((obj.marker as MarkerType) || 'review')"
                    >
                      {{ markerLabel(obj.marker) }}
                    </span>
                  </div>
                </div>

                <p v-if="obj.human_note" class="whitespace-pre-wrap text-slate-800">{{ obj.human_note }}</p>
                <div v-if="obj.ai_drafts?.length" class="space-y-1">
                  <p
                    v-for="draft in obj.ai_drafts"
                    :key="draft.id"
                    class="rounded border border-amber-200 bg-amber-50 px-2 py-1 text-[11px] text-amber-950"
                  >
                    <span class="mr-1 font-bold">{{ t('explorer.aiDraftBadge') }}</span>
                    {{ draft.notes }}
                  </p>
                </div>
                <p v-if="obj.native_description" class="text-[11px] text-slate-600">
                  <span class="font-semibold">{{ t('logbook.nativeDescLabel') }}:</span>
                  {{ obj.native_description }}
                </p>

                <div
                  v-if="obj.outgoing_deps.length > 0 || obj.incoming_deps.length > 0"
                  class="flex flex-wrap gap-1.5 text-[10px]"
                >
                  <template v-for="dep in obj.outgoing_deps" :key="`out-${dep.id}`">
                    <span v-if="dep.is_external" class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-900">
                      → {{ dep.target_label || dep.target_key }}
                    </span>
                    <button
                      v-else
                      type="button"
                      class="rounded bg-indigo-50 px-1.5 py-0.5 font-medium text-indigo-800 hover:bg-indigo-100"
                      @click="emit('navigate-key', { kind: dep.target_kind, key: dep.target_key })"
                    >
                      → {{ dep.target_label || dep.target_key }}
                    </button>
                  </template>
                  <template v-for="dep in obj.incoming_deps" :key="`in-${dep.id}`">
                    <span
                      v-if="dep.source_kind.toLowerCase() === 'external'"
                      class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-600"
                    >
                      ← {{ dep.source_label || dep.source_key }}
                    </span>
                    <button
                      v-else
                      type="button"
                      class="rounded bg-purple-50 px-1.5 py-0.5 font-medium text-purple-800 hover:bg-purple-100"
                      @click="emit('navigate-key', { kind: dep.source_kind, key: dep.source_key })"
                    >
                      ← {{ dep.source_label || dep.source_key }}
                    </button>
                  </template>
                </div>

                <div
                  v-if="obj.annotated_columns.length > 0"
                  class="space-y-1 rounded-lg border border-slate-200 bg-slate-50/70 p-2"
                >
                  <p class="text-[10px] font-bold uppercase tracking-wide text-slate-500">
                    {{ t('logbook.overviewAnnotatedColsTitle', { count: obj.annotated_columns.length }) }}
                  </p>
                  <button
                    v-for="col in obj.annotated_columns"
                    :key="col.column_id || col.canonical_key"
                    type="button"
                    :data-testid="`overview-col-btn-${obj.object_id}-${col.column_name}`"
                    class="flex w-full flex-col gap-0.5 rounded border px-2 py-1.5 text-left transition"
                    :class="
                      isSelected('column', col.canonical_key)
                        ? 'border-tejon-navy bg-white ring-1 ring-tejon-navy'
                        : 'border-slate-200 bg-white hover:border-tejon-emerald hover:bg-emerald-50/30'
                    "
                    @click="emit('select-column', col, obj, activeDb)"
                  >
                    <div class="flex flex-wrap items-center justify-between gap-1.5">
                      <span class="flex items-center gap-1.5">
                        <Columns3 class="h-3 w-3 text-slate-400" aria-hidden="true" />
                        <span class="font-mono font-semibold text-tejon-navy">{{ col.column_name }}</span>
                        <span v-if="col.is_pk" class="rounded bg-amber-100 px-1 text-[9px] font-bold text-amber-800">
                          PK
                        </span>
                      </span>
                      <span class="flex items-center gap-1 font-mono text-[10px]">
                        <span v-if="col.data_type" class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-700">
                          {{ col.data_type }}
                        </span>
                        <span class="text-slate-400">{{ col.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
                        <span
                          v-if="col.marker"
                          class="rounded border px-1 py-0 font-sans text-[9px] font-bold"
                          :class="markerBadgeClass((col.marker as MarkerType) || 'review')"
                        >
                          {{ markerLabel(col.marker) }}
                        </span>
                      </span>
                    </div>
                    <p v-if="col.human_note" class="text-[11px] text-slate-700">{{ col.human_note }}</p>
                    <p v-else-if="col.ai_drafts?.length" class="text-[11px] text-amber-900">
                      <span class="mr-1 font-bold">{{ t('explorer.aiDraftBadge') }}</span>
                      {{ col.ai_drafts[0]?.notes }}
                    </p>
                    <p v-else-if="col.native_description" class="text-[11px] text-slate-500">
                      {{ col.native_description }}
                    </p>
                  </button>
                </div>
              </article>
            </div>
          </div>

          <div v-if="activeDb.documented_routines.length > 0" class="space-y-2 border-t border-slate-100 pt-3">
            <h4 class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-600">
              <FileCode2 class="h-3.5 w-3.5 text-indigo-600" aria-hidden="true" />
              {{ t('logbook.overviewDocRoutinesTitle', { count: activeDb.documented_routines.length }) }}
            </h4>

            <div class="space-y-2">
              <article
                v-for="rt in activeDb.documented_routines"
                :key="rt.routine_id"
                :data-testid="`overview-routine-card-${rt.routine_id}`"
                class="space-y-1.5 rounded-lg border p-3 transition"
                :class="
                  isSelected('routine', rt.canonical_key)
                    ? 'border-tejon-navy bg-slate-50 ring-1 ring-tejon-navy'
                    : 'border-slate-200 bg-white'
                "
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="rounded bg-indigo-100 px-1.5 py-0.5 text-[9px] font-bold text-indigo-900">
                      {{ routineBadge(rt.routine_type) }}
                    </span>
                    <button
                      type="button"
                      :data-testid="`overview-select-routine-${rt.routine_id}`"
                      class="font-mono text-xs font-bold text-tejon-navy hover:text-tejon-emerald-dark hover:underline"
                      @click="emit('select-routine', rt, activeDb)"
                    >
                      {{ rt.title }}
                    </button>
                    <span
                      v-if="rt.marker"
                      class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                      :class="markerBadgeClass((rt.marker as MarkerType) || 'review')"
                    >
                      {{ markerLabel(rt.marker) }}
                    </span>
                    <span
                      v-if="rt.is_encrypted"
                      class="inline-flex items-center gap-0.5 rounded border border-amber-200 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                    >
                      <Lock class="h-2.5 w-2.5" aria-hidden="true" />
                      {{ t('logbook.routineEncryptedNotice') }}
                    </span>
                  </div>
                </div>
                <p v-if="rt.signature" class="rounded bg-slate-50 px-2 py-1 font-mono text-[11px] text-slate-700">
                  {{ rt.signature }}
                </p>
                <p v-if="rt.human_note" class="whitespace-pre-wrap text-slate-800">{{ rt.human_note }}</p>
                <div v-if="rt.ai_drafts?.length" class="space-y-1">
                  <p
                    v-for="draft in rt.ai_drafts"
                    :key="draft.id"
                    class="rounded border border-amber-200 bg-amber-50 px-2 py-1 text-[11px] text-amber-950"
                  >
                    <span class="mr-1 font-bold">{{ t('explorer.aiDraftBadge') }}</span>
                    {{ draft.notes }}
                  </p>
                </div>
                <p v-if="rt.native_description" class="text-[11px] text-slate-600">
                  <span class="font-semibold">{{ t('logbook.nativeDescLabel') }}:</span>
                  {{ rt.native_description }}
                </p>
              </article>
            </div>
          </div>
        </template>

        <div v-if="activeDb.saved_queries.length > 0" class="space-y-2 border-t border-slate-100 pt-3">
          <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
            {{ t('logbook.overviewSavedQueriesTitle', { count: activeDb.saved_queries.length }) }}
          </h4>
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <button
              v-for="sq in activeDb.saved_queries"
              :key="sq.id"
              type="button"
              :data-testid="`overview-saved-query-${sq.id}`"
              class="space-y-1 rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 text-left transition hover:border-tejon-emerald hover:bg-emerald-50/30"
              @click="emit('select-saved-query', sq)"
            >
              <div class="flex flex-wrap items-center justify-between gap-1.5">
                <span class="flex items-center gap-1 font-bold text-tejon-navy">
                  <Star v-if="sq.is_favorite" class="h-3 w-3 fill-amber-400 text-amber-500" aria-hidden="true" />
                  {{ sq.title }}
                </span>
                <span v-if="sq.group_name" class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800">
                  {{ sq.group_name }}
                </span>
              </div>
              <p v-if="sq.description" class="line-clamp-2 text-[11px] text-slate-600">{{ sq.description }}</p>
              <p class="truncate font-mono text-[10px] text-slate-500">{{ sq.sql_text }}</p>
            </button>
          </div>
        </div>
        </div>
      </section>
    </template>
  </div>
</template>
