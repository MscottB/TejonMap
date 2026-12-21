<script setup lang="ts">
import {
  Check,
  Code2,
  Copy,
  Database,
  ExternalLink,
  KeyRound,
  Search,
  ShieldCheck,
  Sparkles,
  Table2,
  X,
} from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import {
  api,
  getApi,
  type ObjectDetail,
  type RoutineRecord,
  type TargetAccessEntry,
} from '../types/api'
import { formatPrincipalType } from '../utils/principals'
import { groupTargetAccessByCategory, permissionCategoryStyle } from '../utils/permissionGroups'

export interface QuickPeekTarget {
  kind: 'object' | 'routine'
  id: string
  label: string
  serverId?: string
  databaseId?: string
  databaseName?: string
  engine?: string
}

type PeekTab = 'columns' | 'relations' | 'sql' | 'access'

const props = defineProps<{
  open: boolean
  target: QuickPeekTarget | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open-explorer', target: QuickPeekTarget): void
  (e: 'add-to-basket', target: QuickPeekTarget): void
}>()

const { t } = useI18n()
const serversStore = useServersStore()

const activeTab = ref<PeekTab>('columns')
const loading = ref(false)
const error = ref<string | null>(null)
const objectDetail = ref<ObjectDetail | null>(null)
const routineDetail = ref<RoutineRecord | null>(null)

const columnFilter = ref('')
const sqlSearch = ref('')
const copied = ref(false)
const copyError = ref<string | null>(null)

const accessLoading = ref(false)
const accessError = ref<string | null>(null)
const accessLoadedKey = ref('')
const accessEntries = ref<TargetAccessEntry[]>([])

let loadSeq = 0
let accessSeq = 0

async function loadTarget(): Promise<void> {
  if (!props.open || !props.target?.id) return
  const seq = ++loadSeq
  loading.value = true
  error.value = null
  objectDetail.value = null
  routineDetail.value = null
  columnFilter.value = ''
  sqlSearch.value = ''
  copied.value = false
  copyError.value = null
  accessSeq++
  accessEntries.value = []
  accessLoading.value = false
  accessError.value = null
  accessLoadedKey.value = ''
  activeTab.value = props.target.kind === 'routine' ? 'sql' : 'columns'

  try {
    if (props.target.kind === 'routine') {
      const res = await api.getRoutineDetail(props.target.id)
      if (seq !== loadSeq) return
      routineDetail.value = res
    } else {
      const res = await api.getObjectDetail(props.target.id)
      if (seq !== loadSeq) return
      objectDetail.value = res
    }
  } catch (err) {
    if (seq === loadSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

async function ensureAccessLoaded(force = false): Promise<void> {
  if (!props.target) return
  const client = getApi()
  if (typeof client.queryTargetAccess !== 'function') return

  const serverId = objectDetail.value?.server.id || props.target.serverId || ''
  const dbName = objectDetail.value?.database.name || props.target.databaseName || ''
  const qualified =
    props.target.kind === 'object' && objectDetail.value
      ? objectDetail.value.object.schema_name
        ? `${objectDetail.value.object.schema_name}.${objectDetail.value.object.name}`
        : objectDetail.value.object.name
      : routineDetail.value
        ? routineDetail.value.schema_name
          ? `${routineDetail.value.schema_name}.${routineDetail.value.name}`
          : routineDetail.value.name
        : props.target.label

  const key = `${serverId}|${dbName}|${qualified}`
  if (!serverId || !dbName || !qualified || (!force && accessLoadedKey.value === key)) return

  const seq = ++accessSeq
  accessLoading.value = true
  accessError.value = null
  try {
    const res = await client.queryTargetAccess(serverId, dbName, qualified)
    if (seq === accessSeq) {
      accessEntries.value = res.entries ?? []
      accessLoadedKey.value = key
    }
  } catch (err) {
    if (seq === accessSeq) {
      accessEntries.value = []
      accessLoadedKey.value = ''
      accessError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === accessSeq) accessLoading.value = false
  }
}

watch(
  () => [props.open, props.target?.kind, props.target?.id] as const,
  ([isOpen]) => {
    if (isOpen) void loadTarget()
  },
  { immediate: true }
)

watch(activeTab, (tab) => {
  if (tab === 'access') void ensureAccessLoaded()
})

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => Boolean(props.open && props.target),
  containerRef: dialogRef,
  onClose: () => emit('close'),
})

const filteredColumns = computed(() => {
  const cols = objectDetail.value?.columns ?? []
  const q = columnFilter.value.trim().toLowerCase()
  if (!q) return cols
  return cols.filter((c) => `${c.name} ${c.data_type} ${c.description}`.toLowerCase().includes(q))
})

const outgoingFks = computed(() => {
  const d = objectDetail.value
  if (!d) return []
  return (d.foreign_keys ?? []).filter((fk) => fk.src_object_id === d.object.id)
})

const incomingFks = computed(() => {
  const d = objectDetail.value
  if (!d) return []
  return (d.foreign_keys ?? []).filter((fk) => fk.dst_object_id === d.object.id && fk.src_object_id !== d.object.id)
})

const relationsCount = computed(() => outgoingFks.value.length + incomingFks.value.length)

const targetEngine = computed(
  () =>
    props.target?.engine ||
    objectDetail.value?.server?.engine ||
    serversStore.servers.find((s) => s.id === props.target?.serverId)?.engine ||
    ''
)
const groupedAccess = computed(() => groupTargetAccessByCategory(accessEntries.value, t, targetEngine.value))

const sqlText = computed(() => routineDetail.value?.definition ?? '')
const sqlLineCount = computed(() => (sqlText.value ? sqlText.value.split(/\r?\n/).length : 0))
const sqlMatchCount = computed(() => {
  const q = sqlSearch.value.trim().toLowerCase()
  if (!q || !sqlText.value) return 0
  return sqlText.value.toLowerCase().split(q).length - 1
})

const isEncryptedEmpty = computed(
  () => Boolean(routineDetail.value?.is_encrypted) && !sqlText.value.trim()
)

async function copyPayload(): Promise<void> {
  let text = ''
  if (props.target?.kind === 'routine') {
    text = sqlText.value
  } else if (objectDetail.value) {
    text = objectDetail.value.columns
      .map((c) => `${c.name} ${c.data_type}${c.is_pk ? ' PRIMARY KEY' : ''}${c.is_nullable ? ' NULL' : ' NOT NULL'}`)
      .join('\n')
  }
  if (!text) return
  copyError.value = null
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    window.setTimeout(() => {
      copied.value = false
    }, 1600)
  } catch {
    copyError.value = t('common.clipboardCopyFailed')
  }
}
</script>

<template>
  <div
    v-if="open && target"
    data-testid="map-quick-peek-modal"
    role="dialog"
    aria-modal="true"
    :aria-label="target.label"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    @click.self="emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="flex max-h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl">
      <!-- Header -->
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/90 px-4 py-3">
        <div class="min-w-0 space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <Code2 v-if="target.kind === 'routine'" class="h-4 w-4 shrink-0 text-indigo-600" />
            <Table2 v-else class="h-4 w-4 shrink-0 text-tejon-emerald-dark" />
            <h3 class="truncate font-mono text-sm font-bold text-tejon-navy" :title="target.label">
              {{ target.label }}
            </h3>
            <span class="rounded bg-white px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-600 ring-1 ring-slate-200">
              {{
                target.kind === 'routine'
                  ? routineDetail?.routine_type || 'ROUTINE'
                  : objectDetail?.object.object_type || 'TABLE'
              }}
            </span>
            <span
              v-if="objectDetail?.database.name || target.databaseName"
              class="inline-flex items-center gap-1 rounded bg-sky-50 px-1.5 py-0.5 text-[10px] font-semibold text-sky-900"
            >
              <Database class="h-3 w-3" />
              {{ objectDetail?.database.name || target.databaseName }}
            </span>
            <span
              v-if="objectDetail && objectDetail.object.row_estimate > 0"
              class="text-[11px] text-slate-500"
            >
              · {{ t('explorer.rowsEstimate', { count: objectDetail.object.row_estimate }) }}
            </span>
          </div>
          <p v-if="objectDetail?.object.description" class="text-xs text-slate-600">
            {{ objectDetail.object.description }}
          </p>
        </div>

        <div class="flex shrink-0 items-center gap-1.5">
          <button
            v-if="(target.kind === 'object' && objectDetail?.columns.length) || (target.kind === 'routine' && sqlText)"
            type="button"
            data-testid="quick-peek-copy-btn"
            class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
            @click="copyPayload"
          >
            <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-600" />
            <Copy v-else class="h-3.5 w-3.5" />
            {{
              copied
                ? t('common.copied')
                : target.kind === 'routine'
                  ? t('quickPeek.copySqlBtn')
                  : t('quickPeek.copyColumnsBtn')
            }}
          </button>
          <button
            type="button"
            data-testid="quick-peek-close-btn"
            :aria-label="t('common.close')"
            class="rounded-lg p-1 text-slate-500 hover:bg-slate-200/70 hover:text-slate-900"
            @click="emit('close')"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </div>

      <!-- Tabs -->
      <p
        v-if="copyError"
        data-testid="quick-peek-copy-error"
        role="alert"
        class="border-b border-rose-200 bg-rose-50 px-4 py-1.5 text-[11px] text-rose-800"
      >
        {{ copyError }}
      </p>
      <div class="flex flex-wrap items-center gap-1 border-b border-slate-200 bg-white px-4 py-2 text-xs">
        <template v-if="target.kind === 'object'">
          <button
            type="button"
            data-testid="quick-peek-tab-columns"
            class="rounded-lg px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'columns' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'columns'"
          >
            {{ t('quickPeek.tabColumns', { count: objectDetail?.columns.length ?? 0 }) }}
          </button>
          <button
            type="button"
            data-testid="quick-peek-tab-relations"
            class="rounded-lg px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'relations' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'relations'"
          >
            {{ t('quickPeek.tabRelations', { count: relationsCount }) }}
          </button>
          <button
            type="button"
            data-testid="quick-peek-tab-access"
            class="rounded-lg px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'access' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'access'"
          >
            {{ t('quickPeek.tabAccess') }}
          </button>
        </template>
        <template v-else>
          <button
            type="button"
            data-testid="quick-peek-tab-sql"
            class="rounded-lg px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'sql' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'sql'"
          >
            {{ t('quickPeek.tabSql') }}
          </button>
          <button
            type="button"
            data-testid="quick-peek-tab-access"
            class="rounded-lg px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'access' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
            @click="activeTab = 'access'"
          >
            {{ t('quickPeek.tabAccessShort') }}
          </button>
        </template>
      </div>

      <!-- Body -->
      <div class="min-h-0 flex-1 overflow-y-auto p-4 text-xs">
        <p v-if="loading" class="py-10 text-center text-slate-500">
          {{ t('quickPeek.loading') }}
        </p>
        <p v-else-if="error" role="alert" class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800">
          {{ error }}
        </p>

        <!-- Object: Columns -->
        <div v-else-if="target.kind === 'object' && activeTab === 'columns' && objectDetail" class="space-y-2.5">
          <div v-if="objectDetail.columns.length > 10" class="relative">
            <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="columnFilter"
              data-testid="quick-peek-column-filter"
              type="text"
              :placeholder="t('quickPeek.filterColumns')"
              class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
            />
          </div>
          <p v-if="filteredColumns.length === 0" class="py-6 text-center text-slate-500">
            {{ t('quickPeek.noColumns') }}
          </p>
          <div v-else class="overflow-x-auto rounded-lg border border-slate-200">
            <table class="w-full border-collapse text-left text-xs">
              <thead class="bg-slate-50 text-[10px] font-semibold uppercase tracking-wide text-slate-500">
                <tr class="border-b border-slate-200">
                  <th class="px-3 py-2">{{ t('explorer.colHeader') }}</th>
                  <th class="px-3 py-2">{{ t('explorer.typeHeader') }}</th>
                  <th class="px-3 py-2">{{ t('explorer.rulesHeader') }}</th>
                  <th class="px-3 py-2">{{ t('explorer.nativeDescHeader') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-for="col in filteredColumns" :key="col.id" class="hover:bg-slate-50/70">
                  <td class="whitespace-nowrap px-3 py-1.5 font-mono font-semibold text-tejon-navy">
                    <span v-if="col.is_pk" class="mr-1 rounded bg-amber-100 px-1 py-0.5 text-[10px] font-bold text-amber-900">PK</span>
                    {{ col.name }}
                  </td>
                  <td class="whitespace-nowrap px-3 py-1.5 font-mono text-slate-600">
                    {{ col.data_type }}
                    <span class="text-[10px] text-slate-400">{{ col.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
                  </td>
                  <td class="px-3 py-1.5 text-[11px] text-slate-600">
                    <span v-if="col.default_expr" class="font-mono">DEFAULT {{ col.default_expr }}</span>
                    <span v-else-if="col.check_or_enum_values" class="font-mono">{{ col.check_or_enum_values }}</span>
                    <span v-else class="text-slate-400">—</span>
                  </td>
                  <td class="px-3 py-1.5 text-slate-600">{{ col.description || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- Object: Relations & Indexes -->
        <div v-else-if="target.kind === 'object' && activeTab === 'relations' && objectDetail" class="space-y-4">
          <p v-if="relationsCount === 0" class="py-6 text-center text-slate-500">
            {{ t('quickPeek.noRelations') }}
          </p>
          <template v-else>
            <div v-if="outgoingFks.length > 0" class="space-y-1.5">
              <h4 class="flex items-center gap-1.5 font-bold text-tejon-navy">
                <KeyRound class="h-3.5 w-3.5 text-tejon-emerald" />
                {{ t('quickPeek.fkOutgoingTitle', { count: outgoingFks.length }) }}
              </h4>
              <div class="space-y-1">
                <div
                  v-for="fk in outgoingFks"
                  :key="fk.id"
                  class="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-[11px]"
                >
                  <span class="font-semibold text-tejon-navy">{{ fk.src_column }}</span>
                  <span class="mx-1.5 text-slate-400">→</span>
                  <span class="text-emerald-800">{{ fk.dst_column }}</span>
                  <span class="ml-2 text-[10px] text-slate-500">({{ fk.constraint_name }})</span>
                </div>
              </div>
            </div>

            <div v-if="incomingFks.length > 0" class="space-y-1.5">
              <h4 class="flex items-center gap-1.5 font-bold text-tejon-navy">
                <KeyRound class="h-3.5 w-3.5 text-indigo-600" />
                {{ t('quickPeek.fkIncomingTitle', { count: incomingFks.length }) }}
              </h4>
              <div class="space-y-1">
                <div
                  v-for="fk in incomingFks"
                  :key="fk.id"
                  class="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-[11px]"
                >
                  <span class="font-semibold text-indigo-900">{{ fk.constraint_name }}</span>
                  <span class="ml-2 text-slate-600">{{ fk.src_column }} → {{ fk.dst_column }}</span>
                </div>
              </div>
            </div>
          </template>
        </div>

        <!-- Routine: SQL Code -->
        <div v-else-if="target.kind === 'routine' && activeTab === 'sql' && routineDetail" class="space-y-2.5">
          <div
            v-if="isEncryptedEmpty"
            data-testid="quick-peek-encrypted-notice"
            class="rounded-lg border border-amber-200 bg-amber-50 p-4 text-amber-900"
          >
            <p class="font-semibold">{{ t('routine.encryptedBadge') }}</p>
            <p class="mt-1 text-[11px]">{{ t('routine.encryptedNoticeDetail') }}</p>
          </div>
          <template v-else>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="relative min-w-[200px] flex-1">
                <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
                <input
                  v-model="sqlSearch"
                  data-testid="quick-peek-sql-search"
                  type="text"
                  :placeholder="t('quickPeek.sqlFilterPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 py-1 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
                />
              </div>
              <span v-if="sqlSearch.trim()" class="text-[11px] font-semibold text-tejon-navy">
                {{ t('quickPeek.sqlMatches', { count: sqlMatchCount }) }}
              </span>
              <span class="text-[11px] text-slate-500">
                {{ t('routine.sourceMeta', { lines: sqlLineCount }) }}
              </span>
            </div>
            <pre
              data-testid="quick-peek-sql-code"
              class="max-h-[48vh] overflow-auto rounded-xl bg-slate-950 p-3.5 font-mono text-[11px] leading-relaxed text-slate-100"
            ><code>{{ sqlText }}</code></pre>
          </template>
        </div>

        <!-- Access & Logbook Notes -->
        <div v-else-if="activeTab === 'access'" class="space-y-4">
          <div class="space-y-2">
            <h4 class="flex items-center gap-1.5 font-bold text-tejon-navy">
              <ShieldCheck class="h-3.5 w-3.5 text-tejon-emerald" />
              {{ t('bookmarks.directAccessTitle') }}
            </h4>
            <p v-if="accessLoading" class="text-[11px] text-slate-500">
              {{ t('bookmarks.directAccessLoading') }}
            </p>
            <div
              v-else-if="accessError"
              role="alert"
              data-testid="quick-peek-access-error"
              class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-[11px] text-rose-800"
            >
              <span>{{ t('bookmarks.directAccessError', { error: accessError }) }}</span>
              <button
                type="button"
                data-testid="quick-peek-access-retry"
                class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100"
                @click="ensureAccessLoaded(true)"
              >
                {{ t('common.retry') }}
              </button>
            </div>
            <p v-else-if="groupedAccess.length === 0" class="rounded-lg bg-slate-50 px-3 py-2 text-[11px] text-slate-500">
              {{ t('bookmarks.directAccessEmpty') }}
            </p>
            <div v-else class="space-y-2">
              <div
                v-for="group in groupedAccess"
                :key="group.category"
                class="overflow-hidden rounded-lg border bg-white"
                :class="permissionCategoryStyle(group.category).borderClass"
              >
                <div
                  class="flex flex-wrap items-center justify-between gap-1.5 px-2.5 py-1.5"
                  :class="permissionCategoryStyle(group.category).headerClass"
                >
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="rounded px-1.5 py-0.5 text-[10px] font-bold" :class="permissionCategoryStyle(group.category).badgeClass">
                      {{ t(permissionCategoryStyle(group.category).titleKey) }}
                    </span>
                    <span class="text-[10px] opacity-85">{{ t(permissionCategoryStyle(group.category).meaningKey) }}</span>
                  </div>
                  <span class="text-[10px] font-semibold">{{ group.totalPrincipals }}</span>
                </div>
                <div class="flex flex-wrap gap-1.5 p-2">
                  <span
                    v-for="item in [...group.accounts, ...group.roles]"
                    :key="item.principal.id || item.principal.name"
                    class="inline-flex flex-wrap items-center gap-1 rounded border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px]"
                  >
                    <strong class="font-mono text-tejon-navy">{{ item.principal.name }}</strong>
                    <span class="text-[10px] text-slate-500">{{ formatPrincipalType(item.principal.principal_type, t) }}</span>
                    <span
                      v-for="p in item.permissions"
                      :key="`${p.state}-${p.name}`"
                      class="rounded bg-white px-1 font-mono text-[10px] font-semibold text-slate-700 ring-1 ring-slate-200"
                    >
                      {{ p.state }} {{ p.name }}
                    </span>
                  </span>
                </div>
              </div>
            </div>
          </div>

          <div v-if="target.kind === 'object' && objectDetail" class="space-y-1.5">
            <h4 class="font-bold text-tejon-navy">
              {{ t('quickPeek.notesTitle', { count: objectDetail.annotations.length }) }}
            </h4>
            <p v-if="objectDetail.annotations.length === 0" class="text-[11px] text-slate-500">
              {{ t('quickPeek.noNotes') }}
            </p>
            <div v-else class="space-y-1.5">
              <div
                v-for="ann in objectDetail.annotations"
                :key="ann.id"
                class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-[11px] text-slate-700"
              >
                <p class="whitespace-pre-wrap">{{ ann.notes }}</p>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Footer -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-slate-50/90 px-4 py-2.5 text-xs">
        <span class="text-[11px] text-slate-500">{{ t('quickPeek.hintKeepView') }}</span>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            data-testid="quick-peek-add-basket-btn"
            class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark bg-white px-2.5 py-1 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
            @click="emit('add-to-basket', target)"
          >
            <Sparkles class="h-3.5 w-3.5" />
            {{ t('common.addToContext') }}
          </button>
          <button
            type="button"
            data-testid="quick-peek-open-explorer-btn"
            class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-tejon-navy hover:bg-slate-100"
            @click="emit('open-explorer', target)"
          >
            <ExternalLink class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            {{ t('quickPeek.openExplorerBtn') }}
          </button>
          <button
            type="button"
            class="rounded-lg bg-tejon-navy px-3 py-1 font-semibold text-white hover:bg-slate-800"
            @click="emit('close')"
          >
            {{ t('common.close') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
