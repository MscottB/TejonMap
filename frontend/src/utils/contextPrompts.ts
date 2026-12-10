import type { MessageKey } from '../i18n'

export type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

export type PromptTemplateId =
  | 'pure'
  | 'explain_arch'
  | 'conditional_rules'
  | 'safe_sql'
  | 'security_review'

export const CONTEXT_BUDGET_TIERS = [8000, 32000, 128000] as const

export interface TokenBudgetStatus {
  percent: number
  level: 'safe' | 'caution' | 'high'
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
