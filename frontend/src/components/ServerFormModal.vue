<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Activity, Server, ShieldAlert, ShieldCheck, TriangleAlert } from 'lucide-vue-next'
import { useEnterprisePolicy } from '../composables/useEnterprisePolicy'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import PolicyBanner from './PolicyBanner.vue'
import {
  api,
  type AuditReport,
  type AuthMode,
  type EngineKind,
  type SaveServerRequest,
  type ServerView,
  type TLSMode,
} from '../types/api'
import { summarizeAuditReport } from '../utils/auditSummary'

const props = defineProps<{
  open: boolean
  server: ServerView | null
  saving?: boolean
  error?: string | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', req: SaveServerRequest): void
}>()

const { t } = useI18n()
const enterprisePolicy = useEnterprisePolicy()
const requireTLSStrict = computed(() => enterprisePolicy.value.require_tls_strict)

function isAllowedStrictTLSMode(mode: TLSMode | string): boolean {
  return mode === 'true' || mode === 'strict'
}

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !props.saving && !testingConnection.value,
  onClose: () => emit('close'),
})

const form = reactive<SaveServerRequest>({
  id: '',
  name: '',
  engine: 'mssql',
  host: '',
  port: 1433,
  instance_name: '',
  default_db: 'master',
  auth_mode: 'sql',
  username: '',
  password: '',
  tls_mode: 'true',
  trust_server_cert: false,
  save_password: true,
  ro_override_allowed: false,
})

const initialTarget = ref<{
  engine: EngineKind
  host: string
  port: number
  instance_name: string
  auth_mode: AuthMode
  username: string
  tls_mode: TLSMode
  trust_server_cert: boolean
} | null>(null)

const testingConnection = ref(false)
const testResult = ref<AuditReport | null>(null)
const testError = ref<string | null>(null)

const testResultSummary = computed(() =>
  testResult.value ? summarizeAuditReport(testResult.value.status, testResult.value, t) : null
)

function clearSecretsAndTest(): void {
  form.password = ''
  testResult.value = null
  testError.value = null
}

watch(
  () => [props.open, props.server] as const,
  ([isOpen, srv]) => {
    clearSecretsAndTest()
    if (!isOpen) {
      initialTarget.value = null
      return
    }
    if (srv) {
      form.id = srv.id
      form.name = srv.name
      form.engine = srv.engine
      form.host = srv.host
      form.port = srv.port
      form.instance_name = srv.instance_name
      form.default_db = srv.default_db
      form.auth_mode = srv.auth_mode
      form.username = srv.username
      form.password = ''
      form.tls_mode = srv.tls_mode || 'true'
      form.trust_server_cert = requireTLSStrict.value ? false : srv.trust_server_cert
      form.save_password = srv.save_password
      form.ro_override_allowed = srv.ro_override_allowed
      initialTarget.value = {
        engine: srv.engine,
        host: srv.host,
        port: srv.port,
        instance_name: srv.instance_name,
        auth_mode: srv.auth_mode,
        username: srv.username,
        tls_mode: srv.tls_mode || 'true',
        trust_server_cert: Boolean(srv.trust_server_cert),
      }
    } else {
      initialTarget.value = null
      form.id = ''
      form.name = ''
      form.engine = 'mssql'
      form.host = ''
      form.port = 1433
      form.instance_name = ''
      form.default_db = 'master'
      form.auth_mode = 'sql'
      form.username = ''
      form.password = ''
      form.tls_mode = 'true'
      form.trust_server_cert = false
      form.save_password = true
      form.ro_override_allowed = false
    }
  },
  { immediate: true }
)

watch(
  () => [requireTLSStrict.value, form.trust_server_cert] as const,
  ([strict, trusted]) => {
    if (strict && trusted) {
      form.trust_server_cert = false
    }
  },
  { immediate: true }
)

watch(
  () => props.saving,
  (isSaving, wasSaving) => {
    if (wasSaving && !isSaving && !props.error) {
      clearSecretsAndTest()
    }
  }
)

const authModesForEngine = computed<Array<{ value: AuthMode; label: string }>>(() => {
  if (form.engine === 'postgres') {
    return [{ value: 'pg_password', label: t('serverForm.authPgPassword') }]
  }
  if (form.engine === 'mysql' || form.engine === 'mariadb') {
    return [{ value: 'sql', label: t('serverForm.authSql') }]
  }
  return [
    { value: 'sql', label: t('serverForm.authSql') },
    { value: 'windows_sspi', label: t('serverForm.authSspi') },
    { value: 'windows_ntlm', label: t('serverForm.authNtlm') },
  ]
})

const tlsModes = computed<Array<{ value: TLSMode; label: string }>>(() => {
  const base: Array<{ value: TLSMode; label: string }> = [
    { value: 'disable', label: t('serverForm.tlsDisable') },
    { value: 'true', label: t('serverForm.tlsTrue') },
    { value: 'strict', label: t('serverForm.tlsStrict') },
  ]
  if (form.engine === 'mssql') {
    base.push({ value: 'legacy_tls10', label: t('serverForm.tlsLegacy') })
  }
  return base
})

function onEngineChange(engine: EngineKind): void {
  form.engine = engine
  if (engine !== 'mssql' && form.tls_mode === 'legacy_tls10') {
    form.tls_mode = 'true'
  }
  if (engine === 'postgres') {
    if (form.port === 1433 || form.port === 3306 || !form.port) form.port = 5432
    if (!form.default_db || form.default_db === 'master') form.default_db = 'postgres'
    form.auth_mode = 'pg_password'
  } else if (engine === 'mysql' || engine === 'mariadb') {
    if (form.port === 1433 || form.port === 5432 || !form.port) form.port = 3306
    if (form.default_db === 'master' || form.default_db === 'postgres') form.default_db = ''
    form.auth_mode = 'sql'
  } else {
    if (form.port === 5432 || form.port === 3306 || !form.port) form.port = form.instance_name.trim() ? 0 : 1433
    if (!form.default_db || form.default_db === 'postgres') form.default_db = 'master'
    if (form.auth_mode === 'pg_password') form.auth_mode = 'sql'
  }
}

function onInstanceNameInput(): void {
  if (form.engine === 'mssql' && form.instance_name.trim() !== '' && form.port === 1433) {
    form.port = 0
  }
}

const needsCredentials = computed(() => form.auth_mode !== 'windows_sspi')

const tlsPolicyViolation = computed(
  () =>
    requireTLSStrict.value &&
    (!isAllowedStrictTLSMode(form.tls_mode || 'true') || Boolean(form.trust_server_cert))
)

const targetChangedRequiringPassword = computed(() => {
  if (!props.server || !props.server.has_saved_password || !initialTarget.value) return false
  if (!needsCredentials.value || !form.save_password) return false
  const orig = initialTarget.value
  const changed =
    form.engine !== orig.engine ||
    form.host.trim().toLowerCase() !== orig.host.trim().toLowerCase() ||
    (Number(form.port) || 0) !== (Number(orig.port) || 0) ||
    form.instance_name.trim().toLowerCase() !== orig.instance_name.trim().toLowerCase() ||
    form.auth_mode !== orig.auth_mode ||
    form.username.trim() !== orig.username.trim() ||
    (form.tls_mode || 'true') !== (orig.tls_mode || 'true') ||
    Boolean(form.trust_server_cert) !== Boolean(orig.trust_server_cert)
  return changed && form.password.trim() === ''
})

function buildPayload(): SaveServerRequest {
  return { ...form, port: Number(form.port) || 0 }
}

async function handleTestConnection(): Promise<void> {
  if (targetChangedRequiringPassword.value || tlsPolicyViolation.value) return
  testingConnection.value = true
  testResult.value = null
  testError.value = null
  try {
    testResult.value = await api.testConnectionDraft(buildPayload())
  } catch (err) {
    testError.value = err instanceof Error ? err.message : String(err)
  } finally {
    testingConnection.value = false
  }
}

function submit(): void {
  if (targetChangedRequiringPassword.value || tlsPolicyViolation.value) return
  emit('save', buildPayload())
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="server-form-modal-title"
    data-testid="server-form-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
  >
    <form
      class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="submit"
    >
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <Server class="h-5 w-5 text-tejon-emerald" />
          <h2 id="server-form-modal-title" class="text-base font-semibold">
            {{ server ? t('serverForm.editTitle') : t('serverForm.newTitle') }}
          </h2>
        </div>
        <button
          type="button"
          :disabled="saving || testingConnection"
          class="text-xs text-slate-300 hover:text-white disabled:opacity-45"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="grid grid-cols-1 gap-4 p-6 sm:grid-cols-2">
        <PolicyBanner
          v-if="requireTLSStrict"
          test-id="server-form-tls-policy-banner"
          :message="t('serverForm.tlsPolicyBanner')"
          class="sm:col-span-2"
        />

        <div>
          <label for="server-form-name" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.nameLabel') }}</label>
          <input
            id="server-form-name"
            v-model="form.name"
            required
            data-testid="server-name-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('serverForm.namePlaceholder')"
          />
        </div>

        <div>
          <label for="server-form-engine" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.engineLabel') }}</label>
          <select
            id="server-form-engine"
            :value="form.engine"
            data-testid="server-engine-select"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            @change="onEngineChange(($event.target as HTMLSelectElement).value as EngineKind)"
          >
            <option value="mssql">{{ t('serverForm.engineMssql') }}</option>
            <option value="postgres">{{ t('serverForm.enginePostgres') }}</option>
            <option value="mysql">{{ t('serverForm.engineMysql') }}</option>
            <option value="mariadb">{{ t('serverForm.engineMariadb') }}</option>
          </select>
        </div>

        <div>
          <label for="server-form-host" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.hostLabel') }}</label>
          <input
            id="server-form-host"
            v-model="form.host"
            required
            data-testid="server-host-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('serverForm.hostPlaceholder')"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label for="server-form-port" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.portLabel') }}</label>
            <input
              id="server-form-port"
              v-model.number="form.port"
              type="number"
              min="0"
              max="65535"
              data-testid="server-port-input"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            />
            <p
              v-if="form.engine === 'mssql' && (form.instance_name.trim() || form.port === 0)"
              class="mt-1 text-[11px] text-slate-500"
            >
              {{ t('serverForm.portBrowserHint') }}
            </p>
          </div>
          <div>
            <label for="server-form-default-db" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.defaultDbLabel') }}</label>
            <input
              id="server-form-default-db"
              v-model="form.default_db"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="master / postgres / mi_bd"
            />
          </div>
        </div>

        <div v-if="form.engine === 'mssql'">
          <label for="server-form-instance" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.instanceLabel') }}</label>
          <input
            id="server-form-instance"
            v-model="form.instance_name"
            data-testid="server-instance-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="SQLEXPRESS"
            @input="onInstanceNameInput"
          />
        </div>

        <div>
          <label for="server-form-auth-mode" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.authModeLabel') }}</label>
          <select
            id="server-form-auth-mode"
            v-model="form.auth_mode"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
          >
            <option v-for="m in authModesForEngine" :key="m.value" :value="m.value">
              {{ m.label }}
            </option>
          </select>
        </div>

        <template v-if="needsCredentials">
          <div>
            <label for="server-form-username" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.userLabel') }}</label>
            <input
              id="server-form-username"
              v-model="form.username"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="tejon_ro"
            />
          </div>

          <div>
            <label for="server-form-password" class="block text-xs font-semibold text-slate-700">
              {{ t('serverForm.passwordLabel') }} {{ server?.has_saved_password && !targetChangedRequiringPassword ? t('serverForm.passwordKeepHint') : '' }}
            </label>
            <input
              id="server-form-password"
              v-model="form.password"
              type="password"
              data-testid="server-password-input"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="••••••••"
            />
          </div>
        </template>

        <p
          v-if="targetChangedRequiringPassword"
          role="alert"
          data-testid="password-reentry-warning"
          class="sm:col-span-2 rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-950"
        >
          {{ t('servers.passwordReentryRequired') }}
        </p>

        <div>
          <label for="server-form-tls-mode" class="block text-xs font-semibold text-slate-700">{{ t('serverForm.tlsModeLabel') }}</label>
          <select
            id="server-form-tls-mode"
            v-model="form.tls_mode"
            data-testid="server-tls-select"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
          >
            <option
              v-for="tlsOpt in tlsModes"
              :key="tlsOpt.value"
              :value="tlsOpt.value"
              :disabled="requireTLSStrict && !isAllowedStrictTLSMode(tlsOpt.value)"
            >
              {{ tlsOpt.label }}
            </option>
          </select>
        </div>

        <div class="flex flex-col justify-end gap-2">
          <label
            for="server-form-trust-cert"
            class="flex items-center gap-2 text-xs text-slate-700"
            :class="requireTLSStrict ? 'cursor-not-allowed opacity-65' : ''"
          >
            <input
              id="server-form-trust-cert"
              v-model="form.trust_server_cert"
              type="checkbox"
              :disabled="requireTLSStrict"
              data-testid="server-trust-cert-checkbox"
              class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald disabled:cursor-not-allowed"
            />
            {{ t('serverForm.trustCert') }}
          </label>
          <label v-if="needsCredentials" for="server-form-save-password" class="flex items-center gap-2 text-xs text-slate-700">
            <input
              id="server-form-save-password"
              v-model="form.save_password"
              type="checkbox"
              class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            />
            {{ t('serverForm.savePassword') }}
          </label>
        </div>

        <PolicyBanner
          v-if="tlsPolicyViolation"
          test-id="server-form-tls-violation"
          variant="red"
          role="alert"
          :message="t('serverForm.tlsPolicyViolation', { mode: form.tls_mode })"
          class="sm:col-span-2"
        />

        <div
          v-if="testResult"
          data-testid="test-connection-result"
          class="sm:col-span-2 space-y-2 rounded-lg border p-3 text-xs"
          :class="{
            'border-emerald-200 bg-emerald-50/70 text-emerald-950': testResult.status === 'green',
            'border-amber-300 bg-amber-50/70 text-amber-950': testResult.status === 'amber',
            'border-red-300 bg-red-50/70 text-red-950': testResult.status === 'red',
            'border-slate-200 bg-slate-50 text-slate-800': !testResult.status,
          }"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 font-semibold">
              <ShieldCheck v-if="testResult.status === 'green'" class="h-4 w-4 text-tejon-emerald" />
              <TriangleAlert v-else-if="testResult.status === 'amber'" class="h-4 w-4 text-amber-600" />
              <ShieldAlert v-else class="h-4 w-4 text-red-600" />
              <span>
                {{ t('serverForm.trafficLightPrefix') }}
                {{
                  testResult.status === 'green'
                    ? t('serverForm.trafficGreen')
                    : testResult.status === 'amber'
                      ? t('serverForm.trafficAmber')
                      : testResult.status === 'red'
                        ? t('serverForm.trafficRed')
                        : t('serverForm.trafficNone')
                }}
              </span>
            </div>
            <span v-if="testResult.engine_version || testResult.engine_edition" class="font-mono text-[11px]">
              {{ [testResult.engine_version, testResult.engine_edition].filter(Boolean).join(' · ') }}
            </span>
          </div>

          <div v-if="testResultSummary" class="space-y-1.5 rounded border border-black/10 bg-white/85 px-2.5 py-2 text-slate-800">
            <p class="font-medium leading-relaxed">{{ testResultSummary.headline }}</p>
            <ul v-if="testResultSummary.groups.length > 0" class="space-y-1">
              <li
                v-for="group in testResultSummary.groups"
                :key="group.category"
                class="rounded border border-slate-200/80 bg-slate-50/70 px-2 py-1"
              >
                <div class="font-semibold text-slate-800">{{ group.title }}</div>
                <div class="text-[11px] text-slate-600">{{ group.explanation }}</div>
                <div v-if="group.examples.length > 0" class="mt-0.5 font-mono text-[10px] text-slate-500">
                  {{ group.examples.join(' · ') }}
                </div>
              </li>
            </ul>
            <p v-if="testResultSummary.actionHint" class="text-[11px] font-medium text-slate-700">
              {{ testResultSummary.actionHint }}
            </p>
          </div>

          <details v-if="testResult.issues?.length" class="rounded border border-black/10 bg-white/70 px-2.5 py-1.5">
            <summary class="cursor-pointer font-semibold text-slate-600 hover:text-slate-900">
              {{ t('auditSummary.rawDetailsToggle', { count: testResult.issues.length }) }}
            </summary>
            <ul class="mt-1.5 max-h-48 space-y-1 overflow-y-auto pr-1">
              <li
                v-for="(iss, idx) in testResult.issues"
                :key="`draft-iss-${idx}`"
                class="rounded border border-slate-200 bg-white px-2 py-1"
              >
                <strong>[{{ iss.code }}]</strong> {{ iss.message }}
                <span v-if="iss.detail" class="block text-slate-600">{{ iss.detail }}</span>
              </li>
            </ul>
          </details>

          <ul v-if="testResult.warnings?.length" class="space-y-1 text-amber-900">
            <li v-for="(w, idx) in testResult.warnings" :key="`draft-warn-${idx}`">
              ⚠ {{ w }}
            </li>
          </ul>
        </div>

        <p
          v-if="testError"
          data-testid="test-connection-error"
          class="sm:col-span-2 rounded-md bg-red-50 px-3 py-2 text-xs text-red-700"
        >
          {{ testError }}
        </p>

        <p v-if="error" class="sm:col-span-2 rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ error }}
        </p>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          data-testid="test-connection-btn"
          :disabled="testingConnection || saving || !form.host.trim() || targetChangedRequiringPassword || tlsPolicyViolation"
          class="inline-flex items-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-4 py-2 text-sm font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-50"
          @click="handleTestConnection"
        >
          <Activity class="h-4 w-4" />
          {{ testingConnection ? t('serverForm.testingBtn') : t('serverForm.testBtn') }}
        </button>

        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="saving || testingConnection"
            class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            data-testid="server-save-btn"
            :disabled="saving || testingConnection || targetChangedRequiringPassword || tlsPolicyViolation"
            class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          >
            {{ saving ? t('common.saving') : t('serverForm.saveBtn') }}
          </button>
        </div>
      </div>
    </form>
  </div>
</template>
