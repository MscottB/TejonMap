<script setup lang="ts">
import { AlertTriangle, FileCode2, Send, ShieldCheck, Sparkles } from 'lucide-vue-next'
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { api, getApi, type AIConfigView, type AskAIResult } from '../types/api'
import { isLoopbackAIUrl } from '../utils/aiPresets'
import { parseAnswerSegments, type LogbookNodeSelection } from '../utils/logbook'
import PolicyBanner from './PolicyBanner.vue'

const props = defineProps<{
  selected: LogbookNodeSelection | null
}>()

const appStore = useAppStore()
const enterprisePolicy = useEnterprisePolicy()
const { t } = useI18n()

const enforceHostRedaction = computed(() => enterprisePolicy.value.enforce_host_redaction)
const adHocDisabled = computed(() => enterprisePolicy.value.disable_adhoc_queries)
const remoteAIBlocked = computed(
  () =>
    enterprisePolicy.value.disable_remote_ai &&
    aiConfig.value.enabled &&
    !isLoopbackAIUrl(aiConfig.value.base_url)
)

const aiConfig = ref<AIConfigView>({
  enabled: false,
  provider_id: 'openai',
  base_url: '',
  model: '',
  has_api_key: false,
})
interface AskAIScopeSnapshot {
  scopeKey: string
  serverId: string
  databaseId: string
  databaseName: string
  label: string
}

interface ScopedAskAnswer {
  result: AskAIResult
  scope: AskAIScopeSnapshot
  askedQuestion: string
  editedWhileWaiting: boolean
}

const question = ref('')
const redactHosts = ref(true)
const asking = ref(false)
const askError = ref<string | null>(null)
const answersByScope = ref<Record<string, ScopedAskAnswer>>({})
const inFlightScopeKey = ref<string | null>(null)
let editedDuringInFlight = false

const currentScopeKey = computed(() =>
  props.selected ? `${props.selected.kind}|${props.selected.canonicalKey}` : 'global'
)

const activeAnswer = computed<ScopedAskAnswer | null>(
  () => answersByScope.value[currentScopeKey.value] ?? null
)
const result = computed<AskAIResult | null>(() => activeAnswer.value?.result ?? null)

const targetHost = computed(() => {
  const raw = aiConfig.value.base_url.trim()
  if (!raw) return '—'
  try {
    return new URL(raw).host || raw
  } catch {
    return raw
  }
})

const scopeSummary = computed(() =>
  props.selected
    ? t('logbook.askScopeNode', { scope: props.selected.label })
    : t('logbook.askScopeGlobal')
)

const answerSegments = computed(() => parseAnswerSegments(result.value?.answer ?? ''))

async function refreshAIConfig(): Promise<void> {
  const client = getApi()
  if (typeof client.getAIConfig !== 'function') return
  try {
    aiConfig.value = await client.getAIConfig()
  } catch {
    // Non-fatal in isolated mounts
  }
}

onMounted(() => {
  void refreshAIConfig()
})

onActivated(() => {
  void refreshAIConfig()
})

watch(
  () => appStore.showAISettingsModal,
  (open) => {
    if (!open) void refreshAIConfig()
  }
)

watch(
  () => [enforceHostRedaction.value, redactHosts.value] as const,
  ([enforced, current]) => {
    if (enforced && !current) {
      redactHosts.value = true
    }
  },
  { immediate: true }
)

watch(question, () => {
  if (asking.value) {
    editedDuringInFlight = true
  }
})

watch(currentScopeKey, () => {
  askError.value = null
})

async function submitQuestion(): Promise<void> {
  const q = question.value.trim()
  if (!q || asking.value || !aiConfig.value.enabled || remoteAIBlocked.value) return
  const effectiveRedactHosts = enforceHostRedaction.value || redactHosts.value
  const reqScope: AskAIScopeSnapshot = {
    scopeKey: currentScopeKey.value,
    serverId: props.selected?.serverId ?? '',
    databaseId: props.selected?.databaseId ?? '',
    databaseName: props.selected?.databaseName ?? '',
    label: props.selected?.label ?? '',
  }
  const selection = props.selected
    ? {
        server_ids: props.selected.kind === 'server' && props.selected.serverId ? [props.selected.serverId] : [],
        database_ids:
          props.selected.kind === 'database' && props.selected.databaseId ? [props.selected.databaseId] : [],
        object_ids:
          (props.selected.kind === 'object' || props.selected.kind === 'column') && props.selected.objectId
            ? [props.selected.objectId]
            : [],
        routine_ids:
          props.selected.kind === 'routine' && props.selected.routineId
            ? [props.selected.routineId]
            : [],
        link_ids: [],
        include_permissions: false,
        format: 'markdown' as const,
        redact_hosts: effectiveRedactHosts,
      }
    : undefined

  asking.value = true
  inFlightScopeKey.value = reqScope.scopeKey
  editedDuringInFlight = false
  askError.value = null
  try {
    const res = await api.askAIAboutCatalog({
      question: q,
      server_id: reqScope.serverId,
      database_id: reqScope.databaseId,
      selection,
      redact_hosts: effectiveRedactHosts,
    })
    answersByScope.value = {
      ...answersByScope.value,
      [reqScope.scopeKey]: {
        result: res,
        scope: reqScope,
        askedQuestion: q,
        editedWhileWaiting: editedDuringInFlight,
      },
    }
  } catch (err) {
    if (currentScopeKey.value === reqScope.scopeKey) {
      askError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    asking.value = false
    inFlightScopeKey.value = null
    editedDuringInFlight = false
  }
}

function openCodeAsQuery(sqlText: string): void {
  if (adHocDisabled.value) return
  const scope = activeAnswer.value?.scope
  appStore.openNewQueryDraft({
    serverId: scope?.serverId ?? '',
    databaseId: scope?.databaseId ?? '',
    databaseName: scope?.databaseName ?? '',
    title: scope?.label ? `IA: ${scope.label}` : 'IA: Consulta RO',
    sqlText,
  })
}
</script>

<template>
  <div data-testid="logbook-ask-ai-panel" class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm">
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div>
        <div class="flex items-center gap-2">
          <Sparkles class="h-4 w-4 text-tejon-emerald-dark" />
          <h4 class="text-sm font-bold text-tejon-navy">{{ t('logbook.askTitle') }}</h4>
        </div>
        <p class="mt-0.5 text-slate-600">{{ t('logbook.askSubtitle') }}</p>
      </div>
      <span class="rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px] font-medium text-slate-700">
        {{ scopeSummary }}
      </span>
    </div>

    <div
      v-if="!aiConfig.enabled"
      data-testid="ask-ai-disabled-banner"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-amber-950"
    >
      <span>{{ t('logbook.askDisabledHint') }}</span>
      <button
        type="button"
        class="rounded-md border border-amber-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-amber-950 hover:bg-amber-100"
        @click="appStore.showAISettingsModal = true"
      >
        {{ t('logbook.askOpenSettingsBtn') }}
      </button>
    </div>

    <PolicyBanner
      v-if="remoteAIBlocked"
      test-id="ask-ai-remote-policy-banner"
      :message="t('logbook.askRemotePolicyBanner', { host: targetHost })"
    >
      <button
        type="button"
        class="rounded-md border border-amber-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-amber-950 hover:bg-amber-100"
        @click="appStore.showAISettingsModal = true"
      >
        {{ t('logbook.askOpenSettingsBtn') }}
      </button>
    </PolicyBanner>

    <PolicyBanner
      v-if="adHocDisabled"
      test-id="ask-ai-adhoc-policy-banner"
      :message="t('logbook.askAdHocPolicyBanner')"
    />

    <PolicyBanner
      v-if="enforceHostRedaction"
      test-id="ask-ai-redaction-policy-banner"
      :message="t('logbook.askRedactionPolicyBanner')"
    />

    <div
      data-testid="ask-ai-privacy-notice"
      class="flex items-start gap-2 rounded-lg border px-3 py-2 text-[11px]"
      :class="redactHosts ? 'border-emerald-200 bg-emerald-50/70 text-emerald-950' : 'border-amber-300 bg-amber-50 text-amber-950'"
    >
      <ShieldCheck v-if="redactHosts" class="mt-0.5 h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
      <AlertTriangle v-else class="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-700" />
      <div class="space-y-0.5">
        <p>{{ t('context.aiTargetHostNotice', { host: targetHost }) }}</p>
        <p v-if="!redactHosts" class="font-semibold">
          {{ t('context.aiTargetHostUnredactedWarning', { host: targetHost }) }}
        </p>
      </div>
    </div>

    <label
      class="inline-flex items-center gap-2 text-[11px] font-medium text-slate-700"
      :class="enforceHostRedaction ? 'cursor-not-allowed opacity-75' : 'cursor-pointer'"
    >
      <input
        v-model="redactHosts"
        type="checkbox"
        :disabled="enforceHostRedaction"
        data-testid="ask-ai-redact-checkbox"
        class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald disabled:cursor-not-allowed"
      />
      <span>{{ t('logbook.askRedactHostsLabel') }}</span>
    </label>

    <textarea
      v-model="question"
      rows="3"
      data-testid="ask-ai-input"
      :placeholder="t('logbook.askPlaceholder')"
      class="w-full rounded-lg border border-slate-300 p-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
    />

    <div class="flex justify-end">
      <button
        type="button"
        data-testid="ask-ai-submit-btn"
        :disabled="asking || !question.trim() || !aiConfig.enabled || remoteAIBlocked"
        class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3.5 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
        @click="submitQuestion"
      >
        <Send class="h-3.5 w-3.5" />
        {{ asking ? t('logbook.askingBtn') : t('logbook.askBtn') }}
      </button>
    </div>

    <p v-if="askError" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-red-800">
      {{ askError }}
    </p>

    <div v-if="result" data-testid="ask-ai-answer" class="space-y-2.5 rounded-lg border border-slate-200 bg-slate-50 p-3">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-2 text-[11px]">
        <span class="font-bold text-tejon-navy">{{ t('logbook.askAnswerTitle') }}</span>
        <span class="text-slate-600">
          {{
            t('logbook.askPrivacyBar', {
              host: result.target_host || targetHost,
              anon: result.privacy_summary.hosts_anonymized ? t('context.stateOn') : t('context.stateOff'),
            })
          }}
        </span>
      </div>

      <p v-if="result.truncated" class="rounded border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900">
        {{ t('logbook.askTruncatedNotice') }}
      </p>

      <p
        v-if="activeAnswer?.editedWhileWaiting"
        data-testid="ask-ai-edited-hint"
        class="rounded border border-sky-200 bg-sky-50 px-2.5 py-1.5 text-[11px] text-sky-900"
      >
        {{ t('logbook.askEditedWhileWaitingNotice') }}
      </p>

      <div class="space-y-2">
        <template v-for="(seg, idx) in answerSegments" :key="`seg-${idx}`">
          <p v-if="seg.type === 'text'" class="whitespace-pre-wrap leading-relaxed text-slate-800">{{ seg.text }}</p>
          <div v-else class="overflow-hidden rounded-lg border border-slate-700 bg-slate-950 text-slate-100">
            <div class="flex items-center justify-between border-b border-slate-800 px-3 py-1.5 text-[11px]">
              <span class="font-mono uppercase text-slate-400">{{ seg.lang || 'sql' }}</span>
              <button
                type="button"
                :data-testid="`ask-ai-open-query-btn-${idx}`"
                :disabled="adHocDisabled"
                class="inline-flex items-center gap-1 rounded bg-tejon-emerald-dark px-2 py-0.5 text-[11px] font-semibold text-white hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
                @click="openCodeAsQuery(seg.text)"
              >
                <FileCode2 class="h-3 w-3" />
                {{ t('logbook.askOpenAsQueryBtn') }}
              </button>
            </div>
            <pre class="overflow-x-auto p-3 font-mono text-[11px]"><code>{{ seg.text }}</code></pre>
          </div>
        </template>
      </div>

      <div v-if="result.used?.length" class="border-t border-slate-200 pt-2 text-[11px] text-slate-600">
        <p class="font-semibold text-slate-700">{{ t('logbook.askUsedTitle', { count: result.used.length }) }}</p>
        <div class="mt-1 flex flex-wrap gap-1.5">
          <span
            v-for="item in result.used"
            :key="`${item.kind}-${item.id}`"
            class="rounded-full border border-slate-200 bg-white px-2 py-0.5 font-mono text-[10px] text-slate-700"
          >
            {{ item.kind }}: {{ item.label }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
