import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import type {
  ContextPresetRecord,
  ExportFormat,
  ExportRequest,
  RoutineExportMode,
  SmartContextResult,
} from '../types/api'
import { useAppStore } from './app'

interface SelectionSnapshot {
  server_ids?: string[]
  database_ids?: string[]
  object_ids?: string[]
  routine_ids?: string[]
  link_ids?: string[]
  saved_query_ids?: string[]
  include_permissions?: boolean
  include_inferred_relations?: boolean
  routine_mode?: RoutineExportMode
  domain_rules?: string
  user_goal?: string
  token_budget_limit?: number
}

function addUnique(list: string[], id: string): string[] {
  if (!id || list.includes(id)) return list
  return [...list, id]
}

function mergeUnique(list: string[], ids: string[]): string[] {
  // Set lookup: "whole database" adds thousands of ids at once and includes() made that quadratic.
  const seen = new Set(list)
  const next = [...list]
  for (const id of ids) {
    if (id && !seen.has(id)) {
      seen.add(id)
      next.push(id)
    }
  }
  return next
}

export const useContextBasketStore = defineStore('contextBasket', () => {
  const serverIds = ref<string[]>([])
  const databaseIds = ref<string[]>([])
  const objectIds = ref<string[]>([])
  const routineIds = ref<string[]>([])
  const linkIds = ref<string[]>([])
  const savedQueryIds = ref<string[]>([])
  const attachedDiffContext = ref<{ title: string; markdown: string } | null>(null)
  const labels = ref<Record<string, string>>({})
  const includePermissions = ref(false)
  const includeInferredRelations = ref(true)
  const routineMode = ref<RoutineExportMode>('full')
  const domainRules = ref('')
  const userGoal = ref('')
  const tokenBudgetLimit = ref<number>(8000)
  const format = ref<ExportFormat>('markdown')
  const redactHosts = ref(true)
  const autoClearClipboard = ref(true)
  let clearTimer: ReturnType<typeof setTimeout> | null = null

  function clearClipboardTimer(): void {
    if (clearTimer !== null) {
      clearTimeout(clearTimer)
      clearTimer = null
    }
  }

interface WailsClipboardRuntime {
  ClipboardSetText?: (text: string) => Promise<boolean>
  ClipboardGetText?: () => Promise<string>
}

function getWailsClipboard(): WailsClipboardRuntime | undefined {
  if (typeof window === 'undefined') return undefined
  return (window as { runtime?: WailsClipboardRuntime }).runtime
}

async function writeClipboardText(text: string): Promise<void> {
  const rt = getWailsClipboard()
  if (rt?.ClipboardSetText) {
    const ok = await rt.ClipboardSetText(text)
    if (ok === false) {
      throw new Error('Clipboard write failed')
    }
    return
  }
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text)
    return
  }
  throw new Error('Clipboard API unavailable')
}

async function readClipboardText(): Promise<string | null> {
  const rt = getWailsClipboard()
  if (rt?.ClipboardGetText) {
    return await rt.ClipboardGetText()
  }
  if (typeof navigator !== 'undefined' && navigator.clipboard?.readText) {
    return await navigator.clipboard.readText()
  }
  return null
}

  async function copyWithAutoClear(text: string): Promise<boolean> {
    clearClipboardTimer()
    await writeClipboardText(text)
    if (autoClearClipboard.value) {
      clearTimer = setTimeout(() => {
        clearTimer = null
        void (async () => {
          try {
            const current = await readClipboardText()
            if (current === text) {
              await writeClipboardText('')
            }
          } catch {
            // Best-effort auto-clear; do not disturb user when window is unfocused
          }
        })()
      }, 60_000)
      return true
    }
    return false
  }

  const totalCount = computed(
    () =>
      serverIds.value.length +
      databaseIds.value.length +
      objectIds.value.length +
      routineIds.value.length +
      linkIds.value.length +
      savedQueryIds.value.length
  )

  function setLabel(id: string, label?: string): void {
    if (id && label && label.trim()) {
      labels.value = { ...labels.value, [id]: label.trim() }
    }
  }

  function labelFor(id: string): string {
    return labels.value[id] || id
  }

  function addServer(id: string, label?: string): void {
    serverIds.value = addUnique(serverIds.value, id)
    setLabel(id, label)
  }

  function addServers(ids: string[], labelMap?: Record<string, string>): void {
    serverIds.value = mergeUnique(serverIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeServer(id: string): void {
    serverIds.value = serverIds.value.filter((item) => item !== id)
  }

  function addDatabase(id: string, label?: string): void {
    databaseIds.value = addUnique(databaseIds.value, id)
    setLabel(id, label)
  }

  function addDatabases(ids: string[], labelMap?: Record<string, string>): void {
    databaseIds.value = mergeUnique(databaseIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeDatabase(id: string): void {
    databaseIds.value = databaseIds.value.filter((item) => item !== id)
  }

  function addObject(id: string, label?: string): void {
    objectIds.value = addUnique(objectIds.value, id)
    setLabel(id, label)
  }

  function addObjects(ids: string[], labelMap?: Record<string, string>): void {
    objectIds.value = mergeUnique(objectIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeObject(id: string): void {
    objectIds.value = objectIds.value.filter((item) => item !== id)
  }

  function addRoutine(id: string, label?: string): void {
    routineIds.value = addUnique(routineIds.value, id)
    setLabel(id, label)
  }

  function addRoutines(ids: string[], labelMap?: Record<string, string>): void {
    routineIds.value = mergeUnique(routineIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeRoutine(id: string): void {
    routineIds.value = routineIds.value.filter((item) => item !== id)
  }

  function addLink(id: string, label?: string): void {
    linkIds.value = addUnique(linkIds.value, id)
    setLabel(id, label)
  }

  function addLinks(ids: string[], labelMap?: Record<string, string>): void {
    linkIds.value = mergeUnique(linkIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeLink(id: string): void {
    linkIds.value = linkIds.value.filter((item) => item !== id)
  }

  function addSavedQuery(id: string, label?: string): void {
    savedQueryIds.value = addUnique(savedQueryIds.value, id)
    setLabel(id, label)
  }

  function addSavedQueries(ids: string[], labelMap?: Record<string, string>): void {
    savedQueryIds.value = mergeUnique(savedQueryIds.value, ids)
    if (labelMap) {
      labels.value = { ...labels.value, ...labelMap }
    }
  }

  function removeSavedQuery(id: string): void {
    savedQueryIds.value = savedQueryIds.value.filter((item) => item !== id)
  }

  function appendDomainRule(note: string): void {
    const trimmed = note.trim()
    if (!trimmed) return
    const current = domainRules.value.trim()
    if (!current) {
      domainRules.value = trimmed
      return
    }
    if (current.toLowerCase().includes(trimmed.toLowerCase())) {
      return
    }
    domainRules.value = `${current}\n- ${trimmed}`
  }

  function clearBasket(): void {
    serverIds.value = []
    databaseIds.value = []
    objectIds.value = []
    routineIds.value = []
    linkIds.value = []
    savedQueryIds.value = []
    attachedDiffContext.value = null
    userGoal.value = ''
    domainRules.value = ''
  }

  function setAttachedDiffContext(title: string, markdown: string): void {
    format.value = 'markdown'
    attachedDiffContext.value = { title: title.trim(), markdown }
  }

  function clearAttachedDiffContext(): void {
    attachedDiffContext.value = null
  }

  function applySmartSelection(res: SmartContextResult, mode: 'replace' | 'merge'): void {
    if (mode === 'replace') {
      clearBasket()
    }
    if (res.labels) {
      labels.value = { ...labels.value, ...res.labels }
    }
    objectIds.value = mergeUnique(objectIds.value, res.object_ids ?? [])
    routineIds.value = mergeUnique(routineIds.value, res.routine_ids ?? [])
    savedQueryIds.value = mergeUnique(savedQueryIds.value, res.saved_query_ids ?? [])
  }

  function toExportRequest(): ExportRequest {
    const enforceRedaction = useAppStore().enterprisePolicy.enforce_host_redaction
    return {
      server_ids: [...serverIds.value],
      database_ids: [...databaseIds.value],
      object_ids: [...objectIds.value],
      routine_ids: [...routineIds.value],
      link_ids: [...linkIds.value],
      saved_query_ids: [...savedQueryIds.value],
      include_permissions: includePermissions.value,
      include_inferred_relations: includeInferredRelations.value,
      routine_mode: routineMode.value,
      omit_target_keys: true,
      domain_rules: domainRules.value.trim() || undefined,
      user_goal: userGoal.value.trim() || undefined,
      format: format.value,
      redact_hosts: enforceRedaction ? true : redactHosts.value,
    }
  }

  function serializeSelection(): string {
    const payload: SelectionSnapshot = {
      server_ids: [...serverIds.value],
      database_ids: [...databaseIds.value],
      object_ids: [...objectIds.value],
      routine_ids: [...routineIds.value],
      link_ids: [...linkIds.value],
      saved_query_ids: [...savedQueryIds.value],
      include_permissions: includePermissions.value,
      include_inferred_relations: includeInferredRelations.value,
      routine_mode: routineMode.value,
      domain_rules: domainRules.value.trim() || undefined,
      user_goal: userGoal.value.trim() || undefined,
      token_budget_limit: tokenBudgetLimit.value,
    }
    return JSON.stringify(payload)
  }

  function applyPreset(preset: ContextPresetRecord): boolean {
    let parsed: SelectionSnapshot = {}
    try {
      const raw = JSON.parse(preset.selection_json || '{}')
      if (raw && typeof raw === 'object') {
        parsed = raw as SelectionSnapshot
      }
    } catch {
      return false
    }
    serverIds.value = Array.isArray(parsed.server_ids) ? [...parsed.server_ids] : []
    databaseIds.value = Array.isArray(parsed.database_ids) ? [...parsed.database_ids] : []
    objectIds.value = Array.isArray(parsed.object_ids) ? [...parsed.object_ids] : []
    routineIds.value = Array.isArray(parsed.routine_ids) ? [...parsed.routine_ids] : []
    linkIds.value = Array.isArray(parsed.link_ids) ? [...parsed.link_ids] : []
    savedQueryIds.value = Array.isArray(parsed.saved_query_ids) ? [...parsed.saved_query_ids] : []
    includePermissions.value = Boolean(parsed.include_permissions)
    includeInferredRelations.value =
      typeof parsed.include_inferred_relations === 'boolean' ? parsed.include_inferred_relations : true
    routineMode.value = parsed.routine_mode === 'summary' ? 'summary' : 'full'
    domainRules.value = typeof parsed.domain_rules === 'string' ? parsed.domain_rules : ''
    userGoal.value = typeof parsed.user_goal === 'string' ? parsed.user_goal : ''
    if (typeof parsed.token_budget_limit === 'number' && parsed.token_budget_limit >= 1000) {
      tokenBudgetLimit.value = parsed.token_budget_limit
    }
    if (
      preset.format === 'mermaid' ||
      preset.format === 'json' ||
      preset.format === 'markdown' ||
      preset.format === 'mschema'
    ) {
      format.value = preset.format
      if (preset.format !== 'markdown') {
        attachedDiffContext.value = null
      }
    }
    const enforceRedaction = useAppStore().enterprisePolicy.enforce_host_redaction
    redactHosts.value = enforceRedaction ? true : preset.redact_hosts
    return true
  }

  return {
    serverIds,
    databaseIds,
    objectIds,
    routineIds,
    linkIds,
    savedQueryIds,
    attachedDiffContext,
    labels,
    includePermissions,
    includeInferredRelations,
    routineMode,
    domainRules,
    userGoal,
    tokenBudgetLimit,
    format,
    redactHosts,
    autoClearClipboard,
    totalCount,
    clearClipboardTimer,
    copyWithAutoClear,
    labelFor,
    addServer,
    addServers,
    removeServer,
    addDatabase,
    addDatabases,
    removeDatabase,
    addObject,
    addObjects,
    removeObject,
    addRoutine,
    addRoutines,
    removeRoutine,
    addLink,
    addLinks,
    removeLink,
    addSavedQuery,
    addSavedQueries,
    removeSavedQuery,
    clearBasket,
    appendDomainRule,
    setAttachedDiffContext,
    clearAttachedDiffContext,
    applySmartSelection,
    toExportRequest,
    serializeSelection,
    applyPreset,
  }
})
