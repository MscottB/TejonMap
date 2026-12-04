<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import {
  BookOpen,
  Bot,
  Copy,
  Download,
  FileCode2,
  Settings2,
  ShieldCheck,
} from 'lucide-vue-next'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ContextBasketCard from '../components/ContextBasketCard.vue'
import ContextCatalogBrowser from '../components/ContextCatalogBrowser.vue'
import ContextPresetsCard from '../components/ContextPresetsCard.vue'
import PolicyBanner from '../components/PolicyBanner.vue'
import SmartContextPanel from '../components/SmartContextPanel.vue'
import { useContextPreview } from '../composables/useContextPreview'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import { isLoopbackAIUrl } from '../utils/aiPresets'
import {
  api,
  getApi,
  type AIConfigView,
  type ContextPresetRecord,
  type SearchResults,
  type SmartContextResult,
} from '../types/api'
import { CONTEXT_BUDGET_TIERS } from '../utils/contextPrompts'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const enforceHostRedaction = computed(() => appStore.enterprisePolicy.enforce_host_redaction)
const remoteAIBlocked = computed(
  () =>
    appStore.enterprisePolicy.disable_remote_ai &&
    Boolean(aiConfig.value?.enabled) &&
    !isLoopbackAIUrl(aiConfig.value?.base_url ?? '')
)

const error = ref<string | null>(null)
const statusNotice = ref<string | null>(null)

const aiConfig = ref<AIConfigView | null>(null)
const inferringAI = ref(false)

const presets = ref<ContextPresetRecord[]>([])
const savingPreset = ref(false)
const deletePresetTarget = ref<ContextPresetRecord | null>(null)
const deletingPreset = ref(false)
const deletePresetError = ref<string | null>(null)

const quickQuery = ref('')
const quickResults = ref<SearchResults | null>(null)

const isViewActive = ref(true)
let loadedCatalogVersion = 0
let quickSearchSeq = 0

const {
  preview,
  previewLoading,
  previewFailed,
  selectedTemplate,
  tokenBudgetLimit,
  tokenBudget,
  formattedPreviewContent,
  isPreviewStale,
  refreshPreview,
  ensureFreshPreview,
  handleCopyContext,
  handleSaveFile,
  handleCopyInferencePrompt,
} = useContextPreview(t, error, statusNotice)

const privacyBarText = computed(() => {
  if (!preview.value || previewFailed.value || isPreviewStale()) {
    return t('context.privacyBarUnknown')
  }
  const s = preview.value.privacy_summary
  const rows = s.row_data_included ? t('context.privacyRowsWarn') : t('context.privacyZeroRows')
  const secrets = s.secrets_redacted ? t('context.privacySecretsRedacted') : t('context.privacySecretsWarn')
  const state = s.hosts_anonymized ? t('context.stateOn') : t('context.stateOff')
  return t('context.privacyBarLive', { rows, secrets, state })
})

const targetAiHost = computed(() => {
  const raw = aiConfig.value?.base_url?.trim() ?? ''
  if (!raw) return '—'
  try {
    return new URL(raw).host || raw
  } catch {
    return raw
  }
})

async function loadInitial(): Promise<void> {
  try {
    const [cfg, presetList] = await Promise.all([api.getAIConfig(), api.listPresets()])
    aiConfig.value = cfg
    presets.value = presetList ?? []
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
  await refreshPreview()
}

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  void loadInitial()
})

onActivated(() => {
  isViewActive.value = true
  if (serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    void loadInitial()
  } else if (isPreviewStale()) {
    void refreshPreview()
  }
})

onDeactivated(() => {
  isViewActive.value = false
})

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      void loadInitial()
    }
  }
)

watch(
  () => appStore.showAISettingsModal,
  async (isOpen, wasOpen) => {
    if (wasOpen && !isOpen) {
      try {
        aiConfig.value = await api.getAIConfig()
      } catch (err) {
        error.value = err instanceof Error ? err.message : String(err)
      }
    }
  }
)

watch(
  () => [enforceHostRedaction.value, basket.redactHosts] as const,
  ([enforced, current]) => {
    if (enforced && !current) {
      basket.redactHosts = true
    }
  },
  { immediate: true }
)

watch(
  () => [
    basket.serverIds,
    basket.databaseIds,
    basket.objectIds,
    basket.routineIds,
    basket.linkIds,
    basket.savedQueryIds,
    basket.includePermissions,
    basket.format,
    basket.redactHosts,
  ],
  () => {
    if (!isViewActive.value) return
    void refreshPreview()
  },
  { deep: true }
)

function handleApplySmartContext(res: SmartContextResult, mode: 'replace' | 'merge'): void {
  basket.applySmartSelection(res, mode)
  statusNotice.value = t('smartContext.appliedNotice', { count: res.items.length })
}

async function handleExpandFK(): Promise<void> {
  if (basket.objectIds.length === 0) return
  error.value = null
  try {
    const ids = await api.expandOneHopFK(basket.objectIds)
    basket.addObjects(ids)
    statusNotice.value = t('context.fkExpandedNotice', { count: basket.objectIds.length })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleExpandRoutines(): Promise<void> {
  if (basket.objectIds.length === 0) return
  error.value = null
  try {
    const ids = await api.expandReferencingRoutines(basket.objectIds)
    basket.addRoutines(ids)
    statusNotice.value = t('context.routinesExpandedNotice', { count: ids.length })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function expandDatabaseInBasket(dbId: string): Promise<void> {
  const client = getApi()
  if (typeof client.listDatabaseCatalog !== 'function') return
  error.value = null
  try {
    const c = await client.listDatabaseCatalog(dbId)
    const objLabels: Record<string, string> = {}
    const objIds = (c.objects ?? []).map((o) => {
      objLabels[o.id] = o.schema_name ? `${o.schema_name}.${o.name}` : o.name
      return o.id
    })
    const rtLabels: Record<string, string> = {}
    const rtIds = (c.routines ?? []).map((r) => {
      rtLabels[r.id] = r.schema_name ? `${r.schema_name}.${r.name}` : r.name
      return r.id
    })
    if (objIds.length > 0) basket.addObjects(objIds, objLabels)
    if (rtIds.length > 0) basket.addRoutines(rtIds, rtLabels)
    statusNotice.value = t('context.catalogAddedNotice', {
      count: objIds.length + rtIds.length,
      db: c.database?.name || basket.labelFor(dbId),
    })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleInferWithAI(): Promise<void> {
  if (!aiConfig.value?.enabled || remoteAIBlocked.value) return
  inferringAI.value = true
  error.value = null
  try {
    const fresh = await ensureFreshPreview()
    if (!fresh) return
    const drafts = await api.inferDescriptionsWithAI(basket.toExportRequest())
    statusNotice.value =
      drafts.length > 0
        ? t('context.aiDraftsGenerated', { count: drafts.length })
        : t('context.aiDraftsEmpty')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    inferringAI.value = false
  }
}

async function handleSavePreset(name: string): Promise<void> {
  if (!name.trim()) return
  savingPreset.value = true
  error.value = null
  try {
    const saved = await api.savePreset({
      id: '',
      name: name.trim(),
      description: '',
      selection_json: basket.serializeSelection(),
      format: basket.format,
      redact_hosts: basket.redactHosts,
      created_at: '',
      updated_at: '',
    })
    presets.value = [...presets.value.filter((p) => p.id !== saved.id), saved]
    statusNotice.value = t('context.presetSavedNotice', { name: saved.name })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingPreset.value = false
  }
}

function requestDeletePreset(id: string): void {
  const target = presets.value.find((p) => p.id === id)
  if (!target) return
  deletePresetError.value = null
  deletePresetTarget.value = target
}

function cancelDeletePreset(): void {
  if (deletingPreset.value) return
  deletePresetTarget.value = null
  deletePresetError.value = null
}

async function confirmDeletePreset(): Promise<void> {
  const target = deletePresetTarget.value
  if (!target) return
  deletingPreset.value = true
  deletePresetError.value = null
  error.value = null
  try {
    await api.deletePreset(target.id)
    presets.value = presets.value.filter((p) => p.id !== target.id)
    deletePresetTarget.value = null
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    deletePresetError.value = msg
    error.value = msg
  } finally {
    deletingPreset.value = false
  }
}

function handleApplyPreset(preset: ContextPresetRecord): void {
  basket.applyPreset(preset)
  if (enforceHostRedaction.value) {
    basket.redactHosts = true
  }
}

async function runQuickSearch(): Promise<void> {
  const seq = ++quickSearchSeq
  const q = quickQuery.value.trim()
  if (!q) {
    quickResults.value = null
    return
  }
  try {
    const res = await api.searchCatalog(q)
    if (seq !== quickSearchSeq) return
    quickResults.value = res
  } catch (err) {
    if (seq !== quickSearchSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  }
}
</script>

<template>
  <section class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('context.title') }}</h2>
        <p class="text-sm text-slate-600">
          {{ t('context.subtitle') }}
        </p>
      </div>

      <div
        data-testid="privacy-summary-bar"
        class="inline-flex items-center gap-2 rounded-full border border-tejon-emerald/40 bg-emerald-50 px-3.5 py-1.5 text-xs font-semibold text-emerald-900"
      >
        <ShieldCheck class="h-4 w-4 text-tejon-emerald-dark" />
        <span>
          {{ privacyBarText }}
        </span>
      </div>
    </header>

    <div
      v-if="aiConfig?.enabled"
      data-testid="context-ai-host-notice"
      class="rounded-lg border px-4 py-2 text-xs"
      :class="
        basket.redactHosts
          ? 'border-slate-200 bg-slate-50 text-slate-700'
          : 'border-amber-300 bg-amber-50 text-amber-950'
      "
    >
      {{
        basket.redactHosts
          ? t('context.aiTargetHostNotice', { host: targetAiHost })
          : t('context.aiTargetHostUnredactedWarning', { host: targetAiHost })
      }}
    </div>

    <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-4 py-2 text-xs text-red-700">
      {{ error }}
    </p>
    <p v-if="statusNotice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs font-medium text-emerald-800">
      {{ statusNotice }}
    </p>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div class="space-y-4 lg:col-span-5">
        <SmartContextPanel @apply="handleApplySmartContext" />

        <ContextCatalogBrowser
          @added-feedback="(count, db) => { statusNotice = t('context.catalogAddedNotice', { count, db }) }"
          @important-added="(count) => { statusNotice = t('context.importantAddedNotice', { count }) }"
        />

        <ContextBasketCard
          v-model:quick-query="quickQuery"
          :quick-results="quickResults"
          @quick-search="runQuickSearch"
          @expand-db="expandDatabaseInBasket"
          @expand-fk="handleExpandFK"
          @expand-routines="handleExpandRoutines"
        />

        <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
          <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.optionsTitle') }}</h3>

          <div>
            <label for="context-format-select" class="block font-semibold text-slate-700">{{ t('context.formatLabel') }}</label>
            <select
              id="context-format-select"
              v-model="basket.format"
              data-testid="format-select"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="markdown">{{ t('context.formatMarkdown') }}</option>
              <option value="mermaid">{{ t('context.formatMermaid') }}</option>
              <option value="json">{{ t('context.formatJson') }}</option>
            </select>
          </div>

          <div>
            <label for="context-template-select" class="block font-semibold text-slate-700">{{ t('context.templateLabel') }}</label>
            <select
              id="context-template-select"
              v-model="selectedTemplate"
              data-testid="prompt-template-select"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs focus:border-tejon-emerald focus:outline-none"
            >
              <option value="pure">{{ t('context.templatePure') }}</option>
              <option value="explain_arch">{{ t('context.templateExplainArch') }}</option>
              <option value="conditional_rules">{{ t('context.templateConditionalRules') }}</option>
              <option value="safe_sql">{{ t('context.templateSafeSql') }}</option>
              <option value="security_review">{{ t('context.templateSecurityReview') }}</option>
            </select>
          </div>

          <PolicyBanner
            v-if="enforceHostRedaction"
            test-id="context-redaction-policy-banner"
            :message="t('context.redactionPolicyBanner')"
          />

          <label
            class="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-2.5"
            :class="enforceHostRedaction ? 'cursor-not-allowed opacity-75' : 'cursor-pointer'"
          >
            <span class="font-medium text-slate-700">{{ t('context.redactHosts') }}</span>
            <input
              v-model="basket.redactHosts"
              type="checkbox"
              :disabled="enforceHostRedaction"
              data-testid="redact-hosts-toggle"
              class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald disabled:cursor-not-allowed"
            />
          </label>

          <label class="flex cursor-pointer items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-2.5">
            <span class="font-medium text-slate-700">{{ t('context.includePermissions') }}</span>
            <input
              v-model="basket.includePermissions"
              type="checkbox"
              data-testid="include-perms-toggle"
              class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            />
          </label>

          <label class="flex cursor-pointer items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-2.5">
            <span class="font-medium text-slate-700">{{ t('context.autoClearClipboard') }}</span>
            <input
              v-model="basket.autoClearClipboard"
              type="checkbox"
              data-testid="autoclear-clipboard-toggle"
              class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            />
          </label>
        </div>

        <ContextPresetsCard
          :presets="presets"
          :saving="savingPreset"
          @save="handleSavePreset"
          @apply="handleApplyPreset"
          @delete="requestDeletePreset"
        />
      </div>

      <div class="space-y-4 lg:col-span-7">
        <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 pb-3">
            <div class="space-y-1.5">
              <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.previewTitle') }}</h3>
              <p data-testid="token-estimate" class="text-xs text-slate-600">
                {{
                  t('context.tokenEstimate', {
                    tokens: preview?.estimated_tokens ?? 0,
                    chars: preview?.char_count ?? 0,
                  })
                }}
              </p>
              <div class="flex flex-wrap items-center gap-2 text-[11px]">
                <span class="font-medium text-slate-600">{{ t('context.tokenBudgetLabel') }}:</span>
                <select
                  v-model.number="tokenBudgetLimit"
                  data-testid="token-budget-select"
                  class="rounded border border-slate-300 bg-white px-1.5 py-0.5 text-[11px]"
                >
                  <option v-for="tier in CONTEXT_BUDGET_TIERS" :key="tier" :value="tier">
                    {{ tier / 1000 }}k
                  </option>
                </select>
                <div class="h-2 w-24 overflow-hidden rounded-full bg-slate-200">
                  <div
                    data-testid="token-budget-bar"
                    class="h-full transition-all"
                    :class="{
                      'bg-tejon-emerald': tokenBudget.level === 'safe',
                      'bg-amber-500': tokenBudget.level === 'caution',
                      'bg-red-600': tokenBudget.level === 'high',
                    }"
                    :style="{ width: `${tokenBudget.percent}%` }"
                  />
                </div>
                <span class="font-semibold text-slate-600">
                  {{
                    tokenBudget.level === 'high'
                      ? t('context.tokenBudgetHigh')
                      : tokenBudget.level === 'caution'
                        ? t('context.tokenBudgetCaution')
                        : t('context.tokenBudgetSafe')
                  }}
                </span>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                data-testid="copy-context-btn"
                class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
                @click="handleCopyContext"
              >
                <Copy class="h-3.5 w-3.5" />
                {{ t('context.copyBtn') }}
              </button>
              <button
                type="button"
                data-testid="save-context-file-btn"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
                @click="handleSaveFile"
              >
                <Download class="h-3.5 w-3.5" />
                {{ t('context.saveFileBtn') }}
              </button>
            </div>
          </div>

          <div class="mt-3 flex flex-wrap gap-2">
            <button
              type="button"
              data-testid="copy-inference-prompt-btn"
              class="inline-flex items-center gap-1.5 rounded-lg border border-indigo-300 bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-900 hover:bg-indigo-100"
              @click="handleCopyInferencePrompt"
            >
              <Copy class="h-3.5 w-3.5" />
              {{ t('context.copyPromptBtn') }}
            </button>

            <button
              type="button"
              data-testid="infer-ai-btn"
              :disabled="!aiConfig?.enabled || inferringAI || remoteAIBlocked"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 text-xs font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
              @click="handleInferWithAI"
            >
              <Bot class="h-3.5 w-3.5" />
              {{ inferringAI ? t('context.inferringBtn') : t('context.inferAiBtn') }}
            </button>

            <button
              type="button"
              data-testid="open-ai-settings-shortcut"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
              @click="appStore.showAISettingsModal = true"
            >
              <Settings2 class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              {{
                aiConfig?.enabled
                  ? t('context.aiActiveBadge', {
                      provider: aiConfig.provider_id || 'openai',
                      model: aiConfig.model || '—',
                    })
                  : t('context.configureAiBtn')
              }}
            </button>
          </div>

          <PolicyBanner
            v-if="remoteAIBlocked"
            test-id="context-remote-ai-policy-banner"
            :message="t('context.remoteAiPolicyBanner')"
            class="mt-3"
          />

          <div
            data-testid="context-knowledge-strip"
            class="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-[11px] text-slate-700"
          >
            <span class="flex items-center gap-1.5">
              <BookOpen class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
              <span>{{ t('context.knowledgeStripLabel') }}</span>
            </span>
            <div class="flex items-center gap-1.5">
              <button
                type="button"
                data-testid="context-open-logbook-btn"
                class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 font-semibold text-tejon-navy hover:bg-slate-100"
                @click="appStore.setActiveTab('logbook')"
              >
                <BookOpen class="h-3 w-3 text-tejon-emerald-dark" />
                {{ t('context.openLogbookShortcut') }}
              </button>
              <button
                type="button"
                data-testid="context-open-queries-btn"
                class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 font-semibold text-tejon-navy hover:bg-slate-100"
                @click="appStore.setActiveTab('queries')"
              >
                <FileCode2 class="h-3 w-3 text-indigo-600" />
                {{ t('context.openQueriesShortcut') }}
              </button>
            </div>
          </div>

          <div
            v-if="basket.totalCount === 0"
            data-testid="context-empty-guide"
            class="mt-3 space-y-1.5 rounded-lg border border-dashed border-emerald-300 bg-emerald-50/50 p-3.5 text-xs text-slate-700"
          >
            <p class="font-bold text-tejon-navy">{{ t('context.emptyGuideTitle') }}</p>
            <p>{{ t('context.emptyGuideStep1') }}</p>
            <p>{{ t('context.emptyGuideStep2') }}</p>
            <p>{{ t('context.emptyGuideStep3') }}</p>
          </div>

          <pre
            data-testid="context-preview-code"
            class="mt-3 max-h-[460px] overflow-auto rounded-lg bg-slate-950 p-4 text-xs leading-relaxed text-slate-100"
          >{{ previewLoading ? t('context.generatingPreview') : formattedPreviewContent }}</pre>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="Boolean(deletePresetTarget)"
      :title="t('context.deletePresetTitle')"
      :message="
        deletePresetTarget
          ? t('context.deletePresetBody', { name: deletePresetTarget.name })
          : ''
      "
      :confirm-label="t('context.deletePresetTitle')"
      :loading="deletingPreset"
      :error="deletePresetError"
      variant="danger"
      test-id="delete-preset-confirm-modal"
      confirm-test-id="confirm-delete-preset-btn"
      cancel-test-id="cancel-delete-preset-btn"
      @confirm="confirmDeletePreset"
      @cancel="cancelDeletePreset"
    />
  </section>
</template>
