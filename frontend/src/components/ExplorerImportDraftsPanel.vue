<script setup lang="ts">
import { useI18n } from '../i18n'

const modelValue = defineModel<string>({ required: true })

defineProps<{
  importingDrafts: boolean
  importedCount: number | null
}>()

const emit = defineEmits<{
  (e: 'apply'): void
}>()

const { t } = useI18n()
</script>

<template>
  <div class="space-y-3 rounded-xl border border-indigo-200 bg-indigo-50/40 p-4 text-xs">
    <p class="font-semibold text-tejon-navy">
      {{ t('explorer.importDraftsHint') }}
    </p>
    <textarea
      v-model="modelValue"
      rows="4"
      data-testid="import-drafts-textarea"
      class="w-full rounded-lg border border-slate-300 bg-white p-2.5 font-mono text-xs focus:border-tejon-emerald focus:outline-none"
      placeholder='[{"target_kind":"column","target_key":"dbo.Orders.Status","notes":"Derivado por sp_CloseOrder"}]'
    />
    <div class="flex items-center gap-3">
      <button
        type="button"
        data-testid="import-drafts-btn"
        :disabled="importingDrafts"
        class="rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        @click="emit('apply')"
      >
        {{ importingDrafts ? t('explorer.importingDrafts') : t('explorer.importDraftsApply') }}
      </button>
      <span v-if="importedCount !== null" class="font-medium text-emerald-700">
        {{ t('explorer.importedCount', { count: importedCount }) }}
      </span>
    </div>
  </div>
</template>
