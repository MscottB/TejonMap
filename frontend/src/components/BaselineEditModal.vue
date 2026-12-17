<script setup lang="ts">
import { Lock, X } from 'lucide-vue-next'
import { ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useModalA11y } from '../composables/useModalA11y'
import { api, type BaselineCategory, type BaselineRecord } from '../types/api'
import { BASELINE_CATEGORIES, baselineCategoryKey } from '../utils/baselines'

const props = defineProps<{
  baseline: BaselineRecord | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'updated', baseline: BaselineRecord): void
}>()

const { t } = useI18n()

const label = ref('')
const category = ref<BaselineCategory>('manual')
const notes = ref('')
const saving = ref(false)
const error = ref<string | null>(null)

watch(
  () => props.baseline,
  (rec) => {
    error.value = null
    if (!rec) return
    label.value = rec.label
    category.value = (BASELINE_CATEGORIES.includes(rec.category as BaselineCategory)
      ? rec.category
      : 'manual') as BaselineCategory
    notes.value = rec.notes || ''
  },
  { immediate: true }
)

async function handleSave(): Promise<void> {
  if (!props.baseline || !label.value.trim()) return
  saving.value = true
  error.value = null
  try {
    const updated = await api.updateDatabaseBaselineMeta({
      id: props.baseline.id,
      label: label.value.trim(),
      category: category.value,
      notes: notes.value.trim(),
    })
    emit('updated', updated)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => Boolean(props.baseline),
  containerRef: dialogRef,
  dismissible: () => !saving.value,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="baseline"
    data-testid="baseline-edit-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
    role="dialog"
    aria-modal="true"
    aria-labelledby="baseline-edit-modal-title"
    @click.self="!saving && emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="w-full max-w-md rounded-2xl border border-slate-200 bg-white shadow-2xl">
      <header class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
        <h3 id="baseline-edit-modal-title" class="text-sm font-bold text-tejon-navy">{{ t('history.editTitle') }}</h3>
        <button
          type="button"
          class="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
          :disabled="saving"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <form class="space-y-3.5 px-5 py-4 text-xs" @submit.prevent="handleSave">
        <div class="flex items-start gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-[11px] text-amber-950">
          <Lock class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-700" />
          <p>{{ t('history.editImmutableNotice') }}</p>
        </div>

        <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-red-700">
          {{ error }}
        </p>

        <label class="block space-y-1">
          <span class="font-semibold text-slate-700">{{ t('history.labelField') }}</span>
          <input
            v-model="label"
            type="text"
            data-testid="baseline-edit-label"
            required
            :disabled="saving"
            class="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </label>

        <label class="block space-y-1">
          <span class="font-semibold text-slate-700">{{ t('history.categoryField') }}</span>
          <select
            v-model="category"
            data-testid="baseline-edit-category"
            :disabled="saving"
            class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          >
            <option v-for="cat in BASELINE_CATEGORIES" :key="cat" :value="cat">
              {{ t(baselineCategoryKey(cat) as never) }}
            </option>
          </select>
        </label>

        <label class="block space-y-1">
          <span class="font-semibold text-slate-700">{{ t('history.notesField') }}</span>
          <textarea
            v-model="notes"
            data-testid="baseline-edit-notes"
            rows="3"
            :disabled="saving"
            class="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </label>

        <footer class="flex items-center justify-end gap-2 border-t border-slate-200 pt-3">
          <button
            type="button"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
            :disabled="saving"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            data-testid="baseline-edit-submit"
            :disabled="saving || !label.trim()"
            class="rounded-lg bg-tejon-navy px-4 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          >
            {{ saving ? t('common.saving') : t('history.saveMetaBtn') }}
          </button>
        </footer>
      </form>
    </div>
  </div>
</template>
