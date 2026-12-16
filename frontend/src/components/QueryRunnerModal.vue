<script setup lang="ts">
import { ChevronDown, ChevronUp, Copy, Pencil, Play, Sparkles, X } from 'lucide-vue-next'
import { computed, onDeactivated, ref, watch } from 'vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import {
  api,
  type ReadOnlyQueryResult,
  type SavedQueryRecord,
  type ServerView,
} from '../types/api'
import { dbOptionText, type DbAppNames, type DbBookmarks } from '../utils/dbPickerMarks'
import PolicyBanner from './PolicyBanner.vue'
import QueryResultsPanel from './QueryResultsPanel.vue'

// The backend clamps max_rows to the last value; keep both in step.
const MAX_ROWS_OPTIONS = [100, 500, 1000, 5000, 10000]
const MAX_ROWS_DEFAULT = 500
const MAX_ROWS_STORAGE_KEY = 'tejonmap.queries.maxRows'

function readStoredMaxRows(): number {
  try {
    const stored = Number(window.localStorage.getItem(MAX_ROWS_STORAGE_KEY))
    return MAX_ROWS_OPTIONS.includes(stored) ? stored : MAX_ROWS_DEFAULT
  } catch {
    return MAX_ROWS_DEFAULT
  }
}

const props = defineProps<{
  open: boolean
  query: SavedQueryRecord | null
  server: ServerView | null
  autoRun: boolean
  dbBookmarks?: DbBookmarks
  dbAppNames?: DbAppNames
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'edit', rec: SavedQueryRecord): void
  (e: 'add-basket', rec: SavedQueryRecord): void
  (e: 'copy-sql', sql: string): void
}>()

const { t } = useI18n()
const enterprisePolicy = useEnterprisePolicy()
const policyAdHocDisabled = computed(() => enterprisePolicy.value.disable_adhoc_queries)
const modalRef = ref<HTMLElement | null>(null)
const sqlDraft = ref('')
const sqlExpanded = ref(true)
const maxRows = ref(readStoredMaxRows())
const ephemeralPassword = ref('')
const executing = ref(false)
const streamingExport = ref(false)
const activeRunId = ref('')
const executedSql = ref('')
const executedDb = ref('')
const error = ref<string | null>(null)
const result = ref<ReadOnlyQueryResult | null>(null)

let runSeq = 0

watch(maxRows, (next) => {
  try {
    window.localStorage.setItem(MAX_ROWS_STORAGE_KEY, String(next))
  } catch {
    // Ignore storage failures in restricted contexts
  }
})

const databaseText = computed(() => {
  const q = props.query
  if (!q?.database_name) return ''
  return dbOptionText(
    q.database_name,
    props.dbBookmarks?.get((q.database_id || '').toLowerCase()),
    props.dbAppNames?.get((q.database_id || '').toLowerCase())
  )
})

const draftModifiedSinceRun = computed(() =>
  Boolean(result.value && sqlDraft.value !== executedSql.value)
)

const needsEphemeralPassword = computed(
  () => Boolean(props.server && !props.server.save_password && props.server.auth_mode !== 'windows_sspi')
)
const auditStatus = computed<'green' | 'amber' | 'red' | 'none'>(() => {
  const st = props.server?.last_audit_status
  if (st === 'green' || st === 'amber' || st === 'red') return st
  return 'none'
})
const auditExecutionBlocked = computed(() => auditStatus.value === 'amber' || auditStatus.value === 'none')
const executionBlocked = computed(() => policyAdHocDisabled.value || auditExecutionBlocked.value)
const auditBlockMessage = computed(() => {
  if (auditStatus.value === 'amber') return t('queries.auditBlockedAmber')
  if (auditStatus.value === 'none') return t('queries.auditBlockedNone')
  return ''
})
const auditBadgeClass = computed(() => {
  switch (auditStatus.value) {
    case 'green':
      return 'border-emerald-200 bg-emerald-50 text-emerald-800'
    case 'red':
      return 'border-red-200 bg-red-50 text-red-800'
    case 'amber':
      return 'border-amber-200 bg-amber-50 text-amber-800'
    default:
      return 'border-slate-200 bg-slate-100 text-slate-700'
  }
})

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !executing.value && !streamingExport.value,
  onClose: () => emit('close'),
})

function clearSensitiveRunnerState(): void {
  const prevRunId = activeRunId.value
  runSeq++
  executing.value = false
  activeRunId.value = ''
  executedSql.value = ''
  executedDb.value = ''
  ephemeralPassword.value = ''
  result.value = null
  error.value = null
  streamingExport.value = false
  if (prevRunId && typeof api.cancelReadOnlyQuery === 'function') {
    void api.cancelReadOnlyQuery(prevRunId).catch(() => {})
  }
}

async function cancelQueryRun(): Promise<void> {
  const targetId = activeRunId.value
  runSeq++
  executing.value = false
  activeRunId.value = ''
  if (targetId && typeof api.cancelReadOnlyQuery === 'function') {
    try {
      await api.cancelReadOnlyQuery(targetId)
    } catch {
      // Ignore cancellation race if query already finished
    }
  }
}

onDeactivated(() => {
  clearSensitiveRunnerState()
})

async function runQuery(): Promise<void> {
  // `executing` matters for Ctrl+Enter, which bypasses the disabled button.
  if (!props.query || !sqlDraft.value.trim() || executionBlocked.value || executing.value) return
  const seq = ++runSeq
  const ranSql = sqlDraft.value
  const runId = `run-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`
  activeRunId.value = runId
  executing.value = true
  error.value = null
  try {
    const res = await api.executeReadOnlyQuery({
      run_id: runId,
      server_id: props.query.server_id,
      database_name: props.query.database_name,
      sql_text: ranSql,
      ephemeral_password: ephemeralPassword.value,
      max_rows: maxRows.value,
    })
    if (seq !== runSeq) return
    result.value = res
    executedSql.value = ranSql
    executedDb.value = res.database || props.query.database_name
    sqlExpanded.value = false
  } catch (err) {
    if (seq === runSeq) {
      error.value = err instanceof Error ? err.message : String(err)
      sqlExpanded.value = true
    }
  } finally {
    if (seq === runSeq) {
      executing.value = false
      activeRunId.value = ''
    }
  }
}

watch(
  () => [props.open, props.query, props.autoRun] as const,
  ([isOpen, q, auto]) => {
    clearSensitiveRunnerState()
    if (!isOpen || !q) {
      return
    }
    sqlDraft.value = q.sql_text
    sqlExpanded.value = !auto || executionBlocked.value
    if (auto && !needsEphemeralPassword.value && !executionBlocked.value) {
      void runQuery()
    } else if (auto) {
      sqlExpanded.value = true
    }
  },
  { immediate: true }
)
</script>

<template>
  <div
    v-if="open && query"
    role="dialog"
    aria-modal="true"
    aria-labelledby="query-runner-modal-title"
    data-testid="query-runner-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-3"
    @click.self="!executing && !streamingExport && emit('close')"
  >
    <!-- Fixed height: header, SQL editor and footer keep their place; only the results grid scrolls. -->
    <div
      ref="modalRef"
      tabindex="-1"
      data-testid="runner-modal-frame"
      class="flex h-[92vh] w-full max-w-[min(96vw,120rem)] flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl"
    >
      <header class="shrink-0 space-y-2 border-b border-slate-200 px-4 py-3">
        <div class="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <h3 id="query-runner-modal-title" class="truncate text-base font-bold text-tejon-navy">{{ query.title }}</h3>
              <span
                data-testid="runner-audit-badge"
                :class="['rounded-full border px-2 py-0.5 text-[11px] font-semibold', auditBadgeClass]"
              >
                {{ t(`queries.auditBadge_${auditStatus}`) }}
              </span>
            </div>
            <p class="text-xs text-slate-500">
              <span v-if="server?.engine" class="uppercase font-medium">{{ server.engine }} · </span>{{ server?.name || query.server_id }}
              <span v-if="databaseText" data-testid="runner-database"> · {{ databaseText }}</span>
              <span v-if="query.recommended_account"> · {{ query.recommended_account }}</span>
            </p>
            <p v-if="query.description" class="truncate text-xs text-slate-600" :title="query.description">{{ query.description }}</p>
          </div>

          <div class="flex flex-wrap items-center gap-1.5 text-xs">
            <label class="inline-flex items-center gap-1 text-slate-600" :title="t('queries.maxRowsHint')">
              <span>{{ t('queries.maxRowsLabel') }}:</span>
              <select
                v-model.number="maxRows"
                data-testid="runner-max-rows"
                class="rounded border border-slate-300 bg-white px-2 py-1 text-xs"
              >
                <option v-for="n in MAX_ROWS_OPTIONS" :key="n" :value="n">{{ n }}</option>
              </select>
            </label>
            <button
              type="button"
              data-testid="query-execute-btn"
              :disabled="executing || !sqlDraft.trim() || executionBlocked"
              :title="t('helpCenter.shortcuts.s3Key')"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3.5 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-45"
              @click="runQuery"
            >
              <Play class="h-3.5 w-3.5" />
              {{ executing ? t('queries.executingBtn') : t('queries.executeBtn') }}
            </button>
            <button
              v-if="executing"
              type="button"
              data-testid="query-execute-cancel-btn"
              class="inline-flex items-center gap-1 rounded-lg border border-red-300 bg-white px-2.5 py-1.5 font-semibold text-red-700 hover:bg-red-50"
              @click="cancelQueryRun"
            >
              <X class="h-3.5 w-3.5" />
              {{ t('queries.cancelRunBtn') }}
            </button>
            <span class="mx-0.5 h-5 w-px bg-slate-200" aria-hidden="true" />
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50"
              @click="emit('copy-sql', sqlDraft)"
            >
              <Copy class="h-3.5 w-3.5" />
              {{ t('queries.copySqlBtn') }}
            </button>
            <button
              type="button"
              data-testid="runner-add-basket-btn"
              class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark px-2.5 py-1 font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
              @click="emit('add-basket', query)"
            >
              <Sparkles class="h-3.5 w-3.5" />
              {{ t('queries.addBasketBtn') }}
            </button>
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1 font-medium text-slate-700 hover:bg-slate-50"
              @click="emit('edit', { ...query, sql_text: sqlDraft })"
            >
              <Pencil class="h-3.5 w-3.5" />
              {{ t('queries.editBtn') }}
            </button>
            <button
              type="button"
              :disabled="executing || streamingExport"
              :aria-label="t('common.close')"
              class="rounded p-1.5 text-slate-500 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-45"
              @click="emit('close')"
            >
              <X class="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </div>

        <PolicyBanner
          v-if="policyAdHocDisabled"
          test-id="runner-policy-block-banner"
          :message="t('queries.adHocPolicyBanner')"
        />

        <p
          v-if="auditExecutionBlocked"
          role="alert"
          data-testid="runner-audit-block-banner"
          class="rounded-lg border border-amber-300 bg-amber-50 px-3 py-1.5 text-xs font-medium text-amber-950"
        >
          {{ auditBlockMessage }}
        </p>

        <!-- Right under the Run button. Bounded so a very long backend message stays fully readable without pushing the grid out of the modal. -->
        <p v-if="error" role="alert" data-testid="runner-error" class="max-h-[22vh] overflow-y-auto whitespace-pre-wrap break-words rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">{{ error }}</p>

        <p
          v-if="draftModifiedSinceRun"
          role="status"
          data-testid="runner-draft-changed-warning"
          class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] font-medium text-amber-900"
        >
          {{ t('queries.draftChangedExportNotice') }}
        </p>
      </header>

      <!-- With no results yet the editor takes the free height; after a run it yields it to the grid. -->
      <section
        data-testid="runner-sql-section"
        class="flex flex-col gap-2 border-b border-slate-200 bg-slate-50 px-4 py-2 text-xs"
        :class="result ? 'shrink-0' : 'min-h-0 flex-1'"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            data-testid="runner-toggle-sql"
            :aria-expanded="sqlExpanded"
            class="inline-flex items-center gap-1 font-semibold text-tejon-navy hover:text-tejon-emerald-dark"
            @click="sqlExpanded = !sqlExpanded"
          >
            <ChevronUp v-if="sqlExpanded" class="h-3.5 w-3.5" />
            <ChevronDown v-else class="h-3.5 w-3.5" />
            {{ sqlExpanded ? t('queries.hideSqlToggle') : t('queries.showSqlToggle') }}
          </button>

          <div v-if="needsEphemeralPassword" class="flex flex-wrap items-center gap-2">
            <label for="runner-ephemeral-pass" class="font-semibold text-slate-700">
              {{ t('queries.ephemeralPassLabel') }}
            </label>
            <input
              id="runner-ephemeral-pass"
              v-model="ephemeralPassword"
              type="password"
              data-testid="query-ephemeral-pass"
              :placeholder="t('queries.ephemeralPassPlaceholder')"
              class="w-64 rounded-lg border border-slate-300 bg-white px-2.5 py-1"
            />
          </div>
        </div>

        <textarea
          v-if="sqlExpanded"
          v-model="sqlDraft"
          :readonly="policyAdHocDisabled"
          :aria-label="t('queries.sqlLabel')"
          data-testid="runner-sql-textarea"
          class="w-full rounded-lg border border-slate-300 bg-slate-950 p-3 font-mono text-xs text-slate-100 focus:border-tejon-emerald focus:outline-none"
          :class="result ? 'h-36 max-h-[30vh] min-h-[4rem] resize-y' : 'min-h-[6rem] flex-1 resize-none'"
          @keydown.ctrl.enter.prevent="runQuery"
        />
        <!-- Auto-run folds the editor: without this the body would be blank while the query is in flight. -->
        <p v-else-if="executing && !result" role="status" class="m-auto text-slate-500">{{ t('queries.executingBtn') }}</p>
      </section>

      <QueryResultsPanel
        :result="result"
        :title="query.title"
        :export-disabled="draftModifiedSinceRun || policyAdHocDisabled"
        :export-context="{
          serverId: query.server_id,
          databaseName: executedDb || query.database_name,
          sqlText: executedSql || sqlDraft,
          ephemeralPassword,
        }"
        @exporting-change="streamingExport = $event"
      />

      <footer class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-white px-4 py-2 text-[11px]">
        <p data-testid="runner-live-data-warning" class="min-w-0 flex-1 text-slate-600">
          {{ t('queries.liveDataWarning') }}
        </p>
        <button
          type="button"
          :disabled="executing || streamingExport"
          class="rounded-lg border border-slate-300 px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </footer>
    </div>
  </div>
</template>
