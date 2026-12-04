<script setup lang="ts">
import { Bookmark, Trash2 } from 'lucide-vue-next'
import { ref } from 'vue'
import { useI18n } from '../i18n'
import type { ContextPresetRecord } from '../types/api'

defineProps<{
  presets: ContextPresetRecord[]
  saving: boolean
}>()

const emit = defineEmits<{
  (e: 'save', name: string): void
  (e: 'apply', preset: ContextPresetRecord): void
  (e: 'delete', id: string): void
}>()

const { t } = useI18n()
const presetName = ref('')

function submitSave(): void {
  const name = presetName.value.trim()
  if (!name) return
  emit('save', name)
  presetName.value = ''
}
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
    <div class="flex items-center gap-2">
      <Bookmark class="h-4 w-4 text-tejon-emerald" />
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.presetsTitle') }}</h3>
    </div>

    <div class="flex gap-2">
      <input
        v-model="presetName"
        data-testid="preset-name-input"
        :placeholder="t('context.presetPlaceholder')"
        class="flex-1 rounded border border-slate-300 px-2.5 py-1.5 text-xs"
      />
      <button
        type="button"
        data-testid="save-preset-btn"
        :disabled="saving || !presetName.trim()"
        class="rounded bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
        @click="submitSave"
      >
        {{ t('common.save') }}
      </button>
    </div>

    <div v-if="presets.length > 0" class="space-y-1.5">
      <div
        v-for="p in presets"
        :key="p.id"
        class="flex items-center justify-between rounded border border-slate-200 px-2.5 py-1.5"
      >
        <button
          type="button"
          :data-testid="`apply-preset-${p.id}`"
          class="text-left font-medium text-tejon-navy hover:text-tejon-emerald"
          @click="emit('apply', p)"
        >
          {{ p.name }} <span class="text-[10px] text-slate-600">({{ p.format }})</span>
        </button>
        <button
          type="button"
          :data-testid="`delete-preset-${p.id}`"
          :aria-label="`${t('context.deletePresetTitle')}: ${p.name}`"
          class="text-slate-600 hover:text-red-700"
          @click="emit('delete', p.id)"
        >
          <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  </div>
</template>
