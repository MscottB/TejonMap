<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, onUnmounted, ref, watch } from 'vue'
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
  type ContextRelationDiscoveryResult,
  type ContextRelationEdge,
  type ExportItemWeight,
  type SearchResults,
  type SmartContextResult,
} from '../types/api'
import {
  CONTEXT_BUDGET_TIERS,
  CONTEXT_RECIPES,
  type ContextRecipe,
  type ContextSplitPart,
} from '../utils/contextPrompts'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t, locale } = useI18n()

// Above this many items, emptying or replacing the basket asks first; a smaller one is quick to rebuild.
const DISCARD_CONFIRM_MIN = 5
// The <pre> shows this many characters until "show all"; Copy/Save always use the full text.
const PREVIEW_RENDER_CHARS = 20000
// shortcut: names are resolved one call per id, so cap it; a batch "labels by id" endpoint would lift the cap.
const LABEL_LOOKUP_CAP = 100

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
const expanding = ref(false)
const relationsDiscovery = ref<ContextRelationDiscoveryResult | null>(null)
const relationsLoading = ref(false)
const relationsError = ref<string | null>(null)
const showWeightsPanel = ref(false)
const showGoalRules = ref(false)
const copiedParts = ref<number[]>([])
const showFullPreview = ref(false)
const pendingDiscard = ref<{ count: number; run: () => void } | null>(null)
const leftTab = ref<'suggest' | 'catalog' | 'basket' | 'presets'>('suggest')

const isViewActive = ref(true)
let loadedCatalogVersion = 0
let quickSearchSeq = 0
let relationsSeq = 0

const {
  preview,
  previewLoading,
  previewFailed,
  selectedTemplate,
  tokenBudgetLimit,
  tokenBudget,
  contextSize,
  contextParts,
  formattedPreviewContent,
  isPreviewStale,
  refreshPreview,
  scheduleRefreshPreview,
  cancelScheduledPreview,
  ensureFreshPreview,
  handleCopyContext,
  handleCopyPart,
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

const selectionSummary = computed(() => {
  const parts: string[] = []
  if (basket.serverIds.length) parts.push(t('context.chipsServers', { count: basket.serverIds.length }))
  if (basket.databaseIds.length) parts.push(t('context.chipsDatabases', { count: basket.databaseIds.length }))
  if (basket.objectIds.length) parts.push(t('context.chipsObjects', { count: basket.objectIds.length }))
  if (basket.routineIds.length) parts.push(t('context.chipsRoutines', { count: basket.routineIds.length }))
  if (basket.linkIds.length) parts.push(t('context.chipsLinks', { count: basket.linkIds.length }))
  if (basket.savedQueryIds.length) parts.push(`${t('context.savedQueriesGroup')} (${basket.savedQueryIds.length})`)
  return parts.join(' · ')
})

const overBudget = computed(() => contextSize.value.tokens > tokenBudgetLimit.value)

const visiblePreview = computed(() =>
  showFullPreview.value
    ? formattedPreviewContent.value
    : formattedPreviewContent.value.slice(0, PREVIEW_RENDER_CHARS)
)

function fmt(n: number): string {
  return n.toLocaleString(locale.value)
}

function confirmDiscard(count: number, run: () => void): void {
  if (count <= DISCARD_CONFIRM_MIN) run()
  else pendingDiscard.value = { count, run }
}

function runPendingDiscard(): void {
  const pending = pendingDiscard.value
  pendingDiscard.value = null
  pending?.run()
}

// FK/routine expansion and saved presets only carry ids; resolve them in a single batch call.
async function resolveMissingLabels(): Promise<void> {
  const client = getApi()
  const missingObjects = basket.objectIds.filter((id) => !basket.labels[id])
  const missingRoutines = basket.routineIds.filter((id) => !basket.labels[id])
  const missingServers = basket.serverIds.filter((id) => !basket.labels[id])
  const missingDatabases = basket.databaseIds.filter((id) => !basket.labels[id])
  const missingQueries = basket.savedQueryIds.filter((id) => !basket.labels[id])
  if (
    missingObjects.length === 0 &&
    missingRoutines.length === 0 &&
    missingServers.length === 0 &&
    missingDatabases.length === 0 &&
    missingQueries.length === 0
  ) {
    return
  }
  if (typeof client.resolveCatalogLabels === 'function') {
    try {
      const resolved = await client.resolveCatalogLabels({
        server_ids: missingServers,
        database_ids: missingDatabases,
        object_ids: missingObjects,
        routine_ids: missingRoutines,
        saved_query_ids: missingQueries,
      })
      if (resolved && Object.keys(resolved).length > 0) {
        basket.labels = { ...basket.labels, ...resolved }
        return
      }
    } catch {
      // Fall back to best-effort per-id lookup below
    }
  }
  const qualified = (r: { schema_name: string; name: string }) =>
    r.schema_name ? `${r.schema_name}.${r.name}` : r.name
  const found: Record<string, string> = {}
  const lookup = (ids: string[], fetchName: (id: string) => Promise<string | undefined>) =>
    ids.slice(0, LABEL_LOOKUP_CAP).map(async (id) => {
      try {
        const name = await fetchName(id)
        if (name) found[id] = name
      } catch {
        // Cosmetic only: the chip keeps showing the id.
      }
    })
  await Promise.all([
    ...lookup(missingObjects, async (id) => {
      const detail = await client.getObjectDetail?.(id)
      return detail ? qualified(detail.object) : undefined
    }),
    ...lookup(missingRoutines, async (id) => {
      const rt = await client.getRoutineDetail?.(id)
      return rt ? qualified(rt) : undefined
    }),
  ])
  if (Object.keys(found).length > 0) basket.labels = { ...basket.labels, ...found }
}

function applyRecipe(recipe: ContextRecipe): void {
  basket.format = recipe.format
  basket.routineMode = recipe.routineMode
  selectedTemplate.value = recipe.template
  basket.includePermissions = recipe.includePermissions
  basket.includeInferredRelations = recipe.includeInferredRelations
  statusNotice.value = t('context.recipeAppliedNotice', { name: t(recipe.labelKey) })
}

async function copySplitPart(part: ContextSplitPart): Promise<void> {
  const ok = await handleCopyPart(part)
  if (ok && !copiedParts.value.includes(part.index)) {
    copiedParts.value = [...copiedParts.value, part.index]
  }
}

function removeWeightedItem(w: ExportItemWeight): void {
  if (w.kind === 'object') basket.removeObject(w.id)
  else if (w.kind === 'routine') basket.removeRoutine(w.id)
  else if (w.kind === 'saved_query') basket.removeSavedQuery(w.id)
  else if (w.kind === 'link') basket.removeLink(w.id)
}

const targetAiHost = computed(() => {
  const raw = aiConfig.value?.base_url?.trim() ?? ''
  if (!raw) return '—'
  try {
    return new URL(raw).host || raw
  } catch {
    return raw
  }
})

async function refreshRelationsDiscovery(): Promise<void> {
  if (basket.objectIds.length === 0 && basket.routineIds.length === 0) {
    relationsSeq++
    relationsDiscovery.value = null
    relationsLoading.value = false
    relationsError.value = null
    return
  }
  const seq = ++relationsSeq
  relationsLoading.value = true
  relationsError.value = null
  try {
    const res = await api.discoverContextRelations({
      object_ids: [...basket.objectIds],
      routine_ids: [...basket.routineIds],
      saved_query_ids: [...basket.savedQueryIds],
    })
    if (seq === relationsSeq) {
      relationsDiscovery.value = res
    }
  } catch (err) {
    if (seq === relationsSeq) {
      relationsError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === relationsSeq) {
      relationsLoading.value = false
    }
  }
}

async function loadInitial(): Promise<void> {
  try {
    const [cfg, presetList] = await Promise.all([api.getAIConfig(), api.listPresets()])
    aiConfig.value = cfg
    presets.value = presetList ?? []
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
  await Promise.all([refreshPreview(), refreshRelationsDiscovery()])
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
    void refreshRelationsDiscovery()
  }
})

onDeactivated(() => {
  isViewActive.value = false
  cancelScheduledPreview()
})

onUnmounted(() => {
  cancelScheduledPreview()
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
    basket.includeInferredRelations,
    basket.routineMode,
    basket.domainRules,
    basket.userGoal,
    basket.format,
    basket.redactHosts,
  ],
  () => {
    if (!isViewActive.value) return
    scheduleRefreshPreview()
  },
  { deep: true }
)

watch(formattedPreviewContent, () => {
  copiedParts.value = []
})

watch(
  () => [basket.objectIds, basket.routineIds, basket.savedQueryIds],
  () => {
    if (!isViewActive.value) return
    void refreshRelationsDiscovery()
  },
  { deep: true }
)

// A status left on screen next to a newer error reads as "it worked".
watch(error, (msg) => {
  if (msg) statusNotice.value = null
})

watch(preview, () => {
  showFullPreview.value = false
})

function handleApplySmartContext(res: SmartContextResult, mode: 'replace' | 'merge'): void {
  confirmDiscard(mode === 'replace' ? basket.totalCount : 0, () => {
    basket.applySmartSelection(res, mode)
    statusNotice.value = t('smartContext.appliedNotice', { count: res.items.length })
    leftTab.value = 'basket'
  })
}

function handleAddRelatedTables(items: Array<{ id: string; label: string }>): void {
  if (items.length === 0) return
  const labelMap: Record<string, string> = {}
  const ids = items.map((item) => {
    labelMap[item.id] = item.label
    return item.id
  })
  basket.addObjects(ids, labelMap)
  statusNotice.value = t('context.relationsAddedNotice', { count: ids.length })
}

function handleAddRelatedRoutines(items: Array<{ id: string; label: string }>): void {
  if (items.length === 0) return
  const labelMap: Record<string, string> = {}
  const ids = items.map((item) => {
    labelMap[item.id] = item.label
    return item.id
  })
  basket.addRoutines(ids, labelMap)
  statusNotice.value = t('context.relationsAddedNotice', { count: ids.length })
}

function handleAddRelatedQueries(items: Array<{ id: string; label: string }>): void {
  if (items.length === 0) return
  const labelMap: Record<string, string> = {}
  const ids = items.map((item) => {
    labelMap[item.id] = item.label
    return item.id
  })
  basket.addSavedQueries(ids, labelMap)
  statusNotice.value = t('context.relationsAddedNotice', { count: ids.length })
}

async function handleConfirmVirtualRelation(edge: ContextRelationEdge): Promise<void> {
  error.value = null
  expanding.value = true
  try {
    await api.confirmVirtualRelation({
      relation_key: edge.key,
      server_id: edge.server_id,
      database_name: edge.database_name,
      src_object_name: edge.src_object_name,
      src_column: edge.src_column,
      dst_object_name: edge.dst_object_name,
      dst_column: edge.dst_column,
      notes: edge.evidence || '',
    })
    statusNotice.value = t('context.relationsConfirmedNotice')
    await Promise.all([refreshRelationsDiscovery(), refreshPreview()])
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function handleRemoveVirtualRelation(edge: ContextRelationEdge): Promise<void> {
  if (!edge.dependency_id) return
  error.value = null
  expanding.value = true
  try {
    await api.deleteCatalogDependency(edge.dependency_id)
    statusNotice.value = t('context.relationsRemovedNotice')
    await Promise.all([refreshRelationsDiscovery(), refreshPreview()])
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function handleDismissRelation(edge: ContextRelationEdge): Promise<void> {
  error.value = null
  expanding.value = true
  try {
    await api.dismissInferredRelation(edge.key)
    statusNotice.value = t('context.relationsDismissedNotice')
    await Promise.all([refreshRelationsDiscovery(), refreshPreview()])
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function handleResetDismissedRelations(): Promise<void> {
  error.value = null
  expanding.value = true
  try {
    await api.resetDismissedRelations()
    statusNotice.value = t('context.relationsResetDismissedNotice')
    await Promise.all([refreshRelationsDiscovery(), refreshPreview()])
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function handleExpandFK(): Promise<void> {
  if (basket.objectIds.length === 0) return
  error.value = null
  expanding.value = true
  try {
    const before = basket.objectIds.length
    basket.addObjects(await api.expandOneHopFK(basket.objectIds))
    statusNotice.value =
      basket.objectIds.length > before
        ? t('context.fkExpandedNotice', { count: basket.objectIds.length })
        : t('context.expandNothingNotice')
    await resolveMissingLabels()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function handleExpandRoutines(): Promise<void> {
  if (basket.objectIds.length === 0) return
  error.value = null
  expanding.value = true
  try {
    const before = basket.routineIds.length
    basket.addRoutines(await api.expandReferencingRoutines(basket.objectIds))
    const added = basket.routineIds.length - before
    statusNotice.value =
      added > 0 ? t('context.routinesExpandedNotice', { count: added }) : t('context.expandNothingNotice')
    await resolveMissingLabels()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    expanding.value = false
  }
}

async function expandDatabaseInBasket(dbId: string): Promise<void> {
  const client = getApi()
  if (typeof client.listDatabaseCatalog !== 'function') return
  error.value = null
  expanding.value = true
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
  } finally {
    expanding.value = false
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
  confirmDiscard(basket.totalCount, () => {
    if (!basket.applyPreset(preset)) {
      error.value = t('context.presetCorruptError', { name: preset.name })
      return
    }
    if (enforceHostRedaction.value) {
      basket.redactHosts = true
    }
    statusNotice.value = t('context.presetAppliedNotice', { name: preset.name, count: basket.totalCount })
    void resolveMissingLabels()
  })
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
  <section class="flex flex-col gap-3 lg:h-[calc(100vh-4rem)] lg:min-h-[680px]">
    <header class="flex shrink-0 flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('context.title') }}</h2>
        <p class="text-xs text-slate-600">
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
      class="shrink-0 rounded-lg border px-4 py-2 text-xs"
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

    <!-- Fixed summary strip: selection, token budget, and feedback stay visible while panes scroll independently. -->
    <div
      data-testid="context-summary"
      class="shrink-0 space-y-2 rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-xs shadow-sm"
    >
      <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p class="min-w-0 text-slate-700">
          <span class="font-bold text-tejon-navy">{{ t('context.summaryLabel') }}</span>
          {{ selectionSummary || t('context.summaryEmpty') }}
        </p>
        <div class="flex flex-wrap items-center gap-2 text-[11px]">
          <span
            data-testid="token-estimate"
            class="text-slate-600"
            :class="{ 'opacity-60': previewLoading || previewFailed }"
          >
            {{ t('context.tokenEstimate', { tokens: fmt(contextSize.tokens), chars: fmt(contextSize.chars) }) }}
          </span>
          <label for="context-budget-select" class="font-medium text-slate-600">{{ t('context.tokenBudgetLabel') }}:</label>
          <select
            id="context-budget-select"
            v-model.number="tokenBudgetLimit"
            data-testid="token-budget-select"
            class="rounded border border-slate-300 bg-white px-1.5 py-0.5 text-[11px]"
          >
            <option v-for="tier in CONTEXT_BUDGET_TIERS" :key="tier" :value="tier">
              {{ tier / 1000 }}k
            </option>
          </select>
          <div class="h-2 w-24 overflow-hidden rounded-full bg-slate-200" aria-hidden="true">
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
          <span class="font-semibold" :class="overBudget ? 'text-red-700' : 'text-slate-600'">
            {{
              overBudget
                ? t('context.tokenBudgetOver')
                : tokenBudget.level === 'high'
                  ? t('context.tokenBudgetHigh')
                  : tokenBudget.level === 'caution'
                    ? t('context.tokenBudgetCaution')
                    : t('context.tokenBudgetSafe')
            }}
          </span>
        </div>
      </div>

      <p
        v-if="overBudget"
        role="status"
        data-testid="context-over-budget"
        class="rounded-lg border border-red-200 bg-red-50 px-3 py-1.5 text-red-800"
      >
        {{ t('context.overBudgetWarning', { tokens: fmt(contextSize.tokens), limit: `${tokenBudgetLimit / 1000}k` }) }}
      </p>

      <div
        v-if="error"
        role="alert"
        data-testid="context-error"
        class="flex items-start justify-between gap-2 rounded-lg bg-red-50 px-3 py-1.5 text-red-700"
      >
        <p class="max-h-32 min-w-0 overflow-y-auto whitespace-pre-wrap break-words">{{ error }}</p>
        <button type="button" :aria-label="t('context.dismissNotice')" class="shrink-0 font-bold hover:text-red-900" @click="error = null">×</button>
      </div>
      <div
        v-if="statusNotice"
        role="status"
        data-testid="context-status-notice"
        class="flex items-start justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 font-medium text-emerald-800"
      >
        <p class="min-w-0 break-words">{{ statusNotice }}</p>
        <button type="button" :aria-label="t('context.dismissNotice')" class="shrink-0 font-bold hover:text-emerald-950" @click="statusNotice = null">×</button>
      </div>
    </div>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:min-h-[440px] lg:grid-cols-12 lg:grid-rows-[minmax(0,1fr)]">
      <!-- Left pane: unified segmented tabs with independent scroll -->
      <div class="flex flex-col gap-2.5 lg:col-span-5 lg:h-full lg:min-h-0 lg:min-w-0">
        <div
          role="tablist"
          :aria-label="t('context.leftTabsAria')"
          class="flex shrink-0 flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-sm"
        >
          <button
            type="button"
            role="tab"
            data-testid="context-left-tab-suggest"
            :aria-selected="leftTab === 'suggest'"
            class="flex-1 rounded-lg px-2 py-1.5 text-center font-semibold transition"
            :class="leftTab === 'suggest' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
            @click="leftTab = 'suggest'"
          >
            {{ t('context.tab.suggest') }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="context-left-tab-catalog"
            :aria-selected="leftTab === 'catalog'"
            class="flex-1 rounded-lg px-2 py-1.5 text-center font-semibold transition"
            :class="leftTab === 'catalog' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
            @click="leftTab = 'catalog'"
          >
            {{ t('context.tab.catalog') }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="context-left-tab-basket"
            :aria-selected="leftTab === 'basket'"
            class="flex-1 rounded-lg px-2 py-1.5 text-center font-semibold transition"
            :class="leftTab === 'basket' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
            @click="leftTab = 'basket'"
          >
            {{ t('context.tab.basket', { count: basket.totalCount }) }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="context-left-tab-presets"
            :aria-selected="leftTab === 'presets'"
            class="flex-1 rounded-lg px-2 py-1.5 text-center font-semibold transition"
            :class="leftTab === 'presets' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
            @click="leftTab = 'presets'"
          >
            {{ t('context.tab.presets', { count: presets.length }) }}
          </button>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto pr-1">
          <div v-show="leftTab === 'suggest'">
            <SmartContextPanel @apply="handleApplySmartContext" />
          </div>

          <div v-show="leftTab === 'catalog'">
            <ContextCatalogBrowser
              @added-feedback="(count, db) => { statusNotice = t('context.catalogAddedNotice', { count, db }) }"
              @important-added="(count) => { statusNotice = t('context.importantAddedNotice', { count }) }"
            />
          </div>

          <div v-show="leftTab === 'basket'">
            <ContextBasketCard
              v-model:quick-query="quickQuery"
              :quick-results="quickResults"
              :busy="expanding"
              :item-weights="preview?.item_weights ?? []"
              :relations-discovery="relationsDiscovery"
              :relations-loading="relationsLoading"
              :relations-error="relationsError"
              @clear="confirmDiscard(basket.totalCount, basket.clearBasket)"
              @quick-search="runQuickSearch"
              @expand-db="expandDatabaseInBasket"
              @expand-fk="handleExpandFK"
              @expand-routines="handleExpandRoutines"
              @add-related-tables="handleAddRelatedTables"
              @add-related-routines="handleAddRelatedRoutines"
              @add-related-queries="handleAddRelatedQueries"
              @confirm-relation="handleConfirmVirtualRelation"
              @remove-virtual-relation="handleRemoveVirtualRelation"
              @dismiss-relation="handleDismissRelation"
              @reset-dismissed="handleResetDismissedRelations"
              @refresh-relations="refreshRelationsDiscovery"
            />
          </div>

          <div v-show="leftTab === 'presets'">
            <ContextPresetsCard
              :presets="presets"
              :saving="savingPreset"
              :basket-count="basket.totalCount"
              @save="handleSavePreset"
              @apply="handleApplyPreset"
              @delete="requestDeletePreset"
            />
          </div>
        </div>
      </div>

      <!-- Right pane: compact inline options toolbar + full-height live preview -->
      <div class="flex flex-col lg:col-span-7 lg:h-full lg:min-h-0 lg:min-w-0">
        <div
          data-testid="context-preview-card"
          class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-slate-200 bg-white p-4 shadow-sm"
        >
          <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2.5">
            <h3 class="text-sm font-bold text-tejon-navy">{{ t('context.previewTitle') }}</h3>

            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                data-testid="copy-context-btn"
                :disabled="basket.totalCount === 0 && !basket.attachedDiffContext"
                :title="basket.totalCount === 0 && !basket.attachedDiffContext ? t('context.actionNeedsSelection') : undefined"
                class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
                @click="handleCopyContext"
              >
                <Copy class="h-3.5 w-3.5" />
                {{ t('context.copyBtn') }}
              </button>
              <button
                type="button"
                data-testid="save-context-file-btn"
                :disabled="basket.totalCount === 0 && !basket.attachedDiffContext"
                :title="basket.totalCount === 0 && !basket.attachedDiffContext ? t('context.actionNeedsSelection') : undefined"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-45"
                @click="handleSaveFile"
              >
                <Download class="h-3.5 w-3.5" />
                {{ t('context.saveFileBtn') }}
              </button>
            </div>
          </div>

          <!-- Compact inline format, template, and privacy options toolbar -->
          <div class="mt-2.5 shrink-0 space-y-2 rounded-lg border border-slate-200 bg-slate-50/80 p-2.5 text-xs">
            <div data-testid="context-recipes-bar" class="flex flex-wrap items-center gap-1.5 text-[11px]">
              <span class="font-semibold text-slate-600">{{ t('context.recipesLabel') }}:</span>
              <button
                v-for="rec in CONTEXT_RECIPES"
                :key="rec.id"
                type="button"
                :data-testid="`recipe-${rec.id}`"
                class="rounded-full border border-slate-300 bg-white px-2.5 py-0.5 font-semibold text-tejon-navy transition hover:border-tejon-emerald hover:bg-emerald-50"
                @click="applyRecipe(rec)"
              >
                {{ t(rec.labelKey) }}
              </button>
              <button
                type="button"
                data-testid="toggle-goal-rules-btn"
                :aria-expanded="showGoalRules"
                class="ml-auto rounded-full border px-2.5 py-0.5 font-semibold transition"
                :class="
                  showGoalRules || basket.userGoal.trim() || basket.domainRules.trim()
                    ? 'border-indigo-300 bg-indigo-50 text-indigo-900'
                    : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'
                "
                @click="showGoalRules = !showGoalRules"
              >
                {{ t('context.goalRulesToggle') }}
              </button>
            </div>

            <div
              v-if="showGoalRules"
              data-testid="context-goal-rules-panel"
              class="grid grid-cols-1 gap-2 rounded-lg border border-indigo-200 bg-white p-2 sm:grid-cols-2"
            >
              <div>
                <label for="context-user-goal" class="block text-[11px] font-semibold text-tejon-navy">
                  {{ t('context.userGoalLabel') }}
                </label>
                <textarea
                  id="context-user-goal"
                  v-model="basket.userGoal"
                  rows="2"
                  data-testid="context-user-goal-input"
                  :placeholder="t('context.userGoalPlaceholder')"
                  class="mt-1 w-full rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
                />
              </div>
              <div>
                <label for="context-domain-rules" class="block text-[11px] font-semibold text-tejon-navy">
                  {{ t('context.domainRulesLabel') }}
                </label>
                <textarea
                  id="context-domain-rules"
                  v-model="basket.domainRules"
                  rows="2"
                  data-testid="context-domain-rules-input"
                  :placeholder="t('context.domainRulesPlaceholder')"
                  class="mt-1 w-full rounded border border-slate-300 px-2 py-1 text-[11px] focus:border-tejon-emerald focus:outline-none"
                />
                <p class="mt-0.5 text-[10px] text-slate-500">{{ t('context.domainRulesRedactedHint') }}</p>
              </div>
            </div>

            <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div class="flex items-center gap-2">
                <label for="context-format-select" class="shrink-0 text-[11px] font-semibold text-slate-700">{{ t('context.formatLabel') }}</label>
                <select
                  id="context-format-select"
                  v-model="basket.format"
                  data-testid="format-select"
                  class="min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                >
                  <option value="markdown">{{ t('context.formatMarkdown') }}</option>
                  <option value="mschema">{{ t('context.formatMSchema') }}</option>
                  <option value="mermaid">{{ t('context.formatMermaid') }}</option>
                  <option value="json">{{ t('context.formatJson') }}</option>
                </select>
              </div>

              <div class="flex items-center gap-2">
                <label for="context-routine-mode-select" class="shrink-0 text-[11px] font-semibold text-slate-700">{{ t('context.routineModeLabel') }}</label>
                <select
                  id="context-routine-mode-select"
                  v-model="basket.routineMode"
                  data-testid="routine-mode-select"
                  class="min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                >
                  <option value="full">{{ t('context.routineModeFull') }}</option>
                  <option value="summary">{{ t('context.routineModeSummary') }}</option>
                </select>
              </div>

              <div class="flex items-center gap-2">
                <label for="context-template-select" class="shrink-0 text-[11px] font-semibold text-slate-700">{{ t('context.templateLabel') }}</label>
                <select
                  id="context-template-select"
                  v-model="selectedTemplate"
                  data-testid="prompt-template-select"
                  class="min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                >
                  <option value="pure">{{ t('context.templatePure') }}</option>
                  <option value="explain_arch">{{ t('context.templateExplainArch') }}</option>
                  <option value="conditional_rules">{{ t('context.templateConditionalRules') }}</option>
                  <option value="safe_sql">{{ t('context.templateSafeSql') }}</option>
                  <option value="security_review">{{ t('context.templateSecurityReview') }}</option>
                </select>
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[11px]">
              <label
                class="inline-flex items-center gap-1.5"
                :class="enforceHostRedaction ? 'cursor-not-allowed opacity-75' : 'cursor-pointer'"
              >
                <input
                  v-model="basket.redactHosts"
                  type="checkbox"
                  :disabled="enforceHostRedaction"
                  data-testid="redact-hosts-toggle"
                  class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald disabled:cursor-not-allowed"
                />
                <span class="font-medium text-slate-700">{{ t('context.redactHosts') }}</span>
              </label>

              <label class="inline-flex cursor-pointer items-center gap-1.5">
                <input
                  v-model="basket.includePermissions"
                  type="checkbox"
                  data-testid="include-perms-toggle"
                  class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
                />
                <span class="font-medium text-slate-700">{{ t('context.includePermissions') }}</span>
              </label>

              <label class="inline-flex cursor-pointer items-center gap-1.5">
                <input
                  v-model="basket.includeInferredRelations"
                  type="checkbox"
                  data-testid="include-inferred-toggle"
                  class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
                />
                <span class="font-medium text-slate-700">{{ t('context.includeInferredRelations') }}</span>
              </label>

              <label class="inline-flex cursor-pointer items-center gap-1.5">
                <input
                  v-model="basket.autoClearClipboard"
                  type="checkbox"
                  data-testid="autoclear-clipboard-toggle"
                  class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
                />
                <span class="font-medium text-slate-700">{{ t('context.autoClearClipboard') }}</span>
              </label>
            </div>

            <PolicyBanner
              v-if="enforceHostRedaction"
              test-id="context-redaction-policy-banner"
              :message="t('context.redactionPolicyBanner')"
            />
          </div>

          <div
            v-if="basket.attachedDiffContext"
            data-testid="attached-diff-banner"
            class="mt-2.5 flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-indigo-200 bg-indigo-50 px-3 py-2 text-xs text-indigo-950"
          >
            <div class="space-y-0.5">
              <span class="block font-semibold">
                {{ t('history.attachedDiffBanner', { title: basket.attachedDiffContext.title }) }}
              </span>
              <span
                v-if="basket.format !== 'markdown'"
                data-testid="attached-diff-markdown-only-hint"
                class="block text-[11px] text-amber-800"
              >
                {{ t('context.diffMarkdownOnlyHint') }}
              </span>
              <span
                v-else-if="basket.totalCount > 0"
                data-testid="attached-diff-alias-scope-hint"
                class="block text-[11px] text-indigo-800"
              >
                {{ t('context.attachedDiffAliasScopeHint') }}
              </span>
            </div>
            <button
              type="button"
              data-testid="clear-attached-diff-btn"
              class="rounded border border-indigo-300 bg-white px-2 py-0.5 text-[11px] font-semibold text-indigo-900 hover:bg-indigo-100"
              @click="basket.clearAttachedDiffContext()"
            >
              {{ t('history.clearAttachedDiffBtn') }}
            </button>
          </div>

          <div class="mt-2.5 flex shrink-0 flex-wrap gap-2">
            <button
              type="button"
              data-testid="copy-inference-prompt-btn"
              :disabled="basket.totalCount === 0"
              :title="basket.totalCount === 0 ? t('context.actionNeedsSelection') : undefined"
              class="inline-flex items-center gap-1.5 rounded-lg border border-indigo-300 bg-indigo-50 px-3 py-1.5 text-xs font-semibold text-indigo-900 hover:bg-indigo-100 disabled:cursor-not-allowed disabled:opacity-45"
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
            class="mt-2.5 shrink-0"
          />

          <div
            data-testid="context-knowledge-strip"
            class="mt-2.5 flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-[11px] text-slate-700"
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

          <!-- Context Health Strip & Top Token Weights -->
          <div
            v-if="basket.totalCount > 0 && preview?.health"
            data-testid="context-health-strip"
            class="mt-2 shrink-0 space-y-1.5 rounded-lg border border-slate-200 bg-slate-50/90 px-3 py-2 text-[11px]"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex flex-wrap items-center gap-2 text-slate-700">
                <span class="rounded bg-white px-1.5 py-0.5 font-semibold text-tejon-navy ring-1 ring-slate-200">
                  {{ t('context.healthTablesNotes', { noted: preview.health.tables_with_notes, total: preview.health.total_tables }) }}
                </span>
                <span class="rounded bg-white px-1.5 py-0.5 font-medium text-slate-700 ring-1 ring-slate-200">
                  {{ t('context.healthRelations', { fks: preview.health.declared_fk_count, inferred: preview.health.inferred_rel_count }) }}
                </span>
                <span
                  v-if="preview.health.total_routines > 0"
                  class="rounded bg-white px-1.5 py-0.5 font-medium ring-1 ring-slate-200"
                  :class="preview.health.routine_token_pct >= 60 ? 'text-amber-800' : 'text-slate-700'"
                >
                  {{ t('context.healthRoutineShare', { pct: preview.health.routine_token_pct }) }}
                </span>
              </div>

              <div class="flex flex-wrap items-center gap-1.5">
                <button
                  v-if="preview.health.routine_token_pct >= 60 && basket.routineMode === 'full' && preview.health.total_routines > 0"
                  type="button"
                  data-testid="switch-routine-summary-btn"
                  class="rounded-md bg-amber-100 px-2 py-0.5 font-semibold text-amber-900 hover:bg-amber-200"
                  @click="basket.routineMode = 'summary'"
                >
                  {{ t('context.healthSwitchRoutineSummary') }}
                </button>
                <button
                  v-if="basket.format === 'markdown' && contextSize.tokens > tokenBudgetLimit * 0.75"
                  type="button"
                  data-testid="switch-mschema-btn"
                  class="rounded-md bg-emerald-100 px-2 py-0.5 font-semibold text-emerald-900 hover:bg-emerald-200"
                  @click="basket.format = 'mschema'"
                >
                  {{ t('context.healthSwitchMSchema') }}
                </button>
                <button
                  v-if="(preview.item_weights?.length ?? 0) > 0"
                  type="button"
                  data-testid="toggle-weights-btn"
                  :aria-expanded="showWeightsPanel"
                  class="rounded-md border border-slate-300 bg-white px-2 py-0.5 font-semibold text-tejon-navy hover:bg-slate-100"
                  @click="showWeightsPanel = !showWeightsPanel"
                >
                  {{ t('context.weightsToggleBtn', { count: Math.min(preview.item_weights?.length ?? 0, 8) }) }}
                </button>
              </div>
            </div>

            <div
              v-if="showWeightsPanel && (preview.item_weights?.length ?? 0) > 0"
              data-testid="context-weights-list"
              class="grid grid-cols-1 gap-1 border-t border-slate-200 pt-1.5 sm:grid-cols-2"
            >
              <div
                v-for="w in (preview.item_weights ?? []).slice(0, 8)"
                :key="`${w.kind}:${w.id}`"
                class="flex items-center justify-between gap-2 rounded border border-slate-200 bg-white px-2 py-1 text-[10px]"
              >
                <span class="min-w-0 truncate font-medium text-tejon-navy">{{ w.label }}</span>
                <span class="flex shrink-0 items-center gap-1.5 text-slate-600">
                  <span>~{{ fmt(w.estimated_tokens) }} tok ({{ w.percent }}%)</span>
                  <button
                    type="button"
                    :data-testid="`remove-weight-${w.kind}-${w.id}`"
                    :aria-label="t('context.removeItemAria', { label: w.label })"
                    class="rounded px-1 font-bold text-slate-500 hover:bg-red-50 hover:text-red-700"
                    @click="removeWeightedItem(w)"
                  >
                    ×
                  </button>
                </span>
              </div>
            </div>
          </div>

          <!-- Multi-part copy bar (1/N) when context exceeds active token budget -->
          <div
            v-if="contextParts.length > 1"
            data-testid="context-multipart-bar"
            class="mt-2 flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-300 bg-amber-50 px-3 py-1.5 text-[11px] text-amber-950"
          >
            <span class="font-semibold">
              {{ t('context.multipartTitle', { total: contextParts.length, limit: `${tokenBudgetLimit / 1000}k` }) }}
            </span>
            <div class="flex flex-wrap items-center gap-1.5">
              <button
                v-for="part in contextParts"
                :key="part.index"
                type="button"
                :data-testid="`copy-part-btn-${part.index}`"
                class="inline-flex items-center gap-1 rounded-md border px-2 py-0.5 font-semibold transition"
                :class="
                  copiedParts.includes(part.index)
                    ? 'border-emerald-400 bg-emerald-100 text-emerald-900'
                    : 'border-amber-400 bg-white text-amber-950 hover:bg-amber-100'
                "
                @click="copySplitPart(part)"
              >
                <Copy class="h-3 w-3" />
                {{ t('context.multipartCopyBtn', { index: part.index, total: part.total }) }}
                <span v-if="copiedParts.includes(part.index)" aria-hidden="true">✓</span>
              </button>
            </div>
          </div>

          <div
            v-if="basket.totalCount === 0"
            data-testid="context-empty-guide"
            class="mt-2 shrink-0 space-y-0.5 rounded-lg border border-dashed border-emerald-300 bg-emerald-50/50 p-2.5 text-[11px] leading-snug text-slate-700"
          >
            <p class="font-bold text-tejon-navy">{{ t('context.emptyGuideTitle') }}</p>
            <p>{{ t('context.emptyGuideStep1') }}</p>
            <p>{{ t('context.emptyGuideStep2') }}</p>
            <p>{{ t('context.emptyGuideStep3') }}</p>
          </div>

          <pre
            data-testid="context-preview-code"
            class="mt-2.5 min-h-[140px] lg:min-h-0 flex-1 overflow-auto rounded-lg bg-slate-950 p-4 text-xs leading-relaxed text-slate-100"
          >{{ previewLoading ? t('context.generatingPreview') : visiblePreview }}</pre>
          <p
            v-if="!previewLoading && visiblePreview.length < formattedPreviewContent.length"
            data-testid="context-preview-truncated"
            class="mt-2 flex shrink-0 flex-wrap items-center justify-between gap-2 text-[11px] text-slate-600"
          >
            <span>
              {{ t('context.previewTruncated', { shown: fmt(visiblePreview.length), total: fmt(formattedPreviewContent.length) }) }}
            </span>
            <button
              type="button"
              class="font-semibold text-tejon-emerald-dark hover:underline"
              @click="showFullPreview = true"
            >
              {{ t('context.previewShowAll') }}
            </button>
          </p>
        </div>
      </div>
    </div>

    <ConfirmDialog
      :open="Boolean(pendingDiscard)"
      :title="t('context.discardTitle')"
      :message="pendingDiscard ? t('context.discardBody', { count: pendingDiscard.count }) : ''"
      :confirm-label="t('context.discardConfirmBtn')"
      variant="danger"
      test-id="discard-basket-confirm-modal"
      confirm-test-id="confirm-discard-basket-btn"
      cancel-test-id="cancel-discard-basket-btn"
      @confirm="runPendingDiscard"
      @cancel="pendingDiscard = null"
    />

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
