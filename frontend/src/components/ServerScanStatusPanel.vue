<script setup lang="ts">
import { ChevronRight } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type { ScanDoneEvent, ScanProgressEvent, ScanWarningEvent, ServerView } from '../types/api'

const props = defineProps<{
  server: ServerView
  scanProgress?: ScanProgressEvent
  scanWarnings?: ScanWarningEvent[]
  lastScanDone?: ScanDoneEvent
  scanError?: string | null
}>()

const { t } = useI18n()

const localizedScanStatus = computed(() => {
  const status = props.lastScanDone?.status
  if (status === 'completed') return t('servers.scanStatus_completed')
  if (status === 'partial') return t('servers.scanStatus_partial')
  if (status === 'cancelled') return t('servers.scanStatus_cancelled')
  if (status === 'failed') return t('servers.scanStatus_failed')
  return status ?? ''
})
</script>

<template>
  <div
    v-if="server.scanning || scanWarnings?.length || lastScanDone || scanError"
    class="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs"
  >
    <template v-if="server.scanning">
      <div class="flex items-center justify-between font-medium text-slate-700">
        <span>{{ scanProgress?.message || t('servers.scanningFallback') }}</span>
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
          class="h-full bg-tejon-emerald transition-all"
          :style="{ width: `${scanProgress?.percent ?? 0}%` }"
        />
      </div>
    </template>

    <details
      v-if="scanWarnings?.length"
      :open="scanWarnings.length <= 2"
      :data-testid="`scan-warnings-details-${server.id}`"
      class="group rounded border border-amber-200 bg-amber-50/75 px-2.5 py-1.5 text-[11px] text-amber-900"
    >
      <summary class="flex cursor-pointer list-none items-center gap-1 font-semibold">
        <ChevronRight class="h-3.5 w-3.5 shrink-0 transition-transform group-open:rotate-90" />
        <span>{{ t('servers.scanWarningsTitle', { count: scanWarnings.length }) }}</span>
      </summary>
      <ul class="mt-1.5 max-h-40 space-y-0.5 overflow-y-auto pr-1">
        <li v-for="(w, idx) in scanWarnings" :key="idx">
          ⚠ {{ w.database ? `[${w.database}] ` : '' }}{{ w.warning }}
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
    </p>

    <p
      v-if="scanError && !server.scanning"
      role="alert"
      :data-testid="`scan-error-status-${server.id}`"
      class="text-[11px] font-semibold text-red-700"
    >
      {{ scanError }}
    </p>
  </div>
</template>
