<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useModalA11y } from '../composables/useModalA11y'
import { api, type ApplicationRecord } from '../types/api'

const props = defineProps<{
  open: boolean
  initial?: ApplicationRecord | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', rec: ApplicationRecord): void
}>()

const { t } = useI18n()

const form = reactive({
  id: '',
  name: '',
  kind: 'application',
  environment: 'production',
  criticality: 'medium',
  lifecycle: 'active',
  owner: '',
  repo_url: '',
  tagsText: '',
  notes: '',
})

const saving = ref(false)
const error = ref<string | null>(null)

function syncFromProps(): void {
  error.value = null
  const src = props.initial
  if (src) {
    form.id = src.id
    form.name = src.name
    form.kind = src.kind || 'application'
    form.environment = src.environment || ''
    form.criticality = src.criticality || 'medium'
    form.lifecycle = src.lifecycle || 'active'
    form.owner = src.owner || ''
    form.repo_url = src.repo_url || ''
    form.tagsText = (src.tags ?? []).join(', ')
    form.notes = src.notes || ''
  } else {
    form.id = ''
    form.name = ''
    form.kind = 'application'
    form.environment = 'production'
    form.criticality = 'medium'
    form.lifecycle = 'active'
    form.owner = ''
    form.repo_url = ''
    form.tagsText = ''
    form.notes = ''
  }
}

watch(
  () => [props.open, props.initial],
  () => {
    if (props.open) syncFromProps()
  },
  { immediate: true }
)

async function handleSubmit(): Promise<void> {
  if (!form.name.trim()) {
    error.value = t('apps.form.nameRequired')
    return
  }
  saving.value = true
  error.value = null
  try {
    const tags = form.tagsText
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    const saved = await api.saveApplication({
      id: form.id || undefined,
      name: form.name.trim(),
      kind: form.kind,
      environment: form.environment,
      criticality: form.criticality,
      lifecycle: form.lifecycle,
      owner: form.owner.trim(),
      repo_url: form.repo_url.trim(),
      tags,
      notes: form.notes.trim(),
    })
    emit('saved', saved)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: dialogRef,
  dismissible: () => !saving.value,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    data-testid="app-form-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="app-form-modal-title"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    @click.self="!saving && emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="w-full max-w-xl rounded-2xl border border-slate-200 bg-white shadow-xl">
      <div class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
        <h2 id="app-form-modal-title" class="text-sm font-bold text-slate-900">
          {{ initial ? t('apps.form.editTitle') : t('apps.form.createTitle') }}
        </h2>
        <button
          type="button"
          class="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-700"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <form class="space-y-3.5 px-5 py-4 text-xs" @submit.prevent="handleSubmit">
        <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-3 py-2 text-red-700">
          {{ error }}
        </p>

        <div>
          <label for="app-form-name" class="block font-semibold text-slate-700">
            {{ t('apps.form.nameLabel') }} *
          </label>
          <input
            id="app-form-name"
            v-model="form.name"
            data-testid="app-form-name"
            type="text"
            required
            :placeholder="t('apps.form.namePlaceholder')"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="app-form-kind" class="block font-semibold text-slate-700">
              {{ t('apps.form.kindLabel') }}
            </label>
            <select
              id="app-form-kind"
              v-model="form.kind"
              data-testid="app-form-kind"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="application">{{ t('apps.kind.application') }}</option>
              <option value="platform">{{ t('apps.kind.platform') }}</option>
              <option value="service">{{ t('apps.kind.service') }}</option>
              <option value="integration">{{ t('apps.kind.integration') }}</option>
              <option value="reporting">{{ t('apps.kind.reporting') }}</option>
              <option value="other">{{ t('apps.kind.other') }}</option>
            </select>
          </div>

          <div>
            <label for="app-form-env" class="block font-semibold text-slate-700">
              {{ t('apps.form.envLabel') }}
            </label>
            <select
              id="app-form-env"
              v-model="form.environment"
              data-testid="app-form-env"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="">{{ t('apps.env.unspecified') }}</option>
              <option value="production">{{ t('apps.env.production') }}</option>
              <option value="staging">{{ t('apps.env.staging') }}</option>
              <option value="development">{{ t('apps.env.development') }}</option>
              <option value="legacy">{{ t('apps.env.legacy') }}</option>
              <option value="shared">{{ t('apps.env.shared') }}</option>
            </select>
          </div>

          <div>
            <label for="app-form-criticality" class="block font-semibold text-slate-700">
              {{ t('apps.form.criticalityLabel') }}
            </label>
            <select
              id="app-form-criticality"
              v-model="form.criticality"
              data-testid="app-form-criticality"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="critical">{{ t('apps.criticality.critical') }}</option>
              <option value="high">{{ t('apps.criticality.high') }}</option>
              <option value="medium">{{ t('apps.criticality.medium') }}</option>
              <option value="low">{{ t('apps.criticality.low') }}</option>
            </select>
          </div>

          <div>
            <label for="app-form-lifecycle" class="block font-semibold text-slate-700">
              {{ t('apps.form.lifecycleLabel') }}
            </label>
            <select
              id="app-form-lifecycle"
              v-model="form.lifecycle"
              data-testid="app-form-lifecycle"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            >
              <option value="active">{{ t('apps.lifecycle.active') }}</option>
              <option value="maintenance">{{ t('apps.lifecycle.maintenance') }}</option>
              <option value="deprecated">{{ t('apps.lifecycle.deprecated') }}</option>
              <option value="decommissioned">{{ t('apps.lifecycle.decommissioned') }}</option>
              <option value="planned">{{ t('apps.lifecycle.planned') }}</option>
            </select>
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label for="app-form-owner" class="block font-semibold text-slate-700">
              {{ t('apps.form.ownerLabel') }}
            </label>
            <input
              id="app-form-owner"
              v-model="form.owner"
              data-testid="app-form-owner"
              type="text"
              :placeholder="t('apps.form.ownerPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div>
            <label for="app-form-repo" class="block font-semibold text-slate-700">
              {{ t('apps.form.repoLabel') }}
            </label>
            <input
              id="app-form-repo"
              v-model="form.repo_url"
              data-testid="app-form-repo"
              type="text"
              :placeholder="t('apps.form.repoPlaceholder')"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
            />
          </div>
        </div>

        <div>
          <label for="app-form-tags" class="block font-semibold text-slate-700">
            {{ t('apps.form.tagsLabel') }}
          </label>
          <input
            id="app-form-tags"
            v-model="form.tagsText"
            data-testid="app-form-tags"
            type="text"
            :placeholder="t('apps.form.tagsPlaceholder')"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div>
          <label for="app-form-notes" class="block font-semibold text-slate-700">
            {{ t('apps.form.notesLabel') }}
          </label>
          <textarea
            id="app-form-notes"
            v-model="form.notes"
            data-testid="app-form-notes"
            rows="3"
            :placeholder="t('apps.form.notesPlaceholder')"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div class="flex justify-end gap-2 border-t border-slate-200 pt-3">
          <button
            type="button"
            class="rounded-lg border border-slate-300 px-3.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            data-testid="app-form-submit"
            :disabled="saving"
            class="rounded-lg bg-tejon-emerald px-4 py-1.5 font-semibold text-white hover:bg-emerald-600 disabled:opacity-50"
          >
            {{ saving ? t('common.saving') : t('common.save') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
