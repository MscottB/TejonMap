<script setup lang="ts">
import { computed, ref } from 'vue'
import { ExternalLink, Globe, ShieldAlert, ShieldCheck } from 'lucide-vue-next'
import iconUrl from '../assets/tejonmap-icon.png'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import type { EnterprisePolicy } from '../types/api'

const props = defineProps<{
  open: boolean
  appVersion?: string
  gitCommit?: string
  buildDate?: string
  enterprisePolicy?: EnterprisePolicy
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open-updates'): void
  (e: 'open-url', url: string): void
}>()

const OFFICIAL_SITE_URL = 'https://mscottb.github.io/TejonMap/'
const OFFICIAL_HELP_URL = 'https://mscottb.github.io/TejonMap/ayuda.html'
const OFFICIAL_REPO_URL = 'https://github.com/MscottB/TejonMap'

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

const policySourceLabel = computed(() => {
  switch (props.enterprisePolicy?.source) {
    case 'registry':
      return t('about.policySourceRegistry')
    case 'file':
      return t('about.policySourceFile')
    case 'registry+file':
      return t('about.policySourceRegistryFile')
    case 'invalid_file_failsafe':
      return t('about.policySourceFailSafe')
    default:
      return props.enterprisePolicy?.source || t('about.policySourceNone')
  }
})

const policyFlags = computed(() => {
  const pol = props.enterprisePolicy
  if (!pol) return []
  return [
    { key: 'block_amber_override', label: t('about.policyFlagBlockAmber'), active: pol.block_amber_override },
    { key: 'disable_adhoc_queries', label: t('about.policyFlagDisableAdHoc'), active: pol.disable_adhoc_queries },
    { key: 'require_ticket_for_amber', label: t('about.policyFlagRequireTicket'), active: pol.require_ticket_for_amber },
    { key: 'require_tls_strict', label: t('about.policyFlagRequireTLS'), active: pol.require_tls_strict },
    { key: 'disable_remote_ai', label: t('about.policyFlagDisableRemoteAI'), active: pol.disable_remote_ai },
    { key: 'enforce_host_redaction', label: t('about.policyFlagEnforceRedaction'), active: pol.enforce_host_redaction },
    { key: 'disable_update_checks', label: t('about.policyFlagDisableUpdates'), active: Boolean(pol.disable_update_checks) },
  ]
})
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
          <div class="flex items-center gap-2">
            <button
              type="button"
              data-testid="about-check-updates-btn"
              class="rounded-md border border-tejon-emerald/50 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-emerald-dark hover:bg-emerald-50"
              @click="emit('open-updates')"
            >
              {{ t('about.checkUpdatesBtn') }}
            </button>
            <span class="rounded-full bg-slate-200 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-slate-800">
              {{ t('about.licenseValue') }}
            </span>
          </div>
        </div>

        <div class="rounded-lg border border-slate-200 bg-slate-50 p-3.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 font-semibold text-tejon-navy">
              <Globe class="h-3.5 w-3.5 text-tejon-emerald" aria-hidden="true" />
              <span>{{ t('about.linksTitle') }}</span>
            </div>
            <span class="font-mono text-[11px] text-slate-500">mscottb.github.io/TejonMap</span>
          </div>
          <div class="mt-2.5 flex flex-wrap gap-2">
            <button
              type="button"
              data-testid="about-website-btn"
              class="inline-flex items-center gap-1.5 rounded-md border border-tejon-emerald/50 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-tejon-emerald-dark transition-colors hover:bg-emerald-50"
              @click="emit('open-url', OFFICIAL_SITE_URL)"
            >
              <span>{{ t('about.websiteBtn') }}</span>
              <ExternalLink class="h-3 w-3" aria-hidden="true" />
            </button>
            <button
              type="button"
              data-testid="about-help-site-btn"
              class="inline-flex items-center gap-1.5 rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-slate-700 transition-colors hover:bg-slate-100"
              @click="emit('open-url', OFFICIAL_HELP_URL)"
            >
              <span>{{ t('about.helpSiteBtn') }}</span>
              <ExternalLink class="h-3 w-3" aria-hidden="true" />
            </button>
            <button
              type="button"
              data-testid="about-repo-btn"
              class="inline-flex items-center gap-1.5 rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-slate-700 transition-colors hover:bg-slate-100"
              @click="emit('open-url', OFFICIAL_REPO_URL)"
            >
              <span>{{ t('about.repoBtn') }}</span>
              <ExternalLink class="h-3 w-3" aria-hidden="true" />
            </button>
          </div>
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

        <div
          v-if="enterprisePolicy?.active"
          data-testid="about-enterprise-policy"
          class="space-y-2 rounded-lg border border-amber-300 bg-amber-50/80 p-3.5 text-amber-950"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 font-semibold">
              <ShieldAlert class="h-4 w-4 shrink-0 text-amber-700" aria-hidden="true" />
              <span>{{ t('about.policyTitle') }}</span>
            </div>
            <span class="rounded bg-amber-200/70 px-2 py-0.5 font-mono text-[10px] font-semibold">
              {{ t('about.policySourceLabel') }}: {{ policySourceLabel }}
            </span>
          </div>
          <p v-if="enterprisePolicy.organization_name" class="text-[11px]">
            <strong>{{ t('about.policyOrgLabel') }}:</strong> {{ enterprisePolicy.organization_name }}
          </p>
          <p
            v-if="enterprisePolicy.warning"
            class="rounded border border-red-200 bg-red-50 px-2.5 py-1.5 text-[11px] font-medium text-red-900"
          >
            {{ enterprisePolicy.warning }}
          </p>
          <ul class="grid gap-1.5 sm:grid-cols-2">
            <li
              v-for="flag in policyFlags"
              :key="flag.key"
              class="flex items-center justify-between gap-2 rounded border border-amber-200/80 bg-white px-2.5 py-1 text-[11px]"
            >
              <span class="text-slate-700">{{ flag.label }}</span>
              <span
                class="rounded-full px-2 py-0.5 text-[10px] font-bold"
                :class="flag.active ? 'bg-amber-200 text-amber-950' : 'bg-slate-100 text-slate-600'"
              >
                {{ flag.active ? t('about.policyFlagOn') : t('about.policyFlagOff') }}
              </span>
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
