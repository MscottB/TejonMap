<script setup lang="ts">
import { ref, watch } from 'vue'
import { AlertTriangle, KeyRound, Lock } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'

const props = defineProps<{
  open: boolean
  mode: 'unlock' | 'setup'
  loading?: boolean
  error?: string | null
}>()

const emit = defineEmits<{
  (e: 'unlock', passphrase: string): void
  (e: 'setup', passphrase: string): void
  (e: 'close'): void
}>()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => props.mode === 'setup',
  onClose: () => emit('close'),
})

const passphrase = ref('')
const confirmPassphrase = ref('')
const localError = ref<string | null>(null)

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      passphrase.value = ''
      confirmPassphrase.value = ''
      localError.value = null
    }
  }
)

function handleSubmit(): void {
  localError.value = null
  if (!passphrase.value) {
    localError.value = 'Ingresa la contraseña maestra.'
    return
  }
  if (props.mode === 'setup') {
    if (passphrase.value.length < 8) {
      localError.value = 'La contraseña maestra debe tener al menos 8 caracteres.'
      return
    }
    if (passphrase.value !== confirmPassphrase.value) {
      localError.value = 'Las contraseñas no coinciden.'
      return
    }
    emit('setup', passphrase.value)
    return
  }
  emit('unlock', passphrase.value)
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="unlock-modal-title"
    data-testid="unlock-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
  >
    <form
      class="w-full max-w-md rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="handleSubmit"
    >
      <div class="flex items-center gap-3 rounded-t-xl border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <component :is="mode === 'setup' ? KeyRound : Lock" class="h-5 w-5 text-tejon-emerald" />
        <div>
          <h2 id="unlock-modal-title" class="text-base font-semibold">
            {{ mode === 'setup' ? 'Configurar Contraseña Maestra' : 'Desbloquear Bóveda Local' }}
          </h2>
          <p class="text-xs text-slate-300">
            {{
              mode === 'setup'
                ? 'Protege la clave de cifrado SQLite con Argon2id.'
                : 'Ingresa tu contraseña maestra para acceder al catálogo cifrado.'
            }}
          </p>
        </div>
      </div>

      <div class="space-y-4 p-6">
        <div
          v-if="mode === 'setup'"
          data-testid="passphrase-irreversible-warning"
          class="flex items-start gap-2.5 rounded-lg border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900"
        >
          <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
          <div>
            <p class="font-semibold">Advertencia: pérdida irreversible sin respaldo automático</p>
            <p class="mt-0.5 leading-relaxed">
              Configurar una contraseña maestra elimina las copias de recuperación automáticas de Windows DPAPI y del Administrador de Credenciales. Si la olvidas, el catálogo cifrado local y las anotaciones existentes serán irrecuperables.
            </p>
          </div>
        </div>

        <div>
          <label class="block text-xs font-semibold text-slate-700">Contraseña maestra</label>
          <input
            v-model="passphrase"
            type="password"
            autocomplete="current-password"
            data-testid="vault-passphrase-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none focus:ring-1 focus:ring-tejon-emerald"
            placeholder="••••••••••••"
          />
        </div>

        <div v-if="mode === 'setup'">
          <label class="block text-xs font-semibold text-slate-700">Confirmar contraseña</label>
          <input
            v-model="confirmPassphrase"
            type="password"
            autocomplete="new-password"
            data-testid="vault-passphrase-confirm"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none focus:ring-1 focus:ring-tejon-emerald"
            placeholder="••••••••••••"
          />
        </div>

        <p v-if="localError || error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ localError || error }}
        </p>
      </div>

      <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-4">
        <button
          v-if="mode === 'setup'"
          type="button"
          class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          Cancelar
        </button>
        <button
          type="submit"
          data-testid="vault-submit-btn"
          :disabled="loading"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        >
          {{ loading ? 'Procesando...' : mode === 'setup' ? 'Activar protección' : 'Desbloquear' }}
        </button>
      </div>
    </form>
  </div>
</template>
