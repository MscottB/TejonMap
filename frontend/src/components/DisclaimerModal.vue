<script setup lang="ts">
import { ref } from 'vue'
import { AlertTriangle, Lock, ShieldCheck } from 'lucide-vue-next'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n, type LocaleDefinition } from '../i18n'

const props = defineProps<{
  open: boolean
  loading?: boolean
  error?: string | null
  locale?: string
  eulaVersion?: string
  availableLocales?: LocaleDefinition[]
}>()

const emit = defineEmits<{
  (e: 'accept'): void
  (e: 'select-locale', code: string): void
}>()

const { locale: activeLocale, availableLocales: registryLocales, setLocale: applyLocalLocale, t } = useI18n()

const acknowledged = ref(false)
const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: false,
})

function onLocaleChange(code: string): void {
  applyLocalLocale(code)
  emit('select-locale', code)
}
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="disclaimer-title"
    data-testid="disclaimer-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
  >
    <div class="w-full max-w-xl rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between gap-3 rounded-t-xl border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-3">
          <AlertTriangle class="h-6 w-6 shrink-0 text-amber-400" />
          <div>
            <h2 id="disclaimer-title" class="text-base font-semibold">
              {{ t('disclaimer.title') }}
            </h2>
            <p class="flex flex-wrap items-center gap-2 text-xs text-slate-300">
              <span>{{ t('disclaimer.subtitle') }}</span>
              <span
                v-if="eulaVersion"
                class="rounded bg-white/10 px-1.5 py-0.5 font-mono text-[10px] text-slate-200"
              >
                {{ t('disclaimer.eulaVersionBadge', { version: eulaVersion }) }}
              </span>
            </p>
          </div>
        </div>
        <div>
          <label for="disclaimer-locale-select" class="sr-only">{{ t('nav.languageLabel') }}</label>
          <select
            id="disclaimer-locale-select"
            data-testid="disclaimer-locale-selector"
            :value="locale || activeLocale"
            class="rounded-md border border-white/20 bg-slate-900/70 px-2 py-1 text-xs text-white focus:border-tejon-emerald focus:outline-none"
            @change="onLocaleChange(($event.target as HTMLSelectElement).value)"
          >
            <option
              v-for="loc in availableLocales || registryLocales"
              :key="loc.code"
              :value="loc.code"
              class="bg-tejon-navy text-white"
            >
              {{ loc.nativeName }}
            </option>
          </select>
        </div>
      </div>

      <div class="max-h-[70vh] space-y-3.5 overflow-y-auto p-6 text-sm text-slate-700">
        <div class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
          <div class="flex items-center gap-2 font-semibold">
            <ShieldCheck class="h-4 w-4 text-tejon-emerald" />
            <span>{{ t('disclaimer.roTitle') }}</span>
          </div>
          <p class="mt-1 text-xs leading-relaxed">
            {{ t('disclaimer.roDesc') }}
          </p>
        </div>

        <div class="rounded-lg border border-slate-200 bg-white p-3.5 text-xs">
          <p class="font-semibold text-tejon-navy">{{ t('disclaimer.eulaTitle') }}</p>
          <p class="mt-1 leading-relaxed text-slate-700">
            {{ t('disclaimer.bodyBefore') }} <strong>{{ t('disclaimer.bodyStrong') }}</strong>{{ t('disclaimer.bodyAfter') }}
          </p>
        </div>

        <div class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs text-slate-700">
          <div class="flex items-center gap-2 font-semibold text-tejon-navy">
            <Lock class="h-3.5 w-3.5 text-tejon-navy" aria-hidden="true" />
            <span>{{ t('disclaimer.auditTitle') }}</span>
          </div>
          <p class="mt-1 leading-relaxed">
            {{ t('disclaimer.auditDesc') }}
          </p>
        </div>

        <label class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-slate-200 bg-slate-50 p-3">
          <input
            v-model="acknowledged"
            type="checkbox"
            data-testid="disclaimer-checkbox"
            class="mt-0.5 h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span class="text-xs font-medium text-slate-800">
            {{ t('disclaimer.checkbox') }}
          </span>
        </label>

        <p v-if="error" class="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
          {{ error }}
        </p>
      </div>

      <div class="flex justify-end border-t border-slate-200 px-6 py-4">
        <button
          type="button"
          data-testid="disclaimer-accept-btn"
          :disabled="!acknowledged || loading"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white transition hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-50"
          @click="emit('accept')"
        >
          {{ loading ? t('common.saving') : t('disclaimer.acceptBtn') }}
        </button>
      </div>
    </div>
  </div>
</template>
