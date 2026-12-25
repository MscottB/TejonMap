<script setup lang="ts">
import { Activity, ChevronDown, ChevronRight } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { getApi } from '../types/api'
import type { ActivityStat, DatabaseActivitySummary, ObjectUsageStat, ServerActivity, ServerView } from '../types/api'
import type { MessageKey } from '../i18n'
import { describeFrequency, parseActivityNotes, statusLabel } from '../utils/activity'
import { formatLocalDateTime } from '../utils/dateFormat'
import {
  activityBadgeClass,
  compareActivityIdleFirst,
  formatActivityShortLabel,
  formatActivityTooltip,
} from '../utils/dbActivity'
import { useDiscardedDbs } from '../utils/discardedDbs'

const PAGE_SIZE = 50

const props = withDefaults(
  defineProps<{
    embedded?: boolean
  }>(),
  { embedded: false }
)

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const serversStore = useServersStore()
const { isDiscarded, toggleDiscarded } = useDiscardedDbs()

const open = ref(props.embedded)
// Own list, like the quick catalog: the servers store is only filled once the Servers tab was visited.
const servers = ref<ServerView[]>([])
const serverId = ref('')
const tab = ref<'job' | 'routine' | 'database' | 'table'>('job')
const filter = ref('')
const onlyFailed = ref(false)
const onlyUnused = ref(false)
const hideDiscarded = ref(false)
const usageSort = ref<'recent_write' | 'unused_first' | 'ddl_recent' | 'name'>('recent_write')
const limit = ref(PAGE_SIZE)
const loading = ref(false)
const error = ref('')
const activity = ref<ServerActivity | null>(null)
let seq = 0

const supported = computed(() => typeof getApi().getServerActivity === 'function')
const isUsageTab = computed(() => tab.value === 'database' || tab.value === 'table')

watch(
  () => [open.value, serversStore.catalogVersion],
  async () => {
    if (!open.value) return
    try {
      servers.value = (await getApi().listServers()) ?? []
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
      return
    }
    if (!servers.value.some((srv) => srv.id === serverId.value)) serverId.value = servers.value[0]?.id ?? ''
  },
  { immediate: true }
)

watch(
  [open, serverId, () => serversStore.catalogVersion],
  async () => {
    if (!open.value) return
    if (!serverId.value) {
      activity.value = null
      error.value = ''
      return
    }
    const current = ++seq
    loading.value = true
    error.value = ''
    try {
      const res = await getApi().getServerActivity!(serverId.value)
      if (current === seq) activity.value = res
    } catch (e) {
      if (current === seq) {
        activity.value = null
        error.value = e instanceof Error ? e.message : String(e)
      }
    } finally {
      if (current === seq) loading.value = false
    }
  },
  { immediate: true }
)

watch([tab, filter, onlyFailed, onlyUnused, hideDiscarded, usageSort, serverId], () => {
  limit.value = PAGE_SIZE
})

const capturedAt = computed(() => {
  if (tab.value === 'job') return activity.value?.job_captured_at ?? ''
  if (tab.value === 'routine') return activity.value?.routine_captured_at ?? ''
  return activity.value?.usage_captured_at ?? ''
})

const server = computed(() => servers.value.find((srv) => srv.id === serverId.value))
const isPostgres = computed(() => server.value?.engine === 'postgres')
const isMySQLFamily = computed(
  () => server.value?.engine === 'mysql' || server.value?.engine === 'mariadb'
)

// What the last scan found switched off or unreadable, with the command that enables it.
const notes = computed(() => {
  const raw =
    tab.value === 'job'
      ? activity.value?.job_notes
      : tab.value === 'routine'
        ? activity.value?.routine_notes
        : activity.value?.usage_notes
  return parseActivityNotes(raw, server.value?.username ?? '')
})

const sourceNoteKey = computed(() => {
  if (isUsageTab.value) {
    if (isPostgres.value) return 'activity.usageNote.pg' as MessageKey
    if (isMySQLFamily.value) return 'activity.usageNote.mysql' as MessageKey
    return 'activity.usageNote' as MessageKey
  }
  const base = tab.value === 'job' ? 'jobsNote' : 'routinesNote'
  if (isPostgres.value) return `activity.${base}.pg` as MessageKey
  if (isMySQLFamily.value) return `activity.${base}.mysql` as MessageKey
  return `activity.${base}` as MessageKey
})

function fullName(a: ActivityStat): string {
  return a.kind === 'job' ? a.name : [a.database_name, a.schema_name, a.name].filter(Boolean).join('.')
}

const rows = computed(() => {
  const needle = filter.value.trim().toLowerCase()
  return (activity.value?.stats ?? []).filter(
    (a) =>
      a.kind === tab.value &&
      (!onlyFailed.value || a.fail_count > 0) &&
      (!needle || fullName(a).toLowerCase().includes(needle) || a.last_error.toLowerCase().includes(needle))
  )
})

function usageTargetLabel(u: ObjectUsageStat): string {
  if (u.scope === 'database') return u.database_name
  return [u.database_name, u.schema_name, u.object_name].filter(Boolean).join('.')
}

const usageNoteCodes = computed(() => new Set(notes.value.map((n) => n.code)))

// B16: distinguish "no activity" from "unknown/unavailable" when DML metrics could not be read or hit the cap.
const isUsageDMLUnknown = computed(() => {
  if (!isUsageTab.value) return false
  const c = usageNoteCodes.value
  if (
    c.has('mssql_usage_needs_view_server_state') ||
    c.has('mssql_usage_unavailable') ||
    c.has('mysql_usage_unavailable') ||
    c.has('pg_usage_unavailable')
  ) {
    return true
  }
  if (tab.value === 'table') {
    return (
      c.has('mssql_usage_table_unavailable') ||
      c.has('mssql_usage_table_cap_reached') ||
      c.has('mysql_usage_perf_schema_off') ||
      c.has('mysql_usage_table_io_unavailable') ||
      c.has('mysql_usage_table_cap_reached')
    )
  }
  return c.has('mysql_usage_perf_schema_off') || c.has('mysql_usage_table_io_unavailable')
})

function dbActivityFor(u: ObjectUsageStat): DatabaseActivitySummary | undefined {
  if (u.scope !== 'database') return undefined
  return activity.value?.database_activity?.[u.database_name.toLowerCase()]
}

function isUnusedStat(u: ObjectUsageStat): boolean {
  const act = dbActivityFor(u)
  if (act) return act.verdict === 'quiet'
  if (isUsageDMLUnknown.value) return false
  return !u.last_write_at && !u.last_read_at && u.read_ops === 0 && u.write_ops === 0
}

function isUnknownStat(u: ObjectUsageStat): boolean {
  const act = dbActivityFor(u)
  if (act) return act.verdict === 'unknown'
  if (!isUsageDMLUnknown.value) return false
  return !u.last_write_at && !u.last_read_at && u.read_ops === 0 && u.write_ops === 0
}

function parseTimestampMs(raw: string | null | undefined): number {
  const clean = (raw || '').trim()
  if (!clean) return NaN
  const ms = Date.parse(clean)
  return Number.isFinite(ms) ? ms : NaN
}

function compareTimestampAsc(a: string | null | undefined, b: string | null | undefined): number {
  const ma = parseTimestampMs(a)
  const mb = parseTimestampMs(b)
  if (Number.isFinite(ma) && Number.isFinite(mb)) {
    return ma === mb ? 0 : ma < mb ? -1 : 1
  }
  return (a || '').localeCompare(b || '')
}

function maxDMLDate(u: ObjectUsageStat): string {
  const native = compareTimestampAsc(u.last_write_at, u.last_read_at) >= 0 ? u.last_write_at : u.last_read_at
  const obs = u.last_observed_activity_at ?? ''
  if (!obs) return native
  if (!native) return obs
  return compareTimestampAsc(obs, native) > 0 ? obs : native
}

function hasDeltaOnlyActivity(u: ObjectUsageStat): boolean {
  return Boolean(!u.last_write_at && !u.last_read_at && u.last_observed_activity_at)
}

const usageRows = computed(() => {
  const list = tab.value === 'database' ? activity.value?.database_usage ?? [] : activity.value?.table_usage ?? []
  const needle = filter.value.trim().toLowerCase()
  const filtered = list.filter((u) => {
    if (onlyUnused.value && !isUnusedStat(u)) return false
    if (hideDiscarded.value && isDiscarded(serverId.value, u.database_name)) return false
    if (!needle) return true
    return usageTargetLabel(u).toLowerCase().includes(needle)
  })
  const sorted = [...filtered]
  sorted.sort((a, b) => {
    if (usageSort.value === 'name') {
      return usageTargetLabel(a).toLowerCase().localeCompare(usageTargetLabel(b).toLowerCase())
    }
    if (usageSort.value === 'ddl_recent') {
      if (a.ddl_modified_at !== b.ddl_modified_at) return compareTimestampAsc(b.ddl_modified_at, a.ddl_modified_at)
      return usageTargetLabel(a).toLowerCase().localeCompare(usageTargetLabel(b).toLowerCase())
    }
    const aDml = maxDMLDate(a)
    const bDml = maxDMLDate(b)
    if (usageSort.value === 'unused_first') {
      const actA = dbActivityFor(a)
      const actB = dbActivityFor(b)
      if (actA || actB) {
        return compareActivityIdleFirst(actA, actB, usageTargetLabel(a), usageTargetLabel(b))
      }
      const aEmpty = isUnusedStat(a)
      const bEmpty = isUnusedStat(b)
      if (aEmpty !== bEmpty) return aEmpty ? -1 : 1
      if (aDml !== bDml) return compareTimestampAsc(aDml, bDml)
      return usageTargetLabel(a).toLowerCase().localeCompare(usageTargetLabel(b).toLowerCase())
    }
    // recent_write (default)
    if (a.last_write_at !== b.last_write_at) return compareTimestampAsc(b.last_write_at, a.last_write_at)
    if (aDml !== bDml) return compareTimestampAsc(bDml, aDml)
    if (a.write_ops !== b.write_ops) return b.write_ops - a.write_ops
    if (a.read_ops !== b.read_ops) return b.read_ops - a.read_ops
    return usageTargetLabel(a).toLowerCase().localeCompare(usageTargetLabel(b).toLowerCase())
  })
  return sorted
})

const failedJobs = computed(() => (activity.value?.stats ?? []).filter((a) => a.kind === 'job' && a.fail_count > 0).length)
const unusedCount = computed(() => {
  const list = tab.value === 'database' ? activity.value?.database_usage ?? [] : activity.value?.table_usage ?? []
  return list.filter(isUnusedStat).length
})

function failRate(a: ActivityStat): string {
  return a.run_count > 0 ? `${Math.round((a.fail_count / a.run_count) * 100)}%` : ''
}

function drillIntoDatabaseTables(dbName: string): void {
  tab.value = 'table'
  filter.value = dbName + '.'
}
</script>

<template>
  <section v-if="supported" class="rounded-xl border border-slate-200 bg-white shadow-xs" data-testid="server-activity-card">
    <button
      v-if="!embedded"
      type="button"
      class="flex w-full flex-wrap items-center gap-2 px-4 py-3 text-left text-sm font-semibold text-slate-900"
      :aria-expanded="open"
      data-testid="server-activity-toggle"
      @click="open = !open"
    >
      <component :is="open ? ChevronDown : ChevronRight" class="h-4 w-4 text-slate-500" aria-hidden="true" />
      <Activity class="h-4 w-4 text-tejon-emerald" aria-hidden="true" />
      {{ t('activity.title') }}
      <span class="font-normal text-slate-500">— {{ t('activity.subtitle') }}</span>
    </button>

    <div v-if="open" :class="embedded ? 'p-4 text-xs' : 'border-t border-slate-200 p-4 text-xs'">
      <div class="flex flex-wrap items-center gap-2">
        <select v-model="serverId" :aria-label="t('activity.serverLabel')" class="rounded border border-slate-300 bg-white px-2 py-1">
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }}</option>
        </select>
        <div class="inline-flex overflow-hidden rounded border border-slate-300" role="group" :aria-label="t('activity.kindLabel')">
          <button
            v-for="k in (['job', 'routine', 'database', 'table'] as const)"
            :key="k"
            type="button"
            class="px-2.5 py-1 font-medium"
            :class="tab === k ? 'bg-tejon-emerald text-white' : 'bg-white text-slate-700 hover:bg-slate-100'"
            :aria-pressed="tab === k"
            :data-testid="`server-activity-tab-${k}`"
            @click="tab = k"
          >
            {{ t(`activity.tab.${k}`) }}
          </button>
        </div>
        <input
          v-model="filter"
          type="search"
          :placeholder="t('activity.filterPlaceholder')"
          :aria-label="t('activity.filterPlaceholder')"
          class="min-w-[11rem] flex-1 rounded border border-slate-300 px-2 py-1"
        />
        <label v-if="tab === 'job'" class="inline-flex items-center gap-1 text-slate-700">
          <input v-model="onlyFailed" type="checkbox" data-testid="server-activity-only-failed" />
          {{ t('activity.onlyFailed', { count: failedJobs }) }}
        </label>
        <template v-if="isUsageTab">
          <select
            v-model="usageSort"
            data-testid="server-activity-usage-sort"
            :aria-label="t('activity.usage.sortLabel')"
            class="rounded border border-slate-300 bg-white px-2 py-1 text-slate-700"
          >
            <option value="recent_write">{{ t('activity.usage.sortRecentWrite') }}</option>
            <option value="unused_first">{{ t('activity.usage.sortUnusedFirst') }}</option>
            <option value="ddl_recent">{{ t('activity.usage.sortDdlRecent') }}</option>
            <option value="name">{{ t('activity.usage.sortName') }}</option>
          </select>
          <label class="inline-flex items-center gap-1 text-slate-700">
            <input v-model="onlyUnused" type="checkbox" data-testid="server-activity-only-unused" />
            {{ t('activity.usage.onlyUnused', { count: unusedCount }) }}
          </label>
          <label class="inline-flex items-center gap-1 text-slate-700">
            <input v-model="hideDiscarded" type="checkbox" data-testid="server-activity-hide-discarded" />
            {{ t('matcher.hideDiscarded') }}
          </label>
        </template>
      </div>

      <p v-if="loading" class="mt-3 text-slate-500">{{ t('lineage.loading') }}</p>
      <p v-else-if="error" role="alert" class="mt-3 break-words text-red-700">{{ error }}</p>
      <template v-else-if="activity">
        <p
          v-if="isUsageTab && activity.server_started_at"
          data-testid="server-activity-started-at"
          class="mt-3 rounded border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-slate-700"
        >
          {{ t('activity.usage.serverStartedBanner', { since: fmtDate(activity.server_started_at) }) }}
        </p>

        <div
          v-for="note in notes"
          :key="note.code"
          class="mt-3 rounded border border-amber-200 bg-amber-50 px-2 py-1.5 text-amber-900"
          data-testid="server-activity-note"
        >
          <p>{{ t(`activity.note.${note.code}` as MessageKey, { db: note.param }) }}</p>
          <pre v-if="note.sql" class="mt-1 select-all overflow-x-auto whitespace-pre-wrap rounded bg-white/70 px-2 py-1 font-mono text-[11px] text-slate-900">{{ note.sql }}</pre>
        </div>
        <p v-if="notes.length > 0 && !isUsageTab" class="mt-1 text-slate-500">{{ t('activity.noteRescan') }}</p>

        <p
          v-if="!capturedAt && notes.length === 0"
          class="mt-3 rounded border border-amber-200 bg-amber-50 px-2 py-1 text-amber-900"
          data-testid="server-activity-unavailable"
        >
          {{
            t(
              tab === 'job'
                ? 'activity.jobsUnavailable'
                : tab === 'routine'
                  ? 'activity.routinesUnavailable'
                  : 'activity.usageUnavailable'
            )
          }}
        </p>

        <template v-if="capturedAt && !isUsageTab">
          <p class="mt-3 text-slate-500">
            {{ t(sourceNoteKey, { at: fmtDate(capturedAt) }) }}
          </p>
          <p v-if="rows.length === 0" class="mt-2 text-slate-500">{{ t('activity.empty') }}</p>
          <div v-else class="mt-2 overflow-x-auto">
            <table class="w-full border-collapse text-left">
              <thead class="bg-slate-100 text-[11px] font-semibold text-slate-700">
                <tr>
                  <th class="px-2 py-1.5">{{ t(`activity.col.${tab}`) }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.frequency') }}</th>
                  <th v-if="tab === 'job'" class="px-2 py-1.5">{{ t('activity.col.failures') }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.lastRun') }}</th>
                  <th v-if="tab === 'job'" class="px-2 py-1.5">{{ t('activity.col.lastError') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-for="a in rows.slice(0, limit)" :key="a.id" data-testid="server-activity-row">
                  <td class="min-w-[11rem] px-2 py-1.5 font-mono text-slate-900 [overflow-wrap:anywhere]">
                    {{ fullName(a) }}
                    <span v-if="a.kind === 'job' && !a.enabled" class="ml-1 rounded bg-slate-200 px-1 font-sans text-[10px] text-slate-700">{{ t('activity.disabled') }}</span>
                  </td>
                  <td class="px-2 py-1.5 text-slate-700">{{ describeFrequency(a, t) }}</td>
                  <td v-if="tab === 'job'" class="whitespace-nowrap px-2 py-1.5" :class="a.fail_count > 0 ? 'font-semibold text-red-700' : 'text-slate-500'">
                    {{ a.fail_count }} <template v-if="a.fail_count > 0">({{ failRate(a) }})</template>
                  </td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-slate-700">
                    {{ fmtDate(a.last_run_at) || '—' }}
                    <span v-if="a.last_status" :class="a.last_status === 'failed' ? 'font-semibold text-red-700' : 'text-slate-500'">
                      · {{ statusLabel(a.last_status, t) }}
                    </span>
                  </td>
                  <td v-if="tab === 'job'" class="max-w-[22rem] break-words px-2 py-1.5 text-red-800">
                    <template v-if="a.last_error">{{ fmtDate(a.last_failed_at) }} {{ a.last_error }}</template>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <ExplorerShowMoreButton v-if="rows.length > limit" :shown="limit" :total="rows.length" @more="limit += PAGE_SIZE" />
        </template>

        <template v-if="capturedAt && isUsageTab">
          <p class="mt-3 text-slate-500">
            {{ t(sourceNoteKey, { at: fmtDate(capturedAt) }) }}
          </p>
          <p v-if="usageRows.length === 0" class="mt-2 text-slate-500">{{ t('activity.empty') }}</p>
          <div v-else class="mt-2 overflow-x-auto">
            <table class="w-full border-collapse text-left">
              <thead class="bg-slate-100 text-[11px] font-semibold text-slate-700">
                <tr>
                  <th v-if="tab === 'database'" class="w-8 px-2 py-1.5 text-center">{{ t('activity.col.discard') }}</th>
                  <th class="px-2 py-1.5">{{ t(`activity.col.${tab}`) }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.lastWrite') }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.lastRead') }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.ddlModified') }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.created') }}</th>
                  <th class="px-2 py-1.5">{{ t('activity.col.ops') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr
                  v-for="u in usageRows.slice(0, limit)"
                  :key="u.id"
                  data-testid="server-activity-usage-row"
                  :class="isDiscarded(serverId, u.database_name) ? 'bg-slate-50/70 opacity-60' : ''"
                >
                  <td v-if="tab === 'database'" class="px-2 py-1.5 text-center">
                    <input
                      type="checkbox"
                      :checked="isDiscarded(serverId, u.database_name)"
                      :aria-label="t('matcher.discardBtn')"
                      :data-testid="`activity-discard-db-${u.database_name}`"
                      @change="toggleDiscarded(serverId, u.database_name)"
                    />
                  </td>
                  <td class="min-w-[11rem] px-2 py-1.5 font-mono text-slate-900 [overflow-wrap:anywhere]">
                    <button
                      v-if="tab === 'database'"
                      type="button"
                      class="text-left hover:text-tejon-emerald-dark hover:underline"
                      :class="isDiscarded(serverId, u.database_name) ? 'line-through text-slate-500' : ''"
                      @click="drillIntoDatabaseTables(u.database_name)"
                    >
                      {{ u.database_name }}
                    </button>
                    <span
                      v-else
                      :class="isDiscarded(serverId, u.database_name) ? 'line-through text-slate-500' : ''"
                    >
                      {{ usageTargetLabel(u) }}
                    </span>
                    <span
                      v-if="dbActivityFor(u) && formatActivityShortLabel(dbActivityFor(u), t)"
                      data-testid="server-activity-verdict-badge"
                      class="ml-1.5 inline-flex items-center rounded border px-1.5 py-0.5 font-sans text-[10px] font-semibold"
                      :class="activityBadgeClass(dbActivityFor(u)!)"
                      :title="formatActivityTooltip(dbActivityFor(u), t, locale)"
                    >
                      {{ formatActivityShortLabel(dbActivityFor(u), t) }}
                    </span>
                    <span
                      v-else-if="isUnusedStat(u)"
                      class="ml-1.5 rounded bg-slate-100 px-1 py-0.5 font-sans text-[10px] text-slate-500"
                    >
                      {{ t('activity.usage.noActivityBadge') }}
                    </span>
                    <span
                      v-else-if="isUnknownStat(u)"
                      data-testid="server-activity-usage-unknown-badge"
                      class="ml-1.5 rounded bg-amber-100 px-1 py-0.5 font-sans text-[10px] text-amber-900"
                    >
                      {{ t('activity.usage.unknownBadge') }}
                    </span>
                    <span
                      v-if="dbActivityFor(u)?.inbound_refs"
                      data-testid="server-activity-inbound-refs"
                      class="ml-1 rounded border border-indigo-200 bg-indigo-50 px-1 py-0.5 font-sans text-[10px] font-semibold text-indigo-800"
                      :title="t('activity.verdict.inboundRefsWarn', { count: dbActivityFor(u)!.inbound_refs })"
                    >
                      {{ t('activity.usage.inboundRefsShort', { count: dbActivityFor(u)!.inbound_refs }) }}
                    </span>
                    <span
                      v-if="dbActivityFor(u)?.restarted_after_last_use"
                      data-testid="server-activity-restart-flag"
                      class="ml-1 rounded border border-amber-200 bg-amber-50 px-1 py-0.5 font-sans text-[10px] text-amber-800"
                      :title="t('activity.verdict.restartedCaveat')"
                    >
                      ↺
                    </span>
                  </td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-slate-700">
                    <template v-if="u.last_write_at">{{ fmtDate(u.last_write_at) }}</template>
                    <span v-else-if="hasDeltaOnlyActivity(u)" data-testid="server-activity-delta-ts" class="text-sky-800">
                      {{ fmtDate(u.last_observed_activity_at) }}
                      <span class="ml-0.5 rounded bg-sky-50 px-1 text-[9px] font-semibold text-sky-700">({{ t('activity.usage.deltaHint') }})</span>
                    </span>
                    <template v-else>—</template>
                  </td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-slate-700">{{ fmtDate(u.last_read_at) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-slate-700">{{ fmtDate(u.ddl_modified_at) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 text-slate-500">{{ fmtDate(u.created_at) || '—' }}</td>
                  <td class="whitespace-nowrap px-2 py-1.5 font-mono text-[11px] text-slate-600">
                    {{ u.read_ops.toLocaleString() }} / {{ u.write_ops.toLocaleString() }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <ExplorerShowMoreButton
            v-if="usageRows.length > limit"
            :shown="limit"
            :total="usageRows.length"
            @more="limit += PAGE_SIZE"
          />
        </template>
      </template>
    </div>
  </section>
</template>
