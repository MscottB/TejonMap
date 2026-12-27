<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  Check,
  ChevronRight,
  Copy,
  HelpCircle,
  RefreshCw,
} from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { AuditReport, AuditStatus } from '../types/api'
import { summarizeAuditReport } from '../utils/auditSummary'

const props = withDefaults(
  defineProps<{
    serverId: string
    status: AuditStatus
    report: AuditReport | null
    scriptText: string
    roOverrideAllowed: boolean
    embeddedInCard?: boolean
    scriptExpanded?: boolean
  }>(),
  {
    embeddedInCard: false,
    scriptExpanded: false,
  }
)

const emit = defineEmits<{
  (e: 'refresh-script'): void
  (e: 'open-help'): void
}>()

const { t } = useI18n()
const copied = ref(false)
const scriptOpen = ref(props.scriptExpanded)

watch(
  () => props.scriptExpanded,
  (val) => {
    scriptOpen.value = val
  }
)

const summary = computed(() => summarizeAuditReport(props.status, props.report, t))

// Per-database findings reach the hundreds on big servers; render one page until asked for all.
const RAW_ISSUES_PAGE = 50
const showAllRaw = ref(false)
const visibleRawIssues = computed(() =>
  showAllRaw.value ? summary.value.rawIssues : summary.value.rawIssues.slice(0, RAW_ISSUES_PAGE)
)

const copyError = ref<string | null>(null)
async function copyScript(): Promise<void> {
  if (!props.scriptText) return
  copyError.value = null
  try {
    if (!navigator.clipboard?.writeText) {
      throw new Error(t('common.clipboardCopyFailed'))
    }
    await navigator.clipboard.writeText(props.scriptText)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    copied.value = false
    copyError.value = t('common.clipboardCopyFailed')
  }
}

function onScriptToggle(event: Event): void {
  const el = event.target as HTMLDetailsElement | null
  if (el) {
    scriptOpen.value = el.open
  }
}
</script>

<template>
  <div
    v-if="status || report || scriptText"
    :data-testid="`audit-panel-${serverId}`"
    class="space-y-3 text-xs"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <p v-if="status" class="font-medium leading-relaxed text-slate-800">
        {{ summary.headline }}
      </p>
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          :title="t('audit.helpTooltip')"
          data-testid="audit-help-btn"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('open-help')"
        >
          <HelpCircle class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('nav.help') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('refresh-script')"
        >
          <RefreshCw class="h-3 w-3" />
          {{ t('audit.refreshScriptBtn') }}
        </button>
      </div>
    </div>

    <p
      v-if="status"
      data-testid="audit-ro-account-note"
      class="rounded-lg border border-sky-200 bg-sky-50/70 px-3 py-2 text-[11px] leading-relaxed text-slate-700"
    >
      {{ t('audit.roAccountNote') }}
    </p>

    <div
      v-if="status && (summary.groups.length > 0 || summary.actionHint)"
      data-testid="audit-plain-summary"
      class="space-y-2 rounded-lg border border-slate-200 bg-white p-3 text-slate-800"
    >
      <ul v-if="summary.groups.length > 0" class="space-y-1.5">
        <li
          v-for="group in summary.groups"
          :key="group.category"
          class="rounded border border-slate-200/80 bg-slate-50/70 px-2.5 py-2"
        >
          <div class="font-semibold text-slate-800">
            {{ group.title }}
          </div>
          <p class="mt-0.5 text-[11px] text-slate-600">
            {{ group.explanation }}
          </p>
          <p v-if="group.examples.length > 0" class="mt-1 font-mono text-[10px] text-slate-500">
            {{ group.examples.join(' · ') }}
          </p>
        </li>
      </ul>

      <p v-if="summary.actionHint" class="text-[11px] font-medium text-slate-700">
        {{ summary.actionHint }}
      </p>
    </div>

    <details
      v-if="summary.rawCount > 0"
      data-testid="audit-raw-details"
      class="group rounded-lg border border-slate-200 bg-white px-3 py-2"
    >
      <summary class="flex cursor-pointer list-none items-center gap-1.5 font-semibold text-slate-600 hover:text-slate-900">
        <ChevronRight class="h-3.5 w-3.5 shrink-0 text-slate-400 group-open:rotate-90 motion-safe:transition-transform" />
        <span>{{ t('auditSummary.rawDetailsToggle', { count: summary.rawCount }) }}</span>
      </summary>
      <ul class="mt-2 max-h-72 space-y-1.5 overflow-y-auto pr-1">
        <li
          v-for="(issue, idx) in visibleRawIssues"
          :key="`${issue.code}-${idx}`"
          class="rounded border border-slate-200 bg-slate-50/60 px-2.5 py-1.5"
        >
          <div class="font-semibold text-slate-800">
            [{{ issue.code }}] {{ issue.message }}
          </div>
          <div v-if="issue.detail" class="mt-0.5 text-slate-600">
            {{ issue.detail }}
          </div>
        </li>
      </ul>
      <button
        v-if="!showAllRaw && summary.rawCount > RAW_ISSUES_PAGE"
        type="button"
        data-testid="audit-raw-show-all"
        class="mt-2 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
        @click="showAllRaw = true"
      >
        {{ t('auditSummary.rawShowAll', { count: summary.rawCount }) }}
      </button>
    </details>

    <template v-if="!embeddedInCard">
      <ul
        v-if="report?.warnings?.length"
        data-testid="audit-warnings-list"
        class="space-y-1 rounded border border-amber-200 bg-amber-50/70 px-3 py-2 text-amber-900"
      >
        <li v-for="(warn, idx) in report.warnings" :key="`warn-${idx}`">
          ⚠ {{ warn }}
        </li>
      </ul>
    </template>

    <details
      v-if="scriptText"
      :open="scriptOpen"
      :data-testid="`audit-script-details-${serverId}`"
      class="group rounded-lg border border-slate-200 bg-white px-3 py-2"
      @toggle="onScriptToggle"
    >
      <summary class="flex cursor-pointer list-none items-center justify-between gap-2 font-semibold text-slate-700 hover:text-tejon-navy">
        <span class="flex items-center gap-1.5">
          <ChevronRight class="h-3.5 w-3.5 shrink-0 text-slate-400 group-open:rotate-90 motion-safe:transition-transform" />
          <span>{{ t('audit.scriptDetailsSummary') }}</span>
        </span>
        <button
          type="button"
          :data-testid="`copy-script-${serverId}`"
          :aria-label="t('audit.copyScriptBtn')"
          :title="t('audit.copyScriptBtn')"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click.stop.prevent="copyScript"
        >
          <Check v-if="copied" class="h-3 w-3 text-tejon-emerald" />
          <Copy v-else class="h-3 w-3" />
          {{ copied ? t('common.copied') : t('audit.copyScriptBtn') }}
        </button>
      </summary>
      <div class="mt-2 space-y-2 border-t border-slate-100 pt-2">
        <p class="text-[11px] text-slate-500">{{ t('audit.scriptPurpose') }}</p>
        <pre class="max-h-40 overflow-auto rounded-md bg-slate-900 p-3 font-mono text-[11px] leading-relaxed text-emerald-200"><code>{{ scriptText }}</code></pre>
      </div>
    </details>
    <p v-if="copyError" role="alert" data-testid="audit-copy-error" class="rounded border border-red-200 bg-red-50 px-2.5 py-1.5 text-[11px] text-red-700">
      {{ copyError }}
    </p>
  </div>
</template>
