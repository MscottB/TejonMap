<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, Copy, HelpCircle, ShieldAlert, ShieldCheck, TriangleAlert } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { AuditReport, AuditStatus } from '../types/api'
import { summarizeAuditReport } from '../utils/auditSummary'

const props = defineProps<{
  serverId: string
  status: AuditStatus
  report: AuditReport | null
  scriptText: string
  roOverrideAllowed: boolean
}>()

const emit = defineEmits<{
  (e: 'toggle-override', allowed: boolean): void
  (e: 'refresh-script'): void
  (e: 'open-help'): void
}>()

const { t } = useI18n()
const copied = ref(false)

const summary = computed(() => summarizeAuditReport(props.status, props.report, t))

async function copyScript(): Promise<void> {
  if (!props.scriptText) return
  try {
    await navigator.clipboard.writeText(props.scriptText)
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    copied.value = false
  }
}
</script>

<template>
  <div
    v-if="status || report || scriptText"
    :data-testid="`audit-panel-${serverId}`"
    class="mt-4 space-y-3 rounded-lg border p-3.5 text-xs"
    :class="{
      'border-emerald-200 bg-emerald-50/60': status === 'green',
      'border-amber-300 bg-amber-50/70': status === 'amber',
      'border-red-300 bg-red-50/70': status === 'red',
      'border-slate-200 bg-slate-50': !status,
    }"
  >
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex items-center gap-2 font-semibold">
        <ShieldCheck v-if="status === 'green'" class="h-4 w-4 text-tejon-emerald" />
        <TriangleAlert v-else-if="status === 'amber'" class="h-4 w-4 text-amber-600" />
        <ShieldAlert v-else-if="status === 'red'" class="h-4 w-4 text-red-600" />
        <span>
          {{
            status === 'green'
              ? t('audit.bannerGreen')
              : status === 'amber'
                ? t('audit.bannerAmber')
                : status === 'red'
                  ? t('audit.bannerRed')
                  : t('audit.bannerDefault')
          }}
        </span>
      </div>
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
          class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('refresh-script')"
        >
          {{ t('audit.refreshScriptBtn') }}
        </button>
      </div>
    </div>

    <div
      v-if="status"
      data-testid="audit-plain-summary"
      class="rounded-md border border-black/10 bg-white/85 px-3 py-2.5 text-slate-800 space-y-1.5"
    >
      <p class="font-medium leading-relaxed">{{ summary.headline }}</p>

      <ul v-if="summary.groups.length > 0" class="space-y-1 pt-0.5">
        <li
          v-for="group in summary.groups"
          :key="group.category"
          class="rounded border border-slate-200/90 bg-slate-50/70 px-2.5 py-1.5"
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

      <p v-if="summary.actionHint" class="pt-0.5 text-[11px] font-medium text-slate-700">
        {{ summary.actionHint }}
      </p>
    </div>

    <details
      v-if="summary.rawCount > 0"
      data-testid="audit-raw-details"
      class="rounded border border-black/10 bg-white/70 px-2.5 py-1.5"
    >
      <summary class="cursor-pointer font-semibold text-slate-600 hover:text-slate-900">
        {{ t('auditSummary.rawDetailsToggle', { count: summary.rawCount }) }}
      </summary>
      <ul class="mt-2 space-y-1.5">
        <li
          v-for="(issue, idx) in summary.rawIssues"
          :key="`${issue.code}-${idx}`"
          class="rounded border border-slate-200 bg-white px-2.5 py-1.5"
        >
          <div class="font-semibold text-slate-800">
            [{{ issue.code }}] {{ issue.message }}
          </div>
          <div v-if="issue.detail" class="mt-0.5 text-slate-600">
            {{ issue.detail }}
          </div>
        </li>
      </ul>
    </details>

    <ul
      v-if="report?.warnings?.length"
      data-testid="audit-warnings-list"
      class="space-y-1 rounded border border-amber-200 bg-white/75 px-3 py-2 text-amber-900"
    >
      <li v-for="(warn, idx) in report.warnings" :key="`warn-${idx}`">
        ⚠ {{ warn }}
      </li>
    </ul>

    <div v-if="status === 'amber'" class="rounded-md border border-amber-300 bg-white/90 p-2.5">
      <label class="flex cursor-pointer items-start gap-2">
        <input
          type="checkbox"
          :checked="roOverrideAllowed"
          :data-testid="`ro-override-${serverId}`"
          class="mt-0.5 h-4 w-4 rounded border-amber-400 text-amber-600 focus:ring-amber-500"
          @change="emit('toggle-override', ($event.target as HTMLInputElement).checked)"
        />
        <span class="font-medium text-amber-950">
          {{ t('audit.overrideLabel') }}
        </span>
      </label>
    </div>

    <div v-if="scriptText" class="space-y-1.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <span class="font-semibold text-slate-700">{{ t('audit.scriptTitle') }}</span>
          <p class="text-[11px] text-slate-500">{{ t('audit.scriptPurpose') }}</p>
        </div>
        <button
          type="button"
          :data-testid="`copy-script-${serverId}`"
          class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="copyScript"
        >
          <Check v-if="copied" class="h-3.5 w-3.5 text-tejon-emerald" />
          <Copy v-else class="h-3.5 w-3.5" />
          {{ copied ? t('common.copied') : t('audit.copyScriptBtn') }}
        </button>
      </div>
      <pre class="max-h-40 overflow-auto rounded-md bg-slate-900 p-3 font-mono text-[11px] leading-relaxed text-emerald-200"><code>{{ scriptText }}</code></pre>
    </div>
  </div>
</template>
