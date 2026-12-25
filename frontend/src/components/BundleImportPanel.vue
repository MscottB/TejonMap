<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { AlertOctagon, CheckCircle2, Layers, ShieldAlert } from 'lucide-vue-next'
import ConfirmDialog from './ConfirmDialog.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import {
  api,
  type AnnotationStrategy,
  type BundleImportMode,
  type ConflictPolicy,
  type ImportPreview,
  type ServerView,
} from '../types/api'

const props = defineProps<{
  open: boolean
  activeWorkspaceName: string
  localServers: ServerView[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'imported', switchedWorkspace: boolean): void
  (e: 'busy-change', busy: boolean): void
  (e: 'confirm-open-change', open: boolean): void
}>()

const { t } = useI18n()
const appStore = useAppStore()

const form = reactive({
  file_path: '',
  passphrase: '',
  import_mode: 'merge' as BundleImportMode,
  workspace_name: '',
  policy: 'reject_downgrade' as ConflictPolicy,
  annotation_strategy: 'combine' as AnnotationStrategy,
})
const serverMapping = ref<Record<string, string>>({})
const selectingFile = ref(false)
const previewing = ref(false)
const importing = ref(false)
const preview = ref<ImportPreview | null>(null)
const importError = ref<string | null>(null)
const importSuccessMsg = ref<string | null>(null)
const showForceConfirm = ref(false)
let previewSeq = 0
let clearingAfterImport = false

const busy = computed(() => selectingFile.value || previewing.value || importing.value)
watch(busy, (val) => emit('busy-change', val))
watch(showForceConfirm, (val) => emit('confirm-open-change', val))

const selectedFileName = computed(() => {
  const raw = form.file_path.trim()
  if (!raw) return ''
  const parts = raw.split(/[\\/]/)
  return parts[parts.length - 1] || raw
})

function resetState(): void {
  previewSeq++
  previewing.value = false
  selectingFile.value = false
  importing.value = false
  form.passphrase = ''
  form.import_mode = 'merge'
  form.workspace_name = ''
  form.policy = 'reject_downgrade'
  form.annotation_strategy = 'combine'
  serverMapping.value = {}
  showForceConfirm.value = false
  preview.value = null
  importError.value = null
  importSuccessMsg.value = null
}

watch(
  () => props.open,
  (isOpen) => {
    resetState()
    if (isOpen) {
      form.file_path = ''
    }
  }
)

watch(
  () => form.passphrase,
  () => {
    if (clearingAfterImport) return
    previewSeq++
    previewing.value = false
    preview.value = null
    importSuccessMsg.value = null
    showForceConfirm.value = false
  }
)

watch(
  () => [form.policy, form.import_mode],
  () => {
    showForceConfirm.value = false
  }
)

const isApplyBlocked = computed(() => {
  if (!preview.value) return true
  if (form.import_mode === 'separate_workspace') {
    return !form.workspace_name.trim()
  }
  if (preview.value.status === 'no_changes') return true
  if (preview.value.status === 'downgrade_blocked' && form.policy === 'reject_downgrade') {
    return true
  }
  return false
})

function matchReasonLabel(reason: string): string {
  switch (reason) {
    case 'exact_id':
      return t('bundle.serverMatchExactId')
    case 'endpoint':
      return t('bundle.serverMatchEndpoint')
    case 'databases':
      return t('bundle.serverMatchDatabases')
    case 'name':
      return t('bundle.serverMatchName')
    default:
      return t('bundle.serverMatchNew')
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
      form.file_path = chosen
      preview.value = null
      serverMapping.value = {}
      importSuccessMsg.value = null
    }
  } catch (err) {
    importError.value = err instanceof Error ? err.message : String(err)
  } finally {
    selectingFile.value = false
  }
}

async function runPreview(useExplicitMapping: boolean): Promise<void> {
  const seq = ++previewSeq
  previewing.value = true
  importError.value = null
  importSuccessMsg.value = null
  try {
    const res = await api.previewTeamBundle({
      passphrase: form.passphrase,
      annotation_strategy: form.annotation_strategy,
      ...(useExplicitMapping ? { server_mapping: { ...serverMapping.value } } : {}),
    })
    if (seq !== previewSeq) return
    preview.value = res
    if (!useExplicitMapping) {
      const nextMap: Record<string, string> = {}
      for (const m of res.server_matches ?? []) {
        nextMap[m.bundle_server_id] = m.suggested_local_server_id || ''
      }
      serverMapping.value = nextMap
    }
    if (!form.workspace_name.trim()) {
      const datePart = (res.exported_at || '').slice(0, 10)
      const baseFile = selectedFileName.value.replace(/\.tejonmap$/i, '')
      form.workspace_name = res.exported_by
        ? `${res.exported_by}${datePart ? ` (${datePart})` : ''}`
        : baseFile || 'TejonMap'
    }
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

function handlePreview(): void {
  void runPreview(false)
}

function handleMappingOrStrategyChange(): void {
  if (!preview.value || !form.passphrase) return
  void runPreview(true)
}

async function executeImport(): Promise<void> {
  if (!preview.value || isApplyBlocked.value) return
  importing.value = true
  importError.value = null
  try {
    const res = await api.importTeamBundle({
      passphrase: form.passphrase,
      expected_sha256: preview.value.content_sha256,
      import_mode: form.import_mode,
      workspace_name: form.import_mode === 'separate_workspace' ? form.workspace_name.trim() : undefined,
      policy: form.import_mode === 'merge' ? form.policy : undefined,
      annotation_strategy: form.import_mode === 'merge' ? form.annotation_strategy : undefined,
      server_mapping:
        form.import_mode === 'merge' && preview.value.server_matches?.length
          ? { ...serverMapping.value }
          : undefined,
    })
    preview.value = res.preview
    clearingAfterImport = true
    form.passphrase = ''
    await nextTick()
    clearingAfterImport = false
    showForceConfirm.value = false
    importSuccessMsg.value = res.switched_workspace
      ? t('bundle.importWorkspaceSuccess', { name: res.workspace?.name || form.workspace_name })
      : t('bundle.importSuccess')
    emit('imported', res.switched_workspace)
  } catch (err) {
    clearingAfterImport = false
    importError.value = err instanceof Error ? err.message : String(err)
    showForceConfirm.value = false
  } finally {
    importing.value = false
  }
}

function handleImport(): void {
  if (!preview.value || isApplyBlocked.value) return
  if (form.import_mode === 'separate_workspace') {
    appStore.runWithUnsavedGuard(() => executeImport())
    return
  }
  if (form.import_mode === 'merge' && form.policy === 'force_overwrite') {
    showForceConfirm.value = true
    return
  }
  void executeImport()
}
</script>

<template>
  <div class="space-y-4 p-6 text-sm">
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
            :title="form.file_path || undefined"
          >
            {{ selectedFileName || t('bundle.noFileSelected') }}
          </p>
        </div>
      </div>
      <div>
        <label for="bundle-import-passphrase" class="block text-xs font-semibold text-slate-700">{{ t('bundle.passphraseImportLabel') }}</label>
        <input
          id="bundle-import-passphrase"
          v-model="form.passphrase"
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
        :disabled="previewing || !form.file_path.trim() || !form.passphrase"
        class="rounded-lg border border-tejon-navy bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
        @click="handlePreview"
      >
        {{ previewing ? t('bundle.previewingBtn') : t('bundle.previewBtn') }}
      </button>
    </div>

    <div v-if="preview" class="space-y-4 rounded-lg border border-slate-200 bg-slate-50 p-4 text-xs">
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

      <div v-if="preview.package_summary" class="space-y-1.5">
        <p class="font-semibold text-slate-700">{{ t('bundle.packageSummaryTitle') }}</p>
        <div class="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffServers') }}: {{ preview.package_summary.servers }}</div>
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffObjects') }}: {{ preview.package_summary.objects }}</div>
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffRoutines') }}: {{ preview.package_summary.routines }}</div>
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffAnnotations') }}: {{ preview.package_summary.annotations }}</div>
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffBookmarks') }}: {{ preview.package_summary.bookmarks }}</div>
          <div class="rounded border border-slate-200 bg-white px-2 py-1">{{ t('bundle.diffSavedQueries') }}: {{ preview.package_summary.saved_queries }}</div>
          <div
            v-if="(preview.package_summary.baselines ?? 0) > 0"
            data-testid="bundle-summary-baselines"
            class="rounded border border-emerald-200 bg-emerald-50/70 px-2 py-1 font-semibold text-emerald-900"
          >
            {{ t('bundle.diffBaselines') }}: {{ preview.package_summary.baselines }}
          </div>
          <div
            v-if="(preview.package_summary.applications ?? 0) > 0"
            data-testid="bundle-summary-applications"
            class="rounded border border-indigo-200 bg-indigo-50/70 px-2 py-1 font-semibold text-indigo-900"
          >
            {{ t('bundle.diffApplications') }}: {{ preview.package_summary.applications }}
          </div>
        </div>
      </div>

      <div class="space-y-2">
        <p class="font-semibold text-slate-800">{{ t('bundle.importModeLabel') }}</p>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <label
            data-testid="bundle-mode-merge-card"
            class="flex cursor-pointer items-start gap-2.5 rounded-lg border p-3 transition"
            :class="form.import_mode === 'merge' ? 'border-tejon-emerald bg-emerald-50/70' : 'border-slate-200 bg-white hover:bg-slate-50'"
          >
            <input
              v-model="form.import_mode"
              data-testid="bundle-mode-merge"
              type="radio"
              value="merge"
              class="mt-0.5 text-tejon-emerald focus:ring-tejon-emerald"
            />
            <div>
              <p class="font-semibold text-slate-900">{{ t('bundle.modeMergeTitle', { name: activeWorkspaceName }) }}</p>
              <p class="mt-0.5 text-[11px] text-slate-600">{{ t('bundle.modeMergeDesc') }}</p>
            </div>
          </label>
          <label
            data-testid="bundle-mode-separate-card"
            class="flex cursor-pointer items-start gap-2.5 rounded-lg border p-3 transition"
            :class="form.import_mode === 'separate_workspace' ? 'border-tejon-emerald bg-emerald-50/70' : 'border-slate-200 bg-white hover:bg-slate-50'"
          >
            <input
              v-model="form.import_mode"
              data-testid="bundle-mode-separate"
              type="radio"
              value="separate_workspace"
              class="mt-0.5 text-tejon-emerald focus:ring-tejon-emerald"
            />
            <div>
              <p class="font-semibold text-slate-900">{{ t('bundle.modeSeparateTitle') }}</p>
              <p class="mt-0.5 text-[11px] text-slate-600">{{ t('bundle.modeSeparateDesc') }}</p>
            </div>
          </label>
        </div>
      </div>

      <template v-if="form.import_mode === 'merge'">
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

        <div
          v-if="preview.warnings?.length"
          role="status"
          data-testid="bundle-warnings-alert"
          class="flex items-start gap-2.5 rounded-lg border border-amber-300 bg-amber-50 p-3 text-amber-900"
        >
          <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0" />
          <div class="space-y-1">
            <p class="font-semibold">{{ t('bundle.warningsTitle', { count: preview.warnings.length }) }}</p>
            <ul class="list-disc space-y-1 pl-4">
              <li v-for="(w, i) in preview.warnings" :key="`warn-${i}`">{{ w }}</li>
            </ul>
          </div>
        </div>

        <div
          v-if="preview.server_matches?.length && localServers.length && preview.status !== 'no_changes'"
          class="space-y-2 rounded-lg border border-slate-200 bg-white p-3"
        >
          <div class="flex items-center justify-between gap-2">
            <p class="flex items-center gap-1.5 font-semibold text-slate-800">
              <Layers class="h-3.5 w-3.5 text-tejon-emerald" />
              {{ t('bundle.serverMatchingTitle') }}
            </p>
            <button
              type="button"
              data-testid="bundle-refresh-preview-btn"
              :disabled="previewing || !form.passphrase"
              class="rounded border border-slate-300 px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
              @click="handleMappingOrStrategyChange"
            >
              {{ t('bundle.refreshPreviewBtn') }}
            </button>
          </div>
          <div
            v-for="m in preview.server_matches"
            :key="m.bundle_server_id"
            class="flex flex-col gap-1.5 rounded border border-slate-100 bg-slate-50 p-2 sm:flex-row sm:items-center sm:justify-between"
          >
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="font-semibold text-slate-900">{{ m.bundle_server_name || m.bundle_server_id }}</span>
                <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-medium text-slate-700">
                  {{ matchReasonLabel(m.match_reason) }}
                </span>
              </div>
              <p class="truncate text-[11px] text-slate-500">
                {{ m.bundle_engine }} · {{ m.bundle_host || '—' }}
                <span v-if="m.bundle_database_names?.length"> · {{ m.bundle_database_names.slice(0, 3).join(', ') }}</span>
              </p>
            </div>
            <select
              v-model="serverMapping[m.bundle_server_id]"
              :data-testid="`server-match-select-${m.bundle_server_id}`"
              class="rounded border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none sm:w-56"
              @change="handleMappingOrStrategyChange"
            >
              <option value="">{{ t('bundle.importAsNewServer') }}</option>
              <option v-for="ls in localServers" :key="ls.id" :value="ls.id">
                → {{ ls.name }} ({{ ls.host || ls.engine }})
              </option>
            </select>
          </div>
        </div>

        <div v-if="preview.status !== 'no_changes'" class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label for="bundle-annotation-strategy" class="block font-semibold text-slate-700">{{ t('bundle.annotationStrategyLabel') }}</label>
            <select
              id="bundle-annotation-strategy"
              v-model="form.annotation_strategy"
              data-testid="bundle-annotation-strategy"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @change="handleMappingOrStrategyChange"
            >
              <option value="combine">{{ t('bundle.annStrategyCombine') }}</option>
              <option value="keep_newer">{{ t('bundle.annStrategyKeepNewer') }}</option>
              <option value="overwrite">{{ t('bundle.annStrategyOverwrite') }}</option>
            </select>
            <p v-if="(preview.annotation_collisions ?? 0) > 0" class="mt-1 text-[11px] text-amber-800">
              {{ t('bundle.annotationCollisionsNotice', { count: preview.annotation_collisions ?? 0 }) }}
            </p>
          </div>

          <div>
            <label for="bundle-policy-select" class="block font-semibold text-slate-700">{{ t('bundle.policyLabel') }}</label>
            <select
              id="bundle-policy-select"
              v-model="form.policy"
              data-testid="bundle-policy-select"
              class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="reject_downgrade">{{ t('bundle.policyReject') }}</option>
              <option value="keep_newer">{{ t('bundle.policyKeepNewer') }}</option>
              <option value="force_overwrite">{{ t('bundle.policyForce') }}</option>
            </select>
          </div>
        </div>

        <div v-if="preview.status !== 'no_changes'" class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffServers') }}: +{{ preview.diff_summary.servers_added }} / ~{{ preview.diff_summary.servers_updated }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffObjects') }}: +{{ preview.diff_summary.objects_added }} / ~{{ preview.diff_summary.objects_updated }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffRoutines') }}: +{{ preview.diff_summary.routines_added }} / ~{{ preview.diff_summary.routines_updated }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffAnnotations') }}: +{{ preview.diff_summary.annotations_added }} / ~{{ preview.diff_summary.annotations_updated }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffBookmarks') }}: +{{ preview.diff_summary.bookmarks_added ?? 0 }} / ~{{ preview.diff_summary.bookmarks_updated ?? 0 }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffSavedQueries') }}: +{{ preview.diff_summary.saved_queries_added ?? 0 }} / ~{{ preview.diff_summary.saved_queries_updated ?? 0 }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffManualLinks') }}: +{{ preview.diff_summary.manual_links_added }}
          </div>
          <div class="rounded border border-slate-200 bg-white p-2">
            {{ t('bundle.diffPresets') }}: +{{ preview.diff_summary.presets_added }}
          </div>
        </div>
      </template>

      <div v-else class="rounded-lg border border-slate-200 bg-white p-3">
        <label for="bundle-workspace-name" class="block font-semibold text-slate-700">{{ t('bundle.workspaceNameLabel') }}</label>
        <input
          id="bundle-workspace-name"
          v-model="form.workspace_name"
          data-testid="bundle-workspace-name"
          type="text"
          maxlength="80"
          :placeholder="t('bundle.workspaceNamePlaceholder')"
          class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm focus:border-tejon-emerald focus:outline-none"
        />
      </div>
    </div>

    <p v-if="importError" data-testid="bundle-import-error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ importError }}</p>
    <p v-if="importSuccessMsg" data-testid="bundle-import-success" class="flex items-center gap-1.5 rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
      <CheckCircle2 class="h-4 w-4 text-tejon-emerald" />
      {{ importSuccessMsg }}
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
        {{
          importing
            ? t('bundle.importingBtn')
            : form.import_mode === 'separate_workspace'
              ? t('bundle.createWorkspaceBtn')
              : t('bundle.applyImportBtn')
        }}
      </button>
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
