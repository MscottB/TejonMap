<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Bot, CheckCircle2, Eye, EyeOff, Loader2, RefreshCw, ShieldCheck, Trash2, Wifi, XCircle } from 'lucide-vue-next'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { AI_PRESET_MAP, AI_PROVIDER_PRESETS, isLoopbackAIUrl, isRemoteAIPreset } from '../utils/aiPresets'
import { api, type AIConnectionTestResult } from '../types/api'
import ConfirmDialog from './ConfirmDialog.vue'
import PolicyBanner from './PolicyBanner.vue'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()
const enterprisePolicy = useEnterprisePolicy()
const disableRemoteAI = computed(() => enterprisePolicy.value.disable_remote_ai)

const modalRef = ref<HTMLElement | null>(null)
const confirmDeleteKeyOpen = ref(false)
const deleteKeyError = ref<string | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !saving.value && !testing.value && !loadingModels.value && !deletingKey.value && !confirmDeleteKeyOpen.value,
  onClose: () => emit('close'),
})

const defaultPreset = AI_PRESET_MAP.openai!

const form = reactive({
  enabled: false,
  provider_id: 'openai',
  base_url: defaultPreset.baseUrl,
  model: defaultPreset.defaultModel,
  timeout_seconds: 120,
  response_language: 'auto',
  api_key: '',
})

const savedKeyProviders = ref<string[]>([])
const showApiKey = ref(false)
const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const loadingModels = ref(false)
const deletingKey = ref(false)
const error = ref<string | null>(null)
const notice = ref<string | null>(null)
const testResult = ref<AIConnectionTestResult | null>(null)
const discoveredModels = ref<string[]>([])

let testSeq = 0
let modelsSeq = 0

const activePreset = computed(() => AI_PRESET_MAP[form.provider_id] ?? AI_PRESET_MAP.custom ?? defaultPreset)
const currentUrlIsLoopback = computed(() => isLoopbackAIUrl(form.base_url))
const isEffectiveLocal = computed(
  () => activePreset.value.isLocal || (form.provider_id === 'custom' && currentUrlIsLoopback.value)
)
const remoteUrlBlocked = computed(() => disableRemoteAI.value && !currentUrlIsLoopback.value)
const saveBlockedByPolicy = computed(() => remoteUrlBlocked.value && form.enabled)
const hasApiKeyForSelected = computed(() => savedKeyProviders.value.includes(form.provider_id))
const baseUrlPlaceholder = computed(() =>
  activePreset.value.baseUrlPlaceholderKey ? t(activePreset.value.baseUrlPlaceholderKey) : activePreset.value.baseUrlPlaceholder
)
const apiKeyPlaceholder = computed(() =>
  activePreset.value.apiKeyPlaceholderKey ? t(activePreset.value.apiKeyPlaceholderKey) : activePreset.value.apiKeyPlaceholder
)
const privacyTargetHost = computed(() => {
  const raw = form.base_url.trim() || baseUrlPlaceholder.value
  try {
    return new URL(raw).host || raw
  } catch {
    return raw || '—'
  }
})
const suggestedModels = computed<string[]>(() => {
  const merged = new Set<string>(discoveredModels.value)
  for (const m of activePreset.value.suggestedModels) {
    merged.add(m)
  }
  return Array.from(merged)
})

function buildDraftPayload() {
  return {
    enabled: form.enabled,
    provider_id: form.provider_id,
    base_url: form.base_url.trim(),
    model: form.model.trim(),
    timeout_seconds: Number(form.timeout_seconds) || 120,
    response_language: form.response_language || 'auto',
  }
}

watch(
  () => props.open,
  async (isOpen) => {
    form.api_key = ''
    showApiKey.value = false
    if (!isOpen) {
      testSeq++
      modelsSeq++
      testing.value = false
      loadingModels.value = false
      return
    }
    loading.value = true
    error.value = null
    notice.value = null
    testResult.value = null
    discoveredModels.value = []
    try {
      const cfg = await api.getAIConfig()
      form.enabled = cfg.enabled
      const rawProvider = (cfg.provider_id || '').trim()
      const normalizedProvider =
        !rawProvider || rawProvider === 'default'
          ? 'openai'
          : rawProvider in AI_PRESET_MAP
            ? rawProvider
            : 'custom'
      form.provider_id = normalizedProvider
      const preset = AI_PRESET_MAP[normalizedProvider] ?? defaultPreset
      form.base_url = cfg.base_url || preset.baseUrl
      form.model = cfg.model || preset.defaultModel
      form.timeout_seconds = cfg.timeout_seconds && cfg.timeout_seconds > 0 ? cfg.timeout_seconds : 120
      form.response_language = cfg.response_language || 'auto'
      form.api_key = ''
      if (Array.isArray(cfg.saved_key_providers)) {
        savedKeyProviders.value = [...cfg.saved_key_providers]
      } else {
        savedKeyProviders.value = cfg.has_api_key ? [normalizedProvider] : []
      }
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  },
  { immediate: true }
)

function applyPreset(providerId: string): void {
  testSeq++
  modelsSeq++
  testing.value = false
  loadingModels.value = false
  form.provider_id = providerId
  const p = AI_PRESET_MAP[providerId]
  form.base_url = p?.baseUrl ?? ''
  form.model = p?.defaultModel ?? ''
  form.api_key = ''
  showApiKey.value = false
  testResult.value = null
  discoveredModels.value = []
  error.value = null
  notice.value = null
}

async function handleTestConnection(): Promise<void> {
  if (remoteUrlBlocked.value) return
  const seq = ++testSeq
  testing.value = true
  error.value = null
  notice.value = null
  try {
    const res = await api.testAIConnection(buildDraftPayload(), form.api_key)
    if (seq !== testSeq) return
    testResult.value = res
    if (Array.isArray(res.available_models) && res.available_models.length > 0) {
      discoveredModels.value = res.available_models
      const firstModel = res.available_models[0]
      if (!form.model.trim() && firstModel) {
        form.model = firstModel
      }
    }
  } catch (err) {
    if (seq === testSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === testSeq) {
      testing.value = false
    }
  }
}

async function handleDetectModels(): Promise<void> {
  if (remoteUrlBlocked.value) return
  const seq = ++modelsSeq
  loadingModels.value = true
  error.value = null
  notice.value = null
  try {
    const models = await api.listAIModels(buildDraftPayload(), form.api_key)
    if (seq !== modelsSeq) return
    discoveredModels.value = models ?? []
    const firstModel = discoveredModels.value[0]
    if (discoveredModels.value.length === 0) {
      notice.value = t('ai.modelsEmptyError')
    } else if (!form.model.trim() && firstModel) {
      form.model = firstModel
    }
  } catch (err) {
    if (seq === modelsSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === modelsSeq) {
      loadingModels.value = false
    }
  }
}

function requestDeleteSavedKey(): void {
  deleteKeyError.value = null
  confirmDeleteKeyOpen.value = true
}

async function handleDeleteSavedKey(): Promise<void> {
  deletingKey.value = true
  error.value = null
  deleteKeyError.value = null
  notice.value = null
  try {
    await api.deleteAIAPIKey(form.provider_id)
    savedKeyProviders.value = savedKeyProviders.value.filter((p) => p !== form.provider_id)
    form.api_key = ''
    confirmDeleteKeyOpen.value = false
    notice.value = t('ai.keyDeletedNotice')
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    deleteKeyError.value = msg
    error.value = msg
  } finally {
    deletingKey.value = false
  }
}

async function handleSave(): Promise<void> {
  if (saveBlockedByPolicy.value) return
  saving.value = true
  error.value = null
  notice.value = null
  try {
    await api.saveAIConfig(buildDraftPayload(), form.api_key)
    if (form.api_key.trim()) {
      form.api_key = ''
    }
    try {
      const updated = await api.getAIConfig()
      if (Array.isArray(updated.saved_key_providers)) {
        savedKeyProviders.value = [...updated.saved_key_providers]
      } else {
        savedKeyProviders.value = updated.has_api_key ? [form.provider_id] : []
      }
    } catch {
      // Keep local state if refresh fails after a successful save.
    }
    notice.value = t('ai.savedSuccess')
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="ai-settings-modal-title"
    data-testid="ai-settings-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
  >
    <form
      class="flex max-h-[90vh] w-full max-w-xl flex-col rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="handleSave"
    >
      <div class="flex items-center justify-between rounded-t-xl border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <Bot class="h-5 w-5 text-tejon-emerald" />
          <div>
            <div class="flex items-center gap-2">
              <h2 id="ai-settings-modal-title" class="text-base font-semibold">{{ t('ai.title') }}</h2>
              <span
                class="rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase"
                :class="form.enabled ? 'bg-emerald-500/20 text-emerald-200' : 'bg-white/10 text-slate-300'"
              >
                {{ form.enabled ? t('ai.statusEnabled') : t('ai.statusOffline') }}
              </span>
            </div>
            <p class="text-xs text-slate-300">{{ t('ai.subtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          :disabled="saving || testing || loadingModels || deletingKey"
          class="text-xs text-slate-300 hover:text-white disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="space-y-4 overflow-y-auto p-6 text-sm">
        <PolicyBanner
          v-if="disableRemoteAI"
          test-id="ai-remote-policy-banner"
          :message="t('ai.remotePolicyBanner')"
        />

        <div class="flex items-start gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2 text-xs text-emerald-900">
          <ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-tejon-emerald-dark" />
          <div class="space-y-0.5">
            <p>{{ t('ai.privacyNotice') }}</p>
            <p class="font-medium">{{ t('ai.privacyTargetHostNotice', { host: privacyTargetHost }) }}</p>
          </div>
        </div>

        <label
          for="ai-enabled-checkbox"
          class="flex cursor-pointer items-center justify-between rounded-lg border border-slate-200 bg-slate-50 p-3"
        >
          <div>
            <span class="font-semibold text-slate-800">{{ t('ai.enableLabel') }}</span>
            <p class="text-xs text-slate-500">{{ t('ai.enableHint') }}</p>
          </div>
          <input
            id="ai-enabled-checkbox"
            v-model="form.enabled"
            name="enabled"
            type="checkbox"
            data-testid="ai-enabled-checkbox"
            class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
        </label>

        <div>
          <div class="flex items-center justify-between">
            <label for="ai-provider-select" class="block text-xs font-semibold text-slate-700">
              {{ t('ai.providerLabel') }}
            </label>
            <span
              class="rounded-full px-2 py-0.5 text-[10px] font-semibold"
              :class="isEffectiveLocal ? 'bg-sky-50 text-sky-800' : 'bg-slate-100 text-slate-600'"
            >
              {{ isEffectiveLocal ? t('ai.badgeLocal') : t('ai.badgeCloud') }}
            </span>
          </div>
          <select
            id="ai-provider-select"
            name="provider_id"
            :value="form.provider_id"
            data-testid="ai-provider-select"
            class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            @change="applyPreset(($event.target as HTMLSelectElement).value)"
          >
            <option
              v-for="preset in AI_PROVIDER_PRESETS"
              :key="preset.id"
              :value="preset.id"
              :disabled="disableRemoteAI && isRemoteAIPreset(preset.id)"
            >
              {{ t(preset.labelKey) }}
            </option>
          </select>
        </div>

        <div>
          <label for="ai-base-url-input" class="block text-xs font-semibold text-slate-700">
            {{ t('ai.baseUrlLabel') }}
          </label>
          <input
            id="ai-base-url-input"
            v-model="form.base_url"
            name="base_url"
            type="url"
            autocorrect="off"
            autocapitalize="none"
            spellcheck="false"
            aria-describedby="ai-base-url-hint"
            data-testid="ai-base-url-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-mono focus:border-tejon-emerald focus:outline-none"
            :placeholder="baseUrlPlaceholder"
          />
          <p id="ai-base-url-hint" class="mt-1 text-[11px] text-slate-500">
            {{ activePreset.hintKey === 'ai.azureHint' ? t('ai.azureHint') : t('ai.baseUrlHint') }}
          </p>
          <PolicyBanner
            v-if="remoteUrlBlocked"
            test-id="ai-remote-url-warning"
            variant="red"
            role="alert"
            :message="t('ai.remotePolicyBlockedUrl', { url: form.base_url.trim() || '—' })"
            class="mt-2"
          />
        </div>

        <div>
          <div class="flex items-center justify-between gap-2">
            <label for="ai-model-input" class="block text-xs font-semibold text-slate-700">
              {{ t('ai.modelLabel') }}
            </label>
            <button
              type="button"
              data-testid="ai-load-models-btn"
              :disabled="loading || loadingModels || remoteUrlBlocked"
              class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
              @click="handleDetectModels"
            >
              <RefreshCw class="h-3 w-3" :class="loadingModels ? 'animate-spin' : ''" />
              {{ loadingModels ? t('ai.loadingModelsBtn') : t('ai.loadModelsBtn') }}
            </button>
          </div>
          <input
            id="ai-model-input"
            v-model="form.model"
            name="model"
            list="ai-model-suggestions"
            autocorrect="off"
            autocapitalize="none"
            spellcheck="false"
            data-testid="ai-model-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="activePreset.defaultModel || 'gpt-4o-mini'"
          />
          <datalist id="ai-model-suggestions">
            <option v-for="m in suggestedModels" :key="m" :value="m" />
          </datalist>

          <div v-if="discoveredModels.length > 0" data-testid="ai-discovered-models" class="mt-2 space-y-1">
            <p class="text-[11px] font-medium text-slate-600">
              {{ t('ai.modelsFoundCount', { count: discoveredModels.length }) }}
            </p>
            <div class="flex max-h-24 flex-wrap gap-1.5 overflow-y-auto pr-1">
              <button
                v-for="m in discoveredModels.slice(0, 12)"
                :key="m"
                type="button"
                class="rounded border px-2 py-0.5 font-mono text-[11px] transition"
                :class="
                  form.model === m
                    ? 'border-tejon-emerald-dark bg-emerald-50 font-semibold text-tejon-emerald-dark'
                    : 'border-slate-200 bg-slate-50 text-slate-700 hover:border-tejon-emerald'
                "
                @click="form.model = m"
              >
                {{ m }}
              </button>
            </div>
          </div>
        </div>

        <div>
          <div class="flex items-center justify-between gap-2">
            <label for="ai-apikey-input" class="block text-xs font-semibold text-slate-700">
              {{ t('ai.apiKeyLabel') }}
            </label>
            <button
              v-if="hasApiKeyForSelected"
              type="button"
              data-testid="ai-delete-key-btn"
              :disabled="deletingKey"
              class="inline-flex items-center gap-1 text-[11px] font-medium text-red-700 hover:underline disabled:opacity-50"
              @click="requestDeleteSavedKey"
            >
              <Trash2 class="h-3 w-3" />
              {{ t('ai.deleteKeyBtn') }}
            </button>
          </div>
          <div class="relative mt-1">
            <input
              id="ai-apikey-input"
              v-model="form.api_key"
              name="api_key"
              :type="showApiKey ? 'text' : 'password'"
              autocomplete="off"
              autocorrect="off"
              autocapitalize="none"
              spellcheck="false"
              data-testid="ai-apikey-input"
              class="w-full rounded-lg border border-slate-300 py-2 pl-3 pr-10 text-sm focus:border-tejon-emerald focus:outline-none"
              :placeholder="hasApiKeyForSelected ? t('ai.apiKeyStoredPlaceholder') : apiKeyPlaceholder"
            />
            <button
              type="button"
              data-testid="ai-toggle-key-btn"
              :aria-pressed="showApiKey"
              :aria-label="showApiKey ? t('ai.hideApiKeyAria') : t('ai.showApiKeyAria')"
              class="absolute inset-y-0 right-1.5 my-auto inline-flex h-7 w-7 items-center justify-center rounded text-slate-500 hover:bg-slate-100 hover:text-slate-700"
              @click="showApiKey = !showApiKey"
            >
              <EyeOff v-if="showApiKey" class="h-4 w-4" />
              <Eye v-else class="h-4 w-4" />
            </button>
          </div>
          <p v-if="hasApiKeyForSelected" class="mt-1 text-[11px] text-tejon-emerald-dark">
            {{ t('ai.apiKeyStoredHint') }}
          </p>
          <p v-else-if="!activePreset.requiresApiKey" class="mt-1 text-[11px] text-slate-500">
            {{ t('ai.keyOptionalHint') }}
          </p>
        </div>

        <details data-testid="ai-advanced-options" class="rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2">
          <summary class="cursor-pointer text-xs font-semibold text-slate-700">
            {{ t('ai.advancedTitle') }}
          </summary>
          <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label for="ai-response-lang-select" class="block text-xs font-medium text-slate-700">
                {{ t('ai.responseLangLabel') }}
              </label>
              <select
                id="ai-response-lang-select"
                v-model="form.response_language"
                data-testid="ai-response-lang-select"
                class="mt-1 w-full rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              >
                <option value="auto">{{ t('ai.responseLangAuto') }}</option>
                <option value="es">{{ t('ai.responseLangEs') }}</option>
                <option value="en">{{ t('ai.responseLangEn') }}</option>
              </select>
            </div>
            <div>
              <label for="ai-timeout-input" class="block text-xs font-medium text-slate-700">
                {{ t('ai.timeoutLabel') }}
              </label>
              <input
                id="ai-timeout-input"
                v-model.number="form.timeout_seconds"
                type="number"
                min="10"
                max="600"
                step="10"
                data-testid="ai-timeout-input"
                class="mt-1 w-full rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              />
              <p class="mt-1 text-[10px] text-slate-500">{{ t('ai.timeoutHint') }}</p>
            </div>
          </div>
        </details>

        <div
          v-if="testResult"
          role="status"
          aria-live="polite"
          data-testid="ai-test-result"
          class="rounded-lg border p-3 text-xs"
          :class="
            testResult.ok
              ? 'border-emerald-200 bg-emerald-50 text-emerald-950'
              : 'border-red-200 bg-red-50 text-red-900'
          "
        >
          <div class="flex items-start gap-2">
            <CheckCircle2 v-if="testResult.ok" class="mt-0.5 h-4 w-4 shrink-0 text-emerald-700" />
            <XCircle v-else class="mt-0.5 h-4 w-4 shrink-0 text-red-600" />
            <div class="min-w-0 flex-1 space-y-1">
              <div class="flex flex-wrap items-center justify-between gap-2 font-semibold">
                <span>{{ testResult.message }}</span>
                <span class="rounded bg-white/80 px-1.5 py-0.5 font-mono text-[10px]">
                  {{ t('ai.testLatency', { ms: testResult.latency_ms }) }}
                </span>
              </div>
              <p v-if="testResult.ok && testResult.model" class="text-[11px]">
                {{
                  testResult.model_verified
                    ? t('ai.testModelVerified', { model: testResult.model })
                    : t('ai.testModelUnverified')
                }}
              </p>
              <p v-if="testResult.hint" class="text-[11px] opacity-90">
                {{ testResult.hint }}
              </p>
            </div>
          </div>
        </div>

        <p v-if="error" role="alert" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">{{ error }}</p>
        <p v-if="notice" role="status" aria-live="polite" class="rounded-md bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
          {{ notice }}
        </p>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          data-testid="ai-test-btn"
          :disabled="loading || testing || saving || remoteUrlBlocked"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm font-medium text-tejon-navy hover:bg-slate-50 disabled:opacity-50"
          @click="handleTestConnection"
        >
          <Loader2 v-if="testing" class="h-4 w-4 animate-spin" />
          <Wifi v-else class="h-4 w-4 text-tejon-emerald-dark" />
          {{ testing ? t('ai.testingBtn') : t('ai.testBtn') }}
        </button>

        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="saving || testing || loadingModels || deletingKey"
            class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
            @click="emit('close')"
          >
            {{ t('common.close') }}
          </button>
          <button
            type="submit"
            data-testid="ai-save-btn"
            :disabled="loading || saving || saveBlockedByPolicy"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          >
            {{ saving ? t('common.saving') : t('ai.saveBtn') }}
          </button>
        </div>
      </div>
    </form>

    <ConfirmDialog
      :open="confirmDeleteKeyOpen"
      :title="t('ai.deleteKeyConfirmTitle')"
      :message="t('ai.deleteKeyConfirmMessage', { provider: t(activePreset.labelKey) })"
      :confirm-label="t('ai.deleteKeyBtn')"
      :loading="deletingKey"
      :error="deleteKeyError"
      variant="danger"
      test-id="confirm-delete-ai-key-dialog"
      confirm-test-id="confirm-delete-ai-key-btn"
      cancel-test-id="cancel-delete-ai-key-btn"
      @confirm="handleDeleteSavedKey"
      @cancel="confirmDeleteKeyOpen = false; deleteKeyError = null"
    />
  </div>
</template>
