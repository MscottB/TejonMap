<script setup lang="ts">
import { ChevronRight, RefreshCw, SlidersHorizontal } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type { ScanDoneEvent, ScanProgressEvent, ScanWarningEvent, ServerView } from '../types/api'

const props = defineProps<{
  server: ServerView
  scanProgress?: ScanProgressEvent
  scanWarnings?: ScanWarningEvent[]
  lastScanDone?: ScanDoneEvent
  scanError?: string | null
  failedDatabases?: string[]
  scanDisabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'retry-failed-dbs', databases: string[]): void
  (e: 'review-failed-dbs', databases: string[]): void
}>()

const { t } = useI18n()

const failedList = computed(() => props.failedDatabases ?? [])
const failedPreviewLabel = computed(() => {
  const list = failedList.value
  if (list.length <= 4) return list.join(', ')
  return `${list.slice(0, 4).join(', ')} +${list.length - 4}`
})

const localizedScanStatus = computed(() => {
  const status = props.lastScanDone?.status
  if (status === 'completed') return t('servers.scanStatus_completed')
  if (status === 'partial') return t('servers.scanStatus_partial')
  if (status === 'cancelled') return t('servers.scanStatus_cancelled')
  if (status === 'failed') return t('servers.scanStatus_failed')
  return status ?? ''
})

interface GroupedWarningItem {
  key: string
  text: string
  count: number
  databases: string[]
}

const groupedWarnings = computed<GroupedWarningItem[]>(() => {
  const list = props.scanWarnings ?? []
  const byText = new Map<string, GroupedWarningItem>()
  for (const w of list) {
    const clean = (w.warning || '').trim()
    const key = clean.toLowerCase()
    const existing = byText.get(key)
    if (existing) {
      existing.count += 1
      if (w.database && !existing.databases.includes(w.database)) {
        existing.databases.push(w.database)
      }
    } else {
      byText.set(key, {
        key,
        text: clean,
        count: 1,
        databases: w.database ? [w.database] : [],
      })
    }
  }
  return Array.from(byText.values())
})
</script>

<template>
  <div
    v-if="server.scanning || scanWarnings?.length || lastScanDone || scanError || failedList.length > 0"
    class="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs"
  >
    <template v-if="server.scanning">
      <div class="flex flex-wrap items-center justify-between gap-2 font-medium text-slate-700">
        <div class="flex flex-wrap items-center gap-1.5">
          <span>{{ scanProgress?.message || t('servers.scanningFallback') }}</span>
          <span
            v-if="scanProgress?.paused"
            data-testid="scan-paused-badge"
            class="rounded-full border border-amber-300 bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
          >
            {{ t('servers.scanPausedBadge') }}
          </span>
          <span
            v-else-if="scanProgress?.load_profile === 'ultra_low'"
            class="rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold text-emerald-800"
          >
            {{ t('servers.scanProfileUltraLowBadge') }}
          </span>
        </div>
        <span>{{ scanProgress?.percent ?? 0 }}%</span>
      </div>
      <div
        role="progressbar"
        :aria-valuenow="scanProgress?.percent ?? 0"
        aria-valuemin="0"
        aria-valuemax="100"
        class="h-2 w-full overflow-hidden rounded-full bg-slate-200"
      >
        <div
          class="h-full transition-all"
          :class="scanProgress?.paused ? 'bg-amber-500' : 'bg-tejon-emerald'"
          :style="{ width: `${scanProgress?.percent ?? 0}%` }"
        />
      </div>
      <div
        v-if="scanProgress && (scanProgress.total > 0 || scanProgress.objects_so_far || scanProgress.unchanged_count)"
        class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-slate-500"
      >
        <span v-if="scanProgress.total > 0">
          {{ t('servers.scanLiveDbs', { current: scanProgress.current, total: scanProgress.total }) }}
        </span>
        <span v-if="scanProgress.objects_so_far">
          {{ t('servers.scanLiveObjects', { count: scanProgress.objects_so_far }) }}
        </span>
        <span v-if="scanProgress.routines_so_far">
          {{ t('servers.scanLiveRoutines', { count: scanProgress.routines_so_far }) }}
        </span>
        <span v-if="scanProgress.unchanged_count">
          {{ t('servers.scanLiveUnchanged', { count: scanProgress.unchanged_count }) }}
        </span>
      </div>
    </template>

    <details
      v-if="groupedWarnings.length"
      :open="groupedWarnings.length <= 2"
      :data-testid="`scan-warnings-details-${server.id}`"
      class="group rounded border border-amber-200 bg-amber-50/75 px-2.5 py-1.5 text-[11px] text-amber-900"
    >
      <summary class="flex cursor-pointer list-none items-center gap-1 font-semibold">
        <ChevronRight class="h-3.5 w-3.5 shrink-0 transition-transform group-open:rotate-90" />
        <span>{{ t('servers.scanWarningsTitle', { count: groupedWarnings.length }) }}</span>
      </summary>
      <ul class="mt-1.5 max-h-40 space-y-0.5 overflow-y-auto pr-1">
        <li v-for="w in groupedWarnings" :key="w.key">
          ⚠
          <template v-if="w.databases.length === 1">[{{ w.databases[0] }}] </template>
          <template v-else-if="w.databases.length > 1">[{{ w.databases.slice(0, 3).join(', ') }}{{ w.databases.length > 3 ? ` +${w.databases.length - 3}` : '' }}] </template>
          {{ w.text }}
          <span v-if="w.count > 1" class="ml-1 rounded bg-amber-200/80 px-1 py-0.5 font-mono text-[10px] font-semibold">
            ×{{ w.count }}
          </span>
        </li>
      </ul>
    </details>

    <p
      v-if="lastScanDone && !server.scanning"
      class="text-[11px] font-medium"
      :class="{
        'text-red-700': lastScanDone.status === 'failed',
        'text-amber-800': lastScanDone.status === 'partial' || lastScanDone.status === 'cancelled',
        'text-emerald-800': lastScanDone.status === 'completed',
      }"
    >
      {{
        t('servers.scanDoneSummary', {
          status: localizedScanStatus,
          dbs: lastScanDone.db_count,
          objs: lastScanDone.object_count,
          routines: lastScanDone.routine_count,
        })
      }}
      <span v-if="lastScanDone.unchanged_count" class="ml-1 text-slate-600">
        · {{ t('servers.scanLiveUnchanged', { count: lastScanDone.unchanged_count }) }}
      </span>
    </p>

    <p
      v-if="scanError && !server.scanning"
      role="alert"
      :data-testid="`scan-error-status-${server.id}`"
      class="text-[11px] font-semibold text-red-700"
    >
      {{ scanError }}
    </p>

    <div
      v-if="!server.scanning && failedList.length > 0"
      :data-testid="`scan-failed-dbs-bar-${server.id}`"
      class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-300 bg-amber-50 px-2.5 py-2 text-[11px] text-amber-950"
    >
      <div class="min-w-0">
        <span class="font-semibold">{{ t('servers.scanFailedDbsTitle', { count: failedList.length }) }}</span>
        <span class="ml-1 break-words font-mono text-[10px] text-amber-900">{{ failedPreviewLabel }}</span>
      </div>
      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          :data-testid="`retry-failed-dbs-btn-${server.id}`"
          :disabled="scanDisabled"
          class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white transition hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
          @click="emit('retry-failed-dbs', failedList)"
        >
          <RefreshCw class="h-3 w-3 shrink-0" aria-hidden="true" />
          <span>{{ t('servers.retryFailedDbsBtn', { count: failedList.length }) }}</span>
        </button>
        <button
          type="button"
          :data-testid="`select-failed-dbs-btn-${server.id}`"
          :disabled="scanDisabled"
          class="inline-flex items-center gap-1 rounded-md border border-amber-400 bg-white px-2.5 py-1 text-[11px] font-semibold text-amber-950 transition hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-45"
          @click="emit('review-failed-dbs', failedList)"
        >
          <SlidersHorizontal class="h-3 w-3 shrink-0" aria-hidden="true" />
          <span>{{ t('servers.adjustFailedDbsBtn') }}</span>
        </button>
      </div>
    </div>
  </div>
</template>
