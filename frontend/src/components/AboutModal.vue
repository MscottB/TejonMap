<script setup lang="ts">
import { computed, ref } from 'vue'
import { ShieldCheck } from 'lucide-vue-next'
import iconUrl from '../assets/tejonmap-icon.png'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'

const props = defineProps<{
  open: boolean
  appVersion?: string
  gitCommit?: string
  buildDate?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: modalRef,
  dismissible: true,
  onClose: () => emit('close'),
})

const displayVersion = computed(() => props.appVersion?.trim() || '1.0.0-dev')

const firewallLayers = computed(() => [
  { title: t('about.layer1Title'), detail: t('about.layer1Detail') },
  { title: t('about.layer2Title'), detail: t('about.layer2Detail') },
  { title: t('about.layer3Title'), detail: t('about.layer3Detail') },
  { title: t('about.layer4Title'), detail: t('about.layer4Detail') },
])
</script>

<template>
  <div
    v-if="open"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="about-modal-title"
    data-testid="about-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
  >
    <div class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-xl border border-slate-200 bg-white shadow-2xl">
      <div class="flex items-center justify-between border-b border-slate-200 bg-tejon-navy px-6 py-4 text-white">
        <div class="flex items-center gap-3">
          <img
            :src="iconUrl"
            alt="TejonMap logo"
            class="h-10 w-10 rounded-lg border border-tejon-emerald/40 bg-white object-contain p-1"
          />
          <div>
            <h2 id="about-modal-title" class="text-base font-semibold">{{ t('about.title') }}</h2>
            <p class="text-xs text-slate-300">
              {{ t('about.versionPrefix') }} {{ displayVersion }} · {{ t('about.licenseLabel') }}: {{ t('about.licenseValue') }}
            </p>
          </div>
        </div>
        <button
          type="button"
          data-testid="about-close-x-btn"
          class="text-xs text-slate-300 hover:text-white"
          @click="emit('close')"
        >
          {{ t('common.close') }}
        </button>
      </div>

      <div class="space-y-4 p-6 text-xs text-slate-700">
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5">
          <div>
            <span class="font-semibold text-tejon-navy">TejonMap</span>
            <span data-testid="about-version-value" class="ml-1.5 font-mono text-slate-700">{{ displayVersion }}</span>
            <span v-if="buildDate" class="ml-2 text-slate-500">· {{ t('about.buildDateLabel') }}: {{ buildDate }}</span>
          </div>
          <span class="rounded-full bg-slate-200 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-slate-800">
            {{ t('about.licenseValue') }}
          </span>
        </div>

        <div class="rounded-lg border border-emerald-200 bg-emerald-50/70 p-3.5">
          <div class="flex items-center gap-2 font-semibold text-emerald-950">
            <ShieldCheck class="h-4 w-4 text-tejon-emerald" />
            <span>{{ t('about.firewallTitle') }}</span>
          </div>
          <ul class="mt-2 space-y-1.5 text-emerald-950">
            <li v-for="layer in firewallLayers" :key="layer.title">
              <strong>{{ layer.title }}:</strong> {{ layer.detail }}
            </li>
          </ul>
        </div>

        <div class="rounded-lg border border-slate-200 bg-white p-3.5 leading-relaxed text-slate-600">
          <p class="font-semibold text-tejon-navy">{{ t('about.asisTitle') }}</p>
          <p class="mt-1">
            {{ t('about.asisBody') }}
          </p>
        </div>
      </div>

      <div class="flex justify-end border-t border-slate-200 px-6 py-3">
        <button
          type="button"
          data-testid="about-close-btn"
          class="rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E]"
          @click="emit('close')"
        >
          {{ t('common.understood') }}
        </button>
      </div>
    </div>
  </div>
</template>
