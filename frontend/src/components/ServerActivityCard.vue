<script setup lang="ts">
import { Activity, ChevronDown, ChevronRight } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { getApi } from '../types/api'
import type { ActivityStat, ServerActivity, ServerView } from '../types/api'
import type { MessageKey } from '../i18n'
import { describeFrequency, parseActivityNotes, statusLabel } from '../utils/activity'

const PAGE_SIZE = 50

const { t } = useI18n()
const serversStore = useServersStore()

const open = ref(false)
// Own list, like the quick catalog: the servers store is only filled once the Servers tab was visited.
const servers = ref<ServerView[]>([])
const serverId = ref('')
const tab = ref<'job' | 'routine'>('job')
const filter = ref('')
const onlyFailed = ref(false)
const limit = ref(PAGE_SIZE)
const loading = ref(false)
const error = ref('')
const activity = ref<ServerActivity | null>(null)
let seq = 0

const supported = computed(() => typeof getApi().getServerActivity === 'function')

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
  }
)

watch([open, serverId, () => serversStore.catalogVersion], async () => {
  if (!open.value || !serverId.value) return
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
})

watch([tab, filter, onlyFailed, serverId], () => {
  limit.value = PAGE_SIZE
})

const capturedAt = computed(() =>
  tab.value === 'job' ? activity.value?.job_captured_at ?? '' : activity.value?.routine_captured_at ?? ''
)

const server = computed(() => servers.value.find((srv) => srv.id === serverId.value))
const isPostgres = computed(() => server.value?.engine === 'postgres')
const isMySQLFamily = computed(
  () => server.value?.engine === 'mysql' || server.value?.engine === 'mariadb'
)
// What the last scan found switched off or unreadable, with the command that enables it.
const notes = computed(() =>
  parseActivityNotes(tab.value === 'job' ? activity.value?.job_notes : activity.value?.routine_notes, server.value?.username ?? '')
)
const sourceNoteKey = computed(() => {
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

const failedJobs = computed(() => (activity.value?.stats ?? []).filter((a) => a.kind === 'job' && a.fail_count > 0).length)

function failRate(a: ActivityStat): string {
  return a.run_count > 0 ? `${Math.round((a.fail_count / a.run_count) * 100)}%` : ''
}
</script>

<template>
  <section v-if="supported" class="rounded-xl border border-slate-200 bg-white shadow-xs" data-testid="server-activity-card">
    <button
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

    <div v-if="open" class="border-t border-slate-200 p-4 text-xs">
      <div class="flex flex-wrap items-center gap-2">
        <select v-model="serverId" :aria-label="t('activity.serverLabel')" class="rounded border border-slate-300 bg-white px-2 py-1">
          <option v-for="srv in servers" :key="srv.id" :value="srv.id">{{ srv.name }}</option>
        </select>
        <div class="inline-flex overflow-hidden rounded border border-slate-300" role="group" :aria-label="t('activity.kindLabel')">
          <button
            v-for="k in (['job', 'routine'] as const)"
            :key="k"
            type="button"
            class="px-3 py-1 font-medium"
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
          class="min-w-[12rem] flex-1 rounded border border-slate-300 px-2 py-1"
        />
        <label v-if="tab === 'job'" class="inline-flex items-center gap-1 text-slate-700">
          <input v-model="onlyFailed" type="checkbox" data-testid="server-activity-only-failed" />
          {{ t('activity.onlyFailed', { count: failedJobs }) }}
        </label>
      </div>

      <p v-if="loading" class="mt-3 text-slate-500">{{ t('lineage.loading') }}</p>
      <p v-else-if="error" role="alert" class="mt-3 break-words text-red-700">{{ error }}</p>
      <template v-else-if="activity">
        <div
          v-for="note in notes"
          :key="note.code"
          class="mt-3 rounded border border-amber-200 bg-amber-50 px-2 py-1.5 text-amber-900"
          data-testid="server-activity-note"
        >
          <p>{{ t(`activity.note.${note.code}` as MessageKey, { db: note.param }) }}</p>
          <pre v-if="note.sql" class="mt-1 select-all overflow-x-auto whitespace-pre-wrap rounded bg-white/70 px-2 py-1 font-mono text-[11px] text-slate-900">{{ note.sql }}</pre>
        </div>
        <p v-if="notes.length > 0" class="mt-1 text-slate-500">{{ t('activity.noteRescan') }}</p>
        <p
          v-if="!capturedAt && notes.length === 0"
          class="mt-3 rounded border border-amber-200 bg-amber-50 px-2 py-1 text-amber-900"
          data-testid="server-activity-unavailable"
        >
          {{ t(tab === 'job' ? 'activity.jobsUnavailable' : 'activity.routinesUnavailable') }}
        </p>
        <template v-if="capturedAt">
          <p class="mt-3 text-slate-500">
            {{ t(sourceNoteKey, { at: capturedAt.slice(0, 16).replace('T', ' ') }) }}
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
                    {{ a.last_run_at || '—' }}
                    <span v-if="a.last_status" :class="a.last_status === 'failed' ? 'font-semibold text-red-700' : 'text-slate-500'">
                      · {{ statusLabel(a.last_status, t) }}
                    </span>
                  </td>
                  <td v-if="tab === 'job'" class="max-w-[22rem] break-words px-2 py-1.5 text-red-800">
                    <template v-if="a.last_error">{{ a.last_failed_at }} {{ a.last_error }}</template>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <ExplorerShowMoreButton v-if="rows.length > limit" :shown="limit" :total="rows.length" @more="limit += PAGE_SIZE" />
        </template>
      </template>
    </div>
  </section>
</template>
