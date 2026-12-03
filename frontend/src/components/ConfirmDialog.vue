<script setup lang="ts">
import { AlertTriangle, X } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    message?: string
    confirmLabel: string
    cancelLabel?: string
    variant?: 'danger' | 'amber' | 'primary'
    loading?: boolean
    confirmDisabled?: boolean
    error?: string | null
    testId?: string
    confirmTestId?: string
    cancelTestId?: string
  }>(),
  {
    message: '',
    cancelLabel: '',
    variant: 'danger',
    loading: false,
    confirmDisabled: false,
    error: null,
    testId: 'confirm-dialog',
    confirmTestId: 'confirm-dialog-confirm',
    cancelTestId: 'confirm-dialog-cancel',
  }
)

const emit = defineEmits<{
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

const { t } = useI18n()
const modalRef = ref<HTMLElement | null>(null)
const titleId = `confirm-dialog-title-${Math.random().toString(36).slice(2, 8)}`

useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: () => !props.loading,
  onClose: () => emit('cancel'),
})

const confirmButtonClass = computed(() => {
  switch (props.variant) {
    case 'amber':
      return 'bg-amber-800 text-white hover:bg-amber-900'
    case 'primary':
      return 'bg-tejon-emerald-dark text-white hover:bg-[#07663E]'
    default:
      return 'bg-red-700 text-white hover:bg-red-800'
  }
})
</script>

<template>
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    :aria-labelledby="titleId"
    :data-testid="testId"
    class="fixed inset-0 z-[60] flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
    @click.self="!loading && emit('cancel')"
  >
    <div
      ref="modalRef"
      tabindex="-1"
      class="w-full max-w-md space-y-3 rounded-2xl border border-slate-200 bg-white p-5 shadow-2xl"
    >
      <div class="flex items-start justify-between gap-2">
        <div class="flex items-center gap-2">
          <AlertTriangle
            class="h-4 w-4 shrink-0"
            :class="variant === 'amber' ? 'text-amber-700' : variant === 'primary' ? 'text-tejon-emerald-dark' : 'text-red-700'"
            aria-hidden="true"
          />
          <h3 :id="titleId" class="text-sm font-bold text-tejon-navy">{{ title }}</h3>
        </div>
        <button
          type="button"
          :disabled="loading"
          :aria-label="t('common.close')"
          class="rounded p-1 text-slate-500 hover:bg-slate-100 hover:text-slate-800 disabled:opacity-45"
          @click="emit('cancel')"
        >
          <X class="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      <p v-if="message" class="text-xs text-slate-600">{{ message }}</p>

      <slot />

      <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
        {{ error }}
      </p>

      <div class="flex justify-end gap-2 pt-1">
        <button
          type="button"
          :data-testid="cancelTestId"
          :disabled="loading"
          class="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-45"
          @click="emit('cancel')"
        >
          {{ cancelLabel || t('common.cancel') }}
        </button>
        <button
          type="button"
          :data-testid="confirmTestId"
          :disabled="loading || confirmDisabled"
          class="rounded-lg px-3.5 py-1.5 text-xs font-semibold disabled:opacity-45"
          :class="confirmButtonClass"
          @click="emit('confirm')"
        >
          {{ confirmLabel }}
        </button>
      </div>
    </div>
  </div>
</template>
