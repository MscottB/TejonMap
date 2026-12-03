<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, ref, watch } from 'vue'
import {
  BookOpen,
  CheckCircle2,
  Database,
  FileJson,
  Search,
  Sparkles,
} from 'lucide-vue-next'
import CatalogBookmarkControl from '../components/CatalogBookmarkControl.vue'
import ExplorerBookmarksPanel from '../components/ExplorerBookmarksPanel.vue'
import ExplorerImportDraftsPanel from '../components/ExplorerImportDraftsPanel.vue'
import ExplorerNotesCard from '../components/ExplorerNotesCard.vue'
import ExplorerRoutineHitsCard from '../components/ExplorerRoutineHitsCard.vue'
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
  parseAnnotationKey,
} from '../utils/annotations'
import {
  api,
  getApi,
  type AnnotationRecord,
  type CatalogBookmarkRecord,
  type ObjectDetail,
  type RoutineHit,
  type RoutineRecord,
  type SearchResults,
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

const objNoteDraft = ref('')
const colNoteTarget = ref('')
const colNoteDraft = ref('')
const savingNote = ref(false)
const noteStatus = ref<string | null>(null)

const showImportPanel = ref(false)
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

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  void loadBookmarks()
})

onActivated(() => {
  isViewActive.value = true
  if (serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    refreshExplorerData()
  }
})

onDeactivated(() => {
  isViewActive.value = false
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

  detailLoading.value = true
  detailError.value = null
  noteStatus.value = null
  if (!preserveSameObject) {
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

    const hits = await api.findReferencingRoutines(objDetail.database.id, qName, '')
    if (seq !== detailSeq || hitsSeq !== routineHitsSeq) return
    routineHits.value = hits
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
      const hit = res.objects.find((o) => {
        if (o.server_id !== parsed.serverId) return false
        if (o.database_name.toLowerCase() !== parsed.databaseName.toLowerCase()) return false
        if (o.name.toLowerCase() !== objTerm.toLowerCase()) return false
        if (parsed.schemaName && o.schema_name.toLowerCase() !== parsed.schemaName.toLowerCase()) {
          return false
        }
        return true
      })
      if (hit) await selectObject(hit.id)
    } else if (kind === 'column') {
      const colTerm = parsed.columnName
      const tblTerm = parsed.objectOrRoutine
      if (!colTerm || !tblTerm) return
      const res = await api.searchCatalog(tblTerm)
      const hit = res.objects.find((o) => {
        if (o.server_id !== parsed.serverId) return false
        if (o.database_name.toLowerCase() !== parsed.databaseName.toLowerCase()) return false
        if (o.name.toLowerCase() !== tblTerm.toLowerCase()) return false
        if (parsed.schemaName && o.schema_name.toLowerCase() !== parsed.schemaName.toLowerCase()) {
          return false
        }
        return true
      })
      if (hit) {
        await selectObject(hit.id)
        colNoteTarget.value = colTerm
      }
    } else if (kind === 'routine') {
      const rtTerm = parsed.objectOrRoutine
      if (!rtTerm) return
      const res = await api.searchCatalog(rtTerm)
      const hit = res.routines.find((r) => {
        if (r.server_id !== parsed.serverId) return false
        if (r.database_name.toLowerCase() !== parsed.databaseName.toLowerCase()) return false
        if (r.name.toLowerCase() !== rtTerm.toLowerCase()) return false
        if (parsed.schemaName && r.schema_name.toLowerCase() !== parsed.schemaName.toLowerCase()) {
          return false
        }
        return true
      })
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
  detailError.value = null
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

async function openBookmark(rec: CatalogBookmarkRecord): Promise<void> {
  if (rec.target_kind === 'routine') {
    await openRoutine(rec.target_id, { serverId: rec.server_id, databaseId: rec.database_id })
    return
  }
  await selectObject(rec.target_id)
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
  const exists = detail.value.annotations.some(
    (a) =>
      a.id === saved.id ||
      (a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
        a.target_key.toLowerCase() === saved.target_key.toLowerCase())
  )
  detail.value = {
    ...detail.value,
    annotations: exists
      ? detail.value.annotations.map((a) =>
          a.id === saved.id ||
          (a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
            a.target_key.toLowerCase() === saved.target_key.toLowerCase())
            ? saved
            : a
        )
      : [...detail.value.annotations, saved],
  }
}

async function validateAnnotation(ann: AnnotationRecord): Promise<void> {
  savingNote.value = true
  detailError.value = null
  try {
    const saved = await api.upsertAnnotation({
      target_kind: ann.target_kind,
      target_key: ann.target_key,
      notes: ann.notes,
      source: 'human',
    })
    replaceOrAppendAnnotation(saved)
    if (selectedAnnotationHit.value?.id === ann.id) {
      selectedAnnotationHit.value = saved
    }
    noteStatus.value = t('explorer.noteValidated')
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingNote.value = false
  }
}

async function saveObjectNote(): Promise<void> {
  if (!detail.value || !objNoteDraft.value.trim()) return
  savingNote.value = true
  detailError.value = null
  try {
    const targetKey =
      detail.value.annotation_key?.trim() ||
      annotationKeyObject(
        detail.value.server.id,
        detail.value.database.name,
        detail.value.object.schema_name,
        detail.value.object.name
      )
    const saved = await api.upsertAnnotation({
      target_kind: 'object',
      target_key: targetKey,
      notes: objNoteDraft.value.trim(),
      source: 'human',
    })
    replaceOrAppendAnnotation(saved)
    noteStatus.value = t('explorer.noteObjSaved')
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingNote.value = false
  }
}

async function saveColumnNote(): Promise<void> {
  if (!detail.value || !colNoteTarget.value || !colNoteDraft.value.trim()) return
  savingNote.value = true
  detailError.value = null
  try {
    const targetKey =
      detail.value.column_annotation_keys?.[colNoteTarget.value]?.trim() ||
      annotationKeyColumn(
        detail.value.server.id,
        detail.value.database.name,
        detail.value.object.schema_name,
        detail.value.object.name,
        colNoteTarget.value
      )
    const saved = await api.upsertAnnotation({
      target_kind: 'column',
      target_key: targetKey,
      notes: colNoteDraft.value.trim(),
      source: 'human',
    })
    replaceOrAppendAnnotation(saved)
    colNoteDraft.value = saved.notes
    noteStatus.value = t('explorer.noteColSaved', { column: colNoteTarget.value })
  } catch (err) {
    detailError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingNote.value = false
  }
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
      <button
        type="button"
        data-testid="import-drafts-toggle"
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
        @click="showImportPanel = !showImportPanel"
      >
        <FileJson class="h-4 w-4 text-tejon-emerald-dark" />
        {{ t('explorer.importDraftsBtn') }}
      </button>
    </header>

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
      <div class="space-y-4 lg:col-span-4">
        <ExplorerSearchResultsCard
          :results="searchResults"
          @select-object="selectObject"
          @open-routine="openRoutine"
          @open-annotation="openAnnotationHit"
        />

        <PermissionLensPanel
          :default-server-id="targetServerId"
          :default-db-name="targetDbName"
          :default-object-name="targetObjectName"
        />

        <ExplorerBookmarksPanel
          :bookmarks="bookmarks"
          @select="openBookmark"
          @create-query="createQueryFromBookmark"
        />
      </div>

      <div class="space-y-4 lg:col-span-8">
        <div
          v-if="selectedAnnotationHit"
          data-testid="selected-annotation-hit-card"
          class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
        >
          <div class="space-y-1">
            <div class="flex items-center gap-2">
              <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-semibold uppercase text-slate-700">
                {{ selectedAnnotationHit.target_kind }}
              </span>
              <span class="font-mono font-bold text-tejon-navy">{{ selectedAnnotationHit.target_key }}</span>
              <span
                v-if="selectedAnnotationHit.source === 'ai_draft'"
                class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
              >
                {{ t('explorer.aiDraftBadge') }}
              </span>
            </div>
            <p class="text-slate-700">{{ selectedAnnotationHit.notes }}</p>
          </div>
          <button
            v-if="selectedAnnotationHit.source === 'ai_draft'"
            type="button"
            :disabled="savingNote"
            class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E]"
            @click="validateAnnotation(selectedAnnotationHit)"
          >
            <CheckCircle2 class="h-3.5 w-3.5" />
            {{ t('explorer.validateBtn') }}
          </button>
        </div>

        <div
          v-if="detailLoading"
          class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500"
        >
          {{ t('explorer.loadingObject') }}
        </div>

        <div v-else-if="detail" class="space-y-4">
          <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
            <div class="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div class="flex items-center gap-2 text-xs text-slate-500">
                  <Database class="h-3.5 w-3.5" />
                  <span>{{ detail.server.name }} / {{ detail.database.name }}</span>
                  <span>· {{ t('explorer.rowsEstimate', { count: detail.object.row_estimate }) }}</span>
                </div>
                <h3 class="mt-1 text-lg font-bold text-tejon-navy">{{ qualifiedObjectName }}</h3>
                <p v-if="detail.object.description" class="mt-1 text-sm text-slate-700">
                  {{ detail.object.description }}
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  data-testid="explorer-open-logbook-btn"
                  class="inline-flex items-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
                  @click="
                    appStore.openInLogbook({
                      kind: 'object',
                      serverId: detail.server.id,
                      databaseId: detail.database.id,
                      objectId: detail.object.id,
                    })
                  "
                >
                  <BookOpen class="h-3.5 w-3.5" />
                  {{ t('explorer.openInLogbookBtn') }}
                </button>
                <button
                  type="button"
                  data-testid="explorer-add-basket-btn"
                  class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
                  @click="basket.addObject(detail.object.id, qualifiedObjectName)"
                >
                  <Sparkles class="h-3.5 w-3.5" />
                  {{ t('explorer.addToBasket') }}
                </button>
              </div>
            </div>

            <CatalogBookmarkControl
              class="mt-3"
              target-kind="object"
              :target-id="detail.object.id"
              :server-id="detail.server.id"
              :database-id="detail.database.id"
              :label="qualifiedObjectName"
              :bookmark="bookmarkMap.get(`object:${detail.object.id}`) ?? null"
              @saved="handleBookmarkSaved"
              @deleted="handleBookmarkDeleted"
            />

            <div class="mt-4 overflow-x-auto">
              <table class="w-full border-collapse text-left text-xs">
                <thead>
                  <tr class="border-b border-slate-200 text-[11px] uppercase text-slate-500">
                    <th class="py-2 pr-3">{{ t('explorer.colHeader') }}</th>
                    <th class="py-2 pr-3">{{ t('explorer.typeHeader') }}</th>
                    <th class="py-2 pr-3">{{ t('explorer.rulesHeader') }}</th>
                    <th class="py-2">{{ t('explorer.nativeDescHeader') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="col in detail.columns"
                    :key="col.id"
                    class="border-b border-slate-100 align-top"
                  >
                    <td class="py-2 pr-3 font-mono font-semibold text-tejon-navy">
                      <span v-if="col.is_pk" class="mr-1 rounded bg-amber-100 px-1 text-[10px] text-amber-800">PK</span>
                      {{ col.name }}
                    </td>
                    <td class="py-2 pr-3 font-mono text-slate-600">
                      {{ col.data_type }}
                      <span class="text-[10px] text-slate-400">{{ col.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
                    </td>
                    <td class="py-2 pr-3 text-slate-700">
                      <span v-if="col.check_or_enum_values" class="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-[11px] text-indigo-800">
                        {{ col.check_or_enum_values }}
                      </span>
                      <span v-if="col.default_expr" class="ml-1 text-[11px] text-slate-500">
                        DEFAULT {{ col.default_expr }}
                      </span>
                    </td>
                    <td class="py-2 text-slate-700">{{ col.description || '—' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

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
        />
      </div>
    </div>
  </section>
</template>
