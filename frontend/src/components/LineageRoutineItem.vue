<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type { LineageRoutine } from '../types/api'
import { describeFrequency, statusLabel } from '../utils/activity'

const CHIP_LIMIT = 12

const props = defineProps<{
  routine: LineageRoutine
  role: 'writer' | 'reader' | 'trigger' | 'self'
  routineStatsCaptured: boolean
  currentDatabase?: string
}>()

const emit = defineEmits<{
  (e: 'open', routine: LineageRoutine): void
}>()

const { t } = useI18n()

const groups = computed(() => {
  const r = props.routine
  const rows =
    props.role === 'writer'
      ? [
          { key: 'lineage.group.sources' as const, items: r.reads },
          { key: 'lineage.group.external' as const, items: r.external },
          { key: 'lineage.group.alsoWrites' as const, items: r.writes },
        ]
      : props.role === 'reader'
        ? [
            { key: 'lineage.group.feeds' as const, items: r.writes },
            { key: 'lineage.group.external' as const, items: r.external },
            { key: 'lineage.group.alsoReads' as const, items: r.reads },
          ]
        : [
            { key: 'lineage.group.sources' as const, items: r.reads },
            { key: 'lineage.group.feeds' as const, items: r.writes },
            { key: 'lineage.group.external' as const, items: r.external },
          ]
  return [
    ...rows,
    { key: 'lineage.group.calls' as const, items: r.calls ?? [] },
    { key: 'lineage.group.calledBy' as const, items: r.called_by },
  ].filter((g) => g.items.length > 0)
})

const frequency = computed(() => {
  if (props.routine.activity) return describeFrequency(props.routine.activity, t)
  return props.routineStatsCaptured ? t('activity.noRunsSeen') : t('activity.statsUnavailable')
})
</script>

<template>
  <li class="rounded-lg border border-slate-200 bg-slate-50/60 p-3 text-xs" data-testid="lineage-routine">
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-if="role !== 'self'"
        type="button"
        class="break-all text-left font-mono font-semibold text-tejon-emerald hover:underline"
        @click="emit('open', routine)"
      >
        {{ routine.schema_name ? `${routine.schema_name}.${routine.name}` : routine.name }}
      </button>
      <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-slate-700">{{ routine.routine_type }}</span>
      <span
        v-if="routine.trigger_event"
        class="rounded border border-amber-300 bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
      >
        {{ routine.trigger_event }}
      </span>
      <span
        v-if="routine.triggered_by"
        class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-700"
      >
        {{ t('lineage.triggeredBy', { table: routine.triggered_by }) }}
      </span>
      <span
        v-if="routine.has_dynamic_sql"
        data-testid="lineage-dynamic-sql-badge"
        class="rounded border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
      >
        {{ t('lineage.dynamicSqlBadge') }}
      </span>
      <span
        v-if="currentDatabase && routine.database_name !== currentDatabase"
        class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
      >
        {{ t('lineage.otherDatabase', { db: routine.database_name }) }}
      </span>
    </div>

    <p class="mt-1 text-slate-700" data-testid="lineage-frequency">
      <span class="font-semibold">{{ t('lineage.runs') }}</span> {{ frequency }}
      <template v-if="routine.activity?.last_run_at"> · {{ t('activity.lastRun', { at: routine.activity.last_run_at }) }}</template>
    </p>

    <dl class="mt-2 space-y-1">
      <div v-for="g in groups" :key="g.key" class="flex flex-wrap items-baseline gap-1">
        <dt class="font-semibold text-slate-600">{{ t(g.key) }}</dt>
        <dd class="flex flex-wrap gap-1">
          <span
            v-for="name in g.items.slice(0, CHIP_LIMIT)"
            :key="name"
            class="break-all rounded border border-slate-200 bg-white px-1.5 py-0.5 font-mono text-[11px] text-slate-800"
          >{{ name }}</span>
          <span v-if="g.items.length > CHIP_LIMIT" class="text-slate-500" :title="g.items.slice(CHIP_LIMIT).join(', ')">
            {{ t('lineage.moreItems', { count: g.items.length - CHIP_LIMIT }) }}
          </span>
        </dd>
      </div>
    </dl>

    <ul v-if="routine.jobs.length" class="mt-2 space-y-1">
      <li
        v-for="(job, i) in routine.jobs"
        :key="`${job.name}-${job.step_name}-${i}`"
        class="rounded border border-indigo-200 bg-indigo-50 px-2 py-1 text-indigo-950"
        data-testid="lineage-job"
      >
        <span class="font-semibold">{{ t('lineage.job', { name: job.name }) }}</span>
        <template v-if="job.via"> · {{ t('lineage.jobVia', { via: job.via }) }}</template>
        <template v-if="job.activity">
          · {{ describeFrequency(job.activity, t) }}
          <span v-if="job.activity.fail_count > 0" class="font-semibold text-red-700">
            · {{ t('activity.failures', { count: job.activity.fail_count }) }}
          </span>
          <template v-if="job.activity.last_status"> · {{ t('activity.lastStatus', { status: statusLabel(job.activity.last_status, t) }) }}</template>
          <span v-if="job.activity.last_error" class="block break-words text-red-800">{{ job.activity.last_error }}</span>
        </template>
      </li>
    </ul>
  </li>
</template>
