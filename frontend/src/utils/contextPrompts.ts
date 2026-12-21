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

interface FenceState {
  char: '`' | '~'
  len: number
  header: string
}

const FENCE_LINE_RE = /^[ \t]*(`{3,}|~{3,})([^\r\n]*)$/

function updateFenceState(text: string, initial: FenceState | null): FenceState | null {
  let state = initial
  for (const line of text.split('\n')) {
    const clean = line.endsWith('\r') ? line.slice(0, -1) : line
    const m = FENCE_LINE_RE.exec(clean)
    if (!m) continue
    const marker = m[1]!
    const rest = m[2] ?? ''
    if (state === null) {
      state = {
        char: marker[0] as '`' | '~',
        len: marker.length,
        header: clean.trim(),
      }
    } else if (marker[0] === state.char && marker.length >= state.len && rest.trim() === '') {
      state = null
    }
  }
  return state
}

function snapToGraphemeBoundary(text: string, maxLen: number): number {
  if (maxLen >= text.length) return text.length
  const SegmenterCtor = (Intl as { Segmenter?: new (loc?: string, opts?: { granularity: 'grapheme' }) => { segment(s: string): Iterable<{ index: number; segment: string }> } }).Segmenter
  if (typeof SegmenterCtor === 'function') {
    const seg = new SegmenterCtor(undefined, { granularity: 'grapheme' })
    let lastFit = 0
    for (const part of seg.segment(text)) {
      const end = part.index + part.segment.length
      if (end <= maxLen) {
        lastFit = end
      } else {
        return lastFit > 0 ? lastFit : end
      }
    }
    return text.length
  }
  // Fallback when Intl.Segmenter is unavailable: avoid splitting surrogate pairs, combining marks, or ZWJ sequences.
  let cut = maxLen
  while (cut > 0) {
    const prev = text.charCodeAt(cut - 1)
    const curr = text.charCodeAt(cut)
    const insideSurrogate = prev >= 0xd800 && prev <= 0xdbff && curr >= 0xdc00 && curr <= 0xdfff
    const prevIsZWJ = prev === 0x200d
    const currIsZWJ = curr === 0x200d
    const currIsCombining = /^\p{M}/u.test(text.slice(cut, cut + 2))
    if (!insideSurrogate && !prevIsZWJ && !currIsZWJ && !currIsCombining) {
      return cut
    }
    cut--
  }
  return Math.min(text.length, Math.max(1, maxLen))
}

function findCleanSplitIndex(text: string, maxLen: number): number {
  if (text.length <= maxLen) return text.length
  const minAccept = Math.floor(maxLen * 0.45)
  for (const marker of SPLIT_MARKERS) {
    const idx = text.lastIndexOf(marker, maxLen)
    if (idx >= minAccept) {
      return idx + 1 // keep leading newline cleanly at boundary
    }
  }
  return snapToGraphemeBoundary(text, maxLen)
}

/**
 * Splits a large AI context into cleanly bounded parts (1/N .. N/N) at section/table
 * boundaries, keeping fenced code blocks balanced and never splitting grapheme clusters.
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

  const framingReserve = 160
  const bodyCap = Math.max(120, maxCharsPerPart - framingReserve)
  const rawChunks: string[] = []
  let remaining = content
  let openFence: FenceState | null = null

  while (remaining.length > 0) {
    const reopenPrefix = openFence ? `${openFence.header}\n` : ''
    const avail = Math.max(40, bodyCap - reopenPrefix.length)
    let piece: string
    let hasMore: boolean
    if (remaining.length <= avail) {
      piece = `${reopenPrefix}${remaining.trimEnd()}`
      remaining = ''
      hasMore = false
    } else {
      const cut = findCleanSplitIndex(remaining, avail)
      const head = remaining.slice(0, cut)
      const nextRemaining = remaining.slice(cut)
      // Preserve exact boundary characters when splitting mid-line (no leading newline trimmed).
      const isLineBoundary = head.endsWith('\n') || nextRemaining.startsWith('\n')
      piece = `${reopenPrefix}${isLineBoundary ? head.trimEnd() : head}`
      remaining = isLineBoundary ? nextRemaining.replace(/^\n+/, '') : nextRemaining
      hasMore = remaining.length > 0
    }
    const nextFence = updateFenceState(piece, null)
    if (hasMore && nextFence !== null) {
      piece = `${piece}\n${nextFence.char.repeat(nextFence.len)}`
      openFence = nextFence
    } else {
      openFence = null
    }
    rawChunks.push(piece)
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
