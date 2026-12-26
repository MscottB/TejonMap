<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertTriangle, Check, Copy, ShieldAlert, X } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import {
  api,
  type AmberDurationMode,
  type AuditReport,
  type GrantAmberOverrideRequest,
  type ServerView,
} from '../types/api'

const props = withDefaults(
  defineProps<{
    open: boolean
    server: ServerView | null
    report: AuditReport | null
    scriptText?: string
    requireTicket?: boolean
    loading?: boolean
    error?: string | null
  }>(),
  {
    scriptText: '',
    requireTicket: false,
    loading: false,
    error: null,
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'submit', req: GrantAmberOverrideRequest): void
  (e: 'request-script', serverId: string): void
}>()

const { t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !props.loading,
  onClose: () => emit('close'),
})

const ISSUES_PAGE_SIZE = 25

const durationMode = ref<AmberDurationMode>('single_scan')
const ticketId = ref('')
const reason = ref('')
const confirmServerName = ref('')
const responsibilityAccepted = ref(false)
const copiedScript = ref(false)
const copyError = ref<string | null>(null)
const showAllIssues = ref(false)
const findingsChanged = ref(false)

const findingsSignature = computed(() => {
  const issues = props.report?.issues ?? []
  return issues
    .map((iss) => `${(iss.severity ?? '').toLowerCase()}|${iss.code}|${iss.database ?? ''}|${iss.message}`)
    .sort()
    .join('\n')
})

function resetForm(): void {
  durationMode.value = 'single_scan'
  ticketId.value = ''
  reason.value = ''
  confirmServerName.value = ''
  responsibilityAccepted.value = false
  copiedScript.value = false
  copyError.value = null
  showAllIssues.value = false
  findingsChanged.value = false
}

watch(
  () => [props.open, props.server?.id] as const,
  ([isOpen]) => {
    if (isOpen) {
      resetForm()
      if (props.server && !props.scriptText && !props.report?.recommended_ro_script) {
        emit('request-script', props.server.id)
      }
    }
  },
  { immediate: true }
)

watch(findingsSignature, (next, prev) => {
  if (!props.open || prev === undefined || next === prev) return
  if (responsibilityAccepted.value || confirmServerName.value.length > 0) {
    findingsChanged.value = true
  }
  responsibilityAccepted.value = false
  confirmServerName.value = ''
})

const reasonRuneCount = computed(() => [...reason.value.trim()].length)
const ticketRuneCount = computed(() => [...ticketId.value.trim()].length)

const hasVerifiableAmberFindings = computed(() => {
  if (!props.report || props.report.status !== 'amber') return false
  const issues = props.report.issues ?? []
  if (issues.length === 0) return false
  return issues.some((iss) => !iss.severity || iss.severity.toLowerCase() === 'amber')
})

const displayIssues = computed(() => {
  const issues = props.report?.issues ?? []
  const amberOnly = issues.filter((iss) => !iss.severity || iss.severity.toLowerCase() === 'amber')
  return amberOnly.length > 0 ? amberOnly : issues
})

const visibleIssues = computed(() =>
  showAllIssues.value ? displayIssues.value : displayIssues.value.slice(0, ISSUES_PAGE_SIZE)
)

const nameMatches = computed(() => {
  const expected = props.server?.name.trim() ?? ''
  return expected.length > 0 && confirmServerName.value.trim() === expected
})

const nameCaseMismatch = computed(() => {
  const expected = props.server?.name.trim() ?? ''
  const typed = confirmServerName.value.trim()
  return typed.length > 0 && !nameMatches.value && typed.toLowerCase() === expected.toLowerCase()
})

const ticketValid = computed(() => {
  if (ticketRuneCount.value > 64) return false
  if (props.requireTicket && ticketRuneCount.value === 0) return false
  return true
})

const reasonValid = computed(() => reasonRuneCount.value >= 8 && reasonRuneCount.value <= 500)

const missingRequirements = computed(() => {
  const missing: string[] = []
  if (!hasVerifiableAmberFindings.value) missing.push(t('amberModal.missingItemAudit'))
  if (props.requireTicket && ticketRuneCount.value === 0) missing.push(t('amberModal.missingItemTicket'))
  if (!reasonValid.value) missing.push(t('amberModal.missingItemReason'))
  if (!responsibilityAccepted.value) missing.push(t('amberModal.missingItemResponsibility'))
  if (!nameMatches.value) missing.push(t('amberModal.missingItemName'))
  return missing
})

const canSubmit = computed(
  () =>
    Boolean(props.server) &&
    !props.loading &&
    hasVerifiableAmberFindings.value &&
    responsibilityAccepted.value &&
    nameMatches.value &&
    reasonValid.value &&
    ticketValid.value
)

const effectiveScript = computed(
  () => (props.scriptText || props.report?.recommended_ro_script || '').trim()
)

async function copyRoScript(): Promise<void> {
  copyError.value = null
  let sql = effectiveScript.value
  if (!sql && props.server) {
    try {
      sql = (await api.getReadOnlyScript(props.server.id)).trim()
    } catch (err) {
      copyError.value = err instanceof Error ? err.message : String(err)
      return
    }
  }
  if (!sql) return
  try {
    if (!navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(sql)
    copiedScript.value = true
    setTimeout(() => {
      copiedScript.value = false
    }, 1800)
  } catch {
    copiedScript.value = false
    copyError.value = t('common.clipboardCopyFailed')
  }
}

function handleSubmit(): void {
  if (!props.server || !canSubmit.value) return
  emit('submit', {
    server_id: props.server.id,
    confirm_server_name: confirmServerName.value.trim(),
    duration_mode: durationMode.value,
    reason: reason.value.trim(),
    ticket_id: ticketId.value.trim(),
    responsibility_accepted: responsibilityAccepted.value,
  })
}
</script>

<template>
  <div
    v-if="open && server"
    role="dialog"
    aria-modal="true"
    aria-labelledby="amber-override-modal-title"
    data-testid="amber-override-confirm-modal"
    class="fixed inset-0 z-[60] flex items-center justify-center bg-slate-950/75 p-4"
    @click.self="!loading && emit('close')"
  >
    <div
      ref="modalRef"
      tabindex="-1"
      class="max-h-[92vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-amber-300 bg-white shadow-2xl"
    >
      <div class="flex items-start justify-between gap-3 border-b border-amber-200 bg-amber-950 px-5 py-4 text-white">
        <div class="flex items-start gap-2.5">
          <ShieldAlert class="mt-0.5 h-5 w-5 shrink-0 text-amber-300" aria-hidden="true" />
          <div>
            <h3 id="amber-override-modal-title" class="text-sm font-bold">
              {{ t('amberModal.title') }}
            </h3>
            <p class="mt-0.5 text-xs text-amber-100">
              {{ t('amberModal.intro', { name: server.name }) }}
            </p>
          </div>
        </div>
        <button
          type="button"
          :disabled="loading"
          :aria-label="t('common.close')"
          class="rounded p-1 text-amber-200 hover:bg-white/10 hover:text-white disabled:opacity-45"
          @click="emit('close')"
        >
          <X class="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      <form class="space-y-4 p-5 text-xs text-slate-700" @submit.prevent="handleSubmit">
        <div class="space-y-2">
          <p class="text-[11px] font-medium text-slate-600">
            {{
              t('servers.amberAuditDate', {
                date: report?.audited_at || t('common.unknownDate'),
              })
            }}
          </p>

          <div
            v-if="findingsChanged"
            role="alert"
            data-testid="amber-findings-changed-notice"
            class="rounded-lg border border-amber-400 bg-amber-100 px-3 py-2 text-[11px] font-medium text-amber-950"
          >
            {{ t('amberModal.findingsChangedNotice') }}
          </div>

          <div
            v-if="!hasVerifiableAmberFindings"
            role="alert"
            data-testid="amber-missing-findings-alert"
            class="rounded-lg border border-red-300 bg-red-50 px-3 py-2 text-[11px] font-medium text-red-900"
          >
            {{ t('amberModal.missingFindingsAlert') }}
          </div>

          <div v-if="displayIssues.length" class="space-y-1.5">
            <ul
              class="max-h-40 list-disc space-y-1 overflow-y-auto rounded-lg border border-amber-200 bg-amber-50 p-3 pl-6 text-[11px] text-amber-950"
            >
              <li v-for="(issue, idx) in visibleIssues" :key="`amber-issue-${idx}`">
                <strong>[{{ issue.code }}]</strong> {{ issue.message }}
              </li>
            </ul>
            <button
              v-if="!showAllIssues && displayIssues.length > ISSUES_PAGE_SIZE"
              type="button"
              data-testid="amber-issues-show-all"
              class="rounded border border-amber-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-amber-900 hover:bg-amber-50"
              @click="showAllIssues = true"
            >
              {{ t('amberModal.showAllIssues', { count: displayIssues.length }) }}
            </button>
          </div>
        </div>

        <div class="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2.5 text-[11px] text-red-900">
          <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-red-600" aria-hidden="true" />
          <p class="font-semibold leading-relaxed">{{ t('amberModal.adHocWarning') }}</p>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2.5">
          <p class="max-w-sm text-[11px] leading-snug text-emerald-950">
            {{ t('amberModal.scriptHint') }}
          </p>
          <button
            type="button"
            data-testid="amber-copy-ro-script-btn"
            class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-300 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-emerald-900 hover:bg-emerald-100"
            @click="copyRoScript"
          >
            <Check v-if="copiedScript" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            <Copy v-else class="h-3.5 w-3.5" />
            {{ copiedScript ? t('amberModal.scriptCopied') : t('amberModal.copyScriptBtn') }}
          </button>
        </div>
        <p v-if="copyError" role="alert" data-testid="amber-copy-error" class="text-[11px] text-red-700">{{ copyError }}</p>

        <fieldset class="space-y-1.5">
          <legend class="font-semibold text-tejon-navy">{{ t('amberModal.durationLabel') }}</legend>
          <div class="grid gap-1.5 sm:grid-cols-3">
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-2 text-[11px]"
              :class="durationMode === 'single_scan' ? 'border-amber-500 bg-amber-50 font-semibold text-amber-950' : 'border-slate-200 bg-white'"
            >
              <input
                v-model="durationMode"
                type="radio"
                name="amber-duration"
                value="single_scan"
                data-testid="amber-duration-single_scan"
                class="text-amber-700 focus:ring-amber-600"
              />
              <span>{{ t('amberModal.durationSingleScan') }}</span>
            </label>
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-2 text-[11px]"
              :class="durationMode === '24h' ? 'border-amber-500 bg-amber-50 font-semibold text-amber-950' : 'border-slate-200 bg-white'"
            >
              <input
                v-model="durationMode"
                type="radio"
                name="amber-duration"
                value="24h"
                data-testid="amber-duration-24h"
                class="text-amber-700 focus:ring-amber-600"
              />
              <span>{{ t('amberModal.duration24h') }}</span>
            </label>
            <label
              class="flex cursor-pointer items-center gap-2 rounded-lg border px-2.5 py-2 text-[11px]"
              :class="durationMode === '7d' ? 'border-amber-500 bg-amber-50 font-semibold text-amber-950' : 'border-slate-200 bg-white'"
            >
              <input
                v-model="durationMode"
                type="radio"
                name="amber-duration"
                value="7d"
                data-testid="amber-duration-7d"
                class="text-amber-700 focus:ring-amber-600"
              />
              <span>{{ t('amberModal.duration7d') }}</span>
            </label>
          </div>
        </fieldset>

        <div class="space-y-1">
          <label for="amber-ticket-input" class="flex items-center justify-between font-semibold text-tejon-navy">
            <span>
              {{ t('amberModal.ticketLabel') }}
              <span :class="requireTicket ? 'text-red-700' : 'font-normal text-slate-500'">
                {{ requireTicket ? t('amberModal.ticketRequiredTag') : t('amberModal.ticketOptionalTag') }}
              </span>
            </span>
            <span class="font-mono text-[10px] text-slate-400">{{ t('amberModal.charCounter', { count: ticketRuneCount, max: 64 }) }}</span>
          </label>
          <input
            id="amber-ticket-input"
            v-model="ticketId"
            type="text"
            maxlength="64"
            data-testid="amber-ticket-input"
            :placeholder="t('amberModal.ticketPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs focus:border-amber-600 focus:outline-none"
          />
          <p v-if="requireTicket && ticketRuneCount === 0" class="text-[11px] text-red-700">
            {{ t('amberModal.ticketRequiredHint') }}
          </p>
        </div>

        <div class="space-y-1">
          <label for="amber-reason-input" class="flex items-center justify-between font-semibold text-tejon-navy">
            <span>{{ t('amberModal.reasonLabel') }}</span>
            <span class="font-mono text-[10px]" :class="reasonRuneCount < 8 ? 'text-amber-700' : 'text-slate-400'">
              {{ t('amberModal.charCounter', { count: reasonRuneCount, max: 500 }) }}
            </span>
          </label>
          <textarea
            id="amber-reason-input"
            v-model="reason"
            rows="2"
            maxlength="500"
            data-testid="amber-reason-input"
            :placeholder="t('amberModal.reasonPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs focus:border-amber-600 focus:outline-none"
          />
          <p v-if="reasonRuneCount > 0 && reasonRuneCount < 8" class="text-[11px] text-amber-800">
            {{ t('amberModal.reasonTooShortHint', { count: reasonRuneCount }) }}
          </p>
        </div>

        <label class="flex cursor-pointer items-start gap-2 rounded-lg border border-amber-200 bg-amber-50/70 p-3">
          <input
            v-model="responsibilityAccepted"
            type="checkbox"
            data-testid="amber-responsibility-checkbox"
            class="mt-0.5 h-4 w-4 rounded border-amber-400 text-amber-700 focus:ring-amber-600"
          />
          <span class="text-[11px] font-medium leading-relaxed text-amber-950">
            {{ t('amberModal.responsibilityCheckbox') }}
          </span>
        </label>

        <div class="space-y-1">
          <label for="amber-confirm-name-input" class="flex flex-wrap items-center gap-1.5 font-semibold text-tejon-navy">
            <span>{{ t('amberModal.confirmNameLabel', { name: server.name }) }}</span>
            <code class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-800">{{ server.name }}</code>
          </label>
          <input
            id="amber-confirm-name-input"
            v-model="confirmServerName"
            type="text"
            data-testid="amber-confirm-name-input"
            :placeholder="t('amberModal.confirmNamePlaceholder', { name: server.name })"
            class="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-mono text-xs focus:border-amber-600 focus:outline-none"
          />
          <p v-if="nameMatches" class="text-[11px] font-medium text-emerald-700">
            {{ t('amberModal.confirmNameMatchOk') }}
          </p>
          <p v-else-if="nameCaseMismatch" class="text-[11px] font-medium text-amber-800">
            {{ t('amberModal.confirmNameMismatchHint', { name: server.name }) }}
          </p>
        </div>

        <p
          v-if="!canSubmit && !loading && missingRequirements.length > 0"
          data-testid="amber-missing-requirements"
          class="rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2 text-[11px] text-amber-950"
        >
          {{ t('amberModal.missingSummaryPrefix', { items: missingRequirements.join(', ') }) }}
        </p>

        <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
          {{ error }}
        </p>

        <div class="flex justify-end gap-2 border-t border-slate-200 pt-3">
          <button
            type="button"
            data-testid="cancel-amber-override-btn"
            :disabled="loading"
            class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="confirm-amber-override-btn"
            :disabled="!canSubmit"
            class="rounded-lg bg-amber-800 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-amber-900 disabled:cursor-not-allowed disabled:opacity-45"
            @click="handleSubmit"
          >
            {{ loading ? t('amberModal.submittingBtn') : t('amberModal.confirmBtn') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
