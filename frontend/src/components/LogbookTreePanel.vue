<script setup lang="ts">
import { ChevronDown, ChevronRight, Columns3, Database, FileText, GitFork, Server, Table2 } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useI18n } from '../i18n'
import type {
  AnnotationRecord,
  CatalogDependencyRecord,
  ColumnRecord,
  DatabaseCatalogView,
  DatabaseRecord,
  DBObjectRecord,
  ServerView,
} from '../types/api'
import {
  buildColumnNode,
  buildDatabaseNode,
  buildObjectNode,
  buildServerNode,
  hasHumanOrDraftNote,
  type LogbookNodeSelection,
} from '../utils/logbook'

const props = defineProps<{
  servers: ServerView[]
  databasesByServer: Record<string, DatabaseRecord[]>
  catalogByDb: Record<string, DatabaseCatalogView>
  columnsByObj: Record<string, ColumnRecord[]>
  annotations: AnnotationRecord[]
  dependencies: CatalogDependencyRecord[]
  expandedServers: Record<string, boolean>
  expandedDbs: Record<string, boolean>
  expandedObjs: Record<string, boolean>
  selectedKey: string
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'select', node: LogbookNodeSelection): void
  (e: 'toggle-server', serverId: string): void
  (e: 'toggle-db', dbId: string): void
  (e: 'toggle-object', objectId: string): void
}>()

const { t } = useI18n()

const searchText = ref('')
const withoutDescOnly = ref(false)
const withDepsOnly = ref(false)

const depCountByKey = computed(() => {
  const counts = new Map<string, number>()
  for (const dep of props.dependencies) {
    const k = `${dep.source_kind.toLowerCase()}|${dep.source_key.toLowerCase()}`
    counts.set(k, (counts.get(k) ?? 0) + 1)
  }
  return counts
})

function hasNote(kind: string, key: string): boolean {
  return hasHumanOrDraftNote(props.annotations, kind, key)
}

function depCount(kind: string, key: string): number {
  return depCountByKey.value.get(`${kind.toLowerCase()}|${key.toLowerCase()}`) ?? 0
}

function matchesEntityFilters(kind: string, key: string, label: string): boolean {
  const needle = searchText.value.trim().toLowerCase()
  if (needle && !label.toLowerCase().includes(needle) && !key.toLowerCase().includes(needle)) {
    return false
  }
  if (withoutDescOnly.value && hasNote(kind, key)) {
    return false
  }
  if (withDepsOnly.value && depCount(kind, key) === 0) {
    return false
  }
  return true
}

function filteredObjects(srv: ServerView, db: DatabaseRecord): DBObjectRecord[] {
  const objs = props.catalogByDb[db.id]?.objects ?? []
  return objs.filter((obj) => {
    const node = buildObjectNode(srv, db, obj)
    const selfOk = matchesEntityFilters('object', node.canonicalKey, node.label)
    if (selfOk) return true
    const cols = props.columnsByObj[obj.id] ?? []
    return cols.some((col) => {
      const colNode = buildColumnNode(srv, db, obj, col.name)
      return matchesEntityFilters('column', colNode.canonicalKey, colNode.label)
    })
  })
}

function filteredColumns(srv: ServerView, db: DatabaseRecord, obj: DBObjectRecord): ColumnRecord[] {
  const cols = props.columnsByObj[obj.id] ?? []
  return cols.filter((col) => {
    const colNode = buildColumnNode(srv, db, obj, col.name)
    return matchesEntityFilters('column', colNode.canonicalKey, colNode.label)
  })
}

function filteredDbs(srv: ServerView): DatabaseRecord[] {
  const dbs = props.databasesByServer[srv.id] ?? []
  return dbs.filter((db) => {
    const node = buildDatabaseNode(srv, db)
    if (matchesEntityFilters('database', node.canonicalKey, node.label)) return true
    return filteredObjects(srv, db).length > 0
  })
}

const visibleServers = computed(() =>
  props.servers.filter((srv) => {
    const node = buildServerNode(srv)
    if (matchesEntityFilters('server', node.canonicalKey, node.label)) return true
    return filteredDbs(srv).length > 0
  })
)
</script>

<template>
  <div class="flex flex-col gap-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
    <h3 class="text-sm font-bold text-tejon-navy">{{ t('logbook.treeTitle') }}</h3>

    <input
      v-model="searchText"
      type="text"
      data-testid="logbook-tree-search"
      :placeholder="t('logbook.treeSearchPlaceholder')"
      :aria-label="t('logbook.treeSearchPlaceholder')"
      class="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
    />

    <div class="flex flex-wrap gap-3 text-[11px] text-slate-700">
      <label class="inline-flex cursor-pointer items-center gap-1.5">
        <input
          v-model="withoutDescOnly"
          type="checkbox"
          data-testid="logbook-filter-no-desc"
          class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
        />
        <span>{{ t('logbook.filterWithoutDesc') }}</span>
      </label>
      <label class="inline-flex cursor-pointer items-center gap-1.5">
        <input
          v-model="withDepsOnly"
          type="checkbox"
          data-testid="logbook-filter-with-deps"
          class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
        />
        <span>{{ t('logbook.filterWithDeps') }}</span>
      </label>
    </div>

    <p v-if="loading && servers.length === 0" class="py-4 text-center text-slate-500">
      {{ t('logbook.loadingTree') }}
    </p>
    <p v-else-if="visibleServers.length === 0" class="rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-center text-slate-500">
      {{ t('logbook.emptyTree') }}
    </p>

    <div v-else class="max-h-[68vh] space-y-1 overflow-y-auto pr-1">
      <div v-for="srv in visibleServers" :key="srv.id" class="space-y-0.5">
        <div class="flex items-center gap-1">
          <button
            type="button"
            :data-testid="`logbook-toggle-srv-${srv.id}`"
            :aria-label="srv.name"
            class="rounded p-1 text-slate-500 hover:bg-slate-100"
            @click="emit('toggle-server', srv.id)"
          >
            <ChevronDown v-if="expandedServers[srv.id]" class="h-3.5 w-3.5" />
            <ChevronRight v-else class="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            :data-testid="`logbook-node-server-${srv.id}`"
            class="flex flex-1 items-center justify-between gap-2 rounded-lg px-2 py-1.5 text-left transition"
            :class="selectedKey === `server|${srv.id}` ? 'bg-tejon-navy text-white' : 'hover:bg-slate-100 text-slate-800'"
            @click="emit('select', buildServerNode(srv))"
          >
            <span class="flex min-w-0 items-center gap-1.5 font-semibold">
              <Server class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
              <span class="truncate">{{ srv.name }}</span>
            </span>
            <span
              v-if="hasNote('server', srv.id)"
              class="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold"
              :class="selectedKey === `server|${srv.id}` ? 'bg-white/20 text-white' : 'bg-emerald-50 text-tejon-emerald-dark'"
            >
              <FileText class="h-2.5 w-2.5" />
              {{ t('logbook.hasDescBadge') }}
            </span>
          </button>
        </div>

        <div v-if="expandedServers[srv.id]" class="ml-4 space-y-0.5 border-l border-slate-200 pl-2">
          <div v-for="db in filteredDbs(srv)" :key="db.id" class="space-y-0.5">
            <div class="flex items-center gap-1">
              <button
                type="button"
                :data-testid="`logbook-toggle-db-${db.id}`"
                :aria-label="db.name"
                class="rounded p-1 text-slate-500 hover:bg-slate-100"
                @click="emit('toggle-db', db.id)"
              >
                <ChevronDown v-if="expandedDbs[db.id]" class="h-3.5 w-3.5" />
                <ChevronRight v-else class="h-3.5 w-3.5" />
              </button>
              <button
                type="button"
                :data-testid="`logbook-node-database-${db.id}`"
                class="flex flex-1 items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                :class="
                  selectedKey === `database|${srv.id}/${db.name}`
                    ? 'bg-tejon-navy text-white'
                    : 'hover:bg-slate-100 text-slate-700'
                "
                @click="emit('select', buildDatabaseNode(srv, db))"
              >
                <span class="flex min-w-0 items-center gap-1.5 font-medium">
                  <Database class="h-3.5 w-3.5 shrink-0 text-sky-600" />
                  <span class="truncate">{{ db.name }}</span>
                </span>
                <span class="flex shrink-0 items-center gap-1">
                  <FileText v-if="hasNote('database', `${srv.id}/${db.name}`)" class="h-3 w-3 text-tejon-emerald" />
                  <span
                    v-if="depCount('database', `${srv.id}/${db.name}`) > 0"
                    class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                  >
                    <GitFork class="h-2.5 w-2.5" />
                    {{ depCount('database', `${srv.id}/${db.name}`) }}
                  </span>
                </span>
              </button>
            </div>

            <div v-if="expandedDbs[db.id]" class="ml-4 space-y-0.5 border-l border-slate-200 pl-2">
              <div v-for="obj in filteredObjects(srv, db)" :key="obj.id" class="space-y-0.5">
                <div class="flex items-center gap-1">
                  <button
                    type="button"
                    :data-testid="`logbook-toggle-obj-${obj.id}`"
                    :aria-label="obj.name"
                    class="rounded p-1 text-slate-500 hover:bg-slate-100"
                    @click="emit('toggle-object', obj.id)"
                  >
                    <ChevronDown v-if="expandedObjs[obj.id]" class="h-3 w-3" />
                    <ChevronRight v-else class="h-3 w-3" />
                  </button>
                  <button
                    type="button"
                    :data-testid="`logbook-node-object-${obj.id}`"
                    class="flex flex-1 items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                    :class="
                      selectedKey === `object|${buildObjectNode(srv, db, obj).canonicalKey}`
                        ? 'bg-tejon-navy text-white'
                        : 'hover:bg-slate-100 text-slate-700'
                    "
                    @click="emit('select', buildObjectNode(srv, db, obj))"
                  >
                    <span class="flex min-w-0 items-center gap-1.5">
                      <Table2 class="h-3 w-3 shrink-0 text-amber-600" />
                      <span class="truncate font-mono text-[11px]">
                        {{ obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name }}
                      </span>
                    </span>
                    <span class="flex shrink-0 items-center gap-1">
                      <FileText v-if="hasNote('object', buildObjectNode(srv, db, obj).canonicalKey)" class="h-3 w-3 text-tejon-emerald" />
                      <span
                        v-if="depCount('object', buildObjectNode(srv, db, obj).canonicalKey) > 0"
                        class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                      >
                        <GitFork class="h-2.5 w-2.5" />
                        {{ depCount('object', buildObjectNode(srv, db, obj).canonicalKey) }}
                      </span>
                    </span>
                  </button>
                </div>

                <div v-if="expandedObjs[obj.id]" class="ml-4 space-y-0.5 border-l border-slate-200 pl-2">
                  <button
                    v-for="col in filteredColumns(srv, db, obj)"
                    :key="col.id"
                    type="button"
                    :data-testid="`logbook-node-column-${col.id}`"
                    class="flex w-full items-center justify-between gap-1.5 rounded-lg px-2 py-1 text-left transition"
                    :class="
                      selectedKey === `column|${buildColumnNode(srv, db, obj, col.name).canonicalKey}`
                        ? 'bg-tejon-navy text-white'
                        : 'hover:bg-slate-100 text-slate-600'
                    "
                    @click="emit('select', buildColumnNode(srv, db, obj, col.name))"
                  >
                    <span class="flex min-w-0 items-center gap-1.5">
                      <Columns3 class="h-3 w-3 shrink-0 text-slate-400" />
                      <span class="truncate font-mono text-[11px]">{{ col.name }}</span>
                    </span>
                    <span class="flex shrink-0 items-center gap-1">
                      <FileText v-if="hasNote('column', buildColumnNode(srv, db, obj, col.name).canonicalKey)" class="h-3 w-3 text-tejon-emerald" />
                      <span
                        v-if="depCount('column', buildColumnNode(srv, db, obj, col.name).canonicalKey) > 0"
                        class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1 text-[10px] font-semibold text-indigo-700"
                      >
                        {{ depCount('column', buildColumnNode(srv, db, obj, col.name).canonicalKey) }}
                      </span>
                    </span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
