import { computed, ref, type Ref } from 'vue'
import type { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'

type TranslateFn = ReturnType<typeof useI18n>['t']
import { api, type ExportResult } from '../types/api'
import {
  computeTokenBudget,
  estimateTokens,
  formatContextWithTemplate,
  getPromptTemplatePrefix,
  splitContextIntoParts,
  type ContextSplitPart,
  type PromptTemplateId,
} from '../utils/contextPrompts'

export function useContextPreview(
  t: TranslateFn,
  error: Ref<string | null>,
  statusNotice: Ref<string | null>,
  options?: { debounceMs?: number }
) {
  const basket = useContextBasketStore()
  const preview = ref<ExportResult | null>(null)
  const previewLoading = ref(false)
  const previewFailed = ref(false)
  const selectedTemplate = ref<PromptTemplateId>('pure')
  const tokenBudgetLimit = computed({
    get: () => basket.tokenBudgetLimit,
    set: (val: number) => {
      basket.tokenBudgetLimit = val
    },
  })
  const lastPreviewSignature = ref('')
  const debounceMs =
    options?.debounceMs !== undefined
      ? options.debounceMs
      : import.meta.env.MODE === 'test'
        ? 0
        : 200

  let inFlightPreview: Promise<void> | null = null
  let previewRequestSeq = 0
  let debounceTimer: ReturnType<typeof setTimeout> | null = null

  function cancelScheduledPreview(): void {
    if (debounceTimer !== null) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  function scheduleRefreshPreview(): void {
    cancelScheduledPreview()
    if (debounceMs <= 0) {
      void refreshPreview()
      return
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void refreshPreview()
    }, debounceMs)
  }

  const formattedPreviewContent = computed(() => {
    const base = formatContextWithTemplate(preview.value?.content ?? '', selectedTemplate.value, t)
    if (basket.format !== 'markdown') return base
    const diffMd = basket.attachedDiffContext?.markdown?.trim()
    if (!diffMd) return base
    if (!base.trim()) return diffMd
    const aliasNote = t('context.attachedDiffAliasScopeNote')
    return `${base}\n\n---\n\n> ${aliasNote}\n\n${diffMd}`
  })

  // Measured on what Copy actually sends (prompt template included), not on the backend's raw export.
  const contextSize = computed(() => {
    const chars = formattedPreviewContent.value.length
    return { chars, tokens: estimateTokens(chars) }
  })

  const tokenBudget = computed(() =>
    computeTokenBudget(contextSize.value.tokens, tokenBudgetLimit.value)
  )

  const contextParts = computed<ContextSplitPart[]>(() =>
    splitContextIntoParts(formattedPreviewContent.value, tokenBudgetLimit.value * 4, basket.format)
  )

  function currentPreviewSignature(): string {
    return JSON.stringify(basket.toExportRequest())
  }

  function isPreviewStale(): boolean {
    return currentPreviewSignature() !== lastPreviewSignature.value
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
          previewFailed.value = false
          lastPreviewSignature.value = sig
        }
      } catch (err) {
        if (seq === previewRequestSeq) {
          previewFailed.value = true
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
    cancelScheduledPreview()
    const sig = currentPreviewSignature()
    if (inFlightPreview && lastPreviewSignature.value !== sig) {
      await inFlightPreview
    }
    if (currentPreviewSignature() !== lastPreviewSignature.value || !preview.value) {
      await refreshPreview()
    } else if (inFlightPreview) {
      await inFlightPreview
    }
    if (currentPreviewSignature() !== lastPreviewSignature.value || !preview.value) {
      return null
    }
    return preview.value
  }

  async function copyTextWithOptionalClear(text: string, label: string): Promise<void> {
    const autoCleared = await basket.copyWithAutoClear(text)
    statusNotice.value = autoCleared
      ? t('context.copiedAutoClear', { label })
      : t('context.copiedSimple', { label })
  }

  async function handleCopyContext(): Promise<void> {
    error.value = null
    try {
      if (basket.totalCount > 0) {
        const fresh = await ensureFreshPreview()
        if (!fresh) return
      }
      const payloadText = formattedPreviewContent.value
      if (!payloadText.trim()) return
      await copyTextWithOptionalClear(payloadText, t('context.contextLabel'))
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  }

  async function handleCopyPart(part: ContextSplitPart): Promise<boolean> {
    error.value = null
    const requestedIndex = part.index
    const prevTotal = part.total
    try {
      if (basket.totalCount > 0) {
        const fresh = await ensureFreshPreview()
        if (!fresh) return false
      }
      const freshParts = contextParts.value
      const freshPart = freshParts.find((p) => p.index === requestedIndex)
      if (!freshPart || !freshPart.content.trim()) {
        error.value = t('context.multipartPartMissingAfterRefresh', {
          index: requestedIndex,
          prev: prevTotal,
          next: freshParts.length,
        })
        return false
      }
      const label = t('context.multipartPartLabel', { index: freshPart.index, total: freshPart.total })
      await copyTextWithOptionalClear(freshPart.content, label)
      if (freshPart.total !== prevTotal && statusNotice.value) {
        statusNotice.value += t('context.multipartTotalChangedSuffix', {
          prev: prevTotal,
          next: freshPart.total,
        })
      }
      return true
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      return false
    }
  }

  async function handleSaveFile(): Promise<void> {
    error.value = null
    try {
      if (basket.attachedDiffContext && basket.format === 'markdown') {
        if (basket.totalCount > 0) {
          const fresh = await ensureFreshPreview()
          if (!fresh) return
        }
        const path = await api.saveTextExportFile(
          'tejonmap-ai-diff-context.md',
          'Markdown (*.md)',
          '*.md',
          formattedPreviewContent.value
        )
        if (path) {
          statusNotice.value = t('context.fileSavedNotice', { path })
        }
        return
      }
      const fresh = await ensureFreshPreview()
      if (!fresh) return
      const req = {
        ...basket.toExportRequest(),
        prompt_prefix: getPromptTemplatePrefix(selectedTemplate.value, t),
      }
      const path = await api.saveAIContextFile(req)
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
      const fresh = await ensureFreshPreview()
      if (!fresh) return
      const prompt = await api.buildManualInferencePrompt(basket.toExportRequest())
      await copyTextWithOptionalClear(prompt, t('context.promptLabel'))
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  }

  return {
    preview,
    previewLoading,
    previewFailed,
    selectedTemplate,
    tokenBudgetLimit,
    tokenBudget,
    contextSize,
    contextParts,
    formattedPreviewContent,
    lastPreviewSignature,
    currentPreviewSignature,
    isPreviewStale,
    refreshPreview,
    scheduleRefreshPreview,
    cancelScheduledPreview,
    ensureFreshPreview,
    handleCopyContext,
    handleCopyPart,
    handleSaveFile,
    handleCopyInferencePrompt,
  }
}
