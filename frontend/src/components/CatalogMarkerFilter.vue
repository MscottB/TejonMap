<script setup lang="ts">
import { Bookmark, Star, X } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from '../i18n'
import {
  MARKER_TYPES,
  markerDotClass,
  markerPillClass,
  type MarkerFilter,
  type MarkerFilterCounts,
} from '../utils/markers'

type ChipKey = Exclude<MarkerFilter, ''>

const props = defineProps<{
  modelValue: MarkerFilter
  counts: MarkerFilterCounts
  testIdPrefix: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: MarkerFilter): void
}>()

const { t } = useI18n()

const CHIP_KEYS: readonly ChipKey[] = ['any', 'favorite', ...MARKER_TYPES]

// A chip without matches is noise, but the active one stays so the filter can always be cleared.
const visibleChips = computed(() =>
  CHIP_KEYS.filter((key) => props.counts[key] > 0 || props.modelValue === key)
)

function chipLabel(key: ChipKey): string {
  if (key === 'any') return t('explorer.quickCatalogMarkedOnly', { count: props.counts.any })
  const name = key === 'favorite' ? t('bookmarks.favoriteToggle') : t(`bookmarks.marker_${key}`)
  return `${name} (${props.counts[key]})`
}

function chipClass(key: ChipKey): string {
  const active = props.modelValue === key
  if (key === 'any' || key === 'favorite') {
    return active
      ? 'border-amber-400 bg-amber-50 text-amber-900'
      : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'
  }
  return markerPillClass(key, active)
}
</script>

<template>
  <div
    v-if="visibleChips.length > 0"
    role="group"
    :aria-label="t('explorer.markerFilterAria')"
    class="flex flex-wrap items-center gap-1.5"
  >
    <button
      v-for="key in visibleChips"
      :key="key"
      type="button"
      :data-testid="key === 'any' ? `${testIdPrefix}-marked-only` : `${testIdPrefix}-marker-${key}`"
      :aria-pressed="modelValue === key"
      class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold transition-colors"
      :class="chipClass(key)"
      @click="emit('update:modelValue', modelValue === key ? '' : key)"
    >
      <Bookmark v-if="key === 'any'" class="h-3 w-3" aria-hidden="true" />
      <Star
        v-else-if="key === 'favorite'"
        class="h-3 w-3"
        :class="modelValue === key ? 'fill-amber-400 text-amber-500' : 'text-slate-400'"
        aria-hidden="true"
      />
      <span v-else class="h-1.5 w-1.5 rounded-full" :class="markerDotClass(key)" aria-hidden="true" />
      {{ chipLabel(key) }}
    </button>
    <button
      v-if="modelValue"
      type="button"
      :data-testid="`${testIdPrefix}-marker-clear`"
      :title="t('explorer.markerFilterClear')"
      :aria-label="t('explorer.markerFilterClear')"
      class="rounded-full border border-slate-300 bg-white p-0.5 text-slate-600 hover:bg-slate-100"
      @click="emit('update:modelValue', '')"
    >
      <X class="h-3 w-3" aria-hidden="true" />
    </button>
  </div>
</template>
