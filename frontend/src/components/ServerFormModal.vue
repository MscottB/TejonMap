<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { Server } from 'lucide-vue-next'
import type { AuthMode, EngineKind, SaveServerRequest, ServerView, TLSMode } from '../types/api'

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
  trust_server_cert: true,
  save_password: true,
  ro_override_allowed: false,
})

watch(
  () => [props.open, props.server] as const,
  ([isOpen, srv]) => {
    if (!isOpen) return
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
      form.tls_mode = srv.tls_mode || 'disable'
      form.trust_server_cert = srv.trust_server_cert
      form.save_password = srv.save_password
      form.ro_override_allowed = srv.ro_override_allowed
    } else {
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
      form.trust_server_cert = true
      form.save_password = true
      form.ro_override_allowed = false
    }
  },
  { immediate: true }
)

const authModesForEngine = computed<Array<{ value: AuthMode; label: string }>>(() => {
  if (form.engine === 'postgres') {
    return [{ value: 'pg_password', label: 'Contraseña PostgreSQL' }]
  }
  return [
    { value: 'sql', label: 'Autenticación SQL' },
    { value: 'windows_sspi', label: 'Windows Integrada (SSPI)' },
    { value: 'windows_ntlm', label: 'Windows NTLM (Usuario/Clave)' },
  ]
})

const tlsModes: Array<{ value: TLSMode; label: string }> = [
  { value: 'disable', label: 'disable (Sin cifrado TLS)' },
  { value: 'true', label: 'true (TLS estándar)' },
  { value: 'strict', label: 'strict (TLS estricto con verificación)' },
  { value: 'legacy_tls10', label: 'legacy_tls10 (TLS 1.0 heredado — SQL Server antiguo)' },
]

function onEngineChange(engine: EngineKind): void {
  form.engine = engine
  if (engine === 'postgres') {
    if (form.port === 1433 || !form.port) form.port = 5432
    if (!form.default_db || form.default_db === 'master') form.default_db = 'postgres'
    form.auth_mode = 'pg_password'
  } else {
    if (form.port === 5432 || !form.port) form.port = form.instance_name.trim() ? 0 : 1433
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

function submit(): void {
  emit('save', { ...form, port: Number(form.port) || 0 })
}
</script>

<template>
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    data-testid="server-form-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <form
      class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="submit"
    >
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-2.5">
          <Server class="h-5 w-5 text-tejon-emerald" />
          <h2 class="text-base font-semibold">
            {{ server ? 'Editar Servidor' : 'Registrar Nuevo Servidor' }}
          </h2>
        </div>
        <button type="button" class="text-xs text-slate-300 hover:text-white" @click="emit('close')">
          Cerrar
        </button>
      </div>

      <div class="grid grid-cols-1 gap-4 p-6 sm:grid-cols-2">
        <div>
          <label class="block text-xs font-semibold text-slate-700">Nombre visible</label>
          <input
            v-model="form.name"
            required
            data-testid="server-name-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="Ej. ERP Producción"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Motor</label>
          <select
            :value="form.engine"
            data-testid="server-engine-select"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            @change="onEngineChange(($event.target as HTMLSelectElement).value as EngineKind)"
          >
            <option value="mssql">SQL Server (MSSQL 2008 R2+)</option>
            <option value="postgres">PostgreSQL</option>
          </select>
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Host / IP</label>
          <input
            v-model="form.host"
            required
            data-testid="server-host-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="10.0.1.20 o sql.empresa.local"
          />
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-semibold text-slate-700">Puerto</label>
            <input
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
              0 = descubrimiento vía SQL Browser para instancia nombrada
            </p>
          </div>
          <div>
            <label class="block text-xs font-semibold text-slate-700">Base inicial</label>
            <input
              v-model="form.default_db"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="master / postgres"
            />
          </div>
        </div>

        <div v-if="form.engine === 'mssql'">
          <label class="block text-xs font-semibold text-slate-700">Instancia nombrada (opcional)</label>
          <input
            v-model="form.instance_name"
            data-testid="server-instance-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
            placeholder="SQLEXPRESS"
            @input="onInstanceNameInput"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Modo de autenticación</label>
          <select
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
            <label class="block text-xs font-semibold text-slate-700">Usuario</label>
            <input
              v-model="form.username"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="tejon_ro"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-slate-700">
              Contraseña {{ server?.has_saved_password ? '(dejar vacío para conservar)' : '' }}
            </label>
            <input
              v-model="form.password"
              type="password"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
              placeholder="••••••••"
            />
          </div>
        </template>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Modo TLS</label>
          <select
            v-model="form.tls_mode"
            data-testid="server-tls-select"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none"
          >
            <option v-for="t in tlsModes" :key="t.value" :value="t.value">
              {{ t.label }}
            </option>
          </select>
        </div>

        <div class="flex flex-col justify-end gap-2">
          <label class="flex items-center gap-2 text-xs text-slate-700">
            <input
              v-model="form.trust_server_cert"
              type="checkbox"
              class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            />
            Confiar en certificado del servidor (autofirmado/interno)
          </label>
          <label v-if="needsCredentials" class="flex items-center gap-2 text-xs text-slate-700">
            <input
              v-model="form.save_password"
              type="checkbox"
              class="h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            />
            Guardar contraseña en el llavero cifrado del SO
          </label>
        </div>

        <p v-if="error" class="sm:col-span-2 rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ error }}
        </p>
      </div>

      <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          Cancelar
        </button>
        <button
          type="submit"
          data-testid="server-save-btn"
          :disabled="saving"
          class="rounded-lg bg-tejon-emerald px-4 py-2 text-sm font-semibold text-white hover:bg-emerald-600 disabled:opacity-50"
        >
          {{ saving ? 'Guardando...' : 'Guardar servidor' }}
        </button>
      </div>
    </form>
  </div>
</template>
