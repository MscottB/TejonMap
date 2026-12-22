<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import type { ColumnRecord, ObjectStorageInfo } from '../types/api'
import {
  analyzeColumnSizing,
  columnWeightBadgeClass,
  columnWeightLabelKey,
  formatSizeMB,
} from '../utils/storageSizing'

const props = defineProps<{
  columns: ColumnRecord[]
  loading?: boolean
  selectable?: boolean
  title?: string
  testId?: string
  maxHeightClass?: string
  objectStorage?: ObjectStorageInfo | null
  rowEstimate?: number
}>()

function colSizing(col: ColumnRecord) {
  return analyzeColumnSizing(col, {
    rowEstimate: props.rowEstimate,
    pgAvgWidth: props.objectStorage?.col_avg_width?.[col.name],
  })
}

const emit = defineEmits<{
  (e: 'select', col: ColumnRecord): void
}>()

const { t } = useI18n()
const filterText = ref('')

watch(
  () => props.columns,
  () => {
    filterText.value = ''
  }
)

const filteredColumns = computed<ColumnRecord[]>(() => {
  const q = filterText.value.trim().toLowerCase()
  if (!q) return props.columns
  return props.columns.filter((col) => {
    return (
      col.name.toLowerCase().includes(q) ||
      (col.data_type || '').toLowerCase().includes(q) ||
      (col.description || '').toLowerCase().includes(q)
    )
  })
})
</script>

<template>
  <div :data-testid="testId || undefined" class="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 text-xs">
    <div class="flex items-center justify-between gap-2">
      <p class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
        {{ title || t('mapInspector.columnsTitle', { count: columns.length }) }}
      </p>
    </div>

    <input
      v-if="columns.length > 6"
      v-model="filterText"
      type="text"
      :data-testid="testId ? `${testId}-filter` : undefined"
      :placeholder="t('mapInspector.filterColumnsPlaceholder')"
      :aria-label="t('mapInspector.filterColumnsPlaceholder')"
      class="w-full rounded border border-slate-300 bg-white px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
    />

    <p v-if="loading && columns.length === 0" class="py-2 text-center text-[11px] text-slate-500">
      {{ t('logbook.loadingColumns') }}
    </p>
    <p v-else-if="columns.length === 0" class="py-1.5 text-[11px] text-slate-500">
      {{ t('logbook.emptyColumns') }}
    </p>
    <p v-else-if="filteredColumns.length === 0" class="py-1.5 text-[11px] text-slate-500">
      {{ t('mapInspector.noColumnsFiltered') }}
    </p>
    <div v-else :class="['space-y-1 overflow-y-auto pr-0.5', maxHeightClass || 'max-h-56']">
      <component
        :is="selectable ? 'button' : 'div'"
        v-for="col in filteredColumns"
        :key="col.id || col.name"
        :type="selectable ? 'button' : undefined"
        :data-testid="testId ? `${testId}-item-${col.name}` : undefined"
        class="w-full rounded border border-slate-200 bg-white px-2 py-1 text-left text-[11px]"
        :class="selectable ? 'transition hover:border-tejon-emerald hover:bg-emerald-50/40' : ''"
        @click="selectable ? emit('select', col) : undefined"
      >
        <div class="flex items-center justify-between gap-2">
          <span class="flex min-w-0 items-center gap-1">
            <span
              v-if="col.is_pk"
              class="shrink-0 rounded bg-amber-100 px-1 text-[10px] font-bold text-amber-800"
            >PK</span>
            <span class="truncate font-mono font-semibold text-tejon-navy">{{ col.name }}</span>
          </span>
          <span class="flex shrink-0 items-center gap-1 font-mono text-[10px]">
            <span
              v-if="colSizing(col).category"
              :title="t('storage.heavyColTooltip')"
              class="rounded border px-1 py-0 font-sans text-[9px] font-semibold"
              :class="columnWeightBadgeClass(colSizing(col).category!)"
            >
              {{ t(columnWeightLabelKey(colSizing(col).category!)) }}
            </span>
            <span
              v-if="colSizing(col).pgAvgWidth"
              :title="
                t('storage.pgEstColSize', {
                  bytes: colSizing(col).pgAvgWidth!,
                  size: formatSizeMB(colSizing(col).estimatedColumnMB) || '—',
                })
              "
              class="rounded bg-emerald-50 px-1 py-0 text-[9px] font-semibold text-tejon-emerald-dark"
            >
              {{ t('storage.pgAvgWidthHint', { bytes: colSizing(col).pgAvgWidth! }) }}<template v-if="(colSizing(col).estimatedColumnMB ?? 0) >= 0.1"> · {{ formatSizeMB(colSizing(col).estimatedColumnMB) }}</template>
            </span>
            <span
              v-else-if="colSizing(col).fixedBytes"
              :title="t('storage.fixedBytesTooltip', { bytes: colSizing(col).fixedBytes! })"
              class="rounded bg-slate-100 px-1 py-0 text-[9px] text-slate-500"
            >
              {{ t('storage.fixedBytesHint', { bytes: colSizing(col).fixedBytes! }) }}
            </span>
            <span v-if="col.data_type" class="rounded bg-slate-100 px-1.5 py-0.5 font-medium text-slate-700">
              {{ col.data_type }}
            </span>
            <span class="text-slate-400">{{ col.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
          </span>
        </div>
        <div
          v-if="col.default_expr || col.check_or_enum_values || col.description"
          class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10px] text-slate-500"
        >
          <span v-if="col.check_or_enum_values" class="rounded bg-indigo-50 px-1 font-mono text-indigo-800">
            {{ col.check_or_enum_values }}
          </span>
          <span v-if="col.default_expr" class="font-mono">DEFAULT {{ col.default_expr }}</span>
          <span v-if="col.description" class="truncate">{{ col.description }}</span>
        </div>
      </component>
    </div>
  </div>
</template>
