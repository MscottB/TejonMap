import type { MessageKey } from '../i18n'
import type { ExportFormat, RoutineExportMode } from '../types/api'

export type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

export type PromptTemplateId =
  | 'pure'
  | 'explain_arch'
  | 'conditional_rules'
  | 'safe_sql'
  | 'security_review'

export type ContextRecipeId = 'safe_sql' | 'debug_sp' | 'understand_model' | 'security_audit'

export interface ContextRecipe {
  id: ContextRecipeId
  labelKey: MessageKey
  format: ExportFormat
  routineMode: RoutineExportMode
  template: PromptTemplateId
  includePermissions: boolean
  includeInferredRelations: boolean
}

export const CONTEXT_RECIPES: readonly ContextRecipe[] = [
  {
    id: 'safe_sql',
    labelKey: 'context.recipe.safe_sql' as MessageKey,
    format: 'mschema',
    routineMode: 'summary',
    template: 'safe_sql',
    includePermissions: false,
    includeInferredRelations: true,
  },
  {
    id: 'debug_sp',
    labelKey: 'context.recipe.debug_sp' as MessageKey,
    format: 'markdown',
    routineMode: 'full',
    template: 'conditional_rules',
    includePermissions: false,
    includeInferredRelations: true,
  },
  {
    id: 'understand_model',
    labelKey: 'context.recipe.understand_model' as MessageKey,
    format: 'mschema',
    routineMode: 'summary',
    template: 'explain_arch',
    includePermissions: false,
    includeInferredRelations: true,
  },
  {
    id: 'security_audit',
    labelKey: 'context.recipe.security_audit' as MessageKey,
    format: 'markdown',
    routineMode: 'summary',
    template: 'security_review',
    includePermissions: true,
    includeInferredRelations: false,
  },
] as const

export const CONTEXT_BUDGET_TIERS = [4000, 8000, 16000, 32000, 64000, 128000] as const

export interface TokenBudgetStatus {
  percent: number
  level: 'safe' | 'caution' | 'high'
}

export interface ContextSplitPart {
  index: number
  total: number
  content: string
  chars: number
  tokens: number
}

export function getPromptTemplatePrefix(templateId: PromptTemplateId, t: TranslateFn): string {
  if (templateId === 'pure') {
    return ''
  }
  return t(`context.promptPrefix.${templateId}` as MessageKey)
}

export function formatContextWithTemplate(
  rawContent: string,
  templateId: PromptTemplateId,
  t: TranslateFn
): string {
  if (!rawContent || templateId === 'pure') {
    return rawContent
  }
  return `${getPromptTemplatePrefix(templateId, t)}${rawContent}`
}

// Rough guide only: ~4 characters per token (the Go exporter uses the same rule); real tokenizers vary by model.
export function estimateTokens(chars: number): number {
  return chars > 0 ? Math.ceil(chars / 4) : 0
}

export function computeTokenBudget(tokens: number, limit: number): TokenBudgetStatus {
  if (limit <= 0 || tokens <= 0) {
    return { percent: 0, level: 'safe' }
  }
  const percent = Math.min(100, Math.round((tokens / limit) * 100))
  if (tokens >= limit * 0.9) {
    return { percent, level: 'high' }
  }
  if (tokens >= limit * 0.65) {
    return { percent, level: 'caution' }
  }
  return { percent, level: 'safe' }
}

const SPLIT_MARKERS = ['\n## ', '\n### ', '\n# Table:', '\n【', '\n\n', '\n']

function findCleanSplitIndex(text: string, maxLen: number): number {
  if (text.length <= maxLen) return text.length
  const minAccept = Math.floor(maxLen * 0.45)
  for (const marker of SPLIT_MARKERS) {
    const idx = text.lastIndexOf(marker, maxLen)
    if (idx >= minAccept) {
      return idx + 1 // keep leading newline cleanly at boundary
    }
  }
  return maxLen
}

/**
 * Splits a large AI context into cleanly bounded parts (1/N .. N/N) at section/table
 * boundaries so users can paste into chat models with smaller message limits.
 */
export function splitContextIntoParts(
  content: string,
  maxCharsPerPart: number,
  _format?: ExportFormat
): ContextSplitPart[] {
  if (!content) return []
  if (maxCharsPerPart < 200 || content.length <= maxCharsPerPart) {
    return [
      {
        index: 1,
        total: 1,
        content,
        chars: content.length,
        tokens: estimateTokens(content.length),
      },
    ]
  }

  const framingReserve = 140
  const bodyCap = Math.max(120, maxCharsPerPart - framingReserve)
  const rawChunks: string[] = []
  let remaining = content

  while (remaining.length > 0) {
    if (remaining.length <= bodyCap) {
      rawChunks.push(remaining.trimEnd())
      break
    }
    const cut = findCleanSplitIndex(remaining, bodyCap)
    rawChunks.push(remaining.slice(0, cut).trimEnd())
    remaining = remaining.slice(cut).replace(/^\n+/, '')
  }

  const total = rawChunks.length
  return rawChunks.map((chunk, i) => {
    const index = i + 1
    const header =
      index < total
        ? `[Part ${index}/${total} — Wait for all ${total} parts before answering]`
        : `[Part ${index}/${total} — Final part, you may answer now]`
    const footer =
      index < total
        ? `[End of Part ${index}/${total} — Reply "OK" and wait for Part ${index + 1}/${total}]`
        : `[End of Part ${index}/${total}]`
    const framed = `${header}\n\n${chunk}\n\n${footer}`
    return {
      index,
      total,
      content: framed,
      chars: framed.length,
      tokens: estimateTokens(framed.length),
    }
  })
}
