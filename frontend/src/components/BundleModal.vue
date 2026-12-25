<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { FileArchive, Lock } from 'lucide-vue-next'
import BundleImportPanel from './BundleImportPanel.vue'
import PolicyBanner from './PolicyBanner.vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { api } from '../types/api'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported', switchedWorkspace: boolean): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const serversStore = useServersStore()
const enterprisePolicy = useEnterprisePolicy()
const enforceHostRedaction = computed(() => enterprisePolicy.value.enforce_host_redaction)

const tab = ref<'export' | 'import'>('export')

const exportForm = reactive({
  exported_by: '',
  passphrase: '',
  confirm_passphrase: '',
  anonymize_hosts: true,
  include_baselines: true,
})
const exporting = ref(false)
const exportResultPath = ref<string | null>(null)
const exportError = ref<string | null>(null)
const importPanelBusy = ref(false)
const importConfirmOpen = ref(false)

const busy = computed(() => exporting.value || importPanelBusy.value)
const activeWorkspaceName = computed(
  () => appStore.activeWorkspace?.name || appStore.status.active_workspace_name || t('workspace.defaultName')
)

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open && !appStore.unsavedPromptActive,
  containerRef: modalRef,
  dismissible: () => !busy.value && !importConfirmOpen.value,
  onClose: () => emit('close'),
})

watch(
  () => [props.open, enforceHostRedaction.value, exportForm.anonymize_hosts] as const,
  ([isOpen, enforced, anonymize], prev) => {
    const prevOpen = prev?.[0]
    if (isOpen !== prevOpen) {
      exporting.value = false
      exportForm.passphrase = ''
      exportForm.confirm_passphrase = ''
      importPanelBusy.value = false
      importConfirmOpen.value = false
      exportError.value = null
      if (isOpen) {
        exportResultPath.value = null
      }
    }
    if (enforced && !anonymize) {
      exportForm.anonymize_hosts = true
    }
  },
  { immediate: true }
)

async function handleExport(): Promise<void> {
  exportError.value = null
  exportResultPath.value = null
  const pass = exportForm.passphrase
  if (!pass.trim() || [...pass].length < 8) {
    exportError.value = t('bundle.passphraseMinErr')
    return
  }
  if (pass !== exportForm.confirm_passphrase) {
    exportError.value = t('bundle.passphraseMismatchErr')
    return
  }

  exporting.value = true
  try {
    const outPath = await api.exportTeamBundle({
      exported_by: exportForm.exported_by,
      passphrase: pass,
      anonymize_hosts: enforceHostRedaction.value ? true : exportForm.anonymize_hosts,
      include_baselines: exportForm.include_baselines,
    })
    if (outPath) {
      exportResultPath.value = outPath
      exportForm.passphrase = ''
      exportForm.confirm_passphrase = ''
    }
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    v-show="!appStore.unsavedPromptActive"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="bundle-modal-title"
    data-testid="bundle-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
  >
    <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <FileArchive class="h-5 w-5 text-tejon-emerald" />
          <div>
            <h2 id="bundle-modal-title" class="text-base font-semibold">{{ t('bundle.title') }}</h2>
            <p class="text-xs text-slate-300">{{ t('bundle.subtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          :disabled="busy"
          class="text-xs text-slate-300 hover:text-white disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="flex border-b border-slate-200 bg-slate-50 px-6">
        <button
          type="button"
          data-testid="bundle-tab-export"
          :disabled="busy"
          class="border-b-2 px-4 py-2.5 text-xs font-semibold transition disabled:opacity-50"
          :class="
            tab === 'export'
              ? 'border-tejon-emerald text-tejon-navy'
              : 'border-transparent text-slate-500 hover:text-slate-800'
          "
          @click="tab = 'export'"
        >
          {{ t('bundle.exportTab') }}
        </button>
        <button
          type="button"
          data-testid="bundle-tab-import"
          :disabled="busy"
          class="border-b-2 px-4 py-2.5 text-xs font-semibold transition disabled:opacity-50"
          :class="
            tab === 'import'
              ? 'border-tejon-emerald text-tejon-navy'
              : 'border-transparent text-slate-500 hover:text-slate-800'
          "
          @click="tab = 'import'"
        >
          {{ t('bundle.importTab') }}
        </button>
      </div>

      <form v-if="tab === 'export'" class="space-y-4 p-6 text-sm" @submit.prevent="handleExport">
        <p class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs font-medium text-slate-700">
          {{ t('bundle.targetWorkspaceHint', { name: activeWorkspaceName }) }}
        </p>

        <div>
          <label for="bundle-exported-by" class="block text-xs font-semibold text-slate-700">{{ t('bundle.exportedByLabel') }}</label>
          <input
            id="bundle-exported-by"
            v-model="exportForm.exported_by"
            data-testid="bundle-exported-by"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('bundle.exportedByPlaceholder')"
          />
        </div>

        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label for="bundle-export-passphrase" class="block text-xs font-semibold text-slate-700">{{ t('bundle.passphraseExportLabel') }}</label>
            <input
              id="bundle-export-passphrase"
              v-model="exportForm.passphrase"
              data-testid="bundle-export-passphrase"
              type="password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              :placeholder="t('bundle.passphraseExportPlaceholder')"
            />
          </div>
          <div>
            <label for="bundle-export-passphrase-confirm" class="block text-xs font-semibold text-slate-700">{{ t('bundle.passphraseConfirmLabel') }}</label>
            <input
              id="bundle-export-passphrase-confirm"
              v-model="exportForm.confirm_passphrase"
              data-testid="bundle-export-passphrase-confirm"
              type="password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              :placeholder="t('bundle.passphraseConfirmPlaceholder')"
            />
          </div>
        </div>

        <div class="flex items-start gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 p-3 text-xs text-emerald-950">
          <Lock class="mt-0.5 h-4 w-4 shrink-0 text-tejon-emerald-dark" />
          <span>{{ t('bundle.encryptionNotice') }}</span>
        </div>

        <PolicyBanner
          v-if="enforceHostRedaction"
          test-id="bundle-redaction-policy-banner"
          :message="t('bundle.redactionPolicyBanner')"
        />

        <label
          for="bundle-anonymize-checkbox"
          class="flex items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-800"
          :class="enforceHostRedaction ? 'cursor-not-allowed opacity-75' : 'cursor-pointer'"
        >
          <input
            id="bundle-anonymize-checkbox"
            v-model="exportForm.anonymize_hosts"
            type="checkbox"
            :disabled="enforceHostRedaction"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald disabled:cursor-not-allowed"
          />
          <span>{{ t('bundle.anonymizeCheckbox') }}</span>
        </label>

        <label
          for="bundle-include-baselines-checkbox"
          class="flex cursor-pointer items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-800"
        >
          <input
            id="bundle-include-baselines-checkbox"
            v-model="exportForm.include_baselines"
            data-testid="bundle-include-baselines"
            type="checkbox"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('bundle.includeBaselinesCheckbox') }}</span>
        </label>

        <p class="text-xs text-slate-500">
          {{ t('bundle.exportHintBefore') }} <span class="font-mono">.tejonmap</span> {{ t('bundle.exportHintAfter') }}
        </p>

        <p v-if="exportError" data-testid="bundle-export-error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ exportError }}</p>
        <p v-if="exportResultPath" class="rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          {{ t('bundle.exportedAt') }} <span class="font-mono">{{ exportResultPath }}</span>
        </p>

        <div class="flex justify-end">
          <button
            type="submit"
            data-testid="bundle-export-btn"
            :disabled="exporting"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          >
            {{ exporting ? t('bundle.exportingBtn') : t('bundle.exportBtn') }}
          </button>
        </div>
      </form>

      <BundleImportPanel
        v-else
        :open="open"
        :active-workspace-name="activeWorkspaceName"
        :local-servers="serversStore.servers"
        @close="emit('close')"
        @imported="emit('imported', $event)"
        @busy-change="importPanelBusy = $event"
        @confirm-open-change="importConfirmOpen = $event"
      />
    </div>
  </div>
</template>
