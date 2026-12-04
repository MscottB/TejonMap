<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import {
  AlertOctagon,
  CheckCircle2,
  ChevronRight,
  Download,
  RefreshCw,
  Search,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n, type MessageKey } from '../i18n'
import {
  api,
  type SecurityAuditFilter,
  type SecurityAuditRecord,
  type SecurityAuditVerification,
  type ServerView,
} from '../types/api'

const PAGE_SIZE = 50

const KNOWN_EVENT_TYPES = [
  'disclaimer_accepted',
  'preflight_audit',
  'amber_override_granted',
  'amber_override_revoked_manual',
  'amber_override_revoked_escalation',
  'amber_override_expired',
  'amber_override_consumed_single_scan',
  'amber_override_denied_policy',
  'scan_started',
  'scan_completed',
  'scan_partial',
  'scan_failed',
  'scan_cancelled',
  'adhoc_query_executed',
  'adhoc_query_exported',
  'adhoc_blocked_amber',
  'adhoc_blocked_guard',
  'adhoc_blocked_policy',
  'policy_blocked_action',
] as const

const props = withDefaults(
  defineProps<{
    open: boolean
    servers?: ServerView[]
  }>(),
  {
    servers: () => [],
  }
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { locale, t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)

const entries = ref<SecurityAuditRecord[]>([])
const total = ref(0)
const offset = ref(0)
const loading = ref(false)
const verifying = ref(false)
const exporting = ref(false)
const error = ref<string | null>(null)
const exportNotice = ref<string | null>(null)
const verification = ref<SecurityAuditVerification | null>(null)
const verifyError = ref<string | null>(null)

const filters = reactive({
  event_type: '',
  severity: '',
  server_id: '',
  search: '',
})

let loadSeq = 0
let verifySeq = 0

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !exporting.value,
  onClose: () => emit('close'),
})

function buildFilter(targetOffset: number, forExport = false): SecurityAuditFilter {
  return {
    server_id: filters.server_id,
    event_type: filters.event_type,
    severity: filters.severity,
    search: filters.search.trim(),
    limit: forExport ? 0 : PAGE_SIZE,
    offset: forExport ? 0 : targetOffset,
  }
}

async function loadEntries(resetOffset = false): Promise<void> {
  if (resetOffset) offset.value = 0
  const seq = ++loadSeq
  loading.value = true
  error.value = null
  try {
    const page = await api.listSecurityAuditLog(buildFilter(offset.value))
    if (seq !== loadSeq) return
    entries.value = page.entries ?? []
    total.value = page.total ?? 0
  } catch (err) {
    if (seq !== loadSeq) return
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

async function runVerification(): Promise<void> {
  const seq = ++verifySeq
  verifying.value = true
  verifyError.value = null
  try {
    const res = await api.verifySecurityAuditLog()
    if (seq !== verifySeq) return
    verification.value = res
  } catch (err) {
    if (seq !== verifySeq) return
    verifyError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === verifySeq) {
      verifying.value = false
    }
  }
}

async function refreshAll(): Promise<void> {
  exportNotice.value = null
  await Promise.all([runVerification(), loadEntries(false)])
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      exportNotice.value = null
      error.value = null
      offset.value = 0
      void Promise.all([runVerification(), loadEntries(true)])
    }
  },
  { immediate: true }
)

async function handleExport(format: 'csv' | 'json'): Promise<void> {
  exporting.value = true
  error.value = null
  exportNotice.value = null
  try {
    const savedPath = await api.exportSecurityAuditLog(format, buildFilter(0, true))
    if (savedPath) {
      exportNotice.value = t('securityAudit.exportedNotice', { path: savedPath })
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    exporting.value = false
  }
}

function clearFilters(): void {
  filters.event_type = ''
  filters.severity = ''
  filters.server_id = ''
  filters.search = ''
  void loadEntries(true)
}

function goPrevPage(): void {
  if (offset.value <= 0) return
  offset.value = Math.max(0, offset.value - PAGE_SIZE)
  void loadEntries(false)
}

function goNextPage(): void {
  if (offset.value + PAGE_SIZE >= total.value) return
  offset.value += PAGE_SIZE
  void loadEntries(false)
}

function formatTimestamp(raw: string): string {
  const trimmed = (raw || '').trim()
  if (!trimmed) return '—'
  const dt = new Date(trimmed)
  if (Number.isNaN(dt.getTime())) return trimmed
  const dateLocale = locale.value.startsWith('en') ? 'en-US' : 'es-ES'
  return dt.toLocaleString(dateLocale, {
    dateStyle: 'short',
    timeStyle: 'medium',
  })
}

function formatEventLabel(eventType: string): string {
  const key = `securityAudit.event.${eventType}` as MessageKey
  const translated = t(key)
  return translated === key ? eventType : translated
}

function formatSeverityLabel(sev: string): string {
  const normalized = (sev || '').toLowerCase()
  if (normalized === 'critical') return t('securityAudit.sevCritical')
  if (normalized === 'warning') return t('securityAudit.sevWarning')
  if (normalized === 'info') return t('securityAudit.sevInfo')
  return sev || 'info'
}

function severityBadgeClass(sev: string): string {
  const normalized = (sev || '').toLowerCase()
  if (normalized === 'critical') return 'border-red-300 bg-red-100 text-red-900'
  if (normalized === 'warning') return 'border-amber-300 bg-amber-100 text-amber-950'
  return 'border-slate-200 bg-slate-100 text-slate-700'
}

function prettyDetails(raw: string): string {
  const trimmed = (raw || '').trim()
  if (!trimmed) return '{}'
  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2)
  } catch {
    return trimmed
  }
}

const pageRange = computed(() => {
  if (total.value === 0 || entries.value.length === 0) {
    return { from: 0, to: 0 }
  }
  return {
    from: offset.value + 1,
    to: offset.value + entries.value.length,
  }
})
</script>

<template>
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    aria-labelledby="security-audit-modal-title"
    data-testid="security-audit-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
    @click.self="!exporting && emit('close')"
  >
    <div
      ref="modalRef"
      tabindex="-1"
      class="flex max-h-[90vh] w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl"
    >
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-3">
          <ShieldCheck class="h-6 w-6 shrink-0 text-tejon-emerald" aria-hidden="true" />
          <div>
            <h2 id="security-audit-modal-title" class="text-base font-bold">
              {{ t('securityAudit.title') }}
            </h2>
            <p class="text-xs text-slate-300">{{ t('securityAudit.subtitle') }}</p>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            data-testid="audit-export-csv-btn"
            :disabled="exporting || loading"
            class="inline-flex items-center gap-1.5 rounded-lg border border-white/20 bg-white/10 px-3 py-1.5 text-xs font-semibold text-white hover:bg-white/20 disabled:opacity-45"
            @click="handleExport('csv')"
          >
            <Download class="h-3.5 w-3.5" aria-hidden="true" />
            {{ exporting ? t('securityAudit.exporting') : t('securityAudit.exportCsvBtn') }}
          </button>
          <button
            type="button"
            data-testid="audit-export-json-btn"
            :disabled="exporting || loading"
            class="inline-flex items-center gap-1.5 rounded-lg border border-white/20 bg-white/10 px-3 py-1.5 text-xs font-semibold text-white hover:bg-white/20 disabled:opacity-45"
            @click="handleExport('json')"
          >
            <Download class="h-3.5 w-3.5" aria-hidden="true" />
            {{ exporting ? t('securityAudit.exporting') : t('securityAudit.exportJsonBtn') }}
          </button>
          <button
            type="button"
            data-testid="audit-close-x-btn"
            :disabled="exporting"
            :aria-label="t('common.close')"
            class="rounded-md p-1.5 text-slate-300 hover:bg-white/10 hover:text-white disabled:opacity-45"
            @click="emit('close')"
          >
            <X class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div class="space-y-3 border-b border-slate-200 bg-slate-50 px-6 py-3 text-xs">
        <!-- Hash chain integrity banner -->
        <div
          data-testid="audit-chain-status"
          class="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3.5 py-2.5"
          :class="
            verifyError
              ? 'border-red-300 bg-red-50 text-red-900'
              : verification && !verification.valid
                ? 'border-red-400 bg-red-50 text-red-950'
                : 'border-emerald-200 bg-emerald-50 text-emerald-950'
          "
        >
          <div class="flex items-start gap-2">
            <AlertOctagon
              v-if="verifyError || (verification && !verification.valid)"
              class="mt-0.5 h-4 w-4 shrink-0 text-red-600"
              aria-hidden="true"
            />
            <CheckCircle2 v-else class="mt-0.5 h-4 w-4 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
            <div>
              <p v-if="verifying && !verification" class="font-semibold">
                {{ t('securityAudit.chainChecking') }}
              </p>
              <p v-else-if="verifyError" class="font-semibold">
                {{ t('securityAudit.verifyError', { error: verifyError }) }}
              </p>
              <div
                v-else-if="verification && !verification.valid"
                data-testid="audit-chain-compromised"
              >
                <p class="font-bold">
                  {{
                    t('securityAudit.chainCompromised', {
                      seq: verification.first_broken_seq,
                      count: verification.total_entries,
                    })
                  }}
                </p>
                <p v-if="verification.detail" class="mt-0.5 font-mono text-[11px] opacity-80">
                  {{ verification.detail }}
                </p>
              </div>
              <div
                v-else-if="verification"
                data-testid="audit-chain-valid"
              >
                <p class="font-semibold">
                  {{ t('securityAudit.chainValid', { count: verification.total_entries }) }}
                </p>
                <p v-if="verification.detail" class="mt-0.5 font-mono text-[11px] opacity-80">
                  {{ verification.detail }}
                </p>
              </div>
            </div>
          </div>

          <button
            type="button"
            data-testid="audit-refresh-btn"
            :disabled="loading || verifying"
            class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100 disabled:opacity-45"
            @click="refreshAll"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loading || verifying }" aria-hidden="true" />
            {{ t('securityAudit.refreshBtn') }}
          </button>
        </div>

        <!-- Filters -->
        <form class="grid gap-2 sm:grid-cols-2 lg:grid-cols-5" @submit.prevent="loadEntries(true)">
          <label class="space-y-1">
            <span class="block text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              {{ t('securityAudit.filterEventLabel') }}
            </span>
            <select
              v-model="filters.event_type"
              data-testid="audit-filter-event-type"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @change="loadEntries(true)"
            >
              <option value="">{{ t('securityAudit.filterAllEvents') }}</option>
              <option v-for="evt in KNOWN_EVENT_TYPES" :key="evt" :value="evt">
                {{ formatEventLabel(evt) }}
              </option>
            </select>
          </label>

          <label class="space-y-1">
            <span class="block text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              {{ t('securityAudit.filterSeverityLabel') }}
            </span>
            <select
              v-model="filters.severity"
              data-testid="audit-filter-severity"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @change="loadEntries(true)"
            >
              <option value="">{{ t('securityAudit.filterAllSeverities') }}</option>
              <option value="info">{{ t('securityAudit.sevInfo') }}</option>
              <option value="warning">{{ t('securityAudit.sevWarning') }}</option>
              <option value="critical">{{ t('securityAudit.sevCritical') }}</option>
            </select>
          </label>

          <label class="space-y-1">
            <span class="block text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              {{ t('securityAudit.filterServerLabel') }}
            </span>
            <select
              v-model="filters.server_id"
              data-testid="audit-filter-server"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              @change="loadEntries(true)"
            >
              <option value="">{{ t('securityAudit.filterAllServers') }}</option>
              <option v-for="srv in servers" :key="srv.id" :value="srv.id">
                {{ srv.name }}
              </option>
            </select>
          </label>

          <label class="space-y-1 lg:col-span-2">
            <span class="block text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              {{ t('securityAudit.filterSearchLabel') }}
            </span>
            <div class="flex gap-1.5">
              <div class="relative flex-1">
                <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
                <input
                  v-model="filters.search"
                  type="text"
                  data-testid="audit-filter-search"
                  :placeholder="t('securityAudit.filterSearchPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
                  @input="loadEntries(true)"
                />
              </div>
              <button
                type="button"
                data-testid="audit-clear-filters-btn"
                class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100"
                @click="clearFilters"
              >
                {{ t('securityAudit.clearFiltersBtn') }}
              </button>
            </div>
          </label>
        </form>

        <p
          v-if="exportNotice"
          role="status"
          data-testid="audit-export-notice"
          class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs font-medium text-emerald-900"
        >
          {{ exportNotice }}
        </p>

        <p
          v-if="error"
          role="alert"
          class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800"
        >
          {{ error }}
        </p>
      </div>

      <div class="flex-1 overflow-y-auto px-6 py-4 text-xs">
        <p v-if="loading" class="py-8 text-center text-slate-500">
          {{ t('securityAudit.loading') }}
        </p>

        <p v-else-if="entries.length === 0" class="rounded-xl border border-dashed border-slate-300 bg-slate-50 py-10 text-center text-slate-500">
          {{ t('securityAudit.empty') }}
        </p>

        <div v-else class="space-y-2">
          <article
            v-for="entry in entries"
            :key="entry.id || entry.seq"
            :data-testid="`audit-entry-row-${entry.seq}`"
            class="rounded-xl border border-slate-200 bg-white p-3 shadow-sm"
          >
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="min-w-0 space-y-1">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-mono text-[11px] font-bold text-slate-500">#{{ entry.seq }}</span>
                  <span
                    class="rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase"
                    :class="severityBadgeClass(entry.severity)"
                  >
                    {{ formatSeverityLabel(entry.severity) }}
                  </span>
                  <span class="rounded bg-slate-100 px-2 py-0.5 font-semibold text-tejon-navy">
                    {{ formatEventLabel(entry.event_type) }}
                  </span>
                  <span class="font-mono text-[10px] text-slate-400">
                    {{ entry.event_type }}
                  </span>
                </div>
                <p class="font-medium text-slate-800">{{ entry.summary }}</p>
                <div class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-slate-500">
                  <span>{{ formatTimestamp(entry.occurred_at) }}</span>
                  <span v-if="entry.actor_os">· {{ t('securityAudit.colActor') }}: <strong class="font-mono text-slate-700">{{ entry.actor_os }}</strong></span>
                  <span v-if="entry.server_name || entry.server_id">
                    · {{ t('securityAudit.colTarget') }}: <strong class="text-slate-700">{{ entry.server_name || entry.server_id }}</strong>
                    <span v-if="entry.database_name"> / {{ entry.database_name }}</span>
                  </span>
                  <span v-if="entry.workspace_id">· {{ t('securityAudit.workspaceLabel') }} {{ entry.workspace_id }}</span>
                </div>
              </div>
            </div>

            <details
              :data-testid="`audit-entry-details-${entry.seq}`"
              class="group mt-2 rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-1.5"
            >
              <summary class="flex cursor-pointer list-none items-center gap-1.5 text-[11px] font-semibold text-slate-600 hover:text-tejon-navy">
                <ChevronRight class="h-3.5 w-3.5 shrink-0 text-slate-400 group-open:rotate-90 motion-safe:transition-transform" />
                <span>{{ t('securityAudit.detailsToggle') }}</span>
              </summary>
              <div class="mt-2 space-y-1.5 border-t border-slate-200 pt-2">
                <pre class="max-h-40 overflow-auto rounded bg-slate-900 p-2.5 font-mono text-[11px] text-emerald-200"><code>{{ prettyDetails(entry.details_json) }}</code></pre>
                <p class="break-all font-mono text-[10px] text-slate-500">
                  {{ t('securityAudit.prevHashLabel') }}={{ entry.prev_hash }} · {{ t('securityAudit.hashLabel') }}={{ entry.entry_hash }}
                </p>
              </div>
            </details>
          </article>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-slate-50 px-6 py-3 text-xs">
        <span class="text-slate-600">
          {{ t('securityAudit.paginationSummary', { from: pageRange.from, to: pageRange.to, total }) }}
        </span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            data-testid="audit-prev-page-btn"
            :disabled="loading || offset <= 0"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-45"
            @click="goPrevPage"
          >
            {{ t('securityAudit.prevPage') }}
          </button>
          <button
            type="button"
            data-testid="audit-next-page-btn"
            :disabled="loading || offset + PAGE_SIZE >= total"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-45"
            @click="goNextPage"
          >
            {{ t('securityAudit.nextPage') }}
          </button>
          <button
            type="button"
            data-testid="audit-close-btn"
            :disabled="exporting"
            class="rounded-lg bg-tejon-navy px-3.5 py-1 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-45"
            @click="emit('close')"
          >
            {{ t('common.close') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
