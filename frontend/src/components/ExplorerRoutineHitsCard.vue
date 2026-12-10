<script setup lang="ts">
import { Code2 } from 'lucide-vue-next'
import { ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import type { ColumnRecord, RoutineHit } from '../types/api'

const PAGE_SIZE = 20

const props = defineProps<{
  columns: ColumnRecord[]
  columnFilter: string
  routineHits: RoutineHit[]
}>()

const emit = defineEmits<{
  (e: 'filter-column', colName: string): void
  (e: 'open-routine', routineId: string): void
}>()

const { t } = useI18n()
const limit = ref(PAGE_SIZE)

watch(
  () => props.routineHits,
  () => {
    limit.value = PAGE_SIZE
  }
)
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-sm font-bold text-tejon-navy">
        {{ t('explorer.routinesTouchingTitle') }}
        <span v-if="routineHits.length > 0" class="font-normal text-slate-500">({{ routineHits.length }})</span>
      </h4>
      <select
        :value="columnFilter"
        data-testid="routine-col-filter"
        :aria-label="t('explorer.colHeader')"
        class="rounded border border-slate-300 px-2.5 py-1 text-xs"
        @change="emit('filter-column', ($event.target as HTMLSelectElement).value)"
      >
        <option value="">{{ t('explorer.wholeTableOption') }}</option>
        <option v-for="col in columns" :key="col.id" :value="col.name">
          {{ t('explorer.columnOptionPrefix', { name: col.name }) }}
        </option>
      </select>
    </div>

    <p v-if="routineHits.length === 0" class="mt-2 text-xs text-slate-500">
      {{ t('explorer.noRoutinesFound') }}
    </p>

    <div v-else class="mt-3 space-y-2.5">
      <div
        v-for="hit in routineHits.slice(0, limit)"
        :key="hit.routine_id"
        class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-bold text-tejon-navy">
              {{ hit.schema_name ? `${hit.schema_name}.` : '' }}{{ hit.routine_name }}
            </span>
            <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] uppercase text-slate-700">
              {{ hit.routine_type }}
            </span>
            <span
              class="rounded-full px-2 py-0.5 text-[10px] font-bold"
              :class="hit.access_kind === 'WRITE' ? 'bg-rose-100 text-rose-800' : 'bg-sky-100 text-sky-800'"
            >
              {{ hit.access_kind }}
            </span>
            <span
              v-if="hit.has_conditional_logic"
              class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
            >
              {{ t('explorer.conditionalBadge') }}
            </span>
          </div>

          <button
            type="button"
            :data-testid="`open-routine-${hit.routine_id}`"
            class="inline-flex items-center gap-1 rounded border border-tejon-navy bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
            @click="emit('open-routine', hit.routine_id)"
          >
            <Code2 class="h-3.5 w-3.5" />
            {{ t('explorer.viewSqlBtn') }}
          </button>
        </div>

        <ul v-if="hit.snippets.length" class="mt-2 space-y-1">
          <li
            v-for="(snip, sIdx) in hit.snippets"
            :key="sIdx"
            class="rounded bg-white px-2 py-1 font-mono text-[11px] text-slate-700"
          >
            {{ snip }}
          </li>
        </ul>
      </div>
      <ExplorerShowMoreButton
        :shown="limit"
        :total="routineHits.length"
        test-id="routine-hits-more"
        @more="limit += PAGE_SIZE"
      />
    </div>
  </div>
</template>
