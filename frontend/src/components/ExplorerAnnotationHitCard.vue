<script setup lang="ts">
import { CheckCircle2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { AnnotationRecord } from '../types/api'

defineProps<{
  annotation: AnnotationRecord
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'validate', ann: AnnotationRecord): void
}>()

const { t } = useI18n()
</script>

<template>
  <div
    data-testid="selected-annotation-hit-card"
    class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
  >
    <div class="space-y-1">
      <div class="flex items-center gap-2">
        <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
          {{ annotation.target_kind }}
        </span>
        <span class="font-mono font-bold text-tejon-navy">{{ annotation.target_key }}</span>
        <span
          v-if="annotation.source === 'ai_draft'"
          class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
        >
          {{ t('explorer.aiDraftBadge') }}
        </span>
      </div>
      <p class="text-slate-700">{{ annotation.notes }}</p>
    </div>
    <button
      v-if="annotation.source === 'ai_draft'"
      type="button"
      :disabled="saving"
      class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E]"
      @click="emit('validate', annotation)"
    >
      <CheckCircle2 class="h-3.5 w-3.5" />
      {{ t('explorer.validateBtn') }}
    </button>
  </div>
</template>
