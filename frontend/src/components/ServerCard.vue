<script setup lang="ts">
import { computed } from 'vue'
import {
  Activity,
  AlertOctagon,
  BookOpen,
  CheckCircle2,
  ChevronRight,
  Clock,
  FileCode2,
  HelpCircle,
  Network,
  Pause,
  Pencil,
  Play,
  Search,
  ShieldAlert,
  SlidersHorizontal,
  Sparkles,
  Square,
  Trash2,
  TriangleAlert,
  X,
} from 'lucide-vue-next'
import AuditResultPanel from './AuditResultPanel.vue'
import PolicyBanner from './PolicyBanner.vue'
import ServerScanStatusPanel from './ServerScanStatusPanel.vue'
import { useI18n } from '../i18n'
import type {
  AuditReport,
  ScanDoneEvent,
  ScanProgressEvent,
  ScanWarningEvent,
  ServerView,
} from '../types/api'
import { summarizeAuditReport } from '../utils/auditSummary'
import { markerBadgeClass, type MarkerType } from '../utils/markers'
import { formatSizeMB } from '../utils/storageSizing'

const props = defineProps<{
  server: ServerView
  report: AuditReport | null
  scriptText: string
  busy: boolean
  scanDisabled: boolean
  blockAmberOverride?: boolean
  requireTlsStrict?: boolean
  scanProgress?: ScanProgressEvent
  scanWarnings?: ScanWarningEvent[]
  lastScanDone?: ScanDoneEvent
  scanError?: string | null
  ephemeralPassword: string
  serverError?: string | null
  serverNotice?: string | null
  basketCount: number
  justAddedBasket: boolean
  expanded: boolean
  scriptExpanded: boolean
  serverNote?: string
  serverMarker?: MarkerType | ''
}>()

const emit = defineEmits<{
  (e: 'audit'): void
  (e: 'scan'): void
  (e: 'open-scan-options'): void
  (e: 'retry-failed-dbs', databases: string[]): void
  (e: 'review-failed-dbs', databases: string[]): void
  (e: 'pause-scan'): void
  (e: 'resume-scan'): void
  (e: 'cancel-scan'): void
  (e: 'edit'): void
  (e: 'delete'): void
  (e: 'add-basket'): void
  (e: 'open-logbook'): void
  (e: 'open-map'): void
  (e: 'open-explorer'): void
  (e: 'open-queries'): void
  (e: 'request-amber-override'): void
  (e: 'revoke-amber-override'): void
  (e: 'refresh-script'): void
  (e: 'open-help'): void
  (e: 'open-script'): void
  (e: 'dismiss-error'): void
  (e: 'dismiss-notice'): void
  (e: 'update:ephemeralPassword', value: string): void
  (e: 'update:expanded', value: boolean): void
}>()

const { locale, t } = useI18n()

function markerLabel(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return t('bookmarks.marker_critical')
    case 'important':
      return t('bookmarks.marker_important')
    case 'review':
      return t('bookmarks.marker_review')
    case 'deprecated':
      return t('bookmarks.marker_deprecated')
  }
}

const auditSummary = computed(() =>
  summarizeAuditReport(props.server.last_audit_status, props.report, t)
)

const versionLabel = computed(() =>
  [props.server.engine_version, props.server.engine_edition]
    .filter((v) => v && v.trim().length > 0)
    .join(' · ')
)

const lastScannedLabel = computed(() => {
  const trimmed = props.server.last_scanned_at?.trim() ?? ''
  if (!trimmed) return t('servers.noScans')
  const dt = new Date(trimmed)
  if (Number.isNaN(dt.getTime())) return t('servers.lastScanned', { date: trimmed })
  const dateLocale = locale.value.startsWith('en') ? 'en-US' : 'es-ES'
  return t('servers.lastScanned', {
    date: dt.toLocaleString(dateLocale, {
      dateStyle: 'short',
      timeStyle: 'short',
    }),
  })
})

const hasAuditSection = computed(() =>
  Boolean(props.server.last_audit_status || props.report || props.scriptText)
)

const detailsMetaLabel = computed(() => {
  if (auditSummary.value.rawCount === 0) return t('servers.detailsSummaryClean')
  return t('servers.detailsSummaryMeta', {
    groups: auditSummary.value.groups.length,
    raw: auditSummary.value.rawCount,
  })
})

function formatDateTime(raw?: string): string {
  const trimmed = raw?.trim() ?? ''
  if (!trimmed) return ''
  const dt = new Date(trimmed)
  if (Number.isNaN(dt.getTime())) return trimmed
  const dateLocale = locale.value.startsWith('en') ? 'en-US' : 'es-ES'
  return dt.toLocaleString(dateLocale, {
    dateStyle: 'short',
    timeStyle: 'short',
  })
}

const amberOverrideActive = computed(
  () => Boolean(props.server.ro_override_allowed) && !props.blockAmberOverride
)

const failedDatabases = computed<string[]>(() =>
  props.lastScanDone
    ? (props.lastScanDone.failed_databases ?? [])
    : (props.server.last_scan_failed_dbs ?? [])
)

const tlsPolicyNonCompliant = computed(() => {
  if (!props.requireTlsStrict) return false
  const tlsMode = props.server.tls_mode || 'true'
  return (tlsMode !== 'true' && tlsMode !== 'strict') || Boolean(props.server.trust_server_cert)
})

const amberExpiryLabel = computed(() => {
  const mode = (props.server.ro_override_mode ?? '').trim()
  const formatted = formatDateTime(props.server.ro_override_expires_at)
  if (mode === 'single_scan') {
    return formatted
      ? t('servers.amberExpirySingleScanCap', { date: formatted })
      : t('servers.amberExpirySingleScan')
  }
  if (formatted) {
    return t('servers.amberExpiryDate', { date: formatted })
  }
  return ''
})

const amberApprovedCodes = computed(() => {
  const codes = props.server.ro_override_audit_codes ?? []
  if (codes.length > 0) return codes
  return (props.report?.issues ?? [])
    .filter((i) => !i.severity || i.severity.toLowerCase() === 'amber')
    .map((i) => (i.message ? `${i.code}|${i.message}` : i.code))
})

function onDetailsToggle(event: Event): void {
  const el = event.target as HTMLDetailsElement | null
  if (el) {
    emit('update:expanded', el.open)
  }
}
</script>

<template>
  <article
    :data-testid="`server-card-${server.id}`"
    class="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm border-l-4"
    :class="{
      'border-l-tejon-emerald': server.last_audit_status === 'green',
      'border-l-amber-500': server.last_audit_status === 'amber',
      'border-l-red-500': server.last_audit_status === 'red',
      'border-l-slate-300': !server.last_audit_status,
    }"
  >
    <div class="space-y-3 p-4 sm:p-5">
      <!-- Zone A: Header + metadata + action buttons -->
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 space-y-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <h3 class="text-base font-bold text-tejon-navy">{{ server.name }}</h3>
            <span
              v-if="serverMarker"
              :data-testid="`server-marker-${server.id}`"
              class="rounded border px-2 py-0.5 text-[10px] font-bold"
              :class="markerBadgeClass(serverMarker)"
            >
              {{ markerLabel(serverMarker) }}
            </span>
            <span class="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold uppercase text-slate-700">
              {{ server.engine }}
            </span>

            <span
              class="rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
              :class="{
                'bg-emerald-100 text-emerald-800': server.last_audit_status === 'green',
                'bg-amber-100 text-amber-900': server.last_audit_status === 'amber',
                'bg-red-100 text-red-800': server.last_audit_status === 'red',
                'bg-slate-100 text-slate-600': !server.last_audit_status,
              }"
            >
              {{
                server.last_audit_status === 'green'
                  ? t('servers.auditGreen')
                  : server.last_audit_status === 'amber'
                    ? t('servers.auditAmber')
                    : server.last_audit_status === 'red'
                      ? t('servers.auditRed')
                      : t('servers.auditNone')
              }}
            </span>

            <span
              v-if="server.last_audit_status === 'amber' && blockAmberOverride"
              :data-testid="`amber-policy-blocked-badge-${server.id}`"
              class="rounded-full border border-red-300 bg-red-50 px-2.5 py-0.5 text-[11px] font-semibold text-red-900"
            >
              {{ t('servers.badgeAmberPolicyBlocked') }}
            </span>
            <span
              v-else-if="server.last_audit_status === 'amber' && amberOverrideActive"
              :data-testid="`amber-override-badge-${server.id}`"
              class="rounded-full border border-amber-400 bg-amber-100 px-2.5 py-0.5 text-[11px] font-semibold text-amber-950"
            >
              {{ t('servers.badgeAmberOverride') }}
            </span>
            <span
              v-else-if="server.last_audit_status === 'amber'"
              :data-testid="`approval-required-badge-${server.id}`"
              class="rounded-full border border-amber-300 bg-amber-50 px-2.5 py-0.5 text-[11px] font-semibold text-amber-900"
            >
              {{ t('servers.badgeApprovalRequired') }}
            </span>
            <span
              v-else-if="server.last_audit_status === 'red'"
              class="rounded-full border border-red-200 bg-red-50 px-2.5 py-0.5 text-[11px] font-semibold text-red-800"
            >
              {{ t('servers.badgePartialAvailable') }}
            </span>

            <span
              v-if="versionLabel"
              :data-testid="`version-badge-${server.id}`"
              class="rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-0.5 text-[11px] font-medium text-indigo-800"
            >
              {{ versionLabel }}
            </span>

            <span
              v-if="server.tls_mode === 'legacy_tls10'"
              :data-testid="`legacy-tls-badge-${server.id}`"
              class="rounded-full border border-amber-300 bg-amber-100 px-2.5 py-0.5 text-[11px] font-semibold text-amber-900"
            >
              {{ t('servers.tlsLegacyBadge') }}
            </span>
          </div>

          <p class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-slate-600">
            <span class="font-mono text-slate-700">{{ server.host }}{{ server.port > 0 ? ':' + server.port : '' }}</span>
            <span v-if="server.instance_name">· {{ t('servers.instance') }}: {{ server.instance_name }}</span>
            <span>· {{ t('servers.defaultDb') }}: {{ server.default_db || t('servers.defaultDbFallback') }}</span>
            <span>· {{ t('servers.user') }}: {{ server.username || server.auth_mode }}</span>
            <span v-if="server.database_count > 0">· {{ t('servers.catalogedDbs', { count: server.database_count }) }}</span>
            <span
              v-if="formatSizeMB(server.total_size_mb)"
              data-testid="server-total-size"
              :title="t('storage.serverTotalSizeTooltip')"
              class="rounded bg-slate-100 px-1.5 py-0 font-mono text-[11px] font-semibold text-slate-700"
            >{{ formatSizeMB(server.total_size_mb) }}</span>
            <span
              v-else-if="(server.unmeasured_db_count ?? 0) > 0"
              data-testid="server-total-size-unmeasured"
              class="rounded bg-slate-100 px-1.5 py-0 text-[11px] text-slate-500"
            >{{ t('storage.notMeasured') }}</span>
            <span
              v-if="(server.unmeasured_db_count ?? 0) > 0 && formatSizeMB(server.total_size_mb)"
              data-testid="server-unmeasured-count"
              class="text-[10px] text-amber-800"
            >({{ t('storage.unmeasuredCountHint', { count: server.unmeasured_db_count ?? 0 }) }})</span>
            <span aria-hidden="true">·</span>
            <span :data-testid="`last-scanned-${server.id}`" class="text-[11px] text-slate-500">
              {{ lastScannedLabel }}
            </span>
          </p>

          <p
            v-if="serverNote"
            :data-testid="`server-note-${server.id}`"
            class="flex items-center gap-1.5 text-[11px] text-slate-700"
          >
            <BookOpen class="h-3 w-3 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
            <span class="truncate">{{ serverNote }}</span>
          </p>

          <div
            v-if="server.database_count > 0 || server.last_scanned_at"
            class="flex flex-wrap items-center gap-1.5 pt-0.5 text-[11px]"
          >
            <button
              type="button"
              :data-testid="`server-open-map-${server.id}`"
              class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-700 hover:border-tejon-navy hover:bg-slate-100"
              @click="emit('open-map')"
            >
              <Network class="h-3 w-3 text-sky-700" aria-hidden="true" />
              {{ t('servers.quickOpenMap') }}
            </button>
            <button
              type="button"
              :data-testid="`server-open-explorer-${server.id}`"
              class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-700 hover:border-tejon-navy hover:bg-slate-100"
              @click="emit('open-explorer')"
            >
              <Search class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
              {{ t('servers.quickOpenExplorer') }}
            </button>
            <button
              type="button"
              :data-testid="`server-open-queries-${server.id}`"
              class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 font-medium text-slate-700 hover:border-tejon-navy hover:bg-slate-100"
              @click="emit('open-queries')"
            >
              <FileCode2 class="h-3 w-3 text-indigo-700" aria-hidden="true" />
              {{ t('servers.quickOpenQueries') }}
            </button>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            :data-testid="`audit-btn-${server.id}`"
            :disabled="busy || server.scanning"
            class="inline-flex items-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy transition hover:bg-slate-50 disabled:opacity-50"
            @click="emit('audit')"
          >
            <Activity class="h-3.5 w-3.5" />
            {{ t('servers.auditBtn') }}
          </button>

          <template v-if="!server.scanning">
            <button
              type="button"
              :data-testid="`scan-btn-${server.id}`"
              :disabled="scanDisabled"
              :title="server.last_audit_status === 'red' ? t('servers.scanPartialTitle') : undefined"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
              @click="emit('scan')"
            >
              <Play class="h-3.5 w-3.5" />
              {{ t('servers.scanBtn') }}
            </button>
            <button
              type="button"
              :data-testid="`scan-options-btn-${server.id}`"
              :disabled="scanDisabled"
              :title="t('servers.scanOptsBtnTitle')"
              :aria-label="t('servers.scanOptsBtnTitle')"
              class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark/40 bg-emerald-50/70 px-2.5 py-1.5 text-xs font-semibold text-tejon-emerald-dark transition hover:bg-emerald-100 disabled:cursor-not-allowed disabled:opacity-45"
              @click="emit('open-scan-options')"
            >
              <SlidersHorizontal class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
              <span>{{ t('servers.scanOptsBtnShort') }}</span>
            </button>
          </template>

          <template v-else>
            <button
              v-if="!scanProgress?.paused"
              type="button"
              :data-testid="`pause-btn-${server.id}`"
              class="inline-flex items-center gap-1.5 rounded-lg border border-amber-400 bg-amber-50 px-3 py-1.5 text-xs font-semibold text-amber-900 transition hover:bg-amber-100"
              @click="emit('pause-scan')"
            >
              <Pause class="h-3.5 w-3.5" />
              {{ t('servers.pauseBtn') }}
            </button>
            <button
              v-else
              type="button"
              :data-testid="`resume-btn-${server.id}`"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#07663E]"
              @click="emit('resume-scan')"
            >
              <Play class="h-3.5 w-3.5" />
              {{ t('servers.resumeBtn') }}
            </button>
            <button
              type="button"
              :data-testid="`cancel-btn-${server.id}`"
              class="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-red-700"
              @click="emit('cancel-scan')"
            >
              <Square class="h-3.5 w-3.5" />
              {{ t('common.cancel') }}
            </button>
          </template>

          <button
            type="button"
            :data-testid="`open-server-logbook-${server.id}`"
            class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
            @click="emit('open-logbook')"
          >
            <BookOpen class="h-3.5 w-3.5 text-tejon-navy" />
            {{ t('servers.openInLogbookBtn') }}
          </button>

          <button
            type="button"
            :data-testid="`add-server-basket-${server.id}`"
            class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark bg-white px-2.5 py-1.5 text-xs font-semibold text-tejon-emerald-dark transition hover:bg-emerald-50"
            @click="emit('add-basket')"
          >
            <Sparkles class="h-3.5 w-3.5" />
            {{ justAddedBasket ? `${t('common.addToContext')} (✓ ${basketCount})` : t('common.addToContext') }}
          </button>

          <button
            type="button"
            :disabled="busy || server.scanning"
            :aria-label="t('servers.editAria', { name: server.name })"
            class="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100 disabled:cursor-not-allowed disabled:opacity-45"
            :title="t('servers.editTitle')"
            @click="emit('edit')"
          >
            <Pencil class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            :data-testid="`delete-btn-${server.id}`"
            :disabled="busy || server.scanning"
            :aria-label="t('servers.deleteAria', { name: server.name })"
            class="rounded-lg border border-slate-200 p-1.5 text-red-600 hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-45"
            :title="t('servers.deleteTitle')"
            @click="emit('delete')"
          >
            <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      <!-- Zone B: Clear, separated status callouts -->
      <PolicyBanner
        v-if="tlsPolicyNonCompliant"
        :test-id="`tls-policy-blocked-${server.id}`"
        variant="red"
        role="alert"
        :message="t('servers.tlsPolicyNonCompliantBanner')"
      />

      <div
        v-if="serverError"
        role="alert"
        :data-testid="`server-error-${server.id}`"
        class="flex flex-wrap items-start justify-between gap-2 rounded-lg border border-red-300 bg-red-50 px-3.5 py-2.5 text-xs text-red-900"
      >
        <div class="flex items-start gap-2">
          <AlertOctagon class="mt-0.5 h-4 w-4 shrink-0 text-red-600" />
          <div>
            <p class="font-bold">{{ t('servers.statusErrorTitle') }}</p>
            <p class="mt-0.5 leading-relaxed">{{ serverError }}</p>
          </div>
        </div>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded border border-red-300 bg-white px-2 py-1 text-[11px] font-semibold text-red-800 hover:bg-red-100"
            @click="emit('open-help')"
          >
            <HelpCircle class="h-3 w-3" />
            {{ t('nav.help') }}
          </button>
          <button
            type="button"
            class="rounded p-1 text-red-700 hover:bg-red-100"
            :aria-label="t('servers.dismissError')"
            :title="t('servers.dismissError')"
            @click="emit('dismiss-error')"
          >
            <X class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div
        v-if="serverNotice"
        role="status"
        :data-testid="`server-notice-${server.id}`"
        class="flex items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50/75 px-3.5 py-2 text-xs text-emerald-900"
      >
        <span class="font-medium">{{ serverNotice }}</span>
        <button
          type="button"
          class="rounded p-0.5 text-emerald-700 hover:bg-emerald-100"
          :aria-label="t('servers.dismissError')"
          :title="t('servers.dismissError')"
          @click="emit('dismiss-notice')"
        >
          <X class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>

      <!-- Compliance / Approval / Partial / Pending callout -->
      <div
        v-if="server.last_audit_status === 'amber'"
        :data-testid="`approval-callout-${server.id}`"
        class="space-y-2.5 rounded-lg border p-3 text-xs text-amber-950"
        :class="
          amberOverrideActive
            ? 'border-amber-400 bg-amber-50/90'
            : 'border-amber-300 bg-amber-50/80'
        "
      >
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div class="flex items-start gap-2">
            <ShieldAlert v-if="amberOverrideActive" class="mt-0.5 h-4 w-4 shrink-0 text-amber-700" />
            <TriangleAlert v-else class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
            <div>
              <p class="font-bold">
                {{ amberOverrideActive ? t('servers.statusAmberActiveTitle') : t('servers.statusApprovalTitle') }}
              </p>
              <p v-if="amberOverrideActive && amberExpiryLabel" class="mt-0.5 text-[11px] font-semibold text-amber-900">
                {{ amberExpiryLabel }}
              </p>
              <p v-else-if="!amberOverrideActive" class="mt-0.5 text-[11px] leading-relaxed text-amber-900">
                {{ t('servers.statusApprovalDesc', { issues: auditSummary.rawCount }) }}
              </p>
            </div>
          </div>

          <div class="flex items-center gap-1.5">
            <button
              type="button"
              :data-testid="`open-script-btn-${server.id}`"
              class="inline-flex items-center gap-1 rounded border border-amber-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-800 hover:bg-amber-100/60"
              @click="emit('open-script')"
            >
              <FileCode2 class="h-3.5 w-3.5 text-tejon-navy" />
              {{ t('servers.openScriptBtn') }}
            </button>
            <button
              type="button"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
              @click="emit('open-help')"
            >
              <HelpCircle class="h-3.5 w-3.5 text-tejon-emerald-dark" />
              {{ t('nav.help') }}
            </button>
          </div>
        </div>

        <div
          v-if="amberOverrideActive"
          class="space-y-1.5 rounded-md border border-amber-300 bg-white/90 p-2.5 text-[11px] text-amber-950"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span v-if="server.ro_override_actor">
                <strong>{{ t('servers.amberActorLabel') }}</strong>
                <span class="ml-1 font-mono">{{ server.ro_override_actor }}</span>
              </span>
              <span v-if="server.ro_override_ticket">
                <strong>{{ t('servers.amberTicketLabel') }}</strong>
                <span class="ml-1 font-mono">{{ server.ro_override_ticket }}</span>
              </span>
            </div>
            <button
              type="button"
              :data-testid="`revoke-amber-override-${server.id}`"
              :disabled="busy || server.scanning"
              class="rounded-md border border-amber-400 bg-amber-100 px-2.5 py-1 text-[11px] font-semibold text-amber-950 hover:bg-amber-200 disabled:cursor-not-allowed disabled:opacity-50"
              @click="emit('revoke-amber-override')"
            >
              {{ t('servers.amberRevokeBtn') }}
            </button>
          </div>

          <p v-if="server.ro_override_reason">
            <strong>{{ t('servers.amberReasonLabel') }}</strong> {{ server.ro_override_reason }}
          </p>

          <!-- Per-database findings can be hundreds; the full list stays in the audit detail below. -->
          <p v-if="amberApprovedCodes.length > 0" class="break-words font-mono text-[10px] text-amber-900">
            <strong>{{ t('servers.amberCodesLabel') }}</strong> {{ amberApprovedCodes.slice(0, 8).join(' · ') }}{{ amberApprovedCodes.length > 8 ? ` +${amberApprovedCodes.length - 8}` : '' }}
          </p>

          <p class="font-semibold text-red-900">
            {{ t('servers.amberAdHocBlockedNote') }}
          </p>
        </div>

        <div v-else class="space-y-2">
          <p
            v-if="server.ro_override_expired"
            :data-testid="`amber-expired-notice-${server.id}`"
            class="rounded-md border border-amber-300 bg-amber-100/70 px-2.5 py-1.5 text-[11px] font-medium text-amber-950"
          >
            {{ t('servers.amberExpiredNotice') }}
          </p>

          <p
            v-if="blockAmberOverride"
            :data-testid="`amber-policy-blocked-${server.id}`"
            class="rounded-md border border-red-300 bg-red-50 px-2.5 py-1.5 text-[11px] font-semibold text-red-900"
          >
            {{ t('servers.amberPolicyBlockedBanner') }}
          </p>

          <p
            v-else-if="!report"
            :data-testid="`amber-requires-audit-notice-${server.id}`"
            class="rounded-md border border-amber-300 bg-amber-100/70 px-2.5 py-1.5 text-[11px] font-medium text-amber-950"
          >
            {{ t('servers.amberRequiresAudit') }}
          </p>

          <div class="flex flex-wrap items-center justify-between gap-2">
            <button
              type="button"
              :data-testid="`request-amber-override-${server.id}`"
              :disabled="busy || server.scanning || blockAmberOverride || !report"
              :title="blockAmberOverride ? t('servers.amberPolicyBlockedBanner') : !report ? t('servers.amberRequiresAudit') : undefined"
              class="inline-flex items-center gap-1.5 rounded-lg border border-amber-400 bg-white px-3 py-1.5 text-xs font-semibold text-amber-950 transition hover:bg-amber-100 disabled:cursor-not-allowed disabled:opacity-50"
              @click="emit('request-amber-override')"
            >
              <ShieldAlert class="h-3.5 w-3.5 text-amber-700" aria-hidden="true" />
              {{ t('servers.amberRequestBtn') }}
            </button>
          </div>
        </div>
      </div>

      <div
        v-else-if="server.last_audit_status === 'green'"
        class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3.5 py-2.5 text-xs text-emerald-950"
      >
        <div class="flex items-center gap-2">
          <CheckCircle2 class="h-4 w-4 shrink-0 text-tejon-emerald-dark" />
          <span class="font-semibold">{{ t('servers.statusComplianceTitle') }}</span>
        </div>
        <span class="text-[11px] text-emerald-800">{{ auditSummary.actionHint }}</span>
      </div>

      <div
        v-else-if="server.last_audit_status === 'red'"
        class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50/70 px-3.5 py-2.5 text-xs text-red-950"
      >
        <div class="flex items-start gap-2">
          <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-red-600" />
          <div>
            <p class="font-bold">{{ t('servers.statusRedTitle') }}</p>
            <p v-if="auditSummary.actionHint" class="mt-0.5 text-[11px] text-red-800">
              {{ auditSummary.actionHint }}
            </p>
          </div>
        </div>
        <button
          type="button"
          :data-testid="`open-script-btn-${server.id}`"
          class="inline-flex items-center gap-1 rounded border border-red-300 bg-white px-2 py-1 text-[11px] font-semibold text-red-900 hover:bg-red-100/60"
          @click="emit('open-script')"
        >
          <FileCode2 class="h-3.5 w-3.5" />
          {{ t('servers.openScriptBtn') }}
        </button>
      </div>

      <div
        v-else
        class="flex items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2 text-xs text-slate-600"
      >
        <Clock class="h-4 w-4 shrink-0 text-slate-400" />
        <span>
          <strong class="text-slate-700">{{ t('servers.statusPendingTitle') }}:</strong>
          {{ t('servers.statusPendingDesc') }}
        </span>
      </div>

      <!-- Warnings callout -->
      <div
        v-if="report?.warnings?.length"
        data-testid="audit-warnings-list"
        class="rounded-lg border border-amber-200 bg-amber-50/60 px-3.5 py-2.5 text-xs text-amber-950"
      >
        <p class="flex items-center gap-1.5 font-bold text-amber-900">
          <TriangleAlert class="h-3.5 w-3.5 text-amber-600" />
          {{ t('servers.statusWarningsTitle', { count: report.warnings.length }) }}
        </p>
        <ul class="mt-1 max-h-40 list-disc space-y-0.5 overflow-y-auto pl-5 text-[11px]">
          <li v-for="(warn, idx) in report.warnings" :key="`warn-${idx}`">
            {{ warn }}
          </li>
        </ul>
      </div>

      <!-- Ephemeral password input -->
      <div
        v-if="!server.save_password && server.auth_mode !== 'windows_sspi'"
        class="flex flex-wrap items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs"
      >
        <label :for="`ephemeral-${server.id}`" class="font-medium text-slate-700">
          {{ t('servers.ephemeralLabel') }}
        </label>
        <input
          :id="`ephemeral-${server.id}`"
          :value="ephemeralPassword"
          type="password"
          class="w-56 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
          :placeholder="t('servers.ephemeralPlaceholder')"
          @input="emit('update:ephemeralPassword', ($event.target as HTMLInputElement).value)"
        />
      </div>

      <ServerScanStatusPanel
        :server="server"
        :scan-progress="scanProgress"
        :scan-warnings="scanWarnings"
        :last-scan-done="lastScanDone"
        :scan-error="scanError"
        :failed-databases="failedDatabases"
        :scan-disabled="scanDisabled"
        @retry-failed-dbs="emit('retry-failed-dbs', $event)"
        @review-failed-dbs="emit('review-failed-dbs', $event)"
      />

      <!-- Zone C: Collapsible audit & script disclosure -->
      <details
        v-if="hasAuditSection"
        :open="expanded"
        :data-testid="`server-details-${server.id}`"
        class="group rounded-lg border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-xs"
        @toggle="onDetailsToggle"
      >
        <summary class="flex cursor-pointer list-none flex-wrap items-center justify-between gap-2 font-semibold text-tejon-navy">
          <span class="flex items-center gap-1.5">
            <ChevronRight class="h-4 w-4 shrink-0 text-slate-500 group-open:rotate-90 motion-safe:transition-transform" />
            <span>{{ t('servers.detailsSummary') }}</span>
          </span>
          <span class="text-[11px] font-normal text-slate-500">
            {{ detailsMetaLabel }}
          </span>
        </summary>
        <div class="mt-3 border-t border-slate-200/80 pt-3">
          <AuditResultPanel
            :server-id="server.id"
            :status="server.last_audit_status"
            :report="report"
            :script-text="scriptText"
            :ro-override-allowed="server.ro_override_allowed"
            :embedded-in-card="true"
            :script-expanded="scriptExpanded"
            @refresh-script="emit('refresh-script')"
            @open-help="emit('open-help')"
          />
        </div>
      </details>
    </div>
  </article>
</template>
