<script setup lang="ts">
import { BookOpen, CheckCircle2, FileCode2, KeyRound, Save, Trash2 } from 'lucide-vue-next'
import { computed, onActivated, onDeactivated, onMounted, reactive, ref, watch } from 'vue'
import CatalogBookmarkControl from '../components/CatalogBookmarkControl.vue'
import CatalogColumnMetaList from '../components/CatalogColumnMetaList.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import LogbookAskAIPanel from '../components/LogbookAskAIPanel.vue'
import LogbookDependenciesPanel from '../components/LogbookDependenciesPanel.vue'
import LogbookTreePanel from '../components/LogbookTreePanel.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import {
  api,
  getApi,
  type AnnotationRecord,
  type CatalogBookmarkRecord,
  type CatalogDependencyRecord,
  type ColumnRecord,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type ServerView,
} from '../types/api'
import {
  buildColumnNode,
  buildDatabaseNode,
  buildObjectNode,
  buildRoutineNode,
  buildServerNode,
  formatDependencyTargetLabel,
  type LogbookNodeSelection,
} from '../utils/logbook'

const appStore = useAppStore()
const serversStore = useServersStore()
const { t } = useI18n()

const isViewActive = ref(true)
let loadedCatalogVersion = 0
let loadSeq = 0

const servers = ref<ServerView[]>([])
const databasesByServer = reactive<Record<string, DatabaseRecord[]>>({})
const catalogByDb = reactive<Record<string, DatabaseCatalogView>>({})
const columnsByObj = reactive<Record<string, ColumnRecord[]>>({})
const annotations = ref<AnnotationRecord[]>([])
const dependencies = ref<CatalogDependencyRecord[]>([])
const bookmarks = ref<CatalogBookmarkRecord[]>([])

const expandedServers = reactive<Record<string, boolean>>({})
const expandedDbs = reactive<Record<string, boolean>>({})
const expandedObjs = reactive<Record<string, boolean>>({})
const loadingDbs = reactive<Record<string, boolean>>({})
const loadingObjs = reactive<Record<string, boolean>>({})

const loading = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)

const selectedNode = ref<LogbookNodeSelection | null>(null)
const descDraft = ref('')
const savedDescText = ref('')
const savingDesc = ref(false)
const savingDep = ref(false)
const deleteDepTarget = ref<CatalogDependencyRecord | null>(null)
const deletingDep = ref(false)

const selectedCompoundKey = computed(() =>
  selectedNode.value ? `${selectedNode.value.kind}|${selectedNode.value.canonicalKey}` : ''
)

const nodeDrafts = computed(() => {
  const cur = selectedNode.value
  if (!cur) return []
  return annotations.value.filter(
    (a) =>
      a.source === 'ai_draft' &&
      a.target_kind.toLowerCase() === cur.kind.toLowerCase() &&
      a.target_key.toLowerCase() === cur.canonicalKey.toLowerCase()
  )
})

const selectedBookmarkTarget = computed(() => {
  const cur = selectedNode.value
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
    bookmarks.value.find(
      (b) =>
        b.target_kind.toLowerCase() === target.targetKind.toLowerCase() &&
        b.target_id.toLowerCase() === target.targetId.toLowerCase()
    ) ?? null
  )
})

function handleBookmarkSaved(rec: CatalogBookmarkRecord): void {
  bookmarks.value = [
    rec,
    ...bookmarks.value.filter(
      (b) =>
        !(
          b.target_kind.toLowerCase() === rec.target_kind.toLowerCase() &&
          b.target_id.toLowerCase() === rec.target_id.toLowerCase()
        )
    ),
  ]
}

function handleBookmarkDeleted(targetKind: string, targetId: string): void {
  bookmarks.value = bookmarks.value.filter(
    (b) =>
      !(
        b.target_kind.toLowerCase() === targetKind.toLowerCase() &&
        b.target_id.toLowerCase() === targetId.toLowerCase()
      )
  )
}

function findBestNoteText(kind: string, canonicalKey: string): string {
  const matches = annotations.value.filter(
    (a) =>
      a.target_kind.toLowerCase() === kind.toLowerCase() &&
      a.target_key.toLowerCase() === canonicalKey.toLowerCase()
  )
  const human = matches.find((a) => a.source !== 'ai_draft')
  return (human ?? matches[0])?.notes ?? ''
}

function selectNode(node: LogbookNodeSelection, preserveUnsaved = false): void {
  const sameKey =
    preserveUnsaved &&
    selectedNode.value &&
    selectedNode.value.kind === node.kind &&
    selectedNode.value.canonicalKey.toLowerCase() === node.canonicalKey.toLowerCase()

  const hadUnsaved = sameKey && descDraft.value !== savedDescText.value
  const freshSaved = findBestNoteText(node.kind, node.canonicalKey)

  selectedNode.value = node
  savedDescText.value = freshSaved
  if (!hadUnsaved) {
    descDraft.value = freshSaved
  }
  if (!preserveUnsaved) {
    notice.value = null
  }
}

async function ensureServerDatabasesLoaded(serverId: string): Promise<void> {
  if (!serverId) return
  try {
    const dbs = (await api.listServerDatabases(serverId)) ?? []
    databasesByServer[serverId] = dbs
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function ensureDatabaseCatalogLoaded(dbId: string): Promise<void> {
  if (!dbId) return
  loadingDbs[dbId] = true
  try {
    const cat = await api.listDatabaseCatalog(dbId)
    catalogByDb[dbId] = cat
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingDbs[dbId] = false
  }
}

async function ensureObjectDetailLoaded(objectId: string): Promise<void> {
  if (!objectId) return
  loadingObjs[objectId] = true
  try {
    const detail = await api.getObjectDetail(objectId)
    columnsByObj[objectId] = detail.columns ?? []
    if (selectedNode.value?.kind === 'object' && selectedNode.value.objectId === objectId) {
      selectedNode.value = { ...selectedNode.value, foreignKeys: detail.foreign_keys ?? [] }
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingObjs[objectId] = false
  }
}

async function toggleServer(serverId: string): Promise<void> {
  const next = !expandedServers[serverId]
  expandedServers[serverId] = next
  if (next && !databasesByServer[serverId]) {
    await ensureServerDatabasesLoaded(serverId)
  }
}

async function toggleDb(dbId: string): Promise<void> {
  const next = !expandedDbs[dbId]
  expandedDbs[dbId] = next
  if (next && !catalogByDb[dbId]) {
    await ensureDatabaseCatalogLoaded(dbId)
  }
}

async function toggleObject(objectId: string): Promise<void> {
  const next = !expandedObjs[objectId]
  expandedObjs[objectId] = next
  if (next && !columnsByObj[objectId]) {
    await ensureObjectDetailLoaded(objectId)
  }
}

async function handleSelectNode(node: LogbookNodeSelection): Promise<void> {
  selectNode(node, false)
  if (node.kind === 'server' && node.serverId) {
    expandedServers[node.serverId] = true
    if (!databasesByServer[node.serverId]) {
      await ensureServerDatabasesLoaded(node.serverId)
    }
    return
  }
  if (node.kind === 'database' && node.databaseId) {
    expandedDbs[node.databaseId] = true
    if (!catalogByDb[node.databaseId]) {
      await ensureDatabaseCatalogLoaded(node.databaseId)
    }
    return
  }
  if (node.kind === 'object' && node.objectId) {
    expandedObjs[node.objectId] = true
    await ensureObjectDetailLoaded(node.objectId)
    return
  }
  if (node.kind === 'column' && node.objectId && !columnsByObj[node.objectId]) {
    await ensureObjectDetailLoaded(node.objectId)
  }
}

const selectedColumnRecord = computed<ColumnRecord | null>(() => {
  const cur = selectedNode.value
  if (!cur || cur.kind !== 'column' || !cur.objectId) return null
  const cols = columnsByObj[cur.objectId] ?? []
  const targetName = cur.columnName.trim().toLowerCase()
  return cols.find((c) => c.name.trim().toLowerCase() === targetName) ?? null
})

const selectedObjectColumns = computed<ColumnRecord[]>(() => {
  const cur = selectedNode.value
  if (!cur || cur.kind !== 'object' || !cur.objectId) return []
  return columnsByObj[cur.objectId] ?? []
})

async function selectObjectColumnFromList(col: ColumnRecord): Promise<void> {
  const cur = selectedNode.value
  if (!cur || cur.kind !== 'object' || !cur.serverId || !cur.databaseId || !cur.objectId) return
  const srv = servers.value.find((s) => s.id === cur.serverId)
  const db = (databasesByServer[cur.serverId] ?? []).find((d) => d.id === cur.databaseId)
  const obj = (catalogByDb[cur.databaseId]?.objects ?? []).find((o) => o.id === cur.objectId)
  if (!srv || !db || !obj) return
  await handleSelectNode(buildColumnNode(srv, db, obj, col.name))
}

async function applyPendingTargetIfPresent(): Promise<void> {
  const intent = appStore.consumePendingLogbookTarget()
  if (!intent) return
  const srv = servers.value.find((s) => s.id === intent.serverId)
  if (!srv) return
  expandedServers[srv.id] = true
  await ensureServerDatabasesLoaded(srv.id)
  if (intent.kind === 'server' || !intent.databaseId) {
    selectNode(buildServerNode(srv), false)
    return
  }
  const db = (databasesByServer[srv.id] ?? []).find((d) => d.id === intent.databaseId)
  if (!db) {
    selectNode(buildServerNode(srv), false)
    return
  }
  expandedDbs[db.id] = true
  await ensureDatabaseCatalogLoaded(db.id)
  if (intent.kind === 'routine' && intent.routineId) {
    const rt = (catalogByDb[db.id]?.routines ?? []).find((r) => r.id === intent.routineId)
    if (rt) {
      selectNode(buildRoutineNode(srv, db, rt), false)
    } else {
      selectNode(buildDatabaseNode(srv, db), false)
    }
    return
  }
  if (intent.kind === 'database' || !intent.objectId) {
    selectNode(buildDatabaseNode(srv, db), false)
    return
  }
  const obj = (catalogByDb[db.id]?.objects ?? []).find((o) => o.id === intent.objectId)
  if (!obj) {
    selectNode(buildDatabaseNode(srv, db), false)
    return
  }
  expandedObjs[obj.id] = true
  await ensureObjectDetailLoaded(obj.id)
  if (intent.kind === 'column' && intent.columnName) {
    selectNode(buildColumnNode(srv, db, obj, intent.columnName), false)
    return
  }
  selectNode(
    buildObjectNode(
      srv,
      db,
      obj,
      selectedNode.value?.objectId === obj.id ? selectedNode.value.foreignKeys : undefined
    ),
    false
  )
}

async function loadAll(preserveUnsaved = false): Promise<void> {
  const seq = ++loadSeq
  loading.value = true
  error.value = null
  try {
    const client = getApi()
    const [srvList, annList, depList, bmList] = await Promise.all([
      api.listServers(),
      api.listAnnotations('', ''),
      api.listCatalogDependencies(''),
      typeof client.listCatalogBookmarks === 'function'
        ? client.listCatalogBookmarks('', '', '', false, '')
        : Promise.resolve([]),
    ])
    if (seq !== loadSeq) return
    servers.value = srvList ?? []
    annotations.value = annList ?? []
    dependencies.value = depList ?? []
    bookmarks.value = bmList ?? []

    for (const srv of servers.value) {
      if (expandedServers[srv.id] || databasesByServer[srv.id]) {
        await ensureServerDatabasesLoaded(srv.id)
      }
    }
    for (const dbId of Object.keys(expandedDbs)) {
      if (expandedDbs[dbId]) {
        await ensureDatabaseCatalogLoaded(dbId)
      }
    }
    for (const objId of Object.keys(expandedObjs)) {
      if (expandedObjs[objId]) {
        await ensureObjectDetailLoaded(objId)
      }
    }
    if (seq !== loadSeq) return

    if (selectedNode.value) {
      selectNode(selectedNode.value, preserveUnsaved)
    } else if (servers.value[0]) {
      expandedServers[servers.value[0].id] = true
      await ensureServerDatabasesLoaded(servers.value[0].id)
      selectNode(buildServerNode(servers.value[0]), false)
    }
    await applyPendingTargetIfPresent()
  } catch (err) {
    if (seq === loadSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

onMounted(() => {
  loadedCatalogVersion = serversStore.catalogVersion
  void loadAll(false)
})

onActivated(() => {
  isViewActive.value = true
  if (serversStore.catalogVersion !== loadedCatalogVersion) {
    loadedCatalogVersion = serversStore.catalogVersion
    void loadAll(true)
  } else {
    void applyPendingTargetIfPresent()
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
      void loadAll(true)
    }
  }
)

watch(
  () => appStore.pendingLogbookTarget,
  (target) => {
    if (target) void applyPendingTargetIfPresent()
  }
)

async function saveDescription(): Promise<void> {
  const cur = selectedNode.value
  if (!cur || savingDesc.value) return
  savingDesc.value = true
  error.value = null
  try {
    const saved = await api.upsertAnnotation({
      target_kind: cur.kind,
      target_key: cur.canonicalKey,
      notes: descDraft.value.trim(),
      source: 'human',
    })
    annotations.value = [
      saved,
      ...annotations.value.filter(
        (a) =>
          !(
            a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
            a.target_key.toLowerCase() === saved.target_key.toLowerCase() &&
            a.source !== 'ai_draft'
          )
      ),
    ]
    savedDescText.value = saved.notes
    descDraft.value = saved.notes
    notice.value = t('logbook.descSavedNotice')
    void serversStore.refreshNotes()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingDesc.value = false
  }
}

async function acceptDraft(draft: AnnotationRecord): Promise<void> {
  savingDesc.value = true
  error.value = null
  try {
    const saved = await api.upsertAnnotation({
      target_kind: draft.target_kind,
      target_key: draft.target_key,
      notes: draft.notes,
      source: 'human',
    })
    await api.deleteAnnotation(draft.id)
    annotations.value = [saved, ...annotations.value.filter((a) => a.id !== draft.id && a.id !== saved.id)]
    savedDescText.value = saved.notes
    descDraft.value = saved.notes
    notice.value = t('logbook.draftAcceptedNotice')
    void serversStore.refreshNotes()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingDesc.value = false
  }
}

async function discardDraft(draft: AnnotationRecord): Promise<void> {
  savingDesc.value = true
  error.value = null
  try {
    await api.deleteAnnotation(draft.id)
    annotations.value = annotations.value.filter((a) => a.id !== draft.id)
    notice.value = t('logbook.draftDiscardedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingDesc.value = false
  }
}

async function handleAddDependency(payload: {
  target_kind: string
  target_key: string
  notes: string
}): Promise<void> {
  const cur = selectedNode.value
  if (!cur) return
  savingDep.value = true
  error.value = null
  try {
    const saved = await api.upsertCatalogDependency({
      source_kind: cur.kind,
      source_key: cur.canonicalKey,
      target_kind: payload.target_kind,
      target_key: payload.target_key,
      notes: payload.notes,
    })
    dependencies.value = [saved, ...dependencies.value.filter((d) => d.id !== saved.id)]
    notice.value = t('logbook.depSavedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingDep.value = false
  }
}

async function confirmDeleteDependency(): Promise<void> {
  const target = deleteDepTarget.value
  if (!target) return
  deletingDep.value = true
  error.value = null
  try {
    await api.deleteCatalogDependency(target.id)
    dependencies.value = dependencies.value.filter((d) => d.id !== target.id)
    deleteDepTarget.value = null
    notice.value = t('logbook.depDeletedNotice')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    deletingDep.value = false
  }
}
</script>

<template>
  <section class="space-y-4">
    <header>
      <div class="flex items-center gap-2">
        <BookOpen class="h-5 w-5 text-tejon-emerald-dark" />
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('logbook.title') }}</h2>
      </div>
      <p class="mt-0.5 text-xs text-slate-600">{{ t('logbook.subtitle') }}</p>
    </header>

    <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
      {{ error }}
    </p>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs font-medium text-emerald-900">
      {{ notice }}
    </p>

    <div class="grid grid-cols-1 gap-4 lg:grid-cols-12">
      <div class="lg:col-span-4">
        <LogbookTreePanel
          :servers="servers"
          :databases-by-server="databasesByServer"
          :catalog-by-db="catalogByDb"
          :columns-by-obj="columnsByObj"
          :annotations="annotations"
          :dependencies="dependencies"
          :bookmarks="bookmarks"
          :expanded-servers="expandedServers"
          :expanded-dbs="expandedDbs"
          :expanded-objs="expandedObjs"
          :loading-dbs="loadingDbs"
          :loading-objs="loadingObjs"
          :selected-key="selectedCompoundKey"
          :loading="loading"
          @select="handleSelectNode"
          @toggle-server="toggleServer"
          @toggle-db="toggleDb"
          @toggle-object="toggleObject"
        />
      </div>

      <div class="space-y-4 lg:col-span-8">
        <div
          v-if="!selectedNode"
          class="rounded-xl border border-dashed border-slate-300 bg-white p-6 text-center text-xs text-slate-500"
        >
          {{ t('logbook.selectNodePrompt') }}
        </div>

        <template v-else>
          <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-2">
              <div>
                <div class="flex items-center gap-2">
                  <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                    {{ t(`logbook.nodeKind_${selectedNode.kind}`) }}
                  </span>
                  <h3 class="text-sm font-bold text-tejon-navy">{{ selectedNode.label }}</h3>
                </div>
                <p class="mt-0.5 font-mono text-[11px] text-slate-500">
                  {{ t('logbook.canonicalKeyLabel') }} {{ selectedNode.canonicalKey }}
                </p>
              </div>
            </div>

            <div
              v-if="selectedNode.kind === 'column' && selectedColumnRecord"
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

            <CatalogColumnMetaList
              v-if="selectedNode.kind === 'object'"
              :columns="selectedObjectColumns"
              :loading="Boolean(loadingObjs[selectedNode.objectId])"
              :title="t('logbook.tableColumnsTitle', { count: selectedObjectColumns.length })"
              selectable
              test-id="logbook-object-columns"
              max-height-class="max-h-48"
              @select="selectObjectColumnFromList"
            />

            <div class="space-y-2">
              <label for="logbook-desc-textarea" class="block font-bold text-tejon-navy">
                {{ t('logbook.descTitle') }}
              </label>
              <p class="text-[11px] text-slate-500">{{ t('logbook.descHint') }}</p>
              <textarea
                id="logbook-desc-textarea"
                v-model="descDraft"
                rows="3"
                data-testid="logbook-desc-input"
                :placeholder="t('logbook.descPlaceholder')"
                class="w-full rounded-lg border border-slate-300 p-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
              />
              <button
                type="button"
                data-testid="logbook-save-desc-btn"
                :disabled="savingDesc"
                class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
                @click="saveDescription"
              >
                <Save class="h-3.5 w-3.5" />
                {{ savingDesc ? t('logbook.savingDescBtn') : t('logbook.saveDescBtn') }}
              </button>
            </div>

            <div v-if="selectedBookmarkTarget" class="border-t border-slate-100 pt-3">
              <CatalogBookmarkControl
                :target-kind="selectedBookmarkTarget.targetKind"
                :target-id="selectedBookmarkTarget.targetId"
                :server-id="selectedNode.serverId"
                :database-id="selectedNode.databaseId"
                :label="selectedNode.label"
                :bookmark="selectedBookmark"
                @saved="handleBookmarkSaved"
                @deleted="handleBookmarkDeleted"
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
                    @click="acceptDraft(draft)"
                  >
                    <CheckCircle2 class="h-3 w-3" />
                    {{ t('logbook.acceptDraftBtn') }}
                  </button>
                  <button
                    type="button"
                    :data-testid="`discard-draft-btn-${draft.id}`"
                    class="inline-flex items-center gap-1 rounded border border-red-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-700 hover:bg-red-50"
                    @click="discardDraft(draft)"
                  >
                    <Trash2 class="h-3 w-3" />
                    {{ t('logbook.discardDraftBtn') }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <LogbookDependenciesPanel
            :selected="selectedNode"
            :servers="servers"
            :databases-by-server="databasesByServer"
            :dependencies="dependencies"
            :saving="savingDep"
            @add="handleAddDependency"
            @request-delete="deleteDepTarget = $event"
          />

          <div
            v-if="selectedNode.kind === 'routine'"
            class="space-y-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
          >
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <FileCode2 class="h-4 w-4 text-indigo-600" />
                <h4 class="font-bold text-tejon-navy">{{ t('logbook.routineDefinitionTitle') }}</h4>
              </div>
              <span v-if="selectedNode.routineType" class="rounded bg-indigo-50 px-2 py-0.5 font-mono text-[10px] font-semibold uppercase text-indigo-800">
                {{ selectedNode.routineType }}
              </span>
            </div>
            <p v-if="selectedNode.routineSignature" class="rounded bg-slate-50 px-2.5 py-1.5 font-mono text-[11px] text-slate-700">
              {{ selectedNode.routineSignature }}
            </p>
            <p v-if="selectedNode.routineIsEncrypted && !selectedNode.routineDefinition" class="text-amber-800">
              {{ t('logbook.routineEncryptedNotice') }}
            </p>
            <pre
              v-else-if="selectedNode.routineDefinition"
              class="max-h-56 overflow-auto rounded-lg border border-slate-200 bg-slate-950 p-3 font-mono text-[11px] text-slate-100"
            ><code>{{ selectedNode.routineDefinition }}</code></pre>
          </div>

          <div
            v-if="selectedNode.kind === 'object'"
            class="space-y-2 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
          >
            <div class="flex items-center gap-2">
              <KeyRound class="h-4 w-4 text-slate-500" />
              <h4 class="font-bold text-tejon-navy">{{ t('logbook.detectedFksTitle') }}</h4>
            </div>
            <p v-if="!selectedNode.foreignKeys?.length" class="text-slate-500">
              {{ t('logbook.detectedFksEmpty') }}
            </p>
            <ul v-else class="space-y-1 font-mono text-[11px] text-slate-700">
              <li v-for="fk in selectedNode.foreignKeys" :key="fk.id">
                {{ fk.constraint_name }}: {{ fk.src_column }} → {{ fk.dst_object_id }} ({{ fk.dst_column }})
              </li>
            </ul>
          </div>
        </template>

        <LogbookAskAIPanel :selected="selectedNode" />
      </div>
    </div>

    <ConfirmDialog
      :open="Boolean(deleteDepTarget)"
      :title="t('logbook.deleteDepTitle')"
      :message="
        deleteDepTarget
          ? t('logbook.deleteDepBody', { target: formatDependencyTargetLabel(deleteDepTarget, servers) })
          : ''
      "
      :confirm-label="t('logbook.deleteDepConfirmBtn')"
      :loading="deletingDep"
      variant="danger"
      test-id="logbook-delete-dep-modal"
      confirm-test-id="confirm-delete-dep-btn"
      cancel-test-id="cancel-delete-dep-btn"
      @confirm="confirmDeleteDependency"
      @cancel="deleteDepTarget = null"
    />
  </section>
</template>
