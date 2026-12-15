<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import { ArrowLeft, Database, FileJson, Search } from 'lucide-vue-next'
import DatabaseMatcherPanel from '../components/DatabaseMatcherPanel.vue'
import ExplorerAnnotationHitCard from '../components/ExplorerAnnotationHitCard.vue'
import ExplorerBookmarksPanel from '../components/ExplorerBookmarksPanel.vue'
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
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  annotationKeyColumn,
  annotationKeyObject,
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
  type CatalogBookmarkRecord,
  type CatalogDependencyRecord,
  type ObjectDetail,
  type PrincipalAccessView,
  type RoutineHit,
  type RoutineRecord,
  type SearchResults,
  type TargetAccessView,
} from '../types/api'

const appStore = useAppStore()
const basket = useContextBasketStore()
const serversStore = useServersStore()
const { t } = useI18n()

const isViewActive = ref(true)
let loadedCatalogVersion = 0

const searchQuery = ref('')
const searching = ref(false)
const searchResults = ref<SearchResults | null>(null)
const searchError = ref<string | null>(null)

const detail = ref<ObjectDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref<string | null>(null)

const columnFilter = ref('')
const routineHits = ref<RoutineHit[]>([])
const routineDetail = ref<RoutineRecord | null>(null)
const selectedAnnotationHit = ref<AnnotationRecord | null>(null)
const objectDependencies = ref<CatalogDependencyRecord[]>([])

const activePrincipalAccess = ref<PrincipalAccessView | null>(null)
const activeTargetAccess = ref<TargetAccessView | null>(null)

const objNoteDraft = ref('')
const colNoteTarget = ref('')
const colNoteDraft = ref('')
const savingNote = ref(false)
const noteStatus = ref<string | null>(null)

const showImportPanel = ref(false)
const showMatcherPanel = ref(false)
const importDraftsRaw = ref('')
const importingDrafts = ref(false)
const importedCount = ref<number | null>(null)

const targetServerId = ref('')
const targetDbName = ref('')
const targetObjectName = ref('')

const qualifiedObjectName = ref('')
const bookmarks = ref<CatalogBookmarkRecord[]>([])
const routineContext = ref({ serverId: '', databaseId: '', databaseName: '' })

const bookmarkMap = computed(() => {
  const m = new Map<string, CatalogBookmarkRecord>()
  for (const b of bookmarks.value) m.set(`${b.target_kind}:${b.target_id}`, b)
  return m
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
}

function handleTargetAccess(res: TargetAccessView): void {
  activePrincipalAccess.value = null
  activeTargetAccess.value = res
}

function resetToQuickCatalog(): void {
  detail.value = null
  routineHits.value = []
  routineDetail.value = null
  selectedAnnotationHit.value = null
  objectDependencies.value = []
  detailError.value = null
  clearPermissionResults()
}

function clearSearch(): void {
  searchQuery.value = ''
  searchResults.value = null
  searchError.value = null
}

async function loadBookmarks(): Promise<void> {
  const client = getApi()
  if (typeof client.listCatalogBookmarks !== 'function') return
  try {
    bookmarks.value = (await client.listCatalogBookmarks('', '', '', false, '')) ?? []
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
  applyPendingExplorerTarget()
})

onActivated(() => {
  isViewActive.value = true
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

watch(
  () => serversStore.catalogVersion,
  (ver) => {
    if (isViewActive.value && ver !== loadedCatalogVersion) {
      loadedCatalogVersion = ver
      refreshExplorerData()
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
  try {
    const res = await api.searchCatalog(searchQuery.value.trim())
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
  }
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
    }
    const hits = await api.findReferencingRoutines(objDetail.database.id, qName, '')
    if (seq !== detailSeq || hitsSeq !== routineHitsSeq) return
    routineHits.value = hits

    const depsFn = getApi().listCatalogDependencies
    if (typeof depsFn === 'function') {
      const objKey =
        objDetail.annotation_key?.trim() ||
        annotationKeyObject(objDetail.server.id, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name)
      try {
        const deps = (await depsFn(objKey)) ?? []
        if (seq === detailSeq) {
          objectDependencies.value = deps.filter((d) => d.source_kind.toLowerCase() === 'object')
        }
      } catch {
        if (seq === detailSeq) objectDependencies.value = []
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
      if (hit) await selectObject(hit.id)
    } else if (kind === 'column') {
      const colTerm = parsed.columnName
      const tblTerm = parsed.objectOrRoutine
      if (!colTerm || !tblTerm) return
      const res = await api.searchCatalog(tblTerm)
      const hit = res.objects.find((o) => matchesParsedTarget(o, parsed))
      if (hit) {
        await selectObject(hit.id)
        colNoteTarget.value = colTerm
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
  detailError.value = null
  if (!detail.value || (ctx?.databaseId && detail.value.database.id !== ctx.databaseId)) {
    detail.value = null
    routineHits.value = []
  }
  try {
    const rt = await api.getRoutineDetail(routineId)
    if (seq !== routineSeq) return
    routineDetail.value = rt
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
  if (rec.target_kind === 'routine') {
    detail.value = null
    routineHits.value = []
    await openRoutine(rec.target_id, { serverId: rec.server_id, databaseId: rec.database_id })
    return
  }
  await selectObject(rec.target_id)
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
  savingNote.value = true
  detailError.value = null
  try {
    const saved = await api.upsertAnnotation({ target_kind: targetKind, target_key: targetKey, notes, source: 'human' })
    replaceOrAppendAnnotation(saved)
    onSaved?.(saved)
    noteStatus.value = successMsg
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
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
  if (!detail.value || !objNoteDraft.value.trim()) return
  const d = detail.value
  const targetKey =
    d.annotation_key?.trim() || annotationKeyObject(d.server.id, d.database.name, d.object.schema_name, d.object.name)
  await saveHumanAnnotation('object', targetKey, objNoteDraft.value.trim(), t('explorer.noteObjSaved'))
}

async function saveColumnNote(): Promise<void> {
  if (!detail.value || !colNoteTarget.value || !colNoteDraft.value.trim()) return
  const d = detail.value
  const col = colNoteTarget.value
  const targetKey =
    d.column_annotation_keys?.[col]?.trim() ||
    annotationKeyColumn(d.server.id, d.database.name, d.object.schema_name, d.object.name, col)
  await saveHumanAnnotation('column', targetKey, colNoteDraft.value.trim(), t('explorer.noteColSaved', { column: col }), (saved) => {
    colNoteDraft.value = saved.notes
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
  <section class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('explorer.title') }}</h2>
        <p class="text-sm text-slate-600">
          {{ t('explorer.subtitle') }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="explorer-db-matcher-toggle"
          class="inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold transition-colors"
          :class="
            showMatcherPanel
              ? 'border-tejon-emerald bg-emerald-50 text-tejon-emerald-dark'
              : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
          "
          @click="showMatcherPanel = !showMatcherPanel"
        >
          <Database class="h-4 w-4 text-tejon-emerald-dark" />
          {{ t('matcher.toggleBtn') }}
        </button>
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

    <DatabaseMatcherPanel
      v-if="showMatcherPanel"
      :servers="serversStore.servers"
      @select-object="selectObject"
      @open-routine="openRoutine"
    />

    <ExplorerImportDraftsPanel
      v-if="showImportPanel"
      v-model="importDraftsRaw"
      :importing-drafts="importingDrafts"
      :imported-count="importedCount"
      @apply="handleImportDrafts"
    />

    <div class="flex flex-wrap gap-2 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
      <input
        v-model="searchQuery"
        type="text"
        data-testid="explorer-search-input"
        :placeholder="t('explorer.searchPlaceholder')"
        class="min-w-[260px] flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
        @keyup.enter="runSearch"
      />
      <button
        type="button"
        data-testid="explorer-search-btn"
        :disabled="searching"
        class="inline-flex items-center gap-2 rounded-lg bg-tejon-navy px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
        @click="runSearch"
      >
        <Search class="h-4 w-4" />
        {{ searching ? t('common.searching') : t('common.search') }}
      </button>
    </div>

    <p v-if="searchError || detailError" role="alert" class="rounded-lg bg-red-50 px-4 py-2 text-xs text-red-700">
      {{ searchError || detailError }}
    </p>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
      <div class="min-w-0 space-y-4 lg:col-span-5 xl:col-span-4">
        <ExplorerSearchResultsCard
          v-if="searchResults !== null"
          :results="searchResults"
          @select-object="selectObject"
          @open-routine="openRoutine"
          @open-annotation="openAnnotationHit"
          @clear="clearSearch"
        />

        <PermissionLensPanel
          :default-server-id="targetServerId"
          :default-db-name="targetDbName"
          :default-object-name="targetObjectName"
          @principal-access="handlePrincipalAccess"
          @target-access="handleTargetAccess"
        />

        <ExplorerBookmarksPanel
          :bookmarks="bookmarks"
          @select="openBookmark"
          @create-query="createQueryFromBookmark"
        />
      </div>

      <div class="min-w-0 space-y-4 lg:col-span-7 xl:col-span-8">
        <div v-if="hasRightSelection" class="flex items-center justify-start">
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

        <ExplorerPermissionResultsCard
          v-if="activePrincipalAccess || activeTargetAccess"
          :principal-access="activePrincipalAccess"
          :target-access="activeTargetAccess"
          :server-name="permissionServerName"
          @close="clearPermissionResults"
        />

        <div
          v-else-if="detailLoading || detail || routineDetail || selectedAnnotationHit"
          class="space-y-4"
        >
          <ExplorerAnnotationHitCard
            v-if="selectedAnnotationHit"
            :annotation="selectedAnnotationHit"
            :saving="savingNote"
            @validate="validateAnnotation"
          />

          <div
            v-if="detailLoading"
            class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500"
          >
            {{ t('explorer.loadingObject') }}
          </div>

          <div v-else-if="detail" class="space-y-4">
            <ExplorerObjectDetailCard
              :detail="detail"
              :qualified-object-name="qualifiedObjectName"
              :bookmark="bookmarkMap.get(`object:${detail.object.id}`) ?? null"
              :dependencies="objectDependencies"
              :servers="serversStore.servers"
              @create-query="createQueryFromObject"
              @open-logbook="openDetailInLogbook"
              @add-to-basket="basket.addObject(detail.object.id, qualifiedObjectName)"
              @bookmark-saved="handleBookmarkSaved"
              @bookmark-deleted="handleBookmarkDeleted"
            />

            <LineageCard
              :object-id="detail.object.id"
              :root-label="qualifiedObjectName"
              :database-id="detail.database.id"
              :database-name="detail.database.name"
              @open-object="selectObject"
              @open-routine="openRoutine"
              @open-cascade-map="(intent) => appStore.openInMapCascade(intent)"
            />

            <ExplorerRoutineHitsCard
              :columns="detail.columns"
              :column-filter="columnFilter"
              :routine-hits="routineHits"
              @filter-column="filterRoutinesByColumn"
              @open-routine="openRoutine"
            />

            <ExplorerNotesCard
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

          <RoutineSourceCard
            v-if="routineDetail"
            :routine="routineDetail"
            :server-id="routineContext.serverId"
            :database-id="routineContext.databaseId"
            :database-name="routineContext.databaseName"
            :bookmark="bookmarkMap.get(`routine:${routineDetail.id}`) ?? null"
            @add-to-basket="(id, label) => basket.addRoutine(id, label)"
            @bookmark-saved="handleBookmarkSaved"
            @bookmark-deleted="handleBookmarkDeleted"
            @create-query="createQueryFromRoutine"
            @open-logbook="routineDetail && openRoutineInLogbook(routineDetail)"
          />
          <LineageCard
            v-if="routineDetail"
            :routine-id="routineDetail.id"
            :root-label="routineDetail.schema_name ? `${routineDetail.schema_name}.${routineDetail.name}` : routineDetail.name"
            :database-id="routineContext.databaseId || routineDetail.database_id"
            :database-name="routineContext.databaseName"
            @open-object="selectObject"
            @open-routine="openRoutine"
            @open-cascade-map="(intent) => appStore.openInMapCascade(intent)"
          />
        </div>

        <!-- KeepAlive: coming back from a detail must not reset the chosen server, database and filters. -->
        <KeepAlive>
          <ExplorerQuickCatalogCard
            v-if="!hasRightSelection"
            :bookmarks="bookmarks"
            @select-object="selectObject"
            @open-routine="handleQuickOpenRoutine"
          />
        </KeepAlive>
        <ServerActivityCard v-if="!hasRightSelection" class="mt-4" />
      </div>
    </div>
  </section>
</template>
