<script setup lang="ts">
import {
  AppWindow,
  ArrowUpRight,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Database,
  FileCode2,
  FilePenLine,
  FolderTree,
  GitFork,
  HardDrive,
  KeyRound,
  Plus,
  Save,
  ShieldCheck,
  Sparkles,
  Star,
  Trash2,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ConfirmDialog from './ConfirmDialog.vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useI18n, type MessageKey } from '../i18n'
import { useAppStore } from '../stores/app'
import {
  getApi,
  type AnnotationRecord,
  type ApplicationRecord,
  type AssetApplicationLink,
  type CatalogBookmarkRecord,
  type CatalogDependencyRecord,
  type ColumnRecord,
  type DatabaseActivitySummary,
  type DatabaseRecord,
  type DBObjectRecord,
  type SavedQueryRecord,
  type ServerView,
} from '../types/api'
import {
  appCriticalityPillClass,
  assetLinkLookupKey,
  indexAppLinksByAsset,
  mergeAppAndShortLabels,
  normalizeApplicationSlug,
} from '../utils/assetAppLinks'
import { formatLocalDateTime } from '../utils/dateFormat'
import {
  activityBadgeClass,
  formatActivityShortLabel,
  formatActivityTooltip,
} from '../utils/dbActivity'
import {
  applyDatabaseStatusTag,
  DATABASE_STATUSES,
  dbStatusBadgeClass,
  dbStatusDotClass,
  dbStatusPillClass,
  extractDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import {
  findBestAnnotationNote,
  formatDependencySourceLabel,
  type LogbookNodeSelection,
} from '../utils/logbook'
import { applyAppLabel, extractAppLabel } from '../utils/markers'
import {
  analyzeColumnSizing,
  columnWeightBadgeClass,
  columnWeightLabelKey,
  formatSizeMB,
  objectTotalSizeMB,
  parseDatabaseStorage,
  parseObjectStorage,
} from '../utils/storageSizing'
import CatalogBookmarkControl from './CatalogBookmarkControl.vue'
import CatalogColumnMetaList from './CatalogColumnMetaList.vue'
import LogbookAskAIPanel from './LogbookAskAIPanel.vue'
import LogbookColumnNotesEditor from './LogbookColumnNotesEditor.vue'
import LogbookDependenciesPanel from './LogbookDependenciesPanel.vue'
import PolicyBanner from './PolicyBanner.vue'
import TargetAccessPanel from './TargetAccessPanel.vue'

const VALID_ENTITY_KINDS = new Set(['server', 'database', 'object', 'routine', 'column', 'saved_query'])
const LABELED_OBJECT_TYPES = new Set(['table', 'partitioned_table', 'foreign_table', 'view', 'materialized_view', 'synonym'])

const props = withDefaults(
  defineProps<{
    selected: LogbookNodeSelection | null
    selectedSavedQuery?: SavedQueryRecord | null
    servers: ServerView[]
    databasesByServer: Record<string, DatabaseRecord[]>
    annotations: AnnotationRecord[]
    dependencies: CatalogDependencyRecord[]
    bookmarks: CatalogBookmarkRecord[]
    applications?: ApplicationRecord[]
    assetAppLinks?: AssetApplicationLink[]
    selectedColumnRecord?: ColumnRecord | null
    selectedObjectRecord?: DBObjectRecord | null
    selectedDbActivity?: DatabaseActivitySummary | null
    selectedObjectColumns?: ColumnRecord[]
    loadingObjectColumns?: boolean
    descDraft: string
    descSaved?: boolean
    savingDesc: boolean
    savingDep: boolean
    activeTab?: 'edit' | 'ask'
  }>(),
  {
    selectedSavedQuery: null,
    applications: () => [],
    assetAppLinks: () => [],
    selectedColumnRecord: null,
    selectedObjectRecord: null,
    selectedDbActivity: null,
    selectedObjectColumns: () => [],
    loadingObjectColumns: false,
    activeTab: undefined,
  }
)

const emit = defineEmits<{
  (e: 'update:descDraft', val: string): void
  (e: 'update:activeTab', tab: 'edit' | 'ask'): void
  (e: 'save-desc'): void
  (e: 'save-column-desc', payload: { target_key: string; notes: string }): void
  (e: 'accept-draft', draft: AnnotationRecord): void
  (e: 'discard-draft', draft: AnnotationRecord): void
  (e: 'add-dep', payload: { target_kind: string; target_key: string; notes: string }): void
  (e: 'request-delete-dep', dep: CatalogDependencyRecord): void
  (e: 'select-column', col: ColumnRecord): void
  (e: 'bookmark-saved', rec: CatalogBookmarkRecord): void
  (e: 'bookmark-deleted', targetKind: string, targetId: string): void
  (e: 'apps-changed'): void
  (e: 'view-in-db', node: LogbookNodeSelection): void
  (e: 'view-in-tree', node: LogbookNodeSelection): void
  (e: 'go-to-source', dep: CatalogDependencyRecord): void
  (e: 'request-delete-db', payload: { id: string; name: string }): void
}>()

const appStore = useAppStore()
const enterprisePolicy = useEnterprisePolicy()
const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)

const adHocDisabled = computed(() => enterprisePolicy.value.disable_adhoc_queries)

const localTab = ref<'edit' | 'ask'>('edit')
watch(
  () => props.activeTab,
  (next) => {
    if (next) localTab.value = next
  },
  { immediate: true }
)

function switchTab(tab: 'edit' | 'ask'): void {
  localTab.value = tab
  emit('update:activeTab', tab)
}

const nodeDrafts = computed(() => {
  const cur = props.selected
  if (!cur) return []
  return props.annotations.filter(
    (a) =>
      a.source === 'ai_draft' &&
      a.target_kind.toLowerCase() === cur.kind.toLowerCase() &&
      a.target_key.toLowerCase() === cur.canonicalKey.toLowerCase()
  )
})

const selectedBookmarkTarget = computed(() => {
  const cur = props.selected
  if (!cur) return null
  if (cur.kind === 'object' && cur.objectId) {
    return { targetKind: 'object', targetId: cur.objectId }
  }
  if (cur.kind === 'routine' && cur.routineId) {
    return { targetKind: 'routine', targetId: cur.routineId }
  }
  if (cur.kind === 'database' && cur.databaseId) {
    return { targetKind: 'database', targetId: cur.databaseId }
  }
  if (cur.kind === 'server' && cur.serverId) {
    return { targetKind: 'server', targetId: cur.serverId }
  }
  return { targetKind: cur.kind, targetId: cur.canonicalKey }
})

const selectedBookmark = computed(() => {
  const target = selectedBookmarkTarget.value
  if (!target) return null
  return (
    props.bookmarks.find(
      (b) =>
        b.target_kind.toLowerCase() === target.targetKind.toLowerCase() &&
        b.target_id.toLowerCase() === target.targetId.toLowerCase()
    ) ?? null
  )
})

const selectedDbStatus = computed<DatabaseStatus | ''>(() => {
  if (props.selected?.kind !== 'database') return ''
  return extractDatabaseStatus(selectedBookmark.value?.tags)
})

const savingDbStatus = ref(false)
const dbStatusNotice = ref<string | null>(null)
const dbStatusError = ref<string | null>(null)

const selectedAppLabel = computed(() => extractAppLabel(selectedBookmark.value?.tags))
const appLabelDraft = ref('')
const savingAppLabel = ref(false)
const appLabelSaved = ref(false)
const appLabelError = ref<string | null>(null)

const appLinksByAsset = computed(() => indexAppLinksByAsset(props.assetAppLinks ?? []))
const linkedAppsForNode = computed<AssetApplicationLink[]>(() => {
  const cur = props.selected
  if (!cur || cur.kind === 'column') return []
  return appLinksByAsset.value.get(assetLinkLookupKey(cur.kind, cur.canonicalKey)) ?? []
})
const headerShortLabel = computed(
  () =>
    mergeAppAndShortLabels(
      linkedAppsForNode.value.map((l) => l.application_name),
      selectedAppLabel.value
    ).extraShortLabel
)

const linkAppQuery = ref('')
const linkAppDropdownOpen = ref(false)
const linkAppComboboxRef = ref<HTMLElement | null>(null)
const linkAppActiveIndex = ref(-1)
const linkAppLimit = ref(12)
const linkingApp = ref(false)
const linkAppError = ref<string | null>(null)
const unlinkTarget = ref<AssetApplicationLink | null>(null)
const unlinkError = ref<string | null>(null)

const unlinkedMatchingApps = computed(() => {
  const linkedIds = new Set(linkedAppsForNode.value.map((l) => l.application_id))
  const needle = linkAppQuery.value.trim().toLowerCase()
  return (props.applications ?? []).filter((a) => {
    if (linkedIds.has(a.id)) return false
    if (!needle) return true
    return a.name.toLowerCase().includes(needle)
  })
})

const visibleUnlinkedApps = computed(() => unlinkedMatchingApps.value.slice(0, linkAppLimit.value))

watch([linkAppQuery, () => props.selected?.canonicalKey], () => {
  linkAppLimit.value = 12
  linkAppActiveIndex.value = -1
})

function handleLinkAppFocusOut(event: FocusEvent): void {
  const next = event.relatedTarget as Node | null
  if (next && linkAppComboboxRef.value?.contains(next)) return
  linkAppDropdownOpen.value = false
  linkAppActiveIndex.value = -1
}

function handleLinkAppKeydown(event: KeyboardEvent): void {
  const count = visibleUnlinkedApps.value.length + (canCreateAndLinkApp.value ? 1 : 0)
  if (event.key === 'Escape') {
    linkAppDropdownOpen.value = false
    linkAppActiveIndex.value = -1
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    linkAppDropdownOpen.value = true
    if (count > 0) {
      linkAppActiveIndex.value = (linkAppActiveIndex.value + 1) % count
    }
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    linkAppDropdownOpen.value = true
    if (count > 0) {
      linkAppActiveIndex.value = linkAppActiveIndex.value <= 0 ? count - 1 : linkAppActiveIndex.value - 1
    }
    return
  }
  if (event.key === 'Enter' && linkAppDropdownOpen.value && count > 0) {
    event.preventDefault()
    const idx = linkAppActiveIndex.value >= 0 ? linkAppActiveIndex.value : 0
    if (idx < visibleUnlinkedApps.value.length) {
      const target = visibleUnlinkedApps.value[idx]
      if (target) void linkExistingApplication(target)
    } else if (canCreateAndLinkApp.value) {
      void createAndLinkApplication()
    }
  }
}

const selectedDatabaseRecord = computed<DatabaseRecord | null>(() => {
  const cur = props.selected
  if (!cur || cur.kind !== 'database' || !cur.serverId || !cur.databaseId) return null
  return (props.databasesByServer[cur.serverId] ?? []).find((d) => d.id === cur.databaseId) ?? null
})

const selectedServerRecord = computed<ServerView | null>(() => {
  const cur = props.selected
  if (!cur || cur.kind !== 'server' || !cur.serverId) return null
  return props.servers.find((s) => s.id === cur.serverId) ?? null
})

const selectedDatabaseStorage = computed(() =>
  parseDatabaseStorage(selectedDatabaseRecord.value?.metadata_json)
)

const selectedObjectStorage = computed(() =>
  parseObjectStorage(props.selectedObjectRecord?.metadata_json)
)

const selectedObjectTotalMB = computed(() =>
  props.selectedObjectRecord ? objectTotalSizeMB(props.selectedObjectRecord) : 0
)

const selectedObjectHeavyColCount = computed(() => {
  if (props.selected?.kind !== 'object') return 0
  let count = 0
  for (const col of props.selectedObjectColumns) {
    if (analyzeColumnSizing(col).isHeavy) count++
  }
  return count
})

const selectedColumnSizing = computed(() => {
  if (props.selected?.kind !== 'column' || !props.selectedColumnRecord) return null
  return analyzeColumnSizing(props.selectedColumnRecord, {
    rowEstimate: props.selectedObjectRecord?.row_estimate,
    pgAvgWidth: selectedObjectStorage.value?.col_avg_width?.[props.selectedColumnRecord.name],
  })
})

const inspectorStorageSummary = computed(() => {
  const cur = props.selected
  if (!cur) return null
  if (cur.kind === 'server') {
    const total = formatSizeMB(selectedServerRecord.value?.total_size_mb)
    if (!total) return null
    return { total, chips: [] as string[], heavyCount: 0 }
  }
  if (cur.kind === 'database') {
    const st = selectedDatabaseStorage.value
    const total = formatSizeMB(selectedDatabaseRecord.value?.size_mb)
    if (!total && !st) return null
    const chips: string[] = []
    if ((st?.data_mb ?? 0) > 0) chips.push(`${t('storage.data')}: ${formatSizeMB(st?.data_mb)}`)
    if ((st?.index_mb ?? 0) > 0) chips.push(`${t('storage.indexes')}: ${formatSizeMB(st?.index_mb)}`)
    if ((st?.log_mb ?? 0) > 0) chips.push(`${t('storage.log')}: ${formatSizeMB(st?.log_mb)}`)
    if ((st?.data_free_mb ?? 0) > 0) chips.push(`${t('storage.free')}: ${formatSizeMB(st?.data_free_mb)}`)
    return { total: total || '—', chips, heavyCount: 0 }
  }
  if (cur.kind === 'object') {
    const st = selectedObjectStorage.value
    const total = formatSizeMB(selectedObjectTotalMB.value)
    const heavyCount = selectedObjectHeavyColCount.value
    if (!total && !st && heavyCount === 0) return null
    const chips: string[] = []
    if ((st?.data_mb ?? 0) > 0) chips.push(`${t('storage.data')}: ${formatSizeMB(st?.data_mb)}`)
    if ((st?.index_mb ?? 0) > 0) chips.push(`${t('storage.indexes')}: ${formatSizeMB(st?.index_mb)}`)
    if ((st?.lob_mb ?? 0) > 0) chips.push(`${t('storage.lob')}: ${formatSizeMB(st?.lob_mb)}`)
    if ((st?.data_free_mb ?? 0) > 0) chips.push(`${t('storage.free')}: ${formatSizeMB(st?.data_free_mb)}`)
    return { total: total || '', chips, heavyCount }
  }
  return null
})

const selectedDbNotVisible = computed(() => selectedDatabaseRecord.value?.state === 'NOT_VISIBLE_IN_LAST_SCAN')

const canCreateAndLinkApp = computed(() => {
  const clean = linkAppQuery.value.trim()
  if (!clean) return false
  const targetSlug = normalizeApplicationSlug(clean)
  return !(props.applications ?? []).some((a) => {
    if (a.name.trim().toLowerCase() === clean.toLowerCase()) return true
    if (targetSlug && (a.slug === targetSlug || normalizeApplicationSlug(a.name) === targetSlug)) return true
    return false
  })
})

const canPromoteShortLabel = computed(() => {
  const lbl = selectedAppLabel.value.trim()
  if (!lbl || !props.selected || props.selected.kind === 'column') return false
  const targetSlug = normalizeApplicationSlug(lbl)
  return !linkedAppsForNode.value.some((l) => {
    if (l.application_name.trim().toLowerCase() === lbl.toLowerCase()) return true
    if (targetSlug && normalizeApplicationSlug(l.application_name) === targetSlug) return true
    return false
  })
})

function defaultUsageRoleForNode(kind: LogbookNodeSelection['kind']): string {
  return kind === 'routine' ? 'execute' : 'uses'
}

function isSameSelectedNode(node: LogbookNodeSelection): boolean {
  return Boolean(
    props.selected &&
      props.selected.kind === node.kind &&
      props.selected.canonicalKey.toLowerCase() === node.canonicalKey.toLowerCase()
  )
}

interface BookmarkMutationSnapshot {
  node: LogbookNodeSelection
  target: { targetKind: string; targetId: string }
  bookmark: CatalogBookmarkRecord | null
}

function captureBookmarkSnapshot(): BookmarkMutationSnapshot | null {
  const node = props.selected
  const target = selectedBookmarkTarget.value
  if (!node || !target) return null
  return {
    node,
    target: { ...target },
    bookmark: selectedBookmark.value
      ? { ...selectedBookmark.value, tags: [...selectedBookmark.value.tags] }
      : null,
  }
}

async function linkExistingApplication(appRec: ApplicationRecord): Promise<void> {
  const cur = props.selected
  const client = getApi()
  if (!cur || cur.kind === 'column' || linkingApp.value || typeof client.saveApplicationAssets !== 'function') return
  linkingApp.value = true
  linkAppError.value = null
  try {
    await client.saveApplicationAssets({
      application_id: appRec.id,
      create_only: true,
      items: [
        {
          asset_kind: cur.kind,
          asset_key: cur.canonicalKey,
          display_name: cur.label,
          usage_role: defaultUsageRoleForNode(cur.kind),
          notes: '',
        },
      ],
    })
    if (isSameSelectedNode(cur)) {
      linkAppQuery.value = ''
      linkAppDropdownOpen.value = false
    }
    emit('apps-changed')
  } catch (err) {
    if (isSameSelectedNode(cur)) {
      linkAppError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    linkingApp.value = false
  }
}

async function createAndLinkApplication(rawName?: string, targetNode?: LogbookNodeSelection): Promise<boolean> {
  const cur = targetNode ?? props.selected
  const client = getApi()
  const name = (rawName ?? linkAppQuery.value).trim()
  if (
    !cur ||
    cur.kind === 'column' ||
    !name ||
    linkingApp.value ||
    typeof client.saveApplication !== 'function' ||
    typeof client.saveApplicationAssets !== 'function'
  ) {
    return false
  }
  linkingApp.value = true
  linkAppError.value = null
  try {
    const targetSlug = normalizeApplicationSlug(name)
    const existing = (props.applications ?? []).find((a) => {
      if (a.name.trim().toLowerCase() === name.toLowerCase()) return true
      if (targetSlug && (a.slug === targetSlug || normalizeApplicationSlug(a.name) === targetSlug)) return true
      return false
    })
    const appRec =
      existing ??
      (await client.saveApplication({
        name,
        kind: 'application',
        environment: '',
        criticality: 'medium',
        lifecycle: 'active',
        owner: '',
        repo_url: '',
        tags: [],
        notes: '',
      }))
    await client.saveApplicationAssets({
      application_id: appRec.id,
      create_only: true,
      items: [
        {
          asset_kind: cur.kind,
          asset_key: cur.canonicalKey,
          display_name: cur.label,
          usage_role: defaultUsageRoleForNode(cur.kind),
          notes: '',
        },
      ],
    })
    if (isSameSelectedNode(cur)) {
      linkAppQuery.value = ''
      linkAppDropdownOpen.value = false
    }
    emit('apps-changed')
    return true
  } catch (err) {
    if (isSameSelectedNode(cur)) {
      linkAppError.value = err instanceof Error ? err.message : String(err)
    }
    return false
  } finally {
    linkingApp.value = false
  }
}

function requestUnlinkApplication(link: AssetApplicationLink): void {
  unlinkError.value = null
  unlinkTarget.value = link
}

async function confirmUnlinkApplication(): Promise<void> {
  const link = unlinkTarget.value
  const cur = props.selected
  const client = getApi()
  if (!link || !cur || cur.kind === 'column' || linkingApp.value || typeof client.unlinkApplicationAsset !== 'function') return
  linkingApp.value = true
  linkAppError.value = null
  unlinkError.value = null
  try {
    await client.unlinkApplicationAsset(link.application_id, cur.kind, cur.canonicalKey)
    unlinkTarget.value = null
    emit('apps-changed')
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    unlinkError.value = msg
    if (isSameSelectedNode(cur)) {
      linkAppError.value = msg
    }
  } finally {
    linkingApp.value = false
  }
}

async function promoteShortLabelToApplication(): Promise<void> {
  const snapshot = captureBookmarkSnapshot()
  const lbl = selectedAppLabel.value.trim()
  if (!snapshot || !lbl || linkingApp.value) return
  const cleanedTags = applyAppLabel(snapshot.bookmark?.tags ?? [], '')
  const linked = await createAndLinkApplication(lbl, snapshot.node)
  if (linked) {
    try {
      await saveBookmarkTagsForSnapshot(snapshot, cleanedTags)
    } catch {
      // Non-fatal if bookmark cleanup fails after linking
    }
  }
}

watch(
  () => [props.selected?.kind, props.selected?.canonicalKey],
  () => {
    dbStatusNotice.value = null
    dbStatusError.value = null
    appLabelSaved.value = false
    appLabelError.value = null
    linkAppQuery.value = ''
    linkAppDropdownOpen.value = false
    linkAppError.value = null
  }
)
watch(
  () => [props.selected?.kind, props.selected?.canonicalKey, selectedAppLabel.value],
  () => {
    appLabelDraft.value = selectedAppLabel.value
  },
  { immediate: true }
)

// Upserts a captured node's bookmark (creating it if missing) changing only its tags.
async function saveBookmarkTagsForSnapshot(snapshot: BookmarkMutationSnapshot, tags: string[]): Promise<boolean> {
  const client = getApi()
  if (typeof client.upsertCatalogBookmark !== 'function') return false
  const { node, target, bookmark: bm } = snapshot
  const saved = await client.upsertCatalogBookmark({
    id: bm?.id ?? '',
    target_kind: target.targetKind,
    target_id: target.targetId,
    server_id: node.serverId ?? bm?.server_id ?? '',
    database_id: node.databaseId ?? bm?.database_id ?? '',
    label: bm?.label?.trim() ? bm.label : node.label,
    group_name: bm?.group_name ?? '',
    tags,
    is_favorite: Boolean(bm?.is_favorite),
    recommended_account: bm?.recommended_account ?? '',
    notes: bm?.notes ?? '',
    created_at: bm?.created_at ?? '',
    updated_at: '',
  })
  emit('bookmark-saved', saved)
  return true
}

async function toggleDatabaseStatus(status: DatabaseStatus): Promise<void> {
  if (props.selected?.kind !== 'database' || savingDbStatus.value) return
  const snapshot = captureBookmarkSnapshot()
  if (!snapshot) return
  const nextStatus: DatabaseStatus | '' = selectedDbStatus.value === status ? '' : status
  const nextTags = applyDatabaseStatusTag(snapshot.bookmark?.tags ?? [], nextStatus)
  savingDbStatus.value = true
  dbStatusError.value = null
  dbStatusNotice.value = null
  try {
    if (await saveBookmarkTagsForSnapshot(snapshot, nextTags)) {
      if (isSameSelectedNode(snapshot.node)) {
        dbStatusNotice.value = t('logbook.dbStatusSavedNotice')
      }
    }
  } catch (err) {
    if (isSameSelectedNode(snapshot.node)) {
      dbStatusError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    savingDbStatus.value = false
  }
}

async function saveAppLabel(): Promise<void> {
  const next = appLabelDraft.value.trim()
  const snapshot = captureBookmarkSnapshot()
  if (!snapshot || next === selectedAppLabel.value || savingAppLabel.value) return
  const nextTags = applyAppLabel(snapshot.bookmark?.tags ?? [], next)
  savingAppLabel.value = true
  appLabelError.value = null
  appLabelSaved.value = false
  try {
    const ok = await saveBookmarkTagsForSnapshot(snapshot, nextTags)
    // Saving on blur can finish after the user already moved to another node.
    appLabelSaved.value = ok && isSameSelectedNode(snapshot.node)
  } catch (err) {
    if (isSameSelectedNode(snapshot.node)) {
      appLabelError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    savingAppLabel.value = false
  }
}

const savedDesc = computed(() =>
  props.selected ? findBestAnnotationNote(props.annotations, props.selected.kind, props.selected.canonicalKey) : ''
)
const descDirty = computed(() => props.descDraft !== savedDesc.value)

function onDescKeydown(evt: KeyboardEvent): void {
  if (evt.key === 'Enter' && (evt.ctrlKey || evt.metaKey)) {
    evt.preventDefault()
    emit('save-desc')
  }
}

// Stays on while moving between tables, so a whole schema can be documented in one pass.
const describingColumns = ref(false)

const columnNotes = computed<Record<string, string>>(() => {
  const cur = props.selected
  const out: Record<string, string> = {}
  if (cur?.kind !== 'object') return out
  const prefix = `${cur.canonicalKey.toLowerCase()}.`
  for (const a of props.annotations) {
    if (a.source === 'ai_draft' || a.target_kind.toLowerCase() !== 'column') continue
    const key = a.target_key.toLowerCase()
    if (key.startsWith(prefix)) out[key.slice(prefix.length)] = a.notes
  }
  return out
})

function saveColumnNote(columnName: string, notes: string): void {
  if (props.selected?.kind !== 'object') return
  emit('save-column-desc', { target_key: `${props.selected.canonicalKey}.${columnName.trim()}`, notes })
}

const incomingDependencies = computed<CatalogDependencyRecord[]>(() => {
  const cur = props.selected
  if (!cur) return []
  const normKind = cur.kind.trim().toLowerCase()
  const candidateKeys = new Set<string>([cur.canonicalKey.trim().toLowerCase()])
  if (normKind === 'server' && cur.serverId) candidateKeys.add(cur.serverId.trim().toLowerCase())
  if (normKind === 'database' && cur.databaseId) candidateKeys.add(cur.databaseId.trim().toLowerCase())
  if (normKind === 'object' && cur.objectId) candidateKeys.add(cur.objectId.trim().toLowerCase())
  if (normKind === 'routine' && cur.routineId) candidateKeys.add(cur.routineId.trim().toLowerCase())
  if (normKind === 'column' && props.selectedColumnRecord?.id) {
    candidateKeys.add(props.selectedColumnRecord.id.trim().toLowerCase())
  }
  return props.dependencies.filter(
    (d) =>
      d.target_kind.trim().toLowerCase() === normKind &&
      candidateKeys.has(d.target_key.trim().toLowerCase())
  )
})

const savedQueryServerName = computed(() => {
  const sq = props.selectedSavedQuery
  if (!sq) return ''
  return props.servers.find((s) => s.id === sq.server_id)?.name || sq.server_id
})

const askContextLabel = computed(() => {
  if (props.selected) return props.selected.label
  return t('logbook.askContextCatalog')
})

function kindLabel(kind: string): string {
  const norm = kind.trim().toLowerCase()
  if (VALID_ENTITY_KINDS.has(norm)) {
    return t(`logbook.nodeKind_${norm as 'server' | 'database' | 'object' | 'routine' | 'column' | 'saved_query'}`)
  }
  return kind
}

const selectedKindLabel = computed(() => {
  const cur = props.selected
  if (!cur) return ''
  const type = (cur.objectType || '').toLowerCase()
  if (cur.kind === 'object' && LABELED_OBJECT_TYPES.has(type)) return t(`logbook.objectType_${type}` as MessageKey)
  return kindLabel(cur.kind)
})

// Stays as the user left it while moving between nodes; nothing is queried until it is opened.
const accessOpen = ref(false)
const accessTarget = computed(() => {
  const cur = props.selected
  if (!cur || (cur.kind !== 'object' && cur.kind !== 'routine')) return null
  if (!cur.serverId || !cur.databaseName || !cur.objectName) return null
  if (typeof getApi().queryTargetAccess !== 'function') return null
  return {
    serverId: cur.serverId,
    databaseName: cur.databaseName,
    objectName: cur.schemaName ? `${cur.schemaName}.${cur.objectName}` : cur.objectName,
    kind: cur.kind,
  }
})

function openSavedQueryInQueries(): void {
  const sq = props.selectedSavedQuery
  if (!sq) return
  appStore.openSavedQueryById(sq.id)
}
</script>

<template>
  <aside data-testid="logbook-inspector-panel" class="flex flex-col gap-3 lg:h-full lg:min-h-0">
    <div
      role="tablist"
      class="flex shrink-0 items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-sm"
    >
      <button
        type="button"
        role="tab"
        data-testid="inspector-tab-edit"
        :aria-selected="localTab === 'edit'"
        class="flex-1 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="
          localTab === 'edit'
            ? 'bg-tejon-navy text-white shadow-sm'
            : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'
        "
        @click="switchTab('edit')"
      >
        {{ t('logbook.inspectorTabEdit') }}
      </button>
      <button
        type="button"
        role="tab"
        data-testid="inspector-tab-ask"
        :aria-selected="localTab === 'ask'"
        class="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="
          localTab === 'ask'
            ? 'bg-tejon-emerald-dark text-white shadow-sm'
            : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'
        "
        @click="switchTab('ask')"
      >
        <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('logbook.inspectorTabAskAi') }}
      </button>
    </div>

    <div
      v-show="localTab === 'edit'"
      data-testid="inspector-panel-edit"
      role="tabpanel"
      class="space-y-3 lg:min-h-0 lg:flex-1 lg:overflow-y-auto"
    >
      <div
        v-if="selectedSavedQuery && !selected"
        data-testid="inspector-saved-query-card"
        class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
      >
        <div class="flex flex-wrap items-start justify-between gap-2 border-b border-slate-100 pb-2.5">
          <div class="space-y-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="rounded bg-emerald-50 px-2 py-0.5 text-[10px] font-bold uppercase text-tejon-emerald-dark">
                {{ t('logbook.nodeKind_saved_query') }}
              </span>
              <span class="text-[11px] font-semibold text-slate-500">
                {{ t('logbook.savedQueryCardTitle') }}
              </span>
            </div>
            <div class="flex items-center gap-1.5">
              <Star
                v-if="selectedSavedQuery.is_favorite"
                class="h-3.5 w-3.5 fill-amber-400 text-amber-500"
                aria-hidden="true"
              />
              <h3 class="text-sm font-bold text-tejon-navy">{{ selectedSavedQuery.title }}</h3>
            </div>
            <p class="text-[11px] text-slate-500">
              {{ [savedQueryServerName, selectedSavedQuery.database_name].filter(Boolean).join(' / ') }}
            </p>
          </div>

          <button
            type="button"
            data-testid="inspector-open-saved-query-btn"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 font-semibold text-white hover:bg-slate-800"
            @click="openSavedQueryInQueries"
          >
            <ArrowUpRight class="h-3.5 w-3.5" aria-hidden="true" />
            {{ t('logbook.savedQueryOpenBtn') }}
          </button>
        </div>

        <PolicyBanner
          v-if="adHocDisabled"
          test-id="saved-query-policy-readonly-hint"
          :message="t('logbook.savedQueryPolicyReadOnlyHint')"
        />

        <p v-if="selectedSavedQuery.description" class="whitespace-pre-wrap leading-relaxed text-slate-700">
          {{ selectedSavedQuery.description }}
        </p>

        <div class="flex flex-wrap gap-2 text-[11px]">
          <span v-if="selectedSavedQuery.group_name" class="rounded bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-800">
            {{ t('logbook.savedQueryGroupLabel') }}: {{ selectedSavedQuery.group_name }}
          </span>
          <span
            v-if="selectedSavedQuery.recommended_account"
            class="rounded bg-emerald-50 px-2 py-0.5 font-mono text-emerald-800"
          >
            {{ t('logbook.savedQueryAccountLabel') }}: {{ selectedSavedQuery.recommended_account }}
          </span>
          <div v-if="selectedSavedQuery.tags?.length" class="flex flex-wrap items-center gap-1">
            <span class="font-semibold text-slate-500">{{ t('logbook.savedQueryTagsLabel') }}:</span>
            <span
              v-for="tag in selectedSavedQuery.tags"
              :key="tag"
              class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-700"
            >
              #{{ tag }}
            </span>
          </div>
        </div>

        <div class="space-y-1.5">
          <p class="text-[11px] font-bold text-tejon-navy">{{ t('logbook.savedQuerySqlTitle') }}</p>
          <pre class="max-h-64 overflow-auto rounded-lg border border-slate-200 bg-slate-950 p-3 font-mono text-[11px] text-slate-100"><code>{{ selectedSavedQuery.sql_text }}</code></pre>
        </div>
      </div>

      <div
        v-else-if="!selected"
        class="rounded-xl border border-dashed border-slate-300 bg-white p-6 text-center text-xs text-slate-500"
      >
        {{ t('logbook.selectNodePrompt') }}
      </div>

      <template v-else>
        <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
          <div class="flex flex-wrap items-start justify-between gap-2 border-b border-slate-100 pb-2">
            <div class="min-w-[12rem] flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                  {{ selectedKindLabel }}
                </span>
                <h3 class="min-w-0 break-words text-sm font-bold text-tejon-navy">
                  {{ selected.label }}<span v-if="headerShortLabel" data-testid="inspector-app-label" class="font-normal text-slate-600">{{ ` (${headerShortLabel})` }}</span>
                </h3>
                <span
                  v-if="selected.kind === 'database' && selectedDbStatus"
                  data-testid="inspector-db-status-badge"
                  class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                  :class="dbStatusBadgeClass(selectedDbStatus)"
                >
                  {{ t(`logbook.dbStatus_${selectedDbStatus}`) }}
                </span>
              </div>
              <p class="mt-0.5 break-all font-mono text-[11px] text-slate-500">
                {{ t('logbook.canonicalKeyLabel') }} {{ selected.canonicalKey }}
              </p>
            </div>

            <div class="flex shrink-0 flex-wrap items-center gap-1.5">
              <button
                v-if="selected.databaseId"
                type="button"
                data-testid="inspector-view-in-db-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                @click="emit('view-in-db', selected)"
              >
                <Database class="h-3 w-3 text-sky-600" aria-hidden="true" />
                {{ t('logbook.viewInDbBtn') }}
              </button>
              <button
                type="button"
                data-testid="inspector-view-in-tree-btn"
                class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                @click="emit('view-in-tree', selected)"
              >
                <FolderTree class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
                {{ t('logbook.viewInTreeBtn') }}
              </button>
            </div>
          </div>

          <div
            v-if="inspectorStorageSummary"
            data-testid="inspector-storage-summary"
            :title="t('storage.readOnlyMetaHint')"
            class="flex flex-wrap items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50/60 px-2.5 py-1.5 text-[11px]"
          >
            <span class="inline-flex items-center gap-1 font-bold text-tejon-emerald-dark">
              <HardDrive class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              {{ t('storage.inspectorSummaryTitle') }}
            </span>
            <span
              v-if="inspectorStorageSummary.total"
              class="rounded bg-white px-1.5 py-0.5 font-mono font-bold text-tejon-navy ring-1 ring-emerald-200"
            >
              {{ inspectorStorageSummary.total }}
            </span>
            <span
              v-for="chip in inspectorStorageSummary.chips"
              :key="chip"
              class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] text-slate-600 ring-1 ring-slate-200"
            >
              {{ chip }}
            </span>
            <span
              v-if="inspectorStorageSummary.heavyCount > 0"
              class="rounded border border-orange-200 bg-orange-50 px-1.5 py-0.5 text-[10px] font-semibold text-orange-900"
            >
              {{ t('storage.lobColumnsAlert', { count: inspectorStorageSummary.heavyCount }) }}
            </span>
          </div>

          <div
            v-if="selected.kind === 'database' && selectedDbActivity"
            data-testid="inspector-activity-summary"
            :title="formatActivityTooltip(selectedDbActivity, t, locale)"
            class="flex flex-wrap items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50/80 px-2.5 py-1.5 text-[11px] text-slate-700"
          >
            <span class="font-bold text-tejon-navy">{{ t('activity.verdict.title') }}</span>
            <span
              class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
              :class="activityBadgeClass(selectedDbActivity)"
            >
              {{ formatActivityShortLabel(selectedDbActivity, t, locale) || t('activity.verdict.unknown') }}
            </span>
            <span v-if="selectedDbActivity.last_activity_at">
              {{
                selectedDbActivity.activity_source === 'delta'
                  ? t('activity.verdict.lastUseDelta', { at: fmtDate(selectedDbActivity.last_activity_at) })
                  : t('activity.verdict.lastUseAt', { at: fmtDate(selectedDbActivity.last_activity_at) })
              }}
            </span>
            <span v-if="selectedDbActivity.observation_since" class="text-[10px] text-slate-500">
              {{ t('activity.verdict.observedSince', { since: fmtDate(selectedDbActivity.observation_since) }) }}
            </span>
            <span v-if="selectedDbActivity.last_read_at" class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] text-slate-600 ring-1 ring-slate-200">
              {{ t('explorer.usage.lastRead') }}: {{ fmtDate(selectedDbActivity.last_read_at) }}
            </span>
            <span v-if="selectedDbActivity.last_write_at" class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] text-slate-600 ring-1 ring-slate-200">
              {{ t('explorer.usage.lastWrite') }}: {{ fmtDate(selectedDbActivity.last_write_at) }}
            </span>
            <span v-if="selectedDbActivity.restarted_after_last_use" class="rounded border border-amber-200 bg-amber-50 px-1.5 py-0.5 text-[10px] text-amber-900">
              ↺ {{ t('activity.verdict.restartedCaveat') }}
            </span>
            <span
              v-if="selectedDbActivity.inbound_refs > 0"
              class="rounded border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
            >
              {{ t('activity.verdict.inboundRefsWarn', { count: selectedDbActivity.inbound_refs }) }}
            </span>
          </div>

          <div
            v-if="selectedDbNotVisible && selected.databaseId"
            data-testid="inspector-db-not-visible-banner"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-300 bg-amber-50 p-2.5 text-amber-950"
          >
            <div class="space-y-0.5">
              <p class="text-[11px] font-bold">{{ t('logbook.dbNotVisibleBadge') }}</p>
              <p class="text-[11px] text-amber-900">{{ t('logbook.dbNotVisibleHint') }}</p>
            </div>
            <button
              type="button"
              data-testid="delete-missing-db-btn"
              class="inline-flex shrink-0 items-center gap-1 rounded-md border border-red-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-50"
              @click="emit('request-delete-db', { id: selected.databaseId!, name: selected.label })"
            >
              <Trash2 class="h-3 w-3" aria-hidden="true" />
              {{ t('logbook.deleteMissingDbBtn') }}
            </button>
          </div>

          <div
            v-if="selected.kind !== 'column'"
            data-testid="logbook-linked-apps-section"
            class="space-y-2 rounded-lg border border-indigo-100 bg-indigo-50/40 p-2.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-1">
              <span class="inline-flex items-center gap-1 text-[11px] font-bold text-tejon-navy">
                <AppWindow class="h-3.5 w-3.5 text-indigo-600" aria-hidden="true" />
                {{ t('logbook.linkedAppsTitle') }}
              </span>
              <span class="text-[10px] text-slate-500">{{ t('logbook.linkedAppsHint') }}</span>
            </div>

            <div v-if="linkedAppsForNode.length > 0" class="flex flex-wrap gap-1.5">
              <span
                v-for="link in linkedAppsForNode"
                :key="link.application_id"
                :data-testid="`logbook-linked-app-chip-${link.application_id}`"
                class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold transition"
                :class="appCriticalityPillClass(link.criticality)"
              >
                <button
                  type="button"
                  :title="t('logbook.openAppTitle', { name: link.application_name })"
                  class="hover:underline"
                  @click="appStore.openApplication(link.application_id)"
                >
                  {{ link.application_name }}
                </button>
                <button
                  type="button"
                  :data-testid="`logbook-unlink-app-${link.application_id}`"
                  :aria-label="t('logbook.unlinkAppAria', { name: link.application_name })"
                  :disabled="linkingApp"
                  class="rounded-full p-0.5 opacity-70 hover:bg-black/10 hover:opacity-100 disabled:opacity-40"
                  @click="requestUnlinkApplication(link)"
                >
                  <X class="h-2.5 w-2.5" aria-hidden="true" />
                </button>
              </span>
            </div>
            <p v-else class="text-[11px] italic text-slate-500">{{ t('logbook.linkedAppsEmpty') }}</p>

            <div ref="linkAppComboboxRef" class="relative" @focusout="handleLinkAppFocusOut">
              <input
                v-model="linkAppQuery"
                type="text"
                role="combobox"
                aria-autocomplete="list"
                aria-controls="logbook-link-app-listbox"
                :aria-expanded="linkAppDropdownOpen && (unlinkedMatchingApps.length > 0 || canCreateAndLinkApp)"
                :aria-activedescendant="linkAppActiveIndex >= 0 ? `logbook-link-app-option-${linkAppActiveIndex}` : undefined"
                :aria-label="t('logbook.linkAppPlaceholder')"
                data-testid="logbook-link-app-input"
                :disabled="linkingApp"
                :placeholder="t('logbook.linkAppPlaceholder')"
                class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none disabled:opacity-50"
                @focus="linkAppDropdownOpen = true"
                @keydown="handleLinkAppKeydown"
              />
              <div
                v-if="linkAppDropdownOpen && (unlinkedMatchingApps.length > 0 || canCreateAndLinkApp)"
                id="logbook-link-app-listbox"
                role="listbox"
                data-testid="logbook-link-app-dropdown"
                class="absolute left-0 right-0 top-full z-20 mt-1 max-h-44 overflow-y-auto rounded-lg border border-slate-200 bg-white p-1 shadow-lg"
              >
                <button
                  v-for="(appRec, idx) in visibleUnlinkedApps"
                  :id="`logbook-link-app-option-${idx}`"
                  :key="appRec.id"
                  type="button"
                  role="option"
                  :aria-selected="linkAppActiveIndex === idx"
                  :data-testid="`logbook-link-app-opt-${appRec.id}`"
                  class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-[11px] hover:bg-indigo-50 focus:bg-indigo-50 focus:outline-none"
                  :class="linkAppActiveIndex === idx ? 'bg-indigo-50 ring-1 ring-indigo-300' : ''"
                  @mousedown.prevent="linkExistingApplication(appRec)"
                  @keydown.enter.prevent="linkExistingApplication(appRec)"
                  @keydown.space.prevent="linkExistingApplication(appRec)"
                  @mouseenter="linkAppActiveIndex = idx"
                >
                  <span class="truncate font-semibold text-tejon-navy">{{ appRec.name }}</span>
                  <span class="shrink-0 text-[10px] uppercase text-slate-400">{{ appRec.kind }}</span>
                </button>
                <button
                  v-if="unlinkedMatchingApps.length > linkAppLimit"
                  type="button"
                  data-testid="logbook-link-app-more"
                  class="w-full rounded border-t border-slate-100 px-2 py-1 text-center text-[11px] font-semibold text-slate-600 hover:bg-slate-50 focus:bg-slate-50 focus:outline-none"
                  @mousedown.prevent="linkAppLimit += 20"
                  @keydown.enter.prevent="linkAppLimit += 20"
                  @keydown.space.prevent="linkAppLimit += 20"
                >
                  {{ t('logbook.linkAppShowMore', { count: unlinkedMatchingApps.length - linkAppLimit }) }}
                </button>
                <button
                  v-if="canCreateAndLinkApp"
                  :id="`logbook-link-app-option-${visibleUnlinkedApps.length}`"
                  type="button"
                  role="option"
                  :aria-selected="linkAppActiveIndex === visibleUnlinkedApps.length"
                  data-testid="logbook-create-link-app-btn"
                  class="flex w-full items-center gap-1.5 rounded border-t border-slate-100 px-2 py-1.5 text-left text-[11px] font-semibold text-tejon-emerald-dark hover:bg-emerald-50 focus:bg-emerald-50 focus:outline-none"
                  :class="linkAppActiveIndex === visibleUnlinkedApps.length ? 'bg-emerald-50 ring-1 ring-emerald-300' : ''"
                  @mousedown.prevent="createAndLinkApplication()"
                  @keydown.enter.prevent="createAndLinkApplication()"
                  @keydown.space.prevent="createAndLinkApplication()"
                  @mouseenter="linkAppActiveIndex = visibleUnlinkedApps.length"
                >
                  <Plus class="h-3 w-3 shrink-0" aria-hidden="true" />
                  <span>{{ t('logbook.linkAppCreateOption', { name: linkAppQuery.trim() }) }}</span>
                </button>
              </div>
            </div>

            <button
              v-if="canPromoteShortLabel"
              type="button"
              data-testid="logbook-promote-label-btn"
              :disabled="linkingApp"
              class="inline-flex items-center gap-1 rounded-md border border-indigo-300 bg-white px-2 py-1 text-[11px] font-semibold text-indigo-900 hover:bg-indigo-50 disabled:opacity-50"
              @click="promoteShortLabelToApplication"
            >
              <AppWindow class="h-3 w-3" aria-hidden="true" />
              {{ t('logbook.promoteLabelBtn', { label: selectedAppLabel }) }}
            </button>

            <p v-if="linkAppError" role="alert" class="rounded bg-red-50 px-2 py-1 text-[11px] text-red-700">
              {{ linkAppError }}
            </p>
          </div>

          <div v-if="selected.kind !== 'column'" class="space-y-1">
            <div class="flex flex-wrap items-center gap-2">
              <label for="logbook-app-label-input" class="text-[11px] font-bold text-tejon-navy">
                {{ t('logbook.appLabelLabel') }}
              </label>
              <input
                id="logbook-app-label-input"
                v-model="appLabelDraft"
                type="text"
                maxlength="60"
                data-testid="logbook-app-label-input"
                :placeholder="t('logbook.appLabelPlaceholder')"
                class="min-w-[9rem] flex-1 rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                @input="appLabelSaved = false"
                @keydown.enter.prevent="saveAppLabel"
                @keydown.esc="appLabelDraft = selectedAppLabel"
                @blur="saveAppLabel"
              />
              <span
                v-if="appLabelSaved"
                role="status"
                data-testid="logbook-app-label-saved"
                class="text-[11px] font-semibold text-tejon-emerald-dark"
              >
                {{ t('logbook.descSavedInline') }}
              </span>
            </div>
            <p class="text-[10px] text-slate-500">{{ t('logbook.shortLabelHint') }}</p>
            <p v-if="appLabelError" role="alert" class="rounded bg-red-50 px-2 py-1 text-[11px] text-red-700">
              {{ appLabelError }}
            </p>
          </div>

          <div
            v-if="selected.kind === 'column' && selectedColumnRecord"
            data-testid="logbook-column-meta"
            class="space-y-1.5 rounded-lg border border-slate-200 bg-slate-50/80 p-2.5 text-[11px]"
          >
            <p class="text-[10px] font-bold uppercase tracking-wide text-slate-500">
              {{ t('logbook.columnMetaTitle') }}
            </p>
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-slate-500">{{ t('logbook.typeLabel') }}:</span>
              <span class="rounded bg-white px-2 py-0.5 font-mono font-semibold text-tejon-navy ring-1 ring-slate-200">
                {{ selectedColumnRecord.data_type || t('common.none') }}
              </span>
              <span
                v-if="selectedColumnRecord.is_pk"
                class="rounded bg-amber-100 px-1.5 py-0.5 font-mono text-[10px] font-bold text-amber-800"
              >PK</span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-600">
                {{ selectedColumnRecord.is_nullable ? 'NULL' : 'NOT NULL' }}
              </span>
            </div>
            <div
              v-if="selectedColumnSizing && (selectedColumnSizing.category || selectedColumnSizing.pgAvgWidth || selectedColumnSizing.fixedBytes)"
              data-testid="inspector-column-sizing"
              class="flex flex-wrap items-center gap-1.5 pt-0.5"
            >
              <span class="text-slate-500">{{ t('storage.colSizingTitle') }}:</span>
              <span
                v-if="selectedColumnSizing.category"
                :title="t('storage.heavyColTooltip')"
                class="rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                :class="columnWeightBadgeClass(selectedColumnSizing.category)"
              >
                {{ t(columnWeightLabelKey(selectedColumnSizing.category)) }}
              </span>
              <span
                v-if="selectedColumnSizing.pgAvgWidth"
                :title="
                  t('storage.pgEstColSize', {
                    bytes: selectedColumnSizing.pgAvgWidth,
                    size: formatSizeMB(selectedColumnSizing.estimatedColumnMB) || '—',
                  })
                "
                class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-emerald-dark ring-1 ring-emerald-200"
              >
                {{ t('storage.pgAvgWidthHint', { bytes: selectedColumnSizing.pgAvgWidth }) }}<template v-if="formatSizeMB(selectedColumnSizing.estimatedColumnMB)"> · {{ formatSizeMB(selectedColumnSizing.estimatedColumnMB) }}</template>
              </span>
              <span
                v-else-if="selectedColumnSizing.fixedBytes"
                :title="t('storage.fixedBytesTooltip', { bytes: selectedColumnSizing.fixedBytes })"
                class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] text-slate-600 ring-1 ring-slate-200"
              >
                {{ t('storage.fixedBytesHint', { bytes: selectedColumnSizing.fixedBytes }) }}
              </span>
            </div>
            <p v-if="selectedColumnRecord.default_expr" class="font-mono text-slate-600">
              <span class="font-sans font-semibold text-slate-500">{{ t('logbook.defaultLabel') }}:</span>
              {{ selectedColumnRecord.default_expr }}
            </p>
            <p v-if="selectedColumnRecord.check_or_enum_values" class="font-mono text-indigo-800">
              <span class="font-sans font-semibold text-slate-500">{{ t('logbook.rulesLabel') }}:</span>
              {{ selectedColumnRecord.check_or_enum_values }}
            </p>
            <p v-if="selectedColumnRecord.description" class="text-slate-700">
              <span class="font-semibold text-slate-500">{{ t('logbook.nativeDescLabel') }}:</span>
              {{ selectedColumnRecord.description }}
            </p>
          </div>

          <template v-if="selected.kind === 'object'">
            <LogbookColumnNotesEditor
              v-if="describingColumns && selectedObjectColumns.length > 0"
              :key="selected.canonicalKey"
              :columns="selectedObjectColumns"
              :notes="columnNotes"
              @save="saveColumnNote"
            />
            <CatalogColumnMetaList
              v-else
              :columns="selectedObjectColumns"
              :loading="loadingObjectColumns"
              :object-storage="selectedObjectStorage"
              :row-estimate="selectedObjectRecord?.row_estimate"
              :title="t('logbook.tableColumnsTitle', { count: selectedObjectColumns.length })"
              selectable
              test-id="logbook-object-columns"
              max-height-class="max-h-48"
              @select="emit('select-column', $event)"
            />
            <button
              v-if="selectedObjectColumns.length > 0"
              type="button"
              data-testid="logbook-describe-columns-btn"
              :aria-pressed="describingColumns"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
              @click="describingColumns = !describingColumns"
            >
              <FilePenLine class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
              {{ describingColumns ? t('logbook.describeColumnsDone') : t('logbook.describeColumnsBtn') }}
            </button>
          </template>

          <div
            v-if="selected.kind === 'database'"
            data-testid="db-status-selector"
            class="space-y-2 rounded-lg border border-slate-200 bg-slate-50/80 p-2.5"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-[11px] font-bold text-tejon-navy">
                {{ t('logbook.dbStatusSectionTitle') }}
              </span>
              <span v-if="dbStatusNotice" class="text-[11px] font-semibold text-tejon-emerald-dark">
                {{ dbStatusNotice }}
              </span>
            </div>
            <p class="text-[11px] text-slate-500">{{ t('logbook.dbStatusHint') }}</p>
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="st in DATABASE_STATUSES"
                :key="st"
                type="button"
                :data-testid="`db-status-btn-${st}`"
                :aria-pressed="selectedDbStatus === st"
                :disabled="savingDbStatus"
                class="inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition-colors disabled:opacity-50"
                :class="dbStatusPillClass(st, selectedDbStatus === st)"
                @click="toggleDatabaseStatus(st)"
              >
                <span class="h-1.5 w-1.5 rounded-full" :class="dbStatusDotClass(st)" aria-hidden="true" />
                {{ t(`logbook.dbStatus_${st}`) }}
              </button>
            </div>
            <p v-if="dbStatusError" class="rounded bg-red-50 px-2 py-1 text-[11px] text-red-700">
              {{ dbStatusError }}
            </p>
          </div>

          <div class="space-y-2">
            <label for="logbook-desc-textarea" class="block font-bold text-tejon-navy">
              {{ t('logbook.descTitle') }}
            </label>
            <p class="text-[11px] text-slate-500">{{ t('logbook.descHint') }}</p>
            <textarea
              id="logbook-desc-textarea"
              :value="descDraft"
              rows="3"
              data-testid="logbook-desc-input"
              :placeholder="t('logbook.descPlaceholder')"
              class="max-h-72 min-h-[4.5rem] w-full rounded-lg border border-slate-300 p-2.5 text-xs [field-sizing:content] focus:border-tejon-emerald focus:outline-none"
              @input="emit('update:descDraft', ($event.target as HTMLTextAreaElement).value)"
              @keydown="onDescKeydown"
            />
            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                data-testid="logbook-save-desc-btn"
                :disabled="savingDesc"
                :title="t('logbook.saveDescShortcut')"
                class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
                @click="emit('save-desc')"
              >
                <Save class="h-3.5 w-3.5" aria-hidden="true" />
                {{ savingDesc ? t('logbook.savingDescBtn') : t('logbook.saveDescBtn') }}
              </button>
              <button
                v-if="descDirty"
                type="button"
                data-testid="logbook-discard-desc-btn"
                :disabled="savingDesc"
                class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-45"
                @click="emit('update:descDraft', savedDesc)"
              >
                {{ t('logbook.discardDescBtn') }}
              </button>
              <span role="status" class="text-[11px]">
                <span v-if="descDirty" data-testid="logbook-desc-dirty" class="font-medium text-amber-800">
                  {{ t('logbook.descUnsavedHint') }}
                </span>
                <span v-else-if="descSaved" data-testid="logbook-desc-saved" class="font-semibold text-tejon-emerald-dark">
                  {{ t('logbook.descSavedInline') }}
                </span>
              </span>
            </div>
          </div>

          <div v-if="selectedBookmarkTarget" class="border-t border-slate-100 pt-3">
            <CatalogBookmarkControl
              :target-kind="selectedBookmarkTarget.targetKind"
              :target-id="selectedBookmarkTarget.targetId"
              :server-id="selected.serverId"
              :database-id="selected.databaseId"
              :label="selected.label"
              :bookmark="selectedBookmark"
              @saved="emit('bookmark-saved', $event)"
              @deleted="(k, id) => emit('bookmark-deleted', k, id)"
            />
          </div>

          <div v-if="nodeDrafts.length > 0" class="space-y-2 border-t border-slate-100 pt-3">
            <p class="font-bold text-amber-950">{{ t('logbook.draftsTitle') }}</p>
            <div
              v-for="draft in nodeDrafts"
              :key="draft.id"
              class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-200 bg-amber-50 p-2.5"
            >
              <p class="text-amber-950">{{ draft.notes }}</p>
              <div class="flex items-center gap-1.5">
                <button
                  type="button"
                  :data-testid="`accept-draft-btn-${draft.id}`"
                  class="inline-flex items-center gap-1 rounded bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E]"
                  @click="emit('accept-draft', draft)"
                >
                  <CheckCircle2 class="h-3 w-3" aria-hidden="true" />
                  {{ t('logbook.acceptDraftBtn') }}
                </button>
                <button
                  type="button"
                  :data-testid="`discard-draft-btn-${draft.id}`"
                  class="inline-flex items-center gap-1 rounded border border-red-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-50"
                  @click="emit('discard-draft', draft)"
                >
                  <Trash2 class="h-3 w-3" aria-hidden="true" />
                  {{ t('logbook.discardDraftBtn') }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <LogbookDependenciesPanel
          :selected="selected"
          :servers="servers"
          :databases-by-server="databasesByServer"
          :dependencies="dependencies"
          :saving="savingDep"
          @add="emit('add-dep', $event)"
          @request-delete="emit('request-delete-dep', $event)"
        />

        <div
          data-testid="logbook-incoming-deps-panel"
          class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
        >
          <div class="flex items-center gap-2">
            <GitFork class="h-4 w-4 text-purple-600" aria-hidden="true" />
            <h4 class="text-sm font-bold text-tejon-navy">{{ t('logbook.incomingDepsTitle') }}</h4>
          </div>

          <p
            v-if="incomingDependencies.length === 0"
            class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-2 text-slate-500"
          >
            {{ t('logbook.incomingDepsEmpty') }}
          </p>

          <div v-else class="space-y-2">
            <div
              v-for="dep in incomingDependencies"
              :key="dep.id"
              :data-testid="`incoming-dep-item-${dep.id}`"
              class="flex items-start justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 p-2.5"
            >
              <div class="min-w-0 space-y-0.5">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="rounded bg-purple-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-purple-900">
                    {{ kindLabel(dep.source_kind) }}
                  </span>
                  <span class="font-semibold text-tejon-navy">
                    {{ formatDependencySourceLabel(dep, servers) }}
                  </span>
                </div>
                <p v-if="dep.notes" class="text-slate-700">{{ dep.notes }}</p>
              </div>

              <span
                v-if="dep.source_kind.toLowerCase() === 'external'"
                class="shrink-0 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
              >
                {{ t('logbook.incomingDepExternalBadge') }}
              </span>
              <button
                v-else
                type="button"
                :data-testid="`incoming-dep-goto-${dep.id}`"
                class="inline-flex shrink-0 items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
                @click="emit('go-to-source', dep)"
              >
                <ArrowUpRight class="h-3 w-3" aria-hidden="true" />
                {{ t('logbook.incomingDepGoToSourceBtn') }}
              </button>
            </div>
          </div>
        </div>

        <div
          v-if="selected.kind === 'routine'"
          class="space-y-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <FileCode2 class="h-4 w-4 text-indigo-600" aria-hidden="true" />
              <h4 class="font-bold text-tejon-navy">{{ t('logbook.routineDefinitionTitle') }}</h4>
            </div>
            <span
              v-if="selected.routineType"
              class="rounded bg-indigo-50 px-2 py-0.5 font-mono text-[10px] font-semibold uppercase text-indigo-800"
            >
              {{ selected.routineType }}
            </span>
          </div>
          <p v-if="selected.routineSignature" class="rounded bg-slate-50 px-2.5 py-1.5 font-mono text-[11px] text-slate-700">
            {{ selected.routineSignature }}
          </p>
          <p v-if="selected.routineIsEncrypted && !selected.routineDefinition" class="text-amber-800">
            {{ t('logbook.routineEncryptedNotice') }}
          </p>
          <pre
            v-else-if="selected.routineDefinition"
            class="max-h-56 overflow-auto rounded-lg border border-slate-200 bg-slate-950 p-3 font-mono text-[11px] text-slate-100"
          ><code>{{ selected.routineDefinition }}</code></pre>
        </div>

        <div
          v-if="selected.kind === 'object'"
          class="space-y-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
        >
          <div class="flex items-center gap-2">
            <KeyRound class="h-4 w-4 text-slate-500" aria-hidden="true" />
            <h4 class="font-bold text-tejon-navy">{{ t('logbook.detectedFksTitle') }}</h4>
          </div>
          <p v-if="!selected.foreignKeys?.length" class="text-slate-500">
            {{ t('logbook.detectedFksEmpty') }}
          </p>
          <ul v-else class="space-y-1 font-mono text-[11px] text-slate-700">
            <li v-for="fk in selected.foreignKeys" :key="fk.id">
              {{ fk.constraint_name }}: {{ fk.src_column }} → {{ fk.dst_object_id }} ({{ fk.dst_column }})
            </li>
          </ul>
        </div>

        <div
          v-if="accessTarget"
          data-testid="inspector-access-section"
          class="space-y-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
        >
          <button
            type="button"
            data-testid="inspector-access-toggle"
            :aria-expanded="accessOpen"
            class="flex w-full items-center gap-2 text-left"
            @click="accessOpen = !accessOpen"
          >
            <ChevronDown v-if="accessOpen" class="h-3.5 w-3.5 text-slate-500" aria-hidden="true" />
            <ChevronRight v-else class="h-3.5 w-3.5 text-slate-500" aria-hidden="true" />
            <ShieldCheck class="h-4 w-4 text-tejon-emerald" aria-hidden="true" />
            <h4 class="font-bold text-tejon-navy">{{ t('logbook.accessSectionTitle') }}</h4>
          </button>
          <TargetAccessPanel
            v-if="accessOpen"
            :server-id="accessTarget.serverId"
            :database-name="accessTarget.databaseName"
            :object-name="accessTarget.objectName"
            :kind="accessTarget.kind"
          />
        </div>
      </template>
    </div>

    <div
      v-show="localTab === 'ask'"
      data-testid="inspector-panel-ask"
      role="tabpanel"
      class="space-y-2.5 lg:min-h-0 lg:flex-1 lg:overflow-y-auto"
    >
      <div class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-[11px] font-medium text-slate-700">
        {{ t('logbook.askContextBadge', { scope: askContextLabel }) }}
      </div>
      <LogbookAskAIPanel :selected="selected" />
    </div>

    <ConfirmDialog
      :open="Boolean(unlinkTarget)"
      :title="t('logbook.unlinkConfirmTitle')"
      :message="unlinkTarget ? t('logbook.unlinkConfirmMessage', { name: unlinkTarget.application_name }) : ''"
      :confirm-label="t('logbook.unlinkConfirmBtn')"
      :loading="linkingApp"
      :error="unlinkError"
      variant="danger"
      test-id="confirm-unlink-app-dialog"
      confirm-test-id="confirm-unlink-app-btn"
      cancel-test-id="cancel-unlink-app-btn"
      @confirm="confirmUnlinkApplication"
      @cancel="unlinkTarget = null; unlinkError = null"
    />
  </aside>
</template>
