<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import { Activity, ArrowLeft, Database, FileJson, Layers, Search, Shield, X } from 'lucide-vue-next'
import DatabaseMatcherPanel from '../components/DatabaseMatcherPanel.vue'
import ExplorerAnnotationHitCard from '../components/ExplorerAnnotationHitCard.vue'
import ExplorerBookmarksPanel from '../components/ExplorerBookmarksPanel.vue'
import ExplorerColumnTraceModal from '../components/ExplorerColumnTraceModal.vue'
import ExplorerImportDraftsPanel from '../components/ExplorerImportDraftsPanel.vue'
import ExplorerNotesCard from '../components/ExplorerNotesCard.vue'
import ExplorerObjectDetailCard from '../components/ExplorerObjectDetailCard.vue'
import ExplorerPermissionResultsCard from '../components/ExplorerPermissionResultsCard.vue'
import ExplorerQuickCatalogCard from '../components/ExplorerQuickCatalogCard.vue'
import ExplorerRoutineHitsCard from '../components/ExplorerRoutineHitsCard.vue'
import LineageCard from '../components/LineageCard.vue'
import ServerActivityCard from '../components/ServerActivityCard.vue'
import ExplorerSearchResultsCard from '../components/ExplorerSearchResultsCard.vue'
import PermissionLensPanel from '../components/PermissionLensPanel.vue'
import RoutineSourceCard from '../components/RoutineSourceCard.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  annotationKeyColumn,
  annotationKeyObject,
  annotationKeyRoutine,
  filterObjectAnnotations,
  findScopedColumnAnnotation,
  matchesParsedTarget,
  mergeAnnotationRecord,
  parseAnnotationKey,
} from '../utils/annotations'
import { buildSelectTableSQL } from '../utils/queryExport'
import {
  api,
  getApi,
  type AnnotationRecord,
  type ApplicationRecord,
  type AssetApplicationLink,
  type CatalogBookmarkRecord,
  type CatalogDependencyRecord,
  type ColumnUsageReport,
  type ObjectDetail,
  type PrincipalAccessView,
  type RoutineHit,
  type RoutineRecord,
  type SearchMatchMode,
  type SearchResults,
  type TargetAccessView,
} from '../types/api'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const isViewActive = ref(true)
let loadedCatalogVersion = 0
let loadedAppsVersion = -1

const searchQuery = ref('')
const searchMatchMode = ref<SearchMatchMode>('contains')
const searching = ref(false)
const searchResults = ref<SearchResults | null>(null)
const searchError = ref<string | null>(null)
const bookmarksError = ref<string | null>(null)

const columnTraceOpen = ref(false)
const columnTraceTarget = ref<{ objectId: string; columnName: string; qualifiedTableName: string } | null>(null)
const columnTraceLoading = ref(false)
const columnTraceError = ref<string | null>(null)
const columnTraceReport = ref<ColumnUsageReport | null>(null)
let columnTraceSeq = 0

const detail = ref<ObjectDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref<string | null>(null)

const columnFilter = ref('')
const routineHits = ref<RoutineHit[]>([])
const routineDetail = ref<RoutineRecord | null>(null)
const selectedAnnotationHit = ref<AnnotationRecord | null>(null)
const objectDependencies = ref<CatalogDependencyRecord[]>([])
const linkedApps = ref<ApplicationRecord[]>([])
const staleBookmark = ref<CatalogBookmarkRecord | null>(null)
const quickCatalogFocus = ref<{ serverId: string; databaseId?: string; databaseName?: string; nonce: number } | null>(null)
let quickFocusNonce = 0

const activePrincipalAccess = ref<PrincipalAccessView | null>(null)
const activeTargetAccess = ref<TargetAccessView | null>(null)

const objNoteDraft = ref('')
const colNoteTarget = ref('')
const colNoteDraft = ref('')
const savingNote = ref(false)
const noteStatus = ref<string | null>(null)

const showImportPanel = ref(false)
const importDialogRef = ref<HTMLElement | null>(null)
const explorerMode = ref<'catalog' | 'activity' | 'matcher' | 'permissions'>('catalog')
const detailTab = ref<'columns' | 'lineage' | 'routines' | 'notes'>('columns')
const routineTab = ref<'source' | 'lineage'>('source')
const importDraftsRaw = ref('')
const importingDrafts = ref(false)
const importedCount = ref<number | null>(null)

useModalA11y({
  open: () => showImportPanel.value,
  containerRef: importDialogRef,
  dismissible: () => !importingDrafts.value,
  onClose: () => {
    showImportPanel.value = false
  },
})

const targetServerId = ref('')
const targetDbName = ref('')
const targetObjectName = ref('')

const qualifiedObjectName = ref('')
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const assetAppLinks = ref<AssetApplicationLink[]>([])
const routineContext = ref({ serverId: '', databaseId: '', databaseName: '' })

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of bookmarks.value) m.set(`${b.target_kind}:${b.target_id}`, b)
  return m
})
const bookmarkGroups = computed(() => {
  const set = new Set<string>()
  for (const b of bookmarks.value) {
    const g = (b.group_name || '').trim()
    if (g) set.add(g)
  }
  return [...set].sort((a, b) => a.localeCompare(b, undefined, { sensitivity: 'base' }))
})

const hasRightSelection = computed(() =>
  Boolean(
    activePrincipalAccess.value ||
      activeTargetAccess.value ||
      detailLoading.value ||
      detail.value ||
      routineDetail.value ||
      selectedAnnotationHit.value
  )
)

const permissionServerEngine = computed(() => {
  const srvId =
    activeTargetAccess.value?.server_id ||
    activePrincipalAccess.value?.principal.server_id ||
    ''
  return serversStore.servers.find((s) => s.id === srvId)?.engine ?? ''
})

const permissionServerName = computed(() => {
  const srvId =
    activeTargetAccess.value?.server_id ||
    activePrincipalAccess.value?.principal.server_id ||
    ''
  return serversStore.servers.find((s) => s.id === srvId)?.name || srvId
})

function clearPermissionResults(): void {
  activePrincipalAccess.value = null
  activeTargetAccess.value = null
}

function handlePrincipalAccess(res: PrincipalAccessView): void {
  activeTargetAccess.value = null
  activePrincipalAccess.value = res
  explorerMode.value = 'permissions'
}

function handleTargetAccess(res: TargetAccessView): void {
  activePrincipalAccess.value = null
  activeTargetAccess.value = res
  explorerMode.value = 'permissions'
}

function resetToQuickCatalog(): void {
  detail.value = null
  routineHits.value = []
  routineDetail.value = null
  selectedAnnotationHit.value = null
  objectDependencies.value = []
  linkedApps.value = []
  detailError.value = null
  staleBookmark.value = null
  clearPermissionResults()
}

function dismissErrors(): void {
  searchError.value = null
  detailError.value = null
  bookmarksError.value = null
  staleBookmark.value = null
}

async function removeStaleBookmark(): Promise<void> {
  const rec = staleBookmark.value
  if (!rec) return
  try {
    const fn = getApi().deleteCatalogBookmark
    if (typeof fn === 'function') {
      await fn(rec.target_kind, rec.target_id)
    }
    handleBookmarkDeleted(rec.target_kind, rec.target_id)
    dismissErrors()
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  }
}

function clearSearch(): void {
  searchQuery.value = ''
  searchResults.value = null
  searchError.value = null
}

async function loadBookmarks(): Promise<void> {
  const client = getApi()
  if (typeof client.listCatalogBookmarks !== 'function') return
  bookmarksError.value = null
  try {
    bookmarks.value = (await client.listCatalogBookmarks('', '', '', false, '')) ?? []
  } catch (err) {
    bookmarksError.value = err instanceof Error ? err.message : String(err)
  }
}

async function loadAssetAppLinks(): Promise<void> {
  const client = getApi()
  if (typeof client.listAllApplicationAssetLinks !== 'function') return
  try {
    assetAppLinks.value = (await client.listAllApplicationAssetLinks()) ?? []
    loadedAppsVersion = appStore.applicationsVersion
  } catch {
    // Non-fatal in Explorer views
  }
}

function handleBookmarkSaved(rec: CatalogBookmarkRecord): void {
  const idx = bookmarks.value.findIndex((b) => b.target_kind === rec.target_kind && b.target_id === rec.target_id)
  if (idx >= 0) {
    bookmarks.value = bookmarks.value.map((b, i) => (i === idx ? rec : b))
  } else {
    bookmarks.value = [rec, ...bookmarks.value]
  }
}

function handleBookmarkDeleted(targetKind: string, targetId: string): void {
  bookmarks.value = bookmarks.value.filter((b) => !(b.target_kind === targetKind && b.target_id === targetId))
}

function refreshExplorerData(): void {
  void loadBookmarks()
  void loadAssetAppLinks()
  if (searchQuery.value.trim() || searchResults.value !== null) {
    void runSearch()
  }
  if (detail.value?.object.id) {
    void selectObject(detail.value.object.id, { preserveDrafts: true })
  }
}

function applyPendingExplorerTarget(): void {
  const target = appStore.consumePendingExplorerTarget()
  if (!target) return
  if (target.kind === 'object') {
    void selectObject(target.id)
  } else {
    void openRoutine(target.id, {
      serverId: target.serverId,
      databaseId: target.databaseId,
      databaseName: target.databaseName,
    })
  }
}

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  void loadBookmarks()
  void loadAssetAppLinks()
  applyPendingExplorerTarget()
})

onActivated(() => {
  isViewActive.value = true
  void loadBookmarks()
  if (appStore.applicationsVersion !== loadedAppsVersion) {
    void loadAssetAppLinks()
  }
  if (serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    refreshExplorerData()
  }
  applyPendingExplorerTarget()
})

onDeactivated(() => {
  isViewActive.value = false
})

watch(
  () => appStore.pendingExplorerTarget,
  (target) => {
    if (isViewActive.value && target) {
      applyPendingExplorerTarget()
    }
  }
)

watch(explorerMode, () => {
  detailError.value = null
  staleBookmark.value = null
})

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      refreshExplorerData()
    }
  }
)

watch(
  () => appStore.applicationsVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedAppsVersion) {
      void loadAssetAppLinks()
    }
  }
)

let searchSeq = 0
let detailSeq = 0
let routineHitsSeq = 0
let routineSeq = 0

async function runSearch(): Promise<void> {
  const seq = ++searchSeq
  searching.value = true
  searchError.value = null
  const q = searchQuery.value.trim()
  try {
    const client = getApi()
    const res =
      searchMatchMode.value === 'exact' && typeof client.searchCatalogWithOptions === 'function'
        ? await client.searchCatalogWithOptions({ query: q, match_mode: 'exact' })
        : await api.searchCatalog(q)
    if (seq !== searchSeq) return
    searchResults.value = res
  } catch (err) {
    if (seq !== searchSeq) return
    searchError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === searchSeq) {
      searching.value = false
    }
  }
}

function setSearchMatchMode(mode: SearchMatchMode): void {
  if (searchMatchMode.value === mode) return
  searchMatchMode.value = mode
  if (searchQuery.value.trim() && searchResults.value !== null) {
    void runSearch()
  }
}

async function openColumnTrace(objectId: string, columnName: string, tableLabel = ''): Promise<void> {
  const seq = ++columnTraceSeq
  columnTraceTarget.value = { objectId, columnName, qualifiedTableName: tableLabel }
  columnTraceOpen.value = true
  columnTraceLoading.value = true
  columnTraceError.value = null
  columnTraceReport.value = null
  try {
    const res = await api.traceColumnUsage(objectId, columnName)
    if (seq !== columnTraceSeq) return
    columnTraceReport.value = res
  } catch (err) {
    if (seq !== columnTraceSeq) return
    columnTraceError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === columnTraceSeq) {
      columnTraceLoading.value = false
    }
  }
}

function retryColumnTrace(): void {
  if (!columnTraceTarget.value) return
  void openColumnTrace(
    columnTraceTarget.value.objectId,
    columnTraceTarget.value.columnName,
    columnTraceTarget.value.qualifiedTableName
  )
}

function closeColumnTrace(): void {
  columnTraceSeq++
  columnTraceOpen.value = false
  columnTraceLoading.value = false
}

function handleTraceOpenObject(objectId: string): void {
  closeColumnTrace()
  explorerMode.value = 'catalog'
  void selectObject(objectId)
}

function handleTraceOpenRoutine(
  routineId: string,
  ctx: { serverId: string; databaseId: string; databaseName: string }
): void {
  closeColumnTrace()
  explorerMode.value = 'catalog'
  void openRoutine(routineId, ctx)
}

const objectAnnotations = computed<AnnotationRecord[]>(() =>
  detail.value ? filterObjectAnnotations(detail.value) : []
)

async function selectObject(objectId: string, opts?: { preserveDrafts?: boolean }): Promise<void> {
  const seq = ++detailSeq
  const hitsSeq = ++routineHitsSeq
  const preserveSameObject = Boolean(opts?.preserveDrafts && detail.value?.object.id === objectId)
  const prevSavedObjNote = preserveSameObject
    ? (objectAnnotations.value.find((a) => a.target_kind.toLowerCase() === 'object')?.notes ?? '')
    : ''
  const prevObjDraft = preserveSameObject ? objNoteDraft.value : ''
  const prevColTarget = preserveSameObject ? colNoteTarget.value : ''
  const prevColFilter = preserveSameObject ? columnFilter.value : ''
  const prevSavedColNote =
    preserveSameObject && prevColTarget ? (findColumnAnnotation(prevColTarget)?.notes ?? '') : ''
  const prevColDraft = preserveSameObject ? colNoteDraft.value : ''

  clearPermissionResults()
  detailLoading.value = true
  detailError.value = null
  noteStatus.value = null
  if (!preserveSameObject) {
    routineDetail.value = null
    selectedAnnotationHit.value = null
    columnFilter.value = ''
    colNoteTarget.value = ''
    colNoteDraft.value = ''
    detailTab.value = 'columns'
  }
  explorerMode.value = 'catalog'
  try {
    const objDetail = await api.getObjectDetail(objectId)
    if (seq !== detailSeq) return
    detail.value = objDetail
    const qName = objDetail.object.schema_name
      ? `${objDetail.object.schema_name}.${objDetail.object.name}`
      : objDetail.object.name
    qualifiedObjectName.value = qName
    targetServerId.value = objDetail.server.id
    targetDbName.value = objDetail.database.name
    targetObjectName.value = qName

    const existingObjNote = objectAnnotations.value.find(
      (a) => a.target_kind.toLowerCase() === 'object'
    )
    objNoteDraft.value =
      preserveSameObject && prevObjDraft !== prevSavedObjNote
        ? prevObjDraft
        : (existingObjNote?.notes ?? '')

    if (preserveSameObject) {
      columnFilter.value = prevColFilter
      const stillHasCol = prevColTarget && objDetail.columns.some((c) => c.name === prevColTarget)
      if (stillHasCol) {
        colNoteTarget.value = prevColTarget
        colNoteDraft.value =
          prevColDraft !== prevSavedColNote
            ? prevColDraft
            : (findColumnAnnotation(prevColTarget)?.notes ?? '')
      } else {
        colNoteTarget.value = ''
        colNoteDraft.value = ''
      }
    }

    if (!preserveSameObject) {
      objectDependencies.value = []
      linkedApps.value = []
    }
    const hits = await api.findReferencingRoutines(objDetail.database.id, qName, '')
    if (seq !== detailSeq || hitsSeq !== routineHitsSeq) return
    routineHits.value = hits

    const objKey =
      objDetail.annotation_key?.trim() ||
      annotationKeyObject(objDetail.server.id, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name)

    const depsFn = getApi().listCatalogDependencies
    if (typeof depsFn === 'function') {
      try {
        const deps = (await depsFn(objKey)) ?? []
        if (seq === detailSeq) {
          objectDependencies.value = deps.filter((d) => d.source_kind.toLowerCase() === 'object')
        }
      } catch {
        if (seq === detailSeq) objectDependencies.value = []
      }
    }
    const appsFn = getApi().listApplicationsForAsset
    if (typeof appsFn === 'function') {
      try {
        const foundApps = (await appsFn('object', objKey)) ?? []
        if (seq === detailSeq) linkedApps.value = foundApps
      } catch {
        if (seq === detailSeq) linkedApps.value = []
      }
    }
  } catch (err) {
    if (seq !== detailSeq) return
    if (preserveSameObject) {
      detail.value = null
      routineHits.value = []
    }
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === detailSeq) {
      detailLoading.value = false
    }
  }
}

function findColumnAnnotation(colName: string): AnnotationRecord | undefined {
  if (!detail.value || !colName) return undefined
  return findScopedColumnAnnotation(detail.value, objectAnnotations.value, colName)
}

watch(colNoteTarget, (colName) => {
  colNoteDraft.value = colName ? (findColumnAnnotation(colName)?.notes ?? '') : ''
})

async function openAnnotationHit(ann: AnnotationRecord): Promise<void> {
  clearPermissionResults()
  detail.value = null
  routineHits.value = []
  routineDetail.value = null
  selectedAnnotationHit.value = ann
  detailError.value = null
  const kind = ann.target_kind.toLowerCase()
  const parsed = parseAnnotationKey(kind, ann.target_key)
  if (!parsed) return
  try {
    if (kind === 'object') {
      const objTerm = parsed.objectOrRoutine
      if (!objTerm) return
      const res = await api.searchCatalog(objTerm)
      const hit = res.objects.find((o) => matchesParsedTarget(o, parsed))
      if (hit) {
        await selectObject(hit.id)
        detailTab.value = 'notes'
      }
    } else if (kind === 'column') {
      const colTerm = parsed.columnName
      const tblTerm = parsed.objectOrRoutine
      if (!colTerm || !tblTerm) return
      const res = await api.searchCatalog(tblTerm)
      const hit = res.objects.find((o) => matchesParsedTarget(o, parsed))
      if (hit) {
        await selectObject(hit.id)
        colNoteTarget.value = colTerm
        detailTab.value = 'notes'
      }
    } else if (kind === 'routine') {
      const rtTerm = parsed.objectOrRoutine
      if (!rtTerm) return
      const res = await api.searchCatalog(rtTerm)
      const hit = res.routines.find((r) => matchesParsedTarget(r, parsed))
      if (hit) await openRoutine(hit.id)
    }
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  }
}

async function filterRoutinesByColumn(colName: string): Promise<void> {
  columnFilter.value = colName
  if (!detail.value) return
  const hitsSeq = ++routineHitsSeq
  const dbId = detail.value.database.id
  const qName = qualifiedObjectName.value
  try {
    const hits = await api.findReferencingRoutines(dbId, qName, colName)
    if (hitsSeq !== routineHitsSeq) return
    routineHits.value = hits
  } catch (err) {
    if (hitsSeq !== routineHitsSeq) return
    detailError.value = err instanceof Error ? err.message : String(err)
  }
}

async function openRoutine(
  routineId: string,
  ctx?: { serverId?: string; databaseId?: string; databaseName?: string }
): Promise<void> {
  const seq = ++routineSeq
  clearPermissionResults()
  explorerMode.value = 'catalog'
  routineTab.value = 'source'
  detailError.value = null
  if (!detail.value || (ctx?.databaseId && detail.value.database.id !== ctx.databaseId)) {
    detail.value = null
    routineHits.value = []
  }
  try {
    const rt = await api.getRoutineDetail(routineId)
    if (seq !== routineSeq) return
    routineDetail.value = rt
    linkedApps.value = []
    const appsFn = getApi().listApplicationsForAsset
    const srvId = ctx?.serverId || detail.value?.server.id || ''
    const dbName = ctx?.databaseName || detail.value?.database.name || ''
    if (typeof appsFn === 'function' && srvId && dbName) {
      const rtKey = annotationKeyRoutine(srvId, dbName, rt.schema_name, rt.name)
      try {
        const foundApps = (await appsFn('routine', rtKey)) ?? []
        if (seq === routineSeq) linkedApps.value = foundApps
      } catch {
        if (seq === routineSeq) linkedApps.value = []
      }
    }
    let sId = ctx?.serverId ?? ''
    const dId = ctx?.databaseId || rt.database_id
    let dName = ctx?.databaseName ?? ''
    if (detail.value && detail.value.database.id === rt.database_id) {
      sId = sId || detail.value.server.id
      dName = dName || detail.value.database.name
    }
    if ((!sId || !dName) && typeof getApi().listServers === 'function' && typeof getApi().listServerDatabases === 'function') {
      const srvs = await getApi().listServers()
      for (const srv of srvs ?? []) {
        if (sId && srv.id !== sId) continue
        const dbs = await getApi().listServerDatabases?.(srv.id)
        const hit = (dbs ?? []).find((d) => d.id === rt.database_id)
        if (hit) {
          sId = srv.id
          dName = hit.name
          break
        }
      }
    }
    routineContext.value = { serverId: sId, databaseId: dId, databaseName: dName }
  } catch (err) {
    if (seq !== routineSeq) return
    detailError.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleQuickOpenRoutine(
  routineId: string,
  ctx: { serverId: string; databaseId: string; databaseName: string }
): Promise<void> {
  detail.value = null
  routineHits.value = []
  selectedAnnotationHit.value = null
  await openRoutine(routineId, ctx)
}

async function openBookmark(rec: CatalogBookmarkRecord): Promise<void> {
  dismissErrors()
  const kind = (rec.target_kind || '').trim().toLowerCase()
  if (kind === 'database') {
    const client = getApi()
    let matchedDbId = rec.target_id
    let found = true
    if (typeof client.listServerDatabases === 'function' && rec.server_id) {
      try {
        const dbs = (await client.listServerDatabases(rec.server_id)) ?? []
        const byId = dbs.find((d) => d.id === rec.target_id)
        const byName = !byId && rec.label
          ? dbs.find((d) => d.name.trim().toLowerCase() === rec.label.trim().toLowerCase())
          : undefined
        if (byId) {
          matchedDbId = byId.id
        } else if (byName) {
          matchedDbId = byName.id
        } else if (dbs.length >= 0) {
          found = false
        }
      } catch {
        found = false
      }
    }
    if (!found) {
      staleBookmark.value = rec
      detailError.value = t('explorer.bookmarkNotFound', { label: rec.label || rec.target_id })
      return
    }
    resetToQuickCatalog()
    explorerMode.value = 'catalog'
    quickCatalogFocus.value = {
      serverId: rec.server_id,
      databaseId: matchedDbId,
      databaseName: rec.label || undefined,
      nonce: ++quickFocusNonce,
    }
    return
  }
  if (kind === 'server') {
    resetToQuickCatalog()
    explorerMode.value = 'catalog'
    quickCatalogFocus.value = {
      serverId: rec.target_id || rec.server_id,
      nonce: ++quickFocusNonce,
    }
    return
  }
  if (kind === 'routine') {
    detail.value = null
    routineHits.value = []
    await openRoutine(rec.target_id, { serverId: rec.server_id, databaseId: rec.database_id })
    if (detailError.value) staleBookmark.value = rec
    return
  }
  await selectObject(rec.target_id)
  if (detailError.value) staleBookmark.value = rec
}

function openDetailInLogbook(): void {
  if (!detail.value) return
  appStore.openInLogbook({
    kind: 'object',
    serverId: detail.value.server.id,
    databaseId: detail.value.database.id,
    objectId: detail.value.object.id,
  })
}

function createQueryFromObject(): void {
  if (!detail.value) return
  appStore.openNewQueryDraft({
    serverId: detail.value.server.id,
    databaseId: detail.value.database.id,
    databaseName: detail.value.database.name,
    title: t('explorer.queryDraftTitle', { name: qualifiedObjectName.value }),
    sqlText: buildSelectTableSQL(
      detail.value.server.engine,
      detail.value.object.schema_name,
      detail.value.object.name
    ),
  })
}

function openRoutineInLogbook(rt: RoutineRecord): void {
  const srvId = routineContext.value.serverId || targetServerId.value
  const dbId = routineContext.value.databaseId || rt.database_id
  if (!srvId || !dbId) return
  appStore.openInLogbook({
    kind: 'routine',
    serverId: srvId,
    databaseId: dbId,
    routineId: rt.id,
  })
}

function createQueryFromRoutine(rt: RoutineRecord, recommendedAccount: string): void {
  const qName = rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name
  appStore.openNewQueryDraft({
    serverId: routineContext.value.serverId || targetServerId.value,
    databaseId: routineContext.value.databaseId || rt.database_id,
    databaseName: routineContext.value.databaseName || targetDbName.value,
    title: t('explorer.queryDraftTitle', { name: qName }),
    relatedRoutineId: rt.id,
    recommendedAccount,
    sqlText: `${t('explorer.queryDraftRoutineComment', { name: qName })}\nSELECT 1 AS preview`,
  })
}

function createQueryFromBookmark(rec: CatalogBookmarkRecord): void {
  const labelOrId = rec.label || rec.target_id
  appStore.openNewQueryDraft({
    serverId: rec.server_id,
    databaseId: rec.database_id,
    databaseName: '',
    title: t('explorer.queryDraftTitle', { name: labelOrId }),
    relatedRoutineId: rec.target_kind === 'routine' ? rec.target_id : '',
    recommendedAccount: rec.recommended_account,
    sqlText:
      rec.target_kind === 'object' && rec.label
        ? `SELECT * FROM ${rec.label}`
        : `${t('explorer.queryDraftBookmarkComment', { name: labelOrId })}\nSELECT 1 AS preview`,
  })
}

function replaceOrAppendAnnotation(saved: AnnotationRecord): void {
  if (!detail.value) return
  detail.value = { ...detail.value, annotations: mergeAnnotationRecord(detail.value.annotations, saved) }
}

async function saveHumanAnnotation(
  targetKind: string,
  targetKey: string,
  notes: string,
  successMsg: string,
  onSaved?: (saved: AnnotationRecord) => void
): Promise<void> {
  const expectedObjId = detail.value?.object.id ?? ''
  savingNote.value = true
  detailError.value = null
  try {
    const saved = await api.upsertAnnotation({ target_kind: targetKind, target_key: targetKey, notes, source: 'human' })
    if (expectedObjId) {
      if (detail.value?.object.id === expectedObjId) {
        replaceOrAppendAnnotation(saved)
        onSaved?.(saved)
        noteStatus.value = successMsg
      }
    } else {
      onSaved?.(saved)
      noteStatus.value = successMsg
    }
    void serversStore.refreshNotes()
  } catch (err) {
    if (!expectedObjId || detail.value?.object.id === expectedObjId) {
      detailError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    savingNote.value = false
  }
}

async function clearHumanAnnotation(
  existing: AnnotationRecord | undefined,
  onCleared?: () => void
): Promise<void> {
  if (!existing) {
    noteStatus.value = t('explorer.noteEmptyNotice')
    return
  }
  const expectedObjId = detail.value?.object.id ?? ''
  savingNote.value = true
  detailError.value = null
  try {
    await api.deleteAnnotation(existing.id)
    if (detail.value && detail.value.object.id === expectedObjId) {
      detail.value = {
        ...detail.value,
        annotations: detail.value.annotations.filter((a) => a.id !== existing.id),
      }
      onCleared?.()
      noteStatus.value = t('explorer.noteCleared')
    }
    void serversStore.refreshNotes()
  } catch (err) {
    if (!expectedObjId || detail.value?.object.id === expectedObjId) {
      detailError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    savingNote.value = false
  }
}

async function validateAnnotation(ann: AnnotationRecord): Promise<void> {
  await saveHumanAnnotation(ann.target_kind, ann.target_key, ann.notes, t('explorer.noteValidated'), (saved) => {
    if (selectedAnnotationHit.value?.id === ann.id) selectedAnnotationHit.value = saved
  })
}

async function saveObjectNote(): Promise<void> {
  if (!detail.value) return
  const trimmed = objNoteDraft.value.trim()
  if (!trimmed) {
    const existing = objectAnnotations.value.find(
      (a) => a.target_kind.toLowerCase() === 'object' && a.source !== 'ai_draft'
    )
    await clearHumanAnnotation(existing, () => {
      objNoteDraft.value = ''
    })
    return
  }
  const d = detail.value
  const targetKey =
    d.annotation_key?.trim() || annotationKeyObject(d.server.id, d.database.name, d.object.schema_name, d.object.name)
  await saveHumanAnnotation('object', targetKey, trimmed, t('explorer.noteObjSaved'))
}

async function saveColumnNote(): Promise<void> {
  if (!detail.value || !colNoteTarget.value) return
  const d = detail.value
  const col = colNoteTarget.value
  const trimmed = colNoteDraft.value.trim()
  if (!trimmed) {
    const existing = findColumnAnnotation(col)
    await clearHumanAnnotation(existing && existing.source !== 'ai_draft' ? existing : undefined, () => {
      if (colNoteTarget.value === col) colNoteDraft.value = ''
    })
    return
  }
  const targetKey =
    d.column_annotation_keys?.[col]?.trim() ||
    annotationKeyColumn(d.server.id, d.database.name, d.object.schema_name, d.object.name, col)
  await saveHumanAnnotation('column', targetKey, trimmed, t('explorer.noteColSaved', { column: col }), (saved) => {
    if (colNoteTarget.value === col) colNoteDraft.value = saved.notes
  })
}

async function handleImportDrafts(): Promise<void> {
  if (!importDraftsRaw.value.trim()) return
  importingDrafts.value = true
  detailError.value = null
  try {
    const saved = await api.importAnnotationDraftsJSON(importDraftsRaw.value)
    importedCount.value = saved.length
    importDraftsRaw.value = ''
    if (detail.value) {
      await selectObject(detail.value.object.id)
    }
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    importingDrafts.value = false
  }
}
</script>

<template>
  <section class="flex flex-col gap-3 lg:h-[calc(100vh-4rem)] lg:min-h-[600px]" @keydown.esc="showImportPanel = false">
    <header class="flex shrink-0 flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('explorer.title') }}</h2>
        <p class="text-xs text-slate-600">
          {{ t('explorer.subtitle') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="import-drafts-toggle"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="showImportPanel = !showImportPanel"
        >
          <FileJson class="h-4 w-4 text-tejon-emerald-dark" />
          {{ t('explorer.importDraftsBtn') }}
        </button>
      </div>
    </header>

    <!-- Unified top segmented mode bar -->
    <div
      role="tablist"
      :aria-label="t('explorer.modeBarAria')"
      class="flex shrink-0 flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-sm"
    >
      <button
        type="button"
        role="tab"
        data-testid="explorer-mode-catalog"
        :aria-selected="explorerMode === 'catalog'"
        class="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="explorerMode === 'catalog' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        @click="explorerMode = 'catalog'"
      >
        <Search class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('explorer.mode.catalog') }}
      </button>
      <button
        type="button"
        role="tab"
        data-testid="explorer-mode-activity"
        :aria-selected="explorerMode === 'activity'"
        class="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="explorerMode === 'activity' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        @click="explorerMode = 'activity'"
      >
        <Activity class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('explorer.mode.activity') }}
      </button>
      <button
        type="button"
        role="tab"
        data-testid="explorer-mode-matcher"
        :aria-selected="explorerMode === 'matcher'"
        class="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="explorerMode === 'matcher' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        @click="explorerMode = 'matcher'"
      >
        <Database class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('explorer.mode.matcher') }}
      </button>
      <button
        type="button"
        role="tab"
        data-testid="explorer-mode-permissions"
        :aria-selected="explorerMode === 'permissions'"
        class="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 font-semibold transition"
        :class="explorerMode === 'permissions' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        @click="explorerMode = 'permissions'"
      >
        <Shield class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('explorer.mode.permissions') }}
      </button>
    </div>

    <div
      v-if="searchError || detailError"
      role="alert"
      data-testid="explorer-error-banner"
      class="flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50 px-4 py-2 text-xs text-red-700"
    >
      <p class="min-w-0 flex-1 break-words">{{ searchError || detailError }}</p>
      <div class="flex shrink-0 items-center gap-2">
        <button
          v-if="staleBookmark"
          type="button"
          data-testid="explorer-remove-stale-bookmark-btn"
          class="rounded border border-red-300 bg-white px-2 py-0.5 text-[11px] font-semibold text-red-800 hover:bg-red-100"
          @click="removeStaleBookmark"
        >
          {{ t('explorer.removeStaleBookmarkBtn') }}
        </button>
        <button
          type="button"
          data-testid="explorer-dismiss-error-btn"
          :aria-label="t('explorer.dismissError')"
          class="rounded p-0.5 text-red-700 hover:bg-red-100 hover:text-red-900"
          @click="dismissErrors"
        >
          <X class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>

    <!-- Mode 1: Catalog & Search -->
    <div
      v-if="explorerMode === 'catalog'"
      class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12 lg:grid-rows-[minmax(0,1fr)]"
    >
      <div class="flex min-w-0 flex-col gap-3 lg:h-full lg:min-h-0 lg:col-span-5 xl:col-span-4 lg:overflow-y-auto lg:pr-1">
        <div class="flex shrink-0 flex-col gap-2 rounded-xl border border-slate-200 bg-white p-3 shadow-sm">
          <div class="flex flex-wrap gap-2">
            <input
              v-model="searchQuery"
              type="text"
              data-testid="explorer-search-input"
              :placeholder="t('explorer.searchPlaceholder')"
              :title="t('explorer.searchPlaceholder')"
              class="min-w-0 flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @keyup.enter="runSearch"
            />
            <button
              type="button"
              data-testid="explorer-search-btn"
              :disabled="searching"
              class="inline-flex shrink-0 items-center gap-1 rounded-lg bg-tejon-navy px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
              @click="runSearch"
            >
              <Search class="h-3.5 w-3.5" />
              {{ searching ? t('common.searching') : t('common.search') }}
            </button>
          </div>
          <div
            role="group"
            :aria-label="t('explorer.searchModeAria')"
            class="flex items-center gap-1 text-[11px]"
          >
            <span class="mr-1 text-slate-500">{{ t('explorer.searchModeLabel') }}:</span>
            <button
              type="button"
              data-testid="explorer-search-mode-contains"
              :aria-pressed="searchMatchMode === 'contains'"
              :title="t('explorer.searchModeContainsHint')"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="
                searchMatchMode === 'contains'
                  ? 'bg-tejon-navy text-white'
                  : 'border border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100'
              "
              @click="setSearchMatchMode('contains')"
            >
              {{ t('explorer.searchModeContains') }}
            </button>
            <button
              type="button"
              data-testid="explorer-search-mode-exact"
              :aria-pressed="searchMatchMode === 'exact'"
              :title="t('explorer.searchModeExactHint')"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="
                searchMatchMode === 'exact'
                  ? 'bg-tejon-navy text-white'
                  : 'border border-slate-200 bg-slate-50 text-slate-600 hover:bg-slate-100'
              "
              @click="setSearchMatchMode('exact')"
            >
              {{ t('explorer.searchModeExact') }}
            </button>
          </div>
        </div>

        <ExplorerSearchResultsCard
          v-if="searchResults !== null"
          :results="searchResults"
          @select-object="selectObject"
          @trace-column="(objId, colName) => openColumnTrace(objId, colName)"
          @open-routine="openRoutine"
          @open-annotation="openAnnotationHit"
          @clear="clearSearch"
        />

        <div
          v-if="bookmarksError"
          data-testid="explorer-bookmarks-error"
          role="alert"
          class="flex items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-[11px] text-red-700"
        >
          <span class="min-w-0 break-words">{{ bookmarksError }}</span>
          <button
            type="button"
            class="shrink-0 font-semibold underline hover:text-red-900"
            @click="loadBookmarks"
          >
            {{ t('common.retry') }}
          </button>
        </div>

        <ExplorerBookmarksPanel
          :bookmarks="bookmarks"
          @select="openBookmark"
          @create-query="createQueryFromBookmark"
          @bookmark-updated="handleBookmarkSaved"
        />
      </div>

      <div class="flex min-w-0 flex-col gap-3 lg:h-full lg:min-h-0 lg:col-span-7 xl:col-span-8 lg:overflow-y-auto lg:pr-1">
        <div v-if="hasRightSelection && !(activePrincipalAccess || activeTargetAccess)" class="flex shrink-0 items-center justify-start">
          <button
            type="button"
            data-testid="explorer-back-to-catalog-btn"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="resetToQuickCatalog"
          >
            <ArrowLeft class="h-3.5 w-3.5" />
            {{ t('explorer.backToCatalogBtn') }}
          </button>
        </div>

        <div
          v-if="detailLoading || detail || routineDetail || selectedAnnotationHit"
          class="space-y-3"
        >
          <ExplorerAnnotationHitCard
            v-if="selectedAnnotationHit"
            :annotation="selectedAnnotationHit"
            :saving="savingNote"
            @validate="validateAnnotation"
          />

          <div v-if="linkedApps.length > 0 && (detail || routineDetail)" data-testid="explorer-linked-apps" class="flex flex-wrap items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50/70 px-3 py-2 text-xs">
            <span class="inline-flex items-center gap-1 font-semibold text-indigo-900">
              <Layers class="h-3.5 w-3.5 text-indigo-600" />
              {{ t('apps.explorerBadgeLabel') }}:
            </span>
            <button
              v-for="appItem in linkedApps"
              :key="appItem.id"
              type="button"
              class="rounded-full border border-indigo-200 bg-white px-2.5 py-0.5 text-[11px] font-semibold text-tejon-navy hover:border-tejon-emerald hover:bg-emerald-50"
              @click="appStore.openApplication(appItem.id)"
            >
              {{ appItem.name }}
            </button>
          </div>

          <div
            v-if="detailLoading"
            class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500"
          >
            {{ t('explorer.loadingObject') }}
          </div>

          <div v-else-if="detail" class="space-y-3">
            <!-- Sub-tabs for Table/View Detail -->
            <div
              role="tablist"
              :aria-label="t('explorer.detailTabsAria')"
              class="flex flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-xs"
            >
              <button
                type="button"
                role="tab"
                data-testid="explorer-detail-tab-columns"
                :aria-selected="detailTab === 'columns'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="detailTab === 'columns' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="detailTab = 'columns'"
              >
                {{ t('explorer.detailTab.columns', { count: detail.columns.length }) }}
              </button>
              <button
                type="button"
                role="tab"
                data-testid="explorer-detail-tab-lineage"
                :aria-selected="detailTab === 'lineage'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="detailTab === 'lineage' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="detailTab = 'lineage'"
              >
                {{ t('explorer.detailTab.lineage') }}
              </button>
              <button
                type="button"
                role="tab"
                data-testid="explorer-detail-tab-routines"
                :aria-selected="detailTab === 'routines'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="detailTab === 'routines' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="detailTab = 'routines'"
              >
                {{ t('explorer.detailTab.routines', { count: routineHits.length }) }}
              </button>
              <button
                type="button"
                role="tab"
                data-testid="explorer-detail-tab-notes"
                :aria-selected="detailTab === 'notes'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="detailTab === 'notes' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="detailTab = 'notes'"
              >
                {{ t('explorer.detailTab.notes', { count: objectAnnotations.length }) }}
              </button>
            </div>

            <ExplorerObjectDetailCard
              v-show="detailTab === 'columns'"
              :detail="detail"
              :qualified-object-name="qualifiedObjectName"
              :bookmark="bookmarkMap.get(`object:${detail.object.id}`) ?? null"
              :existing-groups="bookmarkGroups"
              :dependencies="objectDependencies"
              :servers="serversStore.servers"
              @create-query="createQueryFromObject"
              @open-logbook="openDetailInLogbook"
              @add-to-basket="basket.addObject(detail.object.id, qualifiedObjectName)"
              @trace-column="(colName) => detail && openColumnTrace(detail.object.id, colName, qualifiedObjectName)"
              @bookmark-saved="handleBookmarkSaved"
              @bookmark-deleted="handleBookmarkDeleted"
            />

            <LineageCard
              v-if="detailTab === 'lineage'"
              :object-id="detail.object.id"
              :root-label="qualifiedObjectName"
              :database-id="detail.database.id"
              :database-name="detail.database.name"
              @open-object="selectObject"
              @open-routine="openRoutine"
              @open-cascade-map="(intent) => appStore.openInMapCascade(intent)"
            />

            <ExplorerRoutineHitsCard
              v-show="detailTab === 'routines'"
              :columns="detail.columns"
              :column-filter="columnFilter"
              :routine-hits="routineHits"
              @filter-column="filterRoutinesByColumn"
              @open-routine="openRoutine"
            />

            <ExplorerNotesCard
              v-show="detailTab === 'notes'"
              v-model:obj-note-draft="objNoteDraft"
              v-model:col-note-target="colNoteTarget"
              v-model:col-note-draft="colNoteDraft"
              :qualified-object-name="qualifiedObjectName"
              :object-annotations="objectAnnotations"
              :columns="detail.columns"
              :saving-note="savingNote"
              :note-status="noteStatus"
              @validate="validateAnnotation"
              @save-object="saveObjectNote"
              @save-column="saveColumnNote"
            />
          </div>

          <div v-if="routineDetail" class="space-y-3">
            <div
              role="tablist"
              class="flex flex-wrap items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs shadow-xs"
            >
              <button
                type="button"
                role="tab"
                data-testid="explorer-routine-tab-source"
                :aria-selected="routineTab === 'source'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="routineTab === 'source' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="routineTab = 'source'"
              >
                {{ t('explorer.routineTab.source') }}
              </button>
              <button
                type="button"
                role="tab"
                data-testid="explorer-routine-tab-lineage"
                :aria-selected="routineTab === 'lineage'"
                class="flex-1 rounded-lg px-2.5 py-1.5 font-semibold transition"
                :class="routineTab === 'lineage' ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
                @click="routineTab = 'lineage'"
              >
                {{ t('explorer.routineTab.lineage') }}
              </button>
            </div>

            <RoutineSourceCard
              v-show="routineTab === 'source'"
              :routine="routineDetail"
              :server-id="routineContext.serverId"
              :database-id="routineContext.databaseId"
              :database-name="routineContext.databaseName"
              :bookmark="bookmarkMap.get(`routine:${routineDetail.id}`) ?? null"
              :existing-groups="bookmarkGroups"
              @add-to-basket="(id, label) => basket.addRoutine(id, label)"
              @bookmark-saved="handleBookmarkSaved"
              @bookmark-deleted="handleBookmarkDeleted"
              @create-query="createQueryFromRoutine"
              @open-logbook="routineDetail && openRoutineInLogbook(routineDetail)"
            />
            <LineageCard
              v-if="routineTab === 'lineage'"
              :routine-id="routineDetail.id"
              :root-label="routineDetail.schema_name ? `${routineDetail.schema_name}.${routineDetail.name}` : routineDetail.name"
              :database-id="routineContext.databaseId || routineDetail.database_id"
              :database-name="routineContext.databaseName"
              @open-object="selectObject"
              @open-routine="openRoutine"
              @open-cascade-map="(intent) => appStore.openInMapCascade(intent)"
            />
          </div>
        </div>

        <!-- KeepAlive: coming back from a detail must not reset the chosen server, database and filters. -->
        <KeepAlive>
          <ExplorerQuickCatalogCard
            v-if="!(detailLoading || detail || routineDetail || selectedAnnotationHit)"
            :bookmarks="bookmarks"
            :asset-app-links="assetAppLinks"
            :focus-request="quickCatalogFocus"
            @select-object="selectObject"
            @open-routine="handleQuickOpenRoutine"
          />
        </KeepAlive>
      </div>
    </div>

    <!-- Mode 2: Server Activity & Last-Use (DML/DDL) -->
    <div v-else-if="explorerMode === 'activity'" class="min-h-0 flex-1 overflow-y-auto pr-1">
      <ServerActivityCard :embedded="true" />
    </div>

    <!-- Mode 4: Dual Permission Lens -->
    <div
      v-else-if="explorerMode === 'permissions'"
      class="grid min-h-0 flex-1 grid-cols-1 gap-4 lg:grid-cols-12 lg:grid-rows-[minmax(0,1fr)]"
    >
      <div class="flex min-w-0 flex-col gap-3 lg:h-full lg:min-h-0 lg:col-span-5 xl:col-span-4 lg:overflow-y-auto lg:pr-1">
        <PermissionLensPanel
          :default-server-id="targetServerId"
          :default-db-name="targetDbName"
          :default-object-name="targetObjectName"
          @principal-access="handlePrincipalAccess"
          @target-access="handleTargetAccess"
        />
        <div class="rounded-xl border border-slate-200 bg-slate-50/80 p-3 text-xs text-slate-600">
          <p>{{ t('explorer.permissionsFullModuleHint') }}</p>
          <button
            type="button"
            data-testid="explorer-open-access-module-btn"
            class="mt-2 inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
            @click="appStore.setActiveTab('access')"
          >
            <Shield class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            {{ t('explorer.openFullAccessBtn') }}
          </button>
        </div>
      </div>

      <div class="flex min-w-0 flex-col gap-3 lg:h-full lg:min-h-0 lg:col-span-7 xl:col-span-8 lg:overflow-y-auto lg:pr-1">
        <ExplorerPermissionResultsCard
          v-if="activePrincipalAccess || activeTargetAccess"
          :principal-access="activePrincipalAccess"
          :target-access="activeTargetAccess"
          :server-name="permissionServerName"
          :engine="permissionServerEngine"
          @close="clearPermissionResults"
        />
        <div
          v-else
          data-testid="explorer-permissions-empty"
          class="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-xs text-slate-500"
        >
          {{ t('explorer.permissionsEmptyHint') }}
        </div>
      </div>
    </div>

    <!-- Mode 3: Identify DB from Source Code (kept mounted with v-show so opening a match preserves pasted input) -->
    <div v-show="explorerMode === 'matcher'" class="min-h-0 flex-1 overflow-y-auto pr-1">
      <DatabaseMatcherPanel
        :servers="serversStore.servers"
        @select-object="selectObject"
        @open-routine="openRoutine"
      />
    </div>

    <!-- Lightweight modal for JSON AI draft imports -->
    <div
      v-if="showImportPanel"
      data-testid="import-drafts-modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="import-drafts-modal-title"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      @click.self="!importingDrafts && (showImportPanel = false)"
    >
      <div ref="importDialogRef" tabindex="-1" class="w-full max-w-2xl rounded-2xl border border-slate-200 bg-white p-4 shadow-xl">
        <div class="mb-3 flex items-center justify-between gap-2">
          <h3 id="import-drafts-modal-title" class="flex items-center gap-2 text-sm font-bold text-tejon-navy">
            <FileJson class="h-4 w-4 text-tejon-emerald-dark" />
            {{ t('explorer.importDraftsBtn') }}
          </h3>
          <button
            type="button"
            data-testid="import-drafts-close-btn"
            :aria-label="t('common.close')"
            class="rounded-lg p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-800"
            @click="showImportPanel = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <ExplorerImportDraftsPanel
          v-model="importDraftsRaw"
          :importing-drafts="importingDrafts"
          :imported-count="importedCount"
          @apply="handleImportDrafts"
        />
      </div>
    </div>

    <ExplorerColumnTraceModal
      :open="columnTraceOpen"
      :column-name="columnTraceTarget?.columnName ?? ''"
      :qualified-table-name="columnTraceTarget?.qualifiedTableName ?? ''"
      :loading="columnTraceLoading"
      :error="columnTraceError"
      :report="columnTraceReport"
      @close="closeColumnTrace"
      @retry="retryColumnTrace"
      @open-object="handleTraceOpenObject"
      @open-routine="handleTraceOpenRoutine"
    />
  </section>
</template>
