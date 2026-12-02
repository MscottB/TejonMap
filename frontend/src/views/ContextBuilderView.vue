<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import {
  Bot,
  Bookmark,
  Copy,
  Download,
  GitBranch,
  Plus,
  Search,
  Settings2,
  ShieldCheck,
  Sparkles,
  Trash2,
} from 'lucide-vue-next'
import ContextCatalogBrowser from '../components/ContextCatalogBrowser.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  api,
  getApi,
  type AIConfigView,
  type ContextPresetRecord,
  type ExportResult,
  type SearchResults,
} from '../types/api'
import {
  CONTEXT_BUDGET_TIERS,
  computeTokenBudget,
  formatContextWithTemplate,
  type PromptTemplateId,
} from '../utils/contextPrompts'

const appStore = useAppStore()
const basket = useContextBasketStore()
const { t } = useI18n()

const preview = ref<ExportResult | null>(null)
const previewLoading = ref(false)
const error = ref<string | null>(null)
const statusNotice = ref<string | null>(null)

const aiConfig = ref<AIConfigView | null>(null)
const inferringAI = ref(false)

const presets = ref<ContextPresetRecord[]>([])
const presetName = ref('')
const presetDescription = ref('')
const savingPreset = ref(false)

const quickQuery = ref('')
const quickResults = ref<SearchResults | null>(null)
const selectedTemplate = ref<PromptTemplateId>('pure')
const tokenBudgetLimit = ref<number>(32000)

const tokenBudget = computed(() =>
  computeTokenBudget(preview.value?.estimated_tokens ?? 0, tokenBudgetLimit.value)
)

const formattedPreviewContent = computed(() =>
  formatContextWithTemplate(preview.value?.content ?? '', selectedTemplate.value, t)
)

let inFlightPreview: Promise<void> | null = null
let previewRequestSeq = 0
let quickSearchSeq = 0
const lastPreviewSignature = ref('')

function currentPreviewSignature(): string {
  return JSON.stringify(basket.toExportRequest())
}

async function refreshPreview(): Promise<void> {
  const sig = currentPreviewSignature()
  const seq = ++previewRequestSeq
  previewLoading.value = true
  error.value = null
  const run = (async () => {
    try {
      const res = await api.previewAIContext(basket.toExportRequest())
      if (seq === previewRequestSeq) {
        preview.value = res
        lastPreviewSignature.value = sig
      }
    } catch (err) {
      if (seq === previewRequestSeq) {
        error.value = err instanceof Error ? err.message : String(err)
      }
    } finally {
      if (seq === previewRequestSeq) {
        previewLoading.value = false
        inFlightPreview = null
      }
    }
  })()
  inFlightPreview = run
  return run
}

async function ensureFreshPreview(): Promise<ExportResult | null> {
  const sig = currentPreviewSignature()
  if (inFlightPreview && lastPreviewSignature.value !== sig) {
    await inFlightPreview
  }
  if (currentPreviewSignature() !== lastPreviewSignature.value || !preview.value) {
    await refreshPreview()
  } else if (inFlightPreview) {
    await inFlightPreview
  }
  return preview.value
}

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
  void loadInitial()
})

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
  () => [
    basket.serverIds,
    basket.databaseIds,
    basket.objectIds,
    basket.routineIds,
    basket.linkIds,
    basket.includePermissions,
    basket.format,
    basket.redactHosts,
  ],
  () => {
    void refreshPreview()
  },
  { deep: true }
)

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

async function copyTextWithOptionalClear(text: string, label: string): Promise<void> {
  const autoCleared = await basket.copyWithAutoClear(text)
  if (autoCleared) {
    statusNotice.value = t('context.copiedAutoClear', { label })
  } else {
    statusNotice.value = t('context.copiedSimple', { label })
  }
}

async function handleCopyContext(): Promise<void> {
  error.value = null
  try {
    const fresh = await ensureFreshPreview()
    if (!fresh?.content) return
    await copyTextWithOptionalClear(
      formatContextWithTemplate(fresh.content, selectedTemplate.value, t),
      t('context.contextLabel')
    )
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

async function handleSaveFile(): Promise<void> {
  error.value = null
  try {
    const path = await api.saveAIContextFile(basket.toExportRequest(), '')
    if (path) {
      statusNotice.value = t('context.fileSavedNotice', { path })
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleCopyInferencePrompt(): Promise<void> {
  error.value = null
  try {
    await ensureFreshPreview()
    const prompt = await api.buildManualInferencePrompt(basket.toExportRequest())
    await copyTextWithOptionalClear(prompt, t('context.promptLabel'))
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleInferWithAI(): Promise<void> {
  if (!aiConfig.value?.enabled) return
  inferringAI.value = true
  error.value = null
  try {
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

async function handleSavePreset(): Promise<void> {
  if (!presetName.value.trim()) return
  savingPreset.value = true
  error.value = null
  try {
    const saved = await api.savePreset({
      id: '',
      name: presetName.value.trim(),
      description: presetDescription.value.trim(),
      selection_json: basket.serializeSelection(),
      format: basket.format,
      redact_hosts: basket.redactHosts,
      created_at: '',
      updated_at: '',
    })
    presets.value = [...presets.value.filter((p) => p.id !== saved.id), saved]
    presetName.value = ''
    presetDescription.value = ''
    statusNotice.value = t('context.presetSavedNotice', { name: saved.name })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingPreset.value = false
  }
}

async function handleDeletePreset(id: string): Promise<void> {
  error.value = null
  try {
    await api.deletePreset(id)
    presets.value = presets.value.filter((p) => p.id !== id)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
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
        <ShieldCheck class="h-4 w-4 text-tejon-emerald" />
        <span>
          {{ t('context.privacyBar', { state: basket.redactHosts ? 'ON' : 'OFF' }) }}
        </span>
      </div>
    </header>

    <p v-if="error" role="alert" class="rounded-lg bg-red-50 px-4 py-2 text-xs text-red-700">
      {{ error }}
    </p>
    <p v-if="statusNotice" class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2 text-xs font-medium text-emerald-800">
      {{ statusNotice }}
    </p>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div class="space-y-4 lg:col-span-5">
        <ContextCatalogBrowser
          @added-feedback="(count, db) => { statusNotice = t('context.catalogAddedNotice', { count, db }) }"
        />

        <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
          <div class="flex items-center justify-between">
            <h3 class="text-sm font-bold text-tejon-navy">
              {{ t('context.basketTitle', { count: basket.totalCount }) }}
            </h3>
            <button
              v-if="basket.totalCount > 0"
              type="button"
              class="text-xs text-slate-500 hover:text-red-600"
              @click="basket.clearBasket()"
            >
              {{ t('context.clearBasket') }}
            </button>
          </div>

          <div class="flex gap-2">
            <input
              v-model="quickQuery"
              type="text"
              data-testid="basket-quick-search"
              :placeholder="t('context.quickSearchPlaceholder')"
              class="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @keyup.enter="runQuickSearch"
            />
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium hover:bg-slate-50"
              @click="runQuickSearch"
            >
              <Search class="h-3.5 w-3.5" />
              {{ t('common.search') }}
            </button>
          </div>

          <div v-if="quickResults" class="space-y-1 rounded-lg border border-slate-100 bg-slate-50 p-2 text-xs">
            <button
              v-for="obj in quickResults.objects"
              :key="obj.id"
              type="button"
              class="flex w-full items-center justify-between rounded px-2 py-1 text-left hover:bg-emerald-50"
              @click="basket.addObject(obj.id, obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name)"
            >
              <span>{{ t('context.quickTablePrefix') }} {{ obj.schema_name ? `${obj.schema_name}.` : '' }}{{ obj.name }}</span>
              <Plus class="h-3.5 w-3.5 text-tejon-emerald" />
            </button>
            <button
              v-for="rt in quickResults.routines"
              :key="rt.id"
              type="button"
              class="flex w-full items-center justify-between rounded px-2 py-1 text-left hover:bg-emerald-50"
              @click="basket.addRoutine(rt.id, rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name)"
            >
              <span>{{ t('context.quickRoutinePrefix') }} {{ rt.schema_name ? `${rt.schema_name}.` : '' }}{{ rt.name }}</span>
              <Plus class="h-3.5 w-3.5 text-tejon-emerald" />
            </button>
          </div>

          <div class="space-y-2 text-xs">
            <div v-if="basket.serverIds.length > 0" data-testid="basket-chips-servers" class="space-y-1">
              <p class="font-semibold text-slate-600">{{ t('context.chipsServers', { count: basket.serverIds.length }) }}</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="id in basket.serverIds"
                  :key="id"
                  class="inline-flex items-center gap-1 rounded-full bg-slate-200 px-2.5 py-0.5 font-medium text-tejon-navy"
                >
                  {{ basket.labelFor(id) }}
                  <button
                    type="button"
                    :data-testid="`remove-server-${id}`"
                    class="text-slate-500 hover:text-red-600"
                    @click="basket.removeServer(id)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>

            <div v-if="basket.databaseIds.length > 0" data-testid="basket-chips-databases" class="space-y-1">
              <p class="font-semibold text-slate-600">{{ t('context.chipsDatabases', { count: basket.databaseIds.length }) }}</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="id in basket.databaseIds"
                  :key="id"
                  class="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-0.5 font-medium text-emerald-900"
                >
                  {{ basket.labelFor(id) }}
                  <button
                    type="button"
                    :data-testid="`expand-db-${id}`"
                    :title="t('context.expandDbTooltip')"
                    class="ml-0.5 rounded px-1 font-bold text-emerald-700 hover:bg-emerald-200"
                    @click="expandDatabaseInBasket(id)"
                  >
                    +
                  </button>
                  <button
                    type="button"
                    :data-testid="`remove-database-${id}`"
                    class="text-emerald-600 hover:text-red-600"
                    @click="basket.removeDatabase(id)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>

            <div v-if="basket.objectIds.length > 0" data-testid="basket-chips-objects" class="space-y-1">
              <p class="font-semibold text-slate-600">{{ t('context.chipsObjects', { count: basket.objectIds.length }) }}</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="id in basket.objectIds"
                  :key="id"
                  class="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2.5 py-0.5 font-medium text-tejon-navy"
                >
                  {{ basket.labelFor(id) }}
                  <button
                    type="button"
                    :data-testid="`remove-object-${id}`"
                    class="text-slate-400 hover:text-red-600"
                    @click="basket.removeObject(id)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>

            <div v-if="basket.routineIds.length > 0" data-testid="basket-chips-routines" class="space-y-1">
              <p class="font-semibold text-slate-600">{{ t('context.chipsRoutines', { count: basket.routineIds.length }) }}</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="id in basket.routineIds"
                  :key="id"
                  class="inline-flex items-center gap-1 rounded-full bg-indigo-50 px-2.5 py-0.5 font-medium text-indigo-800"
                >
                  {{ basket.labelFor(id) }}
                  <button
                    type="button"
                    :data-testid="`remove-routine-${id}`"
                    class="text-indigo-400 hover:text-red-600"
                    @click="basket.removeRoutine(id)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>

            <div v-if="basket.linkIds.length > 0" data-testid="basket-chips-links" class="space-y-1">
              <p class="font-semibold text-slate-600">{{ t('context.chipsLinks', { count: basket.linkIds.length }) }}</p>
              <div class="flex flex-wrap gap-1.5">
                <span
                  v-for="id in basket.linkIds"
                  :key="id"
                  class="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 font-medium text-amber-900"
                >
                  {{ basket.labelFor(id) }}
                  <button
                    type="button"
                    :data-testid="`remove-link-${id}`"
                    class="text-amber-600 hover:text-red-600"
                    @click="basket.removeLink(id)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>
          </div>

          <div class="flex flex-col gap-2 border-t border-slate-200 pt-3 text-xs">
            <button
              type="button"
              data-testid="expand-fk-btn"
              :disabled="basket.objectIds.length === 0"
              class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
              @click="handleExpandFK"
            >
              <GitBranch class="h-3.5 w-3.5" />
              {{ t('context.expandFkBtn') }}
            </button>
            <button
              type="button"
              data-testid="expand-routines-btn"
              :disabled="basket.objectIds.length === 0"
              class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
              @click="handleExpandRoutines"
            >
              <Sparkles class="h-3.5 w-3.5" />
              {{ t('context.expandRoutinesBtn') }}
            </button>
          </div>
        </div>

        <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
          <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.optionsTitle') }}</h3>

          <div>
            <label class="block font-semibold text-slate-700">{{ t('context.formatLabel') }}</label>
            <select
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
            <label class="block font-semibold text-slate-700">{{ t('context.templateLabel') }}</label>
            <select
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

          <label class="flex cursor-pointer items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-2.5">
            <span class="font-medium text-slate-700">{{ t('context.redactHosts') }}</span>
            <input
              v-model="basket.redactHosts"
              type="checkbox"
              data-testid="redact-hosts-toggle"
              class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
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
              :disabled="savingPreset || !presetName.trim()"
              class="rounded bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
              @click="handleSavePreset"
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
                class="text-left font-medium text-tejon-navy hover:text-tejon-emerald"
                @click="basket.applyPreset(p)"
              >
                {{ p.name }} <span class="text-[10px] text-slate-400">({{ p.format }})</span>
              </button>
              <button
                type="button"
                class="text-slate-400 hover:text-red-600"
                @click="handleDeletePreset(p.id)"
              >
                <Trash2 class="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        </div>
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
              :disabled="!aiConfig?.enabled || inferringAI"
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
  </section>
</template>
