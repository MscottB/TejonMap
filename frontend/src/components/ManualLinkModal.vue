<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Link2 } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import type { BindManualLinkRequest, GraphNode } from '../types/api'

export interface ServerOption {
  id: string
  label: string
  databases: Array<{ id: string; name: string }>
}

const props = defineProps<{
  open: boolean
  unmappedNode: GraphNode | null
  servers: ServerOption[]
  saving?: boolean
  error?: string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', req: BindManualLinkRequest): void
}>()

const { t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open && Boolean(props.unmappedNode),
  containerRef: modalRef,
  dismissible: () => !props.saving,
  onClose: () => emit('close'),
})

const form = reactive({
  target_server_id: '',
  target_database_id: '',
  label: '',
  notes: '',
})

const sourceServerId = computed(() => {
  const raw = props.unmappedNode?.data?.source_server_id
  return typeof raw === 'string' ? raw : ''
})

const externalLinkId = computed(() => {
  const raw = props.unmappedNode?.data?.link_id
  return typeof raw === 'string' ? raw : ''
})

const availableDatabases = computed(() => {
  const srv = props.servers.find((s) => s.id === form.target_server_id)
  return srv?.databases ?? []
})

watch(
  () => [props.open, props.unmappedNode] as const,
  ([isOpen, node]) => {
    if (!isOpen || !node) return
    const candidates = props.servers.filter((s) => s.id !== sourceServerId.value)
    form.target_server_id = candidates[0]?.id ?? props.servers[0]?.id ?? ''
    form.target_database_id = ''
    form.label = node.label || ''
    form.notes = ''
  },
  { immediate: true }
)

watch(
  () => form.target_server_id,
  () => {
    if (!availableDatabases.value.some((db) => db.id === form.target_database_id)) {
      form.target_database_id = ''
    }
  }
)

function handleSubmit(): void {
  if (!props.unmappedNode || !form.target_server_id) return
  emit('save', {
    id: '',
    external_link_id: externalLinkId.value,
    source_server_id: sourceServerId.value,
    target_server_id: form.target_server_id,
    target_database_id: form.target_database_id,
    label: form.label.trim() || props.unmappedNode.label,
    notes: form.notes.trim(),
  })
}
</script>

<template>
  <div
    v-if="open && unmappedNode"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="manual-link-modal-title"
    data-testid="manual-link-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <form
      class="w-full max-w-lg rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="handleSubmit"
    >
      <div class="flex items-center justify-between rounded-t-xl border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <Link2 class="h-5 w-5 text-tejon-emerald" />
          <div>
            <h2 id="manual-link-modal-title" class="text-base font-semibold">{{ t('manualLink.title') }}</h2>
            <p class="text-xs text-slate-300">
              {{ t('manualLink.subtitle', { label: unmappedNode.label }) }}
            </p>
          </div>
        </div>
        <button
          type="button"
          :disabled="saving"
          class="text-xs text-slate-300 hover:text-white disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="space-y-4 p-6 text-sm">
        <div class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-700">
          <p><span class="font-semibold">{{ t('manualLink.detectedOrigin') }}</span> {{ unmappedNode.data?.target_raw || unmappedNode.label }}</p>
          <p v-if="unmappedNode.data?.target_host">
            <span class="font-semibold">{{ t('manualLink.targetHost') }}</span> {{ unmappedNode.data.target_host }}
            <span v-if="unmappedNode.data?.target_db"> · {{ t('manualLink.dbAbbrev') }} {{ unmappedNode.data.target_db }}</span>
          </p>
        </div>

        <div>
          <label for="manual-link-target-server" class="block text-xs font-semibold text-slate-700">{{ t('manualLink.targetServerLabel') }}</label>
          <select
            id="manual-link-target-server"
            v-model="form.target_server_id"
            required
            data-testid="manual-link-target-server"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
          >
            <option value="" disabled>{{ t('manualLink.selectServerOption') }}</option>
            <option v-for="srv in servers" :key="srv.id" :value="srv.id">
              {{ srv.label }}
            </option>
          </select>
        </div>

        <div>
          <label for="manual-link-target-db" class="block text-xs font-semibold text-slate-700">{{ t('manualLink.targetDbLabel') }}</label>
          <select
            id="manual-link-target-db"
            v-model="form.target_database_id"
            data-testid="manual-link-target-db"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
          >
            <option value="">{{ t('manualLink.serverOnlyOption') }}</option>
            <option v-for="db in availableDatabases" :key="db.id" :value="db.id">
              {{ db.name }}
            </option>
          </select>
        </div>

        <div>
          <label for="manual-link-label" class="block text-xs font-semibold text-slate-700">{{ t('manualLink.linkLabel') }}</label>
          <input
            id="manual-link-label"
            v-model="form.label"
            data-testid="manual-link-label"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('manualLink.linkPlaceholder')"
          />
        </div>

        <div>
          <label for="manual-link-notes" class="block text-xs font-semibold text-slate-700">{{ t('manualLink.notesLabel') }}</label>
          <textarea
            id="manual-link-notes"
            v-model="form.notes"
            rows="2"
            data-testid="manual-link-notes"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('manualLink.notesPlaceholder')"
          />
        </div>

        <p v-if="error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ error }}</p>
      </div>

      <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          :disabled="saving"
          class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          data-testid="manual-link-save-btn"
          :disabled="saving || !form.target_server_id"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        >
          {{ saving ? t('manualLink.savingBtn') : t('manualLink.saveBtn') }}
        </button>
      </div>
    </form>
  </div>
</template>
