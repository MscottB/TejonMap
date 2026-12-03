<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { AlertOctagon, CheckCircle2, FileArchive, ShieldAlert } from 'lucide-vue-next'
import ConfirmDialog from './ConfirmDialog.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { api, type ConflictPolicy, type ImportPreview } from '../types/api'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported'): void
}>()

const { t } = useI18n()

const tab = ref<'export' | 'import'>('export')

const exportForm = reactive({
  exported_by: '',
  passphrase: '',
  anonymize_hosts: true,
})
const exporting = ref(false)
const exportResultPath = ref<string | null>(null)
const exportError = ref<string | null>(null)

const importForm = reactive({
  file_path: '',
  passphrase: '',
  policy: 'reject_downgrade' as ConflictPolicy,
})
const selectingFile = ref(false)
const previewing = ref(false)
const importing = ref(false)
const preview = ref<ImportPreview | null>(null)
const importError = ref<string | null>(null)
const importSuccess = ref(false)
const showForceConfirm = ref(false)
let previewSeq = 0

const busy = computed(() => exporting.value || selectingFile.value || previewing.value || importing.value)

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !busy.value && !showForceConfirm.value,
  onClose: () => emit('close'),
})

const selectedFileName = computed(() => {
  const raw = importForm.file_path.trim()
  if (!raw) return ''
  const parts = raw.split(/[\\/]/)
  return parts[parts.length - 1] || raw
})

watch(
  () => props.open,
  (isOpen) => {
    previewSeq++
    previewing.value = false
    selectingFile.value = false
    importing.value = false
    exporting.value = false
    exportForm.passphrase = ''
    importForm.passphrase = ''
    showForceConfirm.value = false
    if (!isOpen) {
      preview.value = null
      importError.value = null
      exportError.value = null
      return
    }
    exportResultPath.value = null
    exportError.value = null
    importForm.file_path = ''
    importForm.policy = 'reject_downgrade'
    preview.value = null
    importError.value = null
    importSuccess.value = false
  }
)

watch(
  () => importForm.passphrase,
  () => {
    previewSeq++
    previewing.value = false
    preview.value = null
    importSuccess.value = false
    showForceConfirm.value = false
  }
)

watch(
  () => importForm.policy,
  () => {
    showForceConfirm.value = false
  }
)

const isApplyBlocked = computed(() => {
  if (!preview.value) return true
  if (preview.value.status === 'no_changes') return true
  if (preview.value.status === 'downgrade_blocked' && importForm.policy === 'reject_downgrade') {
    return true
  }
  return false
})

async function handleExport(): Promise<void> {
  exporting.value = true
  exportError.value = null
  exportResultPath.value = null
  try {
    const outPath = await api.exportTeamBundle({
      exported_by: exportForm.exported_by,
      passphrase: exportForm.passphrase,
      anonymize_hosts: exportForm.anonymize_hosts,
    })
    if (outPath) {
      exportResultPath.value = outPath
      exportForm.passphrase = ''
    }
  } catch (err) {
    exportError.value = err instanceof Error ? err.message : String(err)
  } finally {
    exporting.value = false
  }
}

async function handleSelectBundleFile(): Promise<void> {
  selectingFile.value = true
  importError.value = null
  try {
    const chosen = await api.selectBundleFile()
    if (chosen) {
      previewSeq++
      previewing.value = false
      importForm.file_path = chosen
      preview.value = null
      importSuccess.value = false
    }
  } catch (err) {
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    selectingFile.value = false
  }
}

async function handlePreview(): Promise<void> {
  const seq = ++previewSeq
  previewing.value = true
  importError.value = null
  importSuccess.value = false
  try {
    const res = await api.previewTeamBundle(importForm.passphrase)
    if (seq !== previewSeq) return
    preview.value = res
  } catch (err) {
    if (seq !== previewSeq) return
    preview.value = null
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === previewSeq) {
      previewing.value = false
    }
  }
}

async function executeImport(): Promise<void> {
  if (!preview.value || isApplyBlocked.value) return
  importing.value = true
  importError.value = null
  try {
    preview.value = await api.importTeamBundle(
      importForm.passphrase,
      importForm.policy,
      preview.value.content_sha256
    )
    importForm.passphrase = ''
    showForceConfirm.value = false
    importSuccess.value = true
    emit('imported')
  } catch (err) {
    importError.value = err instanceof Error ? err.message : String(err)
    showForceConfirm.value = false
  } finally {
    importing.value = false
  }
}

function handleImport(): void {
  if (!preview.value || isApplyBlocked.value) return
  if (importForm.policy === 'force_overwrite') {
    showForceConfirm.value = true
    return
  }
  void executeImport()
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="bundle-modal-title"
    data-testid="bundle-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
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
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label for="bundle-exported-by" class="block text-xs font-semibold text-slate-700">{{ t('bundle.exportedByLabel') }}</label>
            <input
              id="bundle-exported-by"
              v-model="exportForm.exported_by"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              :placeholder="t('bundle.exportedByPlaceholder')"
            />
          </div>
          <div>
            <label for="bundle-export-passphrase" class="block text-xs font-semibold text-slate-700">{{ t('bundle.passphraseExportLabel') }}</label>
            <input
              id="bundle-export-passphrase"
              v-model="exportForm.passphrase"
              type="password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              :placeholder="t('bundle.passphraseExportPlaceholder')"
            />
          </div>
        </div>

        <label for="bundle-anonymize-checkbox" class="flex cursor-pointer items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-800">
          <input
            id="bundle-anonymize-checkbox"
            v-model="exportForm.anonymize_hosts"
            type="checkbox"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('bundle.anonymizeCheckbox') }}</span>
        </label>

        <p class="text-xs text-slate-500">
          {{ t('bundle.exportHintBefore') }} <span class="font-mono">.tejonbundle.json</span> {{ t('bundle.exportHintAfter') }}
        </p>

        <p v-if="exportError" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ exportError }}</p>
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

      <div v-else class="space-y-4 p-6 text-sm">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <label for="select-bundle-file-btn" class="block text-xs font-semibold text-slate-700">{{ t('bundle.fileLabel') }}</label>
            <div class="mt-1 flex flex-col gap-1.5">
              <button
                id="select-bundle-file-btn"
                type="button"
                data-testid="select-bundle-file-btn"
                :disabled="selectingFile || importing"
                class="w-full rounded-lg border border-slate-300 bg-slate-50 px-3 py-2 text-left text-xs font-semibold text-tejon-navy transition hover:bg-slate-100 disabled:opacity-50"
                @click="handleSelectBundleFile"
              >
                {{ selectingFile ? t('bundle.selectingFile') : t('bundle.selectFileBtn') }}
              </button>
              <p
                data-testid="bundle-selected-file"
                class="truncate text-xs"
                :class="selectedFileName ? 'font-mono text-slate-700' : 'text-slate-600'"
                :title="importForm.file_path || undefined"
              >
                {{ selectedFileName || t('bundle.noFileSelected') }}
              </p>
            </div>
          </div>
          <div>
            <label for="bundle-import-passphrase" class="block text-xs font-semibold text-slate-700">{{ t('bundle.passphraseImportLabel') }}</label>
            <input
              id="bundle-import-passphrase"
              v-model="importForm.passphrase"
              type="password"
              data-testid="bundle-import-passphrase"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="••••••••"
            />
          </div>
        </div>

        <div class="flex justify-end">
          <button
            type="button"
            data-testid="bundle-preview-btn"
            :disabled="previewing || !importForm.file_path.trim()"
            class="rounded-lg border border-tejon-navy bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            @click="handlePreview"
          >
            {{ previewing ? t('bundle.previewingBtn') : t('bundle.previewBtn') }}
          </button>
        </div>

        <div v-if="preview" class="space-y-3 rounded-lg border border-slate-200 bg-slate-50 p-4 text-xs">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="font-semibold text-slate-800">
              {{ t('bundle.authorLabel') }} {{ preview.exported_by || t('common.none') }} · SHA-256: <code class="font-mono">{{ preview.content_sha256.slice(0, 12) }}</code>
            </span>
            <span
              class="rounded-full px-2.5 py-0.5 font-semibold"
              :class="{
                'bg-emerald-100 text-emerald-800': preview.status === 'ready_to_merge',
                'bg-red-100 text-red-800': preview.status === 'downgrade_blocked',
                'bg-amber-100 text-amber-800': preview.status === 'no_changes',
              }"
            >
              {{ preview.status }}
            </span>
          </div>

          <div
            v-if="preview.status === 'downgrade_blocked' || preview.status === 'no_changes'"
            role="alert"
            data-testid="bundle-blocking-alert"
            class="flex items-start gap-2.5 rounded-lg border p-3"
            :class="
              preview.status === 'downgrade_blocked'
                ? 'border-red-300 bg-red-50 text-red-900'
                : 'border-amber-300 bg-amber-50 text-amber-900'
            "
          >
            <component
              :is="preview.status === 'downgrade_blocked' ? AlertOctagon : ShieldAlert"
              class="mt-0.5 h-4 w-4 shrink-0"
            />
            <div class="space-y-1">
              <p class="font-semibold">
                {{
                  preview.status === 'downgrade_blocked'
                    ? `${t('bundle.blockedDowngradePrefix')} ${preview.blocked_reason || t('bundle.blockedDowngradeDefault')}`
                    : t('bundle.noChangesMsg')
                }}
              </p>
              <ul v-if="preview.conflicts?.length" class="list-disc space-y-1 pl-4">
                <li v-for="(c, i) in preview.conflicts" :key="`${c.target_key}-${i}`">
                  <strong>{{ c.entity_kind }}</strong> ({{ c.target_key }}): {{ t('bundle.conflictLocalVsBundle', { local: c.local_timestamp, bundle: c.bundle_timestamp }) }} — {{ c.reason }}
                </li>
              </ul>
            </div>
          </div>

          <div v-if="preview.status !== 'no_changes'" class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffServers') }}: +{{ preview.diff_summary.servers_added }} / ~{{ preview.diff_summary.servers_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffObjects') }}: +{{ preview.diff_summary.objects_added }} / ~{{ preview.diff_summary.objects_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffRoutines') }}: +{{ preview.diff_summary.routines_added }} / ~{{ preview.diff_summary.routines_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffAnnotations') }}: +{{ preview.diff_summary.annotations_added }} / ~{{ preview.diff_summary.annotations_updated }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffManualLinks') }}: +{{ preview.diff_summary.manual_links_added }}
            </div>
            <div class="rounded bg-white p-2 border border-slate-200">
              {{ t('bundle.diffPresets') }}: +{{ preview.diff_summary.presets_added }}
            </div>
          </div>

          <div v-if="preview.status !== 'no_changes'">
            <label for="bundle-policy-select" class="block font-semibold text-slate-700">{{ t('bundle.policyLabel') }}</label>
            <select
              id="bundle-policy-select"
              v-model="importForm.policy"
              data-testid="bundle-policy-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="reject_downgrade">{{ t('bundle.policyReject') }}</option>
              <option value="keep_newer">{{ t('bundle.policyKeepNewer') }}</option>
              <option value="force_overwrite">{{ t('bundle.policyForce') }}</option>
            </select>
          </div>
        </div>

        <p v-if="importError" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ importError }}</p>
        <p v-if="importSuccess" class="flex items-center gap-1.5 rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          <CheckCircle2 class="h-4 w-4 text-tejon-emerald" />
          {{ t('bundle.importSuccess') }}
        </p>

        <div class="flex justify-end gap-2 border-t border-slate-200 pt-4">
          <button
            type="button"
            :disabled="busy"
            class="rounded-lg border border-slate-300 px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="emit('close')"
          >
            {{ t('common.close') }}
          </button>
          <button
            type="button"
            data-testid="bundle-apply-btn"
            :disabled="isApplyBlocked || importing"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-50"
            @click="handleImport"
          >
            {{ importing ? t('bundle.importingBtn') : t('bundle.applyImportBtn') }}
          </button>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="showForceConfirm"
      :title="t('bundle.forceOverwriteTitle')"
      :message="t('bundle.forceOverwriteBody')"
      :confirm-label="t('bundle.forceOverwriteConfirmBtn')"
      :loading="importing"
      variant="danger"
      test-id="bundle-force-confirm-modal"
      confirm-test-id="bundle-force-confirm-btn"
      cancel-test-id="bundle-force-cancel-btn"
      @confirm="executeImport"
      @cancel="showForceConfirm = false"
    />
  </div>
</template>
