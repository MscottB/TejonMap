<script setup lang="ts">
import { CheckCircle2 } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { AnnotationRecord, ColumnRecord } from '../types/api'

defineProps<{
  qualifiedObjectName: string
  objectAnnotations: AnnotationRecord[]
  columns: ColumnRecord[]
  objNoteDraft: string
  colNoteTarget: string
  colNoteDraft: string
  savingNote: boolean
  noteStatus: string | null
}>()

const emit = defineEmits<{
  (e: 'update:objNoteDraft', value: string): void
  (e: 'update:colNoteTarget', value: string): void
  (e: 'update:colNoteDraft', value: string): void
  (e: 'validate', ann: AnnotationRecord): void
  (e: 'save-object'): void
  (e: 'save-column'): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
    <h4 class="text-sm font-bold text-tejon-navy">{{ t('explorer.notesSectionTitle') }}</h4>
    <p class="mt-1 text-xs text-slate-600">
      {{ t('explorer.notesSectionDescBefore') }}<code class="font-mono">CASE WHEN / IF</code>{{ t('explorer.notesSectionDescAfter') }}
    </p>

    <div v-if="objectAnnotations.length > 0" class="mt-3 space-y-2">
      <div
        v-for="ann in objectAnnotations"
        :key="ann.id"
        class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs"
      >
        <div class="space-y-0.5">
          <div class="flex flex-wrap items-center gap-2">
            <span class="font-mono font-semibold text-tejon-navy">{{ ann.target_key }}</span>
            <span
              v-if="ann.source === 'ai_draft'"
              class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
            >
              {{ t('explorer.aiDraftBadge') }}
            </span>
            <span v-else class="rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-semibold text-emerald-800">
              {{ t('explorer.validatedBadge') }}
            </span>
          </div>
          <p class="text-slate-700">{{ ann.notes }}</p>
        </div>

        <button
          v-if="ann.source === 'ai_draft'"
          type="button"
          :data-testid="`validate-ann-${ann.id}`"
          :disabled="savingNote"
          class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E]"
          @click="emit('validate', ann)"
        >
          <CheckCircle2 class="h-3.5 w-3.5" aria-hidden="true" />
          {{ t('explorer.validateBtn') }}
        </button>
      </div>
    </div>

    <div class="mt-4 grid grid-cols-1 gap-3 md:grid-cols-2">
      <div class="space-y-2 rounded-lg border border-slate-200 p-3 text-xs">
        <label for="explorer-obj-note-input" class="block font-semibold text-slate-700">
          {{ t('explorer.objNoteLabel', { name: qualifiedObjectName }) }}
        </label>
        <textarea
          id="explorer-obj-note-input"
          :value="objNoteDraft"
          rows="2"
          data-testid="obj-note-input"
          class="w-full rounded border border-slate-300 p-2 text-xs focus:border-tejon-emerald focus:outline-none"
          :placeholder="t('explorer.objNotePlaceholder')"
          @input="emit('update:objNoteDraft', ($event.target as HTMLTextAreaElement).value)"
        />
        <button
          type="button"
          data-testid="obj-note-save-btn"
          :disabled="savingNote"
          class="rounded bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          @click="emit('save-object')"
        >
          {{ t('explorer.saveObjNoteBtn') }}
        </button>
      </div>

      <div class="space-y-2 rounded-lg border border-slate-200 p-3 text-xs">
        <label for="explorer-col-note-select" class="block font-semibold text-slate-700">
          {{ t('explorer.colNoteLabel') }}
        </label>
        <select
          id="explorer-col-note-select"
          :value="colNoteTarget"
          data-testid="col-note-select"
          class="w-full rounded border border-slate-300 px-2 py-1 text-xs"
          @change="emit('update:colNoteTarget', ($event.target as HTMLSelectElement).value)"
        >
          <option value="" disabled>{{ t('explorer.selectColumnOption') }}</option>
          <option v-for="col in columns" :key="col.id" :value="col.name">
            {{ col.name }}
          </option>
        </select>
        <input
          :value="colNoteDraft"
          data-testid="col-note-input"
          :aria-label="t('explorer.colNotePlaceholder')"
          :placeholder="t('explorer.colNotePlaceholder')"
          class="w-full rounded border border-slate-300 px-2.5 py-1.5 text-xs"
          @input="emit('update:colNoteDraft', ($event.target as HTMLInputElement).value)"
        />
        <button
          type="button"
          data-testid="col-note-save-btn"
          :disabled="savingNote || !colNoteTarget"
          class="rounded bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          @click="emit('save-column')"
        >
          {{ t('explorer.saveColNoteBtn') }}
        </button>
      </div>
    </div>

    <p v-if="noteStatus" class="mt-2 text-xs font-semibold text-tejon-emerald-dark">{{ noteStatus }}</p>
  </div>
</template>
