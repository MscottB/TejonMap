<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { AlertTriangle, KeyRound, Lock } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'

type UnlockMode = 'unlock' | 'setup' | 'change' | 'disable'

const props = defineProps<{
  open: boolean
  mode: UnlockMode
  loading?: boolean
  error?: string | null
}>()

const emit = defineEmits<{
  (e: 'unlock', passphrase: string): void
  (e: 'setup', passphrase: string): void
  (e: 'change', currentPassphrase: string, newPassphrase: string): void
  (e: 'disable', currentPassphrase: string): void
  (e: 'switch-mode', mode: 'change' | 'disable'): void
  (e: 'close'): void
}>()

const { t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => props.mode !== 'unlock' && !props.loading,
  onClose: () => emit('close'),
})

const currentPassphrase = ref('')
const passphrase = ref('')
const confirmPassphrase = ref('')
const localError = ref<string | null>(null)

function clearSecrets(): void {
  currentPassphrase.value = ''
  passphrase.value = ''
  confirmPassphrase.value = ''
  localError.value = null
}

watch(
  () => props.open,
  () => {
    clearSecrets()
  }
)

watch(
  () => props.mode,
  () => {
    clearSecrets()
  }
)

watch(
  () => props.loading,
  (isLoading, wasLoading) => {
    if (wasLoading && !isLoading && !props.error) {
      clearSecrets()
    }
  }
)

const modalTitle = computed(() => {
  if (props.mode === 'setup') return t('unlock.setupTitle')
  if (props.mode === 'change') return t('vault.changeTitle')
  if (props.mode === 'disable') return t('vault.disableTitle')
  return t('unlock.unlockTitle')
})

const modalSubtitle = computed(() => {
  if (props.mode === 'setup' || props.mode === 'change') return t('unlock.setupSubtitle')
  if (props.mode === 'disable') return t('vault.disableSubtitle')
  return t('unlock.unlockSubtitle')
})

const displayedError = computed(() => {
  if (localError.value) return localError.value
  const raw = props.error ?? ''
  if (!raw) return null
  const match = raw.match(/too many failed passphrase attempts:\s*retry in\s+([0-9a-zA-Z.]+)/i)
  if (match && match[1]) {
    return t('unlock.rateLimitedWait', { wait: match[1] })
  }
  return raw
})

const submitLabel = computed(() => {
  if (props.loading) return t('unlock.processing')
  if (props.mode === 'setup') return t('unlock.activateBtn')
  if (props.mode === 'change') return t('vault.changeBtn')
  if (props.mode === 'disable') return t('vault.disableBtn')
  return t('unlock.unlockBtn')
})

function handleSubmit(): void {
  localError.value = null
  if (props.mode === 'disable') {
    if (!currentPassphrase.value) {
      localError.value = t('unlock.errRequired')
      return
    }
    emit('disable', currentPassphrase.value)
    return
  }
  if (props.mode === 'change') {
    if (!currentPassphrase.value || !passphrase.value) {
      localError.value = t('unlock.errRequired')
      return
    }
    if (passphrase.value.length < 8) {
      localError.value = t('unlock.errMinLength')
      return
    }
    if (passphrase.value !== confirmPassphrase.value) {
      localError.value = t('unlock.errMismatch')
      return
    }
    emit('change', currentPassphrase.value, passphrase.value)
    return
  }
  if (!passphrase.value) {
    localError.value = t('unlock.errRequired')
    return
  }
  if (props.mode === 'setup') {
    if (passphrase.value.length < 8) {
      localError.value = t('unlock.errMinLength')
      return
    }
    if (passphrase.value !== confirmPassphrase.value) {
      localError.value = t('unlock.errMismatch')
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
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4"
  >
    <form
      class="w-full max-w-md rounded-xl border border-slate-200 bg-white shadow-2xl"
      @submit.prevent="handleSubmit"
    >
      <div class="flex items-center gap-3 rounded-t-xl border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <component :is="mode === 'setup' || mode === 'change' ? KeyRound : Lock" class="h-5 w-5 text-tejon-emerald" />
        <div>
          <h2 id="unlock-modal-title" class="text-base font-semibold">
            {{ modalTitle }}
          </h2>
          <p class="text-xs text-slate-300">
            {{ modalSubtitle }}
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
            <p class="font-semibold">{{ t('unlock.warningTitle') }}</p>
            <p class="mt-0.5 leading-relaxed">
              {{ t('unlock.warningBody') }}
            </p>
          </div>
        </div>
        <div
          v-else-if="mode === 'disable'"
          data-testid="passphrase-disable-warning"
          class="flex items-start gap-2.5 rounded-lg border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900"
        >
          <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
          <div>
            <p class="font-semibold">{{ t('vault.disableWarningTitle') }}</p>
            <p class="mt-0.5 leading-relaxed">
              {{ t('vault.disableWarningBody') }}
            </p>
          </div>
        </div>

        <div v-if="mode === 'change' || mode === 'disable'">
          <label for="unlock-current-pass" class="block text-xs font-semibold text-slate-700">
            {{ t('vault.currentPassLabel') }}
          </label>
          <input
            id="unlock-current-pass"
            v-model="currentPassphrase"
            type="password"
            autocomplete="current-password"
            data-testid="vault-current-passphrase-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none focus:ring-1 focus:ring-tejon-emerald"
            placeholder="••••••••••••"
          />
        </div>

        <div v-if="mode !== 'disable'">
          <label for="unlock-passphrase" class="block text-xs font-semibold text-slate-700">
            {{ mode === 'change' ? t('vault.newPassLabel') : t('unlock.passphraseLabel') }}
          </label>
          <input
            id="unlock-passphrase"
            v-model="passphrase"
            type="password"
            :autocomplete="mode === 'unlock' ? 'current-password' : 'new-password'"
            data-testid="vault-passphrase-input"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none focus:ring-1 focus:ring-tejon-emerald"
            placeholder="••••••••••••"
          />
        </div>

        <div v-if="mode === 'setup' || mode === 'change'">
          <label for="unlock-confirm-pass" class="block text-xs font-semibold text-slate-700">
            {{ t('unlock.confirmLabel') }}
          </label>
          <input
            id="unlock-confirm-pass"
            v-model="confirmPassphrase"
            type="password"
            autocomplete="new-password"
            data-testid="vault-passphrase-confirm"
            class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-tejon-emerald focus:outline-none focus:ring-1 focus:ring-tejon-emerald"
            placeholder="••••••••••••"
          />
        </div>

        <div v-if="mode === 'change' || mode === 'disable'" class="flex justify-end">
          <button
            type="button"
            :disabled="loading"
            data-testid="vault-switch-mode-btn"
            class="text-xs font-medium text-tejon-navy underline hover:text-tejon-emerald-dark disabled:opacity-50"
            @click="emit('switch-mode', mode === 'change' ? 'disable' : 'change')"
          >
            {{ mode === 'change' ? t('vault.switchToDisable') : t('vault.switchToChange') }}
          </button>
        </div>

        <p v-if="displayedError" role="alert" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ displayedError }}
        </p>
      </div>

      <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-4">
        <button
          v-if="mode !== 'unlock'"
          type="button"
          :disabled="loading"
          class="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="emit('close')"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          data-testid="vault-submit-btn"
          :disabled="loading"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        >
          {{ submitLabel }}
        </button>
      </div>
    </form>
  </div>
</template>
