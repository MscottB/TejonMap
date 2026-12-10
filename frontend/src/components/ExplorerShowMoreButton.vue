<script setup lang="ts">
import { useI18n } from '../i18n'

defineProps<{
  shown: number
  total: number
  testId?: string
}>()

const emit = defineEmits<{
  (e: 'more'): void
}>()

const { t } = useI18n()
</script>

<template>
  <div v-if="total > shown" class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
    <span aria-live="polite">{{ t('explorer.showingCount', { shown, total }) }}</span>
    <button
      type="button"
      :data-testid="testId"
      class="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-tejon-navy hover:bg-slate-50 focus:border-tejon-emerald focus:outline-none"
      @click="emit('more')"
    >
      {{ t('explorer.showMoreBtn') }}
    </button>
  </div>
</template>
